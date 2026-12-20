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
	"math/big"
	"math/rand/v2"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// stripeAccepts is Stripe's rule for a meter event's value, written out on its
// own so the tests do not borrow fitMeterValue's arithmetic: at most 15 digits
// and at most 12 of them after the decimal point.
func stripeAccepts(value string) bool {
	integer, fraction, _ := strings.Cut(strings.TrimPrefix(value, "-"), ".")
	return len(integer)+len(fraction) <= 15 && len(fraction) <= 12
}

func TestFitMeterValue(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		// Production's rejected sandbox hour (w9/m1191): 18 digits, rounded in its 15th.
		{"223374.301675977651", "223374.301675978", true},
		{"123456789012345", "123456789012345", true},
		{"123.456789012345", "123.456789012345", true},
		{"1234.567890123456", "1234.56789012346", true},
		{"0.123456789012", "0.123456789012", true},
		{"0.0000000009313225746", "0.000000000931", true},
		{"0.0000000000004", "0", true},
		{"99999999999999.95", "100000000000000", true},
		{"999999.9999999999", "1000000", true},
		{"3600", "3600", true},
		// No rounding of the decimals fits a 16-digit integer part, and a
		// carry into the 16th digit is as far out of reach.
		{"1234567890123456", "1234567890123456", false},
		{"1234567890123456.7", "1234567890123456.7", false},
		{"999999999999999.5", "999999999999999.5", false},
		// Not a decimal: left for Stripe to judge.
		{"", "", true},
		{"abc", "abc", true},
	} {
		got, ok := fitMeterValue(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("fitMeterValue(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
		if ok && got != "abc" && !stripeAccepts(got) {
			t.Errorf("fitMeterValue(%q) = %q, which Stripe refuses", tc.in, got)
		}
	}
}

// meterBranches is one event per branch of stripeMeterEvent that sends a value,
// each with the quantity left for the test to fill in.
func meterBranches() map[string]Event {
	sandbox := pricing.Default.SandboxUsageBilledFrom().Add(time.Hour)
	ev := func(kind, rk, tier string) Event {
		return Event{EventType: kind, Timestamp: sandbox, Properties: map[string]string{"resource_kind": rk, "tier": tier}}
	}
	branches := map[string]Event{
		"instance seconds":          ev(store.UsageKindInstanceSeconds, store.ResourceKindService, "starter"),
		"key value cost":            ev(store.UsageKindInstanceSeconds, store.ResourceKindKeyValue, "pro_plus"),
		"egress":                    ev(store.UsageKindEgressBytes, store.ResourceKindService, ""),
		"storage":                   ev(store.UsageKindStorageGBSeconds, store.ResourceKindPostgres, "basic-1gb"),
		"storage capacity":          ev(store.UsageKindStorageCapacityGBSeconds, store.ResourceKindPostgres, "basic-1gb"),
		"disk":                      ev(store.UsageKindDiskGBSeconds, store.ResourceKindService, ""),
		"build":                     ev(store.UsageKindBuildSeconds, store.ResourceKindService, ""),
		"sandbox weighted":          ev(store.UsageKindSandboxComputeSeconds, "sandbox", ""),
		"sandbox cpu":               ev(store.UsageKindSandboxCPUSeconds, "sandbox", ""),
		"sandbox memory":            ev(store.UsageKindSandboxMemoryGBSeconds, "sandbox", ""),
		"sandbox snapshot":          ev(store.UsageKindSandboxSnapshotGBSeconds, "sandbox", ""),
		"custom domains":            ev(store.UsageKindCustomDomainSeconds, "custom_domains", ""),
		"agent model cost":          ev(store.UsageKindAgentModelCostMicroUSD, "agent_session", ""),
		"a kind with no own branch": ev("future_meter_units", store.ResourceKindService, ""),
	}
	for _, tier := range []string{"starter", "standard", "pro", "pro-plus", "pro-max", "pro-ultra"} {
		branches["cron "+tier] = ev(store.UsageKindCronInstanceSeconds, store.ResourceKindService, tier)
	}
	return branches
}

// Every branch of stripeMeterEvent sends a value Stripe accepts, for quantities
// from one to fifteen digits, and that value is the branch's exact one rounded
// in its last kept digit: never truncated, never off by more than half of it.
// A value whose integer part alone outgrows 15 digits is the one exception, and
// it comes back as it was, for IngestBatch to hold.
func TestStripeMeterEventValuesFitStripeOnEveryBranch(t *testing.T) {
	rng := rand.New(rand.NewPCG(1191, 15))
	for name, base := range meterBranches() {
		sent, held := 0, 0
		for i := range 400 {
			quantity := rng.Int64N(pow10(1 + i%15))
			e := base
			e.Properties = map[string]string{"value": strconv.FormatInt(quantity, 10)}
			for k, v := range base.Properties {
				e.Properties[k] = v
			}
			_, exact, _ := meterEventFor(e)
			_, value, skip := stripeMeterEvent(e)
			if skip {
				if quantity != 0 {
					t.Fatalf("%s: quantity %d skipped", name, quantity)
				}
				continue
			}
			want, _ := new(big.Rat).SetString(exact)
			if stripeAccepts(value) {
				sent++
				got, ok := new(big.Rat).SetString(value)
				if !ok {
					t.Fatalf("%s: value %q is not a decimal", name, value)
				}
				if !withinHalfLastDigit(got, want) {
					t.Fatalf("%s: quantity %d sends %s for %s, more than half a last digit away", name, quantity, value, exact)
				}
				continue
			}
			held++
			if value != exact || integerDigits(want) <= 15 {
				t.Fatalf("%s: quantity %d returned %q for %s, which Stripe refuses although it fits", name, quantity, value, exact)
			}
		}
		if sent == 0 {
			t.Errorf("%s: no value sent; the branch was not exercised", name)
		}
		t.Logf("%s: %d sent, %d held", name, sent, held)
	}
}

func pow10(n int) int64 {
	p := int64(1)
	for range n {
		p *= 10
	}
	return p
}

func integerDigits(r *big.Rat) int {
	integer := new(big.Int).Quo(r.Num(), r.Denom())
	return len(integer.Abs(integer).String())
}

// withinHalfLastDigit: |got-want| is at most half a unit in the last place
// Stripe leaves room for, 10^-min(12, 15-integer digits).
func withinHalfLastDigit(got, want *big.Rat) bool {
	places := min(12, 15-integerDigits(want))
	half := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Mul(big.NewInt(2), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)))
	diff := new(big.Rat).Sub(got, want)
	return diff.Abs(diff).Cmp(half) <= 0
}

// IngestBatch sends the fitted value, and holds a value no rounding fits as a
// permanent reject with its own code, without a request to Stripe.
func TestStripeIngestBatchSendsFittedValuesAndHoldsOneTooLarge(t *testing.T) {
	c, stub := newStripeTest(t, func(_ string, path string) (int, string) {
		if strings.Contains(path, "/billing/meter_events") {
			return 200, `{"object":"billing.meter_event","identifier":"x"}`
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	c.storeCustomer("tea-a", "cus_1")
	at := pricing.Default.SandboxUsageBilledFrom().Add(time.Hour)
	sandbox := func(id, kind, value string) Event {
		return Event{TransactionID: id, CustomerID: "tea-a", EventType: kind, Timestamp: at,
			Properties: map[string]string{"resource_kind": "sandbox", "value": value}}
	}
	result := c.IngestBatch(context.Background(), []Event{
		sandbox("tx-cpu", store.UsageKindSandboxCPUSeconds, "600"),
		// About 9.4 × 10^15 weighted units: sixteen digits before the point.
		sandbox("tx-huge", store.UsageKindSandboxCPUSeconds, "10000000000000"),
	})
	if len(result.Accepted) != 1 || result.Accepted[0] != "tx-cpu" {
		t.Fatalf("accepted = %v, want tx-cpu", result.Accepted)
	}
	if len(result.Failed) != 1 || result.Failed[0].TransactionID != "tx-huge" ||
		!result.Failed[0].Permanent || result.Failed[0].Code != meterValueTooLarge {
		t.Fatalf("failed = %+v, want tx-huge held permanently as %s", result.Failed, meterValueTooLarge)
	}
	if n := stub.count("/billing/meter_events"); n != 1 {
		t.Fatalf("meter events posted = %d, want 1 (the value too large never reaches Stripe)", n)
	}
	stub.mu.Lock()
	form, err := url.ParseQuery(stub.bodies[0])
	stub.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if got := form.Get("payload[value]"); got != "563128.491620112" {
		t.Fatalf("payload value = %q, want 563128.491620112", got)
	}
}

// preparedStripe is a StripeClient whose workspaces already have their
// Customer and Subscription, so an emitter run goes straight to IngestBatch.
type preparedStripe struct{ *StripeClient }

func (preparedStripe) EnsureCustomer(context.Context, string) error { return nil }
func (preparedStripe) EnsureContract(context.Context, string) error { return nil }

// A sandbox hour Stripe rejected before the fit, as 1,311 production hours were
// (w9/m1191), goes back to pending when an operator retries it, and the next
// emitter run recomputes its value from the stored quantity: Stripe is sent the
// fitted value and the row is stamped emitted.
func TestRetriedRejectIsReEmittedWithTheFittedValue(t *testing.T) {
	st, _ := writeOffTestStore(t)
	ctx := context.Background()
	tenant, err := st.CreateTenant(ctx, "meter-fit-"+strconv.FormatInt(time.Now().UnixNano(), 36), "hobby")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Hour)
	window := now.Add(-72 * time.Hour)
	row := store.HourlyRow{WorkspaceID: tenant.ID, ServiceID: "sbx-fit", Kind: store.UsageKindSandboxCPUSeconds,
		ResourceKind: store.ResourceKindSandbox, WindowStart: window, Quantity: 600}
	if err := st.UpsertUsageHourly(ctx, row); err != nil {
		t.Fatal(err)
	}
	attempt := store.UsageExportAttempt{Row: row, TransactionID: toEvent(row).TransactionID, EventName: store.UsageKindSandboxComputeSeconds}
	if err := st.MarkUsageAttempted(ctx, []store.UsageExportAttempt{attempt}, now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordUsageExportResult(ctx, nil, []store.UsageExportReject{{Attempt: attempt,
		Code: "invalid_request_error", Message: "The value in the event payload can have at most 15 digits"}}, now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ResolveBillingExportIssue(ctx, attempt.TransactionID, "retry", "ops", "values fitted to 15 digits", now); err != nil {
		t.Fatal(err)
	}

	c, stub := newStripeTest(t, func(_ string, path string) (int, string) {
		if strings.Contains(path, "/billing/meter_events") {
			return 200, `{"object":"billing.meter_event","identifier":"x"}`
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	c.storeCustomer(tenant.ID, "cus_fit")
	newEmitter(st, preparedStripe{c}, now).emitOnce(ctx, false)

	var sent []string
	stub.mu.Lock()
	for _, body := range stub.bodies {
		if form, err := url.ParseQuery(body); err == nil && form.Get("identifier") == attempt.TransactionID {
			sent = append(sent, form.Get("payload[value]"))
		}
	}
	stub.mu.Unlock()
	if len(sent) != 1 || sent[0] != "563128.491620112" {
		t.Fatalf("re-emitted values = %q, want one 563128.491620112", sent)
	}
	report, err := st.BillingExportReport(ctx, tenant.ID, window, now)
	if err != nil || len(report.Rows) != 1 || report.Rows[0].State != "emitted" {
		t.Fatalf("report = %+v err=%v, want the row emitted", report.Rows, err)
	}
}
