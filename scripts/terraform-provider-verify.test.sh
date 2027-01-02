#!/usr/bin/env bash
# Offline tests for scripts/terraform-provider-verify.sh (w9/m474): argument
# and work-directory refusals, the per-test result table, and the resource
# sweep against a fake bex API. No network, Terraform or provider clone.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
verify="$repo_root/scripts/terraform-provider-verify.sh"
helper="$repo_root/scripts/terraform-provider-verify/helper.py"
tmp="$(mktemp -d)"
server_pid=""
cleanup() {
  [ -z "$server_pid" ] || kill "$server_pid" 2>/dev/null || true
  rm -rf "$tmp"
}
trap cleanup EXIT

pass=0
fail() {
  echo "FAIL: $*" >&2
  exit 1
}
ok() {
  pass=$((pass + 1))
  echo "ok - $*"
}

# --- arguments and the work directory ------------------------------------

set +e
out="$(bash "$verify" 2>&1)"
code=$?
set -e
[ "$code" = 2 ] && grep -q "usage:" <<<"$out" || fail "no arguments should print usage and exit 2 (got $code)"
ok "no arguments: usage, exit 2"

set +e
out="$(bash "$verify" webservice bogus 2>&1)"
code=$?
set -e
[ "$code" = 2 ] && grep -q "unknown provider package 'bogus'" <<<"$out" || fail "an unknown package should be refused (got $code: $out)"
ok "unknown package refused before anything runs"

set +e
out="$(bash "$verify" examples render_web_service bogus 2>&1)"
code=$?
set -e
[ "$code" = 2 ] && grep -q "unknown example 'bogus'" <<<"$out" || fail "an unknown example should be refused (got $code: $out)"
ok "examples: an unknown example refused before anything runs"

set +e
out="$(bash "$verify" examples render_dedicated_ip 2>&1)"
code=$?
set -e
[ "$code" = 2 ] && grep -q "render_dedicated_ip is a recorded non-goal" <<<"$out" || fail "the dedicated IP example should be refused as a non-goal (got $code: $out)"
ok "examples: render_dedicated_ip refused as a recorded non-goal"

set +e
out="$(bash "$verify" examples webservice 2>&1)"
code=$?
set -e
[ "$code" = 2 ] && grep -q "unknown example 'webservice'" <<<"$out" || fail "a package name is not an example (got $code: $out)"
ok "examples: a package name is not an example"

set +e
out="$(env -u BEX_API_URL bash "$verify" webservice 2>&1)"
code=$?
set -e
[ "$code" != 0 ] && grep -q "BEX_API_URL" <<<"$out" || fail "a missing BEX_API_URL should be refused (got $code)"
ok "missing BEX_API_URL refused"

inside="$repo_root/.tf-verify-test-$$/work"
set +e
out="$(BEX_API_URL=http://127.0.0.1:9 RENDER_API_KEY=k RENDER_OWNER_ID=tea-x TF_VERIFY_WORKDIR="$inside" \
  bash "$verify" webservice 2>&1)"
code=$?
set -e
[ "$code" = 2 ] && grep -q "inside the repository" <<<"$out" || fail "a work directory in the repository should be refused (got $code: $out)"
[ ! -e "$repo_root/.tf-verify-test-$$" ] || fail "the refused work directory was created in the repository"
ok "work directory inside the repository refused, nothing created"

ln -s "$repo_root/scripts" "$tmp/into-repo"
set +e
out="$(BEX_API_URL=http://127.0.0.1:9 RENDER_API_KEY=k RENDER_OWNER_ID=tea-x TF_VERIFY_WORKDIR="$tmp/into-repo/new-dir" \
  bash "$verify" project 2>&1)"
code=$?
set -e
[ "$code" = 2 ] && grep -q "inside the repository" <<<"$out" || fail "a symlink into the repository should be refused (got $code: $out)"
[ ! -e "$repo_root/scripts/new-dir" ] || fail "the refused symlinked work directory was created"
ok "symlinked work directory resolving into the repository refused"

# --- the result table ------------------------------------------------------

src="$tmp/src"
pkg_dir="$src/internal/provider/fakepkg"
mkdir -p "$pkg_dir/resource/internal" "$src/internal/provider/emptypkg"
cat >"$pkg_dir/resource/resource_test.go" <<'GO'
package resource_test

func TestLive(t *testing.T) {
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: th.SetupRecordingProvider(t, "live_cassette")})
}

func TestBroken(t *testing.T) {
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: th.SetupRecordingProviderConfigureWait(t, "broken_cassette", true)})
}

func TestDrift(t *testing.T) {
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: th.SetupRecordingProvider(t, "drift_cassette")})
}

func TestFake(t *testing.T) {
	fakeServer := httptest.NewServer(nil)
	_ = fakeServer
}
GO
cat >"$pkg_dir/resource/internal/update_test.go" <<'GO'
package internal

func TestUnit(t *testing.T) {}
GO

# cassette FILE INTERACTION...: a go-vcr cassette in the layout the
# provider's recorder writes, one INTERACTION per `METHOD PATH CODE
# [RETRY_AFTER|- [CODE_IN_BODY|- [RATELIMIT_RESET]]]`. Header names are
# written as Go canonicalizes them (`Ratelimit-Reset`).
cassette() {
  local file="$1" i=0 method path code retry body reset
  shift
  mkdir -p "$(dirname "$file")"
  {
    printf -- '---\nversion: 2\ninteractions:\n'
    for spec in "$@"; do
      read -r method path code retry body reset <<<"$spec"
      [ "${body:-}" != - ] || body=
      printf '    - id: %s\n      request:\n        proto: HTTP/1.1\n' "$i"
      printf "        body: '{\"name\":\"x\"}'\n        headers:\n            Authorization:\n                - some-api-key\n"
      printf '        url: https://api.testing.render.com%s\n        method: %s\n' "$path" "$method"
      printf '      response:\n        proto: HTTP/2.0\n        body: |\n            {"code":"%s","message":"m"}\n' "${body:-}"
      printf '        headers:\n            Content-Type:\n                - application/json; charset=utf-8\n'
      [ -z "${reset:-}" ] || printf '            Ratelimit-Reset:\n                - "%s"\n' "$reset"
      [ -z "${retry:-}" ] || [ "$retry" = - ] || printf '            Retry-After:\n                - "%s"\n' "$retry"
      printf '        status: %s\n        code: %s\n        duration: 1ms\n' "$code" "$code"
      i=$((i + 1))
    done
  } >"$file"
}

# Render's recording of TestLive creates a project and two services; the
# refused create was not counted.
cassette "$pkg_dir/resource/testdata/live_cassette.yaml" "POST /v1/projects 201" "POST /v1/services 201" \
  "GET /v1/services/srv-1 200" "POST /v1/services 429 30 - 59" "POST /v1/services?x=1 201"
listed="$(python3 -I "$helper" tests "$src" fakepkg)"
[ "$listed" = "$(printf 'resource\tTestBroken\tbex\t0\tbroken_cassette\nresource\tTestDrift\tbex\t0\tdrift_cassette\nresource\tTestFake\toffline\t0\t-\nresource\tTestLive\tbex\t2\tlive_cassette\nresource/internal\tTestUnit\toffline\t0\t-')" ] ||
  fail "tests should list every top-level test with its directory, target, Render's service creates and cassettes: $listed"
[ -z "$(python3 -I "$helper" tests "$src" emptypkg)" ] || fail "a package with no tests lists none"
ok "tests: each test with its directory, target, the service creates Render's recording made, and its cassettes"

python3 -I - "$helper" "$pkg_dir/resource/testdata/live_cassette.yaml" <<'PY' || fail "the cassette reader and the rate-limit rules"
import importlib.util, sys
spec = importlib.util.spec_from_file_location("helper", sys.argv[1])
h = importlib.util.module_from_spec(spec)
spec.loader.exec_module(h)
got = h.cassette_interactions(sys.argv[2])
assert [(i["method"], i["uri"], i["code"], i["retry_after"], i["reset"]) for i in got] == [
    ("POST", "/v1/projects", 201, None, None),
    ("POST", "/v1/services", 201, None, None),
    ("GET", "/v1/services/srv-1", 200, None, None),
    ("POST", "/v1/services", 429, 30, 59),
    ("POST", "/v1/services?x=1", 201, None, None),
], got
assert h.cassette_interactions(sys.argv[2] + ".missing") == []

def it(method, uri, code, retry=None, body="", reset=None):
    return {"method": method, "path": uri.split("?")[0], "uri": uri, "code": code, "retry_after": retry, "reset": reset, "response": body}

create = it("POST", "/v1/services", 201)
stop = h.rate_limit_stop
# Stopped at its first request, or at a create after the project it made.
assert stop([it("POST", "/v1/services", 429, 180)]) == ("429 on POST /v1/services", 180)
assert stop([it("POST", "/v1/projects", 201), it("POST", "/v1/services", 429), it("DELETE", "/v1/projects/p", 204)]) == ("429 on POST /v1/services", None)
assert stop([it("PATCH", "/v1/services/srv-1", 503, 600, '{"code":"GITHUB_RATE_LIMITED"}')]) == ("GITHUB_RATE_LIMITED on PATCH /v1/services/srv-1", 600)
# A 429 waits for the later of Retry-After and RateLimit-Reset (w22/082): one
# token back is not the burst a test's writes need. A GITHUB_RATE_LIMITED
# 503's RateLimit-Reset is bex's own row, not GitHub's limit.
assert stop([it("PUT", "/v1/services/srv-1/secret-files", 429, 1, reset=59)]) == ("429 on PUT /v1/services/srv-1/secret-files", 59)
assert stop([it("PUT", "/v1/services/srv-1/secret-files", 429, 30, reset=5)]) == ("429 on PUT /v1/services/srv-1/secret-files", 30)
assert stop([it("PUT", "/v1/services/srv-1/secret-files", 429, reset=40)]) == ("429 on PUT /v1/services/srv-1/secret-files", 40)
assert stop([it("PATCH", "/v1/services/srv-1", 503, 600, '{"code":"GITHUB_RATE_LIMITED"}', reset=3000)]) == ("GITHUB_RATE_LIMITED on PATCH /v1/services/srv-1", 600)
# Any other refusal first is another reason; a 404 read is none; a GET the
# provider retried past is not where it stopped.
assert stop([it("POST", "/v1/services", 400), it("GET", "/v1/x", 429)]) is None
assert stop([it("POST", "/v1/services", 503, None, '{"code":"REQUEST_TIMEOUT"}')]) is None
assert stop([create, it("GET", "/v1/logs/streams/resource/srv-1", 404), it("POST", "/v1/services", 429, 5)]) == ("429 on POST /v1/services", 5)
assert stop([it("GET", "/v1/services/srv-1", 429), it("GET", "/v1/services/srv-1", 200), it("PATCH", "/v1/services/srv-1", 400)]) is None
assert stop([it("GET", "/v1/services/srv-1", 429), it("GET", "/v1/services/srv-1", 429, 9)]) == ("429 on GET /v1/services/srv-1", 9)
assert stop([create, create]) is None and stop([]) is None

pace = h.pace_wait
now = 100000.0
assert pace([], 1, now) == 0
assert pace([(now - 10, 19)], 1, now) == 0
assert pace([(now - 10, 19)], 0, now) == 0
assert pace([(now - 3590, 20)], 1, now) == 10, pace([(now - 3590, 20)], 1, now)
assert pace([(now - 3600, 20)], 1, now) == 0, "an entry an hour old has left the window"
assert pace([(now - 3500, 5), (now - 3000, 10), (now - 100, 5)], 2, now) == 100
assert pace([(now - 3500, 5), (now - 3000, 10), (now - 100, 5)], 6, now) == 600
assert pace([(now - 3500, 1), (now - 3400, 0), (now - 5000, 20), (now - 50, 19)], 2, now) == 3550
PY
ok "cassettes: read in go-vcr's layout; a rate-limit stop is the first refusal; pacing keeps 20 creates in any hour"

base=terraform-provider-render/internal/provider/fakepkg
event() { jq -nc --arg p "$base/$1" --arg t "$2" --arg a "$3" --arg o "${4:-}" --argjson e "${5:-0}" \
  '{Package:$p,Test:$t,Action:$a} + (if $a=="output" then {Output:$o} else {Elapsed:$e} end)'; }
{
  event resource TestLive run
  event resource TestLive pass "" 12.4
  event resource TestLive/sub fail "" 1
  event resource TestBroken run
  event resource TestBroken output $'    resource_test.go:17: Step 1/3 error: Error running apply: exit status 1\n'
  event resource TestBroken output $'        Error: Error creating service\n'
  event resource TestBroken output $'          with render_cron_job.cron,\n'
  event resource TestBroken output $'          on main.tf line 1, in resource "render_cron_job" "cron":\n'
  event resource TestBroken output $'        Could not create service, unexpected error: a | b conflict\n'
  event resource TestBroken output $'--- FAIL: TestBroken (3.00s)\n'
  event resource TestBroken fail "" 3
  event resource TestDrift run
  event resource TestDrift output $'    resource_test.go:30: Step 2/3 error: After applying this test step, the non-refresh plan was not empty.\n'
  event resource TestDrift output $'        stdout:\n'
  event resource TestDrift output $'          ~ region = "frankfurt" -> "oregon" # forces replacement\n'
  event resource TestDrift output $'          ~ name   = "a" -> "b"\n'
  event resource TestDrift output $'          ~ plan   = "x" -> "y"\n'
  event resource TestDrift fail "" 5
  event resource TestFake fail "" 0
  event resource/internal TestUnit pass "" 0
} >"$tmp/log.json"

set +e
table="$(python3 -I "$helper" summarize "$src" fakepkg "$tmp/log.json")"
code=$?
set -e
[ "$code" = 1 ] || fail "a failing bex test should exit 1 (got $code)"
grep -qxF '| fakepkg/resource | TestLive | bex | PASS | 12 | - |' <<<"$table" || fail "TestLive row: $table"
grep -qxF '| fakepkg/resource | TestBroken | bex | FAIL | 3 | Step 1/3 error: Error running apply: exit status 1 — Error creating service Could not create service, unexpected error: a \| b conflict |' <<<"$table" ||
  fail "TestBroken row should name the step and the error, with | escaped: $table"
grep -qxF '| fakepkg/resource | TestDrift | bex | FAIL | 5 | Step 2/3 error: After applying this test step, the non-refresh plan was not empty. — ~ region = "frankfurt" -> "oregon" # forces replacement ~ name   = "a" -> "b" |' <<<"$table" ||
  fail "TestDrift row should name the first attributes the plan changes: $table"
grep -qxF '| fakepkg/resource | TestFake | offline | FAIL | 0 | - |' <<<"$table" || fail "a test without the recording provider is offline: $table"
grep -qxF '| fakepkg/resource/internal | TestUnit | offline | PASS | 0 | - |' <<<"$table" || fail "TestUnit row: $table"
! grep -q 'TestLive/sub' <<<"$table" || fail "subtests are not rows"
ok "table: one row per top-level test, bex vs offline, first error"

grep -v -e '"TestBroken"' -e '"TestDrift"' "$tmp/log.json" >"$tmp/offline-only.json"
python3 -I "$helper" summarize "$src" fakepkg "$tmp/offline-only.json" >/dev/null ||
  fail "an offline-only failure says nothing about bex and should not fail the run"
ok "an offline test's failure does not grade bex"

echo '{"Package":"terraform-provider-render/internal/provider/fakepkg/resource","Action":"output","Output":"FAIL\tterraform-provider-render/internal/provider/fakepkg/resource [build failed]\n"}' >"$tmp/build.json"
set +e
table="$(python3 -I "$helper" summarize "$src" fakepkg "$tmp/build.json")"
code=$?
set -e
[ "$code" = 1 ] && grep -q '| fakepkg/resource | (build) | - | FAIL |' <<<"$table" || fail "a build failure should be a failing row (got $code: $table)"
ok "a package that does not compile fails"

: >"$tmp/empty.json"
table="$(python3 -I "$helper" summarize "$src" emptypkg "$tmp/empty.json")"
grep -q '| emptypkg | (none) |' <<<"$table" || fail "a package with no tests should say so: $table"
ok "a package with no tests is a row"

# --- the sweep ---------------------------------------------------------------

cat >"$tmp/fake_api.py" <<'PY'
import json, sys, urllib.parse
from http.server import BaseHTTPRequestHandler, HTTPServer

# collection -> {id: name}; wrapped list items like Render's {cursor, <kind>}
state = {"services": {f"srv-old{i:03d}": f"old-{i}" for i in range(120)}, "postgres": {}, "projects": {}, "registrycredentials": {}}
kinds = {"services": "service", "postgres": "postgres", "projects": "project"}
stuck, deletes, forbidden = set(), [], set()
# API keys minted and revoked through the session (w22/m1043); a scoped key
# lists nothing here, so a snapshot or sweep run with one fails.
keys = {"minted": [], "revoked": [], "refuse": False}
SESSION = "__Host-ory_kratos_session=sess-test"
# Render's owner notification settings for tea-test (w10/m1182), and every
# PATCH body they took.
OWNER = "/v1/notification-settings/owners/tea-test"
owner = {"emailEnabled": True, "notificationsToSend": "failure", "patches": []}

class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def send(self, code, body=None):
        data = json.dumps(body).encode() if body is not None else b""
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)
    def do_GET(self):
        u = urllib.parse.urlparse(self.path)
        q = urllib.parse.parse_qs(u.query)
        if u.path == "/control/deletes":
            return self.send(200, deletes)
        if u.path == "/control/state":
            return self.send(200, state)
        if u.path == "/control/keys":
            return self.send(200, keys)
        if u.path == "/control/owner":
            return self.send(200, owner)
        if self.headers.get("Authorization") != "Bearer test-key":
            return self.send(401, {"message": "unauthorized"})
        # As production's edge does (Cloudflare error 1010).
        if self.headers.get("User-Agent", "").startswith("Python-urllib"):
            return self.send(403)
        if u.path == OWNER:
            return self.send(200, {"ownerId": "tea-test", "emailEnabled": owner["emailEnabled"],
                                   "notificationsToSend": owner["notificationsToSend"], "previewNotificationsEnabled": False})
        coll = u.path.removeprefix("/v1/")
        if coll in forbidden:
            return self.send(403, {"message": "forbidden"})
        if coll == "env-groups":
            return self.send(503, {"code": "SECRETS_UNAVAILABLE"})
        if coll not in state:
            return self.send(404, {"message": "not found"})
        if q.get("ownerId") != ["tea-test"]:
            return self.send(400, {"message": "ownerId"})
        ids = sorted(state[coll])
        limit = int(q.get("limit", ["20"])[0])
        start = ids.index(q["cursor"][0]) + 1 if "cursor" in q else 0
        page = ids[start:start + limit]
        if coll == "registrycredentials":
            return self.send(200, [{"id": i, "name": state[coll][i]} for i in page])
        return self.send(200, [{"cursor": i, kinds[coll]: {"id": i, "name": state[coll][i]}} for i in page])
    def do_POST(self):
        u = urllib.parse.urlparse(self.path)
        q = {k: v[0] for k, v in urllib.parse.parse_qs(u.query).items()}
        if u.path == "/control/add":
            state[q["collection"]][q["id"]] = q["name"]
            if q.get("stuck"):
                stuck.add(q["id"])
            return self.send(200, {})
        if u.path == "/control/forbid":
            (forbidden.discard if q.get("off") else forbidden.add)(q["collection"])
            return self.send(200, {})
        if u.path == "/control/refuse-mint":
            keys["refuse"] = not q.get("off")
            return self.send(200, {})
        if u.path == "/control/owner":
            owner.update(emailEnabled=q["email"] == "true", notificationsToSend=q["level"], patches=[])
            return self.send(200, {})
        if u.path == "/v1/api-keys":
            if self.headers.get("Cookie") != SESSION:
                return self.send(401, {"message": "unauthorized"})
            if keys["refuse"]:
                return self.send(403, {"message": "a grant above the creator's role"})
            body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            n = len(keys["minted"]) + 1
            keys["minted"].append(body)
            return self.send(201, {"id": f"key-{n}", "name": body["name"], "key": f"bex_key{n}_scopedsecret{n}"})
        self.send(404)
    def do_PATCH(self):
        if self.path != OWNER or self.headers.get("Authorization") != "Bearer test-key":
            return self.send(404)
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        owner["patches"].append(body)
        owner.update({k: v for k, v in body.items() if k in ("emailEnabled", "notificationsToSend")})
        self.do_GET()
    def do_DELETE(self):
        u = urllib.parse.urlparse(self.path)
        if u.path.startswith("/v1/api-keys/"):
            if self.headers.get("Cookie") != SESSION:
                return self.send(401, {"message": "unauthorized"})
            keys["revoked"].append(u.path.removeprefix("/v1/api-keys/") + "?" + u.query)
            return self.send(204)
        coll, _, rid = self.path.removeprefix("/v1/").partition("/")
        deletes.append(f"{coll}/{rid}")
        if rid not in stuck:
            state[coll].pop(rid, None)
        self.send(204)

srv = HTTPServer(("127.0.0.1", 0), H)
open(sys.argv[1], "w").write(str(srv.server_address[1]))
srv.serve_forever()
PY
python3 -I "$tmp/fake_api.py" "$tmp/port" &
server_pid=$!
for _ in $(seq 1 50); do [ -s "$tmp/port" ] && break; sleep 0.1; done
[ -s "$tmp/port" ] || fail "the fake API did not start"
api="http://127.0.0.1:$(cat "$tmp/port")"
add() { curl -sf -X POST "$api/control/add?collection=$1&id=$2&name=$3${4:+&stuck=1}" >/dev/null; }
export BEX_API_URL="$api/v1/" RENDER_API_KEY=test-key RENDER_OWNER_ID=tea-test TF_VERIFY_SWEEP_WAIT=0

python3 -I "$helper" snapshot "$tmp/before.json" 2>"$tmp/snapshot.err" || fail "the snapshot should list every collection: $(cat "$tmp/snapshot.err")"
[ "$(jq '.services | length' "$tmp/before.json")" = 120 ] || fail "the snapshot should follow the cursor past one page"
grep -q "GET /env-groups answered 503" "$tmp/snapshot.err" || fail "an unavailable collection should be noted"
ok "snapshot pages through every collection; an unavailable one is noted, not fatal"

add services srv-new1 web
add services srv-zzz2 cron
add postgres dpg-new1 db
add projects prj-new1 first
add registrycredentials rgc-new1 creds
python3 -I "$helper" sweep "$tmp/before.json" >"$tmp/sweep.out" 2>&1 || fail "the sweep should succeed: $(cat "$tmp/sweep.out")"
deletes="$(curl -sf "$api/control/deletes" | jq -r '.[]')"
[ "$(sort <<<"$deletes" | tr '\n' ' ')" = "postgres/dpg-new1 projects/prj-new1 registrycredentials/rgc-new1 services/srv-new1 services/srv-zzz2 " ] ||
  fail "the sweep should delete exactly the resources created after the snapshot: $deletes"
[ "$(tail -1 <<<"$deletes")" = projects/prj-new1 ] || fail "projects should be deleted last: $deletes"
[ "$(curl -sf "$api/control/state" | jq '.services | length')" = 120 ] || fail "the pre-existing services should be untouched"
grep -q "swept services/srv-zzz2 (cron): DELETE 204" "$tmp/sweep.out" || fail "the sweep should report each deletion: $(cat "$tmp/sweep.out")"
ok "sweep deletes only what appeared during the run, services first and projects last"

add services srv-new3 survivor stuck
set +e
python3 -I "$helper" sweep "$tmp/before.json" >"$tmp/sweep.out" 2>&1
code=$?
set -e
[ "$code" = 1 ] && grep -q "still listed after the sweep: services/srv-new3" "$tmp/sweep.out" ||
  fail "a resource that survives its DELETE should fail the sweep (got $code: $(cat "$tmp/sweep.out"))"
ok "a resource still listed after its DELETE fails the sweep"

curl -sf -X POST "$api/control/forbid?collection=services" >/dev/null
set +e
python3 -I "$helper" snapshot "$tmp/forbidden.json" >"$tmp/forbidden.out" 2>&1
code=$?
set -e
curl -sf -X POST "$api/control/forbid?collection=services&off=1" >/dev/null
[ "$code" != 0 ] && grep -q "GET /services answered 403; the sweep cannot see what was created" "$tmp/forbidden.out" ||
  fail "a refused list should stop the run, not read as empty (got $code: $(cat "$tmp/forbidden.out"))"
ok "a list the API refuses stops the run instead of reading as empty"

# --- the registry examples (w22/m1042) ----------------------------------------

# Fragments of the pinned examples (examples/resources/*/resource.tf at
# provider_commit), each carrying what a pass changes.
ex="$tmp/provider/examples/resources"
mkdir -p "$ex/render_background_worker" "$ex/render_postgres" "$ex/render_web_service"
cat >"$ex/render_background_worker/resource.tf" <<'TF'
resource "render_background_worker" "git_example" {
  name = "git-background-worker"
  runtime_source = {
    native_runtime = {
      repo_url = "https://github.com/example/git-repo"
      runtime  = "node"
    }
  }
  previews = {
    generation = "off"
  }
}
TF
cat >"$ex/render_postgres/resource.tf" <<'TF'
resource "render_postgres" "example" {
  name = "example-postgres-instance"
  parameter_overrides = {
    max_connections = "200"
  }
  read_replicas = [{
    name = "read-replica"
    parameter_overrides = {
      max_connections = "150"
    }
  }]
}
TF
cat >"$ex/render_web_service/resource.tf" <<'TF'
resource "render_web_service" "web" {
  name = "terraform-web-service"
  env_vars = {
    "key1" = { value = "a } brace in a string" },
  }
  previews = {
    generation = "automatic"
  }
  notification_override = {
    preview_notifications_enabled = "true"
    notifications_to_send         = "failure"
  }
  log_stream_override = {
    setting = "drop"
  }
}
TF
printf '# Import this resource using the service ID\nterraform import render_web_service.resource_name srv-cmtus5u22nds73amqgkg' >"$ex/render_web_service/import.sh"

out="$(python3 -I "$helper" example-config "$ex/render_background_worker" "$tmp/cfg/worker" written 9.9.9)"
grep -qF '"https://github.com/render-examples/express-hello-world"' "$tmp/cfg/worker/main.tf" &&
  ! grep -q "example/git-repo" "$tmp/cfg/worker/main.tf" || fail "the placeholder repository should be substituted: $(cat "$tmp/cfg/worker/main.tf")"
grep -qF '"https://github.com/example/git-repo" -> "https://github.com/render-examples/express-hello-world"' <<<"$out" ||
  fail "each substitution should be printed: $out"
grep -qF 'generation = "off"' "$tmp/cfg/worker/main.tf" || fail "previews off is no omission and stays"
grep -qF 'source  = "render-oss/render"' "$tmp/cfg/worker/providers.tf" && grep -qF 'version = "9.9.9"' "$tmp/cfg/worker/providers.tf" ||
  fail "providers.tf should pin the registry release: $(cat "$tmp/cfg/worker/providers.tf")"
ok "example-config: placeholders substituted and printed, the registry release pinned"

python3 -I "$helper" example-config "$ex/render_web_service" "$tmp/cfg/web-written" written 9.9.9 >/dev/null
cmp -s "$ex/render_web_service/resource.tf" "$tmp/cfg/web-written/main.tf" || fail "the written pass runs the example unchanged"
out="$(python3 -I "$helper" example-config "$ex/render_web_service" "$tmp/cfg/web" stripped 9.9.9)"
web="$(cat "$tmp/cfg/web/main.tf")"
! grep -q 'previews\|preview_notifications_enabled' <<<"$web" ||
  fail "the stripped pass removes previews and preview notifications true: $web"
grep -qF 'setting = "drop"' <<<"$web" || fail "log_stream_override is served since w6/m1002 and stays: $web"
grep -qF 'notifications_to_send         = "failure"' <<<"$web" && grep -qF '"key1" = { value = "a } brace in a string" },' <<<"$web" &&
  grep -q '^}$' <<<"$web" || fail "the stripped pass keeps everything else, a brace in a string included: $web"
[ "$(grep -c removed <<<"$out")" = 2 ] || fail "each removal should be printed: $out"
python3 -I "$helper" example-config "$ex/render_postgres" "$tmp/cfg/pg" stripped 9.9.9 >/dev/null
! grep -q parameter_overrides "$tmp/cfg/pg/main.tf" && grep -qF 'name = "read-replica"' "$tmp/cfg/pg/main.tf" ||
  fail "parameter_overrides is removed at the top and in a read replica: $(cat "$tmp/cfg/pg/main.tf")"
ok "example-config: the stripped pass removes exactly the recorded omissions"

# A fake terraform: plan answers FAKE_TF_PLAN_EXIT, show -json the resource
# the example declares (its import shows FAKE_TF_IMPORTED_NAME), and every
# call is logged.
cat >"$tmp/terraform" <<'SH'
#!/usr/bin/env bash
echo "$PWD $*" >>"$FAKE_TF_LOG"
name=terraform-web-service
case "$1" in
init | apply | destroy) exit 0 ;;
plan)
  echo '  # render_web_service.web will be updated in-place'
  echo '      ~ name = "terraform-web-service" -> "renamed"'
  exit "${FAKE_TF_PLAN_EXIT:-0}"
  ;;
import) touch imported; exit 0 ;;
show)
  [ ! -e imported ] || name="${FAKE_TF_IMPORTED_NAME:-$name}"
  printf '{"values":{"root_module":{"resources":[{"address":"render_web_service.web","values":{"id":"srv-fake1","name":"%s"}}]}}}\n' "$name"
  ;;
esac
SH
chmod +x "$tmp/terraform"
export FAKE_TF_LOG="$tmp/tf.log"

run_examples() {
  set +e
  table="$(python3 -I "$helper" examples "$ex" "$tmp/work" "$tmp/terraform" 9.9.9 render_web_service 2>"$tmp/examples.err")"
  code=$?
  set -e
}

: >"$FAKE_TF_LOG"
run_examples
[ "$code" = 0 ] || fail "a clean example should pass (got $code: $table $(cat "$tmp/examples.err"))"
grep -qxF '| render_web_service | written | ok | ok | ok | ok | 0 | - |' <<<"$table" || fail "written row: $table"
grep -qxF '| render_web_service | stripped | ok | ok | ok | ok | 0 | - |' <<<"$table" || fail "stripped row: $table"
grep -q "/examples/written/render_web_service/import import -no-color render_web_service.web srv-fake1$" "$FAKE_TF_LOG" ||
  fail "import.sh should import the applied id at the example's address in a fresh directory, not its placeholders: $(cat "$FAKE_TF_LOG")"
grep -qF "render_web_service (written): import.sh's render_web_service.resource_name -> render_web_service.web" <<<"$table" ||
  fail "the import address substitution should be listed: $table"
grep -q "/examples/stripped/render_web_service/apply destroy " "$FAKE_TF_LOG" || fail "each pass should destroy what it applied"
grep -qF 'render_web_service (stripped): removed previews with generation other than off ×1' <<<"$table" || fail "the changes should be listed: $table"
ok "examples: apply, an empty second plan, import of the applied id, destroy, per pass"

FAKE_TF_PLAN_EXIT=2 run_examples
[ "$code" = 1 ] || fail "a second plan with changes should fail the run (got $code)"
grep -qF '| render_web_service | written | ok | FAIL | ok | ok | 0 | plan: # render_web_service.web will be updated in-place ~ name = "terraform-web-service" -> "renamed" |' <<<"$table" ||
  fail "a non-empty second plan is a failing grade naming the change: $table"
ok "examples: a second plan that is not empty fails, naming what it would change"

FAKE_TF_PLAN_EXIT=1 run_examples
grep -q '| render_web_service | written | ok | FAIL |' <<<"$table" && [ "$code" = 1 ] || fail "a plan error should fail: $table"
FAKE_TF_IMPORTED_NAME=other run_examples
[ "$code" = 0 ] && grep -qF '| render_web_service | written | ok | ok | ok, differs: name | ok | 0 | - |' <<<"$table" ||
  fail "an import reading back other values passes and names them (got $code: $table)"
ok "examples: a plan error fails; an import that reads back other values names them"

python3 -I - "$helper" <<'PY' || fail "import_id should take the id with the placeholder's prefix"
import importlib.util, sys
spec = importlib.util.spec_from_file_location("helper", sys.argv[1])
h = importlib.util.module_from_spec(spec)
spec.loader.exec_module(h)
assert h.import_id({"id": "srv-1"}, "srv-cmtus5u22nds73amqgkg") == "srv-1"
assert h.import_id({"id": "lnk", "env_group_id": "evg-2", "service_ids": ["srv-3"]}, "evg-comelc212bfj73aa6550") == "evg-2"
PY
ok "examples: render_env_group_link imports by its env group id"

python3 -I - "$helper" <<'PY' || fail "differing should name the nested attribute that differs, never a value"
import importlib.util, sys
spec = importlib.util.spec_from_file_location("helper", sys.argv[1])
h = importlib.util.module_from_spec(spec)
spec.loader.exec_module(h)
applied = {"id": "evg-1", "env_vars": {"A": {"value": "s3cret", "generate_value": True}, "B": {"value": "x"}}, "num_instances": 2}
imported = {"id": "evg-1", "env_vars": {"A": {"value": "s3cret", "generate_value": False}, "B": {"value": "x"}}, "num_instances": 1}
got = h.differing(applied, imported)
assert got == ["env_vars.A.generate_value", "num_instances"], got
PY
ok "examples: an import difference is named by its attribute path"

python3 -I - "$helper" <<'PY' || fail "data_source_reads should compare each data source with its resource"
import importlib.util, sys
spec = importlib.util.spec_from_file_location("helper", sys.argv[1])
h = importlib.util.module_from_spec(spec)
spec.loader.exec_module(h)
state = {
    "render_project.a": {"id": "prj-1", "name": "a", "environments": {"p": {"id": "evm-1"}}},
    "render_project.b": {"id": "prj-2", "name": "b"},
    "render_webhook.w": {"id": "whk-1", "name": "w", "secret": "s"},
    "data.render_project.b": {"id": "prj-2", "name": "b"},
    "data.render_project.a": {"id": "prj-1", "name": "a", "environments": {"p": {"id": "evm-2"}}},
    "data.render_webhook.w": {"id": "whk-1", "name": "w"},
    "data.render_cron_job.c": {"id": "crn-1"},
}
got = h.data_source_reads(state)
assert got == [
    "data.render_cron_job.c: no render_cron_job in the configuration",
    "data.render_project.a: differs: environments.p.id",
    "data.render_project.b: ok",
    "data.render_webhook.w: ok",
], got
PY
ok "a data source is compared with the resource of its id, on the attributes both carry"

set +e
out="$(bash "$verify" supplementary bogus 2>&1)"
code=$?
set -e
[ "$code" = 2 ] && grep -q "unknown supplementary 'bogus'" <<<"$out" || fail "an unknown supplementary configuration should be refused (got $code: $out)"
ok "supplementary: an unknown configuration refused"

# Each supplementary configuration's import.sh imports resources its
# resource.tf declares, so the import grade cannot miss by a typo.
for dir in "$repo_root"/scripts/terraform-provider-verify/supplementary/*/; do
  [ -f "$dir/resource.tf" ] && [ -f "$dir/import.sh" ] || fail "$dir needs resource.tf and import.sh"
  n=0
  while read -r address; do
    n=$((n + 1))
    grep -q "^resource \"${address%%.*}\" \"${address#*.}\"" "$dir/resource.tf" || fail "$dir/import.sh imports $address, which resource.tf does not declare"
  done < <(sed -n 's/^terraform import \([^ ]*\) .*/\1/p' "$dir/import.sh")
  [ "$n" -gt 0 ] || fail "$dir/import.sh imports nothing"
done
ok "supplementary: every import names a resource its configuration declares"

# --- a key with chosen grants (w22/m1043) -------------------------------------

# A package run end to end against the fake API, with a work directory that
# already holds the pinned Terraform and provider clone, and `git` and `go`
# shims: `go test` logs the key it was given, may leave a service behind for
# the sweep, and passes or fails as FAKE_GO_FAIL says.
provider_commit="$(sed -n 's/^provider_commit=\([0-9a-f]*\).*/\1/p' "$verify")"
work="$tmp/scoped-work"
mkdir -p "$work/terraform" "$work/terraform-provider-render/.git" "$work/terraform-provider-render/internal/provider/project/resource" "$tmp/bin"
cat >"$work/terraform-provider-render/internal/provider/project/resource/resource_test.go" <<'GO'
package resource_test

func TestProject(t *testing.T) {
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: th.SetupRecordingProvider(t, "project_cassette")})
}
GO
printf '#!/usr/bin/env bash\necho "Terraform v%s"\n' "$(sed -n 's/^terraform_version=//p' "$verify")" >"$work/terraform/terraform"
cat >"$tmp/bin/git" <<SH
#!/usr/bin/env bash
case " \$* " in *" rev-parse HEAD "*) echo $provider_commit ;; esac
exit 0
SH
# FAKE_GO_ATTEMPTS (w22/077): one `<recording>:<pass|fail>` per run of the
# test; run N copies the Nth recording over FAKE_GO_CASSETTE, as the
# provider's recorder writes its cassette, and answers its result.
cat >"$tmp/bin/go" <<'SH'
#!/usr/bin/env bash
test="$(sed -n 's/.*-run ^\(Test[A-Za-z]*\)\$.*/\1/p' <<<"$*")"
echo "$test $RENDER_API_KEY" >>"$FAKE_GO_KEYS"
[ -z "${FAKE_GO_LEAVE:-}" ] || curl -sf -X POST "$FAKE_API/control/add?collection=services&id=$FAKE_GO_LEAVE&name=left-by-$test" >/dev/null
last="${!#}"
pkg="terraform-provider-render/${last#./}"
# The workspace notification setting this test ran under (w10/m1182).
[ -z "${FAKE_GO_OWNER_LOG:-}" ] ||
  curl -sf "$FAKE_API/control/owner" | jq -r --arg p "${last#./internal/provider/}" '"\($p) \(.emailEnabled) \(.notificationsToSend)"' >>"$FAKE_GO_OWNER_LOG"
echo "{\"Action\":\"run\",\"Package\":\"$pkg\",\"Test\":\"$test\"}"
action=pass
[ -z "${FAKE_GO_FAIL:-}" ] || action=fail
if [ -n "${FAKE_GO_ATTEMPTS:-}" ]; then
  read -ra attempts <<<"$FAKE_GO_ATTEMPTS"
  n="$(grep -c "^$test " "$FAKE_GO_KEYS")"
  spec="${attempts[$((n - 1))]}"
  cp "${spec%%:*}" "$FAKE_GO_CASSETTE"
  action="${spec##*:}"
  [ "$action" = pass ] ||
    echo "{\"Action\":\"output\",\"Package\":\"$pkg\",\"Test\":\"$test\",\"Output\":\"    resource_test.go:9: Step 1/1 error: run $n, $(basename "${spec%%:*}")\\n\"}"
fi
echo "{\"Action\":\"$action\",\"Package\":\"$pkg\",\"Test\":\"$test\",\"Elapsed\":1}"
SH
# The script's waits, logged instead of slept.
printf '#!/usr/bin/env bash\necho "$1" >>"$FAKE_SLEEPS"\n' >"$tmp/bin/sleep"
chmod +x "$work/terraform/terraform" "$tmp/bin/git" "$tmp/bin/go" "$tmp/bin/sleep"
printf '127.0.0.1\tFALSE\t/\tTRUE\t0\t__Host-ory_kratos_session\tsess-test\n' >"$tmp/session.jar"
chmod 600 "$tmp/session.jar"
export FAKE_API="$api" FAKE_GO_KEYS="$tmp/go-keys.log"
grants='{"grants":[{"permission":"projects","level":"read_write"}]}'

# run_verify PACKAGE [env VAR=...]: one package run in $work; sets out, code.
run_verify() {
  local package="$1"
  shift
  : >"$FAKE_GO_KEYS"
  set +e
  out="$(PATH="$tmp/bin:$PATH" TF_VERIFY_WORKDIR="$work" TF_VERIFY_SESSION_JAR="$tmp/session.jar" "$@" bash "$verify" "$package" 2>&1)"
  code=$?
  set -e
}
run_scoped() {
  run_verify project "$@"
  keys="$(curl -sf "$api/control/keys")"
}

run_scoped env TF_VERIFY_KEY_GRANTS="$grants" FAKE_GO_LEAVE=srv-left1
[ "$code" = 0 ] || fail "a passing scoped run should exit 0 (got $code: $out)"
jq -e --argjson g "$grants" '(.minted | length) == 1 and .minted[0].ownerId == "tea-test" and .minted[0].permissions == $g and (.minted[0].name | startswith("tf-verify-"))' <<<"$keys" >/dev/null ||
  fail "one key should be minted through the session, in the workspace, with exactly the grants given: $keys"
grep -qx 'TestProject bex_key1_scopedsecret1' "$FAKE_GO_KEYS" || fail "go test should run with the minted key: $(cat "$FAKE_GO_KEYS")"
grep -qxF '| project/resource | TestProject | bex | PASS | 1 | - |' <<<"$out" || fail "the test's row should be printed: $out"
curl -sf "$api/control/deletes" | jq -e 'index("services/srv-left1")' >/dev/null ||
  fail "the sweep, run with RENDER_API_KEY, should delete what the test left: $out"
[ "$(jq -c '.revoked' <<<"$keys")" = '["key-1?ownerId=tea-test"]' ] || fail "the key should be revoked when the run ends: $keys"
[ -z "$(find "$work/state" -name 'tf-verify-*.json')" ] || fail "the revoked key's file should be gone"
! grep -q scopedsecret <<<"$out" || fail "the key must never be printed: $out"
grep -q "ok id=key-1 name=tf-verify-" <<<"$out" || fail "the key's id and name should be printed: $out"
ok "scoped key: minted with the grants, used by go test only, swept with RENDER_API_KEY, revoked, never printed"

run_scoped env TF_VERIFY_KEY_GRANTS="$grants" FAKE_GO_FAIL=1
[ "$code" = 1 ] && [ "$(jq -c '.revoked' <<<"$keys")" = '["key-1?ownerId=tea-test","key-2?ownerId=tea-test"]' ] ||
  fail "a failing test should fail the run and still revoke its key (got $code: $keys $out)"
curl -sf -X POST "$api/control/forbid?collection=services" >/dev/null
run_scoped env TF_VERIFY_KEY_GRANTS="$grants"
curl -sf -X POST "$api/control/forbid?collection=services&off=1" >/dev/null
[ "$code" != 0 ] && grep -q "GET /services answered 403" "$work/logs/project.sweep" && [ ! -s "$FAKE_GO_KEYS" ] &&
  [ "$(jq '.revoked | length' <<<"$keys")" = 3 ] || fail "a run stopped by an error should still revoke its key (got $code: $keys $out)"
ok "scoped key: revoked after a failing test and after a run an error stopped"

curl -sf -X POST "$api/control/refuse-mint" >/dev/null
run_scoped env TF_VERIFY_KEY_GRANTS="$grants"
curl -sf -X POST "$api/control/refuse-mint?off=1" >/dev/null
[ "$code" != 0 ] && grep -q "the key was not minted (403)" <<<"$out" && [ ! -s "$FAKE_GO_KEYS" ] && [ "$(jq '.revoked | length' <<<"$keys")" = 3 ] ||
  fail "a refused mint should stop the run before any test, with nothing to revoke (got $code: $out)"
ok "scoped key: a refused mint stops the run before any test"

run_scoped env -u TF_VERIFY_KEY_GRANTS
[ "$code" = 0 ] && grep -qx 'TestProject test-key' "$FAKE_GO_KEYS" && [ "$(jq '.minted | length' <<<"$keys")" = 3 ] ||
  fail "without TF_VERIFY_KEY_GRANTS go test should take RENDER_API_KEY and nothing is minted (got $code: $(cat "$FAKE_GO_KEYS"))"
ok "without TF_VERIFY_KEY_GRANTS: RENDER_API_KEY as before, no key minted"

set +e
out="$(TF_VERIFY_KEY_GRANTS="$grants" TF_VERIFY_SESSION_JAR="$tmp/session.jar" bash "$verify" examples render_project 2>&1)"
code=$?
out2="$(TF_VERIFY_KEY_GRANTS="$grants" bash "$verify" project 2>&1)"
code2=$?
set -e
[ "$code" = 2 ] && grep -q "TF_VERIFY_KEY_GRANTS applies to provider package runs only" <<<"$out" ||
  fail "TF_VERIFY_KEY_GRANTS should be refused for examples (got $code: $out)"
[ "$code2" != 0 ] && grep -q "TF_VERIFY_SESSION_JAR" <<<"$out2" || fail "a scoped run needs the session jar (got $code2: $out2)"
ok "scoped key: refused outside package runs and without a session jar"

# --- rate limits (w22/077) ------------------------------------------------------

# The same package run, where Render's recording of TestProject creates one
# service and each run of the fake `go test` writes a recording that answers
# as the case says.
rec="$tmp/recordings"
recorded="$work/terraform-provider-render/internal/provider/project/resource/testdata/project_cassette.yaml"
cassette "$rec/render.yaml" "POST /v1/services 201" "GET /v1/services/srv-1 200" "DELETE /v1/services/srv-1 204"
cassette "$rec/created.yaml" "POST /v1/services 201" "GET /v1/logs/streams/resource/srv-2 404" "DELETE /v1/services/srv-2 204"
cassette "$rec/429.yaml" "POST /v1/services 429 7"
cassette "$rec/429-bare.yaml" "POST /v1/services 429"
# Run Q's stop (w22/082): Render's 30 writes a minute, one token back in 1 s
# and the row full again in 59 s.
cassette "$rec/429-write.yaml" "POST /v1/services 201" "PATCH /v1/notification-settings/overrides/services/srv-2 429 1 - 59" \
  "DELETE /v1/services/srv-2 204"
cassette "$rec/github.yaml" "POST /v1/services 503 9 GITHUB_RATE_LIMITED 3000"
cassette "$rec/400.yaml" "POST /v1/services 400 - INVALID"
ledger="$work/state/creates.tsv"
mkdir -p "$(dirname "$recorded")"
export FAKE_GO_CASSETTE="$recorded" FAKE_SLEEPS="$tmp/sleeps.log"

run_limited() {
  cp "$rec/render.yaml" "$recorded"
  : >"$FAKE_SLEEPS"
  run_scoped env -u TF_VERIFY_KEY_GRANTS "$@"
  sleeps="$(tr '\n' ' ' <"$FAKE_SLEEPS")"
  runs="$(grep -c '^TestProject ' "$FAKE_GO_KEYS" || true)"
}

rm -f "$ledger"
run_limited FAKE_GO_ATTEMPTS="$rec/429.yaml:fail $rec/created.yaml:pass"
[ "$code" = 0 ] && [ "$runs" = 2 ] || fail "a test a 429 stopped should run once more and pass (got $code, $runs runs: $out)"
grep -qxF '| project/resource | TestProject | bex | PASS (rerun after 429 on POST /v1/services) | 1 | - |' <<<"$out" ||
  fail "the row should say the test was rerun and why: $out"
[ "$sleeps" = "7 " ] || fail "the rerun should wait the refusal's Retry-After (slept: $sleeps)"
grep -qF "project/resource TestProject stopped on 429 on POST /v1/services: running it once more in 7s" <<<"$out" &&
  grep -qF "  project/resource TestProject (run 1): 429 on POST /v1/services, rerun after 7s" <<<"$out" ||
  fail "the rerun should be announced and listed at the end: $out"
[ "$(cut -f2 "$ledger" | tr '\n' ' ')" = "0 1 " ] || fail "the refused run spent no create and the rerun one: $(cat "$ledger")"
[ "$(grep -c '^== project/resource TestProject$' "$work/logs/project.sweep")" = 2 ] || fail "each run should be swept"
ok "rate limit: a test a 429 stopped runs once more after Retry-After, and its row says so"

rm -f "$ledger"
run_limited FAKE_GO_ATTEMPTS="$rec/429-write.yaml:fail $rec/created.yaml:pass"
[ "$code" = 0 ] && [ "$runs" = 2 ] || fail "a test the write row stopped should run once more and pass (got $code, $runs runs: $out)"
[ "${sleeps% }" -ge 59 ] 2>/dev/null ||
  fail "the rerun should wait until RateLimit-Reset has refilled the row, not Retry-After's one write (slept: $sleeps)"
grep -qxF '| project/resource | TestProject | bex | PASS (rerun after 429 on PATCH /v1/notification-settings/overrides/services/srv-2) | 1 | - |' <<<"$out" &&
  grep -qF "running it once more in ${sleeps% }s" <<<"$out" || fail "the row and the announcement should name the stop and the wait: $out"
[ "$(cut -f2 "$ledger" | tr '\n' ' ')" = "1 1 " ] || fail "the refused run's create counts: $(cat "$ledger")"
ok "rate limit: a 429 is rerun once its RateLimit-Reset has passed when that is later than Retry-After"

rm -f "$ledger"
run_limited FAKE_GO_ATTEMPTS="$rec/github.yaml:fail $rec/created.yaml:pass"
[ "$code" = 0 ] && [ "$runs" = 2 ] && [ "$sleeps" = "9 " ] &&
  grep -qxF '| project/resource | TestProject | bex | PASS (rerun after GITHUB_RATE_LIMITED on POST /v1/services) | 1 | - |' <<<"$out" ||
  fail "a test GitHub's anonymous limit stopped should run once more after its Retry-After, not bex's RateLimit-Reset (got $code, $runs runs, slept $sleeps: $out)"
ok "rate limit: GITHUB_RATE_LIMITED is rerun after its Retry-After"

run_limited FAKE_GO_ATTEMPTS="$rec/400.yaml:fail"
[ "$code" = 1 ] && [ "$runs" = 1 ] && [ -z "$sleeps" ] || fail "a test that failed for another reason must not be rerun (got $code, $runs runs, slept $sleeps: $out)"
grep -qxF '| project/resource | TestProject | bex | FAIL | 1 | Step 1/1 error: run 1, 400.yaml |' <<<"$out" ||
  fail "its row is a plain failure: $out"
run_limited FAKE_GO_ATTEMPTS="$rec/429.yaml:pass"
[ "$code" = 0 ] && [ "$runs" = 1 ] && [ -z "$sleeps" ] && grep -qxF '| project/resource | TestProject | bex | PASS | 1 | - |' <<<"$out" ||
  fail "a test that passed is not rerun, whatever its recording holds (got $code, $runs runs, slept $sleeps: $out)"
cp "$rec/429.yaml" "$recorded"
run_scoped env -u TF_VERIFY_KEY_GRANTS FAKE_GO_FAIL=1
[ "$code" = 1 ] && [ "$(grep -c '^TestProject ' "$FAKE_GO_KEYS")" = 1 ] ||
  fail "a refusal in a recording the run did not write is not this run's: no rerun (got $code: $out)"
[ "$(tail -1 "$ledger" | cut -f2)" = 0 ] || fail "without a fresh recording the run counts what Render's recording created: $(cat "$ledger")"
ok "rate limit: a test that failed for another reason, or left no recording, is not rerun"

rm -f "$ledger"
run_limited FAKE_GO_ATTEMPTS="$rec/429-bare.yaml:fail $rec/429.yaml:fail"
[ "$code" = 1 ] && [ "$runs" = 2 ] && [ "$sleeps" = "3600 " ] ||
  fail "a test is rerun once only, after the hour when the 429 names no Retry-After (got $code, $runs runs, slept $sleeps: $out)"
grep -qxF '| project/resource | TestProject | bex | FAIL (rerun after 429 on POST /v1/services; stopped again on 429 on POST /v1/services) | 1 | Step 1/1 error: run 2, 429.yaml |' <<<"$out" ||
  fail "the row should give the rerun's own error and both stops: $out"
grep -qF "TestProject (run 2): 429 on POST /v1/services, not run again" <<<"$out" || fail "the second stop should be listed: $out"
ok "rate limit: rerun once only; the row gives the rerun's error"

printf '%s\t20\tearlier\n' "$(($(date +%s) - 3590))" >"$ledger"
run_limited FAKE_GO_ATTEMPTS="$rec/created.yaml:pass"
[ "$code" = 0 ] && [ "$runs" = 1 ] || fail "a paced test should run once (got $code: $out)"
[ "${sleeps% }" -ge 8 ] && [ "${sleeps% }" -le 11 ] && grep -qF "waiting ${sleeps% }s for Render's limit of 20 service creates an hour" <<<"$out" &&
  grep -qF "==> paced: ${sleeps% }s waited" <<<"$out" ||
  fail "a create past 20 in the hour should wait until the oldest leaves it (slept: $sleeps: $out)"
printf '%s\t20\tearlier\n' "$(($(date +%s) - 3700))" >"$ledger"
run_limited FAKE_GO_ATTEMPTS="$rec/created.yaml:pass"
[ "$code" = 0 ] && [ -z "$sleeps" ] || fail "creates more than an hour old do not count (slept: $sleeps)"
[ "$(tail -1 "$ledger" | cut -f2-)" = "$(printf '1\tproject/resource TestProject')" ] || fail "each run is added to the ledger: $(cat "$ledger")"
ok "rate limit: a test waits until its creates keep 20 in any rolling hour"

# --- the workspace notification setting (w10/m1182) -----------------------------

# notifications/resource's TestNotificationResource starts by reading Render's
# default (email on, failure notifications), so the harness sets it for that
# test alone and then puts back the value it read. logstreams/resource has a
# test of the same name that leaves the setting alone. The `go` shim logs the
# setting each test ran under.
provider="$work/terraform-provider-render/internal/provider"
for p in notifications logstreams; do
  mkdir -p "$provider/$p/resource"
  cat >"$provider/$p/resource/resource_test.go" <<'GO'
package resource_test

func TestNotificationResource(t *testing.T) {
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: th.SetupRecordingProvider(t, "notifications_resource_cassette")})
}
GO
done
export FAKE_GO_OWNER_LOG="$tmp/owner.log"
saved="$work/state/owner-notifications.json"
set_owner() { curl -sf -X POST "$api/control/owner?email=$1&level=$2" >/dev/null; }
run_package() {
  : >"$FAKE_GO_OWNER_LOG"
  run_verify "$@"
  owner="$(curl -sf "$api/control/owner")"
  during="$(cat "$FAKE_GO_OWNER_LOG")"
}

set_owner true none
run_package notifications env
[ "$code" = 0 ] || fail "a passing notifications run should exit 0 (got $code: $out)"
[ "$during" = "notifications/resource true failure" ] ||
  fail "TestNotificationResource should run under Render's default, email on and failure: $during"
jq -e '.emailEnabled == true and .notificationsToSend == "none" and (.patches | length) == 2' <<<"$owner" >/dev/null ||
  fail "the run should put back None, the value it read, in one PATCH after the test: $owner"
[ ! -e "$saved" ] || fail "the saved setting should be removed once restored"
grep -qxF '| notifications/resource | TestNotificationResource | bex | PASS | 1 | - |' <<<"$out" || fail "the test's row should be printed: $out"
ok "notification setting: Render's default for TestNotificationResource, the value read put back after it"

set_owner false all
run_package notifications env FAKE_GO_FAIL=1
[ "$code" = 1 ] && [ "$during" = "notifications/resource true failure" ] ||
  fail "a failing TestNotificationResource should fail the run under Render's default (got $code, $during: $out)"
jq -e '.emailEnabled == false and .notificationsToSend == "all"' <<<"$owner" >/dev/null ||
  fail "both fields read before the test should be put back after a failing test: $owner"
ok "notification setting: both fields put back after a failing test"

set_owner true none
curl -sf -X POST "$api/control/forbid?collection=services" >/dev/null
run_package notifications env
curl -sf -X POST "$api/control/forbid?collection=services&off=1" >/dev/null
[ "$code" != 0 ] && [ -z "$during" ] && grep -q "GET /services answered 403" "$work/logs/notifications.sweep" ||
  fail "the refused snapshot should stop the run before the test (got $code, $during: $out)"
jq -e '.notificationsToSend == "none" and (.patches | length) == 2' <<<"$owner" >/dev/null && [ ! -e "$saved" ] ||
  fail "the exit trap should put back the value read when an error stops the run: $owner"
ok "notification setting: put back by the exit trap when an error stops the run"

set_owner true none
run_package logstreams env
[ "$code" = 0 ] && [ "$during" = "logstreams/resource true none" ] && jq -e '.patches == []' <<<"$owner" >/dev/null ||
  fail "logstreams' TestNotificationResource should leave the setting alone (got $code, $during, $owner: $out)"
ok "notification setting: logstreams/resource's test of the same name leaves it alone"

echo "terraform-provider-verify: $pass checks passed"
