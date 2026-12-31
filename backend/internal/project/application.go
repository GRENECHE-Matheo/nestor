package project

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	composeTypes "github.com/compose-spec/compose-go/v2/types"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/arcane/v3/pkg/selfcontainer"
	"getarcane.dev/types/v3"
)

const appProjectLabel = "com.docker.compose.project"

var errAppChanged = common.Classify(common.ErrConflict, errors.New("installation changed, please review it again"))

// ArchivedComposeProjects keeps cleanups away from retained containers and detached named volumes.
func (s *ProjectService) ArchivedComposeProjects(ctx context.Context) (map[string]bool, error) {
	var archived []Project
	if err := s.db.WithContext(ctx).Select("name", "compose_project_name").Where("is_archived = ?", true).Find(&archived).Error; err != nil {
		return nil, fmt.Errorf("read saved installations: %w", err)
	}
	names := make(map[string]bool, len(archived))
	for _, p := range archived {
		names[projects.NormalizeProjectName(p.Name)] = true
		if name := kit.FromPtr(p.ComposeProjectName); name != "" {
			names[name] = true
		}
	}
	delete(names, "")
	return names, nil
}

// PreviewAppChange is recomputed under the project lock when the user confirms.
// No environment values, folder contents or credentials are returned to the page.
func (s *ProjectService) PreviewAppChange(ctx context.Context, id string) (types.AppChangePlan, error) {
	p, err := s.GetProjectFromDatabaseByID(ctx, id)
	if err != nil {
		return types.AppChangePlan{}, err
	}
	return s.appPlan(ctx, p)
}

func (s *ProjectService) appPlan(ctx context.Context, p *Project) (types.AppChangePlan, error) {
	var empty types.AppChangePlan
	if kit.FromPtr(p.GitOpsManagedBy) != "" {
		return empty, common.Classify(common.ErrConflict, errors.New("managed by GitOps"))
	}
	model, err := s.loadComposeProjectForProject(ctx, p, nil)
	if err != nil {
		return empty, err
	}
	name := model.Name
	if name == "" || name == "nestor" || name == "nestor-packs" || len(model.Services) == 0 {
		return empty, common.Classify(common.ErrValidation, errors.New("protected or empty project"))
	}
	scope, cancel := context.WithTimeout(ctx, s.dockerService.CallTimeout(dockerInternal.TimeoutDockerAPI))
	defer cancel()
	cli, err := s.dockerService.GetClient(scope)
	if err != nil {
		return empty, err
	}
	ownID := ""
	if selfcontainer.RunningInContainer() {
		self, selfErr := selfcontainer.InspectCurrentArcaneContainer(scope, cli)
		if selfErr != nil || self == nil || self.Config == nil || self.ID == "" || self.Config.Labels[appProjectLabel] == name {
			return empty, common.Classify(common.ErrConflict, errors.New("cannot exclude the Nestor service"))
		}
		ownID = self.ID
	}
	list, err := cli.ContainerList(scope, mobyClient.ContainerListOptions{All: true})
	if err != nil {
		return empty, err
	}
	dir := p.Path
	if mapper := s.projectPathMapper(ctx); mapper != nil {
		dir, _, err = mapper.ContainerToHost(p.Path)
		if err != nil {
			return empty, err
		}
	}
	plan := types.AppChangePlan{Name: p.Name, Archived: p.IsArchived, Services: model.ServiceNames(), CanErase: s.EnsureProjectPathUnderRoot(ctx, p) == nil}
	if checkErr := s.soleDirectory(ctx, types.Project{ID: p.ID, Name: p.Name, Path: p.Path}); checkErr != nil {
		return empty, checkErr
	}
	if resolved, e := projects.ResolveDirectoryIdentity(p.Path); e != nil || filepath.Clean(resolved) != filepath.Clean(p.Path) {
		plan.CanErase = false
	}
	if plan.CanErase {
		check, stop := context.WithTimeout(ctx, 2*time.Second)
		plan.CanErase = projects.CheckDirectoryRemoval(check, p.Path) == nil
		stop()
	}
	for _, vol := range model.Volumes {
		if vol.External {
			plan.External = true
			// Keep the volume attached. Its labels belong to its owner, so an archive label cannot protect it.
			plan.RetainContainers = true
			continue
		}
		plan.Volumes = append(plan.Volumes, vol.Name)
		if !strings.HasPrefix(vol.Name, name+"_") {
			plan.CanErase = false
		}
		if plan.CanErase {
			inspect, inspectErr := cli.VolumeInspect(scope, vol.Name, mobyClient.VolumeInspectOptions{})
			if inspectErr != nil || inspect.Volume.Labels[appProjectLabel] != name {
				plan.CanErase = false
			}
		}
	}
	slices.Sort(plan.Volumes)
	for _, service := range model.Services {
		for _, v := range service.Volumes {
			if v.Type == composeTypes.VolumeTypeBind && !projects.IsSafeSubdirectory(dir, v.Source) {
				plan.External = true
			}
		}
	}
	members, checkErr := reviewMembers(&plan, model, list.Items, dir, ownID)
	if checkErr != nil {
		return empty, checkErr
	}
	if plan.Archived {
		plan.BusyPorts = occupiedAppPorts(model, list.Items)
	}
	snapshot, marshalErr := json.Marshal([]any{p.ID, p.Path, model.Name, plan, members, model.Services, model.Volumes}, json.Deterministic(true))
	if marshalErr != nil {
		return empty, marshalErr
	}
	plan.Revision = fmt.Sprintf("%x", sha256.Sum256(snapshot))
	return plan, nil
}

// An installation can be kept for months while another app takes its port.
// Check fixed bindings before unarchiving or restarting any service in the project.
func occupiedAppPorts(model *composeTypes.Project, items []mobyContainer.Summary) []types.AppPortConflict {
	var busy []types.AppPortConflict
	for _, c := range items {
		if c.Labels[appProjectLabel] == model.Name || len(c.Names) == 0 || (c.State != "running" && c.State != "paused" && c.State != "restarting") {
			continue
		}
		for _, bound := range c.Ports {
			if bound.PublicPort == 0 {
				continue
			}
			port := int(bound.PublicPort)
			for _, service := range model.Services {
				if slices.ContainsFunc(service.Ports, func(wanted composeTypes.ServicePortConfig) bool {
					if wanted.Published != strconv.Itoa(port) || cmp.Or(wanted.Protocol, "tcp") != bound.Type {
						return false
					}
					host, parseErr := netip.ParseAddr(wanted.HostIP)
					if wanted.HostIP == "" || !bound.IP.IsValid() {
						return true
					}
					return parseErr == nil && host.BitLen() == bound.IP.BitLen() && (host.IsUnspecified() || bound.IP.IsUnspecified() || host == bound.IP)
				}) {
					busy = append(busy, types.AppPortConflict{App: strings.TrimPrefix(c.Names[0], "/"), Port: port})
					break
				}
			}
		}
	}
	slices.SortFunc(busy, func(a, b types.AppPortConflict) int {
		return cmp.Or(cmp.Compare(a.Port, b.Port), strings.Compare(a.App, b.App))
	})
	return slices.Compact(busy)
}

func reviewMembers(plan *types.AppChangePlan, model *composeTypes.Project, items []mobyContainer.Summary, dir, ownID string) ([]string, error) {
	var members []string
	for _, c := range items {
		if c.Labels[appProjectLabel] != model.Name {
			for _, m := range c.Mounts {
				if slices.Contains(plan.Volumes, m.Name) || (string(m.Type) == "bind" && projects.IsSafeSubdirectory(dir, m.Source)) {
					plan.CanErase = false
				}
			}
			continue
		}
		svc, ok := model.Services[c.Labels["com.docker.compose.service"]]
		if !ok || c.ID == ownID || len(c.Names) == 0 || (plan.Archived && c.State != "exited" && c.State != "created") {
			return nil, errAppChanged
		}
		members = append(members, c.ID)
		plan.Containers = append(plan.Containers, strings.TrimPrefix(c.Names[0], "/"))
		reviewMounts(plan, model, svc.Volumes, c.Mounts, dir)
	}
	slices.Sort(plan.Containers)
	slices.Sort(members)
	return members, nil
}

func reviewMounts(plan *types.AppChangePlan, model *composeTypes.Project, volumes []composeTypes.ServiceVolumeConfig, mounts []mobyContainer.MountPoint, dir string) {
	// An anonymous volume or data in the writable layer cannot be reattached by a fresh Compose up.
	durable := false
	for _, m := range mounts {
		if !m.RW {
			continue
		}
		for _, v := range volumes {
			if v.Target != m.Destination || v.ReadOnly {
				continue
			}
			// A bind to a host device, socket or shared folder does not mean the app saves its settings there.
			if v.Type == composeTypes.VolumeTypeBind && v.Source == m.Source && projects.IsSafeSubdirectory(dir, m.Source) {
				durable = true
			}
			if v.Type == composeTypes.VolumeTypeVolume && v.Source != "" && model.Volumes[v.Source].Name == m.Name {
				durable = true
			}
		}
		if string(m.Type) == "volume" && !slices.ContainsFunc(volumes, func(v composeTypes.ServiceVolumeConfig) bool {
			return v.Target == m.Destination && v.Source != "" && model.Volumes[v.Source].Name == m.Name
		}) {
			plan.RetainContainers = true
			plan.CanErase = false
		}
	}
	if !durable {
		plan.RetainContainers = true
	}
}

// ChangeInstalledApp keeps the same project ID, Compose files and storage on a reversible uninstall.
func (s *ProjectService) ChangeInstalledApp(ctx context.Context, id string, input types.AppChange, actor types.Actor) error {
	unlock, err := s.LockProject(ctx, "change installed app", id)
	if err != nil {
		return err
	}
	defer unlock()
	p, err := s.GetProjectFromDatabaseByID(ctx, id)
	if err != nil {
		return err
	}
	plan, err := s.appPlan(ctx, p)
	if err != nil {
		return err
	}
	if input.Revision != plan.Revision {
		return errAppChanged
	}
	// Finish the archive even if the last container disappears from the home screen mid-request.
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
	defer cancel()
	switch input.Action {
	case "keep":
		if plan.Archived {
			return errAppChanged
		}
		if plan.RetainContainers {
			err = s.stopProject(run, id, plan.Services, actor)
		} else {
			err = s.downProject(run, p, actor)
		}
		if err != nil {
			return err
		}
		return s.archiveProject(run, id, actor)
	case "restore":
		if !plan.Archived || len(plan.BusyPorts) > 0 {
			return errAppChanged
		}
		if unarchiveErr := s.unarchiveProject(run, id, actor); unarchiveErr != nil {
			return unarchiveErr
		}
		if len(plan.Containers) > 0 {
			err = s.startProject(run, id, plan.Services, actor)
		} else {
			err = s.deployProject(run, id, actor, &types.ProjectDeployOptions{PullPolicy: "missing"}, nil)
		}
		if err != nil {
			recoverCtx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer done()
			return errors.Join(err, s.archiveProject(recoverCtx, id, actor))
		}
		return nil
	case "erase":
		if !plan.CanErase || input.Confirmation != plan.Name {
			return errAppChanged
		}
		return s.destroyProject(run, id, types.ProjectDestroyOptions{RemoveVolumes: true, RemoveFiles: true}, actor)
	default:
		return common.Classify(common.ErrValidation, errors.New("unknown app action"))
	}
}
