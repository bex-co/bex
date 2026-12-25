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

// w5/m931: a Blueprint entry that leaves plan out keeps an existing service's
// plan (Render "retains the current compute plan for an existing service"),
// so every field Free cannot have is judged against that kept plan, and an
// entry that omits plan on a Free service is refused exactly as `plan: free`
// is. A move to Free is refused while the service holds Maintenance Mode or a
// custom maintenance page URL, on every surface that changes the plan.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const freeLimitsWeb = `services:
  - type: web
    name: web
    runtime: node
    repo: https://github.com/acme/api
    buildCommand: npm install
    startCommand: npm start
`

const maintenancePage = "https://status.example.com/maintenance"

// freePlanLimitCells are the fields Free cannot have, each as a Blueprint
// entry's lines and the sentence its refusal carries.
var freePlanLimitCells = []struct {
	name, lines, want string
}{
	{"numInstances", "    numInstances: 2\n", "numInstances must be 1 on the free plan"},
	{"scaling", "    scaling:\n      minInstances: 1\n      maxInstances: 3\n      targetCPUPercent: 70\n", "autoscaling requires a paid compute plan"},
	{"preDeployCommand", "    preDeployCommand: ./migrate\n", "preDeployCommand is available only for paid"},
	{"maintenanceMode on", "    maintenanceMode:\n      enabled: true\n", "maintenanceMode requires a paid web service plan"},
	{"maintenance page URL", "    maintenanceMode:\n      enabled: false\n      uri: " + maintenancePage + "\n", "maintenanceMode requires a paid web service plan"},
}

// seedBlueprintWeb creates freeLimitsWeb through a sync on the given plan and
// returns the service with the App as stored.
func seedBlueprintWeb(t *testing.T, plan string, edit func(*appv1alpha1.App)) (*Service, client.Client) {
	t.Helper()
	svc, cl := newService(&recordingStore{})
	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: freeLimitsWeb + "    plan: " + plan + "\n"}); err != nil {
		t.Fatalf("seed sync: %v", err)
	}
	app := getApp(t, cl, "web")
	if edit != nil {
		edit(app)
	}
	svc.Client = fakeClient(serializedBlueprintApp(t, app))
	return svc, svc.Client
}

type locatedError struct{ Error, Path string }

func locatedErrors(t *testing.T, svc *Service, manifest string) []locatedError {
	t.Helper()
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint answered %v, want its findings", err)
	}
	var out []locatedError
	for _, e := range v.Errors {
		var path string
		if e.Path != nil {
			path = *e.Path
		}
		out = append(out, locatedError{e.Error, path})
	}
	if v.Valid != (len(out) == 0) {
		t.Fatalf("ValidateBlueprint valid=%v with errors %+v", v.Valid, out)
	}
	return out
}

// For an existing Free web service, each field Free cannot have is refused
// at the same field with the same sentence whether the entry omits plan or
// says plan: free, by validate (and so the plan, which validates the same
// way) and by the sync, and the refused sync leaves the App as it was.
func TestABlueprintThatOmitsPlanMeetsTheFreeServicesOwnLimits(t *testing.T) {
	for _, cell := range freePlanLimitCells {
		t.Run(cell.name, func(t *testing.T) {
			svc, cl := seedBlueprintWeb(t, "free", nil)
			omitted := freeLimitsWeb + cell.lines
			explicit := freeLimitsWeb + "    plan: free\n" + cell.lines

			want := locatedErrors(t, svc, explicit)
			if len(want) != 1 || !strings.Contains(want[0].Error, cell.want) || !strings.HasPrefix(want[0].Path, "services[0].") {
				t.Fatalf("plan: free findings = %+v, want one located %q", want, cell.want)
			}
			if got := locatedErrors(t, svc, omitted); !reflect.DeepEqual(got, want) {
				t.Fatalf("plan omitted findings = %+v, want those of plan: free %+v", got, want)
			}

			before := getApp(t, cl, "web").DeepCopy()
			_, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: omitted})
			if core.ErrorStatus(err) != http.StatusBadRequest || !strings.Contains(err.Error(), cell.want) {
				t.Fatalf("sync = %v (status %d), want a 400 with %q", err, core.ErrorStatus(err), cell.want)
			}
			if after := getApp(t, cl, "web"); !reflect.DeepEqual(before.Spec, after.Spec) {
				t.Fatalf("refused sync changed the App: %+v -> %+v", before.Spec, after.Spec)
			}
		})
	}
}

// The kept plan is the service's own: a paid service that omits plan keeps
// every one of these fields, and a new service's omitted plan is still the
// paid create default.
func TestABlueprintThatOmitsPlanKeepsAPaidOrNewServiceAsBefore(t *testing.T) {
	for _, cell := range freePlanLimitCells {
		t.Run(cell.name, func(t *testing.T) {
			svc, _ := seedBlueprintWeb(t, "starter", nil)
			if got := locatedErrors(t, svc, freeLimitsWeb+cell.lines); len(got) != 0 {
				t.Fatalf("paid service, plan omitted: findings %+v, want valid", got)
			}
			if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: freeLimitsWeb + cell.lines}); err != nil {
				t.Fatalf("paid service, plan omitted: sync = %v", err)
			}

			fresh, _ := newService(&recordingStore{})
			if got := locatedErrors(t, fresh, freeLimitsWeb+cell.lines); len(got) != 0 {
				t.Fatalf("new service, plan omitted: findings %+v, want valid", got)
			}
		})
	}
}

// REST POST /v1/blueprints/validate, GraphQL validateBlueprint and MCP
// validate_bex_yml answer the plan-omitted entry as the core does.
func TestABlueprintThatOmitsPlanOnAFreeServiceIsRefusedOnEverySurface(t *testing.T) {
	for _, cell := range freePlanLimitCells {
		t.Run(cell.name, func(t *testing.T) {
			svc, _ := seedBlueprintWeb(t, "free", nil)
			manifest := freeLimitsWeb + cell.lines

			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/validate", strings.NewReader(fmt.Sprintf(`{"bexYaml":%q}`, manifest))))
			var rest BlueprintValidation
			if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil || rest.Valid || !strings.Contains(rec.Body.String(), cell.want) {
				t.Fatalf("REST validate: code=%d err=%v body=%s", rec.Code, err, rec.Body)
			}

			res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: context.Background(),
				RequestString: fmt.Sprintf(`{ validateBlueprint(bexYaml: %q) { valid errors } }`, manifest)})
			gql, _ := json.Marshal(res.Data)
			if len(res.Errors) > 0 || res.Data.(map[string]any)["validateBlueprint"].(map[string]any)["valid"] != false || !strings.Contains(string(gql), cell.want) {
				t.Fatalf("GraphQL validate: %s errors=%v", gql, res.Errors)
			}

			got := callMCPTool(t, svc, "validate_bex_yml", map[string]any{"bexYaml": manifest})
			mcpOut, _ := json.Marshal(got.StructuredContent)
			if got.IsError || !strings.Contains(string(mcpOut), `"valid":false`) || !strings.Contains(string(mcpOut), cell.want) {
				t.Fatalf("MCP validate: isError=%v %s %s", got.IsError, mcpOut, mcpResultText(got))
			}
		})
	}
}

// A Blueprint that moves a paid service to Free while the service holds
// Maintenance Mode or a custom page URL the file does not declare is refused
// at plan, by validate and by the sync, before anything is written; one that
// clears maintenanceMode in the same file moves.
func TestABlueprintMoveToFreeRefusesAStoredMaintenancePage(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode appv1alpha1.MaintenanceModeSpec
		want string
	}{
		{"maintenance mode on", appv1alpha1.MaintenanceModeSpec{Enabled: true}, "disable maintenance mode before changing to the free plan"},
		{"page URL kept with maintenance off", appv1alpha1.MaintenanceModeSpec{URI: maintenancePage}, "clear the custom maintenance page URL (maintenanceMode.uri) before changing to the free plan"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mode := tc.mode
			svc, cl := seedBlueprintWeb(t, "starter", func(a *appv1alpha1.App) { a.Spec.MaintenanceMode = &mode })
			downgrade := freeLimitsWeb + "    plan: free\n"
			got := locatedErrors(t, svc, downgrade)
			if len(got) != 1 || !strings.Contains(got[0].Error, tc.want) || got[0].Path != "services[0].plan" {
				t.Fatalf("validate findings = %+v, want one at services[0].plan with %q", got, tc.want)
			}
			before := getApp(t, cl, "web").DeepCopy()
			if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: downgrade}); core.ErrorStatus(err) != http.StatusBadRequest || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("sync = %v, want a 400 with %q", err, tc.want)
			}
			if after := getApp(t, cl, "web"); !reflect.DeepEqual(before.Spec, after.Spec) {
				t.Fatalf("refused sync changed the App: %+v -> %+v", before.Spec, after.Spec)
			}

			clears := downgrade + "    maintenanceMode:\n      enabled: false\n      uri: \"\"\n"
			if got := locatedErrors(t, svc, clears); len(got) != 0 {
				t.Fatalf("clear + move findings = %+v, want valid", got)
			}
			if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: clears}); err != nil {
				t.Fatalf("clear + move sync = %v", err)
			}
			if after := getApp(t, cl, "web"); after.Spec.Tier != "free" || maintenanceModeView(after.Spec.MaintenanceMode) != (MaintenanceModeView{}) {
				t.Fatalf("clear + move left tier %q maintenance %+v, want free with none", after.Spec.Tier, after.Spec.MaintenanceMode)
			}
		})
	}
}

// A Free service that already holds a page URL (saved before the move
// refused one) keeps it through a sync that does not touch maintenanceMode.
func TestABlueprintSyncKeepsAFreeServicesStoredPageURL(t *testing.T) {
	svc, cl := seedBlueprintWeb(t, "free", func(a *appv1alpha1.App) {
		a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{URI: maintenancePage}
	})
	for _, manifest := range []string{freeLimitsWeb, freeLimitsWeb + "    plan: free\n"} {
		if got := locatedErrors(t, svc, manifest); len(got) != 0 {
			t.Fatalf("findings = %+v, want valid:\n%s", got, manifest)
		}
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("sync = %v", err)
		}
		if got := getApp(t, cl, "web").Spec.MaintenanceMode; got == nil || got.URI != maintenancePage {
			t.Fatalf("sync left maintenance %+v, want the stored URL kept", got)
		}
	}
}

// SetPlan's paths (REST PATCH, MCP update_service, GraphQL updateServicePlan)
// refuse a move to Free while a page URL is stored, with maintenance off; a
// PATCH that clears the URL and moves in one request moves, and one that
// keeps a URL is refused before anything is written.
func TestAMoveToFreeRefusesAStoredMaintenancePageURL(t *testing.T) {
	const want = "clear the custom maintenance page URL"
	withURL := func() *appv1alpha1.App {
		a := paidWebApp("web")
		a.Spec.Replicas = 1
		a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{URI: maintenancePage}
		return a
	}

	restPatch := func(t *testing.T, svc *Service) func(string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		return func(body string) *httptest.ResponseRecorder {
			rr := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, "/v1/services/web", strings.NewReader(body)))
			return rr
		}
	}

	t.Run("REST PATCH", func(t *testing.T) {
		svc, cl := newService(nil, withURL())
		patch := restPatch(t, svc)
		if rr := patch(`{"serviceDetails":{"plan":"free"}}`); rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("move with a stored URL = %d %s", rr.Code, rr.Body)
		}
		keeps := fmt.Sprintf(`{"serviceDetails":{"plan":"free","maintenanceMode":{"enabled":false,"uri":%q}}}`, "https://status.example.com/other")
		if rr := patch(keeps); rr.Code != http.StatusBadRequest {
			t.Fatalf("move keeping a URL = %d %s", rr.Code, rr.Body)
		}
		if got := getApp(t, cl, "web"); got.Spec.Tier != "starter" || got.Spec.MaintenanceMode.URI != maintenancePage {
			t.Fatalf("refused moves wrote %+v", got.Spec)
		}
		if rr := patch(`{"serviceDetails":{"plan":"free","maintenanceMode":{"enabled":false,"uri":""}}}`); rr.Code != http.StatusOK {
			t.Fatalf("clear + move = %d %s", rr.Code, rr.Body)
		}
		if got := getApp(t, cl, "web"); got.Spec.Tier != "free" || maintenanceModeView(got.Spec.MaintenanceMode) != (MaintenanceModeView{}) {
			t.Fatalf("clear + move left %+v", got.Spec)
		}
	})

	// A move that sets a URL in the same request is judged on Free, where
	// no URL is allowed, not saved first on the paid plan it leaves.
	t.Run("REST PATCH setting a URL", func(t *testing.T) {
		svc, cl := newService(nil, withURL())
		patch := restPatch(t, svc)
		if rr := patch(`{"serviceDetails":{"maintenanceMode":{"enabled":false,"uri":""}}}`); rr.Code != http.StatusOK {
			t.Fatalf("clear = %d %s", rr.Code, rr.Body)
		}
		rr := patch(fmt.Sprintf(`{"serviceDetails":{"plan":"free","maintenanceMode":{"enabled":false,"uri":%q}}}`, maintenancePage))
		if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), "maintenanceMode requires a paid web service plan") {
			t.Fatalf("move setting a URL = %d %s", rr.Code, rr.Body)
		}
		if got := getApp(t, cl, "web"); got.Spec.Tier != "starter" || got.Spec.MaintenanceMode.URI != "" {
			t.Fatalf("refused move wrote %+v", got.Spec)
		}
	})

	t.Run("MCP update_service", func(t *testing.T) {
		svc, cl := newService(nil, withURL())
		res := callMCPTool(t, svc, "update_service", map[string]any{"serviceId": "web", "plan": "free"})
		if !res.IsError || !strings.Contains(mcpResultText(res), want) || getApp(t, cl, "web").Spec.Tier != "starter" {
			t.Fatalf("MCP move with a stored URL: isError=%v %s", res.IsError, mcpResultText(res))
		}
		res = callMCPTool(t, svc, "update_service", map[string]any{"serviceId": "web", "plan": "free",
			"maintenanceMode": map[string]any{"enabled": false, "uri": ""}})
		if res.IsError || getApp(t, cl, "web").Spec.Tier != "free" {
			t.Fatalf("MCP clear + move: isError=%v %s", res.IsError, mcpResultText(res))
		}
	})

	t.Run("GraphQL updateServicePlan", func(t *testing.T) {
		svc, cl := newService(nil, withURL())
		res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: context.Background(),
			RequestString: `mutation { updateServicePlan(id: "web", plan: "free") { id } }`})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, want) || getApp(t, cl, "web").Spec.Tier != "starter" {
			t.Fatalf("GraphQL move with a stored URL: %+v", res.Errors)
		}
	})
}
