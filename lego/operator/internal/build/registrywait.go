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

package build

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A native build waits out Docker Hub's rate limit (docs/ADR060 D2,
// w8-routine/m1004). Docker Hub counts anonymous requests by address, and every
// workspace's builds leave through the same few, so a refusal says nothing
// about the customer's code and usually ends by itself. A build waits on
// registry.RetryDelay's schedule, or as long as Retry-After says, for
// RegistryWaitBound from the first refusal. An image deploy waits for the same
// answer (controller.imageRegistryWait) from a second or two up, as its registry
// may count by the second.
//
// The bound is the whole build's. The resolve and buildkit phases of an attempt
// share one end through RegistryWaitFile, and an attempt that has waited is the
// build's last: another pod cannot know how long this one waited, so a failure
// that would earn a retry ends the Job instead (ExitWaited). Two attempts start
// over all the same, their wait too: one on a node that was drained, and one
// whose image could not be signed, as cosign's exit is its own.
//
// The seconds waited are the platform's, so the workspace is not billed for
// them (docs/ADR023, w8-routine/612). Each phase that pauses adds the pause to
// RegistryWaitFile, and the push reports their sum (reportRegistryWait), not
// the buildkit phase: that one may still be exporting the cache when the build
// is metered at its push, and its message on a failure is the tail of an
// output the customer's command writes to. The push runs no customer code, and
// no step of a build mounts the volume the file is on. A resolve phase that
// refuses the customer's version ends the build before the push, and reports
// for itself (RefusalMessage).
const (
	// RegistryWaitBound is how long a build waits in all.
	RegistryWaitBound = appv1alpha1.BuildRegistryWaitBound
	// RegistryWaitFile holds the wait's end in epoch seconds on its first
	// line, written at the first refusal, and under it the whole seconds of
	// each pause that is over. Its presence says the attempt waited.
	RegistryWaitFile = outputMount + "/bex-registry-wait"
	// registryWaitedLine heads the termination message in which a phase
	// reports the whole seconds the attempt waited (cutRegistryWaited).
	registryWaitedLine = "registry-waited "
)

// reportRegistryWait has the push open its termination message with the
// pauses RegistryWaitFile counts. A build that did not wait leaves no line.
const reportRegistryWait = `{ awk 'NR > 1 { s += $1 } END { if (s > 0) print "` + registryWaitedLine + `" s }' ` + RegistryWaitFile + ` >> /dev/termination-log; } 2>/dev/null || :
`

// RefusalMessage is the termination message of a resolve phase that refused
// the customer's version, with what it said. It opens with the seconds the
// phase waited even when there were none, so that nothing the customer wrote
// can stand where the operator reads them. What it said is cut to what a
// deploy's reason shows, as the kubelet keeps only the end of a long message.
func (d *DockerHubResolver) RefusalMessage(said string) string {
	return registryWaitedLine + strconv.FormatInt(d.wait.waited, 10) + "\n" + execution.FailureTail(said)
}

// cutRegistryWaited splits a termination message into the seconds its first
// line reports (registryWaitedLine) and what follows. A message that does not
// open with such a line is returned whole.
func cutRegistryWaited(message string) (seconds int64, rest string) {
	line, rest, _ := strings.Cut(message, "\n")
	digits, ok := strings.CutPrefix(line, registryWaitedLine)
	seconds, err := strconv.ParseInt(digits, 10, 64)
	if !ok || err != nil || seconds < 0 {
		return 0, message
	}
	return seconds, rest
}

// registryWaitedSeconds is how long pod's attempt waited, as the one phase
// that knows it reported: its push, or a resolve phase that refused the
// customer's version. Only an exit on which the message is that phase's own
// counts. On any other it may be the end of the phase's log, which the kubelet
// puts there for a phase that failed without one; the log of a push that got
// no image is empty.
func registryWaitedSeconds(pod *corev1.Pod) (seconds int64) {
	for _, cs := range containerStatuses(pod) {
		t := cs.State.Terminated
		if t == nil {
			continue
		}
		pushed := cs.Name == pushContainer && (t.ExitCode == 0 || t.ExitCode == exitImageNotBuilt)
		refused := cs.Name == nativeResolveContainer && t.ExitCode == ExitTenantError
		if pushed || refused {
			seconds, _ = cutRegistryWaited(t.Message)
		}
	}
	return seconds
}

// registryWaitLine is the build log's line when a phase's wait begins, in the
// words of an image deploy's stall message (imageRegistryRateLimitedMessage):
// what it reads, and the minutes the wait may still last. Both are strings, so
// that waitingSolve can leave them to printf.
func registryWaitLine(what, minutes string) string {
	return registryWaitLinePrefix + "it rate-limited the read of " + what + " (HTTP 429); bex retries it automatically for up to " + minutes + " minutes"
}

const registryWaitLinePrefix = "==> Waiting for Docker Hub: "

// ExitAfterWait is the exit of a phase that ends with code: ExitWaited for one
// the Job would retry, when file says that the attempt has waited.
func ExitAfterWait(code int, file string) int {
	if _, err := os.Stat(file); err == nil && code != 0 && code != ExitTenantError {
		return ExitWaited
	}
	return code
}

// RateLimitedError is a read Docker Hub still refused when the build's wait was
// over: the platform's failure, never the customer's. What begins with the
// repository: "node:25.8.1-bookworm" or "node tags".
type RateLimitedError struct {
	What string
	err  error
}

const rateLimitedPrefix, rateLimitedSuffix = "Docker Hub still rate-limits the read of ", " (HTTP 429)"

func (e *RateLimitedError) Error() string { return rateLimitedPrefix + e.What + rateLimitedSuffix }
func (e *RateLimitedError) Unwrap() error { return e.err }

// rateLimitedFetch is the fetch that ended a resolve phase on a
// RateLimitedError, from the phase's output, or nil when it ended on something
// else.
func rateLimitedFetch(output string) *PlatformFetch {
	at := strings.LastIndex(output, rateLimitedPrefix)
	if at < 0 {
		return nil
	}
	image, _, _ := strings.Cut(output[at+len(rateLimitedPrefix):], " ")
	_, name := imageSource(image)
	return &PlatformFetch{Tool: platformToolName(name), Host: dockerHubHost, Status: rateLimitedStatus}
}

// registryWait makes a resolver's reads and waits between them. The zero value
// waits on the real clock, says nothing and shares its end with nobody.
type registryWait struct {
	file  string
	say   io.Writer
	now   func() time.Time
	sleep func(context.Context, time.Duration) error

	end      time.Time
	refusals int
	waited   int64 // whole seconds of the pauses that are over
}

// read calls ask until it answers. A rate limit is waited out; a server error
// or a request that failed is asked again twice, a few seconds apart; anything
// else is the registry's answer.
func (w *registryWait) read(ctx context.Context, what string, ask func() error) error {
	for failures := 1; ; {
		err := ask()
		transient, ok := errors.AsType[*registry.TransientError](err)
		if !ok || ctx.Err() != nil {
			return err
		}
		pause := time.Duration(failures) * registryReadPause
		limited := transient.Status == http.StatusTooManyRequests
		if limited {
			if pause = w.refused(what, transient.RetryAfter); pause <= 0 {
				return &RateLimitedError{What: what, err: err}
			}
		} else if failures++; failures > registryReadAttempts {
			return err
		}
		if err := w.pause(ctx, pause); err != nil {
			return err
		}
		if limited {
			w.count(pause)
		}
	}
}

// registryReadAttempts bounds the reads of one thing that got no answer, and
// registryReadPause is the pause before the second, doubled before the third.
const (
	registryReadAttempts = 3
	registryReadPause    = 2 * time.Second
)

// refused is how long to wait after a refusal, 0 once the build has waited all
// it may. The first refusal starts the wait and says so at once: the phase holds
// everything else it says until it ends (SayNativeNarration). A registry that
// asks for more than is left is asked once more at the end.
func (w *registryWait) refused(what string, retryAfter time.Duration) time.Duration {
	now := time.Now
	if w.now != nil {
		now = w.now
	}
	if w.end.IsZero() {
		w.end = now().Add(RegistryWaitBound)
		if w.file != "" {
			// Best effort: the buildkit phase then counts a wait of its own.
			_ = os.WriteFile(w.file, []byte(strconv.FormatInt(w.end.Unix(), 10)+"\n"), 0o644)
		}
		if w.say != nil {
			_, _ = fmt.Fprintln(w.say, registryWaitLine(what, strconv.Itoa(int(RegistryWaitBound.Minutes()))))
		}
	}
	w.refusals++
	return min(max(registry.RetryDelay(w.refusals), retryAfter), w.end.Sub(now()))
}

// count adds a pause that is over to the build's wait, for its push to report.
func (w *registryWait) count(pause time.Duration) {
	seconds := int64(pause / time.Second)
	w.waited += seconds
	// Best effort: a pause that is not written down is billed.
	if f, err := os.OpenFile(w.file, os.O_APPEND|os.O_WRONLY, 0); err == nil {
		_, _ = fmt.Fprintln(f, seconds)
		_ = f.Close()
	}
}

func (w *registryWait) pause(ctx context.Context, d time.Duration) error {
	if w.sleep != nil {
		return w.sleep(ctx, d)
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// refusedSolveFile holds back the end of an image solve that Docker Hub
// refused, and refusedSolveFile+".image" names the image it was reading.
const refusedSolveFile = "/tmp/bex-refused"

// waitingSolve is the buildctl wrapper's image solve on a native build. Every
// image such a build pulls is one bex names, so a pull that Docker Hub
// rate-limits is waited out as the resolve phase's reads are, against the same
// end, and solved again by the same daemon, which has kept what it pulled.
//
// Only an image's own step counts: the step that failed is a pull, and its error
// is a 429. What the customer's build command prints is never an error of a pull
// step, however it reads, and once that command has started nothing is solved
// again, so it never runs twice.
//
// The end of a refused solve, from the error on, stays out of the log unless it
// is the one that fails the build. BuildKit does not pass Retry-After on, so
// the pauses are the resolver's own, 30 s doubling to 5 minutes.
var waitingSolve = `bex_refusals=0
bex_wait() {
  bex_now=$(date +%s)
  { read -r bex_end < ` + RegistryWaitFile + `; } 2>/dev/null || bex_end=
  case $bex_end in ''|*[!0-9]*)
    bex_end=$(( bex_now + ` + strconv.Itoa(int(RegistryWaitBound.Seconds())) + ` ))
    echo "$bex_end" > ` + RegistryWaitFile + ` ;;
  esac
  [ "$bex_now" -lt "$bex_end" ] || return 1
  [ "$bex_refusals" -gt 0 ] || printf '` + registryWaitLine("%s", "%d") + `\n' "$(cat ` + refusedSolveFile + `.image)" $(( (bex_end - bex_now + 59) / 60 ))
  bex_pause=$(( ` + strconv.Itoa(int(registry.RetryFirst.Seconds())) + ` << bex_refusals ))
  bex_refusals=$(( bex_refusals < 4 ? bex_refusals + 1 : 4 ))
  [ "$bex_pause" -le ` + strconv.Itoa(int(registry.RetryMost.Seconds())) + ` ] || bex_pause=` + strconv.Itoa(int(registry.RetryMost.Seconds())) + `
  [ "$bex_pause" -le $(( bex_end - bex_now )) ] || bex_pause=$(( bex_end - bex_now ))
  sleep "$bex_pause"
  { echo "$bex_pause" >> ` + RegistryWaitFile + `; } 2>/dev/null || :
}
while :; do
  rm -f ` + refusedSolveFile + `*
  { buildctl "$bex_addr" "$@" 2>&1; echo $? > ` + refusedSolveFile + `.rc; } | awk -v held=` + refusedSolveFile + ` '
    # The Docker Hub image that step header h pulls, "" for any other step.
    function image(h) {
      if (!match(h, /(load metadata for |docker-image:\/\/|\] FROM |--from=)[^ ]+:[^ ]+/)) return ""
      h = substr(h, RSTART, RLENGTH)
      sub(/^(load metadata for |docker-image:\/\/|\] FROM |--from=)/, "", h)
      sub(/@.*/, "", h); sub(/^docker\.io\//, "", h); sub(/^library\//, "", h)
      return h ~ /^[^\/]*[.:][^\/]*\// ? "" : h
    }
    refused { print > held; next }
    command { print; fflush(); next }
    /^#[0-9]+ / {
      if (!($1 in header)) header[$1] = $0
      command = index($0, "] ` + nativeEnvRunMount + `")
      if ($2 == "ERROR:" && /429 Too Many Requests|toomanyrequests/ && image(header[$1]) != "") {
        refused = 1
        print image(header[$1]) > (held ".image")
        print > held
        next
      }
    }
    { print; fflush() }
  '
  bex_solved=$(cat ` + refusedSolveFile + `.rc 2>/dev/null || echo 1)
  [ -s ` + refusedSolveFile + ` ] && [ "$bex_solved" != 0 ] && bex_wait || break
done
cat ` + refusedSolveFile + ` 2>/dev/null
[ "$bex_solved" = 0 ] || exit "$bex_solved"
`
