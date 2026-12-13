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
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w2/m1038: a service update answers the same on REST, GraphQL and MCP. A
// setting sent empty is refused with its enum's values, not read as its
// default, and the stored service is untouched.

func patchStatus(t *testing.T, svc *Service, method, path, body string) (int, string) {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec.Code, rec.Body.String()
}

func TestRESTPatchRefusesEmptyPlanAndBuildSourceID(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"empty plan", `{"serviceDetails":{"plan":""}}`, "plan"},
		{"null plan", `{"serviceDetails":{"plan":null}}`, "plan"},
		{"empty plan beside a rename", `{"name":"Renamed","serviceDetails":{"plan":""}}`, "plan"},
		{"non-string plan", `{"serviceDetails":{"plan":7}}`, "plan"},
		{"empty build source", `{"buildSourceId":""}`, "buildSourceId is required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, app := populatedService(t)
			code, body := patchStatus(t, svc, http.MethodPatch, "/v1/services/web", tc.body)
			if code != http.StatusBadRequest || !strings.Contains(body, tc.want) {
				t.Fatalf("PATCH %s => %d %s, want a 400 naming %q", tc.body, code, body, tc.want)
			}
			if got := getApp(t, svc.Client, "web").Spec; !reflect.DeepEqual(got, app.Spec) {
				t.Fatalf("a refused PATCH changed the service:\n got %+v\nwant %+v", got, app.Spec)
			}
		})
	}
	// An omitted plan still leaves it unchanged.
	svc, app := populatedService(t)
	if code, body := patchStatus(t, svc, http.MethodPatch, "/v1/services/web", `{"serviceDetails":{"healthCheckPath":"/up"}}`); code != http.StatusOK {
		t.Fatalf("PATCH without a plan => %d %s", code, body)
	}
	if got := getApp(t, svc.Client, "web").Spec.Tier; got != app.Spec.Tier {
		t.Fatalf("tier = %q, want %q", got, app.Spec.Tier)
	}
}

// emptyEnumCases are the four settings of w2/m1038 beside their values.
var emptyEnumCases = []struct {
	arg    string
	values string
	rest   string // PATCH /v1/services/web body sending ""
	gql    string // GraphQL mutation sending ""
	stored func(appv1alpha1.AppSpec) string
}{
	{"notifyOnFail", "default|notify|ignore", `{"notifyOnFail":""}`, `setNotifyOnFail(id: "web", value: "")`,
		func(s appv1alpha1.AppSpec) string { return s.NotifyOnFail }},
	{"notificationsToSend", "default|none|failure|all", "", `setNotificationsToSend(id: "web", value: "")`,
		func(s appv1alpha1.AppSpec) string { return s.NotificationsToSend }},
	{"previewNotificationsEnabled", "default|false|true", "", `setPreviewNotificationsEnabled(id: "web", value: "")`,
		func(s appv1alpha1.AppSpec) string { return s.PreviewNotificationsEnabled }},
	{"renderSubdomainPolicy", "enabled|disabled", `{"renderSubdomainPolicy":""}`, `setSubdomainPolicy(id: "web", policy: "")`,
		func(s appv1alpha1.AppSpec) string { return s.SubdomainPolicy }},
}

func TestEmptyNotificationAndSubdomainSettingsAreRefusedOnEverySurface(t *testing.T) {
	for _, tc := range emptyEnumCases {
		t.Run(tc.arg, func(t *testing.T) {
			svc, app := populatedService(t)
			unchanged := func(surface string) {
				t.Helper()
				if got := getApp(t, svc.Client, "web").Spec; !reflect.DeepEqual(got, app.Spec) {
					t.Fatalf("%s: a refused empty %s changed the service", surface, tc.arg)
				}
			}

			if tc.rest != "" {
				code, body := patchStatus(t, svc, http.MethodPatch, "/v1/services/web", tc.rest)
				if code != http.StatusBadRequest || !strings.Contains(body, tc.values) {
					t.Fatalf("REST PATCH %s => %d %s, want a 400 naming %s", tc.rest, code, body, tc.values)
				}
				unchanged("REST")
			}
			if tc.arg == "renderSubdomainPolicy" {
				code, body := patchStatus(t, svc, http.MethodPatch, "/v1/services/web", `{"serviceDetails":{"renderSubdomainPolicy":""}}`)
				if code != http.StatusBadRequest || !strings.Contains(body, tc.values) {
					t.Fatalf("REST nested PATCH => %d %s, want a 400 naming %s", code, body, tc.values)
				}
				unchanged("REST nested")
			}
			if tc.arg == "notificationsToSend" || tc.arg == "previewNotificationsEnabled" {
				code, body := patchStatus(t, svc, http.MethodPatch, "/v1/notification-settings/overrides/services/web", fmt.Sprintf(`{%q:""}`, tc.arg))
				if code != http.StatusBadRequest || !strings.Contains(body, tc.values) {
					t.Fatalf("REST override PATCH => %d %s, want a 400 naming %s", code, body, tc.values)
				}
				unchanged("REST override")
			}

			res := graphql.Do(graphql.Params{Schema: mustSchema(t, svc), Context: context.Background(),
				RequestString: "mutation { " + tc.gql + " { name } }"})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, tc.values) {
				t.Fatalf("GraphQL %s => %+v, want an error naming %s", tc.gql, res.Errors, tc.values)
			}
			unchanged("GraphQL")

			// MCP: the schema's enum refuses it at the door; the handler
			// refuses it for a caller that bypasses the schema.
			msg, _ := updateServiceAnswer(t, svc, map[string]any{"serviceId": "web", tc.arg: ""})
			if msg == "" {
				t.Fatalf("MCP update_service %s=\"\" was accepted", tc.arg)
			}
			unchanged("MCP")
			p, err := updateServiceArgs{ServiceID: "web"}.servicePatch()
			if err != nil {
				t.Fatal(err)
			}
			setPatchString(&p, tc.arg, "")
			if _, err := svc.ApplyServicePatch(context.Background(), "web", p); err == nil || !strings.Contains(err.Error(), tc.values) {
				t.Fatalf("ApplyServicePatch %s=\"\" => %v, want a refusal naming %s", tc.arg, err, tc.values)
			}
			unchanged("ApplyServicePatch")
		})
	}
}

func setPatchString(p *ServicePatch, arg, v string) {
	switch arg {
	case "notifyOnFail":
		p.NotifyOnFail = &v
	case "notificationsToSend":
		p.NotificationsToSend = &v
	case "previewNotificationsEnabled":
		p.PreviewNotificationsEnabled = &v
	case "renderSubdomainPolicy":
		p.RenderSubdomainPolicy = &v
	}
}

// Omitting the settings keeps the stored value on update and takes the default
// on create; every valid value is still accepted.
func TestNotificationSettingsOmittedAndValidValuesStillWork(t *testing.T) {
	svc, app := populatedService(t)
	if msg, _ := updateServiceAnswer(t, svc, map[string]any{"serviceId": "web", "healthCheckPath": "/up"}); msg != "" {
		t.Fatalf("update without the settings: %s", msg)
	}
	got := getApp(t, svc.Client, "web").Spec
	if got.NotifyOnFail != app.Spec.NotifyOnFail || got.NotificationsToSend != app.Spec.NotificationsToSend ||
		got.PreviewNotificationsEnabled != app.Spec.PreviewNotificationsEnabled || got.SubdomainPolicy != app.Spec.SubdomainPolicy {
		t.Fatalf("an omitted setting changed: %+v", got)
	}
	for _, args := range []map[string]any{
		{"notifyOnFail": "default"}, {"notificationsToSend": "all"}, {"previewNotificationsEnabled": "default"}, {"renderSubdomainPolicy": "enabled"},
	} {
		args["serviceId"] = "web"
		if msg, _ := updateServiceAnswer(t, svc, args); msg != "" {
			t.Fatalf("update_service %v: %s", args, msg)
		}
	}
	for _, v := range []string{"", "default", "notify", "ignore"} {
		if _, err := normalizeNotifyOnFail(v); err != nil {
			t.Fatalf("create still reads %q as a notifyOnFail: %v", v, err)
		}
	}
	if got, _ := normalizeNotifyOnFail(""); got != "default" {
		t.Fatalf("create default = %q", got)
	}
	if got, _ := normalizeSubdomainPolicy(""); got != appv1alpha1.SubdomainPolicyEnabled {
		t.Fatalf("create default subdomain policy = %q", got)
	}
}

func TestUpdateServiceChangesCacheProfile(t *testing.T) {
	svc, _ := populatedService(t)
	if msg, _ := updateServiceAnswer(t, svc, map[string]any{"serviceId": "web", "cacheProfile": appv1alpha1.CacheProfileAll}); msg != "" {
		t.Fatalf("update_service cacheProfile: %s", msg)
	}
	if got := getApp(t, svc.Client, "web").Spec.CacheProfile; got != appv1alpha1.CacheProfileAll {
		t.Fatalf("cacheProfile = %q", got)
	}
	if msg, _ := updateServiceAnswer(t, svc, map[string]any{"serviceId": "web", "cacheProfile": "aggressive"}); msg == "" {
		t.Fatal("an unknown cacheProfile was accepted")
	}
	if got := getApp(t, svc.Client, "web").Spec.CacheProfile; got != appv1alpha1.CacheProfileAll {
		t.Fatalf("a refused cacheProfile changed it to %q", got)
	}
}

func TestCreateWebServiceRefusesTypesItCannotCreate(t *testing.T) {
	for _, tc := range []struct{ typ, want string }{
		{"static_site", "create_static_site"},
		{"cron_job", "create_cron_job"},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			svc, cl := newService(nil)
			args := map[string]any{"name": "x", "type": tc.typ, "image": "nginx:1", "runtime": "image"}
			// The schema's enum refuses it at the door; the handler's own
			// guard answers a caller that bypasses the schema.
			if msg := callAppsMCPError(t, svc, "create_web_service", args); !strings.Contains(msg, "enum") {
				t.Errorf("schema refusal = %q, want the type enum", msg)
			}
			err := createWebServiceArgs{Name: "x", Type: tc.typ, Image: "nginx:1", Runtime: "image"}.checkType()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("checkType(%s) = %v, want a refusal naming %s", tc.typ, err, tc.want)
			}
			if got := countApps(t, cl); got != 0 {
				t.Errorf("a refused create wrote %d apps", got)
			}
		})
	}
	for _, typ := range []string{"", "web_service", "private_service", "background_worker"} {
		if err := (createWebServiceArgs{Type: typ}).checkType(); err != nil {
			t.Errorf("checkType(%q) = %v", typ, err)
		}
	}
	if err := (createWebServiceArgs{Type: "bogus"}).checkType(); err == nil {
		t.Error("an unknown type was accepted")
	}
}

// servicePatchSingleSurface names each ServicePatch field one surface alone
// carries, with the reason. Any other field must be reachable on REST and on
// update_service, so a field added to one surface only fails
// TestServicePatchFieldsReachBothSurfaces.
var servicePatchSingleSurface = map[string]string{
	"ImageOwnerID":                "REST: validates Render's nested image owner object",
	"NotificationsToSend":         "MCP: REST keeps Render's notification-settings override route",
	"PreviewNotificationsEnabled": "MCP: REST keeps Render's notification-settings override route",
	"Autoscaling":                 "MCP: REST keeps PUT /v1/services/{id}/autoscaling",
}

// servicePatchBodies is a REST body that sets each ServicePatch field.
var servicePatchBodies = map[string]string{
	"DisplayName":             `{"name":"x"}`,
	"CacheProfile":            `{"serviceDetails":{"cache":{"profile":"origin-controlled"}}}`,
	"Runtime":                 `{"serviceDetails":{"runtime":"node"}}`,
	"Repo":                    `{"repo":"https://github.com/a/b"}`,
	"Image":                   `{"image":{"imagePath":"nginx"}}`,
	"ImageOwnerID":            `{"image":{"imagePath":"nginx","ownerId":"tea-a"}}`,
	"Branch":                  `{"branch":"x"}`,
	"RegistryCredentialID":    `{"serviceDetails":{"envSpecificDetails":{"registryCredentialId":"rc-a"}}}`,
	"MaintenanceMode":         `{"serviceDetails":{"maintenanceMode":{"enabled":false,"uri":"https://status.example.com"}}}`,
	"Plan":                    `{"serviceDetails":{"plan":"starter"}}`,
	"IdleTTLSeconds":          `{"idleTTLSeconds":1}`,
	"MaxShutdownDelaySeconds": `{"serviceDetails":{"maxShutdownDelaySeconds":30}}`,
	"RootDir":                 `{"rootDir":"x"}`,
	"BuildFilter":             `{"buildFilter":{"paths":["x"]}}`,
	"AutoDeploy":              `{"autoDeploy":"yes"}`,
	"Schedule":                `{"serviceDetails":{"schedule":"* * * * *"}}`,
	"Command":                 `{"command":"x"}`,
	"AutoDeployChecksPass":    `{"autoDeployTrigger":"checksPass"}`,
	"HealthCheckPath":         `{"serviceDetails":{"healthCheckPath":"/x"}}`,
	"PreDeployCommand":        `{"serviceDetails":{"preDeployCommand":"x"}}`,
	"PublishPath":             `{"serviceDetails":{"publishPath":"x"}}`,
	"BuildCommand":            `{"serviceDetails":{"envSpecificDetails":{"buildCommand":"x"}}}`,
	"StartCommand":            `{"serviceDetails":{"envSpecificDetails":{"dockerCommand":"x"}}}`,
	"DockerfilePath":          `{"serviceDetails":{"envSpecificDetails":{"dockerfilePath":"x"}}}`,
	"DockerContext":           `{"serviceDetails":{"envSpecificDetails":{"dockerContext":"x"}}}`,
	"Port":                    `{"port":8080}`,
	"NotifyOnFail":            `{"notifyOnFail":"ignore"}`,
	"RenderSubdomainPolicy":   `{"renderSubdomainPolicy":"enabled"}`,
	"IPAllowList":             `{"serviceDetails":{"ipAllowList":[]}}`,
}

// setFields lists the ServicePatch fields p sets (pointers non-nil).
func setFields(p ServicePatch) []string {
	var out []string
	v := reflect.ValueOf(p)
	for i := range v.NumField() {
		if f := v.Field(i); f.Kind() == reflect.Pointer && !f.IsNil() {
			out = append(out, v.Type().Field(i).Name)
		}
	}
	return out
}

func TestServicePatchFieldsReachBothSurfaces(t *testing.T) {
	// REST: every body must set its field.
	restReaches := map[string]bool{}
	for field, body := range servicePatchBodies {
		r := httptest.NewRequest(http.MethodPatch, "/v1/services/web", strings.NewReader(body))
		var req patchServiceRequest
		if err := core.DecodeJSON(r, &req); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		f, err := req.resolveFields(r)
		if err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		var mm *MaintenanceModeView
		if req.ServiceDetails != nil {
			if mm, err = decodeMaintenanceMode(r.Context(), req.ServiceDetails.MaintenanceMode); err != nil {
				t.Fatalf("%s: %v", body, err)
			}
		}
		set := setFields(req.toServicePatch(f, mm))
		if !slices.Contains(set, field) {
			t.Errorf("REST body %s does not set ServicePatch.%s (sets %v)", body, field, set)
		}
		for _, s := range set {
			restReaches[s] = true
		}
	}
	// MCP: every pointer argument alone, filled with a zero value.
	mcpReaches := map[string]bool{}
	argsType := reflect.TypeFor[updateServiceArgs]()
	for i := range argsType.NumField() {
		if argsType.Field(i).Type.Kind() != reflect.Pointer {
			continue
		}
		var in updateServiceArgs
		arg := reflect.New(argsType.Field(i).Type.Elem())
		if arg.Elem().Kind() == reflect.String {
			arg.Elem().SetString("checksPass") // the one string a fill parses: autoDeployTrigger
		}
		reflect.ValueOf(&in).Elem().Field(i).Set(arg)
		p, err := in.servicePatch()
		if err != nil {
			continue
		}
		for _, s := range setFields(p) {
			mcpReaches[s] = true
		}
	}
	patchType := reflect.TypeFor[ServicePatch]()
	for i := range patchType.NumField() {
		field := patchType.Field(i)
		if field.Type.Kind() != reflect.Pointer {
			continue // the reorder flags and StartCommandKey are not settings
		}
		rest, mcp := restReaches[field.Name], mcpReaches[field.Name]
		switch why, single := servicePatchSingleSurface[field.Name]; {
		case single && rest == mcp:
			t.Errorf("ServicePatch.%s is listed single-surface (%s) but REST=%v MCP=%v", field.Name, why, rest, mcp)
		case !single && !(rest && mcp):
			t.Errorf("ServicePatch.%s is carried by REST=%v, update_service=%v: carry it on both, or list it in servicePatchSingleSurface with the reason", field.Name, rest, mcp)
		}
	}
}
