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

package sfsstore

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"
)

const (
	wsA  = "tea-aaaaaaaaaaaaaaaaaaaa"
	wsB  = "tea-bbbbbbbbbbbbbbbbbbbb"
	wsC  = "tea-cccccccccccccccccccc"
	sfs1 = "sfs-1111111111111111111a"
	sfs2 = "sfs-2222222222222222222b"
	sfs3 = "sfs-3333333333333333333c"
	mib  = uint64(1) << 20
	gib  = uint64(1) << 30
)

// testFileLimit is a workspace's file limit in the tests that do not reach it.
const testFileLimit = 1_000_000

// fakeKernel keeps project ids by inode, so a renamed directory keeps its own,
// and usage and limits by project, as XFS would, and records every limit
// written.
type fakeKernel struct {
	mu       sync.Mutex
	projects map[uint64]uint32
	used     map[uint32]Amount
	limits   map[uint32]Amount
	writes   []limitWrite
	fail     error
	// inherit is the project a directory starts with when it is made, as
	// under a parent carrying FS_XFLAG_PROJINHERIT.
	inherit map[string]uint32
}

type limitWrite struct {
	project uint32
	limit   Amount
}

func newFakeKernel() *fakeKernel {
	return &fakeKernel{projects: map[uint64]uint32{}, used: map[uint32]Amount{}, limits: map[uint32]Amount{}}
}

func inode(dir string) (uint64, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return 0, err
	}
	return info.Sys().(*syscall.Stat_t).Ino, nil
}

func (k *fakeKernel) ProjectID(dir string) (uint32, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	ino, err := inode(dir)
	if err != nil {
		return 0, err
	}
	if id, ok := k.projects[ino]; ok {
		return id, nil
	}
	return k.inherit[dir], nil
}

func (k *fakeKernel) SetProject(dir string, id uint32) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fail != nil {
		return k.fail
	}
	ino, err := inode(dir)
	if err != nil {
		return err
	}
	k.projects[ino] = id
	return nil
}

func (k *fakeKernel) Quota(id uint32) (used, limit Amount, err error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.used[id], k.limits[id], nil
}

func (k *fakeKernel) SetLimit(id uint32, limit Amount) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := checkLimit(id, limit); err != nil {
		return err
	}
	if k.fail != nil {
		return k.fail
	}
	if limit == (Amount{}) {
		// The directory is gone, and its inode may come back as another's.
		maps.DeleteFunc(k.projects, func(_ uint64, project uint32) bool { return project == id })
	}
	k.limits[id] = limit
	k.writes = append(k.writes, limitWrite{id, limit})
	return nil
}

// use charges an SFS's project with n bytes, as writes into it would.
func (k *fakeKernel) use(t *testing.T, s *Store, ws, sfs string, n uint64) {
	t.Helper()
	k.charge(k.project(t, s, ws, sfs), Amount{Bytes: n})
}

func (k *fakeKernel) charge(project uint32, used Amount) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.used[project] = used
}

func (k *fakeKernel) limit(project uint32) Amount {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.limits[project]
}

func (k *fakeKernel) project(t *testing.T, s *Store, ws, sfs string) uint32 {
	t.Helper()
	dir, err := s.filesystemDir(ws, sfs)
	if err != nil {
		t.Fatal(err)
	}
	id, err := k.ProjectID(dir)
	if err != nil || id == 0 {
		t.Fatalf("%s has project %d (%v)", dir, id, err)
	}
	return id
}

func (k *fakeKernel) writeCount() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.writes)
}

func quietLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func newTestStore(t *testing.T, kernel Kernel, filesystemLimit, workspaceLimit uint64) *Store {
	t.Helper()
	return openTestStore(t, t.TempDir(), kernel, filesystemLimit, workspaceLimit)
}

// openTestStore opens root as a restarted agent does.
func openTestStore(t *testing.T, root string, kernel Kernel, filesystemLimit, workspaceLimit uint64) *Store {
	t.Helper()
	s, err := New(Config{
		Root: root, FilesystemLimit: filesystemLimit, WorkspaceLimit: workspaceLimit, WorkspaceFileLimit: testFileLimit,
		Kernel: kernel, Logger: quietLogger(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// storeWith passes a nil *fakeKernel on as a nil Kernel (--quota=none), not
// as a non-nil interface holding a nil pointer.
func storeWith(t *testing.T, kernel *fakeKernel, filesystemLimit, workspaceLimit uint64) *Store {
	t.Helper()
	if kernel == nil {
		return newTestStore(t, nil, filesystemLimit, workspaceLimit)
	}
	return newTestStore(t, kernel, filesystemLimit, workspaceLimit)
}

func mustPut(t *testing.T, s *Store, ws, sfs string) Filesystem {
	t.Helper()
	f, err := s.Put(ws, sfs)
	if err != nil {
		t.Fatalf("Put(%s, %s): %v", ws, sfs, err)
	}
	return f
}

func TestPutGivesEachSFSItsOwnProjectAndKeepsIt(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)

	first := mustPut(t, s, wsA, sfs1)
	id1 := k.project(t, s, wsA, sfs1)
	if id1 != firstProjectID {
		t.Fatalf("an empty store's first project = %d, want %d", id1, firstProjectID)
	}
	if first.LimitBytes != 100*gib || first.UsedBytes != 0 {
		t.Fatalf("a new SFS = %+v, want 0 used and a 100 GiB limit", first)
	}
	if got := k.limit(id1); got != (Amount{100 * gib, testFileLimit}) {
		t.Fatalf("the kernel holds limit %+v for the new SFS, want both set before Put returned", got)
	}

	k.use(t, s, wsA, sfs1, 5*gib)
	again := mustPut(t, s, wsA, sfs1)
	if got := k.project(t, s, wsA, sfs1); got != id1 {
		t.Fatalf("a second Put moved the SFS from project %d to %d", id1, got)
	}
	if again.UsedBytes != 5*gib || again.LimitBytes != 100*gib {
		t.Fatalf("a second Put = %+v, want the SFS's current numbers", again)
	}

	mustPut(t, s, wsB, sfs1) // the same SFS id in another workspace is another SFS
	mustPut(t, s, wsA, sfs2)
	ids := []uint32{id1, k.project(t, s, wsB, sfs1), k.project(t, s, wsA, sfs2)}
	if !slices.Equal(ids, []uint32{1000, 1001, 1002}) {
		t.Fatalf("project ids = %v, want one fresh id per SFS across the store", ids)
	}

	// A restarted agent finds the highest id on disk and goes on from it.
	restarted := openTestStore(t, s.cfg.Root, k, 100*gib, 200*gib)
	mustPut(t, restarted, wsB, sfs3)
	if got := k.project(t, restarted, wsB, sfs3); got != 1003 {
		t.Fatalf("after a restart the next project = %d, want 1003", got)
	}
}

func TestPutMakesTheSFSWorldWritableWhateverTheUmask(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, quota := range []string{"xfs", "none"} {
		t.Run(quota, func(t *testing.T) {
			var k *fakeKernel
			if quota == "xfs" {
				k = newFakeKernel()
			}
			s := storeWith(t, k, 100*gib, 200*gib)
			mustPut(t, s, wsA, sfs1)
			for dir, want := range map[string]fs.FileMode{
				filepath.Join(s.cfg.Root, wsA+"-sandbox"):       0o755,
				filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs1): 0o777,
			} {
				info, err := os.Stat(dir)
				if err != nil {
					t.Fatal(err)
				}
				if !info.IsDir() || info.Mode().Perm() != want {
					t.Errorf("%s: mode %v, want a directory with %v", dir, info.Mode(), want)
				}
			}
		})
	}
}

func TestInvalidIDsTouchNothing(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	// A directory outside the store a crafted id might reach.
	outside := filepath.Join(filepath.Dir(s.cfg.Root), "victim-"+filepath.Base(s.cfg.Root))
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outside) })

	badWorkspaces := []string{
		"", "..", ".", "/", "tea-", "tea-aaaaaaaaaaaaaaaaaaa", "tea-aaaaaaaaaaaaaaaaaaaaa",
		"tea-AAAAAAAAAAAAAAAAAAAA", "tea-wwwwwwwwwwwwwwwwwwww", "srv-aaaaaaaaaaaaaaaaaaaa",
		"tea-aaaaaaaaaaaaaaaaaaaa/..", "../" + filepath.Base(outside), "tea-aaaaaaaaaaaaaaaaaaaa\n",
		"../tea-aaaaaaaaaaaaaaaaaaaa", "tea-aaaaaaaaaaaaaaaaaaaa-sandbox",
	}
	badFilesystems := []string{"", "..", "/", "sfs-", "sfs-1111111111111111111", "SFS-1111111111111111111a",
		"sfs-1111111111111111111a/..", "../sfs-1111111111111111111a", "dsk-1111111111111111111a"}

	for _, ws := range badWorkspaces {
		if _, err := s.Put(ws, sfs1); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Put(%q, sfs) = %v, want ErrInvalidID", ws, err)
		}
		if _, err := s.Workspace(ws); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Workspace(%q) = %v, want ErrInvalidID", ws, err)
		}
		if err := s.Delete(ws); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Delete(%q) = %v, want ErrInvalidID", ws, err)
		}
	}
	for _, sfs := range badFilesystems {
		if _, err := s.Put(wsA, sfs); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Put(ws, %q) = %v, want ErrInvalidID", sfs, err)
		}
	}
	if entries, _ := os.ReadDir(s.cfg.Root); len(entries) != 1 || entries[0].Name() != trashDir {
		t.Errorf("invalid ids left %v in the store, want only its trash", entries)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("the directory beside the store is gone: %v", err)
	}
	if len(k.projects) != 0 || k.writeCount() != 0 {
		t.Errorf("invalid ids reached the kernel: projects %v, limit writes %v", k.projects, k.writes)
	}
}

func TestCaps(t *testing.T) {
	for _, c := range []struct {
		name                            string
		filesystemLimit, workspaceLimit uint64
		held                            uint64
		used, want                      []uint64
	}{
		{"one empty SFS gets the filesystem cap", 100 * gib, 200 * gib, 0, []uint64{0}, []uint64{100 * gib}},
		{"one SFS at the filesystem cap stays at it", 100 * gib, 200 * gib, 0, []uint64{100 * gib}, []uint64{100 * gib}},
		{"the filesystem cap binds below the workspace's", 100 * mib, 1000 * mib, 0, []uint64{30 * mib}, []uint64{100 * mib}},
		{"two SFSs share what the workspace has left", 100 * mib, 120 * mib, 0, []uint64{70 * mib, 10 * mib}, []uint64{100 * mib, 50 * mib}},
		{"a full workspace holds every SFS at its usage", 100 * mib, 120 * mib, 0, []uint64{70 * mib, 50 * mib}, []uint64{70 * mib, 50 * mib}},
		{"a workspace over its cap holds every SFS at its usage", 100 * mib, 120 * mib, 0, []uint64{80 * mib, 60 * mib}, []uint64{80 * mib, 60 * mib}},
		{"an empty SFS in a full workspace gets one block, not XFS's unlimited 0", 100 * mib, 120 * mib, 0,
			[]uint64{100 * mib, 20 * mib, 0}, []uint64{100 * mib, 20 * mib, minLimitBytes}},
		{"an SFS over a lowered filesystem cap is held at the cap", 10 * mib, 120 * mib, 0, []uint64{20 * mib}, []uint64{10 * mib}},
		{"what deleted SFSs still hold is not left to the others", 100 * mib, 120 * mib, 80 * mib,
			[]uint64{10 * mib, 0}, []uint64{40 * mib, 30 * mib}},
		{"deleted SFSs that hold the whole cap leave the others at their usage", 100 * mib, 120 * mib, 130 * mib,
			[]uint64{10 * mib}, []uint64{10 * mib}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := caps(c.used, c.held, c.filesystemLimit, c.workspaceLimit, minLimitBytes); !slices.Equal(got, c.want) {
				t.Errorf("caps(%v, %d, %d, %d) = %v, want %v", c.used, c.held, c.filesystemLimit, c.workspaceLimit, got, c.want)
			}
		})
	}
}

func TestRebalanceHoldsTheWorkspaceAndWritesOnlyChangedLimits(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*mib, 120*mib)
	mustPut(t, s, wsA, sfs1)
	k.use(t, s, wsA, sfs1, 70*mib)

	// A create in a workspace that has used most of its cap gets the remainder.
	second := mustPut(t, s, wsA, sfs2)
	if second.LimitBytes != 50*mib {
		t.Fatalf("the second SFS's limit = %d MiB, want the workspace's remaining 50 MiB", second.LimitBytes/mib)
	}
	p1, p2 := k.project(t, s, wsA, sfs1), k.project(t, s, wsA, sfs2)
	if k.limit(p1).Bytes != 100*mib || k.limit(p2).Bytes != 50*mib {
		t.Fatalf("limits = %d and %d MiB, want 100 and 50", k.limit(p1).Bytes/mib, k.limit(p2).Bytes/mib)
	}

	// Nothing changed: a pass writes nothing.
	writes := k.writeCount()
	if err := s.RebalanceAll(); err != nil {
		t.Fatal(err)
	}
	if k.writeCount() != writes {
		t.Fatalf("an unchanged pass wrote %v", k.writes[writes:])
	}

	// The second SFS fills what was left; the pass holds both at their usage.
	k.use(t, s, wsA, sfs2, 50*mib)
	if err := s.RebalanceAll(); err != nil {
		t.Fatal(err)
	}
	if k.limit(p1).Bytes != 70*mib || k.limit(p2).Bytes != 50*mib {
		t.Fatalf("a full workspace's limits = %d and %d MiB, want 70 and 50", k.limit(p1).Bytes/mib, k.limit(p2).Bytes/mib)
	}
	if got := k.writes[writes:]; len(got) != 1 || got[0] != (limitWrite{p1, Amount{70 * mib, testFileLimit}}) {
		t.Fatalf("the pass wrote %v, want only the first SFS's limit, which changed", got)
	}

	// A create past the workspace cap is not refused; it gets one block.
	third := mustPut(t, s, wsA, sfs3)
	if third.LimitBytes != minLimitBytes {
		t.Fatalf("an SFS created in a full workspace has limit %d, want %d", third.LimitBytes, minLimitBytes)
	}
}

func TestANewSFSNeverKeepsAnInheritedProject(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	// As if the workspace directory carried FS_XFLAG_PROJINHERIT: the next
	// directory made in it starts with the first SFS's project.
	inherited := k.project(t, s, wsA, sfs1)
	dir := filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs2)
	k.inherit = map[string]uint32{dir: inherited}
	mustPut(t, s, wsA, sfs2)
	if got := k.project(t, s, wsA, sfs2); got == inherited || got == 0 {
		t.Fatalf("a new SFS kept project %d (the first SFS has %d), want a fresh one", got, inherited)
	}
}

func TestRebalanceFinishesAnSFSWhoseCreateWasCutShort(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	dir := filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs2)
	if err := os.Mkdir(dir, 0o700); err != nil { // as if the agent died right after mkdir
		t.Fatal(err)
	}
	if err := s.RebalanceAll(); err != nil {
		t.Fatal(err)
	}
	id := k.project(t, s, wsA, sfs2)
	if k.limit(id) != (Amount{100 * gib, testFileLimit}) {
		t.Fatalf("the cut-short SFS has project %d and limit %+v, want both limits", id, k.limit(id))
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o777 {
		t.Fatalf("the cut-short SFS has mode %v, want 0777", info.Mode().Perm())
	}
}

func TestRebalanceCountsFailures(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*mib, 120*mib)
	mustPut(t, s, wsA, sfs1)
	mustPut(t, s, wsB, sfs1)
	k.use(t, s, wsA, sfs1, 30*mib)
	k.use(t, s, wsB, sfs1, 30*mib)
	k.fail = errors.New("EIO")
	// Each workspace's limit now has to change, and each write fails.
	s.cfg.WorkspaceLimit = 50 * mib
	if err := s.RebalanceAll(); err == nil {
		t.Fatal("a pass whose limit writes failed reported no error")
	}
	if got := s.rebalanceErrors.Load(); got != 2 {
		t.Fatalf("rebalance errors = %d, want one per failed workspace", got)
	}
	if _, err := s.Put(wsA, sfs2); err == nil {
		t.Fatal("a Put whose project could not be set succeeded")
	}
}

func TestDeleteClearsLimitsAndRemovesTheTree(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	mustPut(t, s, wsA, sfs2)
	mustPut(t, s, wsB, sfs1)
	pa1, pa2, pb1 := k.project(t, s, wsA, sfs1), k.project(t, s, wsA, sfs2), k.project(t, s, wsB, sfs1)
	nested := filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs1, "repo", ".git")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := s.Delete(wsA); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(s.cfg.Root, wsA+"-sandbox")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the workspace's tree is still there: %v", err)
	}
	reapAll(t, s)
	if k.limit(pa1) != (Amount{}) || k.limit(pa2) != (Amount{}) {
		t.Fatalf("the deleted workspace's limits are %+v and %+v, want both cleared", k.limit(pa1), k.limit(pa2))
	}
	if k.limit(pb1).Bytes != 100*gib {
		t.Fatalf("the other workspace's limit = %+v, want it untouched", k.limit(pb1))
	}
	if _, err := s.Workspace(wsB); err != nil {
		t.Fatalf("the other workspace: %v", err)
	}
	if _, err := s.Workspace(wsA); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Workspace of the deleted workspace = %v, want ErrNotFound", err)
	}
	if err := s.Delete(wsA); err != nil {
		t.Fatalf("a second Delete = %v, want nil", err)
	}
	if err := s.Delete("tea-cccccccccccccccccccc"); err != nil {
		t.Fatalf("Delete of a workspace that never had an SFS = %v, want nil", err)
	}
}

// w8-routine/m986: one SFS's delete clears its limit and removes its directory
// with its data, leaves the workspace's other SFSs and other workspaces as
// they are, gives what it used back to the workspace's remainder, and is done
// again for an SFS that is already gone.
func TestDeleteFilesystemRemovesOneSFSAndFreesItsShare(t *testing.T) {
	for _, quota := range []bool{true, false} {
		t.Run(fmt.Sprintf("quota=%v", quota), func(t *testing.T) {
			var k *fakeKernel
			if quota {
				k = newFakeKernel()
			}
			s := storeWith(t, k, 100*gib, 150*gib)
			mustPut(t, s, wsA, sfs1)
			mustPut(t, s, wsA, sfs2)
			mustPut(t, s, wsB, sfs1)
			var p1, p2 uint32
			if quota {
				p1, p2 = k.project(t, s, wsA, sfs1), k.project(t, s, wsA, sfs2)
				k.use(t, s, wsA, sfs1, 90*gib)
				k.use(t, s, wsA, sfs2, 50*gib)
				if _, err := s.Put(wsA, sfs2); err != nil {
					t.Fatal(err)
				}
				if k.limit(p2).Bytes != 60*gib {
					t.Fatalf("before the delete sfs2's limit = %+v, want 60 GiB (50 used + the 10 left)", k.limit(p2))
				}
			}
			data := filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs1, "repo")
			if err := os.MkdirAll(data, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(data, "f"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}

			if err := s.DeleteFilesystem(wsA, sfs1); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs1)); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("the deleted SFS's directory is still there: %v", err)
			}
			w, err := s.Workspace(wsA)
			if err != nil || len(w.Filesystems) != 1 || w.Filesystems[0].ID != sfs2 {
				t.Fatalf("Workspace(wsA) after the delete = %+v, %v; want only %s", w, err, sfs2)
			}
			if b, err := s.Workspace(wsB); err != nil || len(b.Filesystems) != 1 || b.Filesystems[0].ID != sfs1 {
				t.Fatalf("the other workspace's %s = %+v, %v; want it untouched", sfs1, b, err)
			}
			if quota && (w.UsedBytes != 140*gib || k.limit(p1).Bytes == 0 || k.limit(p2).Bytes != 60*gib) {
				t.Fatalf("with its files still in the trash, the workspace uses %d and the limits are %+v and %+v; want 140 GiB used and both limits as they were",
					w.UsedBytes, k.limit(p1), k.limit(p2))
			}
			reapAll(t, s)
			if quota {
				if k.limit(p1) != (Amount{}) {
					t.Fatalf("the deleted SFS's limit = %+v, want cleared", k.limit(p1))
				}
				if k.limit(p2).Bytes != 100*gib {
					t.Fatalf("sfs2's limit after the delete = %+v, want the filesystem cap: the deleted SFS's 90 GiB came back", k.limit(p2))
				}
			}
			if err := s.DeleteFilesystem(wsA, sfs1); err != nil {
				t.Fatalf("a second DeleteFilesystem = %v, want nil", err)
			}
			if err := s.DeleteFilesystem("tea-cccccccccccccccccccc", sfs3); err != nil {
				t.Fatalf("DeleteFilesystem in a workspace the store never held = %v, want nil", err)
			}
			if _, err := os.Lstat(filepath.Join(s.cfg.Root, "tea-cccccccccccccccccccc-sandbox")); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("a delete in an absent workspace made its directory: %v", err)
			}
		})
	}
}

func TestWorkspaceAndWorkspacesReadTheTree(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs2)
	mustPut(t, s, wsA, sfs1)
	mustPut(t, s, wsB, sfs3)
	k.use(t, s, wsA, sfs1, 3*gib)
	k.use(t, s, wsA, sfs2, 4*gib)
	k.use(t, s, wsB, sfs3, 1*gib)
	// What is not <valid id>-sandbox/<valid sfs id> is not the store's.
	for _, junk := range []string{"lost+found", "tea-bad-sandbox", "tea-cccccccccccccccccccc",
		filepath.Join(wsA+"-sandbox", "not-an-sfs")} {
		if err := os.Mkdir(filepath.Join(s.cfg.Root, junk), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(s.cfg.Root, "tea-dddddddddddddddddddd-sandbox"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	w, err := s.Workspace(wsA)
	if err != nil {
		t.Fatal(err)
	}
	if w.WorkspaceID != wsA || w.UsedBytes != 7*gib || len(w.Filesystems) != 2 {
		t.Fatalf("Workspace = %+v, want two SFSs using 7 GiB", w)
	}
	if w.Filesystems[0].ID != sfs1 || w.Filesystems[0].UsedBytes != 3*gib || w.Filesystems[1].ID != sfs2 {
		t.Fatalf("Workspace's SFSs = %+v, want them sorted by id with their usage", w.Filesystems)
	}

	usage, err := s.Workspaces()
	if err != nil {
		t.Fatal(err)
	}
	want := []WorkspaceUsage{{WorkspaceID: wsA, UsedBytes: 7 * gib}, {WorkspaceID: wsB, UsedBytes: 1 * gib}}
	if !slices.Equal(usage, want) {
		t.Fatalf("Workspaces = %+v, want %+v", usage, want)
	}
}

func TestConcurrentPutsGetDistinctProjects(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	var wg sync.WaitGroup
	const n = 24
	errs := make(chan error, 2*n)
	for i := range n {
		sfs := fmt.Sprintf("sfs-%020d", i%(n/2)) // every SFS is asked for twice
		wg.Go(func() {
			if _, err := s.Put(wsA, sfs); err != nil {
				errs <- err
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	seen := map[uint32]uint64{}
	for dir, id := range k.projects {
		if other, ok := seen[id]; ok {
			t.Fatalf("project %d is both inode %d's and inode %d's", id, other, dir)
		}
		seen[id] = dir
	}
	if len(seen) != n/2 {
		t.Fatalf("%d projects for %d SFSs", len(seen), n/2)
	}
}

func TestQuotaNoneMakesTheSameTreeAndMeasuresIt(t *testing.T) {
	s := storeWith(t, nil, 100*mib, 102*mib)
	f := mustPut(t, s, wsA, sfs1)
	if f.UsedBytes != 0 || f.LimitBytes != 100*mib {
		t.Fatalf("a new SFS without quotas = %+v, want 0 used and the 100 MiB cap", f)
	}
	dir := filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs1)
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	payload := make([]byte, 3*mib)
	if err := os.WriteFile(filepath.Join(dir, "a", "b", "blob"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/", filepath.Join(dir, "root")); err != nil { // never followed
		t.Fatal(err)
	}
	mustPut(t, s, wsA, sfs2)

	w, err := s.Workspace(wsA)
	if err != nil {
		t.Fatal(err)
	}
	used := w.Filesystems[0].UsedBytes
	if used < 3*mib || used > 4*mib {
		t.Fatalf("a walked SFS holding 3 MiB uses %d bytes", used)
	}
	if w.Filesystems[0].LimitBytes != 100*mib || w.Filesystems[1].LimitBytes != 102*mib-used {
		t.Fatalf("limits without quotas = %d and %d, want the caps computed as with XFS",
			w.Filesystems[0].LimitBytes, w.Filesystems[1].LimitBytes)
	}
	if err := s.RebalanceAll(); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(wsA); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Dir(dir)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Delete without quotas left the tree: %v", err)
	}
}

func TestNewRefusesABadConfiguration(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, cfg := range map[string]Config{
		"zero filesystem limit": {Root: root, WorkspaceLimit: 1, WorkspaceFileLimit: 1},
		"zero workspace limit":  {Root: root, FilesystemLimit: 1, WorkspaceFileLimit: 1},
		"zero file limit":       {Root: root, FilesystemLimit: 1, WorkspaceLimit: 1},
		"missing root":          {Root: filepath.Join(root, "missing"), FilesystemLimit: 1, WorkspaceLimit: 1, WorkspaceFileLimit: 1},
		"root is a file":        {Root: file, FilesystemLimit: 1, WorkspaceLimit: 1, WorkspaceFileLimit: 1},
	} {
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: New succeeded", name)
		}
	}
}
