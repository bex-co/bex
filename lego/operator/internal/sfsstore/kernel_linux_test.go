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
// written, a rebalance holds two SFSs to their workspace's cap, and a delete
// clears the limits and the tree. It needs BEX_SFS_XFS_ROOT, a directory on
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
		cleanup := e.store(t, 64*mib)
		_ = cleanup.Delete(wsA)
		_ = cleanup.Delete(wsB)
		_ = k.Close()
		_ = os.RemoveAll(root)
	})
	// In order: the last one deletes what the others made.
	t.Run("a write past the filesystem cap fails with ENOSPC", e.filesystemCap)
	t.Run("Q_XGETQUOTA reads back what was written", e.usageReadsBack)
	t.Run("a rebalance holds two SFSs to the workspace cap", e.workspaceCap)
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
	s, err := New(Config{Root: e.root, FilesystemLimit: 8 * mib, WorkspaceLimit: workspaceLimit,
		Kernel: e.k, Logger: quietLogger()})
	if err != nil {
		t.Fatal(err)
	}
	return s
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
	if _, limit, err := e.k.Quota(project); err != nil || limit != 8*mib || f.LimitBytes != 8*mib {
		t.Fatalf("the kernel holds limit %d (%v) and Put reported %d, want 8 MiB in both", limit, err, f.LimitBytes)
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

func (e *xfsEnv) deleteClears(t *testing.T) {
	s := e.store(t, 64*mib)
	for _, ws := range []string{wsA, wsB} {
		if err := s.Delete(ws); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(e.root, ws+"-sandbox")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s's tree is still there: %v", ws, err)
		}
	}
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
		case limit != 0:
			t.Fatalf("project %d keeps limit %d after its workspace was deleted", project, limit)
		case used == 0:
			return
		case time.Now().After(deadline):
			t.Fatalf("project %d still uses %d bytes 30s after its workspace was deleted", project, used)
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
