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

package sandboxdir

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// tempDir is a temporary directory by its physical path, so a shell's pwd
// prints the same string (macOS reaches its temporary directory by a link).
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// sh runs script under this host's /bin/sh from dir, with env as its whole
// environment (PATH added), and returns its stdout and exit code.
func sh(t *testing.T, dir string, env []string, script string, args ...string) (string, int) {
	t.Helper()
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh on this host")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", append([]string{"-c", script, "bex-test"}, args...)...)
	cmd.Dir = dir
	if !slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "PATH=") }) {
		env = append(env, "PATH="+os.Getenv("PATH"))
	}
	cmd.Env = env
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("the script did not finish: %v", ctx.Err())
	}
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	if errOut.Len() > 0 {
		t.Logf("stderr: %s", errOut.String())
	}
	return out.String(), code
}

// decide runs the entrypoint's decision from dir and returns what the record
// then holds ("" when there is none).
func decide(t *testing.T, dir, record string, env ...string) string {
	t.Helper()
	out, code := sh(t, dir, env, Decide+`decide_start_dir "$1"; echo went-on`, record)
	if code != 0 || out != "went-on\n" {
		t.Fatalf("the decision stopped the entrypoint: exit %d, %q", code, out)
	}
	got, err := os.ReadFile(record)
	if err != nil {
		return ""
	}
	return string(got)
}

// decideWithWorkdir runs the entrypoint's decision from dir with an optional
// second image_workdir argument and returns what the record then holds.
func decideWithWorkdir(t *testing.T, dir, record, workdir string, env ...string) string {
	t.Helper()
	out, code := sh(t, dir, env, Decide+`decide_start_dir "$1" "$2"; echo went-on`, record, workdir)
	if code != 0 || out != "went-on\n" {
		t.Fatalf("the decision stopped the entrypoint: exit %d, %q", code, out)
	}
	got, err := os.ReadFile(record)
	if err != nil {
		return ""
	}
	return string(got)
}

// needStat skips a case that rests on the directory's modification time on a
// host whose stat has no -c (macOS): the sandbox's own userland is Linux's.
func needStat(t *testing.T) {
	t.Helper()
	if err := exec.Command("stat", "-c", "%Y", ".").Run(); err != nil {
		t.Skip("stat -c is not available on this host; runs on Linux CI")
	}
}

func setAge(t *testing.T, dir string, age time.Duration) {
	t.Helper()
	at := time.Now().Add(-age)
	if err := os.Chtimes(dir, at, at); err != nil {
		t.Fatal(err)
	}
}

// Render: the default image is "Always /root", and a custom image with no
// WORKDIR starts in /root. Both reach the entrypoint as the directory "/".
func TestAnImageWithNoWorkdirStartsInRoot(t *testing.T) {
	record := filepath.Join(tempDir(t), "etc", "bex", "start-directory")
	if got := decide(t, "/", record); got != "/root\n" {
		t.Fatalf("record = %q, want /root for an entrypoint started in /", got)
	}
	recordEmpty := filepath.Join(tempDir(t), "etc", "bex", "start-directory")
	if got := decideWithWorkdir(t, "/", recordEmpty, ""); got != "/root\n" {
		t.Fatalf("record with empty workdir = %q, want /root", got)
	}
}

// w3-routine/m828: an imported image whose OCI config explicitly sets
// WORKDIR / passes "/" (or "//") as the second argument so the entrypoint
// distinguishes it from an image with no WORKDIR and records "/".
func TestAnImageWithWorkdirRootStartsInRoot(t *testing.T) {
	home := tempDir(t)
	for _, tc := range []struct {
		name, workdir, want string
	}{
		{"explicit slash", "/", "/\n"},
		{"redundant slashes", "//", "/\n"},
		{"empty workdir", "", "/root\n"},
		{"non-root workdir when cwd is slash", "/app", "/root\n"},
		{"relative workdir", "app", "/root\n"},
		{"slash with space", " /", "/root\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := filepath.Join(tempDir(t), "etc", "bex", "start-directory")
			if got := decideWithWorkdir(t, "/", record, tc.workdir); got != tc.want {
				t.Fatalf("decide_start_dir record %q from / = %q, want %q", tc.workdir, got, tc.want)
			}
			if tc.want == "/\n" {
				if resolved := resolve(t, record, "HOME="+home); resolved != "/" {
					t.Fatalf("Resolve(%q) = %q, want /", record, resolved)
				}
			}
		})
	}
	// An existing record (resume or restored snapshot) is never overwritten
	// even when WORKDIR / is passed.
	record := filepath.Join(tempDir(t), "start-directory")
	if err := os.WriteFile(record, []byte("/app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := decideWithWorkdir(t, "/", record, "/"); got != "/app\n" {
		t.Fatalf("existing record overwritten: got %q, want /app\\n", got)
	}
}

// "The image's defined WORKDIR, if it exists as a directory during sandbox
// boot": a directory that holds anything is the image's, whatever its time
// (the runtime's own mount points land in directories the image holds).
func TestAWorkdirTheImageHoldsIsTheStartingDirectory(t *testing.T) {
	workdir := filepath.Join(tempDir(t), "app with space")
	if err := os.MkdirAll(filepath.Join(workdir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	setAge(t, workdir, 0)
	record := filepath.Join(tempDir(t), "start-directory")
	if got := decide(t, workdir, record); got != workdir+"\n" {
		t.Fatalf("record = %q, want the image's directory %q", got, workdir)
	}
}

// The container runtime creates a WORKDIR the image lacks before the
// entrypoint runs, so the directory always exists: an empty one modified
// within ten seconds of the boot was made by the runtime ("Otherwise,
// /root"), and an empty one older than that is the image's own.
func TestAnEmptyWorkdirIsTheImagesOnlyWhenItIsOlderThanTheBoot(t *testing.T) {
	needStat(t)
	for _, tc := range []struct {
		name string
		age  time.Duration
		held bool
	}{
		{"made this second", 0, false},
		{"made three seconds ago", 3 * time.Second, false},
		{"thirty seconds old", 30 * time.Second, true},
		{"from the image's build", 400 * 24 * time.Hour, true},
		// A clock a little ahead still reads as this boot; a time far in the
		// future is not this boot's.
		{"three seconds ahead", -3 * time.Second, false},
		{"a day ahead", -24 * time.Hour, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workdir := filepath.Join(tempDir(t), "app")
			if err := os.Mkdir(workdir, 0o755); err != nil {
				t.Fatal(err)
			}
			setAge(t, workdir, tc.age)
			want := "/root\n"
			if tc.held {
				want = workdir + "\n"
			}
			if got := decide(t, workdir, filepath.Join(tempDir(t), "start-directory")); got != want {
				t.Fatalf("record = %q, want %q", got, want)
			}
			// The runtime-made directory stays: pods/exec starts in it.
			if _, err := os.Stat(workdir); err != nil {
				t.Fatalf("the directory was removed: %v", err)
			}
		})
	}
}

// Where the directory's time cannot be read (an image with no stat), an empty
// WORKDIR is taken as the image's.
func TestAnEmptyWorkdirIsKeptWhenItsTimeCannotBeRead(t *testing.T) {
	bin := tempDir(t)
	for _, tool := range []string{"ls", "date", "mkdir"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("no %s on this host", tool)
		}
		if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	workdir := filepath.Join(tempDir(t), "app")
	if err := os.Mkdir(workdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := decide(t, workdir, filepath.Join(tempDir(t), "start-directory"), "PATH="+bin); got != workdir+"\n" {
		t.Fatalf("record = %q, want the directory %q kept", got, workdir)
	}
}

// The decision is taken once: a resume and a restored snapshot boot with the
// record already there, and by then a runtime-made directory looks like any
// other. Whatever the record holds, it is left alone.
func TestARecordIsNeverRewritten(t *testing.T) {
	workdir := filepath.Join(tempDir(t), "app")
	if err := os.MkdirAll(filepath.Join(workdir, "now-holds-files"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"another directory": "/root\n", "empty": "", "not a path": "garbage"} {
		record := filepath.Join(tempDir(t), "start-directory")
		if err := os.WriteFile(record, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := decide(t, workdir, record); got != content {
			t.Errorf("%s: record = %q, want it unchanged %q", name, got, content)
		}
	}
	// A dangling link in the record's place is somebody's record too.
	record := filepath.Join(tempDir(t), "start-directory")
	if err := os.Symlink(filepath.Join(tempDir(t), "missing"), record); err != nil {
		t.Fatal(err)
	}
	decide(t, workdir, record)
	if target, err := os.Readlink(record); err != nil || !strings.HasSuffix(target, "missing") {
		t.Fatalf("the link in the record's place was replaced: %q, %v", target, err)
	}
}

// A record that cannot be written (an image whose USER cannot write /etc)
// leaves the sandbox without one and the entrypoint running.
func TestARecordThatCannotBeWrittenLeavesNone(t *testing.T) {
	blocker := filepath.Join(tempDir(t), "etc")
	if err := os.WriteFile(blocker, []byte("a file where the directory would be"), 0o644); err != nil {
		t.Fatal(err)
	}
	workdir := filepath.Join(tempDir(t), "app")
	if err := os.MkdirAll(filepath.Join(workdir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := decide(t, workdir, filepath.Join(blocker, "bex", "start-directory")); got != "" {
		t.Fatalf("record = %q, want none", got)
	}
}

// The record is one line. A WORKDIR whose name holds a newline cannot be
// kept in it, so it reads as none.
func TestAWorkdirWithANewlineStartsInRoot(t *testing.T) {
	workdir := filepath.Join(tempDir(t), "two\nlines")
	if err := os.MkdirAll(filepath.Join(workdir, "src"), 0o755); err != nil {
		t.Skipf("this filesystem refuses the name: %v", err)
	}
	if got := decide(t, workdir, filepath.Join(tempDir(t), "start-directory")); got != "/root\n" {
		t.Fatalf("record = %q, want /root", got)
	}
}

// resolve runs Resolve as both readers do and returns $start.
func resolve(t *testing.T, record string, env ...string) string {
	t.Helper()
	// The file scripts run it under `set -eu`, which a failed read or an
	// unset HOME must not trip.
	out, code := sh(t, "/", env, Resolve+`set -eu
start_dir "$1"
printf '%s' "$start"`, record)
	if code != 0 {
		t.Fatalf("start_dir exited %d", code)
	}
	return out
}

// rootFallback is what a record that names no directory resolves to on this
// host: /root where there is one, as in a sandbox, else nothing.
func rootFallback() string {
	if info, err := os.Stat("/root"); err == nil && info.IsDir() {
		return "/root"
	}
	return ""
}

// A sandbox created before w3/m761 has no record: it keeps $HOME, which its
// BatchSandbox sets to /home/render, and has no starting directory when HOME
// is unset or gone.
func TestWithoutARecordTheStartingDirectoryIsHome(t *testing.T) {
	home := tempDir(t)
	missing := filepath.Join(tempDir(t), "start-directory")
	if got := resolve(t, missing, "HOME="+home); got != home {
		t.Fatalf("start = %q, want $HOME %q", got, home)
	}
	for name, env := range map[string][]string{
		"unset":   nil,
		"missing": {"HOME=" + filepath.Join(home, "gone")},
		"a file":  {"HOME=/etc/hosts"},
	} {
		if got := resolve(t, missing, env...); got != "" {
			t.Errorf("HOME %s: start = %q, want none", name, got)
		}
	}
}

// A record names the starting directory whatever HOME says: on Render it
// depends on the image alone. The line is read as written, with or without
// its newline, spaces included.
func TestARecordNamesTheStartingDirectory(t *testing.T) {
	home := tempDir(t)
	workdir := filepath.Join(tempDir(t), "my app ")
	if err := os.Mkdir(workdir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"with a newline":    workdir + "\n",
		"without a newline": workdir,
		"with more lines":   workdir + "\n/somewhere/else\n",
	} {
		record := filepath.Join(tempDir(t), "start-directory")
		if err := os.WriteFile(record, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := resolve(t, record, "HOME="+home); got != workdir {
			t.Errorf("%s: start = %q, want the record's %q", name, got, workdir)
		}
	}
	// What Decide writes is what Resolve reads.
	record := filepath.Join(tempDir(t), "start-directory")
	if err := os.WriteFile(filepath.Join(workdir, "main.py"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	decide(t, workdir, record)
	if got := resolve(t, record, "HOME="+home); got != workdir {
		t.Fatalf("start after the decision = %q, want %q", got, workdir)
	}
}

// The tenant can rewrite the record, and can remove the directory it names:
// what no longer names a directory falls back to /root, Render's "Otherwise",
// never to HOME.
func TestARecordThatNamesNoDirectoryFallsBackToRoot(t *testing.T) {
	home := tempDir(t)
	file := filepath.Join(home, "a-file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"empty":            "",
		"a blank line":     "\n",
		"a relative path":  "app\n",
		"a removed one":    filepath.Join(home, "removed") + "\n",
		"a file":           file + "\n",
		"an option-like":   "-P\n",
		"a quoted command": "$(touch " + filepath.Join(home, "ran") + ")\n",
	} {
		record := filepath.Join(tempDir(t), "start-directory")
		if err := os.WriteFile(record, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := resolve(t, record, "HOME="+home); got != rootFallback() {
			t.Errorf("%s: start = %q, want %q", name, got, rootFallback())
		}
	}
	if _, err := os.Stat(filepath.Join(home, "ran")); err == nil {
		t.Fatal("the record's content was run as shell source")
	}
}

// Only a regular file is read: a FIFO or a directory put in the record's
// place cannot hold a command, and reads as no record.
func TestOnlyARegularFileIsARecord(t *testing.T) {
	home := tempDir(t)
	fifo := filepath.Join(tempDir(t), "start-directory")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Skipf("no FIFOs here: %v", err)
	}
	if got := resolve(t, fifo, "HOME="+home); got != home {
		t.Fatalf("a FIFO in the record's place: start = %q, want $HOME %q", got, home)
	}
	if got := resolve(t, tempDir(t), "HOME="+home); got != home {
		t.Fatalf("a directory in the record's place: start = %q, want $HOME %q", got, home)
	}
}
