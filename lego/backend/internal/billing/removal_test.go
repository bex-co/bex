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
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	stripe "github.com/stripe/stripe-go/v86"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// removalWorld is a workspace, tea-a, with one card on file: its stored
// eligibility, its card at Stripe, and what the removal did, in order.
type removalWorld struct {
	eligibility store.PaymentEligibility
	methods     []string
	steps       []string
	audits      int

	apps      []store.App
	sandboxes []store.BilledSandbox
	domains   []store.CustomDomainUsage

	taken     bool // another removal holds the lease
	settleErr error
	detachErr error
	onSettle  func()
}

func (w *removalWorld) PaymentEligibility(context.Context, string) (store.PaymentEligibility, error) {
	return w.eligibility, nil
}
func (w *removalWorld) BeginPaymentMethodRemoval(context.Context, string, time.Time) (bool, error) {
	if w.taken {
		return false, nil
	}
	w.steps, w.eligibility.Removing = append(w.steps, "begin"), true
	return true, nil
}
func (w *removalWorld) EndPaymentMethodRemoval(context.Context, string, time.Time) error {
	w.steps, w.eligibility.Removing = append(w.steps, "end"), false
	return nil
}
func (w *removalWorld) RecordPaymentMethodRemoval(_ context.Context, _ string, _, lockedUntil time.Time) error {
	w.steps = append(w.steps, "record")
	w.eligibility.Removing, w.eligibility.Removed, w.eligibility.LockedUntil = false, true, &lockedUntil
	return nil
}
func (w *removalWorld) ListWorkspaceApps(context.Context, string) ([]store.App, error) {
	return w.apps, nil
}
func (w *removalWorld) BilledSandboxes(context.Context, string) ([]store.BilledSandbox, error) {
	return w.sandboxes, nil
}
func (w *removalWorld) CountedCustomDomains(context.Context, time.Time, string) ([]store.CustomDomainUsage, error) {
	return w.domains, nil
}
func (w *removalWorld) AttachedPaymentMethods(context.Context, string) ([]string, error) {
	return slices.Clone(w.methods), nil
}
func (w *removalWorld) DetachPaymentMethods(_ context.Context, _ string, methods []string) error {
	if w.detachErr != nil {
		return w.detachErr
	}
	w.steps = append(w.steps, "detach "+strings.Join(methods, ","))
	w.methods = nil
	return nil
}
func (w *removalWorld) AuditPaymentMethodRemoval(context.Context, string, []string) error {
	w.audits++
	return nil
}
func (w *removalWorld) SettleWorkspace(context.Context, string) error {
	w.steps = append(w.steps, "settle")
	if w.onSettle != nil {
		w.onSettle()
	}
	return w.settleErr
}

func removalService(t *testing.T, w *removalWorld, objs ...client.Object) *Service {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	svc := billingTestService(&billingProviderFake{})
	svc.Client = fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	svc.Eligibility = w
	svc.Payment = &PaymentGate{Store: w}
	svc.Removal = &PaymentMethodRemoval{Store: w, Stripe: w, Settler: w}
	return svc
}

func cardOnFile() *removalWorld {
	return &removalWorld{eligibility: store.PaymentEligibility{Bound: true}, methods: []string{"pm_spare", "pm_default"}}
}

func inTeaA(name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Name: name, Namespace: "tea-a", Labels: map[string]string{core.LabelTenant: "tea-a"}}
}

func webService(name, tier string, change ...func(*appv1alpha1.App)) *appv1alpha1.App {
	a := &appv1alpha1.App{ObjectMeta: inTeaA(name), Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Tier: tier}}
	for _, f := range change {
		f(a)
	}
	return a
}

func suspendedApp(a *appv1alpha1.App) { a.Spec.Suspended = true }

// heldBy marks a suspended by hold alone.
func heldBy(hold string) func(*appv1alpha1.App) {
	return func(a *appv1alpha1.App) {
		a.Spec.Suspended = true
		a.Annotations = map[string]string{hold: "2026-12-01T00:00:00Z"}
	}
}

func codeOf(err error) string {
	var coded *core.CodedError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return ""
}

// A workspace that runs nothing paid settles, loses every card and waits for
// the 1st of the next month; a second removal changes and charges nothing.
func TestRemovePaymentMethod(t *testing.T) {
	w := cardOnFile()
	svc := removalService(t, w,
		webService("free", "free"),
		webService("paused", "starter", suspendedApp),
		&appv1alpha1.App{ObjectMeta: inTeaA("site"), Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite}},
		&appv1alpha1.Database{ObjectMeta: inTeaA("dpg-free"), Spec: appv1alpha1.DatabaseSpec{Plan: "free"}},
		&appv1alpha1.KeyValue{ObjectMeta: inTeaA("red-free"), Spec: appv1alpha1.KeyValueSpec{Plan: "free"}},
		// Another workspace's paid service is not this one's.
		&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "theirs", Namespace: "tea-b", Labels: map[string]string{core.LabelTenant: "tea-b"}},
			Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Tier: "standard"}},
	)
	w.apps = []store.App{{ID: "free", Type: appv1alpha1.TypeWebService, Tier: "free"}, {ID: "src", Type: store.TypeBuildSource, Tier: "starter"}}
	ctx := billingIdentity(context.Background())

	got, err := svc.RemovePaymentMethod(ctx, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"begin", "settle", "detach pm_spare,pm_default", "record"}; !slices.Equal(w.steps, want) {
		t.Fatalf("steps = %v, want %v", w.steps, want)
	}
	if !got.PaymentMethodRemoved || got.PaymentMethodLockedUntil != nextMonth(time.Now()).Format(time.RFC3339) || w.audits != 1 {
		t.Fatalf("readiness = %+v, audits %d", got, w.audits)
	}
	if _, err := svc.RemovePaymentMethod(ctx, "tea-a"); err != nil {
		t.Fatal(err)
	}
	if len(w.steps) != 4 || w.audits != 1 {
		t.Fatalf("a second removal did %v (audits %d), want nothing", w.steps[4:], w.audits)
	}
}

// A card added in a page opened before the removal, while it settles, goes too.
func TestRemovePaymentMethodTakesACardAddedMeanwhile(t *testing.T) {
	w := cardOnFile()
	w.onSettle = func() { w.methods = append(w.methods, "pm_new") }
	if _, err := removalService(t, w).RemovePaymentMethod(billingIdentity(context.Background()), "tea-a"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"begin", "settle", "detach pm_spare,pm_default,pm_new", "record"}; !slices.Equal(w.steps, want) {
		t.Fatalf("steps = %v, want %v", w.steps, want)
	}
}

func TestNextMonth(t *testing.T) {
	for at, want := range map[string]string{
		"2026-12-23T10:00:00Z":      "2027-01-01T00:00:00Z",
		"2026-01-31T23:59:59Z":      "2026-02-01T00:00:00Z",
		"2026-02-01T00:00:00Z":      "2026-03-01T00:00:00Z",
		"2026-05-31T22:00:00-07:00": "2026-07-01T00:00:00Z", // June 1 in UTC
	} {
		parsed, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		if got := nextMonth(parsed).Format(time.RFC3339); got != want {
			t.Errorf("nextMonth(%s) = %s, want %s", at, got, want)
		}
	}
}

// Everything that keeps billing keeps the card, in its running and its
// suspended form.
func TestRemovePaymentMethodRefusedWhileSomethingBills(t *testing.T) {
	disk := func(a *appv1alpha1.App) { a.Spec.Disk = &appv1alpha1.DiskSpec{} }
	resuming := func(a *appv1alpha1.App) {
		a.Spec.Suspended = true
		a.Annotations = map[string]string{appv1alpha1.AnnotationResumeReleaseGeneration: "3", appv1alpha1.AnnotationReleaseGeneration: "3"}
	}
	database := func(suspended bool) *appv1alpha1.Database {
		return &appv1alpha1.Database{ObjectMeta: inTeaA("dpg-a"), Spec: appv1alpha1.DatabaseSpec{Name: "orders", Plan: "basic-256mb", Suspended: suspended}}
	}
	keyValue := func(suspended bool) *appv1alpha1.KeyValue {
		return &appv1alpha1.KeyValue{ObjectMeta: inTeaA("red-a"), Spec: appv1alpha1.KeyValueSpec{Name: "cache", Plan: "starter", Suspended: suspended}}
	}
	for name, tc := range map[string]struct {
		objs []client.Object
		set  func(*Service, *removalWorld)
		want BilledResource
	}{
		"paid web service": {objs: []client.Object{webService("api", "starter", func(a *appv1alpha1.App) { a.Spec.DisplayName = "Storefront" })},
			want: BilledResource{"service", "api", "Storefront"}},
		"worker with no plan recorded": {objs: []client.Object{webService("w", "", func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeBackgroundWorker })},
			want: BilledResource{"service", "w", "w"}},
		"free plan saved, paid one running": {objs: []client.Object{webService("api", "free", func(a *appv1alpha1.App) { a.Status.ServedTier = "starter" })},
			want: BilledResource{"service", "api", "api"}},
		"suspended for an overdue invoice": {objs: []client.Object{webService("api", "starter", heldBy(BillingEnforcementAnnotation))},
			want: BilledResource{"service", "api", "api"}},
		"resume rolling out":          {objs: []client.Object{webService("api", "starter", resuming)}, want: BilledResource{"service", "api", "api"}},
		"disk of a suspended service": {objs: []client.Object{webService("api", "starter", suspendedApp, disk)}, want: BilledResource{"disk", "api", "api"}},
		"service row with no App yet": {set: func(_ *Service, w *removalWorld) {
			w.apps = []store.App{{ID: "srv-new", Name: "new", Type: appv1alpha1.TypeWebService, Tier: "starter"}}
		}, want: BilledResource{"service", "srv-new", "new"}},
		"paid Postgres":            {objs: []client.Object{database(false)}, want: BilledResource{"postgres", "dpg-a", "orders"}},
		"suspended paid Postgres":  {objs: []client.Object{database(true)}, want: BilledResource{"postgres", "dpg-a", "orders"}},
		"paid Key Value":           {objs: []client.Object{keyValue(false)}, want: BilledResource{"key_value", "red-a", "cache"}},
		"suspended paid Key Value": {objs: []client.Object{keyValue(true)}, want: BilledResource{"key_value", "red-a", "cache"}},
		"running sandbox": {set: func(_ *Service, w *removalWorld) {
			w.sandboxes = []store.BilledSandbox{{Kind: store.BilledSandboxRunning, ID: "sbx-1"}}
		}, want: BilledResource{"sandbox", "sbx-1", "sbx-1"}},
		"custom domains above the plan's": {set: func(_ *Service, w *removalWorld) {
			w.domains = []store.CustomDomainUsage{{WorkspaceID: "tea-a", Plan: store.PlanHobby, VerifiedAt: make([]time.Time, 3)}}
		}, want: BilledResource{"custom_domains", "tea-a", "3 custom domains, 2 included"}},
		"a plan above Hobby": {set: func(s *Service, _ *removalWorld) {
			s.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return store.PlanPro, nil })
		}, want: BilledResource{"workspace_plan", "tea-a", "pro"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := cardOnFile()
			svc := removalService(t, w, tc.objs...)
			if tc.set != nil {
				tc.set(svc, w)
			}
			_, err := svc.RemovePaymentMethod(billingIdentity(context.Background()), "tea-a")
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != CodePaymentMethodInUse || !errors.Is(err, core.ErrConflict) {
				t.Fatalf("err = %v, want %s", err, CodePaymentMethodInUse)
			}
			if got := coded.Params["resources"].([]BilledResource); !slices.Equal(got, []BilledResource{tc.want}) {
				t.Fatalf("resources = %+v, want %+v", got, tc.want)
			}
			sentence := paymentMethodInUseMessage
			if tc.want.Kind == billedWorkspacePlan {
				sentence = paymentMethodPlanMessage
			}
			storage := slices.Contains([]string{billedDisk, billedPostgres, billedKeyValue}, tc.want.Kind)
			if msg := err.Error(); !strings.HasPrefix(msg, sentence) || !strings.Contains(msg, tc.want.Name) || strings.Contains(msg, paymentMethodStorageNote) != storage {
				t.Fatalf("message = %q", err)
			}
			if !slices.Equal(w.steps, []string{"begin", "end"}) || len(w.methods) != 2 {
				t.Fatalf("steps = %v methods = %v, want nothing settled or detached and the lease given up", w.steps, w.methods)
			}

			// Never charged, so nothing in it needs the card.
			comped := cardOnFile()
			comped.eligibility.Comped = true
			svc = removalService(t, comped, tc.objs...)
			if tc.set != nil {
				tc.set(svc, comped)
			}
			if _, err := svc.RemovePaymentMethod(billingIdentity(context.Background()), "tea-a"); err != nil || len(comped.methods) != 0 {
				t.Fatalf("comped: err = %v methods = %v, want the card removed", err, comped.methods)
			}
		})
	}
}

// The refusal names ten resources; its params carry them all.
func TestPaymentMethodInUseNamesAreBounded(t *testing.T) {
	resources := make([]BilledResource, 13)
	for i := range resources {
		resources[i] = BilledResource{Kind: billedKeyValue, ID: "red", Name: fmt.Sprintf("kv-%d", i)}
	}
	err := newPaymentMethodInUseError(resources)
	if msg := err.Error(); !strings.Contains(msg, "kv-9 (key value), and 3 more.") || strings.Contains(msg, "kv-10") {
		t.Fatalf("message = %q", msg)
	}
	if got := err.Params["resources"].([]BilledResource); len(got) != 13 {
		t.Fatalf("params list %d resources, want 13", len(got))
	}
}

// A step that fails leaves the card, and gives paid intent back.
func TestRemovePaymentMethodFailureLeavesTheCard(t *testing.T) {
	for name, tc := range map[string]struct {
		set   func(*testing.T, *Service, *removalWorld)
		code  string
		is    error
		steps []string
	}{
		"declined charge": {func(_ *testing.T, _ *Service, w *removalWorld) {
			w.settleErr = core.NewBillingBalanceDueError(core.BalanceDue{WorkspaceID: "tea-a", InvoiceID: "in_1"})
		}, core.CodeBillingBalanceDue, core.ErrConflict, []string{"begin", "settle", "end"}},
		"usage still counted": {func(_ *testing.T, _ *Service, w *removalWorld) { w.settleErr = core.NewBillingSettlingError("tea-a") },
			core.CodeBillingSettling, nil, []string{"begin", "settle", "end"}},
		"settle fails": {func(_ *testing.T, _ *Service, w *removalWorld) { w.settleErr = errors.New("stripe: 500") },
			"", core.ErrBillingUnavailable, []string{"begin", "settle", "end"}},
		"detach fails": {func(_ *testing.T, _ *Service, w *removalWorld) { w.detachErr = errors.New("stripe: 500") },
			"", core.ErrBillingUnavailable, []string{"begin", "settle", "end"}},
		"cluster unreadable": {func(_ *testing.T, s *Service, _ *removalWorld) { s.Client = nil },
			"", core.ErrBillingUnavailable, []string{"begin", "end"}},
		// Passed the payment gate just before the lease, written during the settle.
		"paid create racing it": {func(t *testing.T, s *Service, w *removalWorld) {
			w.onSettle = func() {
				if err := s.Client.Create(context.Background(), webService("late", "starter")); err != nil {
					t.Fatal(err)
				}
			}
		}, CodePaymentMethodInUse, core.ErrConflict, []string{"begin", "settle", "end"}},
		"another removal running": {func(_ *testing.T, _ *Service, w *removalWorld) { w.taken = true },
			core.CodePaymentMethodRemovalInProgress, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			w := cardOnFile()
			svc := removalService(t, w)
			tc.set(t, svc, w)
			_, err := svc.RemovePaymentMethod(billingIdentity(context.Background()), "tea-a")
			if err == nil || codeOf(err) != tc.code || (tc.is != nil && !errors.Is(err, tc.is)) {
				t.Fatalf("err = %v (code %q), want code %q, %v", err, codeOf(err), tc.code, tc.is)
			}
			if !slices.Equal(w.steps, tc.steps) || len(w.methods) != 2 || w.audits != 0 {
				t.Fatalf("steps = %v (want %v), methods = %v, audits = %d", w.steps, tc.steps, w.methods, w.audits)
			}
			if w.eligibility.Removing || !w.eligibility.AllowsPaidIntent() {
				t.Fatalf("paid intent is not as it was: %+v", w.eligibility)
			}
		})
	}
}

func TestRemovePaymentMethodNeedsManageBilling(t *testing.T) {
	for name, checker := range map[string]core.Checker{"denied": billingDeny{}, "revoked on another replica": staleAllowChecker{}} {
		w := cardOnFile()
		svc := removalService(t, w)
		svc.Authz = checker
		if _, err := svc.RemovePaymentMethod(billingIdentity(context.Background()), "tea-a"); !errors.Is(err, core.ErrForbidden) || len(w.steps) != 0 {
			t.Fatalf("%s: err = %v steps = %v, want forbidden and nothing done", name, err, w.steps)
		}
	}
}

// Nothing paid starts, and no hosted page that could add a card opens, while
// a removal runs and until the wait after it ends.
func TestRemovalRefusesPaidIntentAndNewCards(t *testing.T) {
	ctx := billingIdentity(context.Background())
	until := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		eligibility store.PaymentEligibility
		code        string
	}{
		"removing": {store.PaymentEligibility{Bound: true, Removing: true}, core.CodePaymentMethodRemovalInProgress},
		"waiting":  {store.PaymentEligibility{Bound: true, Removed: true, LockedUntil: &until}, core.CodePaymentMethodLocked},
		"waited":   {store.PaymentEligibility{Bound: true, Removed: true}, ""},
	} {
		svc := removalService(t, &removalWorld{eligibility: tc.eligibility})
		if err := svc.Payment.RequirePaymentMethod(ctx, "tea-a"); !errors.Is(err, core.ErrPaymentRequired) ||
			strings.Contains(err.Error(), "January 1, 2027") != (tc.eligibility.LockedUntil != nil) {
			t.Errorf("%s: paid intent = %v, want PAYMENT_REQUIRED naming the date only during the wait", name, err)
		}
		if _, err := svc.Checkout(ctx, "tea-a", CheckoutRequest{}); codeOf(err) != tc.code {
			t.Errorf("%s: Checkout = %v, want code %q", name, err, tc.code)
		}
		if _, err := svc.Portal(ctx, "tea-a", PortalRequest{}); codeOf(err) != tc.code {
			t.Errorf("%s: Portal = %v, want code %q", name, err, tc.code)
		}
		if got, err := svc.Status(ctx, "tea-a"); err != nil || got.PaymentMethodOnboardingRequired {
			t.Errorf("%s: readiness = %+v, %v; a removal is not sign-up", name, got, err)
		}
	}
}

// REST, GraphQL and MCP give one refusal: its code, sentence and resources.
func TestRemovePaymentMethodRefusalOnEverySurface(t *testing.T) {
	ctx := billingIdentity(context.Background())
	svc := removalService(t, cardOnFile(), webService("api", "starter"))
	want := paymentMethodInUseMessage + " Still billed: api (service)."

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/v1/workspaces/tea-a/billing/payment-method", nil).WithContext(ctx))
	var rest struct {
		Code    string
		Message string
		Params  struct{ Resources []BilledResource }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusConflict || rest.Code != CodePaymentMethodInUse || rest.Message != want || len(rest.Params.Resources) != 1 {
		t.Fatalf("REST = %d %s", rec.Code, rec.Body)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	out := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `mutation { removeWorkspacePaymentMethod(workspaceId:"tea-a") { paymentMethodRemoved } }`})
	if len(out.Errors) != 1 || out.Errors[0].Message != want || out.Errors[0].Extensions["code"] != CodePaymentMethodInUse || out.Errors[0].Extensions["resources"] == nil {
		t.Fatalf("GraphQL = %+v", out.Errors)
	}
}

// removeOnEverySurface removes tea-a's payment method over REST, GraphQL
// (selecting every field) and MCP as ctx's caller, and returns each 200 answer
// without the fields it answers null.
func removeOnEverySurface(t *testing.T, svc *Service, ctx context.Context) map[string]map[string]any {
	t.Helper()
	on := surfacesOf(t, svc, ctx)
	answers := map[string]map[string]any{}

	rec := httptest.NewRecorder()
	on.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/v1/workspaces/tea-a/billing/payment-method", nil).WithContext(ctx))
	var rest map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("REST = %d %s, want 200", rec.Code, rec.Body)
	}
	answers["REST"] = rest

	var selection []string
	for name, field := range billingReadinessGQLType.Fields() {
		if _, object := field.Type.(*graphql.Object); object {
			name += " { __typename }"
		}
		selection = append(selection, name)
	}
	out := graphql.Do(graphql.Params{Schema: on.schema, Context: ctx,
		RequestString: `mutation { removeWorkspacePaymentMethod(workspaceId:"tea-a") { ` + strings.Join(selection, " ") + ` } }`})
	if len(out.Errors) != 0 {
		t.Fatalf("GraphQL = %+v, want no error", out.Errors)
	}
	graph := out.Data.(map[string]any)["removeWorkspacePaymentMethod"].(map[string]any)
	maps.DeleteFunc(graph, func(_ string, v any) bool { return v == nil })
	answers["GraphQL"] = graph

	res, err := on.client.CallTool(on.mcpCtx, &mcp.CallToolParams{Name: "remove_payment_method", Arguments: map[string]any{}})
	if err != nil || res.IsError {
		t.Fatalf("MCP = %+v, %v, want a result", res, err)
	}
	// Decoded as REST's body is: go-sdk's client reads its numbers as
	// json.Number since v1.9.0.
	var mcpAnswer map[string]any
	if raw, err := json.Marshal(res.StructuredContent); err != nil || json.Unmarshal(raw, &mcpAnswer) != nil {
		t.Fatalf("MCP structuredContent = %v (%v), want an object", res.StructuredContent, err)
	}
	answers["MCP"] = mcpAnswer
	return answers
}

// w36/045: the removal's answer read the readiness back, so a token without
// bex.read was told 403 for a card that was already gone. It is answered that
// the card is removed and when one can be added again, and nothing else of the
// readiness, which stays refused.
func TestRemovePaymentMethodAnswersATokenWithoutRead(t *testing.T) {
	scopedTo := func(scopes string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{Subject: "user:admin", Method: core.MethodOAuth2, Human: true, ClientID: bexCLI, CanonicalScopes: scopes})
	}
	writeOnly, reader := scopedTo(core.ScopeWrite), scopedTo(core.ScopeRead+" "+core.ScopeWrite)
	removed := map[string]any{"paymentMethodRemoved": true, "paymentMethodLockedUntil": nextMonth(time.Now()).Format(time.RFC3339)}

	for name, tc := range map[string]struct {
		world *removalWorld
		want  map[string]any
	}{
		"card on file": {cardOnFile(), removed},
		// Its card is gone all the same, though nothing refuses it paid intent.
		"comped": {&removalWorld{eligibility: store.PaymentEligibility{Bound: true, Comped: true}, methods: []string{"pm_default"}}, removed},
		"removed before, and the wait over": {&removalWorld{eligibility: store.PaymentEligibility{Bound: true, Removed: true}},
			map[string]any{"paymentMethodRemoved": true}},
		"never had a card": {&removalWorld{}, map[string]any{"paymentMethodRemoved": false}},
	} {
		t.Run(name, func(t *testing.T) {
			svc := removalService(t, tc.world)
			// The first surface removes the card, and the others find it gone.
			for surface, got := range removeOnEverySurface(t, svc, writeOnly) {
				if !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s = %v, want %v", surface, got, tc.want)
				}
			}
			if len(tc.world.methods) != 0 {
				t.Errorf("methods = %v, want none", tc.world.methods)
			}
			if _, err := svc.Status(writeOnly, "tea-a"); !core.IsInsufficientScope(err) {
				t.Errorf("Status = %v, want the scope refusal", err)
			}
		})
	}

	// A token with bex.read is answered the readiness, as before.
	svc := removalService(t, cardOnFile())
	answers := removeOnEverySurface(t, svc, reader)
	status, err := svc.Status(reader, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for _, surface := range []string{"REST", "MCP"} {
		if got := answers[surface]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s with bex.read = %v\nwant the readiness = %v", surface, got, want)
		}
	}
	graph := answers["GraphQL"]
	for name := range want {
		if _, ok := graph[name]; !ok {
			t.Errorf("GraphQL with bex.read leaves out %s: %v", name, graph)
		}
	}
}

// removalStripe is a Customer whose cards detach one by one; failOn's detach
// answers 500.
type removalStripe struct {
	attached []string
	failOn   string
}

func (s *removalStripe) route(method, path string) (int, string) {
	switch {
	case method == http.MethodGet && path == "/v1/customers/cus_1":
		return 200, `{"id":"cus_1","object":"customer","metadata":{"bex_workspace":"tea-a"},"invoice_settings":{"default_payment_method":"pm_default"}}`
	case method == http.MethodGet && path == "/v1/subscriptions":
		return 200, portalSubscriptions("pm_sub")
	case method == http.MethodPost && path == "/v1/subscriptions/sub_1":
		return 200, `{"id":"sub_1","object":"subscription"}`
	case method == http.MethodGet && path == "/v1/payment_methods":
		data := make([]string, len(s.attached))
		for i, id := range s.attached {
			data[i] = fmt.Sprintf(`{"id":%q,"object":"payment_method"}`, id)
		}
		return 200, `{"object":"list","has_more":false,"url":"/v1/payment_methods","data":[` + strings.Join(data, ",") + `]}`
	case method == http.MethodPost && strings.HasSuffix(path, "/detach"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/v1/payment_methods/"), "/detach")
		if id == s.failOn {
			return 500, `{"error":{"type":"api_error","message":"boom"}}`
		}
		s.attached = slices.DeleteFunc(s.attached, func(a string) bool { return a == id })
		return 200, fmt.Sprintf(`{"id":%q,"object":"payment_method"}`, id)
	}
	return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
}

// Every attached method goes, the ones Stripe charges last, so a detach that
// fails halfway leaves a card Stripe can charge; a retry takes the rest.
func TestEveryPaymentMethodIsDetached(t *testing.T) {
	ctx := context.Background()
	world := &removalStripe{attached: []string{"pm_sub", "pm_default", "pm_a", "pm_b"}, failOn: "pm_default"}
	c, stub := newStripeTest(t, world.route)
	c.storeCustomer("tea-a", "cus_1")
	methods, err := c.AttachedPaymentMethods(ctx, "tea-a")
	if err != nil || !slices.Equal(methods, []string{"pm_a", "pm_b", "pm_default", "pm_sub"}) {
		t.Fatalf("methods = %v, %v", methods, err)
	}
	if q := stub.queriesFor("/v1/payment_methods"); len(q) != 1 || strings.Contains(q[0], "type=") {
		t.Fatalf("listed with %v, want no type filter: a customer can hold more than cards", q)
	}
	if err := c.DetachPaymentMethods(ctx, "tea-a", methods); err == nil {
		t.Fatal("a failed detach was reported as done")
	}
	if !slices.Equal(world.attached, []string{"pm_sub", "pm_default"}) {
		t.Fatalf("after a failed detach %v is attached, want the two Stripe charges", world.attached)
	}
	world.failOn = ""
	methods, err = c.AttachedPaymentMethods(ctx, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.DetachPaymentMethods(ctx, "tea-a", methods); err != nil || len(world.attached) != 0 {
		t.Fatalf("retry: %v, still attached %v", err, world.attached)
	}
	if reqs := stub.requests("/v1/subscriptions/sub_1"); len(reqs) != 1 || !strings.Contains(reqs[0].body, "default_payment_method=&") && !strings.HasSuffix(reqs[0].body, "default_payment_method=") {
		t.Fatalf("Subscription updates = %+v, want its default cleared once", reqs)
	}
}

// A Checkout opened before the removal and completed after it leaves no card;
// one completed during it is delivered again; one after the wait binds.
func TestCheckoutCompletedAfterARemoval(t *testing.T) {
	until := time.Now().Add(time.Hour)
	for name, tc := range map[string]struct {
		eligibility              store.PaymentEligibility
		wantErr, detached, bound bool
	}{
		"during it":         {eligibility: store.PaymentEligibility{Bound: true, Removing: true}, wantErr: true},
		"during the wait":   {eligibility: store.PaymentEligibility{Bound: true, Removed: true, LockedUntil: &until}, detached: true},
		"once it has ended": {eligibility: store.PaymentEligibility{Bound: true, Removed: true}, bound: true},
	} {
		t.Run(name, func(t *testing.T) {
			c, stub := newStripeTest(t, checkoutCardStub("tea-a", "cus_1", map[string][2]string{"clean": {"credit", "fp_clean"}}))
			state := &billingStateStoreFake{eligibility: tc.eligibility}
			_ = state.UpsertBillingProviderMapping(context.Background(), store.BillingProviderMapping{WorkspaceID: "tea-a", CustomerID: "cus_1"})
			c.state = state
			err := c.CompleteCheckoutSession(context.Background(), &stripe.CheckoutSession{ID: "cs_clean"})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want an error: %t", err, tc.wantErr)
			}
			if got := stub.count("/v1/payment_methods/pm_clean/detach") == 1; got != tc.detached {
				t.Fatalf("detached = %t, want %t", got, tc.detached)
			}
			if got := len(state.boundWorkspaces) == 1; got != tc.bound {
				t.Fatalf("bound = %t, want %t", got, tc.bound)
			}
		})
	}
}

// The removal is one audit row, by the member who asked for it: the
// customer.updated its detach fires adds none, and one Stripe lost still does.
func TestRemovalIsAuditedOnce(t *testing.T) {
	until := time.Now().Add(time.Hour)
	for name, tc := range map[string]struct {
		eligibility store.PaymentEligibility
		want        int
	}{
		"removed through bex": {store.PaymentEligibility{Bound: true, LockedUntil: &until}, 1},
		"webhook first":       {store.PaymentEligibility{Bound: true, Removing: true}, 1},
		"removed at Stripe":   {store.PaymentEligibility{Bound: true}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := portalCustomerStub(t, `{"bex_workspace":"tea-a"}`, "")
			c.storeCustomer("tea-a", "cus_1")
			audit := &paymentMethodAuditFake{}
			state := &billingStateStoreFake{eligibility: tc.eligibility}
			_ = state.UpsertBillingProviderMapping(context.Background(), store.BillingProviderMapping{WorkspaceID: "tea-a", CustomerID: "cus_1"})
			c.audit, c.state = audit, state
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "usr-member", Method: "session"})
			if err := c.AuditPaymentMethodRemoval(ctx, "tea-a", []string{"pm_old"}); err != nil {
				t.Fatal(err)
			}
			if err := c.RecordPortalPaymentMethodChange(context.Background(), customerUpdatedEvent(t, "evt_1", changedDefaultPM, time.Now(), `{"bex_workspace":"tea-a"}`, "")); err != nil {
				t.Fatal(err)
			}
			if len(audit.events) != tc.want {
				t.Fatalf("audits = %+v, want %d", audit.events, tc.want)
			}
			if ev := audit.events[0]; ev.Verb != core.AuditVerbUpdatePaymentMethod || ev.Caller != "usr-member" || ev.CallerMethod != "session" {
				t.Fatalf("audit = %+v", ev)
			}
		})
	}
}
