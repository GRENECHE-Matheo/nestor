"""Qualify resource and GitOps mutation coordination through the real authenticated API."""

import argparse
from concurrent.futures import ThreadPoolExecutor, wait
from contextlib import closing
import copy
from decimal import Decimal
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import socket
import sqlite3
import subprocess
import sys
import threading
import time
from urllib.parse import quote

import yaml

from journal_smoke import BASE, FALSE_FLAGS, setup
from runtime import CONTAINER_ID, CPU, MIB, Runtime, files_snapshot, free_port


STANDALONE_ID = "c" * 64
REPLACEMENT_ID = STANDALONE_ID[:12] + "d" * 52
STANDALONE_NAME = "coordination-standalone"
ARRIVAL_TIMEOUT = 8
PENDING_WINDOW = 0.5
SYNCS = "/api/agents/0/gitops/syncs"


class GitFixture:
    """A disposable read-only Git daemon; the manager clones an actual repository."""

    def __init__(self, runtime, compose):
        self.runtime, self.compose = runtime, compose
        self.directory = runtime.root / "git-fixture"
        self.process, self.log = None, None
        self.env = {**runtime.host_env, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull,
                    "GIT_TERMINAL_PROMPT": "0"}

    def git(self, *arguments):
        result = subprocess.run(["git", *arguments], cwd=self.directory, env=self.env,
                                capture_output=True, text=True, timeout=15)
        if result.returncode:
            raise RuntimeError(self.runtime.redact("Git fixture: " + result.stderr))
        return result.stdout.strip()

    def __enter__(self):
        try:
            self.directory.mkdir()
            self.git("init", "--initial-branch=main", "seed")
            (self.directory / "seed" / "compose.yaml").write_text(self.compose)
            self.git("-C", "seed", "add", "compose.yaml")
            self.git("-C", "seed", "-c", "user.name=Hosting fixture", "-c", "user.email=fixture@example.invalid",
                     "commit", "-m", "Seed isolated coordination fixture")
            self.git("clone", "--bare", "seed", "origin.git")
            port = free_port()
            self.url = f"git://127.0.0.1:{port}/origin.git"
            self.log = (self.runtime.root / "git-daemon.log").open("w")
            self.process = subprocess.Popen(["git", "daemon", "--reuseaddr", "--export-all",
                "--listen=127.0.0.1", f"--port={port}", f"--base-path={self.directory}", "--verbose",
                "--disable=receive-pack", "--forbid-override=receive-pack"],
                cwd=self.directory, env=self.env, stdout=self.log, stderr=subprocess.STDOUT, start_new_session=True)
            deadline, pause = time.monotonic() + ARRIVAL_TIMEOUT, threading.Event()
            while True:
                if self.process.poll() is not None:
                    raise RuntimeError("private Git daemon exited before readiness")
                try:
                    with socket.create_connection(("127.0.0.1", port), timeout=0.25):
                        break
                except OSError:
                    if time.monotonic() >= deadline:
                        raise RuntimeError("private Git daemon readiness timeout") from None
                    pause.wait(0.02)
            revision = self.git("--git-dir=origin.git", "rev-parse", "refs/heads/main")
            remote = self.git("ls-remote", self.url, "refs/heads/main")
            if remote.split()[0] != revision:
                raise RuntimeError("private Git daemon did not serve its seeded revision")
            self.runtime.provenance["git_fixture"] = {"version": self.git("--version"), "revision": revision,
                "tree": self.git("--git-dir=origin.git", "rev-parse", "refs/heads/main^{tree}"),
                "compose_sha256": hashlib.sha256(self.compose.encode()).hexdigest(),
                "transport": "read-only git daemon bound to 127.0.0.1", "stopped": False}
            return self
        except BaseException:
            self.close()
            raise

    def close(self):
        try:
            if self.process is not None:
                # The owned process group also covers an upload-pack child if
                # the daemon exited while a failing request was being cleaned up.
                try:
                    os.killpg(self.process.pid, signal.SIGTERM)
                except ProcessLookupError:
                    pass
                try:
                    self.process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    os.killpg(self.process.pid, signal.SIGKILL)
                    self.process.wait(timeout=5)
            if "git_fixture" in self.runtime.provenance:
                self.runtime.provenance["git_fixture"]["stopped"] = self.process.poll() is not None
        except Exception as error:
            self.runtime.cleanup_errors.append(self.runtime.redact("stop private Git daemon: " + str(error)))
        finally:
            if self.log is not None:
                self.log.close()

    def __exit__(self, *_):
        self.close()


def container_path(reference, suffix):
    return f"/containers/{quote(reference, safe='')}/{suffix}"


def resource_request(runtime, reference, cpu, memory):
    return runtime.api("PUT", "/api/agents/0" + container_path(reference, "resources"), {"cpus": cpu, "memoryMb": memory})


def successful(runtime, future, label, timeout=ARRIVAL_TIMEOUT):
    status, response = future.result(timeout=timeout)
    runtime.check(label + " succeeds", status == 200)
    return response["data"]


def entered(gate):
    if not gate.entered.wait(ARRIVAL_TIMEOUT):
        raise AssertionError("Docker did not reach response barrier " + gate.label)


def pending(runtime, future, label):
    # Call only after a manager-side activity or Docker response proves that the
    # competing request arrived. No assertion is based on a client thread merely starting.
    done, _ = wait((future,), timeout=PENDING_WINDOW)
    runtime.check(label + " remains pending while the response barrier is held", not done)


def project_activity(runtime, project_id, previous):
    deadline = time.monotonic() + ARRIVAL_TIMEOUT
    pause = threading.Event()
    while time.monotonic() < deadline:
        activities = runtime.request("GET", "/api/agents/0/activities?resourceType=project&limit=100")
        found = [item for item in activities if item["id"] not in previous and item.get("resourceId") == project_id
                 and (item.get("metadata") or {}).get("action") == "update_project"]
        if found:
            if len(found) != 1:
                raise AssertionError("expected exactly one project update activity")
            return found[0]
        # This is bounded readiness polling, not a delay used to claim serialization.
        pause.wait(0.02)
    raise AssertionError("the competing project mutation did not register a server-side activity")


def creation_arrival(runtime, request, offset):
    deadline, pause = time.monotonic() + ARRIVAL_TIMEOUT, threading.Event()
    while time.monotonic() < deadline:
        with Path(runtime.log.name).open("rb") as stream:
            stream.seek(offset)
            lines = stream.read().decode(errors="replace").splitlines()
        for line in lines:
            try:
                record = json.loads(line)
            except json.JSONDecodeError:
                continue
            if isinstance(record, dict) and record.get("msg") == "Creating GitOps sync" and record.get("name") == request["name"] \
                    and record.get("repositoryId") == request["repositoryId"] and record.get("environmentId") == "0":
                return hashlib.sha256(line.encode()).hexdigest()
        pause.wait(0.02)
    raise AssertionError("the adoption request did not reach the GitOps service")


def links_snapshot(runtime, project_id):
    parameter = "%s" if runtime.pg_url else "?"
    with runtime.database() as connection:
        project = connection.execute("SELECT id, name, gitops_managed_by, is_archived FROM projects WHERE id = " + parameter,
                                     (project_id,)).fetchone()
        syncs = connection.execute("SELECT id, name, project_id, mode, compose_path, env_content FROM gitops_syncs "
                                   "WHERE project_id = " + parameter + " ORDER BY id", (project_id,)).fetchall()
    return {"project": project, "syncs": syncs}


def admission_snapshot(runtime, sync_id):
    # Read the private runtime's persisted admission to prove the request reached
    # the server. Its opaque payload is only hashed; no lease token is exported.
    actor_id = hashlib.sha256(("gitops-sync\0" + sync_id).encode()).hexdigest()
    parameter = "%s" if runtime.pg_url else "?"
    query = "SELECT actor_state_data FROM arcane_francis_actor_state WHERE actor_type = " + parameter + " AND actor_id = " + parameter
    database = runtime.database() if runtime.pg_url else closing(sqlite3.connect(
        (runtime.root / "manager.francis.db").as_uri() + "?mode=ro", uri=True))
    with database as connection:
        row = connection.execute(query, ("resource-admission", actor_id)).fetchone()
    return hashlib.sha256(bytes(row[0])).hexdigest() if row is not None else None


def admission_arrival(runtime, sync_id, previous):
    deadline, pause = time.monotonic() + ARRIVAL_TIMEOUT, threading.Event()
    while time.monotonic() < deadline:
        observed = admission_snapshot(runtime, sync_id)
        if observed is not None and observed != previous:
            return observed
        pause.wait(0.02)
    raise AssertionError("the GitOps mutation did not reach its server-side sync admission")


def compose_limits(source):
    service = yaml.safe_load(source.read_text())["services"]["app"]
    value = str(service["mem_limit"]).lower()
    match = re.fullmatch(r"(\d+)([mg])?", value)
    if match is None:
        raise AssertionError("unexpected Compose memory representation: " + value)
    memory = int(match[1]) * {None: 1, "m": MIB, "g": 1024 * MIB}[match[2]]
    return Decimal(str(service["cpus"])), memory


def project_scope(runtime):
    space_id, source, request, _ = setup(runtime)
    application = runtime.request("POST", BASE + f"/spaces/{space_id}/application/prepare", request)
    operation = BASE + f"/spaces/{space_id}/application/operations/{application['id']}"
    checked = runtime.request("POST", operation + "/check")
    runtime.check("the project starts with a matching prepared journal", checked["matches"] and application["state"] == "prepared")
    activities = runtime.request("GET", "/api/agents/0/activities?resourceType=project&limit=100")
    previous = {item["id"] for item in activities}
    with runtime.fixture.lock:
        name = runtime.fixture.containers[CONTAINER_ID]["Name"].lstrip("/")
    update_path = container_path(CONTAINER_ID, "update")
    inspect_path = container_path(CONTAINER_ID, "json")
    updates_before = runtime.fixture.request_count("POST", update_path)
    update = runtime.fixture.pause_next("POST", update_path, "project resources Docker update")
    readback = None
    executor = ThreadPoolExecutor(max_workers=2)
    try:
        resources = executor.submit(resource_request, runtime, name, 0.75, 768)
        entered(update)
        runtime.check("Compose is persisted before the blocked Docker update returns",
                      compose_limits(source) == (Decimal("0.75"), 768 * MIB))
        protected = files_snapshot(runtime.projects)
        content = source.read_text() + "\n# coordination-project-edit\n"
        project_update = executor.submit(runtime.api, "PATCH", f"/api/agents/0/projects/{request['projectId']}",
                                         {"composeContent": content})
        activity = project_activity(runtime, request["projectId"], previous)
        runtime.check("the competing project mutation reached the authenticated handler", activity["status"] == "running")
        pending(runtime, project_update, "project mutation during Docker update")
        runtime.check("the blocked resource update retains its project files", files_snapshot(runtime.projects) == protected)

        # The competing project mutation cannot inspect Docker before acquiring its
        # project lease. The next canonical inspection is this update's readback.
        readback = runtime.fixture.pause_next("GET", inspect_path, "project resources readback")
        update.release.set()
        entered(readback)
        pending(runtime, project_update, "project mutation during resource readback")
        runtime.check("the project lease still protects the source during readback", files_snapshot(runtime.projects) == protected
                      and not resources.done() and runtime.fixture.request_count("POST", update_path) == updates_before + 1)
        readback.release.set()
        result = successful(runtime, resources, "project resource mutation")
        edited = successful(runtime, project_update, "queued project mutation")
        runtime.check("the resource API returns the same project and canonical container with fresh limits",
                      result["containerId"] == CONTAINER_ID and result["projectId"] == request["projectId"]
                      and result["owner"] == "project" and result["cpus"] == 0.75 and result["memoryMb"] == 768)
        runtime.check("the queued project edit runs after release and preserves the resource change",
                      edited["id"] == request["projectId"] and source.read_text() == content
                      and compose_limits(source) == (Decimal("0.75"), 768 * MIB))
        runtime.fixture.wait_requests("POST", update_path, updates_before + 1, completed=True)
        runtime.check("ordinary resource and project mutations use only one Docker update",
                      runtime.fixture.request_count("POST", update_path) == updates_before + 1)
    finally:
        runtime.fixture.release_gates()
        executor.shutdown(wait=True, cancel_futures=True)

    status, _ = runtime.api("POST", operation + "/check")
    saved = runtime.request("GET", operation)
    runtime.check("prepared permits ordinary mutations and its fresh check detects the resulting drift", status == 409
                  and saved == application and all(saved[flag] is False for flag in FALSE_FLAGS))
    runtime.provenance.setdefault("coordination_cases", []).append({"case": "project scope",
        "project_activity_id": activity["id"], "docker_updates": runtime.fixture.request_count("POST", update_path) - updates_before,
        "barriers": [update.label, readback.label], "prepared_check_http_status_after_mutation": status})
    return source, request["projectId"]


def gitops_links(runtime, source, project_id):
    update_path = container_path(CONTAINER_ID, "update")
    document = yaml.safe_load(source.read_text())
    document["services"]["app"].update({"cpus": 0.625, "mem_limit": "640m", "memswap_limit": "640m"})
    proposed = yaml.safe_dump(document, sort_keys=False)
    ledger_before = runtime.ledger()
    with GitFixture(runtime, proposed) as repository:
        remote = runtime.request("POST", "/api/gitops/repositories",
                                 {"name": "coordination-local-repository", "url": repository.url,
                                  "authType": "none", "enabled": True})
        request = {"name": "coordination-adoption", "repositoryId": remote["id"], "branch": "main",
                   "projectId": project_id, "mode": "deploy", "targetType": "project",
                   "composePath": "compose.yaml", "syncDirectory": True,
                   "autoSync": False, "pullImageAfterSync": False, "redeployPolicy": "never"}
        gate = runtime.fixture.pause_next("POST", update_path, "resource update before GitOps adoption", timeout=30)
        executor = ThreadPoolExecutor(max_workers=2)
        try:
            resources = executor.submit(resource_request, runtime, CONTAINER_ID, 0.625, 640)
            entered(gate)
            original_binding = links_snapshot(runtime, project_id)
            protected = runtime.state_snapshot()
            offset = Path(runtime.log.name).stat().st_size
            adoption = executor.submit(runtime.api, "POST", SYNCS, request)
            log_hash = creation_arrival(runtime, request, offset)
            pending(runtime, adoption, "GitOps adoption during resource mutation")
            runtime.check("GitOps adoption cannot insert a sync or change the project's binding before its lock is released",
                          not original_binding["project"][2] and not original_binding["syncs"]
                          and links_snapshot(runtime, project_id) == original_binding)
            runtime.record_read_only("queued GitOps adoption preserves the in-flight project operation", protected)
            gate.release.set()
            changed = successful(runtime, resources, "resource mutation before GitOps adoption")
            adopted = successful(runtime, adoption, "queued GitOps adoption", timeout=30)
            binding = links_snapshot(runtime, project_id)
            runtime.check("the queued GitOps adoption links the same project and completes a real local Git clone",
                          adopted["projectId"] == project_id and adopted["lastSyncStatus"] == "success"
                          and binding["project"][2] == adopted["id"] and len(binding["syncs"]) == 1
                          and binding["syncs"][0][0] == adopted["id"])
            runtime.check("adoption preserves the completed resource update and applies the matching repository source",
                          changed["containerId"] == CONTAINER_ID and changed["cpus"] == 0.625 and changed["memoryMb"] == 640
                          and source.read_text() == proposed and compose_limits(source) == (Decimal("0.625"), 640 * MIB))
            runtime.provenance.setdefault("coordination_cases", []).append({"case": "GitOps adoption behind resource update",
                "arrival_log_sha256": log_hash, "barrier": gate.label,
                "initial_git_sync_status": adopted["lastSyncStatus"], "repository_revision": runtime.provenance["git_fixture"]["revision"]})

            # Git-owned limits cannot be edited locally. Archive takes the same
            # project lock and checks live Docker state before rejecting a running
            # project, giving a read-only barrier for configuration and unlinking.
            # Status watchers list the global inventory without a project filter.
            # Only this archive calls ComposePs for this project: the initial sync
            # is finished, automatic syncing is off, and no detail request runs.
            with runtime.fixture.lock:
                project_label = "com.docker.compose.project=" + runtime.fixture.containers[CONTAINER_ID]["Config"]["Labels"]["com.docker.compose.project"]
            for action, method, body in (("configuration", "PATCH", {"name": "coordination-updated", "envContent": "FIXTURE=1"}),
                                         ("detach", "DELETE", None)):
                archive_gate = runtime.fixture.pause_next("GET", "/containers/json", "project inspection before GitOps " + action,
                                                          labels=(project_label,))
                archive = executor.submit(runtime.api, "POST", f"/api/agents/0/projects/{project_id}?action=archive")
                entered(archive_gate)
                runtime.check("archive is pending at its project-filtered Docker inspection before GitOps " + action,
                              not archive.done() and archive_gate.labels == {project_label})
                protected = runtime.state_snapshot()
                original_binding = links_snapshot(runtime, project_id)
                previous = admission_snapshot(runtime, adopted["id"])
                mutation = executor.submit(runtime.api, method, SYNCS + "/" + adopted["id"], body)
                observed = admission_arrival(runtime, adopted["id"], previous)
                pending(runtime, mutation, "GitOps " + action + " during project inspection")
                runtime.check("GitOps " + action + " preserves both sides of the binding while the project lock is held",
                              links_snapshot(runtime, project_id) == original_binding)
                runtime.record_read_only("queued GitOps " + action + " preserves project files, ledger and Docker", protected)
                archive_gate.release.set()
                archive_status, archive_response = archive.result(timeout=ARRIVAL_TIMEOUT)
                archive_detail = archive_response.get("detail") if isinstance(archive_response, dict) else None
                project_after_archive = links_snapshot(runtime, project_id)["project"]
                archived = bool(project_after_archive[3]) if project_after_archive is not None else None
                runtime.provenance.setdefault("archive_refusals", []).append({"during": action, "http_status": archive_status,
                    "detail": runtime.redact(archive_detail) if isinstance(archive_detail, str) else None,
                    "project_archived": archived})
                runtime.check("the live running project refuses archive before GitOps " + action + " resumes",
                              archive_status == 400 and archive_detail == "project must be stopped before archiving"
                              and archived is False)
                result = successful(runtime, mutation, "queued GitOps " + action)
                binding = links_snapshot(runtime, project_id)
                if method == "PATCH":
                    runtime.check("GitOps configuration changes only after the project operation finishes",
                                  result["name"] == body["name"] and result["envContent"] == body["envContent"]
                                  and result["projectId"] == project_id and binding["project"][2] == adopted["id"])
                else:
                    status, _ = runtime.api("GET", SYNCS + "/" + adopted["id"])
                    runtime.check("GitOps detach removes the sync and clears ownership without deleting the project",
                                  status == 404 and binding["project"][0] == project_id
                                  and not binding["project"][2] and not binding["syncs"])
                runtime.record_read_only("completed GitOps " + action + " preserves project files, ledger and Docker", protected)
                runtime.provenance.setdefault("coordination_cases", []).append({"case": "GitOps " + action + " behind project inspection",
                    "admission_sha256_before": previous, "admission_sha256_while_waiting": observed,
                    "barrier": archive_gate.label, "required_project_label": project_label,
                    "archive_http_status": archive_status})
            runtime.check("GitOps association changes leave the prepared Hosting journal and its reservation unchanged",
                          runtime.ledger() == ledger_before)
        finally:
            runtime.fixture.release_gates()
            executor.shutdown(wait=True, cancel_futures=True)


def add_standalone(runtime):
    with runtime.fixture.lock:
        item = copy.deepcopy(runtime.fixture.containers[CONTAINER_ID])
        item["Id"], item["Name"] = STANDALONE_ID, "/" + STANDALONE_NAME
        item["Config"]["Labels"] = {}
        item["HostConfig"] = {"NanoCpus": CPU // 2, "Memory": 512 * MIB, "MemorySwap": 512 * MIB}
        runtime.fixture.containers[STANDALONE_ID] = item


def await_competitor(runtime, reference, alias_before, canonical_before):
    # Only minimum arrival counts are fixed. Authentication and service validation
    # may add inspections; they must never make this fixture gate the wrong request.
    runtime.fixture.wait_requests("GET", container_path(reference, "json"), alias_before + 1, completed=True)
    runtime.fixture.wait_requests("GET", container_path(STANDALONE_ID, "json"), canonical_before + 1, completed=True)


def aliases(runtime):
    add_standalone(runtime)
    update_path = container_path(STANDALONE_ID, "update")
    inspect_path = container_path(STANDALONE_ID, "json")
    short_id = STANDALONE_ID[:12]
    start = runtime.fixture.snapshot()
    update = runtime.fixture.pause_next("POST", update_path, "standalone name update")
    executor = ThreadPoolExecutor(max_workers=2)
    try:
        first = executor.submit(resource_request, runtime, STANDALONE_NAME, 0.625, 640)
        entered(update)
        alias_before = runtime.fixture.request_count("GET", container_path(short_id, "json"), completed=True)
        canonical_before = runtime.fixture.request_count("GET", inspect_path, completed=True)
        second = executor.submit(resource_request, runtime, short_id, 0.875, 896)
        await_competitor(runtime, short_id, alias_before, canonical_before)
        pending(runtime, second, "short-ID resource mutation behind the name mutation")
        runtime.check("the fixture serves competing inspections while its first Update response is paused",
                      not update.release.is_set() and runtime.fixture.request_count("GET", inspect_path, completed=True) > canonical_before)
        runtime.check("name and short ID cannot issue overlapping Docker updates",
                      len(runtime.fixture.snapshot()["mutations"]) == len(start["mutations"]) + 1)
        update.release.set()
        first_result = successful(runtime, first, "name resource mutation")
        second_result = successful(runtime, second, "short-ID resource mutation")
        runtime.fixture.wait_requests("POST", update_path, 2, completed=True)
        changes = runtime.fixture.snapshot()["mutations"][len(start["mutations"]):]
        runtime.check("both aliases update only the canonical standalone container in order",
                      len(changes) == 2 and all(change["path"] == update_path for change in changes)
                      and [change["body"]["NanoCpus"] for change in changes] == [625_000_000, 875_000_000]
                      and first_result["containerId"] == second_result["containerId"] == STANDALONE_ID
                      and first_result["owner"] == second_result["owner"] == "container"
                      and first_result["cpus"] == 0.625 and second_result["cpus"] == 0.875)
        exact = runtime.request("GET", "/api/agents/0" + container_path(STANDALONE_ID, "resources"))
        runtime.check("the exact ID reads the final update made through the short ID", exact["cpus"] == 0.875 and exact["memoryMb"] == 896
                      and runtime.fixture.snapshot()["maximum_active_updates"][STANDALONE_ID] == 1)
    finally:
        runtime.fixture.release_gates()
        executor.shutdown(wait=True, cancel_futures=True)
    runtime.provenance.setdefault("coordination_cases", []).append({"case": "standalone aliases",
        "references": ["name", "short ID", "exact ID"], "docker_updates": len(changes),
        "maximum_simultaneous_updates": runtime.fixture.snapshot()["maximum_active_updates"][STANDALONE_ID]})


def replacement(runtime, reference, label):
    update_path = container_path(STANDALONE_ID, "update")
    inspect_path = container_path(STANDALONE_ID, "json")
    start = runtime.fixture.snapshot()
    with runtime.fixture.lock:
        original = copy.deepcopy(runtime.fixture.containers[STANDALONE_ID])
    update = runtime.fixture.pause_next("POST", update_path, "replacement " + label + " first update")
    executor = ThreadPoolExecutor(max_workers=2)
    try:
        first = executor.submit(resource_request, runtime, STANDALONE_ID, 0.625, 640)
        entered(update)
        alias_before = runtime.fixture.request_count("GET", container_path(reference, "json"), completed=True)
        canonical_before = runtime.fixture.request_count("GET", inspect_path, completed=True)
        waiting = executor.submit(resource_request, runtime, reference, 0.875, 896)
        await_competitor(runtime, reference, alias_before, canonical_before)
        pending(runtime, waiting, label + " resource mutation before target replacement")
        with runtime.fixture.lock:
            replaced = copy.deepcopy(original)
            replaced["Id"] = REPLACEMENT_ID
            replaced["HostConfig"] = {"NanoCpus": CPU // 4, "Memory": 256 * MIB, "MemorySwap": 256 * MIB}
            del runtime.fixture.containers[STANDALONE_ID]
            runtime.fixture.containers[REPLACEMENT_ID] = replaced
            expected_replacement = copy.deepcopy(replaced)
        update.release.set()
        first_status, _ = first.result(timeout=ARRIVAL_TIMEOUT)
        waiting_status, _ = waiting.result(timeout=ARRIVAL_TIMEOUT)
        runtime.check(label + " disappearance is reported by the original update readback and by its waiter",
                      first_status in {404, 409} and waiting_status in {404, 409})
        with runtime.fixture.lock:
            actual_replacement = copy.deepcopy(runtime.fixture.containers[REPLACEMENT_ID])
        changes = runtime.fixture.snapshot()["mutations"][len(start["mutations"]):]
        runtime.check(label + " cannot retarget its queued mutation to the replacement",
                      actual_replacement == expected_replacement and len(changes) == 1 and changes[0]["path"] == update_path)
        new_requests = runtime.fixture.snapshot()["requests"][len(start["requests"]):]
        runtime.check(label + " is resolved once and subsequent access stays on the original exact ID",
                      all(item["resolved_id"] != REPLACEMENT_ID for item in new_requests)
                      and any(item["path"] == inspect_path and item["status"] == 404 for item in new_requests))
        runtime.provenance.setdefault("coordination_cases", []).append({"case": "replacement during " + label + " wait",
            "first_http_status": first_status, "waiter_http_status": waiting_status, "docker_updates": len(changes),
            "replacement_unchanged": actual_replacement == expected_replacement})
    finally:
        runtime.fixture.release_gates()
        executor.shutdown(wait=True, cancel_futures=True)
        with runtime.fixture.lock:
            runtime.fixture.containers.pop(REPLACEMENT_ID, None)
            runtime.fixture.containers[STANDALONE_ID] = original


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
    runtime.provenance.update({"scenario": "resource and GitOps coordination with an isolated real Git repository; no Hosting apply, deployment or kernel quota test",
                               "pending_observation_seconds": PENDING_WINDOW,
                               "arrival_timeout_seconds": ARRIVAL_TIMEOUT})
    success, failure = False, None

    def interrupted(signum, _frame):
        raise KeyboardInterrupt(f"signal {signum}")

    previous_sigterm = signal.signal(signal.SIGTERM, interrupted)
    try:
        runtime.prepare()
        # Existing service logs prove creation arrived before its project lock.
        runtime.env["ARCANE_LOG_LEVEL"] = "info"
        runtime.env["ARCANE_LOG_JSON"] = "true"
        if args.postgres_bin:
            runtime.enable_postgres(args.postgres_bin, args.postgres_share)
        runtime.start()
        source, project_id = project_scope(runtime)
        gitops_links(runtime, source, project_id)
        project_files = files_snapshot(runtime.projects)
        aliases(runtime)
        replacement(runtime, STANDALONE_NAME, "name")
        replacement(runtime, STANDALONE_ID[:12], "short ID")
        runtime.check("standalone coordination checks leave project files unchanged", files_snapshot(runtime.projects) == project_files)
        with runtime.fixture.lock:
            gates = list(runtime.fixture.response_gates)
        for gate in gates:
            if not gate.completed.wait(ARRIVAL_TIMEOUT):
                raise AssertionError("Docker did not finish response barrier " + gate.label)
        snapshot = runtime.fixture.snapshot()
        runtime.check("all response barriers were reached and released without timeout",
                      bool(snapshot["response_gates"]) and all(gate["request_sequence"] is not None and gate["released"]
                      and gate["completed"] and not gate["timed_out"] for gate in snapshot["response_gates"]))
        runtime.check("Docker fixture received no unsupported operation", not snapshot["unhandled"])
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
        print(f"PASS {len(runtime.checks)} assertions; cleanup, response counters and commit provenance verified", flush=True)
        return 0
    print("FAIL " + (failure or "; ".join(cleanup_errors)), file=sys.stderr, flush=True)
    return 1


if __name__ == "__main__":
    sys.exit(main())
