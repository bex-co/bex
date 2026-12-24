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
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// `ssh <sandbox-id>@ssh.bex.co` (w8-routine/m991, ADR104 § SSH into a
// sandbox), as Render's changelog of 2026-12-23 has it: "connect using any
// standard SSH client with your sandbox's ID as the SSH username". The login
// is the key's owner's, through the gate `sandboxes exec` runs, which bex-api
// answers (sshgateway.SandboxResolver). A login resumes a suspended sandbox;
// one that still resumes when the handshake must end is held, and the
// connection waits for it before it serves a channel. The connection is a
// service connection's single session, with no file channel and no forward:
// Render shows neither for a sandbox. It holds its sandbox active, as an
// exec stream does, and ends when the sandbox no longer runs.

// sandboxCaller carries the key's owner and fingerprint, the proof bex-api
// re-reads before it acts as them, on every sandbox resolution and hold, and
// the sandbox's workspace once the connection knows it.
func sandboxCaller(ctx context.Context, subject, fingerprint, workspace string) context.Context {
	return sshgateway.WithSandboxCaller(ctx, sshgateway.SandboxCaller{WorkspaceID: workspace,
		SandboxSSHCaller: agentsession.SandboxSSHCaller{Subject: subject, Fingerprint: fingerprint}})
}

// sandboxRefusal is how the client is told that bex-api refused its sandbox
// (or that its username is not a bare sandbox id): the sandbox is not found
// (another workspace's id reads the same), it ended, it could not resume,
// the caller may not open a shell in it, or SSH into sandboxes is
// unavailable. ok is false for every other error.
func sandboxRefusal(err error) (r refusal, ok bool) {
	var refused *sshgateway.SandboxRefusal
	if !errors.As(err, &refused) {
		return refusal{}, false
	}
	return refusal{banner: "bex: " + refused.Message + ".\n", reason: refused.Message, metric: "rejected_sandbox"}, true
}

// serveSandbox serves an sbx- connection. A held login (waking) first waits,
// within sandboxWakeTimeout, for its sandbox to run; a wait that ends without
// it refuses the channels opened meanwhile with the reason. Then the
// connection is serveService's, with no forward, bounded by the session cap
// (BEX_SSH_SESSION_TIMEOUT, as a sandbox exec is), and its sandbox is held
// active until it ends. A connection that opens no session channel within
// clientCloseGrace ends, so an `ssh -N` holds no sandbox awake. Each channel
// and revalidation tick re-runs the gate without the wake, so a sandbox
// someone suspended under the shell ends it.
func (s *Server) serveSandbox(sessionCtx context.Context, channels <-chan ssh.NewChannel, subject, fingerprint, connUser string, sticky *connectionTarget, waking bool) (string, error) {
	caller := sandboxCaller(sessionCtx, subject, fingerprint, sticky.Get().OwnerID)
	if waking {
		waitCtx, cancel := context.WithTimeout(caller, s.sandboxWakeTimeout())
		target, err := s.awaitResume(waitCtx, connUser)
		cancel()
		if err != nil {
			s.Metrics.SessionWake("sandbox_failed")
			endWithoutSandbox(sessionCtx, channels, s.sandboxWaitReason(connUser, err))
			return "failed", nil
		}
		s.Metrics.SessionWake("sandbox_opened")
		sticky.Set(target)
	}
	if s.Sandboxes != nil {
		stop := s.Sandboxes.Hold(caller, sticky.Get())
		defer stop()
	}
	firstChannel, cancel := context.WithTimeout(sessionCtx, clientCloseGrace)
	defer cancel()
	return s.serveService(sessionCtx, firstChannel, channels, subject, fingerprint, connUser, sticky, false)
}

// awaitResume asks for connUser's sandbox again, woken, every
// wakePollInterval while it resumes, as the caller ctx carries, and returns
// its target once it runs. A refusal or ctx's end ends the wait, and so do
// maxUnansweredRevalidations questions in a row without an answer.
func (s *Server) awaitResume(ctx context.Context, connUser string) (apps.SSHInstanceTarget, error) {
	ctx = sshgateway.WithSandboxWake(ctx)
	unanswered := 0
	for {
		target, err := s.Apps.ResolveSSHSession(ctx, connUser)
		_, resuming := sshgateway.IsSandboxResuming(err)
		_, login := core.LoginRefusalOf(err)
		_, told := sandboxRefusal(err)
		switch {
		case err == nil:
			return target, nil
		case resuming:
			unanswered = 0
		case login || told || errors.Is(err, core.ErrForbidden):
			return apps.SSHInstanceTarget{}, err
		default:
			if unanswered++; unanswered >= maxUnansweredRevalidations {
				return apps.SSHInstanceTarget{}, err
			}
		}
		timer := time.NewTimer(s.wakePollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return apps.SSHInstanceTarget{}, ctx.Err()
		case <-timer.C:
		}
	}
}

// sandboxWakeTimeout bounds a held sbx- login's wait: WakeTimeout, at most
// the 10 minutes a REST exec waits for a resume (sandbox.LongResumeWait).
func (s *Server) sandboxWakeTimeout() time.Duration {
	return min(s.WakeTimeout, 10*time.Minute)
}

// sandboxWaitReason is why a held login's wait ended without its sandbox.
func (s *Server) sandboxWaitReason(connUser string, err error) string {
	if r, ok := sandboxRefusal(err); ok {
		return r.reason
	}
	if r, ok := loginRefusal(err); ok {
		return r.reason
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("sandbox %s did not resume within %s. Connect again to try again", connUser, s.sandboxWakeTimeout())
	}
	return reauthorizeFailed
}
