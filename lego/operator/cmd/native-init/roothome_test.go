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
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// homes is an image's home with what a build left in it, the place of /root
// beside it, which the image does not have, and the mounts native-init reads.
func homes(t *testing.T) (home, root, mounts string) {
	t.Helper()
	dir := t.TempDir()
	home, root, mounts = filepath.Join(dir, "home"), filepath.Join(dir, "root"), filepath.Join(dir, "mountinfo")
	must(t, os.MkdirAll(filepath.Join(home, ".local", "bin"), 0o755))
	must(t, os.WriteFile(filepath.Join(home, ".local", "bin", "uv"), []byte("uv"), 0o755))
	must(t, os.MkdirAll(filepath.Join(home, ".cache"), 0o755))
	mountsAt(t, mounts)
	t.Setenv("HOME", home)
	return home, root, mounts
}

// mountsAt writes a mountinfo with the pod's usual mounts and one at each path.
func mountsAt(t *testing.T, file string, paths ...string) {
	t.Helper()
	lines := "1 0 0:50 / / rw,relatime - overlay overlay rw\n" +
		"2 1 0:51 / /proc rw - proc proc rw\n" +
		"3 1 0:52 / /rootfs-like rw - tmpfs tmpfs rw\n"
	for _, path := range paths {
		lines += "9 1 259:3 / " + path + " rw,relatime shared:1 - ext4 /dev/mapper/disk rw\n"
	}
	must(t, os.WriteFile(file, []byte(lines), 0o644))
}

// linked runs linkRootHome twice, as a restart of the same container does, and
// returns what it reported.
func linked(home, root, mounts string) string {
	var stderr bytes.Buffer
	linkRootHome(home, root, mounts, &stderr)
	linkRootHome(home, root, mounts, &stderr)
	return stderr.String()
}

// The usual service: /root and the home are one directory, so a command that
// names either finds what is written to the other, at any time.
func TestRootIsTheServicesHome(t *testing.T) {
	home, root, mounts := homes(t)
	if out := linked(home, root, mounts); out != "" {
		t.Errorf("reported %q", out)
	}
	must(t, os.WriteFile(filepath.Join(home, "id_ed25519"), []byte("key"), 0o600))
	must(t, os.WriteFile(filepath.Join(root, ".npmrc"), []byte("token"), 0o600))
	if got := read(t, root, ".local/bin/uv") + read(t, root, "id_ed25519") + read(t, home, ".npmrc"); got != "uvkeytoken" {
		t.Errorf("the two differ: %q", got)
	}
	if os.Getenv("HOME") != home {
		t.Errorf("HOME = %s", os.Getenv("HOME"))
	}
}

// A disk under /root: the service wrote ~/data there, so its home stays /root,
// with what the build left in the new home. A shell session, which keeps the
// image's HOME, sees the disk in it too. A file of the same name stays.
func TestADiskUnderRootKeepsTheHomeThere(t *testing.T) {
	home, root, mounts := homes(t)
	must(t, os.MkdirAll(filepath.Join(root, "data"), 0o755))
	must(t, os.WriteFile(filepath.Join(root, "data", "db"), []byte("rows"), 0o644))
	must(t, os.WriteFile(filepath.Join(home, "both"), []byte("home's"), 0o644))
	must(t, os.WriteFile(filepath.Join(root, "both"), []byte("root's"), 0o644))
	mountsAt(t, mounts, filepath.Join(root, "data"))
	if out := linked(home, root, mounts); out != "" {
		t.Errorf("reported %q", out)
	}
	if os.Getenv("HOME") != root {
		t.Errorf("HOME = %s, away from the disk", os.Getenv("HOME"))
	}
	if got := read(t, root, ".local/bin/uv") + read(t, root, "data/db") + read(t, home, "data/db"); got != "uvrowsrows" {
		t.Errorf("read %q", got)
	}
	if got := read(t, home, "both") + read(t, root, "both"); got != "home'sroot's" {
		t.Errorf("a file of both became %q", got)
	}
}

// A disk at /root is the service's home with the customer's files in it, and
// nothing is written to it.
func TestADiskAtRootIsTheHomeAndIsNotWrittenTo(t *testing.T) {
	home, root, mounts := homes(t)
	must(t, os.Mkdir(root, 0o755))
	must(t, os.WriteFile(filepath.Join(root, "db"), []byte("rows"), 0o644))
	mountsAt(t, mounts, root)
	if out := linked(home, root, mounts); out != "" {
		t.Errorf("reported %q", out)
	}
	entries, err := os.ReadDir(root)
	must(t, err)
	if len(entries) != 1 || os.Getenv("HOME") != root || read(t, home, "db") != "rows" {
		t.Errorf("the disk holds %v, HOME = %s", entries, os.Getenv("HOME"))
	}
}

// What is not the image's own home stays: a HOME the service sets, a directory
// the build made at /root, and everything on a machine with no such home.
func TestRootHomeLeavesTheRestAlone(t *testing.T) {
	t.Run("the service's own HOME", func(t *testing.T) {
		home, root, mounts := homes(t)
		must(t, os.MkdirAll(filepath.Join(root, "data"), 0o755))
		mountsAt(t, mounts, filepath.Join(root, "data"))
		t.Setenv("HOME", "/srv/own")
		if linked(home, root, mounts); os.Getenv("HOME") != "/srv/own" {
			t.Errorf("HOME = %s", os.Getenv("HOME"))
		}
	})
	t.Run("a directory and no disk", func(t *testing.T) {
		home, root, mounts := homes(t)
		must(t, os.Mkdir(root, 0o755))
		mountsAt(t, mounts, root+"-other", strings.TrimSuffix(root, "t"))
		out := linked(home, root, mounts)
		if entries, _ := os.ReadDir(root); out != "" || len(entries) != 0 || os.Getenv("HOME") != home {
			t.Errorf("reported %q, made %v, HOME = %s", out, entries, os.Getenv("HOME"))
		}
	})
	t.Run("no home", func(t *testing.T) {
		home, root, mounts := homes(t)
		must(t, os.RemoveAll(home))
		if out := linked(home, root, mounts); out != "" || exists(filepath.Dir(root), "root") {
			t.Errorf("reported %q, made %v", out, exists(filepath.Dir(root), "root"))
		}
	})
}

// A link that cannot be made is named, and the command still starts.
func TestRootHomeReportsALinkItCannotMake(t *testing.T) {
	home, root, mounts := homes(t)
	var stderr bytes.Buffer
	linkRootHome(home, filepath.Join(root, "absent", "root"), mounts, &stderr)
	out := stderr.String()
	if !strings.HasPrefix(out, "native-init: home directory: symlink ") || strings.Count(out, "\n") != 1 {
		t.Errorf("reported %q", out)
	}
}
