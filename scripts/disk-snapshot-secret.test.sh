#!/usr/bin/env bash
# Guards for scripts/disk-snapshot-secret.sh (ADR082 D5, w1/m87).
#
# These test the refusals and where the Secrets land, not Wasabi or a cluster:
# every guard below is a place where getting it wrong would put a full copy of
# tenant filesystems somewhere it must never be, or hand bex-api authority it
# must never have. Those are checkable offline.
set -euo pipefail
cd "$(dirname "$0")/.."

SCRIPT=scripts/disk-snapshot-secret.sh
failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1" >&2; failures=$((failures + 1)); }

# BEX_ENV_FILE=/dev/null: the script sources the repo's .env, and after a real
# provision that file carries every value these refusal tests assert is absent.
run() { env -i PATH="$PATH" HOME="$HOME" BEX_ENV_FILE=/dev/null "$@" 2>&1 || true; }

# --- usage ---
out="$(run bash "$SCRIPT" 2>&1 || true)"
grep -q 'usage:' <<<"$out" && pass "no subcommand prints usage" || fail "no subcommand should print usage"

out="$(run bash "$SCRIPT" bogus 2>&1 || true)"
grep -q 'usage:' <<<"$out" && pass "unknown subcommand refused" || fail "unknown subcommand should be refused"

# --- the bucket must be dedicated ---
# Sharing with Terraform state would put every tenant's filesystem next to the
# credentials that rebuild the platform.
out="$(run env BEX_DISK_SNAPSHOT_BUCKET=bex-tfstate TF_STATE_BUCKET=bex-tfstate \
  bash "$SCRIPT" install 2>&1 || true)"
grep -q 'must not be bex-tfstate' <<<"$out" \
  && pass "refuses the Terraform state bucket" \
  || fail "must refuse bex-tfstate as the snapshot bucket"

# The committed IAM policies name the bucket literally, so any other bucket
# would silently get no policy rather than the wrong one.
out="$(run env BEX_DISK_SNAPSHOT_BUCKET=some-other-bucket bash "$SCRIPT" install 2>&1 || true)"
grep -q 'pinned to bex-disk-snapshots' <<<"$out" \
  && pass "refuses a bucket the committed policies do not cover" \
  || fail "must refuse a bucket the committed policies do not name"

# --- the aws CLI image must be digest-pinned ---
out="$(run env AWS_CLI_IMAGE=amazon/aws-cli:latest bash "$SCRIPT" install 2>&1 || true)"
grep -q 'pinned by sha256 digest' <<<"$out" \
  && pass "refuses a floating aws-cli image" \
  || fail "must refuse an unpinned AWS_CLI_IMAGE"

# --- install requires every credential, including both identities ---
for missing in BEX_DISK_SNAPSHOT_ACCESS_KEY BEX_DISK_SNAPSHOT_SECRET_KEY \
               BEX_DISK_SNAPSHOT_READ_ACCESS_KEY BEX_DISK_SNAPSHOT_READ_SECRET_KEY; do
  args=(env DRY_RUN=1)
  for v in BEX_DISK_SNAPSHOT_ACCESS_KEY BEX_DISK_SNAPSHOT_SECRET_KEY \
           BEX_DISK_SNAPSHOT_READ_ACCESS_KEY BEX_DISK_SNAPSHOT_READ_SECRET_KEY; do
    [ "$v" = "$missing" ] || args+=("$v=set")
  done
  out="$(run "${args[@]}" bash "$SCRIPT" install 2>&1 || true)"
  grep -q "$missing is missing or empty" <<<"$out" \
    && pass "install refuses without $missing" \
    || fail "install should name $missing when it is absent"
done

# --- DRY_RUN installs nothing ---
out="$(run env DRY_RUN=1 \
  BEX_DISK_SNAPSHOT_ACCESS_KEY=a BEX_DISK_SNAPSHOT_SECRET_KEY=b \
  BEX_DISK_SNAPSHOT_READ_ACCESS_KEY=c BEX_DISK_SNAPSHOT_READ_SECRET_KEY=d \
  bash "$SCRIPT" install 2>&1 || true)"
grep -q 'DRY_RUN: would install' <<<"$out" \
  && pass "DRY_RUN reports without touching the cluster" \
  || fail "DRY_RUN should report the Secrets it would install"

# --- the two IAM policies must stay least-privilege ---
# The operator reads, writes and deletes; bex-api lists and does nothing else, so
# its policy is held to the whole list of actions. A wider one would not show up
# in any Go test.
read_policy=infra/wasabi/disk-snapshot-read-s3-policy.json
write_policy=infra/wasabi/disk-snapshot-s3-policy.json

read_actions="$(jq -r '[.Statement[].Action] | flatten | sort | join(",")' "$read_policy")"
if [ "$read_actions" = s3:GetBucketLocation,s3:ListBucket ]; then
  pass "bex-api's policy lists snapshots and grants nothing else"
else
  fail "bex-api's policy must grant s3:GetBucketLocation and s3:ListBucket alone, and grants $read_actions"
fi
for verb in s3:PutObject s3:DeleteObject s3:GetObject; do
  if jq -e --arg v "$verb" '[.Statement[].Action[]] | index($v)' "$write_policy" >/dev/null 2>&1; then
    pass "operator policy grants $verb"
  else
    fail "operator policy is missing $verb — backup, restore or purge would fail"
  fi
done

# Neither policy may name any bucket but the dedicated one.
for policy in "$read_policy" "$write_policy"; do
  others="$(jq -r '[.Statement[].Resource] | flatten | map(select(test("bex-disk-snapshots") | not)) | length' "$policy")"
  if [ "$others" = "0" ]; then
    pass "$(basename "$policy") is scoped to bex-disk-snapshots only"
  else
    fail "$(basename "$policy") names a bucket other than bex-disk-snapshots"
  fi
done

# --- the three contract details the w1/m87/t004 live drill caught ---
# Each of these failed silently or late: the credential name only surfaced when
# an upload was attempted, the namespace only when a Job tried to start, and the
# age key only after a snapshot had already been taken and could not be restored.

# 1. The backup Job hands the whole Secret to the AWS SDK via envFrom, so the
#    keys must be AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY. BEX_DISK_SNAPSHOT_*
#    names produce "no EC2 IMDS role found" at upload time.
if grep -q "printf 'AWS_ACCESS_KEY_ID=%s" "$SCRIPT" && grep -q "printf 'AWS_SECRET_ACCESS_KEY=%s" "$SCRIPT"; then
  pass "operator Secret uses the AWS_* key names the backup Job's envFrom needs"
else
  fail "operator Secret must carry AWS_ACCESS_KEY_ID/AWS_SECRET_ACCESS_KEY"
fi

# 2. Both Secrets carry the label that keeps them out of services and jobs,
#    and an age Secret from before the label gets it on the next run.
# 2a. The age private key is in bex-system alone: the operator opens the one
#    snapshot a restore asks for there. The shared S3 credential is in
#    bex-system (the manager manifest's secretKeyRef reads the age recipient
#    from it — w2/m86: tenant-only left DiskSnapshots unconfigured on every
#    manifest-armed cluster) and in the APPS namespace (the operator's
#    reconcile-time projection source — w2/033: without a seeded source, a
#    workspace namespace minted after this script ran never got the credential
#    and its backups died in CreateContainerConfigError). The operator copies it
#    from there into a disk's namespace while disk Jobs hold the shared key; the
#    script writes into no workspace's namespace. It runs from a copy, with an
#    env file of its own, and with kubectl, docker and age-keygen stubbed.
STUBS="$(mktemp -d)"
trap 'rm -rf "$STUBS"' EXIT
mkdir -p "$STUBS/bin" "$STUBS/repo/scripts/ops/lib"
cp "$SCRIPT" "$STUBS/repo/scripts/"
cp scripts/ops/lib/env-file.sh scripts/ops/lib/wasabi-root.sh "$STUBS/repo/scripts/ops/lib/"
mkdir "$STUBS/repo/scripts/lib"
cp scripts/lib/toolchains-path.sh "$STUBS/repo/scripts/lib/"
# STUB_AGE is the age Secret's private keys (it cannot be read with
# STUB_NO_READ), STUB_ROTATED its rotation time and STUB_MODE the operator's BEX_DISK_SNAPSHOT_KEYS. STUB_SECRETS, STUB_JOBS,
# STUB_APPS and STUB_CRONS are the items of a list.
cat >"$STUBS/bin/kubectl" <<'EOF_STUB'
#!/usr/bin/env bash
all="$*"
echo "$all" >>"$STUB_CALLS"
case "$all" in
  "get namespace "*) ;;
  *" get secret bex-disk-snapshot-age --ignore-not-found -o json")
    [ -z "${STUB_NO_READ:-}" ] || exit 1
    [ -n "${STUB_AGE:-}" ] || exit 0
    jq -cn --arg keys "$STUB_AGE" --arg rotated "${STUB_ROTATED:-}" '{data: {private: ($keys | @base64)},
      metadata: {annotations: (if $rotated == "" then {} else {"app.bex.co/disk-snapshot-age-rotated-at": $rotated} end)}}' ;;
  *" get secret bex-disk-snapshot -o json") echo '{"data":{"AWS_ACCESS_KEY_ID":"'"$(printf shared-id | base64)"'"}}' ;;
  "-n "*" get secret bex-disk-snapshot --ignore-not-found -o name") [ "$2" = "${STUB_NO_SOURCE:-}" ] || echo secret/bex-disk-snapshot ;;
  "-n bex-system get deployment bex-controller-manager -o json")
    [ -n "${STUB_MODE:-}" ] || exit 1
    jq -cn --arg mode "$STUB_MODE" --argjson updated "${STUB_UPDATED:-1}" '{metadata: {generation: 2},
      status: {observedGeneration: 2, updatedReplicas: $updated, replicas: 1},
      spec: {replicas: 1, template: {spec: {containers: [{env: [{name: "BEX_DISK_SNAPSHOT_KEYS", value: $mode}]}]}}}}' ;;
  "-n default get apps.app.bex.co -o json") [ -z "${STUB_NO_APPS:-}" ] || exit 1; echo '{"items":['"${STUB_APPS:-}"']}' ;;
  "get jobs -A "*) echo '{"items":['"${STUB_JOBS:-}"']}' ;;
  "get cronjobs -A "*) echo '{"items":['"${STUB_CRONS:-}"']}' ;;
  "get secrets -A --field-selector metadata.name="*" -o json")
    name="${all#*metadata.name=}"
    jq -c --arg name "${name% -o json}" '{items: map(select(.metadata.name == $name))}' <<<"[${STUB_SECRETS:-}]" ;;
  "delete --raw "*) [ "$3" != "${STUB_CONFLICT:-}" ] || exit 1; echo "$3 $(cat)" >>"$STUB_DELETED" ;;
  "get secrets -A "*"metadata.name=bex-disk-snapshot-age -l !app.bex.co/protected-from-tenant-mount")
    [ -z "${STUB_AGE_UNLABELED:-}" ] || printf '%s bex-disk-snapshot-age Opaque 1 9d\n' $STUB_AGE_UNLABELED ;;
  "-n "*" label secret "*) echo "$2/$5 $7" >>"$STUB_LABELED" ;;
  "get secrets -A "*metadata.name=bex-disk-snapshot) [ -z "${STUB_NO_LIST:-}" ] || exit 1
    printf '%s bex-disk-snapshot Opaque 3 9d\n' default tea-a tea-a-sandbox ;;
  "get secrets -A "*metadata.name=bex-disk-snapshot-age) printf '%s bex-disk-snapshot-age Opaque 1 9d\n' tea-b tea-a-sandbox tea-b-sandbox ;;
  "-n "*" create secret generic bex-disk-snapshot-age --from-file=private="*)
    keys="${all#*--from-file=private=}"
    paste -sd , - <"${keys%% *}" >"$STUB_PRIVATE"
    printf '{"metadata":{"namespace":"%s","name":"%s"}}\n' "$2" "$6" ;;
  "-n "*" create secret generic bex-disk-snapshot --from-env-file="*)
    env_file="${all#*--from-env-file=}"
    sed -n "s#^BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY=#$2 #p" "${env_file%% *}" >>"$STUB_RECIPIENTS"
    printf '{"metadata":{"namespace":"%s","name":"%s"}}\n' "$2" "$6" ;;
  "-n "*" create secret generic "*) printf '{"metadata":{"namespace":"%s","name":"%s"}}\n' "$2" "$6" ;;
  "apply -f -") jq -r '"\(.metadata.namespace)/\(.metadata.name)\(if .metadata.labels == {"app.bex.co/protected-from-tenant-mount":"true"} then "" else " UNLABELED" end)"' >>"$STUB_APPLIED" ;;
  "-n "*" patch secret "*" --type=merge --patch-file=/dev/stdin") jq -c --arg to "$2/$5" '{to: $to} + .' >>"$STUB_PATCHED" ;;
  "-n bex-system rollout restart deployment/bex-controller-manager" | \
    "-n bex-system rollout status deployment/bex-controller-manager "*) [ -z "${STUB_NO_ROLLOUT:-}" ] || exit 1 ;;
  "-n bex-system annotate secret bex-disk-snapshot-age --overwrite app.bex.co/disk-snapshot-age-rotated-at="*) ;;
  *) echo "stub kubectl: unexpected call: $*" >&2; exit 99 ;;
esac
EOF_STUB
# STUB_S3 is how S3 answers the calls `verify` needs refused: with an error code,
# with success (open), or not at all (lost). Terraform state is at TF_STATE_* when
# they are set, and no other region answers for it.
# STUB_IAM_KEYS is the write identity's key ids; STUB_REFUSED cannot write. An
# upload is read to its end, as the AWS CLI reads it: a stub that exits first can
# leave the writer a closed pipe, which fails the caller's pipeline under pipefail.
cat >"$STUBS/bin/docker" <<'EOF_STUB'
#!/usr/bin/env bash
echo "docker as $AWS_ACCESS_KEY_ID: $*" >>"$STUB_CALLS"
if [ -n "${STUB_S3:-}" ]; then
  case "$*" in *" s3 cp - "*) cat >/dev/null ;; esac
  case "$AWS_ACCESS_KEY_ID $*" in
    *bex-tfstate*)
      [[ "$* $AWS_DEFAULT_REGION" == *"--endpoint-url ${TF_STATE_ENDPOINT:-https://s3.example.test} "*" ${TF_STATE_REGION:-r}" ]] || STUB_S3=400 ;;
    "c "*" s3 cp "* | "c "*" s3 rm "*) ;;
    *) exit 0 ;;
  esac
  case "$STUB_S3" in
    open) exit 0 ;;
    lost) echo 'docker: Cannot connect to the Docker daemon at unix:///var/run/docker.sock.' >&2; exit 125 ;;
    *) echo "An error occurred ($STUB_S3) when calling the operation" >&2; exit 254 ;;
  esac
fi
case "$*" in
  *" list-access-keys "*) jq -cn --arg ids "${STUB_IAM_KEYS:-}" '{AccessKeyMetadata: ($ids | split(" ") | map(select(. != "") | {AccessKeyId: .}))}' ;;
  *" create-access-key "*) echo '{"AccessKey":{"AccessKeyId":"stub-id","SecretAccessKey":"stub-value"}}' ;;
  *" get-bucket-encryption "*) echo '{"ServerSideEncryptionConfiguration":{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"AES256"}}]}}' ;;
  *" list-objects-v2 "*) echo "${STUB_OBJECTS:-}" ;;
  *" s3 cp - "*) cat >/dev/null; [ "$AWS_ACCESS_KEY_ID" != "${STUB_REFUSED:-}" ] ;;
  *) echo '{"PolicyNames":[],"AttachedPolicies":[],"Groups":[],"AccessKeyMetadata":[]}' ;;
esac
EOF_STUB
# The recipient of AGE-SECRET-KEY-1NAME is age1name.
cat >"$STUBS/bin/age-keygen" <<'EOF_STUB'
#!/usr/bin/env bash
case "$1" in
  -y) sed -n 's/^AGE-SECRET-KEY-1//p' "$2" | tr '[:upper:]' '[:lower:]' | sed 's/^/age1/' ;;
  -o) printf '# public key: age1stub\nAGE-SECRET-KEY-1STUB\n' >"$2" ;;
esac
EOF_STUB
printf '#!/usr/bin/env bash\necho "python3 $*" >>"$STUB_CALLS"\nexec %q "$@"\n' "$(command -v python3)" >"$STUBS/bin/python3"
chmod +x "$STUBS"/bin/*

# seed <command> [ENV=VALUE ...]: sets $out, $rc, $labeled, the Secrets given
# a label in place, $applied, the namespace/name of every Secret applied, marked
# when it lacks the protected label, $deleted, $patched, $private, the private
# keys applied, $recipients, the age recipient in each write Secret applied,
# $calls and $env_file. No run may print a key.
seed() {
  local command="$1" file
  shift
  for file in applied labeled deleted patched private recipients calls; do : >"$STUBS/$file"; done
  rm -f "$STUBS/repo/.env"
  # One key is recorded already, so that a new value replaces one.
  (umask 077 && echo BEX_DISK_SNAPSHOT_SECRET_KEY=old-value >"$STUBS/operator.env")
  rc=0
  out="$(env -i PATH="$STUBS/bin:$PATH" HOME="$HOME" BEX_ENV_FILE="$STUBS/operator.env" BEX_RETRY_SECONDS=0 \
    STUB_APPLIED="$STUBS/applied" STUB_LABELED="$STUBS/labeled" STUB_DELETED="$STUBS/deleted" \
    STUB_PATCHED="$STUBS/patched" STUB_PRIVATE="$STUBS/private" STUB_RECIPIENTS="$STUBS/recipients" STUB_CALLS="$STUBS/calls" "$@" \
    bash "$STUBS/repo/scripts/disk-snapshot-secret.sh" "$command" 2>&1)" || rc=$?
  applied="$(LC_ALL=C sort "$STUBS/applied" | paste -sd ' ' -)"
  labeled="$(LC_ALL=C sort "$STUBS/labeled" | paste -sd ' ' -)"
  deleted="$(sed -E 's#^/api/v1/namespaces/([^/]*)/secrets/([^ ]*) .*#\1/\2#' "$STUBS/deleted" | LC_ALL=C sort | paste -sd ' ' -)"
  patched="$(cat "$STUBS/patched")"
  private="$(cat "$STUBS/private")"
  recipients="$(LC_ALL=C sort "$STUBS/recipients" | paste -sd ' ' -)"
  calls="$(cat "$STUBS/calls")"
  env_file="$(grep -v '=old-value$' "$STUBS/operator.env" || true)"
  [ ! -e "$STUBS/repo/.env" ] || fail "$command wrote .env, not the file BEX_ENV_FILE names"
  if grep -Eq 'AGE-SECRET-KEY|stub-value' <<<"$out$calls"; then fail "$command printed a key or passed one as an argument"; fi
}
# bex-api's read-only Secret is in bex-system alone, where no service runs.
write_copies="bex-system/bex-disk-snapshot bex-system/bex-disk-snapshot-read UNLABELED default/bex-disk-snapshot"
system_copies="bex-system/bex-disk-snapshot bex-system/bex-disk-snapshot-read UNLABELED"
all_copies="bex-system/bex-disk-snapshot bex-system/bex-disk-snapshot-age bex-system/bex-disk-snapshot-read UNLABELED default/bex-disk-snapshot"
root=(AWS_ACCESS_KEY_ID=a AWS_SECRET_ACCESS_KEY=b BEX_DISK_SNAPSHOT_ENDPOINT=https://s3.example.test BEX_DISK_SNAPSHOT_REGION=r)
# Both credentials, and a cluster that already holds an age key.
pair=(BEX_DISK_SNAPSHOT_ACCESS_KEY=a BEX_DISK_SNAPSHOT_SECRET_KEY=b BEX_DISK_SNAPSHOT_READ_ACCESS_KEY=c
  BEX_DISK_SNAPSHOT_READ_SECRET_KEY=d STUB_AGE=AGE-SECRET-KEY-1TEST)

# age private keys, as the stubbed age-keygen makes them
stub=AGE-SECRET-KEY-1STUB
old=AGE-SECRET-KEY-1OLD
two_keys=$'AGE-SECRET-KEY-1NEW\nAGE-SECRET-KEY-1OLD'

seed provision "${root[@]}"
if [ "$rc" = 0 ] && [ "$applied" = "$all_copies" ] && [ "$private" = "$stub" ] && [ "$recipients" = "bex-system age1stub default age1stub" ]; then
  pass "provision installs the age private key in bex-system alone, and the S3 credential there and in the apps namespace"
else
  fail "provision (exit $rc) applied '$applied', want '$all_copies': $out"
fi
seed install "${pair[@]}"
if [ "$rc" = 0 ] && [ "$applied" = "$write_copies" ] && [ -z "$labeled$deleted" ]; then
  pass "install rotates the operator Secret in the same namespaces and removes no copy"
else
  fail "install (exit $rc) applied '$applied', want '$write_copies', labeled '$labeled', deleted '$deleted': $out"
fi
seed install "${pair[@]}" STUB_MODE=workspace
if [ "$rc" = 0 ] && [ "$applied" = "$system_copies" ]; then
  pass "install leaves the apps namespace out once disk Jobs hold workspace keys"
else
  fail "install (exit $rc) applied '$applied', want '$system_copies': $out"
fi
disk_app='{"metadata":{},"spec":{"disk":{"name":"data"}}}'
purging_app='{"metadata":{"annotations":{"app.bex.co/disk-snapshots":"uid"}},"spec":{}}'
for kept_by in "STUB_APPS=$disk_app" "STUB_APPS=$purging_app" STUB_NO_APPS=1; do
  seed install "${pair[@]}" STUB_MODE=workspace "$kept_by"
  if [ "$rc" = 0 ] && [ "$applied" = "$write_copies" ]; then
    pass "install keeps the apps namespace's credential for a disk there (${kept_by%%=*})"
  else
    fail "install with $kept_by (exit $rc) applied '$applied', want '$write_copies': $out"
  fi
done
# A checkout whose .env is from before a rotation, or from before the recipient
# left it.
seed install "${pair[@]}" STUB_AGE="$two_keys" BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY=age1old
[ "$rc" = 0 ] && [ "$recipients" = "bex-system age1new default age1new" ] && pass "install takes the recipient from the newest installed key, not from .env" ||
  fail "install with a stale recipient (exit $rc) installed '$recipients': $out"
seed install "${pair[@]}" STUB_AGE=
[ "$rc" != 0 ] && [ -z "$applied" ] && pass "install refuses when there is no age key" ||
  fail "install without an age key (exit $rc) applied '$applied': $out"
for command in install provision rotate; do
  seed "$command" "${root[@]}" "${pair[@]}" STUB_NO_READ=1
  [ "$rc" != 0 ] && [ -z "$applied$patched" ] && ! grep -q create-access-key <<<"$calls" &&
    pass "$command changes nothing when the age Secret cannot be read" ||
    fail "$command without the age Secret (exit $rc) applied '$applied': $out"
done
seed provision "${root[@]}" "${pair[@]}" STUB_AGE="$two_keys" STUB_IAM_KEYS="a c" BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY=age1old
if [ "$rc" = 0 ] && [ "$applied" = "$write_copies" ] && [ "$recipients" = "bex-system age1new default age1new" ] &&
   [ "$(cut -d= -f1 "$STUBS/operator.env" | LC_ALL=C sort | paste -sd ' ' -)" = "BEX_DISK_SNAPSHOT_ACCESS_KEY BEX_DISK_SNAPSHOT_READ_ACCESS_KEY BEX_DISK_SNAPSHOT_READ_SECRET_KEY BEX_DISK_SNAPSHOT_SECRET_KEY" ]; then
  pass "provision takes the recipient from the installed key, and records the credentials alone in .env"
else
  fail "provision with a stale recipient (exit $rc) applied '$applied': $out"
fi
seed provision "${root[@]}" "${pair[@]}" STUB_IAM_KEYS=newer-id
[ "$rc" != 0 ] && [ -z "$applied" ] && pass "provision refuses an S3 key that was replaced" ||
  fail "provision with a replaced S3 key (exit $rc) applied '$applied': $out"
seed install "${pair[@]}" STUB_AGE_UNLABELED="default tea-b tea-b-sandbox"
want="default/bex-disk-snapshot-age app.bex.co/protected-from-tenant-mount=true tea-b/bex-disk-snapshot-age app.bex.co/protected-from-tenant-mount=true"
if [ "$rc" = 0 ] && [ "$applied" = "$write_copies" ] && [ "$labeled" = "$want" ]; then
  pass "install labels the age Secrets that lack the label and rewrites none"
else
  fail "install (exit $rc) labeled '$labeled', want '$want'; applied '$applied': $out"
fi
grep -q 'sandbox namespaces holding a copy, which none needs: 2$' <<<"$out" \
  && pass "install counts the sandbox namespaces that hold either Secret" \
  || fail "install should count 2 sandbox namespaces holding a copy: $out"
seed install "${pair[@]}" STUB_NO_LIST=1
if [ "$rc" = 0 ] && [ "$applied" = "$write_copies" ] && grep -q 'sandbox copies are not counted' <<<"$out"; then
  pass "install succeeds, and says so, when it cannot count them"
else
  fail "install (exit $rc) should only note an uncounted sandbox copy: $out"
fi

# 2c. No namespace bex-api can read Secrets in is given the age private key.
rbac="$(yq -o=json -I=0 'select(.kind == "Role" or .kind == "ClusterRole" or .kind == "RoleBinding" or .kind == "ClusterRoleBinding")' \
  deploy/gitops/base/*.yaml lego/operator/config/api/rbac.yaml | jq -s .)"
# bex_api_reads <namespace> <secret>, by the committed RBAC
bex_api_reads() {
  jq -e --arg ns "$1" --arg secret "$2" -f scripts/lib/bex-api-reads.jq <<<"$rbac" >/dev/null || {
    [ "$?" = 1 ] || fail "could not evaluate the committed RBAC"
    return 1
  }
}
if bex_api_reads default bex-disk-snapshot && bex_api_reads tea-a bex-disk-snapshot && ! bex_api_reads tea-a-sandbox bex-disk-snapshot; then
  pass "the manifests let bex-api read Secrets in the apps namespace and a workspace's"
else
  fail "the committed RBAC no longer reads as this check expects"
fi
seed provision "${root[@]}"
for copy in $applied; do
  [ "${copy#*/}" = bex-disk-snapshot-age ] || continue
  if bex_api_reads "${copy%/*}" bex-disk-snapshot-age; then
    fail "provision puts the age private key in ${copy%/*}, where bex-api can read Secrets"
  else
    pass "provision puts the age private key in ${copy%/*}, where bex-api cannot read it"
  fi
done

# --- rotate: the old private key stays until no snapshot needs it ---
seed rotate STUB_AGE="$old"
if [ "$rc" = 0 ] && [ "$applied" = bex-system/bex-disk-snapshot-age ] && [ "$private" = "$stub,$old" ] &&
   [ "$(jq -r '.to + " " + .stringData.BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY' <<<"$patched" | paste -sd ' ' -)" = "bex-system/bex-disk-snapshot age1stub default/bex-disk-snapshot age1stub" ] &&
   [ -z "$env_file" ] &&
   [ "$(grep -Eo 'create secret|patch secret|rollout restart|annotate' <<<"$calls" | uniq | paste -sd , -)" = "create secret,patch secret,rollout restart,annotate" ]; then
  pass "rotate keeps the old private key behind the new one, then moves the operator to the new recipient"
else
  fail "rotate (exit $rc) applied '$applied' and patched '$patched': $out"
fi
seed rotate STUB_AGE="$two_keys"
if [ "$rc" = 0 ] && [ -z "$applied" ] && [ "$(jq -r '.to + " " + .stringData.BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY' <<<"$patched" | paste -sd ' ' -)" = \
     "bex-system/bex-disk-snapshot age1new default/bex-disk-snapshot age1new" ] && grep -q annotate <<<"$calls"; then
  pass "rotate goes on where an earlier one stopped, with the key that one made"
else
  fail "rotate over an interrupted one (exit $rc) applied '$applied' and patched '$patched': $out"
fi
seed rotate STUB_AGE="$old" STUB_NO_SOURCE=default
[ "$rc" = 0 ] && [ "$(jq -r .to <<<"$patched")" = bex-system/bex-disk-snapshot ] && pass "rotate installs the recipient where the S3 credential is" ||
  fail "rotate without a copy in the apps namespace (exit $rc) patched '$patched': $out"
seed rotate STUB_AGE="$two_keys" STUB_ROTATED=2026-12-01T12:00:00Z
[ "$rc" != 0 ] && [ -z "$applied$patched" ] && pass "rotate refuses while an earlier rotation is unfinished" ||
  fail "rotate over an unfinished rotation (exit $rc) applied '$applied': $out"
seed rotate
[ "$rc" != 0 ] && [ -z "$applied$patched" ] && pass "rotate refuses when there is no key" ||
  fail "rotate without a key (exit $rc) applied '$applied': $out"
seed rotate STUB_AGE="$old" DRY_RUN=1
[ "$rc" = 0 ] && [ -z "$applied$patched$env_file" ] && pass "rotate changes nothing with DRY_RUN=1" ||
  fail "rotate DRY_RUN (exit $rc) applied '$applied': $out"
seed rotate STUB_AGE="$old" STUB_NO_ROLLOUT=1
[ "$rc" != 0 ] && ! grep -q annotate <<<"$calls" && pass "rotate records no rotation the operator did not take" ||
  fail "rotate with a failed rollout (exit $rc): $calls"

object() { printf '{"Key":"disks/tea-a/web/%s.tar.gz.age","LastModified":"%s"}' "$1" "$1"; }
cron() { printf '{"spec":{"jobTemplate":{"spec":{"template":{"spec":{"containers":[{"env":[{"name":"AGE_PUBLIC_KEY","value":"%s"}]}]}}}}}}' "$1"; }
finish=("${pair[@]}" BEX_DISK_SNAPSHOT_ENDPOINT=https://s3.example.test BEX_DISK_SNAPSHOT_REGION=r
  STUB_AGE="$two_keys" STUB_ROTATED=2026-12-01T12:00:00Z)
fresh="{\"Contents\":[$(object 2026-12-03T02:00:00+00:00),{\"Key\":\"disks/tea-a/web/last-failure-read\",\"LastModified\":\"2026-11-01T02:00:00Z\"}]}"
for empty in "$fresh" ""; do
  seed rotate-finish "${finish[@]}" STUB_CRONS="$(cron age1new)" STUB_OBJECTS="$empty"
  if [ "$rc" = 0 ] && [ "$(jq -r '.to + " " + .stringData.private' <<<"$patched")" = "bex-system/bex-disk-snapshot-age AGE-SECRET-KEY-1NEW" ] &&
     [ "$(jq -c '.metadata.annotations' <<<"$patched")" = '{"app.bex.co/disk-snapshot-age-rotated-at":null,"app.bex.co/disk-snapshot-binding":"required","kubectl.kubernetes.io/last-applied-configuration":null}' ]; then
    pass "rotate-finish drops the old private key once no snapshot needs it, and requires snapshots to name their disk${empty:+ (snapshots left)}"
  else
    fail "rotate-finish (exit $rc) patched '$patched': $out"
  fi
done
# The night after the rotation can still have used the old recipient.
for refused in "STUB_OBJECTS={\"Contents\":[$(object 2026-11-30T02:00:00Z)]}" "STUB_OBJECTS={\"Contents\":[$(object 2026-12-02T02:00:00Z)]}" \
  "STUB_CRONS=$(cron age1old)" STUB_ROTATED=; do
  seed rotate-finish "${finish[@]}" STUB_CRONS="$(cron age1new)" STUB_OBJECTS="$fresh" "$refused"
  [ "$rc" != 0 ] && [ -z "$patched" ] && pass "rotate-finish keeps the old key with ${refused:0:70}" ||
    fail "rotate-finish with $refused (exit $rc) patched '$patched': $out"
done
seed rotate-finish "${finish[@]}" STUB_AGE=AGE-SECRET-KEY-1NEW
[ "$rc" = 0 ] && [ -z "$patched" ] && pass "rotate-finish has nothing to do with one key" || fail "rotate-finish with one key (exit $rc): $out"

# The operator reads how far a rotation is from the same annotations, and allows
# the same day after it.
contract="$(grep -Eo '"app.bex.co/disk-snapshot-[a-z-]+"|diskAgeRotationSettles = .*' lego/operator/internal/controller/disk_restore_key.go | tr -d '"' | LC_ALL=C sort | paste -sd , -)"
written="$(sed -nE 's/^(ROTATED_AT|BINDING)=//p; s/^ROTATION_SETTLES=86400$/diskAgeRotationSettles = 24 * time.Hour/p' "$SCRIPT" | LC_ALL=C sort | paste -sd , -)"
[ -n "$written" ] && [ "$written" = "$contract" ] && pass "the operator and the script agree on what a rotation writes" ||
  fail "a rotation writes '$written' and the operator reads '$contract'"

# --- rotate-s3 replaces the shared key and revokes it last ---
s3=("${pair[@]}" "${root[@]}" STUB_IAM_KEYS=shared-id)
seed rotate-s3 "${s3[@]}" STUB_MODE=workspace
if [ "$rc" = 0 ] && [ "$applied" = bex-system/bex-disk-snapshot ] && [ "$env_file" = $'BEX_DISK_SNAPSHOT_SECRET_KEY=stub-value\nBEX_DISK_SNAPSHOT_ACCESS_KEY=stub-id' ] &&
   [ "$(grep -Eo 'create-access-key|s3 cp|apply -f|delete-access-key .*' <<<"$calls" | paste -sd , -)" = \
     "create-access-key,s3 cp,apply -f,delete-access-key --user-name bex-disk-snapshot --access-key-id shared-id" ]; then
  pass "rotate-s3 installs a key that works, then revokes the old one"
else
  fail "rotate-s3 (exit $rc) applied '$applied': $out $calls"
fi
# secret <namespace> <name> [key id] [owner]
secret() {
  jq -cn --arg ns "$1" --arg name "$2" --arg id "${3:-}" --arg owner "${4:-}" '{metadata: {namespace: $ns, name: $name, uid: ("uid-" + $ns), resourceVersion: "7",
    annotations: (if $owner == "" then {} else {"app.bex.co/backup-credential-workspace": $owner} end)},
    data: (if $id == "" then {private: "eA=="} else {AWS_ACCESS_KEY_ID: ($id | @base64), AWS_SECRET_ACCESS_KEY: ("stub-value" | @base64)} end)}'
}
for refused in STUB_MODE= STUB_IAM_KEYS=another-id "STUB_IAM_KEYS=shared-id second-id" STUB_REFUSED=stub-id DRY_RUN=1 \
  "STUB_SECRETS=$(secret tea-a bex-disk-snapshot shared-id)"; do
  seed rotate-s3 "${s3[@]}" STUB_MODE=workspace "$refused"
  [ -z "$applied$env_file" ] && ! grep -q 'delete-access-key .*shared-id' <<<"$calls" &&
    [ "$(grep -c create-access-key <<<"$calls")" = "$(grep -c delete-access-key <<<"$calls")" ] && pass "rotate-s3 revokes nothing with $refused" ||
    fail "rotate-s3 with $refused (exit $rc) applied '$applied': $out"
done

# --- verify passes only on S3's own refusal ---
# verify_case <what it shows> <exit> <PASS lines> <FAIL lines> [ENV=VALUE ...]
verify_case() {
  local what="$1" want="$2 $3 $4"
  shift 4
  seed verify "${pair[@]}" BEX_DISK_SNAPSHOT_ENDPOINT=https://s3.example.test BEX_DISK_SNAPSHOT_REGION=r "$@"
  if [ "$rc $(grep -c '^PASS' <<<"$out") $(grep -c '^FAIL  deny ' <<<"$out")" = "$want" ]; then
    pass "verify $what"
  else
    fail "verify $what: exit $rc, want exit, passed and refused-check failures '$want': $out"
  fi
}
verify_case "passes when S3 refuses what it must" 0 7 0 STUB_S3=AccessDenied
verify_case "fails each check S3 allows" 1 2 5 STUB_S3=open
verify_case "fails each check that got no answer from S3" 1 2 5 STUB_S3=lost
verify_case "fails each check S3 failed for another reason" 1 2 5 STUB_S3=InternalError
verify_case "takes a concealed bucket as a refusal for Terraform state alone" 1 4 3 STUB_S3=NoSuchBucket
verify_case "asks for Terraform state where it is kept" 0 7 0 STUB_S3=AccessDenied \
  TF_STATE_ENDPOINT=https://state.example.test TF_STATE_REGION=state

# --- retire-copies deletes the shared copies and no workspace's own key ---
job() { printf '{"metadata":{"namespace":"%s"},"status":{"conditions":[%s]}}' "$1" "${2:-}"; }
held="$({
  secret bex-system bex-disk-snapshot-age
  secret bex-system bex-disk-snapshot shared-id
  secret default bex-disk-snapshot-age
  secret default bex-disk-snapshot shared-id
  secret tea-a bex-disk-snapshot-age
  secret tea-a bex-disk-snapshot shared-id
  secret tea-b bex-disk-snapshot minted-id tea-b
  secret tea-c bex-disk-snapshot revoked-id
  secret tea-d bex-disk-snapshot
  secret tea-e-sandbox bex-disk-snapshot-age
  secret monitoring bex-disk-snapshot shared-id
} | paste -sd , -)"
retired="default/bex-disk-snapshot default/bex-disk-snapshot-age tea-a/bex-disk-snapshot tea-a/bex-disk-snapshot-age tea-c/bex-disk-snapshot tea-e-sandbox/bex-disk-snapshot-age"
seed retire-copies STUB_MODE=workspace STUB_SECRETS="$held" STUB_JOBS="$(job tea-a '{"type":"Complete","status":"True"}')"
if [ "$rc" = 0 ] && [ "$deleted" = "$retired" ] &&
   grep -qx '/api/v1/namespaces/tea-a/secrets/bex-disk-snapshot {"apiVersion":"v1","kind":"DeleteOptions","preconditions":{"uid":"uid-tea-a","resourceVersion":"7"}}' "$STUBS/deleted"; then
  pass "retire-copies deletes the shared copies, as they were read, and keeps a workspace's own key"
else
  fail "retire-copies (exit $rc) deleted '$deleted', want '$retired': $out"
fi
seed retire-copies STUB_MODE=workspace STUB_SECRETS="$held" DRY_RUN=1
[ "$rc" = 0 ] && [ -z "$deleted" ] && [ "$(grep -c '^DRY_RUN: would delete' <<<"$out")" = 6 ] &&
  pass "retire-copies names what it would delete with DRY_RUN=1" || fail "retire-copies DRY_RUN (exit $rc) deleted '$deleted': $out"
seed retire-copies STUB_MODE=workspace STUB_SECRETS="$held" STUB_JOBS="$(job tea-a)" STUB_APPS="$disk_app"
[ "$rc" = 1 ] && [ "$deleted" = "default/bex-disk-snapshot-age tea-c/bex-disk-snapshot tea-e-sandbox/bex-disk-snapshot-age" ] &&
  pass "retire-copies skips a namespace with a disk Job running and the credential a disk in the apps namespace uses" ||
  fail "retire-copies around running Jobs (exit $rc) deleted '$deleted': $out"
seed retire-copies STUB_MODE=workspace STUB_SECRETS="$held" STUB_CONFLICT=/api/v1/namespaces/tea-c/secrets/bex-disk-snapshot
[ "$rc" = 1 ] && ! grep -q tea-c <<<"$deleted" && pass "retire-copies says when a copy changed under it" ||
  fail "retire-copies with a conflict (exit $rc) deleted '$deleted': $out"
for off in STUB_MODE= STUB_MODE=shared STUB_UPDATED=0; do
  seed retire-copies STUB_MODE=workspace STUB_SECRETS="$held" "$off"
  [ "$rc" != 0 ] && [ -z "$deleted" ] && grep -q 'BEX_DISK_SNAPSHOT_KEYS=workspace' <<<"$out" &&
    pass "retire-copies refuses while disk Jobs may hold the shared key ($off)" ||
    fail "retire-copies with $off (exit $rc) deleted '$deleted': $out"
done

# 2b. The write Secret must carry the age RECIPIENT beside the AWS pair — the
#     manager arms BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY through it.
if grep -q "printf 'BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY=%s" "$SCRIPT"; then
  pass "operator Secret carries the age recipient the manager secretKeyRef reads"
else
  fail "operator Secret must include BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY for the manager secretKeyRef"
fi

# 3. age-keygen writes comment lines above the key; storing the file makes the
#    restore fail with "malformed secret key: mixed case".
if grep -q "grep -o 'AGE-SECRET-KEY-\[A-Z0-9\]\*'" "$SCRIPT"; then
  pass "age Secret stores the bare key, not the keygen file"
else
  fail "age Secret must hold only the AGE-SECRET-KEY line"
fi

if [ "$failures" -ne 0 ]; then
  echo "error: $failures check(s) failed" >&2
  exit 1
fi
echo "all checks passed"
