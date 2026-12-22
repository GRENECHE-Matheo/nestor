package version

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"

	kit "kit.getarcane.app"

	"getarcane.dev/types/v3"
)

type (
	commitParser struct {
		pattern *regexp.Regexp
		group   string
	}

	githubRelease struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
		HTMLURL     string `json:"html_url"`
		Draft       bool   `json:"draft"`
		Prerelease  bool   `json:"prerelease"`
	}

	commitComparison struct {
		Commits []struct {
			SHA    string `json:"sha"`
			Commit struct {
				Message string `json:"message"`
			} `json:"commit"`
			Author struct {
				Login string `json:"login"`
			} `json:"author"`
		} `json:"commits"`
		TotalCommits int `json:"total_commits"`
	}
)

const (
	// Nestor's releases and commits; the server checks them for updates.
	RepositoryURL        = "https://github.com/GRENECHE-Matheo/nestor"
	commitCompareURLBase = "https://api.github.com/repos/GRENECHE-Matheo/nestor/compare/"
	releasesURL          = "https://api.github.com/repos/GRENECHE-Matheo/nestor/releases?per_page=50"
)

var (
	releaseNoteHeading    = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*$`)
	markdownLink          = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	commitSHAPattern      = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	conventionalPattern   = regexp.MustCompile(`^\w+(\([^)]*\))?!?: `)
	pullRequestRefPattern = regexp.MustCompile(`\s*\((\w+\s)?#(\d+)\)`)
	commitParsers         = []commitParser{
		{group: "CLI - New features", pattern: regexp.MustCompile(`^feat\(cli\)`)},
		{group: "New features", pattern: regexp.MustCompile(`^feat`)},
		{group: "CLI - Bug fixes", pattern: regexp.MustCompile(`^fix\(cli\)`)},
		{group: "Bug fixes", pattern: regexp.MustCompile(`^fix`)},
		{group: "CLI - Performance improvements", pattern: regexp.MustCompile(`^perf\(cli\)`)},
		{group: "Performance improvements", pattern: regexp.MustCompile(`^perf`)},
		{group: "CLI - Documentation", pattern: regexp.MustCompile(`^docs\(cli\)`)},
		{group: "Documentation", pattern: regexp.MustCompile(`^docs`)},
		{pattern: regexp.MustCompile(`^(chore|release)|update translations via Crowdin`)},
		{group: "Other", pattern: regexp.MustCompile(`.*`)},
	}
	commitGroupOrder = []string{
		"New features",
		"CLI - New features",
		"Bug fixes",
		"CLI - Bug fixes",
		"Performance improvements",
		"CLI - Performance improvements",
		"Documentation",
		"CLI - Documentation",
		"Other",
	}
)

func (s *VersionService) commitNotes(ctx context.Context, base, head string) string {
	key := base + "..." + head
	notes, found, err := s.commitNotesCache.GetOrLoad(key, func(string) (string, bool, error) {
		loadCtx, cancel := context.WithTimeout(ctx, defaultRequestTimeout)
		defer cancel()
		comparison, fetchErr := s.fetchCommitComparison(loadCtx, key)
		if fetchErr != nil {
			return "", false, fetchErr
		}
		return formatCommitNotes(comparison, (RepositoryURL + "/compare/" + base + "..." + head)), true, nil
	})
	if err != nil || !found {
		slog.WarnContext(ctx, "Failed to build commit release notes", "range", key, "error", err)
		return ""
	}
	return notes
}

func (s *VersionService) fetchCommitComparison(ctx context.Context, commitRange string) (commitComparison, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, commitCompareURLBase+commitRange, http.NoBody)
	if err != nil {
		return commitComparison{}, fmt.Errorf("create GitHub compare request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return commitComparison{}, fmt.Errorf("compare commits: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return commitComparison{}, fmt.Errorf("GitHub compare API returned status %d", resp.StatusCode)
	}

	var comparison commitComparison
	if unmarshalReadErr := json.UnmarshalRead(resp.Body, &comparison); unmarshalReadErr != nil {
		return commitComparison{}, fmt.Errorf("decode compare payload: %w", unmarshalReadErr)
	}
	return comparison, nil
}

func formatCommitNotes(comparison commitComparison, diffURL string) string {
	grouped := make(map[string][]string, len(commitGroupOrder))
	for _, c := range slices.Backward(comparison.Commits) {
		subject := strings.TrimSpace(strings.SplitN(c.Commit.Message, "\n", 2)[0])
		if !conventionalPattern.MatchString(subject) {
			continue
		}
		group := commitParsers[slices.IndexFunc(commitParsers, func(p commitParser) bool {
			return p.pattern.MatchString(subject)
		})].group
		if group == "" {
			continue
		}
		grouped[group] = append(grouped[group], fmt.Sprintf("- %s (%s%s)",
			pullRequestRefPattern.ReplaceAllString(subject, ""),
			commitLink(pullRequestRefPattern.FindStringSubmatch(subject), c.SHA),
			kit.Ternary(c.Author.Login != "", " by @"+c.Author.Login, "")))
	}

	var notes strings.Builder
	for _, group := range commitGroupOrder {
		if len(grouped[group]) == 0 {
			continue
		}
		fmt.Fprintf(&notes, "### %s\n\n%s\n\n", group, strings.Join(grouped[group], "\n"))
	}
	if notes.Len() > 0 && comparison.TotalCommits > len(comparison.Commits) {
		fmt.Fprintf(&notes, "[And %d more commits](%s)\n", comparison.TotalCommits-len(comparison.Commits), diffURL)
	}
	return strings.TrimSpace(notes.String())
}

func commitLink(pr []string, sha string) string {
	if pr != nil {
		return fmt.Sprintf("[#%s](%s/pull/%s)", pr[2], RepositoryURL, pr[2])
	}
	return fmt.Sprintf("[%s](%s/commit/%s)", sha[:min(7, len(sha))], RepositoryURL, sha)
}

// releaseNoteKind sorts a heading of the release notes: lines under « Nouveau », « Amélioré » or « Corrigé » (or their
// English names) are listed; other sections, such as install steps, are not.
func releaseNoteKind(heading string) string {
	lower := strings.ToLower(heading)
	switch {
	case strings.Contains(lower, "nouveau"), strings.HasPrefix(lower, "new"):
		return "new"
	case strings.Contains(lower, "amélior"), strings.Contains(lower, "improv"):
		return "improved"
	case strings.Contains(lower, "corrig"), strings.Contains(lower, "correction"), strings.Contains(lower, "fix"):
		return "fixed"
	default:
		return ""
	}
}

// parseReleaseNoteItems lists the bullet points of the sorted sections of a release's Markdown notes.
func parseReleaseNoteItems(body string) []types.ReleaseNoteItem {
	items := []types.ReleaseNoteItem{}
	kind := ""
	for line := range strings.Lines(body) {
		line = strings.TrimRight(line, "\r\n")
		trimmed := strings.TrimSpace(line)
		if heading := releaseNoteHeading.FindStringSubmatch(trimmed); heading != nil {
			kind = releaseNoteKind(heading[1])
			continue
		}
		if kind == "" || trimmed == "" {
			continue
		}
		if text, isBullet := cutBullet(trimmed); isBullet {
			items = append(items, types.ReleaseNoteItem{Kind: kind, Text: plainMarkdown(text)})
			continue
		}
		// An indented line continues the item above it.
		if last := len(items) - 1; last >= 0 && line != trimmed {
			items[last].Text += " " + plainMarkdown(trimmed)
		}
	}
	return items
}

func cutBullet(line string) (string, bool) {
	for _, marker := range []string{"- ", "* "} {
		if text, found := strings.CutPrefix(line, marker); found {
			return text, true
		}
	}
	return "", false
}

// plainMarkdown keeps the words of a Markdown line: link texts, without emphasis or code marks.
func plainMarkdown(text string) string {
	return strings.NewReplacer("**", "", "__", "", "`", "").Replace(markdownLink.ReplaceAllString(text, "$1"))
}
