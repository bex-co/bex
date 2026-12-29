#!/usr/bin/env bash
# Restore the log store from its backup (loki-logs/ in the backup bucket,
# written by deploy/gitops/charts/loki-backup) into a data directory, or into
# a cluster's Loki.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../.." && pwd)"
# shellcheck source=scripts/ops/lib/restore.sh
source "$HERE/lib/restore.sh"

usage() {
  cat <<'EOF_USAGE'
Usage:
  scripts/ops/restore-loki.sh DEST-DIR
  scripts/ops/restore-loki.sh --pod NAMESPACE/POD

Restores every backed-up log file of the last 30 days that the target does not
already hold. Nothing in the target is replaced or deleted, so a run that was
cut off can be run again.

DEST-DIR is a local directory: a throwaway Loki's /var/loki, or a drill's.
--pod restores into the volume of a running Loki (production's is
monitoring/loki-0), beside the logs it has written since. Loki's image has no
shell, so the files go through a pod that this script starts on the same node
and deletes. Decryption runs here, never in the cluster (ADR050). Loki is then
restarted: one that was running does not find the restored days until it is.

Reads the bucket with BEX_BACKUP_READER_LOKI_ACCESS_KEY_ID/_SECRET_ACCESS_KEY
(scripts/backup-s3-credentials.sh provision loki records them), or else
TF_STATE_*, as the other restore scripts do; never the CronJob's writer, which
cannot read. The objects need AGE_BACKUP_PRIVATE_KEY. All come from the
environment or the gitignored .env, and none is printed; nor is any log line.
An object that fails is named and left out, and the run exits 1.
EOF_USAGE
}

DEST=""
POD=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --pod) POD="${2:-}"; [ -n "$POD" ] || restore_die "--pod must be NAMESPACE/POD"; shift 2 ;;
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
fi
restore_require_command python3

restore_load_dotenv "$REPO_ROOT"
restore_prefer_reader_credential loki
[ -n "${AWS_ACCESS_KEY_ID:-}" ] && [ -n "${AWS_SECRET_ACCESS_KEY:-}" ] || \
  restore_die "no credential reads the bucket: set BEX_BACKUP_READER_LOKI_ACCESS_KEY_ID/_SECRET_ACCESS_KEY, or TF_STATE_ACCESS_KEY/_SECRET_KEY"
bucket="${RESTORE_S3_BUCKET_NAME:-${TF_STATE_BUCKET:-}}"
[ -n "$bucket" ] || restore_die "TF_STATE_BUCKET (or RESTORE_S3_BUCKET_NAME) is required"

umask 077 # the files hold customers' log lines
work="$(mktemp -d "${TMPDIR:-/tmp}/bex-loki-restore.XXXXXX")"
helper=""
cleanup() {
  rm -rf "$work"
  [ -z "$helper" ] || kubectl -n "$namespace" delete pod "$helper" --ignore-not-found --wait=false >/dev/null
}
trap cleanup EXIT

if [ -n "$POD" ]; then
  namespace="${POD%%/*}"
  loki="${POD#*/}"
  # Before the download: the node and the claim of the Loki that is running.
  read -r node claim user < <(kubectl -n "$namespace" get pod "$loki" -o json | python3 -c '
import json, sys
spec = json.load(sys.stdin)["spec"]
claims = [v["persistentVolumeClaim"]["claimName"] for v in spec["volumes"] if "persistentVolumeClaim" in v]
print(spec["nodeName"], claims[0], spec["securityContext"]["runAsUser"])') || \
    restore_die "cannot read where $POD runs: Loki must be running, on a volume"
  DEST="$work/store"
fi
mkdir -p "$DEST" "$work/objects"

restore_s3_args
echo "downloading s3://$bucket/loki-logs/"
restore_aws "${RESTORE_S3_ARGS[@]}" s3api list-objects-v2 --bucket "$bucket" \
  --prefix loki-logs/ --query 'Contents[].Key' --output text >"$work/listing"
# Names are <to>_<n>-<count>_<hour>_<cluster>.tar.gz.age; see pack.py in the
# chart. An hour that began over 30 days ago is past every plan's window. The
# newest run goes first, and the first copy of a file is the one that is kept.
tr '\t' '\n' <"$work/listing" | python3 -c '
import datetime, re, sys
oldest = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(days=30)
for line in sys.stdin:
    m = re.match(r"^loki-logs/(\d{8}T\d{6}Z_\d+-\d+_(\d{8}T\d{2})Z_[0-9a-f]{12}\.tar\.gz\.age)$", line.strip())
    if m and datetime.datetime.strptime(m[2] + "+0000", "%Y%m%dT%H%z") > oldest:
        print(m[1])
' | sort -r >"$work/selected"
[ -s "$work/selected" ] || restore_die "no log backup of the last 30 days in s3://$bucket/loki-logs/"
restore_aws_download "s3://$bucket/loki-logs/" "$work/objects" --recursive || \
  echo "error: some objects were not downloaded; they are named below" >&2

placed=0
failed=()
# fd 3, so that no command in the loop reads the list as its stdin.
while IFS= read -r name <&3; do
  object="$work/objects/$name"
  # restore_decrypt_if_age exits on failure; the subshell confines that to this object.
  if [ -f "$object" ] && (restore_decrypt_if_age "$name" "$object" "$work/files.tar.gz") && \
    counts="$(python3 -I "$HERE/lib/place_loki_files.py" "$DEST" <"$work/files.tar.gz")"; then
    placed=$((placed + ${counts% *}))
  else
    echo "error: $name was not restored whole" >&2
    failed+=("$name")
  fi
  rm -f "$object" "$work/files.tar.gz"
done 3<"$work/selected"

if [ -n "$POD" ] && [ "$placed" -gt 0 ]; then
  helper="loki-restore-$$"
  # The backup's own Python image, from its one pin.
  image="$(sed -n 's/^ *image: \(python:.*@sha256:[0-9a-f]*\)$/\1/p' "$REPO_ROOT/deploy/gitops/charts/loki-backup/cronjob.yaml")"
  restore_require_digest_image "$image" "the loki-backup chart's Python image"
  kubectl create -f - >/dev/null <<EOF_POD
apiVersion: v1
kind: Pod
metadata:
  name: $helper
  namespace: $namespace
spec:
  restartPolicy: Never
  activeDeadlineSeconds: 7200
  automountServiceAccountToken: false
  nodeSelector: { kubernetes.io/hostname: $node }
  tolerations: [{ operator: Exists }]
  securityContext:
    runAsNonRoot: true
    runAsUser: $user
    runAsGroup: $user
    seccompProfile: { type: RuntimeDefault }
  containers:
    - name: place
      image: $image
      command: ["sleep", "7200"]
      securityContext:
        allowPrivilegeEscalation: false
        capabilities: { drop: ["ALL"] }
      volumeMounts: [{ name: data, mountPath: /data }]
  volumes:
    - name: data
      persistentVolumeClaim: { claimName: $claim }
EOF_POD
  kubectl -n "$namespace" wait "pod/$helper" --for=condition=Ready --timeout=5m >/dev/null
  # Chunks first: Loki then never reads an index that names a chunk it lacks.
  parts=()
  for part in "$DEST"/chunks/*; do
    [ "${part##*/}" = index ] || parts+=("chunks/${part##*/}")
  done
  [ ! -d "$DEST/chunks/index" ] || parts+=(chunks/index)
  # COPYFILE_DISABLE: macOS's tar would otherwise add ._ files for extended attributes.
  counts="$(COPYFILE_DISABLE=1 tar -C "$DEST" -cf - "${parts[@]}" | \
    kubectl -n "$namespace" exec -i "$helper" -- python3 -I -c "$(cat "$HERE/lib/place_loki_files.py")" /data)"
  placed="${counts% *}"
  # Also when every file was there already: the run that put them there may
  # have been cut off before this.
  kubectl -n "$namespace" delete pod "$loki" >/dev/null
  echo "restarted $POD"
fi

echo "restored $placed file(s) from $(wc -l <"$work/selected" | tr -d ' ') object(s); ${#failed[@]} object(s) failed"
[ "${#failed[@]}" -eq 0 ] || exit 1
