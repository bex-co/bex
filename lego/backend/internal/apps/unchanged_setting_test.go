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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/130 and 133: a port or a publish path set to the value the
// service already has changes nothing, so it writes nothing, records nothing
// and opens no deploy, whether the dashboard's GraphQL save (which deploys a
// change) or Render's Update Service over REST or MCP (which saves one for the
// next deploy) sends it. A changed value still deploys or is saved.
func TestSettingAPortOrPublishPathToItsValueChangesNothing(t *testing.T) {
	managed := func(a *appv1alpha1.App) *appv1alpha1.App {
		a.Labels = map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web"}
		a.Generation = 4
		return a
	}
	webOn := func(port int32, mode string) func() *appv1alpha1.App {
		return func() *appv1alpha1.App {
			a := managed(portApp("web", appv1alpha1.TypeWebService, port))
			a.Spec.PortMode = mode
			return a
		}
	}
	cases := []struct {
		name           string
		app            func() *appv1alpha1.App
		field, verb    string
		same, changed  any
		changedApplies func(appv1alpha1.AppSpec) bool
	}{{
		// The changed value is the default port, which the old guard read as
		// clearing an unset port and so never saved.
		name: "a configured port", app: webOn(8080, ""), field: "port", verb: core.AuditVerbSetPort,
		same: 8080, changed: appv1alpha1.DefaultPort,
		changedApplies: func(s appv1alpha1.AppSpec) bool { return s.Port == appv1alpha1.DefaultPort },
	}, {
		name: "the default port", app: webOn(0, ""), field: "port", verb: core.AuditVerbSetPort,
		same: appv1alpha1.DefaultPort, changed: 8080,
		changedApplies: func(s appv1alpha1.AppSpec) bool { return s.Port == 8080 },
	}, {
		name: "a web image's selected port", app: webOn(3001, appv1alpha1.PortModeWebImageConfiguredV1), field: "port", verb: core.AuditVerbSetPort,
		same: 3001, changed: 0,
		changedApplies: func(s appv1alpha1.AppSpec) bool { return s.PortMode == appv1alpha1.PortModeWebImageV1 },
	}, {
		// Selecting the port the image already serves still pins it.
		name: "a web image's own port", app: webOn(appv1alpha1.DefaultPort, appv1alpha1.PortModeWebImageV1), field: "port", verb: core.AuditVerbSetPort,
		same: 0, changed: appv1alpha1.DefaultPort,
		changedApplies: func(s appv1alpha1.AppSpec) bool { return s.PortMode == appv1alpha1.PortModeWebImageConfiguredV1 },
	}, {
		name: "a publish path", app: func() *appv1alpha1.App { return managed(sampleStaticApp("web")) }, field: "publishPath", verb: core.AuditVerbSetPublishPath,
		same: " dist ", changed: "build",
		changedApplies: func(s appv1alpha1.AppSpec) bool { return s.PublishPath == "build" },
	}}

	surfaces := []struct {
		name string
		// deploys reports whether the surface deploys a change at once.
		deploys bool
		set     func(t *testing.T, svc *Service, field string, value any)
	}{{
		name: "GraphQL", deploys: true,
		set: func(t *testing.T, svc *Service, field string, value any) {
			t.Helper()
			mutation := map[string]string{"port": "setPort", "publishPath": "setPublishPath"}[field]
			literal, _ := json.Marshal(value)
			res := graphql.Do(graphql.Params{
				Schema: mustSchema(t, svc), Context: context.Background(),
				RequestString: fmt.Sprintf(`mutation { %s(id: "web", %s: %s) { id } }`, mutation, field, literal),
			})
			if len(res.Errors) > 0 {
				t.Fatalf("%s(%s) errors: %v", mutation, literal, res.Errors)
			}
		},
	}, {
		name: "REST",
		set: func(t *testing.T, svc *Service, field string, value any) {
			t.Helper()
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			body, _ := json.Marshal(map[string]any{"serviceDetails": map[string]any{field: value}})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPatch, "/v1/services/web", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			validated(t, mux).ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("PATCH %s = %d %s", body, rec.Code, rec.Body.String())
			}
		},
	}, {
		name: "MCP",
		set: func(t *testing.T, svc *Service, field string, value any) {
			t.Helper()
			call, cleanup := appsMCPClient(t, svc)
			defer cleanup()
			call("update_service", map[string]any{"serviceId": "web", field: value})
		},
	}}

	for _, tc := range cases {
		for _, surface := range surfaces {
			t.Run(tc.name+"/"+surface.name, func(t *testing.T) {
				st := &recordingStore{}
				sink := &captureAuditSink{}
				svc, cl := newService(st, tc.app())
				svc.Audit = sink
				before := getApp(t, cl, "web")

				surface.set(t, svc, tc.field, tc.same)
				after := getApp(t, cl, "web")
				if after.ResourceVersion != before.ResourceVersion {
					t.Errorf("the unchanged %s wrote the service: spec %+v, annotations %v", tc.field, after.Spec, after.Annotations)
				}
				if len(st.deployCalls) != 0 || len(st.portCalls) != 0 {
					t.Errorf("the unchanged %s opened deploys %+v and stored ports %+v, want none", tc.field, st.deployCalls, st.portCalls)
				}
				if n := sink.countVerb(tc.verb); n != 0 {
					t.Errorf("the unchanged %s recorded %d %s events, want none", tc.field, n, tc.verb)
				}

				surface.set(t, svc, tc.field, tc.changed)
				after = getApp(t, cl, "web")
				if !tc.changedApplies(after.Spec) || after.Spec.RestartedAt == before.Spec.RestartedAt {
					t.Fatalf("changed %s = %v not saved: spec %+v", tc.field, tc.changed, after.Spec)
				}
				if n := sink.countVerb(tc.verb); n != 1 {
					t.Errorf("the changed %s recorded %d %s events, want 1", tc.field, n, tc.verb)
				}
				if surface.deploys {
					if len(st.deployCalls) != 1 || st.deployCalls[0].Trigger != store.TriggerSettingsChange {
						t.Errorf("the changed %s opened deploys %+v, want one settings_change deploy", tc.field, st.deployCalls)
					}
					return
				}
				if len(st.deployCalls) != 0 || after.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" {
					t.Errorf("the changed %s opened deploys %+v, annotations %v; want it saved for the next deploy", tc.field, st.deployCalls, after.Annotations)
				}
			})
		}
	}
}
