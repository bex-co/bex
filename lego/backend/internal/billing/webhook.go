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
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	stripe "github.com/stripe/stripe-go/v86"
	"github.com/stripe/stripe-go/v86/webhook"
)

const maxStripeWebhookBytes = 1 << 20

// StripeWebhook verifies Stripe's signature and pinned API version before
// dispatch. Checkout completion performs its authoritative object re-reads;
// lifecycle events are reduced and committed by OnLifecycle before the 204.
type StripeWebhook struct {
	Secret              string
	ExpectedLivemode    bool
	OnLifecycle         func(context.Context, *stripe.Event) error
	OnCheckoutCompleted func(context.Context, *stripe.CheckoutSession) error
	// OnCustomerUpdated audits a default-payment-method change made in the
	// Billing Portal (w2/070).
	OnCustomerUpdated func(context.Context, *stripe.Event) error
	// OnTrust reduces trustEventTypes: invoice and dispute events feed the
	// agent-model trust tiers, threshold invoices and bad debt (ADR091
	// D10.1–D10.3).
	OnTrust func(context.Context, *stripe.Event) error
	Metrics *Metrics
}

func (h *StripeWebhook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.Secret == "" {
		http.Error(w, "Stripe billing webhook unavailable", http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxStripeWebhookBytes+1))
	if err != nil {
		h.Metrics.Operation("webhook_read", "error")
		http.Error(w, "read webhook", http.StatusBadRequest)
		return
	}
	if len(body) > maxStripeWebhookBytes {
		h.Metrics.Operation("webhook_size", "error")
		http.Error(w, "webhook body too large", http.StatusRequestEntityTooLarge)
		return
	}
	// Stripe retries every non-2xx answer, a 4xx included: in live mode for up
	// to three days with backoff, in a sandbox three times over a few hours.
	// A rejection below that no retry can fix is therefore an event lost once
	// the retries run out, so each one logs: a silent reject is
	// indistinguishable from "nothing happened", and the only writer of
	// payment_method_bound_at arrives through this handler. Never log the body
	// or the signature header.
	// IgnoreAPIVersionMismatch because the SDK's default ConstructEvent folds a
	// version mismatch into the same error as a forged signature — which would
	// both mislabel the failure in the log and reject a perfectly authentic
	// event. Authenticity is what this call must decide; version is judged
	// separately below.
	event, err := webhook.ConstructEventWithOptions(body, r.Header.Get("Stripe-Signature"), h.Secret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil {
		h.Metrics.Operation("webhook_signature", "error")
		log.Printf("billing: rejected Stripe webhook with an invalid signature: %v", err)
		http.Error(w, "invalid Stripe signature", http.StatusBadRequest)
		return
	}
	// An API version other than the SDK's is recorded but never rejected:
	// rejecting only makes Stripe send the same payload again until it gives
	// up. Versions read `<date>.<release>`, and Stripe makes breaking changes
	// only in a new release; a later date within one release only adds. So a
	// version in the SDK's release is skew (the endpoint was pinned before a
	// same-release SDK bump): counted, and no alert reads it. A handler that
	// starts to read a field added after the endpoint's version needs the
	// endpoint rotated first (runbook §5), or it finds the field empty.
	// Another release is drift and pages through BillingWebhookDrift,
	// because the handlers do not all re-read their objects: checkout
	// completion does (verifiedCheckout), but the lifecycle (lifecycle.go),
	// trust (trust.go) and customer.updated (portal_audit.go) handlers decode
	// this payload, relying on long-standing fields.
	if event.APIVersion != stripe.APIVersion {
		if apiRelease(event.APIVersion) == stripe.APIMajorVersion {
			h.Metrics.Operation("webhook_version", "skew")
			log.Printf("billing: Stripe webhook event=%s type=%s carries API version %q, the SDK's is %q (same release); dispatching",
				event.ID, event.Type, event.APIVersion, stripe.APIVersion)
		} else {
			h.Metrics.Operation("webhook_version", "error")
			log.Printf("billing: Stripe webhook event=%s type=%s carries API version %q from another release than the SDK's %q — dispatching anyway",
				event.ID, event.Type, event.APIVersion, stripe.APIVersion)
		}
	}
	if event.Livemode != h.ExpectedLivemode {
		h.Metrics.Operation("webhook_mode", "error")
		log.Printf("billing: rejected Stripe webhook event=%s type=%s: livemode=%t, expected %t",
			event.ID, event.Type, event.Livemode, h.ExpectedLivemode)
		http.Error(w, "Stripe event mode mismatch", http.StatusBadRequest)
		return
	}
	if isLifecycleEvent(event.Type) && h.OnLifecycle != nil {
		if err := h.OnLifecycle(r.Context(), &event); err != nil {
			h.Metrics.Operation("webhook_handler", "error")
			log.Printf("billing: Stripe lifecycle handler event=%s type=%s: %v", event.ID, event.Type, err)
			http.Error(w, "billing lifecycle unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	if isTrustEvent(event.Type) && h.OnTrust != nil {
		if err := h.OnTrust(r.Context(), &event); err != nil {
			h.Metrics.Operation("webhook_handler", "error")
			log.Printf("billing: Stripe trust handler event=%s type=%s: %v", event.ID, event.Type, err)
			http.Error(w, "billing trust unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	if event.Type == stripe.EventTypeCheckoutSessionCompleted {
		var session stripe.CheckoutSession
		if event.Data == nil || json.Unmarshal(event.Data.Raw, &session) != nil {
			http.Error(w, "invalid Checkout Session event", http.StatusBadRequest)
			return
		}
		if h.OnCheckoutCompleted != nil {
			if err := h.OnCheckoutCompleted(r.Context(), &session); err != nil {
				h.Metrics.Operation("webhook_handler", "error")
				log.Printf("billing: Stripe checkout.session.completed handler for %s: %v", session.ID, err)
				http.Error(w, "payment-setup handler unavailable", http.StatusServiceUnavailable)
				return
			}
		}
	}
	if event.Type == stripe.EventTypeCustomerUpdated && h.OnCustomerUpdated != nil {
		if err := h.OnCustomerUpdated(r.Context(), &event); err != nil {
			h.Metrics.Operation("webhook_handler", "error")
			log.Printf("billing: Stripe customer.updated handler event=%s: %v", event.ID, err)
			http.Error(w, "payment-method audit unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	h.Metrics.WebhookSucceeded(time.Now())
	w.WriteHeader(http.StatusNoContent)
}

// apiRelease is a Stripe API version's release name, the part stripe-go's own
// ConstructEvent compares with stripe.APIMajorVersion: "dahlia" for
// "2026-08-26.dahlia". A version from before Stripe named releases (a bare
// date) has none and returns "".
func apiRelease(version string) string {
	_, release, _ := strings.Cut(version, ".")
	return release
}
