package hosting

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/compose-spec/compose-go/v2/loader"
	composeTypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/compose/v5/pkg/api"
	mobyClient "github.com/moby/moby/client"
	"go.yaml.in/yaml/v4"
	"gorm.io/gorm"

	kit "kit.getarcane.app"
	"kit.getarcane.app/docker"
	"kit.getarcane.app/docker/compat"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/arcane/v3/pkg/selfcontainer"
	"getarcane.dev/types/v3"
)

type (
	// ApplicationSource is the source read by the parent while holding its project lock.
	ApplicationSource struct {
		PlannedAt   time.Time
		ProjectID   string
		ProjectName string
		Directory   string
		ComposeFile string
		Content     []byte
	}

	planningAllocation struct {
		reservation Reservation
		policy      Capacity
	}

	planningTarget struct {
		id         string
		image      string
		generation string
		cpu        int64
		memory     int64
		swap       int64
	}
)

// PlanApplication reads the ledger and selected engine, then returns a Compose proposal.
// It neither attaches the project nor changes its reservation, files or containers.
func (s *Spaces) PlanApplication(ctx context.Context, spaceID string, request types.PlanHostingApplication, source ApplicationSource) (types.HostingApplicationPlan, error) {
	allocation, err := s.planningAllocation(ctx, spaceID, request)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	model, service, proposed, err := planCompose(ctx, source, allocation.reservation)
	if err != nil {
		return types.HostingApplicationPlan{}, common.Classify(common.ErrConflict, err)
	}
	if uniqueErr := uniquePlanningProject(s.db.WithContext(ctx), request.ProjectID, model.Name); uniqueErr != nil {
		return types.HostingApplicationPlan{}, uniqueErr
	}
	observation, _, err := s.observeCapacity(ctx)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	if reason := capacityObservationReason(allocation.policy, observation); reason != nil {
		return types.HostingApplicationPlan{}, common.Classify(common.ErrConflict, errors.New(reason.Message))
	}
	target, err := s.planningTarget(ctx, model, service, allocation, source.ComposeFile)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	latest, err := s.planningAllocation(ctx, spaceID, request)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	if latest.reservation.ID != allocation.reservation.ID || latest.reservation.CPUNano != allocation.reservation.CPUNano ||
		latest.reservation.MemoryBytes != allocation.reservation.MemoryBytes || latest.reservation.EngineFingerprint != allocation.reservation.EngineFingerprint {
		return types.HostingApplicationPlan{}, common.Classify(common.ErrConflict, errors.New("hosting reservation changed while planning; refresh and retry"))
	}
	finalObservation, _, err := s.observeCapacity(ctx)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	if reason := capacityObservationReason(latest.policy, finalObservation); reason != nil {
		return types.HostingApplicationPlan{}, common.Classify(common.ErrConflict, errors.New(reason.Message))
	}
	finalTarget, err := s.planningTarget(ctx, model, service, latest, source.ComposeFile)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	if target != finalTarget || time.Since(source.PlannedAt) < 0 || time.Since(source.PlannedAt) >= hostingObservationMaxAge {
		return types.HostingApplicationPlan{}, common.Classify(common.ErrConflict, errors.New("hosting target changed or the plan expired; refresh and retry"))
	}
	if _, err = s.planningAllocation(ctx, spaceID, request); err != nil {
		return types.HostingApplicationPlan{}, err
	}
	if uniqueErr := uniquePlanningProject(s.db.WithContext(ctx), request.ProjectID, model.Name); uniqueErr != nil {
		return types.HostingApplicationPlan{}, uniqueErr
	}
	return types.HostingApplicationPlan{ //exhaustruct:enforce
		PlannedAt:            source.PlannedAt,
		ExpiresAt:            source.PlannedAt.Add(hostingObservationMaxAge),
		SpaceID:              spaceID,
		ProjectID:            source.ProjectID,
		ProjectName:          source.ProjectName,
		ComposeProject:       model.Name,
		ComposeFile:          source.ComposeFile,
		ServiceName:          service,
		ContainerID:          target.id,
		ContainerFingerprint: kit.SHA256Hex(fmt.Sprintf("%q\n%q\n%q\n%d\n%d\n%d", target.id, target.image, target.generation, target.cpu, target.memory, target.swap)),
		EngineFingerprint:    allocation.reservation.EngineFingerprint,
		SourceSHA256:         kit.SHA256Hex(string(source.Content)),
		ProposedSourceSHA256: kit.SHA256Hex(string(proposed)),
		ComposeContent:       string(proposed),
		SpaceRevision:        request.Revision,
		PolicyRevision:       request.PolicyRevision,
		CPUNano:              allocation.reservation.CPUNano,
		MemoryBytes:          allocation.reservation.MemoryBytes,
		MemorySwapBytes:      allocation.reservation.MemoryBytes,
		BudgetsEnforced:      false,
		RuntimeChanged:       false,
		ComposeChanged:       false,
	}, nil
}

func (s *Spaces) planningAllocation(ctx context.Context, spaceID string, request types.PlanHostingApplication) (planningAllocation, error) {
	var result planningAllocation
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		policy, err := loadCapacity(tx)
		if err != nil {
			return err
		}
		if !policy.Configured {
			return common.Classify(common.ErrConflict, errors.New("configure hosting capacity before planning an application"))
		}
		if policy.Revision != request.PolicyRevision {
			return errCapacityRevision
		}
		if _, _, err = availableCapacity(policy); err != nil {
			return err
		}
		space, err := loadSpace(tx, spaceID)
		if err != nil {
			return err
		}
		if space.Revision != request.Revision {
			return errSpaceRevision
		}
		if space.ArchivedAt != nil || space.ProjectCount != 0 {
			return common.Classify(common.ErrConflict, errors.New("application planning requires an active empty hosting space"))
		}
		reservation, err := loadReservation(tx, spaceID)
		if err != nil {
			return err
		}
		if reservation == nil {
			return common.Classify(common.ErrConflict, errors.New("reserve the hosting space before planning an application"))
		}
		if reservation.EngineFingerprint != policy.EngineFingerprint || reservation.CPUNano <= 0 || reservation.MemoryBytes < 6*bytesPerMiB ||
			reservation.CPUNano > policy.ReservedCPUNano || reservation.MemoryBytes > policy.ReservedMemoryBytes {
			return errCapacityLedger
		}
		var memberships int64
		if err = tx.Model(&Membership{}).Where("project_id = ?", request.ProjectID).Count(&memberships).Error; err != nil {
			return fmt.Errorf("read hosting project attachment: %w", err)
		}
		if memberships != 0 {
			return errProjectLinked
		}
		result = planningAllocation{policy: policy, reservation: *reservation}
		return nil
	})
	return result, err
}

func uniquePlanningProject(db *gorm.DB, projectID, name string) error {
	var records []struct {
		ComposeProjectName *string
		ID                 string
		Name               string
	}
	if err := db.Table("projects").Select("id", "name", "compose_project_name").Find(&records).Error; err != nil {
		return fmt.Errorf("read project identities for hosting plan: %w", err)
	}
	found := false
	for _, record := range records {
		if record.ID == projectID {
			found = projects.NormalizeProjectName(record.Name) == name
		}
		if record.ID != projectID && (projects.NormalizeProjectName(record.Name) == name || kit.FromPtr(record.ComposeProjectName) == name) {
			return common.Classify(common.ErrConflict, errors.New("the Compose identity is shared by another project"))
		}
	}
	if !found {
		return common.Classify(common.ErrConflict, errors.New("the hosting project identity changed or no longer exists"))
	}
	return nil
}

func (s *Spaces) planningTarget(ctx context.Context, project *composeTypes.Project, service string, allocation planningAllocation, composeFile string) (planningTarget, error) {
	return s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (planningTarget, error) {
		info, err := cli.Info(ctx, mobyClient.InfoOptions{})
		if err != nil {
			return planningTarget{}, common.Classify(common.ErrUnavailable, errors.New("the hosting engine could not be observed"))
		}
		if capabilityErr := validateAdmissionEngine(info.Info); capabilityErr != nil {
			return planningTarget{}, capabilityErr
		}
		if kit.SHA256Hex(strings.TrimSpace(info.Info.ID)) != allocation.policy.EngineFingerprint || !info.Info.SwapLimit {
			return planningTarget{}, common.Classify(common.ErrConflict, errors.New("application planning requires the reserved engine and announced memory plus swap limit support"))
		}
		listed, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{
			All: true, Limit: hostingInventoryLimit + 1, Filters: make(mobyClient.Filters).Add("label", api.ProjectLabel+"="+project.Name),
		})
		if err != nil {
			return planningTarget{}, common.Classify(common.ErrUnavailable, errors.New("the hosting target inventory could not be observed"))
		}
		if len(listed.Items) != 1 {
			return planningTarget{}, common.Classify(common.ErrConflict, errors.New("application planning requires exactly one existing container for the project, including stopped containers"))
		}
		inspected, err := compat.ContainerInspectWithCompatibility(ctx, cli, listed.Items[0].ID, mobyClient.ContainerInspectOptions{})
		if err != nil {
			return planningTarget{}, common.Classify(common.ErrConflict, errors.New("the hosting target could not be inspected"))
		}
		container := inspected.Container
		labels := kit.FromPtr(container.Config).Labels
		_, identityErr := hex.DecodeString(container.ID)
		if identityErr != nil || len(container.ID) != 64 || container.ID != listed.Items[0].ID || container.HostConfig == nil || container.Config == nil ||
			docker.ComposeProjectLabel(labels) != project.Name || docker.ComposeServiceLabel(labels) != service ||
			labels[selfcontainer.InternalResourceLabel] == "true" || labels["com.docker.swarm.service.id"] != "" ||
			labels[api.HookLabel] != "" || labels[projects.JobRunLabel] != "" ||
			(labels[api.OneoffLabel] != "" && !strings.EqualFold(labels[api.OneoffLabel], "false")) {
			return planningTarget{}, common.Classify(common.ErrConflict, errors.New("the hosting target must be an ordinary container with the exact project and service identity"))
		}
		workingDir := labels[api.WorkingDirLabel]
		configFiles := strings.Split(labels[api.ConfigFilesLabel], ",")
		if !filepath.IsAbs(workingDir) || filepath.Clean(workingDir) != filepath.Clean(project.WorkingDir) ||
			len(configFiles) != 1 || !filepath.IsAbs(configFiles[0]) || filepath.Clean(configFiles[0]) != filepath.Clean(composeFile) {
			return planningTarget{}, common.Classify(common.ErrConflict, errors.New("the hosting target Compose paths do not match the reviewed source"))
		}
		if container.Config.Image != project.Services[service].Image {
			return planningTarget{}, common.Classify(common.ErrConflict, errors.New("the hosting target image reference differs from the Compose service"))
		}
		host := container.HostConfig
		if host.NanoCPUs <= 0 || host.NanoCPUs >= int64(info.Info.NCPU)*nanoCPUsPerCPU || host.Memory <= 0 || host.Memory >= info.Info.MemTotal ||
			host.CPUPeriod != 0 || host.CPUQuota != 0 || host.CpusetCpus != "" || host.MemoryReservation > allocation.reservation.MemoryBytes {
			return planningTarget{}, common.Classify(common.ErrConflict, errors.New(
				"the hosting target must have supported explicit limits below host totals and no incompatible CPU or memory reservation settings",
			))
		}
		finalInfo, err := cli.Info(ctx, mobyClient.InfoOptions{})
		if err != nil {
			return planningTarget{}, common.Classify(common.ErrUnavailable, errors.New("the hosting engine could not be rechecked"))
		}
		if finalInfo.Info.ID != info.Info.ID || finalInfo.Info.NCPU != info.Info.NCPU || finalInfo.Info.MemTotal != info.Info.MemTotal || !finalInfo.Info.SwapLimit {
			return planningTarget{}, common.Classify(common.ErrConflict, errors.New("the hosting engine changed while inspecting the target"))
		}
		return planningTarget{
			id: container.ID, image: container.Image, cpu: host.NanoCPUs, memory: host.Memory, swap: host.MemorySwap,
			generation: labels[api.ConfigHashLabel],
		}, nil
	})
}

func planCompose(ctx context.Context, source ApplicationSource, reservation Reservation) (*composeTypes.Project, string, []byte, error) {
	var document yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(source.Content))
	if err := decoder.Decode(&document); err != nil {
		return nil, "", nil, fmt.Errorf("parse hosting Compose source: %w", err)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, "", nil, errors.New("hosting application planning requires one YAML document")
	}
	if err := validatePlanningYAML(&document); err != nil {
		return nil, "", nil, err
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, "", nil, errors.New("hosting Compose source must contain a mapping")
	}
	root := document.Content[0]
	for _, key := range []string{"include", "jobs", "configs", "secrets", "models"} {
		if planningMapping(root, key) != nil {
			return nil, "", nil, fmt.Errorf("hosting application planning does not support Compose field %s", key)
		}
	}
	services := planningMapping(root, "services")
	if services == nil || services.Kind != yaml.MappingNode || len(services.Content) != 2 || services.Content[1].Kind != yaml.MappingNode {
		return nil, "", nil, errors.New("hosting application planning requires exactly one service definition")
	}
	for _, key := range []string{
		"extends", "env_file", "label_file", "build", "profiles", "pre_start", "post_start", "pre_stop", "develop", "provider", "configs", "secrets", "models",
		"cpu_period", "cpu_quota", "cpu_count", "cpu_percent", "cpu_rt_runtime", "cpu_rt_period", "cpuset",
	} {
		if planningMapping(services.Content[1], key) != nil {
			return nil, "", nil, fmt.Errorf("hosting application planning does not support Compose service field %s", key)
		}
	}
	model, err := loadPlanningCompose(ctx, source, source.Content)
	if err != nil {
		return nil, "", nil, err
	}
	if len(model.Services) != 1 || len(model.AllServices()) != 1 || len(model.AllJobs()) != 0 || model.Name != projects.NormalizeProjectName(source.ProjectName) {
		return nil, "", nil, errors.New("hosting application planning requires one service and an unambiguous project name")
	}
	var serviceName string
	for name, service := range model.Services {
		if serviceErr := validatePlanningService(&service, services.Content[1], reservation); serviceErr != nil {
			return nil, "", nil, serviceErr
		}
		serviceName = name
	}
	cpuLimit := fmt.Sprintf("%d.%09d", reservation.CPUNano/nanoCPUsPerCPU, reservation.CPUNano%nanoCPUsPerCPU)
	updated, err := projects.SetServiceResourceLimits(source.Content, serviceName, projects.ResourceLimits{
		CPUs: cpuLimit, Memory: strconv.FormatInt(reservation.MemoryBytes, 10),
	})
	if err != nil {
		return nil, "", nil, err
	}
	if parseErr := yaml.Unmarshal(updated, &document); parseErr != nil {
		return nil, "", nil, parseErr
	}
	serviceNode := planningMapping(planningMapping(document.Content[0], "services"), serviceName)
	if serviceNode == nil {
		return nil, "", nil, errors.New("hosting service is not present in the Compose source")
	}
	nested := planningMapping(planningMapping(planningMapping(serviceNode, "deploy"), "resources"), "limits")
	verifiedCPU := false
	for _, node := range []*yaml.Node{planningMapping(serviceNode, "cpus"), planningMapping(nested, "cpus")} {
		if node != nil {
			if node.Kind != yaml.ScalarNode || node.Value != cpuLimit {
				return nil, "", nil, errors.New("the proposed hosting CPU limit could not be verified")
			}
			verifiedCPU = true
		}
	}
	if !verifiedCPU {
		return nil, "", nil, errors.New("the proposed hosting CPU limit is missing")
	}
	swap := planningMapping(serviceNode, "memswap_limit")
	if swap == nil {
		serviceNode.Content = append(serviceNode.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "memswap_limit"},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: strconv.FormatInt(reservation.MemoryBytes, 10)},
		)
	} else {
		swap.Value = strconv.FormatInt(reservation.MemoryBytes, 10)
		swap.Tag = "!!str"
	}
	proposed, err := yaml.Marshal(&document)
	if err != nil {
		return nil, "", nil, err
	}
	verified, err := loadPlanningCompose(ctx, source, proposed)
	if err != nil {
		return nil, "", nil, fmt.Errorf("validate proposed hosting Compose: %w", err)
	}
	service := verified.Services[serviceName]
	if limitsErr := validatePlannedLimits(&service, serviceNode, reservation); limitsErr != nil {
		return nil, "", nil, limitsErr
	}
	return model, serviceName, proposed, nil
}

func validatePlannedLimits(service *composeTypes.ServiceConfig, source *yaml.Node, reservation Reservation) error {
	nested := planningMapping(planningMapping(planningMapping(source, "deploy"), "resources"), "limits")
	var deployLimits *composeTypes.Resource
	if service.Deploy != nil {
		deployLimits = service.Deploy.Resources.Limits
	}
	// Match the Compose SDK's float32-to-NanoCPU conversion, not only the YAML text.
	if planningMapping(source, "cpus") != nil && int64(service.CPUS*1e9) != reservation.CPUNano ||
		planningMapping(nested, "cpus") != nil && (deployLimits == nil || int64(deployLimits.NanoCPUs*1e9) != reservation.CPUNano) {
		return errors.New("the proposed hosting CPU limit cannot be represented exactly by Compose; choose a different CPU reservation")
	}
	directMemory := planningMapping(source, "mem_limit") != nil
	deployMemory := planningMapping(nested, "memory") != nil
	if !directMemory && !deployMemory || int64(service.MemSwapLimit) != reservation.MemoryBytes ||
		directMemory && int64(service.MemLimit) != reservation.MemoryBytes ||
		deployMemory && (deployLimits == nil || int64(deployLimits.MemoryBytes) != reservation.MemoryBytes) {
		return errors.New("the proposed hosting memory and swap limits could not be verified")
	}
	return nil
}

func validatePlanningService(service *composeTypes.ServiceConfig, source *yaml.Node, reservation Reservation) error {
	if service.GetScale() != 1 || service.Build != nil || len(service.PostStart) != 0 || len(service.PreStop) != 0 || len(service.Profiles) != 0 ||
		service.Deploy != nil && service.Deploy.Mode != "" && service.Deploy.Mode != "replicated" {
		return errors.New("hosting application planning does not support replicas, builds, profiles or lifecycle hooks")
	}
	for _, value := range service.Environment {
		if value == nil {
			return errors.New("hosting application planning requires explicit environment values in Compose")
		}
	}
	if int64(service.MemReservation) > reservation.MemoryBytes ||
		service.Deploy != nil && service.Deploy.Resources.Reservations != nil && int64(service.Deploy.Resources.Reservations.MemoryBytes) > reservation.MemoryBytes {
		return errors.New("compose memory reservations exceed the proposed hosting memory limit")
	}
	resources := planningMapping(planningMapping(source, "deploy"), "resources")
	if cpu := planningMapping(planningMapping(resources, "reservations"), "cpus"); cpu != nil {
		value, ok := new(big.Rat).SetString(cpu.Value)
		if !ok || value.Sign() < 0 || value.Cmp(new(big.Rat).SetFrac64(reservation.CPUNano, nanoCPUsPerCPU)) > 0 {
			return errors.New("compose CPU reservations exceed the proposed hosting CPU limit")
		}
	}
	return nil
}

func loadPlanningCompose(ctx context.Context, source ApplicationSource, content []byte) (*composeTypes.Project, error) {
	return loader.LoadWithContext(ctx, composeTypes.ConfigDetails{
		WorkingDir: source.Directory, ConfigFiles: []composeTypes.ConfigFile{{Content: content}},
	}, func(options *loader.Options) {
		options.SetProjectName(projects.NormalizeProjectName(source.ProjectName), false)
		options.ResolvePaths = false
		options.SkipResolveEnvironment = true
	})
}

func validatePlanningYAML(node *yaml.Node) error {
	if node.Kind == yaml.AliasNode || node.Anchor != "" || node.Kind == yaml.ScalarNode && strings.Contains(node.Value, "$") {
		return errors.New("hosting application planning requires literal Compose values without YAML anchors or interpolation")
	}
	for _, child := range node.Content {
		if err := validatePlanningYAML(child); err != nil {
			return err
		}
	}
	return nil
}

func planningMapping(node *yaml.Node, key string) *yaml.Node {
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
