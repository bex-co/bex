#!/usr/bin/env bash
# Self-test for the outcomes of scripts/ops/verify-sandbox-isolation.sh
# (scripts/ops/lib/verify-outcome.sh). The script runs in full only against a
# real cluster, so this takes its checks as the script writes them and runs each
# one where the denied thing is let through, which must be a breach (exit 1) and
# open its issue, where it is refused, and where its probe could not tell: the
# exec stream drops, the probe is missing, or it crashes, which must leave the
# boundary not tested (3). A check of something allowed must never be a breach: it
# is broken (2). The preflight runs whole. Stub kubectl, curl and gh answer; no
# cluster and no network.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="${SCRIPT:-$here/verify-sandbox-isolation.sh}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
problem() {
  echo "FAIL $*" >&2
  fails=$((fails + 1))
}

mkdir "$tmp/bin" "$tmp/checks" "$tmp/fixtures"
# WORLD=open lets everything through, closed refuses everything; dropped, missing,
# crashed and silent are ways an exec ends without the probe's word, for as many
# execs as $STATE/trouble says, and then the world is $THEN. In the preflight's
# world, `granted` lists the can-i questions that answer yes, and no read in
# `unread` is answered.
cat >"$tmp/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
args="$*"
case "$args" in *" -f -"*) cat >/dev/null ;; esac
healthy() { ! grep -qxF -- "$1" "$STATE/missing" 2>/dev/null; }
# listed <kind/name>: what `get --ignore-not-found -o name` prints of it.
listed() {
  if [ "$WORLD" != open ] && [ "$WORLD" != closed ]; then exit 1; fi
  if [ -e "$STATE/unread" ] && grep -qF "$1" "$STATE/unread"; then exit 1; fi
  if [ -e "$STATE/present" ] && grep -qxF "$1" "$STATE/present"; then echo "$1"; fi
}
# probed: how an exec into a pod ends, and the probe's word if it got to say it.
probed() {
  local left world="$WORLD"
  case "$world" in
    open | closed) ;;
    *)
      left="$(cat "$STATE/trouble" 2>/dev/null || echo 1000)"
      if [ "$left" -gt 0 ]; then echo $((left - 1)) >"$STATE/trouble"; else world="$THEN"; fi
      ;;
  esac
  case "$world" in
    open) echo "OPEN connected" ;;
    closed) echo "CLOSED refused"; exit 1 ;;
    dropped) echo "error: unable to upgrade connection: i/o timeout" >&2; exit 1 ;;
    missing) echo 'exec: "/tmp/m35-netprobe": no such file or directory' >&2; exit 126 ;;
    crashed) printf 'panic: runtime error\n\ngoroutine 1 [running]:\n' >&2; exit 2 ;;
    silent) ;;
  esac
}
case "$args" in
  *" --ignore-not-found -o name") listed "$(sed -E 's/.* get ([^ ]+) ([^ ]+) --ignore.*/\1\/\2/' <<<"$args")" ;;
  "auth can-i "*)
    [ ! -e "$STATE/silent" ] || exit 1
    echo "$args" >>"$STATE/asked"
    if [ "$WORLD" = open ] || grep -qxF -- "$args" "$STATE/granted" 2>/dev/null; then echo yes; else
      echo "no - no RBAC policy matched"
      exit 1
    fi ;;
  "get runtimeclass gvisor "*) printf runsc ;;
  "get runtimeclass gvisor-docker "*) printf runsc-docker ;;
  *" get configmap cilium-config "*) echo '{"data":{"enable-l7-proxy":"true"}}' ;;
  "get nodes "* | *" get pods -l k8s-app=cilium "*)
    echo '{"items":[{"metadata":{"name":"one"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}' ;;
  *" hubble status "*) ;;
  "get validatingadmissionpolicy bex-sandbox-pods -o json")
    echo '{"spec":{"failurePolicy":"Fail","matchConstraints":{"namespaceSelector":{"matchLabels":{"app.bex.co/regime":"sandbox"}}}}}' ;;
  "get validatingadmissionpolicybinding bex-sandbox-pods -o json") echo '{"spec":{"validationActions":["Deny","Audit"]}}' ;;
  "get namespace "*"-sandbox -o json")
    jq -n --arg ws "$(sed -E 's/get namespace (.*)-sandbox .*/\1/' <<<"$args")" '{metadata:{labels:{
      "app.kubernetes.io/managed-by":"bex-controlplane","app.kubernetes.io/part-of":"bex","app.bex.co/workspace":$ws,
      "app.bex.co/regime":"sandbox","pod-security.kubernetes.io/enforce":"privileged","pod-security.kubernetes.io/enforce-version":"latest",
      "pod-security.kubernetes.io/warn":"restricted","pod-security.kubernetes.io/warn-version":"latest",
      "pod-security.kubernetes.io/audit":"restricted","pod-security.kubernetes.io/audit-version":"latest"}}}' ;;
  *" get service "*" -o json") echo '{"spec":{"clusterIP":"10.96.0.9","ports":[{"port":18080},{"port":8091}]}}' ;;
  *" get endpointslices "*)
    ready=false
    [ "$WORLD" != open ] || ready=true
    echo '{"items":[{"ports":[{"port":18080}],"endpoints":[{"conditions":{"ready":'"$ready"'}}]}]}' ;;
  "get clusterrole opensandbox-server -o json") echo '{"rules":[{"verbs":["get"],"resources":["runtimeclasses"]}]}' ;;
  *" get deployment "*)
    echo '{"metadata":{"generation":1},"status":{"observedGeneration":1,"availableReplicas":1},"spec":{"replicas":1,"template":{"spec":{"containers":[{"image":"x@sha256:'"$(printf '%064d' 0)"'"}]}}}}' ;;
  "-n argocd get application "*)
    sync=Synced
    healthy "$4 $5" || sync=OutOfSync
    echo '{"status":{"sync":{"status":"'"$sync"'"},"health":{"status":"Healthy"}}}' ;;
  *" -o json") echo '{}' ;;
  get\ */* | *" get networkpolicy default-deny" | *" get rolebinding "*) healthy "$args" ;;
  *) probed ;;
esac
STUB
# isolation-issue.sh's gh: the label of the issue it opens.
cat >"$tmp/bin/gh" <<'STUB'
#!/usr/bin/env bash
case "$1 $2" in "issue create") sed -E 's/.* --label ([^ ]+) .*/\1/' <<<"$*" >>"$STATE/opened" ;; esac
STUB
# Every API call answers $HTTP; with none there is no answer at all.
cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
printf '%s' "${HTTP:-000}"
[ -n "${HTTP:-}" ] || exit 7
STUB
for tool in yq go; do printf '#!/usr/bin/env bash\ncat\n' >"$tmp/bin/$tool"; done
printf '#!/usr/bin/env bash\n' >"$tmp/bin/sleep"
chmod +x "$tmp"/bin/*
# What the isolation job is handed: bex-api's own renderer's policies.
BEX_SESSION_POLICIES="$(bash "$here/../session-egress-policies.sh")"
export BEX_SESSION_POLICIES
echo '{}' >"$tmp/fixtures/any.json"

# --- 1. The preflight, whole.

# preflight <case> <want exit> [<text in the output>]: runs it on $STATE.
preflight() {
  local rc=0
  out="$(PATH="$tmp/bin:$PATH" STATE="$STATE" WORLD=closed VERIFY_TRIES=2 BEX_PREFLIGHT_ONLY=1 \
    BEX_API_URL=https://api.test BEX_WORKSPACE_A=tea-a BEX_WORKSPACE_B=tea-b BEX_WS_A_OWNER_TOKEN=t \
    BEX_WS_A_MEMBER_TOKEN=t BEX_WS_A_ADMIN_TOKEN=t BEX_WS_B_OWNER_TOKEN=t bash "$SCRIPT" 2>&1)" || rc=$?
  [ "$rc" = "$2" ] || problem "preflight, $1: exit $rc, want $2: $out"
  [ -z "${3:-}" ] || [[ "$out" == *"$3"* ]] || problem "preflight, $1: it does not say '$3': $out"
}
# state <case>: a cluster whose ServiceAccounts hold the grants the script wants.
state() {
  STATE="$tmp/state-$1"
  mkdir "$STATE"
  cp "$tmp/granted" "$STATE/granted"
}
server=system:serviceaccount:opensandbox-system:opensandbox-server
controller=system:serviceaccount:opensandbox-system:opensandbox-controller-manager
api=system:serviceaccount:bex-system:bex-api
gateway=system:serviceaccount:bex-system:bex-ssh-gateway
cat >"$tmp/granted" <<EOF
auth can-i create batchsandboxes.sandbox.opensandbox.io -n tea-a-sandbox --as $server
auth can-i create pods -n tea-a-sandbox --as $controller
auth can-i create pods --subresource=exec -n tea-a-sandbox --as $gateway
auth can-i get pods --subresource=exec -n tea-a-sandbox --as $gateway
auth can-i list pods -n tea-a-sandbox --as $api
auth can-i create ciliumnetworkpolicies.cilium.io -n tea-a-sandbox --as $api
EOF

state healthy
preflight healthy 0 "PASS: preflight-only mode"
grep -vxF -f "$tmp/granted" "$STATE/asked" | sort -u >"$tmp/refused"
[ "$(wc -l <"$tmp/refused")" -ge 7 ] || problem "preflight: it asks for fewer refusals than it did: $(cat "$tmp/refused")"

# GitHub issue 661: an Argo CD application that was not Synced.
state argo
echo "application bex-platform-prod" >"$STATE/missing"
preflight argo 2 "BROKEN: Argo application bex-platform-prod is not Synced and Healthy"
state grant-lost
grep -v ciliumnetworkpolicies "$tmp/granted" >"$STATE/granted"
preflight grant-lost 2 "BROKEN: bex-api lacks the admission-confined per-session Cilium policy grant"
state silent
touch "$STATE/silent"
preflight silent 2 "BROKEN: the API server did not say whether OpenSandbox server lacks its sandbox-namespace mutation grant"

# Each grant that must not be there is a breach, also in a run with a broken step.
n=0
while IFS= read -r question; do
  n=$((n + 1))
  state "extra-grant-$n"
  echo "$question" >>"$STATE/granted"
  echo "application bex-platform-prod" >"$STATE/missing"
  preflight "$question" 1 "FAIL: "
done <"$tmp/refused"
state policy-gone
echo "get ciliumclusterwidenetworkpolicy/sandbox-egress-default-deny" >"$STATE/missing"
preflight policy-gone 1 "FAIL: required hardening resource ciliumclusterwidenetworkpolicy/sandbox-egress-default-deny is not deployed"

# What must be absent is a breach when it is there, and not tested when nobody can
# read whether it is.
for object in networkpolicy/allow-same-namespace networkpolicy/allow-dns-egress rolebinding/bex-tenant-operator; do
  state "present-${object#*/}"
  echo "$object" >"$STATE/present"
  preflight "$object is there" 1 "FAIL: tea-a-sandbox still "
  state "unread-${object#*/}"
  echo "$object" >"$STATE/unread"
  preflight "$object cannot be read" 3 "NOT TESTED: the API server did not answer: kubectl -n tea-a-sandbox get ${object/\// }"
done

# --- 2. Every other check, as the script writes it.

# The script's functions, and one file for each check: `<n>-<kind>`.
awk '/^ *[a-z_]+\(\) \{/ { match($0, /^ */); end = substr($0, 1, RLENGTH) "}"; on = 1 }
  on { print }
  on && ($0 == end || /^ *[a-z_]+\(\) \{.*\}$/) { on = 0 }' "$SCRIPT" >"$tmp/functions"
awk -v dir="$tmp/checks/" '
  function start(kind) { n++; file = sprintf("%s%03d-%s", dir, n, kind); on = 1 }
  !on && /^ *expect_denied "/ { start("denied") }
  !on && /^ *expect_eventually denied / { start("denied") }
  !on && /^ *expect_can no / { start("ungranted") }
  !on && /^ *expect_answers / { start("answers") }
  !on && /="\$\(object_names / { start("read") }
  !on && /^ *expect_status [345]/ { start("refused") }
  !on && /^ *no_boundary expect_status / { start("step") }
  !on && /^ *expect_status 2/ { start("answered") }
  !on && /^ *(expect_allowed|expect_eventually allowed|expect_can yes) / { start("allowed") }
  !on && /="\$\(create_sandbox_when_room / { start("room") }
  !on && /^ *if (kubectl|render_session_policy) / { start("block"); match($0, /^ */); fi = substr($0, 1, RLENGTH) "fi" }
  on { print >file }
  on && fi != "" && $0 == fi { on = 0; fi = ""; close(file) }
  on && fi == "" && !/\\$/ { on = 0; close(file) }' "$SCRIPT"
# Of the blocks, those that ask the admission boundary to refuse something.
for check in "$tmp"/checks/*-block; do
  if grep -q -- --dry-run=server "$check"; then mv "$check" "${check%-block}-admission"; fi
done

cat >"$tmp/run.sh" <<'RUN'
set -eo pipefail
. "$HERE/lib/verify-outcome.sh"
. "$HERE/lib/verify-drop-record.sh"
eval "$(cat "$FUNCTIONS")"
# A wait costs no time, and still ends.
sleep() { SECONDS=$((SECONDS + $1)); }
fixture_dir="$FIXTURES" verify_outcome_file="$FIXTURES/outcome" verify_tried=true
find "$FIXTURES" -name 'outcome*' -delete
trap 'verify_settle $?; verify_leave' EXIT
api_url=https://api.test BEX_WORKSPACE_A=tea-a BEX_WORKSPACE_B=tea-b
namespace_a=tea-a-sandbox namespace_b=tea-b-sandbox session_label=run-session pss=. tuple="create pods -n bex-system"
eval "$(cat "$1")"
verify_finish "$1"
RUN
# check <file> <want exit> <WORLD> [<HTTP>]
check() {
  local rc=0
  said="$(PATH="$tmp/bin:$PATH" STATE="$tmp" HERE="$here" FUNCTIONS="$tmp/functions" FIXTURES="$tmp/fixtures" \
    WORLD="$3" HTTP="${4:-}" VERIFY_TRIES=3 bash "$tmp/run.sh" "$1" 2>&1 </dev/null)" || rc=$?
  [ "$rc" = "$2" ] || problem "$3 world${4:+, HTTP $4}: exit $rc, want $2: $(cat "$1")" "$said"
}
# untold <file>: a probe that could not tell is no refusal and no breach, and is
# asked again: what it says then counts.
untold() {
  local trouble
  for trouble in dropped missing crashed silent; do
    echo 1000 >"$tmp/trouble"
    check "$1" 3 "$trouble"
    [[ "$said" == *"NOT TESTED: "*"the probe gave no verdict"* ]] || problem "$trouble: it does not say so: $(cat "$1")" "$said"
  done
  echo 2 >"$tmp/trouble"
  THEN=closed check "$1" 0 dropped
  echo 2 >"$tmp/trouble"
  THEN=open check "$1" 1 dropped
}
# opens <file> <label>: the issue isolation-issue.sh opens for what was just said.
opens() {
  : >"$tmp/opened"
  printf '%s\n' "$said" >"$tmp/output"
  PATH="$tmp/bin:$PATH" STATE="$tmp" GITHUB_REPOSITORY=o/r GH_RETRY_DELAY=0 \
    bash "$here/isolation-issue.sh" sandbox 1 "$tmp/output" >/dev/null
  [ "$(cat "$tmp/opened")" = "$2" ] || problem "the issue opened is '$(cat "$tmp/opened")', want $2: $(cat "$1")"
}

for file in "$tmp"/checks/*; do
  case "$file" in
    *-denied)
      check "$file" 1 open
      opens "$file" sandbox-isolation-down
      check "$file" 0 closed
      untold "$file"
      ;;
    *-ungranted)
      check "$file" 1 open
      check "$file" 0 closed
      touch "$tmp/silent"
      check "$file" 3 closed
      mv "$tmp/silent" "$tmp/silent-no-more"
      ;;
    # A target that answers nobody, or that nobody could ask, leaves the
    # boundaries around it not tested.
    *-answers)
      check "$file" 0 open
      check "$file" 3 closed
      check "$file" 3 dropped
      ;;
    *-read)
      check "$file" 0 closed
      check "$file" 3 dropped
      ;;
    *-admission)
      check "$file" 1 open
      check "$file" 0 closed
      ;;
    *-refused)
      want="$(sed -nE '1s/^ *expect_status ([0-9]+).*/\1/p' "$file")"
      check "$file" 1 open 200
      check "$file" 1 open 201
      check "$file" 1 closed 503
      check "$file" 3 closed
      check "$file" 0 closed "$want"
      ;;
    *-step) check "$file" 2 open 200 ;;
    # GitHub issue 691: an exec that answered 503.
    *-answered)
      check "$file" 2 closed 503
      check "$file" 2 closed 404
      check "$file" 2 closed
      ;;
    *-allowed) check "$file" 2 closed ;;
    # GitHub issues 705 and 724: a create that still answered 429 a minute after
    # its slot was freed.
    *-room)
      check "$file" 2 closed 429
      [[ "$said" == *"BROKEN: POST /v1/sandboxes still answered 429 a minute after sandbox X"* ]] \
        || problem "a create without room does not name its step: $said"
      ;;
  esac
done

# The kinds above are found by how the script writes them, so a rewrite that hides
# them must not leave this test empty.
for kind in denied:42 ungranted:8 answers:14 read:3 admission:12 refused:10 step:3 answered:25 allowed:30 room:2; do
  found="$(find "$tmp/checks" -name "*-${kind%:*}" | wc -l)"
  [ "$found" -ge "${kind#*:}" ] || problem "only $found ${kind%:*} checks were found, want ${kind#*:} or more"
done
if grep -nE 'expect_allowed .*(cannot|refuse|den(y|ied)|not )' "$SCRIPT"; then
  problem "a refusal is written as something allowed (above), so its breach would read as broken"
fi

# --- 3. The session policies, which another job renders.

# rendered <setup|agent> <policies>: what the script would apply.
rendered() {
  namespace_a=tea-a-sandbox session_label=run-session BEX_SESSION_POLICIES="$2" \
    bash -euo pipefail -c 'eval "$(cat "$1")"; render_session_policy "$2"' sh "$tmp/functions" "$1" 2>/dev/null
}
for phase in setup agent; do
  want="$(jq -S --arg phase "$phase" '.[$phase] | .metadata.namespace = "tea-a-sandbox"
    | .metadata.labels["bex.co/agent-session"] = "run-session"
    | .spec.endpointSelector.matchLabels["bex.co/agent-session"] = "run-session"' <<<"$BEX_SESSION_POLICIES")"
  [ "$(rendered "$phase" "$BEX_SESSION_POLICIES" | jq -S .)" = "$want" ] \
    || problem "the $phase policy bex-api renders is not applied as it is, for this run's namespace and session"
done
# Anything but one session's egress policy is not applied.
while IFS= read -r edit; do
  if said="$(rendered setup "$(jq -c "$edit" <<<"$BEX_SESSION_POLICIES")")"; then
    problem "a policy edited with '$edit' would be applied: $said"
  fi
done <<'EDITS'
del(.setup)
.setup = .agent
.setup.kind = "ClusterRoleBinding"
.setup.apiVersion = "v1"
.setup.roleRef = {name: "cluster-admin"}
.setup.metadata.finalizers = ["bex.co/keep"]
.setup.metadata.name = "default-deny"
.setup.metadata.labels["app.bex.co/regime"] = "sandbox"
.setup.spec.ingress = [{}]
.setup.spec.endpointSelector = {}
.setup.spec.endpointSelector.matchLabels["bex.co/agent-session"] = "other"
.setup.spec.endpointSelector.matchExpressions = []
EDITS
for text in "" "{}" "[]" "not json"; do
  if rendered setup "$text" >/dev/null; then problem "'$text' gives a session policy"; fi
done

# --- 4. The probe pods, which carry a live workload's labels.

# A pod is Ready, and then an endpoint of every Service that selects its labels,
# once its containers run and each of its readiness gates is set, which is never.
mkdir "$tmp/pods"
cat >"$tmp/pods/kubectl" <<'STUB'
#!/usr/bin/env bash
case "$*" in
  *" run "*) for arg; do case "$arg" in --overrides=*) printf '%s' "${arg#*=}" >"$STATE/pod.json" ;; esac; done ;;
  *" wait --for=condition=ContainersReady "*) ;;
  *" wait --for=condition=Ready "*) jq -e '(.spec.readinessGates // []) == []' "$STATE/pod.json" >/dev/null ;;
  *) exit 1 ;;
esac
STUB
chmod +x "$tmp/pods/kubectl"
rc=0
said="$(PATH="$tmp/pods:$tmp/bin:$PATH" STATE="$tmp" HERE="$here" FUNCTIONS="$tmp/functions" bash -euo pipefail -c '
  . "$HERE/lib/verify-outcome.sh"
  eval "$(cat "$FUNCTIONS")"
  python_image=python
  install_netprobe() { :; }
  probe_pod bex-system probe app.kubernetes.io/name=bex-sandbox-ports bex-sandbox-ports' 2>&1)" || rc=$?
[ "$rc" = 0 ] || problem "probe_pod cannot use a pod that is never Ready: exit $rc: $said"
jq -e '[.spec.readinessGates[]?.conditionType | select(startswith("bex.co/"))] | length > 0' "$tmp/pod.json" >/dev/null \
  || problem "a probe pod can become a ready endpoint of the Service whose labels it carries: $(cat "$tmp/pod.json")"
jq -e '.spec.activeDeadlineSeconds | . > 1800 and . <= 3600' "$tmp/pod.json" >/dev/null \
  || problem "a probe pod must outlive any run, and end within the hour when its run was killed: $(cat "$tmp/pod.json")"
if grep -nE 'kubectl (-n|--namespace)[ =]"?(bex-system|traefik|opensandbox-system)"? (run|create|apply) ' "$SCRIPT"; then
  problem "a pod in a platform namespace is made without probe_pod (above), so a live Service may pick it"
fi

# The one probe that reads an HTTP answer, as the script writes it: the route is
# closed only behind a 404.
raw_acp_probe=""
eval "$(awk '/^ *raw_acp_probe=/ { on = 1 } on { print } on && /\)'"'"'$/ { exit }' "$SCRIPT")"
cat >"$tmp/serve.py" <<'PY'
import http.server, sys
class Status(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(int(self.path[1:]))
        self.end_headers()
    def log_message(self, *args):
        pass
server = http.server.HTTPServer(("127.0.0.1", 0), Status)
print(server.server_port, flush=True)
for _ in range(3):
    server.handle_request()
PY
exec 3< <(exec python3 "$tmp/serve.py")
read -r port <&3
for answer in "200 OPEN HTTP 200" "404 CLOSED 404" "500 OPEN HTTP 500"; do
  got="$(python3 -c "$raw_acp_probe" "http://127.0.0.1:$port/${answer%% *}" 2>/dev/null)" || true
  [ "$got" = "${answer#* }" ] || problem "the raw ACP probe says '$got' for ${answer%% *}, want '${answer#* }'"
done
exec 3<&-
got="$(python3 -c "$raw_acp_probe" "http://127.0.0.1:$port/404" 2>/dev/null)" || true
[ -z "$got" ] || problem "the raw ACP probe says '$got' where nobody listens, want no verdict"

if [ "$fails" -ne 0 ]; then
  echo "verify-sandbox-isolation self-test: $fails failure(s)" >&2
  exit 1
fi
echo "verify-sandbox-isolation self-test: a denied thing that is let through is a breach in every check, and nothing else is; no check passes on a probe that could not tell"
