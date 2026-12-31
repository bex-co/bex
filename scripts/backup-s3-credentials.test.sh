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
# exists. STUB_CLUSTERS is the CloudNativePG Cluster list, by default none, and
# "refused" when it cannot be read. STUB_MINTER is the policy the cluster's
# tenant backup minter names, by default the installed one; "none" is no minter,
# and "refused" one that cannot be read.
cat >"$STUBS/bin/kubectl" <<'EOF_STUB'
#!/usr/bin/env bash
echo "$*" >>"$STUB_CALLS"
case "$*" in
  "get secrets -A "*) echo '{"items":[]}' ;;
  "config current-context") echo stub-context ;;
  "get clusters.postgresql.cnpg.io -A -o json")
    [ "${STUB_CLUSTERS:-}" != refused ] || { echo 'Error from server (Forbidden)' >&2; exit 1; }
    cat "${STUB_CLUSTERS:-/dev/stdin}" <<<'{"items":[]}' ;;
  "-n bex-system get secret bex-tenant-backup-minter --ignore-not-found -o json")
    case "${STUB_MINTER:=arn:aws:iam::123456789012:policy/bex-tenant-backup}" in
      none) ;;
      refused) echo 'Error from server (Forbidden)' >&2; exit 1 ;;
      *) jq -cn --arg arn "$STUB_MINTER" '{data: {POLICY_ARN: ($arn | @base64)}}' ;;
    esac ;;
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
# own: it reaches that user's objects and listings, or with STUB_WIDE everything.
# The key "reader" is a store's reader: it gets, and lists its own prefix, or
# with STUB_WIDE everything. The key "barman" is bex-db's writer, which reads too.
cat >"$STUBS/bin/docker" <<'EOF_STUB'
#!/usr/bin/env bash
all="$*"
# The AWS CLI reads an upload on stdin to its end, so the stub does too: one
# that exits first can leave the writer a closed pipe, which fails the caller's
# pipeline under pipefail.
case "$all" in *" s3 cp - "*) cat >/dev/null ;; esac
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
    if [ -n "${STUB_WIDE:-}" ] && [[ "$all" == *$STUB_WIDE* ]]; then exit 0; fi
    case "$all" in
      *"s3://bex-disk-snapshots/disks/$user/"* | *"s3://bex-tfstate/postgres/$user-"* | *" --prefix disks/$user/"* | \
      *" --bucket bex-tfstate --prefix postgres/$user-"* | *" --bucket bex-tfstate --prefix postgres/logical-exports/$user-"* | \
      *" --bucket bex-tfstate --prefix keyvalue/$user-"*) exit 0 ;;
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
  rm -rf "$STUBS/state"
  mkdir "$STUBS/state"
  rc=0
  out="$(env -i PATH="$STUBS/bin:$PATH" HOME="$HOME" TMPDIR="$STUBS/tmp" STUB_CALLS="$STUBS/calls" STUB_WRITTEN="$STUBS/written" STUB_STATE="$STUBS/state" BEX_RETRY_SECONDS=0 \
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

readers() { sed -n 's/^BEX_BACKUP_READER_\([A-Z_]*\)_ACCESS_KEY_ID=minted$/\1/p' "$STUBS/readers" | paste -sd ' ' -; }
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
# Every listing it grants is of the workspace's own names: a bucket-wide one
# would be the only statement without a condition, or with another one.
if jq -e '[.Statement[] | select(.Effect == "Allow" and any(.Action | if type == "array" then .[] else . end; test("^s3:(ListBucket|List\\*|\\*)$")))]
    | length == 2 and all(.[]; (.Condition // {} | keys) == ["StringLike"] and (.Condition.StringLike | keys) == ["s3:prefix"]
        and all(.Condition.StringLike["s3:prefix"][]; test("^[a-z/-]+/\\$\\{aws:username\\}[-/]\\*$")))' <<<"$reviewed" >/dev/null; then
  pass "the workspace policy lists a workspace's own prefixes only"
else
  fail "the workspace policy grants a listing that is not held to the workspace's own prefixes: $(jq -c '.Statement[] | select(any(.Action[]; . == "s3:ListBucket"))' <<<"$reviewed")"
fi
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
    run provision "$target" STUB_VERSIONS="v7 v10 v2 v11 v3" STUB_CLUSTERS="$STUBS/unmarked.json" ${settings[@]+"${settings[@]}"}
    if [ "$rc" != 0 ] && [ -z "$(published)" ] && ! grep -Eq 'create-policy|delete-policy-version' <<<"$calls" &&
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
  for target in tenant-policy tenant-minter; do
    run provision "$target" STUB_POLICY="$STUBS/earlier.json" STUB_VERSIONS="v7 v10 v2 v11 v3" "${settings[@]}"
    if [ "$rc" != 0 ] && [ -z "$(published)" ] && ! grep -Eq 'create-policy|delete-policy-version|^minted$' <<<"$calls" &&
       grep -q '^error: .*bex-system/bex-tenant-backup-minter' <<<"$out" && grep -q '^error: .*stub-context' <<<"$out"; then
      pass "provision $target publishes nothing from a cluster ${case%%|*}"
    else
      fail "provision $target from a cluster ${case%%|*} (exit $rc): $out"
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

run verify tenant-policy STUB_POLICY="$STUBS/current.json"
if [ "$rc" = 0 ] && ! grep -q FAIL <<<"$out" && grep -q 'deny   workspace key overwrites another workspace.s disk snapshot' <<<"$out" &&
   grep -q "^root .*delete-user --user-name $(cat "$STUBS/state/user")\$" <<<"$calls" && ! grep -q stub-value <<<"$out"; then
  pass "verify tenant-policy writes under its own snapshot prefix, is refused under another's, and removes its user"
else
  fail "verify tenant-policy (exit $rc): $out"
fi
for listing in "its own postgres/" "its own postgres/logical-exports/" "its own keyvalue/"; do
  grep -qxF "PASS  allow  workspace key lists $listing" <<<"$out" || fail "verify tenant-policy did not try listing $listing: $out"
done
# Each wider listing fails the verification by itself.
for wide in "--bucket bex-tfstate --max-keys|lists the backup bucket" "head-bucket|asks for the backup bucket (HeadBucket)" \
  "--prefix postgres/ |lists every workspace's postgres/" "--prefix keyvalue/ |lists every workspace's keyvalue/" \
  "--prefix postgres/tea-|lists another workspace's postgres/"; do
  run verify tenant-policy STUB_POLICY="$STUBS/current.json" STUB_WIDE="${wide%%|*}"
  if [ "$rc" != 0 ] && grep -qF "FAIL  deny   workspace key ${wide#*|}" <<<"$out" && grep -q ' delete-user ' <<<"$calls"; then
    pass "verify tenant-policy fails on a key that ${wide#*|}"
  else
    fail "verify tenant-policy with a key that ${wide#*|} (exit $rc): $out"
  fi
done
run verify tenant-policy STUB_POLICY="$STUBS/current.json" STUB_WIDE=s3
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
