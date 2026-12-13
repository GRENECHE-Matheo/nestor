"""Qualify durable Hosting preparation with real API/CLI and simulated Docker."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import copy
from datetime import datetime
import hashlib
import json
from pathlib import Path
import re
import secrets
import signal
import sys
import threading
import uuid

from runtime import CONTAINER_ID, CPU, MIB, Runtime, files_snapshot


BASE = "/api/agents/0/projects/hosting"
READ_PERMISSIONS = ("projects:read", "containers:read", "environment-settings:read")
ALL_PERMISSIONS = (*READ_PERMISSIONS, "projects:update")
FALSE_FLAGS = ("budgetsEnforced", "runtimeChanged", "composeChanged")


def unchanged_request(runtime, label, method, path, body=None, expected=200, **authentication):
    before = runtime.state_snapshot()
    status, response = runtime.api(method, path, body, **authentication)
    runtime.record_read_only(label, before)
    expected_codes = (expected,) if isinstance(expected, int) else expected
    runtime.check(label, status in expected_codes)
    return response.get("data", response) if isinstance(response, dict) else response


def setup(runtime):
    policy_body = {"revision": 1, "cpuCapacity": 8, "memoryCapacityMiB": 16384,
                   "hostCpuReserve": 1, "hostMemoryReserveMiB": 1024,
                   "externalCpuReserve": 2, "externalMemoryReserveMiB": 2048}
    policy = runtime.request("PUT", BASE + "/capacity", policy_body)
    policy_body["revision"] = policy["revision"]
    space = runtime.request("POST", BASE + "/spaces", {"name": "journal-space"}, expected=201)
    reservation = runtime.request("PUT", BASE + f"/spaces/{space['id']}/reservation",
                                  {"revision": space["revision"], "policyRevision": policy["revision"],
                                   "cpuBudget": 1, "memoryBudgetMiB": 1024})
    compose = "name: journal-candidate\nservices:\n  app:\n    image: example.invalid/fixture:1\n    cpus: 0.5\n    mem_limit: 512m\n    memswap_limit: 512m\n"
    created = runtime.create_project("journal-candidate", compose)
    project = created.get("project", created)
    sources = list(runtime.projects.rglob("compose.y*ml")) + list(runtime.projects.rglob("docker-compose.y*ml"))
    if len(sources) != 1:
        raise AssertionError(f"expected one created Compose source, found {sources}")
    source = sources[0]
    with runtime.fixture.lock:
        item = runtime.fixture.containers[CONTAINER_ID]
        item["Name"] = "/journal-candidate-app-1"
        item["Config"]["Labels"] = {"com.docker.compose.project": "journal-candidate", "com.docker.compose.service": "app",
                                   "com.docker.compose.container-number": "1", "com.docker.compose.oneoff": "False",
                                   "com.docker.compose.config-hash": "initial-fixture-config",
                                   "com.docker.compose.project.working_dir": str(source.parent),
                                   "com.docker.compose.project.config_files": str(source)}
    request = {"operationId": str(uuid.uuid4()), "projectId": project["id"],
               "revision": reservation["spaceRevision"], "policyRevision": policy["revision"]}
    return space["id"], source, request, policy_body


def assert_matching(runtime, path, application, label):
    checked = runtime.request("POST", path + "/check")
    runtime.check(label, checked["matches"] and checked["application"] == application
                  and all(checked[flag] is False and checked["application"][flag] is False for flag in FALSE_FLAGS))
    start = datetime.fromisoformat(checked["checkedAt"].replace("Z", "+00:00"))
    end = datetime.fromisoformat(checked["expiresAt"].replace("Z", "+00:00"))
    runtime.check(label + " has a bounded timezone-aware observation", start.tzinfo is not None and end.tzinfo is not None
                  and 0 < (end - start).total_seconds() <= 30)


def permissions(runtime, space_id, path, request):
    prepare_path = BASE + f"/spaces/{space_id}/application/prepare"
    operations = (("prepare", "POST", prepare_path, request), ("get", "GET", path, None),
                  ("check", "POST", path + "/check", None),
                  ("list", "GET", BASE + f"/spaces/{space_id}/application/operations", None),
                  ("cancel", "POST", path + "/cancel", {"revision": 1}))
    for missing in ALL_PERMISSIONS:
        # projects:update expands to projects:read; leave both out when testing the read prerequisite.
        granted = [permission for permission in ALL_PERMISSIONS if permission != missing
                   and not (missing == "projects:read" and permission == "projects:update")]
        key = runtime.request("POST", "/api/apikeys", {"name": "journal-without-" + missing.replace(":", "-"),
                              "permissions": [{"permission": permission, "environmentId": "0"} for permission in granted]})
        for action, method, endpoint, body in operations:
            if missing == "projects:update" and action in {"get", "check", "list"}:
                continue
            unchanged_request(runtime, action + " requires environment " + missing, method, endpoint, body,
                              expected=403, api_key=key["key"])
    key = runtime.request("POST", "/api/apikeys", {"name": "journal-read-only",
                          "permissions": [{"permission": permission, "environmentId": "0"} for permission in READ_PERMISSIONS]})
    for action, method, endpoint, body in operations:
        unchanged_request(runtime, "anonymous journal " + action + " is refused", method, endpoint, body, expected=401, api_key="")
        if action in {"get", "check", "list"}:
            unchanged_request(runtime, "environment read grants permit journal " + action, method, endpoint, body, api_key=key["key"])

    password = "Aa9!" + secrets.token_urlsafe(32)
    runtime.secrets.append(password)
    user = runtime.request("POST", "/api/users", {"username": "journal-project-reader", "password": password})
    role = runtime.request("POST", "/api/roles", {"name": "Journal fixture role", "permissions": list(ALL_PERMISSIONS)})
    assignment = {"roleId": role["id"], "environmentId": "0", "resourceType": "project", "resourceId": request["projectId"]}
    runtime.request("PUT", f"/api/users/{user['id']}/roles", {"assignments": [assignment]})
    status, response = runtime.api("POST", "/api/auth/login", {"username": user["username"], "password": password, "rememberMe": False}, api_key="")
    if status != 200 or not response.get("data", {}).get("token"):
        raise AssertionError("could not authenticate the private project-scoped fixture user")
    login = response["data"]
    runtime.secrets.extend(value for value in (login["token"], login.get("refreshToken")) if value)
    scoped = login["user"].get("resourcePermissionsByEnv", {}).get("0", [])
    runtime.check("normal login resolves project-only fixture grants", not login["user"]["isGlobalAdmin"]
                  and any(grant["type"] == "project" and grant["id"] == request["projectId"]
                          and set(ALL_PERMISSIONS).issubset(grant["permissions"]) for grant in scoped))
    for action, method, endpoint, body in operations:
        unchanged_request(runtime, "project-only grants cannot " + action + " an environment journal", method, endpoint, body,
                          expected=403, bearer=login["token"])
    runtime.request("PUT", f"/api/users/{user['id']}/roles",
                    {"assignments": [{"roleId": role["id"], "environmentId": "0"}]})
    for action, method, endpoint, body in operations[:-1]:
        unchanged_request(runtime, "the same session with environment grants can " + action, method, endpoint, body, bearer=login["token"])


def cli(runtime, space_id, request, application):
    command = ("projects", "spaces", "application")
    flags = {"--operation": request["operationId"], "--project": request["projectId"],
             "--revision": str(request["revision"]), "--policy-revision": str(request["policyRevision"])}
    arguments = [item for pair in flags.items() for item in pair]
    before = runtime.state_snapshot()
    prepared = runtime.cli(*command, "prepare", space_id, *arguments)
    runtime.record_read_only("CLI identical preparation retry", before)
    runtime.check("CLI preparation retry returns the saved entry", prepared == application)
    received = runtime.cli(*command, "get", space_id, application["id"])
    runtime.check("CLI reads the exact durable entry", received == application)
    listed = runtime.cli(*command, "list", space_id)
    runtime.check("CLI lists the prepared operation with pagination", listed["success"] and listed["data"] == [application]
                  and listed["pagination"]["totalItems"] == 1)
    checked = runtime.cli(*command, "check", space_id, application["id"])
    runtime.check("CLI fresh check reports matching references without enforcement", checked["matches"]
                  and checked["application"] == application and all(checked[flag] is False for flag in FALSE_FLAGS))
    human = runtime.cli_command(*command, "get", space_id, application["id"], json_output=False).stdout
    expected = {"Operation": application["id"], "State": "prepared", "Journal revision": "1",
                "Recorded space revision": str(application["spaceRevision"]), "Project": request["projectId"],
                "Container": CONTAINER_ID, "Source SHA-256": application["sourceSha256"]}
    for label, value in expected.items():
        match = re.search(r"^\s*" + re.escape(label) + r"\s+(.+?)\s*$", human, re.MULTILINE)
        runtime.check("human journal CLI reports " + label, match is not None and match[1] == value)
    runtime.check("human journal CLI clearly limits its guarantee", "Journal only." in human
                  and "No runtime limits were applied or verified" in human and "services:" not in human and "\x1b[" not in human)
    for action in ("prepare", "list", "get", "check", "cancel"):
        help_text = " ".join(runtime.cli_command(*command, action, "--help", json_output=False).stdout.split())
        runtime.check("CLI documents journal " + action, action + " <space-id>" in help_text)
    for missing in flags:
        partial = [item for pair in flags.items() if pair[0] != missing for item in pair]
        result = runtime.cli_command(*command, "prepare", space_id, *partial, expected_success=False)
        runtime.check("CLI prepare requires " + missing, "required flag" in result.stderr and missing.removeprefix("--") in result.stderr)
    for flag in ("--revision", "--policy-revision"):
        for value in ("0", "-1"):
            invalid = [item for pair in {**flags, flag: value}.items() for item in pair]
            result = runtime.cli_command(*command, "prepare", space_id, *invalid, expected_success=False)
            runtime.check("CLI prepare rejects " + flag + " " + value, "must be positive" in result.stderr)
    for value in (None, "0", "-1"):
        arguments = [] if value is None else ["--revision", value]
        result = runtime.cli_command(*command, "cancel", space_id, application["id"], *arguments, expected_success=False)
        runtime.check("CLI cancel rejects a missing or nonpositive journal revision " + str(value),
                      "required flag" in result.stderr if value is None else "must be positive" in result.stderr)
    for arguments in (("--limit", "101"), ("--start", "-1"), ("--all", "--limit", "1"), ("--all", "--start", "1")):
        result = runtime.cli_command(*command, "list", space_id, *arguments, expected_success=False)
        runtime.check("CLI list refuses invalid pagination " + " ".join(arguments), "must be" in result.stderr or "cannot be combined" in result.stderr)
    runtime.record_read_only("CLI validation and reads preserve Hosting state", before)


def holds(runtime, space_id, request, application, policy_body):
    space_path = BASE + f"/spaces/{space_id}"
    revision = application["spaceRevision"]
    operations = (
        ("space metadata", "PATCH", space_path, {"revision": revision, "description": "cannot change a held space"}),
        ("reservation resize", "PUT", space_path + "/reservation", {"revision": revision, "policyRevision": request["policyRevision"],
                                                                  "cpuBudget": 1.5, "memoryBudgetMiB": 1024}),
        ("reservation release", "DELETE", space_path + "/reservation", {"revision": revision}),
        ("space archive", "POST", space_path + "/archive", {"revision": revision}),
        ("space deletion", "DELETE", space_path, {"revision": revision}),
        ("capacity reconfiguration", "PUT", BASE + "/capacity", policy_body),
    )
    for label, method, path, body in operations:
        unchanged_request(runtime, "prepared journal holds " + label, method, path, body, expected=409)
    other = runtime.request("POST", BASE + "/spaces", {"name": "journal-other-space"}, expected=201)
    unchanged_request(runtime, "prepared project cannot be attached to another space", "PUT",
                      BASE + f"/spaces/{other['id']}/projects/{request['projectId']}", {"revision": other["revision"]}, expected=409)
    reserved = runtime.request("PUT", BASE + f"/spaces/{other['id']}/reservation",
                               {"revision": other["revision"], "policyRevision": request["policyRevision"],
                                "cpuBudget": 0.5, "memoryBudgetMiB": 512})
    runtime.check("unrelated spaces can still reserve admitted capacity", reserved["reservation"]["cpuNano"] == CPU // 2
                  and reserved["reservation"]["memoryBytes"] == 512 * MIB)
    unchanged_request(runtime, "a project cannot have two prepared operations across spaces", "POST",
                      BASE + f"/spaces/{other['id']}/application/prepare",
                      {**request, "operationId": str(uuid.uuid4()), "revision": reserved["spaceRevision"]}, expected=409)
    runtime.request("DELETE", BASE + f"/spaces/{other['id']}/reservation", {"revision": reserved["spaceRevision"]})


def drift(runtime, source, prepare_path, path, request, application):
    original = source.read_bytes()
    source.write_bytes(original + b"\n# fixture source drift\n")
    try:
        unchanged_request(runtime, "fresh check refuses modified source", "POST", path + "/check", expected=409)
        saved = unchanged_request(runtime, "saved GET remains available during source drift", "GET", path)
        runtime.check("GET during drift returns history without claiming a fresh match", saved == application)
    finally:
        source.write_bytes(original)
    renamed = source.with_name("compose.yml" if source.name != "compose.yml" else "compose.yaml")
    source.rename(renamed)
    with runtime.fixture.lock:
        original_item = copy.deepcopy(runtime.fixture.containers[CONTAINER_ID])
        runtime.fixture.containers[CONTAINER_ID]["Config"]["Labels"]["com.docker.compose.project.config_files"] = str(renamed)
    try:
        unchanged_request(runtime, "fresh check refuses a changed canonical source path", "POST", path + "/check", expected=409)
    finally:
        renamed.rename(source)
        with runtime.fixture.lock:
            runtime.fixture.containers[CONTAINER_ID] = copy.deepcopy(original_item)
    cases = (
        ("bounded CPU", ("HostConfig", "NanoCpus"), CPU // 4),
        ("bounded RAM", ("HostConfig", "Memory"), 256 * MIB),
        ("raw swap", ("HostConfig", "MemorySwap"), 1024 * MIB),
        ("Compose configuration hash", ("Config", "Labels", "com.docker.compose.config-hash"), "changed-fixture-config"),
        ("image identity", ("Image",), "sha256:" + "c" * 64),
        ("image reference", ("Config", "Image"), "example.invalid/fixture:2"),
    )
    for label, fields, value in cases:
        with runtime.fixture.lock:
            target = runtime.fixture.containers[CONTAINER_ID]
            for field in fields[:-1]:
                target = target[field]
            target[fields[-1]] = value
        try:
            unchanged_request(runtime, "fresh check refuses " + label + " drift", "POST", path + "/check", expected=409)
        finally:
            with runtime.fixture.lock:
                runtime.fixture.containers[CONTAINER_ID] = copy.deepcopy(original_item)
    with runtime.fixture.lock:
        original_engine = runtime.fixture.info["ID"]
        runtime.fixture.info["ID"] = "different-journal-fixture-engine"
    hidden = source.with_name("fixture-hidden-source")
    source.rename(hidden)
    try:
        unchanged_request(runtime, "fresh check refuses a changed engine and missing source", "POST", path + "/check", expected=409)
        duplicate = unchanged_request(runtime, "identical prepare retry is readable without its original source or engine", "POST", prepare_path, request)
        runtime.check("replay returns immutable saved preparation during drift", duplicate == application)
    finally:
        hidden.rename(source)
        with runtime.fixture.lock:
            runtime.fixture.info["ID"] = original_engine
    assert_matching(runtime, path, application, "restored references match the original prepared operation")


def journal(runtime):
    space_id, source, request, policy_body = setup(runtime)
    prepare_path = BASE + f"/spaces/{space_id}/application/prepare"
    list_path = BASE + f"/spaces/{space_id}/application/operations"
    for action in ("plan", "prepare"):
        unchanged_request(runtime, "GET cannot invoke application " + action, "GET",
                          BASE + f"/spaces/{space_id}/application/{action}", expected=(404, 405))
    for query in ("?limit=101", "?limit=0", "?start=-1"):
        unchanged_request(runtime, "API journal list rejects invalid pagination " + query, "GET", list_path + query, expected=(400, 422))
    for label, updates in (
        ("nil operation UUID", {"operationId": "00000000-0000-0000-0000-000000000000"}),
        ("uppercase operation UUID", {"operationId": "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"}),
        ("space-padded project ID", {"projectId": " " + request["projectId"]}),
        ("nonpositive space revision", {"revision": 0}),
        ("nonpositive policy revision", {"policyRevision": -1}),
    ):
        unchanged_request(runtime, "preparation rejects " + label, "POST", prepare_path, {**request, **updates}, expected=(400, 422))
    plan_body = {key: value for key, value in request.items() if key != "operationId"}
    planned = runtime.request("POST", BASE + f"/spaces/{space_id}/application/plan", plan_body)
    before, initial_files = runtime.ledger(), files_snapshot(runtime.projects)
    application = runtime.request("POST", prepare_path, request)
    path = BASE + f"/spaces/{space_id}/application/operations/{application['id']}"
    runtime.check("preparation persists the requested operation and exact revisions", application["id"] == request["operationId"]
                  and application["state"] == "prepared" and application["revision"] == 1 and application["cancelledAt"] is None
                  and application["requestedSpaceRevision"] == request["revision"] and application["spaceRevision"] == request["revision"] + 1)
    references = ("projectId", "projectName", "composeProject", "serviceName", "composeFile", "containerId", "containerFingerprint",
                  "engineFingerprint", "sourceSha256", "proposedSourceSha256", "policyRevision", "cpuNano", "memoryBytes", "memorySwapBytes")
    runtime.check("journal binds the same exact source target and reserved budget as the plan", all(application[key] == planned[key] for key in references)
                  and application["sourceSha256"] == hashlib.sha256(source.read_bytes()).hexdigest()
                  and application["cpuNano"] == CPU and application["memoryBytes"] == application["memorySwapBytes"] == 1024 * MIB)
    runtime.check("journal exposes no Compose content and no runtime guarantee", "composeContent" not in application
                  and all(application[flag] is False for flag in FALSE_FLAGS))
    after = runtime.ledger()
    runtime.check("preparation adds one journal row without changing reservations or membership", len(after["hosting_applications"]) == 1
                  and all(before[table] == after[table] for table in ("hosting_capacity", "hosting_reservations", "hosting_space_projects")))
    runtime.check("preparation leaves project files and Docker unchanged", initial_files == files_snapshot(runtime.projects) and not runtime.fixture.mutations)
    migration_down(runtime, prepared=True)
    assert_matching(runtime, path, application, "fresh check matches the saved preparation")
    duplicate = unchanged_request(runtime, "identical preparation is idempotent", "POST", prepare_path, request)
    runtime.check("identical preparation returns the exact saved entry", duplicate == application)
    for field, value in (("revision", request["revision"] + 1), ("policyRevision", request["policyRevision"] + 1), ("projectId", "different-project")):
        unchanged_request(runtime, "operation ID reuse rejects changed " + field, "POST", prepare_path, {**request, field: value}, expected=409)
    unchanged_request(runtime, "another operation cannot replace the active preparation", "POST", prepare_path,
                      {**request, "operationId": str(uuid.uuid4()), "revision": application["spaceRevision"]}, expected=409)
    before_parallel = runtime.state_snapshot()
    barrier = threading.Barrier(4)

    def replay(_):
        barrier.wait(timeout=10)
        return runtime.api("POST", prepare_path, request)

    with ThreadPoolExecutor(max_workers=4) as executor:
        results = list(executor.map(replay, range(4)))
    runtime.record_read_only("four concurrent identical preparation retries", before_parallel)
    runtime.check("concurrent identical retries return one saved operation", all(status == 200 and result["data"] == application for status, result in results))
    permissions(runtime, space_id, path, request)
    cli(runtime, space_id, request, application)
    holds(runtime, space_id, request, application, policy_body)
    drift(runtime, source, prepare_path, path, request, application)
    before_restart = runtime.state_snapshot()
    first_pid = runtime.process.pid
    runtime.stop(abruptly=True)
    runtime.check("fixture kills only its owned manager after a committed preparation", runtime.process.returncode == -signal.SIGKILL)
    runtime.start()
    runtime.check("manager restarts against the same private state", runtime.process.pid != first_pid)
    discovered = runtime.cli("projects", "spaces", "application", "list", space_id)["data"]
    runtime.check("journal list recovers the operation UUID after restart", len(discovered) == 1 and discovered[0]["id"] == application["id"])
    path = list_path + "/" + discovered[0]["id"]
    recovered = unchanged_request(runtime, "prepared journal survives a manager restart", "GET", path)
    replayed = unchanged_request(runtime, "same request after restart returns the committed journal", "POST", prepare_path, request)
    runtime.record_read_only("restart and retry retain Hosting state", before_restart)
    runtime.check("restart preserves the exact prepared operation", recovered == application and replayed == application)
    assert_matching(runtime, path, application, "fresh check works after restart")
    unchanged_request(runtime, "cancel rejects a space revision used as a journal revision", "POST", path + "/cancel",
                      {"revision": application["spaceRevision"]}, expected=409)
    hidden = source.with_name("fixture-hidden-source")
    source.rename(hidden)
    with runtime.fixture.lock:
        original_engine = runtime.fixture.info["ID"]
        runtime.fixture.info["ID"] = "different-engine-during-cancellation"
    before_cancel, files_before_cancel = runtime.ledger(), files_snapshot(runtime.projects)
    try:
        cancelled = runtime.cli("projects", "spaces", "application", "cancel", space_id, application["id"], "--revision", "1")
        runtime.check("cancellation works without the recorded source or engine", files_before_cancel == files_snapshot(runtime.projects)
                      and not runtime.fixture.mutations)
    finally:
        hidden.rename(source)
        with runtime.fixture.lock:
            runtime.fixture.info["ID"] = original_engine
    runtime.check("CLI cancellation changes only journal and space revisions", cancelled["state"] == "cancelled" and cancelled["revision"] == 2
                  and cancelled["spaceRevision"] == application["spaceRevision"] + 1 and cancelled["cancelledAt"] is not None
                  and all(cancelled[flag] is False for flag in FALSE_FLAGS))
    after_cancel = runtime.ledger()
    runtime.check("cancellation preserves reserved capacity and Docker", all(before_cancel[table] == after_cancel[table]
                  for table in ("hosting_capacity", "hosting_reservations", "hosting_space_projects"))
                  and not runtime.fixture.mutations)
    repeated = unchanged_request(runtime, "cancellation retries with the original journal revision", "POST", path + "/cancel", {"revision": 1})
    runtime.check("cancellation retry returns the same saved result", repeated == cancelled)
    unchanged_request(runtime, "a cancelled preparation cannot pass a fresh check", "POST", path + "/check", expected=409)
    old_retry = unchanged_request(runtime, "old prepare retry cannot resurrect a cancelled operation", "POST", prepare_path, request)
    runtime.check("old prepare retry returns cancelled history", old_retry == cancelled)
    unchanged_request(runtime, "new operation cannot use a stale space revision after cancellation", "POST", prepare_path,
                      {**request, "operationId": str(uuid.uuid4())}, expected=409)
    race(runtime, space_id, request, cancelled["spaceRevision"])
    revision_boundary(runtime, space_id, request)
    migration_down(runtime, prepared=False)
    current = runtime.request("GET", BASE + f"/spaces/{space_id}")
    runtime.request("DELETE", BASE + f"/spaces/{space_id}", {"revision": current["revision"]})
    history = unchanged_request(runtime, "cancelled history remains readable after space deletion", "GET", path)
    runtime.check("space deletion preserves the cancelled journal", history == cancelled)
    history_pages(runtime, space_id, application["id"])
    # Private fixture deletion qualifies journal independence from the project row, not the project deletion API.
    placeholder = "%s" if runtime.pg_url else "?"
    with runtime.database() as connection:
        connection.execute("DELETE FROM projects WHERE id = " + placeholder, (request["projectId"],))
    history = unchanged_request(runtime, "cancelled history remains readable after private project-row deletion", "GET", path)
    runtime.check("project-row deletion preserves the cancelled journal", history == cancelled)
    old_retry = unchanged_request(runtime, "old preparation retry remains stable after its project and space disappear", "POST", prepare_path, request)
    runtime.check("deleted owners do not resurrect cancelled history", old_retry == cancelled)
    runtime.check("journal qualification performs no Docker mutations", not runtime.fixture.mutations)


def history_pages(runtime, space_id, first_operation):
    path = BASE + f"/spaces/{space_id}/application/operations"
    identifiers = []
    for start in range(3):
        status, page = runtime.api("GET", path + f"?limit=1&start={start}")
        runtime.check("cancelled journal history page " + str(start + 1) + " remains readable after space deletion", status == 200
                      and page["success"] and len(page["data"]) == 1 and page["data"][0]["state"] == "cancelled"
                      and page["pagination"]["totalItems"] == 3 and page["pagination"]["hasNextPage"] == (start < 2))
        identifiers.append(page["data"][0]["id"])
    runtime.check("history pagination has no duplicate or missing operation", len(set(identifiers)) == 3 and first_operation in identifiers)
    all_history = runtime.cli("projects", "spaces", "application", "list", space_id, "--all")
    runtime.check("CLI all-history output retains cancelled operations after space deletion", all_history["success"]
                  and {item["id"] for item in all_history["data"]} == set(identifiers)
                  and all_history["pagination"]["totalItems"] == 3 and not all_history["pagination"]["hasNextPage"])


def race(runtime, space_id, request, revision):
    prepare_path = BASE + f"/spaces/{space_id}/application/prepare"
    requests = [{**request, "operationId": str(uuid.uuid4()), "revision": revision} for _ in range(2)]
    before, files_before = runtime.ledger(), files_snapshot(runtime.projects)
    barrier = threading.Barrier(2)

    def prepare(body):
        barrier.wait(timeout=10)
        return runtime.api("POST", prepare_path, body)

    with ThreadPoolExecutor(max_workers=2) as executor:
        results = list(executor.map(prepare, requests))
    runtime.check("concurrent distinct preparations admit exactly one operation", sorted(status for status, _ in results) == [200, 409])
    winner = next(response["data"] for status, response in results if status == 200)
    after = runtime.ledger()
    runtime.check("concurrent preparation creates one row and preserves reservation accounting", len(after["hosting_applications"]) == len(before["hosting_applications"]) + 1
                  and all(before[table] == after[table] for table in ("hosting_capacity", "hosting_reservations", "hosting_space_projects"))
                  and files_before == files_snapshot(runtime.projects) and not runtime.fixture.mutations)
    path = BASE + f"/spaces/{space_id}/application/operations/{winner['id']}"
    runtime.request("POST", path + "/cancel", {"revision": winner["revision"]})


def revision_boundary(runtime, space_id, request):
    maximum = 2 ** 63 - 1
    placeholder = "%s" if runtime.pg_url else "?"
    prepare_path = BASE + f"/spaces/{space_id}/application/prepare"
    # Seed a boundary revision only in the private fixture; public APIs still perform both transitions.
    with runtime.database() as connection:
        connection.execute("UPDATE hosting_spaces SET revision = " + placeholder + " WHERE id = " + placeholder, (maximum - 1, space_id))
    unchanged_request(runtime, "preparation refuses a revision with no room for cancellation", "POST", prepare_path,
                      {**request, "operationId": str(uuid.uuid4()), "revision": maximum - 1}, expected=409)
    with runtime.database() as connection:
        connection.execute("UPDATE hosting_spaces SET revision = " + placeholder + " WHERE id = " + placeholder, (maximum - 2, space_id))
    prepared = runtime.request("POST", prepare_path, {**request, "operationId": str(uuid.uuid4()), "revision": maximum - 2})
    runtime.check("preparation accepts the last safely cancellable space revision", prepared["requestedSpaceRevision"] == maximum - 2
                  and prepared["spaceRevision"] == maximum - 1 and prepared["revision"] == 1)
    path = BASE + f"/spaces/{space_id}/application/operations/{prepared['id']}"
    before = runtime.ledger()
    cancelled = runtime.request("POST", path + "/cancel", {"revision": 1})
    after = runtime.ledger()
    runtime.check("boundary cancellation reaches MaxInt64 without overflow or capacity release", cancelled["spaceRevision"] == maximum
                  and cancelled["state"] == "cancelled" and cancelled["revision"] == 2
                  and all(before[table] == after[table] for table in ("hosting_capacity", "hosting_reservations", "hosting_space_projects")))


def migration_down(runtime, *, prepared):
    migration = runtime.source_directory / "backend/internal/database/migrations/00133_hosting_applications.go"
    match = re.search(r"\bv133Down\s*=\s*`([^`]+)`", migration.read_text(), re.DOTALL)
    if match is None:
        raise AssertionError("could not locate the actual migration 133 down SQL")
    statements = [statement.strip() for statement in match[1].split(";") if statement.strip()]
    before = runtime.state_snapshot()
    failure, absent = None, False
    with runtime.database() as connection:
        try:
            if not runtime.pg_url:
                # SQLite otherwise commits an initial DDL statement before its first implicit DML transaction.
                connection.execute("BEGIN")
            for statement in statements:
                connection.execute(statement)
            if runtime.pg_url:
                absent = connection.execute("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'hosting_applications'").fetchone()[0] == 0
            else:
                absent = connection.execute("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'hosting_applications'").fetchone()[0] == 0
        except Exception as error:
            failure = error
        finally:
            # Execute the real SQL while keeping this qualification database at its current schema version.
            connection.rollback()
    runtime.record_read_only("migration 133 down SQL transaction was rolled back", before)
    if prepared:
        runtime.check("migration 133 down SQL refuses an active preparation", failure is not None
                      and "hosting_applications_must_be_cancelled" in str(failure))
    else:
        runtime.check("migration 133 down SQL removes the journal only after cancellation", failure is None and absent)
    runtime.provenance["migration_down_scope"] = "actual migration 133 SQL in rolled-back transactions; Goose version bookkeeping is not changed by this scenario"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manager", required=True, type=Path)
    parser.add_argument("--cli", required=True, type=Path)
    parser.add_argument("--evidence-dir", required=True, type=Path, help="New private directory outside the source checkout")
    parser.add_argument("--source-dir", type=Path, default=Path(__file__).resolve().parents[2])
    parser.add_argument("--source-revision", required=True)
    parser.add_argument("--postgres-bin", type=Path)
    parser.add_argument("--postgres-share", type=Path)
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
    runtime.provenance["scenario"] = "durable preparation journal; restart after confirmed commit, not an interrupted database transaction"
    success, failure = False, None

    def interrupted(signum, _frame):
        raise KeyboardInterrupt(f"signal {signum}")

    previous_sigterm = signal.signal(signal.SIGTERM, interrupted)
    try:
        runtime.prepare()
        if args.postgres_bin:
            runtime.enable_postgres(args.postgres_bin, args.postgres_share)
        runtime.start()
        journal(runtime)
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
