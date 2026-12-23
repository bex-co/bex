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
	"fmt"
	"log"
	"strconv"
	"time"

	stripe "github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

const (
	// portalActorMetadataKey, portalActorMethodMetadataKey and
	// portalOpenedAtMetadataKey record on the Customer who last opened the
	// Billing Portal and when (w2/070). A Portal Session carries no metadata of
	// its own, so this is the only place a later customer.updated can learn who
	// changed the card there.
	portalActorMetadataKey       = "bex_portal_actor"
	portalActorMethodMetadataKey = "bex_portal_actor_method"
	portalOpenedAtMetadataKey    = "bex_portal_opened_at"
	// boundPaymentMethodMetadataKey is the payment method a bex Checkout bound
	// as the Customer's default. That Checkout already audits the change, so a
	// customer.updated whose default is this method is not recorded again.
	boundPaymentMethodMetadataKey = "bex_bound_payment_method"
	// portalAttributionWindow bounds how long after opening the portal a
	// change is still attributed to the member who opened it; later changes
	// (Stripe staff, the API) are the system's.
	portalAttributionWindow = time.Hour
)

// recordPortalOpener stamps the member opening a Portal Session on the
// Customer. Best-effort, like the Checkout start marker: an unattributed audit
// row is a smaller loss than refusing the portal the member is waiting for.
func (c *StripeClient) recordPortalOpener(ctx context.Context, customerID string) {
	actor, ok := core.IdentityFrom(ctx)
	if !ok || actor.Subject == "" {
		return
	}
	params := &stripe.CustomerParams{}
	params.AddMetadata(portalActorMetadataKey, actor.Subject)
	params.AddMetadata(portalActorMethodMetadataKey, actor.Method)
	params.AddMetadata(portalOpenedAtMetadataKey, strconv.FormatInt(time.Now().Unix(), 10))
	params.Context = ctx
	if _, err := c.sc.Customers.Update(customerID, params); err != nil {
		log.Printf("billing: record portal opener on %s: %v", customerID, err)
	}
}

// RecordPortalPaymentMethodChange audits a default-payment-method change made
// in the Stripe Billing Portal, which bex otherwise never hears about (w2/070):
// Render's audit log records UpdateWorkspacePaymentMethodEvent whichever way
// the card changed. The endpoint is account-wide, so a Customer that is not a
// bex workspace's current Customer is ignored. The row id derives from the
// event, so Stripe's retries cannot record it twice. The new card then
// becomes the one bex charges, and a removal that leaves none is recorded
// (followPortalPaymentMethod).
func (c *StripeClient) RecordPortalPaymentMethodChange(ctx context.Context, event *stripe.Event) error {
	if event == nil || event.Data == nil || !defaultPaymentMethodChanged(event.Data.PreviousAttributes) {
		return nil
	}
	// The event's own Customer snapshot decides dedupe and attribution, so a
	// later card change or portal visit cannot rewrite what this change was.
	// Ownership is judged on the live Customer, as every handler re-reads.
	var snapshot stripe.Customer
	if json.Unmarshal(event.Data.Raw, &snapshot) != nil || snapshot.ID == "" {
		log.Printf("billing: customer.updated event=%s carries no Customer; acknowledged", event.ID)
		return nil
	}
	if checkoutBind(snapshot, event.Data.PreviousAttributes) {
		return nil
	}
	customer, gone, err := c.liveCustomer(ctx, snapshot.ID)
	if err != nil || gone {
		return err
	}
	workspaceID := customer.Metadata[workspaceMetadataKey]
	if workspaceID == "" || customer.Metadata[deletedAtMetadataKey] != "" {
		return nil
	}
	current, found, err := c.findCustomer(ctx, workspaceID)
	if err != nil {
		return err
	}
	if !found || current != customer.ID {
		return nil
	}
	// A removal through bex audited itself, by the member who asked for it.
	audited := false
	if customerDefaultPaymentMethod(&snapshot) == "" {
		if audited, err = c.removedThroughBex(ctx, workspaceID); err != nil {
			return err
		}
	}
	if c.audit != nil && !audited {
		caller, method := portalOpener(snapshot.Metadata, time.Unix(event.Created, 0))
		if err := c.auditPaymentMethodChange(ctx, ids.Derive(ids.Audit, "customer-updated", event.ID), workspaceID, caller, method); err != nil {
			return err
		}
	}
	return c.followPortalPaymentMethod(ctx, event.ID, workspaceID, customer)
}

// followPortalPaymentMethod makes the card chosen in the portal the one bex
// charges (w6/m626). A bex Checkout sets the card on both the Customer and the
// Subscription, and Stripe charges the Subscription's own default first; the
// portal changes the Customer's, and only may drop the Subscription's
// (docs.stripe.com/customer-management/integrate-customer-portal, the
// customer.updated row), which would leave Stripe retrying the card that
// failed. So a Subscription default other than the new card moves to it. Then,
// while dunning holds the workspace, the card pays its overdue invoices, as a
// Checkout-bound card does. The live Customer's default is followed, so a
// redelivered event cannot move the Subscription back to an older card.
//
// Whether any default is left is recorded for the payment gate (w10/080): paid
// intent is refused from the removal of the last one until another is chosen.
func (c *StripeClient) followPortalPaymentMethod(ctx context.Context, eventID, workspaceID string, customer *stripe.Customer) error {
	subscription, err := c.liveSubscription(ctx, workspaceID, customer.ID, false)
	if err != nil {
		return err
	}
	if c.state != nil {
		if err := c.state.SetPaymentMethodPresent(ctx, workspaceID, chargeable(customer, subscription), time.Now().UTC()); err != nil {
			return fmt.Errorf("stripe: record payment-method presence for %s: %w", workspaceID, err)
		}
	}
	paymentMethodID := customerDefaultPaymentMethod(customer)
	if paymentMethodID == "" || subscription == nil {
		return nil
	}
	if current := subscriptionDefaultPaymentMethod(subscription); current != "" && current != paymentMethodID {
		params := &stripe.SubscriptionParams{DefaultPaymentMethod: stripe.String(paymentMethodID), ProrationBehavior: stripe.String("none")}
		params.Context = ctx
		params.SetIdempotencyKey("bex-portal-subscription-" + eventID + "-" + paymentMethodID)
		if _, err := c.sc.Subscriptions.Update(subscription.ID, params); err != nil {
			return fmt.Errorf("stripe: move Subscription default to the portal's payment method for %s: %w", workspaceID, err)
		}
	}
	if c.overdue == nil {
		return nil
	}
	pmParams := &stripe.PaymentMethodParams{}
	pmParams.Context = ctx
	paymentMethod, err := c.sc.PaymentMethods.Get(paymentMethodID, pmParams)
	if err != nil {
		log.Printf("billing: retrieve the portal's payment method for %s: %v (overdue invoices not paid)", workspaceID, err)
		return nil
	}
	if paymentMethod.Customer == nil || paymentMethod.Customer.ID != customer.ID {
		return nil
	}
	c.payOverdueInvoices(ctx, workspaceID, customer.ID, subscription.ID, paymentMethod)
	return nil
}

// checkoutBind reports the write a bex Checkout makes when it binds a card:
// the default and bex_bound_payment_method change together, and that Checkout
// audits it itself. A portal change never touches metadata, so switching back
// to a Checkout-bound card in the portal is still recorded.
func checkoutBind(snapshot stripe.Customer, previous map[string]any) bool {
	_, metadataChanged := previous["metadata"]
	bound := snapshot.Metadata[boundPaymentMethodMetadataKey]
	return metadataChanged && bound != "" && bound == customerDefaultPaymentMethod(&snapshot)
}

// auditPaymentMethodChange records Render's UpdateWorkspacePaymentMethodEvent
// and, for the primary workspace, its organization counterpart. Each id is
// derived from the Stripe object, so a redelivered webhook converges on one row;
// a failure fails the webhook so Stripe retries. No card details are stored.
func (c *StripeClient) auditPaymentMethodChange(ctx context.Context, rowID, workspaceID, caller, method string) error {
	workspaceEvent := core.AuditEvent{
		ID:           rowID,
		Caller:       caller,
		CallerMethod: method,
		Verb:         core.AuditVerbUpdatePaymentMethod,
		Resource:     core.WorkspaceObject(workspaceID),
		Outcome:      core.AuditAllowed,
		At:           time.Now().UTC(),
	}
	if c.organizationForPrimaryWorkspace != nil {
		orgID, err := c.organizationForPrimaryWorkspace(ctx, workspaceID)
		if err != nil {
			return fmt.Errorf("stripe: resolve billing organization for %s: %w", workspaceID, err)
		}
		if orgID != "" {
			orgEvent := workspaceEvent
			orgEvent.ID = ids.Derive(ids.Audit, rowID, orgID)
			orgEvent.Verb = core.AuditVerbOrgUpdatePaymentMethod
			orgEvent.Resource = core.OrganizationObject(orgID)
			if batch, ok := c.audit.(core.AuditBatchSink); ok {
				return core.RecordAuditBatch(ctx, batch, workspaceEvent, orgEvent)
			}
			if err := c.audit.Record(ctx, orgEvent); err != nil {
				return fmt.Errorf("stripe: audit organization payment-method change: %w", err)
			}
		}
	}
	if err := c.audit.Record(ctx, workspaceEvent); err != nil {
		return fmt.Errorf("stripe: audit payment-method change for %s: %w", workspaceID, err)
	}
	return nil
}

// defaultPaymentMethodChanged reports whether a customer.updated event's
// previous_attributes include invoice_settings.default_payment_method — the
// only field Stripe lists there is one that changed.
func defaultPaymentMethodChanged(previous map[string]any) bool {
	settings, ok := previous["invoice_settings"].(map[string]any)
	if !ok {
		return false
	}
	_, changed := settings["default_payment_method"]
	return changed
}

// portalOpener is the member who opened the portal within the attribution
// window before the change, or empty (the system) when none did.
func portalOpener(metadata map[string]string, changedAt time.Time) (string, string) {
	openedAt, err := strconv.ParseInt(metadata[portalOpenedAtMetadataKey], 10, 64)
	if err != nil || metadata[portalActorMetadataKey] == "" {
		return "", ""
	}
	if age := changedAt.Sub(time.Unix(openedAt, 0)); age < 0 || age > portalAttributionWindow {
		return "", ""
	}
	return metadata[portalActorMetadataKey], metadata[portalActorMethodMetadataKey]
}
