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
	"strings"
	"time"

	"github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// workspaceBillingEmail is the workspace's billing email in effect (w6/179),
// the address every Customer bex creates for it takes. Empty when bex cannot
// name one, and with no reader (isolated tests).
func (c *StripeClient) workspaceBillingEmail(ctx context.Context, workspaceID string) (string, error) {
	if c.billingEmail == nil {
		return "", nil
	}
	email, err := c.billingEmail(ctx, workspaceID)
	if err != nil {
		return "", fmt.Errorf("stripe: read the billing email of workspace %s: %w", workspaceID, err)
	}
	return email, nil
}

// SetCustomerEmail sets the email of workspaceID's Stripe Customer (w6/m627):
// the address Stripe sends the workspace's receipts and finalized invoices to,
// where the account's customer-email settings send them. A workspace with no
// Customer, or whose Customer is gone, has nothing to update; one created
// later takes the billing email in effect then (workspaceBillingEmail).
func (c *StripeClient) SetCustomerEmail(ctx context.Context, workspaceID, email string) error {
	customerID, found, err := c.findCustomer(ctx, workspaceID)
	if err != nil || !found {
		return err
	}
	params := &stripe.CustomerParams{Email: stripe.String(email)}
	params.Context = ctx
	if _, err := c.sc.Customers.Update(customerID, params); err != nil && !resourceMissing(err) {
		var se *stripe.Error
		if errors.As(err, &se) && se.Type == stripe.ErrorTypeInvalidRequest && (se.Param == "email" || se.Code == stripe.ErrorCodeEmailInvalid) {
			return fmt.Errorf("%w: billing email is invalid", core.ErrBadRequest)
		}
		return fmt.Errorf("stripe: set the email of Customer %s for %s: %w", customerID, workspaceID, err)
	}
	return nil
}

// CustomerEmail is the email of a Stripe Customer; found is false for one that
// is gone.
func (c *StripeClient) CustomerEmail(ctx context.Context, customerID string) (email string, found bool, err error) {
	customer, gone, err := c.liveCustomer(ctx, customerID)
	if err != nil || gone {
		return "", false, err
	}
	return customer.Email, true, nil
}

// customerEmailInterval is how long a Stripe Customer can keep an address that
// is no longer its workspace's billing email.
const customerEmailInterval = 15 * time.Minute

// CustomerEmailStore is CustomerEmails' store surface; *store.PGStore
// satisfies it.
type CustomerEmailStore interface {
	BillingCustomers(ctx context.Context, livemode bool) ([]store.BillingProviderMapping, error)
	RunExclusive(ctx context.Context, name string, fn func(context.Context) error) (bool, error)
}

// CustomerEmailClient is the Stripe side; *StripeClient satisfies it.
type CustomerEmailClient interface {
	ExpectedLivemode() bool
	CustomerEmail(ctx context.Context, customerID string) (email string, found bool, err error)
	SetCustomerEmail(ctx context.Context, workspaceID, email string) error
}

// CustomerEmails keeps every workspace's Stripe Customer on its billing email
// (w3-routine/386). That email is often a person's: the owner's account email,
// or an account email the workspace set. When they leave, are demoted or delete
// their account, bex answers another address, and nothing tells Stripe. So this
// compares the two, rather than each of those writing to Stripe: none of them
// waits on Stripe or fails for it, a write Stripe missed is made on the next
// pass, and a Customer that was wrong before is corrected too.
type CustomerEmails struct {
	Store  CustomerEmailStore
	Stripe CustomerEmailClient
	// BillingEmail is the address a workspace's Customer should have, "" when
	// bex cannot tell: the Customer then keeps the one it has.
	BillingEmail func(ctx context.Context, workspaceID string) (string, error)
}

// Run compares until ctx ends.
func (e *CustomerEmails) Run(ctx context.Context) {
	core.Poll(ctx, "Stripe Customer emails", customerEmailInterval, e.RunOnce)
}

// RunOnce is one pass, on the one replica holding its lock. One Customer's
// failure never stops the others.
func (e *CustomerEmails) RunOnce(ctx context.Context) error {
	_, err := e.Store.RunExclusive(ctx, "billing:customer-emails", func(ctx context.Context) error {
		customers, err := e.Store.BillingCustomers(ctx, e.Stripe.ExpectedLivemode())
		if err != nil {
			return err
		}
		var errs []error
		for _, c := range customers {
			if err := e.follow(ctx, c); err != nil {
				errs = append(errs, fmt.Errorf("workspace %s: %w", c.WorkspaceID, err))
			}
		}
		return errors.Join(errs...)
	})
	return err
}

// follow gives one Customer its workspace's billing email. It reads Stripe's
// address before bex's, so that a billing email set meanwhile (Stripe first,
// then bex) is not taken for a wrong one.
func (e *CustomerEmails) follow(ctx context.Context, c store.BillingProviderMapping) error {
	current, found, err := e.Stripe.CustomerEmail(ctx, c.CustomerID)
	if err != nil || !found {
		return err
	}
	want, err := e.BillingEmail(ctx, c.WorkspaceID)
	if err != nil || want == "" || strings.EqualFold(current, want) {
		return err
	}
	if err := e.Stripe.SetCustomerEmail(ctx, c.WorkspaceID, want); err != nil {
		return err
	}
	log.Printf("billing: the Stripe Customer of workspace %s had another address than its billing email, and has it now", c.WorkspaceID)
	return nil
}
