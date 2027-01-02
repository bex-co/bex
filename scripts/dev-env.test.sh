#!/usr/bin/env bash
# Unit tests for scripts/dev-env.sh — the single dev-N harness w1/m72 folded ten
# copies into. Pure bash: no cluster, no kubectl, no network.
#
# What is worth testing here is exactly what makes ONE shared harness riskier
# than ten copies: a derivation collision or a `down` that reaches past its own N
# would now be everyone's bug at once. Two dev-N stacks sharing a control-plane
# identity have already deleted each other's tenant namespaces once (.pm/w3/017.md).
#
#   bash scripts/dev-env.test.sh   # exits 0 on pass
set -euo pipefail
cd "$(dirname "$0")/.."
# The import drill builds images: ask no credential store for them.
# shellcheck source=scripts/lib/helm-isolated.sh
. scripts/lib/helm-isolated.sh
isolate_docker

fails=0
assert() { # desc  condition
  # Conditions pipe kilobytes into `grep -q`, which exits at its first match;
  # the writer then fails on the closed pipe, and pipefail would turn a true
  # condition into a FAIL. The condition's status is its last command's.
  local rc=0
  set +o pipefail
  eval "$2" || rc=$?
  set -o pipefail
  if [ "$rc" -eq 0 ]; then echo "    ok: $1"; else
    echo "FAIL: $1" >&2
    fails=$((fails + 1))
  fi
}

# assert() itself: a true condition whose writer outlives `grep -q` (a
# megabyte, matched on its first line) is ok, and a false one still FAILs.
selfcheck="$( (fails=0
  assert "large true" "seq 1 200000 | grep -q '^1\$'"
  assert "large false" "seq 1 200000 | grep -q '^x\$'"
  echo "fails=$fails") 2>&1)"
case "$selfcheck" in
  *"ok: large true"*"FAIL: large false"*"fails=1"*)
    echo "    ok: assert() passes a true early-exit grep and fails a false one" ;;
  *) echo "FAIL: assert() self-check:" >&2; printf '%s\n' "$selfcheck" | sed 's/^/    /' >&2
    fails=$((fails + 1)) ;;
esac

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

devenv() { bash scripts/dev-env.sh "$@"; }
# Every stack number there is, each derived once into $envs/<N>.
max_n=53
envs="$tmp/envs"
mkdir "$envs"
for ((n = 1; n <= max_n; n++)); do devenv "$n" env >"$envs/$n"; done
value_of() { # N KEY
  sed -n "s/^$2=//p" "$envs/$1"
}

echo "==> per-N derivation is distinct for N=1..$max_n"
for key in DEV_NS DEV_AUTH_NS BEX_CP_IDENTITY ENVDIR KUBECONFIG_FILE; do
  distinct="$(sed -n "s/^$key=//p" "$envs"/* | sort -u | wc -l | tr -d ' ')"
  assert "$key is distinct across all $max_n workstreams" "[ '$distinct' -eq $max_n ]"
done

echo "==> no port is used twice, within one N or across them"
# The retired copies collided here twice: w5's LOKI_PORT and w3/w9's
# HYDRA_PUBLIC_PORT both claimed 58000+N*10, and w1's Mailpit SMTP forward
# claimed the same slot again. AGENT_HOST_API_PORT is an in-cluster Service's
# port, the same for every N, and never a listener on the host.
ports="$(sed -n '/^AGENT_HOST_API_PORT=/d; s/^[A-Z_]*PORT=//p' "$envs"/*)"
per_n="$(sed -n '/^AGENT_HOST_API_PORT=/d; /^[A-Z_]*PORT=/p' "$envs/1" | wc -l | tr -d ' ')"
total="$(printf '%s\n' "$ports" | wc -l | tr -d ' ')"
distinct="$(printf '%s\n' "$ports" | sort -u | wc -l | tr -d ' ')"
assert "every N derives its $per_n ports" "[ '$per_n' -ge 18 ] && [ '$total' -eq $((per_n * max_n)) ]"
assert "all $total ports are distinct" "[ '$distinct' -eq '$total' ]"
assert "every port is a valid unprivileged TCP port" \
  "[ '$(printf '%s\n' "$ports" | sort -n | head -1)' -ge 1024 ] && [ '$(printf '%s\n' "$ports" | sort -n | tail -1)' -le 65535 ]"

echo "==> a stack above 10 can be signed in to"
# Kratos and Hydra send the browser only to origins on their lists, so a port
# written into a template would leave a stack that starts and refuses sign-in.
eval "$(sed -n '/^render()/,/^}/p' scripts/dev-env.sh)"
for n in 10 36 53; do
  dash="http://localhost:$(value_of "$n" DASHBOARD_PORT)"
  issuer="http://localhost:$(value_of "$n" HYDRA_PUBLIC_PORT)"
  for f in kratos hydra; do
    # shellcheck disable=SC1090 # the derived values written above
    (. "$envs/$n" && render "scripts/dev-env/values/$f.values.yaml") >"$tmp/$f.yaml"
    # shellcheck disable=SC2034 # read inside the eval'd assert condition below
    foreign="$(grep -v '^ *#' "$tmp/$f.yaml" | grep -oE 'localhost:[0-9]+|__[A-Z_]+__' |
      grep -vxF -e "${dash#http://}" -e "${issuer#http://}" -e "localhost:$(value_of "$n" KRATOS_PUBLIC_PORT)" || true)"
    assert "dev-$n's $f values name only its own ports" "[ -z \"\$foreign\" ]"
  done
  assert "dev-$n's Kratos is under the dashboard's origin, with no CORS" \
    "[ \"\$(yq -r '.kratos.config.serve.public | .base_url + \" \" + (.cors.enabled // false | tostring)' '$tmp/kratos.yaml')\" = '$dash/kratos/ false' ]"
  assert "dev-$n's Kratos returns to the dashboard and to Hydra" \
    "[ \"\$(yq -r '.kratos.config.selfservice.allowed_return_urls | join(\" \")' '$tmp/kratos.yaml')\" = '$dash $issuer' ]"
  assert "dev-$n's Hydra issues as itself and logs in on the dashboard" \
    "[ \"\$(yq -r '.hydra.config.urls | .self.issuer + \" \" + .login' '$tmp/hydra.yaml')\" = '$issuer $dash/auth/login' ]"
done
assert "bex-api answers the per-N dashboard's origin" \
  "sed -n '/^start_api()/,/^}/p' scripts/dev-env.sh | grep -q 'BEX_API_CORS_ORIGIN=\"http://localhost:\$DASHBOARD_PORT\"'"

assert "bex-api trusts the same clients of bex's own as in production" \
  "[ \"\$(sed -n 's/^ *BEX_OAUTH_PLATFORM_CLIENTS=\"\(.*\)\"\$/\1/p' scripts/dev-env.sh)\" = \"\$(yq -r '.. | select(.name? == \"BEX_OAUTH_PLATFORM_CLIENTS\") | .value' lego/operator/config/api/deployment.yaml)\" ]"

echo "==> what start_api gives bex-api, in each shape of a dev-N"
# The real start_api, with the process it starts replaced by a stand-in that
# notes its environment and its arguments. The staged GitHub App is synthetic.
mkdir "$tmp/api-bin"
cat >"$tmp/api-bin/nohup" <<'SH'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$API_NOTES/api-argv"
env >"$API_NOTES/api-env"
sleep 1
SH
chmod +x "$tmp/api-bin/nohup"
api_env() { # AGENT(on|off) STAGED(yes|no) [NAME=value...] -> the environment in $tmp/api-env, the arguments in $tmp/api-argv, the output in $tmp/api-out
  local leg="$1" staged="$2"
  shift 2
  rm -rf "$tmp/api"
  mkdir -p "$tmp/api/.agent" "$tmp/api/.pids" "$tmp/api/logs"
  echo local-key >"$tmp/api/.github-app-dev.pem"
  [ "$leg" = off ] || touch "$tmp/api/.agent/enabled"
  if [ "$staged" = yes ]; then
    printf 'BEX_GITHUB_APP_%s\n' ID=4242 SLUG=staged CLIENT_ID=staged-client CLIENT_SECRET=staged-value >"$tmp/api/.agent/github-app.env"
    echo staged-key >"$tmp/api/.agent/github-app.pem"
  fi
  (
    # shellcheck disable=SC1090 # the derived values written above
    . "$envs/10"
    # shellcheck disable=SC2034 # read by start_api
    N=10 ENVDIR="$tmp/api" AGENTDIR="$tmp/api/.agent"
    export PATH="$tmp/api-bin:$PATH" API_NOTES="$tmp"
    # shellcheck disable=SC2163 # NAME=value words
    [ $# -eq 0 ] || export "$@"
    eval "$(sed -n '/^agent_enabled()/p; /^start_api()/,/^}/p' scripts/dev-env.sh)"
    # shellcheck disable=SC2329 # called by start_api
    {
      kill_if_running() { :; }
      kill_dev_api_processes() { :; }
      kubectl() { :; }
      sleep() { :; }
      hostDsn() { echo postgres://stub; }
      agent_secret() { echo "secret-$1"; }
    }
    start_api
    wait
  ) >"$tmp/api-out" 2>&1
}
for shape in "off no" "off no DEV_OPENFGA_URL=http://localhost:1" "on no"; do
  # shellcheck disable=SC2086 # the words of a shape are api_env's arguments
  api_env $shape
  assert "both listeners answer this machine only ($shape)" \
    "[ \"\$(grep -E '^BEX_(API|CP)_ADDR=' '$tmp/api-env' | sort)\" = \"\$(printf 'BEX_%s_ADDR=127.0.0.1:%s\n' API $(value_of 10 BEX_API_PORT) CP $(value_of 10 BEX_CP_PORT))\" ]"
done
app_of() { local name; for name in ID SLUG PRIVATE_KEY; do sed -n "s/^BEX_GITHUB_APP_$name=//p" "$tmp/api-env"; done | tr '\n' ' '; }
api_env off yes
assert "a staged GitHub App is not loaded while the agent leg is off" "[ '$(app_of)' = '1 dev-local local-key ' ]"
assert "  and start_api says so" "grep -q 'is not used: the agent leg is off' '$tmp/api-out'"
api_env on yes
assert "the agent leg loads the staged GitHub App" "[ '$(app_of)' = '4242 staged staged-key ' ]"
assert "bex-api is started with no argument, so no credential is one" \
  "[ \"\$(cat '$tmp/api-argv')\" = './$tmp/api/bin/bex-api' ]"
api_env off no
assert "nothing is said when no App is staged" "! grep -q 'is not used' '$tmp/api-out'"

echo "==> what up writes in a new dev-N directory is never committable"
# dev-1 to dev-10 carry a .gitignore of their own; a directory up creates does not.
for f in .kubeconfig .kubeconfig.tmp.a1B2c3 .pids/bex-api.pid logs/bex-api.log bin/bex-api .agent/ssh_host_ed25519_key \
  .rendered-kratos.values.yaml charts/kratos-0.62.1.tgz .github-app-dev.pem override.env; do
  assert "git ignores dev-36/$f" "git check-ignore -q '.pm/w36/dev-36/$f'"
done

echo "==> the agent overlay wires derived ports and removes insecure authz"
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
agent_env_block="$(sed -n '/if agent_enabled; then/,/  else/p' scripts/dev-env.sh)"
assert "OpenFGA uses the per-N forward" \
  "printf '%s' \"\$agent_env_block\" | grep -q 'BEX_OPENFGA_URL=\"http://localhost:\$OPENFGA_PORT\"'"
assert "OpenBao uses the per-N forward" \
  "printf '%s' \"\$agent_env_block\" | grep -q 'BEX_OPENBAO_URL=\"http://localhost:\$OPENBAO_PORT\"'"
assert "agent attach uses the per-N gateway forward" \
  "printf '%s' \"\$agent_env_block\" | grep -q 'BEX_AGENT_SESSION_GATEWAY_URL=\"http://localhost:\$AGENT_ATTACH_PORT\"'"
assert "sandbox exec uses the per-N gateway forward" \
  "printf '%s' \"\$agent_env_block\" | grep -q 'BEX_SANDBOX_EXEC_URL=\"http://localhost:\$SANDBOX_EXEC_PORT/sandbox-exec\"'"
# A stopped turn's disk is kept in the snapshot registry (ADR047 D12, w22/m413).
# Without these every stopped turn on dev-N read "lost: save_failed".
assert "agent mode gives bex-api the snapshot registry on the per-N forward" \
  "printf '%s' \"\$agent_env_block\" | grep -q 'BEX_SANDBOX_SNAPSHOT_REGISTRY_URL=\"http://localhost:\$ZOT_PORT\"'"
assert "agent mode reads the operator-minted registry Secret" \
  "printf '%s' \"\$agent_env_block\" | grep -q 'BEX_SANDBOX_SNAPSHOT_REGISTRY_SECRET=\"bex-registry/bex-sandbox-registry\"'"
assert "the retention time can be shortened for a run" \
  "printf '%s' \"\$agent_env_block\" | grep -q 'BEX_AGENT_INTERRUPT_RETENTION=\"\$DEV_AGENT_INTERRUPT_RETENTION\"'"
# w10/m491: the idle close and a failed turn keep their work too.
assert "the idle grace can be shortened for a run" \
  "printf '%s' \"\$agent_env_block\" | grep -q 'BEX_AGENT_SANDBOX_IDLE_TTL=\"\$DEV_AGENT_SANDBOX_IDLE_TTL\"'"
assert "the turn ceiling can be shortened for a run" \
  "printf '%s' \"\$agent_env_block\" | grep -q 'BEX_AGENT_TURN_TIMEOUT=\"\$DEV_AGENT_TURN_TIMEOUT\"'"
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
agent_up_block="$(sed -n '/^cmd_agent_up()/,/^}/p' scripts/dev-env.sh)"
for flag in registry=zot.bex-registry.svc:5000/snapshots snapshotPushSecret=bex-snapshot-push \
  resumePullSecret=bex-snapshot-pull jobNamespace=opensandbox-snapshot; do
  assert "agent-up sets the controller's snapshot.$flag, as production does" \
    "printf '%s' \"\$agent_up_block\" | grep -q -- '--set controller.snapshot.$flag '"
done
assert "agent-up runs the commit Job on production's pinned committer image" \
  "sed -n '/^agent_image_committer()/,/^}/p' scripts/dev-env.sh | grep -q 'deploy/gitops/base/values/opensandbox-controller.values.yaml' && yq -r .controller.snapshot.imageCommitterImage deploy/gitops/base/values/opensandbox-controller.values.yaml | grep -q '@sha256:'"
assert "agent-up forwards the registry on the port the nodes are told about" \
  "printf '%s' \"\$agent_up_block\" | grep -q 'forward zot zot \"\$ZOT_PORT:5000\" bex-registry' && grep -q \"certs.d/localhost:\\\$ZOT_PORT/hosts.toml\" scripts/dev-env.sh"
assert "the commit Job pushes as the committer the operator mints, never bex-builder" \
  "sed -n '/^agent_snapshot_registry()/,/^}/p' scripts/dev-env.sh | grep -q 'committer-password' && ! sed -n '/^agent_snapshot_registry()/,/^}/p' scripts/dev-env.sh | grep -qE 'bex-builder|bex-registry-push'"
assert "the nodes pull with the read-only registry user, never bex-builder" \
  "sed -n '/^agent_snapshot_registry()/,/^}/p' scripts/dev-env.sh | grep -q 'reader-username' && ! sed -n '/^agent_snapshot_registry()/,/^}/p' scripts/dev-env.sh | grep -q 'Basic \$committer'"
assert "agent-down removes the nodes' registry entry and its forward" \
  "sed -n '/^cmd_agent_down()/,/^}/p' scripts/dev-env.sh | grep -q 'agent_snapshot_registry_off' && sed -n '/^cmd_agent_down()/,/^}/p' scripts/dev-env.sh | grep -q 'openbao zot; do'"
assert "agent mode does not set BEX_ALLOW_INSECURE_AUTHZ" \
  "! printf '%s' \"\$agent_env_block\" | grep -q 'BEX_ALLOW_INSECURE_AUTHZ'"
assert "real GitHub App OAuth credentials are forwarded to bex-api" \
  "grep -q 'BEX_GITHUB_APP_CLIENT_ID=\"\$BEX_GITHUB_APP_CLIENT_ID\"' scripts/dev-env.sh && grep -q 'BEX_GITHUB_APP_CLIENT_SECRET=\"\$BEX_GITHUB_APP_CLIENT_SECRET\"' scripts/dev-env.sh"

echo "==> agent-enabled status covers every live gate"
for needle in "OpenFGA reachable" "OpenBao reachable" "OpenSandbox lifecycle server healthy" \
  "OpenSandbox reverse hop reaches host bex-api" "ssh-gateway ready" "capabilities.enabled=true"; do
  assert "status checks $needle" "grep -q '$needle' scripts/dev-env.sh"
done
assert "reverse-hop bridge uses the derived host IPv4" \
  "grep -q 'upstream = (\"__HOST_DOCKER_IPV4__\", __BEX_CP_PORT__)' scripts/dev-env/agent/host-api.yaml"
assert "reverse-hop bridge is control-plane host-networked" \
  "grep -q 'hostNetwork: true' scripts/dev-env/agent/host-api.yaml"
# The real check through the real bridge: the exec into the cluster becomes a
# local python, and the host's API a file server whose /healthz comes and goes.
eval "$(sed -n '/^agent_reverse_hop_answers()/,/^}/p' scripts/dev-env.sh)"
read -r hop_port up_port < <(python3 -c '
import socket
held = [socket.create_server(("127.0.0.1", 0)) for _ in range(2)]
print(*(s.getsockname()[1] for s in held))')
# shellcheck disable=SC1090,SC2034 # the derived values written above; read by render
(. "$envs/10" && HOST_DOCKER_IPV4=127.0.0.1 BEX_CP_PORT="$up_port" AGENT_HOST_API_PORT="$hop_port" &&
  render scripts/dev-env/agent/host-api.yaml) |
  yq -r 'select(.kind == "ConfigMap") | .data["proxy.py"]' | sed 's/"0\.0\.0\.0"/"127.0.0.1"/' >"$tmp/bridge.py"
mkdir "$tmp/hop"
touch "$tmp/hop/healthz"
python3 -I "$tmp/bridge.py" 2>/dev/null &
bridge_pid=$!
hop_answers() (
  # shellcheck disable=SC2034 # read by agent_reverse_hop_answers
  AGENT_HOST_API_HOST=127.0.0.1 AGENT_HOST_API_PORT="$hop_port"
  # shellcheck disable=SC2329 # called by agent_reverse_hop_answers
  kubectl() {
    while [ "$1" != -- ]; do shift; done
    shift 2
    python3 "$@"
  }
  agent_reverse_hop_answers
)
opens() { python3 -c "import socket; socket.create_connection(('127.0.0.1', $1), 3).close()" 2>/dev/null; }
settles() { local _; for _ in $(seq 1 100); do ! "$@" || return 0; sleep 0.1; done; return 1; }
assert "the bridge accepts a connection while the host's bex-api is down" "settles opens $hop_port"
assert "  and the reverse-hop check fails then" "! hop_answers"
python3 -I -m http.server --bind 127.0.0.1 --directory "$tmp/hop" "$up_port" >/dev/null 2>&1 &
upstream_pid=$!
assert "the reverse-hop check passes once bex-api answers" "settles hop_answers"
rm "$tmp/hop/healthz"
assert "the reverse-hop check fails on an answer that is not 200" "! hop_answers"
kill "$bridge_pid" "$upstream_pid"
wait "$bridge_pid" "$upstream_pid" 2>/dev/null || true
assert "OpenSandbox uses the in-cluster reverse-hop Service" \
  "grep -q '__AGENT_HOST_API_HOST__:__AGENT_HOST_API_PORT__' scripts/dev-env/agent/sandbox-local.toml"
assert "OpenSandbox is handed the tenant-lookup bearer, never the control-plane token" \
  "grep -qF 's|__BEX_SANDBOX_LOOKUP_TOKEN__|\$(agent_sandbox_lookup_token)|g' scripts/dev-env.sh && ! grep -qF 's|__BEX_SANDBOX_LOOKUP_TOKEN__|\$(agent_secret' scripts/dev-env.sh"
assert "ssh-gateway uses the in-cluster reverse-hop Service" \
  "grep -q '__AGENT_HOST_API_HOST__:__AGENT_HOST_API_PORT__' scripts/dev-env/agent/ssh-gateway.yaml"
# w22/m402 t006, w22/141: bex-api is a host process here, so a verb the gateway
# calls at its default (the in-cluster bex-api Service) is never answered; the
# email-verification question failing closed refused every native SSH login.
# Every verb is a path on one base URL, so the rendered manifest sets that one
# to the reverse-hop bridge and no verb's URL of its own.
# shellcheck disable=SC1090 # the derived values written above
(. "$envs/10" && render scripts/dev-env/agent/ssh-gateway.yaml) >"$tmp/ssh-gateway.yaml"
gateway_env='select(.kind == "Deployment") | .spec.template.spec.containers[].env[]'
assert "ssh-gateway reaches every bex-api verb through the host bex-api's bridge" \
  "[ \"\$(yq -N '$gateway_env | select(.name == \"BEX_INTERNAL_API_URL\") | .value' '$tmp/ssh-gateway.yaml')\" = 'http://$(value_of 10 AGENT_HOST_API_HOST):$(value_of 10 AGENT_HOST_API_PORT)' ]"
assert "ssh-gateway sets no bex-api verb's URL of its own" \
  "yq -N '$gateway_env | .name' '$tmp/ssh-gateway.yaml' | grep -qx BEX_SHELL_WS_ADDR && ! yq -N '$gateway_env | .name' '$tmp/ssh-gateway.yaml' | grep -vx BEX_INTERNAL_API_URL | grep -q '_API_URL\$'"
# The egress proxy refuses node addresses and answers 503 while it can read no
# Node list, so without this grant every full-tier request in a dev-N fails.
assert "ssh-gateway may list Nodes for the outbound proxies' node-address floor" \
  "yq -N 'select(.kind == \"ClusterRole\" and .metadata.name == \"bex-ssh-gateway-nodes-read\") | .rules[] | select(.resources[] == \"nodes\") | .verbs[]' scripts/dev-env/agent/ssh-gateway.yaml | grep -qx list && yq -N 'select(.kind == \"ClusterRoleBinding\" and .roleRef.name == \"bex-ssh-gateway-nodes-read\") | .subjects[] | select(.namespace == \"bex-system\") | .name' scripts/dev-env/agent/ssh-gateway.yaml | grep -qx bex-ssh-gateway"
assert "local sandboxes co-locate with the gateway on the control-plane node" \
  "grep -q 'node-role.kubernetes.io/control-plane' scripts/dev-env/agent/batchsandbox-template.local.yaml"
assert "agent-stub refreshes both gateway forwards after its rollout" \
  "sed -n '/cmd_agent_stub()/,/cmd_agent_stub_off()/p' scripts/dev-env.sh | grep -q 'refresh_agent_gateway_forwards'"
assert "agent-stub-off recreates the gateway without strategic-patch residue" \
  "sed -n '/cmd_agent_stub_off()/,/cmd_agent_down()/p' scripts/dev-env.sh | grep -q 'delete deploy bex-ssh-gateway'"
assert "agent-down removes model-stub resources" \
  "sed -n '/cmd_agent_down()/,/entrypoint/p' scripts/dev-env.sh | grep -q 'deploy/model-stub'"
# w22/m403 t011: a turn has to stay running to be queued behind and stopped.
assert "the model stub holds a turn on stub-hold:<seconds> and answers anything else at once" \
  "python3 -B scripts/dev-env/agent/test_model_stub.py"
assert "the live verifier supports the local gateway stream origin" \
  "grep -q 'BEX_VERIFY_STREAM_URL' scripts/agent-session-verify.sh"

echo "==> the shared log shipper and Loki hold production's rights"
while read -r app key; do
  prod="$(yq -o=json -I=0 ".spec.source.helm.values | from_yaml | .$key" "deploy/gitops/base/$app.yaml")"
  dev="$(yq -o=json -I=0 ".$key" "scripts/dev-env/values/$app.values.yaml")"
  assert "$app's $key values are production's" "[ '$prod' != null ] && [ '$prod' = '$dev' ]"
done <<'SETTINGS'
log-shipper rbac
loki sidecar
loki serviceAccount
SETTINGS
# shellcheck disable=SC2329,SC2034 # called, and read, by ensure_observability
(
  eval "$(sed -n '/^ensure_observability()/,/^}/p' scripts/dev-env.sh)"
  TEMPLATES=scripts/dev-env ENVDIR="$tmp" CHARTS_DIR="$tmp/charts" N=10
  render() { :; }
  fetch_pinned_chart() { echo "$2/$1.tgz"; }
  helm() { echo "helm $*"; } >>"$tmp/observability-calls"
  kubectl() { [ "$3" = get ] || echo "kubectl $*"; } >>"$tmp/observability-calls"
  ensure_observability >/dev/null
)
# A shipper without the role tails nothing and says so only in its own log.
assert "up applies production's role for the shipper before it installs its chart" \
  "grep -E '^kubectl apply|^helm upgrade --install log-shipper' '$tmp/observability-calls' | cut -d' ' -f1-4 | paste -sd'|' | grep -qx 'kubectl apply -f deploy/gitops/base/log-shipper-rbac.yaml|helm upgrade --install log-shipper'"

assert "Loki and the shipper install from production's archives" \
  "[ \"\$(grep -cE '^helm upgrade --install (loki $tmp/charts/loki|log-shipper $tmp/charts/alloy)\.tgz -n monitoring' '$tmp/observability-calls')\" = 2 ]"
# Production's chart does not set the node's name, and a shipper that reads it
# empty selects no pod: it runs, and ships nothing.
# shellcheck disable=SC2034 # read by the assertions below
shipper_reads="$(grep -oE 'sys\.env\("[A-Z0-9_]+"\)' scripts/dev-env/values/log-shipper.values.yaml | cut -d'"' -f2 | sort -u)"
# shellcheck disable=SC2034
shipper_sets="$(yq '.alloy.extraEnv[].name' scripts/dev-env/values/log-shipper.values.yaml | sort -u)"
assert "the shipper's values set every variable its config reads" \
  "[ -n \"\$shipper_reads\" ] && [ -z \"\$(comm -23 <(echo \"\$shipper_reads\") <(echo \"\$shipper_sets\"))\" ]"

echo "==> Prometheus feeds the disk-usage sweeper (w2/m255 t009)"
prom_tmpl="scripts/dev-env/prometheus/prometheus.yaml"
assert "up installs Prometheus after Loki" \
  "sed -n '/^cmd_up()/,/^}/p' scripts/dev-env.sh | grep -A1 '^  ensure_observability$' | grep -q '^  ensure_prometheus$'"
assert "up forwards the shared prometheus-server to the per-N port" \
  "grep -q 'forward prometheus prometheus-server \"\$PROM_PORT:80\" monitoring' scripts/dev-env.sh"
assert "bex-api gets BEX_PROM_URL on the per-N forward" \
  "sed -n '/^start_api()/,/^}/p' scripts/dev-env.sh | grep -q 'BEX_PROM_URL=\"http://localhost:\$PROM_PORT\"'"
assert "BEX_PROM_URL follows the observability switch" \
  "sed -n '/^start_api()/,/^}/p' scripts/dev-env.sh | grep -B4 'BEX_PROM_URL=' | grep -q 'DEV_ENV_OBSERVABILITY'"
assert "bex-api takes the shared operator's BEX_IMAGE_PLATFORM (w1/m673)" \
  "sed -n '/^start_api()/,/^}/p' scripts/dev-env.sh | grep -q 'env\[?(@.name==\"BEX_IMAGE_PLATFORM\")\]' && sed -n '/^start_api()/,/^}/p' scripts/dev-env.sh | grep -q 'BEX_IMAGE_PLATFORM=\"\$image_platform\"'"
for needle in "Prometheus ready" "kubelet_volume_stats_used_bytes reports"; do
  assert "status checks $needle" "sed -n '/^cmd_status()/,/^}/p' scripts/dev-env.sh | grep -q '$needle'"
done
assert "the kubelet job is production's apiserver-proxy scrape" \
  "grep -q 'replacement: /api/v1/nodes/\${1}/proxy/metrics' $prom_tmpl && grep -q 'replacement: /api/v1/nodes/\${1}/proxy/metrics' deploy/gitops/base/prometheus.yaml"
prom_tag="$(sed -n 's|^ *image: quay.io/prometheus/prometheus:||p' "$prom_tmpl")"
assert "Prometheus runs production's reviewed server image" \
  "[ -n '$prom_tag' ] && grep -qF 'tag: $prom_tag' deploy/gitops/base/prometheus.yaml"
assert "the shared Prometheus template carries no per-N value" \
  "! grep -Eq '__(N|DEV_NS|DEV_AUTH_NS|[A-Z_]*_PORT)__' $prom_tmpl"
assert "the Service keeps production's prometheus-server name" \
  "grep -q 'name: prometheus-server # production' $prom_tmpl"
# w4/m713: the Postgres storage capacity meter reads volume claims' requests
# from production's kube-state-metrics job; without it every dev-N Postgres
# hour reads unavailable.
assert "kube-state-metrics is scraped under production's job and target" \
  "grep -A3 -- '- job_name: kube-state-metrics' $prom_tmpl | grep -q 'prometheus-kube-state-metrics.monitoring.svc:8080' && grep -A4 -- '- job_name: kube-state-metrics' deploy/gitops/base/prometheus.yaml | grep -q 'prometheus-kube-state-metrics.monitoring.svc:8080'"
assert "kube-state-metrics exports volume claims" \
  "grep -q -- '--resources=persistentvolumeclaims' $prom_tmpl"
assert "up waits for kube-state-metrics" \
  "sed -n '/^ensure_prometheus()/,/^}/p' scripts/dev-env.sh | grep -q 'rollout status deploy/kube-state-metrics'"
# The local-path stand-in for the kubelet series: the exact series and labels
# NewPrometheusDiskUsageSource queries, one per claim directory, in bytes.
vu_root="$(mktemp -d)"
mkdir -p "$vu_root/pvc-1111_dev-2_srv-abc-disk" "$vu_root/pvc-2222_dev-2-auth_bex-db-1" "$vu_root/not-a-claim"
dd if=/dev/zero of="$vu_root/pvc-1111_dev-2_srv-abc-disk/fill" bs=1024 count=2048 2>/dev/null
vu_out="$(sh scripts/dev-env/prometheus/volume-usage.sh once "$vu_root")"
vu_used="$(printf '%s\n' "$vu_out" | sed -n 's/^kubelet_volume_stats_used_bytes{namespace="dev-2",persistentvolumeclaim="srv-abc-disk"} //p')"
assert "volume usage names the namespace and claim from the directory, in bytes (2 MiB written)" \
  "[ '${vu_used:-0}' -ge 2097152 ]"
assert "a hyphenated namespace splits cleanly" \
  "printf '%s' '$vu_out' | grep -q '{namespace=\"dev-2-auth\",persistentvolumeclaim=\"bex-db-1\"}'"
assert "a non-claim directory is ignored" "! printf '%s' '$vu_out' | grep -q 'not-a-claim'"
assert "an empty root still yields a valid exposition" \
  "sh scripts/dev-env/prometheus/volume-usage.sh once '$vu_root/absent' | grep -q '^# TYPE kubelet_volume_stats_used_bytes gauge$'"
rm -rf "$vu_root"

echo "==> the identity every prune is scoped by is per-N"
for ((n = 1; n <= max_n; n++)); do
  assert "dev-$n's BEX_CP_IDENTITY is dev-$n" "[ \"$(value_of "$n" BEX_CP_IDENTITY)\" = 'dev-$n' ]"
done

echo "==> the checked-in ports.env records agree with the derivation"
# ports.env is generated from the same derivation; a drift between the two is
# how the values files ended up documenting ports nothing listened on.
for ((n = 1; n <= max_n; n++)); do
  f=".pm/w$n/dev-$n/ports.env"
  # A renamed workstream keeps its number as the prefix (w8 -> w8-routine).
  for g in .pm/w"$n"-*/dev-"$n"/ports.env; do
    if [ ! -f "$f" ] && [ -f "$g" ]; then f="$g"; fi
  done
  [ -f "$f" ] || continue
  mismatch=0
  while IFS='=' read -r key want; do
    case "$key" in
    '' | \#*) continue ;;
    esac
    got="$(value_of "$n" "$key")"
    [ -z "$got" ] && continue # a key the derivation does not own
    [ "$got" = "$want" ] || {
      echo "      $f: $key=$want but dev-env.sh derives $got" >&2
      mismatch=1
    }
  done <"$f"
  assert "$f matches the derivation" "[ '$mismatch' -eq 0 ]"
done

echo "==> a renamed workstream keeps its dev-N directory (w8 -> w8-routine)"
for ((n = 1; n <= max_n; n++)); do
  for d in .pm/w"$n"/dev-"$n" .pm/w"$n"-*/dev-"$n"; do
    if [ -d "$d" ]; then
      assert "dev-$n's ENVDIR is $d" "[ \"$(value_of "$n" ENVDIR)\" = '$d' ]"
      break
    fi
  done
done

echo "==> invalid N fails loudly with no side effect"
for bad in "" 0 $((max_n + 1)) 100 036 -1 abc 1.5 "2; rm -rf /"; do
  set +e
  out="$(devenv "$bad" env 2>&1)"
  rc=$?
  set -e
  label="${bad:-<empty>}"
  assert "N='$label' is rejected" "[ $rc -ne 0 ]"
  assert "N='$label' prints an actionable error" "printf '%s' \"\$out\" | grep -q 'error: N must be'"
done

assert "the usage names the range that is accepted" \
  "devenv --help | grep -q 'workstream number 1-$max_n '"

# A throwaway copy of the harness for the subcommands that delete, never this
# checkout's own dev-N: that one is often a live stack.
fake_repo="$tmp/repo"
mkdir -p "$fake_repo/scripts/ops/lib" "$fake_repo/bin"
cp -R scripts/dev-env.sh scripts/lib "$fake_repo/scripts/"
cp scripts/ops/lib/curl-auth.sh "$fake_repo/scripts/ops/lib/"
fake_devenv() { PATH="$fake_repo/bin:$PATH" FAKE="$fake_repo" bash "$fake_repo/scripts/dev-env.sh" "$@"; }

echo "==> down takes its own stack's namespaces and no other's"
# The shared cluster's workspaces, one "<namespace> <stack that labelled it>" a
# line. Each delete is noted in calls.
cat >"$fake_repo/bin/kubectl" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
args="$*"
case "$args" in
  "get namespaces -o name -l app.kubernetes.io/managed-by=bex-controlplane,app.bex.co/control-plane="*)
    [ ! -f "$FAKE/unreachable" ] || { echo "connection refused" >&2; exit 1; }
    awk -v stack="${args##*=}" '$2 == stack {print "namespace/" $1}' "$FAKE/namespaces" ;;
  "get crd "*) printf 'apps.app.bex.co,databases.app.bex.co,' ;;
  "-n "*" delete apps.app.bex.co,databases.app.bex.co --all "*)
    echo "resources $2" >>"$FAKE/calls"
    [ "$2" != "$(cat "$FAKE/stuck" 2>/dev/null)" ] || { echo "timed out waiting for the condition on apps/web" >&2; exit 1; } ;;
  "delete namespace "*)
    echo "namespace $3" >>"$FAKE/calls" ;;
  *) echo "unexpected: kubectl $*" >&2; exit 64 ;;
esac
FAKE
printf '#!/bin/sh\nexit 0\n' >"$fake_repo/bin/helm"
chmod +x "$fake_repo/bin/kubectl" "$fake_repo/bin/helm"
fake_stack() { # N  -> a stack that is up, on a cluster it shares with others
  mkdir -p "$fake_repo/.pm/w$1/dev-$1/.pids"
  : >"$fake_repo/.pm/w$1/dev-$1/.kubeconfig"
  rm -f "$fake_repo"/{calls,stuck,unreachable}
  : >"$fake_repo/calls"
  for other in 1 2 3 6 7 10 36; do
    printf 'tea-%s dev-%s\ntea-%s-sandbox dev-%s\n' "$other" "$other" "$other" "$other"
  done >"$fake_repo/namespaces"
  echo "tea-unlabelled" >>"$fake_repo/namespaces"
}
deleted() { sed -n 's/^namespace //p' "$fake_repo/calls" | sort | tr '\n' ' '; }
for n in 2 7 36; do
  fake_stack "$n"
  # shellcheck disable=SC2034 # read inside the eval'd assert conditions below
  plan="$(fake_devenv "$n" down --dry-run)"
  assert "dev-$n down names its own namespaces" "printf '%s' \"\$plan\" | grep -q 'would delete namespaces: dev-$n-auth dev-$n$'"
  # Nothing shared, and no other workstream's namespace, may appear anywhere in
  # the plan — this is the cross-N leakage guard.
  assert "dev-$n down names its two workspace namespaces and no other's" \
    "[ \"\$(grep -oE 'tea-.*' <<<\"\$plan\" | tr '\n' ' ')\" = 'tea-$n tea-$n-sandbox ' ]"
  for other in 1 3 5 6 9 10; do
    assert "dev-$n down does not mention dev-$other" "! printf '%s' \"\$plan\" | grep -qE '(^| )dev-$other( |-auth|$)'"
  done
  # The shared cluster's own `auth` namespace, as a bare word — dev-N-auth must
  # not trip this, which is why the boundary is explicit.
  assert "dev-$n down does not mention the shared auth namespace" "! printf '%s' \"\$plan\" | grep -qE '(^| )auth( |$)'"
  assert "dev-$n down does not mention bex-system" "! printf '%s' \"\$plan\" | grep -q 'bex-system'"
  assert "dev-$n down --dry-run deletes nothing" "[ ! -s '$fake_repo/calls' ]"

  sleep 60 &
  api=$!
  echo "$api" >"$fake_repo/.pm/w$n/dev-$n/.pids/bex-api.pid"
  fake_devenv "$n" down >/dev/null
  assert "dev-$n down stops its bex-api" "! kill -0 $api 2>/dev/null"
  assert "dev-$n down deletes its own namespaces and its workspaces'" \
    "[ \"\$(deleted)\" = 'dev-$n dev-$n-auth tea-$n tea-$n-sandbox ' ]"
  for ns in "dev-$n" "tea-$n" "tea-$n-sandbox"; do
    assert "$ns goes after the resources in it" \
      "[ \"\$(grep -E ' $ns\$' '$fake_repo/calls' | tr '\n' ' ')\" = 'resources $ns namespace $ns ' ]"
  done
done

fake_stack 7
echo tea-7 >"$fake_repo/stuck"
rc=0
out="$(fake_devenv 7 down 2>&1)" || rc=$?
assert "a namespace whose resources are stuck stays, and only that one" \
  "[ $rc -eq 1 ] && [ \"\$(deleted)\" = 'dev-7 dev-7-auth tea-7-sandbox ' ]"
assert "the failure names the resource and the next step" \
  "[[ \$out == *'apps/web'*\"run 'bash scripts/dev-env.sh 7 down' again\"* ]]"
fake_stack 7
: >"$fake_repo/unreachable"
for arg in "" --dry-run; do
  rc=0
  # shellcheck disable=SC2086 # no argument when empty
  out="$(fake_devenv 7 down $arg 2>&1)" || rc=$?
  assert "down $arg fails when the workspaces cannot be listed, and deletes nothing" \
    "[ $rc -ne 0 ] && [[ \$out == *'connection refused'* ]] && [ ! -s '$fake_repo/calls' ]"
done
rm "$fake_repo/.pm/w7/dev-7/.kubeconfig" "$fake_repo/unreachable"
out="$(fake_devenv 7 down)"
assert "a stack that never came up has nothing to delete" \
  "[[ \$out == *'nothing to delete in-cluster'* ]] && [ ! -s '$fake_repo/calls' ]"

echo "==> clean refuses while the environment is up"
# Stand in for a live environment: a pid file pointing at a real running process
# (this shell).
fake_env="$fake_repo/.pm/w10/dev-10"
mkdir -p "$fake_env/.pids"
echo $$ >"$fake_env/.pids/test-fixture.pid"
set +e
out="$(fake_devenv 10 clean 2>&1)"
rc=$?
set -e
assert "clean refuses while a pid is alive" "[ $rc -ne 0 ]"
assert "clean explains how to proceed" "printf '%s' \"\$out\" | grep -q 'down'"
rm -f "$fake_env/.pids/test-fixture.pid"

echo "==> clean runs when the environment is down"
mkdir -p "$fake_env/logs" "$fake_env/bin"
: >"$fake_env/logs/probe.log"
fake_devenv 10 clean >/dev/null
assert "clean removed logs/" "[ ! -d '$fake_env/logs' ]"
assert "clean removed bin/" "[ ! -d '$fake_env/bin' ]"

echo "==> up truncates rather than appends its logs"
# The 3.9 GB that motivated t004 was accumulated port-forward logs; the fix is a
# truncate on up, so assert the script actually contains it rather than trusting
# a comment.
assert "up truncates bex-api.log" "grep -q ': >\"\$ENVDIR/logs/bex-api.log\"' scripts/dev-env.sh"
assert "up clears stale port-forward logs" "grep -q 'rm -f \"\$ENVDIR\"/logs/pf-\*.log' scripts/dev-env.sh"

echo "==> the override hook cannot break cross-N isolation"
override="$fake_env/override.env"
printf 'DEV_NS=dev-1\n' >"$override"
set +e
# shellcheck disable=SC2034 # read inside the eval'd assert conditions below
out="$(fake_devenv 10 env 2>&1)"
rc=$?
set -e
assert "an override that renames the namespace is refused" "[ $rc -ne 0 ]"
assert "the refusal names the reason" "printf '%s' \"\$out\" | grep -q 'not overridable'"
printf 'DEV_ENV_OBSERVABILITY=0\n' >"$override"
assert "a benign override is accepted" "fake_devenv 10 env >/dev/null"

echo "==> --help and surplus arguments run nothing (w1/312)"
# The real entrypoint over stubbed subcommands: each prints its name and
# arguments. Without the stubs these cases would act on the live cluster, so a
# copy that did not take them ends the test here.
args_stubs="$tmp/args-stubs.sh"
cat >"$args_stubs" <<'STUBS'
for fn in $(compgen -A function cmd_) print_env; do
  eval "$fn() { echo \"ran $fn [\$*]\"; }"
done
STUBS
args_script="$fake_repo/scripts/dev-env-args.sh"
sed "/^# --- entrypoint -/r $args_stubs" scripts/dev-env.sh >"$args_script"
if ! grep -q '^for fn in .*compgen -A function cmd_' "$args_script"; then
  echo "FAIL: scripts/dev-env.sh has no entrypoint marker to put the stubs at" >&2
  exit 1
fi
# shellcheck disable=SC2034 # args_* are read inside the eval'd assert conditions
args_run() { # args...  -> args_out (stdout), args_err, args_rc
  args_rc=0
  args_out="$(bash "$args_script" "$@" 2>"$tmp/args.err")" || args_rc=$?
  args_err="$(cat "$tmp/args.err")"
}
assert_ran() { # expected args...
  # shellcheck disable=SC2034 # read inside the eval'd assert condition below
  local want="ran $1"
  shift
  args_run "$@"
  assert "'$*' runs its subcommand" "[ $args_rc -eq 0 ] && [ \"\$args_out\" = \"\$want\" ]"
}
assert_help() { # args...
  args_run "$@"
  assert "'$*' prints the usage and runs nothing" \
    "[ $args_rc -eq 0 ] && [[ \$args_out == 'usage: '* && \$args_out != *'ran '* ]]"
}
assert_refused() { # args...
  args_run "$@"
  assert "'$*' is refused and runs nothing" \
    "[ $args_rc -eq 2 ] && [ -z \"\$args_out\" ] && [[ \$args_err == *'error: unexpected argument '* ]]"
}
# Read from the dispatch, so a new subcommand is covered without a change here.
subcommands="$(awk '/^# --- entrypoint -/ {on=1} on && /^[a-z-]+\) (cmd_|print_env)/ {sub(/\).*/, ""); print}' scripts/dev-env.sh)"
assert "the dispatch's 12 or more subcommands were found" "[ $(wc -w <<<"$subcommands") -ge 12 ]"
for sub in $subcommands; do
  fn="cmd_${sub//-/_}"
  [ "$sub" != env ] || fn=print_env
  assert_ran "$fn []" 10 "$sub"
  assert_help 10 "$sub" --help
  assert_help 10 "$sub" -h
  assert_refused 10 "$sub" --dry-rnu
  assert_refused 10 "$sub" tea-abc surplus
  assert_ran "$fn []" 10 "$sub" "#" what the README says about --help
done
assert_ran "cmd_down [--dry-run]" 10 down --dry-run
assert_ran "cmd_agent_netpol [tea-abc]" 10 agent-netpol tea-abc
assert_ran "cmd_agent_openrouter [tea-abc]" 10 agent-openrouter tea-abc
assert_refused 10 down --dry-run surplus
assert_ran "cmd_down [--dry-run]" 10 down --dry-run "#" only print
assert_refused 10 down --dry-rnu "#" only print
assert_refused 10 status "#1"
assert_refused 10 down ""
assert_help --help
assert_help 10 --help

echo "==> agent image identity helpers (w1/m137)"
bash scripts/dev-env-images.test.sh
# Source the helpers without running the entrypoint: everything from the
# AGENT_NODE_IMAGES inventory through agent_reconcile_node_images, stopping
# before image_stale / agent_build_images.
eval "$(awk '
  /^AGENT_NODE_IMAGES=\(/ {keep=1}
  keep {print}
  /^agent_reconcile_node_images\(\)/ {in_fn=1}
  in_fn && /^}$/ {exit}
' scripts/dev-env.sh)"

assert "all four agent images are inventoried" \
  "[ \${#AGENT_NODE_IMAGES[@]} -eq 4 ]"
assert "inventory includes bex-lego:dev" \
  "printf '%s\n' \"\${AGENT_NODE_IMAGES[@]}\" | grep -qx 'bex-lego:dev'"
assert "inventory includes bex-agent-sandbox:dev" \
  "printf '%s\n' \"\${AGENT_NODE_IMAGES[@]}\" | grep -qx 'bex-agent-sandbox:dev'"
assert "inventory includes opensandbox-server:0.2.2-local" \
  "printf '%s\n' \"\${AGENT_NODE_IMAGES[@]}\" | grep -qx 'opensandbox-server:0.2.2-local'"
assert "inventory includes opensandbox-controller:v0.2.0-bex" \
  "printf '%s\n' \"\${AGENT_NODE_IMAGES[@]}\" | grep -qx 'opensandbox-controller:v0.2.0-bex'"
assert "agent-up calls identity reconciliation" \
  "grep -q 'agent_reconcile_node_images' scripts/dev-env.sh"
assert "agent-up no longer keys reloads on AGENT_RELOAD_IMAGES" \
  "! grep -q 'AGENT_RELOAD_IMAGES' scripts/dev-env.sh"
assert "node identity uses crictl status.id, not ctr manifest digest" \
  "grep -q 'crictl inspecti' scripts/dev-env.sh && grep -q 'status.id' scripts/dev-env.sh"

# Pure decision coverage — the interrupted-import bug is "tag present ⇒ skip".
assert "missing observed identity needs import" \
  "agent_image_import_needed 'sha256:aaa' ''"
assert "mismatched observed identity needs import" \
  "agent_image_import_needed 'sha256:aaa' 'sha256:bbb'"
assert "matching observed identity skips import" \
  "! agent_image_import_needed 'sha256:aaa' 'sha256:aaa'"

set +e
agent_local_image_identity "bex-m137-definitely-absent:test" >/dev/null 2>&1
missing_rc=$?
set -e
assert "local inspect distinguishes missing (exit 2)" "[ '$missing_rc' -eq 2 ]"

echo "==> interrupted import converges on CAPD nodes (w1/m137)"
# Stateful Docker/containerd fixture against the live mock nodes. Skips cleanly
# when the cluster is down so CI without CAPD still runs the decision tests.
PROBE_IMG="bex-m137-probe:dev"
PROBE_REF="docker.io/library/$PROBE_IMG"
drill_nodes=()
while IFS= read -r n; do
  [ -n "$n" ] && drill_nodes+=("$n")
done < <(docker ps --filter label=io.x-k8s.kind.cluster=bex \
  --filter label=io.x-k8s.kind.role=worker --format '{{.Names}}' 2>/dev/null)
# Include the control-plane — agent-up loads onto every kubectl node.
cp_node="$(docker ps --filter label=io.x-k8s.kind.cluster=bex \
  --filter label=io.x-k8s.kind.role=control-plane --format '{{.Names}}' 2>/dev/null | head -1 || true)"
[ -n "$cp_node" ] && drill_nodes+=("$cp_node")

if [ "${#drill_nodes[@]}" -lt 2 ]; then
  echo "    skip: need ≥2 bex CAPD nodes for the interrupted-import fixture"
else
  # Two disposable nodes are enough to prove partial-import recovery; keep the
  # fixture bounded — each ctr import is multi-second on CAPD.
  drill_nodes=("${drill_nodes[0]}" "${drill_nodes[1]}")
  cleanup_probe() {
    local n
    for n in "${drill_nodes[@]}"; do
      docker exec "$n" ctr -n k8s.io images rm "$PROBE_REF" >/dev/null 2>&1 || true
    done
    docker rmi "$PROBE_IMG" >/dev/null 2>&1 || true
  }
  cleanup_probe

  docker build -q -t "$PROBE_IMG" - <<'EOF' >/dev/null
FROM alpine:3.20
RUN echo m137-v1 > /m137-probe.txt
EOF
  old_id="$(agent_local_image_identity "$PROBE_IMG")"
  # Seed both nodes with v1 (the "previous successful agent-up").
  for n in "${drill_nodes[@]}"; do
    agent_import_image_to_node "$PROBE_IMG" "$n" "$old_id" >/dev/null
  done

  docker build -q -t "$PROBE_IMG" - <<'EOF' >/dev/null
FROM alpine:3.20
RUN echo m137-v2 > /m137-probe.txt
EOF
  new_id="$(agent_local_image_identity "$PROBE_IMG")"
  assert "rebuild under the same tag minted a new identity" "[ '$old_id' != '$new_id' ]"

  # Partial import: only the first node receives v2 (interrupted agent-up).
  first="${drill_nodes[0]}"
  agent_import_image_to_node "$PROBE_IMG" "$first" "$new_id" >/dev/null
  stale="${drill_nodes[1]}"
  stale_id="$(agent_node_image_identity "$stale" "$PROBE_IMG")"
  assert "interrupted update left a node on the old identity" "[ '$stale_id' = '$old_id' ]"

  # Pre-fix regression: tag-presence skip would treat the stale node as done.
  set +e
  # grep reads the whole listing (no -q): an early exit would fail ctr on the
  # closed pipe, and pipefail would report a present tag as absent.
  docker exec "$stale" ctr -n k8s.io images ls -q 2>/dev/null | grep -x "$PROBE_REF" >/dev/null
  old_skip_rc=$?
  set -e
  assert "pre-fix tag-presence check would skip the stale node" "[ '$old_skip_rc' -eq 0 ]"
  assert "identity reconcile still requires import on the stale node" \
    "agent_image_import_needed '$new_id' '$stale_id'"

  # Retry without AGENT_REBUILD / source edits: reconcile every node to new_id.
  for n in "${drill_nodes[@]}"; do
    observed="$(agent_node_image_identity "$n" "$PROBE_IMG" 2>/dev/null || true)"
    if agent_image_import_needed "$new_id" "$observed"; then
      agent_import_image_to_node "$PROBE_IMG" "$n" "$new_id" >/dev/null
    fi
  done
  for n in "${drill_nodes[@]}"; do
    got="$(agent_node_image_identity "$n" "$PROBE_IMG")"
    assert "$n converged to the intended identity" "[ '$got' = '$new_id' ]"
  done

  # Matching identity skips reimport (no churn).
  before_skip="$(agent_node_image_identity "$first" "$PROBE_IMG")"
  assert "matching identity skips reimport" \
    "! agent_image_import_needed '$new_id' '$before_skip'"

  # Post-import mismatch must fail closed (false-success guard).
  set +e
  agent_import_image_to_node "$PROBE_IMG" "$first" "sha256:deadbeef" >/dev/null 2>"$tmp/mismatch.err"
  mismatch_rc=$?
  set -e
  assert "post-import identity mismatch fails" "[ '$mismatch_rc' -ne 0 ]"
  assert "mismatch diagnostic names the image" "grep -q '$PROBE_IMG' '$tmp/mismatch.err'"
  assert "mismatch diagnostic names the node" "grep -q '$first' '$tmp/mismatch.err'"

  cleanup_probe
fi

echo "==> image staleness is keyed on this checkout's source, not build time (w3/m79)"
eval "$(awk '/^source_fingerprint\(\)/,/^}$/' scripts/dev-env.sh)"
eval "$(awk '/^image_stale\(\)/,/^}$/' scripts/dev-env.sh)"
fp_repo="$tmp/fp-repo"
mkdir -p "$fp_repo/src" && (
  cd "$fp_repo" && git init -q && printf 'a\n' >src/a.txt && git add . &&
    git -c user.name=t -c user.email=t@t commit -qm init
)
fp0=$(cd "$fp_repo" && source_fingerprint src)
printf 'b\n' >"$fp_repo/src/a.txt"
fp1=$(cd "$fp_repo" && source_fingerprint src)
printf 'new\n' >"$fp_repo/src/new.txt"
fp2=$(cd "$fp_repo" && source_fingerprint src)
assert "an uncommitted edit changes the fingerprint" "[ '$fp0' != '$fp1' ]"
assert "an untracked file changes the fingerprint" "[ '$fp1' != '$fp2' ]"
# A fake docker answers the image's label; a newer build of OLDER source must
# be stale even though its timestamp is newer than every source file.
docker() { [ -n "${FAKE_LABEL+x}" ] || return 1; printf '%s\n' "$FAKE_LABEL"; }
assert "a missing image is stale" "(cd '$fp_repo' && unset FAKE_LABEL; image_stale img src)"
assert "an image built from other source is stale" "(cd '$fp_repo' && FAKE_LABEL='$fp0' image_stale img src)"
assert "an image built from this source is fresh" "! (cd '$fp_repo' && FAKE_LABEL='$fp2' image_stale img src)"
assert "AGENT_REBUILD=1 forces a rebuild" "(cd '$fp_repo' && FAKE_LABEL='$fp2' AGENT_REBUILD=1 image_stale img src)"
unset -f docker

echo "==> a fresh cluster's missing edge/operator fail up early (w2/m289 t001/t002)"
eval "$(awk '/^require_shared_platform\(\)/,/^}$/' scripts/dev-env.sh)"
# The fake kubectl answers from SHARED_HAVE: which of traefik/crd/operator exist.
kubectl() {
  case "$*" in
  "get crd middlewares.traefik.io ingressroutes.traefik.io") [[ $SHARED_HAVE == *traefik* ]] ;;
  "get crd apps.app.bex.co") [[ $SHARED_HAVE == *crd* ]] ;;
  "-n bex-system get deploy bex-controller-manager") [[ $SHARED_HAVE == *operator* ]] ;;
  *) return 1 ;;
  esac
}
platform_out() { (SHARED_HAVE="$1" require_shared_platform) 2>&1 && echo "rc=0" || echo "rc=$?"; }
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
no_traefik="$(platform_out "crd operator")"
assert "no Traefik CRDs stops up" "printf '%s' \"\$no_traefik\" | grep -q 'rc=1'"
assert "the Traefik refusal names mock-cluster.sh" \
  "printf '%s' \"\$no_traefik\" | grep -q \"Run 'bash scripts/mock-cluster.sh'\""
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
no_operator="$(platform_out "traefik crd")"
assert "no operator Deployment stops up" "printf '%s' \"\$no_operator\" | grep -q 'rc=1'"
assert "the operator refusal names mock-cluster.sh operator" \
  "printf '%s' \"\$no_operator\" | grep -q \"Run 'bash scripts/mock-cluster.sh operator'\""
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
no_crd="$(platform_out "traefik operator")"
assert "no App CRD stops up" "printf '%s' \"\$no_crd\" | grep -q 'rc=1'"
assert "a complete shared platform passes" "[ \"\$(platform_out 'traefik crd operator')\" = 'rc=0' ]"
unset -f kubectl platform_out
assert "cmd_up checks the shared platform right after refreshing its kubeconfig" \
  "awk '/^cmd_up\\(\\)/,/^}\$/' scripts/dev-env.sh | grep -A1 '^  refresh_kubeconfig\$' | grep -q '^  require_shared_platform\$'"

assert "up waits for every CNPG Cluster to be Ready before installing Kratos/Hydra" \
  "awk '/^cmd_up\\(\\)/,/^}\$/' scripts/dev-env.sh | awk '/cluster.postgresql.cnpg.io\\/\\\$cluster\" --for=condition=Ready/{w=NR} /helm upgrade --install kratos/{h=NR} END{exit !(w && h && w<h)}'"

echo "==> dev-N never depends on the global kube context (w2/m289 t003)"
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
dev_code="$(sed -e 's/^[[:space:]]*#.*//' scripts/dev-env.sh)"
assert "dev-env never switches or edits a kube context" \
  "! printf '%s\n' \"\$dev_code\" | grep -qE 'kubectl[^|;]*config (use-context|set-context|unset)'"
assert "every kubectl in up/down/status uses the private per-N kubeconfig" \
  "[ \"\$(grep -c 'export KUBECONFIG=\"\$PWD/\$KUBECONFIG_FILE\"' scripts/dev-env.sh)\" -ge 4 ]"

echo "==> helm runs with isolated registry credentials (w2/m289 t004)"
assert "dev-env sources the helm isolation" "grep -q '^\. scripts/lib/helm-isolated.sh\$' scripts/dev-env.sh"
helm_tmp="$(mktemp -d)"
cat >"$helm_tmp/helm" <<'FAKE'
#!/usr/bin/env bash
printf '%s\n%s\n' "${HELM_REGISTRY_CONFIG:-}" "${DOCKER_CONFIG:-}"
FAKE
chmod +x "$helm_tmp/helm"
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
helm_seen="$(PATH="$helm_tmp:$PATH" BEX_HELM_ISOLATED_DIR="$helm_tmp/reg" bash -c '. scripts/lib/helm-isolated.sh; helm repo list')"
assert "helm sees the private registry config" \
  "[ \"\$(sed -n 1p <<<\"\$helm_seen\")\" = '$helm_tmp/reg/config.json' ]"
assert "helm's Docker-config fallback is the same private dir" \
  "[ \"\$(sed -n 2p <<<\"\$helm_seen\")\" = '$helm_tmp/reg' ]"
assert "the private config names no credential store" \
  "! grep -qE 'credsStore|credHelpers' '$helm_tmp/reg/config.json'"
assert "the private config holds a placeholder auths entry (no native-store detection)" \
  "grep -q '\"auths\":{\"bex-anonymous.invalid\":{}}' '$helm_tmp/reg/config.json'"
rm -rf "$helm_tmp"

echo "==> CNPG Clusters apply waits out a not-yet-serving webhook (w2/m289)"
eval "$(awk '/^apply_retrying_webhook\(\)/,/^}$/' scripts/dev-env.sh)"
wh_tmp=$(mktemp -d)
# Each stub reads the manifest to its end, as kubectl does: one that returns first
# can leave the writer a closed pipe, which fails the pipeline under pipefail.
kubectl() { cat >/dev/null; echo x >>"$wh_tmp/calls"; [ "$(wc -l <"$wh_tmp/calls")" -ge 3 ] && return 0; echo 'Internal error occurred: failed calling webhook "mcluster.cnpg.io"'; return 1; }
sleep() { :; }
rc=0; echo 'kind: Cluster' | apply_retrying_webhook >/dev/null || rc=$?
assert "a not-yet-serving webhook is retried until the apply lands" "[ '$rc:$(wc -l <"$wh_tmp/calls" | tr -d ' ')' = '0:3' ]"
: >"$wh_tmp/calls"
kubectl() { cat >/dev/null; echo x >>"$wh_tmp/calls"; echo 'error: the server could not find the requested resource'; return 1; }
rc=0; echo 'kind: Cluster' | apply_retrying_webhook >/dev/null 2>&1 || rc=$?
assert "any other apply error fails at once" "[ '$rc:$(wc -l <"$wh_tmp/calls" | tr -d ' ')' = '1:1' ]"
unset -f kubectl sleep
rm -rf "$wh_tmp"

echo "==> CNPG fallback installs production's lock-pinned chart (w2/m295 t003)"
assert "dev-env sources the shared chart pins" "grep -q '^\. scripts/lib/helm-pinned.sh\$' scripts/dev-env.sh"
assert "no version-label CNPG install remains" "! grep -qE 'cnpg/cloudnative-pg|--version 0\.26' scripts/dev-env.sh"
# Unless BEX_DATASTORE_STORAGE_CLASS names another (production's LUKS class),
# the operator puts tenant Postgres and Key Value volumes on hcloud-volumes;
# dev-N aliases it onto local-path, right after CNPG, or every datastore PVC
# stays Pending.
assert "up aliases hcloud-volumes right after ensuring CNPG" \
  "sed -n '/^cmd_up()/,/^}/p' scripts/dev-env.sh | grep -A1 '^  ensure_cnpg\$' | grep -q '^  ensure_tenant_storage_class\$'"
assert "the alias is the class the operator puts Postgres and Key Value volumes on" \
  "sc=\$(yq '.metadata.name' scripts/dev-env/hcloud-volumes-storageclass.yaml) && grep -q \"defaultDatastoreStorageClass = \\\"\$sc\\\"\" lego/operator/internal/controller/volume_key.go"
assert "the alias provisions through local-path" \
  "[ \"\$(yq '.provisioner' scripts/dev-env/hcloud-volumes-storageclass.yaml)\" = rancher.io/local-path ]"
assert "ensure_cnpg installs through install_pinned_cnpg" \
  "awk '/^ensure_cnpg\\(\\)/,/^}\$/' scripts/dev-env.sh | grep -q '^    install_pinned_cnpg\$'"
cn_tmp=$(mktemp -d)
# shellcheck source=lib/helm-pinned.sh
. scripts/lib/helm-pinned.sh
CHARTS_DIR="$cn_tmp/charts"
eval "$(awk '/^install_pinned_cnpg\(\)/,/^}$/' scripts/dev-env.sh)"
helm() {
  echo "helm $*" >>"$cn_tmp/calls"
  if [ "$1" = pull ]; then
    local dest="" ver=""
    while [ $# -gt 0 ]; do
      case $1 in --destination) dest=$2; shift ;; --version) ver=$2; shift ;; esac
      shift
    done
    printf 'fake-cnpg-bytes' >"$dest/cloudnative-pg-$ver.tgz"
  fi
}
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
lock_line="$(awk -F'|' '$1 == "cloudnative-pg" { print $2, $3 }' deploy/helm-artifacts.lock)"
rc=0; (install_pinned_cnpg) >/dev/null 2>&1 || rc=$?
assert "the chart is pulled at the lock's version from the lock's repository" \
  "grep -q \"^helm pull cloudnative-pg --repo \$(cut -d' ' -f2 <<<\"\$lock_line\") --version \$(cut -d' ' -f1 <<<\"\$lock_line\") \" '$cn_tmp/calls'"
assert "the lock pins production's 0.29.1" "[ \"\$(cut -d' ' -f1 <<<\"\$lock_line\")\" = 0.29.1 ]"
assert "an archive that misses the lock's sha256 stops up" "[ '$rc' = 1 ]"
assert "a mismatched archive is never installed" "! grep -q '^helm upgrade' '$cn_tmp/calls'"
: >"$cn_tmp/calls"
printf 'fake-cnpg-bytes' >"$cn_tmp/fake.tgz"
helm_pin() { echo "0.29.1 https://cloudnative-pg.github.io/charts $(sha256_of "$cn_tmp/fake.tgz")"; }
rc=0; (install_pinned_cnpg) >/dev/null 2>&1 || rc=$?
assert "a verified archive installs" "[ '$rc' = 0 ]"
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
read -r cn_repository cn_tag <<<"$(cnpg_operator_image)"
assert "it installs as release cnpg in cnpg-system, from the verified archive, with production's operator image" \
  "grep -qF -- \" -n cnpg-system --create-namespace --set image.repository=\$cn_repository --set image.tag=\$cn_tag\" '$cn_tmp/calls' && grep -qE '^helm upgrade --install cnpg .*/cloudnative-pg-0\.29\.1\.tgz -n cnpg-system ' '$cn_tmp/calls'"
assert "production's operator image is bex's CloudNativePG build (w21/m606)" \
  "[[ \"\$cn_repository:\$cn_tag\" == ghcr.io/bex-co/bex-operator:cnpg-*@sha256:* ]]"
assert "the release name matches mock-cluster.sh's" "grep -q 'helm upgrade --install cnpg \"\$chart\" -n cnpg-system' scripts/mock-cluster.sh"
unset -f helm helm_pin install_pinned_cnpg
rm -rf "$cn_tmp"

echo "==> every chart is fetched and checked before up changes the cluster"
assert "up fetches the charts before its first write to the cluster" \
  "awk '/^cmd_up\\(\\)/,/^}\$/' scripts/dev-env.sh | awk '/^  fetch_charts\$/{f=NR} /kubectl (label|create|apply)|helm upgrade|^  ensure_/ && !w {w=NR} END{exit !(f && w && f<w)}'"
ch_tmp=$(mktemp -d)
CHARTS_DIR="$ch_tmp/charts"
# shellcheck source=lib/helm-pinned.sh
. scripts/lib/helm-pinned.sh
eval "$(awk '/^fetch_charts\(\)/,/^}$/' scripts/dev-env.sh)"
helm() { # pull CHART --repo R --version V --destination DIR
  echo "$2" >>"$ch_tmp/pulled"
  printf served >"$8/$2-$6.tgz"
}
kubectl() { return 1; } # no CNPG on the cluster
printf served >"$ch_tmp/served"
served_sha=$(sha256_of "$ch_tmp/served")
ch_bad=""
helm_pin() { # every pin is the served bytes', but for $ch_bad
  local sha=$served_sha
  [ "$1" != "$ch_bad" ] || sha=0
  echo "1.0.0 https://charts.invalid $sha"
}
# ch_run prints fetch_charts' exit status, then the charts it pulled.
ch_run() {
  local rc=0
  rm -rf "$CHARTS_DIR" "$ch_tmp/pulled"
  (fetch_charts) >/dev/null 2>&1 || rc=$?
  echo "$rc:$(sort "$ch_tmp/pulled" | paste -sd' ' -)"
}
assert "up's charts are kratos, hydra, loki and alloy, and CNPG's where it is absent" \
  "[ '$(ch_run)' = '0:alloy cloudnative-pg hydra kratos loki' ]"
assert "without the log store, neither loki nor alloy" \
  "[ '$(DEV_ENV_OBSERVABILITY=0 ch_run)' = '0:cloudnative-pg hydra kratos' ]"
for ch_bad in kratos hydra loki alloy cloudnative-pg; do
  assert "a $ch_bad archive that misses the lock's sha256 stops up" "[[ '$(ch_run)' == 1:* ]]"
done
# shellcheck disable=SC2034 # read by the assertion below
ch_installed="$(grep -oE 'helm upgrade --install [^ ]+ +[^ ]+' scripts/dev-env.sh | awk '{print $5}' | sort -u | paste -sd' ' -)"
assert "each chart up installs is an archive of the lock's, or this repository's" \
  "[ \"\$ch_installed\" = '\"\$alloy\" \"\$chart\" \"\$hydra\" \"\$kratos\" \"\$loki\" deploy/gitops/charts/opensandbox-controller' ]"
unset -f helm kubectl helm_pin fetch_charts ch_run
rm -rf "$ch_tmp"
# shellcheck source=lib/helm-pinned.sh
. scripts/lib/helm-pinned.sh

echo "==> status checks the cluster first: a moved API port, a NotReady node (w10/069)"
for fn in published_api_port kubeconfig_api_port set_kubeconfig_port status_cluster; do
  eval "$(awk "/^$fn\\(\\)/,/^}\$/" scripts/dev-env.sh)"
done
sc_tmp=$(mktemp -d)
# A fake Docker host publishes the control plane's 6443 on SC_CP_PORT (none
# when empty) and bex-lb's on SC_LB_PORT. The fake apiserver answers only on
# SC_LIVE, and lists SC_NODES; with SC_TLS_ERROR it refuses every call with that.
docker() {
  case "$1 $2" in
  "ps --filter") echo bex-cp-a ;;
  "port bex-cp-a") [ -z "$SC_CP_PORT" ] || printf '127.0.0.1:%s\n' "$SC_CP_PORT" ;;
  "port bex-lb") printf '0.0.0.0:%s\n[::]:%s\n' "$SC_LB_PORT" "$SC_LB_PORT" ;;
  esac
}
kubectl() {
  [ -z "${SC_TLS_ERROR:-}" ] || { echo "$SC_TLS_ERROR" >&2; return 1; }
  case "$*" in
  *"get --raw /readyz") [ "$(kubeconfig_api_port "$KUBECONFIG")" = "$SC_LIVE" ] ;;
  *"get nodes") printf 'NAME STATUS ROLES AGE VERSION\n%s\n' "$SC_NODES" ;;
  *) return 1 ;;
  esac
}
sc_ready='bex-cp-a Ready control-plane 3d v1.36.1
bex-worker-0-a Ready <none> 3d v1.36.1'
sc_run() { # recorded-server live cp-port lb-port nodes
  printf 'clusters:\n- cluster:\n    server: https://%s\nusers:\n- user:\n    client-key-data: SC-CLIENT-KEY\n' "$1" >"$sc_tmp/.kubeconfig"
  KUBECONFIG_FILE="$sc_tmp/.kubeconfig" KUBECONFIG="$sc_tmp/.kubeconfig" N=10 \
    SC_LIVE="$2" SC_CP_PORT="$3" SC_LB_PORT="$4" SC_NODES="$5" \
    bash -c "$(declare -f docker kubectl published_api_port kubeconfig_api_port set_kubeconfig_port status_cluster)"'
      set -euo pipefail; status_cluster; echo "problem=$CLUSTER_PROBLEM"' >"$sc_tmp/out" 2>&1
}
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
sc_server() { sed -n 's/^ *server: //p' "$sc_tmp/.kubeconfig"; }

sc_run 127.0.0.1:55067 55067 55067 55003 "$sc_ready"
assert "a copy that answers is left alone" "[ \"\$(sc_server)\" = https://127.0.0.1:55067 ] && ! grep -q 'moved' '$sc_tmp/out'"
assert "every node Ready is no problem" "grep -qx 'problem=' '$sc_tmp/out'"
assert "the node list is printed" "grep -q '^  bex-worker-0-a Ready' '$sc_tmp/out'"

# The 2026-12-12 shape: the copy names a port the restart retired.
sc_run 0.0.0.0:32773 55067 55067 55003 "$sc_ready"
assert "a dead port is reported with both ports" \
  "grep -q 'the cluster API moved: .*names :32773, which no longer answers; the cluster now publishes :55067' '$sc_tmp/out'"
assert "the copy is re-derived onto the control plane's published port" "[ \"\$(sc_server)\" = https://127.0.0.1:55067 ]"
assert "the re-derived copy keeps its credentials and is never printed" \
  "grep -q 'client-key-data: SC-CLIENT-KEY' '$sc_tmp/.kubeconfig' && ! grep -q 'SC-CLIENT-KEY' '$sc_tmp/out'"
assert "a re-derived copy that answers is no problem" "grep -qx 'problem=' '$sc_tmp/out'"
sc_run 127.0.0.1:55000 55003 "" 55003 "$sc_ready"
assert "without a control-plane port the copy follows bex-lb's" "[ \"\$(sc_server)\" = https://127.0.0.1:55003 ]"

# Nothing answers on any port: name the recovery, change nothing.
sc_run 127.0.0.1:55067 0 55067 55003 "$sc_ready"
assert "an API that answers nowhere names mock-cluster.sh, then up" \
  "grep -q '^problem=cluster API not answering on :55067 .*Next: bash scripts/mock-cluster.sh to recover the cluster, then bash scripts/dev-env.sh 10 up' '$sc_tmp/out'"
# The cluster was rebuilt: the port is right, the copy's certificate is not.
SC_TLS_ERROR='Unable to connect to the server: tls: failed to verify certificate: x509: certificate signed by unknown authority' \
  sc_run 127.0.0.1:55000 55067 55067 55003 "$sc_ready"
assert "an earlier cluster's certificate names up, not a cluster recovery" \
  "grep -q '^problem=the cluster API answers on :55067, but .* holds the certificate of an earlier cluster. Next: bash scripts/dev-env.sh 10 up' '$sc_tmp/out' && ! grep -q 'mock-cluster.sh' '$sc_tmp/out'"
sc_run 127.0.0.1:55067 0 55067 55003 "$sc_ready"
assert "a copy already on the published port is not rewritten" "[ \"\$(sc_server)\" = https://127.0.0.1:55067 ]"

sc_run 127.0.0.1:55067 55067 55067 55003 'bex-cp-a Ready control-plane 3d v1.36.1
bex-worker-0-a NotReady <none> 3d v1.36.1
bex-tenant-0-a NotReady <none> 3d v1.36.1
bex-tenant-0-b Ready,SchedulingDisabled <none> 3d v1.36.1'
assert "NotReady nodes are named, and mock-cluster.sh is the next step" \
  "grep -q '^problem=node(s) not Ready: bex-worker-0-a, bex-tenant-0-a. Next: bash scripts/mock-cluster.sh' '$sc_tmp/out'"
assert "a cordoned Ready node is not NotReady" "! grep -q '^problem=.*bex-tenant-0-b' '$sc_tmp/out'"
unset -f docker kubectl sc_run sc_server
rm -rf "$sc_tmp"

echo "==> up's kubeconfig copy is private to its owner from the first byte"
# The real refresh_kubeconfig in a directory of its own, under umask 022, with
# and without a shared file to copy. The stubs note the mode of each kubeconfig
# there while one is being written and whenever the cluster is asked.
. scripts/lib/private-file.sh
eval "$(awk '/^refresh_kubeconfig\(\)/,/^}$/' scripts/dev-env.sh)"
kc="$tmp/kc"
kc_modes() { # every kubeconfig's mode, one a line
  local file
  for file in "$kc"/dev/.kubeconfig*; do
    [ ! -f "$file" ] || stat -c '%a' "$file" 2>/dev/null || stat -f '%Lp' "$file"
  done
}
kc_run() {
  : >"$kc/modes"
  set +e
  # shellcheck disable=SC2329 # stubs, called by refresh_kubeconfig
  (
    set -euo pipefail
    umask 022
    cd "$kc"
    cat() { kc_modes >>"$kc/modes"; command cat "$@"; }
    kind() { kc_modes >>"$kc/modes"; printf 'server: https://0.0.0.0:32773\nfrom: kind\n'; }
    docker() { [ "$1" != port ] || echo 127.0.0.1:55067; }
    kubectl() { kc_modes >>"$kc/modes"; [ "$1 $2" != "get storageclass" ] || echo true; }
    KUBECONFIG_FILE=dev/.kubeconfig
    refresh_kubeconfig
  ) >"$kc/out" 2>&1
  set -e
}
for from in shared kind; do
  rm -rf "$kc" && mkdir -p "$kc/infra/local" "$kc/dev"
  [ "$from" = kind ] || printf 'server: https://127.0.0.1:32773\nfrom: shared\n' >"$kc/infra/local/bex.kubeconfig"
  kc_run
  assert "the copy from $from names the published port" \
    "[ \"\$(paste -sd' ' '$kc/dev/.kubeconfig')\" = 'server: https://127.0.0.1:55067 from: $from' ]"
  assert "  it was mode 600 at every step" "grep -q . '$kc/modes' && ! grep -vx 600 '$kc/modes'"
  chmod 644 "$kc/dev/.kubeconfig"
  kc_run
  assert "  and an earlier one that others could read is closed" "[ \"\$(kc_modes)\" = 600 ]"
done
unset -f kc_modes kc_run refresh_kubeconfig

assert "status never touches the shared kubeconfig" \
  "! sed -n '/^status_cluster()/,/^}/p' scripts/dev-env.sh | grep -q 'infra/local'"
# shellcheck disable=SC2034 # referenced by the assertion commands evaluated below.
status_block="$(sed -n '/^cmd_status()/,/^}/p' scripts/dev-env.sh)"
assert "status checks the cluster before anything else" \
  "printf '%s\n' \"\$status_block\" | awk '/^    status_cluster\$/{s=NR} /== local processes ==/{p=NR} END{exit !(s && p && s<p)}'"
assert "a StorageClass read that fails is not a missing class" \
  "printf '%s\n' \"\$status_block\" | grep -A1 'if ! classes=' | grep -q 'could not be read'"
assert "the cluster verdict is the inventory's first check" \
  "printf '%s\n' \"\$status_block\" | awk '/no \"\\\$CLUSTER_PROBLEM\"/{c=NR} /default StorageClass present/{d=NR} END{exit !(c && d && c<d)}'"

# With nothing answering, each check fails on its own line and none ends the
# script before the ones after it. AGENTDIR and the process list are empty.
eval "$(sed -n '/^cmd_status()/,/^}/p' scripts/dev-env.sh)"
: >"$tmp/status.kubeconfig"
set +e
# shellcheck disable=SC1091,SC2034,SC2329 # derived values and stubs, both for cmd_status
(
  set -euo pipefail
  . "$envs/10"
  KUBECONFIG_FILE="$tmp/status.kubeconfig" AGENTDIR="$tmp/no-agentdir"
  curl() { case "$*" in *'%{http_code}'*) printf 000 ;; esac; return 7; }
  kubectl() { return 1; }
  cnpg_deployment() { echo cnpg-controller-manager; }
  status_cluster() { CLUSTER_PROBLEM="cluster API not answering"; }
  pid_files() { :; }
  agent_enabled() { :; }
  agent_reverse_hop_answers() { return 1; }
  cmd_status
) >"$tmp/status-out" 2>&1
set -e
assert "status reports the reverse hop when nothing answers" \
  "grep -qF '[FAIL] OpenSandbox gets no healthy answer from host bex-api' '$tmp/status-out'"
assert "  and reaches its verdict, counting every check" \
  "[ \"\$(tail -1 '$tmp/status-out')\" = \"verification inventory: \$(grep -c '\[FAIL\]' '$tmp/status-out') check(s) FAILED\" ]"

echo
if [ "$fails" -eq 0 ]; then
  echo "dev-env: all checks passed"
else
  echo "dev-env: $fails check(s) FAILED" >&2
  exit 1
fi
