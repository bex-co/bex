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

package main_test

// A bex-native command whose standard output cannot be written says so and
// exits 1, as the imported Render commands do (w8-routine/624). /dev/full, a
// file on a disk with no space left, is Linux's; a pipe nobody reads is
// everywhere.

import (
	"bytes"
	"io/fs"
	"maps"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
)

// fullDiskError is what the operating system says of a write to /dev/full.
const fullDiskError = "write /dev/stdout: no space left on device"

// unwritableRoutes answers the commands below. The workspace has no skills,
// which a line of text says rather than a table.
func unwritableRoutes() map[string]string {
	routes := s3MintRoutes()
	maps.Copy(routes, map[string]string{
		"/v1/agent-sessions":                    `[` + sessionAnswer("working") + `]`,
		"/v1/agent-sessions/" + contractSession: sessionAnswer("failed"),
		"/v1/agent-skills":                      `{"skills":[]}`,
		"/v1/agent-secrets":                     `{"secrets":[{"name":"NPM_TOKEN","scope":"workspace"}]}`,
		"/v1/agent-automations":                 `{"automations":[{"id":"aga-1","name":"triage","enabled":true}]}`,
	})
	return routes
}

// runUnwritable runs bex with stdout as its standard output, and returns how
// it ended, what it said on standard error and its home directory.
func runUnwritable(t *testing.T, stdout *os.File, args ...string) (state *os.ProcessState, stderr, home string) {
	t.Helper()
	api := httptest.NewServer((&telemetryStub{routes: unwritableRoutes()}).handler())
	t.Cleanup(api.Close)
	var lookups atomic.Int32
	home = t.TempDir()
	command := exec.Command(buildBex(), args...)
	command.Env = s3QuietEnv(t, home, api.URL, newFakeS3Endpoint(t).srv.URL, "BEX_UPDATE_API_URL="+releasesServer(t, &lookups).URL)
	var errOut bytes.Buffer
	command.Stdout, command.Stderr = stdout, &errOut
	_ = command.Run()
	if command.ProcessState == nil {
		t.Fatalf("bex %v did not run", args)
	}
	return command.ProcessState, errOut.String(), home
}

func fullDisk(t *testing.T) *os.File {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has /dev/full")
	}
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = full.Close() })
	return full
}

// unreadPipe is a pipe whose reader has gone, as `| head -1` leaves it.
func unreadPipe(t *testing.T) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestBexNativeCommandsReportAFullDisk(t *testing.T) {
	t.Parallel()
	full := fullDisk(t)
	const reported = "Error: " + fullDiskError + "\n"
	for _, tc := range []struct {
		args string
		code int
		want string
	}{
		{"s3 ls", 1, reported},
		{"s3 ls -o json", 1, reported},
		{"s3 env", 1, reported},
		{"agent list", 1, reported},
		{"agent skills list", 1, reported},
		{"agent secrets list", 1, reported},
		{"agent automations list", 1, reported},
		{"upgrade --check", 1, reported},
		// a command that failed keeps its own error and exit code
		{"agent wait " + contractSession, 3, "failed: STRUCTURED_OUTPUT_MISSING: no result\n"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			t.Parallel()
			state, stderr, _ := runUnwritable(t, full, strings.Fields(tc.args)...)
			if state.ExitCode() != tc.code || !strings.Contains(stderr, tc.want) {
				t.Errorf("exit %d, want %d\nstderr %q, want it to hold %q", state.ExitCode(), tc.code, stderr, tc.want)
			}
		})
	}
}

// A new key's secret is shown once, so a print that fails has lost it: the
// error names the key and how to recover, for every format and for a reader
// that went away too, and the secret is in no other place.
func TestBexS3KeysCreateSaysHowToRecoverASecretItCouldNotPrint(t *testing.T) {
	t.Parallel()
	for _, output := range []struct {
		name, cause string
		open        func(*testing.T) *os.File
	}{
		{"full disk", fullDiskError, fullDisk},
		{"closed pipe", "write /dev/stdout: broken pipe", unreadPipe},
	} {
		for _, format := range []string{"text", "json", "yaml"} {
			t.Run(output.name+" "+format, func(t *testing.T) {
				t.Parallel()
				state, stderr, home := runUnwritable(t, output.open(t), "s3", "keys", "create", "--name", "ci", "-o", format)
				if state.ExitCode() != 1 {
					t.Errorf("ended with %v, want exit 1", state)
				}
				for _, want := range []string{
					"Error: S3 access key " + s3KeyID + " was created in workspace " + s3Workspace,
					output.cause,
					"`bex s3 keys revoke " + s3KeyID + "`, then create another",
				} {
					if !strings.Contains(stderr, want) {
						t.Errorf("stderr lacks %q:\n%s", want, stderr)
					}
				}
				if strings.Contains(stderr, s3Secret) {
					t.Errorf("stderr holds the secret:\n%s", stderr)
				}
				err := filepath.WalkDir(home, func(path string, entry fs.DirEntry, err error) error {
					if err != nil || entry.IsDir() {
						return err
					}
					data, err := os.ReadFile(path)
					if bytes.Contains(data, []byte(s3Secret)) {
						t.Errorf("%s holds the secret", path)
					}
					return err
				})
				if err != nil {
					t.Error(err)
				}
			})
		}
	}
}

// `bex s3 ls | head -1` stays quiet: the reader has what it wanted.
func TestBexS3ListingIsQuietWhenItsReaderLeaves(t *testing.T) {
	t.Parallel()
	state, stderr, _ := runUnwritable(t, unreadPipe(t), "s3", "ls")
	if status, ok := state.Sys().(syscall.WaitStatus); !ok || !status.Signaled() || status.Signal() != syscall.SIGPIPE {
		t.Errorf("ended with %v, want SIGPIPE as for any program in a pipeline", state)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want nothing", stderr)
	}
}
