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

// uploadContracts are the steps of a file's upload that the file gateway
// (internal/sshgateway/sandboxfiles) has the helper take, so that an upload
// needs no program of the image's (w3-routine/312). Each step is a fallback
// script of the gateway's, whose arguments and exit codes these are:
//
//	upload-check    record parent name kind mounts programs
//	upload-stage    record parent name stage kind mounts
//	upload-publish  record parent name stage kind mode size mounts
//	upload-remove   record parent stage
//
// The scripts say why each check is there. A step that changes takes a new
// name, because a pod keeps the helper it was created with.
const uploadContracts = "upload-check upload-stage upload-publish upload-remove"

// The scripts' exit codes, which the gateway words (executionError).
const (
	exitFailed      = 1
	exitWrongSize   = 65 // the stage does not hold what the gateway sent
	exitNoParent    = 66
	exitDestination = 73 // it exists, or a file may not be published there
	exitSymlink     = 74 // the parent is reached through a symlink
	exitBusy        = 75 // what is there cannot be removed
)

// uploadStep takes the step contract names and returns its exit code, or
// false for what is the scripts' alone: a directory, another layout, and a
// contract that is no step.
func uploadStep(contract string, args []string) (code int, ok bool) {
	const file = "file"
	switch {
	case contract == "upload-check" && len(args) == 6 && args[3] == file:
		return checkUpload(args[0], args[1], args[2]), true
	case contract == "upload-stage" && len(args) == 6 && args[4] == file:
		return stageUpload(args[0], args[1], args[2], args[3], os.Stdin), true
	case contract == "upload-publish" && len(args) == 8 && args[4] == file:
		return publishUpload(args[0], args[1], args[2], args[3], args[5], args[6]), true
	case contract == "upload-remove" && len(args) == 3:
		return removeStage(args[0], args[1], args[2]), true
	}
	return 0, false
}

// checkUpload enters the upload's parent and refuses a name that is neither
// free nor a regular file's. A symlink is refused, never followed.
func checkUpload(record, parent, name string) int {
	if code := enterParent(record, parent); code != 0 {
		return code
	}
	info, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.Mode().IsRegular() {
		return 0
	}
	return exitDestination
}

// stageUpload writes in to the data file of a new private directory in the
// parent. It reads in to its end whatever happens, because a pods/exec stdin
// the remote stops reading stalls the exec.
func stageUpload(record, parent, name, stage string, in io.Reader) int {
	defer func() { _, _ = io.Copy(io.Discard, in) }()
	if code := checkUpload(record, parent, name); code != 0 {
		return code
	}
	if os.Mkdir(stage, 0o700) != nil {
		return exitDestination
	}
	data, err := os.OpenFile(stagedFile(stage), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, err = io.Copy(data, in)
		err = errors.Join(err, data.Close())
	}
	if err != nil {
		_ = os.RemoveAll(stage)
		return failed(err)
	}
	return 0
}

// publishUpload renames the staged file to its name, once it has checked the
// parent and the name again and that the stage holds exactly size bytes. A
// rename replaces a symlink put there meanwhile instead of writing through it,
// and the kernel refuses one over a mount.
func publishUpload(record, parent, name, stage, mode, size string) int {
	if code := checkUpload(record, parent, name); code != 0 {
		return code
	}
	if info, err := os.Lstat(stage); err != nil || !info.IsDir() {
		return exitDestination
	}
	perm, err := strconv.ParseUint(mode, 8, 9)
	if err != nil {
		return failed(err)
	}
	// Without O_NONBLOCK a FIFO put in the file's place would hold the open.
	data, err := os.OpenFile(stagedFile(stage), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return exitWrongSize
	}
	defer func() { _ = data.Close() }()
	info, err := data.Stat()
	if err != nil || !info.Mode().IsRegular() || strconv.FormatInt(info.Size(), 10) != size {
		return exitWrongSize
	}
	if err := data.Chmod(fs.FileMode(perm)); err != nil {
		return failed(err)
	}
	if err := os.Rename(stagedFile(stage), name); errors.Is(err, syscall.EBUSY) {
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

// enterParent is the scripts' cd_parent: it enters parent, which when relative
// is under the sandbox's starting directory, and refuses one that is reached
// through a symlink.
func enterParent(record, parent string) int {
	dir := parent
	if !strings.HasPrefix(parent, "/") {
		start := startDir(record)
		if start == "" || os.Chdir(start) != nil {
			return exitNoParent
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

func stagedFile(stage string) string { return stage + "/data" }

func failed(err error) int {
	fmt.Fprintf(os.Stderr, "bex-exec: %v\n", err)
	return exitFailed
}
