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

package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The keys these tests send, Datadog's 32-character shape and plainly no
// credential. Neither may appear in any answer, error or audit row (w6/m1097).
var (
	datadogKey      = strings.Repeat("a", 32)
	datadogOtherKey = strings.Repeat("b", 32)
)

// datadogSurface drives one API surface: create, update and the GraphQL
// hasDatadogAPIKey read, each answering the raw text a client would see.
type datadogSurface struct {
	name string
	// create creates a database named name with the given key and site
	// (nil omits it) and returns its id, or the refusal's text.
	create func(t *testing.T, svc *Service, name string, key, site *string) (id, refusal string)
	// update sends key and site (nil omits it) to the database and returns
	// the refusal's text, "" on success.
	update func(t *testing.T, svc *Service, id string, key, site *string) string
}

func datadogFields(key, site *string, keyName string) map[string]any {
	out := map[string]any{}
	if key != nil {
		out[keyName] = *key
	}
	if site != nil {
		out["datadogSite"] = *site
	}
	return out
}

func datadogSurfaces() []datadogSurface {
	return []datadogSurface{
		{
			name: "REST",
			create: func(t *testing.T, svc *Service, name string, key, site *string) (string, string) {
				body := datadogFields(key, site, "datadogAPIKey")
				body["name"], body["plan"], body["version"] = name, "basic-256mb", "16"
				raw, _ := json.Marshal(body)
				res := serveREST(svc, http.MethodPost, "/v1/postgres", string(raw))
				if res.Code != http.StatusCreated {
					return "", res.Body.String()
				}
				var out struct{ ID string }
				_ = json.Unmarshal(res.Body.Bytes(), &out)
				assertNoDatadogKey(t, "REST create answer", res.Body.String())
				return out.ID, ""
			},
			update: func(t *testing.T, svc *Service, id string, key, site *string) string {
				raw, _ := json.Marshal(datadogFields(key, site, "datadogAPIKey"))
				res := serveREST(svc, http.MethodPatch, "/v1/postgres/"+id, string(raw))
				assertNoDatadogKey(t, "REST update answer", res.Body.String())
				if res.Code != http.StatusOK {
					return res.Body.String()
				}
				return ""
			},
		},
		{
			name: "GraphQL",
			create: func(t *testing.T, svc *Service, name string, key, site *string) (string, string) {
				vars := datadogFields(key, site, "datadogAPIKey")
				vars["name"] = name
				res := datadogGQL(t, svc, `mutation($name:String!, $datadogAPIKey:String, $datadogSite:String) {
					createDatabase(name:$name, plan:"basic-256mb", datadogAPIKey:$datadogAPIKey, datadogSite:$datadogSite) { id hasDatadogAPIKey }
				}`, vars)
				if len(res.Errors) > 0 {
					return "", fmt.Sprint(res.Errors[0].Extensions["code"], " ", res.Errors[0].Message)
				}
				return res.Data.(map[string]any)["createDatabase"].(map[string]any)["id"].(string), ""
			},
			update: func(t *testing.T, svc *Service, id string, key, site *string) string {
				if key == nil {
					// Render's mutation always carries a key; a site alone
					// is REST's and MCP's form only.
					return "skip"
				}
				vars := datadogFields(key, site, "datadogAPIKey")
				vars["id"] = id
				res := datadogGQL(t, svc, `mutation($id:String!, $datadogAPIKey:String!, $datadogSite:String) {
					updateDatabaseDatadogAPIKey(id:$id, datadogAPIKey:$datadogAPIKey, datadogSite:$datadogSite) { id hasDatadogAPIKey }
				}`, vars)
				if len(res.Errors) > 0 {
					return fmt.Sprint(res.Errors[0].Extensions["code"], " ", res.Errors[0].Message)
				}
				return ""
			},
		},
		{
			name: "MCP",
			create: func(t *testing.T, svc *Service, name string, key, site *string) (string, string) {
				args := datadogFields(key, site, "datadogAPIKey")
				args["name"], args["plan"], args["version"] = name, "basic-256mb", 16
				res := datadogMCP(t, svc, "create_postgres", args)
				if res.IsError {
					return "", res.Content[0].(*mcp.TextContent).Text
				}
				raw, _ := json.Marshal(res.StructuredContent)
				var out struct{ ID string }
				_ = json.Unmarshal(raw, &out)
				return out.ID, ""
			},
			update: func(t *testing.T, svc *Service, id string, key, site *string) string {
				args := datadogFields(key, site, "datadogAPIKey")
				args["postgresId"] = id
				res := datadogMCP(t, svc, "update_postgres", args)
				if res.IsError {
					return res.Content[0].(*mcp.TextContent).Text
				}
				return ""
			},
		},
	}
}

func datadogGQL(t *testing.T, svc *Service, query string, vars map[string]any) *graphql.Result {
	t.Helper()
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"), RequestString: query, VariableValues: vars})
	raw, _ := json.Marshal(res)
	assertNoDatadogKey(t, "GraphQL answer", string(raw))
	return res
}

func datadogMCP(t *testing.T, svc *Service, tool string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	session, cleanup := pgMCPSession(t, svc)
	defer cleanup()
	res, err := session.CallTool(ctxAs("user-a"), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(res)
	assertNoDatadogKey(t, "MCP "+tool+" answer", string(raw))
	return res
}

func assertNoDatadogKey(t *testing.T, where, text string) {
	t.Helper()
	for _, key := range []string{datadogKey, datadogOtherKey} {
		if strings.Contains(text, key) {
			t.Fatalf("%s carries the Datadog API key: %s", where, text)
		}
	}
}

// datadogKeySecrets reads the key Secrets the database has, by name.
func datadogKeySecrets(t *testing.T, cl client.Client, id string) map[string]string {
	t.Helper()
	var list corev1.SecretList
	if err := cl.List(context.Background(), &list, client.MatchingLabels{labelDatadogAPIKeyOf: id}); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, sec := range list.Items {
		if len(sec.OwnerReferences) != 1 || sec.OwnerReferences[0].Name != id {
			t.Fatalf("key Secret %s is not owned by %s: %+v", sec.Name, id, sec.OwnerReferences)
		}
		out[sec.Name] = string(sec.Data[appv1alpha1.DatadogAPIKeySecretKey])
	}
	return out
}

func hasDatadogAPIKey(t *testing.T, svc *Service, id string) bool {
	t.Helper()
	res := datadogGQL(t, svc, `query($id:String!) { database(id:$id) { hasDatadogAPIKey } }`, map[string]any{"id": id})
	if len(res.Errors) > 0 {
		t.Fatalf("database read: %v", res.Errors)
	}
	return res.Data.(map[string]any)["database"].(map[string]any)["hasDatadogAPIKey"].(bool)
}

// TestDatadogMonitoringOnEverySurface pins w6/m1097 t002: REST, GraphQL and
// MCP set a key at a site, change it, move it and remove it, each change
// restarting the database, as Render's PATCH "Restarts Postgres on change".
// The key lives only in a Secret the database owns, and only
// hasDatadogAPIKey says whether one is set.
func TestDatadogMonitoringOnEverySurface(t *testing.T) {
	for _, surface := range datadogSurfaces() {
		t.Run(surface.name, func(t *testing.T) {
			svc, cl := newService()
			sink := &webhookAuditSink{}
			svc.Audit = sink
			// Render's dashboard id for EU1 is EU.
			key, eu := datadogKey, "EU"
			id, refusal := surface.create(t, svc, "watched", &key, &eu)
			if refusal != "" {
				t.Fatalf("create with a key: %s", refusal)
			}
			d := getDatabase(t, cl, id)
			if d.Spec.Datadog == nil || d.Spec.Datadog.Site != "EU1" || d.Spec.RestartedAt != "" {
				t.Fatalf("created spec = %+v restartedAt=%q, want site EU1 and no restart", d.Spec.Datadog, d.Spec.RestartedAt)
			}
			secrets := datadogKeySecrets(t, cl, id)
			if len(secrets) != 1 || secrets[d.Spec.Datadog.APIKeySecretName] != datadogKey {
				t.Fatalf("key Secrets after create = %v, want the key in %s", secrets, d.Spec.Datadog.APIKeySecretName)
			}
			if !hasDatadogAPIKey(t, svc, id) {
				t.Fatal("hasDatadogAPIKey = false after create with a key")
			}

			// The same key again changes nothing and restarts nothing.
			if refusal := surface.update(t, svc, id, &key, &eu); refusal != "" {
				t.Fatalf("same key again: %s", refusal)
			}
			if again := getDatabase(t, cl, id); again.Spec.RestartedAt != "" {
				t.Fatalf("the same key restarted the database: %q", again.Spec.RestartedAt)
			}

			// A new key: a new Secret, the old one gone, and a restart.
			other, us5 := datadogOtherKey, "us5"
			if refusal := surface.update(t, svc, id, &other, &us5); refusal != "" {
				t.Fatalf("new key: %s", refusal)
			}
			d = getDatabase(t, cl, id)
			if d.Spec.Datadog == nil || d.Spec.Datadog.Site != "US5" || d.Spec.RestartedAt == "" {
				t.Fatalf("after a new key spec = %+v restartedAt=%q, want US5 and a restart", d.Spec.Datadog, d.Spec.RestartedAt)
			}
			secrets = datadogKeySecrets(t, cl, id)
			if len(secrets) != 1 || secrets[d.Spec.Datadog.APIKeySecretName] != datadogOtherKey {
				t.Fatalf("key Secrets after a new key = %v", secrets)
			}

			// A site alone moves the key (REST and MCP), and restarts again.
			restarted := d.Spec.RestartedAt
			us3 := "US3"
			if refusal := surface.update(t, svc, id, nil, &us3); refusal != "skip" {
				if refusal != "" {
					t.Fatalf("site alone: %s", refusal)
				}
				d = getDatabase(t, cl, id)
				if d.Spec.Datadog.Site != "US3" || d.Spec.RestartedAt == restarted {
					t.Fatalf("after a site alone spec = %+v restartedAt=%q", d.Spec.Datadog, d.Spec.RestartedAt)
				}
			}

			// An unknown site is refused by name and changes nothing.
			before := getDatabase(t, cl, id)
			ap1 := "AP1"
			if refusal := surface.update(t, svc, id, &key, &ap1); !strings.Contains(refusal, "POSTGRES_DATADOG_SITE_UNKNOWN") && !strings.Contains(refusal, "datadogSite must be one of US1, US3, US5, EU1") {
				t.Fatalf("site AP1 = %q, want the named refusal", refusal)
			}
			if after := getDatabase(t, cl, id); after.ResourceVersion != before.ResourceVersion {
				t.Fatal("a refused site changed the database")
			}

			// An empty key removes it, with a restart, and its Secret.
			empty := ""
			restarted = before.Spec.RestartedAt
			if refusal := surface.update(t, svc, id, &empty, &empty); refusal != "" {
				t.Fatalf("empty key: %s", refusal)
			}
			d = getDatabase(t, cl, id)
			if d.Spec.Datadog != nil || d.Spec.RestartedAt == restarted {
				t.Fatalf("after removal spec = %+v restartedAt=%q, want none and a restart", d.Spec.Datadog, d.Spec.RestartedAt)
			}
			if secrets := datadogKeySecrets(t, cl, id); len(secrets) != 0 {
				t.Fatalf("key Secrets after removal = %v", secrets)
			}
			if hasDatadogAPIKey(t, svc, id) {
				t.Fatal("hasDatadogAPIKey = true after removal")
			}

			raw, _ := json.Marshal(sink.events)
			assertNoDatadogKey(t, "audit rows", string(raw))

			// A create refuses an unknown site before writing anything.
			if _, refusal := surface.create(t, svc, "refused", &key, &ap1); !strings.Contains(refusal, "POSTGRES_DATADOG_SITE_UNKNOWN") && !strings.Contains(refusal, "datadogSite must be one of") {
				t.Fatalf("create with AP1 = %q, want the named refusal", refusal)
			}
			var list appv1alpha1.DatabaseList
			if err := cl.List(context.Background(), &list); err != nil || len(list.Items) != 1 {
				t.Fatalf("databases after a refused create = %d (%v), want 1", len(list.Items), err)
			}
		})
	}
}

// TestDatadogCreateWithoutAKeyIsUnchanged: a create that sends no key, or an
// empty one, has no monitoring and no key Secret, and omitting the site with
// a key reports to US1, Render's default.
func TestDatadogCreateDefaults(t *testing.T) {
	svc, cl := newService()
	plain := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"plain","version":"16","plan":"basic-256mb"}`)
	empty := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"empty","version":"16","plan":"basic-256mb","datadogAPIKey":"","datadogSite":""}`)
	keyed := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"keyed","version":"16","plan":"basic-256mb","datadogAPIKey":"`+datadogKey+`"}`)
	for _, res := range []*struct {
		code int
		body string
	}{{plain.Code, plain.Body.String()}, {empty.Code, empty.Body.String()}, {keyed.Code, keyed.Body.String()}} {
		if res.code != http.StatusCreated {
			t.Fatalf("create = %d %s", res.code, res.body)
		}
	}
	var list appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	for _, d := range list.Items {
		switch d.Spec.Name {
		case "plain", "empty":
			if d.Spec.Datadog != nil || len(datadogKeySecrets(t, cl, d.Name)) != 0 {
				t.Fatalf("%s has monitoring: %+v", d.Spec.Name, d.Spec.Datadog)
			}
		case "keyed":
			if d.Spec.Datadog == nil || d.Spec.Datadog.Site != appv1alpha1.DatadogDefaultSite {
				t.Fatalf("keyed monitoring = %+v, want US1", d.Spec.Datadog)
			}
		}
	}
}

// TestDatadogUpdateRefusals: a site with no key to move, a key no Datadog key
// looks like, and a database one of whose own roles is datadog are each
// refused by name, while an empty site alone and an omitted pair change
// nothing.
func TestDatadogUpdateRefusals(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "dpg-plain")
	cases := []struct{ body, want string }{
		{`{"datadogSite":"US3"}`, "POSTGRES_DATADOG_KEY_REQUIRED"},
		{`{"datadogAPIKey":"has space"}`, "POSTGRES_DATADOG_API_KEY_INVALID"},
		{`{"datadogAPIKey":"` + strings.Repeat("a", 257) + `"}`, "POSTGRES_DATADOG_API_KEY_INVALID"},
	}
	for _, tc := range cases {
		res := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-plain", tc.body)
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), tc.want) {
			t.Fatalf("PATCH %s = %d %s, want 400 %s", tc.body, res.Code, res.Body.String(), tc.want)
		}
	}
	before := getDatabase(t, cl, "dpg-plain")
	if res := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-plain", `{"datadogSite":""}`); res.Code != http.StatusOK {
		t.Fatalf("empty site alone = %d %s", res.Code, res.Body.String())
	}
	if after := getDatabase(t, cl, "dpg-plain"); after.ResourceVersion != before.ResourceVersion {
		t.Fatal("an empty site alone changed the database")
	}

	seedDatabaseSpec(t, cl, "dpg-roles", appv1alpha1.DatabaseSpec{Name: "roles", Plan: "basic-256mb",
		Users: []appv1alpha1.DatabaseUser{{Name: appv1alpha1.DatadogMonitorRole}}}, false)
	res := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-roles", `{"datadogAPIKey":"`+datadogKey+`"}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "POSTGRES_DATADOG_ROLE_TAKEN") {
		t.Fatalf("key on a database with a datadog role = %d %s", res.Code, res.Body.String())
	}
	if len(datadogKeySecrets(t, cl, "dpg-roles")) != 0 {
		t.Fatal("a refused key left a Secret")
	}
}

// TestDatadogUsernameIsReservedOnCreate: a new database cannot take the
// username datadog on any surface, nor a new credential, as Render refuses
// it, because the agent's role takes the name (w6/m1097).
func TestDatadogUsernameIsReservedOnCreate(t *testing.T) {
	for _, surface := range []string{"REST", "MCP"} {
		svc, _ := newService()
		_, code := admissionCreateCall(t, svc, surface, CreatePostgresRequest{Name: "named", Plan: "basic-256mb", Version: ptrTo("16"), DatabaseUser: "datadog"})
		if code != "POSTGRES_IDENTIFIER_RESERVED" {
			t.Fatalf("%s create with databaseUser datadog = %q, want POSTGRES_IDENTIFIER_RESERVED", surface, code)
		}
	}
	svc, cl := newService()
	res := datadogGQL(t, svc, `mutation { createDatabase(name:"named", plan:"basic-256mb", databaseUser:"datadog") { id } }`, nil)
	if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != "POSTGRES_IDENTIFIER_RESERVED" {
		t.Fatalf("GraphQL create with databaseUser datadog = %+v", res.Errors)
	}
	var list appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &list); err != nil || len(list.Items) != 0 {
		t.Fatalf("a refused create wrote %d databases (%v)", len(list.Items), err)
	}
	err := ValidateRoleIdentifier("name", "datadog")
	if err == nil || !strings.Contains(err.Error(), "reserved for Datadog monitoring") {
		t.Fatalf("credential named datadog = %v", err)
	}
}

// TestRecoveryCopiesDatadogByRendersRule pins w6/m1097 t004 on REST, GraphQL
// and MCP: an omitted key copies the source's key and site, a given key
// replaces it, and an empty key copies none.
func TestRecoveryCopiesDatadogByRendersRule(t *testing.T) {
	type recoverCall func(t *testing.T, svc *Service, fields map[string]any) string
	surfaces := map[string]recoverCall{
		"REST": func(t *testing.T, svc *Service, fields map[string]any) string {
			body := map[string]any{"restoreName": "restored"}
			for k, v := range fields {
				body[k] = v
			}
			raw, _ := json.Marshal(body)
			res := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-src/recovery", string(raw))
			assertNoDatadogKey(t, "REST recovery answer", res.Body.String())
			if res.Code != http.StatusOK {
				t.Fatalf("recovery = %d %s", res.Code, res.Body.String())
			}
			var out struct{ ID string }
			_ = json.Unmarshal(res.Body.Bytes(), &out)
			return out.ID
		},
		"GraphQL": func(t *testing.T, svc *Service, fields map[string]any) string {
			vars := map[string]any{}
			for k, v := range fields {
				if k == "datadogApiKey" {
					k = "datadogAPIKey"
				}
				vars[k] = v
			}
			res := datadogGQL(t, svc, `mutation($datadogAPIKey:String, $datadogSite:String) {
				recoverDatabase(id:"dpg-src", name:"restored", datadogAPIKey:$datadogAPIKey, datadogSite:$datadogSite) { id }
			}`, vars)
			if len(res.Errors) > 0 {
				t.Fatalf("recoverDatabase: %v", res.Errors)
			}
			return res.Data.(map[string]any)["recoverDatabase"].(map[string]any)["id"].(string)
		},
		"MCP": func(t *testing.T, svc *Service, fields map[string]any) string {
			args := map[string]any{"postgresId": "dpg-src", "name": "restored"}
			for k, v := range fields {
				args[k] = v
			}
			res := datadogMCP(t, svc, "recover_postgres", args)
			if res.IsError {
				t.Fatalf("recover_postgres: %v", res.Content[0].(*mcp.TextContent).Text)
			}
			raw, _ := json.Marshal(res.StructuredContent)
			var out struct{ ID string }
			_ = json.Unmarshal(raw, &out)
			return out.ID
		},
	}
	cases := []struct {
		name     string
		fields   map[string]any
		wantKey  string
		wantSite string
	}{
		{"omitted copies the source's", nil, datadogKey, "EU1"},
		{"given replaces it", map[string]any{"datadogApiKey": datadogOtherKey}, datadogOtherKey, "EU1"},
		{"given with a site", map[string]any{"datadogApiKey": datadogOtherKey, "datadogSite": "US3"}, datadogOtherKey, "US3"},
		{"empty copies none", map[string]any{"datadogApiKey": ""}, "", ""},
	}
	for name, call := range surfaces {
		for _, tc := range cases {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				svc, src := backedUpSource(t, "basic-256mb")
				ctx := context.Background()
				// The source has monitoring at EU, its key in its own Secret.
				change, err := resolveDatadog(src.Name, nil, datadogKeyField, new(datadogKey), new("EU1"))
				if err != nil {
					t.Fatal(err)
				}
				if err := svc.writeDatadogAPIKey(ctx, src, change); err != nil {
					t.Fatal(err)
				}
				change.apply(src)
				if err := svc.Client.Update(ctx, src); err != nil {
					t.Fatal(err)
				}
				id := call(t, svc, tc.fields)
				d := getDatabase(t, svc.Client, id)
				secrets := datadogKeySecrets(t, svc.Client, id)
				if tc.wantKey == "" {
					if d.Spec.Datadog != nil || len(secrets) != 0 {
						t.Fatalf("recovery monitoring = %+v secrets=%v, want none", d.Spec.Datadog, secrets)
					}
					return
				}
				if d.Spec.Datadog == nil || d.Spec.Datadog.Site != tc.wantSite || d.Spec.RestartedAt != "" {
					t.Fatalf("recovery monitoring = %+v restartedAt=%q, want site %s", d.Spec.Datadog, d.Spec.RestartedAt, tc.wantSite)
				}
				if len(secrets) != 1 || secrets[d.Spec.Datadog.APIKeySecretName] != tc.wantKey {
					t.Fatalf("recovery key Secrets = %d, want the key in its own %s", len(secrets), d.Spec.Datadog.APIKeySecretName)
				}
				if d.Spec.Datadog.APIKeySecretName == src.Spec.Datadog.APIKeySecretName {
					t.Fatal("the recovery shares the source's key Secret")
				}
			})
		}
	}
}

// A refused Datadog key is named as the call sent it, in the message and in
// params.field (w34-routine/631): a create and an update take datadogAPIKey, a
// recovery datadogApiKey, and GraphQL's recovery both.
func TestDatadogKeyRefusalNamesTheFieldSent(t *testing.T) {
	bad := strings.Repeat("a", 257)
	restCall := func(method, path, body string) func(*testing.T, *Service) (string, string) {
		return func(t *testing.T, svc *Service) (string, string) {
			res := serveREST(svc, method, path, body)
			var out struct {
				Message string
				Params  struct{ Field string }
			}
			if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil || res.Code != http.StatusBadRequest {
				t.Fatalf("%s %s = %d %s", method, path, res.Code, res.Body)
			}
			return out.Message, out.Params.Field
		}
	}
	gqlCall := func(query string) func(*testing.T, *Service) (string, string) {
		return func(t *testing.T, svc *Service) (string, string) {
			res := datadogGQL(t, svc, query, nil)
			if len(res.Errors) != 1 {
				t.Fatalf("%s = %+v, want one refusal", query, res.Errors)
			}
			params, _ := res.Errors[0].Extensions["params"].(map[string]any)
			if params == nil {
				params = res.Errors[0].Extensions
			}
			field, _ := params["field"].(string)
			return res.Errors[0].Message, field
		}
	}
	mcpCall := func(tool, field string, args map[string]any) func(*testing.T, *Service) (string, string) {
		return func(t *testing.T, svc *Service) (string, string) {
			res := datadogMCP(t, svc, tool, args)
			if !res.IsError {
				t.Fatalf("%s accepted the key", tool)
			}
			return res.Content[0].(*mcp.TextContent).Text, field // MCP shows no params
		}
	}
	for name, tc := range map[string]struct {
		send func(*testing.T, *Service) (string, string)
		want string
	}{
		"REST recover":              {restCall(http.MethodPost, "/v1/postgres/dpg-src/recover", `{"name":"copy","datadogApiKey":"`+bad+`"}`), "datadogApiKey"},
		"REST recovery":             {restCall(http.MethodPost, "/v1/postgres/dpg-src/recovery", `{"restoreName":"copy","datadogApiKey":"`+bad+`"}`), "datadogApiKey"},
		"MCP recover":               {mcpCall("recover_postgres", "datadogApiKey", map[string]any{"postgresId": "dpg-src", "name": "copy", "datadogApiKey": bad}), "datadogApiKey"},
		"GraphQL recover":           {gqlCall(`mutation { recoverDatabase(id:"dpg-src", name:"copy", datadogApiKey:"` + bad + `") { id } }`), "datadogApiKey"},
		"GraphQL recover, Render's": {gqlCall(`mutation { recoverDatabase(id:"dpg-src", name:"copy", datadogAPIKey:"` + bad + `") { id } }`), "datadogAPIKey"},
		"REST create":               {restCall(http.MethodPost, "/v1/postgres", `{"name":"new","version":"16","plan":"basic-256mb","datadogAPIKey":"`+bad+`"}`), "datadogAPIKey"},
		"REST update":               {restCall(http.MethodPatch, "/v1/postgres/dpg-src", `{"datadogAPIKey":"`+bad+`"}`), "datadogAPIKey"},
		"MCP update":                {mcpCall("update_postgres", "datadogAPIKey", map[string]any{"postgresId": "dpg-src", "datadogAPIKey": bad}), "datadogAPIKey"},
		"GraphQL update":            {gqlCall(`mutation { updateDatabaseDatadogAPIKey(id:"dpg-src", datadogAPIKey:"` + bad + `") { id } }`), "datadogAPIKey"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := backedUpSource(t, "basic-256mb")
			message, field := tc.send(t, svc)
			if !strings.Contains(message, tc.want+" must be a Datadog API key: at most 256 printable characters, no spaces") || field != tc.want {
				t.Errorf("refusal = %q at %q, want both to name %s", message, field, tc.want)
			}
			if strings.Contains(message, bad) {
				t.Error("the refusal repeats the key")
			}
		})
	}
}
