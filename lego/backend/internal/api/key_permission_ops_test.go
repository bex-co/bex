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

// keyPermissionDrift is the guard's comparison: live operations with no entry
// in table, and entries naming no live operation.
func keyPermissionDrift(live []string, table map[string][]core.KeyAction) (missing, stale []string) {
	liveSet := map[string]bool{}
	for _, op := range live {
		liveSet[op] = true
		if _, ok := table[op]; !ok {
			missing = append(missing, op)
		}
	}
	for op := range table {
		if !liveSet[op] {
			stale = append(stale, op)
		}
	}
	slices.Sort(stale)
	return missing, stale
}

// Every live REST, GraphQL and MCP operation names what a scoped key needs to
// call it (w9/m496 t004, I7), and every entry names a live operation.
func TestKeyPermissionsCoverLiveOperations(t *testing.T) {
	missing, stale := keyPermissionDrift(liveScopeOperations(t), keyPermissionOps)
	if len(missing) > 0 || len(stale) > 0 {
		t.Fatalf("keyPermissionOps drifted from the live operations\nmissing (%d): %s\nstale (%d): %s\n"+
			"For a NEW operation, add a deliberate entry: the catalog action(s) a scoped API key must be granted "+
			"to call it, core.KeyAnyGrant, or core.KeyNoGrant (see the table's header and ADR024 § An API key "+
			"carries a chosen set of permissions). A missing entry refuses every scoped key at runtime.",
			len(missing), strings.Join(missing, ", "), len(stale), strings.Join(stale, ", "))
	}
}

// The guard has teeth: an operation added without an entry is reported, and
// so is an entry whose operation was removed.
func TestKeyPermissionDriftReportsAnUnmappedOperation(t *testing.T) {
	live := append(slices.Clone(liveScopeOperations(t)), "REST POST /v1/services/{id}/brand-new")
	missing, stale := keyPermissionDrift(live, keyPermissionOps)
	if !slices.Equal(missing, []string{"REST POST /v1/services/{id}/brand-new"}) || len(stale) != 0 {
		t.Fatalf("missing = %v, stale = %v; want only the new operation missing", missing, stale)
	}
	table := map[string][]core.KeyAction{"REST GET /v1/gone": {core.KeyServicesView}}
	for op, need := range keyPermissionOps {
		table[op] = need
	}
	if _, stale := keyPermissionDrift(live[:len(live)-1], table); !slices.Equal(stale, []string{"REST GET /v1/gone"}) {
		t.Fatalf("stale = %v; want the removed operation", stale)
	}
}

// Every entry names catalog actions, or exactly one marker.
func TestKeyPermissionEntriesAreWellFormed(t *testing.T) {
	for op, need := range keyPermissionOps {
		if len(need) == 0 {
			t.Errorf("%s: no actions", op)
			continue
		}
		for _, a := range need {
			marker := a == core.KeyAnyGrant || a == core.KeyNoGrant
			if marker && len(need) != 1 {
				t.Errorf("%s: marker %q mixed with actions %v", op, a, need)
			}
			if !marker && !core.KnownKeyAction(a) {
				t.Errorf("%s: unknown action %q", op, a)
			}
		}
	}
	for op, need := range buildSourceKeyPermissionOps {
		if _, ok := keyPermissionOps[op]; !ok {
			t.Errorf("buildSourceKeyPermissionOps[%q] has no base entry in keyPermissionOps", op)
		}
		if len(need) == 0 {
			t.Errorf("buildSourceKeyPermissionOps[%q]: no actions", op)
			continue
		}
		for _, a := range need {
			if !core.KnownKeyAction(a) {
				t.Errorf("buildSourceKeyPermissionOps[%q]: unknown action %q", op, a)
			}
		}
	}
}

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
	for op, class := range classifiedOps {
		if class != core.OpClassWrite && class != core.OpClassMint {
			continue
		}
		need := keyPermissionOps[op]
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
			t.Errorf("%s is a %s operation but a Read only key holds everything it needs (%v)", op, class, need)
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
}

// sensitiveLackingASecretView is the guard's comparison: the sensitive
// operations in classes whose entry in table needs no secret view, is not
// KeyNoGrant (which no scoped key reaches) and is not a named exception.
func sensitiveLackingASecretView(classes map[string]string, table map[string][]core.KeyAction) []string {
	var out []string
	for op, class := range classes {
		if class != core.OpClassSensitive {
			continue
		}
		need := table[op]
		if slices.ContainsFunc(need, func(a core.KeyAction) bool { return secretViews[a] || a == core.KeyNoGrant }) {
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
	for _, op := range sensitiveLackingASecretView(classifiedOps, keyPermissionOps) {
		t.Errorf("%s reveals a secret but needs only %v", op, keyPermissionOps[op])
	}
	for op := range sensitiveWithoutASecretView {
		if classifiedOps[op] != core.OpClassSensitive {
			t.Errorf("sensitiveWithoutASecretView[%q] is not a sensitive operation (remove it)", op)
		}
		if slices.ContainsFunc(keyPermissionOps[op], func(a core.KeyAction) bool { return secretViews[a] }) {
			t.Errorf("sensitiveWithoutASecretView[%q] needs a secret view already (remove it)", op)
		}
	}
}

// The guard has teeth: a shell endpoint mapped back to Services Read & write
// alone, the mapping w33/m974 and w38/m1051 replaced, is reported on every
// surface.
func TestKeyPermissionSensitiveGuardReportsTheShellOnAWriteAlone(t *testing.T) {
	table := maps.Clone(keyPermissionOps)
	table["REST POST /v1/services/{id}/ephemeral-shell"] = []core.KeyAction{core.KeyServicesJobs}
	table["REST POST /v1/services/{id}/shell-ticket"] = []core.KeyAction{core.KeyServicesJobs}
	table["GQL Mutation.createShellSession"] = []core.KeyAction{core.KeyServicesJobs}
	want := []string{
		"GQL Mutation.createShellSession",
		"REST POST /v1/services/{id}/ephemeral-shell",
		"REST POST /v1/services/{id}/shell-ticket",
	}
	if got := sensitiveLackingASecretView(classifiedOps, table); !slices.Equal(got, want) {
		t.Fatalf("reported = %v, want %v", got, want)
	}
}

// exportClassMintOps are the core.OpClassMint operations whose service verbs
// call AuthorizeExportClass rather than AuthorizeMintClass, so an attributed
// bex API key holding the documented catalog action can legitimately call them
// (w9/m481 webhooks create, w9/117 Postgres user create, w9/116 workspace
// member role change, w31/276 environment ACL, w33/m975 a workspace's sign-in
// rules, name, IP rules and billing email, its privacy, and its log and
// metrics streams). Every other OpClassMint operation
// calls AuthorizeMintClass and refuses every API key, so it must map to
// {core.KeyNoGrant} (w34-routine/043). classGateCensus keeps this list equal
// to the operations only an export gate reaches.
var exportClassMintOps = map[string][]core.KeyAction{
	"REST POST /v1/webhooks":                                   {core.KeyWorkspaceWebhooksManage},
	"GQL Mutation.createWebhookEndpoint":                       {core.KeyWorkspaceWebhooksManage},
	"MCP create_webhook_endpoint":                              {core.KeyWorkspaceWebhooksManage},
	"REST POST /v1/postgres/{id}/users":                        {core.KeyPostgresCredentialsManage, core.KeyPostgresCredentials},
	"GQL Mutation.createDatabaseUser":                          {core.KeyPostgresCredentialsManage, core.KeyPostgresCredentials},
	"MCP create_postgres_user":                                 {core.KeyPostgresCredentialsManage, core.KeyPostgresCredentials},
	"REST POST /v1/postgres/{id}/credentials":                  {core.KeyPostgresCredentialsManage},
	"REST DELETE /v1/postgres/{id}/users/{user}":               {core.KeyPostgresCredentialsManage},
	"REST DELETE /v1/postgres/{id}/credentials/{user}":         {core.KeyPostgresCredentialsManage},
	"GQL Mutation.createDatabaseCredential":                    {core.KeyPostgresCredentialsManage},
	"GQL Mutation.deleteDatabaseUser":                          {core.KeyPostgresCredentialsManage},
	"GQL Mutation.deleteDatabaseCredential":                    {core.KeyPostgresCredentialsManage},
	"MCP create_postgres_credential":                           {core.KeyPostgresCredentialsManage},
	"MCP delete_postgres_user":                                 {core.KeyPostgresCredentialsManage},
	"MCP delete_postgres_credential":                           {core.KeyPostgresCredentialsManage},
	"REST PATCH /v1/owners/{ownerId}/members/{userId}":         {core.KeyWorkspaceMembersManage},
	"REST PATCH /v1/workspaces/{workspaceId}/members/{userId}": {core.KeyWorkspaceMembersManage},
	"GQL Mutation.changeWorkspaceMemberRole":                   {core.KeyWorkspaceMembersManage},
	"MCP change_workspace_member_role":                         {core.KeyWorkspaceMembersManage},
	"REST PATCH /v1/environments/{id}/acl":                     {core.KeyProjectsProtect},
	"GQL Mutation.setEnvironmentACL":                           {core.KeyProjectsProtect},
	"GQL Mutation.renameWorkspace":                             {core.KeyWorkspaceSettingsManage},
	"GQL Mutation.setWorkspaceEmail":                           {core.KeyWorkspaceSettingsManage},
	"GQL Mutation.setWorkspaceRequireTwoFactor":                {core.KeyWorkspaceSettingsManage},
	"GQL Mutation.setWorkspaceRequireGoogleLogin":              {core.KeyWorkspaceSettingsManage},
	"GQL Mutation.setWorkspaceIPAllowList":                     {core.KeyWorkspaceSettingsManage},
	"GQL Mutation.setWorkspaceBillingEmail":                    {core.KeyWorkspaceSettingsManage},
	"MCP update_billing_email":                                 {core.KeyWorkspaceSettingsManage},
	"REST PUT /v1/workspaces/{workspaceId}/billing/email":      {core.KeyWorkspaceSettingsManage},
	"REST PUT /v1/logs/streams/owner/{ownerId}":                {core.KeyWorkspaceStreamsManage},
	"REST DELETE /v1/logs/streams/owner/{ownerId}":             {core.KeyWorkspaceStreamsManage},
	"REST PUT /v1/logs/streams/resource/{resourceId}":          {core.KeyWorkspaceStreamsManage},
	"REST DELETE /v1/logs/streams/resource/{resourceId}":       {core.KeyWorkspaceStreamsManage},
	"GQL Mutation.updateLogStream":                             {core.KeyWorkspaceStreamsManage},
	"GQL Mutation.deleteLogStreamSetting":                      {core.KeyWorkspaceStreamsManage},
	"REST PUT /v1/metrics-stream/{ownerId}":                    {core.KeyWorkspaceStreamsManage},
	"REST DELETE /v1/metrics-stream/{ownerId}":                 {core.KeyWorkspaceStreamsManage},
	"GQL Mutation.createOtelIntegration":                       {core.KeyWorkspaceStreamsManage},
	"GQL Mutation.updateOtelIntegration":                       {core.KeyWorkspaceStreamsManage},
	"GQL Mutation.deleteOtelIntegration":                       {core.KeyWorkspaceStreamsManage},
	"GQL Mutation.setWorkspacePrivacy":                         {core.KeyWorkspaceSettingsManage},
	"MCP set_workspace_privacy":                                {core.KeyWorkspaceSettingsManage},
}

// Every OpClassMint operation outside the documented AuthorizeExportClass set
// is human-only (AuthorizeMintClass) and must map to {core.KeyNoGrant} so a
// scoped API key is never told to grant a catalog permission that still fails
// with 403 FORBIDDEN (w34-routine/043).
func TestKeyPermissionMintOpsMatchCredentialClass(t *testing.T) {
	for op, class := range classifiedOps {
		if class != core.OpClassMint {
			continue
		}
		need := keyPermissionOps[op]
		if want, ok := exportClassMintOps[op]; ok {
			if !slices.Equal(need, want) {
				t.Errorf("%s is an AuthorizeExportClass mint op with %v, want %v", op, need, want)
			}
			continue
		}
		if !slices.Equal(need, []core.KeyAction{core.KeyNoGrant}) {
			t.Errorf("%s is an AuthorizeMintClass op mapped to %v, want [%s] (human-only; never tell scoped keys to grant a catalog permission)",
				op, need, core.KeyNoGrant)
		}
	}
	for op := range exportClassMintOps {
		if classifiedOps[op] != core.OpClassMint {
			t.Errorf("exportClassMintOps[%q] has class %q, want %q (remove stale entry)", op, classifiedOps[op], core.OpClassMint)
		}
	}
}

// Sandbox-group image import and delete belong to KeySandboxesGroups across
// REST, GraphQL, and MCP so all three surfaces enforce and report the same
// required permission (w34-routine/062).
func TestKeyPermissionSandboxImageSurfaceParity(t *testing.T) {
	want := []core.KeyAction{core.KeySandboxesGroups}
	for _, op := range []string{
		"REST POST /v1/sandbox-groups/{sandboxGroupId}/builds",
		"GQL Mutation.importSandboxImage",
		"MCP import_sandbox_image",
		"REST DELETE /v1/sandbox-groups/{sandboxGroupId}/builds/{buildId}",
		"GQL Mutation.deleteSandboxImage",
		"MCP delete_sandbox_image",
	} {
		if got := keyPermissionOps[op]; !slices.Equal(got, want) {
			t.Errorf("keyPermissionOps[%q] = %v, want %v", op, got, want)
		}
	}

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
