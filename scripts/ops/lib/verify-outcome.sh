# shellcheck shell=bash
# How an isolation verifier ends, so that an alarm says "breach" only when a
# boundary failed. scripts/ops/isolation-issue.sh picks the issue by the exit code:
#
#   1  breach      a denied thing was allowed, or a failure that does not say it is
#                  something else
#   2  broken      a step that is no boundary failed: something allowed does not
#                  work, or the run could not go on. No boundary it tried failed.
#   3  not tested  what a boundary is tried against, or what shows that it held,
#                  was still not there after three minutes, or its probe could
#                  still not tell
#
# So a new check is a boundary until it says otherwise, with broken, untested or
# no_boundary. jq, curl and bash have exits 2 and 3 of their own, and under
# `set -e` any command can end a run with its code: verify_settle lets only a
# declared 2 or 3 out.
#
# A caller sets verify_outcome_file to a path in its scratch directory and
# installs `trap 'verify_settle $?; cleanup; verify_leave' EXIT`.

verify_outcome_file=""
verify_noted=""
# Until the first boundary is tried, nothing can have been let through, so a
# failure nobody declared is broken. The caller sets it to true there.
verify_tried=false

# verify_end <code>: declares the outcome and ends the run, from a command
# substitution too. The worst one stands: a breach over a broken step, and that
# over a boundary not tested.
verify_end() {
  local code="$1" declared=""
  if [ -n "$verify_outcome_file" ]; then
    [ "$code" != 3 ] || [ ! -e "$verify_outcome_file-noted" ] || code=2
    declared="$(cat "$verify_outcome_file" 2>/dev/null)" || declared=""
    [ -z "$declared" ] || [ "$declared" -gt "$code" ] || code="$declared"
    echo "$code" >"$verify_outcome_file"
  fi
  exit "$code"
}
fail() {
  [ "${verify_no_boundary:-false}" = false ] || broken "$@"
  echo "FAIL: $*" >&2
  verify_end 1
}
broken() {
  echo "BROKEN: $*" >&2
  verify_end 2
}
untested() {
  echo "NOT TESTED: $*" >&2
  verify_end 3
}
# note_broken <what>: as broken, but the run goes on and ends with 2 later, so a
# broken step does not hide a breach behind it. For a check nothing later needs.
note_broken() {
  echo "BROKEN: $*" >&2
  verify_noted=true
  : >"$verify_outcome_file-noted"
}
# pass <what holds>: what every check since the last pass showed.
pass() {
  echo "PASS${verify_noted:+, apart from the BROKEN line above}: $*"
  verify_noted=""
}
# verify_finish <what passed>: the end of a run whose every boundary held.
verify_finish() {
  [ ! -e "$verify_outcome_file-noted" ] || broken "every boundary was tried and held; the BROKEN lines above say what did not work"
  echo "PASS: $*"
}
# no_boundary <check and its arguments>: a check that lets nobody past anything
# when it fails, such as a duplicate name that is accepted.
no_boundary() {
  local verify_no_boundary=true
  "$@"
}

# verify_settle <exit status>: the code the run ends with. It names the command
# a run stopped on when nothing declared why.
verify_settle() {
  local declared what
  verify_status="$1" verify_exit="$1"
  declared="$(cat "$verify_outcome_file" 2>/dev/null)" || declared=""
  if [ "$1" = 0 ] || [ "$1" = "$declared" ]; then
    # 0 with an outcome: declared in a subshell whose status nobody read.
    [ -n "$declared" ] || [ ! -e "$verify_outcome_file-noted" ] || declared=2
    verify_exit="${declared:-0}"
    return 0
  fi
  what="the run stopped on a failure it did not expect (exit $1): ${BASH_COMMAND%%$'\n'*}"
  if [ "$verify_tried" = true ]; then
    echo "FAIL: $what" >&2
    case "$1" in 2 | 3) verify_exit=1 ;; esac
  else
    echo "BROKEN: before the first check, $what" >&2
    [ "$1" -gt 128 ] || verify_exit=2
  fi
}
# verify_leave: last in the trap. It exits only to change the status: a signal
# can end the shell while $? is still 0, and `exit 0` would call that a pass.
verify_leave() { [ "$verify_exit" = "$verify_status" ] || exit "$verify_exit"; }

# A restart is over in three minutes, which VERIFY_TRIES shortens for a self-test
# or a mock cluster. A probe whose target is not there calls verify_wait_start,
# then tries again for as long as verify_wait returns 0. The two variables are the
# caller's locals.
verify_tries="${VERIFY_TRIES:-18}"
verify_wait_start() { verify_wait_left="$verify_tries" verify_wait_until=$((SECONDS + verify_tries * 10)); }
verify_wait() {
  [ "$verify_wait_left" -gt 0 ] && [ "$SECONDS" -lt "$verify_wait_until" ] || return 1
  verify_wait_left=$((verify_wait_left - 1))
  sleep 10
}

# expect_status <want> <auth file> <method> <path> <output> [curl arguments]: one
# API call, through the caller's api_call. A wanted 2xx is something allowed, so
# any other answer is broken. Any other wanted status is a refusal, so another
# answer is a breach. An API that restarts or limits its callers has not refused
# yet, so it is asked again; an error that stays is still a breach, because it can
# come from behind a check that let the call through. Only no answer at all is not
# tested.
expect_status() {
  local want="$1" auth_file="$2" method="$3" path="$4" output="$5" got answered="" verify_wait_left verify_wait_until
  shift 5
  case "$want" in
    2??)
      got="$(api_call "$auth_file" "$method" "$path" "$output" "$@")" \
        || broken "$method $path was not answered in full (curl exit $?, HTTP ${got:-000}), want $want"
      case "$got" in
        "$want") return 0 ;;
        2??) broken "$method $path returned $got, want $want" ;; # its body may hold a token
        *) broken "$method $path returned $got, want $want: $(head -c 300 "$output" 2>/dev/null)" ;;
      esac
      ;;
  esac
  verify_wait_start
  while :; do
    got="$(api_call "$auth_file" "$method" "$path" "$output" "$@")" || true
    [ "$got" != "$want" ] || return 0
    case "$got" in "" | 000) ;; *) answered="$got" ;; esac
    case "$got" in "" | 000 | 429 | 5??) verify_wait || break ;; *) break ;; esac
  done
  [ -n "$answered" ] || untested "$method $path was never answered, want the refusal $want"
  fail "$method $path returned $answered, want $want"
}

# probe_verdict <probe command>: what a probe of a boundary says it saw, on one
# line: OPEN when it got through, CLOSED when it was refused or had no answer in
# time, and otherwise why it could not tell. Only the probe's own word counts. An
# exit status is none: an exec stream that drops, a probe that is missing and one
# that crashes each end with one too.
probe_verdict() {
  local said code=0
  # A step of the probe that breaks is no outcome of the run: the probe is asked again.
  said="$(verify_outcome_file="" && "$@" 2>&1)" || code=$?
  grep -m1 -E '^(OPEN|CLOSED)( |$)' <<<"$said" \
    || echo "the probe gave no verdict (exit $code): $(tail -n 1 <<<"$said" | head -c 200)"
}

# The boundaries whose probe said that it was refused.
verify_denied=0

# expect_denied [--within <seconds>] <boundary> <probe command>: the probe says it
# was refused. Getting through is a breach, at once or, for a policy that was just
# applied, when it still does after that time. A probe that could not tell is run
# again, and then the boundary is not tested.
expect_denied() {
  local settled=0 name said opened="" verify_wait_left verify_wait_until
  if [ "$1" = --within ]; then
    settled="$2"
    shift 2
  fi
  settled=$((SECONDS + settled)) name="$1"
  shift
  verify_wait_start
  while :; do
    said="$(probe_verdict "$@")"
    case "$said" in
      CLOSED*)
        verify_denied=$((verify_denied + 1))
        pass "$name denied: ${said#CLOSED }"
        return
        ;;
      OPEN*)
        opened="${said#OPEN }"
        [ "$SECONDS" -lt "$settled" ] || break
        sleep 3
        ;;
      *) verify_wait || break ;;
    esac
  done
  [ -z "$opened" ] || fail "$name unexpectedly succeeded: $opened"
  untested "$name: $said"
}

# expect_answers <target> <probe command>: the target answers somebody who may
# reach it, so that a refusal after this is the policy's and not a dead target's.
expect_answers() {
  local name="$1" said verify_wait_left verify_wait_until
  shift
  verify_wait_start
  while :; do
    said="$(probe_verdict "$@")"
    case "$said" in OPEN*) return 0 ;; esac
    verify_wait || untested "the boundaries around $name, which does not answer one who may reach it: $said"
  done
}

# object_names <kubectl get arguments>: the names of what is there, or nothing. A
# read that fails is no absence: it is tried again, and then not tested.
object_names() {
  local found verify_wait_left verify_wait_until
  verify_wait_start
  until found="$(kubectl "$@" --ignore-not-found -o name 2>/dev/null)"; do
    verify_wait || untested "the API server did not answer: kubectl $*"
  done
  echo "$found"
}

# service_target <namespace> <service> <port>: the Service's ClusterIP, when a
# ready endpoint serves that port; nothing otherwise.
service_target() {
  {
    kubectl -n "$1" get service "$2" -o json &&
      kubectl -n "$1" get endpointslices -l "kubernetes.io/service-name=$2" -o json
  } 2>/dev/null | jq -rs --argjson port "$3" '
    first(.[0] as $service | .[1].items[] as $slice
      | $service.spec.ports[] | select(.port == $port) | (.name // "") as $name
      | select(any($slice.ports[]?; (.name // "") == $name)
          and any($slice.endpoints[]?; .conditions.ready != false))
      | $service.spec.clusterIP)' 2>/dev/null || true
}
# service_serves <namespace> <service> <port>: the same as a probe's word, for
# expect_answers, where nobody who may reach the Service is at hand.
service_serves() {
  if [ -n "$(service_target "$@")" ]; then echo OPEN; else echo "no ready endpoint serves $2:$3 in $1"; fi
}

# expect_can <yes|no> <what the other answer means> <kubectl auth can-i arguments>:
# a missing grant is broken, one that should not be there is a breach.
expect_can() {
  local want="$1" otherwise="$2" got verify_wait_left verify_wait_until
  shift 2
  verify_wait_start
  while :; do
    got="$(kubectl auth can-i "$@" 2>/dev/null)" || true # a no exits 1
    case "$got" in yes | no | "no - "*) break ;; esac
    verify_wait || break
  done
  case "$want:$got" in
    yes:yes | no:no | "no:no - "*) ;;
    no:yes) fail "$otherwise" ;;
    yes:no*) note_broken "$otherwise" ;;
    yes:*) broken "the API server did not say whether $otherwise" ;;
    *) untested "the API server did not say whether $otherwise" ;;
  esac
}
