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
	"testing"
	"unsafe"
)

// The structs the syscalls read and write must have the kernel's layout to
// the byte (include/uapi/linux/fs.h and dqblk_xfs.h); a wrong size or offset
// would make the kernel read limits from the wrong field.
func TestABIStructLayoutsMatchTheLinuxUAPI(t *testing.T) {
	var dq fsDiskQuota
	var stat fsQuotaStatv
	for _, c := range []struct {
		name      string
		got, want uintptr
	}{
		{"sizeof(struct fsxattr)", unsafe.Sizeof(fsxattr{}), 28},
		{"offsetof(fsxattr, fsx_projid)", unsafe.Offsetof(fsxattr{}.Projid), 12},
		{"sizeof(struct fs_disk_quota)", unsafe.Sizeof(dq), 112},
		{"offsetof(fs_disk_quota, d_id)", unsafe.Offsetof(dq.ID), 4},
		{"offsetof(fs_disk_quota, d_blk_hardlimit)", unsafe.Offsetof(dq.BlkHardlimit), 8},
		{"offsetof(fs_disk_quota, d_blk_softlimit)", unsafe.Offsetof(dq.BlkSoftlimit), 16},
		{"offsetof(fs_disk_quota, d_ino_hardlimit)", unsafe.Offsetof(dq.InoHardlimit), 24},
		{"offsetof(fs_disk_quota, d_ino_softlimit)", unsafe.Offsetof(dq.InoSoftlimit), 32},
		{"offsetof(fs_disk_quota, d_bcount)", unsafe.Offsetof(dq.Bcount), 40},
		{"offsetof(fs_disk_quota, d_icount)", unsafe.Offsetof(dq.Icount), 48},
		{"offsetof(fs_disk_quota, d_itimer)", unsafe.Offsetof(dq.Itimer), 56},
		{"offsetof(fs_disk_quota, d_itimer_hi)", unsafe.Offsetof(dq.ItimerHi), 68},
		{"offsetof(fs_disk_quota, d_rtb_hardlimit)", unsafe.Offsetof(dq.RtbHardlimit), 72},
		{"offsetof(fs_disk_quota, d_rtbtimer)", unsafe.Offsetof(dq.Rtbtimer), 96},
		{"offsetof(fs_disk_quota, d_padding4)", unsafe.Offsetof(dq.Padding4), 104},
		{"sizeof(struct fs_qfilestatv)", unsafe.Sizeof(fsQfilestatv{}), 24},
		{"sizeof(struct fs_quota_statv)", unsafe.Sizeof(stat), 160},
		{"offsetof(fs_quota_statv, qs_flags)", unsafe.Offsetof(stat.Flags), 2},
		{"offsetof(fs_quota_statv, qs_pquota)", unsafe.Offsetof(stat.Pquota), 56},
		{"offsetof(fs_quota_statv, qs_btimelimit)", unsafe.Offsetof(stat.Btimelimit), 80},
		{"offsetof(fs_quota_statv, qs_pad2)", unsafe.Offsetof(stat.Pad2), 104},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
}

// ioc is the generic _IOC encoding (asm-generic/ioctl.h), which amd64 and
// arm64 both use: dir<<30 | size<<16 | type<<8 | nr.
func ioc(dir, typ, nr, size uintptr) uintptr {
	return dir<<30 | size<<16 | typ<<8 | nr
}

func TestABIRequestNumbersMatchTheirDefinitions(t *testing.T) {
	const iocWrite, iocRead = 1, 2
	size := unsafe.Sizeof(fsxattr{})
	if got := ioc(iocRead, 'X', 31, size); got != fsIocFsgetxattr {
		t.Errorf("_IOR('X', 31, struct fsxattr) = %#x, the constant is %#x", got, fsIocFsgetxattr)
	}
	if got := ioc(iocWrite, 'X', 32, size); got != fsIocFssetxattr {
		t.Errorf("_IOW('X', 32, struct fsxattr) = %#x, the constant is %#x", got, fsIocFssetxattr)
	}
	xqm := func(x uint32) uint32 { return 'X'<<8 + x }
	for _, c := range []struct {
		name      string
		got, want uint32
	}{
		{"Q_XGETQUOTA", qXGetQuota, xqm(3)},
		{"Q_XSETQLIM", qXSetQLim, xqm(4)},
		{"Q_XGETQSTATV", qXGetQStatV, xqm(8)},
		{"QCMD(Q_XGETQUOTA, PRJQUOTA)", prjQcmd(qXGetQuota), 0x580302},
		{"QCMD(Q_XSETQLIM, PRJQUOTA)", prjQcmd(qXSetQLim), 0x580402},
	} {
		if c.got != c.want {
			t.Errorf("%s = %#x, want %#x", c.name, c.got, c.want)
		}
	}
}

func TestBytesToBlocksRoundsUp(t *testing.T) {
	for in, want := range map[uint64]uint64{0: 0, 1: 1, 512: 1, 513: 2, 4096: 8, 100 << 30: 100 << 21} {
		if got := bytesToBlocks(in); got != want {
			t.Errorf("bytesToBlocks(%d) = %d, want %d", in, got, want)
		}
	}
}
