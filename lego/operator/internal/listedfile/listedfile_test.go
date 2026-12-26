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

package listedfile

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Open reads the file listed and nothing that took its name since: another
// regular file, a link, a directory, or a FIFO no one writes, which it must
// not wait on. A name that is gone, or a link out of the directory, is the
// open's own error.
func TestOpenReadsOnlyTheFileListed(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		swap    func(path string) error // nil keeps the file listed
		changed bool                    // refused with ErrChanged, not another error
	}{
		"the file listed":                         {nil, false},
		"another regular file":                    {func(p string) error { return os.WriteFile(p, []byte("listed"), 0o600) }, true},
		"a link to another file of the directory": {func(p string) error { return os.Symlink("other", p) }, true},
		"a link out of the directory":             {func(p string) error { return os.Symlink(outside, p) }, false},
		"a directory":                             {func(p string) error { return os.Mkdir(p, 0o700) }, true},
		"a FIFO no one writes":                    {func(p string) error { return syscall.Mkfifo(p, 0o600) }, true},
		"nothing":                                 {func(string) error { return nil }, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "file")
			for _, p := range []string{path, filepath.Join(dir, "other")} {
				if err := os.WriteFile(p, []byte("listed"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = root.Close() }()
			listed, err := root.Lstat("file")
			if err != nil {
				t.Fatal(err)
			}
			if tc.swap != nil {
				// Moved, not removed: a new file could be given its inode.
				if err := os.Rename(path, path+".listed"); err != nil {
					t.Fatal(err)
				}
				if err := tc.swap(path); err != nil {
					t.Fatal(err)
				}
			}

			f, err := open(t, root, path, listed)
			if tc.swap != nil {
				if err == nil {
					_ = f.Close()
					t.Fatal("opened what took the listed file's name")
				}
				if errors.Is(err, ErrChanged) != tc.changed {
					t.Errorf("error = %v, ErrChanged = %t, want %t", err, !tc.changed, tc.changed)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = f.Close() }()
			if body, err := io.ReadAll(f); err != nil || string(body) != "listed" {
				t.Errorf("read %q, %v", body, err)
			}
		})
	}
}

// open is Open of the file at path, failed rather than waited on for good
// when it blocks: a writer opening the FIFO there then releases it.
func open(t *testing.T, root *os.Root, path string, listed fs.FileInfo) (*os.File, error) {
	t.Helper()
	type opened struct {
		f   *os.File
		err error
	}
	done := make(chan opened, 1)
	go func() {
		f, err := Open(root, filepath.Base(path), listed)
		done <- opened{f, err}
	}()
	select {
	case o := <-done:
		return o.f, o.err
	case <-time.After(10 * time.Second):
		if w, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			_ = w.Close()
		}
		t.Fatal("the open waited on a FIFO")
		return nil, nil
	}
}
