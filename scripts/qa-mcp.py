#!/usr/bin/env python3
"""Drive bex-api's MCP endpoint as the QA user without exposing a credential.

    python3 scripts/qa-mcp.py [--url URL] [--key-file FILE | --anonymous] COMMAND ...

The /qa-find-bugs-mcp hunt (.claude/skills/qa-find-bugs-mcp/SKILL.md) sends
every request through this script, so the bearer never reaches argv, a tool
call or a transcript.

Credentials
  mint-key --jar JAR --out FILE [--owner-id ID] [--name NAME] [--permissions JSON]
      Mint an API key with the Kratos session in JAR (the cookie jar that
      `bash scripts/qa-login.sh` names on its `logout` line) and write
      {id, name, ownerId, key} to FILE, created 0600 and never overwritten.
      Prints the key's id and name only. JSON is a permissions grant
      ({"grants": [{"permission": ..., "level": ...}]}); omitted means All.
  revoke-key --jar JAR --key-file FILE
      Revoke that key through the same session and delete FILE.
  --key-env NAME (instead of --key-file)
      The bearer is environment variable NAME's value, for a caller that
      already holds the key there (scripts/terraform-provider-verify.sh).

A call that writes a workspace, organization, member or billing setting is
refused unless URL's host is loopback, whichever command sends it: exit 2,
nothing sent. A probe expected to be refused counts, since it can succeed
(w34-routine/610). The workspace notification setting below is the exception.
  --allow-workspace-writes (before COMMAND)
      Send it anyway: for a workspace this run created, or a call the user
      asked for.

The workspace notification setting (w10/m1182), with the bearer
  save-owner-notifications --owner-id ID --file FILE [--set JSON]
      Write the workspace's emailEnabled and notificationsToSend to FILE
      before a run changes them, then PATCH JSON when given. A FILE that
      already holds a saved value is kept: the first value read wins, so a
      run that stopped before restoring is not overwritten by its own change.
  restore-owner-notifications --file FILE
      PATCH FILE's values back, check the answer carries them, then delete
      FILE. A failed restore keeps FILE.

Fixtures a run left behind
  stale-fixtures --jar JAR [--owner-id ID]
      List the services, databases and key values named qa-… that are over
      2 hours old in the workspace (default bex-canary), with their plans and
      the board items that name them. Reads only. `scripts/qa-login.sh
      --logout` runs it.

MCP (POST URL, default https://api.bex.co/mcp; the bearer is FILE's key)
  initialize [--protocol-version V]   tools-list   call TOOL [JSON-ARGS]
  rpc METHOD [JSON-PARAMS]   notify METHOD [JSON-PARAMS]
  raw [--method M] [--accept A] [--content-type T] [--body TEXT] [--no-protocol-header]

  A request other than initialize carries an Mcp-Session-Id, as a client of
  Render's server must, or it answers 404 "Invalid session ID" (w37/m990).
  --session ID sends that one, so several commands share a session and its
  selected workspace. Without it each command first opens its own: it sends
  initialize and prints the id answered. --no-session sends none, to see
  that 404. raw sends only --session's id, never opening one.

Controls with the same bearer, on the URL's origin
  rest METHOD PATH [JSON-BODY]        graphql QUERY [JSON-VARIABLES]
  get-url URL                         an unauthenticated GET (discovery documents)

Each response prints its status, elapsed time, an allowlist of headers and the
body: the JSON-RPC messages of a JSON or SSE answer, or the raw text. The key,
any `bex_<id>_<secret>` or `ory_*_` token and the session cookie are redacted
from everything printed. Exit 0 whatever the HTTP status (the status is the
result), 2 for a usage or credential problem or a refused workspace write, 3
for a network failure or a timeout. HTTP is refused except on loopback.
"""

import argparse
import datetime
import http.client
import ipaddress
import json
import os
import re
import secrets
import socket
import stat
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

DEFAULT_URL = "https://api.bex.co/mcp"
DEFAULT_PROTOCOL = "2025-06-18"
# Kratos's session cookie: production's host-only name, then Kratos's default,
# which a local Kratos on its own plain-http port keeps
# (deploy/gitops/base/values/kratos.values.yaml, session.cookie).
SESSION_COOKIES = ("__Host-ory_kratos_session", "ory_kratos_session")
SHOWN_HEADERS = (
    "content-type",
    "www-authenticate",
    "allow",
    "mcp-protocol-version",
    "mcp-session-id",
    "retry-after",
    "ratelimit-limit",
    "ratelimit-remaining",
    "ratelimit-reset",
    "rndr-id",
    "x-request-id",
    "location",
    "cf-ray",
)
# Where a token starts: not inside a name, as in sandbox_memory_gb_seconds. A
# letter or digit that ends an escape is no part of a name: %3D (or %253D) in a
# URL, \n or \u0026 in JSON text, the final m of a terminal color in a log line.
TOKEN_START = (
    r"(?:(?<![0-9A-Za-z_])|(?<=%[0-9A-Fa-f]{2})|(?<=%25[0-9A-Fa-f]{2})"
    r"|(?<=\\[bfnrt])|(?<=\\u[0-9A-Fa-f]{4})|(?<=[\[;0-9]m))"
)
TOKEN_PATTERNS = (
    re.compile(TOKEN_START + r"bex_[0-9A-Za-z-]+_[0-9A-Za-z._~-]+"),
    re.compile(TOKEN_START + r"ory_[a-z]{2}_[0-9A-Za-z._~-]+"),
)
MAX_PRINTED = 200_000

# apiActions, the backend's one list of what every REST, GraphQL and MCP
# operation does and needs. The guard reads it, so a new setting is covered
# without an edit here.
ACTIONS_FILE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "../lego/backend/internal/api/api_actions.go")
ACTION_KEY = re.compile(r"\bkey: \[\]core\.KeyAction\{([^}]*)\}")
ACTION_OPS = re.compile(r'\bops: \[\]string\{((?:\s*"[^"]+",?)+)\s*\}')
# The permissions that are a workspace's settings and people. A row that needs
# another one beside them changes a resource, which can be the run's own.
SETTING_KEY = re.compile(r"core\.KeyWorkspace(Settings|Members|Notifications|Streams)Manage")
# A row no permission covers (memberships, organizations, the account) is known
# by its operations' names.
MEMBERSHIP = re.compile(r"Workspace|Organization|deleteAccount")
# What a run may write: the setting it saves and restores, and the log stream
# override of one resource, its own fixture.
RUN_WRITES = {
    "MCP update_owner_notification_settings",
    "GQL Mutation.updateOwnerNotificationSettings",
    "REST PATCH /v1/notification-settings/owners/{ownerId}",
    "REST PUT /v1/logs/streams/resource/{resourceId}",
    "REST DELETE /v1/logs/streams/resource/{resourceId}",
}


class UsageError(Exception):
    """A bad argument, an unusable credential or a refused write: exit 2."""


class NetworkError(Exception):
    """No HTTP answer at all (refused, reset, DNS, timeout): exit 3."""


class Redactor:
    def __init__(self):
        self.secrets = []

    def add(self, value):
        if value and len(value) >= 6:
            self.secrets.append(value)

    def __call__(self, text):
        for value in self.secrets:
            text = text.replace(value, "[REDACTED]")
        for pattern in TOKEN_PATTERNS:
            text = pattern.sub("[REDACTED]", text)
        return text


REDACT = Redactor()


def out(text=""):
    print(REDACT(text))


def check_url(url):
    parts = urllib.parse.urlsplit(url)
    if parts.scheme not in ("https", "http") or not parts.hostname:
        raise UsageError(f"not an http(s) URL: {url}")
    if parts.scheme == "http" and not is_loopback(parts.hostname):
        raise UsageError("plain HTTP is accepted only on loopback")
    return parts


def is_loopback(host):
    if host == "localhost":
        return True
    try:
        return ipaddress.ip_address(host).is_loopback
    except ValueError:
        return False


def origin_of(url):
    parts = check_url(url)
    return f"{parts.scheme}://{parts.netloc}"


def private_file(path):
    """Refuse a credential file that others can read: it holds a live bearer."""
    try:
        info = os.stat(path)
    except OSError as err:
        raise UsageError(f"cannot read {path}: {err.strerror}") from None
    if not stat.S_ISREG(info.st_mode):
        raise UsageError(f"{path} is not a regular file")
    if info.st_mode & 0o077:
        raise UsageError(f"{path} is readable by others; chmod 600 it")
    if info.st_uid != os.getuid():
        raise UsageError(f"{path} belongs to another user")


def load_key(path):
    private_file(path)
    try:
        with open(path, encoding="utf-8") as handle:
            record = json.load(handle)
    except (OSError, ValueError) as err:
        raise UsageError(f"{path} is not a key file written by mint-key: {err}") from None
    key = record.get("key") if isinstance(record, dict) else None
    if not isinstance(key, str) or not key.startswith("bex_"):
        raise UsageError(f"{path} holds no bex_ bearer key")
    REDACT.add(key)
    return record


def load_session(path):
    """The Kratos session cookie from a curl/Netscape jar, as name=value, never printed."""
    private_file(path)
    found = {}
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            line = line.rstrip("\n")
            if line.startswith("#HttpOnly_"):
                line = line[len("#HttpOnly_"):]
            elif line.startswith("#") or not line.strip():
                continue
            fields = line.split("\t")
            if len(fields) == 7 and fields[5] in SESSION_COOKIES and fields[6]:
                found[fields[5]] = fields[6]
    name = next((name for name in SESSION_COOKIES if name in found), None)
    if name is None:
        raise UsageError(f"{path} holds no Kratos session cookie; sign in with scripts/qa-login.sh")
    REDACT.add(found[name])
    return f"{name}={found[name]}"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


OPENER = urllib.request.build_opener(NoRedirect)


def send(method, url, headers, body, timeout):
    check_url(url)
    data = body.encode("utf-8") if isinstance(body, str) else body
    request = urllib.request.Request(url, data=data, method=method, headers=headers)
    started = time.monotonic()
    try:
        response = OPENER.open(request, timeout=timeout)
    except urllib.error.HTTPError as err:
        response = err
    except (urllib.error.URLError, OSError, http.client.HTTPException) as err:
        reason = getattr(err, "reason", err)
        if isinstance(reason, (socket.timeout, TimeoutError)) or "timed out" in str(reason):
            raise NetworkError(f"{method} {url}: no answer within {timeout}s") from None
        raise NetworkError(f"{method} {url}: {reason}") from None
    try:
        raw = response.read()
    except (socket.timeout, TimeoutError):
        raise NetworkError(f"{method} {url}: the answer did not finish within {timeout}s") from None
    except (OSError, http.client.HTTPException) as err:
        raise NetworkError(f"{method} {url}: the answer was cut: {err}") from None
    elapsed = time.monotonic() - started
    return response.status, response.headers, raw.decode("utf-8", "replace"), elapsed


def show(method, url, status, headers, text, elapsed):
    out(f"{method} {url} -> {status} in {elapsed * 1000:.0f} ms")
    for name in SHOWN_HEADERS:
        for value in headers.get_all(name) or []:
            out(f"  {name}: {value}")
    messages = parse_messages(headers.get("content-type", ""), text)
    if messages is None:
        body = text if len(text) <= MAX_PRINTED else text[:MAX_PRINTED] + f"\n… cut at {MAX_PRINTED} of {len(text)} characters"
        if body:
            out(body)
        return []
    for message in messages:
        out(json.dumps(message, indent=2, ensure_ascii=False))
    return messages


def parse_messages(content_type, text):
    """JSON-RPC messages of a JSON or SSE answer; None when it is neither."""
    if "text/event-stream" in content_type:
        messages, data = [], []
        for line in text.splitlines() + [""]:
            if line.startswith("data:"):
                data.append(line[5:].lstrip(" "))
            elif not line and data:
                try:
                    messages.append(json.loads("\n".join(data)))
                except ValueError:
                    messages.append({"unparsed_event_data": "\n".join(data)})
                data = []
        return messages
    if "json" in content_type:
        try:
            return [json.loads(text)]
        except ValueError:
            return None
    return None


def workspace_writes():
    """Every operation of apiActions that writes a workspace, organization,
    member or billing setting, less RUN_WRITES."""
    try:
        with open(ACTIONS_FILE, encoding="utf-8") as handle:
            rows = handle.read().split("{class: core.OpClass")[1:]
    except OSError as err:
        raise UsageError(f"refused: cannot read which calls write a workspace setting: {err}") from None
    writes = set()
    for row in rows:
        key, ops = ACTION_KEY.search(row), ACTION_OPS.search(row)
        if row.startswith("Read") or not key or not ops:
            continue
        if SETTING_KEY.fullmatch(key.group(1)) or (key.group(1) == "core.KeyNoGrant" and MEMBERSHIP.search(ops.group(1))):
            writes.update(re.findall(r'"([^"]+)"', ops.group(1)))
    if not writes:
        raise UsageError(f"refused: {ACTIONS_FILE} lists no call that writes a workspace setting, so its format changed")
    return writes - RUN_WRITES


def workspace_write(method, path, body):
    """The operation of workspace_writes() this request runs, or None."""
    writes = workspace_writes()
    path = path.split("?")[0]
    if path.startswith("/v1/"):
        request = f"REST {method} {path}"
        for op in writes:
            if re.fullmatch("[^/]+".join(map(re.escape, re.split(r"\{\w+\}", op))), request):
                return op
        return None
    try:
        payload = json.loads(body or "")
    except ValueError:
        return None  # the server cannot read it either
    for message in payload if isinstance(payload, list) else [payload]:
        if not isinstance(message, dict):
            continue
        if path.endswith("/graphql"):
            ops = {"GQL Mutation." + name for name in re.findall(r"\w+", str(message.get("query")))}
        else:
            params = message.get("params")
            ops = {f"MCP {params.get('name')}"} if isinstance(params, dict) else set()
        if ops & writes:
            return min(ops & writes)
    return None


def refuse_workspace_write(args, method, path, body):
    """Keep a workspace write on a local test server, before anything is sent."""
    host = urllib.parse.urlsplit(args.url).hostname
    if args.allow_workspace_writes or is_loopback(host):
        return
    op = workspace_write(method, path, body)
    if op:
        raise UsageError(
            f"refused, nothing was sent: {op} writes a workspace, organization, member or billing setting, and {host} "
            "is not a local test server. A probe you expect to be refused can succeed, so send it to a local bex-api "
            "(--url http://127.0.0.1:PORT/mcp). --allow-workspace-writes sends it here: only for a workspace this run "
            "created, or a call the user asked for"
        )


def bearer_headers(args):
    if args.anonymous:
        return {}
    if args.key_env:
        key = os.environ.get(args.key_env, "")
        if not key:
            raise UsageError(f"environment variable {args.key_env} is empty")
        REDACT.add(key)
        return {"Authorization": "Bearer " + key}
    if not args.key_file:
        raise UsageError("pass --key-file FILE (from mint-key), --key-env NAME or --anonymous")
    return {"Authorization": "Bearer " + load_key(args.key_file)["key"]}


def json_arg(text, what):
    if text is None:
        return None
    try:
        return json.loads(text)
    except ValueError as err:
        raise UsageError(f"{what} is not JSON: {err}") from None


def mcp_post(args, payload):
    body = json.dumps(payload)
    refuse_workspace_write(args, "POST", urllib.parse.urlsplit(args.url).path, body)
    headers = {
        "Accept": "application/json, text/event-stream",
        "Content-Type": "application/json",
        "User-Agent": "bex-qa-mcp/1",
        "MCP-Protocol-Version": args.protocol_version,
        **bearer_headers(args),
    }
    if payload.get("method") != "initialize":
        if not args.session and not args.no_session:
            args.session = open_session(args, headers)
            if not args.session:
                return []
        if args.session:
            headers["Mcp-Session-Id"] = args.session
    status, response_headers, text, elapsed = send("POST", args.url, headers, body, args.timeout)
    return show("POST", args.url, status, response_headers, text, elapsed)


def initialize_payload(args):
    return rpc_payload(
        "initialize",
        {
            "protocolVersion": args.protocol_version,
            "capabilities": {},
            "clientInfo": {"name": "bex-qa-mcp", "version": "1"},
        },
    )


def open_session(args, headers):
    """Initialize and return the Mcp-Session-Id answered; "" (after printing
    the answer) when there is none, so the command sends nothing more."""
    status, response_headers, text, elapsed = send("POST", args.url, headers, json.dumps(initialize_payload(args)), args.timeout)
    session = response_headers.get("mcp-session-id") or ""
    if status == 200 and session:
        out(f"session {session} (initialize -> {status} in {elapsed * 1000:.0f} ms)")
        return session
    out("initialize answered no Mcp-Session-Id; nothing else was sent:")
    show("POST", args.url, status, response_headers, text, elapsed)
    return ""


def rpc_payload(method, params, notification=False):
    payload = {"jsonrpc": "2.0", "method": method}
    if not notification:
        payload["id"] = secrets.randbelow(1 << 30) + 1
    if params is not None:
        payload["params"] = params
    return payload


def cmd_initialize(args):
    mcp_post(args, initialize_payload(args))


def cmd_tools_list(args):
    """Follow nextCursor; print each page and a summary of every name."""
    cursor, names, pages = None, [], 0
    while True:
        params = {"cursor": cursor} if cursor else None
        messages = mcp_post(args, rpc_payload("tools/list", params))
        pages += 1
        result = next((m.get("result") for m in messages if isinstance(m, dict) and "result" in m), None)
        if not isinstance(result, dict):
            if pages == 1:
                out("tools/list: no result (see the answer above)")
                return
            out(f"tools/list: page {pages} carried no result; the names below are partial")
            break
        names += [tool.get("name") for tool in result.get("tools") or []]
        cursor = result.get("nextCursor")
        if not cursor or pages >= 50:
            break
    out(f"tools/list: {len(names)} tools over {pages} page(s)")
    duplicates = sorted({n for n in names if names.count(n) > 1})
    if duplicates:
        out(f"duplicate names: {', '.join(map(str, duplicates))}")
    out(" ".join(sorted(map(str, names))))


def cmd_call(args):
    mcp_post(args, rpc_payload("tools/call", {"name": args.tool, "arguments": json_arg(args.arguments, "arguments") or {}}))


def cmd_rpc(args):
    mcp_post(args, rpc_payload(args.method, json_arg(args.params, "params")))


def cmd_notify(args):
    mcp_post(args, rpc_payload(args.method, json_arg(args.params, "params"), notification=True))


def cmd_raw(args):
    refuse_workspace_write(args, args.method, urllib.parse.urlsplit(args.url).path, args.body)
    headers = {"User-Agent": "bex-qa-mcp/1", **bearer_headers(args)}
    if args.accept is not None:
        headers["Accept"] = args.accept
    if args.content_type is not None:
        headers["Content-Type"] = args.content_type
    if not args.no_protocol_header:
        headers["MCP-Protocol-Version"] = args.protocol_version
    if args.session:
        headers["Mcp-Session-Id"] = args.session
    body = args.body if args.method not in ("GET", "HEAD") else None
    status, response_headers, text, elapsed = send(args.method, args.url, headers, body, args.timeout)
    show(args.method, args.url, status, response_headers, text, elapsed)


def api_send(args, method, path, body=None):
    """METHOD the API origin's PATH with the bearer; body is JSON text.
    Returns the URL and send()'s (status, headers, text, elapsed)."""
    url = origin_of(args.url) + path
    headers = {"Accept": "application/json", "User-Agent": "bex-qa-mcp/1", **bearer_headers(args)}
    if body is not None:
        headers["Content-Type"] = "application/json"
    return url, send(method, url, headers, body, args.timeout)


def cmd_rest(args):
    if not args.path.startswith("/"):
        raise UsageError("PATH must start with /, e.g. /v1/services?limit=5")
    if args.body is not None:
        json_arg(args.body, "body")
    method = args.method.upper()
    refuse_workspace_write(args, method, args.path, args.body)
    url, answer = api_send(args, method, args.path, args.body)
    show(method, url, *answer)


def cmd_graphql(args):
    payload = {"query": args.query}
    variables = json_arg(args.variables, "variables")
    if variables is not None:
        payload["variables"] = variables
    body = json.dumps(payload)
    refuse_workspace_write(args, "POST", "/graphql", body)
    url, answer = api_send(args, "POST", "/graphql", body)
    show("POST", url, *answer)


def cmd_get_url(args):
    status, headers, text, elapsed = send("GET", args.target, {"Accept": "application/json", "User-Agent": "bex-qa-mcp/1"}, None, args.timeout)
    show("GET", args.target, status, headers, text, elapsed)


def session_headers(jar):
    return {
        "Accept": "application/json",
        "Content-Type": "application/json",
        "Cookie": load_session(jar),
        "User-Agent": "bex-qa-mcp/1",
    }


def cmd_mint_key(args):
    if os.path.lexists(args.out):
        raise UsageError(f"{args.out} exists; mint-key never overwrites a key file")
    name = args.name or f"qa-{datetime.date.today():%Y%m%d}-{secrets.token_hex(3)}-mcp"
    body = {"name": name}
    if args.owner_id:
        body["ownerId"] = args.owner_id
    permissions = json_arg(args.permissions, "permissions")
    if permissions is not None:
        body["permissions"] = permissions
    url = origin_of(args.url) + "/v1/api-keys"
    headers = session_headers(args.jar)
    status, response_headers, text, elapsed = send("POST", url, headers, json.dumps(body), args.timeout)
    if status != 201:
        show("POST", url, status, response_headers, text, elapsed)
        raise UsageError(f"the key was not minted ({status})")
    try:
        key = json.loads(text)
    except ValueError:
        raise UsageError("the create answer is not JSON; no key file written") from None
    REDACT.add(key.get("secret"))
    REDACT.add(key.get("key"))
    if not str(key.get("key", "")).startswith("bex_") or not key.get("id"):
        raise UsageError("the create answer carries no bex_ key; nothing written")
    record = {"id": key["id"], "name": key.get("name", name), "ownerId": args.owner_id or "", "key": key["key"]}
    fd = os.open(args.out, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as handle:
        json.dump(record, handle)
    out(f"ok id={record['id']} name={record['name']} file={args.out} ({elapsed * 1000:.0f} ms)")


def cmd_revoke_key(args):
    record = load_key(args.revoke_key_file)
    query = f"?ownerId={urllib.parse.quote(record['ownerId'])}" if record.get("ownerId") else ""
    url = origin_of(args.url) + "/v1/api-keys/" + urllib.parse.quote(record["id"]) + query
    status, response_headers, text, elapsed = send("DELETE", url, session_headers(args.jar), None, args.timeout)
    if status not in (204, 404):
        show("DELETE", url, status, response_headers, text, elapsed)
        raise UsageError(f"the key {record['id']} was not revoked ({status}); the key file is kept")
    os.remove(args.revoke_key_file)
    gone = "revoked" if status == 204 else "already gone (404)"
    out(f"ok id={record['id']} {gone}; removed {args.revoke_key_file}")


# bex-canary, the QA user's workspace, and the 2 hours a fixture may live there
# (.claude/skills/loopx/worker.md). A paid Key Value once stayed for six weeks.
QA_WORKSPACE = "tea-daif693dqjvc73e7as3g"
FIXTURE_LIFETIME = datetime.timedelta(hours=2)
FIXTURE_LIMIT = 100
FIXTURE_LISTS = {"services": "service", "databases": "database", "keyValues": "key value"}
REPO = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
# `.pm/<wN>/[done/|blocked/]<item>`. A workstream's README and done/closed-K.md
# only index items, so they do not match as one.
BOARD_ITEM = re.compile(r"\.pm/(w[^/]+)/(?:(done|blocked)/)?(m\d+|\d{3})[/.]")
STANDING = re.compile(r"\bstanding\b[^.\n]{0,20}\bfixture", re.IGNORECASE)


def board_notes(repo, item):
    """What the board says about a fixture: who keeps it, and who names it."""
    names = re.compile(r"(?<![\w-])(?:" + "|".join(map(re.escape, (item["id"], item["name"]))) + r")(?![\w-])")
    found = subprocess.run(
        ["git", "-C", repo, "grep", "-lF", "-e", item["id"], "-e", item["name"], "--", ".pm"], capture_output=True, text=True
    )
    named, kept = {}, set()
    for path in found.stdout.splitlines():
        match = BOARD_ITEM.match(path)
        if not match:
            continue
        with open(os.path.join(repo, path), encoding="utf-8") as handle:
            text = handle.read()
        if not names.search(text):
            continue
        label = f"{match[1]}/{match[3]}"
        named[label] = match[2] or "open"
        if STANDING.search(text):
            kept.add(label)
    notes = []
    if kept:
        notes.append("kept as a standing fixture by " + ", ".join(f"{label} ({named[label]})" for label in sorted(kept)))
    live = [f"{label} ({state})" for state in ("open", "blocked") for label in sorted(named) if named[label] == state]
    done = sum(state == "done" for state in named.values())
    if done:
        live.append(f"{done} done item{'s' if done > 1 else ''}")
    if live:
        notes.append("named by " + (" and ".join([", ".join(live[:-1]), live[-1]]) if len(live) > 1 else live[0]))
    return notes


def cmd_stale_fixtures(args):
    lists = " ".join(f"{name}(ownerId: $owner, limit: {FIXTURE_LIMIT}) {{ id name plan createdAt }}" for name in FIXTURE_LISTS)
    body = json.dumps({"query": f"query($owner: String) {{ {lists} }}", "variables": {"owner": args.owner_id}})
    url = origin_of(args.url) + "/graphql"
    status, headers, text, elapsed = send("POST", url, session_headers(args.jar), body, args.timeout)
    try:
        answer = json.loads(text)
    except ValueError:
        answer = {}
    if status != 200 or answer.get("errors") or not answer.get("data"):
        show("POST", url, status, headers, text, elapsed)
        raise UsageError("the workspace's fixtures were not read")
    now = datetime.datetime.now(datetime.timezone.utc)
    stale = []
    for name, kind in FIXTURE_LISTS.items():
        items = answer["data"][name] or []
        if len(items) >= FIXTURE_LIMIT:
            out(f"only the first {FIXTURE_LIMIT} {name} were read")
        for item in items:
            age = now - datetime.datetime.fromisoformat(item["createdAt"].replace("Z", "+00:00"))
            if item["name"].startswith("qa-") and age > FIXTURE_LIFETIME:
                stale.append((age, kind, item))
    if not stale:
        return
    out(f"qa- fixtures over 2 hours old in {args.owner_id}: {len(stale)}. Delete the ones this run made. The rest are not yours to delete: read the items that name one before you call it a leftover.")
    for age, kind, item in sorted(stale, key=lambda entry: entry[0], reverse=True):
        lived = f"{age.days} days" if age.days else f"{age.seconds // 3600} hours"
        out(f"  {item['name']} ({kind} {item['id']}, plan {item['plan'] or 'none'}, {lived} old)")
        for note in board_notes(args.repo, item):
            out(f"    {note}")


# The QA workspace's notification setting is None (w10/m1182), so the
# failures its runs cause on purpose email no one. A run that changes it puts
# back the value it read, never Render's default (email on, failure), which
# would mail the workspace's member for every deliberate failure after it.
OWNER_FIELDS = ("emailEnabled", "notificationsToSend")


def owner_notifications(args, method, owner_id, body=None):
    """GET or PATCH Render's owner notification settings; their two fields."""
    path = "/v1/notification-settings/owners/" + urllib.parse.quote(owner_id, safe="")
    url, (status, response_headers, text, elapsed) = api_send(args, method, path, None if body is None else json.dumps(body))
    try:
        answer = json.loads(text)
    except ValueError:
        answer = None
    if status != 200 or not isinstance(answer, dict) or any(f not in answer for f in OWNER_FIELDS):
        show(method, url, status, response_headers, text, elapsed)
        raise UsageError(f"{method} owner notification settings answered {status}")
    return {f: answer[f] for f in OWNER_FIELDS}


def describe(settings):
    return " ".join(f"{f}={json.dumps(settings[f])}" for f in OWNER_FIELDS)


def read_saved(path):
    try:
        with open(path, encoding="utf-8") as handle:
            saved = json.load(handle)
    except (OSError, ValueError) as err:
        raise UsageError(f"{path} is not a file written by save-owner-notifications: {err}") from None
    if not isinstance(saved, dict) or not saved.get("ownerId") or any(f not in saved for f in OWNER_FIELDS):
        raise UsageError(f"{path} is not a file written by save-owner-notifications")
    return saved


def cmd_save_owner_notifications(args):
    change = json_arg(args.set, "--set")
    if change is not None and not isinstance(change, dict):
        raise UsageError("--set must be a JSON object, e.g. '{\"notificationsToSend\":\"failure\"}'")
    if os.path.lexists(args.file):
        saved = read_saved(args.file)
        if saved["ownerId"] != args.owner_id:
            raise UsageError(f"{args.file} holds {saved['ownerId']}'s setting, not {args.owner_id}'s")
        out(f"kept {args.file}: {args.owner_id} {describe(saved)}, saved before this run changed it")
    else:
        saved = {"ownerId": args.owner_id, **owner_notifications(args, "GET", args.owner_id)}
        fd = os.open(args.file, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            json.dump(saved, handle)
        out(f"saved {args.owner_id} {describe(saved)} to {args.file}")
    if change:
        out(f"set {args.owner_id} {describe(owner_notifications(args, 'PATCH', args.owner_id, change))}")


def cmd_restore_owner_notifications(args):
    saved = read_saved(args.file)
    want = {f: saved[f] for f in OWNER_FIELDS}
    got = owner_notifications(args, "PATCH", saved["ownerId"], want)
    if got != want:
        raise UsageError(f"{saved['ownerId']} reads {describe(got)} after restoring {describe(want)}; {args.file} is kept")
    os.remove(args.file)
    out(f"restored {saved['ownerId']} {describe(want)}; removed {args.file}")


def parser():
    top = argparse.ArgumentParser(prog="qa-mcp.py", description=__doc__.split("\n\n")[0])
    top.add_argument("--url", default=DEFAULT_URL, help="MCP endpoint (default %(default)s)")
    top.add_argument("--key-file", help="key file written by mint-key")
    top.add_argument("--key-env", metavar="NAME", help="environment variable holding the bearer key")
    top.add_argument("--anonymous", action="store_true", help="send no credential")
    top.add_argument("--protocol-version", default=DEFAULT_PROTOCOL)
    session = top.add_mutually_exclusive_group()
    session.add_argument("--session", metavar="ID", help="send this Mcp-Session-Id instead of opening a session")
    session.add_argument("--no-session", action="store_true", help="send no Mcp-Session-Id (to see the 404 that meets)")
    top.add_argument(
        "--allow-workspace-writes",
        action="store_true",
        help="send a call that writes a workspace, organization, member or billing setting to a host that is not loopback",
    )
    top.add_argument("--timeout", type=float, default=60.0, help="seconds per request (default %(default)s)")
    sub = top.add_subparsers(dest="command", required=True)

    sub.add_parser("initialize").set_defaults(run=cmd_initialize)
    sub.add_parser("tools-list").set_defaults(run=cmd_tools_list)

    call = sub.add_parser("call")
    call.add_argument("tool")
    call.add_argument("arguments", nargs="?")
    call.set_defaults(run=cmd_call)

    for name, run in (("rpc", cmd_rpc), ("notify", cmd_notify)):
        command = sub.add_parser(name)
        command.add_argument("method")
        command.add_argument("params", nargs="?")
        command.set_defaults(run=run)

    raw = sub.add_parser("raw")
    raw.add_argument("--method", default="POST")
    raw.add_argument("--accept")
    raw.add_argument("--content-type")
    raw.add_argument("--body", default="")
    raw.add_argument("--no-protocol-header", action="store_true")
    raw.set_defaults(run=cmd_raw)

    rest = sub.add_parser("rest")
    rest.add_argument("method")
    rest.add_argument("path")
    rest.add_argument("body", nargs="?")
    rest.set_defaults(run=cmd_rest)

    graphql = sub.add_parser("graphql")
    graphql.add_argument("query")
    graphql.add_argument("variables", nargs="?")
    graphql.set_defaults(run=cmd_graphql)

    get_url = sub.add_parser("get-url")
    get_url.add_argument("target")
    get_url.set_defaults(run=cmd_get_url)

    mint = sub.add_parser("mint-key")
    mint.add_argument("--jar", required=True)
    mint.add_argument("--out", required=True)
    mint.add_argument("--owner-id")
    mint.add_argument("--name")
    mint.add_argument("--permissions")
    mint.set_defaults(run=cmd_mint_key)

    revoke = sub.add_parser("revoke-key")
    revoke.add_argument("--jar", required=True)
    revoke.add_argument("--key-file", dest="revoke_key_file", required=True)
    revoke.set_defaults(run=cmd_revoke_key)

    stale = sub.add_parser("stale-fixtures")
    stale.add_argument("--jar", required=True)
    stale.add_argument("--owner-id", default=QA_WORKSPACE)
    stale.add_argument("--repo", default=REPO, help="the checkout whose .pm board is read")
    stale.set_defaults(run=cmd_stale_fixtures)

    save = sub.add_parser("save-owner-notifications")
    save.add_argument("--owner-id", required=True)
    save.add_argument("--file", required=True)
    save.add_argument("--set")
    save.set_defaults(run=cmd_save_owner_notifications)

    restore = sub.add_parser("restore-owner-notifications")
    restore.add_argument("--file", required=True)
    restore.set_defaults(run=cmd_restore_owner_notifications)
    return top


def main(argv=None):
    args = parser().parse_args(argv)
    try:
        check_url(args.url)
        args.run(args)
    except UsageError as err:
        print(REDACT(f"qa-mcp: {err}"), file=sys.stderr)
        return 2
    except NetworkError as err:
        print(REDACT(f"qa-mcp: {err}"), file=sys.stderr)
        return 3
    return 0


if __name__ == "__main__":
    sys.exit(main())
