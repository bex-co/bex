#!/usr/bin/env bash
# Every independent GitOps check (scripts/lib/gitops-check.sh) passes on
# production's render and refuses a render broken the way it guards against,
# so none can be green without looking. Needs kubectl and yq v4.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/good" "$tmp/bad" "$tmp/empty"
kubectl kustomize lego/operator/config/prod >"$tmp/good/bex-operator-prod.yaml"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tested=" "
# refuses CHECK MESSAGE YQ_EDIT: CHECK passes on the good render and, on one
# YQ_EDIT changed, exits non-zero saying MESSAGE.
refuses() {
  local check="scripts/gitops-checks/$1.sh" message="$2" edit="$3"
  tested+="$check "
  GITOPS_RENDERS="$tmp/good" bash "$check" >"$tmp/out" 2>&1 || fail "$check refuses production's render: $(cat "$tmp/out")"
  yq "$edit" "$tmp/good/bex-operator-prod.yaml" >"$tmp/bad/bex-operator-prod.yaml"
  ! cmp -s <(yq . "$tmp/good/bex-operator-prod.yaml") "$tmp/bad/bex-operator-prod.yaml" || fail "the edit for $check changed nothing: $edit"
  if GITOPS_RENDERS="$tmp/bad" bash "$check" >"$tmp/out" 2>&1; then fail "$check passes a render with: $edit"; fi
  grep -qF "$message" "$tmp/out" || fail "$check did not say '$message': $(cat "$tmp/out")"
}

policy='select(.kind == "NetworkPolicy" and .metadata.name == "allow-production-edge-proxies")'
kv='select(.kind == "DaemonSet" and .metadata.name == "bex-kv-sni-proxy")'
cert='select(.kind == "Certificate" and .metadata.name == "bex-kv-regional-tls")'
api='select(.kind == "Deployment" and .metadata.name == "bex-api")'

refuses production-raw-tcp-edge-proxies-admitted "does not select kv-sni-proxy" \
  "del($policy | .spec.podSelector.matchExpressions[].values[] | select(. == \"kv-sni-proxy\"))"
refuses datastore-proxies-trust-fixed-terraform-load "kv-sni-proxy trusts '0.0.0.0/0'" \
  "($kv | .spec.template.spec.containers[].env[] | select(.name == \"BEX_PROXY_PROTOCOL_TRUSTED_CIDRS\") | .value) = \"0.0.0.0/0\""
surge=sni-proxy-daemonsets-surge-drain-within
refuses $surge "must roll with maxSurge 1" "($kv | .spec.updateStrategy.rollingUpdate.maxSurge) = 0"
refuses $surge "must pause in preStop" "($kv | .spec.template.spec.terminationGracePeriodSeconds) = 1"
refuses $surge "does not publicly admit TCP/6379" "del($policy | .spec.ingress[].ports[] | select(.port == 6379))"
tls=key-value-regional-multi-san-tls-certificate
refuses $tls "want all five Render regions" "del($cert | .spec.dnsNames[0])"
refuses $tls "issuer/secret" "($cert | .spec.issuerRef.name) = \"selfsigned\""
refuses $tls "regional-tls mount" "($kv | .spec.template.spec.volumes[] | select(.name == \"regional-tls\") | .secret.optional) = false"
refuses agent-session-hibernation-stays-retired "retired agent-snapshot env: BEX_AGENT_SNAPSHOT_X" \
  "($api | .spec.template.spec.containers[] | select(.name == \"api\") | .env) += [{\"name\": \"BEX_AGENT_SNAPSHOT_X\", \"value\": \"1\"}]"

while read -r check; do
  [[ "$tested" == *" $check "* ]] || fail "$check has no manifest it must refuse; add one here"
  if GITOPS_RENDERS="$tmp/empty" bash "$check" >/dev/null 2>&1; then fail "$check passes without its render"; fi
  grep -qxF "independent bash $check" scripts/gitops-validate.sh || fail "gitops-validate.sh does not run $check"
done < <(grep -lxF '. scripts/lib/gitops-check.sh' scripts/gitops-checks/*.sh)

# Alone, a check renders for itself.
env -u GITOPS_RENDERS bash "scripts/gitops-checks/$tls.sh" >/dev/null || fail "$tls does not run on its own"
echo "PASS: every independent GitOps check refuses what it guards against"
