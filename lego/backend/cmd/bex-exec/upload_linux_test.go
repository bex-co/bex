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

package main

import (
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// The file gateway's tests (internal/sshgateway/sandboxfiles) run an upload's
// steps end to end, beside the scripts they stand in for. These pin what an
// unprivileged test cannot reach. CI runs them as root
// (.github/workflows/backend-test.yml).

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A sandbox has files mounted into it, such as /etc/hosts. An upload to one is
// refused, and writes neither into what is mounted nor into what is under it.
func TestUploadRefusesAFileThatIsAMount(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	parent := t.TempDir()
	must(t, os.WriteFile(parent+"/mounted", []byte("mounted"), 0o600))
	must(t, os.WriteFile(parent+"/f", []byte("under"), 0o600))
	// The mount and the working directory are this thread's alone, and go with
	// it when the test ends.
	runtime.LockOSThread()
	must(t, syscall.Unshare(syscall.CLONE_NEWNS))
	must(t, syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""))
	must(t, syscall.Mount(parent+"/mounted", parent+"/f", "", syscall.MS_BIND, ""))

	if code := stageUpload("", parent, "f", ".stage", strings.NewReader("new")); code != 0 {
		t.Fatalf("stage = exit %d, want 0", code)
	}
	if code := publishUpload("", parent, "f", ".stage", "644", "3"); code != exitBusy {
		t.Errorf("publish = exit %d, want %d", code, exitBusy)
	}
	for _, want := range []string{"mounted", "under"} {
		if got, err := os.ReadFile(parent + "/f"); err != nil || string(got) != want {
			t.Errorf("the file reads %q (%v), want %q", got, err, want)
		}
		_ = syscall.Unmount(parent+"/f", 0)
	}
	if code := removeStage("", parent, ".stage"); code != 0 {
		t.Errorf("remove = exit %d, want 0", code)
	}
}

// Between the steps the sandbox can put anything in the staged file's place.
// Only a regular file is published: a link is not followed, and a pipe does not
// hold the helper.
func TestPublishTakesOnlyARegularFileFromTheStage(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, put := range map[string]func(at, outside string) error{
		"a link": func(at, outside string) error { return os.Symlink(outside, at) },
		"a pipe": func(at, _ string) error { return syscall.Mkfifo(at, 0o600) },
		"none":   func(string, string) error { return nil },
	} {
		root := t.TempDir()
		parent, outside := root+"/parent", root+"/outside"
		must(t, os.Mkdir(parent, 0o700))
		must(t, os.WriteFile(outside, nil, 0o600))
		if code := stageUpload("", parent, "f", ".stage", strings.NewReader("")); code != 0 {
			t.Fatalf("%s: stage = exit %d, want 0", name, code)
		}
		must(t, os.Remove(parent+"/.stage/data"))
		must(t, put(parent+"/.stage/data", outside))
		if code := publishUpload("", parent, "f", ".stage", "644", "0"); code != exitWrongSize {
			t.Errorf("%s: publish = exit %d, want %d", name, code, exitWrongSize)
		}
		if _, err := os.Lstat(parent + "/f"); !os.IsNotExist(err) {
			t.Errorf("%s was published (%v)", name, err)
		}
		if info, err := os.Stat(outside); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: outside the stage: %v / %v, want mode 0600 as it was", name, info, err)
		}
	}
}
