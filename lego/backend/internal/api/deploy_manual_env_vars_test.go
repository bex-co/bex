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
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const promptingManifest = `services:
  - type: web
    name: shop
    runtime: image
    image: { url: docker.io/library/nginx:alpine }
    plan: starter
    envVars: [{ key: STRIPE_KEY, sync: false }]
`

// deploySurface is one direct deploy: its answer, or the text of its refusal.
type deploySurface struct {
	name   string
	deploy func(t *testing.T, args map[string]any) (answer map[string]any, refusal string)
}

// deployManualEnvVarsServer serves an empty workspace over an in-memory secret
// store, with both direct deploys and the names and values "shop" holds.
func deployManualEnvVarsServer(t *testing.T) (srv *Server, audit *lockedAuditSink, surfaces []deploySurface, held func() map[string]string) {
	t.Helper()
	caller := sessionOf("deployer")
	audit = &lockedAuditSink{}
	cl := fakeClient()
	kv := newMemSecretStore()
	srv = NewServer(&core.Base{Client: cl, Namespace: "default", Workspace: twoWorkspaceResolver{}, Audit: audit},
		Deps{Secrets: kv, EnvGroupsStore: envgroupstest.New()})
	surfaces = []deploySurface{
		{"REST", func(t *testing.T, args map[string]any) (map[string]any, string) {
			body := maps.Clone(args)
			body["ownerId"] = "tea-a"
			status, answer := restAs(t, srv, caller, http.MethodPost, "/v1/blueprints/deploy", string(mustJSON(t, body)))
			if status != http.StatusOK {
				return nil, string(mustJSON(t, answer))
			}
			return answer, ""
		}},
		{"MCP", func(t *testing.T, args map[string]any) (map[string]any, string) {
			res := mcpCall(t, srv, caller, "deploy", args)
			if res.IsError {
				return nil, mcpText(res)
			}
			var answer map[string]any
			if err := json.Unmarshal([]byte(mcpText(res)), &answer); err != nil {
				t.Fatal(err)
			}
			return answer, ""
		}},
	}
	held = func() map[string]string {
		var apps appv1alpha1.AppList
		if err := cl.List(t.Context(), &apps); err != nil {
			t.Fatal(err)
		}
		if len(apps.Items) == 0 {
			return nil
		}
		id := core.AppPublicID(&apps.Items[0])
		status, raw := restRaw(t, srv, caller, http.MethodGet, "/v1/services/"+id+"/env-vars")
		var rows []struct {
			EnvVar struct{ Key, Value string } `json:"envVar"`
		}
		if err := json.Unmarshal(raw, &rows); status != http.StatusOK || err != nil {
			t.Fatalf("list env vars = %d %s (%v)", status, raw, err)
		}
		values := map[string]string{}
		for _, row := range rows {
			values[row.EnvVar.Key] = row.EnvVar.Value
		}
		return values
	}
	return srv, audit, surfaces, held
}

// deployOK deploys args and fails the test when the surface refuses them.
func (s deploySurface) deployOK(t *testing.T, args map[string]any) map[string]any {
	t.Helper()
	answer, refusal := s.deploy(t, args)
	if refusal != "" {
		t.Fatalf("%s deploy refused: %s", s.name, refusal)
	}
	return answer
}

func manualEnvVar(serviceType, serviceName, key, value string) map[string]any {
	return map[string]any{"serviceType": serviceType, "serviceName": serviceName, "key": key, "value": value}
}

// w34-routine/634: a direct deploy starts a service without the values its
// file asks the user for, so it names them, as the plan does, until the
// service has them.
func TestDeployNamesTheManualEnvVarsItLeavesUnset(t *testing.T) {
	for i, name := range []string{"REST", "MCP"} {
		t.Run(name, func(t *testing.T) {
			srv, _, surfaces, held := deployManualEnvVarsServer(t)
			surface, caller := surfaces[i], sessionOf("deployer")
			planned := mcpCall(t, srv, caller, "validate_bex_yml", map[string]any{"bexYaml": promptingManifest})
			var validation struct {
				Plan struct {
					RequiredManualEnvVars []any `json:"requiredManualEnvVars"`
				} `json:"plan"`
			}
			if err := json.Unmarshal([]byte(mcpText(planned)), &validation); err != nil {
				t.Fatal(err)
			}

			answer := surface.deployOK(t, map[string]any{"bexYaml": promptingManifest})
			want := []any{map[string]any{"serviceType": "web", "serviceName": "shop", "key": "STRIPE_KEY"}}
			if got := answer["requiredManualEnvVars"]; !reflect.DeepEqual(got, want) || !reflect.DeepEqual(got, any(validation.Plan.RequiredManualEnvVars)) {
				t.Fatalf("requiredManualEnvVars = %v, want %v as the plan lists it (%v)", got, want, validation.Plan.RequiredManualEnvVars)
			}
			if got := held(); len(got) != 0 {
				t.Fatalf("the service holds %v, want no variable", got)
			}

			id := answer["services"].([]any)[0].(map[string]any)["id"].(string)
			if res := mcpCall(t, srv, caller, "update_environment_variables", map[string]any{
				"serviceId": id, "envVars": []any{map[string]any{"key": "STRIPE_KEY", "value": "sk-set-later"}},
			}); res.IsError {
				t.Fatalf("update_environment_variables: %s", mcpText(res))
			}
			// A value for a variable the service has is not a change to it.
			for _, args := range []map[string]any{
				{"bexYaml": promptingManifest},
				{"bexYaml": promptingManifest, "manualEnvVars": []any{manualEnvVar("web", "shop", "STRIPE_KEY", "sk-other")}},
			} {
				if got, listed := surface.deployOK(t, args)["requiredManualEnvVars"]; listed {
					t.Errorf("requiredManualEnvVars after the value was set = %v, want none", got)
				}
				if got := held()["STRIPE_KEY"]; got != "sk-set-later" {
					t.Errorf("STRIPE_KEY = %q after another deploy, want the value it was set to", got)
				}
			}
		})
	}
}

// A deploy sets the values it is given, names only the ones it was not, and
// repeats no value in its answer or its audit records.
func TestDeployTakesManualEnvVars(t *testing.T) {
	const secret = "sk-NEVER-repeat"
	manifest := strings.Replace(promptingManifest, "envVars: [", "envVars: [{ key: SMTP_PASSWORD, sync: false }, { key: OPTIONAL, sync: false }, ", 1)
	for i, name := range []string{"REST", "MCP"} {
		t.Run(name, func(t *testing.T) {
			_, audit, surfaces, held := deployManualEnvVarsServer(t)
			answer := surfaces[i].deployOK(t, map[string]any{"bexYaml": manifest, "manualEnvVars": []any{
				manualEnvVar("web", "shop", "STRIPE_KEY", secret),
				manualEnvVar("web", "shop", "OPTIONAL", ""),
			}})
			want := []any{map[string]any{"serviceType": "web", "serviceName": "shop", "key": "SMTP_PASSWORD"}}
			if got := answer["requiredManualEnvVars"]; !reflect.DeepEqual(got, want) {
				t.Errorf("requiredManualEnvVars = %v, want %v", got, want)
			}
			if got, want := held(), (map[string]string{"STRIPE_KEY": secret, "OPTIONAL": ""}); !maps.Equal(got, want) {
				t.Errorf("the service holds %v, want %v", got, want)
			}
			if raw := string(mustJSON(t, answer)); strings.Contains(raw, secret) {
				t.Errorf("the answer repeats the value: %s", raw)
			}
			events := audit.take()
			if len(events) == 0 {
				t.Fatal("the deploy recorded no audit event")
			}
			if raw := string(mustJSON(t, events)); strings.Contains(raw, secret) {
				t.Errorf("the audit log repeats the value: %s", raw)
			}
		})
	}
}

// A manualEnvVars entry that answers none of the file's prompts is refused by
// its index before anything is created, with nothing it carried repeated: a
// secret put in the wrong field is still a secret.
func TestDeployRefusesManualEnvVarsTheFileDoesNotAskFor(t *testing.T) {
	const secret = "sk-NEVER-repeat"
	const notAsked = "manualEnvVars[0] is not a sync: false variable that bexYaml leaves without a value"
	valid := manualEnvVar("web", "shop", "STRIPE_KEY", secret)
	for _, tc := range []struct {
		name    string
		entries []any
		want    string
	}{
		{"value as the service name", []any{manualEnvVar("web", secret, "STRIPE_KEY", "x")}, notAsked},
		{"value as the key", []any{manualEnvVar("web", "shop", secret, "x")}, notAsked},
		{"another resource type", []any{manualEnvVar("worker", "shop", "STRIPE_KEY", secret)}, notAsked},
		{"repeated", []any{valid, valid}, "manualEnvVars[1] duplicates manualEnvVars[0] for the same resource and key"},
		{"empty key", []any{manualEnvVar("web", "shop", "", secret)}, "manualEnvVars[0].key cannot be empty"},
		{"no value", []any{map[string]any{"serviceType": "web", "serviceName": "shop", "key": "STRIPE_KEY"}}, "value"},
		{"unknown type", []any{manualEnvVar(secret, "shop", "STRIPE_KEY", secret)}, "one of"},
		{"value not a string", []any{map[string]any{"serviceType": "web", "serviceName": "shop", "key": "STRIPE_KEY", "value": []any{secret}}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, surfaces, held := deployManualEnvVarsServer(t)
			for _, surface := range surfaces {
				answer, refusal := surface.deploy(t, map[string]any{"bexYaml": promptingManifest, "manualEnvVars": tc.entries})
				if refusal == "" || !strings.Contains(refusal, tc.want) {
					t.Errorf("%s = %v %q, want a refusal saying %q", surface.name, answer, refusal, tc.want)
				}
				if strings.Contains(strings.ToLower(refusal), "never") { // a service name is lowercased
					t.Errorf("%s repeats what the entry carried: %s", surface.name, refusal)
				}
			}
			if got := held(); got != nil {
				t.Errorf("a refused deploy created a service holding %v", got)
			}
		})
	}
}
