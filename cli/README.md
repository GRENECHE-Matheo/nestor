<div align="center">

  <img src="../.github/assets/img/PNG-3.png" alt="Arcane Logo" width="500" />
  <p>The Official Command Line Client</p>

<a href="https://pkg.go.dev/getarcane.dev/cli/v3"><img src="https://pkg.go.dev/badge/getarcane.dev/cli/v3.svg" alt="Go Reference"></a>
<a href="https://goreportcard.com/report/getarcane.dev/cli/v3"><img src="https://goreportcard.com/badge/getarcane.dev/cli/v3" alt="Go Report Card"></a>
<a href="https://github.com/getarcaneapp/cli/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-BSD--3--Clause-blue.svg" alt="License"></a>

<br />

</div>

## Install

This module lives inside the main Arcane repo. To build the CLI locally:

- `go install getarcane.dev/cli/v3@latest`

## Versions

CLI versions are tagged as `cli/vX.Y.Z` in the main repo. Use module tags to pin a specific release:

- `go install getarcane.dev/cli/v3@cli/vX.Y.Z`

## Configure

The CLI stores config in `~/.config/arcanecli.yml`.

Create a starter config file (all supported keys):

- `arcane config init`
- `arcane config backup` (moves current config to `~/.config/arcanecli.yml.bak`)

Set the Arcane server URL:

- `arcane config set server-url http://localhost:3552`

### Authenticate (choose one)

#### Option A: Device code (OIDC must be enabled for this method, as it uses your external provider.)

- `arcane auth login`

#### Option B: API key

- `arcane config set api-key arc_xxxxxxxxxxxxx`

## Useful Global Flags

- `--output text|json` for output mode (`--json` is an alias for `--output json`)
- `--agent <id>` to limit one command to a single agent
- `--yes` to auto-confirm destructive prompts
- `--no-color` to disable ANSI color output
- `--request-timeout <duration>` to override HTTP timeout per command

## Utilities

- `arcane completion bash|zsh|fish|powershell` to generate shell completions
- `arcane doctor` to run local CLI diagnostics

## Prepare a local hosting project

This Nestor feature requires a manager and CLI built from this branch; it is not part of the upstream Arcane CLI. From the repository root, build this CLI with `go build -o ./bin/arcane ./cli`, then use `./bin/arcane` in place of `arcane` below. Configure the manager URL and credentials as described above. The account or API key needs `projects:create` permission on the selected agent.

`projects prepare-hosting` validates an image, CPU and memory limits, optional TCP ports and an optional data volume. It writes Compose YAML to stdout, with preparation notices on stderr. It does not create a project, reserve host resources, or deploy containers.

```bash
arcane --agent 0 projects prepare-hosting \
  --name demo-test \
  --image nginx:stable-alpine \
  --cpus 1 \
  --memory-mib 512 \
  --container-port 80 \
  --host-port 8080 > compose.yaml

# Review the generated file before creating and starting the project.
arcane --agent 0 projects create --name demo-test -f compose.yaml
arcane --agent 0 projects up demo-test
```

Agent `0` is the manager's local Docker engine. Pass an explicit agent when redirecting output or using `--json`. With no `--host-port`, the generated service publishes no host port. When requested, the port binds to `127.0.0.1` on the Docker host; the example becomes reachable at `http://127.0.0.1:8080` only after a successful deployment and only if the application serves HTTP. The preview does not check image availability, host capacity, port conflicts or whether the application starts.

`--cpus` defaults to `1` and `--memory-mib` to `512`. These are per-container ceilings applied by Docker at deployment, subject to the host's supported resource controls. They do not reserve dedicated cores or RAM. The generated Compose file sets the combined memory-and-swap limit to the memory limit.

For an application with persistent data, add `--volume-target /data` using the path expected by that application. The named volume belongs to the Compose project. An optional `--storage-budget-mib 10240` records a planning budget in the Compose metadata; **it does not impose a disk quota**. Volume quotas and aggregate hosting-space admission are later work.

Use `--json` to retrieve the preparation result, including Compose content and the explicit `storageBudgetEnforced` and `remoteAccessConfigured` statuses. Remote URLs, TLS, tunnels and dedicated hosting-space management are not configured by this command. See the [Hosting action plan](../nestor/HOSTING_PLAN.md) for the next stages.

## Inspect a host's hosting capabilities

Use the manager and CLI built from this branch to read the selected agent's reported capacity and resource controls:

```bash
arcane --agent 0 system hosting-capabilities
arcane --agent 0 system hosting-capabilities --json
```

The command requires `system:read` at global or selected-agent scope. It reads the selected daemon's information, including its CPU count, memory total, operating system, cgroups, announced limits, rootless mode and storage driver. The response includes its observation time and source. An unavailable or disabled daemon returns an error; the command does not substitute the manager's local resources for another destination.

CPU and memory totals describe the daemon's host, not free capacity or budgets that Nestor has admitted. `reported` means that the daemon announced a capability; it does not prove that a running workload is constrained. Missing information remains `unknown` in text output and unknown numeric values remain `null` in JSON. The diagnostic does not infer a storage quota or free disk capacity from the manager's filesystem or the storage driver's name.

At this stage, `storageQuota` is `unconfigured`, `admissionReady` is `false`, and `budgetsEnforced` is `false`. The command is read-only: it neither reserves capacity nor applies limits. See the [Hosting action plan](../nestor/HOSTING_PLAN.md) for admission and enforcement work.

## Manage persistent hosting spaces

`projects spaces` manages named groups of existing projects on one agent. Use the manager and CLI built from this branch, as above. Each space has an immutable ID, a unique name on its agent, a description, an intended usage and a revision. The recorded owner is the authenticated creator; this metadata does not grant extra permissions. Space operations require the corresponding project permissions at global or agent scope: permission over only one project does not grant access to all spaces.

```bash
arcane --agent 0 projects spaces create \
  --name demo-test --usage test --description "Application testing" \
  --cpu-budget 2 --memory-budget-mib 2048 --storage-budget-mib 10240

arcane --agent 0 projects spaces list
arcane --agent 0 projects spaces list --archived all --all --json
```

Budgets are planning values only. Zero means unspecified, and `budgetsEnforced` is always `false` in this stage. Creating a space does not reserve CPU or memory, apply container limits, impose a disk quota, or configure a remote URL. The `prepare-hosting` workflow above remains separate.

Copy the IDs and current revision from the command output before each change. The following commands are separate examples: set `space_id`, `project_id` and `space_revision` to the values you have reviewed, then refresh `space_revision` before each subsequent mutation.

```bash
arcane --agent 0 projects spaces get "$space_id" --json
arcane --agent 0 projects spaces attach "$space_id" "$project_id" --revision "$space_revision"
arcane --agent 0 projects spaces projects "$space_id" --all

# Read the new revision after a successful change before the next mutation.
arcane --agent 0 projects spaces get "$space_id"
arcane --agent 0 projects spaces update "$space_id" --revision "$space_revision" \
  --description "Updated purpose" --memory-budget-mib 4096

arcane --agent 0 projects spaces detach "$space_id" "$project_id" --revision "$space_revision"
arcane --agent 0 projects spaces archive "$space_id" --revision "$space_revision"
arcane --agent 0 projects spaces unarchive "$space_id" --revision "$space_revision"
arcane --agent 0 projects spaces delete "$space_id" --revision "$space_revision"
```

Every mutation requires `--revision`. A stale revision is refused with HTTP 409, including a retry of an already completed operation; reread the space and review the change before retrying. Repeating an attachment or detachment with the current revision leaves the relation unchanged. Updates change only the supplied flags; `--description ""` clears the description and a zero budget clears that planning value. The CLI never silently replaces your expected revision with the latest one.

A project can belong to at most one space on its agent. Attaching or detaching changes only the association; it does not move files, start or stop containers, or modify volumes. Archived spaces cannot accept projects. Archiving and deleting require an empty space. Deletion prompts for confirmation; use the existing global `--yes` or command `--force` for a noninteractive deletion after reviewing the empty space and its revision.

Lists use `--limit` from 1 to 100 and `--start` for pagination. `--all` fetches successive pages of 100; it cannot be combined with `--limit` or `--start`. For the space list, `--all` also includes archived spaces unless an explicit `--archived false|true|all` filter is supplied. The `projects` subcommand lists memberships separately, so a space detail response stays small. Use `--json` for machine-readable output; lists retain the pagination envelope.

## Pagination Config

Set global and per-resource list limits in config:

```yaml
pagination:
  default:
    limit: 25
  resources:
    containers:
      limit: 50
    images:
      limit: 100
    volumes:
      limit: 40
    networks:
      limit: 40
```

CLI precedence is:
1. `--limit`
2. `pagination.resources.<resource>.limit`
3. `pagination.default.limit`
4. command built-in default

You can configure limits with:
- `arcane config set default-limit 25`
- `arcane config set pagination.resources.containers.limit 50 pagination.resources.images.limit 100`

Legacy flag syntax remains supported:
- `arcane config set --default-limit 25`
- `arcane config set --resource-limit containers=50 --resource-limit images=100`
