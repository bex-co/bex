//go:build linux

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
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// prSetChildSubreaper is prctl(2)'s PR_SET_CHILD_SUBREAPER.
const prSetChildSubreaper = 36

// A sandbox's PID 1 is often a `sleep infinity` that reaps nothing, so the
// processes a stop ends stay in the command's process group as zombies for as
// long as the sandbox runs. The stop does not wait its grace out on them:
// without that, every stop of a command with children took the grace plus the
// kill window. This process stands in for that PID 1: it adopts the command's
// orphans and never waits for them. Each child is orphaned as it starts (its
// subshell exits at once), so the command's shell never reaps one: with the
// children its own, the shell could reap one between the stop's signals,
// which failed about one run in six.
func TestStopDoesNotWaitOnZombies(t *testing.T) { onBothPaths(t, testStopDoesNotWaitOnZombies) }
func testStopDoesNotWaitOnZombies(t *testing.T) {
	copyingTo(t)
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0); errno != 0 {
		t.Skipf("cannot adopt orphans here: %v", errno)
	}
	t.Cleanup(func() { _, _, _ = syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 0, 0) })

	dir := t.TempDir()
	pids := filepath.Join(dir, "pids")
	cmd := sessionCommand(t, filepath.Join(dir, "exe-9"), `(sleep 300 & echo $! >> `+pids+`); (sleep 300 & echo $! >> `+pids+`); sleep 300`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitForContent(t, filepath.Join(dir, "exe-9.run"))
	children := waitForPIDs(t, pids, 2)

	started := time.Now()
	if got := stopRegistry(t, dir, 5, "exe-9"); !strings.HasPrefix(got, "exited exe-9 143 ") {
		t.Fatalf("stop = %q, want exe-9 exited 143", got)
	}
	if took := time.Since(started); took > 3*time.Second {
		t.Fatalf("the stop took %s of its 5 s grace: it waited on processes that had already ended", took)
	}
	_ = cmd.Wait()
	// The scenario was real: the children are still there, as zombies.
	for _, pid := range children {
		stat, err := os.ReadFile("/proc/" + pid + "/stat")
		if err != nil || !strings.Contains(string(stat), ") Z ") {
			t.Fatalf("child %s is not a zombie (%q, %v): nothing was left for the stop to skip", pid, stat, err)
		}
	}
}
