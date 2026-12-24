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
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// scopeClassOverrides is the hand-maintained non-default classification.
// defaultScopeClass treats GET/Query/list_/get_ as read and everything else as
// write; this map lifts mint (durable credentials) and sensitive reveals.
//
// Shell tickets are sensitive (a shell is printenv — can_view_sensitive), not
// mint (they are short-lived, not a durable credential). Deploy-hook GET is
// mint because it reveals/creates an unguessable trigger URL.
var scopeClassOverrides = map[string]string{
	// Read-only bearer preview uses a POST body to keep capabilities out of URLs.
	"REST POST /v1/invites/preview":   core.OpClassRead,
	"MCP preview_workspace_invite":    core.OpClassRead,
	"MCP preview_organization_invite": core.OpClassRead,
	// wait_ blocks on state but writes nothing (ADR094 D6).
	"MCP wait_agent_sessions": core.OpClassRead,
	// Selecting a workspace for an MCP session writes only the session's own
	// state, and needs no more than the read it does of the workspace, as
	// list_workspaces does (w37/m946).
	"MCP select_workspace": core.OpClassRead,
	// Blueprint validation is a read-only dry-run (can_view, KeyBlueprintsView,
	// readOnlyHint: true); REST uses POST for the manifest body and MCP uses
	// validate_ rather than get_/list_ (w34/012).
	"REST POST /v1/blueprints/validate": core.OpClassRead,
	"MCP validate_bex_yml":              core.OpClassRead,
	// Recovery info is a pure read (RelCanView, KeyPostgresView) served on
	// four surfaces; the bex-native POST alias uses POST with no body, like
	// the two overrides above, so it reads as its GET/GraphQL/MCP twins do.
	"REST POST /v1/postgres/{id}/recovery-info": core.OpClassRead,
	// Render's avatarPresignedUpload is a query that mints a one-time upload
	// URL, which the browser then writes the account's or workspace's avatar
	// through (w1/m648): a write.
	"GQL Query.avatarPresignedUpload": core.OpClassWrite,
	// Durable-credential mint. AuthorizeMintClass still runs at the verb.
	"REST POST /v1/api-keys": core.OpClassMint,
	// Changing a key's grant is mint too (w9/m496, I8): it widens what a
	// durable credential may do, so only a person may.
	"REST PATCH /v1/api-keys/{id}":         core.OpClassMint,
	"GQL Mutation.updateApiKeyPermissions": core.OpClassMint,
	"MCP update_api_key_permissions":       core.OpClassMint,
	// Revoking one is a person's too (w34-routine/258); a key still revokes
	// itself.
	"REST DELETE /v1/api-keys/{id}": core.OpClassMint,
	"GQL Mutation.revokeApiKey":     core.OpClassMint,
	"MCP revoke_api_key":            core.OpClassMint,
	"REST POST /v1/ssh-keys":        core.OpClassMint,
	"REST DELETE /v1/ssh-keys/{id}": core.OpClassMint,
	// S3 access keys are durable credentials (ADR112 D3, ADR012 § 7): creating
	// and revoking one are human-only, with the mint class.
	"REST POST /v1/object-storage/{ownerId}/access-keys":        core.OpClassMint,
	"REST DELETE /v1/object-storage/{ownerId}/access-keys/{id}": core.OpClassMint,
	"GQL Mutation.createObjectAccessKey":                        core.OpClassMint,
	"GQL Mutation.revokeObjectAccessKey":                        core.OpClassMint,
	"REST POST /v1/postgres/{id}/users":                         core.OpClassMint,
	"REST POST /v1/postgres/{id}/credentials":                   core.OpClassMint,
	"REST DELETE /v1/postgres/{id}/users/{user}":                core.OpClassMint,
	"REST DELETE /v1/postgres/{id}/credentials/{user}":          core.OpClassMint,
	"REST GET /v1/services/{id}/deploy-hook":                    core.OpClassMint,
	"REST POST /v1/services/{id}/deploy-hook/regenerate":        core.OpClassMint,
	"GQL Mutation.createApiKey":                                 core.OpClassMint,
	"GQL Mutation.provisionOrganizationAuditLogToken":           core.OpClassMint, // w1/m657
	"GQL Mutation.createRouterKey":                              core.OpClassMint,
	"GQL Query.routerOverview":                                  core.OpClassSensitive,
	"GQL Query.routerAccessKey":                                 core.OpClassSensitive,
	"GQL Mutation.createSSHKey":                                 core.OpClassMint,
	"GQL Mutation.deleteSSHKey":                                 core.OpClassMint,
	"GQL Mutation.createDatabaseUser":                           core.OpClassMint,
	"GQL Mutation.createDatabaseCredential":                     core.OpClassMint,
	"GQL Mutation.deleteDatabaseUser":                           core.OpClassMint,
	"GQL Mutation.deleteDatabaseCredential":                     core.OpClassMint,
	"GQL Mutation.createWebhookEndpoint":                        core.OpClassMint,
	"GQL Query.deployHook":                                      core.OpClassMint,
	"GQL Mutation.regenerateDeployHook":                         core.OpClassMint,
	"MCP create_api_key":                                        core.OpClassMint,
	"MCP add_ssh_key":                                           core.OpClassMint,
	"MCP delete_ssh_key":                                        core.OpClassMint,
	"MCP create_postgres_user":                                  core.OpClassMint,
	"MCP create_postgres_credential":                            core.OpClassMint,
	"MCP delete_postgres_user":                                  core.OpClassMint,
	"MCP delete_postgres_credential":                            core.OpClassMint,
	"MCP create_webhook_endpoint":                               core.OpClassMint,
	"MCP get_deploy_hook":                                       core.OpClassMint,
	"MCP regenerate_deploy_hook":                                core.OpClassMint,
	"REST POST /v1/webhooks":                                    core.OpClassMint,

	// Env-var / secret-file value reveals (list responses include values).
	"REST GET /v1/services/{id}/env-vars":              core.OpClassSensitive,
	"REST GET /v1/services/{id}/env-vars/{key}":        core.OpClassSensitive,
	"REST GET /v1/services/{id}/secret-files":          core.OpClassSensitive,
	"REST GET /v1/services/{id}/secret-files/{name}":   core.OpClassSensitive,
	"REST GET /v1/env-groups/{id}/env-vars/{key}":      core.OpClassSensitive,
	"REST GET /v1/env-groups/{id}/secret-files/{name}": core.OpClassSensitive,
	// Render Build Sources answer not offered today (w2/m251); classed now as
	// their real handlers will be (w2/m254), so mounting them cannot downgrade.
	"REST GET /v1/build-sources/{buildSourceId}/env-vars":                 core.OpClassSensitive,
	"REST GET /v1/build-sources/{buildSourceId}/env-vars/{envVarKey}":     core.OpClassSensitive,
	"REST GET /v1/build-sources/{buildSourceId}/secret-files":             core.OpClassSensitive,
	"REST GET /v1/build-sources/{buildSourceId}/secret-files/{envVarKey}": core.OpClassSensitive,
	"GQL Query.envVars":             core.OpClassSensitive,
	"GQL Query.secretFiles":         core.OpClassSensitive,
	"GQL Query.envGroupVar":         core.OpClassSensitive,
	"GQL Query.envGroupSecretFile":  core.OpClassSensitive,
	"MCP list_env_vars":             core.OpClassSensitive,
	"MCP get_env_var":               core.OpClassSensitive,
	"MCP list_secret_files":         core.OpClassSensitive,
	"MCP get_secret_file":           core.OpClassSensitive,
	"MCP get_env_group_var":         core.OpClassSensitive,
	"MCP get_env_group_secret_file": core.OpClassSensitive,

	// Render's names-only read (w5/205) still reads the service's environment
	// under can_view_sensitive, as REST's env-vars list and GraphQL envVarKeys do.
	"MCP list_environment_variables": core.OpClassSensitive,

	// Linking materializes every environment-group value in App workload code.
	"REST POST /v1/env-groups/{id}/services/{serviceId}":                  core.OpClassSensitive,
	"REST POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}": core.OpClassSensitive,
	"GQL Mutation.linkEnvGroup":                                           core.OpClassSensitive,
	"MCP link_env_group":                                                  core.OpClassSensitive,

	// Datastore connection info, SQL text, dump URLs, live query text.
	"REST GET /v1/postgres/{id}/connection-info": core.OpClassSensitive,
	"REST POST /v1/postgres/{id}/query":          core.OpClassSensitive,
	"REST GET /v1/postgres/{id}/export":          core.OpClassSensitive,
	// A presigned URL for an object hands over customer bytes the way a dump
	// URL does (ADR112 D6); left a plain read, a bex.read-only human token
	// could read every object of its workspace. Listing keys stays a read.
	"REST GET /v1/objects/{ownerId}/{region}/{key...}": core.OpClassSensitive,
	"REST GET /v1/postgres/{id}/processes":             core.OpClassSensitive,
	"REST GET /v1/postgres/{id}/query/processes":       core.OpClassSensitive,
	"REST GET /v1/postgres/{id}/top-queries":           core.OpClassSensitive,
	"REST GET /v1/postgres/{id}/query/top-queries":     core.OpClassSensitive,
	"REST GET /v1/key-value/{id}/connection-info":      core.OpClassSensitive,
	"REST GET /v1/redis/{id}/connection-info":          core.OpClassSensitive,
	"GQL Query.databaseConnectionInfo":                 core.OpClassSensitive,
	// Deploying a database's admin app hands the new service the database's
	// credential (w4/m551): sensitive here, and the create inside it is
	// can_create at the verb.
	"GQL Mutation.deployPostgresAdminApp": core.OpClassSensitive,
	"GQL Query.databaseExports":           core.OpClassSensitive,
	"GQL Query.databaseProcesses":         core.OpClassSensitive,
	"GQL Query.databaseTopQueries":        core.OpClassSensitive,
	"GQL Query.keyValueConnectionInfo":    core.OpClassSensitive,
	"MCP list_postgres_exports":           core.OpClassSensitive,
	"MCP list_postgres_processes":         core.OpClassSensitive,
	"MCP list_postgres_top_queries":       core.OpClassSensitive,
	"MCP query_render_postgres":           core.OpClassSensitive,
	// The GraphQL twin of the console query above (w6/m732 sibling): it runs
	// the same arbitrary SQL through the same verb, so it holds the same
	// sensitive class as the REST and MCP projections.
	"GQL Mutation.executeDatabaseQuery": core.OpClassSensitive,

	// Blueprint preview/generate can include env values.
	"REST POST /v1/blueprints/preview":  core.OpClassSensitive,
	"REST POST /v1/blueprints/generate": core.OpClassSensitive,
	"GQL Query.blueprintPreview":        core.OpClassSensitive,
	"GQL Query.generateBlueprint":       core.OpClassSensitive,
	"MCP preview_blueprint":             core.OpClassSensitive,
	"MCP generate_blueprint":            core.OpClassSensitive,

	// Browser Web Shell ticket and ephemeral shell: can_view_sensitive, short-lived, not mint.
	"REST POST /v1/services/{id}/ephemeral-shell": core.OpClassSensitive,
	"REST POST /v1/services/{id}/shell-ticket":    core.OpClassSensitive,
	"GQL Mutation.createShellSession":             core.OpClassSensitive,
	// An agent session's Terminal ticket (w10/m615): the same shell, into its
	// sandbox. Its mint may start the sandbox, which Resume's own can_operate
	// check holds to the write capability.
	"REST POST /v1/agent-sessions/{id}/shell-ticket": core.OpClassSensitive,
	"GQL Mutation.createAgentSessionShellSession":    core.OpClassSensitive,

	// Sandbox command execution, file transfer, execution stop, and snapshot
	// capture: arbitrary command execution, file access, and rootfs capture are
	// sensitive (bex.sensitive, matching shell tickets), not mint. Scoped API
	// keys remain CapabilityExempt and governed by key_permission_ops.go
	// (w33/m1061).
	"MCP sandbox_exec":                                     core.OpClassSensitive,
	"REST POST /v1/sandboxes/{id}/exec":                    core.OpClassSensitive,
	"REST POST /v1/sandboxes/{id}/runs/{operation}/token":  core.OpClassSensitive,
	"REST POST /v1/sandboxes/{id}/files/{operation}/token": core.OpClassSensitive,
	"MCP stop_sandbox_execution":                           core.OpClassSensitive,
	"REST POST /v1/sandboxes/{id}/execs/{execId}/stop":     core.OpClassSensitive,
	"GQL Mutation.stopSandboxExecution":                    core.OpClassSensitive,
	"MCP create_sandbox_snapshot":                          core.OpClassSensitive,
	"REST POST /v1/sandboxes/{id}/snapshots":               core.OpClassSensitive,
	"GQL Mutation.createSandboxSnapshot":                   core.OpClassSensitive,
	// The sandbox drawer's Shell ticket (w8-routine/m991): a shell runs
	// commands in the sandbox, as its exec does.
	"GQL Mutation.createSandboxShellSession": core.OpClassSensitive,

	// Membership issuance and redemption (an invite, its resend, its
	// redemption, a role change) are mint too: each establishes a durable
	// membership that outlives the caller's credential (round 24, H-1;
	// w34-routine/044).
	"REST POST /v1/invites/accept":                                     core.OpClassMint,
	"REST POST /v1/workspaces/{workspaceId}/members":                   core.OpClassMint,
	"REST POST /v1/workspaces/{workspaceId}/invites/{inviteId}/resend": core.OpClassMint,
	"REST PATCH /v1/owners/{ownerId}/members/{userId}":                 core.OpClassMint,
	"REST PATCH /v1/workspaces/{workspaceId}/members/{userId}":         core.OpClassMint,
	"GQL Mutation.acceptWorkspaceInvite":                               core.OpClassMint,
	"GQL Mutation.inviteWorkspaceMember":                               core.OpClassMint,
	"GQL Mutation.inviteWorkspaceMembers":                              core.OpClassMint,
	"GQL Mutation.resendWorkspaceInvite":                               core.OpClassMint,
	"GQL Mutation.changeWorkspaceMemberRole":                           core.OpClassMint,
	"MCP accept_workspace_invite":                                      core.OpClassMint,
	"MCP invite_workspace_member":                                      core.OpClassMint,
	"MCP invite_workspace_members":                                     core.OpClassMint,
	"MCP resend_workspace_invite":                                      core.OpClassMint,
	"MCP change_workspace_member_role":                                 core.OpClassMint,
	// An org invite, its redemption, and an org role change are membership
	// issuance too (w7/m464, ADR115 D4; w34-routine/044): an org membership
	// outlives the caller's credential. Removing an org member and the
	// self-joins take the same mint gate at the verb: removal ends
	// memberships in every org workspace past the caller's consent, and a
	// join writes a durable (for JoinWorkspaceAsAdmin, administrator)
	// membership even for the caller's own subject.
	"GQL Mutation.acceptOrganizationInvite":     core.OpClassMint,
	"GQL Mutation.inviteOrganizationMember":     core.OpClassMint,
	"GQL Mutation.inviteOrganizationMembers":    core.OpClassMint,
	"GQL Mutation.changeOrganizationMemberRole": core.OpClassMint,
	"GQL Mutation.removeOrganizationMember":     core.OpClassMint,
	"GQL Mutation.joinWorkspace":                core.OpClassMint,
	"GQL Mutation.joinWorkspaceAsAdmin":         core.OpClassMint,
	"MCP accept_organization_invite":            core.OpClassMint,
	"MCP invite_organization_member":            core.OpClassMint,
	"MCP invite_organization_members":           core.OpClassMint,
	"MCP change_organization_member_role":       core.OpClassMint,
	"MCP remove_organization_member":            core.OpClassMint,
	"MCP join_workspace":                        core.OpClassMint,
	"MCP join_workspace_as_admin":               core.OpClassMint,

	// An OAuth connect's callback is a GET only because the provider sends the
	// browser back with one; it stores a connection, so it is a write.
	"REST GET /v1/git/callback":                         core.OpClassWrite,
	"REST GET /v1/notification-settings/slack/callback": core.OpClassWrite,

	// Pure environment ACL mutations arm/disarm protected-environment Admin
	// guards, network isolation, and inbound IP allow-lists (w31/276).
	"REST PATCH /v1/environments/{id}/acl": core.OpClassMint,
	"GQL Mutation.setEnvironmentACL":       core.OpClassMint,

	// Verbs whose effect outlives a delegated client's consent where the
	// person would not see it (ADR012 §7, w33/m975). Each takes its class gate
	// at the verb, and classGateCensus pins the pair: deleting a workspace,
	// an org's sign-in rules, name and audit-log key revocation (the mint
	// gate), a workspace's sign-in rules, name, IP rules and billing email
	// (the export gate, so an attributed key with workspace.settings.manage
	// keeps them).
	"GQL Mutation.deleteWorkspace":                        core.OpClassMint,
	"GQL Mutation.renameOrganization":                     core.OpClassMint,
	"GQL Mutation.setOrganizationRequireTwoFactor":        core.OpClassMint,
	"GQL Mutation.updateIs2FARequiredForOrg":              core.OpClassMint,
	"GQL Mutation.setOrganizationRequireGoogleLogin":      core.OpClassMint,
	"GQL Mutation.updateOrgAllowedLoginMethods":           core.OpClassMint,
	"GQL Mutation.revokeOrganizationAPIToken":             core.OpClassMint,
	"GQL Mutation.renameWorkspace":                        core.OpClassMint,
	"GQL Mutation.setWorkspaceEmail":                      core.OpClassMint,
	"GQL Mutation.setWorkspaceRequireTwoFactor":           core.OpClassMint,
	"GQL Mutation.setWorkspaceRequireGoogleLogin":         core.OpClassMint,
	"GQL Mutation.setWorkspaceIPAllowList":                core.OpClassMint,
	"GQL Mutation.setWorkspaceBillingEmail":               core.OpClassMint,
	"MCP update_billing_email":                            core.OpClassMint,
	"REST PUT /v1/workspaces/{workspaceId}/billing/email": core.OpClassMint,
	// Where a workspace's logs and metrics are sent, who may join it (the
	// export gate), and which devices and browsers receive its notifications
	// (the mint gate).
	"REST PUT /v1/logs/streams/owner/{ownerId}":            core.OpClassMint,
	"REST DELETE /v1/logs/streams/owner/{ownerId}":         core.OpClassMint,
	"REST PUT /v1/logs/streams/resource/{resourceId}":      core.OpClassMint,
	"REST DELETE /v1/logs/streams/resource/{resourceId}":   core.OpClassMint,
	"GQL Mutation.updateLogStream":                         core.OpClassMint,
	"GQL Mutation.deleteLogStreamSetting":                  core.OpClassMint,
	"REST PUT /v1/metrics-stream/{ownerId}":                core.OpClassMint,
	"REST DELETE /v1/metrics-stream/{ownerId}":             core.OpClassMint,
	"GQL Mutation.createOtelIntegration":                   core.OpClassMint,
	"GQL Mutation.updateOtelIntegration":                   core.OpClassMint,
	"GQL Mutation.deleteOtelIntegration":                   core.OpClassMint,
	"GQL Mutation.setWorkspacePrivacy":                     core.OpClassMint,
	"MCP set_workspace_privacy":                            core.OpClassMint,
	"REST POST /v1/notification-device-subscriptions":      core.OpClassMint,
	"GQL Mutation.registerNotificationDeviceSubscription":  core.OpClassMint,
	"REST POST /v1/notification-webpush-subscriptions":     core.OpClassMint,
	"GQL Mutation.registerNotificationWebPushSubscription": core.OpClassMint,
	// Creating a workspace makes its creator a durable admin, and has taken
	// the mint gate since round 24; its two reads ask can_create too, so they
	// are mint, not read (w34-routine/210).
	"GQL Mutation.createWorkspace":             core.OpClassMint,
	"GQL Mutation.prepareWorkspaceCreation":    core.OpClassMint,
	"GQL Mutation.finalizeWorkspaceCreation":   core.OpClassMint,
	"GQL Mutation.cancelWorkspaceCreation":     core.OpClassMint,
	"GQL Query.workspaceCreationPolicy":        core.OpClassMint,
	"GQL Query.workspaceCreationAttempt":       core.OpClassMint,
	"GQL Mutation.createOrganizationWorkspace": core.OpClassMint,
	"MCP create_organization_workspace":        core.OpClassMint,

	// Publishing a bucket exposes objects a token without bex.sensitive may
	// not read (w33/m975 t006); cloning an env group copies, and on REST
	// returns, every value it holds (w34-routine/210).
	"GQL Mutation.setObjectBucketPublic":                            core.OpClassSensitive,
	"REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public": core.OpClassSensitive,
	"GQL Mutation.cloneEnvGroup":                                    core.OpClassSensitive,
	"MCP clone_env_group":                                           core.OpClassSensitive,
	"REST POST /v1/env-groups/{id}/clone":                           core.OpClassSensitive,
}

// defaultScopeClass is the mechanical default: REST GET/HEAD, GraphQL Query,
// and MCP list_/get_ tools are read; everything else is write. Mint and
// sensitive reveals are listed in scopeClassOverrides.
func defaultScopeClass(op string) string {
	switch {
	case strings.HasPrefix(op, "REST GET "), strings.HasPrefix(op, "REST HEAD "):
		return core.OpClassRead
	case strings.HasPrefix(op, "GQL Query."):
		return core.OpClassRead
	case strings.HasPrefix(op, "MCP "):
		name := strings.TrimPrefix(op, "MCP ")
		if strings.HasPrefix(name, "list_") || strings.HasPrefix(name, "get_") {
			return core.OpClassRead
		}
		return core.OpClassWrite
	default:
		return core.OpClassWrite
	}
}

// classifiedClass is the class the guard generates into classifiedOps for op:
// its override, else the mechanical default.
func classifiedClass(op string) string {
	if class, ok := scopeClassOverrides[op]; ok {
		return class
	}
	return defaultScopeClass(op)
}
