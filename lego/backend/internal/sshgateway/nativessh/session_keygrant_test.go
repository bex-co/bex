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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// w31/168: a native SSH login to an ags-… agent session sandbox is a shell in
// a credential-capable pod, so a key-owned connection needs agents.manage
// beside Sandbox execution — the same pair session wake requires. A
// Sandbox-execution-only key is refused at authentication, and a connection
// admitted under both grants ends once agents.manage narrows.

// A key with Sandbox execution but zero agents grant must not reach an agent
// session's sandbox over native SSH.
func TestNativeSSHExecOnlyKeyIsRefusedAgentSessionSandbox(t *testing.T) {
	clientSigner := signer(t)
	grants := &gatewaytest.KeyGrants{}
	grants.Set("key-1", "sandbox_execution:execute")
	exec := &countingExecutor{}
	_, addr := startGrantGateway(t, grants, "key-1", &gatewaytest.FakeResolver{Target: sandboxTarget()}, exec, clientSigner)
	if client, err := dialGateway(addr, "ags-abcdeabcdeabcdeabcde", clientSigner); err == nil {
		client.Close()
		t.Fatal("a key without agents.manage reached an agent session's sandbox")
	}
}

// A key holding both grants is admitted, and dropping agents.manage ends the
// session at the first tick after the narrowing.
func TestNativeSSHSessionEndsWhenAgentsManageNarrows(t *testing.T) {
	clientSigner := signer(t)
	grants := &gatewaytest.KeyGrants{}
	grants.Set("key-1", "sandbox_execution:execute", "agents:read_write")
	exec := &countingExecutor{release: make(chan struct{})}
	st, addr := startGrantGateway(t, grants, "key-1", &gatewaytest.FakeResolver{Target: sandboxTarget()}, exec, clientSigner)
	client, err := dialGateway(addr, "ags-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatalf("a key with Sandbox execution and agents.manage was refused: %v", err)
	}
	defer client.Close()
	holdChannel(t, client, exec)
	grants.Set("key-1", "sandbox_execution:execute")
	waitRevoked(t, st, exec)
}
