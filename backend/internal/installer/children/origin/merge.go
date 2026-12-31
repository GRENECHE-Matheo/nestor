package origin

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// An app that changes version keeps the settings of its owner: what the repository changed between the two versions is brought to
// the files of the app, and what was set in them since the app was installed stays.

var (
	assignment = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=(.*)$`)
	setting    = regexp.MustCompile(`\$\{?([A-Za-z_]\w*)`)
	// ordered are the lists that only make sense as a whole.
	ordered = []string{"command", "entrypoint", "test"}
)

// Merge brings to the Compose file of an app what changed between those of two versions.
func Merge(current, former, next string) (string, error) {
	var documents [3]yaml.Node
	for i, written := range []string{current, former, next} {
		if err := yaml.Unmarshal([]byte(written), &documents[i]); err != nil {
			return "", fmt.Errorf("read the Compose file of the app: %w", err)
		}
	}
	merged := combine(content(&documents[0]), content(&documents[1]), content(&documents[2]), "")
	rendered, err := yaml.Marshal(merged)
	if err != nil {
		return "", fmt.Errorf("write the Compose file of the app: %w", err)
	}
	return string(rendered), nil
}

// combine settles one part of the file: what only one side changed is changed, and the owner has the last word.
func combine(current, former, next *yaml.Node, key string) *yaml.Node {
	switch {
	case same(next, former):
		return current
	case same(current, former):
		return next
	case current == nil, next == nil:
		// Its owner took it away, which stays so. Or the app no longer has it, and what its owner made of it stays all the same.
		return current
	case current.Kind == yaml.MappingNode && next.Kind == yaml.MappingNode:
		return combineMappings(current, former, next, key)
	case current.Kind == yaml.SequenceNode && next.Kind == yaml.SequenceNode && !slices.Contains(ordered, key):
		return combineLists(current, former, next, key)
	}
	return current
}

func combineMappings(current, former, next *yaml.Node, key string) *yaml.Node {
	merged := *current
	merged.Content = nil
	keep := func(label *yaml.Node) {
		name := label.Value
		if key == "services" && value(next, name) == nil && value(former, name) != nil {
			// Its image is one of the former version: a service that the app no longer has goes, changed or not.
			return
		}
		if found := combine(value(current, name), value(former, name), value(next, name), name); found != nil {
			merged.Content = append(merged.Content, label, found)
		}
	}
	for i := 0; i+1 < len(current.Content); i += 2 {
		keep(current.Content[i])
	}
	for i := 0; i+1 < len(next.Content); i += 2 {
		if value(current, next.Content[i].Value) == nil {
			keep(next.Content[i])
		}
	}
	return &merged
}

// combineLists settles a list whose items each stand for something: a port or a folder of the app, or the item itself.
func combineLists(current, former, next *yaml.Node, key string) *yaml.Node {
	merged := *current
	merged.Content = nil
	find := func(list *yaml.Node, about string) *yaml.Node {
		if index := slices.IndexFunc(items(list), func(item *yaml.Node) bool { return subject(item, key) == about }); index >= 0 {
			return list.Content[index]
		}
		return nil
	}
	for _, item := range current.Content {
		about := subject(item, key)
		before, after := find(former, about), find(next, about)
		if before != nil && after == nil {
			// The app no longer opens this port, or no longer reads this folder.
			continue
		}
		if settled := combine(item, before, after, ""); settled != nil {
			merged.Content = append(merged.Content, settled)
		}
	}
	for _, item := range next.Content {
		if about := subject(item, key); find(current, about) == nil && find(former, about) == nil {
			merged.Content = append(merged.Content, item)
		}
	}
	return &merged
}

// subject tells what an item of a list is about: for a port or a folder, the side of the app.
func subject(item *yaml.Node, key string) string {
	switch {
	case item.Kind == yaml.MappingNode:
		for _, name := range []string{"target", "source", "path"} {
			if found := value(item, name); found != nil {
				return found.Value
			}
		}
	case key == "ports":
		return item.Value[strings.LastIndexByte(item.Value, ':')+1:]
	case key == "volumes":
		if _, rest := cutVolume(item.Value); rest != "" {
			target, _, _ := strings.Cut(rest[1:], ":")
			return target
		}
	}
	return item.Value
}

// same compares what two parts of a file say, whatever their layout.
func same(a, b *yaml.Node) bool {
	switch {
	case a == nil || b == nil:
		return a == b
	case a.Kind != b.Kind || len(a.Content) != len(b.Content):
		return false
	case a.Kind == yaml.ScalarNode:
		return a.Value == b.Value
	case a.Kind == yaml.MappingNode:
		for name, found := range entries(a) {
			if !same(found, value(b, name)) {
				return false
			}
		}
		return true
	}
	return slices.EqualFunc(a.Content, b.Content, same)
}

// MergeSettings brings to the .env file of an app the settings that are new in the example of another version. Those that it has
// stay: a database keeps the name and the password it was made with. Only the version of an image follows the example.
func MergeSettings(current, former, next, compose string) string {
	was, becomes, known := assigned(former), assigned(next), assigned(current)
	versions := imageSettings(compose)
	var lines []string
	for line := range strings.Lines(current) {
		match := assignment.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if match != nil {
			before, had := was[match[1]]
			if after, has := becomes[match[1]]; versions[match[1]] && had && has && before == match[2] && after != before {
				line = match[1] + "=" + after + "\n"
			}
		}
		lines = append(lines, line)
	}
	merged := strings.Join(lines, "")
	for line := range strings.Lines(next) {
		match := assignment.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if match == nil {
			continue
		}
		_, has := known[match[1]]
		if _, had := was[match[1]]; had || has {
			continue
		}
		if merged != "" && !strings.HasSuffix(merged, "\n") {
			merged += "\n"
		}
		merged += match[1] + "=" + match[2] + "\n"
		known[match[1]] = match[2]
	}
	return merged
}

// imageSettings returns the settings that choose the images of an app.
func imageSettings(compose string) map[string]bool {
	found := map[string]bool{}
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(compose), &document); err != nil {
		return found
	}
	for _, settings := range entries(value(content(&document), "services")) {
		if image := value(settings, "image"); image != nil {
			for _, match := range setting.FindAllStringSubmatch(image.Value, -1) {
				found[match[1]] = true
			}
		}
	}
	return found
}

func assigned(settings string) map[string]string {
	found := map[string]string{}
	for line := range strings.Lines(settings) {
		if match := assignment.FindStringSubmatch(strings.TrimRight(line, "\r\n")); match != nil {
			found[match[1]] = cmp.Or(found[match[1]], match[2])
		}
	}
	return found
}
