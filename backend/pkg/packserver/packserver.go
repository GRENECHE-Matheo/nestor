// Package packserver serves the Minecraft resource packs Nestor keeps, and nothing else: the players' game downloads
// them without an account, so the server reads only files named like Nestor's packs, from one folder, and lists none.
package packserver

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var fileName = regexp.MustCompile(`^[a-z0-9]{12}-[0-9a-f]{12}\.zip$`)

// ValidName tells whether a name is one Nestor gives its pack files: nothing else is ever served.
func ValidName(name string) bool {
	return fileName.MatchString(name)
}

// Handler serves the packs of a folder at /<name>, for GET and HEAD only.
func Handler(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if !ValidName(name) {
			http.NotFound(w, r)
			return
		}
		file, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer func() { _ = file.Close() }()
		stat, err := file.Stat()
		if err != nil || !stat.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// A pack's name carries its fingerprint: the same name is always the same file.
		w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
		http.ServeContent(w, r, name, stat.ModTime(), file)
	})
}

// Serve serves the packs of a folder at an address until the context ends.
func Serve(ctx context.Context, address, dir string) error {
	server := &http.Server{
		Addr:              address,
		Handler:           Handler(dir),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    8 << 10,
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	err := server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		<-stopped
		return nil
	}
	return err
}
