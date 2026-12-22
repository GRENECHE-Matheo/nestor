"""Isolated manager/API fixture for Hosting integration checks; no Docker daemon."""

import copy
from contextlib import closing, contextmanager
import hashlib
import http.server
from importlib.metadata import version
import json
import os
from pathlib import Path
import platform
import re
import secrets
import shutil
import socket
import sqlite3
import subprocess
import threading
import time
import urllib.error
import urllib.parse
import urllib.request


MIB = 1024 * 1024
CPU = 1_000_000_000
CONTAINER_ID = "a" * 64
HOSTING_TABLES = ("hosting_capacity", "hosting_spaces", "hosting_reservations", "hosting_space_projects", "hosting_applications")


def file_sha256(path):
    with Path(path).open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def files_snapshot(root):
    return {str(path.relative_to(root)): {
        "sha256": file_sha256(path), "inode": path.stat().st_ino, "mtime_ns": path.stat().st_mtime_ns,
    } for path in root.rglob("*") if path.is_file()}


def source_metadata(directory):
    def git(*args):
        result = subprocess.run(["git", "--no-optional-locks", "-c", "core.fsmonitor=false", "-C", str(directory), *args],
                                capture_output=True, check=True, timeout=30)
        return result.stdout

    status = git("status", "--porcelain=v1", "--untracked-files=all", "--ignore-submodules=none")
    return {"revision": git("rev-parse", "HEAD").decode().strip(),
            "tree": git("rev-parse", "HEAD^{tree}").decode().strip(),
            "clean": not status, "status_sha256": hashlib.sha256(status).hexdigest()}


def binary_metadata(path, revision, process_env):
    go = shutil.which("go")
    if not go:
        raise RuntimeError("Go is required to inspect binary build metadata")
    result = subprocess.run([go, "version", "-m", str(path)], capture_output=True, text=True, timeout=30,
                            env={**process_env, "GOTOOLCHAIN": "local"})
    if result.returncode:
        raise RuntimeError(f"cannot inspect Go build metadata for {Path(path).name}")
    build = {}
    for line in result.stdout.splitlines()[1:]:
        fields = line.strip().split("\t", 1)
        if len(fields) == 2 and fields[0] == "build":
            key, _, value = fields[1].partition("=")
            if key in {"-buildmode", "-tags", "-trimpath", "CGO_ENABLED", "GOARCH", "GOOS", "GOAMD64",
                       "GOEXPERIMENT", "vcs", "vcs.revision", "vcs.time", "vcs.modified"}:
                build[key] = value
    if build.get("vcs") != "git" or build.get("vcs.revision") != revision or build.get("vcs.modified") != "false":
        raise RuntimeError(f"{Path(path).name} must be built from the requested clean Git commit with VCS metadata enabled")
    return {"sha256": file_sha256(path), "go_version": result.stdout.splitlines()[0].rsplit(": ", 1)[-1],
            "build": build, "build_info_sha256": hashlib.sha256(result.stdout.encode()).hexdigest()}


def free_port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *_):
        return None


class DockerResponseGate:
    def __init__(self, method, path, label, timeout, labels):
        self.method, self.path, self.label = method, path, label
        self.timeout = timeout
        self.labels = frozenset(labels)
        self.entered = threading.Event()
        self.release = threading.Event()
        self.completed = threading.Event()
        self.request_sequence = None
        self.timed_out = False


class DockerFixture:
    def __init__(self):
        self.lock = threading.RLock()
        self.changed = threading.Condition(self.lock)
        self.mutations = []
        self.unhandled = []
        self.requests = []
        self.response_gates = []
        self.sequence = 0
        self.active_updates = {}
        self.maximum_active_updates = {}
        # Share of the host processor each container uses, in per cent; 2 unless stated.
        self.processor_use = {}
        self.info = {
            "ID": "hosting-integration-engine",
            "NCPU": 8,
            "MemTotal": 16384 * MIB,
            "OSType": "linux",
            "Architecture": "x86_64",
            "OperatingSystem": "Hosting test fixture",
            "ServerVersion": "29.0.0",
            "Driver": "overlay2",
            "DockerRootDir": "/fixture/docker",
            "CgroupVersion": "2",
            "CgroupDriver": "systemd",
            "CPUCfsPeriod": True,
            "CPUCfsQuota": True,
            "MemoryLimit": True,
            "SwapLimit": True,
            "SecurityOptions": [],
            "Swarm": {"LocalNodeState": "inactive"},
        }
        self.containers = {
            CONTAINER_ID: {
                "Id": CONTAINER_ID,
                "Name": "/hosting-fixture",
                "Created": "2026-01-01T00:00:00Z",
                "Image": "sha256:" + "b" * 64,
                "Config": {"Image": "example.invalid/fixture:1", "Labels": {}, "Env": []},
                "State": {"Status": "running", "Running": True, "StartedAt": "2026-01-01T00:00:00Z"},
                "HostConfig": {"NanoCpus": CPU // 2, "Memory": 512 * MIB, "MemorySwap": 512 * MIB},
                "NetworkSettings": {"Networks": {}, "Ports": {}},
                "Mounts": [],
            }
        }
        fixture = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def do_HEAD(self):
                self.respond()

            def do_GET(self):
                self.respond()

            def do_POST(self):
                self.respond()

            def do_DELETE(self):
                self.respond()

            def do_PUT(self):
                self.respond()

            def do_PATCH(self):
                self.respond()

            def do_CONNECT(self):
                self.respond()

            def respond(self):
                parsed = urllib.parse.urlsplit(self.path)
                if self.command == "CONNECT" or parsed.scheme or parsed.netloc:
                    with fixture.lock:
                        fixture.unhandled.append({"method": self.command, "path": "blocked outbound HTTP proxy request"})
                    self.send_error(502, "External HTTP is disabled in this fixture")
                    return
                path = re.sub(r"^/v\d+\.\d+", "", parsed.path)
                query = urllib.parse.parse_qs(parsed.query)
                requested_labels = set(json.loads(query.get("filters", ["{}"])[0]).get("label", []))
                length = int(self.headers.get("Content-Length", 0))
                raw = self.rfile.read(length) if length else b""
                try:
                    body = json.loads(raw) if raw else None
                except (ValueError, UnicodeDecodeError):
                    body = {"fixtureRawBodySize": len(raw)}
                with fixture.changed:
                    fixture.sequence += 1
                    target = re.fullmatch(r"/containers/([^/]+)/(json|update)", path)
                    resolved = fixture._resolve_container(urllib.parse.unquote(target[1])) if target else None
                    request = {"method": self.command, "path": path, "entered": fixture.sequence,
                               "responding": None, "completed": None,
                               "resolved_id": resolved["Id"] if resolved else None, "status": None,
                               "query": query}
                    fixture.requests.append(request)
                    update_id = request["resolved_id"] if self.command == "POST" and target and target[2] == "update" else None
                    if update_id:
                        fixture.active_updates[update_id] = fixture.active_updates.get(update_id, 0) + 1
                        fixture.maximum_active_updates[update_id] = max(fixture.maximum_active_updates.get(update_id, 0),
                                                                       fixture.active_updates[update_id])
                    status, payload = fixture.dispatch(self.command, path, body, query)
                    # Dispatch returns fixture-owned dictionaries. Freeze them before releasing the lock.
                    payload = copy.deepcopy(payload)
                    gate = next((candidate for candidate in fixture.response_gates
                                 if candidate.method == self.command and candidate.path == path
                                 and candidate.labels.issubset(requested_labels)
                                 and candidate.request_sequence is None and not candidate.release.is_set()), None)
                    if gate is not None:
                        gate.request_sequence = request["entered"]
                        request["response_gate"] = gate.label
                    fixture.changed.notify_all()
                # The response barrier must never hold fixture.lock: another request has to reach
                # dispatch while this one is paused, otherwise the fixture would fake serialization.
                if gate is not None:
                    gate.entered.set()
                    if not gate.release.wait(gate.timeout):
                        with fixture.lock:
                            gate.timed_out = True
                            fixture.unhandled.append({"method": self.command, "path": path,
                                                      "reason": "response barrier timed out", "barrier": gate.label})
                        status, payload = 504, {"message": "Fixture response barrier timed out"}
                data = payload.encode() if isinstance(payload, str) else json.dumps(payload).encode()
                with fixture.changed:
                    fixture.sequence += 1
                    request.update({"responding": fixture.sequence, "status": status})
                    if update_id:
                        fixture.active_updates[update_id] -= 1
                    fixture.changed.notify_all()
                try:
                    self.send_response(status)
                    self.send_header("Content-Type", "application/json")
                    self.send_header("API-Version", "1.54")
                    self.send_header("Docker-Experimental", "false")
                    self.send_header("Content-Length", str(len(data)))
                    self.end_headers()
                    if self.command != "HEAD":
                        self.wfile.write(data)
                except (BrokenPipeError, ConnectionResetError):
                    pass
                finally:
                    with fixture.changed:
                        fixture.sequence += 1
                        request["completed"] = fixture.sequence
                        fixture.changed.notify_all()
                    if gate is not None:
                        gate.completed.set()

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        try:
            self.thread.start()
        except BaseException:
            self.server.server_close()
            raise

    def dispatch(self, method, path, body, query):
        if method not in {"GET", "HEAD"}:
            self.mutations.append({"method": method, "path": path, "body": body})
        if method in {"GET", "HEAD"}:
            if path == "/_ping":
                return 200, "OK"
            if path == "/version":
                return 200, {"ApiVersion": "1.54", "MinAPIVersion": "1.44", "Version": "29.0.0", "Os": "linux", "Arch": "amd64"}
            if path == "/info":
                return 200, self.info
            if path == "/containers/json":
                filters = json.loads(query.get("filters", ["{}"])[0])
                items = list(self.containers.values())
                if query.get("all", ["false"])[0].lower() not in {"true", "1"}:
                    items = [item for item in items if item["State"]["Running"]]
                for label in filters.get("label", []):
                    key, separator, value = label.partition("=")
                    items = [item for item in items if key in item["Config"]["Labels"]
                             and (not separator or item["Config"]["Labels"][key] == value)]
                return 200, [
                    {"Id": item["Id"], "Names": [item["Name"]], "Image": item["Config"]["Image"],
                     "ImageID": item["Image"], "Labels": item["Config"]["Labels"], "Created": 1767225600,
                     "State": item["State"]["Status"], "Status": item["State"]["Status"], "Ports": [], "Mounts": []}
                    for item in items
                ]
            if path in {"/images/json", "/networks", "/services", "/tasks", "/nodes", "/secrets", "/configs"}:
                return 200, []
            if path == "/volumes":
                return 200, {"Volumes": [], "Warnings": []}
            if path == "/system/df":
                return 200, {"LayersSize": 0, "Images": [], "Containers": [], "Volumes": [], "BuildCache": []}
            if path == "/events":
                return 200, ""
            match = re.fullmatch(r"/containers/([^/]+)/json", path)
            if match:
                reference = urllib.parse.unquote(match[1])
                found = self._resolve_container(reference)
                return (200, found) if found else (404, {"message": "No such container"})
            match = re.fullmatch(r"/containers/([^/]+)/stats", path)
            if match:
                found = self._resolve_container(urllib.parse.unquote(match[1]))
                if found is None:
                    return 404, {"message": "No such container"}
                # 300 MiB in use once the inactive page cache is left out.
                used = self.processor_use.get(found["Id"], 2) * 500_000_000
                return 200, {
                    "read": "2026-01-01T00:00:01Z", "preread": "2026-01-01T00:00:00Z",
                    "cpu_stats": {"cpu_usage": {"total_usage": 1_000_000_000 + used}, "system_cpu_usage": 100_000_000_000},
                    "precpu_stats": {"cpu_usage": {"total_usage": 1_000_000_000}, "system_cpu_usage": 50_000_000_000},
                    "memory_stats": {"usage": 400 * MIB, "stats": {"inactive_file": 100 * MIB}},
                }
        match = re.fullmatch(r"/containers/([^/]+)/update", path)
        if method == "POST" and match:
            found = self._resolve_container(urllib.parse.unquote(match[1]))
            if found is None:
                return 404, {"message": "No such container"}
            if not isinstance(body, dict):
                return 400, {"message": "Expected a resource update object"}
            target = found["HostConfig"]
            for key in ("Memory", "MemorySwap", "NanoCpus", "CpuPeriod", "CpuQuota"):
                if key in body:
                    target[key] = body[key]
            return 200, {"Warnings": []}
        self.unhandled.append({"method": method, "path": path})
        return 404, {"message": "Unsupported fixture operation"}

    def _resolve_container(self, reference):
        # Called under fixture.lock; dispatch needs the original mutable dictionary.
        exact = self.containers.get(reference)
        if exact is not None:
            return exact
        named = next((item for item in self.containers.values() if item["Name"].lstrip("/") == reference), None)
        if named is not None:
            return named
        matches = [item for item in self.containers.values() if item["Id"].startswith(reference)]
        return matches[0] if len(matches) == 1 else None

    def pause_next(self, method, path, label, timeout=20, *, labels=()):
        gate = DockerResponseGate(method, path, label, timeout, labels)
        with self.lock:
            self.response_gates.append(gate)
        return gate

    def release_gates(self):
        with self.lock:
            for gate in self.response_gates:
                gate.release.set()

    def request_count(self, method, path, *, completed=False):
        with self.lock:
            return sum(request["method"] == method and request["path"] == path
                       and (not completed or request["completed"] is not None) for request in self.requests)

    def wait_requests(self, method, path, minimum, *, completed=False, timeout=8):
        with self.changed:
            if not self.changed.wait_for(lambda: self.request_count(method, path, completed=completed) >= minimum, timeout):
                raise AssertionError(f"Docker did not {'complete' if completed else 'receive'} {minimum} {method} {path} requests")
            return copy.deepcopy([request for request in self.requests if request["method"] == method and request["path"] == path
                                  and (not completed or request["completed"] is not None)])

    def snapshot(self):
        with self.lock:
            counts = {}
            for request in self.requests:
                count = counts.setdefault(request["method"] + " " + request["path"], {"entered": 0, "completed": 0})
                count["entered"] += 1
                count["completed"] += request["completed"] is not None
            return copy.deepcopy({"mutations": self.mutations, "unhandled": self.unhandled, "requests": self.requests,
                                  "request_counts": counts, "active_updates": self.active_updates,
                                  "maximum_active_updates": self.maximum_active_updates,
                                  "response_gates": [{"label": gate.label, "method": gate.method, "path": gate.path,
                                                      "required_labels": sorted(gate.labels),
                                                      "request_sequence": gate.request_sequence, "timed_out": gate.timed_out,
                                                      "released": gate.release.is_set(), "completed": gate.completed.is_set()}
                                                     for gate in self.response_gates]})

    def limits(self, cpu=CPU // 2, memory=512 * MIB, **extra):
        with self.lock:
            self.containers[CONTAINER_ID]["HostConfig"] = {
                "NanoCpus": cpu, "Memory": memory, "MemorySwap": memory, **extra,
            }

    def close(self):
        self.release_gates()
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=3)
        with self.changed:
            if not self.changed.wait_for(lambda: all(request["completed"] is not None for request in self.requests), timeout=3):
                raise RuntimeError("Docker fixture handlers did not finish after releasing their response barriers")


class Runtime:
    def __init__(self, manager, cli, directory, source_directory, source_revision):
        self.manager = str(Path(manager).resolve())
        self.cli_binary = str(Path(cli).resolve())
        self.root = Path(directory).resolve()
        self.source_directory = Path(source_directory).resolve()
        self.source_revision = source_revision
        self.projects = self.root / "projects"
        self.config = self.root / "cli.yml"
        self.root_owned = False
        self.fixture = None
        self.process = None
        self.pg_bin = None
        self.pg_url = None
        self.log = None
        self.checks = []
        self.state_checks = []
        self.secrets = []
        self.provenance = {"requested_revision": source_revision, "python_version": platform.python_version(),
                           "pyyaml_version": version("PyYAML")}
        self.cleanup_errors = []
        self.closed = False
        self.host_env = {key: os.environ[key] for key in (
            "PATH", "LANG", "LC_ALL", "LC_CTYPE", "TZ", "TMPDIR", "LD_LIBRARY_PATH", "GOMAXPROCS", "GOMEMLIMIT",
        ) if key in os.environ}

    def prepare(self):
        self.root.mkdir(parents=True, exist_ok=False, mode=0o700)
        self.root_owned = True
        self.provenance["source_before"] = source_metadata(self.source_directory)
        if not self.provenance["source_before"]["clean"] or self.provenance["source_before"]["revision"] != self.source_revision:
            raise RuntimeError("commit the fixture sources first and supply that clean full Git revision")
        self.provenance["manager"] = binary_metadata(self.manager, self.source_revision, self.host_env)
        self.provenance["cli"] = binary_metadata(self.cli_binary, self.source_revision, self.host_env)
        for name, allowed in (("manager", {"exclude_frontend"}), ("cli", set())):
            tags = set(filter(None, re.split(r"[,\s]+", self.provenance[name]["build"].get("-tags", ""))))
            if tags - allowed:
                raise RuntimeError(f"{name} contains unqualified build tags; use a normal authenticated build")
        self.projects.mkdir()
        self.fixture = DockerFixture()
        self.port = free_port()
        self.base = f"http://127.0.0.1:{self.port}"
        self.api_key = "arc_" + secrets.token_hex(32)
        admin_password, encryption_key = "Aa9!" + secrets.token_urlsafe(32), "hex:" + secrets.token_hex(32)
        self.secrets.extend((self.api_key, admin_password, encryption_key, encryption_key.removeprefix("hex:")))
        self.log = (self.root / "manager.log").open("w")
        with os.fdopen(os.open(self.config, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as config:
            config.write(f"server_url: {self.base}\napi_key: {self.api_key}\nlog_level: error\n")
        self.http = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
        docker_config = self.root / "docker-config"
        docker_config.mkdir()
        self.env = dict(self.host_env)
        proxy = f"http://127.0.0.1:{self.fixture.server.server_port}"
        self.env.update({
            "ARCANE_ENVIRONMENT": "test", "ARCANE_LISTEN": "127.0.0.1", "ARCANE_PORT": str(self.port),
            "ARCANE_ACTOR_PORT": str(free_port()), "ARCANE_APP_URL": self.base,
            "ARCANE_PROJECTS_DIRECTORY": str(self.projects), "ARCANE_TEMPLATES_DIRECTORY": str(self.root / "templates"),
            "ARCANE_GIT_WORK_DIR": str(self.root / "git-work"),
            "ARCANE_SWARM_STACK_SOURCES_DIRECTORY": str(self.root / "swarm"),
            "ARCANE_BUILDS_DIRECTORY": str(self.root / "builds"), "ARCANE_DISK_USAGE_PATH": str(self.projects),
            "ARCANE_DATABASE_URL": f"file:{self.root / 'manager.db'}?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_txlock=immediate",
            "ARCANE_DEFAULT_ADMIN_USERNAME": "hosting-fixture", "ARCANE_DEFAULT_ADMIN_PASSWORD": admin_password,
            "ARCANE_ADMIN_STATIC_API_KEY": self.api_key, "ARCANE_ENCRYPTION_KEY": encryption_key,
            "ARCANE_LOG_LEVEL": "warn", "DOCKER_HOST": f"tcp://127.0.0.1:{self.fixture.server.server_port}",
            "DOCKER_CONFIG": str(docker_config), "DOCKER_CONTEXT": "",
            "ARCANE_ANALYTICS_ENABLED": "false", "ARCANE_POLLING_ENABLED": "false",
            "ARCANE_UPDATE_CHECK_ENABLED": "false", "ARCANE_IMAGE_EVENT_WATCHER_ENABLED": "false",
            "ARCANE_FEATURE_VULNERABILITY_MANAGEMENT_ENABLED": "false", "ARCANE_VULNERABILITY_THREAT_INTEL_ENABLED": "false",
            "OTEL_SDK_DISABLED": "true", "HTTP_PROXY": proxy, "HTTPS_PROXY": proxy, "ALL_PROXY": proxy,
            "NO_PROXY": "127.0.0.1,localhost,::1", "NO_COLOR": "1",
        })

    def enable_postgres(self, binary_directory, share_directory):
        self.pg_bin = Path(binary_directory).resolve()
        pgdata = self.root / "pgdata"
        pg_version = subprocess.run([str(self.pg_bin / "postgres"), "--version"], env=self.host_env,
                                    capture_output=True, text=True, check=True, timeout=15).stdout.strip()
        self.provenance["postgresql"] = {
            "version": pg_version, "psycopg_version": version("psycopg"),
            "binary_sha256": {name: file_sha256(self.pg_bin / name) for name in ("postgres", "initdb", "pg_ctl")},
            "bootstrap_sha256": file_sha256(Path(share_directory).resolve() / "postgres.bki"),
        }
        port = free_port()
        with (self.root / "postgresql-init.log").open("w") as log:
            subprocess.run([str(self.pg_bin / "initdb"), "-D", str(pgdata), "-L", str(Path(share_directory).resolve()),
                            "--auth-local=trust", "--auth-host=trust", "--encoding=UTF8", "--locale=C", "--username=hosting_test"],
                           env=self.host_env, stdout=log, stderr=subprocess.STDOUT, check=True, timeout=60)
            subprocess.run([str(self.pg_bin / "pg_ctl"), "-D", str(pgdata), "-l", str(self.root / "postgresql.log"),
                            "-o", f"-h 127.0.0.1 -p {port} -c unix_socket_directories=''", "-w", "-t", "30", "start"],
                           env=self.host_env, stdout=log, stderr=subprocess.STDOUT, check=True, timeout=40)
        self.pg_url = f"postgresql://hosting_test@127.0.0.1:{port}/postgres?sslmode=disable"
        self.env["ARCANE_DATABASE_URL"] = self.pg_url

    def start(self):
        if self.process is not None and self.process.poll() is None:
            raise RuntimeError("the owned manager is already running")
        started = time.monotonic()
        self.process = subprocess.Popen([self.manager], cwd=self.root, env=self.env, stdout=self.log, stderr=subprocess.STDOUT)
        # Francis retains a crashed host lease for 150 seconds and allows 180 seconds for its startup.
        deadline = started + 210
        startup = {"timeout_seconds": 210, "ready": False, "elapsed_seconds": None}
        self.provenance.setdefault("manager_startups", []).append(startup)
        unauthorized = 0
        while time.monotonic() < deadline:
            startup["elapsed_seconds"] = round(time.monotonic() - started, 3)
            if self.process.poll() is not None:
                raise RuntimeError(f"manager exited {self.process.returncode}; see {self.log.name}")
            try:
                status, _ = self.api("GET", "/api/agents/0/projects/hosting/capacity")
                if status == 200:
                    startup.update({"ready": True, "elapsed_seconds": round(time.monotonic() - started, 3)})
                    return
                unauthorized = unauthorized + 1 if status == 401 else 0
                if unauthorized >= 5:
                    raise RuntimeError(f"fixture administrator authentication failed; see {self.log.name}")
            except (urllib.error.URLError, TimeoutError, ConnectionError):
                pass
            time.sleep(0.25)
        raise RuntimeError(f"manager startup timeout; see {self.log.name}")

    def stop(self, *, abruptly=False):
        if self.process is not None and self.process.poll() is None:
            if abruptly:
                self.process.kill()
            else:
                self.process.terminate()
            try:
                self.process.wait(timeout=15)
            except subprocess.TimeoutExpired:
                self.process.kill()
                self.process.wait(timeout=5)

    def api(self, method, path, body=None, api_key=None, bearer=None):
        request_path = urllib.parse.urlsplit(path).path
        read_only = (method == "POST" and (request_path.endswith("/application/plan") or
                     re.search(r"/application/operations/[^/]+/check$", request_path))) or (
                     method == "GET" and re.search(r"/application/operations(?:/[^/]+)?$", request_path))
        before = self.state_snapshot() if read_only else None
        data = None if body is None else json.dumps(body).encode()
        if bearer is not None:
            key = bearer
        elif api_key is None:
            key = self.api_key
        else:
            key = api_key
        if key and key not in self.secrets:
            self.secrets.append(key)
        headers = {"Content-Type": "application/json"}
        if bearer is not None:
            headers["Authorization"] = "Bearer " + bearer
        else:
            headers["X-Api-Key"] = key
        req = urllib.request.Request(self.base + path, data=data, method=method,
                                     headers=headers)
        try:
            response = self.http.open(req, timeout=40)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            raw = response.read()
            result = response.status, json.loads(raw) if raw else None
        if before is not None:
            self.record_read_only(f"API {method} {path.rsplit('/application/', 1)[-1]} HTTP {result[0]}", before)
        return result

    def request(self, method, path, body=None, expected=200):
        status, response = self.api(method, path, body)
        if status != expected:
            details = self.redact(json.dumps(response))
            raise AssertionError(f"{method} {path}: expected {expected}, got {status}: {details}")
        return response.get("data", response) if isinstance(response, dict) else response

    def create_project(self, name, compose):
        boundary = "hosting-" + secrets.token_hex(16)
        parts = []
        for key, value in {"project": {"name": name, "composeContent": compose}, "manifest": {"fileChanges": []}}.items():
            parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"\r\nContent-Type: application/json\r\n\r\n{json.dumps(value)}\r\n')
        parts.append(f"--{boundary}--\r\n")
        req = urllib.request.Request(self.base + "/api/agents/0/projects", data="".join(parts).encode(), method="POST",
                                     headers={"Content-Type": f"multipart/form-data; boundary={boundary}", "X-Api-Key": self.api_key})
        try:
            with self.http.open(req, timeout=40) as response:
                result = json.load(response)
        except urllib.error.HTTPError as error:
            raise AssertionError(f"project creation: {error.code}: {self.redact(error.read().decode())}") from None
        return result["data"]

    def cli(self, *args):
        return json.loads(self.cli_command(*args).stdout)

    def cli_command(self, *args, json_output=True, expected_success=True):
        read_only = args[:3] == ("projects", "spaces", "application") and len(args) > 3 and args[3] in {"plan", "list", "get", "check"}
        before = self.state_snapshot() if read_only else None
        flags = ["--json"] if json_output else []
        result = subprocess.run([self.cli_binary, "--config", str(self.config), "--agent", "0", "--no-color", *flags, *args],
                                env=self.env, capture_output=True, text=True, timeout=45)
        if before is not None:
            self.record_read_only(f"CLI {args[3]} exit {result.returncode}", before)
        if (result.returncode == 0) != expected_success:
            raise AssertionError(self.redact(f"CLI {' '.join(args)} exited {result.returncode}: {result.stderr}"))
        return result

    def redact(self, text):
        for secret in self.secrets:
            text = text.replace(secret, "<redacted-test-secret>")
        return re.sub(r"arc_[A-Za-z0-9_-]+", "<redacted-test-key>", text)

    def state_snapshot(self):
        with self.fixture.lock:
            mutations = copy.deepcopy(self.fixture.mutations)
        values = {"ledger": self.ledger(), "files": files_snapshot(self.projects),
                  "docker_mutations": mutations}
        return {key + "_sha256": hashlib.sha256(json.dumps(value, sort_keys=True, default=str).encode()).hexdigest()
                for key, value in values.items()}

    def record_read_only(self, label, before):
        after = self.state_snapshot()
        self.state_checks.append({"operation": label, "before": before, "after": after, "unchanged": before == after})
        if before != after:
            raise AssertionError(label + " changed the hosting ledger, project files or Docker mutations")

    @contextmanager
    def database(self):
        if self.pg_url:
            import psycopg

            with psycopg.connect(self.pg_url) as connection:
                yield connection
            return
        with closing(sqlite3.connect(self.root / "manager.db")) as connection:
            connection.execute("PRAGMA foreign_keys = ON")
            with connection:
                yield connection

    def ledger(self):
        with self.database() as connection:
            return {table: connection.execute(f"SELECT * FROM {table} ORDER BY id" if table != "hosting_space_projects"
                                              else f"SELECT * FROM {table} ORDER BY project_id").fetchall()
                    for table in HOSTING_TABLES}

    def check(self, name, condition):
        if not condition:
            raise AssertionError(name)
        self.checks.append(name)
        print(f"PASS {name}", flush=True)

    def close(self):
        if self.closed or not self.root_owned:
            return self.cleanup_errors
        self.closed = True

        def attempt(label, operation):
            try:
                operation()
            except Exception as error:
                self.cleanup_errors.append(self.redact(f"{label}: {type(error).__name__}: {error}"))

        def stop_postgres():
            if not self.pg_bin or not (self.root / "pgdata" / "postmaster.pid").exists():
                return
            with (self.root / "postgresql-stop.log").open("w") as log:
                for mode in ("fast", "immediate"):
                    try:
                        subprocess.run([str(self.pg_bin / "pg_ctl"), "-D", str(self.root / "pgdata"),
                                        "-m", mode, "-w", "-t", "15", "stop"], env=self.host_env,
                                       stdout=log, stderr=subprocess.STDOUT, check=True, timeout=20)
                        return
                    except (subprocess.CalledProcessError, subprocess.TimeoutExpired):
                        if mode == "immediate" and (self.root / "pgdata" / "postmaster.pid").exists():
                            raise

        def finish_provenance():
            self.provenance["source_after"] = source_metadata(self.source_directory)
            if self.provenance.get("source_before") != self.provenance["source_after"]:
                raise RuntimeError("source checkout changed during qualification")
            for name, binary in (("manager", self.manager), ("cli", self.cli_binary)):
                if name in self.provenance:
                    unchanged = file_sha256(binary) == self.provenance[name]["sha256"]
                    self.provenance[name]["unchanged_after_run"] = unchanged
                    if not unchanged:
                        raise RuntimeError(f"{name} binary changed during qualification")

        attempt("remove temporary CLI credentials", lambda: self.config.unlink(missing_ok=True))
        if self.fixture is not None:
            attempt("release Docker response barriers", self.fixture.release_gates)
        attempt("stop manager", self.stop)
        if self.fixture is not None:
            attempt("stop Docker fixture", self.fixture.close)
        if self.log is not None:
            attempt("close manager log", self.log.close)
        attempt("stop private PostgreSQL", stop_postgres)
        for log in self.root.glob("*.log"):
            attempt("redact " + log.name, lambda log=log: log.write_text(self.redact(log.read_text(errors="replace"))))
        attempt("verify source and binary provenance", finish_provenance)
        fixture_state = self.fixture.snapshot() if self.fixture else {}
        if fixture_state.get("unhandled"):
            self.cleanup_errors.append("Docker fixture received unsupported operations or blocked outbound HTTP, including shutdown")
        manifest = {"checks": self.checks, "assertions": len(self.checks), "provenance": self.provenance,
                    "read_only_state_checks": self.state_checks, "cleanup_errors": self.cleanup_errors,
                    "docker_mutations": fixture_state.get("mutations", []),
                    "docker_requests": fixture_state.get("requests", []),
                    "docker_request_counts": fixture_state.get("request_counts", {}),
                    "docker_response_gates": fixture_state.get("response_gates", []),
                    "docker_maximum_active_updates": fixture_state.get("maximum_active_updates", {}),
                    "fixture_unhandled": fixture_state.get("unhandled", []),
                    "database": "PostgreSQL" if self.pg_bin else "SQLite",
                    "scope": "real manager and CLI, simulated loopback Docker API; no kernel quota qualification",
                    "network_scope": "external HTTP denied through the fixture proxy; telemetry and remote background checks disabled; no network namespace isolation"}
        attempt("write evidence manifest", lambda: (self.root / "evidence.json").write_text(self.redact(json.dumps(manifest, indent=2)) + "\n"))
        return self.cleanup_errors
