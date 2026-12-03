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

package agentsession

import (
	"context"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A paid threshold charge raises the workspace's trust tier, never its own
// monthly cap (RefusesAtCap), so a pending charge can only lift a refusal the
// tier ceiling causes. The named reason must be the cause that lifts the
// refusal: the own cap whenever month-to-date reached it, even with a charge
// in flight — and the dashboard's capCause agrees (it names "cap" there, with
// no pending cause at all).
func TestSpendCapReachedReasonPrefersOwnCapOverPendingCharge(t *testing.T) {
	micro := pricing.USDToMicro
	for name, tc := range map[string]struct {
		status SpendStatus
		want   string
	}{
		// The bug: a charge in flight that cannot lift the own-cap refusal
		// was named instead of the cap.
		"own cap reached with a pending charge, tier limited": {
			status: SpendStatus{OwnCap: micro(500), EffectiveCap: micro(10), TierLimited: true,
				MonthToDate: micro(500), ChargePending: true},
			want: ModelSpendCapReachedReason,
		},
		"own cap reached with a pending charge, tier not limited": {
			status: SpendStatus{OwnCap: micro(5), EffectiveCap: micro(5),
				MonthToDate: micro(5), ChargePending: true},
			want: ModelSpendCapReachedReason,
		},
		// The pending charge is named exactly where it lifts the refusal.
		"pending charge below the own cap": {
			status: SpendStatus{OwnCap: micro(500), EffectiveCap: micro(10), TierLimited: true,
				MonthToDate: micro(9), ChargePending: true},
			want: modelSpendChargePendingReason,
		},
		"tier ceiling alone": {
			status: SpendStatus{OwnCap: micro(500), EffectiveCap: micro(10), TierLimited: true,
				MonthToDate: micro(9)},
			want: modelSpendNewWorkspaceReason,
		},
		"own cap alone": {
			status: SpendStatus{OwnCap: micro(20), EffectiveCap: micro(20), MonthToDate: micro(20)},
			want:   ModelSpendCapReachedReason,
		},
		"locked keeps its reason over the own cap and a pending charge": {
			status: SpendStatus{OwnCap: micro(10), EffectiveCap: micro(10), MonthToDate: micro(10),
				Locked: true, ChargePending: true},
			want: modelSpendLockedReason,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := tc.status.SpendCapReachedReason(); got != tc.want {
				t.Fatalf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}

// End to end through the spend read: a T0 workspace whose month-to-date
// reached its override cap while its threshold charge is still in flight is
// refused, and the refusal names the cap — the paid charge cannot lift it.
func TestSpendCapReachedReasonNamesOwnCapWhileChargeIsPending(t *testing.T) {
	now := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	usd := func(v float64) *int64 { m := pricing.USDToMicro(v); return &m }
	for name, ledger := range map[string]*spendLedger{
		"override cap reached, tier limited": {
			plan: store.PlanPro, override: usd(500), used: pricing.USDToMicro(500), pending: true,
		},
		"override cap reached, tier not limited": {
			plan: store.PlanPro, override: usd(5), used: pricing.USDToMicro(5), pending: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			status, err := ReadSpendStatus(context.Background(), ledger, nil, "tea-a", now)
			if err != nil {
				t.Fatal(err)
			}
			if !status.Reached() || !status.RefusesAtCap() {
				t.Fatalf("reached=%v refuses=%v, want a real refusal in this cell", status.Reached(), status.RefusesAtCap())
			}
			if got := status.SpendCapReachedReason(); got != ModelSpendCapReachedReason {
				t.Fatalf("reason = %q, want the monthly cap %q", got, ModelSpendCapReachedReason)
			}
		})
	}
}
