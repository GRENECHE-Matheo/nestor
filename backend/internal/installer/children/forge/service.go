// Package forge provisions a dedicated Forgejo instance. API requests stay on its loopback.
package forge

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
	"uuid"

	mobyClient "github.com/moby/moby/client"

	"kit.getarcane.app/docker"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/types/v3"
)

type (
	instance struct {
		webProxy string
		id       string
		address  string
		local    string
		https    bool
	}
	repository struct {
		FullName string `json:"full_name"`
		Private  bool   `json:"private"`
	}
)

const (
	Project  = "nestor-git"
	image    = "codeberg.org/forgejo/forgejo:15-rootless"
	header   = "/var/lib/gitea/.nestor-header"
	endpoint = "http://127.0.0.1:3000/api/v1/user/repos"
	compose  = `services:
  forgejo:
    image: %s
    restart: unless-stopped
    labels:
      io.nestor.forge: "1"
      io.nestor.local: "%s"
      io.nestor.address: "%s"
      io.nestor.https: "%t"
    environment:
      FORGEJO__server__ROOT_URL: "%s/"
      FORGEJO__security__INSTALL_LOCK: "true"
      FORGEJO__service__DISABLE_REGISTRATION: "true"
      FORGEJO__server__DISABLE_SSH: "true"
      FORGEJO__actions__ENABLED: "false"
      FORGEJO__database__DB_TYPE: sqlite3
      FORGEJO__repository__DEFAULT_PRIVATE: private
    ports:
      - "%s:%d:3000"
    volumes:
      - code:/var/lib/gitea
%svolumes:
  code:
    name: nestor-git-%s
%s`
	proxy = `  https:
    image: caddy:2
    restart: unless-stopped
    command: ["caddy", "reverse-proxy", "--from", "%s", "--to", "http://forgejo:3000"]
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - certificates:/data
      - settings:/config
`
)

var (
	domainPattern = regexp.MustCompile(`^https://([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}(/git)?$`)
	repoPattern   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	generated     = regexp.MustCompile(`(?m)^generated random password is '([^'\r\n]{32})'`)
	unavailable   = common.Classify(common.ErrUnavailable, errors.New("git service is not ready. Check the nestor-git project"))
	invalid       = common.Classify(common.ErrValidation, errors.New("use a private IPv4 address and an optional HTTPS domain"))
)

func privateHost(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Is4() && (ip.IsPrivate() || ip.IsLoopback())
}

// Compose uses a fresh volume, including after a project with the same name was removed.
func Compose(in types.ForgeSetup, port int) (string, string, error) {
	if !privateHost(in.Host) || (in.Address != "" && !domainPattern.MatchString(in.Address)) {
		return "", "", invalid
	}
	local := "http://" + in.Host + ":" + strconv.Itoa(port)
	address := cmp.Or(in.Address, local)
	var extra, volumes string
	if in.HTTPS {
		if in.Address == "" || strings.HasSuffix(address, "/git") {
			return "", "", invalid
		}
		extra = fmt.Sprintf(proxy, address)
		volumes = "  certificates: {}\n  settings: {}\n"
	}
	return fmt.Sprintf(compose, image, local, address, in.HTTPS, address, in.Host, port, extra, uuid.New().String(), volumes), address, nil
}

func detect(ctx context.Context, cli *mobyClient.Client) (instance, error) {
	list, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	if err != nil {
		return instance{}, unavailable
	}
	var result instance
	for _, c := range list.Items {
		if c.State == "running" && result.webProxy != "nginx" {
			for _, p := range c.Ports {
				if p.PublicPort == 80 || p.PublicPort == 443 {
					result.webProxy = "busy"
					if strings.Contains(c.Image, "nginx-proxy-manager") {
						result.webProxy = "nginx"
					}
					break
				}
			}
		}
		l := c.Labels
		if l["com.docker.compose.project"] != Project || l["com.docker.compose.service"] != "forgejo" {
			continue
		}
		if l["io.nestor.forge"] != "1" || c.Image != image || c.State != "running" || result.id != "" {
			return instance{}, unavailable
		}
		addr, local := l["io.nestor.address"], l["io.nestor.local"]
		host, p, ok := strings.Cut(strings.TrimPrefix(local, "http://"), ":")
		port, e := strconv.ParseUint(p, 10, 16)
		if !ok || e != nil || port == 0 || !strings.HasPrefix(local, "http://") || !privateHost(host) || (addr != local && !domainPattern.MatchString(addr)) {
			return instance{}, unavailable
		}
		result = instance{webProxy: result.webProxy, id: c.ID, address: addr, local: local, https: l["io.nestor.https"] == "true"}
	}
	return result, nil
}

// Never expose CLI output or command diagnostics in logs or installation failures.
func run(ctx context.Context, cli *mobyClient.Client, id string, cmd ...string) (string, error) {
	var stdout bytes.Buffer
	code, err := docker.ExecInContainer(ctx, cli, docker.ExecRequest{
		ContainerID: id, Stdout: &stdout, Stderr: &bytes.Buffer{},
		Options: mobyClient.ExecCreateOptions{AttachStdout: true, AttachStderr: true, Cmd: cmd},
	})
	if err != nil || code != 0 {
		return "", unavailable
	}
	return stdout.String(), nil
}

func Bootstrap(ctx context.Context, cli *mobyClient.Client, address string) (*types.InstallCredentials, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var id string
	for {
		srv, err := detect(ctx, cli)
		if err == nil && srv.id != "" && srv.address == address {
			if _, err = run(ctx, cli, srv.id, "curl", "-q", "--noproxy", "*", "-fsS", "--max-time", "3", "http://127.0.0.1:3000/api/v1/version"); err == nil {
				id = srv.id
				break
			}
		}
		select {
		case <-ctx.Done():
			return nil, unavailable
		case <-time.After(2 * time.Second):
		}
	}
	// No password in Compose, the environment or Docker exec arguments. The scoped token stays
	// inside the instance. curl reads it as a header file, never from a browser or command line.
	out, err := run(ctx, cli, id, "sh", "-ec", `test ! -e /var/lib/gitea/.nestor-header
forgejo admin user create --admin --username nestor --email nestor@users.noreply.localhost --random-password --random-password-length 32 --must-change-password=false
umask 077
file=/var/lib/gitea/.nestor-header
test ! -e "$file"
token=$(forgejo admin user generate-access-token --username "$1" --token-name nestor-repositories --scopes write:user,write:repository --raw)
test -n "$token"
printf "Authorization: token %s\n" "$token" > "$file"`, "setup", "nestor")
	if err != nil {
		return nil, err
	}
	match := generated.FindStringSubmatch(out)
	if len(match) != 2 {
		return nil, unavailable
	}
	return &types.InstallCredentials{Username: "nestor", Password: match[1]}, nil
}

// Arguments are passed directly to curl. No client-supplied host, redirects or proxy.
func api(ctx context.Context, cli *mobyClient.Client, id string, body []byte, page int) (string, error) {
	url := endpoint
	cmd := []string{"curl", "-q", "--noproxy", "*", "-sS", "--max-time", "25", "--max-filesize", "2097152", "-H", "@" + header, "-w", "\n%{http_code}"}
	if body != nil {
		cmd = append(cmd, "-H", "Content-Type: application/json", "--data-binary", string(body))
	} else {
		url += "?limit=20&page=" + strconv.Itoa(page)
	}
	output, err := run(ctx, cli, id, append(cmd, url)...)
	if err != nil {
		return "", err
	}
	i := strings.LastIndexByte(output, '\n')
	if i < 0 {
		return "", unavailable
	}
	switch output[i+1:] {
	case "200", "201":
		return output[:i], nil
	case "409":
		return "", common.Classify(common.ErrConflict, errors.New("repository already exists"))
	case "422":
		return "", common.Classify(common.ErrValidation, errors.New("repository name unavailable"))
	default:
		return "", unavailable
	}
}

func (r repository) summary(address string) (types.ForgeRepo, error) {
	owner, name, ok := strings.Cut(r.FullName, "/")
	if !ok || !repoPattern.MatchString(owner) || !repoPattern.MatchString(name) {
		return types.ForgeRepo{}, unavailable
	}
	return types.ForgeRepo{Name: r.FullName, URL: address + "/" + r.FullName, Private: r.Private}, nil
}

func List(ctx context.Context, cli *mobyClient.Client, page int) (types.ForgeStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	srv, err := detect(ctx, cli)
	if err != nil || srv.id == "" {
		return types.ForgeStatus{WebProxy: srv.webProxy}, err
	}
	raw, err := api(ctx, cli, srv.id, nil, page)
	if err != nil {
		return types.ForgeStatus{}, err
	}
	var list []repository
	if json.Unmarshal([]byte(raw), &list) != nil {
		return types.ForgeStatus{}, unavailable
	}
	repos := make([]types.ForgeRepo, 0, len(list))
	for _, r := range list {
		item, e := r.summary(srv.address)
		if e == nil {
			repos = append(repos, item)
		}
	}
	return types.ForgeStatus{WebProxy: srv.webProxy, Address: srv.address, Local: srv.local, HTTPS: srv.https, Projects: repos}, nil
}

func Create(ctx context.Context, cli *mobyClient.Client, input types.ForgeCreate) (types.ForgeRepo, error) {
	if !repoPattern.MatchString(input.Name) || strings.Contains(input.Name, "..") || strings.HasSuffix(strings.ToLower(input.Name), ".git") {
		return types.ForgeRepo{}, common.Classify(common.ErrValidation, errors.New("invalid repository name"))
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	srv, err := detect(ctx, cli)
	if err != nil || srv.id == "" {
		return types.ForgeRepo{}, unavailable
	}
	body, err := json.Marshal(map[string]any{"name": input.Name, "private": !input.Public, "auto_init": true, "default_branch": "main"})
	if err != nil {
		return types.ForgeRepo{}, unavailable
	}
	raw, err := api(ctx, cli, srv.id, body, 0)
	if err != nil {
		return types.ForgeRepo{}, err
	}
	var r repository
	if json.Unmarshal([]byte(raw), &r) != nil || r.Private == input.Public || r.FullName != "nestor/"+input.Name {
		return types.ForgeRepo{}, unavailable
	}
	return r.summary(srv.address)
}
