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

package stagesignal

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// staging runs body as the staging step's script does, between Open and
// Done of fifos, in a POSIX shell, and returns the running process.
func staging(t *testing.T, fifos []string, body string) *exec.Cmd {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh unavailable")
	}
	cmd := exec.Command(sh, "-c", "set -e\n"+Open(fifos)+body+"\n"+Done(len(fifos)))
	// A group of its own, so a test kills it whole, as a container ends.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); _ = cmd.Wait() })
	return cmd
}

// awaitAll waits on each FIFO as the steps beside the staging step do, and
// returns each one's answer once all have one.
func awaitAll(t *testing.T, fifos []string, start time.Duration) []error {
	t.Helper()
	got := make([]chan error, len(fifos))
	for i, fifo := range fifos {
		got[i] = make(chan error, 1)
		go func() { got[i] <- Await(context.Background(), fifo, start) }()
	}
	answers := make([]error, len(fifos))
	for i := range got {
		select {
		case answers[i] = <-got[i]:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: no answer", fifos[i])
		}
	}
	return answers
}

func fifos(t *testing.T) []string {
	dir := t.TempDir()
	return []string{filepath.Join(dir, "variants"), filepath.Join(dir, "upload")}
}

// Each step beside the staging step learns the site is staged once the
// script's copy succeeded, and only then: the script waits for every FIFO
// before it starts.
func TestEveryStepLearnsTheSiteIsStaged(t *testing.T) {
	paths := fifos(t)
	marker := filepath.Join(t.TempDir(), "copied")
	staging(t, paths, "sleep 0.3; : > "+marker)
	for i, err := range awaitAll(t, paths, time.Second) {
		if err != nil {
			t.Errorf("%s: %v", paths[i], err)
		}
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("a step learned the site was staged before the copy ran: %v", err)
	}
}

// A staging step that fails, as a missing publish directory does, is read
// as not staged at once, not after the start bound.
func TestAFailedStagingStepIsNotStaged(t *testing.T) {
	paths := fifos(t)
	staging(t, paths, "exit 65")
	began := time.Now()
	for i, err := range awaitAll(t, paths, time.Minute) {
		if !errors.Is(err, ErrNotStaged) {
			t.Errorf("%s: %v, want ErrNotStaged", paths[i], err)
		}
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("the failure took %s to read", took)
	}
}

// A staging step killed mid-copy writes nothing more, and the kernel's
// close of its FIFOs is what tells the steps beside it.
func TestAKilledStagingStepIsNotStaged(t *testing.T) {
	paths := fifos(t)
	cmd := staging(t, paths, "sleep 30")
	answers := make(chan []error, 1)
	go func() { answers <- awaitAll(t, paths, time.Minute) }()
	// Started is in the FIFO by now or soon: kill the step past it.
	time.Sleep(300 * time.Millisecond)
	// The shell's child holds the FIFOs too: kill the whole group, as a
	// container's OOM kill does.
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	for i, err := range <-answers {
		if !errors.Is(err, ErrNotStaged) {
			t.Errorf("%s: %v, want ErrNotStaged", paths[i], err)
		}
	}
}

// With no staging step at all, each waits the start bound and says so.
func TestAStagingStepThatNeverStartsIsBounded(t *testing.T) {
	paths := fifos(t)
	began := time.Now()
	for i, err := range awaitAll(t, paths, 100*time.Millisecond) {
		if !errors.Is(err, ErrNotStarted) {
			t.Errorf("%s: %v, want ErrNotStarted", paths[i], err)
		}
	}
	if took := time.Since(began); took < 100*time.Millisecond {
		t.Errorf("gave up after %s, before the bound", took)
	}
}

// The FIFO appears under its name only as a FIFO, open for writing to the
// staging step whatever user its image runs as.
func TestTheFIFOIsWritableByTheStagingStepsUser(t *testing.T) {
	path := fifos(t)[0]
	done := make(chan error, 1)
	go func() { done <- Await(context.Background(), path, 200*time.Millisecond) }()
	var info os.FileInfo
	deadline := time.Now().Add(2 * time.Second)
	for {
		var err error
		if info, err = os.Lstat(path); err == nil || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if info == nil || info.Mode()&os.ModeNamedPipe == 0 || info.Mode().Perm() != 0o622 {
		t.Fatalf("%s = %v, want a FIFO with mode 0622", path, info)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("the FIFO's directory holds %d entries, want the FIFO alone", len(entries))
	}
	if err := <-done; !errors.Is(err, ErrNotStarted) {
		t.Errorf("with no staging step: %v, want ErrNotStarted", err)
	}
}
