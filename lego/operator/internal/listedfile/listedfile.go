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

// Package listedfile opens a file of a directory that another step of the pod
// may write: the static site a publish stages, the layer cache a build
// exports.
package listedfile

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// ErrChanged is a file that is no longer the regular file listed.
var ErrChanged = errors.New("not the regular file listed")

// Open opens name in dir as the regular file listed, or not at all. The open
// neither blocks nor leaves dir, and what it opened must be the very file
// listed, so a link, FIFO or other file swapped in after the listing is
// refused rather than read.
func Open(dir *os.Root, name string, listed fs.FileInfo) (*os.File, error) {
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || !os.SameFile(info, listed) {
		_ = f.Close()
		return nil, &fs.PathError{Op: "open", Path: name, Err: ErrChanged}
	}
	return f, nil
}
