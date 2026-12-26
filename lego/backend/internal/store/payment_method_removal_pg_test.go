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

package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// removalWorkspace is a workspace with a card on file and one sealed usage row
// the export has not sent.
func removalWorkspace(t *testing.T, s *PGStore, ctx context.Context, name string) string {
	t.Helper()
	ten, err := s.CreateTenant(ctx, name, PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Hour)
	if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{WorkspaceID: ten.ID, CustomerID: "cus_" + name, SubscriptionID: "sub_" + name}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPaymentMethodBound(ctx, ten.ID, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertUsageHourly(ctx, HourlyRow{WorkspaceID: ten.ID, ServiceID: "srv-" + name, Kind: UsageKindBuildSeconds,
		Tier: "starter", ResourceKind: ResourceKindService, WindowStart: now.Add(-72 * time.Hour), Quantity: 3600}); err != nil {
		t.Fatal(err)
	}
	return ten.ID
}

func paymentEligibility(t *testing.T, s *PGStore, ctx context.Context, ws string) PaymentEligibility {
	t.Helper()
	got, err := s.PaymentEligibility(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// One removal runs at a time: it refuses paid intent while it holds the lease,
// gives it back when it fails, and one that died is taken over once it lapses.
func TestPGStorePaymentMethodRemovalLease(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	ws := removalWorkspace(t, s, ctx, "leased")
	begin := func(until time.Time) bool {
		t.Helper()
		taken, err := s.BeginPaymentMethodRemoval(ctx, ws, until)
		if err != nil {
			t.Fatal(err)
		}
		return taken
	}
	lease := time.Now().Add(time.Minute).Truncate(time.Microsecond)
	if !begin(lease) || begin(lease.Add(time.Second)) {
		t.Fatal("want the first removal to take the lease and the second to be refused")
	}
	if got := paymentEligibility(t, s, ctx, ws); !got.Removing || got.AllowsPaidIntent() || got.Removed {
		t.Fatalf("during a removal = %+v, want paid intent refused and nothing removed", got)
	}
	// What Stripe had before the detach never ends the refusal.
	if err := s.SetPaymentMethodPresent(ctx, ws, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := paymentEligibility(t, s, ctx, ws); got.AllowsPaidIntent() {
		t.Fatalf("a poll during a removal allowed paid intent: %+v", got)
	}
	if err := s.EndPaymentMethodRemoval(ctx, ws, lease.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := paymentEligibility(t, s, ctx, ws); !got.Removing {
		t.Fatal("a removal ended another one's lease")
	}
	if err := s.EndPaymentMethodRemoval(ctx, ws, lease); err != nil {
		t.Fatal(err)
	}
	if got := paymentEligibility(t, s, ctx, ws); got.Removing || !got.AllowsPaidIntent() {
		t.Fatalf("after a failed removal = %+v, want paid intent as it was", got)
	}
	if !begin(time.Now().Add(-time.Second)) {
		t.Fatal("lease not taken")
	}
	if got := paymentEligibility(t, s, ctx, ws); got.Removing || !got.AllowsPaidIntent() {
		t.Fatalf("a lapsed lease still refuses: %+v", got)
	}
	if !begin(lease) {
		t.Fatal("a lapsed lease was not taken over")
	}
	if taken, err := s.BeginPaymentMethodRemoval(ctx, "tea-none", lease); err != nil || taken {
		t.Fatalf("no billing account = %t, %v; want no lease", taken, err)
	}
	if err := s.RecordPaymentMethodRemoval(ctx, "tea-none", time.Now(), lease); !errors.Is(err, ErrNotFound) {
		t.Fatalf("recording for no account = %v, want ErrNotFound", err)
	}
}

// After a removal nothing Stripe reports, and no late Checkout, puts a card
// back before the wait ends. The workspace's usage stays out of the export and
// it cannot pay for more than its plan includes until one binds.
func TestPGStorePaymentMethodRemovalWait(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	ws := removalWorkspace(t, s, ctx, "removed")
	other := removalWorkspace(t, s, ctx, "carded")
	now := time.Now().UTC()
	exported := func() []string {
		t.Helper()
		rows, err := s.SelectUnemittedUsage(ctx, now.Add(-34*24*time.Hour), UsageSeal{Before: now.Add(-48 * time.Hour)}, 100, false)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r.WorkspaceID)
		}
		slices.Sort(out)
		return out
	}
	canPay := func() bool {
		t.Helper()
		rows, err := s.BuildSecondsByWorkspace(ctx, now.Add(-100*time.Hour), now)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(rows, func(r MonthUsage) bool { return r.WorkspaceID == ws })
		if i < 0 {
			t.Fatalf("no usage of %s in %+v", ws, rows)
		}
		return rows[i].CanPay
	}
	both := []string{ws, other}
	slices.Sort(both)
	if got := exported(); !slices.Equal(got, both) || !canPay() {
		t.Fatalf("before: exported %v, can pay %t", got, canPay())
	}

	until := now.Add(24 * time.Hour).Truncate(time.Microsecond)
	if err := s.RecordPaymentMethodRemoval(ctx, ws, now, until); err != nil {
		t.Fatal(err)
	}
	waiting := func(when string) {
		t.Helper()
		got := paymentEligibility(t, s, ctx, ws)
		if !got.Removed || got.Removing || got.AllowsPaidIntent() || got.LockedUntil == nil || !got.LockedUntil.Equal(until) {
			t.Fatalf("%s: %+v, want removed and waiting until %v", when, got, until)
		}
		if rows := exported(); !slices.Equal(rows, []string{other}) || canPay() {
			t.Fatalf("%s: exported %v, can pay %t; want its usage withheld", when, rows, canPay())
		}
	}
	waiting("removed")
	if err := s.SetPaymentMethodPresent(ctx, ws, true, now); err != nil {
		t.Fatal(err)
	}
	waiting("a poll that read the card before the detach")
	if err := s.SetPaymentMethodBound(ctx, ws, now); err != nil {
		t.Fatal(err)
	}
	waiting("a Checkout that raced it")

	// The wait ends: still no card, but one can be added.
	if _, err := s.Pool.Exec(ctx, `UPDATE billing_provider_mappings SET payment_method_locked_until = now() - interval '1 second' WHERE workspace_id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if got := paymentEligibility(t, s, ctx, ws); got.LockedUntil != nil || !got.Removed || got.AllowsPaidIntent() {
		t.Fatalf("after the wait = %+v, want no wait and no card", got)
	}
	if rows := exported(); !slices.Equal(rows, []string{other}) || canPay() {
		t.Fatalf("after the wait: exported %v, can pay %t; want its usage withheld until a card binds", rows, canPay())
	}
	if err := s.SetPaymentMethodBound(ctx, ws, now); err != nil {
		t.Fatal(err)
	}
	if got := paymentEligibility(t, s, ctx, ws); !got.AllowsPaidIntent() || !slices.Equal(exported(), both) || !canPay() {
		t.Fatalf("a card bound after the wait = %+v, want everything back", got)
	}
}

// MonthUsage.CanPay is the payment gate's answer (AllowsPaidIntent), not
// only a recorded removal's lock: a card Stripe reports absent
// (SetPaymentMethodPresent(false), which stamps no lock) and a removal
// lease in flight both refuse paid intent, so the allowance sweepers must
// read them as unable to pay for more than the plan includes too.
func TestPGStoreMonthUsageCanPayFollowsPaymentEligibility(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	ws := removalWorkspace(t, s, ctx, "observed")
	now := time.Now().UTC()
	if err := s.UpsertUsageHourly(ctx, HourlyRow{WorkspaceID: ws, ServiceID: "srv-observed", Kind: UsageKindEgressBytes,
		Tier: "starter", ResourceKind: ResourceKindService, WindowStart: now.Add(-72 * time.Hour), Quantity: 3600}); err != nil {
		t.Fatal(err)
	}
	canPay := func() (build, egress bool) {
		t.Helper()
		rows, err := s.BuildSecondsByWorkspace(ctx, now.Add(-100*time.Hour), now)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(rows, func(r MonthUsage) bool { return r.WorkspaceID == ws })
		if i < 0 {
			t.Fatalf("no build usage of %s in %+v", ws, rows)
		}
		build = rows[i].CanPay
		one, err := s.EgressBytesForWorkspace(ctx, ws, now.Add(-100*time.Hour), now)
		if err != nil || one.WorkspaceID != ws {
			t.Fatalf("egress usage = %+v, %v", one, err)
		}
		return build, one.CanPay
	}
	if build, egress := canPay(); !build || !egress {
		t.Fatalf("bound: build can pay %t, egress %t", build, egress)
	}
	if err := s.SetPaymentMethodPresent(ctx, ws, false, now); err != nil {
		t.Fatal(err)
	}
	if got := paymentEligibility(t, s, ctx, ws); !got.Removed || got.AllowsPaidIntent() {
		t.Fatalf("observed absent = %+v, want removed and refused paid intent", got)
	}
	if build, egress := canPay(); build || egress {
		t.Fatalf("observed absent: build can pay %t, egress %t; want neither, as the gate refuses", build, egress)
	}
	if err := s.SetPaymentMethodPresent(ctx, ws, true, now); err != nil {
		t.Fatal(err)
	}
	if build, egress := canPay(); !build || !egress {
		t.Fatalf("card back: build can pay %t, egress %t", build, egress)
	}
	lease := now.Add(time.Minute).Truncate(time.Microsecond)
	taken, err := s.BeginPaymentMethodRemoval(ctx, ws, lease)
	if err != nil || !taken {
		t.Fatalf("begin removal = %t, %v", taken, err)
	}
	if build, egress := canPay(); build || egress {
		t.Fatalf("removal leased: build can pay %t, egress %t; want neither, as the gate refuses", build, egress)
	}
	if err := s.EndPaymentMethodRemoval(ctx, ws, lease); err != nil {
		t.Fatal(err)
	}
	if build, egress := canPay(); !build || !egress {
		t.Fatalf("removal given up: build can pay %t, egress %t", build, egress)
	}
}

func TestPGStoreBilledSandboxes(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	ws := removalWorkspace(t, s, ctx, "boxes")
	for id, phase := range map[string]string{"sbx-run": "running", "sbx-off": "suspended", "sbx-gone": "terminated", "sbx-bad": "errored"} {
		if _, err := s.Pool.Exec(ctx, `INSERT INTO sandbox_meter_states (workspace_id, sandbox_id, phase, tier, weight_milli, observed_at)
			VALUES ($1, $2, $3, 'starter', 1000, now())`, ws, id, phase); err != nil {
			t.Fatal(err)
		}
	}
	for id, ended := range map[string]*time.Time{"img-kept": nil, "img-ended": new(time.Now())} {
		if _, err := s.Pool.Exec(ctx, `INSERT INTO sandbox_storage_objects (workspace_id, object_id, kind, started_at, accrued_through, ended_at)
			VALUES ($1, $2, 'rootfs', now(), now(), $3)`, ws, id, ended); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.BilledSandboxes(ctx, ws)
	if want := []BilledSandbox{{BilledSandboxRunning, "sbx-run"}, {BilledSandboxStorage, "img-kept"}}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("billed = %+v, %v; want %+v", got, err, want)
	}
}
