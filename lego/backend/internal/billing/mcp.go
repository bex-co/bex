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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

type billingCheckoutArgs struct {
	SuccessURL string `json:"successUrl" jsonschema:"trusted dashboard URL after successful payment setup"`
	CancelURL  string `json:"cancelUrl" jsonschema:"trusted dashboard URL after cancellation"`
}

// removalOutput requires what a token without bex.read is answered too.
var removalOutput = mcputil.OutputSchema[PaymentMethodRemovalResult]("remove_payment_method", "paymentMethodRemoved")

type billingPortalArgs struct {
	ReturnURL string `json:"returnUrl" jsonschema:"trusted dashboard URL used to return from Stripe Customer Portal"`
}

// billingInfoArgs replaces a workspace's billing info, as REST's PUT does.
type billingInfoArgs struct {
	CompanyName string              `json:"companyName,omitempty" jsonschema:"company name the invoices bill; empty bills the workspace's own name"`
	Address     *billingAddressArgs `json:"address,omitempty" jsonschema:"postal address the invoices print; omitted removes it"`
	TaxID       *BillingTaxID       `json:"taxId,omitempty" jsonschema:"VAT or tax ID, typed as a Stripe customer tax ID type such as eu_vat, gb_vat or us_ein; omitted removes it"`
}

// billingAddressArgs is BillingAddress with every line but the country
// optional.
type billingAddressArgs struct {
	Line1      string `json:"line1,omitempty" jsonschema:"street address or PO box, at most 200 characters"`
	Line2      string `json:"line2,omitempty" jsonschema:"apartment, suite, unit or building, at most 200 characters"`
	City       string `json:"city,omitempty" jsonschema:"city, town or district, at most 200 characters"`
	State      string `json:"state,omitempty" jsonschema:"state, province, county or region, at most 200 characters"`
	PostalCode string `json:"postalCode,omitempty" jsonschema:"ZIP or postal code, at most 200 characters"`
	Country    string `json:"country" jsonschema:"ISO 3166-1 alpha-2 country code, such as DE or US"`
}

func (a billingInfoArgs) input() BillingInfoInput {
	in := BillingInfoInput{CompanyName: a.CompanyName, TaxID: a.TaxID}
	if a.Address != nil {
		address := BillingAddress(*a.Address)
		in.Address = &address
	}
	return in
}

func (s *Service) RegisterMCP(srv *mcp.Server) {
	// get_billing_info / update_billing_info — bex extension (w6/m628):
	// Render's public API and MCP have no billing read.
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_billing_info",
		Title:       "Get billing info",
		Description: "Get the workspace's billing info: the company name, address and VAT or tax ID shown on every invoice, and billTo, the name invoices bill (the company name, else the workspace's name). customerReady is false until a payment method was first added. Requires the Admin, Developer or Billing role, as Render's View billing details does.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, BillingInfo, error) {
		out, err := s.BillingInfo(ctx, core.NamedWorkspace(ctx))
		return nil, out, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_billing_info",
		Title:       "Update billing info",
		Description: "Replace the workspace's billing info shown on every later invoice: companyName (empty bills the workspace's name), address and taxId; an omitted address or taxId is removed. A field Stripe or bex refuses answers BILLING_INFO_INVALID naming it. Showing a tax ID collects no tax. Requires the Admin or Billing role; an app connected with OAuth is refused it, and the person sets billing info on the Billing page of the bex dashboard. Returns the saved billing info.",
		InputSchema: mcputil.InputSchema[billingInfoArgs](mcputil.NullableProperty("address", "taxId")),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in billingInfoArgs) (*mcp.CallToolResult, BillingInfo, error) {
		out, err := s.SetBillingInfo(ctx, core.NamedWorkspace(ctx), in.input())
		return nil, out, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_billing_readiness",
		Title:       "Get billing readiness",
		Description: "Get Stripe Billing onboarding readiness, including test/live mode, Customer/Subscription/payment-method state, the billing lifecycle (grace, enforcement, recovery) with the overdue invoice and its hosted payment page (lifecycle.overdueInvoice) while one is owed, whether the paid-intent gate is on (paymentMethodRequired), whether this workspace must bind a payment method before any resource use (paymentMethodOnboardingRequired — the sign-up wall, `all` gate mode), whether paid creates, plan upgrades and invites are refused because the payment method was removed (paymentMethodRemoved — until one is added again), when one can be added again after the workspace removed its own (paymentMethodLockedUntil), whether a paid plan change would pass its billing gates now (billingStatus: ACTIVE, PAYMENT_METHOD_REQUIRED, PAYMENT_METHOD_REMOVED, SUSPENDED while an overdue invoice holds the workspace, or UNKNOWN), and fail-closed tax configuration. Requires the Admin, Developer or Billing role, as Render's View billing details does.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, Readiness, error) {
		out, err := s.Status(ctx, core.NamedWorkspace(ctx))
		return nil, out, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_billing_checkout_session",
		Title:       "Create billing checkout session",
		Description: "Create a short-lived Stripe-hosted setup-mode Checkout URL for the workspace's existing metered Subscription. Requires the billing role or workspace admin and never returns a Stripe server credential. An app connected with OAuth is refused it: the person adds a payment method on the Billing page of the bex dashboard.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in billingCheckoutArgs) (*mcp.CallToolResult, HostedSession, error) {
		out, err := s.Checkout(ctx, core.NamedWorkspace(ctx), CheckoutRequest{SuccessURL: in.SuccessURL, CancelURL: in.CancelURL})
		return nil, out, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_billing_portal_session",
		Title:       "Create billing portal session",
		Description: "Create a short-lived Stripe Customer Portal URL scoped to the workspace's Customer. Requires the billing role or workspace admin and a trusted dashboard return URL. An app connected with OAuth is refused it: the person manages billing on the Billing page of the bex dashboard.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in billingPortalArgs) (*mcp.CallToolResult, HostedSession, error) {
		out, err := s.Portal(ctx, core.NamedWorkspace(ctx), PortalRequest{ReturnURL: in.ReturnURL})
		return nil, out, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:         "remove_payment_method",
		Title:        "Remove payment method",
		Description:  "Remove the workspace's payment method. Its unbilled usage is charged to it first. Then paid resources cannot be created, upgraded or resumed, and no payment method can be added again until the 1st of the next month (paymentMethodLockedUntil), so confirm with the user first. Refused with PAYMENT_METHOD_IN_USE while something in the workspace is billed, naming it; with BILLING_BALANCE_DUE and a payment link when the charge failed; and with BILLING_SETTLING while the usage is still counted: retry that one in a minute. Requires the billing role or workspace admin; an app connected with OAuth is refused it, and the person removes the card on the Billing page of the bex dashboard. Returns what get_billing_readiness does; a token without bex.read is answered only paymentMethodRemoved and paymentMethodLockedUntil.",
		Annotations:  &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(true)},
		OutputSchema: removalOutput,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, PaymentMethodRemovalResult, error) {
		out, err := s.RemovePaymentMethod(ctx, core.NamedWorkspace(ctx))
		return nil, out, err
	})
}
