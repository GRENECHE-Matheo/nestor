package scheduler

import (
	"context"
	"log/slog"

	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/types/v3"
)

type (
	SpacesBalanceJob struct {
		projects *project.Module
	}
)

const (
	SpacesBalanceJobName = "spaces-balance"
)

func NewSpacesBalanceJob(projects *project.Module) *SpacesBalanceJob {
	return &SpacesBalanceJob{projects: projects}
}

func (j *SpacesBalanceJob) Name() string {
	return SpacesBalanceJobName
}

func (j *SpacesBalanceJob) Schedule(_ context.Context) string {
	return "*/2 * * * *"
}

func (j *SpacesBalanceJob) Run(ctx context.Context) (types.SchedulerOutcome, error) {
	if err := j.projects.FollowUsage(ctx); err != nil {
		slog.WarnContext(ctx, "Could not follow what the apps use", "jobName", SpacesBalanceJobName, "error", err)
		return types.SchedulerOutcome{}, err
	}
	return types.SchedulerOutcome{Status: types.RunStatusSucceeded}, nil
}
