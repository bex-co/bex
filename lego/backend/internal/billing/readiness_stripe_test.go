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
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	stripe "github.com/stripe/stripe-go/v86"
)

const (
	readinessCustomer     = `{"id":"cus_1","object":"customer","invoice_settings":{"default_payment_method":{"id":"pm_1","object":"payment_method","type":"card","card":{"brand":"visa","last4":"4242"}}}}`
	readinessSubscription = `{"object":"list","data":[{"id":"sub_1","object":"subscription","status":"active","automatic_tax":{"enabled":true},"metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"}}],"has_more":false,"url":"/v1/subscriptions"}`
	// One active test-mode registration and two live ones.
	readinessRegistrations = `{"object":"list","data":[` +
		`{"id":"taxreg_test","object":"tax.registration","livemode":false,"status":"active","country":"US"},` +
		`{"id":"taxreg_live_1","object":"tax.registration","livemode":true,"status":"active","country":"US"},` +
		`{"id":"taxreg_live_2","object":"tax.registration","livemode":true,"status":"active","country":"DE"}` +
		`],"has_more":false,"url":"/v1/tax/registrations"}`
	stripeAPIError = `{"error":{"type":"api_error","message":"stripe is down"}}`
)

// readinessStripe answers what Readiness reads for workspace tea-a, which has
// a Customer, a card and a Subscription that collects tax. Each route answers
// through its own func, so a test can delay or fail one.
type readinessStripe struct {
	customer, subscriptions, registrations func() (int, string)
}

func (f readinessStripe) route(method, path string) (int, string) {
	switch {
	case method == http.MethodGet && path == "/v1/customers/cus_1":
		return f.customer()
	case method == http.MethodGet && path == "/v1/subscriptions":
		return f.subscriptions()
	case method == http.MethodGet && path == "/v1/tax/registrations":
		return f.registrations()
	}
	return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
}

func answer(status int, body string) func() (int, string) {
	return func() (int, string) { return status, body }
}

func newReadinessStripe() readinessStripe {
	return readinessStripe{
		customer:      answer(200, readinessCustomer),
		subscriptions: answer(200, readinessSubscription),
		registrations: answer(200, readinessRegistrations),
	}
}

// newReadinessClient is a client whose tax configuration is valid and whose
// catalog is resolved, for tea-a's Customer cus_1.
func newReadinessClient(t *testing.T, key string, f readinessStripe) (*StripeClient, *stripeStub) {
	t.Helper()
	stub := &stripeStub{route: f.route}
	c := NewStripe(StripeConfig{
		SecretKey:         key,
		HTTPClient:        &http.Client{Transport: stub},
		BaseURL:           "https://stub.stripe.test",
		MaxNetworkRetries: stripe.Int64(0),
	})
	c.taxCode, c.taxBehavior, c.priceIDs = "txcd_operator_confirmed", "exclusive", []string{"price_tax_ready"}
	c.storeCustomer("tea-a", "cus_1")
	return c, stub
}

// The account's tax registrations are the same for every workspace. A
// readiness read counts them at most once, where it used to list them twice,
// and a second read inside the cache's lifetime not at all (w22/m1090). The
// answer is the one the two listings gave.
func TestStripeReadinessCountsTaxRegistrationsOnceAndCachesThem(t *testing.T) {
	c, stub := newReadinessClient(t, "sk_test_x", newReadinessStripe())
	for read := 1; read <= 2; read++ {
		got, err := c.Readiness(context.Background(), "tea-a")
		if err != nil {
			t.Fatalf("read %d: %v", read, err)
		}
		if !got.CustomerReady || !got.SubscriptionReady || !got.PaymentMethodReady || got.PaymentMethodBrand != "visa" || got.PaymentMethodLast4 != "4242" {
			t.Errorf("read %d: readiness = %+v", read, got)
		}
		if !got.Tax.Configured || !got.Tax.Enabled || got.Tax.Reason != "" || got.Tax.RegistrationCount != 1 {
			t.Errorf("read %d: tax = %+v, want configured and enabled with the one test registration", read, got.Tax)
		}
		if n := stub.count("/v1/tax/registrations"); n != 1 {
			t.Errorf("after read %d: %d registration listings, want 1", read, n)
		}
	}
}

// The cache lives taxRegistrationsTTL; after it, the next read asks Stripe.
func TestStripeReadinessTaxRegistrationCacheExpires(t *testing.T) {
	c, stub := newReadinessClient(t, "sk_test_x", newReadinessStripe())
	now := time.Now()
	c.taxRegistrations.Now = func() time.Time { return now }
	for _, step := range []struct {
		after time.Duration
		want  int
	}{{0, 1}, {taxRegistrationsTTL - time.Second, 1}, {2 * time.Second, 2}} {
		now = now.Add(step.after)
		if _, err := c.Readiness(context.Background(), "tea-a"); err != nil {
			t.Fatal(err)
		}
		if n := stub.count("/v1/tax/registrations"); n != step.want {
			t.Errorf("%v later: %d registration listings, want %d", step.after, n, step.want)
		}
	}
}

// A failed listing is reported as unverified, as before, and never kept: a
// cached failure would read as zero registrations for five minutes.
func TestStripeReadinessDoesNotCacheARegistrationFailure(t *testing.T) {
	f := newReadinessStripe()
	var listings atomic.Int32
	f.registrations = func() (int, string) {
		if listings.Add(1) == 1 {
			return 500, stripeAPIError
		}
		return 200, readinessRegistrations
	}
	c, _ := newReadinessClient(t, "sk_test_x", f)
	first, err := c.Readiness(context.Background(), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if first.Tax.Configured || first.Tax.Reason != "registration_verification_failed" {
		t.Errorf("tax while Stripe fails = %+v, want registration_verification_failed", first.Tax)
	}
	second, err := c.Readiness(context.Background(), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if !second.Tax.Configured || second.Tax.RegistrationCount != 1 || listings.Load() != 2 {
		t.Errorf("tax after Stripe recovers = %+v after %d listings, want the fresh count", second.Tax, listings.Load())
	}
}

// Live and test registrations are never confused: each client counts its own
// mode's, and a count one client cached is not another's.
func TestStripeReadinessKeepsLiveAndTestRegistrationsApart(t *testing.T) {
	testClient, testStub := newReadinessClient(t, "sk_test_x", newReadinessStripe())
	liveClient, liveStub := newReadinessClient(t, "sk_live_x", newReadinessStripe())
	for _, tc := range []struct {
		c    *StripeClient
		stub *stripeStub
		want int
	}{{testClient, testStub, 1}, {liveClient, liveStub, 2}} {
		got, err := tc.c.Readiness(context.Background(), "tea-a")
		if err != nil {
			t.Fatal(err)
		}
		if got.Tax.RegistrationCount != tc.want || tc.stub.count("/v1/tax/registrations") != 1 {
			t.Errorf("%s client: tax = %+v after %d listings, want %d registrations from its own listing",
				got.Mode, got.Tax, tc.stub.count("/v1/tax/registrations"), tc.want)
		}
	}
}

// Once the Customer is known, its Customer and its Subscription are fetched
// together: neither is answered before both have been asked for. A read that
// waited 100 ms on each and was timed took over 200 ms on a starved CPU
// (w6/442).
func TestStripeReadinessFetchesCustomerAndSubscriptionTogether(t *testing.T) {
	var asked atomic.Int32
	both := make(chan struct{})
	meet := func(next func() (int, string)) func() (int, string) {
		return func() (int, string) {
			if asked.Add(1) == 2 {
				close(both)
			}
			select {
			case <-both:
			case <-time.After(30 * time.Second):
				t.Error("a Stripe call waited 30 s for the other, want both at once")
			}
			return next()
		}
	}
	f := newReadinessStripe()
	f.customer, f.subscriptions = meet(f.customer), meet(f.subscriptions)
	c, _ := newReadinessClient(t, "sk_test_x", f)
	got, err := c.Readiness(context.Background(), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if !got.SubscriptionReady || got.PaymentMethodLast4 != "4242" {
		t.Errorf("readiness = %+v", got)
	}
	if n := asked.Load(); n != 2 {
		t.Errorf("the read asked Stripe %d times for its Customer and Subscription, want once each", n)
	}
}

// Fetched together, the reads still fail as they did in series: the
// Customer's error first, and the Subscription's when only it fails.
func TestStripeReadinessReturnsTheSerialReadsError(t *testing.T) {
	for _, tc := range []struct {
		name               string
		customerOK, listOK bool
		want               string
	}{
		{name: "subscription read fails", customerOK: true, want: "stripe: list subscriptions for tea-a"},
		{name: "customer read fails", listOK: true, want: "stripe: retrieve customer for tea-a"},
		{name: "both fail", want: "stripe: retrieve customer for tea-a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReadinessStripe()
			if !tc.customerOK {
				f.customer = answer(500, stripeAPIError)
			}
			if !tc.listOK {
				f.subscriptions = answer(500, stripeAPIError)
			}
			c, _ := newReadinessClient(t, "sk_test_x", f)
			_, err := c.Readiness(context.Background(), "tea-a")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Readiness error = %v, want %q", err, tc.want)
			}
		})
	}
}
