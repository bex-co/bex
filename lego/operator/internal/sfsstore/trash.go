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
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// A delete renames a directory into <root>/.trash under the store's lock, and
// Reap, one goroutine, removes it outside the lock. An entry keeps its
// project and its limit until nothing is charged to it any more, so its files
// count towards their workspace until they are gone. Whatever is in the trash
// is work to do, so a restarted agent goes on where the last one stopped.
const (
	// trashDir must not carry FS_XFLAG_PROJINHERIT: a rename into a directory
	// that has the flag and another project fails with EXDEV.
	trashDir     = ".trash"
	trashDirMode = 0o700
	// deepSuffix names the directory beside an entry that takes what lies too
	// deep in it to be removed in place. The entry goes last, so a deep
	// directory never outlives the entry that says whose it is.
	deepSuffix = ".deep"

	// A tree is walked at most reapMaxDepth directories and reapMaxPath bytes
	// of names down, and what lies deeper is moved up first. So descriptors
	// and memory do not grow with the tree, and no path comes near the 8 KiB
	// past which AppArmor refuses every call on a file with ENAMETOOLONG.
	reapMaxDepth = 64
	reapMaxPath  = 2048
	// reapBatch is how many names of a directory are held at once.
	reapBatch = 1024
	// reapSlice is how long one entry is worked at before the next has its turn.
	reapSlice = 30 * time.Second
	// The pause before an entry that could not be finished is tried again
	// doubles from reapRetryMin to reapRetryMax.
	reapRetryMin = time.Second
	reapRetryMax = 5 * time.Minute
)

// errStillInUse is an emptied entry whose project is still charged for files:
// a process holds them open, or XFS frees them in the background.
var errStillInUse = errors.New("files are still in use")

// trashEntry is one directory in the trash. Its name is
// <workspace>.<sfs>.<unix ns>, or <workspace>.<unix ns> for what a workspace's
// directory held besides its SFSs.
type trashEntry struct {
	name string
	// workspace and since are zero for a name the agent does not give.
	workspace string
	since     time.Time
}

func (s *Store) trashPath(name string) string {
	return filepath.Join(s.cfg.Root, trashDir, name)
}

// moveAsideLocked renames dir into the trash as ids joined and the time, and
// wakes the reaper. It needs s.mu. On a volume without a free block the trash
// takes only the few names that fit in its inode; past them this fails with
// ENOSPC until the reaper has freed something, and bex-api asks again.
func (s *Store) moveAsideLocked(dir string, ids ...string) error {
	name := strings.Join(ids, ".") + "." + strconv.FormatInt(time.Now().UnixNano(), 10)
	if err := os.Rename(dir, s.trashPath(name)); err != nil {
		return err
	}
	select {
	case s.reapWake <- struct{}{}:
	default: // it is awake already
	}
	return nil
}

// trashEntries lists the trash, sorted by name. An entry and its deep
// directory are one.
func (s *Store) trashEntries() ([]trashEntry, error) {
	dirents, err := os.ReadDir(filepath.Join(s.cfg.Root, trashDir))
	if err != nil {
		return nil, err
	}
	var entries []trashEntry
	for _, dirent := range dirents {
		e := trashEntry{name: strings.TrimSuffix(dirent.Name(), deepSuffix)}
		if n := len(entries); n > 0 && entries[n-1].name == e.name {
			continue
		}
		ws, rest, _ := strings.Cut(e.name, ".")
		ns, err := strconv.ParseInt(rest[strings.LastIndex(rest, ".")+1:], 10, 64)
		if err == nil && workspaceIDPattern.MatchString(ws) {
			e.workspace, e.since = ws, time.Unix(0, ns)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// trashUsage is what a workspace's deleted SFSs still hold.
func (s *Store) trashUsage(ws string) (Amount, error) {
	entries, err := s.trashEntries()
	if err != nil {
		return Amount{}, err
	}
	var total Amount
	for _, e := range entries {
		if e.workspace != ws {
			continue
		}
		_, used, _, err := s.usage(s.trashPath(e.name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Amount{}, err
		}
		total.Bytes += used.Bytes
		total.Files += used.Files
	}
	return total, nil
}

// Reap empties the trash until ctx is done: what a restart left there, then
// each delete's as it comes.
func (s *Store) Reap(ctx context.Context) {
	retries := map[string]reapRetry{}
	for {
		var due <-chan time.Time
		if next := s.reapPass(ctx, retries); !next.IsZero() {
			due = time.After(time.Until(next))
		}
		select {
		case <-ctx.Done():
			return
		case <-s.reapWake:
		case <-due:
		}
	}
}

// reapRetry is when an entry that could not be finished is tried again.
type reapRetry struct {
	pause time.Duration
	at    time.Time
}

// reapPass gives each entry that is due one slice. It returns when the next
// one is due, and the zero time once the trash is empty.
func (s *Store) reapPass(ctx context.Context, retries map[string]reapRetry) time.Time {
	entries, err := s.trashEntries()
	if err != nil {
		s.trashErrors.Add(1)
		s.log.Error("listing the trash failed", "error", err)
		return time.Now().Add(reapRetryMax)
	}
	var next time.Time
	for _, e := range entries {
		retry := retries[e.name]
		if !time.Now().Before(retry.at) {
			err := s.reapEntry(ctx, e)
			if ctx.Err() != nil {
				return time.Time{}
			}
			switch {
			case err == nil:
				delete(retries, e.name)
				continue
			case errors.Is(err, context.DeadlineExceeded): // its slice is over, not its work
				retry = reapRetry{}
			default:
				retry.pause = min(max(2*retry.pause, reapRetryMin), reapRetryMax)
				retry.at = time.Now().Add(retry.pause)
				if !errors.Is(err, errStillInUse) {
					s.trashErrors.Add(1)
					s.log.Error("emptying a trash entry failed; it is tried again", "entry", e.name, "pause", retry.pause.String(), "error", err)
				}
			}
			retries[e.name] = retry
		}
		if at := cmp.Or(retry.at, time.Now()); next.IsZero() || at.Before(next) {
			next = at
		}
	}
	return next
}

// reapEntry works one slice at an entry. It returns nil once the entry is gone.
func (s *Store) reapEntry(ctx context.Context, e trashEntry) error {
	ctx, cancel := context.WithTimeout(ctx, reapSlice)
	defer cancel()
	trash, err := os.Open(filepath.Join(s.cfg.Root, trashDir))
	if err != nil {
		return err
	}
	defer closeQuietly(trash)
	r := &remover{ctx: ctx, onRemove: s.onRemove, trash: trash, deepName: e.name + deepSuffix, moved: time.Now().UnixNano()}
	defer r.close()
	// The deep directory is emptied even if the entry was not: what goes
	// frees space either way.
	err = r.emptyEntry(e.name)
	if deepErr := r.emptyEntry(r.deepName); err == nil {
		err = deepErr
	}
	if err != nil {
		return err
	}
	if err := ignoreNotExist(os.Remove(s.trashPath(r.deepName))); err != nil {
		return err
	}
	return s.finishEntry(e)
}

// finishEntry removes an emptied entry, then its project's limit, and gives
// what it held back to its workspace. The limit goes last, and only once
// nothing but the directory is charged to the project: until then a process
// with a file still open stays under it.
func (s *Store) finishEntry(e trashEntry) error {
	dir := s.trashPath(e.name)
	s.mu.Lock()
	defer s.mu.Unlock()
	project, used, _, err := s.usage(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if used.Files > 1 {
		return errStillInUse
	}
	if err := os.Remove(dir); err != nil {
		return err
	}
	s.log.Info("emptied a trash entry", "entry", e.name, "project", project)
	if e.workspace != "" {
		s.rebalanceAfterDeleteLocked(e.workspace)
	}
	if project == 0 {
		return nil
	}
	if err := s.cfg.Kernel.SetLimit(project, Amount{}); err != nil {
		// Nothing is charged to the project any more, and the next SFS given
		// its id gets its own limit.
		s.trashErrors.Add(1)
		s.log.Error("clearing a deleted project's limit failed", "entry", e.name, "project", project, "error", err)
	}
	return nil
}

// remover empties one trash entry. Every call it makes is relative to an open
// directory and none follows a symlink, so it cannot leave the trash.
type remover struct {
	ctx      context.Context
	onRemove func(name string) error
	trash    *os.File
	deepName string
	deep     *os.File // opened by the first moveUp
	moved    int64    // the last name given in deep; starts at the time, so a restart repeats none
}

func (r *remover) close() {
	if r.deep != nil {
		closeQuietly(r.deep)
	}
}

// emptyEntry empties the directory name of the trash, if it is there.
func (r *remover) emptyEntry(name string) error {
	dir, err := unlinkOrOpen(r.trash, name)
	if dir == nil {
		return err
	}
	defer closeQuietly(dir)
	return r.empty(dir, 0, 0)
}

// empty removes what is in dir, which lies depth directories and path bytes of
// names below its entry. A name that cannot be removed does not stop the ones
// after it; the first such error is returned.
func (r *remover) empty(dir *os.File, depth, path int) error {
	for {
		// From the start again until nothing is found: a filesystem may skip
		// names while others are removed, and moveUp adds some.
		if _, err := dir.Seek(0, io.SeekStart); err != nil {
			return err
		}
		var failed error
		found := false
		for {
			names, err := dir.Readdirnames(reapBatch)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			found = true
			for _, name := range names {
				err := r.remove(dir, name, depth, path+len(name)+1)
				if r.ctx.Err() != nil {
					return r.ctx.Err()
				}
				if failed == nil {
					failed = err
				}
			}
		}
		if !found || failed != nil {
			return failed
		}
	}
}

// remove removes name, whatever it is, from dir; path counts name too.
func (r *remover) remove(dir *os.File, name string, depth, path int) error {
	if r.onRemove != nil {
		if err := r.onRemove(name); err != nil {
			return err
		}
	}
	child, err := unlinkOrOpen(dir, name)
	if child == nil {
		return err
	}
	defer closeQuietly(child)
	if depth == reapMaxDepth || path > reapMaxPath {
		return r.moveUp(dir, name)
	}
	if err := r.empty(child, depth+1, path); err != nil {
		return err
	}
	return pathError("rmdir", name, unix.Unlinkat(int(dir.Fd()), name, unix.AT_REMOVEDIR))
}

// moveUp moves the directory name out of dir into the entry's deep directory,
// where it is removed from the top again. It keeps its project.
func (r *remover) moveUp(dir *os.File, name string) error {
	if r.deep == nil {
		err := unix.Mkdirat(int(r.trash.Fd()), r.deepName, trashDirMode)
		if err != nil && err != unix.EEXIST {
			return pathError("mkdir", r.deepName, err)
		}
		if r.deep, err = openDirAt(r.trash, r.deepName); err != nil {
			return err
		}
	}
	r.moved++
	return pathError("rename", name,
		unix.Renameat(int(dir.Fd()), name, int(r.deep.Fd()), strconv.FormatInt(r.moved, 36)))
}

// unlinkOrOpen unlinks name from dir, or opens it if it is a directory. Both
// answers are nil once name is gone.
func unlinkOrOpen(dir *os.File, name string) (*os.File, error) {
	unlinkErr := unix.Unlinkat(int(dir.Fd()), name, 0)
	switch unlinkErr {
	case nil, unix.ENOENT:
		return nil, nil
	case unix.EISDIR, unix.EPERM: // a directory: EPERM is POSIX's answer, EISDIR Linux's
	default:
		return nil, pathError("unlink", name, unlinkErr)
	}
	child, err := openDirAt(dir, name)
	if errors.Is(err, unix.ENOTDIR) {
		return nil, pathError("unlink", name, unlinkErr)
	}
	return child, ignoreNotExist(err)
}

// openDirAt opens the directory name of dir, never a symlink in its place.
func openDirAt(dir *os.File, name string) (*os.File, error) {
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, pathError("open", name, err)
	}
	return os.NewFile(uintptr(fd), name), nil
}

func pathError(op, name string, err error) error {
	if err == nil {
		return nil
	}
	return &os.PathError{Op: op, Path: name, Err: err}
}

func ignoreNotExist(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func closeQuietly(c io.Closer) {
	_ = c.Close()
}
