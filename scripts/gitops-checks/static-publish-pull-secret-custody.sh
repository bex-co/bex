# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Registry credential custody: a build, a publish and a kubelet pull use their
# App's own Zot user, and bex-builder, which reaches every repository, is in
# bex-registry alone, where the operator reads it. The operator looks there only
# with per-App credentials on (BEX_REGISTRY_NS). scripts/mock-cluster.test.sh
# runs registry-secrets.sh and checks each Secret it writes.
echo "==> registry credential custody (bex-builder in bex-registry alone)"
if grep -q 'apply_secret "$BUILD_NS"' scripts/registry-secrets.sh; then
  echo "FAIL: registry-secrets.sh must write no credential to the build namespace" >&2
  fail=1
fi
registry_env="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[] | select(.name == "manager") | .env[]
  | select(.name == "BEX_REGISTRY_NS" or .name == "BEX_REGISTRY_PUSH_SECRET") | .name + "=" + .value' lego/operator/config/manager/manager.yaml | sort | paste -sd' ' -)"
if [ "$registry_env" != "BEX_REGISTRY_NS=bex-registry BEX_REGISTRY_PUSH_SECRET=bex-registry-push" ]; then
  echo "FAIL: the operator must read bex-registry/bex-registry-push, with per-App credentials on, not '$registry_env'" >&2
  fail=1
fi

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
