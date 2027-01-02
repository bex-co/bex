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

package disksnapshot

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"io"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"filippo.io/age"
)

// testKey is the object the tests' snapshots are written as.
const testKey = "tea-1/app/a.tar.gz.age"

func newKeypair(t *testing.T) (recipient, identity string) {
	t.Helper()
	key, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return key.Recipient().String(), key.String()
}

func headerOf(archive []byte) ([]byte, error) { return age.ExtractHeader(bytes.NewReader(archive)) }

// fileKeyOf opens archive's header with identity, as the operator does before a
// restore.
func fileKeyOf(t *testing.T, archive []byte, identity string) []byte {
	t.Helper()
	header, err := headerOf(archive)
	if err != nil {
		t.Fatalf("extract header: %v", err)
	}
	opened, err := OpenHeader(header, identity, testKey)
	if err != nil {
		t.Fatalf("open header: %v", err)
	}
	return opened.FileKey
}

// tree writes a directory shape and returns it. The shapes here are the ones a
// real tenant volume has: nested directories, an empty file, a large binary
// file that crosses buffer boundaries, unusual permissions, and a symlink.
func tree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "app.conf"), []byte("key = value\n"), 0o644)
	mustWrite(t, filepath.Join(root, "nested", "deep", "data.json"), []byte(`{"a":1}`), 0o600)
	mustWrite(t, filepath.Join(root, "empty"), nil, 0o644)

	big := make([]byte, 1<<20) // 1 MiB of incompressible bytes
	if _, err := rand.Read(big); err != nil {
		t.Fatalf("random: %v", err)
	}
	mustWrite(t, filepath.Join(root, "blob.bin"), big, 0o644)

	if err := os.Symlink("app.conf", filepath.Join(root, "current.conf")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "emptydir"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	return root
}

func mustWrite(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// snapshot returns a directory's contents as a comparable map, so a round trip
// can be asserted on content and mode rather than on "no error".
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == "." {
			return err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			out[rel] = "symlink->" + link
		case info.IsDir():
			out[rel] = "dir"
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[rel] = string(data) + "|" + info.Mode().Perm().String()
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return out
}

// The defining test: whatever was on the volume comes back byte for byte, with
// its permissions and symlinks, through a real encrypted stream.
func TestRoundTripRestoresTheTreeExactly(t *testing.T) {
	recipient, identity := newKeypair(t)
	src := tree(t)
	want := snapshot(t, src)

	var archive bytes.Buffer
	if err := Backup(src, &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	dst := t.TempDir()
	if err := Restore(dst, bytes.NewReader(archive.Bytes()), fileKeyOf(t, archive.Bytes(), identity)); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	got := snapshot(t, dst)
	if len(got) != len(want) {
		t.Fatalf("restored %d entries, want %d\n got: %v\nwant: %v", len(got), len(want), keys(got), keys(want))
	}
	for name, wantEntry := range want {
		if got[name] != wantEntry {
			t.Errorf("%s: restored %q, want %q", name, got[name], wantEntry)
		}
	}
}

// tarEntry is one member of a decoded snapshot — its type and, for a regular
// file or symlink, the bytes/target the archive carries for it.
type tarEntry struct {
	typeflag byte
	body     string
	linkname string
}

// readArchive decrypts, ungzips, and untars a Backup stream into a name->entry
// map, so a test can assert on what the snapshot actually contains rather than
// only that a round trip succeeded.
func readArchive(t *testing.T, raw []byte, identity string) map[string]tarEntry {
	t.Helper()
	key, err := age.ParseX25519Identity(strings.TrimSpace(identity))
	if err != nil {
		t.Fatalf("parse identity: %v", err)
	}
	decrypted, err := age.Decrypt(bytes.NewReader(raw), key)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	gz, err := gzip.NewReader(decrypted)
	if err != nil {
		t.Fatalf("gzip: %v", err)
	}
	defer func() { _ = gz.Close() }()
	out := map[string]tarEntry{}
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read archive: %v", err)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			t.Fatalf("read %s: %v", header.Name, err)
		}
		out[header.Name] = tarEntry{typeflag: header.Typeflag, body: string(body), linkname: header.Linkname}
	}
	return out
}

// A symlink whose target lies OUTSIDE the volume — the shape a tenant would use
// to point at /proc/self/environ and capture the backup process's own S3
// credential (codex finding-3) — must be archived as a symlink, never followed
// and copied, so the target's bytes never enter the snapshot.
func TestBackupNeverFollowsSymlinksOutOfTheVolume(t *testing.T) {
	recipient, identity := newKeypair(t)

	secretDir := t.TempDir()
	secret := "AWS_SECRET_ACCESS_KEY=super-secret-do-not-capture"
	mustWrite(t, filepath.Join(secretDir, "environ"), []byte(secret), 0o600)

	volume := t.TempDir()
	mustWrite(t, filepath.Join(volume, "app.conf"), []byte("key = value\n"), 0o644)
	target := filepath.Join(secretDir, "environ")
	if err := os.Symlink(target, filepath.Join(volume, "leak")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	var archive bytes.Buffer
	if err := Backup(volume, &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v", err)
	}

	entries := readArchive(t, archive.Bytes(), identity)
	leak, ok := entries["leak"]
	if !ok {
		t.Fatal("the symlink entry is missing from the snapshot")
	}
	if leak.typeflag != tar.TypeSymlink {
		t.Fatalf("leak archived as typeflag %q, want a symlink (%q)", leak.typeflag, tar.TypeSymlink)
	}
	if leak.linkname != target {
		t.Errorf("leak linkname = %q, want %q", leak.linkname, target)
	}
	for name, entry := range entries {
		if strings.Contains(entry.body, secret) {
			t.Fatalf("entry %q captured the out-of-volume secret contents", name)
		}
	}

	// A full round trip restores it as a symlink, not the secret file's contents.
	dst := t.TempDir()
	if err := Restore(dst, bytes.NewReader(archive.Bytes()), fileKeyOf(t, archive.Bytes(), identity)); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	fi, err := os.Lstat(filepath.Join(dst, "leak"))
	if err != nil {
		t.Fatalf("lstat restored link: %v", err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("restored entry is not a symlink; the target was followed")
	}
}

func TestExtractTreeRejectsEscapingSymlinkTargets(t *testing.T) {
	for _, link := range []string{"/etc", "../outside"} {
		t.Run(link, func(t *testing.T) {
			var raw bytes.Buffer
			archive := tar.NewWriter(&raw)
			if err := archive.WriteHeader(&tar.Header{
				Name: "link", Linkname: link, Typeflag: tar.TypeSymlink, Mode: 0o777,
			}); err != nil {
				t.Fatalf("write symlink header: %v", err)
			}
			body := []byte("must stay contained")
			if err := archive.WriteHeader(&tar.Header{Name: "link/passwd", Typeflag: tar.TypeReg, Mode: 0o600, Size: int64(len(body))}); err != nil {
				t.Fatalf("write file header: %v", err)
			}
			if _, err := archive.Write(body); err != nil {
				t.Fatalf("write body: %v", err)
			}
			if err := archive.Close(); err != nil {
				t.Fatalf("close archive: %v", err)
			}

			root := t.TempDir()
			if err := extractTree(tar.NewReader(bytes.NewReader(raw.Bytes())), root); err == nil {
				t.Fatalf("extractTree accepted escaping link target %q", link)
			}
		})
	}
}

// os.Root does not validate a symlink's target when the link is created: a link
// to "/etc" or "../outside" is restored as the link it was archived as. What
// holds the line is that nothing is ever followed through it: a write by way of
// the link is refused, and nothing is created outside the volume.
func TestExtractTreeRestoresAnEscapingLinkButNeverFollowsIt(t *testing.T) {
	for _, link := range []string{"/etc", "../outside"} {
		t.Run(link, func(t *testing.T) {
			tree := func(entries ...*tar.Header) *tar.Reader {
				var raw bytes.Buffer
				archive := tar.NewWriter(&raw)
				for _, header := range entries {
					// Owned by whoever runs the test, so restoring the owner needs no privilege.
					header.Uid, header.Gid = os.Getuid(), os.Getgid()
					if err := archive.WriteHeader(header); err != nil {
						t.Fatal(err)
					}
					if header.Typeflag == tar.TypeReg {
						if _, err := archive.Write(make([]byte, header.Size)); err != nil {
							t.Fatal(err)
						}
					}
				}
				if err := archive.Close(); err != nil {
					t.Fatal(err)
				}
				return tar.NewReader(bytes.NewReader(raw.Bytes()))
			}
			parent := t.TempDir()
			root := filepath.Join(parent, "volume")
			if err := os.Mkdir(root, 0o755); err != nil {
				t.Fatal(err)
			}

			linkHeader := &tar.Header{Name: "link", Linkname: link, Typeflag: tar.TypeSymlink, Mode: 0o777}
			if err := extractTree(tree(linkHeader), root); err != nil {
				t.Fatalf("the link alone was refused: %v", err)
			}
			if got, err := os.Readlink(filepath.Join(root, "link")); err != nil || got != link {
				t.Fatalf("Readlink = %q, %v, want the archived target %q", got, err, link)
			}

			through := &tar.Header{Name: "link/planted", Typeflag: tar.TypeReg, Mode: 0o600, Size: 4}
			if err := extractTree(tree(through), root); err == nil {
				t.Fatal("a write through the escaping link was accepted")
			}
			if _, err := os.Stat(filepath.Join(parent, "outside", "planted")); err == nil {
				t.Fatal("a file was created outside the volume")
			}
		})
	}
}

// Restore discards post-snapshot writes — that is Render's documented behavior
// and the reason it warns before running one.
func TestRestoreDiscardsEverythingWrittenAfterTheSnapshot(t *testing.T) {
	recipient, identity := newKeypair(t)
	volume := tree(t)
	var archive bytes.Buffer
	if err := Backup(volume, &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v", err)
	}

	// The tenant keeps working after the snapshot: a new file, an edit, a delete.
	mustWrite(t, filepath.Join(volume, "written-later.txt"), []byte("new"), 0o644)
	mustWrite(t, filepath.Join(volume, "app.conf"), []byte("edited\n"), 0o644)
	if err := os.RemoveAll(filepath.Join(volume, "nested")); err != nil {
		t.Fatalf("remove: %v", err)
	}

	if err := Restore(volume, bytes.NewReader(archive.Bytes()), fileKeyOf(t, archive.Bytes(), identity)); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	if _, err := os.Stat(filepath.Join(volume, "written-later.txt")); !os.IsNotExist(err) {
		t.Error("a file created after the snapshot survived the restore")
	}
	data, err := os.ReadFile(filepath.Join(volume, "app.conf"))
	if err != nil || string(data) != "key = value\n" {
		t.Errorf("app.conf = %q (%v), want the snapshot's contents back", data, err)
	}
	if _, err := os.Stat(filepath.Join(volume, "nested", "deep", "data.json")); err != nil {
		t.Errorf("a directory deleted after the snapshot was not restored: %v", err)
	}
}

// Restoring in place must not remove the mount point itself; deleting it would
// detach the volume from under the pod.
func TestRestoreKeepsTheMountPointItself(t *testing.T) {
	recipient, identity := newKeypair(t)
	src := tree(t)
	var archive bytes.Buffer
	if err := Backup(src, &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v", err)
	}

	volume := t.TempDir()
	before, err := os.Stat(volume)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if err := Restore(volume, bytes.NewReader(archive.Bytes()), fileKeyOf(t, archive.Bytes(), identity)); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	after, err := os.Stat(volume)
	if err != nil {
		t.Fatalf("mount point is gone after restore: %v", err)
	}
	if !os.SameFile(before, after) {
		t.Error("the mount point was recreated rather than emptied; the volume would be detached")
	}
}

// A snapshot is tenant-controlled data. A crafted path must not let a restore
// write outside the volume it is restoring.
func TestRestoreRefusesPathsThatEscapeTheDisk(t *testing.T) {
	recipient, identity := newKeypair(t)
	for _, name := range []string{"../escaped", "../../etc/passwd", "/etc/passwd", "nested/../../escaped"} {
		t.Run(name, func(t *testing.T) {
			var archive bytes.Buffer
			writeHostileArchive(t, &archive, recipient, name)

			volume := t.TempDir()
			err := Restore(volume, bytes.NewReader(archive.Bytes()), fileKeyOf(t, archive.Bytes(), identity))
			if err == nil {
				t.Fatalf("Restore accepted %q", name)
			}
			if !strings.Contains(err.Error(), "escapes the disk") {
				t.Fatalf("error = %v, want an escape refusal", err)
			}
		})
	}
}

func writeHostileArchive(t *testing.T, w io.Writer, recipient, name string) {
	t.Helper()
	id, err := age.ParseX25519Recipient(recipient)
	if err != nil {
		t.Fatalf("recipient: %v", err)
	}
	encrypted, err := age.Encrypt(w, id)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	gz := gzip.NewWriter(encrypted)
	archive := tar.NewWriter(gz)
	body := []byte("owned")
	if err := archive.WriteHeader(&tar.Header{
		Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg,
	}); err != nil {
		t.Fatalf("header: %v", err)
	}
	if _, err := archive.Write(body); err != nil {
		t.Fatalf("write: %v", err)
	}
	for _, closer := range []io.Closer{archive, gz, encrypted} {
		if err := closer.Close(); err != nil {
			t.Fatalf("close: %v", err)
		}
	}
}

// A file key opens its own snapshot and no other, even one of the same disk
// under the same private key, and it fails loudly rather than producing an
// empty volume: a restore that "succeeds" by wiping and extracting nothing is
// data loss.
func TestRestoreWithAnotherSnapshotsKeyFailsBeforeTouchingTheVolume(t *testing.T) {
	recipient, identity := newKeypair(t)
	src := tree(t)
	var archive, other bytes.Buffer
	for _, w := range []*bytes.Buffer{&archive, &other} {
		if err := Backup(src, w, recipient, testKey); err != nil {
			t.Fatalf("Backup: %v", err)
		}
	}
	fileKey := fileKeyOf(t, archive.Bytes(), identity)

	volume := tree(t)
	before := snapshot(t, volume)
	if err := Restore(volume, bytes.NewReader(other.Bytes()), fileKey); err == nil {
		t.Fatal("Restore opened a snapshot with another snapshot's key")
	}
	if got := snapshot(t, volume); !maps.Equal(got, before) {
		t.Fatalf("a failed decrypt changed the volume: %d entries left of %d", len(got), len(before))
	}
	if err := Restore(volume, bytes.NewReader(archive.Bytes()), fileKey); err != nil {
		t.Fatalf("Restore with the snapshot's own key: %v", err)
	}
}

// Truncation is the failure mode a streamed backup has to be honest about: a
// cut-off object must not restore as a partial volume that looks complete.
func TestRestoreRejectsATruncatedSnapshot(t *testing.T) {
	recipient, identity := newKeypair(t)
	src := tree(t)
	var archive bytes.Buffer
	if err := Backup(src, &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	truncated := archive.Bytes()[:archive.Len()/2]

	if err := Restore(t.TempDir(), bytes.NewReader(truncated), fileKeyOf(t, truncated, identity)); err == nil {
		t.Fatal("Restore accepted a truncated snapshot")
	}
}

func TestBackupRefusesAnInvalidRecipient(t *testing.T) {
	if err := Backup(t.TempDir(), io.Discard, "not-an-age-key", testKey); err == nil {
		t.Fatal("Backup accepted an invalid recipient; the snapshot would be unencrypted or unreadable")
	}
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// A live application deletes files while the snapshot walks its volume
// (ClickHouse merges and drops data parts continuously). An entry that vanishes
// between the directory listing and its read is skipped, not fatal, and the
// rest of the tree is still captured (w6/089).
func TestBackupSkipsEntriesThatVanishMidWalk(t *testing.T) {
	recipient, identity := newKeypair(t)
	volume := t.TempDir()
	mustWrite(t, filepath.Join(volume, "keep.txt"), []byte("kept"), 0o644)
	mustWrite(t, filepath.Join(volume, "merged.bin"), []byte("gone"), 0o644)
	mustWrite(t, filepath.Join(volume, "part_1", "data.bin"), []byte("gone too"), 0o644)
	mustWrite(t, filepath.Join(volume, "store", "part_2", "data.bin"), []byte("dropped dir"), 0o644)
	mustWrite(t, filepath.Join(volume, "store", "stable.bin"), []byte("stable"), 0o644)
	if err := os.Symlink("keep.txt", filepath.Join(volume, "link")); err != nil {
		t.Fatal(err)
	}

	// After each directory is listed, delete the entries a merge would drop:
	// a file, a symlink, a whole directory, and one nested a level down.
	testHookAfterReadDir = func(dir string) {
		switch dir {
		case ".":
			for _, name := range []string{"merged.bin", "link", "part_1"} {
				if err := os.RemoveAll(filepath.Join(volume, name)); err != nil {
					t.Error(err)
				}
			}
		case "store":
			if err := os.RemoveAll(filepath.Join(volume, "store", "part_2")); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(func() { testHookAfterReadDir = nil })

	var archive bytes.Buffer
	if err := Backup(volume, &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v (a vanished entry must not fail the snapshot)", err)
	}
	entries := readArchive(t, archive.Bytes(), identity)
	for _, name := range []string{"keep.txt", "store/stable.bin"} {
		if _, ok := entries[name]; !ok {
			t.Errorf("%s missing: a vanished sibling must not drop the rest of the tree", name)
		}
	}
	for _, name := range []string{"merged.bin", "link", "part_1", "part_1/data.bin", "store/part_2", "store/part_2/data.bin"} {
		if _, ok := entries[name]; ok {
			t.Errorf("%s was archived although it vanished before it was read", name)
		}
	}
}

// A database can leave its Unix socket on its disk, and archive/tar has no form
// for one. The socket is left out and everything beside it is restored.
func TestBackupLeavesOutASocketAndRestoresTheRest(t *testing.T) {
	recipient, identity := newKeypair(t)
	volume := tree(t)
	want := snapshot(t, volume)
	// Relative names, because a socket's path has room for about 100 bytes.
	t.Chdir(volume)
	for _, name := range []string{"a.sock", filepath.Join("nested", "mysqld.sock")} {
		listener, err := net.Listen("unix", name)
		if err != nil {
			t.Fatalf("listen on %s: %v", name, err)
		}
		t.Cleanup(func() { _ = listener.Close() })
	}

	var archive bytes.Buffer
	if err := Backup(volume, &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v (a socket must not fail the snapshot)", err)
	}
	dst := t.TempDir()
	if err := Restore(dst, bytes.NewReader(archive.Bytes()), fileKeyOf(t, archive.Bytes(), identity)); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got := snapshot(t, dst); !maps.Equal(got, want) {
		t.Errorf("restored %v, want everything but the sockets: %v", keys(got), keys(want))
	}
}

// A listed file or directory can be a FIFO by the time it is opened, and an
// open that waits for a writer would hold the Job until its deadline. The file
// is archived as what it now is, with no bytes; the directory cannot be listed.
func TestAFIFOInPlaceOfAListedEntryNeverBlocks(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "swapped"), 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("open root: %v", err)
	}
	t.Cleanup(func() { _ = root.Close() })

	// archived runs one step of the walk on the FIFO and returns the archive.
	archived := func(t *testing.T, step func(*tar.Writer, *os.Root, string) error) (*tar.Reader, error) {
		t.Helper()
		var raw bytes.Buffer
		archive := tar.NewWriter(&raw)
		done := make(chan error, 1)
		go func() { done <- step(archive, root, "swapped") }()
		select {
		case err := <-done:
			if closeErr := archive.Close(); closeErr != nil {
				t.Fatalf("close archive: %v", closeErr)
			}
			return tar.NewReader(&raw), err
		case <-time.After(10 * time.Second):
			t.Fatal("still waiting for the FIFO's writer after 10 s")
			return nil, nil
		}
	}

	t.Run("file", func(t *testing.T) {
		archive, err := archived(t, writeRegularFile)
		if err != nil {
			t.Fatalf("writeRegularFile: %v", err)
		}
		header, err := archive.Next()
		if err != nil {
			t.Fatalf("read archive: %v", err)
		}
		if header.Name != "swapped" || header.Typeflag != tar.TypeFifo || header.Size != 0 {
			t.Errorf("archived %q as type %q with %d bytes, want an empty FIFO", header.Name, header.Typeflag, header.Size)
		}
	})
	t.Run("directory", func(t *testing.T) {
		if _, err := archived(t, walkTree); err == nil {
			t.Error("a FIFO was listed as a directory")
		}
	})
}

// A restore gives every entry its archived owner and exact mode. The restore
// Job runs as root, and before this every file came back root-owned with
// umask-trimmed modes, so ClickHouse (uid 101) could not write its own data
// directory after a production restore (w6/089).
func TestRestoreReappliesArchivedOwnerAndMode(t *testing.T) {
	type chown struct {
		name     string
		uid, gid int
	}
	var calls []chown
	lchownEntry = func(_ *os.Root, name string, uid, gid int) error {
		calls = append(calls, chown{name, uid, gid})
		return nil
	}
	t.Cleanup(func() {
		lchownEntry = func(root *os.Root, name string, uid, gid int) error { return root.Lchown(name, uid, gid) }
	})

	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	for _, h := range []*tar.Header{
		{Name: "data", Typeflag: tar.TypeDir, Mode: 0o2750, Uid: 101, Gid: 101},
		{Name: "data/part.bin", Typeflag: tar.TypeReg, Mode: 0o640, Uid: 101, Gid: 102, Size: 4},
		{Name: "tool", Typeflag: tar.TypeReg, Mode: 0o4755, Uid: 0, Gid: 0, Size: 4},
		{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "data", Uid: 101, Gid: 101},
	} {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := tw.Write([]byte("abcd")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := extractTree(tar.NewReader(&raw), root); err != nil {
		t.Fatalf("extractTree: %v", err)
	}

	want := []chown{{"data", 101, 101}, {filepath.Join("data", "part.bin"), 101, 102}, {"tool", 0, 0}, {"link", 101, 101}}
	if len(calls) != len(want) {
		t.Fatalf("chown calls = %+v, want %+v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("chown %d = %+v, want %+v", i, calls[i], want[i])
		}
	}
	for name, mode := range map[string]os.FileMode{
		"data":          0o750 | os.ModeDir | os.ModeSetgid,
		"data/part.bin": 0o640,
		"tool":          0o755 | os.ModeSetuid,
	} {
		info, err := os.Lstat(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode() != mode {
			t.Errorf("%s mode = %v, want %v (exact, not umask-trimmed)", name, info.Mode(), mode)
		}
	}
	if info, err := os.Lstat(filepath.Join(root, "link")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link = %v, %v; want a symlink", info, err)
	}
}
