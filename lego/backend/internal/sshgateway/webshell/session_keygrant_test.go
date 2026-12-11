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

package webshell

import (
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// w31/168: the Terminal WebSocket hold must include agents.manage for agent
// session sandboxes. A Sandbox-execution-only key's session ticket is refused
// at connect; a key narrowed to drop agents.manage loses a live Terminal at
// the next tick.

// A session ticket minted under a key without agents.manage never opens: the
// ticket names agents.manage beside Sandbox execution, and the connect-time
// hold refuses it though Sandbox execution alone is covered.
func TestTerminalRefusesSessionTicketWithoutAgentsManage(t *testing.T) {
	grants := &gatewaytest.KeyGrants{}
	grants.Set("key-1", "sandbox_execution:execute")
	g := newTerminalGateway(t, func(s *Server) { s.KeyGrants = &sshgateway.KeyGrantGate{Asker: grants.Client(t)} })
	g.viewers.allow["key-1"] = true
	id := g.session(agentsessions.PhaseRunning, "os-up")
	conn, _, err := dialWS(t, g.srv, mintWS(t, shellticket.Claims{Subject: "key-1", SessionID: id, KeyActions: core.KeyActionStrings(agentsessions.ShellKeyActions)}))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	got := wantControl(t, conn, "error")
	if !strings.Contains(got.Message, "no longer granted") {
		t.Fatalf("refusal = %+v, want the grant refusal", got)
	}
	if ran := g.shell.ran(); len(ran) != 0 {
		t.Fatalf("a refused Terminal ran %v", ran)
	}
}

// The same ticket under a key that also holds agents read_write opens, and
// dropping agents.manage ends it at the next revalidation tick.
func TestTerminalSessionShellEndsWhenAgentsManageNarrows(t *testing.T) {
	grants := &gatewaytest.KeyGrants{}
	grants.Set("key-1", "sandbox_execution:execute", "agents:read_write")
	g := newTerminalGateway(t, func(s *Server) {
		s.KeyGrants = &sshgateway.KeyGrantGate{Asker: grants.Client(t)}
		s.RevalidateInterval = keyShellTick
	})
	g.viewers.allow["key-1"] = true
	id := g.session(agentsessions.PhaseRunning, "os-up")
	conn, _, err := dialWS(t, g.srv, mintWS(t, shellticket.Claims{Subject: "key-1", SessionID: id, KeyActions: core.KeyActionStrings(agentsessions.ShellKeyActions)}))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	g.shellStarted(t)
	grants.Set("key-1", "sandbox_execution:execute")
	if got := readErrorFrame(t, conn); got.Reason != endRevoked {
		t.Fatalf("end = %+v, want revoked once agents.manage narrowed", got)
	}
}
