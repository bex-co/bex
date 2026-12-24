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
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/core"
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
	"runId": ids.CronRun, "diskId": ids.Disk, "attemptId": ids.WebhookDelivery,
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
	own, other := workspace("own", owner), workspace("other", "outsider-"+uniqueRunSuffix())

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
			byID = byID || required || slices.Contains(mcpResourceArguments, name)
		case name == "keyId":
			args[name], byID = absentKeyID, true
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
// "not found" alone, or after a colon.
var bareNotFound = regexp.MustCompile(`(^|: )not found`)

// TestMCPAbsentIDNamesItsKind (w34-routine/586): every by-id MCP tool, called with ids
// nothing holds, says what kind of resource it did not find, whether the call
// names its workspace or not, so a call that names two things says which of
// them to look up again. An id another workspace holds gets the same answer in
// the workspace the call names, so the answer does not tell that it exists.
func TestMCPAbsentIDNamesItsKind(t *testing.T) {
	const owner = "absent-id-owner"
	srv, own, elsewhere := absentIDServer(t, owner)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: owner, Method: "session", Human: true})

	absent := map[ids.Kind]string{ids.Blueprint: ids.BlueprintPublicID(ids.New(ids.Blueprint))}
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
		"blueprint not found":           {"disconnect_blueprint", "sync_blueprint", "get_blueprint"},
		"Postgres not found": {
			"get_postgres", "update_postgres", "suspend_postgres", "resume_postgres", "restart_postgres", "failover_postgres", "recover_postgres",
			"create_postgres_user", "delete_postgres_user", "create_postgres_credential", "delete_postgres_credential", "create_postgres_export",
		},
		"Key Value not found": {"get_key_value", "update_key_value", "suspend_keyvalue", "resume_keyvalue", "enable_keyvalue_internal_auth"},
		"service not found":   {"get_service", "restart_service", "suspend_service", "trigger_deploy", "cancel_deploy", "run_cron_job", "link_env_group"},
		"invite not found":    {"revoke_workspace_invite", "resend_workspace_invite"},
		"SSH key not found":   {"delete_ssh_key"},
		"API key not found":   {"revoke_api_key", "update_api_key_permissions"},
	} {
		for _, tool := range tools {
			want[tool] = "NOT_FOUND: " + text
		}
	}

	// By-id tools that refuse the call before they look the id up.
	refusedFirst := map[string]string{
		"get_datastore_metrics": "it judges its metric types first",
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

// TestAbsentIDOnRESTAndGraphQL: REST and GraphQL name the kind too. REST keeps
// "not found" alone for a service (core.ErrServiceNotFound).
func TestAbsentIDOnRESTAndGraphQL(t *testing.T) {
	srv, own, _ := absentIDServer(t, "client-1")
	srv.HydraAdminURL = fakeHydraURL(t)
	h := buildHandler(t, srv)
	for _, tc := range []struct {
		kind                  ids.Kind
		method, path, restMsg string // restMsg is REST's message when it is not want
		query, want           string
	}{
		{ids.Service, http.MethodGet, "/v1/services/%s", "not found", `{ service(id: "%s") { id } }`, "service not found"},
		{ids.Postgres, http.MethodGet, "/v1/postgres/%s", "", `{ database(id: "%s") { id } }`, "Postgres not found"},
		{ids.KeyValue, http.MethodGet, "/v1/key-value/%s", "", `{ keyValue(id: "%s") { id } }`, "Key Value not found"},
		{ids.EnvGroup, http.MethodGet, "/v1/env-groups/%s", "", `{ envGroup(id: "%s") { id } }`, "env group not found"},
		{ids.BuildSource, http.MethodGet, "/v1/build-sources/%s", "", `{ buildSource(id: "%s") { id } }`, "build source not found"},
		{ids.Webhook, http.MethodGet, "/v1/webhooks/%s", "", `{ webhookEndpoint(id: "%s") { id } }`, "webhook endpoint not found"},
		{ids.RegistryCredential, http.MethodGet, "/v1/registrycredentials/%s", "", `{ registryCredential(id: "%s") { id } }`, "registry credential not found"},
		{ids.Blueprint, http.MethodDelete, "/v1/blueprints/%s", "", `mutation { disconnectBlueprint(id: "%s") }`, "blueprint not found"},
		{ids.Invite, http.MethodDelete, "/v1/workspaces/" + own.ID + "/invites/%s", "", `mutation { revokeWorkspaceInvite(workspaceId: "` + own.ID + `", inviteId: "%s") }`, "invite not found"},
	} {
		absent := ids.New(tc.kind)
		if tc.kind == ids.Blueprint {
			absent = ids.BlueprintPublicID(absent)
		}
		restMsg := cmp.Or(tc.restMsg, tc.want)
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
