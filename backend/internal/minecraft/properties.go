package minecraft

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// setting is a line of server.properties Nestor lets the user change, with the image variables that fix it, if any.
type setting struct {
	check func(string) error
	env   []string
}

var (
	sha1Pattern = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)

	errWebAddress = errors.New("an http or https address")
	errSHA1       = errors.New("40 hexadecimal characters")

	settings = map[string]setting{
		"motd":                  {env: []string{"MOTD"}, check: text(150)},
		"max-players":           {env: []string{"MAX_PLAYERS"}, check: number(1, 1000)},
		"difficulty":            {env: []string{"DIFFICULTY"}, check: oneOf("peaceful", "easy", "normal", "hard")},
		"gamemode":              {env: []string{"MODE"}, check: oneOf("survival", "creative", "adventure", "spectator")},
		"pvp":                   {env: []string{"PVP"}, check: oneOf("true", "false")},
		"white-list":            {env: []string{"ENABLE_WHITELIST", "WHITELIST"}, check: oneOf("true", "false")},
		"view-distance":         {env: []string{"VIEW_DISTANCE"}, check: number(2, 32)},
		"resource-pack":         {env: []string{"RESOURCE_PACK"}, check: webAddress},
		"resource-pack-sha1":    {env: []string{"RESOURCE_PACK_SHA1"}, check: sha1Hex},
		"require-resource-pack": {env: []string{"RESOURCE_PACK_ENFORCE"}, check: oneOf("true", "false")},
	}
)

func text(maxLength int) func(string) error {
	return func(value string) error {
		if utf8.RuneCountInString(value) > maxLength || strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("at most %d characters, on one line", maxLength)
		}
		return nil
	}
}

func number(low, high int) func(string) error {
	return func(value string) error {
		n, err := strconv.Atoi(value)
		if err != nil || n < low || n > high {
			return fmt.Errorf("a number from %d to %d", low, high)
		}
		return nil
	}
}

func oneOf(values ...string) func(string) error {
	return func(value string) error {
		if slices.Contains(values, value) {
			return nil
		}
		return fmt.Errorf("one of %s", strings.Join(values, ", "))
	}
}

func webAddress(value string) error {
	if value == "" {
		return nil
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(value) > 500 {
		return errWebAddress
	}
	return nil
}

func sha1Hex(value string) error {
	if value != "" && !sha1Pattern.MatchString(value) {
		return errSHA1
	}
	return nil
}

// readProperties reads the values of server.properties, unescaping them.
func readProperties(content string) map[string]string {
	values := map[string]string{}
	for line := range strings.Lines(content) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == '!' {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		values[strings.TrimSpace(key)] = unescapeProperty(value)
	}
	return values
}

// writeProperties changes some values of server.properties and keeps everything else as it was.
func writeProperties(content string, changes map[string]string) string {
	var out strings.Builder
	done := map[string]bool{}
	for line := range strings.Lines(content) {
		trimmed := strings.TrimSpace(line)
		key, _, found := strings.Cut(trimmed, "=")
		key = strings.TrimSpace(key)
		if value, change := changes[key]; found && change && !strings.HasPrefix(trimmed, "#") {
			out.WriteString(key + "=" + escapeProperty(value) + "\n")
			done[key] = true
			continue
		}
		out.WriteString(strings.TrimRight(line, "\r\n") + "\n")
	}
	for _, key := range slices.Sorted(maps.Keys(changes)) {
		if !done[key] {
			out.WriteString(key + "=" + escapeProperty(changes[key]) + "\n")
		}
	}
	return out.String()
}

// escapeProperty writes a value the way Java properties expect it: backslashes doubled, characters other than printable
// ASCII as \uXXXX.
func escapeProperty(value string) string {
	var out strings.Builder
	for _, r := range value {
		switch {
		case r == '\\':
			out.WriteString(`\\`)
		case r < 0x20 || r > 0x7e:
			for _, unit := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&out, `\u%04x`, unit)
			}
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// unescapeProperty reads a value written the Java properties way.
func unescapeProperty(value string) string {
	if !strings.Contains(value, `\`) {
		return value
	}
	var units []uint16
	var out strings.Builder
	flush := func() {
		if len(units) > 0 {
			out.WriteString(string(utf16.Decode(units)))
			units = units[:0]
		}
	}
	for i := 0; i < len(value); i++ {
		if value[i] != '\\' || i+1 >= len(value) {
			flush()
			out.WriteByte(value[i])
			continue
		}
		next := value[i+1]
		if next == 'u' && i+5 < len(value) {
			if n, err := strconv.ParseUint(value[i+2:i+6], 16, 16); err == nil {
				units = append(units, uint16(n))
				i += 5
				continue
			}
		}
		flush()
		switch next {
		case 'n':
			out.WriteByte('\n')
		case 't':
			out.WriteByte('\t')
		case 'r':
			out.WriteByte('\r')
		default:
			out.WriteByte(next)
		}
		i++
	}
	flush()
	return out.String()
}
