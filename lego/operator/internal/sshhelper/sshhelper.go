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

// Package sshhelper is the instance side of file transfer over SSH into a
// running service (w6/m996). Render's disks page moves files with `scp -s`,
// which speaks SFTP, so the gateway answers a session's `sftp` subsystem by
// execing bex's static ssh-helper in the instance's app container
// (v1alpha1.SSHHelperPath). The helper serves SFTP on its stdin and stdout as
// the container's own running user, so it reads and writes exactly what that
// user can in a shell: it adds no reach, privilege or egress. It needs no
// shell and no sftp-server in the tenant's image, so distroless and scratch
// images transfer files too.
package sshhelper

import (
	"bufio"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pkg/sftp"
)

// Idle blocks until ctx is done: the whole process of an ephemeral shell
// instance (w6/m1000), which exists only to be exec'd into.
func Idle(ctx context.Context) {
	<-ctx.Done()
}

// Home is the directory sshd starts a subsystem in: the home directory of the
// first passwd entry with uid, as getpwuid finds it. sshd falls back to / when
// it cannot change into the home directory, and so does Home: for no passwd
// file, no entry, a relative path, or a path that is not a directory.
func Home(passwd string, uid int) string {
	f, err := os.Open(passwd)
	if err != nil {
		return "/"
	}
	defer func() { _ = f.Close() }()
	want := strconv.Itoa(uid)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), ":")
		if len(fields) < 6 || fields[2] != want {
			continue
		}
		home := fields[5]
		if !filepath.IsAbs(home) {
			return "/"
		}
		if info, err := os.Stat(home); err != nil || !info.IsDir() {
			return "/"
		}
		return filepath.Clean(home)
	}
	return "/"
}

// stdio is a subsystem's two pipes as the one stream an SFTP server reads
// requests from and writes responses to.
type stdio struct {
	io.Reader
	io.WriteCloser
}

// ServeSFTP serves SFTP on in and out until the client closes in, with
// relative paths resolved under home, as OpenSSH's sftp-server resolves them
// from the login directory sshd starts it in. A clean end of the stream
// returns nil.
func ServeSFTP(in io.Reader, out io.WriteCloser, home string) error {
	server, err := sftp.NewServer(stdio{Reader: in, WriteCloser: out}, sftp.WithServerWorkingDirectory(home))
	if err != nil {
		return err
	}
	defer func() { _ = server.Close() }()
	return server.Serve()
}
