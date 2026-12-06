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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func nonScalableApp(name, svcType string) *appv1alpha1.App {
	a := diskEligibleApp(name)
	a.Spec.Type = svcType
	return withCreateRequired(a)
}

// w6/m796: manual scaling applies only to web_service, private_service, and
// background_worker. REST POST /v1/services/{id}/scale, GraphQL scaleService,
// and MCP scale_service must refuse cron_job and static_site with a named 400
// before any store/CR write or instance_count_changed audit/webhook event —
// even for numInstances: 1.
func TestScaleRefusesNonScalableTypesAcrossSurfaces(t *testing.T) {
	for _, svcType := range []string{appv1alpha1.TypeCronJob, appv1alpha1.TypeStaticSite} {
		for _, count := range []int32{1, 3} {
			for _, surface := range []string{"REST", "GraphQL", "MCP"} {
				name := fmt.Sprintf("%s/n=%d/%s", svcType, count, surface)
				t.Run(name, func(t *testing.T) {
					app := nonScalableApp("target", svcType)
					svc, cl, st := newDiskService(app)
					sink := &captureAuditSink{}
					svc.Audit = sink
					before := getApp(t, cl, "target").DeepCopy()

					var msg string
					switch surface {
					case "REST":
						mux := http.NewServeMux()
						svc.RegisterREST(mux)
						rec := httptest.NewRecorder()
						body := fmt.Sprintf(`{"numInstances":%d}`, count)
						validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/target/scale", strings.NewReader(body)))
						if rec.Code != http.StatusBadRequest {
							t.Fatalf("status = %d body = %s, want 400", rec.Code, rec.Body.String())
						}
						msg = rec.Body.String()
					case "GraphQL":
						res := graphql.Do(graphql.Params{
							Schema:        blueprintSchema(t, svc),
							Context:       t.Context(),
							RequestString: fmt.Sprintf(`mutation { scaleService(id: "target", numInstances: %d) { id replicas } }`, count),
						})
						if len(res.Errors) != 1 {
							t.Fatalf("expected 1 GraphQL error, got %+v", res)
						}
						msg = res.Errors[0].Message
					case "MCP":
						msg = callAppsMCPError(t, svc, "scale_service", map[string]any{"serviceId": "target", "numInstances": count})
					}

					if !strings.Contains(msg, svcType) || !strings.Contains(msg, "cannot be scaled") {
						t.Fatalf("refusal %q must name %s and explain scaling is unsupported", msg, svcType)
					}
					if len(st.replicasCalls) != 0 {
						t.Fatalf("refused scale wrote %d store replica mutations, want 0", len(st.replicasCalls))
					}
					if after := getApp(t, cl, "target"); !reflect.DeepEqual(before, after) {
						t.Fatalf("refused scale mutated CR: before=%+v after=%+v", before.Spec, after.Spec)
					}
					if n := sink.countVerb(core.AuditVerbScale); n != 0 {
						t.Fatalf("refused scale recorded %d instance_count_changed rows, want 0", n)
					}
					if len(sink.events) != 0 {
						t.Fatalf("refused scale recorded %d audit rows (%+v), want 0", len(sink.events), sink.events)
					}
				})
			}
		}
	}
}

// w6/m796: a build_source carrier is doubly protected from manual scaling:
// service-scoped surfaces (REST/GraphQL/MCP) never resolve carriers (404), and
// even when resolved under core.WithBuildSources, Service.Scale refuses it with
// a named 400 and zero writes or instance_count_changed events.
func TestScaleRefusesBuildSourceCarrier(t *testing.T) {
	for _, count := range []int32{1, 3} {
		t.Run(fmt.Sprintf("WithBuildSources/n=%d", count), func(t *testing.T) {
			carrier := nonScalableApp("bds-carrier", appv1alpha1.TypeBuildSource)
			svc, cl, st := newDiskService(carrier)
			sink := &captureAuditSink{}
			svc.Audit = sink
			before := getApp(t, cl, "bds-carrier").DeepCopy()

			_, err := svc.Scale(core.WithBuildSources(t.Context()), "bds-carrier", count)
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("Scale(build_source, %d) = %v, want ErrBadRequest", count, err)
			}
			if !strings.Contains(err.Error(), appv1alpha1.TypeBuildSource) || !strings.Contains(err.Error(), "cannot be scaled") {
				t.Fatalf("error %q must name build_source", err.Error())
			}
			if len(st.replicasCalls) != 0 {
				t.Fatalf("refused scale wrote %d store replica mutations, want 0", len(st.replicasCalls))
			}
			if after := getApp(t, cl, "bds-carrier"); !reflect.DeepEqual(before, after) {
				t.Fatal("refused scale mutated build_source CR")
			}
			if n := sink.countVerb(core.AuditVerbScale); n != 0 || len(sink.events) != 0 {
				t.Fatalf("refused scale recorded audit events: %+v", sink.events)
			}
		})
	}

	// Service surfaces without WithBuildSources cannot reach the carrier at all.
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run("service-surface/"+surface, func(t *testing.T) {
			carrier := nonScalableApp("bds-carrier", appv1alpha1.TypeBuildSource)
			svc, cl, st := newDiskService(carrier)
			sink := &captureAuditSink{}
			svc.Audit = sink
			before := getApp(t, cl, "bds-carrier").DeepCopy()

			switch surface {
			case "REST":
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				rec := httptest.NewRecorder()
				validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/bds-carrier/scale", strings.NewReader(`{"numInstances":3}`)))
				if rec.Code != http.StatusNotFound {
					t.Fatalf("REST scale on carrier = %d %s, want 404", rec.Code, rec.Body.String())
				}
			case "GraphQL":
				res := graphql.Do(graphql.Params{
					Schema:        blueprintSchema(t, svc),
					Context:       t.Context(),
					RequestString: `mutation { scaleService(id: "bds-carrier", numInstances: 3) { id } }`,
				})
				if len(res.Errors) != 1 {
					t.Fatalf("GraphQL scale on carrier = %+v, want error", res)
				}
			case "MCP":
				_ = callAppsMCPError(t, svc, "scale_service", map[string]any{"serviceId": "bds-carrier", "numInstances": 3})
			}

			if len(st.replicasCalls) != 0 || !reflect.DeepEqual(before, getApp(t, cl, "bds-carrier")) || len(sink.events) != 0 {
				t.Fatalf("carrier scale had side effects: store=%d audit=%d", len(st.replicasCalls), len(sink.events))
			}
		})
	}
}

// w6/m796: authorization runs before the service-type gate so unauthorized
// callers receive 403 Forbidden rather than 400 Bad Request.
func TestScaleAuthorizesBeforeTypeRefusal(t *testing.T) {
	for _, svcType := range []string{appv1alpha1.TypeCronJob, appv1alpha1.TypeStaticSite, appv1alpha1.TypeBuildSource} {
		t.Run(svcType, func(t *testing.T) {
			app := nonScalableApp("target", svcType)
			svc, cl, st := newDiskService(app)
			svc.Authz = denyRelationChecker{deny: core.RelCanCreate}
			before := getApp(t, cl, "target").DeepCopy()

			ctx := t.Context()
			if svcType == appv1alpha1.TypeBuildSource {
				ctx = core.WithBuildSources(ctx)
			}
			_, err := svc.Scale(ctx, "target", 2)
			if !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("Scale(%s) without can_create = %v, want ErrForbidden", svcType, err)
			}
			if len(st.replicasCalls) != 0 || !reflect.DeepEqual(before, getApp(t, cl, "target")) {
				t.Fatal("denied scale wrote state")
			}
		})
	}
}

// w6/m796: scalable types — web_service (including empty legacy type),
// private_service, and background_worker — continue to scale normally.
func TestScaleAllowsScalableTypes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		svcType string
	}{
		{"empty-default-web", ""},
		{"web_service", appv1alpha1.TypeWebService},
		{"private_service", appv1alpha1.TypePrivateService},
		{"background_worker", appv1alpha1.TypeBackgroundWorker},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := diskEligibleApp("svc")
			app.Spec.Type = tc.svcType
			svc, cl, st := newDiskService(app)
			sink := &captureAuditSink{}
			svc.Audit = sink

			got, err := svc.Scale(t.Context(), "svc", 3)
			if err != nil {
				t.Fatalf("Scale(%q) = %v, want success", tc.svcType, err)
			}
			if got.Replicas != 3 || getApp(t, cl, "svc").Spec.Replicas != 3 {
				t.Fatalf("replicas = view:%d cr:%d, want 3", got.Replicas, getApp(t, cl, "svc").Spec.Replicas)
			}
			if len(st.replicasCalls) != 1 || sink.countVerb(core.AuditVerbScale) != 1 {
				t.Fatalf("store calls=%d scale events=%d, want 1 each", len(st.replicasCalls), sink.countVerb(core.AuditVerbScale))
			}
		})
	}
}

// w6/m796: explicit numInstances/replicas on create is refused for cron_job,
// static_site, and build_source across REST, GraphQL, MCP, and Blueprint, while
// omitting it creates cleanly and scalable types accept explicit counts.
func TestCreateRefusesExplicitInstanceCountOnNonScalableTypes(t *testing.T) {
	t.Run("REST", func(t *testing.T) {
		for _, tc := range []struct {
			svcType string
			body    func(numInstances string) string
		}{
			{
				svcType: appv1alpha1.TypeCronJob,
				body: func(ni string) string {
					return fmt.Sprintf(`{"name":"job","type":"cron_job","schedule":"0 * * * *","image":{"imagePath":"nginx:1"},"serviceDetails":{"plan":"starter"%s}}`, ni)
				},
			},
			{
				svcType: appv1alpha1.TypeStaticSite,
				body: func(ni string) string {
					return fmt.Sprintf(`{"name":"site","type":"static_site","repo":"https://github.com/acme/site","publishPath":"dist","serviceDetails":{%s}}`, strings.TrimPrefix(ni, ","))
				},
			},
		} {
			for _, n := range []int{1, 3} {
				for _, query := range []string{"", "?dryRun=true"} {
					svc, cl := newService(nil)
					mux := http.NewServeMux()
					svc.RegisterREST(mux)
					rec := httptest.NewRecorder()
					body := tc.body(fmt.Sprintf(`,"numInstances":%d`, n))
					validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services"+query, strings.NewReader(body)))
					if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.svcType) || !strings.Contains(rec.Body.String(), "cannot be scaled") {
						t.Errorf("REST create %s numInstances=%d%s => %d %s, want 400 naming %s", tc.svcType, n, query, rec.Code, rec.Body.String(), tc.svcType)
					}
					if got := countApps(t, cl); got != 0 {
						t.Errorf("REST refused create %s wrote %d apps", tc.svcType, got)
					}
				}
			}
			// Omitted numInstances still creates cleanly.
			svc, cl := newService(nil)
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(tc.body(""))))
			if rec.Code != http.StatusCreated || countApps(t, cl) != 1 {
				t.Errorf("REST create %s without numInstances => %d %s (apps=%d), want 201", tc.svcType, rec.Code, rec.Body.String(), countApps(t, cl))
			}
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		for _, tc := range []struct {
			svcType string
			base    string
		}{
			{appv1alpha1.TypeCronJob, `name: "job", type: "cron_job", schedule: "0 * * * *", image: "nginx:1", plan: "starter"`},
			{appv1alpha1.TypeStaticSite, `name: "site", type: "static_site", repo: "https://github.com/acme/site", publishPath: "dist"`},
		} {
			for _, n := range []int{1, 3} {
				svc, cl := newService(nil)
				q := fmt.Sprintf(`mutation { createService(%s, replicas: %d) { name } }`, tc.base, n)
				res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: context.Background(), RequestString: q})
				if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, tc.svcType) || !strings.Contains(res.Errors[0].Message, "cannot be scaled") {
					t.Errorf("GraphQL createService %s replicas=%d => %+v, want error naming %s", tc.svcType, n, res.Errors, tc.svcType)
				}
				if got := countApps(t, cl); got != 0 {
					t.Errorf("GraphQL refused create %s wrote %d apps", tc.svcType, got)
				}
			}
			// Omitted replicas still creates cleanly.
			svc, cl := newService(nil)
			q := fmt.Sprintf(`mutation { createService(%s) { name } }`, tc.base)
			res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: context.Background(), RequestString: q})
			if len(res.Errors) != 0 || countApps(t, cl) != 1 {
				t.Errorf("GraphQL createService %s without replicas => %+v (apps=%d), want success", tc.svcType, res.Errors, countApps(t, cl))
			}
		}
	})

	t.Run("MCP", func(t *testing.T) {
		for _, tc := range []struct {
			svcType string
			args    map[string]any
		}{
			{appv1alpha1.TypeCronJob, map[string]any{"name": "job", "type": "cron_job", "image": "nginx:1", "runtime": "image", "plan": "starter", "replicas": 1}},
			{appv1alpha1.TypeStaticSite, map[string]any{"name": "site", "type": "static_site", "repo": "https://github.com/acme/site", "runtime": "node", "replicas": 2}},
		} {
			svc, cl := newService(nil)
			msg := callAppsMCPError(t, svc, "create_web_service", tc.args)
			if !strings.Contains(msg, tc.svcType) || !strings.Contains(msg, "cannot be scaled") {
				t.Errorf("MCP create_web_service %s => %q, want refusal naming %s", tc.svcType, msg, tc.svcType)
			}
			if got := countApps(t, cl); got != 0 {
				t.Errorf("MCP refused create %s wrote %d apps", tc.svcType, got)
			}
		}
		// Dedicated MCP create tools omit replicas and keep working cleanly.
		svc, cl := newService(nil)
		if res := callMCPTool(t, svc, "create_cron_job", map[string]any{"name": "job", "schedule": "0 * * * *", "image": "nginx:1", "runtime": "image", "plan": "starter"}); res.IsError {
			t.Errorf("create_cron_job => %s", mcpResultText(res))
		}
		if res := callMCPTool(t, svc, "create_static_site", map[string]any{"name": "site", "repo": "https://github.com/acme/site", "publishPath": "dist"}); res.IsError {
			t.Errorf("create_static_site => %s", mcpResultText(res))
		}
		if got := countApps(t, cl); got != 2 {
			t.Errorf("MCP omitted-replica creates wrote %d apps, want 2", got)
		}
	})

	t.Run("Blueprint", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			manifest string
			clean    string
		}{
			{
				name:     "cron",
				manifest: "services:\n  - type: cron\n    name: job\n    runtime: image\n    image:\n      url: docker.io/library/nginx:1.27-alpine\n    plan: starter\n    schedule: '0 * * * *'\n    numInstances: 2\n",
				clean:    "services:\n  - type: cron\n    name: job\n    runtime: image\n    image:\n      url: docker.io/library/nginx:1.27-alpine\n    plan: starter\n    schedule: '0 * * * *'\n",
			},
			{
				name:     "static",
				manifest: "services:\n  - type: web\n    name: site\n    runtime: static\n    repo: https://github.com/acme/site\n    staticPublishPath: dist\n    numInstances: 2\n",
				clean:    "services:\n  - type: web\n    name: site\n    runtime: static\n    repo: https://github.com/acme/site\n    staticPublishPath: dist\n",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc, cl := newService(nil)
				val, err := svc.ValidateBlueprint(t.Context(), "", tc.manifest, "")
				if err != nil || val.Valid || len(val.Errors) == 0 {
					t.Fatalf("ValidateBlueprint(%s with numInstances) = %+v, %v; want invalid", tc.name, val, err)
				}
				if _, err := svc.DeployStack(t.Context(), DeployRequest{Manifest: tc.manifest}); !errors.Is(err, core.ErrBadRequest) {
					t.Fatalf("DeployStack(%s with numInstances) = %v, want ErrBadRequest", tc.name, err)
				}
				if got := countApps(t, cl); got != 0 {
					t.Fatalf("refused Blueprint deploy created %d apps", got)
				}
				// Omitting numInstances deploys cleanly.
				if _, err := svc.DeployStack(t.Context(), DeployRequest{Manifest: tc.clean}); err != nil {
					t.Fatalf("DeployStack(%s without numInstances) = %v, want success", tc.name, err)
				}
				if got := countApps(t, cl); got != 1 {
					t.Fatalf("clean Blueprint deploy created %d apps, want 1", got)
				}
			})
		}
		if got := blueprintErrorField(refuseScaleType(appv1alpha1.TypeCronJob).Error()); got != ".numInstances" {
			t.Errorf("blueprintErrorField(refuseScaleType) = %q, want .numInstances", got)
		}
	})

	t.Run("build_source", func(t *testing.T) {
		if err := validateTypeSpecificCreate(appv1alpha1.TypeBuildSource, CreateRequest{Replicas: 1}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), appv1alpha1.TypeBuildSource) {
			t.Errorf("validateTypeSpecificCreate(build_source, Replicas:1) = %v, want 400 naming build_source", err)
		}
		if err := validateTypeSpecificCreate(appv1alpha1.TypeBuildSource, CreateRequest{}); err != nil {
			t.Errorf("validateTypeSpecificCreate(build_source, omitted) = %v, want nil", err)
		}
		carrierReq := CreateRequest{
			Name:        "bds-1",
			Type:        appv1alpha1.TypeBackgroundWorker,
			Image:       "nginx:1",
			Plan:        "starter",
			Replicas:    1,
			buildSource: &buildSourceCreate{id: "bds-1", name: "shared"},
		}
		if _, err := specFromCreate(carrierReq); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), appv1alpha1.TypeBuildSource) {
			t.Errorf("specFromCreate(carrier, Replicas:1) = %v, want 400 naming build_source", err)
		}
		carrierReq.Replicas = 0
		if _, err := specFromCreate(carrierReq); err != nil {
			t.Errorf("specFromCreate(carrier, omitted) = %v, want nil", err)
		}
	})

	t.Run("scalable-types-allow-explicit-replicas", func(t *testing.T) {
		for _, svcType := range []string{"", appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker} {
			spec, err := specFromCreate(CreateRequest{
				Name:     "svc",
				Type:     svcType,
				Image:    "nginx:1",
				Plan:     "starter",
				Replicas: 2,
			})
			if err != nil {
				t.Errorf("specFromCreate(%q, Replicas:2) = %v, want nil", svcType, err)
				continue
			}
			if spec.Replicas != 2 {
				t.Errorf("specFromCreate(%q, Replicas:2) replicas = %d, want 2", svcType, spec.Replicas)
			}
		}
	})
}
