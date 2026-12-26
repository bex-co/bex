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

package sshgateway

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandboxdir"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
)

// A shell in a /v1/sandboxes sandbox (w8-routine/m991, ADR104 § SSH into a
// sandbox): `ssh <sandbox-id>@ssh.bex.co`, as Render's changelog of
// 2026-12-23 has it, and the sandbox drawer's Shell. The gateway cannot
// route a sandbox id or resume a sandbox, so SandboxResolver asks bex-api,
// as the caller, through agentsession's internal verbs, and holds an open
// shell's sandbox active the same way. Both transports share it.

// SandboxShellKeyActions are what a bex API key's sandbox shell is held to,
// at its start and on every revalidation: Sandbox execution, as `sandboxes
// exec` (a shell runs commands, and nothing else).
var SandboxShellKeyActions = []core.KeyAction{core.KeySandboxesExec}

// ActivityHeartbeat is how often something open in a sandbox, an exec
// stream in bex-api or a shell here, touches its activity: a third of the
// shortest idle timeout Render takes (60 s), so a sweep never finds an open
// one's last touch a whole window old. ActivityTouchTimeout bounds one
// touch, the closing one included. LongResumeWait is the longest a resume
// is waited for: a REST exec's in bex-api, and a held sbx- login's here.
const (
	ActivityHeartbeat    = 20 * time.Second
	ActivityTouchTimeout = 10 * time.Second
	LongResumeWait       = 10 * time.Minute
)

// HoldActive runs touch every interval until the returned stop runs, and
// once more then, so an idle window runs from the end of what was open.
// Each touch runs on ctx detached from its cancellation, so the closing one
// lands after a client hung up, and bounded by ActivityTouchTimeout, so a
// stalled store never pins the caller. Nothing outlives stop: a process
// that stops calling leaves the sandbox to idle one window after the last
// touch.
func HoldActive(ctx context.Context, interval time.Duration, touch func(context.Context)) (stop func()) {
	base := context.WithoutCancel(ctx)
	once := func() {
		ctx, cancel := context.WithTimeout(base, ActivityTouchTimeout)
		defer cancel()
		touch(ctx)
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				once()
			}
		}
	})
	return sync.OnceFunc(func() {
		close(done)
		wg.Wait()
		once()
	})
}

// SandboxUsername reports whether an SSH username names a sandbox: an sbx-
// id, bare or suffixed (sbx-<xid>-0). CompositeResolver routes those to the
// sandbox resolver, which takes only the bare id, as Render does.
func SandboxUsername(username string) bool {
	kind, ok := ids.KindOf(idPrefix(username))
	return ok && kind == ids.Sandbox
}

// SandboxCaller is who a sandbox shell acts as, and the proof bex-api checks
// (agentsession.SandboxSSHCaller): a native SSH key's fingerprint, or the web
// shell ticket bex-api signed, which itself binds the sandbox's workspace.
// WorkspaceID, once a connection knows it, spares bex-api routing the id
// through every workspace of the caller again on each check.
type SandboxCaller struct {
	agentsession.SandboxSSHCaller
	WorkspaceID string
}

type sandboxCallerKey struct{}

type sandboxWakeKey struct{}

// WithSandboxCaller carries the caller a sandbox resolution and hold act as,
// with the client's address ctx's origin names. A transport sets it on every
// resolution it runs; one without it is refused.
func WithSandboxCaller(ctx context.Context, c SandboxCaller) context.Context {
	if origin, ok := core.RequestOriginFrom(ctx); ok && c.SourceIP == "" {
		c.SourceIP = origin.SourceIP
	}
	return context.WithValue(ctx, sandboxCallerKey{}, c)
}

// WithSandboxWake marks a resolution that may resume a suspended sandbox: a
// login, or a shell's start. A revalidation never carries it, so it refuses
// a sandbox someone suspended under the shell rather than resuming it. An
// agent session's resolver asks only then whether the sandbox is closing.
func WithSandboxWake(ctx context.Context) context.Context {
	return context.WithValue(ctx, sandboxWakeKey{}, true)
}

// MayWakeSandbox reports whether ctx is WithSandboxWake's.
func MayWakeSandbox(ctx context.Context) bool {
	wake, _ := ctx.Value(sandboxWakeKey{}).(bool)
	return wake
}

// SandboxSSHAsker is bex-api's two verbs: *agentsession.SandboxSSHClient.
type SandboxSSHAsker interface {
	Resolve(ctx context.Context, req agentsession.SandboxSSHRequest) (agentsession.SandboxSSHResponse, error)
	Hold(ctx context.Context, req agentsession.SandboxSSHHoldRequest) (agentsession.SandboxSSHHoldResponse, error)
}

// SandboxHolder holds an open shell's sandbox active until the returned stop
// runs: *SandboxResolver, which both transports share.
type SandboxHolder interface {
	Hold(ctx context.Context, target apps.SSHInstanceTarget) (stop func())
}

// SandboxResolver is the TargetResolver of sbx- usernames and sandbox
// tickets. A nil Asker (no BEX_SANDBOX_EXEC_SECRET) refuses every one as
// unavailable.
type SandboxResolver struct {
	Asker SandboxSSHAsker
}

// The reasons a SandboxRefusal carries.
const (
	SandboxRefusalForbidden   = "forbidden"
	SandboxRefusalNotFound    = "not_found"
	SandboxRefusalNotAnID     = "not_an_id"
	SandboxRefusalRefused     = "refused"
	SandboxRefusalUnavailable = "unavailable"
)

// SandboxRefusal is bex-api's answer that a sandbox shell cannot open, or
// the resolver's own for a username that is not a bare sandbox id. Message
// is the sentence the client is told, with no closing period. It unwraps to
// the class the transports classify by: core.ErrForbidden, ErrNotFound,
// ErrConflict or ErrUnavailable. Each is an authoritative answer.
type SandboxRefusal struct {
	Reason  string
	Message string
	class   error
}

func (r *SandboxRefusal) Error() string { return r.Message }
func (r *SandboxRefusal) Unwrap() error { return r.class }

// SandboxResuming is a woken sandbox that did not run within the login's
// wait: the transport holds the shell and asks again.
type SandboxResuming struct{ WorkspaceID string }

func (r *SandboxResuming) Error() string { return "the sandbox is resuming" }

// errSandboxUnavailable is the refusal when no verb is wired, or bex-api has
// no sandboxes.
var errSandboxUnavailable = &SandboxRefusal{Reason: SandboxRefusalUnavailable,
	Message: "SSH into sandboxes is unavailable right now", class: core.ErrUnavailable}

// ResolveSSHSession asks bex-api for username's sandbox as the caller ctx
// carries (WithSandboxCaller), waking it when ctx says so (WithSandboxWake).
// The target is the sandbox's pod, `<id>-0` in `<workspace>-sandbox`,
// container `sandbox`, marked HostedSandbox. An error that is neither a
// *SandboxRefusal nor a login requirement nor *SandboxResuming means bex-api
// gave no answer.
func (r *SandboxResolver) ResolveSSHSession(ctx context.Context, username string) (apps.SSHInstanceTarget, error) {
	if !ids.Is(ids.Sandbox, username) {
		// The pod's name (sbx-…-0) is pointed at its sandbox's id. A head
		// that is no id itself (its xid does not decode) names no sandbox,
		// so it reads as an unknown id does, never as advice to type it.
		if id := idPrefix(username); ids.Is(ids.Sandbox, id) {
			return apps.SSHInstanceTarget{}, &SandboxRefusal{Reason: SandboxRefusalNotAnID, class: core.ErrNotFound,
				Message: fmt.Sprintf("%s is not a sandbox ID; use the sandbox's ID, %s, as the SSH username", BannerText(username), id)}
		}
		return apps.SSHInstanceTarget{}, &SandboxRefusal{Reason: SandboxRefusalNotFound, class: core.ErrNotFound,
			Message: "sandbox " + BannerText(username) + " not found"}
	}
	if r == nil || r.Asker == nil {
		return apps.SSHInstanceTarget{}, errSandboxUnavailable
	}
	caller, ok := ctx.Value(sandboxCallerKey{}).(SandboxCaller)
	if !ok {
		return apps.SSHInstanceTarget{}, fmt.Errorf("%w: a sandbox shell names no caller", core.ErrForbidden)
	}
	out, err := r.Asker.Resolve(ctx, agentsession.SandboxSSHRequest{
		SandboxID: username, WorkspaceID: caller.WorkspaceID, Wake: MayWakeSandbox(ctx), SandboxSSHCaller: caller.SandboxSSHCaller,
	})
	if err != nil {
		return apps.SSHInstanceTarget{}, fmt.Errorf("sandbox resolve got no answer: %w", err)
	}
	switch out.Refusal {
	case "":
	case agentsession.SandboxSSHLogin:
		return apps.SSHInstanceTarget{}, out.LoginRefusal().Err(out.WorkspaceID)
	case agentsession.SandboxSSHForbidden:
		return apps.SSHInstanceTarget{}, &SandboxRefusal{Reason: SandboxRefusalForbidden, class: core.ErrForbidden,
			Message: "you don't have permission to open a shell in sandbox " + username}
	case agentsession.SandboxSSHNotFound:
		return apps.SSHInstanceTarget{}, &SandboxRefusal{Reason: SandboxRefusalNotFound, class: core.ErrNotFound,
			Message: "sandbox " + username + " not found"}
	case agentsession.SandboxSSHUnavailable:
		return apps.SSHInstanceTarget{}, errSandboxUnavailable
	default:
		return apps.SSHInstanceTarget{}, &SandboxRefusal{Reason: SandboxRefusalRefused, class: core.ErrConflict,
			Message: BannerText(out.Message)}
	}
	if out.Resuming {
		return apps.SSHInstanceTarget{}, &SandboxResuming{WorkspaceID: out.WorkspaceID}
	}
	return apps.SSHInstanceTarget{
		ID: username, ServiceID: username, OwnerID: out.WorkspaceID,
		Namespace: out.Namespace, PodName: out.PodName, Container: sandboxexec.SandboxContainer,
		HostedSandbox: true, SessionBound: out.AgentSession,
	}, nil
}

// Hold keeps target's sandbox active while a shell on it is open: a touch
// every ActivityHeartbeat through bex-api's hold verb, as the caller ctx
// carries, and one more when the returned stop runs, on a context the
// connection's end does not cancel, so the idle window runs from the end of
// the shell. A failed touch is logged and never ends the shell; a gateway
// that stops (or crashes) stops touching, and the sandbox idles one window
// after the last touch. An agent session's sandbox, which never idles, is
// not held.
func (r *SandboxResolver) Hold(ctx context.Context, target apps.SSHInstanceTarget) (stop func()) {
	caller, ok := ctx.Value(sandboxCallerKey{}).(SandboxCaller)
	if r == nil || r.Asker == nil || !ok || !target.HostedSandbox || target.SessionBound {
		return func() {}
	}
	return holdSandbox(ctx, r.Asker, ActivityHeartbeat, agentsession.SandboxSSHHoldRequest{
		SandboxID: target.ID, WorkspaceID: target.OwnerID, SubstrateID: sandboxexec.SubstrateIDOfPod(target.PodName),
		SandboxSSHCaller: caller.SandboxSSHCaller,
	})
}

// holdSandbox is Hold at interval: each touch asks bex-api's hold verb, and
// a failed one is logged and never ends the shell.
func holdSandbox(ctx context.Context, asker SandboxSSHAsker, interval time.Duration, req agentsession.SandboxSSHHoldRequest) func() {
	return HoldActive(ctx, interval, func(ctx context.Context) {
		out, err := asker.Hold(ctx, req)
		switch {
		case err != nil:
			log.Printf("ssh gateway: holding sandbox %s active got no answer: %s", req.SandboxID, BoundedError(err))
		case out.Refusal != "":
			log.Printf("ssh gateway: holding sandbox %s active was refused: %s", req.SandboxID, out.Refusal)
		}
	})
}

// IsSandboxResuming reports whether err is a woken sandbox still resuming,
// and the workspace it is in.
func IsSandboxResuming(err error) (string, bool) {
	var resuming *SandboxResuming
	if !errors.As(err, &resuming) {
		return "", false
	}
	return resuming.WorkspaceID, true
}

// maxBannerText bounds a sentence from bex-api in a banner, in characters.
const maxBannerText = 300

// BannerText is msg as one bounded line of printable text, without its
// closing period: how a message from bex-api reaches an SSH banner.
func BannerText(msg string) string {
	msg = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, msg)
	if runes := []rune(msg); len(runes) > maxBannerText {
		msg = string(runes[:maxBannerText]) + "…"
	}
	return strings.TrimRight(strings.TrimSpace(msg), ".")
}

// maxLoggedErrorLength bounds a dependency error in one log line, in bytes.
const maxLoggedErrorLength = 200

// BoundedError is err's text cut to maxLoggedErrorLength bytes, for a log
// line that must not carry a dependency's whole answer.
func BoundedError(err error) string {
	msg := err.Error()
	if len(msg) > maxLoggedErrorLength {
		msg = msg[:maxLoggedErrorLength] + "…"
	}
	return msg
}

// hostedSandboxScript starts a sandbox shell's request in the directory
// `sandboxes exec` commands start in: $2 when it names one (an agent
// session's sandbox, /workspace), else the sandbox's starting directory
// (sandboxdir: /root on the default image, a custom image's WORKDIR), else
// /. It runs bash where the image has it and /bin/sh otherwise, as the exec
// wrapper does: `<shell> -c <command>` for exec ($1 exec, $3 the command,
// sshd's form and the exec's), a login shell (`-l`) on a terminal ($1
// login), and a plain one reading stdin without one.
const hostedSandboxScript = sandboxdir.DockerWait + sandboxdir.Resolve + `if [ -n "$2" ]; then start=$2; else start_dir "` + sandboxdir.Record + `"; fi
cd -- "${start:-/}" 2>/dev/null || cd /
` + sandboxdir.PickShell + `case $1 in
exec) exec "$shell" -c "$3" ;;
login) exec "$shell" -l ;;
esac
exec "$shell"`

// ShellMode is what a shell session's request runs: a client's command
// (ShellExec), a shell on a terminal (ShellLogin), or one reading its
// commands from stdin without one (ShellPlain).
type ShellMode string

const (
	ShellExec  ShellMode = "exec"
	ShellLogin ShellMode = "login"
	ShellPlain ShellMode = "shell"
)

// HostedSandboxCommand is the argv that runs a sandbox shell's request on
// target in mode; command is ShellExec's.
func HostedSandboxCommand(target apps.SSHInstanceTarget, mode ShellMode, command ...string) []string {
	workdir := ""
	if target.SessionBound {
		workdir = sandboxdir.SessionWorkdir
	}
	return append([]string{"/bin/sh", "-c", hostedSandboxScript, "bex-shell", string(mode), workdir}, command...)
}
