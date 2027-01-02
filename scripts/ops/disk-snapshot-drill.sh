#!/usr/bin/env bash
# Diagnose, or take, a managed disk's snapshot on the cluster in $KUBECONFIG
# (w6/089). Driven by .github/workflows/disk-snapshot-drill.yml; runnable by
# hand with the same env.
#
#   NS=tea-... SERVICE_ID=srv-... bash scripts/ops/disk-snapshot-drill.sh diagnose
#   NS=tea-... SERVICE_ID=srv-... CONFIRM=srv-... bash scripts/ops/disk-snapshot-drill.sh snapshot
#
# --public-log (the workflow, whose log this public repository publishes;
# w5/m501, ADR019 §Decision 5) leaves out text the tenant's service can write:
# condition and event messages, and a failed container's own. A backup pod's log
# and events can quote paths on the volume, so of those it prints words from a
# fixed list (known_words); only the scheduler's and the autoscaler's verdicts
# print whole. The workflow then pipes everything through
# scripts/ops/lib/public_log.py, which hashes namespaces, names and node
# addresses.
#
# diagnose only reads. snapshot creates one Job from the App's own dskbak-
# CronJob (the operator-authored, admission-validated template) and waits for
# it, printing where its pod ran beside the service's pod — an RWO volume can
# only attach on the node already holding it.
set -euo pipefail

usage="usage: disk-snapshot-drill.sh diagnose|snapshot [--public-log]"
mode="${1:?$usage}"
public=0
case "${2:-}" in
  "") ;;
  --public-log) public=1 ;;
  *) echo "$usage" >&2; exit 2 ;;
esac
: "${NS:?NS (tenant namespace) is required}"
: "${SERVICE_ID:?SERVICE_ID (srv-...) is required}"
[[ "$NS" =~ ^tea-[a-z0-9]+$ ]] || { echo "NS must be a tenant namespace (tea-...)" >&2; exit 1; }
[[ "$SERVICE_ID" =~ ^srv-[a-z0-9]+$ ]] || { echo "SERVICE_ID must be a service id (srv-...)" >&2; exit 1; }

app="$(kubectl -n "$NS" get apps.app.bex.co -l "bex.co/app-id=$SERVICE_ID" -o jsonpath='{.items[0].metadata.name}')"
[ -n "$app" ] || { echo "no App labelled bex.co/app-id=$SERVICE_ID in $NS" >&2; exit 1; }
backup_selector="app.bex.co/app=$app,app.kubernetes.io/name=disk-backup"
cronjob="$(kubectl -n "$NS" get cronjobs -l "$backup_selector" -o jsonpath='{.items[0].metadata.name}')"

section() { printf '\n=== %s\n' "$*"; }

where_pods() {
  kubectl -n "$NS" get pods -l "$1" \
    -o custom-columns='POD:.metadata.name,PHASE:.status.phase,NODE:.spec.nodeName,HOSTUSERS:.spec.hostUsers,STARTED:.status.startTime' 2>/dev/null || true
}

# What a backup pod's log and events may print in public, as whole matches of
# this list: the words the disk-snapshot binary (lego/operator/cmd/disk-snapshot)
# opens a line with, the operating system's and the network's error texts, the
# object store's operation, status and error code, and what the kubelet and the
# volume driver call a volume or an image that is not ready. An entry never takes
# in the text around it, and only the two statuses have a variable part, of up to
# three digits. grep -E and jq both read it.
known_words='disk-snapshot: (openat|open|fdopendir|readdirent|statat|stat|readlinkat|read|wrote|pruned|upload|list|delete|archive/tar)'
known_words+='|could not (record the failure|clear an earlier failure record)|snapshot written but retention sweep failed'
known_words+='|AGE_PUBLIC_KEY|BEX_DISK_(SNAPSHOT_ENDPOINT|SNAPSHOT_BUCKET|WORKSPACE|ID) is required|disk mount|open backup root|finish (tar|gzip|age)|load aws config'
known_words+='|path escapes from parent|no such file or directory|(is )?not a directory|is a directory|permission denied|operation not permitted|input/output error'
known_words+='|structure needs cleaning|stale (NFS )?file handle|no such device( or address)?|no data available|read-only file system|no space left on device'
known_words+='|too many open files|too many levels of symbolic links|file name too long|value too large for defined data type|invalid argument|bad file descriptor'
known_words+='|device or resource busy|resource temporarily unavailable|interrupted system call|cannot allocate memory|out of memory|panic:|fatal error:'
known_words+='|connection (refused|reset by peer|timed out)|no route to host|network is unreachable|no such host|i/o timeout|TLS handshake timeout|context deadline exceeded|context canceled|broken pipe|unexpected EOF|certificate (signed by unknown authority|has expired)'
known_words+='|S3: (PutObject|CreateMultipartUpload|UploadPart|CompleteMultipartUpload|AbortMultipartUpload|ListObjectsV2|DeleteObjects?)|StatusCode: [0-9]{3}'
known_words+='|AccessDenied|InvalidAccessKeyId|SignatureDoesNotMatch|RequestTimeTooSkewed|NoSuchBucket|NoSuchKey|NoSuchUpload|InvalidPart|EntityTooSmall|EntityTooLarge|QuotaExceeded|RequestTimeout|SlowDown|TooManyRequests|InternalError|ServiceUnavailable'
known_words+='|Multi-Attach error|volume attachment is being deleted|(AttachVolume[.]Attach|MountVolume[.](MountDevice|SetUp)) failed|timed out waiting for the condition'
known_words+='|failed to (publish|resize) volume|fsck|could not correct them|exit status [0-9]{1,3}|ErrImagePull|ImagePullBackOff'

# pod_log <pod> <lines> — the tail of a backup pod's log. kubectl's own error,
# such as a container that has not started, prints either way.
pod_log() {
  if [ "$public" = 0 ]; then
    kubectl -n "$NS" logs "$1" --tail="$2" 2>&1 || true
    return
  fi
  local words
  # Bytes, not characters: a path need not be valid UTF-8.
  words="$(kubectl -n "$NS" logs "$1" --tail="$2" | LC_ALL=C grep -aoE "$known_words" | uniq || true)"
  printf '%s\n' "${words:-(no known word in the log)}"
  echo "(known words only; a run of this script without --public-log prints the log)"
}

# object_events <name> <lines> — the last events of every object whose name
# holds <name>, one line each.
object_events() {
  kubectl -n "$NS" get events -o json 2>/dev/null \
    | jq -r --arg name "$1" --argjson lines "$2" --argjson public "$public" --arg words "$known_words" '
        [.items[] | select(.involvedObject.name | contains($name)) | .at = (.lastTimestamp // .eventTime // "-")]
        | sort_by(.at)[-$lines:][]
        | "\(.at) \(.involvedObject.kind) \(.reason) x\(.count // 1): " + (
            (.message // "") as $message
            | if $public == 0 or (.reason | IN("FailedScheduling", "NotTriggerScaleUp", "TriggeredScaleUp"))
              then $message | gsub("\\s+"; " ")
              else [$message | match($words; "g").string] | unique | join(", ") | if . == "" then "(no known word)" else . end
              end)' || true
}

diagnose() {
  section "App $app"
  local conditions='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
  local events='TIME:.lastTimestamp,KIND:.involvedObject.kind,OBJECT:.involvedObject.name,REASON:.reason,MESSAGE:.message'
  if [ "$public" = 1 ]; then
    conditions='{range .status.conditions[*]}{.type}={.status} {.reason}{"\n"}{end}'
    events='TIME:.lastTimestamp,KIND:.involvedObject.kind,OBJECT:.involvedObject.name,REASON:.reason'
  fi
  kubectl -n "$NS" get apps.app.bex.co "$app" -o jsonpath="$conditions"
  section "service pods (the volume is attached where these run)"
  where_pods "app.bex.co/app=$app,app.kubernetes.io/name!=disk-backup"
  section "PVC and attachment"
  kubectl -n "$NS" get pvc -l "app.bex.co/app=$app" -o wide 2>/dev/null || true
  for pv in $(kubectl -n "$NS" get pvc -l "app.bex.co/app=$app" -o jsonpath='{.items[*].spec.volumeName}'); do
    kubectl get volumeattachments -o custom-columns='PV:.spec.source.persistentVolumeName,NODE:.spec.nodeName,ATTACHED:.status.attached' \
      | awk -v pv="$pv" 'NR==1 || $1==pv'
  done
  section "backup CronJob"
  if [ -z "$cronjob" ]; then
    echo "no disk-backup CronJob for $app (the operator did not schedule one)"
  else
    kubectl -n "$NS" get cronjob "$cronjob" \
      -o custom-columns='NAME:.metadata.name,SCHEDULE:.spec.schedule,TZ:.spec.timeZone,SUSPEND:.spec.suspend,LAST:.status.lastScheduleTime,LAST_OK:.status.lastSuccessfulTime'
  fi
  section "backup Jobs"
  kubectl -n "$NS" get jobs -l "$backup_selector" \
    -o custom-columns='JOB:.metadata.name,START:.status.startTime,DONE:.status.completionTime,OK:.status.succeeded,FAILED:.status.failed,REASON:.status.conditions[-1].reason' 2>/dev/null || true
  section "backup pods"
  where_pods "$backup_selector"
  section "recent events for the backup and the volume"
  kubectl -n "$NS" get events --sort-by=.lastTimestamp -o custom-columns="$events" \
    | grep -E "TIME|dskbak|disk-|$app" | tail -40 || true
  section "latest backup pod log (tail)"
  latest="$(kubectl -n "$NS" get pods -l "$backup_selector" --sort-by=.metadata.creationTimestamp -o jsonpath='{.items[-1:].metadata.name}' 2>/dev/null || true)"
  if [ -n "$latest" ]; then
    pod_log "$latest" 40
  else
    echo "(no backup pod exists — Jobs are kept only briefly, so a missed night may leave none)"
  fi
}

snapshot() {
  [ "${CONFIRM:-}" = "$SERVICE_ID" ] || { echo "CONFIRM must exactly match SERVICE_ID to run a snapshot" >&2; exit 1; }
  [ -n "$cronjob" ] || { echo "no disk-backup CronJob to run" >&2; exit 1; }
  job="${cronjob:0:40}-drill-$(date -u +%m%d%H%M)"
  section "creating $job from cronjob/$cronjob"
  kubectl -n "$NS" create job "$job" --from="cronjob/$cronjob"
  # Poll rather than wait on one condition: a failing Job retries quickly and
  # its pods do not outlive it, so each failed pod's exit and log are printed
  # the moment it fails. 90m covers a stuck attach, short of the 6h deadline.
  local limit="${DRILL_WAIT_SECONDS:-5400}" seen="" state=""
  local deadline=$((SECONDS + limit))
  local exits='node={.spec.nodeName}{"\n"}{range .status.containerStatuses[*]}{.name}: exit={.state.terminated.exitCode} reason={.state.terminated.reason}{"\n"}'
  [ "$public" = 1 ] || exits+='message={.state.terminated.message}{"\n"}'
  exits+='{end}'
  while [ "$SECONDS" -lt "$deadline" ]; do
    state="$(kubectl -n "$NS" get "job/$job" -o jsonpath='{range .status.conditions[?(@.status=="True")]}{.type} {end}')"
    for pod in $(kubectl -n "$NS" get pods -l "job-name=$job" -o jsonpath='{range .items[?(@.status.phase=="Failed")]}{.metadata.name} {end}'); do
      case " $seen " in *" $pod "*) continue ;; esac
      seen="$seen $pod"
      section "pod $pod failed"
      kubectl -n "$NS" get pod "$pod" -o jsonpath="$exits"
      object_events "$pod" 15
      pod_log "$pod" 60
    done
    case "$state" in
      *Complete*) break ;;
      *Failed*)
        section "job/$job failed"
        if [ "$public" = 1 ]; then
          kubectl -n "$NS" get "job/$job" -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}{"\n"}{end}'
        else
          kubectl -n "$NS" describe "job/$job" | tail -15
        fi
        exit 1 ;;
    esac
    sleep 5
  done
  case "$state" in *Complete*) ;; *)
    section "job/$job still running after $((limit / 60))m"
    where_pods "job-name=$job"
    object_events "$job" 20
    exit 1 ;;
  esac
  section "job/$job completed"
  where_pods "job-name=$job"
}

case "$mode" in
  diagnose) diagnose ;;
  snapshot) snapshot ;;
  *) echo "unknown mode: $mode" >&2; exit 2 ;;
esac
