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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/m919: adding and verifying a custom domain pass the billing gates. A
// workspace under billing enforcement can neither add a domain nor make one
// live, by the verbs or by the background sweep, and while the custom-domain
// meter is live an add past the plan's included domains asks a workspace with
// no payment method for one (Render's create-custom-domain 402).

// billedApp is a store-managed web service in workspace, bound in claims.
func billedApp(claims *memoryDomainClaimStore, name, appID, workspace string) *appv1alpha1.App {
	app := managedApp(name, appID)
	app.Labels[core.LabelTenant] = workspace
	claims.workspaces[appID] = workspace
	return app
}

func wantCoded(t *testing.T, what string, err, sentinel error, code string) {
	t.Helper()
	var coded *core.CodedError
	if !errors.Is(err, sentinel) || !errors.As(err, &coded) || coded.Code != code {
		t.Fatalf("%s = %v, want %s", what, err, code)
	}
}

func claimHosts(claims *memoryDomainClaimStore) []string {
	return slices.Sorted(maps.Keys(claims.claims))
}

func TestCustomDomainAddAndVerifyRefusedUnderBillingEnforcement(t *testing.T) {
	ctx := context.Background()
	claims := newMemoryDomainClaimStore()
	svc, cl := newService(claims, billedApp(claims, "web", "srv-1", "tea-a"))
	sink := &captureAuditSink{}
	svc.Audit = sink
	svc.DomainTraffic = domainTrafficFunc(func(context.Context, string, string) bool { return false })
	if _, err := svc.AddDomain(ctx, "web", "pending.example.com"); err != nil {
		t.Fatalf("AddDomain before enforcement: %v", err)
	}

	gate := &enforcingBillingGate{enforced: "tea-a"}
	svc.Billing = gate
	// The record has landed, and the meter would ask for a card: enforcement
	// still answers first.
	svc.DomainTraffic = allowDomainTraffic{}
	svc.CustomDomainMeter = true
	svc.Payment = &rejectingPaymentGate{}
	for _, host := range []string{"new.example.com", "example.org", "pending.example.com"} {
		_, err := svc.AddDomain(ctx, "web", host)
		wantCoded(t, "AddDomain("+host+") under enforcement", err, core.ErrBillingEnforced, core.BillingErrorEnforced)
	}
	_, err := svc.VerifyDomain(ctx, "web", "pending.example.com")
	wantCoded(t, "VerifyDomain under enforcement", err, core.ErrBillingEnforced, core.BillingErrorEnforced)
	if !slices.Contains(gate.calls, "tea-a") {
		t.Fatalf("billing gate calls = %v, want the service's workspace", gate.calls)
	}

	if got := claimHosts(claims); !slices.Equal(got, []string{"pending.example.com"}) {
		t.Fatalf("claims after refused adds = %v, want only the earlier pending claim", got)
	}
	claim, err := claims.GetDomainClaim(ctx, "srv-1", "pending.example.com")
	if err != nil || claim.ClaimState != "pending" || claim.VerificationAttempts != 0 {
		t.Fatalf("pending claim after refused verify = %+v err=%v, want pending with no attempt", claim, err)
	}
	if hosts := getApp(t, cl, "web").Spec.Hosts; len(hosts) != 0 {
		t.Fatalf("serving hosts = %v, want none", hosts)
	}
	if n := sink.countVerb(core.AuditVerbAddDomain); n != 1 {
		t.Fatalf("custom_domain_added rows = %d, want only the add before enforcement", n)
	}
	if n := sink.countVerb(core.AuditVerbVerifyDomain); n != 0 {
		t.Fatalf("custom_domain_verified rows = %d, want 0", n)
	}

	// Deleting a domain removes a charge, so enforcement leaves it open.
	if err := svc.DeleteDomain(ctx, "web", "pending.example.com"); err != nil {
		t.Fatalf("DeleteDomain under enforcement: %v", err)
	}
	if got := claimHosts(claims); len(got) != 0 {
		t.Fatalf("claims after delete = %v, want none", got)
	}
}

// An invalid add or verify is a 400 on its own merits, never masked by the
// dunning refusal: pure hostname/type validation (claimable/canonical
// hostname, wildcard availability, the service's own platform host, public
// routability) runs before the billing gate, as Scale's count validation
// does (#487). A valid new add still meets the gate, as pinned above.
func TestInvalidCustomDomainMeetsNoBillingGate(t *testing.T) {
	ctx := context.Background()
	seed := func(mutate func(*appv1alpha1.App)) (*Service, *enforcingBillingGate) {
		claims := newMemoryDomainClaimStore()
		app := billedApp(claims, "web", "srv-1", "tea-a")
		if mutate != nil {
			mutate(app)
		}
		svc, _ := newService(claims, app)
		svc.BaseDomain = "onbex.co"
		gate := &enforcingBillingGate{enforced: "tea-a"}
		svc.Billing = gate
		return svc, gate
	}
	wantCode := func(t *testing.T, what string, err error, code string) {
		t.Helper()
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != code || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("%s = %v, want coded %s, never the billing refusal", what, err, code)
		}
	}

	t.Run("add a malformed hostname", func(t *testing.T) {
		svc, gate := seed(nil)
		_, err := svc.AddDomain(ctx, "web", "localhost")
		wantCode(t, "AddDomain(localhost) under enforcement", err, "CUSTOM_DOMAIN_INVALID")
		if len(gate.calls) != 0 {
			t.Fatalf("invalid add consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("add a wildcard the platform cannot issue", func(t *testing.T) {
		svc, gate := seed(nil)
		_, err := svc.AddDomain(ctx, "web", "*.example.com")
		wantCode(t, "AddDomain(wildcard) under enforcement", err, "CUSTOM_DOMAIN_WILDCARD_UNAVAILABLE")
		if len(gate.calls) != 0 {
			t.Fatalf("unavailable-wildcard add consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("add the service's own platform host", func(t *testing.T) {
		svc, gate := seed(nil)
		_, err := svc.AddDomain(ctx, "web", "web.onbex.co")
		wantCode(t, "AddDomain(own platform host) under enforcement", err, "CUSTOM_DOMAIN_OWN_PLATFORM_HOST")
		if len(gate.calls) != 0 {
			t.Fatalf("own-platform-host add consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("add to a service with no public ingress", func(t *testing.T) {
		svc, gate := seed(func(app *appv1alpha1.App) { app.Spec.Type = appv1alpha1.TypeCronJob })
		_, err := svc.AddDomain(ctx, "web", "new.example.com")
		if !errors.Is(err, core.ErrBadRequest) || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("AddDomain on a cron job under enforcement = %v, want the 400 no-ingress refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("no-ingress add consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("verify a malformed hostname", func(t *testing.T) {
		svc, gate := seed(nil)
		_, err := svc.VerifyDomain(ctx, "web", "localhost")
		wantCode(t, "VerifyDomain(localhost) under enforcement", err, "CUSTOM_DOMAIN_INVALID")
		if len(gate.calls) != 0 {
			t.Fatalf("invalid verify consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("a valid new add still meets the gate", func(t *testing.T) {
		svc, gate := seed(nil)
		_, err := svc.AddDomain(ctx, "web", "new.example.com")
		wantCoded(t, "valid AddDomain under enforcement", err, core.ErrBillingEnforced, core.BillingErrorEnforced)
		if len(gate.calls) != 1 {
			t.Fatalf("valid add consulted the billing gate %d times, want 1", len(gate.calls))
		}
	})
}

// Verifying a domain the service does not have is a 404 on its own merits,
// never masked by the billing refusal: existence resolution runs before the
// billing gate, as every lifecycle verb's fetch does, so an authorized caller
// reads not-found under enforcement exactly as without it. An existing
// domain's verify still meets the gate, as pinned above.
func TestVerifyUnknownDomainMeetsNoBillingGate(t *testing.T) {
	ctx := context.Background()

	t.Run("managed service, unknown domain", func(t *testing.T) {
		claims := newMemoryDomainClaimStore()
		svc, _ := newService(claims, billedApp(claims, "web", "srv-1", "tea-a"))
		svc.BaseDomain = "onbex.co"
		gate := &enforcingBillingGate{enforced: "tea-a"}
		svc.Billing = gate

		_, err := svc.VerifyDomain(ctx, "web", "nope.example.com")
		if !errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("VerifyDomain(unknown) under enforcement = %v, want the 404 not-found refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("unknown-domain verify consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("unmanaged service, unknown domain", func(t *testing.T) {
		app := appWithHosts("web", "www.example.com")
		if app.Labels == nil {
			app.Labels = map[string]string{}
		}
		app.Labels[core.LabelTenant] = "tea-a"
		svc, _ := newService(nil, app)
		gate := &enforcingBillingGate{enforced: "tea-a"}
		svc.Billing = gate

		_, err := svc.VerifyDomain(ctx, "web", "nope.example.com")
		if !errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("VerifyDomain(unknown) under enforcement = %v, want the 404 not-found refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("unknown-domain verify consulted the billing gate: %v", gate.calls)
		}
	})
}

// The sweep promotes no claim of an enforced workspace, counts no attempt
// against it, still promotes another workspace's, and promotes the held claims
// on its first tick after enforcement lifts.
func TestDomainVerificationSweepHoldsAnEnforcedWorkspace(t *testing.T) {
	ctx := context.Background()
	claims := newMemoryDomainClaimStore()
	svc, cl := newService(claims,
		billedApp(claims, "web", "srv-1", "tea-a"),
		billedApp(claims, "other", "srv-2", "tea-b"))
	sink := &captureAuditSink{}
	svc.Audit = sink
	// example.org pairs www.example.org: two held claims on one workspace.
	for app, host := range map[string]string{"web": "example.org", "other": "paid.example.com"} {
		if _, err := svc.AddDomain(ctx, app, host); err != nil {
			t.Fatalf("AddDomain(%s, %s): %v", app, host, err)
		}
	}
	gate := &enforcingBillingGate{enforced: "tea-a"}
	svc.Billing = gate
	worker := &DomainVerificationWorker{Svc: svc}

	if err := worker.tick(ctx); err != nil {
		t.Fatalf("tick: %v", err)
	}
	for _, host := range []string{"example.org", "www.example.org"} {
		got, err := claims.GetDomainClaim(ctx, "srv-1", host)
		if err != nil || got.ClaimState != "pending" || got.VerificationAttempts != 0 || got.VerificationReason != "" {
			t.Fatalf("held %s = %+v err=%v, want pending with no attempt or reason", host, got, err)
		}
		if got.LastVerificationAt != nil {
			t.Fatalf("held %s recorded a check at %v", host, got.LastVerificationAt)
		}
	}
	if got, err := claims.GetDomainClaim(ctx, "srv-2", "paid.example.com"); err != nil || got.ClaimState != "verified" {
		t.Fatalf("other workspace's claim = %+v err=%v, want verified", got, err)
	}
	if hosts := getApp(t, cl, "web").Spec.Hosts; len(hosts) != 0 {
		t.Fatalf("enforced service serves %v, want nothing", hosts)
	}
	if n := sink.countVerb(core.AuditVerbVerifyDomain); n != 1 {
		t.Fatalf("custom_domain_verified rows = %d, want the other workspace's only", n)
	}
	if n := countOf(gate.calls, "tea-a"); n != 1 {
		t.Fatalf("billing state of tea-a read %d times in one tick, want 1", n)
	}

	gate.enforced = ""
	if err := worker.tick(ctx); err != nil {
		t.Fatalf("tick after enforcement lifts: %v", err)
	}
	for _, host := range []string{"example.org", "www.example.org"} {
		if got, err := claims.GetDomainClaim(ctx, "srv-1", host); err != nil || got.ClaimState != "verified" {
			t.Fatalf("%s after enforcement lifts = %+v err=%v, want verified", host, got, err)
		}
	}
	if hosts := getApp(t, cl, "web").Spec.Hosts; !slices.Contains(hosts, "example.org") {
		t.Fatalf("serving hosts after enforcement lifts = %v, want example.org", hosts)
	}
}

func countOf(values []string, want string) int {
	n := 0
	for _, v := range values {
		if v == want {
			n++
		}
	}
	return n
}

// paymentGatedDomainService is a workspace on plan holding `verified`
// verified domains, with the custom-domain meter set to meter and payment as
// its payment gate.
func paymentGatedDomainService(t *testing.T, plan string, verified int, meter bool, payment core.PaymentGate) (*Service, *memoryDomainClaimStore) {
	t.Helper()
	ctx := context.Background()
	claims := newMemoryDomainClaimStore()
	svc, _ := newService(claims, billedApp(claims, "web", "srv-1", "tea-a"))
	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })
	for i := range verified {
		host := string(rune('a'+i)) + ".example.com"
		if _, err := svc.AddDomain(ctx, "web", host); err != nil {
			t.Fatalf("AddDomain(%s): %v", host, err)
		}
		if view, err := svc.VerifyDomain(ctx, "web", host); err != nil || view.VerificationStatus != "verified" {
			t.Fatalf("VerifyDomain(%s) = %+v, %v", host, view, err)
		}
	}
	svc.CustomDomainMeter = meter
	svc.Payment = payment
	return svc, claims
}

func TestAddCustomDomainPastTheAllowanceAsksForAPaymentMethod(t *testing.T) {
	ctx := context.Background()
	included, _ := core.IncludedCustomDomains(store.PlanHobby)

	t.Run("meter on, no payment method: 402 and nothing written", func(t *testing.T) {
		gate := &rejectingPaymentGate{}
		svc, claims := paymentGatedDomainService(t, store.PlanHobby, included, true, gate)
		before := claimHosts(claims)
		_, err := svc.AddDomain(ctx, "web", "third.example.com")
		wantCoded(t, "third add", err, core.ErrPaymentRequired, core.PaymentRequiredCode)
		if !slices.Equal(gate.calls, []string{"tea-a"}) {
			t.Fatalf("payment gate calls = %v, want [tea-a]", gate.calls)
		}
		if got := claimHosts(claims); !slices.Equal(got, before) {
			t.Fatalf("claims after a refused add = %v, want %v", got, before)
		}
	})

	t.Run("meter on, payment method bound: added", func(t *testing.T) {
		gate := &acceptingPaymentGate{}
		svc, _ := paymentGatedDomainService(t, store.PlanHobby, included, true, gate)
		if _, err := svc.AddDomain(ctx, "web", "third.example.com"); err != nil {
			t.Fatalf("third add with a payment method: %v", err)
		}
		if gate.calls != 1 {
			t.Fatalf("payment gate calls = %d, want 1", gate.calls)
		}
	})

	for name, tc := range map[string]struct {
		plan     string
		verified int
		meter    bool
	}{
		"meter held: added without asking":        {store.PlanHobby, included, false},
		"within the allowance: added":             {store.PlanHobby, included - 1, true},
		"Enterprise includes every domain: added": {store.PlanEnterprise, included + 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			gate := &rejectingPaymentGate{}
			svc, _ := paymentGatedDomainService(t, tc.plan, tc.verified, tc.meter, gate)
			if _, err := svc.AddDomain(ctx, "web", "next.example.com"); err != nil {
				t.Fatalf("add: %v", err)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("payment gate calls = %v, want none", gate.calls)
			}
		})
	}

	t.Run("the www partner bex adds never asks; claiming it explicitly does", func(t *testing.T) {
		accepting := &acceptingPaymentGate{}
		svc, claims := paymentGatedDomainService(t, store.PlanHobby, included, true, accepting)
		if _, err := svc.AddDomain(ctx, "web", "example.org"); err != nil {
			t.Fatalf("apex add: %v", err)
		}
		if accepting.calls != 1 {
			t.Fatalf("payment gate calls for an apex and its partner = %d, want 1", accepting.calls)
		}
		partner, err := claims.GetDomainClaim(ctx, "srv-1", "www.example.org")
		if err != nil || partner.RedirectForName != "example.org" {
			t.Fatalf("auto-added partner = %+v err=%v", partner, err)
		}
		// Claimed explicitly, the partner counts as its own domain.
		svc.Payment = &rejectingPaymentGate{}
		_, err = svc.AddDomain(ctx, "web", "www.example.org")
		wantCoded(t, "explicit partner claim", err, core.ErrPaymentRequired, core.PaymentRequiredCode)
		if partner, _ := claims.GetDomainClaim(ctx, "srv-1", "www.example.org"); partner.RedirectForName != "example.org" {
			t.Fatalf("refused partner claim cleared its redirect: %+v", partner)
		}
	})
}

// Each refusal reaches REST, GraphQL and MCP with its code and message.
func TestCustomDomainBillingRefusalsOnEverySurface(t *testing.T) {
	included, _ := core.IncludedCustomDomains(store.PlanHobby)
	enforced := func(t *testing.T) *Service {
		claims := newMemoryDomainClaimStore()
		svc, _ := newService(claims, billedApp(claims, "web", "srv-1", "tea-a"))
		svc.DomainTraffic = domainTrafficFunc(func(context.Context, string, string) bool { return false })
		if _, err := svc.AddDomain(context.Background(), "web", "pending.example.com"); err != nil {
			t.Fatal(err)
		}
		svc.Billing = &enforcingBillingGate{enforced: "tea-a"}
		return svc
	}
	unpaid := func(t *testing.T) *Service {
		svc, _ := paymentGatedDomainService(t, store.PlanHobby, included, true, &rejectingPaymentGate{})
		return svc
	}
	for _, tc := range []struct {
		name    string
		svc     func(*testing.T) *Service
		verify  bool
		status  int
		code    string // REST body and GraphQL extensions.code
		gqlCode string // GraphQL extensions.errorCode
		message string
	}{
		{"add under enforcement", enforced, false, http.StatusConflict, core.BillingErrorEnforced, core.BillingErrorEnforced, core.BillingEnforcedMessage},
		{"verify under enforcement", enforced, true, http.StatusConflict, core.BillingErrorEnforced, core.BillingErrorEnforced, core.BillingEnforcedMessage},
		{"add past the allowance without a card", unpaid, false, http.StatusPaymentRequired, core.PaymentRequiredCode, "payment_info_required",
			"You must enter payment information to perform this request. Add a payment method on the Billing page of the bex dashboard, then retry."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := tc.svc(t)
			method, path, body := http.MethodPost, "/v1/services/web/custom-domains", `{"name":"next.example.com"}`
			mutation, tool, host := "addCustomDomain", "add_custom_domain", "next.example.com"
			if tc.verify {
				path, body = "/v1/services/web/custom-domains/pending.example.com/verify", ""
				mutation, tool, host = "verifyCustomDomain", "verify_custom_domain", "pending.example.com"
			}

			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
			var refusal struct{ Message string }
			if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || rec.Code != tc.status || refusal.Message != tc.message {
				t.Fatalf("REST %s = %d %s, want %d %q", path, rec.Code, rec.Body, tc.status, tc.message)
			}

			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
				RequestString: `mutation { ` + mutation + `(id: "web", name: "` + host + `") { name } }`})
			if len(res.Errors) != 1 || res.Errors[0].Message != tc.message || res.Errors[0].Extensions["code"] != tc.code || res.Errors[0].Extensions["errorCode"] != tc.gqlCode {
				t.Fatalf("GraphQL %s errors = %+v, want %q with code %s / errorCode %s", mutation, res.Errors, tc.message, tc.code, tc.gqlCode)
			}

			cli := m836MCPClient(t, context.Background(), svc)
			out, err := cli.CallTool(context.Background(), &mcp.CallToolParams{
				Name: tool, Arguments: map[string]any{"serviceId": "web", "name": host},
			})
			if err != nil {
				t.Fatal(err)
			}
			text := ""
			for _, c := range out.Content {
				if tc, ok := c.(*mcp.TextContent); ok {
					text += tc.Text
				}
			}
			if !out.IsError || !strings.Contains(text, tc.message) {
				t.Fatalf("MCP %s = isError %v %q, want %q", tool, out.IsError, text, tc.message)
			}
		})
	}
}

// w33/024: a service create or a Blueprint that declares custom domains past
// the plan's allowance asks for a payment method too, as the add verb does.

// seedCountedDomains gives workspace n verified custom domains on the
// service appID, which no test reads otherwise.
func seedCountedDomains(claims *memoryDomainClaimStore, appID, workspace string, n int) {
	claims.workspaces[appID] = workspace
	verifiedAt := time.Now().Add(-time.Hour).UTC()
	for i := range n {
		host := fmt.Sprintf("held-%d.example.com", i)
		claims.claims[host] = store.Domain{ID: "cdm-" + host, AppID: appID, Host: host, ClaimState: "verified", VerifiedAt: &verifiedAt, CreatedAt: verifiedAt}
	}
}

// declaredDomainsService is a Hobby workspace tea-a, reached as id-a, that
// already counts `counted` custom domains, with the custom-domain meter set to
// meter and payment as its payment gate.
func declaredDomainsService(t *testing.T, counted int, meter bool, payment core.PaymentGate) (*Service, *memoryDomainClaimStore, client.Client, context.Context) {
	t.Helper()
	claims := newMemoryDomainClaimStore()
	seedCountedDomains(claims, "srv-held", "tea-a", counted)
	// Every App these tests create gets the store's one id (recordingStore).
	claims.workspaces["srv-test"] = "tea-a"
	svc, cl, _, ctx := managedStackService(t, claims)
	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return store.PlanHobby, nil })
	svc.CustomDomainMeter = meter
	svc.Payment = payment
	return svc, claims, cl, ctx
}

func wantNoApps(t *testing.T, cl client.Client) {
	t.Helper()
	var apps appv1alpha1.AppList
	if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 0 {
		t.Fatalf("refused write left Apps %+v err=%v", apps.Items, err)
	}
}

func TestServiceCreateDeclaringDomainsPastTheAllowanceAsksForAPaymentMethod(t *testing.T) {
	included, _ := core.IncludedCustomDomains(store.PlanHobby)
	create := func(dryRun bool, hosts ...string) CreateRequest {
		return CreateRequest{Name: "api", Image: "nginx:1", Plan: "free", Hosts: hosts, DryRun: dryRun}
	}

	for _, dryRun := range []bool{false, true} {
		t.Run(fmt.Sprintf("meter on, no payment method, dry run %v: 402 and nothing written", dryRun), func(t *testing.T) {
			gate := &rejectingPaymentGate{}
			svc, claims, cl, ctx := declaredDomainsService(t, included, true, gate)
			before := claimHosts(claims)
			_, err := svc.Create(ctx, create(dryRun, "third.example.com"))
			wantCoded(t, "create declaring a third domain", err, core.ErrPaymentRequired, core.PaymentRequiredCode)
			if !slices.Equal(gate.calls, []string{"tea-a"}) {
				t.Fatalf("payment gate calls = %v, want [tea-a]", gate.calls)
			}
			if got := claimHosts(claims); !slices.Equal(got, before) {
				t.Fatalf("claims after a refused create = %v, want %v", got, before)
			}
			if len(claims.appCreates) != 0 {
				t.Fatalf("refused create wrote service rows %+v", claims.appCreates)
			}
			wantNoApps(t, cl)
		})
	}

	t.Run("meter on, payment method bound: created with its domain", func(t *testing.T) {
		gate := &acceptingPaymentGate{}
		svc, claims, _, ctx := declaredDomainsService(t, included, true, gate)
		if _, err := svc.Create(ctx, create(false, "third.example.com")); err != nil {
			t.Fatalf("create with a payment method: %v", err)
		}
		if gate.calls != 1 {
			t.Fatalf("payment gate calls = %d, want 1", gate.calls)
		}
		if claim, err := claims.GetDomainClaim(ctx, "srv-test", "third.example.com"); err != nil || claim.ClaimState != "pending" {
			t.Fatalf("declared domain = %+v err=%v, want a pending claim", claim, err)
		}
	})

	t.Run("two declared domains past the last free one ask", func(t *testing.T) {
		gate := &rejectingPaymentGate{}
		svc, _, cl, ctx := declaredDomainsService(t, included-1, true, gate)
		_, err := svc.Create(ctx, create(false, "a.example.com", "b.example.com"))
		wantCoded(t, "create declaring two domains", err, core.ErrPaymentRequired, core.PaymentRequiredCode)
		wantNoApps(t, cl)
	})

	for name, tc := range map[string]struct {
		counted int
		meter   bool
		hosts   []string
	}{
		"meter held: created without asking":                       {included, false, []string{"third.example.com"}},
		"the last free domain and the partner bex adds: no asking": {included - 1, true, []string{"example.org"}},
		"no domains declared: no asking":                           {included + 1, true, nil},
	} {
		t.Run(name, func(t *testing.T) {
			gate := &rejectingPaymentGate{}
			svc, _, _, ctx := declaredDomainsService(t, tc.counted, tc.meter, gate)
			if _, err := svc.Create(ctx, create(false, tc.hosts...)); err != nil {
				t.Fatalf("create: %v", err)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("payment gate calls = %v, want none", gate.calls)
			}
		})
	}
}

// freeSites is a Blueprint of free image web services site-1, site-2, …, the
// i-th declaring domains[i] (none when empty).
func freeSites(domains ...[]string) string {
	var b strings.Builder
	b.WriteString("services:\n")
	for i, hosts := range domains {
		fmt.Fprintf(&b, "  - name: site-%d\n    type: web\n    runtime: image\n    image: {url: nginx:alpine}\n    plan: free\n", i+1)
		if len(hosts) > 0 {
			fmt.Fprintf(&b, "    domains: [%s]\n", strings.Join(hosts, ", "))
		}
	}
	return b.String()
}

func TestBlueprintDeclaringDomainsPastTheAllowanceAsksForAPaymentMethod(t *testing.T) {
	included, _ := core.IncludedCustomDomains(store.PlanHobby)
	third := freeSites([]string{"third.example.com"})

	t.Run("meter on, no payment method: 402 and nothing written", func(t *testing.T) {
		gate := &rejectingPaymentGate{}
		svc, claims, cl, ctx := declaredDomainsService(t, included, true, gate)
		before := claimHosts(claims)
		_, err := svc.DeployStack(ctx, DeployRequest{Manifest: third})
		wantCoded(t, "Blueprint declaring a third domain", err, core.ErrPaymentRequired, core.PaymentRequiredCode)
		if !slices.Equal(gate.calls, []string{"tea-a"}) {
			t.Fatalf("payment gate calls = %v, want [tea-a]", gate.calls)
		}
		if got := claimHosts(claims); !slices.Equal(got, before) {
			t.Fatalf("claims after a refused Blueprint = %v, want %v", got, before)
		}
		wantNoApps(t, cl)
	})

	t.Run("meter on, payment method bound: applied", func(t *testing.T) {
		gate := &acceptingPaymentGate{}
		svc, claims, _, ctx := declaredDomainsService(t, included, true, gate)
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: third}); err != nil {
			t.Fatalf("Blueprint with a payment method: %v", err)
		}
		if gate.calls != 1 {
			t.Fatalf("payment gate calls = %d, want 1", gate.calls)
		}
		if _, err := claims.GetDomainClaim(ctx, "srv-test", "third.example.com"); err != nil {
			t.Fatalf("declared domain not claimed: %v", err)
		}
	})

	t.Run("meter held: applied without asking", func(t *testing.T) {
		gate := &rejectingPaymentGate{}
		svc, _, _, ctx := declaredDomainsService(t, included, false, gate)
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: third}); err != nil {
			t.Fatalf("Blueprint with the meter held: %v", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("payment gate calls = %v, want none", gate.calls)
		}
	})

	t.Run("domains spread over services count together", func(t *testing.T) {
		gate := &rejectingPaymentGate{}
		svc, _, cl, ctx := declaredDomainsService(t, 0, true, gate)
		// Each service alone stays within the allowance; the stack does not.
		_, err := svc.DeployStack(ctx, DeployRequest{Manifest: freeSites(
			[]string{"a.example.net", "b.example.net"},
			[]string{"c.example.net", "d.example.net"})})
		wantCoded(t, "Blueprint declaring four domains over two services", err, core.ErrPaymentRequired, core.PaymentRequiredCode)
		wantNoApps(t, cl)
	})

	t.Run("a re-sync adds nothing, a swap releases what it replaces, a new domain past the allowance asks", func(t *testing.T) {
		gate := &rejectingPaymentGate{}
		svc, claims, _, ctx := declaredDomainsService(t, 0, true, gate)
		sync := func(hosts ...string) error {
			_, err := svc.DeployStack(ctx, DeployRequest{Manifest: freeSites(hosts)})
			return err
		}
		verify := func(host string) {
			t.Helper()
			if view, err := svc.VerifyDomain(ctx, "srv-test", host); err != nil || view.VerificationStatus != "verified" {
				t.Fatalf("VerifyDomain(%s) = %+v, %v", host, view, err)
			}
		}
		if err := sync("one.example.com", "two.example.com"); err != nil {
			t.Fatalf("first sync within the allowance: %v", err)
		}
		verify("one.example.com")
		verify("two.example.com")
		if err := sync("one.example.com", "two.example.com"); err != nil {
			t.Fatalf("re-sync at the allowance: %v", err)
		}
		if err := sync("one.example.com", "three.example.com"); err != nil {
			t.Fatalf("swapping a verified domain at the allowance: %v", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("payment gate calls = %v, want none", gate.calls)
		}
		verify("three.example.com")
		err := sync("one.example.com", "three.example.com", "four.example.com")
		wantCoded(t, "sync adding a third domain", err, core.ErrPaymentRequired, core.PaymentRequiredCode)
		if _, err := claims.GetDomainClaim(ctx, "srv-test", "four.example.com"); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("refused sync claimed four.example.com: %v", err)
		}
	})

	t.Run("a Blueprint sync asks before staging its manifest", func(t *testing.T) {
		const original = "services:\n  - name: site-1\n    type: web\n    runtime: image\n    image: {url: nginx:alpine}\n    plan: free\n"
		gate := &rejectingPaymentGate{}
		svc, _, _, ctx := declaredDomainsService(t, included, true, gate)
		blueprints := newFakeBlueprintStore(store.Blueprint{ID: "blp-domains", TenantID: "tea-a", Manifest: original, Status: "active"})
		svc.Blueprints = blueprints
		_, err := svc.SyncBlueprint(ctx, "blp-domains", "tea-a", third, "", nil)
		wantCoded(t, "Blueprint sync declaring a third domain", err, core.ErrPaymentRequired, core.PaymentRequiredCode)
		if got := blueprints.blueprints["blp-domains"].Manifest; got != original {
			t.Fatalf("refused sync staged manifest %q", got)
		}
	})
}
