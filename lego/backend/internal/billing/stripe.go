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
	"math/big"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	stripe "github.com/stripe/stripe-go/v86"
	"github.com/stripe/stripe-go/v86/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Re-basing constants: Stripe's unit_amount_decimal caps at 12 decimal places,
// too coarse for bex's per-byte / per-GB-second rates, so those meters are
// priced (and their events valued) in coarser units — GiB and GB-hours. The
// setup script (scripts/stripe-billing-setup.py) prices the matching meters
// identically; the two MUST agree.
const secondsPerHour = 3600

// workspaceMetadataKey tags each Stripe customer with its bex workspace id, so a
// customer is looked up by `metadata['bex_workspace']:'tea-…'` — the Stripe
// stable external-billing identity (m50; supersedes ADR040's old alias). bex never
// has to persist Stripe's own `cus_…` id: it is resolved (and process-cached)
// from the workspace tag.
const workspaceMetadataKey = "bex_workspace"

const (
	subscriptionMetadataKey = "bex_billing_contract"
	defaultCompCouponID     = "bex-comp-100"
	// deletedAtMetadataKey marks a Customer whose workspace has been deleted and
	// whose payment instruments and personal data have been retired. The object
	// survives for invoice retention; this says it is a tombstone, not a blank.
	deletedAtMetadataKey = "bex_deleted_at"
	// pendingSetupMetadataKey marks a Subscription minted ahead of the payment
	// page. EnsureContract runs before Checkout, so a live subscription proves
	// only that checkout was opened — never that a card was bound. Cleared once
	// the binding is recorded.
	pendingSetupMetadataKey = "bex_pending_setup"
	// actorMetadataKey records the member who opened a Checkout Session, so the
	// webhook that completes it can attribute the payment-method change in the
	// audit log (w2/067). A subject id, never contact details.
	actorMetadataKey = "bex_actor"
	// actorMethodMetadataKey is that member's auth method ("session" |
	// "oauth2"), which the audit log reads as Render's actor.type.
	actorMethodMetadataKey = "bex_actor_method"
)

var billableMeterNames = func() map[string]struct{} {
	out := make(map[string]struct{})
	for _, name := range pricing.Default.BillableMeterNames() {
		out[name] = struct{}{}
	}
	return out
}()

// HeldMeterSet is what bex-api holds until the Stripe catalog carries a
// meter's Price: the lookup keys StripeConfig.HeldMeters leaves off every
// Subscription and the usage kinds Emitter.HoldKinds keeps pending.
type HeldMeterSet struct {
	LookupKeys []string
	Kinds      []string
}

// HeldMeters is the hold for the meters whose live Price is not yet
// confirmed: agent_model_cost_microusd unless agentModelLive (ADR091 D3,
// BEX_STRIPE_AGENT_MODEL_METER) and custom_domain_hours unless
// customDomainLive (docs/ADR030 §16, BEX_STRIPE_CUSTOM_DOMAIN_METER).
func HeldMeters(agentModelLive, customDomainLive bool) HeldMeterSet {
	var held HeldMeterSet
	if !agentModelLive {
		held.LookupKeys = append(held.LookupKeys, store.UsageKindAgentModelCostMicroUSD)
		held.Kinds = append(held.Kinds, store.UsageKindAgentModelCostMicroUSD)
	}
	if !customDomainLive {
		held.LookupKeys = append(held.LookupKeys, pricing.CustomDomainMeter)
		held.Kinds = append(held.Kinds, store.UsageKindCustomDomainSeconds)
	}
	return held
}

// StripeConfig configures NewStripe. SecretKey is the only required field; empty
// ⇒ the billing sink is disabled (NewStripe returns nil), byte-identical.
type StripeConfig struct {
	SecretKey string // BEX_STRIPE_SECRET_KEY (restricted key) — empty ⇒ disabled
	// PublishableKey is safe to return only to the authenticated dashboard. It
	// must be from the same Stripe mode as SecretKey; the composition root
	// refuses a mismatch before constructing the client.
	PublishableKey string
	// BillingEpoch is both the emitter floor and the earliest subscription
	// backdate. It keeps pre-billing usage outside Stripe rating.
	BillingEpoch time.Time
	// CompCouponID is the perpetual 100%-off coupon provisioned by the setup
	// script. Empty uses the stable default "bex-comp-100".
	CompCouponID string
	// DashboardURL is the only origin Checkout and Portal may return to. An
	// empty value leaves hosted sessions unavailable while meter export and
	// invoice reads continue unchanged.
	DashboardURL string
	// PortalConfigurationID optionally pins sessions to the operator-owned test
	// portal configuration. Empty uses Stripe's default configuration.
	PortalConfigurationID string
	// TaxCode and TaxBehavior are an operator-confirmed pair. Tax remains
	// explicitly unconfigured unless both are present and the account has an
	// active registration; the runtime never guesses either value.
	TaxCode     string
	TaxBehavior string
	// HTTPClient / BaseURL override the SDK transport for tests (a stub backend);
	// production leaves both zero (Stripe's default api.stripe.com).
	HTTPClient *http.Client
	BaseURL    string
	// MaxNetworkRetries overrides the SDK retry count (nil ⇒ 2). Tests set 0 so
	// a 5xx surfaces immediately without real backoff.
	MaxNetworkRetries *int64
	// State persists the provider mapping/lifecycle default used by webhook
	// intake and polling. Nil is retained for isolated unit tests.
	State BillingStateStore
	// Audit records each completed payment-method change in the workspace audit
	// log. Nil is retained for isolated unit tests.
	Audit core.AuditSink

	OrganizationForPrimaryWorkspace func(context.Context, string) (string, error)

	// Metrics is the process-local, low-cardinality operational sink. Nil keeps
	// isolated tests and non-instrumented callers unchanged.
	Metrics *Metrics
	// HeldMeters are catalog lookup keys left out of every Subscription until
	// their Stripe Price is provisioned: the agent model cost meter while
	// BEX_STRIPE_AGENT_MODEL_METER is unset (ADR091 D3), custom_domain_hours
	// while BEX_STRIPE_CUSTOM_DOMAIN_METER is (docs/ADR030 §16). The emitter
	// holds their usage kinds pending, so a held meter is never billed against
	// a missing Price.
	HeldMeters []string
	// AgentModelThreshold returns a workspace's agent-model charge threshold
	// in micro-USD (nil = none, tier T4) for the agent-model item's
	// billing_thresholds.usage_gte (ADR091 D10.2): set when the item is
	// created and reconciled when an existing Subscription is synced. Nil
	// leaves every item without a threshold.
	AgentModelThreshold func(ctx context.Context, workspaceID string) (*int64, error)
	// SettleWait bounds how long settle before delete waits for Stripe to
	// aggregate exported usage (ADR091 D10.4); zero is DefaultSettleWait. A
	// caller not bound by a request (the account-deletion worker) lengthens
	// it per call with core.WithSettleWait.
	SettleWait time.Duration
	// Cards screens a payment method at binding against unpaid write-offs and
	// records why one was refused (ADR091 D10.5–D10.6). Nil still refuses
	// prepaid cards, but checks no fingerprint and records nothing.
	Cards CardScreenStore
	// Overdue pays a workspace's overdue invoices with a card bound while
	// dunning holds it, and records the recovery at once (w6/m626). Nil
	// (dunning off, isolated tests) pays nothing at binding.
	Overdue *OverduePayments
	// WorkspaceLabel reads the name a workspace's invoices bill: its display
	// name, else its slug (w6/m628). Nil (isolated tests) bills its id.
	WorkspaceLabel func(ctx context.Context, workspaceID string) (string, error)
	// BillingEmail reads a workspace's billing email in effect (w6/179): its
	// own address on Pro and higher, else its owner's account email. A
	// Customer Checkout or EnsureCustomer creates takes it, as workspace
	// creation's does. An empty answer, or nil (isolated tests), leaves the
	// email to Checkout, which asks for one.
	BillingEmail func(ctx context.Context, workspaceID string) (string, error)
}

// BillingStateStore is the narrow persistence seam the Stripe client needs.
// *store.PGStore satisfies it without making provider ids public state.
type BillingStateStore interface {
	UpsertBillingProviderMapping(context.Context, store.BillingProviderMapping) error
	EnsureBillingLifecycle(context.Context, string) (store.BillingLifecycle, error)
	SetPaymentMethodBound(context.Context, string, time.Time) error
	// SetPaymentMethodPresent records whether a workspace that bound a payment
	// method still has one Stripe can charge.
	SetPaymentMethodPresent(ctx context.Context, workspaceID string, present bool, at time.Time) error
	MarkCheckoutStarted(context.Context, string, time.Time) error
	// BillingCustomerID reads the persisted same-mode mapping. findCustomer
	// consults it before Customer Search, whose index lags writes — a Customer
	// adopted at Checkout completion is invisible to Search for up to a minute,
	// and a second replica must not mint a duplicate in that window.
	BillingCustomerID(ctx context.Context, workspaceID string, livemode bool) (string, bool, error)
	// MarkBillingSettling excuses the workspace's Subscription past_due until
	// until; settle before delete calls it before its anchor reset.
	MarkBillingSettling(ctx context.Context, workspaceID string, until time.Time) error
	// PaymentEligibilityStore tells the webhooks a card the customer removed
	// through bex from one Stripe lost, and when one can be added again.
	PaymentEligibilityStore
}

// compile-time check: the Stripe sink satisfies the emitter's Ingester seam,
// so m47's emitter/outbox is reused unchanged.
var _ Ingester = (*StripeClient)(nil)

// StripeClient ships bex usage to Stripe Billing: a workspace becomes a Stripe
// Customer, and each sealed usage row becomes a meter event (m50). It satisfies
// the emitter's Ingester seam, so the seal-then-emit outbox, epoch floor, and
// deterministic id (m47) are reused unchanged — only the sink is Stripe.
type StripeClient struct {
	sc *client.API

	mu        sync.Mutex
	customers map[string]string // workspace id (tea-…) → Stripe customer id (cus_…)
	priceIDs  []string          // complete active catalog, resolved once
	// priceMeters maps each catalog price to its Stripe meter, resolved with
	// priceIDs; syncedContracts holds Subscriptions already brought up to that
	// catalog in this process (syncContractItems).
	priceMeters     map[string]string
	syncedContracts map[string]bool
	// priceByKey maps each resolved catalog lookup key to its Price.
	priceByKey map[string]string
	// taxRegistrations caches the count of the account's active tax
	// registrations, by mode (cachedTaxRegistrations).
	taxRegistrations core.TTLCache[int]

	billingEpoch          time.Time
	compCouponID          string
	dashboardURL          string
	portalConfigurationID string
	taxCode               string
	heldMeters            []string
	agentModelThreshold   func(ctx context.Context, workspaceID string) (*int64, error)
	taxBehavior           string
	testMode              bool
	publishableKey        string
	state                 BillingStateStore
	cards                 CardScreenStore
	overdue               *OverduePayments
	workspaceLabel        func(ctx context.Context, workspaceID string) (string, error)
	billingEmail          func(ctx context.Context, workspaceID string) (string, error)
	settleWait            time.Duration
	audit                 core.AuditSink

	organizationForPrimaryWorkspace func(context.Context, string) (string, error)

	metrics *Metrics
}

// NewStripe builds a StripeClient, or returns nil when SecretKey is unset — the
// byte-identical "billing off" path. Network retries are handled by the SDK;
// deterministic meter-event identifiers deduplicate within Stripe's documented
// rolling uniqueness window.
func NewStripe(cfg StripeConfig) *StripeClient {
	if cfg.SecretKey == "" {
		return nil
	}
	retries := int64(2)
	if cfg.MaxNetworkRetries != nil {
		retries = *cfg.MaxNetworkRetries
	}
	apiBackend := stripe.GetBackendWithConfig(stripe.APIBackend, &stripe.BackendConfig{
		HTTPClient:        cfg.HTTPClient,
		URL:               stripeURL(cfg.BaseURL),
		MaxNetworkRetries: stripe.Int64(retries),
		LeveledLogger:     stripeLogger{},
	})
	sc := &client.API{}
	sc.Init(cfg.SecretKey, &stripe.Backends{API: apiBackend})
	compCouponID := cfg.CompCouponID
	if compCouponID == "" {
		compCouponID = defaultCompCouponID
	}
	return &StripeClient{
		sc:                    sc,
		customers:             map[string]string{},
		billingEpoch:          cfg.BillingEpoch.UTC(),
		compCouponID:          compCouponID,
		dashboardURL:          strings.TrimRight(cfg.DashboardURL, "/"),
		portalConfigurationID: cfg.PortalConfigurationID,
		taxCode:               cfg.TaxCode,
		heldMeters:            slices.Clone(cfg.HeldMeters),
		agentModelThreshold:   cfg.AgentModelThreshold,
		taxBehavior:           cfg.TaxBehavior,
		testMode:              strings.Contains(cfg.SecretKey, "_test_"),
		publishableKey:        cfg.PublishableKey,
		state:                 cfg.State,
		cards:                 cfg.Cards,
		overdue:               cfg.Overdue,
		workspaceLabel:        cfg.WorkspaceLabel,
		billingEmail:          cfg.BillingEmail,
		settleWait:            cfg.SettleWait,
		audit:                 cfg.Audit,

		organizationForPrimaryWorkspace: cfg.OrganizationForPrimaryWorkspace,

		metrics: cfg.Metrics,
	}
}

// stripeLogger is stripe-go's logger: the SDK's error lines print through
// bex-api's own log, except two that name no failure. One is a request error
// whose answer bex takes as success, a duplicate meter event
// (duplicateMeterEvent): the SDK's default logger printed each at [ERROR], 116
// in six hours on production, each for an event Stripe already held
// (w37/m1145). The other is a request its caller canceled
// (core.CallerCanceled, ctx the request's own context): 8 in 40 hours, each
// under a GraphQL request whose caller had gone (w37/055). The call still
// returns that cancellation to its caller, which reports it. Like the default
// logger it prints errors only: the SDK's warnings and info are its retries and
// timings, which the caller's own result reports.
type stripeLogger struct{}

// The SDK takes its logger as any and panics at NewStripe on one that fits
// neither of its logger interfaces.
var _ stripe.ContextLeveledLoggerInterface = stripeLogger{}

func (stripeLogger) Debugf(context.Context, string, ...any) {}
func (stripeLogger) Infof(context.Context, string, ...any)  {}
func (stripeLogger) Warnf(context.Context, string, ...any)  {}

func (stripeLogger) Errorf(ctx context.Context, format string, v ...any) {
	for _, arg := range v {
		if err, ok := arg.(error); ok && (duplicateMeterEvent(err) || core.CallerCanceled(ctx, err)) {
			return
		}
	}
	log.Printf("billing: stripe-go: "+format, v...)
}

func stripeURL(base string) *string {
	if base == "" {
		return nil // SDK default (https://api.stripe.com)
	}
	return stripe.String(base)
}

// EnsureCustomer resolves the workspace's Stripe customer, creating it on first
// sight. Idempotent: a process cache short-circuits, and a metadata search
// (`bex_workspace`) recovers an existing customer after a restart before any
// create. The customer id is cached so IngestBatch can stamp meter events with
// it.
func (c *StripeClient) EnsureCustomer(ctx context.Context, tenantID string) error {
	if _, found, err := c.findCustomer(ctx, tenantID); err != nil {
		return err
	} else if found {
		return nil
	}
	// None exists — create one tagged with the workspace id, named after the
	// workspace, the Bill-to of its invoices (w6/m628), and sending its
	// receipts and invoices to the workspace's billing email (w6/179). The
	// idempotency key closes concurrent create races while Customer Search
	// catches restarts.
	name, err := c.workspaceName(ctx, tenantID)
	if err != nil {
		return err
	}
	email, err := c.workspaceBillingEmail(ctx, tenantID)
	if err != nil {
		return err
	}
	cp := &stripe.CustomerParams{
		Name:     stripe.String(name),
		Metadata: map[string]string{workspaceMetadataKey: tenantID},
	}
	if email != "" {
		cp.Email = stripe.String(email)
	}
	cp.Context = ctx
	cp.SetIdempotencyKey("bex-customer-" + tenantID)
	cust, err := c.sc.Customers.New(cp)
	if err != nil {
		return fmt.Errorf("stripe: create customer %s: %w", tenantID, err)
	}
	return c.rememberCustomer(ctx, tenantID, cust.ID)
}

// findCustomer resolves a workspace without creating it. Billing reads use
// this path so a billing_excluded workspace can never gain a Stripe Customer
// merely because somebody opened its usage page.
//
// A workspace with no mapping row costs a Customer Search on every call, and
// a miss is deliberately not cached (w22/m1090). Adoption and EnsureCustomer
// tag the Customer in Stripe before they write the mapping, and a failed
// mapping write leaves a tagged Customer that only this search finds until
// the webhook is redelivered. A cached miss would hide it from readiness,
// and would let EnsureCustomer mint a second Customer for the workspace.
func (c *StripeClient) findCustomer(ctx context.Context, tenantID string) (string, bool, error) {
	// With persistence wired, the mapping — not this replica's cache — is the
	// authority: another replica may have reclaimed the Customer and dropped
	// the row, and a stale cached id would be passed to Checkout or mistaken
	// for the workspace's winning Customer at completion.
	if c.state != nil {
		id, found, err := c.state.BillingCustomerID(ctx, tenantID, c.ExpectedLivemode())
		if err != nil {
			return "", false, fmt.Errorf("stripe: read customer mapping for %s: %w", tenantID, err)
		}
		if found {
			c.storeCustomer(tenantID, id)
			return id, true, nil
		}
		c.forgetCustomer(tenantID)
	} else if id, ok := c.lookupCustomer(tenantID); ok {
		return id, true, nil
	}
	sp := &stripe.CustomerSearchParams{}
	sp.Context = ctx
	sp.Limit = stripe.Int64(100)
	sp.Query = fmt.Sprintf("metadata['%s']:'%s'", workspaceMetadataKey, tenantID)
	iter := c.sc.Customers.Search(sp)
	var found []string
	for iter.Next() {
		found = append(found, iter.Customer().ID)
	}
	if err := iter.Err(); err != nil {
		return "", false, fmt.Errorf("stripe: search customer %s: %w", tenantID, err)
	}
	if len(found) > 1 {
		c.metrics.Operation("duplicate_customer", "error")
		return "", false, fmt.Errorf("stripe: workspace %s has %d Customers with metadata %s: %v", tenantID, len(found), workspaceMetadataKey, found)
	}
	if len(found) == 0 {
		return "", false, nil
	}
	if err := c.rememberCustomer(ctx, tenantID, found[0]); err != nil {
		return "", false, err
	}
	return found[0], true, nil
}

func (c *StripeClient) rememberCustomer(ctx context.Context, tenantID, customerID string) error {
	if c.state != nil {
		if err := c.state.UpsertBillingProviderMapping(ctx, store.BillingProviderMapping{
			WorkspaceID: tenantID, CustomerID: customerID, Livemode: !c.testMode,
		}); err != nil {
			return fmt.Errorf("stripe: persist customer mapping for %s: %w", tenantID, err)
		}
		if _, err := c.state.EnsureBillingLifecycle(ctx, tenantID); err != nil {
			return fmt.Errorf("stripe: initialize billing lifecycle for %s: %w", tenantID, err)
		}
	}
	c.storeCustomer(tenantID, customerID)
	return nil
}

func (c *StripeClient) rememberSubscription(ctx context.Context, tenantID, customerID, subscriptionID string) error {
	if c.state == nil {
		return nil
	}
	if err := c.state.UpsertBillingProviderMapping(ctx, store.BillingProviderMapping{
		WorkspaceID: tenantID, CustomerID: customerID, SubscriptionID: subscriptionID, Livemode: !c.testMode,
	}); err != nil {
		return fmt.Errorf("stripe: persist Subscription mapping for %s: %w", tenantID, err)
	}
	_, err := c.state.EnsureBillingLifecycle(ctx, tenantID)
	return err
}

func (c *StripeClient) ExpectedLivemode() bool { return !c.testMode }

// IngestBatch ships each event to Stripe as a meter event (the /v1/ingest
// equivalent). Stripe deduplicates the deterministic Identifier within its
// documented rolling uniqueness window. A permanent client error (4xx) is
// dead-lettered — logged and skipped — so one bad event never blocks the batch;
// a transient/other error is returned so the emitter leaves the rows un-stamped
// and retries next cycle.
func (c *StripeClient) IngestBatch(ctx context.Context, events []Event) IngestResult {
	result := IngestResult{}
	for _, e := range events {
		if e.EventType == store.UsageKindCronMinimumMicroUSD {
			if failure := c.addCronMinimumItem(ctx, e); failure != nil {
				result.Failed = append(result.Failed, *failure)
			} else {
				result.Accepted = append(result.Accepted, e.TransactionID)
			}
			continue
		}
		eventName, value, skip := stripeMeterEvent(e)
		if skip {
			// Free/zero-rate rows are intentionally accounted locally without a
			// provider event; otherwise they would remain in the outbox forever.
			result.Accepted = append(result.Accepted, e.TransactionID)
			continue
		}
		if _, ok := fitMeterValue(value); !ok {
			log.Printf("billing: meter value too large for Stripe transaction=%s event=%s", e.TransactionID, eventName)
			result.Failed = append(result.Failed, IngestFailure{
				TransactionID: e.TransactionID, Code: meterValueTooLarge,
				Message: "the value's integer part has more than the 15 digits Stripe accepts in a meter event", Permanent: true,
			})
			continue
		}
		custID, ok := c.lookupCustomer(e.CustomerID)
		if !ok {
			result.Failed = append(result.Failed, IngestFailure{
				TransactionID: e.TransactionID, Code: "customer_not_ready",
				Message: "Stripe customer mapping unavailable", Permanent: false,
			})
			continue
		}
		params := &stripe.BillingMeterEventParams{
			EventName:  stripe.String(eventName),
			Identifier: stripe.String(e.TransactionID),
			Timestamp:  stripe.Int64(e.Timestamp.Unix()),
			Payload: map[string]string{
				"stripe_customer_id": custID,
				"value":              value,
			},
		}
		params.Context = ctx
		if _, err := c.sc.BillingMeterEvents.New(params); err != nil {
			// Two bex-api replicas can race on the same deterministic event. Stripe
			// guarantees identifier uniqueness for at least 24h; its duplicate
			// response therefore proves that this exact outbox event was already
			// accepted and is safe to stamp locally.
			if duplicateMeterEvent(err) {
				result.Accepted = append(result.Accepted, e.TransactionID)
				continue
			}
			if permanentStripeError(err) {
				code, message := safeStripeError(err)
				log.Printf("billing: Stripe meter event rejected transaction=%s event=%s code=%s", e.TransactionID, eventName, code)
				result.Failed = append(result.Failed, IngestFailure{
					TransactionID: e.TransactionID, Code: code, Message: message, Permanent: true,
				})
				continue
			}
			code, _ := safeStripeError(err)
			log.Printf("billing: Stripe meter event retryable transaction=%s event=%s code=%s", e.TransactionID, eventName, code)
			result.Failed = append(result.Failed, IngestFailure{
				TransactionID: e.TransactionID, Code: code,
				Message: "transient Stripe meter-event failure", Permanent: false,
			})
			continue
		}
		result.Accepted = append(result.Accepted, e.TransactionID)
	}
	return result
}

// duplicateMeterEvent reports whether err is Stripe's idempotent-duplicate
// answer for a meter event — the identifier is already recorded, so this exact
// event is provably at Stripe and the local row is safe to stamp accepted.
//
// The v1 meter-event API does not return a `duplicate_meter_event` code: it
// answers with a bare 400 invalid_request_error carrying no code at all and the
// message "An event already exists with identifier <id>.". Matching only the
// code therefore missed every production occurrence, and the two-replica race
// this guard exists for dead-lettered 257 already-billed rows as permanent
// rejects (.pm/w3/036). Both shapes are accepted; the code check stays in case
// Stripe starts populating it.
func duplicateMeterEvent(err error) bool {
	var se *stripe.Error
	if !errors.As(err, &se) {
		return false
	}
	if string(se.Code) == "duplicate_meter_event" {
		return true
	}
	return se.Type == stripe.ErrorTypeInvalidRequest &&
		strings.Contains(strings.ToLower(se.Msg), "event already exists with identifier")
}

// safeStripeError reduces an SDK error to bounded, non-payment diagnostics.
// The provider request id, response body, parameters, and full payload are
// deliberately excluded from durable state and logs.
func safeStripeError(err error) (code, message string) {
	code = "provider_error"
	message = "Stripe rejected the meter event"
	var se *stripe.Error
	if !errors.As(err, &se) {
		return code, message
	}
	if se.Code != "" {
		code = string(se.Code)
	} else if se.Type != "" {
		code = string(se.Type)
	}
	if se.Msg != "" {
		message = se.Msg
	}
	return core.BoundText(code, 80), core.BoundText(message, 240)
}

// meterValueTooLarge is the reject code of a meter value whose integer part
// alone has more than the 15 digits Stripe accepts in a meter event
// (pricing.MaxMeterDigits): it is held in the reject queue, never sent.
const meterValueTooLarge = "meter_value_too_large"

// fitMeterValue fits any branch's value to Stripe's meter-event limits with
// pricing.StripeMeterDecimal, the rule the scaled branches already render with
// (w2/m1177): 223374.301675977651 is sent as 223374.301675978. ok is false when
// the integer part alone needs more than 15 digits, or a rounding carries it to
// a sixteenth (999999999999999.5), which no rounding of the decimals fixes and a
// truncated number would bill wrongly (w9/m1191). A value that is not a decimal
// is returned unchanged, for Stripe to judge.
func fitMeterValue(value string) (string, bool) {
	r, ok := new(big.Rat).SetString(value)
	if !ok {
		return value, true
	}
	fitted := pricing.StripeMeterDecimal(r)
	if len(strings.TrimLeft(strings.NewReplacer(".", "", "-", "").Replace(fitted), "0")) > pricing.MaxMeterDigits {
		return value, false
	}
	return fitted, true
}

// stripeMeterEvent maps a generic bex usage Event onto the Stripe meter it
// belongs to (meterEventFor), with its value fitted to the digits Stripe
// accepts (fitMeterValue). A value no rounding fits is returned as it is, and
// IngestBatch holds it as a permanent reject.
func stripeMeterEvent(e Event) (eventName, value string, skip bool) {
	eventName, value, skip = meterEventFor(e)
	if skip {
		return eventName, value, skip
	}
	if fitted, ok := fitMeterValue(value); ok {
		value = fitted
	}
	return eventName, value, skip
}

// meterEventFor maps a generic bex usage Event onto the Stripe meter it
// belongs to (m50): instance_seconds rates per (resource_kind, tier), so it
// carries a composed event name; bandwidth and storage are re-based to GiB /
// GB-hours to fit Stripe's price precision. Free-tier instance_seconds has no
// meter (nothing is owed), so it is skipped. Kept in lockstep with
// scripts/stripe-billing-setup.py.
func meterEventFor(e Event) (eventName, value string, skip bool) {
	// An hour a plan's allowance covered owes nothing (docs/ADR030 §13, §14),
	// and neither does a row only ever shown: an agent session's sandbox's CPU
	// and memory before sandboxUsage.agentBilledFrom, which its weighted
	// compute charge pays for (w6/m566).
	if e.Unbilled || pricing.HasAllowance(e.EventType) && e.Properties["value"] == "0" {
		return "", "", true
	}
	switch e.EventType {
	case store.UsageKindInstanceSeconds:
		tier := e.Properties["tier"]
		if tier == "" || tier == "free" {
			return "", "", true
		}
		rk := store.NormalizeResourceKind(e.Properties["resource_kind"])
		if rk == store.ResourceKindKeyValue {
			// Every Key Value tier bills on one cost meter, so the
			// catalog fits Stripe's 20 items per Subscription.
			cost, ok := pricing.Default.KeyValueCostMicroUSD(tier, e.Properties["value"])
			if !ok {
				return "", "", true
			}
			return pricing.KeyValueCostMeter, cost, false
		}
		name := fmt.Sprintf("instance_seconds.%s.%s", rk, tier)
		if _, ok := billableMeterNames[name]; !ok {
			return "", "", true // unknown/zero-rate tier: same policy as pricing estimate
		}
		return name, e.Properties["value"], false
	case store.UsageKindCronInstanceSeconds:
		// Cron job active run time from pricing.yaml cronJob.billedFrom (w4/m715):
		// exported onto the existing instance_seconds.service.<tier> Stripe meter
		// scaled by exact rational cronRate / computeRate so the catalog stays
		// within Stripe's 20 items per Subscription.
		tier := e.Properties["tier"]
		if tier == "" || tier == "free" || store.NormalizeResourceKind(e.Properties["resource_kind"]) != store.ResourceKindService {
			return "", "", true
		}
		name := fmt.Sprintf("instance_seconds.%s.%s", store.ResourceKindService, tier)
		if _, ok := billableMeterNames[name]; !ok {
			return "", "", true
		}
		units, ok := pricing.Default.CronComputeUnits(tier, e.Properties["value"])
		if !ok {
			return "", "", true
		}
		return name, units, false
	case store.UsageKindEgressBytes:
		return "egress_gib", scaleDown(e.Properties["value"], pricing.BytesPerGiB), false
	case store.UsageKindStorageGBSeconds:
		// Used bytes bill only before storageCapacity.billedFrom: the outbox
		// read marks a row from it Unbilled (store.storageShown, w4/m713),
		// which returned above. A Free datastore's included storage is owed
		// nothing (w4/427).
		if e.Properties["tier"] == "free" {
			return "", "", true
		}
		return "storage_gb_hours", scaleDown(e.Properties["value"], secondsPerHour), false
	case store.UsageKindStorageCapacityGBSeconds:
		// A Postgres's storage capacity, every instance's, as Render bills it
		// (w4/m713), on the same GB-hour meter and rate used bytes were billed
		// on: no new Price, and the Subscription stays within Stripe's 20
		// items. Its rows before storageCapacity.billedFrom are Unbilled and
		// returned above. Free is included at $0 (w4/427), and only a Postgres
		// writes the kind.
		if e.Properties["tier"] == "free" || store.NormalizeResourceKind(e.Properties["resource_kind"]) != store.ResourceKindPostgres {
			return "", "", true
		}
		return "storage_gb_hours", scaleDown(e.Properties["value"], secondsPerHour), false
	case store.UsageKindDiskGBSeconds:
		// Same GB-hour rebase as storage, a separate meter: the basis
		// (provisioned vs used) and the rate both differ (ADR082 D8/D9).
		return "disk_gb_hours", scaleDown(e.Properties["value"], secondsPerHour), false
	case store.UsageKindBuildSeconds:
		return "build_seconds", e.Properties["value"], false
	case store.UsageKindSandboxComputeSeconds:
		if _, ok := billableMeterNames[store.UsageKindSandboxComputeSeconds]; !ok {
			return "", "", true
		}
		return store.UsageKindSandboxComputeSeconds, e.Properties["value"], false
	case store.UsageKindSandboxCPUSeconds, store.UsageKindSandboxMemoryGBSeconds:
		// A sandbox's used CPU and allocated memory (w22/m314). Rows from
		// before the switch were recorded beside the weighted charge, which
		// already billed those hours, and are never exported. From the switch
		// on both ride the sandbox_compute_seconds meter as the weighted units
		// that cost the same: the catalog has no room for two more items, and
		// the default branch below would send each under its own name, where
		// no meter exists.
		if !pricing.Default.SandboxUsageBilledAt(e.Timestamp) {
			return "", "", true
		}
		if _, ok := billableMeterNames[store.UsageKindSandboxComputeSeconds]; !ok {
			return "", "", true
		}
		units, ok := pricing.Default.SandboxUsageWeightedUnits(e.EventType, e.Properties["value"])
		if !ok {
			return "", "", true
		}
		return store.UsageKindSandboxComputeSeconds, units, false
	case store.UsageKindObjectStorageGBSeconds, store.UsageKindObjectStorageIngressBytes, store.UsageKindObjectStorageEgressBytes:
		// The object storage readings (ADR112 D8): recorded and never billed, with
		// no Stripe meter and no Price until the user sets one. Downloads are
		// billed as egress_bytes above. The default branch below would send each
		// reading to Stripe under its own name.
		return "", "", true
	case store.UsageKindSandboxSnapshotGBSeconds:
		// A suspended sandbox's retained image, re-based to GB-hours like storage.
		// An unpriced sheet has no meter, so nothing is owed.
		if _, ok := billableMeterNames[pricing.SandboxSnapshotMeter]; !ok {
			return "", "", true
		}
		return pricing.SandboxSnapshotMeter, scaleDown(e.Properties["value"], secondsPerHour), false
	case store.UsageKindCustomDomainSeconds:
		// The custom domains above the plan's included count, re-based to
		// domain-hours like disk_gb_hours (docs/ADR030 §16). Held until the
		// live Price exists (BEX_STRIPE_CUSTOM_DOMAIN_METER); an unpriced
		// sheet has no meter, so nothing is owed.
		if _, ok := billableMeterNames[pricing.CustomDomainMeter]; !ok {
			return "", "", true
		}
		return pricing.CustomDomainMeter, scaleDown(e.Properties["value"], secondsPerHour), false
	case store.UsageKindAgentModelInputTokens, store.UsageKindAgentModelOutputTokens,
		store.UsageKindAgentModelCacheReadTokens, store.UsageKindAgentModelCacheWriteTokens:
		// Platform-route tokens are the per-model usage breakdown only
		// (ADR091 D3): accounted locally at zero, never a Stripe meter.
		return "", "", true
	case store.UsageKindCronMinimumMicroUSD:
		// Not a meter event: IngestBatch bills it as a "Cron job minimum"
		// invoice item (cron_minimum.go), and no meter's aggregation is awaited.
		return "", "", true
	case store.UsageKindAgentModelCostMicroUSD:
		// The customer price in micro-USD (cost × markup, ADR091 D1), on one
		// model-agnostic meter priced at $0.000001 per unit.
		return store.UsageKindAgentModelCostMicroUSD, e.Properties["value"], false
	default:
		return e.EventType, e.Properties["value"], false
	}
}

// scaleDown divides an integer-string quantity by divisor and renders it as a
// meter value of at most 15 significant digits and 12 decimals
// (pricing.StripeMeterDecimal). Rational arithmetic
// avoids float64 tails that Stripe permanently rejects.
func scaleDown(intStr string, divisor int64) string {
	n, ok := new(big.Int).SetString(intStr, 10)
	if !ok || divisor <= 0 {
		return "0"
	}
	return pricing.StripeMeterDecimal(new(big.Rat).SetFrac(n, big.NewInt(divisor)))
}

// permanentStripeError reports whether err is a non-retryable client error
// (a 4xx other than 429) — dead-letter it rather than retrying forever.
func permanentStripeError(err error) bool {
	var se *stripe.Error
	if !errors.As(err, &se) {
		return false // network/unknown → transient, retry
	}
	s := se.HTTPStatusCode
	return s >= 400 && s < 500 && s != http.StatusTooManyRequests
}

func (c *StripeClient) lookupCustomer(tenantID string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id, ok := c.customers[tenantID]
	return id, ok
}

func (c *StripeClient) storeCustomer(tenantID, customerID string) {
	c.mu.Lock()
	c.customers[tenantID] = customerID
	c.mu.Unlock()
}

// liveCustomer retrieves a Customer; gone reports one that is deleted or
// missing, which callers treat as already reclaimed.
func (c *StripeClient) liveCustomer(ctx context.Context, customerID string, expand ...string) (customer *stripe.Customer, gone bool, err error) {
	params := &stripe.CustomerParams{}
	params.Context = ctx
	for _, field := range expand {
		params.AddExpand(field)
	}
	customer, err = c.sc.Customers.Get(customerID, params)
	if resourceMissing(err) || (err == nil && customer.Deleted) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("stripe: retrieve Customer %s: %w", customerID, err)
	}
	return customer, false, nil
}

// deleteCustomer deletes a Customer; one already gone is not an error.
func (c *StripeClient) deleteCustomer(ctx context.Context, customerID string) error {
	params := &stripe.CustomerParams{}
	params.Context = ctx
	if _, err := c.sc.Customers.Del(customerID, params); err != nil && !resourceMissing(err) {
		return fmt.Errorf("stripe: delete Customer %s: %w", customerID, err)
	}
	return nil
}

func (c *StripeClient) forgetCustomer(tenantID string) {
	c.mu.Lock()
	delete(c.customers, tenantID)
	c.mu.Unlock()
}
