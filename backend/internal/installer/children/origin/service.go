// Package origin installs apps from the repository that holds their code. An app is pinned to one commit: its images are built
// from it, and the files its Compose file reads are copied beside it, so that the same version can be made again at any time.
package origin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"go.yaml.in/yaml/v4"

	"kit.getarcane.app/acfs"
	acfstypes "kit.getarcane.app/acfs/types"

	"getarcane.dev/arcane/v3/internal/gitrepo"
	"getarcane.dev/arcane/v3/pkg/gitutil"
	"getarcane.dev/arcane/v3/pkg/imageref"
	"getarcane.dev/types/v3"
)

type (
	Dependencies struct {
		Git *gitrepo.GitRepositoryService
		// Published tells whether an image can be downloaded.
		Published func(ctx context.Context, image string) bool
	}

	Service struct {
		deps Dependencies
	}

	// Checkout is a repository at one commit, read from the disk of the server until it is closed.
	Checkout struct {
		git     *gitrepo.GitRepositoryService
		publish func(ctx context.Context, image string) bool
		Address Address
		Branch  string
		dir     string
		Commit  types.GitCommit
		// Files are those that tell how to run an app, best first.
		Files   []string
		Private bool
	}

	// App is what a repository gives to install.
	App struct {
		// files are those of the repository that the app reads, by where they go in its folder.
		files map[string]string
		// Name is that of the app, from which those of its images are made.
		Name      string
		Compose   string
		Env       string
		File      string
		Built     []string
		Risks     []types.RepositoryRisk
		Questions []types.InstallQuestion
	}
)

const (
	// deepestFile bounds how far from the root of a repository Nestor looks for an app, and mostEntries how much it reads.
	deepestFile = 4
	mostEntries = 20_000
	mostFiles   = 40
	// What the app takes along from its repository stays small: its code goes in its image.
	mostCopied  = 2_000
	largestCopy = 32 << 20
)

var (
	composeFile    = regexp.MustCompile(`^(?:docker-)?compose((?:[.-][\w-]+)*)\.ya?ml$`)
	dockerfileName = regexp.MustCompile(`^(?:(?:Dockerfile|Containerfile)([.-][\w.-]+)?|([\w-]+)\.Dockerfile)$`)
	// Files made to work on the app rather than to run it.
	developerFile = regexp.MustCompile(`(?i)(^|[.\-_/])(dev|develop|development|devcontainer|local|test|tests|testing|ci|e2e|debug|override|example|examples|sample|bench|docs?)([.\-_/]|$)`)
	// Folders that say nothing of the app they hold.
	plainFolder = regexp.MustCompile(`(?i)^(\.?docker|docker-?compose|\.?compose|deploy(ments?)?|build|scripts?|src|server|app|apps|packages|infra(structure)?|` +
		`ops|containers?|self-?host(ed|ing)?|prod(uction)?|install(ation)?|\.?config|examples?|main|root)$`)
	otherFolders = regexp.MustCompile(`^(\.git|\.github|\.gitlab|\.devcontainer|node_modules|vendor|third_party|\.venv|venv|dist|target)$`)
)

func NewService(deps Dependencies) *Service {
	return &Service{deps: deps}
}

// Open reads a repository at a commit, or at the head of the branch asked for when the commit is empty.
func (s *Service) Open(ctx context.Context, request types.RepositoryRequest, commit string) (*Checkout, error) {
	address, err := ParseAddress(request.Address)
	if err != nil {
		return nil, blocked(types.RepositoryObstacleAddress, err.Error())
	}
	auth, private, err := s.access(ctx, address.URL)
	if err != nil {
		return nil, err
	}
	if commit != "" && request.Branch != "" {
		return s.checkOut(ctx, &Checkout{
			git: s.deps.Git, publish: s.deps.Published, Address: address, Branch: request.Branch, Private: private,
		}, auth, commit, request.File)
	}
	listed, err := s.deps.Git.Client.ListBranches(ctx, address.URL, auth)
	if err != nil {
		return nil, unreachable(err)
	}
	var branches []string
	branch := ""
	for _, listedBranch := range listed {
		branches = append(branches, listedBranch.Name)
		if listedBranch.IsDefault {
			branch = listedBranch.Name
		}
	}
	shown := ""
	if address.Rest != "" {
		named := ""
		if named, shown = address.split(branches); slices.Contains(branches, named) {
			branch = named
		}
	}
	if asked := strings.TrimSpace(request.Branch); asked != "" {
		branch = asked
	}
	if branch == "" && len(branches) > 0 {
		branch = branches[0]
	}
	if !slices.Contains(branches, branch) {
		return nil, blocked(types.RepositoryObstacleBranch, "the repository has no branch "+branch)
	}

	return s.checkOut(ctx, &Checkout{
		git: s.deps.Git, publish: s.deps.Published, Address: address, Branch: branch, Private: private,
	}, auth, commit, cmp.Or(request.File, shown))
}

func (s *Service) checkOut(ctx context.Context, checkout *Checkout, auth git.AuthConfig, commit, shown string) (*Checkout, error) {
	var err error
	if commit == "" {
		checkout.dir, err = s.deps.Git.Clone(ctx, checkout.Address.URL, checkout.Branch, auth, 1)
	} else {
		checkout.dir, err = s.deps.Git.CloneRef(ctx, checkout.Address.URL, commit, auth)
	}
	if err != nil {
		return nil, unreachable(err)
	}
	if err = checkout.read(ctx, strings.Trim(path.Clean("/"+shown), "/")); err != nil {
		checkout.Close(ctx)
		return nil, err
	}
	return checkout, nil
}

// Name is what an app is called: after its repository, or after its folder when the repository holds several apps.
func Name(address Address, file string) string {
	name := address.Name
	for folder := path.Dir(file); folder != "." && folder != "/"; folder = path.Dir(folder) {
		if !plainFolder.MatchString(path.Base(folder)) {
			name = path.Base(folder)
			break
		}
	}
	return cmp.Or(strings.Trim(notName.ReplaceAllString(strings.ToLower(name), "-"), "-"), "app")
}

// access returns the saved access to a repository, if there is one.
func (s *Service) access(ctx context.Context, address string) (git.AuthConfig, bool, error) {
	saved, err := s.deps.Git.FindEnabledRepositoryByURL(ctx, address)
	if err != nil || saved == nil {
		return git.AuthConfig{}, false, err
	}
	auth, err := s.deps.Git.GetAuthConfig(ctx, saved)
	return auth, auth.Token != "" || auth.SSHKey != "", err
}

// Head returns the newest commit of a branch. It is empty when the branch is gone.
func (s *Service) Head(ctx context.Context, address, branch string) (string, error) {
	auth, _, err := s.access(ctx, address)
	if err != nil {
		return "", err
	}
	head, _, err := s.deps.Git.RemoteRefHead(ctx, address, "refs/heads/"+branch, auth)
	if err != nil {
		return "", unreachable(err)
	}
	return head, nil
}

// unreachable tells a repository that cannot be read from one that is empty. A forge says the same of a private repository and
// of one that does not exist.
func unreachable(err error) error {
	if errors.Is(err, transport.ErrEmptyRemoteRepository) {
		return blocked(types.RepositoryObstacleNothing, "the repository is empty")
	}
	return &types.FieldError{Field: string(types.RepositoryObstacleAccess), Err: err}
}

// Gone tells whether a repository could be read, but no longer has the commit asked for.
func Gone(err error) bool {
	return errors.Is(err, plumbing.ErrReferenceNotFound)
}

func (c *Checkout) Close(ctx context.Context) {
	c.git.Discard(ctx, c.dir)
}

func (c *Checkout) root() acfs.Root {
	return acfs.Root{Path: c.dir}
}

// read notes the commit and the files that can be used. A folder or a file that the address showed comes first.
func (c *Checkout) read(ctx context.Context, shown string) error {
	var err error
	if c.Commit, err = c.git.HeadCommit(ctx, c.dir); err != nil {
		return err
	}
	if _, err = c.root().Walk(ctx, "/", acfstypes.WalkOptions{MaxDepth: deepestFile, MaxEntries: mostEntries}, func(entry acfstypes.Entry) error {
		name := strings.TrimPrefix(entry.Path, "/")
		switch {
		case entry.IsDirectory && otherFolders.MatchString(entry.Name):
			return fs.SkipDir
		case entry.IsDirectory || entry.IsSymlink || entry.Size > longestFile:
			return nil
		case dockerfileName.MatchString(entry.Name), composeFile.MatchString(entry.Name) && !strings.Contains(entry.Name, "override"):
			c.Files = append(c.Files, name)
		}
		return nil
	}); err != nil {
		return fmt.Errorf("read the repository: %w", err)
	}
	slices.SortFunc(c.Files, func(a, b string) int {
		return cmp.Or(rank(a, shown)-rank(b, shown), strings.Count(a, "/")-strings.Count(b, "/"), len(a)-len(b), strings.Compare(a, b))
	})
	if len(c.Files) > mostFiles {
		c.Files = c.Files[:mostFiles]
	}
	if len(c.Files) == 0 {
		return blocked(types.RepositoryObstacleNothing, "the repository has neither a Compose file nor a Dockerfile")
	}
	return nil
}

// rank orders the files that can be used: those of the page that was open, then the Compose file made to run the app, then its
// Dockerfile, and last what its developers use.
func rank(name, shown string) int {
	place := 0
	switch {
	case shown == name:
		return place
	case shown != "" && !strings.HasPrefix(name, shown+"/"):
		place += 100
	}
	if developerFile.MatchString(name) {
		place += 40
	}
	if strings.Contains(name, "/") {
		place += 20
	}
	if !isCompose(name) {
		place += 10
	}
	if path.Ext(path.Base(name)) != "" && !isCompose(name) || isCompose(name) && composeFile.FindStringSubmatch(path.Base(name))[1] != "" {
		place++
	}
	return 1 + place
}

func isCompose(name string) bool {
	return composeFile.MatchString(path.Base(name))
}

// App makes an app from a file of the repository, or from the best one that can be used when none is named.
func (c *Checkout) App(ctx context.Context, file string, answers map[string]string) (App, error) {
	if file != "" {
		if !slices.Contains(c.Files, file) {
			return App{}, blocked(types.RepositoryObstacleNothing, "the repository has no file "+file)
		}
		return c.from(ctx, file, answers)
	}
	var first error
	for _, candidate := range c.Files {
		app, err := c.from(ctx, candidate, answers)
		if err == nil {
			return app, nil
		}
		if first == nil {
			first = err
		}
		var obstacle *types.FieldError
		if !errors.As(err, &obstacle) {
			break
		}
	}
	return App{}, first
}

func (c *Checkout) from(ctx context.Context, file string, answers map[string]string) (App, error) {
	written, err := c.root().ReadFile(ctx, "/"+file)
	if err != nil {
		return App{}, fmt.Errorf("read %s: %w", file, err)
	}
	name := Name(c.Address, file)
	app := App{Name: name, File: file, files: map[string]string{}}
	document := &yaml.Node{}
	if isCompose(file) {
		if err = yaml.Unmarshal(written, document); err != nil {
			return App{}, unsupported("its Compose file cannot be read: " + err.Error())
		}
		adapting := adaptation{checkout: c, app: &app, published: c.publish, dir: strings.TrimPrefix(path.Dir("/"+file), "/")}
		if app.Env, err = c.settings(ctx, adapting.dir); err != nil {
			return App{}, err
		}
		adapting.settings = assigned(app.Env)
		err = adapting.adapt(ctx, document, name)
		if err != nil {
			return App{}, err
		}
		if _, err = c.taken(ctx, app); err != nil {
			return App{}, err
		}
	} else {
		made, readErr := readDockerfile(written, "")
		if readErr != nil {
			return App{}, unsupported(readErr.Error())
		}
		// A Dockerfile kept in a folder of its own usually builds the whole repository.
		folder := strings.TrimPrefix(path.Dir("/"+file), "/")
		built := folder
		if path.Base(folder) == "docker" || path.Base(folder) == ".docker" || path.Base(folder) == "build" {
			built = strings.Trim(path.Dir("/"+folder), "/")
		}
		if app.Env, err = c.settings(ctx, folder); err != nil {
			return App{}, err
		}
		build := map[string]any{
			"context": Context(c.Address.URL, c.Commit.Hash, built),
			"labels":  map[string]string{imageref.SourceBranchLabel: c.Branch},
		}
		if inside := strings.TrimPrefix(strings.TrimPrefix(file, built), "/"); inside != "Dockerfile" {
			build["dockerfile"] = inside
		}
		if document, app.Questions, err = made.describe(name, build, app.Env != "", answers); err != nil {
			return App{}, blocked(types.RepositoryObstacleUnsupported, err.Error())
		}
		set(value(value(content(document), "services"), name), "image", text(Image(name, name, c.Commit.Hash)))
		app.Built = []string{name}
	}
	mark(content(document), Mark{Repository: c.Address.URL, Branch: c.Branch, Commit: c.Commit.Hash, File: file})
	rendered, err := yaml.Marshal(document)
	if err != nil {
		return App{}, fmt.Errorf("write the Compose file: %w", err)
	}
	app.Compose = string(rendered)
	return app, nil
}

// settings returns the .env file that a repository gives, most often as an example, beside the app or at its root.
func (c *Checkout) settings(ctx context.Context, dir string) (string, error) {
	names := append([]string{envFile}, examples(envFile)...)
	for _, folder := range slices.Compact([]string{dir, ""}) {
		for _, name := range names {
			place := path.Join(folder, name)
			if !c.has(ctx, place) {
				continue
			}
			written, err := c.root().ReadFile(ctx, "/"+place)
			if err != nil {
				return "", fmt.Errorf("read %s: %w", place, err)
			}
			if len(written) <= longestFile {
				return string(written), nil
			}
		}
	}
	return "", nil
}

// has tells whether the repository holds a file or a folder. A link does not count: it may lead anywhere on the server.
func (c *Checkout) has(ctx context.Context, name string) bool {
	entry, err := c.root().Stat(ctx, "/"+name, acfstypes.StatOptions{})
	return err == nil && !entry.IsSymlink
}
