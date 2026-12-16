package installer

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	mobyClient "github.com/moby/moby/client"

	"kit.getarcane.app/docker"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/types/v3"
)

// Only the first-run API on the container's own loopback. A password is never part of Docker's exec arguments.
const (
	checkAdGuard = `if test -s /opt/adguardhome/conf/AdGuardHome.yaml; then printf configured; else wget -Y off -T 3 -q -O /dev/null http://127.0.0.1:3000/control/install/get_addresses && printf new; fi`
	setupAdGuard = `test ! -s /opt/adguardhome/conf/AdGuardHome.yaml
umask 077
file=$(mktemp)
trap 'rm -f "$file"' EXIT
pw=$(head -c 24 /dev/urandom | base64 | tr '+/' '_-')
test "${#pw}" = 32
printf '{"web":{"ip":"0.0.0.0","port":80},"dns":{"ip":"0.0.0.0","port":53},"language":"%s","username":"%s","password":"%s"}' "$1" "$2" "$pw" > "$file"
wget -Y off -T 8 -q -O /dev/null --header='Content-Type: application/json' --post-file "$file" http://127.0.0.1:3000/control/install/configure
printf '%s' "$pw"`
)

var (
	adGuardUser        = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,31}$`)
	adGuardBase        = regexp.MustCompile(`(?m)^BASE_PATH=/data/compose/adguard-home[ \t]*\r?$`)
	adGuardImage       = regexp.MustCompile(`^(?:docker.io/)?adguard/adguardhome(?:[:@]|$)`)
	adGuardUnavailable = common.Classify(common.ErrUnavailable, errors.New("AdGuard Home setup unavailable"))
)

// AdGuard writes root-only subfolders in its working directory. Named volumes let Docker
// remove its data on request without giving Nestor extra filesystem privileges.
func adGuardStorage(compose, env string) (string, string) {
	const work = "${BASE_PATH}/work:/opt/adguardhome/work"
	const conf = "${BASE_PATH}/conf:/opt/adguardhome/conf"
	if !strings.Contains(compose, "image: adguard/adguardhome:") || strings.Contains(compose, "\nvolumes:") ||
		!strings.Contains(compose, work) || !strings.Contains(compose, conf) || strings.Count(compose, "${BASE_PATH}") != 2 {
		return compose, env
	}
	if !adGuardBase.MatchString(env) {
		return compose, env
	}
	compose = strings.NewReplacer(work, "adguard_work:/opt/adguardhome/work", conf, "adguard_conf:/opt/adguardhome/conf").Replace(compose)
	return compose + "\nvolumes:\n  adguard_work:\n  adguard_conf:\n", adGuardBase.ReplaceAllString(env, "")
}

func (s *InstallerService) AdGuard(ctx context.Context, id string, in types.AdGuardSetup) (types.AdGuardState, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var empty types.AdGuardState
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return empty, adGuardUnavailable
	}
	info, err := cli.ContainerInspect(ctx, id, mobyClient.ContainerInspectOptions{})
	if err != nil {
		return empty, adGuardUnavailable
	}
	c := info.Container
	if c.ID != id || c.State == nil || !c.State.Running || c.Config == nil || !adGuardImage.MatchString(c.Config.Image) ||
		c.HostConfig == nil || c.HostConfig.NetworkMode.IsHost() || c.HostConfig.NetworkMode.IsContainer() {
		return empty, adGuardUnavailable
	}
	persistent := false
	for _, m := range c.Mounts {
		if m.Destination == "/opt/adguardhome/conf" && m.RW && (string(m.Type) == "volume" || string(m.Type) == "bind") {
			persistent = true
		}
	}
	if !persistent {
		return empty, adGuardUnavailable
	}
	dashboard := false
	for port, bind := range c.HostConfig.PortBindings {
		if port.String() == "80/tcp" && len(bind) > 0 {
			dashboard = true
		}
	}
	if !dashboard {
		return empty, adGuardUnavailable
	}
	cmd := []string{"sh", "-ec", checkAdGuard}
	if in.Action == "configure" {
		if !adGuardUser.MatchString(in.Username) || (in.Language != "en" && in.Language != "fr") {
			return empty, common.Classify(common.ErrValidation, errors.New("invalid AdGuard Home account"))
		}
		cmd = []string{"sh", "-ec", setupAdGuard, "setup", in.Language, in.Username}
	} else if in.Action != "check" {
		return empty, adGuardUnavailable
	}
	var out bytes.Buffer
	code, err := docker.ExecInContainer(ctx, cli, docker.ExecRequest{ContainerID: id, Stdout: &out, Options: mobyClient.ExecCreateOptions{AttachStdout: true, Cmd: cmd}})
	if err != nil || code != 0 {
		return empty, adGuardUnavailable
	}
	value := strings.TrimSpace(out.String())
	if in.Action == "check" && (value == "new" || value == "configured") {
		return types.AdGuardState{Configured: value == "configured"}, nil
	}
	if in.Action == "configure" && len(value) == 32 {
		return types.AdGuardState{Configured: true, Credentials: &types.InstallCredentials{Username: in.Username, Password: value}}, nil
	}
	return empty, adGuardUnavailable
}
