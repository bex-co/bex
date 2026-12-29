#!/usr/bin/env bash
# Restore Prometheus's blocks from the metrics backup (prometheus-blocks/ in the
# backup bucket, written by deploy/gitops/charts/prometheus-backup) into a data
# directory, or into a running server's own data directory through its pod.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../.." && pwd)"
# shellcheck source=scripts/ops/lib/restore.sh
source "$HERE/lib/restore.sh"

usage() {
  cat <<'EOF'
Usage:
  scripts/ops/restore-prometheus.sh DEST-DIR [--since RFC3339]
  scripts/ops/restore-prometheus.sh --pod NAMESPACE/POD [--container NAME] \
    [--data DIR] [--since RFC3339]

Restores every backed-up block whose maxTime is after --since (default: 30
days ago, the server's retention) that the target does not already hold. Each
block is written to <ulid>.tmp-for-creation, which Prometheus ignores, and
renamed to <ulid> only when whole. A running server loads it within a minute.

DEST-DIR is a local directory: a throwaway server's data directory, or a
drill's. --pod restores into a cluster's server through its pod. POD may be
deploy/prometheus-server; DIR defaults to /data. Use it after a rebuild too:
let the new server start, then restore into it. Its own blocks begin after
the restored ones end, so none overlaps. Decryption runs here, never in the
cluster (ADR050).

Reads the bucket with BEX_BACKUP_READER_PROMETHEUS_ACCESS_KEY_ID/_SECRET_ACCESS_KEY
(scripts/backup-s3-credentials.sh provision prometheus records them), or else
TF_STATE_*, as the other restore scripts do; never the CronJob's writer, which
cannot read. .age objects need AGE_BACKUP_PRIVATE_KEY. All come from the
environment or the gitignored .env, and none is printed. A block that fails is
named and left out, and the run exits 1.
EOF
}

DEST=""
POD=""
CONTAINER=""
DATA=/data
SINCE=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --since) SINCE="${2:-}"; shift 2 ;;
    --pod) POD="${2:-}"; shift 2 ;;
    --container) CONTAINER="${2:-}"; shift 2 ;;
    --data) DATA="${2:-}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    -*) restore_die "unknown argument: $1" ;;
    *) [ -z "$DEST" ] || restore_die "one destination only"; DEST="$1"; shift ;;
  esac
done
if [ -n "$POD" ]; then
  [ -z "$DEST" ] || restore_die "give DEST-DIR or --pod, not both"
  [[ "$POD" == */* ]] || restore_die "--pod must be NAMESPACE/POD"
  restore_require_command kubectl
else
  [ -n "$DEST" ] || { usage >&2; exit 2; }
  [ -z "$CONTAINER" ] || restore_die "--container needs --pod"
fi
restore_require_command python3

if [ -n "$SINCE" ]; then
  restore_validate_rfc3339 "$SINCE"
  since_ms="$(python3 -c 'import datetime, sys; print(int(datetime.datetime.fromisoformat(sys.argv[1].replace("Z", "+00:00")).timestamp() * 1000))' "$SINCE")"
else
  since_ms="$(( ($(date +%s) - 30 * 86400) * 1000 ))"
fi

restore_load_dotenv "$REPO_ROOT"
restore_prefer_reader_credential prometheus
[ -n "${AWS_ACCESS_KEY_ID:-}" ] && [ -n "${AWS_SECRET_ACCESS_KEY:-}" ] || \
  restore_die "no credential reads the bucket: set BEX_BACKUP_READER_PROMETHEUS_ACCESS_KEY_ID/_SECRET_ACCESS_KEY, or TF_STATE_ACCESS_KEY/_SECRET_KEY"
bucket="${RESTORE_S3_BUCKET_NAME:-${TF_STATE_BUCKET:-}}"
[ -n "$bucket" ] || restore_die "TF_STATE_BUCKET (or RESTORE_S3_BUCKET_NAME) is required"

work="$(mktemp -d "${TMPDIR:-/tmp}/bex-prometheus-restore.XXXXXX")"
trap 'rm -rf "$work"' EXIT

if [ -n "$POD" ]; then
  namespace="${POD%%/*}"
  target="${POD#*/}"
  container_args=()
  [ -z "$CONTAINER" ] || container_args=(-c "$CONTAINER")
  kubectl -n "$namespace" exec "$target" "${container_args[@]}" -- ls -1 "$DATA" >"$work/present" || \
    restore_die "cannot list $DATA in $POD"
  DEST="$work/blocks"
  mkdir "$DEST"
else
  mkdir -p "$DEST"
  ls -1 "$DEST" >"$work/present"
fi

restore_s3_args
restore_aws "${RESTORE_S3_ARGS[@]}" s3api list-objects-v2 --bucket "$bucket" \
  --prefix prometheus-blocks/ --query 'Contents[].Key' --output text >"$work/listing"

# Keys are prometheus-blocks/<ulid>_<minTime>_<maxTime>_<lineage>.tar.gz[.age],
# newest first. A compacted block and its sources are both in the bucket only
# until the backup's next run deletes the sources; Prometheus merges the
# overlap if a restore takes both.
tr '\t' '\n' <"$work/listing" | python3 -c '
import re, sys
since, present = int(sys.argv[1]), set(open(sys.argv[2]).read().split())
key_re = re.compile(r"^prometheus-blocks/([0-9A-HJKMNP-TV-Z]{26})_(-?\d+)_(-?\d+)_[0-9A-HJKMNP-TV-Z]{26}\.tar\.gz(\.age)?$")
blocks = {}
for line in sys.stdin:
    m = key_re.match(line.strip())
    if m and int(m[3]) > since and m[1] not in present:
        blocks.setdefault(m[1], (int(m[3]), m[0]))
for _, key in sorted(blocks.values(), reverse=True):
    print(key)
' "$since_ms" "$work/present" >"$work/selected"

# extract <archive> <ulid> <dir>: unpack <ulid>/... into <dir>, refusing any
# member that is not a plain file or directory under <ulid>/, or whose name has
# an empty, . or .. part, and check that meta.json names the block. A truncated
# archive fails here. It writes each file itself, with no mode or owner from the
# archive, instead of tarfile's extract(filter="data"): macOS's python3 (3.9)
# has no extraction filter, and this is as strict on every python3.
extract() {
  python3 -c '
import json, os, shutil, sys, tarfile, zlib
archive, ulid, out = sys.argv[1:]
try:
    with tarfile.open(archive, "r:gz") as tar:
        for m in tar:
            name = m.name.rstrip("/")
            if name == ulid:
                continue
            head, _, rel = name.partition("/")
            parts = rel.split("/")
            if head != ulid or {"", ".", ".."} & set(parts) or not (m.isfile() or m.isdir()):
                sys.exit(f"unexpected member {m.name!r}")
            path = os.path.join(out, *parts)
            if m.isdir():
                os.makedirs(path, 0o755, exist_ok=True)
                continue
            os.makedirs(os.path.dirname(path), 0o755, exist_ok=True)
            with tar.extractfile(m) as src, open(path, "xb") as dst:
                shutil.copyfileobj(src, dst)
    with open(os.path.join(out, "meta.json")) as f:
        if json.load(f).get("ulid") != ulid:
            sys.exit("meta.json names another block")
except (OSError, EOFError, ValueError, tarfile.TarError, zlib.error) as e:
    sys.exit(f"{type(e).__name__}: {e}")
' "$@"
}

deliver() {
  local ulid="$1"
  # COPYFILE_DISABLE: macOS's tar would otherwise add ._ files for extended attributes.
  COPYFILE_DISABLE=1 tar -C "$DEST/$ulid" -cf - . | kubectl -n "$namespace" exec -i "$target" "${container_args[@]}" -- \
    sh -c 'set -e; rm -rf "$1.tmp-for-creation"; mkdir -m 755 "$1.tmp-for-creation"; tar -xf - -C "$1.tmp-for-creation"; mv "$1.tmp-for-creation" "$1"' \
    sh "$DATA/$ulid"
}

restored=0
failed=()
# fd 3, so that no command in the loop reads the list as its stdin.
while IFS= read -r key <&3; do
  name="${key##*/}"
  ulid="${name%%_*}"
  staging="$DEST/$ulid.tmp-for-creation"
  rm -rf "$staging" "${work:?}/$name" "$work/$ulid.tar.gz"
  if ! restore_aws_download "s3://$bucket/$key" "$work/$name"; then
    echo "error: $ulid: download failed" >&2; failed+=("$ulid"); continue
  fi
  # restore_decrypt_if_age exits on failure; the subshell confines that to this block.
  if ! (restore_decrypt_if_age "s3://$bucket/$key" "$work/$name" "$work/$ulid.tar.gz"); then
    echo "error: $ulid: decryption failed" >&2; failed+=("$ulid"); rm -f "$work/$name"; continue
  fi
  mkdir -m 755 "$staging"
  if ! extract "$work/$ulid.tar.gz" "$ulid" "$staging"; then
    echo "error: $ulid: the archive is not a whole block" >&2; failed+=("$ulid"); rm -rf "$staging" "$work/$ulid.tar.gz"; continue
  fi
  rm -f "$work/$ulid.tar.gz"
  mv "$staging" "$DEST/$ulid"
  if [ -n "$POD" ]; then
    if ! deliver "$ulid"; then
      echo "error: $ulid: copy into $POD failed" >&2; failed+=("$ulid"); rm -rf "${DEST:?}/$ulid"; continue
    fi
    rm -rf "${DEST:?}/$ulid"
  fi
  restored=$((restored + 1))
  echo "restored $ulid"
done 3<"$work/selected"

echo "restored $restored block(s); ${#failed[@]} failed"
[ "${#failed[@]}" -eq 0 ] || { echo "failed: ${failed[*]}" >&2; exit 1; }
