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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

type allowAllRelations struct{}

func (allowAllRelations) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

// w31/168: a session-bound exec stream a key opened is held to agents.manage
// as well as Sandbox execution. Narrowing the key to drop agents.manage must
// end the stream on the next revalidation tick — the grant the dedicated
// session surfaces need must not be shedable by keeping a sandbox ticket.
func TestRevalidateExecHoldsSessionBoundStreamsToAgentsManage(t *testing.T) {
	grants := &gatewaytest.KeyGrants{}
	grants.Set("key-1", "sandbox_execution:execute", "agents:read_write")
	r := &ExecRevalidator{
		Base:      &core.Base{Authz: allowAllRelations{}},
		KeyGrants: &KeyGrantGate{Asker: grants.Client(t)},
	}
	claims := sandboxexec.Claims{
		Subject: "key-1", Workspace: "tea-a",
		AgentSessionID: "ags-one", KeyAction: string(core.KeySandboxesExec),
	}
	if err := r.RevalidateExec(context.Background(), claims); err != nil {
		t.Fatalf("a key with Sandbox execution and agents.manage: %v", err)
	}
	grants.Set("key-1", "sandbox_execution:execute")
	if err := r.RevalidateExec(context.Background(), claims); err == nil {
		t.Fatal("a session-bound stream survived narrowing away agents.manage")
	}
}

// A plain (non-session) sandbox stream is unaffected: Sandbox execution alone
// still holds it.
func TestRevalidateExecHoldsPlainStreamsToSandboxExecutionAlone(t *testing.T) {
	grants := &gatewaytest.KeyGrants{}
	grants.Set("key-1", "sandbox_execution:execute")
	r := &ExecRevalidator{
		Base:      &core.Base{Authz: allowAllRelations{}},
		KeyGrants: &KeyGrantGate{Asker: grants.Client(t)},
	}
	claims := sandboxexec.Claims{
		Subject: "key-1", Workspace: "tea-a", KeyAction: string(core.KeySandboxesExec),
	}
	if err := r.RevalidateExec(context.Background(), claims); err != nil {
		t.Fatalf("a plain sandbox stream with Sandbox execution: %v", err)
	}
}
