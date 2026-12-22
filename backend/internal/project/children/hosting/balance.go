package hosting

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	mobyClient "github.com/moby/moby/client"

	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/types/v3"
)

type (
	// balanceRounds is what one round of Rebalance leaves for the next.
	balanceRounds struct {
		cpu map[string]cpuReading
		// When the limits of an app could last not be set, by project ID.
		refused map[string]time.Time
	}

	// cpuReading is the CPU time a container had used at a moment.
	cpuReading struct {
		at   time.Time
		used time.Duration
	}
)

const (
	// An app whose limits cannot be set, because its files come from Git for example, is not tried every round.
	refusedRetryDelay = 15 * time.Minute
	// A round holds up the changes someone makes on the spaces screen, so it does not wait long for an app.
	busyAppTimeout = 10 * time.Second
)

// Rebalance keeps the running apps of the spaces to their parts. When the containers of an app changed, or one of them
// is short of memory or CPU, it splits the app's part again between them.
func (p *Placement) Rebalance(ctx context.Context) error {
	// Someone is changing a space: the next round sees the result.
	if !p.mu.TryLock() {
		return nil
	}
	defer p.mu.Unlock()
	var placed int64
	if err := p.spaces.db.WithContext(ctx).Model(&Membership{}).Where("cpu_nano > 0").Count(&placed).Error; err != nil {
		return fmt.Errorf("count the apps of the spaces: %w", err)
	}
	if placed == 0 {
		return nil
	}
	server, err := p.spaces.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (hostingShare, error) {
		info, infoErr := cli.Info(ctx, mobyClient.InfoOptions{})
		return hostingShare{cpu: int64(info.Info.NCPU) * nanoCPUsPerCPU, memory: info.Info.MemTotal}, infoErr
	})
	if err != nil {
		return fmt.Errorf("read the server: %w", err)
	}
	apps, err := p.readApps(ctx, server)
	if err != nil {
		return err
	}
	previous := p.rounds.cpu
	p.rounds.cpu = make(map[string]cpuReading, len(previous))
	for _, app := range apps {
		if app.membership == nil || app.membership.CPUNano == 0 {
			continue
		}
		for _, container := range app.containers {
			p.rounds.cpu[container.id] = cpuReading{used: container.cpuTime, at: container.readAt}
		}
		if time.Since(p.rounds.refused[app.id]) < refusedRetryDelay {
			continue
		}
		delete(p.rounds.refused, app.id)
		applyCtx, cancel := context.WithTimeout(ctx, busyAppTimeout)
		applyErr := p.applyAll(applyCtx, rebalanceApp(app, previous), types.SystemUser)
		cancel()
		// An app that is being deployed is busy: the next round tries again.
		if applyErr != nil && !errors.Is(applyErr, context.DeadlineExceeded) {
			slog.WarnContext(ctx, "could not keep an app to its part of a space", "projectId", app.id, "error", applyErr)
			p.rounds.refused[app.id] = time.Now()
		}
	}
	return nil
}

// rebalanceApp returns the limits to change for a running app to stay within its part and use it well.
func rebalanceApp(app placementApp, previous map[string]cpuReading) []placementChange {
	active := activeContainers(app.containers)
	if len(active) == 0 || !active[0].running {
		return nil
	}
	part := hostingShare{cpu: app.membership.CPUNano, memory: app.membership.MemoryBytes}
	// An app that needs more than its part cannot be held to it: the spaces screen says so.
	if floor := appFloor(active); floor.cpu > part.cpu || floor.memory > part.memory {
		return nil
	}
	averageCPU(active, previous)
	limits := splitPart(part, active)
	if held, _ := holdsShare(active, part); held && !strained(active, limits) {
		return nil
	}
	return limitChanges(app.name, active, limits)
}

// averageCPU sets the CPU the containers of an app used on average since the previous round. It stays unknown when one
// of them was not followed all along.
func averageCPU(containers []placementContainer, previous map[string]cpuReading) {
	used := make([]int64, len(containers))
	for index, container := range containers {
		before, followed := previous[container.id]
		elapsed := container.readAt.Sub(before.at)
		if !followed || elapsed <= 0 || container.cpuTime < before.used {
			return
		}
		used[index] = int64(float64(container.cpuTime-before.used) / float64(elapsed) * float64(nanoCPUsPerCPU))
	}
	for index := range containers {
		containers[index].used.cpu = used[index]
	}
	levelServices(containers)
}
