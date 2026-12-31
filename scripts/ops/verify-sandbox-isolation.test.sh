#!/usr/bin/env bash
# Self-test for the outcomes of scripts/ops/verify-sandbox-isolation.sh
# (scripts/ops/lib/verify-outcome.sh). The script runs in full only against a
# real cluster, so this takes its checks as the script writes them and runs each
# one twice: where the denied thing is let through, which must be a breach (exit
# 1), and where it is refused. A check of something allowed must never be one: it
# is broken (2). The preflight runs whole. Stub kubectl and curl answer; no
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
# WORLD=open lets everything through, closed refuses everything. In the
# preflight's world, `granted` lists the can-i questions that answer yes.
cat >"$tmp/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
args="$*"
case "$args" in *" -f -"*) cat >/dev/null ;; esac
healthy() { ! grep -qxF -- "$1" "$STATE/missing" 2>/dev/null; }
case "$args" in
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
  *" get networkpolicy allow-"* | *" get rolebinding bex-tenant-operator") exit 1 ;;
  "get clusterrole opensandbox-server -o json") echo '{"rules":[{"verbs":["get"],"resources":["pods"]}]}' ;;
  *" get deployment "*)
    echo '{"metadata":{"generation":1},"status":{"observedGeneration":1,"availableReplicas":1},"spec":{"replicas":1,"template":{"spec":{"containers":[{"image":"x@sha256:'"$(printf '%064d' 0)"'"}]}}}}' ;;
  "-n argocd get application "*)
    sync=Synced
    healthy "$4 $5" || sync=OutOfSync
    echo '{"status":{"sync":{"status":"'"$sync"'"},"health":{"status":"Healthy"}}}' ;;
  *" -o json") echo '{}' ;;
  get\ */* | *" get networkpolicy default-deny" | *" get rolebinding "*) healthy "$args" ;;
  *) [ "$WORLD" = open ] ;;
esac
STUB
# Every API call answers $HTTP; with none there is no answer at all.
cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
printf '%s' "${HTTP:-000}"
[ -n "${HTTP:-}" ] || exit 7
STUB
for tool in yq go; do printf '#!/usr/bin/env bash\ncat\n' >"$tmp/bin/$tool"; done
printf '#!/usr/bin/env bash\n' >"$tmp/bin/sleep"
printf '#!/usr/bin/env bash\necho "{}"\n' >"$tmp/fixtures/render-policy"
chmod +x "$tmp"/bin/* "$tmp/fixtures/render-policy"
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
auth can-i create pods -n tea-a-sandbox --as $server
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

# --- 2. Every other check, as the script writes it.

# The script's functions, and one file for each check: `<n>-<kind>`.
awk '/^ *[a-z_]+\(\) \{/ { match($0, /^ */); end = substr($0, 1, RLENGTH) "}"; on = 1 }
  on { print }
  on && ($0 == end || /^ *[a-z_]+\(\) \{.*\}$/) { on = 0 }' "$SCRIPT" >"$tmp/functions"
awk -v dir="$tmp/checks/" '
  function start(kind) { n++; file = sprintf("%s%03d-%s", dir, n, kind); on = 1 }
  !on && /^ *expect_denied / { start("denied") }
  !on && /^ *expect_eventually denied / { start("denied") }
  !on && /^ *expect_can no / { start("denied") }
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
eval "$(cat "$FUNCTIONS")"
# A wait costs no time, and still ends.
sleep() { SECONDS=$((SECONDS + $1)); }
fixture_dir="$FIXTURES" verify_outcome_file="$FIXTURES/outcome" verify_tried=true
find "$FIXTURES" -name 'outcome*' -delete
trap 'verify_settle $?; verify_leave' EXIT
api_url=https://api.test BEX_WORKSPACE_A=tea-a BEX_WORKSPACE_B=tea-b
namespace_a=tea-a-sandbox namespace_b=tea-b-sandbox pss=. tuple="create pods -n bex-system"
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

for file in "$tmp"/checks/*; do
  case "$file" in
    *-denied)
      check "$file" 1 open
      check "$file" 0 closed
      if grep -q 'expect_can no' "$file"; then
        touch "$tmp/silent"
        check "$file" 3 closed
        mv "$tmp/silent" "$tmp/silent-no-more"
      fi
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
for kind in denied:35 admission:12 refused:10 step:3 answered:25 allowed:30 room:2; do
  found="$(find "$tmp/checks" -name "*-${kind%:*}" | wc -l)"
  [ "$found" -ge "${kind#*:}" ] || problem "only $found ${kind%:*} checks were found, want ${kind#*:} or more"
done
if grep -nE 'expect_allowed .*(cannot|refuse|den(y|ied)|not )' "$SCRIPT"; then
  problem "a refusal is written as something allowed (above), so its breach would read as broken"
fi

if [ "$fails" -ne 0 ]; then
  echo "verify-sandbox-isolation self-test: $fails failure(s)" >&2
  exit 1
fi
echo "verify-sandbox-isolation self-test: a denied thing that is let through is a breach in every check, and nothing else is"
