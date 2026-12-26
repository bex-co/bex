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

package main

// The archive, as deploy/opensandbox/image-committer/dockerarchive.go writes
// it: a gzip stream of a tar whose directories each come before what is in
// them, with records of its own (ADR104 D6 § Docker's data).

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	archiveVersion     = "1"
	recordVersion      = "BEX.version"
	recordEntries      = "BEX.entries"
	recordSparseSize   = "BEX.sparse"
	recordAttributes   = "BEX.xattrs"
	segmentHeaderBytes = 16
	bufferBytes        = 1 << 20
)

// errDamaged is an archive this program cannot have been given by a save.
var errDamaged = errors.New("the saved copy is damaged")

func damaged(what string) error { return fmt.Errorf("%w: %s", errDamaged, what) }

// openDirectory is a directory being filled. Its own owner, mode and times are
// set when nothing more goes into it.
type openDirectory struct {
	path   string // "" for the top, else ending in a slash
	name   string
	file   *os.File
	header *tar.Header
}

type unpacker struct {
	open    []openDirectory
	entries int64
	buf     []byte
}

// unpackArchive fills top, an empty directory. Each entry is made in a
// directory it holds open and made itself, by a name without a slash, so no
// link in the archive and no name leads anywhere else.
func unpackArchive(archive io.Reader, top *os.File) error {
	// Decompress on one CPU while the files are written on another. The last
	// piece, and so the end of the tar, comes only once every checksum matches.
	stream, sink := io.Pipe()
	defer func() { _ = stream.Close() }()
	go func() {
		gz, err := gzip.NewReader(bufio.NewReaderSize(archive, bufferBytes))
		if err != nil {
			err = damaged(err.Error())
		} else {
			out := bufio.NewWriterSize(sink, bufferBytes)
			if _, err = io.Copy(out, gz); err == nil {
				err = out.Flush()
			} else if !errors.Is(err, io.ErrClosedPipe) {
				err = damaged(err.Error())
			}
		}
		_ = sink.CloseWithError(err)
	}()

	u := &unpacker{buf: make([]byte, bufferBytes)}
	defer func() {
		for _, dir := range u.open {
			_ = dir.file.Close()
		}
	}()
	tr := tar.NewReader(bufio.NewReaderSize(stream, bufferBytes))
	version, count := "", ""
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if errors.Is(err, tar.ErrHeader) || errors.Is(err, io.ErrUnexpectedEOF) {
			return damaged(err.Error())
		}
		if err != nil {
			return err
		}
		if header.Typeflag == tar.TypeXGlobalHeader {
			version += header.PAXRecords[recordVersion]
			count += header.PAXRecords[recordEntries]
			continue
		}
		if version != archiveVersion {
			return fmt.Errorf("the saved copy is of a kind this sandbox does not know (%q)", version)
		}
		if err := u.entry(header, tr, top); err != nil {
			return err
		}
		u.entries++
	}
	if count != strconv.FormatInt(u.entries, 10) || u.entries == 0 {
		return damaged("it is cut short")
	}
	for len(u.open) > 0 {
		if err := u.closeLast(); err != nil {
			return err
		}
	}
	return nil
}

func (u *unpacker) entry(header *tar.Header, body io.Reader, top *os.File) error {
	if u.entries == 0 {
		if header.Typeflag != tar.TypeDir || header.Name != "./" {
			return damaged("its first entry is not its root")
		}
		dir, err := openAt(int(top.Fd()), ".", syscall.O_RDONLY|syscall.O_DIRECTORY)
		if err != nil {
			return err
		}
		u.open = append(u.open, openDirectory{file: dir, header: header})
		return nil
	}
	path := strings.TrimSuffix(header.Name, "/")
	slash := strings.LastIndexByte(path, '/')
	name := path[slash+1:]
	if name == "" || name == "." || name == ".." || slash < 0 && strings.HasPrefix(name, reserved) {
		return damaged("it holds a name no save writes")
	}
	if err := u.closeDownTo(path[:slash+1]); err != nil {
		return err
	}
	dir := int(u.open[len(u.open)-1].file.Fd())

	switch header.Typeflag {
	case tar.TypeDir:
		if err := syscall.Mkdirat(dir, name, 0o700); err != nil {
			return err
		}
		file, err := openAt(dir, name, syscall.O_RDONLY|syscall.O_DIRECTORY)
		if err != nil {
			return err
		}
		u.open = append(u.open, openDirectory{path: path + "/", name: name, file: file, header: header})
		return nil
	case tar.TypeReg:
		if err := u.regular(dir, name, header, body); err != nil {
			return err
		}
	case tar.TypeLink:
		return u.link(dir, name, header.Linkname)
	case tar.TypeSymlink:
		if err := symlinkAt(header.Linkname, dir, name); err != nil {
			return err
		}
		if err := syscall.Fchownat(dir, name, header.Uid, header.Gid, atSymlinkNofollow); err != nil {
			return err
		}
	case tar.TypeChar: // overlayfs's mark of a deleted file, and no other device
		if header.Devmajor != 0 || header.Devminor != 0 {
			return damaged("it holds a device")
		}
		if err := syscall.Mknodat(dir, name, syscall.S_IFCHR|uint32(header.Mode&0o7777), 0); err != nil {
			return err
		}
		if err := syscall.Fchownat(dir, name, header.Uid, header.Gid, atSymlinkNofollow); err != nil {
			return err
		}
	default:
		return damaged(fmt.Sprintf("it holds an entry of kind %q", header.Typeflag))
	}
	return setTime(dir, name, header.ModTime)
}

// closeDownTo ends the open directories until path is the innermost one.
func (u *unpacker) closeDownTo(path string) error {
	for len(u.open) > 0 {
		last := u.open[len(u.open)-1]
		if last.path == path {
			return nil
		}
		if err := u.closeLast(); err != nil {
			return err
		}
	}
	return damaged("an entry comes before its directory")
}

func (u *unpacker) closeLast() error {
	last := u.open[len(u.open)-1]
	u.open = u.open[:len(u.open)-1]
	defer func() { _ = last.file.Close() }()
	if err := setOwnerModeAttributes(last.file, last.header); err != nil {
		return err
	}
	if len(u.open) == 0 {
		return nil // the root's own time says nothing
	}
	return setTime(int(u.open[len(u.open)-1].file.Fd()), last.name, last.header.ModTime)
}

func (u *unpacker) regular(dir int, name string, header *tar.Header, body io.Reader) error {
	file, err := openAt(dir, name, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if text, sparse := header.PAXRecords[recordSparseSize]; sparse {
		err = u.segments(file, text, body)
	} else {
		_, err = u.copy(file, body)
	}
	if err != nil {
		return err
	}
	if err := setOwnerModeAttributes(file, header); err != nil {
		return err
	}
	return file.Close()
}

// copy leaves out *os.File's ReadFrom, which would use its own small buffer.
func (u *unpacker) copy(file *os.File, body io.Reader) (int64, error) {
	return io.CopyBuffer(struct{ io.Writer }{file}, body, u.buf)
}

// segments writes a file with holes: its size, then its data at their offsets.
func (u *unpacker) segments(file *os.File, text string, body io.Reader) error {
	size, err := strconv.ParseInt(text, 10, 64)
	if err != nil || size < 0 {
		return damaged("a file has no size")
	}
	if err := file.Truncate(size); err != nil {
		return err
	}
	for end := int64(0); ; {
		var head [segmentHeaderBytes]byte
		if _, err := io.ReadFull(body, head[:]); err == io.EOF {
			return nil
		} else if err != nil {
			return damaged("a file is cut short")
		}
		offset, length := int64(binary.BigEndian.Uint64(head[:8])), int64(binary.BigEndian.Uint64(head[8:]))
		if offset < end || length < 0 || length > size-offset {
			return damaged("a file's data is not where it can be")
		}
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			return err
		}
		n, err := u.copy(file, io.LimitReader(body, length))
		if err != nil {
			return err
		}
		if n != length {
			return damaged("a file is cut short")
		}
		end = offset + length
	}
}

// link gives name the file that the archive holds at target, which it reaches
// from the top through directories only.
func (u *unpacker) link(dir int, name, target string) error {
	parts := strings.Split(target, "/")
	at := u.open[0].file
	for i, part := range parts {
		if part == "" || part == "." || part == ".." {
			return damaged("a hard link leads out of it")
		}
		if i == len(parts)-1 {
			return linkAt(int(at.Fd()), part, dir, name)
		}
		next, err := openAt(int(at.Fd()), part, syscall.O_RDONLY|syscall.O_DIRECTORY)
		if err != nil {
			return damaged("a hard link leads nowhere")
		}
		defer func() { _ = next.Close() }()
		at = next
	}
	return nil
}

// setOwnerModeAttributes gives a file or directory what its entry says. The
// owner comes first: a new owner clears the setuid bit and the capabilities.
func setOwnerModeAttributes(file *os.File, header *tar.Header) error {
	if err := file.Chown(header.Uid, header.Gid); err != nil {
		return err
	}
	if err := syscall.Fchmod(int(file.Fd()), uint32(header.Mode&0o7777)); err != nil {
		return err
	}
	rest := []byte(header.PAXRecords[recordAttributes])
	next := func() ([]byte, bool) {
		if len(rest) < 4 {
			return nil, false
		}
		n := binary.BigEndian.Uint32(rest)
		if uint64(n) > uint64(len(rest)-4) {
			return nil, false
		}
		text := rest[4 : 4+n]
		rest = rest[4+n:]
		return text, true
	}
	for len(rest) > 0 {
		name, ok := next()
		value, ok2 := next()
		if !ok || !ok2 {
			return damaged("a file's attributes are cut short")
		}
		if err := setAttribute(file, string(name), value); err != nil {
			return fmt.Errorf("set the attribute %.40q: %w", name, err)
		}
	}
	return nil
}

// The system calls below are the ones package syscall leaves out.

const atSymlinkNofollow = 0x100 // AT_SYMLINK_NOFOLLOW

func openAt(dir int, name string, flags int) (*os.File, error) {
	fd := -1
	err := retry(func() (err error) {
		fd, err = syscall.Openat(dir, name, flags|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
		return err
	})
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "entry"), nil
}

func symlinkAt(target string, dir int, name string) error {
	t, err := syscall.BytePtrFromString(target)
	if err != nil {
		return damaged("a link holds a zero byte")
	}
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return damaged("a name holds a zero byte")
	}
	_, _, errno := syscall.Syscall(syscall.SYS_SYMLINKAT, uintptr(unsafe.Pointer(t)), uintptr(dir), uintptr(unsafe.Pointer(n)))
	return errnoError(errno)
}

func linkAt(fromDir int, from string, dir int, name string) error {
	f, err := syscall.BytePtrFromString(from)
	if err != nil {
		return damaged("a link holds a zero byte")
	}
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return damaged("a name holds a zero byte")
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_LINKAT, uintptr(fromDir), uintptr(unsafe.Pointer(f)), uintptr(dir), uintptr(unsafe.Pointer(n)), 0, 0)
	return errnoError(errno)
}

// setTime sets an entry's times without following a link.
func setTime(dir int, name string, modified time.Time) error {
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return damaged("a name holds a zero byte")
	}
	// Not by UnixNano, which holds no time outside 1678 to 2262.
	when := syscall.Timespec{Sec: modified.Unix(), Nsec: int64(modified.Nanosecond())}
	times := [2]syscall.Timespec{when, when}
	_, _, errno := syscall.Syscall6(syscall.SYS_UTIMENSAT, uintptr(dir), uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(&times[0])), atSymlinkNofollow, 0, 0)
	return errnoError(errno)
}

func setAttribute(file *os.File, name string, value []byte) error {
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	var v unsafe.Pointer
	if len(value) > 0 {
		v = unsafe.Pointer(&value[0])
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_FSETXATTR, file.Fd(), uintptr(unsafe.Pointer(n)), uintptr(v), uintptr(len(value)), 0, 0)
	return errnoError(errno)
}

func errnoError(errno syscall.Errno) error {
	if errno != 0 {
		return errno
	}
	return nil
}
