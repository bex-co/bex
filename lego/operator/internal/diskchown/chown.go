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

// Package diskchown initializes a newly created persistent disk's mount root
// for a non-root container image (docs/ADR082-persistent-disks.md § D3,
// w6/m716). It changes only the mount root directory itself, never recursively,
// and only while the volume is still fresh (owned by 0:0 and holding nothing
// beyond an optional ext4 lost+found entry).
package diskchown

import (
	"errors"
	"fmt"
	"math"
	"os"
	"syscall"
)

const lostAndFound = "lost+found"

// EnsureFreshRootOwner sets mountPath's owner to uid:gid when mountPath is a
// fresh root-owned volume directory (uid 0, gid 0, containing at most
// lost+found). It never recurses and never changes file modes. changed reports
// whether chown ran.
func EnsureFreshRootOwner(mountPath string, uid, gid int64) (bool, error) {
	return ensureFreshRootOwner(mountPath, uid, gid, statOwner, os.Chown)
}

func ensureFreshRootOwner(
	mountPath string,
	uid, gid int64,
	ownerOf func(os.FileInfo) (uint32, uint32, error),
	chown func(path string, uid, gid int) error,
) (bool, error) {
	if mountPath == "" {
		return false, errors.New("mount path is required")
	}
	if uid <= 0 || uid > math.MaxInt32 || gid < 0 || gid > math.MaxInt32 {
		return false, fmt.Errorf("invalid target owner %d:%d", uid, gid)
	}
	info, err := os.Lstat(mountPath)
	if err != nil {
		return false, fmt.Errorf("stat %s: %w", mountPath, err)
	}
	if !info.Mode().IsDir() {
		return false, fmt.Errorf("%s is not a directory", mountPath)
	}
	rootUID, rootGID, err := ownerOf(info)
	if err != nil {
		return false, fmt.Errorf("read owner of %s: %w", mountPath, err)
	}
	// Already owned by a non-root user or group (initialized on an earlier
	// start, or restored from a snapshot with its own ownership): leave it
	// untouched without even reading its entries.
	if rootUID != 0 || rootGID != 0 {
		return false, nil
	}
	entries, err := os.ReadDir(mountPath)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", mountPath, err)
	}
	for _, entry := range entries {
		if entry.Name() != lostAndFound {
			return false, nil
		}
	}
	if err := chown(mountPath, int(uid), int(gid)); err != nil {
		return false, fmt.Errorf("chown %s to %d:%d: %w", mountPath, uid, gid, err)
	}
	return true, nil
}

func statOwner(info os.FileInfo) (uint32, uint32, error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, errors.New("unsupported stat payload")
	}
	return st.Uid, st.Gid, nil
}
