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
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sandboxtest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The wrapper and the probe run under this host's real /bin/sh and /proc,
// as pods/exec runs them in the sandbox (w32/m381).

func needProc(t *testing.T) {
	t.Helper()
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("no /proc on this host")
	}
	needSh(t)
}

// registeredCommand is the wrapper's process for one command recorded under
// registry, started in a home directory with bash on PATH.
func registeredCommand(t *testing.T, registry, command string) (*exec.Cmd, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	return wrappedCommand(t, execArgv(command, registry))
}

// wrappedCommand runs a wrapper's argv in a home directory with bash on
// PATH.
func wrappedCommand(t *testing.T, argv []string) (*exec.Cmd, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + pathWithBash(t) + ":/usr/bin:/bin"}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	return cmd, &out, &errOut
}

// commandExitCode is a finished process's exit code; any other error fails.
func commandExitCode(t *testing.T, err error) int {
	t.Helper()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.ExitCode()
	}
	t.Fatal(err)
	return -1
}

func probeRegistry(t *testing.T, dir string, ids ...string) string {
	t.Helper()
	out, err := exec.Command("/bin/sh", append([]string{"-c", commandProbe, "bex-probe", dir}, ids...)...).Output()
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	return string(out)
}

// waitForContent returns path's content once it has some. A registry entry
// exists empty for a moment: the wrapper's redirection creates it before
// printf writes the line.
func waitForContent(t *testing.T, path string) string {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			return string(b)
		}
	}
	t.Fatalf("%s never appeared", path)
	return ""
}

// The registry changes nothing the command sees: bash in the home directory,
// the stdout/stderr split and the exit code are as w32/m348 pinned them.
func TestARegisteredCommandRunsAsBeforeAndRecordsItsExit(t *testing.T) {
	onBothPaths(t, testARegisteredCommandRunsAsBeforeAndRecordsItsExit)
}
func testARegisteredCommandRunsAsBeforeAndRecordsItsExit(t *testing.T) {
	needProc(t)
	dir := t.TempDir()
	cmd, out, errOut := registeredCommand(t, filepath.Join(dir, "exe-1"), `pwd; echo out; echo err >&2; arr=(a b); echo ${arr[1]}; exit 7`)
	home := strings.TrimPrefix(cmd.Env[0], "HOME=")
	before := time.Now().Unix()
	if code := commandExitCode(t, cmd.Run()); code != 7 || out.String() != home+"\nout\nb\n" || errOut.String() != "err\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "exe-1.run")); !os.IsNotExist(err) {
		t.Errorf("the ended command is still registered as running: %v", err)
	}
	got := probeRegistry(t, dir, "exe-1", "exe-unknown")
	var at int64
	if _, err := fmt.Sscanf(got, "exited exe-1 7 %d\n", &at); err != nil || at < before || at > time.Now().Unix() {
		t.Fatalf("probe = %q, want exe-1 exited 7 now", got)
	}
}

func TestARunningCommandIsInTheRegistryUntilItEnds(t *testing.T) {
	onBothPaths(t, testARunningCommandIsInTheRegistryUntilItEnds)
}
func testARunningCommandIsInTheRegistryUntilItEnds(t *testing.T) {
	needProc(t)
	dir := t.TempDir()
	cmd, _, _ := registeredCommand(t, filepath.Join(dir, "exe-2"), `sleep 1; exit 3`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitForContent(t, filepath.Join(dir, "exe-2.run"))
	if got := probeRegistry(t, dir, "exe-2"); got != "running exe-2\n" {
		t.Fatalf("while it runs, probe = %q", got)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 3 {
		t.Fatalf("exit %d, want 3", code)
	}
	if got := probeRegistry(t, dir, "exe-2"); !strings.HasPrefix(got, "exited exe-2 3 ") {
		t.Fatalf("after it ended, probe = %q", got)
	}
}

// After a resume the sandbox's PIDs start again, so a stale entry's PID may
// name another process: only the PID with the recorded start time counts.
func TestAStaleRegistryEntryIsNotRunning(t *testing.T) {
	needProc(t)
	dir := t.TempDir()
	for id, entry := range map[string]string{
		"exe-reused": strconv.Itoa(os.Getpid()) + " 1\n", // alive, but not since tick 1
		"exe-gone":   "999999999 1\n",
		"exe-blank":  strconv.Itoa(os.Getpid()) + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, id+".run"), []byte(entry), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := probeRegistry(t, dir, "exe-reused", "exe-gone", "exe-blank"); got != "" {
		t.Fatalf("probe = %q, want nothing running", got)
	}
}

// The command runs in the foreground, so it keeps SIGINT: a background child
// of a non-interactive shell starts with it ignored and could not trap it.
// The entry is written before the command starts, so the signal waits for the
// command to say its trap is set: sent sooner, it ends the command before the
// trap exists (exit 130), as it would in any shell.
func TestARegisteredCommandKeepsSIGINT(t *testing.T) {
	onBothPaths(t, testARegisteredCommandKeepsSIGINT)
}
func testARegisteredCommandKeepsSIGINT(t *testing.T) {
	needProc(t)
	dir := t.TempDir()
	cmd, out, _ := registeredCommand(t, filepath.Join(dir, "exe-4"), `trap 'echo got-int; exit 5' INT; echo set >trap-set; while :; do sleep 0.05; done`)
	home := strings.TrimPrefix(cmd.Env[0], "HOME=")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	entry := waitForContent(t, filepath.Join(dir, "exe-4.run"))
	waitForContent(t, filepath.Join(home, "trap-set"))
	pid, err := strconv.Atoi(strings.Fields(entry)[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 5 || out.String() != "got-int\n" {
		t.Fatalf("exit %d, stdout %q: the command did not trap its SIGINT", code, out)
	}
}

// Render: "Background processes do not keep a sandbox active after the
// command that started them finishes".
func TestABackgroundProcessOfAFinishedCommandIsNotRunning(t *testing.T) {
	onBothPaths(t, testABackgroundProcessOfAFinishedCommandIsNotRunning)
}
func testABackgroundProcessOfAFinishedCommandIsNotRunning(t *testing.T) {
	needProc(t)
	dir := t.TempDir()
	cmd, _, _ := registeredCommand(t, filepath.Join(dir, "exe-5"), `sleep 3 >/dev/null 2>&1 & echo started`)
	if code := commandExitCode(t, cmd.Run()); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got := probeRegistry(t, dir, "exe-5"); !strings.HasPrefix(got, "exited exe-5 0 ") {
		t.Fatalf("probe = %q, want exe-5 ended while its background sleep runs", got)
	}
}

// A root filesystem where the registry cannot be made still runs the command.
func TestARegistryThatCannotBeMadeStillRunsTheCommand(t *testing.T) {
	onBothPaths(t, testARegistryThatCannotBeMadeStillRunsTheCommand)
}
func testARegistryThatCannotBeMadeStillRunsTheCommand(t *testing.T) {
	needProc(t)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd, out, _ := registeredCommand(t, filepath.Join(blocker, "exe-6"), `echo ran; exit 4`)
	if code := commandExitCode(t, cmd.Run()); code != 4 || out.String() != "ran\n" {
		t.Fatalf("exit %d, stdout %q", code, out)
	}
}

// The exit log stays bounded: past 1 MiB it moves aside, and the probe reads
// both halves.
func TestTheExitLogRotatesAndBothHalvesAreRead(t *testing.T) {
	onBothPaths(t, testTheExitLogRotatesAndBothHalvesAreRead)
}
func testTheExitLogRotatesAndBothHalvesAreRead(t *testing.T) {
	needProc(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "exits"), bytes.Repeat([]byte("exe-old 0 1\n"), 1<<20/12+1), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"exe-7", "exe-8"} {
		cmd, _, _ := registeredCommand(t, filepath.Join(dir, id), "exit 0")
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(filepath.Join(dir, "exits")); err != nil || info.Size() > 64 {
		t.Fatalf("exits = %v (%v), want a fresh log after the rotation", info, err)
	}
	got := probeRegistry(t, dir, "exe-7", "exe-8")
	if !strings.Contains(got, "exited exe-7 0 ") || !strings.Contains(got, "exited exe-8 0 ") {
		t.Fatalf("probe = %q, want both commands from both halves", got)
	}
}

// w3-routine/m765: an image with only Render's six utilities (no bash, so
// /bin/sh runs the command) runs a command as any image does: its output, its
// exit code, and nothing of the wrapper's own on stderr.
func TestACommandRunsWithOnlyRendersUtilities(t *testing.T) {
	onBothPaths(t, testACommandRunsWithOnlyRendersUtilities)
}
func testACommandRunsWithOnlyRendersUtilities(t *testing.T) {
	needSh(t)
	useStartDirRecord(t, nil)
	path, dir := sandboxtest.MinimalPath(t), t.TempDir()
	for id, c := range map[string]struct {
		command, stdout, stderr string
		exit                    int
	}{
		"exe-ok":    {"echo ok", "ok\n", "", 0},
		"exe-seven": {"exit 7", "", "", 7},
		"exe-shell": {`echo "$0"; echo err >&2; exit 3`, "/bin/sh\n", "err\n", 3},
	} {
		cmd, out, errOut := minimalCommand(t, path, filepath.Join(dir, id), c.command)
		if code := commandExitCode(t, cmd.Run()); code != c.exit || out.String() != c.stdout || errOut.String() != c.stderr {
			t.Errorf("%s: %q = exit %d, stdout %q, stderr %q; want exit %d, stdout %q, stderr %q", id, c.command, code, out, errOut, c.exit, c.stdout, c.stderr)
		}
	}
}

// minimalCommand is registeredCommand in a session of its own, with path, a
// sandboxtest.MinimalPath, as the image's whole PATH.
func minimalCommand(t *testing.T, path, registry, command string) (*exec.Cmd, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	cmd, out, errOut := registeredCommand(t, registry, command)
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + path}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd, out, errOut
}

// onMinimalPath runs one of the registry's scripts with path as the image's
// whole PATH and returns its report, failing unless it ends within limit and
// prints nothing else.
func onMinimalPath(t *testing.T, path string, limit time.Duration, script string, args ...string) string {
	t.Helper()
	cmd := exec.Command("/bin/sh", append([]string{"-c", script, "bex-registry"}, args...)...)
	cmd.Env = []string{"PATH=" + path}
	out, err := sandboxtest.Output(t, cmd, limit)
	if err != nil {
		t.Fatalf("registry script: %v: %s", err, out)
	}
	return string(out)
}

// holdOpen is a command that runs until it is killed, in an image with no
// sleep (KeepRunning).
const holdOpen = ": | cat 0<>/proc/self/fd/0"

// w3-routine/m765: in an image with only Render's six utilities the registry
// answers as in any other, with no awk to read its log and neither date nor
// sleep to wait with. Every pod such an image can start in has the exec
// helper, which writes the log.
func TestTheRegistryWorksWithOnlyRendersUtilities(t *testing.T) {
	needProc(t)
	useStartDirRecord(t, nil)
	useExecHelper(t, builtExecHelper(t, ""))
	path := sandboxtest.MinimalPath(t)
	start := func(t *testing.T, dir, id, command string) *exec.Cmd {
		t.Helper()
		cmd, _, _ := minimalCommand(t, path, filepath.Join(dir, id), command)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
		return cmd
	}

	t.Run("probe", func(t *testing.T) {
		dir := t.TempDir()
		before := time.Now().Unix()
		if code := commandExitCode(t, start(t, dir, "exe-m1", "exit 7").Wait()); code != 7 {
			t.Fatalf("exit %d, want 7", code)
		}
		cmd := start(t, dir, "exe-m2", holdOpen)
		pid := strings.Fields(waitForContent(t, filepath.Join(dir, "exe-m2.run")))[0]
		killLater(t, pid)
		got := onMinimalPath(t, path, 20*time.Second, commandProbe, dir, "exe-m1", "exe-m2", "exe-unknown")
		var at int64
		if _, err := fmt.Sscanf(got, "running exe-m2\nexited exe-m1 7 %d\n", &at); err != nil || at < before || at > time.Now().Unix() || strings.Count(got, "\n") != 2 {
			t.Fatalf("probe = %q, want exe-m2 running and exe-m1 exited 7 between %d and now", got, before)
		}
		onMinimalPath(t, path, 20*time.Second, commandSignal, dir, "TERM", "exe-m2")
		_ = cmd.Wait()
		if got := onMinimalPath(t, path, 20*time.Second, commandProbe, dir, "exe-m2"); !strings.HasPrefix(got, "exited exe-m2 143 ") {
			t.Fatalf("after its SIGTERM, probe = %q; want exe-m2 exited 143", got)
		}
	})

	// The stop's grace ends though nothing in the image tells the time or
	// waits: without a clock, the script would spin in the sandbox for as
	// long as the command ignored its SIGTERM.
	t.Run("stop of a command that ignores SIGTERM", func(t *testing.T) {
		dir := t.TempDir()
		cmd := start(t, dir, "exe-m3", `trap '' TERM; echo set >trap-set; `+holdOpen)
		pid := strings.Fields(waitForContent(t, filepath.Join(dir, "exe-m3.run")))[0]
		killLater(t, pid)
		waitForContent(t, filepath.Join(strings.TrimPrefix(cmd.Env[0], "HOME="), "trap-set"))
		waited := make(chan struct{})
		go func() { _ = cmd.Wait(); close(waited) }()
		started := time.Now()
		if got := onMinimalPath(t, path, 30*time.Second, commandStop, dir, "1", "exe-m3"); !strings.HasPrefix(got, "exited exe-m3 137 ") {
			t.Fatalf("stop = %q, want exe-m3 exited 137", got)
		}
		if took := time.Since(started); took < time.Second {
			t.Fatalf("the stop took %s, less than the command's 1 s grace", took)
		}
		<-waited
		waitGone(t, "stop", pid)
	})

	// A session's signal may come before its command is registered, and waits
	// for it.
	t.Run("signal sent before the command is registered", func(t *testing.T) {
		dir := t.TempDir()
		signalled := make(chan string, 1)
		script := exec.Command("/bin/sh", "-c", commandSignal, "bex-signal", dir, "TERM", "exe-m4")
		script.Env = []string{"PATH=" + path}
		go func() {
			out, err := script.CombinedOutput()
			signalled <- fmt.Sprintf("%s%v", out, err)
		}()
		time.Sleep(300 * time.Millisecond)
		cmd := start(t, dir, "exe-m4", holdOpen)
		if got := <-signalled; got != "<nil>" {
			t.Fatalf("signal = %q, want it to end quietly", got)
		}
		waited := make(chan error, 1)
		go func() { waited <- cmd.Wait() }()
		select {
		case err := <-waited:
			if code := commandExitCode(t, err); code != 143 {
				t.Fatalf("exit %d, want 143", code)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the command still runs: its signal did not wait for it to be registered")
		}
	})
}

// clock reads the time where the image has no date, or one that answers
// something else, from /proc.
func TestTheRegistryScriptsTellTheTimeWithoutDate(t *testing.T) {
	needProc(t)
	bare, broken := sandboxtest.MinimalPath(t), sandboxtest.MinimalPath(t)
	sandboxtest.AddProgram(t, broken, "date", "echo +%s")
	for name, path := range map[string]string{"date": "/usr/bin:/bin", "no date": bare, "a date that knows no %s": broken} {
		got := strings.TrimSpace(onMinimalPath(t, path, 20*time.Second, clockFuncs+`clock; echo "$t"`))
		now := time.Now().Unix()
		if at, err := strconv.ParseInt(got, 10, 64); err != nil || at < now-3 || at > now+2 {
			t.Errorf("%s: clock = %q, want about %d", name, got, now)
		}
	}
}

// An ordinary sandbox's exec names its registry entry after its record, so a
// stream that ends without the command's exit leaves the record open for the
// registry to close. An exit on the stream closes it at once, as before.
func TestAStreamWithoutTheCommandsExitLeavesItsRecordOpen(t *testing.T) {
	secret := []byte("exec-secret")
	for name, tc := range map[string]struct {
		events string
		open   bool
	}{
		"client gone":  {events: "event: output\ndata: {\"stream\":\"stdout\",\"data\":\"partial\"}\n\n", open: true},
		"command done": {events: "event: exit\ndata: {\"exit_code\":2}\n\n"},
	} {
		t.Run(name, func(t *testing.T) {
			var argv []string
			gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				claims, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now())
				if err != nil {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				argv = claims.Command
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = w.Write([]byte(tc.events))
			}))
			defer gw.Close()
			execs := &fakeExecutions{}
			svc := &Service{
				Base:       &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
				Client:     execSandboxClient(t, "id-a"),
				Exec:       &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
				Executions: execs,
			}
			rr := httptest.NewRecorder()
			if err := svc.StreamExec(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "sleep 480"}, rr, rr.Flush); err != nil {
				t.Fatal(err)
			}
			rows := execs.snapshot()
			if len(rows) != 1 {
				t.Fatalf("records = %+v", rows)
			}
			if want := []string{commandRegistry + "/" + rows[0].ID, commandStart, logCopyTarget, startDirRecord, "sleep 480"}; len(argv) < 5 || !slices.Equal(argv[len(argv)-5:], want) {
				t.Fatalf("argv = %q, want it to end with the registry entry, the start script, the log copy's target, the starting directory's record, then the command: %q", argv, want)
			}
			if open := rows[0].StoppedAt == nil; open != tc.open {
				t.Fatalf("record %+v open = %v, want %v", rows[0], open, tc.open)
			}
			if !tc.open && (rows[0].ExitCode == nil || *rows[0].ExitCode != 2) {
				t.Fatalf("record %+v, want exit 2", rows[0])
			}
		})
	}
}

// commandsFixture is the idle fixture with execution records: one sandbox,
// --idle-timeout 300, whose only command lost its client.
func commandsFixture(t *testing.T) (*idleFixture, *fakeExecutions) {
	t.Helper()
	f := newIdleFixture(t)
	f.os.add("os-1", "Running", f.now.Add(-time.Hour), "300", nil)
	execs := &fakeExecutions{rows: []store.SandboxExecution{{
		ID: "exe-1", WorkspaceID: "tea-a", SandboxID: "os-1", Type: ExecutionTypeRuns,
		Operation: ConnectOperationStream, Command: "sleep 480", StartedAt: f.now.Add(-(executionStaleAfter + 5*time.Minute)),
	}}}
	f.svc.Executions = execs
	return f, execs
}

func (f *idleFixture) answerProbe(out string, code int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.probeOut, f.probeExit = out, code
}

func (f *idleFixture) probes() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.probeAsked)
}

// The m381 DoD on the sweeper: a command whose client left keeps the sandbox
// running for as long as it runs, and the idle window then runs from its end.
func TestADisconnectedCommandKeepsItsSandboxAwakeUntilItEnds(t *testing.T) {
	f, execs := commandsFixture(t)
	f.answerProbe("running exe-1\n", 0)
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("suspended %d sandboxes with a command running", n)
	}
	if got := f.probes(); len(got) != 1 || !slices.Equal(got[0], []string{"exe-1"}) {
		t.Fatalf("probes = %v, want one about exe-1", got)
	}
	if f.activity.claimed("os-1") {
		t.Fatal("the claim outlived the decision to keep the sandbox up")
	}
	if rows := execs.snapshot(); rows[0].StoppedAt != nil || !execs.seen["exe-1"].Equal(f.now) {
		t.Fatalf("record = %+v seen %v, want open and refreshed now", rows[0], execs.seen["exe-1"])
	}

	// It ends 2 minutes before the next look: the sandbox stays up for the
	// rest of its window, and the record closes at the command's own exit.
	f.now = f.now.Add(6 * time.Minute)
	ended := f.now.Add(-2 * time.Minute)
	f.answerProbe(fmt.Sprintf("exited exe-1 0 %d\n", ended.Unix()), 0)
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("suspended %d sandboxes 2 minutes after their command ended", n)
	}
	rows := execs.snapshot()
	if rows[0].StoppedAt == nil || !rows[0].StoppedAt.Equal(ended) || rows[0].ExitCode == nil || *rows[0].ExitCode != 0 {
		t.Fatalf("record = %+v, want stopped at %v with exit 0", rows[0], ended)
	}

	// Five minutes after the command's end the sandbox is idle, and with no
	// open record nothing is probed.
	f.now = ended.Add(5*time.Minute + time.Second)
	if n := f.sweeper.Sweep(context.Background()); n != 1 {
		t.Fatalf("suspended %d sandboxes past the window after the command, want 1", n)
	}
	if got := len(f.probes()); got != 2 {
		t.Fatalf("probed %d times, want no probe once the record closed", got)
	}
}

// When the registry cannot be read, the sandbox stays up until the next sweep.
func TestAnUnreadableRegistryKeepsTheSandboxUp(t *testing.T) {
	f, _ := commandsFixture(t)
	f.answerProbe("", 1)
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("suspended %d sandboxes on an unreadable registry", n)
	}
	if f.activity.claimed("os-1") {
		t.Fatal("the claim was left behind")
	}
}

// A sandbox whose commands all reported their exit pays for no probe.
func TestASandboxWithNoOpenCommandIsNotProbed(t *testing.T) {
	f, execs := commandsFixture(t)
	execs.rows[0].StoppedAt = &f.now
	if n := f.sweeper.Sweep(context.Background()); n != 1 || len(f.probes()) != 0 {
		t.Fatalf("suspended %d with %d probes, want 1 and none", n, len(f.probes()))
	}
}

// A history read asks the registry about a record its stream stopped
// refreshing: a running command stays open, an ended one closes at its own
// exit with its exit code, and an unreadable registry ends nothing.
func TestAHistoryReadAsksTheRegistryAboutStaleRecords(t *testing.T) {
	f, _ := commandsFixture(t)
	f.now = f.now.Add(executionStaleAfter)
	read := func() Execution {
		t.Helper()
		got, err := f.svc.GetExecution(callerCtx(), "os-1", "exe-1")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	f.answerProbe("running exe-1\n", 0)
	if got := read(); got.StoppedAt != nil {
		t.Fatalf("running command read %+v, want open", got)
	}
	f.now = f.now.Add(executionStaleAfter + time.Minute)
	f.answerProbe("", 1)
	if got := read(); got.StoppedAt != nil {
		t.Fatalf("an unreadable registry ended %+v", got)
	}
	ended := f.now.Add(-time.Minute)
	f.answerProbe(fmt.Sprintf("exited exe-1 3 %d\n", ended.Unix()), 0)
	if got := read(); got.StoppedAt == nil || !got.StoppedAt.Equal(ended) || got.ExitCode == nil || *got.ExitCode != 3 {
		t.Fatalf("ended command read %+v, want stopped at %v with exit 3", got, ended)
	}
	if last := f.activity.lastActivity("os-1"); !last.Equal(ended) {
		t.Errorf("activity = %v, want the command's end %v", last, ended)
	}
}

// The drawer's Events read asks the registry about a command whose stream
// ended before its exit, as the history read does (w1/228): it reads in
// progress while it runs, then succeeded at the end it logged, with its exit
// code, rather than running until its sandbox ends and an error after. The
// registry is asked once the stream has missed two heartbeats, well before
// the record could close as abandoned.
func TestTheEventsReadAsksTheRegistryAboutACommandWhoseStreamEndedBeforeItsExit(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-1", "Running", f.now.Add(-time.Hour), "300", nil)
	execs := &fakeExecutions{}
	f.svc.Executions = execs
	f.clientGone = true
	rr := httptest.NewRecorder()
	if err := f.svc.StreamExec(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "for i in $(seq 1 25); do echo $i; sleep 1; done"}, rr, rr.Flush); err != nil {
		t.Fatal(err)
	}
	rows := execs.snapshot()
	if len(rows) != 1 || rows[0].StoppedAt != nil {
		t.Fatalf("records = %+v, want one its stream left open", rows)
	}
	id := rows[0].ID
	event := func() Event {
		t.Helper()
		page, err := f.svc.ListEvents(callerCtx(), "os-1", nil, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(page.Events, func(e Event) bool { return e.ID == id })
		if i < 0 {
			t.Fatalf("events %+v, want %s among them", page.Events, id)
		}
		return page.Events[i]
	}
	if got := event(); got.Outcome != OutcomeInProgress || len(f.probes()) != 0 {
		t.Fatalf("right after its stream ended the command reads %+v after %d probes, want in progress and none", got, len(f.probes()))
	}
	f.now = f.now.Add(executionProbeAfter + time.Second)
	f.answerProbe("running "+id+"\n", 0)
	if got := event(); got.Outcome != OutcomeInProgress || got.Execution.StoppedAt != nil {
		t.Fatalf("a running command reads %+v %+v, want in progress", got, got.Execution)
	}
	ended := rows[0].StartedAt.Add(26 * time.Second)
	f.now = f.now.Add(executionProbeAfter + time.Second)
	f.answerProbe(fmt.Sprintf("exited %s 0 %d\n", id, ended.Unix()), 0)
	got := event()
	if got.Outcome != OutcomeSuccess || got.Execution.StoppedAt == nil || !got.Execution.StoppedAt.Equal(ended) || got.Execution.ExitCode == nil || *got.Execution.ExitCode != 0 {
		t.Fatalf("an ended command reads %+v %+v, want succeeded at %v with exit 0", got, got.Execution, ended)
	}
	if probes := f.probes(); len(probes) != 2 || !slices.Equal(probes[1], []string{id}) {
		t.Fatalf("probes = %v, want one about %s per read after two missed heartbeats", probes, id)
	}
}

// The drawer's Events panel asks pages of 50, 100 or 150 events, as Render's
// does while reading ahead (w8-routine/514): a page holds as many as it asks
// for, up to 150, and 50 when it names none.
func TestAnEventsPageHoldsAsManyAsItAsksUpTo150(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-1", "Running", f.now.Add(-time.Hour), "300", nil)
	zero := 0
	var rows []store.SandboxExecution
	for i := range 200 {
		started := f.now.Add(-time.Duration(200-i) * time.Second)
		rows = append(rows, store.SandboxExecution{
			ID: fmt.Sprintf("exe-%03d", i), WorkspaceID: "tea-a", SandboxID: "os-1", Type: ExecutionTypeRuns,
			Operation: ConnectOperationStream, Command: "true", StartedAt: started, StoppedAt: &started, ExitCode: &zero,
		})
	}
	f.svc.Executions = &fakeExecutions{rows: rows}
	for _, c := range []struct{ limit, want int }{{0, 50}, {100, 100}, {150, 150}, {151, 150}, {1000, 150}} {
		page, err := f.svc.ListEvents(callerCtx(), "os-1", nil, "", c.limit)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Events) != c.want || !page.HasMore {
			t.Errorf("a page of %d holds %d events (more %v), want %d and more", c.limit, len(page.Events), page.HasMore, c.want)
		}
	}
}

// A suspended sandbox's registry is not asked: its commands died with the
// pause, so their records end at their last refresh, as before.
func TestASuspendedSandboxsStaleRecordsEndAtTheirLastRefresh(t *testing.T) {
	f, _ := commandsFixture(t)
	f.os.set("os-1", func(b *fakeBox) { b.state = "Paused" })
	f.now = f.now.Add(executionStaleAfter)
	got, err := f.svc.GetExecution(callerCtx(), "os-1", "exe-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.StoppedAt == nil || got.ExitCode != nil || len(f.probes()) != 0 {
		t.Fatalf("record %+v after %d probes, want stopped without an exit and no probe", got, len(f.probes()))
	}
}

// ownStartTime is this test process's /proc start time, as the wrapper
// records its own.
func ownStartTime(t *testing.T) string {
	t.Helper()
	stat, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		t.Skip("no /proc on this host")
	}
	fields := strings.Fields(string(stat[bytes.LastIndex(stat, []byte(") "))+2:]))
	return fields[19]
}

// Between the command's exit and the wrapper logging it, the command reads as
// running because its wrapper is: never as unknown, which would end its
// record with no exit code. Once both are gone, an unlogged command is
// unknown.
func TestACommandWhoseWrapperIsStillLoggingItIsRunning(t *testing.T) {
	needProc(t)
	dir := t.TempDir()
	self := strconv.Itoa(os.Getpid()) + " " + ownStartTime(t)
	for id, entry := range map[string]string{
		"exe-ending": "999999999 1 " + self + "\n",
		"exe-killed": "999999999 1 999999998 1\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, id+".run"), []byte(entry), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := probeRegistry(t, dir, "exe-ending", "exe-killed"); got != "running exe-ending\n" {
		t.Fatalf("probe = %q, want only the command whose wrapper is alive", got)
	}
}

// The probe runs under the workspace's own subject, never the Completer's
// or the caller's: one tenant's probes cannot take another's gateway slots.
func TestTheProbeRunsUnderTheWorkspacesProbeSubject(t *testing.T) {
	f, _ := commandsFixture(t)
	f.answerProbe("running exe-1\n", 0)
	f.sweeper.Sweep(context.Background())
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.probeSubject != sandboxexec.ProbeSubjectPrefix+"tea-a" {
		t.Fatalf("probe subject = %q", f.probeSubject)
	}
}

// A record the registry does not know (its wrapper was killed, or it predates
// the registry) ends at its last refresh, and the sandbox then suspends.
func TestARecordTheRegistryDoesNotKnowEndsAndTheSandboxSuspends(t *testing.T) {
	f, execs := commandsFixture(t)
	f.answerProbe("", 0)
	if n := f.sweeper.Sweep(context.Background()); n != 1 {
		t.Fatalf("suspended %d, want the sandbox with only an unknown record", n)
	}
	if rows := execs.snapshot(); rows[0].StoppedAt == nil || !rows[0].StoppedAt.Equal(rows[0].StartedAt) || rows[0].ExitCode != nil {
		t.Fatalf("record = %+v, want stopped at its last refresh with no exit code", rows[0])
	}
}

// The tenant can write the exit log: an end in the future is held to the
// present, so it cannot pin the sandbox awake or report a stop to come.
func TestAnExitInTheFutureIsHeldToThePresent(t *testing.T) {
	f, execs := commandsFixture(t)
	f.answerProbe(fmt.Sprintf("exited exe-1 0 %d\n", f.now.Add(240*time.Hour).Unix()), 0)
	f.sweeper.Sweep(context.Background())
	if rows := execs.snapshot(); rows[0].StoppedAt == nil || !rows[0].StoppedAt.Equal(f.now) {
		t.Fatalf("record = %+v, want stopped now", rows[0])
	}
	if last := f.activity.lastActivity("os-1"); !last.Equal(f.now) {
		t.Fatalf("activity = %v, want now", last)
	}
}

// An unreadable registry keeps the sandbox up for another window, with its
// activity touched so the next probe waits that window, but only for
// probeFailureGrace after the record was last known.
func TestAnUnreadableRegistryKeepsTheSandboxUpOnlyForAWhile(t *testing.T) {
	f, execs := commandsFixture(t)
	f.answerProbe("", 1)
	if n := f.sweeper.Sweep(context.Background()); n != 0 || !f.activity.lastActivity("os-1").Equal(f.now) {
		t.Fatalf("suspended %d, activity %v: want kept up and touched now", n, f.activity.lastActivity("os-1"))
	}
	f.now = execs.snapshot()[0].StartedAt.Add(probeFailureGrace + time.Minute)
	if n := f.sweeper.Sweep(context.Background()); n != 1 {
		t.Fatalf("suspended %d past the grace, want 1", n)
	}
}
