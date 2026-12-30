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

package sfsstore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TestXFSKernel runs the store on a real XFS filesystem with project quotas:
// a write past an SFS's cap fails with ENOSPC, Q_XGETQUOTA reads back what was
// written, a rebalance holds two SFSs to their workspace's cap and four to its
// files, a deleted SFS keeps its project and limits in the trash until its last
// file is closed, and a delete clears the limits and the tree. It needs BEX_SFS_XFS_ROOT, a directory on
// an XFS filesystem mounted with prjquota, and root (quotactl needs
// CAP_SYS_ADMIN). CI: .github/workflows/sfs-agent-xfs.yml.
func TestXFSKernel(t *testing.T) {
	base := os.Getenv("BEX_SFS_XFS_ROOT")
	if base == "" {
		t.Skip("BEX_SFS_XFS_ROOT is unset; set it to a directory on an XFS filesystem mounted with prjquota and run as root")
	}
	// Asked for explicitly, so a store that cannot run here fails, not skips.
	if os.Geteuid() != 0 {
		t.Fatal("BEX_SFS_XFS_ROOT is set but the test is not running as root (quotactl needs CAP_SYS_ADMIN)")
	}
	if _, err := OpenXFS("/proc"); err == nil {
		t.Fatal("OpenXFS accepted /proc, which is not XFS")
	}
	root, err := os.MkdirTemp(base, "sfsstore-test-")
	if err != nil {
		t.Fatal(err)
	}
	k, err := OpenXFS(root)
	if err != nil {
		t.Fatalf("OpenXFS(%s): %v", root, err)
	}
	e := &xfsEnv{root: root, k: k}
	t.Cleanup(func() {
		_ = k.Close()
		_ = os.RemoveAll(root)
	})
	// In order: the last one deletes what the others made.
	t.Run("a write past the filesystem cap fails with ENOSPC", e.filesystemCap)
	t.Run("Q_XGETQUOTA reads back what was written", e.usageReadsBack)
	t.Run("a rebalance holds two SFSs to the workspace cap", e.workspaceCap)
	t.Run("a rebalance holds four SFSs of empty files to the workspace's files", e.workspaceFiles)
	t.Run("a deleted SFS stays under its limits until its last file is closed", e.trashKeepsLimits)
	t.Run("a full SFS's deep tree is removed", e.deepTree)
	t.Run("delete clears the limits and removes the tree", e.deleteClears)
}

type xfsEnv struct {
	root     string
	k        *XFS
	projects []uint32 // every project the subtests made
}

// store opens the test root with an 8 MiB cap per SFS.
func (e *xfsEnv) store(t *testing.T, workspaceLimit uint64) *Store {
	t.Helper()
	return openTestStore(t, e.root, e.k, 8*mib, workspaceLimit)
}

// put creates an SFS and returns its directory and its project, which
// deleteClears checks.
func (e *xfsEnv) put(t *testing.T, s *Store, ws, sfs string) (string, uint32) {
	t.Helper()
	mustPut(t, s, ws, sfs)
	dir := e.dir(ws, sfs)
	project := xfsProject(t, dir)
	e.projects = append(e.projects, project)
	return dir, project
}

func (e *xfsEnv) dir(ws, sfs string) string {
	return filepath.Join(e.root, ws+"-sandbox", sfs)
}

func (e *xfsEnv) filesystemCap(t *testing.T) {
	s := e.store(t, 64*mib)
	f := mustPut(t, s, wsA, sfs1)
	dir := e.dir(wsA, sfs1)
	project := xfsProject(t, dir)
	e.projects = append(e.projects, project)
	if inherit := hasProjinherit(t, dir); project < firstProjectID || !inherit {
		t.Fatalf("%s has project %d (inherit flag %v), want a fresh project that its children inherit", dir, project, inherit)
	}
	if _, limit, err := e.k.Quota(project); err != nil || limit != (Amount{8 * mib, testFileLimit}) || f.LimitBytes != 8*mib {
		t.Fatalf("the kernel holds limit %+v (%v) and Put reported %d, want 8 MiB in both and the workspace's files", limit, err, f.LimitBytes)
	}
	sub := filepath.Join(dir, "nested")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := xfsProject(t, sub); got != project {
		t.Fatalf("a directory made inside the SFS has project %d, want the SFS's %d", got, project)
	}
	if again := mustPut(t, s, wsA, sfs1); xfsProject(t, dir) != project || again.LimitBytes != 8*mib {
		t.Fatalf("a repeated Put changed the SFS: project %d, %+v", xfsProject(t, dir), again)
	}

	written, err := fill(filepath.Join(sub, "big"), 16*mib)
	if !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("writing 16 MiB into an 8 MiB SFS: %d bytes then %v, want ENOSPC", written, err)
	}
	if written < 7*mib || written > 8*mib {
		t.Fatalf("an 8 MiB SFS took %d bytes before ENOSPC", written)
	}
	w, err := s.Workspace(wsA)
	if err != nil {
		t.Fatal(err)
	}
	if used := w.Filesystems[0].UsedBytes; used < written || used > 8*mib {
		t.Fatalf("Q_XGETQUOTA reads %d bytes used after %d were written under an 8 MiB limit", used, written)
	}
}

func (e *xfsEnv) usageReadsBack(t *testing.T) {
	s := e.store(t, 64*mib)
	mustPut(t, s, wsA, sfs2)
	e.projects = append(e.projects, xfsProject(t, e.dir(wsA, sfs2)))
	// One write(2) from an empty file: XFS preallocates nothing past EOF.
	if err := writeOnce(filepath.Join(e.dir(wsA, sfs2), "blob"), 3*mib); err != nil {
		t.Fatal(err)
	}
	if f := mustPut(t, s, wsA, sfs2); f.UsedBytes < 3*mib || f.UsedBytes > 3*mib+mib {
		t.Fatalf("an SFS holding a 3 MiB file uses %d bytes", f.UsedBytes)
	}
}

func (e *xfsEnv) workspaceCap(t *testing.T) {
	s := e.store(t, 12*mib)
	mustPut(t, s, wsB, sfs1)
	mustPut(t, s, wsB, sfs2)
	dirA, dirB := e.dir(wsB, sfs1), e.dir(wsB, sfs2)
	e.projects = append(e.projects, xfsProject(t, dirA), xfsProject(t, dirB))
	if err := writeOnce(filepath.Join(dirA, "a"), 6*mib); err != nil {
		t.Fatal(err)
	}
	w := rebalanced(t, s, wsB)
	if limitA, limitB := w.Filesystems[0].LimitBytes, w.Filesystems[1].LimitBytes; limitA != 8*mib || limitB < 5*mib || limitB > 6*mib {
		t.Fatalf("after 6 MiB in the first SFS the limits are %d and %d, want 8 MiB and the ~6 MiB left", limitA, limitB)
	}
	if written, err := fill(filepath.Join(dirB, "b"), 16*mib); !errors.Is(err, syscall.ENOSPC) || written > 6*mib {
		t.Fatalf("the second SFS took %d bytes, then %v; want ENOSPC within the ~6 MiB the workspace had left", written, err)
	}
	w = rebalanced(t, s, wsB)
	if w.UsedBytes > 12*mib {
		t.Fatalf("the workspace uses %d bytes, past its 12 MiB cap", w.UsedBytes)
	}
	// The second SFS stopped within a write of its limit, so what is left is
	// at most a few blocks, and each limit is its usage plus that.
	remaining := 12*mib - w.UsedBytes
	if remaining > 256<<10 {
		t.Fatalf("the workspace has %d bytes left after its second SFS hit ENOSPC", remaining)
	}
	for _, f := range w.Filesystems {
		if f.LimitBytes != max(f.UsedBytes+remaining, minLimitBytes) {
			t.Fatalf("in a full workspace %s has limit %d over usage %d with %d left", f.ID, f.LimitBytes, f.UsedBytes, remaining)
		}
	}
	if written, err := fill(filepath.Join(dirA, "more"), mib); !errors.Is(err, syscall.ENOSPC) || written > remaining {
		t.Fatalf("the first SFS took %d more bytes (%v) with %d left in the workspace, want ENOSPC", written, err, remaining)
	}
}

// rebalanced runs a pass and reads the workspace back.
func rebalanced(t *testing.T, s *Store, ws string) Workspace {
	t.Helper()
	if err := s.RebalanceAll(); err != nil {
		t.Fatal(err)
	}
	w, err := s.Workspace(ws)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// fillFiles makes up to n empty files in dir and returns how many it made and
// the first error.
func fillFiles(dir, prefix string, n int) (int, error) {
	for i := range n {
		f, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("%s-%d", prefix, i)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return i, err
		}
		_ = f.Close()
	}
	return n, nil
}

func (e *xfsEnv) workspaceFiles(t *testing.T) {
	const limit = 1000
	s := e.store(t, 64*mib)
	s.cfg.WorkspaceFileLimit = limit
	total := 0
	var last string
	for _, sfs := range []string{sfs1, sfs2, sfs3, "sfs-4444444444444444444d"} {
		last, _ = e.put(t, s, wsC, sfs)
		made, err := fillFiles(last, "empty", limit/3)
		if err != nil && !errors.Is(err, syscall.ENOSPC) {
			t.Fatal(err)
		}
		total += made
		rebalanced(t, s, wsC)
	}
	if w := rebalanced(t, s, wsC); w.UsedFiles > limit+minLimitFiles || total < limit-10 {
		t.Fatalf("four SFSs hold %d files (%d empty ones), want the workspace's %d", w.UsedFiles, total, limit)
	}
	if made, err := fillFiles(last, "more", 1); !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("a workspace with no files left made %d more (%v), want ENOSPC", made, err)
	}
	other, _ := e.put(t, s, wsB, sfs3)
	if _, err := fillFiles(other, "empty", 10); err != nil {
		t.Fatalf("another workspace cannot create a file: %v", err)
	}
	// A file removed makes room for one.
	first := e.dir(wsC, sfs1)
	if err := os.Remove(filepath.Join(first, "empty-0")); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if _, err := fillFiles(first, "again", 1); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("with a file removed no other can be made: %v", err)
		}
	}
}

func (e *xfsEnv) trashKeepsLimits(t *testing.T) {
	s := e.store(t, 64*mib)
	dir, project := e.put(t, s, wsC, "sfs-5555555555555555555e")
	if err := writeOnce(filepath.Join(dir, "blob"), 3*mib); err != nil {
		t.Fatal(err)
	}
	writer, err := os.OpenFile(filepath.Join(dir, "open"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuietly(writer)
	usedBefore, limitBefore, err := e.k.Quota(project)
	if err != nil || limitBefore.Bytes != 8*mib {
		t.Fatalf("before the delete the limit is %+v (%v)", limitBefore, err)
	}

	if err := s.DeleteFilesystem(wsC, "sfs-5555555555555555555e"); err != nil {
		t.Fatal(err)
	}
	names := trashNames(t, s)
	if len(names) != 1 {
		t.Fatalf("the trash holds %v, want the deleted SFS", names)
	}
	if trash := filepath.Join(e.root, trashDir); xfsProject(t, trash) != 0 || hasProjinherit(t, trash) {
		t.Fatalf("the trash has project %d (inherit flag %v), want neither", xfsProject(t, trash), hasProjinherit(t, trash))
	}
	used, limit, err := e.k.Quota(project)
	if got := xfsProject(t, s.trashPath(names[0])); err != nil || got != project || used != usedBefore || limit != limitBefore {
		t.Fatalf("in the trash the SFS has project %d, %+v of %+v (%v); want project %d and %+v of %+v",
			got, used, limit, err, project, usedBefore, limitBefore)
	}
	// Restarted now, the agent gives nobody that project.
	if _, fresh := e.put(t, e.store(t, 64*mib), wsB, "sfs-6666666666666666666f"); fresh == project {
		t.Fatalf("a new SFS got project %d, which is in the trash", fresh)
	}

	appendTo := func(n uint64) (written uint64, err error) {
		chunk := make([]byte, 64<<10)
		for written < n && err == nil {
			var m int
			m, err = writer.Write(chunk)
			written += uint64(m)
		}
		if syncErr := writer.Sync(); err == nil {
			err = syncErr
		}
		return written, err
	}
	if n, err := appendTo(mib); err != nil || n != mib {
		t.Fatalf("a writer under the limit wrote %d bytes, then %v", n, err)
	}
	retries := map[string]reapRetry{}
	if next := s.reapPass(t.Context(), retries); next.IsZero() || s.trashErrors.Load() != 0 {
		t.Fatalf("with a file open the reaper is done (%d errors), want the entry kept", s.trashErrors.Load())
	}
	if n, err := appendTo(16 * mib); !errors.Is(err, syscall.ENOSPC) || n > 8*mib {
		t.Fatalf("with every name gone the writer wrote %d bytes, then %v; want ENOSPC at the SFS's 8 MiB", n, err)
	}
	if next := s.reapPass(t.Context(), map[string]reapRetry{}); next.IsZero() {
		t.Fatal("the reaper finished an SFS a writer has open")
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	reapWithin(t, s, 30*time.Second)
	e.waitReleased(t, project)
}

// deepTree deletes a chain longer than the reaper walks from an SFS that has
// neither a block nor a file left: moving a part of it up must need none.
func (e *xfsEnv) deepTree(t *testing.T) {
	s := e.store(t, 64*mib)
	const sfs = "sfs-7777777777777777777g"
	dir, project := e.put(t, s, wsC, sfs)
	makeChain(t, dir, "d", 6000)
	if _, err := fill(filepath.Join(dir, "big"), 16*mib); !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("filling the SFS: %v, want ENOSPC", err)
	}
	used, limit, err := e.k.Quota(project)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.k.SetLimit(project, Amount{Bytes: limit.Bytes, Files: used.Files}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFilesystem(wsC, sfs); err != nil {
		t.Fatal(err)
	}
	reapWithin(t, s, 60*time.Second)
	e.waitReleased(t, project)
	if n := s.trashErrors.Load(); n != 0 {
		t.Fatalf("the reaper met %d errors", n)
	}
}

// reapWithin empties the trash, trying entries again when they are due.
func reapWithin(t *testing.T, s *Store, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	retries := map[string]reapRetry{}
	for {
		next := s.reapPass(t.Context(), retries)
		if next.IsZero() {
			return
		}
		if next.After(deadline) {
			t.Fatalf("the trash still holds %v after %v (%d errors)", trashNames(t, s), limit, s.trashErrors.Load())
		}
		time.Sleep(time.Until(next))
	}
}

func (e *xfsEnv) deleteClears(t *testing.T) {
	s := e.store(t, 64*mib)
	for _, ws := range []string{wsA, wsB, wsC} {
		if err := s.Delete(ws); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(e.root, ws+"-sandbox")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s's tree is still there: %v", ws, err)
		}
	}
	reapWithin(t, s, 30*time.Second)
	for _, project := range e.projects {
		e.waitReleased(t, project)
	}
	if err := s.Delete(wsA); err != nil {
		t.Fatalf("a repeated Delete: %v", err)
	}
}

// waitReleased checks a deleted SFS's project has no limit and comes back to
// 0 used. Unlinked inodes are freed in the background (inodegc); a read of
// project 0 expedites that.
func (e *xfsEnv) waitReleased(t *testing.T, project uint32) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		_, _, _ = e.k.Quota(0)
		used, limit, err := e.k.Quota(project)
		switch {
		case err != nil:
			t.Fatal(err)
		case limit != (Amount{}):
			t.Fatalf("project %d keeps limit %+v after its workspace was deleted", project, limit)
		case used == (Amount{}):
			return
		case time.Now().After(deadline):
			t.Fatalf("project %d still uses %+v 30s after its workspace was deleted", project, used)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func xfsAttr(t *testing.T, dir string) fsxattr {
	t.Helper()
	fd, err := openDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(fd) }()
	var attr fsxattr
	if err := getxattr(fd, &attr); err != nil {
		t.Fatalf("FS_IOC_FSGETXATTR %s: %v", dir, err)
	}
	return attr
}

func xfsProject(t *testing.T, dir string) uint32 {
	t.Helper()
	return xfsAttr(t, dir).Projid
}

func hasProjinherit(t *testing.T, dir string) bool {
	t.Helper()
	return xfsAttr(t, dir).Xflags&fsXflagProjinherit != 0
}

// fill appends 256 KiB writes to path until it has written limit bytes or a
// write fails, then syncs and closes it. It returns the bytes written and the
// first error.
func fill(path string, limit uint64) (uint64, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return 0, err
	}
	chunk := make([]byte, 256<<10)
	for i := range chunk {
		chunk[i] = byte(i)
	}
	var written uint64
	var writeErr error
	for written < limit {
		n, err := f.Write(chunk)
		written += uint64(n)
		if err != nil {
			writeErr = err
			break
		}
	}
	if err := f.Sync(); err != nil && writeErr == nil {
		writeErr = err
	}
	if err := f.Close(); err != nil && writeErr == nil {
		writeErr = err
	}
	return written, writeErr
}

// writeOnce writes n bytes to a new file in one write(2), syncs and closes it.
func writeOnce(path string, n uint64) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	data := make([]byte, n)
	for i := range data {
		data[i] = byte(i)
	}
	_, err = f.Write(data)
	if syncErr := f.Sync(); err == nil {
		err = syncErr
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}
