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

package agentsessions

import (
	"errors"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w31/168: a scoped API key granted only sandbox_execution: execute (zero
// agents grant) must not mint a Terminal ticket for an agent session's live
// sandbox. A live shell reads everything the credential-capable sandbox
// holds, and waking/steering the session already needs agents.manage — the
// shell must not be the weaker side door. A key holding both grants keeps
// working, and a person's shell is unaffected.

// The Terminal on a live sandbox opens at once for a viewer of it — but a
// bex API key whose grant lacks agents.manage is not that viewer. The key's
// subject holds every workspace relation (as the creator ceiling does), so
// the missing agents.manage grant is the only gate left.
func TestTerminalRefusesExecOnlyKeyOnLiveSandbox(t *testing.T) {
	svc, st, _, id := terminalFixture(t)
	row := st.rows[id]
	row.SandboxID = "os-up"
	st.rows[id] = row
	svc.Authz.(terminalRoles).fga.members["key-exec"] = "tea-a"
	if _, err := svc.CreateShellSession(apiKey(svc, "key-exec", sandboxExecution), id); !isDeniedForAgentsManage(err) {
		t.Fatalf("exec-only mint on a live sandbox = %v, want api_key_permission_denied requiring agents.manage", err)
	}
}

// A key holding both Sandbox execution and agents read_write mints on the
// same live sandbox, held to Sandbox execution like every other command run
// in a sandbox.
func TestTerminalAllowsFullyGrantedKeyOnLiveSandbox(t *testing.T) {
	svc, st, _, id := terminalFixture(t)
	row := st.rows[id]
	row.SandboxID = "os-up"
	st.rows[id] = row
	svc.Authz.(terminalRoles).fga.members["key-both"] = "tea-a"
	view, claims := mintTerminal(t, svc, apiKey(svc, "key-both", sandboxExecution, agentsReadWrite), id)
	if want := []string{string(core.KeySandboxesExec), string(core.KeyAgentsManage)}; view.Sandbox != ShellSandboxUp || !slices.Equal(claims.KeyActions, want) {
		t.Fatalf("both-grant mint = %q, claims %+v; want up, held to %v", view.Sandbox, claims, want)
	}
}

func isDeniedForAgentsManage(err error) bool {
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
		return false
	}
	required, _ := coded.Params["required"].([]string)
	return slices.Contains(required, string(core.KeyAgentsManage))
}
