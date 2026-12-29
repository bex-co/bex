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
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/sandboxtest"
)

// A client knows its execution's id before the command is registered in the
// sandbox: the gateway has taken the command, and its wrapper has yet to
// start (w3-routine/309). These tests run the real scripts as real processes
// behind the real gateway.

// processBox is the sandbox behind the gateway's pods/exec seam: it runs each
// exec as the container runtime does, in a session of its own, under this
// host's /bin/sh and /proc. A caller's command starts only once one of
// bex-api's stops or signals has been looking for it for a moment.
type processBox struct {
	registry string
	env      []string
	looked   chan struct{}
	look     sync.Once
	running  atomic.Int32
}

func (b *processBox) Execute(_ context.Context, _ apps.SSHInstanceTarget, argv []string, _ bool, _ remotecommand.TerminalSizeQueue, _ io.Reader, stdout, stderr io.Writer) (int, error) {
	b.running.Add(1)
	defer b.running.Add(-1)
	switch argv[2] {
	case execDispatch:
		<-b.looked
	case commandStop, commandSignal:
		time.AfterFunc(300*time.Millisecond, b.release)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env, cmd.Stdout, cmd.Stderr = b.env, stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	_ = cmd.Run()
	return cmd.ProcessState.ExitCode(), nil
}

// release lets the caller's command start.
func (b *processBox) release() { b.look.Do(func() { close(b.looked) }) }

// end kills what a failed test left running and waits for every exec.
func (b *processBox) end() {
	b.release()
	for ; b.running.Load() > 0; time.Sleep(20 * time.Millisecond) {
		entries, _ := filepath.Glob(filepath.Join(b.registry, "*.run"))
		for _, entry := range entries {
			line, _ := os.ReadFile(entry)
			pid, _, _ := strings.Cut(string(line), " ")
			if n, err := strconv.Atoi(pid); err == nil {
				_ = syscall.Kill(n, syscall.SIGKILL)
			}
		}
	}
}

// newProcessFixture is the session fixture over a processBox whose sandbox
// has run no command yet, so not even the registry's directory exists.
func newProcessFixture(t *testing.T) (*sessionFixture, *processBox) {
	t.Helper()
	copyingTo(t)
	prev := commandRegistry
	commandRegistry = filepath.Join(t.TempDir(), "bex-exec")
	box := &processBox{
		registry: commandRegistry, looked: make(chan struct{}),
		env: []string{"HOME=" + t.TempDir(), "PATH=" + pathWithBash(t) + ":/usr/bin:/bin"},
	}
	t.Cleanup(func() { box.end(); commandRegistry = prev })
	return sessionFixtureOver(t, box), box
}

// startRun starts run's command as its client does and returns once the
// client may stop it: a session's `started` frame, a stream's response. The
// function it returns reads the client's side to its end: the exit code.
func (f *sessionFixture) startRun(t *testing.T, operation string, run mintedRun, command string) (exitCode func() string) {
	t.Helper()
	if operation == ConnectOperationSession {
		conn := f.open(t, run)
		started(t, conn, command)
		return func() string { return strconv.Itoa(*exitOf(t, conn).ExitCode) }
	}
	resp := f.redeem(t, run, command)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("redeem = %d", resp.StatusCode)
	}
	return func() string {
		body, _ := io.ReadAll(resp.Body)
		_, exit, _ := strings.Cut(string(body), `"exit_code":`)
		return exit[:max(0, strings.IndexAny(exit, ",}"))]
	}
}

// redeem redeems a stream's token and returns the open response.
func (f *sessionFixture) redeem(t *testing.T, run mintedRun, command string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(run.Method, run.URI, strings.NewReader(fmt.Sprintf(`{"command":%q}`, command)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+run.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

// A stop sent once the client knows its command started, and before the
// command is registered, waits for it and ends it: the command dies of
// SIGTERM, its client reads the exit, and its record keeps it.
func TestAStopSentBeforeTheCommandIsRegisteredEndsIt(t *testing.T) {
	onBothPaths(t, testAStopSentBeforeTheCommandIsRegisteredEndsIt)
}
func testAStopSentBeforeTheCommandIsRegisteredEndsIt(t *testing.T) {
	_, err := os.Stat(execHelper)
	helper := err == nil
	for _, operation := range []string{ConnectOperationSession, ConnectOperationStream} {
		t.Run(operation, func(t *testing.T) {
			f, box := newProcessFixture(t)
			run := f.mint(t, "os-1", operation, "sleep 60")
			exitCode := f.startRun(t, operation, run, "sleep 60")
			if err := f.svc.StopExecution(callerCtx(), "os-1", run.ExecutionID); err != nil {
				t.Fatal(err)
			}
			want := 143
			if operation == ConnectOperationSession && helper {
				want = -1 // a session's helper logs the signal, and its record reads as Render's exit frame
			}
			if r := f.record(t, run.ExecutionID); r.StoppedAt == nil || r.ExitCode == nil || *r.ExitCode != want {
				t.Fatalf("record = %+v, want stopped with exit code %d", r, want)
			}
			if exits, _ := os.ReadFile(filepath.Join(box.registry, "exits")); !strings.HasPrefix(string(exits), run.ExecutionID+" 143 ") {
				t.Fatalf("the registry's exits = %q, want the command ended with 143", exits)
			}
			if got := exitCode(); got != strconv.Itoa(want) {
				t.Fatalf("the client read exit code %q, want %d", got, want)
			}
		})
	}
}

// A session's signal waits for the command's registration too, in a sandbox
// that has run no command yet as in any other.
func TestASignalReachesASandboxsFirstCommand(t *testing.T) {
	onBothPaths(t, testASignalReachesASandboxsFirstCommand)
}
func testASignalReachesASandboxsFirstCommand(t *testing.T) {
	f, _ := newProcessFixture(t)
	conn := f.open(t, f.mint(t, "os-1", ConnectOperationSession, "sleep 60"))
	started(t, conn, "sleep 60")
	sendJSON(t, conn, `{"type":"signal","signal":"SIGTERM"}`)
	if exit := exitOf(t, conn); *exit.ExitCode != -1 || exit.Signal != "SIGTERM" {
		t.Fatalf("exit = %d %q, want -1 SIGTERM", *exit.ExitCode, exit.Signal)
	}
}

// Both wait in an image with only Render's six utilities too, which has
// neither sleep nor date to wait with (w3-routine/m765).
func TestAStopAndASignalWaitWithOnlyRendersUtilities(t *testing.T) {
	onBothPaths(t, testAStopAndASignalWaitWithOnlyRendersUtilities)
}
func testAStopAndASignalWaitWithOnlyRendersUtilities(t *testing.T) {
	needProc(t)
	useStartDirRecord(t, nil)
	path := sandboxtest.MinimalPath(t)
	for name, tc := range map[string]struct {
		script string
		args   []string
		want   string
	}{
		"stop":   {commandStop, []string{"1", "20"}, "exited exe-u1 143"},
		"signal": {commandSignal, []string{"TERM", "20"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir, pipe := filepath.Join(t.TempDir(), "registry"), filepath.Join(t.TempDir(), "pipe")
			if err := syscall.Mkfifo(pipe, 0o600); err != nil {
				t.Fatal(err)
			}
			// The command forks nothing: without setsid the shell wrapper's
			// signals go by a list of processes, which can miss a child forked
			// meanwhile (groupFuncs).
			cmd, _, _ := minimalCommand(t, path, filepath.Join(dir, "exe-u1"), `read -r _ <>`+pipe)
			wrapper, ended := make(chan int, 1), make(chan error, 1)
			go func() {
				time.Sleep(300 * time.Millisecond)
				if err := cmd.Start(); err != nil {
					ended <- err
					return
				}
				wrapper <- cmd.Process.Pid
				ended <- cmd.Wait()
			}()
			got := onMinimalPath(t, path, 30*time.Second, tc.script, slices.Concat([]string{dir}, tc.args, []string{"exe-u1"})...)
			if !strings.HasPrefix(got, tc.want) || (tc.want == "" && got != "") {
				t.Errorf("the script printed %q, want %q", got, tc.want)
			}
			select {
			case err := <-ended:
				if code := commandExitCode(t, err); code != 143 {
					t.Fatalf("exit %d, want 143", code)
				}
			case <-time.After(10 * time.Second):
				if entry, _ := os.ReadFile(filepath.Join(dir, "exe-u1.run")); len(entry) > 0 {
					killLater(t, strings.Fields(string(entry))[0])
				}
				_ = syscall.Kill(-<-wrapper, syscall.SIGKILL)
				t.Fatal("the command still runs: nothing waited for it to be registered")
			}
		})
	}
}

// A stop that would wait for its command reads the end of one that is
// already over, or that comes and goes while it waits (or that it catches),
// and does not wait on.
func TestAStopDoesNotWaitForACommandThatEnded(t *testing.T) {
	onBothPaths(t, testAStopDoesNotWaitForACommandThatEnded)
}
func testAStopDoesNotWaitForACommandThatEnded(t *testing.T) {
	needProc(t)
	useStartDirRecord(t, nil)
	for _, path := range []string{"/usr/bin:/bin", pathWithout(t, "awk")} {
		for _, delay := range []time.Duration{0, 300 * time.Millisecond} {
			dir := filepath.Join(t.TempDir(), "registry")
			cmd, _, _ := registeredCommand(t, filepath.Join(dir, "exe-u2"), "exit 3")
			ran := make(chan error, 1)
			run := func() { time.Sleep(delay); ran <- cmd.Run() }
			if delay == 0 {
				run()
			} else {
				go run()
			}
			asked := time.Now()
			got := onMinimalPath(t, path, time.Minute, commandStop, dir, "1", "40", "exe-u2")
			took := time.Since(asked)
			code := commandExitCode(t, <-ran)
			if code != 3 && (delay == 0 || code != 143) {
				t.Errorf("command run after %s: exit %d, want 3", delay, code)
			}
			if !strings.HasPrefix(got, fmt.Sprintf("exited exe-u2 %d ", code)) {
				t.Errorf("command run after %s: stop = %q, want its exit %d", delay, got, code)
			}
			if took > 20*time.Second {
				t.Errorf("command run after %s: the stop took %s of its 40 s wait for a command that had ended", delay, took)
			}
		}
	}
}

// Only a command that may be about to start is waited for. A run whose token
// nobody redeemed has none: its record closes and the sandbox is not asked.
// One whose stream was last seen long ago has none any more.
func TestAStopWaitsOnlyForACommandThatMayBeStarting(t *testing.T) {
	for name, tc := range map[string]struct {
		seen time.Duration // before now; negative for never
		want [][]string    // the stop script's grace, wait and execution
	}{
		"never redeemed":          {-1, nil},
		"handed over just now":    {0, [][]string{{"5", "5", "exe-1"}}},
		"stream up":               {executionHeartbeat, [][]string{{"5", "5", "exe-1"}}},
		"stream gone for a while": {executionHeartbeat + time.Second, [][]string{{"5", "0", "exe-1"}}},
	} {
		t.Run(name, func(t *testing.T) {
			f, execs := commandsFixture(t)
			at := f.now.Add(-tc.seen)
			execs.rows[0].StartedAt, execs.rows[0].SeenAt = f.now.Add(-time.Minute), &at
			if tc.seen < 0 {
				execs.rows[0].SeenAt = nil
			}
			if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
				t.Fatal(err)
			}
			if got := f.stops(); fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("stops = %v, want %v", got, tc.want)
			}
			if r := execs.snapshot()[0]; r.StoppedAt == nil || r.ExitCode != nil {
				t.Errorf("record = %+v, want stopped with no exit code", r)
			}
		})
	}
}

// startingExecutions is a store whose record a start refreshes just before a
// stop closes it.
type startingExecutions struct{ *fakeExecutions }

func (s startingExecutions) StopSandboxExecution(ctx context.Context, ws, id string, at time.Time, exit *int) error {
	_ = s.TouchSandboxExecution(ctx, ws, id, at)
	return s.fakeExecutions.StopSandboxExecution(ctx, ws, id, at, exit)
}

// A stop that finds the token unredeemed, while the redeem is handing the
// command over, still stops the command.
func TestAStopThatMeetsTheRedeemStopsTheCommand(t *testing.T) {
	f, execs := commandsFixture(t)
	execs.rows[0].SeenAt = nil
	f.svc.Executions = startingExecutions{execs}
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
		t.Fatal(err)
	}
	if got := f.stops(); len(got) != 1 || !slices.Equal(got[0], []string{"5", "5", "exe-1"}) {
		t.Fatalf("stops = %v, want one that waits for the command", got)
	}
}

// A direct exec's record opens once the gateway has its command, so a stop of
// it waits for the command from the record's first moment.
func TestADirectExecsRecordOpensSeen(t *testing.T) {
	f, execs := commandsFixture(t)
	execs.rows = nil
	target := execTarget{workspace: "tea-a", sandboxID: "os-1", executionID: "exe-2", registered: true}
	f.svc.openExecution(callerCtx(), ExecRequest{Command: "sleep 60"}, target, ConnectOperationStream)
	if len(execs.rows) != 1 || execs.rows[0].ID != "exe-2" || execs.rows[0].SeenAt == nil || !execs.rows[0].SeenAt.Equal(f.now) {
		t.Fatalf("records = %+v, want exe-2 seen now", execs.rows)
	}
}

// A start refused because a stop closed its record while the gateway was
// being dialled leaves nothing running: the gateway has the command by then,
// and runs it whoever reads it.
func TestAStartRefusedAfterItsDialEndsTheCommand(t *testing.T) {
	onBothPaths(t, testAStartRefusedAfterItsDialEndsTheCommand)
}
func testAStartRefusedAfterItsDialEndsTheCommand(t *testing.T) {
	f, box := newProcessFixture(t)
	run := f.mint(t, "os-1", ConnectOperationStream, "sleep 60")
	gate := &gateRoundTripper{base: f.svc.Exec.Client.Transport, started: make(chan struct{}), release: make(chan struct{})}
	f.svc.Exec.Client = &http.Client{Transport: gate}
	go func() {
		<-gate.started
		if f.record(t, run.ExecutionID).SeenAt == nil {
			t.Error("the dial left before the record said the command was on its way: a stop would not wait for it")
		}
		// The stop looked for the command for as long as it waits, and gave up.
		f.svc.stopExecution(context.Background(), "tea-a", run.ExecutionID, nil)
		close(gate.release)
	}()
	resp := f.redeem(t, run, "sleep 60")
	if body, _ := io.ReadAll(resp.Body); resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), CodeSandboxExecutionStopped) {
		t.Fatalf("redeem = %d %s, want 409 %s", resp.StatusCode, body, CodeSandboxExecutionStopped)
	}
	if exits, _ := os.ReadFile(filepath.Join(box.registry, "exits")); !strings.HasPrefix(string(exits), run.ExecutionID+" 143 ") {
		t.Fatalf("the registry's exits = %q, want the command ended with 143", exits)
	}
	if r := f.record(t, run.ExecutionID); r.StoppedAt == nil || r.ExitCode != nil {
		t.Fatalf("record = %+v, want the stop's end standing", r)
	}
}
