package backup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	mobyMount "github.com/moby/moby/api/types/mount"
	mobyClient "github.com/moby/moby/client"

	kit "kit.getarcane.app"
	"kit.getarcane.app/docker"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	RestoreState struct {
		Redeploy *bool                            `json:"redeploy,omitempty"`
		SafetyID string                           `json:"safetyId,omitempty"`
		Create   []mobyClient.VolumeCreateOptions `json:"create,omitempty"`
		Created  []string                         `json:"created,omitempty"`
		MayStop  bool                             `json:"mayStop"`
		Running  bool                             `json:"running"`
	}

	RestoreSteps struct {
		Docker       *dockerInternal.DockerClientService
		DeleteVolume func(ctx context.Context, name string, user types.Actor) error
		Report       func(ctx context.Context, message string)
		Record       func(ctx context.Context, state RestoreState) error
		Hold         func(ctx context.Context) (context.Context, func(), error)
		Stop         func(ctx context.Context, state RestoreState) error
		Deploy       func(ctx context.Context) error
		Safety       func(ctx context.Context) (string, error)
		InUse        func(ctx context.Context) error
		Write        func(ctx context.Context, safetyID string) error
		Written      func() []string
		Verify       func(ctx context.Context) error
		Discard      func(ctx context.Context) (bool, []string)
		Subject      string
		SafetyStep   string
		User         types.Actor
	}

	RestorePart struct {
		Key      string
		Snapshot string
		Target   string
	}

	// RestoreContents is where a restore writes, and the places of the snapshot it leaves out besides the volumes. What is
	// at a place behind an empty mount stays as it is.
	RestoreContents struct {
		Project  []mobyMount.Mount
		Folders  []mobyMount.Mount
		Parts    []RestorePart
		Captured []string
		LeftOut  []string
	}
)

const RestoreRoot = "/dest"

var (
	ErrRestoreUnchanged = errors.New("no files were replaced")
	// ErrNotUndone marks a failed restore that could not put everything back as it was.
	ErrNotUndone = errors.New("the restore could not be undone")
	// ErrLeftDown marks one that left stopped what ran before it.
	ErrLeftDown = errors.New("what the restore stopped could not be started again")
)

func (r RestoreSteps) Apply(ctx context.Context, state RestoreState) error {
	held, release, err := r.hold(ctx)
	if err != nil {
		return err
	}
	defer release()
	subject := cmp.Or(r.Subject, "the project")
	if r.Stop != nil {
		if state.Running {
			r.report(held, "Stopping "+subject)
		}
		if err = r.Stop(held, state); err != nil {
			return r.Rollback(held, state, fmt.Errorf("stop %s: %w", subject, err))
		}
	}
	if r.Safety != nil {
		r.report(held, cmp.Or(r.SafetyStep, "Taking a safety backup"))
		var safetyID string
		if safetyID, err = r.Safety(held); err != nil {
			return r.Rollback(held, state, fmt.Errorf("take a safety backup: %w", err))
		}
		if r.InUse != nil {
			if err = r.InUse(held); err != nil {
				return r.Rollback(held, state, err)
			}
		}
		state.SafetyID = safetyID
		if err = r.record(held, state); err != nil {
			return r.Rollback(held, state, err)
		}
	}
	r.report(held, "Restoring the backup")
	for _, options := range state.Create {
		if _, err = r.Docker.Call(held, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, dockerClient *mobyClient.Client) (struct{}, error) {
			return struct{}{}, projects.CreateNewVolume(ctx, dockerClient, options)
		}); err != nil {
			return r.Rollback(held, state, fmt.Errorf("create the missing volumes: %w", err))
		}
		state.Created = append(state.Created, options.Name)
		if err = r.record(held, state); err != nil {
			return r.Rollback(held, state, err)
		}
	}
	err = r.Write(held, "")
	if r.Written != nil {
		state.Created = append(state.Created, r.Written()...)
	}
	if err == nil && r.Verify != nil {
		err = r.Verify(held)
	}
	if errors.Is(err, ErrRestoreUnchanged) {
		state.SafetyID = ""
	}
	if err != nil {
		return r.Rollback(held, state, err)
	}
	release()
	if !*cmp.Or(state.Redeploy, new(state.Running)) {
		return nil
	}
	r.report(ctx, "Deploying "+subject)
	state.MayStop = true
	if err = r.record(ctx, state); err != nil {
		return r.Rollback(ctx, state, err)
	}
	if err = r.Deploy(ctx); err != nil {
		return r.Rollback(ctx, state, fmt.Errorf("start %s again: %w", subject, err))
	}
	return nil
}

func (r RestoreSteps) Rollback(ctx context.Context, state RestoreState, cause error) error {
	ctx = context.WithoutCancel(ctx)
	subject := cmp.Or(r.Subject, "the project")
	down := kit.Ternary(state.Running, ErrLeftDown, nil)
	if r.Discard != nil {
		leftovers := r.removeAll(ctx, state.Created)
		discarded, left := r.Discard(ctx)
		leftovers = append(leftovers, left...)
		switch {
		case len(leftovers) > 0:
			return fmt.Errorf("%w; could not remove %s", cause, strings.Join(leftovers, ", "))
		case !discarded && len(state.Created) == 0:
			return cause
		}
		return fmt.Errorf("%w; the new project and its volumes were removed", cause)
	}
	if state.SafetyID == "" {
		var leftovers []string
		for _, name := range state.Created {
			if err := r.DeleteVolume(ctx, name, r.User); err != nil {
				leftovers = append(leftovers, fmt.Sprintf("volume %s (%v)", name, err))
			}
		}
		undone := fmt.Errorf("%w; nothing was restored", cause)
		if len(leftovers) > 0 {
			undone = common.Classify(ErrNotUndone, fmt.Errorf(
				"%w; the restore was not finished and could not be fully undone: %s; any volume listed here may hold partial data", cause, strings.Join(leftovers, ", "),
			))
		}
		return r.startAgain(ctx, state, undone)
	}
	r.report(ctx, "Rolling back to the safety backup")
	held, release, err := r.hold(ctx)
	if err != nil {
		return common.Classify(down, common.Classify(ErrNotUndone, fmt.Errorf(
			"%w; the rollback could not start (%w); restore the safety backup %s by hand to undo the restore", cause, err, state.SafetyID,
		)))
	}
	defer release()
	if err = r.Stop(held, state); err != nil {
		return common.Classify(ErrNotUndone, fmt.Errorf(
			"%w; %s could not be stopped for the rollback (%w), so it was left as is; restore the safety backup %s by hand to undo the restore", cause, subject, err, state.SafetyID,
		))
	}
	if r.InUse != nil {
		if err = r.InUse(held); err != nil {
			return common.Classify(down, common.Classify(ErrNotUndone, fmt.Errorf(
				"%w; the rollback was not written because %w; restore the safety backup %s by hand to undo the restore", cause, err, state.SafetyID,
			)))
		}
	}
	undoErr := r.Write(held, state.SafetyID)
	var removeErr error
	if leftovers := r.removeAll(held, state.Created); len(leftovers) > 0 {
		removeErr = fmt.Errorf("could not remove %s", strings.Join(leftovers, ", "))
	}
	release()
	if undoErr != nil {
		return common.Classify(down, common.Classify(ErrNotUndone, fmt.Errorf(
			"%w; the rollback failed too (%w), so %s was left down; restore the safety backup %s to undo the restore", cause, errors.Join(undoErr, removeErr), subject, state.SafetyID,
		)))
	}
	undone := fmt.Errorf("%w; %s was rolled back to the safety backup %s", cause, subject, state.SafetyID)
	if removeErr != nil {
		undone = common.Classify(ErrNotUndone, fmt.Errorf("%w, but the rollback hit errors: %w", undone, removeErr))
	}
	return r.startAgain(ctx, state, undone)
}

// startAgain ends a rollback: what ran before the restore runs again.
func (r RestoreSteps) startAgain(ctx context.Context, state RestoreState, undone error) error {
	if !state.Running {
		return undone
	}
	if err := r.Deploy(ctx); err != nil {
		return common.Classify(ErrLeftDown, fmt.Errorf("%w; %s could not be started again: %w", undone, cmp.Or(r.Subject, "the project"), err))
	}
	return undone
}

func (r RestoreSteps) hold(ctx context.Context) (context.Context, func(), error) {
	if r.Hold == nil {
		return ctx, func() {}, nil
	}
	return r.Hold(ctx)
}

func (r RestoreSteps) removeAll(ctx context.Context, created []string) []string {
	if len(created) == 0 {
		return nil
	}
	listed, listErr := r.Docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, dockerClient *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return dockerClient.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	})
	if listErr != nil {
		return []string{fmt.Sprintf("volumes %s (%v)", strings.Join(created, ", "), listErr)}
	}
	var users []string
	for _, name := range created {
		users = append(users, docker.FilterContainersUsingVolume(listed.Items, name)...)
	}
	var leftovers []string
	for _, id := range slices.Compact(slices.Sorted(slices.Values(users))) {
		if _, removeErr := r.Docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, dockerClient *mobyClient.Client) (mobyClient.ContainerRemoveResult, error) {
			return dockerClient.ContainerRemove(ctx, id, mobyClient.ContainerRemoveOptions{Force: true})
		}); removeErr != nil {
			leftovers = append(leftovers, fmt.Sprintf("container %s (%v)", id, removeErr))
		}
	}
	for _, name := range created {
		if err := r.DeleteVolume(ctx, name, r.User); err != nil {
			leftovers = append(leftovers, fmt.Sprintf("volume %s (%v)", name, err))
		}
	}
	return leftovers
}

func (r RestoreSteps) record(ctx context.Context, state RestoreState) error {
	if r.Record == nil {
		return nil
	}
	return r.Record(ctx, state)
}

func (r RestoreSteps) report(ctx context.Context, message string) {
	if r.Report != nil {
		r.Report(ctx, message)
	}
}

func RestoreLayout(contents RestoreContents) (mobyMount.Mount, RestoreOptions, error) {
	mounts := slices.Concat(contents.Project, contents.Folders)
	leftOut := append([]string{"meta"}, contents.LeftOut...)
	if len(contents.Project) == 0 {
		leftOut = append(leftOut, "project")
	}
	restored := map[string]string{}
	for _, part := range contents.Parts {
		into, seen := restored[part.Snapshot]
		switch {
		case !slices.Contains(contents.Captured, part.Snapshot):
			return mobyMount.Mount{}, RestoreOptions{}, common.Classify(common.ErrValidation, fmt.Errorf("the backup holds no data for volume %s", part.Key))
		case seen && into != part.Target:
			return mobyMount.Mount{}, RestoreOptions{}, common.Classify(common.ErrValidation, fmt.Errorf("the backup's volume %s cannot be restored into both %s and %s", part.Snapshot, into, part.Target))
		case !seen && slices.Contains(slices.Collect(maps.Values(restored)), part.Target):
			return mobyMount.Mount{}, RestoreOptions{}, common.Classify(common.ErrValidation, fmt.Errorf("two of the backup's volumes would be restored into %s", part.Target))
		case seen:
			continue
		}
		restored[part.Snapshot] = part.Target
		mounts = append(mounts, mobyMount.Mount{Type: mobyMount.TypeVolume, Source: part.Target, Target: path.Join(RestoreRoot, "volumes", part.Snapshot)})
	}
	for _, name := range contents.Captured {
		if _, ok := restored[name]; !ok {
			leftOut = append(leftOut, "volumes/"+name)
		}
	}
	if len(mounts) == 0 {
		return mobyMount.Mount{}, RestoreOptions{}, common.Classify(common.ErrValidation, errors.New("nothing to restore"))
	}
	globs := make([]string, 0, 2*len(leftOut))
	for _, place := range leftOut {
		globs = append(globs, "!/"+GlobEscaper.Replace(place), "!/"+GlobEscaper.Replace(place)+"/**")
	}
	for _, folder := range contents.Folders {
		// Nothing may be written to an empty mount: it would not have the room for it.
		if folder.Type == mobyMount.TypeTmpfs {
			globs = append(globs, "!"+GlobEscaper.Replace(strings.TrimPrefix(folder.Target, RestoreRoot))+"/**")
		}
	}
	return mounts[0], RestoreOptions{DestinationPath: RestoreRoot, ExtraMounts: mounts[1:], Globs: globs, DeleteExtra: true}, nil
}
