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
	"maps"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w33/m974 t009: a key's relation checks run on a copy of its creator's
// role, so an Admin's key passes an Admin-only verb whatever its grant says.
// An operation whose verb is Admin-only must therefore need an action only an
// Admin can grant, or no scoped key reaches it Admin powers under a
// Developer-level label (agents: read_write editing every member's skills,
// objects: read_write publishing a bucket). These tables pin which
// operations those are, and the guard below holds each to it.

// adminOnlyVerbs maps every verb the allow-all sweep sees check can_manage
// (captureVerbRelations) to the operations that call it. A new Admin-only
// verb fails TestAdminOnlyVerbsAreMapped until its operations are listed.
var adminOnlyVerbs = map[string][]string{
	"*agentsessions.Service.BuildRepoEnvironment":               {"REST POST /v1/agent-repo-environments/{owner}/{repo}/builds", "GQL Mutation.buildAgentRepoEnvironment", "MCP build_agent_repo_environment"},
	"*agentsessions.Service.CreateAgentSkill":                   {"REST POST /v1/agent-skills", "GQL Mutation.createAgentSkill", "MCP create_agent_skill"},
	"*agentsessions.Service.DeleteAgentSecret":                  {"REST DELETE /v1/agent-secrets/{name}", "GQL Mutation.deleteAgentSecret", "MCP delete_agent_secret"},
	"*agentsessions.Service.DeleteAgentSkill":                   {"REST DELETE /v1/agent-skills/{ref}", "GQL Mutation.deleteAgentSkill", "MCP delete_agent_skill"},
	"*agentsessions.Service.DeleteRepoEnvironment":              {"REST DELETE /v1/agent-repo-environments/{owner}/{repo}", "GQL Mutation.deleteAgentRepoEnvironment", "MCP delete_agent_repo_environment"},
	"*agentsessions.Service.SetAgentSecret":                     {"REST PUT /v1/agent-secrets/{name}", "GQL Mutation.setAgentSecret", "MCP set_agent_secret"},
	"*agentsessions.Service.SetRepoEnvironment":                 {"REST PUT /v1/agent-repo-environments/{owner}/{repo}", "GQL Mutation.setAgentRepoEnvironment", "MCP set_agent_repo_environment"},
	"*agentsessions.Service.TakeOverAgentAutomation":            {"REST POST /v1/agent-automations/{id}/take-over", "GQL Mutation.takeOverAgentAutomation", "MCP take_over_agent_automation"},
	"*agentsessions.Service.UpdateAgentSkill":                   {"REST PATCH /v1/agent-skills/{ref}", "GQL Mutation.updateAgentSkill", "MCP update_agent_skill"},
	"*agentsessions.Service.UpdateEnvironment":                  {"REST PATCH /v1/agent-environment", "GQL Mutation.updateAgentEnvironment", "MCP update_agent_environment"},
	"*apikeys.Service.ProvisionOrganizationAuditLogToken":       {"GQL Mutation.provisionOrganizationAuditLogToken"},
	"*apikeys.Service.RevokeOrganizationAPIToken":               {"GQL Mutation.revokeOrganizationAPIToken"},
	"*audit.Service.List":                                       {"REST GET /v1/owners/{ownerId}/audit-logs", "GQL Query.auditLogs"},
	"*audit.Service.ListOrganization":                           {"REST GET /v1/organizations/{orgId}/audit-logs", "GQL Query.organizationAuditLogs"},
	"*environments.Service.SetACL":                              {"REST PATCH /v1/environments/{id}/acl", "GQL Mutation.setEnvironmentACL"},
	"*github.Service.Disconnect":                                {"REST DELETE /v1/git/connections/{installationId}", "REST DELETE /v1/git/connection", "GQL Mutation.disconnectGit"},
	"*github.Service.GetClaimSelection":                         {"REST GET /v1/git/claim/selections/{id}", "GQL Query.gitClaimSelection"},
	"*github.Service.SelectClaim":                               {"REST POST /v1/git/claim/selections/{id}", "GQL Mutation.selectGitClaim"},
	"*github.Service.StartClaim":                                {"REST POST /v1/git/claim", "GQL Mutation.claimGit"},
	"*github.Service.StartConnect":                              {"REST POST /v1/git/connect", "GQL Mutation.connectGit"},
	"*members.Service.ChangeOrganizationRole":                   {"GQL Mutation.changeOrganizationMemberRole", "MCP change_organization_member_role"},
	"*members.Service.ChangeRole":                               {"REST PATCH /v1/workspaces/{workspaceId}/members/{userId}", "GQL Mutation.changeWorkspaceMemberRole", "MCP change_workspace_member_role"},
	"*members.Service.Invite":                                   {"REST POST /v1/workspaces/{workspaceId}/members", "GQL Mutation.inviteWorkspaceMember", "MCP invite_workspace_member"},
	"*members.Service.InviteToOrganization":                     {"GQL Mutation.inviteOrganizationMember", "MCP invite_organization_member"},
	"*members.Service.InviteMany":                               {"REST POST /v1/workspaces/{workspaceId}/members", "GQL Mutation.inviteWorkspaceMembers", "MCP invite_workspace_members"},
	"*members.Service.InviteManyToOrganization":                 {"GQL Mutation.inviteOrganizationMembers", "MCP invite_organization_members"},
	"*members.Service.ListInvites":                              {"REST GET /v1/workspaces/{workspaceId}/invites", "GQL Query.workspaceInvites", "MCP list_workspace_invites"},
	"*members.Service.ListOrganizationInvites":                  {"GQL Query.organizationInvites", "MCP list_organization_invites"},
	"*members.Service.Remove":                                   {"REST DELETE /v1/workspaces/{workspaceId}/members/{userId}", "GQL Mutation.removeWorkspaceMember", "MCP remove_workspace_member"},
	"*members.Service.RemoveFromOrganization":                   {"GQL Mutation.removeOrganizationMember", "MCP remove_organization_member"},
	"*members.Service.ResendInvite":                             {"REST POST /v1/workspaces/{workspaceId}/invites/{inviteId}/resend", "GQL Mutation.resendWorkspaceInvite", "MCP resend_workspace_invite"},
	"*members.Service.RevokeInvite":                             {"REST DELETE /v1/workspaces/{workspaceId}/invites/{inviteId}", "GQL Mutation.revokeWorkspaceInvite", "MCP revoke_workspace_invite"},
	"*members.Service.RevokeOrganizationInvite":                 {"GQL Mutation.revokeOrganizationInvite", "MCP revoke_organization_invite"},
	"*notifications.Service.StartSlackConnect":                  {"REST POST /v1/notification-settings/owners/{ownerId}/slack", "GQL Mutation.slackAuth"},
	"*notifications.Service.DisconnectSlack":                    {"REST DELETE /v1/notification-settings/owners/{ownerId}/slack", "GQL Mutation.removeSlackAuth", "MCP disconnect_slack_notifications"},
	"*notifications.Service.UpdateOwnerSettings":                {"REST PATCH /v1/notification-settings/owners/{ownerId}", "GQL Mutation.updateOwnerNotificationSettings", "MCP update_owner_notification_settings"},
	"*registrycreds.Service.Create":                             {"REST POST /v1/registrycredentials", "GQL Mutation.createRegistryCredential", "MCP create_registry_credential"},
	"*registrycreds.Service.Delete":                             {"REST DELETE /v1/registrycredentials/{id}", "GQL Mutation.deleteRegistryCredential", "MCP delete_registry_credential"},
	"*registrycreds.Service.ServicesForRegistryCredential":      {"GQL Query.servicesForRegistryCredential"},
	"*registrycreds.Service.Update":                             {"REST PATCH /v1/registrycredentials/{id}", "GQL Mutation.updateRegistryCredential", "MCP update_registry_credential"},
	"*registrycreds.Service.UpdateRegistryCredentialOnServices": {"GQL Mutation.updateRegistryCredentialOnServices"},
	"*registrycreds.Service.ValidateRegistryCredentialUpdate":   {"GQL Query.validateRegistryCredentialUpdate"},
	"*sandbox.Service.DeleteGroupCredential":                    {"REST DELETE /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}", "GQL Mutation.deleteSandboxGroupCredential", "MCP delete_sandbox_group_credential"},
	"*sandbox.Service.RestoreGroupCredential":                   {"REST POST /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}/restore", "GQL Mutation.restoreSandboxGroupCredential", "MCP restore_sandbox_group_credential"},
	"*sandbox.Service.UpdateGroup":                              {"REST PATCH /v1/sandbox-groups/{sandboxGroupId}", "GQL Mutation.updateSandboxGroup", "MCP update_sandbox_group"},
	"*metricsstream.Service.Delete":                             {"REST DELETE /v1/metrics-stream/{ownerId}", "GQL Mutation.deleteOtelIntegration"},
	"*metricsstream.Service.Put":                                {"REST PUT /v1/metrics-stream/{ownerId}", "GQL Mutation.createOtelIntegration", "GQL Mutation.updateOtelIntegration"},
	"*logstreams.Service.DeleteOwner":                           {"REST DELETE /v1/logs/streams/owner/{ownerId}", "GQL Mutation.deleteLogStreamSetting"},
	"*logstreams.Service.PutOwner":                              {"REST PUT /v1/logs/streams/owner/{ownerId}", "GQL Mutation.updateLogStream"},
	"*webhooks.Service.Create":                                  {"REST POST /v1/webhooks", "GQL Mutation.createWebhookEndpoint", "MCP create_webhook_endpoint"},
	"*webhooks.Service.Delete":                                  {"REST DELETE /v1/webhooks/{id}", "GQL Mutation.deleteWebhookEndpoint", "MCP delete_webhook_endpoint"},
	"*webhooks.Service.Resend":                                  {"REST POST /v1/webhooks/{id}/events/{attemptId}/resend", "GQL Mutation.resendWebhookDelivery", "MCP resend_webhook_delivery"},
	"*webhooks.Service.SetEnabled":                              {"GQL Mutation.setWebhookEndpointEnabled"},
	"*webhooks.Service.Update":                                  {"REST PATCH /v1/webhooks/{id}", "GQL Mutation.updateWebhookEndpoint", "MCP update_webhook_endpoint"},
	"*workspaces.Service.ChangePlan":                            {"GQL Mutation.changeWorkspacePlan"},
	"*workspaces.Service.Delete":                                {"GQL Mutation.deleteWorkspace"},
	"*workspaces.Service.EnforcedLoginCheck":                    {"GQL Query.enforcedLoginCheck"},
	"*workspaces.Service.LoginRequirementImpact":                {"GQL Query.workspaceLoginRequirementImpact"},
	"*workspaces.Service.NonCompliantMembers":                   {"GQL Query.workspaceNonCompliantMembers"},
	"*workspaces.Service.OrganizationLoginRequirementImpact":    {"GQL Query.organizationLoginRequirementImpact"},
	"*workspaces.Service.PlanChangeBlockers":                    {"GQL Query.workspacePlanChangeBlockers"},
	"*workspaces.Service.PlanChangeEffects":                     {"GQL Query.workspacePlanChangeEffects"},
	"*workspaces.Service.RemoveMember":                          {"REST DELETE /v1/owners/{ownerId}/members/{userId}"},
	"*workspaces.Service.Rename":                                {"GQL Mutation.renameWorkspace"},
	"*workspaces.Service.SetEmail":                              {"GQL Mutation.setWorkspaceEmail"},
	"*workspaces.Service.RenameOrganization":                    {"GQL Mutation.renameOrganization"},
	"*workspaces.Service.SendTwoFactorReminders":                {"GQL Mutation.sendWorkspaceTwoFactorReminders"},
	"*workspaces.Service.SetIPAllowList":                        {"GQL Mutation.setWorkspaceIPAllowList"},
	"*workspaces.Service.SetOrganizationLoginMethods":           {"GQL Mutation.updateOrgAllowedLoginMethods"},
	"*workspaces.Service.SetOrganizationRequireGoogleLogin":     {"GQL Mutation.setOrganizationRequireGoogleLogin"},
	"*workspaces.Service.SetOrganizationRequireTwoFactor":       {"GQL Mutation.setOrganizationRequireTwoFactor", "GQL Mutation.updateIs2FARequiredForOrg"},
	"*workspaces.Service.SetOverlappingDeployPolicy":            {"GQL Mutation.setWorkspaceOverlappingDeployPolicy"},
	"*workspaces.Service.SetRequireGoogleLogin":                 {"GQL Mutation.setWorkspaceRequireGoogleLogin"},
	"*workspaces.Service.SetRequireTwoFactor":                   {"GQL Mutation.setWorkspaceRequireTwoFactor"},
	"*workspaces.Service.SetWorkspacePrivacy":                   {"GQL Mutation.setWorkspacePrivacy", "MCP set_workspace_privacy"},
	"*workspaces.Service.UpdateMember":                          {"REST PATCH /v1/owners/{ownerId}/members/{userId}"},
}

// adminCheckedOnABranch are the swept verbs that check can_manage only on one
// branch, each with the branch: they are not Admin-only.
var adminCheckedOnABranch = map[string]string{
	"*apikeys.Service.ListOrganizationAPITokens": "reached only through GQL Query.organization's organizationAPITokens field, which needs KeyNoGrant",
	"*apikeys.Service.RevokeAPIKey":              "can_manage only for a key that is not the caller's, which is then not found (keyRelation); the one key an API key revokes is itself, with can_manage_keys",
	"*apikeys.Service.UpdateAPIKeyPermissions":   "can_manage only for a key that is not the caller's, which is then not found (keyRelation); a mint-class verb no API key calls",
	"*keyvalue.Service.SetWorkspaceIPAllowList":  "no operation of its own: workspaces.SetIPAllowList's fan-out to the workspace's Key Value instances",
	"*postgres.Service.SetWorkspaceIPAllowList":  "no operation of its own: workspaces.SetIPAllowList's fan-out to the workspace's Postgres databases",
	"*members.Service.Capabilities":              "a projection: it probes can_manage to report it, and its gate is can_view",
}

// adminOnlyOutsideTheSweep are the Admin-only operations whose verb the sweep
// does not reach, each with its verb.
var adminOnlyOutsideTheSweep = map[string]string{
	"GQL Query.avatarPresignedUpload":                               "avatars.PresignedUpload: a workspace's avatar is its Admins'",
	"GQL Mutation.deleteAvatar":                                     "avatars.DeleteAvatar: a workspace's avatar is its Admins'",
	"REST GET /v1/git/callback":                                     "github connectFromCallback / claimFromCallback: completes an Admin's connect or claim",
	"REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public": "api objectStorageAdmin.SetBucketPublic",
	"GQL Mutation.setObjectBucketPublic":                            "api objectStorageAdmin.SetBucketPublic",
}

// adminOnlyOnRendersRow are the Admin-only operations whose entry is the row
// Render's own table gives the action, below Admin level. Requiring more
// would make bex stricter than Render (ADR008 Render parity first), so the
// creator ceiling alone keeps them to an Admin's key.
var adminOnlyOnRendersRow = map[string]string{
	"REST GET /v1/workspaces/{workspaceId}/invites":                                    "Render's View workspace members: the people of the workspace and their emails",
	"GQL Query.workspaceInvites":                                                       "Render's View workspace members: the people of the workspace and their emails",
	"MCP list_workspace_invites":                                                       "Render's View workspace members: the people of the workspace and their emails",
	"REST PATCH /v1/environments/{id}/acl":                                             "Render's Projects Read & write: Configure protected environments and cross-environment traffic blocking",
	"GQL Mutation.setEnvironmentACL":                                                   "Render's Projects Read & write: Configure protected environments and cross-environment traffic blocking",
	"REST DELETE /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}":       "Render's Manage sandbox credentials: Create, update, delete, and restore brokered credentials",
	"GQL Mutation.deleteSandboxGroupCredential":                                        "Render's Manage sandbox credentials: Create, update, delete, and restore brokered credentials",
	"MCP delete_sandbox_group_credential":                                              "Render's Manage sandbox credentials: Create, update, delete, and restore brokered credentials",
	"REST POST /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}/restore": "Render's Manage sandbox credentials: Create, update, delete, and restore brokered credentials",
	"GQL Mutation.restoreSandboxGroupCredential":                                       "Render's Manage sandbox credentials: Create, update, delete, and restore brokered credentials",
	"MCP restore_sandbox_group_credential":                                             "Render's Manage sandbox credentials: Create, update, delete, and restore brokered credentials",
	"REST PATCH /v1/sandbox-groups/{sandboxGroupId}":                                   "Render's Sandbox lifecycle and snapshots: Read & write, on an Admin's key (the SDK references' updateGroup, w2/143)",
	"GQL Mutation.updateSandboxGroup":                                                  "Render's Sandbox lifecycle and snapshots: Read & write, on an Admin's key (the SDK references' updateGroup, w2/143)",
	"MCP update_sandbox_group":                                                         "Render's Sandbox lifecycle and snapshots: Read & write, on an Admin's key (the SDK references' updateGroup, w2/143)",
}

// adminOnlyOperations is every operation of the tables above, sorted.
func adminOnlyOperations() []string {
	var out []string
	for _, ops := range adminOnlyVerbs {
		out = append(out, ops...)
	}
	out = append(out, slices.Collect(maps.Keys(adminOnlyOutsideTheSweep))...)
	slices.Sort(out)
	return slices.Compact(out)
}

// adminLevelActions are the actions only an Admin can grant: every catalog
// level that grants one needs the admin role (core.KeyLevelRequiredRole).
func adminLevelActions() map[core.KeyAction]bool {
	admin, below := map[core.KeyAction]bool{}, map[core.KeyAction]bool{}
	for _, area := range core.KeyPermissionCatalog {
		for _, p := range area.Permissions {
			for _, l := range p.Levels {
				for _, a := range l.Actions {
					if core.KeyLevelRequiredRole(l) == "admin" {
						admin[a] = true
					} else {
						below[a] = true
					}
				}
			}
		}
	}
	for a := range below {
		delete(admin, a)
	}
	return admin
}

// adminOnlyBelowAdmin is the guard's comparison: the operations among ops
// whose row in actions is neither KeyNoGrant nor holds an Admin-level
// action, less Render's own rows (adminOnlyOnRendersRow).
func adminOnlyBelowAdmin(ops []string, actions map[string]apiAction) []string {
	admin := adminLevelActions()
	var out []string
	for _, op := range ops {
		if _, ok := adminOnlyOnRendersRow[op]; ok {
			continue
		}
		if !slices.ContainsFunc(actions[op].key, func(a core.KeyAction) bool { return admin[a] || a == core.KeyNoGrant }) {
			out = append(out, op)
		}
	}
	return out
}

// Every Admin-only operation needs an Admin-level key permission, or none
// can reach it (KeyNoGrant).
func TestKeyPermissionAdminOnlyOperationsNeedAnAdminLevelAction(t *testing.T) {
	ops := adminOnlyOperations()
	for _, op := range ops {
		if _, listed := actionOf(op); !listed {
			t.Errorf("%s is listed as Admin-only but is no operation (remove it)", op)
		}
	}
	for _, op := range adminOnlyBelowAdmin(ops, actionsByOp) {
		t.Errorf("%s is Admin-only but needs only %v: add the Admin-level action of its area (Workspaces Read & write's, "+
			"Audit logs', Git Read & write's), or core.KeyNoGrant", op, actionsByOp[op].key)
	}
	admin := adminLevelActions()
	for op := range adminOnlyOnRendersRow {
		if !slices.Contains(ops, op) {
			t.Errorf("adminOnlyOnRendersRow[%q] is not a listed Admin-only operation (remove it)", op)
		}
		if slices.ContainsFunc(actionsByOp[op].key, func(a core.KeyAction) bool { return admin[a] || a == core.KeyNoGrant }) {
			t.Errorf("adminOnlyOnRendersRow[%q] needs an Admin-level action already (remove it)", op)
		}
	}
	for _, want := range []core.KeyAction{
		core.KeyWorkspaceSettingsManage, core.KeyWorkspaceMembersManage, core.KeyAuditLogsView,
		core.KeyGitManage, core.KeyAgentsSecretsSet,
	} {
		if !admin[want] {
			t.Errorf("%s is not Admin-level; the catalog's levels that grant it changed", want)
		}
	}
	for _, below := range []core.KeyAction{core.KeyAgentsManage, core.KeyObjectsManage, core.KeyWorkspaceSettings} {
		if admin[below] {
			t.Errorf("%s reads as Admin-level; a Developer's key can hold it", below)
		}
	}
}

// The guard has teeth: the mappings w33/m974 replaced are each reported.
func TestKeyPermissionAdminGuardReportsADeveloperLevelEntry(t *testing.T) {
	actions := maps.Clone(actionsByOp)
	setKey(actions, "GQL Mutation.createAgentSkill", core.KeyAgentsManage)
	setKey(actions, "REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public", core.KeyObjectsManage)
	setKey(actions, "GQL Query.workspacePlanChangeEffects", core.KeyWorkspaceSettings)
	setKey(actions, "GQL Query.workspaceNonCompliantMembers", core.KeyWorkspaceSettings)
	got := adminOnlyBelowAdmin(adminOnlyOperations(), actions)
	want := []string{
		"GQL Mutation.createAgentSkill",
		"GQL Query.workspaceNonCompliantMembers",
		"GQL Query.workspacePlanChangeEffects",
		"REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("reported = %v, want %v", got, want)
	}
}

// Every verb the sweep sees check can_manage is mapped to its operations or
// named as checking it on a branch, and every verb named is one that does.
func TestAdminOnlyVerbsAreMapped(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "client-1", Method: "session", Human: true})
	manages := map[string]bool{}
	for verb, rels := range captureVerbRelations(t, ctx) {
		if slices.Contains(rels, core.RelCanManage) {
			manages[verb] = true
		}
	}
	for verb := range manages {
		_, mapped := adminOnlyVerbs[verb]
		_, branch := adminCheckedOnABranch[verb]
		if !mapped && !branch {
			t.Errorf("%s checks can_manage: list the operations that call it in adminOnlyVerbs, "+
				"or the branch it checks it on in adminCheckedOnABranch", verb)
		}
	}
	for _, named := range []map[string]bool{boolKeys(adminOnlyVerbs), boolKeys(adminCheckedOnABranch)} {
		for verb := range named {
			if !manages[verb] {
				t.Errorf("%s is listed but the sweep does not see it check can_manage (remove it)", verb)
			}
		}
	}
}

func boolKeys[V any](m map[string]V) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}
