package site

import (
	"archive/zip"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"getarcane.dev/types/v3"
)

const (
	maxName = 255
	// builtDepth is how far under its folder a built site may be, as in dist/app/browser.
	builtDepth = 2
)

var (
	// builtFolders are where the usual tools put the site they build.
	builtFolders = []string{"dist", "build", "out", "_site", "public"}
	// sources are the first pages that only a tool can turn into a real one.
	sources = regexp.MustCompile(`(?i)%(?:PUBLIC|BASE)_URL%|<script[^>]+src=["']?[^"'\s>]+\.(?:tsx?|jsx|vue|svelte)["'?\s>]`)
	// scripts are what a page runs. The modules in src/ of a project are not built.
	scripts = regexp.MustCompile(`(?i)<script[^>]*>`)
	modules = regexp.MustCompile(`(?i)src=["']?\.?/?src/`)
)

// list returns the files of an archive that may belong to a site, by their place in it.
func list(entries []*zip.File) ([]file, error) {
	var found []file
	var size uint64
	seen := map[string]bool{}
	for _, entry := range entries {
		name := strings.ReplaceAll(nameOf(entry), `\`, "/")
		// A link could lead out of the site.
		if strings.HasSuffix(name, "/") || !entry.Mode().IsRegular() {
			continue
		}
		parts := strings.Split(name, "/")
		if strings.HasPrefix(name, "/") || slices.Contains(parts, "..") || strings.ContainsFunc(name, unicode.IsControl) ||
			!utf8.ValidString(name) || slices.ContainsFunc(parts, func(part string) bool { return len(part) > maxName }) {
			return nil, obstacle(types.SiteObstacleBroken, "the .zip has a file with a dangerous name")
		}
		name = path.Clean(name)
		if slices.ContainsFunc(strings.Split(name, "/"), leftOut) || seen[name] {
			continue
		}
		if entry.Flags&1 != 0 {
			return nil, obstacle(types.SiteObstacleLocked, "the .zip has a password")
		}
		seen[name] = true
		found = append(found, file{File: entry, name: name})
		size += min(entry.UncompressedSize64, uint64(types.UploadMaxSiteSize)+1)
		if len(found) > maxFiles || size > uint64(types.UploadMaxSiteSize) {
			return nil, obstacle(types.SiteObstacleTooBig, "a site has 20000 files and 1 GB at most")
		}
	}
	return found, nil
}

// nameOf reads the name of a file. Older tools of Windows write the accents in the alphabet of DOS.
func nameOf(entry *zip.File) string {
	if !entry.NonUTF8 || utf8.ValidString(entry.Name) {
		return entry.Name
	}
	decoded, err := charmap.CodePage850.NewDecoder().String(entry.Name)
	if err != nil {
		return entry.Name
	}
	return decoded
}

// leftOut tells the files and folders that are never part of a site: hidden ones, which may hold secrets, and what the tools and
// the systems leave.
func leftOut(name string) bool {
	if strings.HasPrefix(name, ".") {
		return name != ".well-known"
	}
	switch strings.ToLower(name) {
	case "__macosx", "node_modules", "thumbs.db", "desktop.ini":
		return true
	}
	return false
}

// common returns the folder that holds everything, with a slash at its end, or nothing.
func common(files []file) string {
	if len(files) == 0 {
		return ""
	}
	folder := path.Dir(files[0].name)
	for _, item := range files {
		for folder != "." && !strings.HasPrefix(item.name, folder+"/") {
			folder = path.Dir(folder)
		}
	}
	if folder == "." {
		return ""
	}
	return folder + "/"
}

// find returns the folder of the site, with a slash at its end, and its first page.
func find(files []file) (string, file, error) {
	base, held := common(files), folders(files)
	project := slices.ContainsFunc(held[base], func(item file) bool { return item.name == base+"package.json" })
	first, found := homeOf(held, base)
	source := false
	if found {
		var err error
		if source, err = isSource(first, project); err != nil {
			return "", file{}, err
		}
	}
	if project || source || !found {
		for _, built := range builtFolders {
			folder, home, ok := shallowest(held, base+built+"/")
			if !ok || strings.Count(strings.TrimPrefix(folder, base), "/") > builtDepth+1 {
				continue
			}
			if raw, err := isSource(home, false); err != nil || !raw {
				return folder, home, err
			}
		}
	}
	if !found && !project {
		if base, first, found = shallowest(held, base); !found {
			return "", file{}, missing(files)
		}
		var err error
		if source, err = isSource(first, false); err != nil {
			return "", file{}, err
		}
	}
	if !found || source {
		return "", file{}, obstacle(types.SiteObstacleUnbuilt, "these are the sources of a site: build it, then drop the folder it makes")
	}
	return base, first, nil
}

// folders sorts the files by the folder that holds them, with a slash at its end.
func folders(files []file) map[string][]file {
	held := map[string][]file{}
	for _, item := range files {
		folder := item.name[:strings.LastIndexByte(item.name, '/')+1]
		held[folder] = append(held[folder], item)
	}
	return held
}

// missing tells why there is no first page.
func missing(files []file) error {
	if slices.ContainsFunc(files, func(item file) bool { return strings.EqualFold(path.Ext(item.name), ".php") }) {
		return obstacle(types.SiteObstaclePHP, "this site needs a server that runs PHP")
	}
	return obstacle(types.SiteObstacleNothing, "no first page named index.html")
}

// homeOf returns the first page of a folder: index.html however it is written, or the only page there is.
func homeOf(held map[string][]file, folder string) (file, bool) {
	var pages, homes []file
	for _, item := range held[folder] {
		switch name := strings.TrimPrefix(item.name, folder); strings.ToLower(name) {
		case homePage, "index.htm":
			if name == homePage {
				return item, true
			}
			homes = append(homes, item)
		default:
			if extension := strings.ToLower(path.Ext(name)); extension == ".html" || extension == ".htm" {
				pages = append(pages, item)
			}
		}
	}
	if len(homes) > 0 {
		return homes[0], true
	}
	if len(pages) == 1 {
		return pages[0], true
	}
	return file{}, false
}

// shallowest returns the folder nearest to the top that has a first page, when no other one is as near.
func shallowest(held map[string][]file, under string) (string, file, bool) {
	best, home, depth, alone := "", file{}, 0, false
	for folder := range held {
		level := strings.Count(folder, "/")
		if !strings.HasPrefix(folder, under) || depth > 0 && level >= depth {
			continue
		}
		candidate, ok := homeOf(held, folder)
		if !ok {
			continue
		}
		alone = level+1 != depth
		best, home, depth = folder, candidate, level+1
	}
	return best, home, alone
}

// isSource tells whether a first page is only the start of a site that a tool has to build.
func isSource(home file, project bool) (bool, error) {
	content, err := home.start()
	if err != nil {
		return false, err
	}
	return strings.HasPrefix(content, "---\n") || strings.HasPrefix(content, "---\r\n") || sources.MatchString(content) ||
		project && slices.ContainsFunc(scripts.FindAllString(content, -1), func(script string) bool { return isModule(script) && modules.MatchString(script) }), nil
}

func isModule(script string) bool { return strings.Contains(strings.ToLower(script), "module") }
