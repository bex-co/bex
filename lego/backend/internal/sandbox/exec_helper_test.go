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

package sandbox

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The exec helper (cmd/bex-exec, w22/m790) runs a command as the shell
// wrapper does. Every test of the wrapper runs on both paths: through the
// shell, with execHelper naming no file, as in a pod created before the
// helper, and through the helper this package builds.

func TestMain(m *testing.M) {
	code := m.Run()
	if helperDir != "" {
		_ = os.RemoveAll(helperDir)
	}
	os.Exit(code)
}

var (
	helperMu     sync.Mutex
	helperDir    string
	helperBuilds = map[string]string{}
)

// builtExecHelper is cmd/bex-exec built once for this package's tests, with
// the contracts it knows set to contract, or its own when that is empty. It
// skips the test where the helper cannot be built.
func builtExecHelper(t *testing.T, contract string) string {
	t.Helper()
	helperMu.Lock()
	defer helperMu.Unlock()
	if path, ok := helperBuilds[contract]; ok {
		if path == "" {
			t.Skip("the exec helper could not be built here")
		}
		return path
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		goBin = filepath.Join(runtime.GOROOT(), "bin", "go")
	}
	if helperDir == "" {
		if helperDir, err = os.MkdirTemp("", "bex-exec-test-"); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(helperDir, "contract-"+contract)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// The binary keeps its name: the tests tell the paths apart by it.
	path := filepath.Join(dir, "bex-exec")
	args := []string{"build", "-o", path}
	if contract != "" {
		args = append(args, "-ldflags", "-X main.contracts="+contract)
	}
	build := exec.Command(goBin, append(args, "github.com/bex-co/bex/lego/backend/cmd/bex-exec")...)
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		helperBuilds[contract] = ""
		t.Skipf("the exec helper could not be built here: %v\n%s", err, out)
	}
	helperBuilds[contract] = path
	return path
}

// useExecHelper points the wrapper at path for one test.
func useExecHelper(t *testing.T, path string) {
	t.Helper()
	prev := execHelper
	execHelper = path
	t.Cleanup(func() { execHelper = prev })
}

// onBothPaths runs a wrapper test through the shell and through the helper.
func onBothPaths(t *testing.T, body func(t *testing.T)) {
	t.Helper()
	t.Run("shell", func(t *testing.T) {
		useExecHelper(t, filepath.Join(t.TempDir(), "bex-exec"))
		body(t)
	})
	t.Run("helper", func(t *testing.T) {
		useExecHelper(t, builtExecHelper(t, ""))
		body(t)
	})
}

// parentOfCommand runs a registered command that reports the name of the
// process it runs under: the helper, or the shell wrapper.
func parentOfCommand(t *testing.T) string {
	t.Helper()
	needProc(t)
	cmd, out, errOut := registeredCommand(t, filepath.Join(t.TempDir(), "exe-h1"), `cat /proc/$PPID/comm; exit 6`)
	if code := commandExitCode(t, cmd.Run()); code != 6 {
		t.Fatalf("exit %d (stderr %q), want the command's 6", code, errOut)
	}
	return strings.TrimSpace(out.String())
}

// A pod with the helper runs each command under it; one without runs it
// under the shell wrapper.
func TestTheWrapperHandsTheCommandToTheHelperWhenThePodHasIt(t *testing.T) {
	useExecHelper(t, builtExecHelper(t, ""))
	if got := parentOfCommand(t); got != "bex-exec" {
		t.Fatalf("the command ran under %q, want the helper", got)
	}
	useExecHelper(t, filepath.Join(t.TempDir(), "bex-exec"))
	if got := parentOfCommand(t); got == "bex-exec" || got == "" {
		t.Fatalf("with no helper the command ran under %q, want the shell", got)
	}
}

// A helper the wrapper cannot run, or one from a contract it does not know,
// leaves the command to the shell, which runs it as before.
func TestTheShellRunsTheCommandWhenTheHelperCannot(t *testing.T) {
	notExecutable := filepath.Join(t.TempDir(), "bex-exec")
	if err := os.WriteFile(notExecutable, []byte("#!/bin/sh\nexit 99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, helper := range map[string]string{
		"not executable":      notExecutable,
		"an earlier contract": builtExecHelper(t, "v0"),
	} {
		useExecHelper(t, helper)
		if got := parentOfCommand(t); got == "bex-exec" || got == "" {
			t.Errorf("%s: the command ran under %q, want the shell", name, got)
		}
		dir := t.TempDir()
		cmd, out, errOut := registeredCommand(t, filepath.Join(dir, "exe-h2"), `echo out; echo err >&2; exit 5`)
		if code := commandExitCode(t, cmd.Run()); code != 5 || out.String() != "out\n" || errOut.String() != "err\n" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errOut)
		}
		if got := probeRegistry(t, dir, "exe-h2"); !strings.HasPrefix(got, "exited exe-h2 5 ") {
			t.Errorf("%s: probe = %q, want exe-h2 exited 5", name, got)
		}
	}
}

// The helper needs none of the shell's copy tools, so an image without tee,
// awk, setsid or mkfifo gets its commands' output copied too (w22/m790).
func TestTheHelperCopiesWhereTheImageLacksTheShellsTools(t *testing.T) {
	useExecHelper(t, builtExecHelper(t, ""))
	target := copyingTo(t)
	dir := t.TempDir()
	cmd, out, errOut := registeredCommand(t, filepath.Join(dir, "exe-h3"), `echo out; echo err >&2; exit 2`)
	cmd.Env[1] = "PATH=" + pathWithBash(t)
	if code := commandExitCode(t, cmd.Run()); code != 2 || out.String() != "out\n" || errOut.String() != "err\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if got, want := copiedLines(t, target), []string{"\x1eeerr", "\x1eoout"}; !slices.Equal(got, want) {
		t.Fatalf("the log holds %q, want %q", got, want)
	}
}

// The copiers ignore SIGPIPE; the command does not, so a pipeline ends when
// its reader does, and the command sees no PIPE trap (w22/m790 t001).
func TestTheCommandKeepsTheDefaultSIGPIPE(t *testing.T) {
	onBothPaths(t, testTheCommandKeepsTheDefaultSIGPIPE)
}
func testTheCommandKeepsTheDefaultSIGPIPE(t *testing.T) {
	copyingTo(t)
	dir := t.TempDir()
	cmd, out, errOut := registeredCommand(t, filepath.Join(dir, "exe-h4"), `trap; yes | head -1; echo "${PIPESTATUS[0]}"`)
	if code := commandExitCode(t, cmd.Run()); code != 0 {
		t.Fatalf("exit %d (stderr %q)", code, errOut)
	}
	if want := fmt.Sprintf("y\n%d\n", 128+13); out.String() != want {
		t.Fatalf("stdout %q, want %q: yes ended by SIGPIPE, and no trap listed", out, want)
	}
}

// The helper writes the registry entry whole, and names only the command
// and itself.
func TestTheHelpersRegistryEntryNamesTheCommandAndTheHelper(t *testing.T) {
	needProc(t)
	useExecHelper(t, builtExecHelper(t, ""))
	dir := t.TempDir()
	// Use only shell builtins. Starting cat would give a late writer time
	// to catch up. The command must keep its arguments and stdin, too.
	reg := filepath.Join(dir, "exe-h5")
	cmd, out, errOut := registeredCommand(t, reg, `IFS= read -r entry < "$REG.run" || exit 8
[ ! -e /proc/$$/fd/3 ] && [ "$0" = bash ] && [ "$#" = 0 ] || exit 9
IFS= read -r input && [ "$input" = hello ] || exit 10
printf '%s\n%s %s\n' "$entry" "$$" "$PPID"`)
	cmd.Env = append(cmd.Env, "REG="+reg)
	cmd.Stdin = strings.NewReader("hello\n")
	if code := commandExitCode(t, cmd.Run()); code != 0 {
		t.Fatalf("exit %d (stderr %q)", code, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("stdout %q", out)
	}
	entry, ids := strings.Fields(lines[0]), strings.Fields(lines[1])
	if len(entry) != 4 || len(ids) != 2 || entry[0] != ids[0] || entry[2] != ids[1] {
		t.Fatalf("entry %q, want command and helper %q with their start times", lines[0], ids)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "exe-h5.*")); len(left) != 0 {
		t.Errorf("the helper left %v", left)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "exits")); !bytes.HasPrefix(b, []byte("exe-h5 0 ")) {
		t.Errorf("exits = %q", b)
	}
}

// If the helper cannot publish the entry, the fallback must run the
// command exactly once, after recording the shell's own PIDs.
func TestTheHelperHandsBackBeforeRunningAnUnregisteredCommand(t *testing.T) {
	needProc(t)
	useExecHelper(t, builtExecHelper(t, ""))
	reg := filepath.Join(t.TempDir(), "exe-h6")
	if err := os.Mkdir(reg+".run.new", 0o700); err != nil {
		t.Fatal(err)
	}
	cmd, out, errOut := registeredCommand(t, reg, `echo ran
read -r pid start parent pstart < "$REG.run" && [ "$pid $parent" = "$$ $PPID" ]`)
	cmd.Env = append(cmd.Env, "REG="+reg)
	if code := commandExitCode(t, cmd.Run()); code != 0 || out.String() != "ran\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}
