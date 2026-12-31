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

	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// A native build waits out Docker Hub's rate limit (docs/ADR060 D2,
// w8-routine/m1004). Docker Hub counts anonymous requests by address, and every
// workspace's builds leave through the same few, so a refusal says nothing
// about the customer's code and usually ends by itself. An image deploy waits
// for the same answer (controller.imageRegistryWait), and a build does by the
// same rule: 30 s doubling to 5 minutes, or as long as Retry-After says, for
// RegistryWaitBound from the first refusal.
//
// The bound is the whole build's. The resolve and buildkit phases of an attempt
// share one end through RegistryWaitFile, and an attempt that has waited is the
// build's last: another pod cannot know how long this one waited, so a failure
// that would earn a retry ends the Job instead (ExitWaited).
const (
	// RegistryWaitBound is how long a build waits in all.
	RegistryWaitBound = 15 * time.Minute
	registryWaitFirst = 30 * time.Second
	registryWaitMost  = 5 * time.Minute
	// RegistryWaitFile holds the wait's end in epoch seconds, written at the
	// first refusal. Its presence says the attempt waited.
	RegistryWaitFile = outputMount + "/bex-registry-wait"
)

// registryWaitLine is the build log's line when a wait begins, in the words of
// an image deploy's stall message (imageRegistryRateLimitedMessage).
func registryWaitLine(what string) string {
	return fmt.Sprintf(registryWaitLinePrefix+"it rate-limited the read of %s (HTTP 429); bex retries it automatically for up to %d minutes",
		what, int(RegistryWaitBound.Minutes()))
}

const registryWaitLinePrefix = "==> Waiting for Docker Hub: "

// RateLimitedError is a read Docker Hub still refused when the build's wait was
// over: the platform's failure, never the customer's.
type RateLimitedError struct {
	What string
	err  error
}

const rateLimitedPrefix, rateLimitedSuffix = "Docker Hub still rate-limits the read of ", " (HTTP 429)"

func (e *RateLimitedError) Error() string { return rateLimitedPrefix + e.What + rateLimitedSuffix }
func (e *RateLimitedError) Unwrap() error { return e.err }

// rateLimitedRead is what a phase that ended on a RateLimitedError was reading,
// from its output.
func rateLimitedRead(output string) (what string, ok bool) {
	at := strings.LastIndex(output, rateLimitedPrefix)
	if at < 0 {
		return "", false
	}
	what, _, ok = strings.Cut(output[at+len(rateLimitedPrefix):], rateLimitedSuffix)
	return what, ok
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
		if transient.Status == http.StatusTooManyRequests {
			if pause = w.refused(what, transient.RetryAfter); pause <= 0 {
				return &RateLimitedError{What: what, err: err}
			}
		} else if failures++; failures > registryReadAttempts {
			return err
		}
		if err := w.pause(ctx, pause); err != nil {
			return err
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
			_, _ = fmt.Fprintln(w.say, registryWaitLine(what))
		}
	}
	w.refusals++
	pause := min(registryWaitFirst<<min(w.refusals-1, 4), registryWaitMost)
	return min(max(pause, retryAfter), w.end.Sub(now()))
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
  [ "$bex_refusals" -gt 0 ] || printf '` + registryWaitLine("%s") + `\n' "$(cat ` + refusedSolveFile + `.image)"
  bex_pause=$(( ` + strconv.Itoa(int(registryWaitFirst.Seconds())) + ` << bex_refusals ))
  bex_refusals=$(( bex_refusals < 4 ? bex_refusals + 1 : 4 ))
  [ "$bex_pause" -le ` + strconv.Itoa(int(registryWaitMost.Seconds())) + ` ] || bex_pause=` + strconv.Itoa(int(registryWaitMost.Seconds())) + `
  [ "$bex_pause" -le $(( bex_end - bex_now )) ] || bex_pause=$(( bex_end - bex_now ))
  sleep "$bex_pause"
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
    /^#[0-9]+ / {
      if (!($1 in header)) header[$1] = $0
      if (index($0, "] ` + nativeEnvRunMount + `")) command = 1
      if ($2 == "ERROR:" && !command && /429 Too Many Requests|toomanyrequests/ && image(header[$1]) != "") {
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
