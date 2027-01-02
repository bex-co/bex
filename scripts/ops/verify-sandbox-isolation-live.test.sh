#!/usr/bin/env bash
# Self-test for scripts/ops/verify-sandbox-isolation-live.sh cleanup and its stale
# fixture sweep (w9/119). Four production runs on 2026-11-15 leaked 16 API keys,
# 4 bootstrap clients and 8 workspaces: their legs failed after the bootstrap's
# 15-minute access token expired, the trap's first refused GraphQL call ran
# fail, and its exit ended the trap before the Hydra and OpenFGA deletes. Since
# w33/m975 the public deleteWorkspace refuses the bootstrap's machine token, so
# every run from 2026-12-11 left its workspaces behind (w22/089): the stub
# bex-api refuses it the same way, and the workspaces must go through the
# operators' delete on the control-plane listener. Stub
# kubectl and curl stand in for the cluster, Hydra, OpenFGA and bex-api, and
# keep the Hydra clients and tuples as files, so each case asserts the end
# state: what this run created is gone, what an earlier run left is swept, and
# nothing else is touched.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="${SCRIPT:-$here/verify-sandbox-isolation-live.sh}"
tmp="$(mktemp -d)"
fails=0

stop_forwards() {
  local pid
  for pid in $(cat "$tmp"/state-*/forwards 2>/dev/null); do
    kill "$pid" 2>/dev/null || true
  done
}
trap 'stop_forwards; rm -rf "$tmp"' EXIT

mkdir -p "$tmp/bin"
cat >"$tmp/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
# Stub kubectl: the reads the wrapper makes, port-forwards that block until
# killed (their pids go to $STATE/forwards, and by local port to
# $STATE/forward-<port>), and psql through exec, which logs its variables and
# SQL and answers the stale-workspace query from a file. A forward ends on
# SIGINT, as kubectl's does: bash starts a background job with it ignored, and
# kubectl takes it back.
args=" $* "
case "$args" in
  *" port-forward "*)
    for a in "$@"; do last="$a"; done
    remote="${last##*:}"
    if [ "$remote" = 8091 ] && [ -e "$STATE/cp-forward-fails" ]; then
      echo "error: unable to forward port: stub refusal" >&2
      exit 1
    fi
    local_port="${last%%:*}"
    [ -n "$local_port" ] || local_port=$((20000 + RANDOM % 10000))
    echo "$$" >>"$STATE/forwards"
    echo "$$" >"$STATE/forward-$local_port"
    exec python3 -c 'import signal, sys, time
signal.signal(signal.SIGINT, signal.SIG_DFL)
print(f"Forwarding from 127.0.0.1:{sys.argv[1]} -> {sys.argv[2]}", flush=True)
time.sleep(600)' "$local_port" "$remote"
    ;;
  *" get secret bex-openfga -o "*) printf 'fga-token' | base64 ;;
  *" get secret bex-control-plane -o "*) printf 'cp-token' | base64 ;;
  *" get clusters.postgresql.cnpg.io bex-db "*) printf 'bex-db-1' ;;
  *" get pods -o json "*)
    [ ! -e "$STATE/pod-list-fails" ] || exit 1
    jq -s --arg ns "$2" '{items: map(select(.metadata.namespace == $ns))}' "$STATE/pods.jsonl"
    ;;
  *" delete pod "*)
    jq -c --arg ns "$2" --arg name "$5" 'select(.metadata.namespace != $ns or .metadata.name != $name)' \
      "$STATE/pods.jsonl" >"$STATE/pods.next"
    mv "$STATE/pods.next" "$STATE/pods.jsonl"
    ;;
  *" exec -i "*)
    sql="$(cat)"
    { printf -- '--- %s\n' "$*"; printf '%s\n' "$sql"; } >>"$STATE/sql.log"
    case "$sql" in
      *"FROM tenants t"*) cat "$STATE/stale-workspaces.txt" 2>/dev/null ;;
    esac
    ;;
esac
exit 0
STUB

cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
# Stub curl. Hydra clients live in $STATE/clients.jsonl and OpenFGA tuples in
# $STATE/tuples.jsonl; tokens are tok-N, and a token listed in $STATE/expired is
# refused by bex-api with 401, as Hydra's introspection refuses an expired one.
# A 127.0.0.1 port answers only while its forward runs.
method=GET out="" wfmt="" data="" config="" headers="" fail=false url=""
while [ $# -gt 0 ]; do
  case "$1" in
    --config | -K) config="$2"; shift ;;
    --request | -X) method="$2"; shift ;;
    --output | -o) out="$2"; shift ;;
    --write-out | -w) wfmt="$2"; shift ;;
    --data-binary | --data) data="$2"; shift ;;
    --dump-header | -D) headers="$2"; shift ;;
    --header | -H | --connect-timeout | --max-time) shift ;;
    --fail | -fsS | -f) fail=true ;;
    http*) url="$1" ;;
  esac
  shift
done
case "$data" in
  @-) data="$(cat)" ;;
  @*) data="$(cat "${data#@}")" ;;
esac
[ "$method" = GET ] && [ -n "$data" ] && method=POST
token=""
[ -z "$config" ] || token="$(sed -n 's/.*Bearer \([^"]*\)".*/\1/p' "$config")"
path="/${url#http*://*/}"
case "$url" in http://127.0.0.1:*)
  port="${url#http://127.0.0.1:}"
  if ! kill -0 "$(cat "$STATE/forward-${port%%/*}" 2>/dev/null)" 2>/dev/null; then
    [ -z "$wfmt" ] || printf '000'
    echo "curl: (7) Failed to connect to 127.0.0.1 port ${port%%/*}" >&2
    exit 7
  fi
  ;;
esac
echo "$method $path $token" >>"$STATE/calls.log"
expired() { [ -n "$token" ] && grep -qx "$token" "$STATE/expired" 2>/dev/null; }

code=200 body='{}' link=""
case "$method $path" in
  "GET /.well-known/openid-configuration" | "GET /health/ready") ;;
  "GET /stores?page_size=100") body='{"stores":[{"id":"store-1","name":"bex"}]}' ;;
  "POST /stores/store-1/write")
    echo "$data" | jq -c '.writes.tuple_keys[]?' >>"$STATE/tuples.jsonl"
    echo "$data" | jq -c '.deletes.tuple_keys[]?' | while read -r key; do
      jq -c --argjson k "$key" 'select(. != $k)' "$STATE/tuples.jsonl" >"$STATE/tuples.next"
      mv "$STATE/tuples.next" "$STATE/tuples.jsonl"
    done
    ;;
  "POST /stores/store-1/read")
    body="$(jq -c --slurpfile all "$STATE/tuples.jsonl" '
      .tuple_key as $q
      | {tuples: [$all[] | select(.user == $q.user and (.object | startswith($q.object))) | {key: .}],
         continuation_token: ""}' <<<"$data")"
    ;;
  "POST /admin/clients")
    code=201
    echo "$data" | jq -c --arg at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
      '{client_id, client_name, created_at: $at}' >>"$STATE/clients.jsonl"
    ;;
  "GET /admin/clients?page_size=500"*)
    if [ -e "$STATE/hydra-list-fails" ]; then
      code=500
    else
      # Two clients a page, linked the way Hydra v26 does (relative, first then next).
      page="${path##*page_token=p}"
      case "$path" in *page_token=*) ;; *) page=1 ;; esac
      body="$(jq -sc --argjson p "$page" '.[(($p - 1) * 2):($p * 2)]' "$STATE/clients.jsonl")"
      link="Link: </admin/clients?page_size=500&page_token=p1>; rel=\"first\""
      if [ "$(jq -s length "$STATE/clients.jsonl")" -gt $((page * 2)) ]; then
        link="$link,</admin/clients?page_size=500&page_token=p$((page + 1))>; rel=\"next\""
      fi
    fi
    ;;
  "DELETE /admin/clients/"*)
    id="${path#/admin/clients/}"
    if jq -e --arg id "$id" 'select(.client_id == $id)' "$STATE/clients.jsonl" >/dev/null; then
      code=204
      jq -c --arg id "$id" 'select(.client_id != $id)' "$STATE/clients.jsonl" >"$STATE/clients.next"
      mv "$STATE/clients.next" "$STATE/clients.jsonl"
    else
      code=404
    fi
    echo "$id" >>"$STATE/hydra-deleted"
    ;;
  "POST /oauth2/token")
    n=$(($(wc -l <"$STATE/tokens" 2>/dev/null || echo 0) + 1))
    client="$(sed -n 's/.*client_id=\([^&]*\).*/\1/p' <<<"$data")"
    echo "tok-$n $client" >>"$STATE/tokens"
    body="{\"access_token\":\"tok-$n\"}"
    [ ! -e "$STATE/token-exchange-fails" ] || code=500
    ;;
  "GET /") code=404 ;;
  "POST /v1/tenants")
    n=$(($(cat "$STATE/tenant-count" 2>/dev/null || echo 0) + 1))
    echo "$n" >"$STATE/tenant-count"
    code=201 body="{\"id\":\"tea-0000000000000000000$n\"}"
    ;;
  # A connection that drops: curl's own failure, which no step of the wrapper names.
  "PATCH /v1/tenants/"*) [ ! -e "$STATE/billing-exclude-fails" ] || exit 56 ;;
  # RevokeAPIKey takes the mint class too (w34-routine/258).
  "DELETE /v1/api-keys/"*) if expired; then code=401; else code=403; fi ;;
  "POST /graphql")
    # deleteWorkspace takes the mint class (w33/m975): a client_credentials
    # token is refused whatever it asks.
    code=200 body='{"data":null,"errors":[{"message":"forbidden","extensions":{"code":"FORBIDDEN"}}]}'
    ;;
  "POST /internal/workspace-delete")
    touch "$STATE/cleaning"
    if [ -e "$STATE/api-down" ]; then
      code=503 body='{"error":"upstream unavailable"}'
    elif [ "$token" != cp-token ]; then
      code=401 body='{"error":"unauthorized"}'
    else
      code=204 body=''
      echo "$data" >>"$STATE/deleted-workspaces"
    fi
    ;;
esac
[ -z "$headers" ] || printf 'HTTP/1.1 %s\r\n%s\r\n\r\n' "$code" "$link" >"$headers"
if [ "$fail" = true ] && [ "$code" -ge 400 ]; then
  echo "curl: (22) The requested URL returned error: $code" >&2
  exit 22
fi
if [ -z "$out" ] || [ "$out" = - ]; then printf '%s' "$body"; else printf '%s' "$body" >"$out"; fi
[ -z "$wfmt" ] || printf '%s' "$code"
exit 0
STUB
# The wrapper's fixture directory goes into the case's state, so a case can see
# whether its credential files survived (BSD mktemp -d ignores TMPDIR).
cat >"$tmp/bin/mktemp" <<STUB
#!/usr/bin/env bash
if [ "\$*" = -d ]; then
  dir="\$("$(command -v mktemp)" -d "\$STATE/fixture.XXXXXX")" || exit
  echo "\$dir" >"\$STATE/fixture-dir"
  echo "\$dir"
  exit 0
fi
exec "$(command -v mktemp)" "\$@"
STUB
chmod +x "$tmp/bin/kubectl" "$tmp/bin/curl" "$tmp/bin/mktemp"

# The probe stands in for a leg: "expire" marks every token issued so far as
# expired before failing, the way a leg that outlives 15 minutes leaves them, and
# "hold" runs until a signal ends it.
cat >"$tmp/probe.sh" <<'PROBE'
#!/usr/bin/env bash
case "${PROBE_MODE:-pass}" in
  expire) cut -d' ' -f1 "$STATE/tokens" >>"$STATE/expired"; echo "FAIL: syscall burst 1 did not complete" >&2; exit 1 ;;
  api-down) touch "$STATE/api-down"; exit 1 ;;
  exit-*) exit "${PROBE_MODE#exit-}" ;;
  hold) cp "$STATE/tuples.jsonl" "$STATE/tuples-at-probe.jsonl"; touch "$STATE/holding"; exec sleep 600 ;;
  *) exit 0 ;;
esac
PROBE

iso_ago() { jq -nr --argjson s "$1" 'now - $s | floor | todate'; }

# new_state <name> — an empty cluster for one case.
new_state() {
  local state="$tmp/state-$1"
  mkdir -p "$state"
  : >"$state/clients.jsonl"
  : >"$state/tuples.jsonl"
  : >"$state/pods.jsonl"
  echo "$state"
}

# exec_wrapper <state> VAR=value… — becomes the wrapper, run against the stubs.
exec_wrapper() {
  local state="$1"
  shift
  exec env PATH="$tmp/bin:$PATH" STATE="$state" BEX_LIVE_VERIFY=1 \
    BEX_API_URL=https://api.test KUBECONFIG=/dev/null BEX_VERIFY_PROBE="$tmp/probe.sh" "$@" \
    bash "$SCRIPT" >"$state/out.txt" 2>&1
}

# run_wrapper <state> VAR=value… — runs the wrapper; prints its exit code.
run_wrapper() {
  local rc=0
  (exec_wrapper "$@") || rc=$?
  echo "$rc"
}

# interrupt_wrapper <state> <signal> [<second signal>] — runs the wrapper in a
# process group of its own and sends the group <signal> while the probe runs, as
# Ctrl-C, `timeout` and a closed terminal do, and the second one once the cleanup
# has begun.
interrupt_wrapper() {
  local state="$1" first="$2" second="${3:-}" pid
  set -m
  exec_wrapper "$state" PROBE_MODE=hold </dev/null &
  pid=$!
  set +m
  { # The braces hide bash's own "Terminated" notice too.
    until [ -e "$state/holding" ] || ! kill -0 "$pid"; do sleep 0.1; done
    kill -s "$first" -- "-$pid" || true
    if [ -n "$second" ]; then
      until [ -e "$state/cleaning" ] || ! kill -0 "$pid"; do sleep 0.02; done
      kill -s "$second" -- "-$pid" || true
    fi
    wait "$pid" || true
  } 2>/dev/null
}

check() {
  local label="$1"
  shift
  if "$@"; then
    echo "ok   $label"
  else
    echo "FAIL $label"
    fails=$((fails + 1))
  fi
}

forwards_stopped() {
  local pid
  for pid in $(cat "$1/forwards"); do
    ! kill -0 "$pid" 2>/dev/null || return 1
  done
}
no_credential_left() {
  [ -s "$1/fixture-dir" ] && [ -z "$(find "$(cat "$1/fixture-dir")" -type f 2>/dev/null)" ]
}
both_workspaces_deleted() {
  [ "$(jq -s 'map(.workspace) | sort == ["tea-00000000000000000001","tea-00000000000000000002"]' "$1/deleted-workspaces" 2>/dev/null)" = true ]
}

# --- 1. A leg that outlives the bootstrap's token still leaves nothing behind.
s="$(new_state expired)"
rc="$(run_wrapper "$s" PROBE_MODE=expire)"
check "expired token: the leg's failure is the exit code (1)" [ "$rc" = 1 ]
check "expired token: no key revoke goes to the public API, which refuses a machine token" \
  bash -c '! grep -q "^DELETE /v1/api-keys/" "$1/calls.log"' _ "$s"
check "expired token: both workspaces are deleted through the operators' delete" \
  both_workspaces_deleted "$s"
check "expired token: no workspace delete goes to the public deleteWorkspace" \
  bash -c '! grep -q "^POST /graphql" "$1/calls.log"' _ "$s"
check "expired token: each delete carries the control-plane bearer" \
  [ "$(grep -c '^POST /internal/workspace-delete cp-token$' "$s/calls.log")" = 2 ]
check "expired token: every Hydra client the run minted is deleted" \
  [ "$(jq -s length "$s/clients.jsonl")" = 0 ]
check "expired token: no tuple is left naming an m35 principal" \
  [ "$(jq -s 'map(select(.user | startswith("user:m35-"))) | length' "$s/tuples.jsonl")" = 0 ]
check "expired token: the port-forwards are stopped" forwards_stopped "$s"
check "expired token: no credential file is left on disk" no_credential_left "$s"

# --- 2. The sweep removes an earlier run's leftovers and nothing else.
s="$(new_state sweep)"
old="$(iso_ago 172800)" young="$(iso_ago 60)"
cat >"$s/clients.jsonl" <<EOF
{"client_id":"m35-0123456789abcdef0123","client_name":"m35-admin-a-20261115073618-2374","created_at":"$old"}
{"client_id":"m35-bootstrap-20261115073618-2374","client_name":"m35 disposable verifier","created_at":"$old"}
{"client_id":"m35-fedcba9876543210fedc","client_name":"m35-owner-a-$(date -u +%Y%m%d%H%M%S)-1","created_at":"$young"}
{"client_id":"5f0c2e8e-0d7e-4b1a-9a43-3c2f6f0e9b11","client_name":"terraform","created_at":"$old"}
{"client_id":"m35-imposter","client_name":"someone else's client","created_at":"$old"}
EOF
cat >"$s/tuples.jsonl" <<'EOF'
{"user":"user:m35-0123456789abcdef0123","relation":"admin","object":"workspace:tea-dbsm1uuoou4c73fdrj6g"}
{"user":"user:m35-bootstrap-20261115073618-2374","relation":"admin","object":"workspace:default"}
{"user":"user:m35-fedcba9876543210fedc","relation":"developer","object":"workspace:tea-dbsn2pmoou4c73fdrlo0"}
{"user":"user:5f0c2e8e-0d7e-4b1a-9a43-3c2f6f0e9b11","relation":"admin","object":"workspace:tea-dbsm1uuoou4c73fdrj6g"}
{"user":"user:m35-imposter","relation":"viewer","object":"org:org-1"}
EOF
echo "tea-dbsm1uuoou4c73fdrj6g m35-a-1115073618-2374" >"$s/stale-workspaces.txt"
rc="$(run_wrapper "$s" PROBE_MODE=pass)"
check "sweep: the run passes (0)" [ "$rc" = 0 ]
check "sweep: the stale workspace is deleted with its confirmation phrase" \
  grep -qx '{"workspace":"tea-dbsm1uuoou4c73fdrj6g","confirmation":"sudo delete workspace m35-a-1115073618-2374"}' "$s/deleted-workspaces"
check "sweep: nobody is seated in the stale workspace to delete it" \
  bash -c '! grep -q "tenant=tea-dbsm1uuoou4c73fdrj6g" "$1/sql.log"' _ "$s"
check "sweep: the stale workspace query is bounded by the default age (21600 s)" \
  grep -q -- "-v stale=21600" "$s/sql.log"
check "sweep: the stale key and bootstrap are deleted from Hydra" \
  [ "$(grep -c -e '^m35-0123456789abcdef0123$' -e '^m35-bootstrap-20261115073618-2374$' "$s/hydra-deleted")" = 2 ]
check "sweep: their tuples, workspace:default included, are deleted" \
  [ "$(jq -s 'map(select(.user == "user:m35-0123456789abcdef0123" or .user == "user:m35-bootstrap-20261115073618-2374")) | length' "$s/tuples.jsonl")" = 0 ]
check "sweep: a young m35 client (a concurrent run's) survives with its tuple" \
  bash -c 'grep -q m35-fedcba9876543210fedc "$1/clients.jsonl" && grep -q m35-fedcba9876543210fedc "$1/tuples.jsonl"' _ "$s"
check "sweep: an old client that is not a fixture survives with its tuple" \
  bash -c 'grep -q 5f0c2e8e "$1/clients.jsonl" && grep -q 5f0c2e8e "$1/tuples.jsonl"' _ "$s"
check "sweep: an m35- id without the fixture's name survives" \
  bash -c 'grep -q m35-imposter "$1/clients.jsonl" && grep -q m35-imposter "$1/tuples.jsonl"' _ "$s"
check "sweep: the run's own fixtures are gone too" \
  [ "$(jq -s 'map(.client_id) | sort == ["5f0c2e8e-0d7e-4b1a-9a43-3c2f6f0e9b11","m35-fedcba9876543210fedc","m35-imposter"]' "$s/clients.jsonl")" = true ]
# Six clients at the sweep (these five and this run's bootstrap) are three stub pages.
check "sweep: every Hydra page is read once, following rel=next past rel=first" \
  [ "$(grep '^GET /admin/clients?page_size=500' "$s/calls.log" | sort -u | wc -l | tr -d ' ')" = 3 ]

# Probe pods: those past their own deadline go, whatever else is there.
s="$(new_state sweep-pods)"
pod() { # <namespace> <name> <seconds since it was created> [<spec>]
  jq -nc --arg ns "$1" --arg name "$2" --arg at "$(iso_ago "$3")" --argjson spec "${4:-{\}}" \
    '{metadata: {namespace: $ns, name: $name, creationTimestamp: $at}, spec: $spec}'
}
deadline='{"activeDeadlineSeconds":2700}'
{
  pod bex-system m35-20270101010101-7-ports-allowed 2800 "$deadline"
  pod traefik m35-20270101010101-7-ports-traefik 2800 "$deadline"
  pod opensandbox-system m35-20270101010101-7-controller 2800 "$deadline"
  pod bex-system m35-20261231010101-7-platform 3700
  pod bex-system m35-20270101020202-8-platform 2600 "$deadline"
  pod bex-system bex-api-5d4f-x 900000
  pod bex-system m35-someone-elses 900000
  pod tea-dbsm1uuoou4c73fdrj6g m35-20261231010101-7-hosting 900000
} >"$s/pods.jsonl"
rc="$(run_wrapper "$s" PROBE_MODE=pass)"
check "probe pod sweep: the run passes (0)" [ "$rc" = 0 ]
check "probe pod sweep: only the pods past their deadline in the platform namespaces are gone" \
  [ "$(jq -r .metadata.name "$s/pods.jsonl" | sort | tr '\n' ' ')" \
  = "bex-api-5d4f-x m35-20261231010101-7-hosting m35-20270101020202-8-platform m35-someone-elses " ]
s="$(new_state sweep-pods-down)"
touch "$s/pod-list-fails"
rc="$(run_wrapper "$s" PROBE_MODE=pass)"
check "probe pod sweep down: the run still passes (0)" [ "$rc" = 0 ]
check "probe pod sweep down: each namespace is reported" \
  [ "$(grep -c 'WARNING: listing the probe pods in ' "$s/out.txt")" = 3 ]

# --- 3. A sweep that cannot list Hydra warns and the run goes on.
s="$(new_state sweep-down)"
touch "$s/hydra-list-fails"
rc="$(run_wrapper "$s" PROBE_MODE=pass)"
check "sweep down: the run still passes (0)" [ "$rc" = 0 ]
check "sweep down: the failure is reported" grep -q 'WARNING: listing Hydra clients failed' "$s/out.txt"
check "sweep down: the run's own fixtures are still removed" [ "$(jq -s length "$s/clients.jsonl")" = 0 ]

# --- 4. A workspace delete bex-api refuses does not end the trap: the Hydra
# clients, tuples and forwards are still removed, and the leftover is reported.
s="$(new_state api-down)"
rc="$(run_wrapper "$s" PROBE_MODE=api-down)"
check "api down: the leg's failure is the exit code (1)" [ "$rc" = 1 ]
check "api down: each workspace left behind is reported with its status" \
  [ "$(grep -c 'WARNING: deleting fixture workspace tea-.* returned HTTP 503' "$s/out.txt")" = 2 ]
check "api down: every Hydra client the run minted is still deleted" \
  [ "$(jq -s length "$s/clients.jsonl")" = 0 ]
check "api down: no tuple is left naming an m35 principal" \
  [ "$(jq -s 'map(select(.user | startswith("user:m35-"))) | length' "$s/tuples.jsonl")" = 0 ]
check "api down: the port-forwards are stopped" forwards_stopped "$s"

# --- 5. A control-plane forward that fails: the run ends before the
# control-plane bearer goes anywhere, and prints kubectl's own words.
# verify-tenant-isolation.sh opens the same forward, so it is held to the same.
# A forward whose log opens late, or whose port line comes late, is
# scripts/ops/lib/port-forward.test.sh's, the helper both open it with.
real_script="$SCRIPT"
for case in "live $real_script 2" "tenant $here/verify-tenant-isolation.sh 2"; do
  read -r name source want <<<"$case"
  s="$(new_state "cp-fails-$name")"
  touch "$s/cp-forward-fails"
  SCRIPT="$source"
  rc="$(run_wrapper "$s")"
  check "failed cp forward, $name: the run fails ($want)" [ "$rc" = "$want" ]
  check "failed cp forward, $name: it says the forward never came up" \
    grep -q 'port-forward never reported a local port' "$s/out.txt"
  check "failed cp forward, $name: kubectl's output is printed" grep -q 'stub refusal' "$s/out.txt"
  check "failed cp forward, $name: the control-plane bearer is sent nowhere" \
    bash -c '! grep -q "cp-token" "$1/calls.log" 2>/dev/null' _ "$s"
done
SCRIPT="$real_script"

# --- 6. A signal that ends the wrapper and its probe leaves the port-forwards to
# the cleanup, which removes every fixture through them, and which a second signal
# does not stop.
for signal in INT TERM HUP "INT INT" "INT TERM" "HUP HUP"; do
  s="$(new_state "signal-${signal// /-}")"
  read -r first second <<<"$signal"
  interrupt_wrapper "$s" "$first" "$second"
  check "SIG$signal: the wrapper had minted its five clients and was running the probe" \
    [ "$(grep -c '^POST /admin/clients ' "$s/calls.log")$([ -e "$s/holding" ] && echo " held")" = "5 held" ]
  check "SIG$signal: no fixture holds a grant outside the run's two workspaces" \
    [ "$(jq -sr 'map(.object) | unique | join(" ")' "$s/tuples-at-probe.jsonl")" \
    = "workspace:tea-00000000000000000001 workspace:tea-00000000000000000002" ]
  check "SIG$signal: both workspaces are deleted" both_workspaces_deleted "$s"
  check "SIG$signal: every Hydra client the run minted is deleted" [ "$(jq -s length "$s/clients.jsonl")" = 0 ]
  check "SIG$signal: no tuple is left" [ "$(jq -s length "$s/tuples.jsonl")" = 0 ]
  check "SIG$signal: the port-forwards are stopped" forwards_stopped "$s"
  check "SIG$signal: no credential file is left on disk" no_credential_left "$s"
done

# --- 7. The exit code says what failed: the probe's own code is the wrapper's, and
# a failure before the probe is broken (2), because no boundary was tried.
for code in 1 2 3 56; do
  s="$(new_state "probe-$code")"
  rc="$(run_wrapper "$s" "PROBE_MODE=exit-$code")"
  check "a probe that ends with $code: so does the wrapper" [ "$rc" = "$code" ]
done
for case in "token-exchange ^BROKEN: Hydra token exchange for owner-a returned HTTP 500" \
  "billing-exclude ^BROKEN: before the first check, the run stopped on a failure it did not expect (exit 56)"; do
  read -r name said <<<"$case"
  s="$(new_state "$name-fails")"
  touch "$s/$name-fails"
  rc="$(run_wrapper "$s")"
  check "$name fails: the wrapper is broken (2), not a breach" [ "$rc" = 2 ]
  check "$name fails: it names the step" grep -q "$said" "$s/out.txt"
  check "$name fails: every Hydra client the run minted is deleted" [ "$(jq -s length "$s/clients.jsonl")" = 0 ]
done

# --- 8. The matrix itself, unlike another probe, needs the session policies, and
# the wrapper says so before it makes anything.
s="$(new_state "no-policies")"
rc="$(run_wrapper "$s" BEX_VERIFY_PROBE= BEX_SESSION_POLICIES=)"
check "no session policies for the matrix: the wrapper is broken (2)" [ "$rc" = 2 ]
check "no session policies for the matrix: it says what prints them" \
  grep -q '^error: set BEX_SESSION_POLICIES to what scripts/session-egress-policies.sh prints$' "$s/out.txt"
check "no session policies for the matrix: nothing was called" [ ! -e "$s/calls.log" ]

if [ "$fails" -gt 0 ]; then
  for s in "$tmp"/state-*; do
    echo "---- $(basename "$s") output ----"
    cat "$s/out.txt"
  done
  echo "$fails check(s) failed"
  exit 1
fi
echo "all checks passed"
