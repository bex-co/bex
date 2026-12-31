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
	"slices"
	"strconv"
	"time"

	stripe "github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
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
	// refusedPaymentMethodMetadataKey is the last payment method chosen in the
	// portal that the card check refused. It is written once the refusal is
	// recorded, so all that can be left to do for that method is detach it.
	refusedPaymentMethodMetadataKey = "bex_refused_payment_method"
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

// portalChange is one change of a workspace Customer's default payment method,
// as its customer.updated event told it.
type portalChange struct {
	event       *stripe.Event
	workspaceID string
	// snapshot is the event's own Customer and customer the live one, read
	// since. A later change may already have moved the live one on.
	snapshot stripe.Customer
	customer *stripe.Customer
	// previous and chosen are the default before and after the change; "" is
	// none.
	previous, chosen string
}

// current reports whether the change still stands: Stripe redelivers events
// and does not order them, and a later change is its own event's to handle.
func (p portalChange) current() bool {
	return customerDefaultPaymentMethod(p.customer) == p.chosen
}

// RecordPortalPaymentMethodChange handles a default-payment-method change made
// in the Stripe Billing Portal, which bex otherwise never hears about (w2/070).
// The endpoint is account-wide, so a Customer that is not a bex workspace's
// current Customer is ignored.
//
// The new card passes the checks Checkout makes before anything is recorded or
// moved: one chosen while none can be added waits (refuseLockedCard), and one
// that fails ADR091 D10.5–D10.6 is refused (refusePortalCard).
// An accepted change is audited: Render's audit log records
// UpdateWorkspacePaymentMethodEvent whichever way the card changed. The row id
// derives from the event, so Stripe's retries cannot record it twice. The new
// card then becomes the one bex charges, and a removal that leaves none is
// recorded (followPortalPaymentMethod).
func (c *StripeClient) RecordPortalPaymentMethodChange(ctx context.Context, event *stripe.Event) error {
	if event == nil || event.Data == nil {
		return nil
	}
	previous, changed := previousDefaultPaymentMethod(event.Data.PreviousAttributes)
	if !changed {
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
	// bex's own writes: a Checkout's bind, and the default moving off a card it
	// refused.
	if checkoutBind(snapshot, event.Data.PreviousAttributes) || (previous != "" && previous == snapshot.Metadata[refusedPaymentMethodMetadataKey]) {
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
	change := portalChange{
		event: event, workspaceID: workspaceID, snapshot: snapshot, customer: customer,
		previous: previous, chosen: customerDefaultPaymentMethod(&snapshot),
	}
	if change.chosen == "" {
		// A removal through bex audited itself, by the member who asked for it.
		audited, err := c.removedThroughBex(ctx, workspaceID)
		if err != nil {
			return err
		}
		if !audited {
			if err := c.auditPortalChange(ctx, change); err != nil {
				return err
			}
		}
		return c.followPortalPaymentMethod(ctx, change, nil)
	}
	if customer.Metadata[refusedPaymentMethodMetadataKey] == change.chosen {
		return c.detachRefusedCard(ctx, workspaceID, change.chosen)
	}
	paymentMethod, err := c.paymentMethod(ctx, change.chosen)
	if err != nil {
		return err
	}
	if refused, err := c.refuseLockedCard(ctx, workspaceID, change.chosen); err != nil || refused {
		return err
	}
	reason, err := c.cardRejection(ctx, paymentMethod)
	if err != nil {
		return err
	}
	if reason != "" {
		return c.refusePortalCard(ctx, change, reason)
	}
	if err := c.auditPortalChange(ctx, change); err != nil {
		return err
	}
	return c.followPortalPaymentMethod(ctx, change, paymentMethod)
}

// auditPortalChange records the change by the member who opened the portal.
func (c *StripeClient) auditPortalChange(ctx context.Context, change portalChange) error {
	if c.audit == nil {
		return nil
	}
	caller, method := portalOpener(change.snapshot.Metadata, time.Unix(change.event.Created, 0))
	return c.auditPaymentMethodChange(ctx, ids.Derive(ids.Audit, "customer-updated", change.event.ID), change.workspaceID, caller, method)
}

// refusePortalCard undoes the choice of a card the check refused: the card the
// workspace already had is the default again, the reason is recorded, and the
// refused card is detached. Without such a card the workspace is recorded as
// having none, which is audited when the change took one away. A refused card
// that is no longer the default is left alone: bex never charges it.
//
// Every read comes before the first write, and the detach is last, so a
// delivery that fails midway is repeated whole and one that finished leaves the
// next nothing to do.
func (c *StripeClient) refusePortalCard(ctx context.Context, change portalChange, reason store.PaymentMethodRejection) error {
	if !change.current() {
		return nil
	}
	subscription, err := c.liveSubscription(ctx, change.workspaceID, change.customer.ID, false)
	if err != nil {
		return err
	}
	kept, err := c.cardToKeep(ctx, change, subscription)
	if err != nil {
		return err
	}
	if kept == "" && change.previous != "" {
		if err := c.auditPortalChange(ctx, change); err != nil {
			return err
		}
	}
	if err := c.recordPaymentMethodPresence(ctx, change.workspaceID, kept != ""); err != nil {
		return err
	}
	if own := subscriptionDefaultPaymentMethod(subscription); own != "" && own != kept {
		if err := c.setSubscriptionDefault(ctx, subscription.ID, kept); err != nil {
			return fmt.Errorf("stripe: restore Subscription default payment method of %s: %w", change.workspaceID, err)
		}
	}
	if err := c.recordRefusal(ctx, change.workspaceID, reason); err != nil {
		return err
	}
	restore := &stripe.CustomerParams{}
	if kept != "" {
		restore.InvoiceSettings = &stripe.CustomerInvoiceSettingsParams{DefaultPaymentMethod: stripe.String(kept)}
	}
	restore.AddMetadata(refusedPaymentMethodMetadataKey, change.chosen)
	restore.Context = ctx
	if _, err := c.sc.Customers.Update(change.customer.ID, restore); err != nil {
		return fmt.Errorf("stripe: restore Customer default payment method of %s: %w", change.workspaceID, err)
	}
	return c.detachRefusedCard(ctx, change.workspaceID, change.chosen)
}

// cardToKeep is the payment method a refusal leaves the workspace with, "" for
// none: the Customer's previous default, else the Subscription's own. Only an
// accepted card becomes the Subscription's, so that one is not checked again; a
// previous default that is another card is, since the event that chose it may
// not have been handled.
func (c *StripeClient) cardToKeep(ctx context.Context, change portalChange, subscription *stripe.Subscription) (string, error) {
	own := subscriptionDefaultPaymentMethod(subscription)
	for _, id := range slices.Compact([]string{change.previous, own}) {
		if id == "" || id == change.chosen {
			continue
		}
		paymentMethod, err := c.paymentMethod(ctx, id)
		if err != nil {
			return "", err
		}
		if paymentMethod == nil || paymentMethod.Customer == nil || paymentMethod.Customer.ID != change.customer.ID {
			continue
		}
		if id != own {
			reason, err := c.cardRejection(ctx, paymentMethod)
			if err != nil {
				return "", err
			}
			if reason != "" {
				continue
			}
		}
		return id, nil
	}
	return "", nil
}

// followPortalPaymentMethod makes the accepted card chosen in the portal the
// one bex charges (w6/m626); paymentMethod is nil when the change removed the
// default. A bex Checkout sets the card on both the Customer and the
// Subscription, and Stripe charges the Subscription's own default first; the
// portal changes the Customer's, and only may drop the Subscription's
// (docs.stripe.com/customer-management/integrate-customer-portal, the
// customer.updated row), which would leave Stripe retrying the card that
// failed. So a Subscription default other than the new card moves to it. Then,
// while dunning holds the workspace, the card pays its overdue invoices, as a
// Checkout-bound card does. Only a change that still stands is followed, so a
// redelivered event cannot move the Subscription back to an older card.
//
// Whether any default is left is recorded for the payment gate (w10/080): paid
// intent is refused from the removal of the last one until another is chosen.
func (c *StripeClient) followPortalPaymentMethod(ctx context.Context, change portalChange, paymentMethod *stripe.PaymentMethod) error {
	if !change.current() {
		return nil
	}
	workspaceID, customer := change.workspaceID, change.customer
	subscription, err := c.liveSubscription(ctx, workspaceID, customer.ID, false)
	if err != nil {
		return err
	}
	if err := c.recordPaymentMethodPresence(ctx, workspaceID, chargeable(customer, subscription)); err != nil {
		return err
	}
	if paymentMethod == nil {
		return nil
	}
	// The card answers an earlier refusal, unless it was chosen before it: then
	// the event's Customer does not name the refused card yet.
	if c.cards != nil && change.snapshot.Metadata[refusedPaymentMethodMetadataKey] == customer.Metadata[refusedPaymentMethodMetadataKey] {
		if err := c.cards.ClearPaymentMethodRejection(ctx, workspaceID); err != nil {
			return fmt.Errorf("clear payment-method rejection for %s: %w", workspaceID, err)
		}
	}
	if subscription == nil {
		return nil
	}
	if current := subscriptionDefaultPaymentMethod(subscription); current != "" && current != paymentMethod.ID {
		if err := c.setSubscriptionDefault(ctx, subscription.ID, paymentMethod.ID); err != nil {
			return fmt.Errorf("stripe: move Subscription default to the portal's payment method for %s: %w", workspaceID, err)
		}
	}
	c.payOverdueInvoices(ctx, workspaceID, customer.ID, subscription.ID, paymentMethod)
	return nil
}

// recordPaymentMethodPresence records for the payment gate whether the
// workspace has a payment method left to charge.
func (c *StripeClient) recordPaymentMethodPresence(ctx context.Context, workspaceID string, present bool) error {
	if c.state == nil {
		return nil
	}
	if err := c.state.SetPaymentMethodPresent(ctx, workspaceID, present, time.Now().UTC()); err != nil {
		return fmt.Errorf("stripe: record payment-method presence for %s: %w", workspaceID, err)
	}
	return nil
}

// paymentMethod reads a payment method, nil when Stripe has none by that id. A
// detached one still reads, without a Customer.
func (c *StripeClient) paymentMethod(ctx context.Context, id string) (*stripe.PaymentMethod, error) {
	params := &stripe.PaymentMethodParams{}
	params.Context = ctx
	paymentMethod, err := c.sc.PaymentMethods.Get(id, params)
	if resourceMissing(err) {
		return nil, nil
	}
	if err != nil {
		code, _ := safeStripeError(err)
		return nil, fmt.Errorf("stripe: retrieve payment method: %s", code)
	}
	return paymentMethod, nil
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

// previousDefaultPaymentMethod is the default a customer.updated event moved
// the Customer off ("" for none), and whether the event changed the default at
// all: Stripe lists in previous_attributes only the fields that changed.
func previousDefaultPaymentMethod(previous map[string]any) (id string, changed bool) {
	settings, ok := previous["invoice_settings"].(map[string]any)
	if !ok {
		return "", false
	}
	value, changed := settings["default_payment_method"]
	id, _ = value.(string)
	return id, changed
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
