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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The exec wrapper copies a command's output to the sandbox's log (w1/m757)
// without changing what its exec stream carries. These run the wrapper under
// this host's real /bin/sh and tools, with the log a file instead of the
// container's stdout.

// copyingTo points the wrapper's log copy at a fresh file for one test.
func copyingTo(t *testing.T) string {
	t.Helper()
	needProc(t)
	for _, tool := range []string{"tee", "awk", "setsid", "mkfifo"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s on this host: the wrapper would run uncopied", tool)
		}
	}
	target := filepath.Join(t.TempDir(), "container-stdout")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	prev := logCopyTarget
	logCopyTarget = target
	t.Cleanup(func() { logCopyTarget = prev })
	return target
}

// copiedLines are the log's lines, sorted: the two streams' copies are two
// writers, so only each stream's own order is fixed.
func copiedLines(t *testing.T, target string) []string {
	t.Helper()
	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(b) == 0 {
		lines = nil
	}
	slices.Sort(lines)
	return lines
}

func TestTheWrapperCopiesACommandsOutputToTheSandboxLog(t *testing.T) {
	onBothPaths(t, testTheWrapperCopiesACommandsOutputToTheSandboxLog)
}
func testTheWrapperCopiesACommandsOutputToTheSandboxLog(t *testing.T) {
	target := copyingTo(t)
	dir := t.TempDir()
	long := strings.Repeat("a", 9000)
	cmd, out, errOut := registeredCommand(t, filepath.Join(dir, "exe-c1"),
		`echo out; echo err >&2; printf '%s\n' "`+long+`"; printf 'no newline'; exit 3`)
	if code := commandExitCode(t, cmd.Run()); code != 3 {
		t.Fatalf("exit %d, want the command's 3", code)
	}
	// The exec stream is byte for byte what the command wrote.
	if out.String() != "out\n"+long+"\nno newline" || errOut.String() != "err\n" {
		t.Fatalf("stdout %q, stderr %q: the copy changed the exec stream", out, errOut)
	}
	want := []string{"\x1eoout", "\x1eeerr", "\x1eo" + long[:4000], "\x1eo" + long[4000:8000], "\x1eo" + long[8000:], "\x1eono newline"}
	slices.Sort(want)
	if got := copiedLines(t, target); !slices.Equal(got, want) {
		t.Fatalf("the log holds %q,\nwant each line marked by its stream and cut into pieces of 4000 bytes", got)
	}
	// Nothing is left behind: the FIFOs are gone and the exit is logged.
	if left, _ := filepath.Glob(filepath.Join(dir, "exe-c1.*")); len(left) != 0 {
		t.Errorf("the wrapper left %v", left)
	}
	if got := probeRegistry(t, dir, "exe-c1"); !strings.HasPrefix(got, "exited exe-c1 3 ") {
		t.Errorf("probe = %q, want exe-c1 exited 3", got)
	}
}

// Render: "Disconnecting your client does not stop an executing command";
// what the command writes after its client left still reaches its log.
func TestTheCopyKeepsWhatACommandWritesAfterItsClientLeft(t *testing.T) {
	onBothPaths(t, testTheCopyKeepsWhatACommandWritesAfterItsClientLeft)
}
func testTheCopyKeepsWhatACommandWritesAfterItsClientLeft(t *testing.T) {
	target := copyingTo(t)
	dir := t.TempDir()
	cmd, _, errOut := registeredCommand(t, filepath.Join(dir, "exe-c2"),
		`echo first; i=0; while [ ! -e gone ]; do i=$((i+1)); [ $i -lt 500 ] || exit 9; sleep 0.01; done; for i in 1 2 3; do echo "after $i"; done; echo done >&2`)
	home := strings.TrimPrefix(cmd.Env[0], "HOME=")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout = w
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	buf := make([]byte, 6)
	if n, err := r.Read(buf); err != nil || string(buf[:n]) != "first\n" {
		t.Fatalf("the stream's first line = %q (%v)", buf[:n], err)
	}
	// The client goes: the stream's reading end closes, then the command
	// writes on.
	_ = r.Close()
	if err := os.WriteFile(filepath.Join(home, "gone"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 0 {
		t.Fatalf("exit %d (stderr %q): the command died with its client", code, errOut)
	}
	want := []string{"\x1eofirst", "\x1eoafter 1", "\x1eoafter 2", "\x1eoafter 3", "\x1eedone"}
	slices.Sort(want)
	if got := copiedLines(t, target); !slices.Equal(got, want) {
		t.Fatalf("the log holds %q, want everything the command wrote, before and after its client left", got)
	}
}

// Stopping a command (Render's stop-sandbox-execution) signals its process
// group; the copiers are not in it, so what the command writes as it ends
// still reaches its log and its stream.
func TestStoppingACommandKeepsItsCopy(t *testing.T) { onBothPaths(t, testStoppingACommandKeepsItsCopy) }
func testStoppingACommandKeepsItsCopy(t *testing.T) {
	target := copyingTo(t)
	dir := t.TempDir()
	cmd := sessionCommand(t, filepath.Join(dir, "exe-c3"), `trap 'echo stopping; exit 143' TERM; echo running; while :; do sleep 0.05; done`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitForContent(t, filepath.Join(dir, "exe-c3.run"))
	for deadline := time.Now().Add(5 * time.Second); !slices.Contains(copiedLines(t, target), "\x1eorunning"); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the command's first line never reached the log")
		}
	}
	if got := stopRegistry(t, dir, 5, "exe-c3"); !strings.HasPrefix(got, "exited exe-c3 143 ") {
		t.Fatalf("stop = %q, want exe-c3 exited 143", got)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 143 {
		t.Fatalf("the wrapper exited %d, want the command's 143", code)
	}
	// bash may also report its signalled sleep on stderr ("Terminated").
	if got := copiedLines(t, target); !slices.Contains(got, "\x1eorunning") || !slices.Contains(got, "\x1eostopping") {
		t.Fatalf("the log holds %q, want the line the command wrote as it stopped", got)
	}
}

// A stop that lands in a command's first moments ends the command and spares
// its copy, so the wrapper ends too and closes the exec stream. While a
// command was registered in its wrapper's process group, such a stop also
// signalled the copiers still opening their FIFOs, and the wrapper waited for
// good on the one left at the other end (w3-routine/197).
func TestAStopAtACommandsFirstMomentEndsItsStream(t *testing.T) {
	onBothPaths(t, testAStopAtACommandsFirstMomentEndsItsStream)
}
func testAStopAtACommandsFirstMomentEndsItsStream(t *testing.T) {
	copyingTo(t)
	dir := t.TempDir()
	// Each stop meets the copiers at a different step, so it takes many: 200,
	// from ten subtests at once.
	for worker := range 10 {
		t.Run(strconv.Itoa(worker), func(t *testing.T) {
			t.Parallel()
			for i := range 20 {
				stopAtFirstMoment(t, dir, fmt.Sprintf("exe-m%d-%d", worker, i))
			}
		})
	}
}

// stopAtFirstMoment starts a command and stops it as soon as its registry
// entry can be read. It looks far more often than waitForContent, whose 10 ms
// would let most copiers finish starting.
func stopAtFirstMoment(t *testing.T, dir, id string) {
	t.Helper()
	cmd := sessionCommand(t, filepath.Join(dir, id), `sleep 300`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	var entry []string
	// fail ends what the wrapper and the command left before it reports.
	fail := func(format string, args ...any) {
		t.Helper()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if len(entry) > 0 {
			if pid, err := strconv.Atoi(entry[0]); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
		t.Fatalf(id+": "+format, args...)
	}
	for deadline := time.Now().Add(20 * time.Second); len(entry) == 0; time.Sleep(100 * time.Microsecond) {
		if time.Now().After(deadline) {
			fail("the command was never registered")
		}
		b, _ := os.ReadFile(filepath.Join(dir, id+".run"))
		entry = strings.Fields(string(b))
	}
	if got := stopRegistry(t, dir, 5, id); !strings.HasPrefix(got, "exited "+id+" 143 ") {
		fail("stop = %q, want it exited 143", got)
	}
	select {
	case err := <-ended:
		if code := commandExitCode(t, err); code != 143 {
			t.Fatalf("%s: the wrapper exited %d, want the command's 143", id, code)
		}
	case <-time.After(20 * time.Second):
		fail("the command was stopped and its stream never ended")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, id+".*")); len(left) != 0 {
		t.Fatalf("%s: the wrapper left %v", id, left)
	}
}

// A command that ignores SIGTERM is killed after the grace, and what it wrote
// before is in the log whole: the copy is not in the command's group.
func TestAKilledCommandKeepsItsCopy(t *testing.T) { onBothPaths(t, testAKilledCommandKeepsItsCopy) }
func testAKilledCommandKeepsItsCopy(t *testing.T) {
	target := copyingTo(t)
	dir := t.TempDir()
	cmd := sessionCommand(t, filepath.Join(dir, "exe-c6"), `trap '' TERM; echo running; echo also >&2; while :; do sleep 0.05; done`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitForContent(t, filepath.Join(dir, "exe-c6.run"))
	want := []string{"\x1eealso", "\x1eorunning"}
	for deadline := time.Now().Add(5 * time.Second); !slices.Equal(copiedLines(t, target), want); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the log holds %q, want %q", copiedLines(t, target), want)
		}
	}
	if got := stopRegistry(t, dir, 1, "exe-c6"); !strings.HasPrefix(got, "exited exe-c6 137 ") {
		t.Fatalf("stop = %q, want exe-c6 exited 137 (SIGKILL)", got)
	}
	if code := commandExitCode(t, cmd.Wait()); code != 137 {
		t.Fatalf("the wrapper exited %d, want 137", code)
	}
	// bash may also report its killed sleep on stderr ("Killed").
	if got := copiedLines(t, target); !slices.Contains(got, "\x1eorunning") || !slices.Contains(got, "\x1eealso") {
		t.Fatalf("the log holds %q after the kill, want what the command wrote", got)
	}
}

// pathWithout is a directory linking every tool of this host but tool.
func pathWithout(t *testing.T, tool string) string {
	t.Helper()
	dir := t.TempDir()
	for _, bin := range []string{"/usr/bin", "/bin"} {
		entries, _ := os.ReadDir(bin)
		for _, e := range entries {
			if e.Name() != tool {
				_ = os.Symlink(filepath.Join(bin, e.Name()), filepath.Join(dir, e.Name()))
			}
		}
	}
	return dir
}

// Without the tools the copy needs, or a log it can open, the shell wrapper
// runs the command as before, uncopied. (The helper needs none of them:
// TestTheHelperCopiesWhereTheImageLacksTheShellsTools.)
func TestAnImageWithoutTheCopyToolsRunsTheCommandUncopied(t *testing.T) {
	useExecHelper(t, filepath.Join(t.TempDir(), "bex-exec"))
	target := copyingTo(t)
	dir := t.TempDir()
	cmd, out, errOut := registeredCommand(t, filepath.Join(dir, "exe-c4"), `echo out; echo err >&2; exit 2`)
	cmd.Env[1] = "PATH=" + pathWithBash(t) + ":" + pathWithout(t, "setsid")
	if code := commandExitCode(t, cmd.Run()); code != 2 || out.String() != "out\n" || errOut.String() != "err\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if got := copiedLines(t, target); len(got) != 0 {
		t.Errorf("the log holds %q without setsid", got)
	}
	if got := probeRegistry(t, dir, "exe-c4"); !strings.HasPrefix(got, "exited exe-c4 2 ") {
		t.Errorf("probe = %q: the command was not registered as before", got)
	}
	logCopyTarget = filepath.Join(t.TempDir(), "missing", "stdout")
	cmd, out, _ = registeredCommand(t, filepath.Join(dir, "exe-c5"), `echo out`)
	if code := commandExitCode(t, cmd.Run()); code != 0 || out.String() != "out\n" {
		t.Fatalf("with no log to open: exit %d, stdout %q", code, out)
	}
}
