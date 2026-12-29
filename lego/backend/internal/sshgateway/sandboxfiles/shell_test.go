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
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// runCode runs command, with env (and PATH) when given, and returns its exit
// status and stdout.
func runCode(t *testing.T, command []string, env ...string) (int, []byte) {
	t.Helper()
	cmd := exec.Command(command[0], command[1:]...)
	if env != nil {
		cmd.Env = append(env, "PATH="+os.Getenv("PATH"))
	}
	out, err := cmd.Output()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), out
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, out
}

// tarNames lists the members of a download script's directory output.
func tarNames(t *testing.T, out []byte) []string {
	t.Helper()
	var names []string
	for _, m := range members(t, bytes.TrimPrefix(out, []byte("directory\n"))) {
		names = append(names, m.name)
	}
	return names
}

// An upload never follows a symlink: through one it would write where its
// ticket did not name. A symlinked ancestor answers its own exit (74), a
// symlinked destination the existing-destination one (73). A follow variable
// in the environment, which a tenant's image or sandbox env can set, changes
// nothing.
func TestShellRejectsExistingSymlinkAncestorsAndTargets(t *testing.T) {
	onBothPaths(t, testShellRejectsExistingSymlinkAncestorsAndTargets)
}
func testShellRejectsExistingSymlinkAncestorsAndTargets(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	actual, alias := filepath.Join(root, "actual"), filepath.Join(root, "alias")
	if err := os.Mkdir(actual, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(actual, alias); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		command []string
		code    int
	}{
		{checkStep(alias, "new-file", "file"), 74},
		{stageStep(alias, "new-file", ".bex-copy-test", "file"), 74},
		{checkStep(root, "alias", "directory"), 73},
		{stageStep(root, "alias", ".bex-copy-test", "directory"), 73},
	} {
		for _, env := range [][]string{nil, {"follow=1", "HOME=" + root}} {
			if code, out := runCode(t, tc.command, env...); code != tc.code || len(out) != 0 {
				t.Errorf("%q with env %q = exit %d %q, want exit %d and no output", tc.command[4:], env, code, out, tc.code)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(actual, ".bex-copy-test")); !os.IsNotExist(err) {
		t.Fatal("upload followed symlink ancestor")
	}
}

// A download reads its source as the sandbox's filesystem resolves it
// (w32/024): a symlink to a file sends the file, one to a directory that
// directory's tree, and a path through a symlinked directory (a virtualenv's
// lib64 -> lib) its target. Only a dangling one is missing.
func TestADownloadFollowsSymlinks(t *testing.T) { onBothPaths(t, testADownloadFollowsSymlinks) }
func testADownloadFollowsSymlinks(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	site := filepath.Join(home, "venv", "lib", "python3.12")
	if err := os.MkdirAll(site, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "x.py"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"venv/lib64": "lib",
		"py-link":    "venv/lib/python3.12/x.py",
		"dir-link":   "venv/lib/python3.12",
		"dangling":   "missing",
	} {
		if err := os.Symlink(target, filepath.Join(home, link)); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		parent, name string
		code         int
		check        func([]byte) bool
	}{
		{".", "py-link", 0, func(out []byte) bool { return string(out) == "file\nx" }},
		{"venv/lib64/python3.12", "x.py", 0, func(out []byte) bool { return string(out) == "file\nx" }},
		{"venv/lib64", "python3.12", 0, func(out []byte) bool { return slices.Contains(tarNames(t, out), "./x.py") }},
		{".", "dir-link", 0, func(out []byte) bool { return slices.Contains(tarNames(t, out), "./x.py") }},
		{filepath.Join(home, "venv"), "lib64", 0, func(out []byte) bool { return slices.Contains(tarNames(t, out), "./python3.12/x.py") }},
		{".", "dangling", 66, func(out []byte) bool { return len(out) == 0 }},
	} {
		code, out := runCode(t, downloadStep(tc.parent, tc.name), "HOME="+home)
		if code != tc.code || !tc.check(out) {
			t.Errorf("download of %s/%s = exit %d %q, want exit %d", tc.parent, tc.name, code, out, tc.code)
		}
	}
}

// w8-routine/452: a directory whose name ends in a newline is a parent like
// any other, and so is a starting directory named so. A command substitution
// drops trailing newlines: the upload's check that its parent is no symlink
// read such a parent as one (74), and a relative path under such a starting
// directory found no parent (66).
func TestADirectoryWhoseNameEndsInANewlineIsAParent(t *testing.T) {
	onBothPaths(t, testADirectoryWhoseNameEndsInANewlineIsAParent)
}
func testADirectoryWhoseNameEndsInANewlineIsAParent(t *testing.T) {
	needPublish(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(root, "nl\n")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	const name = "b\\s\n"
	under := []string{"HOME=" + parent}
	for _, tc := range []struct {
		command []string
		env     []string
	}{
		{checkStep(parent, name, "file"), nil},
		{stageStep(parent, name, ".bex-copy-nl", "file"), nil},
		{publishStep(parent, name, ".bex-copy-nl", "file", "644", "0"), nil},
		{checkStep(".", "new", "file"), under},
	} {
		if code, out := runCode(t, tc.command, tc.env...); code != 0 {
			t.Fatalf("%q with env %q = exit %d %q, want 0", tc.command[5:], tc.env, code, out)
		}
	}
	if info, err := os.Lstat(filepath.Join(parent, name)); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("published %v, %v; want a regular file", info, err)
	}
	for _, tc := range []struct {
		parent string
		env    []string
	}{{parent, nil}, {".", under}} {
		if code, out := runCode(t, downloadStep(tc.parent, name), tc.env...); code != 0 || string(out) != "file\n" {
			t.Errorf("download from %q with env %q = exit %d %q, want the empty file", tc.parent, tc.env, code, out)
		}
	}
}

func TestStageUsesLiteralArgumentsAndNeverPublishes(t *testing.T) {
	onBothPaths(t, testStageUsesLiteralArgumentsAndNeverPublishes)
}
func testStageUsesLiteralArgumentsAndNeverPublishes(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	name := "quotes' $(touch injected); file"
	command := stageStep(root, name, ".bex-copy-test", "file")
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin = bytes.NewReader([]byte{0, 255, 1})
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stage: %v: %s", err, output)
	}
	got, err := os.ReadFile(filepath.Join(root, ".bex-copy-test", "data"))
	if err != nil || !bytes.Equal(got, []byte{0, 255, 1}) {
		t.Fatalf("staged = %v, %v", got, err)
	}
	for _, forbidden := range []string{name, "injected"} {
		if _, err := os.Stat(filepath.Join(root, forbidden)); !os.IsNotExist(err) {
			t.Fatalf("stage published or executed %q", forbidden)
		}
	}
}

// w8/313: a stage that refuses still reads the whole upload before it exits
// with the refusal's code, because a pods/exec stdin stream the remote stops
// reading stalls the exec instead of ending it.
func TestARefusingStageDrainsTheUpload(t *testing.T) {
	onBothPaths(t, testARefusingStageDrainsTheUpload)
}
func testARefusingStageDrainsTheUpload(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "dir"), 0700); err != nil {
		t.Fatal(err)
	}
	// A tar that fails without reading the rest of its input, as on a full
	// sandbox disk; GNU tar reads a bad archive to its end on its own.
	failingTar := t.TempDir()
	if err := os.WriteFile(filepath.Join(failingTar, "tar"), []byte("#!/bin/sh\nexit 2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	extractionFails := 2 // that tar's exit
	if _, err := os.Stat(helperPath); err == nil {
		extractionFails = 1 // the helper's own, for what is no archive
	}
	upload := bytes.Repeat([]byte("x"), 3<<20)
	for _, tc := range []struct {
		name, parent, entry, kind, path string
		code                            int
	}{
		{"file onto a directory", root, "dir", "file", "", 73},
		{"directory onto an existing one", root, "dir", "directory", "", 73},
		{"missing parent", filepath.Join(root, "missing"), "f", "file", "", 66},
		{"extraction fails midway", root, "new", "directory", failingTar + ":", extractionFails},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdin := bytes.NewReader(upload)
			command := stageStep(tc.parent, tc.entry, ".bex-copy-test", tc.kind)
			cmd := exec.Command(command[0], command[1:]...)
			cmd.Env = []string{"PATH=" + tc.path + os.Getenv("PATH")}
			cmd.Stdin = stdin
			err := cmd.Run()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != tc.code {
				t.Fatalf("stage = %v, want exit %d", err, tc.code)
			}
			if read := len(upload) - stdin.Len(); read != len(upload) {
				t.Fatalf("stage read %d of %d upload bytes before refusing", read, len(upload))
			}
			if _, err := os.Stat(filepath.Join(root, ".bex-copy-test")); !os.IsNotExist(err) {
				t.Fatal("a refused stage left its staging directory")
			}
		})
	}
}

// w32/045: a file publishes only when its stage holds every byte the gateway
// sent it, after decoding, so a stream the exec cut short is never installed.
// The stage cannot check this itself: a gzipped file's length is known only
// once its trailer is read.
func TestPublishRefusesAFileItsStageDoesNotHoldWhole(t *testing.T) {
	onBothPaths(t, testPublishRefusesAFileItsStageDoesNotHoldWhole)
}
func testPublishRefusesAFileItsStageDoesNotHoldWhole(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	command := stageStep(root, "f", ".bex-copy-test", "file")
	stage := exec.Command(command[0], command[1:]...)
	stage.Stdin = bytes.NewReader([]byte("abc"))
	if out, err := stage.CombinedOutput(); err != nil {
		t.Fatalf("stage: %v %s", err, out)
	}
	for _, size := range []string{"4", "2", ""} {
		if code, out := runCode(t, publishStep(root, "f", ".bex-copy-test", "file", "644", size)); code != 65 {
			t.Fatalf("publish of a 3-byte stage as %q bytes = exit %d %q, want 65", size, code, out)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "f")); !os.IsNotExist(err) {
		t.Fatalf("a short stage was published: %v", err)
	}
}

// w8/313: the stdin-less destination check refuses what the stage would.
func TestCheckRefusesTheStagesDestinations(t *testing.T) {
	onBothPaths(t, testCheckRefusesTheStagesDestinations)
}
func testCheckRefusesTheStagesDestinations(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "dir"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "file"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		parent, entry, kind string
		code                int
	}{
		{root, "dir", "directory", 73},
		{root, "dir", "file", 73},
		{root, "file", "directory", 73},
		{root, "link", "file", 73},
		{root, "file", "file", 0},
		{root, "new", "directory", 0},
		{root, "new", "file", 0},
		{filepath.Join(root, "missing"), "new", "file", 66},
	} {
		if code, _ := runCode(t, checkStep(tc.parent, tc.entry, tc.kind)); code != tc.code {
			t.Errorf("check %s %s as %s = exit %d, want %d", tc.parent, tc.entry, tc.kind, code, tc.code)
		}
	}
}

// useStartDirRecord points the file scripts at a record holding content, or
// at a path with no record when content is nil.
func useStartDirRecord(t *testing.T, content *string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(dir, "start-directory")
	if content != nil {
		if err := os.WriteFile(record, []byte(*content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	prev := startDirRecord
	startDirRecord = record
	t.Cleanup(func() { startDirRecord = prev })
}

// w3/m761: a relative path resolves from the sandbox's starting directory,
// the one its entrypoint recorded and its commands start in, as on Render
// ("Relative file paths also resolve from this directory"), and not from
// HOME. The directory may be reached through a symlink; a symlinked directory
// under it is still refused for an upload, and followed by a download.
func TestShellResolvesRelativePathsFromTheRecordedDirectory(t *testing.T) {
	onBothPaths(t, testShellResolvesRelativePathsFromTheRecordedDirectory)
}
func testShellResolvesRelativePathsFromTheRecordedDirectory(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, workdir, link := filepath.Join(root, "home"), filepath.Join(root, "my app"), filepath.Join(root, "app-link")
	for _, dir := range []string{home, filepath.Join(workdir, "rel"), filepath.Join(root, "elsewhere")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(workdir, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "elsewhere"), filepath.Join(workdir, "sneaky")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "elsewhere", "f.txt"), []byte("followed"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(stdin []byte, command []string) (int, []byte) {
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		cmd.Dir = root // the exec's cwd is neither
		cmd.Stdin = bytes.NewReader(stdin)
		out, err := cmd.Output()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), out
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0, out
	}
	for name, line := range map[string]string{"named directly": workdir + "\n", "through a symlink": link + "\n"} {
		useStartDirRecord(t, &line)
		for _, parent := range []string{".", "rel"} {
			stage := ".bex-copy-" + strings.ReplaceAll(name, " ", "-")
			if code, out := run([]byte("abc"), stageStep(parent, "f.txt", stage, "file")); code != 0 {
				t.Fatalf("%s: stage under %q = exit %d %s", name, parent, code, out)
			}
			staged := filepath.Join(workdir, parent, stage, "data")
			if got, err := os.ReadFile(staged); err != nil || string(got) != "abc" {
				t.Fatalf("%s: %s = %q, %v; want the upload staged under the recorded directory", name, staged, got, err)
			}
			if err := os.Rename(staged, filepath.Join(workdir, parent, "f.txt")); err != nil {
				t.Fatal(err)
			}
			if code, out := run(nil, downloadStep(parent, "f.txt")); code != 0 || string(out) != "file\nabc" {
				t.Fatalf("%s: download of %s/f.txt = exit %d %q", name, parent, code, out)
			}
		}
		if code, _ := run([]byte("x"), stageStep("sneaky", "f.txt", ".bex-copy-test", "file")); code != 74 {
			t.Fatalf("%s: an upload through a symlinked directory = exit %d, want 74", name, code)
		}
		if code, out := run(nil, downloadStep("sneaky", "f.txt")); code != 0 || string(out) != "file\nfollowed" {
			t.Fatalf("%s: a download through a symlinked directory = exit %d %q, want it followed", name, code, out)
		}
		if code, _ := run(nil, checkStep("missing", "f.txt", "file")); code != 66 {
			t.Fatalf("%s: a missing relative parent = exit %d, want 66", name, code)
		}
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("HOME holds %v (%v); want nothing written under it", entries, err)
	}
	// An absolute path is itself, record or not.
	if code, out := run(nil, downloadStep(filepath.Join(workdir, "rel"), "f.txt")); code != 0 || string(out) != "file\nabc" {
		t.Fatalf("download of an absolute path = exit %d %q", code, out)
	}
}

// w3-routine/m828: when /etc/bex/start-directory records "/", relative paths
// resolve under "/" (never under HOME, and without a double leading slash).
func TestShellResolvesRelativePathsUnderRecordedRoot(t *testing.T) {
	onBothPaths(t, testShellResolvesRelativePathsUnderRecordedRoot)
}
func testShellResolvesRelativePathsUnderRecordedRoot(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	relDir := strings.TrimPrefix(dir, "/")
	topEntry := strings.SplitN(relDir, "/", 2)[0]
	line := "/\n"
	useStartDirRecord(t, &line)

	run := func(stdin []byte, command []string) (int, []byte) {
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		cmd.Dir = home // neither / nor dir
		cmd.Stdin = bytes.NewReader(stdin)
		out, err := cmd.Output()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), out
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0, out
	}

	// Staging and downloading a relative path resolves under "/" into dir.
	if code, out := run([]byte("root-ok"), stageStep(relDir, "probe.txt", ".bex-copy-root", "file")); code != 0 {
		t.Fatalf("stage under /%s = exit %d %s", relDir, code, out)
	}
	staged := filepath.Join(dir, ".bex-copy-root", "data")
	if got, err := os.ReadFile(staged); err != nil || string(got) != "root-ok" {
		t.Fatalf("%s = %q, %v; want upload staged under /", staged, got, err)
	}
	if err := os.Rename(staged, filepath.Join(dir, "probe.txt")); err != nil {
		t.Fatal(err)
	}
	if code, out := run(nil, downloadStep(relDir, "probe.txt")); code != 0 || string(out) != "file\nroot-ok" {
		t.Fatalf("download of %s/probe.txt = exit %d %q", relDir, code, out)
	}
	// "." resolves to "/" itself: checking an existing top-level entry under /
	// answers 73 (already exists), not 0 (free in HOME).
	if code, _ := run(nil, checkStep(".", topEntry, "file")); code != 73 {
		t.Fatalf("check . %s under recorded / = exit %d, want 73 (exists under /)", topEntry, code)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("HOME holds %v (%v); want nothing written under it", entries, err)
	}
}

// A recorded directory that is gone resolves a relative path from /root,
// Render's fallback, as a command starts there; where that cannot be entered
// either, the parent does not exist (exit 66). It never resolves from HOME.
func TestShellFallsBackToRootWhenTheRecordedDirectoryIsGone(t *testing.T) {
	onBothPaths(t, testShellFallsBackToRootWhenTheRecordedDirectoryIsGone)
}
func testShellFallsBackToRootWhenTheRecordedDirectoryIsGone(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "in-home.txt"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	want := 66
	if exec.Command("/bin/sh", "-c", "cd /root").Run() == nil {
		want = 0 // running as root: /root/in-home.txt is free to be created
	}
	for name, line := range map[string]string{"removed": filepath.Join(root, "removed") + "\n", "empty": "", "relative": "app\n"} {
		useStartDirRecord(t, &line)
		// The check script writes nothing, so this is safe as any user.
		if code, _ := runCode(t, checkStep(".", "in-home.txt", "directory"), "HOME="+root); code != want {
			t.Errorf("%s: a relative path = exit %d, want %d (not HOME's 73)", name, code, want)
		}
	}
	// Removing the recorded WORKDIR at runtime leaves absolute uploads and
	// downloads working when pods/exec starts in "/" (w3-routine/m833).
	removedWorkdir := filepath.Join(root, "srv")
	if err := os.Mkdir(removedWorkdir, 0o700); err != nil {
		t.Fatal(err)
	}
	line := removedWorkdir + "\n"
	useStartDirRecord(t, &line)
	if err := os.RemoveAll(removedWorkdir); err != nil {
		t.Fatal(err)
	}
	absDir := filepath.Join(root, "abs")
	if err := os.Mkdir(absDir, 0o700); err != nil {
		t.Fatal(err)
	}
	command := stageStep(absDir, "after-rm.txt", ".bex-stage", "file")
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = "/"
	cmd.Env = []string{"HOME=" + root, "PATH=" + os.Getenv("PATH")}
	cmd.Stdin = bytes.NewReader([]byte("still-works"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stage absolute path after removing recorded WORKDIR: %v: %s", err, out)
	}
	if err := os.Rename(filepath.Join(absDir, ".bex-stage", "data"), filepath.Join(absDir, "after-rm.txt")); err != nil {
		t.Fatal(err)
	}
	dl := downloadStep(absDir, "after-rm.txt")
	dlCmd := exec.Command(dl[0], dl[1:]...)
	dlCmd.Dir = "/"
	dlCmd.Env = []string{"HOME=" + root, "PATH=" + os.Getenv("PATH")}
	if out, err := dlCmd.CombinedOutput(); err != nil || string(out) != "file\nstill-works" {
		t.Fatalf("download absolute path after removing recorded WORKDIR = %q, %v; want file\\nstill-works", out, err)
	}
}

// w32/m299: a sandbox created before w3/m761 has no starting-directory
// record, so a relative path is under the sandbox user's home, as it was,
// even when the home itself is reached through a symlink; a symlinked
// directory under home is still refused for an upload.
func TestShellResolvesRelativePathsUnderHome(t *testing.T) {
	onBothPaths(t, testShellResolvesRelativePathsUnderHome)
}
func testShellResolvesRelativePathsUnderHome(t *testing.T) {
	useStartDirRecord(t, nil)
	needPublish(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, homeLink := filepath.Join(root, "home"), filepath.Join(root, "home-link")
	if err := os.MkdirAll(filepath.Join(home, "rel"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, homeLink); err != nil {
		t.Fatal(err)
	}
	run := func(stdin []byte, command []string) ([]byte, error) {
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Env = []string{"HOME=" + homeLink, "PATH=" + os.Getenv("PATH")}
		cmd.Dir = root // the exec's cwd is not the home
		cmd.Stdin = bytes.NewReader(stdin)
		return cmd.Output()
	}
	for _, parent := range []string{"rel", "."} {
		if out, err := run([]byte("abc"), stageStep(parent, "f.txt", ".bex-copy-test", "file")); err != nil {
			t.Fatalf("stage under %q: %v %s", parent, err, out)
		}
		if out, err := run(nil, publishStep(parent, "f.txt", ".bex-copy-test", "file", "644", "3")); err != nil {
			t.Fatalf("publish under %q: %v %s", parent, err, out)
		}
		want := filepath.Join(home, parent, "f.txt")
		if got, err := os.ReadFile(want); err != nil || string(got) != "abc" {
			t.Fatalf("%s = %q, %v", want, got, err)
		}
		out, err := run(nil, downloadStep(parent, "f.txt"))
		if err != nil || string(out) != "file\nabc" {
			t.Fatalf("download of %s/f.txt = %q, %v", parent, out, err)
		}
	}
	// "." is the home directory itself (w32/022): path.Dir and path.Base of
	// "." are both ".", so a download archives home, and an upload to it is
	// refused like any existing directory destination.
	out, err := run(nil, downloadStep(".", "."))
	if err != nil || !bytes.HasPrefix(out, []byte("directory\n")) {
		t.Fatalf("download of home = %q, %v", out, err)
	}
	if names := tarNames(t, out); !slices.Contains(names, "./f.txt") || !slices.Contains(names, "./rel/f.txt") {
		t.Fatalf("home archive = %v, want its files", names)
	}
	for _, kind := range []string{"directory", "file"} {
		if _, err := run(nil, checkStep(".", ".", kind)); err == nil {
			t.Fatalf("an upload of a %s to home itself was let through", kind)
		}
	}
	if err := os.Symlink(filepath.Join(root, "elsewhere"), filepath.Join(home, "sneaky")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "elsewhere"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := run([]byte("x"), stageStep("sneaky", "f.txt", ".bex-copy-test", "file")); err == nil {
		t.Fatal("a symlinked directory under home was entered")
	}
	if _, err := run(nil, downloadStep("missing", "f.txt")); err == nil {
		t.Fatal("a missing relative parent read as success")
	}
}

// w32/018: a directory upload keeps each file's modification time and
// publishes its root with the archive's own mode,
// not the 0700 staging leaves; a single uploaded file is published 0644, a
// plain create's mode. The published file modes inside the tree are tar's own
// and are not asserted: they depend on the extracting user and tar.
func TestUploadKeepsModTimesAndPublishesPlainModes(t *testing.T) {
	onBothPaths(t, testUploadKeepsModTimesAndPublishesPlainModes)
}
func testUploadKeepsModTimesAndPublishesPlainModes(t *testing.T) {
	needPublish(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := func(stdin []byte, command []string) {
		t.Helper()
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Env = []string{"HOME=" + root, "PATH=" + os.Getenv("PATH")}
		cmd.Stdin = bytes.NewReader(stdin)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%q: %v %s", command[4:], err, out)
		}
	}
	mtime := time.Unix(1767323045, 0)
	src := archive(t,
		&tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o750, ModTime: mtime},
		&tar.Header{Name: "x.sh", Typeflag: tar.TypeReg, Mode: 0o755, Size: 3, ModTime: mtime},
		&tar.Header{Name: "sub/", Typeflag: tar.TypeDir, Mode: 0o750, ModTime: mtime},
		&tar.Header{Name: "sub/y.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2, ModTime: mtime},
	)
	var clean bytes.Buffer
	mode, err := copyArchive(&clean, bytes.NewReader(src), "tea-a")
	if err != nil || mode != 0o750 {
		t.Fatalf("copyArchive = %o, %v; want the root's 750", mode, err)
	}
	run(clean.Bytes(), stageStep(root, "m", ".bex-copy-dir", "directory"))
	run(nil, publishStep(root, "m", ".bex-copy-dir", "directory", strconv.FormatInt(mode, 8), "0"))
	if info, err := os.Stat(filepath.Join(root, "m")); err != nil || info.Mode().Perm() != 0o750 {
		t.Fatalf("published root = %v, %v; want the archive root's 0750", info, err)
	}
	for _, name := range []string{"x.sh", "sub/y.txt"} {
		if info, err := os.Stat(filepath.Join(root, "m", name)); err != nil || !info.ModTime().Equal(mtime) {
			t.Fatalf("%s = %v, %v; want modified at %s", name, info, err, mtime)
		}
	}

	run([]byte("abc"), stageStep(root, "single.sh", ".bex-copy-file", "file"))
	run(nil, publishStep(root, "single.sh", ".bex-copy-file", "file", strconv.FormatInt(plainFileMode, 8), "3"))
	if info, err := os.Stat(filepath.Join(root, "single.sh")); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("published file = %v, %v; want 0644", info, err)
	}
}

// An archive with no root entry publishes its directory 0755, and an entry
// time outside what USTAR holds is clamped rather than failing the upload.
func TestCopyArchiveDefaultsTheRootModeAndClampsTimes(t *testing.T) {
	var clean bytes.Buffer
	mode, err := copyArchive(&clean, bytes.NewReader(archive(t,
		&tar.Header{Name: "early", Typeflag: tar.TypeReg, Mode: 0o600, ModTime: time.Unix(-5, 0)},
		&tar.Header{Name: "late", Typeflag: tar.TypeReg, Mode: 0o600, ModTime: time.Unix(1<<40, 0), Format: tar.FormatPAX},
	)), "tea-a")
	if err != nil || mode != plainDirMode {
		t.Fatalf("copyArchive = %o, %v; want the default %o", mode, err, plainDirMode)
	}
	tr := tar.NewReader(&clean)
	for _, want := range []int64{0, 1<<33 - 1} {
		h, err := tr.Next()
		if err != nil || h.ModTime.Unix() != want {
			t.Fatalf("entry %v (err %v), want mtime %d", h, err, want)
		}
	}
}
