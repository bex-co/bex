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
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	stripe "github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

const (
	checkoutSubscriptionMetadataKey = "bex_subscription"
	checkoutSessionLifetime         = 35 * time.Minute
)

type inputError struct{ message string }

func (e *inputError) Error() string { return e.message }

type stateError struct{ message string }

func (e *stateError) Error() string { return e.message }

// IsInputError reports a provider response that proves caller-visible setup is
// incomplete or mismatched, rather than a transient Stripe failure.
func IsInputError(err error) bool {
	var target *inputError
	return errors.As(err, &target)
}

func isStateError(err error) bool {
	var target *stateError
	return errors.As(err, &target)
}

// Readiness resolves Stripe objects without creating them. This makes GET a
// true read: estimate-only/excluded workspaces do not gain billing objects just
// because an admin opens the Usage page.
//
// The dashboard's shell and billing pages read it, and the payment dialog polls
// it every 2 s, so it spends as few Stripe round trips as it can (w22/m1090):
// the account's tax registrations come from a short cache, and the Customer
// and its Subscription are fetched together. A workspace with no mapping row
// still costs a Customer Search on every read: see findCustomer.
func (c *StripeClient) Readiness(ctx context.Context, workspaceID string) (Readiness, error) {
	accountTax := c.accountTax(ctx, c.cachedTaxRegistrations)
	out := Readiness{Mode: c.mode(), Tax: subscriptionTax(accountTax, nil)}
	customerID, found, err := c.findCustomer(ctx, workspaceID)
	if err != nil {
		return out, err
	}
	if !found {
		return out, nil
	}
	out.CustomerReady = true

	customerParams := &stripe.CustomerParams{}
	customerParams.Context = ctx
	// Expanded so Readiness can name the card ("visa ···4242") instead of only
	// reporting that one exists; unexpanded, Stripe returns the id alone.
	customerParams.AddExpand("invoice_settings.default_payment_method")
	var customer *stripe.Customer
	customerErr := make(chan error, 1)
	go func() {
		var err error
		customer, err = c.sc.Customers.Get(customerID, customerParams)
		customerErr <- err
	}()
	subscription, subscriptionErr := c.findSubscriptionObject(ctx, workspaceID, customerID)
	// The Customer's error wins when both fail, as it did when the Customer
	// was read first and a failure stopped the read there.
	if err := <-customerErr; err != nil {
		return out, fmt.Errorf("stripe: retrieve customer for %s: %w", workspaceID, err)
	}
	if subscriptionErr != nil {
		return out, subscriptionErr
	}
	if subscription == nil {
		out.PaymentMethodReady = chargeable(customer, nil)
		describeCard(&out, customerCard(customer))
		return out, nil
	}
	out.SubscriptionReady = true
	out.PaymentMethodReady = chargeable(customer, subscription)
	// The subscription's own default wins where it has one — that is the card
	// Stripe will actually charge for this workspace.
	if card := subscriptionCard(subscription); card != nil {
		describeCard(&out, card)
	} else {
		describeCard(&out, customerCard(customer))
	}
	out.Tax = subscriptionTax(accountTax, subscription)
	return out, nil
}

// CreateCheckoutSession creates setup-mode Checkout without minting anything
// in Stripe first. A workspace that already owns a Customer reuses
// it; one that does not gets customer_creation=always, so Stripe creates the
// Customer only when the user actually submits the form, and completion adopts
// it and attaches the metered Subscription. Opening the page and walking away
// therefore leaves no Customer and no cardless Subscription behind. It
// deliberately sends no line_items and no payment_method_types, so Stripe's
// dynamic payment-method selection remains active.
func (c *StripeClient) CreateCheckoutSession(ctx context.Context, workspaceID string, req CheckoutRequest) (HostedSession, error) {
	if err := c.validateReturnURL(req.SuccessURL); err != nil {
		return HostedSession{}, fmt.Errorf("successUrl: %w", err)
	}
	if err := c.validateReturnURL(req.CancelURL); err != nil {
		return HostedSession{}, fmt.Errorf("cancelUrl: %w", err)
	}
	customerID, found, err := c.findCustomer(ctx, workspaceID)
	if err != nil {
		return HostedSession{}, err
	}
	var subscription *stripe.Subscription
	if found {
		if subscription, err = c.findSubscriptionObject(ctx, workspaceID, customerID); err != nil {
			return HostedSession{}, err
		}
	}

	suffix, err := randomLetters(8)
	if err != nil {
		return HostedSession{}, fmt.Errorf("stripe: create Checkout request id: %w", err)
	}
	metadata := map[string]string{workspaceMetadataKey: workspaceID}
	if actor, ok := core.IdentityFrom(ctx); ok && actor.Subject != "" {
		metadata[actorMetadataKey] = actor.Subject
		metadata[actorMethodMetadataKey] = actor.Method
	}
	params := &stripe.CheckoutSessionParams{
		Mode:                  stripe.String(string(stripe.CheckoutSessionModeSetup)),
		Currency:              stripe.String(string(stripe.CurrencyUSD)),
		ClientReferenceID:     stripe.String(workspaceID),
		SuccessURL:            stripe.String(req.SuccessURL),
		CancelURL:             stripe.String(req.CancelURL),
		ExpiresAt:             stripe.Int64(time.Now().Add(checkoutSessionLifetime).Unix()),
		IntegrationIdentifier: stripe.String("bex_billing_" + suffix),
		Metadata:              metadata,
		SetupIntentData:       &stripe.CheckoutSessionSetupIntentDataParams{Metadata: metadata},
	}
	if found {
		params.Customer = stripe.String(customerID)
	} else {
		params.CustomerCreation = stripe.String(string(stripe.CheckoutSessionCustomerCreationAlways))
		// The Customer Checkout creates takes the workspace's billing email,
		// as one created any other way does (w6/179). Where bex cannot name
		// it, Stripe asks for one, and completion corrects it once it can.
		if email, err := c.workspaceBillingEmail(ctx, workspaceID); err != nil {
			log.Printf("billing: open Checkout for %s without its billing email: %v", workspaceID, err)
		} else if email != "" {
			params.CustomerEmail = stripe.String(email)
		}
	}
	// A setup session has no taxable transaction. Once the operator tax gate is
	// valid, Checkout collects and saves the location/tax-id inputs that the
	// Subscription's future automatic-tax invoices need. customer_update is only
	// valid for an existing Customer; a Checkout-created one gets its tax id
	// from the session and its address from the bound card at adoption.
	if tax := c.taxReadiness(ctx, subscription); tax.Configured {
		params.BillingAddressCollection = stripe.String("required")
		if found {
			params.CustomerUpdate = &stripe.CheckoutSessionCustomerUpdateParams{
				Address: stripe.String("auto"),
				Name:    stripe.String("auto"),
			}
		}
		params.TaxIDCollection = &stripe.CheckoutSessionTaxIDCollectionParams{Enabled: stripe.Bool(true)}
	}
	params.Context = ctx
	params.SetIdempotencyKey("bex-checkout-" + workspaceID + "-" + suffix)
	session, err := c.sc.CheckoutSessions.New(params)
	if err != nil {
		return HostedSession{}, fmt.Errorf("stripe: create Checkout Session for %s: %w", workspaceID, err)
	}
	if session.URL == "" || session.ID == "" || !c.expectedLivemode(session.Livemode) {
		return HostedSession{}, fmt.Errorf("stripe: Checkout Session returned an invalid mode or empty id/url")
	}
	// Record the intent separately from the binding. Best-effort on purpose: this
	// is analytics-grade provenance, and failing the checkout the user is standing
	// in front of to preserve it would be the wrong trade.
	if c.state != nil {
		if err := c.state.MarkCheckoutStarted(ctx, workspaceID, time.Now().UTC()); err != nil {
			log.Printf("billing: record checkout start for %s: %v", workspaceID, err)
		}
	}
	return HostedSession{URL: session.URL, ExpiresAt: time.Unix(session.ExpiresAt, 0).UTC().Format(time.RFC3339)}, nil
}

func (c *StripeClient) CreatePortalSession(ctx context.Context, workspaceID string, req PortalRequest) (HostedSession, error) {
	if err := c.validateReturnURL(req.ReturnURL); err != nil {
		return HostedSession{}, fmt.Errorf("returnUrl: %w", err)
	}
	customerID, found, err := c.findCustomer(ctx, workspaceID)
	if err != nil {
		return HostedSession{}, err
	}
	if !found {
		return HostedSession{}, &stateError{message: "Stripe Customer is not ready"}
	}
	if subscription, err := c.findSubscriptionObject(ctx, workspaceID, customerID); err != nil {
		return HostedSession{}, err
	} else if subscription == nil {
		return HostedSession{}, &stateError{message: "Stripe Subscription is not ready"}
	}
	params := &stripe.BillingPortalSessionParams{
		Customer:  stripe.String(customerID),
		ReturnURL: stripe.String(req.ReturnURL),
	}
	if c.portalConfigurationID != "" {
		params.Configuration = stripe.String(c.portalConfigurationID)
	}
	params.Context = ctx
	// Concurrent with the session create, joined before the URL is returned so
	// the opener is on the Customer before the member can change the card.
	opener := make(chan struct{})
	go func() {
		defer close(opener)
		c.recordPortalOpener(ctx, customerID)
	}()
	session, err := c.sc.BillingPortalSessions.New(params)
	<-opener
	if err != nil {
		return HostedSession{}, fmt.Errorf("stripe: create Portal Session for %s: %w", workspaceID, err)
	}
	if session.URL == "" || !c.expectedLivemode(session.Livemode) {
		return HostedSession{}, fmt.Errorf("stripe: Portal Session returned an invalid mode or empty URL")
	}
	return HostedSession{URL: session.URL}, nil
}

// CompleteCheckoutSession consumes an authenticated checkout.session.completed
// event. Every relationship is re-read from Stripe before defaults are bound;
// metadata alone is never trusted. Deterministic idempotency keys make replayed
// or reordered webhooks converge on the same Customer and Subscription state.
func (c *StripeClient) CompleteCheckoutSession(ctx context.Context, eventSession *stripe.CheckoutSession) error {
	checkout, err := c.verifiedCheckout(ctx, eventSession)
	if errors.Is(err, errSupersededCheckout) {
		return nil
	}
	if errors.Is(err, errForeignCheckout) {
		c.metrics.Operation("webhook_checkout", "foreign")
		log.Printf("billing: checkout.session.completed for %s carries no %s metadata, so another product on the Stripe account created it; acknowledged", eventSession.ID, workspaceMetadataKey)
		return nil
	}
	if err != nil {
		return err
	}
	paymentMethod, err := c.verifiedSetupPaymentMethod(ctx, checkout)
	if errors.Is(err, errDetachedPaymentMethod) {
		return nil
	}
	if err != nil {
		return err
	}
	if refused, err := c.refuseLockedCard(ctx, checkout.workspaceID, paymentMethod.ID); err != nil || refused {
		return err
	}
	// ADR091 D10.5–D10.6: a refused card is detached and never bound; the
	// event is acknowledged, since a retry could never bind it.
	reason, err := c.cardRejection(ctx, paymentMethod)
	if err != nil {
		return err
	}
	if reason != "" {
		return c.refuseCard(ctx, checkout.workspaceID, paymentMethod, reason)
	}
	if err := c.bindDefaultPaymentMethod(ctx, checkout, paymentMethod); err != nil {
		return err
	}
	// The verified webhook is the sole enforcement-snapshot writer. A failed
	// stamp fails webhook processing so Stripe retries; acknowledging here while
	// the local gate remained false would strand a paid-intent request even
	// though the provider defaults were successfully bound.
	if c.state != nil {
		if err := c.state.SetPaymentMethodBound(ctx, checkout.workspaceID, time.Now().UTC()); err != nil {
			return fmt.Errorf("stripe: persist payment-method binding for %s: %w", checkout.workspaceID, err)
		}
	}
	if c.audit != nil {
		if err := c.auditPaymentMethodChange(ctx, ids.Derive(ids.Audit, "checkout", checkout.sessionID), checkout.workspaceID, checkout.actor, checkout.actorMethod); err != nil {
			return err
		}
	}
	// Last, once nothing above can fail the event: the new card pays what
	// dunning holds the workspace for (w6/m626, overdue.go).
	c.payOverdueInvoices(ctx, checkout.workspaceID, checkout.customerID, checkout.subscription.ID, paymentMethod)
	// A completed Checkout leaves the Customer billing the workspace's name
	// and emailing its billing email, as every other Customer does (w6/m628,
	// w6/179): one the session created is named now, and any Customer's email
	// converges to the address in effect — one created while bex could name
	// none, typed by the member, changed mid-session, or left by a reset that
	// could not be written. Best-effort: the card is bound, and neither is
	// worth failing the event for.
	if err := c.fillCheckoutCustomer(ctx, checkout); err != nil {
		c.metrics.Operation("checkout_customer_details", "error")
		log.Printf("billing: name and email the Checkout Customer of %s: %v", checkout.workspaceID, err)
	}
	return nil
}

// verifiedCheckout is a Checkout Session re-read from Stripe and proven to
// belong to the workspace it claims, together with the Customer and
// Subscription that ownership resolved to.
type verifiedCheckout struct {
	sessionID     string
	setupIntentID string
	workspaceID   string
	customerID    string
	// actor/actorMethod name the member who opened the session; empty for
	// sessions opened before bex recorded them.
	actor        string
	actorMethod  string
	subscription *stripe.Subscription
	// checkoutCreatedCustomer is true when the session itself created the
	// Customer; binding then also seeds its billing address. It derives from
	// the session, not from whether this delivery adopted it, so a retried
	// webhook sends a byte-identical bind under the same idempotency key.
	checkoutCreatedCustomer bool
	// businessName is the business name Checkout collected with a tax ID,
	// which it saves as the Customer's name; empty without Stripe Tax.
	businessName string
}

// errSupersededCheckout reports a completed session whose Checkout-created
// Customer lost to another Customer the workspace acquired meanwhile (two
// tabs, both completed). The loser is deleted and the event acknowledged:
// retrying could never succeed, and the workspace keeps the winner's card.
var errSupersededCheckout = errors.New("checkout superseded by another workspace Customer")

// errForeignCheckout reports a session without bex's workspace metadata. The
// Stripe account is shared with other products, whose Checkout Sessions
// (payment and subscription mode among them) reach this endpoint too; bex
// stamps the metadata on every session it creates. The event is acknowledged,
// as the lifecycle, trust and customer.updated handlers acknowledge objects
// that are not bex's: failing it would only make Stripe retry it for three
// days.
var errForeignCheckout = errors.New("checkout session was not created by bex")

// verifiedCheckout re-reads the event's session from Stripe and proves the
// workspace owns the Customer it names; the event's own metadata is never
// trusted on its own. The re-read session's metadata is authoritative: only a
// holder of the account's secret key sets it, and bex stamps every session it
// creates; a session without it is another product's (errForeignCheckout).
// A Customer the session itself created (customer_creation=always) and that
// no workspace has claimed is adopted here; the Subscription is then ensured,
// so it never exists before a card does.
func (c *StripeClient) verifiedCheckout(ctx context.Context, eventSession *stripe.CheckoutSession) (verifiedCheckout, error) {
	if eventSession == nil || eventSession.ID == "" {
		return verifiedCheckout{}, &inputError{message: "checkout session is missing"}
	}
	params := &stripe.CheckoutSessionParams{}
	params.Context = ctx
	session, err := c.sc.CheckoutSessions.Get(eventSession.ID, params)
	if err != nil {
		return verifiedCheckout{}, fmt.Errorf("stripe: retrieve Checkout Session %s: %w", eventSession.ID, err)
	}
	workspaceID := session.Metadata[workspaceMetadataKey]
	if c.expectedLivemode(session.Livemode) && workspaceID == "" {
		return verifiedCheckout{}, errForeignCheckout
	}
	if !c.expectedLivemode(session.Livemode) || session.Mode != stripe.CheckoutSessionModeSetup || session.Status != stripe.CheckoutSessionStatusComplete {
		return verifiedCheckout{}, &inputError{message: "checkout session is not a completed setup session in the billing environment"}
	}
	if session.Customer == nil || session.Customer.ID == "" || session.SetupIntent == nil {
		return verifiedCheckout{}, &inputError{message: "checkout session ownership metadata is incomplete"}
	}
	createdBySession := session.CustomerCreation == stripe.CheckoutSessionCustomerCreationAlways
	customerID, found, err := c.findCustomer(ctx, workspaceID)
	if err != nil {
		return verifiedCheckout{}, err
	}
	switch {
	case found && customerID == session.Customer.ID:
	case !found && createdBySession:
		if err := c.adoptCheckoutCustomer(ctx, workspaceID, session.ID, session.Customer.ID); err != nil {
			return verifiedCheckout{}, err
		}
		customerID = session.Customer.ID
	case found && createdBySession:
		c.discardCheckoutCustomer(ctx, workspaceID, session.Customer.ID)
		return verifiedCheckout{}, errSupersededCheckout
	default:
		return verifiedCheckout{}, &inputError{message: "checkout session Customer does not belong to the workspace"}
	}
	subscription, err := c.findSubscriptionObject(ctx, workspaceID, customerID)
	if err != nil {
		return verifiedCheckout{}, err
	}
	// Sessions opened while Checkout still pre-minted the Subscription name it;
	// such a claim must still match.
	if claimed := session.Metadata[checkoutSubscriptionMetadataKey]; claimed != "" && (subscription == nil || subscription.ID != claimed) {
		return verifiedCheckout{}, &inputError{message: "checkout session Subscription does not belong to the workspace"}
	}
	if subscription == nil {
		if err := c.EnsureContract(ctx, workspaceID); err != nil {
			return verifiedCheckout{}, err
		}
		if subscription, err = c.findSubscriptionObject(ctx, workspaceID, customerID); err != nil {
			return verifiedCheckout{}, err
		}
		if subscription == nil {
			return verifiedCheckout{}, fmt.Errorf("stripe: subscription missing after ensure for workspace %s", workspaceID)
		}
	}
	return verifiedCheckout{
		sessionID:               session.ID,
		setupIntentID:           session.SetupIntent.ID,
		workspaceID:             workspaceID,
		customerID:              customerID,
		actor:                   session.Metadata[actorMetadataKey],
		actorMethod:             session.Metadata[actorMethodMetadataKey],
		subscription:            subscription,
		checkoutCreatedCustomer: createdBySession,
		businessName:            businessName(session),
	}, nil
}

func businessName(session *stripe.CheckoutSession) string {
	if session.CustomerDetails == nil {
		return ""
	}
	return session.CustomerDetails.BusinessName
}

// adoptCheckoutCustomer tags a Checkout-created Customer with its workspace and
// records the mapping. A Customer already tagged for another workspace is
// refused; one already tagged for this workspace is a replayed adoption.
func (c *StripeClient) adoptCheckoutCustomer(ctx context.Context, workspaceID, sessionID, customerID string) error {
	customer, gone, err := c.liveCustomer(ctx, customerID)
	if err != nil {
		return err
	}
	if gone || !c.expectedLivemode(customer.Livemode) {
		return &inputError{message: "checkout session Customer is not adoptable"}
	}
	if owner := customer.Metadata[workspaceMetadataKey]; owner != "" && owner != workspaceID {
		return &inputError{message: "checkout session Customer does not belong to the workspace"}
	}
	update := &stripe.CustomerParams{}
	update.Context = ctx
	update.AddMetadata(workspaceMetadataKey, workspaceID)
	update.SetIdempotencyKey("bex-adopt-customer-" + sessionID)
	if _, err := c.sc.Customers.Update(customerID, update); err != nil {
		return fmt.Errorf("stripe: adopt Checkout Customer for %s: %w", workspaceID, err)
	}
	return c.rememberCustomer(ctx, workspaceID, customerID)
}

// discardCheckoutCustomer deletes a Checkout-created Customer that lost the
// race to another workspace Customer. Best-effort: the abandoned-checkout
// reclaimer retries anything left behind.
func (c *StripeClient) discardCheckoutCustomer(ctx context.Context, workspaceID, customerID string) {
	c.metrics.Operation("checkout_superseded_customer", "success")
	if err := c.deleteCustomer(ctx, customerID); err != nil {
		log.Printf("billing: discard superseded Checkout Customer for %s: %v", workspaceID, err)
	}
}

// errDetachedPaymentMethod reports a session whose payment method is no
// longer attached to any Customer; the event is acknowledged.
var errDetachedPaymentMethod = errors.New("checkout payment method is detached")

// verifiedSetupPaymentMethod returns the payment method the session's
// SetupIntent succeeded on, once both the intent and the method are re-read and
// proven to belong to the verified Customer.
func (c *StripeClient) verifiedSetupPaymentMethod(ctx context.Context, checkout verifiedCheckout) (*stripe.PaymentMethod, error) {
	setupParams := &stripe.SetupIntentParams{}
	setupParams.Context = ctx
	setup, err := c.sc.SetupIntents.Get(checkout.setupIntentID, setupParams)
	if err != nil {
		return nil, fmt.Errorf("stripe: retrieve SetupIntent %s: %w", checkout.setupIntentID, err)
	}
	claimed := setup.Metadata[checkoutSubscriptionMetadataKey]
	if setup.Status != stripe.SetupIntentStatusSucceeded || setup.PaymentMethod == nil || setup.Customer == nil || setup.Customer.ID != checkout.customerID || setup.Metadata[workspaceMetadataKey] != checkout.workspaceID || (claimed != "" && claimed != checkout.subscription.ID) {
		return nil, &inputError{message: "SetupIntent does not prove the workspace payment setup"}
	}
	paymentMethodID := setup.PaymentMethod.ID
	pmParams := &stripe.PaymentMethodParams{}
	pmParams.Context = ctx
	paymentMethod, err := c.sc.PaymentMethods.Get(paymentMethodID, pmParams)
	if err != nil {
		return nil, fmt.Errorf("stripe: retrieve PaymentMethod %s: %w", paymentMethodID, err)
	}
	if paymentMethod.Customer == nil {
		// Detached since: refused at binding by an earlier delivery of this
		// event (or removed by the customer). It can never bind.
		return nil, errDetachedPaymentMethod
	}
	if paymentMethod.Customer.ID != checkout.customerID {
		return nil, &inputError{message: "payment method is not attached to the workspace Customer"}
	}
	return paymentMethod, nil
}

// bindDefaultPaymentMethod makes the proven method the default on both the
// Customer and the Subscription. Both idempotency keys derive from the session
// id, so a replayed or reordered webhook converges on the same state.
func (c *StripeClient) bindDefaultPaymentMethod(ctx context.Context, checkout verifiedCheckout, paymentMethod *stripe.PaymentMethod) error {
	paymentMethodID := paymentMethod.ID
	customerUpdate := &stripe.CustomerParams{InvoiceSettings: &stripe.CustomerInvoiceSettingsParams{DefaultPaymentMethod: stripe.String(paymentMethodID)}}
	// Marks the method this Checkout audits, so the customer.updated this write
	// fires is not audited a second time (RecordPortalPaymentMethodChange).
	customerUpdate.AddMetadata(boundPaymentMethodMetadataKey, paymentMethodID)
	// A Checkout-created Customer carries no address in setup mode (Stripe only
	// writes it back through customer_update, which needs a pre-existing
	// Customer). Seed it from the card's billing details so tax location reads
	// the same as it did for pre-minted Customers.
	if checkout.checkoutCreatedCustomer {
		customerUpdate.Address = addressParams(paymentMethod)
	}
	customerUpdate.Context = ctx
	customerUpdate.SetIdempotencyKey("bex-payment-customer-v2-" + checkout.sessionID)
	if _, err := c.sc.Customers.Update(checkout.customerID, customerUpdate); err != nil {
		return fmt.Errorf("stripe: bind Customer default payment method: %w", err)
	}
	subscriptionUpdate := &stripe.SubscriptionParams{
		DefaultPaymentMethod: stripe.String(paymentMethodID),
		ProrationBehavior:    stripe.String("none"),
	}
	// The card is now bound, so the subscription is no longer merely "checkout was
	// opened". Clearing the marker here keeps the Stripe side agreeing with
	// payment_method_bound_at, which stays the only authority.
	subscriptionUpdate.AddMetadata(pendingSetupMetadataKey, "")
	if tax := c.taxReadiness(ctx, checkout.subscription); tax.Configured {
		subscriptionUpdate.AutomaticTax = &stripe.SubscriptionAutomaticTaxParams{Enabled: stripe.Bool(true)}
	}
	subscriptionUpdate.Context = ctx
	subscriptionUpdate.SetIdempotencyKey("bex-payment-subscription-" + checkout.sessionID)
	if _, err := c.sc.Subscriptions.Update(checkout.subscription.ID, subscriptionUpdate); err != nil {
		return fmt.Errorf("stripe: bind Subscription default payment method: %w", err)
	}
	return nil
}

func (c *StripeClient) findSubscriptionObject(ctx context.Context, workspaceID, customerID string) (*stripe.Subscription, error) {
	return c.liveSubscription(ctx, workspaceID, customerID, true)
}

// liveSubscription is findSubscriptionObject; expandCard expands each
// Subscription's default_payment_method, which only a card reader needs.
func (c *StripeClient) liveSubscription(ctx context.Context, workspaceID, customerID string, expandCard bool) (*stripe.Subscription, error) {
	params := &stripe.SubscriptionListParams{
		ListParams: stripe.ListParams{Limit: stripe.Int64(100)},
		Customer:   stripe.String(customerID),
		Status:     stripe.String("all"),
	}
	params.Context = ctx
	if expandCard {
		// See Readiness: expanded so the card can be named, not just counted.
		params.AddExpand("data.default_payment_method")
	}
	iter := c.sc.Subscriptions.List(params)
	var found []*stripe.Subscription
	for iter.Next() {
		sub := iter.Subscription()
		if sub.Metadata[workspaceMetadataKey] != workspaceID || sub.Metadata[subscriptionMetadataKey] != "true" || sub.Status == stripe.SubscriptionStatusCanceled || sub.Status == stripe.SubscriptionStatusIncompleteExpired {
			continue
		}
		found = append(found, sub)
	}
	if err := iter.Err(); err != nil {
		return nil, fmt.Errorf("stripe: list subscriptions for %s: %w", workspaceID, err)
	}
	if len(found) > 1 {
		c.metrics.Operation("duplicate_subscription", "error")
		ids := make([]string, 0, len(found))
		for _, sub := range found {
			ids = append(ids, sub.ID)
		}
		return nil, fmt.Errorf("stripe: workspace %s has %d live bex subscriptions: %v", workspaceID, len(found), ids)
	}
	if len(found) == 0 {
		return nil, nil
	}
	if err := c.rememberSubscription(ctx, workspaceID, customerID, found[0].ID); err != nil {
		return nil, err
	}
	return found[0], nil
}

// taxReadiness is the tax readiness Checkout and card binding act on. They
// count the account's registrations afresh: what they decide is written to
// Stripe.
func (c *StripeClient) taxReadiness(ctx context.Context, subscription *stripe.Subscription) TaxReadiness {
	return subscriptionTax(c.accountTax(ctx, c.countTaxRegistrations), subscription)
}

// accountTax is the part of tax readiness every workspace shares: the
// product's tax configuration and the account's active registrations, which
// count counts.
func (c *StripeClient) accountTax(ctx context.Context, count func(context.Context) (int, error)) TaxReadiness {
	if c.taxCode == "" && c.taxBehavior == "" {
		return c.unconfiguredTax("product_tax_not_configured")
	}
	if !strings.HasPrefix(c.taxCode, "txcd_") || (c.taxBehavior != string(stripe.PriceTaxBehaviorExclusive) && c.taxBehavior != string(stripe.PriceTaxBehaviorInclusive)) {
		return c.unconfiguredTax("product_tax_configuration_invalid")
	}
	if _, err := c.resolvePriceIDs(ctx); err != nil {
		return c.unconfiguredTax("catalog_not_tax_ready")
	}
	registrations, err := count(ctx)
	if err != nil {
		return c.unconfiguredTax("registration_verification_failed")
	}
	if registrations == 0 {
		return c.unconfiguredTax("active_registration_missing")
	}
	return TaxReadiness{Configured: true, ProductTaxCode: c.taxCode, TaxBehavior: c.taxBehavior, RegistrationCount: registrations}
}

// subscriptionTax completes the account's tax readiness with whether the
// workspace's Subscription collects tax.
func subscriptionTax(tax TaxReadiness, subscription *stripe.Subscription) TaxReadiness {
	if !tax.Configured {
		return tax
	}
	tax.Enabled = subscription != nil && subscription.AutomaticTax != nil && subscription.AutomaticTax.Enabled
	if !tax.Enabled {
		tax.Reason = "payment_setup_required"
	}
	return tax
}

// countTaxRegistrations counts the account's active tax registrations in the
// client's mode.
func (c *StripeClient) countTaxRegistrations(ctx context.Context) (int, error) {
	params := &stripe.TaxRegistrationListParams{Status: stripe.String(string(stripe.TaxRegistrationStatusActive))}
	params.Context = ctx
	iter := c.sc.TaxRegistrations.List(params)
	registrations := 0
	for iter.Next() {
		if c.expectedLivemode(iter.TaxRegistration().Livemode) {
			registrations++
		}
	}
	return registrations, iter.Err()
}

// taxRegistrationsTTL is how long Readiness reuses a count of the account's
// tax registrations. They are an operator's Stripe setting, the same for every
// workspace, so a registration added in Stripe reaches readiness's
// registrationCount up to this much later.
const taxRegistrationsTTL = 5 * time.Minute

// cachedTaxRegistrations is countTaxRegistrations for Readiness, reused for
// taxRegistrationsTTL and keyed by the client's mode. A failed count is never
// kept: the next read asks Stripe again.
func (c *StripeClient) cachedTaxRegistrations(ctx context.Context) (int, error) {
	return c.taxRegistrations.Load(ctx, c.mode(), taxRegistrationsTTL, c.countTaxRegistrations)
}

func (c *StripeClient) unconfiguredTax(reason string) TaxReadiness {
	return TaxReadiness{Reason: reason, ProductTaxCode: c.taxCode, TaxBehavior: c.taxBehavior}
}

func (c *StripeClient) validateReturnURL(raw string) error {
	if raw == "" {
		return &inputError{message: "URL is required"}
	}
	trusted, err := url.Parse(c.dashboardURL)
	if err != nil || trusted.Scheme == "" || trusted.Host == "" {
		return &stateError{message: "trusted dashboard origin is not configured"}
	}
	candidate, err := url.Parse(raw)
	if err != nil || candidate.Scheme == "" || candidate.Host == "" || candidate.User != nil {
		return &inputError{message: "URL must be absolute"}
	}
	if !strings.EqualFold(candidate.Scheme, trusted.Scheme) || !strings.EqualFold(candidate.Host, trusted.Host) {
		return &inputError{message: "URL origin is not trusted"}
	}
	if candidate.Scheme != "https" && candidate.Hostname() != "localhost" && candidate.Hostname() != "127.0.0.1" {
		return &inputError{message: "URL must use HTTPS"}
	}
	return nil
}

func (c *StripeClient) mode() string {
	if c.testMode {
		return "test"
	}
	return "live"
}

func (c *StripeClient) expectedLivemode(livemode bool) bool {
	return livemode == !c.testMode
}

func customerDefaultPaymentMethod(customer *stripe.Customer) string {
	if customer != nil && customer.InvoiceSettings != nil && customer.InvoiceSettings.DefaultPaymentMethod != nil {
		return customer.InvoiceSettings.DefaultPaymentMethod.ID
	}
	return ""
}

// customerCard returns the customer's expanded default card, or nil when there
// is none, it is not a card, or the field was not expanded.
func customerCard(customer *stripe.Customer) *stripe.PaymentMethodCard {
	if customer == nil || customer.InvoiceSettings == nil {
		return nil
	}
	return paymentMethodCard(customer.InvoiceSettings.DefaultPaymentMethod)
}

// subscriptionCard returns the subscription's expanded default card, or nil.
func subscriptionCard(subscription *stripe.Subscription) *stripe.PaymentMethodCard {
	if subscription == nil {
		return nil
	}
	return paymentMethodCard(subscription.DefaultPaymentMethod)
}

func paymentMethodCard(pm *stripe.PaymentMethod) *stripe.PaymentMethodCard {
	if pm == nil || pm.Card == nil || pm.Card.Last4 == "" {
		return nil
	}
	return pm.Card
}

func describeCard(out *Readiness, card *stripe.PaymentMethodCard) {
	if card == nil {
		return
	}
	out.PaymentMethodBrand = string(card.Brand)
	out.PaymentMethodLast4 = card.Last4
}

func subscriptionDefaultPaymentMethod(subscription *stripe.Subscription) string {
	if subscription != nil && subscription.DefaultPaymentMethod != nil {
		return subscription.DefaultPaymentMethod.ID
	}
	return ""
}

// chargeable reports whether Stripe has a payment method to charge the
// workspace's invoices to: the Subscription's own default, else the Customer's.
// A method that is attached but the default of neither is never charged.
func chargeable(customer *stripe.Customer, subscription *stripe.Subscription) bool {
	return subscriptionDefaultPaymentMethod(subscription) != "" || customerDefaultPaymentMethod(customer) != ""
}

func randomLetters(n int) (string, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b), nil
}

func addressParams(pm *stripe.PaymentMethod) *stripe.AddressParams {
	if pm == nil || pm.BillingDetails == nil || pm.BillingDetails.Address == nil {
		return nil
	}
	a := pm.BillingDetails.Address
	if a.Country == "" {
		return nil
	}
	return &stripe.AddressParams{
		City: stripe.String(a.City), Country: stripe.String(a.Country),
		Line1: stripe.String(a.Line1), Line2: stripe.String(a.Line2),
		PostalCode: stripe.String(a.PostalCode), State: stripe.String(a.State),
	}
}
