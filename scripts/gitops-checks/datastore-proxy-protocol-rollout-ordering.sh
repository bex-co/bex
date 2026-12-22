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
# Argo rolls the operator onto its digest pin; the deploy waits for that and
# restarts it only when the rollout stalls or a start-time input changed. An
# unconditional restart is a second leader handover and fleet sweep (w5/196).
grep -qF 'bash scripts/ops/operator-pins.sh operator' .github/workflows/deploy.yml || {
  echo "FAIL: deploy workflow no longer waits for the operator's digest pin (scripts/ops/operator-pins.sh operator)" >&2
  fail=1
}
if grep -nE 'rollout restart .*(deploy|deployment)/bex-controller-manager' .github/workflows/deploy.yml; then
  echo "FAIL: deploy workflow restarts the operator after Argo rolled its pin; use scripts/ops/operator-pins.sh operator (w5/196)" >&2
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
  'held=(kv-sni-proxy pg-sni-proxy static-server)' \
  'static-server) echo /staticserver ;;'; do
  grep -qF -- "$required" scripts/ops/operator-pins.sh || {
    echo "FAIL: scripts/ops/operator-pins.sh no longer holds the static server's pin by its binary: $required (w37/m1136)" >&2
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
