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

package sshhelper

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

// Home is the passwd entry's home directory for the uid, as sshd resolves the
// directory a subsystem starts in, and / wherever sshd would fall back to it.
func TestHome(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home", "nonroot")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "not-a-directory")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	passwd := filepath.Join(dir, "passwd")
	entries := "root:x:0:0:root:/root:/bin/sh\n" +
		"broken\n" +
		"nonroot:x:65532:65532:nonroot:" + home + "/:/sbin/nologin\n" +
		"shadowed:x:65532:65532::/elsewhere:/bin/sh\n" +
		"relative:x:1000:1000::home/app:/bin/sh\n" +
		"gone:x:1001:1001::" + filepath.Join(dir, "missing") + ":/bin/sh\n" +
		"file:x:1002:1002::" + file + ":/bin/sh\n" +
		"short:x:1003:1003\n"
	if err := os.WriteFile(passwd, []byte(entries), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		uid  int
		want string
	}{
		{"the first entry with the uid, cleaned", 65532, home},
		{"a relative home", 1000, "/"},
		{"a home that does not exist", 1001, "/"},
		{"a home that is not a directory", 1002, "/"},
		{"an entry with no home field", 1003, "/"},
		{"no entry for the uid", 4242, "/"},
	} {
		if got := Home(passwd, tc.uid); got != tc.want {
			t.Errorf("%s: Home(uid %d) = %q, want %q", tc.name, tc.uid, got, tc.want)
		}
	}
	if got := Home(filepath.Join(dir, "no-passwd"), 0); got != "/" {
		t.Errorf("no passwd file: Home = %q, want /", got)
	}
}

// serve runs ServeSFTP for home over in-memory pipes and returns a client on
// the other ends, and the server's result once the client has closed.
func serve(t *testing.T, home string) (*sftp.Client, <-chan error) {
	t.Helper()
	requests, toServer := io.Pipe()
	fromServer, responses := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- ServeSFTP(requests, responses, home)
		_ = responses.Close()
	}()
	client, err := sftp.NewClientPipe(fromServer, toServer)
	if err != nil {
		t.Fatal(err)
	}
	return client, done
}

// A client starts in the home directory: a relative path lands under it, as
// OpenSSH's sftp-server resolves one from the login directory, and an absolute
// path is the container's own. Closing the client ends the server cleanly.
func TestServeSFTPStartsInHome(t *testing.T) {
	home := t.TempDir()
	client, done := serve(t, home)

	wd, err := client.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if wd != filepath.ToSlash(home) {
		t.Fatalf("Getwd = %q, want the home directory %q", wd, home)
	}
	if err := client.Mkdir("uploads"); err != nil {
		t.Fatal(err)
	}
	f, err := client.Create("uploads/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("hello from scp -s")); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(home, "uploads", "a.txt"))
	if err != nil || string(got) != "hello from scp -s" {
		t.Fatalf("relative upload wrote %q, %v", got, err)
	}

	elsewhere := t.TempDir()
	if err := os.WriteFile(filepath.Join(elsewhere, "b.txt"), []byte("absolute"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Rename(filepath.Join(elsewhere, "b.txt"), filepath.Join(elsewhere, "c.txt")); err != nil {
		t.Fatal(err)
	}
	r, err := client.Open(filepath.Join(elsewhere, "c.txt"))
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(r)
	if err != nil || string(body) != "absolute" {
		t.Fatalf("absolute download = %q, %v", body, err)
	}
	_ = r.Close()
	if err := client.Remove(filepath.Join(elsewhere, "c.txt")); err != nil {
		t.Fatal(err)
	}

	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("ServeSFTP after the client closed = %v, want nil", err)
	}
}

// A path the running user cannot write fails with SFTP's own permission
// error, as OpenSSH's sftp-server answers it: the helper runs as that user
// and claims no access of its own.
func TestServeSFTPAnswersPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a read-only directory")
	}
	home := t.TempDir()
	locked := filepath.Join(home, "locked")
	if err := os.Mkdir(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	client, _ := serve(t, home)
	defer func() { _ = client.Close() }()

	// The client reads SSH_FX_PERMISSION_DENIED, and only that status, as
	// fs.ErrPermission.
	_, err := client.Create("locked/x.txt")
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Create in a read-only directory = %v, want permission denied", err)
	}
}

func TestIdleBlocksUntilStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		Idle(ctx)
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("Idle returned before it was stopped")
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Idle did not return after it was stopped")
	}
}
