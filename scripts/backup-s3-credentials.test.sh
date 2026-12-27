#!/usr/bin/env bash
# Guards for scripts/backup-s3-credentials.sh (ADR050 §3): every backup Secret
# it installs or keeps carries the label the operator reads to refuse a service
# or job that names it. Offline: kubectl and docker are stubs, and the script
# runs from a copy, so it never reads this checkout's .env.
set -euo pipefail
cd "$(dirname "$0")/.."

failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1" >&2; failures=$((failures + 1)); }

STUBS="$(mktemp -d)"
trap 'rm -rf "$STUBS"' EXIT
mkdir -p "$STUBS/bin" "$STUBS/repo/scripts/ops/lib" "$STUBS/repo/infra"
cp scripts/backup-s3-credentials.sh "$STUBS/repo/scripts/"
cp scripts/ops/lib/require-bash.sh "$STUBS/repo/scripts/ops/lib/"
cp -R infra/wasabi "$STUBS/repo/infra/"

# Every writer Secret exists and holds the key STUB_INSTALLED names; unset, none
# exists.
cat >"$STUBS/bin/kubectl" <<'EOF_STUB'
#!/usr/bin/env bash
echo "$*" >>"$STUB_CALLS"
case "$*" in
  "get secrets -A "*) echo '{"items":[]}' ;;
  *" get secret "*" -o name") [ -z "${STUB_INSTALLED:-}" ] || echo "secret/$5" ;;
  *" get secret "*" -o json") [ -z "${STUB_INSTALLED:-}" ] ||
    jq -cn --arg id "$STUB_INSTALLED" '{data:{AWS_ACCESS_KEY_ID:($id|@base64),AWS_SECRET_ACCESS_KEY:("kept"|@base64)}}' ;;
  *" label secret "*) ;;
  "create -f -") cat >"$STUB_WRITTEN" ;;
  *" patch secret "*) cat >"$STUB_WRITTEN" ;;
  *) echo "stub kubectl: unexpected call: $*" >&2; exit 99 ;;
esac
EOF_STUB
# Wasabi, for a scoped writer: it puts, lists and deletes, and reads nothing.
cat >"$STUBS/bin/docker" <<'EOF_STUB'
#!/usr/bin/env bash
case "$AWS_ACCESS_KEY_ID $*" in
  "root "*" list-access-keys "*) echo '{"AccessKeyMetadata":[{"AccessKeyId":"active","Status":"Active"}]}' ;;
  "root "*" create-access-key "*) echo minted >>"$STUB_CALLS"; echo '{"AccessKey":{"AccessKeyId":"minted","SecretAccessKey":"stub-value"}}' ;;
  "root "*) echo '{"PolicyNames":[],"AttachedPolicies":[],"Groups":[]}' ;;
  *" head-object "* | *" list-users "*) echo 'An error occurred (AccessDenied)' >&2; exit 254 ;;
esac
EOF_STUB
chmod +x "$STUBS"/bin/*

# run <command> [store] [ENV=VALUE ...]: sets $rc and $out, $calls, the kubectl
# calls and any key minted, and $written, the Secret document sent.
run() {
  local args=("$1")
  shift
  if [ "$#" -gt 0 ] && [[ "$1" != *=* ]]; then args+=("$1"); shift; fi
  : >"$STUBS/calls"
  : >"$STUBS/written"
  rc=0
  out="$(env -i PATH="$STUBS/bin:$PATH" HOME="$HOME" STUB_CALLS="$STUBS/calls" STUB_WRITTEN="$STUBS/written" \
    TF_STATE_ACCESS_KEY=root TF_STATE_SECRET_KEY=root-value TF_STATE_ENDPOINT=https://s3.example.test \
    TF_STATE_REGION=r BACKUP_READER_CREDS_FILE="$STUBS/readers" "$@" \
    bash "$STUBS/repo/scripts/backup-s3-credentials.sh" "${args[@]}" 2>&1)" || rc=$?
  calls="$(cat "$STUBS/calls")"
  written="$(cat "$STUBS/written")"
}
LABEL=app.bex.co/protected-from-tenant-mount
written_labels='{"app.kubernetes.io/managed-by":"backup-s3-credentials","app.bex.co/protected-from-tenant-mount":"true"}'
labels() { jq -c '.metadata.labels' <<<"$written"; }

run provision keyvalue
if [ "$rc" = 0 ] && grep -qx 'create -f -' <<<"$calls" && [ "$(labels)" = "$written_labels" ] &&
   [ "$(jq -r '.stringData.AWS_ACCESS_KEY_ID' <<<"$written")" = minted ]; then
  pass "a new backup Secret is created with the label"
else
  fail "provision keyvalue (exit $rc) wrote labels '$(labels)': $out"
fi

run provision bex-db STUB_INSTALLED=earlier
if [ "$rc" = 0 ] && grep -q -- '^-n bex-system patch secret bex-db-backup-s3 ' <<<"$calls" && [ "$(labels)" = "$written_labels" ]; then
  pass "rotating a backup Secret adds the label"
else
  fail "provision bex-db (exit $rc) wrote labels '$(labels)': $out"
fi

for store in keyvalue/bex-kv-backup-s3 tenant-postgres/bex-db-backup-s3; do
  # A tenant Postgres key also reads, which this stub's writer cannot, so its
  # verification fails after the label is on.
  run provision "${store%/*}" STUB_INSTALLED=active
  if grep -qx -- "-n default label secret ${store#*/} --overwrite $LABEL=true" <<<"$calls" &&
     ! grep -qx minted <<<"$calls" && [ -z "$written" ]; then
    pass "a ${store%/*} Secret whose key stays gets the label in place"
  else
    fail "provision ${store%/*} with an active key (exit $rc) called: $calls"
  fi
done

run provision prometheus
if [ "$rc" = 0 ] && [ "$(jq -r '.metadata.namespace + "/" + .metadata.name' <<<"$written")" = monitoring/prometheus-backup-s3 ] &&
   [ "$(jq -r '.stringData | [.S3_ENDPOINT, .S3_BUCKET, .AWS_DEFAULT_REGION] | join(" ")' <<<"$written")" = "https://s3.example.test bex-tfstate r" ] &&
   grep -q '^BEX_BACKUP_READER_PROMETHEUS_ACCESS_KEY_ID=' "$STUBS/readers"; then
  pass "the prometheus store installs its writer in monitoring, with the endpoint the CronJob reads, and records a reader"
else
  fail "provision prometheus (exit $rc) wrote '$(jq -c '.metadata' <<<"$written")': $out"
fi

# .env's TF_STATE_* key may be scoped to the bucket; an exported AWS_* pair is
# the one that administers IAM.
run provision prometheus TF_STATE_ACCESS_KEY=scoped AWS_ACCESS_KEY_ID=root AWS_SECRET_ACCESS_KEY=root-value
if [ "$rc" = 0 ] && grep -qx minted <<<"$calls"; then
  pass "an exported AWS_* key administers IAM in place of .env's TF_STATE_* key"
else
  fail "provision prometheus with an exported AWS_* key (exit $rc): $out"
fi

run revoke-legacy STUB_INSTALLED=active
if [ "$rc" = 0 ] && grep -qx -- "get secrets -A -o json -l $LABEL=true,app.kubernetes.io/managed-by!=backup-s3-credentials" <<<"$calls"; then
  pass "revoke-legacy counts the operator's copies apart from the stores' own Secrets"
else
  fail "revoke-legacy (exit $rc) called: $calls; $out"
fi
run revoke-legacy STUB_INSTALLED=root
if [ "$rc" != 0 ] && grep -q 'keyvalue (default/bex-kv-backup-s3)' <<<"$out"; then
  pass "revoke-legacy still refuses a store on the shared root key"
else
  fail "revoke-legacy (exit $rc) should name the stores on the root key: $out"
fi

if [ "$failures" -ne 0 ]; then
  echo "error: $failures check(s) failed" >&2
  exit 1
fi
echo "all checks passed"
