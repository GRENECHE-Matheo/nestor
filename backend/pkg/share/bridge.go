package share

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/cloudsoda/go-smb2"

	"getarcane.dev/types/v3"
)

type (
	// bridge answers Rustic as a restic REST server whose files are in the share, in the layout of a local repository.
	bridge struct {
		// connections holds a place for each one that may be open at a time, nil until it is. A request has one to itself:
		// go-smb2 mixes up the requests that share one (cloudsoda/go-smb2#75).
		connections chan *connection
		failure     error
		failing     time.Time
		place       types.BackupShare
		token       string
		mu          sync.Mutex
	}

	// exchange is one request, with the share and what to call each time something moved.
	exchange struct {
		http.ResponseWriter
		request *http.Request
		shared  *smb2.Share
		beat    func()
	}

	listedFile struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
)

const (
	configFile = "config"
	dataFolder = "data"
	partial    = ".partial"
	// Files are moved in parts of this size, and a request ends once nothing has moved for a while.
	partSize        = 1 << 20
	patience        = 30 * time.Second
	partialLifetime = 24 * time.Hour
	maxConnections  = 4
	// Rustic tries again by itself, until the share has been failing for this long.
	giveUp = time.Minute
)

var (
	repositoryFolders = []string{"keys", "snapshots", "index", "locks", dataFolder}
	fileName          = regexp.MustCompile(`^[0-9a-f]{64}$`)

	errConfigExists = errors.New("the repository already exists")
)

// Through lends the share to one run of Rustic, over the loopback address: neither Docker nor the system of the server has
// to know how to open it, nor its password.
func Through(ctx context.Context, place types.BackupShare, run func(environment []string) (string, error)) (string, error) {
	opened, err := connect(ctx, place)
	if err != nil {
		return "", err
	}
	lent := &bridge{connections: make(chan *connection, maxConnections), place: place, token: rand.Text()}
	lent.connections <- opened
	for range maxConnections - 1 {
		lent.connections <- nil
	}
	defer func() {
		// Requests cut short give their connection back.
		for range maxConnections {
			if last := <-lent.connections; last != nil {
				last.close(ctx)
			}
		}
	}()
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("lend the network share to Rustic: %w", err)
	}
	server := &http.Server{Handler: lent.routes(), ReadHeaderTimeout: patience}
	go func() { _ = server.Serve(listener) }()
	defer func() { _ = server.Close() }()
	output, err := run([]string{"RUSTIC_REPOSITORY=rest:http://nestor:" + lent.token + "@" + listener.Addr().String() + "/"})
	lent.mu.Lock()
	failure := lent.failure
	lent.mu.Unlock()
	if err != nil && failure != nil {
		slog.WarnContext(ctx, "Rustic stopped because the network share failed", "error", err)
		return output, failure
	}
	return output, err
}

func (b *bridge) routes() http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("POST /{$}", b.answer(b.create))
	routes.HandleFunc("GET /"+configFile, b.answer(b.read))
	routes.HandleFunc("POST /"+configFile, b.answer(b.write))
	routes.HandleFunc("DELETE /"+configFile, b.answer(b.remove))
	routes.HandleFunc("GET /{folder}/{$}", b.answer(b.list))
	routes.HandleFunc("GET /{folder}/{name}", b.answer(b.read))
	routes.HandleFunc("POST /{folder}/{name}", b.answer(b.write))
	routes.HandleFunc("DELETE /{folder}/{name}", b.answer(b.remove))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, token, _ := r.BasicAuth()
		if subtle.ConstantTimeCompare([]byte(token), []byte(b.token)) != 1 {
			http.Error(w, "unknown token", http.StatusUnauthorized)
			return
		}
		routes.ServeHTTP(w, r)
	})
}

// answer does one request, and keeps why the share failed until it works again: Rustic only repeats an HTTP status.
func (b *bridge) answer(work func(exchange) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var opened *connection
		select {
		case opened = <-b.connections:
		case <-r.Context().Done():
			return
		}
		defer func() { b.connections <- opened }()
		if lost := b.lost(); lost != nil {
			http.Error(w, lost.Error(), http.StatusGone)
			return
		}
		ctx, cancel := context.WithCancelCause(r.Context())
		defer cancel(nil)
		idle := time.AfterFunc(patience, func() { cancel(context.DeadlineExceeded) })
		defer idle.Stop()
		var err error
		if opened == nil {
			opened, err = connect(ctx, b.place)
		}
		if err == nil {
			err = work(exchange{
				ResponseWriter: w,
				request:        r.WithContext(ctx),
				shared:         opened.WithContext(ctx),
				beat:           func() { idle.Reset(patience) },
			})
		}
		if errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
			err = context.DeadlineExceeded
		}
		failure := explain(err)
		if opened != nil && (ctx.Err() != nil || errors.Is(failure, ErrUnreachable)) {
			// What it was doing may still be on its way.
			opened.close(ctx)
			opened = nil
		}
		if r.Context().Err() == nil {
			b.conclude(w, failure)
		}
	}
}

func (b *bridge) conclude(w http.ResponseWriter, failure error) {
	status := http.StatusServiceUnavailable
	switch {
	case failure == nil:
		b.note(nil)
		return
	case errors.Is(failure, fs.ErrNotExist):
		b.note(nil)
		http.Error(w, failure.Error(), http.StatusNotFound)
		return
	case errors.Is(failure, errConfigExists):
		http.Error(w, failure.Error(), http.StatusForbidden)
		return
	case errors.Is(failure, ErrRights):
		status = http.StatusForbidden
	case errors.Is(failure, ErrFull):
		status = http.StatusInsufficientStorage
	}
	b.note(failure)
	if w.Header().Get("Content-Length") != "" {
		// Part of the file is on its way: Rustic has to see that the rest is missing.
		panic(http.ErrAbortHandler)
	}
	http.Error(w, failure.Error(), status)
}

func (b *bridge) note(failure error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failure = failure
	switch {
	case failure == nil:
		b.failing = time.Time{}
	case b.failing.IsZero():
		b.failing = time.Now()
	}
}

// lost returns why the share fails once it has for too long.
func (b *bridge) lost() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failing.IsZero() || time.Since(b.failing) < giveUp {
		return nil
	}
	return b.failure
}

// create refuses a repository that is there: Rustic, which asks when it sees none, would add a key that closes the former one.
func (b *bridge) create(x exchange) error {
	if err := b.refuseExisting(x); err != nil {
		return err
	}
	for _, folder := range repositoryFolders {
		if err := x.shared.MkdirAll(path.Join(b.place.Folder, folder), 0o700); err != nil {
			return err
		}
	}
	return nil
}

func (b *bridge) refuseExisting(x exchange) error {
	_, err := x.shared.Stat(path.Join(b.place.Folder, configFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return cmp.Or(err, errConfigExists)
}

// file returns where the share has the file of a request.
func (b *bridge) file(r *http.Request) (string, error) {
	folder, name := r.PathValue("folder"), r.PathValue("name")
	switch {
	case folder == "":
		return path.Join(b.place.Folder, configFile), nil
	case !slices.Contains(repositoryFolders, folder) || !fileName.MatchString(name):
		return "", fs.ErrNotExist
	case folder == dataFolder:
		return path.Join(b.place.Folder, folder, name[:2], name), nil
	default:
		return path.Join(b.place.Folder, folder, name), nil
	}
}

func (b *bridge) list(x exchange) error {
	folder := x.request.PathValue("folder")
	if !slices.Contains(repositoryFolders, folder) {
		return fs.ErrNotExist
	}
	root := path.Join(b.place.Folder, folder)
	entries, err := readFolder(x, root)
	if err != nil {
		return err
	}
	files := repositoryFiles(x, root, entries)
	for _, entry := range entries {
		if folder == dataFolder && entry.IsDir() {
			inner := path.Join(root, entry.Name())
			found, readErr := readFolder(x, inner)
			if readErr != nil {
				return readErr
			}
			files = append(files, repositoryFiles(x, inner, found)...)
		}
	}
	x.Header().Set("Content-Type", "application/vnd.x.restic.rest.v2")
	return json.MarshalWrite(x, files)
}

func readFolder(x exchange, folder string) ([]fs.FileInfo, error) {
	entries, err := x.shared.ReadDir(folder)
	x.beat()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return entries, err
}

// repositoryFiles keeps the files that Rustic knows, and removes what an old upload left half done.
func repositoryFiles(x exchange, folder string, entries []fs.FileInfo) []listedFile {
	var files []listedFile
	for _, entry := range entries {
		name := entry.Name()
		switch {
		case entry.IsDir():
		case fileName.MatchString(name):
			files = append(files, listedFile{Name: name, Size: entry.Size()})
		case path.Ext(name) == partial && time.Since(entry.ModTime()) > partialLifetime:
			_ = x.shared.Remove(path.Join(folder, name))
		}
	}
	return files
}

func (b *bridge) read(x exchange) error {
	name, err := b.file(x.request)
	if err != nil {
		return err
	}
	file, err := x.shared.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	status, first, length := http.StatusOK, int64(0), info.Size()
	var last int64
	if _, scanErr := fmt.Sscanf(x.request.Header.Get("Range"), "bytes=%d-%d", &first, &last); scanErr == nil {
		if first > last || last >= info.Size() {
			http.Error(x, "no such part", http.StatusRequestedRangeNotSatisfiable)
			return nil
		}
		status, length = http.StatusPartialContent, last-first+1
		x.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", first, last, info.Size()))
	}
	x.Header().Set("Content-Type", "application/octet-stream")
	x.Header().Set("Content-Length", strconv.FormatInt(length, 10))
	x.WriteHeader(status)
	if x.request.Method == http.MethodHead {
		return nil
	}
	part := make([]byte, min(partSize, max(length, 1)))
	for length > 0 {
		count, readErr := file.ReadAt(part[:min(int64(len(part)), length)], first)
		if count == 0 {
			return cmp.Or(readErr, io.ErrUnexpectedEOF)
		}
		if _, writeErr := x.Write(part[:count]); writeErr != nil {
			return writeErr
		}
		x.beat()
		first, length = first+int64(count), length-int64(count)
	}
	return nil
}

// write makes a file appear whole or not at all: an unplugged share keeps at most a partial one, which Rustic never sees.
func (b *bridge) write(x exchange) error {
	name, err := b.file(x.request)
	if err != nil {
		return err
	}
	if x.request.PathValue("folder") == "" {
		if existing := b.refuseExisting(x); existing != nil {
			return existing
		}
	}
	unfinished := name + "." + rand.Text() + partial
	file, err := x.shared.Create(unfinished)
	if errors.Is(err, fs.ErrNotExist) {
		if mkdirErr := x.shared.MkdirAll(path.Dir(name), 0o700); mkdirErr != nil {
			return mkdirErr
		}
		file, err = x.shared.Create(unfinished)
	}
	if err != nil {
		return err
	}
	err = receive(x, file)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = x.shared.Rename(unfinished, name)
	}
	if err != nil {
		_ = x.shared.Remove(unfinished)
	}
	return err
}

// receive ends well only at the real end of the body: one cut short gives another error than io.EOF.
func receive(x exchange, file *smb2.File) error {
	part := make([]byte, partSize)
	for {
		count := 0
		var err error
		for count < len(part) && err == nil {
			var read int
			read, err = x.request.Body.Read(part[count:])
			count += read
		}
		if _, writeErr := file.Write(part[:count]); writeErr != nil {
			return writeErr
		}
		x.beat()
		switch {
		case errors.Is(err, io.EOF):
			return file.Sync()
		case err != nil:
			return err
		}
	}
}

func (b *bridge) remove(x exchange) error {
	name, err := b.file(x.request)
	if err != nil {
		return err
	}
	return x.shared.Remove(name)
}
