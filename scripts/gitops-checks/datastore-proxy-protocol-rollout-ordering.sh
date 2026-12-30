# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Enabling PROXY protocol before header-capable proxy pods are Ready breaks both
# datastore front doors. Terraform must apply a saved plan only after the same
# commit's deploy workflow succeeds, and that workflow must wait for the exact
# digest its write-back pinned on each proxy DaemonSet: the freshly built one,
# or a held one whose binary is byte-identical (w6/m470).
echo "==> datastore PROXY protocol rollout ordering"
for required in \
  'terraform plan -no-color -out=tfplan' \
  'terraform show -json tfplan' \
  'actions/workflows/deploy.yml/runs?head_sha=${GITHUB_SHA}' \
  'terraform apply -auto-approve -no-color tfplan'; do
  grep -qF "$required" .github/workflows/infra.yml || {
    echo "FAIL: infra workflow lost datastore PROXY rollout gate: $required" >&2
    fail=1
  }
done
for required in \
  'bash scripts/ops/operator-pins.sh write deploy/gitops/base/bex.yaml "$IMAGE" "$OP_DIGEST"' \
  'run: bash scripts/ops/operator-pins.sh wait'; do
  grep -qF "$required" .github/workflows/deploy.yml || {
    echo "FAIL: deploy workflow lost datastore proxy digest gate: $required" >&2
    fail=1
  }
done
# w6/m518: Argo CD reads the SNI proxy DaemonSets through the bex health check,
# so an old pod that still drains does not hold bex-operator Progressing.
for required in \
  '--rawfile lua deploy/argocd/daemonset-health.lua' \
  '{data: {"resource.customizations.health.apps_DaemonSet": $lua}}'; do
  grep -qF -- "$required" .github/workflows/deploy.yml || {
    echo "FAIL: deploy workflow no longer installs the Argo CD DaemonSet health check: $required" >&2
    fail=1
  }
done
# Argo rolls the operator, bex-api, the SSH gateway and the dashboard onto their
# digest pins. The deploy waits for each, and restarts one only when its rollout
# stalls or something it reads at start changed. An unconditional restart is a
# second roll for the same image: of the operator, a second leader handover and
# fleet sweep (w5/196); of the others, 110 rolls a week (w33/m1199). The order is
# the release's: bex-api migrates before the grants, and the gateway needs both.
deploy_waits="$(sed -nE 's/^ *GRANTS_ONLY=1 bash scripts\/ops\/control-plane-db-role\.sh (ssh-gateway|s3gw|log-forwarder)$/grants:\1/p
  s/^ *bash scripts\/ops\/operator-pins\.sh (operator|api|ssh-gateway|dashboard)( .*)?$/\1/p' .github/workflows/deploy.yml | paste -sd' ' -)"
want_waits="operator api grants:ssh-gateway grants:s3gw grants:log-forwarder ssh-gateway dashboard"
if [ "$deploy_waits" != "$want_waits" ]; then
  echo "FAIL: deploy workflow waits for '$deploy_waits', want '$want_waits' (scripts/ops/operator-pins.sh, scripts/ops/control-plane-db-role.sh, w33/m1199)" >&2
  fail=1
fi
# control_plane_restarts < WORKFLOW: its restarts of anything but Argo CD and
# OpenSandbox, which restart only when they need to, continued lines joined.
control_plane_restarts() {
  sed -e ':join' -e '/\\$/{N;s/\\\n */ /;b join' -e '}' | grep 'rollout restart' | grep -vE 'kubectl -n (argocd|opensandbox-system) rollout restart ' || true
}
restarts="$(control_plane_restarts <.github/workflows/deploy.yml)"
if [ -n "$restarts" ]; then
  echo "FAIL: deploy workflow restarts what Argo already rolled; wait with scripts/ops/operator-pins.sh (w5/196, w33/m1199): $restarts" >&2
  fail=1
fi
# The guard bites on each restart deploy.yml has had, and across a line break.
for restart in 'kubectl -n bex-system rollout restart deploy/bex-controller-manager' \
  'kubectl -n bex-system rollout restart deploy/bex-api' \
  'kubectl -n bex-system rollout restart deploy/bex-ssh-gateway' \
  'kubectl -n dashboard rollout restart deploy/dashboard' \
  $'kubectl -n bex-system rollout restart \\\n            deployment/bex-api'; do
  if [ -z "$(control_plane_restarts <<<"          $restart")" ]; then
    echo "FAIL: the restart guard passes a deploy workflow with: $restart" >&2
    fail=1
  fi
done
# cp-token-secret.sh runs before Argo synced the pin. It restarts bex-api through
# restart_once, for a new token alone (scripts/ops/cp-token-secret.test.sh).
if grep -nE '^[^#]*rollout restart' scripts/ops/cp-token-secret.sh; then
  echo "FAIL: scripts/ops/cp-token-secret.sh restarts bex-api itself, whether or not the token changed; use restart_once under its new_token check (w33/m1199)" >&2
  fail=1
fi
# w37/m1136: the write-back holds the static server's pin with the SNI
# proxies', reading the file lego/Dockerfile names /staticserver, and the
# deploy waits for its rollout whenever the pin moved.
grep -qF 'bash scripts/ops/operator-pins.sh static-server' .github/workflows/deploy.yml || {
  echo "FAIL: deploy workflow no longer waits for the static server's pin (scripts/ops/operator-pins.sh static-server, w37/m1136)" >&2
  fail=1
}
for required in \
  'held=(kv-sni-proxy pg-sni-proxy static-server apiserver-handoff sfs-agent)' \
  'static-server) echo /staticserver ;;'; do
  grep -qF -- "$required" scripts/ops/operator-pins.sh || {
    echo "FAIL: scripts/ops/operator-pins.sh no longer holds the static server's and each other held pin by its binary: $required (w37/m1136, ADR134, ADR104)" >&2
    fail=1
  }
done
for required in \
  'for proxy in pg-sni-proxy kv-sni-proxy; do' \
  '>>"$GITHUB_ENV"' \
  '[ "${actual}" = "${expected}" ] && break' \
  'wait_for_new_pods "${daemonset}"' \
  '.metadata.deletionTimestamp == null'; do
  grep -qF -- "$required" scripts/ops/operator-pins.sh || {
    echo "FAIL: scripts/ops/operator-pins.sh lost datastore proxy digest gate: $required" >&2
    fail=1
  }
done
