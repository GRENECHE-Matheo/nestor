package hosting

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"
	"unicode"

	"github.com/compose-spec/compose-go/v2/loader"
	composeTypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/types/v3"
)

type (
	// Service prepares local Compose projects without touching the runtime or filesystem.
	Service struct{}

	composeDocument struct {
		Services map[string]composeService `yaml:"services"`
		Volumes  map[string]struct{}       `yaml:"volumes,omitempty"`
		Name     string                    `yaml:"name"`
		Hosting  hostingMetadata           `yaml:"x-nestor-hosting"`
	}

	hostingMetadata struct {
		Access                 string `yaml:"access"`
		Version                int    `yaml:"version"`
		StorageBudgetMiB       int64  `yaml:"storage-budget-mib"`
		StorageBudgetEnforced  bool   `yaml:"storage-budget-enforced"`
		RemoteAccessConfigured bool   `yaml:"remote-access-configured"`
	}

	composeService struct {
		Image       string          `yaml:"image"`
		Expose      []string        `yaml:"expose,omitempty"`
		Ports       []composePort   `yaml:"ports,omitempty"`
		Volumes     []composeVolume `yaml:"volumes,omitempty"`
		CPUs        float64         `yaml:"cpus"`
		MemoryLimit int64           `yaml:"mem_limit"`
		MemorySwap  int64           `yaml:"memswap_limit"`
	}

	composePort struct {
		Published string `yaml:"published"`
		HostIP    string `yaml:"host_ip"`
		Protocol  string `yaml:"protocol"`
		Target    int    `yaml:"target"`
	}

	composeVolume struct {
		Type   string `yaml:"type"`
		Source string `yaml:"source"`
		Target string `yaml:"target"`
	}
)

const (
	bytesPerMiB     = 1024 * 1024
	maxResourceMiB  = math.MaxInt64 / bytesPerMiB
	maxCPUs         = math.MaxInt64 / 1_000_000_000
	preparationNote = "# Prepared by Nestor; review before creating or deploying a project.\n" +
		"# CPU and memory are container limits, not reservations. Host capacity and support are not checked.\n" +
		"# Storage budget is indicative, not enforced. Named volumes and logs have no disk quota.\n" +
		"# No remote tunnel, reverse proxy, DNS or TLS has been configured.\n"
)

func (Service) Prepare(ctx context.Context, request types.PrepareHostingProject) (types.HostingProjectPreparation, error) {
	if err := validate(request); err != nil {
		return types.HostingProjectPreparation{}, err
	}

	access := "internal"
	loopbackURL := ""
	var exposed []string
	var ports []composePort
	var mounts []composeVolume
	var volumes map[string]struct{}
	if request.ContainerPort > 0 {
		exposed = []string{strconv.Itoa(request.ContainerPort)}
	}
	if request.HostPort > 0 {
		access = "loopback"
		loopbackURL = "http://127.0.0.1:" + strconv.Itoa(request.HostPort)
		ports = []composePort{{ //exhaustruct:enforce
			Target:    request.ContainerPort,
			Published: strconv.Itoa(request.HostPort),
			HostIP:    "127.0.0.1",
			Protocol:  "tcp",
		}}
	}
	if request.VolumeTarget != "" {
		mounts = []composeVolume{{ //exhaustruct:enforce
			Type:   "volume",
			Source: "data",
			Target: request.VolumeTarget,
		}}
		volumes = map[string]struct{}{"data": {}}
	}
	document := composeDocument{ //exhaustruct:enforce
		Name: request.Name,
		Hosting: hostingMetadata{ //exhaustruct:enforce
			Version:                1,
			Access:                 access,
			StorageBudgetMiB:       request.StorageBudgetMiB,
			StorageBudgetEnforced:  false,
			RemoteAccessConfigured: false,
		},
		Services: map[string]composeService{
			"app": { //exhaustruct:enforce
				Image:       request.Image,
				CPUs:        request.CPUs,
				MemoryLimit: request.MemoryMiB * bytesPerMiB,
				MemorySwap:  request.MemoryMiB * bytesPerMiB,
				Expose:      exposed,
				Ports:       ports,
				Volumes:     mounts,
			},
		},
		Volumes: volumes,
	}
	content, err := yaml.Marshal(document)
	if err != nil {
		return types.HostingProjectPreparation{}, fmt.Errorf("encode hosting Compose file: %w", err)
	}
	_, err = loader.LoadWithContext(ctx, composeTypes.ConfigDetails{
		WorkingDir:  "/",
		ConfigFiles: []composeTypes.ConfigFile{{Filename: "compose.yaml", Content: content}},
		Environment: map[string]string{},
	}, func(options *loader.Options) {
		options.SkipInterpolation = true
		options.SetProjectName(request.Name, true)
	})
	if err != nil {
		return types.HostingProjectPreparation{}, fmt.Errorf("validate prepared hosting Compose file: %w", err)
	}

	return types.HostingProjectPreparation{ //exhaustruct:enforce
		Name:                   request.Name,
		ComposeContent:         preparationNote + string(content),
		Access:                 access,
		LoopbackURL:            loopbackURL,
		StorageBudgetMiB:       request.StorageBudgetMiB,
		StorageBudgetEnforced:  false,
		RemoteAccessConfigured: false,
	}, nil
}

func validate(request types.PrepareHostingProject) error {
	checks := []struct {
		field   string
		message string
		invalid bool
	}{
		{
			field:   "name",
			message: "name must contain 1 to 63 lowercase letters, digits, hyphens or underscores and start with a letter or digit",
			invalid: request.Name == "" || len(request.Name) > 63 || loader.NormalizeProjectName(request.Name) != request.Name,
		},
		{
			field:   "image",
			message: "image must be an explicit container image reference of at most 255 characters without interpolation",
			invalid: request.Image == "" || len(request.Image) > 255 || strings.Contains(request.Image, "$") || strings.TrimSpace(request.Image) != request.Image,
		},
		{
			field:   "cpus",
			message: "cpus must be finite and between 0.01 and 9223372036",
			invalid: math.IsNaN(request.CPUs) || math.IsInf(request.CPUs, 0) || request.CPUs < 0.01 || request.CPUs > maxCPUs,
		},
		{
			field:   "memoryMiB",
			message: "memoryMiB must be between 6 and 8796093022207",
			invalid: request.MemoryMiB < 6 || request.MemoryMiB > maxResourceMiB,
		},
		{
			field:   "containerPort",
			message: "containerPort must be 0 or a TCP port between 1 and 65535",
			invalid: request.ContainerPort < 0 || request.ContainerPort > 65535,
		},
		{
			field:   "hostPort",
			message: "hostPort must be 0 or a TCP port between 1 and 65535 with containerPort set",
			invalid: request.HostPort < 0 || request.HostPort > 65535 || (request.HostPort > 0 && request.ContainerPort == 0),
		},
		{
			field:   "volumeTarget",
			message: "volumeTarget must be a clean absolute Linux path below / without interpolation or control characters",
			invalid: request.VolumeTarget != "" && (len(request.VolumeTarget) > 1024 || !path.IsAbs(request.VolumeTarget) ||
				request.VolumeTarget == "/" || path.Clean(request.VolumeTarget) != request.VolumeTarget ||
				strings.ContainsAny(request.VolumeTarget, "$\\") || strings.IndexFunc(request.VolumeTarget, unicode.IsControl) >= 0),
		},
		{
			field:   "storageBudgetMiB",
			message: "storageBudgetMiB must be between 0 and 8796093022207; a positive budget requires volumeTarget and is not enforced",
			invalid: request.StorageBudgetMiB < 0 || request.StorageBudgetMiB > maxResourceMiB ||
				(request.StorageBudgetMiB > 0 && request.VolumeTarget == ""),
		},
	}
	for _, check := range checks {
		if check.invalid {
			return common.Classify(common.ErrValidation, &types.FieldError{Field: check.field, Err: errors.New(check.message)})
		}
	}
	if _, err := reference.ParseNormalizedNamed(request.Image); err != nil {
		return common.Classify(common.ErrValidation, &types.FieldError{Field: "image", Err: fmt.Errorf("invalid container image: %w", err)})
	}
	return nil
}
