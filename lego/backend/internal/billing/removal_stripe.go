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
	"log"
	"slices"
	"strings"

	stripe "github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// AttachedPaymentMethods lists every payment method attached to the
// workspace's Customer, not only its default: the default of the Customer and
// then the Subscription's own come last, so a detach that fails partway leaves
// the one Stripe charges in place.
func (c *StripeClient) AttachedPaymentMethods(ctx context.Context, workspaceID string) ([]string, error) {
	customerID, found, err := c.findCustomer(ctx, workspaceID)
	if err != nil || !found {
		return nil, err
	}
	customer, gone, err := c.liveCustomer(ctx, customerID)
	if err != nil || gone {
		return nil, err
	}
	subscription, err := c.liveSubscription(ctx, workspaceID, customerID, false)
	if err != nil {
		return nil, err
	}
	params := &stripe.PaymentMethodListParams{Customer: stripe.String(customerID)}
	params.Context = ctx
	params.Limit = stripe.Int64(100)
	iter := c.sc.PaymentMethods.List(params)
	var methods []string
	for iter.Next() {
		methods = append(methods, iter.PaymentMethod().ID)
	}
	if err := iter.Err(); err != nil {
		code, _ := safeStripeError(err)
		return nil, fmt.Errorf("stripe: list payment methods of %s: %s", workspaceID, code)
	}
	charged := []string{"", customerDefaultPaymentMethod(customer), subscriptionDefaultPaymentMethod(subscription)}
	rank := func(id string) int {
		for i := len(charged) - 1; i > 0; i-- {
			if charged[i] == id {
				return i
			}
		}
		return 0
	}
	slices.SortStableFunc(methods, func(a, b string) int { return rank(a) - rank(b) })
	return methods, nil
}

// DetachPaymentMethods detaches methods from their Customer in order and stops
// at the first that fails. Detaching is idempotent, so a retry ends the same.
func (c *StripeClient) DetachPaymentMethods(ctx context.Context, workspaceID string, methods []string) error {
	for _, id := range methods {
		if err := c.detachPaymentMethod(ctx, id); err != nil {
			c.metrics.Operation("payment_method_removal", "error")
			return fmt.Errorf("stripe: detach payment method of %s: %w", workspaceID, err)
		}
	}
	c.metrics.Operation("payment_method_removal", "success")
	c.clearSubscriptionDefault(ctx, workspaceID)
	return nil
}

// clearSubscriptionDefault clears a default the Subscription still names once
// its method is detached, so nothing reads the workspace as one Stripe can
// charge. Best-effort: the cards are gone, which is what was asked for.
func (c *StripeClient) clearSubscriptionDefault(ctx context.Context, workspaceID string) {
	customerID, found, err := c.findCustomer(ctx, workspaceID)
	if err == nil && found {
		subscription, serr := c.liveSubscription(ctx, workspaceID, customerID, false)
		err = serr
		if serr == nil && subscriptionDefaultPaymentMethod(subscription) != "" {
			err = c.setSubscriptionDefault(ctx, subscription.ID, "")
		}
	}
	if err != nil {
		code, _ := safeStripeError(err)
		log.Printf("billing: clear the Subscription default of %s after its payment method was removed: %s", workspaceID, code)
	}
}

// setSubscriptionDefault sets the Subscription's own default payment method;
// "" clears it.
func (c *StripeClient) setSubscriptionDefault(ctx context.Context, subscriptionID, paymentMethodID string) error {
	params := &stripe.SubscriptionParams{DefaultPaymentMethod: stripe.String(paymentMethodID), ProrationBehavior: stripe.String("none")}
	params.Context = ctx
	_, err := c.sc.Subscriptions.Update(subscriptionID, params)
	return err
}

// AuditPaymentMethodRemoval records the removal by the member who asked for it,
// as Render's UpdateWorkspacePaymentMethodEvent. The customer.updated its
// detach fires is not recorded again (RecordPortalPaymentMethodChange).
func (c *StripeClient) AuditPaymentMethodRemoval(ctx context.Context, workspaceID string, methods []string) error {
	if c.audit == nil || len(methods) == 0 {
		return nil
	}
	var caller, method string
	if actor, ok := core.IdentityFrom(ctx); ok {
		caller, method = actor.Subject, actor.Method
	}
	rowID := ids.Derive(ids.Audit, "payment-method-removal", workspaceID, strings.Join(methods, ","))
	return c.auditPaymentMethodChange(ctx, rowID, workspaceID, caller, method)
}

// errRemovalInProgress fails the webhook of a card added in Checkout or the
// portal while the workspace's card is being removed. Stripe delivers it again,
// by when the removal has ended and says whether the new card stays.
var errRemovalInProgress = errors.New("the workspace's payment method is being removed")

// removalState reads whether the workspace's card is being removed, and until
// when none can be added after it was; the zero value without a state store.
func (c *StripeClient) removalState(ctx context.Context, workspaceID string) (store.PaymentEligibility, error) {
	if c.state == nil {
		return store.PaymentEligibility{}, nil
	}
	eligibility, err := c.state.PaymentEligibility(ctx, workspaceID)
	if err != nil {
		return store.PaymentEligibility{}, fmt.Errorf("stripe: read the payment-method removal of %s: %w", workspaceID, err)
	}
	return eligibility, nil
}

// refuseLockedCard detaches a method that a Checkout or portal page opened
// before the removal of the workspace's card added after it, and reports whether
// it did. Nothing was charged, and the billing page says when a card can be
// added.
func (c *StripeClient) refuseLockedCard(ctx context.Context, workspaceID, paymentMethodID string) (bool, error) {
	eligibility, err := c.removalState(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	if eligibility.Removing {
		return false, errRemovalInProgress
	}
	if eligibility.LockedUntil == nil {
		return false, nil
	}
	if err := c.detachPaymentMethod(ctx, paymentMethodID); err != nil {
		return false, fmt.Errorf("stripe: detach payment method added to %s during its wait: %w", workspaceID, err)
	}
	c.metrics.Operation("card_refused", "removal_wait")
	log.Printf("billing: payment method refused at binding for %s: none can be added before %s", workspaceID, eligibility.LockedUntil.Format("2006-01-02"))
	return true, nil
}

// removedThroughBex reports whether the workspace's card is being removed, or
// was, by RemovePaymentMethod, which audits it.
func (c *StripeClient) removedThroughBex(ctx context.Context, workspaceID string) (bool, error) {
	eligibility, err := c.removalState(ctx, workspaceID)
	return eligibility.Removing || eligibility.LockedUntil != nil, err
}
