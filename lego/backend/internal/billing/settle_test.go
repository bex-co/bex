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
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// settleMeterClient is a client whose catalog is already resolved, with the
// egress meter's summary answering summary GiB.
func settleMeterClient(t *testing.T, summary *float64) (*StripeClient, *stripeStub) {
	t.Helper()
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		if method == http.MethodGet && path == "/v1/billing/meters/mtr_egress/event_summaries" {
			return 200, fmt.Sprintf(`{"object":"list","data":[{"id":"mtrusg_1","object":"billing.meter_event_summary","aggregated_value":%g}],"has_more":false,"url":"/x"}`, *summary)
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	c.priceIDs = []string{"price_egress"}
	c.priceByKey = map[string]string{"egress_gib": "price_egress"}
	c.priceMeters = map[string]string{"price_egress": "mtr_egress"}
	return c, stub
}

var settleContractFixture = SettleContract{WorkspaceID: "tea-a", CustomerID: "cus_1", SubscriptionID: "sub_1",
	From: time.Unix(1_700_000_040, 0), To: time.Unix(1_700_003_640, 0)}

// The settle waits on Stripe's summary in meter units, converted exactly as
// the export converts them: 3 GiB of egress bytes is 3 on the egress_gib
// meter. Caught up returns at once; zero-rated kinds are not awaited.
func TestAwaitMeteredUsageConvertsToMeterUnits(t *testing.T) {
	summary := 3.0
	c, stub := settleMeterClient(t, &summary)
	totals := []store.ExportedUsageTotal{
		{Kind: store.UsageKindEgressBytes, Quantity: 3 * pricing.BytesPerGiB, Recent: 3 * pricing.BytesPerGiB},
		{Kind: store.UsageKindInstanceSeconds, Tier: "free", ResourceKind: store.ResourceKindService, Quantity: 3600},
	}
	if err := c.AwaitMeteredUsage(context.Background(), settleContractFixture, totals); err != nil {
		t.Fatal(err)
	}
	if n := stub.count("/v1/billing/meters/mtr_egress/event_summaries"); n != 1 {
		t.Fatalf("summary reads = %d, want 1", n)
	}
}

// w4/m715 t003: a workspace with both a web service (instance_seconds) and a
// cron job (cron_instance_seconds) on the same tier combines unscaled web
// seconds and scaled cron seconds onto one instance_seconds.service.<tier>
// Stripe meter target.
func TestMeterTargetsCombinesWebAndCronOnSameTierMeter(t *testing.T) {
	cronUnits, ok := pricing.Default.CronComputeUnits("standard", "3600")
	if !ok {
		t.Fatal("CronComputeUnits(standard, 3600) failed")
	}
	wantTotal := 3600.0 + decimalValue(cronUnits)
	cronRecent, _ := pricing.Default.CronComputeUnits("standard", "600")
	wantRecent := 1200.0 + decimalValue(cronRecent)

	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		if method == http.MethodGet && path == "/v1/billing/meters/mtr_std/event_summaries" {
			return 200, fmt.Sprintf(`{"object":"list","data":[{"id":"mtrusg_1","object":"billing.meter_event_summary","aggregated_value":%.12f}],"has_more":false,"url":"/x"}`, wantTotal)
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	c.priceIDs = []string{"price_std"}
	c.priceByKey = map[string]string{"instance_seconds.service.standard": "price_std"}
	c.priceMeters = map[string]string{"price_std": "mtr_std"}

	totals := []store.ExportedUsageTotal{
		{Kind: store.UsageKindInstanceSeconds, Tier: "standard", ResourceKind: store.ResourceKindService, Quantity: 3600, Recent: 1200},
		{Kind: store.UsageKindCronInstanceSeconds, Tier: "standard", ResourceKind: store.ResourceKindService, Quantity: 3600, Recent: 600},
	}
	targets, err := c.meterTargets(context.Background(), totals)
	if err != nil {
		t.Fatalf("meterTargets: %v", err)
	}
	target := targets["mtr_std"]
	if target == nil || target.eventName != "instance_seconds.service.standard" {
		t.Fatalf("targets = %+v, want single mtr_std target", targets)
	}
	if math.Abs(target.sent-wantTotal) > 1e-9 || math.Abs(target.recent-wantRecent) > 1e-9 {
		t.Fatalf("target = (sent=%.12f, recent=%.12f), want (%.12f, %.12f)", target.sent, target.recent, wantTotal, wantRecent)
	}
	if err := c.AwaitMeteredUsage(context.Background(), settleContractFixture, totals); err != nil {
		t.Fatalf("AwaitMeteredUsage: %v", err)
	}
	if n := stub.count("/v1/billing/meters/mtr_std/event_summaries"); n != 1 {
		t.Fatalf("summary reads = %d, want 1", n)
	}
}

// Lagging summaries refuse with the retryable BILLING_SETTLING, within the
// caller's own deadline rather than the full wait.
func TestAwaitMeteredUsageRefusesWithinCallerDeadline(t *testing.T) {
	summary := 1.0
	c, _ := settleMeterClient(t, &summary)
	c.settleWait = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), settleChargeReserve+time.Second)
	defer cancel()
	start := time.Now()
	err := c.AwaitMeteredUsage(ctx, settleContractFixture, []store.ExportedUsageTotal{
		{Kind: store.UsageKindEgressBytes, Quantity: 3 * pricing.BytesPerGiB, Recent: 3 * pricing.BytesPerGiB},
	})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.CodeBillingSettling {
		t.Fatalf("lagging summary = %v, want BILLING_SETTLING", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("waited %s past the caller's deadline budget", elapsed)
	}
}

// A shortfall larger than the last hour's exports cannot be aggregation lag
// (the event was dropped, or billed to an earlier Customer): it does not
// block the deletion.
func TestAwaitMeteredUsageIgnoresOldShortfall(t *testing.T) {
	summary := 1.0
	c, _ := settleMeterClient(t, &summary)
	c.settleWait = time.Minute
	err := c.AwaitMeteredUsage(context.Background(), settleContractFixture, []store.ExportedUsageTotal{
		{Kind: store.UsageKindEgressBytes, Quantity: 3 * pricing.BytesPerGiB, Recent: pricing.BytesPerGiB},
	})
	if err != nil {
		t.Fatalf("an old shortfall blocked the settle: %v", err)
	}
}

// A caller bound by no request (core.WithSettleWait) outwaits Stripe's
// aggregation lag that would refuse an API request's settle.
func TestAwaitMeteredUsageHonorsALongerCallerWait(t *testing.T) {
	// The summary catches up 200ms after caughtUpAt is armed.
	var caughtUpAt atomic.Int64
	caughtUpAt.Store(time.Now().Add(time.Hour).UnixNano())
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		value := 1.0
		if time.Now().UnixNano() >= caughtUpAt.Load() {
			value = 3
		}
		return 200, fmt.Sprintf(`{"object":"list","data":[{"id":"mtrusg_1","object":"billing.meter_event_summary","aggregated_value":%g}],"has_more":false,"url":"/x"}`, value)
	})
	c.priceIDs = []string{"price_egress"}
	c.priceByKey = map[string]string{"egress_gib": "price_egress"}
	c.priceMeters = map[string]string{"price_egress": "mtr_egress"}
	c.settleWait = 10 * time.Millisecond
	totals := []store.ExportedUsageTotal{
		{Kind: store.UsageKindEgressBytes, Quantity: 3 * pricing.BytesPerGiB, Recent: 3 * pricing.BytesPerGiB},
	}
	var coded *core.CodedError
	if err := c.AwaitMeteredUsage(context.Background(), settleContractFixture, totals); !errors.As(err, &coded) || coded.Code != core.CodeBillingSettling {
		t.Fatalf("short wait = %v, want BILLING_SETTLING", err)
	}
	caughtUpAt.Store(time.Now().Add(200 * time.Millisecond).UnixNano())
	if err := c.AwaitMeteredUsage(core.WithSettleWait(context.Background(), 30*time.Second), settleContractFixture, totals); err != nil {
		t.Fatalf("longer caller wait = %v, want caught up", err)
	}
	if DefaultSettleWait+settleChargeReserve > 25*time.Second {
		t.Fatalf("DefaultSettleWait %v plus the charge reserve no longer fits a request under the 30 s write timeout", DefaultSettleWait)
	}
}

// w22/m314: sandbox CPU and memory billed on use were exported on the weighted
// sandbox meter, so the settle expects them there, in its units, beside the
// weighted usage itself. (ExportedUsageTotals leaves out what was recorded
// before the switch, which was never sent.)
func TestSettleExpectsSandboxUsageOnTheWeightedMeter(t *testing.T) {
	summary := 0.0
	c, _ := settleMeterClient(t, &summary)
	c.priceIDs = []string{"price_sandbox"}
	c.priceByKey = map[string]string{store.UsageKindSandboxComputeSeconds: "price_sandbox"}
	c.priceMeters = map[string]string{"price_sandbox": "mtr_sandbox"}
	targets, err := c.meterTargets(context.Background(), []store.ExportedUsageTotal{
		{Kind: store.UsageKindSandboxComputeSeconds, ResourceKind: store.ResourceKindSandbox, Quantity: 1000, Recent: 1000},
		{Kind: store.UsageKindSandboxCPUSeconds, Tier: "1c-2g", ResourceKind: store.ResourceKindSandbox, Quantity: 600},
		{Kind: store.UsageKindSandboxMemoryGBSeconds, Tier: "1c-2g", ResourceKind: store.ResourceKindSandbox, Quantity: 7200, Recent: 7200},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := targets["mtr_sandbox"]
	const cpu, memory = 563128.491620111725, 1069944.134078212383
	if len(targets) != 1 || got == nil || math.Abs(got.sent-(1000+cpu+memory)) > 1e-6 || math.Abs(got.recent-(1000+memory)) > 1e-6 {
		t.Fatalf("targets = %+v (%+v), want one sandbox meter expecting %.6f sent and %.6f recent", targets, got, 1000+cpu+memory, 1000+memory)
	}
}

// w2/m1178: a workspace deleted while its cycle invoice waits out the
// finalization delay still pays for it. The draft is finalized and charged
// with the rest; a decline refuses the deletion like an open invoice does.
func draftCycleSettleClient(t *testing.T, payStatus int, payBody string) (*StripeClient, *stripeStub) {
	t.Helper()
	var lists atomic.Int32
	const sub = `"parent":{"type":"subscription_details","subscription_details":{"subscription":"sub_1","metadata":{"bex_billing_contract":"true","bex_workspace":"tea-a"}}}`
	return newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/invoices":
			// open, uncollectible, then draft.
			if lists.Add(1) < 3 {
				return 200, `{"object":"list","data":[],"has_more":false,"url":"/v1/invoices"}`
			}
			return 200, `{"object":"list","data":[` +
				`{"id":"in_draft","object":"invoice","status":"draft","billing_reason":"subscription_cycle",` + sub + `},` +
				`{"id":"in_update","object":"invoice","status":"draft","billing_reason":"subscription_update",` + sub + `}` +
				`],"has_more":false,"url":"/v1/invoices"}`
		case method == http.MethodPost && path == "/v1/invoices/in_draft/finalize":
			return 200, `{"id":"in_draft","object":"invoice","status":"open","currency":"usd","amount_remaining":500,"billing_reason":"subscription_cycle",` + sub + `}`
		case method == http.MethodPost && path == "/v1/invoices/in_draft/pay":
			return payStatus, payBody
		case method == http.MethodPost && path == "/v1/invoices/create_preview":
			return 200, `{"object":"invoice","amount_due":0}`
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
}

func TestChargeBalanceFinalizesAndPaysADraftCycleInvoice(t *testing.T) {
	c, stub := draftCycleSettleClient(t, 200, `{"id":"in_draft","object":"invoice","status":"paid","amount_remaining":0}`)
	awaited := 0
	err := c.ChargeBalance(context.Background(), settleContractFixture, func(context.Context) error { awaited++; return nil })
	if err != nil {
		t.Fatalf("ChargeBalance: %v", err)
	}
	if got := len(stub.requests("/v1/invoices/in_draft/finalize")); got != 1 {
		t.Fatalf("finalize calls = %d, want 1", got)
	}
	if got := len(stub.requests("/v1/invoices/in_draft/pay")); got != 1 {
		t.Fatalf("pay calls = %d, want the cycle invoice paid once", got)
	}
	if got := len(stub.requests("/v1/invoices/in_update/finalize")); got != 0 {
		t.Fatalf("a non-cycle draft was finalized %d times", got)
	}
	if awaited != 1 {
		t.Fatalf("awaitUsage ran %d times, want once before the draft is finalized", awaited)
	}
}

func TestChargeBalanceDeclinedDraftCycleInvoiceRefusesTheDeletion(t *testing.T) {
	c, _ := draftCycleSettleClient(t, 402, `{"error":{"type":"card_error","code":"card_declined","message":"declined"}}`)
	err := c.ChargeBalance(context.Background(), settleContractFixture, nil)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.CodeBillingBalanceDue {
		t.Fatalf("ChargeBalance = %v, want the balance-due refusal", err)
	}
}

// settleSteps records the order a settle runs its steps in.
type settleSteps struct {
	SettleInvoicer
	live       bool
	planFeeErr error
	steps      []string
}

func (s *settleSteps) SettleContract(context.Context, string) (SettleContract, bool, error) {
	return settleContractFixture, s.live, nil
}

func (s *settleSteps) ChargeBalance(context.Context, SettleContract, func(context.Context) error) error {
	s.steps = append(s.steps, "charge")
	return nil
}

func (s *settleSteps) VoidAgentModelChargesBilledBy(context.Context, string, string, time.Time) error {
	return nil
}

func (s *settleSteps) SettlePlanFee(_ context.Context, workspaceID string) error {
	s.steps = append(s.steps, "plan fee of "+workspaceID)
	return s.planFeeErr
}

// w4/m689: the plan fee owed so far is written before the balance is charged,
// only where there is a contract to charge, and a failure to write it refuses
// the deletion rather than let the fee go unbilled.
func TestSettleWritesThePlanFeeFirst(t *testing.T) {
	for name, tc := range map[string]struct {
		live  bool
		err   error
		steps []string
	}{
		"live contract":          {live: true, steps: []string{"plan fee of tea-a", "charge"}},
		"no contract":            {},
		"plan fee write refused": {live: true, err: errors.New("database unavailable"), steps: []string{"plan fee of tea-a"}},
	} {
		t.Run(name, func(t *testing.T) {
			steps := &settleSteps{live: tc.live, planFeeErr: tc.err}
			err := (&Settler{Invoices: steps, PlanFees: steps}).SettleWorkspace(context.Background(), "tea-a")
			if !errors.Is(err, tc.err) {
				t.Errorf("SettleWorkspace = %v, want %v", err, tc.err)
			}
			if !slices.Equal(steps.steps, tc.steps) {
				t.Errorf("steps = %v, want %v", steps.steps, tc.steps)
			}
		})
	}
}
