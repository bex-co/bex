#!/usr/bin/env bash
# Guards for scripts/build-cache-s3-credentials.sh (w9/m492, ADR060 D3 S3
# amendment, ADR019).
#
# These test the refusals and the committed policy, not the happy path:
# provisioning needs real Wasabi and a real cluster. Every guard below is a
# place where getting it wrong would let the bucket-wide credential that sits
# beside tenant builds reach another bucket, or let caches outlive their expiry.
set -euo pipefail
cd "$(dirname "$0")/.."

SCRIPT=scripts/build-cache-s3-credentials.sh
POLICY=infra/wasabi/build-cache-s3-policy.json
LIFECYCLE=infra/wasabi/build-cache-lifecycle.json
failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1" >&2; failures=$((failures + 1)); }

# BEX_ENV_FILE=/dev/null: the script sources the repo's .env, which carries the
# credentials these refusal tests assert are absent.
run() { env -i PATH="$PATH" HOME="$HOME" BEX_ENV_FILE=/dev/null "$@" 2>&1 || true; }

out="$(run bash "$SCRIPT")"
grep -q 'usage:' <<<"$out" && pass "no subcommand prints usage" || fail "no subcommand should print usage"
out="$(run bash "$SCRIPT" install)"
grep -q 'usage:' <<<"$out" && pass "unknown subcommand refused" || fail "unknown subcommand should be refused"

out="$(run env AWS_CLI_IMAGE=amazon/aws-cli:latest bash "$SCRIPT" verify)"
grep -q 'pinned by sha256 digest' <<<"$out" \
  && pass "refuses a floating aws-cli image" || fail "must refuse an unpinned AWS_CLI_IMAGE"

out="$(run env BEX_BUILD_CACHE_S3_BUCKET=bex-tfstate bash "$SCRIPT" provision)"
grep -q 'pinned to bex-build-cache' <<<"$out" \
  && pass "refuses a bucket the committed policy does not name" || fail "must refuse a bucket other than bex-build-cache"
for other in TF_STATE_BUCKET BEX_STATIC_S3_BUCKET; do
  out="$(run env "$other=bex-build-cache" bash "$SCRIPT" provision)"
  grep -q 'must not be bex-build-cache' <<<"$out" \
    && pass "refuses sharing the cache bucket with $other" || fail "must refuse $other=bex-build-cache"
done

# Which key each command runs as, and its refusal without Wasabi's root key:
# scripts/ops/lib/wasabi-root.test.sh.

resources="$(jq -r '[.Statement[].Resource] | flatten | sort | join(",")' "$POLICY")"
[ "$resources" = "arn:aws:s3:::bex-build-cache,arn:aws:s3:::bex-build-cache/*" ] \
  && pass "policy is confined to the cache bucket" || fail "policy names more than the cache bucket: $resources"
actions="$(jq -r '[.Statement[] | .Action[]? // .Action] | flatten | sort | join(",")' "$POLICY")"
want='s3:AbortMultipartUpload,s3:DeleteObject,s3:GetBucketLocation,s3:GetObject,s3:ListBucket,s3:ListBucketMultipartUploads,s3:ListMultipartUploadParts,s3:PutObject'
[ "$actions" = "$want" ] && pass "policy grants object read/write/delete and listing only" \
  || fail "policy actions drifted: $actions"
if jq -e '[.Statement[] | select(.Effect != "Allow" or (.Condition != null))] | length == 0' "$POLICY" >/dev/null; then
  pass "policy has no conditional or deny statements to reason about"
else
  fail "policy carries a Deny or Condition statement; review the boundary before changing the test"
fi
# The credential must not be able to lift its own expiry.
if grep -Eq 'PutLifecycle|DeleteLifecycle|PutBucketPolicy|s3:\*' "$POLICY"; then
  fail "policy lets the credential change the bucket's rules"
else
  pass "policy cannot change the bucket's lifecycle or policy"
fi

[ "$(jq -r '.Rules | length' "$LIFECYCLE")" = 1 ] \
  && [ "$(jq -r '.Rules[0].Status' "$LIFECYCLE")" = Enabled ] \
  && [ "$(jq -r '.Rules[0].Filter.Prefix' "$LIFECYCLE")" = "" ] \
  && [ "$(jq -r '.Rules[0].Expiration.Days' "$LIFECYCLE")" = 30 ] \
  && pass "one enabled whole-bucket 30-day expiry rule" || fail "the lifecycle is not one whole-bucket 30-day expiry"
grep -q 'cache change the expiry rule' "$SCRIPT" \
  && pass "verify proves the credential cannot remove the expiry" || fail "verify lost its lifecycle denial probe"
for probe in 'cache list account buckets' 'cache list tfstate bucket' 'cache write tfstate bucket' \
  'cache list static bucket' 'cache write static bucket' 'cache list unrelated bucket'; do
  grep -qF "$probe" "$SCRIPT" && pass "verify keeps '$probe'" || fail "verify lost '$probe'"
done
grep -qF '"app.bex.co/protected-from-tenant-mount":"true"' "$SCRIPT" \
  && pass "the Secret carries the protected-from-tenant-mount label" || fail "the Secret lost its tenant-mount protection label"

# The per-workspace keys and their minter (docs/ADR060 D3, the credential
# boundary). A workspace key reaches only its own bc-<workspace>/ prefix, and
# the minter can make nothing but such keys.
WORKSPACE_POLICY=infra/wasabi/build-cache-workspace-policy.json
MINTER_POLICY=infra/wasabi/build-cache-minter-policy.json
out="$(run bash "$SCRIPT" provision minters)"
grep -q 'usage:' <<<"$out" && pass "an unknown target is refused" || fail "an unknown target should be refused"
out="$(run bash "$SCRIPT" verify minter --dry-run)"
grep -q 'usage:' <<<"$out" && pass "only provision minter has a dry run" || fail "verify minter --dry-run should be refused"

# The dry run needs no credential, makes no request, and prints no secret even
# when one is in its environment.
out="$(env -i PATH="$PATH" HOME="$HOME" BEX_ENV_FILE=/dev/null \
  WASABI_ROOT_ACCESS_KEY=FIXTUREROOTACCESS WASABI_ROOT_SECRET_KEY=FIXTUREROOTSECRET \
  AWS_ACCESS_KEY_ID=FIXTUREAWSACCESS AWS_SECRET_ACCESS_KEY=FIXTUREAWSSECRET \
  bash "$SCRIPT" provision minter --dry-run 2>&1)" && status=0 || status=$?
[ "$status" = 0 ] && pass "the dry run needs no credential" || fail "the dry run exited $status"
grep -q 'FIXTURE' <<<"$out" && fail "the dry run printed a credential" || pass "the dry run prints no credential"
grep -qF '"arn:aws:s3:::bex-build-cache/${aws:username}/*"' <<<"$out" \
  && pass "the dry run prints the workspace policy" || fail "the dry run omits the workspace policy"
grep -qF '"arn:aws:iam::<account>:user/bc-tea-*"' <<<"$out" \
  && pass "the dry run prints the minter policy, rendered" || fail "the dry run omits the rendered minter policy"
grep -qF 'Secret bex-system/bex-build-cache-minter' <<<"$out" \
  && pass "the dry run names the Secret it would install" || fail "the dry run does not name the minter Secret"

# installed_policy <jq filter>: what the script says of a managed policy that is
# the reviewed file put through the filter.
installed_policy() {
  (
    . scripts/ops/lib/wasabi-root.sh
    eval "$(sed -n '/^ensure_workspace_policy() {$/,/^}$/p' "$SCRIPT")"
    iam() {
      case "$1" in
        list-policies) echo '{"Policies":[{"PolicyName":"p","Arn":"arn:p","DefaultVersionId":"v1"}]}' ;;
        get-policy-version) jq -c "$filter | {PolicyVersion: {Document: .}}" infra/wasabi/build-cache-workspace-policy.json ;;
      esac
    }
    filter="$1" WORKSPACE_POLICY=p
    ensure_workspace_policy 2>&1
  )
}
[ "$(installed_policy 'walk(if type == "array" and length == 1 then .[0] else . end)')" = arn:p ] \
  && pass "the workspace policy is the reviewed one in the form Wasabi returns it" || fail "the reviewed workspace policy is refused in the form Wasabi returns it"
out="$(installed_policy '.Statement[1].Resource = "*"')" && status=0 || status=$?
[ "$status" = 1 ] && grep -q differs <<<"$out" \
  && pass "a workspace policy that differs is refused" || fail "a wider workspace policy should be refused"

resources="$(jq -r '[.Statement[].Resource] | flatten | sort | join(",")' "$WORKSPACE_POLICY")"
[ "$resources" = 'arn:aws:s3:::bex-build-cache,arn:aws:s3:::bex-build-cache/${aws:username}/*' ] \
  && pass "a workspace key's objects are its own prefix of the cache bucket" \
  || fail "the workspace policy names more than its own prefix: $resources"
list="$(jq -c '[.Statement[] | select(.Resource == "arn:aws:s3:::bex-build-cache")] |
  map({Action, Condition})' "$WORKSPACE_POLICY")"
[ "$list" = '[{"Action":"s3:ListBucket","Condition":{"StringLike":{"s3:prefix":["${aws:username}/*"]}}}]' ] \
  && pass "a workspace key lists only under its own prefix" || fail "the workspace policy's bucket statement drifted: $list"
actions="$(jq -r '[.Statement[] | .Action[]? // .Action] | flatten | sort | join(",")' "$WORKSPACE_POLICY")"
[ "$actions" = 's3:AbortMultipartUpload,s3:DeleteObject,s3:GetObject,s3:ListBucket,s3:ListMultipartUploadParts,s3:PutObject' ] \
  && pass "a workspace key reads, writes, deletes and lists, and nothing else" || fail "workspace policy actions drifted: $actions"
jq -e '[.Statement[] | select(.Effect != "Allow")] | length == 0' "$WORKSPACE_POLICY" >/dev/null \
  && pass "the workspace policy has no Deny to reason about" || fail "the workspace policy carries a Deny"

minter_resources="$(jq -r '[.Statement[] | select(.Action != "iam:ListUsers") | .Resource] | unique | join(",")' "$MINTER_POLICY")"
[ "$minter_resources" = "__USER_ARN__" ] \
  && pass "the minter manages only the users the script renders" || fail "the minter policy names other resources: $minter_resources"
grep -q 'user/${WORKSPACE_USER_PREFIX}\*' "$SCRIPT" && grep -q '^WORKSPACE_USER_PREFIX=bc-tea-$' "$SCRIPT" \
  && pass "the minter's users are bc-tea-*, apart from the backup minter's tea-*" \
  || fail "the script no longer confines the minter to bc-tea-* users"
attach="$(jq -c '[.Statement[] | select((.Action | if type == "array" then . else [.] end) | index("iam:AttachUserPolicy"))] |
  map(.Condition)' "$MINTER_POLICY")"
[ "$attach" = '[{"ArnEquals":{"iam:PolicyArn":"__POLICY_ARN__"}}]' ] \
  && pass "the minter attaches only the workspace policy" || fail "the minter's AttachUserPolicy is not pinned to one policy: $attach"
if jq -e '[.Statement[] | .Action | if type == "array" then .[] else . end | select(startswith("iam:") | not)] | length == 0' "$MINTER_POLICY" >/dev/null &&
   ! jq -r '[.Statement[] | .Action | if type == "array" then .[] else . end] | .[]' "$MINTER_POLICY" |
     grep -Eq 'Put(User|Role|Group)Policy|CreatePolicy|PassRole|AddUserToGroup|\*'; then
  pass "the minter has no S3 access and cannot write a policy"
else
  fail "the minter policy grants S3, a wildcard, or policy authoring"
fi
for probe in 'minter S3 access' 'minter creates a user outside' "workspace key reads another workspace's cache" \
  "workspace key lists another workspace's cache" "workspace key overwrites another workspace's cache" \
  "workspace key deletes another workspace's cache" 'workspace key lists the bucket root' \
  'workspace key syncs its own cache (cache-restore)' 'workspace key purges its own cache (App deletion)'; do
  grep -qF "$probe" "$SCRIPT" && pass "the minter probes keep '$probe'" || fail "the minter probes lost '$probe'"
done
# The operator never adopts or sweeps a probe user (BuildCacheCredentials'
# ^bc-tea-[0-9a-v]{20}$), so a probe cannot race a running operator.
grep -q 'zprobe' "$SCRIPT" && pass "probe users fall outside the operator's workspace names" \
  || fail "probe users no longer carry the zprobe marker"

if [ "$failures" -ne 0 ]; then
  echo "$failures check(s) failed" >&2
  exit 1
fi
echo "build-cache-s3-credentials guards: all passed"
