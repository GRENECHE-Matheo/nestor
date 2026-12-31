package installer

import (
	"cmp"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// The apps of the catalogue were made to be filled. One from a repository is as its author wrote it: Nestor changes what is
// plainly an example, asks for what is empty, and leaves the rest, which may hold together in ways it cannot see.

// mostUnsure bounds the questions about settings left empty.
const mostUnsure = 5

var (
	requiredReference = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:?)\?([^}]*)\}`)
	// ownSecret names the secrets that an app makes up for itself. The others come from another service.
	ownSecret = regexp.MustCompile(`^((APP|JWT|SESSION|COOKIE|AUTH|NEXTAUTH|BETTER_AUTH|ENCRYPTION|SIGNING|CSRF|DJANGO|FLASK|LARAVEL|PAYLOAD|HASH|TOKEN|` +
		`INTERNAL|SERVER|ACCESS_TOKEN|REFRESH_TOKEN|JWT_ACCESS|JWT_REFRESH)_?)?(SECRET|SECRET_KEY|SECRET_KEY_BASE|KEY_BASE|SALT|PEPPER)$` +
		`|^(APP|ENCRYPTION|JWT|SESSION|AUTH|MASTER)_KEY$` +
		`|^((DB|DATABASE|POSTGRES|POSTGRESQL|PG|MYSQL|MYSQL_ROOT|MARIADB|MARIADB_ROOT|MONGO|MONGO_ROOT|MONGO_INITDB_ROOT|REDIS|ADMIN|INITIAL|DEFAULT|WEB|UI)_?)?(ADMIN_)?(PASSWORD|PASSWD|PASS)$`)
)

// readRequired notes the settings that the Compose file cannot do without: what follows the mark is a message, not a value. One
// that the env file names without a value is there, but only a colon asks for more than that.
func (f *filler) readRequired(node *yaml.Node, found map[string]string) {
	if node.Kind == yaml.ScalarNode {
		for _, match := range requiredReference.FindAllStringSubmatch(node.Value, -1) {
			if !f.inEnv[match[1]] {
				f.values[match[1]] = ""
			}
			if !f.inEnv[match[1]] || match[2] != "" {
				found[match[1]] = match[3]
			}
		}
	}
	for _, child := range node.Content {
		f.readRequired(child, found)
	}
}

// settle asks for the required settings that are still empty, and gives the others a value, even an empty one.
func (f *filler) settle(required map[string]string) {
	for _, key := range f.order {
		if f.portVars[key] {
			continue
		}
		if message, needed := required[key]; needed && f.values[key] == "" {
			switch {
			case strings.TrimSpace(f.answers[key]) != "":
				// What an installed app already has is not decided again, except for what it lacks.
				f.set(key, f.answers[key])
			case ownEmail(key):
				f.ask(key, "email", f.context.Email, message, true)
			case secretKey.MatchString(key) && !notSecret.MatchString(key):
				f.ask(key, "secret", "", message, true)
			default:
				f.ask(key, "text", "", message, true)
			}
		}
		f.changed[key] = f.changed[key] || !f.inEnv[key] && f.values[key] == ""
	}
	// Past a few, what the author left empty is rather what most people do without: it stays among the settings.
	if len(f.unsure) <= mostUnsure {
		for _, key := range f.unsure {
			f.ask(key, "secret", "", "", false)
		}
	}
}

// ownEmail tells whether a setting holds the address of the person who installs the app, rather than one it writes from or to.
func ownEmail(key string) bool {
	return emailKey.MatchString(key) && (strings.Contains(key, "ADMIN") || key == "EMAIL")
}

// decideCarefully fills one setting of an app that nobody made for Nestor. It tells whether there is nothing more to do.
func (f *filler) decideCarefully(key, value string, apply func(string)) bool {
	example := value == "" || changeMe.MatchString(value) || placeholder.MatchString(value)
	switch {
	case secretKey.MatchString(key) && !notSecret.MatchString(key):
		switch {
		case !example || reference.MatchString(value) || f.usedElsewhere(key, value):
		case ownSecret.MatchString(key):
			f.secretFor(key, value, apply)
		case value == "":
			f.unsure = append(f.unsure, key)
		default:
			f.ask(key, "secret", "", value, false)
		}
	case emailKey.MatchString(key):
		if ownEmail(key) && example && f.context.Email != "" {
			apply(f.context.Email)
			f.filled = append(f.filled, key)
		}
	case value == "":
	default:
		return false
	}
	return true
}

// secretFor makes a secret, the same for all the settings that had the same example: they may well be two ends of one door.
func (f *filler) secretFor(key, value string, apply func(string)) {
	shared := cmp.Or(value, key)
	if made := f.secrets[shared]; made != "" {
		apply(made)
		return
	}
	f.secret(key, value, func(secret string) {
		f.secrets[shared] = secret
		apply(secret)
	})
}

// usedElsewhere tells whether something else repeats a value, as the address of a database repeats its password.
func (f *filler) usedElsewhere(key, value string) bool {
	if value == "" {
		return false
	}
	if slices.ContainsFunc(f.order, func(other string) bool {
		return other != key && strings.Contains(f.values[other], value) && (f.values[other] != value || !ownSecret.MatchString(other))
	}) {
		return true
	}
	alike := 0
	for _, pair := range f.literals {
		if ownSecret.MatchString(pair[0].Value) && pair[1].Value == value {
			alike++
		}
	}
	return strings.Count(reference.ReplaceAllString(f.source, ""), value) > alike
}

// ownAddress tells whether an address is one where the app itself answers. The others lead to a database or to another app.
func (f *filler) ownAddress(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return true
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		return true
	}
	_, moved := f.moves[port]
	return moved
}

// settledPort reads a port whose numbers may come from settings. The app may read those settings too, to know where to listen:
// it is the port alone that moves, never the setting.
func (f *filler) settledPort(item *yaml.Node, service string, match []string, container int) portMapping {
	settled := func(text string) string {
		if variable := wholeVar.FindStringSubmatch(text); variable != nil {
			return strings.TrimSpace(f.values[variable[1]])
		}
		return text
	}
	mapping := portMapping{node: item, service: service, ip: settled(match[1]), host: settled(match[2]), container: container, proto: match[4]}
	if port, err := strconv.Atoi(mapping.host); err != nil || port <= 0 {
		mapping.host = strconv.Itoa(container)
		f.edit(item, f.literalPort(mapping, container), f.source)
	}
	return mapping
}
