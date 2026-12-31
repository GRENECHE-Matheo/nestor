package deploy

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"getarcane.dev/cli/v3/internal/client"
	"getarcane.dev/cli/v3/internal/cmdutil"
	"getarcane.dev/cli/v3/internal/output"
	clitypes "getarcane.dev/cli/v3/internal/types"
	"getarcane.dev/types/v3"
)

// outcome is what a deployment did, as --json prints it.
type outcome struct {
	Action    string `json:"action"`
	State     string `json:"state"`
	App       string `json:"app,omitempty"`
	ProjectID string `json:"projectId,omitempty"`
	Commit    string `json:"commit,omitempty"`
	From      string `json:"from,omitempty"`
	URL       string `json:"url,omitempty"`
	Group     string `json:"group,omitempty"`
	Account   string `json:"account,omitempty"`
	JobID     string `json:"jobId,omitempty"`
	Error     string `json:"error,omitempty"`
	Log       string `json:"log,omitempty"`
	// What a script prints ends up in its log: the password that Nestor made is only shown in a terminal.
	password string
	Warnings []string `json:"warnings,omitempty"`
	Silent   bool     `json:"silent,omitzero"`
	Restored bool     `json:"restored,omitzero"`
}

const (
	actionInstall = "install"
	actionUpdate  = "update"
	actionRestart = "restart"
	actionNone    = "none"

	stateDone     = "done"
	stateFailed   = "failed"
	stateUnderway = "underway"

	pollPause = 2 * time.Second
	// The server may restart, or be out of reach for a moment, while the app is being built.
	patience = 2 * time.Minute
)

var stateText = map[string]string{
	"preparing": "Reading the repository",
	"building":  "Building the app",
	"starting":  "Starting the app",
	"checking":  "Waiting for its page",
}

// follow starts a job on the server and waits for its end.
func (d *deployment) follow(ctx context.Context, result outcome, group *types.HostingGroup, path string, body any) error {
	started, err := d.client.PostJSON[types.InstallJob](ctx, path, body)
	if err != nil {
		return fmt.Errorf("failed to start: %w", err)
	}
	result.JobID = started.Data.ID
	job, err := d.wait(ctx, started.Data)
	if err != nil {
		result.State, result.Error = stateUnderway, err.Error()
		return errors.Join(d.print(result), err)
	}
	result.State, result.Error, result.Restored, result.Silent = job.State, job.Error, job.Restored, job.Silent
	result.URL = job.URL
	if job.Credentials != nil {
		result.Account, result.password = job.Credentials.Username, job.Credentials.Password
	}
	result.ProjectID, result.App = cmp.Or(job.ProjectID, result.ProjectID), cmp.Or(job.ProjectName, result.App)
	if job.State == stateFailed {
		result.Log = job.Log
	}
	switch {
	case job.Unchanged:
		result.Action = actionNone
	case result.Commit == result.From:
		result.Action = actionRestart
	}
	return d.finish(ctx, result, group)
}

func (d *deployment) wait(ctx context.Context, job types.InstallJob) (types.InstallJob, error) {
	limited, cancel := context.WithTimeout(ctx, d.options.timeout)
	defer cancel()
	// Without a screen to draw on, each step is a line of its own.
	lines := cmdutil.JSONOutputEnabled(d.cmd) || !output.IsTerminal(output.Stderr()) || !output.IsTerminal(output.Stdout())
	progress := output.StartTracker(limited, output.Stderr(), !lines)
	defer progress.Stop()
	shown, reached := "", time.Now()
	for job.State != stateDone && job.State != stateFailed {
		if job.State != shown {
			if lines {
				_, _ = fmt.Fprintln(output.Stderr(), stateText[job.State]+"…")
			}
			progress.Finish(shown, nil)
			progress.SetProgress(job.State, stateText[job.State], 0, 0, false)
			shown = job.State
		}
		select {
		case <-limited.Done():
			return job, cmdutil.WithExitCode(exitUnderway, errors.New("still not done: it goes on without this command, and the home page of Nestor will tell how it ended"))
		case <-time.After(pollPause):
		}
		read, err := d.client.GetJSON[types.InstallJob](limited, clitypes.InstallJob(job.ID))
		if err == nil {
			job, reached = read.Data, time.Now()
			continue
		}
		if status, ok := errors.AsType[*client.StatusError](err); ok && status.StatusCode == http.StatusNotFound {
			return job, cmdutil.WithExitCode(exitUnderway, errors.New("the server no longer knows this deployment, it may have restarted meanwhile: look at the app in Nestor"))
		}
		if limited.Err() == nil && time.Since(reached) > patience {
			return job, cmdutil.WithExitCode(exitUnderway, fmt.Errorf("the server no longer answers, and may still be at work: %w", err))
		}
	}
	return job, nil
}

// finish puts the app in its group, and tells how the deployment ended.
func (d *deployment) finish(ctx context.Context, result outcome, group *types.HostingGroup) error {
	if result.State == stateFailed {
		failed := cmdutil.WithExitCode(exitFailed, errors.New(result.Error))
		return errors.Join(d.print(result), failed)
	}
	var placed error
	if group != nil {
		if placed = d.place(ctx, result.ProjectID, group.ID); placed == nil {
			result.Group = group.Name
		} else {
			placed = fmt.Errorf("the app runs, but could not be put in the group %s: %w", group.Name, placed)
			result.Error = placed.Error()
		}
	}
	return errors.Join(d.print(result), placed)
}

func (d *deployment) place(ctx context.Context, projectID, groupID string) error {
	// The group may have changed while the app was being built.
	listed, err := d.client.GetJSON[[]types.HostingGroup](ctx, clitypes.ProjectHostingGroups(server))
	if err != nil {
		return err
	}
	index := slices.IndexFunc(listed.Data, func(group types.HostingGroup) bool { return group.ID == groupID })
	if index < 0 {
		return errors.New("it is no longer there")
	}
	group := listed.Data[index]
	if slices.ContainsFunc(group.Apps, func(app types.HostingGroupApp) bool { return app.ProjectID == projectID }) {
		return nil
	}
	_, err = d.client.PostJSON[types.HostingOverview](ctx, clitypes.ProjectHostingSpaceApps(server, groupID), types.PlaceHostingApp{ProjectID: projectID, Revision: group.Revision})
	return err
}

func (d *deployment) print(result outcome) error {
	d.told = true
	if cmdutil.JSONOutputEnabled(d.cmd) {
		result.Warnings = d.warnings
		return cmdutil.PrintJSON(result)
	}
	switch {
	case result.State == stateUnderway:
		return nil
	case result.State == stateFailed:
		if result.Log != "" {
			_, _ = fmt.Fprintln(output.Stderr(), result.Log)
		}
		if result.Restored {
			output.Warning("%s went back to the version it ran before.", result.App)
		}
		return nil
	case result.Action == actionNone:
		output.Success("%s already runs this version (%s)", result.App, short(result.Commit))
	case result.Action == actionRestart:
		output.Success("%s had stopped, and runs %s again", result.App, short(result.Commit))
	case result.Action == actionUpdate:
		output.Success("%s now runs %s instead of %s", result.App, short(result.Commit), short(result.From))
	default:
		output.Success("%s is installed and runs %s", result.App, short(result.Commit))
	}
	if result.URL != "" {
		output.KeyValue("Address", result.URL)
	}
	if result.Silent {
		output.Warning("The app runs, but no page answered at its port: its address is not given.")
	}
	if result.Group != "" {
		output.KeyValue("Group", result.Group)
	}
	if result.password == "" {
		return nil
	}
	if result.Account != "" {
		output.KeyValue("Account", result.Account)
	}
	if output.IsTerminal(output.Stdout()) {
		output.KeyValue("Password", result.password)
		return nil
	}
	output.KeyValue("Password", "in the settings of the app, in Nestor (it is only shown in a terminal)")
	return nil
}

func short(commit string) string {
	return commit[:min(len(commit), 7)]
}
