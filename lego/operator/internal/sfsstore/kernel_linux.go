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
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Flag values from the same headers as kernel.go's numbers.
const (
	// FS_XFLAG_PROJINHERIT: files and directories created under a directory
	// carrying it take its project id.
	fsXflagProjinherit = 0x00000200

	fsDquotVersion   = 1      // FS_DQUOT_VERSION
	fsProjQuota      = 1 << 1 // FS_PROJ_QUOTA (fs_disk_quota.d_flags)
	fsDqIsoft        = 1 << 0 // FS_DQ_ISOFT (fs_disk_quota.d_fieldmask)
	fsDqIhard        = 1 << 1 // FS_DQ_IHARD
	fsDqBsoft        = 1 << 2 // FS_DQ_BSOFT
	fsDqBhard        = 1 << 3 // FS_DQ_BHARD
	fsQstatvVersion1 = 1      // FS_QSTATV_VERSION1
	fsQuotaPdqAcct   = 1 << 4 // FS_QUOTA_PDQ_ACCT (fs_quota_statv.qs_flags)
	fsQuotaPdqEnfd   = 1 << 5 // FS_QUOTA_PDQ_ENFD
)

// XFS is the Kernel of an XFS filesystem mounted with prjquota. It makes the
// raw syscalls, so the agent needs no xfsprogs in the distroless image: the
// fsxattr ioctls on each SFS directory and quotactl_fd(2) (Linux 5.14+) on a
// descriptor of the store's root. quotactl needs CAP_SYS_ADMIN.
type XFS struct {
	root   string
	rootFD int
}

// OpenXFS opens the store's root and checks that it is on XFS with project
// quotas accounted and enforced, so a store mounted without prjquota (or with
// pqnoenforce) fails at start instead of serving filesystems no limit holds.
func OpenXFS(root string) (*XFS, error) {
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: root, Err: err}
	}
	k := &XFS{root: root, rootFD: fd}
	if err := k.check(); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	return k, nil
}

func (k *XFS) check() error {
	var st unix.Statfs_t
	if err := unix.Fstatfs(k.rootFD, &st); err != nil {
		return &os.PathError{Op: "statfs", Path: k.root, Err: err}
	}
	if st.Type != unix.XFS_SUPER_MAGIC {
		return fmt.Errorf("%s is not on an XFS filesystem (statfs type %#x); run with --quota=none where XFS project quotas are unavailable", k.root, st.Type)
	}
	stat := fsQuotaStatv{Version: fsQstatvVersion1}
	if _, _, errno := unix.Syscall6(unix.SYS_QUOTACTL_FD, uintptr(k.rootFD), uintptr(prjQcmd(qXGetQStatV)),
		0, uintptr(unsafe.Pointer(&stat)), 0, 0); errno != 0 {
		return fmt.Errorf("read the quota state of %s (Q_XGETQSTATV): %w", k.root, errno)
	}
	const want = fsQuotaPdqAcct | fsQuotaPdqEnfd
	if stat.Flags&want != want {
		return fmt.Errorf("project quotas are not accounted and enforced on %s (qs_flags %#x); mount it with prjquota", k.root, stat.Flags)
	}
	return nil
}

// Close releases the root descriptor.
func (k *XFS) Close() error {
	return unix.Close(k.rootFD)
}

// openDir opens dir itself, never a symlink in its place.
func openDir(dir string) (int, error) {
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, &os.PathError{Op: "open", Path: dir, Err: err}
	}
	return fd, nil
}

func getxattr(fd int, attr *fsxattr) error {
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), fsIocFsgetxattr, uintptr(unsafe.Pointer(attr))); errno != 0 {
		return errno
	}
	return nil
}

// ProjectID implements Kernel.
func (k *XFS) ProjectID(dir string) (uint32, error) {
	fd, err := openDir(dir)
	if err != nil {
		return 0, err
	}
	defer func() { _ = unix.Close(fd) }()
	var attr fsxattr
	if err := getxattr(fd, &attr); err != nil {
		return 0, &os.PathError{Op: "FS_IOC_FSGETXATTR", Path: dir, Err: err}
	}
	return attr.Projid, nil
}

// SetProject implements Kernel. It reads the attributes first and changes
// only the project id and the inherit flag, as xfs_quota's `project -s` does.
func (k *XFS) SetProject(dir string, id uint32) error {
	fd, err := openDir(dir)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fd) }()
	var attr fsxattr
	if err := getxattr(fd, &attr); err != nil {
		return &os.PathError{Op: "FS_IOC_FSGETXATTR", Path: dir, Err: err}
	}
	attr.Projid = id
	attr.Xflags |= fsXflagProjinherit
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), fsIocFssetxattr, uintptr(unsafe.Pointer(&attr))); errno != 0 {
		return &os.PathError{Op: "FS_IOC_FSSETXATTR", Path: dir, Err: errno}
	}
	return nil
}

// Quota implements Kernel. XFS answers ENOENT for a project with no dquot
// (nothing charged and no limit), which is 0 used. ESRCH (project quotas off)
// stays an error: OpenXFS checked they were on, so it means they went away.
// The usage is the dquot's reserved blocks and inodes, delayed allocations
// included, which is what the hard limits are checked against.
func (k *XFS) Quota(id uint32) (used, limit Amount, err error) {
	var dq fsDiskQuota
	_, _, errno := unix.Syscall6(unix.SYS_QUOTACTL_FD, uintptr(k.rootFD), uintptr(prjQcmd(qXGetQuota)),
		uintptr(id), uintptr(unsafe.Pointer(&dq)), 0, 0)
	switch {
	case errno == unix.ENOENT:
		return Amount{}, Amount{}, nil
	case errno != 0:
		return Amount{}, Amount{}, fmt.Errorf("read project %d's quota (Q_XGETQUOTA): %w", id, errno)
	}
	return Amount{Bytes: dq.Bcount * basicBlock, Files: dq.Icount},
		Amount{Bytes: dq.BlkHardlimit * basicBlock, Files: dq.InoHardlimit}, nil
}

// SetLimit implements Kernel. XFS rounds the bytes up to whole filesystem
// blocks.
func (k *XFS) SetLimit(id uint32, limit Amount) error {
	if err := checkLimit(id, limit); err != nil {
		return err
	}
	dq := fsDiskQuota{
		Version:      fsDquotVersion,
		Flags:        fsProjQuota,
		Fieldmask:    fsDqBhard | fsDqBsoft | fsDqIhard | fsDqIsoft,
		ID:           id,
		BlkHardlimit: bytesToBlocks(limit.Bytes),
		InoHardlimit: limit.Files,
	}
	if _, _, errno := unix.Syscall6(unix.SYS_QUOTACTL_FD, uintptr(k.rootFD), uintptr(prjQcmd(qXSetQLim)),
		uintptr(id), uintptr(unsafe.Pointer(&dq)), 0, 0); errno != 0 {
		return fmt.Errorf("set project %d's limit to %d bytes and %d files (Q_XSETQLIM): %w", id, limit.Bytes, limit.Files, errno)
	}
	return nil
}
