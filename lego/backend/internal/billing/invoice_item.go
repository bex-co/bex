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
	"strconv"
	"strings"

	stripe "github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The usage rows Stripe bills as invoice items, not meter events: the cron job
// minimum (w9/m448, docs/ADR030 § Cron job minimum), a workspace plan's monthly
// fee and the waiver of an idle month's fee (w4/m689, docs/ADR030 §2, §19).
// Every catalog Price is one item on the workspace's Subscription, Stripe caps a
// Subscription at 20 items, and the catalog has 20
// (TestCatalogFitsOneSubscription). So such a row becomes one pending invoice
// item on the live Subscription, and the next invoice carries its line. The
// row's deterministic identifier is the item's idempotency key, so a retry
// inside Stripe's 24-hour key window creates nothing more, the same bound the
// meter events' identifiers have.

// invoiceItemKind is how rows of one usage kind become invoice items.
type invoiceItemKind struct {
	// name is the usage kind without its unit; the item's metadata key, the
	// export attempt's event name and the operation metric are spelled from it.
	name string
	// describe is the text of the invoice line that bills cents.
	describe func(c *StripeClient, ctx context.Context, e Event, cents int64) string
}

var invoiceItemKinds = map[string]invoiceItemKind{
	store.UsageKindCronMinimumMicroUSD:   {"cron_minimum", (*StripeClient).cronMinimumDescription},
	store.UsageKindPlanFeeMicroUSD:       {"plan_fee", planFeeDescription},
	store.UsageKindPlanFeeWaivedMicroUSD: {"plan_fee_waived", planFeeWaivedDescription},
}

// eventName is the export attempt's event name: the invoice item the row
// becomes, not a meter.
func (k invoiceItemKind) eventName() string { return "invoice_item." + k.name }

// idempotencyKey keys the item by the export identifier of the row it bills.
func (k invoiceItemKind) idempotencyKey(transactionID string) string {
	return "bex-" + strings.ReplaceAll(k.name, "_", "-") + "-" + transactionID
}

// resourceNameReader reads the retained names billing lines show
// (store.ResourceDisplayNames); *store.PGStore has it.
type resourceNameReader interface {
	ResourceDisplayNames(ctx context.Context, tenantID string, refs []store.ResourceDisplayName) (map[string]string, error)
}

// invoiceMonth is the calendar month an invoice item's row belongs to.
func invoiceMonth(e Event) string { return store.MonthStartUTC(e.Timestamp).Format("January 2006") }

// cronMinimumDescription is the invoice line: the cron job, by its retained
// name where one is recorded (a deleted cron job keeps it), and the calendar
// month whose minimum it bills.
func (c *StripeClient) cronMinimumDescription(ctx context.Context, e Event, _ int64) string {
	service := e.Properties["service_id"]
	if names, ok := c.state.(resourceNameReader); ok {
		ref := store.ResourceDisplayName{Kind: store.ResourceKindService, ID: service}
		if got, err := names.ResourceDisplayNames(ctx, e.CustomerID, []store.ResourceDisplayName{ref}); err == nil {
			if name := got[store.ResourceDisplayNameKey(ref.Kind, ref.ID)]; name != "" {
				service = core.PrintedName(name)
			}
		}
	}
	return fmt.Sprintf("Cron job minimum: %s, %s", service, invoiceMonth(e))
}

// planFeeDescription names the plan and the calendar month its fee is for, and
// says when it is not the whole month's.
func planFeeDescription(_ *StripeClient, _ context.Context, e Event, cents int64) string {
	plan := e.Properties["tier"]
	line := fmt.Sprintf("%s plan: %s", core.PlanTitle(plan), invoiceMonth(e))
	if cents < pricing.Default.WorkspaceFeeCents(plan) {
		line += " (part of the month)"
	}
	return line
}

// planFeeWaivedDescription is the waiver's line (docs/ADR030 §19).
func planFeeWaivedDescription(_ *StripeClient, _ context.Context, e Event, _ int64) string {
	return fmt.Sprintf("%s plan fee waived for %s: no services or activity", core.PlanTitle(e.Properties["tier"]), invoiceMonth(e))
}

// addInvoiceItem bills one row as a pending invoice item on the workspace's
// live Subscription; nil when Stripe accepted it or nothing is owed. The
// emitter has already provisioned the Customer and Subscription.
func (c *StripeClient) addInvoiceItem(ctx context.Context, kind invoiceItemKind, e Event) *IngestFailure {
	fail := func(code, message string, permanent bool) *IngestFailure {
		return &IngestFailure{TransactionID: e.TransactionID, Code: code, Message: message, Permanent: permanent}
	}
	microUSD, err := strconv.ParseInt(e.Properties["value"], 10, 64)
	if err != nil {
		return fail("invalid_quantity", kind.name+" quantity is not an integer", true)
	}
	cents := pricing.MicroUSDLineCents(microUSD)
	if cents <= 0 {
		return nil
	}
	customerID, ok := c.lookupCustomer(e.CustomerID)
	if !ok {
		return fail("customer_not_ready", "Stripe customer mapping unavailable", false)
	}
	sub, err := c.liveSubscription(ctx, e.CustomerID, customerID, false)
	if err != nil || sub == nil {
		return fail("subscription_not_ready", "Stripe Subscription unavailable", false)
	}
	params := &stripe.InvoiceItemParams{
		Customer:     stripe.String(customerID),
		Subscription: stripe.String(sub.ID),
		Amount:       stripe.Int64(pricing.MicroUSDSign(e.EventType) * cents),
		Currency:     stripe.String(string(stripe.CurrencyUSD)),
		Description:  stripe.String(kind.describe(c, ctx, e, cents)),
		Metadata: map[string]string{
			workspaceMetadataKey: e.CustomerID,
			"bex_" + kind.name:   e.TransactionID,
		},
	}
	if sub.AutomaticTax != nil && sub.AutomaticTax.Enabled {
		c.invoiceItemTax(params)
	}
	params.Context = ctx
	params.SetIdempotencyKey(kind.idempotencyKey(e.TransactionID))
	if _, err := c.sc.InvoiceItems.New(params); err != nil {
		code, message := safeStripeError(err)
		if permanentStripeError(err) {
			c.metrics.Operation(kind.name+"_item", "rejected")
			return fail(code, message, true)
		}
		c.metrics.Operation(kind.name+"_item", "retryable")
		return fail(code, "transient Stripe invoice item failure", false)
	}
	c.metrics.Operation(kind.name+"_item", "success")
	return nil
}
