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

package workspaces

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// countingBillingEmailStore counts the plan reads SetBillingEmail makes
// through WorkspaceBillingEmail, so an invalid request can prove the plan
// gate was never consulted.
type countingBillingEmailStore struct {
	*billingEmailFake
	planReads int
}

func (c *countingBillingEmailStore) WorkspaceBillingEmail(ctx context.Context, id string) (string, string, error) {
	c.planReads++
	return c.billingEmailFake.WorkspaceBillingEmail(ctx, id)
}

// The ladder every plan gate follows since #484–#515: authorization, then
// pure request validation, then the plan gate, then reads and writes. An
// invalid billing email on a Hobby workspace therefore answers its own 400
// naming the address, not PLAN_FEATURE_REQUIRED for an address that could
// never be set on any plan; a valid one still meets the gate.
func TestSetBillingEmailInvalidMeetsNoPlanGate(t *testing.T) {
	for _, plan := range []string{"hobby", "pro"} {
		svc, st, stripe, ws := billingEmailFixture(t, plan)
		counting := &countingBillingEmailStore{billingEmailFake: st}
		svc.Store = counting

		for _, tc := range []struct {
			email string
			want  string
		}{
			{"", "billing email is required"},
			{"not an address", "billing email is invalid"},
			{"a@b@c", "billing email is invalid"},
		} {
			_, err := svc.SetBillingEmail(ctxAs("owner"), ws, tc.email)
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s set %q = %v, want bad request: %s", plan, tc.email, err, tc.want)
			}
		}
		if counting.planReads != 0 {
			t.Fatalf("%s: invalid writes consulted the plan %d times, want 0", plan, counting.planReads)
		}
		if stripe.calls != 0 {
			t.Fatalf("%s: invalid writes called Stripe %d times, want 0", plan, stripe.calls)
		}
	}

	// A valid address on Hobby still meets the gate exactly once.
	svc, st, _, ws := billingEmailFixture(t, "hobby")
	counting := &countingBillingEmailStore{billingEmailFake: st}
	svc.Store = counting
	_, err := svc.SetBillingEmail(ctxAs("owner"), ws, "finance@example.com")
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.PlanFeatureRequiredCode || coded.Params["feature"] != "billingEmail" {
		t.Fatalf("valid set on Hobby = %v, want PLAN_FEATURE_REQUIRED billingEmail", err)
	}
	if counting.planReads != 1 {
		t.Fatalf("valid set on Hobby consulted the plan %d times, want 1", counting.planReads)
	}
}
