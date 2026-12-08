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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type scalingBillingEnforced struct{}

func (scalingBillingEnforced) CheckBillingMutationAllowed(context.Context, string) error {
	return core.ErrBillingEnforced
}

func TestScaleDownDuringDunningSurfaceParity(t *testing.T) {
	app := sampleApp("web")
	app.Namespace = "tea-a"
	app.Labels = map[string]string{core.LabelTenant: app.Namespace, core.LabelServiceName: app.Name}
	app.Spec.Tier, app.Spec.Replicas = "starter", 5
	cl := fakeClient(app)
	h, srv := serverWith(t, &core.Base{
		Client: cl, Namespace: "default", Authz: allowAllChecker{},
		Workspace: fakeWorkspace{"client-1": app.Namespace},
		Billing:   scalingBillingEnforced{},
	}, Deps{})
	cs := mcpSessionAs(t, srv, "client-1")
	refusal := codedRefusal{status: http.StatusConflict, code: core.BillingErrorEnforced, msg: core.BillingEnforcedMessage}
	read := func(t *testing.T) appv1alpha1.App {
		t.Helper()
		var got appv1alpha1.App
		if err := cl.Get(t.Context(), client.ObjectKeyFromObject(app), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	const restScale = "/v1/services/web/scale"
	scaleBody := func(n int) string { return fmt.Sprintf(`{"numInstances":%d}`, n) }
	scaleQuery := func(n int) string {
		return fmt.Sprintf(`mutation { scaleService(id: "web", numInstances: %d) { replicas } }`, n)
	}
	args := func(n int) map[string]any { return map[string]any{"serviceId": "web", "numInstances": n} }
	for _, tc := range []struct {
		name   string
		down   int
		scale  func(t *testing.T, n int)
		refuse func(t *testing.T, n int)
	}{
		{"REST", 4, func(t *testing.T, n int) {
			got := do(t, h, http.MethodPost, restScale, testToken, scaleBody(n))
			if got.Code != http.StatusAccepted {
				t.Fatalf("scale: %d %s", got.Code, got.Body)
			}
		}, func(t *testing.T, n int) { refusal.onRenderREST(t, h, http.MethodPost, restScale, scaleBody(n)) }},
		{"GraphQL", 3, func(t *testing.T, n int) { gql(t, h, scaleQuery(n)) },
			func(t *testing.T, n int) { refusal.onGraphQL(t, h, scaleQuery(n)) }},
		{"MCP", 2, func(t *testing.T, n int) { callTool[map[string]any](t, cs, "scale_service", args(n)) },
			func(t *testing.T, n int) { refusal.onMCP(t, cs, "scale_service", args(n)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.scale(t, tc.down)
			after := read(t)
			if int(after.Spec.Replicas) != tc.down {
				t.Fatalf("running spec has %d replicas, want %d", after.Spec.Replicas, tc.down)
			}
			tc.scale(t, tc.down)
			tc.refuse(t, tc.down+1)
			got := read(t)
			if got.ResourceVersion != after.ResourceVersion || resourcemeta.UpdatedAt(&got) != resourcemeta.UpdatedAt(&after) {
				t.Fatalf("repeat or refused increase changed the App: rv %s → %s", after.ResourceVersion, got.ResourceVersion)
			}
		})
	}
}

func TestIdenticalAutoscalingSurfaceParity(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Tier = "starter"
	app.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{
		Enabled: true, MinReplicas: 1, MaxReplicas: 3, TargetCPUPercent: new(int32(60)),
	}
	resourcemeta.Touch(app, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	cl := fakeClient(app)
	h, srv := serverWith(t, &core.Base{Client: cl, Namespace: "default", Authz: allowAllChecker{}}, Deps{})
	cs := mcpSessionAs(t, srv, "user-x")
	var before appv1alpha1.App
	key := client.ObjectKeyFromObject(app)
	if err := cl.Get(t.Context(), key, &before); err != nil {
		t.Fatal(err)
	}
	const body = `{"enabled":true,"min":1,"max":3,"criteria":{"cpu":{"enabled":true,"percentage":60},"memory":{"enabled":false,"percentage":0}}}`
	for _, tc := range []struct {
		name  string
		write func(t *testing.T)
	}{
		{"REST", func(t *testing.T) {
			got := do(t, h, http.MethodPut, "/v1/services/web/autoscaling", testToken, body)
			if got.Code != http.StatusOK {
				t.Fatalf("set autoscaling: %d %s", got.Code, got.Body)
			}
		}},
		{"GraphQL", func(t *testing.T) {
			gql(t, h, `mutation { setAutoscaling(id: "web", minInstances: 1, maxInstances: 3, targetCPUPercent: 60) { enabled } }`)
		}},
		{"MCP", func(t *testing.T) {
			callTool[map[string]any](t, cs, "update_service", map[string]any{
				"serviceId": "web", "autoscaling": map[string]any{"minInstances": 1, "maxInstances": 3, "targetCPUPercent": 60},
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.write(t)
			var got appv1alpha1.App
			if err := cl.Get(t.Context(), key, &got); err != nil {
				t.Fatal(err)
			}
			if got.ResourceVersion != before.ResourceVersion || resourcemeta.UpdatedAt(&got) != resourcemeta.UpdatedAt(&before) {
				t.Fatalf("exact replay wrote the App: rv %s → %s, time %s → %s", before.ResourceVersion,
					got.ResourceVersion, resourcemeta.UpdatedAt(&before), resourcemeta.UpdatedAt(&got))
			}
		})
	}
}

func TestAutoscalingDisabledBodyRequiresAnEligibleService(t *testing.T) {
	const off = `{"enabled":false,"min":0,"max":1,"criteria":{"cpu":{"enabled":false,"percentage":0},"memory":{"enabled":false,"percentage":0}}}`
	for _, tc := range []struct {
		kind, source, details string
		staleEnabled          bool
	}{
		{appv1alpha1.TypeCronJob, `"image":{"imagePath":"nginx:1","ownerId":""}`, `"runtime":"image","schedule":"0 * * * *"`, true},
		{appv1alpha1.TypeStaticSite, `"repo":"https://github.com/acme/site"`, `"publishPath":"dist"`, false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			app := sampleApp("target")
			app.Namespace = "tea-a"
			app.Labels = map[string]string{core.LabelTenant: app.Namespace, core.LabelServiceName: app.Name}
			app.Spec.Type, app.Spec.Tier = tc.kind, "starter"
			app.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{Enabled: tc.staleEnabled, MinReplicas: 1, MaxReplicas: 2}
			cl := fakeClient(app)
			ws := fakeWorkspace{"client-1": app.Namespace}
			h, srv := serverWith(t, &core.Base{Client: cl, Namespace: "default", Authz: allowAllChecker{}, Workspace: ws}, Deps{})
			denied, _ := serverWith(t, &core.Base{Client: cl, Namespace: "default", Authz: &fakeChecker{allow: false}, Workspace: ws}, Deps{})
			create := fmt.Sprintf(`{"name":"new-service","type":%q,"ownerId":"tea-a",%s,"serviceDetails":{%s,"autoscaling":%s}}`, tc.kind, tc.source, tc.details, off)
			path := "/v1/services/target/autoscaling"
			check := func(t *testing.T, h http.Handler, method, path, body string, status int, want string) {
				t.Helper()
				got := do(t, h, method, path, testToken, body)
				if got.Code != status || !strings.Contains(got.Body.String(), want) {
					t.Fatalf("%s %s: %d %s, want HTTP %d containing %q", method, path, got.Code, got.Body, status, want)
				}
			}
			check(t, denied, http.MethodPost, "/v1/services", create, http.StatusForbidden, "")
			check(t, denied, http.MethodPut, path, off, http.StatusForbidden, "")
			check(t, h, http.MethodPut, "/v1/services/absent/autoscaling", off, http.StatusNotFound, "")
			check(t, h, http.MethodPost, "/v1/services", create, http.StatusBadRequest, tc.kind+" cannot use autoscaling")
			check(t, h, http.MethodPut, path, off, http.StatusBadRequest, tc.kind+" cannot use autoscaling")
			const enable = `mutation { setAutoscaling(id: "target", minInstances: 1, maxInstances: 3, targetCPUPercent: 60) { enabled } }`
			if _, errs, body := rawGraphQL(t, h, enable); len(errs) != 1 || !strings.Contains(body, tc.kind+" cannot use autoscaling") {
				t.Fatalf("GraphQL type refusal: %s", body)
			}
			typeRefusal := codedRefusal{msg: "bad request: a " + tc.kind + " cannot use autoscaling; autoscaling is supported on web services, private services and background workers"}
			typeRefusal.onMCP(t, mcpSessionAs(t, srv, "client-1"), "update_service", map[string]any{
				"serviceId": "target", "autoscaling": map[string]any{"minInstances": 1, "maxInstances": 3, "targetCPUPercent": 60},
			})
			for range 2 {
				check(t, h, http.MethodDelete, path, "", http.StatusNoContent, "")
			}
			var got appv1alpha1.App
			if err := cl.Get(t.Context(), client.ObjectKeyFromObject(app), &got); err != nil || got.Spec.Autoscaling != nil {
				t.Fatalf("DELETE did not clean stale settings: %v, %v", got.Spec.Autoscaling, err)
			}
		})
	}
	t.Run("eligible create", func(t *testing.T) {
		cl := fakeClient()
		ws := fakeWorkspace{"client-1": "tea-a"}
		h, _ := serverWith(t, &core.Base{Client: cl, Namespace: "default", Authz: allowAllChecker{}, Workspace: ws}, Deps{})
		body := `{"name":"web-new","type":"web_service","ownerId":"tea-a","image":{"imagePath":"nginx:1","ownerId":""},"serviceDetails":{"runtime":"image","plan":"starter","autoscaling":` + off + `}}`
		got := do(t, h, http.MethodPost, "/v1/services", testToken, body)
		if got.Code != http.StatusCreated || strings.Contains(got.Body.String(), `"autoscaling"`) {
			t.Fatalf("eligible create with a disabled policy: %d %s", got.Code, got.Body)
		}
	})
}

func TestAutoscaleTargetsSurfaceParity(t *testing.T) {
	for _, tc := range []struct {
		name, kind, servedTier string
		want                   int
	}{
		{name: "paid web", kind: appv1alpha1.TypeWebService, servedTier: "starter", want: 1},
		{name: "free with paid plan saved", kind: appv1alpha1.TypeWebService, servedTier: "free"},
		{name: "cron", kind: appv1alpha1.TypeCronJob, servedTier: "starter"},
		{name: "static", kind: appv1alpha1.TypeStaticSite},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleApp("target")
			app.Spec.Type, app.Spec.Tier, app.Status.ServedTier = tc.kind, "starter", tc.servedTier
			app.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{
				Enabled: true, TargetCPUPercent: new(int32(61)), TargetMemoryPercent: new(int32(77)),
			}
			h, srv := serverWith(t, &core.Base{Client: fakeClient(app), Namespace: "default", Authz: allowAllChecker{}}, Deps{})
			cs := mcpSessionAs(t, srv, "user-x")
			for _, metric := range []struct{ rest, graphql, mcp string }{
				{"cpu-target", "CPU_TARGET", "cpu_target"}, {"memory-target", "MEMORY_TARGET", "memory_target"},
			} {
				t.Run(metric.rest, func(t *testing.T) {
					got := do(t, h, http.MethodGet, "/v1/metrics/"+metric.rest+"?resource=target", testToken, "")
					var rest []json.RawMessage
					if err := json.Unmarshal(got.Body.Bytes(), &rest); got.Code != http.StatusOK || err != nil || rest == nil || len(rest) != tc.want {
						t.Fatalf("REST: %d %s, want %d series in an array", got.Code, got.Body, tc.want)
					}
					// metrics answers Render's MetricsResult, its series under series (w2/m852).
					q := fmt.Sprintf(`{ metrics(query: {name: %q, filters: [{field: "RESOURCE", values: ["target"]}]}) { series { unit } } }`, metric.graphql)
					gqlData := gql(t, h, q)
					answer, _ := gqlData["metrics"].(map[string]any)
					if series, ok := answer["series"].([]any); !ok || len(series) != tc.want {
						t.Fatalf("GraphQL: %v, want %d series in an array", gqlData, tc.want)
					}
					type metricsResponse struct {
						Metrics []struct {
							Data []json.RawMessage `json:"data"`
						} `json:"metrics"`
					}
					result := callTool[metricsResponse](t, cs, "get_metrics", map[string]any{
						"resourceId": "target", "metricTypes": []string{metric.mcp},
					})
					if len(result.Metrics) != 1 || result.Metrics[0].Data == nil || len(result.Metrics[0].Data) != tc.want {
						t.Fatalf("MCP: %+v, want %d series in an array", result, tc.want)
					}
				})
			}
		})
	}
}
