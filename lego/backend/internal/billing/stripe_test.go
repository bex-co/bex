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
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	stripe "github.com/stripe/stripe-go/v86"
	"github.com/stripe/stripe-go/v86/webhook"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// stripeStub is a path-routed http.RoundTripper returning canned Stripe JSON.
type stripeStub struct {
	mu      sync.Mutex
	hits    []string // request paths, in order
	bodies  []string // POST bodies, in order
	headers []http.Header
	queries []string // raw query strings, in order
	route   func(method, path string) (status int, body string)
}

func (s *stripeStub) RoundTrip(req *http.Request) (*http.Response, error) {
	var body string
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		_ = req.Body.Close()
		body = string(b)
	}
	s.mu.Lock()
	s.hits = append(s.hits, req.URL.Path)
	s.bodies = append(s.bodies, body)
	s.headers = append(s.headers, req.Header.Clone())
	s.queries = append(s.queries, req.URL.RawQuery)
	s.mu.Unlock()
	status, respBody := s.route(req.Method, req.URL.Path)
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: h, Body: io.NopCloser(strings.NewReader(respBody)), Request: req}, nil
}

func (s *stripeStub) requests(path string) []struct {
	body   string
	header http.Header
} {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]struct {
		body   string
		header http.Header
	}, 0)
	for i, hit := range s.hits {
		if hit == path {
			out = append(out, struct {
				body   string
				header http.Header
			}{body: s.bodies[i], header: s.headers[i]})
		}
	}
	return out
}

// queriesFor is the raw query string of every request to path, in order.
func (s *stripeStub) queriesFor(path string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for i, hit := range s.hits {
		if hit == path {
			out = append(out, s.queries[i])
		}
	}
	return out
}

func (s *stripeStub) count(substr string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, p := range s.hits {
		if strings.Contains(p, substr) {
			n++
		}
	}
	return n
}

func newStripeTest(t *testing.T, route func(method, path string) (int, string)) (*StripeClient, *stripeStub) {
	t.Helper()
	stub := &stripeStub{route: route}
	c := NewStripe(StripeConfig{
		SecretKey:         "sk_test_x",
		HTTPClient:        &http.Client{Transport: stub},
		BaseURL:           "https://stub.stripe.test",
		MaxNetworkRetries: stripe.Int64(0),
	})
	if c == nil {
		t.Fatal("NewStripe returned nil for a non-empty key")
	}
	return c, stub
}

type billingStateStoreFake struct {
	boundWorkspaces    []string
	boundAt            []time.Time
	checkoutsStarted   []string
	checkoutStartedErr error
	mappings           []store.BillingProviderMapping
	settling           map[string]time.Time
	present            []bool
	presentErr         error
	eligibility        store.PaymentEligibility
}

func (f *billingStateStoreFake) PaymentEligibility(context.Context, string) (store.PaymentEligibility, error) {
	return f.eligibility, nil
}

func (f *billingStateStoreFake) SetPaymentMethodPresent(_ context.Context, _ string, present bool, _ time.Time) error {
	f.present = append(f.present, present)
	return f.presentErr
}

func (f *billingStateStoreFake) MarkBillingSettling(_ context.Context, workspaceID string, until time.Time) error {
	if f.settling == nil {
		f.settling = map[string]time.Time{}
	}
	f.settling[workspaceID] = until
	return nil
}

func (f *billingStateStoreFake) MarkCheckoutStarted(_ context.Context, workspaceID string, _ time.Time) error {
	f.checkoutsStarted = append(f.checkoutsStarted, workspaceID)
	return f.checkoutStartedErr
}

func (f *billingStateStoreFake) UpsertBillingProviderMapping(_ context.Context, m store.BillingProviderMapping) error {
	f.mappings = append(f.mappings, m)
	return nil
}

func (f *billingStateStoreFake) BillingCustomerID(_ context.Context, workspaceID string, _ bool) (string, bool, error) {
	for i := len(f.mappings) - 1; i >= 0; i-- {
		if f.mappings[i].WorkspaceID == workspaceID {
			return f.mappings[i].CustomerID, true, nil
		}
	}
	return "", false, nil
}

func (f *billingStateStoreFake) EnsureBillingLifecycle(_ context.Context, workspaceID string) (store.BillingLifecycle, error) {
	return store.BillingLifecycle{WorkspaceID: workspaceID}, nil
}

func (f *billingStateStoreFake) SetPaymentMethodBound(_ context.Context, workspaceID string, at time.Time) error {
	f.boundWorkspaces = append(f.boundWorkspaces, workspaceID)
	f.boundAt = append(f.boundAt, at)
	return nil
}

func TestNewStripeDisabledWhenKeyUnset(t *testing.T) {
	if c := NewStripe(StripeConfig{SecretKey: ""}); c != nil {
		t.Fatalf("NewStripe with empty key = %v, want nil (disabled)", c)
	}
}

func TestStripeEnsureCustomerCreatesAndCaches(t *testing.T) {
	c, stub := newStripeTest(t, func(_ string, path string) (int, string) {
		switch {
		case strings.Contains(path, "/customers/search"):
			return 200, `{"object":"search_result","data":[],"has_more":false,"url":"/v1/customers/search"}`
		case strings.Contains(path, "/customers"):
			return 200, `{"id":"cus_123","object":"customer"}`
		default:
			return 200, "{}"
		}
	})
	ctx := context.Background()
	if err := c.EnsureCustomer(ctx, "tea-abc"); err != nil {
		t.Fatalf("EnsureCustomer: %v", err)
	}
	if id, ok := c.lookupCustomer("tea-abc"); !ok || id != "cus_123" {
		t.Fatalf("cached customer = %q,%v, want cus_123", id, ok)
	}
	// Second call served from cache — no more search/create.
	if err := c.EnsureCustomer(ctx, "tea-abc"); err != nil {
		t.Fatalf("EnsureCustomer (2nd): %v", err)
	}
	if stub.count("/customers") != 2 { // one search + one create, total, not four
		t.Fatalf("customer API calls = %d, want 2 (cached second time)", stub.count("/customers"))
	}
}

func TestStripeEnsureCustomerRecoversViaSearch(t *testing.T) {
	c, stub := newStripeTest(t, func(_ string, path string) (int, string) {
		if strings.Contains(path, "/customers/search") {
			return 200, `{"object":"search_result","data":[{"id":"cus_existing","object":"customer"}],"has_more":false,"url":"/v1/customers/search"}`
		}
		return 200, `{"id":"cus_new","object":"customer"}`
	})
	if err := c.EnsureCustomer(context.Background(), "tea-abc"); err != nil {
		t.Fatalf("EnsureCustomer: %v", err)
	}
	if id, _ := c.lookupCustomer("tea-abc"); id != "cus_existing" {
		t.Fatalf("recovered customer = %q, want cus_existing (no create)", id)
	}
	if stub.count("/customers/search") != 1 {
		t.Fatalf("search calls = %d, want 1", stub.count("/customers/search"))
	}
}

func TestStripeEnsureCustomerRejectsDuplicateMetadataMatches(t *testing.T) {
	c, _ := newStripeTest(t, func(_ string, path string) (int, string) {
		if strings.Contains(path, "/customers/search") {
			return 200, `{"object":"search_result","data":[{"id":"cus_one","object":"customer"},{"id":"cus_two","object":"customer"}],"has_more":false,"url":"/v1/customers/search"}`
		}
		return 500, `{"error":{"type":"api_error","message":"must not create"}}`
	})
	err := c.EnsureCustomer(context.Background(), "tea-abc")
	if err == nil || !strings.Contains(err.Error(), "has 2 Customers") {
		t.Fatalf("EnsureCustomer duplicate metadata matches = %v, want explicit ambiguity error", err)
	}
}

func TestStripeIngestBatchEmitsMeterEvents(t *testing.T) {
	c, stub := newStripeTest(t, func(_ string, path string) (int, string) {
		switch {
		case strings.Contains(path, "/customers/search"):
			return 200, `{"object":"search_result","data":[],"has_more":false,"url":"/v1/customers/search"}`
		case strings.Contains(path, "/customers"):
			return 200, `{"id":"cus_1","object":"customer"}`
		case strings.Contains(path, "/billing/meter_events"):
			return 200, `{"object":"billing.meter_event","identifier":"x"}`
		default:
			return 200, "{}"
		}
	})
	ctx := context.Background()
	if err := c.EnsureCustomer(ctx, "tea-a"); err != nil {
		t.Fatalf("EnsureCustomer: %v", err)
	}
	w := time.Date(2026, 7, 19, 1, 0, 0, 0, time.UTC)
	events := []Event{
		{TransactionID: "tx1", CustomerID: "tea-a", EventType: "instance_seconds", Timestamp: w, Properties: map[string]string{"tier": "starter", "resource_kind": "service", "value": "3600"}},
		{TransactionID: "tx2", CustomerID: "tea-a", EventType: "egress_bytes", Timestamp: w, Properties: map[string]string{"value": "1073741824"}}, // 1 GiB
	}
	result := c.IngestBatch(ctx, events)
	if len(result.Failed) != 0 || len(result.Accepted) != len(events) {
		t.Fatalf("IngestBatch result = %+v", result)
	}
	if got := stub.count("/billing/meter_events"); got != 2 {
		t.Fatalf("meter events posted = %d, want 2", got)
	}
	// The payload carries the resolved customer, the composed per-tier meter
	// name, and the re-based value (1 GiB → "1").
	stub.mu.Lock()
	joined := strings.Join(stub.bodies, "\n")
	stub.mu.Unlock()
	for _, want := range []string{"cus_1", "instance_seconds.service.starter", "egress_gib", "payload[value]=1&"} {
		if !strings.Contains(joined+"&", want) {
			t.Fatalf("meter-event body missing %q: %s", want, joined)
		}
	}
}

func TestStripeMeterEventMapping(t *testing.T) {
	sandboxSwitch := pricing.Default.SandboxUsageBilledFrom()
	agentSwitch := pricing.Default.AgentSandboxUsageBilledFrom()
	cases := []struct {
		name              string
		e                 Event
		wantName, wantVal string
		wantSkip          bool
	}{
		{"instance per-tier", Event{EventType: "instance_seconds", Properties: map[string]string{"tier": "pro-plus", "resource_kind": "service", "value": "3600"}}, "instance_seconds.service.pro-plus", "3600", false},
		{"instance postgres", Event{EventType: "instance_seconds", Properties: map[string]string{"tier": "basic-1gb", "resource_kind": "postgres", "value": "60"}}, "instance_seconds.postgres.basic-1gb", "60", false},
		{"free tier skipped", Event{EventType: "instance_seconds", Properties: map[string]string{"tier": "free", "resource_kind": "service", "value": "3600"}}, "", "", true},
		// w4/m715: cron_instance_seconds rides instance_seconds.service.<tier> scaled by cronRate / computeRate.
		{"cron standard scaled onto tier compute meter", Event{EventType: store.UsageKindCronInstanceSeconds, Properties: map[string]string{"tier": "standard", "resource_kind": "service", "value": "3600"}}, "instance_seconds.service.standard", mustCronUnits(t, "standard", "3600"), false},
		{"cron free tier skipped", Event{EventType: store.UsageKindCronInstanceSeconds, Properties: map[string]string{"tier": "free", "resource_kind": "service", "value": "3600"}}, "", "", true},
		{"cron unknown tier skipped", Event{EventType: store.UsageKindCronInstanceSeconds, Properties: map[string]string{"tier": "mystery", "resource_kind": "service", "value": "3600"}}, "", "", true},
		{"cron non-service kind skipped", Event{EventType: store.UsageKindCronInstanceSeconds, Properties: map[string]string{"tier": "standard", "resource_kind": "postgres", "value": "3600"}}, "", "", true},
		{"egress re-based to GiB", Event{EventType: "egress_bytes", Properties: map[string]string{"value": "2147483648"}}, "egress_gib", "2", false},
		{"egress rounded to Stripe precision", Event{EventType: "egress_bytes", Properties: map[string]string{"value": "1528842059"}}, "egress_gib", "1.423845122568", false},
		{"single byte retained", Event{EventType: "egress_bytes", Properties: map[string]string{"value": "1"}}, "egress_gib", "0.000000000931", false},
		// w9/m1191: 3 TiB and 1000 bytes is 3072 GiB, four digits, which
		// leave 11 decimals of Stripe's 15 digits
		// (scripts/test_stripe_billing_reconcile.py pins the same value).
		{"egress fitted to 15 digits", Event{EventType: "egress_bytes", Properties: map[string]string{"value": "3298534883328"}}, "egress_gib", "3072", false},
		{"egress over a thousand GiB fitted to 15 digits", Event{EventType: "egress_bytes", Properties: map[string]string{"value": "3298534884328"}}, "egress_gib", "3072.00000093132", false},
		{"storage re-based to GB-hours", Event{EventType: "storage_gb_seconds", Properties: map[string]string{"value": "7200"}}, "storage_gb_hours", "2", false},
		// w4/427: a Free datastore's included storage has no meter; paid storage keeps it.
		{"free postgres storage skipped", Event{EventType: "storage_gb_seconds", Properties: map[string]string{"tier": "free", "resource_kind": "postgres", "value": "7200"}}, "", "", true},
		{"free key value storage skipped", Event{EventType: "storage_gb_seconds", Properties: map[string]string{"tier": "free", "resource_kind": "keyvalue", "value": "7200"}}, "", "", true},
		{"paid postgres storage sent", Event{EventType: "storage_gb_seconds", Properties: map[string]string{"tier": "basic-256mb", "resource_kind": "postgres", "value": "7200"}}, "storage_gb_hours", "2", false},
		{"storage rounded to Stripe precision", Event{EventType: "storage_gb_seconds", Properties: map[string]string{"value": "1"}}, "storage_gb_hours", "0.000277777778", false},
		// w4/m713: from the switch a Postgres's capacity bills on the same
		// GB-hour meter (a full hour of 10 GB is 10 GB-hours) and the used
		// bytes the outbox marks Unbilled are never sent, a Key Value's
		// included; a Free Postgres's capacity is included at $0.
		{"paid postgres capacity re-based to GB-hours", Event{EventType: "storage_capacity_gb_seconds", Properties: map[string]string{"tier": "basic-1gb", "resource_kind": "postgres", "value": "36000"}}, "storage_gb_hours", "10", false},
		{"free postgres capacity skipped", Event{EventType: "storage_capacity_gb_seconds", Properties: map[string]string{"tier": "free", "resource_kind": "postgres", "value": "3600"}}, "", "", true},
		{"key value capacity skipped", Event{EventType: "storage_capacity_gb_seconds", Properties: map[string]string{"tier": "starter", "resource_kind": "key_value", "value": "3600"}}, "", "", true},
		{"capacity before the switch skipped", Event{EventType: "storage_capacity_gb_seconds", Unbilled: true, Properties: map[string]string{"tier": "basic-1gb", "resource_kind": "postgres", "value": "36000"}}, "", "", true},
		{"postgres used bytes from the switch skipped", Event{EventType: "storage_gb_seconds", Unbilled: true, Properties: map[string]string{"tier": "basic-1gb", "resource_kind": "postgres", "value": "7200"}}, "", "", true},
		{"key value used bytes from the switch skipped", Event{EventType: "storage_gb_seconds", Unbilled: true, Properties: map[string]string{"tier": "starter", "resource_kind": "key_value", "value": "3600"}}, "", "", true},
		{"build unchanged", Event{EventType: "build_seconds", Properties: map[string]string{"value": "120"}}, "build_seconds", "120", false},
		{"sandbox weighted seconds unchanged", Event{EventType: "sandbox_compute_seconds", Properties: map[string]string{"value": "1990800"}}, "sandbox_compute_seconds", "1990800", false},
		// w22/m314: sandbox CPU and memory recorded before billing switched to
		// use were charged by the weighted meter and are never sent. From the
		// switch on both ride that meter as the weighted units that cost the
		// same ($0.014 for 600 CPU-seconds, $0.0266 for 2 GiB-hours), never
		// under their own names, where no Stripe meter exists. Each value is
		// rounded in its 15th digit, the most Stripe accepts (w9/m1191).
		{"sandbox memory before the switch skipped", Event{EventType: "sandbox_memory_gb_seconds", Timestamp: sandboxSwitch.Add(-time.Hour), Properties: map[string]string{"resource_kind": "sandbox", "value": "7200"}}, "", "", true},
		{"sandbox cpu before the switch skipped", Event{EventType: "sandbox_cpu_seconds", Timestamp: sandboxSwitch.Add(-time.Hour), Properties: map[string]string{"resource_kind": "sandbox", "value": "600"}}, "", "", true},
		{"sandbox memory with no window skipped", Event{EventType: "sandbox_memory_gb_seconds", Properties: map[string]string{"resource_kind": "sandbox", "value": "7200"}}, "", "", true},
		{"sandbox cpu billed on the weighted meter", Event{EventType: "sandbox_cpu_seconds", Timestamp: sandboxSwitch, Properties: map[string]string{"resource_kind": "sandbox", "value": "600"}}, "sandbox_compute_seconds", "563128.491620112", false},
		{"sandbox memory billed on the weighted meter", Event{EventType: "sandbox_memory_gb_seconds", Timestamp: sandboxSwitch.Add(48 * time.Hour), Properties: map[string]string{"resource_kind": "sandbox", "value": "7200"}}, "sandbox_compute_seconds", "1069944.13407821", false},
		// w6/m566: an agent session's sandbox kept the weighted charge until its
		// own switch, and its CPU and memory before it, recorded beside it
		// marked unbilled, are never sent, whatever their hour. From it the
		// meter writes them unmarked, and they ride the weighted meter as any
		// sandbox's do: the priced amount ÷ sandbox.usdPerWeightedSecond.
		{"agent sandbox cpu before its switch skipped", Event{EventType: "sandbox_cpu_seconds", Timestamp: agentSwitch.Add(-time.Hour), Unbilled: true, Properties: map[string]string{"resource_kind": "sandbox", "value": "600"}}, "", "", true},
		{"agent sandbox memory before its switch skipped", Event{EventType: "sandbox_memory_gb_seconds", Timestamp: agentSwitch.Add(-time.Hour), Unbilled: true, Properties: map[string]string{"resource_kind": "sandbox", "value": "7200"}}, "", "", true},
		{"agent sandbox cpu from its switch billed on the weighted meter", Event{EventType: "sandbox_cpu_seconds", Timestamp: agentSwitch, Properties: map[string]string{"resource_kind": "sandbox", "value": "600"}}, "sandbox_compute_seconds", "563128.491620112", false},
		{"agent sandbox memory from its switch billed on the weighted meter", Event{EventType: "sandbox_memory_gb_seconds", Timestamp: agentSwitch, Properties: map[string]string{"resource_kind": "sandbox", "value": "28800"}}, "sandbox_compute_seconds", "4279776.53631285", false},
		// ADR112 D8: the object storage meters are shadow meters. They are skipped,
		// never sent to Stripe under their own names (the default branch would),
		// whatever the quantity.
		{"object storage GB-seconds shadow meter skipped", Event{EventType: "object_storage_gb_seconds", Properties: map[string]string{"resource_kind": "object_storage", "value": "864000"}}, "", "", true},
		{"object storage ingress shadow meter skipped", Event{EventType: "object_storage_ingress_bytes", Properties: map[string]string{"resource_kind": "object_storage", "value": "5368709120"}}, "", "", true},
		{"object storage egress shadow meter skipped", Event{EventType: "object_storage_egress_bytes", Properties: map[string]string{"resource_kind": "object_storage", "value": "5368709120"}}, "", "", true},
		// A suspended sandbox's retained image bills on its own GB-hour meter.
		{"sandbox snapshot storage re-based to GB-hours", Event{EventType: "sandbox_snapshot_gb_seconds", Properties: map[string]string{"resource_kind": "sandbox", "value": "864000"}}, "sandbox_snapshot_gb_hours", "240", false},
		// w7/m429: the custom domains above the plan's included count, re-based
		// to domain-hours (an hour of one domain over the count is 1).
		{"custom domains re-based to domain-hours", Event{EventType: "custom_domain_seconds", Properties: map[string]string{"resource_kind": "custom_domains", "value": "5400"}}, "custom_domain_hours", "1.5", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name, val, skip := stripeMeterEvent(tc.e)
			if skip != tc.wantSkip || name != tc.wantName || val != tc.wantVal {
				t.Fatalf("got (%q,%q,%v), want (%q,%q,%v)", name, val, skip, tc.wantName, tc.wantVal, tc.wantSkip)
			}
		})
	}
}

func mustCronUnits(t *testing.T, tier, secs string) string {
	t.Helper()
	u, ok := pricing.Default.CronComputeUnits(tier, secs)
	if !ok {
		t.Fatalf("CronComputeUnits(%q, %q) failed", tier, secs)
	}
	return u
}

// w4/m715 t003: every paid cron tier exports onto instance_seconds.service.<tier>
// with exact scaled units matching cronRate × seconds, without adding any new
// Stripe catalog item (TestCatalogFitsOneSubscription stays at 20).
func TestCronInstanceSecondsExportsOnTierComputeMeter(t *testing.T) {
	for _, tier := range []string{"starter", "standard", "pro", "pro-plus", "pro-max", "pro-ultra"} {
		e := Event{
			EventType: store.UsageKindCronInstanceSeconds,
			Properties: map[string]string{
				"tier":          tier,
				"resource_kind": store.ResourceKindService,
				"value":         "3600",
			},
		}
		name, val, skip := stripeMeterEvent(e)
		if skip || name != "instance_seconds.service."+tier {
			t.Fatalf("tier %s: got (%q, %q, skip=%v), want instance_seconds.service.%s", tier, name, val, skip, tier)
		}
		// The scaled units, fitted to Stripe's 15 digits (w9/m1191): an
		// hour of cron already needs 16.
		want, _ := fitMeterValue(mustCronUnits(t, tier, "3600"))
		if val != want {
			t.Errorf("tier %s: exported units = %q, want %q", tier, val, want)
		}
	}
}

// The object storage meters (ADR112 D8) ride the same usage_hourly outbox as
// every meter. They are accepted locally, so they never sit in it, and no request
// reaches Stripe, which has no meter for them: sent under their own names each
// would be a permanent rejection.
func TestStripeIngestBatchAcceptsObjectStorageShadowMetersWithoutCallingStripe(t *testing.T) {
	var calls atomic.Int32
	c, _ := newStripeTest(t, func(string, string) (int, string) {
		calls.Add(1)
		return 500, `{"error":{"type":"api_error","message":"a shadow meter reached Stripe"}}`
	})
	var events []Event
	for i, kind := range []string{"object_storage_gb_seconds", "object_storage_ingress_bytes", "object_storage_egress_bytes"} {
		events = append(events, Event{
			TransactionID: fmt.Sprintf("tx%d", i), CustomerID: "tea-a", EventType: kind, Timestamp: time.Now(),
			Properties: map[string]string{"resource_kind": "object_storage", "value": "123456"},
		})
	}
	result := c.IngestBatch(context.Background(), events)
	if len(result.Accepted) != 3 || len(result.Failed) != 0 {
		t.Fatalf("IngestBatch = %+v, want all three accepted locally", result)
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("%d requests reached Stripe for shadow meters", n)
	}
}

func TestStripeIngestBatchDeadLettersPermanent4xx(t *testing.T) {
	c, _ := newStripeTest(t, func(_ string, path string) (int, string) {
		if strings.Contains(path, "/billing/meter_events") {
			return 400, `{"error":{"type":"invalid_request_error","message":"bad event"}}`
		}
		return 200, `{"id":"cus_1","object":"customer"}`
	})
	c.storeCustomer("tea-a", "cus_1") // pre-seed the customer cache
	// A permanent 400 is returned as a per-event durable-reject candidate.
	result := c.IngestBatch(context.Background(), []Event{
		{TransactionID: "tx1", CustomerID: "tea-a", EventType: "instance_seconds", Timestamp: time.Now(), Properties: map[string]string{"tier": "starter", "resource_kind": "service", "value": "1"}},
	})
	if len(result.Accepted) != 0 || len(result.Failed) != 1 || !result.Failed[0].Permanent {
		t.Fatalf("IngestBatch on 400 = %+v, want one permanent failure", result)
	}
}

func TestStripeIngestBatchTreatsDuplicateIdentifierAsAccepted(t *testing.T) {
	// The first case is the shape production actually observed (.pm/w3/036): the
	// v1 meter-event API answers a duplicate identifier with a bare
	// invalid_request_error and no `code`. Matching only the code dead-lettered
	// 257 already-billed rows, so both shapes must resolve to accepted.
	for name, body := range map[string]string{
		"bare invalid_request_error": `{"error":{"type":"invalid_request_error","message":"An event already exists with identifier 4c0becfc6f2ac7b42fda22a3a2880509fca16fa67230490a36c51ad7912e03aa."}}`,
		"duplicate_meter_event code": `{"error":{"type":"invalid_request_error","code":"duplicate_meter_event","message":"already submitted"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := newStripeTest(t, func(_ string, path string) (int, string) {
				if strings.Contains(path, "/billing/meter_events") {
					return 400, body
				}
				return 200, `{"id":"cus_1","object":"customer"}`
			})
			c.storeCustomer("tea-a", "cus_1")
			result := c.IngestBatch(context.Background(), []Event{
				{TransactionID: "tx1", CustomerID: "tea-a", EventType: "instance_seconds", Timestamp: time.Now(), Properties: map[string]string{"tier": "starter", "resource_kind": "service", "value": "1"}},
			})
			if len(result.Accepted) != 1 || result.Accepted[0] != "tx1" || len(result.Failed) != 0 {
				t.Fatalf("IngestBatch duplicate result = %+v, want accepted tx1", result)
			}
		})
	}
}

func TestStripeIngestBatchReturnsRetryableResultOnTransient(t *testing.T) {
	c, _ := newStripeTest(t, func(_ string, path string) (int, string) {
		if strings.Contains(path, "/billing/meter_events") {
			return 500, `{"error":{"type":"api_error","message":"boom"}}`
		}
		return 200, `{"id":"cus_1","object":"customer"}`
	})
	c.storeCustomer("tea-a", "cus_1")
	result := c.IngestBatch(context.Background(), []Event{
		{TransactionID: "tx1", CustomerID: "tea-a", EventType: "instance_seconds", Timestamp: time.Now(), Properties: map[string]string{"tier": "starter", "resource_kind": "service", "value": "1"}},
	})
	if len(result.Accepted) != 0 || len(result.Failed) != 1 || result.Failed[0].Permanent {
		t.Fatalf("IngestBatch on 5xx = %+v, want one retryable failure", result)
	}
}

func TestStripeEnsureContractCreatesCompleteSubscription(t *testing.T) {
	catalog := stripePriceCatalogJSON(t, pricing.Default.BillableMeterNames())
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && strings.Contains(path, "/subscriptions"):
			return 200, `{"object":"list","data":[],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodGet && strings.Contains(path, "/prices"):
			return 200, catalog
		case method == http.MethodPost && strings.Contains(path, "/subscriptions"):
			return 200, `{"id":"sub_123","object":"subscription","status":"active"}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	if err := c.EnsureContract(context.Background(), "tea-a"); err != nil {
		t.Fatalf("EnsureContract: %v", err)
	}
	stub.mu.Lock()
	bodies := strings.Join(stub.bodies, "\n")
	stub.mu.Unlock()
	for _, want := range []string{"customer=cus_1", "metadata[bex_workspace]=tea-a", "metadata[bex_billing_contract]=true"} {
		if !strings.Contains(bodies, want) {
			t.Fatalf("subscription body missing %q: %s", want, bodies)
		}
	}
	if got := strings.Count(bodies, "items["); got != len(pricing.Default.BillableMeterNames()) {
		t.Fatalf("subscription item fields = %d, want %d: %s", got, len(pricing.Default.BillableMeterNames()), bodies)
	}
}

func TestStripeEnsureContractReusesExistingAfterRestart(t *testing.T) {
	names := pricing.Default.BillableMeterNames()
	catalog := stripePriceCatalogJSON(t, names)
	items := stripeSubscriptionItemsJSON(t, len(names), nil)
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/prices":
			return 200, catalog
		case method == http.MethodGet && path == "/v1/subscription_items":
			return 200, items
		}
		if method == http.MethodGet && strings.Contains(path, "/subscriptions") {
			return 200, `{"object":"list","data":[{"id":"sub_existing","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		}
		return 500, `{"error":{"type":"api_error","message":"should not create a subscription or item"}}`
	})
	c.storeCustomer("tea-a", "cus_1")
	if err := c.EnsureContract(context.Background(), "tea-a"); err != nil {
		t.Fatalf("EnsureContract: %v", err)
	}
	// A complete existing contract is only read: its items are compared with
	// the catalog (w2/m171) and nothing is written.
	stub.mu.Lock()
	for i, body := range stub.bodies {
		if body != "" {
			t.Errorf("unexpected write %s: %s", stub.hits[i], body)
		}
	}
	stub.mu.Unlock()
	if got := stub.count("/subscriptions"); got != 1 {
		t.Fatalf("subscription calls = %d, want list only", got)
	}
}

func TestStripeEnsureContractRejectsIncompleteCatalog(t *testing.T) {
	names := pricing.Default.BillableMeterNames()
	catalog := stripePriceCatalogJSON(t, names[:len(names)-1])
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && strings.Contains(path, "/subscriptions"):
			return 200, `{"object":"list","data":[],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodGet && strings.Contains(path, "/prices"):
			return 200, catalog
		default:
			return 500, `{"error":{"type":"api_error","message":"subscription must not be created"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	if err := c.EnsureContract(context.Background(), "tea-a"); err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Fatalf("EnsureContract incomplete catalog = %v, want missing-price error", err)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	for i, path := range stub.hits {
		if strings.Contains(path, "/subscriptions") && i < len(stub.bodies) && stub.bodies[i] != "" {
			t.Fatalf("unexpected subscription create body: %s", stub.bodies[i])
		}
	}
}

// ADR091 D3: until the Stripe catalog carries the agent model cost Price, a
// held meter is left out of the catalog bex resolves, so Subscriptions keep
// working against a catalog that lacks it (instead of failing "is missing").
func TestStripeResolvePriceIDsSkipsHeldMeters(t *testing.T) {
	var unheld []string
	for _, name := range pricing.Default.BillableMeterNames() {
		if name != store.UsageKindAgentModelCostMicroUSD {
			unheld = append(unheld, name)
		}
	}
	if len(unheld) == len(pricing.Default.BillableMeterNames()) {
		t.Fatal("the sheet must bill agent_model_cost_microusd for this test to mean anything")
	}
	catalog := stripePriceCatalogJSON(t, unheld)
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		if method == http.MethodGet && strings.Contains(path, "/prices") {
			return 200, catalog
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	if _, err := c.resolvePriceIDs(context.Background()); err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Fatalf("unheld resolve against a catalog without the cost Price = %v, want missing-price error", err)
	}
	c.heldMeters = []string{store.UsageKindAgentModelCostMicroUSD}
	ids, err := c.resolvePriceIDs(context.Background())
	if err != nil || len(ids) != len(unheld) {
		t.Fatalf("held resolve = %d ids, %v; want %d ids", len(ids), err, len(unheld))
	}
}

func TestStripeCompCustomerAppliesCouponIdempotently(t *testing.T) {
	names := pricing.Default.BillableMeterNames()
	catalog := stripePriceCatalogJSON(t, names)
	items := stripeSubscriptionItemsJSON(t, len(names), nil)
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/prices":
			return 200, catalog
		case method == http.MethodGet && path == "/v1/subscription_items":
			return 200, items
		}
		if method == http.MethodGet && path == "/v1/subscriptions" {
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		}
		if method == http.MethodPost && path == "/v1/subscriptions/sub_1" {
			return 200, `{"id":"sub_1","object":"subscription","status":"active"}`
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	c.storeCustomer("tea-a", "cus_1")
	if err := c.CompCustomer(context.Background(), "tea-a"); err != nil {
		t.Fatalf("CompCustomer: %v", err)
	}
	stub.mu.Lock()
	bodies := strings.Join(stub.bodies, "\n")
	stub.mu.Unlock()
	for _, want := range []string{"discounts[0][coupon]=bex-comp-100", "proration_behavior=none"} {
		if !strings.Contains(bodies, want) {
			t.Fatalf("comp body missing %q: %s", want, bodies)
		}
	}
}

func TestStripeBillingForReadsPreviewAndFinalizedInvoices(t *testing.T) {
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodPost && path == "/v1/invoices/create_preview":
			return 200, `{"id":"upcoming_in_1","object":"invoice","currency":"usd","subtotal":1234,"total":1234,"amount_due":1234,"period_start":1782864000,"period_end":1785542400,"status":"draft"}`
		case method == http.MethodGet && path == "/v1/invoices":
			return 200, `{"object":"list","data":[{"id":"in_draft","object":"invoice","currency":"usd","subtotal":999,"total":999,"amount_due":999,"period_start":1780272000,"period_end":1782864000,"status":"draft"},{"id":"in_paid","object":"invoice","currency":"usd","subtotal":4000,"total":4000,"amount_due":4000,"period_start":1780272000,"period_end":1782864000,"status":"paid"}],"has_more":false,"url":"/v1/invoices"}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	b, err := c.BillingFor(context.Background(), "tea-a", time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("BillingFor: %v", err)
	}
	if b == nil || b.CurrentCost == nil || b.CurrentCost.AmountUSD != "12.34" || b.CurrentCost.Currency != "USD" {
		t.Fatalf("current billing = %+v", b)
	}
	if len(b.Invoices) != 1 || b.Invoices[0].ID != "in_paid" || b.Invoices[0].Status != "PAID" || b.Invoices[0].AmountUSD != "40.00" {
		t.Fatalf("invoices = %+v", b.Invoices)
	}
}

// Each finalized invoice carries Stripe's own hosted invoice page and PDF links
// (w6/m625: the Billing page's Pay Now and Download PDF); an invoice Stripe
// gave neither keeps both empty, which the JSON omits, never a made-up link.
func TestStripeBillingForCarriesStripesInvoiceLinks(t *testing.T) {
	const (
		hosted = "https://invoice.stripe.com/i/acct_1/test_YWNjdF8x"
		pdf    = "https://pay.stripe.com/invoice/acct_1/test_YWNjdF8x/pdf?s=ap"
	)
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodPost && path == "/v1/invoices/create_preview":
			return 200, `{"id":"upcoming_in_1","object":"invoice","currency":"usd","subtotal":0,"total":0,"amount_due":0,"status":"draft"}`
		case method == http.MethodGet && path == "/v1/invoices":
			return 200, `{"object":"list","data":[` +
				`{"id":"in_open","object":"invoice","currency":"usd","subtotal":4000,"total":4000,"amount_due":4000,"period_start":1782864000,"period_end":1785542400,"status":"open",` +
				`"hosted_invoice_url":"` + hosted + `","invoice_pdf":"` + pdf + `"},` +
				`{"id":"in_void","object":"invoice","currency":"usd","subtotal":500,"total":500,"amount_due":500,"period_start":1780272000,"period_end":1782864000,"status":"void",` +
				`"hosted_invoice_url":null,"invoice_pdf":null}],"has_more":false,"url":"/v1/invoices"}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	b, err := c.BillingFor(context.Background(), "tea-a", time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("BillingFor: %v", err)
	}
	if len(b.Invoices) != 2 || b.Invoices[0].ID != "in_open" || b.Invoices[1].ID != "in_void" {
		t.Fatalf("invoices = %+v, want in_open then in_void", b.Invoices)
	}
	if open := b.Invoices[0]; open.HostedInvoiceURL != hosted || open.InvoicePDFURL != pdf || open.Status != "OPEN" {
		t.Fatalf("open invoice = %+v, want Stripe's hosted page and PDF", open)
	}
	if void := b.Invoices[1]; void.HostedInvoiceURL != "" || void.InvoicePDFURL != "" {
		t.Fatalf("void invoice = %+v, want no links", void)
	}
	raw, err := json.Marshal(b.Invoices[1])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "hostedInvoiceUrl") || strings.Contains(string(raw), "invoicePdfUrl") {
		t.Fatalf("void invoice JSON = %s, want both links omitted", raw)
	}
}

// A threshold charge (a standalone invoice on the customer) is listed beside
// the cycle invoices, labelled as an agent-model charge, newest first, and is
// never listed twice.
func TestStripeBillingForListsAgentModelChargesBesideCycleInvoices(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodPost && path == "/v1/invoices/create_preview":
			return 200, `{"id":"upcoming_in_1","object":"invoice","currency":"usd","subtotal":0,"total":0,"amount_due":0,"status":"draft"}`
		case method == http.MethodGet && path == "/v1/invoices":
			return 200, `{"object":"list","data":[` +
				`{"id":"in_cycle","object":"invoice","currency":"usd","subtotal":4000,"total":4000,"amount_due":4000,"period_start":1780272000,"period_end":1782864000,"status":"paid"},` +
				`{"id":"in_charge","object":"invoice","currency":"usd","subtotal":1000,"total":1000,"amount_due":1000,"period_start":1783000000,"period_end":1783000000,"status":"paid",` +
				`"metadata":{"bex_workspace":"tea-a","bex_agent_model_charge":"true"}}],"has_more":false,"url":"/v1/invoices"}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	b, err := c.BillingFor(context.Background(), "tea-a", time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("BillingFor: %v", err)
	}
	if len(b.Invoices) != 2 ||
		b.Invoices[0].ID != "in_charge" || b.Invoices[0].Kind != InvoiceKindAgentModelCharge || b.Invoices[0].AmountUSD != "10.00" ||
		b.Invoices[1].ID != "in_cycle" || b.Invoices[1].Kind != InvoiceKindCycle {
		t.Fatalf("invoices = %+v, want the charge then the cycle invoice", b.Invoices)
	}
	// The charge list reads the customer's invoices, not the subscription's.
	var customerOnly bool
	for _, q := range stub.queriesFor("/v1/invoices") {
		if strings.Contains(q, "customer=cus_1") && !strings.Contains(q, "subscription=") {
			customerOnly = true
		}
	}
	if !customerOnly {
		t.Fatal("no invoice list without a subscription filter: standalone charges would be missed")
	}
}

// TestStripeBillingForReportsGrossChargeWhenCreditAbsorbsTheInvoice is the
// w6/m98 regression: a $1,000 grant covering the period's whole $74.78 of
// metered usage zeroes Stripe's invoice total, and reading that total as the
// current cost rendered "$0.00 month to date" beside a charge tree summing to
// $74.78. The gross charge, the credit that absorbed it, and the $0.00 due are
// three separate figures now.
func TestStripeBillingForReportsGrossChargeWhenCreditAbsorbsTheInvoice(t *testing.T) {
	const credited = `"subtotal":7478,"total":0,"amount_due":0,` +
		`"total_pretax_credit_amounts":[{"amount":7478,"type":"credit_balance_transaction"}],`
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodPost && path == "/v1/invoices/create_preview":
			return 200, `{"id":"upcoming_in_1","object":"invoice","currency":"usd",` + credited + `"period_start":1782864000,"period_end":1785542400,"status":"draft"}`
		case method == http.MethodGet && path == "/v1/invoices":
			return 200, `{"object":"list","data":[{"id":"in_paid","object":"invoice","currency":"usd",` + credited + `"period_start":1780272000,"period_end":1782864000,"status":"paid"}],"has_more":false,"url":"/v1/invoices"}`
		case method == http.MethodGet && path == "/v1/billing/credit_balance_summary":
			return 200, creditSummaryBody
		case method == http.MethodGet && path == "/v1/billing/credit_grants":
			return 200, creditGrantsBody
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	b, err := c.BillingFor(context.Background(), "tea-a", time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("BillingFor: %v", err)
	}
	if b == nil || b.CurrentCost == nil {
		t.Fatalf("billing = %+v, want a current cost", b)
	}
	if got := *b.CurrentCost; got.AmountUSD != "74.78" || got.CreditsAppliedUSD != "74.78" || got.AmountDueUSD != "0.00" {
		t.Fatalf("current cost = %+v, want gross 74.78 / credit 74.78 / due 0.00", got)
	}
	// finalizedInvoices reads the same three figures, not just the netted total.
	if len(b.Invoices) != 1 {
		t.Fatalf("invoices = %+v, want 1", b.Invoices)
	}
	if got := b.Invoices[0]; got.AmountUSD != "74.78" || got.CreditsAppliedUSD != "74.78" || got.AmountDueUSD != "0.00" {
		t.Fatalf("invoice = %+v, want gross 74.78 / credit 74.78 / due 0.00", got)
	}
}

// TestStripeBillingForDoesNotReportCompDiscountAsCredit guards the other half
// of the split: an ADR040 Mode B comp also zeroes the invoice and also lands in
// Stripe's pretax credit list, but it is a discount, not grant consumption.
// Counting it as credit would tell a comped workspace it had spent credit it
// never held.
func TestStripeBillingForDoesNotReportCompDiscountAsCredit(t *testing.T) {
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodPost && path == "/v1/invoices/create_preview":
			return 200, `{"id":"upcoming_in_1","object":"invoice","currency":"usd","subtotal":7474,"total":0,"amount_due":0,` +
				`"total_pretax_credit_amounts":[{"amount":7474,"type":"discount"}],` +
				`"period_start":1782864000,"period_end":1785542400,"status":"draft"}`
		case method == http.MethodGet && path == "/v1/invoices":
			return 200, `{"object":"list","data":[],"has_more":false,"url":"/v1/invoices"}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	b, err := c.BillingFor(context.Background(), "tea-a", time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("BillingFor: %v", err)
	}
	if b == nil || b.CurrentCost == nil {
		t.Fatalf("billing = %+v, want a current cost", b)
	}
	if got := *b.CurrentCost; got.AmountUSD != "74.74" || got.CreditsAppliedUSD != "0.00" || got.AmountDueUSD != "0.00" {
		t.Fatalf("current cost = %+v, want gross 74.74 / credit 0.00 / due 0.00", got)
	}
}

// Credit-route bodies shared by the w5/m70 credit tests. The stub routes on
// path only, so the aggregate and per-grant balance-summary calls return the
// same body — values chosen so both reads still assert meaningfully.
const (
	creditSummaryBody = `{"object":"billing.credit_balance_summary","livemode":false,"balances":[{"available_balance":{"type":"monetary","monetary":{"currency":"usd","value":2500}},"ledger_balance":{"type":"monetary","monetary":{"currency":"usd","value":2500}}}]}`
	creditGrantsBody  = `{"object":"list","data":[` +
		`{"id":"credgr_forever","object":"billing.credit_grant","name":"comp","effective_at":1,"expires_at":0},` +
		`{"id":"credgr_expiring","object":"billing.credit_grant","name":"welcome","effective_at":1,"expires_at":4102444800},` +
		`{"id":"credgr_voided","object":"billing.credit_grant","name":"revoked","effective_at":1,"voided_at":5},` +
		`{"id":"credgr_expired","object":"billing.credit_grant","name":"old","effective_at":1,"expires_at":10}` +
		`],"has_more":false,"url":"/v1/billing/credit_grants"}`
)

func TestStripeBillingForIncludesCreditBalance(t *testing.T) {
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodPost && path == "/v1/invoices/create_preview":
			return 200, `{"id":"upcoming_in_1","object":"invoice","currency":"usd","subtotal":1234,"total":1234,"amount_due":1234,"period_start":1782864000,"period_end":1785542400,"status":"draft"}`
		case method == http.MethodGet && path == "/v1/invoices":
			return 200, `{"object":"list","data":[],"has_more":false,"url":"/v1/invoices"}`
		case method == http.MethodGet && path == "/v1/billing/credit_balance_summary":
			return 200, creditSummaryBody
		case method == http.MethodGet && path == "/v1/billing/credit_grants":
			return 200, creditGrantsBody
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	b, err := c.BillingFor(context.Background(), "tea-a", time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("BillingFor: %v", err)
	}
	if b == nil || b.Credits == nil {
		t.Fatalf("billing = %+v, want credits block", b)
	}
	if b.Credits.AvailableUSD != "25.00" || b.Credits.Currency != "USD" {
		t.Fatalf("credits = %+v", b.Credits)
	}
	// Voided and already-expired grants are skipped; earliest-expiring active
	// grant sorts first and a never-expiring grant last.
	if len(b.Credits.Grants) != 2 {
		t.Fatalf("grants = %+v, want 2 active", b.Credits.Grants)
	}
	if b.Credits.Grants[0].Name != "welcome" || b.Credits.Grants[0].ExpiresAt != "2100-01-01T00:00:00Z" {
		t.Fatalf("first grant = %+v, want the expiring one first", b.Credits.Grants[0])
	}
	if b.Credits.Grants[1].Name != "comp" || b.Credits.Grants[1].ExpiresAt != "" {
		t.Fatalf("second grant = %+v, want the never-expiring one last", b.Credits.Grants[1])
	}
	if b.Credits.Grants[0].RemainingUSD != "25.00" {
		t.Fatalf("grant remaining = %+v", b.Credits.Grants[0])
	}
}

func TestStripeBillingForZeroCreditBalanceOmitsCredits(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodPost && path == "/v1/invoices/create_preview":
			return 200, `{"id":"upcoming_in_1","object":"invoice","currency":"usd","subtotal":1234,"total":1234,"amount_due":1234,"period_start":1782864000,"period_end":1785542400,"status":"draft"}`
		case method == http.MethodGet && path == "/v1/invoices":
			return 200, `{"object":"list","data":[],"has_more":false,"url":"/v1/invoices"}`
		case method == http.MethodGet && path == "/v1/billing/credit_balance_summary":
			return 200, `{"object":"billing.credit_balance_summary","livemode":false,"balances":[{"available_balance":{"type":"monetary","monetary":{"currency":"usd","value":0}}}]}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	b, err := c.BillingFor(context.Background(), "tea-a", time.Time{}, time.Time{})
	if err != nil || b == nil {
		t.Fatalf("BillingFor = %+v,%v", b, err)
	}
	if b.Credits != nil {
		t.Fatalf("credits = %+v, want omitted at zero balance", b.Credits)
	}
	// A zero aggregate short-circuits before any per-grant reads.
	if got := stub.count("/billing/credit_grants"); got != 0 {
		t.Fatalf("credit_grants calls = %d, want 0", got)
	}
}

func TestStripeBillingForCreditReadFailureDegradesToOmitted(t *testing.T) {
	// e.g. a runtime key without the credit read permission: the credits block
	// is omitted but the invoice preview and history stay intact.
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodPost && path == "/v1/invoices/create_preview":
			return 200, `{"id":"upcoming_in_1","object":"invoice","currency":"usd","subtotal":1234,"total":1234,"amount_due":1234,"period_start":1782864000,"period_end":1785542400,"status":"draft"}`
		case method == http.MethodGet && path == "/v1/invoices":
			return 200, `{"object":"list","data":[],"has_more":false,"url":"/v1/invoices"}`
		case method == http.MethodGet && path == "/v1/billing/credit_balance_summary":
			return 403, `{"error":{"type":"invalid_request_error","code":"more_permissions_required","message":"key lacks billing credit read"}}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	b, err := c.BillingFor(context.Background(), "tea-a", time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("BillingFor must not fail on a credit-only error: %v", err)
	}
	if b == nil || b.CurrentCost == nil || b.CurrentCost.AmountUSD != "12.34" {
		t.Fatalf("billing = %+v, want invoice preview intact", b)
	}
	if b.Credits != nil {
		t.Fatalf("credits = %+v, want omitted on read failure", b.Credits)
	}
}

// newBillingReadTest is a client for tea-a, which has a Subscription, one paid
// cycle invoice, one agent-model charge and two active credit grants. override
// answers a call instead when it returns a status. The state records the
// agent-model credit the read saw.
func newBillingReadTest(t *testing.T, override func(path string) (int, string)) (*StripeClient, *creditRecordingState) {
	t.Helper()
	c, _ := newStripeTest(t, func(_, path string) (int, string) {
		if status, body := override(path); status != 0 {
			return status, body
		}
		switch path {
		case "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case "/v1/invoices/create_preview":
			return 200, `{"id":"upcoming_in_1","object":"invoice","currency":"usd","subtotal":1234,"total":1234,"amount_due":1234,"period_start":1782864000,"period_end":1785542400,"status":"draft"}`
		case "/v1/invoices":
			return 200, `{"object":"list","data":[` +
				`{"id":"in_charge","object":"invoice","currency":"usd","subtotal":1000,"total":1000,"amount_due":1000,"period_start":1781000000,"period_end":1781000000,"status":"paid","metadata":{"` + agentModelChargeMetadataKey + `":"true","bex_workspace":"tea-a"}},` +
				`{"id":"in_cycle","object":"invoice","currency":"usd","subtotal":4000,"total":4000,"amount_due":4000,"period_start":1780272000,"period_end":1782864000,"status":"paid"}` +
				`],"has_more":false,"url":"/v1/invoices"}`
		case "/v1/billing/credit_balance_summary":
			return 200, creditSummaryBody
		case "/v1/billing/credit_grants":
			return 200, creditGrantsBody
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	state := &creditRecordingState{}
	if err := state.UpsertBillingProviderMapping(context.Background(), store.BillingProviderMapping{WorkspaceID: "tea-a", CustomerID: "cus_1"}); err != nil {
		t.Fatal(err)
	}
	c.state = state
	c.metrics = NewMetrics(prometheus.NewRegistry())
	return c, state
}

// Once the Subscription is known, the invoice preview, the two invoice lists
// and the credit balance are read together (w34-routine/553): the fake holds
// each until all four are in flight, which reads made one after another never
// are. The answer is the one the serial reads gave, credits or not.
func TestStripeBillingForReadsInvoicesAndCreditsTogether(t *testing.T) {
	const together = 4
	for _, tc := range []struct {
		name        string
		creditsFail bool
		wantCredits *Credits
	}{
		{name: "credits read", wantCredits: &Credits{AvailableUSD: "25.00", Currency: "USD", Grants: []CreditGrant{
			{Name: "welcome", RemainingUSD: "25.00", ExpiresAt: "2100-01-01T00:00:00Z"},
			{Name: "comp", RemainingUSD: "25.00"},
		}}},
		{name: "credit read fails", creditsFail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var arrived atomic.Int32
			all := make(chan struct{})
			c, state := newBillingReadTest(t, func(path string) (int, string) {
				if path == "/v1/subscriptions" {
					return 0, ""
				}
				if arrived.Add(1) == together {
					close(all)
				}
				select {
				case <-all:
				case <-time.After(5 * time.Second):
					t.Errorf("%s waited 5 s with fewer than %d Stripe calls in flight", path, together)
				}
				if tc.creditsFail && path == "/v1/billing/credit_balance_summary" {
					return 403, `{"error":{"type":"invalid_request_error","code":"more_permissions_required","message":"key lacks billing credit read"}}`
				}
				return 0, ""
			})
			got, err := c.BillingFor(context.Background(), "tea-a", time.Time{}, time.Time{})
			if err != nil {
				t.Fatalf("BillingFor: %v", err)
			}
			want := &Billing{
				CurrentCost: &Amount{AmountUSD: "12.34", CreditsAppliedUSD: "0.00", AmountDueUSD: "12.34", Currency: "USD",
					PeriodStart: "2026-07-01T00:00:00Z", PeriodEnd: "2026-08-01T00:00:00Z"},
				Invoices: []Invoice{
					{ID: "in_charge", Status: "PAID", Kind: InvoiceKindAgentModelCharge, AmountUSD: "10.00", CreditsAppliedUSD: "0.00", AmountDueUSD: "10.00", Currency: "USD",
						PeriodStart: "2026-06-09T10:13:20Z", PeriodEnd: "2026-06-09T10:13:20Z"},
					{ID: "in_cycle", Status: "PAID", Kind: InvoiceKindCycle, AmountUSD: "40.00", CreditsAppliedUSD: "0.00", AmountDueUSD: "40.00", Currency: "USD",
						PeriodStart: "2026-06-01T00:00:00Z", PeriodEnd: "2026-07-01T00:00:00Z"},
				},
				Credits: tc.wantCredits,
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("billing = %+v\nwant %+v", got, want)
			}
			if _, recorded := state.credits["tea-a"]; recorded == tc.creditsFail {
				t.Errorf("agent-model credit recorded = %v, want %v", recorded, !tc.creditsFail)
			}
		})
	}
}

// Read together, a failed invoice read still fails the whole read with its own
// error, and the credits read beside it are neither counted nor recorded.
func TestStripeBillingForInvoiceFailureFailsTheRead(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{path: "/v1/invoices/create_preview", want: "stripe: preview invoice for customer cus_1"},
		{path: "/v1/invoices", want: "stripe: list invoices for customer cus_1"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			c, state := newBillingReadTest(t, func(path string) (int, string) {
				if path == tc.path {
					return 500, stripeAPIError
				}
				return 0, ""
			})
			b, err := c.BillingFor(context.Background(), "tea-a", time.Time{}, time.Time{})
			if b != nil || err == nil || !strings.Contains(err.Error(), tc.want) || errors.Is(err, context.Canceled) {
				t.Errorf("BillingFor = %+v, %v; want no billing and %q", b, err, tc.want)
			}
			if len(state.credits) != 0 {
				t.Errorf("recorded agent-model credit = %v, want none", state.credits)
			}
			for op, want := range map[string]float64{"invoice_read": 1, "credit_read": 0} {
				if got := testutil.ToFloat64(c.metrics.operations.WithLabelValues(op, "error")); got != want {
					t.Errorf("%s errors = %v, want %v", op, got, want)
				}
			}
		})
	}
}

func TestStripeBillingForMissingCustomerDoesNotCreate(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		if method == http.MethodGet && strings.Contains(path, "/customers/search") {
			return 200, `{"object":"search_result","data":[],"has_more":false,"url":"/v1/customers/search"}`
		}
		return 500, `{"error":{"type":"api_error","message":"must not create"}}`
	})
	b, err := c.BillingFor(context.Background(), "tea-excluded", time.Time{}, time.Time{})
	if err != nil || b != nil {
		t.Fatalf("BillingFor missing customer = %+v,%v, want nil,nil", b, err)
	}
	if got := stub.count("/customers"); got != 1 {
		t.Fatalf("customer calls = %d, want search only", got)
	}
}

func TestStripeWebhookVerifiesSignatureAndDispatchesPaymentFailure(t *testing.T) {
	secret := "whsec_test"
	payload := []byte(fmt.Sprintf(`{"id":"evt_1","object":"event","api_version":%q,"created":1785196800,"livemode":false,"type":"invoice.payment_failed","data":{"object":{"id":"in_1","object":"invoice","livemode":false,"customer":"cus_1","parent":{"type":"subscription_details","subscription_details":{"subscription":"sub_1","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}}}}}`, stripe.APIVersion))
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: secret, Timestamp: time.Now()})
	var got string
	h := &StripeWebhook{Secret: secret, OnLifecycle: func(_ context.Context, event *stripe.Event) error {
		got = event.ID
		return nil
	}}
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", signed.Header)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent || got != "evt_1" {
		t.Fatalf("webhook status=%d event=%q body=%s", w.Code, got, w.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", "bad")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad signature status=%d, want 400", w.Code)
	}
}

func TestStripeWebhookRejectsIncompatibleMode(t *testing.T) {
	secret := "whsec_test"
	payload := []byte(fmt.Sprintf(`{"id":"evt_guard","object":"event","api_version":%q,"created":1785196800,"livemode":true,"type":"invoice.payment_failed","data":{"object":{}}}`, stripe.APIVersion))
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: secret, Timestamp: time.Now()})
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", signed.Header)
	w := httptest.NewRecorder()

	dispatched := false
	(&StripeWebhook{Secret: secret, ExpectedLivemode: false, OnLifecycle: func(context.Context, *stripe.Event) error {
		dispatched = true
		return nil
	}}).ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest || dispatched {
		t.Fatalf("livemode mismatch status=%d dispatched=%v, want 400 and no dispatch", w.Code, dispatched)
	}
}

// An API version other than the SDK's is never rejected: a rejection only
// makes Stripe resend the same payload until it gives up, and the
// checkout.session.completed that is the sole writer of payment_method_bound_at
// would go with it. The version is judged by release, as stripe-go's own check
// does: a later or earlier date in the SDK's release is skew and counts
// result="skew", which pages nothing; another release, or a bare date from
// before Stripe named releases, counts result="error", which pages
// BillingWebhookDrift.
func TestStripeWebhookJudgesTheAPIVersionByRelease(t *testing.T) {
	sameRelease := "2026-06-24." + stripe.APIMajorVersion
	if sameRelease == stripe.APIVersion {
		sameRelease = "2026-01-28." + stripe.APIMajorVersion
	}
	for _, tc := range []struct {
		name, version string
		skew, errors  float64
	}{
		{"the SDK's version", stripe.APIVersion, 0, 0},
		{"another date in the SDK's release", sameRelease, 1, 0},
		{"another release", "2025-03-31.basil", 0, 1},
		{"a version from before named releases", "2020-08-27", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secret := "whsec_test"
			payload := []byte(fmt.Sprintf(`{"id":"evt_version","object":"event","api_version":%q,"created":1785196800,"livemode":false,"type":"invoice.payment_failed","data":{"object":{"id":"in_1","object":"invoice","livemode":false,"customer":"cus_1","parent":{"type":"subscription_details","subscription_details":{"subscription":"sub_1","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}}}}}`, tc.version))
			signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: secret, Timestamp: time.Now()})
			req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", strings.NewReader(string(payload)))
			req.Header.Set("Stripe-Signature", signed.Header)
			w := httptest.NewRecorder()

			metrics := NewMetrics(prometheus.NewRegistry())
			var got string
			(&StripeWebhook{Secret: secret, ExpectedLivemode: false, Metrics: metrics, OnLifecycle: func(_ context.Context, event *stripe.Event) error {
				got = event.ID
				return nil
			}}).ServeHTTP(w, req)

			if w.Code != http.StatusNoContent || got != "evt_version" {
				t.Fatalf("version %q: status=%d dispatched=%q, want 204 and a dispatch", tc.version, w.Code, got)
			}
			if skew := testutil.ToFloat64(metrics.operations.WithLabelValues("webhook_version", "skew")); skew != tc.skew {
				t.Errorf("version %q: webhook_version skew = %v, want %v", tc.version, skew, tc.skew)
			}
			if errs := testutil.ToFloat64(metrics.operations.WithLabelValues("webhook_version", "error")); errs != tc.errors {
				t.Errorf("version %q: webhook_version error = %v, want %v", tc.version, errs, tc.errors)
			}
		})
	}
}

func TestAPIReleaseIsTheNameAfterTheDate(t *testing.T) {
	for version, want := range map[string]string{
		"2026-08-26.dahlia": "dahlia",
		"2026-11-18.endive": "endive",
		// Versions from before Stripe named releases carry none.
		"2020-08-27": "",
		"":           "",
	} {
		if got := apiRelease(version); got != want {
			t.Errorf("apiRelease(%q) = %q, want %q", version, got, want)
		}
	}
	if apiRelease(stripe.APIVersion) != stripe.APIMajorVersion {
		t.Fatalf("stripe.APIVersion %q is not in stripe.APIMajorVersion %q", stripe.APIVersion, stripe.APIMajorVersion)
	}
}

func TestStripeCreateCheckoutSessionUsesExistingContractAndDynamicPaymentMethods(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodPost && path == "/v1/checkout/sessions":
			return 200, `{"id":"cs_test_1","object":"checkout.session","mode":"setup","livemode":false,"expires_at":1785200000,"url":"https://checkout.stripe.com/c/pay/cs_test_1"}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.dashboardURL = "https://dashboard.bex.co"
	c.storeCustomer("tea-a", "cus_1")

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "usr-member", Method: "session"})
	session, err := c.CreateCheckoutSession(ctx, "tea-a", CheckoutRequest{
		SuccessURL: "https://dashboard.bex.co/usage?billing=success",
		CancelURL:  "https://dashboard.bex.co/usage?billing=cancelled",
	})
	if err != nil {
		t.Fatalf("CreateCheckoutSession: %v", err)
	}
	if session.URL == "" || session.ExpiresAt == "" {
		t.Fatalf("hosted session = %+v", session)
	}
	requests := stub.requests("/v1/checkout/sessions")
	if len(requests) != 1 {
		t.Fatalf("Checkout create calls = %d, want 1", len(requests))
	}
	body := requests[0].body
	for _, want := range []string{"mode=setup", "currency=usd", "customer=cus_1", "client_reference_id=tea-a", "metadata[bex_workspace]=tea-a", "setup_intent_data[metadata][bex_workspace]=tea-a",
		// The opener, so completion can attribute the change (w2/067).
		"metadata[bex_actor]=usr-member", "metadata[bex_actor_method]=session"} {
		if !strings.Contains(body, want) {
			t.Errorf("Checkout body missing %q: %s", want, body)
		}
	}
	for _, forbidden := range []string{"payment_method_types", "line_items", "subscription_data", "customer_creation"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("Checkout body unexpectedly contains %q: %s", forbidden, body)
		}
	}
	if got := requests[0].header.Get("Idempotency-Key"); !strings.HasPrefix(got, "bex-checkout-tea-a-") {
		t.Errorf("Idempotency-Key = %q", got)
	}
	if !strings.Contains(body, "integration_identifier=bex_billing_") {
		t.Errorf("Checkout body missing randomized integration_identifier: %s", body)
	}
	// EnsureContract and the postcondition read only listed the one existing
	// Subscription; setup mode never created a second contract.
	for _, req := range stub.requests("/v1/subscriptions") {
		if req.body != "" {
			t.Fatalf("unexpected Subscription mutation: %s", req.body)
		}
	}
}

func TestStripeCreateCheckoutSessionRejectsUntrustedReturnOrigin(t *testing.T) {
	c, stub := newStripeTest(t, func(_, _ string) (int, string) {
		return 500, `{"error":{"type":"api_error","message":"must not call Stripe"}}`
	})
	c.dashboardURL = "https://dashboard.bex.co"
	_, err := c.CreateCheckoutSession(context.Background(), "tea-a", CheckoutRequest{
		SuccessURL: "https://evil.example/steal",
		CancelURL:  "https://dashboard.bex.co/usage",
	})
	if err == nil || !IsInputError(err) {
		t.Fatalf("untrusted Checkout success URL error = %v, want inputError", err)
	}
	if len(stub.hits) != 0 {
		t.Fatalf("Stripe calls after invalid redirect = %v", stub.hits)
	}
}

func TestStripeCreatePortalSessionIsCustomerScoped(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodPost && path == "/v1/billing_portal/sessions":
			return 200, `{"id":"bps_1","object":"billing_portal.session","livemode":false,"url":"https://billing.stripe.com/p/session/test"}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.dashboardURL = "https://dashboard.bex.co"
	c.portalConfigurationID = "bpc_test"
	c.storeCustomer("tea-a", "cus_1")
	out, err := c.CreatePortalSession(context.Background(), "tea-a", PortalRequest{ReturnURL: "https://dashboard.bex.co/usage"})
	if err != nil {
		t.Fatalf("CreatePortalSession: %v", err)
	}
	if out.URL == "" {
		t.Fatal("Portal URL is empty")
	}
	requests := stub.requests("/v1/billing_portal/sessions")
	if len(requests) != 1 || !strings.Contains(requests[0].body, "customer=cus_1") || !strings.Contains(requests[0].body, "configuration=bpc_test") {
		t.Fatalf("Portal request = %+v", requests)
	}
}

func TestStripeCompleteCheckoutSessionBindsDefaultsIdempotently(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/checkout/sessions/cs_test_1":
			return 200, `{"id":"cs_test_1","object":"checkout.session","mode":"setup","status":"complete","livemode":false,"customer":"cus_1","setup_intent":"seti_1","metadata":{"bex_workspace":"tea-a","bex_subscription":"sub_1","bex_actor":"usr-member","bex_actor_method":"session"}}`
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodGet && path == "/v1/setup_intents/seti_1":
			return 200, `{"id":"seti_1","object":"setup_intent","status":"succeeded","customer":"cus_1","payment_method":"pm_1","metadata":{"bex_workspace":"tea-a","bex_subscription":"sub_1"}}`
		case method == http.MethodGet && path == "/v1/payment_methods/pm_1":
			return 200, `{"id":"pm_1","object":"payment_method","customer":"cus_1","livemode":false,"type":"card"}`
		case method == http.MethodGet && path == "/v1/tax/registrations":
			return 200, `{"object":"list","data":[{"id":"taxreg_test","object":"tax.registration","livemode":false,"status":"active","country":"US"}],"has_more":false,"url":"/v1/tax/registrations"}`
		case method == http.MethodPost && path == "/v1/customers/cus_1":
			return 200, `{"id":"cus_1","object":"customer","invoice_settings":{"default_payment_method":"pm_1"}}`
		case method == http.MethodPost && path == "/v1/subscriptions/sub_1":
			return 200, `{"id":"sub_1","object":"subscription","status":"active","default_payment_method":"pm_1"}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	state := &billingStateStoreFake{}
	_ = state.UpsertBillingProviderMapping(context.Background(), store.BillingProviderMapping{WorkspaceID: "tea-a", CustomerID: "cus_1"})
	c.state = state
	audit := &paymentMethodAuditBatchFake{}
	c.organizationForPrimaryWorkspace = func(context.Context, string) (string, error) { return "org-a", nil }
	c.audit = audit
	c.taxCode = "txcd_confirmed"
	c.taxBehavior = "exclusive"
	c.priceIDs = []string{"price_tax_ready"}
	for i := 0; i < 2; i++ {
		if err := c.CompleteCheckoutSession(context.Background(), &stripe.CheckoutSession{ID: "cs_test_1"}); err != nil {
			t.Fatalf("CompleteCheckoutSession #%d: %v", i+1, err)
		}
	}
	customerUpdates := stub.requests("/v1/customers/cus_1")
	subscriptionUpdates := stub.requests("/v1/subscriptions/sub_1")
	if len(customerUpdates) != 2 || len(subscriptionUpdates) != 2 {
		t.Fatalf("updates customer=%d subscription=%d", len(customerUpdates), len(subscriptionUpdates))
	}
	for _, req := range customerUpdates {
		if !strings.Contains(req.body, "invoice_settings[default_payment_method]=pm_1") || !strings.Contains(req.body, "metadata[bex_bound_payment_method]=pm_1") || req.header.Get("Idempotency-Key") != "bex-payment-customer-v2-cs_test_1" {
			t.Errorf("Customer update = body:%s idempotency:%s", req.body, req.header.Get("Idempotency-Key"))
		}
	}
	for _, req := range subscriptionUpdates {
		if !strings.Contains(req.body, "default_payment_method=pm_1") || !strings.Contains(req.body, "automatic_tax[enabled]=true") || req.header.Get("Idempotency-Key") != "bex-payment-subscription-cs_test_1" {
			t.Errorf("Subscription update = body:%s idempotency:%s", req.body, req.header.Get("Idempotency-Key"))
		}
	}
	if len(state.boundWorkspaces) != 2 || state.boundWorkspaces[0] != "tea-a" || state.boundWorkspaces[1] != "tea-a" {
		t.Fatalf("payment marker stamps = %#v, want two idempotent tea-a stamps", state.boundWorkspaces)
	}
	for i, at := range state.boundAt {
		if at.IsZero() {
			t.Fatalf("payment marker stamp %d is zero", i)
		}
	}
	// Each delivery hands the auditor the same session key — the store's
	// conflict on it is what keeps the replay to one row (w2/067).
	if audit.batches != 2 || len(audit.events) != 4 || audit.events[0].ID != audit.events[2].ID || audit.events[0].ID == "" || audit.events[1].ID != audit.events[3].ID || audit.events[1].ID == audit.events[0].ID {
		t.Fatalf("payment-method audits = %+v, want two batches with stable distinct IDs", audit.events)
	}
	if ev := audit.events[0]; ev.Verb != core.AuditVerbUpdatePaymentMethod || ev.Caller != "usr-member" || ev.CallerMethod != "session" ||
		ev.Resource != core.WorkspaceObject("tea-a") || ev.Outcome != core.AuditAllowed {
		t.Fatalf("payment-method audit = %+v", ev)
	}
	if ev := audit.events[1]; ev.Verb != core.AuditVerbOrgUpdatePaymentMethod || ev.Caller != "usr-member" || ev.CallerMethod != "session" ||
		ev.Resource != core.OrganizationObject("org-a") || ev.Outcome != core.AuditAllowed {
		t.Fatalf("organization payment-method audit = %+v", ev)
	}
}

type paymentMethodAuditBatchFake struct {
	paymentMethodAuditFake
	batches int
}

func (f *paymentMethodAuditBatchFake) RecordAll(_ context.Context, evs []core.AuditEvent) error {
	f.batches++
	f.events = append(f.events, evs...)
	return f.err
}

type paymentMethodAuditFake struct {
	events []core.AuditEvent
	err    error
}

func (f *paymentMethodAuditFake) Record(_ context.Context, ev core.AuditEvent) error {
	f.events = append(f.events, ev)
	return f.err
}

// A failed audit write fails the webhook, so Stripe redelivers it rather than
// the change going unrecorded.
func TestStripeCompleteCheckoutSessionFailsWhenTheAuditCannotBeWritten(t *testing.T) {
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/checkout/sessions/cs_test_1":
			return 200, `{"id":"cs_test_1","object":"checkout.session","mode":"setup","status":"complete","livemode":false,"customer":"cus_1","setup_intent":"seti_1","metadata":{"bex_workspace":"tea-a","bex_actor":"usr-member"}}`
		case method == http.MethodGet && path == "/v1/subscriptions":
			return 200, `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
		case method == http.MethodGet && path == "/v1/setup_intents/seti_1":
			return 200, `{"id":"seti_1","object":"setup_intent","status":"succeeded","customer":"cus_1","payment_method":"pm_1","metadata":{"bex_workspace":"tea-a"}}`
		case method == http.MethodGet && path == "/v1/payment_methods/pm_1":
			return 200, `{"id":"pm_1","object":"payment_method","customer":"cus_1","livemode":false,"type":"card"}`
		case method == http.MethodGet && path == "/v1/tax/registrations":
			return 200, `{"object":"list","data":[],"has_more":false,"url":"/v1/tax/registrations"}`
		case method == http.MethodPost && path == "/v1/customers/cus_1":
			return 200, `{"id":"cus_1","object":"customer","invoice_settings":{"default_payment_method":"pm_1"}}`
		case method == http.MethodPost && path == "/v1/subscriptions/sub_1":
			return 200, `{"id":"sub_1","object":"subscription","status":"active","default_payment_method":"pm_1"}`
		default:
			return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	c.audit = &paymentMethodAuditFake{err: errors.New("audit store down")}
	if err := c.CompleteCheckoutSession(context.Background(), &stripe.CheckoutSession{ID: "cs_test_1"}); err == nil || !strings.Contains(err.Error(), "audit payment-method change") {
		t.Fatalf("CompleteCheckoutSession = %v, want the audit failure", err)
	}
}

func TestStripeTaxGateFailsClosedWithoutActiveTestRegistration(t *testing.T) {
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		if method == http.MethodGet && path == "/v1/tax/registrations" {
			return 200, `{"object":"list","data":[{"id":"taxreg_live","object":"tax.registration","livemode":true,"status":"active","country":"US"}],"has_more":false,"url":"/v1/tax/registrations"}`
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	c.taxCode = "txcd_operator_confirmed"
	c.taxBehavior = "exclusive"
	c.priceIDs = []string{"price_tax_ready"}
	tax := c.taxReadiness(context.Background(), &stripe.Subscription{AutomaticTax: &stripe.SubscriptionAutomaticTax{Enabled: true}})
	if tax.Configured || tax.Enabled || tax.Reason != "active_registration_missing" || tax.RegistrationCount != 0 {
		t.Fatalf("tax readiness with only live registration = %+v", tax)
	}
}

func TestStripeTaxGateReportsConfiguredOnlyAfterCatalogAndRegistration(t *testing.T) {
	c, _ := newStripeTest(t, func(method, path string) (int, string) {
		if method == http.MethodGet && path == "/v1/tax/registrations" {
			return 200, `{"object":"list","data":[{"id":"taxreg_test","object":"tax.registration","livemode":false,"status":"active","country":"US"}],"has_more":false,"url":"/v1/tax/registrations"}`
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	c.taxCode = "txcd_operator_confirmed"
	c.taxBehavior = "exclusive"
	c.priceIDs = []string{"price_tax_ready"}
	tax := c.taxReadiness(context.Background(), &stripe.Subscription{AutomaticTax: &stripe.SubscriptionAutomaticTax{Enabled: true}})
	if !tax.Configured || !tax.Enabled || tax.Reason != "" || tax.RegistrationCount != 1 || tax.ProductTaxCode != c.taxCode || tax.TaxBehavior != "exclusive" {
		t.Fatalf("tax readiness = %+v", tax)
	}
}

func TestStripeCompleteCheckoutSessionRejectsCrossWorkspaceBinding(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case method == http.MethodGet && path == "/v1/checkout/sessions/cs_test_bad":
			return 200, `{"id":"cs_test_bad","object":"checkout.session","mode":"setup","status":"complete","livemode":false,"customer":"cus_other","setup_intent":"seti_1","metadata":{"bex_workspace":"tea-a","bex_subscription":"sub_other"}}`
		default:
			return 500, `{"error":{"type":"api_error","message":"must not mutate"}}`
		}
	})
	c.storeCustomer("tea-a", "cus_1")
	err := c.CompleteCheckoutSession(context.Background(), &stripe.CheckoutSession{ID: "cs_test_bad"})
	if err == nil || !IsInputError(err) || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("cross-workspace completion error = %v", err)
	}
	if stub.count("/customers/cus_1") != 0 || stub.count("/subscriptions/sub_other") != 0 {
		t.Fatalf("cross-workspace completion mutated Stripe: %v", stub.hits)
	}
}

func TestStripeCompleteCheckoutSessionRejectsAuthoritativeOpenSession(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		if method == http.MethodGet && path == "/v1/checkout/sessions/cs_test_open" {
			return 200, `{"id":"cs_test_open","object":"checkout.session","mode":"setup","status":"open","livemode":false,"customer":"cus_1","setup_intent":"seti_1","metadata":{"bex_workspace":"tea-a","bex_subscription":"sub_1"}}`
		}
		return 500, `{"error":{"type":"api_error","message":"must not mutate"}}`
	})
	c.storeCustomer("tea-a", "cus_1")
	err := c.CompleteCheckoutSession(context.Background(), &stripe.CheckoutSession{ID: "cs_test_open"})
	if err == nil || !IsInputError(err) || !strings.Contains(err.Error(), "not a completed setup session") {
		t.Fatalf("open Checkout completion error = %v", err)
	}
	if len(stub.hits) != 1 {
		t.Fatalf("open Checkout caused additional Stripe calls: %v", stub.hits)
	}
}

// The Stripe account is shared with other products, so their Checkout
// Sessions reach bex's endpoint too (four live payment sessions failed 6–7
// times each between 2026-11-30 and 2026-12-15, paging BillingWebhookRejected
// every time). One without bex's workspace metadata is acknowledged with a 2xx
// and counted, after one read and no write; failing it only made Stripe retry
// it for three days.
func TestStripeWebhookAcknowledgesAnotherProductsCheckoutSession(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		if method == http.MethodGet && path == "/v1/checkout/sessions/cs_test_shop" {
			return 200, `{"id":"cs_test_shop","object":"checkout.session","mode":"payment","status":"complete","livemode":false,"customer":"cus_shopper","payment_intent":"pi_1","metadata":{"order":"1042"}}`
		}
		return 500, `{"error":{"type":"api_error","message":"must not touch"}}`
	})
	metrics := NewMetrics(prometheus.NewRegistry())
	c.metrics = metrics
	secret := "whsec_test"
	payload := []byte(fmt.Sprintf(`{"id":"evt_shop","object":"event","api_version":%q,"livemode":false,"type":"checkout.session.completed","data":{"object":{"id":"cs_test_shop","object":"checkout.session","livemode":false}}}`, stripe.APIVersion))
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: secret, Timestamp: time.Now()})
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", signed.Header)
	w := httptest.NewRecorder()
	(&StripeWebhook{Secret: secret, OnCheckoutCompleted: c.CompleteCheckoutSession, Metrics: metrics}).ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("another product's session: status=%d body=%s, want 204", w.Code, w.Body.String())
	}
	if got := testutil.ToFloat64(metrics.operations.WithLabelValues("webhook_checkout", "foreign")); got != 1 {
		t.Errorf("webhook_checkout foreign = %v, want 1", got)
	}
	if got := testutil.ToFloat64(metrics.operations.WithLabelValues("webhook_handler", "error")); got != 0 {
		t.Errorf("webhook_handler error = %v, want 0", got)
	}
	if len(stub.hits) != 1 {
		t.Fatalf("another product's session caused Stripe calls beyond the re-read: %v", stub.hits)
	}
}

// Only a session in the billing environment can be another product's: one the
// re-read shows in the other mode still fails as before, metadata or not.
func TestStripeCompleteCheckoutSessionRejectsASessionFromTheOtherMode(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		if method == http.MethodGet && path == "/v1/checkout/sessions/cs_live_shop" {
			return 200, `{"id":"cs_live_shop","object":"checkout.session","mode":"payment","status":"complete","livemode":true,"metadata":{}}`
		}
		return 500, `{"error":{"type":"api_error","message":"must not touch"}}`
	})
	metrics := NewMetrics(prometheus.NewRegistry())
	c.metrics = metrics
	err := c.CompleteCheckoutSession(context.Background(), &stripe.CheckoutSession{ID: "cs_live_shop"})
	if err == nil || !IsInputError(err) || !strings.Contains(err.Error(), "not a completed setup session in the billing environment") {
		t.Fatalf("other-mode session error = %v, want the billing-environment input error", err)
	}
	if got := testutil.ToFloat64(metrics.operations.WithLabelValues("webhook_checkout", "foreign")); got != 0 {
		t.Errorf("webhook_checkout foreign = %v, want 0 for a session in the other mode", got)
	}
	if len(stub.hits) != 1 {
		t.Fatalf("other-mode session caused additional Stripe calls: %v", stub.hits)
	}
}

func TestStripeWebhookDispatchesCheckoutCompletion(t *testing.T) {
	secret := "whsec_test"
	payload := []byte(fmt.Sprintf(`{"id":"evt_checkout","object":"event","api_version":%q,"type":"checkout.session.completed","data":{"object":{"id":"cs_test_1","object":"checkout.session","livemode":false}}}`, stripe.APIVersion))
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: secret, Timestamp: time.Now()})
	var got string
	h := &StripeWebhook{Secret: secret, OnCheckoutCompleted: func(_ context.Context, session *stripe.CheckoutSession) error {
		got = session.ID
		return nil
	}}
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", signed.Header)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent || got != "cs_test_1" {
		t.Fatalf("webhook status=%d session=%q body=%s", w.Code, got, w.Body.String())
	}
}

func stripePriceCatalogJSON(t *testing.T, names []string) string {
	t.Helper()
	data := make([]map[string]any, 0, len(names))
	for i, name := range names {
		data = append(data, map[string]any{
			"id":         fmt.Sprintf("price_%02d", i),
			"object":     "price",
			"active":     true,
			"currency":   "usd",
			"lookup_key": name,
			"recurring": map[string]any{
				"interval":       "month",
				"interval_count": 1,
				"meter":          fmt.Sprintf("mtr_%02d", i),
				"usage_type":     "metered",
			},
		})
	}
	b, err := json.Marshal(map[string]any{"object": "list", "data": data, "has_more": false, "url": "/v1/prices"})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// --- payment-method description (billing page names the card on file) ---

func TestDescribeCardPrefersSubscriptionDefault(t *testing.T) {
	customer := &stripe.Customer{InvoiceSettings: &stripe.CustomerInvoiceSettings{
		DefaultPaymentMethod: &stripe.PaymentMethod{Card: &stripe.PaymentMethodCard{Brand: "visa", Last4: "4242"}},
	}}
	subscription := &stripe.Subscription{
		DefaultPaymentMethod: &stripe.PaymentMethod{Card: &stripe.PaymentMethodCard{Brand: "amex", Last4: "2005"}},
	}
	var out Readiness
	// Mirrors Readiness: the subscription's own default is the card Stripe
	// actually charges, so it wins over the customer-level fallback.
	if card := subscriptionCard(subscription); card != nil {
		describeCard(&out, card)
	} else {
		describeCard(&out, customerCard(customer))
	}
	if out.PaymentMethodBrand != "amex" || out.PaymentMethodLast4 != "2005" {
		t.Fatalf("got %q ···%q, want amex ···2005", out.PaymentMethodBrand, out.PaymentMethodLast4)
	}
}

func TestCardHelpersTolerateUnexpandedAndNonCard(t *testing.T) {
	tests := []struct {
		name     string
		customer *stripe.Customer
	}{
		{"nil customer", nil},
		{"no invoice settings", &stripe.Customer{}},
		{"no default method", &stripe.Customer{InvoiceSettings: &stripe.CustomerInvoiceSettings{}}},
		{
			// Unexpanded: Stripe returns the id alone, with no Card block.
			"unexpanded method",
			&stripe.Customer{InvoiceSettings: &stripe.CustomerInvoiceSettings{
				DefaultPaymentMethod: &stripe.PaymentMethod{ID: "pm_123"},
			}},
		},
		{
			// A non-card method (SEPA, etc.) has no last4 to show.
			"non-card method",
			&stripe.Customer{InvoiceSettings: &stripe.CustomerInvoiceSettings{
				DefaultPaymentMethod: &stripe.PaymentMethod{ID: "pm_123", Card: &stripe.PaymentMethodCard{}},
			}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out Readiness
			describeCard(&out, customerCard(tc.customer))
			if out.PaymentMethodBrand != "" || out.PaymentMethodLast4 != "" {
				t.Fatalf("want no card description, got %q ···%q", out.PaymentMethodBrand, out.PaymentMethodLast4)
			}
		})
	}
}

// w7/m429 (docs/ADR030 §16): the custom domain meter is held, like the agent
// model meter was, until BEX_STRIPE_CUSTOM_DOMAIN_METER=1 says its live Price
// exists: its lookup key stays off every Subscription (so resolvePriceIDs never
// demands a missing Price) and its usage kind stays pending in the outbox.
func TestHeldMetersHoldEachUnconfirmedPrice(t *testing.T) {
	for _, tc := range []struct {
		agentModel, customDomain bool
		want                     HeldMeterSet
	}{
		{false, false, HeldMeterSet{
			LookupKeys: []string{"agent_model_cost_microusd", "custom_domain_hours"},
			Kinds:      []string{"agent_model_cost_microusd", "custom_domain_seconds"},
		}},
		{true, false, HeldMeterSet{LookupKeys: []string{"custom_domain_hours"}, Kinds: []string{"custom_domain_seconds"}}},
		{false, true, HeldMeterSet{LookupKeys: []string{"agent_model_cost_microusd"}, Kinds: []string{"agent_model_cost_microusd"}}},
		{true, true, HeldMeterSet{}},
	} {
		if got := HeldMeters(tc.agentModel, tc.customDomain); fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("HeldMeters(%v, %v) = %+v, want %+v", tc.agentModel, tc.customDomain, got, tc.want)
		}
	}
	for _, key := range HeldMeters(false, false).LookupKeys {
		if _, ok := billableMeterNames[key]; !ok {
			t.Errorf("held lookup key %s is not a catalog meter", key)
		}
	}
}

// w2/m1177: scaleDown never sends more than Stripe's 15 significant digits, at
// the largest plausible hourly quantity of each re-based meter.
func TestScaleDownKeepsTo15SignificantDigits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		bytes   string
		divisor int64
		want    string
	}{
		{"10 TiB of egress in an hour", "10995116277760", pricing.BytesPerGiB, "10240"},
		{"egress with a long tail", "10995116277761", pricing.BytesPerGiB, "10240.0000000009"},
		{"16 TB disk for an hour", "57600000", secondsPerHour, "16000"},
		{"a third of a GB-hour", "1200", secondsPerHour, "0.333333333333"},
		{"20 GB-hours of storage plus a second", "72001", secondsPerHour, "20.000277777778"},
	} {
		got := scaleDown(tc.bytes, tc.divisor)
		if got != tc.want {
			t.Errorf("%s: scaleDown(%s, %d) = %q, want %q", tc.name, tc.bytes, tc.divisor, got, tc.want)
		}
		digits := len(strings.TrimLeft(strings.ReplaceAll(got, ".", ""), "0"))
		if digits > 15 {
			t.Errorf("%s: %q has %d significant digits", tc.name, got, digits)
		}
	}
}

// w2/m1177: every usage kind stripeMeterEvent scales is sent, never skipped for
// its size, with at most 15 significant digits, however large the quantity.
func TestStripeMeterEventScaledKindsKeepTo15SignificantDigits(t *testing.T) {
	billed := pricing.Default.SandboxUsageBilledFrom().Add(48 * time.Hour)
	scaled := []Event{
		{EventType: "instance_seconds", Properties: map[string]string{"tier": "starter", "resource_kind": "key_value"}},
		{EventType: "cron_instance_seconds", Properties: map[string]string{"tier": "starter", "resource_kind": "service"}},
		{EventType: "cron_instance_seconds", Properties: map[string]string{"tier": "pro-ultra", "resource_kind": "service"}},
		{EventType: "egress_bytes"},
		{EventType: "storage_gb_seconds"},
		{EventType: "storage_capacity_gb_seconds", Properties: map[string]string{"tier": "basic-1gb", "resource_kind": "postgres"}},
		{EventType: "disk_gb_seconds"},
		{EventType: "sandbox_cpu_seconds", Timestamp: billed, Properties: map[string]string{"resource_kind": "sandbox"}},
		{EventType: "sandbox_memory_gb_seconds", Timestamp: billed, Properties: map[string]string{"resource_kind": "sandbox"}},
		{EventType: "sandbox_snapshot_gb_seconds", Properties: map[string]string{"resource_kind": "sandbox"}},
		{EventType: "custom_domain_seconds", Properties: map[string]string{"resource_kind": "custom_domains"}},
	}
	for _, base := range scaled {
		for _, quantity := range []string{"1", "7", "238", "3600", "86400", "28800000", "777777777"} {
			e := base
			e.Properties = map[string]string{"value": quantity}
			for k, v := range base.Properties {
				e.Properties[k] = v
			}
			name, val, skip := stripeMeterEvent(e)
			label := fmt.Sprintf("%s(%s) tier %q", e.EventType, quantity, base.Properties["tier"])
			if skip || name == "" {
				t.Errorf("%s was skipped (%q, %q): its usage would go unbilled", label, name, val)
				continue
			}
			if digits := len(strings.TrimLeft(strings.ReplaceAll(val, ".", ""), "0")); digits > 15 {
				t.Errorf("%s = %q has %d significant digits; Stripe refuses more than 15", label, val, digits)
			}
		}
	}
}
