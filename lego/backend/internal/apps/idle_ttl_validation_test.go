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

// idle_ttl_validation_test.go pins w1/m1124: Render spins a Free web service
// down after a fixed 15 minutes without inbound traffic and has no field for
// the window, so bex refuses every idleTTLSeconds but 0 with one 400 on every
// type and plan, through SetIdleTTL, ApplyServicePatch (dry run included),
// REST PATCH, GraphQL setIdleTimeout and MCP update_service. 0 stays accepted
// everywhere, so a client echoing the value it read keeps working and a
// window an older bex stored can be cleared. A refusal changes nothing and
// records nothing.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// refusedIdleTTLs are windows the pre-m1124 Settings presets, API and range
// offered (15 minutes, an hour, the old 7-day ceiling), one second, and a
// negative value.
var refusedIdleTTLs = []int32{900, 3600, 7 * 24 * 60 * 60, 1, -1}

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

func assertIdleTTLRefusal(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("%s = %v, want core.ErrBadRequest", what, err)
	}
	if !strings.Contains(err.Error(), IdleTTLFixedMessage) {
		t.Errorf("%s error %q does not carry %q", what, err.Error(), IdleTTLFixedMessage)
	}
}

func TestIdleTTLIsFixedOnEveryServiceTypeAndPlan(t *testing.T) {
	ctx := context.Background()
	i32 := func(v int32) *int32 { return &v }
	str := func(v string) *string { return &v }

	cases := []struct {
		name    string
		svcType string
		tier    string
	}{
		{"web-free", appv1alpha1.TypeWebService, "free"},
		{"web-untiered", "", ""},
		{"web-starter", appv1alpha1.TypeWebService, "starter"},
		{"static", appv1alpha1.TypeStaticSite, "free"},
		{"priv", appv1alpha1.TypePrivateService, "starter"},
		{"worker", appv1alpha1.TypeBackgroundWorker, "starter"},
		{"cron", appv1alpha1.TypeCronJob, "starter"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Seed a window an older bex stored, so a refusal is seen not to
			// change it and 0 is seen to clear it.
			app := idleTTLFixtureApp(tc.name, tc.svcType, tc.tier, 60)
			if tc.svcType == "" {
				app = rendertest.KubectlApplied(app)
			}
			svc, cl := newService(nil, app)
			sink := &captureAuditSink{}
			svc.Audit = sink

			for _, ttl := range refusedIdleTTLs {
				_, err := svc.SetIdleTTL(ctx, tc.name, ttl)
				assertIdleTTLRefusal(t, "SetIdleTTL("+strconv.Itoa(int(ttl))+")", err)
				_, err = svc.ApplyServicePatch(ctx, tc.name, ServicePatch{IdleTTLSeconds: i32(ttl)})
				assertIdleTTLRefusal(t, "ApplyServicePatch("+strconv.Itoa(int(ttl))+")", err)
				_, err = svc.ApplyServicePatchDryRun(ctx, tc.name, ServicePatch{IdleTTLSeconds: i32(ttl)})
				assertIdleTTLRefusal(t, "ApplyServicePatchDryRun("+strconv.Itoa(int(ttl))+")", err)
			}
			if got := getApp(t, cl, tc.name).Spec.IdleTTLSeconds; got != 60 {
				t.Fatalf("refused writes changed spec.idleTTLSeconds to %d, want 60", got)
			}
			if len(sink.events) != 0 {
				t.Fatalf("refused writes recorded audit events: %+v", sink.events)
			}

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

	t.Run("a patch that also changes the plan is refused whole", func(t *testing.T) {
		svc, cl := newService(nil, idleTTLFixtureApp("web-free", appv1alpha1.TypeWebService, "free", 0))
		for _, plan := range []string{"starter", "free"} {
			_, err := svc.ApplyServicePatch(ctx, "web-free", ServicePatch{Plan: str(plan), IdleTTLSeconds: i32(120)})
			assertIdleTTLRefusal(t, "plan "+plan+" + idleTTLSeconds 120", err)
		}
		if got := getApp(t, cl, "web-free"); got.Spec.Tier != "free" || got.Spec.IdleTTLSeconds != 0 {
			t.Fatalf("refused patch mutated web-free: tier=%q idleTTL=%d, want free/0", got.Spec.Tier, got.Spec.IdleTTLSeconds)
		}
		v, err := svc.ApplyServicePatch(ctx, "web-free", ServicePatch{Plan: str("starter"), IdleTTLSeconds: i32(0)})
		if err != nil || v.Plan != "starter" || v.IdleTTLSeconds != 0 {
			t.Fatalf("plan starter + idleTTLSeconds 0 = plan=%q idleTTL=%d err=%v; want starter, 0, nil", v.Plan, v.IdleTTLSeconds, err)
		}
	})
}

// TestIdleTTLRefusalIsTheSameOnRESTGraphQLAndMCP is DoD 1 of w1/m1124: each
// surface answers a positive window with the same 400 message and accepts 0.
func TestIdleTTLRefusalIsTheSameOnRESTGraphQLAndMCP(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService(nil, idleTTLFixtureApp("web", appv1alpha1.TypeWebService, "free", 60))

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rest := validated(t, mux)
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

	for _, ttl := range []int32{900, 3600, 7 * 24 * 60 * 60} {
		n := strconv.Itoa(int(ttl))
		for _, body := range []string{`{"idleTTLSeconds":` + n + `}`, `{"serviceDetails":{"idleTTLSeconds":` + n + `}}`} {
			for _, path := range []string{"/v1/services/web", "/v1/services/web?dryRun=true"} {
				rec := httptest.NewRecorder()
				rest.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), IdleTTLFixedMessage) {
					t.Errorf("REST PATCH %s %s = %d: %s; want 400 with the fixed-window message", path, body, rec.Code, rec.Body.String())
				}
			}
		}

		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
			RequestString: `mutation { setIdleTimeout(id: "web", idleTTLSeconds: ` + n + `) { id } }`})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, IdleTTLFixedMessage) {
			t.Errorf("GraphQL setIdleTimeout(%s) = errors=%v; want the fixed-window message", n, res.Errors)
		}

		for _, dryRun := range []bool{false, true} {
			out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_service",
				Arguments: map[string]any{"serviceId": "web", "idleTTLSeconds": ttl, "dryRun": dryRun}})
			if err != nil {
				t.Fatalf("MCP update_service(%s) transport err: %v", n, err)
			}
			if !out.IsError || !strings.Contains(mcpResultText(out), IdleTTLFixedMessage) {
				t.Errorf("MCP update_service(%s, dryRun=%v) = isError=%v %q; want the fixed-window message", n, dryRun, out.IsError, mcpResultText(out))
			}
		}
	}
	if got := getApp(t, cl, "web").Spec.IdleTTLSeconds; got != 60 {
		t.Fatalf("refused requests changed spec.idleTTLSeconds to %d, want 60", got)
	}

	// 0 is accepted on each surface; the first one clears the stored 60.
	rec := httptest.NewRecorder()
	rest.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/web", strings.NewReader(`{"serviceDetails":{"idleTTLSeconds":0}}`)))
	if rec.Code != http.StatusOK || getApp(t, cl, "web").Spec.IdleTTLSeconds != 0 {
		t.Fatalf("REST PATCH idleTTLSeconds 0 = %d %s, spec %d", rec.Code, rec.Body.String(), getApp(t, cl, "web").Spec.IdleTTLSeconds)
	}
	gql := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `mutation { setIdleTimeout(id: "web", idleTTLSeconds: 0) { id idleTTLSeconds } }`})
	if len(gql.Errors) != 0 {
		t.Fatalf("GraphQL setIdleTimeout(0) = %v", gql.Errors)
	}
	if got := gql.Data.(map[string]any)["setIdleTimeout"].(map[string]any)["idleTTLSeconds"]; got != 0 {
		t.Fatalf("deprecated Service.idleTTLSeconds reads %v, want 0", got)
	}
	out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_service",
		Arguments: map[string]any{"serviceId": "web", "idleTTLSeconds": 0}})
	if err != nil || out.IsError {
		t.Fatalf("MCP update_service idleTTLSeconds 0 = err=%v isError=%v %q", err, out.IsError, mcpResultText(out))
	}
}
