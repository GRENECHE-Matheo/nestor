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
