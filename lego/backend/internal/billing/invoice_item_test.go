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
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const cronMinimumSubscriptions = `{"object":"list","url":"/v1/subscriptions","has_more":false,"data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}]}`

func cronMinimumEvent(microUSD int64) Event {
	return toEvent(store.HourlyRow{
		WorkspaceID: "tea-a", ServiceID: "crn-a", Kind: store.UsageKindCronMinimumMicroUSD,
		ResourceKind: store.ResourceKindService, WindowStart: time.Date(2026, 10, 31, 23, 0, 0, 0, time.UTC),
		Quantity: microUSD,
	})
}

// Stripe's answer decides the row: a 4xx is a durable reject, a 5xx or a
// missing Subscription is retried, and a top-up under half a cent owes
// nothing and calls Stripe not at all.
func TestStripeCronMinimumOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name               string
		value              int64
		subs               string
		status             int
		accepted           bool
		permanent, invoked bool
	}{
		{"declined by Stripe", 700000, cronMinimumSubscriptions, 400, false, true, true},
		{"Stripe unavailable", 700000, cronMinimumSubscriptions, 500, false, false, true},
		{"no live Subscription", 700000, `{"object":"list","url":"/v1/subscriptions","has_more":false,"data":[]}`, 200, false, false, false},
		{"under half a cent", 4999, cronMinimumSubscriptions, 200, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, stub := newStripeTest(t, func(_ string, path string) (int, string) {
				if strings.HasPrefix(path, "/v1/subscriptions") {
					return 200, tc.subs
				}
				if tc.status != 200 {
					return tc.status, `{"error":{"type":"invalid_request_error","message":"no"}}`
				}
				return 200, `{"id":"ii_1","object":"invoiceitem"}`
			})
			c.storeCustomer("tea-a", "cus_1")
			result := c.IngestBatch(context.Background(), []Event{cronMinimumEvent(tc.value)})
			if got := len(result.Accepted) == 1; got != tc.accepted {
				t.Fatalf("accepted = %v, want %v (%+v)", got, tc.accepted, result)
			}
			if !tc.accepted && (len(result.Failed) != 1 || result.Failed[0].Permanent != tc.permanent) {
				t.Fatalf("failure = %+v, want permanent=%v", result.Failed, tc.permanent)
			}
			if got := len(stub.requests("/v1/invoiceitems")) > 0; got != tc.invoked {
				t.Fatalf("invoice item posted = %v, want %v", got, tc.invoked)
			}
		})
	}
}

// No invoice-item kind is a catalog dimension: the Subscription stays within
// Stripe's 20 items.
func TestInvoiceItemsAreNotMeters(t *testing.T) {
	for _, name := range pricing.Default.BillableMeterNames() {
		if strings.Contains(name, "cron") || strings.Contains(name, "plan") {
			t.Errorf("catalog dimension %s must not take a Subscription item", name)
		}
	}
}

// A cron minimum row (w9/m448), a plan's fee and an idle month's waiver
// (w4/m689, docs/ADR030 §2, §19) are each billed as one pending invoice item on
// the workspace's live Subscription, never as a meter event, and keyed by the
// row's identifier so a retry adds nothing. The waiver is the fee's negative,
// so the next invoice nets to zero.
func TestStripeIngestBatchBillsInvoiceItems(t *testing.T) {
	december := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	row := func(kind, plan string, cents int64) Event {
		return toEvent(store.HourlyRow{WorkspaceID: "tea-a", ServiceID: "tea-a", Kind: kind, Tier: plan,
			ResourceKind: store.ResourceKindWorkspacePlan, WindowStart: december, Quantity: cents * microUSDPerCent})
	}
	for _, tc := range []struct {
		name, amount, description, metadata, idempotency string
		event                                            Event
	}{
		{"a cron job's minimum, its half cent rounded up", "30", "Cron job minimum: crn-a, October 2026", "bex_cron_minimum", "bex-cron-minimum-", cronMinimumEvent(299995)},
		{"a month's fee", "1750", "Pro plan: December 2026", "bex_plan_fee", "bex-plan-fee-", row(store.UsageKindPlanFeeMicroUSD, store.PlanPro, 1750)},
		{"part of a month's fee", "17465", "Scale plan: December 2026 (part of the month)", "bex_plan_fee", "bex-plan-fee-", row(store.UsageKindPlanFeeMicroUSD, store.PlanScale, 17465)},
		{"an idle month", "-1750", "Pro plan fee waived for December 2026: no services or activity", "bex_plan_fee_waived", "bex-plan-fee-waived-", row(store.UsageKindPlanFeeWaivedMicroUSD, store.PlanPro, 1750)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, stub := newStripeTest(t, func(_ string, path string) (int, string) {
				if strings.HasPrefix(path, "/v1/subscriptions") {
					return 200, cronMinimumSubscriptions
				}
				return 200, `{"id":"ii_1","object":"invoiceitem"}`
			})
			c.storeCustomer("tea-a", "cus_1")
			if result := c.IngestBatch(context.Background(), []Event{tc.event}); len(result.Accepted) != 1 || result.Accepted[0] != tc.event.TransactionID {
				t.Fatalf("IngestBatch = %+v, want the row accepted", result)
			}
			if _, _, skip := stripeMeterEvent(tc.event); !skip || stub.count("/billing/meter_events") != 0 {
				t.Error("the row was sent as a meter event")
			}
			items := stub.requests("/v1/invoiceitems")
			if len(items) != 1 {
				t.Fatalf("invoice items = %d, want 1", len(items))
			}
			form, err := url.ParseQuery(items[0].body)
			if err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]string{"customer": "cus_1", "subscription": "sub_1", "amount": tc.amount, "currency": "usd",
				"description": tc.description, "metadata[bex_workspace]": "tea-a", "metadata[" + tc.metadata + "]": tc.event.TransactionID} {
				if got := form.Get(key); got != want {
					t.Errorf("invoice item %s = %q, want %q", key, got, want)
				}
			}
			if key := items[0].header.Get("Idempotency-Key"); key != tc.idempotency+tc.event.TransactionID {
				t.Errorf("Idempotency-Key = %q, want %q and the row's identifier", key, tc.idempotency)
			}
		})
	}
}
