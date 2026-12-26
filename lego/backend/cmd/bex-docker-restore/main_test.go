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

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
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
	"unsafe"
)

// childRoot makes this test binary the program itself, on the sandbox at that
// path: a test that kills a restore needs a process to kill.
const childRoot = "BEX_DOCKER_RESTORE_TEST_ROOT"

func TestMain(m *testing.M) {
	if root := os.Getenv(childRoot); root != "" {
		sandbox = placesIn(root)
		main()
		os.Exit(0)
	}
	syscall.Umask(0)
	os.Exit(m.Run())
}

func placesIn(root string) places {
	return places{
		archive: filepath.Join(root, ".bex/docker.tar.gz"), volume: filepath.Join(root, "docker"), record: filepath.Join(root, "opt/record"),
		run: filepath.Join(root, "run"), proc: filepath.Join(root, "proc"), wrapper: filepath.Join(root, "bex-dockerd"),
	}
}

// newSandbox is a sandbox after a resume: an empty volume, and /run as the save
// kept it. Restores need root; backend-test.yml runs these as root.
func newSandbox(t *testing.T) places {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	p := placesIn(t.TempDir())
	for _, dir := range []string{p.volume, filepath.Dir(p.archive), filepath.Dir(p.record), p.proc, p.run + "/docker/containerd/daemon", p.run + "/containerd/io"} {
		must(t, os.MkdirAll(dir, 0o755))
	}
	must(t, os.WriteFile(p.run+"/docker.pid", []byte("5"), 0o644))
	return p
}

func must(t *testing.T, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func text(values ...string) string {
	out := ""
	for _, value := range values {
		out += string(binary.BigEndian.AppendUint32(nil, uint32(len(value)))) + value
	}
	return out
}

func segment(offset, length int, data string) string {
	head := binary.BigEndian.AppendUint64(nil, uint64(offset))
	return string(binary.BigEndian.AppendUint64(head, uint64(length))) + data
}

type entry struct {
	tar.Header
	body string
}

func directory(name string) entry {
	return entry{Header: tar.Header{Typeflag: tar.TypeDir, Name: name, Mode: 0o711}}
}

func file(name, body string) entry {
	return entry{Header: tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644}, body: body}
}

func link(kind byte, name, target string) entry {
	return entry{Header: tar.Header{Typeflag: kind, Name: name, Linkname: target}}
}

func record(key, value string) entry {
	return entry{Header: tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "bex", PAXRecords: map[string]string{key: value}}}
}

// archiveOf is a whole archive of these entries, as a save writes one.
func archiveOf(t *testing.T, entries ...entry) []byte {
	t.Helper()
	all := append([]entry{record(recordVersion, archiveVersion)}, entries...)
	return rawArchive(t, append(all, record(recordEntries, strconv.Itoa(len(entries))))...)
}

func rawArchive(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		if e.Typeflag != tar.TypeXGlobalHeader {
			e.Format = tar.FormatPAX
			e.Size = int64(len(e.body))
			if e.ModTime.IsZero() {
				e.ModTime = time.Unix(1_600_000_000, 5)
			}
		}
		must(t, tw.WriteHeader(&e.Header))
		_, err := tw.Write([]byte(e.body))
		must(t, err)
	}
	must(t, tw.Close(), gz.Close())
	return out.Bytes()
}

func (p places) saved(t *testing.T, archive []byte) {
	t.Helper()
	must(t, os.WriteFile(p.archive, archive, 0o600))
}

func (p places) says(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(p.volume, marker))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	must(t, err)
	return strings.TrimSpace(string(data))
}

// names lists everything under dir.
func names(t *testing.T, dir string) (out []string) {
	t.Helper()
	must(t, filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if path != dir {
			out = append(out, strings.TrimPrefix(path, dir+"/"))
		}
		return err
	}))
	return out
}

func attribute(t *testing.T, path, name string) string {
	t.Helper()
	p, err := syscall.BytePtrFromString(path)
	must(t, err)
	n, err := syscall.BytePtrFromString(name)
	must(t, err)
	buf := make([]byte, 256)
	size, _, errno := syscall.Syscall6(syscall.SYS_LGETXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
	if errno != 0 {
		t.Fatalf("%s of %s: %v", name, path, errno)
	}
	return string(buf[:size])
}

func TestRestorePutsEverythingBack(t *testing.T) {
	p := newSandbox(t)
	capability := "\x01\x00\x00\x02\x00\x04" + strings.Repeat("\x00", 14)
	owned := func(e entry, uid, gid int, mode int64) entry {
		e.Uid, e.Gid, e.Mode = uid, gid, mode
		return e
	}
	withRecord := func(e entry, key, value string) entry {
		e.PAXRecords = map[string]string{key: value}
		return e
	}
	program := withRecord(owned(file("a/setuid", "program"), 0, 7, 0o6755), recordAttributes, text("security.capability", capability, "user.with=and\nline", "a\x00b"))
	long := strings.Repeat("n", 255)
	p.saved(t, archiveOf(t,
		owned(directory("./"), 0, 3, 0o710),
		owned(directory("a/"), 999, 998, 0o3770),
		owned(file("a/data"+"\n"+"x", "data"), 70, 71, 0o600),
		directory("a/deep/"),
		file("a/deep/"+long, long),
		link(tar.TypeLink, "a/deep/twin", "a/data\nx"),
		program,
		link(tar.TypeLink, "b", "a/deep/"+long),
		withRecord(file("disk.img", segment(1<<20, 6, "middle")+segment(3<<20, 4, "tail")), recordSparseSize, strconv.Itoa(100<<30)),
		withRecord(file("empty.img", ""), recordSparseSize, strconv.Itoa(1<<30)),
		owned(link(tar.TypeSymlink, "link", "/etc/passwd"), 5, 6, 0o777),
		withRecord(directory("opaque/"), recordAttributes, text("user.overlay.opaque", "y")),
		owned(entry{Header: tar.Header{Typeflag: tar.TypeChar, Name: "whiteout"}}, 0, 0, 0),
	))
	if message := p.main(""); message != "" {
		t.Fatal(message)
	}

	want := []string{marker, "a", "a/data\nx", "a/deep", "a/deep/" + long, "a/deep/twin", "a/setuid", "b", "disk.img", "empty.img", "link", "opaque", "whiteout"}
	if got := names(t, p.volume); !slices.Equal(got, want) {
		t.Fatalf("restored %q\nwant     %q", got, want)
	}
	for name, want := range map[string]struct {
		mode     uint32
		uid, gid uint32
		links    uint64
	}{
		"":          {syscall.S_IFDIR | 0o710, 0, 3, 0},
		"a":         {syscall.S_IFDIR | 0o3770, 999, 998, 0},
		"a/data\nx": {syscall.S_IFREG | 0o600, 70, 71, 2},
		"a/deep":    {syscall.S_IFDIR | 0o711, 0, 0, 0},
		"a/setuid":  {syscall.S_IFREG | 0o6755, 0, 7, 1},
		"b":         {syscall.S_IFREG | 0o644, 0, 0, 2},
		"link":      {syscall.S_IFLNK | 0o777, 5, 6, 1},
		"whiteout":  {syscall.S_IFCHR, 0, 0, 1},
	} {
		var st syscall.Stat_t
		must(t, syscall.Lstat(filepath.Join(p.volume, name), &st))
		if st.Mode != want.mode || st.Uid != want.uid || st.Gid != want.gid || want.links != 0 && uint64(st.Nlink) != want.links || st.Rdev != 0 {
			t.Errorf("%q: mode %o, owner %d:%d, %d links; want %+v", name, st.Mode, st.Uid, st.Gid, st.Nlink, want)
		}
		if when := time.Unix(st.Mtim.Unix()); name != "" && !when.Equal(time.Unix(1_600_000_000, 5)) {
			t.Errorf("%q: changed at %s", name, when)
		}
	}
	if got := attribute(t, p.volume+"/opaque", "user.overlay.opaque"); got != "y" {
		t.Errorf("opaque is %q", got)
	}
	if got := attribute(t, p.volume+"/a/setuid", "user.with=and\nline"); got != "a\x00b" {
		t.Errorf("an odd attribute is %q", got)
	}
	if got := attribute(t, p.volume+"/a/setuid", "security.capability"); got != capability {
		t.Errorf("the capability is %q", got)
	}
	disk, err := os.Open(p.volume + "/disk.img")
	must(t, err)
	defer func() { _ = disk.Close() }()
	var st syscall.Stat_t
	must(t, syscall.Fstat(int(disk.Fd()), &st))
	tail := make([]byte, 6)
	_, err = disk.ReadAt(tail, 3<<20)
	if string(tail) != "tail\x00\x00" || err != nil || st.Size != 100<<30 || st.Blocks*512 > 1<<20 {
		t.Errorf("disk.img: %q, %v, %d bytes in %d blocks", tail, err, st.Size, st.Blocks)
	}
	if info, err := os.Stat(p.volume + "/empty.img"); err != nil || info.Size() != 1<<30 {
		t.Errorf("empty.img: %v, %v", info, err)
	}
	if p.says(t) != saysDone || len(names(t, p.run)) != 0 {
		t.Errorf("the marker says %q, and /run holds %q", p.says(t), names(t, p.run))
	}

	// Done once, whatever happens to the files next.
	must(t, os.Remove(p.volume+"/b"), os.MkdirAll(p.run+"/docker", 0o755))
	for _, mode := range []string{"", "--start", "--command"} {
		if message := p.main(mode); message != "" || exists(p.volume+"/b") || !exists(p.run+"/docker") {
			t.Fatalf("%q restored again: %q", mode, message)
		}
	}
}

// What no save writes is refused, and nothing is written outside the volume.
// A time that a count of nanoseconds cannot hold.
func TestRestoreKeepsATimeFarFromNow(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "file"), nil, 0o600))
	parent, err := os.Open(dir)
	must(t, err)
	defer func() { _ = parent.Close() }()
	want := time.Date(2300, 1, 1, 0, 0, 0, 5, time.UTC)
	must(t, setTime(int(parent.Fd()), "file", want))
	info, err := os.Stat(filepath.Join(dir, "file"))
	must(t, err)
	if !info.ModTime().Equal(want) {
		t.Fatalf("%v came back as %v", want, info.ModTime().UTC())
	}
}

func TestRestoreRefusesAnArchiveNoSaveWrites(t *testing.T) {
	root := directory("./")
	whole := archiveOf(t, root, file("a", strings.Repeat("x", 5000)))
	flipped := archiveOf(t, root, file("a", strings.Repeat("x", 4<<20)))
	flipped[len(flipped)-6] ^= 1 // in the checksum
	attributes := func(value string) entry {
		e := file("a", "")
		e.PAXRecords = map[string]string{recordAttributes: value}
		return e
	}
	sparse := func(size, body string) entry {
		e := file("a", body)
		e.PAXRecords = map[string]string{recordSparseSize: size}
		return e
	}
	other := map[string]string{ // the cases with a reason of their own
		"a directory over a link": "file exists", "a file over a link": "file exists", "the same name twice": "file exists",
		"a hard link to nothing": "no such file or directory",
		"no version":             "the saved copy is of a kind", "a later version": "the saved copy is of a kind",
	}
	for name, archive := range map[string][]byte{
		"a name above it":                archiveOf(t, root, file("../../out", "x")),
		"a name above it, from below":    archiveOf(t, root, directory("a/"), file("a/../../../out", "x")),
		"an absolute name":               archiveOf(t, root, file("/out", "x")),
		"a directory called ..":          archiveOf(t, root, directory("../")),
		"a file through a link":          archiveOf(t, root, link(tar.TypeSymlink, "a", "../../outside"), file("a/out", "x")),
		"a directory over a link":        archiveOf(t, root, link(tar.TypeSymlink, "a", "../../outside"), directory("a/"), file("a/out", "x")),
		"a file over a link":             archiveOf(t, root, link(tar.TypeSymlink, "a", "../../outside/out"), file("a", "x")),
		"a hard link above it":           archiveOf(t, root, link(tar.TypeLink, "a", "../../outside/kept")),
		"a hard link through a link":     archiveOf(t, root, link(tar.TypeSymlink, "a", "../../outside"), link(tar.TypeLink, "b", "a/kept")),
		"a hard link to nothing":         archiveOf(t, root, link(tar.TypeLink, "a", "b")),
		"the marker":                     archiveOf(t, root, file(marker, "done")),
		"a device":                       archiveOf(t, root, entry{Header: tar.Header{Typeflag: tar.TypeChar, Name: "a", Devmajor: 1, Devminor: 3}}),
		"a pipe":                         archiveOf(t, root, entry{Header: tar.Header{Typeflag: tar.TypeFifo, Name: "a"}}),
		"a file before its directory":    archiveOf(t, root, file("a/b", "x")),
		"no root":                        archiveOf(t, file("a", "x")),
		"nothing":                        archiveOf(t),
		"the same name twice":            archiveOf(t, root, file("a", "x"), file("a", "y")),
		"half an attribute":              archiveOf(t, root, attributes(text("user.a")+"\x00\x00\x00\x09v")),
		"an attribute with no value":     archiveOf(t, root, attributes(text("user.a"))),
		"an attribute that is not a set": archiveOf(t, root, attributes("\xff\xff\xff\xff")),
		"a sparse file with no size":     archiveOf(t, root, sparse("-1", "")),
		"data past a file's end":         archiveOf(t, root, sparse("10", segment(8, 4, "data"))),
		"data that overlaps":             archiveOf(t, root, sparse("10", segment(4, 4, "data")+segment(6, 4, "data"))),
		"data cut short":                 archiveOf(t, root, sparse("10", segment(0, 4, "da"))),
		"half a segment":                 archiveOf(t, root, sparse("10", "\x00\x00")),
		"no version":                     rawArchive(t, root, record(recordEntries, "1")),
		"a later version":                rawArchive(t, record(recordVersion, "2"), root, record(recordEntries, "1")),
		"no end":                         rawArchive(t, record(recordVersion, "1"), root),
		"an end that counts more":        rawArchive(t, record(recordVersion, "1"), root, record(recordEntries, "2")),
		"half of it":                     whole[:len(whole)/2],
		"a wrong checksum":               flipped,
		"no gzip":                        []byte("PK"),
		"no bytes":                       nil,
	} {
		t.Run(name, func(t *testing.T) {
			p := newSandbox(t)
			outside := filepath.Join(filepath.Dir(p.volume), "outside")
			must(t, os.Mkdir(outside, 0o755), os.WriteFile(outside+"/kept", []byte("kept"), 0o600))
			p.saved(t, archive)
			before := names(t, filepath.Dir(p.volume))
			message := p.main("")
			want, ok := other[name]
			if !ok {
				want = errDamaged.Error()
			}
			if !strings.Contains(message, "not put back: "+want) || !strings.Contains(message, "still in this sandbox's saved copy") {
				t.Fatalf("it says %q", message)
			}
			if after := names(t, filepath.Dir(p.volume)); !slices.Equal(after, before) {
				t.Fatalf("left %q\nwant %q", after, before)
			}
			var st syscall.Stat_t
			must(t, syscall.Stat(outside+"/kept", &st))
			if st.Nlink != 1 {
				t.Fatal("a file outside has another name now")
			}
		})
	}
}

func TestRestoreWithNoArchiveMarksTheVolume(t *testing.T) {
	p := newSandbox(t)
	must(t, os.MkdirAll(p.volume+"/image", 0o755)) // Docker may have run already
	if message := p.main("--start"); message != "" || p.says(t) != saysNone || !exists(p.volume+"/image") || !exists(p.run+"/docker") {
		t.Fatalf("%q, marked %q", message, p.says(t))
	}
}

func TestRestoreLeavesOtherDataAlone(t *testing.T) {
	p := newSandbox(t)
	p.saved(t, archiveOf(t, directory("./"), directory("image/"), file("image/db", "old")))
	must(t, os.Mkdir(p.volume+"/image", 0o755), os.WriteFile(p.volume+"/image/db", []byte("new"), 0o600))
	if message := p.main(""); !strings.Contains(message, "already holds other data") {
		t.Fatalf("it says %q", message)
	}
	if data, _ := os.ReadFile(p.volume + "/image/db"); string(data) != "new" || p.says(t) != "" {
		t.Fatalf("image/db is %q, and the marker says %q", data, p.says(t))
	}
	// The customer keeps the new data.
	if message := p.main("--empty"); message != "" || p.says(t) != saysEmpty || !exists(p.volume+"/image/db") {
		t.Fatalf("--empty: %q, marked %q", message, p.says(t))
	}
	if message := p.main(""); message != "" {
		t.Fatal(message)
	}
}

func TestRestoreStartsAgainAfterAStop(t *testing.T) {
	archive := archiveOf(t, directory("./"), directory("image/"), file("image/db", "whole"), file("version", "1"))
	want := []string{marker, "image", "image/db", "version"}

	t.Run("while it unpacked", func(t *testing.T) {
		p := newSandbox(t)
		p.saved(t, archive)
		must(t, os.MkdirAll(p.volume+"/"+unpacking+"/image/left", 0o755), os.WriteFile(p.volume+"/"+unpacking+"/image/db", []byte("ha"), 0o600))
		if message := p.main(""); message != "" || !slices.Equal(names(t, p.volume), want) {
			t.Fatalf("%q: %q", message, names(t, p.volume))
		}
	})
	t.Run("while it moved", func(t *testing.T) {
		p := newSandbox(t)
		p.saved(t, []byte("no longer read"))
		must(t, os.MkdirAll(p.volume+"/image", 0o755), os.WriteFile(p.volume+"/image/db", []byte("whole"), 0o600))
		must(t, os.MkdirAll(p.volume+"/"+unpacked, 0o755), os.WriteFile(p.volume+"/"+unpacked+"/version", []byte("1"), 0o600))
		if message := p.main(""); message != "" || !slices.Equal(names(t, p.volume), want) || p.says(t) != saysDone {
			t.Fatalf("%q: %q", message, names(t, p.volume))
		}
	})
	t.Run("a kill", func(t *testing.T) {
		p := newSandbox(t)
		entries := []entry{directory("./")}
		for i := range 20000 {
			entries = append(entries, file(fmt.Sprintf("f%05d", i), strconv.Itoa(i)))
		}
		p.saved(t, archiveOf(t, entries...))
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), childRoot+"="+filepath.Dir(p.volume))
		must(t, child.Start())
		for !exists(p.volume + "/" + unpacking + "/f00100") {
			if exists(filepath.Join(p.volume, marker)) {
				t.Fatal("it ended before it could be killed")
			}
			time.Sleep(time.Millisecond)
		}
		must(t, child.Process.Kill())
		_ = child.Wait()
		if p.says(t) != "" {
			t.Fatal("half a restore is marked")
		}
		if message := p.main(""); message != "" || len(names(t, p.volume)) != 20001 {
			t.Fatalf("%q: %d files", message, len(names(t, p.volume))-1)
		}
		if data, _ := os.ReadFile(p.volume + "/f19999"); string(data) != "19999" {
			t.Fatalf("the last file is %q", data)
		}
	})
}

func TestTwoRestoresAreOne(t *testing.T) {
	p := newSandbox(t)
	entries := []entry{directory("./")}
	for i := range 3000 {
		entries = append(entries, file(fmt.Sprintf("f%05d", i), "x"))
	}
	p.saved(t, archiveOf(t, entries...))
	var wait sync.WaitGroup
	for _, mode := range []string{"", "--start", "--command", "--command"} {
		wait.Go(func() {
			if message := p.main(mode); message != "" {
				t.Errorf("%q: %s", mode, message)
			}
			if got := len(names(t, p.volume)); got != 3001 {
				t.Errorf("%q came back with %d files there", mode, got-1)
			}
		})
	}
	wait.Wait()
	if p.says(t) != saysDone {
		t.Errorf("the marker says %q", p.says(t))
	}
}

func TestAFullDiskIsSaidOnceToCommands(t *testing.T) {
	p := newSandbox(t)
	if err := syscall.Mount("tmpfs", p.volume, "tmpfs", 0, "size=1m"); err != nil {
		t.Fatalf("this case needs CAP_SYS_ADMIN: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Unmount(p.volume, syscall.MNT_DETACH) })
	archive := archiveOf(t, directory("./"), file("big", strings.Repeat("x", 4<<20)))
	p.saved(t, archive)
	const full = "no space left on device"
	if message := p.main("--start"); !strings.Contains(message, full) || !strings.Contains(message, "/opt/opensandbox/bex-docker-restore --empty") {
		t.Fatalf("--start says %q", message)
	}
	for i, says := range []bool{true, false, false} {
		if message := p.main("--command"); strings.Contains(message, full) != says || !says && message != "" {
			t.Fatalf("command %d hears %q", i, message)
		}
	}
	if got := names(t, p.volume); !slices.Equal(got, []string{failure}) {
		t.Fatalf("left on a full disk: %q", got)
	}
	// A person, or the wrapper, tries again and hears why each time.
	must(t, os.WriteFile(p.wrapper, nil, 0o755))
	for range 2 {
		if message := p.main(""); !strings.Contains(message, full) || !strings.Contains(message, "dockerd --bex-empty") || strings.Contains(message, "\n") {
			t.Fatalf("it says %q", message)
		}
	}
	must(t, syscall.Mount("tmpfs", p.volume, "tmpfs", syscall.MS_REMOUNT, "size=10m"))
	if message := p.main(""); message != "" || !slices.Equal(names(t, p.volume), []string{marker, "big"}) {
		t.Fatalf("with room again: %q, %q", message, names(t, p.volume))
	}
	if data, err := os.ReadFile(p.archive); err != nil || !bytes.Equal(data, archive) {
		t.Fatal("the saved copy changed")
	}
}

// `rm -rf /var/lib/docker` takes the marker with it, and means what it says.
func TestAnEmptiedVolumeStaysEmpty(t *testing.T) {
	p := newSandbox(t)
	p.saved(t, archiveOf(t, directory("./"), file("version", "1")))
	if message := p.main(""); message != "" {
		t.Fatal(message)
	}
	must(t, os.Remove(p.volume+"/version"), os.Remove(filepath.Join(p.volume, marker)))
	if message := p.main(""); message != "" || p.says(t) != saysEmpty || exists(p.volume+"/version") {
		t.Fatalf("%q, marked %q, holding %q", message, p.says(t), names(t, p.volume))
	}
}

func TestRunIsLeftToADaemonThatRuns(t *testing.T) {
	for _, tc := range []struct{ program, kept, gone string }{
		{"/usr/bin/dockerd.distrib", "docker", "containerd"},
		{"/usr/bin/containerd", "containerd", "docker"},
	} {
		p := newSandbox(t)
		p.saved(t, archiveOf(t, directory("./")))
		must(t, os.Mkdir(p.proc+"/41", 0o755), os.Symlink(tc.program, p.proc+"/41/exe"))
		if message := p.main(""); message != "" || !exists(p.run+"/"+tc.kept) || exists(p.run+"/"+tc.gone) ||
			exists(p.run+"/docker.pid") != (tc.kept == "docker") {
			t.Fatalf("%s runs: %q, /run holds %q", tc.program, message, names(t, p.run))
		}
	}
}
