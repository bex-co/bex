// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// treeOf describes every entry under dir: what a restore must give back.
func treeOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	tree, first := map[string]string{}, map[uint64]string{}
	must(t, filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(path, dir)
		if strings.HasPrefix(name, "/"+reservedPrefix) {
			return nil
		}
		var st syscall.Stat_t
		if err := syscall.Lstat(path, &st); err != nil {
			return err
		}
		text := fmt.Sprintf("mode %o owner %d:%d device %d", st.Mode, st.Uid, st.Gid, st.Rdev)
		if name != "" { // the volume's own time is not kept
			text += " changed " + time.Unix(st.Mtim.Unix()).UTC().Format(time.RFC3339Nano)
		}
		switch st.Mode & syscall.S_IFMT {
		case syscall.S_IFLNK:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			text += " to " + target
		case syscall.S_IFREG, syscall.S_IFDIR:
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			defer file.Close()
			buf := make([]byte, 64<<10)
			names, err := flistxattr(int(file.Fd()), buf)
			if err != nil {
				return err
			}
			for _, attribute := range slices.Sorted(strings.SplitSeq(string(names), "\x00")) {
				if attribute != "" {
					value, err := fgetxattr(int(file.Fd()), attribute, make([]byte, 64<<10))
					if err != nil {
						return err
					}
					text += fmt.Sprintf(" %q=%q", attribute, value)
				}
			}
			if st.Mode&syscall.S_IFMT == syscall.S_IFDIR {
				break
			}
			text += fmt.Sprintf(" size %d on disk %t", st.Size, st.Blocks*512 >= st.Size)
			err = eachSegment(file, st.Size, func(offset, length int64) error {
				sum := sha256.New()
				_, err := io.Copy(sum, io.NewSectionReader(file, offset, length))
				text += fmt.Sprintf(" %d+%d:%x", offset, length, sum.Sum(nil))
				return err
			})
			if err != nil {
				return err
			}
		}
		if other, ok := first[st.Ino]; ok {
			text = "the same as " + other
		}
		first[st.Ino] = name
		tree[name] = text
		return nil
	}))
	return tree
}

// The archive, through bex-docker-restore itself: BEX_DOCKER_RESTORE names a
// static build of lego/backend/cmd/bex-docker-restore.
func TestDockerDataGoesThereAndBack(t *testing.T) {
	needRoot(t)
	helper := os.Getenv("BEX_DOCKER_RESTORE")
	if helper == "" {
		t.Skip("needs BEX_DOCKER_RESTORE")
	}
	dir, outside := volume(t)
	at := func(name string) string { return filepath.Join(dir, name) }
	must(t, syscall.Chmod(dir, 0o710), os.Chown(dir, 0, 9))
	layer := "overlay2/0a1b/diff/"
	write(t, at(layer+"usr/bin/sudo"), strings.Repeat("program ", 40000))
	must(t, syscall.Chmod(at(layer+"usr/bin/sudo"), 0o4755))
	setxattr(t, at(layer+"usr/bin/sudo"), "security.capability", []byte("\x01\x00\x00\x02\x00\x04"+strings.Repeat("\x00", 14)))
	must(t, syscall.Mknod(at(layer+"usr/bin/gone"), syscall.S_IFCHR, 0))
	must(t, os.Link(at(layer+"usr/bin/gone"), at(layer+"usr/gone too")))
	must(t, os.MkdirAll(at(layer+"etc/replaced"), 0o755))
	setxattr(t, at(layer+"etc/replaced"), "user.overlay.opaque", []byte("y"))
	setxattr(t, at(layer+"etc/replaced"), "user.empty", nil)
	must(t, os.Symlink("../../../../../../etc/shadow", at(layer+"etc/shadow")), os.Symlink(outside, at(layer+"etc/outside")))
	must(t, os.Lchown(at(layer+"etc/shadow"), 1000, 1001))
	must(t, os.Mkdir(at("overlay2/l"), 0o755), os.Symlink("../0a1b/diff", at("overlay2/l/ABCDEF")))
	write(t, at("volumes/pg/_data/base/1/a\nname"), "row")
	write(t, at("volumes/pg/_data/"+strings.Repeat("n", 255)), "long")
	write(t, at("volumes/pg/_data/caf\xe9"), "not UTF-8")
	must(t, os.Link(at("volumes/pg/_data/base/1/a\nname"), at("volumes/pg/_data/zz")))
	must(t, os.Chown(at("volumes/pg/_data"), 999, 999), os.Chmod(at("volumes/pg/_data"), 0o700), os.Chown(at("volumes/pg/_data/zz"), 999, 999))
	write(t, at("volumes/pg/_data/"+strings.Repeat(strings.Repeat("d", 100)+"/", 12)+"deep"), "deep")
	disk, err := os.Create(at("disk.img"))
	must(t, err, disk.Truncate(100<<30))
	for _, offset := range []int64{0, 4 << 20, 99 << 30} {
		_, err := disk.WriteAt([]byte(fmt.Sprintf("at %d", offset)), offset)
		must(t, err)
	}
	must(t, disk.Close())
	write(t, at("holes only"), "")
	must(t, os.Truncate(at("holes only"), 5<<30))
	old := time.Unix(981_173_106, 789_000_000)
	must(t, os.Chtimes(at("volumes/pg/_data/zz"), old, old), os.Chtimes(at(layer+"etc"), old, old))
	write(t, at(dockerMarker), "done")
	want := treeOf(t, dir)

	built, err := buildDockerLayer(open(t, dir), t.TempDir(), defaultArchiveBounds)
	must(t, err)
	defer built.Close()
	sandbox := t.TempDir()
	for _, name := range []string{"var/lib/docker", ".bex", "opt/opensandbox", "run", "proc"} {
		must(t, os.MkdirAll(filepath.Join(sandbox, name), 0o755))
	}
	program, err := os.ReadFile(helper)
	must(t, err, os.WriteFile(filepath.Join(sandbox, "helper"), program, 0o755))
	archive, err := os.Create(filepath.Join(sandbox, ".bex/docker.tar.gz"))
	must(t, err)
	_, err = io.Copy(archive, io.NewSectionReader(built.file, layerHeaderBytes, built.archiveBytes))
	must(t, err, archive.Close())
	restore := exec.Command("/helper")
	restore.SysProcAttr = &syscall.SysProcAttr{Chroot: sandbox}
	restore.Dir = "/"
	if out, err := restore.CombinedOutput(); err != nil || len(out) > 0 {
		t.Fatalf("%v: %s", err, out)
	}

	got := treeOf(t, filepath.Join(sandbox, "var/lib/docker"))
	for name, text := range want {
		if got[name] != text {
			t.Errorf("%q\n came back %s\n was       %s", name, got[name], text)
		}
		delete(got, name)
	}
	if len(got) != 0 {
		t.Errorf("new in the volume: %v", reflect.ValueOf(got).MapKeys())
	}
}
