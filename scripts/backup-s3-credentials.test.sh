#!/usr/bin/env bash
# Guards for scripts/backup-s3-credentials.sh (ADR050 §3): every backup Secret
# it installs or keeps carries the label the operator reads to refuse a service
# or job that names it, and none is installed where bex-api can read it once the
# operator gives each workspace its own key. Offline: kubectl and docker are
# stubs, and the script runs from a copy, so it never reads this checkout's .env.
set -euo pipefail
cd "$(dirname "$0")/.."

failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1" >&2; failures=$((failures + 1)); }

STUBS="$(mktemp -d)"
trap 'rm -rf "$STUBS"' EXIT
mkdir -p "$STUBS/bin" "$STUBS/repo/scripts/ops/lib" "$STUBS/repo/infra"
cp scripts/backup-s3-credentials.sh "$STUBS/repo/scripts/"
cp scripts/ops/lib/env-file.sh scripts/ops/lib/require-bash.sh scripts/ops/lib/wasabi-root.sh "$STUBS/repo/scripts/ops/lib/"
mkdir "$STUBS/repo/scripts/lib"
cp scripts/lib/toolchains-path.sh "$STUBS/repo/scripts/lib/"
cp -R infra/wasabi "$STUBS/repo/infra/"

# Every writer Secret exists and holds the key STUB_INSTALLED names; unset, none
# exists. STUB_CLUSTERS is the CloudNativePG Cluster list, by default none, and
# "refused" when it cannot be read. STUB_MINTER is the policy the cluster's
# tenant backup minter names, by default the installed one; "none" is no minter,
# and "refused" one that cannot be read. STUB_KEYS is the operator's
# BEX_TENANT_BACKUP_KEYS, by default no operator at all, and "refused" one that
# cannot be read; STUB_UPDATED is how many of its one replica run that setting,
# and STUB_APPS its apps namespace. STUB_LEFT and STUB_SECRETS are the items of
# the apps namespace's datastore list and of every namespace's Secrets;
# STUB_NO_LIST names a list that fails, and STUB_CONFLICT a Secret that changed.
# STUB_MINTER_JOBS is the jobs policy the minter names, by default the installed
# one, and "none" a minter from before it. STUB_DATABASES and STUB_RUNNING are
# the items of every namespace's Databases and Jobs.
cat >"$STUBS/bin/kubectl" <<'EOF_STUB'
#!/usr/bin/env bash
echo "$*" >>"$STUB_CALLS"
if [ -n "${STUB_NO_LIST:-}" ] && [[ "$*" == *"$STUB_NO_LIST"* ]]; then echo 'Error from server (Forbidden)' >&2; exit 1; fi
case "$*" in
  "-n bex-system get deployment bex-controller-manager --ignore-not-found -o json")
    case "${STUB_KEYS:-}" in
      "") ;;
      refused) echo 'Error from server (Forbidden)' >&2; exit 1 ;;
      *) jq -cn --arg keys "$STUB_KEYS" --arg apps "${STUB_APPS:-default}" --argjson updated "${STUB_UPDATED:-1}" '{metadata: {generation: 2},
        status: {observedGeneration: 2, updatedReplicas: $updated, replicas: 1},
        spec: {replicas: 1, template: {spec: {containers: [{name: "sidecar"}, {name: "manager",
          env: [{name: "BEX_APPS_NAMESPACE", value: $apps}, {name: "BEX_TENANT_BACKUP_KEYS", value: $keys}]}]}}}}' ;;
    esac ;;
  "-n default get "*".app.bex.co -o name")
    jq -r --arg kind "$4" '.[] | select((.kind | ascii_downcase) + "s.app.bex.co" == $kind) | "\($kind)/\(.metadata.name)"' <<<"[${STUB_LEFT:-}]" ;;
  "-n default get databases.app.bex.co,keyvalues.app.bex.co,clusters.postgresql.cnpg.io,cronjobs.batch -o json")
    echo '{"items":['"${STUB_LEFT:-}"']}' ;;
  "get secrets -A --field-selector metadata.name="*" -o json")
    name="${5#metadata.name=}"
    jq -c --arg name "$name" '{items: map(select(.metadata.name == $name))}' <<<"[${STUB_SECRETS:-}]" ;;
  "delete --raw "*" -f -")
    [[ "$3" != */"${STUB_CONFLICT:-none}" ]] || { echo 'Error from server (Conflict)' >&2; exit 1; }
    echo "$3 $(cat)" >>"$STUB_STATE/deleted" ;;
  "get secrets -A -l app.bex.co/protected-from-tenant-mount=true -o json") echo '{"items":['"${STUB_SECRETS:-}"']}' ;;
  "get databases.app.bex.co -A -o json") echo '{"items":['"${STUB_DATABASES:-}"']}' ;;
  "get jobs.batch -A -o json") echo '{"items":['"${STUB_RUNNING:-}"']}' ;;
  "get secrets -A "*) echo '{"items":[]}' ;;
  "config current-context") echo stub-context ;;
  "get clusters.postgresql.cnpg.io -A -o json")
    [ "${STUB_CLUSTERS:-}" != refused ] || { echo 'Error from server (Forbidden)' >&2; exit 1; }
    cat "${STUB_CLUSTERS:-/dev/stdin}" <<<'{"items":[]}' ;;
  "-n bex-system get secret bex-tenant-backup-minter --ignore-not-found -o json")
    case "${STUB_MINTER:=arn:aws:iam::123456789012:policy/bex-tenant-backup}" in
      none) ;;
      refused) echo 'Error from server (Forbidden)' >&2; exit 1 ;;
      *) jq -cn --arg arn "$STUB_MINTER" --arg jobs "${STUB_MINTER_JOBS:-arn:aws:iam::123456789012:policy/bex-tenant-backup-jobs}" \
        '{data: ({POLICY_ARN: ($arn | @base64)} + if $jobs == "none" then {} else {JOBS_POLICY_ARN: ($jobs | @base64)} end)}' ;;
    esac ;;
  *" get secret "*" -o name") [ -z "${STUB_INSTALLED:-}" ] || echo "secret/$5" ;;
  *" get secret "*" -o json") [ -z "${STUB_INSTALLED:-}" ] ||
    jq -cn --arg id "$STUB_INSTALLED" '{data:{AWS_ACCESS_KEY_ID:($id|@base64),AWS_SECRET_ACCESS_KEY:("kept"|@base64)}}' ;;
  *" label secret "*) ;;
  "create -f -") cat >"$STUB_WRITTEN"; jq -r '.metadata | "\(.namespace)/\(.name)"' "$STUB_WRITTEN" >>"$STUB_STATE/installed" ;;
  *" patch secret "*) cat >"$STUB_WRITTEN"; echo "$2/$5" >>"$STUB_STATE/installed" ;;
  *) echo "stub kubectl: unexpected call: $*" >&2; exit 99 ;;
esac
EOF_STUB
# Wasabi, for a scoped writer: it puts, lists and deletes, and reads nothing.
# STUB_POLICY is the document of the installed tenant policy, version v7, and
# STUB_VERSIONS the versions it has. STUB_JOBS_POLICY is that of the jobs policy,
# by default the reviewed one, and "none" none. The keys "workspace" and "jobs"
# are the two created users' own: each reaches its policy's objects and listings
# of that workspace, or with STUB_WIDE or STUB_JOBS_WIDE what that names. With
# STUB_MISREAD both are refused everything, as if the store read the policies'
# condition on the user's name otherwise. The key "stray" is that of a user whose
# name is no workspace's: it reaches the one object its policy names for it, and
# everything when a statement asks for no such name, or what STUB_STRAY names.
# The key "reader" is a store's reader: it gets, and lists its own prefix, or
# with STUB_WIDE everything. Wasabi's root key puts what it is asked to. The key "barman" is bex-db's writer, which reads too.
cat >"$STUBS/bin/docker" <<'EOF_STUB'
#!/usr/bin/env bash
all="$*"
# The AWS CLI reads an upload on stdin to its end, so the stub does too: one
# that exits first can leave the writer a closed pipe, which fails the caller's
# pipeline under pipefail.
case "$all" in *" s3 cp - "*) cat >/dev/null ;; esac
case "$all" in
  *" list-policies "* | *" create-policy "* | *"-polic"*" --policy-arn "* | *" create-user "* | *" delete-user "* | *" s3 "* | *" s3api "*)
    echo "$AWS_ACCESS_KEY_ID ${all#*amazon/aws-cli*sha256:* }" >>"$STUB_CALLS" ;;
esac
if [ -n "${STUB_MISREAD:-}" ] && [[ "$AWS_ACCESS_KEY_ID" =~ ^(workspace|jobs)$ ]]; then echo 'An error occurred (AccessDenied)' >&2; exit 254; fi
arn=arn:aws:iam::123456789012:policy/bex-tenant-backup
published="$STUB_STATE/published"
case "$all" in *"bex-tenant-backup-jobs "*) arn="$arn-jobs" published="$published-jobs" ;; esac
case "$AWS_ACCESS_KEY_ID $all" in
  "root "*" list-policies "*) jq -cn --arg postgres "${STUB_POLICY:-none}" --arg jobs "${STUB_JOBS_POLICY:-}" \
    '{Policies: [({name: "bex-tenant-backup", at: $postgres}, {name: "bex-tenant-backup-jobs", at: $jobs}) | select(.at != "none")
      | {PolicyName: .name, Arn: "arn:aws:iam::123456789012:policy/\(.name)", DefaultVersionId: "v7"}]}' ;;
  # Wasabi returns a list of one item as the item itself.
  "root "*" get-policy-version --policy-arn $arn --version-id v8") jq -c 'walk(if type == "array" and length == 1 then .[0] else . end) | {PolicyVersion: {Document: .}}' "$published" ;;
  "root "*"bex-tenant-backup-jobs --version-id v7") jq -c 'walk(if type == "array" and length == 1 then .[0] else . end) | {PolicyVersion: {Document: (tojson | @uri)}}' "${STUB_JOBS_POLICY:-$STUB_REVIEWED_JOBS}" ;;
  "root "*" get-policy-version "*"--version-id v7") jq -c 'walk(if type == "array" and length == 1 then .[0] else . end) | {PolicyVersion: {Document: (tojson | @uri)}}' "$STUB_POLICY" ;;
  "root "*" list-policy-versions "*) jq -cn --arg versions "$STUB_VERSIONS" \
    '{Versions: ($versions | split(" ") | map({VersionId: ., IsDefaultVersion: (. == "v7")}))}' ;;
  "root "*" delete-policy-version "*) ;;
  # A policy the proof makes of a text, until it deletes it.
  "root "*" create-policy --policy-name bex-probe-"*)
    [[ "$all" =~ -v\ ([^ ]*):/policy.json:ro.*\ (bex-probe-[0-9a-f]+)\  ]] && cp "${BASH_REMATCH[1]}" "$STUB_STATE/${BASH_REMATCH[2]}"
    jq -cn --arg name "${BASH_REMATCH[2]}" '{Policy: {Arn: "arn:aws:iam::123456789012:policy/\($name)"}}' ;;
  "root "*" delete-policy --policy-arn "*) rm "$STUB_STATE/${all##*/}" ;;
  "root "*" attach-user-policy --user-name "*-x" --policy-arn "*) echo "${all##*/}" >"$STUB_STATE/stray-policy" ;;
  "root "*" create-policy-version "* | "root "*" create-policy "*)
    [[ "$all" =~ -v\ ([^ ]*):/policy.json:ro ]] && cp "${BASH_REMATCH[1]}" "$published"
    jq -cn --arg arn "$arn" '{PolicyVersion: {VersionId: "v8"}, Policy: {Arn: $arn}}' ;;
  "root "*" put-user-policy --user-name bex-tenant-backup-minter "*)
    [[ "$all" =~ -v\ ([^ ]*):/policy.json:ro ]] && cp "${BASH_REMATCH[1]}" "$STUB_STATE/minter-policy" ;;
  "root "*" create-access-key --user-name bex-tenant-backup-minter") echo '{"AccessKey":{"AccessKeyId":"minter","SecretAccessKey":"stub-value"}}' ;;
  "minter "*" list-users "*) ;;
  "root "*" create-user --user-name "*-x) ;;
  "root "*" create-access-key --user-name "*-x) echo '{"AccessKey":{"AccessKeyId":"stray","SecretAccessKey":"stub-value"}}' ;;
  "stray "*)
    policy="$STUB_STATE/$(cat "$STUB_STATE/stray-policy")"
    if [ -n "${STUB_STRAY:-}" ] && [[ "$all" == *$STUB_STRAY* ]]; then exit 0; fi
    if [[ "$all" == *" s3 cp - s3://$(jq -r '.Statement[] | select(.Sid == "KeyIsKnown") | .Resource | sub("^arn:aws:s3:::"; "")' "$policy") "* ]]; then exit 0; fi
    jq -e 'all(.Statement[] | select(.Sid != "KeyIsKnown"); .Condition.StringLike["aws:username"] // "" | test("^t?ea-[?]{20}$"))' "$policy" >/dev/null || exit 0
    echo 'An error occurred (AccessDenied)' >&2; exit 254 ;;
  "root "*" create-user --user-name tea-"*) echo "${all##* }" >"$STUB_STATE/user" ;;
  "root "*" create-user --user-name ea-"*) echo "${all##* }" >"$STUB_STATE/jobs-user" ;;
  "root "*" create-access-key --user-name tea-"*) echo '{"AccessKey":{"AccessKeyId":"workspace","SecretAccessKey":"stub-value"}}' ;;
  "root "*" create-access-key --user-name ea-"*) echo '{"AccessKey":{"AccessKeyId":"jobs","SecretAccessKey":"stub-value"}}' ;;
  "workspace "*)
    user="$(cat "$STUB_STATE/user")"
    if [ -n "${STUB_WIDE:-}" ] && [[ "$all" == *$STUB_WIDE* ]]; then exit 0; fi
    case "$all" in
      *"s3://bex-tfstate/postgres/$user-"* | *" --bucket bex-tfstate --prefix postgres/$user-"*) exit 0 ;;
      *) echo 'An error occurred (AccessDenied)' >&2; exit 254 ;;
    esac ;;
  "jobs "*)
    user="t$(cat "$STUB_STATE/jobs-user")"
    if [ -n "${STUB_JOBS_WIDE:-}" ] && [[ "$all" == *$STUB_JOBS_WIDE* ]]; then exit 0; fi
    case "$all" in
      *"s3://bex-disk-snapshots/disks/$user/"* | *" --bucket bex-disk-snapshots --prefix disks/$user/"* | \
      *"s3://bex-tfstate/postgres/logical-exports/$user-"* | *" --bucket bex-tfstate --prefix postgres/logical-exports/$user-"* | \
      *"s3://bex-tfstate/keyvalue/$user-"* | *" --bucket bex-tfstate --prefix keyvalue/$user-"*) exit 0 ;;
      *) echo 'An error occurred (AccessDenied)' >&2; exit 254 ;;
    esac ;;
  "reader "*)
    if [ -n "${STUB_WIDE:-}" ] && [[ "$all" == *$STUB_WIDE* ]]; then exit 0; fi
    case "$all" in
      *" s3 cp s3://bex-tfstate/keyvalue/"*" -" | *" s3 ls s3://bex-tfstate/keyvalue/" | \
      *" s3 cp s3://bex-tfstate/bex-db/"*" -" | *" s3 ls s3://bex-tfstate/bex-db/") exit 0 ;;
      *) echo 'An error occurred (AccessDenied)' >&2; exit 254 ;;
    esac ;;
  "barman "*" s3 cp s3://bex-tfstate/bex-db/"*" -" | "barman "*" head-bucket "*) ;;
  "root "*" list-access-keys "*) echo '{"AccessKeyMetadata":[{"AccessKeyId":"active","Status":"Active"}]}' ;;
  "root "*" create-access-key "*) echo minted >>"$STUB_CALLS"; echo '{"AccessKey":{"AccessKeyId":"minted","SecretAccessKey":"stub-value"}}' ;;
  "root "*) echo '{"PolicyNames":[],"AttachedPolicies":[],"Groups":[]}' ;;
  *" head-object "* | *" list-users "* | *" head-bucket "* | *" s3 cp s3://"*" -" | *" --bucket bex-tfstate --max-keys "*) echo 'An error occurred (AccessDenied)' >&2; exit 254 ;;
esac
EOF_STUB
chmod +x "$STUBS"/bin/*
# What another run left: macOS's mktemp fills in only X's that end a template,
# so one with a suffix would name this very file.
mkdir "$STUBS/tmp"
touch "$STUBS/tmp/bex-backup-policy.XXXXXX.json" "$STUBS/tmp/bex-backup-minter.XXXXXX.json"

# run <command> [store ...] [ENV=VALUE ...]: sets $rc and $out, $calls, the kubectl
# calls and any key minted, and $written, the Secret document sent.
run() {
  local args=("$1")
  shift
  while [ "$#" -gt 0 ] && [[ "$1" != *=* ]]; do args+=("$1"); shift; done
  : >"$STUBS/calls"
  : >"$STUBS/written"
  rm -rf "$STUBS/state" "$STUBS/readers"
  mkdir "$STUBS/state"
  rc=0
  out="$(env -i PATH="$STUBS/bin:$PATH" HOME="$HOME" TMPDIR="$STUBS/tmp" STUB_CALLS="$STUBS/calls" STUB_WRITTEN="$STUBS/written" STUB_STATE="$STUBS/state" STUB_REVIEWED_JOBS="$STUBS/jobs.json" BEX_RETRY_SECONDS=0 \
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

readers() { sed -n 's/^BEX_BACKUP_READER_\([A-Z_]*\)_ACCESS_KEY_ID=minted$/\1/p' "${1:-$STUBS/readers}" | paste -sd ' ' -; }
run provision-reader keyvalue STUB_INSTALLED=active
if [ "$rc" = 0 ] && [ "$(readers)" = KEYVALUE ] && [ "$(grep -cx minted <<<"$calls")" = 1 ] &&
   grep -qx 'applied prefix-scoped policy: bex-backup-reader-keyvalue/BexBackupRead (keyvalue)' <<<"$out" &&
   ! grep -q ' secret ' <<<"$calls" && [ -z "$written" ] && ! grep -q stub-value <<<"$out"; then
  pass "provision-reader mints a Key Value reader alone, and reads and writes no Secret"
else
  fail "provision-reader keyvalue (exit $rc) recorded '$(readers)' and called: $calls; $out"
fi
run provision-reader
if [ "$rc" = 0 ] && [ "$(readers)" = "ETCD OPENBAO KEYVALUE BEX_DB AUTH_DBS PROMETHEUS LOKI" ]; then
  pass "provision-reader without a store mints one for every store that has a reader"
else
  fail "provision-reader (exit $rc) recorded '$(readers)': $out"
fi
run provision-reader keyvalue tenant-postgres
if [ "$rc" != 0 ] && ! grep -qx minted <<<"$calls" && grep -q 'tenant-postgres has no reader' <<<"$out"; then
  pass "provision-reader refuses tenant Postgres before it mints anything"
else
  fail "provision-reader keyvalue tenant-postgres (exit $rc) called: $calls; $out"
fi
# A reader that is not merged into .env yet outlives the next run, and a file
# someone made wider is narrowed.
unmerged="$STUBS/unmerged"
mode_of() { stat -c '%a' "$1" 2>/dev/null || stat -f '%Lp' "$1"; }
run provision-reader etcd BACKUP_READER_CREDS_FILE="$unmerged"
chmod 644 "$unmerged"
run provision-reader openbao BACKUP_READER_CREDS_FILE="$unmerged"
pair() { printf 'BEX_BACKUP_READER_%s_ACCESS_KEY_ID=%s\nBEX_BACKUP_READER_%s_SECRET_ACCESS_KEY=%s\n' "$1" "$2" "$1" "$3"; }
if [ "$rc" = 0 ] && [ "$(cat "$unmerged")" = "$(pair ETCD minted stub-value; pair OPENBAO minted stub-value)" ] && [ "$(mode_of "$unmerged")" = 600 ]; then
  pass "two provision-reader runs keep both stores' readers, in a 0600 file"
else
  fail "provision-reader etcd, then openbao (exit $rc) recorded '$(readers "$unmerged")', mode $(mode_of "$unmerged"): $out"
fi
{ pair ETCD older older-value; pair OPENBAO older older-value; } >"$unmerged"
run provision-reader etcd BACKUP_READER_CREDS_FILE="$unmerged"
[ "$rc" = 0 ] && [ "$(cat "$unmerged")" = "$(pair ETCD minted stub-value; pair OPENBAO older older-value)" ] &&
  pass "a store's new reader replaces its own old one alone" || fail "provision-reader etcd again (exit $rc) recorded '$(readers "$unmerged")': $out"
run provision-reader etcd BACKUP_READER_CREDS_FILE="$STUBS/missing/readers"
[ "$rc" != 0 ] && ! grep -qx minted <<<"$calls" && pass "provision-reader mints nothing when it cannot write the file" ||
  fail "provision-reader with no place for the key (exit $rc) called: $calls; $out"
# Each reader provision-reader can mint has its two names in .env.example.
for store in $(sed -n 's/^ALL_STORES=(\(.*\))$/\1/p' scripts/backup-s3-credentials.sh); do
  [ "$store" != tenant-postgres ] || continue
  up="$(tr 'a-z-' 'A-Z_' <<<"$store")"
  for name in "BEX_BACKUP_READER_${up}_ACCESS_KEY_ID" "BEX_BACKUP_READER_${up}_SECRET_ACCESS_KEY"; do
    if grep -qx "$name=" .env.example; then pass ".env.example names $name"; else fail ".env.example lacks $name"; fi
  done
done

reader=(BEX_BACKUP_READER_KEYVALUE_ACCESS_KEY_ID=reader BEX_BACKUP_READER_KEYVALUE_SECRET_ACCESS_KEY=reader-value)
run verify keyvalue STUB_INSTALLED=active "${reader[@]}"
if [ "$rc" = 0 ] && grep -q 'allow  keyvalue delete' <<<"$out" && [ "$(grep -c '^PASS .* keyvalue reader ' <<<"$out")" = 5 ]; then
  pass "verify keyvalue proves the writer and the reader"
else
  fail "verify keyvalue (exit $rc): $out"
fi
run verify keyvalue STUB_INSTALLED=active
if [ "$rc" != 0 ] && grep -q 'reader credential for keyvalue not in env' <<<"$out"; then
  pass "verify keyvalue fails without a reader"
else
  fail "verify keyvalue without a reader (exit $rc): $out"
fi
for wide in " s3 rm |reader delete" " s3 cp - |reader put" " s3 ls s3://bex-tfstate/|reader listing the bucket root"; do
  run verify keyvalue STUB_INSTALLED=active "${reader[@]}" STUB_WIDE="${wide%%|*}"
  if [ "$rc" != 0 ] && grep -qF "FAIL  deny   keyvalue ${wide#*|}" <<<"$out"; then
    pass "verify keyvalue fails on: ${wide#*|}"
  else
    fail "verify keyvalue with a wide reader, ${wide#*|} (exit $rc): $out"
  fi
done

# Barman reads what it wrote to apply retention: a writer that cannot read
# leaves the Postgres archives to grow for ever.
for store in etcd/BexBackupWrite bex-db/BexBackupReadWrite auth-dbs/BexBackupReadWrite; do
  run provision "${store%/*}"
  if [ "$rc" = 0 ] && grep -q "^applied prefix-scoped policy: bex-backup-writer-$store " <<<"$out"; then
    pass "the ${store%/*} writer gets ${store#*/}"
  else
    fail "provision ${store%/*} (exit $rc): $out"
  fi
done
reader=(BEX_BACKUP_READER_BEX_DB_ACCESS_KEY_ID=reader BEX_BACKUP_READER_BEX_DB_SECRET_ACCESS_KEY=reader-value)
run verify bex-db STUB_INSTALLED=barman "${reader[@]}"
if [ "$rc" = 0 ] && grep -q '^PASS  allow  bex-db get$' <<<"$out" && [ "$(grep -c '^PASS .* bex-db reader ' <<<"$out")" = 5 ]; then
  pass "verify bex-db proves a writer that reads its own prefix, and the reader"
else
  fail "verify bex-db (exit $rc): $out"
fi
run verify bex-db STUB_INSTALLED=active "${reader[@]}"
if [ "$rc" != 0 ] && grep -q '^FAIL  allow  bex-db ' <<<"$out"; then
  pass "verify bex-db fails on a writer Barman cannot work with"
else
  fail "verify bex-db with a writer that cannot read (exit $rc): $out"
fi

# --- an operator that gives each workspace its own backup key ---
# installed: the namespace/name of every Secret the run wrote.
installed() { LC_ALL=C sort "$STUBS/state/installed" 2>/dev/null | paste -sd ' ' -; }
rbac="$(yq -o=json -I=0 'select(.kind == "Role" or .kind == "ClusterRole" or .kind == "RoleBinding" or .kind == "ClusterRoleBinding")' \
  deploy/gitops/base/*.yaml lego/operator/config/api/rbac.yaml | jq -s .)"
# bex_api_reads <namespace> <secret>, by the committed RBAC
bex_api_reads() {
  jq -e --arg ns "$1" --arg secret "$2" -f scripts/lib/bex-api-reads.jq <<<"$rbac" >/dev/null || {
    [ "$?" = 1 ] || fail "could not evaluate the committed RBAC"
    return 1
  }
}
# readable: which of them bex-api may read.
readable() {
  local secret
  for secret in $(installed); do ! bex_api_reads "${secret%/*}" "${secret#*/}" || echo "$secret"; done | paste -sd ' ' -
}
shared="default/bex-db-backup-s3 default/bex-kv-backup-s3"
platform="auth/auth-dbs-backup-s3 bex-system/bex-db-backup-s3 kube-system/etcd-backup-s3 monitoring/loki-backup-s3 monitoring/prometheus-backup-s3 secrets/openbao-backup-s3"
# The tenant Postgres writer alone is verified before it is installed, and this
# stub's new key cannot read, so without workspace keys that run is keyvalue's.
run provision keyvalue
if [ "$rc" = 0 ] && [ "$(readable)" = default/bex-kv-backup-s3 ]; then
  pass "the committed RBAC reads as this check expects: bex-api can read a Secret in the apps namespace"
else
  fail "provision keyvalue without an operator (exit $rc) installed '$(installed)', which bex-api reads '$(readable)': $out"
fi
run provision STUB_KEYS=workspace
if [ "$rc" = 0 ] && [ "$(installed)" = "$platform" ] && [ -z "$(readable)" ] && ! grep -Eq 'bex-backup-writer-(keyvalue|tenant-postgres)' <<<"$out" &&
   [ "$(grep -c '^skipped ' <<<"$out")" = 2 ]; then
  pass "under workspace keys, provision installs no backup Secret where bex-api can read it"
else
  fail "provision under workspace keys (exit $rc) installed '$(installed)', which bex-api reads '$(readable)': $out"
fi
for store in keyvalue tenant-postgres; do
  for held in "" active; do
    run provision "$store" STUB_KEYS=workspace STUB_INSTALLED="$held"
    if [ "$rc" = 0 ] && [ -z "$written" ] && ! grep -Eq '^minted$| label secret ' <<<"$calls" && grep -q "^skipped $store: .*retire-shared" <<<"$out"; then
      pass "under workspace keys, provision $store changes nothing${held:+ when its shared Secret is still there}"
    else
      fail "provision $store under workspace keys (exit $rc) called: $calls; $out"
    fi
  done
done
# item <kind> <name>
item() { printf '{"kind":"%s","metadata":{"name":"%s"}}' "$1" "$2"; }
run provision keyvalue STUB_KEYS=workspace STUB_LEFT="$(item KeyValue red-left)"
if [ "$rc" = 0 ] && [ "$(installed)" = default/bex-kv-backup-s3 ]; then
  pass "a Key Value in the apps namespace keeps its shared key under workspace keys"
else
  fail "provision keyvalue with one in the apps namespace (exit $rc) installed '$(installed)': $out"
fi
run provision keyvalue STUB_KEYS=workspace STUB_LEFT="$(item Database dpg-left)"
if [ "$rc" = 0 ] && [ -z "$(installed)" ]; then
  pass "a Database in the apps namespace does not bring Key Value's shared key back"
else
  fail "provision keyvalue with a Database in the apps namespace (exit $rc) installed '$(installed)': $out"
fi
for unread in "STUB_KEYS=refused" "STUB_KEYS=workspace STUB_NO_LIST=databases.app.bex.co"; do
  read -ra settings <<<"$unread"
  run provision etcd tenant-postgres "${settings[@]}"
  if [ "$rc" != 0 ] && [ -z "$(installed)" ] && ! grep -qx minted <<<"$calls" && grep -q '^error: .*tenant-postgres needs its shared key is unknown' <<<"$out"; then
    pass "provision mints nothing when the cluster does not say which keys it uses ($unread)"
  else
    fail "provision with $unread (exit $rc) called: $calls; $out"
  fi
done

reader=(BEX_BACKUP_READER_KEYVALUE_ACCESS_KEY_ID=reader BEX_BACKUP_READER_KEYVALUE_SECRET_ACCESS_KEY=reader-value)
run verify tenant-postgres keyvalue STUB_KEYS=workspace "${reader[@]}"
if [ "$rc" = 0 ] && [ "$(grep -c '^RETIRED ' <<<"$out")" = 2 ] && [ "$(grep -c '^PASS .* keyvalue reader ' <<<"$out")" = 5 ] &&
   grep -Eq '^root .* s3 cp - s3://bex-tfstate/keyvalue/' <<<"$calls"; then
  pass "verify takes a retired shared Secret as such, and still proves the Key Value reader"
else
  fail "verify with the shared Secrets retired (exit $rc): $out"
fi
run verify keyvalue STUB_KEYS=workspace "${reader[@]}" STUB_WIDE=" s3 rm "
[ "$rc" != 0 ] && grep -q '^FAIL  deny   keyvalue reader delete' <<<"$out" && pass "verify still fails on a wide Key Value reader then" ||
  fail "verify with a wide reader and the shared Secrets retired (exit $rc): $out"
run verify keyvalue STUB_KEYS=workspace STUB_INSTALLED=active "${reader[@]}"
[ "$rc" = 0 ] && grep -q 'allow  keyvalue delete' <<<"$out" && ! grep -q RETIRED <<<"$out" && pass "verify proves a shared writer that is not retired yet" ||
  fail "verify under workspace keys with the Secret there (exit $rc): $out"
for needed in STUB_KEYS=shared "STUB_KEYS=" "STUB_KEYS=workspace STUB_LEFT=$(item KeyValue red-left)"; do
  read -ra settings <<<"$needed"
  run verify keyvalue "${settings[@]}" "${reader[@]}"
  [ "$rc" != 0 ] && ! grep -q RETIRED <<<"$out" && grep -q 'default/bex-kv-backup-s3 is missing' <<<"$out" &&
    pass "verify fails on a missing shared Secret that is needed (${needed%%=\{*})" ||
    fail "verify with $needed and no Secret (exit $rc): $out"
done

# --- retire-shared deletes the two shared Secrets once nothing uses them ---
# secret <namespace> <name> [key id] [owner] [<IAM user>/<key id>]
secret() {
  jq -cn --arg ns "$1" --arg name "$2" --arg id "${3:-}" --arg owner "${4:-}" --arg user "${5:-}" '{metadata: {namespace: $ns, name: $name, uid: ("uid-" + $name), resourceVersion: "7",
    annotations: (if $owner == "" then null else {"app.bex.co/backup-credential-workspace": $owner}
      + if $user == "" then {} else {"app.bex.co/backup-credential-user": $user} end end)},
    data: (if $id == "" then null else {AWS_ACCESS_KEY_ID: ($id | @base64), AWS_SECRET_ACCESS_KEY: ("stub-value" | @base64)} end)}'
}
join() { paste -sd , -; }
ready="$({
  secret default bex-db-backup-s3 shared-db
  secret default bex-kv-backup-s3 shared-kv
  secret bex-system bex-db-backup-s3 platform-db
  secret tea-a bex-db-backup-s3 minted-a tea-a
  secret tea-a bex-kv-backup-s3 minted-a tea-a
  secret tea-b bex-kv-backup-s3 minted-b tea-b
} | join)"
deleted() { sed -E 's#^/api/v1/namespaces/([^/]*)/secrets/([^ ]*) .*#\1/\2#' "$STUBS/state/deleted" 2>/dev/null | LC_ALL=C sort | paste -sd ' ' -; }
retire() {
  run retire-shared STUB_KEYS=workspace "$@"
  if grep -Eq 'stub-value|shared-db|shared-kv|minted-|platform-db' <<<"$out$calls"; then fail "retire-shared printed a key or passed one as an argument: $out"; fi
}
retire STUB_SECRETS="$ready"
if [ "$rc" = 0 ] && [ "$(deleted)" = "$shared" ] && ! grep -Eq 'objectstore|minted' <<<"$calls" && grep -q '^next: revoke ' <<<"$out" &&
   grep -qx '/api/v1/namespaces/default/secrets/bex-kv-backup-s3 {"apiVersion":"v1","kind":"DeleteOptions","preconditions":{"uid":"uid-bex-kv-backup-s3","resourceVersion":"7"}}' "$STUBS/state/deleted"; then
  pass "retire-shared deletes the two shared Secrets, as they were read, and no other"
else
  fail "retire-shared (exit $rc) deleted '$(deleted)', want '$shared': $out"
fi
retire STUB_SECRETS="$ready" STUB_LEFT="$(item CronJob nightly)" DRY_RUN=1
[ "$rc" = 0 ] && [ -z "$(deleted)" ] && [ "$(grep -c '^DRY_RUN: would delete default/' <<<"$out")" = 2 ] && ! grep -q '^next:' <<<"$out" &&
  pass "retire-shared names what it would delete with DRY_RUN=1" || fail "retire-shared DRY_RUN (exit $rc) deleted '$(deleted)': $out"
retire STUB_SECRETS="$(secret tea-a bex-db-backup-s3 minted-a tea-a)"
[ "$rc" = 0 ] && [ -z "$(deleted)" ] && grep -qx 'default of stub-context holds neither shared Secret' <<<"$out" &&
  pass "retire-shared has nothing to do the second time" || fail "retire-shared with both gone (exit $rc): $out"
retire STUB_SECRETS="$ready" STUB_CONFLICT=bex-db-backup-s3
[ "$rc" != 0 ] && [ "$(deleted)" = default/bex-kv-backup-s3 ] && ! grep -q '^next:' <<<"$out" && pass "retire-shared says when a Secret changed under it" ||
  fail "retire-shared with a conflict (exit $rc) deleted '$(deleted)': $out"
# refuses <what> <words of the refusal> [ENV=VALUE ...]
refuses() {
  local what="$1" words="$2"
  shift 2
  retire STUB_SECRETS="$ready" "$@"
  if [ "$rc" != 0 ] && [ -z "$(deleted)" ] && grep -qF -- "$words" <<<"$out" && ! grep -q '^next:' <<<"$out"; then
    pass "retire-shared refuses $what"
  else
    fail "retire-shared $what (exit $rc) deleted '$(deleted)', want the refusal '$words': $out"
  fi
}
refuses "without an operator" BEX_TENANT_BACKUP_KEYS=workspace STUB_KEYS=
refuses "an operator on the shared keys" BEX_TENANT_BACKUP_KEYS=workspace STUB_KEYS=shared
refuses "while an operator from before the setting still runs" BEX_TENANT_BACKUP_KEYS=workspace STUB_UPDATED=0
refuses "an operator it cannot read" Forbidden STUB_KEYS=refused
refuses "a namespace that is not the operator's apps namespace" "default is not the apps namespace" STUB_APPS=apps
for left in Database/dpg-left KeyValue/red-left Cluster/dpg-left CronJob/kvbak-red-left; do
  refuses "with a ${left%/*} in the apps namespace" "  $left" STUB_LEFT="$(item "${left%/*}" "${left#*/}")"
done
refuses "datastores it cannot list" "could not list the datastores" STUB_NO_LIST=databases.app.bex.co
for name in bex-db-backup-s3 bex-kv-backup-s3; do
  refuses "a workspace's unmarked $name" "  tea-c/$name" STUB_SECRETS="$ready,$(secret tea-c "$name" old-shared)"
  refuses "a workspace's $name marked as another's" "  tea-c/$name" STUB_SECRETS="$ready,$(secret tea-c "$name" minted-a tea-a)"
  refuses "a workspace's $name with no key yet" "  tea-c/$name" STUB_SECRETS="$ready,$(secret tea-c "$name")"
  refuses "copies of $name it cannot list" "could not read the copies of $name" STUB_NO_LIST="metadata.name=$name"
done
refuses "a marked copy that holds the shared key" "  tea-c/bex-db-backup-s3" STUB_SECRETS="$ready,$(secret tea-c bex-db-backup-s3 shared-db tea-c)"
refuses "a restore that holds the shared key" "  restore-x/bex-db-backup-s3" STUB_SECRETS="$ready,$(secret restore-x bex-db-backup-s3 shared-db)"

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

# The managed policies of every workspace's two keys.
rendered() { sed 's|__BUCKET__|bex-tfstate|g' "infra/wasabi/$1-policy.json" | jq -cS .; }
reviewed="$(rendered tenant-backup)"
jobs_reviewed="$(rendered tenant-backup-jobs)"
# The policy's text if it asked for no name, and what one key for all held before
# the split, which did not either.
jq 'del(.Statement[].Condition.StringLike["aws:username"])' <<<"$reviewed" >"$STUBS/any-name.json"
jq --argjson jobs "$jobs_reviewed" '.Statement += ($jobs.Statement | (.. | strings) |= sub("t\\$\\{aws:username\\}"; "${aws:username}"))
  | del(.Statement[].Condition.StringLike["aws:username"])' "$STUBS/any-name.json" >"$STUBS/earlier.json"
jq . <<<"$reviewed" >"$STUBS/current.json"
jq . <<<"$jobs_reviewed" >"$STUBS/jobs.json"
jq 'del(.Statement[] | select(.Sid | test("Disk")))' <<<"$jobs_reviewed" >"$STUBS/earlier-jobs.json"
published() { jq -cS . "$STUBS/state/published${1:-}" 2>/dev/null || true; }
# grants <policy> <prefix>: every object and every listing it allows, and nothing that
# says more: no other statement, action or condition. Each statement asks for a
# user named <prefix> and 20 characters, as a workspace's is, or it is unexpected.
grants() {
  jq -r --arg user "$2????????????????????" 'def each: if type == "array" then .[] else . end;
    .Statement[] | (.Action | [each] | sort | join(",")) as $actions
    | if .Effect == "Allow" and $actions == "s3:ListBucket" and (.Condition | keys) == ["StringLike"]
          and (.Condition.StringLike | keys) == ["aws:username", "s3:prefix"] and .Condition.StringLike["aws:username"] == $user
      then "list \(.Resource)/\(.Condition.StringLike["s3:prefix"] | each)"
      elif .Effect == "Allow" and .Condition == {StringLike: {"aws:username": $user}} and
        $actions == "s3:AbortMultipartUpload,s3:DeleteObject,s3:GetObject,s3:ListMultipartUploadParts,s3:PutObject"
      then "objects \(.Resource | each)" else "unexpected \(tojson)" end' <<<"$1" | sed 's/arn:aws:s3::://' | LC_ALL=C sort
}
both() { for prefix in "$@"; do printf 'list %s\nobjects %s\n' "$prefix" "$prefix"; done | LC_ALL=C sort; }
# shellcheck disable=SC2016 # ${aws:username} is the policies' own variable
{
  if [ "$(grants "$reviewed" tea-)" = "$(both 'bex-tfstate/postgres/${aws:username}-*')" ]; then
    pass "the Postgres key's policy grants a workspace's user its own Postgres archives and nothing else"
  else
    fail "the Postgres key's policy grants: $(grants "$reviewed" tea-)"
  fi
  if [ "$(grants "$jobs_reviewed" ea-)" = "$(both 'bex-tfstate/postgres/logical-exports/t${aws:username}-*' \
       'bex-tfstate/keyvalue/t${aws:username}-*' 'bex-disk-snapshots/disks/t${aws:username}/*')" ]; then
    pass "the jobs key's policy grants a workspace's jobs user its own exports, Key Value backups and disk snapshots and nothing else"
  else
    fail "the jobs key's policy grants: $(grants "$jobs_reviewed" ea-)"
  fi
}
# proven <policy name ...>: the run first tried each text with users and policies
# of its own, all of which it deleted again, and printed no key.
proven() {
  local name made users
  for name in "$@"; do
    made="$(grep -En " create-policy --policy-name $name | create-policy-version --policy-arn [^ ]*/$name " <<<"$calls" | head -1)"
    [ -n "$made" ] && [ "$(head -n "${made%%:*}" <<<"$calls" | grep -Ec ' create-policy --policy-name bex-probe-| delete-policy ')" -ge 4 ] || return 1
  done
  users="$(sed -n 's/^root .* create-user --user-name \(t*ea-.*\)$/\1/p' <<<"$calls" | LC_ALL=C sort)"
  [ -n "$users" ] && [ "$users" = "$(sed -n 's/^root .* delete-user --user-name \(t*ea-.*\)$/\1/p' <<<"$calls" | LC_ALL=C sort)" ] &&
    ! compgen -G "$STUBS/state/bex-probe-*" >/dev/null && ! grep -Eq 'FAIL|warning:|stub-value' <<<"$out"
}
run provision tenant-policy
if [ "$rc" = 0 ] && [ "$(published)" = "$reviewed" ] && proven bex-tenant-backup; then
  pass "a missing workspace policy is created as reviewed, once its text is proven"
else
  fail "provision tenant-policy without one (exit $rc): $out"
fi
run provision tenant-policy STUB_POLICY="$STUBS/earlier.json" STUB_VERSIONS="v2 v3 v5 v7"
if [ "$rc" = 0 ] && [ "$(published)" = "$reviewed" ] && grep -q 'create-policy-version .* --set-as-default' <<<"$calls" &&
   ! grep -q delete-policy-version <<<"$calls" && grep -q '^-.*bex-disk-snapshots' <<<"$out" && ! grep -qx minted <<<"$calls" &&
   grep -q 'already in use follows it after about 12 minutes' <<<"$out" && proven bex-tenant-backup; then
  pass "a changed workspace policy becomes the default version once its text is proven, with the difference and the delay shown and no workspace's key minted"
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
if [ "$rc" = 0 ] && [ -z "$(published)" ] && ! grep -Eq 'delete-policy-version|create-' <<<"$calls" && grep -q '^-.*bex-disk-snapshots' <<<"$out"; then
  pass "DRY_RUN=1 shows the difference, and makes and publishes nothing"
else
  fail "provision tenant-policy DRY_RUN (exit $rc): $out"
fi
run provision tenant-policy DRY_RUN=1
if [ "$rc" = 0 ] && [ -z "$(published)" ] && ! grep -q create- <<<"$calls" && grep -q '^DRY_RUN: would prove .* publish it as bex-tenant-backup$' <<<"$out"; then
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
  pass "the reviewed policy is left as it is, in the form Wasabi returns it"
else
  fail "provision tenant-policy with nothing to change (exit $rc): $out"
fi

# What the store makes of a text decides, and a text that fails changes nothing.
another="FAIL  deny   a user with another name reads its own name's"
for case in "the store reads the condition otherwise|$STUBS/earlier.json|STUB_MISREAD=1|FAIL  allow  Postgres key writes its workspace's Postgres backup" \
  "there is no policy yet and the store reads the condition otherwise|none|STUB_MISREAD=1|FAIL  allow  Postgres key writes its workspace's Postgres backup" \
  "a user with another name can read|$STUBS/earlier.json|STUB_STRAY=head-object|$another Postgres backup" \
  "it asks for no name|$STUBS/earlier.json|TEXT=$STUBS/any-name.json|$another Postgres backup"; do
  IFS='|' read -r what installed setting refusal <<<"$case"
  [[ "$setting" != TEXT=* ]] || cp "${setting#TEXT=}" "$STUBS/repo/infra/wasabi/tenant-backup-policy.json"
  run provision tenant-policy STUB_POLICY="$installed" STUB_VERSIONS="v7 v10 v2 v11 v3" "$setting"
  cp infra/wasabi/tenant-backup-policy.json "$STUBS/repo/infra/wasabi/"
  if [ "$rc" != 0 ] && [ -z "$(published)" ] && ! grep -Eq 'create-policy-version|delete-policy-version|--policy-name bex-tenant' <<<"$calls" &&
     grep -qF "$refusal" <<<"$out" && grep -q '^error: infra/wasabi/tenant-backup-policy.json .* stays as it is$' <<<"$out" &&
     ! compgen -G "$STUBS/state/bex-probe-*" >/dev/null && grep -q ' delete-user ' <<<"$calls"; then
    pass "a text is not published when $what"
  else
    fail "provision tenant-policy when $what (exit $rc): $out"
  fi
done
run provision tenant-policy STUB_POLICY="$STUBS/current.json" STUB_JOBS_POLICY="$STUBS/earlier-jobs.json" STUB_VERSIONS=v7 STUB_STRAY="--key disks/"
if [ "$rc" != 0 ] && [ -z "$(published -jobs)" ] && grep -qF "$another disk snapshot" <<<"$out"; then
  pass "nor is the jobs key's"
else
  fail "provision tenant-policy with a jobs policy that answers another name (exit $rc): $out"
fi

# A Cluster that still leaves the empty-archive test to Barman needs the whole
# bucket, so the policy waits for the operator that marks it.
cluster() { # NAMESPACE/NAME OBJECT_STORE [ANNOTATIONS]
  jq -cn --arg id "$1" --arg store "$2" --argjson annotations "${3:-null}" '($id / "/") as [$ns, $name]
    | {metadata: {namespace: $ns, name: $name, annotations: $annotations},
       spec: {plugins: [{name: "barman-cloud.cloudnative-pg.io", isWALArchiver: true, parameters: {barmanObjectName: $store}}]}}'
}
marked='{"cnpg.io/skipEmptyWalArchiveCheck":"enabled"}'
{ cluster tea-a/dpg-marked bex-tenant-postgres "$marked"
  cluster bex-system/bex-db bex-db
  echo '{"metadata":{"namespace":"tea-a","name":"dpg-free"},"spec":{}}'; } | jq -s '{items: .}' >"$STUBS/marked.json"
{ jq -c '.items[]' "$STUBS/marked.json"
  cluster tea-b/dpg-unmarked bex-tenant-postgres
  cluster tea-c/dpg-off bex-tenant-postgres '{"cnpg.io/skipEmptyWalArchiveCheck":"disabled"}'; } | jq -s '{items: .}' >"$STUBS/unmarked.json"
run provision tenant-policy STUB_POLICY="$STUBS/earlier.json" STUB_VERSIONS="v7" STUB_CLUSTERS="$STUBS/marked.json"
if [ "$rc" = 0 ] && [ "$(published)" = "$reviewed" ] && grep -q '^the 1 archiving Postgres Clusters of stub-context ' <<<"$out"; then
  pass "the policy is published once every archiving tenant Cluster is marked; the platform's own and a Free one do not count"
else
  fail "provision tenant-policy with every Cluster marked (exit $rc): $out"
fi
for case in "a changed policy|STUB_POLICY=$STUBS/earlier.json" "a changed policy, DRY_RUN|STUB_POLICY=$STUBS/earlier.json DRY_RUN=1" "a first policy|" "a first policy, DRY_RUN|DRY_RUN=1"; do
  read -ra settings <<<"${case#*|}"
  for target in tenant-policy tenant-minter; do
    # tenant-minter leaves an installed policy as it is.
    [[ "$target" = tenant-policy || "$case" != *STUB_POLICY=* ]] || continue
    run provision "$target" STUB_VERSIONS="v7 v10 v2 v11 v3" STUB_CLUSTERS="$STUBS/unmarked.json" ${settings[@]+"${settings[@]}"}
    if [ "$rc" != 0 ] && [ -z "$(published)" ] && ! grep -Eq 'create-|delete-policy-version' <<<"$calls" &&
       [ "$(grep -E '^  [^ ]+/[^ ]+$' <<<"$out" | tr -d '\n')" = "  tea-b/dpg-unmarked  tea-c/dpg-off" ]; then
      pass "provision $target refuses ${case%%|*} while a Cluster is unmarked, and names it"
    else
      fail "provision $target of ${case%%|*} with unmarked Clusters (exit $rc): $out"
    fi
  done
done
run provision tenant-policy STUB_POLICY="$STUBS/earlier.json" STUB_VERSIONS="v7" STUB_CLUSTERS=refused
if [ "$rc" != 0 ] && [ -z "$(published)" ] && grep -q 'could not list the Postgres Clusters' <<<"$out"; then
  pass "Clusters that cannot be listed do not count as marked"
else
  fail "provision tenant-policy without a Cluster list (exit $rc): $out"
fi

# The policy is the account's, and the check above reads one cluster, so a
# version is published only where the keys that follow it are minted.
other=arn:aws:iam::210987654321:policy/bex-tenant-backup
for case in "without a minter|STUB_MINTER=none" "without a minter, DRY_RUN|STUB_MINTER=none DRY_RUN=1" \
  "with another account's minter|STUB_MINTER=$other" "whose minter cannot be read|STUB_MINTER=refused" \
  "with another account's minter and a marked Cluster|STUB_MINTER=$other STUB_CLUSTERS=$STUBS/marked.json" \
  "without a minter, another context confirmed|STUB_MINTER=none CONFIRM_CONTEXT=production"; do
  read -ra settings <<<"${case#*|}"
  for changed in "STUB_POLICY=$STUBS/earlier.json" "STUB_JOBS_POLICY=$STUBS/earlier-jobs.json"; do
    run provision tenant-policy STUB_POLICY="$STUBS/current.json" "$changed" STUB_MINTER_JOBS="$other" STUB_VERSIONS="v7 v10 v2 v11 v3" "${settings[@]}"
    if [ "$rc" != 0 ] && [ -z "$(published)$(published -jobs)" ] && ! grep -Eq 'create-|delete-policy-version|^minted$' <<<"$calls" &&
       grep -q '^error: .*bex-system/bex-tenant-backup-minter' <<<"$out" && grep -q '^error: .*stub-context' <<<"$out"; then
      pass "provision tenant-policy publishes no ${changed%%=*} from a cluster ${case%%|*}"
    else
      fail "provision tenant-policy, ${changed%%=*}, from a cluster ${case%%|*} (exit $rc): $out"
    fi
  done
done
for case in "a rebuilt cluster, once its context is confirmed|STUB_POLICY=$STUBS/earlier.json STUB_VERSIONS=v7 CONFIRM_CONTEXT=stub-context" \
  "a first cluster, with no policy yet|"; do
  read -ra settings <<<"${case#*|}"
  run provision tenant-policy STUB_MINTER=none ${settings[@]+"${settings[@]}"}
  if [ "$rc" = 0 ] && [ "$(published)" = "$reviewed" ]; then
    pass "the policy is published from ${case%%|*}"
  else
    fail "provision tenant-policy from ${case%%|*} (exit $rc): $out"
  fi
done

# The Postgres key loses everything but the archives, so its policy waits until
# nothing else of a workspace signs with it.
ws=tea-a
split="$({
  secret default bex-kv-backup-s3 shared-kv
  secret "$ws" bex-db-backup-s3 minted-a "$ws" "$ws/minted-a"
  secret "$ws" bex-kv-backup-s3 minted-j "$ws" ea-a/minted-j
  secret "$ws" bex-db-export-s3 minted-j "$ws" ea-a/minted-j
  secret "$ws" bex-disk-snapshot shared-disk
  secret tea-new bex-kv-backup-s3
} | join)"
# database <name> <export phase> <the Secret its exports are signed with>
database() {
  jq -cn --arg name "$1" --arg phase "$2" --arg secret "$3" '{metadata: {namespace: "tea-a", name: $name},
    status: {backupS3SecretName: $secret, exports: [{phase: $phase}]}}'
}
# job <name> <Secret> [condition]
job() {
  jq -cn --arg name "$1" --arg secret "$2" --arg ended "${3:-}" '{metadata: {namespace: "tea-a", name: $name},
    spec: {template: {spec: {containers: [{env: []}, {envFrom: [{secretRef: {name: $secret}}]}]}}},
    status: (if $ended == "" then {active: 1} else {conditions: [{type: $ended, status: "True"}]} end)}'
}
databases="$({ database dpg-moved available bex-db-export-s3; database dpg-old expired bex-db-backup-s3; } | join)"
jobs="$({ job kvbak-old bex-kv-backup-s3 Complete; job dskbak-old bex-disk-snapshot Failed; job oneoff srv-env; } | join)"
narrow() {
  run provision tenant-policy STUB_KEYS=workspace STUB_POLICY="$STUBS/earlier.json" STUB_VERSIONS=v7 \
    STUB_SECRETS="$split" STUB_DATABASES="$databases" STUB_RUNNING="$jobs" "$@"
  if grep -Eq 'stub-value|minted-|shared-' <<<"$out$calls"; then fail "provision tenant-policy printed a key or passed one as an argument: $out"; fi
}
narrow
if [ "$rc" = 0 ] && [ "$(published)" = "$reviewed" ] && [ -z "$(published -jobs)" ]; then
  pass "the Postgres policy is narrowed once every other Secret holds a jobs key"
else
  fail "provision tenant-policy on a split cluster (exit $rc): $out"
fi
# waits <what> <words of the refusal> [ENV=VALUE ...]
waits() {
  local what="$1" words="$2"
  shift 2
  narrow "$@"
  if [ "$rc" != 0 ] && [ -z "$(published)" ] && ! grep -Eq 'create-|delete-policy-version' <<<"$calls" && grep -qF -- "$words" <<<"$out"; then
    pass "the Postgres policy is not narrowed $what"
  else
    fail "provision tenant-policy $what (exit $rc), want the refusal '$words': $out"
  fi
}
waits "before the jobs policy exists" "run provision tenant-minter first" STUB_JOBS_POLICY=none DRY_RUN=1
waits "while the minter names no jobs policy" "run provision tenant-minter first" STUB_MINTER_JOBS=none
waits "then by a confirmed context either" "run provision tenant-minter first" STUB_MINTER_JOBS=none CONFIRM_CONTEXT=stub-context
waits "by an operator on the shared keys" "BEX_TENANT_BACKUP_KEYS=workspace" STUB_KEYS=shared
waits "nor made by one" "BEX_TENANT_BACKUP_KEYS=workspace" STUB_KEYS=shared STUB_POLICY=
waits "when the operator cannot be read" "could not read the operator" STUB_KEYS=refused
for name in bex-kv-backup-s3 bex-db-export-s3 bex-disk-snapshot; do
  waits "while a $name holds the Postgres user's key" "  tea-c/Secret/$name" STUB_SECRETS="$split,$(secret tea-c "$name" minted-c tea-c tea-c/minted-c)"
done
waits "while an operator from before the split runs" "  tea-c/Secret/bex-db-backup-s3" STUB_SECRETS="$split,$(secret tea-c bex-db-backup-s3 minted-c tea-c)"
waits "while an operator from before the split has written over a marked Secret" "  tea-c/Secret/bex-kv-backup-s3" \
  STUB_SECRETS="$split,$(secret tea-c bex-kv-backup-s3 minted-c tea-c ea-c/minted-j)"
for phase in created running available expiring; do
  waits "while an export that is $phase signs with its Secret" "  tea-a/Database/dpg-left" STUB_DATABASES="$databases,$(database dpg-left "$phase" bex-db-backup-s3)"
done
for name in bex-kv-backup-s3 bex-db-export-s3 bex-db-backup-s3 bex-disk-snapshot; do
  waits "while a Job that started with $name runs" "  tea-a/Job/running" STUB_RUNNING="$jobs,$(job running "$name")"
done
for list in "secrets -A -l" "databases.app.bex.co -A" "jobs.batch -A"; do
  waits "when it cannot list $list" "could not read which keys" STUB_NO_LIST="$list"
done

run provision tenant-policy STUB_POLICY="$STUBS/current.json" STUB_JOBS_POLICY="$STUBS/earlier-jobs.json" STUB_VERSIONS=v7
if [ "$rc" = 0 ] && [ -z "$(published)" ] && [ "$(published -jobs)" = "$jobs_reviewed" ] && proven bex-tenant-backup-jobs; then
  pass "a changed jobs policy is published on its own, once its text is proven"
else
  fail "provision tenant-policy over an earlier jobs policy (exit $rc): $out"
fi

# The minter comes first: it makes the jobs policy, proves it and names it to
# the operator, and the installed Postgres policy stays as it is meanwhile.
run provision tenant-minter STUB_POLICY="$STUBS/earlier.json" STUB_JOBS_POLICY=none STUB_MINTER_JOBS=none
# This stub never lists the policy it just made, so there is nothing to prove.
if [ "$rc" != 0 ] && [ "$(published -jobs)" = "$jobs_reviewed" ] && [ -z "$(published)$(installed)" ]; then
  pass "the minter is not installed when its jobs policy cannot be proved"
else
  fail "provision tenant-minter with a jobs policy it cannot prove (exit $rc) installed '$(installed)': $out"
fi
run provision tenant-minter STUB_POLICY="$STUBS/earlier.json" STUB_MINTER_JOBS=none STUB_INSTALLED=earlier
arn=arn:aws:iam::123456789012
if [ "$rc" = 0 ] && [ -z "$(published)$(published -jobs)" ] && [ "$(installed)" = bex-system/bex-tenant-backup-minter ] && ! grep -q FAIL <<<"$out" &&
   [ "$(jq -r '.stringData | "\(.POLICY_ARN) \(.JOBS_POLICY_ARN)"' <<<"$written")" = "$arn:policy/bex-tenant-backup $arn:policy/bex-tenant-backup-jobs" ] &&
   grep -q '^PASS  allow  jobs key writes its workspace.s Key Value backup' <<<"$out" && ! grep -q stub-value <<<"$out"; then
  pass "provision tenant-minter proves the jobs policy, names both to the operator and narrows nothing"
else
  fail "provision tenant-minter (exit $rc) installed '$(installed)': $out"
fi
# Each policy can be attached to its own kind of user alone.
attach="$(jq -r '.Statement[] | select(.Action == "iam:AttachUserPolicy") | "\(.Resource) \(.Condition.ArnEquals["iam:PolicyArn"])"' "$STUBS/state/minter-policy" 2>/dev/null)"
manage="$(jq -c '.Statement[] | select(.Sid == "ManageWorkspaceKeys") | .Resource' "$STUBS/state/minter-policy" 2>/dev/null)"
if [ "$attach" = "$arn:user/tea-* $arn:policy/bex-tenant-backup
$arn:user/ea-* $arn:policy/bex-tenant-backup-jobs" ] && [ "$manage" = "[\"$arn:user/tea-*\",\"$arn:user/ea-*\"]" ]; then
  pass "the minter attaches each policy to its own kind of user alone"
else
  fail "the minter may attach: $attach; and manages $manage"
fi
run provision tenant-minter STUB_POLICY="$STUBS/earlier.json" STUB_MINTER_JOBS=none STUB_JOBS_WIDE="--prefix keyvalue/ "
if [ "$rc" != 0 ] && [ -z "$(installed)" ] && [ ! -e "$STUBS/state/minter-policy" ] && grep -q "^FAIL  deny   jobs key lists every workspace's Key Value backups" <<<"$out"; then
  pass "a jobs key that reaches too much leaves the minter as it was"
else
  fail "provision tenant-minter with a wide jobs key (exit $rc) installed '$(installed)': $out"
fi

run verify tenant-policy STUB_POLICY="$STUBS/current.json"
if [ "$rc" = 0 ] && proven && ! grep -Eq 'create-policy-version|--policy-name bex-tenant' <<<"$calls" &&
   [[ "$(cat "$STUBS/state/user") t$(cat "$STUBS/state/jobs-user")" =~ ^tea-.{20}\ tea-.{20}$ ]]; then
  pass "verify tenant-policy proves both of a workspace's keys with users named as long as its own, and removes what it made"
else
  fail "verify tenant-policy (exit $rc): $out"
fi
for line in "allow  Postgres key writes its workspace's Postgres backup" "allow  Postgres key lists its workspace's Postgres backups" \
  "deny   Postgres key reads its workspace's Key Value backup" "deny   Postgres key overwrites its workspace's disk snapshot" \
  "deny   Postgres key deletes its workspace's logical export" "deny   Postgres key reads another workspace's Postgres backup" \
  "allow  jobs key writes its workspace's Key Value backup" "allow  jobs key reads its workspace's disk snapshot" \
  "allow  jobs key deletes its workspace's logical export" "deny   jobs key reads its workspace's Postgres backup" \
  "deny   jobs key overwrites another workspace's disk snapshot" "deny   jobs key asks for the bucket bex-tfstate (HeadBucket)" \
  "allow  a user with another name has a key that works" "deny   a user with another name overwrites its own name's Key Value backup"; do
  grep -qxF "PASS  $line" <<<"$out" || fail "verify tenant-policy did not show: $line: $out"
done
# Each wider grant fails the verification by itself, the one key for all of
# before the split among them.
for wide in "STUB_WIDE=--bucket bex-tfstate --max-keys|Postgres key lists the bucket bex-tfstate" \
  "STUB_WIDE=head-bucket|Postgres key asks for the bucket bex-tfstate (HeadBucket)" \
  "STUB_WIDE=--prefix postgres/ |Postgres key lists every workspace's Postgres backups" \
  "STUB_WIDE=/keyvalue/tea-|Postgres key overwrites its workspace's Key Value backup" \
  "STUB_WIDE=--key postgres/logical-exports/|Postgres key reads its workspace's logical export" \
  "STUB_WIDE=/disks/tea-|Postgres key overwrites its workspace's disk snapshot" \
  "STUB_JOBS_WIDE=--prefix keyvalue/ |jobs key lists every workspace's Key Value backups" \
  "STUB_JOBS_WIDE=--prefix postgres/tea-|jobs key lists its workspace's Postgres backups" \
  "STUB_JOBS_WIDE=--key postgres/tea-|jobs key reads its workspace's Postgres backup" \
  "STUB_JOBS_WIDE=s3|jobs key reads its workspace's Postgres backup" \
  "STUB_POLICY=$STUBS/any-name.json|a user with another name reads its own name's Postgres backup"; do
  run verify tenant-policy STUB_POLICY="$STUBS/current.json" "${wide%%|*}"
  if [ "$rc" != 0 ] && grep -qF "FAIL  deny   ${wide#*|}" <<<"$out" && grep -q ' delete-user ' <<<"$calls"; then
    pass "verify tenant-policy fails when the ${wide#*|}"
  else
    fail "verify tenant-policy when the ${wide#*|} (exit $rc): $out"
  fi
done

if [ "$failures" -ne 0 ]; then
  echo "error: $failures check(s) failed" >&2
  exit 1
fi
echo "all checks passed"
