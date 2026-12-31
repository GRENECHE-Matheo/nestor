package hosting

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	mobyClient "github.com/moby/moby/client"
	"gorm.io/gorm"

	"kit.getarcane.app/docker"

	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/types/v3"
)

type (
	// KeepCopy makes a copy of an app an ordinary one, which gets updates again.
	KeepCopy func(ctx context.Context, projectID string, user types.Actor) error

	// CopiesLeft returns the copies that nobody is making and that still hold to their version, by project ID.
	CopiesLeft func(ctx context.Context) ([]string, error)

	// StopApp stops an app for good, if it is still wanted once nothing else changes the app: Docker does not start it again
	// by itself, and nothing is deleted.
	StopApp func(ctx context.Context, projectID string, wanted func(ctx context.Context) (bool, error)) error

	// trial is when the apps of a temporary space stop, and when to say so. Both are missing for a space that stays.
	trial struct {
		endsAt *time.Time
		warnAt *time.Time
	}
)

const (
	trialWarning      = 24 * time.Hour
	shortTrialWarning = 3 * time.Hour
	// An app started again after its trial ended is wanted for a little longer.
	trialRespite = 1

	// What a copy gets at least, when the server has it.
	copyCPU    = nanoCPUsPerCPU
	copyMemory = 512 * bytesPerMiB
)

// thisMoment is the present as trials record it: databases compare such moments the same way they write them.
func thisMoment() time.Time { return time.Now().UTC().Truncate(time.Second) }

// trialPeriod returns a trial of some days from now, or none for a space that stays.
func trialPeriod(days int) trial {
	if days <= 0 {
		return trial{}
	}
	now := thisMoment()
	end := now.AddDate(0, 0, days)
	warning := end.Add(-trialWarning)
	if days == 1 {
		warning = end.Add(-shortTrialWarning)
	}
	return trial{endsAt: &end, warnAt: &warning}
}

func setTrial(tx *gorm.DB, spaceID string, period trial) error {
	updated := tx.Model(&Space{}).Where("id = ? AND archived_at IS NULL", spaceID).
		UpdateColumns(map[string]any{"trial_ends_at": period.endsAt, "trial_warn_at": period.warnAt, "trial_ended_at": nil})
	if updated.Error != nil {
		return fmt.Errorf("set when the space ends: %w", updated.Error)
	}
	if updated.RowsAffected == 0 {
		return errSpaceNotFound
	}
	return nil
}

// SetTrial makes a space temporary for some more days from now, or keeps it for good with none.
func (p *Placement) SetTrial(ctx context.Context, spaceID string, days int, user types.Actor) (types.HostingGroup, error) {
	copies, err := p.spaces.Copies(ctx)
	if err != nil {
		return types.HostingGroup{}, err
	}
	if setErr := setTrial(p.spaces.db.WithContext(ctx), spaceID, trialPeriod(days)); setErr != nil {
		return types.HostingGroup{}, setErr
	}
	p.releaseCopies(ctx, copies, user)
	return p.group(ctx, spaceID)
}

// EndTrials stops the apps of the temporary spaces whose time is over, and says beforehand that it is coming. A space
// that is there to stay has no end, so it is never read here.
func (p *Placement) EndTrials(ctx context.Context) error {
	now := thisMoment()
	db := p.spaces.db.WithContext(ctx)
	var due []Space
	if err := db.Where("archived_at IS NULL AND trial_ends_at IS NOT NULL AND (trial_ended_at IS NOT NULL OR trial_ends_at <= ? OR trial_warn_at <= ?)", now, now).
		Order("trial_ends_at, id").Find(&due).Error; err != nil {
		return fmt.Errorf("read the temporary spaces: %w", err)
	}
	var failures []error
	// Once an hour: what stands in the way is most often a download.
	if now.Minute() == 0 {
		failures = append(failures, p.releaseLeft(ctx))
	}
	for _, space := range due {
		// Someone may extend the trial at the same moment: only the one that was read ends.
		same := db.Model(&Space{}).Where("id = ? AND trial_ends_at = ?", space.ID, space.TrialEndsAt.UTC())
		switch {
		case space.TrialEndedAt != nil:
			failures = append(failures, p.holdEnded(ctx, same, space))
		case !space.TrialEndsAt.After(now):
			ended := same.Where("trial_ended_at IS NULL").UpdateColumn("trial_ended_at", now)
			if ended.Error != nil || ended.RowsAffected == 0 {
				failures = append(failures, ended.Error)
				continue
			}
			space.TrialEndedAt = &now
			failures = append(failures, p.holdEnded(ctx, db.Model(&Space{}).Where("id = ?", space.ID), space))
			p.tellTrial(ctx, space, types.UsageAlertTrialEnded)
		default:
			warned := same.Where("trial_warn_at IS NOT NULL").UpdateColumn("trial_warn_at", nil)
			failures = append(failures, warned.Error)
			if warned.RowsAffected > 0 {
				p.tellTrial(ctx, space, types.UsageAlertTrialEnding)
			}
		}
	}
	return errors.Join(failures...)
}

// holdEnded stops the apps of an ended trial that still run. One that was started again since then is wanted: the trial
// goes on for a day.
func (p *Placement) holdEnded(ctx context.Context, same *gorm.DB, space Space) error {
	groups, err := p.Groups(ctx)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(groups, func(group types.HostingGroup) bool { return group.ID == space.ID })
	if index < 0 || len(groups[index].Apps) == 0 {
		return nil
	}
	started, err := p.startedApps(ctx, groups[index].Apps)
	if err != nil {
		return err
	}
	for _, at := range started {
		if at.After(*space.TrialEndedAt) {
			period := trialPeriod(trialRespite)
			return same.Where("trial_ended_at IS NOT NULL").
				UpdateColumns(map[string]any{"trial_ends_at": period.endsAt, "trial_warn_at": period.warnAt, "trial_ended_at": nil}).Error
		}
	}
	var failures []error
	for projectID := range started {
		// Each stop takes a while: the person may extend the trial, or take the app out of it, before the last one.
		wanted := func(ctx context.Context) (bool, error) {
			var held int64
			countErr := p.spaces.db.WithContext(ctx).Model(&Membership{}).
				Where("project_id = ? AND space_id IN (SELECT id FROM hosting_spaces WHERE id = ? AND archived_at IS NULL AND trial_ended_at IS NOT NULL)", projectID, space.ID).
				Count(&held).Error
			return held > 0, countErr
		}
		if stopErr := p.stop(ctx, projectID, wanted); stopErr != nil {
			failures = append(failures, fmt.Errorf("stop an app whose trial ended: %w", stopErr))
		}
	}
	return errors.Join(failures...)
}

// copyShare returns what a second instance of an app gets of the server, or why there is no room for it.
func copyShare(overview types.HostingOverview, needs, freed types.HostingAppNeeds) (hostingShare, error) {
	free := hostingShare{
		cpu:    (overview.FreeCPUNano + freed.CountedCPUNano) / shareCPUStep * shareCPUStep,
		memory: (overview.FreeMemoryBytes + freed.CountedMemoryBytes) / bytesPerMiB * bytesPerMiB,
	}
	share := hostingShare{
		cpu:    min(free.cpu, max(2*needs.MinCPUNano, copyCPU)),
		memory: min(free.memory, max(2*needs.MinMemoryBytes, copyMemory)),
	}
	if share.cpu < max(needs.MinCPUNano, shareCPUStep) || share.memory < max(needs.MinMemoryBytes, shareMemoryMinimum) {
		return hostingShare{}, errServerFull
	}
	return share, nil
}

// needsOf returns what an app asks for and counts for now, whatever space it is in.
func needsOf(overview types.HostingOverview, projectID string) types.HostingAppNeeds {
	for _, app := range overview.Apps {
		if app.ProjectID == projectID {
			return app.HostingAppNeeds
		}
	}
	for _, space := range overview.Spaces {
		for _, app := range space.Apps {
			if app.ProjectID == projectID {
				return app.HostingAppNeeds
			}
		}
	}
	return types.HostingAppNeeds{}
}

// RoomForCopy tells why the server cannot run a second instance of an app, if it cannot.
func (p *Placement) RoomForCopy(ctx context.Context, projectID string) error {
	overview, err := p.Overview(ctx)
	if err != nil {
		return err
	}
	_, err = copyShare(overview, needsOf(overview, projectID), types.HostingAppNeeds{})
	return err
}

// GroupCopy puts a copy of an app that was just started in a temporary space of its own.
func (p *Placement) GroupCopy(ctx context.Context, copied types.HostingCopy, user types.Actor) (types.HostingGroup, error) {
	overview, err := p.Overview(ctx)
	if err != nil {
		return types.HostingGroup{}, err
	}
	// A copy that just started has not taken all it needs yet.
	original, own := needsOf(overview, copied.CopyOf), needsOf(overview, copied.ProjectID)
	needs := original
	needs.MinCPUNano, needs.MinMemoryBytes = max(original.MinCPUNano, own.MinCPUNano), max(original.MinMemoryBytes, own.MinMemoryBytes)
	share, err := copyShare(overview, needs, own)
	if err != nil {
		return types.HostingGroup{}, err
	}
	var taken []string
	if namesErr := p.spaces.db.WithContext(ctx).Model(&Space{}).Pluck("name", &taken).Error; namesErr != nil {
		return types.HostingGroup{}, fmt.Errorf("read the names of the spaces: %w", namesErr)
	}
	name := copied.GroupName
	for number := 2; slices.ContainsFunc(taken, func(other string) bool { return strings.EqualFold(other, name) }); number++ {
		name = copied.GroupName + " " + strconv.Itoa(number)
	}
	return p.saveGroup(ctx, "", types.SaveHostingGroup{ //exhaustruct:enforce
		Name: name, ProjectIDs: []string{copied.ProjectID}, CPUs: float64(share.cpu) / float64(nanoCPUsPerCPU), MemoryMiB: share.memory / bytesPerMiB,
		Revision: 0, TrialDays: &copied.Days,
	}, copied.CopyOf, user)
}

// releaseCopies makes ordinary apps of the copies that a change took out of their trial, without making the person wait for
// them to start again. The change itself stands: a copy that cannot be released now, such as without internet, stays on its
// version until EndTrials tries again.
func (p *Placement) releaseCopies(ctx context.Context, before map[string]string, user types.Actor) {
	after, err := p.spaces.Copies(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read which apps are still copies", "error", err)
		return
	}
	for projectID := range before {
		if after[projectID] == "" {
			go p.release(context.WithoutCancel(ctx), projectID, user)
		}
	}
}

func (p *Placement) release(ctx context.Context, projectID string, user types.Actor) {
	if err := p.keep(ctx, projectID, user); err != nil {
		slog.WarnContext(ctx, "a copy stays on its version for now", "projectId", projectID, "error", err)
		return
	}
	if err := p.spaces.db.WithContext(ctx).Model(&Membership{}).Where("project_id = ?", projectID).UpdateColumn("copy_of", "").Error; err != nil {
		slog.WarnContext(ctx, "could not record that an app is no longer a copy", "projectId", projectID, "error", err)
	}
}

// releaseLeft releases the copies that a change could not.
func (p *Placement) releaseLeft(ctx context.Context) error {
	left, err := p.left(ctx)
	if err != nil {
		return err
	}
	trying, err := p.spaces.Copies(ctx)
	if err != nil {
		return err
	}
	for _, projectID := range left {
		if trying[projectID] == "" {
			p.release(ctx, projectID, types.SystemUser)
		}
	}
	return nil
}

// Copies returns the apps that are a copy on trial, with the app each one is a copy of.
func (p *Placement) Copies(ctx context.Context) (map[string]string, error) {
	return p.spaces.Copies(ctx)
}

// startedApps returns when the running apps among the given ones were last started by someone, by project ID. The moment is
// zero for those that Docker started again by itself.
func (p *Placement) startedApps(ctx context.Context, apps []types.HostingGroupApp) (map[string]time.Time, error) {
	started := map[string]time.Time{}
	_, err := p.spaces.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (struct{}, error) {
		listed, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{})
		if err != nil {
			return struct{}{}, err
		}
		for _, container := range listed.Items {
			index := slices.IndexFunc(apps, func(app types.HostingGroupApp) bool {
				return app.ComposeProject == docker.ComposeProjectLabel(container.Labels)
			})
			if index < 0 {
				continue
			}
			inspected, inspectErr := cli.ContainerInspect(ctx, container.ID, mobyClient.ContainerInspectOptions{})
			if inspectErr != nil {
				return struct{}{}, inspectErr
			}
			at, parseErr := time.Parse(time.RFC3339Nano, inspected.Container.State.StartedAt)
			if parseErr != nil {
				return struct{}{}, parseErr
			}
			if inspected.Container.RestartCount > 0 {
				at = time.Time{}
			}
			if known, running := started[apps[index].ProjectID]; !running || at.After(known) {
				started[apps[index].ProjectID] = at
			}
		}
		return struct{}{}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read which apps of a trial run: %w", err)
	}
	return started, nil
}

func (p *Placement) tellTrial(ctx context.Context, space Space, code types.UsageAlertCode) {
	alert := types.UsageAlert{Since: *space.TrialEndsAt, Code: code, ProjectID: "", Name: space.Name, Used: 0, Limit: 0} //exhaustruct:enforce
	if err := p.warn(ctx, alert); err != nil {
		slog.WarnContext(ctx, "could not say that a trial ends", "spaceId", space.ID, "code", code, "error", err)
	}
}
