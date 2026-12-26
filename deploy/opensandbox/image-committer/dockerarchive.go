// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

// Docker's data volume as one archive (bex, w9-routine/m1196; the format and
// the threat table are in ADR104 D6 § Docker's data).
//
// Everything on the volume is the tenant's, and this process is root on the
// node in effect. So nothing here follows a link, opens anything but a
// directory or a regular file, or reads without a bound, and every name, mode
// and attribute only ever becomes bytes inside the archive. The one program
// that unpacks it is lego/backend/cmd/bex-docker-restore, inside the sandbox.

import (
	"archive/tar"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// The archive's own records, which bex-docker-restore reads.
const (
	archiveVersion     = "1"
	recordVersion      = "BEX.version"
	recordEntries      = "BEX.entries"
	recordSparseSize   = "BEX.sparse"
	recordAttributes   = "BEX.xattrs"
	segmentHeaderBytes = 16
)

// reservedPrefix names bex's own entries at the volume's root: the restore's
// marker, its staging directory and its record of a failure. None is archived.
const reservedPrefix = ".bex-"

// Constants of the Linux system calls that Go's syscall package leaves out.
const (
	oPath    = 0x200000 // O_PATH
	seekData = 3        // SEEK_DATA
	seekHole = 4        // SEEK_HOLE
)

// archiveBounds ends an archive that would grow past what a sandbox can hold.
type archiveBounds struct {
	dataBytes  int64 // file contents, holes left out
	entries    int64
	depth      int   // directories below the volume's root
	pathBytes  int   // one entry's path
	attrBytes  int   // one entry's extended attributes
	heldBytes  int64 // names held in memory: open listings and hard links
	diskEvery  int64 // compressed bytes between two looks at the free disk
	blockBytes int   // one gzip member's input
}

var defaultArchiveBounds = archiveBounds{
	dataBytes:  40 << 30, // the Pod's ephemeral storage, store.SandboxEphemeralMax
	entries:    5_000_000,
	depth:      256,
	pathBytes:  8192,
	attrBytes:  64 << 10,
	heldBytes:  256 << 20,
	diskEvery:  64 << 20,
	blockBytes: 1 << 20,
}

// errBound marks an archive that a bound ended.
var errBound = errors.New("Docker's data is over a bound")

var errChanged = errors.New("Docker's data changed while it was read")

func overBound(name string, limit any) error {
	return fmt.Errorf("%w: more than %v %s", errBound, limit, name)
}

// archiveStats is what an archive holds and what it left out, for the log:
// counts only, never a name.
type archiveStats struct {
	Entries   int64
	DataBytes int64
	Markers   int64 // overlayfs deletion markers
	HardLinks int64
	Devices   int64 // left out
	Pipes     int64 // left out: FIFOs and sockets
	Foreign   int64 // left out: another filesystem's
}

func (s archiveStats) String() string {
	return fmt.Sprintf("%d entries, %d bytes of data, %d deletion markers, %d hard links; left out %d devices, %d pipes and sockets, %d of another filesystem",
		s.Entries, s.DataBytes, s.Markers, s.HardLinks, s.Devices, s.Pipes, s.Foreign)
}

type inode struct{ dev, ino uint64 }

type archiver struct {
	tw     *tar.Writer
	bounds archiveBounds
	root   inode
	links  map[inode]string
	held   int64
	stats  archiveStats
	buf    []byte // file contents
	attrs  []byte // one entry's attribute names or value
}

// archiveVolume writes the tree under root, an open directory, to w as an
// uncompressed tar. Entries come depth first and in name order, so the same
// tree gives the same bytes.
func archiveVolume(root *os.File, w io.Writer, bounds archiveBounds) (archiveStats, error) {
	a := &archiver{tw: tar.NewWriter(w), bounds: bounds, links: map[inode]string{},
		buf: make([]byte, 256<<10), attrs: make([]byte, bounds.attrBytes)}
	st, err := fstat(int(root.Fd()))
	if err != nil {
		return a.stats, err
	}
	a.root = inode{uint64(st.Dev), st.Ino}
	if err := a.global(recordVersion, archiveVersion); err != nil {
		return a.stats, err
	}
	if err := a.directory(root, "", st, 0); err != nil {
		return a.stats, err
	}
	// The last record says how many entries there are, so that an archive cut
	// short between two of them is not taken for a whole one.
	if err := a.global(recordEntries, strconv.FormatInt(a.stats.Entries, 10)); err != nil {
		return a.stats, err
	}
	return a.stats, a.tw.Close()
}

func (a *archiver) global(key, value string) error {
	return a.tw.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "bex", PAXRecords: map[string]string{key: value}})
}

// directory writes dir's own entry and everything in it. path is its name in
// the archive, "" for the root and otherwise ending in a slash.
func (a *archiver) directory(dir *os.File, path string, st *syscall.Stat_t, depth int) error {
	if depth > a.bounds.depth {
		return overBound("nested directories", a.bounds.depth)
	}
	name := path
	if name == "" {
		name = "./"
	}
	header := entryHeader(name, tar.TypeDir, st)
	if err := a.attributes(header, int(dir.Fd())); err != nil {
		return err
	}
	if err := a.entry(header); err != nil {
		return err
	}
	names, held, err := a.list(dir, path == "")
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := a.child(dir, path, name, depth); err != nil {
			return err
		}
	}
	a.held -= held
	return nil
}

// list returns the sorted names in dir and what they cost to hold.
func (a *archiver) list(dir *os.File, atRoot bool) (names []string, held int64, err error) {
	for {
		batch, err := dir.Readdirnames(4096)
		for _, name := range batch {
			if atRoot && strings.HasPrefix(name, reservedPrefix) {
				continue
			}
			names = append(names, name)
			held += int64(len(name)) + 16
		}
		if a.held+held > a.bounds.heldBytes {
			return nil, 0, overBound("bytes of names in one place", a.bounds.heldBytes)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, fmt.Errorf("list a directory: %w", err)
		}
	}
	a.held += held
	sort.Strings(names)
	return names, held, nil
}

// child writes the entry name of dir.
func (a *archiver) child(dir *os.File, parent, name string, depth int) error {
	path := parent + name
	if len(path) > a.bounds.pathBytes {
		return overBound("bytes in a path", a.bounds.pathBytes)
	}
	// O_PATH opens the entry itself, a link included, and has no effect on it:
	// what it is decides what may be opened for reading.
	handle, err := openAt(dir, name, oPath)
	if err != nil {
		return fmt.Errorf("open an entry: %w", err)
	}
	defer handle.Close()
	st, err := fstat(int(handle.Fd()))
	if err != nil {
		return err
	}
	id := inode{uint64(st.Dev), st.Ino}
	if id.dev != a.root.dev {
		a.stats.Foreign++
		return nil
	}
	kind := st.Mode & syscall.S_IFMT
	switch {
	case kind == syscall.S_IFDIR:
		sub, err := reopen(dir, name, id, syscall.O_DIRECTORY)
		if err != nil {
			return err
		}
		defer sub.Close()
		return a.directory(sub, path+"/", st, depth+1)
	case kind == syscall.S_IFCHR && st.Rdev == 0:
		a.stats.Markers++
	case kind == syscall.S_IFREG, kind == syscall.S_IFLNK:
	case kind == syscall.S_IFIFO, kind == syscall.S_IFSOCK:
		a.stats.Pipes++
		return nil
	default:
		a.stats.Devices++
		return nil
	}

	// A second name of a file already in the archive. A file whose other names
	// are elsewhere is stored as a file of its own.
	if uint64(st.Nlink) > 1 {
		if first, ok := a.links[id]; ok {
			a.stats.HardLinks++
			header := entryHeader(path, tar.TypeLink, st)
			header.Linkname = first
			return a.entry(header)
		}
		if a.held += int64(len(path)) + 64; a.held > a.bounds.heldBytes {
			return overBound("bytes of names in one place", a.bounds.heldBytes)
		}
		a.links[id] = path
	}
	switch kind {
	case syscall.S_IFLNK:
		target, err := readlink(int(handle.Fd()))
		if err != nil {
			return fmt.Errorf("read a symbolic link: %w", err)
		}
		header := entryHeader(path, tar.TypeSymlink, st)
		header.Linkname = target
		return a.entry(header)
	case syscall.S_IFCHR:
		return a.entry(entryHeader(path, tar.TypeChar, st))
	}
	file, err := reopen(dir, name, id, syscall.O_NONBLOCK)
	if err != nil {
		return err
	}
	defer file.Close()
	return a.regular(file, path, st)
}

// reopen opens for reading the entry that O_PATH showed as id, and refuses
// whatever has taken its name since. The caller holds the O_PATH handle, so no
// other file has that inode.
func reopen(dir *os.File, name string, id inode, flags int) (*os.File, error) {
	file, err := openAt(dir, name, syscall.O_RDONLY|flags)
	if err != nil {
		return nil, fmt.Errorf("open an entry for reading: %w", err)
	}
	st, err := fstat(int(file.Fd()))
	if err == nil && (inode{uint64(st.Dev), st.Ino}) != id {
		err = errChanged
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// regular writes a file. One with holes is written as its data segments, each
// after its offset and length, so that a hole costs nothing.
func (a *archiver) regular(file *os.File, path string, st *syscall.Stat_t) error {
	header := entryHeader(path, tar.TypeReg, st)
	header.Size = st.Size
	if err := a.attributes(header, int(file.Fd())); err != nil {
		return err
	}
	if st.Blocks*512 >= st.Size {
		if err := a.data(st.Size); err != nil {
			return err
		}
		if err := a.entry(header); err != nil {
			return err
		}
		return a.copy(file, 0, st.Size)
	}

	var segments, data int64
	err := eachSegment(file, st.Size, func(_, length int64) error {
		segments++
		data += length
		if data+segments*segmentHeaderBytes > a.bounds.dataBytes {
			return overBound("bytes", a.bounds.dataBytes)
		}
		return nil
	})
	if err != nil {
		return err
	}
	header.Size = data + segments*segmentHeaderBytes
	header.PAXRecords[recordSparseSize] = strconv.FormatInt(st.Size, 10)
	if err := a.data(header.Size); err != nil {
		return err
	}
	if err := a.entry(header); err != nil {
		return err
	}
	return eachSegment(file, st.Size, func(offset, length int64) error {
		var head [segmentHeaderBytes]byte
		binary.BigEndian.PutUint64(head[:8], uint64(offset))
		binary.BigEndian.PutUint64(head[8:], uint64(length))
		if _, err := a.tw.Write(head[:]); err != nil {
			return err
		}
		return a.copy(file, offset, length)
	})
}

// eachSegment calls visit for each stretch of data in the first size bytes.
func eachSegment(file *os.File, size int64, visit func(offset, length int64) error) error {
	for offset := int64(0); offset < size; {
		start, err := file.Seek(offset, seekData)
		if errors.Is(err, syscall.ENXIO) || err == nil && start >= size {
			return nil // a hole to the end
		}
		if err != nil {
			return fmt.Errorf("find a file's data: %w", err)
		}
		end, err := file.Seek(start, seekHole)
		if err != nil {
			return fmt.Errorf("find a file's holes: %w", err)
		}
		end = min(end, size)
		if end <= start {
			return errChanged
		}
		if err := visit(start, end-start); err != nil {
			return err
		}
		offset = end
	}
	return nil
}

// copy writes a stretch of file. One that has become shorter since makes the
// tar writer refuse the next entry.
func (a *archiver) copy(file *os.File, offset, length int64) error {
	if _, err := io.CopyBuffer(struct{ io.Writer }{a.tw}, struct{ io.Reader }{io.NewSectionReader(file, offset, length)}, a.buf); err != nil {
		return fmt.Errorf("copy a file: %w", err)
	}
	return nil
}

// data counts n bytes of contents against the bound, before they are read.
func (a *archiver) data(n int64) error {
	if n > a.bounds.dataBytes-a.stats.DataBytes {
		return overBound("bytes", a.bounds.dataBytes)
	}
	a.stats.DataBytes += n
	return nil
}

func (a *archiver) entry(header *tar.Header) error {
	if a.stats.Entries++; a.stats.Entries > a.bounds.entries {
		return overBound("files", a.bounds.entries)
	}
	if err := a.tw.WriteHeader(header); err != nil {
		return fmt.Errorf("record an entry: %w", err)
	}
	return nil
}

// entryHeader is the archive's record of an entry: what lstat says of it.
func entryHeader(path string, kind byte, st *syscall.Stat_t) *tar.Header {
	return &tar.Header{
		Format:     tar.FormatPAX,
		Typeflag:   kind,
		Name:       path,
		Mode:       int64(st.Mode & 0o7777),
		Uid:        int(st.Uid),
		Gid:        int(st.Gid),
		ModTime:    time.Unix(st.Mtim.Unix()),
		PAXRecords: map[string]string{},
	}
}

// attributes records the extended attributes of an open file or directory: the
// `user.` ones, where gVisor's overlayfs keeps its marks, and a program's file
// capabilities. Names and values are length-prefixed, since a tenant may put
// any byte in either.
func (a *archiver) attributes(header *tar.Header, fd int) error {
	names, err := flistxattr(fd, a.attrs)
	if errors.Is(err, syscall.ENOTSUP) {
		return nil
	}
	if err != nil {
		return a.attributeError(err)
	}
	var sorted []string
	for _, name := range strings.Split(string(names), "\x00") {
		if strings.HasPrefix(name, "user.") || name == "security.capability" {
			sorted = append(sorted, name)
		}
	}
	sort.Strings(sorted)
	var out []byte
	for _, name := range sorted {
		value, err := fgetxattr(fd, name, a.attrs)
		if err != nil {
			return a.attributeError(err)
		}
		out = binary.BigEndian.AppendUint32(out, uint32(len(name)))
		out = append(out, name...)
		out = binary.BigEndian.AppendUint32(out, uint32(len(value)))
		out = append(out, value...)
		if len(out) > a.bounds.attrBytes {
			return a.attributeError(syscall.ERANGE)
		}
	}
	if len(out) > 0 {
		header.PAXRecords[recordAttributes] = string(out)
	}
	return nil
}

func (a *archiver) attributeError(err error) error {
	if errors.Is(err, syscall.ERANGE) {
		return overBound("bytes of attributes on a file", a.bounds.attrBytes)
	}
	return fmt.Errorf("read a file's attributes: %w", err)
}

// openAt opens name in dir without following a link in its place. The file it
// returns, and so any error of it, does not say the tenant's name.
func openAt(dir *os.File, name string, flags int) (*os.File, error) {
	for {
		fd, err := syscall.Openat(int(dir.Fd()), name, flags|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		return os.NewFile(uintptr(fd), "entry"), nil
	}
}

func fstat(fd int) (*syscall.Stat_t, error) {
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		return nil, fmt.Errorf("stat an entry: %w", err)
	}
	return &st, nil
}

// readlink reads the target of the link that fd, an O_PATH handle, stands for.
func readlink(fd int) (string, error) {
	empty := [1]byte{}
	buf := make([]byte, syscall.PathMax+1)
	n, _, errno := syscall.Syscall6(syscall.SYS_READLINKAT, uintptr(fd), uintptr(unsafe.Pointer(&empty[0])),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
	if errno != 0 {
		return "", errno
	}
	if int(n) == len(buf) {
		return "", syscall.ENAMETOOLONG
	}
	return string(buf[:n]), nil
}

// flistxattr reads the attribute names of an open file into buf, each ended by
// a NUL. More than buf holds is ERANGE.
func flistxattr(fd int, buf []byte) ([]byte, error) {
	n, _, errno := syscall.Syscall(syscall.SYS_FLISTXATTR, uintptr(fd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if errno != 0 {
		return nil, errno
	}
	return buf[:n], nil
}

// fgetxattr reads an attribute of an open file into buf. More than buf holds
// is ERANGE.
func fgetxattr(fd int, name string, buf []byte) ([]byte, error) {
	p, err := syscall.BytePtrFromString(name)
	if err != nil {
		return nil, err
	}
	n, _, errno := syscall.Syscall6(syscall.SYS_FGETXATTR, uintptr(fd), uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return buf[:n], nil
}
