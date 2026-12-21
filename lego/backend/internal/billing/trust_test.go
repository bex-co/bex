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

package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	stripe "github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

type fakeCharges map[string]string

func (f fakeCharges) DisputedChargeCustomer(_ context.Context, chargeID string) (string, error) {
	return f[chargeID], nil
}

func trustInvoice(workspaceID, invoiceID string, amountCents int64, reason string, paidAt time.Time) string {
	return fmt.Sprintf(`{"id":%q,"object":"invoice","livemode":false,"customer":"cus_x","amount_paid":%d,"billing_reason":%q,`+
		`"status_transitions":{"paid_at":%d},"parent":{"type":"subscription_details","subscription_details":`+
		`{"subscription":"sub_x","metadata":{"bex_workspace":%q,"bex_billing_contract":"true"}}}}`,
		invoiceID, amountCents, reason, paidAt.Unix(), workspaceID)
}

func trustEvent(id string, eventType stripe.EventType, at time.Time, object string) *stripe.Event {
	e := lifecycleEvent(id, eventType, object)
	e.Created = at.Unix()
	return e
}

// ADR091 D10.1 acceptance (real DB): invoice.paid webhooks move a workspace
// T0 → T1 → T2, redelivery never double counts, a failed payment or a
// dispute drops it to T0, and the lock holds it there for 30 days after the
// settling payment.
func TestTrustWebhooksMoveTiersAgainstPostgres(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pg := store.NewPGStore(pool)
	tenant, err := pg.CreateTenant(ctx, "trust-"+time.Now().Format("150405.000000000"), store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pg.DeleteTenant(ctx, tenant.ID) }()
	customer := "cus_trust_" + strings.ReplaceAll(tenant.ID, "-", "")
	if err := pg.UpsertBillingProviderMapping(ctx, store.BillingProviderMapping{WorkspaceID: tenant.ID, CustomerID: customer}); err != nil {
		t.Fatal(err)
	}

	base := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	now := base
	var changes []string
	h := &Trust{Store: pg, Charges: fakeCharges{"ch_disputed": customer}, Clock: func() time.Time { return now },
		OnTierChanged: func(_ context.Context, ws string, tier pricing.Tier) {
			if ws == tenant.ID {
				changes = append(changes, tier.Name)
			}
		}}
	tierAt := func(at time.Time) string {
		t.Helper()
		trust, err := pg.GetBillingTrust(ctx, tenant.ID)
		if err != nil {
			t.Fatal(err)
		}
		return pricing.TrustTier(trust.LifetimePaidCents, trust.PaidCycleInvoices, trust.Lock(), at).Name
	}
	send := func(e *stripe.Event) {
		t.Helper()
		if err := h.HandleStripeEvent(ctx, e); err != nil {
			t.Fatalf("%s %s: %v", e.Type, e.ID, err)
		}
	}
	inv := func(n int) string { return fmt.Sprintf("in_%s_%d", tenant.ID, n) }

	if got := tierAt(now); got != "T0" {
		t.Fatalf("new workspace = %s, want T0", got)
	}
	// A $0 invoice is not payment history.
	now = base.Add(time.Hour)
	send(trustEvent("evt_zero", stripe.EventTypeInvoicePaid, now, trustInvoice(tenant.ID, inv(0), 0, "subscription_cycle", now)))
	// $10 paid → T1; the redelivered event (and its payment_succeeded twin
	// shape) counts once.
	now = base.Add(2 * time.Hour)
	first := trustEvent("evt_paid_1", stripe.EventTypeInvoicePaid, now, trustInvoice(tenant.ID, inv(1), 1000, "subscription_create", now))
	send(first)
	send(first)
	if got := tierAt(now); got != "T1" {
		t.Fatalf("after $10 = %s, want T1", got)
	}
	// $90 more on a cycle invoice → $100 lifetime and 1 paid cycle → T2.
	now = base.Add(24 * time.Hour)
	send(trustEvent("evt_paid_2", stripe.EventTypeInvoicePaid, now, trustInvoice(tenant.ID, inv(2), 9000, "subscription_cycle", now)))
	trust, _ := pg.GetBillingTrust(ctx, tenant.ID)
	if trust.LifetimePaidCents != 10000 || trust.PaidCycleInvoices != 1 || tierAt(now) != "T2" {
		t.Fatalf("after $100 = %+v (%s), want 10000¢, 1 cycle, T2", trust, tierAt(now))
	}

	// A failed payment drops it to T0 and holds it until settled.
	now = base.Add(48 * time.Hour)
	send(trustEvent("evt_failed", stripe.EventTypeInvoicePaymentFailed, now, trustInvoice(tenant.ID, inv(3), 0, "subscription_cycle", now)))
	if got := tierAt(now.AddDate(1, 0, 0)); got != "T0" {
		t.Fatalf("unsettled failure a year later = %s, want T0", got)
	}
	// Settled: the lock runs 30 days from the settling payment.
	settled := base.Add(72 * time.Hour)
	now = settled
	send(trustEvent("evt_settle", stripe.EventTypeInvoicePaid, now, trustInvoice(tenant.ID, inv(3), 2500, "subscription_cycle", now)))
	for at, want := range map[time.Time]string{
		settled.Add(24 * time.Hour):                                    "T0",
		settled.Add(store.TrustLockAfterSettlement - time.Second):      "T0",
		settled.Add(store.TrustLockAfterSettlement):                    "T2",
		settled.Add(store.TrustLockAfterSettlement + 365*24*time.Hour): "T2",
	} {
		if got := tierAt(at); got != want {
			t.Errorf("tier at settlement+%s = %s, want %s", at.Sub(settled), got, want)
		}
	}
	// A late redelivery of the (now settled) failure changes nothing.
	send(trustEvent("evt_failed", stripe.EventTypeInvoicePaymentFailed, base.Add(48*time.Hour), trustInvoice(tenant.ID, inv(3), 0, "subscription_cycle", base)))
	if got := tierAt(settled.Add(store.TrustLockAfterSettlement)); got != "T2" {
		t.Fatalf("a stale failure re-locked the workspace: %s", got)
	}

	// Another invoice's failure locks again; paying a different invoice does
	// not unlock it.
	afterHold := settled.Add(store.TrustLockAfterSettlement)
	now = afterHold.Add(time.Hour)
	send(trustEvent("evt_failed_4", stripe.EventTypeInvoicePaymentFailed, now, trustInvoice(tenant.ID, inv(4), 0, "subscription_cycle", now)))
	now = now.Add(time.Hour)
	send(trustEvent("evt_paid_5", stripe.EventTypeInvoicePaid, now, trustInvoice(tenant.ID, inv(5), 500, "subscription_cycle", now)))
	if got := tierAt(now.AddDate(1, 0, 0)); got != "T0" {
		t.Fatalf("another invoice's payment unlocked: %s", got)
	}
	now = now.Add(time.Hour)
	send(trustEvent("evt_paid_4", stripe.EventTypeInvoicePaid, now, trustInvoice(tenant.ID, inv(4), 500, "subscription_cycle", now)))
	if got := tierAt(now.Add(store.TrustLockAfterSettlement)); got != "T2" {
		t.Fatalf("paying the failed invoice did not settle: %s", got)
	}

	// A dispute, resolved through the charge's customer, holds T0 until it
	// closes as won; a lost dispute keeps the hold.
	dispute := func(id, eventType, status string) {
		t.Helper()
		send(trustEvent("evt_"+id+"_"+status, stripe.EventType(eventType), now,
			fmt.Sprintf(`{"id":%q,"object":"dispute","livemode":false,"charge":"ch_disputed","status":%q}`, id, status)))
	}
	later := now.Add(store.TrustLockAfterSettlement + time.Hour)
	now = later
	dispute("dp_1", "charge.dispute.created", "needs_response")
	if got := tierAt(now.AddDate(0, 6, 0)); got != "T0" {
		t.Fatalf("after a dispute = %s, want T0", got)
	}
	dispute("dp_1", "charge.dispute.closed", "won")
	if got := tierAt(now); got != "T2" {
		t.Fatalf("after a won dispute = %s, want T2", got)
	}
	dispute("dp_2", "charge.dispute.created", "needs_response")
	dispute("dp_2", "charge.dispute.closed", "lost")
	if got := tierAt(now.AddDate(1, 0, 0)); got != "T0" {
		t.Fatalf("after a lost dispute = %s, want T0 until ops clears it", got)
	}
	// An unknown customer's dispute is acknowledged and changes nothing.
	send(trustEvent("evt_dispute_other", stripe.EventTypeChargeDisputeCreated, now,
		`{"id":"dp_3","object":"dispute","livemode":false,"charge":"ch_unknown"}`))

	// The settling payments leave the tier at T0 (held), so they are not
	// changes; a won dispute is.
	if want := []string{"T1", "T2", "T0", "T0", "T0", "T2", "T0"}; !slices.Equal(changes, want) {
		t.Fatalf("tier-changed signals = %v, want %v", changes, want)
	}
}

// The Stripe endpoint must subscribe to every event the receiver acts on:
// the provisioning script's list is the code's list.
func TestWebhookSetupScriptSubscribesToHandledEvents(t *testing.T) {
	raw, err := os.ReadFile("../../../../scripts/stripe-billing-setup.py")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)WEBHOOK_EVENTS = \[(.*?)\]`).FindSubmatch(raw)
	if block == nil {
		t.Fatal("WEBHOOK_EVENTS not found in scripts/stripe-billing-setup.py")
	}
	var events []string
	for _, m := range regexp.MustCompile(`"([a-z_.]+)"`).FindAllSubmatch(block[1], -1) {
		events = append(events, string(m[1]))
	}
	slices.Sort(events)
	if want := HandledStripeEventTypes(); !slices.Equal(events, want) {
		t.Fatalf("stripe-billing-setup.py WEBHOOK_EVENTS = %v, want HandledStripeEventTypes %v", events, want)
	}
	for _, event := range []string{"charge.dispute.created", "charge.dispute.closed",
		"invoice.voided", "invoice.marked_uncollectible", "invoice.created"} {
		if !slices.Contains(events, event) {
			t.Fatalf("%s must be subscribed", event)
		}
	}
}

// The live endpoint's API version is recorded twice: WEBHOOK_API_VERSION in
// scripts/stripe-billing-setup.py, which provisioning creates and verifies, and
// the runbook's §3. Both must name one version, in stripe-go's API release. A
// stripe-go bump that moves stripe.APIVersion to another release fails here
// until the endpoint is rotated to it (runbook §5) and both records follow; a
// bump within the release passes, its events counted as skew (w9/m1193).
func TestWebhookEndpointVersionSharesTheSDKRelease(t *testing.T) {
	script, err := os.ReadFile("../../../../scripts/stripe-billing-setup.py")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^WEBHOOK_API_VERSION = "([^"]+)"$`).FindSubmatch(script)
	if m == nil {
		t.Fatal("WEBHOOK_API_VERSION not found in scripts/stripe-billing-setup.py")
	}
	recorded := string(m[1])
	runbook, err := os.ReadFile("../../../../docs/runbooks/stripe-billing-setup.md")
	if err != nil {
		t.Fatal(err)
	}
	copies := regexp.MustCompile("(?:endpoint's API version is `|--api-version )([0-9]{4}-[0-9]{2}-[0-9]{2}[^`\\s]*)").FindAllSubmatch(runbook, -1)
	if len(copies) < 2 {
		t.Fatalf("docs/runbooks/stripe-billing-setup.md records the endpoint version %d times, want its §3 sentence and command", len(copies))
	}
	for _, c := range copies {
		if string(c[1]) != recorded {
			t.Errorf("docs/runbooks/stripe-billing-setup.md records endpoint version %q, scripts/stripe-billing-setup.py %q", c[1], recorded)
		}
	}
	if apiRelease(recorded) != stripe.APIMajorVersion {
		t.Errorf("the live endpoint is recorded at %q, but stripe-go's API version is %q, another release: its events would page BillingWebhookDrift. "+
			"Rotate the endpoint to %q (docs/runbooks/stripe-billing-setup.md §5) and record that version in WEBHOOK_API_VERSION and the runbook, or keep stripe-go in the %q release",
			recorded, stripe.APIVersion, stripe.APIVersion, apiRelease(recorded))
	}
}

type fakePaidInvoices map[string][]store.BillingTrustPayment

func (f fakePaidInvoices) PaidInvoices(_ context.Context, customerID string) ([]store.BillingTrustPayment, error) {
	if customerID == "cus_unreachable" {
		return nil, errors.New("stripe unavailable")
	}
	return f[customerID], nil
}

// Paid invoices the webhook never recorded (paid before billing_trust
// existed) are counted once, lift the tier, and a rerun or a later webhook
// for the same invoice adds nothing; another workspace's invoice and a $0
// invoice are left alone.
func TestTrustBackfillCountsUnrecordedPaidInvoicesOnce(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pg := store.NewPGStore(pool)
	tenant, err := pg.CreateTenant(ctx, "backfill-"+time.Now().Format("150405.000000000"), store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pg.DeleteTenant(ctx, tenant.ID) }()
	customer := "cus_backfill_" + strings.ReplaceAll(tenant.ID, "-", "")
	// A customer Stripe cannot list is reported without stopping the others.
	mappings := []store.BillingProviderMapping{{WorkspaceID: "tea-unreachable", CustomerID: "cus_unreachable"}, {WorkspaceID: tenant.ID, CustomerID: customer}}
	paid := time.Date(2026, 10, 16, 1, 0, 0, 0, time.UTC)
	history := fakePaidInvoices{customer: {
		{InvoiceID: "in_bf_create_" + tenant.ID, WorkspaceID: tenant.ID, AmountCents: 1500, PaidAt: paid},
		{InvoiceID: "in_bf_cycle_" + tenant.ID, WorkspaceID: tenant.ID, AmountCents: 2000, Cycle: true, PaidAt: paid.Add(24 * time.Hour)},
		{InvoiceID: "in_bf_zero_" + tenant.ID, WorkspaceID: tenant.ID, AmountCents: 0, PaidAt: paid},
		{InvoiceID: "in_bf_other_" + tenant.ID, WorkspaceID: "tea-someoneelse", AmountCents: 9900, PaidAt: paid},
	}}
	var tiers []string
	h := &Trust{Store: pg, OnTierChanged: func(_ context.Context, ws string, tier pricing.Tier) {
		if ws == tenant.ID {
			tiers = append(tiers, tier.Name)
		}
	}}

	counted, err := h.Backfill(ctx, mappings, history)
	if counted != 2 || err == nil || !strings.Contains(err.Error(), "tea-unreachable") {
		t.Fatalf("Backfill = %d, %v; want 2 counted and the unreachable customer reported", counted, err)
	}
	trust, err := pg.GetBillingTrust(ctx, tenant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if trust.LifetimePaidCents != 3500 || trust.PaidCycleInvoices != 1 {
		t.Fatalf("trust = %d cents, %d cycle invoices; want 3500, 1", trust.LifetimePaidCents, trust.PaidCycleInvoices)
	}
	if len(tiers) != 1 || tiers[0] != "T1" {
		t.Fatalf("tier changes = %v, want [T1]", tiers)
	}

	if again, _ := h.Backfill(ctx, mappings, history); again != 0 {
		t.Fatalf("rerun Backfill counted %d, want 0", again)
	}
	// The webhook for an invoice the backfill already counted adds nothing.
	at := paid.Add(48 * time.Hour)
	if err := h.HandleStripeEvent(ctx, trustEvent("evt_bf_late", stripe.EventTypeInvoicePaid, at, trustInvoice(tenant.ID, "in_bf_create_"+tenant.ID, 1500, "subscription_create", at))); err != nil {
		t.Fatal(err)
	}
	if trust, _ = pg.GetBillingTrust(ctx, tenant.ID); trust.LifetimePaidCents != 3500 {
		t.Fatalf("after the late webhook lifetime paid = %d cents, want 3500", trust.LifetimePaidCents)
	}
}

// A listed paid invoice becomes trust history only when it is a bex contract
// invoice with a positive amount paid; paid_at comes from the invoice's own
// transition, else its creation.
func TestPaidInvoicePayment(t *testing.T) {
	created := time.Date(2026, 10, 16, 1, 0, 0, 0, time.UTC)
	contract := func(id string, amount int64, reason stripe.InvoiceBillingReason, paidAt int64) *stripe.Invoice {
		var inv stripe.Invoice
		if err := json.Unmarshal([]byte(trustInvoice("tea-bf", id, amount, string(reason), created)), &inv); err != nil {
			t.Fatal(err)
		}
		inv.Created = created.Unix()
		inv.StatusTransitions = &stripe.InvoiceStatusTransitions{PaidAt: paidAt}
		return &inv
	}
	paid := created.Add(time.Hour)
	for _, tc := range []struct {
		name string
		inv  *stripe.Invoice
		want store.BillingTrustPayment
		ok   bool
	}{
		{"cycle invoice", contract("in_1", 2000, stripe.InvoiceBillingReasonSubscriptionCycle, paid.Unix()),
			store.BillingTrustPayment{InvoiceID: "in_1", WorkspaceID: "tea-bf", AmountCents: 2000, Cycle: true, PaidAt: paid}, true},
		{"no paid transition", contract("in_2", 1500, stripe.InvoiceBillingReasonSubscriptionCreate, 0),
			store.BillingTrustPayment{InvoiceID: "in_2", WorkspaceID: "tea-bf", AmountCents: 1500, PaidAt: created}, true},
		{"zero amount", contract("in_3", 0, stripe.InvoiceBillingReasonSubscriptionCycle, paid.Unix()), store.BillingTrustPayment{}, false},
		{"not a bex contract", &stripe.Invoice{ID: "in_4", AmountPaid: 900}, store.BillingTrustPayment{}, false},
	} {
		got, ok := paidInvoicePayment(tc.inv)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: paidInvoicePayment = %+v, %t; want %+v, %t", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

// A subscribed workspace that never paid has no trust record, and the sweep
// still finds it: its T0 threshold is applied once and recorded, after which
// it is no longer due.
func TestThresholdSweepFindsAWorkspaceThatNeverPaid(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pg := store.NewPGStore(pool)
	tenant, err := pg.CreateTenant(ctx, "neverpaid-"+time.Now().Format("150405.000000000"), store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pg.DeleteTenant(ctx, tenant.ID) }()
	if err := pg.UpsertBillingProviderMapping(ctx, store.BillingProviderMapping{
		WorkspaceID: tenant.ID, CustomerID: "cus_np_" + strings.ReplaceAll(tenant.ID, "-", ""), SubscriptionID: "sub_np",
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	due := func() bool {
		t.Helper()
		ids, err := pg.AgentModelThresholdsDue(ctx, now, 1000)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(ids, tenant.ID)
	}
	if !due() {
		t.Fatal("a subscribed workspace with no trust record is not due")
	}
	ten := int64(10_000_000)
	var applied *int64
	if err := pg.WithAgentModelThresholdSync(ctx, tenant.ID, now, func(s store.AgentModelThresholdState) (*int64, error) {
		if s.Synced {
			t.Error("a never-synced workspace reads as synced")
		}
		applied = &ten
		return applied, nil
	}); err != nil {
		t.Fatal(err)
	}
	if applied == nil || due() {
		t.Fatalf("after the sync applied %v the workspace is still due", applied)
	}
	if trust, err := pg.GetBillingTrust(ctx, tenant.ID); err != nil || trust.LifetimePaidCents != 0 {
		t.Fatalf("trust record = %+v, %v; want an empty T0 record", trust, err)
	}

	// A Stripe failure on a never-paid workspace backs off like any other.
	other, err := pg.CreateTenant(ctx, "neverpaid-fail-"+time.Now().Format("150405.000000000"), store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pg.DeleteTenant(ctx, other.ID) }()
	if err := pg.UpsertBillingProviderMapping(ctx, store.BillingProviderMapping{
		WorkspaceID: other.ID, CustomerID: "cus_npf_" + strings.ReplaceAll(other.ID, "-", ""), SubscriptionID: "sub_npf",
	}); err != nil {
		t.Fatal(err)
	}
	stripeDown := errors.New("stripe unavailable")
	if err := pg.WithAgentModelThresholdSync(ctx, other.ID, now, func(store.AgentModelThresholdState) (*int64, error) {
		return nil, stripeDown
	}); !errors.Is(err, stripeDown) {
		t.Fatalf("failed sync = %v, want the Stripe error", err)
	}
	if ids, err := pg.AgentModelThresholdsDue(ctx, now, 1000); err != nil || slices.Contains(ids, other.ID) {
		t.Fatalf("after a failed sync the workspace is due at once (%v): no backoff", err)
	}
	// A deleted workspace is a no-op: nothing reaches Stripe.
	gone, err := pg.CreateTenant(ctx, "neverpaid-gone-"+time.Now().Format("150405.000000000"), store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.DeleteTenant(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	if err := pg.WithAgentModelThresholdSync(ctx, gone.ID, now, func(store.AgentModelThresholdState) (*int64, error) {
		t.Error("apply ran for a deleted workspace")
		return nil, nil
	}); err != nil {
		t.Fatalf("sync of a deleted workspace = %v, want nil", err)
	}
}

// w2/m1178: an invoice.created cycle draft publishes its finalization margin
// (ADR040 §3): negative when Stripe's 1-hour default would finalize it before
// the period's last hour is exported, positive under a 72-hour grace. Only the
// newest period's smallest reading stays, and drafts of other kinds say nothing.
func TestTrustPublishesCycleDraftFinalizationMargin(t *testing.T) {
	periodEnd := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	registry := prometheus.NewRegistry()
	h := &Trust{Store: struct{ TrustStore }{}, Metrics: NewMetrics(registry), ExportDelay: 49 * time.Hour}
	draft := func(id, reason, status string, periodEnd, finalizes time.Time) *stripe.Event {
		raw := fmt.Sprintf(`{"id":%q,"object":"invoice","status":%q,"billing_reason":%q,"period_end":%d,"automatically_finalizes_at":%d,`+
			`"parent":{"type":"subscription_details","subscription_details":{"subscription":"sub_x","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}}}`,
			id, status, reason, periodEnd.Unix(), finalizes.Unix())
		return trustEvent("evt_"+id, stripe.EventTypeInvoiceCreated, periodEnd, raw)
	}
	margin := func() (float64, bool) {
		t.Helper()
		families, err := registry.Gather()
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range families {
			if f.GetName() == "bex_billing_finalization_margin_seconds" && len(f.Metric) == 1 {
				return f.Metric[0].GetGauge().GetValue(), true
			}
		}
		return 0, false
	}
	send := func(e *stripe.Event) {
		t.Helper()
		if err := h.HandleStripeEvent(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := margin(); ok {
		t.Fatal("a replica that saw no draft publishes a margin series")
	}
	send(draft("in_other", "subscription_update", "draft", periodEnd, periodEnd.Add(time.Hour)))
	send(draft("in_final", "subscription_cycle", "open", periodEnd, periodEnd.Add(time.Hour)))
	if _, ok := margin(); ok {
		t.Fatal("a non-cycle or non-draft invoice published a margin")
	}
	send(draft("in_wide", "subscription_cycle", "draft", periodEnd, periodEnd.Add(72*time.Hour)))
	if got, _ := margin(); got != (23 * time.Hour).Seconds() {
		t.Fatalf("72 h grace margin = %v s, want 23 h", got)
	}
	send(draft("in_narrow", "subscription_cycle", "draft", periodEnd, periodEnd.Add(time.Hour)))
	if got, _ := margin(); got != (-48 * time.Hour).Seconds() {
		t.Fatalf("1 h grace margin = %v s, want -48 h (the smallest of the period)", got)
	}
	// Exactly zero: the finalization falls the moment the last hour is exported.
	next := periodEnd.AddDate(0, 1, 0)
	send(draft("in_next", "subscription_cycle", "draft", next, next.Add(49*time.Hour)))
	if got, ok := margin(); !ok || got != 0 {
		t.Fatalf("the next period replaces the last: margin = %v (%v), want 0", got, ok)
	}
	// An older period's late event does not move the newest reading.
	send(draft("in_old", "subscription_cycle", "draft", periodEnd, periodEnd.Add(time.Hour)))
	if got, _ := margin(); got != 0 {
		t.Fatalf("an older period moved the margin to %v", got)
	}
}

// A seal raised above the grace leaves a negative margin, and a margin of
// exactly zero is the last moment the period's last hour still makes it.
func TestFinalizationMarginBoundaries(t *testing.T) {
	end := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		grace time.Duration
		delay time.Duration
		want  time.Duration
	}{
		{"72h grace, 48h seal, 1h interval", 72 * time.Hour, 49 * time.Hour, 23 * time.Hour},
		{"exactly zero", 49 * time.Hour, 49 * time.Hour, 0},
		{"seal raised to 96h", 72 * time.Hour, 97 * time.Hour, -25 * time.Hour},
		{"Stripe default 1h", time.Hour, 49 * time.Hour, -48 * time.Hour},
	}
	for _, c := range cases {
		if got := FinalizationMargin(end.Add(c.grace), end, c.delay); got != c.want {
			t.Errorf("%s: margin = %v, want %v", c.name, got, c.want)
		}
	}
}
