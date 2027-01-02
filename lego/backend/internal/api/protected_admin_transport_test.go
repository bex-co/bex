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

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// protectedDatastores is a Postgres and a Key Value of workspace tea-a in
// environment env-1, each with its connection Secret, served by a bex-api whose
// environments read status for every environment.
func protectedDatastores(t *testing.T, authz core.Checker, status string) (http.Handler, *Server, *appv1alpha1.Database, *appv1alpha1.KeyValue) {
	t.Helper()
	db, kv := ownedDB(ids.New(ids.Postgres), "tea-a"), ownedKV(ids.New(ids.KeyValue), "tea-a")
	db.Labels[core.LabelEnvironment], kv.Labels[core.LabelEnvironment] = "env-1", "env-1"
	db.Status = appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, SecretName: db.Name + "-app"}
	kv.Status = appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseReady, SecretName: kv.Name}
	secret := func(name, uri string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Data: map[string][]byte{"password": []byte("s3cret"), "uri": []byte(uri)}}
	}
	base := &core.Base{
		Client: fakeClient(db, kv,
			secret(db.Name+"-app", "postgresql://u:s3cret@"+db.Name+"-rw.default:5432/app"),
			secret(kv.Name, "redis://default:s3cret@"+kv.Name+":6379")),
		Namespace: "default", Workspace: twoWorkspaceResolver{}, Authz: authz,
		KeyCreators: coretest.KeyCreators{"client-1": "user-1"},
	}
	handler, srv := serverWith(t, base, Deps{DeployStore: &conformDeployStore{}, Store: protectedLifecycleStore{status: status}})
	return handler, srv, db, kv
}

func graphQL(t *testing.T, handler http.Handler, query string) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"query": query})
	response := do(t, handler, http.MethodPost, "/graphql", testToken, string(body))
	var out map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %v %s", query, err, response.Body.String())
	}
	return out
}

// TestProtectedCredentialsAndIPRulesRefuseADeveloperOnEverySurface (w4/m594):
// a Developer's datastore credential read and IP-rule change on a member of a
// protected environment answer the same coded refusal over GraphQL and MCP, and
// a 403 naming the action over REST, where Render's operations carry only
// Render's error codes (w8/411). Nothing the refusal says carries the password.
func TestProtectedCredentialsAndIPRulesRefuseADeveloperOnEverySurface(t *testing.T) {
	handler, srv, db, kv := protectedDatastores(t, developerChecker{}, core.ProtectedStatusProtected)

	t.Run("GraphQL", func(t *testing.T) {
		for _, query := range []string{
			fmt.Sprintf(`{databaseConnectionInfo(id:%q){password}}`, db.Name),
			fmt.Sprintf(`{keyValueConnectionInfo(id:%q){internalConnectionString}}`, kv.Name),
			fmt.Sprintf(`mutation{setDatabaseIpAllowList(id:%q,cidrs:["198.51.100.0/24"]){id}}`, db.Name),
		} {
			out := graphQL(t, handler, query)
			if code := graphqlCode(out); code != core.ProtectedPlacementCode {
				t.Errorf("%s answered code %q (%v), want %s", query, code, out, core.ProtectedPlacementCode)
			}
			if raw, _ := json.Marshal(out); strings.Contains(string(raw), "s3cret") {
				t.Errorf("%s leaked the password: %s", query, raw)
			}
		}
	})

	t.Run("REST", func(t *testing.T) {
		for _, path := range []string{"/v1/postgres/" + db.Name + "/connection-info", "/v1/key-value/" + kv.Name + "/connection-info"} {
			res := do(t, handler, http.MethodGet, path, testToken, "")
			if res.Code != http.StatusForbidden || !strings.Contains(res.Body.String(), "only workspace Admins can view credentials") ||
				strings.Contains(res.Body.String(), "s3cret") {
				t.Errorf("GET %s = %d %s, want 403 naming the action", path, res.Code, res.Body)
			}
		}
	})

	t.Run("MCP", func(t *testing.T) {
		id := core.Identity{Subject: "dana", Method: "session"}
		for tool, args := range map[string]map[string]any{
			"update_postgres":  {"postgresId": db.Name, "ipAllowList": []map[string]string{{"cidrBlock": "198.51.100.0/24", "description": "vpn"}}},
			"update_key_value": {"keyValueId": kv.Name, "ipAllowList": []map[string]string{{"cidrBlock": "198.51.100.0/24", "description": "vpn"}}},
		} {
			res := mcpCall(t, srv, id, tool, args)
			if text := mcpText(res); !res.IsError || !strings.HasPrefix(text, core.ProtectedPlacementCode+":") {
				t.Errorf("%s = %q (error %t), want the %s refusal", tool, text, res.IsError, core.ProtectedPlacementCode)
			}
		}
	})
}

// TestProtectedAdminRowsGraphQL (w4/m594): over GraphQL, databaseActions and
// keyValueActions carry view_connection_info and update_ip_allow_list, denied
// with protected_environment_admin_required for a Developer on a member of a
// protected environment, and allowed for an Admin and on an unprotected one.
// keyValueActions also carries enable_internal_auth the same way while
// internal auth is off (its own row since the #633 split).
func TestProtectedAdminRowsGraphQL(t *testing.T) {
	for _, tc := range []struct {
		name       string
		authz      core.Checker
		status     string
		wantReason string
	}{
		{"developer, protected", developerChecker{}, core.ProtectedStatusProtected, core.ReasonProtectedEnvironmentAdmin},
		{"admin, protected", allowOwnChecker{}, core.ProtectedStatusProtected, ""},
		{"developer, unprotected", developerChecker{}, core.ProtectedStatusUnprotected, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, _, db, kv := protectedDatastores(t, tc.authz, tc.status)
			for field, target := range map[string]string{"databaseActions": db.Name, "keyValueActions": kv.Name} {
				raw, _ := json.Marshal(graphQL(t, handler, fmt.Sprintf(`{%s(id:%q,ownerId:"tea-a"){action outcome reason precondition}}`, field, target)))
				var result struct {
					Data   map[string][]core.ActionDecision `json:"data"`
					Errors []struct{ Message string }       `json:"errors"`
				}
				if err := json.Unmarshal(raw, &result); err != nil || len(result.Errors) != 0 {
					t.Fatalf("%s: %v %s", field, err, raw)
				}
				wantRows := 2
				if field == "keyValueActions" {
					wantRows = 3 // plus enable_internal_auth, its own row since the #633 split
				}
				seen := 0
				for _, row := range result.Data[field] {
					if row.Action != core.ActionViewConnectionInfo && row.Action != core.ActionUpdateIPAllowList && row.Action != core.ActionEnableInternalAuth {
						continue
					}
					if field == "databaseActions" && row.Action == core.ActionEnableInternalAuth {
						continue
					}
					seen++
					want := core.ActionDecision{Action: row.Action, Outcome: core.DecisionAllowed}
					if tc.wantReason != "" {
						want.Outcome, want.Reason = core.DecisionDenied, tc.wantReason
					}
					if row != want {
						t.Errorf("%s %s = %+v, want %+v", field, row.Action, row, want)
					}
				}
				if seen != wantRows {
					t.Errorf("%s: saw %d of the %d rows in %+v", field, seen, wantRows, result.Data[field])
				}
			}
		})
	}
}

// TestProtectedLifecycleVerbsRefuseADeveloperWithTheCode (w4/728): suspend,
// resume, delete, turning maintenance mode on and opening a Shell on a member
// of a protected environment answer a Developer the coded refusal naming that
// environment over GraphQL and MCP, as credentials and IP rules do, so every
// client tells "only an Admin may do this here" from any other refusal by one
// code.
func TestProtectedLifecycleVerbsRefuseADeveloperWithTheCode(t *testing.T) {
	serve := func() (http.Handler, *Server, string, string, string) {
		web := ownedApp("web", "tea-a")
		web.Labels[core.LabelAppID] = ids.New(ids.Service)
		web.Labels[store.LabelManagedBy] = store.ManagedByValue
		web.Spec.Type, web.Spec.Tier = appv1alpha1.TypeWebService, "standard"
		db, kv := ownedDB(ids.New(ids.Postgres), "tea-a"), ownedKV(ids.New(ids.KeyValue), "tea-a")
		for _, labels := range []map[string]string{web.Labels, db.Labels, kv.Labels} {
			labels[core.LabelEnvironment] = "env-1"
		}
		base := &core.Base{Client: fakeClient(web, db, kv), Namespace: "default", Workspace: twoWorkspaceResolver{}, Authz: developerChecker{},
			// A shell takes the export class: a key with a recorded creator.
			KeyCreators: coretest.KeyCreators{"client-1": "user-1"}}
		handler, srv := serverWith(t, base, Deps{DeployStore: &conformDeployStore{}, Store: protectedLifecycleStore{status: core.ProtectedStatusProtected}})
		return handler, srv, web.Labels[core.LabelAppID], db.Name, kv.Name
	}
	mutations := func(service, db, kv string) []string {
		return []string{
			fmt.Sprintf(`mutation{suspendService(id:%q){id}}`, service),
			fmt.Sprintf(`mutation{resumeService(id:%q){id}}`, service),
			fmt.Sprintf(`mutation{deleteService(id:%q)}`, service),
			fmt.Sprintf(`mutation{setMaintenanceMode(id:%q,maintenanceMode:{enabled:true}){id}}`, service),
			fmt.Sprintf(`mutation{createShellSession(id:%q){ticket}}`, service),
			fmt.Sprintf(`mutation{suspendDatabase(id:%q){id}}`, db),
			fmt.Sprintf(`mutation{resumeDatabase(id:%q){id}}`, db),
			fmt.Sprintf(`mutation{deleteDatabase(id:%q)}`, db),
			fmt.Sprintf(`mutation{suspendKeyValue(id:%q){id}}`, kv),
			fmt.Sprintf(`mutation{resumeKeyValue(id:%q){id}}`, kv),
			fmt.Sprintf(`mutation{deleteKeyValue(id:%q)}`, kv),
		}
	}

	t.Run("GraphQL", func(t *testing.T) {
		handler, _, service, db, kv := serve()
		for _, query := range mutations(service, db, kv) {
			out := graphQL(t, handler, query)
			errs, _ := out["errors"].([]any)
			var ext map[string]any
			if len(errs) > 0 {
				ext, _ = errs[0].(map[string]any)["extensions"].(map[string]any)
			}
			if code := graphqlCode(out); code != core.ProtectedPlacementCode || ext["environmentId"] != "env-1" {
				t.Errorf("%s answered %v, want %s naming env-1", query, out, core.ProtectedPlacementCode)
			}
		}
	})

	t.Run("MCP", func(t *testing.T) {
		_, srv, service, db, kv := serve()
		id := core.Identity{Subject: "dana", Method: "session"}
		refused := func(tool string, args map[string]any) {
			t.Helper()
			res := mcpCall(t, srv, id, tool, args)
			if text := mcpText(res); !res.IsError || !strings.HasPrefix(text, core.ProtectedPlacementCode+":") {
				t.Errorf("%s = %q (error %t), want the %s refusal", tool, text, res.IsError, core.ProtectedPlacementCode)
			}
		}
		for _, call := range []struct {
			tool string
			args map[string]any
		}{
			{"suspend_service", map[string]any{"serviceId": service}},
			{"resume_service", map[string]any{"serviceId": service}},
			{"delete_service", map[string]any{"serviceId": service}},
			{"update_service", map[string]any{"serviceId": service, "maintenanceMode": map[string]any{"enabled": true}}},
			{"suspend_postgres", map[string]any{"postgresId": db}},
			{"resume_postgres", map[string]any{"postgresId": db}},
			{"suspend_keyvalue", map[string]any{"keyValueId": kv}},
			{"resume_keyvalue", map[string]any{"keyValueId": kv}},
		} {
			refused(call.tool, call.args)
		}
		// Both suspend_service and resume_service enforce protected-environment
		// Admin checks in suspended states too (user-suspended and billing-held),
		// matching GraphQL and REST (w9/m801, w31/485).
		var web appv1alpha1.App
		if err := srv.Apps.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &web); err != nil {
			t.Fatal(err)
		}
		web.Spec.Suspended = true
		web.Annotations = map[string]string{core.AnnotUserSuspended: "2026-12-05T00:00:00Z"}
		if err := srv.Apps.Client.Update(context.Background(), &web); err != nil {
			t.Fatal(err)
		}
		refused("suspend_service", map[string]any{"serviceId": service})
		refused("resume_service", map[string]any{"serviceId": service})

		web.Annotations = map[string]string{core.AnnotFreeHoursSuspended: "2026-12"}
		if err := srv.Apps.Client.Update(context.Background(), &web); err != nil {
			t.Fatal(err)
		}
		refused("suspend_service", map[string]any{"serviceId": service})
		refused("resume_service", map[string]any{"serviceId": service})
	})
}

// TestLinkedEnvGroupValuesRefuseADeveloperOnEverySurface: a workspace
// environment group that a service in a protected environment links answers a
// Developer as a group in that environment does. Its values are withheld from
// the REST read, every reveal, write and link is refused with the action named
// (and over GraphQL and MCP the code), envGroupActions says so first, and a
// Blueprint is told which environment the group reaches.
func TestLinkedEnvGroupValuesRefuseADeveloperOnEverySurface(t *testing.T) {
	web, staging := ownedApp("web", "tea-a"), ownedApp("staging", "tea-a")
	web.Labels[core.LabelAppID], staging.Labels[core.LabelAppID] = ids.New(ids.Service), ids.New(ids.Service)
	web.Labels[core.LabelEnvironment] = "env-1"
	base := &core.Base{Client: fakeClient(web, staging), Namespace: "default", Workspace: twoWorkspaceResolver{}, Authz: allowOwnChecker{}}
	handler, srv := serverWith(t, base, Deps{
		DeployStore: &conformDeployStore{}, Store: protectedLifecycleStore{status: core.ProtectedStatusProtected},
		Secrets: newMemSecretStore(), EnvGroupsStore: envgroupstest.New(),
	})
	created := do(t, handler, http.MethodPost, "/v1/env-groups", testToken, fmt.Sprintf(
		`{"name":"shared","ownerId":"tea-a","envVars":[{"key":"API_KEY","value":"s3cret"}],"secretFiles":[{"name":"cert.pem","content":"s3cret"}],"serviceIds":[%q]}`,
		web.Labels[core.LabelAppID]))
	var group struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &group); err != nil || created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body)
	}
	path, service := "/v1/env-groups/"+group.ID, staging.Labels[core.LabelAppID]
	if res := do(t, handler, http.MethodGet, path, testToken, ""); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "s3cret") {
		t.Fatalf("an Admin's GET = %d %s, want the values", res.Code, res.Body)
	}
	base.Authz = developerChecker{}

	t.Run("REST", func(t *testing.T) {
		res := do(t, handler, http.MethodGet, path, testToken, "")
		if body := res.Body.String(); res.Code != http.StatusOK || strings.Contains(body, "s3cret") || strings.Contains(body, "envVars") || strings.Contains(body, "secretFiles") {
			t.Errorf("GET = %d %s, want the group without its values", res.Code, body)
		}
		for _, call := range []struct{ method, path, body string }{
			{http.MethodGet, path + "/env-vars/API_KEY", ""},
			{http.MethodGet, path + "/secret-files/cert.pem", ""},
			{http.MethodPut, path + "/env-vars/API_KEY", `{"value":"x"}`},
			{http.MethodDelete, path + "/env-vars/API_KEY", ""},
			{http.MethodPut, path + "/secret-files/cert.pem", `{"content":"x"}`},
			{http.MethodDelete, path + "/secret-files/cert.pem", ""},
			{http.MethodPut, path + "/env-vars", `[{"key":"API_KEY","value":"x"}]`},
			{http.MethodPatch, path + "/contents", `{"envVars":[{"key":"API_KEY","value":"x"}],"saveMode":"deploy"}`},
			{http.MethodPost, path + "/clone", `{"name":"copy"}`},
			{http.MethodPost, path + "/services/" + service, ""},
			{http.MethodDelete, path, ""},
		} {
			res := do(t, handler, call.method, call.path, testToken, call.body)
			if body := res.Body.String(); res.Code != http.StatusForbidden || !strings.Contains(body, "only workspace Admins can") || strings.Contains(body, "s3cret") {
				t.Errorf("%s %s = %d %s, want 403 naming the action", call.method, call.path, res.Code, body)
			}
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		for _, query := range []string{
			`{envGroupVar(id:%q,key:"API_KEY"){value}}`,
			`{envGroupSecretFile(id:%q,name:"cert.pem"){content}}`,
			`mutation{setEnvGroupVar(id:%q,key:"API_KEY",value:"x")}`,
			`mutation{deleteEnvGroupSecretFile(id:%q,name:"cert.pem")}`,
			`mutation{patchEnvGroupEnvironment(id:%q,envVars:[{key:"API_KEY",value:"x"}],saveMode:"deploy"){revision}}`,
			`mutation{cloneEnvGroup(id:%q,name:"copy"){id}}`,
			`mutation{linkEnvGroup(id:%q,serviceId:"` + service + `"){deployId}}`,
		} {
			out := graphQL(t, handler, fmt.Sprintf(query, group.ID))
			if raw, _ := json.Marshal(out); graphqlCode(out) != core.ProtectedPlacementCode || strings.Contains(string(raw), "s3cret") {
				t.Errorf("%s answered %s, want %s", query, raw, core.ProtectedPlacementCode)
			}
		}
		raw, _ := json.Marshal(graphQL(t, handler, fmt.Sprintf(`{envGroupActions(id:%q,ownerId:"tea-a"){action outcome reason}}`, group.ID)))
		if got := strings.Count(string(raw), core.ReasonProtectedEnvironmentAdmin); got != 4 {
			t.Errorf("envGroupActions = %s, want its four rows an Admin's", raw)
		}
	})

	t.Run("MCP", func(t *testing.T) {
		id := core.Identity{Subject: "dana", Method: "session"}
		for tool, args := range map[string]map[string]any{
			"get_env_group_var":           {"key": "API_KEY"},
			"get_env_group_secret_file":   {"name": "cert.pem"},
			"set_env_group_var":           {"key": "API_KEY", "value": "x"},
			"delete_env_group_var":        {"key": "API_KEY"},
			"patch_env_group_environment": {"envVars": []map[string]any{{"key": "API_KEY", "value": "x"}}, "saveMode": "deploy"},
			"clone_env_group":             {"name": "copy", "targetWorkspaceId": "tea-a"},
			"link_env_group":              {"serviceId": service},
		} {
			args["id"] = group.ID
			res := mcpCall(t, srv, id, tool, args)
			if text := mcpText(res); !res.IsError || !strings.HasPrefix(text, core.ProtectedPlacementCode+":") || strings.Contains(text, "s3cret") {
				t.Errorf("%s = %q (error %t), want the %s refusal", tool, text, res.IsError, core.ProtectedPlacementCode)
			}
		}
	})

	t.Run("Blueprint", func(t *testing.T) {
		ctx := core.WithIdentity(core.WithWorkspace(context.Background(), "tea-a"), core.Identity{Subject: "dana", Method: "session"})
		if got, err := srv.Apps.EnvGroupProtectedLink(ctx, group.ID); err != nil || got != "env-1" {
			t.Errorf("the group reaches %q (%v), want env-1", got, err)
		}
	})
}
