// Package site reads the website that someone drops on Nestor, finds its pages and writes the project that shows them. Nothing
// of a site runs on the server: its files are only sent to the browsers.
package site

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"kit.getarcane.app/acfs"
	"kit.getarcane.app/fs"

	"getarcane.dev/types/v3"
)

type (
	// Site is a website found in an archive, which must stay open until it is written.
	Site struct {
		files []file
		types.SitePlan
		utf8 bool
		// single sites have a first page whose own code shows the others.
		single bool
	}

	// file is a file of an archive, and its place in the site.
	file struct {
		*zip.File
		name string
	}

	// reader reads anywhere in a file, for one caller at a time.
	reader struct{ io.ReadSeeker }
)

const (
	maxFiles = 20_000
	// maxHome bounds what is read of the first page to look at it.
	maxHome   = 1 << 20
	maxTitle  = 60
	homePage  = "index.html"
	errorPage = "404.html"
)

var (
	title = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	// php are the pages of a server and their copies. Sent as they are, they would show their code, and often a password.
	php = regexp.MustCompile(`(?i)\.(?:php\d*|phtml|phps|phar|inc)(?:~|\.[a-z0-9]+)?$`)
)

func obstacle(why types.SiteObstacle, reason string) error {
	return &types.FieldError{Field: string(why), Err: errors.New(reason)}
}

// Open finds the website of a .zip archive. What prevents it is a types.FieldError named after a types.SiteObstacle.
func Open(archive io.ReadSeeker, size int64) (*Site, error) {
	opened, err := zip.NewReader(reader{archive}, size)
	if err != nil {
		return nil, obstacle(types.SiteObstacleBroken, "the .zip cannot be read: "+err.Error())
	}
	dropped, err := list(opened.File)
	if err != nil {
		return nil, err
	}
	root, home, err := find(dropped)
	if err != nil {
		return nil, err
	}
	found := &Site{SitePlan: types.SitePlan{Folder: strings.Trim(strings.TrimPrefix(root, common(dropped)), "/")}}
	known := map[string]bool{}
	for _, item := range dropped {
		name, inside := strings.CutPrefix(item.name, root)
		if !inside {
			continue
		}
		if php.MatchString(name) {
			found.Partial = true
			continue
		}
		if extension := strings.ToLower(path.Ext(name)); extension == ".html" || extension == ".htm" {
			found.Pages++
		}
		known[name] = true
		found.Size += int64(item.UncompressedSize64) //nolint:gosec // The sizes were added up before, and are below types.UploadMaxSiteSize.
		found.files = append(found.files, file{File: item.File, name: name})
	}
	found.Files = len(found.files)
	if !known[homePage] {
		found.files = append(found.files, file{File: home.File, name: homePage})
	}
	content, err := home.start()
	if err != nil {
		return nil, err
	}
	found.single = !known[errorPage] && (found.Pages == 1 || slices.ContainsFunc(scripts.FindAllString(content, -1), isModule))
	found.utf8 = utf8.ValidString(content)
	if match := title.FindStringSubmatch(content); match != nil && found.utf8 {
		words := []rune(strings.Join(strings.Fields(html.UnescapeString(match[1])), " "))
		found.Title = strings.TrimSpace(string(words[:min(len(words), maxTitle)]))
	}
	return found, nil
}

// start returns the beginning of a page, up to the end of a tag.
func (f file) start() (string, error) {
	opened, err := f.Open()
	if err != nil {
		return "", obstacle(types.SiteObstacleBroken, "the first page cannot be read: "+err.Error())
	}
	defer func() { _ = opened.Close() }()
	content, err := io.ReadAll(io.LimitReader(opened, maxHome))
	if err != nil {
		return "", obstacle(types.SiteObstacleBroken, "the first page cannot be read: "+err.Error())
	}
	if len(content) == maxHome {
		content = content[:strings.LastIndexByte(string(content), '>')+1]
	}
	return string(content), nil
}

// Write puts a version of the site in a folder: its files, and how they are shown.
func (s *Site) Write(ctx context.Context, target acfs.Root, dir string) error {
	made := map[string]bool{}
	for _, item := range s.files {
		place := dir + pagesFolder + item.name
		if folder := path.Dir(place); !made[folder] {
			if err := target.MkdirAll(ctx, folder, fs.DirPerm); err != nil {
				return fmt.Errorf("make the folder of %s: %w", item.name, err)
			}
			made[folder] = true
		}
		if err := item.write(ctx, target, place); err != nil {
			return fmt.Errorf("write %s: %w", item.name, err)
		}
	}
	return target.Write(ctx, dir+settingsFile, []byte(s.settings()), acfs.WriteOptions{Mode: fs.FilePerm})
}

// write takes a file out of the archive. The archive cannot give more than the size it told.
func (f file) write(ctx context.Context, target acfs.Root, place string) error {
	source, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	written, err := target.OpenFile(ctx, place, acfs.OpenOptions{Mode: fs.FilePerm, Write: true, Create: true, Exclusive: true})
	if err != nil {
		return err
	}
	_, err = io.Copy(written, io.LimitReader(source, int64(f.UncompressedSize64)+1)) //nolint:gosec // Below types.UploadMaxSiteSize.
	return errors.Join(err, written.Close())
}

func (r reader) ReadAt(p []byte, at int64) (int, error) {
	if _, err := r.Seek(at, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := io.ReadFull(r.ReadSeeker, p)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = io.EOF
	}
	return n, err
}
