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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Render's stop-sandbox-execution (w3/m749). The first half runs the stop
// script against real processes under this host's /bin/sh and /proc, as
// pods/exec runs it in the sandbox; the second drives the verb and its three
// adapters against a gateway that answers for the script.

// sessionCommand is registeredCommand started as the container runtime
// starts an exec: in a session of its own, so the wrapper leads the process
// group its command runs in.
func sessionCommand(t *testing.T, registry, command string) *exec.Cmd {
	t.Helper()
	cmd, _, _ := registeredCommand(t, registry, command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

// stopRegistry runs the stop script for one execution with a grace in
// seconds and returns its report.
func stopRegistry(t *testing.T, dir string, grace int, id string) string {
	t.Helper()
	out, err := exec.Command("/bin/sh", "-c", commandStop, "bex-stop", dir, strconv.Itoa(grace), "0", id).Output()
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	return string(out)
}

// processRuns reports whether pid is a live process: present and not a
// zombie its parent has yet to reap.
func processRuns(pid string) bool {
	stat, err := os.ReadFile("/proc/" + pid + "/stat")
	if err != nil {
		return false
	}
	fields := strings.Fields(string(stat[bytes.LastIndex(stat, []byte(") "))+2:]))
	return len(fields) > 0 && fields[0] != "Z" && fields[0] != "X"
}

// waitGone fails unless every pid ends within a few seconds.
func waitGone(t *testing.T, what string, pids ...string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if !slices.ContainsFunc(pids, processRuns) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: a process of %v still runs", what, pids)
		}
	}
}

// waitForPIDs returns the n process ids a command wrote to path, one a line.
func waitForPIDs(t *testing.T, path string, n int) []string {
	t.Helper()
	var pids []string
	for deadline := time.Now().Add(5 * time.Second); len(pids) < n && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		b, _ := os.ReadFile(path)
		pids = strings.Fields(string(b))
	}
	if len(pids) != n {
		t.Fatalf("the command's children never started: %v", pids)
	}
	return pids
}

func killLater(t *testing.T, pid string) {
	t.Helper()
	t.Cleanup(func() {
		if n, err := strconv.Atoi(pid); err == nil {
			_ = syscall.Kill(n, syscall.SIGKILL)
		}
	})
}

// A stop ends the command and every process it started, the wrapper logs the
// status the command reported, and the stop reports it as the probe would.
func TestStopEndsTheCommandAndEveryProcessItStarted(t *testing.T) {
	onBothPaths(t, testStopEndsTheCommandAndEveryProcessItStarted)
}
func testStopEndsTheCommandAndEveryProcessItStarted(t *testing.T) {
	copyingTo(t)
	dir := t.TempDir()
	pids := filepath.Join(dir, "pids")
	cmd := sessionCommand(t, filepath.Join(dir, "exe-1"), `sleep 300 & echo $! >> `+pids+`; sleep 300 & echo $! >> `+pids+`; wait`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitForContent(t, filepath.Join(dir, "exe-1.run"))
	children := waitForPIDs(t, pids, 2)
	before := time.Now().Unix()
	got := stopRegistry(t, dir, 5, "exe-1")
	var at int64
	if _, err := fmt.Sscanf(got, "exited exe-1 143 %d\n", &at); err != nil || at < before || at > time.Now().Unix() {
		t.Fatalf("stop = %q, want exe-1 exited 143 (SIGTERM) now", got)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 143 {
		t.Fatalf("the wrapper exited %d, want the command's 143", code)
	}
	waitGone(t, "after the stop", children...)
	if _, err := os.Stat(filepath.Join(dir, "exe-1.run")); !os.IsNotExist(err) {
		t.Errorf("the stopped command is still registered as running: %v", err)
	}
}

// A command that handles SIGTERM ends on its own terms: it is signalled once
// and the record reads the status it chose.
func TestStopLetsACommandHandleSIGTERMOnce(t *testing.T) {
	onBothPaths(t, testStopLetsACommandHandleSIGTERMOnce)
}
func testStopLetsACommandHandleSIGTERMOnce(t *testing.T) {
	copyingTo(t)
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	cmd := sessionCommand(t, filepath.Join(dir, "exe-2"), `n=0; trap 'n=$((n+1)); echo $n > `+count+`; sleep 0.5; exit 7' TERM; echo ready > `+count+`; while :; do sleep 0.05; done`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitForContent(t, count)
	if got := stopRegistry(t, dir, 5, "exe-2"); !strings.HasPrefix(got, "exited exe-2 7 ") {
		t.Fatalf("stop = %q, want the command's own exit 7", got)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 7 {
		t.Fatalf("the wrapper exited %d, want 7", code)
	}
	if b, _ := os.ReadFile(count); strings.TrimSpace(string(b)) != "1" {
		t.Fatalf("the command saw SIGTERM %q times, want once", strings.TrimSpace(string(b)))
	}
}

// A command that ignores SIGTERM gets SIGKILL once the grace has passed.
func TestStopKillsACommandThatIgnoresSIGTERM(t *testing.T) {
	onBothPaths(t, testStopKillsACommandThatIgnoresSIGTERM)
}
func testStopKillsACommandThatIgnoresSIGTERM(t *testing.T) {
	copyingTo(t)
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	cmd := sessionCommand(t, filepath.Join(dir, "exe-3"), `trap '' TERM; echo ready > `+ready+`; while :; do sleep 0.05; done`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitForContent(t, ready)
	started := time.Now()
	if got := stopRegistry(t, dir, 1, "exe-3"); !strings.HasPrefix(got, "exited exe-3 137 ") {
		t.Fatalf("stop = %q, want exe-3 exited 137 (SIGKILL)", got)
	}
	if waited := time.Since(started); waited < time.Second {
		t.Fatalf("SIGKILL came after %s, before the 1 s grace", waited)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 137 {
		t.Fatalf("the wrapper exited %d, want 137", code)
	}
}

// A finished command is reported and nothing is signalled: a process it left
// in the background is not the command (it keeps nothing awake either), and
// an execution the registry never held reports nothing.
func TestStopOfAFinishedCommandSignalsNothing(t *testing.T) {
	onBothPaths(t, testStopOfAFinishedCommandSignalsNothing)
}
func testStopOfAFinishedCommandSignalsNothing(t *testing.T) {
	copyingTo(t)
	dir := t.TempDir()
	left := filepath.Join(dir, "left")
	cmd := sessionCommand(t, filepath.Join(dir, "exe-4"), `sleep 300 >/dev/null 2>&1 & echo $! > `+left+`; exit 3`)
	if code := commandExitCode(t, cmd.Run()); code != 3 {
		t.Fatalf("exit %d, want 3", code)
	}
	pid := strings.TrimSpace(waitForContent(t, left))
	killLater(t, pid)
	if got := stopRegistry(t, dir, 1, "exe-4"); !strings.HasPrefix(got, "exited exe-4 3 ") {
		t.Fatalf("stop = %q, want the logged exit 3", got)
	}
	if !processRuns(pid) {
		t.Fatal("the stop signalled a process the finished command left behind")
	}
	if got := stopRegistry(t, dir, 1, "exe-unknown"); got != "" {
		t.Fatalf("stop of an unknown execution = %q, want nothing", got)
	}
}

// One command's stop reaches no other command's processes.
func TestStopLeavesOtherCommandsRunning(t *testing.T) {
	onBothPaths(t, testStopLeavesOtherCommandsRunning)
}
func testStopLeavesOtherCommandsRunning(t *testing.T) {
	copyingTo(t)
	dir := t.TempDir()
	stopped := sessionCommand(t, filepath.Join(dir, "exe-5"), `sleep 300`)
	kept := sessionCommand(t, filepath.Join(dir, "exe-6"), `sleep 300`)
	for _, cmd := range []*exec.Cmd{stopped, kept} {
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		// exe-6 runs in a session of its own (w22/m790), so signalling the
		// wrapper's group alone leaves sleep 300 holding the pipe open for
		// 300 s inside kept.Wait(). Stop exe-6 through the registry first.
		_, _ = exec.Command("/bin/sh", "-c", commandStop, "bex-stop", dir, "0", "0", "exe-6").Output()
		_ = syscall.Kill(-kept.Process.Pid, syscall.SIGKILL)
		_ = kept.Wait()
	})
	waitForContent(t, filepath.Join(dir, "exe-5.run"))
	waitForContent(t, filepath.Join(dir, "exe-6.run"))
	if got := stopRegistry(t, dir, 5, "exe-5"); !strings.HasPrefix(got, "exited exe-5 143 ") {
		t.Fatalf("stop = %q", got)
	}
	_ = stopped.Wait()
	if got := probeRegistry(t, dir, "exe-5", "exe-6"); !strings.Contains(got, "running exe-6\n") || strings.Contains(got, "running exe-5") {
		t.Fatalf("after stopping exe-5, probe = %q, want exe-6 still running", got)
	}
}

// The registry names a command only once it leads its own process group, even
// where setsid is slow to start. A stop reads the group and then signals its
// members, so one that read the wrapper's group just before the command left
// it would end the log's copiers and report the command as running.
func TestACommandIsRegisteredOnceItLeadsItsGroup(t *testing.T) {
	copyingTo(t)
	useExecHelper(t, filepath.Join(t.TempDir(), "bex-exec"))
	setsid, err := exec.LookPath("setsid")
	if err != nil {
		t.Fatal(err)
	}
	slow := t.TempDir()
	if err := os.WriteFile(filepath.Join(slow, "setsid"), []byte("#!/bin/sh\nsleep 0.5\nexec "+setsid+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cmd := sessionCommand(t, filepath.Join(dir, "exe-11"), `sleep 300`)
	cmd.Env[1] = "PATH=" + slow + ":" + strings.TrimPrefix(cmd.Env[1], "PATH=")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.Fields(waitForContent(t, filepath.Join(dir, "exe-11.run")))[0])
	if err != nil {
		t.Fatal(err)
	}
	killLater(t, strconv.Itoa(pid))
	if group, err := syscall.Getpgid(pid); err != nil || group != pid {
		t.Errorf("the registered command %d is in process group %d (%v), want its own", pid, group, err)
	}
	if got := stopRegistry(t, dir, 5, "exe-11"); !strings.HasPrefix(got, "exited exe-11 143 ") {
		t.Fatalf("stop = %q, want exe-11 exited 143", got)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 143 {
		t.Fatalf("the wrapper exited %d, want 143", code)
	}
}

// A command the wrapper could not give a session of its own (an image
// without setsid, or a wrapper from before w22/m790), in a process group bex
// did not start (a runtime that gives an exec no session of its own), is
// signalled alone: never the group, which here is this test's own.
func TestStopInASharedProcessGroupSignalsTheCommandAlone(t *testing.T) {
	needProc(t)
	useExecHelper(t, filepath.Join(t.TempDir(), "bex-exec"))
	dir := t.TempDir()
	child := filepath.Join(dir, "child")
	cmd, _, _ := registeredCommand(t, filepath.Join(dir, "exe-7"), `sleep 300 >/dev/null 2>&1 & echo $! > `+child+`; wait`)
	cmd.Env[1] = "PATH=" + pathWithBash(t) + ":" + pathWithout(t, "setsid")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitForContent(t, filepath.Join(dir, "exe-7.run"))
	pid := strings.TrimSpace(waitForContent(t, child))
	killLater(t, pid)
	if got := stopRegistry(t, dir, 5, "exe-7"); !strings.HasPrefix(got, "exited exe-7 143 ") {
		t.Fatalf("stop = %q, want exe-7 exited 143", got)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 143 {
		t.Fatalf("the wrapper exited %d, want 143", code)
	}
	if !processRuns(pid) {
		t.Fatal("the stop reached past the command in a group it does not own")
	}
}

// The wrapper gives the command a session of its own (w22/m790), so where
// the runtime shares one process group among execs, a stop ends the command
// and the children in its group and still never signals the runtime's group,
// here this test's own, where another exec's process runs.
func TestStopNeverSignalsAGroupTheRuntimeShares(t *testing.T) {
	onBothPaths(t, testStopNeverSignalsAGroupTheRuntimeShares)
}
func testStopNeverSignalsAGroupTheRuntimeShares(t *testing.T) {
	copyingTo(t)
	other := exec.Command("sleep", "300")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Process.Kill(); _ = other.Wait() })
	dir := t.TempDir()
	child := filepath.Join(dir, "child")
	cmd, _, _ := registeredCommand(t, filepath.Join(dir, "exe-10"), `sleep 300 >/dev/null 2>&1 & echo $! > `+child+`; wait`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitForContent(t, filepath.Join(dir, "exe-10.run"))
	pid := strings.TrimSpace(waitForContent(t, child))
	killLater(t, pid)
	if got := stopRegistry(t, dir, 5, "exe-10"); !strings.HasPrefix(got, "exited exe-10 143 ") {
		t.Fatalf("stop = %q, want exe-10 exited 143", got)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 143 {
		t.Fatalf("the wrapper exited %d, want 143", code)
	}
	waitGone(t, "the command's child", pid)
	if !processRuns(strconv.Itoa(other.Process.Pid)) {
		t.Fatal("the stop signalled the group the runtime shares")
	}
}

// A registry entry that names something other than process ids signals
// nothing: the tenant can write the registry.
func TestStopIgnoresARegistryEntryThatNamesNoProcess(t *testing.T) {
	needProc(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "exe-8.run"), []byte("-1 1 -1 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := stopRegistry(t, dir, 1, "exe-8"); got != "" {
		t.Fatalf("stop = %q, want nothing", got)
	}
}

func (f *idleFixture) answerStop(out string, code int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopOut, f.stopExit, f.stopRaw = out, code, ""
}

func (f *idleFixture) stops() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.stopAsked)
}

func codeOf(err error) string {
	var coded *core.CodedError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return ""
}

// The m749 DoD on the verb: a running command is stopped, its record ends at
// the exit the command logged with the status it reported, and the sandbox
// stays running and takes a new command.
func TestStopExecutionEndsARunningCommandAndLeavesTheSandboxRunning(t *testing.T) {
	f, execs := commandsFixture(t)
	ended := f.now.Add(-time.Second)
	f.answerStop(fmt.Sprintf("exited exe-1 143 %d\n", ended.Unix()), 0)
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
		t.Fatal(err)
	}
	if got := f.stops(); len(got) != 1 || !slices.Equal(got[0], []string{"5", "0", "exe-1"}) {
		t.Fatalf("stops = %v, want one of exe-1 with a 5 s grace and no wait for a command that started long ago", got)
	}
	rows := execs.snapshot()
	if rows[0].StoppedAt == nil || !rows[0].StoppedAt.Equal(ended) || rows[0].ExitCode == nil || *rows[0].ExitCode != 143 {
		t.Fatalf("record = %+v, want stopped at %v with exit 143", rows[0], ended)
	}
	if calls := f.os.lifecycleCalls(); len(calls) != 0 || f.os.state("os-1") != "Running" {
		t.Fatalf("the stop touched the sandbox: %v, state %s", calls, f.os.state("os-1"))
	}
	if last := f.activity.lastActivity("os-1"); !last.Equal(ended) {
		t.Errorf("activity = %v, want the command's end %v: the idle window runs from there", last, ended)
	}
	got, err := f.svc.GetExecution(callerCtx(), "os-1", "exe-1")
	if err != nil || got.StoppedAt == nil || got.ExitCode == nil || *got.ExitCode != 143 {
		t.Fatalf("read = %+v %v, want the execution ended with exit 143", got, err)
	}
	if res, err := f.svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "echo again"}); err != nil || res.ExitCode != 0 {
		t.Fatalf("a new command after the stop = %+v %v", res, err)
	}
}

// The stop runs as bex-api under the workspace's probe subject, which the
// gateway admits without asking who the caller is: the caller was authorized
// before anything was minted.
func TestStopRunsUnderTheWorkspacesProbeSubject(t *testing.T) {
	f, _ := commandsFixture(t)
	f.answerStop("", 0)
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopSubject != sandboxexec.ProbeSubjectPrefix+"tea-a" || !sandboxexec.PlatformSubject(f.stopSubject) {
		t.Fatalf("stop subject = %q", f.stopSubject)
	}
}

// Render: "This operation is idempotent when the command has already
// finished." Nothing is asked of the sandbox and nothing changes.
func TestStopExecutionOfAFinishedCommandChangesNothing(t *testing.T) {
	f, execs := commandsFixture(t)
	at, two := f.now.Add(-5*time.Minute), 2
	execs.rows[0].StoppedAt, execs.rows[0].ExitCode = &at, &two
	for range 2 {
		if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
			t.Fatal(err)
		}
	}
	rows := execs.snapshot()
	if len(f.stops()) != 0 || !rows[0].StoppedAt.Equal(at) || *rows[0].ExitCode != 2 {
		t.Fatalf("stops %v, record %+v: want nothing asked and nothing changed", f.stops(), rows[0])
	}
}

// Render: "File-transfer executions cannot be stopped with this endpoint."
func TestStopExecutionRefusesAFileTransfer(t *testing.T) {
	f, execs := commandsFixture(t)
	execs.rows = append(execs.rows, store.SandboxExecution{
		ID: "exe-file", WorkspaceID: "tea-a", SandboxID: "os-1", Type: ExecutionTypeFiles,
		Operation: "upload", Command: "/workspace/big.tar", StartedAt: f.now.Add(-time.Minute),
	})
	err := f.svc.StopExecution(callerCtx(), "os-1", "exe-file")
	if !errors.Is(err, core.ErrBadRequest) || codeOf(err) != CodeSandboxExecutionNotStoppable ||
		!strings.Contains(err.Error(), "File-transfer executions cannot be stopped with this endpoint.") {
		t.Fatalf("stop of a file transfer = %v, want 400 %s with Render's sentence", err, CodeSandboxExecutionNotStoppable)
	}
	if rows := execs.snapshot(); rows[1].StoppedAt != nil || len(f.stops()) != 0 {
		t.Fatalf("the refused transfer was touched: %+v, stops %v", rows[1], f.stops())
	}
}

// An execution the sandbox does not hold, a sandbox that does not exist and
// one in a workspace the caller is not in answer the reads' not-found.
func TestStopExecutionAnswersTheReadsNotFound(t *testing.T) {
	f, _ := commandsFixture(t)
	f.os.add("os-b", "Running", f.now.Add(-time.Hour), "300", map[string]string{metadataWorkspace: "tea-b", metadataOwner: "id-b"})
	for name, tc := range map[string]struct{ sandbox, execution, code string }{
		"unknown execution":          {"os-1", "exe-none", "SANDBOX_EXECUTION_NOT_FOUND"},
		"unknown sandbox":            {"os-none", "exe-1", "SANDBOX_NOT_FOUND"},
		"another workspace":          {"os-b", "exe-1", "SANDBOX_NOT_FOUND"},
		"another sandbox's own exec": {"os-b", "exe-b", "SANDBOX_NOT_FOUND"},
	} {
		err := f.svc.StopExecution(callerCtx(), tc.sandbox, tc.execution)
		if !errors.Is(err, core.ErrNotFound) || codeOf(err) != tc.code {
			t.Errorf("%s: stop = %v, want 404 %s", name, err, tc.code)
		}
	}
	if len(f.stops()) != 0 {
		t.Fatalf("a not-found stop reached the sandbox: %v", f.stops())
	}
}

// A sandbox that is suspending or suspended has no command to reach: bex
// keeps its files, not its processes. The record closes with no exit code
// and the stop neither asks the sandbox nor resumes it.
func TestStopExecutionNeverResumesASuspendedSandbox(t *testing.T) {
	for _, state := range []string{"Pausing", "Paused"} {
		t.Run(state, func(t *testing.T) {
			f, execs := commandsFixture(t)
			f.os.set("os-1", func(b *fakeBox) { b.state = state })
			if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
				t.Fatal(err)
			}
			rows := execs.snapshot()
			if rows[0].StoppedAt == nil || !rows[0].StoppedAt.Equal(f.now) || rows[0].ExitCode != nil {
				t.Fatalf("record = %+v, want stopped now with no exit code", rows[0])
			}
			if calls := f.os.lifecycleCalls(); len(calls) != 0 || len(f.stops()) != 0 || f.os.state("os-1") != state {
				t.Fatalf("lifecycle %v, stops %v, state %s: want the sandbox left %s", calls, f.stops(), f.os.state("os-1"), state)
			}
		})
	}
}

// Two stops of one command both succeed and the record ends once, with the
// first end written.
func TestTwoStopsRacingBothSucceed(t *testing.T) {
	f, execs := commandsFixture(t)
	ended := f.now.Add(-time.Second)
	f.answerStop(fmt.Sprintf("exited exe-1 143 %d\n", ended.Unix()), 0)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { errs[i] = f.svc.StopExecution(callerCtx(), "os-1", "exe-1") })
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("racing stops = %v", errs)
	}
	rows := execs.snapshot()
	if rows[0].StoppedAt == nil || !rows[0].StoppedAt.Equal(ended) || *rows[0].ExitCode != 143 {
		t.Fatalf("record = %+v, want one end at %v with exit 143", rows[0], ended)
	}
}

// What the registry answers decides the record: a command it does not know
// (never started, or it died with its wrapper) closes now with no exit code;
// one still alive after SIGKILL is a failure that leaves the record open;
// and a sandbox whose container ended under the stop took the command along.
func TestStopExecutionReadsTheRegistrysAnswer(t *testing.T) {
	t.Run("unknown to the registry", func(t *testing.T) {
		f, execs := commandsFixture(t)
		f.answerStop("", 0)
		if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
			t.Fatal(err)
		}
		if rows := execs.snapshot(); rows[0].StoppedAt == nil || !rows[0].StoppedAt.Equal(f.now) || rows[0].ExitCode != nil {
			t.Fatalf("record = %+v, want stopped now with no exit code", rows[0])
		}
	})
	t.Run("still running", func(t *testing.T) {
		f, execs := commandsFixture(t)
		f.answerStop("running exe-1\n", 0)
		err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1")
		if codeOf(err) != CodeSandboxUnreachable {
			t.Fatalf("stop = %v, want %s", err, CodeSandboxUnreachable)
		}
		if rows := execs.snapshot(); rows[0].StoppedAt != nil {
			t.Fatalf("a command that did not end reads ended: %+v", rows[0])
		}
	})
	t.Run("registry unreadable", func(t *testing.T) {
		f, execs := commandsFixture(t)
		f.answerStop("", 1)
		err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1")
		if codeOf(err) != CodeSandboxUnreachable || execs.snapshot()[0].StoppedAt != nil {
			t.Fatalf("stop = %v with record %+v, want %s and the record left open", err, execs.snapshot()[0], CodeSandboxUnreachable)
		}
	})
	t.Run("an exit in the future", func(t *testing.T) {
		f, execs := commandsFixture(t)
		f.answerStop(fmt.Sprintf("exited exe-1 0 %d\n", f.now.Add(time.Hour).Unix()), 0)
		if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
			t.Fatal(err)
		}
		if rows := execs.snapshot(); !rows[0].StoppedAt.Equal(f.now) {
			t.Fatalf("record = %+v, want the tenant-written time held to now", rows[0])
		}
	})
	t.Run("the sandbox ended under the stop", func(t *testing.T) {
		f, execs := commandsFixture(t)
		f.mu.Lock()
		f.stopRaw = "event: error\ndata: {\"status\":404,\"message\":\"sandbox is no longer running\",\"code\":\"" + sandboxexec.ErrorCodeTargetTerminated + "\"}\n\n"
		f.mu.Unlock()
		if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
			t.Fatal(err)
		}
		if rows := execs.snapshot(); rows[0].StoppedAt == nil || rows[0].ExitCode != nil {
			t.Fatalf("record = %+v, want stopped with no exit code", rows[0])
		}
	})
}

// An agent session's sandbox keeps no registry, so its commands cannot be
// found: the stop says so instead of answering for a command it left running.
func TestStopExecutionRefusesAnAgentSessionsSandbox(t *testing.T) {
	f, execs := commandsFixture(t)
	f.os.set("os-1", func(b *fakeBox) { b.metadata[metadataAgentSession] = "ags-1" })
	err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1")
	if !errors.Is(err, core.ErrBadRequest) || codeOf(err) != CodeSandboxExecutionNotStoppable {
		t.Fatalf("stop = %v, want 400 %s", err, CodeSandboxExecutionNotStoppable)
	}
	if rows := execs.snapshot(); rows[0].StoppedAt != nil || len(f.stops()) != 0 {
		t.Fatalf("the refused stop touched the record or the sandbox: %+v, %v", rows[0], f.stops())
	}
}

// Stopping a command takes the permission of running one (can_create): a
// contributor, who may suspend a sandbox, may not stop a command in it. The
// decision is audited under the verb's own name, allowed or denied.
func TestStopExecutionNeedsThePermissionOfRunningACommand(t *testing.T) {
	f, execs := commandsFixture(t)
	f.answerStop("", 0)
	rows := &executionAuditRows{}
	f.svc.Audit = rows
	f.svc.Authz = contributorChecker{}
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a contributor's stop = %v, want forbidden", err)
	}
	if execs.snapshot()[0].StoppedAt != nil || len(f.stops()) != 0 {
		t.Fatal("a refused caller's stop reached the record or the sandbox")
	}
	f.svc.Authz = nil
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
		t.Fatal(err)
	}
	rows.mu.Lock()
	defer rows.mu.Unlock()
	if len(rows.events) != 2 || rows.events[0].Verb != "sandbox.StopExecution" || rows.events[0].Outcome != core.AuditDenied ||
		rows.events[1].Verb != "sandbox.StopExecution" || rows.events[1].Outcome != core.AuditAllowed {
		t.Fatalf("audit = %+v, want a denied then an allowed sandbox.StopExecution", rows.events)
	}
}

// A connect token's record exists from its mint, so a stop can arrive before
// the redeem. The command then never starts: the redeem is refused by name
// and the gateway is not dialed.
func TestACommandStoppedBeforeItStartsNeverRuns(t *testing.T) {
	c := loadExecContract(t)
	f := newConnectFixture(t, "id-a", nil)
	execs := &fakeExecutions{}
	f.svc.Executions = execs
	_, out := f.mint(t, c.Connect.Path+"?"+c.Connect.Query, c.Command)
	executionID, _ := out["executionId"].(string)
	// Nothing runs yet, so the registry knows nothing of it (the fixture's
	// executor answers the stop script with no report) and the record closes.
	if err := f.svc.StopExecution(identityCtx("id-a"), "os-1", executionID); err != nil {
		t.Fatal(err)
	}
	if rows := execs.snapshot(); rows[0].StoppedAt == nil || rows[0].ExitCode != nil {
		t.Fatalf("record = %+v, want stopped with no exit code", rows[0])
	}
	resp, body := f.redeem(t, out["uri"].(string), out["token"].(string), c.Command)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(body, CodeSandboxExecutionStopped) {
		t.Fatalf("redeem of a stopped execution = %d %s, want 409 %s", resp.StatusCode, body, CodeSandboxExecutionStopped)
	}
	if ran := f.executor.calls.Load(); ran != 0 {
		t.Fatalf("the stopped execution's command reached the sandbox (%d commands ran)", ran)
	}
}

// gateRoundTripper parks the first gateway request until released and lets
// every later one through: it holds a redeem's dial in flight while the test
// stops the execution through the same client.
type gateRoundTripper struct {
	base    http.RoundTripper
	started chan struct{}
	release chan struct{}
	mu      sync.Mutex
	count   int
}

func (g *gateRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	g.mu.Lock()
	g.count++
	first := g.count == 1
	g.mu.Unlock()
	if first {
		close(g.started)
		<-g.release
	}
	return g.base.RoundTrip(r)
}

// A stop that lands while the redeem's gateway dial is still in flight closes
// the record before the command starts: the redeem must then refuse with 409
// SANDBOX_EXECUTION_STOPPED and stream nothing, exactly as when the stop
// lands before the redeem. The dial's pre-check alone cannot see a stop that
// lands after it, so the dial re-checks once the gateway answers.
func TestAStopDuringTheRedeemDialStillRefusesTheStart(t *testing.T) {
	c := loadExecContract(t)
	f := newConnectFixture(t, "id-a", nil)
	execs := &fakeExecutions{}
	f.svc.Executions = execs
	_, out := f.mint(t, c.Connect.Path+"?"+c.Connect.Query, c.Command)
	executionID, _ := out["executionId"].(string)
	uri, _ := out["uri"].(string)
	token, _ := out["token"].(string)
	if executionID == "" || uri == "" || token == "" {
		t.Fatalf("mint = %v, want an execution id, uri and token", out)
	}

	base := f.svc.Exec.Client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	gate := &gateRoundTripper{base: base, started: make(chan struct{}), release: make(chan struct{})}
	var relOnce sync.Once
	release := func() { relOnce.Do(func() { close(gate.release) }) }
	t.Cleanup(release)
	f.svc.Exec.Client = &http.Client{Transport: gate}

	type redeemOutcome struct {
		status int
		body   string
		err    error
	}
	redeemed := make(chan redeemOutcome, 1)
	go func() {
		payload, _ := json.Marshal(map[string]string{"command": c.Command})
		req, err := http.NewRequest(http.MethodPost, uri, bytes.NewReader(payload))
		if err != nil {
			redeemed <- redeemOutcome{err: err}
			return
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			redeemed <- redeemOutcome{err: err}
			return
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		redeemed <- redeemOutcome{status: resp.StatusCode, body: string(raw)}
	}()

	select {
	case <-gate.started:
	case <-time.After(15 * time.Second):
		t.Fatal("the redeem never reached the gateway")
	}
	// The registry knows nothing of the execution yet: the stop closes its
	// record with no exit code.
	if err := f.svc.StopExecution(identityCtx("id-a"), "os-1", executionID); err != nil {
		t.Fatal(err)
	}
	stopped := execs.snapshot()
	if len(stopped) != 1 || stopped[0].StoppedAt == nil || stopped[0].ExitCode != nil {
		t.Fatalf("record = %+v, want stopped with no exit code", stopped)
	}
	release()
	var got redeemOutcome
	select {
	case got = <-redeemed:
	case <-time.After(15 * time.Second):
		t.Fatal("the redeem never answered")
	}
	if got.err != nil {
		t.Fatal(got.err)
	}
	if got.status != http.StatusConflict || !strings.Contains(got.body, CodeSandboxExecutionStopped) {
		t.Fatalf("redeem of a stopped execution = %d %s, want 409 %s", got.status, got.body, CodeSandboxExecutionStopped)
	}
	if rows := execs.snapshot(); !rows[0].StoppedAt.Equal(*stopped[0].StoppedAt) || rows[0].ExitCode != nil {
		t.Fatalf("record = %+v, want the stop's end standing with no exit code", rows[0])
	}
}

// stopSurfaces is one fixture served on REST, GraphQL and MCP.
type stopSurfaces struct {
	f      *idleFixture
	execs  *fakeExecutions
	mux    *http.ServeMux
	schema graphql.Schema
	client *mcp.ClientSession
}

func newStopSurfaces(t *testing.T) *stopSurfaces {
	t.Helper()
	f, execs := commandsFixture(t)
	f.os.add("os-b", "Running", f.now.Add(-time.Hour), "300", map[string]string{metadataWorkspace: "tea-b", metadataOwner: "id-b"})
	at, zero := f.now.Add(-5*time.Minute), 0
	execs.rows = append(execs.rows,
		store.SandboxExecution{ID: "exe-done", WorkspaceID: "tea-a", SandboxID: "os-1", Type: ExecutionTypeRuns, Operation: ConnectOperationStream, Command: "true", StartedAt: f.now.Add(-6 * time.Minute), StoppedAt: &at, ExitCode: &zero},
		store.SandboxExecution{ID: "exe-file", WorkspaceID: "tea-a", SandboxID: "os-1", Type: ExecutionTypeFiles, Operation: "upload", Command: "/tmp/x", StartedAt: f.now.Add(-time.Minute)},
		store.SandboxExecution{ID: "exe-b", WorkspaceID: "tea-b", SandboxID: "os-b", Type: ExecutionTypeRuns, Operation: ConnectOperationStream, Command: "sleep 600", StartedAt: f.now.Add(-time.Minute)},
	)
	s := &stopSurfaces{f: f, execs: execs, mux: http.NewServeMux()}
	f.svc.RegisterREST(s.mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: f.svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: f.svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	s.schema = schema
	server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
	f.svc.RegisterMCP(server)
	// The MCP session's requests carry the caller, as the API's gate sets it.
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			return next(core.WithIdentity(ctx, core.Identity{Subject: "id-a", Method: "session"}), method, req)
		}
	})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	s.client, err = mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.client.Close() })
	return s
}

// stopAnswer is what one surface answered a stop: whether it succeeded, and
// otherwise the refusal's HTTP class, code and sentence.
type stopAnswer struct {
	ok      bool
	status  int
	code    string
	message string
}

func (s *stopSurfaces) rest(t *testing.T, sandbox, execution string) stopAnswer {
	t.Helper()
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes/"+sandbox+"/execs/"+execution+"/stop", nil).WithContext(callerCtx()))
	if rec.Code == http.StatusNoContent {
		if rec.Body.Len() != 0 {
			t.Errorf("REST 204 carried a body: %q", rec.Body.String())
		}
		return stopAnswer{ok: true}
	}
	var body struct{ Code, Message string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("REST %d body %q: %v", rec.Code, rec.Body.String(), err)
	}
	return stopAnswer{status: rec.Code, code: body.Code, message: body.Message}
}

func (s *stopSurfaces) graphql(t *testing.T, sandbox, execution string) stopAnswer {
	t.Helper()
	res := graphql.Do(graphql.Params{
		Schema:         s.schema,
		RequestString:  `mutation($s: String!, $e: String!) { stopSandboxExecution(sandboxId: $s, executionId: $e) }`,
		VariableValues: map[string]any{"s": sandbox, "e": execution},
		Context:        callerCtx(),
	})
	if len(res.Errors) == 0 {
		if stopped, _ := res.Data.(map[string]any)["stopSandboxExecution"].(bool); !stopped {
			t.Fatalf("GraphQL answered %v without an error", res.Data)
		}
		return stopAnswer{ok: true}
	}
	// graphql-go wraps the resolver's error once more.
	err := res.Errors[0].OriginalError()
	if wrapped, ok := err.(*gqlerrors.Error); ok {
		err = wrapped.OriginalError
	}
	return stopAnswer{status: core.ErrorStatus(err), code: codeOf(err), message: res.Errors[0].Message}
}

func (s *stopSurfaces) mcp(t *testing.T, sandbox, execution string) stopAnswer {
	t.Helper()
	res, err := s.client.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "stop_sandbox_execution",
		Arguments: map[string]any{"sandboxId": sandbox, "executionId": execution},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		raw, _ := json.Marshal(res.StructuredContent)
		if string(raw) != `{"stopped":true}` {
			t.Fatalf("MCP answered %s, want {\"stopped\":true}", raw)
		}
		return stopAnswer{ok: true}
	}
	return stopAnswer{message: res.Content[0].(*mcp.TextContent).Text}
}

// t002's adapter parity: REST, GraphQL and MCP answer a stop of a running, a
// finished, a file-transfer and a foreign execution the same way, each
// through the one verb.
func TestStopExecutionAgreesAcrossRESTGraphQLMCP(t *testing.T) {
	const transferSentence = "File-transfer executions cannot be stopped with this endpoint."
	for name, tc := range map[string]struct {
		sandbox, execution string
		status             int
		code, sentence     string
	}{
		"running":       {sandbox: "os-1", execution: "exe-1"},
		"finished":      {sandbox: "os-1", execution: "exe-done"},
		"file transfer": {sandbox: "os-1", execution: "exe-file", status: http.StatusBadRequest, code: CodeSandboxExecutionNotStoppable, sentence: transferSentence},
		"foreign":       {sandbox: "os-b", execution: "exe-b", status: http.StatusNotFound, code: "SANDBOX_NOT_FOUND", sentence: "sandbox not found"},
		"unknown":       {sandbox: "os-1", execution: "exe-none", status: http.StatusNotFound, code: "SANDBOX_EXECUTION_NOT_FOUND", sentence: "sandbox execution not found"},
	} {
		t.Run(name, func(t *testing.T) {
			for surface, stop := range map[string]func(*stopSurfaces, *testing.T, string, string) stopAnswer{
				"REST": (*stopSurfaces).rest, "GraphQL": (*stopSurfaces).graphql, "MCP": (*stopSurfaces).mcp,
			} {
				// A fresh fixture per surface: a stop changes the record.
				s := newStopSurfaces(t)
				ended := s.f.now.Add(-time.Second)
				s.f.answerStop(fmt.Sprintf("exited exe-1 143 %d\n", ended.Unix()), 0)
				got := stop(s, t, tc.sandbox, tc.execution)
				if tc.code == "" {
					if !got.ok {
						t.Errorf("%s: stop = %+v, want success", surface, got)
					}
				} else {
					if got.ok || !strings.Contains(got.message, tc.sentence) {
						t.Errorf("%s: stop = %+v, want a refusal saying %q", surface, got, tc.sentence)
					}
					// MCP's error is text that leads with the code; the other two carry status and code.
					if surface == "MCP" {
						if !strings.Contains(got.message, tc.code) {
							t.Errorf("MCP: refusal %q does not name %s", got.message, tc.code)
						}
					} else if got.status != tc.status || got.code != tc.code {
						t.Errorf("%s: refusal = %d %s, want %d %s", surface, got.status, got.code, tc.status, tc.code)
					}
				}
				// The record reads the same whichever surface stopped it.
				rows := s.execs.snapshot()
				switch name {
				case "running":
					if rows[0].StoppedAt == nil || !rows[0].StoppedAt.Equal(ended) || rows[0].ExitCode == nil || *rows[0].ExitCode != 143 {
						t.Errorf("%s: record = %+v, want stopped at %v with exit 143", surface, rows[0], ended)
					}
				default:
					if rows[0].StoppedAt != nil || len(s.f.stops()) != 0 {
						t.Errorf("%s: a stop of the %s execution reached the running command: %+v", surface, name, rows[0])
					}
				}
			}
		})
	}
}

// spyExecutions wraps fakeExecutions to count SandboxExecution lookups and
// StopSandboxExecution mutations so tests can prove refused calls never probe
// or close execution records.
type spyExecutions struct {
	*fakeExecutions
	getCalls  int
	stopCalls int
}

func (s *spyExecutions) SandboxExecution(ctx context.Context, ws, sandboxID, executionID string) (store.SandboxExecution, error) {
	s.mu.Lock()
	s.getCalls++
	s.mu.Unlock()
	return s.fakeExecutions.SandboxExecution(ctx, ws, sandboxID, executionID)
}

func (s *spyExecutions) StopSandboxExecution(ctx context.Context, ws, executionID string, stoppedAt time.Time, exitCode *int) error {
	s.mu.Lock()
	s.stopCalls++
	s.mu.Unlock()
	return s.fakeExecutions.StopSandboxExecution(ctx, ws, executionID, stoppedAt, exitCode)
}

// w33/m1061 (t002): StopExecution on an agent-session sandbox (live running,
// live paused, or ended) enforces fresh OpenFGA RelCanViewSensitive on the
// session object AND rejects with CodeSandboxExecutionNotStoppable before
// reading or mutating any execution record or emitting an allowed-write audit
// row.
func TestStopExecutionAgentSessionRequiresFreshSensitiveAndRefusesBeforeRecordLookup(t *testing.T) {
	cases := []struct {
		name     string
		setupBox func(t *testing.T, f *idleFixture, execs *fakeExecutions) (sandboxID, sessionID string)
	}{
		{
			name: "live running agent session",
			setupBox: func(_ *testing.T, f *idleFixture, _ *fakeExecutions) (string, string) {
				f.os.set("os-1", func(b *fakeBox) {
					b.state = "Running"
					b.metadata[metadataAgentSession] = "ags-live"
				})
				return "os-1", "ags-live"
			},
		},
		{
			name: "live paused agent session",
			setupBox: func(_ *testing.T, f *idleFixture, _ *fakeExecutions) (string, string) {
				f.os.set("os-1", func(b *fakeBox) {
					b.state = "Paused"
					b.metadata[metadataAgentSession] = "ags-paused"
				})
				return "os-1", "ags-paused"
			},
		},
		{
			name: "ended agent session",
			setupBox: func(t *testing.T, f *idleFixture, execs *fakeExecutions) (string, string) {
				t.Helper()
				recs := &endedRecords{}
				ended := f.now.Add(-time.Minute)
				view, err := json.Marshal(Sandbox{ID: "os-agent-ended", Owner: "id-a", Plan: PlanStarter, Status: StatusTerminated})
				if err != nil {
					t.Fatal(err)
				}
				if err := recs.RecordSandbox(context.Background(), store.SandboxRecord{
					WorkspaceID: "tea-a", SandboxID: "os-agent-ended", Owner: "id-a",
					View: view, TerminatedAt: &ended, AgentSessionID: "ags-ended",
				}); err != nil {
					t.Fatal(err)
				}
				f.svc.Records = recs
				execs.rows = append(execs.rows, store.SandboxExecution{
					ID: "exe-ended", WorkspaceID: "tea-a", SandboxID: "os-agent-ended",
					Type: ExecutionTypeRuns, Operation: ConnectOperationStream, Command: "sleep 60",
					StartedAt: f.now.Add(-2 * time.Minute),
				})
				return "os-agent-ended", "ags-ended"
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, baseExecs := commandsFixture(t)
			spy := &spyExecutions{fakeExecutions: baseExecs}
			f.svc.Executions = spy
			audit := &executionAuditRows{}
			f.svc.Audit = audit

			sandboxID, _ := tc.setupBox(t, f, baseExecs)
			execID := "exe-1"
			if sandboxID == "os-agent-ended" {
				execID = "exe-ended"
			}

			// 1. Cached Check allows everything, fresh CheckFresh denies
			// RelCanViewSensitive on agent_session:* -> 403 before record lookup
			// or mutation, zero allowed audit rows.
			f.svc.Authz = sessionOnlySensitiveDenyChecker{}
			err := f.svc.StopExecution(callerCtx(), sandboxID, execID)
			if !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("StopExecution without fresh session RelCanViewSensitive = %v, want ErrForbidden", err)
			}
			if spy.getCalls != 0 || spy.stopCalls != 0 {
				t.Fatalf("denied StopExecution touched execution store: gets=%d stops=%d", spy.getCalls, spy.stopCalls)
			}

			// 2. Authorized caller (holds fresh session RelCanViewSensitive) ->
			// 400 SANDBOX_EXECUTION_NOT_STOPPABLE before record lookup or mutation.
			f.svc.Authz = adminChecker{}
			err = f.svc.StopExecution(callerCtx(), sandboxID, execID)
			if !errors.Is(err, core.ErrBadRequest) || codeOf(err) != CodeSandboxExecutionNotStoppable {
				t.Fatalf("StopExecution on agent session = %v, want 400 %s", err, CodeSandboxExecutionNotStoppable)
			}
			if spy.getCalls != 0 || spy.stopCalls != 0 {
				t.Fatalf("agent-session StopExecution touched execution store: gets=%d stops=%d", spy.getCalls, spy.stopCalls)
			}
			for _, r := range baseExecs.snapshot() {
				if r.ID == execID && r.StoppedAt != nil {
					t.Fatalf("open execution record %s was closed on agent-session sandbox: %+v", execID, r)
				}
			}
			audit.mu.Lock()
			for _, ev := range audit.events {
				if ev.Outcome == core.AuditAllowed {
					t.Errorf("refused agent-session StopExecution recorded allowed audit row: %+v", ev)
				}
			}
			audit.mu.Unlock()
		})
	}
}

// w33/m1061 (t002): StopExecution defers allowed-write auditing, emits zero
// allowed rows on refused calls and on idempotent already-stopped (StoppedAt !=
// nil) no-ops (even under core.WithHeldWrites), enforces fresh workspace
// RelCanViewSensitive, and emits exactly one allowed row when an active stop
// actually completes.
func TestStopExecutionDefersAuditAndSuppressesNoOpAndRefusedRows(t *testing.T) {
	f, execs := commandsFixture(t)
	audit := &executionAuditRows{}
	f.svc.Audit = audit

	at, zero := f.now.Add(-5*time.Minute), 0
	execs.rows = append(execs.rows,
		store.SandboxExecution{ID: "exe-done", WorkspaceID: "tea-a", SandboxID: "os-1", Type: ExecutionTypeRuns, Operation: ConnectOperationStream, Command: "true", StartedAt: f.now.Add(-6 * time.Minute), StoppedAt: &at, ExitCode: &zero},
		store.SandboxExecution{ID: "exe-file", WorkspaceID: "tea-a", SandboxID: "os-1", Type: ExecutionTypeFiles, Operation: "upload", Command: "/tmp/x", StartedAt: f.now.Add(-time.Minute)},
	)

	allowedCount := func() int {
		audit.mu.Lock()
		defer audit.mu.Unlock()
		n := 0
		for _, ev := range audit.events {
			if ev.Verb == "sandbox.StopExecution" && ev.Outcome == core.AuditAllowed {
				n++
			}
		}
		return n
	}

	// Refused calls emit zero allowed rows.
	_ = f.svc.StopExecution(callerCtx(), "os-missing", "exe-1")
	_ = f.svc.StopExecution(callerCtx(), "os-1", "exe-missing")
	_ = f.svc.StopExecution(callerCtx(), "os-1", "exe-file")
	f.answerStop("running exe-1\n", 0)
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); codeOf(err) != CodeSandboxUnreachable {
		t.Fatalf("still-running stop = %v, want %s", err, CodeSandboxUnreachable)
	}
	if n := allowedCount(); n != 0 {
		t.Fatalf("refused StopExecution calls emitted %d allowed rows, want 0", n)
	}

	// Fresh workspace RelCanViewSensitive revocation denies with zero allowed rows.
	f.svc.Authz = execWorkspaceSensitiveChecker{}
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("StopExecution without fresh workspace RelCanViewSensitive = %v, want ErrForbidden", err)
	}
	if n := allowedCount(); n != 0 {
		t.Fatalf("fresh-sensitive refusal emitted %d allowed rows, want 0", n)
	}
	f.svc.Authz = nil

	// Idempotent already-stopped (StoppedAt != nil) call returns nil and emits
	// zero allowed rows, including when wrapped in core.WithHeldWrites.
	heldCtx, held := core.WithHeldWrites(callerCtx())
	if err := f.svc.StopExecution(heldCtx, "os-1", "exe-done"); err != nil {
		t.Fatalf("idempotent stop = %v", err)
	}
	held.Commit()
	if n := allowedCount(); n != 0 {
		t.Fatalf("idempotent already-stopped no-op emitted %d allowed rows, want 0", n)
	}

	// Active stop of an open running command emits exactly 1 allowed row;
	// repeating it is now a StoppedAt != nil no-op and adds 0 rows.
	ended := f.now.Add(-time.Second)
	f.answerStop(fmt.Sprintf("exited exe-1 143 %d\n", ended.Unix()), 0)
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
		t.Fatalf("active stop = %v", err)
	}
	if n := allowedCount(); n != 1 {
		t.Fatalf("active stop emitted %d allowed rows, want 1", n)
	}
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-1"); err != nil {
		t.Fatalf("second idempotent stop = %v", err)
	}
	if n := allowedCount(); n != 1 {
		t.Fatalf("second idempotent stop changed allowed rows to %d, want 1", n)
	}

	// Active stop of an open command on a paused sandbox emits 1 allowed row;
	// repeating it emits 0 more.
	execs.rows = append(execs.rows, store.SandboxExecution{
		ID: "exe-paused", WorkspaceID: "tea-a", SandboxID: "os-1",
		Type: ExecutionTypeRuns, Operation: ConnectOperationStream, Command: "sleep 60",
		StartedAt: f.now.Add(-time.Minute),
	})
	f.os.set("os-1", func(b *fakeBox) { b.state = "Paused" })
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-paused"); err != nil {
		t.Fatalf("paused active stop = %v", err)
	}
	if n := allowedCount(); n != 2 {
		t.Fatalf("paused active stop emitted %d allowed rows total, want 2", n)
	}
	if err := f.svc.StopExecution(callerCtx(), "os-1", "exe-paused"); err != nil {
		t.Fatalf("paused repeat stop = %v", err)
	}
	if n := allowedCount(); n != 2 {
		t.Fatalf("paused repeat stop changed allowed rows to %d, want 2", n)
	}
}
