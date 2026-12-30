"""Drive bex sandboxes with the unmodified Render Python SDK (w32/m284).

Walks every sandbox method of the sync client, the async client's core path,
the generated execution, stop, image-list and credential calls, and every
typed error a situation on bex can raise (the `codes` of
lego/backend/internal/sandbox/testdata/sdk-v1.18.0-contract.json; w22/033,
w22/052).
Each step prints `PASS <step>` or `FAIL <step>: <error>`; the exit status is
the number of failed steps. Every sandbox, group, image and project it creates
is removed at the end. The shared filesystem it mounts (SHARED_FS_NAME) stays:
Render has no delete, so every run reuses the one name in the fixture
workspace, and removes the files it wrote there.
Reads RENDER_API_KEY (a bex bearer token), RENDER_WORKSPACE_ID, BEX_API_URL
(the bare origin; the SDK appends /v1 itself) and, optionally,
SDK_COMPAT_IMAGE (a public linux/amd64 Alpine image to import, whose WORKDIR
is SDK_COMPAT_IMAGE_WORKDIR), SDK_COMPAT_USER_IMAGE (a public linux/amd64
image whose config names a USER), SDK_COMPAT_SUSPEND (set to also wait out an
idle suspension, about six minutes, and resume), and SDK_COMPAT_PORTS_DIAL
(host:port to dial a public sandbox URL at, for a dev stack whose sandbox
hosts do not resolve; its certificate is then not checked). The audit-log
steps page both audit-log lists over the run's window (w22/m903), which holds
an environment isolation change (w22/060); audit logs and isolation need a Pro
workspace or higher, as on Render. The organization's list needs
SDK_COMPAT_ORG_ID and SDK_COMPAT_ORG_API_KEY, one of that organization's
audit-log keys, and is skipped without them. The service-events step pages
list_events for every service in the workspace over the last 29 days
(w22/m984).
"""

import asyncio
import datetime
import json
import os
import secrets
import socket
import ssl
import statistics
import sys
import tempfile
import threading
import time
import traceback
import urllib.error
import urllib.parse
import urllib.request
import warnings

import render.client.util as client_util
import render.sandbox.api as sandbox_api_async
import render.sandbox.api_sync as sandbox_api_sync
from render import Render, RenderAsync
from render.client.errors import ClientError, RenderError
# render.sandbox is the supported path since SDK v1.10.0
# (render.experimental.sandbox is deprecated there; w22/m445).
from render.sandbox import (
    CredentialInjection,
    CredentialNotFoundError,
    ImageInUseError,
    ImageNotFoundError,
    ImageNotReadyError,
    PortLimitExceededError,
    PortNotExposedError,
    SandboxEndedError,
    SandboxExecExit,
    SandboxExecOutput,
    SandboxFileNotFoundError,
    SandboxGroupDefaultNotDeletableError,
    SandboxNotFoundError,
    SharedFilesystemMount,
    SnapshotNotFoundError,
    SnapshotNotReadyError,
)
from render.public_api.api.audit_logs import list_organization_audit_logs, list_owner_audit_logs
from render.public_api.api.projects_environments import create_project, delete_project, update_environment
from render.public_api.api.sandboxes import (
    create_sandbox_group_credential,
    delete_sandbox_group_credential,
    list_sandbox_builds,
    list_sandbox_executions,
    list_sandbox_group_credential_versions,
    list_sandbox_group_credentials,
    restore_sandbox_group_credential,
    retrieve_sandbox_group_credential,
    retrieve_sandbox_execution,
    stop_sandbox_execution,
    update_sandbox_group_credential,
)
from render.public_api.api.services import list_events
from render.public_api.models import (
    EnvironmentPATCHInput,
    ProjectPOSTEnvironmentInput,
    ProjectPOSTInput,
    SandboxCredentialCreate,
    SandboxCredentialInjection,
    SandboxCredentialInjectionType,
    SandboxCredentialRestore,
    SandboxCredentialUpdate,
    ServiceEventType,
)

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))  # hosting.py; python -I leaves the script's directory off sys.path
from hosting import ZuluTime  # noqa: E402

failures = 0
created = []
groups = []
projects = []
run = secrets.token_hex(3)
# The audit-log steps read the rows from here on, with a margin for clock skew.
started = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(minutes=1)
# The imported image has a WORKDIR it holds, so its sandbox shows where a
# custom image's commands start (w3/m761): caddy's is /srv, on Alpine.
image_source = os.environ.get("SDK_COMPAT_IMAGE", "docker.io/library/caddy:2-alpine")
image_workdir = os.environ.get("SDK_COMPAT_IMAGE_WORKDIR", "/srv")
image_name = f"sdk-compat-{run}"
# A second image names a USER and a TLS variable of its own
# (w3-routine/m765): Render ignores the first ("All commands you execute in a
# sandbox start as root") and overrides the second at boot. curl's image is
# USER curl_user (uid 100) with ENV CURL_CA_BUNDLE=/cacert.pem.
user_image_source = os.environ.get("SDK_COMPAT_USER_IMAGE", "docker.io/curlimages/curl:8.11.1")
missing_snapshot = "snp-d0000000000000000000"
missing_sandbox = "sbx-d0000000000000000000"
missing_image = "sbb-d0000000000000000000"
# The fixture workspace's one shared filesystem (w6/m888): an SFS cannot be
# deleted, so every run, of either SDK, mounts this name.
SHARED_FS_NAME = "sdk-compat-sfs"


def step(name, fn):
    global failures
    try:
        detail = fn()
        print(f"PASS {name}" + (f" ({detail})" if detail else ""), flush=True)
    except Exception as exc:  # noqa: BLE001 - every failure is a grade
        failures += 1
        print(f"FAIL {name}: {type(exc).__name__}: {exc}", flush=True)
        if os.environ.get("SDK_COMPAT_TRACE"):
            traceback.print_exc()


def raises(error_class, fn, code=None):
    """The call must raise error_class, with code when one is given; returns
    what it said."""
    try:
        fn()
    except error_class as exc:
        assert code is None or exc.code == code, (exc.code, str(exc))
        return f"{type(exc).__name__}: {exc}"
    raise AssertionError(f"expected {error_class.__name__}")


render = Render(base_url=os.environ["BEX_API_URL"])
sandboxes = render.sandboxes
owner = os.environ["RENDER_WORKSPACE_ID"]
state = {"name": f"sdk-compat-py-{run}"}


def write(path, text):
    with open(path, "w") as f:
        f.write(text)


def read(path):
    with open(path) as f:
        return f.read()


def round_trip(sandbox_id, remote_path, text):
    """copy_to then copy_from one file; the bytes must come back unchanged."""
    with tempfile.TemporaryDirectory() as tmp:
        write(os.path.join(tmp, "in"), text)
        sandboxes.copy_to(sandbox_id, os.path.join(tmp, "in"), remote_path)
        sandboxes.copy_from(sandbox_id, remote_path, os.path.join(tmp, "out"))
        got = read(os.path.join(tmp, "out"))
    assert got == text, got


def run_command(sandbox_id, command):
    out, code = [], None
    for event in sandboxes.exec(sandbox_id, command):
        if isinstance(event, SandboxExecOutput):
            out.append(event.data)
        elif isinstance(event, SandboxExecExit):
            code = event.exit_code
    return "".join(out), code


# --- error metadata and the connectHost warm-up (w2/m1159, Python v1.15.0) ---

API_ORIGIN = urllib.parse.urlsplit(os.environ["BEX_API_URL"])
# Production's edge refuses urllib's default User-Agent with 403 (Cloudflare
# error 1010, ADR006 § Edge), so the harness's own requests name themselves.
HARNESS_UA = {"User-Agent": "bex-render-sdk-compat"}
EDGE = API_ORIGIN.hostname not in ("localhost", "127.0.0.1", "::1")
# Each error response's headers, as the SDK read them, and each warm-up the SDK
# sent: the metadata steps compare an error with its own response.
seen_headers = []
warmups = []
skip_warmup = False


def _record_error_context(original):
    def read(headers):
        seen_headers.append(headers)
        del seen_headers[:-50]
        return original(headers)

    return read


sandbox_api_sync.error_context = _record_error_context(sandbox_api_sync.error_context)
sandbox_api_async.error_context = _record_error_context(sandbox_api_async.error_context)
# A refusal with no typed class (a 400 such as invalid_idle_timeout_seconds) is
# raised by the client's generic handler, which reads its own copy.
client_util.error_context = _record_error_context(client_util.error_context)


def request_id_header(headers):
    """The header an answer's request id is read from, as the SDK reads it:
    render-request-id, or rndr-id when it has none (w6/m1153)."""
    return "render-request-id" if headers.get("render-request-id") else "rndr-id"


def request_id_of(exc):
    """exc's request_id is its own response's request id, and through the edge
    it is never empty. Returns which header carried it."""
    headers = seen_headers[-1]
    header = request_id_header(headers)
    want = headers.get(header)
    assert exc.request_id == want, (exc.request_id, want)
    assert not EDGE or want, "bex answered no request id through the edge"
    return f"request_id from {header}" if want else "no edge, so no request_id"

_warm_connect_host = sandbox_api_sync.warm_connect_host


def _record_warm_connect_host(proxy, host):
    if skip_warmup:
        return
    warmups.append(host)
    _warm_connect_host(proxy, host)


sandbox_api_sync.warm_connect_host = _record_warm_connect_host


def connect_host_and_warmup():
    base = os.environ["BEX_API_URL"]
    headers = {"Authorization": f"Bearer {os.environ['RENDER_API_KEY']}", "Content-Type": "application/json", **HARNESS_UA}

    def call(method, path, body=None):
        request = urllib.request.Request(base + path, method=method, headers=headers, data=body and body.encode())
        with urllib.request.urlopen(request, timeout=60) as response:
            return response.status, response.read()

    box = sandboxes.create(plan="1c-2g", timeout_seconds=300, network_policy="deny-all", wait=True)
    created.append(box.id)
    _, raw = call("GET", f"/v1/sandboxes/{box.id}?ownerId={owner}")
    detail = json.loads(raw)
    assert detail.get("connectHost") == API_ORIGIN.netloc, (detail.get("connectHost"), API_ORIGIN.netloc)
    _, raw = call("POST", f"/v1/sandboxes/{box.id}/runs/stream/token?ownerId={owner}", '{"command":"true"}')
    minted = json.loads(raw)
    assert urllib.parse.urlsplit(minted["uri"]).netloc == detail["connectHost"], (minted["uri"], detail["connectHost"])
    # No credential, no body.
    with urllib.request.urlopen(urllib.request.Request(base + "/warmup", headers=HARNESS_UA), timeout=60) as bare:
        assert bare.status == 204 and bare.read() == b"", bare.status
    assert detail["connectHost"] in warmups, warmups
    return f"connectHost {detail['connectHost']}; the SDK sent {len(warmups)} warm-ups"


def request_id_of_a_404():
    try:
        sandboxes.from_id(missing_sandbox)
    except SandboxNotFoundError as exc:
        said = request_id_of(exc)
        # bex sends RateLimit-* on every answer, so a 404 carries the state too, and no Retry-After.
        assert exc.retry_after is None and exc.rate_limit is not None and exc.rate_limit.limit > 0, (exc.retry_after, exc.rate_limit)
        return said
    raise AssertionError("expected SandboxNotFoundError")


def connect_uri_request_id():
    # The data plane: a connect URI refuses a token it did not mint, before any
    # sandbox lookup, and that answer carries the request id as an API answer
    # does (w6/m1153). The SDK reads these headers from a refused run too.
    uri = f"{os.environ['BEX_API_URL']}/v1/sandboxes/{missing_sandbox}/runs/exe-d0000000000000000000/stream"
    request = urllib.request.Request(uri, method="POST", data=b'{"command":"true"}', headers={
        "Authorization": "Bearer not-a-connect-token", "Content-Type": "application/json", **HARNESS_UA})
    try:
        urllib.request.urlopen(request, timeout=60).close()
    except urllib.error.HTTPError as refused:
        status, headers = refused.code, refused.headers
    else:
        raise AssertionError("a connect URI accepted a token it never minted")
    assert status == 401, status
    header = request_id_header(headers)
    assert not EDGE or headers.get(header), "the connect URI answered no request id through the edge"
    return f"401 with a request id from {header}" if EDGE else "401; no edge, so no request id"


def first_exec(warm):
    global skip_warmup
    skip_warmup = not warm
    start = time.perf_counter()
    box = sandboxes.create(plan="1c-2g", timeout_seconds=300, network_policy="deny-all", wait=True)
    created.append(box.id)
    running = time.perf_counter()
    _, code = run_command(box.id, "true")
    done = time.perf_counter()
    skip_warmup = False
    sandboxes.terminate(box.id)
    created.remove(box.id)
    assert code == 0, code
    return (done - start) * 1000, (done - running) * 1000


def first_exec_timings():
    runs = {True: [], False: []}
    for _ in range(3):
        runs[True].append(first_exec(True))
        runs[False].append(first_exec(False))

    def show(label, xs):
        return f"{label} create->exec {statistics.median(x[0] for x in xs):.0f} ms, exec {statistics.median(x[1] for x in xs):.0f} ms"

    return f"median of 3: {show('warm-up', runs[True])}; {show('none', runs[False])}"


def rate_limit_metadata():
    # Render's smallest sandbox budget is snapshot capture, 10 a minute per
    # user (the read budget is 20,000 since w41/010); the limiter charges it
    # before the route runs, so captures of a sandbox that does not exist run
    # it down and create nothing.
    limited = None
    for _ in range(30):
        try:
            sandboxes.snapshots.create(missing_sandbox, kind="filesystem")
        except ClientError as exc:
            if exc.status_code == 429:
                limited = exc
                break
    assert limited is not None, "no 429 in 30 captures"
    assert isinstance(limited.retry_after, int) and limited.retry_after >= 0, limited.retry_after
    rate = limited.rate_limit
    assert rate is not None and rate.limit > 0 and rate.remaining == 0, rate
    assert not EDGE or limited.request_id, "no request id on the 429"
    time.sleep(limited.retry_after + 1)
    return f"retry_after {limited.retry_after} s, rate_limit {rate}"


# --- one sandbox in the default group -------------------------------------


def create():
    box = sandboxes.create(
        name=state["name"],
        plan="1c-2g",
        timeout_seconds=1800,
        idle_timeout_seconds=300,
        network_policy="deny-all",
        env={"SDK_COMPAT_ENV": "env-ok"},
    )
    created.append(box.id)
    state["id"] = box.id
    assert box.name == state["name"], box.name
    assert (box.plan, box.timeout_seconds, box.idle_timeout_seconds) == ("1c-2g", 1800, 300), box
    assert box.network_policy.type == "deny-all", box.network_policy
    return box.id


def wait():
    box = sandboxes.wait_until_running(state["id"])
    assert box.status == "running", box.status
    return box.status


def get():
    box = sandboxes.from_id(state["id"])
    assert box.id == state["id"] and box.name == state["name"], box
    assert box.created_at and box.sandbox_group_id, box
    state["default_group"] = box.sandbox_group_id
    return f"region={box.region}"


def listed():
    page = sandboxes.list(limit=100)
    ids = [item.id for item in page.sandboxes]
    assert state["id"] in ids, ids
    return f"{len(ids)} listed"


def list_status():
    running = [b.id for b in sandboxes.list(status="running").sandboxes]
    ended = [b.id for b in sandboxes.list(status=["terminated"]).sandboxes]
    assert state["id"] in running and state["id"] not in ended, (running, ended)
    return "running includes it, terminated does not"


def list_name():
    ids = [b.id for b in sandboxes.list(name=state["name"]).sandboxes]
    assert ids == [state["id"]], ids
    return "exact match"


def exec_output():
    out, code = run_command(state["id"], "printf sdk-ok; echo err >&2; exit 3")
    assert "sdk-ok" in out and code == 3, (out, code)
    return "exit 3"


def tmp_empty():
    # Render puts nothing of its own in a sandbox's /tmp (w4/m1209, ADR104 D4).
    # It runs before any step that copies a file there.
    out, code = run_command(state["id"], "ls -A /tmp")
    assert (out, code) == ("", 0), (out, code)
    return "no entry"


def exec_env():
    out, code = run_command(state["id"], 'printf %s "$SDK_COMPAT_ENV"; printf " %s" "$HOME"; printf " %s" "$PWD"')
    assert code == 0 and out.startswith("env-ok "), (out, code)
    # The default image starts a command in /root, its home directory.
    _, home, cwd = out.split(" ")
    assert cwd == "/root" and home == cwd, (out, code)
    return out


def exec_quiet():
    # Longer than the SDK's 45 s read timeout: it lives only on keep-alives.
    started = time.monotonic()
    out, code = run_command(state["id"], "sleep 50; printf done")
    assert out == "done" and code == 0, (out, code)
    return f"{time.monotonic() - started:.0f}s"


def files():
    round_trip(state["id"], "/tmp/sdk-compat.txt", "payload-1\n")
    return "round trip"


def files_relative():
    round_trip(state["id"], "sdk-compat-rel.txt", "relative\n")
    # A relative path resolves from the directory a command starts in.
    out, code = run_command(state["id"], "cat sdk-compat-rel.txt")
    assert (out, code) == ("relative\n", 0), (out, code)
    return "from the starting directory"


def files_directory():
    with tempfile.TemporaryDirectory() as tmp:
        tree = os.path.join(tmp, "tree")
        os.makedirs(os.path.join(tree, "sub"))
        write(os.path.join(tree, "sub", "a.txt"), "a\n")
        os.symlink("sub/a.txt", os.path.join(tree, "link"))
        sandboxes.copy_to(state["id"], tree, "/tmp/sdk-compat-tree")
        back = os.path.join(tmp, "back")
        sandboxes.copy_from(state["id"], "/tmp/sdk-compat-tree", back)
        root = back if os.path.exists(os.path.join(back, "sub")) else os.path.join(back, "sdk-compat-tree")
        assert read(os.path.join(root, "sub", "a.txt")) == "a\n"
        assert os.readlink(os.path.join(root, "link")) == "sub/a.txt"
    return "file and symlink"


def missing_file():
    with tempfile.TemporaryDirectory() as tmp:
        return raises(
            SandboxFileNotFoundError,
            lambda: sandboxes.copy_from(state["id"], "/tmp/does-not-exist-sdk", os.path.join(tmp, "x")),
        )


def file_command_fails(fn, said):
    """A file helper whose command failed raises a plain RenderError (no API
    error class) saying said."""
    try:
        fn()
    except RenderError as exc:
        assert type(exc) is RenderError and str(exc).startswith(said), (type(exc).__name__, str(exc))
        return
    raise AssertionError(f"expected RenderError: {said}")


def file_helpers():
    # v1.17.0: stat, listdir, rename and rm run GNU stat, find, mv and rm
    # through exec (the contract's fileHelpers), which the default image has.
    sid, base = state["id"], f"/tmp/sdk-compat-fs-py-{run}"
    out, code = run_command(
        sid,
        f"mkdir -p {base}/dir/sub && printf 12345 > {base}/dir/f.txt && touch {base}/dir/.hidden"
        f" && ln -s f.txt {base}/dir/link && ln -s missing {base}/dir/broken && printf abc > sdk-compat-fs-py-{run}",
    )
    assert code == 0, (out, code)
    st = sandboxes.stat(sid, f"{base}/dir/f.txt")
    assert (st.type, st.size, st.mode & 0o170000) == ("file", 5, 0o100000), st
    skew = abs((datetime.datetime.now(datetime.timezone.utc) - st.modified_at).total_seconds())
    assert skew < 900, st.modified_at
    assert sandboxes.stat(sid, f"{base}/dir/").type == "directory"
    # The final symlink is not followed, so a broken one still reads.
    assert [sandboxes.stat(sid, f"{base}/dir/{n}").type for n in ("link", "broken")] == ["symlink", "symlink"]
    assert sandboxes.stat(sid, f"sdk-compat-fs-py-{run}").size == 3, "a relative path"
    names = sorted(sandboxes.listdir(sid, f"{base}/dir"))
    assert names == [".hidden", "broken", "f.txt", "link", "sub"], names
    sandboxes.rename(sid, f"{base}/dir/f.txt", f"{base}/dir/sub/g.txt")
    assert sandboxes.listdir(sid, f"{base}/dir/sub") == ["g.txt"]
    file_command_fails(lambda: sandboxes.stat(sid, f"{base}/dir/f.txt"), "Sandbox file operation failed (exit code 1)")
    file_command_fails(lambda: sandboxes.listdir(sid, f"{base}/dir/link"), "Sandbox file operation failed (exit code 1)")
    file_command_fails(lambda: sandboxes.rm(sid, f"{base}/dir"), "Failed to remove sandbox path")
    sandboxes.rm(sid, f"{base}/dir/sub/g.txt")
    sandboxes.rm(sid, f"sdk-compat-fs-py-{run}")
    sandboxes.rm(sid, base, recursive=True)
    file_command_fails(lambda: sandboxes.listdir(sid, base), "Sandbox file operation failed (exit code 1)")
    return "stat of a file, directory, symlink, broken symlink and relative path; listdir with a hidden entry; rename; rm and rm(recursive=True)"


def executions():
    resp = list_sandbox_executions.sync_detailed(state["id"], client=sandboxes.client, owner_id=owner, limit=5)
    assert resp.status_code == 200, (resp.status_code, resp.content[:200])
    items = resp.parsed
    assert isinstance(items, list) and items, items
    newest = items[0].execution
    one = retrieve_sandbox_execution.sync_detailed(state["id"], newest.id, client=sandboxes.client, owner_id=owner)
    assert one.status_code == 200 and one.parsed.id == newest.id, (one.status_code, one.content[:200])
    return f"{len(items)} listed, newest {newest.type_.value}/{newest.operation.value}"


def stop_execution():
    # v1.14.0's generated stop_sandbox_execution: a running command stops and
    # its stream ends, the sandbox keeps running, and a second stop of the
    # ended command is the same 204 (Render's stop is idempotent).
    marker = f"sdk-compat-stop-{run}"
    ran = {}

    def long_command():
        try:
            ran["out"], ran["code"] = run_command(state["id"], f"printf {marker}; sleep 300; printf late")
        except Exception as exc:  # noqa: BLE001 - reported by the step
            ran["error"] = exc

    thread = threading.Thread(target=long_command, daemon=True)
    thread.start()
    target, deadline = None, time.monotonic() + 60
    while target is None:
        assert time.monotonic() < deadline, "the command never listed as a running execution"
        time.sleep(1)
        resp = list_sandbox_executions.sync_detailed(state["id"], client=sandboxes.client, owner_id=owner, limit=10)
        assert resp.status_code == 200, (resp.status_code, resp.content[:200])
        for item in resp.parsed:
            if marker in (item.execution.command or "") and not item.execution.stopped_at:
                target = item.execution.id
    # The record exists from the token mint; a stop before the stream redeems
    # it would keep the command from ever starting instead of stopping it.
    time.sleep(2)

    def stop(when):
        resp = stop_sandbox_execution.sync_detailed(state["id"], target, client=sandboxes.client, owner_id=owner)
        assert resp.status_code == 204 and not resp.content, (when, resp.status_code, resp.content[:200])

    stop("running")
    thread.join(30)
    assert not thread.is_alive(), "the stream did not end within 30 s of the stop"
    stop("ended")
    assert "late" not in ran.get("out", ""), ran
    one = retrieve_sandbox_execution.sync_detailed(state["id"], target, client=sandboxes.client, owner_id=owner)
    assert one.status_code == 200 and one.parsed.stopped_at, (one.status_code, one.content[:200])
    status = sandboxes.from_id(state["id"]).status
    assert status == "running", status
    ended = f"exit {ran['code']}" if "code" in ran else type(ran.get("error")).__name__
    return f"204 twice, stream ended ({ended}), execution stopped, sandbox running"


def idle_timeout_refused():
    # A nonzero idle timeout under 60 s is Render's 400; v1.14.0's ErrorCode
    # names its code, invalid_idle_timeout_seconds, which no class maps, so
    # the SDK raises a ClientError carrying it (REST since the round-11
    # OpenAPI pin, w22/055).
    try:
        box = sandboxes.create(plan="1c-2g", idle_timeout_seconds=59, network_policy="deny-all")
        created.append(box.id)
    except ClientError as exc:
        assert exc.status_code == 400 and exc.code == "invalid_idle_timeout_seconds", (exc.status_code, exc.code, str(exc))
        return f"ClientError 400 code={exc.code}, {request_id_of(exc)}: {exc}"
    raise AssertionError("a 59 s idle timeout was accepted")


def unknown_sandbox():
    said = raises(SandboxNotFoundError, lambda: sandboxes.from_id(missing_sandbox))
    # v1.11.0 added suspend; both document the class for an id never valid.
    raises(SandboxNotFoundError, lambda: sandboxes.terminate(missing_sandbox))
    raises(SandboxNotFoundError, lambda: sandboxes.suspend(missing_sandbox))
    return f"from_id, terminate and suspend: {said}"


# --- a sandbox's public ports (w22/m939) -----------------------------------

# Answers HTTP with the run's token on both ports and, after an upgrade,
# echoes what it reads. The edge copies an upgraded connection's bytes both
# ways, so a bare echo shows the WebSocket path.
PORTS_SERVER = """const http = require("http");
for (const port of [8080, 6080]) {
  const srv = http.createServer((req, res) => res.end("sdk-compat RUN\\n"));
  srv.on("upgrade", (req, sock) => {
    sock.write("HTTP/1.1 101 Switching Protocols\\r\\nUpgrade: websocket\\r\\nConnection: Upgrade\\r\\n\\r\\n");
    sock.on("data", (d) => sock.write(d));
    sock.on("error", () => {});
  });
  srv.listen(port, "0.0.0.0");
}
"""


def dial(url):
    host = urllib.parse.urlsplit(url).hostname
    ctx = ssl.create_default_context()
    target = os.environ.get("SDK_COMPAT_PORTS_DIAL")
    if target:
        name, port = target.rsplit(":", 1)
        addr = (name, int(port))
        ctx.check_hostname = False
        ctx.verify_mode = ssl.CERT_NONE
    else:
        addr = (host, 443)
    return host, ctx.wrap_socket(socket.create_connection(addr, timeout=15), server_hostname=host)


def public_get(url):
    """GET / at a public sandbox URL: (status, body)."""
    host, sock = dial(url)
    with sock:
        sock.sendall(f"GET / HTTP/1.1\r\nHost: {host}\r\nConnection: close\r\n\r\n".encode())
        data = b""
        while chunk := sock.recv(65536):
            data += chunk
    head, _, body = data.partition(b"\r\n\r\n")
    return int(head.split()[1]), body.decode(errors="replace")


def public_echo(url, payload):
    """Upgrade a connection to a public sandbox URL and read the echo back."""
    host, sock = dial(url)
    with sock:
        sock.sendall(
            f"GET / HTTP/1.1\r\nHost: {host}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
            "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n".encode()
        )
        head = sock.recv(4096)
        assert head.startswith(b"HTTP/1.1 101"), head[:120]
        sock.sendall(payload)
        return sock.recv(len(payload))


def until(fn, done, seconds=30):
    """Call fn once a second until done(answer) or seconds pass; returns the
    last answer."""
    deadline = time.time() + seconds
    while True:
        got = fn()
        if done(got) or time.time() > deadline:
            return got
        time.sleep(1)


def ports_create():
    box = sandboxes.create(name=f"sdk-compat-py-ports-{run}", plan="1c-2g", timeout_seconds=900, network_policy="deny-all", expose_ports=[8080])
    created.append(box.id)
    state["ports"] = box.id
    assert [(p.protocol, p.port) for p in box.exposed_ports] == [("tcp", 8080)], box.exposed_ports
    url = box.exposed_ports[0].url
    assert url.startswith(f"https://{box.id}--8080."), url
    state["url"] = url
    box = sandboxes.wait_until_running(box.id)
    assert [p.url for p in box.exposed_ports] == [url], box.exposed_ports
    return url


def ports_read():
    box_id = state["ports"]
    assert [(p.port, p.url) for p in sandboxes.ports.list(box_id)] == [(8080, state["url"])]
    got = sandboxes.ports.get(box_id, 8080)
    assert (got.protocol, got.port, got.url) == ("tcp", 8080, state["url"]), got
    return raises(PortNotExposedError, lambda: sandboxes.ports.get(box_id, 6080), code="port_not_exposed")


def ports_expose():
    box_id = state["ports"]
    first = sandboxes.ports.expose(box_id, 6080)
    again = sandboxes.ports.expose(box_id, 6080)
    assert first.url == again.url and first.url.startswith(f"https://{box_id}--6080."), (first, again)
    state["url6080"] = first.url
    assert [p.port for p in sandboxes.ports.list(box_id)] == [6080, 8080]
    return "a second expose answers the same URL"


def ports_limit():
    box_id = state["ports"]
    extra = list(range(3001, 3009))  # with 6080 and 8080, ten
    for port in extra:
        sandboxes.ports.expose(box_id, port)
    try:
        sandboxes.ports.expose(box_id, 3009)
    except PortLimitExceededError as exc:
        assert (exc.code, exc.limit, exc.usage) == ("port_limit_exceeded", 10, 10), (exc.code, exc.limit, exc.usage)
        # render-sdk 1.16.0 builds this class without the response's headers,
        # so its request_id is None on Render too; TypeScript's carries one.
        said = f"PortLimitExceededError: limit {exc.limit}, usage {exc.usage}"
    else:
        raise AssertionError("an eleventh port was exposed")
    sandboxes.ports.expose(box_id, 8080)
    for port in extra:
        sandboxes.ports.hide(box_id, port)
    return said + "; an exposed port still exposes at the limit"


def ports_serve():
    box_id = state["ports"]
    with tempfile.TemporaryDirectory() as tmp:
        write(os.path.join(tmp, "server.js"), PORTS_SERVER.replace("RUN", run))
        sandboxes.copy_to(box_id, os.path.join(tmp, "server.js"), "/tmp/sdk-compat-ports.js")
    out, code = run_command(box_id, "nohup node /tmp/sdk-compat-ports.js >/dev/null 2>&1 &")
    assert code == 0, (out, code)
    status, body = until(lambda: public_get(state["url"]), lambda got: got[0] == 200)
    assert status == 200 and f"sdk-compat {run}" in body, (status, body)
    echo = public_echo(state["url6080"], run.encode())
    assert echo == run.encode(), echo
    return "HTTPS 200 from the sandbox; the upgraded connection echoed"


def ports_hide():
    box_id = state["ports"]
    sandboxes.ports.hide(box_id, 6080)
    said = raises(PortNotExposedError, lambda: sandboxes.ports.get(box_id, 6080), code="port_not_exposed")
    sandboxes.ports.hide(box_id, 6080)  # hiding a port that is not exposed succeeds
    assert [p.port for p in sandboxes.ports.list(box_id)] == [8080]
    status = until(lambda: public_get(state["url6080"])[0], lambda got: got == 404, 10)
    assert status == 404, status
    return f"its URL answers 404, a second hide succeeds; get: {said}"


def ports_terminate():
    box_id = state["ports"]
    sandboxes.terminate(box_id)
    created.remove(box_id)
    # Render answers a terminated sandbox's ports operations 404
    # sandbox_ingress_not_found (OpenAPI round 14, w2/m1156).
    said = raises(ClientError, lambda: sandboxes.ports.list(box_id), code="sandbox_ingress_not_found")
    status = until(lambda: public_get(state["url"])[0], lambda got: got == 404, 10)
    assert status == 404, status
    return f"ports.list raises {said}, and its URL answers 404"


def suspend():
    # v1.11.0: suspend returns once the suspension starts, and again while
    # the sandbox is suspending or suspended; the next connection resumes it.
    # A file in /tmp is kept, as Render keeps the local filesystem while
    # suspended (w4/m819, ADR104 D4).
    out, code = run_command(state["id"], f"printf {run} > /tmp/sdk-compat-suspend.txt")
    assert code == 0, (out, code)
    sandboxes.suspend(state["id"])
    sandboxes.suspend(state["id"])
    deadline = time.monotonic() + 300
    while (status := sandboxes.from_id(state["id"]).status) != "suspended":
        assert status in ("running", "suspending"), status
        assert time.monotonic() < deadline, f"still {status} after 5 minutes"
        time.sleep(3)
    sandboxes.suspend(state["id"])
    started = time.monotonic()
    out, code = run_command(state["id"], "printf resumed; cat /tmp/sdk-compat-suspend.txt")
    assert (out, code) == ("resumed" + run, 0), (out, code)
    return f"suspended, suspend again returns, exec resumed it in {time.monotonic() - started:.0f}s with /tmp kept"


def terminate():
    sandboxes.terminate(state["id"])
    created.remove(state["id"])
    box = sandboxes.from_id(state["id"])
    assert box.status == "terminated" and box.terminated_at, box
    return "reads terminated"


def ended(fn):
    # A connect-token mint for an ended sandbox answers 409 sandbox_not_running;
    # since v1.9.0 the SDK reads the sandbox and raises SandboxEndedError,
    # "<action> failed: sandbox <id> was terminated at <time>".
    try:
        fn()
    except SandboxEndedError as exc:
        said = str(exc)
        assert (exc.status_code, exc.code, exc.sandbox_status) == (409, "sandbox_not_running", "terminated"), (exc.status_code, exc.code, exc.sandbox_status)
        assert f"sandbox {state['id']} was terminated at " in said, said
        return f"SandboxEndedError 409 sandbox_not_running: {said}"
    raise AssertionError("an ended sandbox did not refuse")


def exec_after_terminate():
    return ended(lambda: run_command(state["id"], "true"))


def copy_after_terminate():
    with tempfile.TemporaryDirectory() as tmp:
        write(os.path.join(tmp, "in"), "late\n")
        ended(lambda: sandboxes.copy_to(state["id"], os.path.join(tmp, "in"), "/tmp/sdk-compat.txt"))
        return ended(lambda: sandboxes.copy_from(state["id"], "/tmp/sdk-compat.txt", os.path.join(tmp, "x")))


def suspend_after_terminate():
    # Not running: a ClientError with code sandbox_not_running (v1.11.0).
    try:
        sandboxes.suspend(state["id"])
    except ClientError as exc:
        assert (exc.status_code, exc.code) == (409, "sandbox_not_running"), (exc.status_code, exc.code, str(exc))
        return f"{type(exc).__name__} 409 sandbox_not_running"
    raise AssertionError("a terminated sandbox was suspended")


def suspend_resume():
    # Opt-in (SDK_COMPAT_SUSPEND=1): idle suspension takes 300 s at least.
    box = sandboxes.create(plan="1c-2g", timeout_seconds=1800, idle_timeout_seconds=300, network_policy="deny-all", wait=True)
    created.append(box.id)
    run_command(box.id, "printf kept > $HOME/kept.txt; printf kept > /tmp/kept.txt")
    deadline = time.monotonic() + 900
    while sandboxes.from_id(box.id).status != "suspended":
        assert time.monotonic() < deadline, "not suspended after 15 minutes"
        time.sleep(15)
    started = time.monotonic()
    with tempfile.TemporaryDirectory() as tmp:
        sandboxes.copy_from(box.id, "kept.txt", os.path.join(tmp, "kept.txt"))
        assert read(os.path.join(tmp, "kept.txt")) == "kept"
        download = time.monotonic() - started
        sandboxes.copy_from(box.id, "/tmp/kept.txt", os.path.join(tmp, "tmp-kept.txt"))
        assert read(os.path.join(tmp, "tmp-kept.txt")) == "kept"
    out, code = run_command(box.id, "printf resumed")
    assert (out, code) == ("resumed", 0), (out, code)
    sandboxes.terminate(box.id)
    created.remove(box.id)
    return f"download from suspended took {download:.0f}s"


# --- groups and images ----------------------------------------------------


def list_groups():
    page = sandboxes.list_groups()
    defaults = [g.id for g in page.groups if g.is_default]
    assert defaults == [state["default_group"]], (defaults, state.get("default_group"))
    return f"{len(page.groups)} groups, default {defaults[0]}"


def create_group():
    group = sandboxes.create_group(state["name"])
    groups.append(group.id)
    state["group"] = group.id
    assert not group.is_default and group.owner_id == owner, group
    return group.id


def get_group():
    group = sandboxes.get_group(state["group"])
    assert group.id == state["group"] and group.name == state["name"], group
    return f"concurrencyLimit={group.concurrency_limit}"


def update_group():
    group = sandboxes.update_group(state["group"], concurrency_limit=3)
    assert group.concurrency_limit == 3, group
    return "concurrencyLimit=3"


def group_environment():
    # v1.10.0: create_group(environment_id=…) and set_group_environment(),
    # on a second group in a disposable project with two environments.
    resp = create_project.sync_detailed(
        client=sandboxes.client,
        body=ProjectPOSTInput(
            name=f"sdk-compat-{run}",
            owner_id=owner,
            environments=[ProjectPOSTEnvironmentInput(name="a"), ProjectPOSTEnvironmentInput(name="b")],
        ),
    )
    assert resp.status_code == 201, (resp.status_code, resp.content[:200])
    projects.append(resp.parsed.id)
    env_a, env_b = resp.parsed.environment_ids
    # Isolating A records UpdateEnvironmentIsolatedEvent, an event Render
    # documents but its enum lacks, so the audit-log step pages a window
    # holding one (w22/060).
    isolated = update_environment.sync_detailed(
        env_a, client=sandboxes.client, body=EnvironmentPATCHInput(network_isolation_enabled=True)
    )
    assert isolated.status_code == 200, (isolated.status_code, isolated.content[:200])
    assert isolated.parsed.network_isolation_enabled, isolated.parsed
    group = sandboxes.create_group(f"{state['name']}-env", environment_id=env_a)
    groups.append(group.id)
    assert group.environment_id == env_a, group
    assert sandboxes.get_group(group.id).environment_id == env_a
    moved = sandboxes.set_group_environment(group.id, env_b)
    assert moved.environment_id == env_b, moved
    cleared = sandboxes.set_group_environment(group.id, None)
    assert cleared.environment_id is None, cleared
    # Clearing a group in no environment returns it unchanged.
    assert sandboxes.set_group_environment(group.id, None).environment_id is None
    sandboxes.delete_group(group.id)
    groups.remove(group.id)
    gone = delete_project.sync_detailed(resp.parsed.id, client=sandboxes.client)
    assert gone.status_code == 204, (gone.status_code, gone.content[:200])
    projects.remove(resp.parsed.id)
    return "created in isolated A, moved to B, cleared, cleared again"


def set_default_unchanged():
    # Setting the current default returns it unchanged: no workspace change.
    group = sandboxes.set_default_group(state["default_group"])
    assert group.id == state["default_group"] and group.is_default, group
    return "current default kept"


def delete_default_refused():
    return raises(SandboxGroupDefaultNotDeletableError, lambda: sandboxes.delete_group(state["default_group"]))


def create_in_group():
    box = sandboxes.create(sandbox_group_id=state["group"], plan="1c-2g", timeout_seconds=1200, network_policy="deny-all", wait=True)
    created.append(box.id)
    state["grouped"] = box.id
    assert box.sandbox_group_id == state["group"] and box.status == "running", box
    ids = [b.id for b in sandboxes.list(sandbox_group_id=state["group"]).sandboxes]
    assert ids == [box.id], ids
    return f"{box.id}, list filter exact"


def list_paging():
    first = sandboxes.list(limit=1)
    assert len(first.sandboxes) == 1 and first.next_cursor, first
    second = sandboxes.list(limit=1, cursor=first.next_cursor)
    assert second.sandboxes and second.sandboxes[0].id != first.sandboxes[0].id, (first, second)
    return "limit=1 then cursor"


def image_import():
    image = sandboxes.images.import_(sandbox_group_id=state["group"], name=image_name, source=image_source)
    state["image"] = image.id
    image = sandboxes.images.wait_until_ready(sandbox_group_id=state["group"], image_id=image.id, timeout_seconds=600)
    assert image.status == "succeeded", image
    again = sandboxes.images.from_id(sandbox_group_id=state["group"], image_id=image.id)
    assert again.id == image.id and again.source_digest, again
    return f"{image.id} {image.source.repository}/{image.source.image}:{image.source.reference}"


def image_list():
    resp = list_sandbox_builds.sync_detailed(state["group"], client=sandboxes.client)
    assert resp.status_code == 200, (resp.status_code, resp.content[:200])
    ids = [item.build.id for item in resp.parsed]
    assert state["image"] in ids, ids
    return f"{len(ids)} listed"


def image_not_ready():
    # A second name, imported now: a create naming it while the import runs
    # is refused, and it succeeds afterwards.
    name = f"{image_name}-2"
    image = sandboxes.images.import_(sandbox_group_id=state["group"], name=name, source=image_source)
    state["image2"] = image.id
    said = raises(
        ImageNotReadyError,
        lambda: sandboxes.create(sandbox_group_id=state["group"], image=name, network_policy="deny-all"),
        code="build_not_succeeded",
    )
    sandboxes.images.wait_until_ready(sandbox_group_id=state["group"], image_id=image.id, timeout_seconds=600)
    return said


def images_list():
    group = state["group"]
    newest_first = [i.id for i in sandboxes.images.list(sandbox_group_id=group).images]
    assert newest_first.index(state["image2"]) < newest_first.index(state["image"]), newest_first
    named = [i.id for i in sandboxes.images.list(sandbox_group_id=group, name=image_name).images]
    assert named == [state["image"]], named
    done = sandboxes.images.list(sandbox_group_id=group, status=["succeeded", "failed"]).images
    assert {state["image"], state["image2"]} <= {i.id for i in done} and {i.status for i in done} <= {"succeeded", "failed"}, done
    pending = [i.id for i in sandboxes.images.list(sandbox_group_id=group, status="pending").images]
    assert state["image"] not in pending, pending
    first = sandboxes.images.list(sandbox_group_id=group, limit=1)
    assert [i.id for i in first.images] == [newest_first[0]] and first.next_cursor, first
    second = sandboxes.images.list(sandbox_group_id=group, limit=1, cursor=first.next_cursor)
    assert [i.id for i in second.images] == [newest_first[1]], second
    return f"{len(newest_first)} newest first; name, status and limit with cursor"


def image_delete():
    group, image = state["group"], state["image2"]
    sandboxes.images.delete(sandbox_group_id=group, image_id=image)
    sandboxes.images.delete(sandbox_group_id=group, image_id=image)  # already deleted: succeeds
    raises(ImageNotFoundError, lambda: sandboxes.images.from_id(sandbox_group_id=group, image_id=image))
    listed = [i.id for i in sandboxes.images.list(sandbox_group_id=group).images]
    assert image not in listed, listed
    said = raises(
        ImageNotFoundError,
        lambda: sandboxes.images.delete(sandbox_group_id=group, image_id=missing_image),
        code="build_not_found",
    )
    return f"204, 204 again, reads and lists as gone; never had: {said}"


def create_from_image():
    box = sandboxes.create(sandbox_group_id=state["group"], image=image_name, plan="1c-2g", timeout_seconds=600, network_policy="deny-all", wait=True)
    created.append(box.id)
    state["image_box"] = box.id
    out, code = run_command(box.id, "cat /etc/alpine-release")
    assert code == 0 and out.strip(), (out, code)
    # A custom image's commands start, and its relative paths resolve, in
    # the image's WORKDIR.
    cwd, code = run_command(box.id, "pwd")
    cwd = cwd.strip()
    assert code == 0 and cwd == image_workdir, (cwd, code)
    round_trip(box.id, "sdk-compat-image-rel.txt", "relative\n")
    got, code = run_command(box.id, f"cat {cwd}/sdk-compat-image-rel.txt")
    assert (got, code) == ("relative\n", 0), (got, code)
    return f"alpine {out.strip()}, starts in {cwd}"


def image_in_use():
    said = raises(
        ImageInUseError,
        lambda: sandboxes.images.delete(sandbox_group_id=state["group"], image_id=state["image"]),
        code="image_in_use",
    )
    assert state["image_box"] in said, said
    sandboxes.images.from_id(sandbox_group_id=state["group"], image_id=state["image"])
    return said


def create_from_user_image():
    name = f"{image_name}-user"
    image = sandboxes.images.import_(sandbox_group_id=state["group"], name=name, source=user_image_source)
    sandboxes.images.wait_until_ready(sandbox_group_id=state["group"], image_id=image.id, timeout_seconds=600)
    # The default network policy, so the bundle holds the credential broker's
    # certificate too where the deployment has a broker.
    box = sandboxes.create(sandbox_group_id=state["group"], image=name, plan="1c-2g", timeout_seconds=600, wait=True)
    created.append(box.id)
    try:
        out, code = run_command(box.id, 'id -u; echo "$SSL_CERT_FILE"; echo "$CURL_CA_BUNDLE"; [ -s "$CURL_CA_BUNDLE" ] && echo held')
    finally:
        # The group's concurrency limit is 3 (update_group): make room again.
        sandboxes.terminate(box.id)
    uid, named, bundle, *held = out.split("\n")
    assert uid == "0", f"the command ran as uid {uid}, the image's USER"
    # The image's own CURL_CA_BUNDLE is replaced by a bundle the sandbox holds.
    assert named and bundle == named and held[:1] == ["held"] and code == 0, (out, code)
    return f"root, CURL_CA_BUNDLE={bundle}"


def builds_deprecated():
    # The same import again returns the image the group already has.
    with warnings.catch_warnings():
        warnings.simplefilter("ignore", DeprecationWarning)
        again = sandboxes.builds.create(sandbox_group_id=state["group"], name=image_name, source_image=image_source)
        build = sandboxes.builds.from_id(sandbox_group_id=state["group"], build_id=state["image"])
    assert again.id == state["image"], again
    assert build.id == state["image"], build
    return "create returns the existing import; from_id"


def unknown_image():
    said = raises(
        ImageNotFoundError,
        lambda: sandboxes.create(sandbox_group_id=state["group"], image=f"sdk-compat-none-{run}", network_policy="deny-all"),
    )
    raises(ImageNotFoundError, lambda: sandboxes.images.from_id(sandbox_group_id=state["group"], image_id=missing_image))
    return f"create and images.from_id: {said}"


def runtime_refused():
    # bex captures the filesystem only until w2/m322; Render's default kind is
    # runtime, so an omitted kind is refused by the same name (ADR018).
    said = []
    for label, kind in [("default kind", None), ("kind=runtime", "runtime")]:
        try:
            sandboxes.snapshots.create(state["grouped"], kind=kind)
        except ClientError as exc:
            # REST carries Render's codes only on Render's operations (w8/411),
            # so the refusal is known by its sentence, which names the kind
            # bex does capture.
            assert "runtime snapshot" in str(exc) and "kind filesystem" in str(exc), exc
            said.append(f"{label}: refused, naming kind filesystem")
            continue
        raise AssertionError(f"a {label} snapshot was not refused")
    return "; ".join(said)


def snapshot_create():
    # /tmp too: a filesystem snapshot captures the local filesystem, /tmp
    # included (w4/m819, ADR104 D4).
    out, code = run_command(state["grouped"], f"printf {run} > $HOME/sdk-compat-marker.txt && printf {run} > /tmp/sdk-compat-marker.txt")
    assert code == 0, (out, code)
    # The source exposes a port, which a restore does not take (w22/m939).
    sandboxes.ports.expose(state["grouped"], 8080)
    snap = sandboxes.snapshots.create(state["grouped"], kind="filesystem", name=f"sdk-compat-{run}", wait=True)
    state["snapshot"] = snap.id
    assert snap.status == "available" and snap.kind == "filesystem" and snap.size_bytes and snap.captured_at, snap
    assert snap.sandbox_group_id == state["group"] and snap.source_sandbox_id == state["grouped"], snap
    box = sandboxes.from_id(state["grouped"])
    assert box.status == "running", box.status
    return f"{snap.id} {snap.size_bytes} B, the sandbox kept running"


def snapshot_read():
    snap = sandboxes.snapshots.from_id(sandbox_group_id=state["group"], snapshot_id=state["snapshot"])
    assert snap.id == state["snapshot"] and snap.name == f"sdk-compat-{run}", snap
    listed = [s.id for s in sandboxes.snapshots.list(sandbox_group_id=state["group"]).snapshots]
    available = [s.id for s in sandboxes.snapshots.list(sandbox_group_id=state["group"], status="available").snapshots]
    assert state["snapshot"] in listed and state["snapshot"] in available, (listed, available)
    return f"{len(listed)} listed"


def snapshot_restore():
    said = []
    for label, source in [("snapshot_id", {"snapshot_id": state["snapshot"]}), ("snapshot_name", {"snapshot_name": f"sdk-compat-{run}"})]:
        box = sandboxes.create(sandbox_group_id=state["group"], timeout_seconds=600, wait=True, **source)
        created.append(box.id)
        out, code = run_command(box.id, "cat $HOME/sdk-compat-marker.txt /tmp/sdk-compat-marker.txt")
        assert (out, code) == (run + run, 0), (label, out, code)
        assert box.network_policy.type == "deny-all", box.network_policy
        assert box.exposed_ports == [], box.exposed_ports
        # The group's concurrency limit is 3 (update_group): make room again.
        sandboxes.terminate(box.id)
        created.remove(box.id)
        said.append(f"{label}: $HOME and /tmp markers back, no exposed port")
    sandboxes.snapshots.from_id(sandbox_group_id=state["group"], snapshot_id=state["snapshot"])
    return "; ".join(said) + "; the snapshot remains"


def snapshot_delete_creating():
    # v1.10.0's ttl_seconds is echoed; a capture still running can be neither
    # deleted (snapshot_creating) nor restored (snapshot_not_available).
    group = state["group"]
    snap = sandboxes.snapshots.create(state["grouped"], kind="filesystem", ttl_seconds=600)
    assert snap.ttl_seconds == 600, snap
    said = raises(
        SnapshotNotReadyError,
        lambda: sandboxes.snapshots.delete(sandbox_group_id=group, snapshot_id=snap.id),
        code="snapshot_creating",
    )
    restore = raises(
        SnapshotNotReadyError,
        lambda: sandboxes.create(sandbox_group_id=group, snapshot_id=snap.id),
        code="snapshot_not_available",
    )
    sandboxes.snapshots.wait_until_available(sandbox_group_id=group, snapshot_id=snap.id)
    sandboxes.snapshots.delete(sandbox_group_id=group, snapshot_id=snap.id)
    return f"ttl_seconds=600 echoed; delete: {said}; restore: {restore}"


def snapshot_delete():
    group, snap = state["group"], state["snapshot"]
    sandboxes.snapshots.delete(sandbox_group_id=group, snapshot_id=snap)
    raises(SnapshotNotFoundError, lambda: sandboxes.snapshots.from_id(sandbox_group_id=group, snapshot_id=snap))
    sandboxes.snapshots.delete(sandbox_group_id=group, snapshot_id=snap)  # 204 again
    raises(SnapshotNotFoundError, lambda: sandboxes.create(sandbox_group_id=group, snapshot_id=snap))
    listed = [s.id for s in sandboxes.snapshots.list(sandbox_group_id=group).snapshots]
    assert snap not in listed, listed
    return "reads, restores and lists as gone; a second delete succeeds"


def snapshot_unknown():
    return raises(SnapshotNotFoundError, lambda: sandboxes.snapshots.from_id(sandbox_group_id=state["group"], snapshot_id=missing_snapshot))


def credentials_round_trip():
    group_id = state["group"]
    cred_id = f"sdk-cred-{run}"
    secret_v1 = f"sk-sdk-compat-v1-{run}"
    secret_v2 = f"sk-sdk-compat-v2-{run}"

    def assert_no_secret(resp, label):
        body = resp.content or b""
        assert secret_v1.encode() not in body and secret_v2.encode() not in body, f"{label} leaked secret"

    # 1. Create -> 201
    created = create_sandbox_group_credential.sync_detailed(
        group_id,
        client=sandboxes.client,
        body=SandboxCredentialCreate(
            id=cred_id,
            domain="api.example.com",
            value=secret_v1,
            enabled=True,
            methods=["GET", "POST"],
            paths=["/v1/*", "/v2/**"],
            injection=SandboxCredentialInjection(
                type_=SandboxCredentialInjectionType.HEADER,
                name="Authorization",
                template="Bearer ${SECRET}",
            ),
        ),
    )
    assert created.status_code == 201, (created.status_code, created.content[:200])
    assert_no_secret(created, "create")
    c = created.parsed
    assert c.id == cred_id and c.domain == "api.example.com" and c.enabled is True, c
    assert c.version.id == 1 and c.version.fingerprint, c.version
    v1_fp = c.version.fingerprint

    # 2. List -> 200
    listed = list_sandbox_group_credentials.sync_detailed(group_id, client=sandboxes.client)
    assert listed.status_code == 200, (listed.status_code, listed.content[:200])
    assert_no_secret(listed, "list")
    assert [item.id for item in listed.parsed] == [cred_id], listed.parsed

    # 3. Retrieve -> 200
    got = retrieve_sandbox_group_credential.sync_detailed(group_id, cred_id, client=sandboxes.client)
    assert got.status_code == 200, (got.status_code, got.content[:200])
    assert_no_secret(got, "retrieve")
    assert got.parsed.id == cred_id and got.parsed.version.fingerprint == v1_fp, got.parsed

    # 4. Update (rotate value + disable + clear filters) -> 200 (v2)
    updated = update_sandbox_group_credential.sync_detailed(
        group_id,
        cred_id,
        client=sandboxes.client,
        body=SandboxCredentialUpdate(
            value=secret_v2,
            enabled=False,
            methods=[],
            paths=[],
        ),
    )
    assert updated.status_code == 200, (updated.status_code, updated.content[:200])
    assert_no_secret(updated, "update")
    u = updated.parsed
    assert u.enabled is False and u.methods == [] and u.paths == [] and u.version.id == 2, u
    assert u.version.fingerprint != v1_fp, u.version

    # 5. List versions -> 200 newest first [2, 1]
    versions = list_sandbox_group_credential_versions.sync_detailed(group_id, cred_id, client=sandboxes.client)
    assert versions.status_code == 200, (versions.status_code, versions.content[:200])
    assert_no_secret(versions, "versions")
    assert [v.id for v in versions.parsed] == [2, 1], versions.parsed

    # 6. Restore v1 -> 200 (v3, restoredFromVersionId=1, original fingerprint)
    restored = restore_sandbox_group_credential.sync_detailed(
        group_id,
        cred_id,
        client=sandboxes.client,
        body=SandboxCredentialRestore(version_id=1),
    )
    assert restored.status_code == 200, (restored.status_code, restored.content[:200])
    assert_no_secret(restored, "restore")
    r = restored.parsed
    assert r.enabled is True and r.version.id == 3 and r.version.restored_from_version_id == 1, r
    assert r.version.fingerprint == v1_fp, r.version

    # 7. Delete -> 202 (idempotent on repeat), list returns []
    deleted = delete_sandbox_group_credential.sync_detailed(group_id, cred_id, client=sandboxes.client)
    assert deleted.status_code == 202, (deleted.status_code, deleted.content[:200])
    deleted_again = delete_sandbox_group_credential.sync_detailed(group_id, cred_id, client=sandboxes.client)
    assert deleted_again.status_code == 202, (deleted_again.status_code, deleted_again.content[:200])
    after = list_sandbox_group_credentials.sync_detailed(group_id, client=sandboxes.client)
    assert after.status_code == 200 and after.parsed == [], (after.status_code, after.parsed)
    state["credentials"] = True
    return "create/list/get/update/versions/restore/delete (202), zero secret leakage"


def credentials_client():
    # The high-level credential client, and CredentialNotFoundError.
    group_id, cred_id = state["group"], f"sdk-cred-hl-{run}"
    creds = sandboxes.credentials
    made = creds.create(
        sandbox_group_id=group_id,
        credential_id=cred_id,
        domain="api.example.com",
        value=f"sk-sdk-compat-hl-{run}",
        injection=CredentialInjection(type="header", name="Authorization", template="Bearer ${SECRET}"),
        methods=["GET"],
    )
    assert made.id == cred_id and made.version.id == 1 and made.methods == ["GET"], made
    assert creds.from_id(sandbox_group_id=group_id, credential_id=cred_id).id == cred_id
    assert [c.id for c in creds.list(sandbox_group_id=group_id)] == [cred_id]
    changed = creds.update(sandbox_group_id=group_id, credential_id=cred_id, value=f"sk-sdk-compat-hl2-{run}", enabled=False)
    assert changed.version.id == 2 and changed.enabled is False, changed
    assert [v.id for v in creds.list_versions(sandbox_group_id=group_id, credential_id=cred_id)] == [2, 1]
    back = creds.restore(sandbox_group_id=group_id, credential_id=cred_id, version_id=1)
    assert back.version.restored_from_version_id == 1 and back.enabled is True, back
    creds.delete(sandbox_group_id=group_id, credential_id=cred_id)
    creds.delete(sandbox_group_id=group_id, credential_id=cred_id)  # one that does not exist: succeeds
    said = raises(CredentialNotFoundError, lambda: creds.from_id(sandbox_group_id=group_id, credential_id=cred_id))
    raises(CredentialNotFoundError, lambda: creds.list_versions(sandbox_group_id=group_id, credential_id=cred_id))
    return f"create/from_id/list/update/list_versions/restore/delete; {said}"


# --- audit logs (w22/m903) --------------------------------------------------

credential_events = [
    "CreateSandboxCredentialEvent",
    "UpdateSandboxCredentialEvent",
    "RestoreSandboxCredentialEvent",
    "DeleteSandboxCredentialEvent",
]


def audit_events(list_call, owner_id, client):
    """Every event one audit-log list holds since the run started, paged to
    its end. The SDK parses each row's event as its closed AuditLogEvent enum,
    so a row outside it raises ValueError here."""
    events, cursor = [], None
    for _ in range(50):
        resp = list_call.sync_detailed(owner_id, client=client, start_time=started, cursor=cursor, limit=100)
        assert resp.status_code == 200, (resp.status_code, resp.content[:200])
        events += [item.audit_log.event.value for item in resp.parsed]
        if len(resp.parsed) < 100:
            return events
        cursor = resp.parsed[-1].cursor
    raise AssertionError("more than 50 pages of audit log since the run started")


def audit_owner():
    events = audit_events(list_owner_audit_logs, owner, sandboxes.client)
    detail = f"{len(events)} rows, {len(set(events))} events"
    if state.get("credentials"):
        missing = [e for e in credential_events if e not in events]
        assert not missing, (missing, sorted(set(events)))
        detail += ", the credential round trip's four among them"
    return detail


def audit_organization():
    org_id, key = os.environ.get("SDK_COMPAT_ORG_ID"), os.environ.get("SDK_COMPAT_ORG_API_KEY")
    client = Render(token=key, base_url=os.environ["BEX_API_URL"]).sandboxes.client
    events = audit_events(list_organization_audit_logs, org_id, client)
    return f"{len(events)} rows, {len(set(events))} events"


def delete_group():
    sandboxes.delete_group(state["group"])
    groups.remove(state["group"])
    gone = [i for i in created if sandboxes.from_id(i).status == "terminated"]
    for i in gone:
        created.remove(i)
    return f"{len(gone)} group sandboxes terminated"


# --- service events (w22/m984) -------------------------------------------

# Inside BEX_MAX_QUERY_HOURS (720 by default), past which bex-api reads only
# the window's latest hours (w2/m1008).
EVENTS_WINDOW = datetime.timedelta(days=29)
render_event_types = {t.value for t in ServiceEventType}


def workspace_services():
    """The workspace's service ids. Read over the SDK's own HTTP client rather
    than the generated list_services, whose strict models reject some bex
    shapes (w22/m986), which is not this step's subject."""
    http = sandboxes.client.get_httpx_client()
    ids, cursor = [], None
    for _ in range(50):
        params = {"ownerId": owner, "limit": 100} | ({"cursor": cursor} if cursor else {})
        resp = http.get("/services", params=params)
        assert resp.status_code == 200, (resp.status_code, resp.text[:200])
        page = resp.json()
        ids += [item["service"]["id"] for item in page]
        if len(page) < 100:
            return ids
        cursor = page[-1]["cursor"]
    raise AssertionError("more than 50 pages of services")


def bex_event_types(service_id, since):
    """The types of one service's events that Render's vocabulary lacks, read
    with includeBexEvents=true over the raw client (the SDK cannot parse them)."""
    http = sandboxes.client.get_httpx_client()
    found, cursor = set(), None
    for _ in range(500):
        params = {"startTime": since.isoformat(), "limit": 100, "includeBexEvents": "true"} | ({"cursor": cursor} if cursor else {})
        resp = http.get(f"/services/{service_id}/events", params=params)
        assert resp.status_code == 200, (resp.status_code, resp.text[:200])
        page = resp.json()
        found |= {item["event"]["type"] for item in page} - render_event_types
        if len(page) < 100:
            return found
        cursor = page[-1]["cursor"]
    raise AssertionError(f"more than 500 pages of {service_id}'s events")


def service_events():
    """list_events pages every service's events at limit=2 to the end. The SDK
    parses each row's type as its closed ServiceEventType enum, so one bex type
    on a page raises ValueError and fails the page; bex lists Render's types
    unless includeBexEvents=true, which the raw read uses to show what the
    default left out."""
    since = ZuluTime.now(datetime.timezone.utc) - EVENTS_WINDOW
    services, rows, hidden = workspace_services(), 0, set()
    for service_id in services:
        cursor = None
        for _ in range(5000):
            resp = list_events.sync_detailed(service_id, client=sandboxes.client, start_time=since, cursor=cursor, limit=2)
            assert resp.status_code == 200, (service_id, resp.status_code, resp.content[:200])
            rows += len(resp.parsed)
            if len(resp.parsed) < 2:
                break
            cursor = resp.parsed[-1].cursor
        else:
            raise AssertionError(f"more than 5000 pages of {service_id}'s events")
        hidden |= bex_event_types(service_id, since)
    return f"{len(services)} services, {rows} events; left out by default: {', '.join(sorted(hidden)) or 'none'}"


# --- shared filesystems (w6/m888, alpha on Render) ------------------------


def shared_filesystem_create_list():
    # create is idempotent by name: 201 the first time ever, 200 with the same
    # filesystem after, and the SDK returns it either way.
    first = render.shared_filesystems.create(SHARED_FS_NAME, owner_id=owner)
    again = render.shared_filesystems.create(SHARED_FS_NAME, owner_id=owner)
    assert first.id == again.id and first.id.startswith("sfs-"), (first, again)
    assert (first.name, first.owner_id) == (SHARED_FS_NAME, owner), first
    listed = [fs.id for fs in render.shared_filesystems.list(owner_id=owner)]
    assert first.id in listed, listed
    state["sfs"] = first.id
    return f"{first.id} in {first.region}, the same id twice, listed"


def shared_filesystem_mounts():
    # Two sandboxes mount the filesystem at different paths: a file one writes,
    # the other reads.
    boxes = []
    for path in ("/data", "/shared"):
        box = sandboxes.create(
            plan="1c-2g",
            timeout_seconds=900,
            network_policy="deny-all",
            shared_filesystems=[SharedFilesystemMount(name=SHARED_FS_NAME, mount_path=path)],
            wait=True,
        )
        created.append(box.id)
        boxes.append(box)
    a, b = boxes
    got = sandboxes.from_id(a.id)
    assert [(m.name, m.mount_path) for m in got.shared_filesystems] == [(SHARED_FS_NAME, "/data")], got.shared_filesystems
    out, code = run_command(a.id, f"printf {run} > /data/sdk-compat-py-{run}.txt")
    assert code == 0, (out, code)
    out, code = run_command(b.id, f"cat /shared/sdk-compat-py-{run}.txt && rm /shared/sdk-compat-py-{run}.txt")
    assert (out, code) == (run, 0), (out, code)
    for box in boxes:
        sandboxes.terminate(box.id)
        created.remove(box.id)
    return "a file one sandbox wrote, the other read"


# --- the async client -----------------------------------------------------


async def async_core():
    client = RenderAsync(base_url=os.environ["BEX_API_URL"]).sandboxes
    box = await client.create(plan="1c-2g", timeout_seconds=600, network_policy="deny-all", wait=True)
    created.append(box.id)
    out, code = [], None
    async for event in client.exec(box.id, "printf async-ok; exit 4"):
        if isinstance(event, SandboxExecOutput):
            out.append(event.data)
        elif isinstance(event, SandboxExecExit):
            code = event.exit_code
    assert ("".join(out), code) == ("async-ok", 4), (out, code)
    with tempfile.TemporaryDirectory() as tmp:
        write(os.path.join(tmp, "a.txt"), "async\n")
        await client.copy_to(box.id, os.path.join(tmp, "a.txt"), "/tmp/a.txt")
        await client.copy_from(box.id, "/tmp/a.txt", os.path.join(tmp, "b.txt"))
        assert read(os.path.join(tmp, "b.txt")) == "async\n"
    page = await client.list(limit=100)
    assert box.id in [b.id for b in page.sandboxes]
    await client.terminate(box.id)
    created.remove(box.id)
    return "create(wait) / exec / copy_to / copy_from / list / terminate"


step("create", create)
if "id" in state:
    step("wait_until_running", wait)
    step("from_id", get)
    step("list", listed)
    step("list status filter", list_status)
    step("list name filter", list_name)
    step("exec output and exit code", exec_output)
    step("a new sandbox's /tmp is empty", tmp_empty)
    step("exec env, HOME and cwd", exec_env)
    step("exec quiet for 50s", exec_quiet)
    step("copy_to / copy_from", files)
    step("copy_to / copy_from relative path", files_relative)
    step("copy_to / copy_from directory", files_directory)
    step("copy_from missing file", missing_file)
    step("stat / listdir / rename / rm", file_helpers)
    step("generated list/retrieve executions", executions)
    step("generated stop_sandbox_execution", stop_execution)
    step("create with idle_timeout_seconds=59 refused", idle_timeout_refused)
    step("from_id / terminate / suspend unknown sandbox", unknown_sandbox)
    step("create(expose_ports) / wait_until_running", ports_create)
    if "ports" in state:
        step("ports.list / ports.get / PortNotExposedError", ports_read)
        step("ports.expose twice", ports_expose)
        step("ports.expose past the limit / PortLimitExceededError", ports_limit)
        if "url6080" in state:
            step("public URL over HTTPS and an upgraded connection", ports_serve)
            step("ports.hide / hidden URL", ports_hide)
        step("terminate drops the ports", ports_terminate)
    if "default_group" in state:
        step("list_groups", list_groups)
        step("set_default_group (current default)", set_default_unchanged)
        step("delete_group default refused", delete_default_refused)
    step("create_group", create_group)
    if "group" in state:
        step("get_group", get_group)
        step("update_group", update_group)
        step("create_group(environment_id) / set_group_environment", group_environment)
        step("create in group / list group filter", create_in_group)
        step("list limit and cursor", list_paging)
        step("images.import_ / wait_until_ready / from_id", image_import)
        if "image" in state:
            step("generated list_sandbox_builds", image_list)
            step("create from an image still importing", image_not_ready)
            if "image2" in state:
                step("images.list filters and paging", images_list)
                step("images.delete / gone afterwards", image_delete)
            step("create from image", create_from_image)
            if "image_box" in state:
                step("images.delete of an image in use", image_in_use)
            step("create from an image with a USER", create_from_user_image)
            step("builds.create / builds.from_id (deprecated)", builds_deprecated)
        step("create / images.from_id with unknown image", unknown_image)
        if "grouped" in state:
            step("snapshots.create runtime kind refused", runtime_refused)
            step("snapshots.create(filesystem, wait=True)", snapshot_create)
            if "snapshot" in state:
                step("snapshots.from_id / list", snapshot_read)
                step("create(snapshot_id) / create(snapshot_name)", snapshot_restore)
                step("snapshots.create(ttl_seconds) / delete and restore while creating", snapshot_delete_creating)
                step("snapshots.delete / gone afterwards", snapshot_delete)
            step("snapshots.from_id unknown", snapshot_unknown)
        step("generated sandbox group credentials round-trip", credentials_round_trip)
        step("credentials.* / CredentialNotFoundError", credentials_client)
        step("delete_group", delete_group)
    step("suspend / exec resumes", suspend)
    step("terminate", terminate)
    step("exec after terminate", exec_after_terminate)
    step("copy_to / copy_from after terminate", copy_after_terminate)
    step("suspend after terminate", suspend_after_terminate)
step("async client core", lambda: asyncio.run(async_core()))
step("shared_filesystems.create twice / list", shared_filesystem_create_list)
if "sfs" in state:
    step("create(shared_filesystems) / two sandboxes share a file", shared_filesystem_mounts)
step("connectHost is the host of the connect URIs, and /warmup answers 204", connect_host_and_warmup)
step("a typed error's request_id is the response's request id", request_id_of_a_404)
step("a refused connect URI answers a request id", connect_uri_request_id)
step("first exec timings with and without the warm-up", first_exec_timings)
step("list_owner_audit_logs over the run", audit_owner)
step("list_events for every service, paged to the end", service_events)
if os.environ.get("SDK_COMPAT_ORG_ID") and os.environ.get("SDK_COMPAT_ORG_API_KEY"):
    step("list_organization_audit_logs over the run", audit_organization)
else:
    print("SKIP list_organization_audit_logs over the run: set SDK_COMPAT_ORG_ID and SDK_COMPAT_ORG_API_KEY "
          "(one of the organization's audit-log keys) to read the organization's log", flush=True)
if os.environ.get("SDK_COMPAT_SUSPEND"):
    step("copy_from and exec resume a suspended sandbox", suspend_resume)
for leftover in created:
    try:
        sandboxes.terminate(leftover)
    except Exception as exc:  # noqa: BLE001
        print(f"cleanup: could not terminate {leftover}: {exc}", file=sys.stderr)
for leftover in groups:
    try:
        sandboxes.delete_group(leftover)
    except Exception as exc:  # noqa: BLE001
        print(f"cleanup: could not delete group {leftover}: {exc}", file=sys.stderr)
for leftover in projects:
    resp = delete_project.sync_detailed(leftover, client=sandboxes.client)
    if resp.status_code != 204:
        print(f"cleanup: could not delete project {leftover}: {resp.status_code}", file=sys.stderr)
# Last, because it spends the caller's capture budget; the fixtures above are gone.
step("a 429 carries retry_after and rate_limit", rate_limit_metadata)
sys.exit(failures)
