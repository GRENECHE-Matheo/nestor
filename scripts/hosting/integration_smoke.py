"""Exercise the real manager and CLI against an isolated Docker API fixture."""

import argparse
import copy
from datetime import datetime
from decimal import Decimal
import hashlib
import json
from pathlib import Path
import re
import signal
import sys

import yaml

from runtime import CONTAINER_ID, CPU, MIB, Runtime, files_snapshot


BASE = "/api/agents/0/projects/hosting"


def assert_proposed_limits(runtime, planned, name):
    service = yaml.safe_load(planned["composeContent"])["services"][planned["serviceName"]]
    nested = service.get("deploy", {}).get("resources", {}).get("limits", {})
    cpus = [value for value in (service.get("cpus"), nested.get("cpus")) if value is not None]
    memory = [value for value in (service.get("mem_limit"), nested.get("memory")) if value is not None]
    runtime.check(name, bool(cpus) and bool(memory)
                  and all(Decimal(str(value)) * CPU == planned["cpuNano"] for value in cpus)
                  and all(int(value) == planned["memoryBytes"] for value in memory)
                  and int(service["memswap_limit"]) == planned["memorySwapBytes"])


def admission(runtime):
    policy_request = {"revision": 1, "cpuCapacity": 8, "memoryCapacityMiB": 16384,
                      "hostCpuReserve": 1, "hostMemoryReserveMiB": 1024,
                      "externalCpuReserve": 2, "externalMemoryReserveMiB": 2048}
    policy = runtime.request("PUT", BASE + "/capacity", policy_request)
    runtime.check("bounded inventory permits capacity configuration", policy["admissionReady"])
    runtime.check("bounded inventory counts exact CPU and memory", policy["observation"]["externalCpuNano"] == CPU // 2
                  and policy["observation"]["externalMemoryBytes"] == 512 * MIB)
    space = runtime.request("POST", BASE + "/spaces", {"name": "integration-space"}, expected=201)
    reserve = {"revision": space["revision"], "policyRevision": policy["revision"], "cpuBudget": 1, "memoryBudgetMiB": 1024}
    policy_request["revision"] = policy["revision"]
    # A running container without a limit counts as what it uses (0.16 CPU, 300 MiB in the fixture) plus a margin:
    # twice its CPU and a quarter more memory plus 32 MiB.
    estimated_cpu, estimated_memory = 320_000_000, 407 * MIB
    cases = [
        ("zero CPU", 0, 512 * MIB, {}, estimated_cpu, 512 * MIB, "external_estimated"),
        ("host-total CPU", 8 * CPU, 512 * MIB, {}, estimated_cpu, 512 * MIB, "external_estimated"),
        ("above-host CPU", 9 * CPU, 512 * MIB, {}, estimated_cpu, 512 * MIB, "external_estimated"),
        ("quota-only CPU", 0, 512 * MIB, {"CpuPeriod": 100000, "CpuQuota": 50000}, CPU // 2, 512 * MIB, None),
        ("zero memory", CPU // 2, 0, {}, CPU // 2, estimated_memory, "external_estimated"),
        ("host-total memory", CPU // 2, 16384 * MIB, {}, CPU // 2, estimated_memory, "external_estimated"),
        ("above-host memory", CPU // 2, 17408 * MIB, {}, CPU // 2, estimated_memory, "external_estimated"),
    ]
    for label, cpu, memory, extra, counted_cpu, counted_memory, code in cases:
        runtime.fixture.limits(cpu, memory, **extra)
        observed = runtime.request("GET", BASE + "/capacity")
        codes = [reason["code"] for reason in observed["reasons"]]
        runtime.check(label + " is counted from its limit or measured use", observed["admissionReady"]
                      and observed["observation"]["externalCpuNano"] == counted_cpu
                      and observed["observation"]["externalMemoryBytes"] == counted_memory
                      and (code in codes if code else "external_estimated" not in codes))
    runtime.fixture.limits(0, 0)
    with runtime.fixture.lock:
        runtime.fixture.containers[CONTAINER_ID]["Config"]["Labels"] = {"com.getarcaneapp.internal.resource": "true"}
    observed = runtime.request("GET", BASE + "/capacity")
    runtime.check("an internal temporary helper receives no admission exemption",
                  observed["observation"]["externalCpuNano"] == estimated_cpu
                  and observed["observation"]["externalMemoryBytes"] == estimated_memory)
    with runtime.fixture.lock:
        item = runtime.fixture.containers[CONTAINER_ID]
        item["Config"]["Labels"] = {}
        item["State"] = {**item["State"], "Status": "exited", "Running": False}
    observed = runtime.request("GET", BASE + "/capacity")
    runtime.check("a stopped container without a limit is reported and not counted",
                  observed["observation"]["externalCpuNano"] == 0 and observed["observation"]["uncountedCount"] == 1
                  and "external_uncounted" in [reason["code"] for reason in observed["reasons"]])
    runtime.fixture.limits()
    observed = runtime.request("GET", BASE + "/capacity")
    runtime.check("stopped containers keep their limits accounted", observed["observation"]["externalCpuNano"] == CPU // 2
                  and observed["observation"]["externalMemoryBytes"] == 512 * MIB)
    reservation = runtime.request("PUT", BASE + f"/spaces/{space['id']}/reservation", reserve)
    runtime.check("bounded capacity admits the exact requested reservation", reservation["reservation"]["cpuNano"] == CPU
                  and reservation["reservation"]["memoryBytes"] == 1024 * MIB and not reservation["budgetsEnforced"])
    runtime.check("admission never mutates Docker", not runtime.fixture.mutations)
    cli_policy = runtime.cli("projects", "hosting-capacity", "get")
    runtime.check("CLI reads the current admitted policy", cli_policy["revision"] == policy["revision"])
    return space["id"], reservation["spaceRevision"], policy["revision"]


def busy_container(runtime):
    busy = "d" * 64
    with runtime.fixture.lock:
        item = copy.deepcopy(runtime.fixture.containers[CONTAINER_ID])
        item.update({"Id": busy, "Name": "/hosting-busy", "HostConfig": {"NanoCpus": 0, "Memory": 512 * MIB, "MemorySwap": 512 * MIB}})
        runtime.fixture.containers[busy] = item
        runtime.fixture.processor_use[busy] = 90
    try:
        observed = runtime.request("GET", BASE + "/capacity")
        runtime.check("a busy container without a limit leaves half the processor to share",
                      observed["observation"]["externalCpuNano"] == CPU // 2 + 4 * CPU)
    finally:
        with runtime.fixture.lock:
            runtime.fixture.containers.pop(busy)


def groups(runtime, project_id):
    path = BASE + "/groups"

    def limits():
        with runtime.fixture.lock:
            return copy.deepcopy(runtime.fixture.containers[CONTAINER_ID]["HostConfig"])

    def named(name):
        return next((group for group in runtime.request("GET", path) if group["name"] == name), None)

    before = limits()
    created = runtime.request("POST", path, {"name": "Games", "projectIds": [project_id], "cpus": 1.5, "memoryMiB": 1024}, expected=201)
    runtime.check("a new group gives its share to its app at once", limits()["NanoCpus"] == 3 * CPU // 2
                  and limits()["Memory"] == 1024 * MIB and not created.get("problem"))
    runtime.check("the group is listed with its share and its app", named("Games")["cpuNano"] == 3 * CPU // 2
                  and named("Games")["memoryBytes"] == 1024 * MIB
                  and [app["projectId"] for app in named("Games")["apps"]] == [project_id])
    applied = limits()
    for label, name, memory, field in [("a name already used", "Games", 64, "name"),
                                       ("a share bigger than the server", "Huge", 1 << 20, "server")]:
        refused = runtime.request("POST", path, {"name": name, "projectIds": [], "cpus": 0.1, "memoryMiB": memory}, expected=409)
        runtime.check(label + " is refused with its reason and changes nothing", refused["details"]["field"] == field
                      and named("Huge") is None and limits() == applied)
    listing = [{"permission": "projects:list", "environmentId": "0"}]
    key = runtime.request("POST", "/api/apikeys", {"name": "groups-read-only", "permissions": listing})
    change = {"name": "Taken", "projectIds": [], "cpus": 0.1, "memoryMiB": 64}
    runtime.check("reading the groups does not allow changing them", runtime.api("GET", path, api_key=key["key"])[0] == 200
                  and runtime.api("POST", path, change, api_key=key["key"])[0] == 403
                  and runtime.api("PUT", f"{path}/{created['id']}", {**change, "revision": created["revision"]}, api_key=key["key"])[0] == 403)
    renamed = runtime.request("PUT", f"{path}/{created['id']}", {"name": "Renamed", "projectIds": [], "cpus": 1, "memoryMiB": 512,
                                                               "revision": created["revision"]})
    runtime.check("an app that leaves a group gets its former limits back", limits()["NanoCpus"] == before["NanoCpus"]
                  and limits()["Memory"] == before["Memory"] and named("Renamed")["memoryBytes"] == 512 * MIB)
    runtime.request("PUT", f"{path}/{created['id']}", {"name": "Late", "projectIds": [], "cpus": 1, "memoryMiB": 512,
                                                      "revision": created["revision"]}, expected=409)
    runtime.request("DELETE", BASE + f"/spaces/{created['id']}/apps?revision={renamed['revision']}")
    runtime.check("a change based on an old state is refused, and a deleted group is gone", named("Late") is None and named("Renamed") is None)


def unlimited_ordinary(runtime):
    with runtime.fixture.lock:
        original = copy.deepcopy(runtime.fixture.containers[CONTAINER_ID])
        runtime.fixture.containers[CONTAINER_ID]["State"]["Running"] = True
        runtime.fixture.containers[CONTAINER_ID]["State"]["Status"] = "running"
    resources = runtime.request("PUT", f"/api/agents/0/containers/{CONTAINER_ID}/resources", {"memoryMb": 0, "cpus": 0})
    with runtime.fixture.lock:
        changed = copy.deepcopy(runtime.fixture.containers[CONTAINER_ID])
    runtime.check("ordinary Sans limite retains its container identity and start time", changed["Id"] == original["Id"]
                  and changed["State"]["StartedAt"] == original["State"]["StartedAt"])
    # Docker cannot remove a memory limit from a running container, so Nestor sets one that no server reaches: 1 PiB.
    runtime.check("ordinary Sans limite sends the host CPU total and no reachable memory limit",
                  changed["HostConfig"]["NanoCpus"] == 8 * CPU and changed["HostConfig"]["Memory"] == 1 << 50)
    runtime.check("ordinary Sans limite remains visible as unlimited", resources["memoryMb"] == 0 and resources["cpus"] == 0)
    runtime.check("ordinary Sans limite uses exactly one Docker update", len(runtime.fixture.mutations) == 1
                  and runtime.fixture.mutations[0]["path"].endswith("/update"))
    runtime.fixture.limits()


def plan_cli(runtime, planned, space_id, project_id, space_revision, policy_revision):
    command = ("projects", "spaces", "application", "plan", space_id)
    flags = {"--project": project_id, "--revision": str(space_revision), "--policy-revision": str(policy_revision)}
    arguments = [item for pair in flags.items() for item in pair]
    cli_plan = runtime.cli(*command, *arguments)
    runtime.check("CLI returns the same target and proposed source", cli_plan["containerId"] == CONTAINER_ID
                  and cli_plan["proposedSourceSha256"] == planned["proposedSourceSha256"])
    human = runtime.cli_command(*command, *arguments, json_output=False).stdout
    expected = {"Space": space_id, "Space revision": str(space_revision), "Policy revision": str(policy_revision),
                "Project": project_id, "Service": "app", "Container": CONTAINER_ID, "CPU (cores)": "1",
                "RAM": "1.0 GiB", "RAM + swap": "1.0 GiB", "Source SHA-256": planned["sourceSha256"],
                "Proposed source SHA-256": planned["proposedSourceSha256"]}
    for label, value in expected.items():
        match = re.search(r"^\s*" + re.escape(label) + r"\s+(.+?)\s*$", human, re.MULTILINE)
        runtime.check("human CLI reports " + label, match is not None and match[1] == value)
    expiry = re.search(r"^\s*Expires\s+(\S+)\s*$", human, re.MULTILINE)
    runtime.check("human CLI reports a timezone-aware expiry", expiry is not None
                  and datetime.fromisoformat(expiry[1].replace("Z", "+00:00")).tzinfo is not None)
    runtime.check("human CLI explains preparation without printing Compose", "Preparation only." in human
                  and "no runtime limits were applied or verified" in human
                  and "services:" not in human and "example.invalid/fixture:1" not in human and "\x1b[" not in human)
    help_text = runtime.cli_command(*command[:-1], "--help", json_output=False).stdout
    help_text = " ".join(help_text.split())
    runtime.check("CLI help documents required flags and read-only observation", "plan <space-id>" in help_text
                  and "read-only plan" in help_text and "30 seconds" in help_text
                  and all(flag in help_text for flag in flags) and help_text.count("(required)") >= 3)
    for missing in flags:
        arguments = [item for pair in flags.items() if pair[0] != missing for item in pair]
        result = runtime.cli_command(*command, *arguments, expected_success=False)
        runtime.check("CLI refuses missing " + missing, "required flag" in result.stderr
                      and missing.removeprefix("--") in result.stderr)
    for flag in ("--revision", "--policy-revision"):
        for revision in (0, -1):
            arguments = [item for pair in {**flags, flag: str(revision)}.items() for item in pair]
            result = runtime.cli_command(*command, *arguments, expected_success=False)
            runtime.check(f"CLI refuses {flag} {revision}", "must be positive" in result.stderr)
        arguments = [item for pair in {**flags, flag: str(int(flags[flag]) + 1)}.items() for item in pair]
        result = runtime.cli_command(*command, *arguments, expected_success=False)
        runtime.check("CLI refuses stale " + flag, "failed to plan hosting resource application" in result.stderr)


def canonical_sources(runtime, path, body, source):
    original = source.read_bytes()
    alternate = source.with_name("compose.yml" if source.name != "compose.yml" else "compose.yaml")
    with runtime.fixture.lock:
        labels = runtime.fixture.containers[CONTAINER_ID]["Config"]["Labels"]
        original_config_files = labels["com.docker.compose.project.config_files"]
    source.rename(alternate)
    try:
        with runtime.fixture.lock:
            labels["com.docker.compose.project.config_files"] = str(alternate)
        planned = runtime.request("POST", path, body)
        runtime.check("one alternate canonical Compose filename is accepted", planned["sourceSha256"] == hashlib.sha256(original).hexdigest())
    finally:
        alternate.rename(source)
        with runtime.fixture.lock:
            labels["com.docker.compose.project.config_files"] = original_config_files
    custom = source.with_name("custom.yaml")
    source.rename(custom)
    try:
        with runtime.fixture.lock:
            labels["com.docker.compose.project.config_files"] = str(custom)
        runtime.request("POST", path, body, expected=409)
        runtime.check("a custom-only Compose source is refused without side effects", runtime.state_checks[-1]["unchanged"])
        custom.unlink()
        runtime.request("POST", path, body, expected=409)
        runtime.check("a missing canonical Compose source is refused without side effects", runtime.state_checks[-1]["unchanged"])
    finally:
        custom.unlink(missing_ok=True)
        source.write_bytes(original)
        with runtime.fixture.lock:
            labels["com.docker.compose.project.config_files"] = original_config_files
    alternate.write_bytes(original)
    try:
        runtime.request("POST", path, body, expected=409)
        runtime.check("two canonical Compose sources are refused without side effects", runtime.state_checks[-1]["unchanged"])
    finally:
        alternate.unlink()
    source.write_bytes(original + b"\n#" + b"x" * (1024 * 1024))
    try:
        runtime.request("POST", path, body, expected=409)
        runtime.check("a canonical Compose source above one MiB is refused without side effects", runtime.state_checks[-1]["unchanged"])
    finally:
        source.write_bytes(original)


def fractional_plan(runtime, project_id, policy_revision, layout):
    space = runtime.request("POST", BASE + "/spaces", {"name": "fractional-" + layout + "-space"}, expected=201)
    reserve = {"revision": space["revision"], "policyRevision": policy_revision, "cpuBudget": 0.1, "memoryBudgetMiB": 1024}
    reservation = runtime.request("PUT", BASE + f"/spaces/{space['id']}/reservation", reserve)
    path = BASE + f"/spaces/{space['id']}/application/plan"
    body = {"revision": reservation["spaceRevision"], "policyRevision": policy_revision, "projectId": project_id}
    planned = runtime.request("POST", path, body)
    runtime.check(layout + " limits accept an exactly representable fractional CPU budget", planned["cpuNano"] == 100_000_000)
    assert_proposed_limits(runtime, planned, layout + " fractional proposal retains the exact reserved CPU RAM and swap")
    reservation = runtime.request("PUT", BASE + f"/spaces/{space['id']}/reservation",
                                  {**reserve, "revision": reservation["spaceRevision"], "cpuBudget": 0.100000001})
    runtime.check(layout + " fractional reservation retains its nanocpu precision", reservation["reservation"]["cpuNano"] == 100_000_001)
    rejected = runtime.request("POST", path, {**body, "revision": reservation["spaceRevision"]}, expected=409)
    runtime.check(layout + " limits refuse a CPU budget not exactly representable by Compose without side effects",
                  "cannot be represented exactly by Compose" in json.dumps(rejected) and runtime.state_checks[-1]["unchanged"])
    runtime.request("DELETE", BASE + f"/spaces/{space['id']}/reservation", {"revision": reservation["spaceRevision"]})


def plan(runtime, space_id, space_revision, policy_revision):
    compose = "name: hosting-candidate\nservices:\n  app:\n    image: example.invalid/fixture:1\n    cpus: 0.5\n    mem_limit: 512m\n    memswap_limit: 512m\n"
    created = runtime.create_project("hosting-candidate", compose)
    project = created.get("project", created)
    project_id = project["id"]
    sources = list(runtime.projects.rglob("compose.y*ml")) + list(runtime.projects.rglob("docker-compose.y*ml"))
    if len(sources) != 1:
        raise AssertionError(f"expected one created Compose file, found {sources}")
    source = sources[0]
    with runtime.fixture.lock:
        item = runtime.fixture.containers[CONTAINER_ID]
        item["Name"] = "/hosting-candidate-app-1"
        item["Config"]["Labels"] = {"com.docker.compose.project": "hosting-candidate", "com.docker.compose.service": "app",
                                   "com.docker.compose.container-number": "1", "com.docker.compose.oneoff": "False",
                                   "com.docker.compose.project.working_dir": str(source.parent),
                                   "com.docker.compose.project.config_files": str(source)}
    path = BASE + f"/spaces/{space_id}/application/plan"
    body = {"revision": space_revision, "policyRevision": policy_revision, "projectId": project_id}
    before_ledger, before_files = runtime.ledger(), files_snapshot(runtime.projects)
    before_mutations = copy.deepcopy(runtime.fixture.mutations)
    planned = runtime.request("POST", path, body)
    runtime.check("plan binds the exact project, service and container", planned["projectId"] == project_id
                  and planned["serviceName"] == "app" and planned["containerId"] == CONTAINER_ID)
    runtime.check("plan derives CPU RAM and swap from the admitted reservation", planned["cpuNano"] == CPU
                  and planned["memoryBytes"] == 1024 * MIB and planned["memorySwapBytes"] == 1024 * MIB)
    assert_proposed_limits(runtime, planned, "proposed Compose carries the exact CPU RAM and swap values")
    runtime.check("plan reports source and proposed Compose fingerprints", planned["sourceSha256"] == hashlib.sha256(source.read_bytes()).hexdigest()
                  and planned["proposedSourceSha256"] == hashlib.sha256(planned["composeContent"].encode()).hexdigest())
    lifetime = datetime.fromisoformat(planned["expiresAt"].replace("Z", "+00:00")) - datetime.fromisoformat(planned["plannedAt"].replace("Z", "+00:00"))
    runtime.check("plan expires within thirty seconds", 0 < lifetime.total_seconds() <= 30)
    runtime.check("plan does not claim applied limits", not planned["budgetsEnforced"] and not planned["runtimeChanged"] and not planned["composeChanged"])
    plan_cli(runtime, planned, space_id, project_id, space_revision, policy_revision)
    runtime.request("POST", path, {**body, "revision": space_revision + 1}, expected=409)
    runtime.request("POST", path, {**body, "policyRevision": policy_revision + 1}, expected=409)
    runtime.check("plan and stale requests preserve ledger files and Docker", before_ledger == runtime.ledger()
                  and before_files == files_snapshot(runtime.projects) and before_mutations == runtime.fixture.mutations)
    required = ["projects:read", "containers:read", "environment-settings:read"]
    for missing in required:
        key = runtime.request("POST", "/api/apikeys", {"name": "plan-without-" + missing.replace(":", "-"),
                              "permissions": [{"permission": permission, "environmentId": "0"}
                                              for permission in required if permission != missing]})
        status, _ = runtime.api("POST", path, body, api_key=key["key"])
        runtime.check("plan requires " + missing, status == 403)
    key = runtime.request("POST", "/api/apikeys", {"name": "plan-read-only",
                          "permissions": [{"permission": permission, "environmentId": "0"}
                                          for permission in required]})
    status, _ = runtime.api("POST", path, body, api_key=key["key"])
    runtime.check("environment-scoped read permissions suffice for a plan", status == 200)
    status, _ = runtime.api("POST", path, body, api_key="")
    runtime.check("anonymous application planning is refused", status == 401)
    runtime.check("permission checks preserve ledger files and Docker", before_ledger == runtime.ledger()
                  and before_files == files_snapshot(runtime.projects) and before_mutations == runtime.fixture.mutations)
    with runtime.fixture.lock:
        source_labels = copy.deepcopy(runtime.fixture.containers[CONTAINER_ID]["Config"]["Labels"])
    for label, updates in [
        ("missing working directory", {"com.docker.compose.project.working_dir": ""}),
        ("different working directory", {"com.docker.compose.project.working_dir": str(source.parent / "other")}),
        ("different Compose file", {"com.docker.compose.project.config_files": str(source.parent / "other.yaml")}),
        ("multiple Compose source files", {"com.docker.compose.project.config_files": str(source) + "," + str(source.parent / "other.yaml")}),
        ("relative Compose source path", {"com.docker.compose.project.config_files": source.name}),
    ]:
        with runtime.fixture.lock:
            runtime.fixture.containers[CONTAINER_ID]["Config"]["Labels"] = {**source_labels, **updates}
        try:
            runtime.request("POST", path, body, expected=409)
            runtime.check("plan refuses " + label + " without side effects", before_ledger == runtime.ledger()
                          and before_files == files_snapshot(runtime.projects) and before_mutations == runtime.fixture.mutations)
        finally:
            with runtime.fixture.lock:
                runtime.fixture.containers[CONTAINER_ID]["Config"]["Labels"] = copy.deepcopy(source_labels)
    with runtime.fixture.lock:
        runtime.fixture.info["SwapLimit"] = False
    runtime.request("POST", path, body, expected=409)
    with runtime.fixture.lock:
        runtime.fixture.info["SwapLimit"] = True
    runtime.check("plan rejects an engine without announced swap support", before_ledger == runtime.ledger()
                  and before_mutations == runtime.fixture.mutations)
    canonical_sources(runtime, path, body, source)
    original = source.read_bytes()
    source.write_text("name: hosting-candidate\nservices:\n  app:\n    image: example.invalid/fixture:1\n    memswap_limit: 512m\n    deploy:\n      resources:\n        limits:\n          cpus: '0.5'\n          memory: 512m\n")
    try:
        nested_files = files_snapshot(runtime.projects)
        nested_plan = runtime.request("POST", path, body)
        assert_proposed_limits(runtime, nested_plan, "existing deploy resource limits receive the exact proposed values")
        runtime.check("nested limits remain a read-only proposal", nested_files == files_snapshot(runtime.projects)
                      and before_ledger == runtime.ledger() and before_mutations == runtime.fixture.mutations)
    finally:
        source.write_bytes(original)
    for label, replacement in [
        ("multiple services", compose + "  worker:\n    image: example.invalid/fixture:1\n"),
        ("multiple replicas", compose + "    deploy:\n      replicas: 2\n"),
        ("source build", compose + "    build: .\n"),
        ("environment interpolation", compose.replace("example.invalid/fixture:1", "${IMAGE}")),
        ("memory reservations above the plan", compose + "    mem_reservation: 2048m\n"),
        ("CPU reservations above the plan", compose + "    deploy:\n      resources:\n        reservations:\n          cpus: '2'\n"),
    ]:
        source.write_text(replacement)
        changed_files = files_snapshot(runtime.projects)
        try:
            runtime.request("POST", path, body, expected=409)
            runtime.check("plan rejects " + label + " without side effects", before_ledger == runtime.ledger()
                          and changed_files == files_snapshot(runtime.projects) and before_mutations == runtime.fixture.mutations)
        finally:
            source.write_bytes(original)
    label_file = source.parent / "labels.env"
    label_file.write_text("fixture=present\n")
    source.write_text(compose + "    label_file: labels.env\n")
    try:
        changed_files = files_snapshot(runtime.projects)
        runtime.request("POST", path, body, expected=409)
        runtime.check("plan refuses labels loaded from a second file", before_ledger == runtime.ledger()
                      and changed_files == files_snapshot(runtime.projects) and before_mutations == runtime.fixture.mutations)
    finally:
        source.write_bytes(original)
        label_file.unlink()
    with runtime.fixture.lock:
        duplicate = copy.deepcopy(runtime.fixture.containers[CONTAINER_ID])
        duplicate["Id"] = "c" * 64
        duplicate["Name"] = "/hosting-candidate-app-2"
        duplicate["Config"]["Labels"]["com.docker.compose.container-number"] = "2"
        runtime.fixture.containers[duplicate["Id"]] = duplicate
    try:
        runtime.request("POST", path, body, expected=409)
        runtime.check("plan refuses two runtime replicas even with a single-service source", before_ledger == runtime.ledger()
                      and before_mutations == runtime.fixture.mutations)
    finally:
        with runtime.fixture.lock:
            runtime.fixture.containers.pop(duplicate["Id"])
    runtime.fixture.limits(8 * CPU, 512 * MIB)
    runtime.request("POST", path, body, expected=409)
    runtime.check("plan applies the same Sans limite admission rule", before_ledger == runtime.ledger()
                  and before_mutations == runtime.fixture.mutations)
    runtime.fixture.limits()
    with runtime.fixture.lock:
        original_engine = runtime.fixture.info["ID"]
        runtime.fixture.info["ID"] = "different-integration-engine"
    try:
        runtime.request("POST", path, body, expected=409)
        runtime.check("plan refuses a different engine without releasing capacity", before_ledger == runtime.ledger()
                      and before_mutations == runtime.fixture.mutations)
    finally:
        with runtime.fixture.lock:
            runtime.fixture.info["ID"] = original_engine
    released = runtime.request("DELETE", BASE + f"/spaces/{space_id}/reservation", {"revision": space_revision})
    released_ledger, released_files = runtime.ledger(), files_snapshot(runtime.projects)
    runtime.request("POST", path, {**body, "revision": released["spaceRevision"]}, expected=409)
    runtime.check("requested budgets alone cannot produce a plan after reservation release", released["reservation"] is None
                  and released_ledger == runtime.ledger() and released_files == files_snapshot(runtime.projects)
                  and before_mutations == runtime.fixture.mutations)
    fractional_plan(runtime, project_id, policy_revision, "direct")
    source.write_text("name: hosting-candidate\nservices:\n  app:\n    image: example.invalid/fixture:1\n    memswap_limit: 512m\n    deploy:\n      resources:\n        limits:\n          cpus: '0.5'\n          memory: 512m\n")
    try:
        fractional_plan(runtime, project_id, policy_revision, "deploy")
    finally:
        source.write_bytes(original)
    return project_id


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manager", required=True, type=Path)
    parser.add_argument("--cli", required=True, type=Path)
    parser.add_argument("--evidence-dir", required=True, type=Path, help="New directory outside the source checkout; existing directories are refused")
    parser.add_argument("--source-dir", type=Path, default=Path(__file__).resolve().parents[2], help="Clean checkout used to build both binaries")
    parser.add_argument("--source-revision", required=True, help="Full Git commit shared by the clean checkout and both binaries")
    parser.add_argument("--admission-only", action="store_true", help="Run only the admission and ordinary resources checks")
    parser.add_argument("--postgres-bin", type=Path, help="Use these PostgreSQL binaries to start a fresh private cluster")
    parser.add_argument("--postgres-share", type=Path, help="PostgreSQL shared data directory required with --postgres-bin")
    args = parser.parse_args()
    if bool(args.postgres_bin) != bool(args.postgres_share):
        parser.error("--postgres-bin and --postgres-share must be supplied together")
    if not re.fullmatch(r"(?:[0-9a-f]{40}|[0-9a-f]{64})", args.source_revision):
        parser.error("--source-revision must be a full Git commit hash")
    if args.source_dir.resolve() != Path(__file__).resolve().parents[2]:
        parser.error("--source-dir must be the checkout containing this fixture script")
    if args.evidence_dir.resolve().is_relative_to(args.source_dir.resolve()):
        parser.error("--evidence-dir must be outside the source checkout")
    runtime = Runtime(args.manager, args.cli, args.evidence_dir, args.source_dir, args.source_revision)
    success = False
    failure = None

    def interrupted(signum, _frame):
        raise KeyboardInterrupt(f"signal {signum}")

    previous_sigterm = signal.signal(signal.SIGTERM, interrupted)
    try:
        runtime.prepare()
        if args.postgres_bin:
            runtime.enable_postgres(args.postgres_bin, args.postgres_share)
        runtime.start()
        identity = admission(runtime)
        unlimited_ordinary(runtime)
        busy_container(runtime)
        if not args.admission_only:
            groups(runtime, plan(runtime, *identity))
        runtime.check("Docker fixture received no unsupported operation", not runtime.fixture.unhandled)
        success = True
    except BaseException as error:
        failure = runtime.redact(f"{type(error).__name__}: {error}")
    finally:
        cleanup_errors = runtime.close()
        success = success and not cleanup_errors
        signal.signal(signal.SIGTERM, previous_sigterm)
        if runtime.root_owned:
            try:
                (runtime.root / "result.json").write_text(json.dumps({"success": success, "assertions": len(runtime.checks),
                                                                     "failure": failure, "cleanup_errors": cleanup_errors}, indent=2) + "\n")
            except OSError as error:
                success = False
                failure = runtime.redact(f"could not save qualification result: {error}")
    if success:
        print(f"PASS {len(runtime.checks)} assertions; cleanup and commit provenance verified", flush=True)
        return 0
    print("FAIL " + (failure or "; ".join(cleanup_errors)), file=sys.stderr, flush=True)
    return 1


if __name__ == "__main__":
    sys.exit(main())
