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
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The credential-class gates a verb can take (ADR012 §7): the two class
// gates, and the gate that refuses an app a person connected over OAuth alone:
// a billing read, a billing figure or setting inside another answer, or push
// settings outside the default workspace.
const (
	mintGate   = "AuthorizeMintClass"
	exportGate = "AuthorizeExportClass"
	readGate   = "RefuseConnectedApp"
)

// classGate is one census entry: the gate a function takes and either the
// operations that always reach it (each must be core.OpClassMint, or a
// gatedRead; core.OpClassRead behind the read gate) or, for a gate on one
// branch of the verb, that branch. A branch gate leaves its operations their
// write class: the class is decided at dispatch, before the verb knows the
// branch (webhook repoint, w9/m481).
type classGate struct {
	gate   string
	ops    []string
	branch string
}

// classGateCensus is every function that takes a credential-class gate, by
// <package>.<Receiver>.<Method>, with the operations that reach it (w33/m975
// t009). It fails both ways: a gated operation that is not mint, a mint
// operation no gate pins, a function that took or dropped a gate without its
// entry changing. Adding a gate is a decision ADR012 §7's test makes; record
// the verb there and here in the same change.
var classGateCensus = map[string]classGate{
	// Durable credentials.
	"apikeys.Service.CreateAPIKey": {gate: mintGate, ops: []string{
		"REST POST /v1/api-keys", "GQL Mutation.createApiKey", "MCP create_api_key"}},
	"apikeys.Service.UpdateAPIKeyPermissions": {gate: mintGate, ops: []string{
		"REST PATCH /v1/api-keys/{id}", "GQL Mutation.updateApiKeyPermissions", "MCP update_api_key_permissions"}},
	// Every call but a key's revoke of itself, the CLI's logout with a key.
	"apikeys.Service.RevokeAPIKey": {gate: mintGate, ops: []string{
		"REST DELETE /v1/api-keys/{id}", "GQL Mutation.revokeApiKey", "MCP revoke_api_key"}},
	"apikeys.Service.authorizeUpdateAPIKeyPermissions": {gate: mintGate, ops: []string{
		"REST PATCH /v1/api-keys/{id}"}},
	"apikeys.Service.ProvisionOrganizationAuditLogToken": {gate: mintGate, ops: []string{
		"GQL Mutation.provisionOrganizationAuditLogToken"}},
	"apikeys.Service.RevokeOrganizationAPIToken": {gate: mintGate, ops: []string{
		"GQL Mutation.revokeOrganizationAPIToken"}},
	"sshkeys.Service.Create": {gate: mintGate, ops: []string{
		"REST POST /v1/ssh-keys", "GQL Mutation.createSSHKey", "MCP add_ssh_key"}},
	"sshkeys.Service.Delete": {gate: mintGate, ops: []string{
		"REST DELETE /v1/ssh-keys/{id}", "GQL Mutation.deleteSSHKey", "MCP delete_ssh_key"}},
	"api.objectStorageAdmin.CreateAccessKey": {gate: mintGate, ops: []string{
		"REST POST /v1/object-storage/{ownerId}/access-keys", "GQL Mutation.createObjectAccessKey"}},
	"api.objectStorageAdmin.RevokeAccessKey": {gate: mintGate, ops: []string{
		"REST DELETE /v1/object-storage/{ownerId}/access-keys/{id}", "GQL Mutation.revokeObjectAccessKey"}},
	"deploys.Service.GetDeployHook": {gate: mintGate, ops: []string{
		"REST GET /v1/services/{id}/deploy-hook", "GQL Query.deployHook", "MCP get_deploy_hook"}},
	"deploys.Service.RegenerateDeployHook": {gate: mintGate, ops: []string{
		"REST POST /v1/services/{id}/deploy-hook/regenerate", "GQL Mutation.regenerateDeployHook", "MCP regenerate_deploy_hook"}},
	"router.Service.Create": {gate: mintGate, ops: []string{"GQL Mutation.createRouterKey"}},
	"postgres.Service.CreateUser": {gate: exportGate, ops: []string{
		"REST POST /v1/postgres/{id}/users", "GQL Mutation.createDatabaseUser", "MCP create_postgres_user"}},
	"postgres.Service.CreateCredential": {gate: exportGate, ops: []string{
		"REST POST /v1/postgres/{id}/credentials", "GQL Mutation.createDatabaseCredential", "MCP create_postgres_credential"}},
	"postgres.Service.authorizeCredentialDelete": {gate: exportGate, ops: []string{
		"REST DELETE /v1/postgres/{id}/users/{user}", "REST DELETE /v1/postgres/{id}/credentials/{user}",
		"GQL Mutation.deleteDatabaseUser", "GQL Mutation.deleteDatabaseCredential",
		"MCP delete_postgres_user", "MCP delete_postgres_credential"}},
	"webhooks.Service.Create": {gate: exportGate, ops: []string{
		"REST POST /v1/webhooks", "GQL Mutation.createWebhookEndpoint", "MCP create_webhook_endpoint"}},
	"webhooks.Service.authorizeWebhookCreate": {gate: exportGate, ops: []string{
		"REST POST /v1/webhooks"}},

	// Membership.
	// One invite request, of one email or several (w10/m1105).
	"members.Service.inviteAddresses": {gate: mintGate, ops: []string{
		"REST POST /v1/workspaces/{workspaceId}/members", "GQL Mutation.inviteWorkspaceMember", "MCP invite_workspace_member",
		"GQL Mutation.inviteWorkspaceMembers", "MCP invite_workspace_members"}},
	"members.Service.ResendInvite": {gate: mintGate, ops: []string{
		"REST POST /v1/workspaces/{workspaceId}/invites/{inviteId}/resend", "GQL Mutation.resendWorkspaceInvite", "MCP resend_workspace_invite"}},
	"members.Service.PreviewInvite": {gate: mintGate, ops: []string{
		"REST POST /v1/invites/preview", "GQL Query.workspaceInvitePreview", "MCP preview_workspace_invite"}},
	// The caller's own invites, read and accepted (w10/m1104).
	"members.Service.receivedInvitesCaller": {gate: mintGate, ops: []string{
		"REST POST /v1/invites/accept", "GQL Mutation.acceptWorkspaceInvite", "MCP accept_workspace_invite",
		"GQL Mutation.acceptOrganizationInvite", "MCP accept_organization_invite",
		"REST GET /v1/viewer/invites", "GQL Query.viewerWorkspaceInvites", "MCP list_viewer_workspace_invites",
		"GQL Query.viewerOrganizationInvites", "MCP list_viewer_organization_invites"}},
	"members.Service.ChangeRole": {gate: exportGate, ops: []string{
		"REST PATCH /v1/workspaces/{workspaceId}/members/{userId}", "REST PATCH /v1/owners/{ownerId}/members/{userId}",
		"GQL Mutation.changeWorkspaceMemberRole", "MCP change_workspace_member_role"}},
	"members.Service.authorizeChangeRole": {gate: exportGate, ops: []string{
		"GQL Mutation.changeWorkspaceMemberRole", "MCP change_workspace_member_role"}},
	"members.Service.Remove": {gate: exportGate, ops: []string{
		"REST DELETE /v1/workspaces/{workspaceId}/members/{userId}", "REST DELETE /v1/owners/{ownerId}/members/{userId}",
		"GQL Mutation.removeWorkspaceMember", "MCP remove_workspace_member"}},
	"members.Service.authorizeRemove": {gate: exportGate, ops: []string{
		"GQL Mutation.removeWorkspaceMember", "MCP remove_workspace_member"}},
	// Render's own member routes resolve the user id before the verb.
	"workspaces.Service.memberSubject": {gate: exportGate, ops: []string{
		"REST PATCH /v1/owners/{ownerId}/members/{userId}", "REST DELETE /v1/owners/{ownerId}/members/{userId}"}},
	"members.Service.LeaveWorkspace": {gate: mintGate, ops: []string{
		"REST DELETE /v1/workspaces/{workspaceId}/members/me", "GQL Mutation.leaveWorkspace", "MCP leave_workspace"}},
	"members.Service.RevokeInvite": {gate: exportGate, ops: []string{
		"REST DELETE /v1/workspaces/{workspaceId}/invites/{inviteId}", "GQL Mutation.revokeWorkspaceInvite", "MCP revoke_workspace_invite"}},
	"members.Service.RevokeOrganizationInvite": {gate: mintGate, ops: []string{
		"GQL Mutation.revokeOrganizationInvite", "MCP revoke_organization_invite"}},
	"members.Service.inviteOrganizationAddresses": {gate: mintGate, ops: []string{
		"GQL Mutation.inviteOrganizationMember", "MCP invite_organization_member",
		"GQL Mutation.inviteOrganizationMembers", "MCP invite_organization_members"}},
	"members.Service.PreviewOrganizationInvite": {gate: mintGate, ops: []string{
		"GQL Query.organizationInvitePreview", "MCP preview_organization_invite"}},
	"members.Service.ChangeOrganizationRole": {gate: mintGate, ops: []string{
		"GQL Mutation.changeOrganizationMemberRole", "MCP change_organization_member_role"}},
	"members.Service.authorizeChangeOrganizationRole": {gate: mintGate, ops: []string{
		"GQL Mutation.changeOrganizationMemberRole", "MCP change_organization_member_role"}},
	"members.Service.RemoveFromOrganization": {gate: mintGate, ops: []string{
		"GQL Mutation.removeOrganizationMember", "MCP remove_organization_member"}},
	"members.Service.authorizeRemoveFromOrganization": {gate: mintGate, ops: []string{
		"GQL Mutation.removeOrganizationMember", "MCP remove_organization_member"}},
	"members.Service.JoinWorkspace": {gate: mintGate, ops: []string{
		"GQL Mutation.joinWorkspace", "MCP join_workspace"}},
	"members.Service.JoinWorkspaceAsAdmin": {gate: mintGate, ops: []string{
		"GQL Mutation.joinWorkspaceAsAdmin", "MCP join_workspace_as_admin"}},

	// Workspaces and organizations.
	"workspaces.Service.Create": {gate: mintGate, ops: []string{"GQL Mutation.createWorkspace"}},
	"workspaces.Service.WorkspaceCreationPolicy": {gate: mintGate, ops: []string{
		"GQL Query.workspaceCreationPolicy"}},
	"workspaces.Service.authorizeWorkspaceCreation": {gate: mintGate, ops: []string{
		"GQL Mutation.prepareWorkspaceCreation", "GQL Mutation.finalizeWorkspaceCreation",
		"GQL Mutation.cancelWorkspaceCreation", "GQL Query.workspaceCreationAttempt"}},
	"workspaces.Service.CreateOrganizationWorkspace": {gate: mintGate, ops: []string{
		"GQL Mutation.createOrganizationWorkspace", "MCP create_organization_workspace"}},
	"workspaces.Service.ChangePlan": {gate: exportGate, ops: []string{"GQL Mutation.changeWorkspacePlan"}},
	"workspaces.Service.Delete":     {gate: mintGate, ops: []string{"GQL Mutation.deleteWorkspace"}},
	"workspaces.Service.RenameOrganization": {gate: mintGate, ops: []string{
		"GQL Mutation.renameOrganization"}},
	"workspaces.Service.ownedOrganization": {gate: mintGate, ops: []string{
		"GQL Mutation.setOrganizationRequireTwoFactor", "GQL Mutation.updateIs2FARequiredForOrg",
		"GQL Mutation.setOrganizationRequireGoogleLogin", "GQL Mutation.updateOrgAllowedLoginMethods"}},
	"workspaces.Service.Rename":                {gate: exportGate, ops: []string{"GQL Mutation.renameWorkspace"}},
	"workspaces.Service.SetEmail":              {gate: exportGate, ops: []string{"GQL Mutation.setWorkspaceEmail"}},
	"workspaces.Service.SetRequireTwoFactor":   {gate: exportGate, ops: []string{"GQL Mutation.setWorkspaceRequireTwoFactor"}},
	"workspaces.Service.SetRequireGoogleLogin": {gate: exportGate, ops: []string{"GQL Mutation.setWorkspaceRequireGoogleLogin"}},
	"workspaces.Service.SetIPAllowList":        {gate: exportGate, ops: []string{"GQL Mutation.setWorkspaceIPAllowList"}},
	"workspaces.Service.SetBillingEmail": {gate: exportGate, ops: []string{
		"GQL Mutation.setWorkspaceBillingEmail", "MCP update_billing_email", "REST PUT /v1/workspaces/{workspaceId}/billing/email"}},
	// Checkout, the Portal, removing the card and billing info: how the
	// workspace pays, and who its invoices bill.
	"billing.Service.authorizeBillingChange": {gate: exportGate, ops: []string{
		"REST POST /v1/workspaces/{workspaceId}/billing/checkout-session", "GQL Mutation.createBillingCheckoutSession", "MCP create_billing_checkout_session",
		"REST POST /v1/workspaces/{workspaceId}/billing/portal-session", "GQL Mutation.createBillingPortalSession", "MCP create_billing_portal_session",
		"REST DELETE /v1/workspaces/{workspaceId}/billing/payment-method", "GQL Mutation.removeWorkspacePaymentMethod", "MCP remove_payment_method",
		"REST PUT /v1/workspaces/{workspaceId}/billing/info", "GQL Mutation.setWorkspaceBillingInfo", "MCP update_billing_info"}},
	"workspaces.Service.SetPipelineSpendLimit": {gate: exportGate, ops: []string{"GQL Mutation.setPipelineSpendLimit"}},
	// The billing reads: no app a person connected over OAuth reads them, as
	// no billing call is one's on Render; every other caller keeps them.
	"billing.Service.authorizeBillingRead": {gate: readGate, ops: []string{
		"REST GET /v1/workspaces/{workspaceId}/billing", "GQL Query.workspaceBillingReadiness", "MCP get_billing_readiness",
		"REST GET /v1/workspaces/{workspaceId}/billing/info", "GQL Query.workspaceBillingInfo", "MCP get_billing_info"}},
	"workspaces.Service.BillingEmail": {gate: readGate, ops: []string{
		"REST GET /v1/workspaces/{workspaceId}/billing/email", "GQL Query.workspaceBillingEmail", "MCP get_billing_email"}},
	"workspaces.Service.PipelineSettings": {gate: readGate, ops: []string{"GQL Query.pipelineSettings"}},
	"usage.Service.readSummary":           {gate: readGate, ops: []string{"REST GET /v1/usage", "GQL Query.usage", "MCP get_usage"}},
	// Render's keys import sandbox images; no app connected to it does.
	"sandbox.Service.ImportImage": {gate: exportGate, ops: []string{
		"REST POST /v1/sandbox-groups/{sandboxGroupId}/builds", "GQL Mutation.importSandboxImage", "MCP import_sandbox_image"}},
	// A shell is the dashboard's, SSH's or the CLI's on Render, and no app's
	// connected to it.
	"apps.Service.CreateShellSession": {gate: exportGate, ops: []string{
		"REST POST /v1/services/{id}/shell-ticket", "GQL Mutation.createShellSession"}},
	"jobs.Service.authorizeEphemeralShell": {gate: exportGate, ops: []string{
		"REST POST /v1/services/{id}/ephemeral-shell"}},
	"agentsessions.Service.CreateShellSession": {gate: exportGate, ops: []string{
		"REST POST /v1/agent-sessions/{id}/shell-ticket", "GQL Mutation.createAgentSessionShellSession"}},
	"sandbox.Service.CreateShellSession": {gate: exportGate, ops: []string{
		"GQL Mutation.createSandboxShellSession"}},
	"environments.Service.SetACL": {gate: exportGate, ops: []string{
		"REST PATCH /v1/environments/{id}/acl", "GQL Mutation.setEnvironmentACL"}},

	"workspaces.Service.SetWorkspacePrivacy": {gate: exportGate, ops: []string{
		"GQL Mutation.setWorkspacePrivacy", "MCP set_workspace_privacy"}},

	// Where a workspace's logs, metrics and notifications are sent.
	"logstreams.Service.authorizeOwnerWrite": {gate: exportGate, ops: []string{
		"REST PUT /v1/logs/streams/owner/{ownerId}", "GQL Mutation.updateLogStream"}},
	"logstreams.Service.deleteOwner": {gate: exportGate, ops: []string{
		"REST DELETE /v1/logs/streams/owner/{ownerId}", "GQL Mutation.deleteLogStreamSetting"}},
	"logstreams.Service.authorizeResourceWrite": {gate: exportGate, ops: []string{
		"REST PUT /v1/logs/streams/resource/{resourceId}", "REST DELETE /v1/logs/streams/resource/{resourceId}",
		"GQL Mutation.updateLogStream", "GQL Mutation.deleteLogStreamSetting"}},
	"metricsstream.Service.authorizePutCreate": {gate: exportGate, ops: []string{"GQL Mutation.createOtelIntegration"}},
	"metricsstream.Service.Put": {gate: exportGate, ops: []string{
		"REST PUT /v1/metrics-stream/{ownerId}", "GQL Mutation.createOtelIntegration", "GQL Mutation.updateOtelIntegration"}},
	"metricsstream.Service.Delete": {gate: exportGate, ops: []string{
		"REST DELETE /v1/metrics-stream/{ownerId}", "GQL Mutation.deleteOtelIntegration"}},
	"notifications.Service.RegisterDeviceSubscription": {gate: mintGate, ops: []string{
		"REST POST /v1/notification-device-subscriptions", "GQL Mutation.registerNotificationDeviceSubscription"}},
	"notifications.Service.RegisterWebPushSubscription": {gate: mintGate, ops: []string{
		"REST POST /v1/notification-webpush-subscriptions", "GQL Mutation.registerNotificationWebPushSubscription"}},

	// Gates on one branch of a write.
	"postgres.Service.authorizeDatadogAPIKey": {gate: exportGate, branch: "a create, update or recovery that sets a Datadog key"},
	"postgres.Service.recoveryEnvironment":    {gate: exportGate, branch: "a recovery into another environment, when either has access-control settings (w6/512)"},
	"postgres.Service.ActionCapabilities":     {gate: exportGate, branch: "the manage_credentials row, denied to a caller whose class the credential verbs refuse (w27/m1143)"},
	"apps.Service.ActionCapabilities":         {gate: exportGate, branch: "the shell row, denied to a caller whose class the shell verbs refuse"},
	"sandbox.Service.shellAccess":             {gate: exportGate, branch: "a sandbox group's accessShell, denied to a caller whose class the shell verb refuses"},
	"webhooks.Service.Update":                 {gate: exportGate, branch: "a new destination URL (w9/m481)"},
	"projects.Service.authorizeEnvironments":  {gate: exportGate, branch: "a project created with environments that set access-control settings (w31/276)"},
	"environments.Service.createWithACL":      {gate: exportGate, branch: "an environment created with access-control settings (w31/276)"},
	"environments.Service.authorizeGate": {gate: exportGate,
		branch: "a change to an environment's access-control settings, a move into or out of one that has them, its delete or the delete of a project holding it (w34-routine/234), a create in a protected one, or renaming a protected one (w31/276)"},
	"apps.Service.applyBlueprintGroupings": {gate: exportGate,
		branch: "a Blueprint that sets an environment's protection or network isolation"},
	"apps.Service.blueprintPlanLimitErrors": {gate: exportGate,
		branch: "validating a Blueprint that sets an environment's protection or network isolation"},
	"apps.Service.placementAdmin": {gate: exportGate,
		branch: "a Blueprint that creates in, or moves into or out of, a protected environment, or a change of the branch or path, or Auto Sync turned on, of one that manages a resource there"},
	"sandbox.Service.authorizeStoredSecretMove": {gate: exportGate,
		branch: "a sandbox credential's stored secret sent to another domain, by an update without the value (w33/m975 t004) or by a restore"},
	"api.objectStorageAdmin.SetBucketPublic": {gate: exportGate,
		branch: "publishing a bucket, which stays public after the caller's own access ends; unpublishing stays open"},
	"postgres.Service.authorizeInboundRules": {gate: exportGate, branch: "a Postgres's inbound IP rules or external access changed to let in more addresses"},
	"keyvalue.Service.authorizeInboundRules": {gate: exportGate, branch: "a Key Value's inbound IP rules or external access changed to let in more addresses"},
	"apps.Service.authorizeInboundRules":     {gate: exportGate, branch: "a service's own inbound IP rules changed to let in more addresses"},
	"sandbox.Service.authorizeEnv": {gate: exportGate,
		branch: "a sandbox created with SHELLOPTS, the options its image's shell starts with"},
	"agentsessions.Service.UpdateEnvironment": {gate: exportGate,
		branch: "setting a customer-supplied model key (w33/m975 t007)"},
	// The billing figures and the spend cap inside answers that are not
	// billing calls: no app a person connected over OAuth reads or sets them.
	"agentsessions.Service.authorizeSpendCapChange": {gate: readGate,
		branch: "an agent environment update that sets, clears or resets the agent-model spend cap"},
	"agentsessions.Service.spendFor": {gate: readGate,
		branch: "the agent environment's spend figures, caps and trust tier, null to a connected app"},
	"sandbox.Service.costFor": {gate: readGate, branch: "a sandbox's cost, null to a connected app"},
	"notifications.Service.pushInEveryWorkspace": {gate: readGate,
		branch: "push settings and browser subscriptions outside the person's default workspace, for the bex CLI and the mobile app (user decision 2026-12-28, w34-routine/239)"},
}

// gatedReads are the reads that take a gate: each previews an invite, or
// lists the caller's own (w10/m1104), on the same person-only boundary as
// accepting one (w34-routine/044), and asks only can_view, so bex.read is its
// class. A read that asks a write relation is mint instead (the
// workspace-creation reads, w34-routine/210).
var gatedReads = map[string]bool{
	"REST POST /v1/invites/preview":        true,
	"GQL Query.workspaceInvitePreview":     true,
	"MCP preview_workspace_invite":         true,
	"GQL Query.organizationInvitePreview":  true,
	"MCP preview_organization_invite":      true,
	"REST GET /v1/viewer/invites":          true,
	"GQL Query.viewerWorkspaceInvites":     true,
	"MCP list_viewer_workspace_invites":    true,
	"GQL Query.viewerOrganizationInvites":  true,
	"MCP list_viewer_organization_invites": true,
}

// classGateCensusOps is every operation a whole-verb gate pins.
func classGateCensusOps(census map[string]classGate) map[string]bool {
	out := map[string]bool{}
	for _, g := range census {
		for _, op := range g.ops {
			out[op] = true
		}
	}
	return out
}

// classGateSites names each function under root that refers to a class gate,
// with the gates it refers to. core's AuthorizeExportClass is the gate itself
// (it falls through to AuthorizeMintClass), not a verb.
func classGateSites(t *testing.T, root string) map[string][]string {
	t.Helper()
	got := declSites(t, root, mintGate, exportGate, readGate)
	delete(got, "core.Base."+exportGate)
	return got
}

// classGateSitesIn is declSitesIn for the class gates.
func classGateSitesIn(t *testing.T, path string, src []byte) map[string][]string {
	t.Helper()
	return declSitesIn(t, path, src, mintGate, exportGate, readGate)
}

// declSites names each declaration in the non-test Go files under root that
// refers to any of names (declSitesIn), with the names it refers to.
func declSites(t *testing.T, root string, names ...string) map[string][]string {
	t.Helper()
	got := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "testdata" || strings.HasPrefix(name, ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil || !slices.ContainsFunc(names, func(n string) bool { return bytes.Contains(src, []byte(n)) }) {
			return err
		}
		maps.Copy(got, declSitesIn(t, path, src, names...))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// declSitesIn names each declaration in one file that refers to any of names
// in any way (a call, or the method as a value) as
// <package>.<Receiver>.<Method>, <package>.<func> or <package>.<var names>,
// with the sorted names it refers to.
func declSitesIn(t *testing.T, path string, src []byte, names ...string) map[string][]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	gates := func(n ast.Node) []string {
		var out []string
		ast.Inspect(n, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && slices.Contains(names, id.Name) && !slices.Contains(out, id.Name) {
				out = append(out, id.Name)
			}
			return true
		})
		slices.Sort(out)
		return out
	}
	sites := map[string][]string{}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Body == nil {
				continue
			}
			found := gates(d.Body)
			if len(found) == 0 {
				continue
			}
			name := file.Name.Name + "."
			if d.Recv != nil && len(d.Recv.List) == 1 {
				typ := d.Recv.List[0].Type
				if star, ok := typ.(*ast.StarExpr); ok {
					typ = star.X
				}
				if id, ok := typ.(*ast.Ident); ok {
					name += id.Name + "."
				}
			}
			sites[name+d.Name.Name] = found
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				var found []string
				for _, v := range vs.Values {
					found = append(found, gates(v)...)
				}
				if len(found) == 0 {
					continue
				}
				slices.Sort(found)
				var idents []string
				for _, n := range vs.Names {
					idents = append(idents, n.Name)
				}
				sites[file.Name.Name+"."+strings.Join(idents, ",")] = slices.Compact(found)
			}
		}
	}
	return sites
}

// censusSiteProblems compares the gated functions found in the code with the
// census.
func censusSiteProblems(census map[string]classGate, sites map[string][]string) []string {
	var out []string
	for site, gates := range sites {
		entry, ok := census[site]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("%s takes %v but is not in classGateCensus: add it with the operations that reach it", site, gates))
		case !slices.Equal(gates, []string{entry.gate}):
			out = append(out, fmt.Sprintf("%s takes %v, census says %s", site, gates, entry.gate))
		}
	}
	for site := range census {
		if _, ok := sites[site]; !ok {
			out = append(out, fmt.Sprintf("classGateCensus lists %s, which takes no class gate any more", site))
		}
	}
	slices.Sort(out)
	return out
}

// censusClassProblems checks the census against the operation classes: a
// whole-verb class gate's operations are mint (or a gatedRead) and the read
// gate's are read, a branch gate names no operations, and every mint operation
// reaches a whole-verb gate.
func censusClassProblems(census map[string]classGate, actions map[string]apiAction) []string {
	var out []string
	for site, g := range census {
		if g.gate != mintGate && g.gate != exportGate && g.gate != readGate {
			out = append(out, fmt.Sprintf("%s: unknown gate %q", site, g.gate))
		}
		if (g.branch == "") == (len(g.ops) == 0) {
			out = append(out, fmt.Sprintf("%s: give either its operations or its branch", site))
		}
		for _, op := range g.ops {
			action, live := actions[op]
			want := core.OpClassMint
			if gatedReads[op] || g.gate == readGate {
				want = core.OpClassRead
			}
			switch {
			case !live:
				out = append(out, fmt.Sprintf("%s: %s is not a live operation", site, op))
			case action.class != want:
				out = append(out, fmt.Sprintf("%s reaches %s, so %s must be %s, not %s", op, site, op, want, action.class))
			}
		}
	}
	censused := classGateCensusOps(census)
	for op, action := range actions {
		if action.class == core.OpClassMint && !censused[op] {
			out = append(out, fmt.Sprintf("%s is mint but reaches no gate in classGateCensus: gate its verb or reclassify it", op))
		}
	}
	for op := range gatedReads {
		if !censused[op] {
			out = append(out, fmt.Sprintf("gatedReads lists %s, which no census entry reaches (remove it)", op))
		}
	}
	slices.Sort(out)
	return out
}

// keyPassOps are the operations an API key may call through their gate: an
// export gate, which an attributed key passes, or the read gate, which every
// key passes, reaches them and no mint gate does.
func keyPassOps(census map[string]classGate) map[string]bool {
	pass, mint := map[string]bool{}, map[string]bool{}
	for _, g := range census {
		for _, op := range g.ops {
			if g.gate == mintGate {
				mint[op] = true
			} else {
				pass[op] = true
			}
		}
	}
	for op := range mint {
		delete(pass, op)
	}
	return pass
}

// censusKeyProblems ties the census to what a key needs: a catalog action for an
// operation only the export gate or the read gate reaches, since a key passes
// them, and KeyNoGrant for one a mint gate reaches, since no key does. A key
// told to ask for a permission would still be refused there (w34-routine/043).
func censusKeyProblems(census map[string]classGate, actions map[string]apiAction) []string {
	var out []string
	keyPasses := keyPassOps(census)
	for op := range classGateCensusOps(census) {
		noGrant := slices.Equal(actions[op].key, []core.KeyAction{core.KeyNoGrant})
		switch {
		case keyPasses[op] && noGrant:
			out = append(out, fmt.Sprintf("%s takes only a gate a key passes, but no permission covers it", op))
		case !keyPasses[op] && !noGrant:
			out = append(out, fmt.Sprintf("%s takes the mint gate, so no key passes it, but it needs %v", op, actions[op].key))
		}
	}
	slices.Sort(out)
	return out
}

func TestClassGateCensusMatchesTheCode(t *testing.T) {
	sites := classGateSites(t, "..")
	if len(sites) < 30 {
		t.Fatalf("found %d gated functions; the walk looks broken", len(sites))
	}
	for _, p := range censusSiteProblems(classGateCensus, sites) {
		t.Error(p)
	}
}

func TestClassGateCensusPinsEachOperationsClass(t *testing.T) {
	for _, p := range censusClassProblems(classGateCensus, actionsByOp) {
		t.Error(p)
	}
}

func TestClassGateCensusAgreesWithKeyPermissions(t *testing.T) {
	for _, p := range censusKeyProblems(classGateCensus, actionsByOp) {
		t.Error(p)
	}
}

// A mint-class tool changes or issues something: an MCP host that
// auto-approves readOnlyHint tools must still ask the person
// (w34-routine/136).
func TestMintClassMCPToolsAreNotReadOnly(t *testing.T) {
	cs := mcpSession(t, matrixServer(t))
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	readOnly := map[string]bool{}
	for _, tool := range tools.Tools {
		readOnly["MCP "+tool.Name] = tool.Annotations != nil && tool.Annotations.ReadOnlyHint
	}
	for _, p := range readOnlyMintTools(actionsByOp, readOnly) {
		t.Error(p)
	}
}

func readOnlyMintTools(actions map[string]apiAction, readOnly map[string]bool) []string {
	var out []string
	for op, ro := range readOnly {
		if ro && actions[op].class == core.OpClassMint {
			out = append(out, fmt.Sprintf("%s is mint but advertises readOnlyHint", op))
		}
	}
	slices.Sort(out)
	return out
}

// The census has teeth: each way a gate and its class can drift apart is
// reported, on a copy of the real tables (t009's "show each check failing").
func TestClassGateCensusReportsEachDrift(t *testing.T) {
	sites := map[string][]string{}
	for site, g := range classGateCensus {
		sites[site] = []string{g.gate}
	}
	if p := censusSiteProblems(classGateCensus, sites); len(p) != 0 {
		t.Fatalf("baseline reports %v", p)
	}

	// A gate removed from a verb (t002's workspace delete), or from a billing
	// read.
	for _, site := range []string{"workspaces.Service.Delete", "usage.Service.readSummary"} {
		removed := maps.Clone(sites)
		delete(removed, site)
		if p := censusSiteProblems(classGateCensus, removed); len(p) != 1 || !strings.Contains(p[0], site) {
			t.Errorf("a gate removed from %s reports %v", site, p)
		}
	}
	// A gate added without its entry, or swapped for the other one.
	added := maps.Clone(sites)
	added["workspaces.Service.PlanChangeBlockers"] = []string{mintGate}
	added["workspaces.Service.SetBillingEmail"] = []string{mintGate}
	added["workspaces.Service.BillingEmail"] = []string{exportGate}
	if p := censusSiteProblems(classGateCensus, added); len(p) != 3 {
		t.Errorf("an unlisted and two swapped gates report %v", p)
	}

	// A gated operation reclassified as a plain write (t003's org 2FA).
	actions := maps.Clone(actionsByOp)
	setClass(actions, "GQL Mutation.setOrganizationRequireTwoFactor", core.OpClassWrite)
	if p := censusClassProblems(classGateCensus, actions); len(p) != 1 || !strings.Contains(p[0], "setOrganizationRequireTwoFactor") {
		t.Errorf("a downgraded gated operation reports %v", p)
	}
	// A mint operation whose verb takes no gate (t008's router key, before).
	census := maps.Clone(classGateCensus)
	delete(census, "router.Service.Create")
	if p := censusClassProblems(census, actionsByOp); len(p) != 1 || !strings.Contains(p[0], "createRouterKey") {
		t.Errorf("an ungated mint operation reports %v", p)
	}
	// A gated read promoted, a billing read made mint, or a branch entry that
	// names operations.
	actions = maps.Clone(actionsByOp)
	setClass(actions, "MCP preview_workspace_invite", core.OpClassMint)
	setClass(actions, "MCP get_usage", core.OpClassMint)
	census = maps.Clone(classGateCensus)
	census["sandbox.Service.UpdateGroupCredential"] = classGate{gate: exportGate, branch: "x", ops: []string{"MCP update_sandbox_group_credential"}}
	if p := censusClassProblems(census, actions); len(p) != 4 {
		t.Errorf("a promoted gated read, a mint billing read and a branch with operations report %v", p)
	}

	// An export-gated or a read-gated operation whose key needs nothing, or a
	// mint-gated one a key could pass.
	actions = maps.Clone(actionsByOp)
	setKey(actions, "GQL Mutation.setWorkspaceRequireTwoFactor", core.KeyNoGrant)
	setKey(actions, "MCP get_billing_info", core.KeyNoGrant)
	setKey(actions, "GQL Mutation.deleteWorkspace", core.KeyWorkspaceSettingsManage)
	if p := censusKeyProblems(classGateCensus, actions); len(p) != 3 {
		t.Errorf("an export-gated and a read-gated operation no key can use and a grantable mint operation report %v", p)
	}

	// A mint tool that says it is read-only (w34-routine/136's get_deploy_hook).
	if p := readOnlyMintTools(actionsByOp, map[string]bool{"MCP get_deploy_hook": true, "MCP list_services": true}); len(p) != 1 {
		t.Errorf("a read-only mint tool reports %v", p)
	}
}

// The detector names every reference by its enclosing declaration and the
// gates it takes, and skips declarations that take none.
func TestClassGateSitesNamesTheEnclosingDeclaration(t *testing.T) {
	src := `package workspaces
func (s *Service) Delete(ctx context.Context) error { return s.AuthorizeMintClass(ctx) }
func (s Service) Both(ctx context.Context) { _ = s.AuthorizeExportClass(ctx); go func() { s.AuthorizeMintClass(ctx) }() }
func helper(b *core.Base, ctx context.Context) error { return b.AuthorizeExportClass(ctx) }
func (s *Service) Read(ctx context.Context) error { return s.RefuseConnectedApp(ctx) }
func (s *Service) Clean(ctx context.Context) error { return s.Authorize(ctx, "x") }
var gate = func(s *Service) func(context.Context) error { return s.AuthorizeMintClass }
`
	got := classGateSitesIn(t, "x.go", []byte(src))
	want := map[string][]string{
		"workspaces.Service.Delete": {mintGate},
		"workspaces.Service.Both":   {exportGate, mintGate},
		"workspaces.helper":         {exportGate},
		"workspaces.Service.Read":   {readGate},
		"workspaces.gate":           {mintGate},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("sites = %v, want %v", got, want)
	}
}
