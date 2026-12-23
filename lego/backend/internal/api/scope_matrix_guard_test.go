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
	"bytes"
	"context"
	"fmt"
	"go/format"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

type revokeRegistrar struct{}

func (revokeRegistrar) RegisterREST(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/oauth/revoke", func(http.ResponseWriter, *http.Request) {})
}

// matrixServer wires every optional feature that registers a surface so the
// classification table covers sandbox routes.
func matrixServer(t *testing.T) *Server {
	t.Helper()
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}
	srv := NewServer(base, Deps{SandboxClient: &sandbox.Client{}})
	srv.HydraAdminURL = fakeHydraURL(t)
	return srv
}

func liveScopeOperations(t *testing.T) []string {
	t.Helper()
	srv := matrixServer(t)
	set := map[string]struct{}{}

	for _, pattern := range serveMuxPatterns(srv.restHandler(revokeRegistrar{})) {
		if pattern == "" {
			continue
		}
		set["REST "+pattern] = struct{}{}
	}

	schema, err := srv.newSchema()
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	if q := schema.QueryType(); q != nil {
		for name := range q.Fields() {
			if strings.HasPrefix(name, "__") {
				continue
			}
			set["GQL Query."+name] = struct{}{}
		}
	}
	if m := schema.MutationType(); m != nil {
		for name := range m.Fields() {
			if strings.HasPrefix(name, "__") {
				continue
			}
			set["GQL Mutation."+name] = struct{}{}
		}
	}

	cs := mcpSession(t, srv)
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, tool := range tools.Tools {
		if tool == nil || tool.Name == "" {
			continue
		}
		set["MCP "+tool.Name] = struct{}{}
	}

	out := make([]string, 0, len(set))
	for op := range set {
		out = append(out, op)
	}
	slices.Sort(out)
	if len(out) < 50 {
		t.Fatalf("live operations = %d; enumerator looks broken", len(out))
	}
	return out
}

func TestScopeMatrixCoversLiveOperations(t *testing.T) {
	live := liveScopeOperations(t)
	missing := make([]string, 0)
	for _, op := range live {
		if _, ok := classifiedOps[op]; !ok {
			missing = append(missing, op)
		}
	}
	liveSet := make(map[string]struct{}, len(live))
	for _, op := range live {
		liveSet[op] = struct{}{}
	}
	extra := make([]string, 0)
	for op := range classifiedOps {
		if _, ok := liveSet[op]; !ok {
			extra = append(extra, op)
		}
	}
	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("classification table drifted from live operations\nmissing (%d): %s\nstale (%d): %s\n"+
			"For a NEW op: pick its class deliberately in scopeClassOverrides (or accept the default), then regenerate.\n"+
			"Do not regenerate alone — that bakes defaultScopeClass and can silently downgrade Sensitive/Mint (w4/082).\n"+
			"GENERATE_SCOPE_MATRIX=1 go test ./internal/api -run TestGenerateScopeMatrix\n"+
			"TestTokenReach then prints the op's row for "+tokenReachFile+".",
			len(missing), strings.Join(missing, ", "), len(extra), strings.Join(extra, ", "))
	}
	for _, op := range live {
		got := classifiedOps[op]
		want := classifiedClass(op)
		if got != want {
			t.Errorf("%s: classified %q, classifiedClass %q", op, got, want)
		}
	}
}

func TestScopeClassOverridesAreLive(t *testing.T) {
	live := liveScopeOperations(t)
	liveSet := make(map[string]struct{}, len(live))
	for _, op := range live {
		liveSet[op] = struct{}{}
	}
	for op := range scopeClassOverrides {
		if _, ok := liveSet[op]; !ok {
			t.Errorf("override %q is not a live operation (rename or delete it)", op)
		}
	}
}

// heuristicRequiredClass returns the Sensitive/Mint class a live op must hold
// when its name matches a known credential-family pattern across REST, GraphQL,
// and MCP spellings. ok=false means no family matched (ordinary read/write).
// Keep every scopeClassOverrides Sensitive/Mint entry reachable from here —
// TestSensitiveMintOverridesAreHeuristicallyPinned fails closed otherwise (w4/082).
func heuristicRequiredClass(op string) (want string, ok bool) {
	switch {
	case (strings.Contains(op, "deploy-hook") && !strings.Contains(op, "deploy-hooks")) ||
		strings.Contains(op, "deployHook") || strings.Contains(op, "DeployHook") ||
		strings.Contains(op, "deploy_hook"):
		return core.OpClassMint, true
	case strings.Contains(op, "createApiKey") || strings.Contains(op, "create_api_key") || op == "REST POST /v1/api-keys":
		return core.OpClassMint, true
	case strings.Contains(op, "updateApiKeyPermissions") || strings.Contains(op, "update_api_key_permissions") || op == "REST PATCH /v1/api-keys/{id}":
		return core.OpClassMint, true
	case strings.Contains(op, "createRouterKey") || strings.Contains(op, "create_router_key"):
		return core.OpClassMint, true
	case strings.Contains(op, "provisionOrganizationAuditLogToken"): // an org's audit-log key (w1/m657)
		return core.OpClassMint, true
	case strings.Contains(op, "createSSHKey") || strings.Contains(op, "deleteSSHKey") ||
		op == "MCP add_ssh_key" || op == "MCP delete_ssh_key" ||
		op == "REST POST /v1/ssh-keys" || op == "REST DELETE /v1/ssh-keys/{id}":
		return core.OpClassMint, true
	case strings.Contains(op, "createDatabaseUser") || strings.Contains(op, "create_postgres_user") ||
		strings.Contains(op, "createDatabaseCredential") || strings.Contains(op, "create_postgres_credential") ||
		strings.Contains(op, "deleteDatabaseUser") || strings.Contains(op, "delete_postgres_user") ||
		strings.Contains(op, "deleteDatabaseCredential") || strings.Contains(op, "delete_postgres_credential") ||
		op == "REST POST /v1/postgres/{id}/users" ||
		op == "REST POST /v1/postgres/{id}/credentials" ||
		op == "REST DELETE /v1/postgres/{id}/users/{user}" ||
		op == "REST DELETE /v1/postgres/{id}/credentials/{user}":
		return core.OpClassMint, true
	case strings.Contains(op, "createWebhookEndpoint") || op == "MCP create_webhook_endpoint" || op == "REST POST /v1/webhooks":
		return core.OpClassMint, true
	case strings.Contains(op, "inviteWorkspaceMember") || strings.Contains(op, "invite_workspace_member") ||
		strings.Contains(op, "resendWorkspaceInvite") || strings.Contains(op, "resend_workspace_invite") ||
		strings.Contains(op, "acceptWorkspaceInvite") || strings.Contains(op, "accept_workspace_invite") ||
		strings.Contains(op, "changeWorkspaceMemberRole") || strings.Contains(op, "change_workspace_member_role") ||
		op == "REST POST /v1/invites/accept" ||
		op == "REST POST /v1/workspaces/{workspaceId}/members" ||
		op == "REST POST /v1/workspaces/{workspaceId}/invites/{inviteId}/resend" ||
		op == "REST PATCH /v1/owners/{ownerId}/members/{userId}" ||
		op == "REST PATCH /v1/workspaces/{workspaceId}/members/{userId}",
		strings.Contains(op, "inviteOrganizationMember") || strings.Contains(op, "invite_organization_member") ||
			strings.Contains(op, "acceptOrganizationInvite") || strings.Contains(op, "accept_organization_invite") ||
			strings.Contains(op, "changeOrganizationMemberRole") || strings.Contains(op, "change_organization_member_role"):
		return core.OpClassMint, true
	case strings.Contains(op, "connection-info") || strings.Contains(op, "connection_info") ||
		strings.Contains(op, "ConnectionInfo"):
		return core.OpClassSensitive, true
	case strings.Contains(op, "routerOverview") || strings.Contains(op, "router_overview") ||
		strings.Contains(op, "routerAccessKey"):
		return core.OpClassSensitive, true
	case (strings.Contains(op, "/env-vars") && strings.HasPrefix(op, "REST GET ")) ||
		op == "GQL Query.envVars" || op == "MCP list_env_vars" || op == "MCP get_env_var" ||
		op == "MCP list_environment_variables":
		return core.OpClassSensitive, true
	case (strings.Contains(op, "/secret-files") && strings.HasPrefix(op, "REST GET ")) ||
		op == "GQL Query.secretFiles" || op == "MCP list_secret_files" || op == "MCP get_secret_file":
		return core.OpClassSensitive, true
	case strings.Contains(op, "list_postgres_processes") || strings.Contains(op, "list_postgres_top_queries") ||
		strings.Contains(op, "/processes") || strings.Contains(op, "/top-queries") ||
		strings.Contains(op, "databaseProcesses") || strings.Contains(op, "databaseTopQueries"):
		return core.OpClassSensitive, true
	case strings.Contains(op, "get_env_group_var") || strings.Contains(op, "get_env_group_secret_file") ||
		strings.Contains(op, "envGroupVar") || strings.Contains(op, "envGroupSecretFile"):
		return core.OpClassSensitive, true
	case op == "REST POST /v1/env-groups/{id}/services/{serviceId}" ||
		op == "REST POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}" ||
		op == "GQL Mutation.linkEnvGroup" || op == "MCP link_env_group":
		return core.OpClassSensitive, true
	case strings.Contains(op, "blueprintPreview") || strings.Contains(op, "generateBlueprint") ||
		strings.Contains(op, "preview_blueprint") || strings.Contains(op, "generate_blueprint") ||
		op == "REST POST /v1/blueprints/preview" || op == "REST POST /v1/blueprints/generate":
		return core.OpClassSensitive, true
	case strings.Contains(op, "query_render_postgres") || strings.Contains(op, "executeDatabaseQuery") ||
		op == "REST POST /v1/postgres/{id}/query":
		return core.OpClassSensitive, true
	case op == "REST GET /v1/postgres/{id}/export" ||
		strings.Contains(op, "databaseExports") || strings.Contains(op, "list_postgres_exports"):
		return core.OpClassSensitive, true
	// A presigned URL for an object hands over customer bytes (ADR112 D6).
	case op == "REST GET /v1/objects/{ownerId}/{region}/{key...}":
		return core.OpClassSensitive, true
	// An S3 access key is a durable credential: creating or revoking one is
	// human-only (ADR112 D3, ADR012 § 7).
	case strings.Contains(op, "/object-storage/") && strings.Contains(op, "/access-keys") &&
		(strings.HasPrefix(op, "REST POST ") || strings.HasPrefix(op, "REST DELETE ")) ||
		op == "GQL Mutation.createObjectAccessKey" || op == "GQL Mutation.revokeObjectAccessKey":
		return core.OpClassMint, true
	// A database's admin app is born with its credential (w4/m551).
	case op == "GQL Mutation.deployPostgresAdminApp":
		return core.OpClassSensitive, true
	// A public bucket serves objects to anyone (w33/m975 t006); a clone
	// copies every value of the env group it reads (w34-routine/210).
	case op == "GQL Mutation.setObjectBucketPublic" || op == "REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public" ||
		strings.Contains(op, "cloneEnvGroup") || strings.Contains(op, "clone_env_group") ||
		op == "REST POST /v1/env-groups/{id}/clone":
		return core.OpClassSensitive, true
	case strings.Contains(op, "shell-ticket") || strings.Contains(op, "ephemeral-shell") ||
		strings.Contains(op, "ShellSession") || strings.Contains(op, "create_shell_session"):
		return core.OpClassSensitive, true
	// Sandbox command execution, file transfer, execution stop, and snapshot
	// capture require bex.sensitive, matching shell tickets (w33/m1061).
	case op == "MCP sandbox_exec" ||
		op == "REST POST /v1/sandboxes/{id}/exec" ||
		(strings.HasPrefix(op, "REST POST /v1/sandboxes/") && (strings.HasSuffix(op, "/runs/{operation}/token") || strings.HasSuffix(op, "/files/{operation}/token") || strings.HasSuffix(op, "/stop") || strings.HasSuffix(op, "/snapshots"))) ||
		strings.Contains(op, "stopSandboxExecution") || strings.Contains(op, "stop_sandbox_execution") ||
		strings.Contains(op, "createSandboxSnapshot") || strings.Contains(op, "create_sandbox_snapshot"):
		return core.OpClassSensitive, true
	// Environment ACL mutations arm/disarm protected-environment Admin guards,
	// network isolation, and inbound IP rules (w31/276).
	case op == "GQL Mutation.setEnvironmentACL" || op == "REST PATCH /v1/environments/{id}/acl":
		return core.OpClassMint, true
	default:
		return "", false
	}
}

func TestMintAndSensitiveHeuristics(t *testing.T) {
	for op, class := range classifiedOps {
		want, matched := heuristicRequiredClass(op)
		if !matched {
			continue
		}
		if class != want {
			t.Errorf("%s: must be %s, got %s", op, want, class)
		}
	}
}

// TestSensitiveMintOverridesAreHeuristicallyPinned is the w4/082 net: every
// Sensitive/Mint override must match heuristicRequiredClass so deleting the
// override + regenerating the matrix fails the suite instead of silently
// downgrading to defaultScopeClass (Read/Write). Invite-preview Read overrides
// are intentionally omitted — Write→Read is the safe direction. A Mint
// override that classGateCensus pins needs no heuristic: the census fails on
// its downgrade (w33/m975).
func TestSensitiveMintOverridesAreHeuristicallyPinned(t *testing.T) {
	censused := classGateCensusOps(classGateCensus)
	var unprotected []string
	for op, want := range scopeClassOverrides {
		if want != core.OpClassSensitive && want != core.OpClassMint {
			continue
		}
		if want == core.OpClassMint && censused[op] {
			continue
		}
		got, matched := heuristicRequiredClass(op)
		if !matched || got != want {
			unprotected = append(unprotected, fmt.Sprintf("%s (override %s, heuristic %q)", op, want, got))
		}
	}
	slices.Sort(unprotected)
	if len(unprotected) != 0 {
		t.Fatalf("Sensitive/Mint overrides without a fail-closed heuristic (%d):\n  %s",
			len(unprotected), strings.Join(unprotected, "\n  "))
	}
}

// TestGraphQLSensitiveNestedFieldsPinned fails closed when a value-returning
// nested resolver is added under Service without registering its field name in
// graphQLSensitiveNestedFields (w4/m106/t002). Keys-only resolvers must stay out.
func TestGraphQLSensitiveNestedFieldsPinned(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller")
	}
	src, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "apps", "graphql.go"))
	if err != nil {
		t.Fatalf("read apps/graphql.go: %v", err)
	}
	text := string(src)
	// Each value-returning nested resolver is registered as:
	//   "<name>": &graphql.Field{ ... Resolve: <fn>, }
	// within a few lines of the Resolve line. Pin name ↔ resolve pairs.
	want := map[string]string{
		"envVarValueResolve":       "envVar",
		"secretFileContentResolve": "secretFile",
	}
	for resolve, field := range want {
		if _, ok := graphQLSensitiveNestedFields[field]; !ok {
			t.Errorf("graphQLSensitiveNestedFields missing %q (resolver %s)", field, resolve)
		}
		idx := strings.Index(text, "Resolve: "+resolve)
		if idx < 0 {
			t.Errorf("apps/graphql.go: missing Resolve: %s", resolve)
			continue
		}
		window := text[max(0, idx-400):idx]
		needle := `"` + field + `":`
		if !strings.Contains(window, needle) {
			t.Errorf("resolver %s must sit on field %q; window=%q", resolve, field, window)
		}
	}
	for _, keysOnly := range []string{"envVarKeysResolve", "secretFileNamesResolve"} {
		idx := strings.Index(text, "Resolve: "+keysOnly)
		if idx < 0 {
			t.Errorf("apps/graphql.go: missing Resolve: %s", keysOnly)
			continue
		}
		window := text[max(0, idx-400):idx]
		for field := range graphQLSensitiveNestedFields {
			if strings.Contains(window, `"`+field+`":`) {
				t.Errorf("keys-only resolver %s must not be registered as sensitive field %q", keysOnly, field)
			}
		}
	}
	// No other Resolve lines may use EnvVarsFrom/SecretFilesFrom for values
	// without being in the registry — grep the two reader call sites that are
	// value paths (EnvVarValue / SecretFileContent are method names on the
	// reader; the nested resolvers above are the only GraphQL entry points).
	if n := strings.Count(text, "EnvVarValue("); n != 1 {
		t.Errorf("apps/graphql.go EnvVarValue call sites = %d, want 1 (envVarValueResolve)", n)
	}
	if n := strings.Count(text, "SecretFileContent("); n != 1 {
		t.Errorf("apps/graphql.go SecretFileContent call sites = %d, want 1 (secretFileContentResolve)", n)
	}
	if len(graphQLSensitiveNestedFields) != 2 {
		t.Errorf("graphQLSensitiveNestedFields has %d entries, want 2 — expand the pin when adding a nested secret field", len(graphQLSensitiveNestedFields))
	}
}

func TestGenerateScopeMatrix(t *testing.T) {
	if os.Getenv("GENERATE_SCOPE_MATRIX") != "1" {
		t.Skip("set GENERATE_SCOPE_MATRIX=1 to rewrite scope_matrix_ops.go")
	}
	live := liveScopeOperations(t)
	var b bytes.Buffer
	b.WriteString(`/*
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

import "github.com/bex-co/bex/lego/backend/internal/core"

// classifiedOps is the exhaustive operation-class table. Regenerated by
// GENERATE_SCOPE_MATRIX=1 go test ./internal/api -run TestGenerateScopeMatrix.
var classifiedOps = map[string]string{
`)
	for _, op := range live {
		fmt.Fprintf(&b, "\t%q: %s,\n", op, opClassConst(classifiedClass(op)))
	}
	b.WriteString("}\n")
	formatted, err := format.Source(b.Bytes())
	if err != nil {
		t.Fatalf("gofmt: %v\n%s", err, b.String())
	}
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller")
	}
	path := filepath.Join(filepath.Dir(thisFile), "scope_matrix_ops.go")
	if err := os.WriteFile(path, formatted, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%d operations)", path, len(live))
}

func opClassConst(class string) string {
	switch class {
	case core.OpClassRead:
		return "core.OpClassRead"
	case core.OpClassWrite:
		return "core.OpClassWrite"
	case core.OpClassSensitive:
		return "core.OpClassSensitive"
	case core.OpClassMint:
		return "core.OpClassMint"
	default:
		return fmt.Sprintf("%q", class)
	}
}
