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
cp scripts/ops/lib/require-bash.sh scripts/ops/lib/wasabi-root.sh "$STUBS/repo/scripts/ops/lib/"
mkdir "$STUBS/repo/scripts/lib"
cp scripts/lib/toolchains-path.sh "$STUBS/repo/scripts/lib/"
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
# STUB_POLICY is the document of the installed tenant policy, version v7, and
# STUB_VERSIONS the versions it has. The key "workspace" is the created user's
# own: it reaches that user's objects, or with STUB_WIDE every object.
cat >"$STUBS/bin/docker" <<'EOF_STUB'
#!/usr/bin/env bash
all="$*"
case "$all" in
  *" list-policies "* | *"-polic"*" --policy-arn "* | *" create-user "* | *" delete-user "* | *" s3 "* | *" s3api "*)
    echo "$AWS_ACCESS_KEY_ID ${all#*amazon/aws-cli*sha256:* }" >>"$STUB_CALLS" ;;
esac
case "$AWS_ACCESS_KEY_ID $all" in
  "root "*" list-policies "*) [ -n "${STUB_POLICY:-}" ] || { echo '{"Policies":[]}'; exit; }
    echo '{"Policies":[{"PolicyName":"bex-tenant-backup","Arn":"arn:aws:iam::123456789012:policy/bex-tenant-backup","DefaultVersionId":"v7"}]}' ;;
  "root "*" get-policy-version "*"--version-id v7") jq -c '{PolicyVersion: {Document: (tojson | @uri)}}' "$STUB_POLICY" ;;
  "root "*" get-policy-version "*"--version-id v8") jq -c '{PolicyVersion: {Document: .}}' "$STUB_STATE/published" ;;
  "root "*" list-policy-versions "*) jq -cn --arg versions "$STUB_VERSIONS" \
    '{Versions: ($versions | split(" ") | map({VersionId: ., IsDefaultVersion: (. == "v7")}))}' ;;
  "root "*" delete-policy-version "*) ;;
  "root "*" create-policy-version "* | "root "*" create-policy "*)
    [[ "$all" =~ -v\ ([^ ]*):/policy.json:ro ]] && cp "${BASH_REMATCH[1]}" "$STUB_STATE/published"
    echo '{"PolicyVersion":{"VersionId":"v8"},"Policy":{"Arn":"arn:aws:iam::123456789012:policy/bex-tenant-backup"}}' ;;
  "root "*" create-user --user-name tea-"*) echo "${all##* }" >"$STUB_STATE/user" ;;
  "root "*" create-access-key --user-name tea-"*) echo '{"AccessKey":{"AccessKeyId":"workspace","SecretAccessKey":"stub-value"}}' ;;
  "workspace "*)
    user="$(cat "$STUB_STATE/user")"
    if [ -n "${STUB_WIDE:-}" ]; then exit 0; fi
    case "$all" in
      *"s3://bex-disk-snapshots/disks/$user/"* | *"s3://bex-tfstate/postgres/$user-"* | *" --prefix disks/$user/"*) exit 0 ;;
      *) echo 'An error occurred (AccessDenied)' >&2; exit 254 ;;
    esac ;;
  "root "*" list-access-keys "*) echo '{"AccessKeyMetadata":[{"AccessKeyId":"active","Status":"Active"}]}' ;;
  "root "*" create-access-key "*) echo minted >>"$STUB_CALLS"; echo '{"AccessKey":{"AccessKeyId":"minted","SecretAccessKey":"stub-value"}}' ;;
  "root "*) echo '{"PolicyNames":[],"AttachedPolicies":[],"Groups":[]}' ;;
  *" head-object "* | *" list-users "*) echo 'An error occurred (AccessDenied)' >&2; exit 254 ;;
esac
EOF_STUB
chmod +x "$STUBS"/bin/*

# run <command> [store ...] [ENV=VALUE ...]: sets $rc and $out, $calls, the kubectl
# calls and any key minted, and $written, the Secret document sent.
run() {
  local args=("$1")
  shift
  while [ "$#" -gt 0 ] && [[ "$1" != *=* ]]; do args+=("$1"); shift; done
  : >"$STUBS/calls"
  : >"$STUBS/written"
  rm -rf "$STUBS/state"
  mkdir "$STUBS/state"
  rc=0
  out="$(env -i PATH="$STUBS/bin:$PATH" HOME="$HOME" STUB_CALLS="$STUBS/calls" STUB_WRITTEN="$STUBS/written" STUB_STATE="$STUBS/state" BEX_RETRY_SECONDS=0 \
    WASABI_ROOT_ACCESS_KEY=root WASABI_ROOT_SECRET_KEY=root-value TF_STATE_ACCESS_KEY=state TF_STATE_SECRET_KEY=state-value \
    TF_STATE_ENDPOINT=https://s3.example.test \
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

run provision prometheus loki
if [ "$rc" = 0 ] && [ "$(jq -r '.metadata.namespace + "/" + .metadata.name' <<<"$written")" = monitoring/loki-backup-s3 ] &&
   [ "$(jq -r '.stringData | [.S3_ENDPOINT, .S3_BUCKET, .AWS_DEFAULT_REGION] | join(" ")' <<<"$written")" = "https://s3.example.test bex-tfstate r" ] &&
   [ "$(grep -cx 'create -f -' <<<"$calls")" = 2 ] &&
   [ "$(sed -n 's/^\(BEX_BACKUP_READER_[A-Z]*\)_ACCESS_KEY_ID=.*/\1/p' "$STUBS/readers" | paste -sd ' ' -)" = "BEX_BACKUP_READER_PROMETHEUS BEX_BACKUP_READER_LOKI" ]; then
  pass "the metrics and the log store are provisioned in one run, which records both readers"
else
  fail "provision prometheus loki (exit $rc) wrote '$(jq -c '.metadata' <<<"$written")' and the readers $(cut -d= -f1 "$STUBS/readers" | paste -sd ' ' -): $out"
fi

run revoke-legacy STUB_INSTALLED=active
if [ "$rc" = 0 ] && grep -qx -- "get secrets -A -o json -l $LABEL=true,app.kubernetes.io/managed-by!=backup-s3-credentials" <<<"$calls"; then
  pass "revoke-legacy counts the operator's copies apart from the stores' own Secrets"
else
  fail "revoke-legacy (exit $rc) called: $calls; $out"
fi
# The backup Secrets held the TF_STATE_* key before per-store writers, not
# Wasabi's root key, so that is the key revoke-legacy looks for.
run revoke-legacy STUB_INSTALLED=state
if [ "$rc" != 0 ] && grep -q 'keyvalue (default/bex-kv-backup-s3)' <<<"$out"; then
  pass "revoke-legacy still refuses a store on the shared TF_STATE_* key"
else
  fail "revoke-legacy (exit $rc) should name the stores on the TF_STATE_* key: $out"
fi

# The managed policy of every workspace's own key.
reviewed="$(sed 's|__BUCKET__|bex-tfstate|g' infra/wasabi/tenant-backup-policy.json | jq -cS .)"
jq 'del(.Statement[] | select(.Sid | test("Disk")))' <<<"$reviewed" >"$STUBS/earlier.json"
jq . <<<"$reviewed" >"$STUBS/current.json"
published() { jq -cS . "$STUBS/state/published" 2>/dev/null || true; }
run provision tenant-policy
if [ "$rc" = 0 ] && [ "$(published)" = "$reviewed" ]; then
  pass "a missing workspace policy is created as reviewed"
else
  fail "provision tenant-policy without one (exit $rc): $out"
fi
run provision tenant-policy STUB_POLICY="$STUBS/earlier.json" STUB_VERSIONS="v2 v3 v5 v7"
if [ "$rc" = 0 ] && [ "$(published)" = "$reviewed" ] && grep -q 'create-policy-version .* --set-as-default' <<<"$calls" &&
   ! grep -q delete-policy-version <<<"$calls" && grep -q '^+.*bex-disk-snapshots' <<<"$out" && ! grep -qx minted <<<"$calls"; then
  pass "a changed workspace policy becomes the default version, with the difference shown and no key minted"
else
  fail "provision tenant-policy over an earlier one (exit $rc): $out"
fi
run provision tenant-policy STUB_POLICY="$STUBS/earlier.json" STUB_VERSIONS="v7 v10 v2 v11 v3"
if [ "$rc" = 0 ] && [ "$(published)" = "$reviewed" ] && [ "$(grep -o 'delete-policy-version .*' <<<"$calls")" = \
     "delete-policy-version --policy-arn arn:aws:iam::123456789012:policy/bex-tenant-backup --version-id v2" ]; then
  pass "a fifth version makes room by deleting the oldest that is not the default"
else
  fail "provision tenant-policy at the version limit (exit $rc) called: $calls"
fi
run provision tenant-policy STUB_POLICY="$STUBS/earlier.json" STUB_VERSIONS="v7 v10 v2 v11 v3" DRY_RUN=1
if [ "$rc" = 0 ] && [ -z "$(published)" ] && ! grep -q delete-policy-version <<<"$calls" && grep -q '^+.*bex-disk-snapshots' <<<"$out"; then
  pass "DRY_RUN=1 shows the difference and publishes nothing"
else
  fail "provision tenant-policy DRY_RUN (exit $rc): $out"
fi
run provision tenant-policy DRY_RUN=1
if [ "$rc" = 0 ] && [ -z "$(published)" ] && ! grep -q create-policy <<<"$calls" && grep -q 'would create' <<<"$out"; then
  pass "DRY_RUN=1 creates no policy either"
else
  fail "provision tenant-policy DRY_RUN without one (exit $rc): $out"
fi
run provision tenant-policy STUB_POLICY="$STUBS/missing.json" STUB_VERSIONS="v7 v10 v2 v11 v3"
if [ "$rc" != 0 ] && [ -z "$(published)" ] && ! grep -Eq 'delete-policy-version|create-policy-version' <<<"$calls"; then
  pass "an installed policy that cannot be read is left as it is"
else
  fail "provision tenant-policy with an unreadable version (exit $rc) called: $calls"
fi
run provision tenant-policy STUB_POLICY="$STUBS/current.json"
if [ "$rc" = 0 ] && [ -z "$(published)" ]; then
  pass "the reviewed policy is left as it is"
else
  fail "provision tenant-policy with nothing to change (exit $rc): $out"
fi

run verify tenant-policy STUB_POLICY="$STUBS/current.json"
if [ "$rc" = 0 ] && ! grep -q FAIL <<<"$out" && grep -q 'deny   workspace key overwrites another workspace.s disk snapshot' <<<"$out" &&
   grep -q "^root .*delete-user --user-name $(cat "$STUBS/state/user")\$" <<<"$calls" && ! grep -q stub-value <<<"$out"; then
  pass "verify tenant-policy writes under its own snapshot prefix, is refused under another's, and removes its user"
else
  fail "verify tenant-policy (exit $rc): $out"
fi
run verify tenant-policy STUB_POLICY="$STUBS/current.json" STUB_WIDE=1
if [ "$rc" != 0 ] && grep -q "FAIL  deny   workspace key reads another workspace's disk snapshot" <<<"$out" && grep -q ' delete-user ' <<<"$calls"; then
  pass "verify tenant-policy fails on a key that reaches another workspace's snapshots"
else
  fail "verify tenant-policy with a wide key (exit $rc): $out"
fi

if [ "$failures" -ne 0 ]; then
  echo "error: $failures check(s) failed" >&2
  exit 1
fi
echo "all checks passed"
