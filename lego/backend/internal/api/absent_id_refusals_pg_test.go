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
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// idArguments are the arguments of the MCP tools that name a resource by id,
// with the kind each names. A tool's plain `id` is idArgumentKinds'.
var idArguments = map[string]ids.Kind{
	"serviceId": ids.Service, "postgresId": ids.Postgres, "keyValueId": ids.KeyValue,
	"blueprintId": ids.Blueprint, "resourceId": ids.Service, "buildSourceId": ids.BuildSource,
	"projectId": ids.Project, "environmentId": ids.Environment, "endpointId": ids.Webhook,
	"inviteId": ids.Invite, "deployId": ids.Deploy, "buildId": ids.Build, "jobId": ids.Job,
	"runId": ids.CronRun, "diskId": ids.Disk, "attemptId": ids.WebhookDelivery, "userId": ids.Owner,
}

// idArgumentKinds is the kind a tool's plain `id` names, by the first of these
// words the tool's name holds.
var idArgumentKinds = []struct {
	word string
	kind ids.Kind
}{
	{"env_group", ids.EnvGroup}, {"webhook", ids.Webhook}, {"registry_credential", ids.RegistryCredential},
	{"ssh_key", ids.SSHKey}, {"service_event", ids.Event}, {"blueprint", ids.Blueprint},
	{"environment", ids.Environment}, {"project", ids.Project},
}

// absentKeyID has an API key id's shape (a Hydra client id).
const absentKeyID = "7f1f1d3e-0000-4000-8000-000000000000"

// absentIDServer is a server on the real store with two workspaces, own's and
// another's, and one resource of each kind in the other: elsewhere[kind].
func absentIDServer(t *testing.T, owner string) (srv *Server, own store.Tenant, elsewhere map[ids.Kind]string) {
	t.Helper()
	ctx, _, st := ownerGuardPG(t)
	workspace := func(name, owner string) store.Tenant {
		ws, err := st.CreateWorkspace(ctx, name+"-"+uniqueRunSuffix(), store.PlanPro, owner)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(ctx, ws.ID) })
		return ws
	}
	outsider := "outsider-" + uniqueRunSuffix()
	own, other := workspace("own", owner), workspace("other", outsider)

	elsewhere = map[ids.Kind]string{}
	for _, kind := range []ids.Kind{ids.Service, ids.Postgres, ids.KeyValue, ids.BuildSource, ids.EnvGroup} {
		elsewhere[kind] = ids.New(kind)
	}
	carrier := appWithID(elsewhere[ids.BuildSource], other.ID, elsewhere[ids.BuildSource])
	carrier.Spec = appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Repo: "https://github.com/acme/mono"}
	keep := func(kind ids.Kind, id string, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		elsewhere[kind] = id
	}
	now := time.Now().UTC()
	group, err := st.InsertEnvGroup(ctx, store.EnvGroup{ID: elsewhere[ids.EnvGroup], TenantID: other.ID, Name: "shared", CreatedAt: now, UpdatedAt: now})
	keep(ids.EnvGroup, group.ID, err)
	endpoint, err := st.CreateWebhookEndpoint(ctx, other.ID, "hook", "https://hooks.example.com/x", "whsec", []string{"deploy_ended"}, true, "outsider", 10)
	keep(ids.Webhook, endpoint.ID, err)
	credential, err := st.CreateRegistryCredential(ctx, store.RegistryCredential{WorkspaceID: other.ID, Name: "ghcr", Host: "ghcr.io", Username: "u", CreatedBy: "outsider"})
	keep(ids.RegistryCredential, credential.ID, err)
	project, err := st.CreateProject(ctx, other.ID, "shop")
	keep(ids.Project, project.ID, err)
	environment, err := st.CreateEnvironment(ctx, project.ID, other.ID, "prod")
	keep(ids.Environment, environment.ID, err)
	invite, err := st.CreateInvite(ctx, other.ID, "invitee@example.com", "viewer", ids.New(ids.Invite), "outsider", now.Add(time.Hour))
	keep(ids.Invite, invite.ID, err)
	blueprint, err := st.UpsertBlueprint(ctx, store.Blueprint{
		TenantID: other.ID, Name: "stack", Repo: "https://github.com/acme/stack-" + uniqueRunSuffix(),
		Branch: "main", Path: "render.yaml", Manifest: "services: []", Status: store.BlueprintStatusInSync,
	})
	keep(ids.Blueprint, ids.BlueprintPublicID(blueprint.ID), err)
	userIDs, err := st.OwnerIDsForSubjects(ctx, []string{outsider})
	keep(ids.Owner, ids.UserPublicID(userIDs[outsider]), err)

	tenants := tenancy.NewTenantService(st, nil)
	base := &core.Base{
		Client: fakeClient(
			appWithID("web", own.ID, firstServiceID),
			appWithID("other-web", other.ID, elsewhere[ids.Service]),
			ownedDB(elsewhere[ids.Postgres], other.ID),
			ownedKV(elsewhere[ids.KeyValue], other.ID),
			carrier,
		),
		Namespace: "default", Workspace: tenants,
	}
	return NewServer(base, Deps{
		Store: st, WorkspaceStore: st, MembersStore: st, SSHKeysStore: st, Secrets: newFakeRCSecretKV(),
		ProjectsStore: st, EnvironmentsStore: st, EnvGroupsStore: st, BlueprintsStore: st,
		WebhookStore: st, RegistryCredsStore: st, DeployStore: st, EventStore: st, JobStore: st,
		APIKeys: apikeys.NewHydraAPIKeys(fakeHydraURL(t)), KeyBinder: tenants,
	}), own, elsewhere
}

// absentIDArgs are the arguments of a call to tool in which every id names the
// kind's entry of named, and byID whether the tool requires one. A required
// argument that is no id is filled with a value of its type.
func absentIDArgs(t *testing.T, tool *mcp.Tool, named map[ids.Kind]string) (args map[string]any, byID bool) {
	t.Helper()
	raw, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Type any   `json:"type"`
			Enum []any `json:"enum"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	args = map[string]any{}
	for name, property := range schema.Properties {
		required := slices.Contains(schema.Required, name)
		kind, isID := idArguments[name]
		if name == "id" {
			for _, k := range idArgumentKinds {
				if strings.Contains(tool.Name, k.word) {
					kind, isID = k.kind, true
					break
				}
			}
			if !isID {
				t.Fatalf("%s takes an id of a kind this test does not know; add its word to idArgumentKinds", tool.Name)
			}
		}
		switch {
		case isID:
			args[name] = named[kind]
			// A member tool's schema leaves userId optional, so that the call
			// is authorized before a missing one is judged.
			byID = byID || required || slices.Contains(mcpResourceArguments, name) || name == "userId"
		case name == "keyId":
			args[name], byID = absentKeyID, true
		case name == "role": // judged before the member is looked up
			args[name] = "DEVELOPER"
			if strings.Contains(tool.Name, "organization") {
				args[name] = "MEMBER"
			}
		case !required:
		case len(property.Enum) > 0:
			args[name] = property.Enum[0]
		case property.Type == "string":
			args[name] = "x"
		case property.Type == "integer", property.Type == "number":
			args[name] = 1
		case property.Type == "boolean":
			args[name] = true
		case property.Type == "object":
			args[name] = map[string]any{}
		default:
			args[name] = []any{}
		}
	}
	return args, byID
}

// bareNotFound matches a not-found that does not say what it did not find:
// "not found" alone, or after a colon. Render's lists say it next, `not found:
// service: <id>` (w6/477); an id there is no kind.
var bareNotFound = regexp.MustCompile(`(^|: )not found($|[^:]|: ?$|: [a-z]{3}-)`)

// TestMCPAbsentIDNamesItsKind (w34-routine/586): every by-id MCP tool, called with ids
// nothing holds, says what kind of resource it did not find, whether the call
// names its workspace or not, so a call that names two things says which of
// them to look up again. An id another workspace holds gets the same answer in
// the workspace the call names, so the answer does not tell that it exists.
func TestMCPAbsentIDNamesItsKind(t *testing.T) {
	const owner = "absent-id-owner"
	srv, own, elsewhere := absentIDServer(t, owner)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: owner, Method: "session", Human: true})

	absent := map[ids.Kind]string{
		ids.Blueprint: ids.BlueprintPublicID(ids.New(ids.Blueprint)), ids.Owner: ids.UserPublicID(ids.New(ids.Owner)),
	}
	for _, kind := range idArguments {
		if absent[kind] == "" {
			absent[kind] = ids.New(kind)
		}
	}
	for _, k := range idArgumentKinds {
		if absent[k.kind] == "" {
			absent[k.kind] = ids.New(k.kind)
		}
	}
	foreign := maps.Clone(absent)
	maps.Copy(foreign, elsewhere)
	asAbsent := func(text string) string {
		for kind, id := range elsewhere {
			text = strings.ReplaceAll(text, id, absent[kind])
		}
		return text
	}

	// What a tool answers with the workspace named, for the kinds that once
	// answered "not found" alone.
	want := map[string]string{}
	for text, tools := range map[string][]string{
		"env group not found": {
			"get_env_group", "clone_env_group", "rename_env_group", "move_env_group", "delete_env_group", "unlink_env_group",
			"patch_env_group_environment", "update_env_group_vars", "get_env_group_var", "set_env_group_var", "delete_env_group_var",
			"get_env_group_secret_file", "set_env_group_secret_file", "delete_env_group_secret_file",
		},
		"build source not found": {
			"get_build_source", "update_build_source", "delete_build_source", "trigger_build_source_build",
			"list_build_source_builds", "get_build_source_build",
		},
		"registry credential not found": {"get_registry_credential", "update_registry_credential", "delete_registry_credential"},
		"webhook endpoint not found":    {"update_webhook_endpoint", "delete_webhook_endpoint", "list_webhook_deliveries"},
		"blueprint not found":           {"disconnect_blueprint", "sync_blueprint"},
		"Postgres not found": {
			"update_postgres", "suspend_postgres", "resume_postgres", "restart_postgres", "failover_postgres", "recover_postgres",
			"create_postgres_user", "delete_postgres_user", "create_postgres_credential", "delete_postgres_credential", "create_postgres_export",
		},
		"Key Value not found": {"update_key_value", "suspend_keyvalue", "resume_keyvalue", "enable_keyvalue_internal_auth"},
		"service not found":   {"restart_service", "cancel_deploy", "link_env_group"},
		"invite not found":    {"revoke_workspace_invite", "resend_workspace_invite"},
		"member not found":    {"change_workspace_member_role", "remove_workspace_member"},
		"SSH key not found":   {"delete_ssh_key"},
		"API key not found":   {"revoke_api_key", "update_api_key_permissions"},
	} {
		for _, tool := range tools {
			want[tool] = "NOT_FOUND: " + text
		}
	}

	// Render's by-id tools relay its REST route's 404, which names the id, and
	// no kind for a Postgres or a Blueprint (w6/500, w6/526).
	relayed := map[string]string{
		"get_service":                "service: " + absent[ids.Service],
		"list_environment_variables": "service: " + absent[ids.Service],
		"trigger_deploy":             "service: " + absent[ids.Service],
		"suspend_service":            "service: " + absent[ids.Service],
		"resume_service":             "service: " + absent[ids.Service],
		"run_cron_job":               "service: " + absent[ids.Service],
		"cancel_cron_job_run":        "service: " + absent[ids.Service],
		"get_deploy":                 "deploy " + absent[ids.Deploy] + " for service " + absent[ids.Service],
		"get_postgres":               absent[ids.Postgres],
		"query_render_postgres":      absent[ids.Postgres],
		"get_key_value":              "redisDB: " + absent[ids.KeyValue],
		"get_blueprint":              absent[ids.Blueprint],
		"plan_blueprint":             absent[ids.Blueprint],
		"approve_blueprint":          absent[ids.Blueprint],
		"update_blueprint":           absent[ids.Blueprint],
	}
	for tool, missing := range relayed {
		want[tool] = "received response code 404: not found: " + missing
	}
	want["update_blueprint"] = "The Blueprint could not be retrieved: " + want["update_blueprint"] + ". This call did not update it or start planning."

	// By-id tools that refuse the call before they look the id up.
	refusedFirst := map[string]string{
		"get_datastore_metrics": "it judges its metric types first",
		"get_metrics":           "with no workspace named it judges its metric types first, as Render's does",
	}

	swept := map[string]bool{}
	for _, tool := range listBexTools(t, srv).Tools {
		// The agent tools answer a code of their own for each kind
		// (AGENT_SESSION_NOT_FOUND), and need sandboxes to answer at all.
		if strings.Contains(tool.Name, "agent") {
			continue
		}
		args, byID := absentIDArgs(t, tool, absent)
		if !byID {
			continue
		}
		swept[tool.Name] = true
		_, callerScoped := mcpCallerScopedTools[tool.Name]
		calls := []map[string]any{args}
		if !callerScoped {
			named := maps.Clone(args)
			named["workspaceId"] = own.ID
			calls = append(calls, named)
		}
		for _, args := range calls {
			isErr, text := callResult(t, cs, tool.Name, args)
			switch _, early := refusedFirst[tool.Name]; {
			case !isErr:
				t.Errorf("%s %v succeeded: %s", tool.Name, args, text)
			case relayed[tool.Name] != "":
				if text != want[tool.Name] {
					t.Errorf("%s %v = %q, want %q", tool.Name, args, text, want[tool.Name])
				}
			case bareNotFound.MatchString(text):
				t.Errorf("%s %v = %q, which does not say what was not found", tool.Name, args, text)
			case !early && !strings.Contains(text, " not found"):
				t.Errorf("%s %v = %q, want a not-found naming its resource", tool.Name, args, text)
			}
		}
		_, last := callResult(t, cs, tool.Name, calls[len(calls)-1])
		if w, ok := want[tool.Name]; ok && last != w {
			t.Errorf("%s in its workspace = %q, want %q", tool.Name, last, w)
		}
		if callerScoped {
			continue
		}
		args, _ = absentIDArgs(t, tool, foreign)
		args["workspaceId"] = own.ID
		if isErr, text := callResult(t, cs, tool.Name, args); !isErr || asAbsent(text) != last {
			t.Errorf("%s of another workspace's = error=%t %q, want the answer an absent id gets: %q", tool.Name, isErr, text, last)
		}
	}
	for tool := range want {
		if !swept[tool] {
			t.Errorf("%s is not a by-id tool the server lists", tool)
		}
	}
	for tool := range refusedFirst {
		if !swept[tool] {
			t.Errorf("refusedFirst names %s, which is not a by-id tool the server lists", tool)
		}
	}
	if len(swept) < 100 {
		t.Errorf("swept only %d by-id tools", len(swept))
	}
}

// TestMCPTwoIDCallSaysWhichIsAbsent: link_env_group and unlink_env_group name a
// group and a service, and say which of the two they did not find.
func TestMCPTwoIDCallSaysWhichIsAbsent(t *testing.T) {
	const owner = "two-id-owner"
	srv, _, _ := absentIDServer(t, owner)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: owner, Method: "session", Human: true})
	group := callTool[struct {
		ID string `json:"id"`
	}](t, cs, "create_env_group", map[string]any{"name": "shared"})
	for _, tc := range []struct {
		tool, group, service, want string
	}{
		{"link_env_group", ids.New(ids.EnvGroup), firstServiceID, "NOT_FOUND: env group not found"},
		{"link_env_group", group.ID, ids.New(ids.Service), "NOT_FOUND: service not found"},
		{"link_env_group", group.ID, ids.New(ids.BuildSource), "NOT_FOUND: build source not found"},
		{"unlink_env_group", ids.New(ids.EnvGroup), firstServiceID, "NOT_FOUND: env group not found"},
		{"unlink_env_group", group.ID, ids.New(ids.Service), "NOT_FOUND: service not found"},
	} {
		if isErr, text := callResult(t, cs, tc.tool, map[string]any{"id": tc.group, "serviceId": tc.service}); !isErr || text != tc.want {
			t.Errorf("%s(%s, %s) = error=%t %q, want %q", tc.tool, tc.group, tc.service, isErr, text, tc.want)
		}
	}
	// The environment a call places a resource in is named like any other, with
	// nothing of the code path that looked it up (w34-routine/587).
	for tool, args := range map[string]map[string]any{
		"move_env_group":   {"id": group.ID},
		"create_env_group": {"name": "placed"},
		"create_key_value": {"name": "placed", "plan": "free"},
	} {
		args["environmentId"] = ids.New(ids.Environment)
		if isErr, text := callResult(t, cs, tool, args); !isErr || text != "NOT_FOUND: environment not found" {
			t.Errorf("%s into an absent environment = error=%t %q", tool, isErr, text)
		}
	}
	for tool, want := range map[string]string{
		"get_env_group_var": "NOT_FOUND: env var not found", "delete_env_group_var": "NOT_FOUND: env var not found",
		"get_env_group_secret_file": "NOT_FOUND: secret file not found", "delete_env_group_secret_file": "NOT_FOUND: secret file not found",
	} {
		args := map[string]any{"id": group.ID, "key": "MISSING"}
		if strings.Contains(tool, "secret_file") {
			args = map[string]any{"id": group.ID, "name": "missing.txt"}
		}
		if isErr, text := callResult(t, cs, tool, args); !isErr || text != want {
			t.Errorf("%s = error=%t %q, want %q", tool, isErr, text, want)
		}
	}
}

// TestAbsentIDOnRESTAndGraphQL: GraphQL names the kind too, and REST answers
// Render's sentence for the route (TestRESTAnswersAnAbsentIDInRendersWords),
// or the kind's name on a route of bex's own.
func TestAbsentIDOnRESTAndGraphQL(t *testing.T) {
	srv, own, _ := absentIDServer(t, "client-1")
	srv.HydraAdminURL = fakeHydraURL(t)
	// testToken is an API key; revoking an invite asks who minted it.
	srv.Members.KeyCreators = coretest.KeyCreators{"client-1": "absent-id-person"}
	h := buildHandler(t, srv)
	for _, tc := range []struct {
		kind                  ids.Kind
		method, path, restMsg string // restMsg is REST's message, <id> the id
		query, want           string
	}{
		{ids.Service, http.MethodGet, "/v1/services/%s", "not found: service: <id>", `{ service(id: "%s") { id } }`, "service not found"},
		{ids.Postgres, http.MethodGet, "/v1/postgres/%s", "not found: <id>", `{ database(id: "%s") { id } }`, "Postgres not found"},
		{ids.KeyValue, http.MethodGet, "/v1/key-value/%s", "not found: redisDB: <id>", `{ keyValue(id: "%s") { id } }`, "Key Value not found"},
		{ids.EnvGroup, http.MethodGet, "/v1/env-groups/%s", "not found: env group: <id>", `{ envGroup(id: "%s") { id } }`, "env group not found"},
		{ids.BuildSource, http.MethodGet, "/v1/build-sources/%s", "not found", `{ buildSource(id: "%s") { id } }`, "build source not found"},
		{ids.Webhook, http.MethodGet, "/v1/webhooks/%s", "not found: webhook: <id>", `{ webhookEndpoint(id: "%s") { id } }`, "webhook endpoint not found"},
		{ids.RegistryCredential, http.MethodGet, "/v1/registrycredentials/%s", "not found", `{ registryCredential(id: "%s") { id } }`, "registry credential not found"},
		{ids.Blueprint, http.MethodDelete, "/v1/blueprints/%s", "not found: <id>", `mutation { disconnectBlueprint(id: "%s") }`, "blueprint not found"},
		{ids.Invite, http.MethodDelete, "/v1/workspaces/" + own.ID + "/invites/%s", "invite not found", `mutation { revokeWorkspaceInvite(workspaceId: "` + own.ID + `", inviteId: "%s") }`, "invite not found"},
	} {
		absent := ids.New(tc.kind)
		if tc.kind == ids.Blueprint {
			absent = ids.BlueprintPublicID(absent)
		}
		restMsg := strings.ReplaceAll(tc.restMsg, "<id>", absent)
		rec := do(t, h, tc.method, fmt.Sprintf(tc.path, absent), testToken, "")
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"message":"`+restMsg+`"`) {
			t.Errorf("%s %s = %d %s, want 404 %q", tc.method, fmt.Sprintf(tc.path, absent), rec.Code, rec.Body, restMsg)
		}
		body, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(tc.query, absent)})
		rec = do(t, h, http.MethodPost, "/graphql", testToken, string(body))
		if !strings.Contains(rec.Body.String(), `"message":"`+tc.want+`"`) || !strings.Contains(rec.Body.String(), `"code":"NOT_FOUND"`) {
			t.Errorf("%s = %s, want NOT_FOUND %q", tc.query, rec.Body, tc.want)
		}
	}
}

// TestAbsentMemberAndSyncOnRESTAndGraphQL (w34-routine/609): the member
// mutations and a Blueprint's one sync name their kind in words, not the row
// they read, and a person of another workspace reads as one who does not exist.
func TestAbsentMemberAndSyncOnRESTAndGraphQL(t *testing.T) {
	srv, own, elsewhere := absentIDServer(t, "identity-1")
	srv.HydraAdminURL, srv.KratosURL = fakeHydraURL(t), fakeKratos(t).URL
	h := buildHandler(t, srv)
	graphQL := func(query, want string) {
		t.Helper()
		// A person asks: an API key with no recorded creator changes no role.
		_, _, body := gqlSession(t, h, "ory_kratos_session=live", query)
		if !strings.Contains(body, `"message":"`+want+`"`) || !strings.Contains(body, `"code":"NOT_FOUND"`) {
			t.Errorf("%s = %s, want NOT_FOUND %q", query, body, want)
		}
	}
	for _, user := range []string{ids.UserPublicID(ids.New(ids.Owner)), elsewhere[ids.Owner]} {
		graphQL(fmt.Sprintf(`mutation { changeWorkspaceMemberRole(workspaceId: %q, userId: %q, role: "DEVELOPER") { userId } }`, own.ID, user), "member not found")
		graphQL(fmt.Sprintf(`mutation { removeWorkspaceMember(workspaceId: %q, userId: %q) }`, own.ID, user), "member not found")
		path := "/v1/owners/" + own.ID + "/members/" + user
		for method, body := range map[string]string{http.MethodPatch: `{"role":"DEVELOPER"}`, http.MethodDelete: ""} {
			r, rec := httptest.NewRequest(method, path, strings.NewReader(body)), httptest.NewRecorder()
			r.Header.Set("Content-Type", "application/json")
			withSession(r)
			h.ServeHTTP(rec, r)
			if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"message":"member not found"`) {
				t.Errorf("%s %s = %d %s, want 404 member not found", method, path, rec.Code, rec.Body)
			}
		}
		// A role the contract would refuse, written in another letter case,
		// is refused before anybody is looked up.
		r, rec := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(`{"role":"DEVELOPER","ROLE":"NOPE"}`)), httptest.NewRecorder()
		r.Header.Set("Content-Type", "application/json")
		withSession(r)
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"message":"request body field \"ROLE\" must be spelled \"role\""`) {
			t.Errorf("PATCH %s with a role in another case = %d %s, want 400", path, rec.Code, rec.Body)
		}
	}

	blueprint, err := srv.Apps.Blueprints.(*store.PGStore).UpsertBlueprint(t.Context(), store.Blueprint{
		TenantID: own.ID, Name: "stack", Repo: "https://github.com/acme/stack-" + uniqueRunSuffix(),
		Branch: "main", Path: "render.yaml", Manifest: "services: []", Status: store.BlueprintStatusInSync,
	})
	if err != nil {
		t.Fatal(err)
	}
	graphQL(fmt.Sprintf(`{ blueprintSync(id: %q, syncId: %q) { id } }`,
		ids.BlueprintPublicID(blueprint.ID), ids.BlueprintSyncPublicID(ids.New(ids.BlueprintSync))), "Blueprint sync not found")
}

// renderAnswer is a REST refusal's status and message. In a want, <id> stands
// for the id the request named, repeated only when it is made of an id's
// characters (ADR006): otherwise it is left out with the ": " or " " before it.
type renderAnswer struct {
	status int
	msg    string
}

func (a renderAnswer) naming(id string) renderAnswer {
	if regexp.MustCompile(`^[0-9a-z-]{0,64}$`).MatchString(id) {
		return renderAnswer{a.status, strings.ReplaceAll(a.msg, "<id>", id)}
	}
	return renderAnswer{a.status, regexp.MustCompile(`(: | )<id>`).ReplaceAllString(a.msg, "")}
}

// TestRESTAnswersAnAbsentIDInRendersWords (w6/390, w6/409): every GET Render's
// REST was read on (live, read-only, 2026-12-25) answers a resource it cannot
// find in Render's sentence for that route, for a well-formed id nothing holds,
// for ids of other shapes, and for an id another workspace holds where the
// route answers it as not found; a write takes its kind's sentence. GraphQL and
// MCP keep the kind's name (TestAbsentIDOnRESTAndGraphQL,
// TestMCPAbsentIDNamesItsKind).
func TestRESTAnswersAnAbsentIDInRendersWords(t *testing.T) {
	srv, own, elsewhere := absentIDServer(t, "client-1")
	srv.HydraAdminURL = fakeHydraURL(t)
	h := buildHandler(t, srv)
	nf := func(msg string) renderAnswer { return renderAnswer{http.StatusNotFound, msg} }
	bad := func(msg string) renderAnswer { return renderAnswer{http.StatusBadRequest, msg} }
	check := func(t *testing.T, method, path string, want renderAnswer) {
		t.Helper()
		rec := do(t, h, method, path, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != want.status || body.Message != want.msg {
			t.Errorf("%s %s = %d %s, want %d %q", method, path, rec.Code, rec.Body, want.status, want.msg)
		}
	}

	t.Run("a service", func(t *testing.T) {
		const name, upper = "nonexistent", "SRV-Upper_1"
		serviceIDs := []string{ids.New(ids.Service), ids.New(ids.CronJob), name, upper}
		deploy, job, domain := ids.New(ids.Deploy), ids.New(ids.Job), ids.New(ids.Domain)
		service := nf("not found: service: <id>")
		resource := nf("not found: resource not found: <id>")
		for _, tc := range []struct {
			path   string // %s is the service id
			want   renderAnswer
			except map[string]renderAnswer // an id's own answer
		}{
			{path: "/v1/services/%s", want: service},
			{path: "/v1/services/%s/deploys", want: nf("not found: service <id>")},
			{path: "/v1/services/%s/deploys/" + deploy, want: nf("not found: deploy " + deploy + " for service <id>")},
			{path: "/v1/services/%s/env-vars", want: service, except: map[string]renderAnswer{name: resource, upper: resource}},
			{path: "/v1/services/%s/env-vars/FOO", want: service, except: map[string]renderAnswer{name: resource, upper: resource}},
			{path: "/v1/services/%s/secret-files", want: service, except: map[string]renderAnswer{name: resource, upper: resource}},
			{path: "/v1/services/%s/secret-files/foo.txt", want: service, except: map[string]renderAnswer{name: resource, upper: resource}},
			{path: "/v1/services/%s/custom-domains", want: bad("service not found: <id>")},
			{path: "/v1/services/%s/custom-domains/" + domain, want: nf("not found: custom domain: " + domain)},
			{path: "/v1/services/%s/custom-domains/shop", want: nf("not found: customdomains: shop")},
			{path: "/v1/services/%s/custom-domains/shop.example.com", want: nf("not found: customdomains")},
			{path: "/v1/services/%s/events", want: service},
			{path: "/v1/services/%s/headers", want: service},
			{path: "/v1/services/%s/instances", want: service, except: map[string]renderAnswer{
				serviceIDs[1]: bad("cannot list instances for cronjobs"), name: bad("invalid service ID"), upper: bad("invalid service ID"),
			}},
			{path: "/v1/services/%s/jobs", want: service},
			{path: "/v1/services/%s/jobs/" + job, want: nf("not found: job: " + job)},
			{path: "/v1/services/%s/outbound-ips", want: service},
			{path: "/v1/services/%s/routes", want: service},
			{path: "/v1/notification-settings/overrides/services/%s", want: service},
		} {
			for _, id := range serviceIDs {
				want, ok := tc.except[id]
				if !ok {
					want = tc.want
				}
				check(t, http.MethodGet, fmt.Sprintf(tc.path, id), want.naming(id))
			}
		}
		// Render's writes were not read: they take the kind's sentence.
		for _, id := range serviceIDs {
			check(t, http.MethodDelete, "/v1/services/"+id, service.naming(id))
			check(t, http.MethodPost, "/v1/services/"+id+"/restart", service.naming(id))
		}
	})

	t.Run("what a service does not have", func(t *testing.T) {
		// A deploy, a job and a custom domain are looked up alone, so a service
		// that exists answers as one that does not; a variable or a secret file
		// it does not have is `not found: <key>`.
		deploy, job, domain := ids.New(ids.Deploy), ids.New(ids.Job), ids.New(ids.Domain)
		for path, want := range map[string]renderAnswer{
			"/deploys/" + deploy:        nf("not found: deploy " + deploy + " for service " + firstServiceID),
			"/jobs/" + job:              nf("not found: job: " + job),
			"/jobs/nonexistent":         nf("not found: job: nonexistent"),
			"/custom-domains/" + domain: nf("not found: custom domain: " + domain),
			"/custom-domains/shop":      nf("not found: customdomains: shop"),
			"/env-vars/nope":            nf("not found: nope"),
			"/env-vars/NOPE_X":          nf("not found"),
			"/secret-files/nope":        nf("not found: nope"),
			"/secret-files/nope.txt":    nf("not found"),
		} {
			check(t, http.MethodGet, "/v1/services/"+firstServiceID+path, want)
		}
	})

	t.Run("each other kind", func(t *testing.T) {
		blueprint := func() string { return ids.BlueprintPublicID(ids.New(ids.Blueprint)) }
		for _, tc := range []struct {
			kind  ids.Kind
			paths []string // %s is the id
			want  renderAnswer
			// shapes are ids of other shapes the route reads, which Render
			// looks up all the same, even where its document pins the id's
			// prefix (w6/409).
			shapes []string
		}{
			{ids.Postgres, []string{
				"/v1/postgres/%s", "/v1/postgres/%s/connection-info", "/v1/postgres/%s/credentials", "/v1/postgres/%s/recovery",
				"/v1/postgres/%s/parameter-overrides", "/v1/postgres/%s/query/processes", "/v1/postgres/%s/query/sizes",
				"/v1/postgres/%s/query/table-scans", "/v1/postgres/%s/query/top-queries",
			}, nf("not found: <id>"), []string{"nonexistent", "DPG_Upper"}},
			{ids.Postgres, []string{"/v1/postgres/%s/export"}, nf("not found"), []string{"nonexistent"}},
			{ids.KeyValue, []string{"/v1/key-value/%s", "/v1/key-value/%s/connection-info", "/v1/redis/%s", "/v1/redis/%s/connection-info"},
				nf("not found: redisDB: <id>"), []string{"nonexistent", "RED_Upper"}},
			{ids.EnvGroup, []string{"/v1/env-groups/%s", "/v1/env-groups/%s/env-vars/FOO", "/v1/env-groups/%s/secret-files/foo.txt"},
				nf("not found: env group: <id>"), []string{"nonexistent", "EVG_Upper"}},
			{ids.RegistryCredential, []string{"/v1/registrycredentials/%s"}, nf("not found"), []string{"nonexistent"}},
			{ids.Webhook, []string{"/v1/webhooks/%s", "/v1/webhooks/%s/events"}, nf("not found: webhook: <id>"),
				[]string{"nonexistent", "whk-short", "WHK_X"}},
			{ids.Blueprint, []string{"/v1/blueprints/%s", "/v1/blueprints/%s/syncs"}, nf("not found: <id>"),
				[]string{"nonexistent", "exs-short", ids.New(ids.Blueprint)}},
			{ids.BuildSource, []string{
				"/v1/build-sources/%s", "/v1/build-sources/%s/builds", "/v1/build-sources/%s/builds/" + ids.New(ids.Build),
				"/v1/build-sources/%s/env-vars", "/v1/build-sources/%s/env-vars/FOO", "/v1/build-sources/%s/secret-files",
				"/v1/build-sources/%s/secret-files/foo",
			}, nf("not found"), []string{"nonexistent"}},
			{ids.Project, []string{"/v1/projects/%s"}, nf("not found: project: <id>"), []string{"nonexistent", "PRJ_Upper"}},
			{ids.Environment, []string{"/v1/environments/%s"}, nf("not found: environment: <id>"), []string{"nonexistent", "EVM_Upper"}},
			{ids.Disk, []string{"/v1/disks/%s"}, nf("not found"), []string{"dsk-short", "DSK_X"}},
			{ids.Disk, []string{"/v1/disks/%s/snapshots"}, nf("not found"), []string{"nonexistent"}},
			{ids.Event, []string{"/v1/events/%s"}, nf("not found: event: <id>"), []string{"nonexistent", "EVT_X"}},
		} {
			absent := ids.New(tc.kind)
			if tc.kind == ids.Blueprint {
				absent = blueprint()
			}
			for _, path := range tc.paths {
				for _, id := range append([]string{absent}, tc.shapes...) {
					check(t, http.MethodGet, fmt.Sprintf(path, id), tc.want.naming(id))
				}
			}
		}
		// Render's writes were not read: they take the kind's sentence.
		for path, want := range map[string]renderAnswer{
			"/v1/postgres/%s":   nf("not found: <id>"),
			"/v1/key-value/%s":  nf("not found: redisDB: <id>"),
			"/v1/env-groups/%s": nf("not found: env group: <id>"),
			"/v1/projects/%s":   nf("not found: project: <id>"),
		} {
			check(t, http.MethodDelete, fmt.Sprintf(path, "nonexistent"), want.naming("nonexistent"))
		}
		// An id another workspace holds, where a route answers it as not found
		// in the workspace the request names, reads as one nothing holds.
		for kind, tc := range map[ids.Kind]struct {
			path string
			want renderAnswer
		}{
			ids.Webhook:            {"/v1/webhooks/%s", nf("not found: webhook: <id>")},
			ids.RegistryCredential: {"/v1/registrycredentials/%s", nf("not found")},
			ids.Blueprint:          {"/v1/blueprints/%s", nf("not found: <id>")},
		} {
			check(t, http.MethodGet, fmt.Sprintf(tc.path, elsewhere[kind])+"?ownerId="+own.ID, tc.want.naming(elsewhere[kind]))
		}
	})
}
