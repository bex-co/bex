/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package sandbox

import (
	"context"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The command registry (w32/m381, ADR014 D4). Render keeps a sandbox awake
// while a command runs, connected or not: "Disconnecting your client does not
// stop an executing command inside the sandbox" (render.com/docs/
// sandboxes-executing), and a sandbox "is considered idle if no command
// execution or file transfer is in progress" (sandboxes-creating, both read
// 2026-11-13). A command started through pods/exec without a TTY survives its
// stream, so bex-api cannot see it end once the stream is gone. The exec
// wrapper (homeExecScript) therefore records each command it starts in an
// ordinary sandbox:
//
//   - <registry>/<execution id>.run holds the PIDs and /proc start times of the
//     command and of the wrapper waiting on it. It is written before the
//     command starts and removed after its end is logged. The start times tell
//     a live process from a reused PID: after a resume, a stale entry's PID may
//     name another process. The wrapper counts too, so a command that just
//     ended but is not logged yet still reads as running.
//   - <registry>/exits gets one line per ended command, `<execution id>
//     <exit code> <unix seconds>`, and moves to exits.1 at 1 MiB.
//
// The idle sweeper and history reads ask the sandbox about the records whose
// stream ended without an exit (commandProbe). A process a finished command
// left in the background is not in the registry, so it keeps nothing awake,
// as on Render. The tenant can write the registry: what it says is bounded
// to the record's own span and to what a running command could do anyway.
var commandRegistry = "/run/bex-exec"

// f20 sets f to the 20th word of the /proc/<pid>/stat fields after the
// command's name: the process's start time in clock ticks since boot.
const f20 = `f20() { f=; [ $# -ge 20 ] && shift 19 && f=$1; }
`

// commandStart is the wrapper's child, passed to it as its own argument: it
// records itself and its parent, then becomes the command, keeping its PID.
// The wrapper starts it through setsid where the image has it, so the
// registry names the command only once it leads its own process group: a stop
// that read the wrapper's group first missed the command and ended the log's
// copiers (logCopy) instead. setsid does not fork here, since this child
// never leads a process group.
const commandStart = `r=$1
shift
` + f20 + `line=
read -r line 2>/dev/null </proc/$$/stat
f20 ${line##*") "}
self=$f
line=
read -r line 2>/dev/null </proc/$PPID/stat
f20 ${line##*") "}
{ printf "%s %s %s %s\n" "$$" "$self" "$PPID" "$f" > "$r.run"; } 2>/dev/null
exec "$@"`

// commandEnd runs in the wrapper once the command ended with $rc. stat reads
// the log's size without reading the log; wc is the fallback.
const commandEnd = `{ d=${reg%/*}
  printf "%s %s %s\n" "${reg##*/}" "$rc" "$(date +%s)" >> "$d/exits"
  size=$(stat -c %s "$d/exits" 2>/dev/null || wc -c <"$d/exits")
  [ "$size" -lt 1048576 ] || mv -f "$d/exits" "$d/exits.1"
  rm -f "$reg.run"; } 2>/dev/null`

// probeFuncs are the functions the probe and the stop share. They run in the
// registry directory, but for f20 and alive, which says whether process $1
// still has the start time $2.
//
// ended prints `exited <id> <exit code> <unix seconds>` for each execution id
// in "$@" whose end is logged, in one pass over the log. An image without awk
// (Render requires none, w3-routine/m765) has the shell read the log, a line
// at a time.
const probeFuncs = f20 + `alive() {
  line=
  read -r line 2>/dev/null </proc/$1/stat || return 1
  f20 ${line##*") "}
  [ -n "$2" ] && [ "$f" = "$2" ]
}
ended() {
  logs=
  for log in exits.1 exits; do [ -f "$log" ] && logs="$logs $log"; done
  if [ -z "$logs" ]; then return 0; fi
  if command -v awk >/dev/null 2>&1; then
    awk -v ids=" $* " 'index(ids, " " $1 " ") { last[$1] = $0 } END { for (id in last) print "exited " last[id] }' $logs
    return 0
  fi
  ids=" $* "
  for log in $logs; do
    while read -r id rest; do
      case $ids in *" $id "*) echo "exited $id $rest" ;; esac
    done <"$log"
  done
}
`

// probeReport answers `running <id>` for each execution id in "$@" whose
// command or wrapper is alive, then what ended prints.
const probeReport = `for id; do
  pid= start= ppid= pstart=
  read -r pid start ppid pstart 2>/dev/null <"$id.run" || continue
  if alive "$pid" "$start" || alive "$ppid" "$pstart"; then echo "running $id"; fi
done
ended "$@"
exit 0`

// clockFuncs are what the stop and the signal wait with. clock sets t to the
// time in whole seconds: date's, or, in an image without date, the boot time
// in /proc/stat plus /proc/uptime (within a second of date's under gVisor and
// on runc, 2026-12-04). Render requires neither date nor sleep of an image
// (w3-routine/m765), and a wait whose clock stood still would never end.
// Without sleep, nap returns at once and the wait is a busy one, for the few
// seconds its caller allows.
const clockFuncs = `clock() {
  t=$(date +%s 2>/dev/null)
  case $t in '' | *[!0-9]*) ;; *) return 0 ;; esac
  t=0 up=0
  read -r up k 2>/dev/null </proc/uptime
  while read -r k v; do
    if [ "$k" = btime ]; then t=$v; break; fi
  done 2>/dev/null </proc/stat
  t=$((t + ${up%%.*}))
}
nap() { sleep 0.1 2>/dev/null || sleep 1 2>/dev/null; }
`

// awaitFunc is how a stop and a signal find a command. bex-api tells a client
// its command started once the gateway took it, which is before the command's
// wrapper has started in the sandbox. await enters the registry ($1) and
// waits up to $3 seconds for execution $2's entry there. The first command of
// a sandbox makes the registry too, so there may be no directory yet, and the
// shell creates an entry empty and then fills it. A command may also have
// ended meanwhile, which is looked up once a second. It fails where there is
// no registry.
const awaitFunc = `await() {
  limit= looked=
  while ! { cd "$1" 2>/dev/null && [ -s "$2.run" ]; }; do
    clock
    [ -n "$limit" ] || limit=$((t + $3))
    [ "$t" -lt "$limit" ] || break
    if [ "$t" != "$looked" ]; then
      looked=$t
      if cd "$1" 2>/dev/null && [ -n "$(ended "$2")" ]; then break; fi
    fi
    nap
  done
  cd "$1" 2>/dev/null
}
`

// commandProbe reports on the execution ids after the registry ($1).
const commandProbe = `cd "$1" 2>/dev/null || exit 0
shift
` + probeFuncs + probeReport

// groupFuncs find what a signal to a registered command reaches.
//
// The wrapper starts the command in a session of its own (setsid, or the
// exec helper's; w22/m790), so the command leads the process group it and its
// children run in, and every live member of that group is signalled. The
// wrapper is not in it: it sees the command end, logs its exit status and
// ends the stream itself. A command started without setsid (a slim image, or
// a wrapper from before w22/m790) shares its wrapper's group: where the
// container runtime gave the exec a session of its own, the wrapper leads
// that group and every live member but the wrapper is signalled, and in a
// group bex did not start (a runtime that shares one) the command is
// signalled alone. A process that left the group (setsid, a job-control
// shell's jobs) is not reached, and one a finished command left behind is
// not the command. Zombies are skipped: a sandbox's PID 1 may never reap an
// orphan.
//
// target reads the registry entry of execution $1 into pid and start (the
// command's) and ppid and pstart (its wrapper's). When the command runs, it
// sets group to the group a signal reaches and keep to the member spared,
// and succeeds. members then lists the group's live members in m.
//
// send sends them signal $1 (TERM). A group the command leads is signalled
// whole, in one kill: members reads /proc a process at a time and misses a
// child forked meanwhile, which then outlived the command. Only a group the
// wrapper is in, or a command signalled alone, goes by the list. The signal
// is written -TERM because busybox's kill takes no --, which dash's needs
// between -s TERM and a group.
const groupFuncs = `pstat() {
  st= pg= line=
  read -r line 2>/dev/null </proc/$1/stat || return 1
  set -- ${line##*") "}
  st=$1 pg=$3
}
members() {
  m=
  if [ -z "$group" ]; then
    alive "$pid" "$start" && pstat "$pid" && [ "$st" != Z ] && m=$pid
    return 0
  fi
  for d in /proc/[0-9]*; do
    p=${d#/proc/}
    pstat "$p" || continue
    [ "$pg" = "$group" ] && [ "$st" != Z ] && [ "$st" != X ] && [ "$p" != "$keep" ] && m="$m $p"
  done
  return 0
}
target() {
  pid= start= ppid= pstart=
  read -r pid start ppid pstart 2>/dev/null <"$1.run"
  case "$pid$ppid" in *[!0-9]*) pid= ;; esac
  [ -n "$pid" ] && alive "$pid" "$start" && pstat "$pid" && [ "$st" != Z ] || return 1
  group=$pg keep=
  case "$group" in
    "$ppid") keep=$ppid ;;
    "$pid") ;;
    *) group= ;;
  esac
}
send() {
  if [ -n "$group" ] && [ -z "$keep" ]; then
    kill "-$1" "-$group" 2>/dev/null
    return 0
  fi
  members
  [ -z "$m" ] || kill "-$1" $m 2>/dev/null
}
`

// commandStop ends the command of one execution ($4) in the registry ($1),
// waiting up to $3 seconds for it to be registered (awaitFunc), and then
// reports on it as the probe does (w3/m749, Render's
// stop-sandbox-execution). Render publishes neither the signal nor what it
// reaches, so both are bex's: SIGTERM to the command's process group, then
// SIGKILL after $2 seconds to whatever is left of it (groupFuncs). The
// record and the client both read the status the command reported (143 for
// SIGTERM, 137 for SIGKILL, or its own when it handled the signal).
//
// SIGTERM is sent once, since a second one makes many programs skip their
// cleanup. The grace is counted in whole seconds of the sandbox's clock, so
// it lasts up to a second longer, never less. Last, the wrapper gets up to
// two seconds to log the end, so the report reads the exit, not a command
// that looks alive because its wrapper still is.
const commandStop = `registry=$1 grace=$2 wait=$3
shift 3
` + probeFuncs + groupFuncs + clockFuncs + awaitFunc + `await "$registry" "$1" "$wait" || exit 0
if target "$1"; then
  send TERM
  clock
  end=$((t + grace + 1))
  while members; [ -n "$m" ]; do
    clock
    if [ "$t" -ge "$end" ]; then
      [ "$t" -lt $((end + 3)) ] || break
      send KILL
    fi
    nap
  done
fi
if [ -n "$pid" ]; then
  clock
  end=$((t + 2))
  while [ -e "$1.run" ] && alive "$ppid" "$pstart" && [ "$t" -lt "$end" ]; do nap; clock; done
fi
` + probeReport

// commandSignal sends one signal ($2, its name without SIG, such as TERM) to
// the command of one execution ($4) in the registry ($1), waiting up to $3
// seconds for it to be registered (awaitFunc). It reaches what a stop's
// SIGTERM reaches (groupFuncs), and returns at once: a sandbox run session's
// `signal` frame (w22/m1208).
const commandSignal = `registry=$1 sig=$2 wait=$3
shift 3
` + probeFuncs + groupFuncs + clockFuncs + awaitFunc + `await "$registry" "$1" "$wait" || exit 0
if target "$1"; then send "$sig"; fi
exit 0`

// maxProbedCommands bounds one probe's argv. The newest records are asked
// about first.
const maxProbedCommands = 100

// probeTimeout bounds one probe. The sweeper runs it under its suspend
// claim, which an exec arriving meanwhile waits on for suspendClaimGrace.
const probeTimeout = 5 * time.Second

// probeFailureGrace is how long after a record was last known to be running
// a registry that cannot be read still keeps its sandbox up. Past it the
// sandbox suspends as before, rather than bill for a pod bex cannot reach.
const probeFailureGrace = time.Hour

// commandExit is one command's end as the registry logged it: its exit
// code as a shell reports it (128+n for signal n), and, where the exec
// helper logged it under the session contract (v2), whether a signal ended
// it. The shell's log cannot tell `kill -TERM` from `exit 143`.
type commandExit struct {
	id   string
	code int
	at   time.Time
	// signal is the number of the signal that ended the command, 0 for
	// none, or signalUnknown when its log line cannot say (only the
	// session's helper contract, v2, logs it).
	signal int
}

const signalUnknown = -1

// exitCode is what the command's record keeps: -1 when a signal ended it,
// as its session's exit frame reads (w22/m1208, choice 6), else its code.
func (e commandExit) exitCode() int {
	if e.signal > 0 {
		return -1
	}
	return e.code
}

type commandReport struct {
	running []string
	exited  []commandExit
}

// stopGrace is how long a stopped command has to end after SIGTERM before
// what is left of it gets SIGKILL. Render publishes no figure; five seconds
// keeps the call well inside the API's 30 s response deadline.
const stopGrace = 5 * time.Second

// entryWait is how long a stop or a signal waits for a command that was just
// handed to the gateway to be registered (awaitFunc).
const entryWait = 5 * time.Second

// stopTimeout bounds one stop: the wait for the command's entry, the grace (up
// to a second more), the script's 3 s for SIGKILL to land and its 2 s for the
// wrapper to log the end, and the round trip.
const stopTimeout = entryWait + stopGrace + 10*time.Second

// probeCommands asks the sandbox's registry about ids. sandboxID is the
// sandbox's OpenSandbox id (osSandbox.ID), as for every registry script.
func (s *Service) probeCommands(ctx context.Context, ws, sandboxID string, ids []string) (commandReport, error) {
	return s.askRegistry(ctx, ws, sandboxID, probeTimeout, []string{commandProbe, "bex-probe", commandRegistry}, ids)
}

// stopCommand ends the command of one execution through the sandbox's
// registry, waiting up to wait for it to be registered, and reports on it
// (commandStop). It is not cancelled with the request: a caller that hangs up
// has still asked for the stop, and the record should read what came of it.
func (s *Service) stopCommand(ctx context.Context, ws, sandboxID, id string, wait time.Duration) (commandReport, error) {
	return s.askRegistry(context.WithoutCancel(ctx), ws, sandboxID, stopTimeout, []string{commandStop, "bex-stop", commandRegistry, seconds(stopGrace), seconds(wait)}, []string{id})
}

// seconds is d as the registry's scripts count time.
func seconds(d time.Duration) string { return strconv.Itoa(int(d / time.Second)) }

// signalTimeout bounds one signal: the wait for the command's entry, and the
// round trip.
const signalTimeout = entryWait + 5*time.Second

// signalCommand sends signal (one of sandboxexec.SessionSignals) to the
// command of one execution through the sandbox's registry (commandSignal).
func (s *Service) signalCommand(ctx context.Context, ws, sandboxID, id, signal string) error {
	_, err := s.askRegistry(ctx, ws, sandboxID, signalTimeout, []string{commandSignal, "bex-signal", commandRegistry, strings.TrimPrefix(signal, "SIG"), seconds(entryWait)}, []string{id})
	return err
}

// askRegistry runs one of the registry's scripts about ids in the sandbox
// and reads its report. It runs as bex-api itself, under the workspace's
// probe subject (whose authority is the ticket's HMAC), never as the caller
// whose request triggered it, and holds nothing active.
func (s *Service) askRegistry(ctx context.Context, ws, sandboxID string, timeout time.Duration, script, ids []string) (commandReport, error) {
	ctx = core.WithIdentity(ctx, core.Identity{Subject: sandboxexec.ProbeSubjectPrefix + ws, Method: "sandbox-command-probe"})
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res, err := s.systemExec(ctx, ws, sandboxID, "", slices.Concat([]string{"/bin/sh", "-c"}, script, ids))
	if err != nil {
		return commandReport{}, err
	}
	if res.ExitCode != 0 || res.Truncated {
		return commandReport{}, unreachable("the sandbox's command registry could not be read")
	}
	known := make(map[string]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	ended := map[string]bool{}
	var report commandReport
	var running []string
	for line := range strings.Lines(res.Stdout) {
		switch f := strings.Fields(line); {
		case len(f) == 2 && f[0] == "running" && known[f[1]]:
			running = append(running, f[1])
		case (len(f) == 4 || len(f) == 5) && f[0] == "exited" && known[f[1]]:
			code, errCode := strconv.Atoi(f[2])
			at, errAt := strconv.ParseInt(f[3], 10, 64)
			if errCode == nil && errAt == nil {
				e := commandExit{id: f[1], code: code, at: time.Unix(at, 0), signal: signalUnknown}
				if len(f) == 5 {
					if signal, err := strconv.Atoi(f[4]); err == nil && signal >= 0 {
						e.signal = signal
					}
				}
				report.exited = append(report.exited, e)
				ended[f[1]] = true
			}
		}
	}
	// A command logged as ended has ended, whatever its wrapper's last moment.
	for _, id := range running {
		if !ended[id] {
			report.running = append(report.running, id)
		}
	}
	return report, nil
}

// reconcileCommands brings a running sandbox's open records up to date with
// its registry. A command still running keeps its record open and the
// sandbox active. One that ended closes its record at its own exit and counts
// as activity then, so the idle window runs from the command's end; the time
// is the tenant's to write, so it is held to the present (the store holds it
// to the record's start). A stale record the registry does not know ends at
// its last refresh, as before. It reports whether a command still runs and
// when the last one ended.
func (s *Service) reconcileCommands(ctx context.Context, ws string, raw osSandbox, open []store.OpenSandboxExecution) (running bool, lastEnd time.Time, err error) {
	ids := make([]string, len(open))
	for i, o := range open {
		ids[i] = o.ID
	}
	report, err := s.probeCommands(ctx, ws, raw.ID, ids)
	if err != nil {
		return false, time.Time{}, err
	}
	now := s.Now()
	for _, id := range report.running {
		s.touchExecution(ctx, ws, id)
	}
	for _, e := range report.exited {
		if at := s.closeExited(ctx, ws, e, now); at.After(lastEnd) {
			lastEnd = at
		}
	}
	switch {
	case len(report.running) > 0:
		s.touchActivityAt(ctx, ws, raw.ID, now)
	case !lastEnd.IsZero():
		s.touchActivityAt(ctx, ws, raw.ID, lastEnd)
	}
	if err := s.Executions.StopStaleSandboxExecutions(ctx, ws, canonicalID(raw), now.Add(-executionStaleAfter)); err != nil {
		log.Printf("sandbox: close stale executions of %s: %v", canonicalID(raw), err)
	}
	return len(report.running) > 0, lastEnd, nil
}

// closeExited closes a record at the end its command logged, with its exit
// code, and returns that instant. The time is the tenant's to write, so it is
// held to now (the store holds it to the record's start).
func (s *Service) closeExited(ctx context.Context, ws string, e commandExit, now time.Time) time.Time {
	at := e.at
	if at.After(now) {
		at = now
	}
	code := e.exitCode()
	s.stopExecutionAt(ctx, ws, e.id, at, &code)
	return at
}

// linuxSignals are the names of Linux's signals by number (signal(7)): a
// sandbox runs Linux whatever bex-api's own system is.
var linuxSignals = [...]string{1: "SIGHUP", "SIGINT", "SIGQUIT", "SIGILL", "SIGTRAP", "SIGABRT", "SIGBUS", "SIGFPE",
	"SIGKILL", "SIGUSR1", "SIGSEGV", "SIGUSR2", "SIGPIPE", "SIGALRM", "SIGTERM", "SIGSTKFLT", "SIGCHLD", "SIGCONT",
	"SIGSTOP", "SIGTSTP", "SIGTTIN", "SIGTTOU", "SIGURG", "SIGXCPU", "SIGXFSZ", "SIGVTALRM", "SIGPROF", "SIGWINCH",
	"SIGIO", "SIGPWR", "SIGSYS"}

// maxLinuxSignal is Linux's highest signal number, SIGRTMAX.
const maxLinuxSignal = 64

// linuxSignalName is signal n's name, or SIGRTMIN+k for a real-time one.
func linuxSignalName(n int) string {
	switch {
	case n > 0 && n < len(linuxSignals):
		return linuxSignals[n]
	case n >= 34 && n <= maxLinuxSignal:
		return "SIGRTMIN+" + strconv.Itoa(n-34)
	}
	return "SIG" + strconv.Itoa(n)
}

// commandsKeepAwake is the idle sweeper's last check before it pauses a
// sandbox it claimed: a command whose stream ended without its exit may still
// be running, or have ended within the idle window. Only a sandbox with such
// a record pays for a probe. A registry that cannot be read keeps the sandbox
// up for another idle window, up to probeFailureGrace.
func (s *Service) commandsKeepAwake(ctx context.Context, ws string, raw osSandbox, idle time.Duration) bool {
	if s.Executions == nil || !s.execEnabled() {
		return false
	}
	now := s.Now()
	open, err := s.Executions.OpenSandboxExecutions(ctx, ws, canonicalID(raw), now, maxProbedCommands)
	if err != nil {
		log.Printf("sandbox idle: open executions workspace=%s sandbox=%s: %v", ws, raw.ID, err)
		return true
	}
	if len(open) == 0 {
		return false
	}
	running, lastEnd, err := s.reconcileCommands(ctx, ws, raw, open)
	if err != nil {
		var known time.Time
		for _, o := range open {
			if o.SeenAt.After(known) {
				known = o.SeenAt
			}
		}
		if now.Sub(known) >= probeFailureGrace {
			log.Printf("sandbox idle: command registry workspace=%s sandbox=%s unreadable for %s; suspending: %v", ws, raw.ID, probeFailureGrace, err)
			return false
		}
		log.Printf("sandbox idle: command registry workspace=%s sandbox=%s: %v", ws, raw.ID, err)
		s.touchActivityAt(ctx, ws, raw.ID, now)
		return true
	}
	return running || now.Sub(lastEnd) < idle
}
