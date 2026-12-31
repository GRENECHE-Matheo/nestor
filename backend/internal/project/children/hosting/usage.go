package hosting

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	mobyContainer "github.com/moby/moby/api/types/container"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	kit "kit.getarcane.app"

	"getarcane.dev/types/v3"
)

type (
	// MeasureServer reads what the whole server uses.
	MeasureServer func(ctx context.Context) (types.ServerUse, error)

	// WarnUser tells the user about an alert where they asked to be told.
	WarnUser func(ctx context.Context, alert types.UsageAlert) error

	// usageMeasure is what one round found.
	usageMeasure struct {
		at     time.Time
		apps   map[string]appUse
		alerts []types.UsageAlert
		server types.ServerUse
		// What the whole server uses, and could use.
		cpu      int64
		cpuTotal int64
	}

	appUse struct {
		cpu     int64
		memory  int64
		running bool
	}

	// usagePressure is something that can run out, and how much of it may be used before it counts as almost gone.
	usagePressure struct {
		code    types.UsageAlertCode
		app     string
		name    string
		used    int64
		limit   int64
		ceiling int64
	}

	// usageWatch follows a pressure from one round to the next.
	usageWatch struct {
		since time.Time
		told  time.Time
		// Whether it lasted long enough to say so.
		raised bool
	}
)

const (
	usageStep     = 15 * time.Minute
	usageKept     = 8 * 24 * time.Hour
	usageWeekStep = time.Hour

	// A processor at work for a while is what it is for; memory about to run out needs someone sooner.
	memoryAlertDelay = 10 * time.Minute
	cpuAlertDelay    = 30 * time.Minute
	// The same alert is not sent again and again when it comes and goes.
	alertRepeat = 24 * time.Hour

	diskMargin   = 50 * 1024 * bytesPerMiB
	memoryMargin = 2 * 1024 * bytesPerMiB
)

// Usage returns what the server and its apps use now, or used over the last day or week.
func (p *Placement) Usage(ctx context.Context, period string) (types.Usage, error) {
	db := p.spaces.db.WithContext(ctx)
	var known []struct {
		ProjectID string
		Name      string
		Space     string
	}
	if err := db.Raw("SELECT p.id AS project_id, p.name, COALESCE(s.name, '') AS space FROM projects p " +
		"LEFT JOIN hosting_space_projects m ON m.project_id = p.id LEFT JOIN hosting_spaces s ON s.id = m.space_id " +
		"ORDER BY p.name, p.id").Scan(&known).Error; err != nil {
		return types.Usage{}, fmt.Errorf("read the apps of the server: %w", err)
	}
	apps := make([]types.UsageApp, len(known))
	for index, app := range known {
		apps[index] = types.UsageApp{ProjectID: app.ProjectID, Name: app.Name, Space: app.Space}
	}
	usage := types.Usage{Apps: apps}
	// Nestor just started: no need to wait for the first round.
	if p.latest.Load() == nil && p.mu.TryLock() {
		if _, _, err := p.look(ctx); err != nil {
			slog.WarnContext(ctx, "Could not measure what the apps use", "error", err)
		}
		p.mu.Unlock()
	}
	if latest := p.latest.Load(); latest != nil {
		usage.MeasuredAt, usage.Alerts = &latest.at, latest.alerts
		usage.CPUNano, usage.CPUTotalNano = latest.cpu, latest.cpuTotal
		usage.MemoryBytes, usage.MemoryTotalBytes = latest.server.MemoryBytes, latest.server.MemoryTotalBytes
		usage.DiskFreeBytes, usage.DiskTotalBytes = latest.server.DiskFreeBytes, latest.server.DiskTotalBytes
		for index := range apps {
			use := latest.apps[apps[index].ProjectID]
			apps[index].CPUNano, apps[index].MemoryBytes, apps[index].Running = use.cpu, use.memory, use.running
		}
	}
	slices.SortStableFunc(apps, func(a, b types.UsageApp) int { return cmp.Compare(b.MemoryBytes, a.MemoryBytes) })
	var since time.Time
	var step time.Duration
	switch period {
	case "day":
		since, step = time.Now().Add(usageStep-24*time.Hour), usageStep
	case "week":
		since, step = time.Now().Add(usageWeekStep-7*24*time.Hour), usageWeekStep
	default:
		return usage, nil
	}
	points, err := readUsage(db, since, step)
	if err != nil {
		return types.Usage{}, err
	}
	usage.StepSeconds, usage.Server = int64(step.Seconds()), points[""]
	for index := range apps {
		apps[index].Points = points[apps[index].ProjectID]
	}
	return usage, nil
}

// readUsage returns the averages recorded since a moment, by project ID.
func readUsage(db *gorm.DB, since time.Time, step time.Duration) (map[string][]types.UsagePoint, error) {
	seconds := int64(step.Seconds())
	var records []UsageRecord
	if err := db.Raw("SELECT project_id, at / ? * ? AS at, CAST(SUM(samples) AS BIGINT) AS samples, "+
		"CAST(SUM(cpu_nano * samples) / SUM(samples) AS BIGINT) AS cpu_nano, "+
		"CAST(SUM(memory_bytes * samples) / SUM(samples) AS BIGINT) AS memory_bytes "+
		"FROM hosting_usage WHERE at >= ? GROUP BY 1, 2 ORDER BY 1, 2",
		seconds, seconds, since.Unix()/seconds*seconds).Scan(&records).Error; err != nil {
		return nil, fmt.Errorf("read what the server used: %w", err)
	}
	points := make(map[string][]types.UsagePoint)
	for _, record := range records {
		points[record.ProjectID] = append(points[record.ProjectID],
			types.UsagePoint{At: record.At, CPUNano: record.CPUNano, MemoryBytes: record.MemoryBytes}) //exhaustruct:enforce
	}
	return points, nil
}

// measure notes what the server and its apps used since the previous round, and warns about what is running out.
func (p *Placement) measure(ctx context.Context, cpuTotal int64, apps []placementApp, previous map[string]cpuReading) error {
	server, err := p.server(ctx)
	if err != nil {
		return err
	}
	now, first, before := time.Now().UTC(), p.rounds.server == nil, kit.FromPtr(p.rounds.server)
	p.rounds.server = &server
	elapsed := max(1, int64(server.CPUTotal-before.CPUTotal))
	measured := &usageMeasure{ //exhaustruct:enforce
		at: now, server: server, apps: make(map[string]appUse, len(apps)), alerts: nil, cpuTotal: cpuTotal,
		cpu: scale(cpuTotal, min(elapsed, max(0, int64(server.CPUBusy-before.CPUBusy))), elapsed),
	}
	records := []UsageRecord{{ProjectID: "", At: now.Truncate(usageStep).Unix(), Samples: 1, CPUNano: measured.cpu, MemoryBytes: server.MemoryBytes}} //exhaustruct:enforce
	for _, app := range apps {
		var use appUse
		for index, container := range app.containers {
			if container.running {
				app.containers[index].recentCPU = min(recentCPU(container, previous[container.id]), cpuTotal)
				use = appUse{cpu: use.cpu + app.containers[index].recentCPU, memory: use.memory + container.held, running: true}
			}
		}
		measured.apps[app.id] = use
		if use.running {
			records = append(records, UsageRecord{ProjectID: app.id, At: records[0].At, Samples: 1, CPUNano: use.cpu, MemoryBytes: use.memory}) //exhaustruct:enforce
		}
	}
	measured.alerts = p.watch(ctx, now, pressures(measured, apps))
	p.latest.Store(measured)
	// The averages of the first round go back to when the server and its apps started: they are no part of its history.
	if first {
		return nil
	}
	return recordUsage(p.spaces.db.WithContext(ctx), now, records)
}

// recordUsage adds a round to the averages of its quarter of an hour, and forgets the old ones.
func recordUsage(db *gorm.DB, now time.Time, records []UsageRecord) error {
	average := func(column string) clause.Expr {
		return gorm.Expr("(hosting_usage." + column + " * hosting_usage.samples + excluded." + column + ") / (hosting_usage.samples + 1)")
	}
	if err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "project_id"}, {Name: "at"}},
		DoUpdates: clause.Assignments(map[string]any{
			"cpu_nano": average("cpu_nano"), "memory_bytes": average("memory_bytes"), "samples": gorm.Expr("hosting_usage.samples + 1"),
		}),
	}).CreateInBatches(records, 100).Error; err != nil {
		return fmt.Errorf("record what the server uses: %w", err)
	}
	if err := db.Where("at < ?", now.Add(-usageKept).Unix()).Delete(&UsageRecord{}).Error; err != nil {
		return fmt.Errorf("forget what the server used: %w", err)
	}
	return nil
}

// recentCPU is the CPU a container used on average since the previous round, or since it started if that is later.
func recentCPU(container placementContainer, before cpuReading) int64 {
	if before.at.Before(container.startedAt) {
		before = cpuReading{at: container.startedAt, used: 0}
	}
	elapsed := container.readAt.Sub(before.at)
	if elapsed <= 0 || container.cpuTime < before.used {
		return 0
	}
	return int64(float64(container.cpuTime-before.used) / float64(elapsed) * float64(nanoCPUsPerCPU))
}

// heldMemory is the memory a container cannot give back: all it uses but the files Linux keeps at hand for it.
func heldMemory(memory mobyContainer.MemoryStats) int64 {
	for _, kept := range [][2]string{{"total_cache", "total_shmem"}, {"cache", "shmem"}, {"file", "shmem"}} {
		if files, known := memory.Stats[kept[0]]; known {
			files -= min(files, memory.Stats[kept[1]])
			return int64(memory.Usage - min(memory.Usage, files))
		}
	}
	return int64(memory.Usage)
}

// pressures lists what can run out: the server's disk, memory and processor, then those an app is held to.
func pressures(measured *usageMeasure, apps []placementApp) []usagePressure {
	server := measured.server
	hungriest := func(amount func(use appUse) int64) placementApp {
		return slices.MaxFunc(append([]placementApp{{}}, apps...), func(a, b placementApp) int {
			return cmp.Compare(amount(measured.apps[a.id]), amount(measured.apps[b.id]))
		})
	}
	most := hungriest(func(use appUse) int64 { return use.memory })
	busiest := hungriest(func(use appUse) int64 { return use.cpu })
	found := []usagePressure{ //exhaustruct:enforce
		{
			code: types.UsageAlertDiskFull, app: "", name: "", used: server.DiskTotalBytes - server.DiskFreeBytes, limit: server.DiskTotalBytes,
			ceiling: server.DiskTotalBytes - min(server.DiskTotalBytes/10, diskMargin),
		},
		{
			code: types.UsageAlertServerMemory, app: most.id, name: most.name, used: server.MemoryBytes, limit: server.MemoryTotalBytes,
			ceiling: server.MemoryTotalBytes - min(server.MemoryTotalBytes/10, memoryMargin),
		},
		{code: types.UsageAlertServerCPU, app: busiest.id, name: busiest.name, used: measured.cpu, limit: measured.cpuTotal, ceiling: measured.cpuTotal / 10 * 9},
	}
	for _, app := range apps {
		for _, kind := range []struct {
			amounts func(container placementContainer) (used, limit int64)
			code    types.UsageAlertCode
		}{
			{code: types.UsageAlertAppMemory, amounts: func(c placementContainer) (int64, int64) { return c.held, c.limits.memory }},
			{code: types.UsageAlertAppCPU, amounts: func(c placementContainer) (int64, int64) { return c.recentCPU, c.limits.cpu }},
		} {
			if used, limit := tightest(app.containers, kind.amounts); limit > 0 {
				found = append(found, usagePressure{code: kind.code, app: app.id, name: app.name, used: used, limit: limit, ceiling: limit / 20 * 19}) //exhaustruct:enforce
			}
		}
	}
	return found
}

// tightest returns what an app uses of what it may use. When only one of its containers is about to run out, that one
// counts, not the whole app.
func tightest(containers []placementContainer, amounts func(container placementContainer) (used, limit int64)) (used, limit int64) {
	var tightUsed, tightLimit int64
	bounded := true
	for _, container := range containers {
		if !container.running {
			continue
		}
		containerUsed, containerLimit := amounts(container)
		if containerLimit == 0 {
			bounded = false
			continue
		}
		used, limit = used+containerUsed, limit+containerLimit
		if tightLimit == 0 || float64(containerUsed)/float64(containerLimit) > float64(tightUsed)/float64(tightLimit) {
			tightUsed, tightLimit = containerUsed, containerLimit
		}
	}
	if bounded && (used >= limit/20*19 || tightUsed < tightLimit/20*19) {
		return used, limit
	}
	return tightUsed, tightLimit
}

// watch returns the alerts for the pressures that last, and warns the user about the new ones.
func (p *Placement) watch(ctx context.Context, now time.Time, found []usagePressure) []types.UsageAlert {
	alerts := []types.UsageAlert{}
	watched := make(map[string]usageWatch, len(p.rounds.watched))
	for _, pressure := range found {
		key := string(pressure.code)
		// The app that uses the most of the server may change: the alert stays the same.
		if pressure.code == types.UsageAlertAppMemory || pressure.code == types.UsageAlertAppCPU {
			key += pressure.app
		}
		watch := p.rounds.watched[key]
		ceiling := pressure.ceiling
		// An alert does not come and go around its ceiling.
		if watch.raised {
			ceiling -= (pressure.limit - pressure.ceiling) / 2
		}
		if pressure.limit <= 0 || pressure.used < ceiling {
			if now.Sub(watch.told) < alertRepeat {
				watched[key] = usageWatch{told: watch.told}
			}
			continue
		}
		if watch.since.IsZero() {
			watch.since = now
		}
		watch.raised = watch.raised || now.Sub(watch.since) >= alertDelay(pressure.code)
		if watch.raised {
			alert := types.UsageAlert{ //exhaustruct:enforce
				Since: watch.since, Code: pressure.code, ProjectID: pressure.app, Name: pressure.name, Used: pressure.used, Limit: pressure.limit,
			}
			alerts = append(alerts, alert)
			if now.Sub(watch.told) >= alertRepeat {
				watch.told = now
				if err := p.warn(ctx, alert); err != nil {
					slog.WarnContext(ctx, "could not send an alert about the server", "code", alert.Code, "error", err)
				}
			}
		}
		watched[key] = watch
	}
	p.rounds.watched = watched
	return alerts
}

// alertDelay is how long something is almost full before it is worth an alert.
func alertDelay(code types.UsageAlertCode) time.Duration {
	switch code {
	case types.UsageAlertDiskFull:
		return 0
	case types.UsageAlertServerMemory, types.UsageAlertAppMemory:
		return memoryAlertDelay
	default:
		return cpuAlertDelay
	}
}
