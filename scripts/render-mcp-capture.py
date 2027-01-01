#!/usr/bin/env python3
"""Capture render-oss/render-mcp-server's registered MCP tool inventory.

This is the MCP counterpart of `scripts/render-schema-drift.sh`, which pins
Render's public REST contract. It clones the upstream server at a given ref,
builds it, drives it through the MCP stdio handshake, and asks it for its own
`tools/list` -- so the pin records what the server ACTUALLY registers rather
than what a regex over its source suggests.

The clone and the build get the variables they need and no others. The server
runs in a container that holds only its own binary: no network, no mount, and
the two variables it reads. So a tools capture needs Docker running; --results
starts no server and does not.

Output is deterministic for a given upstream commit: tools and argument names
are sorted, and every recorded field is derived from the repository. Re-running
against the same commit produces byte-identical `tools` output.

Upstream registers some tools only when FEATURES_ENABLED names their feature
(cmd/features.go). The capture starts the server once with no feature, then
once per feature that cmd/features.go knows, and records each tool only a
feature registers with that feature's name (w5/m774), so the drift job checks
gated tools too. DECLINED_FEATURES are not captured: bex does not serve
what they change. A feature that changes or drops a tool the server registers
without it stops the capture, because the pin has no way to record that yet.

Usage:
    scripts/render-mcp-capture.py --ref main [--out FILE] [--tools-only]
    scripts/render-mcp-capture.py --ref <pinned commit> --results \\
        --out lego/backend/internal/api/openapi/render-mcp-results.json

--results records the RESULT shapes (w4/m378) instead of tools/list: for each
tool bex shares with upstream, the form of the text its handler returns
(RESULT_FORMS below, read from each handler's json.Marshal / NewToolResultText
call) and the JSON keys of the Go type it marshals, parsed from the generated
client types at the same commit (required = no omitempty). Refresh it at the
commit the tools pin names whenever the tools pin moves; if upstream changes a
handler's formatting, edit RESULT_FORMS to match and re-run. The
rendertest.AssertRenderMCPResult checks in the feature packages then fail on
any bex answer that wraps, re-keys or drops what this file records.
"""

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import uuid

UPSTREAM = "https://github.com/render-oss/render-mcp-server.git"
REPO = "github.com/render-oss/render-mcp-server"

# The MCP stdio handshake: initialize, then the initialized notification, then
# tools/list. The server registers its tools at startup, so no real credential
# is needed -- a syntactically valid placeholder keeps it from exiting early.
HANDSHAKE = [
    {
        "jsonrpc": "2.0",
        "id": 1,
        "method": "initialize",
        "params": {
            "protocolVersion": "2024-11-05",
            "capabilities": {},
            "clientInfo": {"name": "bex-parity-capture", "version": "1"},
        },
    },
    {"jsonrpc": "2.0", "method": "notifications/initialized"},
    {"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": {}},
]


# DECLINED_FEATURES are upstream features the capture leaves off, with why.
DECLINED_FEATURES = {
    # Detached and sleep steps and paused flow runs on the Workflows tools,
    # which bex declines (mcpKnownUpstreamOnly, .pm/DO_NOT_DO.md).
    "durability-2.1": "Render Workflows, a recorded non-goal",
    # The tool list is the same with it on or off. bex follows the hosted
    # server, which runs with it off (read live 2026-12-30, w6/500): capture
    # it once that server infers a workspace.
    "resource-workspace": "Render's hosted server runs with it off",
}

FEATURE_CONST = re.compile(r'^\s*(\w+)\s*=\s*"([^"]+)"', re.M)
KNOWN_FEATURES = re.compile(r"knownFeatures\s*=\s*\[\]string\{([^}]*)\}")


def upstream_features(workdir):
    """The feature names cmd/features.go lists in knownFeatures, sorted.

    A checkout with no cmd/features.go has no features. One whose file no
    longer lists knownFeatures stops the capture: parsing it is how the pin
    learns of a new gate, so guessing would hide one.
    """
    path = os.path.join(workdir, "cmd", "features.go")
    if not os.path.exists(path):
        return []
    with open(path, encoding="utf-8") as fh:
        source = fh.read()
    listed = KNOWN_FEATURES.search(source)
    if listed is None:
        raise SystemExit(
            "render-mcp-capture: cmd/features.go no longer declares knownFeatures; "
            "update upstream_features() to read upstream's feature list"
        )
    consts = dict(FEATURE_CONST.findall(source))
    names = []
    for item in listed.group(1).split(","):
        item = item.strip()
        if not item:
            continue
        name = item.strip('"') if item.startswith('"') else consts.get(item)
        if not name:
            raise SystemExit(f"render-mcp-capture: knownFeatures names {item}, which cmd/features.go does not define")
        names.append(name)
    return sorted(set(names))


# What git and go get of this process's environment.
CLONE_ENV = (
    "PATH", "HOME", "TMPDIR",
    "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY",
    "http_proxy", "https_proxy", "all_proxy", "no_proxy",
    "SSL_CERT_FILE", "SSL_CERT_DIR", "GIT_SSL_CAINFO",
)
BUILD_ENV = CLONE_ENV + ("GOPROXY", "GOSUMDB", "GOPRIVATE", "GOPATH", "GOCACHE", "GOMODCACHE")


def only(names, **fixed):
    """This process's variables in names, plus the fixed ones."""
    return {**{name: os.environ[name] for name in names if name in os.environ}, **fixed}


def run(cmd, **kw):
    try:
        return subprocess.run(cmd, check=True, capture_output=True, text=True, **kw)
    except subprocess.CalledProcessError as exc:
        # Preserve compiler diagnostics that capture_output otherwise hides.
        if exc.stderr:
            sys.stderr.write(exc.stderr)
        raise


def checkout(ref, workdir):
    """Clone upstream at `ref` into workdir and return the pin's source block."""
    env = only(CLONE_ENV)
    # An option of clone, not of git: the clone keeps it, so the checkout of
    # ref below writes a link as a plain file too, and every file the build
    # reads or writes here is in workdir.
    run(["git", "clone", "--quiet", "--config", "core.symlinks=false", UPSTREAM, workdir], env=env)
    run(["git", "checkout", "--quiet", ref], cwd=workdir, env=env)
    commit = run(["git", "rev-parse", "HEAD"], cwd=workdir, env=env).stdout.strip()
    commit_date = run(["git", "log", "-1", "--format=%cI", "HEAD"], cwd=workdir, env=env).stdout.strip()
    return {"repo": REPO, "ref": ref, "commit": commit, "commitDate": commit_date}


def docker_arch():
    """The Docker host's architecture, which Docker names as GOARCH does."""
    cmd = ["docker", "version", "--format", "{{.Server.Arch}}"]
    try:
        return subprocess.run(cmd, check=True, capture_output=True, text=True).stdout.strip()
    except (FileNotFoundError, subprocess.CalledProcessError):
        raise SystemExit(
            "render-mcp-capture: Docker is not running; start it and run this again, "
            "because upstream's server only runs in a container"
        ) from None


def build_image(workdir, arch, image):
    """Build the checked-out server and import it as an image that holds
    nothing else."""
    binary = os.path.join(workdir, "render-mcp-server.bin")
    # GOTOOLCHAIN=auto: upstream's own go.mod line picks the toolchain.
    # actions/setup-go exports GOTOOLCHAIN=local, and the job went red
    # without comparing anything when upstream required go 1.27.5 and
    # setup-go's 1.27 was 1.27.4 (w6/251).
    env = only(BUILD_ENV, GOTOOLCHAIN="auto", CGO_ENABLED="0", GOOS="linux", GOARCH=arch)
    run(["go", "build", "-o", binary, "."], cwd=workdir, env=env)
    # The container's user is not the file's owner, whatever the umask was.
    os.chmod(binary, 0o755)
    rootfs = binary + ".tar"
    with tarfile.open(rootfs, "w") as tar:
        tar.add(binary, arcname="server")
    run(["docker", "import", "--change", 'ENTRYPOINT ["/server"]', rootfs, image])


def list_tools(image, features=""):
    """Start the server's image with FEATURES_ENABLED=features and return its
    normalized tools/list."""
    payload = "".join(json.dumps(m) + "\n" for m in HANDSHAKE)
    proc = subprocess.run(
        [
            "docker", "run", "--rm", "--interactive", "--name", image, "--pull", "never",
            "--network", "none", "--read-only", "--cap-drop", "ALL",
            "--security-opt", "no-new-privileges", "--user", "65534:65534",
            "--env", "RENDER_API_KEY=rnd_placeholder_capture_only",
            "--env", f"FEATURES_ENABLED={features}",
            image,
        ],
        input=payload,
        capture_output=True,
        text=True,
        timeout=120,
    )
    for line in proc.stdout.splitlines():
        line = line.strip()
        if not line.startswith("{"):
            continue
        try:
            msg = json.loads(line)
        except json.JSONDecodeError:
            continue
        if msg.get("id") == 2 and "result" in msg:
            return normalize(msg["result"]["tools"])
    raise SystemExit(
        f"render-mcp-capture: no tools/list response from upstream server (FEATURES_ENABLED={features!r})\n"
        f"stderr: {proc.stderr[:2000]}"
    )


def with_gated_tools(base, gated_by):
    """Merge each feature's tools/list into base: a tool only a feature
    registers is recorded with "feature" naming it. gated_by maps a feature to
    its tools/list."""
    by_name = {t["name"]: t for t in base}
    for feature in sorted(gated_by):
        listed = {t["name"]: t for t in gated_by[feature]}
        dropped = sorted(set(t["name"] for t in base) - set(listed))
        if dropped:
            raise SystemExit(f"render-mcp-capture: feature {feature} drops {dropped}; record how the pin should show that")
        for name, tool in sorted(listed.items()):
            known = by_name.get(name)
            if known is None:
                by_name[name] = dict(tool, feature=feature)
            elif {k: v for k, v in known.items() if k != "feature"} != tool:
                raise SystemExit(
                    f"render-mcp-capture: feature {feature} changes {name}; record how the pin should show that, "
                    "or decline the feature in DECLINED_FEATURES"
                )
    return sorted(by_name.values(), key=lambda t: t["name"])


def capture(ref):
    """Clone upstream at `ref`, build it, and return (provenance, tools)."""
    arch = docker_arch()
    workdir = tempfile.mkdtemp(prefix="render-mcp-capture-")
    image = f"render-mcp-capture-{uuid.uuid4().hex}"
    try:
        source = checkout(ref, workdir)
        build_image(workdir, arch, image)

        features = upstream_features(workdir)
        enabled = [f for f in features if f not in DECLINED_FEATURES]
        tools = with_gated_tools(list_tools(image), {f: list_tools(image, f) for f in enabled})

        if features:
            source["features"] = {
                "captured": enabled,
                "declined": [f for f in features if f in DECLINED_FEATURES],
            }
        return source, tools
    finally:
        # --rm removes a container that exits; one stopped by the timeout, or by
        # Ctrl-C, still runs under the image's name.
        subprocess.run(["docker", "rm", "--force", image], capture_output=True)
        subprocess.run(["docker", "image", "rm", "--force", image], capture_output=True)
        shutil.rmtree(workdir, ignore_errors=True)


def normalize(tools):
    """Reduce tools/list to the stable parity surface.

    Kept: names, argument names, required arguments, each argument's JSON
    type (and enum), and the behavior hints a client acts on
    (readOnlyHint/destructiveHint/idempotentHint/openWorldHint) — w5/m145: a
    type mismatch breaks a call as surely as a missing argument, and a missing
    readOnlyHint makes a client prompt before every read. Descriptions and
    annotation titles stay out: they drift editorially. The top level's
    additionalProperties is kept only where upstream advertises one (w5/211):
    none does, so bex's same-named tools ignore an argument they do not
    declare, and a tool upstream closes shows up as changed.
    """
    out = []
    for t in tools:
        schema = t.get("inputSchema") or {}
        props = schema.get("properties") or {}
        arg_types = {}
        for name in sorted(props):
            prop = props[name] or {}
            entry = {"type": prop.get("type", "")}
            if prop.get("enum"):
                entry["enum"] = sorted(str(v) for v in prop["enum"])
            arg_types[name] = entry
        hints = {
            k: v
            for k, v in sorted((t.get("annotations") or {}).items())
            if k in ("readOnlyHint", "destructiveHint", "idempotentHint", "openWorldHint")
        }
        entry = {
            "name": t["name"],
            "args": sorted(props.keys()),
            "required": sorted(schema.get("required") or []),
            "argTypes": arg_types,
            "annotations": hints,
        }
        if "additionalProperties" in schema:
            entry["additionalProperties"] = schema["additionalProperties"]
        out.append(entry)
    return sorted(out, key=lambda t: t["name"])


# RESULT_FORMS is each shared tool's answer as upstream's handler formats it
# (pkg/<area>/tools.go): "object" or "array" is json.Marshal of the named Go
# type (or of a slice of it), "arrayCursor" that array followed by
# "\n\n cursor: <cursor>", "arrayMore" that array followed, only when more
# items exist, by "\n\n" and a sentence that starts with moreText and names
# the next cursor, "text" a sentence. emptyText is the sentence the
# handler answers when it has nothing to marshal: an empty list, or a deploy
# the API queued (202) instead of creating; endText is the sentence for a
# cursor with nothing after it. A type of "string" is a JSON
# string, and a type of None leaves the items unchecked (query_render_postgres'
# row objects are keyed by the caller's own columns). modes maps a value of the
# tool's mode argument to the form a call naming it answers instead.
RESULT_FORMS = {
    "approve_blueprint": {"form": "object", "type": "ApprovedSync"},
    "cancel_cron_job_run": {"form": "object", "type": "CancelCronJobRunResult"},
    "create_blueprint": {"form": "object", "type": "CreateBlueprintResponse"},
    "create_cron_job": {"form": "object", "type": "ServiceAndDeploy"},
    "create_key_value": {"form": "object", "type": "KeyValueDetail"},
    "create_postgres": {"form": "object", "type": "PostgresDetail"},
    "create_static_site": {"form": "object", "type": "ServiceAndDeploy"},
    "create_web_service": {"form": "object", "type": "ServiceAndDeploy"},
    "get_blueprint": {"form": "object", "type": "BlueprintDetail"},
    "get_deploy": {"form": "object", "type": "Deploy"},
    "get_key_value": {"form": "object", "type": "KeyValueDetail"},
    "get_metrics": {"form": "object", "type": "MetricsResponse"},
    "get_postgres": {"form": "object", "type": "PostgresDetail"},
    # pkg/owner/tools.go getSelectedWorkspace: "The currently selected workspace is: <id>",
    # or config.ErrNoWorkspace's sentence when none is selected (#307).
    "get_selected_workspace": {"form": "text"},
    "get_service": {"form": "object", "type": "Service"},
    "list_deploys": {"form": "arrayCursor", "type": "Deploy"},
    "list_events": {"form": "arrayCursor", "type": "ServiceEvent"},
    # pkg/blueprint/tools.go listBlueprints (#245): the array, then "\n\n cursor: ".
    "list_blueprints": {"form": "arrayCursor", "type": "Blueprint"},
    "list_key_value": {"form": "array", "type": "KeyValue", "emptyText": "No Key Value instances found"},
    "list_log_label_values": {"form": "array", "type": "string"},
    "list_logs": {"form": "object", "type": "Logs200Response"},
    "list_postgres_instances": {"form": "array", "type": "Postgres", "emptyText": "No Postgres instances found"},
    # pkg/project/tools.go: noProjectsMessage, noMoreProjectsMessage and moreProjectsMessage.
    "list_projects": {
        "form": "arrayMore",
        "type": "ProjectSummary",
        "emptyText": "No projects found in this workspace. Services and datastores can exist outside a project, so use list_services, list_postgres_instances, or list_key_value to find them.",
        "endText": "No more projects after this cursor.",
        "moreText": "More projects exist: ",
    },
    # pkg/service/tools.go listServices (#297): mode "compact" answers each
    # service's id, name and type only; "full", the default, the Service array.
    "list_services": {"form": "array", "type": "Service", "modes": {"compact": {"form": "array", "type": "CompactService"}}},
    # pkg/service/tools.go listEnvVars (#295): the service id and its sorted
    # variable names, never a value.
    "list_environment_variables": {"form": "object", "type": "EnvVarKeysResult"},
    "list_workspaces": {"form": "array", "type": "Owner"},
    "plan_blueprint": {"form": "object", "type": "CreateBlueprintSyncResponse"},
    "query_render_postgres": {"form": "array", "type": None},
    # pkg/service/tools.go suspensionHandler (#291), behind service-suspend.
    "resume_service": {"form": "object", "type": "SuspensionResult"},
    "run_cron_job": {"form": "object", "type": "CronJobRunResult"},
    # pkg/owner/tools.go selectWorkspace: "Workspace <id> selected".
    "select_workspace": {"form": "text"},
    "suspend_service": {"form": "object", "type": "SuspensionResult"},
    # A 202 Queued trigger has no deploy to marshal: the handler answers a sentence.
    "trigger_deploy": {
        "form": "object",
        "type": "Deploy",
        "emptyText": "The deploy request was accepted, but the deploy has not been created yet. Use list_deploys to check on the service's deploys.",
    },
    "update_blueprint": {"form": "object", "type": "UpdateBlueprintResponse"},
    "update_environment_variables": {"form": "text"},
}

# RESULT_TYPES names where each recorded Go type is declared, and which of its
# fields hold another recorded type (an array field's items, or an object).
RESULT_TYPES = {
    "ActiveCronJobRun": ("pkg/service/repo.go", {}),
    "ApprovedSync": ("pkg/client/blueprints/blueprints_gen.go", {"commit": "CommitRef"}),
    "Blueprint": ("pkg/client/blueprints/blueprints_gen.go", {}),
    "BlueprintDetail": ("pkg/client/blueprints/blueprints_gen.go", {"resources": "ResourceRef"}),
    "BlueprintNotice": ("pkg/client/blueprints/blueprints_gen.go", {}),
    "CommitRef": ("pkg/client/blueprints/blueprints_gen.go", {}),
    "CompactService": ("pkg/service/tools.go", {}),
    "CreateBlueprintResponse": (
        "pkg/client/blueprints/blueprints_gen.go",
        {"blueprint": "Blueprint", "notices": "BlueprintNotice", "sync": "SyncWithPlan"},
    ),
    "CreateBlueprintSyncResponse": (
        "pkg/client/blueprints/blueprints_gen.go",
        {"notices": "BlueprintNotice", "sync": "SyncWithPlan"},
    ),
    "CronJobRun": ("pkg/client/types_gen.go", {}),
    "CronJobRunResult": ("pkg/service/repo.go", {"canceledRun": "ActiveCronJobRun", "run": "CronJobRun"}),
    "Deploy": ("pkg/client/types_gen.go", {}),
    "KeyValue": ("pkg/client/types_gen.go", {"owner": "Owner", "options": "KeyValueOptions"}),
    "KeyValueDetail": ("pkg/client/types_gen.go", {"owner": "Owner", "options": "KeyValueOptions"}),
    "KeyValueOptions": ("pkg/client/types_gen.go", {}),
    "Log": ("pkg/client/logs/logs_gen.go", {"labels": "LogLabel"}),
    "LogLabel": ("pkg/client/logs/logs_gen.go", {}),
    "Logs200Response": ("pkg/client/types_gen.go", {"logs": "Log"}),
    "MetricData": ("pkg/metrics/repo.go", {"data": "TimeSeries"}),
    "MetricsResponse": ("pkg/metrics/repo.go", {"metrics": "MetricData"}),
    "Owner": ("pkg/client/types_gen.go", {}),
    "Postgres": ("pkg/client/types_gen.go", {"owner": "Owner"}),
    "PostgresDetail": ("pkg/client/types_gen.go", {"owner": "Owner"}),
    "ProjectSummary": ("pkg/project/tools.go", {}),
    "RequiredManualEnvVar": ("pkg/client/blueprints/blueprints_gen.go", {}),
    "ResourceRef": ("pkg/client/blueprints/blueprints_gen.go", {}),
    "Service": ("pkg/client/types_gen.go", {}),
    "ServiceAndDeploy": ("pkg/client/types_gen.go", {"service": "Service"}),
    "ServiceEvent": ("pkg/client/events/events_gen.go", {}),
    "SuspensionResult": ("pkg/service/repo.go", {}),
    "SyncWithPlan": (
        "pkg/client/blueprints/blueprints_gen.go",
        {"commit": "CommitRef", "requiredManualEnvVars": "RequiredManualEnvVar"},
    ),
    "TimeSeries": ("pkg/client/metrics/metrics_gen.go", {"labels": "TimeSeriesLabel", "values": "TimeSeriesValue"}),
    "TimeSeriesLabel": ("pkg/client/metrics/metrics_gen.go", {}),
    "TimeSeriesValue": ("pkg/client/metrics/metrics_gen.go", {}),
    "UpdateBlueprintError": ("pkg/blueprint/update.go", {}),
    "UpdateBlueprintResponse": (
        "pkg/blueprint/update.go",
        {"blueprint": "Blueprint", "error": "UpdateBlueprintError", "notices": "BlueprintNotice", "sync": "SyncWithPlan"},
    ),
}

# RESULT_MAP_LITERAL_TYPES records handlers whose upstream json.Marshal argument
# is an inline map[string]any{...} literal rather than a named Go struct.
RESULT_MAP_LITERAL_TYPES = {
    "CancelCronJobRunResult": ("pkg/service/tools.go", "cancelCronJobRun", {}),
    "EnvVarKeysResult": ("pkg/service/tools.go", "listEnvVars", {}),
}

# Go type names that differ from the recorded name (metrics' Label would
# collide with nothing today, but reads better qualified; upstream's
# projectSummary, compactService (declared inside listServices' handler) and
# updateBlueprintResponse/Error are unexported).
GO_TYPE_NAME = {
    "CompactService": "compactService",
    "ProjectSummary": "projectSummary",
    "TimeSeriesLabel": "Label",
    "UpdateBlueprintError": "updateBlueprintError",
    "UpdateBlueprintResponse": "updateBlueprintResponse",
}

JSON_TAG = re.compile(r'`json:"([^",]*)(,[^"]*)?"`')
MAP_LITERAL_MARSHAL = re.compile(r"json\.Marshal\(\s*map\[string\](?:any|interface\{\})\s*\{([^}]*)\}\s*\)")
MAP_LITERAL_KEY = re.compile(r'"([^"]+)"\s*:')


def struct_keys(source, go_name):
    """Return (required, optional) JSON keys of a Go struct, top level only.

    A field whose tag carries omitempty is optional; every other tagged field
    is always present in json.Marshal's output. Nested anonymous structs count
    as one field (the tag on their closing brace). A type declared inside a
    function (list_services' compactService) is found by its indented line.
    """
    lines = source.splitlines()
    start = None
    for i, line in enumerate(lines):
        if re.match(rf"^\s*type {re.escape(go_name)} struct \{{", line):
            start = i
            break
    if start is None:
        raise SystemExit(f"render-mcp-capture: no struct {go_name}")
    required, optional = [], []
    depth = 0
    for line in lines[start:]:
        opened, closed = line.count("{"), line.count("}")
        before = depth
        depth += opened - closed
        tag = JSON_TAG.search(line)
        # A field at the struct's own level: depth 1 on a plain line, or the
        # closing line of a nested anonymous struct back at depth 1.
        if tag and depth == 1 and (before == 1 or closed > 0):
            name, opts = tag.group(1), tag.group(2) or ""
            if name and name != "-":
                (optional if "omitempty" in opts else required).append(name)
        if depth == 0 and before > 0:
            break
    return sorted(required), sorted(optional)


def map_literal_keys(source, func_name):
    """Return sorted keys of a json.Marshal(map[string]any{...}) inside func_name."""
    lines = source.splitlines()
    start = None
    for i, line in enumerate(lines):
        if re.match(rf"^func {re.escape(func_name)}\(", line):
            start = i
            break
    if start is None:
        raise SystemExit(f"render-mcp-capture: no func {func_name}")
    depth = 0
    body_lines = []
    for line in lines[start:]:
        before = depth
        depth += line.count("{") - line.count("}")
        body_lines.append(line)
        if depth == 0 and before > 0:
            break
    m = MAP_LITERAL_MARSHAL.search("\n".join(body_lines))
    if not m:
        raise SystemExit(f"render-mcp-capture: no map literal json.Marshal in func {func_name}")
    keys = sorted(set(MAP_LITERAL_KEY.findall(m.group(1))))
    if not keys:
        raise SystemExit(f"render-mcp-capture: empty map literal in func {func_name}")
    return keys, []


def capture_results(ref):
    """Clone upstream at `ref` and return (provenance, results document)."""
    workdir = tempfile.mkdtemp(prefix="render-mcp-results-")
    try:
        source = checkout(ref, workdir)
        raw_types = {}
        for name, (path, fields) in RESULT_TYPES.items():
            with open(os.path.join(workdir, path), encoding="utf-8") as fh:
                required, optional = struct_keys(fh.read(), GO_TYPE_NAME.get(name, name))
            entry = {"required": required, "optional": optional}
            if fields:
                entry["fields"] = dict(sorted(fields.items()))
            raw_types[name] = entry
        for name, (path, func_name, fields) in RESULT_MAP_LITERAL_TYPES.items():
            with open(os.path.join(workdir, path), encoding="utf-8") as fh:
                required, optional = map_literal_keys(fh.read(), func_name)
            entry = {"required": required, "optional": optional}
            if fields:
                entry["fields"] = dict(sorted(fields.items()))
            raw_types[name] = entry
        types = {name: raw_types[name] for name in sorted(raw_types)}
        tools = {}
        for name in sorted(RESULT_FORMS):
            spec = {k: v for k, v in RESULT_FORMS[name].items() if v is not None}
            tools[name] = spec
        return source, {"source": source, "tools": tools, "types": types}
    finally:
        shutil.rmtree(workdir, ignore_errors=True)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--ref", default="main", help="upstream git ref to capture")
    ap.add_argument("--out", help="write JSON here instead of stdout")
    ap.add_argument(
        "--tools-only",
        action="store_true",
        help="emit only the tools array (what the drift check compares)",
    )
    ap.add_argument(
        "--results",
        action="store_true",
        help="emit the shared tools' result shapes instead of tools/list",
    )
    args = ap.parse_args()

    if args.results:
        source, doc = capture_results(args.ref)
        count = len(doc["tools"])
    else:
        source, tools = capture(args.ref)
        doc = tools if args.tools_only else {"source": source, "tools": tools}
        count = len(tools)
    text = json.dumps(doc, indent=2, sort_keys=False) + "\n"

    if args.out:
        with open(args.out, "w", encoding="utf-8") as fh:
            fh.write(text)
        print(f"wrote {args.out} ({count} tools from {source['commit'][:12]})",
              file=sys.stderr)
    else:
        sys.stdout.write(text)


if __name__ == "__main__":
    main()
