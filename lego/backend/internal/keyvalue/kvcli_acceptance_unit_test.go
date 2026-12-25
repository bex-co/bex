//go:build !windows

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

package keyvalue

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRenderKVCLIArgs(t *testing.T) {
	for _, target := range []string{"red-example", "display-name"} {
		for _, family := range []string{"-4", "-6"} {
			t.Run(target+family, func(t *testing.T) {
				want := []string{"kv-cli", "--output", "interactive", target, "--", family, "--raw", "SET", "key", "value"}
				got := renderKVCLIArgs(target, family, []string{"SET", "key", "value"})
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("arguments = %#v, want %#v", got, want)
				}
			})
		}
	}
}

func TestCappedTranscript(t *testing.T) {
	var transcript cappedTranscript
	input := make([]byte, maxKVCLITranscriptBytes+1)
	written, err := transcript.Write(input)
	if err != nil || written != len(input) {
		t.Fatalf("Write() = %d, %v; want %d, nil", written, err, len(input))
	}
	if transcript.buf.Len() != maxKVCLITranscriptBytes || !transcript.truncated {
		t.Fatalf("buffer length = %d, truncated = %t", transcript.buf.Len(), transcript.truncated)
	}
}

func TestRunPTYCommand(t *testing.T) {
	t.Run("captures terminal output and exit", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		transcript, err := runPTYCommand(ctx, "/bin/sh", []string{"-c", `printf 'PONG\r\n'`}, os.Environ())
		if err != nil {
			t.Fatalf("runPTYCommand: %v", err)
		}
		if !terminalHasLine(transcript.bytes, "PONG") {
			t.Fatalf("missing exact output line in %q", cleanTerminalText(transcript.bytes))
		}
	})

	t.Run("preserves a nonzero exit", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, err := runPTYCommand(ctx, "/bin/sh", []string{"-c", "exit 23"}, os.Environ())
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 23 {
			t.Fatalf("error = %v, want exit 23", err)
		}
	})

	t.Run("kills the bounded process group on cancellation", func(t *testing.T) {
		// A deadline started before exec can kill a slow-starting child before
		// it reports its PID. Both deadlines and cancellation use ctx.Done;
		// synchronize on child readiness before canceling that same path.
		pidPath := filepath.Join(t.TempDir(), "pid")
		if err := syscall.Mkfifo(pidPath, 0o600); err != nil {
			t.Fatal(err)
		}
		pidPipe, err := os.OpenFile(pidPath, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer pidPipe.Close()
		ctx, cancel := context.WithCancel(context.Background())
		commandDone := make(chan struct{})
		var runErr error
		go func() {
			_, runErr = runPTYCommand(ctx, "/bin/sh", []string{"-c", `trap '' TERM; echo $$ > "$1"; while :; do :; done`, "sh", pidPath}, os.Environ())
			close(commandDone)
		}()
		t.Cleanup(func() {
			cancel()
			<-commandDone
		})
		type pidResult struct {
			line string
			err  error
		}
		ready := make(chan pidResult, 1)
		go func() {
			line, err := bufio.NewReader(pidPipe).ReadString('\n')
			ready <- pidResult{line: line, err: err}
		}()
		var result pidResult
		select {
		case result = <-ready:
			if result.err != nil {
				t.Fatalf("read child pid: %v", result.err)
			}
		case <-commandDone:
			t.Fatalf("command exited before reporting readiness: %v", runErr)
		}
		pid, parseErr := strconv.Atoi(strings.TrimSpace(result.line))
		if parseErr != nil {
			t.Fatalf("parse child pid: %v", parseErr)
		}
		cancel()
		<-commandDone
		if !errors.Is(runErr, context.Canceled) {
			t.Fatalf("error = %v, want cancellation", runErr)
		}
		if killErr := syscall.Kill(pid, 0); !errors.Is(killErr, syscall.ESRCH) {
			t.Fatalf("canceled child still exists: %v", killErr)
		}
	})
}

func TestValidateKVCLIOutcome(t *testing.T) {
	t.Run("exact line succeeds", func(t *testing.T) {
		if err := validateKVCLIOutcome(ptyTranscript{bytes: []byte("\x1b[2JPONG\r\n")}, nil, "PONG", nil); err != nil {
			t.Fatalf("valid outcome: %v", err)
		}
	})

	for _, test := range []struct {
		name       string
		transcript ptyTranscript
		runErr     error
		want       string
	}{
		{name: "wrong result", transcript: ptyTranscript{bytes: []byte("WRONG\r\n")}, want: "result mismatch"},
		{name: "premature EOF", transcript: ptyTranscript{}, want: "no safe terminal output"},
		{name: "nonzero exit", transcript: ptyTranscript{bytes: []byte("safe failure\r\n")}, runErr: errors.New("exit status 23"), want: "process failed"},
		{name: "bounded transcript", transcript: ptyTranscript{truncated: true, bytes: []byte("PONG\r\n")}, want: "bounded"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := validateKVCLIOutcome(test.transcript, test.runErr, "PONG", nil)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestSanitizeKVCLIDiagnostic(t *testing.T) {
	const token = "secret-bearer-value"
	raw := []byte("\x1b[2JAuthorization: Bearer abc.def\r\n" +
		"redis-cli --sni red.example.test -u rediss://default:password@red.example.test:6379\r\n" +
		" REDISCLI_AUTH=cli-password valkey-cli --user red -h red.example.test --sni red.example.test -p 6379 --tls\r\n" +
		"RENDER_API_KEY=" + token + "\r\n")
	got := sanitizeKVCLIDiagnostic(raw, []string{token})
	for _, forbidden := range []string{"abc.def", "default:password", "cli-password", token, "\x1b"} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("diagnostic leaked %q: %q", forbidden, got)
		}
	}
	for _, want := range []string{"Bearer ***", "rediss://***@red.example.test:6379", "REDISCLI_AUTH=*** valkey-cli", "RENDER_API_KEY=***"} {
		if !strings.Contains(got, want) {
			t.Fatalf("diagnostic %q missing %q", got, want)
		}
	}
}

// renderKVCLIRun is how the pinned Render CLI's kv-cli runs a cliCommand
// (render-oss/cli pkg/tui/views/rediscli.go, loadDataRedisCLI): split on
// single spaces, the words before redis-cli/valkey-cli are the process's
// whole environment, the words after it its arguments, then the user's own
// arguments. A drift guard: w9/m521's command must survive exactly this.
func renderKVCLIRun(cliCommand string, extra ...string) (tool string, env, args []string) {
	past := false
	for _, part := range strings.Split(cliCommand, " ") {
		if part == "redis-cli" || part == "valkey-cli" {
			past, tool = true, part
			continue
		}
		if past {
			args = append(args, part)
		} else {
			env = append(env, part)
		}
	}
	return tool, env, append(args, extra...)
}

// TestCLICommandRunsAsTheRenderCLISplitsIt also holds every form of the command
// to lego/cli/testdata/connection-values-contract.json. `bex kv-cli` refuses a
// flag it does not know (lego/cli/internal/bridge/connection.go), and installed
// releases keep their own list, so a new flag breaks them.
func TestCLICommandRunsAsTheRenderCLISplitsIt(t *testing.T) {
	const password = "-pa_ss-word_0123456789abcdefghij" // base64url may start with "-"
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cli", "testdata", "connection-values-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		CLICommand []string `json:"cliCommand"`
	}
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		cli      keyValueCLI
		wantEnv  []string
		wantArgs []string
	}{{
		name:     "public regional (no --sni)",
		cli:      keyValueCLI{user: "red-a", password: password, host: "oregon-keyvalue.kv.bex.co", port: 6379, tls: true},
		wantEnv:  []string{"", "REDISCLI_AUTH=" + password},
		wantArgs: []string{"--user", "red-a", "-h", "oregon-keyvalue.kv.bex.co", "-p", "6379", "--tls", "-4", "--raw", "PING"},
	}, {
		name:     "public legacy SNI (default user)",
		cli:      keyValueCLI{user: "default", password: password, host: "red-a.kv.bex.co", port: 6379, tls: true, sni: true},
		wantEnv:  []string{"", "REDISCLI_AUTH=" + password},
		wantArgs: []string{"--user", "default", "-h", "red-a.kv.bex.co", "--sni", "red-a.kv.bex.co", "-p", "6379", "--tls", "-4", "--raw", "PING"},
	}, {
		name:     "private with internal authentication",
		cli:      keyValueCLI{user: "red-a", password: password, host: "red-a", port: 6379},
		wantEnv:  []string{"", "REDISCLI_AUTH=" + password},
		wantArgs: []string{"--user", "red-a", "-h", "red-a", "-p", "6379", "-4", "--raw", "PING"},
	}, {
		name:     "private, credential-free",
		cli:      keyValueCLI{host: "red-a", port: 6379, credentialFree: true},
		wantEnv:  []string{""},
		wantArgs: []string{"-h", "red-a", "-p", "6379", "-4", "--raw", "PING"},
	}} {
		t.Run(tc.name, func(t *testing.T) {
			if form := strings.Replace(tc.cli.command(), password, "PASSWORD", 1); !slices.Contains(contract.CLICommand, form) {
				t.Errorf("%q is not in the CLI's contract", form)
			}
			tool, env, args := renderKVCLIRun(tc.cli.command(), "-4", "--raw", "PING")
			if tool != "valkey-cli" || !reflect.DeepEqual(env, tc.wantEnv) || !reflect.DeepEqual(args, tc.wantArgs) {
				t.Fatalf("kv-cli runs %q with env %q and args %q; want valkey-cli, %q, %q", tool, env, args, tc.wantEnv, tc.wantArgs)
			}
			for _, arg := range args {
				if strings.Contains(arg, password) {
					t.Fatalf("the password reached argv, where ps shows it: %q", args)
				}
			}
		})
	}
}
