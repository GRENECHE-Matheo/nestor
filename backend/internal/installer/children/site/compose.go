package site

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	// Mark is what the Compose file of a site remembers of its versions, by the name of their folders.
	Mark struct {
		Name    string `yaml:"name"`
		Current string `yaml:"current"`
		// Before is the version to go back to, if any.
		Before string `yaml:"before"`
	}

	composeFile struct {
		Services map[string]webServer `yaml:"services"`
		Mark     Mark                 `yaml:"x-nestor-site"`
	}

	webServer struct {
		Image         string            `yaml:"image"`
		Restart       string            `yaml:"restart"`
		User          string            `yaml:"user"`
		Entrypoint    []string          `yaml:"entrypoint,flow"`
		Labels        map[string]string `yaml:"labels"`
		Ports         []string          `yaml:"ports"`
		Volumes       []version         `yaml:"volumes"`
		Memory        []string          `yaml:"tmpfs"`
		CapabilityOut []string          `yaml:"cap_drop"`
		Security      []string          `yaml:"security_opt"`
		ReadOnly      bool              `yaml:"read_only"`
	}

	version struct {
		Type     string      `yaml:"type"`
		Source   string      `yaml:"source"`
		Target   string      `yaml:"target"`
		Bind     bindOptions `yaml:"bind"`
		ReadOnly bool        `yaml:"read_only"`
	}

	bindOptions struct {
		CreateHostPath bool `yaml:"create_host_path"`
	}
)

const (
	// Versions is the folder of the project that holds the versions of the site.
	Versions = "versions"

	service = "site"
	image   = "nginx:stable-alpine"
	// port is the one proposed on the server: Nestor takes the next free one.
	port = 8090
	// nobody has no right on the server, but to read the site.
	nobody = "65532:65532"

	pagesFolder  = "/pages/"
	settingsFile = "/nginx.conf"

	composeNote = "# Nestor writes this file for a website dropped on its home page. A new version only changes the folder shown.\n"

	// webServerSettings keep the code of the site apart from the server: no folder is listed, no hidden file is sent, and the browsers ask
	// again at each visit, so that a new version shows at once.
	webServerSettings = `# Nestor writes this file with each version of the site.
worker_processes 1;
pid /tmp/nginx.pid;

events {
	worker_connections 1024;
}

http {
	include /etc/nginx/mime.types;
	types {
		text/javascript mjs;
		application/manifest+json webmanifest;
	}
	default_type application/octet-stream;
%s	access_log off;
	server_tokens off;
	sendfile on;
	gzip on;
	gzip_vary on;
	gzip_types text/plain text/css text/javascript application/javascript application/json application/manifest+json application/xml image/svg+xml;
	client_body_temp_path /tmp/body;
	proxy_temp_path /tmp/proxy;
	fastcgi_temp_path /tmp/fastcgi;
	uwsgi_temp_path /tmp/uwsgi;
	scgi_temp_path /tmp/scgi;

	server {
		listen 8080;
		root /nestor/pages;
		index index.html index.htm;
		absolute_redirect off;
		error_page 403 404 =404 /404.html;
		log_not_found off;
		add_header Cache-Control no-cache always;
		add_header X-Content-Type-Options nosniff always;

		location ~ /\.(?!well-known/) {
			return 404;
		}

		location ~ \.[A-Za-z0-9]+$ {
			try_files $uri @missing;
		}

		location / {
			try_files $uri $uri/ $uri.html @missing;
		}

		location @missing {
%s			return 404;
		}
	}
}
`
)

// settings are those of the web server for this version.
func (s *Site) settings() string {
	// A page written in an older alphabet says so itself.
	charset := kit.Ternary(s.utf8, "\tcharset utf-8;\n", "")
	// The first page knows the addresses that it makes up. An image or a script that is missing stays missing.
	home := kit.Ternary(s.single, "\t\t\tif ($http_accept ~ text/html) {\n\t\t\t\trewrite ^ /"+homePage+" last;\n\t\t\t}\n", "")
	return fmt.Sprintf(webServerSettings, charset, home)
}

// Compose writes the project that shows a site.
func Compose(mark Mark) (string, error) {
	// Compose reads a lone dollar as the start of a variable.
	mark.Name = strings.ReplaceAll(mark.Name, "$", "$$")
	content, err := yaml.Marshal(composeFile{ //exhaustruct:enforce
		Mark: mark,
		Services: map[string]webServer{service: { //exhaustruct:enforce
			Image:      image,
			Restart:    "unless-stopped",
			User:       nobody,
			Entrypoint: []string{"nginx", "-e", "stderr", "-c", "/nestor/nginx.conf", "-g", "daemon off;"},
			Labels:     map[string]string{"nestor.name": mark.Name, "nestor.icon": "html", types.SiteLabel: mark.Current, types.SiteBeforeLabel: mark.Before},
			Ports:      []string{fmt.Sprintf("%d:8080", port)},
			Volumes: []version{{ //exhaustruct:enforce
				Type: "bind", Source: source(mark.Current), Target: "/nestor", Bind: bindOptions{CreateHostPath: false}, ReadOnly: true,
			}},
			Memory:        []string{"/tmp"},
			CapabilityOut: []string{"ALL"},
			Security:      []string{"no-new-privileges:true"},
			ReadOnly:      true,
		}},
	})
	if err != nil {
		return "", fmt.Errorf("write the site: %w", err)
	}
	return composeNote + string(content), nil
}

func source(version string) string { return "./" + Versions + "/" + version }

// ReadMark returns the versions of a site. It tells whether the Compose file is that of a site.
func ReadMark(compose string) (Mark, bool) {
	if !strings.Contains(compose, types.SiteKey) {
		return Mark{}, false
	}
	var document struct {
		Mark Mark `yaml:"x-nestor-site"`
	}
	err := yaml.Unmarshal([]byte(compose), &document)
	document.Mark.Name = strings.ReplaceAll(document.Mark.Name, "$$", "$")
	return document.Mark, err == nil && document.Mark.Current != ""
}

// Move makes the Compose file of a site show another of its versions, and changes nothing else in it.
func Move(compose string, next Mark) (string, error) {
	former, marked := ReadMark(compose)
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(compose), &document); err != nil {
		return "", fmt.Errorf("read the site: %w", err)
	}
	var edits []projects.ScalarEdit
	shown := false
	var visit func(node *yaml.Node, key string) error
	visit = func(node *yaml.Node, key string) error {
		if node.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(node.Content); i += 2 {
				if err := visit(node.Content[i+1], strings.TrimPrefix(key+"/"+node.Content[i].Value, "/")); err != nil {
					return err
				}
			}
			return nil
		}
		for _, item := range node.Content {
			if err := visit(item, key); err != nil {
				return err
			}
		}
		if node.Kind != yaml.ScalarNode {
			return nil
		}
		value := node.Value
		switch {
		case key == types.SiteKey+"/current", strings.HasSuffix(key, "/labels/"+types.SiteLabel):
			value = next.Current
		case key == types.SiteKey+"/before", strings.HasSuffix(key, "/labels/"+types.SiteBeforeLabel):
			value = next.Before
		case strings.HasSuffix(key, "/volumes/source") && value == source(former.Current):
			value, shown = source(next.Current), true
		}
		if value == node.Value {
			return nil
		}
		edit, err := projects.NewScalarEdit([]byte(compose), node, value)
		edits = append(edits, edit)
		return err
	}
	if err := visit(&document, ""); err != nil {
		return "", fmt.Errorf("change the version of the site: %w", err)
	}
	if !marked || !shown {
		return "", errors.New("the file of this site was changed by hand: the folder that it shows is not one of Nestor's")
	}
	return string(projects.ApplyScalarEdits([]byte(compose), edits)), nil
}
