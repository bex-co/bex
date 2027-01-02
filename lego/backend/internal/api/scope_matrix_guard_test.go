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
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/cliauth"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// authRegistrar registers the OAuth routes Handler mounts beside the features.
func authRegistrar() restRegistrar { return cliauth.New("", nil, nil) }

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

	for _, pattern := range serveMuxPatterns(srv.restHandler(authRegistrar())) {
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

// heuristicRequiredClass returns the Sensitive/Mint class a live op must hold
// when its name matches a known credential-family pattern across REST, GraphQL,
// and MCP spellings. ok=false means no family matched (ordinary read/write).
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
	case strings.Contains(op, "removeWorkspaceMember") || strings.Contains(op, "remove_workspace_member") ||
		strings.Contains(op, "removeOrganizationMember") || strings.Contains(op, "remove_organization_member") ||
		strings.Contains(op, "leaveWorkspace") || strings.Contains(op, "leave_workspace") ||
		strings.Contains(op, "revokeWorkspaceInvite") || strings.Contains(op, "revoke_workspace_invite") ||
		strings.Contains(op, "revokeOrganizationInvite") || strings.Contains(op, "revoke_organization_invite") ||
		op == "REST DELETE /v1/owners/{ownerId}/members/{userId}" ||
		op == "REST DELETE /v1/workspaces/{workspaceId}/members/{userId}" ||
		op == "REST DELETE /v1/workspaces/{workspaceId}/members/me" ||
		op == "REST DELETE /v1/workspaces/{workspaceId}/invites/{inviteId}":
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
	// No app a person connected over OAuth opens a shell (ADR012 § 7).
	case strings.Contains(op, "shell-ticket") || strings.Contains(op, "ephemeral-shell") ||
		strings.Contains(op, "ShellSession") || strings.Contains(op, "create_shell_session"):
		return core.OpClassMint, true
	// A one-off job's command runs with the service's variables and secret files.
	case op == "REST POST /v1/services/{id}/jobs" || op == "GQL Mutation.createJob" || op == "MCP create_job":
		return core.OpClassSensitive, true
	// Sandbox command execution, file transfer, execution stop, and snapshot
	// capture require bex.sensitive (w33/m1061).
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
	for op, action := range actionsByOp {
		if want, matched := heuristicRequiredClass(op); matched && action.class != want {
			t.Errorf("%s: must be %s, got %s", op, want, action.class)
		}
	}
}

// TestGraphQLSensitiveNestedFieldsPinned fails closed when a value-returning
// nested resolver is added under Service without registering its field name in
// graphQLSensitiveNestedFields (w4/m106/t002). Keys-only resolvers must stay out.
func TestGraphQLSensitiveNestedFieldsPinned(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "apps", "graphql.go"))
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

// secretMints are the functions of classGateCensus whose result can read what
// bex.sensitive guards, or that send a stored secret to a new host. A
// credential is held to a role, not to the scopes of the token that made it,
// so each asks an OAuth token for that scope first (ADR012 §7), itself or,
// where one is named, in the function it calls.
var secretMints = map[string]string{
	"apikeys.Service.CreateAPIKey":                     "",
	"apikeys.Service.UpdateAPIKeyPermissions":          "",
	"apikeys.Service.authorizeUpdateAPIKeyPermissions": "",
	"sshkeys.Service.Create":                           "",
	"api.objectStorageAdmin.CreateAccessKey":           "",
	"deploys.Service.GetDeployHook":                    "",
	"deploys.Service.RegenerateDeployHook":             "",
	"postgres.Service.CreateUser":                      "postgres.Service.createUser",
	"sandbox.Service.authorizeStoredSecretMove":        "", // sends a stored secret to another domain
	// A shell reads every variable and secret file.
	"apps.Service.CreateShellSession":          "",
	"jobs.Service.authorizeEphemeralShell":     "",
	"agentsessions.Service.CreateShellSession": "",
	"sandbox.Service.CreateShellSession":       "sandbox.Service.execGate",
}

// otherMints are the rest of classGateCensus, by why bex.write is enough.
var otherMints = map[string][]string{
	"it ends a credential or a membership": {
		"apikeys.Service.RevokeAPIKey", "apikeys.Service.RevokeOrganizationAPIToken", "sshkeys.Service.Delete",
		"api.objectStorageAdmin.RevokeAccessKey", "postgres.Service.authorizeCredentialDelete",
		"members.Service.RemoveFromOrganization", "members.Service.authorizeRemoveFromOrganization",
		"members.Service.Remove", "members.Service.authorizeRemove", "members.Service.LeaveWorkspace",
		"members.Service.RevokeInvite", "members.Service.RevokeOrganizationInvite",
	},
	"its credential reads no secret, or its answer leaves the secret out": {
		"apikeys.Service.ProvisionOrganizationAuditLogToken", // reads audit logs, as bex.read does
		"postgres.Service.CreateCredential",                  // connection info has the password
		"router.Service.Create",                              // answers a boolean; routerAccessKey has the key
		"webhooks.Service.Create", "webhooks.Service.authorizeWebhookCreate", "webhooks.Service.Update",
	},
	"it mints nothing: it says whether the credential or shell verbs would": {
		"postgres.Service.ActionCapabilities", "apps.Service.ActionCapabilities", "sandbox.Service.shellAccess",
	},
	"a member reads secrets by signing in, under the scopes of that sign-in": {
		"members.Service.inviteAddresses", "members.Service.ResendInvite", "members.Service.PreviewInvite",
		"members.Service.receivedInvitesCaller", "members.Service.ChangeRole", "members.Service.authorizeChangeRole",
		"workspaces.Service.memberSubject",
		"members.Service.inviteOrganizationAddresses", "members.Service.PreviewOrganizationInvite",
		"members.Service.ChangeOrganizationRole", "members.Service.authorizeChangeOrganizationRole",
		"members.Service.JoinWorkspace", "members.Service.JoinWorkspaceAsAdmin",
	},
	"it changes a workspace, an organization or a setting": {
		"workspaces.Service.Create", "workspaces.Service.WorkspaceCreationPolicy", "workspaces.Service.authorizeWorkspaceCreation",
		"workspaces.Service.CreateOrganizationWorkspace", "workspaces.Service.Delete", "workspaces.Service.ChangePlan",
		"workspaces.Service.RenameOrganization", "workspaces.Service.ownedOrganization",
		"workspaces.Service.Rename", "workspaces.Service.SetEmail", "workspaces.Service.SetBillingEmail",
		"billing.Service.authorizeBillingChange", "workspaces.Service.SetPipelineSpendLimit",
		"workspaces.Service.SetRequireTwoFactor", "workspaces.Service.SetRequireGoogleLogin",
		"workspaces.Service.SetIPAllowList", "workspaces.Service.SetWorkspacePrivacy",
		"environments.Service.SetACL", "environments.Service.createWithACL",
		"environments.Service.authorizeGate", "projects.Service.authorizeEnvironments",
		"postgres.Service.recoveryEnvironment",
		"apps.Service.applyBlueprintGroupings", "apps.Service.blueprintPlanLimitErrors",
		"apps.Service.placementAdmin",
		"agentsessions.Service.UpdateEnvironment",
	},
	"it decides which addresses reach a resource, whose own credentials still decide who signs in": {
		"postgres.Service.authorizeInboundRules", "keyvalue.Service.authorizeInboundRules", "apps.Service.authorizeInboundRules",
	},
	"it decides what a sandbox starts with, and its answer holds no secret": {
		"sandbox.Service.ImportImage", "sandbox.Service.authorizeEnv",
	},
	"it reads nothing back, and its operations' class asks for bex.sensitive already": {
		"api.objectStorageAdmin.SetBucketPublic",
	},
	"it decides where logs, metrics or alerts go": {
		"logstreams.Service.authorizeOwnerWrite", "logstreams.Service.deleteOwner", "logstreams.Service.authorizeResourceWrite",
		"metricsstream.Service.authorizePutCreate", "metricsstream.Service.Put", "metricsstream.Service.Delete",
		"postgres.Service.authorizeDatadogAPIKey",
		"notifications.Service.RegisterDeviceSubscription", "notifications.Service.RegisterWebPushSubscription",
	},
}

// mintSideProblems holds every function a class gate pins to one side of the
// rule, and each of secretMints to code that asks for the scope: asking names
// the functions that refer to core.RelCanViewSensitive. The read gate's
// functions mint nothing.
func mintSideProblems(census map[string]classGate, asking map[string][]string) []string {
	sides := map[string]int{}
	for site := range secretMints {
		sides[site]++
	}
	for _, sites := range otherMints {
		for _, site := range sites {
			sides[site]++
		}
	}
	var out []string
	for site, g := range census {
		if g.gate == readGate {
			continue
		}
		if sides[site] != 1 {
			out = append(out, fmt.Sprintf("%s has %d entries in secretMints and otherMints, want one: in secretMints if its result can read what bex.sensitive guards or it sends a stored secret to a new host, or in otherMints under why not", site, sides[site]))
		}
	}
	for site := range sides {
		if _, ok := census[site]; !ok {
			out = append(out, fmt.Sprintf("%s takes no class gate any more: remove it from secretMints or otherMints", site))
		}
	}
	for site, callee := range secretMints {
		if asks := cmp.Or(callee, site); asking[asks] == nil {
			out = append(out, fmt.Sprintf("%s is in secretMints, but %s does not ask for core.RelCanViewSensitive", site, asks))
		}
	}
	slices.Sort(out)
	return out
}

func TestEveryMintIsOnOneSideOfTheSensitiveScope(t *testing.T) {
	asking := declSites(t, "..", "RelCanViewSensitive")
	for _, p := range mintSideProblems(classGateCensus, asking) {
		t.Error(p)
	}

	// The guard has teeth: a new gated verb on neither side, and a verb that
	// stopped asking.
	census := maps.Clone(classGateCensus)
	census["deploykeys.Service.Create"] = classGate{gate: mintGate}
	if p := mintSideProblems(census, asking); len(p) != 1 || !strings.Contains(p[0], "deploykeys.Service.Create") {
		t.Errorf("a new credential on neither side reports %v", p)
	}
	silent := maps.Clone(asking)
	delete(silent, "sshkeys.Service.Create")
	if p := mintSideProblems(classGateCensus, silent); len(p) != 1 || !strings.Contains(p[0], "sshkeys.Service.Create") {
		t.Errorf("a verb that no longer asks reports %v", p)
	}
}
