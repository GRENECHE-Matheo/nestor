package origin

import (
	"errors"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/gitutil"
	"getarcane.dev/types/v3"
)

// Address is a repository as its web address describes it: people paste the page they are looking at.
type Address struct {
	// URL is where Git reads the repository, and Page where a browser shows it.
	URL  string
	Page string
	// Rest is what the page showed inside the repository: a branch, then a folder or a file. The name of a branch may hold
	// slashes, so only its branches tell where one stops.
	Rest string
	// Owner is the account or group that holds the repository, and Name the repository.
	Owner string
	Name  string
	Host  string
}

const github = "github.com"

var (
	shortName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[\w.-]+$`)
	scpAddress = regexp.MustCompile(`^(?:ssh://)?(?:[\w.-]+@)([\w.-]+)(?::\d+/|[:/])(.+)$`)
	// Pages of a repository that show a folder or a file of one of its branches.
	treePages = regexp.MustCompile(`^(.+?)/(?:-/)?(?:tree|blob|raw|src/branch|src/commit|src/tag)/(.+)$`)
	hashName  = regexp.MustCompile(`^[0-9a-f]{40}$`)

	errAddress = errors.New("this is not the address of a repository")
)

// ParseAddress reads the address of a repository: that of any of its pages, the one Git clones, or owner/name on GitHub.
func ParseAddress(raw string) (Address, error) {
	raw = strings.Trim(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "git clone ")), "<>\"'")
	switch match := scpAddress.FindStringSubmatch(raw); {
	case shortName.MatchString(raw):
		raw = "https://" + github + "/" + raw
	case match != nil && !strings.HasPrefix(raw, "http"):
		raw = "https://" + match[1] + "/" + match[2]
	case !strings.Contains(raw, "://"):
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || !slices.Contains([]string{"http", "https"}, parsed.Scheme) || strings.ContainsAny(raw, " \t\r\n#") && parsed.Fragment == "" {
		return Address{}, common.Classify(common.ErrValidation, errAddress)
	}
	if git.URLHasPassword(raw) || parsed.User != nil {
		return Address{}, common.Classify(common.ErrValidation, &types.FieldError{Field: "address", Err: errors.New("the address holds a password or a token: give it apart")})
	}

	host := strings.ToLower(parsed.Host)
	if name, found := strings.CutPrefix(host, "www."); found {
		host = name
	}
	place, rest := strings.Trim(parsed.Path, "/"), ""
	if match := treePages.FindStringSubmatch(place); match != nil {
		place, rest = match[1], strings.Trim(match[2], "/")
	}
	place, _, _ = strings.Cut(place, "/-/")
	parts := strings.Split(place, "/")
	if host == github && len(parts) > 2 {
		// Its other pages: issues, releases, and so on.
		parts = parts[:2]
	}
	if len(parts) < 2 || slices.ContainsFunc(parts, func(part string) bool { return part == "" || part == "." || part == ".." }) {
		return Address{}, common.Classify(common.ErrValidation, errAddress)
	}
	last := len(parts) - 1
	parts[last] = strings.TrimSuffix(parts[last], ".git")
	if parts[last] == "" {
		return Address{}, common.Classify(common.ErrValidation, errAddress)
	}
	page := (&url.URL{Scheme: parsed.Scheme, Host: host, Path: "/" + strings.Join(parts, "/")}).String()
	return Address{ //exhaustruct:enforce
		URL:   page + ".git",
		Page:  page,
		Rest:  rest,
		Owner: strings.Join(parts[:last], "/"),
		Name:  parts[last],
		Host:  host,
	}, nil
}

// split tells the branch from the folder or the file in what a page showed.
func (a Address) split(branches []string) (branch, inside string) {
	for _, name := range branches {
		if len(name) > len(branch) && (a.Rest == name || strings.HasPrefix(a.Rest, name+"/")) {
			branch = name
		}
	}
	if branch == "" {
		// A tag, a commit, or a branch that is gone: only the folder is of use.
		branch, inside, _ = strings.Cut(a.Rest, "/")
		return branch, inside
	}
	return branch, strings.TrimPrefix(strings.TrimPrefix(a.Rest, branch), "/")
}

// CommitPage is the web page of a commit, and comparePage that of the changes between two. Both are empty for the forges
// whose pages are not known.
func CommitPage(page, commit string) string {
	switch {
	case page == "":
		return ""
	case strings.Contains(page, "gitlab"):
		return page + "/-/commit/" + commit
	default:
		return page + "/commit/" + commit
	}
}

func ComparePage(page, from, to string) string {
	switch {
	case page == "" || !hashName.MatchString(from) || !hashName.MatchString(to):
		return ""
	case strings.Contains(page, "gitlab"):
		return page + "/-/compare/" + from + "..." + to
	default:
		return page + "/compare/" + from + "..." + to
	}
}

// ownRegistry tells whether an image belongs to the account that holds the repository: its forge guarantees it for its own
// registry. Anyone may take the same name on another one.
func (a Address) ownRegistry(image string) bool {
	registries := map[string]string{github: "ghcr.io", "gitlab.com": "registry.gitlab.com"}
	registry := registries[a.Host]
	if registry == "" {
		registry = a.Host
	}
	return strings.HasPrefix(strings.ToLower(image), registry+"/"+strings.ToLower(a.Owner)+"/")
}

// inside returns where a path written in a file of the repository leads, from its root. It is empty for one that leaves it.
func inside(dir, name string) string {
	joined := path.Join("/", dir, name)
	if clean := path.Clean(path.Join(dir, name)); clean == ".." || strings.HasPrefix(clean, "../") {
		return ""
	}
	return strings.TrimPrefix(joined, "/")
}
