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

For an application with persistent data, add `--volume-target /data` using the path expected by that application. The named volume belongs to the Compose project. An optional `--storage-budget-mib 10240` records a planning budget in the Compose metadata; **it does not impose a disk quota**. Volume quotas remain later work. The separate CPU/RAM reservation commands below do not deploy this Compose file or apply its limits.

Use `--json` to retrieve the preparation result, including Compose content and the explicit `storageBudgetEnforced` and `remoteAccessConfigured` statuses. Remote URLs, TLS, tunnels and dedicated hosting-space management are not configured by this command. See the [Hosting action plan](../nestor/HOSTING_PLAN.md) for the next stages.

## Inspect a host's hosting capabilities

Use the manager and CLI built from this branch to read the selected agent's reported capacity and resource controls:

```bash
arcane --agent 0 system hosting-capabilities
arcane --agent 0 system hosting-capabilities --json
```

The command requires `system:read` at global or selected-agent scope. It reads the selected daemon's information, including its CPU count, memory total, operating system, cgroups, announced limits, rootless mode and storage driver. The response includes its observation time and source. An unavailable or disabled daemon returns an error; the command does not substitute the manager's local resources for another destination.

CPU and memory totals describe the daemon's host, not free capacity or budgets that Nestor has admitted. `reported` means that the daemon announced a capability; it does not prove that a running workload is constrained. Missing information remains `unknown` in text output and unknown numeric values remain `null` in JSON. The diagnostic does not infer a storage quota or free disk capacity from the manager's filesystem or the storage driver's name.

This diagnostic keeps `storageQuota` as `unconfigured`, `admissionReady` as `false`, and `budgetsEnforced` as `false`: it does not evaluate the separate hosting capacity policy. Use `projects hosting-capacity get` for that policy's admission readiness. The diagnostic is read-only and neither reserves capacity nor applies limits.

## Manage persistent hosting spaces

`projects spaces` manages named groups of existing projects on one agent. Use the manager and CLI built from this branch, as above. Each space has an immutable ID, a unique name on its agent, a description, an intended usage and a revision. The recorded owner is the authenticated creator; this metadata does not grant extra permissions. Space operations require the corresponding project permissions at global or agent scope: permission over only one project does not grant access to all spaces.

```bash
arcane --agent 0 projects spaces create \
  --name demo-test --usage test --description "Application testing" \
  --cpu-budget 2 --memory-budget-mib 2048 --storage-budget-mib 10240

arcane --agent 0 projects spaces list
arcane --agent 0 projects spaces list --archived all --all --json
```

These are requested budgets. Zero means unspecified, and `budgetsEnforced` remains `false`. Creating a space does not reserve CPU or memory, apply container limits, impose a disk quota, or configure a remote URL. Use `spaces reserve` below to admit CPU/RAM into the configured policy, and `spaces reservation` to read that separate reservation. The `prepare-hosting` workflow above remains separate.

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

Every mutation requires `--revision`. A stale revision is refused with HTTP 409, including a retry of an already completed operation; reread the space and review the change before retrying. Repeating an attachment or detachment with the current revision leaves the relation unchanged. Updates change only the supplied flags; `--description ""` clears the description and a zero budget clears that planning value. CPU/RAM budget updates through `spaces update` are refused while the space has a reservation; use `spaces reserve` to resize it atomically. The CLI never silently replaces your expected revision with the latest one.

A project can belong to at most one space on its agent. Attaching or detaching changes only the association; it does not move files, start or stop containers, or modify volumes. Archived spaces and spaces with a CPU/RAM reservation cannot accept projects in this stage. Archiving and deleting require an empty space and release its reservation atomically. Restoring an archived space restores its metadata without reserving capacity again. Deletion prompts for confirmation; use the existing global `--yes` or command `--force` for a noninteractive deletion after reviewing the empty space and its revision.

Lists use `--limit` from 1 to 100 and `--start` for pagination. `--all` fetches successive pages of 100; it cannot be combined with `--limit` or `--start`. For the space list, `--all` also includes archived spaces unless an explicit `--archived false|true|all` filter is supplied. The `projects` subcommand lists memberships separately, so a space detail response stays small. Use `--json` for machine-readable output; lists retain the pagination envelope.

## Reserve hosting CPU and memory

`projects hosting-capacity` manages a durable policy for one selected agent. The policy sets a CPU/RAM envelope, an allowance kept for the host, and an allowance for existing containers. The remaining policy capacity can be reserved by active, empty hosting spaces. This is accounting admission only: `budgetsEnforced` remains `false`, storage is indicative, and no container limit or deployment is changed.

Read the current policy and its observation before configuring it:

```bash
arcane --agent 0 projects hosting-capacity get --json
```

Set `policy_revision` to the revision returned by this command. Choose amounts appropriate for the observed host and existing container limits; the following values are only an example. Every amount is required, including both external reserves. Specify `0` explicitly for an external reserve only when applicable.

```bash
arcane --agent 0 projects hosting-capacity configure --revision "$policy_revision" \
  --cpu-capacity 8 --memory-capacity-mib 16384 \
  --host-cpu-reserve 1 --host-memory-reserve-mib 2048 \
  --external-cpu-reserve 1 --external-memory-reserve-mib 2048
```

The host reserves must be positive. The configured envelope cannot exceed the observed CPU/RAM totals. Host reserves, external reserves and existing hosting reservations must fit inside the envelope. Reservations from different spaces are admitted transactionally, so simultaneous requests cannot both consume the same remaining policy capacity. Reconfiguring the policy never silently discards existing reservations.

Configuration and reservation require a fresh, successful observation of a Linux daemon announcing CPU and memory controls. Existing containers, stopped ones included, count for their CPU and memory limits. A running container without a limit, or with Nestor's « No limit » (the host totals), counts as what it uses now plus a margin: twice its CPU (at least 0.05 CPU) and a quarter more memory plus 32 MiB. This estimate is reported as such and is not enforced by Docker. A stopped container without a limit is reported and not counted until it runs. The sums must fit in the external reserves. The inventory is bounded to 256 containers. An unavailable daemon, incomplete observation or exceeded inventory bound also blocks configuration and reservation. The persisted policy remains readable when the daemon is unavailable, with `admissionReady=false` and explanatory reasons.

Choose an active, empty space and read both revisions. `reservation` returns `reservation: null` if it has no allocation, together with the current `spaceRevision`.

```bash
arcane --agent 0 projects spaces reservation "$space_id" --json
arcane --agent 0 projects hosting-capacity get --json

# Set space_revision and policy_revision to the values just reviewed.
arcane --agent 0 projects spaces reserve "$space_id" \
  --revision "$space_revision" --policy-revision "$policy_revision" \
  --cpu 2 --memory-mib 1024
```

`reserve` creates or resizes the reservation and updates the space's requested CPU/RAM budgets in the same transaction. The returned `spaceRevision` is the value to use for the next space mutation. Review the current policy revision again before another reservation; a stale space or policy revision is refused, and the CLI does not refresh it automatically. While a reservation exists, attaching a project and separately patching its CPU/RAM budgets are refused. Deployment and enforcement integration remain later work.

To release the accounting reservation, first reread the space revision:

```bash
arcane --agent 0 projects spaces reservation "$space_id" --json
# Set space_revision to the returned spaceRevision.
arcane --agent 0 projects spaces release "$space_id" --revision "$space_revision"
```

Human-readable output separates the policy envelope, both reserves, hosting allocations and remaining policy capacity. The JSON responses retain exact integer CPU amounts in billionths of one CPU and memory amounts in bytes. `admissionReady` describes the policy and the point-in-time observation used for this response; it does not guarantee ongoing free resources. Changes made directly through Docker after that observation are outside the reservation transaction. A reservation is durable accounting, not an operating-system reservation, workload isolation or proof of CPU/RAM enforcement. See the [Hosting action plan](../nestor/HOSTING_PLAN.md) for the next stages.

## Review a hosting resource application plan

`projects spaces application plan` inspects an existing project and proposes Compose CPU, RAM and combined RAM-and-swap limits from an existing reservation. The space must be active and empty, with a CPU/RAM reservation; the project must be on the selected agent and unattached to any space. This first stage supports one literal Compose service and one existing container. GitOps projects, builds, interpolation, environment files and ambiguous sources or container identities are refused. See the [Hosting action plan](../nestor/HOSTING_PLAN.md) for the supported source constraints.

The account or API key needs all three permissions at global or selected-agent scope: `projects:read`, `containers:read` and `environment-settings:read`. Permission over only the candidate project is insufficient. Read the current revisions and set `project_id` to the existing project's ID:

```bash
arcane --agent 0 projects spaces reservation "$space_id" --json
arcane --agent 0 projects hosting-capacity get --json

# Set space_revision and policy_revision to the values just reviewed.
arcane --agent 0 projects spaces application plan "$space_id" \
  --project "$project_id" --revision "$space_revision" \
  --policy-revision "$policy_revision" --json
```

Both revisions must be positive; a stale revision is refused without automatically retrying. Human output shows the target, limits in CPU cores and readable memory units, source fingerprints and expiry. JSON also includes the proposed `composeContent` and exact integer limits. The combined RAM-and-swap limit equals the proposed RAM limit, allowing no additional swap.

`plannedAt` and `expiresAt` bound a 30-second observation window, including any wait for the project lock. Expiry is not an application token or a guarantee that the host stays unchanged during that window. This command changes no files, containers, memberships or reservations; `budgetsEnforced`, `runtimeChanged` and `composeChanged` remain `false`. The candidate still counts as an existing container alongside the separate space reservation. There is no apply command or route in this stage; applying and verifying the limits remains later work.

## Save and check a prepared hosting application

`projects spaces application prepare` persists a journal entry after a fresh validation of the project, reservation, Compose source and exact container. The entry records their identities and fingerprints, plus the proposed CPU/RAM limits. Preparation advances the space revision but keeps the reservation amounts unchanged. It does not write Compose, update Docker or attach the project.

All journal commands require the same three read permissions as `plan`; `prepare` and `cancel` additionally require `projects:update`, at global or selected-agent scope. A prepared entry holds its space reservation: capacity-policy changes, space changes and membership changes for that space or project are refused until cancellation. Ordinary project edits remain available and can make the saved preparation stale; `check` detects that drift.

Choose a new nonzero lowercase UUID for `operation_id` before sending the request, and keep it for retries:

```bash
arcane --agent 0 projects spaces application prepare "$space_id" \
  --operation "$operation_id" --project "$project_id" \
  --revision "$space_revision" --policy-revision "$policy_revision" --json

arcane --agent 0 projects spaces application list "$space_id" --all --json
arcane --agent 0 projects spaces application get "$space_id" "$operation_id" --json
arcane --agent 0 projects spaces application check "$space_id" "$operation_id" --json
```

`list` lets you find the saved operation ID and journal revision after a restart or an interrupted response. It returns prepared and cancelled history, with `--limit` (1–100) and `--start`, or `--all` for every page. Listing does not revalidate the recorded target.

Repeating `prepare` with the same operation UUID and identical original request returns the saved entry, even after cancellation; it never reopens a cancelled operation. Reusing the UUID with different inputs is refused. A retry or `get` reads history; it does not prove that the project and engine still match. `check` performs a fresh read-only comparison and refuses changed conditions. A successful response includes `matches: true`, `checkedAt` and `expiresAt`; its 30-second observation window does not authorize or perform application.

To cancel the preparation, use the **journal revision** returned by `prepare` or `get`, not the space revision:

```bash
arcane --agent 0 projects spaces application cancel "$space_id" "$operation_id" \
  --revision "$journal_revision" --json
```

Cancellation retains the journal, marks it `cancelled` and advances the space revision. It preserves the CPU/RAM reservation and makes no project or container changes. Retry an interrupted cancellation with the original journal revision (`1`); the resulting cancelled entry has journal revision `2`. Read `spaces reservation` again before any later reservation change. These commands keep `budgetsEnforced`, `runtimeChanged` and `composeChanged` false; they do not apply limits, perform accounting transfer or recover an interrupted runtime update.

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
