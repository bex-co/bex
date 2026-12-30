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
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// readLevelActions are the actions some permission grants at its Read level:
// what Render's "Read only" preset can give a key.
func readLevelActions() map[core.KeyAction]bool {
	out := map[core.KeyAction]bool{}
	for _, area := range core.KeyPermissionCatalog {
		for _, p := range area.Permissions {
			for _, l := range p.Levels {
				if l.Level == core.KeyLevelRead {
					for _, a := range l.Actions {
						out[a] = true
					}
				}
			}
		}
	}
	return out
}

// writesThatOnlyRead are the write- or mint-class operations a Read-level
// action is enough for, each because it changes nothing a key could not
// already read: previewing or generating a render.yaml, running SQL through
// the connection the credentials read reveals, a recovery window's lookup, a
// wait.
var writesThatOnlyRead = map[string]bool{
	"REST POST /v1/blueprints/preview":          true,
	"REST POST /v1/blueprints/generate":         true,
	"MCP preview_blueprint":                     true,
	"MCP generate_blueprint":                    true,
	"REST POST /v1/postgres/{id}/query":         true,
	"GQL Mutation.executeDatabaseQuery":         true,
	"MCP query_render_postgres":                 true,
	"REST POST /v1/postgres/{id}/recovery-info": true,
}

// A Read only key can never write: every write- or mint-class operation needs
// an action no Read level grants (or no scoped key may call it), except the
// few that change nothing (writesThatOnlyRead).
func TestKeyPermissionWritesNeedAWriteAction(t *testing.T) {
	reads := readLevelActions()
	for op, action := range actionsByOp {
		if action.class != core.OpClassWrite && action.class != core.OpClassMint {
			continue
		}
		for _, need := range action.keySets() {
			if slices.Contains(need, core.KeyNoGrant) {
				continue
			}
			writes := slices.ContainsFunc(need, func(a core.KeyAction) bool { return a != core.KeyAnyGrant && !reads[a] })
			switch {
			case writesThatOnlyRead[op] && writes:
				t.Errorf("%s is listed as reading only but needs %v", op, need)
			case !writesThatOnlyRead[op] && !writes:
				if slices.Contains(need, core.KeyAnyGrant) && anyKeyWrites[op] {
					continue
				}
				t.Errorf("%s is a %s operation but a Read only key holds everything it needs (%v)", op, action.class, need)
			}
		}
	}
}

// anyKeyWrites are the write-class operations any key may call: they touch
// only the caller's own credential or the CLI's telemetry.
var anyKeyWrites = map[string]bool{
	"REST POST /v1/oauth/revoke":         true,
	"REST POST /v1/cli-telemetry-events": true,
}

// secretViews are the actions that reveal a secret's value or grant dedicated
// sensitive access inside a workload (sandbox_execution: execute): what every
// sensitive operation needs one of.
var secretViews = map[core.KeyAction]bool{
	core.KeyServicesEnv: true, core.KeyEnvGroupsValues: true, core.KeyBuildSourcesEnv: true,
	core.KeyPostgresCredentials: true, core.KeyPostgresExports: true, core.KeyKeyValueConnection: true,
	core.KeyObjectsView: true, core.KeySandboxesExec: true, core.KeySandboxesFiles: true,
}

// sensitiveWithoutASecretView are the sensitive operations that need no
// secret view, each with its reason. A write action is not a reason: a shell
// is a write that reads every environment variable and secret file, and it
// passed this guard on Services Read & write alone until w33/m974.
var sensitiveWithoutASecretView = map[string]string{
	"MCP create_sandbox_snapshot": "Render's API-keys table places Sandbox lifecycle and snapshots under " +
		"sandboxes: read_write (KeySandboxesSnapshots, w36/m1044); human OAuth tokens still require bex.sensitive " +
		"and agent-session sandboxes additionally require agents.manage + fresh session can_view_sensitive (w33/m1061)",
	"REST POST /v1/sandboxes/{id}/snapshots": "Render's API-keys table places Sandbox lifecycle and snapshots under " +
		"sandboxes: read_write (KeySandboxesSnapshots, w36/m1044); human OAuth tokens still require bex.sensitive " +
		"and agent-session sandboxes additionally require agents.manage + fresh session can_view_sensitive (w33/m1061)",
	"GQL Mutation.createSandboxSnapshot": "Render's API-keys table places Sandbox lifecycle and snapshots under " +
		"sandboxes: read_write (KeySandboxesSnapshots, w36/m1044); human OAuth tokens still require bex.sensitive " +
		"and agent-session sandboxes additionally require agents.manage + fresh session can_view_sensitive (w33/m1061)",
	"REST POST /v1/services/{id}/jobs": oneOffJobKeyReason,
	"GQL Mutation.createJob":           oneOffJobKeyReason,
	"MCP create_job":                   oneOffJobKeyReason,
}

const oneOffJobKeyReason = "Render's API-keys table places one-off jobs under services: read_write, " +
	"\"Manage preview environments and one-off jobs\" (KeyServicesJobs; ADR118 § Accepted, by design); " +
	"human OAuth tokens still require bex.sensitive"

// opensAShell reports whether op opens a shell. Such an operation is mint,
// since no app a person connected opens one (ADR012 § 7), and reads secrets as
// a sensitive one does.
func opensAShell(op string) bool {
	for _, site := range []string{
		"apps.Service.CreateShellSession", "jobs.Service.authorizeEphemeralShell",
		"agentsessions.Service.CreateShellSession", "sandbox.Service.CreateShellSession",
	} {
		if slices.Contains(classGateCensus[site].ops, op) {
			return true
		}
	}
	return false
}

// sensitiveLackingASecretView is the guard's comparison: the sensitive
// operations in actions, and the shells, whose row needs no secret view, is not
// KeyNoGrant (which no scoped key reaches) and is not a named exception.
func sensitiveLackingASecretView(actions map[string]apiAction) []string {
	var out []string
	for op, action := range actions {
		if action.class != core.OpClassSensitive && !opensAShell(op) {
			continue
		}
		if slices.ContainsFunc(action.key, func(a core.KeyAction) bool { return secretViews[a] || a == core.KeyNoGrant }) {
			continue
		}
		if _, ok := sensitiveWithoutASecretView[op]; ok {
			continue
		}
		out = append(out, op)
	}
	slices.Sort(out)
	return out
}

// A secret is never revealed on a resource's plain read, nor through a write
// that also reads it: every sensitive operation needs a secret view, unless
// it is a named exception.
func TestKeyPermissionSensitiveReadsNeedASecretView(t *testing.T) {
	for _, op := range sensitiveLackingASecretView(actionsByOp) {
		t.Errorf("%s reveals a secret but needs only %v", op, actionsByOp[op].key)
	}
	for op := range sensitiveWithoutASecretView {
		if actionsByOp[op].class != core.OpClassSensitive {
			t.Errorf("sensitiveWithoutASecretView[%q] is not a sensitive operation (remove it)", op)
		}
		if slices.ContainsFunc(actionsByOp[op].key, func(a core.KeyAction) bool { return secretViews[a] }) {
			t.Errorf("sensitiveWithoutASecretView[%q] needs a secret view already (remove it)", op)
		}
	}
}

// The guard has teeth: a shell endpoint mapped back to a write alone, the
// mapping w33/m974 and w38/m1051 replaced for a service's, is reported on every
// surface.
func TestKeyPermissionSensitiveGuardReportsTheShellOnAWriteAlone(t *testing.T) {
	actions := maps.Clone(actionsByOp)
	setKey(actions, "REST POST /v1/agent-sessions/{id}/shell-ticket", core.KeyAgentsManage)
	setKey(actions, "GQL Mutation.createAgentSessionShellSession", core.KeyAgentsManage)
	setKey(actions, "GQL Mutation.createSandboxShellSession", core.KeySandboxesManage)
	setKey(actions, "REST POST /v1/services/{id}/ephemeral-shell", core.KeyServicesJobs)
	setKey(actions, "REST POST /v1/services/{id}/shell-ticket", core.KeyServicesJobs)
	setKey(actions, "GQL Mutation.createShellSession", core.KeyServicesJobs)
	want := []string{
		"GQL Mutation.createAgentSessionShellSession",
		"GQL Mutation.createSandboxShellSession",
		"GQL Mutation.createShellSession",
		"REST POST /v1/agent-sessions/{id}/shell-ticket",
		"REST POST /v1/services/{id}/ephemeral-shell",
		"REST POST /v1/services/{id}/shell-ticket",
	}
	if got := sensitiveLackingASecretView(actions); !slices.Equal(got, want) {
		t.Fatalf("reported = %v, want %v", got, want)
	}
}

// Sandbox-group image import and delete belong to KeySandboxesGroups across
// REST, GraphQL, and MCP so all three surfaces enforce and report the same
// required permission (w34-routine/062).
func TestKeyPermissionSandboxImageSurfaceParity(t *testing.T) {
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", KeyGrants: grants}
	srv := NewServer(base, Deps{SandboxClient: sandbox.NewClient("http://127.0.0.1:1")})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	key := keyOf("key-services-read-only")
	grants.set(key.Subject, grantOf("services:read"))
	wantRequired := []string{string(core.KeySandboxesGroups)}
	const wantLabel = "Create, update, and delete sandbox groups"

	for _, call := range []struct{ method, path, body string }{
		{http.MethodPost, "/v1/sandbox-groups/sbg-00000000000000000000/builds", `{"name":"img","sourceImage":"alpine:3"}`},
		{http.MethodDelete, "/v1/sandbox-groups/sbg-00000000000000000000/builds/sbb-00000000000000000000", ""},
	} {
		status, body := restAs(t, srv, key, call.method, call.path, call.body)
		if !grantRefused(status, body) {
			t.Fatalf("REST %s %s = %d %v, want 403 %s", call.method, call.path, status, body, core.KeyPermissionDeniedCode)
		}
		if got := restRequiredGrants(body); !slices.Equal(got, wantRequired) {
			t.Errorf("REST %s %s required = %v, want %v", call.method, call.path, got, wantRequired)
		}
		if msg, _ := body["message"].(string); !strings.Contains(msg, wantLabel) {
			t.Errorf("REST %s %s message = %q, want %q", call.method, call.path, msg, wantLabel)
		}
	}

	for _, doc := range []string{
		`mutation { importSandboxImage(sandboxGroupId: "sbg-00000000000000000000", name: "img", sourceImage: "alpine:3") { id } }`,
		`mutation { deleteSandboxImage(sandboxGroupId: "sbg-00000000000000000000", id: "sbb-00000000000000000000") }`,
	} {
		out := graphqlDo(t, srv, key, doc)
		if code := graphqlCode(out); code != core.KeyPermissionDeniedCode {
			t.Fatalf("GraphQL %s code = %q, want %q (%v)", doc, code, core.KeyPermissionDeniedCode, out)
		}
		if got := graphqlRequiredGrants(out); !slices.Equal(got, wantRequired) {
			t.Errorf("GraphQL %s required = %v, want %v", doc, got, wantRequired)
		}
		errs, _ := out["errors"].([]any)
		msg, _ := errs[0].(map[string]any)["message"].(string)
		if !strings.Contains(msg, wantLabel) {
			t.Errorf("GraphQL %s message = %q, want %q", doc, msg, wantLabel)
		}
	}

	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"import_sandbox_image", map[string]any{"sandboxGroupId": "sbg-00000000000000000000", "name": "img", "sourceImage": "alpine:3"}},
		{"delete_sandbox_image", map[string]any{"sandboxGroupId": "sbg-00000000000000000000", "id": "sbb-00000000000000000000"}},
	} {
		res := mcpCall(t, srv, key, tc.tool, tc.args)
		text := mcpText(res)
		if !res.IsError || !strings.Contains(text, core.KeyPermissionDeniedCode) {
			t.Fatalf("MCP %s = isError=%v text=%q, want %s", tc.tool, res.IsError, text, core.KeyPermissionDeniedCode)
		}
		if !strings.Contains(text, wantLabel) {
			t.Errorf("MCP %s text = %q, want %q", tc.tool, text, wantLabel)
		}
	}
}
