package origin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"getarcane.dev/arcane/v3/pkg/imageref"
	"getarcane.dev/types/v3"
)

// The Compose file of a repository expects to sit in a clone of it. The one of the app does not: what it builds comes from
// the repository at one commit, and the files it reads are copied beside it.

type adaptation struct {
	checkout *Checkout
	app      *App
	// made are the images that the file builds, by the name it gives them.
	made map[string]string
	// settings are those that the repository gives as an example.
	settings map[string]string
	// published tells whether anyone can download an image.
	published func(ctx context.Context, image string) bool
	// dir is the folder of the Compose file in the repository.
	dir string
}

const (
	// shortCommit is how much of a commit the tag of an image shows.
	shortCommit = 12
	// largestDocument bounds the nodes of a Compose file once its aliases are written out.
	largestDocument = 50_000
	// deepestDefault bounds the defaults within defaults that are read.
	deepestDefault = 3

	envFile = ".env"
)

var (
	settingValue  = regexp.MustCompile(`\$\{([A-Za-z_]\w*)(:?[-?+]([^{}]*))?\}|\$([A-Za-z_]\w*)`)
	valueDefault  = regexp.MustCompile(`\$\{[A-Za-z_]\w*:?-([^{}]*)\}`)
	serverFolder  = regexp.MustCompile(`^(/|~|[A-Za-z]:[\\/])`)
	harmlessMount = regexp.MustCompile(`^(/etc/(localtime|timezone)|/dev/shm|/(host/)?path/to/.*)$`)
	engineSocket  = regexp.MustCompile(`(^(/var)?/run/?|(docker|podman|containerd)\.sock)$`)
	strongRights  = regexp.MustCompile(`^(CAP_)?(ALL|SYS_ADMIN|SYS_MODULE|SYS_PTRACE|SYS_RAWIO|DAC_READ_SEARCH)$`)
	// Devices other than graphics cards, and protections of Docker that are turned off.
	looseRights   = regexp.MustCompile(`^/dev/(sd|nvme|mem|kmem|port|mapper|disk|bus|tty)|^/dev/?(:|$)|unconfined|disable`)
	remoteContext = regexp.MustCompile(`^(\w+://|git@|github\.com/)`)
	loopback      = regexp.MustCompile(`^(127\.0\.0\.1|localhost|\[?::1\]?):(.+:.+)$`)
	bareReference = regexp.MustCompile(`\$\$|\$[A-Za-z_]\w*`)
	// What a service is for, by its name: a task that ends, or work that goes on behind the pages.
	oneTask    = regexp.MustCompile(`(?i)migrat|init|setup|seed|install|create`)
	background = regexp.MustCompile(`(?i)worker|cron|schedul|queue|celery|sidekiq|daemon`)
	webPort    = regexp.MustCompile(`:(80|3000|3001|4000|4173|5000|5173|7860|8000|8080|8081|8090|8501|8888|9000)(/tcp)?$`)
)

// adapt makes the Compose file of a repository stand on its own, under the name of the app.
func (a *adaptation) adapt(ctx context.Context, document *yaml.Node, name string) error {
	budget := largestDocument
	root, err := resolve(content(document), &budget)
	if err != nil {
		return err
	}
	services := value(root, "services")
	if services == nil || services.Kind != yaml.MappingNode || len(services.Content) == 0 {
		return unsupported("it has no services")
	}
	if value(root, "include") != nil {
		return unsupported("it includes other Compose files")
	}
	remove(root, "version")
	remove(root, "name")
	a.made = map[string]string{}
	for service, settings := range entries(services) {
		if settings.Kind != yaml.MappingNode {
			return unsupported("the service " + service + " has no settings")
		}
		if value(settings, "provider") != nil {
			return unsupported("the service " + service + " is made by a program of the server")
		}
		if extended := value(settings, "extends"); extended != nil && value(extended, "file") != nil {
			return unsupported("the service " + service + " extends another Compose file")
		}
		err = a.build(ctx, service, settings, name)
		if err != nil {
			return err
		}
	}
	for service, settings := range entries(services) {
		if image := value(settings, "image"); image != nil && value(settings, "build") == nil && a.made[image.Value] != "" {
			image.SetString(a.made[image.Value])
			remove(settings, "pull_policy")
		}
		err = a.files(ctx, service, settings)
		if err != nil {
			return err
		}
		normalize(settings)
		a.risks(settings)
	}
	keepRunning(services)
	for _, kind := range []string{"configs", "secrets"} {
		for _, declared := range entries(value(root, kind)) {
			if file := value(declared, "file"); file != nil {
				err = a.take(ctx, file, true)
				if err != nil {
					return err
				}
			}
		}
	}
	// What another project of the author's server provided is made for the app instead, and a name of its own would be shared with
	// another copy of the app.
	for _, kind := range []string{"networks", "volumes"} {
		for _, declared := range entries(value(root, kind)) {
			remove(declared, "external")
			remove(declared, "name")
			a.folderRisk(given(a.settings, value(value(declared, "driver_opts"), "device")))
		}
	}
	openPage(services)
	brace(root)
	document.Kind, document.Content = yaml.DocumentNode, []*yaml.Node{root}
	return ctx.Err()
}

// build pins what a service is built from to the commit, or drops it when the author publishes the image.
func (a *adaptation) build(ctx context.Context, service string, settings *yaml.Node, name string) error {
	build := value(settings, "build")
	if build == nil {
		return nil
	}
	image := ""
	if named := value(settings, "image"); named != nil {
		image = named.Value
	}
	if image != "" && !strings.Contains(image, "$") && a.checkout.Address.ownRegistry(image) && a.published(ctx, image) {
		remove(settings, "build")
		if policy := value(settings, "pull_policy"); policy != nil && policy.Value == "build" {
			remove(settings, "pull_policy")
		}
		return nil
	}
	if build.Kind == yaml.ScalarNode {
		build = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{text("context"), text(build.Value)}}
		set(settings, "build", build)
	}
	folder := "."
	if written := value(build, "context"); written != nil {
		folder = defaults(written.Value)
	}
	if remoteContext.MatchString(folder) {
		return unsupported("the service " + service + " is built from another repository")
	}
	for _, key := range []string{"additional_contexts", "secrets", "ssh"} {
		if value(build, key) != nil {
			return unsupported("the service " + service + " is built with " + key)
		}
	}
	source := inside(a.dir, folder)
	if strings.Contains(folder, "$") || (source == "" && path.Join(a.dir, folder) != ".") {
		return unsupported("the service " + service + " is built from " + folder + ", outside the repository")
	}
	if file := value(build, "dockerfile"); file != nil && inside(source, defaults(file.Value)) != path.Join(source, defaults(file.Value)) {
		return unsupported("the Dockerfile of the service " + service + " is outside its folder")
	}
	a.pin(build, source)
	tag := Image(name, service, a.checkout.Commit.Hash)
	set(settings, "image", text(tag))
	remove(settings, "pull_policy")
	if image != "" {
		a.made[image] = tag
	}
	if value(settings, "profiles") == nil {
		a.app.Built = append(a.app.Built, service)
	}
	return nil
}

// pin makes a build read a folder of the repository at the commit, and marks its image with the branch it follows.
func (a *adaptation) pin(build *yaml.Node, folder string) {
	set(build, "context", text(Context(a.checkout.Address.URL, a.checkout.Commit.Hash, folder)))
	labels := value(build, "labels")
	switch {
	case labels != nil && labels.Kind == yaml.SequenceNode:
		labels.Content = append(labels.Content, text(imageref.SourceBranchLabel+"="+a.checkout.Branch))
	case labels != nil && labels.Kind == yaml.MappingNode:
		set(labels, imageref.SourceBranchLabel, text(a.checkout.Branch))
	default:
		set(build, "labels", &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{text(imageref.SourceBranchLabel), text(a.checkout.Branch)}})
	}
}

// files brings the files of the repository that a service reads.
func (a *adaptation) files(ctx context.Context, service string, settings *yaml.Node) error {
	if volumes := value(settings, "volumes"); volumes != nil && volumes.Kind == yaml.SequenceNode {
		for _, volume := range volumes.Content {
			if err := a.mount(ctx, service, volume); err != nil {
				return err
			}
		}
	}
	listed := value(settings, "env_file")
	if listed == nil {
		return nil
	}
	items := []*yaml.Node{listed}
	if listed.Kind == yaml.SequenceNode {
		items = listed.Content
	}
	for _, item := range items {
		required := true
		if item.Kind == yaml.MappingNode {
			if given := value(item, "required"); given != nil {
				required = given.Value != "false"
			}
			item = value(item, "path")
		}
		if item == nil {
			continue
		}
		if name := defaults(item.Value); a.place(name, inside(a.dir, name)) == envFile {
			item.SetString(envFile)
			continue
		}
		if err := a.take(ctx, item, required); err != nil {
			return err
		}
	}
	return nil
}

// mount brings a file or a folder of the repository that a service mounts. One that the repository lacks is made by Docker.
func (a *adaptation) mount(ctx context.Context, service string, volume *yaml.Node) error {
	source, rest := volume, ""
	if volume.Kind == yaml.MappingNode {
		if kind := value(volume, "type"); kind == nil || kind.Value != "bind" {
			return nil
		}
		source = value(volume, "source")
	}
	if source == nil || source.Kind != yaml.ScalarNode {
		return nil
	}
	name := source.Value
	if source == volume {
		name, rest = cutVolume(volume.Value)
	}
	folder := defaults(name)
	switch {
	case rest == "" && source == volume, serverFolder.MatchString(folder) && !strings.HasPrefix(folder, "~"):
		return nil
	case strings.HasPrefix(folder, "~"):
		// The home folder of the author holds nothing here.
		source.SetString("./" + strings.Trim(strings.TrimPrefix(folder, "~"), "/") + rest)
		return nil
	case !strings.HasPrefix(folder, ".") && source == volume:
		// The name of a volume.
		return nil
	case strings.Contains(folder, "$"):
		return nil
	}
	wanted := inside(a.dir, folder)
	if wanted == "" || path.Clean(folder) == "." {
		return unsupported("the service " + service + " runs from the code of the repository itself: this file is made for its developers")
	}
	place := a.place(folder, wanted)
	if place == envFile {
		// The settings of the app itself, that it always has.
		source.SetString("./" + place + rest)
		return nil
	}
	found := a.checkout.has(ctx, wanted)
	if found {
		a.app.files[place] = wanted
	}
	if folder == name || found {
		source.SetString("./" + place + rest)
	}
	return nil
}

// take brings a file that the app cannot start without.
func (a *adaptation) take(ctx context.Context, named *yaml.Node, required bool) error {
	name := defaults(named.Value)
	wanted := inside(a.dir, name)
	if serverFolder.MatchString(name) || strings.Contains(name, "$") || wanted == "" {
		return unsupported("it reads " + named.Value + ", which is not in the repository")
	}
	place := a.place(name, wanted)
	for _, candidate := range append([]string{wanted}, examples(wanted)...) {
		if a.checkout.has(ctx, candidate) {
			a.app.files[place] = candidate
			named.SetString("./" + place)
			return nil
		}
	}
	if required {
		return unsupported("it reads " + named.Value + ", which is not in the repository")
	}
	named.SetString("./" + place)
	return nil
}

// place is where a file of the repository goes in the folder of the app: where the Compose file looks for it, unless that is
// above its own folder.
func (a *adaptation) place(name, wanted string) string {
	if clean := path.Clean(name); !strings.HasPrefix(clean, "..") {
		return clean
	}
	return wanted
}

// note keeps something that the app asks for beyond its own data and ports.
func (a *adaptation) note(risk types.RepositoryRisk) {
	if !slices.Contains(a.app.Risks, risk) {
		a.app.Risks = append(a.app.Risks, risk)
	}
}

// folderRisk notes what a folder of the server gives an app that reads it.
func (a *adaptation) folderRisk(source string) {
	switch {
	case engineSocket.MatchString(source) || source == "/":
		a.note(types.RepositoryRiskDocker)
	case serverFolder.MatchString(source) && !harmlessMount.MatchString(source), strings.Contains(source, ".."):
		a.note(types.RepositoryRiskFolders)
	}
}

// risks notes what a service asks for beyond its own data and ports.
func (a *adaptation) risks(settings *yaml.Node) {
	said := func(node *yaml.Node, key string) string { return given(a.settings, value(node, key)) }
	on := func(node *yaml.Node, key string) bool {
		answer := said(node, key)
		return answer != "" && answer != "false"
	}
	strong := on(settings, "privileged") || value(settings, "device_cgroup_rules") != nil
	if build := value(settings, "build"); build != nil {
		strong = strong || on(build, "privileged") || value(build, "entitlements") != nil
	}
	for _, key := range []string{"post_start", "pre_stop"} {
		strong = strong || slices.ContainsFunc(items(value(settings, key)), func(hook *yaml.Node) bool { return on(hook, "privileged") })
	}
	for _, key := range []string{"pid", "ipc", "userns_mode", "uts", "cgroup"} {
		shared := said(settings, key)
		strong = strong || shared == "host" || strings.HasPrefix(shared, "container:")
	}
	for _, added := range items(value(settings, "cap_add")) {
		strong = strong || strongRights.MatchString(strings.ToUpper(given(a.settings, added)))
	}
	for _, loose := range append(items(value(settings, "devices")), items(value(settings, "security_opt"))...) {
		strong = strong || looseRights.MatchString(cmp.Or(given(a.settings, loose), said(loose, "source")))
	}
	if strong {
		a.note(types.RepositoryRiskPrivileged)
	}
	if mode := said(settings, "network_mode"); mode == "host" || strings.HasPrefix(mode, "container:") {
		a.note(types.RepositoryRiskNetwork)
	}
	if on(settings, "use_api_socket") {
		a.note(types.RepositoryRiskDocker)
	}
	for _, other := range items(value(settings, "volumes_from")) {
		if strings.HasPrefix(given(a.settings, other), "container:") {
			a.note(types.RepositoryRiskFolders)
		}
	}
	for _, volume := range items(value(settings, "volumes")) {
		if volume.Kind == yaml.MappingNode {
			a.folderRisk(said(volume, "source"))
			continue
		}
		source, rest := cutVolume(volume.Value)
		if rest == "" {
			// A folder of the app alone, that Docker keeps by itself.
			continue
		}
		a.folderRisk(defaults(source))
		if socket := given(a.settings, text(source)); engineSocket.MatchString(socket) {
			// The other folders that a setting names are put beside the app.
			a.note(types.RepositoryRiskDocker)
		}
	}
}

// given returns what a value of the Compose file becomes with the example settings of the repository.
func given(settings map[string]string, node *yaml.Node) string {
	if node == nil || node.Kind != yaml.ScalarNode {
		return ""
	}
	written := strings.TrimSpace(node.Value)
	for range deepestDefault {
		written = settingValue.ReplaceAllStringFunc(written, func(reference string) string {
			match := settingValue.FindStringSubmatch(reference)
			return cmp.Or(settings[cmp.Or(match[1], match[4])], match[3])
		})
	}
	return written
}

// normalize writes the settings of a service in the forms that the installer reads: a mapping for its environment, and ports
// as published:inside.
func normalize(settings *yaml.Node) {
	if environment := value(settings, "environment"); environment != nil && environment.Kind == yaml.SequenceNode {
		mapping := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, item := range environment.Content {
			name, given, assigned := strings.Cut(item.Value, "=")
			if !assigned {
				// It passes a setting of the author's own session, which here is one of the .env file.
				given = "${" + name + ":-}"
			}
			set(mapping, name, text(given))
		}
		set(settings, "environment", mapping)
	}
	for _, port := range items(value(settings, "ports")) {
		if port.Kind == yaml.MappingNode {
			target, published := value(port, "target"), value(port, "published")
			if target == nil || (value(port, "mode") != nil && value(port, "mode").Value == "host") {
				continue
			}
			written := target.Value + ":" + target.Value
			if published != nil {
				written = published.Value + ":" + target.Value
			}
			if address := value(port, "host_ip"); address != nil {
				written = address.Value + ":" + written
			}
			if protocol := value(port, "protocol"); protocol != nil && protocol.Value != "tcp" {
				written += "/" + protocol.Value
			}
			*port = *text(written)
			continue
		}
		number, protocol, _ := strings.Cut(port.Value, "/")
		if number != "" && !strings.ContainsAny(number, ":$-") {
			// Docker would publish it on a random port, and change it at each start.
			written := number + ":" + number
			if protocol != "" {
				written += "/" + protocol
			}
			*port = *text(written)
		}
	}
}

// keepRunning makes what an app needs start again with the server. Authors who start their app by hand often leave that out. What
// only has a task to do stays as it is: it would do it over and over.
func keepRunning(services *yaml.Node) {
	needed := map[string]bool{}
	for _, settings := range entries(services) {
		dependencies := value(settings, "depends_on")
		for _, name := range items(dependencies) {
			needed[name.Value] = true
		}
		for name, how := range entries(dependencies) {
			if condition := value(how, "condition"); condition == nil || condition.Value != "service_completed_successfully" {
				needed[name] = true
			}
		}
	}
	finished := map[string]bool{}
	for _, settings := range entries(services) {
		for name, how := range entries(value(settings, "depends_on")) {
			if condition := value(how, "condition"); condition != nil && condition.Value == "service_completed_successfully" {
				finished[name] = true
			}
		}
	}
	for name, settings := range entries(services) {
		if value(settings, "restart") != nil || finished[name] || oneTask.MatchString(name) || value(value(settings, "deploy"), "restart_policy") != nil {
			continue
		}
		if needed[name] || len(items(value(settings, "ports"))) > 0 || background.MatchString(name) {
			set(settings, "restart", text("unless-stopped"))
		}
	}
}

// openPage lets the home network reach the page of an app that opens its ports to the server alone, as those that sit behind a
// proxy do. The other ports stay closed.
func openPage(services *yaml.Node) {
	var closed *yaml.Node
	for _, settings := range entries(services) {
		for _, port := range items(value(settings, "ports")) {
			match := loopback.FindStringSubmatch(defaults(port.Value))
			if match == nil {
				return
			}
			if closed == nil && webPort.MatchString(match[2]) {
				closed = port
			}
		}
	}
	if closed != nil {
		closed.SetString(loopback.FindStringSubmatch(defaults(closed.Value))[2])
	}
}

// brace writes every reference to a setting in its long form, the only one that the installer reads.
func brace(node *yaml.Node) {
	if node.Kind == yaml.ScalarNode && bareReference.MatchString(node.Value) {
		node.Value = bareReference.ReplaceAllStringFunc(node.Value, func(found string) string {
			if name := strings.TrimPrefix(found, "$"); !strings.HasPrefix(name, "$") {
				return "${" + name + "}"
			}
			return found
		})
	}
	for _, child := range node.Content {
		brace(child)
	}
}

// Context is what Nestor builds an image from: a folder of a repository at one commit.
func Context(repository, commit, folder string) string {
	address := repository + "#" + commit
	if folder != "" && folder != "." {
		address += ":" + folder
	}
	return address
}

// Image names the image of a service built from a commit. Its registry is one that nobody can publish to.
func Image(project, service, commit string) string {
	part := cmp.Or(strings.Trim(notName.ReplaceAllString(strings.ToLower(service), "-"), "-"), "app")
	return imageref.LocalBuildRegistry + "/" + project + "/" + part + ":" + commit[:shortCommit]
}

// examples are the names under which a repository gives an example of a file that it leaves out.
func examples(name string) []string {
	dir, base := path.Split(name)
	bare := strings.TrimPrefix(base, ".")
	var found []string
	for _, ending := range []string{"example", "sample", "dist", "template", "default"} {
		found = append(found, dir+base+"."+ending, dir+ending+"."+bare, dir+bare+"."+ending)
		if extension := path.Ext(base); extension != "" && extension != base {
			found = append(found, dir+strings.TrimSuffix(base, extension)+"."+ending+extension)
		}
	}
	return found
}

// OfServer tells whether a path only makes sense as it is on the server, such as the socket of Docker or the clock.
func OfServer(place string) bool {
	return engineSocket.MatchString(place) || strings.HasPrefix(place, "/etc/localtime") || strings.HasPrefix(place, "/etc/timezone")
}

// cutVolume tells the source of a short volume from the rest.
func cutVolume(volume string) (string, string) {
	depth := 0
	for i, r := range volume {
		switch {
		case r == '{':
			depth++
		case r == '}':
			depth--
		case r == ':' && depth == 0 && i > 1:
			return volume[:i], volume[i:]
		}
	}
	return volume, ""
}

func defaults(raw string) string {
	return valueDefault.ReplaceAllString(strings.TrimSpace(raw), "$1")
}

func unsupported(reason string) error {
	return blocked(types.RepositoryObstacleUnsupported, reason)
}

// resolve writes the aliases and the merged settings of a document out, so that each service can change on its own.
func resolve(node *yaml.Node, budget *int) (*yaml.Node, error) {
	*budget--
	if *budget < 0 {
		return nil, errors.New("the Compose file is too large")
	}
	switch {
	case node == nil:
		return nil, errors.New("the Compose file is empty")
	case node.Kind == yaml.AliasNode:
		return resolve(node.Alias, budget)
	case node.Kind == yaml.ScalarNode:
		return &yaml.Node{Kind: node.Kind, Tag: node.Tag, Style: node.Style, Value: node.Value, HeadComment: node.HeadComment, LineComment: node.LineComment}, nil
	}
	written := &yaml.Node{Kind: node.Kind, Tag: node.Tag, Style: node.Style, HeadComment: node.HeadComment, LineComment: node.LineComment, FootComment: node.FootComment}
	if node.Kind != yaml.MappingNode {
		for _, child := range node.Content {
			resolved, err := resolve(child, budget)
			if err != nil {
				return nil, err
			}
			written.Content = append(written.Content, resolved)
		}
		return written, nil
	}
	var merged []*yaml.Node
	for i := 0; i+1 < len(node.Content); i += 2 {
		resolved, err := resolve(node.Content[i+1], budget)
		if err != nil {
			return nil, err
		}
		switch {
		case node.Content[i].Tag != "!!merge" && node.Content[i].Value != "<<":
			written.Content = append(written.Content, text(node.Content[i].Value), resolved)
			written.Content[len(written.Content)-2].HeadComment = node.Content[i].HeadComment
		case resolved.Kind == yaml.SequenceNode:
			merged = append(merged, resolved.Content...)
		default:
			merged = append(merged, resolved)
		}
	}
	for _, mapping := range merged {
		for name, inherited := range entries(mapping) {
			if value(written, name) == nil {
				written.Content = append(written.Content, text(name), inherited)
			}
		}
	}
	return written, nil
}

func content(document *yaml.Node) *yaml.Node {
	if document.Kind == yaml.DocumentNode {
		if len(document.Content) == 0 {
			return nil
		}
		return document.Content[0]
	}
	return document
}

func entries(mapping *yaml.Node) func(yield func(string, *yaml.Node) bool) {
	return func(yield func(string, *yaml.Node) bool) {
		if mapping == nil || mapping.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(mapping.Content); i += 2 {
			if !yield(mapping.Content[i].Value, mapping.Content[i+1]) {
				return
			}
		}
	}
}

func items(sequence *yaml.Node) []*yaml.Node {
	if sequence == nil || sequence.Kind != yaml.SequenceNode {
		return nil
	}
	return sequence.Content
}

func value(mapping *yaml.Node, key string) *yaml.Node {
	for name, found := range entries(mapping) {
		if name == key {
			return found
		}
	}
	return nil
}

func set(mapping *yaml.Node, key string, replacement *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1] = replacement
			return
		}
	}
	mapping.Content = append(mapping.Content, text(key), replacement)
}

func remove(mapping *yaml.Node, key string) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content = slices.Delete(mapping.Content, i, i+2)
			return
		}
	}
}

func text(written string) *yaml.Node {
	node := &yaml.Node{}
	node.SetString(written)
	return node
}

func blocked(obstacle types.RepositoryObstacle, reason string) error {
	return fmt.Errorf("%w", &types.FieldError{Field: string(obstacle), Err: errors.New(reason)})
}
