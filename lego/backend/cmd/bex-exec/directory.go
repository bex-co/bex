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

import (
	"archive/tar"
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// A directory is copied without the image's tar (w3-routine/315): the helper
// extracts an upload's archive and writes a download's.

var (
	errName   = errors.New("the name is not a clean path under the directory")
	errParent = errors.New("the parent is not a directory of the archive's")
	errLink   = errors.New("a hard link must name a file earlier in the archive")
	errKind   = errors.New("unsupported kind of entry")
)

// stageTree extracts the archive in to a new directory of the stage. The stage
// is entered from its parent's handle, so a link put in its place meanwhile
// does not lead the extraction out of that directory.
func stageTree(stage string, in io.Reader) error {
	parent, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer func() { _ = parent.Close() }()
	if err := parent.Mkdir(stage+"/tree", 0o700); err != nil {
		return err
	}
	tree, err := parent.OpenRoot(stage + "/tree")
	if err != nil {
		return err
	}
	defer func() { _ = tree.Close() }()
	return extract(tree, in)
}

// extract makes the archive's entries in tree, an empty directory. The archive
// is the caller's and this may be root, so nothing is written outside tree and
// nothing through a link:
//
//   - A name is a clean path under tree, never absolute and never with "..".
//   - An entry's parent is a directory this archive made before it, so never a
//     symlink.
//   - An entry is always new: what is at its name is neither opened nor replaced.
//   - A hard link's target is a file of the archive's by the same two rules.
//   - Every path is resolved by tree (os.Root), which refuses one that leads out,
//     also when the sandbox puts a link in a directory's place meanwhile.
//
// A symlink itself is kept whatever its target, as Render documents, and is
// never followed. The gateway's copyArchive has refused such entries already.
//
// Permission bits and modification times are the archive's. A directory gets
// its own last, because what is made in it changes them.
func extract(tree *os.Root, in io.Reader) error {
	tr := tar.NewReader(whole{in})
	buf := make([]byte, 64<<10)
	var dirs []*tar.Header
	made := map[string]bool{".": true} // the directories, by name
	placed := func(name string) error {
		if !filepath.IsLocal(name) || path.Clean(name) != name || name == "." {
			return errName
		}
		if !made[path.Dir(name)] {
			return errParent
		}
		return nil
	}
	// The directory of the last entry stays open: os.Root opens every part of a
	// path, and a directory's entries mostly follow each other.
	parent, err := tree.OpenRoot(".")
	if err != nil {
		return err
	}
	at := "."
	defer func() { _ = parent.Close() }()
	entry := func(h *tar.Header) error {
		h.Name = strings.TrimSuffix(h.Name, "/")
		if err := placed(h.Name); err != nil {
			return err
		}
		if dir := path.Dir(h.Name); dir != at {
			next, err := tree.OpenRoot(dir)
			if err != nil {
				return err
			}
			_ = parent.Close()
			parent, at = next, dir
		}
		name := path.Base(h.Name)
		switch h.Typeflag {
		case tar.TypeDir:
			made[h.Name] = true
			dirs = append(dirs, h)
			return parent.Mkdir(name, 0o700)
		case tar.TypeReg:
			return extractFile(parent, name, h, tr, buf)
		case tar.TypeSymlink:
			return parent.Symlink(h.Linkname, name)
		case tar.TypeLink:
			if placed(h.Linkname) != nil {
				return errLink
			}
			if info, err := tree.Lstat(h.Linkname); err != nil || !info.Mode().IsRegular() {
				return errLink
			}
			return tree.Link(h.Linkname, h.Name)
		}
		return errKind
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if err := entry(h); err != nil {
			return fmt.Errorf("%q: %w", h.Name, err)
		}
	}
	for _, h := range slices.Backward(dirs) {
		if err := finishDirectory(tree, h); err != nil {
			return fmt.Errorf("%q: %w", h.Name, err)
		}
	}
	return nil
}

func extractFile(parent *os.Root, name string, h *tar.Header, content io.Reader, buf []byte) error {
	f, err := parent.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.CopyBuffer(struct{ io.Writer }{f}, content, buf)
	if err == nil {
		err = setAttributes(parent, name, f, h)
	}
	return errors.Join(err, f.Close())
}

func finishDirectory(tree *os.Root, h *tar.Header) error {
	dir, err := tree.OpenRoot(h.Name)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(setAttributes(dir, ".", f, h), f.Close())
}

// setAttributes gives the open entry its permission bits, whatever the umask,
// and its modification time. No owner and no setuid, setgid or sticky bit is
// taken from the archive.
func setAttributes(parent *os.Root, name string, f *os.File, h *tar.Header) error {
	if err := f.Chmod(fs.FileMode(h.Mode) & fs.ModePerm); err != nil {
		return err
	}
	return parent.Chtimes(name, h.ModTime, h.ModTime)
}

// whole is an archive that must hold its end marker: tar reads one that stops
// between two entries as complete.
type whole struct{ io.Reader }

func (w whole) Read(p []byte) (int, error) {
	n, err := w.Reader.Read(p)
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

// download writes what is at name to out: a line that says "file" or
// "directory", then the file's content or the directory's archive. It resolves
// links as the sandbox's own programs do, because it only reads.
func download(record, parent, name string, out io.Writer) int {
	if code := enterDir(record, parent); code != 0 {
		return code
	}
	// Without O_NONBLOCK a FIFO would hold the open.
	source, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return exitNoParent
	}
	if err != nil {
		return failed(err)
	}
	defer func() { _ = source.Close() }()
	info, err := source.Stat()
	switch {
	case err != nil:
		return failed(err)
	case info.IsDir():
		if err = source.Chdir(); err != nil {
			return failed(err)
		}
		if _, err = io.WriteString(out, "directory\n"); err == nil {
			err = archiveTree(out)
		}
	case info.Mode().IsRegular():
		if _, err = io.WriteString(out, "file\n"); err == nil {
			_, err = io.Copy(out, source)
		}
	default:
		return exitNoParent
	}
	if err != nil {
		return failed(err)
	}
	return 0
}

// archiveTree writes the archive of the working directory to out, with the
// names tar gives its entries (`./sub/f`). A symlink is archived and not
// followed. A file's second name is a hard link to its first. A socket, a pipe
// and a device are left out, as Render documents, and so is what is removed
// while the directory is read. A file that grows meanwhile is archived up to
// the size it had; one that shrinks fails the archive.
func archiveTree(out io.Writer) error {
	buffered := bufio.NewWriterSize(out, 64<<10)
	tw := tar.NewWriter(buffered)
	buf := make([]byte, 64<<10)
	names := map[[2]any]string{} // of files with more than one, by device and inode
	err := filepath.WalkDir(".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil {
			err = archiveEntry(tw, name, entry, names, buf)
		}
		if name != "." && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
	return errors.Join(err, tw.Close(), buffered.Flush())
}

func archiveEntry(tw *tar.Writer, name string, entry fs.DirEntry, names map[[2]any]string, buf []byte) error {
	h := &tar.Header{Name: "./" + name}
	if name == "." {
		h.Name = "."
	}
	var (
		info    fs.FileInfo
		content io.Reader
		err     error
	)
	switch entry.Type() {
	case fs.ModeDir:
		h.Typeflag, h.Name = tar.TypeDir, h.Name+"/"
		info, err = entry.Info()
	case fs.ModeSymlink:
		h.Typeflag = tar.TypeSymlink
		if info, err = entry.Info(); err == nil {
			h.Linkname, err = os.Readlink(name)
		}
	case 0:
		var f *os.File
		if f, err = os.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0); err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		if info, err = f.Stat(); err != nil || !info.Mode().IsRegular() {
			return err
		}
		h.Typeflag, h.Size, content = tar.TypeReg, info.Size(), f
		if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Nlink > 1 {
			file := [2]any{stat.Dev, stat.Ino}
			if first, seen := names[file]; seen {
				h.Typeflag, h.Linkname, h.Size = tar.TypeLink, first, 0
			} else {
				names[file] = h.Name
			}
		}
	default:
		return nil
	}
	if err != nil {
		return err
	}
	// Whole seconds, as tar writes them: archive/tar would round, to a time ahead.
	h.Mode, h.ModTime = int64(info.Mode().Perm()), time.Unix(info.ModTime().Unix(), 0)
	if err := tw.WriteHeader(h); err != nil || h.Size == 0 {
		return err
	}
	_, err = io.CopyBuffer(tw, io.LimitReader(content, h.Size), buf)
	return err
}
