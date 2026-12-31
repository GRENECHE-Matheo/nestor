// Package deploy installs the app of a Git repository on the server, and brings it to its newest version afterwards.
package deploy

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"getarcane.dev/cli/v3/internal/client"
	"getarcane.dev/cli/v3/internal/cmdutil"
	"getarcane.dev/cli/v3/internal/output"
	clitypes "getarcane.dev/cli/v3/internal/types"
	"getarcane.dev/types/v3"
)

type options struct {
	branch, file, commit, app, group string
	settings, ports                  []string
	timeout                          time.Duration
	another                          bool
}

// The app is on the server that Nestor runs on: the repository is read, built and started there.
const server = "0"

func Command() *cobra.Command {
	var opts options
	cmd := &cobra.Command{
		Annotations: map[string]string{"arcane:scope": cmdutil.ScopeGlobal},
		Use:         "deploy [address of a repository]",
		Short:       "Install the app of a Git repository, or bring it to its newest version",
		Long: `Install the app of a Git repository, or bring it to its newest version when it is on the server already.

Nestor reads the Compose file or the Dockerfile of the repository, fills the settings it can, builds the app on the
server and starts it. The command waits for the real result. An address is only given once a page answered there. When
a new version does not start, the one before runs again.

Exit codes:
  0  the app runs the version asked for
  1  the server could not be reached, or refused the request
  3  something is missing: a setting (--set), a choice, or your agreement (--yes)
  4  the repository cannot be read or installed
  5  the app could not be built or started
  6  still not done after --timeout, or when the command was interrupted; the server goes on without it`,
		Example: `  nestor deploy https://github.com/example/app
  nestor deploy https://github.com/example/app --group Production --set TITLE=Hello
  nestor deploy --app app --commit <hash>
  nestor deploy https://github.com/example/app --yes --json`,
		Args:         cobra.MaximumNArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if (len(args) == 0) == (opts.app == "") {
				return errors.New("give either the address of a repository, or --app for an app that came from one")
			}
			if opts.app != "" && (opts.another || opts.branch != "" || opts.file != "" || len(opts.ports) > 0) {
				return errors.New("--new, --branch, --file and --port are for an app that is not installed yet")
			}
			c, err := serverClient(cmd)
			if err != nil {
				return err
			}
			run := deployment{cmd: cmd, client: c, options: opts}
			if len(args) == 1 {
				run.address = args[0]
			}
			err = run.start(cmd.Context())
			if err != nil && !run.told && cmdutil.JSONOutputEnabled(cmd) {
				return errors.Join(run.print(outcome{Action: actionNone, State: stateFailed, App: opts.app, Error: err.Error()}), err)
			}
			return err
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&opts.app, "app", "", "Name of the installed app to update, instead of an address")
	flags.StringVar(&opts.branch, "branch", "", "Branch to follow (default: the one of the repository)")
	flags.StringVar(&opts.file, "file", "", "Compose file or Dockerfile to use when the repository has several")
	flags.StringVar(&opts.commit, "commit", "", "Full hash of the version to run, for an app that is installed already")
	flags.StringVar(&opts.group, "group", "", "Group of the home page to put the app in, by name or ID")
	flags.StringArrayVar(&opts.settings, "set", nil, "Setting of the app, as KEY=VALUE; KEY alone takes it from the environment (repeatable)")
	flags.StringArrayVar(&opts.ports, "port", nil, "Port on the server, as [SERVICE:]PORT_OF_THE_APP=PORT (repeatable)")
	flags.BoolVar(&opts.another, "new", false, "Install another copy of an app that is on the server already")
	flags.DurationVar(&opts.timeout, "timeout", 45*time.Minute, "How long to wait for the result")
	cmd.AddCommand(newVersionsCmd())
	return cmd
}

func newVersionsCmd() *cobra.Command {
	return &cobra.Command{
		Annotations: map[string]string{"arcane:scope": cmdutil.ScopeGlobal},
		Use:         "versions <app>",
		Short:       "Show the version an app runs, the newest one and those before",
		Long: "Show the version that an app installed from a repository runs, the newest one of its branch, and those that ran before. " +
			"Go back to one with « nestor deploy --app <app> --commit <hash> ».",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := serverClient(cmd)
			if err != nil {
				return err
			}
			app, err := findApp(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.ProjectOrigin]{
				Method:         http.MethodGet,
				Path:           clitypes.InstallOrigin(app.ID) + "?refresh=true",
				FailureMessage: "failed to read the versions of " + app.Name,
				Render: func(origin types.ProjectOrigin) error {
					renderVersions(app.Name, origin)
					return nil
				},
			})
		},
	}
}

func serverClient(cmd *cobra.Command) (*client.Client, error) {
	c, err := cmdutil.ClientFromCommand(cmd)
	if err != nil {
		return nil, err
	}
	if c.EnvID() != server {
		return nil, fmt.Errorf("apps from a repository are installed on the server of Nestor itself (agent %s), not on another one", server)
	}
	return c, nil
}

func renderVersions(name string, origin types.ProjectOrigin) {
	output.Header("%s", name)
	output.KeyValue("Repository", origin.URL)
	output.KeyValue("Branch", origin.Branch)
	output.KeyValue("Runs", versionLabel(origin.Current))
	switch {
	case origin.Error != "":
		output.Warning("The repository could not be read: %s", origin.Error)
	case origin.Latest == origin.Current.Hash:
		output.KeyValue("Newest", "this one")
	default:
		output.KeyValue("Newest", origin.Latest)
	}
	for _, version := range origin.Versions {
		output.KeyValue("Before", versionLabel(version.GitCommit))
	}
}

func versionLabel(commit types.GitCommit) string {
	if commit.Title == "" {
		return commit.Hash
	}
	return fmt.Sprintf("%s  %s  %s", commit.Hash, commit.Date.Format(time.DateOnly), commit.Title)
}
