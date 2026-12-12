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

package apps

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m967: Render's customDomainCountsByService and
// owner(ownerId).customDomainCreateEligibility, the reads behind its Custom
// Domains section's usage banner, per-service popover and refused Add button.

// CustomDomainCountsByService mirrors PGStore's: each service's counted
// domains (CountedCustomDomains' rule), the most first, then by id.
func (m *memoryDomainClaimStore) CustomDomainCountsByService(_ context.Context, workspaceID string) ([]store.ServiceCustomDomains, error) {
	counts := map[string]int{}
	for _, claim := range m.claims {
		if m.workspaces[claim.AppID] == workspaceID && claim.ClaimState == "verified" &&
			claim.RedirectForName == "" && claim.VerifiedAt != nil {
			counts[claim.AppID]++
		}
	}
	var out []store.ServiceCustomDomains
	for appID, n := range counts {
		out = append(out, store.ServiceCustomDomains{AppID: appID, Count: n})
	}
	slices.SortFunc(out, func(a, b store.ServiceCustomDomains) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.AppID, b.AppID))
	})
	return out, nil
}

func domainEligibilitySchema(t *testing.T, svc *Service) graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// gqlData runs doc and returns its data as JSON-shaped maps, failing on errors.
func gqlData(t *testing.T, schema graphql.Schema, doc string) map[string]any {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: doc})
	if len(res.Errors) > 0 {
		t.Fatalf("%s: %v", doc, res.Errors)
	}
	raw, err := json.Marshal(res.Data)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Each state's answer is what the add then does, on GraphQL and REST: the
// eligibility runs the add's own gates in the add's order.
func TestCustomDomainCreateEligibilityMatchesTheAdd(t *testing.T) {
	included, _ := core.IncludedCustomDomains(store.PlanHobby)
	type state struct {
		verified int
		meter    bool
		payment  core.PaymentGate
		enforced bool
	}
	for _, tc := range []struct {
		name    string
		state   state
		reason  string
		message string
		status  int // REST add
	}{
		{"meter on, at the allowance, no payment method", state{included, true, &rejectingPaymentGate{}, false},
			CustomDomainPaymentMethodRequired, core.PaymentRequiredMessage, http.StatusPaymentRequired},
		{"billing enforced", state{included - 1, false, &acceptingPaymentGate{}, true},
			CustomDomainBillingBlocked, core.BillingEnforcedMessage, http.StatusConflict},
		{"enforced and unpaid: enforcement answers first, as in the add", state{included, true, &rejectingPaymentGate{}, true},
			CustomDomainBillingBlocked, core.BillingEnforcedMessage, http.StatusConflict},
		{"meter on, at the allowance, payment method bound", state{included, true, &acceptingPaymentGate{}, false}, "", "", http.StatusCreated},
		{"meter on, within the allowance, no payment method", state{included - 1, true, &rejectingPaymentGate{}, false}, "", "", http.StatusCreated},
		{"meter held, at the allowance, no payment method", state{included, false, &rejectingPaymentGate{}, false}, "", "", http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, claims := paymentGatedDomainService(t, store.PlanHobby, tc.state.verified, tc.state.meter, tc.state.payment)
			if tc.state.enforced {
				svc.Billing = &enforcingBillingGate{enforced: "tea-a"}
			}
			schema := domainEligibilitySchema(t, svc)
			data := gqlData(t, schema, `{ owner(ownerId: "tea-a") { id customDomainCreateEligibility { allowed reason message } } }`)
			owner := data["owner"].(map[string]any)
			got := owner["customDomainCreateEligibility"].(map[string]any)
			allowed := tc.reason == ""
			if owner["id"] != "tea-a" || got["allowed"] != allowed {
				t.Fatalf("owner = %v, want tea-a allowed %v", owner, allowed)
			}
			if allowed {
				if got["reason"] != nil || got["message"] != nil {
					t.Fatalf("an allowed add carries reason %v message %v", got["reason"], got["message"])
				}
			} else if got["reason"] != tc.reason || got["message"] != tc.message {
				t.Fatalf("eligibility = %v, want %s %q", got, tc.reason, tc.message)
			}
			before := claimHosts(claims)

			// The add answers the same, with the message it quotes.
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
				RequestString: `mutation { addCustomDomain(id: "web", name: "next.example.com") { name } }`})
			if allowed != (len(res.Errors) == 0) {
				t.Fatalf("eligibility allowed %v, but addCustomDomain errors = %v", allowed, res.Errors)
			}
			if !allowed && res.Errors[0].Message != tc.message {
				t.Fatalf("addCustomDomain refusal %q, want the eligibility's %q", res.Errors[0].Message, tc.message)
			}
			if !allowed && !slices.Equal(claimHosts(claims), before) {
				t.Fatalf("refused add wrote claims %v", claimHosts(claims))
			}
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/web/custom-domains",
				strings.NewReader(`{"name":"rest.example.com"}`)))
			if rec.Code != tc.status {
				t.Fatalf("REST add = %d %s, want %d", rec.Code, rec.Body, tc.status)
			}
		})
	}
}

// owner.usage.customDomains is the count the meter bills against the plan's
// included domains, priced only while the meter is live.
func TestOwnerCustomDomainUsage(t *testing.T) {
	included, _ := core.IncludedCustomDomains(store.PlanHobby)
	const doc = `{ owner(ownerId: "tea-a") { usage { customDomains { used limit isUnlimited monthlyCostUsd } } } }`
	usage := func(t *testing.T, svc *Service) any {
		t.Helper()
		return gqlData(t, domainEligibilitySchema(t, svc), doc)["owner"].(map[string]any)["usage"].(map[string]any)["customDomains"]
	}
	for _, tc := range []struct {
		name  string
		plan  string
		meter bool
		want  map[string]any
	}{
		{"meter live: priced", store.PlanHobby, true,
			map[string]any{"used": float64(included + 1), "limit": float64(included), "isUnlimited": false, "monthlyCostUsd": "0.175"}},
		{"meter held: no price", store.PlanHobby, false,
			map[string]any{"used": float64(included + 1), "limit": float64(included), "isUnlimited": false, "monthlyCostUsd": nil}},
		{"Enterprise includes every domain: no price", store.PlanEnterprise, true,
			map[string]any{"used": float64(included + 1), "limit": float64(0), "isUnlimited": true, "monthlyCostUsd": nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A www/apex pair counts once, and a pending domain not at all.
			svc, claims := paymentGatedDomainService(t, tc.plan, included, tc.meter, &acceptingPaymentGate{})
			if _, err := svc.AddDomain(context.Background(), "web", "example.org"); err != nil {
				t.Fatal(err)
			}
			for _, host := range []string{"example.org", "www.example.org"} {
				if _, err := svc.VerifyDomain(context.Background(), "web", host); err != nil {
					t.Fatalf("VerifyDomain(%s): %v", host, err)
				}
			}
			svc.DomainTraffic = domainTrafficFunc(func(context.Context, string, string) bool { return false })
			if _, err := svc.AddDomain(context.Background(), "web", "pending.example.net"); err != nil {
				t.Fatal(err)
			}
			if claim, _ := claims.GetDomainClaim(context.Background(), "srv-1", "pending.example.net"); claim.ClaimState != "pending" {
				t.Fatalf("pending.example.net = %+v, want pending", claim)
			}
			got, _ := usage(t, svc).(map[string]any)
			for k, v := range tc.want {
				if got[k] != v {
					t.Fatalf("usage.customDomains = %v, want %v", got, tc.want)
				}
			}
		})
	}

	t.Run("no plan applies: null", func(t *testing.T) {
		svc, _ := paymentGatedDomainService(t, store.PlanHobby, 0, true, &acceptingPaymentGate{})
		svc.Plans = nil
		if got := usage(t, svc); got != nil {
			t.Fatalf("usage.customDomains without a plan = %v, want null", got)
		}
	})
}

// customDomainCountsByService names each service of the workspace with
// counted domains, the most first, summing to usage.customDomains.used.
func TestCustomDomainCountsByService(t *testing.T) {
	ctx := context.Background()
	claims := newMemoryDomainClaimStore()
	site := billedApp(claims, "site", "srv-2", "tea-a")
	site.Spec.Type = appv1alpha1.TypeStaticSite
	site.Spec.DisplayName = "Marketing site"
	svc, _ := newService(claims,
		billedApp(claims, "web", "srv-1", "tea-a"), site,
		billedApp(claims, "quiet", "srv-3", "tea-a"),
		billedApp(claims, "elsewhere", "srv-4", "tea-b"))
	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return store.PlanHobby, nil })
	add := func(app, host string, verify bool) {
		t.Helper()
		if _, err := svc.AddDomain(ctx, app, host); err != nil {
			t.Fatalf("AddDomain(%s, %s): %v", app, host, err)
		}
		if verify {
			if _, err := svc.VerifyDomain(ctx, app, host); err != nil {
				t.Fatalf("VerifyDomain(%s): %v", host, err)
			}
		}
	}
	add("web", "example.org", true) // and www.example.org, which bex adds and does not count
	add("web", "api.example.org", true)
	add("web", "app.example.org", true)
	add("site", "docs.example.org", true)
	add("site", "blog.example.org", true)
	add("elsewhere", "other.example.com", true)
	svc.DomainTraffic = domainTrafficFunc(func(context.Context, string, string) bool { return false })
	add("quiet", "pending.example.net", false)

	schema := domainEligibilitySchema(t, svc)
	data := gqlData(t, schema, `{
		all: customDomainCountsByService(ownerId: "tea-a") { count service { id name userFacingTypeSlug } }
		top: customDomainCountsByService(ownerId: "tea-a", limit: 1) { count service { id } }
		owner(ownerId: "tea-a") { usage { customDomains { used } } }
	}`)
	raw, _ := json.Marshal(data["all"])
	const want = `[{"count":3,"service":{"id":"srv-1","name":"web","userFacingTypeSlug":"web"}},` +
		`{"count":2,"service":{"id":"srv-2","name":"Marketing site","userFacingTypeSlug":"static"}}]`
	if string(raw) != want {
		t.Fatalf("customDomainCountsByService = %s, want %s", raw, want)
	}
	if top, _ := json.Marshal(data["top"]); string(top) != `[{"count":3,"service":{"id":"srv-1"}}]` {
		t.Fatalf("limit 1 = %s, want web's row alone", top)
	}
	used := data["owner"].(map[string]any)["usage"].(map[string]any)["customDomains"].(map[string]any)["used"]
	if used != float64(5) {
		t.Fatalf("usage.customDomains.used = %v, want the rows' sum 5", used)
	}

	for _, doc := range []string{
		`{ customDomainCountsByService(ownerId: "tea-a", limit: 0) { count } }`,
		`{ customDomainCountsByService(ownerId: "tea-a", limit: 101) { count } }`,
	} {
		if res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: doc}); len(res.Errors) == 0 {
			t.Fatalf("%s answered %v, want a limit refusal", doc, res.Data)
		}
	}
	if empty := gqlData(t, schema, `{ customDomainCountsByService(ownerId: "tea-c") { count } }`); len(empty["customDomainCountsByService"].([]any)) != 0 {
		t.Fatalf("a workspace without domains = %v, want []", empty)
	}
}

// A caller who may not add a custom domain is told INSUFFICIENT_PERMISSION, as
// a refusal and before the billing gates, exactly where the add answers 403:
// a Viewer, and a key without services.manage.
func TestCustomDomainCreateEligibilityRefusesACallerWhoMayNotAdd(t *testing.T) {
	const doc = `{ owner(ownerId: "tea-a") { customDomainCreateEligibility { allowed reason message } } }`
	for _, tc := range []struct {
		name  string
		allow map[string]bool
		want  string
	}{
		{"viewer", map[string]bool{core.RelCanView: true}, CustomDomainInsufficientPermission},
		{"developer", map[string]bool{core.RelCanView: true, core.RelCanCreate: true}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Unpaid and enforced: permission still answers first.
			svc, _ := paymentGatedDomainService(t, store.PlanHobby, 2, true, &rejectingPaymentGate{})
			svc.Billing = &enforcingBillingGate{enforced: "tea-a"}
			svc.Base.Authz = &relationChecker{allow: tc.allow}
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u-1", Method: "session"})
			res := graphql.Do(graphql.Params{Schema: domainEligibilitySchema(t, svc), Context: ctx, RequestString: doc})
			if len(res.Errors) > 0 {
				t.Fatal(res.Errors)
			}
			got := res.Data.(map[string]any)["owner"].(map[string]any)["customDomainCreateEligibility"].(map[string]any)
			if tc.want == "" {
				if got["reason"] != CustomDomainBillingBlocked {
					t.Fatalf("a developer reads %v, want the billing gate", got)
				}
				return
			}
			if got["allowed"] != false || got["reason"] != tc.want ||
				got["message"] != "You don't have permission to add custom domains to this workspace." {
				t.Fatalf("eligibility = %v, want %s", got, tc.want)
			}
			add := graphql.Do(graphql.Params{Schema: domainEligibilitySchema(t, svc), Context: ctx,
				RequestString: `mutation { addCustomDomain(id: "web", name: "next.example.com") { name } }`})
			if len(add.Errors) == 0 {
				t.Fatal("the add succeeded for a caller the eligibility refused")
			}
		})
	}
}
