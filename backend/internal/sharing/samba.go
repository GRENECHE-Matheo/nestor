package sharing

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/compose-spec/compose-go/v2/dotenv"
	"go.yaml.in/yaml/v4"
	"golang.org/x/crypto/md4" //nolint:gosec,staticcheck // Windows file sharing knows passwords by this hash only.
)

type (
	// setup is what is shared and with whom. It lives in the project's Compose file, which Compose ignores there.
	setup struct {
		Revision string `yaml:"revision"`
		// port is the one someone chose in the project's .env, if any.
		port   string
		People []person `yaml:"people"`
		Shares []share  `yaml:"shares"`
	}

	person struct {
		Name string `yaml:"name"`
		// hash is what the server knows of the password. It stays in the project's .env.
		hash string
		ID   int `yaml:"id"`
	}

	share struct {
		Name    string   `yaml:"name"`
		Folder  string   `yaml:"folder"`
		Writers []string `yaml:"writers"`
		Readers []string `yaml:"readers"`
		// Group is the group of the folder, for the apps that reach it through theirs.
		Group int `yaml:"group"`
	}

	composeFile struct {
		Setup    *setup                   `yaml:"x-nestor-files"`
		Services map[string]sharingServer `yaml:"services"`
		Configs  map[string]inlineFile    `yaml:"configs"`
	}

	sharingServer struct {
		Image         string            `yaml:"image"`
		Hostname      string            `yaml:"hostname"`
		Restart       string            `yaml:"restart"`
		StopGrace     string            `yaml:"stop_grace_period"`
		Labels        map[string]string `yaml:"labels"`
		Entrypoint    []string          `yaml:"entrypoint"`
		Ports         []string          `yaml:"ports"`
		CapabilityOut []string          `yaml:"cap_drop"`
		CapabilityIn  []string          `yaml:"cap_add"`
		Security      []string          `yaml:"security_opt"`
		Configs       []fileMount       `yaml:"configs"`
		Volumes       []folderMount     `yaml:"volumes,omitempty"`
		Memory        []string          `yaml:"tmpfs"`
		Healthcheck   healthcheck       `yaml:"healthcheck"`
		Init          bool              `yaml:"init"`
	}

	healthcheck struct {
		Interval string   `yaml:"interval"`
		Timeout  string   `yaml:"timeout"`
		Start    string   `yaml:"start_period"`
		Test     []string `yaml:"test"`
		Retries  int      `yaml:"retries"`
	}

	inlineFile struct {
		Content string `yaml:"content"`
	}

	fileMount struct {
		Source string `yaml:"source"`
		Target string `yaml:"target"`
		Mode   string `yaml:"mode"`
	}

	folderMount struct {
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
	composeProject = "nestor-files"
	composeService = "files"
	image          = "ghcr.io/crazy-max/samba:latest"
	// ownFolders holds the folders Nestor makes, inside the project's own one.
	ownFolders = "./folders/"
	port       = 445
	// portVariable is where someone may choose another one.
	portVariable = "NESTOR_FILES_PORT"
	// revisionLabel tells which version of the shares the running server opens.
	revisionLabel = "io.nestor.files.revision"
	// firstID is the account number of the first person, above those of the image.
	firstID = 2001
	// noPassword opens nothing: someone whose hash is lost cannot sign in until they get a new password.
	noPassword = "XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX"

	composeNote = "# Nestor writes this file from its « Partage de fichiers » page: the next change made there replaces what you change here.\n"

	// Everyone gives a name and a password, from a private network, and only sees the shares they may open. Files are
	// read and written as root in the container, and new ones get the owner of their folder: an app and the people can
	// then use the same files. No link leads out of a share.
	globalSettings = `[global]
server role = standalone server
server string = Nestor
netbios name = NESTOR
security = user
passdb backend = smbpasswd:/nestor/people
map to guest = never
restrict anonymous = 2
access based share enum = yes
server min protocol = SMB2_10
server multi channel support = no
disable netbios = yes
smb ports = 445
hosts allow = 127.0.0.0/8 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 100.64.0.0/10
hosts deny = 0.0.0.0/0
load printers = no
printing = bsd
printcap name = /dev/null
disable spoolss = yes
unix extensions = no
wide links = no
log level = 1
idmap config * : backend = tdb
idmap config * : range = 1000000-1999999
vfs objects = fruit streams_xattr
fruit:metadata = stream
fruit:model = MacSamba
fruit:posix_rename = yes
fruit:veto_appledouble = no
fruit:wipe_intentionally_left_blank_rfork = yes
fruit:delete_empty_adfiles = yes
inherit owner = windows and unix
inherit permissions = yes
map archive = no
`
)

func hashPassword(password string) string {
	var encoded []byte
	for _, unit := range utf16.Encode([]rune(password)) {
		encoded = binary.LittleEndian.AppendUint16(encoded, unit)
	}
	digest := md4.New()
	_, _ = digest.Write(encoded)
	return strings.ToUpper(hex.EncodeToString(digest.Sum(nil)))
}

func (p person) variable() string {
	return "FILES_" + strings.ToUpper(strings.ReplaceAll(p.Name, "-", "_"))
}

// render writes the project's Compose file and its .env.
func (s setup) render() (compose, env string, err error) {
	var settings, accounts, groups strings.Builder
	settings.WriteString(globalSettings)
	fmt.Fprintf(&groups, "root:x:0:\nnobody:x:65534:\nnestor:x:%d:\n", firstID)
	accounts.WriteString("root:x:0:0:root:/root:/sbin/nologin\nnobody:x:65534:65534:nobody:/:/sbin/nologin\n")
	var hashes, variables strings.Builder
	for _, someone := range s.People {
		fmt.Fprintf(&accounts, "%s:x:%d:%d::/:/sbin/nologin\n", someone.Name, someone.ID, firstID)
		fmt.Fprintf(&hashes, "%s:%d:%s:${%s:-%s}:[U          ]:LCT-00000001:\n", someone.Name, someone.ID, noPassword, someone.variable(), noPassword)
		fmt.Fprintf(&variables, "%s=%s\n", someone.variable(), someone.hash)
	}
	server := sharingServer{ //exhaustruct:enforce
		Image:         image,
		Hostname:      "nestor",
		Restart:       "unless-stopped",
		StopGrace:     "5s",
		Labels:        map[string]string{"nestor.hide": "true", revisionLabel: s.Revision},
		Healthcheck:   healthcheck{Interval: "30s", Timeout: "5s", Start: "10s", Test: []string{"CMD", "nc", "-z", "127.0.0.1", strconv.Itoa(port)}, Retries: 3},
		Entrypoint:    []string{"smbd", "-F", "--debug-stdout", "--no-process-group", "-s", "/nestor/settings"},
		Ports:         []string{fmt.Sprintf("0.0.0.0:${%s:-%d}:%d", portVariable, port, port)},
		CapabilityOut: []string{"ALL"},
		CapabilityIn:  []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETGID", "SETUID"},
		Security:      []string{"no-new-privileges:true"},
		Configs: []fileMount{
			{Source: "settings", Target: "/nestor/settings", Mode: "0444"},
			{Source: "people", Target: "/nestor/people", Mode: "0600"},
			{Source: "accounts", Target: "/etc/passwd", Mode: "0444"},
			{Source: "groups", Target: "/etc/group", Mode: "0444"},
		},
		Volumes: nil,
		// The image asks for a volume there, and Docker would leave an empty one behind at each break.
		Memory: []string{"/data"},
		Init:   true,
	}
	for index, shared := range s.Shares {
		people := append(append([]string{}, shared.Writers...), shared.Readers...)
		// Without a name there, everyone could open it.
		if len(people) == 0 {
			continue
		}
		target := "/shares/" + strconv.Itoa(index+1)
		fmt.Fprintf(&settings, "\n[%s]\npath = %s\nforce user = root\nforce group = share%d\nvalid users = %s\nread only = yes\n",
			shared.Name, target, index+1, strings.Join(people, " "))
		fmt.Fprintf(&groups, "share%d:x:%d:\n", index+1, shared.Group)
		if len(shared.Writers) > 0 {
			fmt.Fprintf(&settings, "write list = %s\n", strings.Join(shared.Writers, " "))
		}
		server.Volumes = append(server.Volumes, folderMount{ //exhaustruct:enforce
			Type:     "bind",
			Source:   shared.Folder,
			Target:   target,
			Bind:     bindOptions{CreateHostPath: strings.HasPrefix(shared.Folder, ownFolders)},
			ReadOnly: len(shared.Writers) == 0,
		})
	}
	content, err := yaml.Marshal(composeFile{ //exhaustruct:enforce
		Setup:    &s,
		Services: map[string]sharingServer{composeService: server},
		Configs: map[string]inlineFile{
			"settings": {Content: settings.String()},
			"people":   {Content: hashes.String()},
			"accounts": {Content: accounts.String()},
			"groups":   {Content: groups.String()},
		},
	})
	if err != nil {
		return "", "", fmt.Errorf("write the shares: %w", err)
	}
	if s.port != "" {
		fmt.Fprintf(&variables, "%s=%s\n", portVariable, s.port)
	}
	return composeNote + string(content), variables.String(), nil
}

// parse reads the shares back, or nothing from a project that Nestor did not write.
func parse(compose, env string) (*setup, error) {
	var file composeFile
	if err := yaml.Unmarshal([]byte(compose), &file); err != nil {
		return nil, fmt.Errorf("read the shares: %w", err)
	}
	if file.Setup == nil {
		return nil, nil
	}
	values, err := dotenv.UnmarshalWithLookup(env, nil)
	if err != nil {
		return nil, fmt.Errorf("read the shares: %w", err)
	}
	for index, someone := range file.Setup.People {
		file.Setup.People[index].hash = values[someone.variable()]
	}
	if _, wrong := strconv.ParseUint(values[portVariable], 10, 16); wrong == nil {
		file.Setup.port = values[portVariable]
	}
	return file.Setup, nil
}
