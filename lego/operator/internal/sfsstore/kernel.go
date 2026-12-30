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
)

// Kernel is what the store asks of the kernel's XFS project quotas. The Linux
// implementation (OpenXFS) makes the raw syscalls; tests use a fake, so the
// store's logic runs on any OS. A nil Kernel is --quota=none.
type Kernel interface {
	// ProjectID reads dir's XFS project id (FS_IOC_FSGETXATTR); 0 when it has
	// none. A missing dir answers an error wrapping fs.ErrNotExist.
	ProjectID(dir string) (uint32, error)
	// SetProject gives dir the project id and FS_XFLAG_PROJINHERIT
	// (FS_IOC_FSSETXATTR), so everything created under it is charged to id.
	SetProject(dir string, id uint32) error
	// Quota reads what is charged to a project and its hard limits
	// (Q_XGETQUOTA); zero for a project nothing was ever charged to.
	Quota(id uint32) (used, limit Amount, err error)
	// SetLimit sets a project's hard limits and clears its soft ones
	// (Q_XSETQLIM); the zero Amount removes them. XFS reads a 0 as no limit,
	// so one of the two alone is refused (checkLimit). id 0 is refused too:
	// XFS reads the limits of id 0 as the default for every project.
	SetLimit(id uint32, limit Amount) error
}

// checkLimit refuses what no SetLimit may write.
func checkLimit(id uint32, limit Amount) error {
	if id == 0 {
		return errors.New("refusing to set a limit on project 0: XFS reads it as every project's default")
	}
	if (limit.Bytes == 0) != (limit.Files == 0) {
		return fmt.Errorf("refusing to limit project %d to %d bytes and %d files: XFS reads 0 as no limit", id, limit.Bytes, limit.Files)
	}
	return nil
}

// The Linux UAPI this package speaks, checked against include/uapi/linux/fs.h,
// dqblk_xfs.h, quota.h and magic.h (Linux 6.12). golang.org/x/sys/unix
// v0.50.0 defines none of the fsxattr or XFS quota names. abi_test.go holds
// the struct sizes and offsets and rederives the ioctl numbers; the flag
// values, which only kernel_linux.go uses, are there.
const (
	// _IOR('X', 31, struct fsxattr) and _IOW('X', 32, struct fsxattr).
	fsIocFsgetxattr = 0x801c581f
	fsIocFssetxattr = 0x401c5820

	// XQM_CMD(x) = ('X'<<8)+x; the first argument of QCMD.
	qXGetQuota  = 0x5803 // Q_XGETQUOTA: a dquot's limits and usage
	qXSetQLim   = 0x5804 // Q_XSETQLIM: set a dquot's limits
	qXGetQStatV = 0x5808 // Q_XGETQSTATV: the filesystem's quota state
	prjQuota    = 2      // PRJQUOTA

	// basicBlock is the unit of fs_disk_quota's block counts (BBs).
	basicBlock = 512
)

// prjQcmd is QCMD(cmd, PRJQUOTA) from include/uapi/linux/quota.h,
// (cmd << SUBCMDSHIFT) | (type & SUBCMDMASK): every call here is about
// project quotas.
func prjQcmd(cmd uint32) uint32 {
	return cmd<<8 | prjQuota&0xff
}

// fsxattr is struct fsxattr (28 bytes).
type fsxattr struct {
	Xflags     uint32
	Extsize    uint32
	Nextents   uint32
	Projid     uint32
	Cowextsize uint32
	Pad        [8]byte
}

// fsDiskQuota is struct fs_disk_quota (112 bytes). Block counts are BBs.
type fsDiskQuota struct {
	Version      int8
	Flags        int8
	Fieldmask    uint16
	ID           uint32
	BlkHardlimit uint64
	BlkSoftlimit uint64
	InoHardlimit uint64
	InoSoftlimit uint64
	Bcount       uint64
	Icount       uint64
	Itimer       int32
	Btimer       int32
	Iwarns       uint16
	Bwarns       uint16
	ItimerHi     int8
	BtimerHi     int8
	RtbtimerHi   int8
	Padding2     int8
	RtbHardlimit uint64
	RtbSoftlimit uint64
	Rtbcount     uint64
	Rtbtimer     int32
	Rtbwarns     uint16
	Padding3     int16
	Padding4     [8]byte
}

// fsQfilestatv is struct fs_qfilestatv (24 bytes).
type fsQfilestatv struct {
	Ino      uint64
	Nblks    uint64
	Nextents uint32
	Pad      uint32
}

// fsQuotaStatv is struct fs_quota_statv (160 bytes).
type fsQuotaStatv struct {
	Version      int8
	Pad1         uint8
	Flags        uint16
	Incoredqs    uint32
	Uquota       fsQfilestatv
	Gquota       fsQfilestatv
	Pquota       fsQfilestatv
	Btimelimit   int32
	Itimelimit   int32
	Rtbtimelimit int32
	Bwarnlimit   uint16
	Iwarnlimit   uint16
	Rtbwarnlimit uint16
	Pad3         uint16
	Pad4         uint32
	Pad2         [7]uint64
}

// bytesToBlocks rounds a byte count up to whole basic blocks.
func bytesToBlocks(n uint64) uint64 {
	blocks := n / basicBlock
	if n%basicBlock != 0 {
		blocks++
	}
	return blocks
}
