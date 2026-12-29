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
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sandboxtest"
)

// A session's signals (w22/m1208) run the signal script against real
// processes under this host's /bin/sh and /proc, as pods/exec runs it in the
// sandbox, on the shell wrapper's path and the exec helper's.

// sessionRegisteredCommand is a session's command as the container runtime
// starts it: the session's wrapper, in a session of its own.
func sessionRegisteredCommand(t *testing.T, registry, command string) *exec.Cmd {
	t.Helper()
	cmd, _, _ := wrappedCommand(t, sessionArgv(command, registry))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

// signalRegistry runs the signal script for one execution.
func signalRegistry(t *testing.T, dir, signal, id string) {
	t.Helper()
	if out, err := exec.Command("/bin/sh", "-c", commandSignal, "bex-signal", dir, strings.TrimPrefix(signal, "SIG"), "5", id).CombinedOutput(); err != nil {
		t.Fatalf("signal: %v %s", err, out)
	}
}

// Each of Render's seven signals reaches the command's whole process group:
// the child the command waits on dies of it, and so does the command, whose
// exit log says so in the helper's signal field where the helper runs it.
// The command is bash, which ignores SIGQUIT (bash(1), SIGNALS), so at
// SIGQUIT only its child dies and bash runs on to its own exit.
func TestASessionSignalReachesTheCommandsProcessGroup(t *testing.T) {
	onBothPaths(t, testASessionSignalReachesTheCommandsProcessGroup)
}
func testASessionSignalReachesTheCommandsProcessGroup(t *testing.T) {
	needProc(t)
	_, err := os.Stat(execHelper)
	helper := err == nil
	for _, signal := range sandboxexec.SessionSignals {
		t.Run(signal, func(t *testing.T) {
			dir := t.TempDir()
			pids := filepath.Join(dir, "pids")
			cmd := sessionRegisteredCommand(t, filepath.Join(dir, "exe-s1"), `sh -c 'echo $$ > "$PIDS"; exec sleep 60'; echo survived`)
			cmd.Env = append(cmd.Env, "PIDS="+pids)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			child := waitForPIDs(t, pids, 1)[0]
			killLater(t, child)
			signalRegistry(t, dir, signal, "exe-s1")
			waited := make(chan struct{})
			go func() { _ = cmd.Wait(); close(waited) }()
			select {
			case <-waited:
			case <-time.After(10 * time.Second):
				t.Fatalf("10s after %s the command's group still holds its output", signal)
			}
			waitGone(t, signal, child)
			n := slices.Index(linuxSignals[:], signal)
			code := 128 + n
			if signal == "SIGQUIT" {
				code, n = 0, 0
			}
			if ranOn := strings.Contains(cmd.Stdout.(*bytes.Buffer).String(), "survived"); ranOn != (code == 0) {
				t.Fatalf("after %s the command ran on: %v", signal, ranOn)
			}
			want := fmt.Sprintf("exited exe-s1 %d ", code)
			got := probeRegistry(t, dir, "exe-s1")
			fields := strings.Fields(got)
			if !strings.HasPrefix(got, want) {
				t.Fatalf("probe = %q, want %q…", got, want)
			}
			if helper && (len(fields) != 5 || fields[4] != fmt.Sprint(n)) {
				t.Fatalf("probe = %q, want the helper to log signal %d", got, n)
			}
			if !helper && len(fields) != 4 {
				t.Fatalf("probe = %q, want the shell's line, which names no signal", got)
			}
		})
	}
}

// A signal, and a stop's SIGTERM, reach every process of the command's group
// at one moment. This command's child is replaced by a child of its own again
// and again, so a sender that lists the group's processes and then signals
// the list names some that have ended and misses the one that has not: the
// chain ran on and held the command's output open. The chain runs under sh,
// and bash forks nothing once it has started: bash blocks SIGTERM while it
// forks, so a child it forks just then misses even a kill of the whole group.
func TestASignalReachesAChildForkedAsItIsSent(t *testing.T) {
	onBothPaths(t, testASignalReachesAChildForkedAsItIsSent)
}
func testASignalReachesAChildForkedAsItIsSent(t *testing.T) {
	needProc(t)
	for name, send := range map[string]func(t *testing.T, dir, id string){
		"signal": func(t *testing.T, dir, id string) { signalRegistry(t, dir, "SIGTERM", id) },
		"stop":   func(t *testing.T, dir, id string) { stopRegistry(t, dir, 1, id) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			cmd := sessionRegisteredCommand(t, filepath.Join(dir, "exe-s3"), `sh "$HOME/next"; echo started >"$HOME/started"; exec sleep 60`)
			home := strings.TrimPrefix(cmd.Env[0], "HOME=")
			if err := os.WriteFile(filepath.Join(home, "next"), []byte(`sh "$0" &`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			group, err := strconv.Atoi(strings.Fields(waitForContent(t, filepath.Join(dir, "exe-s3.run")))[0])
			if err != nil {
				t.Fatal(err)
			}
			// The registered command leads its group, so this ends the chain
			// where the signal did not.
			t.Cleanup(func() { _ = syscall.Kill(-group, syscall.SIGKILL) })
			waitForContent(t, filepath.Join(home, "started"))
			send(t, dir, "exe-s3")
			waited := make(chan error, 1)
			go func() { waited <- cmd.Wait() }()
			select {
			case err := <-waited:
				if code := commandExitCode(t, err); code != 143 {
					t.Fatalf("exit %d, want 143", code)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("a process of the command's group outlived the signal and holds its output")
			}
		})
	}
}

// Only a session asks the helper for its signal field (contract v2), so a
// stream's exit line stays as bex-api read it before, and a pod whose helper
// predates v2 runs the session's command under the shell. A command that
// exits 143 by itself logs no signal.
func TestOnlyASessionsHelperLogsTheSignal(t *testing.T) {
	needProc(t)
	for _, tc := range []struct {
		name, contracts string
		argv            func(command, registry string) []string
		command         string
		want            string
	}{
		{"session", "", sessionArgv, `kill -TERM $$`, "143 15"},
		{"session exiting 143", "", sessionArgv, `exit 143`, "143 0"},
		{"stream", "", execArgv, `kill -TERM $$`, "143"},
		{"session under a helper before v2", "v1", sessionArgv, `kill -TERM $$`, "143"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useExecHelper(t, sandboxtest.Helper(t, tc.contracts))
			dir := t.TempDir()
			cmd, _, _ := wrappedCommand(t, tc.argv(tc.command, filepath.Join(dir, "exe-s2")))
			if code := commandExitCode(t, cmd.Run()); code != 143 {
				t.Fatalf("exit %d, want 143", code)
			}
			fields := strings.Fields(probeRegistry(t, dir, "exe-s2"))
			if len(fields) < 4 || strings.Join(append(fields[2:3], fields[4:]...), " ") != tc.want {
				t.Fatalf("probe = %q, want exited exe-s2 with %q", fields, tc.want)
			}
		})
	}
}

// The shell creates a command's registry entry empty and then fills it. A
// signal that looks in between waits for the entry, as it does before there
// is one, and reaches the command.
func TestASignalWaitsForAnEntryStillBeingWritten(t *testing.T) {
	needProc(t)
	useExecHelper(t, filepath.Join(t.TempDir(), "bex-exec"))
	registered, dir := t.TempDir(), t.TempDir()
	cmd := sessionRegisteredCommand(t, filepath.Join(registered, "exe-s2"), `sleep 300`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	entry := waitForContent(t, filepath.Join(registered, "exe-s2.run"))
	killLater(t, strings.Fields(entry)[0])
	run := filepath.Join(dir, "exe-s2.run")
	if err := os.WriteFile(run, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wrote := make(chan error, 1)
	go func() {
		time.Sleep(300 * time.Millisecond)
		wrote <- os.WriteFile(run, []byte(entry), 0o600)
	}()
	signalRegistry(t, dir, "SIGTERM", "exe-s2")
	if err := <-wrote; err != nil {
		t.Fatal(err)
	}
	waitGone(t, "after the signal", strings.Fields(entry)[0])
	if code := commandExitCode(t, cmd.Wait()); code != 143 {
		t.Fatalf("the command exited %d, want 143: the signal ended it", code)
	}
}
