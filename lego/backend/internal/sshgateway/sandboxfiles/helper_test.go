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
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	files "github.com/bex-co/bex/lego/backend/internal/sandboxfiles"
	"github.com/bex-co/bex/lego/backend/internal/sandboxtest"
)

// w3-routine/312: a file's upload is taken by the pod's static helper
// (cmd/bex-exec), which needs none of the image's programs, and by the scripts
// in a pod whose helper predates that. The tests of a file's steps run on both
// paths.

func TestMain(m *testing.M) {
	code := m.Run()
	sandboxtest.RemoveHelpers()
	os.Exit(code)
}

func useHelper(t *testing.T, path string) {
	t.Helper()
	prev := helperPath
	helperPath = path
	t.Cleanup(func() { helperPath = prev })
}

func onBothPaths(t *testing.T, body func(t *testing.T)) {
	t.Helper()
	t.Run("shell", func(t *testing.T) {
		useHelper(t, filepath.Join(t.TempDir(), "bex-exec"))
		body(t)
	})
	t.Run("helper", func(t *testing.T) {
		useHelper(t, sandboxtest.Helper(t, ""))
		body(t)
	})
}

// needPublish skips where publishScript cannot run: BSD mv, on a macOS host,
// has no -T. The helper renames by itself.
func needPublish(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(helperPath); err != nil && runtime.GOOS != "linux" {
		t.Skip("publishScript needs GNU coreutils (mv -T); runs on Linux CI")
	}
}

// The steps of an upload, as the gateway runs them.
func checkStep(parent, name, kind string) []string {
	return step(kind, "upload-check", checkScript, parent, name, kind, "", "")
}

func stageStep(parent, name, stage, kind string) []string {
	return step(kind, "upload-stage", stageScript, parent, name, stage, kind, "")
}

func publishStep(parent, name, stage, kind, mode, size string) []string {
	return step(kind, "upload-publish", publishScript, parent, name, stage, kind, mode, size, "")
}

func removeStep(parent, stage string) []string {
	return step("file", "upload-remove", removeScript, parent, stage)
}

// sandboxRoot is a directory with no symlink in its path.
func sandboxRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// copyIn is what a sandbox whose programs are those in path answers to a copy:
// an upload of body, or a download when body is nil.
func copyIn(t *testing.T, path, to string, body []byte, change ...func(*http.Request)) (status int, message string) {
	t.Helper()
	s := serverFor(func(ctx context.Context, command []string, stdin io.Reader, stdout io.Writer) (int, error) {
		cmd := exec.CommandContext(ctx, command[0], command[1:]...)
		cmd.Env = []string{"PATH=" + path}
		cmd.Stdin, cmd.Stdout = stdin, stdout
		err := cmd.Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), nil
		}
		return 0, err
	})
	s.TransferTimeout = time.Minute
	method, operation := http.MethodPut, files.OperationUpload
	if body == nil {
		method, operation = http.MethodGet, files.OperationDownload
	}
	token, err := files.Mint(testSecret, files.Claims{Subject: "caller", Workspace: "tea-a", SandboxID: "os-a", Namespace: "tea-a-sandbox",
		Operation: operation, Path: to, IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, "http://gateway"+files.GatewayPath, bytes.NewReader(body))
	r.Header.Set(files.TicketHeader, token)
	r.Header.Set("Content-Type", "application/octet-stream")
	for _, f := range change {
		f(r)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	var answer struct{ Message string }
	_ = json.Unmarshal(w.Body.Bytes(), &answer)
	return w.Code, answer.Message
}

func asArchive(r *http.Request) { r.Header.Set("Content-Type", "application/x-tar") }

func asGzip(r *http.Request) { r.Header.Set("Content-Encoding", "gzip") }

// An import accepts an image with Render's six utilities alone, and a file is
// uploaded to its sandbox as to any other.
func TestAFileUploadNeedsNoProgramOfTheImages(t *testing.T) {
	useHelper(t, sandboxtest.Helper(t, ""))
	root, six := sandboxRoot(t), sandboxtest.MinimalPath(t)
	line := root + "\n"
	useStartDirRecord(t, &line)
	want := map[string]string{}
	for _, tc := range []struct {
		name, to, body string
		change         []func(*http.Request)
	}{
		{name: "new", to: root + "/new", body: "a\x00\xff\n"},
		{name: "again", to: root + "/new", body: "replaced"},
		{name: "empty", to: root + "/empty"},
		{name: "relative", to: "relative", body: "r"},
		{name: "gzipped", to: root + "/gz", body: string(gzipBytes(t, []byte("decoded"))), change: []func(*http.Request){asGzip}},
		{name: "a name that reads as an option", to: root + "/-rf $(touch injected)", body: "x"},
	} {
		if code, message := copyIn(t, six, tc.to, []byte(tc.body), tc.change...); code != http.StatusNoContent {
			t.Fatalf("%s: the upload = %d %q, want 204", tc.name, code, message)
		}
		want[filepath.Base(tc.to)] = tc.body
		if tc.name == "gzipped" {
			want["gz"] = "decoded"
		}
		if got := entries(t, root); !maps.Equal(got, want) {
			t.Fatalf("%s: the directory holds %q, want %q", tc.name, got, want)
		}
		if info, err := os.Lstat(filepath.Join(root, filepath.Base(tc.to))); err != nil || info.Mode() != 0o644 {
			t.Fatalf("%s: the file = %v / %v, want a regular file of mode 0644", tc.name, info, err)
		}
	}
	if code, message := copyIn(t, six, root+"/new", nil); code != http.StatusOK {
		t.Fatalf("a file's download = %d %q, want 200", code, message)
	}
	// An upload that fails is not installed, and its stage goes without the
	// image's rm.
	if code, _ := copyIn(t, six, root+"/new", []byte("cut"), func(r *http.Request) { r.ContentLength = 9 }); code != http.StatusBadRequest {
		t.Fatalf("a cut upload = %d, want 400", code)
	}
	if got := entries(t, root); !maps.Equal(got, want) {
		t.Fatalf("after a cut upload the directory holds %q, want %q", got, want)
	}
}

// A copy that still runs the image's programs names those the image lacks, and
// before anything is sent: a directory's, and a file's in a sandbox created
// before the helper took it.
func TestACopyNamesTheProgramsTheSandboxLacks(t *testing.T) {
	root, six := sandboxRoot(t), sandboxtest.MinimalPath(t)
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	folder := archive(t, &tar.Header{Name: "f", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
	refusal := func(programs string) string {
		return "this copy needs programs the sandbox does not have: " + programs + ". Install them in the sandbox or in its image"
	}
	for name, helper := range map[string]string{
		"no helper":          filepath.Join(root, "missing"),
		"an earlier helper":  sandboxtest.Helper(t, "v1 v2"),
		"the current helper": sandboxtest.Helper(t, ""),
	} {
		t.Run(name, func(t *testing.T) {
			useHelper(t, helper)
			if name != "the current helper" {
				if code, message := copyIn(t, six, root+"/new", []byte("x")); code != http.StatusConflict || message != refusal("wc, tr, chmod, mv, rmdir") {
					t.Errorf("a file's upload = %d %q", code, message)
				}
			}
			if code, message := copyIn(t, six, root+"/new", folder, asArchive); code != http.StatusConflict || message != refusal("tar, chmod, mv, rmdir") {
				t.Errorf("a directory's upload = %d %q", code, message)
			}
			if code, message := copyIn(t, six, root+"/dir", nil); code != http.StatusConflict || message != refusal("tar") {
				t.Errorf("a directory's download = %d %q", code, message)
			}
			if got := entries(t, root); !maps.Equal(got, map[string]string{"dir/": ""}) {
				t.Errorf("the directory holds %q, want nothing new", got)
			}
		})
	}
}

// What a sandbox prints is its tenant's: an answer repeats only the names of
// programs the gateway asked for.
func TestAMissingProgramsAnswerRepeatsNothingElseTheSandboxPrints(t *testing.T) {
	for printed, want := range map[string]string{
		"<b>evil</b> mv\nnot-asked": "this copy needs programs the sandbox does not have: mv. Install them in the sandbox or in its image",
		"<b>evil</b>":               "the sandbox does not have a program this copy needs",
		"":                          "the sandbox does not have a program this copy needs",
	} {
		s := serverFor(func(_ context.Context, _ []string, _ io.Reader, out io.Writer) (int, error) {
			_, _ = io.WriteString(out, printed)
			return 69, nil
		})
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, requestFor(t, http.MethodPut, []byte("data")))
		var answer struct{ Message string }
		if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || w.Code != http.StatusConflict || answer.Message != want {
			t.Errorf("printed %q: answered %d %q (%v), want 409 %q", printed, w.Code, answer.Message, err, want)
		}
	}
}

// A sandbox keeps the helper it was created with, also across a resume, so a
// file still reaches one with an earlier helper, or none, through the scripts.
func TestAFileReachesASandboxWithAnEarlierHelper(t *testing.T) {
	for name, helper := range map[string]string{
		"no helper":         filepath.Join(t.TempDir(), "bex-exec"),
		"an earlier helper": sandboxtest.Helper(t, "v1 v2"),
	} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS != "linux" {
				t.Skip("publishScript needs GNU coreutils (mv -T); runs on Linux CI")
			}
			useHelper(t, helper)
			root := sandboxRoot(t)
			for _, body := range []string{"first", "second"} {
				if code, message := copyIn(t, os.Getenv("PATH"), root+"/f", []byte(body)); code != http.StatusNoContent {
					t.Fatalf("the upload = %d %q, want 204", code, message)
				}
				if got := entries(t, root); !maps.Equal(got, map[string]string{"f": body}) {
					t.Fatalf("the directory holds %q, want f with %q", got, body)
				}
			}
		})
	}
}

// A stage is always a new directory: one that is there, or a link, is left as
// it is and refuses the upload.
func TestAStageIsNeverWhatIsThere(t *testing.T) { onBothPaths(t, testAStageIsNeverWhatIsThere) }
func testAStageIsNeverWhatIsThere(t *testing.T) {
	root := sandboxRoot(t)
	if err := os.Mkdir(root+"/there", 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root+"/there/keep", "mine", 0o600)
	if err := os.Symlink("there", root+"/link"); err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"there", "link"} {
		if code, out := runCode(t, stageStep(root, "f", stage, "file")); code != 73 {
			t.Errorf("staging in %q = exit %d %q, want 73", stage, code, out)
		}
	}
	if target, err := os.Readlink(root + "/link"); err != nil || target != "there" {
		t.Errorf("the link = %q (%v), want it as it was", target, err)
	}
	if got := entries(t, root+"/there"); !maps.Equal(got, map[string]string{"keep": "mine"}) {
		t.Errorf("what was there holds %q, want it untouched", got)
	}
}

// Publishing checks the parent, the name and the stage itself: the sandbox
// runs on between the steps, so the first check does not hold for the last.
func TestPublishChecksWhatChangedSinceTheStage(t *testing.T) {
	onBothPaths(t, testPublishChecksWhatChangedSinceTheStage)
}
func testPublishChecksWhatChangedSinceTheStage(t *testing.T) {
	needPublish(t)
	do := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		change func(t *testing.T, root string)
		code   int
	}{
		"nothing": {func(*testing.T, string) {}, 0},
		"the parent is a link": {func(t *testing.T, root string) {
			do(t, os.Rename(root+"/parent", root+"/moved"))
			do(t, os.Symlink(root+"/moved", root+"/parent"))
		}, 74},
		"the parent is gone": {func(t *testing.T, root string) { do(t, os.Rename(root+"/parent", root+"/moved")) }, 66},
		"the name is a link to a file": {func(t *testing.T, root string) {
			do(t, os.Symlink(root+"/outside/keep", root+"/parent/f"))
		}, 73},
		"the name is a dangling link": {func(t *testing.T, root string) {
			do(t, os.Symlink(root+"/outside/new", root+"/parent/f"))
		}, 73},
		"the name is a directory": {func(t *testing.T, root string) { do(t, os.Mkdir(root+"/parent/f", 0o700)) }, 73},
		"the name is a pipe":      {func(t *testing.T, root string) { do(t, syscall.Mkfifo(root+"/parent/f", 0o600)) }, 73},
		"the stage is a link": {func(t *testing.T, root string) {
			do(t, os.Rename(root+"/parent/.stage", root+"/moved"))
			do(t, os.Symlink(root+"/moved", root+"/parent/.stage"))
		}, 73},
		"the stage is gone": {func(t *testing.T, root string) { do(t, os.RemoveAll(root+"/parent/.stage")) }, 73},
	} {
		t.Run(name, func(t *testing.T) {
			root := sandboxRoot(t)
			for _, dir := range []string{"parent", "outside"} {
				do(t, os.Mkdir(filepath.Join(root, dir), 0o700))
			}
			writeFile(t, root+"/outside/keep", "mine", 0o600)
			stage := stageStep(root+"/parent", "f", ".stage", "file")
			cmd := exec.Command(stage[0], stage[1:]...)
			cmd.Stdin = strings.NewReader("new")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("stage: %v %s", err, out)
			}
			tc.change(t, root)
			before, err := os.Lstat(root + "/parent/f")
			if code, out := runCode(t, publishStep(root+"/parent", "f", ".stage", "file", "644", "3")); code != tc.code {
				t.Fatalf("publish = exit %d %q, want %d", code, out, tc.code)
			}
			if got := entries(t, root+"/outside"); !maps.Equal(got, map[string]string{"keep": "mine"}) {
				t.Errorf("outside the path = %q, want it untouched", got)
			}
			if info, err := os.Stat(root + "/outside/keep"); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("outside the path: %v / %v, want mode 0600 as it was", info, err)
			}
			if tc.code == 0 {
				if got := entries(t, root+"/parent"); !maps.Equal(got, map[string]string{"f": "new"}) {
					t.Errorf("the parent holds %q, want f alone", got)
				}
				return
			}
			if after, afterErr := os.Lstat(root + "/parent/f"); (err == nil) != (afterErr == nil) || err == nil && !os.SameFile(before, after) {
				t.Errorf("a refused publish left %v (%v) at the name, want %v (%v)", after, afterErr, before, err)
			}
		})
	}
}

// A published file takes the name of the one there, whose content stays as it
// was for its other names and for a process that has it open: nothing is
// written into what is at the path.
func TestPublishReplacesAFileAndNeverWritesIntoIt(t *testing.T) {
	onBothPaths(t, testPublishReplacesAFileAndNeverWritesIntoIt)
}
func testPublishReplacesAFileAndNeverWritesIntoIt(t *testing.T) {
	needPublish(t)
	root := sandboxRoot(t)
	writeFile(t, root+"/f", "old", 0o600)
	if err := os.Link(root+"/f", root+"/other"); err != nil {
		t.Fatal(err)
	}
	if code, message := copyIn(t, os.Getenv("PATH"), root+"/f", []byte("new")); code != http.StatusNoContent {
		t.Fatalf("the upload = %d %q, want 204", code, message)
	}
	if got := entries(t, root); !maps.Equal(got, map[string]string{"f": "new", "other": "old"}) {
		t.Fatalf("the directory holds %q, want the old file under its other name", got)
	}
}

// A failed upload's stage is removed with what is in it, and a link in its
// place goes alone. Nothing is removed through a symlinked parent.
func TestAFailedUploadsStageIsRemovedAndNothingElse(t *testing.T) {
	onBothPaths(t, testAFailedUploadsStageIsRemovedAndNothingElse)
}
func testAFailedUploadsStageIsRemovedAndNothingElse(t *testing.T) {
	root := sandboxRoot(t)
	for _, dir := range []string{"parent/.stage", "parent/keep", "outside"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, root+"/parent/.stage/data", "half", 0o600)
	writeFile(t, root+"/outside/keep", "mine", 0o600)
	for link, target := range map[string]string{"parent/.link": "outside", "alias": "parent"} {
		if err := os.Symlink(filepath.Join(root, target), filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	if code, out := runCode(t, removeStep(root+"/alias", ".stage")); code != 74 {
		t.Errorf("a removal through a symlinked parent = exit %d %q, want 74", code, out)
	}
	if _, err := os.Stat(root + "/parent/.stage/data"); err != nil {
		t.Errorf("it removed the stage: %v", err)
	}
	for _, stage := range []string{".stage", ".link", ".gone"} {
		if code, out := runCode(t, removeStep(root+"/parent", stage)); code != 0 {
			t.Errorf("removing %s = exit %d %q, want 0", stage, code, out)
		}
	}
	if err := os.Remove(root + "/alias"); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"outside/": "", "outside/keep": "mine", "parent/": "", "parent/keep/": ""}
	if got := entries(t, root); !maps.Equal(got, want) {
		t.Errorf("left %q, want %q", got, want)
	}
}
