# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Static publish pull-secret custody (w1/m57, w9/012 chain #3): the publish Job's
# extract initContainer pulls the built tenant image with bex-registry-pull in
# the BUILD namespace, minted out-of-band by registry-secrets.sh as the
# bex-builder identity — the per-App reg-pull-<name> scheme dropped the shared
# bex-puller from the Zot ACLs, so a bex-puller-authed pull 403s. Pin the
# script's mint target/identity and the operator's default.
echo "==> static publish pull-secret custody (bex-registry-pull minted as bex-builder)"
grep -q 'apply_secret "$BUILD_NS" bex-registry-pull' scripts/registry-secrets.sh \
  && grep -q 'registry_config bex-builder "$BEX_REGISTRY_BUILDER_PASSWORD"' scripts/registry-secrets.sh \
  || { echo "FAIL: registry-secrets.sh must mint bex-registry-pull in the build ns as bex-builder" >&2; fail=1; }
if grep -q 'registry_config bex-puller' scripts/registry-secrets.sh; then
  echo "FAIL: registry-secrets.sh must never mint a credential as the retired bex-puller identity" >&2
  fail=1
fi
grep -q 'RegistryBuildPullSecret = "bex-registry-pull"' lego/operator/cmd/manager/main.go \
  || { echo "FAIL: operator must default BEX_REGISTRY_BUILD_PULL_SECRET to bex-registry-pull" >&2; fail=1; }

read_policy_shape="$(jq -r '
  [.Statement[] | .Action[]? // .Action] | flatten | sort | join(",")' \
  infra/wasabi/static-s3-read-policy.json)"
[ "$read_policy_shape" = "s3:GetBucketLocation,s3:GetObject,s3:ListBucket" ] || {
  echo "FAIL: static reader IAM actions drifted: $read_policy_shape" >&2
  fail=1
}
publish_policy_shape="$(jq -r '
  [.Statement[] | .Action[]? // .Action] | flatten | sort | join(",")' \
  infra/wasabi/static-s3-publish-policy.json)"
expected_publish_actions='s3:AbortMultipartUpload,s3:DeleteObject,s3:GetBucketLocation,s3:GetObject,s3:ListBucket,s3:ListBucketMultipartUploads,s3:ListMultipartUploadParts,s3:PutObject'
[ "$publish_policy_shape" = "$expected_publish_actions" ] || {
  echo "FAIL: static publisher IAM actions drifted: $publish_policy_shape" >&2
  fail=1
}
for policy in infra/wasabi/static-s3-read-policy.json infra/wasabi/static-s3-publish-policy.json; do
  resources="$(jq -r '[.Statement[].Resource] | flatten | sort | join(",")' "$policy")"
  [ "$resources" = "arn:aws:s3:::bex-static,arn:aws:s3:::bex-static/*" ] || {
    echo "FAIL: $policy is not confined to the static bucket: $resources" >&2
    fail=1
  }
done
for required_probe in \
  'reader write static object' \
  'reader list tfstate bucket' \
  'publisher list tfstate bucket' \
  'reader list account buckets' \
  'publisher list account buckets' \
  'reader list unrelated bucket' \
  'publisher list unrelated bucket'; do
  grep -qF "$required_probe" scripts/static-s3-credentials.sh || {
    echo "FAIL: static S3 verifier lost '$required_probe'" >&2
    fail=1
  }
done
# Round-18: the static credential Secrets must carry the operator's
# protected-from-tenant-mount label so a tenant App naming one in a mount
# field is refused even in a co-located (BEX_BUILD_NAMESPACE unset) install.
grep -qF '"app.bex.co/protected-from-tenant-mount":"true"' scripts/static-s3-credentials.sh || {
  echo "FAIL: static-s3-credentials.sh no longer stamps the protected-from-tenant-mount label" >&2
  fail=1
}
for required_live_scope_guard in \
  'expected default plus at least one tenant hosting namespace' \
  'App namespaces outside the admission-protected hosting set' \
  'get serviceaccounts -o json' \
  'get rolebindings -o json' \
  'kubectl auth can-i'; do
  grep -qF "$required_live_scope_guard" scripts/verify-static-site-security.sh || {
    echo "FAIL: static live verifier lost exhaustive scope guard '$required_live_scope_guard'" >&2
    fail=1
  }
done
