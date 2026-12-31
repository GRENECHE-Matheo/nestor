package origin

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/command"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"go.yaml.in/yaml/v4"

	"getarcane.dev/types/v3"
)

type (
	// stage is a part of a Dockerfile that makes an image of its own.
	stage struct {
		name  string
		from  string
		nodes []*parser.Node
	}

	// picture is what a Dockerfile tells of the image it makes.
	picture struct {
		env     map[string]string
		base    string
		command string
		script  string
		ports   []string
		volumes []string
	}

	knownPort struct {
		pattern *regexp.Regexp
		port    string
	}
)

const (
	// PortKey and KeepKey are the questions that a Dockerfile leaves open: where the app answers, and what it writes.
	PortKey = "NESTOR_PORT"
	KeepKey = "NESTOR_KEEP"

	// longestFile bounds what is read of a file of the repository.
	longestFile = 1 << 20
	defaultPort = "3000"
)

var (
	dockerVariable = regexp.MustCompile(`\$(?:\{([A-Za-z_]\w*)(?::?[-+]([^}]*))?\}|([A-Za-z_]\w*))`)
	exposedPort    = regexp.MustCompile(`^(\d{1,5})(?:/(tcp|udp))?$`)
	commandPort    = regexp.MustCompile(`(?:--port[ =]|--bind[ =][\w.:\[\]]*:|(?:^| )-p[ =]?|0\.0\.0\.0:|(?:^| )PORT=|--server\.port[ =]|--listen[ =][\w.]*:)(\d{2,5})\b`)
	dataFolder     = regexp.MustCompile(`(^|/)(data|database|db|storage|uploads?|config|instance|persist(ent)?)$`)
	madeFolders    = regexp.MustCompile(`\bmkdir\s+((?:-\S+\s+)*)([^&|;]+)`)
	notName        = regexp.MustCompile(`[^a-z0-9]+`)

	// Images that say themselves on which port they answer, and commands whose port is known.
	basePorts = []knownPort{
		{pattern: regexp.MustCompile(`(^|/)nginx-unprivileged(:|$)`), port: "8080"},
		{pattern: regexp.MustCompile(`(^|/)(nginx|httpd|caddy)(:|$)|(^|/)php:.*apache`), port: "80"},
	}
	commandPorts = []knownPort{
		{pattern: regexp.MustCompile(`\bstreamlit\b`), port: "8501"},
		{pattern: regexp.MustCompile(`\bgradio\b`), port: "7860"},
		{pattern: regexp.MustCompile(`\b(uvicorn|gunicorn|hypercorn|daphne|fastapi|manage\.py)\b`), port: "8000"},
		{pattern: regexp.MustCompile(`\bflask\b`), port: "5000"},
		{pattern: regexp.MustCompile(`\bvite\b`), port: "4173"},
		{pattern: regexp.MustCompile(`\.jar\b|\bcatalina`), port: "8080"},
	}
)

// readDockerfile tells what the image of a Dockerfile opens and keeps. A target is the stage to stop at.
func readDockerfile(content []byte, target string) (picture, error) {
	parsed, err := parser.Parse(bytes.NewReader(content))
	if err != nil {
		return picture{}, fmt.Errorf("read the Dockerfile: %w", err)
	}
	arguments := map[string]string{}
	var stages []stage
	for _, node := range parsed.AST.Children {
		args := words(node)
		switch name := strings.ToLower(node.Value); {
		case name == command.From && len(args) > 0:
			begun := stage{from: expand(args[0], arguments)}
			if len(args) == 3 && strings.EqualFold(args[1], "as") {
				begun.name = strings.ToLower(args[2])
			}
			stages = append(stages, begun)
		case len(stages) > 0:
			last := &stages[len(stages)-1]
			last.nodes = append(last.nodes, node)
		case name == command.Arg:
			readArguments(args, arguments)
		}
	}
	if len(stages) == 0 {
		return picture{}, errors.New("the Dockerfile makes no image")
	}
	wanted := len(stages) - 1
	if named := slices.IndexFunc(stages, func(s stage) bool { return target != "" && s.name == strings.ToLower(target) }); named >= 0 {
		wanted = named
	}
	return develop(stages, wanted), nil
}

// develop follows a stage from the image it starts from, which may be an earlier stage.
func develop(stages []stage, index int) picture {
	made := picture{base: stages[index].from, env: map[string]string{}}
	if earlier := slices.IndexFunc(stages[:index], func(s stage) bool {
		return s.name != "" && s.name == strings.ToLower(stages[index].from)
	}); earlier >= 0 {
		made = develop(stages, earlier)
	}
	// The arguments of a build are known to its stage alone, and are not settings of the image.
	known := maps.Clone(made.env)
	for _, node := range stages[index].nodes {
		args := words(node)
		switch strings.ToLower(node.Value) {
		case command.Arg:
			readArguments(args, known)
		case command.Env:
			// Each one is a name, a value and what separates them.
			for i := 0; i+1 < len(args); i += 3 {
				made.env[args[i]] = expand(unquoted(args[i+1]), known)
				known[args[i]] = made.env[args[i]]
			}
		case command.Expose:
			for _, port := range args {
				made.ports = append(made.ports, expand(port, known))
			}
		case command.Volume:
			for _, volume := range args {
				made.volumes = append(made.volumes, path.Clean("/"+expand(volume, known)))
			}
		case command.Run:
			made.script += strings.Join(args, " ") + "\n"
		case command.Entrypoint:
			made.command = expand(strings.Join(args, " "), known)
		case command.Cmd:
			made.command += " " + expand(strings.Join(args, " "), known)
		}
	}
	return made
}

func words(node *parser.Node) []string {
	var found []string
	for next := node.Next; next != nil; next = next.Next {
		found = append(found, next.Value)
	}
	return found
}

func readArguments(args []string, into map[string]string) {
	for _, argument := range args {
		if name, value, given := strings.Cut(argument, "="); given {
			into[name] = expand(unquoted(value), into)
		}
	}
}

func unquoted(value string) string {
	if len(value) > 1 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

func expand(value string, known map[string]string) string {
	return dockerVariable.ReplaceAllStringFunc(value, func(reference string) string {
		match := dockerVariable.FindStringSubmatch(reference)
		return cmp.Or(known[cmp.Or(match[1], match[3])], match[2])
	})
}

// published returns the ports to open, as the Compose file writes them.
func (p picture) published() []string {
	var ports []string
	for _, exposed := range p.ports {
		match := exposedPort.FindStringSubmatch(exposed)
		if match == nil {
			continue
		}
		port := match[1] + ":" + match[1]
		if match[2] == "udp" {
			port += "/udp"
		}
		if !slices.Contains(ports, port) {
			ports = append(ports, port)
		}
	}
	if len(ports) == 0 {
		for _, known := range basePorts {
			if known.pattern.MatchString(p.base) {
				return []string{known.port + ":" + known.port}
			}
		}
	}
	return ports
}

// likelyPort guesses where the app answers when its Dockerfile does not say.
func (p picture) likelyPort() string {
	if port := p.env["PORT"]; exposedPort.MatchString(port) {
		return port
	}
	if match := commandPort.FindStringSubmatch(p.command); match != nil {
		return match[1]
	}
	for _, known := range commandPorts {
		if known.pattern.MatchString(p.command) {
			return known.port
		}
	}
	return defaultPort
}

// likelyFolder guesses the folder that the app writes to when its Dockerfile declares none. Nothing kept means that the
// data goes with the next version.
func (p picture) likelyFolder() string {
	for _, name := range slices.Sorted(maps.Keys(p.env)) {
		if value := p.env[name]; strings.HasPrefix(value, "/") && dataFolder.MatchString(path.Clean(value)) {
			return path.Clean(value)
		}
	}
	for _, made := range madeFolders.FindAllStringSubmatch(p.script, -1) {
		for folder := range strings.FieldsSeq(made[2]) {
			if strings.HasPrefix(folder, "/") && dataFolder.MatchString(path.Clean(folder)) {
				return path.Clean(folder)
			}
		}
	}
	return ""
}

// describe writes the Compose file of an app whose repository holds a Dockerfile alone, and asks what it does not tell.
func (p picture) describe(name string, build map[string]any, hasSettings bool, answers map[string]string) (*yaml.Node, []types.InstallQuestion, error) {
	service := map[string]any{"build": build, "restart": "unless-stopped"}
	var questions []types.InstallQuestion

	ports := p.published()
	if len(ports) == 0 {
		likely := p.likelyPort()
		questions = append(questions, types.InstallQuestion{Key: PortKey, Kind: "port", Default: likely})
		// An app without a page, such as a bot, opens nothing.
		if port, err := strconv.Atoi(cmp.Or(strings.TrimSpace(answers[PortKey]), likely)); err != nil || port < 0 || port > 65535 {
			return nil, nil, fmt.Errorf("%q is not a port", answers[PortKey])
		} else if port > 0 {
			ports = []string{fmt.Sprintf("%d:%d", port, port)}
		}
	}
	if len(ports) > 0 {
		service["ports"] = ports
	}

	folders := slices.Clone(p.volumes)
	if len(folders) == 0 {
		likely := p.likelyFolder()
		questions = append(questions, types.InstallQuestion{Key: KeepKey, Kind: "keep", Default: likely, Hint: "/app/data"})
		if folder := cmp.Or(strings.TrimSpace(answers[KeepKey]), likely); folder != "" {
			folders = []string{path.Clean("/" + folder)}
		}
	}
	volumes, mounts := map[string]any{}, []string{}
	for _, folder := range slices.Compact(slices.Sorted(slices.Values(folders))) {
		if folder == "/" || strings.ContainsAny(folder, ":\n\r") {
			return nil, nil, fmt.Errorf("%q is not a folder of the app", folder)
		}
		volume := cmp.Or(strings.Trim(notName.ReplaceAllString(strings.ToLower(folder), "-"), "-"), "data")
		if _, taken := volumes[volume]; taken {
			volume += "-" + strconv.Itoa(len(volumes))
		}
		volumes[volume] = map[string]any{}
		mounts = append(mounts, volume+":"+folder)
	}
	if len(mounts) > 0 {
		service["volumes"] = mounts
	}
	if hasSettings {
		service["env_file"] = []string{".env"}
	}

	document := map[string]any{"services": map[string]any{name: service}}
	if len(volumes) > 0 {
		document["volumes"] = volumes
	}
	content, err := yaml.Marshal(document)
	if err != nil {
		return nil, nil, fmt.Errorf("write the Compose file: %w", err)
	}
	var node yaml.Node
	if err = yaml.Unmarshal(content, &node); err != nil {
		return nil, nil, fmt.Errorf("read the Compose file: %w", err)
	}
	return &node, questions, nil
}
