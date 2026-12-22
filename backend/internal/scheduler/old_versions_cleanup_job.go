package scheduler

import (
	"context"
	"log/slog"

	"getarcane.dev/arcane/v3/internal/system"
	"getarcane.dev/types/v3"
)

const (
	OldVersionsCleanupJobName = "old-versions-cleanup"
)

func NewOldVersionsCleanupJob(service *system.SystemService) types.SchedulerJob {
	return &types.GenericJob{
		JobName:    OldVersionsCleanupJobName,
		ScheduleFn: func(context.Context) string { return "25 */6 * * *" },
		RunFn: func(ctx context.Context) (types.SchedulerOutcome, error) {
			removed, err := service.RemoveOldVersions(ctx)
			if removed > 0 {
				slog.InfoContext(ctx, "Removed Nestor's old versions", "jobName", OldVersionsCleanupJobName, "removed", removed)
			}
			if err != nil {
				slog.WarnContext(ctx, "Could not remove every old version of Nestor", "jobName", OldVersionsCleanupJobName, "error", err)
				return types.SchedulerOutcome{}, err
			}
			return types.SchedulerOutcome{Status: types.RunStatusSucceeded}, nil
		},
	}
}
