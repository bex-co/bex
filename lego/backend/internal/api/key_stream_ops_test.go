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

package api

import (
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// w9/125: the SSH gateway holds a stream a bex API key opened to the action
// its ticket names, and each mint takes that action from its package's
// constant. Every operation that mints such a ticket must need at least that
// action, or a key could open a stream under one permission and keep it
// open under another. A shell's ticket names a list (w33/m974), which must
// be exactly what its mint needs: a service shell holds Services Read & write
// and View environment variables, since it reads them; an agent session's,
// Sandbox execution and agents.manage, since the sandbox is
// credential-capable (w31/168).
func TestStreamTicketMintsNeedTheActionTheGatewayHoldsThemTo(t *testing.T) {
	for op, held := range map[string]core.KeyAction{
		"REST POST /v1/sandboxes/{id}/exec":                    sandbox.ExecKeyAction,
		"REST POST /v1/sandboxes/{id}/runs/{operation}/token":  sandbox.ExecKeyAction,
		"MCP sandbox_exec":                                     sandbox.ExecKeyAction,
		"REST POST /v1/sandboxes/{id}/files/{operation}/token": sandbox.FileKeyAction,
		"REST POST /v1/agent-sessions/{id}/attach-ticket":      agentsessions.AttachKeyAction,
		"GQL Mutation.attachAgentSession":                      agentsessions.AttachKeyAction,
		"MCP attach_agent_session":                             agentsessions.AttachKeyAction,
	} {
		if needed := keyPermissionOps[op]; !slices.Contains(needed, held) {
			t.Errorf("%s needs %v, but the gateway holds the stream it opens to %q", op, needed, held)
		}
	}
	for op, held := range map[string][]core.KeyAction{
		"REST POST /v1/services/{id}/ephemeral-shell":    apps.ShellKeyActions,
		"REST POST /v1/services/{id}/shell-ticket":       apps.ShellKeyActions,
		"GQL Mutation.createShellSession":                apps.ShellKeyActions,
		"REST POST /v1/agent-sessions/{id}/shell-ticket": agentsessions.ShellKeyActions,
		"GQL Mutation.createAgentSessionShellSession":    agentsessions.ShellKeyActions,
		"GQL Mutation.createSandboxShellSession":         sshgateway.SandboxShellKeyActions,
	} {
		needed := slices.Sorted(slices.Values(keyPermissionOps[op]))
		if want := slices.Sorted(slices.Values(held)); !slices.Equal(needed, want) {
			t.Errorf("%s needs %v, but the gateway holds the shell it opens to %v", op, needed, want)
		}
	}
	if want := []core.KeyAction{core.KeyServicesJobs, core.KeyServicesEnv}; !slices.Equal(apps.ShellKeyActions, want) {
		t.Errorf("a service shell is held to %v, want %v", apps.ShellKeyActions, want)
	}
	if want := []core.KeyAction{core.KeySandboxesExec, core.KeyAgentsManage}; !slices.Equal(agentsessions.ShellKeyActions, want) {
		t.Errorf("an agent session's shell is held to %v, want %v", agentsessions.ShellKeyActions, want)
	}
}
