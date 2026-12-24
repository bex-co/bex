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
	"context"
	"fmt"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

// SSH into a sandbox (w8-routine/m991, ADR104 § SSH into a sandbox): `ssh
// <sandbox-id>@ssh.bex.co` and the sandbox drawer's Shell reach the pod
// through the SSH gateway, which asks bex-api for it here, as the caller,
// over agentsession's internal verbs.

// sshLoginResumeWait bounds how long a login's resolve waits for a woken
// sandbox to run. The gateway's whole handshake has BEX_SSH_HANDSHAKE_TIMEOUT
// (10 s), so the resolve answers resuming after 5 s and the gateway holds
// the login, asking again, until the sandbox runs. A variable so tests can
// shorten it.
var sshLoginResumeWait = 5 * time.Second

// ResolveSSH is the gate `sandboxes exec` runs (authorizeExecTarget), for an
// SSH login or a web shell as the caller in ctx: can_create and a fresh
// can_view_sensitive on the sandbox's workspace before any read, the agent
// session's can_view_sensitive (and a key's agents.manage) for a session's
// sandbox, and the ended sandbox's refusal. ownerID binds the sandbox to one
// workspace; empty routes it through the caller's member workspaces, so
// another workspace's id answers exactly as an unknown one does.
//
// With wake (a login, a shell's start) a suspended sandbox is resumed, as a
// command resumes it, and the activity it records restarts its idle window;
// one still resuming after sshLoginResumeWait answers Resuming. Without wake
// (a live shell's revalidation) nothing is resumed or touched, and a sandbox
// that does not run is refused: someone suspended it under the shell.
func (s *Service) ResolveSSH(ctx context.Context, ownerID, sandboxID string, wake bool) (agentsession.SandboxSSHTarget, error) {
	// A login's whole wait (for a sandbox just created to be listed, then
	// for it to run) shares one budget.
	started := s.Now()
	if wake {
		ctx = withResumeWait(ctx, sshLoginResumeWait)
	}
	ctx, ws, key, raw, err := s.execGate(ctx, ownerID, sandboxID, nil)
	switch {
	case err != nil:
	case wake:
		left := max(sshLoginResumeWait-s.Now().Sub(started), time.Millisecond)
		raw, err = s.ensureRunning(withResumeWait(ctx, left), key, ws, raw)
	case idleTracked(raw):
		if status := mapOpenSandboxStatus(raw.Status.State); status != StatusRunning {
			err = sandboxNotRunningError(canonicalID(raw), status)
		}
	}
	if wake && (hasCode(err, CodeSandboxResuming) || hasCode(err, CodeSandboxCreating)) {
		// Still resuming, or still being created: the gateway holds the
		// login and asks again.
		ws, _ := s.Tenant(ctx)
		return agentsession.SandboxSSHTarget{WorkspaceID: ws, Resuming: true}, nil
	}
	if err != nil {
		return agentsession.SandboxSSHTarget{}, err
	}
	return agentsession.SandboxSSHTarget{WorkspaceID: ws, SubstrateID: raw.ID, AgentSession: !idleTracked(raw)}, nil
}

// sandboxNotRunningError refuses a live shell's revalidation of a sandbox
// that no longer runs (suspended under it, or suspending).
func sandboxNotRunningError(id string, status Status) error {
	return core.NewConflictError(CodeSandboxNotRunning, fmt.Sprintf("sandbox %s is %s", id, status),
		map[string]any{"id": id, "status": string(status)})
}

// HoldSSH touches the activity of an open shell's sandbox (substrateID, its
// OpenSandbox id, in workspace ws), as holdActive's heartbeat does for an
// exec stream: the gateway calls it every activityHeartbeat while the shell
// lasts and once more when it ends, so the idle window runs from the end. A
// gateway that stops calling leaves nothing behind: the sandbox idles one
// window after the last touch. The caller must still hold can_create on the
// workspace; the decision may come from the cache, as each touch is a
// heartbeat of a session whose revalidation re-asks it uncached.
func (s *Service) HoldSSH(ctx context.Context, ws, substrateID string) error {
	ctx = core.WithWorkspace(ctx, ws)
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return err
	}
	s.touchActivity(ctx, ws, substrateID)
	return nil
}
