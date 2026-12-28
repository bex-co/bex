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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type billingTenant struct{ id string }

func (b billingTenant) Tenant(context.Context, core.Identity) (string, bool) { return b.id, true }
func (b billingTenant) IsMember(_ context.Context, _ core.Identity, id string) (bool, error) {
	return id == b.id, nil
}

type billingProviderFake struct {
	workspace string
	status    Readiness
	checkout  HostedSession
	portal    HostedSession
	overdue   *OverdueInvoice
	// overdueErr fails only the overdue-invoice lookup; overdueAsked counts it.
	overdueErr   error
	overdueAsked int
	err          error
}

func (f *billingProviderFake) Readiness(_ context.Context, workspaceID string) (Readiness, error) {
	f.workspace = workspaceID
	return f.status, f.err
}
func (f *billingProviderFake) CreateCheckoutSession(_ context.Context, workspaceID string, _ CheckoutRequest) (HostedSession, error) {
	f.workspace = workspaceID
	return f.checkout, f.err
}
func (f *billingProviderFake) CreatePortalSession(_ context.Context, workspaceID string, _ PortalRequest) (HostedSession, error) {
	f.workspace = workspaceID
	return f.portal, f.err
}
func (f *billingProviderFake) OverdueInvoice(context.Context, string) (*OverdueInvoice, error) {
	f.overdueAsked++
	return f.overdue, f.overdueErr
}

type billingDeny struct{}

func (billingDeny) Check(context.Context, string, string, string) (bool, error) { return false, nil }

// bexCLI is a client bex provisioned itself, which the platform registry of
// billingTestService lists.
const bexCLI = "bex-cli"

func billingTestService(provider HostedProvider) *Service {
	return &Service{
		Base:     &core.Base{Workspace: billingTenant{id: "tea-a"}, PlatformClients: coretest.PlatformClients{bexCLI: true}},
		Provider: provider,
	}
}

// billingIdentity is a person signed in to the dashboard.
func billingIdentity(ctx context.Context) context.Context {
	return core.WithIdentity(ctx, core.Identity{Subject: "user:admin", Method: core.MethodSession})
}

// readinessOnEverySurface reads the workspace's readiness through REST,
// GraphQL (selecting lifecycleFields on lifecycle) and MCP.
func readinessOnEverySurface(t *testing.T, svc *Service, lifecycleFields string) (rest, graph, agent Readiness) {
	t.Helper()
	ctx := billingIdentity(context.Background())

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodGet, "/v1/workspaces/tea-a/billing", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("REST status=%d body=%s", w.Code, w.Body.String())
	}
	if err := json.NewDecoder(w.Body).Decode(&rest); err != nil {
		t.Fatal(err)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{
		Schema: schema,
		RequestString: `{ workspaceBillingReadiness(workspaceId:"tea-a") {
			workspaceId mode customerReady subscriptionReady paymentMethodReady paymentMethodBrand paymentMethodLast4 paymentMethodRequired paymentMethodOnboardingRequired paymentMethodRemoved billingStatus
			tax { configured enabled reason productTaxCode taxBehavior registrationCount }
			lifecycle { ` + lifecycleFields + ` }
		} }`,
		Context: ctx,
	})
	if len(gql.Errors) != 0 {
		t.Fatalf("GraphQL errors: %v", gql.Errors)
	}
	gqlJSON, _ := json.Marshal(gql.Data.(map[string]any)["workspaceBillingReadiness"])
	if err := json.Unmarshal(gqlJSON, &graph); err != nil {
		t.Fatal(err)
	}

	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "billing-test", Version: "0"}, nil)
	svc.RegisterMCP(mcpServer)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	mcpCtx := core.WithWorkspace(ctx, "tea-a")
	if _, err := mcpServer.Connect(mcpCtx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "billing-client", Version: "0"}, nil).Connect(mcpCtx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	result, err := client.CallTool(mcpCtx, &mcp.CallToolParams{Name: "get_billing_readiness"})
	if err != nil || result.IsError {
		t.Fatalf("MCP result=%+v err=%v", result, err)
	}
	mcpJSON, _ := json.Marshal(result.StructuredContent)
	if err := json.Unmarshal(mcpJSON, &agent); err != nil {
		t.Fatal(err)
	}
	return rest, graph, agent
}

const allLifecycleFields = `status reason graceDeadline enforcementOwned recoveryPending allowedActions updatedAt overdueInvoice { id hostedInvoiceUrl }`

func TestBillingStatusRESTGraphQLMCPParity(t *testing.T) {
	want := Readiness{
		Mode:               "test",
		CustomerReady:      true,
		SubscriptionReady:  true,
		PaymentMethodReady: true,
		Tax: TaxReadiness{
			Configured: true, Enabled: true, ProductTaxCode: "txcd_confirmed", TaxBehavior: "exclusive", RegistrationCount: 1,
		},
	}
	provider := &billingProviderFake{status: want}
	rest, graph, agent := readinessOnEverySurface(t, billingTestService(provider), allLifecycleFields)
	if !reflect.DeepEqual(rest, graph) || !reflect.DeepEqual(rest, agent) {
		t.Fatalf("surface drift:\nREST  %+v\nGraph %+v\nMCP   %+v", rest, graph, agent)
	}
	if rest.WorkspaceID != "tea-a" || provider.workspace != "tea-a" {
		t.Fatalf("workspace scoping rest=%q provider=%q", rest.WorkspaceID, provider.workspace)
	}
	if rest.PaymentMethodRequired {
		t.Fatal("paymentMethodRequired must be false when the paid-intent gate is unwired")
	}
}

// lifecycleAt is a LifecycleReader whose workspace is in status.
type lifecycleAt string

func (l lifecycleAt) GetBillingLifecycle(_ context.Context, workspaceID string) (store.BillingLifecycle, error) {
	return store.BillingLifecycle{WorkspaceID: workspaceID, Status: string(l), Reason: "payment_failed"}, nil
}

// While dunning holds the workspace, the lifecycle read names the overdue
// invoice and its hosted page on REST, GraphQL and MCP alike (w6/m626).
func TestOverdueInvoiceReadsTheSameOnEverySurface(t *testing.T) {
	overdue := &OverdueInvoice{ID: "in_overdue", HostedInvoiceURL: "https://invoice.stripe.com/i/acct_1/test_x"}
	svc := billingTestService(&billingProviderFake{status: Readiness{Mode: "test"}, overdue: overdue})
	svc.State = lifecycleAt(store.BillingEnforced)
	rest, graph, agent := readinessOnEverySurface(t, svc, allLifecycleFields)
	for name, got := range map[string]Readiness{"REST": rest, "GraphQL": graph, "MCP": agent} {
		if got.Lifecycle.OverdueInvoice == nil || *got.Lifecycle.OverdueInvoice != *overdue {
			t.Fatalf("%s overdueInvoice = %+v, want %+v", name, got.Lifecycle.OverdueInvoice, overdue)
		}
	}
}

// Only a workspace in dunning costs the Stripe lookup, and a lookup that fails
// drops the link but not the read.
func TestOverdueInvoiceIsReadOnlyInDunning(t *testing.T) {
	overdue := &OverdueInvoice{ID: "in_overdue", HostedInvoiceURL: "https://invoice.stripe.test/in_overdue"}
	for _, tc := range []struct {
		status string
		asked  bool
	}{
		{store.BillingHealthy, false}, {store.BillingGrace, true}, {store.BillingEnforcing, true},
		{store.BillingEnforced, true}, {store.BillingRecovering, false}, {store.BillingExcluded, false},
	} {
		t.Run(tc.status, func(t *testing.T) {
			provider := &billingProviderFake{status: Readiness{Mode: "test"}, overdue: overdue}
			svc := billingTestService(provider)
			svc.State = lifecycleAt(tc.status)
			got, err := svc.Status(billingIdentity(context.Background()), "tea-a")
			if err != nil {
				t.Fatal(err)
			}
			if asked := provider.overdueAsked == 1; asked != tc.asked || (got.Lifecycle.OverdueInvoice != nil) != tc.asked {
				t.Fatalf("asked %d times, overdueInvoice %+v; want asked=%v", provider.overdueAsked, got.Lifecycle.OverdueInvoice, tc.asked)
			}
		})
	}
	provider := &billingProviderFake{status: Readiness{Mode: "test"}, overdueErr: errors.New("stripe down")}
	svc := billingTestService(provider)
	svc.State = lifecycleAt(store.BillingGrace)
	got, err := svc.Status(billingIdentity(context.Background()), "tea-a")
	if err != nil || got.Lifecycle.Status != store.BillingGrace || got.Lifecycle.OverdueInvoice != nil {
		t.Fatalf("failed lookup: %+v, %v; want the read without the link", got.Lifecycle, err)
	}
}

type readyPaymentGate struct{}

func (readyPaymentGate) RequirePaymentMethod(context.Context, string) error { return nil }

func TestBillingStatusReportsPaymentMethodRequiredWhenGateWired(t *testing.T) {
	svc := billingTestService(&billingProviderFake{status: Readiness{Mode: "test"}})
	svc.Payment = readyPaymentGate{}
	got, err := svc.Status(billingIdentity(context.Background()), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if !got.PaymentMethodRequired {
		t.Fatal("expected paymentMethodRequired when core.Payment is set")
	}
}

// Readiness tells a payment method that was removed from one never added, the
// same on every surface, and stops saying so once a card binds again (w10/080).
// The sign-up wall is only for a workspace that never added one, and nothing is
// said where paid intent passes: a comped workspace, or the gate off.
func TestReadinessTellsARemovedPaymentMethodFromOneNeverAdded(t *testing.T) {
	for _, tc := range []struct {
		name        string
		eligibility store.PaymentEligibility
		gateOff     bool
		removed     bool
		wall        bool
	}{
		{name: "never added", wall: true},
		{name: "removed", eligibility: store.PaymentEligibility{Bound: true, Removed: true}, removed: true},
		{name: "bound again", eligibility: store.PaymentEligibility{Bound: true}},
		{name: "removed but comped", eligibility: store.PaymentEligibility{Bound: true, Removed: true, Comped: true}},
		{name: "removed, gate off", eligibility: store.PaymentEligibility{Bound: true, Removed: true}, gateOff: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := billingTestService(&billingProviderFake{status: Readiness{Mode: "test"}})
			eligibility := &paymentEligibilityStoreFake{eligibility: tc.eligibility}
			svc.Eligibility, svc.PaymentAllPlans = eligibility, true
			if !tc.gateOff {
				svc.Payment = &PaymentGate{Store: eligibility}
			}
			rest, graph, agent := readinessOnEverySurface(t, svc, "status")
			for name, got := range map[string]Readiness{"REST": rest, "GraphQL": graph, "MCP": agent} {
				if got.PaymentMethodRemoved != tc.removed || got.PaymentMethodOnboardingRequired != tc.wall {
					t.Errorf("%s removed=%v wall=%v, want %v and %v", name, got.PaymentMethodRemoved, got.PaymentMethodOnboardingRequired, tc.removed, tc.wall)
				}
			}
		})
	}
}

// lifecycleHold is the dunning check over a workspace in a lifecycle status,
// holding billed changes in the statuses the store's check holds them in.
type lifecycleHold string

func (l lifecycleHold) CheckBillingMutationAllowed(context.Context, string) error {
	switch string(l) {
	case store.BillingEnforcing, store.BillingEnforced, store.BillingRecovering:
		return fmt.Errorf("%w: workspace billing state is %s", core.ErrBillingEnforced, string(l))
	}
	return nil
}

type failingHold struct{}

func (failingHold) CheckBillingMutationAllowed(context.Context, string) error {
	return errors.New("lifecycle read failed")
}

// billingStatus is what a paid plan change's own billing gate answers
// (core.RequirePlanBilling, which a database upgrade runs): ACTIVE exactly when
// that gate lets the upgrade through, the same on every surface, so a Plan page
// that asks for a card only while it is not ACTIVE never asks when bex-api
// would accept the upgrade, and asks whenever billing would refuse it
// (w37/068). A check that cannot be answered is UNKNOWN, never a refusal of
// the card.
func TestBillingStatusIsThePaidPlanGatesAnswer(t *testing.T) {
	bound := store.PaymentEligibility{Bound: true}
	for _, tc := range []struct {
		name        string
		eligibility store.PaymentEligibility
		gateOff     bool
		allPlans    bool
		hold        core.BillingMutationGate
		markerErr   error
		want        string
	}{
		{name: "never added", want: BillingStatusPaymentMethodRequired},
		{name: "never added, every plan gated", allPlans: true, want: BillingStatusPaymentMethodRequired},
		{name: "bound", eligibility: bound, want: BillingStatusActive},
		{name: "removed", eligibility: store.PaymentEligibility{Bound: true, Removed: true}, want: BillingStatusPaymentMethodRemoved},
		{name: "removal in progress", eligibility: store.PaymentEligibility{Bound: true, Removing: true}, want: BillingStatusPaymentMethodRequired},
		{name: "comped without a card", eligibility: store.PaymentEligibility{Comped: true}, want: BillingStatusActive},
		{name: "excluded without a card", eligibility: store.PaymentEligibility{Excluded: true}, want: BillingStatusActive},
		{name: "gate off", gateOff: true, want: BillingStatusActive},
		{name: "bound, in grace", eligibility: bound, hold: lifecycleHold(store.BillingGrace), want: BillingStatusActive},
		{name: "bound, enforcing", eligibility: bound, hold: lifecycleHold(store.BillingEnforcing), want: BillingStatusSuspended},
		{name: "bound, enforced", eligibility: bound, hold: lifecycleHold(store.BillingEnforced), want: BillingStatusSuspended},
		{name: "bound, recovering", eligibility: bound, hold: lifecycleHold(store.BillingRecovering), want: BillingStatusSuspended},
		{name: "removed and enforced", eligibility: store.PaymentEligibility{Bound: true, Removed: true}, hold: lifecycleHold(store.BillingEnforced), want: BillingStatusSuspended},
		{name: "gate off, enforced", gateOff: true, hold: lifecycleHold(store.BillingEnforced), want: BillingStatusSuspended},
		{name: "lifecycle unreadable", eligibility: bound, hold: failingHold{}, want: BillingStatusUnknown},
		{name: "marker unreadable", eligibility: bound, markerErr: errors.New("marker read failed"), want: BillingStatusUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := billingTestService(&billingProviderFake{status: Readiness{Mode: "test"}})
			eligibility := &paymentEligibilityStoreFake{eligibility: tc.eligibility, err: tc.markerErr}
			svc.Eligibility, svc.PaymentAllPlans, svc.Billing = eligibility, tc.allPlans, tc.hold
			if !tc.gateOff {
				svc.Payment = &PaymentGate{Store: eligibility}
			}
			ctx := billingIdentity(context.Background())
			if tc.want == BillingStatusUnknown {
				// Readiness's own marker read would fail Status instead.
				svc.Eligibility = nil
				got, err := svc.Status(ctx, "tea-a")
				if err != nil || got.BillingStatus != BillingStatusUnknown {
					t.Fatalf("billingStatus=%q err=%v, want UNKNOWN", got.BillingStatus, err)
				}
				return
			}
			rest, graph, agent := readinessOnEverySurface(t, svc, "status")
			for name, got := range map[string]Readiness{"REST": rest, "GraphQL": graph, "MCP": agent} {
				if got.BillingStatus != tc.want {
					t.Errorf("%s billingStatus=%q, want %q", name, got.BillingStatus, tc.want)
				}
			}
			upgrade := svc.RequirePlanBilling(ctx, "tea-a", "basic-256mb")
			if accepted := upgrade == nil; accepted != (tc.want == BillingStatusActive) {
				t.Fatalf("billingStatus=%q but a paid plan change's gate answers %v", tc.want, upgrade)
			}
		})
	}
}

type refusingPaymentGate struct{ calls int }

func (g *refusingPaymentGate) RequirePaymentMethod(context.Context, string) error {
	g.calls++
	return core.NewPaymentRequiredError()
}

type failingPaymentGate struct{}

func (failingPaymentGate) RequirePaymentMethod(context.Context, string) error {
	return errors.New("marker read failed")
}

// The sign-up wall's input mirrors the create gate exactly: it is true only in
// `all` mode AND only when the very gate a create consults refuses the
// workspace. Paid-intent-only mode never walls (the free tier is usable
// card-less), a bound/excluded/comped workspace never walls, and a marker read
// failure degrades the whole readiness read the way every other store failure
// in Status does — never a silent false that would let an unbound workspace
// through the wall.
func TestBillingStatusOnboardingRequiredMirrorsAllModeGate(t *testing.T) {
	cases := []struct {
		name     string
		gate     core.PaymentGate
		allPlans bool
		want     bool
		wantErr  bool
	}{
		{name: "gate unwired", gate: nil, allPlans: true, want: false},
		{name: "paid-intent-only mode never walls", gate: &refusingPaymentGate{}, allPlans: false, want: false},
		{name: "all mode, workspace refused", gate: &refusingPaymentGate{}, allPlans: true, want: true},
		{name: "all mode, workspace allowed", gate: readyPaymentGate{}, allPlans: true, want: false},
		{name: "all mode, marker read failed", gate: failingPaymentGate{}, allPlans: true, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := billingTestService(&billingProviderFake{status: Readiness{Mode: "test"}})
			svc.Payment = tc.gate
			svc.PaymentAllPlans = tc.allPlans
			got, err := svc.Status(billingIdentity(context.Background()), "tea-a")
			if tc.wantErr {
				if !errors.Is(err, core.ErrBillingUnavailable) {
					t.Fatalf("err=%v, want ErrBillingUnavailable", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.PaymentMethodOnboardingRequired != tc.want {
				t.Fatalf("paymentMethodOnboardingRequired=%v, want %v", got.PaymentMethodOnboardingRequired, tc.want)
			}
			if gate, ok := tc.gate.(*refusingPaymentGate); ok && tc.allPlans && gate.calls != 1 {
				t.Fatalf("gate consulted %d times, want exactly once", gate.calls)
			}
		})
	}
}

func TestBillingRESTCreatesOnlyHostedURLs(t *testing.T) {
	provider := &billingProviderFake{
		checkout: HostedSession{URL: "https://checkout.stripe.com/test", ExpiresAt: "2026-07-27T17:00:00Z"},
		portal:   HostedSession{URL: "https://billing.stripe.com/test"},
	}
	svc := billingTestService(provider)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	ctx := billingIdentity(context.Background())
	cases := []struct {
		path string
		body string
	}{
		{"/v1/workspaces/tea-a/billing/checkout-session", `{"successUrl":"https://dashboard.bex.co/usage","cancelUrl":"https://dashboard.bex.co/usage"}`},
		{"/v1/workspaces/tea-a/billing/portal-session", `{"returnUrl":"https://dashboard.bex.co/usage"}`},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)).WithContext(ctx)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), "https://") || strings.Contains(w.Body.String(), "_test_") {
			t.Errorf("POST %s status=%d body=%s", tc.path, w.Code, w.Body.String())
		}
	}
}

func TestBillingAdminAuthorizationAndDegradedProvider(t *testing.T) {
	provider := &billingProviderFake{}
	svc := billingTestService(provider)
	svc.Authz = billingDeny{}
	_, err := svc.Status(billingIdentity(context.Background()), "tea-a")
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied Status error=%v, want forbidden", err)
	}
	if provider.workspace != "" {
		t.Fatalf("provider called after denial for %q", provider.workspace)
	}

	svc = billingTestService(&billingProviderFake{err: errors.New("Stripe down")})
	_, err = svc.Status(billingIdentity(context.Background()), "tea-a")
	if !errors.Is(err, core.ErrBillingUnavailable) {
		t.Fatalf("provider failure error=%v, want billing unavailable", err)
	}
}

// billingRecordChecker is a core.Checker that records every relation asked for
// and answers from a fixed grant set — the seam for pinning WHICH relation each
// billing verb gates on. It also answers the uncached FreshChecker path from
// the same grant set (recording separately). Write relations now enter through
// the fresh path centrally; Checkout/Portal retain their sink-adjacent second
// check from round 8.
type billingRecordChecker struct {
	grant          map[string]bool
	relations      []string
	freshRelations []string
}

func (c *billingRecordChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	c.relations = append(c.relations, relation)
	return c.grant[relation], nil
}

func (c *billingRecordChecker) CheckFresh(_ context.Context, _, relation, _ string) (bool, error) {
	c.freshRelations = append(c.freshRelations, relation)
	return c.grant[relation], nil
}

// TestBillingVerbsGateOnCanManageBilling pins the w1/m60 flip: the hosted
// sessions (Checkout/Portal), which bind a payment method, authorize on exactly
// can_manage_billing — NOT the admin-only can_manage it replaced, and not the
// can_view_billing a Developer holds (Render: "Edit payment method" is Admin
// and Billing only). Reverting billing.authorize() to core.RelCanManage fails
// this (the "granted can_manage_billing" leg denies, and the "only can_manage"
// leg wrongly allows), so the dead-relation regression (w7/014) cannot
// silently return.
func TestBillingVerbsGateOnCanManageBilling(t *testing.T) {
	verbs := []struct {
		name string
		call func(*Service, context.Context) error
	}{
		{"Checkout", func(s *Service, ctx context.Context) error {
			_, err := s.Checkout(ctx, "tea-a", CheckoutRequest{})
			return err
		}},
		{"Portal", func(s *Service, ctx context.Context) error {
			_, err := s.Portal(ctx, "tea-a", PortalRequest{})
			return err
		}},
	}
	for _, v := range verbs {
		t.Run(v.name, func(t *testing.T) {
			// Granting ONLY can_manage_billing must allow, and it must be the sole
			// relation the verb checks (one or more fresh assertions are fine).
			rec := &billingRecordChecker{grant: map[string]bool{core.RelCanManageBilling: true}}
			svc := billingTestService(&billingProviderFake{})
			svc.Authz = rec
			if err := v.call(svc, billingIdentity(context.Background())); err != nil {
				t.Fatalf("%s with can_manage_billing granted: %v — want allowed", v.name, err)
			}
			if len(rec.relations) != 0 || len(rec.freshRelations) == 0 {
				t.Fatalf("%s cached=%v fresh=%v, want fresh %s checks only", v.name, rec.relations, rec.freshRelations, core.RelCanManageBilling)
			}
			for _, relation := range rec.freshRelations {
				if relation != core.RelCanManageBilling {
					t.Fatalf("%s checked relation %q, want only %s", v.name, relation, core.RelCanManageBilling)
				}
			}

			// Granting the admin-only can_manage, or a Developer's
			// can_view_billing, but NOT can_manage_billing must DENY — proving
			// the verb gates on neither (the w7/014 fix; w9/m620).
			for _, other := range []string{core.RelCanManage, core.RelCanViewBilling} {
				recOther := &billingRecordChecker{grant: map[string]bool{other: true}}
				svcOther := billingTestService(&billingProviderFake{})
				svcOther.Authz = recOther
				if err := v.call(svcOther, billingIdentity(context.Background())); !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("%s with only %s granted: %v — want ErrForbidden", v.name, other, err)
				}
			}
		})
	}
}

// TestBillingStatusGatesOnCanViewBilling pins w9/m620: reading billing
// readiness is Render's "View billing details" (Admin, Developer and Billing),
// so Status authorizes on exactly can_view_billing. A Developer's grant alone
// reads it; can_manage_billing alone (no such role exists, but a reverted gate
// would accept it) and the can_view every Contributor and Viewer holds are
// refused.
func TestBillingStatusGatesOnCanViewBilling(t *testing.T) {
	rec := &billingRecordChecker{grant: map[string]bool{core.RelCanViewBilling: true}}
	svc := billingTestService(&billingProviderFake{})
	svc.Authz = rec
	if _, err := svc.Status(billingIdentity(context.Background()), "tea-a"); err != nil {
		t.Fatalf("Status with can_view_billing granted: %v — want allowed", err)
	}
	for _, relation := range append(rec.relations, rec.freshRelations...) {
		if relation != core.RelCanViewBilling {
			t.Fatalf("Status checked relation %q, want only %s", relation, core.RelCanViewBilling)
		}
	}
	for _, other := range []string{core.RelCanView, core.RelCanManageBilling} {
		recOther := &billingRecordChecker{grant: map[string]bool{other: true}}
		svcOther := billingTestService(&billingProviderFake{})
		svcOther.Authz = recOther
		if _, err := svcOther.Status(billingIdentity(context.Background()), "tea-a"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("Status with only %s granted: %v — want ErrForbidden", other, err)
		}
	}
}
