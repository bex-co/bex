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

// A volume that a hostile tenant could make. Every guard of ADR104 D6
// § Docker's data has a case here that fails without it.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const secret = "the node's own secret"

// needRoot skips a case that only root can set up. CI runs these as root and
// fails when one is skipped.
func needRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
}

func must(t *testing.T, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644))
}

func open(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.Open(path)
	must(t, err)
	t.Cleanup(func() { file.Close() })
	return file
}

func setxattr(t *testing.T, path, name string, value []byte) {
	t.Helper()
	if err := syscall.Setxattr(path, name, value, 0); err != nil {
		t.Fatalf("set %s: %v", name, err)
	}
}

type archived struct {
	*tar.Header
	body []byte
}

type archive struct {
	names   []string
	entries map[string]archived
	global  map[string]string
}

func (a archive) has(t *testing.T, names ...string) {
	t.Helper()
	if want := append([]string{"./"}, names...); !reflect.DeepEqual(a.names, want) {
		t.Fatalf("archived %q\nwant     %q", a.names, want)
	}
}

func readArchive(t *testing.T, r io.Reader) archive {
	t.Helper()
	a := archive{entries: map[string]archived{}, global: map[string]string{}}
	for tr := tar.NewReader(r); ; {
		header, err := tr.Next()
		if err == io.EOF {
			return a
		}
		must(t, err)
		if header.Typeflag == tar.TypeXGlobalHeader {
			for key, value := range header.PAXRecords {
				a.global[key] = value
			}
			continue
		}
		body, err := io.ReadAll(tr)
		must(t, err)
		a.names = append(a.names, header.Name)
		a.entries[header.Name] = archived{header, body}
	}
}

func archiveOf(t *testing.T, dir string) (archive, archiveStats) {
	t.Helper()
	var out bytes.Buffer
	stats, err := archiveVolume(open(t, dir), &out, defaultArchiveBounds)
	must(t, err)
	if bytes.Contains(out.Bytes(), []byte(secret)) {
		t.Fatal("the archive holds a file from outside the volume")
	}
	return readArchive(t, &out), stats
}

// volume is a directory with a secret beside it that no archive may hold.
func volume(t *testing.T) (dir, outside string) {
	t.Helper()
	base := t.TempDir()
	dir, outside = filepath.Join(base, "volume"), filepath.Join(base, "outside")
	must(t, os.Mkdir(dir, 0o711))
	write(t, filepath.Join(outside, "shadow"), secret)
	return dir, outside
}

func TestDockerArchiveKeepsWhatDockerWrites(t *testing.T) {
	needRoot(t)
	dir, _ := volume(t)
	at := func(name string) string { return filepath.Join(dir, name) }
	stamp := time.Unix(1_700_000_000, 123_456_789)
	write(t, at("a/file"), "data")
	must(t, os.Chown(at("a/file"), 70, 71), os.Chmod(at("a/file"), 0o600), os.Chtimes(at("a/file"), stamp, stamp))
	must(t, syscall.Chmod(at("a"), 0o3770), os.Chown(at("a"), 999, 998))
	write(t, at("a/setuid"), "program")
	must(t, syscall.Chmod(at("a/setuid"), 0o6755))
	must(t, os.Link(at("a/file"), at("b")), os.Symlink("../a/file", at("link")), os.Lchown(at("link"), 5, 6))
	must(t, syscall.Mknod(at("whiteout"), syscall.S_IFCHR, 0))
	must(t, os.Mkdir(at("opaque"), 0o755))
	setxattr(t, at("opaque"), "user.overlay.opaque", []byte("y"))
	setxattr(t, at("a/setuid"), "security.capability", []byte{1, 0, 0, 2, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	setxattr(t, at("a/setuid"), "user.with=and\nline", []byte("a\x00b=\n"))
	setxattr(t, at("a/setuid"), "trusted.overlay.opaque", []byte("y"))

	a, stats := archiveOf(t, dir)
	a.has(t, "a/", "a/file", "a/setuid", "b", "link", "opaque/", "whiteout")
	if a.global[recordVersion] != archiveVersion || a.global[recordEntries] != strconv.Itoa(len(a.names)) {
		t.Fatalf("global records %q", a.global)
	}
	if e := a.entries["a/file"]; string(e.body) != "data" || e.Uid != 70 || e.Gid != 71 || e.Mode != 0o600 || !e.ModTime.Equal(stamp) {
		t.Fatalf("a/file: %+v", e)
	}
	if e := a.entries["a/"]; e.Mode != 0o3770 || e.Uid != 999 || e.Gid != 998 {
		t.Fatalf("a/: %+v", e)
	}
	if e := a.entries["b"]; e.Typeflag != tar.TypeLink || e.Linkname != "a/file" {
		t.Fatalf("b: %+v", e)
	}
	if e := a.entries["link"]; e.Typeflag != tar.TypeSymlink || e.Linkname != "../a/file" || e.Uid != 5 {
		t.Fatalf("link: %+v", e)
	}
	if e := a.entries["whiteout"]; e.Typeflag != tar.TypeChar || e.Devmajor != 0 || e.Devminor != 0 {
		t.Fatalf("whiteout: %+v", e)
	}
	record := func(pairs ...string) (out string) {
		for _, text := range pairs {
			out += string(binary.BigEndian.AppendUint32(nil, uint32(len(text)))) + text
		}
		return out
	}
	if got, want := a.entries["opaque/"].PAXRecords[recordAttributes], record("user.overlay.opaque", "y"); got != want {
		t.Fatalf("opaque's attributes %q, want %q", got, want)
	}
	if e := a.entries["a/setuid"]; e.Mode != 0o6755 || !strings.HasSuffix(e.PAXRecords[recordAttributes], record("user.with=and\nline", "a\x00b=\n")) ||
		!strings.HasPrefix(e.PAXRecords[recordAttributes], record("security.capability", "\x01\x00\x00\x02\x00\x04"+strings.Repeat("\x00", 14))) {
		t.Fatalf("a/setuid: mode %o, attributes %q", e.Mode, e.PAXRecords[recordAttributes])
	}
	if strings.Contains(a.entries["a/setuid"].PAXRecords[recordAttributes], "trusted.") {
		t.Fatal("an attribute that a sandbox cannot set was archived")
	}
	if stats.Markers != 1 || stats.HardLinks != 1 || stats.DataBytes != int64(len("data")+len("program")) {
		t.Fatalf("stats: %+v", stats)
	}
}

func TestDockerArchiveNeverLeavesTheVolume(t *testing.T) {
	dir, outside := volume(t)
	at := func(name string) string { return filepath.Join(dir, name) }
	must(t, os.Symlink(outside, at("dir")), os.Symlink(filepath.Join(outside, "shadow"), at("file")), os.Symlink("../outside/shadow", at("up")))
	must(t, os.Link(filepath.Join(outside, "shadow"), at("hard")))
	must(t, os.WriteFile(at("hard"), []byte("shared"), 0o644)) // the same inode, now without the secret
	a, _ := archiveOf(t, dir)
	a.has(t, "dir", "file", "hard", "up")
	for name, target := range map[string]string{"dir": outside, "file": filepath.Join(outside, "shadow"), "up": "../outside/shadow"} {
		if e := a.entries[name]; e.Typeflag != tar.TypeSymlink || e.Linkname != target || len(e.body) != 0 {
			t.Fatalf("%s: %+v", name, e)
		}
	}
	if e := a.entries["hard"]; e.Typeflag != tar.TypeReg || string(e.body) != "shared" {
		t.Fatalf("a file whose other name is outside: %+v", e)
	}
}

// onWrite calls do once, when the archive has reached text.
type onWrite struct {
	out  bytes.Buffer
	text string
	do   func()
}

func (w *onWrite) Write(p []byte) (int, error) {
	n, err := w.out.Write(p)
	if w.do != nil && bytes.Contains(w.out.Bytes(), []byte(w.text)) {
		w.do()
		w.do = nil
	}
	return n, err
}

func TestDockerArchiveSurvivesASwapDuringTheWalk(t *testing.T) {
	for name, swapped := range map[string]string{"the directory being read": "b", "one still to come": "c"} {
		t.Run(name, func(t *testing.T) {
			dir, outside := volume(t)
			for _, sub := range []string{"b", "c"} {
				for i := range 5000 { // more than one call lists
					write(t, filepath.Join(dir, sub, fmt.Sprintf("f%05d", i)), "x")
				}
				write(t, filepath.Join(dir, sub, "shadow"), "mine")
			}
			w := &onWrite{text: "b/f00001", do: func() {
				must(t, os.Rename(filepath.Join(dir, swapped), filepath.Join(outside, "moved")))
				must(t, os.Symlink(outside, filepath.Join(dir, swapped)))
			}}
			if _, err := archiveVolume(open(t, dir), w, defaultArchiveBounds); err != nil {
				t.Fatal(err)
			}
			if w.do != nil {
				t.Fatal("nothing was swapped")
			}
			a := readArchive(t, &w.out)
			if string(a.entries["b/shadow"].body) != "mine" {
				t.Fatalf("b/shadow is %q", a.entries["b/shadow"].body)
			}
			if e, ok := a.entries["c"]; swapped == "c" && (!ok || e.Typeflag != tar.TypeSymlink || a.entries["c/shadow"].Header != nil) {
				t.Fatalf("a link in a directory's place was followed: %+v", e)
			}
		})
	}
}

// A file cut short while it is read would give an archive that lies.
func TestDockerArchiveRefusesAFileThatShrinks(t *testing.T) {
	for _, name := range []string{"last", "one of two"} {
		dir, _ := volume(t)
		write(t, filepath.Join(dir, "file"), strings.Repeat("x", 1<<20))
		if name != "last" {
			write(t, filepath.Join(dir, "zz"), "x")
		}
		w := &onWrite{text: "file", do: func() { must(t, os.Truncate(filepath.Join(dir, "file"), 10)) }}
		if _, err := archiveVolume(open(t, dir), w, defaultArchiveBounds); err == nil {
			t.Fatalf("%s: a file of 10 bytes was archived as one of a mebibyte", name)
		}
	}
}

// Between the look at an entry and its opening, anything may take its name.
func TestDockerArchiveOpensOnlyWhatItLookedAt(t *testing.T) {
	dir, outside := volume(t)
	at := func(name string) string { return filepath.Join(dir, name) }
	root := open(t, dir)
	id := func(name string) inode {
		st, err := os.Lstat(at(name))
		must(t, err)
		sys := st.Sys().(*syscall.Stat_t)
		return inode{uint64(sys.Dev), sys.Ino}
	}
	write(t, at("file"), "mine")
	write(t, at("sub/file"), "mine")
	file, sub := id("file"), id("sub")
	if f, err := reopen(root, "file", file, syscall.O_NONBLOCK); err != nil {
		t.Fatal(err)
	} else {
		f.Close()
	}
	refused := func(what, name string, was inode, flags int) {
		t.Helper()
		if f, err := reopen(root, name, was, flags); err == nil {
			f.Close()
			t.Fatalf("%s was opened", what)
		}
	}
	must(t, os.Rename(at("file"), at("kept")), os.Rename(at("sub"), at("keptsub"))) // their inodes stay in use
	must(t, os.Symlink(filepath.Join(outside, "shadow"), at("file")), os.Symlink(outside, at("sub")))
	refused("a link in a file's place", "file", file, syscall.O_NONBLOCK)
	refused("a link in a directory's place", "sub", sub, syscall.O_DIRECTORY)
	must(t, os.Remove(at("file")), os.Link(filepath.Join(outside, "shadow"), at("file")))
	refused("another file", "file", file, syscall.O_NONBLOCK)
	must(t, os.Remove(at("file")), syscall.Mkfifo(at("file"), 0o600))
	refused("a pipe", "file", file, syscall.O_NONBLOCK)
}

func TestDockerArchiveLeavesOutWhatIsNotAFile(t *testing.T) {
	needRoot(t)
	dir, _ := volume(t)
	at := func(name string) string { return filepath.Join(dir, name) }
	must(t, syscall.Mkfifo(at("pipe"), 0o600), syscall.Mknod(at("socket"), syscall.S_IFSOCK|0o600, 0))
	must(t, syscall.Mknod(at("null"), syscall.S_IFCHR|0o666, 1<<8|3), syscall.Mknod(at("disk"), syscall.S_IFBLK|0o600, 8<<8),
		syscall.Mknod(at("block0"), syscall.S_IFBLK|0o600, 0))
	must(t, os.Mkdir(at("mounted"), 0o755))
	if err := syscall.Mount("tmpfs", at("mounted"), "tmpfs", 0, ""); err != nil {
		t.Fatalf("this case needs CAP_SYS_ADMIN: %v", err)
	}
	t.Cleanup(func() { syscall.Unmount(at("mounted"), syscall.MNT_DETACH) })
	write(t, at("mounted/shadow"), secret)
	for _, name := range []string{dockerMarker, reservedPrefix + "restoring/half", "sub/" + dockerMarker} {
		write(t, at(name), "x")
	}
	a, stats := archiveOf(t, dir)
	a.has(t, "sub/", "sub/"+dockerMarker) // bex's names are its own at the root only
	if stats.Pipes != 2 || stats.Devices != 3 || stats.Foreign != 1 {
		t.Fatalf("stats: %+v", stats)
	}
}

func TestDockerArchiveKeepsOddNames(t *testing.T) {
	dir, _ := volume(t)
	odd := []string{"-rf", "..name", "a\nb", "a\\b", strings.Repeat("n", 255), "caf\xe9", "é=1"}
	for _, name := range odd {
		write(t, filepath.Join(dir, name), name)
	}
	long := strings.Repeat(strings.Repeat("d", 200)+"/", 20)
	write(t, filepath.Join(dir, long, "deep"), "deep")
	a, _ := archiveOf(t, dir)
	for _, name := range odd {
		if string(a.entries[name].body) != name {
			t.Errorf("%q: %+v", name, a.entries[name])
		}
	}
	if string(a.entries[long+"deep"].body) != "deep" {
		t.Error("a path of 4,000 bytes was lost")
	}
}

func TestDockerArchiveSkipsHoles(t *testing.T) {
	dir, _ := volume(t)
	path := filepath.Join(dir, "disk.img")
	file, err := os.Create(path)
	must(t, err)
	defer file.Close()
	const size = 100 << 30
	must(t, file.Truncate(size))
	_, err = file.WriteAt([]byte("middle"), 50<<30)
	must(t, err)
	must(t, os.Truncate(func() string { p := filepath.Join(dir, "empty.img"); write(t, p, ""); return p }(), size))

	a, stats := archiveOf(t, dir)
	disk := a.entries["disk.img"]
	if disk.PAXRecords[recordSparseSize] != strconv.Itoa(size) || stats.DataBytes > 1<<20 {
		t.Fatalf("size %q, %d bytes archived", disk.PAXRecords[recordSparseSize], stats.DataBytes)
	}
	offset, length := binary.BigEndian.Uint64(disk.body), binary.BigEndian.Uint64(disk.body[8:])
	if int(length) != len(disk.body)-segmentHeaderBytes || !bytes.HasPrefix(disk.body[segmentHeaderBytes+(50<<30)-offset:], []byte("middle")) {
		t.Fatalf("segment %d+%d in a body of %d bytes", offset, length, len(disk.body))
	}
	if e := a.entries["empty.img"]; e.PAXRecords[recordSparseSize] != strconv.Itoa(size) || len(e.body) != 0 {
		t.Fatalf("empty.img: %q, %d bytes", e.PAXRecords, len(e.body))
	}
}

func TestDockerArchiveStopsAtEachBound(t *testing.T) {
	const roomy = 1 << 20
	for name, tc := range map[string]struct {
		set  func(*archiveBounds)
		make func(t *testing.T, dir string)
	}{
		"data": {func(b *archiveBounds) { b.dataBytes = 9 }, func(t *testing.T, dir string) {
			write(t, dir+"/a", "12345")
			write(t, dir+"/b", "12345")
		}},
		"data with holes": {func(b *archiveBounds) { b.dataBytes = 4000 }, func(t *testing.T, dir string) {
			write(t, dir+"/a", "12345")
			must(t, os.Truncate(dir+"/a", roomy))
		}},
		"entries": {func(b *archiveBounds) { b.entries = 3 }, func(t *testing.T, dir string) {
			for _, name := range []string{"a", "b", "c"} {
				must(t, os.Symlink("x", dir+"/"+name))
			}
		}},
		"entries below": {func(b *archiveBounds) { b.entries = 3 }, func(t *testing.T, dir string) {
			must(t, os.MkdirAll(dir+"/a/b/c", 0o755))
		}},
		"depth": {func(b *archiveBounds) { b.depth = 2 }, func(t *testing.T, dir string) { must(t, os.MkdirAll(dir+"/a/b/c", 0o755)) }},
		"path":  {func(b *archiveBounds) { b.pathBytes = 8 }, func(t *testing.T, dir string) { must(t, os.MkdirAll(dir+"/1234/5678", 0o755)) }},
		"held names": {func(b *archiveBounds) { b.heldBytes = 100 }, func(t *testing.T, dir string) {
			for i := range 6 {
				must(t, os.Symlink("x", fmt.Sprintf("%s/%d", dir, i)))
			}
		}},
		"held links": {func(b *archiveBounds) { b.heldBytes = 180 }, func(t *testing.T, dir string) {
			for _, name := range []string{"a", "b"} { // 34 bytes of names, then 65 a file
				write(t, dir+"/"+name, "x")
				must(t, os.Link(dir+"/"+name, filepath.Join(filepath.Dir(dir), name)))
			}
			write(t, dir+"/c", "x")
			must(t, os.Link(dir+"/c", dir+"/d"))
		}},
		"attributes": {func(b *archiveBounds) { b.attrBytes = 64 }, func(t *testing.T, dir string) {
			write(t, dir+"/a", "x")
			setxattr(t, dir+"/a", "user.a", bytes.Repeat([]byte("v"), 30))
			setxattr(t, dir+"/a", "user.b", bytes.Repeat([]byte("v"), 30))
		}},
		"one attribute": {func(b *archiveBounds) { b.attrBytes = 64 }, func(t *testing.T, dir string) {
			write(t, dir+"/a", "x")
			setxattr(t, dir+"/a", "user.a", bytes.Repeat([]byte("v"), 65))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			dir, _ := volume(t)
			tc.make(t, dir)
			bounds := defaultArchiveBounds
			if _, err := archiveVolume(open(t, dir), io.Discard, bounds); err != nil {
				t.Fatalf("within the bounds: %v", err)
			}
			tc.set(&bounds)
			_, err := archiveVolume(open(t, dir), io.Discard, bounds)
			if !errors.Is(err, errBound) {
				t.Fatalf("past the bound: %v", err)
			}
			if strings.Contains(err.Error(), dir) {
				t.Fatalf("the error names a file: %v", err)
			}
		})
	}
}

func TestDockerLayerIsOneFixedDirectoryAndFile(t *testing.T) {
	dir, _ := volume(t)
	for i := range 300 {
		write(t, fmt.Sprintf("%s/%03d", dir, i), strings.Repeat(strconv.Itoa(i), 5000))
	}
	bounds := defaultArchiveBounds
	bounds.blockBytes = 64 << 10 // many members
	scratch := t.TempDir()
	layer, err := buildDockerLayer(open(t, dir), scratch, bounds)
	must(t, err)
	defer layer.Close()
	must(t, layer.hash())
	if left, err := os.ReadDir(scratch); err != nil || len(left) != 0 {
		t.Fatalf("the archive has a name on the node: %v %v", left, err)
	}
	blob, err := io.ReadAll(io.NewSectionReader(layer.file, 0, 1<<40))
	must(t, err)
	if int64(len(blob)) != layer.size || sha256Digest(blob) != layer.digest || !isDockerLayer(blob[:layerHeaderBytes], layer.size) {
		t.Fatalf("%d bytes, %s; the layer says %d, %s", len(blob), sha256Digest(blob), layer.size, layer.digest)
	}

	tr := tar.NewReader(bytes.NewReader(blob))
	folder, err := tr.Next()
	must(t, err)
	if folder.Name != ".bex/" || folder.Typeflag != tar.TypeDir || folder.Mode != 0o700 || folder.Uid != 0 || folder.Gid != 0 {
		t.Fatalf("the first entry: %+v", folder)
	}
	file, err := tr.Next()
	must(t, err)
	if file.Name != ".bex/docker.tar.gz" || file.Typeflag != tar.TypeReg || file.Mode != 0o600 || file.Uid != 0 || file.Gid != 0 {
		t.Fatalf("the second entry: %+v", file)
	}
	gz, err := gzip.NewReader(tr)
	must(t, err)
	a := readArchive(t, gz)
	if len(a.names) != 301 || string(a.entries["299"].body) != strings.Repeat("299", 5000) {
		t.Fatalf("%d entries came back", len(a.names))
	}
	if extra, err := tr.Next(); err != io.EOF {
		t.Fatalf("a third entry: %+v, %v", extra, err)
	}

	again, err := buildDockerLayer(open(t, dir), scratch, bounds)
	must(t, err)
	defer again.Close()
	must(t, again.hash())
	if again.digest != layer.digest {
		t.Fatal("the same volume gave another blob, so a second attempt would send it again")
	}
}

func TestDockerLayerIsKnownByItsBytes(t *testing.T) {
	head, err := layerHeader(1000)
	must(t, err)
	if !isDockerLayer(head, layerSize(1000)) {
		t.Fatal("a layer is not known")
	}
	forged := func(change func(*tar.Header)) []byte {
		var out bytes.Buffer
		tw := tar.NewWriter(&out)
		must(t, tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: layerDirName, Mode: 0o700, Format: tar.FormatGNU, ModTime: time.Unix(0, 0)}))
		header := &tar.Header{Typeflag: tar.TypeReg, Name: layerFileName, Mode: 0o600, Size: 1000, Format: tar.FormatGNU, ModTime: time.Unix(0, 0)}
		change(header)
		must(t, tw.WriteHeader(header))
		return out.Bytes()
	}
	for name, tc := range map[string]struct {
		head []byte
		size int64
	}{
		"more after the file": {head, layerSize(1000) + tarBlockBytes},
		"another file":        {forged(func(h *tar.Header) { h.Name = ".bex/other" }), layerSize(1000)},
		"another mode":        {forged(func(h *tar.Header) { h.Mode = 0o4755 }), layerSize(1000)},
		"a short blob":        {head[:512], 512},
		"no tar":              {make([]byte, layerHeaderBytes), layerSize(1000)},
	} {
		if isDockerLayer(tc.head, tc.size) {
			t.Errorf("%s: taken for a layer of Docker's data", name)
		}
	}
}

func TestDockerLayerLeavesTheNodeItsDisk(t *testing.T) {
	old := freeDisk
	t.Cleanup(func() { freeDisk = old })
	dir, _ := volume(t)
	noise := make([]byte, 1<<20)
	for i := range noise { // does not compress
		noise[i] = byte(uint32(i*2654435761) >> 13 * 31)
	}
	for i := range 4 {
		write(t, fmt.Sprintf("%s/%d", dir, i), string(noise))
	}
	scratch := t.TempDir()
	looks := 0
	freeDisk = func(*os.File) (uint64, uint64, error) {
		looks++
		if looks > 3 {
			return 14, 100 * 100, nil
		}
		return 90 * 100, 100 * 100, nil
	}
	bounds := defaultArchiveBounds
	bounds.diskEvery, bounds.blockBytes = 1<<10, 64<<10
	if _, err := buildDockerLayer(open(t, dir), scratch, bounds); !errors.Is(err, errNodeDisk) {
		t.Fatalf("a disk that fills up: %v", err)
	}
	freeDisk = func(*os.File) (uint64, uint64, error) { return 14, 100, nil }
	if _, err := buildDockerLayer(open(t, dir), scratch, bounds); !errors.Is(err, errNodeDisk) {
		t.Fatalf("a full disk: %v", err)
	}
	if left, err := os.ReadDir(scratch); err != nil || len(left) != 0 {
		t.Fatalf("left on the node: %v %v", left, err)
	}
}
