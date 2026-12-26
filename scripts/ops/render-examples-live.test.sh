#!/usr/bin/env bash
# Self-test for scripts/ops/render-examples-live.sh (w6/m644): its outcome and
# stage reporting, the plan guard that keeps it from touching a resource it did
# not create, and the cleanup that must run after every failure. A fake curl
# answers as bex-api and a template's web service would, from a scenario; no
# network and no credential is used.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

mkdir -p "$tmp/bin"
# public_log.py asks kubectl for its key; keep the test off any real cluster.
printf '#!/bin/sh\nexit 1\n' >"$tmp/bin/kubectl"
cat >"$tmp/bin/curl" <<'CURL'
#!/usr/bin/env python3
"""Fake curl: answers from $SCENARIO, records "METHOD URL" in $STATE/calls."""
import json, os, re, sys

args = sys.argv[1:]
method, out, url, data, write_code, config, dump = "GET", None, None, None, False, False, None
i = 0
while i < len(args):
    a = args[i]
    if a == "-X":
        method = args[i + 1]; i += 1
    elif a == "-o":
        out = args[i + 1]; i += 1
    elif a == "-D":
        dump = args[i + 1]; i += 1
    elif a == "-w":
        write_code = True; i += 1
    elif a == "--data":
        data = args[i + 1]; i += 1
        if data.startswith("@"):
            data = open(data[1:]).read()
    elif a in ("-H", "--max-time"):
        i += 1
    elif a == "-K":
        config = True; i += 1
    elif not a.startswith("-"):
        url = a
    i += 1

state, scenario = os.environ["STATE"], os.environ["SCENARIO"]
token = os.environ.get("BEX_API_TOKEN", "")
if token and token in " ".join(args):
    sys.exit("the API key reached curl's argv")
for secret in filter(None, os.environ.get("SECRET_VALUES", "").split(",")):
    if secret in " ".join(args):
        sys.exit("a given value reached curl's argv")
cfg = sys.stdin.read() if config else ""
if url.startswith("https://api.test/") and f"Bearer {token}" not in cfg:
    sys.exit("an API request carried no key on stdin")
with open(os.path.join(state, "calls"), "a") as f:
    f.write(f"{method} {url}\n")
path = url.replace("https://api.test", "").split("?")[0]

def gone(rid):
    return os.path.exists(os.path.join(state, "deleted-" + rid))

def count(name):
    p = os.path.join(state, "count-" + name)
    n = int(open(p).read()) + 1 if os.path.exists(p) else 1
    open(p, "w").write(str(n))
    return n

resources = [{"id": "srv-web", "name": "web", "type": "web_service"}]
if scenario == "worker":
    resources.append({"id": "srv-wrk", "name": "wrk", "type": "background_worker"})
if scenario == "shared-name":
    resources.insert(0, {"id": "dpg-web", "name": "web", "type": "postgres"})
if scenario.startswith("peer"):
    resources.append({"id": "srv-ps", "name": "ps", "type": "private_service"})
if scenario == "long-name":
    # bex lists a name past 30 characters by its resource slug (w6/190).
    resources[0]["name"] = "wrapped-for-linkedin-sc-74a57f"
if scenario.startswith("searxng"):
    resources[0]["name"] = "searxng"
if scenario.startswith("open-notebook"):
    resources[0]["name"] = "open-notebook"
if scenario.startswith("ran"):
    resources.append({"id": "crn-job", "name": "job", "type": "cron_job"})
code, body, headers = 404, {"message": "not found"}, {}
bearer = (re.search(r'Bearer ([^"]+)"', cfg) or [None, ""])[1]
expired = os.path.join(state, "expired")
if scenario == "expired" and path.endswith("/deploys"):
    # The run's first bearer outlives its 15 minutes during the deploy wait.
    open(expired, "a").close()

if url == "https://oauth.test/oauth2/token":
    # Hydra's client_credentials exchange, as lib/canary-api.sh makes it.
    if method == "POST" and "client_id=key-id&client_secret=key-secret" in (data or ""):
        code, body = 200, {"access_token": "bex_test_renewed", "token_type": "bearer"}
    else:
        code, body = 401, {"error": "invalid_client"}
elif url.startswith("https://api.test/") and bearer == "bex_test_secret" and os.path.exists(expired):
    code, body = 401, {"message": "unauthorized"}
elif method == "DELETE":
    rid = path.rstrip("/").split("/")[-1]
    open(os.path.join(state, "deleted-" + rid), "w").close()
    code, body = 204, ""
elif path == "/v1/owners":
    owners = [{"owner": {"id": "tea-test"}, "cursor": "tea-test"}]
    if scenario == "two-owners":
        owners.append({"owner": {"id": "tea-other"}, "cursor": "tea-other"})
    code, body = 200, owners
elif path == "/v1/projects":
    code, body = 200, []
elif path == "/v1/blueprints" and method == "POST":
    if scenario == "refused":
        code, body = 400, {"message": "services[0].plan: plan pro-ultra is not available"}
    elif scenario == "plan-error":
        code, body = 201, {"blueprint": {"id": "exs-1"}, "planningOutcome": "error",
                           "notices": [{"severity": "error", "message": "startCommand: Too long"}], "sync": None}
    else:
        op = "update" if scenario == "adopt" else "create"
        asked = []
        if scenario.startswith("values"):
            # Two sync: false keys on the web service, as Render's form asks for them.
            asked = [{"serviceType": "web", "serviceName": "web", "key": "API_KEY"},
                     {"serviceType": "web", "serviceName": "web", "key": "MODE"}]
        if scenario == "values-file":
            # The keys a committed values file answers, as "<service>:<KEY>" lines (w22/m962).
            asked = [{"serviceType": "web", "serviceName": a.rsplit(":", 1)[0], "key": a.rsplit(":", 1)[1]}
                     for a in os.environ["ASKED"].splitlines()]
        code, body = 201, {"blueprint": {"id": "exs-1"}, "planningOutcome": "planned", "notices": [],
                           "sync": {"id": "exe-1", "requiredManualEnvVars": asked,
                                    "rawPlan": {"actions": [{"operation": op, "kind": "service", "name": "web"}]}}}
elif path == "/v1/blueprints/exs-1/approve":
    open(os.path.join(state, "approved"), "w").close()
    open(os.path.join(state, "approve-body"), "w").write(data or "")
    code, body = 200, {"id": "exe-1", "state": "success"}
elif path == "/v1/blueprints/exs-1":
    if not gone("exs-1"):
        code, body = 200, {"id": "exs-1", "resources": resources if os.path.exists(os.path.join(state, "approved")) else []}
elif path.endswith("/deploys") and scenario == "blip" and count("blip") == 1:
    # The edge answers one poll with a page that is not JSON (w22/m961).
    code, body = 502, "<html><body>502 Bad Gateway</body></html>"
elif path.endswith("/deploys"):
    rid = path.split("/")[3]
    status = "live"
    if scenario == "build-failed":
        status = "build_failed"
    elif scenario in ("deploy-failed", "values-leak", "guide-db-leak"):
        status = "update_failed"
    elif scenario == "timeout":
        status = "build_in_progress"
    elif count("deploys-" + rid) < 2:
        status = "build_in_progress"
    code, body = 200, [{"deploy": {"id": "dep-1", "status": status}}]
elif path == "/v1/postgres" and method == "POST":
    open(os.path.join(state, "postgres-body"), "w").write(data or "")
    code, body = 201, {"id": "dpg-guide", "status": "creating"}
elif path == "/v1/postgres/dpg-guide/connection-info":
    code, body = 200, {
        "internalConnectionString": "postgresql://fathom:bex-db-secret-9999@dpg-guide:5432/fathom",
        "password": "bex-db-secret-9999",
    }
elif path.startswith("/v1/postgres/"):
    rid = path.split("/")[3]
    if not gone(rid):
        code, body = 200, {"id": rid, "status": "available" if count(rid) > 1 else "creating"}
elif path == "/v1/key-value" and method == "POST":
    open(os.path.join(state, "kv-body"), "w").write(data or "")
    code, body = 201, {"id": "red-guide", "status": "creating"}
elif path == "/v1/key-value/red-guide/connection-info":
    code, body = 200, {"internalConnectionString": "redis://red-guide:6379"}
elif path.startswith("/v1/key-value/"):
    rid = path.split("/")[3]
    if not gone(rid):
        code, body = 200, {"id": rid, "status": "available" if count(rid) > 1 else "creating"}
elif path == "/v1/cron-jobs/crn-guide/runs" and method == "POST":
    code, body = 200, {"id": "crnrun-1", "status": "pending"}
elif path == "/v1/cron-jobs/crn-guide/runs/crnrun-1":
    code, body = 200, {"id": "crnrun-1", "status": "successful"}
elif path == "/v1/cron-jobs/crn-job/runs" and method == "POST":
    code, body = 200, {"id": "crnrun-2", "status": "pending"}
elif path == "/v1/cron-jobs/crn-job/runs/crnrun-2":
    # A run that needs the credential a placeholder stands in for fails.
    st = "canceled" if scenario == "ran-canceled" else "unsuccessful"
    code, body = 200, {"id": "crnrun-2", "status": st if count("crnrun-2") > 1 else "running"}
elif path.endswith("/events"):
    code, body = 200, [{"event": {"type": "deploy_ended",
                                  "details": {"failureReason": "Container exited shortly after start (last exit code 1)"}}}]
elif path == "/v1/services" and method == "POST":
    payload = json.loads(data)
    if payload.get("name", "").startswith("render-examples-live-peer-"):
        # The peer worker: its body is kept for the test to read.
        open(os.path.join(state, "peer-body"), "w").write(data)
        code, body = 201, {"service": {"id": "srv-peer", "name": payload["name"]}}
    elif scenario == "guide-refused":
        open(os.path.join(state, "service-body"), "w").write(data)
        code, body = 400, {"message": "serviceDetails.runtime: unsupported runtime"}
    else:
        open(os.path.join(state, "service-body"), "w").write(data)
        sid = "crn-guide" if payload.get("type") == "cron_job" else "srv-guide"
        code, body = 201, {"service": {"id": sid, "name": payload["name"]}}
elif path.startswith("/v1/services/"):
    rid = path.split("/")[3]
    if (rid.startswith("srv-") or rid.startswith("crn-")) and (not gone(rid) or scenario == "stuck"):
        code, body = 200, {"id": rid, "slug": rid, "serviceDetails": {"url": "https://web.test"}}
        if scenario == "long-name" and rid == "srv-web":
            body["name"] = "wrapped-for-linkedin-screenshots"
        if rid == "srv-ps":
            body.update(
                serviceDetails={"url": "ps-abc:8123", "region": "oregon",
                                "openPorts": [{"port": 8123, "protocol": "TCP"}, {"port": 7233, "protocol": "TCP"}]},
                environmentId="evm-1",
            )
elif path == "/v1/logs" and "resource=srv-peer" in url:
    lines = {"peer": ["peer ps-abc:8123 answered: HTTP/1.1 200 OK  Content-Type: text/plain  Ok. "],
             "peer-refused": ["peer ps-abc:8123 got no answer"]}
    code, body = 200, {"logs": [{"message": m} for m in lines.get(scenario, [])]}
elif path == "/v1/logs":
    if "type=build" in url:
        code, body = 200, {"logs": [{"message": "npm ERR! missing script: build"}, {"message": "==> Cloning"}]}
    else:
        logs = {"worker": ["worker ready."], "deploy-failed": ["== Sinatra has ended his set (crowd applauds)"],
                "values-leak": ["Error: the provider refused key bex-test-value-0001 (401)"],
                "guide-cron": ["Hello World from Render!"],
                "ran": ["INFO mode: notify", "ERROR GET /maintenance -> HTTP 401"],
                "ran-canceled": ["INFO mode: notify"],
                "guide-db-leak": ["Error: password authentication failed for bex-db-secret-9999"],
                # Open Notebook migrates SurrealDB at start, or cannot reach it (w22/m1225).
                "open-notebook": ["SUCCESS | api.main:_run_database_migrations:217 - Migrations completed successfully. "
                                  "Database is now at version 28"],
                "open-notebook-nodb": ["ERROR | Connect call failed ('10.100.157.92', 10000)"]}
        code, body = 200, {"logs": [{"message": m} for m in logs.get(scenario, [])]}
elif url == "https://web.test/":
    if scenario == "check-failed":
        code, body = 500, "oops"
    elif scenario == "guide-web":
        code, body = 200, "Hello, World!"
    elif scenario == "guide-static":
        code, body = 200, "<title>React App</title>"
    elif scenario == "guide-fathom":
        code, body = 200, "<h1>Fathom</h1>"
    elif scenario == "searxng":
        # SearXNG's limiter refuses curl's User-Agent (w22/112).
        code, body = 429, "Too Many Requests"
    elif scenario.startswith("open-notebook"):
        # Open Notebook redirects / to its notebooks (w22/m1225).
        code, body = 307, ""
    else:
        code, body = 200, "<h1>Hello from Render!</h1>"
    if scenario == "headers":
        # A render.yaml headers rule, in the case an edge may send it.
        headers = {"content-security-policy": "default-src 'self'; connect-src 'self' data: blob:"}
elif url == "https://web.test/healthz" and scenario.startswith("searxng"):
    code, body = 200, "OK"
elif url == "https://web.test/api/auth/status" and scenario.startswith("open-notebook"):
    code, body = 200, '{"auth_enabled":true,"message":"Authentication is required"}'
elif url == "https://web.test/api/notebooks" and scenario.startswith("open-notebook"):
    code, body = 401, {"detail": "Missing authorization header"}
elif url == "https://web.test/SET/hello/world":
    code, body = 200, '{"SET":[true,"OK"]}'
elif url == "https://web.test/GET/hello":
    code, body = 200, '{"GET":"world"}'

text = body if isinstance(body, str) else json.dumps(body)
if dump:
    lines = [f"HTTP/2 {code}", "content-type: text/html"] + [f"{k}: {v}" for k, v in headers.items()]
    open(dump, "w").write("\r\n".join(lines) + "\r\n\r\n")
if out:
    open(out, "w").write(text)
else:
    sys.stdout.write(text)
if write_code:
    sys.stdout.write(str(code))
CURL
chmod +x "$tmp/bin/curl"

# A copy of the script beside public_log.py, as in scripts/. fixture-* is no
# template in the check table, so it gets the default check unless a test sets
# RENDER_EXAMPLES_LIVE_CHECKS.
cp "$here/render-examples-live.sh" "$tmp/live.sh"
mkdir -p "$tmp/lib" && cp "$here/lib/public_log.py" "$here/lib/canary-api.sh" "$tmp/lib/"

# run <scenario> <repo> [flags...]: sets $out, $rc and $calls.
run() {
  local scenario="$1" repo="$2"
  shift 2
  rm -rf "$tmp/state" && mkdir -p "$tmp/state"
  set +e
  out="$(PATH="$tmp/bin:$PATH" STATE="$tmp/state" SCENARIO="$scenario" BEX_API_URL=https://api.test \
    BEX_API_TOKEN=bex_test_secret BEX_OWNER_ID="${OWNER-tea-test}" RENDER_EXAMPLES_LIVE_POLL_SECONDS=0 \
    RENDER_EXAMPLES_LIVE_CLEANUP_SECONDS=2 RENDER_EXAMPLES_LIVE_TIMEOUT_SECONDS="${TIMEOUT:-30}" \
    RENDER_EXAMPLES_LIVE_CHECK_SECONDS=1 RENDER_EXAMPLES_LIVE_CHECKS="${CHECKS:-}" SECRET_VALUES="${SECRET_VALUES:-}" \
    RENDER_EXAMPLES_LIVE_GUIDE_SPEC="${GUIDE_SPEC:-}" ASKED="${ASKED:-}" \
    BEX_CANARY_API_KEY="${CANARY_KEY:-}" BEX_OAUTH_ISSUER=https://oauth.test \
    bash "$tmp/live.sh" "$@" "$repo" 2>&1)"
  rc=$?
  set -e
  calls="$(cat "$tmp/state/calls" 2>/dev/null || true)"
}

# expect <label> <want-rc> <first-line-prefix> [<needle in output>...]
expect() {
  local label="$1" want="$2" prefix="$3" needle
  shift 3
  if [ "$rc" -ne "$want" ] || [[ "$(printf '%s' "$out" | head -n1)" != "$prefix"* ]]; then
    echo "FAIL: $label — exit $rc (want $want): $out" >&2
    fails=$((fails + 1))
    return
  fi
  for needle; do
    if ! grep -qF -- "$needle" <<<"$out"$'\n'"$calls"; then
      echo "FAIL: $label — no \"$needle\" in: $out / $calls" >&2
      fails=$((fails + 1))
      return
    fi
  done
  echo "ok: $label"
}

# cleaned <label>: the service and the Blueprint were both deleted.
cleaned() {
  if [ -e "$tmp/state/deleted-srv-web" ] && [ -e "$tmp/state/deleted-exs-1" ]; then
    echo "ok: $1 cleans up"
  else
    echo "FAIL: $1 left resources: $calls" >&2
    fails=$((fails + 1))
  fi
}

run live fixture-a
expect "a template with no listed check is live when its web service answers" 0 "fixture-a live - " \
  "GET https://web.test/" "cleanup: ok, deleted the Blueprint and 1 resource(s)"
cleaned "a live run"

run blip fixture-a
expect "a poll the edge answers with a page that is not JSON is polled again" 0 "fixture-a live - 1 resource(s)"

CHECKS=$'http web / Hello from Render!\nlog wrk worker ready.' run worker fixture-w
expect "an http and a log check pass" 0 "fixture-w live - 2 resource(s)" "type=app&text=worker%20ready."
CHECKS='log wrk never logged' run worker fixture-w
expect "a log line that never comes fails the check" 1 'fixture-w failed check wrk: the app log never showed "never logged"'
cleaned "a failed log check"

CHECKS='ran job mode: notify' run ran fixture-r
expect "a ran check passes on a run that ended unsuccessful once its log shows the text" 0 "fixture-r live - 2 resource(s)" \
  "POST https://api.test/v1/cron-jobs/crn-job/runs" "type=app&text=mode%3A%20notify"
CHECKS='ran job never logged' run ran fixture-r
expect "a ran check fails when the run never logs the text" 1 'fixture-r failed check job: the app log never showed "never logged"'
CHECKS='ran job mode: notify' run ran-canceled fixture-r
expect "a ran check fails on a canceled run" 1 'fixture-r failed check job: /v1/cron-jobs/crn-job/runs/crnrun-2 ended canceled'
CHECKS='cron job' run ran fixture-r
expect "a cron check still fails on a run that ended unsuccessful" 1 'fixture-r failed check job: /v1/cron-jobs/crn-job/runs/crnrun-2 ended unsuccessful'

CHECKS='http web / Hello' run shared-name fixture-s
expect "a check finds the service when a database shares its name" 0 "fixture-s live - 2 resource(s)" \
  "GET https://web.test/" "DELETE https://api.test/v1/postgres/dpg-web"

CHECKS='http wrapped-for-linkedin-screenshots / Hello' run long-name fixture-l
expect "a check finds a service the Blueprint lists by its shortened slug" 0 "fixture-l live - 1 resource(s)" \
  "GET https://web.test/"

OWNER='' run live fixture-a
expect "a key that reaches one workspace needs no BEX_OWNER_ID" 0 "fixture-a live - " "ownerId=tea-test"
OWNER='' run two-owners fixture-a
expect "a key that reaches two workspaces asks for BEX_OWNER_ID" 2 "error: the key reaches 2 workspaces; set BEX_OWNER_ID"
if grep -q 'POST https://api.test/v1/blueprints' <<<"$calls"; then
  echo "FAIL: a run with no workspace created a Blueprint" >&2
  fails=$((fails + 1))
fi

run refused fixture-a
expect "a refused create is stage validate" 1 "fixture-a failed validate POST /v1/blueprints answered 400: services[0].plan"
if grep -q approve <<<"$calls"; then
  echo "FAIL: a refused create was approved" >&2
  fails=$((fails + 1))
fi

run plan-error fixture-a
expect "planning errors are stage plan" 1 "fixture-a failed plan startCommand: Too long" "DELETE https://api.test/v1/blueprints/exs-1"

run adopt fixture-a
expect "a plan that changes an existing resource is not approved" 1 \
  "fixture-a failed plan the plan would change existing resources, so it was not approved: update service web"
if grep -qE 'approve|DELETE https://api.test/v1/services' <<<"$calls"; then
  echo "FAIL: an adopting plan was approved or a resource it named was deleted: $calls" >&2
  fails=$((fails + 1))
fi

run build-failed fixture-a
expect "a failed build is stage build with its error line" 1 "fixture-a failed build web: npm ERR! missing script: build"
cleaned "a failed build"

run deploy-failed fixture-a
expect "a failed release names its failure reason when its log has no error line" 1 \
  "fixture-a failed deploy web (update_failed): Container exited shortly after start (last exit code 1)"
cleaned "a failed release"

TIMEOUT=1 run timeout fixture-a
expect "a build past the deadline is a timeout" 1 "fixture-a timeout build after 1s: web build_in_progress"
cleaned "a timeout"

run check-failed fixture-a
expect "a failing check is stage check" 1 "fixture-a failed check web: GET https://web.test/ answered 500"
cleaned "a failed check"

CHECKS="header web / Content-Security-Policy connect-src 'self'" run headers fixture-h
expect "a header check matches a headers rule's value whatever the name's case" 0 "fixture-h live - 1 resource(s)" \
  "GET https://web.test/"
CHECKS='header web / X-Content-Type-Options nosniff' run headers fixture-h
expect "a header the answer does not carry fails the check" 1 \
  'fixture-h failed check web: GET https://web.test/ answered X-Content-Type-Options: (no such header), without "nosniff"'
cleaned "a failed header check"
CHECKS="header web / Content-Security-Policy frame-ancestors 'none'" run headers fixture-h
expect "a header whose value lacks the text fails the check" 1 \
  "fixture-h failed check web: GET https://web.test/ answered Content-Security-Policy: default-src 'self'; connect-src 'self' data: blob:, without \"frame-ancestors 'none'\""
CHECKS='header web / Content-Security-Policy connect-src' run check-failed fixture-h
expect "a header check needs a 2xx answer" 1 "fixture-h failed check web: GET https://web.test/ answered 500"

# A README's promised refusal (rss-bridge's 401 without a token, w22/m961).
CHECKS='status web / 500 oops' run check-failed fixture-r
expect "a status check passes on exactly its code and text" 0 "fixture-r live - 1 resource(s)" "GET https://web.test/"
CHECKS='status web / 401' run live fixture-r
expect "a status check fails on a 2xx it did not name" 1 \
  "fixture-r failed check web: GET https://web.test/ answered 200: <h1>Hello from Render!</h1>"
cleaned "a failed status check"
CHECKS='status web / 500 Authentication with token required' run check-failed fixture-r
expect "a status check fails when its code comes without its text" 1 \
  'fixture-r failed check web: GET https://web.test/ answered 500 without "Authentication with token required"'
CHECKS='status web / ok' run live fixture-r
expect "a status check without a code fails the check" 1 'fixture-r failed check web: a status check needs a code, not "ok"'
CHECKS='htpp web / Hello' run live fixture-r
expect "a check of no known kind fails instead of passing unread" 1 'fixture-r failed check web: no check is called "htpp"'
cleaned "an unknown check"

# searxng-render's limiter answers curl 429 on / and lets /healthz through (#497).
run searxng searxng-render
expect "searxng-render passes on /healthz and the limiter's 429 on /" 0 "searxng-render live - 1 resource(s)" \
  "GET https://web.test/healthz"
# Without its Key Value the limiter is off, and / answers 200.
run searxng-open searxng-render
expect "searxng-render fails when / answers 200, the limiter off" 1 \
  "searxng-render failed check searxng: GET https://web.test/ answered 200: <h1>Hello from Render!</h1>"

# open-notebook-render redirects / (#500): its health path, its API's refusal
# without the password, and the log line of its SurrealDB migrations.
run open-notebook open-notebook-render
expect "open-notebook-render passes on its health path, its API's 401 and its migrations" 0 \
  "open-notebook-render live - 1 resource(s)" "GET https://web.test/api/notebooks"
# An app that never reached SurrealDB never logs its migrations.
run open-notebook-nodb open-notebook-render
expect "open-notebook-render fails when it never migrated SurrealDB" 1 \
  'open-notebook-render failed check open-notebook: the app log never showed "Migrations completed successfully"'

run build-failed fixture-a --keep
expect "--keep leaves a failed run's resources" 1 "fixture-a failed build" "cleanup: kept for triage, delete by hand: Blueprint exs-1 srv-web"
if grep -q DELETE <<<"$calls"; then
  echo "FAIL: --keep deleted something: $calls" >&2
  fails=$((fails + 1))
fi

# peer_gone <label>: the peer worker was deleted with the template's resources.
peer_gone() {
  if [ -e "$tmp/state/deleted-srv-peer" ] && [ -e "$tmp/state/deleted-srv-ps" ]; then
    echo "ok: $1 deletes the peer"
  else
    echo "FAIL: $1 left the peer or the private service: $calls" >&2
    fails=$((fails + 1))
  fi
}

CHECKS='peer ps 8123 Ok.' run peer fixture-p
expect "a peer that reads the expected text passes" 0 "fixture-p live - 2 resource(s)" \
  "POST https://api.test/v1/services" "resource=srv-peer" "cleanup: ok, deleted the Blueprint and 3 resource(s)"
peer_gone "a passing peer check"
# shellcheck disable=SC2016 # the peer's shell expands these
if ! jq -e '.type == "background_worker" and .name == "render-examples-live-peer-fixture-p" and .environmentId == "evm-1"
    and .serviceDetails.region == "oregon"
    and .image.imagePath == "docker.io/library/busybox:1.37"
    and (.serviceDetails.envSpecificDetails.dockerCommand
      | startswith("sh -c '"'"'") and contains("{ printf \"$3\"; sleep 2; } | nc -w 10 \"$1\" \"$2\"")
        and contains("p ps-abc 8123 \"GET / HTTP/1.0\\r\\nHost: ps-abc\\r\\n\\r\\n\" \"\"; "))' \
  "$tmp/state/peer-body" >/dev/null; then
  echo "FAIL: the peer is not a busybox worker in ps's environment and region sending GET / to ps-abc:8123: $(cat "$tmp/state/peer-body")" >&2
  fails=$((fails + 1))
fi
if ! jq -r '.serviceDetails.envSpecificDetails.dockerCommand' "$tmp/state/peer-body" | sed "s/^sh -c '//; s/'$//" | sh -n; then
  echo "FAIL: the peer dockerCommand is not valid POSIX sh" >&2
  fails=$((fails + 1))
fi

CHECKS='peer ps 6379/ignored PONG' run peer fixture-p
expect "a peer on a Redis port sends PING, not HTTP" 1 "fixture-p failed check ps: the peer never read"
if ! jq -e '.serviceDetails.envSpecificDetails.dockerCommand | contains("p ps-abc 6379 \"PING\\r\\n\" \"/ignored\"")' \
  "$tmp/state/peer-body" >/dev/null; then
  echo "FAIL: the Redis probe is not PING: $(cat "$tmp/state/peer-body")" >&2
  fails=$((fails + 1))
fi

CHECKS='peer ps 8123 Ok.' run peer-refused fixture-p
expect "a peer that cannot connect fails at check" 1 \
  'fixture-p failed check ps: the peer never read "Ok." in an answer from ps-abc:8123; its last line: peer ps-abc:8123 got no answer'
peer_gone "a failing peer check"
CHECKS='peer ps redis:10000 PONG' run peer fixture-p
expect "a protocol before the port overrides the port's default" 1 "fixture-p failed check ps: the peer never read"
if ! jq -e '.serviceDetails.envSpecificDetails.dockerCommand | contains("p ps-abc 10000 \"PING\\r\\n\" \"\"")' \
  "$tmp/state/peer-body" >/dev/null; then
  echo "FAIL: redis:10000 does not send PING to port 10000: $(cat "$tmp/state/peer-body")" >&2
  fails=$((fails + 1))
fi

CHECKS='peer ps 8123' run peer-refused fixture-p
expect "a peer check with no text still needs an answer" 1 \
  'fixture-p failed check ps: the peer never read an answer from ps-abc:8123; its last line: peer ps-abc:8123 got no answer'

CHECKS='peer ps 8123 Ok.' run peer-refused fixture-p --keep
expect "--keep names the peer among the kept resources" 1 "fixture-p failed check" "srv-peer"
if grep -q DELETE <<<"$calls"; then
  echo "FAIL: --keep deleted the peer: $calls" >&2
  fails=$((fails + 1))
fi

CHECKS='peer ps 8123/x"y' run peer fixture-p
expect "a path the peer's shell would misread is refused before any peer exists" 1 \
  'fixture-p failed check ps: cannot probe ps-abc:8123 on 8123/x"y'
if [ -e "$tmp/state/peer-body" ]; then
  echo "FAIL: a peer was created for an unusable path" >&2
  fails=$((fails + 1))
fi

CHECKS='addr ps 7233' run peer fixture-p
expect "an addr check matches a detected port in openPorts as well as url" 0 "fixture-p live - 2 resource(s)"
CHECKS='addr ps 9999' run peer fixture-p
expect "an addr check rejects a port absent from url and openPorts" 1 \
  "fixture-p failed check ps: its internal address is ps-abc:8123, not on port 9999"

# --- values the plan asks for (w6/m654) -------------------------------------
# approved_with <label> <jq filter>: the approval's body satisfies the filter.
approved_with() {
  if [ -e "$tmp/state/approve-body" ] && jq -e "$2" "$tmp/state/approve-body" >/dev/null; then
    echo "ok: $1"
  else
    echo "FAIL: $1 — approval body: $(cat "$tmp/state/approve-body" 2>/dev/null || echo none)" >&2
    fails=$((fails + 1))
  fi
}
# no_value_in_output <label> <value>...: no given value reached the output.
no_value_in_output() {
  local label="$1" v
  shift
  for v; do
    if grep -qF -- "$v" <<<"$out"; then
      echo "FAIL: $label — the value $v is in the output: $out" >&2
      fails=$((fails + 1))
      return
    fi
  done
  echo "ok: $label"
}
values_file="$tmp/values.txt"
printf '%s\n' '# the README suggests demo' '' 'web:MODE=demo=1:x' 'web:NOT_ASKED=bex-test-value-0003' 'web:API_KEY=bex-test-value-old' >"$values_file"
export SECRET_VALUES=bex-test-value-0001,bex-test-value-0003,bex-test-value-old

run values fixture-v --values "$values_file" --value web:API_KEY=bex-test-value-0001
expect "every asked-for value answered approves and goes live" 0 \
  "fixture-v live - 1 resource(s) up with 2 asked-for value(s) given, and every check passed" \
  "POST https://api.test/v1/blueprints/exs-1/approve"
approved_with "the approval carries each asked-for value, the later --value winning, and the plan's sync id" \
  '.syncId == "exe-1" and (.manualEnvVars | sort_by(.key)) == [
     {serviceType: "web", serviceName: "web", key: "API_KEY", value: "bex-test-value-0001"},
     {serviceType: "web", serviceName: "web", key: "MODE", value: "demo=1:x"}]'
approved_with "a value the plan does not ask for is not sent" '[.. | strings | select(test("NOT_ASKED|bex-test-value-0003"))] | length == 0'
no_value_in_output "a live run prints no value" bex-test-value-0001 bex-test-value-0003 demo=1:x

run values fixture-v --value web:API_KEY=bex-test-value-0001
expect "a key with no value stops at plan, naming it" 1 \
  "fixture-v failed plan the plan asks for values (sync: false) that were not given: web:MODE" \
  "DELETE https://api.test/v1/blueprints/exs-1"
if [ -e "$tmp/state/approved" ]; then
  echo "FAIL: a plan with an unanswered value was approved" >&2
  fails=$((fails + 1))
fi
no_value_in_output "a run stopped at plan prints no value" bex-test-value-0001

run values fixture-v
expect "no values at all names every asked-for key" 1 \
  "fixture-v failed plan the plan asks for values (sync: false) that were not given: web:API_KEY, web:MODE"

run values-leak fixture-v --values "$values_file" --value web:API_KEY=bex-test-value-0001
expect "an app log line that repeats a value is masked" 1 \
  "fixture-v failed deploy web (update_failed): Error: the provider refused key [value] (401)"
no_value_in_output "a failed run prints no value, even from the app's own log" bex-test-value-0001 bex-test-value-0003 demo=1:x

run values fixture-v --value 'web-bex-test-value-0001'
expect "a malformed --value is a usage error that does not repeat it" 2 "error: a --value is not <service>:<KEY>=<value>"
no_value_in_output "a malformed --value is not echoed" web-bex-test-value-0001
printf '%s\n' 'web:MODE=demo' 'bex-test-value-0003' >"$tmp/bad-values.txt"
run values fixture-v --values "$tmp/bad-values.txt"
expect "a malformed line names its line number, not its text" 2 "error: line 2 of $tmp/bad-values.txt is not"
no_value_in_output "a malformed line is not echoed" bex-test-value-0003
if grep -q 'POST https://api.test/v1/blueprints' <<<"$calls"; then
  echo "FAIL: a run with a malformed value created a Blueprint" >&2
  fails=$((fails + 1))
fi
run values fixture-v --values "$tmp/no-such-file"
expect "an unreadable --values file is a usage error" 2 "error: cannot read --values $tmp/no-such-file"
unset SECRET_VALUES

# --- committed values files (w22/m962) ------------------------------------
# Each file under render-examples-live-values/ is read by the script's own
# --values parsing: a plan asking for exactly the file's keys is answered with
# one value per line, so a malformed line (exit 2), a key the script splits
# differently (left unanswered at plan) or a repeated service and key (fewer
# values than lines) fails.
values_files=("$here"/render-examples-live-values/*.txt)
if [ ! -e "${values_files[0]}" ]; then
  echo "FAIL: no committed values file under $here/render-examples-live-values" >&2
  fails=$((fails + 1))
fi
for f in "${values_files[@]}"; do
  [ -e "$f" ] || continue
  lines="$(grep -Ev '^[[:space:]]*(#|$)' "$f")"
  pairs="$(printf '%s\n' "$lines" | sed 's/=.*//')"
  if [ -z "$pairs" ]; then
    echo "FAIL: ${f##*/} answers no key" >&2
    fails=$((fails + 1))
    continue
  fi
  repeated="$(printf '%s\n' "$pairs" | sort | uniq -d | tr '\n' ' ')"
  if [ -n "$repeated" ]; then
    echo "FAIL: ${f##*/} repeats ${repeated% }" >&2
    fails=$((fails + 1))
    continue
  fi
  # The value rule (w22/m963): a key named as a credential holds a visible
  # placeholder, never a real value: one containing "placeholder", a blank, or
  # one character repeated (a fixed-length fill such as 000…, padding aside).
  real=""
  while IFS= read -r line; do
    key="${line%%=*}" value="${line#*=}"
    key="${key##*:}"
    [[ "$key" =~ (^|_)(KEY|SECRET|TOKEN|PASSWORD|PASS|PAT|AUTH|CREDENTIALS?)(_|$) ]] || continue
    value="${value%"${value##*[!=]}"}"
    [[ -z "$value" || "$value" == *placeholder* || -z "${value//"${value:0:1}"/}" ]] || real+=" $key"
  done <<<"$lines"
  if [ -n "$real" ]; then
    echo "FAIL: ${f##*/} gives credential keys a value that is not a placeholder:$real" >&2
    fails=$((fails + 1))
  else
    echo "ok: ${f##*/} gives every credential key a placeholder"
  fi
  n="$(printf '%s\n' "$pairs" | wc -l | tr -d ' ')"
  ASKED="$pairs" run values-file fixture-v --values "$f"
  expect "${f##*/} answers its $n key(s) as <service>:<KEY>=<value> lines" 0 \
    "fixture-v live - 1 resource(s) up with $n asked-for value(s) given, and every check passed"
done

run stuck fixture-a
expect "a resource that never goes away is reported" 3 "fixture-a live - " "cleanup: LEFT srv-web"

# w22/m1225: a bearer lives 15 minutes, and a run can last an hour. Given the
# key it was exchanged from, as the weekly runner passes it, the run renews a
# refused bearer and ends on its real result. With only a bearer, the run names
# the refusal: never "no deploy yet" and a timeout, never a bare LEFT.
CANARY_KEY=key-id:key-secret SECRET_VALUES=key-secret run expired fixture-x
expect "a bearer refused during the deploy wait is renewed from the key" 0 "fixture-x live - " \
  "POST https://oauth.test/oauth2/token" "cleanup: ok, deleted the Blueprint and 1 resource(s)"
cleaned "a run that renewed its bearer"
run expired fixture-x
expect "a refused bearer that cannot be renewed is named, in the result and the cleanup" 3 \
  "fixture-x failed deploy web: the API refused the bearer (HTTP 401) reading its deploys" \
  "cleanup: LEFT srv-web exs-1 — the API refused the bearer (HTTP 401); delete by hand"
CANARY_KEY=key-id:wrong-secret run expired fixture-x
expect "a key that no longer exchanges says so, and reports the refusal" 3 \
  "error: client_credentials exchange at https://oauth.test/oauth2/token returned no access token" \
  "fixture-x failed deploy web: the API refused the bearer (HTTP 401) reading its deploys" \
  "cleanup: LEFT srv-web exs-1 — the API refused the bearer (HTTP 401); delete by hand"
if [ "$(grep -c '^POST https://oauth.test/oauth2/token$' <<<"$calls")" != 1 ]; then
  echo "FAIL: a key that no longer exchanges is tried again: $calls" >&2
  fails=$((fails + 1))
fi

# --- guide mode (w6/m718) ---------------------------------------------------
service_body_ok() {
  if [ -e "$tmp/state/service-body" ] && jq -e "$2" "$tmp/state/service-body" >/dev/null; then
    echo "ok: $1"
  else
    echo "FAIL: $1 — service body: $(cat "$tmp/state/service-body" 2>/dev/null || echo none)" >&2
    fails=$((fails + 1))
  fi
}

run guide-web flask-hello-world --guide
expect "guide web_service creates, checks and deletes via POST /v1/services" 0 \
  "flask-hello-world live - 1 resource(s) up and every check passed" \
  "POST https://api.test/v1/services" "cleanup: ok, deleted 1 resource(s)"
service_body_ok "guide web_service sends pure Render POST /v1/services body" \
  '.type == "web_service" and .name == "render-examples-live-flask-hello-world"
   and .ownerId == "tea-test" and .repo == "https://github.com/render-examples/flask-hello-world"
   and .branch == "main" and .autoDeploy == "no"
   and .serviceDetails == {runtime: "python", plan: "starter",
       envSpecificDetails: {buildCommand: "pip install -r requirements.txt", startCommand: "gunicorn app:app"}}
   and (keys - ["type","name","ownerId","repo","branch","autoDeploy","serviceDetails"] | length == 0)'
if [ ! -e "$tmp/state/deleted-srv-guide" ] || grep -q '/v1/blueprints' <<<"$calls"; then
  echo "FAIL: guide web_service did not clean up or called /v1/blueprints: $calls" >&2
  fails=$((fails + 1))
fi

run guide-static create-react-app --guide
expect "guide static_site creates, checks and deletes via POST /v1/services" 0 \
  "create-react-app live - 1 resource(s) up and every check passed" \
  "cleanup: ok, deleted 1 resource(s)"
service_body_ok "guide static_site nests buildCommand and publishPath directly under serviceDetails with no runtime/plan" \
  '.type == "static_site" and .branch == "master"
   and .serviceDetails == {publishPath: "build", buildCommand: "yarn; yarn build"}
   and (.serviceDetails | has("runtime") | not) and (.serviceDetails | has("plan") | not)'

run guide-cron ruby-cron-job --guide
expect "guide cron_job triggers run, checks log and deletes via POST /v1/services" 0 \
  "ruby-cron-job live - 1 resource(s) up and every check passed" \
  "POST https://api.test/v1/cron-jobs/crn-guide/runs" "cleanup: ok, deleted 1 resource(s)"
service_body_ok "guide cron_job sends schedule and envSpecificDetails under serviceDetails" \
  '.type == "cron_job" and .branch == "master"
   and .serviceDetails == {runtime: "ruby", plan: "starter", schedule: "*/5 * * * *",
       envSpecificDetails: {buildCommand: "bundle install", startCommand: "bundle exec ruby main.rb"}}'
if [ ! -e "$tmp/state/deleted-crn-guide" ]; then
  echo "FAIL: guide cron_job did not delete crn-guide" >&2
  fails=$((fails + 1))
fi

run guide-fathom fathom-analytics --guide
expect "guide docker service with companion Postgres wires secret file and deletes both" 0 \
  "fathom-analytics live - 2 resource(s) up and every check passed" \
  "POST https://api.test/v1/postgres" "cleanup: ok, deleted 2 resource(s)"
service_body_ok "guide fathom-analytics carries fathom.env secret file with DB host and no bex-only fields" \
  '.type == "web_service" and .serviceDetails == {runtime: "docker", plan: "starter"}
   and (.secretFiles | length == 1) and .secretFiles[0].name == "fathom.env"
   and (.secretFiles[0].content | contains("FATHOM_DATABASE_HOST=\"dpg-guide\"") and contains("FATHOM_DATABASE_NAME=\"fathom\""))'
no_value_in_output "guide companion Postgres password never appears in stdout" bex-db-secret-9999
if [ ! -e "$tmp/state/deleted-dpg-guide" ] || [ ! -e "$tmp/state/deleted-srv-guide" ]; then
  echo "FAIL: guide companion Postgres did not clean up both resources" >&2
  fails=$((fails + 1))
fi

run live webdis --guide
expect "guide docker service with companion Key Value wires REDIS_HOST/PORT and deletes both" 0 \
  "webdis live - 2 resource(s) up and every check passed" \
  "POST https://api.test/v1/key-value" "cleanup: ok, deleted 2 resource(s)"
service_body_ok "guide webdis carries REDIS_HOST and REDIS_PORT envVars" \
  '.envVars == [{key: "REDIS_HOST", value: "red-guide"}, {key: "REDIS_PORT", value: "6379"}]'
if [ ! -e "$tmp/state/deleted-red-guide" ] || [ ! -e "$tmp/state/deleted-srv-guide" ]; then
  echo "FAIL: guide companion Key Value did not clean up both resources" >&2
  fails=$((fails + 1))
fi

GUIDE_SPEC='{"type":"web_service","branch":"main","rootDir":"apps/api","runtime":"node","buildCommand":"npm ci","startCommand":"npm start","plan":"starter","envVars":[{"key":"FOO","value":"bar"}]}' \
  CHECKS='http render-examples-live-fixture-g / Hello from Render!' run live fixture-g --guide
expect "guide spec with rootDir and envVars passes them in Render schema" 0 "fixture-g live - "
service_body_ok "guide rootDir and envVars appear at top level" \
  '.rootDir == "apps/api" and .envVars == [{key: "FOO", value: "bar"}]'

run guide-refused flask-hello-world --guide
expect "a refused guide POST /v1/services is stage validate" 1 \
  "flask-hello-world failed validate POST /v1/services answered 400: serviceDetails.runtime"

run build-failed flask-hello-world --guide --keep
expect "--guide --keep leaves the failed service without Blueprint wording" 1 \
  "flask-hello-world failed build" "cleanup: kept for triage, delete by hand: srv-guide"
if grep -q DELETE <<<"$calls"; then
  echo "FAIL: --guide --keep deleted something: $calls" >&2
  fails=$((fails + 1))
fi

# Refusals of rows lacking required settings (no API call is made).
for case_line in \
  'unknown-repo||no guide settings recorded for unknown-repo' \
  'missing-type|{"runtime":"node"}|missing or invalid type' \
  'static-no-publish|{"type":"static_site","buildCommand":"npm run build"}|static_site guide row requires publishPath' \
  'static-with-runtime|{"type":"static_site","publishPath":"dist","runtime":"node"}|static_site guide row cannot set runtime' \
  'web-no-runtime|{"type":"web_service","plan":"starter","buildCommand":"a","startCommand":"b"}|web_service guide row requires runtime' \
  'web-no-plan|{"type":"web_service","runtime":"docker"}|web_service guide row requires plan' \
  'native-no-start|{"type":"web_service","runtime":"rust","plan":"starter","buildCommand":"cargo build"}|native web_service guide row requires buildCommand and startCommand' \
  'native-no-build|{"type":"web_service","runtime":"rust","plan":"starter","startCommand":"cargo run"}|native web_service guide row requires buildCommand and startCommand' \
  'cron-no-schedule|{"type":"cron_job","runtime":"ruby","plan":"starter","buildCommand":"bundle install","startCommand":"ruby main.rb"}|cron_job guide row requires schedule'; do
  IFS='|' read -r label spec want_err <<<"$case_line"
  GUIDE_SPEC="$spec" run live "$label" --guide
  expect "guide refusal ($label)" 2 "error: " "$want_err"
  if [ -n "$calls" ]; then
    echo "FAIL: guide refusal ($label) made API calls: $calls" >&2
    fails=$((fails + 1))
  fi
done

run guide-db-leak fathom-analytics --guide
expect "a companion DB password echoed in an app log is masked" 1 \
  "fathom-analytics failed deploy render-examples-live-fathom-analytics (update_failed): Error: password authentication failed for [value]"
no_value_in_output "a failed companion run never prints the DB password" bex-db-secret-9999

run guide-web flask-hello-world --guide --value web:FOO=bar
expect "--guide refuses --value" 2 "error: --guide cannot be combined with --value or --values"

[ "$fails" -eq 0 ] || exit 1
