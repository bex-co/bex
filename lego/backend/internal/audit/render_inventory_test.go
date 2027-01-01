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

package audit

import (
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// renderWorkspaceEvent is one workspace event of Render's audit log and what
// bex records for it: the verbs that report it, or why none does (a non-goal,
// or the milestone that owns it).
type renderWorkspaceEvent struct {
	verbs   []string
	notYet  string
	nonGoal string
}

// renderWorkspaceEvents is every workspace event render.com/docs/audit-logs
// lists (read 2026-11-16), the inventory docs/render-artifacts/audit-logs-api.md
// tabulates (w9/m449). Organization events are renderOrganizationEvents'.
var renderWorkspaceEvents = map[string]renderWorkspaceEvent{
	// Member management.
	"InviteToTeamEvent":                  {verbs: []string{core.AuditVerbMemberInvited}},
	"RemoveUserFromTeamEvent":            {verbs: []string{core.AuditVerbMemberRemoved, core.AuditVerbMemberLeft}},
	"AcceptTeamInviteEvent":              {verbs: []string{core.AuditVerbInviteAccepted}},
	"ChangeTeamMemberRoleEvent":          {verbs: []string{core.AuditVerbMemberRoleChanged}},
	"ChangeTeamAllowedLoginMethodsEvent": {verbs: []string{core.AuditVerbSetRequireGoogleLogin}},
	"ChangeTeam2FAEnforcementEvent":      {verbs: []string{core.AuditVerbSetRequireTwoFactor}},
	"LoginEvent":                         {verbs: []string{core.AuditVerbLogin}},
	"LogoutEvent":                        {verbs: []string{core.AuditVerbLogout}},
	"ChangeWorkspaceDeployHandlingEvent": {verbs: []string{core.AuditVerbSetOverlappingDeployPolicy}},
	// Apps and services.
	"CreateServerEvent":              {verbs: []string{"apps.Create"}},
	"SuspendServiceEvent":            {verbs: []string{"apps.Suspend"}},
	"ResumeServiceEvent":             {verbs: []string{"apps.Resume"}},
	"MaintenanceModeEnabledEvent":    {verbs: []string{core.AuditVerbMaintenanceModeEnabled}},
	"MaintenanceModeURIUpdatedEvent": {verbs: []string{core.AuditVerbMaintenanceModeURIUpdated}},
	"UpdateServiceNameEvent":         {verbs: []string{"apps.SetDisplayName"}},
	"DeleteServerEvent":              {verbs: []string{"apps.Delete"}},
	// A shell session's own rows, and a refused shell's denial (w9/m451).
	"StartShellEvent":              {verbs: []string{core.AuditVerbStartShell, "apps.ResolveSSHSession", "apps.CreateShellSession"}},
	"EndShellEvent":                {verbs: []string{core.AuditVerbEndShell}},
	"ApplyBlueprintEvent":          {verbs: []string{"apps.ApproveBlueprint", "apps.SyncBlueprint"}},
	"CreateCronJobEvent":           {verbs: []string{core.AuditVerbCreateCronJob}},
	"DeleteCronJobEvent":           {verbs: []string{core.AuditVerbDeleteCronJob}},
	"UpdateAutoDeployEvent":        {verbs: []string{core.AuditVerbSetAutoDeploy}},
	"UpdateAutoDeployTriggerEvent": {verbs: []string{core.AuditVerbSetAutoDeployTrigger, core.AuditVerbSetBuildFilter}},
	"CreateCustomDomainEvent":      {verbs: []string{core.AuditVerbAddDomain}},
	"DeleteCustomDomainEvent":      {verbs: []string{core.AuditVerbDeleteDomain}},
	// Datastores and disks.
	"UpdateIPAllowListEvent": {verbs: []string{
		"apps.SetIPAllowList", "postgres.SetIPAllowList", "keyvalue.SetIPAllowList",
		core.AuditVerbSetWorkspaceIPAllowList, core.AuditVerbSetEnvironmentIPAllowList,
	}},
	"CreatePostgresEvent":         {verbs: []string{"postgres.CreatePostgres"}},
	"DeletePostgresEvent":         {verbs: []string{"postgres.DeletePostgres"}},
	"SuspendPostgresEvent":        {verbs: []string{"postgres.Suspend"}},
	"ResumePostgresEvent":         {verbs: []string{"postgres.Resume"}},
	"DownloadDatabaseBackupEvent": {verbs: []string{core.AuditVerbDownloadDatabaseBackup}},
	"ViewConnectionInfoEvent":     {verbs: []string{core.AuditVerbViewConnectionInfo}},
	"CreateRedisEvent":            {verbs: []string{"keyvalue.CreateKeyValue"}},
	"DeleteRedisEvent":            {verbs: []string{"keyvalue.DeleteKeyValue"}},
	"CreateServerDiskEvent":       {verbs: []string{core.AuditVerbAddDisk}},
	"DeleteServerDiskEvent":       {verbs: []string{core.AuditVerbDeleteDisk}},
	"RestoreDiskSnapshotEvent":    {verbs: []string{core.AuditVerbRestoreDiskSnapshot}},
	// Environment variables. secrets.DeleteEnvVar is a single delete's row
	// recorded before w9/m449, and a refused one's. An environment group's
	// variable and secret-file writes record the same three (w9-routine/100).
	"UpdateEnvVarsEvent":    {verbs: []string{core.AuditVerbUpdateEnvVars}},
	"CreateEnvVarsEvent":    {verbs: []string{core.AuditVerbCreateEnvVars}},
	"DeleteEnvVarsEvent":    {verbs: []string{core.AuditVerbDeleteEnvVars, core.AuditVerbDeleteEnvVar}},
	"ViewEnvVarValuesEvent": {verbs: []string{core.AuditVerbViewEnvVarValues}},
	"DeleteEnvGroupEvent":   {verbs: []string{"envgroups.DeleteEnvGroup"}},
	// Webhooks.
	"CreateWebhookEvent": {verbs: []string{"webhooks.Create"}},
	"UpdateWebhookEvent": {verbs: []string{"webhooks.Update"}},
	"DeleteWebhookEvent": {verbs: []string{"webhooks.Delete"}},
	// Metrics streams (w6/m1003; recorded since w6/309).
	"CreateOtelIntegrationEvent": {verbs: []string{core.AuditVerbCreateMetricsStream}},
	"DeleteOtelIntegrationEvent": {verbs: []string{"metricsstream.Delete"}},
	"UpdateOtelIntegrationEvent": {verbs: []string{core.AuditVerbUpdateMetricsStream}},
	// Projects and environments.
	"CreateProjectEvent":     {verbs: []string{legacyVerbCreateProject, "projects.CreateWithEnvironments"}},
	"DeleteProjectEvent":     {verbs: []string{"projects.Delete", "projects.DeleteIfEmpty"}},
	"CreateEnvironmentEvent": {verbs: []string{"environments.Create", "environments.CreateWithACL"}},
	"DeleteEnvironmentEvent": {verbs: []string{"environments.Delete", "environments.DeleteIfEmpty"}},
	"MoveEnvironmentResourceEvent": {verbs: []string{
		core.AuditVerbProjectServiceMoved, core.AuditVerbEnvironmentServiceMoved,
	}},
	"ChangeEnvironmentProtectionEvent": {verbs: []string{core.AuditVerbSetEnvironmentProtection}},
	"UpdateEnvironmentIsolatedEvent":   {verbs: []string{core.AuditVerbSetEnvironmentIsolation}},
	// Sandbox group credentials (w22/m903): Render's names since render-sdk
	// v1.14.0 and its OpenAPI of 2026-12-09, not yet on the docs page.
	"CreateSandboxCredentialEvent":  {verbs: []string{"sandbox.CreateGroupCredential"}},
	"UpdateSandboxCredentialEvent":  {verbs: []string{"sandbox.UpdateGroupCredential"}},
	"DeleteSandboxCredentialEvent":  {verbs: []string{"sandbox.DeleteGroupCredential"}},
	"RestoreSandboxCredentialEvent": {verbs: []string{"sandbox.RestoreGroupCredential"}},
	// Compliance documents.
	"DocumentDownloadEvent":  {verbs: []string{core.AuditVerbDownloadDocument}},
	"SignNDAEvent":           {notYet: "the user's answer about a security policy under a non-disclosure agreement (w4/m1211)"},
	"CreatePrivateLinkEvent": {nonGoal: "AWS private links (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	"DeletePrivateLinkEvent": {nonGoal: "AWS private links (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	// Added to Render's enum on 2026-12-14 (round 14, w2/m1156), given a verb
	// or a non-goal by w2/138.
	"CreateSandboxEvent":           {verbs: []string{"sandbox.Create"}},
	"CreateEphemeralShellEvent":    {verbs: []string{core.AuditVerbCreateEphemeralShell}},
	"CreateDedicatedStaticIPEvent": {nonGoal: "dedicated outbound IPs (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	"UpdateDedicatedStaticIPEvent": {nonGoal: "dedicated outbound IPs (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	"DeleteDedicatedStaticIPEvent": {nonGoal: "dedicated outbound IPs (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	// Render releases a domain from another workspace once that workspace's
	// claim to it verifies, a flow behind its custom_domain_txt_verification
	// flag. bex answers an add of such a domain as Render does with the flag
	// off (409 CUSTOM_DOMAIN_IN_USE), so it releases nothing;
	// docs/render-artifacts/dashboard-operations.md reopens the claim when the
	// flag leaves Render's bundle.
	"ReleaseClaimedCustomDomainsEvent": {nonGoal: "Render's flagged custom-domain claim (custom_domain_txt_verification, " +
		"docs/render-artifacts/dashboard-operations.md): bex refuses a domain another workspace holds, so none is released"},
}

// keepsBexName is every action that sits next to one of Render's events but
// records none on Render, so it keeps bex's verb: REST's default list, like
// Render's, shows no row for it, and includeBexEvents=true and GraphQL show
// bex's. Each carries its evidence.
var keepsBexName = map[string]string{
	core.AuditVerbSetSourceAndRegistryCredential: "a branch, repository or image change: PATCH /v1/services/{id} on Render " +
		"(captured 2026-12-24, w9-routine/100, docs/render-artifacts/audit-logs-api.md) wrote no row for a branch change " +
		"with auto-deploy off or on, nor for a switch from an image to a repository, while a rename in the same run " +
		"wrote UpdateServiceNameEvent. Leaving a build source records core.AuditVerbLinkBuildSource instead",
}

// TestActionsRenderDoesNotRecordKeepBexsName fails when one of them gains a
// Render event, which needs a newer capture than the reason above names.
func TestActionsRenderDoesNotRecordKeepBexsName(t *testing.T) {
	for verb, reason := range keepsBexName {
		if event, mapped := renderEvents[verb]; mapped {
			t.Errorf("%s reads as %s, but Render records none for it: %s", verb, event, reason)
		}
		if slices.Contains(renderEventVerbs, verb) {
			t.Errorf("REST's default list asks for %s: %s", verb, reason)
		}
	}
}

// TestRenderWorkspaceEventsAreRecorded holds the workspace audit log to
// Render's list (w9/m449). Each listed event is either recorded, under every
// verb the inventory names for it, or carries a written reason it is not; and
// a verb mapped onto one of these events is listed, so the inventory is the
// whole truth both ways. Removing any one mapping fails it.
func TestRenderWorkspaceEventsAreRecorded(t *testing.T) {
	for event, want := range renderWorkspaceEvents {
		reasons := 0
		for _, r := range []string{want.notYet, want.nonGoal} {
			if r != "" {
				reasons++
			}
		}
		switch {
		case len(want.verbs) == 0 && reasons == 0:
			t.Errorf("%s: no verb records it and no non-goal or owning milestone says why", event)
		case len(want.verbs) > 0 && reasons > 0:
			t.Errorf("%s: lists verbs and a reason it is not recorded", event)
		case reasons > 1:
			t.Errorf("%s: both a non-goal and an owning milestone", event)
		}
		for _, verb := range want.verbs {
			if got := renderEvents[verb]; got != event {
				t.Errorf("%s: verb %s reports %q, want %s", event, verb, renderEvent(verb), event)
			}
		}
	}
	for verb, event := range renderEvents {
		want, listed := renderWorkspaceEvents[event]
		if listed && !slices.Contains(want.verbs, verb) {
			t.Errorf("renderEvents maps %s onto %s, which renderWorkspaceEvents does not list for it", verb, event)
		}
	}
}

// renderOrganizationEvents is every organization event render.com/docs/
// audit-logs lists (read 2026-11-17), the org log's inventory
// (docs/render-artifacts/audit-logs-api.md, w7/m464, ADR115 D7).
var renderOrganizationEvents = map[string]renderWorkspaceEvent{
	"UpdateOrgPaymentMethodEvent": {verbs: []string{core.AuditVerbOrgUpdatePaymentMethod}},
	// Member management.
	"InviteToOrgEvent":                  {verbs: []string{core.AuditVerbOrgInvited}},
	"AcceptOrgInviteEvent":              {verbs: []string{core.AuditVerbOrgInviteAccepted}},
	"AddOrgMemberEvent":                 {verbs: []string{core.AuditVerbOrgMemberAdded}},
	"RemoveOrgMemberEvent":              {verbs: []string{core.AuditVerbOrgMemberRemoved}},
	"JoinTeamEvent":                     {verbs: []string{core.AuditVerbJoinWorkspace, core.AuditVerbJoinWorkspaceAsAdmin}},
	"ChangeOrgRoleEvent":                {verbs: []string{core.AuditVerbOrgRoleChanged}},
	"ChangeOrgAllowedLoginMethodsEvent": {verbs: []string{core.AuditVerbOrgSetAllowedLoginMethods, core.AuditVerbOrgSetRequireGoogleLogin}},
	"ChangeOrg2FAEnforcementEvent":      {verbs: []string{core.AuditVerbOrgSetRequireTwoFactor}},
	// Workspace management. workspaces.Create also reports CreateWorkspaceEvent
	// in a standalone workspace's own log (w4/679), as workspaces.Delete does
	// DeleteWorkspaceEvent.
	"CreateWorkspaceEvent":        {verbs: []string{core.AuditVerbOrgWorkspaceCreated, "workspaces.Create"}},
	"DeleteWorkspaceEvent":        {verbs: []string{core.AuditVerbOrgWorkspaceDeleted}},
	"ChangeWorkspacePrivacyEvent": {verbs: []string{core.AuditVerbWorkspacePrivacyChanged}},
	// IdP management.
	"CreateOrgDomainEvent":           {nonGoal: "SSO/SAML (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	"VerifyOrgDomainEvent":           {nonGoal: "SSO/SAML (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	"DeleteOrgDomainEvent":           {nonGoal: "SSO/SAML (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	"CreateSSOConnectionEvent":       {nonGoal: "SSO/SAML (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	"UpdateSSOConnectionEvent":       {nonGoal: "SSO/SAML (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	"DeleteSSOConnectionEvent":       {nonGoal: "SSO/SAML (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	"ProvisionOrganizationSCIMToken": {nonGoal: "SCIM (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	"RevokeOrganizationSCIMToken":    {nonGoal: "SCIM (.pm/DO_NOT_DO.md, Enterprise surfaces)"},
	// Added to Render's enum on 2026-12-14 (round 14, w2/m1156), given verbs
	// by w2/138: the org's start and end by plan change, and its audit-log
	// keys (ADR115 D11).
	"CreateOrganizationEvent":       {verbs: []string{core.AuditVerbOrgCreated}},
	"DeleteOrganizationEvent":       {verbs: []string{core.AuditVerbOrgDeleted}},
	"ProvisionOrganizationAPIToken": {verbs: []string{"apikeys.ProvisionOrganizationAuditLogToken"}},
	"RevokeOrganizationAPIToken":    {verbs: []string{"apikeys.RevokeOrganizationAPIToken"}},
}

// TestRenderOrganizationEventsAreRecorded holds the org log to Render's list
// (w7/m464): each event is recorded under every verb the inventory names, or
// carries why it is not; a verb mapped onto an org event is listed for it.
// TestRenderEventNamesAreInThePinnedEnum keeps every name in the pinned enum.
func TestRenderOrganizationEventsAreRecorded(t *testing.T) {
	for event, want := range renderOrganizationEvents {
		if (len(want.verbs) == 0) == (want.notYet == "" && want.nonGoal == "") {
			t.Errorf("%s: list its verbs or why none records it, not both or neither", event)
		}
		for _, verb := range want.verbs {
			if got := renderEvent(verb); got != event {
				t.Errorf("%s: verb %s reports %q", event, verb, got)
			}
		}
	}
	for verb, event := range renderEvents {
		if want, listed := renderOrganizationEvents[event]; listed && !slices.Contains(want.verbs, verb) {
			t.Errorf("renderEvents maps %s onto the org event %s, which renderOrganizationEvents does not list for it", verb, event)
		}
	}
	if got := renderEvent(core.AuditVerbOrgRenamed); got != "ChangeOrgNameEvent" {
		t.Errorf("an org rename reports %q", got)
	}
}
