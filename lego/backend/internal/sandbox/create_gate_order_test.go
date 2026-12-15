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
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A payment-refused create meets the payment gate before group admission:
// authorization, then pure validation, then the payment and billing gates,
// then the slot/default-group bookkeeping admission does. The explicit and
// implicit resume verbs already judge billing before admitResume; create
// judges its gates the same way, so a refused create neither answers a
// group refusal in the payment gate's place nor creates the workspace's
// default group or takes a slot on its way to the gate.
type countingGroupStore struct {
	*fakeGroupStore
	ensureDefault int
}

func (c *countingGroupStore) EnsureDefaultSandboxGroup(ctx context.Context, workspace string, limit int) (store.SandboxGroup, error) {
	c.ensureDefault++
	return c.fakeGroupStore.EnsureDefaultSandboxGroup(ctx, workspace, limit)
}

func TestPaymentRefusedCreateMeetsNoGroupAdmission(t *testing.T) {
	t.Run("named group without a group store", func(t *testing.T) {
		svc, gate := gatedSandboxService(t)
		_, err := svc.Create(callerCtx(), CreateRequest{
			Template: "base", SandboxGroupID: "sbg-unknown",
		})
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("payment-refused create naming a group = %v, want the payment refusal, never the groups-unavailable refusal", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("payment gate calls = %v, want exactly one", gate.calls)
		}
	})

	t.Run("default group is not created", func(t *testing.T) {
		svc, gate := gatedSandboxService(t)
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{}}
		svc.Groups = groups
		_, err := svc.Create(callerCtx(), CreateRequest{Template: "base"})
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("payment-refused create = %v, want the payment refusal", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("payment gate calls = %v, want exactly one", gate.calls)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})
}
