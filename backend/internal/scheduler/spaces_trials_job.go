package scheduler

import (
	"context"
	"log/slog"

	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/types/v3"
)

type (
	SpacesTrialsJob struct {
		projects *project.Module
	}
)

const (
	SpacesTrialsJobName = "spaces-trials"
)

func NewSpacesTrialsJob(projects *project.Module) *SpacesTrialsJob {
	return &SpacesTrialsJob{projects: projects}
}

func (j *SpacesTrialsJob) Name() string {
	return SpacesTrialsJobName
}

func (j *SpacesTrialsJob) Schedule(_ context.Context) string {
	return "* * * * *"
}

func (j *SpacesTrialsJob) Run(ctx context.Context) (types.SchedulerOutcome, error) {
	if err := j.projects.EndTrials(ctx); err != nil {
		slog.WarnContext(ctx, "Could not end every trial", "jobName", SpacesTrialsJobName, "error", err)
		return types.SchedulerOutcome{}, err
	}
	return types.SchedulerOutcome{Status: types.RunStatusSucceeded}, nil
}
