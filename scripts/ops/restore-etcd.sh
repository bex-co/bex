#!/usr/bin/env bash
# ADR011 Path A: restore a snapshot only into a local throwaway etcd, extract
# selected bex CRs, and optionally apply the sanitized manifests to an explicitly
# named restore-* kube context. This script cannot perform Path B/in-place work.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../.." && pwd)"
# shellcheck source=scripts/ops/lib/restore.sh
source "$HERE/lib/restore.sh"

usage() {
  cat <<'EOF'
Usage:
  DRY_RUN=1 scripts/ops/restore-etcd.sh [--snapshot latest|s3://bucket/key.db.gz] \
    [--image registry.k8s.io/etcd:TAG@sha256:DIGEST] [--output-dir DIR]

  scripts/ops/restore-etcd.sh [same options] --output-dir DIR

  scripts/ops/restore-etcd.sh --apply-dir DIR --target-context restore-NAME \
    --confirm APPLY-restore-NAME

Default extracted prefixes are Apps, Databases, and KeyValues. --prefix may be
repeated for another /registry/... prefix. Extraction never contacts Kubernetes.
--apply-dir is a separate, no-S3 phase: every reviewed JSON file is validated,
then only those exact files are applied to a context whose name starts restore-.
EOF
}

SNAPSHOT="latest"
# The etcd-backup CronJob's reviewed pin
# (deploy/gitops/charts/etcd-backup/cronjob.yaml). The decrypted snapshot is
# read and served only by a digest-pinned image, like every recovery container
# (scripts/ops/lib/restore.sh); its etcd 3.6 etcdutl restores the cluster's 3.6
# snapshots.
IMAGE="registry.k8s.io/etcd:3.6.8-0@sha256:397189418d1a00e500c0605ad18d1baf3b541a1004d768448c367e48071622e5"
OUTPUT_DIR=""
APPLY_DIR=""
TARGET_CONTEXT=""
CONFIRM=""
PREFIXES=(
  /registry/app.bex.co/apps/
  /registry/app.bex.co/databases/
  /registry/app.bex.co/keyvalues/
)
CUSTOM_PREFIX=0

while [ "$#" -gt 0 ]; do
  case "$1" in
    --snapshot) SNAPSHOT="${2:-}"; shift 2 ;;
    --image) IMAGE="${2:-}"; shift 2 ;;
    --output-dir) OUTPUT_DIR="${2:-}"; shift 2 ;;
    --prefix)
      [ "$CUSTOM_PREFIX" -eq 1 ] || { PREFIXES=(); CUSTOM_PREFIX=1; }
      PREFIXES+=("${2:-}"); shift 2 ;;
    --apply-dir) APPLY_DIR="${2:-}"; shift 2 ;;
    --target-context) TARGET_CONTEXT="${2:-}"; shift 2 ;;
    --confirm) CONFIRM="${2:-}"; shift 2 ;;
    --in-place|--path-b) restore_die "in-place etcd restore is forbidden; ADR011 Path B remains prose-only" ;;
    -h|--help) usage; exit 0 ;;
    *) restore_die "unknown argument: $1" ;;
  esac
done

restore_require_command jq

if [ -n "$APPLY_DIR" ]; then
  restore_require_command kubectl
  [ "${DRY_RUN:-0}" != "1" ] || restore_die "--apply-dir is unavailable in DRY_RUN mode"
  [ -d "$APPLY_DIR" ] || restore_die "--apply-dir must be an existing directory"
  [[ "$TARGET_CONTEXT" == restore-* ]] || \
    restore_die "--target-context must start with restore-"
  [ "$CONFIRM" = "APPLY-$TARGET_CONTEXT" ] || \
    restore_die "refusing apply: rerun with --confirm APPLY-$TARGET_CONTEXT"
  reviewed=()
  while IFS= read -r -d '' file; do
    jq -e '
      type == "object" and
      (.apiVersion | type == "string") and (.kind | type == "string") and
      (.metadata.name | type == "string") and
      (has("status") | not) and
      (.metadata | ([has("uid"), has("resourceVersion"), has("creationTimestamp"),
                     has("managedFields"), has("finalizers"), has("ownerReferences"),
                     has("deletionTimestamp")] | any | not))
    ' "$file" >/dev/null || restore_die "reviewed manifest failed safety validation: $file"
    reviewed+=("$file")
  done < <(find "$APPLY_DIR" -maxdepth 1 -type f -name '*.json' -print0)
  [ "${#reviewed[@]}" -gt 0 ] || restore_die "--apply-dir contains no JSON manifests"
  for file in "${reviewed[@]}"; do
    kubectl --context "$TARGET_CONTEXT" apply -f "$file"
  done
  echo "applied ${#reviewed[@]} reviewed manifest(s) only to context $TARGET_CONTEXT"
  exit 0
fi

restore_require_command docker
for prefix in "${PREFIXES[@]}"; do
  [[ "$prefix" == /registry/*/ ]] || restore_die "--prefix must start /registry/ and end /"
  [[ "$prefix" != *$'\n'* ]] || restore_die "invalid registry prefix"
done
restore_require_digest_image "$IMAGE" "etcd image"

restore_load_dotenv "$REPO_ROOT"
restore_prefer_reader_credential etcd
bucket="${RESTORE_S3_BUCKET_NAME:-${TF_STATE_BUCKET:-}}"
[ -n "$bucket" ] || restore_die "TF_STATE_BUCKET (or RESTORE_S3_BUCKET_NAME) is required"
restore_resolve_snapshot "$SNAPSHOT" "s3://$bucket/etcd-snapshots/" ".db.gz"

umask 077 # the snapshot and the manifests are for the caller alone
scratch="$(mktemp -d "${TMPDIR:-/tmp}/bex-etcd-restore.XXXXXX")"
# The restored datastore lives in a Docker volume named after its container, so
# Docker owns its files and can remove them. The etcd containers have no
# network; this script talks to them through docker exec.
container="bex-etcd-restore-$$"
cleanup() {
  docker rm -f "$container" >/dev/null 2>&1 || true
  docker volume rm -f "$container" >/dev/null || \
    echo "warning: the restored datastore is still in Docker volume $container; remove it with: docker volume rm $container" >&2
  rm -rf "$scratch"
}
trap cleanup EXIT

download="$scratch/download"
archive="$scratch/snapshot.db.gz"
snapshot_file="$scratch/snapshot.db"
restore_fetch_snapshot "$RESTORE_SNAPSHOT_URI" "$download"
restore_decrypt_if_age "$RESTORE_SNAPSHOT_URI" "$download" "$archive"
restore_gunzip_checked "$archive" "$snapshot_file"
docker run --rm --network none -v "$scratch:/work:ro" \
  --entrypoint /usr/local/bin/etcdutl "$IMAGE" \
  snapshot status /work/snapshot.db -w json >/dev/null || \
  restore_die "etcd snapshot integrity/status check failed"
docker run --rm --network none -v "$scratch:/work:ro" -v "$container:/data" \
  --entrypoint /usr/local/bin/etcdutl "$IMAGE" \
  snapshot restore /work/snapshot.db --data-dir /data/restored >/dev/null
docker run -d --name "$container" --network none -v "$container:/data" \
  --entrypoint /usr/local/bin/etcd "$IMAGE" \
  --name default --data-dir /data/restored \
  --listen-client-urls http://127.0.0.1:2379 \
  --advertise-client-urls http://127.0.0.1:2379 \
  --listen-peer-urls http://127.0.0.1:2380 >/dev/null
for _ in $(seq 1 60); do
  if docker exec "$container" /usr/local/bin/etcdctl endpoint health >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
docker exec "$container" /usr/local/bin/etcdctl endpoint health >/dev/null 2>&1 || \
  restore_die "throwaway etcd did not become healthy"

if [ -n "$OUTPUT_DIR" ]; then
  if [ -d "$OUTPUT_DIR" ] && find "$OUTPUT_DIR" -mindepth 1 -maxdepth 1 -print -quit | grep -q .; then
    restore_die "--output-dir must be empty; refusing to mix reviewed and newly extracted files"
  fi
  mkdir -p "$OUTPUT_DIR"
  manifest_dir="$(cd "$OUTPUT_DIR" && pwd)"
else
  manifest_dir="$scratch/manifests"
  mkdir -p "$manifest_dir"
fi

count=0
for prefix in "${PREFIXES[@]}"; do
  keys_file="$scratch/keys.$count"
  docker exec "$container" /usr/local/bin/etcdctl \
    get "$prefix" --prefix --keys-only >"$keys_file"
  while IFS= read -r key; do
    [[ "$key" == "$prefix"* ]] || continue
    raw="$scratch/value.raw"
    value="$scratch/value.json"
    docker exec "$container" /usr/local/bin/etcdctl \
      get "$key" --print-value-only >"$raw"
    if jq -e . "$raw" >/dev/null 2>&1; then
      cp "$raw" "$value"
    else
      # Kubernetes prefixes stored JSON with the four bytes "k8s\0".
      tail -c +5 "$raw" >"$value"
      jq -e . "$value" >/dev/null 2>&1 || \
        restore_die "stored value at $key was not Kubernetes JSON"
    fi
    kind="$(jq -r '.kind // empty' "$value")"
    namespace="$(jq -r '.metadata.namespace // "default"' "$value")"
    name="$(jq -r '.metadata.name // empty' "$value")"
    if [ -z "$kind" ] || [ -z "$name" ]; then
      restore_die "stored value at $key lacked kind/name"
    fi
    safe="$(printf '%s-%s-%s' "$kind" "$namespace" "$name" | tr -c 'A-Za-z0-9._-' '-')"
    jq '
      del(.metadata.uid, .metadata.resourceVersion, .metadata.creationTimestamp,
          .metadata.generation, .metadata.managedFields, .metadata.finalizers,
          .metadata.ownerReferences, .metadata.deletionTimestamp, .status)
    ' "$value" >"$manifest_dir/$safe.json"
    echo "extractable: $kind $namespace/$name"
    count=$((count + 1))
  done <"$keys_file"
done
[ "$count" -gt 0 ] || restore_die "snapshot contained no resources under the selected prefixes"

echo "etcd snapshot status passed; extracted $count sanitized manifest(s)"
if [ -n "$OUTPUT_DIR" ]; then
  echo "manifests written to $manifest_dir"
else
  echo "DRY_RUN preview used temporary manifests; pass --output-dir to retain them"
fi
restore_print_dry_run
