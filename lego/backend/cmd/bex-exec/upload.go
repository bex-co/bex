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
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// copyContracts are the steps of a copy that the file gateway
// (internal/sshgateway/sandboxfiles) has the helper take, so that a copy needs
// no program of the image's (w3-routine/312, w3-routine/315). Each step is a
// fallback script of the gateway's, whose arguments and exit codes these are:
//
//	upload-check    record parent name kind mounts programs
//	upload-stage    record parent name stage kind mounts
//	upload-publish  record parent name stage kind mode size mounts
//	upload-remove   record parent stage
//	download        record parent name
//
// The first three take a file's upload, and with the suffix -directory a
// directory's. The scripts say why each check is there. A step that changes
// takes a new name, because a pod keeps the helper it was created with: the
// first helper that took a file's steps knows no -directory and no download.
const copyContracts = "upload-check upload-stage upload-publish upload-remove" +
	" upload-check-directory upload-stage-directory upload-publish-directory download"

const (
	file      = "file"
	directory = "directory"
)

// The scripts' exit codes, which the gateway words (executionError).
const (
	exitFailed      = 1
	exitWrongSize   = 65 // the stage does not hold what the gateway sent
	exitNoParent    = 66 // the parent, or a download's source, is not there
	exitDestination = 73 // it exists, or a file may not be published there
	exitSymlink     = 74 // the parent is reached through a symlink
	exitBusy        = 75 // what is there cannot be removed
)

// copyStep takes the step contract names and returns its exit code, or false
// for what is the scripts' alone: an upload that replaces a directory, which is
// given the sandbox's mounts, another layout, and a contract that is no step.
func copyStep(contract string, args []string) (code int, ok bool) {
	step, tree := strings.CutSuffix(contract, "-"+directory)
	kind := file
	if tree {
		kind = directory
	}
	taken := func(count, kindAt, mountsAt int) bool {
		return len(args) == count && args[kindAt] == kind && (kind == file || args[mountsAt] == "")
	}
	switch {
	case step == "upload-check" && taken(6, 3, 4):
		return checkUpload(args[0], args[1], args[2], kind), true
	case step == "upload-stage" && taken(6, 4, 5):
		return stageUpload(args[0], args[1], args[2], args[3], kind, os.Stdin), true
	case step == "upload-publish" && taken(8, 4, 7):
		return publishUpload(args[0], args[1], args[2], args[3], kind, args[5], args[6]), true
	case contract == "upload-remove" && len(args) == 3:
		return removeStage(args[0], args[1], args[2]), true
	case contract == "download" && len(args) == 3:
		return download(args[0], args[1], args[2], os.Stdout), true
	}
	return 0, false
}

// checkUpload enters the upload's parent and refuses a name that is not free,
// except a regular file's for a file. A symlink is refused, never followed.
func checkUpload(record, parent, name, kind string) int {
	if code := enterParent(record, parent); code != 0 {
		return code
	}
	info, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) || err == nil && kind == file && info.Mode().IsRegular() {
		return 0
	}
	return exitDestination
}

// stageUpload writes in to a new private directory in the parent. It reads in
// to its end whatever happens, because a pods/exec stdin the remote stops
// reading stalls the exec.
func stageUpload(record, parent, name, stage, kind string, in io.Reader) int {
	defer func() { _, _ = io.Copy(io.Discard, in) }()
	if code := checkUpload(record, parent, name, kind); code != 0 {
		return code
	}
	if os.Mkdir(stage, 0o700) != nil {
		return exitDestination
	}
	fill := stageFile
	if kind == directory {
		fill = stageTree
	}
	if err := fill(stage, in); err != nil {
		_ = os.RemoveAll(stage)
		return failed(err)
	}
	return 0
}

func stageFile(stage string, in io.Reader) error {
	data, err := os.OpenFile(stage+"/data", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(data, in)
	return errors.Join(err, data.Close())
}

// publishUpload renames what was staged to its name, once it has checked the
// parent and the name again, and that a file's stage holds exactly size bytes. A
// rename replaces a symlink put there meanwhile instead of writing through it,
// and the kernel refuses one over a mount.
func publishUpload(record, parent, name, stage, kind, mode, size string) int {
	if code := checkUpload(record, parent, name, kind); code != 0 {
		return code
	}
	if info, err := os.Lstat(stage); err != nil || !info.IsDir() {
		return exitDestination
	}
	perm, err := strconv.ParseUint(mode, 8, 9)
	if err != nil {
		return failed(err)
	}
	// Without O_NONBLOCK a FIFO put in the entry's place would hold the open.
	entry, flags := stage+"/data", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK
	if kind == directory {
		entry, flags = stage+"/tree", flags|syscall.O_DIRECTORY
	}
	staged, err := os.OpenFile(entry, flags, 0)
	if err != nil {
		return exitWrongSize
	}
	defer func() { _ = staged.Close() }()
	if kind == file {
		info, err := staged.Stat()
		if err != nil || !info.Mode().IsRegular() || strconv.FormatInt(info.Size(), 10) != size {
			return exitWrongSize
		}
	}
	if err := staged.Chmod(fs.FileMode(perm)); err != nil {
		return failed(err)
	}
	if err := os.Rename(entry, name); errors.Is(err, syscall.EBUSY) {
		return exitBusy
	} else if err != nil {
		return failed(err)
	}
	if err := os.Remove(stage); err != nil {
		return failed(err)
	}
	return 0
}

// removeStage removes what a failed upload staged, a directory's too.
func removeStage(record, parent, stage string) int {
	if code := enterParent(record, parent); code != 0 {
		return code
	}
	if err := os.RemoveAll(stage); err != nil {
		return failed(err)
	}
	return 0
}

// enterParent enters an upload's parent and refuses one that is reached through
// a symlink. A relative parent is under the sandbox's starting directory, which
// may be.
func enterParent(record, parent string) int {
	dir := parent
	if !strings.HasPrefix(parent, "/") {
		if code := enterDir(record, "."); code != 0 {
			return code
		}
		home, err := syscall.Getwd() // os.Getwd can answer $PWD, a symlink
		if err != nil {
			return exitNoParent
		}
		if dir = home; parent != "." {
			dir = strings.TrimSuffix(home, "/") + "/" + parent
		}
	}
	if os.Chdir(dir) != nil {
		return exitNoParent
	}
	if here, err := syscall.Getwd(); err != nil || here != dir {
		return exitSymlink
	}
	return 0
}

// enterDir enters dir, which when relative is under the sandbox's starting
// directory, as the sandbox's own programs would: through links too.
func enterDir(record, dir string) int {
	if !strings.HasPrefix(dir, "/") {
		if start := startDir(record); start == "" || os.Chdir(start) != nil {
			return exitNoParent
		}
	}
	if os.Chdir(dir) != nil {
		return exitNoParent
	}
	return 0
}

func failed(err error) int {
	fmt.Fprintf(os.Stderr, "bex-exec: %v\n", err)
	return exitFailed
}
