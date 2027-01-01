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
	"path/filepath"
	"strings"
)

const (
	// serviceHome is the HOME of a native image (build.nativeHome).
	serviceHome = "/opt/render"
	// rootHome is where a native image had it before (w8-routine/m1008), and
	// root's home in the password file, which ssh and others ask instead of
	// $HOME.
	rootHome = "/root"
	// mountsFile is the mounts of this process, one to a line.
	mountsFile = "/proc/self/mountinfo"
)

// linkRootHome makes root, which the image leaves out (build.nativeHomeSave),
// the same directory as home, so a command that names /root finds what the
// build or the command itself put in $HOME, and the other way around.
//
// root is there already when the service's disk is mounted at it or under it.
// The service then kept its files under a home of /root, so its command gets
// that home back, or it would start without them. What the build left in home is
// linked into root, unless root is the disk itself, whose contents are the
// customer's; and what is in root is linked into home, for a shell session,
// whose HOME is the image's.
//
// An image with no home, and one whose build made a directory of its own at
// root, is left as it is. A link that cannot be made is reported and skipped:
// the service still starts.
func linkRootHome(home, root, mounts string, stderr io.Writer) {
	report := func(err error) {
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "native-init: home directory: %v\n", err)
		}
	}
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		return
	}
	info, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		report(os.Symlink(home, root))
		return
	}
	if err != nil || !info.IsDir() {
		return
	}
	at, under := mountsIn(mounts, root)
	if !at && !under {
		return
	}
	if os.Getenv("HOME") == home {
		report(os.Setenv("HOME", root))
	}
	if !at {
		report(linkMissing(home, root))
	}
	report(linkMissing(root, home))
}

// mountsIn reports whether the mounts listed in file have one at dir, and one
// under it.
func mountsIn(file, dir string) (at, under bool) {
	raw, _ := os.ReadFile(file)
	for line := range strings.Lines(string(raw)) {
		// "<id> <parent> <major:minor> <root> <mount point> …"
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		at = at || fields[4] == dir
		under = under || strings.HasPrefix(fields[4], dir+"/")
	}
	return at, under
}

// linkMissing links each entry of from that to has none of by that name.
func linkMissing(from, to string) error {
	entries, err := os.ReadDir(from)
	for _, entry := range entries {
		target, link := filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())
		if _, statErr := os.Lstat(link); errors.Is(statErr, fs.ErrNotExist) {
			err = errors.Join(err, os.Symlink(target, link))
		}
	}
	return err
}
