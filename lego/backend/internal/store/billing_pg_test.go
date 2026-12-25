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
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// newBillingTestStore is the shared harness for the billing outbox/exclusion
// integration tests: skip unless BEX_TEST_DB_URI is set, migrate, and truncate
// so each test starts clean. Same gating as TestPGStore.
func newBillingTestStore(t *testing.T) (*PGStore, context.Context) {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE audit_events`); err != nil {
		t.Fatal(err)
	}
	return NewPGStore(pool), ctx
}

func TestPGStoreStripeBillingLifecycleIsIdempotentOrderedAndReplicaSafe(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "dunning", "hobby")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	base := time.Date(2026, 7, 28, 0, 0, 0, 0, time.UTC)
	event := func(id, outcome string, at time.Time) StripeBillingEvent {
		return StripeBillingEvent{
			EventID: id, EventType: "invoice.payment_failed", WorkspaceID: tenant.ID,
			CustomerID: "cus_test_lifecycle", SubscriptionID: "sub_test_lifecycle", ObjectID: "in_test_lifecycle",
			ProviderCreatedAt: at, ReceivedAt: at.Add(time.Second), Outcome: outcome, Reason: "test",
		}
	}

	failed := event("evt_failure_1", BillingOutcomeFailure, base)
	state, inserted, changed, err := s.RecordStripeBillingEvent(ctx, failed, time.Hour)
	if err != nil || !inserted || !changed || state.Status != BillingGrace || state.GraceDeadline == nil || !state.GraceDeadline.Equal(base.Add(time.Hour)) {
		t.Fatalf("first failure = state %+v inserted=%v changed=%v err=%v", state, inserted, changed, err)
	}
	state, inserted, changed, err = s.RecordStripeBillingEvent(ctx, failed, time.Hour)
	if err != nil || inserted || changed || state.Status != BillingGrace {
		t.Fatalf("duplicate = state %+v inserted=%v changed=%v err=%v", state, inserted, changed, err)
	}
	stale := event("evt_stale_success", BillingOutcomeSuccess, base.Add(-time.Minute))
	state, inserted, changed, err = s.RecordStripeBillingEvent(ctx, stale, time.Hour)
	if err != nil || !inserted || changed || state.Status != BillingGrace {
		t.Fatalf("stale success = state %+v inserted=%v changed=%v err=%v", state, inserted, changed, err)
	}
	var retained int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM stripe_billing_events WHERE workspace_id=$1 AND outcome IN ('failure','success')`, tenant.ID).Scan(&retained); err != nil || retained != 2 {
		t.Fatalf("retained normalized events=%d err=%v", retained, err)
	}

	// One due row can be leased by only one replica.
	var wg sync.WaitGroup
	var mu sync.Mutex
	claims := 0
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, ok, claimErr := s.ClaimDueBillingLifecycle(ctx, base.Add(2*time.Hour), time.Minute)
			if claimErr != nil {
				errs <- claimErr
				return
			}
			if ok {
				mu.Lock()
				claims++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	close(errs)
	for claimErr := range errs {
		t.Fatalf("claim: %v", claimErr)
	}
	if claims != 1 {
		t.Fatalf("replica claims = %d, want 1", claims)
	}
	claimedState, err := s.GetBillingLifecycle(ctx, tenant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CompleteBillingLifecycleWork(ctx, tenant.ID, claimedState.TransitionVersion, BillingEnforced, base.Add(2*time.Hour)); err != nil {
		t.Fatalf("complete enforcement: %v", err)
	}
	if err := s.CheckBillingMutationAllowed(ctx, tenant.ID); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("mutation gate = %v, want ErrBillingEnforced", err)
	}

	// Structural exclusion wins over later provider events and uses the same
	// recovery target instead of leaving billing-owned suspension behind.
	changedFlag, state, err := s.SetBillingException(ctx, tenant.ID, BillingExcluded, true, "ops", "test workspace", base.Add(3*time.Hour))
	if err != nil || !changedFlag || state.Status != BillingRecovering || state.RecoveryTarget != BillingExcluded {
		t.Fatalf("exclude enforced workspace = %+v changed=%v err=%v", state, changedFlag, err)
	}
	providerSuccess := event("evt_success_ignored", BillingOutcomeSuccess, base.Add(4*time.Hour))
	state, _, changed, err = s.RecordStripeBillingEvent(ctx, providerSuccess, time.Hour)
	if err != nil || changed || state.Status != BillingRecovering || state.RecoveryTarget != BillingExcluded {
		t.Fatalf("provider event during exclusion = %+v changed=%v err=%v", state, changed, err)
	}
	claimed, ok, err := s.ClaimDueBillingLifecycle(ctx, base.Add(4*time.Hour), time.Minute)
	if err != nil || !ok || claimed.RecoveryTarget != BillingExcluded {
		t.Fatalf("claim excluded recovery = %+v ok=%v err=%v", claimed, ok, err)
	}
	if _, err := s.CompleteBillingLifecycleWork(ctx, tenant.ID, claimed.TransitionVersion, claimed.RecoveryTarget, base.Add(4*time.Hour)); err != nil {
		t.Fatalf("complete exclusion recovery: %v", err)
	}
	deferredFailure := event("evt_failure_while_excluded", BillingOutcomeFailure, base.Add(4*time.Hour+30*time.Minute))
	if state, inserted, changed, err = s.RecordStripeBillingEvent(ctx, deferredFailure, time.Hour); err != nil || !inserted || changed || state.Status != BillingExcluded {
		t.Fatalf("failure while excluded = %+v inserted=%v changed=%v err=%v", state, inserted, changed, err)
	}
	if changedFlag, state, err = s.SetBillingException(ctx, tenant.ID, BillingExcluded, false, "ops", "test complete", base.Add(5*time.Hour)); err != nil || !changedFlag || state.Status != BillingHealthy {
		t.Fatalf("include = %+v changed=%v err=%v", state, changedFlag, err)
	}
	state, inserted, changed, err = s.RecordStripeBillingEvent(ctx, deferredFailure, time.Hour)
	if err != nil || inserted || !changed || state.Status != BillingGrace {
		t.Fatalf("deferred duplicate after include = %+v inserted=%v changed=%v err=%v", state, inserted, changed, err)
	}

	// A later failure can enforce again; a newer success enters recovery and
	// returns the workspace to healthy without touching any unrelated intent.
	failedAgain := event("evt_failure_2", BillingOutcomeFailure, base.Add(6*time.Hour))
	if _, _, _, err := s.RecordStripeBillingEvent(ctx, failedAgain, time.Hour); err != nil {
		t.Fatal(err)
	}
	claimed, ok, err = s.ClaimDueBillingLifecycle(ctx, base.Add(8*time.Hour), time.Minute)
	if err != nil || !ok {
		t.Fatalf("claim second enforcement ok=%v err=%v", ok, err)
	}
	if _, err := s.CompleteBillingLifecycleWork(ctx, tenant.ID, claimed.TransitionVersion, BillingEnforced, base.Add(8*time.Hour)); err != nil {
		t.Fatal(err)
	}
	recovered := event("evt_success_2", BillingOutcomeSuccess, base.Add(9*time.Hour))
	state, _, changed, err = s.RecordStripeBillingEvent(ctx, recovered, time.Hour)
	if err != nil || !changed || state.Status != BillingRecovering {
		t.Fatalf("payment recovery = %+v changed=%v err=%v", state, changed, err)
	}
	claimed, ok, err = s.ClaimDueBillingLifecycle(ctx, base.Add(9*time.Hour), time.Minute)
	if err != nil || !ok || claimed.Status != BillingRecovering {
		t.Fatalf("claim payment recovery = %+v ok=%v err=%v", claimed, ok, err)
	}
	state, err = s.CompleteBillingLifecycleWork(ctx, tenant.ID, claimed.TransitionVersion, BillingHealthy, base.Add(9*time.Hour))
	if err != nil || state.Status != BillingHealthy {
		t.Fatalf("healthy = %+v err=%v", state, err)
	}
}

func TestPGStoreBillingWorkerCompletionUsesTransitionCAS(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "billing-race", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 7, 28, 0, 0, 0, 0, time.UTC)
	event := func(id, outcome string, at time.Time) StripeBillingEvent {
		return StripeBillingEvent{
			EventID: id, EventType: "billing.test", WorkspaceID: tenant.ID,
			CustomerID: "cus_test_race", SubscriptionID: "sub_test_race", ObjectID: "in_test_race",
			ProviderCreatedAt: at, ReceivedAt: at, Outcome: outcome, Reason: "race_test",
		}
	}
	if _, _, _, err := s.RecordStripeBillingEvent(ctx, event("evt_race_fail", BillingOutcomeFailure, base), time.Hour); err != nil {
		t.Fatal(err)
	}
	enforcementClaim, ok, err := s.ClaimDueBillingLifecycle(ctx, base.Add(2*time.Hour), time.Minute)
	if err != nil || !ok || enforcementClaim.Status != BillingEnforcing {
		t.Fatalf("enforcement claim = %+v ok=%v err=%v", enforcementClaim, ok, err)
	}
	if state, _, _, err := s.RecordStripeBillingEvent(ctx, event("evt_race_paid", BillingOutcomeSuccess, base.Add(3*time.Hour)), time.Hour); err != nil || state.Status != BillingRecovering {
		t.Fatalf("success during enforcement = %+v err=%v", state, err)
	}
	state, err := s.CompleteBillingLifecycleWork(ctx, tenant.ID, enforcementClaim.TransitionVersion, BillingEnforced, base.Add(3*time.Hour))
	if err != nil || state.Status != BillingRecovering {
		t.Fatalf("stale enforcement completion overwrote recovery: %+v err=%v", state, err)
	}

	recoveryClaim, ok, err := s.ClaimDueBillingLifecycle(ctx, base.Add(3*time.Hour), time.Minute)
	if err != nil || !ok || recoveryClaim.Status != BillingRecovering {
		t.Fatalf("recovery claim = %+v ok=%v err=%v", recoveryClaim, ok, err)
	}
	if state, _, _, err = s.RecordStripeBillingEvent(ctx, event("evt_race_failed_again", BillingOutcomeFailure, base.Add(4*time.Hour)), time.Hour); err != nil || state.Status != BillingEnforcing {
		t.Fatalf("failure during recovery = %+v err=%v", state, err)
	}
	state, err = s.CompleteBillingLifecycleWork(ctx, tenant.ID, recoveryClaim.TransitionVersion, BillingHealthy, base.Add(4*time.Hour))
	if err != nil || state.Status != BillingEnforcing {
		t.Fatalf("stale recovery completion overwrote re-enforcement: %+v err=%v", state, err)
	}
}

func TestPGStoreBillingOutbox(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	billable, err := s.CreateTenant(ctx, "billable", "hobby")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	excluded, err := s.CreateTenant(ctx, "excluded", "hobby")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	if _, err := s.SetTenantBillingExcluded(ctx, excluded.ID, true, "ops", time.Now().UTC()); err != nil {
		t.Fatalf("exclude tenant: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Hour)
	sealed := now.Add(-72 * time.Hour) // older than the 48h seal horizon
	recent := now.Add(-1 * time.Hour)  // still inside the rewrite horizon
	belowFloor := now.Add(-40 * 24 * time.Hour)

	put := func(ws, svc, kind, tier string, window time.Time, qty int64) {
		t.Helper()
		if err := s.UpsertUsageHourly(ctx, HourlyRow{
			WorkspaceID: ws, ServiceID: svc, Kind: kind, Tier: tier,
			ResourceKind: ResourceKindService, WindowStart: window, Quantity: qty,
		}); err != nil {
			t.Fatalf("upsert usage: %v", err)
		}
	}
	put(billable.ID, "srv-1", UsageKindInstanceSeconds, "starter", sealed, 3600)  // qualifies
	put(billable.ID, "srv-1", UsageKindInstanceSeconds, "starter", recent, 100)   // not sealed
	put(billable.ID, "srv-1", UsageKindInstanceSeconds, "starter", belowFloor, 5) // below floor
	put(excluded.ID, "srv-2", UsageKindInstanceSeconds, "starter", sealed, 999)   // excluded tenant

	floor := now.Add(-34 * 24 * time.Hour) // billing.BackfillHorizon; below `sealed`, above `belowFloor`
	sealBefore := now.Add(-48 * time.Hour)

	rows, err := s.SelectUnemittedUsage(ctx, floor, UsageSeal{Before: sealBefore}, 100, false)
	if err != nil {
		t.Fatalf("select unemitted: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("selected %d rows, want 1 (only the sealed, above-floor, non-excluded one): %+v", len(rows), rows)
	}
	if rows[0].WorkspaceID != billable.ID || rows[0].Quantity != 3600 {
		t.Fatalf("selected wrong row: %+v", rows[0])
	}

	// Stamp, then re-select: exactly-once — the emitted row is gone.
	if err := s.MarkUsageEmitted(ctx, rows, now); err != nil {
		t.Fatalf("mark emitted: %v", err)
	}
	again, err := s.SelectUnemittedUsage(ctx, floor, UsageSeal{Before: sealBefore}, 100, false)
	if err != nil {
		t.Fatalf("re-select: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("re-selected %d rows after stamping, want 0 (exactly-once)", len(again))
	}
	// Re-stamping the same rows is a harmless no-op (crash-recovery safety).
	if err := s.MarkUsageEmitted(ctx, rows, now); err != nil {
		t.Fatalf("re-mark emitted (idempotent): %v", err)
	}
}

func TestPGStorePaymentMarkerWithholdsThenBackfillsSealedUsage(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	cardless, err := s.CreateTenant(ctx, "cardless", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	comped, err := s.CreateTenant(ctx, "comped", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SetBillingException(ctx, comped.ID, BillingComped, true, "ops", "test exemption", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	excluded, err := s.CreateTenant(ctx, "excluded-marker", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetTenantBillingExcluded(ctx, excluded.ID, true, "ops", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(time.Hour)
	sealed := now.Add(-72 * time.Hour)
	belowFloor := now.Add(-40 * 24 * time.Hour)
	for _, workspaceID := range []string{cardless.ID, comped.ID, excluded.ID} {
		if err := s.UpsertUsageHourly(ctx, HourlyRow{
			WorkspaceID:  workspaceID,
			ServiceID:    "srv-" + workspaceID,
			Kind:         UsageKindInstanceSeconds,
			Tier:         "starter",
			ResourceKind: ResourceKindService,
			WindowStart:  sealed,
			Quantity:     3600,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.UpsertUsageHourly(ctx, HourlyRow{
		WorkspaceID:  cardless.ID,
		ServiceID:    "srv-old-cardless",
		Kind:         UsageKindInstanceSeconds,
		Tier:         "starter",
		ResourceKind: ResourceKindService,
		WindowStart:  belowFloor,
		Quantity:     1800,
	}); err != nil {
		t.Fatal(err)
	}
	floor, sealBefore := now.Add(-34*24*time.Hour), now.Add(-48*time.Hour)

	// Gate off is the exact pre-ADR046 path: cardless and comped usage are both
	// eligible, while the existing structural exclusion remains excluded.
	rows, err := s.SelectUnemittedUsage(ctx, floor, UsageSeal{Before: sealBefore}, 100, false)
	if err != nil || len(rows) != 2 {
		t.Fatalf("gate-off rows = %+v err=%v, want cardless + comped", rows, err)
	}

	rows, err = s.SelectUnemittedUsage(ctx, floor, UsageSeal{Before: sealBefore}, 100, true)
	if err != nil || len(rows) != 1 || rows[0].WorkspaceID != comped.ID {
		t.Fatalf("gate-on rows = %+v err=%v, want only comped", rows, err)
	}
	stats, err := s.BillingExportStats(ctx, floor, UsageSeal{Before: sealBefore}, now, true)
	if err != nil || stats.WithheldWorkspaces != 1 {
		t.Fatalf("withheld stats = %+v err=%v, want one workspace", stats, err)
	}

	cardlessEligibility, err := s.PaymentEligibility(ctx, cardless.ID)
	if err != nil || cardlessEligibility.AllowsPaidIntent() {
		t.Fatalf("cardless eligibility = %+v err=%v", cardlessEligibility, err)
	}
	compedEligibility, err := s.PaymentEligibility(ctx, comped.ID)
	if err != nil || !compedEligibility.Comped || !compedEligibility.AllowsPaidIntent() {
		t.Fatalf("comped eligibility = %+v err=%v", compedEligibility, err)
	}
	excludedEligibility, err := s.PaymentEligibility(ctx, excluded.ID)
	if err != nil || !excludedEligibility.Excluded || !excludedEligibility.AllowsPaidIntent() {
		t.Fatalf("excluded eligibility = %+v err=%v", excludedEligibility, err)
	}

	if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{WorkspaceID: cardless.ID, CustomerID: "cus_cardless", SubscriptionID: "sub_cardless"}); err != nil {
		t.Fatal(err)
	}
	bound, err := s.PaymentMethodBound(ctx, cardless.ID)
	if err != nil || bound {
		t.Fatalf("unstamped mapping bound=%v err=%v", bound, err)
	}
	bound, err = s.PaymentMethodBound(ctx, "tea-unknown")
	if err != nil || bound {
		t.Fatalf("unknown mapping bound=%v err=%v", bound, err)
	}
	firstBound := now.Add(-time.Minute)
	if err := s.SetPaymentMethodBound(ctx, cardless.ID, firstBound); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPaymentMethodBound(ctx, cardless.ID, now); err != nil {
		t.Fatal(err)
	}
	var persisted time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT payment_method_bound_at FROM billing_provider_mappings WHERE workspace_id=$1`, cardless.ID).Scan(&persisted); err != nil {
		t.Fatal(err)
	}
	if !persisted.Equal(firstBound) {
		t.Fatalf("replayed marker moved from %s to %s", firstBound, persisted)
	}

	rows, err = s.SelectUnemittedUsage(ctx, floor, UsageSeal{Before: sealBefore}, 100, true)
	if err != nil || len(rows) != 2 {
		t.Fatalf("post-bind backfill rows = %+v err=%v, want cardless + comped", rows, err)
	}
	var oldRowPending bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT billing_export_state = 'pending'
		FROM usage_hourly
		WHERE workspace_id=$1 AND service_id='srv-old-cardless'`, cardless.ID).Scan(&oldRowPending); err != nil {
		t.Fatal(err)
	}
	if !oldRowPending {
		t.Fatal("below-floor cardless row unexpectedly left pending state")
	}
	stats, err = s.BillingExportStats(ctx, floor, UsageSeal{Before: sealBefore}, now, true)
	if err != nil || stats.WithheldWorkspaces != 0 {
		t.Fatalf("post-bind withheld stats = %+v err=%v", stats, err)
	}
}

// A recorded refusal touches nothing but itself, and an accepted card clears
// it, bound through Checkout or chosen elsewhere.
func TestPGStorePaymentMethodRejection(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	ten, err := s.CreateTenant(ctx, "refused", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{WorkspaceID: ten.ID, CustomerID: "cus_refused"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPaymentMethodBound(ctx, ten.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	want := func(when string, reason PaymentMethodRejection) {
		t.Helper()
		got, err := s.PaymentEligibility(ctx, ten.ID)
		if err != nil || got.Rejection != reason || !got.AllowsPaidIntent() {
			t.Fatalf("%s: eligibility = %+v, %v; want rejection %q with the card kept", when, got, err, reason)
		}
	}
	for name, accept := range map[string]func() error{
		"chosen": func() error { return s.ClearPaymentMethodRejection(ctx, ten.ID) },
		"bound":  func() error { return s.SetPaymentMethodBound(ctx, ten.ID, time.Now()) },
	} {
		if err := s.RecordPaymentMethodRejection(ctx, ten.ID, PaymentMethodRejectedPrepaid); err != nil {
			t.Fatal(err)
		}
		want("refused", PaymentMethodRejectedPrepaid)
		if err := s.SetPaymentMethodPresent(ctx, ten.ID, true, time.Now()); err != nil {
			t.Fatal(err)
		}
		want("the kept card seen again", PaymentMethodRejectedPrepaid)
		if err := accept(); err != nil {
			t.Fatal(err)
		}
		want(name, "")
	}
}

// Removing the last payment method refuses paid intent until one binds again,
// while the usage already incurred stays in the outbox to bill (w10/080).
func TestPGStorePaymentMethodRemoval(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	now := time.Now().UTC().Truncate(time.Hour)
	workspace := func(name string) string {
		t.Helper()
		ten, err := s.CreateTenant(ctx, name, "hobby")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{WorkspaceID: ten.ID, CustomerID: "cus_" + name}); err != nil {
			t.Fatal(err)
		}
		return ten.ID
	}
	present := func(id string, present bool, at time.Time) {
		t.Helper()
		if err := s.SetPaymentMethodPresent(ctx, id, present, at); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when, id string, removed, allows bool) {
		t.Helper()
		got, err := s.PaymentEligibility(ctx, id)
		if err != nil || got.Removed != removed || got.AllowsPaidIntent() != allows || got.RemovalRefusesPaidIntent() != (removed && !allows) {
			t.Fatalf("%s: eligibility = %+v, %v; want removed=%v allows=%v", when, got, err, removed, allows)
		}
	}

	never := workspace("never")
	present(never, false, now)
	check("never bound", never, false, false)
	present(never, true, now)
	check("a card seen in Stripe binds nothing", never, false, false)

	ws := workspace("carded")
	if err := s.SetPaymentMethodBound(ctx, ws, now); err != nil {
		t.Fatal(err)
	}
	present(ws, true, now)
	check("replacement card", ws, false, true)
	present(ws, false, now)
	present(ws, false, now.Add(time.Hour))
	check("removed", ws, true, false)
	var removedAt time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT payment_method_removed_at FROM billing_provider_mappings WHERE workspace_id=$1`, ws).Scan(&removedAt); err != nil || !removedAt.Equal(now) {
		t.Fatalf("removed at %v, %v; want the first observation %v", removedAt, err, now)
	}
	if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{WorkspaceID: ws, CustomerID: "cus_carded", SubscriptionID: "sub_carded"}); err != nil {
		t.Fatal(err)
	}
	check("a mapping write keeps the removal", ws, true, false)

	if err := s.UpsertUsageHourly(ctx, HourlyRow{WorkspaceID: ws, ServiceID: "srv-carded", Kind: UsageKindInstanceSeconds,
		Tier: "starter", ResourceKind: ResourceKindService, WindowStart: now.Add(-72 * time.Hour), Quantity: 3600}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.SelectUnemittedUsage(ctx, now.Add(-34*24*time.Hour), UsageSeal{Before: now.Add(-48 * time.Hour)}, 100, true)
	if err != nil || len(rows) != 1 || rows[0].WorkspaceID != ws {
		t.Fatalf("usage to bill after a removal = %+v, %v; want the workspace's row", rows, err)
	}

	present(ws, true, now)
	check("a card added back in the portal", ws, false, true)
	present(ws, false, now)
	if err := s.SetPaymentMethodBound(ctx, ws, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	check("a card bound by Checkout", ws, false, true)

	present(ws, false, now)
	if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{WorkspaceID: ws, CustomerID: "cus_live", Livemode: true}); err != nil {
		t.Fatal(err)
	}
	check("a mode flip forgets the other mode's removal", ws, false, false)
}

// A livemode flip on the provider mapping (test→live cutover, or a rollback)
// must clear the payment-method marker and the cached subscription id: both
// were proven against the other mode's Stripe objects, and the marker alone
// gates paid intent and usage export locally (w4/m81 t001).
func TestPGStoreModeFlipClearsPaymentMarker(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	ten, err := s.CreateTenant(ctx, "flipper", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Hour)
	if err := s.UpsertUsageHourly(ctx, HourlyRow{
		WorkspaceID:  ten.ID,
		ServiceID:    "srv-flipper",
		Kind:         UsageKindInstanceSeconds,
		Tier:         "starter",
		ResourceKind: ResourceKindService,
		WindowStart:  now.Add(-72 * time.Hour),
		Quantity:     3600,
	}); err != nil {
		t.Fatal(err)
	}
	floor, sealBefore := now.Add(-34*24*time.Hour), now.Add(-48*time.Hour)

	if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{
		WorkspaceID: ten.ID, CustomerID: "cus_test", SubscriptionID: "sub_test", Livemode: false,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPaymentMethodBound(ctx, ten.ID, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	eligibility, err := s.PaymentEligibility(ctx, ten.ID)
	if err != nil || !eligibility.AllowsPaidIntent() {
		t.Fatalf("test-mode bound eligibility = %+v err=%v", eligibility, err)
	}

	// Same-mode upsert (the idempotent EnsureCustomer path) preserves both the
	// marker and, via COALESCE, a subscription id the upsert omits.
	if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{
		WorkspaceID: ten.ID, CustomerID: "cus_test", Livemode: false,
	}); err != nil {
		t.Fatal(err)
	}
	var sub *string
	var marker *time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT subscription_id, payment_method_bound_at FROM billing_provider_mappings WHERE workspace_id=$1`, ten.ID).Scan(&sub, &marker); err != nil {
		t.Fatal(err)
	}
	if sub == nil || *sub != "sub_test" || marker == nil {
		t.Fatalf("same-mode upsert lost state: sub=%v marker=%v", sub, marker)
	}

	// The flip: a live-mode EnsureCustomer overwrites the row. Marker and
	// subscription id must reset; the paid-intent gate and the gated outbox
	// must close until a live checkout completes.
	if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{
		WorkspaceID: ten.ID, CustomerID: "cus_live", Livemode: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Pool.QueryRow(ctx, `SELECT subscription_id, payment_method_bound_at FROM billing_provider_mappings WHERE workspace_id=$1`, ten.ID).Scan(&sub, &marker); err != nil {
		t.Fatal(err)
	}
	if sub != nil || marker != nil {
		t.Fatalf("mode flip kept stale state: sub=%v marker=%v", sub, marker)
	}
	eligibility, err = s.PaymentEligibility(ctx, ten.ID)
	if err != nil || eligibility.AllowsPaidIntent() {
		t.Fatalf("post-flip eligibility = %+v err=%v, want paid intent refused", eligibility, err)
	}
	rows, err := s.SelectUnemittedUsage(ctx, floor, UsageSeal{Before: sealBefore}, 100, true)
	if err != nil || len(rows) != 0 {
		t.Fatalf("post-flip gated outbox rows = %+v err=%v, want withheld", rows, err)
	}

	// A live checkout re-binds; a live-mode re-upsert keeps it.
	if err := s.SetPaymentMethodBound(ctx, ten.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{
		WorkspaceID: ten.ID, CustomerID: "cus_live", SubscriptionID: "sub_live", Livemode: true,
	}); err != nil {
		t.Fatal(err)
	}
	bound, err := s.PaymentMethodBound(ctx, ten.ID)
	if err != nil || !bound {
		t.Fatalf("live re-bind lost: bound=%v err=%v", bound, err)
	}
	rows, err = s.SelectUnemittedUsage(ctx, floor, UsageSeal{Before: sealBefore}, 100, true)
	if err != nil || len(rows) != 1 || rows[0].WorkspaceID != ten.ID {
		t.Fatalf("live re-bind outbox rows = %+v err=%v", rows, err)
	}
}

func TestPGStoreBillingExclusionAudited(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	ten, err := s.CreateTenant(ctx, "acme", "hobby")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	at := time.Now().UTC()

	changed, err := s.SetTenantBillingExcluded(ctx, ten.ID, true, "admin@bex.co", at)
	if err != nil {
		t.Fatalf("exclude: %v", err)
	}
	if !changed {
		t.Fatal("first exclude reported changed=false, want true")
	}

	// The flag persisted, and an audit row records it with the value it was set to.
	var excluded bool
	if err := s.Pool.QueryRow(ctx, `SELECT billing_excluded FROM tenants WHERE id=$1`, ten.ID).Scan(&excluded); err != nil {
		t.Fatalf("read flag: %v", err)
	}
	if !excluded {
		t.Fatal("billing_excluded not persisted")
	}
	var verb string
	var to *bool
	if err := s.Pool.QueryRow(ctx,
		`SELECT verb, billing_excluded_to FROM audit_events WHERE workspace_id=$1 ORDER BY at DESC LIMIT 1`,
		ten.ID).Scan(&verb, &to); err != nil {
		t.Fatalf("read audit: %v", err)
	}
	if verb != "billing.SetExclusion" {
		t.Fatalf("audit verb = %q, want billing.SetExclusion", verb)
	}
	if to == nil || *to != true {
		t.Fatalf("audit billing_excluded_to = %v, want true", to)
	}

	// A no-op toggle changes nothing and writes no second audit row.
	changed, err = s.SetTenantBillingExcluded(ctx, ten.ID, true, "admin@bex.co", at)
	if err != nil {
		t.Fatalf("re-exclude: %v", err)
	}
	if changed {
		t.Fatal("no-op toggle reported changed=true, want false")
	}
	var n int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id=$1`, ten.ID).Scan(&n); err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if n != 1 {
		t.Fatalf("audit rows = %d, want 1 (no-op wrote none)", n)
	}

	// Unknown workspace → ErrNotFound.
	if _, err := s.SetTenantBillingExcluded(ctx, "tea-nope", true, "admin", at); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown tenant err = %v, want ErrNotFound", err)
	}
}

func TestPGStoreBillingExportRejectAmbiguityAndAuditedRepair(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "billing-ops", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Hour)
	window := now.Add(-72 * time.Hour)
	ambiguousRow := HourlyRow{WorkspaceID: tenant.ID, ServiceID: "srv-ambiguity", Kind: UsageKindBuildSeconds, ResourceKind: ResourceKindService, WindowStart: window, Quantity: 10}
	rejectedRow := HourlyRow{WorkspaceID: tenant.ID, ServiceID: "srv-reject", Kind: UsageKindEgressBytes, ResourceKind: ResourceKindService, WindowStart: window.Add(time.Hour), Quantity: 1024}
	for _, row := range []HourlyRow{ambiguousRow, rejectedRow} {
		if err := s.UpsertUsageHourly(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	ambiguous := UsageExportAttempt{Row: ambiguousRow, TransactionID: "tx-ambiguity", EventName: "build_seconds"}
	if err := s.MarkUsageAttempted(ctx, []UsageExportAttempt{ambiguous}, now.Add(-25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	count, err := s.QuarantineOldUsageAttempts(ctx, now.Add(-24*time.Hour), now)
	if err != nil || count != 1 {
		t.Fatalf("quarantine count=%d err=%v", count, err)
	}
	stats, err := s.BillingExportStats(ctx, now.Add(-34*24*time.Hour), UsageSeal{Before: now.Add(-48 * time.Hour)}, now, false)
	if err != nil || stats.AmbiguousRows != 1 {
		t.Fatalf("stats=%+v err=%v", stats, err)
	}
	issues, err := s.ListBillingExportIssues(ctx, true, "", 100)
	if err != nil || len(issues) != 1 || issues[0].IssueKind != "stamp_ambiguity" {
		t.Fatalf("issues=%+v err=%v", issues, err)
	}
	if _, err := s.ResolveBillingExportIssue(ctx, ambiguous.TransactionID, "retry", "ops", "unsafe retry test", now); !errors.Is(err, ErrConflict) {
		t.Fatalf("ambiguous retry err=%v, want conflict", err)
	}
	if _, err := s.ResolveBillingExportIssue(ctx, ambiguous.TransactionID, "mark_repaired", "ops", "summary proved provider receipt", now); err != nil {
		t.Fatal(err)
	}

	rejected := UsageExportAttempt{Row: rejectedRow, TransactionID: "tx-reject", EventName: "egress_gib"}
	if err := s.MarkUsageAttempted(ctx, []UsageExportAttempt{rejected}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordUsageExportResult(ctx, nil, []UsageExportReject{{Attempt: rejected, Code: "parameter_invalid", Message: "bounded rejection"}}, now); err != nil {
		t.Fatal(err)
	}
	report, err := s.BillingExportReport(ctx, tenant.ID, window, now)
	if err != nil || len(report.Rows) != 2 {
		t.Fatalf("report=%+v err=%v", report, err)
	}
	if _, err := s.ResolveBillingExportIssue(ctx, rejected.TransactionID, "retry", "ops", "catalog fixed", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	report, err = s.BillingExportReport(ctx, tenant.ID, window, now)
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, row := range report.Rows {
		states[row.ServiceID] = row.State
	}
	if states["srv-ambiguity"] != "emitted" || states["srv-reject"] != "pending" {
		t.Fatalf("states=%v", states)
	}
	// A sibling replica can observe a duplicate response after this replica
	// stamps the deterministic event accepted. The stale reject must not reopen
	// an issue or overwrite the final emitted state.
	if err := s.RecordUsageExportResult(ctx, []UsageExportAttempt{rejected}, nil, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordUsageExportResult(ctx, nil, []UsageExportReject{{Attempt: rejected, Code: "duplicate_meter_event", Message: "already submitted"}}, now.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	report, err = s.BillingExportReport(ctx, tenant.ID, window, now)
	if err != nil {
		t.Fatal(err)
	}
	states = map[string]string{}
	for _, row := range report.Rows {
		states[row.ServiceID] = row.State
	}
	if states["srv-reject"] != "emitted" {
		t.Fatalf("state after stale reject=%q, want emitted", states["srv-reject"])
	}
	openIssues, err := s.ListBillingExportIssues(ctx, true, "", 100)
	if err != nil || len(openIssues) != 0 {
		t.Fatalf("open issues after stale reject=%+v err=%v", openIssues, err)
	}
	var auditCount int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE workspace_id=$1 AND verb='billing.ResolveExportIssue'`, tenant.ID).Scan(&auditCount); err != nil || auditCount != 2 {
		t.Fatalf("audit count=%d err=%v", auditCount, err)
	}
	stats, err = s.BillingExportStats(ctx, now.Add(-34*24*time.Hour), UsageSeal{Before: now.Add(-48 * time.Hour)}, now.Add(4*time.Minute), false)
	if err != nil || stats.RejectedRows != 0 || stats.AmbiguousRows != 0 {
		t.Fatalf("resolved issue stats=%+v err=%v", stats, err)
	}
}

// The outbox metrics' five answers (w22/106): only the rows the outbox read
// would select count as pending, payment method aside: sealed (by the 48-hour
// seal, or the fast seal for a fast kind), pending, at or above the floor, not
// held, in a workspace that is not excluded. The oldest of them sets the age.
// The open rejects and ambiguities count whatever the usage, and a withheld
// workspace is a card-less, non-comped one with such a row, counted only while
// a payment method is required. With nothing pending the read still answers
// one row: zeros beside the open issues. The rows a raised floor holds back
// are counted apart (w9-routine/165): the ones Stripe would still take, until
// they are written off.
func TestPGStoreBillingExportStatsCountOnlyWhatTheOutboxWouldSelect(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	// The pending rows go with their workspaces, so no later test's outbox
	// read or metrics count them.
	var ids []string
	t.Cleanup(func() { _, _ = s.Pool.Exec(ctx, `DELETE FROM tenants WHERE id = ANY($1)`, ids) })
	workspace := func(name string) string {
		t.Helper()
		tenant, err := s.CreateTenant(ctx, name, "hobby")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, tenant.ID)
		return tenant.ID
	}
	bound, cardless, mapped, comped, excluded := workspace("stats-bound"), workspace("stats-cardless"),
		workspace("stats-mapped"), workspace("stats-comped"), workspace("stats-excluded")
	unsealedOnly, emittedOnly := workspace("stats-unsealed"), workspace("stats-emitted")
	at := time.Now().UTC()
	if _, _, err := s.SetBillingException(ctx, comped, BillingComped, true, "ops", "test exemption", at); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetTenantBillingExcluded(ctx, excluded, true, "ops", at); err != nil {
		t.Fatal(err)
	}
	for _, m := range []BillingProviderMapping{
		{WorkspaceID: bound, CustomerID: "cus_stats_bound"},
		{WorkspaceID: mapped, CustomerID: "cus_stats_mapped"},
	} {
		if err := s.UpsertBillingProviderMapping(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetPaymentMethodBound(ctx, bound, at); err != nil {
		t.Fatal(err)
	}

	now := at.Truncate(time.Hour)
	floor := now.Add(-34 * 24 * time.Hour)
	seal := UsageSeal{
		Before:     now.Add(-48 * time.Hour),
		FastKinds:  []string{UsageKindAgentModelCostMicroUSD},
		FastBefore: now.Add(-65 * time.Minute),
		HoldKinds:  []string{UsageKindSandboxSnapshotGBSeconds},
	}
	row := func(workspaceID, kind string, ago time.Duration) HourlyRow {
		resourceKind, serviceID := ResourceKindService, "srv-"+workspaceID
		if kind == UsageKindAgentModelCostMicroUSD {
			resourceKind, serviceID = ResourceKindAgentSession, "ags-"+workspaceID
		}
		return HourlyRow{WorkspaceID: workspaceID, ServiceID: serviceID, Kind: kind, ResourceKind: resourceKind,
			WindowStart: now.Add(-ago), Quantity: 60}
	}
	const day = 24 * time.Hour
	oldest := row(bound, UsageKindInstanceSeconds, 10*day)
	emitted := []HourlyRow{
		row(bound, UsageKindInstanceSeconds, 20*day), // older than the oldest pending row
		row(emittedOnly, UsageKindInstanceSeconds, 3*day),
	}
	rejected := row(bound, UsageKindBuildSeconds, 5*day)
	ambiguous := row(bound, UsageKindEgressBytes, 6*day)
	rows := append([]HourlyRow{
		// Pending: six rows in four workspaces.
		oldest,
		row(bound, UsageKindInstanceSeconds, 3*day),
		row(bound, UsageKindAgentModelCostMicroUSD, 3*time.Hour), // fast-sealed
		row(cardless, UsageKindInstanceSeconds, 3*day),
		row(mapped, UsageKindInstanceSeconds, 3*day),
		row(comped, UsageKindInstanceSeconds, 3*day),
		// Not pending: below the floor, unsealed, not yet fast-sealed, held,
		// excluded, exported, rejected and ambiguous.
		row(bound, UsageKindInstanceSeconds, 40*day),
		row(bound, UsageKindInstanceSeconds, day),
		row(bound, UsageKindAgentModelCostMicroUSD, time.Hour),
		row(bound, UsageKindSandboxSnapshotGBSeconds, 4*day),
		row(excluded, UsageKindInstanceSeconds, 15*day),
		row(unsealedOnly, UsageKindInstanceSeconds, day),
		rejected, ambiguous,
	}, emitted...)
	if err := s.UpsertUsageRows(ctx, rows); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkUsageEmitted(ctx, emitted, at); err != nil {
		t.Fatal(err)
	}
	rejectAttempt := UsageExportAttempt{Row: rejected, TransactionID: "tx-stats-reject", EventName: "build_seconds"}
	ambiguousAttempt := UsageExportAttempt{Row: ambiguous, TransactionID: "tx-stats-ambiguous", EventName: "egress_gib"}
	if err := s.MarkUsageAttempted(ctx, []UsageExportAttempt{ambiguousAttempt}, at.Add(-25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := s.QuarantineOldUsageAttempts(ctx, at.Add(-24*time.Hour), at); err != nil || n != 1 {
		t.Fatalf("quarantined %d, %v, want the ambiguous row", n, err)
	}
	if err := s.MarkUsageAttempted(ctx, []UsageExportAttempt{rejectAttempt}, at); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordUsageExportResult(ctx, nil, []UsageExportReject{{Attempt: rejectAttempt, Code: "parameter_invalid", Message: "test"}}, at); err != nil {
		t.Fatal(err)
	}

	raised := now.Add(-60 * time.Hour)
	// The fast-sealed row, 3 hours old, is the oldest that ships before the
	// ceiling in every case that has pending rows.
	stats := func(pending int64, oldest time.Duration, withheld, belowFloor int64) BillingExportStats {
		return BillingExportStats{PendingRows: pending, OldestPendingAge: oldest, OldestEarlyPendingAge: 3 * time.Hour,
			RejectedRows: 1, AmbiguousRows: 1, WithheldWorkspaces: withheld, BelowFloorRows: belowFloor}
	}
	for _, c := range []struct {
		name                 string
		floor                time.Time
		requirePaymentMethod bool
		want                 BillingExportStats
	}{
		// The two card-less workspaces' rows wait for a card, not for the
		// export: they are withheld, not pending (w2/m1204).
		{"payment method required", floor, true, stats(4, now.Sub(oldest.WindowStart), 2, 0)},
		{"payment method not required", floor, false, stats(6, now.Sub(oldest.WindowStart), 0, 0)},
		// Below it: every pending row of the bound and the comped workspace that
		// is under 34 days old and of no held kind, sealed or not.
		{"nothing pending above the floor", now, true, BillingExportStats{RejectedRows: 1, AmbiguousRows: 1, BelowFloorRows: 6}},
		// A floor raised past every sealed row but the fast kind's.
		{"floor raised, payment method required", raised, true, stats(1, 3*time.Hour, 0, 3)},
		{"floor raised, payment method not required", raised, false, stats(1, 3*time.Hour, 0, 5)},
	} {
		got, err := s.BillingExportStats(ctx, c.floor, seal, now, c.requirePaymentMethod)
		if err != nil || got != c.want {
			t.Errorf("%s: stats = %+v, %v, want %+v", c.name, got, err, c.want)
		}
	}

	// A written-off row and an hour with no usage are not held back.
	for _, change := range []struct {
		set  string
		row  HourlyRow
		want int64
	}{
		{"unbilled = true", oldest, 2},
		{"quantity = 0", row(comped, UsageKindInstanceSeconds, 3*day), 1},
	} {
		if _, err := s.Pool.Exec(ctx, `UPDATE usage_hourly SET `+change.set+` WHERE service_id = $1 AND kind = $2 AND window_start = $3`,
			change.row.ServiceID, change.row.Kind, change.row.WindowStart); err != nil {
			t.Fatal(err)
		}
		if got, err := s.BillingExportStats(ctx, raised, seal, now, true); err != nil || got.BelowFloorRows != change.want {
			t.Errorf("after %s: %d rows below the floor, %v, want %d", change.set, got.BelowFloorRows, err, change.want)
		}
	}
	// A workspace that removed its card is withheld whatever the floor is.
	if _, err := s.Pool.Exec(ctx, `UPDATE billing_provider_mappings SET payment_method_locked_until = $2 WHERE workspace_id = $1`,
		bound, at.Add(day)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.BillingExportStats(ctx, raised, seal, now, true); err != nil || got.BelowFloorRows != 0 {
		t.Errorf("after the card was removed: %d rows below the floor, %v, want 0", got.BelowFloorRows, err)
	}
}

func TestListBillingProviderMappingsFiltersByLivemode(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	testTen, err := s.CreateTenant(ctx, "mode-test", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	liveTen, err := s.CreateTenant(ctx, "mode-live", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	subless, err := s.CreateTenant(ctx, "mode-subless", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []BillingProviderMapping{
		{WorkspaceID: testTen.ID, CustomerID: "cus_t", SubscriptionID: "sub_t", Livemode: false},
		{WorkspaceID: liveTen.ID, CustomerID: "cus_l", SubscriptionID: "sub_l", Livemode: true},
		{WorkspaceID: subless.ID, CustomerID: "cus_s", Livemode: true},
	} {
		if err := s.UpsertBillingProviderMapping(ctx, m); err != nil {
			t.Fatal(err)
		}
	}

	// The reconcile poll must only see mappings whose mode the provider's key
	// can retrieve — a test→live cutover's leftover test rows stay invisible
	// to a live poller (and vice versa), and sub-less rows never poll.
	live, err := s.ListBillingProviderMappings(ctx, true, 10)
	if err != nil || len(live) != 1 || live[0].WorkspaceID != liveTen.ID || !live[0].Livemode {
		t.Fatalf("live mappings = %+v err=%v, want only %s", live, err, liveTen.ID)
	}
	test, err := s.ListBillingProviderMappings(ctx, false, 10)
	if err != nil || len(test) != 1 || test[0].WorkspaceID != testTen.ID || test[0].Livemode {
		t.Fatalf("test mappings = %+v err=%v, want only %s", test, err, testTen.ID)
	}
}

// A workspace's deletion is what emits its final Stripe lifecycle event, so that
// event always arrives after the tenant row is gone. Recording it must report
// the workspace as gone — a plain error would make the webhook answer 5xx and
// Stripe retry the same doomed write for three days.
func TestPGStoreStripeBillingEventForDeletedWorkspaceReportsWorkspaceGone(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "deleted-mid-flight", "hobby")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	at := time.Date(2026, 9, 16, 23, 27, 33, 0, time.UTC)
	event := StripeBillingEvent{
		EventID: "evt_after_delete", EventType: "customer.subscription.deleted", WorkspaceID: tenant.ID,
		CustomerID: "cus_after_delete", SubscriptionID: "sub_after_delete", ObjectID: "sub_after_delete",
		ProviderCreatedAt: at, ReceivedAt: at.Add(time.Second),
		Outcome: BillingOutcomeFailure, Reason: "subscription_canceled",
	}
	if err := s.DeleteTenant(ctx, tenant.ID); err != nil {
		t.Fatalf("delete tenant: %v", err)
	}

	_, _, _, err = s.RecordStripeBillingEvent(ctx, event, time.Hour)
	if !errors.Is(err, ErrWorkspaceGone) {
		t.Fatalf("record for deleted workspace = %v, want ErrWorkspaceGone", err)
	}
}

// The gone-workspace translation must not swallow a real conflict: a workspace
// that still exists but whose event contradicts its recorded mapping is a
// genuine failure Stripe should retry.
func TestPGStoreStripeBillingEventConflictOnLiveWorkspaceStillFails(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "live-conflict", "hobby")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	at := time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)
	event := func(id, customer, subscription string) StripeBillingEvent {
		return StripeBillingEvent{
			EventID: id, EventType: "invoice.payment_failed", WorkspaceID: tenant.ID,
			CustomerID: customer, SubscriptionID: subscription, ObjectID: "in_conflict",
			ProviderCreatedAt: at, ReceivedAt: at.Add(time.Second),
			Outcome: BillingOutcomeFailure, Reason: "test",
		}
	}
	if _, _, _, err := s.RecordStripeBillingEvent(ctx, event("evt_bind", "cus_a", "sub_a"), time.Hour); err != nil {
		t.Fatalf("bind mapping: %v", err)
	}

	_, _, _, err = s.RecordStripeBillingEvent(ctx, event("evt_conflict", "cus_b", "sub_b"), time.Hour)
	if err == nil {
		t.Fatal("conflicting mapping on a live workspace = nil, want an error Stripe will retry")
	}
	if errors.Is(err, ErrWorkspaceGone) {
		t.Fatalf("conflicting mapping misreported as a deleted workspace: %v", err)
	}
}

// "Opened checkout" and "bound a card" must stay separable. EnsureContract mints
// the Stripe Subscription before the payment page renders, so a mapping with a
// live subscription_id proves only intent — reading it as payment state is what
// made twelve cardless workspaces look bound on 2026-09-16.
func TestPGStoreCheckoutStartIsRecordedSeparatelyFromBinding(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "checkout-intent", "hobby")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{
		WorkspaceID: tenant.ID, CustomerID: "cus_intent", SubscriptionID: "sub_intent", Livemode: true,
	}); err != nil {
		t.Fatalf("upsert mapping: %v", err)
	}
	first := time.Date(2026, 9, 16, 9, 28, 12, 0, time.UTC)

	if err := s.MarkCheckoutStarted(ctx, tenant.ID, first); err != nil {
		t.Fatalf("mark checkout started: %v", err)
	}

	// A subscription plus a started checkout is still NOT a bound payment method.
	bound, err := s.PaymentMethodBound(ctx, tenant.ID)
	if err != nil || bound {
		t.Fatalf("PaymentMethodBound after checkout start = %v (err %v), want false", bound, err)
	}
	eligibility, err := s.PaymentEligibility(ctx, tenant.ID)
	if err != nil || eligibility.AllowsPaidIntent() {
		t.Fatalf("PaymentEligibility after checkout start = %+v (err %v), want not allowed", eligibility, err)
	}

	// Monotonic: a second checkout keeps the first attempt's timestamp.
	if err := s.MarkCheckoutStarted(ctx, tenant.ID, first.Add(time.Hour)); err != nil {
		t.Fatalf("mark checkout started again: %v", err)
	}
	var started time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT checkout_started_at FROM billing_provider_mappings WHERE workspace_id=$1`, tenant.ID).Scan(&started); err != nil {
		t.Fatalf("read checkout_started_at: %v", err)
	}
	if !started.Equal(first) {
		t.Fatalf("checkout_started_at = %s, want the first attempt %s", started, first)
	}

	// Binding is a separate fact and does not disturb the intent timestamp.
	boundAt := first.Add(2 * time.Minute)
	if err := s.SetPaymentMethodBound(ctx, tenant.ID, boundAt); err != nil {
		t.Fatalf("set bound: %v", err)
	}
	bound, err = s.PaymentMethodBound(ctx, tenant.ID)
	if err != nil || !bound {
		t.Fatalf("PaymentMethodBound after binding = %v (err %v), want true", bound, err)
	}
	if err := s.Pool.QueryRow(ctx, `SELECT checkout_started_at FROM billing_provider_mappings WHERE workspace_id=$1`, tenant.ID).Scan(&started); err != nil {
		t.Fatalf("re-read checkout_started_at: %v", err)
	}
	if !started.Equal(first) {
		t.Fatalf("binding moved checkout_started_at to %s, want %s", started, first)
	}
}

// Every workspace must land in the analytics audience dimension at birth. It was
// an opt-in override nobody used — 1 of 31 workspaces classified on 2026-09-16 —
// which made every audience-grouped read meaningless. The trigger is the guard:
// tenants are created down three separate paths and a fourth must not reopen it.
func TestPGStoreNewWorkspacesAreClassifiedForAnalytics(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "audience-default", "hobby")
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}

	var audience string
	if err := s.Pool.QueryRow(ctx,
		`SELECT audience FROM product_analytics_audiences WHERE workspace_id=$1`, tenant.ID).Scan(&audience); err != nil {
		t.Fatalf("new workspace has no audience row: %v", err)
	}
	if audience != "customer" {
		t.Fatalf("default audience = %q, want customer", audience)
	}

	// Reclassification stays a plain update — the trigger only supplies a default.
	if _, err := s.Pool.Exec(ctx,
		`UPDATE product_analytics_audiences SET audience='qa' WHERE workspace_id=$1`, tenant.ID); err != nil {
		t.Fatalf("reclassify: %v", err)
	}
	if err := s.Pool.QueryRow(ctx,
		`SELECT audience FROM product_analytics_audiences WHERE workspace_id=$1`, tenant.ID).Scan(&audience); err != nil {
		t.Fatalf("re-read audience: %v", err)
	}
	if audience != "qa" {
		t.Fatalf("reclassified audience = %q, want qa", audience)
	}

	// No workspace may be left out of the dimension.
	var unclassified int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM tenants t
        LEFT JOIN product_analytics_audiences a ON a.workspace_id=t.id
        WHERE a.workspace_id IS NULL`).Scan(&unclassified); err != nil {
		t.Fatalf("count unclassified: %v", err)
	}
	if unclassified != 0 {
		t.Fatalf("%d workspaces have no audience row, want 0", unclassified)
	}
}

// The abandoned-checkout reclaimer may only ever claim unbound,
// non-comped, same-mode mappings outside the Checkout horizon; a claim hides
// the row for a day; and the delete re-checks the binding so a card bound
// between claim and delete keeps its mapping.
func TestPGStoreClaimUnboundBillingCustomers(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	mk := func(name string, customer string, livemode bool) string {
		t.Helper()
		tenant, err := s.CreateTenant(ctx, name, "hobby")
		if err != nil {
			t.Fatalf("create tenant %s: %v", name, err)
		}
		if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{WorkspaceID: tenant.ID, CustomerID: customer, Livemode: livemode}); err != nil {
			t.Fatalf("upsert mapping %s: %v", name, err)
		}
		return tenant.ID
	}
	abandoned := mk("abandoned", "cus_abandoned", false)
	bound := mk("bound", "cus_bound", false)
	comped := mk("comped", "cus_comped", false)
	recent := mk("recent", "cus_recent", false)
	otherMode := mk("live", "cus_live", true)
	staleCheckout := mk("stale-checkout", "cus_stale", false)

	if err := s.SetPaymentMethodBound(ctx, bound, time.Now()); err != nil {
		t.Fatalf("bind: %v", err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE tenants SET billing_comped=true WHERE id=$1`, comped); err != nil {
		t.Fatalf("comp: %v", err)
	}
	if err := s.MarkCheckoutStarted(ctx, recent, time.Now().Add(-time.Hour)); err != nil {
		t.Fatalf("recent checkout: %v", err)
	}
	if err := s.MarkCheckoutStarted(ctx, staleCheckout, time.Now().Add(-48*time.Hour)); err != nil {
		t.Fatalf("stale checkout: %v", err)
	}

	got, err := s.ClaimUnboundBillingCustomers(ctx, false, 24*time.Hour, 10)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	claimed := map[string]string{}
	for _, m := range got {
		claimed[m.WorkspaceID] = m.CustomerID
	}
	if len(claimed) != 2 || claimed[abandoned] != "cus_abandoned" || claimed[staleCheckout] != "cus_stale" {
		t.Fatalf("claimed = %v, want only abandoned + stale-checkout (bound=%s comped=%s recent=%s live=%s excluded)", claimed, bound, comped, recent, otherMode)
	}
	again, err := s.ClaimUnboundBillingCustomers(ctx, false, 24*time.Hour, 10)
	if err != nil || len(again) != 0 {
		t.Fatalf("re-claim within a day = %v (err %v), want none", again, err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE billing_provider_mappings SET reclaim_checked_at = now() - interval '25 hours' WHERE workspace_id=$1`, abandoned); err != nil {
		t.Fatal(err)
	}
	if again, err = s.ClaimUnboundBillingCustomers(ctx, false, 24*time.Hour, 10); err != nil || len(again) != 1 || again[0].WorkspaceID != abandoned {
		t.Fatalf("re-claim after a day = %v (err %v), want abandoned", again, err)
	}

	// A card bound after the claim survives the reclaimer's delete.
	if err := s.SetPaymentMethodBound(ctx, staleCheckout, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUnboundBillingProviderMapping(ctx, staleCheckout, "cus_stale"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.BillingCustomerID(ctx, staleCheckout, false); err != nil || !found {
		t.Fatalf("bound mapping deleted (found=%t err=%v)", found, err)
	}
	if err := s.DeleteUnboundBillingProviderMapping(ctx, abandoned, "cus_abandoned"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.BillingCustomerID(ctx, abandoned, false); err != nil || found {
		t.Fatalf("reclaimed mapping survived (found=%t err=%v)", found, err)
	}
	// Mode-scoped read: the live mapping is invisible to a test-mode client.
	if _, found, err := s.BillingCustomerID(ctx, otherMode, false); err != nil || found {
		t.Fatalf("cross-mode BillingCustomerID found=%t err=%v", found, err)
	}
	if id, found, err := s.BillingCustomerID(ctx, otherMode, true); err != nil || !found || id != "cus_live" {
		t.Fatalf("same-mode BillingCustomerID = %q/%t err=%v", id, found, err)
	}
}

// TestPGStoreBillingNotificationRecordsReachedOwnersAndCapsAttempts (w5/m136):
// a notice remembers the owners it reached across claims, recording one twice
// keeps one entry, and a notice that used its attempts is never claimed again.
func TestPGStoreBillingNotificationRecordsReachedOwnersAndCapsAttempts(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "notice-owners", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 8, 0, 0, 0, 0, time.UTC)
	if _, err := s.Pool.Exec(ctx, `INSERT INTO billing_notifications (workspace_id,transition_version,status,next_attempt_at)
		VALUES ($1,1,$2,$3)`, tenant.ID, BillingGrace, now); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.ClaimBillingNotifications(ctx, now, time.Minute, 10)
	if err != nil || len(claimed) != 1 || len(claimed[0].MailedTo) != 0 {
		t.Fatalf("first claim = %+v (err %v), want the notice with nobody reached", claimed, err)
	}
	for _, subject := range []string{"owner-a", "owner-a", "owner-b"} {
		if err := s.RecordBillingNotificationMailed(ctx, tenant.ID, 1, subject); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.FailBillingNotification(ctx, tenant.ID, 1, "owner-c failed", now); err != nil {
		t.Fatal(err)
	}
	claimed, err = s.ClaimBillingNotifications(ctx, now, time.Minute, 10)
	if err != nil || len(claimed) != 1 || !slices.Equal(claimed[0].MailedTo, []string{"owner-a", "owner-b"}) {
		t.Fatalf("retry claim = %+v (err %v), want owner-a and owner-b recorded once each", claimed, err)
	}

	if _, err := s.Pool.Exec(ctx, `UPDATE billing_notifications SET attempt_count=$2, claimed_until=NULL WHERE workspace_id=$1`, tenant.ID, MaxBillingNotificationAttempts); err != nil {
		t.Fatal(err)
	}
	if claimed, err := s.ClaimBillingNotifications(ctx, now, time.Minute, 10); err != nil || len(claimed) != 0 {
		t.Fatalf("claim at the attempt cap = %+v (err %v), want nothing", claimed, err)
	}
	// The last attempt's failure parks the notice past every claim scan.
	if err := s.FailBillingNotification(ctx, tenant.ID, 1, "still failing", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var parked bool
	if err := s.Pool.QueryRow(ctx, `SELECT next_attempt_at = 'infinity' FROM billing_notifications WHERE workspace_id=$1`, tenant.ID).Scan(&parked); err != nil || !parked {
		t.Fatalf("an exhausted notice's next attempt is at infinity = %v (err %v), want it parked", parked, err)
	}
}

// A lifecycle row can outlive its provider mapping; completing it must not
// fail on the missing row (w21/m336).
func TestPGStoreBillingCompletionWithoutProviderMapping(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "billing-unmapped", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)
	event := func(id, outcome string, at time.Time) StripeBillingEvent {
		return StripeBillingEvent{
			EventID: id, EventType: "billing.test", WorkspaceID: tenant.ID,
			CustomerID: "cus_test_unmapped", SubscriptionID: "sub_test_unmapped", ObjectID: "in_test_unmapped",
			Livemode: true, ProviderCreatedAt: at, ReceivedAt: at, Outcome: outcome, Reason: "unmapped_test",
		}
	}
	dropMapping := func() {
		t.Helper()
		if _, err := s.Pool.Exec(ctx, `DELETE FROM billing_provider_mappings WHERE workspace_id=$1`, tenant.ID); err != nil {
			t.Fatal(err)
		}
	}
	count := func(query string, args ...any) int {
		t.Helper()
		var n int
		if err := s.Pool.QueryRow(ctx, query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if _, _, _, err := s.RecordStripeBillingEvent(ctx, event("evt_unmapped_fail", BillingOutcomeFailure, base), time.Hour); err != nil {
		t.Fatal(err)
	}
	claim, ok, err := s.ClaimDueBillingLifecycle(ctx, base.Add(2*time.Hour), time.Minute)
	if err != nil || !ok || claim.Status != BillingEnforcing {
		t.Fatalf("enforcement claim = %+v ok=%v err=%v", claim, ok, err)
	}
	dropMapping()
	enforced, err := s.CompleteBillingLifecycleWork(ctx, tenant.ID, claim.TransitionVersion, BillingEnforced, base.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("completing an enforcing row with no provider mapping: %v", err)
	}
	if enforced.Status != BillingEnforced || enforced.AttemptCount != 0 || enforced.ClaimedUntil != nil {
		t.Fatalf("completed row = %+v, want enforced with the attempt count and lease cleared", enforced)
	}
	if n := count(`SELECT count(*) FROM audit_events WHERE workspace_id=$1 AND verb=$2`, tenant.ID, core.AuditVerbBillingEnforced); n != 1 {
		t.Fatalf("enforcement audit rows = %d, want 1", n)
	}
	if n := count(`SELECT count(*) FROM billing_notifications WHERE workspace_id=$1 AND status=$2`, tenant.ID, BillingEnforced); n != 1 {
		t.Fatalf("enforced notices without a mapping = %d, want 1 (the owners are still told)", n)
	}

	// A payment re-creates the mapping; the recovering row loses it again.
	if _, _, _, err := s.RecordStripeBillingEvent(ctx, event("evt_unmapped_paid", BillingOutcomeSuccess, base.Add(3*time.Hour)), time.Hour); err != nil {
		t.Fatal(err)
	}
	recovery, ok, err := s.ClaimDueBillingLifecycle(ctx, base.Add(3*time.Hour), time.Minute)
	if err != nil || !ok || recovery.Status != BillingRecovering {
		t.Fatalf("recovery claim = %+v ok=%v err=%v", recovery, ok, err)
	}
	dropMapping()
	healthy, err := s.CompleteBillingLifecycleWork(ctx, tenant.ID, recovery.TransitionVersion, BillingHealthy, base.Add(3*time.Hour))
	if err != nil {
		t.Fatalf("completing a recovering row with no provider mapping: %v", err)
	}
	if healthy.Status != BillingHealthy {
		t.Fatalf("recovered row = %+v, want healthy", healthy)
	}
	if n := count(`SELECT count(*) FROM audit_events WHERE workspace_id=$1 AND verb=$2`, tenant.ID, core.AuditVerbBillingRecovered); n != 1 {
		t.Fatalf("recovery audit rows = %d, want 1", n)
	}
	if n := count(`SELECT count(*) FROM billing_notifications WHERE workspace_id=$1 AND status=$2`, tenant.ID, BillingHealthy); n != 1 {
		t.Fatalf("healthy notices without a mapping = %d, want 1", n)
	}
}

// A notice records no Stripe mode, with a mapping or without one: the mail
// labels the platform's configured mode when it is sent, and a mode the store
// guessed from the mapping (or from its absence, which read as test mode and
// mailed production's owners "Stripe Test Mode") is exactly what w21/104 removed.
func TestPGStoreBillingNoticeRecordsNoStripeMode(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	base := time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)
	for _, mapped := range []bool{true, false} {
		tenant, err := s.CreateTenant(ctx, fmt.Sprintf("billing-no-mode-%t", mapped), "hobby")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := s.RecordStripeBillingEvent(ctx, StripeBillingEvent{
			EventID: "evt_no_mode_" + tenant.ID, EventType: "billing.test", WorkspaceID: tenant.ID,
			CustomerID: "cus_test_" + tenant.ID, SubscriptionID: "sub_test_" + tenant.ID, ObjectID: "in_test_no_mode",
			Livemode: true, ProviderCreatedAt: base, ReceivedAt: base, Outcome: BillingOutcomeFailure, Reason: "no_mode_test",
		}, time.Hour); err != nil {
			t.Fatal(err)
		}
		claim, ok, err := s.ClaimDueBillingLifecycle(ctx, base.Add(2*time.Hour), time.Minute)
		if err != nil || !ok {
			t.Fatalf("claim = %+v ok=%v err=%v", claim, ok, err)
		}
		if !mapped {
			if _, err := s.Pool.Exec(ctx, `DELETE FROM billing_provider_mappings WHERE workspace_id=$1`, tenant.ID); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.CompleteBillingLifecycleWork(ctx, tenant.ID, claim.TransitionVersion, BillingEnforced, base.Add(2*time.Hour)); err != nil {
			t.Fatal(err)
		}
		var recorded int
		if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM billing_notifications WHERE workspace_id=$1 AND livemode IS NOT NULL`, tenant.ID).Scan(&recorded); err != nil || recorded != 0 {
			t.Fatalf("mapped=%t: notices that recorded a Stripe mode = %d (err %v), want 0", mapped, recorded, err)
		}
	}
}

// w21/104: the healthy notice of an operator-driven recovery says what the
// recovery did. A workspace that never bound a payment method and that billing
// never suspended a resource of (the 11 cardless workspaces w21/098 put in
// grace) has nothing to restore, so its notice carries BillingReasonNothingRestored
// and the sender retracts the earlier notices without claiming a payment or a
// restore. A payment's recovery, and an operator's recovery of a workspace that
// paid or had a resource suspended, keep the reason they always had ("").
func TestPGStoreRecoveryNoticeSaysWhatTheRecoveryRestored(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	base := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	n := 0
	// enforced returns a workspace the dunning worker enforced, with a mapping
	// that holds no payment method unless bound is set.
	enforced := func(t *testing.T, bound bool) Tenant {
		t.Helper()
		n++
		tenant, err := s.CreateTenant(ctx, fmt.Sprintf("recovery-notice-%d", n), "hobby")
		if err != nil {
			t.Fatal(err)
		}
		event := func(id, outcome string, at time.Time) StripeBillingEvent {
			return StripeBillingEvent{
				EventID: id + tenant.ID, EventType: "billing.test", WorkspaceID: tenant.ID,
				CustomerID: "cus_test_" + tenant.ID, SubscriptionID: "sub_test_" + tenant.ID, ObjectID: "in_test_" + tenant.ID,
				Livemode: true, ProviderCreatedAt: at, ReceivedAt: at, Outcome: outcome, Reason: "recovery_notice_test",
			}
		}
		if _, _, _, err := s.RecordStripeBillingEvent(ctx, event("evt_fail_", BillingOutcomeFailure, base), time.Hour); err != nil {
			t.Fatal(err)
		}
		if bound {
			if err := s.SetPaymentMethodBound(ctx, tenant.ID, base.Add(-time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
		claim, ok, err := s.ClaimDueBillingLifecycle(ctx, base.Add(2*time.Hour), time.Minute)
		if err != nil || !ok || claim.Status != BillingEnforcing {
			t.Fatalf("enforcement claim = %+v ok=%v err=%v", claim, ok, err)
		}
		if st, err := s.CompleteBillingLifecycleWork(ctx, tenant.ID, claim.TransitionVersion, BillingEnforced, base.Add(2*time.Hour)); err != nil || st.Status != BillingEnforced {
			t.Fatalf("enforce = %+v err=%v", st, err)
		}
		return tenant
	}
	// healthyReason completes the recovering row the worker would claim and
	// returns the reason its one healthy notice carries.
	healthyReason := func(t *testing.T, tenant Tenant) string {
		t.Helper()
		at := base.Add(3 * time.Hour)
		claim, ok, err := s.ClaimDueBillingLifecycle(ctx, at, time.Minute)
		if err != nil || !ok || claim.WorkspaceID != tenant.ID || claim.Status != BillingRecovering {
			t.Fatalf("recovery claim = %+v ok=%v err=%v", claim, ok, err)
		}
		healthy, err := s.CompleteBillingLifecycleWork(ctx, tenant.ID, claim.TransitionVersion, claim.RecoveryTarget, at)
		if err != nil || healthy.Status != BillingHealthy || healthy.Reason != "" {
			t.Fatalf("recovered = %+v err=%v, want healthy with no reason on the row", healthy, err)
		}
		var reasons []string
		rows, err := s.Pool.Query(ctx, `SELECT reason FROM billing_notifications WHERE workspace_id=$1 AND status=$2`, tenant.ID, BillingHealthy)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var r string
			if err := rows.Scan(&r); err != nil {
				t.Fatal(err)
			}
			reasons = append(reasons, r)
		}
		if len(reasons) != 1 {
			t.Fatalf("healthy notices = %v, want exactly one", reasons)
		}
		var audits int
		if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE workspace_id=$1 AND verb=$2`, tenant.ID, core.AuditVerbBillingRecovered).Scan(&audits); err != nil || audits != 1 {
			t.Fatalf("recovery audit rows = %d (err %v), want 1: the transition is recorded whatever the notice says", audits, err)
		}
		return reasons[0]
	}
	forceRecovery := func(t *testing.T, tenant Tenant) {
		t.Helper()
		if st, err := s.ForceBillingRecovery(ctx, tenant.ID, "ops", "billing error", base.Add(3*time.Hour)); err != nil || st.Status != BillingRecovering {
			t.Fatalf("force recovery = %+v err=%v", st, err)
		}
	}

	t.Run("operator recovery of a cardless workspace billing never suspended anything of", func(t *testing.T) {
		tenant := enforced(t, false)
		forceRecovery(t, tenant)
		if got := healthyReason(t, tenant); got != BillingReasonNothingRestored {
			t.Fatalf("notice reason = %q, want %q", got, BillingReasonNothingRestored)
		}
	})
	t.Run("the same with no provider mapping at all, as the 11 workspaces were", func(t *testing.T) {
		tenant := enforced(t, false)
		if _, err := s.Pool.Exec(ctx, `DELETE FROM billing_provider_mappings WHERE workspace_id=$1`, tenant.ID); err != nil {
			t.Fatal(err)
		}
		forceRecovery(t, tenant)
		if got := healthyReason(t, tenant); got != BillingReasonNothingRestored {
			t.Fatalf("notice reason = %q, want %q", got, BillingReasonNothingRestored)
		}
	})
	t.Run("operator recovery of a workspace whose suspended resource billing restored", func(t *testing.T) {
		tenant := enforced(t, false)
		if _, err := s.EnsureBillingEnforcement(ctx, BillingEnforcement{WorkspaceID: tenant.ID, ResourceKind: ResourceKindService, ResourceName: "web", MarkerID: "marker"}); err != nil {
			t.Fatal(err)
		}
		if err := s.MarkBillingEnforcementRecovered(ctx, tenant.ID, ResourceKindService, "web", base.Add(3*time.Hour)); err != nil {
			t.Fatal(err)
		}
		forceRecovery(t, tenant)
		if got := healthyReason(t, tenant); got != "" {
			t.Fatalf("notice reason = %q, want the restore wording kept", got)
		}
	})
	t.Run("operator recovery of a workspace with a bound payment method", func(t *testing.T) {
		tenant := enforced(t, true)
		forceRecovery(t, tenant)
		if got := healthyReason(t, tenant); got != "" {
			t.Fatalf("notice reason = %q, want the recovery wording kept", got)
		}
	})
	t.Run("a payment's recovery of a cardless workspace keeps its wording", func(t *testing.T) {
		tenant := enforced(t, false)
		paid := StripeBillingEvent{
			EventID: "evt_paid_" + tenant.ID, EventType: "billing.test", WorkspaceID: tenant.ID,
			CustomerID: "cus_test_" + tenant.ID, SubscriptionID: "sub_test_" + tenant.ID, ObjectID: "in_test_" + tenant.ID,
			Livemode: true, ProviderCreatedAt: base.Add(3 * time.Hour), ReceivedAt: base.Add(3 * time.Hour), Outcome: BillingOutcomeSuccess, Reason: "recovery_notice_test",
		}
		if st, _, _, err := s.RecordStripeBillingEvent(ctx, paid, time.Hour); err != nil || st.Status != BillingRecovering || st.Reason != "payment_recovered" {
			t.Fatalf("payment event = %+v err=%v, want recovering for payment_recovered", st, err)
		}
		if got := healthyReason(t, tenant); got != "" {
			t.Fatalf("notice reason = %q, want a payment recovery's wording kept", got)
		}
	})
	t.Run("a payment during grace keeps its wording", func(t *testing.T) {
		n++
		tenant, err := s.CreateTenant(ctx, fmt.Sprintf("recovery-notice-%d", n), "hobby")
		if err != nil {
			t.Fatal(err)
		}
		event := func(id, outcome string, at time.Time) StripeBillingEvent {
			return StripeBillingEvent{
				EventID: id + tenant.ID, EventType: "billing.test", WorkspaceID: tenant.ID,
				CustomerID: "cus_test_" + tenant.ID, SubscriptionID: "sub_test_" + tenant.ID, ObjectID: "in_test_" + tenant.ID,
				Livemode: true, ProviderCreatedAt: at, ReceivedAt: at, Outcome: outcome, Reason: "recovery_notice_test",
			}
		}
		for _, e := range []StripeBillingEvent{event("evt_f_", BillingOutcomeFailure, base), event("evt_p_", BillingOutcomeSuccess, base.Add(time.Minute))} {
			if _, _, _, err := s.RecordStripeBillingEvent(ctx, e, time.Hour); err != nil {
				t.Fatal(err)
			}
		}
		var reason string
		if err := s.Pool.QueryRow(ctx, `SELECT reason FROM billing_notifications WHERE workspace_id=$1 AND status=$2`, tenant.ID, BillingHealthy).Scan(&reason); err != nil || reason != "" {
			t.Fatalf("healthy notice reason = %q (err %v), want a payment's wording kept", reason, err)
		}
	})
	t.Run("operator recovery of a workspace still in grace", func(t *testing.T) {
		n++
		tenant, err := s.CreateTenant(ctx, fmt.Sprintf("recovery-notice-%d", n), "hobby")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := s.RecordStripeBillingEvent(ctx, StripeBillingEvent{
			EventID: "evt_grace_" + tenant.ID, EventType: "billing.test", WorkspaceID: tenant.ID,
			CustomerID: "cus_test_" + tenant.ID, SubscriptionID: "sub_test_" + tenant.ID, ObjectID: "in_test_" + tenant.ID,
			Livemode: true, ProviderCreatedAt: base, ReceivedAt: base, Outcome: BillingOutcomeFailure, Reason: "recovery_notice_test",
		}, 24*time.Hour); err != nil {
			t.Fatal(err)
		}
		forceRecovery(t, tenant)
		if got := healthyReason(t, tenant); got != BillingReasonNothingRestored {
			t.Fatalf("notice reason = %q, want %q", got, BillingReasonNothingRestored)
		}
	})
	t.Run("removing an exclusion from a cardless workspace", func(t *testing.T) {
		n++
		tenant, err := s.CreateTenant(ctx, fmt.Sprintf("recovery-notice-%d", n), "hobby")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.SetBillingException(ctx, tenant.ID, BillingExcluded, true, "ops", "internal", base); err != nil {
			t.Fatal(err)
		}
		if _, st, err := s.SetBillingException(ctx, tenant.ID, BillingExcluded, false, "ops", "no longer internal", base.Add(time.Hour)); err != nil || st.Status != BillingHealthy {
			t.Fatalf("include = %+v err=%v", st, err)
		}
		var reason string
		if err := s.Pool.QueryRow(ctx, `SELECT reason FROM billing_notifications WHERE workspace_id=$1 AND status=$2`, tenant.ID, BillingHealthy).Scan(&reason); err != nil || reason != BillingReasonNothingRestored {
			t.Fatalf("healthy notice reason = %q (err %v), want %q", reason, err, BillingReasonNothingRestored)
		}
	})
}

// MarkBillingSettling excuses only a subscription_past_due observed before
// its expiry: a past_due after it, and any invoice failure during it, still
// open the grace period. An excused event is left unapplied, so the same
// observation replayed after the mark expires counts.
func TestPGStoreSettlingMarkExcusesOnlyTheSettlesPastDue(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	base := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	newTenant := func(name string) string {
		tenant, err := s.CreateTenant(ctx, name, "pro")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.MarkBillingSettling(ctx, tenant.ID, base.Add(10*time.Minute)); err != nil {
			t.Fatal(err)
		}
		// A shorter later mark never shortens the first.
		if err := s.MarkBillingSettling(ctx, tenant.ID, base.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		return tenant.ID
	}
	event := func(ws, id, reason string, at time.Time) StripeBillingEvent {
		return StripeBillingEvent{EventID: id, EventType: "customer.subscription.updated", WorkspaceID: ws,
			CustomerID: "cus_" + ws, SubscriptionID: "sub_" + ws, ObjectID: "sub_" + ws,
			ProviderCreatedAt: at, ReceivedAt: at, Outcome: BillingOutcomeFailure, Reason: reason}
	}

	settling := newTenant("settling")
	state, inserted, changed, err := s.RecordStripeBillingEvent(ctx, event(settling, "evt_pd_1", BillingReasonSubscriptionPastDue, base.Add(5*time.Minute)), time.Hour)
	if err != nil || !inserted || changed || state.Status != BillingHealthy {
		t.Fatalf("past_due inside the mark = %+v inserted=%v changed=%v err=%v, want healthy", state, inserted, changed, err)
	}
	failed := event(settling, "evt_failed_1", "payment_failed", base.Add(6*time.Minute))
	failed.EventType = "invoice.payment_failed"
	if state, _, _, err = s.RecordStripeBillingEvent(ctx, failed, time.Hour); err != nil || state.Status != BillingGrace {
		t.Fatalf("a failed invoice inside the mark = %+v err=%v, want grace", state, err)
	}

	expired := newTenant("expired")
	pastDue := event(expired, "evt_pd_2", BillingReasonSubscriptionPastDue, base.Add(5*time.Minute))
	if state, _, _, err = s.RecordStripeBillingEvent(ctx, pastDue, time.Hour); err != nil || state.Status != BillingHealthy {
		t.Fatalf("past_due inside the mark = %+v err=%v, want healthy", state, err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE billing_lifecycles SET settling_until=$2 WHERE workspace_id=$1`, expired, base); err != nil {
		t.Fatal(err)
	}
	if state, _, _, err = s.RecordStripeBillingEvent(ctx, pastDue, time.Hour); err != nil || state.Status != BillingGrace {
		t.Fatalf("the same past_due replayed after the mark expired = %+v err=%v, want grace", state, err)
	}
	if state, _, _, err = s.RecordStripeBillingEvent(ctx, event(newTenant("late"), "evt_pd_3", BillingReasonSubscriptionPastDue, base.Add(11*time.Minute)), time.Hour); err != nil || state.Status != BillingGrace {
		t.Fatalf("past_due after the mark = %+v err=%v, want grace", state, err)
	}
}

// The reclaimer cancels a cardless workspace's Subscription itself, and the
// resulting customer.subscription.deleted is no payment failure: 11 workspaces
// that never owed anything were put in grace, enforced and mailed for it
// (w21/098). A cancellation still enters grace when the workspace holds a card
// (the marker is stamped by checkout.session.completed), and when Stripe
// itself ended the Subscription after a failed collection, whatever the marker.
func TestPGStoreSubscriptionCancellationOpensGraceOnlyForAPaymentFailure(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	base := time.Date(2026, 10, 3, 7, 2, 41, 0, time.UTC)
	for _, tc := range []struct {
		name             string
		bound            bool
		collectionFailed bool
		reason           string
		wantGrace        bool
	}{
		{name: "reclaimer cancels a cardless workspace", reason: BillingReasonSubscriptionCanceled},
		{name: "a card-bound workspace's cancellation", bound: true, reason: BillingReasonSubscriptionCanceled, wantGrace: true},
		{name: "Stripe cancels a cardless workspace after failed collection", collectionFailed: true, reason: BillingReasonSubscriptionCanceled, wantGrace: true},
		{name: "Stripe cancels a card-bound workspace after failed collection", bound: true, collectionFailed: true, reason: BillingReasonSubscriptionCanceled, wantGrace: true},
		{name: "a cardless workspace's other failures", reason: "subscription_unpaid", wantGrace: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tenant, err := s.CreateTenant(ctx, "cancel-"+time.Now().Format("150405.000000000"), "hobby")
			if err != nil {
				t.Fatal(err)
			}
			if err := s.UpsertBillingProviderMapping(ctx, BillingProviderMapping{WorkspaceID: tenant.ID, CustomerID: "cus_" + tenant.ID, SubscriptionID: "sub_" + tenant.ID}); err != nil {
				t.Fatal(err)
			}
			if tc.bound {
				if err := s.SetPaymentMethodBound(ctx, tenant.ID, base.Add(-time.Hour)); err != nil {
					t.Fatal(err)
				}
			}
			state, inserted, changed, err := s.RecordStripeBillingEvent(ctx, StripeBillingEvent{
				EventID: "evt_cancel_" + tenant.ID, EventType: "customer.subscription.deleted", WorkspaceID: tenant.ID,
				CustomerID: "cus_" + tenant.ID, SubscriptionID: "sub_" + tenant.ID, ObjectID: "sub_" + tenant.ID,
				ProviderCreatedAt: base, ReceivedAt: base.Add(time.Second),
				Outcome: BillingOutcomeFailure, Reason: tc.reason, CollectionFailed: tc.collectionFailed,
			}, 7*24*time.Hour)
			if err != nil || !inserted {
				t.Fatalf("record = state %+v inserted=%v err=%v", state, inserted, err)
			}
			var notices, applied int
			if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM billing_notifications WHERE workspace_id=$1`, tenant.ID).Scan(&notices); err != nil {
				t.Fatal(err)
			}
			if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM stripe_billing_events WHERE workspace_id=$1 AND applied_at IS NOT NULL`, tenant.ID).Scan(&applied); err != nil {
				t.Fatal(err)
			}
			if applied != 1 {
				t.Fatalf("the event is retained and stamped applied %d times, want 1", applied)
			}
			if tc.wantGrace {
				if !changed || state.Status != BillingGrace || state.GraceDeadline == nil || !state.GraceDeadline.Equal(base.Add(7*24*time.Hour)) || notices != 1 {
					t.Fatalf("a payment failure: state %+v changed=%v notices=%d, want grace with a notice", state, changed, notices)
				}
				return
			}
			if changed || state.Status != BillingHealthy || state.GraceDeadline != nil || state.TransitionVersion != 0 || state.SourceEventID != "" || notices != 0 {
				t.Fatalf("a cancellation that is no failure: state %+v changed=%v notices=%d, want healthy, untouched, no notice", state, changed, notices)
			}
			// Replaying it (a second delivery, or a poll of the same state) stays a no-op.
			if state, _, changed, err = s.RecordStripeBillingEvent(ctx, StripeBillingEvent{
				EventID: "evt_cancel_" + tenant.ID, EventType: "customer.subscription.deleted", WorkspaceID: tenant.ID,
				CustomerID: "cus_" + tenant.ID, SubscriptionID: "sub_" + tenant.ID, ObjectID: "sub_" + tenant.ID,
				ProviderCreatedAt: base, ReceivedAt: base.Add(time.Second),
				Outcome: BillingOutcomeFailure, Reason: tc.reason,
			}, 7*24*time.Hour); err != nil || changed || state.Status != BillingHealthy {
				t.Fatalf("replay = state %+v changed=%v err=%v", state, changed, err)
			}
		})
	}
}
