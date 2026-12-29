#!/usr/bin/env bash
# Self-test for scripts/ops/disk-snapshot-drill.sh. A stub kubectl answers for
# one App with a disk whose backup pod failed, so no cluster is needed. The
# pod's log quotes paths on the service's volume, so:
#   * --public-log, in both modes, prints why the backup failed and nothing the
#     volume's owner can write;
#   * a run without the flag prints the log as it is;
#   * the exit status is the drill's own either way.
set -euo pipefail
cd "$(dirname "$0")/../.."

work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/bin"
fails=0
fail() { echo "FAIL: $*" >&2; fails=$((fails + 1)); }
ok() { echo "ok: $*"; }

cat >"$work/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
case "$*" in
  *" get apps.app.bex.co -l "*) printf 'tea-c0ffee00000000000001-shop' ;;
  *" get cronjobs -l "*) printf 'dskbak-shop' ;;
  *" get job/"*) printf '%s ' "${STUB_JOB_STATE:-Failed}" ;;
  *" get pods -l job-name="*"-o jsonpath="*) [ "${STUB_JOB_STATE:-Failed}" = Complete ] || printf 'dskbak-shop-drill-abcde ' ;;
  *" get pods -l "*"-o jsonpath="*) printf 'dskbak-shop-29000000-abcde' ;;
  *" get pod "*) printf 'node=n\nbackup: exit=1 reason=Error\nmessage=\n' ;;
  *" logs "*) [ -z "${STUB_LOG_ERROR:-}" ] || { echo "$STUB_LOG_ERROR" >&2; exit 1; }; cat "$STUB_LOG" ;;
  *) : ;;
esac
STUB
chmod +x "$work/bin/kubectl"
export PATH="$work/bin:$PATH" STUB_LOG="$work/pod.log"
export NS=tea-c0ffee00000000000001 SERVICE_ID=srv-c0ffee0000000000000a CONFIRM=srv-c0ffee0000000000000a

# drill <want exit> <mode> [--public-log] — leaves the output in $out.
out=""
drill() {
  local want="$1" got=0
  shift
  out="$(bash scripts/ops/disk-snapshot-drill.sh "$@" 2>&1)" || got=$?
  [ "$got" -eq "$want" ] || fail "$* exited $got, want $want: $out"
}
has() { LC_ALL=C grep -qaF -- "$1" <<<"$out" || fail "$2 lost '$1': $out"; }
lacks() { ! LC_ALL=C grep -qaF -- "$1" <<<"$out" || fail "$2 printed '$1'"; }

# A file name may hold any byte, a newline and an invalid UTF-8 one included.
printf '2026/12/01 03:00:07 disk-snapshot: openat uploads/jane.doe@example.org-\xff-scan.pdf\n::error title=planted::BEX_DISK_PLANTED is required\n##[warning]planted: path escapes from parent\n' >"$work/pod.log"
for mode in diagnose snapshot; do
  want=0
  [ "$mode" = diagnose ] || want=1 # its Job failed
  drill "$want" "$mode" --public-log
  for text in uploads jane.doe scan.pdf '::' '##[' planted PLANTED; do lacks "$text" "$mode --public-log"; done
  has "disk-snapshot: openat" "$mode --public-log"
  has "path escapes from parent" "$mode --public-log"
  drill "$want" "$mode"
  has "uploads/jane.doe@example.org-" "$mode without the flag"
  has "##[warning]planted: path escapes from parent" "$mode without the flag"
done
ok "--public-log prints a failed backup's reason and none of the path, in both modes"

# The upload's own failures: the store's status and code, not the object key.
cat >"$work/pod.log" <<'LOG'
disk-snapshot: could not record the failure: upload disks/tea-c0ffee00000000000001/k: operation error S3: PutObject, https response error StatusCode: 403, RequestID: PLANTEDID, HostID: x, api error AccessDenied: Access Denied.
disk-snapshot: upload disks/tea-c0ffee00000000000001/k: operation error S3: UploadPart, https response error StatusCode: 503, RequestID: PLANTEDID, HostID: x, api error SlowDown: Please reduce your request rate.
LOG
drill 1 snapshot --public-log
for text in "could not record the failure" "S3: PutObject" "StatusCode: 403" AccessDenied "disk-snapshot: upload" "StatusCode: 503" SlowDown; do
  has "$text" "snapshot --public-log"
done
lacks PLANTEDID "snapshot --public-log"
ok "--public-log prints the object store's status and code"

# A log whose words are not on the list says so rather than nothing, and
# kubectl's own error, which is the platform's text, still shows.
echo "something new about uploads/invoice.pdf" >"$work/pod.log"
drill 0 diagnose --public-log
lacks invoice "diagnose --public-log"
has "no known word" "diagnose --public-log"
STUB_LOG_ERROR="Error from server (BadRequest): container is waiting to start: ContainerCreating" drill 0 diagnose --public-log
has "waiting to start: ContainerCreating" "diagnose --public-log"
ok "--public-log says when the log holds no word it may print, and keeps kubectl's own error"

STUB_JOB_STATE=Complete drill 0 snapshot --public-log
has "completed" "snapshot --public-log"
ok "a snapshot that completes exits 0"

if [ "$fails" -eq 0 ]; then
  echo "PASS: disk-snapshot-drill.sh"
else
  echo "FAIL: $fails case(s)" >&2
  exit 1
fi
