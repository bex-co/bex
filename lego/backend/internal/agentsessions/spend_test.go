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

package agentsessions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// fakeSpend is the SpendStore over the fake environments and sessions.
type fakeSpend struct {
	*fakeEnvironments
	plan        string
	trust       store.BillingTrust
	used        int64
	credit      int64
	balanceDue  bool
	chargeable  bool
	modelKeySet bool
}

func (f *fakeSpend) AgentSpendInputs(_ context.Context, ws string, _ time.Time) (store.AgentSpendInputs, error) {
	// Like production's one-round-trip read (ae.model_key_set_at IS NOT
	// NULL), the flag follows the row: a key the test wrote through
	// UpdateEnvironment already counts.
	return store.AgentSpendInputs{Plan: f.plan, Trust: f.trust, OverrideMicroUSD: f.rows[ws].SpendCapOverrideMicroUSD, MonthToDateMicroUSD: f.used, WindowSpendMicroUSD: f.used, CreditMicroUSD: f.credit, BalanceDue: f.balanceDue, Chargeable: f.chargeable, ModelKeySet: f.modelKeySet || f.rows[ws].ModelKeySet()}, nil
}

func spendEnvironmentService(plan string, trust store.BillingTrust) (*Service, *fakeSpend) {
	envs := newFakeEnvironments()
	svc := environmentService("tea-a", envs)
	spend := &fakeSpend{fakeEnvironments: envs, plan: plan, trust: trust}
	svc.Spend = spend
	// The fixture simulates a deployment whose threshold charger is wired
	// (the agent-model meter released); a cell flips it off for the held
	// meter, where the mint makes no charge either.
	svc.SpendCharging = true
	return svc, spend
}

var paidT1 = store.BillingTrust{LifetimePaidCents: 1000}

// ADR091 D5/D10.1/D10.2a: the environment view carries the spend controls; a
// T0 workspace is charged at $10 and stops there while that charge is unpaid,
// even on Pro, and a paid one gets its plan cap.
func TestEnvironmentReportsSpendControls(t *testing.T) {
	svc, spend := spendEnvironmentService(store.PlanPro, store.BillingTrust{})
	spend.used, spend.chargeable = 1_234_567, true
	got, err := svc.Environment(caller("dev"), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if *got.AgentModelMonthlySpendCapUSD != 10 || *got.AgentModelPlanSpendCapUSD != 200 || *got.TrustTier != "T0" ||
		*got.NextChargeThresholdUSD != 10 || *got.AgentModelSpendMonthToDateUSD != 1.234567 ||
		*got.AgentModelMaxSpendCapUSD != 2000 || got.AgentModelSpendCapOverrideUSD != nil ||
		!*got.AgentModelChargesAtThreshold || !*got.AgentModelSpendCapTierLimited || *got.TrustTierLocked || *got.BillingBalanceDue {
		t.Fatalf("T0 Pro view = %+v", got)
	}
	spend.trust = store.BillingTrust{LifetimePaidCents: 200000, PaidCycleInvoices: 6}
	got, _ = svc.Environment(caller("dev"), "tea-a")
	if *got.AgentModelMonthlySpendCapUSD != 200 || *got.TrustTier != "T4" || got.NextChargeThresholdUSD != nil ||
		*got.AgentModelSpendCapTierLimited {
		t.Fatalf("T4 Pro view = %+v", got)
	}
	// A failed payment: the tier is locked at T0 and model spend is refused
	// until the invoice is paid (ADR091 D10.1, D10.3). No mid-cycle charge
	// will ever be made, so no threshold is projected.
	spend.trust = store.BillingTrust{LifetimePaidCents: 200000, PaidCycleInvoices: 6, LockedUntil: store.LockedIndefinitely}
	spend.balanceDue = true
	got, _ = svc.Environment(caller("dev"), "tea-a")
	if *got.TrustTier != "T0" || !*got.TrustTierLocked || !*got.BillingBalanceDue || got.NextChargeThresholdUSD != nil {
		t.Fatalf("locked view = %+v", got)
	}
}

// The next charge threshold is projected exactly where the mint would charge
// the card mid-cycle (ADR091 D10.2a): a payment hold, an unpaid invoice, the
// workspace's own key, or an unchargeable workspace never sees a charge, so
// the view carries no threshold for the settings copy to promise.
func TestEnvironmentOmitsTheChargeThresholdWhereBexCannotCharge(t *testing.T) {
	svc, spend := spendEnvironmentService(store.PlanPro, store.BillingTrust{})
	newT0 := store.BillingTrust{}
	locked := store.BillingTrust{LifetimePaidCents: 200000, PaidCycleInvoices: 6, LockedUntil: store.LockedIndefinitely}
	for _, tc := range []struct {
		name        string
		trust       store.BillingTrust
		chargeable  bool
		balanceDue  bool
		modelKeySet bool
		want        *float64
	}{
		{"chargeable T0", newT0, true, false, false, ptr(10.0)},
		{"unchargeable T0", newT0, false, false, false, nil},
		{"locked T0", locked, true, false, false, nil},
		{"balance due T0", newT0, true, true, false, nil},
		{"own model key T0", newT0, true, false, true, nil},
	} {
		spend.trust, spend.chargeable, spend.balanceDue, spend.modelKeySet = tc.trust, tc.chargeable, tc.balanceDue, tc.modelKeySet
		got, err := svc.Environment(caller("dev"), "tea-a")
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if (got.NextChargeThresholdUSD == nil) != (tc.want == nil) ||
			(tc.want != nil && *got.NextChargeThresholdUSD != *tc.want) {
			t.Errorf("%s: nextChargeThresholdUsd = %v, want %v", tc.name, got.NextChargeThresholdUSD, tc.want)
		}
		if got.AgentModelChargesAtThreshold == nil || *got.AgentModelChargesAtThreshold != (tc.want != nil) {
			t.Errorf("%s: agentModelChargesAtThreshold = %v, want %t", tc.name, got.AgentModelChargesAtThreshold, tc.want != nil)
		}
	}

	// A held agent-model meter wires no charger: never charged there either,
	// and at the T0 ceiling the view says reached, as the mint refuses —
	// it must not promise the $10 charge point.
	svc.SpendCharging = false
	spend.trust, spend.chargeable, spend.balanceDue, spend.modelKeySet = newT0, true, false, false
	spend.used = 10_000_000
	got, err := svc.Environment(caller("dev"), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if got.NextChargeThresholdUSD != nil || got.AgentModelChargesAtThreshold == nil || *got.AgentModelChargesAtThreshold {
		t.Errorf("held meter: threshold=%v chargesAtThreshold=%v, want no charge promised", got.NextChargeThresholdUSD, got.AgentModelChargesAtThreshold)
	}
	if got.AgentModelSpendCapReached == nil || !*got.AgentModelSpendCapReached {
		t.Errorf("held meter at the ceiling: spendCapReached = %v, want true: the mint refuses there", got.AgentModelSpendCapReached)
	}
}

// A model-key change flips the mid-cycle charge verdict, so the mutation's
// own view must carry the new one: the spend position is read before the key
// write, and the settings copy must neither promise a charge the mint will
// never make nor hide one it will. The mutation response agrees with a fresh
// read in both directions.
func TestUpdateEnvironmentKeyChangeReturnsTheNewChargeVerdict(t *testing.T) {
	svc, spend := spendEnvironmentService(store.PlanPro, store.BillingTrust{})
	svc.ModelKeys = &fakeModelKeys{}
	spend.chargeable = true
	// A chargeable T0 workspace promises the $10 mid-cycle charge.
	before, err := svc.Environment(caller("admin"), "tea-a")
	if err != nil || before.AgentModelChargesAtThreshold == nil || !*before.AgentModelChargesAtThreshold ||
		before.NextChargeThresholdUSD == nil || *before.NextChargeThresholdUSD != 10 {
		t.Fatalf("before = %+v err=%v, want the $10 charge promised", before, err)
	}
	// Setting the workspace's own key takes it off the platform route: the
	// mutation response already carries the no-charge verdict.
	set, err := svc.UpdateEnvironment(caller("admin"), "tea-a", EnvironmentInput{ModelAPIKey: ptr("sk-ant-own")})
	if err != nil {
		t.Fatal(err)
	}
	if !set.ModelKeySet {
		t.Fatalf("after set = %+v, want the row's own key", set)
	}
	if set.AgentModelChargesAtThreshold == nil || *set.AgentModelChargesAtThreshold || set.NextChargeThresholdUSD != nil {
		t.Fatalf("mutation response after set = charges %v threshold %v, want false and nil",
			set.AgentModelChargesAtThreshold, set.NextChargeThresholdUSD)
	}
	if read, err := svc.Environment(caller("admin"), "tea-a"); err != nil ||
		read.AgentModelChargesAtThreshold == nil || *read.AgentModelChargesAtThreshold || read.NextChargeThresholdUSD != nil {
		t.Fatalf("fresh read after set = %+v err=%v, want false and nil", read, err)
	}
	// Clearing the key restores the promise in the mutation response too:
	// the next platform-model request past the threshold charges the card.
	// Cleared over REST PATCH, so the wire response carries the verdict.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/agent-environment?ownerId=tea-a",
		strings.NewReader(`{"clearModelApiKey":true}`)).WithContext(caller("admin")))
	var cleared Environment
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &cleared) != nil {
		t.Fatalf("REST clear = %d %s", rec.Code, rec.Body.String())
	}
	if cleared.ModelKeySet {
		t.Fatalf("after clear = %+v, want no own key", cleared)
	}
	if cleared.AgentModelChargesAtThreshold == nil || !*cleared.AgentModelChargesAtThreshold ||
		cleared.NextChargeThresholdUSD == nil || *cleared.NextChargeThresholdUSD != 10 {
		t.Fatalf("mutation response after clear = charges %v threshold %v, want true and $10",
			cleared.AgentModelChargesAtThreshold, cleared.NextChargeThresholdUSD)
	}
	if read, err := svc.Environment(caller("admin"), "tea-a"); err != nil ||
		read.AgentModelChargesAtThreshold == nil || !*read.AgentModelChargesAtThreshold ||
		read.NextChargeThresholdUSD == nil || *read.NextChargeThresholdUSD != 10 {
		t.Fatalf("fresh read after clear = %+v err=%v, want true and $10", read, err)
	}
}

// agentModelSpendCapReached is the mint's verdict (ADR091 D10.2a): a T0
// workspace at its $10 threshold that bex can charge is not reached (its
// next request charges the card), one bex cannot charge is, and so is a
// workspace at its own cap.
func TestEnvironmentReportsTheMintsCapVerdict(t *testing.T) {
	svc, spend := spendEnvironmentService(store.PlanPro, store.BillingTrust{})
	for _, tc := range []struct {
		name       string
		trust      store.BillingTrust
		used       int64
		chargeable bool
		want       bool
	}{
		{"under the threshold", store.BillingTrust{}, 9_000_000, true, false},
		{"T0 at $10, chargeable", store.BillingTrust{}, 10_000_000, true, false},
		{"T0 at $10, not chargeable", store.BillingTrust{}, 10_000_000, false, true},
		{"T1 at the Pro cap", paidT1, 200_000_000, true, true},
	} {
		spend.trust, spend.used, spend.chargeable = tc.trust, tc.used, tc.chargeable
		got, err := svc.Environment(caller("dev"), "tea-a")
		if err != nil || got.AgentModelSpendCapReached == nil || *got.AgentModelSpendCapReached != tc.want {
			t.Errorf("%s: reached = %v (%v), want %t", tc.name, got.AgentModelSpendCapReached, err, tc.want)
		}
		if got.AgentModelChargesAtThreshold == nil || *got.AgentModelChargesAtThreshold != tc.chargeable {
			t.Errorf("%s: charges at threshold = %v, want %t", tc.name, got.AgentModelChargesAtThreshold, tc.chargeable)
		}
	}

	// REST, MCP and GraphQL carry both verdicts: a chargeable T0 workspace
	// at $10 is not refused, and reaching its threshold charges the card.
	spend.trust, spend.used, spend.chargeable = store.BillingTrust{}, 10_000_000, true
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/agent-environment?ownerId=tea-a", nil).WithContext(caller("dev")))
	var view map[string]any
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &view) != nil ||
		view["agentModelSpendCapReached"] != false || view["agentModelChargesAtThreshold"] != true {
		t.Fatalf("REST = %d %s", rec.Code, rec.Body.String())
	}
	res, err := newMCPClient(t, caller("dev"), svc).CallTool(caller("dev"), &mcp.CallToolParams{Name: "get_agent_environment", Arguments: map[string]any{"ownerId": "tea-a"}})
	if err != nil || res.IsError {
		t.Fatalf("MCP = %+v, %v", res, err)
	}
	out, _ := res.StructuredContent.(map[string]any)
	if out["agentModelSpendCapReached"] != false || out["agentModelChargesAtThreshold"] != true {
		t.Fatalf("MCP = %+v", out)
	}
	r := graphql.Do(graphql.Params{Schema: environmentSchema(t, svc), Context: caller("dev"),
		RequestString: `{ agentEnvironment(ownerId: "tea-a") { agentModelSpendCapReached agentModelChargesAtThreshold } }`})
	data, _ := r.Data.(map[string]any)
	if env, _ := data["agentEnvironment"].(map[string]any); len(r.Errors) != 0 || env["agentModelSpendCapReached"] != false || env["agentModelChargesAtThreshold"] != true {
		t.Fatalf("GraphQL = %#v %#v", r.Data, r.Errors)
	}
}

// w6/m400: the environment reports the billing credit the mint takes off the
// window's spend and the spend a charge would collect now, on REST, MCP and
// GraphQL alike, so no surface re-derives them.
func TestEnvironmentReportsTheCreditAndUnbilledSpend(t *testing.T) {
	svc, spend := spendEnvironmentService(store.PlanPro, store.BillingTrust{})
	spend.used, spend.credit, spend.chargeable = 12_000_000, 5_000_000, true
	got, err := svc.Environment(caller("dev"), "tea-a")
	if err != nil || got.AgentModelCreditUSD == nil || *got.AgentModelCreditUSD != 5 || got.AgentModelUnbilledUSD == nil || *got.AgentModelUnbilledUSD != 7 {
		t.Fatalf("environment = credit %v unbilled %v (%v), want $5 and $7", got.AgentModelCreditUSD, got.AgentModelUnbilledUSD, err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/agent-environment?ownerId=tea-a", nil).WithContext(caller("dev")))
	var view map[string]any
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &view) != nil || view["agentModelCreditUsd"] != 5.0 || view["agentModelUnbilledUsd"] != 7.0 {
		t.Fatalf("REST = %d %s", rec.Code, rec.Body.String())
	}
	res, err := newMCPClient(t, caller("dev"), svc).CallTool(caller("dev"), &mcp.CallToolParams{Name: "get_agent_environment", Arguments: map[string]any{"ownerId": "tea-a"}})
	if err != nil || res.IsError {
		t.Fatalf("MCP = %+v, %v", res, err)
	}
	if out, _ := res.StructuredContent.(map[string]any); out["agentModelCreditUsd"] != 5.0 || out["agentModelUnbilledUsd"] != 7.0 {
		t.Fatalf("MCP = %+v", out)
	}
	r := graphql.Do(graphql.Params{Schema: environmentSchema(t, svc), Context: caller("dev"),
		RequestString: `{ agentEnvironment(ownerId: "tea-a") { agentModelCreditUsd agentModelUnbilledUsd } }`})
	data, _ := r.Data.(map[string]any)
	if env, _ := data["agentEnvironment"].(map[string]any); len(r.Errors) != 0 || env["agentModelCreditUsd"] != 5.0 || env["agentModelUnbilledUsd"] != 7.0 {
		t.Fatalf("GraphQL = %#v %#v", r.Data, r.Errors)
	}
}

// connectedAs is a person's OAuth token from clientID with bex.read and
// bex.write: an app the person connected, unless the platform registry lists
// clientID (bex's own CLI).
func connectedAs(subject, clientID string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: subject, Method: core.MethodOAuth2, Human: true, ClientID: clientID,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	})
}

// w9/144: the spend figures, the caps and the trust tier are billing details.
// As Render's "View billing details" is Admin, Developer and Billing (w9/m620)
// and Devin's organization consumption is its org admins', a Contributor and
// a Viewer read the agent environment without them on every surface, and so
// does an app an Admin connected over OAuth, which reads no usage either
// (ADR012 § Billing details). Every member keeps the two verdicts that refuse
// a new session's platform-model requests, so the composer can stop them
// before they start one.
func TestEnvironmentSpendFiguresAreBillingDetails(t *testing.T) {
	svc, spend := spendEnvironmentService(store.PlanPro, paidT1)
	svc.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	if _, err := svc.UpdateEnvironment(caller("admin"), "tea-a", EnvironmentInput{AgentModelMonthlySpendCapUSD: ptr(300.0)}); err != nil {
		t.Fatal(err)
	}
	// At the workspace's own $300 cap, with a failed invoice unpaid: both
	// verdicts hold.
	spend.used, spend.credit, spend.balanceDue = 300_000_000, 5_000_000, true
	figures := []string{
		"agentModelMonthlySpendCapUsd", "agentModelPlanSpendCapUsd", "agentModelSpendCapOverrideUsd",
		"agentModelMaxSpendCapUsd", "agentModelSpendMonthToDateUsd", "trustTier",
		"agentModelCreditUsd", "agentModelUnbilledUsd", "trustTierLocked", "agentModelSpendCapTierLimited",
		"agentModelChargesAtThreshold",
	}
	verdicts := []string{"agentModelSpendCapReached", "billingBalanceDue"}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := environmentSchema(t, svc)
	// The threshold stays queried so every surface pins its absence below.
	query := `{ agentEnvironment(ownerId: "tea-a") { ` + strings.Join(append(append(slices.Clone(figures), "nextChargeThresholdUsd"), verdicts...), " ") + ` } }`
	asMap := func(v any) map[string]any {
		raw, _ := json.Marshal(v)
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		return out
	}
	readers := map[string]struct {
		ctx   context.Context
		views bool
	}{
		"admin": {caller("admin"), true}, "dev": {caller("dev"), true}, "billing": {caller("billing"), true},
		"contrib": {caller("contrib"), false}, "viewer": {caller("viewer"), false},
		"the bex CLI of an admin":   {connectedAs("admin", "bex-cli"), true},
		"an app an admin connected": {connectedAs("admin", "claude"), false},
	}
	for subject, reader := range readers {
		ctx, views := reader.ctx, reader.views
		got, err := svc.Environment(ctx, "tea-a")
		if err != nil {
			t.Fatalf("%s's environment: %v", subject, err)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/agent-environment?ownerId=tea-a", nil).WithContext(ctx))
		var rest map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &rest) != nil {
			t.Fatalf("%s's REST = %d %s", subject, rec.Code, rec.Body.String())
		}
		res, err := newMCPClient(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{Name: "get_agent_environment", Arguments: map[string]any{"ownerId": "tea-a"}})
		if err != nil || res.IsError {
			t.Fatalf("%s's MCP = %+v, %v", subject, res, err)
		}
		r := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		data, _ := r.Data.(map[string]any)
		gql, _ := data["agentEnvironment"].(map[string]any)
		if len(r.Errors) != 0 {
			t.Fatalf("%s's GraphQL = %#v", subject, r.Errors)
		}
		for surface, out := range map[string]map[string]any{"service": asMap(got), "REST": rest, "MCP": asMap(res.StructuredContent), "GraphQL": gql} {
			for _, field := range figures {
				if (out[field] != nil) != views {
					t.Errorf("%s's %s %s = %v, want present %t", subject, surface, field, out[field], views)
				}
			}
			for _, field := range verdicts {
				if out[field] != true {
					t.Errorf("%s's %s %s = %v, want true", subject, surface, field, out[field])
				}
			}
			// The failed invoice means no mid-cycle charge will ever be made,
			// so no surface projects a threshold to promise one.
			if out["nextChargeThresholdUsd"] != nil {
				t.Errorf("%s's %s nextChargeThresholdUsd = %v, want nil (balance due)", subject, surface, out["nextChargeThresholdUsd"])
			}
		}
	}
}

// An app an Admin connected over OAuth sets, clears and resets no spend cap,
// which it does not read either, on any surface: the update answers the class
// gates' 403 that names the dashboard and saves nothing, as setPipelineSpendLimit
// does. Every other field of the update stays the app's, and the Admin's own
// session and bex CLI keep the cap.
func TestAConnectedAppSetsNoSpendCap(t *testing.T) {
	svc, _ := spendEnvironmentService(store.PlanPro, paidT1)
	svc.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	app := connectedAs("admin", "claude")
	if _, err := svc.UpdateEnvironment(caller("admin"), "tea-a", EnvironmentInput{AgentModelMonthlySpendCapUSD: ptr(300.0)}); err != nil {
		t.Fatal(err)
	}
	overrideIs := func(want float64) {
		t.Helper()
		got, err := svc.Environment(caller("admin"), "tea-a")
		if err != nil || got.AgentModelSpendCapOverrideUSD == nil || *got.AgentModelSpendCapOverrideUSD != want {
			t.Fatalf("override = %+v err=%v, want %v", got.AgentModelSpendCapOverrideUSD, err, want)
		}
	}
	refused := func(surface string, err error) {
		t.Helper()
		if !errors.Is(err, core.ErrForbidden) || !strings.Contains(err.Error(), "apps connected with OAuth cannot do this") {
			t.Errorf("%s = %v, want the connected-app 403", surface, err)
		}
		overrideIs(300)
	}
	for name, input := range map[string]EnvironmentInput{
		"set":                      {AgentModelMonthlySpendCapUSD: ptr(1000.0)},
		"clear":                    {AgentModelMonthlySpendCapSet: true},
		"reset":                    {ResetAgentModelMonthlySpendCap: true},
		"set beside another field": {AgentModelMonthlySpendCapUSD: ptr(1000.0), NetworkTier: ptr(NetworkTierCustom)},
	} {
		_, err := svc.UpdateEnvironment(app, "tea-a", input)
		refused("service "+name, err)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, body := range []string{`{"agentModelMonthlySpendCapUsd":1000}`, `{"agentModelMonthlySpendCapUsd":null}`, `{"resetAgentModelMonthlySpendCap":true}`} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/agent-environment?ownerId=tea-a", strings.NewReader(body)).WithContext(app))
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "apps connected with OAuth cannot do this") {
			t.Errorf("REST %s = %d %s, want the connected-app 403", body, rec.Code, rec.Body.String())
		}
		overrideIs(300)
	}
	r := graphql.Do(graphql.Params{Schema: environmentSchema(t, svc), Context: app,
		RequestString: `mutation { updateAgentEnvironment(ownerId: "tea-a", input: {agentModelMonthlySpendCapUsd: 1000}) { trustTier } }`})
	if len(r.Errors) != 1 || r.Errors[0].Extensions["code"] != "FORBIDDEN" {
		t.Errorf("GraphQL = %#v, want FORBIDDEN", r.Errors)
	}
	overrideIs(300)
	res, err := newMCPClient(t, app, svc).CallTool(app, &mcp.CallToolParams{Name: "update_agent_environment",
		Arguments: map[string]any{"ownerId": "tea-a", "agentModelMonthlySpendCapUsd": 1000}})
	if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "apps connected with OAuth cannot do this") {
		t.Errorf("MCP = %+v %v, want the connected-app 403", res, err)
	}
	overrideIs(300)

	// The rest of the update is the app's, and its answer carries no figure.
	got, err := svc.UpdateEnvironment(app, "tea-a", EnvironmentInput{NetworkTier: ptr(NetworkTierCustom)})
	if err != nil || got.NetworkTier != NetworkTierCustom || got.AgentModelSpendCapOverrideUSD != nil || got.AgentModelSpendCapReached == nil {
		t.Fatalf("the app's network-tier update = %+v err=%v", got, err)
	}
	overrideIs(300)
	for name, ctx := range map[string]context.Context{"session": caller("admin"), "bex CLI": connectedAs("admin", "bex-cli")} {
		if got, err := svc.UpdateEnvironment(ctx, "tea-a", EnvironmentInput{AgentModelMonthlySpendCapUSD: ptr(400.0)}); err != nil || *got.AgentModelSpendCapOverrideUSD != 400 {
			t.Errorf("the admin's %s sets the cap: %+v err=%v", name, got, err)
		}
	}
}

// Only an admin writes the cap; above 10× the plan default it is a typed 400
// on every surface; an explicit null clears it back to the plan default.
func TestSpendCapOverrideWrites(t *testing.T) {
	svc, spend := spendEnvironmentService(store.PlanHobby, paidT1)
	// A chargeable T1 workspace, so the mutation response carries its $25
	// mid-cycle threshold below.
	spend.chargeable = true
	for _, subject := range []string{"dev", "viewer", "stranger"} {
		if _, err := svc.UpdateEnvironment(caller(subject), "tea-a", EnvironmentInput{AgentModelMonthlySpendCapUSD: ptr(50.0)}); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s cap write = %v, want forbidden", subject, err)
		}
	}
	for _, bad := range []float64{0, -1, 200.01, 1e9} {
		if _, err := svc.UpdateEnvironment(caller("admin"), "tea-a", EnvironmentInput{AgentModelMonthlySpendCapUSD: ptr(bad)}); !errors.Is(err, core.ErrBadRequest) || !isCode(err, SpendCapInvalidCode) {
			t.Errorf("cap %v = %v, want %s", bad, err, SpendCapInvalidCode)
		}
	}
	got, err := svc.UpdateEnvironment(caller("admin"), "tea-a", EnvironmentInput{AgentModelMonthlySpendCapUSD: ptr(200.0)})
	if err != nil || *got.AgentModelMonthlySpendCapUSD != 200 || *got.AgentModelSpendCapOverrideUSD != 200 {
		t.Fatalf("10x cap = %+v err=%v", got, err)
	}
	// A partial update of another field keeps the override.
	if got, err = svc.UpdateEnvironment(caller("admin"), "tea-a", EnvironmentInput{NetworkTier: ptr(NetworkTierCustom)}); err != nil || *got.AgentModelMonthlySpendCapUSD != 200 {
		t.Fatalf("other-field update = %+v err=%v", got, err)
	}

	// REST: above 10× is the typed 400; null clears.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	patch := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/agent-environment?ownerId=tea-a", strings.NewReader(body)).WithContext(caller("admin")))
		return rec
	}
	if rec := patch(`{"agentModelMonthlySpendCapUsd":201}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), SpendCapInvalidCode) {
		t.Fatalf("REST over 10x = %d %s", rec.Code, rec.Body.String())
	}
	rec := patch(`{"agentModelMonthlySpendCapUsd":null}`)
	var view Environment
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &view) != nil || view.AgentModelSpendCapOverrideUSD != nil || *view.AgentModelMonthlySpendCapUSD != 20 {
		t.Fatalf("REST null = %d %s", rec.Code, rec.Body.String())
	}

	// MCP: set, then null clears; over 10× is the typed error.
	client := newMCPClient(t, caller("admin"), svc)
	call := func(args map[string]any) (*mcp.CallToolResult, Environment) {
		args["ownerId"] = "tea-a"
		res, err := client.CallTool(caller("admin"), &mcp.CallToolParams{Name: "update_agent_environment", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		var out Environment
		if !res.IsError {
			raw, _ := json.Marshal(res.StructuredContent)
			_ = json.Unmarshal(raw, &out)
		}
		return res, out
	}
	if res, _ := call(map[string]any{"agentModelMonthlySpendCapUsd": 500}); !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, SpendCapInvalidCode) {
		t.Fatalf("MCP over 10x = %+v", res)
	}
	if res, out := call(map[string]any{"agentModelMonthlySpendCapUsd": 15.5}); res.IsError || out.AgentModelSpendCapOverrideUSD == nil || *out.AgentModelSpendCapOverrideUSD != 15.5 {
		t.Fatalf("MCP set = %+v %+v", res, out)
	}
	if res, out := call(map[string]any{"agentModelMonthlySpendCapUsd": nil}); res.IsError || out.AgentModelSpendCapOverrideUSD != nil || *out.AgentModelMonthlySpendCapUSD != 20 {
		t.Fatalf("MCP null = %+v %+v", res, out)
	}
	call(map[string]any{"agentModelMonthlySpendCapUsd": 15.5})
	if res, out := call(map[string]any{"resetAgentModelMonthlySpendCap": true}); res.IsError || out.AgentModelSpendCapOverrideUSD != nil {
		t.Fatalf("MCP reset = %+v %+v", res, out)
	}

	// GraphQL: set, over 10× typed, null clears.
	schema := environmentSchema(t, svc)
	do := func(query string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, Context: caller("admin"), RequestString: query})
	}
	if r := do(`mutation { updateAgentEnvironment(ownerId: "tea-a", input: {agentModelMonthlySpendCapUsd: 999}) { trustTier } }`); len(r.Errors) != 1 || r.Errors[0].Extensions["code"] != SpendCapInvalidCode {
		t.Fatalf("GraphQL over 10x = %#v", r.Errors)
	}
	var data map[string]any
	r := do(`mutation { updateAgentEnvironment(ownerId: "tea-a", input: {agentModelMonthlySpendCapUsd: 12}) { agentModelMonthlySpendCapUsd agentModelSpendCapOverrideUsd trustTier nextChargeThresholdUsd } }`)

	data, _ = r.Data.(map[string]any)
	if env, _ := data["updateAgentEnvironment"].(map[string]any); len(r.Errors) != 0 || env["agentModelMonthlySpendCapUsd"] != 12.0 || env["trustTier"] != "T1" || env["nextChargeThresholdUsd"] != 25.0 {
		t.Fatalf("GraphQL set = %#v %#v", r.Data, r.Errors)
	}
	// graphql-go cannot carry an explicit null, so GraphQL resets with the flag.
	r = do(`mutation { updateAgentEnvironment(ownerId: "tea-a", input: {resetAgentModelMonthlySpendCap: true}) { agentModelMonthlySpendCapUsd agentModelSpendCapOverrideUsd } }`)
	data, _ = r.Data.(map[string]any)
	if env, _ := data["updateAgentEnvironment"].(map[string]any); len(r.Errors) != 0 || env["agentModelSpendCapOverrideUsd"] != nil || env["agentModelMonthlySpendCapUsd"] != 20.0 {
		t.Fatalf("GraphQL null = %#v %#v", r.Data, r.Errors)
	}
}

// ADR091 D10.1 acceptance: a T0 workspace on the platform route cannot start
// a third concurrent session (typed AGENT_SESSION_TRUST_LIMIT); at T1 it can.
// BYO-key profiles are not limited.
func TestTrustTierLimitsConcurrentPlatformSessions(t *testing.T) {
	enablePlatformRoute(t)
	svc, st, _ := sessionWithEnvironment(t, nil)
	spend := &fakeSpend{fakeEnvironments: newFakeEnvironments(), plan: store.PlanPro}
	svc.Spend = spend
	input := createInput()
	input.AgentConfig = AgentConfig{Agent: "claude", Task: "fix the tests"}
	for i := range 2 {
		if _, err := svc.Create(caller("alice"), input); err != nil {
			t.Fatalf("T0 session %d: %v", i+1, err)
		}
	}
	_, err := svc.Create(caller("alice"), input)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != TrustLimitCode || !errors.Is(err, core.ErrConflict) || coded.Params["limit"] != 2 {
		t.Fatalf("third T0 session = %v, want %s (409)", err, TrustLimitCode)
	}
	if !strings.Contains(err.Error(), "first successful payment") {
		t.Fatalf("new-workspace refusal = %q", err)
	}
	// A workspace held at T0 by a failed payment is told to settle it.
	spend.trust = store.BillingTrust{LifetimePaidCents: 200000, PaidCycleInvoices: 6, LockedUntil: store.LockedIndefinitely}
	if _, err := svc.Create(caller("alice"), input); !errors.As(err, &coded) || coded.Code != TrustLimitCode ||
		!strings.Contains(err.Error(), "settle the outstanding payment") || coded.Params["locked"] != true {
		t.Fatalf("locked refusal = %v", err)
	}
	// Resuming one of the two live sessions does not count it against itself.
	spend.trust = store.BillingTrust{}
	var live string
	for id, row := range st.rows {
		if slices.Contains(activePhases, row.Phase) {
			live = id
			break
		}
	}
	if _, err := svc.Resume(caller("alice"), live); err != nil {
		t.Fatalf("resuming a live session at the limit: %v", err)
	}
	byo := input
	byo.AgentConfig = AgentConfig{Agent: "codex", Task: "fix the tests"}
	if _, err := svc.Create(caller("alice"), byo); err != nil {
		t.Fatalf("a BYO-key session is not tier-limited: %v", err)
	}
	spend.trust = paidT1
	if _, err := svc.Create(caller("alice"), input); err != nil {
		t.Fatalf("third session at T1: %v", err)
	}
}

// The store's active-phase set (the partial index predicate and every
// session count) is this package's activePhases.
func TestStoreActivePhasesMatch(t *testing.T) {
	got, want := slices.Sorted(slices.Values(store.ActiveAgentSessionPhases)), slices.Sorted(slices.Values(activePhases))
	if !slices.Equal(got, want) {
		t.Fatalf("store.ActiveAgentSessionPhases = %v, want activePhases %v", got, want)
	}
}
