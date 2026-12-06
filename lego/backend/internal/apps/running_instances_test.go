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
	"net/http"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestRunningInstancesGraphQLAndRESTParity(t *testing.T) {
	now := metav1.NewTime(time.Now().UTC())
	for _, tc := range []struct {
		name           string
		app            *appv1alpha1.App
		wantRunning    *int
		wantReplicas   int
		wantRESTNumIns *int // nil means numInstances absent on REST/MCP
	}{
		{
			name: "autoscaled web_service reports live runningReplicas on GraphQL while REST/MCP stay spec.replicas",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Type:     appv1alpha1.TypeWebService,
					Image:    "nginx:1",
					Replicas: 1,
					Tier:     "starter",
					Autoscaling: &appv1alpha1.AutoscalingSpec{
						Enabled: true, MinReplicas: 1, MaxReplicas: 6, TargetCPUPercent: new(int32(60)),
					},
				},
				Status: appv1alpha1.AppStatus{
					Phase:           appv1alpha1.PhaseRunning,
					ActiveRevision:  "rev-1",
					RunningReplicas: new(int32(4)),
				},
			},
			wantRunning:    new(4),
			wantReplicas:   1,
			wantRESTNumIns: new(1),
		},
		{
			name: "manually scaled service reports status.runningReplicas",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypePrivateService, Image: "nginx:1", Replicas: 3, Tier: "starter"},
				Status: appv1alpha1.AppStatus{
					Phase:           appv1alpha1.PhaseRunning,
					ActiveRevision:  "rev-1",
					RunningReplicas: new(int32(3)),
				},
			},
			wantRunning:    new(3),
			wantReplicas:   3,
			wantRESTNumIns: new(3),
		},
		{
			name: "pre-rollout autoscaled CR without status.runningReplicas falls back to autoscale-replicas annotation",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "web",
					Namespace:   "default",
					Annotations: map[string]string{appv1alpha1.AnnotationAutoscaleReplicas: "5"},
				},
				Spec: appv1alpha1.AppSpec{
					Type:     appv1alpha1.TypeWebService,
					Image:    "nginx:1",
					Replicas: 1,
					Tier:     "starter",
					Autoscaling: &appv1alpha1.AutoscalingSpec{
						Enabled: true, MinReplicas: 1, MaxReplicas: 8, TargetCPUPercent: new(int32(60)),
					},
				},
				Status: appv1alpha1.AppStatus{
					Phase:          appv1alpha1.PhaseRunning,
					ActiveRevision: "rev-1",
				},
			},
			wantRunning:    new(5),
			wantReplicas:   1,
			wantRESTNumIns: new(1),
		},
		{
			name: "pre-rollout autoscaled CR with invalid autoscale-replicas annotation falls back to spec.replicas",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "web",
					Namespace:   "default",
					Annotations: map[string]string{appv1alpha1.AnnotationAutoscaleReplicas: "0"},
				},
				Spec: appv1alpha1.AppSpec{
					Type:     appv1alpha1.TypeWebService,
					Image:    "nginx:1",
					Replicas: 2,
					Tier:     "starter",
					Autoscaling: &appv1alpha1.AutoscalingSpec{
						Enabled: true, MinReplicas: 1, MaxReplicas: 8, TargetCPUPercent: new(int32(60)),
					},
				},
				Status: appv1alpha1.AppStatus{
					Phase:          appv1alpha1.PhaseRunning,
					ActiveRevision: "rev-1",
				},
			},
			wantRunning:    new(2),
			wantReplicas:   2,
			wantRESTNumIns: new(2),
		},
		{
			name: "pre-rollout CR with autoscaling disabled ignores stale autoscale-replicas annotation",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "web",
					Namespace:   "default",
					Annotations: map[string]string{appv1alpha1.AnnotationAutoscaleReplicas: "5"},
				},
				Spec: appv1alpha1.AppSpec{
					Type:     appv1alpha1.TypeBackgroundWorker,
					Image:    "busybox:1",
					Replicas: 2,
					Tier:     "starter",
				},
				Status: appv1alpha1.AppStatus{
					Phase:          appv1alpha1.PhaseRunning,
					ActiveRevision: "rev-1",
				},
			},
			wantRunning:    new(2),
			wantReplicas:   2,
			wantRESTNumIns: new(2),
		},
		{
			name: "suspended service reports 0 runningInstances",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Replicas: 2, Suspended: true},
				Status: appv1alpha1.AppStatus{
					Phase:           appv1alpha1.PhaseHibernated,
					ActiveRevision:  "rev-1",
					RunningReplicas: new(int32(2)), // stale value must still read 0 when suspended
				},
			},
			wantRunning:    new(0),
			wantReplicas:   2,
			wantRESTNumIns: new(2),
		},
		{
			name: "hibernated free service reports 0 runningInstances",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Replicas: 1, Tier: "free"},
				Status: appv1alpha1.AppStatus{
					Phase:          appv1alpha1.PhaseHibernated,
					ActiveRevision: "rev-1",
				},
			},
			wantRunning:    new(0),
			wantReplicas:   1,
			wantRESTNumIns: new(1),
		},
		{
			name: "never-served service reports 0 runningInstances",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Replicas: 2, Tier: "starter"},
				Status: appv1alpha1.AppStatus{
					Phase: appv1alpha1.PhaseBuilding,
				},
			},
			wantRunning:    new(0),
			wantReplicas:   2,
			wantRESTNumIns: new(2),
		},
		{
			name: "deleting service reports 0 runningInstances",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", DeletionTimestamp: &now, Finalizers: []string{"test"}},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Replicas: 2, Tier: "starter"},
				Status: appv1alpha1.AppStatus{
					Phase:           appv1alpha1.PhaseRunning,
					ActiveRevision:  "rev-1",
					RunningReplicas: new(int32(4)),
				},
			},
			wantRunning:  new(0),
			wantReplicas: 2,
		},
		{
			name: "live service with 0 ready pods reports 0 runningInstances",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Replicas: 2, Tier: "starter"},
				Status: appv1alpha1.AppStatus{
					Phase:           appv1alpha1.PhaseRunning,
					ActiveRevision:  "rev-1",
					RunningReplicas: new(int32(0)),
				},
			},
			wantRunning:    new(0),
			wantReplicas:   2,
			wantRESTNumIns: new(2),
		},
		{
			name: "static_site reports null runningInstances",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, PublishPath: "dist"},
				Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ActiveRevision: "rev-1"},
			},
			wantRunning:  nil,
			wantReplicas: 0,
		},
		{
			name: "cron_job reports null runningInstances",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: "busybox:1", Schedule: "0 * * * *"},
				Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ActiveRevision: "rev-1"},
			},
			wantRunning:  nil,
			wantReplicas: 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService(nil, tc.app)

			// Deleting CRs are hidden by Get/List; verify the view projection directly.
			if !tc.app.DeletionTimestamp.IsZero() {
				v := svc.view(tc.app)
				if v.RunningInstances == nil || int(*v.RunningInstances) != *tc.wantRunning {
					t.Fatalf("view.RunningInstances = %v, want %d", v.RunningInstances, *tc.wantRunning)
				}
				return
			}

			// GraphQL server(id) and services both expose runningInstances and replicas.
			res := graphql.Do(graphql.Params{
				Schema:  mustSchema(t, svc),
				Context: context.Background(),
				RequestString: `query {
					server(id: "web") {
						replicas
						runningInstances
					}
					services {
						replicas
						runningInstances
					}
				}`,
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL errors: %v", res.Errors)
			}
			raw, err := json.Marshal(res.Data)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Server struct {
					Replicas         int  `json:"replicas"`
					RunningInstances *int `json:"runningInstances"`
				} `json:"server"`
				Services []struct {
					Replicas         int  `json:"replicas"`
					RunningInstances *int `json:"runningInstances"`
				} `json:"services"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			assertPtrInt := func(label string, actual, want *int) {
				t.Helper()
				if want == nil {
					if actual != nil {
						t.Fatalf("%s = %d, want null", label, *actual)
					}
					return
				}
				if actual == nil || *actual != *want {
					t.Fatalf("%s = %v, want %d", label, actual, *want)
				}
			}
			if got.Server.Replicas != tc.wantReplicas {
				t.Fatalf("GraphQL server.replicas = %d, want %d", got.Server.Replicas, tc.wantReplicas)
			}
			assertPtrInt("GraphQL server.runningInstances", got.Server.RunningInstances, tc.wantRunning)
			if len(got.Services) != 1 {
				t.Fatalf("GraphQL services len = %d, want 1", len(got.Services))
			}
			assertPtrInt("GraphQL services[0].runningInstances", got.Services[0].RunningInstances, tc.wantRunning)

			// REST GET /v1/services/{id} and GET /v1/services keep serviceDetails.numInstances == spec.replicas
			// and never leak runningInstances.
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := restDo(t, mux, http.MethodGet, "/v1/services/web", "")
			if rec.Code != http.StatusOK {
				t.Fatalf("REST GET /v1/services/web => %d: %s", rec.Code, rec.Body)
			}
			var restBody map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &restBody); err != nil {
				t.Fatal(err)
			}
			if _, leaked := restBody["runningInstances"]; leaked {
				t.Fatal("REST service leaked runningInstances at top level")
			}
			details, _ := restBody["serviceDetails"].(map[string]any)
			if _, leaked := details["runningInstances"]; leaked {
				t.Fatal("REST serviceDetails leaked runningInstances")
			}
			if tc.wantRESTNumIns == nil {
				if _, exists := details["numInstances"]; exists {
					t.Fatalf("REST serviceDetails.numInstances = %v, want absent", details["numInstances"])
				}
			} else if num, ok := details["numInstances"].(float64); !ok || int(num) != *tc.wantRESTNumIns {
				t.Fatalf("REST serviceDetails.numInstances = %v, want %d", details["numInstances"], *tc.wantRESTNumIns)
			}

			// REST list /v1/services matches the same Render contract.
			listRec := restDo(t, mux, http.MethodGet, "/v1/services", "")
			if listRec.Code != http.StatusOK {
				t.Fatalf("REST GET /v1/services => %d: %s", listRec.Code, listRec.Body)
			}
			var listItems []map[string]any
			if err := json.Unmarshal(listRec.Body.Bytes(), &listItems); err != nil {
				t.Fatal(err)
			}
			if len(listItems) != 1 {
				t.Fatalf("REST list len = %d, want 1", len(listItems))
			}
			itemSvc, _ := listItems[0]["service"].(map[string]any)
			if _, leaked := itemSvc["runningInstances"]; leaked {
				t.Fatal("REST list service leaked runningInstances")
			}

			// MCP get_service and list_services match REST: numInstances == spec.replicas and no runningInstances.
			handler := svc.serviceTool(svc.Get)
			_, mcpSvc, err := handler(context.Background(), nil, serviceArgs{ServiceID: "web"})
			if err != nil {
				t.Fatalf("MCP get_service: %v", err)
			}
			if _, leaked := mcpSvc.ServiceDetails["runningInstances"]; leaked {
				t.Fatal("MCP get_service leaked runningInstances")
			}
			if tc.wantRESTNumIns == nil {
				if _, exists := mcpSvc.ServiceDetails["numInstances"]; exists {
					t.Fatalf("MCP serviceDetails.numInstances = %v, want absent", mcpSvc.ServiceDetails["numInstances"])
				}
			} else if mcpSvc.ServiceDetails["numInstances"] != *tc.wantRESTNumIns {
				t.Fatalf("MCP serviceDetails.numInstances = %v, want %d", mcpSvc.ServiceDetails["numInstances"], *tc.wantRESTNumIns)
			}

			// Verify REST PATCH /v1/services/{id} and MCP list_services on the autoscaled case.
			if tc.app.Spec.Autoscaling != nil && tc.app.Spec.Autoscaling.Enabled && tc.app.Status.RunningReplicas != nil {
				patchRec := restDo(t, mux, http.MethodPatch, "/v1/services/web", `{"name":"web-renamed"}`)
				if patchRec.Code != http.StatusOK {
					t.Fatalf("REST PATCH /v1/services/web => %d: %s", patchRec.Code, patchRec.Body)
				}
				var patchBody map[string]any
				if err := json.Unmarshal(patchRec.Body.Bytes(), &patchBody); err != nil {
					t.Fatal(err)
				}
				if _, leaked := patchBody["runningInstances"]; leaked {
					t.Fatal("REST PATCH leaked runningInstances at top level")
				}
				patchDetails, _ := patchBody["serviceDetails"].(map[string]any)
				if _, leaked := patchDetails["runningInstances"]; leaked {
					t.Fatal("REST PATCH serviceDetails leaked runningInstances")
				}
				if num, ok := patchDetails["numInstances"].(float64); !ok || int(num) != *tc.wantRESTNumIns {
					t.Fatalf("REST PATCH serviceDetails.numInstances = %v, want %d", patchDetails["numInstances"], *tc.wantRESTNumIns)
				}

				listApps, err := svc.List(context.Background(), "")
				if err != nil {
					t.Fatalf("svc.List: %v", err)
				}
				mcpList := svc.mcpServices(context.Background(), listApps)
				if len(mcpList) != 1 {
					t.Fatalf("MCP list_services len = %d, want 1", len(mcpList))
				}
				if _, leaked := mcpList[0].ServiceDetails["runningInstances"]; leaked {
					t.Fatal("MCP list_services leaked runningInstances")
				}
				if mcpList[0].ServiceDetails["numInstances"] != *tc.wantRESTNumIns {
					t.Fatalf("MCP list_services numInstances = %v, want %d", mcpList[0].ServiceDetails["numInstances"], *tc.wantRESTNumIns)
				}
			}
		})
	}
}
