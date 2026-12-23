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
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

type reconcileCapture struct {
	mappings       []store.BillingProviderMapping
	events         []store.StripeBillingEvent
	touched        []string
	listedLivemode []bool
	present        map[string]bool
}

func (s *reconcileCapture) SetPaymentMethodPresent(_ context.Context, workspaceID string, present bool, _ time.Time) error {
	if s.present == nil {
		s.present = map[string]bool{}
	}
	s.present[workspaceID] = present
	return nil
}

func (s *reconcileCapture) TouchBillingProviderMapping(_ context.Context, workspaceID string, _ time.Time) error {
	s.touched = append(s.touched, workspaceID)
	return nil
}

func (s *reconcileCapture) ListBillingProviderMappings(_ context.Context, livemode bool, _ int) ([]store.BillingProviderMapping, error) {
	s.listedLivemode = append(s.listedLivemode, livemode)
	return s.mappings, nil
}
func (s *reconcileCapture) RecordStripeBillingEvent(_ context.Context, e store.StripeBillingEvent, _ time.Duration) (store.BillingLifecycle, bool, bool, error) {
	s.events = append(s.events, e)
	return store.BillingLifecycle{WorkspaceID: e.WorkspaceID, Status: store.BillingGrace}, true, true, nil
}

type snapshotCapture struct {
	calls   int
	present bool
}

func (p *snapshotCapture) BillingSnapshot(_ context.Context, m store.BillingProviderMapping, at time.Time) (Snapshot, error) {
	p.calls++
	return Snapshot{PaymentMethodPresent: p.present, Event: store.StripeBillingEvent{
		EventID: "poll:in_1:past_due:open:1", EventType: "billing.subscription.reconciled",
		WorkspaceID: m.WorkspaceID, CustomerID: m.CustomerID, SubscriptionID: m.SubscriptionID,
		ObjectID: "in_1", ProviderCreatedAt: at, ReceivedAt: at,
		Outcome: store.BillingOutcomeFailure, Reason: "subscription_past_due",
	}}, nil
}

func TestReconcilerFeedsMissedProviderStateThroughSharedTransitionStore(t *testing.T) {
	now := time.Date(2026, 7, 28, 3, 0, 0, 0, time.UTC)
	s := &reconcileCapture{mappings: []store.BillingProviderMapping{{WorkspaceID: "tea-a", CustomerID: "cus_1", SubscriptionID: "sub_1"}}}
	p := &snapshotCapture{}
	r := &Reconciler{Store: s, Provider: p, GracePeriod: 7 * 24 * time.Hour, Concurrency: 2, Clock: func() time.Time { return now }}
	if err := r.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if p.calls != 1 || len(s.events) != 1 || len(s.touched) != 1 || s.touched[0] != "tea-a" {
		t.Fatalf("poll calls=%d events=%d touched=%v", p.calls, len(s.events), s.touched)
	}
	if got := s.events[0]; got.EventType != "billing.subscription.reconciled" || got.Outcome != store.BillingOutcomeFailure || !got.ProviderCreatedAt.Equal(now) {
		t.Fatalf("normalized poll event = %+v", got)
	}
}

// The poll records whether each workspace still has a payment method to charge,
// so a removal or a new card whose webhook was missed still reaches the gate.
func TestReconcilerRecordsPaymentMethodPresence(t *testing.T) {
	for _, present := range []bool{false, true} {
		s := &reconcileCapture{mappings: []store.BillingProviderMapping{{WorkspaceID: "tea-a", CustomerID: "cus_1", SubscriptionID: "sub_1"}}}
		r := &Reconciler{Store: s, Provider: &snapshotCapture{present: present}, GracePeriod: time.Hour}
		if err := r.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got, recorded := s.present["tea-a"]; !recorded || got != present {
			t.Fatalf("recorded presence = %v (recorded %v), want %v", got, recorded, present)
		}
	}
}

// One poll reads the Subscription's default payment method and, expanded in
// the same request, the Customer's: either is enough to charge.
func TestBillingSnapshotReadsPaymentMethodPresence(t *testing.T) {
	for _, tc := range []struct {
		name, subscriptionPM, customerPM string
		want                             bool
	}{
		{"both", `"pm_1"`, `"pm_1"`, true},
		{"subscription only", `"pm_1"`, `null`, true},
		{"customer only", `null`, `"pm_1"`, true},
		{"removed", `null`, `null`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, stub := newStripeTest(t, func(_, path string) (int, string) {
				if path != "/v1/subscriptions/sub_1" {
					return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
				}
				return 200, fmt.Sprintf(`{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"},"default_payment_method":%s,"customer":{"id":"cus_1","object":"customer","invoice_settings":{"default_payment_method":%s}}}`, tc.subscriptionPM, tc.customerPM)
			})
			got, err := c.BillingSnapshot(context.Background(), store.BillingProviderMapping{WorkspaceID: "tea-a", CustomerID: "cus_1", SubscriptionID: "sub_1"}, time.Now())
			if err != nil || got.PaymentMethodPresent != tc.want {
				t.Fatalf("snapshot = %+v, %v; want present %v", got, err, tc.want)
			}
			// Unexpanded, the Customer is only an id and every card held there
			// would read as removed.
			if q, _ := url.QueryUnescape(strings.Join(stub.queriesFor("/v1/subscriptions/sub_1"), "")); !strings.Contains(q, "]=customer") {
				t.Fatalf("query = %q, want the Customer expanded", q)
			}
		})
	}
}

func TestReconcilerScopesThePollToTheProvidersLivemode(t *testing.T) {
	// A test→live cutover leaves other-mode mappings behind; the poll must ask
	// the store only for the mode the provider's key can retrieve.
	for _, livemode := range []bool{false, true} {
		s := &reconcileCapture{}
		r := &Reconciler{Store: s, Provider: &snapshotCapture{}, ExpectedLivemode: livemode}
		if err := r.RunOnce(context.Background()); err != nil {
			t.Fatalf("RunOnce(livemode=%t): %v", livemode, err)
		}
		if len(s.listedLivemode) != 1 || s.listedLivemode[0] != livemode {
			t.Fatalf("listed livemode = %v, want [%t]", s.listedLivemode, livemode)
		}
	}
}
