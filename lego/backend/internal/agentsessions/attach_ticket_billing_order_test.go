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
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsessionticket"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

// rejectingBillingGate refuses every mutation for the named workspace,
// recording the ids consulted.
type rejectingBillingGate struct{ calls []string }

func (g *rejectingBillingGate) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	g.calls = append(g.calls, workspaceID)
	return core.ErrBillingEnforced
}

// TestAttachTicketTurnRefusalMeetsNoBillingGate pins the AttachTicket
// ordering the sibling verb fixes carry (create ceiling #501): a turn
// ticket is never minted — the gateway POST path cannot persist a prompt
// transactionally (w5/m71), so every live turn request answers
// AGENT_SESSION_LIVE_TURN_UNAVAILABLE, the refusal that tells the caller
// to steer instead once the current turn settles. That refusal is
// unconditional, so it answers on its own merits before — and without
// consulting — the billing mutation gate: an enforced workspace's turn
// request must not read the billing refusal instead of the steer
// guidance, and a request that can never mint a ticket must not consult
// the gate at all. Read tickets (transcript replay) stay exempt from
// the gate, as before.
func TestAttachTicketTurnRefusalMeetsNoBillingGate(t *testing.T) {
	svc, st, _, _ := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	row := st.rows[created.ID]
	row.Phase = PhaseRunning
	st.rows[created.ID] = row

	gate := &rejectingBillingGate{}
	svc.Billing = gate

	if _, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionTurn); !isCode(err, "AGENT_SESSION_LIVE_TURN_UNAVAILABLE") {
		t.Fatalf("turn ticket under enforcement = %v, want AGENT_SESSION_LIVE_TURN_UNAVAILABLE, never the billing refusal", err)
	}
	if len(gate.calls) != 0 {
		t.Fatalf("refused turn ticket consulted the billing gate: %v", gate.calls)
	}

	if _, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionRead); err != nil {
		t.Fatalf("read ticket under enforcement = %v, want replay mint to stay exempt", err)
	}
	if len(gate.calls) != 0 {
		t.Fatalf("read ticket consulted the billing gate: %v", gate.calls)
	}
}
