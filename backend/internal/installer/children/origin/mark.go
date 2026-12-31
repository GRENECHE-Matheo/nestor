package origin

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"getarcane.dev/arcane/v3/pkg/imageref"
	"getarcane.dev/types/v3"
)

// Mark is what the Compose file of an app remembers of its repository. It goes along with the app, in its backups and its copies.
type Mark struct {
	Repository string `yaml:"repository"`
	Branch     string `yaml:"branch"`
	Commit     string `yaml:"commit"`
	File       string `yaml:"file"`
}

var builtImage = regexp.MustCompile(regexp.QuoteMeta(imageref.LocalBuildRegistry) + `/([a-z0-9-]+)/[a-z0-9-]+:[0-9a-f]{12}\b`)

func mark(root *yaml.Node, origin Mark) {
	written := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for _, pair := range [][2]string{{"repository", origin.Repository}, {"branch", origin.Branch}, {"commit", origin.Commit}, {"file", origin.File}} {
		set(written, pair[0], text(pair[1]))
	}
	remove(root, types.OriginKey)
	set(root, types.OriginKey, written)
}

// ReadMark returns the repository that a Compose file comes from. It tells whether there is one.
func ReadMark(compose string) (Mark, bool) {
	if !strings.Contains(compose, types.OriginKey) {
		return Mark{}, false
	}
	var document struct {
		Origin Mark `yaml:"x-nestor-origin"`
	}
	if err := yaml.Unmarshal([]byte(compose), &document); err != nil {
		return Mark{}, false
	}
	origin := document.Origin
	return origin, origin.Repository != "" && origin.Branch != "" && hashName.MatchString(origin.Commit)
}

// Images returns the images that an app builds from its repository, as they are named for a commit.
func Images(compose string, origin Mark, commit string) []string {
	var document struct {
		Services map[string]struct {
			Build    any    `yaml:"build"`
			Profiles any    `yaml:"profiles"`
			Image    string `yaml:"image"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(compose), &document); err != nil || origin.Commit == "" {
		return nil
	}
	var images []string
	for _, service := range document.Services {
		name, found := strings.CutSuffix(service.Image, ":"+origin.Commit[:shortCommit])
		if service.Build != nil && service.Profiles == nil && found && strings.HasPrefix(name, imageref.LocalBuildRegistry+"/") {
			images = append(images, name+":"+commit[:shortCommit])
		}
	}
	slices.Sort(images)
	return slices.Compact(images)
}

// BuildOnly keeps of a Compose file what it takes to build its images. The files that its services read may not be there yet.
func BuildOnly(compose string) (string, error) {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(compose), &document); err != nil {
		return "", fmt.Errorf("read the Compose file of the app: %w", err)
	}
	built := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for name, settings := range entries(value(content(&document), "services")) {
		if value(settings, "build") == nil || value(settings, "profiles") != nil {
			continue
		}
		service := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, key := range []string{"build", "image", "platform"} {
			if kept := value(settings, key); kept != nil {
				set(service, key, kept)
			}
		}
		set(built, name, service)
	}
	written, err := yaml.Marshal(&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{text("services"), built}})
	if err != nil {
		return "", fmt.Errorf("write what the app builds: %w", err)
	}
	return string(written), nil
}

// Settings returns the names of the settings written in a Compose file, each after its service.
func Settings(compose string) map[string]bool {
	found := map[string]bool{}
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(compose), &document); err != nil {
		return found
	}
	for name, settings := range entries(value(content(&document), "services")) {
		for key := range entries(value(settings, "environment")) {
			found[name+"/"+key] = true
		}
	}
	return found
}

// ImagesOf returns the name that the images of an app bear, which is that of its project when it was installed.
func ImagesOf(compose string) string {
	if match := builtImage.FindStringSubmatch(compose); match != nil {
		return match[1]
	}
	return ""
}

// Move makes a Compose file run another commit of its repository, and changes nothing else in it. It serves when the version that
// runs is no longer in the repository, so that nothing tells what changed since.
func Move(compose string, origin Mark, commit string) string {
	return strings.NewReplacer(origin.Commit, commit, ":"+origin.Commit[:shortCommit], ":"+commit[:shortCommit]).Replace(compose)
}

// Rename gives the images of an app the name of its project.
func Rename(compose, from, to string) string {
	return strings.ReplaceAll(compose, imageref.LocalBuildRegistry+"/"+from+"/", imageref.LocalBuildRegistry+"/"+to+"/")
}
