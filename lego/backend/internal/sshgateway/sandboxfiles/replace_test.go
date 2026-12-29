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

package sandboxfiles

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	files "github.com/bex-co/bex/lego/backend/internal/sandboxfiles"
	"github.com/bex-co/bex/lego/backend/internal/sandboxtest"
)

// w9-routine/174: the platform copies a session's files and skills into every
// sandbox a turn starts in. One that starts from a kept disk holds an earlier
// turn's copy, or whatever the agent made of it, so the platform's own upload
// replaces what is at its fixed path. These tests run the real scripts, which the
// pod's helper hands such an upload back to.

// replaceEnv is a sandbox disk with the platform's directory, and a directory
// outside it that no upload may touch.
type replaceEnv struct {
	parent, outside string
	path            string // the exec's PATH, "" for the test's own
	server          *Server
}

func newReplaceEnv(t *testing.T) *replaceEnv {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("publishScript needs GNU coreutils (mv -T); runs on Linux CI")
	}
	useHelper(t, sandboxtest.Helper(t, ""))
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &replaceEnv{parent: filepath.Join(root, "bex-agent"), outside: filepath.Join(root, "outside")}
	for _, dir := range []string{e.parent, e.outside} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(e.outside, "keep"), "mine", 0o400)
	e.server = serverFor(func(ctx context.Context, command []string, stdin io.Reader, stdout io.Writer) (int, error) {
		command = slices.Clone(command)
		for i, arg := range command {
			if arg == path.Dir(files.AgentAttachmentsPath) {
				command[i] = e.parent
			}
		}
		cmd := exec.CommandContext(ctx, command[0], command[1:]...)
		cmd.Stdin, cmd.Stdout = stdin, stdout
		if e.path != "" {
			cmd.Env = []string{"PATH=" + e.path}
		}
		err := cmd.Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), nil
		}
		return 0, err
	})
	e.server.TransferTimeout = time.Minute
	t.Cleanup(func() { // what a test closed, its own cleanup must be able to remove
		_ = filepath.WalkDir(e.parent, func(p string, entry fs.DirEntry, _ error) error {
			if entry != nil && entry.IsDir() {
				_ = os.Chmod(p, 0o700)
			}
			return nil
		})
	})
	return e
}

func writeFile(t *testing.T, name, body string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(name, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

// put uploads archive to the path as subject, which is the platform or a
// customer.
func (e *replaceEnv) put(t *testing.T, subject, to string, archive []byte) *httptest.ResponseRecorder {
	t.Helper()
	token, err := files.Mint(testSecret, files.Claims{Subject: subject, Workspace: "tea-a", SandboxID: "os-a", Namespace: "tea-a-sandbox",
		AgentSessionID: "ags-a", Operation: files.OperationUpload, Path: to, IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPut, "http://gateway"+files.GatewayPath, bytes.NewReader(archive))
	r.Header.Set(files.TicketHeader, token)
	r.Header.Set("Content-Type", "application/x-tar")
	rec := httptest.NewRecorder()
	e.server.Handler().ServeHTTP(rec, r)
	return rec
}

func (e *replaceEnv) at(name ...string) string {
	return filepath.Join(append([]string{e.parent, "attachments"}, name...)...)
}

// entries lists what is under dir: a directory as "name/", a file with its
// content.
func entries(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if entry.IsDir() {
			out[rel+"/"] = ""
			return nil
		}
		body, err := os.ReadFile(p)
		out[rel] = string(body)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *replaceEnv) outsideIsUntouched(t *testing.T) {
	t.Helper()
	if got := entries(t, e.outside); !maps.Equal(got, map[string]string{"keep": "mine"}) {
		t.Errorf("outside the path = %q, want it untouched", got)
	}
	if info, err := os.Stat(filepath.Join(e.outside, "keep")); err != nil || info.Mode().Perm() != 0o400 {
		t.Errorf("outside the path: mode %v / %v, want 0400 as it was", info.Mode(), err)
	}
}

func (e *replaceEnv) holdsOnly(t *testing.T, names ...string) {
	t.Helper()
	list, err := os.ReadDir(e.parent)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, entry := range list {
		got = append(got, entry.Name())
	}
	if !slices.Equal(got, names) {
		t.Errorf("the platform's directory holds %q, want %q", got, names)
	}
}

// newCopy is a turn's archive, and newTree what it extracts to.
func newCopy(t *testing.T) []byte {
	return archive(t, &tar.Header{Name: "2/", Typeflag: tar.TypeDir, Mode: 0o555}, &tar.Header{Name: "2/new", Typeflag: tar.TypeReg, Mode: 0o444, Size: 2})
}

var newTree = map[string]string{"2/": "", "2/new": "\x00\x00"}

// oldTree is an earlier turn's copy as the agent left it.
func oldTree(t *testing.T, e *replaceEnv) {
	t.Helper()
	if err := os.MkdirAll(e.at("1"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, e.at("1", "old"), "edited", 0o644)
}

func TestThePlatformsUploadReplacesWhatIsAtItsPath(t *testing.T) {
	link := func(t *testing.T, target, name string) {
		t.Helper()
		if err := os.Symlink(target, name); err != nil {
			t.Fatal(err)
		}
	}
	mode := func(t *testing.T, name string, mode os.FileMode) {
		t.Helper()
		if err := os.Chmod(name, mode); err != nil {
			t.Fatal(err)
		}
	}
	for name, left := range map[string]func(*testing.T, *replaceEnv){
		"nothing":               func(*testing.T, *replaceEnv) {},
		"an old copy":           oldTree,
		"a link to a directory": func(t *testing.T, e *replaceEnv) { link(t, e.outside, e.at()) },
		"a link to a file":      func(t *testing.T, e *replaceEnv) { link(t, filepath.Join(e.outside, "keep"), e.at()) },
		"a dangling link":       func(t *testing.T, e *replaceEnv) { link(t, "missing", e.at()) },
		"a file":                func(t *testing.T, e *replaceEnv) { writeFile(t, e.at(), "not a directory", 0o400) },
		"a named pipe": func(t *testing.T, e *replaceEnv) {
			if err := syscall.Mkfifo(e.at(), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"links that lead out": func(t *testing.T, e *replaceEnv) {
			oldTree(t, e)
			link(t, e.outside, e.at("dir"))
			link(t, filepath.Join(e.outside, "keep"), e.at("1", "file"))
			link(t, "..", e.at("1", "up"))
		},
		// The closed trees also hold links out: giving the owner's bits back
		// must not reach through one.
		"a read-only tree": func(t *testing.T, e *replaceEnv) {
			oldTree(t, e)
			link(t, e.outside, e.at("1", "dir"))
			mode(t, e.at("1", "old"), 0o400)
			mode(t, e.at("1"), 0o500)
			mode(t, e.at(), 0o500)
		},
		"a closed tree": func(t *testing.T, e *replaceEnv) {
			oldTree(t, e)
			if err := os.MkdirAll(e.at("1", "deep", "deeper"), 0o755); err != nil {
				t.Fatal(err)
			}
			link(t, filepath.Join(e.outside, "keep"), e.at("1", "deep", "keep"))
			for _, dir := range []string{e.at("1", "deep", "deeper"), e.at("1", "deep"), e.at("1"), e.at()} {
				mode(t, dir, 0)
			}
		},
		"names that read as commands": func(t *testing.T, e *replaceEnv) {
			for _, name := range []string{"-rf", "--", "*", "$(touch injected)", "`touch injected`", "a; touch injected", "line\nbreak", " "} {
				if err := os.MkdirAll(e.at(name, name), 0o755); err != nil {
					t.Fatal(err)
				}
			}
		},
		"a deep and wide tree": func(t *testing.T, e *replaceEnv) {
			deep := e.at(strings.Repeat("d/", 300))
			if err := os.MkdirAll(deep, 0o755); err != nil {
				t.Fatal(err)
			}
			for i := range 2000 {
				writeFile(t, e.at(strings.Repeat("n", i%200+1)+string(rune('a'+i%26))), "", 0o644)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newReplaceEnv(t)
			left(t, e)
			if rec := e.put(t, sandboxexec.SystemSubject, files.AgentAttachmentsPath, newCopy(t)); rec.Code != http.StatusNoContent {
				t.Fatalf("the platform's upload = %d %s, want 204", rec.Code, rec.Body)
			}
			info, err := os.Lstat(e.at())
			if err != nil || !info.IsDir() {
				t.Fatalf("the path = %v / %v, want a directory", info, err)
			}
			if got := entries(t, e.at()); !maps.Equal(got, newTree) {
				t.Errorf("the path holds %q, want exactly %q", got, newTree)
			}
			e.holdsOnly(t, "attachments")
			e.outsideIsUntouched(t)
		})
	}
}

// Each platform upload replaces its own path and leaves the other's.
func TestThePlatformsUploadLeavesTheOtherCopy(t *testing.T) {
	e := newReplaceEnv(t)
	oldTree(t, e)
	for range 2 {
		if rec := e.put(t, sandboxexec.SystemSubject, files.AgentSkillsPath, newCopy(t)); rec.Code != http.StatusNoContent {
			t.Fatalf("the skills' upload = %d %s, want 204", rec.Code, rec.Body)
		}
	}
	if got, want := entries(t, e.at()), map[string]string{"1/": "", "1/old": "edited"}; !maps.Equal(got, want) {
		t.Fatalf("the attachments hold %q, want %q", got, want)
	}
	e.holdsOnly(t, "attachments", "skills")
}

// A customer's directory upload is refused where anything is, at the
// platform's paths as anywhere: the CLI, the SDK and REST all upload with a
// ticket in the caller's name.
func TestACustomersUploadStillReplacesNoDirectory(t *testing.T) {
	e := newReplaceEnv(t)
	oldTree(t, e)
	rec := e.put(t, "caller", files.AgentAttachmentsPath, newCopy(t))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "sandbox destination exists") {
		t.Fatalf("a customer's upload = %d %s, want 409", rec.Code, rec.Body)
	}
	if got, want := entries(t, e.at()), map[string]string{"1/": "", "1/old": "edited"}; !maps.Equal(got, want) {
		t.Fatalf("the path holds %q, want %q", got, want)
	}
	e.holdsOnly(t, "attachments")
}

// An upload that fails never leaves part of a copy: the old one stands until
// the new one is whole, and a publish that cannot finish installs nothing.
func TestAFailedReplacementInstallsNothing(t *testing.T) {
	old := map[string]string{"1/": "", "1/old": "edited"}
	// shim puts a rm ahead of the real one that runs script, with the real
	// one's path in $rm, on the call that removes the old copy.
	shim := func(script string) func(*testing.T, *replaceEnv) {
		return func(t *testing.T, e *replaceEnv) {
			t.Helper()
			rm, err := exec.LookPath("rm")
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "rm"), "#!/bin/sh\nrm="+rm+" outside="+e.outside+"\ncase \"$*\" in *attachments) "+script+" ;; esac\nexec \"$rm\" \"$@\"\n", 0o755)
			e.path = dir + ":" + os.Getenv("PATH")
		}
	}
	mounted := func(at string) func(*testing.T, *replaceEnv) {
		return func(t *testing.T, e *replaceEnv) {
			t.Helper()
			table := filepath.Join(t.TempDir(), "mountinfo")
			writeFile(t, table, "22 1 0:21 / / rw - overlay overlay rw\n23 22 0:5 / "+e.at()+at+" rw,relatime - tmpfs tmpfs rw\n", 0o600)
			prev := mountTable
			mountTable = table
			t.Cleanup(func() { mountTable = prev })
		}
	}
	valid := newCopy(t)
	for name, tc := range map[string]struct {
		setup  func(*testing.T, *replaceEnv)
		body   []byte
		status int
		want   map[string]string // nil when the path must hold no directory
	}{
		"a cut archive":              {body: valid[:len(valid)-1024], status: 400, want: old},
		"an archive that is not one": {body: []byte("not a tar"), status: 400, want: old},
		"a mount at the path":        {setup: mounted(""), body: valid, status: 409, want: old},
		"a mount below the path":     {setup: mounted("/1"), body: valid, status: 409, want: old},
		"no mount table": {setup: func(t *testing.T, _ *replaceEnv) {
			prev := mountTable
			mountTable = filepath.Join(t.TempDir(), "missing")
			t.Cleanup(func() { mountTable = prev })
		}, body: valid, status: 503, want: old},
		"a tree that cannot be removed": {setup: shim("exit 1"), body: valid, status: 409, want: old},
		// Something put at the path after the old copy went.
		"a directory put there meanwhile": {setup: shim(`"$rm" "$@"; mkdir attachments; echo planted > attachments/f; exit 0`), body: valid, status: 503, want: map[string]string{"f": "planted\n"}},
		"a link put there meanwhile":      {setup: shim(`"$rm" "$@"; ln -s "$outside" attachments; exit 0`), body: valid, status: 503},
	} {
		t.Run(name, func(t *testing.T) {
			e := newReplaceEnv(t)
			oldTree(t, e)
			if tc.setup != nil {
				tc.setup(t, e)
			}
			if rec := e.put(t, sandboxexec.SystemSubject, files.AgentAttachmentsPath, tc.body); rec.Code != tc.status {
				t.Fatalf("the upload = %d %s, want %d", rec.Code, rec.Body, tc.status)
			}
			if tc.want != nil {
				if got := entries(t, e.at()); !maps.Equal(got, tc.want) {
					t.Errorf("the path holds %q, want %q", got, tc.want)
				}
			}
			e.holdsOnly(t, "attachments")
			e.outsideIsUntouched(t)
		})
	}
}
