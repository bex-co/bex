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

// idle_ttl_validation_test.go pins the service-type and compute-plan policy for
// idleTTLSeconds (w34-routine/085): auto-sleep applies only to free web
// services (matching autoSleepEligible in the operator), so positive
// idleTTLSeconds values are refused with 400 across SetIdleTTL,
// ApplyServicePatch, REST, GraphQL, and MCP for non-web types and paid plans —
// including multi-field patches upgrading plan alongside idleTTLSeconds — while
// 0 stays accepted on every type and plan so any legacy stored value can always
// be cleared.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func idleTTLFixtureApp(name, svcType, tier string, idleTTL int32) *appv1alpha1.App {
	a := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: appv1alpha1.AppSpec{
			Type:           svcType,
			Tier:           tier,
			Image:          name + ":v1",
			Replicas:       1,
			IdleTTLSeconds: idleTTL,
		},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning},
	}
	switch svcType {
	case appv1alpha1.TypeStaticSite:
		a.Spec.Image = ""
		a.Spec.Repo = "https://github.com/acme/site"
		a.Spec.PublishPath = "dist"
	case appv1alpha1.TypeCronJob:
		a.Spec.Schedule = "0 * * * *"
		a.Spec.Command = "./run"
	}
	return a
}

func assertIdleTTLRefusal(t *testing.T, what string, err error, wantSubstr string) {
	t.Helper()
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("%s = %v, want core.ErrBadRequest", what, err)
	}
	if !strings.Contains(err.Error(), wantSubstr) {
		t.Errorf("%s error %q does not contain %q", what, err.Error(), wantSubstr)
	}
}

func TestIdleTTLValidationAcrossServiceTypesAndPlans(t *testing.T) {
	ctx := context.Background()
	i32 := func(v int32) *int32 { return &v }
	str := func(v string) *string { return &v }

	t.Run("free web service accepts positive and zero values", func(t *testing.T) {
		freeWeb := idleTTLFixtureApp("web-free", appv1alpha1.TypeWebService, "free", 0)
		untieredWeb := rendertest.KubectlApplied(idleTTLFixtureApp("web-untiered", "", "", 0))
		svc, cl := newService(nil, freeWeb, untieredWeb)

		for _, name := range []string{"web-free", "web-untiered"} {
			for _, ttl := range []int32{1, 120, MaxIdleTTLSeconds, 0} {
				v, err := svc.ApplyServicePatchDryRun(ctx, name, ServicePatch{IdleTTLSeconds: i32(ttl)})
				if err != nil || v.IdleTTLSeconds != ttl {
					t.Fatalf("ApplyServicePatchDryRun(%s, %d) = %d, %v; want %d, nil", name, ttl, v.IdleTTLSeconds, err, ttl)
				}
				v, err = svc.ApplyServicePatch(ctx, name, ServicePatch{IdleTTLSeconds: i32(ttl)})
				if err != nil || v.IdleTTLSeconds != ttl {
					t.Fatalf("ApplyServicePatch(%s, %d) = %d, %v; want %d, nil", name, ttl, v.IdleTTLSeconds, err, ttl)
				}
				if got := getApp(t, cl, name).Spec.IdleTTLSeconds; got != ttl {
					t.Fatalf("%s spec.idleTTLSeconds = %d, want %d", name, got, ttl)
				}
				v, err = svc.SetIdleTTL(ctx, name, ttl)
				if err != nil || v.IdleTTLSeconds != ttl {
					t.Fatalf("SetIdleTTL(%s, %d) = %d, %v; want %d, nil", name, ttl, v.IdleTTLSeconds, err, ttl)
				}
			}
		}
	})

	t.Run("non-web types and paid plans refuse positive values and allow clearing with zero", func(t *testing.T) {
		cases := []struct {
			name       string
			svcType    string
			tier       string
			wantSubstr string
		}{
			{"static", appv1alpha1.TypeStaticSite, "free", "static_site"},
			{"priv", appv1alpha1.TypePrivateService, "starter", "private_service"},
			{"worker", appv1alpha1.TypeBackgroundWorker, "starter", "background_worker"},
			{"cron", appv1alpha1.TypeCronJob, "starter", "cron_job"},
			{"paid-starter", appv1alpha1.TypeWebService, "starter", "paid services do not auto-sleep"},
			{"paid-pro", appv1alpha1.TypeWebService, "pro", "paid services do not auto-sleep"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				// Seed with a legacy stored value so we can verify both non-mutation
				// on refusal and clearing back to 0.
				svc, cl := newService(nil, idleTTLFixtureApp(tc.name, tc.svcType, tc.tier, 60))
				sink := &captureAuditSink{}
				svc.Audit = sink

				_, err := svc.SetIdleTTL(ctx, tc.name, 120)
				assertIdleTTLRefusal(t, "SetIdleTTL(120)", err, tc.wantSubstr)

				_, err = svc.ApplyServicePatch(ctx, tc.name, ServicePatch{IdleTTLSeconds: i32(120)})
				assertIdleTTLRefusal(t, "ApplyServicePatch(120)", err, tc.wantSubstr)

				_, err = svc.ApplyServicePatchDryRun(ctx, tc.name, ServicePatch{IdleTTLSeconds: i32(120)})
				assertIdleTTLRefusal(t, "ApplyServicePatchDryRun(120)", err, tc.wantSubstr)

				if got := getApp(t, cl, tc.name).Spec.IdleTTLSeconds; got != 60 {
					t.Fatalf("refused writes changed spec.idleTTLSeconds to %d, want 60", got)
				}
				if len(sink.events) != 0 {
					t.Fatalf("refused writes recorded audit events: %+v", sink.events)
				}

				// Range check still fires for out-of-range values.
				for _, bad := range []int32{-1, MaxIdleTTLSeconds + 1} {
					_, err := svc.SetIdleTTL(ctx, tc.name, bad)
					assertIdleTTLRefusal(t, "SetIdleTTL(out-of-range)", err, "0-")
				}

				// Clearing to 0 stays allowed across dryRun, ApplyServicePatch, and SetIdleTTL.
				v, err := svc.ApplyServicePatchDryRun(ctx, tc.name, ServicePatch{IdleTTLSeconds: i32(0)})
				if err != nil || v.IdleTTLSeconds != 0 {
					t.Fatalf("ApplyServicePatchDryRun(0) = %d, %v; want 0, nil", v.IdleTTLSeconds, err)
				}
				v, err = svc.ApplyServicePatch(ctx, tc.name, ServicePatch{IdleTTLSeconds: i32(0)})
				if err != nil || v.IdleTTLSeconds != 0 {
					t.Fatalf("ApplyServicePatch(0) = %d, %v; want 0, nil", v.IdleTTLSeconds, err)
				}
				if got := getApp(t, cl, tc.name).Spec.IdleTTLSeconds; got != 0 {
					t.Fatalf("clearing to 0 left spec.idleTTLSeconds = %d, want 0", got)
				}
				if _, err := svc.SetIdleTTL(ctx, tc.name, 0); err != nil {
					t.Fatalf("SetIdleTTL(0): %v", err)
				}
			})
		}
	})

	t.Run("multi-field patch combining plan and idleTTLSeconds validates against target plan", func(t *testing.T) {
		freeWeb := idleTTLFixtureApp("web-free", appv1alpha1.TypeWebService, "free", 90)
		paidWeb := idleTTLFixtureApp("web-paid", appv1alpha1.TypeWebService, "starter", 0)
		svc, cl := newService(nil, freeWeb, paidWeb)

		// Upgrading free -> starter + positive idleTTLSeconds is refused atomically.
		patchUpgrade := ServicePatch{Plan: str("starter"), IdleTTLSeconds: i32(120)}
		_, err := svc.ApplyServicePatchDryRun(ctx, "web-free", patchUpgrade)
		assertIdleTTLRefusal(t, "upgrade+idleTTL dryRun", err, "paid services do not auto-sleep")

		_, err = svc.ApplyServicePatch(ctx, "web-free", patchUpgrade)
		assertIdleTTLRefusal(t, "upgrade+idleTTL live", err, "paid services do not auto-sleep")

		afterRefusal := getApp(t, cl, "web-free")
		if afterRefusal.Spec.Tier != "free" || afterRefusal.Spec.IdleTTLSeconds != 90 {
			t.Fatalf("refused upgrade+idleTTL mutated web-free: tier=%q idleTTL=%d, want free/90",
				afterRefusal.Spec.Tier, afterRefusal.Spec.IdleTTLSeconds)
		}

		// Upgrading free -> starter while clearing idleTTLSeconds to 0 succeeds.
		v, err := svc.ApplyServicePatch(ctx, "web-free", ServicePatch{Plan: str("starter"), IdleTTLSeconds: i32(0)})
		if err != nil || v.Plan != "starter" || v.IdleTTLSeconds != 0 {
			t.Fatalf("upgrade+clear = plan=%q idleTTL=%d err=%v; want starter, 0, nil", v.Plan, v.IdleTTLSeconds, err)
		}

		// Downgrading starter -> free + positive idleTTLSeconds succeeds.
		patchDowngrade := ServicePatch{Plan: str("free"), IdleTTLSeconds: i32(120)}
		v, err = svc.ApplyServicePatchDryRun(ctx, "web-paid", patchDowngrade)
		if err != nil || v.Plan != "free" || v.IdleTTLSeconds != 120 {
			t.Fatalf("downgrade+idleTTL dryRun = plan=%q idleTTL=%d err=%v; want free, 120, nil", v.Plan, v.IdleTTLSeconds, err)
		}
		v, err = svc.ApplyServicePatch(ctx, "web-paid", patchDowngrade)
		if err != nil || v.Plan != "free" || v.IdleTTLSeconds != 120 {
			t.Fatalf("downgrade+idleTTL live = plan=%q idleTTL=%d err=%v; want free, 120, nil", v.Plan, v.IdleTTLSeconds, err)
		}
	})
}

func TestIdleTTLValidationAcrossRESTGraphQLAndMCP(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService(
		nil,
		idleTTLFixtureApp("site", appv1alpha1.TypeStaticSite, "free", 60),
		idleTTLFixtureApp("web-free", appv1alpha1.TypeWebService, "free", 0),
		idleTTLFixtureApp("web-paid", appv1alpha1.TypeWebService, "starter", 60),
	)

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := mustSchema(t, svc)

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

	// 1. REST PATCH: static_site, paid web_service, and free->starter+idleTTL are rejected with 400.
	restBad := []struct {
		name       string
		path       string
		body       string
		wantSubstr string
	}{
		{"static top-level dryRun", "/v1/services/site?dryRun=true", `{"idleTTLSeconds":120}`, "static_site"},
		{"static nested live", "/v1/services/site", `{"serviceDetails":{"idleTTLSeconds":120}}`, "static_site"},
		{"paid web dryRun", "/v1/services/web-paid?dryRun=true", `{"idleTTLSeconds":120}`, "paid services do not auto-sleep"},
		{"paid web live", "/v1/services/web-paid", `{"serviceDetails":{"idleTTLSeconds":120}}`, "paid services do not auto-sleep"},
		{"free upgrade+idleTTL dryRun", "/v1/services/web-free?dryRun=true", `{"idleTTLSeconds":120,"serviceDetails":{"plan":"starter"}}`, "paid services do not auto-sleep"},
		{"free upgrade+idleTTL live", "/v1/services/web-free", `{"idleTTLSeconds":120,"serviceDetails":{"plan":"starter"}}`, "paid services do not auto-sleep"},
	}
	for _, tc := range restBad {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, tc.path, strings.NewReader(tc.body)))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantSubstr) {
			t.Errorf("REST PATCH %s = %d: %s; want 400 containing %q", tc.name, rec.Code, rec.Body.String(), tc.wantSubstr)
		}
	}

	// 2. GraphQL setIdleTimeout: static_site and paid web_service are rejected.
	for _, tc := range []struct {
		query      string
		wantSubstr string
	}{
		{`mutation { setIdleTimeout(id: "site", idleTTLSeconds: 120) { id type idleTTLSeconds } }`, "static_site"},
		{`mutation { setIdleTimeout(id: "web-paid", idleTTLSeconds: 120) { id type idleTTLSeconds } }`, "paid services do not auto-sleep"},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.query})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, tc.wantSubstr) {
			t.Errorf("GraphQL %s = errors=%v data=%v; want error containing %q", tc.query, res.Errors, res.Data, tc.wantSubstr)
		}
	}

	// 3. MCP update_service: static_site, paid web_service, and free->starter+idleTTL are rejected.
	mcpBad := []struct {
		name       string
		args       map[string]any
		wantSubstr string
	}{
		{"static dryRun", map[string]any{"serviceId": "site", "idleTTLSeconds": 120, "dryRun": true}, "static_site"},
		{"static live", map[string]any{"serviceId": "site", "idleTTLSeconds": 120}, "static_site"},
		{"paid dryRun", map[string]any{"serviceId": "web-paid", "idleTTLSeconds": 120, "dryRun": true}, "paid services do not auto-sleep"},
		{"paid live", map[string]any{"serviceId": "web-paid", "idleTTLSeconds": 120}, "paid services do not auto-sleep"},
		{"free upgrade+idleTTL dryRun", map[string]any{"serviceId": "web-free", "plan": "starter", "idleTTLSeconds": 120, "dryRun": true}, "paid services do not auto-sleep"},
		{"free upgrade+idleTTL live", map[string]any{"serviceId": "web-free", "plan": "starter", "idleTTLSeconds": 120}, "paid services do not auto-sleep"},
	}
	for _, tc := range mcpBad {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_service", Arguments: tc.args})
		if err != nil {
			t.Fatalf("MCP %s transport err: %v", tc.name, err)
		}
		if !res.IsError || !strings.Contains(mcpResultText(res), tc.wantSubstr) {
			t.Errorf("MCP %s = isError=%v text=%q; want error containing %q", tc.name, res.IsError, mcpResultText(res), tc.wantSubstr)
		}
	}

	// None of the refused requests mutated any service.
	if got := getApp(t, cl, "site").Spec.IdleTTLSeconds; got != 60 {
		t.Fatalf("site spec.idleTTLSeconds = %d, want 60", got)
	}
	if got := getApp(t, cl, "web-paid").Spec.IdleTTLSeconds; got != 60 {
		t.Fatalf("web-paid spec.idleTTLSeconds = %d, want 60", got)
	}
	if got := getApp(t, cl, "web-free"); got.Spec.Tier != "free" || got.Spec.IdleTTLSeconds != 0 {
		t.Fatalf("web-free = tier=%q idleTTL=%d, want free/0", got.Spec.Tier, got.Spec.IdleTTLSeconds)
	}

	// 4. Positive controls: free web_service accepts 120, and clearing to 0 works across all three surfaces.
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_service",
		Arguments: map[string]any{"serviceId": "web-free", "idleTTLSeconds": 120},
	})
	if err != nil || res.IsError {
		t.Fatalf("MCP free web_service idleTTLSeconds=120 failed: err=%v isError=%v text=%q", err, res.IsError, mcpResultText(res))
	}
	if got := getApp(t, cl, "web-free").Spec.IdleTTLSeconds; got != 120 {
		t.Fatalf("web-free spec.idleTTLSeconds = %d, want 120", got)
	}

	// Clear legacy values to 0 on static_site (REST), web-paid (GraphQL), and web-free (MCP).
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/site", strings.NewReader(`{"idleTTLSeconds":0}`)))
	if rec.Code != http.StatusOK || getApp(t, cl, "site").Spec.IdleTTLSeconds != 0 {
		t.Fatalf("REST clear site idleTTLSeconds=0 = %d body=%s spec=%d", rec.Code, rec.Body.String(), getApp(t, cl, "site").Spec.IdleTTLSeconds)
	}

	gqlRes := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `mutation { setIdleTimeout(id: "web-paid", idleTTLSeconds: 0) { id idleTTLSeconds } }`,
	})
	if len(gqlRes.Errors) != 0 || getApp(t, cl, "web-paid").Spec.IdleTTLSeconds != 0 {
		t.Fatalf("GraphQL clear web-paid idleTTLSeconds=0 = errors=%v spec=%d", gqlRes.Errors, getApp(t, cl, "web-paid").Spec.IdleTTLSeconds)
	}

	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_service",
		Arguments: map[string]any{"serviceId": "site", "idleTTLSeconds": 0, "dryRun": true},
	})
	if err != nil || res.IsError {
		t.Fatalf("MCP clear site idleTTLSeconds=0 dryRun failed: err=%v isError=%v text=%q", err, res.IsError, mcpResultText(res))
	}
}
