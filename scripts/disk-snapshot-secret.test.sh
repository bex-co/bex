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
               BEX_DISK_SNAPSHOT_READ_ACCESS_KEY BEX_DISK_SNAPSHOT_READ_SECRET_KEY \
               BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY; do
  args=(env DRY_RUN=1)
  for v in BEX_DISK_SNAPSHOT_ACCESS_KEY BEX_DISK_SNAPSHOT_SECRET_KEY \
           BEX_DISK_SNAPSHOT_READ_ACCESS_KEY BEX_DISK_SNAPSHOT_READ_SECRET_KEY \
           BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY; do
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
  BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY=age1test bash "$SCRIPT" install 2>&1 || true)"
grep -q 'DRY_RUN: would install' <<<"$out" \
  && pass "DRY_RUN reports without touching the cluster" \
  || fail "DRY_RUN should report the Secrets it would install"

# --- the two IAM policies must stay least-privilege ---
# The operator writes and deletes; bex-api must be able to do NEITHER. A policy
# edit that hands bex-api PutObject or DeleteObject is exactly the mistake this
# separation exists to prevent, and it would not show up in any Go test.
read_policy=infra/wasabi/disk-snapshot-read-s3-policy.json
write_policy=infra/wasabi/disk-snapshot-s3-policy.json

for verb in s3:PutObject s3:DeleteObject s3:AbortMultipartUpload; do
  if jq -e --arg v "$verb" '[.Statement[].Action[]] | index($v)' "$read_policy" >/dev/null 2>&1; then
    fail "read-only policy grants $verb — bex-api must never write or delete"
  else
    pass "read-only policy withholds $verb"
  fi
done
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
# 2a. The Job runs beside its App (ADR043 D8). Three destinations are all
#    load-bearing: bex-system (the manager manifest's secretKeyRef reads the
#    age recipient from it — w2/m86: tenant-only left DiskSnapshots
#    unconfigured on every manifest-armed cluster), the APPS namespace (the
#    operator's reconcile-time projection source — w2/033: without a seeded
#    source, a workspace namespace minted after this script ran never got the
#    credential and its backups died in CreateContainerConfigError), and every
#    existing hosting namespace `tea-*` (immediate coverage + rotation repair).
#    A `<ws>-sandbox` namespace runs no Job and gets neither Secret. The script
#    runs from a copy, because provision writes .env beside it, with kubectl,
#    docker and age-keygen stubbed.
STUBS="$(mktemp -d)"
trap 'rm -rf "$STUBS"' EXIT
mkdir -p "$STUBS/bin" "$STUBS/repo/scripts"
cp "$SCRIPT" "$STUBS/repo/scripts/"
cat >"$STUBS/bin/kubectl" <<'EOF_STUB'
#!/usr/bin/env bash
case "$*" in
  "get namespace "*) ;;
  "get ns "*) printf '%s\n' bex-system default kube-system tea-a tea-a-sandbox tea-b tea-b-sandbox ;;
  *" get secret bex-disk-snapshot-age "*) exit 1 ;;
  "get secrets -A "*"metadata.name=bex-disk-snapshot-age -l !app.bex.co/protected-from-tenant-mount")
    [ -z "${STUB_AGE_UNLABELED:-}" ] || printf '%s bex-disk-snapshot-age Opaque 1 9d\n' $STUB_AGE_UNLABELED ;;
  "-n "*" label secret "*) echo "$2/$5 $7" >>"$STUB_LABELED" ;;
  "get secrets -A "*metadata.name=bex-disk-snapshot) [ -z "${STUB_NO_LIST:-}" ] || exit 1
    printf '%s bex-disk-snapshot Opaque 3 9d\n' default tea-a tea-a-sandbox ;;
  "get secrets -A "*metadata.name=bex-disk-snapshot-age) printf '%s bex-disk-snapshot-age Opaque 1 9d\n' tea-b tea-a-sandbox tea-b-sandbox ;;
  "-n "*" create secret generic "*) printf '{"metadata":{"namespace":"%s","name":"%s"}}\n' "$2" "$6" ;;
  "apply -f -") jq -r '"\(.metadata.namespace)/\(.metadata.name)\(if .metadata.labels == {"app.bex.co/protected-from-tenant-mount":"true"} then "" else " UNLABELED" end)"' >>"$STUB_APPLIED" ;;
  *) echo "stub kubectl: unexpected call: $*" >&2; exit 99 ;;
esac
EOF_STUB
cat >"$STUBS/bin/docker" <<'EOF_STUB'
#!/usr/bin/env bash
case "$*" in
  *" create-access-key "*) echo '{"AccessKey":{"AccessKeyId":"stub-id","SecretAccessKey":"stub-value"}}' ;;
  *" get-bucket-encryption "*) echo '{"ServerSideEncryptionConfiguration":{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"AES256"}}]}}' ;;
  *) echo '{"PolicyNames":[],"AttachedPolicies":[],"Groups":[],"AccessKeyMetadata":[]}' ;;
esac
EOF_STUB
cat >"$STUBS/bin/age-keygen" <<'EOF_STUB'
#!/usr/bin/env bash
printf '# public key: age1stub\nAGE-SECRET-KEY-1STUB\n' >"$2"
EOF_STUB
chmod +x "$STUBS"/bin/*

# seed <command> [ENV=VALUE ...]: sets $out, $rc, $labeled, the Secrets given
# a label in place, and $applied, the namespace/name of every Secret applied,
# marked when it lacks the protected label.
seed() {
  local command="$1"
  shift
  : >"$STUBS/applied"
  : >"$STUBS/labeled"
  rc=0
  out="$(env -i PATH="$STUBS/bin:$PATH" HOME="$HOME" BEX_ENV_FILE=/dev/null STUB_APPLIED="$STUBS/applied" STUB_LABELED="$STUBS/labeled" "$@" \
    bash "$STUBS/repo/scripts/disk-snapshot-secret.sh" "$command" 2>&1)" || rc=$?
  applied="$(LC_ALL=C sort "$STUBS/applied" | paste -sd ' ' -)"
  labeled="$(LC_ALL=C sort "$STUBS/labeled" | paste -sd ' ' -)"
}
# bex-api's read-only Secret is in bex-system alone, where no service runs.
write_copies="bex-system/bex-disk-snapshot bex-system/bex-disk-snapshot-read UNLABELED default/bex-disk-snapshot tea-a/bex-disk-snapshot tea-b/bex-disk-snapshot"
all_copies="bex-system/bex-disk-snapshot bex-system/bex-disk-snapshot-age bex-system/bex-disk-snapshot-read UNLABELED default/bex-disk-snapshot default/bex-disk-snapshot-age tea-a/bex-disk-snapshot tea-a/bex-disk-snapshot-age tea-b/bex-disk-snapshot tea-b/bex-disk-snapshot-age"
pair=(BEX_DISK_SNAPSHOT_ACCESS_KEY=a BEX_DISK_SNAPSHOT_SECRET_KEY=b BEX_DISK_SNAPSHOT_READ_ACCESS_KEY=c
  BEX_DISK_SNAPSHOT_READ_SECRET_KEY=d BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY=age1test)

seed provision AWS_ACCESS_KEY_ID=a AWS_SECRET_ACCESS_KEY=b \
  BEX_DISK_SNAPSHOT_ENDPOINT=https://s3.example.test BEX_DISK_SNAPSHOT_REGION=r
if [ "$rc" = 0 ] && [ "$applied" = "$all_copies" ]; then
  pass "provision installs both Secrets in bex-system, the apps namespace and every hosting namespace only"
else
  fail "provision (exit $rc) applied '$applied', want '$all_copies': $out"
fi
seed install "${pair[@]}"
if [ "$rc" = 0 ] && [ "$applied" = "$write_copies" ] && [ -z "$labeled" ]; then
  pass "install rotates the operator Secret in the same namespaces"
else
  fail "install (exit $rc) applied '$applied', want '$write_copies', labeled '$labeled': $out"
fi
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
