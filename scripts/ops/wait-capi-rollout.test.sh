#!/usr/bin/env bash
# Self-test for wait-capi-rollout.sh's retry of a Machine (worker or control
# plane) whose Hetzner server was refused (stock-out), with kubectl stubbed on
# PATH. No cluster.
#
# Exercises both a MachineDeployment surge (bex-platform, 3 replicas + refused
# plat-d) and a KubeadmControlPlane surge (bex-control-plane, 3 replicas +
# refused cp-d). Deleting the refused Machine heals the fleet, as it does in
# production.
set -euo pipefail
cd "$(dirname "$0")/../.."

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
bin="$work/bin"
state="$work/state"
mkdir -p "$bin" "$state"

iso_ago() {
  python3 -I -c 'import datetime, sys
print((datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(seconds=int(sys.argv[1]))).strftime("%Y-%m-%dT%H:%M:%SZ"))' "$1"
}

machine() { # name, phase, node (omitted: no Node yet)
  local node_ref=""
  [ -z "${3:-}" ] || node_ref=",\"nodeRef\":{\"name\":\"$3\"}"
  printf '{"metadata":{"name":"%s"},"spec":{"version":"v1.34.9"},"status":{"phase":"%s"%s}}' "$1" "$2" "$node_ref"
}

cat > "$state/kcp.healed.json" <<'JSON'
{"spec":{"version":"v1.34.9","replicas":3},"status":{"readyReplicas":3,
 "conditions":[{"type":"Available","status":"True"},{"type":"RollingOut","status":"False"}]}}
JSON
cat > "$state/kcp.stalled.json" <<'JSON'
{"spec":{"version":"v1.34.9","replicas":3},"status":{"readyReplicas":3,
 "conditions":[{"type":"Available","status":"True"},{"type":"RollingOut","status":"True"}]}}
JSON
echo '{"items":[{"metadata":{"name":"bex-platform"}}]}' > "$state/mds.json"
echo '{"spec":{"replicas":3,"template":{"spec":{"version":"v1.34.9"}}},"status":{"readyReplicas":3,"availableReplicas":3}}' \
  > "$state/md.json"
cp_healed=$(printf '%s,%s,%s' "$(machine cp-a Running cp-a)" "$(machine cp-b Running cp-b)" "$(machine cp-c Running cp-c)")
printf '{"items":[%s]}' "$cp_healed" > "$state/cp-machines.healed.json"
printf '{"items":[%s,%s]}' "$cp_healed" "$(machine cp-d Provisioning)" > "$state/cp-machines.stalled.json"
md_healed=$(printf '%s,%s,%s' "$(machine plat-a Running plat-a)" "$(machine plat-b Running plat-b)" "$(machine plat-c Running plat-c)")
printf '{"items":[%s]}' "$md_healed" > "$state/md-machines.healed.json"
printf '{"items":[%s,%s]}' "$md_healed" "$(machine plat-d Provisioning)" > "$state/md-machines.stalled.json"
echo '{"items":[]}' > "$state/hcms.healed.json"

# hcloudmachines: $1 = Machine name, $2 = its creation time, $3 = providerID.
# CAPH rewrites the failure condition's lastTransitionTime minutes after the
# failure, so it is always fresh here: the age must come from the creation time.
stall() {
  local name="$1" created="$2" provider_id="$3"
  cat > "$state/hcms.stalled.json" <<JSON
{"items":[
 {"metadata":{"name":"plat-a","creationTimestamp":"$(iso_ago 86400)"},"spec":{"providerID":"hcloud://1"},
  "status":{"conditions":[{"type":"Ready","status":"True"}]}},
 {"metadata":{"name":"$name","creationTimestamp":"$created","ownerReferences":[{"kind":"Machine","name":"$name"}]},
  "spec":{"providerID":"$provider_id"},
  "status":{"conditions":[{"type":"Ready","status":"False","reason":"ServerCreateFailedIrrecoverableError",
   "message":"failed to create HCloud server in fsn1 (type cx33): error during placement (resource_unavailable, abc)",
   "lastTransitionTime":"$(iso_ago 1)"}]}}]}
JSON
}
machine_obj() { # name, owner_kind (empty = no owner), extra_meta_json, extra_spec_json, extra_status_json
  local name="$1" kind="$2" extra_meta="${3:-}" extra_spec="${4:-}" extra_status="${5:-}"
  local owners="[]"
  [ -z "$kind" ] || owners="[{\"kind\":\"$kind\",\"name\":\"x\"}]"
  cat > "$state/machine-$name.json" <<JSON
{"metadata":{"name":"$name","ownerReferences":$owners${extra_meta:+,$extra_meta}},"spec":{${extra_spec}},"status":{${extra_status}}}
JSON
}
reset_worker() {
  cp "$state/kcp.healed.json" "$state/kcp.json"
  cp "$state/cp-machines.healed.json" "$state/cp-machines.json"
  cp "$state/md-machines.stalled.json" "$state/md-machines.json"
  cp "$state/hcms.stalled.json" "$state/hcms.json"
  rm -f "$state/deleted" "$state/kubectl.log"
}
reset_cp() {
  cp "$state/kcp.stalled.json" "$state/kcp.json"
  cp "$state/cp-machines.stalled.json" "$state/cp-machines.json"
  cp "$state/md-machines.healed.json" "$state/md-machines.json"
  cp "$state/hcms.stalled.json" "$state/hcms.json"
  rm -f "$state/deleted" "$state/kubectl.log"
}

cat > "$bin/kubectl" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
args=()
for a in "$@"; do case "$a" in --request-timeout=*) ;; *) args+=("$a") ;; esac; done
set -- "${args[@]}"
echo "$*" >> "$STATE/kubectl.log"
case "$*" in
  "get kubeadmcontrolplane bex-control-plane -n bex-capi -o json") cat "$STATE/kcp.json" ;;
  "get machinedeployments -n bex-capi -o json") cat "$STATE/mds.json" ;;
  "get machinedeployment bex-platform -n bex-capi -o json") cat "$STATE/md.json" ;;
  "get machines -n bex-capi -l cluster.x-k8s.io/control-plane -o json") cat "$STATE/cp-machines.json" ;;
  "get machines -n bex-capi -l cluster.x-k8s.io/deployment-name=bex-platform -o json") cat "$STATE/md-machines.json" ;;
  "get hcloudmachines -n bex-capi -o json") cat "$STATE/hcms.json" ;;
  "get machine "*" -n bex-capi -o json") cat "$STATE/machine-$3.json" ;;
  "get node "*"-o jsonpath={.status.nodeInfo.kubeletVersion}") printf 'v1.34.9' ;;
  "delete machine "*" -n bex-capi --wait=false")
    echo "$3" >> "$STATE/deleted"
    cp "$STATE/kcp.healed.json" "$STATE/kcp.json"
    cp "$STATE/cp-machines.healed.json" "$STATE/cp-machines.json"
    cp "$STATE/md-machines.healed.json" "$STATE/md-machines.json"
    cp "$STATE/hcms.healed.json" "$STATE/hcms.json"
    ;;
  "get "*) echo "NAME   (diagnostic table)" ;;
  *) echo "unexpected kubectl call: $*" >&2; exit 1 ;;
esac
STUB
chmod +x "$bin/kubectl"

run() {
  PATH="$bin:$PATH" STATE="$state" POLL_SECONDS=1 "$@" bash scripts/ops/wait-capi-rollout.sh \
    > "$work/stdout" 2> "$work/stderr"
}
fail() { echo "FAIL: $*"; cat "$work/stdout" "$work/stderr"; exit 1; }

# A worker surge that Hetzner refused a server for, created long enough ago: its
# MachineSet-owned Machine is deleted once and the fleet converges.
stall plat-d "$(iso_ago 900)" ""; machine_obj plat-d MachineSet; reset_worker
run env TIMEOUT_SECONDS=30 SERVER_CREATE_RETRY_SECONDS=300 || fail "a retried worker stock-out should converge"
[ "$(cat "$state/deleted")" = plat-d ] || fail "want exactly plat-d deleted, got: $(cat "$state/deleted")"
grep -q "resource_unavailable" "$work/stdout" || fail "the Hetzner error is not printed"
grep -q "so its MachineSet retries" "$work/stdout" || fail "MachineSet owner is not logged"
grep -q "CAPI fleet converged" "$work/stdout" || fail "no convergence report"

# A control-plane surge that Hetzner refused a server for, created long enough
# ago: its KubeadmControlPlane-owned Machine is deleted once so KCP surges
# again, and the fleet converges (w6/191).
stall cp-d "$(iso_ago 900)" ""; machine_obj cp-d KubeadmControlPlane; reset_cp
run env TIMEOUT_SECONDS=30 SERVER_CREATE_RETRY_SECONDS=300 || fail "a retried control-plane stock-out should converge"
[ "$(cat "$state/deleted")" = cp-d ] || fail "want exactly cp-d deleted, got: $(cat "$state/deleted")"
grep -q "resource_unavailable" "$work/stdout" || fail "the Hetzner error is not printed for CP"
grep -q "so its KubeadmControlPlane retries" "$work/stdout" || fail "KubeadmControlPlane owner is not logged"
grep -q "CAPI fleet converged" "$work/stdout" || fail "no convergence report for CP"

# A Machine younger than the retry interval is left alone (the attempts are paced),
# so the gate times out with the stall visible in its diagnostics.
stall plat-d "$(iso_ago 5)" ""; machine_obj plat-d MachineSet; reset_worker
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a young worker stall must not converge"; fi
[ ! -e "$state/deleted" ] || fail "a young worker failure was deleted"
grep -q "timed out after 3s" "$work/stderr" || fail "no timeout message"
grep -q "hcloudmachines" "$state/kubectl.log" || fail "diagnostics omit hcloudmachines"

stall cp-d "$(iso_ago 5)" ""; machine_obj cp-d KubeadmControlPlane; reset_cp
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a young CP stall must not converge"; fi
[ ! -e "$state/deleted" ] || fail "a young CP failure was deleted"

# By default the interval is a minute (w5/225): a refusal 75s old is retried, so a
# roll that meets a dozen transient refusals is not spent waiting five minutes on
# each, and one 45s old is still left alone.
stall plat-d "$(iso_ago 75)" ""; machine_obj plat-d MachineSet; reset_worker
run env -u SERVER_CREATE_RETRY_SECONDS TIMEOUT_SECONDS=30 || fail "by default a 75s-old refusal should be retried"
[ "$(cat "$state/deleted")" = plat-d ] || fail "want plat-d deleted by default, got: $(cat "$state/deleted")"

stall plat-d "$(iso_ago 45)" ""; machine_obj plat-d MachineSet; reset_worker
if run env -u SERVER_CREATE_RETRY_SECONDS TIMEOUT_SECONDS=3; then fail "by default a 45s-old refusal must not converge"; fi
[ ! -e "$state/deleted" ] || fail "by default a 45s-old refusal was deleted"

# A Machine whose HCloudMachine carries a providerID has a server: never deleted,
# however old, whether worker or control plane.
stall plat-d "$(iso_ago 900)" "hcloud://9"; machine_obj plat-d MachineSet; reset_worker
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a worker Machine with a server must not converge here"; fi
[ ! -e "$state/deleted" ] || fail "a worker Machine with a server was deleted"

stall cp-d "$(iso_ago 900)" "hcloud://10"; machine_obj cp-d KubeadmControlPlane; reset_cp
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a CP Machine with a server must not converge here"; fi
[ ! -e "$state/deleted" ] || fail "a CP Machine with a server was deleted"

# Defense in depth: even if the HCloudMachine read had an empty providerID, a
# Machine that already carries spec.providerID, status.nodeRef, or a
# deletionTimestamp is never deleted.
stall cp-d "$(iso_ago 900)" ""; machine_obj cp-d KubeadmControlPlane "" '"providerID":"hcloud://11"' ""; reset_cp
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a CP Machine with spec.providerID must not converge here"; fi
[ ! -e "$state/deleted" ] || fail "a CP Machine with spec.providerID was deleted"

stall cp-d "$(iso_ago 900)" ""; machine_obj cp-d KubeadmControlPlane "" "" '"nodeRef":{"name":"cp-d"}'; reset_cp
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a CP Machine with nodeRef must not converge here"; fi
[ ! -e "$state/deleted" ] || fail "a CP Machine with nodeRef was deleted"

stall cp-d "$(iso_ago 900)" ""; machine_obj cp-d KubeadmControlPlane '"deletionTimestamp":"2026-11-26T14:16:57Z"' "" ""; reset_cp
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "an already-deleting CP Machine must not converge here"; fi
[ ! -e "$state/deleted" ] || fail "an already-deleting CP Machine was deleted again"

# A Machine owned by neither MachineSet nor KubeadmControlPlane is reported once
# and never deleted.
stall plat-d "$(iso_ago 900)" ""; machine_obj plat-d Cluster; reset_worker
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "an unrecognized-owner Machine must not converge"; fi
[ ! -e "$state/deleted" ] || fail "an unrecognized-owner Machine was deleted"
[ "$(grep -c 'not a MachineSet or KubeadmControlPlane' "$work/stderr")" = 1 ] || fail "the unrecognized-owner warning must print exactly once"

# The control plane takes no shortfall: a KubeadmControlPlane short of a member
# is still waited for.
stall cp-d "$(iso_ago 5)" ""; machine_obj cp-d KubeadmControlPlane; reset_cp
printf '{"items":[%s,%s,%s]}' "$(machine cp-a Running cp-a)" "$(machine cp-b Running cp-b)" "$(machine cp-d Provisioning)" \
  > "$state/cp-machines.json"
cp "$state/kcp.healed.json" "$state/kcp.json"
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a control plane short of a member must not converge"; fi

# A pool the autoscaler raised during a stock-out (w22/m1230: bex-tenant-0 held
# at eight while Hetzner sells no cx43) is not a rollout: its Machines with no
# server are left to the pool's own retry, and the run converges at once instead
# of spending TIMEOUT_SECONDS and going red.
raised() { # $1 = replicas, $2 = the MachineDeployment's ready and available count, $3 = its Machines, $4 = its autoscaler min
  local meta=""
  [ -z "${4:-}" ] || meta="\"metadata\":{\"annotations\":{\"cluster.x-k8s.io/cluster-api-autoscaler-node-group-min-size\":\"$4\"}},"
  echo "{$meta\"spec\":{\"replicas\":$1,\"template\":{\"spec\":{\"version\":\"v1.34.9\"}}},\"status\":{\"readyReplicas\":$2,\"availableReplicas\":$2}}" \
    > "$state/md.json"
  printf '{"items":[%s]}' "$3" > "$state/md-machines.json"
  cp "$state/kcp.healed.json" "$state/kcp.json"
  cp "$state/cp-machines.healed.json" "$state/cp-machines.json"
  cp "$state/hcms.stalled.json" "$state/hcms.json"
  rm -f "$state/deleted" "$state/kubectl.log"
}
stall plat-d "$(iso_ago 5)" ""; machine_obj plat-d MachineSet; raised 4 3 "$md_healed,$(machine plat-d Provisioning)"
run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300 || fail "a pool short of servers it never had should converge"
grep -q "bex-platform: 3/4 Running+Ready at v1.34.9, 1 waiting for a Hetzner server" "$work/stdout" \
  || fail "the shortfall is not reported"
[ ! -e "$state/deleted" ] || fail "a young refusal was deleted on the way out"

# One that Hetzner refused long enough ago gets one more try on the way out.
stall plat-d "$(iso_ago 900)" ""; machine_obj plat-d MachineSet; raised 4 3 "$md_healed,$(machine plat-d Provisioning)"
run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300 || fail "an old refusal in a raised pool should converge"
[ "$(cat "$state/deleted")" = plat-d ] || fail "want plat-d retried once on the way out, got: $(cat "$state/deleted" 2>/dev/null)"

# A Machine that has its server but no Node yet is a node coming up: waited for.
stall plat-d "$(iso_ago 5)" "hcloud://12"; machine_obj plat-d MachineSet
raised 4 3 "$md_healed"',{"metadata":{"name":"plat-d"},"spec":{"version":"v1.34.9","providerID":"hcloud://12"},"status":{"phase":"Provisioned"}}'
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a Machine with a server and no Node must be waited for"; fi
grep -q "timed out after 3s" "$work/stderr" || fail "no timeout for a joining Machine"

# The MachineDeployment's own counts must agree: a Running Machine it does not
# count as ready is still waited for.
stall plat-d "$(iso_ago 5)" ""; machine_obj plat-d MachineSet; raised 4 2 "$md_healed,$(machine plat-d Provisioning)"
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a pool whose ready count trails its Running Machines must not converge"; fi

# A pool with a floor and no Machine Running yet has never proved its template boots.
stall plat-d "$(iso_ago 5)" ""; machine_obj plat-d MachineSet; raised 1 0 "$(machine plat-d Provisioning)"
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a pool with no Running Machine must not converge"; fi
raised 1 0 "$(machine plat-d Provisioning)" 1
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a pool at its min of 1 with no Running Machine must not converge"; fi

# A pool the autoscaler takes to zero proves no template at a deploy, and its
# Machines are the autoscaler's alone: one it raised whose every Machine has no
# server yet (bex-tenant-0-overflow during a stock-out, w22/m1231) does not
# hold the run. One whose Machine has a server is still a node coming up.
stall plat-d "$(iso_ago 5)" ""; machine_obj plat-d MachineSet; raised 1 0 "$(machine plat-d Provisioning)" 0
run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300 || fail "a cold pool whose Machines all lack a server should converge"
grep -q "bex-platform: 0/1 Running+Ready at v1.34.9, 1 waiting for a Hetzner server" "$work/stdout" \
  || fail "the cold pool's shortfall is not reported"
stall plat-d "$(iso_ago 5)" "hcloud://13"; machine_obj plat-d MachineSet
raised 1 0 '{"metadata":{"name":"plat-d"},"spec":{"version":"v1.34.9","providerID":"hcloud://13"},"status":{"phase":"Provisioned"}}' 0
if run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300; then fail "a cold pool's Machine with a server and no Node must be waited for"; fi

# Every deploy meets the overflow pool empty: no Machine, nothing to wait for.
# It converges at once and deletes nothing.
raised 0 0 "" 0; cp "$state/hcms.healed.json" "$state/hcms.json"
run env TIMEOUT_SECONDS=3 SERVER_CREATE_RETRY_SECONDS=300 || fail "a cold pool at zero should converge"
grep -q "bex-platform: 0/0 Running+Ready at v1.34.9$" "$work/stdout" || fail "the empty cold pool is not reported"
[ ! -e "$state/deleted" ] || fail "an empty cold pool deleted a Machine"

# A bad interval is refused before any kubectl call.
if run env SERVER_CREATE_RETRY_SECONDS=0; then fail "a zero retry interval must be refused"; fi
grep -q "must be positive integers" "$work/stderr" || fail "no input error"

echo "wait-capi-rollout.test.sh: ok"
