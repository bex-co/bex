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

// Package sandboxtest gives the tests of the scripts bex runs inside a
// sandbox the image Render's requirements allow: one whose only programs are
// /bin/sh, cat, mkdir, mount, pivot_root and umount
// (render.com/docs/sandboxes-creating § Image requirements, read 2026-12-29;
// w3-routine/m765). The entrypoint, the broker's CA script, the exec wrapper and
// a file's upload each run under it in their own package's tests. It also builds
// the static helper every sandbox pod carries (cmd/bex-exec).
package sandboxtest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"
)

var (
	helperMu     sync.Mutex
	helperDir    string
	helperBuilds = map[string]string{}
)

// Helper is cmd/bex-exec, built once for a test binary, with the contracts it
// knows set to contracts, or its own when that is empty. It skips the test
// where the helper cannot be built. The binary's TestMain ends with
// RemoveHelpers.
func Helper(t testing.TB, contracts string) string {
	t.Helper()
	helperMu.Lock()
	defer helperMu.Unlock()
	if path, ok := helperBuilds[contracts]; ok {
		if path == "" {
			t.Skip("the exec helper could not be built here")
		}
		return path
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		goBin = filepath.Join(runtime.GOROOT(), "bin", "go")
	}
	if helperDir == "" {
		if helperDir, err = os.MkdirTemp("", "bex-exec-test-"); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(helperDir, "contracts-"+contracts)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// The binary keeps its name: the tests tell the paths apart by it.
	path := filepath.Join(dir, "bex-exec")
	args := []string{"build", "-o", path}
	if contracts != "" {
		args = append(args, "-ldflags", "-X 'main.contracts="+contracts+"'")
	}
	build := exec.Command(goBin, append(args, "github.com/bex-co/bex/lego/backend/cmd/bex-exec")...)
	build.Env = append(build.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		helperBuilds[contracts] = ""
		t.Skipf("the exec helper could not be built here: %v\n%s", err, out)
	}
	helperBuilds[contracts] = path
	return path
}

// RemoveHelpers removes what Helper built.
func RemoveHelpers() {
	if helperDir != "" {
		_ = os.RemoveAll(helperDir)
	}
}

// MinimalPath returns a directory to use as PATH that holds only Render's six
// utilities: this host's sh, cat and mkdir, and a stub for each of mount,
// pivot_root and umount, which none of bex's scripts may call. A stub that is
// called fails the test. Further programs, such as a sleep, are added to the
// directory by the test that wants an image with one.
func MinimalPath(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"sh", "cat", "mkdir"} {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Skipf("no %s on this host", name)
		}
		if err := os.Symlink(path, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	called := filepath.Join(t.TempDir(), "called")
	for _, name := range []string{"mount", "pivot_root", "umount"} {
		AddProgram(t, dir, name, "echo "+name+` "$@" >>'`+called+`'; exit 97`)
	}
	t.Cleanup(func() {
		if got, err := os.ReadFile(called); err == nil {
			t.Errorf("a script called a program it must not need:\n%s", got)
		}
	})
	return dir
}

// AddProgram puts a /bin/sh script named name into dir.
func AddProgram(t testing.TB, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// Output runs cmd to its end and returns what it printed, to either stream.
// A script that waits where it should have ended fails the test after limit
// instead of holding the whole run, and what it started is killed with it.
func Output(t testing.TB, cmd *exec.Cmd, limit time.Duration) ([]byte, error) {
	t.Helper()
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	// A group of its own, so a child the script left behind goes too.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		return out.Bytes(), err
	case <-time.After(limit):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = <-ended
		t.Fatalf("the script was still running after %s; it printed %q", limit, out.Bytes())
		return nil, nil
	}
}
