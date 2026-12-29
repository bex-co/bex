# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# kpack is vendored rather than fetched during reconciliation. Pin both the
# official asset bytes and the rendered compatibility contract: the v1.34 fleet
# must never regain the old KUBERNETES_MIN_VERSION=1.31 workaround, while the
# controller/webhook placement patches must survive an upstream manifest swap.
echo "==> vendored kpack v0.18.0 integrity + compatibility shape"
KPACK_ASSET="deploy/gitops/charts/kpack/upstream/release-0.18.0.yaml"
KPACK_SHA="cde8b7df8d31d6a5758ec4880eec45009f17811baf3df5a29b76a144fe200e69"
actual_kpack_sha="$(sha256sum "$KPACK_ASSET" | awk '{print $1}')"
if [ "$actual_kpack_sha" != "$KPACK_SHA" ]; then
  echo "FAIL: $KPACK_ASSET SHA-256 is $actual_kpack_sha (want $KPACK_SHA)" >&2
  fail=1
fi
kpack_render="$(kubectl kustomize deploy/gitops/charts/kpack)"
if grep -q 'KUBERNETES_MIN_VERSION' <<<"$kpack_render"; then
  echo "FAIL: rendered kpack still carries the retired KUBERNETES_MIN_VERSION override" >&2
  fail=1
fi
for kpack_input in \
  paketobuildpacks/builder-jammy-base \
  paketobuildpacks/build-jammy-base \
  ghcr.io/bex-co/bex-cnb-run; do
  if ! grep -qE "${kpack_input//\//\\/}(@sha256:)[a-f0-9]{64}" <<<"$kpack_render"; then
    echo "FAIL: rendered kpack input is not digest-pinned: $kpack_input" >&2
    fail=1
  fi
done
# The ClusterStack must run apps on the bex run image (w1/m169): no Paketo Jammy
# run image ships libatomic.so.1, so Node 25+ (what Render resolves an open
# `engines.node` range to) builds green and then crash-loops on a Paketo one.
kpack_run_image="$(yq -N \
  'select(.kind == "ClusterStack" and .metadata.name == "bex-jammy-base") | .spec.runImage.image' \
  - <<<"$kpack_render" | tr -d '\n')"
if ! [[ "$kpack_run_image" =~ ^ghcr\.io/bex-co/bex-cnb-run@sha256:[a-f0-9]{64}$ ]]; then
  echo "FAIL: ClusterStack bex-jammy-base run image is '$kpack_run_image' (want ghcr.io/bex-co/bex-cnb-run@sha256:<digest>; Paketo run images lack libatomic.so.1, w1/m169)" >&2
  fail=1
fi
for component in kpack-controller kpack-webhook; do
  placement="$(yq -N \
    "select(.kind == \"Deployment\" and .metadata.name == \"$component\") |
      [.spec.template.spec.nodeSelector.\"bex.co/pool\",
       (.spec.template.spec.tolerations | length | tostring),
       .spec.template.spec.tolerations[0].key,
       .spec.template.spec.tolerations[0].value,
       .spec.template.spec.tolerations[0].effect] | join(\":\")" \
    - <<<"$kpack_render" | tr -d '\n')"
  if [ "$placement" != "platform:1:bex.co/platform:true:NoSchedule" ]; then
    echo "FAIL: $component placement is '$placement' (want platform:1:bex.co/platform:true:NoSchedule)" >&2
    fail=1
  fi
done
# kpack trusts unknown SSH host keys by default and passes the setting to every
# build pod. The patch in kustomization.yaml turns it off; an upstream manifest
# swap or a second env entry must not silently turn it back on.
kpack_ssh_trust="$(yq ea -N \
  '[select(.kind == "Deployment" and .metadata.name == "kpack-controller") |
    .spec.template.spec.containers[] | select(.name == "controller") |
    .env[] | select(.name == "INSECURE_SSH_TRUST_UNKNOWN_HOSTS") | .value] |
    (length | tostring) + ":" + join(",")' \
  - <<<"$kpack_render")"
scalar kpack_ssh_trust "$kpack_ssh_trust" || fail=1
if [ "$kpack_ssh_trust" != "1:false" ]; then
  echo "FAIL: kpack-controller INSECURE_SSH_TRUST_UNKNOWN_HOSTS entries:values are '$kpack_ssh_trust' (want exactly one, \"false\": 1:false)" >&2
  fail=1
fi
kpack_sa_namespace="$(yq -N \
  'select(.kind == "ServiceAccount" and .metadata.name == "bex-kpack-builder") | .metadata.namespace' \
  deploy/gitops/charts/kpack/platform.yaml | tr -d '\n')"
if [ "$kpack_sa_namespace" != "bex-system" ] \
  || ! grep -Fq 'KPACK_NS="${BEX_KPACK_NAMESPACE:-bex-system}"' scripts/registry-secrets.sh \
  || ! grep -Fq 'apply_secret "$KPACK_NS" bex-registry-push-kpack' scripts/registry-secrets.sh \
  || ! grep -Fq '$1 ~ /^(app|snap|bex-sandbox)-/ && NF == 2' scripts/registry-secrets.sh; then
  echo "FAIL: kpack builder credential must share bex-system with its ServiceAccount and registry rotation must preserve the operator's identities" >&2
  fail=1
fi
