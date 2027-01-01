package installer

import (
	"cmp"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"getarcane.dev/arcane/v3/internal/installer/children/origin"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	// filler fills a catalogue app: free ports, its own addresses, strong secrets, folders under the project, the
	// person's time zone and email. What it cannot guess becomes a question.
	filler struct {
		loginSecret string
		// taken are the host ports used on the server; containers the container names in use.
		taken      map[int]bool
		containers map[string]bool
		answers    map[string]string
		requested  map[string]int
		fixed      map[int]bool
		// random gives a strong secret: tests make it predictable.
		random func() string

		values  map[string]string
		inEnv   map[string]bool
		changed map[string]bool
		asked   map[string]bool
		// moves maps a host port of the template to the one Nestor chose.
		moves map[int]int

		portVars map[string]bool
		bindVars map[string]bool
		pathVars map[string]bool
		// prefixPaths are folder variables written before a sub-folder, as ${BASE_PATH}/data.
		prefixPaths map[string]bool

		// settled are the settings of an app already installed, which stay as they are: by name, or service/name in the compose file.
		settled map[string]bool
		// literals are the settings written in the compose file, and secrets those made for several services.
		literals map[string][2]*yaml.Node
		secrets  map[string]string
		appID    string
		// unsure are the secrets of other services that the app may do without.
		unsure []string

		// source is the template's compose file, which the edits apply to; lines its env file.
		source      string
		credentials *types.InstallCredentials
		main        *mainPort
		context     types.InstallContext
		order       []string
		questions   []types.InstallQuestion
		filled      []string
		ports       []types.InstallPort
		edits       []projects.ScalarEdit
		lines       []envLine
		placed      []placedPort
		urls        []urlFill

		// careful leaves an app as its author wrote it, apart from what is plainly left to fill.
		careful bool
	}

	// placedPort is a port of the app on the server, to move it again when the server turns out to use it.
	placedPort struct {
		node     *yaml.Node
		variable string
		mapping  portMapping
		host     int
	}

	// urlFill is an address Nestor filled, to fill again when a port moves.
	urlFill struct {
		apply func(string)
		value string
	}

	// mainPort is the port the app is opened at, and how sure Nestor is of it.
	mainPort struct {
		port      int
		container int
		score     int
	}

	// filledApp is a catalogue app ready to install.
	filledApp struct {
		credentials *types.InstallCredentials
		compose     string
		env         string
		url         string
		questions   []types.InstallQuestion
		filled      []string
		ports       []types.InstallPort
	}

	envLine struct {
		raw, key, value string
	}

	portMapping struct {
		node      *yaml.Node
		service   string
		ip        string
		host      string
		proto     string
		container int
	}
)

const (
	// termsKey says that the person accepts the terms of the app's publisher. Only they can, and the app stops at once without it.
	termsKey       = "EULA"
	minecraftTerms = "https://www.minecraft.net/eula"

	secretLength = 32
	alphanumeric = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

var (
	envAssign   = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)
	reference   = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::?[-?]([^}]*))?\}`)
	wholeVar    = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)(?::?[-?][^}]*)?\}$`)
	portSyntax  = regexp.MustCompile(`^(?:(\$\{[^}]*\}|\d{1,3}(?:\.\d{1,3}){3}):)?(\$\{[^}]*\}|\d+):(\$\{[^}]*\}|\d+)(/\w+)?$`)
	timezoneKey = regexp.MustCompile(`^TZ$|TIMEZONE$|TIME_ZONE$`)
	secretKey   = regexp.MustCompile(`PASSWORD|PASSWD|PASSPHRASE|_PASS$|^PASS$|SECRET|TOKEN|SALT|PEPPER|ENCRYPTION|(^|_)(KEY|APIKEY)$`)
	notSecret   = regexp.MustCompile(`_(FILE|PATH|DIR|LENGTH|LEN|ENABLED?|REQUIRED|POLICY|EXPIRY|EXPIRATION|TTL|HASH|HASHED|TYPE|MODE|URL|HOST|PORT|USER|USERNAME)$`)
	// externalKey is a key given by another service, such as SONARR_API_KEY: Nestor cannot make it up.
	externalKey = regexp.MustCompile(`(API_?KEY|_TOKEN|^TOKEN)$`)
	changeMe    = regexp.MustCompile(`(?i)change[-_ ]?(me|this)|random|^(secret|password|pass|admin|root|postgres)$`)
	// keyPrefix is a prefix the app wants on its key, such as tapi_ in tapi_replace_with_random_key.
	keyPrefix   = regexp.MustCompile(`^([a-z]+_)(replace|change)`)
	emailKey    = regexp.MustCompile(`(^|_)E?MAIL(_ADDRESS)?$`)
	urlKey      = regexp.MustCompile(`(_URL|_URI|^URL|^DOMAIN|_DOMAIN|_ORIGIN|_HOST)$`)
	adminUser   = regexp.MustCompile(`^((?:[A-Z]+_)?ADMIN_?(USER|USERNAME|LOGIN)|INITIAL_?USER(NAME)?|DEFAULT_?USER(NAME)?|LD_SUPERUSER_NAME|MINIO_ROOT_USER|RPC_USERNAME)$`)
	adminSecret = regexp.MustCompile(`ADMIN.*PASS(WORD)?$|INITIAL.*PASS(WORD)?$|DEFAULT.*PASS(WORD)?$|^PASSWORD$|^(WEB|UI|GUI|LD_SUPERUSER|MINIO_ROOT|RPC)_?PASSWORD$`)
	placeholder = regexp.MustCompile(`(?i)change[-_ ]?(me|this)|your[-_]|example\.(com|org|net)|domain\.tld|yourdomain|replace|<[^>]+>|xxxx`)
	// otherHost is an address of another app, such as http://your-sonarr-host:8989.
	otherHost = regexp.MustCompile(`(?i)^your-([a-z0-9]+)-(host|server|ip)$`)
	// media are folders the person keeps their own files in: Nestor asks where they are.
	media           = regexp.MustCompile(`MEDIA|BOOK|DOWNLOAD|MOVIE|FILM|(^|_)TV|SERIE|SHOW|MUSIC|AUDIO|PHOTO|PICTURE|LIBRARY|COMIC|MANGA|PODCAST|DOCUMENT|IMPORT|EXPORT|SOURCE|TORRENT|VIDEO|GAMES|ROMS`)
	placeholderPath = regexp.MustCompile(`^/(host/)?path/to/(.+)$`)
	folderSuffix    = regexp.MustCompile(`_(PATH|DIR|DIRECTORY|LOCATION|FOLDER|ROOT)$`)
	// notWeb are ports that are not the app's pages, by the name of their variable.
	notWeb = regexp.MustCompile(`DNS|DOT|DOH|SSH|SMTP|IMAP|POP|TORRENT|P2P|PEER|DB|REDIS|MQTT|SYSLOG|NTP|DHCP|RTMP|RTSP|STUN|TURN|SFTP|FTP`)
	// webPorts are the ports apps usually serve their pages on.
	webPorts = map[int]bool{80: true, 8080: true, 3000: true, 8000: true, 5000: true, 8081: true, 8090: true, 9000: true}
)

// newSecret is a strong random secret of letters and digits.
func newSecret() string {
	var builder strings.Builder
	limit := big.NewInt(int64(len(alphanumeric)))
	for range secretLength {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			panic(fmt.Sprintf("read random numbers: %v", err))
		}
		builder.WriteByte(alphanumeric[n.Int64()])
	}
	return builder.String()
}

func validateInstallContext(ctx types.InstallContext) error {
	for _, value := range []string{ctx.Host, ctx.TimeZone, ctx.Email, ctx.Username} {
		if strings.ContainsAny(value, "\r\n\x00") || len(value) > 256 {
			return errors.New("invalid install context")
		}
	}
	if host := strings.TrimSpace(ctx.Host); host != "" {
		if strings.ContainsAny(host, "/\\@?#: \t") {
			return errors.New("invalid host address")
		}
		if net.ParseIP(host) == nil {
			for label := range strings.SplitSeq(host, ".") {
				if label == "" || len(label) > 63 {
					return errors.New("invalid host address")
				}
			}
		}
	}
	if tz := strings.TrimSpace(ctx.TimeZone); tz != "" {
		for _, r := range tz {
			if !isSafeTimeZoneRune(r) {
				return errors.New("invalid time zone")
			}
		}
	}
	return nil
}

func isSafeTimeZoneRune(r rune) bool {
	return (r >= 'A' && r <= 'Z') ||
		(r >= 'a' && r <= 'z') ||
		(r >= '0' && r <= '9') ||
		r == '/' || r == '_' || r == '-' || r == '+' || r == '.'
}

// fill makes a catalogue app ready to install.
func (f *filler) fill(compose, env string) (*filledApp, error) {
	if err := validateInstallContext(f.context); err != nil {
		return nil, err
	}
	for _, value := range f.answers {
		if strings.ContainsAny(value, "\r\n\x00") || len(value) > 8192 {
			return nil, errors.New("invalid app setting")
		}
	}
	if f.taken == nil {
		f.taken = map[int]bool{}
	}
	if f.containers == nil {
		f.containers = map[string]bool{}
	}
	f.values, f.inEnv, f.changed, f.asked, f.moves = map[string]string{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[int]int{}
	f.portVars, f.bindVars, f.pathVars, f.prefixPaths = map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	// The community PatchMon template uses separate literal placeholders for the same database and Redis secrets.
	if f.appID == "patchmon" && strings.Contains(compose, "ghcr.io/patchmon/patchmon-backend:") {
		compose = strings.NewReplacer(
			"POSTGRES_PASSWORD: #", "POSTGRES_PASSWORD: ${POSTGRES_PASSWORD} #",
			"REPLACE_YOUR_POSTGRES_PASSWORD_HERE", "${POSTGRES_PASSWORD}",
			"your-redis-password-here", "${REDIS_PASSWORD}",
			"SERVER_HOST: localhost", "SERVER_HOST: ${SERVER_HOST}",
			"SERVER_PORT: 3000", "SERVER_PORT: ${WEB_PORT:-8114}",
			"http://localhost:3000", "http://localhost:8114",
			"\"8114:3000\"", "\"${WEB_PORT:-8114}:3000\"",
		).Replace(compose)
		if f.context.Host != "" && f.answers["SERVER_HOST"] == "" {
			f.set("SERVER_HOST", f.context.Host)
			f.order = append(f.order, "SERVER_HOST")
		}
	}
	compose = withFirstAccount(f.appID, compose)
	f.source = compose
	lines := parseEnv(env)
	f.lines = lines
	for _, line := range lines {
		if line.key != "" {
			f.values[line.key], f.inEnv[line.key] = line.value, true
			f.order = append(f.order, line.key)
		}
	}

	var document yaml.Node
	if err := yaml.Unmarshal([]byte(compose), &document); err != nil {
		return nil, fmt.Errorf("read the app's compose file: %w", err)
	}
	required := map[string]string{}
	f.collectReferences(&document)
	if f.careful {
		f.readRequired(&document, required)
	}
	mappings, environments := f.scanServices(&document, compose)
	f.literals, f.secrets = environments, map[string]string{}

	if err := f.placePorts(mappings, compose); err != nil {
		return nil, err
	}
	for name := range f.bindVars {
		if value := f.values[name]; value == "" || value == "127.0.0.1" || value == "localhost" {
			f.set(name, "0.0.0.0")
		}
	}
	for _, key := range f.order {
		if !f.portVars[key] && !f.bindVars[key] && !f.settled[key] {
			f.decide(key, f.values[key])
		}
	}
	f.fillComposeEnvironment(environments, compose)
	if f.careful {
		f.settle(required)
	}

	if account := f.account(); account != nil {
		f.credentials.Username = account.Username
	}
	return f.output(), nil
}

// output is the app as filled so far.
func (f *filler) output() *filledApp {
	return &filledApp{
		compose:     string(projects.ApplyScalarEdits([]byte(f.source), f.edits)),
		env:         f.renderEnv(f.lines),
		url:         f.appURL(),
		credentials: f.credentials,
		questions:   f.questions,
		filled:      f.filled,
		ports:       f.ports,
	}
}

// repick moves the app off a port the server turned out to use, along with the addresses that named it. It tells
// whether the app had that port.
func (f *filler) repick(port int) bool {
	f.taken[port] = true
	next := 0
	for i := range f.placed {
		placed := &f.placed[i]
		if placed.host != port {
			continue
		}
		if next == 0 {
			next = f.freePort(port + 1)
		}
		placed.host = next
		if placed.variable != "" {
			f.set(placed.variable, strconv.Itoa(next))
		} else {
			f.edit(placed.node, f.literalPort(placed.mapping, next), f.source)
		}
	}
	if next == 0 {
		return false
	}
	for wanted, chosen := range f.moves {
		if chosen == port {
			f.moves[wanted] = next
		}
	}
	for i := range f.ports {
		if f.ports[i].Host == port {
			f.ports[i].Host, f.ports[i].Moved = next, true
		}
	}
	if f.main != nil && f.main.port == port {
		f.main.port = next
	}
	for _, filled := range f.urls {
		if address, ok := f.addressFor(filled.value); ok {
			filled.apply(address)
		}
	}
	return true
}

// collectReferences notes the variables the compose file uses with their defaults, for those the env file lacks.
func (f *filler) collectReferences(node *yaml.Node) {
	if node.Kind == yaml.ScalarNode {
		for _, match := range reference.FindAllStringSubmatch(node.Value, -1) {
			if _, known := f.values[match[1]]; !known {
				f.values[match[1]] = match[2]
				f.order = append(f.order, match[1])
			}
		}
	}
	for _, child := range node.Content {
		f.collectReferences(child)
	}
}

// scanServices reads each service's ports, folders, settings and container name.
func (f *filler) scanServices(document *yaml.Node, compose string) (mappings []portMapping, environments map[string][2]*yaml.Node) {
	environments = map[string][2]*yaml.Node{}
	services := mapValue(rootMapping(document), "services")
	if services == nil || services.Kind != yaml.MappingNode {
		return nil, environments
	}
	for i := 0; i+1 < len(services.Content); i += 2 {
		name, service := services.Content[i].Value, services.Content[i+1]
		if ports := mapValue(service, "ports"); ports != nil && ports.Kind == yaml.SequenceNode {
			for _, item := range ports.Content {
				if mapping, ok := f.readPort(name, item); ok {
					mappings = append(mappings, mapping)
				}
			}
		}
		if volumes := mapValue(service, "volumes"); volumes != nil && volumes.Kind == yaml.SequenceNode {
			for _, item := range volumes.Content {
				f.readVolume(item, compose)
			}
		}
		if environment := mapValue(service, "environment"); environment != nil && environment.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(environment.Content); j += 2 {
				environments[name+"/"+environment.Content[j].Value] = [2]*yaml.Node{environment.Content[j], environment.Content[j+1]}
			}
		}
		if containerName := mapValue(service, "container_name"); containerName != nil && containerName.Kind == yaml.ScalarNode {
			f.freeContainerName(containerName, compose)
		}
	}
	return mappings, environments
}

func (f *filler) readPort(service string, item *yaml.Node) (portMapping, bool) {
	if item.Kind != yaml.ScalarNode {
		return portMapping{}, false
	}
	match := portSyntax.FindStringSubmatch(strings.TrimSpace(item.Value))
	if match == nil {
		return portMapping{}, false
	}
	containerText := match[3]
	if variable := wholeVar.FindStringSubmatch(containerText); variable != nil {
		// The app listens on the port it is published at, such as ${APP_PORT:-8080}:${APP_PORT:-8080}.
		containerText = f.values[variable[1]]
	}
	container, err := strconv.Atoi(strings.TrimSpace(containerText))
	if err != nil {
		return portMapping{}, false
	}
	if f.careful {
		return f.settledPort(item, service, match, container), true
	}
	if variable := wholeVar.FindStringSubmatch(match[1]); variable != nil {
		f.bindVars[variable[1]] = true
	}
	if variable := wholeVar.FindStringSubmatch(match[2]); variable != nil {
		f.portVars[variable[1]] = true
	}
	return portMapping{node: item, service: service, ip: match[1], host: match[2], container: container, proto: match[4]}, true
}

// readVolume notes the folder variables of a volume, and puts the template's example folders under the project.
func (f *filler) readVolume(item *yaml.Node, compose string) {
	if item.Kind != yaml.ScalarNode {
		return
	}
	source := volumeSource(item.Value)
	if variable := reference.FindStringSubmatchIndex(source); len(variable) > 3 && variable[0] == 0 {
		name := source[variable[2]:variable[3]]
		f.pathVars[name] = true
		if rest := source[variable[1]:]; strings.HasPrefix(rest, "/") {
			f.prefixPaths[name] = true
		}
		return
	}
	if match := placeholderPath.FindStringSubmatch(source); match != nil {
		f.edit(item, "./"+match[2]+item.Value[len(source):], compose)
	}
}

// freeContainerName gives the app's container another name when one is taken, such as « adguard-home-2 ».
func (f *filler) freeContainerName(node *yaml.Node, compose string) {
	name := node.Value
	if !f.containers[name] || reference.MatchString(name) {
		return
	}
	for n := 2; ; n++ {
		if candidate := fmt.Sprintf("%s-%d", name, n); !f.containers[candidate] {
			f.containers[candidate] = true
			f.edit(node, candidate, compose)
			return
		}
	}
}

func (f *filler) reservePorts(mappings []portMapping) (map[string]int, error) {
	f.fixed = map[int]bool{}
	overrides := map[string]int{}
	for _, mapping := range mappings {
		key := mapping.service + ":" + strconv.Itoa(mapping.container)
		if desired, ok := f.requested[key]; ok {
			if previous, exists := overrides[mapping.host]; exists {
				if previous != desired {
					return nil, fmt.Errorf("conflicting port choices for %s", key)
				}
				continue
			}
			if desired < 1 || desired > 65535 || f.taken[desired] {
				return nil, fmt.Errorf("port %d is already allocated or invalid", desired)
			}
			f.fixed[desired] = true
			f.taken[desired] = true
			overrides[mapping.host] = desired
		}
	}
	return overrides, nil
}

// placePorts gives each port of the app a free port of the server, the template's own when it is free.
func (f *filler) placePorts(mappings []portMapping, compose string) error {
	overrides, err := f.reservePorts(mappings)
	if err != nil {
		return err
	}
	chosenVar := map[string]int{}
	for _, mapping := range mappings {
		var host int
		var moved bool
		if variable := wholeVar.FindStringSubmatch(mapping.host); variable != nil {
			name := variable[1]
			if chosen, done := chosenVar[name]; done {
				host = chosen
			} else {
				wanted, parseErr := strconv.Atoi(strings.TrimSpace(f.values[name]))
				if parseErr != nil || wanted <= 0 {
					wanted = mapping.container
				}
				host = overrides[mapping.host]
				if host == 0 {
					host = f.freePort(wanted)
				}
				chosenVar[name] = host
				moved = host != wanted
				f.moves[wanted] = host
				if host != wanted || !f.inEnv[name] {
					f.set(name, strconv.Itoa(host))
				}
			}
			if mapping.ip == "127.0.0.1" && !f.careful {
				// Reachable from the home network, not from the server alone.
				f.edit(mapping.node, strings.TrimPrefix(mapping.node.Value, "127.0.0.1:"), compose)
			}
			f.placed = append(f.placed, placedPort{variable: name, mapping: mapping, host: host})
			f.scorePort(name, host, mapping)
		} else {
			wanted, _ := strconv.Atoi(mapping.host)
			if chosen, done := f.moves[wanted]; done {
				host = chosen
			} else {
				host = overrides[mapping.host]
				if host == 0 {
					host = f.freePort(wanted)
				}
				f.moves[wanted] = host
			}
			moved = host != wanted
			if moved || mapping.ip == "127.0.0.1" && !f.careful {
				f.edit(mapping.node, f.literalPort(mapping, host), compose)
			}
			f.placed = append(f.placed, placedPort{node: mapping.node, mapping: mapping, host: host})
			f.scorePort("", host, mapping)
		}
		port := types.InstallPort{Service: mapping.service, Host: host, Container: mapping.container, Moved: moved}
		if !slices.ContainsFunc(f.ports, func(p types.InstallPort) bool {
			return p.Service == port.Service && p.Host == port.Host && p.Container == port.Container
		}) {
			f.ports = append(f.ports, port)
		}
	}
	return nil
}

// freePort is the wanted port when the server does not use it, else the next free one.
func (f *filler) freePort(wanted int) int {
	port := wanted
	for f.taken[port] && port < 65535 {
		port++
	}
	f.taken[port] = true
	return port
}

// scorePort keeps the port that most looks like the app's pages.
func (f *filler) scorePort(variable string, host int, mapping portMapping) {
	container := mapping.container
	if f.careful && (mapping.ip == "127.0.0.1" || mapping.proto == "/udp") {
		return
	}
	switch container {
	case 21, 22, 25, 53, 67, 68, 123, 853, 1025, 2022, 3306, 5432, 6379, 7777, 25565, 51820:
		return
	}
	score := 1
	switch {
	case (f.appID == "nextcloud" && container == 8080) || (f.appID == "zoraxy" && container == 8000):
		score = 12
	case variable != "" && notWeb.MatchString(variable):
		score = 0
	case variable == "ADMIN_PORT" || variable == "CONSOLE_PORT":
		score = 11
	case variable == "APP_PORT":
		score = 10
	case strings.Contains(variable, "SETUP"):
		score = 9
	case strings.Contains(variable, "WEB") || strings.Contains(variable, "UI"):
		score = 8
	case strings.Contains(variable, "HTTP") && !strings.Contains(variable, "HTTPS"):
		score = 7
	case variable == "PORT":
		score = 6
	case webPorts[container]:
		score = 5
	}
	if f.main == nil || score > f.main.score {
		f.main = &mainPort{port: host, container: container, score: score}
	}
}

// decide fills one variable of the env file.
func (f *filler) decide(key, value string) {
	if key == termsKey && !strings.EqualFold(value, "true") && !strings.EqualFold(f.answers[key], "true") {
		terms := ""
		if strings.Contains(f.source, "minecraft") {
			terms = minecraftTerms
		}
		f.ask(key, "terms", "", terms, true)
		return
	}
	if answer := strings.TrimSpace(f.answers[key]); answer != "" {
		if secretKey.MatchString(key) {
			// A person's password can intentionally include leading and trailing spaces.
			answer = f.answers[key]
		}
		f.set(key, answer)
		return
	}
	switch {
	case timezoneKey.MatchString(key):
		if f.context.TimeZone != "" && value != f.context.TimeZone {
			f.set(key, f.context.TimeZone)
			f.filled = append(f.filled, key)
		}
	case f.pathVars[key]:
		f.folder(key, value)
	case strings.HasPrefix(key, "HASHED_"):
		return
	case f.careful && f.decideCarefully(key, value, func(filled string) { f.set(key, filled) }):
		return
	case secretKey.MatchString(key) && !notSecret.MatchString(key):
		f.secret(key, value, func(secret string) { f.set(key, secret) })
	case emailKey.MatchString(key) && (value == "" || placeholder.MatchString(value)):
		f.email(key, value, func(email string) { f.set(key, email) })
	case urlKey.MatchString(key):
		f.address(key, value, func(address string) { f.set(key, address) })
	case adminUser.MatchString(key) && value == "":
		f.set(key, cmp.Or(f.context.Username, "admin"))
	case placeholder.MatchString(value):
		f.ask(key, "text", "", value, false)
	}
}

// folder puts the app's own data under its project, and asks where the person's files are.
func (f *filler) folder(key, value string) {
	// Templates name their own folder after the app, such as /data/compose/audiobookshelf: that is no media folder.
	if media.MatchString(key) || (!strings.HasPrefix(value, "/data/compose/") && media.MatchString(strings.ToUpper(value))) {
		suggestion := value
		if !strings.HasPrefix(value, "./") {
			suggestion = "./" + strings.ToLower(strings.ReplaceAll(folderSuffix.ReplaceAllString(key, ""), "_", "-"))
		}
		if f.ask(key, "folder", suggestion, value, false) {
			f.set(key, suggestion)
		}
		return
	}
	if value == "." || strings.HasPrefix(value, "./") || strings.HasPrefix(value, "../") || f.careful && origin.OfServer(value) {
		return
	}
	if f.prefixPaths[key] {
		f.set(key, ".")
	} else {
		f.set(key, "./"+strings.ToLower(strings.ReplaceAll(folderSuffix.ReplaceAllString(key, ""), "_", "-")))
	}
	f.filled = append(f.filled, key)
}

// secret makes a strong secret, unless it is a key another service gives: then the person gives it.
func (f *filler) secret(key, value string, apply func(string)) {
	if reference.MatchString(value) {
		return
	}
	if externalKey.MatchString(key) && !changeMe.MatchString(value) {
		f.ask(key, "secret", "", value, false)
		return
	}
	secret := f.random()
	if prefix := keyPrefix.FindStringSubmatch(value); prefix != nil {
		secret = prefix[1] + secret
	}
	if strings.HasPrefix(strings.ToLower(value), "base64:") {
		// Laravel apps take a base64 key of 32 bytes.
		secret = "base64:" + base64.StdEncoding.EncodeToString([]byte(secret))
	}
	apply(secret)
	f.filled = append(f.filled, key)
	if adminSecret.MatchString(key) && f.credentials == nil {
		f.loginSecret = key
		f.credentials = &types.InstallCredentials{Password: secret}
	}
}

func (f *filler) email(key, value string, apply func(string)) {
	if f.context.Email != "" {
		apply(f.context.Email)
		f.filled = append(f.filled, key)
		return
	}
	f.ask(key, "email", "", value, value == "")
}

// address points the app's own addresses at the server, and asks for those of other apps.
func (f *filler) address(key, value string, apply func(string)) {
	if f.context.Host == "" || value == "" || reference.MatchString(value) || f.careful && !f.ownAddress(value) {
		return
	}
	if parsed, err := url.Parse(value); err == nil && parsed.Host != "" {
		if match := otherHost.FindStringSubmatch(parsed.Hostname()); len(match) > 1 && !strings.Contains(strings.ToLower(f.appID), strings.ToLower(match[1])) {
			f.ask(key, "url", "", value, false)
			return
		}
	}
	address, ok := f.addressFor(value)
	if !ok {
		return
	}
	apply(address)
	f.filled = append(f.filled, key)
	f.urls = append(f.urls, urlFill{value: value, apply: apply})
}

// addressFor is the server's address for one of the app's own addresses, such as http://localhost:3000/api.
func (f *filler) addressFor(value string) (string, bool) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		// A bare domain, such as DOMAIN=vw.domain.tld.
		return f.context.Host, placeholder.MatchString(value)
	}
	host := parsed.Hostname()
	local := host == "localhost" || host == "127.0.0.1" || host == "0.0.0.0"
	if !local && !placeholder.MatchString(host) {
		return "", false
	}
	port := 0
	if parsed.Port() != "" {
		port, _ = strconv.Atoi(parsed.Port())
		if moved, ok := f.moves[port]; ok {
			port = moved
		}
	} else if f.main != nil {
		port = f.main.port
	}
	parsed.Scheme = "http"
	parsed.Host = f.context.Host
	if port > 0 {
		parsed.Host += ":" + strconv.Itoa(port)
	}
	return parsed.String(), true
}

// fillComposeEnvironment fills the settings written in the compose file itself, such as DOMAIN: https://vw.domain.tld.
func (f *filler) fillComposeEnvironment(environments map[string][2]*yaml.Node, compose string) {
	keys := make([]string, 0, len(environments))
	for key := range environments {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, entry := range keys {
		pair := environments[entry]
		key, node := pair[0].Value, pair[1]
		if node.Kind != yaml.ScalarNode || reference.MatchString(node.Value) || f.settled[entry] {
			continue
		}
		apply := func(value string) { f.edit(node, value, compose) }
		value := node.Value
		switch {
		case strings.TrimSpace(f.answers[key]) != "":
			answer := strings.TrimSpace(f.answers[key])
			if secretKey.MatchString(key) {
				answer = f.answers[key]
			}
			// Literal Compose values go through interpolation, unlike the already resolved template variables.
			apply(strings.ReplaceAll(answer, "$", "$$"))
		case timezoneKey.MatchString(key) && f.context.TimeZone != "":
			apply(f.context.TimeZone)
		case f.careful && (value == "" || f.decideCarefully(key, value, apply)):
		case secretKey.MatchString(key) && !notSecret.MatchString(key) && (value == "" || changeMe.MatchString(value) || placeholder.MatchString(value)):
			f.secret(key, value, apply)
		case emailKey.MatchString(key) && placeholder.MatchString(value):
			f.email(key, value, apply)
		case urlKey.MatchString(key):
			f.address(key, value, apply)
		}
	}
}

// ask notes a question, once; it tells whether the template's value is to be replaced by the default meanwhile.
func (f *filler) ask(key, kind, suggestion, example string, required bool) bool {
	if f.asked[key] {
		return false
	}
	f.asked[key] = true
	hint := ""
	if kind != "secret" && example != suggestion {
		hint = example
	}
	f.questions = append(f.questions, types.InstallQuestion{Key: key, Kind: kind, Default: suggestion, Hint: hint, Required: required})
	return suggestion != ""
}

func (f *filler) set(key, value string) {
	if f.values[key] != value {
		f.values[key] = value
		f.changed[key] = true
	}
}

// edit changes a value of the compose file; a value edited again keeps its last edit.
func (f *filler) edit(node *yaml.Node, value, compose string) {
	if node.Tag == "!!null" && node.Value == "" {
		lines := strings.SplitAfter(compose, "\n")
		if node.Line > 0 && node.Line <= len(lines) {
			line := lines[node.Line-1]
			i := strings.IndexByte(line, ':')
			if i >= 0 && (strings.HasPrefix(strings.TrimSpace(line[i+1:]), "#") || strings.TrimSpace(line[i+1:]) == "") {
				offset := len(strings.Join(lines[:node.Line-1], "")) + i + 1
				f.edits = append(f.edits, projects.ScalarEdit{Start: offset, End: offset, Text: []byte(" " + strconv.Quote(value))})
			}
		}
		return
	}
	edit, err := projects.NewScalarEdit([]byte(compose), node, value)
	if err != nil {
		return
	}
	f.edits = slices.DeleteFunc(f.edits, func(other projects.ScalarEdit) bool { return other.Start == edit.Start })
	f.edits = append(f.edits, edit)
}

// literalPort keeps explicit interface restrictions when the published port changes.
func (f *filler) literalPort(mapping portMapping, host int) string {
	prefix := ""
	if mapping.ip != "" && (mapping.ip != "127.0.0.1" || f.careful) {
		prefix = mapping.ip + ":"
	}
	return prefix + strconv.Itoa(host) + ":" + strconv.Itoa(mapping.container) + mapping.proto
}

// settings only includes template variables. Generated secrets and connection strings never go back to the catalogue.
func (f *filler) settings() []types.InstallSetting {
	result := []types.InstallSetting{}
	seen := map[string]bool{}
	for _, key := range f.order {
		if seen[key] || f.asked[key] || f.portVars[key] || f.bindVars[key] {
			continue
		}
		seen[key] = true
		value := f.values[key]
		kind := "text"
		switch {
		case secretKey.MatchString(key) || strings.Contains(key, "CREDENTIAL") || strings.Contains(key, "DSN") || strings.ContainsAny(value, "@$") || strings.Contains(value, "://") || len(value) > 150:
			kind, value = "secret", ""
		case f.pathVars[key]:
			kind = "folder"
		case value == "true" || value == "false":
			kind = "toggle"
		}
		result = append(result, types.InstallSetting{Key: key, Kind: kind, Value: value})
	}
	return result
}

// appURL is the address the app is opened at.
func (f *filler) appURL() string {
	if f.context.Host == "" || f.appID == "satisfactory-server" {
		return ""
	}
	if f.appID == "home-assistant" && strings.Contains(f.source, "network_mode: host") {
		return "http://" + f.context.Host + ":8123"
	}
	if f.main == nil || f.main.score == 0 {
		return ""
	}
	scheme := "http"
	if f.main.container == 443 || f.main.container == 8443 && f.appID != "code-server" || f.main.container == 8080 && f.appID == "nextcloud" {
		scheme = "https"
	}
	path := map[string]string{"pi-hole": "/admin/", "sftpgo": "/web/admin", "plex": "/web/"}
	return scheme + "://" + f.context.Host + ":" + strconv.Itoa(f.main.port) + path[f.appID]
}

// renderEnv writes the env file back, with the filled values; the variables the compose file alone named come last.
func (f *filler) renderEnv(lines []envLine) string {
	var builder strings.Builder
	for _, line := range lines {
		if line.key != "" && f.changed[line.key] {
			builder.WriteString(line.key + "=" + envValue(f.values[line.key]) + "\n")
		} else {
			builder.WriteString(line.raw + "\n")
		}
	}
	var added []string
	for _, key := range f.order {
		if !f.inEnv[key] && f.changed[key] {
			added = append(added, key+"="+envValue(f.values[key]))
		}
	}
	if len(added) > 0 {
		builder.WriteString("\n# Filled by Nestor\n" + strings.Join(added, "\n") + "\n")
	}
	return builder.String()
}

func parseEnv(content string) []envLine {
	var lines []envLine
	for raw := range strings.Lines(content) {
		raw = strings.TrimRight(raw, "\r\n")
		match := envAssign.FindStringSubmatch(raw)
		if match == nil {
			lines = append(lines, envLine{raw: raw})
			continue
		}
		lines = append(lines, envLine{raw: raw, key: match[1], value: envUnquote(match[2])})
	}
	return lines
}

// envUnquote reads a value of an env file: quoted, or bare up to an inline comment.
func envUnquote(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') {
		if end := strings.IndexByte(value[1:], value[0]); end >= 0 {
			return value[1 : end+1]
		}
	}
	if i := strings.Index(value, " #"); i >= 0 {
		value = value[:i]
	}
	return strings.TrimSpace(value)
}

// envValue writes a value of an env file, stripping line breaks and quoting spaces or special signs.
func envValue(value string) string {
	value = strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(value)
	if strings.ContainsAny(value, " \t#\"'$\\") {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `$$`).Replace(value) + `"`
	}
	return value
}

// volumeSource is the host side of a short volume, such as ${BASE_PATH}/data in ${BASE_PATH}/data:/data.
func volumeSource(volume string) string {
	depth := 0
	for i, r := range volume {
		switch {
		case r == '{':
			depth++
		case r == '}':
			depth--
		case r == ':' && depth == 0:
			return volume[:i]
		}
	}
	return volume
}

func rootMapping(document *yaml.Node) *yaml.Node {
	if document.Kind == yaml.DocumentNode && len(document.Content) > 0 {
		return document.Content[0]
	}
	return document
}

func mapValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}
