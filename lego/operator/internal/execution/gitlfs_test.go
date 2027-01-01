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

package execution_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/execution"
)

// credential asks git for credentials through GitHubCredentialHelper, as the
// clone's git and git-lfs do (`git credential fill`, or reject for "erase"),
// in a directory of its own with the helper's mark under dir. It returns the
// password git got, "" when none.
func credential(t *testing.T, dir, action, request string) string {
	t.Helper()
	helper := strings.ReplaceAll(execution.GitHubCredentialHelper, "/tmp/bex-", filepath.Join(dir, "bex-"))
	cmd := exec.Command("sh", "-c", "git -c "+helper+" credential "+action)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(request + "\n")
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
		"GIT_ASKPASS=", "SSH_ASKPASS=", "GIT_AUTH_TOKEN=ghs_w41m12helper")
	out, _ := cmd.Output()
	for line := range strings.SplitSeq(string(out), "\n") {
		if password, ok := strings.CutPrefix(line, "password="); ok {
			return password
		}
	}
	return ""
}

// w41/m12: the helper gives the clone's token only to HTTPS requests for
// github.com. git-lfs ignores protocol.allow, so this check alone keeps the
// token off plain HTTP; and once a request reports it refused, the helper
// gives nothing more, so git-lfs 3.7.0 cannot ask again after every 401.
func TestGitHubCredentialHelperAnswersHTTPSForGitHubUntilRefused(t *testing.T) {
	dir := t.TempDir()
	for request, want := range map[string]string{
		"protocol=https\nhost=github.com\npath=octo/app.git": "ghs_w41m12helper",
		"protocol=http\nhost=github.com":                     "",
		"protocol=https\nhost=github.com.example.net":        "",
		"protocol=https\nhost=example.com":                   "",
		"protocol=ssh\nhost=github.com":                      "",
	} {
		if got := credential(t, dir, "fill", request); got != want {
			t.Errorf("%q: password %q, want %q", request, got, want)
		}
	}
	// A refusal for another host changes nothing.
	credential(t, dir, "reject", "protocol=https\nhost=example.com\nusername=x\npassword=y")
	if got := credential(t, dir, "fill", "protocol=https\nhost=github.com"); got == "" {
		t.Fatal("a refusal for example.com stopped the answers for github.com")
	}
	credential(t, dir, "reject", "protocol=https\nhost=github.com\nusername=x-access-token\npassword=ghs_w41m12helper")
	if got := credential(t, dir, "fill", "protocol=https\nhost=github.com"); got != "" {
		t.Errorf("after the token was refused, the helper still answered %q", got)
	}
}

// within runs `bex_within limit script` under sh, with env (NAME=value) over
// the test's own, and returns its output and status.
func within(t *testing.T, limit, script string, env ...string) (string, int) {
	t.Helper()
	return withinAs(t, execution.GitWithin, limit, script, env...)
}

// withinAs is within for another definition of bex_within. A run that has not
// returned after a minute is killed with every process it started, which a
// bex_within that leaves one paused would otherwise wait for without end.
func withinAs(t *testing.T, define, limit, script string, env ...string) (string, int) {
	t.Helper()
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-eu", "-c", strings.ReplaceAll(define, "/tmp/bex-", filepath.Join(dir, "bex-"))+
		`bex_within `+limit+` sh -c "$1"`, "sh", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), code
}

// bex_within keeps the command's status and output, leaving out each URL's
// credentials and query: a failed LFS download names its signed link.
func TestBexWithinKeepsTheStatusAndLeavesSecretsOutOfTheOutput(t *testing.T) {
	out, code := within(t, "30", `echo 'LFS: Get "https://github.com/media/oid?X-Amz-Signature=s3cret&repo=a": EOF' >&2; `+
		`echo "fetch from 'https://x-access-token:ghs_tok@github.com/octo/app.git' failed"; exit 3`)
	want := "LFS: Get \"https://github.com/media/oid\": EOF\nfetch from 'https://github.com/octo/app.git' failed\n"
	if code != 3 || out != want {
		t.Errorf("exit %d, output %q; want 3, %q", code, out, want)
	}
	if out, code := within(t, "30", "echo done"); code != 0 || out != "done\n" {
		t.Errorf("exit %d, output %q; want 0, done", code, out)
	}
}

// The clone phases read git's messages by their English wording, and find a
// submodule path's control characters by the image's character set: a command
// after GitWithin gets the first pinned and the second as it was. It prints
// the variables themselves, since a host may have no translations to show.
func TestGitWithinPinsTheLanguageOfMessagesAlone(t *testing.T) {
	for _, locale := range [][]string{
		{"LC_ALL=", "LC_MESSAGES=", "LC_CTYPE=C.UTF-8", "LANG=zh_CN.UTF-8"},
		{"LC_ALL=POSIX", "LC_MESSAGES=", "LC_CTYPE=C.UTF-8", "LANG=zh_CN.UTF-8"},
	} {
		out, code := within(t, "30", `echo "${LC_ALL-unset} $LC_MESSAGES $LC_CTYPE $LANG"`, locale...)
		if want := "unset C C.UTF-8 zh_CN.UTF-8\n"; code != 0 || out != want {
			t.Errorf("%q: exit %d, the command's LC_ALL, LC_MESSAGES, LC_CTYPE and LANG are %q; want %q", locale, code, out, want)
		}
	}
}

// At its limit bex_within stops the command and every process under it, as
// git waits for its LFS filter before it exits on a signal: a parent that
// holds off SIGTERM until its child ends would otherwise keep it waiting. None
// of them takes another step first, however far apart the signals land: the
// child, going on once its own child was stopped, would start a second sleep
// that nothing stops (w42-routine/053).
func TestBexWithinStopsTheCommandsTreeAtItsLimit(t *testing.T) {
	for name, define := range map[string]string{
		"signals at once":   execution.GitWithin,
		"signals far apart": `kill() { command kill "$@" || return; sleep 0.3; }` + "\n" + execution.GitWithin,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			start := time.Now()
			out, code := withinAs(t, define, "1", `trap "echo parent stopped" TERM; sh -c "sleep 30; echo child finished; sleep 30; :"; echo parent finished`)
			if took := time.Since(start); code != 124 || took > 15*time.Second {
				t.Errorf("exit %d after %s; want 124 at the limit\n%s", code, took, out)
			}
			if !strings.Contains(out, "operation timed out") || strings.Contains(out, "child finished") {
				t.Errorf("output %q; want the time limit's line, and the child stopped", out)
			}
		})
	}
}

// A command that ends while its tree is being stopped, as one the kernel kills
// for memory does, leaves no process of it paused.
func TestBexWithinLeavesNoProcessPausedWhenTheCommandEndsDuringTheStop(t *testing.T) {
	start := time.Now()
	out, code := withinAs(t, `kill() {
  command kill "$@" || return
  case "$*" in
    "-STOP $bex_within_pid") ;;
    -STOP*) command kill -KILL "$bex_within_pid"; sleep 0.3 ;;
  esac
}
`+execution.GitWithin, "1", `sh -c "sleep 30; :"; :`)
	if took := time.Since(start); code != 124 || took > 15*time.Second {
		t.Errorf("exit %d after %s; want 124 at the limit\n%s", code, took, out)
	}
}

// bex_within returns once its command ends, not at the limit, when its timer
// outlives the stop: a TERM that lands before the forked shell has become
// sleep is lost. A sleep that ignores TERM stands in for the lost stop, and
// the command ends once that timer runs.
func TestBexWithinReturnsWhenTheCommandEndsThoughItsTimerOutlivesTheStop(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	stubs, started := t.TempDir(), filepath.Join(t.TempDir(), "timer-started")
	stub := "#!/bin/sh\ntrap '' TERM\n: > \"$BEX_TIMER_STARTED\"\nexec " + sleep + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(stubs, "sleep"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := within(t, "30", `while [ ! -e "$BEX_TIMER_STARTED" ]; do "$BEX_SLEEP" 0.05; done; echo done`,
		"PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"), "BEX_TIMER_STARTED="+started, "BEX_SLEEP="+sleep)
	returned := time.Now()
	// Counted from the timer's start, which the command waits for: a busy macOS
	// can take many seconds over the first run of a script just written.
	timer, err := os.Stat(started)
	if err != nil {
		t.Fatalf("exit %d, output %q, and the timer never started: %v", code, out, err)
	}
	if took := returned.Sub(timer.ModTime()); code != 0 || out != "done\n" || took > 15*time.Second {
		t.Errorf("exit %d, output %q %s after the timer started; want 0, done, once the command ended", code, out, took)
	}
}

// The stop can land before the timer has set its trap, and then ends the timer
// itself. The shell's "Terminated" about that is no part of the command's
// output. A timer with no trap stands in for the early stop.
func TestBexWithinSaysNothingOfATimerStoppedBeforeItsTrap(t *testing.T) {
	const trap = `trap 'kill "$bex_within_sleep" 2>/dev/null; exit 0' TERM`
	if !strings.Contains(execution.GitWithin, trap) {
		t.Fatalf("GitWithin has no %q to take out", trap)
	}
	if out, code := withinAs(t, strings.Replace(execution.GitWithin, trap, ":", 1), "5", "echo done"); code != 0 || out != "done\n" {
		t.Errorf("exit %d, output %q; want 0, done", code, out)
	}
}
