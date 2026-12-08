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

// static_site_plan_test.go pins the static-site compute-plan policy
// (w34-routine/057): a static site runs no compute instance and has no compute
// plan. Omitting plan on create (or echoing readback "free") resolves to the
// catalog's default ("free"), while paid, paused, or unrecognized plans on
// create — and any plan change on update across REST, GraphQL, and MCP — are
// refused with 400 naming static_site without advertising compute plans,
// tripping billing gates, mutating spec.tier, or emitting plan_changed events.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func assertStaticSitePlanRefusal(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("%s = %v, want core.ErrBadRequest", what, err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "static_site") {
		t.Errorf("%s error %q does not name static_site", what, msg)
	}
	if strings.Contains(msg, "starter|") {
		t.Errorf("%s error %q advertises compute plans for a static_site", what, msg)
	}
}

func TestStaticSitePlanResolution(t *testing.T) {
	ctx := context.Background()

	// Omitted plan and compatibility readback "free" stay accepted on create.
	for _, plan := range []string{"", "free"} {
		tier, err := resolveTierForType(appv1alpha1.TypeStaticSite, plan)
		if err != nil || tier != tiers.Compute.Default().ID {
			t.Errorf("resolveTierForType(static_site, %q) = %q, %v; want %q, nil", plan, tier, err, tiers.Compute.Default().ID)
		}
		tier, err = normalizeTierForType(appv1alpha1.TypeStaticSite, plan, "")
		if err != nil || tier != tiers.Compute.Default().ID {
			t.Errorf("normalizeTierForType(static_site, %q) = %q, %v; want %q, nil", plan, tier, err, tiers.Compute.Default().ID)
		}
	}

	// Paid (including paused and alternate spellings) and unknown plans fail
	// with a static_site-specific refusal, never INSTANCE_TYPE_UNAVAILABLE or
	// a compute plan list.
	for _, plan := range []string{
		"starter", "standard", "pro", "pro_plus", "pro-plus", "pro plus",
		"pro_max", "pro_ultra", "0.5c-512mb", "8c-32g", "gold", "FREE", " ",
	} {
		_, err := resolveTierForType(appv1alpha1.TypeStaticSite, plan)
		assertStaticSitePlanRefusal(t, "resolveTierForType(static_site, "+plan+")", err)

		_, err = normalizeTierForType(appv1alpha1.TypeStaticSite, plan, "")
		assertStaticSitePlanRefusal(t, "normalizeTierForType(static_site, "+plan+")", err)
		var coded *core.CodedError
		if errors.As(err, &coded) && coded.Code == InstanceTypeUnavailableCode {
			t.Errorf("normalizeTierForType(static_site, %q) returned %s instead of static_site refusal", plan, coded.Code)
		}
	}

	// errUnknownPlanForType never suggests compute plans for a static_site.
	assertStaticSitePlanRefusal(t, "errUnknownPlanForType(static_site, gold)", errUnknownPlanForType(appv1alpha1.TypeStaticSite, "gold"))

	// Create with omitted or "free" plan succeeds; paid plan fails before any
	// write or billing check.
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	gate := &rejectingPaymentGate{}
	svc.Payment = gate

	for _, dryRun := range []bool{true, false} {
		_, err := svc.Create(paidGateContext(), CreateRequest{
			Name:        "site-paid",
			Type:        appv1alpha1.TypeStaticSite,
			Repo:        "https://github.com/acme/site",
			PublishPath: "dist",
			Plan:        "starter",
			DryRun:      dryRun,
		})
		assertStaticSitePlanRefusal(t, "Create(static_site, starter)", err)
	}
	if len(gate.calls) != 0 {
		t.Errorf("refused static_site create tripped payment gate: %v", gate.calls)
	}
	if n := countApps(t, cl); n != 0 {
		t.Fatalf("refused static_site create wrote %d App(s)", n)
	}

	if _, err := svc.Create(ctx, CreateRequest{
		Name: "site-omitted", Type: appv1alpha1.TypeStaticSite,
		Repo: "https://github.com/acme/site", PublishPath: "dist",
	}); err != nil {
		t.Fatalf("Create(static_site, omitted plan): %v", err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		Name: "site-free", Type: appv1alpha1.TypeStaticSite,
		Repo: "https://github.com/acme/site", PublishPath: "dist", Plan: "free",
	}); err != nil {
		t.Fatalf("Create(static_site, free): %v", err)
	}
	var created appv1alpha1.AppList
	if err := cl.List(ctx, &created); err != nil {
		t.Fatalf("list created static sites: %v", err)
	}
	if len(created.Items) != 2 {
		t.Fatalf("created %d App(s), want 2", len(created.Items))
	}
	for _, a := range created.Items {
		if a.Spec.Tier != tiers.Compute.Default().ID {
			t.Errorf("%s spec.tier = %q, want %q", a.Name, a.Spec.Tier, tiers.Compute.Default().ID)
		}
	}
}

func TestStaticSitePlanUpdateRefusedAcrossServiceVerbs(t *testing.T) {
	ctx := paidGateContext()
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	gate := &rejectingPaymentGate{}
	svc.Payment = gate

	if _, err := svc.Create(ctx, CreateRequest{
		Name:        "site",
		Type:        appv1alpha1.TypeStaticSite,
		Repo:        "https://github.com/acme/site",
		PublishPath: "dist",
	}); err != nil {
		t.Fatalf("Create static_site: %v", err)
	}

	for _, plan := range []string{"starter", "standard", "pro", "pro_plus", "pro_max", "pro_ultra", "gold", "", "free"} {
		t.Run(plan, func(t *testing.T) {
			p := plan
			_, err := svc.SetPlan(ctx, "site", plan)
			assertStaticSitePlanRefusal(t, "SetPlan("+plan+")", err)

			_, err = svc.SetPlanDryRun(ctx, "site", plan)
			assertStaticSitePlanRefusal(t, "SetPlanDryRun("+plan+")", err)

			_, err = svc.ApplyServicePatch(ctx, "site", ServicePatch{Plan: &p})
			assertStaticSitePlanRefusal(t, "ApplyServicePatch("+plan+")", err)

			_, err = svc.ApplyServicePatchDryRun(ctx, "site", ServicePatch{Plan: &p})
			assertStaticSitePlanRefusal(t, "ApplyServicePatchDryRun("+plan+")", err)
		})
	}

	var list appv1alpha1.AppList
	if err := cl.List(ctx, &list); err != nil || len(list.Items) != 1 {
		t.Fatalf("list Apps = %d, err=%v; want 1", len(list.Items), err)
	}
	if got := list.Items[0].Spec.Tier; got != tiers.Compute.Default().ID {
		t.Errorf("refused plan updates changed spec.tier to %q, want %q", got, tiers.Compute.Default().ID)
	}
	if len(gate.calls) != 0 {
		t.Errorf("refused static_site plan updates tripped payment gate: %v", gate.calls)
	}
}

func TestStaticSitePaidPlanRefusedAcrossRESTGraphQLAndMCP(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService(nil)
	if _, err := svc.Create(ctx, CreateRequest{
		Name:        "site",
		Type:        appv1alpha1.TypeStaticSite,
		Repo:        "https://github.com/acme/site",
		PublishPath: "dist",
	}); err != nil {
		t.Fatalf("Create static_site: %v", err)
	}

	// 1. REST PATCH /v1/services/{id} (dryRun=true and live)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, path := range []string{"/v1/services/site?dryRun=true", "/v1/services/site"} {
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(`{"serviceDetails":{"plan":"starter"}}`)))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "static_site") {
			t.Errorf("REST PATCH %s = %d: %s; want 400 naming static_site", path, rec.Code, rec.Body.String())
		}
	}

	// 2. REST POST /v1/services (nested serviceDetails.plan and top-level plan)
	for _, tc := range []struct {
		name string
		body string
	}{
		{
			name: "nested serviceDetails.plan",
			body: `{"name":"rest-nested","type":"static_site","repo":"https://github.com/acme/site","dryRun":true,"serviceDetails":{"publishPath":"dist","plan":"starter"}}`,
		},
		{
			name: "top-level plan",
			body: `{"name":"rest-top","type":"static_site","repo":"https://github.com/acme/site","plan":"starter","dryRun":true,"serviceDetails":{"publishPath":"dist"}}`,
		},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(tc.body)))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "static_site") {
			t.Errorf("REST POST %s = %d: %s; want 400 naming static_site", tc.name, rec.Code, rec.Body.String())
		}
	}

	// 3. GraphQL updateServicePlan and createService (dryRun=true and live)
	schema := mustSchema(t, svc)
	for _, query := range []string{
		`mutation { updateServicePlan(id: "site", plan: "starter", dryRun: true) { id type plan } }`,
		`mutation { updateServicePlan(id: "site", plan: "starter") { id type plan } }`,
		`mutation { createService(name: "gql-st", type: "static_site", repo: "https://github.com/acme/site", publishPath: "dist", plan: "starter", dryRun: true) { id type plan } }`,
		`mutation { createService(name: "gql-st", type: "static_site", repo: "https://github.com/acme/site", publishPath: "dist", plan: "starter") { id type plan } }`,
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "static_site") {
			t.Errorf("GraphQL %s = errors=%v data=%v; want error naming static_site", query, res.Errors, res.Data)
		}
	}

	// 4. MCP update_service (dryRun=true and live)
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()

	for _, dryRun := range []bool{true, false} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "update_service",
			Arguments: map[string]any{"serviceId": "site", "plan": "starter", "dryRun": dryRun},
		})
		if err != nil {
			t.Fatalf("MCP update_service(dryRun=%v): transport err: %v", dryRun, err)
		}
		if !res.IsError || !strings.Contains(mcpResultText(res), "static_site") {
			t.Errorf("MCP update_service(dryRun=%v) = isError=%v text=%q; want error naming static_site", dryRun, res.IsError, mcpResultText(res))
		}
	}

	// 5. Readback compatibility: a created static_site's GET payload (which
	// echoes serviceDetails.plan: "free") remains re-sendable to POST /v1/services.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/site", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/services/site = %d: %s", rec.Code, rec.Body.String())
	}
	var read map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &read); err != nil {
		t.Fatal(err)
	}
	clone := map[string]any{
		"name":           "site-clone",
		"type":           read["type"],
		"repo":           read["repo"],
		"branch":         read["branch"],
		"serviceDetails": read["serviceDetails"],
		"dryRun":         true,
	}
	body, err := json.Marshal(clone)
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(string(body))))
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("re-sending created static_site readback to POST /v1/services = %d: %s", rec.Code, rec.Body.String())
	}

	// Existing static site must remain untouched and no extra services created.
	if got := getApp(t, cl, "site").Spec.Tier; got != tiers.Compute.Default().ID {
		t.Errorf("site spec.tier = %q, want %q", got, tiers.Compute.Default().ID)
	}
	if n := countApps(t, cl); n != 1 {
		t.Errorf("unexpected extra App(s) written: got %d, want 1", n)
	}
}
