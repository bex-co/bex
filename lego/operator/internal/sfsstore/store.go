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

// Package sfsstore is the agent of the shared-filesystem store (w6/m888,
// docs/ADR104-sandbox-render-parity.md § Shared filesystems). The store is one
// XFS filesystem mounted with prjquota and exported over NFS; a workspace's
// shared filesystems (SFSs) are the directories <root>/<workspace>-sandbox/<sfs>.
// Each SFS directory is its own XFS project with a hard block limit, so a
// write past it fails with ENOSPC. The agent, a sidecar of the store's pod,
// creates those directories and limits for bex-api, holds each workspace to
// its total, deletes one SFS or a workspace's whole tree, and exports the
// usage gauge.
package sfsstore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

var (
	workspaceIDPattern = regexp.MustCompile(`^tea-[0-9a-v]{20}$`)
	sfsIDPattern       = regexp.MustCompile(`^sfs-[0-9a-v]{20}$`)

	// ErrInvalidID is a workspace or SFS id that does not match bex's id
	// format. Nothing on disk is touched for one.
	ErrInvalidID = errors.New("invalid id")
	// ErrNotFound is a workspace with no directory in the store.
	ErrNotFound = errors.New("not found")
)

const (
	workspaceDirSuffix = "-sandbox"
	// firstProjectID is the project id of an empty store's first SFS. Ids
	// below it stay free for anything an operator sets by hand; 0 is the
	// default project every other file belongs to.
	firstProjectID = 1000
	// minLimitBytes is the smallest cap: XFS reads a zero hard limit as no
	// limit at all, so an SFS with nothing left to take gets one 4 KiB block.
	minLimitBytes = 4096

	workspaceDirMode = 0o755
	// sfsDirMode lets every sandbox uid write the SFS root.
	sfsDirMode = 0o777
)

// Config configures a Store.
type Config struct {
	// Root is the exported tree, which holds the <workspace>-sandbox directories.
	Root string
	// FilesystemLimit caps each SFS in bytes; WorkspaceLimit caps the sum of
	// a workspace's SFSs.
	FilesystemLimit, WorkspaceLimit uint64
	// Kernel sets project ids and limits. nil is --quota=none: directories
	// are made the same way, nothing is enforced, usage is measured by walking
	// the tree, and limits are reported as computed.
	Kernel Kernel
	Logger *slog.Logger
}

// Filesystem is one SFS's state.
type Filesystem struct {
	ID         string `json:"id"`
	UsedBytes  uint64 `json:"usedBytes"`
	LimitBytes uint64 `json:"limitBytes"`

	project uint32
}

// Workspace is a workspace's SFSs, sorted by id.
type Workspace struct {
	WorkspaceID string       `json:"workspaceId"`
	UsedBytes   uint64       `json:"usedBytes"`
	Filesystems []Filesystem `json:"filesystems"`
}

// WorkspaceUsage is one workspace's total.
type WorkspaceUsage struct {
	WorkspaceID string `json:"workspaceId"`
	UsedBytes   uint64 `json:"usedBytes"`
}

// Store manages the SFS directories under one root. One replica runs per
// store, so a process-local mutex serializes everything that changes the tree
// or a limit: creates, deletes and rebalance passes. Reads take no lock and
// skip what a concurrent delete removed.
type Store struct {
	cfg Config
	log *slog.Logger

	mu sync.Mutex
	// highestProject is the highest project id this process assigned, so an
	// id is never handed out twice while it runs (see nextProjectLocked).
	highestProject uint32

	rebalanceErrors atomic.Uint64
}

// New checks the configuration and returns a Store.
func New(cfg Config) (*Store, error) {
	if cfg.FilesystemLimit == 0 || cfg.WorkspaceLimit == 0 {
		return nil, errors.New("the filesystem and workspace limits must be positive")
	}
	info, err := os.Stat(cfg.Root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("store root %s is not a directory", cfg.Root)
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Store{cfg: cfg, log: logger}, nil
}

// workspaceDir is the only way a workspace id becomes a path: it refuses
// anything but a valid id, so no request can name a path outside the root.
func (s *Store) workspaceDir(ws string) (string, error) {
	if !workspaceIDPattern.MatchString(ws) {
		return "", fmt.Errorf("%w: workspace id %q", ErrInvalidID, ws)
	}
	return filepath.Join(s.cfg.Root, ws+workspaceDirSuffix), nil
}

// filesystemDir is the only way an SFS id becomes a path.
func (s *Store) filesystemDir(ws, sfs string) (string, error) {
	wsDir, err := s.workspaceDir(ws)
	if err != nil {
		return "", err
	}
	if !sfsIDPattern.MatchString(sfs) {
		return "", fmt.Errorf("%w: shared filesystem id %q", ErrInvalidID, sfs)
	}
	return filepath.Join(wsDir, sfs), nil
}

// workspaceIDs lists the workspaces with a directory under the root, sorted.
// Entries that are not <valid id>-sandbox directories are ignored.
func (s *Store) workspaceIDs() ([]string, error) {
	entries, err := os.ReadDir(s.cfg.Root)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, entry := range entries {
		ws, ok := strings.CutSuffix(entry.Name(), workspaceDirSuffix)
		if ok && entry.IsDir() && workspaceIDPattern.MatchString(ws) {
			ids = append(ids, ws)
		}
	}
	return ids, nil
}

// filesystemIDs lists a workspace's SFS directories, sorted. A workspace with
// no directory answers ErrNotFound.
func (s *Store) filesystemIDs(ws string) ([]string, error) {
	wsDir, err := s.workspaceDir(ws)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(wsDir)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.IsDir()) {
		return nil, fmt.Errorf("%w: workspace %s has no shared filesystems", ErrNotFound, ws)
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(wsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: workspace %s has no shared filesystems", ErrNotFound, ws)
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, entry := range entries {
		if entry.IsDir() && sfsIDPattern.MatchString(entry.Name()) {
			ids = append(ids, entry.Name())
		}
	}
	return ids, nil
}

// Put creates an SFS, or finds it, and returns its numbers. A new SFS gets
// its own project and its limit before Put returns, so no write can land
// outside the quota. An existing one keeps its project id. Creating an SFS
// past the workspace cap is not refused: an empty SFS uses nothing.
func (s *Store) Put(ws, sfs string) (Filesystem, error) {
	wsDir, err := s.workspaceDir(ws)
	if err != nil {
		return Filesystem{}, err
	}
	dir, err := s.filesystemDir(ws, sfs)
	if err != nil {
		return Filesystem{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := ensureDir(wsDir, workspaceDirMode); err != nil {
		return Filesystem{}, err
	}
	created, err := ensureDir(dir, sfsDirMode)
	if err != nil {
		return Filesystem{}, err
	}
	if s.cfg.Kernel != nil {
		if err := s.ensureProjectLocked(dir, created); err != nil {
			return Filesystem{}, err
		}
	} else if created {
		s.log.Info("created shared filesystem", "workspace", ws, "filesystem", sfs)
	}
	filesystems, err := s.rebalanceLocked(ws)
	if err != nil {
		return Filesystem{}, err
	}
	for _, f := range filesystems {
		if f.ID == sfs {
			return f, nil
		}
	}
	return Filesystem{}, fmt.Errorf("shared filesystem %s/%s vanished while it was created", ws, sfs)
}

// ensureDir makes dir with mode, chmodding it so the umask cannot strip bits,
// and reports whether it made it. An existing directory is left as it is; any
// other file in its place is an error. The agent runs as root, so what it
// makes is root-owned.
func ensureDir(dir string, mode fs.FileMode) (bool, error) {
	err := os.Mkdir(dir, mode)
	if errors.Is(err, fs.ErrExist) {
		info, statErr := os.Lstat(dir)
		if statErr != nil {
			return false, statErr
		}
		if !info.IsDir() {
			return false, fmt.Errorf("%s exists and is not a directory", dir)
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, os.Chmod(dir, mode)
}

// ensureProjectLocked gives dir a fresh project id when it is new or has
// none (its setup a crash cut short; it also gets its mode again). A new
// directory gets one even if it inherited an id from a parent carrying
// FS_XFLAG_PROJINHERIT, so no two SFSs ever share a project.
func (s *Store) ensureProjectLocked(dir string, created bool) error {
	if !created {
		id, err := s.cfg.Kernel.ProjectID(dir)
		if err != nil || id != 0 {
			return err
		}
	}
	if err := os.Chmod(dir, sfsDirMode); err != nil {
		return err
	}
	id, err := s.nextProjectLocked()
	if err != nil {
		return err
	}
	if err := s.cfg.Kernel.SetProject(dir, id); err != nil {
		return err
	}
	s.highestProject = id
	s.log.Info("created shared filesystem", "directory", dir, "project", id)
	return nil
}

// nextProjectLocked picks a project id no SFS directory holds: one past the
// highest id found on any SFS directory in the store, or assigned by this
// process, starting at firstProjectID. An id comes back only when the SFS that
// held the highest one is gone, after a restart: Delete cleared that
// project's limit and removed every file charged to it before it removed the
// directory, so the new SFS starts from an empty, unlimited project and gets
// its own limit before Put returns.
func (s *Store) nextProjectLocked() (uint32, error) {
	highest := max(s.highestProject, firstProjectID-1)
	workspaces, err := s.workspaceIDs()
	if err != nil {
		return 0, err
	}
	for _, ws := range workspaces {
		ids, err := s.filesystemIDs(ws)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return 0, err
		}
		for _, sfs := range ids {
			dir, err := s.filesystemDir(ws, sfs)
			if err != nil {
				return 0, err
			}
			id, err := s.cfg.Kernel.ProjectID(dir)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return 0, err
			}
			highest = max(highest, id)
		}
	}
	if highest == math.MaxUint32 {
		return 0, errors.New("no XFS project id is left above the highest one in use")
	}
	return highest + 1, nil
}

// measure reads a workspace's SFSs. Under XFS the limit is the one the kernel
// enforces; under --quota=none it is left 0 for the caller. An SFS that a
// concurrent delete removed is skipped.
func (s *Store) measure(ws string, ids []string) ([]Filesystem, error) {
	filesystems := make([]Filesystem, 0, len(ids))
	for _, sfs := range ids {
		dir, err := s.filesystemDir(ws, sfs)
		if err != nil {
			return nil, err
		}
		f := Filesystem{ID: sfs}
		if s.cfg.Kernel == nil {
			f.UsedBytes, err = walkUsage(dir)
		} else {
			f.project, err = s.cfg.Kernel.ProjectID(dir)
			if err == nil && f.project != 0 {
				f.UsedBytes, f.LimitBytes, err = s.cfg.Kernel.Quota(f.project)
			}
		}
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("measure %s/%s: %w", ws, sfs, err)
		}
		filesystems = append(filesystems, f)
	}
	return filesystems, nil
}

// caps is each SFS's hard limit given what each uses: an SFS may take what it
// uses plus all the workspace has left, up to the filesystem cap, and never
// less than minLimitBytes.
//
//	remaining = max(0, workspaceLimit − Σ used)
//	limit_i   = min(filesystemLimit, used_i + remaining)
//
// So an SFS never passes filesystemLimit, and once a workspace's total
// reaches workspaceLimit every limit equals its usage and the next write
// fails. Each SFS may take the whole remainder, so between two passes the
// workspace can overshoot its cap by at most what its SFSs write in that
// interval (never more than (n−1) × the remainder at the last pass); the
// next pass then stops it there.
func caps(used []uint64, filesystemLimit, workspaceLimit uint64) []uint64 {
	var total uint64
	for _, u := range used {
		total += u
	}
	var remaining uint64
	if total < workspaceLimit {
		remaining = workspaceLimit - total
	}
	limits := make([]uint64, len(used))
	for i, u := range used {
		limits[i] = max(minLimitBytes, min(filesystemLimit, u+remaining))
	}
	return limits
}

// rebalanceLocked sets the limits of one workspace's SFSs to caps, writing
// only those that changed, and returns the workspace's SFSs. An SFS found
// without a project (a create a crash cut short) gets one first.
func (s *Store) rebalanceLocked(ws string) ([]Filesystem, error) {
	ids, err := s.filesystemIDs(ws)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if s.cfg.Kernel != nil {
		for _, sfs := range ids {
			dir, err := s.filesystemDir(ws, sfs)
			if err != nil {
				return nil, err
			}
			if err := s.ensureProjectLocked(dir, false); err != nil {
				return nil, err
			}
		}
	}
	filesystems, err := s.measure(ws, ids)
	if err != nil {
		return nil, err
	}
	used := make([]uint64, len(filesystems))
	for i, f := range filesystems {
		used[i] = f.UsedBytes
	}
	for i, limit := range caps(used, s.cfg.FilesystemLimit, s.cfg.WorkspaceLimit) {
		f := &filesystems[i]
		if s.cfg.Kernel != nil && f.LimitBytes != limit {
			if err := s.cfg.Kernel.SetLimit(f.project, limit); err != nil {
				return nil, fmt.Errorf("limit %s/%s: %w", ws, f.ID, err)
			}
		}
		f.LimitBytes = limit
	}
	return filesystems, nil
}

// Workspace reads a workspace's SFSs; ErrNotFound when it has no directory.
func (s *Store) Workspace(ws string) (Workspace, error) {
	ids, err := s.filesystemIDs(ws)
	if err != nil {
		return Workspace{}, err
	}
	filesystems, err := s.measure(ws, ids)
	if err != nil {
		return Workspace{}, err
	}
	w := Workspace{WorkspaceID: ws, Filesystems: filesystems}
	used := make([]uint64, len(filesystems))
	for i, f := range filesystems {
		w.UsedBytes += f.UsedBytes
		used[i] = f.UsedBytes
	}
	if s.cfg.Kernel == nil {
		for i, limit := range caps(used, s.cfg.FilesystemLimit, s.cfg.WorkspaceLimit) {
			w.Filesystems[i].LimitBytes = limit
		}
	}
	return w, nil
}

// Workspaces reads every workspace's total, sorted by id.
func (s *Store) Workspaces() ([]WorkspaceUsage, error) {
	ids, err := s.workspaceIDs()
	if err != nil {
		return nil, err
	}
	usage := make([]WorkspaceUsage, 0, len(ids))
	for _, ws := range ids {
		w, err := s.Workspace(ws)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		usage = append(usage, WorkspaceUsage{WorkspaceID: ws, UsedBytes: w.UsedBytes})
	}
	return usage, nil
}

// Delete clears the limit of each of a workspace's SFS projects, then removes
// the workspace's tree. An absent workspace is already deleted. The tree is
// removed under the lock, so no project id it held is handed out while files
// charged to it remain.
func (s *Store) Delete(ws string) error {
	wsDir, err := s.workspaceDir(ws)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := s.filesystemIDs(ws)
	if errors.Is(err, ErrNotFound) {
		// Nothing of ours is there; RemoveAll drops a stray non-directory
		// without following it.
		return os.RemoveAll(wsDir)
	}
	if err != nil {
		return err
	}
	if s.cfg.Kernel != nil {
		for _, sfs := range ids {
			dir, err := s.filesystemDir(ws, sfs)
			if err != nil {
				return err
			}
			if err := s.clearLimitLocked(ws, sfs, dir); err != nil {
				return err
			}
		}
	}
	if err := os.RemoveAll(wsDir); err != nil {
		return err
	}
	s.log.Info("deleted workspace's shared filesystems", "workspace", ws, "filesystems", len(ids))
	return nil
}

// DeleteFilesystem clears one SFS's project limit, removes its directory and
// gives what it used back to the workspace's other SFSs (Render's
// delete-shared-filesystem, w8-routine/m986). An absent SFS is already
// deleted. As in Delete, the limit is cleared and the directory removed under
// the lock, so no project id it held is handed out while files charged to it
// remain.
func (s *Store) DeleteFilesystem(ws, sfs string) error {
	dir, err := s.filesystemDir(ws, sfs)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		if err := s.clearLimitLocked(ws, sfs, dir); err != nil {
			return err
		}
	}
	// RemoveAll drops a stray non-directory without following it.
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	s.log.Info("deleted shared filesystem", "workspace", ws, "filesystem", sfs)
	if _, err := s.rebalanceLocked(ws); err != nil {
		s.rebalanceErrors.Add(1)
		s.log.Error("rebalance after a delete failed; the next pass retries it", "workspace", ws, "error", err)
	}
	return nil
}

// clearLimitLocked clears the project limit of SFS directory dir, if it has a
// project, before the directory is removed. It needs s.mu.
func (s *Store) clearLimitLocked(ws, sfs, dir string) error {
	if s.cfg.Kernel == nil {
		return nil
	}
	id, err := s.cfg.Kernel.ProjectID(dir)
	if err != nil || id == 0 {
		return err
	}
	if err := s.cfg.Kernel.SetLimit(id, 0); err != nil {
		return fmt.Errorf("clear %s/%s's limit: %w", ws, sfs, err)
	}
	return nil
}

// RebalanceAll runs one pass over every workspace, counting each failure in
// bex_sfs_rebalance_errors_total. The lock is taken per workspace, so a
// create waits for one workspace's pass, not the store's.
func (s *Store) RebalanceAll() error {
	ids, err := s.workspaceIDs()
	if err != nil {
		s.rebalanceErrors.Add(1)
		return err
	}
	var errs []error
	for _, ws := range ids {
		s.mu.Lock()
		_, err := s.rebalanceLocked(ws)
		s.mu.Unlock()
		if err != nil {
			s.rebalanceErrors.Add(1)
			errs = append(errs, fmt.Errorf("workspace %s: %w", ws, err))
		}
	}
	return errors.Join(errs...)
}

// Run rebalances every interval until ctx is done.
func (s *Store) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.RebalanceAll(); err != nil {
			s.log.Error("rebalance pass failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// walkUsage is --quota=none's usage: the blocks allocated to the regular
// files under dir, as du counts them. Symlinks are not followed, and entries
// removed during the walk are skipped.
func walkUsage(dir string) (uint64, error) {
	var total uint64
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path != dir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			total += uint64(st.Blocks) * basicBlock
		} else {
			total += uint64(info.Size())
		}
		return nil
	})
	return total, err
}
