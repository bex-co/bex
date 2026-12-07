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

package nativessh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

type ptyRequest struct {
	Term         string
	Columns      uint32
	Rows         uint32
	WidthPixels  uint32
	HeightPixels uint32
	Modes        string
}

type windowChangeRequest struct {
	Columns      uint32
	Rows         uint32
	WidthPixels  uint32
	HeightPixels uint32
}

type execRequest struct {
	Command string
}

type subsystemRequest struct {
	Name string
}

// sftpServerPath is the OpenSSH SFTP server binary in the agent-session sandbox
// image (Debian `openssh-sftp-server`, ADR054 D4). It is exec'd only for a
// `sftp` subsystem on a sandbox target, so Zed can upload its remote-server
// binary when the sandbox's closed egress blocks a direct download.
const sftpServerPath = "/usr/lib/openssh/sftp-server"

// sftpServerCommand starts the SFTP server in $HOME. OpenSSH's sshd runs a
// subsystem in the user's login directory, so a client's RELATIVE upload path
// resolves under $HOME — Zed sends `.zed_server/…` and creates `~/.zed_server`.
// `sh -c` (not `-lc`) so no profile/MOTD output corrupts the SFTP protocol
// stream. Fixed string, never caller input — the sole variability is the
// runtime $HOME the shell expands.
const sftpServerCommand = `cd "${HOME:-/home/bex}" && exec ` + sftpServerPath

// agentSandboxShellScript and agentSandboxExecScript start an agent-session
// sandbox's interactive shell and exec in /workspace (the session checkout,
// matching Devin, ADR047) even when the Pod's main container workingDir is
// forced to / (w3-routine/m833). Falling back via `|| :` keeps SSH working if
// /workspace is ever removed.
const (
	agentSandboxShellScript = `cd /workspace 2>/dev/null || :; exec /bin/sh`
	agentSandboxExecScript  = `cd /workspace 2>/dev/null || :; exec /bin/sh -lc "$1"`
)

// serveSession serves one session channel against target. A channel held
// for a waking session (pending non-nil, w10/m597) runs its command against
// the target pending resolves once the sandbox is up; a wait that ended
// without one is told on stderr with exit status 1.
func serveSession(ctx context.Context, channel ssh.Channel, requests <-chan *ssh.Request, executor sshgateway.Executor, target apps.SSHInstanceTarget, pending pendingTarget) error {
	defer channel.Close()
	var tty bool
	var initial *remotecommand.TerminalSize
	// run starts command once its request is accepted, so a held channel's
	// progress reaches every client while it waits for its target.
	run := func(command []string, tty bool, initial *remotecommand.TerminalSize) error {
		if pending != nil {
			resolved, err := pending(ctx, channel.Stderr())
			var failure *wakeFailure
			if errors.As(err, &failure) {
				_, _ = io.WriteString(channel.Stderr(), "bex: "+failure.reason+".\n")
				_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{Status: 1}))
			}
			if err != nil {
				return err
			}
			target = resolved
		}
		return runExec(ctx, channel, requests, executor, target, command, tty, initial)
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case request, ok := <-requests:
			if !ok {
				return nil
			}
			switch request.Type {
			case "pty-req":
				if tty {
					_ = request.Reply(false, nil)
					continue
				}
				var payload ptyRequest
				if ssh.Unmarshal(request.Payload, &payload) != nil {
					_ = request.Reply(false, nil)
					continue
				}
				size, ok := terminalSize(payload.Columns, payload.Rows)
				if !ok {
					_ = request.Reply(false, nil)
					continue
				}
				tty = true
				initial = size
				_ = request.Reply(true, nil)
			case "shell":
				if len(request.Payload) != 0 {
					_ = request.Reply(false, nil)
					continue
				}
				_ = request.Reply(true, nil)
				mode := "shell"
				if tty {
					mode = "login"
				}
				command := userShellCommand(mode)
				if target.Sandbox {
					command = []string{"/bin/sh", "-c", agentSandboxShellScript}
				}
				return run(command, tty, initial)
			case "exec":
				var payload execRequest
				if err := ssh.Unmarshal(request.Payload, &payload); err != nil || strings.TrimSpace(payload.Command) == "" {
					_ = request.Reply(false, nil)
					continue
				}
				if isSCPProtocolCommand(payload.Command) {
					_ = request.Reply(false, nil)
					continue
				}
				_ = request.Reply(true, nil)
				command := userShellCommand("exec", payload.Command)
				if target.Sandbox {
					command = []string{"/bin/sh", "-c", agentSandboxExecScript, "sh", payload.Command}
				}
				return run(command, tty, initial)
			case "subsystem":
				// The ONLY honored subsystem, and only for an agent-session sandbox
				// target (ADR054 D4): the fixed sftp-server binary, so Zed can upload
				// its remote-server. App (srv-…) targets reject every subsystem exactly
				// as before, and SCP protocol stays rejected on the exec path above.
				var payload subsystemRequest
				if !target.Sandbox || ssh.Unmarshal(request.Payload, &payload) != nil || payload.Name != "sftp" {
					_ = request.Reply(false, nil)
					continue
				}
				_ = request.Reply(true, nil)
				return run([]string{"/bin/sh", "-c", sftpServerCommand}, false, nil)
			default:
				// env, agent/X11 forwarding, and every other extension are unsupported.
				// None reaches Kubernetes.
				_ = request.Reply(false, nil)
			}
		}
	}
}

// terminalSize maps a pty-req or window-change size onto the container's
// terminal. ok is false only for a dimension above Kubernetes' uint16 fields.
// A 0 dimension comes from a client with no terminal of its own (`ssh -tt`
// from a pipe or a CI runner sends 0×0), which OpenSSH's sshd accepts. Its
// size is nil, so the container's terminal keeps the runtime's 0×0 until a
// window-change names one (w4/768).
func terminalSize(columns, rows uint32) (size *remotecommand.TerminalSize, ok bool) {
	if columns > math.MaxUint16 || rows > math.MaxUint16 {
		return nil, false
	}
	if columns == 0 || rows == 0 {
		return nil, true
	}
	return &remotecommand.TerminalSize{Width: uint16(columns), Height: uint16(rows)}, true
}

// terminalInput is a terminal session's stdin, held open after the client's
// EOF until the exec ends. OpenSSH's sshd never passes that EOF to a program on
// a terminal: the pty stays open, so `ssh -tt srv-… 'echo ok' </dev/null`
// prints ok. A Kubernetes exec on a terminal instead loses the program's
// output once its stdin closes, so the command ran and exited but printed
// nothing (w4/768). A session without a terminal still passes EOF on, as
// sshd's pipes do.
type terminalInput struct {
	ctx context.Context
	r   io.Reader
}

func (t terminalInput) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	if !errors.Is(err, io.EOF) {
		return n, err
	}
	if n > 0 {
		return n, nil
	}
	<-t.ctx.Done()
	return 0, io.EOF
}

func runExec(ctx context.Context, channel ssh.Channel, requests <-chan *ssh.Request, executor sshgateway.Executor, target apps.SSHInstanceTarget, command []string, tty bool, initial *remotecommand.TerminalSize) error {
	execCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	sizes := sshgateway.NewSizeQueue(execCtx, initial)
	go func() {
		for request := range requests {
			if request.Type != "window-change" || !tty {
				_ = request.Reply(false, nil)
				continue
			}
			var payload windowChangeRequest
			if ssh.Unmarshal(request.Payload, &payload) != nil {
				_ = request.Reply(false, nil)
				continue
			}
			size, ok := terminalSize(payload.Columns, payload.Rows)
			if !ok {
				_ = request.Reply(false, nil)
				continue
			}
			if size != nil {
				sizes.Push(*size)
			}
			_ = request.Reply(true, nil)
		}
		cancel()
	}()

	stdin := io.Reader(channel)
	stderr := io.Writer(channel.Stderr())
	if tty {
		stdin = terminalInput{ctx: execCtx, r: channel}
		stderr = nil
	}
	code, err := executor.Execute(execCtx, target, command, tty, sizes, stdin, channel, stderr)
	execFailed := err != nil
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		_, _ = io.WriteString(channel.Stderr(), "unable to start /bin/sh in this image\n")
		if code == 0 {
			code = 126
		}
	}
	code = sshgateway.ClampExit(code)
	_, sendErr := channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{Status: uint32(code)}))
	if sendErr != nil {
		return fmt.Errorf("send exit status: %w", sendErr)
	}
	if execFailed {
		return errors.New("app shell unavailable")
	}
	return nil
}

// scpOptionArgs are scp's options that take an argument, attached
// (`-oBatchMode=yes`) or separate (`-o BatchMode=yes`), as getopt parses
// them. A `t` or `f` in that argument position names the option's value (a
// cipher, an ssh/sftp option, a port), not sink/source mode.
const scpOptionArgs = "cDFiJloPSX"

// isSCPProtocolCommand rejects the command shape emitted by the legacy SCP
// protocol (`scp -t` sink / `scp -f` source). Users still have an ordinary
// shell and can run a program named scp themselves; the gateway simply does
// not claim or accidentally provide file-transfer protocol support. The
// leading options parse the way getopt does: a mode flag is protocol
// wherever it stands among them (`scp -vt` is a verbose sink), while an
// option that takes an argument consumes its value attached or separate
// (including after clustered boolean flags like `scp -voBatchMode=yes`), so
// the attached and separate spellings of one invocation always agree.
func isSCPProtocolCommand(command string) bool {
	fields := strings.Fields(command)
	if len(fields) < 2 {
		return false
	}
	program := fields[0]
	if slash := strings.LastIndex(program, "/"); slash >= 0 {
		program = program[slash+1:]
	}
	if program != "scp" {
		return false
	}
	skipNext := false
	for _, field := range fields[1:] {
		if skipNext {
			skipNext = false
			continue
		}
		if field == "--" || field == "-" || !strings.HasPrefix(field, "-") {
			break
		}
		cluster := strings.TrimPrefix(field, "-")
		if strings.HasPrefix(cluster, "-") {
			continue
		}
		for i, r := range cluster {
			if strings.ContainsRune(scpOptionArgs, r) {
				if i+utf8.RuneLen(r) == len(cluster) {
					skipNext = true
				}
				break
			}
			if r == 't' || r == 'f' {
				return true
			}
		}
	}
	return false
}
