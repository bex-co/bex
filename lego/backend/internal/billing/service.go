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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Readiness is the provider-neutral customer-billing state returned unchanged
// by REST, GraphQL, MCP, and the dashboard. Stripe object ids stay server-side:
// callers need state and hosted URLs, never provider credentials or topology.
type Readiness struct {
	WorkspaceID        string `json:"workspaceId"`
	Mode               string `json:"mode"`
	CustomerReady      bool   `json:"customerReady"`
	SubscriptionReady  bool   `json:"subscriptionReady"`
	PaymentMethodReady bool   `json:"paymentMethodReady"`
	// PaymentMethodBrand and PaymentMethodLast4 describe the card on file
	// ("visa", "4242") so a billing page can name it rather than say only that
	// one exists. Both empty when there is no method, when it is not a card, or
	// when the provider did not expand it — presenters fall back to the boolean.
	// Neither is a credential: the provider's payment-method id stays
	// server-side, as does every other Stripe object id.
	PaymentMethodBrand string `json:"paymentMethodBrand,omitempty"`
	PaymentMethodLast4 string `json:"paymentMethodLast4,omitempty"`
	// PaymentMethodRequired is the platform's BEX_REQUIRE_PAYMENT_METHOD gate
	// (ADR046), not whether this workspace already has a card. The dashboard
	// create-workspace flow uses it to disable Create on Pro/Scale until the
	// current workspace can bind a method; false ⇒ prior ungated behavior.
	PaymentMethodRequired bool `json:"paymentMethodRequired"`
	// PaymentMethodOnboardingRequired is the sign-up wall's one input: true when
	// this workspace cannot use ANY resource until a payment method is bound —
	// the gate runs in `all` mode (ADR075 D7) and the same marker read every
	// create consults (PaymentGate.RequirePaymentMethod) refuses the workspace
	// right now (not bound, not Mode-A excluded, not comped). Derived from the
	// gate itself rather than from PaymentMethodReady so the dashboard's wall
	// and the API's 402 cannot disagree; false whenever a create would pass.
	// Also false while PaymentMethodRemoved: that workspace is past sign-up and
	// has resources to manage, so only its paid intent is refused.
	PaymentMethodOnboardingRequired bool `json:"paymentMethodOnboardingRequired"`
	// PaymentMethodRemoved is true while the workspace is refused paid intent
	// because its last payment method was removed, in the Billing Portal or by
	// Stripe, until one binds again: Render's PAYMENT_METHOD_REMOVED (w10/080).
	// False for a workspace that never added one, and wherever paid intent
	// passes (the gate off, or an excluded or comped workspace).
	PaymentMethodRemoved bool `json:"paymentMethodRemoved"`
	// PaymentMethodLockedUntil is when a payment method can be added again after
	// the workspace removed its own (RFC 3339): the 1st of the next month, as on
	// Render. Empty when one can be added now.
	PaymentMethodLockedUntil string `json:"paymentMethodLockedUntil,omitempty"`
	// PaymentMethodRejection is why the last card offered was refused at
	// binding (ADR091 D10.5–D10.6): "prepaid_card" or "unpaid_balance"; empty
	// when none is pending. Cleared once a card is accepted.
	PaymentMethodRejection store.PaymentMethodRejection `json:"paymentMethodRejection,omitempty"`
	// BillingStatus is Render's owner.billingStatus as the gates a paid plan
	// change runs answer it (core.RequirePlanBilling): ACTIVE when both pass;
	// SUSPENDED while dunning enforcement holds billed changes
	// (BILLING_ENFORCED); PAYMENT_METHOD_REMOVED or PAYMENT_METHOD_REQUIRED
	// while the payment gate refuses paid intent (PAYMENT_REQUIRED); UNKNOWN
	// when a check could not be answered. A database's Plan page asks for a
	// card only while it refuses (w37/068).
	BillingStatus string        `json:"billingStatus"`
	Tax           TaxReadiness  `json:"tax"`
	Lifecycle     LifecycleView `json:"lifecycle"`
}

// The owner.billingStatus values bex reports (Readiness.BillingStatus), named
// as Render's enum names them.
const (
	BillingStatusActive                = "ACTIVE"
	BillingStatusPaymentMethodRequired = "PAYMENT_METHOD_REQUIRED"
	BillingStatusPaymentMethodRemoved  = "PAYMENT_METHOD_REMOVED"
	BillingStatusSuspended             = "SUSPENDED"
	BillingStatusUnknown               = "UNKNOWN"
)

type LifecycleView struct {
	Status           string   `json:"status"`
	Reason           string   `json:"reason,omitempty"`
	GraceDeadline    string   `json:"graceDeadline,omitempty"`
	EnforcementOwned bool     `json:"enforcementOwned"`
	RecoveryPending  bool     `json:"recoveryPending"`
	AllowedActions   []string `json:"allowedActions"`
	UpdatedAt        string   `json:"updatedAt,omitempty"`
	// OverdueInvoice names the invoice the workspace owes while dunning holds
	// it (grace, enforcing, enforced), with Stripe's hosted page to pay it:
	// the lifecycle alert's Pay now, as Render's Pay Now (w6/m626). Omitted
	// otherwise, and when Stripe could not be read.
	OverdueInvoice *OverdueInvoice `json:"overdueInvoice,omitempty"`
}

// TaxReadiness separates operator configuration from per-subscription
// activation. Configured is true only after the canonical product code,
// explicit price behavior, and an active registration are verified.
type TaxReadiness struct {
	Configured        bool   `json:"configured"`
	Enabled           bool   `json:"enabled"`
	Reason            string `json:"reason,omitempty"`
	ProductTaxCode    string `json:"productTaxCode,omitempty"`
	TaxBehavior       string `json:"taxBehavior,omitempty"`
	RegistrationCount int    `json:"registrationCount"`
}

// HostedSession is the only data bex returns for Stripe-hosted interactions.
// URL is short-lived and contains no bex or Stripe server credential.
type HostedSession struct {
	URL       string `json:"url"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

// CheckoutRequest and PortalRequest carry only redirect destinations. The
// provider validates them against its configured first-party dashboard origin.
type CheckoutRequest struct {
	SuccessURL string `json:"successUrl"`
	CancelURL  string `json:"cancelUrl"`
}

type PortalRequest struct {
	ReturnURL string `json:"returnUrl"`
}

// HostedProvider is the narrow Stripe seam used by the authorized core. It is
// intentionally not a generic payments abstraction: bex already owns exactly
// one metered Subscription and setup-mode Checkout augments that contract.
type HostedProvider interface {
	Readiness(ctx context.Context, workspaceID string) (Readiness, error)
	CreateCheckoutSession(ctx context.Context, workspaceID string, req CheckoutRequest) (HostedSession, error)
	CreatePortalSession(ctx context.Context, workspaceID string, req PortalRequest) (HostedSession, error)
	// OverdueInvoice is the workspace's oldest unpaid cycle invoice, nil when
	// none is.
	OverdueInvoice(ctx context.Context, workspaceID string) (*OverdueInvoice, error)
}

// Service owns customer-billing authorization and workspace resolution. Every
// adapter calls these three verbs so session ownership and error semantics
// cannot drift between surfaces.
type Service struct {
	*core.Base
	Provider HostedProvider
	State    LifecycleReader
	// Eligibility is the payment-eligibility read, which also carries the
	// card refusal at binding (ADR091 D10.5–D10.6); nil reports none.
	Eligibility PaymentEligibilityStore
	// Removal takes the workspace's card off bex (w10/m1209); nil answers
	// ErrBillingUnavailable.
	Removal *PaymentMethodRemoval
	// Info reads and writes billing info on the workspace's Stripe Customer
	// (w6/m628); nil answers ErrBillingUnavailable.
	Info BillingInfoProvider
}

type LifecycleReader interface {
	GetBillingLifecycle(context.Context, string) (store.BillingLifecycle, error)
}

// Status is the workspace's billing readiness (payment method, lifecycle,
// tax). Reading it is Render's "View billing details" (Admin, Developer and
// Billing, w9/m620); changing what it reports is Checkout and the Portal,
// which stay can_manage_billing.
func (s *Service) Status(ctx context.Context, workspaceID string) (Readiness, error) {
	ctx, tenantID, err := s.authorizeBillingRead(ctx, workspaceID)
	if err != nil {
		return Readiness{}, err
	}
	status, err := s.Provider.Readiness(ctx, tenantID)
	if err != nil {
		return Readiness{}, core.HideCause(core.ErrBillingUnavailable, fmt.Errorf("readiness: %w", err))
	}
	status.WorkspaceID = tenantID
	status.PaymentMethodRequired = s.Payment != nil
	// The payment gate a paid create or upgrade consults, asked once: the
	// sign-up wall and billingStatus both read its answer.
	paidIntent := s.RequirePaymentMethod(ctx, tenantID)
	status.PaymentMethodOnboardingRequired, err = s.onboardingRequired(paidIntent)
	if errors.Is(err, core.ErrBillingUnavailable) {
		return Readiness{}, err // the payment gate already hid and logged its cause
	}
	if err != nil {
		return Readiness{}, core.HideCause(core.ErrBillingUnavailable, fmt.Errorf("onboarding marker: %w", err))
	}
	status.Lifecycle, err = s.lifecycle(ctx, tenantID)
	if err != nil {
		return Readiness{}, core.HideCause(core.ErrBillingUnavailable, fmt.Errorf("lifecycle: %w", err))
	}
	// Only a workspace in dunning owes an overdue invoice, so only its read
	// costs the Stripe lookup. A failed lookup drops the link, not the read.
	if inDunning(status.Lifecycle.Status) {
		if status.Lifecycle.OverdueInvoice, err = s.Provider.OverdueInvoice(ctx, tenantID); err != nil {
			log.Printf("billing: overdue invoice of %s: %v (omitted from readiness)", tenantID, err)
		}
	}
	if s.Eligibility != nil {
		eligibility, err := s.Eligibility.PaymentEligibility(ctx, tenantID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return Readiness{}, core.HideCause(core.ErrBillingUnavailable, fmt.Errorf("payment eligibility: %w", err))
		}
		status.PaymentMethodRejection = eligibility.Rejection
		status.PaymentMethodLockedUntil = lockedUntil(eligibility)
		if eligibility.Removing {
			// Refused for the seconds a removal takes, which is not sign-up.
			status.PaymentMethodOnboardingRequired = false
		}
		if s.Payment != nil && eligibility.RemovalRefusesPaidIntent() {
			status.PaymentMethodRemoved = true
			status.PaymentMethodOnboardingRequired = false
		}
	}
	status.BillingStatus = s.billingStatus(ctx, tenantID, paidIntent, status.PaymentMethodRemoved)
	return status, nil
}

// billingStatus is Readiness.BillingStatus: the dunning check a paid plan
// change runs (core.RequireBillingMutation), then paidIntent, the payment
// gate's answer (core.RequirePaymentMethod). Either refusal makes a paid
// upgrade fail, so only their joint pass is ACTIVE.
func (s *Service) billingStatus(ctx context.Context, workspaceID string, paidIntent error, removed bool) string {
	held := s.RequireBillingMutation(ctx, workspaceID)
	switch {
	case errors.Is(held, core.ErrBillingEnforced):
		return BillingStatusSuspended
	case held != nil:
		log.Printf("billing: dunning check of %s: %v (billingStatus UNKNOWN)", workspaceID, held)
		return BillingStatusUnknown
	case paidIntent == nil:
		return BillingStatusActive
	case !errors.Is(paidIntent, core.ErrPaymentRequired):
		return BillingStatusUnknown // the gate already hid and logged its cause
	case removed:
		return BillingStatusPaymentMethodRemoved
	}
	return BillingStatusPaymentMethodRequired
}

// onboardingRequired reads paidIntent, the injected PaymentGate's answer to the
// exact question a create would ask, but only when the gate covers every plan
// (`all` mode): in paid-intent-only mode a card-less workspace can still run
// the free tier, so there is nothing to wall at sign-up. A refused workspace
// reads true; a marker read failure surfaces as the same ErrBillingUnavailable
// as the rest of Status.
func (s *Service) onboardingRequired(paidIntent error) (bool, error) {
	if s.Payment == nil || !s.PaymentAllPlans {
		return false, nil
	}
	switch {
	case paidIntent == nil:
		return false, nil
	case errors.Is(paidIntent, core.ErrPaymentRequired):
		return true, nil
	default:
		return false, paidIntent
	}
}

func (s *Service) lifecycle(ctx context.Context, workspaceID string) (LifecycleView, error) {
	if s.State == nil {
		return lifecycleView(store.BillingLifecycle{Status: store.BillingHealthy}), nil
	}
	state, err := s.State.GetBillingLifecycle(ctx, workspaceID)
	if errors.Is(err, store.ErrNotFound) {
		return lifecycleView(store.BillingLifecycle{Status: store.BillingHealthy}), nil
	}
	if err != nil {
		return LifecycleView{}, err
	}
	return lifecycleView(state), nil
}

func lifecycleView(state store.BillingLifecycle) LifecycleView {
	status := state.Status
	if status == "" {
		status = store.BillingHealthy
	}
	v := LifecycleView{Status: status, Reason: state.Reason, AllowedActions: []string{"update_payment_method", "open_portal"}}
	if state.GraceDeadline != nil {
		v.GraceDeadline = state.GraceDeadline.UTC().Format(time.RFC3339)
	}
	if !state.UpdatedAt.IsZero() {
		v.UpdatedAt = state.UpdatedAt.UTC().Format(time.RFC3339)
	}
	v.EnforcementOwned = status == store.BillingEnforcing || status == store.BillingEnforced || status == store.BillingRecovering
	v.RecoveryPending = status == store.BillingRecovering
	return v
}

func (s *Service) Checkout(ctx context.Context, workspaceID string, req CheckoutRequest) (HostedSession, error) {
	ctx, tenantID, err := s.authorizeBillingChange(ctx, workspaceID)
	if err != nil {
		return HostedSession{}, err
	}
	if err := s.cardLocked(ctx, tenantID); err != nil {
		return HostedSession{}, err
	}
	session, err := s.Provider.CreateCheckoutSession(ctx, tenantID, req)
	if err != nil {
		return HostedSession{}, classifyProviderError(err)
	}
	return session, nil
}

func (s *Service) Portal(ctx context.Context, workspaceID string, req PortalRequest) (HostedSession, error) {
	ctx, tenantID, err := s.authorizeBillingChange(ctx, workspaceID)
	if err != nil {
		return HostedSession{}, err
	}
	if err := s.cardLocked(ctx, tenantID); err != nil {
		return HostedSession{}, err
	}
	session, err := s.Provider.CreatePortalSession(ctx, tenantID, req)
	if err != nil {
		return HostedSession{}, classifyProviderError(err)
	}
	return session, nil
}

// authorizeBillingChange is the head of the verbs that change how the
// workspace is billed: Checkout, the Portal and the removal, which bind,
// change or remove its payment method, and its billing info. The export class
// comes first (ADR012 §7): a session, a platform client and an attributed key
// with workspace.settings.manage keep them, and an app a person connected over
// OAuth does not, as on Render, whose OAuth reaches only an MCP server with no
// billing tool. Then can_manage_billing, re-asserted uncached, so a member
// revoked inside PositiveTTL makes no last change.
func (s *Service) authorizeBillingChange(ctx context.Context, workspaceID string) (context.Context, string, error) {
	if s == nil || s.Base == nil {
		return ctx, "", core.ErrBillingUnavailable
	}
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return ctx, "", err
	}
	ctx, tenantID, err := s.authorize(ctx, workspaceID, core.RelCanManageBilling)
	if err != nil {
		return ctx, "", err
	}
	if err := s.AuthorizeFresh(ctx, core.RelCanManageBilling); err != nil {
		return ctx, "", err
	}
	return ctx, tenantID, nil
}

// authorizeBillingRead is the head of the billing reads, readiness and billing
// info: an app a person connected over OAuth is refused first
// (core.Base.RefuseConnectedApp), as on Render, whose OAuth reaches only an MCP
// server with no billing tool. Then can_view_billing.
func (s *Service) authorizeBillingRead(ctx context.Context, workspaceID string) (context.Context, string, error) {
	if s == nil || s.Base == nil {
		return ctx, "", core.ErrBillingUnavailable
	}
	if err := s.RefuseConnectedApp(ctx); err != nil {
		return ctx, "", err
	}
	return s.authorize(ctx, workspaceID, core.RelCanViewBilling)
}

// authorize resolves the workspace and checks relation on it: can_view_billing
// (developer, admin or billing) for the readiness read, can_manage_billing
// (billing or admin, model.fga) for the hosted-session links, which bind a
// payment method — so a billing-role member manages billing without
// workspace-admin (w1/m60), and a Developer reads it without changing it.
func (s *Service) authorize(ctx context.Context, workspaceID, relation string) (context.Context, string, error) {
	if s == nil || s.Base == nil {
		return ctx, "", core.ErrBillingUnavailable
	}
	if workspaceID != "" {
		ctx = core.WithWorkspace(ctx, workspaceID)
	}
	if err := s.Authorize(ctx, relation); err != nil {
		return ctx, "", err
	}
	if s.Provider == nil {
		return ctx, "", core.ErrBillingUnavailable
	}
	tenantID, ok := s.Tenant(ctx)
	if !ok || tenantID == "" || tenantID == core.DefaultTenant {
		return ctx, "", core.ErrBillingUnavailable
	}
	return ctx, tenantID, nil
}

func classifyProviderError(err error) error {
	if err == nil {
		return nil
	}
	if IsInputError(err) {
		return fmt.Errorf("%w: %v", core.ErrBadRequest, err)
	}
	if isStateError(err) {
		return fmt.Errorf("%w: %v", core.ErrConflict, err)
	}
	// Neither a caller-input nor a workspace-state error: an operator/integration
	// failure (a missing catalog price, a Stripe outage, a permissions gap). It
	// classifies as the public ErrBillingUnavailable, which sanitizeGraphQLErrors
	// deliberately does NOT log — and the dashboard's hosted-session hook shows a
	// generic toast — so without logging here the cause is invisible on every
	// surface. A workspace whose checkout dead-ends because a BillableMeterNames
	// dimension was added without rerunning scripts/stripe-billing-setup.py (the
	// disk_gb_hours live-catalog gap) must be diagnosable from bex-api logs.
	return core.HideCause(core.ErrBillingUnavailable, fmt.Errorf("hosted-session provider error: %w", err))
}
