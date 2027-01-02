#!/usr/bin/env bash
# Hermetic tests for restore tooling. Live recovery belongs in production drill
# records; CI only tests pure selection/validation/integrity and DRY_RUN safety.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TMP="$(mktemp -d "${TMPDIR:-/tmp}/bex-restore-test.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT
FAKE="$TMP/bin"
mkdir -p "$FAKE"

pass=0
fail() { echo "not ok: $*" >&2; exit 1; }
ok() { pass=$((pass + 1)); echo "ok $pass - $*"; }

cat >"$FAKE/aws" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'aws %s\n' "$*" >>"$RESTORE_TEST_CALLS"
if [[ " $* " == *" s3api list-objects-v2 "* ]]; then
  printf '%s\t%s\t%s\n' \
    'fixture/2026-07-31T03:00:00Z.rdb.gz' \
    'fixture/2026-08-01T03:00:00Z.rdb.gz' \
    'fixture/2026-07-30T03:00:00Z.rdb.gz'
  printf '%s\t%s\n' \
    'etcd-snapshots/etcd-2026-07-31T03:00:00Z.db.gz' \
    'etcd-snapshots/etcd-2026-08-01T03:00:00Z.db.gz'
  printf '%s\t%s\n' \
    'openbao-snapshots/openbao-2026-07-31T03:00:00Z.snap.gz' \
    'openbao-snapshots/openbao-2026-08-01T03:00:00Z.snap.gz'
  printf '%s\n' 'keyvalue/red-fixture/2026-08-01T03:00:00Z.rdb.gz'
  printf '%s\n' 'keyvalue/tea-restore-red-fixture/2026-08-02T03:00:00Z.rdb.gz'
  # ADR050: an age-encrypted object under an isolated prefix, so the pre-existing
  # plain-object selections above are unaffected.
  printf '%s\t%s\n' \
    'agefix/2026-07-31T03:00:00Z.rdb.gz' \
    'agefix/2026-08-01T03:00:00Z.rdb.gz.age'
  exit 0
fi
if [[ " $* " == *" s3 cp "* ]]; then
  destination="${!#}"
  /bin/cp "$RESTORE_TEST_ARCHIVE" "$destination"
  exit 0
fi
exit 1
EOF

cat >"$FAKE/docker" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'docker %s\n' "$*" >>"$RESTORE_TEST_CALLS"
if [[ " $* " == *" --keys-only "* ]]; then
  echo '/registry/app.bex.co/apps/default/fixture-app'
  exit 0
fi
if [[ " $* " == *" --print-value-only "* ]]; then
  echo '{"apiVersion":"app.bex.co/v1alpha1","kind":"App","metadata":{"name":"fixture-app","namespace":"default","uid":"strip-me"},"spec":{"image":"example.invalid/fixture"},"status":{"phase":"Running"}}'
  exit 0
fi
if [[ " $* " == *" run -d "* ]]; then
  echo fake-container-id
fi
# A container of the age image runs the fake age on what is mounted into it.
if [ -n "${RESTORE_AGE_IMAGE:-}" ] && [[ " $* " == *" $RESTORE_AGE_IMAGE "* ]]; then
  mounts=() args=()
  while [ "$1" != "$RESTORE_AGE_IMAGE" ]; do
    [ "$1" != -v ] || mounts+=("$2")
    shift
  done
  for arg in "${@:2}"; do
    for mount in "${mounts[@]}"; do
      IFS=: read -r host inside _ <<<"$mount"
      if [[ "$arg" == "$inside"/* ]]; then arg="$host${arg#"$inside"}"; break; fi
    done
    args+=("$arg")
  done
  exec age "${args[@]}"
fi
exit 0
EOF

cat >"$FAKE/kubectl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'kubectl %s\n' "$*" >>"$RESTORE_TEST_CALLS"
if [[ " $* " == *" get clusters.postgresql.cnpg.io "* ]]; then
  cat <<'JSON'
{"apiVersion":"postgresql.cnpg.io/v1","kind":"Cluster","metadata":{"name":"source-pg","namespace":"source"},"spec":{"instances":2,"imageName":"ghcr.io/cloudnative-pg/postgresql:18.4-system-trixie","affinity":{"nodeSelector":{"bex.co/pool":"platform"}},"storage":{"size":"5Gi","storageClass":"hcloud-volumes"},"resources":{"requests":{"cpu":"100m","memory":"256Mi"},"limits":{"cpu":"1","memory":"1Gi"}}}}
JSON
  exit 0
fi
if [[ " $* " == *" get objectstores.barmancloud.cnpg.io "* ]]; then
  cat <<'JSON'
{"apiVersion":"barmancloud.cnpg.io/v1","kind":"ObjectStore","metadata":{"name":"source-store","namespace":"source"},"spec":{"configuration":{"destinationPath":"s3://fixture/postgres","endpointURL":"https://s3.invalid","s3Credentials":{"accessKeyId":{"name":"backup-s3","key":"AWS_ACCESS_KEY_ID"},"secretAccessKey":{"name":"backup-s3","key":"AWS_SECRET_ACCESS_KEY"}}}}}
JSON
  exit 0
fi
if [[ " $* " == *" get secret "* ]]; then
  jq -n '{apiVersion: "v1", kind: "Secret", metadata: {name: "backup-s3", namespace: "source"},
    data: ({AWS_ACCESS_KEY_ID: "source-access", AWS_SECRET_ACCESS_KEY: "source-secret"} | map_values(@base64))}'
  exit 0
fi
if [[ " $* " == *" apply -f "* ]]; then
  # Keep the JSON objects; the namespace is YAML.
  if [ "${!#}" = - ]; then
    object="$(cat)"
    [[ "$object" != "{"* ]] || printf '%s\n' "$object" >>"$RESTORE_TEST_APPLIED"
  fi
  exit 0
fi
if [[ " $* " == *" wait "* ]]; then exit 0; fi
if [[ " $* " == *" exec restore-pg-1 "* ]]; then echo 1; exit 0; fi
exit 1
EOF

cat >"$FAKE/age" <<'EOF'
#!/usr/bin/env bash
# Fake age: records the call and "decrypts" by copying input -> output so the
# downstream gzip integrity check runs on the real fixture bytes.
set -euo pipefail
printf 'age %s\n' "$*" >>"$RESTORE_TEST_CALLS"
out=""; in=""; identity=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -d) shift ;;
    -i) identity="$2"; shift 2 ;;
    -o) out="$2"; shift 2 ;;
    *) in="$1"; shift ;;
  esac
done
if [ -n "${RESTORE_TEST_AGE_IDENTITY:-}" ]; then
  grep -Fxq "$RESTORE_TEST_AGE_IDENTITY" "$identity" || exit 1
fi
if [ "${RESTORE_TEST_AGE_FAIL:-0}" = 1 ]; then exit 1; fi
/bin/cp "$in" "$out"
EOF

chmod +x "$FAKE/aws" "$FAKE/docker" "$FAKE/kubectl" "$FAKE/age"
export PATH="$FAKE:$PATH"
export RESTORE_TEST_CALLS="$TMP/calls"
export RESTORE_TEST_APPLIED="$TMP/applied"
export RESTORE_SKIP_DOTENV=1
export TF_STATE_BUCKET=fixture
export TF_STATE_ENDPOINT=https://s3.invalid
export AWS_ACCESS_KEY_ID=fake
export AWS_SECRET_ACCESS_KEY=fake

printf 'synthetic snapshot bytes\n' >"$TMP/snapshot"
gzip -c "$TMP/snapshot" >"$TMP/valid.gz"
export RESTORE_TEST_ARCHIVE="$TMP/valid.gz"

# shellcheck source=scripts/ops/lib/restore.sh
source "$HERE/lib/restore.sh"
unset AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY
export TF_STATE_ACCESS_KEY=fake-access
export TF_STATE_SECRET_KEY=fake-secret
restore_load_dotenv "$TMP"
if [ "$AWS_ACCESS_KEY_ID" != fake-access ] || [ "$AWS_SECRET_ACCESS_KEY" != fake-secret ]; then
  fail "TF_STATE credential aliasing with RESTORE_SKIP_DOTENV=1"
fi
ok "environment-only TF_STATE credentials map to AWS CLI names"

restore_require_digest_image \
  'registry.example/recovery@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' \
  fixture
if (restore_require_digest_image 'registry.example/recovery:latest' fixture) \
  >"$TMP/output" 2>"$TMP/error"; then
  fail "mutable recovery image was accepted"
fi
grep -q 'must be pinned by an @sha256 digest' "$TMP/error" || \
  fail "mutable recovery image failure was not specific"
ok "credential-bearing recovery images require immutable sha256 digests"
latest="$(restore_latest_s3_uri s3://fixture/fixture/ .rdb.gz)"
[ "$latest" = 's3://fixture/fixture/2026-08-01T03:00:00Z.rdb.gz' ] || \
  fail "latest snapshot selection"
ok "latest snapshot is selected lexicographically by RFC3339 key"

# ADR050: latest selection spans plain and .age objects (transition-safe).
age_latest="$(restore_latest_s3_uri s3://fixture/agefix/ .rdb.gz)"
[ "$age_latest" = 's3://fixture/agefix/2026-08-01T03:00:00Z.rdb.gz.age' ] || \
  fail "age snapshot selection: $age_latest"
ok "latest selection picks the newest object across plain and .age suffixes"

# ADR050 §3: a per-store reader credential overrides the shared TF_STATE_* key.
export BEX_BACKUP_READER_KEYVALUE_ACCESS_KEY_ID=reader-access
export BEX_BACKUP_READER_KEYVALUE_SECRET_ACCESS_KEY=reader-secret
restore_prefer_reader_credential keyvalue
if [ "$AWS_ACCESS_KEY_ID" != reader-access ] || [ "$AWS_SECRET_ACCESS_KEY" != reader-secret ]; then
  fail "per-store reader credential did not override AWS credentials"
fi
restore_prefer_reader_credential bex-db 2>"$TMP/error"  # no env for bex-db ⇒ leaves reader creds untouched
[ "$AWS_ACCESS_KEY_ID" = reader-access ] || fail "absent reader credential must be a no-op"
[ ! -s "$TMP/error" ] || fail "a credential that is not the state key drew a warning: $(cat "$TMP/error")"
ok "per-store reader credential overrides the state key; absent one is a no-op"
unset BEX_BACKUP_READER_KEYVALUE_ACCESS_KEY_ID BEX_BACKUP_READER_KEYVALUE_SECRET_ACCESS_KEY
export AWS_ACCESS_KEY_ID=fake-access AWS_SECRET_ACCESS_KEY=fake-secret
restore_prefer_reader_credential keyvalue 2>"$TMP/error"
[ "$AWS_ACCESS_KEY_ID" = fake-access ] || fail "the state key must stay the fallback"
grep -q 'BEX_BACKUP_READER_KEYVALUE_ACCESS_KEY_ID.*provision-reader keyvalue' "$TMP/error" || \
  fail "a restore with the state key does not name the reader it lacks: $(cat "$TMP/error")"
ok "a restore that falls back to the state key names the missing reader and how to make it"

run_dry() {
  : >"$RESTORE_TEST_CALLS"
  output="$TMP/output"
  "$@" >"$output" 2>"$TMP/error" || {
    sed -n '1,80p' "$TMP/error" >&2
    fail "DRY_RUN command failed: $*"
  }
  if grep -Eq '^kubectl .*(apply|create|delete|patch|replace|exec|cp|rollout|port-forward|wait)( |$)' "$RESTORE_TEST_CALLS"; then
    fail "DRY_RUN attempted a Kubernetes mutation: $*"
  fi
  if grep -Eq '^aws .* s3 (rm|mv|sync|put-object|delete-object)( |$)' "$RESTORE_TEST_CALLS"; then
    fail "DRY_RUN attempted an object-store mutation: $*"
  fi
  grep -q 'DRY_RUN=1' "$output" || fail "DRY_RUN declaration missing: $*"
}

run_dry env DRY_RUN=1 "$HERE/restore-etcd.sh"
ok "etcd DRY_RUN restores locally, extracts a CR, and does not mutate Kubernetes/S3"

# The decrypted etcd snapshot is read only by the etcd-backup CronJob's reviewed
# pin: the script's default is that exact reference, and every container the
# DRY_RUN started ran it.
etcd_pin="$(sed -nE 's/^[[:space:]]+image: (registry\.k8s\.io\/etcd:[^[:space:]@]+@sha256:[0-9a-f]{64}).*/\1/p' \
  "$HERE/../../deploy/gitops/charts/etcd-backup/cronjob.yaml")"
[ -n "$etcd_pin" ] || fail "etcd-backup CronJob digest pin not found"
grep -qxF "IMAGE=\"$etcd_pin\"" "$HERE/restore-etcd.sh" || \
  fail "restore-etcd.sh default image differs from the etcd-backup CronJob pin $etcd_pin"
grep -q "^docker run .*$etcd_pin" "$RESTORE_TEST_CALLS" || \
  fail "etcd DRY_RUN did not run the reviewed digest"
! grep '^docker run ' "$RESTORE_TEST_CALLS" | grep -vqF "$etcd_pin" || \
  fail "etcd DRY_RUN ran a container other than the reviewed digest"
ok "etcd DRY_RUN runs only the etcd-backup CronJob's reviewed digest"

! grep '^docker run ' "$RESTORE_TEST_CALLS" | grep -vq ' --network none ' || \
  fail "an etcd container was started with a network"
! grep -qF '0.0.0.0' "$RESTORE_TEST_CALLS" || fail "the throwaway etcd listens beyond loopback"
ok "the etcd containers have no network and listen on loopback only"

! grep '^docker ' "$RESTORE_TEST_CALLS" | grep -qF '/bin/sh' || \
  fail "the etcd image was asked for /bin/sh, which it does not have"
# No etcd container can write to a host path, so the datastore is on the serving
# container's named volume, and that volume goes last, after its container.
! grep '^docker run ' "$RESTORE_TEST_CALLS" | grep -oE -- ' -v /[^ ]+' | grep -vq ':ro$' || \
  fail "an etcd container can write the restored datastore to the host"
volume="$(sed -nE 's/^docker run -d .* -v ([^/: ]+):.*/\1/p' "$RESTORE_TEST_CALLS")"
[ -n "$volume" ] || fail "the throwaway etcd does not serve from a named volume"
[ "$(tail -n 2 "$RESTORE_TEST_CALLS")" = "docker rm -f $volume
docker volume rm -f $volume" ] || fail "the restored datastore's volume $volume was not removed"
ok "the restored datastore stays in a Docker volume, which is removed at the end"

(umask 022; run_dry env DRY_RUN=1 "$HERE/restore-etcd.sh" --output-dir "$TMP/recovered")
[ -n "$(find "$TMP/recovered" -type f -name '*.json')" ] || fail "--output-dir holds no manifest"
open_modes="$(find "$TMP/recovered" \( -type d ! -perm 0700 \) -o \( -type f ! -perm 0600 \))"
[ -z "$open_modes" ] || fail "extracted manifests are not private to the caller: $open_modes"
ok "extracted etcd manifests are private to the caller under umask 022"

: >"$RESTORE_TEST_CALLS"
if env DRY_RUN=1 "$HERE/restore-etcd.sh" --image registry.k8s.io/etcd:3.6.5-0 \
  >"$TMP/output" 2>"$TMP/error"; then
  fail "mutable etcd image override was accepted"
fi
grep -q 'etcd image must be pinned by an @sha256 digest' "$TMP/error" || \
  fail "mutable etcd image failure was not specific"
[ ! -s "$RESTORE_TEST_CALLS" ] || fail "a refused etcd image still reached S3 or docker"
ok "etcd rejects tag-only image overrides before recovery"

mkdir "$TMP/reviewed"
cat >"$TMP/reviewed/app.json" <<'JSON'
{"apiVersion":"app.bex.co/v1alpha1","kind":"App","metadata":{"name":"fixture-app","namespace":"default"},"spec":{"image":"example.invalid/fixture"}}
JSON
: >"$RESTORE_TEST_CALLS"
"$HERE/restore-etcd.sh" --apply-dir "$TMP/reviewed" \
  --target-context restore-fixture --confirm APPLY-restore-fixture >/dev/null
[ "$(grep -c '^kubectl .* apply -f ' "$RESTORE_TEST_CALLS")" -eq 1 ] || \
  fail "reviewed etcd apply did not apply exactly one validated file"
ok "etcd apply phase validates and applies only reviewed JSON files"

cat >"$TMP/reviewed/unsafe.json" <<'JSON'
{"apiVersion":"app.bex.co/v1alpha1","kind":"App","metadata":{"name":"unsafe"},"spec":{},"status":{"phase":"Running"}}
JSON
: >"$RESTORE_TEST_CALLS"
if "$HERE/restore-etcd.sh" --apply-dir "$TMP/reviewed" \
  --target-context restore-fixture --confirm APPLY-restore-fixture \
  >"$TMP/output" 2>"$TMP/error"; then
  fail "unsafe reviewed manifest was accepted"
fi
[ ! -s "$RESTORE_TEST_CALLS" ] || fail "unsafe reviewed directory was partially applied"
ok "etcd apply phase validates the full directory before any write"

run_dry env DRY_RUN=1 "$HERE/restore-openbao.sh" \
  --target-namespace restore-bao-test --verify-path tenants/data/fixture
grep -q 'image: quay.io/openbao/openbao:2.5.5@sha256:' "$TMP/output" || \
  fail "OpenBao DRY_RUN did not render the reviewed digest"
grep -q 'name: openbao-restore-deny-all' "$TMP/output" || \
  fail "OpenBao DRY_RUN did not render the deny-all network policy"
ok "OpenBao DRY_RUN validates its snapshot and does not mutate Kubernetes/S3"

if env DRY_RUN=1 "$HERE/restore-openbao.sh" \
  --target-namespace restore-bao-test --verify-path tenants/data/fixture \
  --image quay.io/openbao/openbao:2.5.5 \
  >"$TMP/output" 2>"$TMP/error"; then
  fail "mutable OpenBao image override was accepted"
fi
grep -q 'must be pinned by an @sha256 digest' "$TMP/error" || \
  fail "mutable OpenBao image failure was not specific"
ok "OpenBao rejects tag-only image overrides before recovery"

run_dry env DRY_RUN=1 "$HERE/restore-postgres.sh" \
  --source-namespace source --source-cluster source-pg --object-store source-store \
  --server-name source-pg --target-namespace restore-pg-test \
  --database postgres --query 'SELECT 1' --expect 1 \
  --target-time 2026-08-01T03:00:00Z
grep -qF "archive key: a copy of the source's own (ObjectStore source-store has no reader)" "$TMP/output" || \
  fail "Postgres DRY_RUN does not say which key reads the archive"
ok "Postgres DRY_RUN renders plugin PITR intent using read-only discovery"

# The plan names the key, and the recovery namespace gets that key.
restore_pg() {
  : >"$RESTORE_TEST_APPLIED"
  env -u BEX_BACKUP_READER_BEX_DB_ACCESS_KEY_ID -u BEX_BACKUP_READER_BEX_DB_SECRET_ACCESS_KEY "$@" \
    "$HERE/restore-postgres.sh" \
    --source-namespace source --source-cluster source-pg --object-store bex-db \
    --server-name source-pg --target-namespace restore-pg-test \
    --database postgres --query 'SELECT 1' --expect 1 --confirm restore-pg-test \
    >"$TMP/output" 2>"$TMP/error" || fail "Postgres restore failed: $(cat "$TMP/error")"
}
restore_pg BEX_BACKUP_READER_BEX_DB_ACCESS_KEY_ID=reader-access \
  BEX_BACKUP_READER_BEX_DB_SECRET_ACCESS_KEY=reader-secret
grep -qF "archive key: the reader's (BEX_BACKUP_READER_BEX_DB_ACCESS_KEY_ID)" "$TMP/output" || \
  fail "a Postgres restore with the reader does not say so"
jq -es 'map(select(.kind == "Secret") | .stringData) ==
  [{AWS_ACCESS_KEY_ID: "reader-access", AWS_SECRET_ACCESS_KEY: "reader-secret"}]' \
  "$RESTORE_TEST_APPLIED" >/dev/null || fail "the recovery namespace did not get the reader"
! grep -qE 'reader-(access|secret)' "$TMP/output" "$TMP/error" "$RESTORE_TEST_CALLS" || \
  fail "a Postgres restore printed the reader or put it in argv"
for half in "" BEX_BACKUP_READER_BEX_DB_ACCESS_KEY_ID=reader-access; do
  restore_pg ${half:+"$half"}
  grep -q "archive key: a copy of the source's own (BEX_BACKUP_READER_BEX_DB_.* is not exported)" "$TMP/output" || \
    fail "a Postgres restore with the source's key does not say so"
  jq -es 'map(select(.kind == "Secret") | .data.AWS_ACCESS_KEY_ID | @base64d) == ["source-access"]' \
    "$RESTORE_TEST_APPLIED" >/dev/null || fail "the recovery namespace did not get the source's key"
done
ok "a Postgres restore says whether the reader's or the source's key reads the archive"

run_dry env DRY_RUN=1 "$HERE/restore-keyvalue.sh" \
  --id red-fixture --target-namespace restore-kv-test --verify-key fixture --expect value
! grep -q 'is not encrypted' "$TMP/error" || fail "a cluster without an age key was warned about its plain backup"
ok "KeyValue DRY_RUN checksum-validates the RDB and does not mutate Kubernetes/S3"

run_dry env DRY_RUN=1 "$HERE/restore-keyvalue.sh" \
  --id red-fixture --source-namespace tea-restore \
  --target-namespace restore-kv-test --verify-key fixture --expect value
grep -Fq 's3 cp --only-show-errors s3://fixture/keyvalue/tea-restore-red-fixture/2026-08-02T03:00:00Z.rdb.gz' \
  "$RESTORE_TEST_CALLS" || fail "Key Value restore did not choose the newest scoped snapshot"
ok "KeyValue DRY_RUN chooses the newest snapshot across both prefixes"

# The decrypted RDB is checked and served only by the operator's default
# Key Value image (kvDefaultImage), so a Valkey bump moves both.
kv_pin="$(sed -nE 's/^[[:space:]]*kvDefaultImage[[:space:]]*=[[:space:]]*"([^"]+@sha256:[0-9a-f]{64})".*/\1/p' \
  "$HERE/../../lego/operator/internal/controller/keyvalue_controller.go")"
[ -n "$kv_pin" ] || fail "operator kvDefaultImage digest pin not found"
grep -qxF "IMAGE=\"$kv_pin\"" "$HERE/restore-keyvalue.sh" || \
  fail "restore-keyvalue.sh default image differs from the operator's kvDefaultImage $kv_pin"
grep -qxF "          image: $kv_pin" "$TMP/output" || \
  fail "KeyValue DRY_RUN did not render the reviewed digest"
grep -q "^docker run .*$kv_pin /restore/dump.rdb" "$RESTORE_TEST_CALLS" || \
  fail "KeyValue RDB check did not run the reviewed digest"
ok "KeyValue DRY_RUN renders and runs the operator's reviewed Valkey digest"
! grep '^docker run ' "$RESTORE_TEST_CALLS" | grep -vq ' --network none ' || \
  fail "the KeyValue RDB check was started with a network"
ok "the KeyValue RDB check has no network"

: >"$RESTORE_TEST_CALLS"
if env DRY_RUN=1 "$HERE/restore-keyvalue.sh" \
  --id red-fixture --target-namespace restore-kv-test --verify-key fixture \
  --image valkey/valkey:8-alpine >"$TMP/output" 2>"$TMP/error"; then
  fail "mutable Valkey image override was accepted"
fi
grep -q 'Valkey image must be pinned by an @sha256 digest' "$TMP/error" || \
  fail "mutable Valkey image failure was not specific"
[ ! -s "$RESTORE_TEST_CALLS" ] || fail "a refused Valkey image still reached S3 or docker"
ok "KeyValue rejects tag-only image overrides before recovery"

# Every restore script that takes --image refuses a tag-only one the same way
# (the defaults themselves are scanned by image-pin-validate.sh).
for script in "$HERE"/restore-*.sh; do
  case "$script" in */restore.test.sh) continue ;; esac
  grep -q -- '--image)' "$script" || continue
  # shellcheck disable=SC2016 # the call is matched literally, not expanded
  grep -qF 'restore_require_digest_image "$IMAGE"' "$script" || \
    fail "$(basename "$script") accepts --image without restore_require_digest_image"
done
ok "every restore script with --image requires an @sha256 digest"

# ADR050 Tier A: an explicit .age snapshot is age-decrypted before the gzip check.
run_dry env DRY_RUN=1 AGE_BACKUP_PRIVATE_KEY=AGE-SECRET-KEY-1TESTONLY \
  "$HERE/restore-keyvalue.sh" --id red-fixture --target-namespace restore-kv-age \
  --verify-key fixture --expect value \
  --snapshot s3://fixture/keyvalue/red-fixture/2026-08-01T03:00:00Z.rdb.gz.age
grep -q '^age -d ' "$RESTORE_TEST_CALLS" || fail "age decrypt not invoked for an .age snapshot"
! grep -q 'is not encrypted' "$TMP/error" || fail "an encrypted snapshot was called unencrypted"
ok "encrypted .age snapshot is decrypted before the integrity check"

run_dry env DRY_RUN=1 AGE_BACKUP_PRIVATE_KEY=AGE-SECRET-KEY-1TESTONLY \
  "$HERE/restore-keyvalue.sh" --id red-fixture --target-namespace restore-kv-age \
  --verify-key fixture --expect value \
  --snapshot s3://fixture/keyvalue/red-fixture/2026-08-01T03:00:00Z.rdb.gz
[ "$(grep -cF 'warning: s3://fixture/keyvalue/red-fixture/2026-08-01T03:00:00Z.rdb.gz is not encrypted' "$TMP/error")" -eq 1 ] || \
  fail "a plain snapshot restored with a private key set did not draw one warning that names it"
ok "a plain snapshot is restored with a warning when a private key is set"

# Both rotation generations must reach age; the identity values never enter argv.
for identity in AGE-SECRET-KEY-1CURRENTTEST AGE-SECRET-KEY-1PREVIOUSTEST; do
  run_dry env DRY_RUN=1 AGE_BACKUP_PRIVATE_KEY=AGE-SECRET-KEY-1CURRENTTEST \
    AGE_BACKUP_PRIVATE_KEY_PREVIOUS=AGE-SECRET-KEY-1PREVIOUSTEST \
    RESTORE_TEST_AGE_IDENTITY="$identity" \
    "$HERE/restore-keyvalue.sh" --id red-fixture --target-namespace restore-kv-age \
    --verify-key fixture --expect value \
    --snapshot s3://fixture/keyvalue/red-fixture/2026-08-01T03:00:00Z.rdb.gz.age
  ! grep -q 'AGE-SECRET-KEY' "$RESTORE_TEST_CALLS" || fail "private age identity appeared in argv"
done
ok "current and previous age identities decrypt rotation-overlap snapshots"

if env DRY_RUN=1 AGE_BACKUP_PRIVATE_KEY=AGE-SECRET-KEY-1CURRENTTEST \
  AGE_BACKUP_PRIVATE_KEY_PREVIOUS=AGE-SECRET-KEY-1PREVIOUSTEST RESTORE_TEST_AGE_FAIL=1 \
  "$HERE/restore-keyvalue.sh" --id red-fixture --target-namespace restore-kv-age \
  --verify-key fixture --expect value \
  --snapshot s3://fixture/keyvalue/red-fixture/2026-08-01T03:00:00Z.rdb.gz.age \
  >"$TMP/output" 2>"$TMP/error"; then
  fail "failed age decryption fell through to restore"
fi
grep -q 'age decryption failed' "$TMP/error" || fail "decryption failure was not specific"
ok "rotation identities do not bypass decryption failure"

# Without a local age, the pinned image decrypts, also when the object is not in
# the destination's directory (restore-loki.sh keeps them apart).
mkdir "$TMP/fetched" "$TMP/decrypted"
cp "$TMP/valid.gz" "$TMP/fetched/object.age"
: >"$RESTORE_TEST_CALLS"
(
  # shellcheck disable=SC2329 # the library calls it
  command() { [ "$*" != "-v age" ] && builtin command "$@"; }
  export AGE_BACKUP_PRIVATE_KEY=AGE-SECRET-KEY-1TESTONLY RESTORE_TEST_AGE_IDENTITY=AGE-SECRET-KEY-1TESTONLY
  export RESTORE_AGE_IMAGE=registry.example/age@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
  restore_decrypt_if_age object.age "$TMP/fetched/object.age" "$TMP/decrypted/object.gz"
) >"$TMP/output" 2>&1 || fail "the age image did not decrypt an object from another directory: $(cat "$TMP/output")"
cmp -s "$TMP/valid.gz" "$TMP/decrypted/object.gz" || fail "the age image's output is not the object"
[ "$(ls -A "$TMP/decrypted")" = object.gz ] || fail "the private key file stayed behind"
grep -q '^docker run .*--network none ' "$RESTORE_TEST_CALLS" || fail "the age image was started with a network"
! grep -q 'AGE-SECRET-KEY' "$RESTORE_TEST_CALLS" || fail "private age identity appeared in argv"
ok "without a local age, the pinned image decrypts an object from another directory, with no network"

# Without the private key, an .age snapshot fails closed (no silent plaintext path).
if env DRY_RUN=1 "$HERE/restore-keyvalue.sh" --id red-fixture \
  --target-namespace restore-kv-age --verify-key fixture \
  --snapshot s3://fixture/keyvalue/red-fixture/2026-08-01T03:00:00Z.rdb.gz.age \
  >"$TMP/output" 2>"$TMP/error"; then
  fail "an .age snapshot decrypted without AGE_BACKUP_PRIVATE_KEY"
fi
grep -q 'AGE_BACKUP_PRIVATE_KEY is required' "$TMP/error" || fail "missing-key failure was not specific"
ok "an .age snapshot without the private key fails closed"

printf 'not a gzip stream\n' >"$TMP/corrupt"
export RESTORE_TEST_ARCHIVE="$TMP/corrupt"
if env DRY_RUN=1 "$HERE/restore-keyvalue.sh" \
  --id red-fixture --target-namespace restore-kv-test --verify-key fixture \
  >"$TMP/output" 2>"$TMP/error"; then
  fail "corrupt KeyValue snapshot was accepted"
fi
grep -q 'gzip integrity check failed' "$TMP/error" || fail "corrupt failure was not integrity-specific"
ok "corrupt snapshot fails closed before restore"

export RESTORE_TEST_ARCHIVE="$TMP/valid.gz"
if env DRY_RUN=1 "$HERE/restore-keyvalue.sh" \
  --id red_bad --target-namespace restore-kv-test --verify-key fixture \
  >"$TMP/output" 2>"$TMP/error"; then
  fail "invalid KeyValue id was accepted"
fi
ok "invalid resource parameter fails closed"

if env DRY_RUN=1 "$HERE/restore-postgres.sh" \
  --source-namespace source --source-cluster source-pg --object-store source-store \
  --server-name source-pg --target-namespace production \
  --database postgres --query 'SELECT 1' >"$TMP/output" 2>"$TMP/error"; then
  fail "non-throwaway Postgres target was accepted"
fi
grep -q 'must start with restore-' "$TMP/error" || fail "target safety failure was unclear"
ok "non-throwaway target namespace fails closed"

echo "1..$pass"
