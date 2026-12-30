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
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/unix"
)

// reapAll empties the trash in one pass.
func reapAll(t *testing.T, s *Store) {
	t.Helper()
	if next := s.reapPass(t.Context(), map[string]reapRetry{}); !next.IsZero() {
		t.Fatalf("a pass left %v in the trash (%d errors)", trashNames(t, s), s.trashErrors.Load())
	}
	if names := trashNames(t, s); len(names) != 0 {
		t.Fatalf("a pass that called the trash empty left %v", names)
	}
}

func trashNames(t *testing.T, s *Store) []string {
	t.Helper()
	dirents, err := os.ReadDir(filepath.Join(s.cfg.Root, trashDir))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(dirents))
	for _, d := range dirents {
		names = append(names, d.Name())
	}
	return names
}

// writeFiles makes empty files in a workspace's sfs1, with the directories
// above them.
func writeFiles(t *testing.T, s *Store, ws string, paths ...string) {
	t.Helper()
	dir, err := s.filesystemDir(ws, sfs1)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// makeChain nests depth directories called name in dir, one in the other.
func makeChain(t *testing.T, dir, name string, depth int) {
	t.Helper()
	at, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(at) }()
	for i := range depth {
		if err := unix.Mkdirat(at, name, 0o755); err != nil {
			t.Fatalf("directory %d of the chain: %v", i, err)
		}
		next, err := unix.Openat(at, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		if err != nil {
			t.Fatalf("directory %d of the chain: %v", i, err)
		}
		_ = unix.Close(at)
		at = next
	}
}

func TestARemovalHoldsUpNoOtherCall(t *testing.T) {
	s := storeWith(t, newFakeKernel(), 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	writeFiles(t, s, wsA, "held")
	mustPut(t, s, wsB, sfs1)
	mustPut(t, s, wsB, sfs2)

	removing, release := make(chan struct{}), make(chan struct{})
	s.onRemove = func(name string) error {
		if name == "held" {
			close(removing)
			<-release
		}
		return nil
	}
	ctx, stop := context.WithCancel(t.Context())
	reaped := make(chan struct{})
	go func() {
		defer close(reaped)
		s.Reap(ctx)
	}()
	defer func() { stop(); <-reaped }()

	if err := s.DeleteFilesystem(wsA, sfs1); err != nil {
		t.Fatal(err)
	}
	<-removing // by the reaper, which the delete woke

	done := make(chan error)
	go func() {
		_, err := s.Put(wsB, sfs3)
		done <- errors.Join(err, s.DeleteFilesystem(wsB, sfs1), s.Delete(wsB), s.RebalanceAll())
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Error("another workspace's create and deletes wait for a removal")
	}
	close(release)
	for deadline := time.Now().Add(10 * time.Second); len(trashNames(t, s)) != 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the trash still holds %v", trashNames(t, s))
		}
	}
}

func TestANewSFSNeverGetsAProjectStillInTheTrash(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	deleted := k.project(t, s, wsA, sfs1)
	k.use(t, s, wsA, sfs1, 40*gib)
	if err := s.DeleteFilesystem(wsA, sfs1); err != nil {
		t.Fatal(err)
	}
	restarted := openTestStore(t, s.cfg.Root, k, 100*gib, 200*gib)
	f := mustPut(t, restarted, wsB, sfs2)
	if got := k.project(t, restarted, wsB, sfs2); got == deleted || f.UsedBytes != 0 {
		t.Fatalf("a new SFS has project %d and %d bytes used; project %d is still in the trash", got, f.UsedBytes, deleted)
	}
}

func TestALimitGoesOnlyOnceNothingIsChargedToItsProject(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	project := k.project(t, s, wsA, sfs1)
	limit := k.limit(project)
	writeFiles(t, s, wsA, "a", "b/c")
	k.charge(project, Amount{Bytes: gib, Files: 4})
	s.onRemove = func(name string) error {
		if got := k.limit(project); got != limit {
			t.Errorf("the limit is %+v when %s is removed, want it as it was, %+v", got, name, limit)
		}
		return nil
	}
	if err := s.DeleteFilesystem(wsA, sfs1); err != nil {
		t.Fatal(err)
	}
	// Every name is gone, but a process still has one of the files open.
	k.charge(project, Amount{Bytes: gib, Files: 2})
	if next := s.reapPass(t.Context(), map[string]reapRetry{}); next.IsZero() || s.trashErrors.Load() != 0 {
		t.Fatalf("with a file still open the entry is due again at %v with %d errors, want it kept and no error", next, s.trashErrors.Load())
	}
	if got := k.limit(project); got != limit {
		t.Fatalf("with a file still open the limit is %+v, want %+v", got, limit)
	}
	if w, err := s.Workspaces(); err != nil || len(w) != 1 || w[0].UsedBytes != gib {
		t.Fatalf("Workspaces = %+v, %v; want the open file's bytes counted", w, err)
	}
	k.charge(project, Amount{Files: 1}) // the directory itself
	reapAll(t, s)
	if got := k.limit(project); got != (Amount{}) {
		t.Fatalf("the limit of a project nothing is charged to = %+v, want it cleared", got)
	}
}

func TestADeletedWorkspaceIsOutOfReachButItsBytesCountUntilTheyAreGone(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	mustPut(t, s, wsA, sfs2)
	k.use(t, s, wsA, sfs1, 3*gib)
	k.use(t, s, wsA, sfs2, 2*gib)
	// What a workspace's directory holds besides its SFSs goes too.
	stray := filepath.Join(s.cfg.Root, wsA+"-sandbox", "stray", "nested")
	if err := os.MkdirAll(stray, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(wsA); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(s.cfg.Root, wsA+"-sandbox")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the workspace's directory is still there: %v", err)
	}
	if n := len(trashNames(t, s)); n != 3 {
		t.Fatalf("the trash has %d entries, want one for each SFS and one for the rest", n)
	}
	if w, err := s.Workspaces(); err != nil || len(w) != 0 {
		t.Fatalf("Workspaces = %+v, %v; want none, or the orphan sweep deletes it again", w, err)
	}
	if held, err := s.holders(); err != nil || len(held) != 1 || held[0].WorkspaceID != wsA || held[0].UsedBytes != 5*gib {
		t.Fatalf("holders = %+v, %v; want the deleted workspace with 5 GiB", held, err)
	}
	// Created again at once, it starts with what is left of the old one.
	if f := mustPut(t, s, wsA, sfs3); f.UsedBytes != 0 {
		t.Fatalf("a new SFS = %+v, want nothing used", f)
	}
	if w, err := s.Workspace(wsA); err != nil || w.UsedBytes != 5*gib || len(w.Filesystems) != 1 {
		t.Fatalf("Workspace = %+v, %v; want 5 GiB used and one SFS", w, err)
	}
	reapAll(t, s)
	if held, err := s.holders(); err != nil || len(held) != 1 || held[0].UsedBytes != 0 {
		t.Fatalf("holders after the trash is empty = %+v, %v; want nothing used", held, err)
	}
}

// The chain has to go with fewer descriptors than it has directories.
func TestReapWalksADeepTreeWithFewDescriptors(t *testing.T) {
	s := storeWith(t, nil, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	makeChain(t, filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs1), "d", 6000)
	if err := s.DeleteFilesystem(wsA, sfs1); err != nil {
		t.Fatal(err)
	}
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	few := limit
	few.Cur = 256
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &few); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
			t.Error(err)
		}
	}()
	reapAll(t, s)
}

// Names add up to a long path before there are many of them.
func TestReapKeepsPathsShort(t *testing.T) {
	s := storeWith(t, nil, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	makeChain(t, filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs1), strings.Repeat("n", 250), reapMaxDepth)
	if err := s.DeleteFilesystem(wsA, sfs1); err != nil {
		t.Fatal(err)
	}
	movedUp := false
	s.onRemove = func(string) error {
		movedUp = movedUp || slices.ContainsFunc(trashNames(t, s), func(name string) bool { return strings.HasSuffix(name, deepSuffix) })
		return nil
	}
	reapAll(t, s)
	if !movedUp {
		t.Fatalf("a path of %d bytes was walked to its end", 251*reapMaxDepth)
	}
}

func TestReapGoesOnWhereAnotherAgentStopped(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	project := k.project(t, s, wsA, sfs1)
	writeFiles(t, s, wsA, "a", "b", "c")
	makeChain(t, filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs1), "d", 5*reapMaxDepth)
	if err := s.DeleteFilesystem(wsA, sfs1); err != nil {
		t.Fatal(err)
	}
	// It stops with part of the chain moved up.
	ctx, stop := context.WithCancel(t.Context())
	s.onRemove = func(string) error {
		if len(trashNames(t, s)) == 2 {
			stop()
		}
		return nil
	}
	s.reapPass(ctx, map[string]reapRetry{})
	if names := trashNames(t, s); len(names) != 2 || k.limit(project) == (Amount{}) {
		t.Fatalf("the first agent left %v and the limit %+v, want an entry with its deep directory and its limit", names, k.limit(project))
	}
	if entries, err := s.trashEntries(); err != nil || len(entries) != 1 || entries[0].workspace != wsA {
		t.Fatalf("trashEntries = %+v, %v; want one of %s", entries, err, wsA)
	}
	reapAll(t, openTestStore(t, s.cfg.Root, k, 100*gib, 200*gib))
	if got := k.limit(project); got != (Amount{}) {
		t.Fatalf("the finished project's limit = %+v, want it cleared", got)
	}
}

func TestReapRemovesNothingOutsideTheTrash(t *testing.T) {
	s := storeWith(t, nil, 100*gib, 200*gib)
	outside := t.TempDir()
	keep := filepath.Join(outside, "keep")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustPut(t, s, wsA, sfs1)
	mustPut(t, s, wsB, sfs1)
	writeFiles(t, s, wsB, "keep")
	dir := filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs1)
	for link, target := range map[string]string{
		"dir": outside, "file": keep, "neighbour": filepath.Join("..", "..", wsB+"-sandbox", sfs1), "up": "..",
	} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	// One put in the trash itself, where the agent never makes one.
	if err := os.Symlink(outside, filepath.Join(s.cfg.Root, trashDir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFilesystem(wsA, sfs1); err != nil {
		t.Fatal(err)
	}
	reapAll(t, s)
	for _, path := range []string{keep, filepath.Join(s.cfg.Root, wsB+"-sandbox", sfs1, "keep")} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("a file outside the deleted SFS is gone: %v", err)
		}
	}
}

func TestAnEntryThatCannotBeRemovedDoesNotStopTheNext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := storeWith(t, newFakeKernel(), 100*gib, 200*gib)
		for _, ws := range []string{wsA, wsB} { // wsA's entry comes first
			mustPut(t, s, ws, sfs1)
			writeFiles(t, s, ws, "a", "z/a")
		}
		writeFiles(t, s, wsA, "stuck", "z/stuck")
		var tries []time.Duration
		start := time.Now()
		s.onRemove = func(name string) error {
			if name != "stuck" {
				return nil
			}
			if at := time.Since(start); len(tries) == 0 || tries[len(tries)-1] != at {
				tries = append(tries, at)
			}
			return syscall.EIO
		}
		if err := errors.Join(s.Delete(wsA), s.Delete(wsB)); err != nil {
			t.Fatal(err)
		}
		go s.Reap(t.Context())
		time.Sleep(20 * time.Second)
		synctest.Wait()

		names := trashNames(t, s)
		if len(names) != 1 || !strings.HasPrefix(names[0], wsA) {
			t.Fatalf("the trash holds %v, want only the entry that cannot be removed", names)
		}
		var left []string
		_ = filepath.WalkDir(s.trashPath(names[0]), func(path string, d fs.DirEntry, _ error) error {
			if !d.IsDir() {
				left = append(left, filepath.Base(path))
			}
			return nil
		})
		if !slices.Equal(left, []string{"stuck", "stuck"}) {
			t.Fatalf("the entry still holds %v, want only what cannot be removed", left)
		}
		if want := []time.Duration{0, 1 * time.Second, 3 * time.Second, 7 * time.Second, 15 * time.Second}; !slices.Equal(tries, want) {
			t.Fatalf("it was tried at %v, want growing pauses: %v", tries, want)
		}
		if got := s.trashErrors.Load(); got != 5 {
			t.Fatalf("trash errors = %d, want one for each of the 5 tries", got)
		}
	})
}

func TestALargeEntryTakesTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := storeWith(t, newFakeKernel(), 100*gib, 200*gib)
		mustPut(t, s, wsA, sfs1)
		mustPut(t, s, wsB, sfs1)
		for i := range 5 {
			writeFiles(t, s, wsA, fmt.Sprintf("large-%d", i))
		}
		if err := errors.Join(s.Delete(wsA), s.Delete(wsB)); err != nil {
			t.Fatal(err)
		}
		s.onRemove = func(string) error {
			time.Sleep(reapSlice / 2)
			return nil
		}
		retries := map[string]reapRetry{}
		next := s.reapPass(t.Context(), retries)
		if names := trashNames(t, s); len(names) != 1 || !strings.HasPrefix(names[0], wsA) {
			t.Fatalf("after one pass the trash holds %v, want only the large entry", names)
		}
		if next.After(time.Now()) || s.trashErrors.Load() != 0 {
			t.Fatalf("the large entry is due at %v with %d errors, want it due now and none", next, s.trashErrors.Load())
		}
		for range 3 {
			next = s.reapPass(t.Context(), retries)
		}
		if names := trashNames(t, s); !next.IsZero() || len(names) != 0 {
			t.Fatalf("the trash still holds %v", names)
		}
	})
}

func TestAWorkspaceIsHeldToItsFilesInAnyNumberOfSFSs(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	sfss := []string{sfs1, sfs2, sfs3, "sfs-4444444444444444444d"}
	for _, sfs := range sfss {
		mustPut(t, s, wsA, sfs)
	}
	mustPut(t, s, wsB, sfs1)
	// Each in turn takes a third of the total, or all its limit leaves it.
	var total uint64
	for _, sfs := range sfss {
		project := k.project(t, s, wsA, sfs)
		files := min(k.limit(project).Files, testFileLimit/3+1)
		k.charge(project, Amount{Files: files})
		total += files
		if err := s.RebalanceAll(); err != nil {
			t.Fatal(err)
		}
	}
	// The last one had nothing left to take but its own directory.
	if total != testFileLimit+minLimitFiles {
		t.Fatalf("four SFSs took %d files, want the workspace's %d and the last one's directory", total, testFileLimit)
	}
	for _, sfs := range sfss {
		project := k.project(t, s, wsA, sfs)
		if used, limit, _ := k.Quota(project); limit.Files != used.Files || limit.Bytes != 100*gib {
			t.Errorf("in a workspace with no files left %s has %+v of %+v, want no file more and its bytes untouched", sfs, used, limit)
		}
	}
	if got := k.limit(k.project(t, s, wsB, sfs1)).Files; got != testFileLimit {
		t.Errorf("the other workspace's SFS may hold %d files, want %d", got, testFileLimit)
	}
	// A deleted SFS's files count until they are gone.
	if err := s.DeleteFilesystem(wsA, sfs1); err != nil {
		t.Fatal(err)
	}
	second := k.project(t, s, wsA, sfs2)
	if used, limit, _ := k.Quota(second); limit.Files != used.Files {
		t.Errorf("with the deleted SFS's files in the trash the next has %+v of %+v, want no file more", used, limit)
	}
}

// An SFS made before the store limited files gets its limit on the first pass.
func TestRebalanceLimitsTheFilesOfAnOlderSFS(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	project := k.project(t, s, wsA, sfs1)
	k.limits[project] = Amount{Bytes: 100 * gib}
	if err := s.RebalanceAll(); err != nil {
		t.Fatal(err)
	}
	if got := k.limit(project); got != (Amount{100 * gib, testFileLimit}) {
		t.Fatalf("after the first pass the limit is %+v, want its files limited too", got)
	}
}

func TestCheckLimitRefusesWhatXFSReadsAsNoLimit(t *testing.T) {
	for _, c := range []struct {
		id    uint32
		limit Amount
		ok    bool
	}{
		{1000, Amount{1, 1}, true},
		{1000, Amount{}, true}, // removes both
		{1000, Amount{Bytes: 1}, false},
		{1000, Amount{Files: 1}, false},
		{0, Amount{1, 1}, false},
	} {
		if err := checkLimit(c.id, c.limit); (err == nil) != c.ok {
			t.Errorf("checkLimit(%d, %+v) = %v, want it allowed: %v", c.id, c.limit, err, c.ok)
		}
	}
}
