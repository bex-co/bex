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

// Package audit is the audit-log feature (w4/m10): a read verb over the
// audit_events control-plane table (internal/store) plus the retention sweep
// that bounds both ordinary events and SSH-session audit metadata. The WRITE side is core.Base.Audit
// (core.AuditSink, satisfied directly by *store.PGStore) wired in the
// composition root — this Service never writes an event, it only reads and
// prunes what core.Base.Authorize/AuthorizeOn already recorded. Requires the
// control-plane store (BEX_CP_DB_URI): with it unwired, List reports
// core.ErrAuditUnavailable (503) — omitted, not faked, the deploy-history
// precedent.
package audit

import (
	"cmp"
	"context"
	"log"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// AuditStore is the Service's seam to the control-plane store — the read and
// retention slice; the write side is core.AuditSink (*store.PGStore
// satisfies both, but this Service only ever calls these).
type AuditStore interface {
	ListAuditEvents(ctx context.Context, workspaceID string, filter store.AuditFilter) ([]store.AuditRow, error)
	PurgeAuditEvents(ctx context.Context, before time.Time) (int64, error)
	PurgeUnlistedAuditEvents(ctx context.Context, before time.Time) (int64, error)
	ClearAuditSources(ctx context.Context, before time.Time) (int64, error)
	OldestAuditEvent(ctx context.Context) (time.Time, error)
	PurgeSSHSessions(ctx context.Context, before time.Time) (int64, error)
	PurgeCLITelemetryEvents(ctx context.Context, before time.Time) (int64, error)
	PurgeProductAnalytics(ctx context.Context, before time.Time) (int64, error)
	// PruneProjectionTombstones is not audit data: it rides this daily sweep
	// on its own fixed window, store.ProjectionTombstoneRetention (w10/m778).
	PruneProjectionTombstones(ctx context.Context, before time.Time) (int64, error)
}

// Service is the audit-log feature. Base carries the authz gate every verb
// calls first. List's AuthorizeOn(RelCanManage, ...) records its denials only:
// reading the trail changes nothing, and recording it wrote one row per page
// (core.readVerbs, w4/m321).
type Service struct {
	*core.Base
	Store AuditStore
	// UserIDs resolves a human actor's subject to its user id, which the
	// Render REST adapter answers as usr- (w5/m277). Nil leaves the subject.
	UserIDs core.UserIDLookup
	// Emails resolves a human actor's subject to the email of the identity it
	// names today (Render's actor.email, w9/m450). The row stores only the
	// subject; a deleted user's identity is gone, so its rows answer the usr-
	// id alone. Nil resolves no email.
	Emails EmailLookup
	// RetentionDays is how long the sweep keeps SSH session metadata, CLI
	// telemetry, product analytics, an event no log lists, and an event's client
	// address and user agent (BEX_AUDIT_RETENTION_DAYS). <1 means
	// DefaultRetentionDays.
	RetentionDays int
	// EventRetentionDays is how long it keeps the event itself
	// (BEX_AUDIT_EVENT_RETENTION_DAYS). <1 means RetentionDays where that is
	// set, so an operator who chose one keeps it for the events too, and
	// DefaultEventRetentionDays otherwise.
	EventRetentionDays int

	// logBegins is when the log began at this process's last successful sweep of
	// the events: no row older than it is stored. Nil until one succeeds.
	logBegins atomic.Pointer[time.Time]
}

// EmailLookup resolves identity subjects to their current emails in one
// batched read (workspaces.KratosIdentities). A subject with no identity is
// absent.
type EmailLookup interface {
	LookupEmails(ctx context.Context, subjects []string) (map[string]string, error)
}

// Event is the neutral projection of a store.AuditRow the adapters render in
// Render's audit-log shape.
type Event struct {
	ID                string
	Caller            string
	CallerMethod      string
	Verb              string
	Resource          string
	Target            string // the resource acted ON ("service:my-api"); Render's metadata carries it
	TargetName        string // the target's display name (migration 0038); "" on pre-0038 rows. A person's is their email, or their usr- id once they deleted their account
	Outcome           string
	At                time.Time
	MaintenanceModeTo *bool
	// RoleFrom/RoleTo are the team-membership verbs' typed role detail
	// (w1/m33, migration 0040) — nil for every other verb.
	// RevokedKeyCount is how many API keys a membership removal revoked
	// (w2/m163); nil for every other verb.
	RevokedKeyCount *int32
	RoleFrom        *string
	RoleTo          *string
	// Relation is the RelCan… the decision was made against. Empty on typed
	// system events and pre-0088 rows.
	Relation string
	// OAuthClientID / OAuthAudience / OAuthScopes are verified human-OAuth
	// grant facts. Empty on session, machine, system, and pre-0088 rows.
	OAuthClientID string
	OAuthAudience string
	OAuthScopes   []string
	// OAuthGrantScopes are the scopes of the grant a GrantOAuthAccessEvent
	// records (w4/m454); nil for every other verb.
	OAuthGrantScopes []string
	// A rename's label on each side, a custom-domain verb's hostname and the
	// env group a link changed (w5/183); empty for every other verb.
	DisplayNameFrom string
	DisplayNameTo   string
	Domain          string
	EnvGroupID      string
	EnvGroupName    string
	// RepoFrom/RepoTo are the repository URL a signed push moved a service or
	// Blueprint from and to, following GitHub's rename or transfer (w10/m490);
	// empty for every other row.
	RepoFrom string
	RepoTo   string

	OverlappingDeployPolicy string

	// TwoFactorRequiredTo is the value a workspace admin set the two-factor
	// requirement TO (w22/m402, migration 0261); nil for every other verb.
	TwoFactorRequiredTo *bool
	// GoogleLoginRequiredTo is the value a workspace admin set the
	// Google-login requirement TO (w7/m465, migration 0294); nil for every
	// other verb.
	GoogleLoginRequiredTo *bool
	// LoginMethodsFrom and LoginMethodsTo are the allowed login methods an
	// Org Owner changed the org's from and to (w1/m792, migration 0373):
	// Render's names joined by commas, "" for any method. Nil for every other
	// verb.
	LoginMethodsFrom *string
	LoginMethodsTo   *string
	// SourceIP and UserAgent are where the actor acted from (w9/m450,
	// migration 0283); empty when no request of the actor caused the row.
	SourceIP  string
	UserAgent string
	// InstanceID is the service instance a shell session ran on (w9/m451,
	// migration 0289); empty on every other row.
	InstanceID string
	// EnvVarKeys are the variable names an env var row created, changed or
	// deleted (w9/m449); nil on every other row.
	EnvVarKeys []string
	// SecretFileNames are the secret files an environment group's env var row
	// names beside them (w9-routine/100); nil on every other row.
	SecretFileNames []string
	// ActorID and ActorEmail are Render's actor.id and actor.email, resolved
	// at read time (resolveActors): a person's usr- id and current email.
	// Empty for every other actor, whose id is its stored subject (Caller).
	ActorID    string
	ActorEmail string
}

func view(r store.AuditRow) Event {
	return Event{
		ID:                r.ID,
		Caller:            r.Caller,
		CallerMethod:      r.CallerMethod,
		Verb:              r.Verb,
		Resource:          r.Resource,
		Target:            r.Target,
		TargetName:        cmp.Or(store.DeletedUserID(r.TargetName), r.TargetName),
		Outcome:           r.Outcome,
		At:                r.At,
		MaintenanceModeTo: r.MaintenanceModeTo,
		RevokedKeyCount:   r.RevokedKeyCount,
		RoleFrom:          r.RoleFrom,
		RoleTo:            r.RoleTo,
		Relation:          r.Relation,
		OAuthClientID:     r.OAuthClientID,
		OAuthAudience:     r.OAuthAudience,
		OAuthScopes:       r.OAuthScopes,
		OAuthGrantScopes:  r.OAuthGrantScopes,
		DisplayNameFrom:   r.DisplayNameFrom,
		DisplayNameTo:     r.DisplayNameTo,
		Domain:            r.Domain,
		EnvGroupID:        r.EnvGroupID,
		EnvGroupName:      r.EnvGroupName,
		RepoFrom:          r.RepoFrom,
		RepoTo:            r.RepoTo,

		TwoFactorRequiredTo:   r.TwoFactorRequiredTo,
		GoogleLoginRequiredTo: r.GoogleLoginRequiredTo,
		LoginMethodsFrom:      r.LoginMethodsFrom,
		LoginMethodsTo:        r.LoginMethodsTo,
		SourceIP:              r.SourceIP,
		UserAgent:             r.UserAgent,
		InstanceID:            r.InstanceID,
		EnvVarKeys:            r.EnvVarKeys,
		SecretFileNames:       r.SecretFileNames,

		OverlappingDeployPolicy: r.OverlappingDeployPolicy,
	}
}

// Render's direction vocabulary (api-docs.render.com list-owner-audit-logs),
// shared with the logs, aliased here for the adapters' convenience.
const (
	DirectionBackward = core.DirectionBackward
	DirectionForward  = core.DirectionForward
)

// renderEvents maps a bex verb onto Render's audit-log event vocabulary
// (docs/render-artifacts/audit-logs-api.md, w4/m26) where an unambiguous 1:1
// exists — the lifecycle verbs plus the ip-allow-list and service-rename
// writes; every other verb passes through renderEvent as bex's own
// "<feature>.<Verb>" event value — a documented extension, never a guessed
// mapping onto a Render name whose semantics might not match, which REST
// lists only for includeBexEvents=true (Filter.RenderEventsOnly). The SINGLE
// source of this vocabulary, consumed by both the REST and GraphQL fragments
// (the events feed's eventTypes and webhooks' verbEvents are its snake_case
// siblings for their own surfaces); TestRenderEventVerbsExist guards the
// keys against silent service-method renames.
var renderEvents = map[string]string{
	"apps.Create":                 "CreateServerEvent",
	"apps.Delete":                 "DeleteServerEvent",
	"apps.Suspend":                "SuspendServiceEvent",
	"apps.Resume":                 "ResumeServiceEvent",
	"apps.SetDisplayName":         "UpdateServiceNameEvent",
	"apps.SetIPAllowList":         "UpdateIPAllowListEvent",
	"postgres.CreatePostgres":     "CreatePostgresEvent",
	"postgres.DeletePostgres":     "DeletePostgresEvent",
	"postgres.Suspend":            "SuspendPostgresEvent",
	"postgres.Resume":             "ResumePostgresEvent",
	"postgres.SetIPAllowList":     "UpdateIPAllowListEvent",
	"keyvalue.CreateKeyValue":     "CreateRedisEvent",
	"keyvalue.DeleteKeyValue":     "DeleteRedisEvent",
	"keyvalue.SetIPAllowList":     "UpdateIPAllowListEvent",
	"keyvalue.EnableInternalAuth": "EnableRedisInternalAuthEvent",
	legacyVerbCreateProject:       "CreateProjectEvent",
	"projects.Delete":             "DeleteProjectEvent",
	"workspaces.Create":           "CreateWorkspaceEvent",
	"workspaces.Delete":           "DeleteWorkspaceEvent",
	// Render's org events (w7/m464, ADR115 D7), recorded in the org's own
	// log (renderOrganizationEvents is the inventory).
	core.AuditVerbOrgInvited:              "InviteToOrgEvent",
	core.AuditVerbOrgInviteAccepted:       "AcceptOrgInviteEvent",
	core.AuditVerbOrgMemberAdded:          "AddOrgMemberEvent",
	core.AuditVerbOrgMemberRemoved:        "RemoveOrgMemberEvent",
	core.AuditVerbOrgRoleChanged:          "ChangeOrgRoleEvent",
	core.AuditVerbJoinWorkspace:           "JoinTeamEvent",
	core.AuditVerbJoinWorkspaceAsAdmin:    "JoinTeamEvent",
	core.AuditVerbOrgRenamed:              "ChangeOrgNameEvent",
	core.AuditVerbOrgWorkspaceCreated:     "CreateWorkspaceEvent",
	core.AuditVerbWorkspacePrivacyChanged: "ChangeWorkspacePrivacyEvent",
	// Added to Render's enum on 2026-12-14 (w2/138): the org made by an
	// upgrade to Scale or Enterprise and ended by a downgrade below them, and
	// an Owner minting or revoking one of the org's audit-log keys.
	core.AuditVerbOrgCreated:                     "CreateOrganizationEvent",
	core.AuditVerbOrgDeleted:                     "DeleteOrganizationEvent",
	"apikeys.ProvisionOrganizationAuditLogToken": "ProvisionOrganizationAPIToken",
	"apikeys.RevokeOrganizationAPIToken":         "RevokeOrganizationAPIToken",
	// The org's login settings (w7/m466); each entry carries the value it was
	// set to, as the workspace settings' entries do.
	core.AuditVerbOrgSetRequireTwoFactor:   "ChangeOrg2FAEnforcementEvent",
	core.AuditVerbOrgSetRequireGoogleLogin: "ChangeOrgAllowedLoginMethodsEvent",
	// The allowed login methods (w1/m792) replaced the org's Google flag;
	// the old verb above names the rows it recorded.
	core.AuditVerbOrgSetAllowedLoginMethods: "ChangeOrgAllowedLoginMethodsEvent",
	// Render's workspace "require two-factor authentication" enforcement
	// (w22/m402); the entry carries the value it was set to.
	core.AuditVerbSetRequireTwoFactor: "ChangeTeam2FAEnforcementEvent",
	// Render's workspace Google-login enforcement (w7/m465), its allowed
	// login methods; the entry carries the value it was set to.
	core.AuditVerbSetRequireGoogleLogin: "ChangeTeamAllowedLoginMethodsEvent",
	"environments.Create":               "CreateEnvironmentEvent",
	"environments.Delete":               "DeleteEnvironmentEvent",

	// The verbs every surface actually calls, and the rest of Render's 1:1
	// actions (w4/m321). A project or environment delete and a service move
	// record one row each.
	"projects.CreateWithEnvironments":     "CreateProjectEvent",
	"projects.DeleteIfEmpty":              "DeleteProjectEvent",
	"environments.CreateWithACL":          "CreateEnvironmentEvent",
	"environments.DeleteIfEmpty":          "DeleteEnvironmentEvent",
	core.AuditVerbProjectServiceMoved:     "MoveEnvironmentResourceEvent",
	core.AuditVerbEnvironmentServiceMoved: "MoveEnvironmentResourceEvent",
	core.AuditVerbSetWorkspaceIPAllowList: "UpdateIPAllowListEvent",
	"webhooks.Create":                     "CreateWebhookEvent",
	"webhooks.Update":                     "UpdateWebhookEvent",
	"webhooks.Delete":                     "DeleteWebhookEvent",
	"envgroups.DeleteEnvGroup":            "DeleteEnvGroupEvent",
	core.AuditVerbAddDisk:                 "CreateServerDiskEvent",
	core.AuditVerbDeleteDisk:              "DeleteServerDiskEvent",
	core.AuditVerbRestoreDiskSnapshot:     "RestoreDiskSnapshotEvent",
	"apps.ApproveBlueprint":               "ApplyBlueprintEvent",
	"apps.SyncBlueprint":                  "ApplyBlueprintEvent",
	"apps.CreateBuildSource":              "CreateBuildSourceEvent",
	"apps.UpdateBuildSource":              "UpdateBuildSourceEvent",
	"apps.DeleteBuildSource":              "DeleteBuildSourceEvent",
	core.AuditVerbDeleteEnvVar:            "DeleteEnvVarsEvent",

	core.AuditVerbMaintenanceModeEnabled:    "MaintenanceModeEnabledEvent",
	core.AuditVerbMaintenanceModeURIUpdated: "MaintenanceModeURIUpdatedEvent",
	core.AuditVerbUpdatePaymentMethod:       "UpdateWorkspacePaymentMethodEvent",
	core.AuditVerbViewEnvVarValues:          "ViewEnvVarValuesEvent",
	core.AuditVerbViewConnectionInfo:        "ViewConnectionInfoEvent",

	core.AuditVerbSetOverlappingDeployPolicy: "ChangeWorkspaceDeployHandlingEvent",
	core.AuditVerbOrgUpdatePaymentMethod:     "UpdateOrgPaymentMethodEvent",
	// A list that handed out a Postgres logical backup's download URL (w21/105).
	core.AuditVerbDownloadDatabaseBackup: "DownloadDatabaseBackupEvent",
	core.AuditVerbDownloadDocument:       "DocumentDownloadEvent",

	// The rest of Render's workspace events bex has the action for (w9/m449;
	// renderWorkspaceEvents is the inventory). A member leaving is Render's
	// removal too: Render documents no leave event, and the actor (the member
	// themselves) tells the two apart. Resending or revoking an invite and
	// verifying a domain have no Render event and keep bex's names.
	core.AuditVerbMemberInvited:     "InviteToTeamEvent",
	core.AuditVerbInviteAccepted:    "AcceptTeamInviteEvent",
	core.AuditVerbMemberRoleChanged: "ChangeTeamMemberRoleEvent",
	core.AuditVerbMemberRemoved:     "RemoveUserFromTeamEvent",
	core.AuditVerbMemberLeft:        "RemoveUserFromTeamEvent",
	core.AuditVerbCreateCronJob:     "CreateCronJobEvent",
	core.AuditVerbDeleteCronJob:     "DeleteCronJobEvent",
	core.AuditVerbAddDomain:         "CreateCustomDomainEvent",
	core.AuditVerbDeleteDomain:      "DeleteCustomDomainEvent",
	// Auto-deploy turned on or off; a change between two triggers that both
	// deploy, and a build filter change, are its trigger settings.
	core.AuditVerbSetAutoDeploy:             "UpdateAutoDeployEvent",
	core.AuditVerbSetAutoDeployTrigger:      "UpdateAutoDeployTriggerEvent",
	core.AuditVerbSetBuildFilter:            "UpdateAutoDeployTriggerEvent",
	core.AuditVerbLinkBuildSource:           "UpdateServiceBuildSourceEvent",
	core.AuditVerbLinkBuildSourceEnvGroup:   "LinkBuildSourceEnvGroupEvent",
	core.AuditVerbUnlinkBuildSourceEnvGroup: "UnlinkBuildSourceEnvGroupEvent",
	// One env var save's per-kind rows, each naming its keys; the save's own
	// secrets.* row is feed_only (core.RecordEnvVarWrite). An environment
	// group's writes record the same three, naming the group and its secret
	// files too, as Render's log does (core.RecordEnvGroupContents,
	// w9-routine/100).
	core.AuditVerbCreateEnvVars:             "CreateEnvVarsEvent",
	core.AuditVerbUpdateEnvVars:             "UpdateEnvVarsEvent",
	core.AuditVerbDeleteEnvVars:             "DeleteEnvVarsEvent",
	core.AuditVerbSetEnvironmentProtection:  "ChangeEnvironmentProtectionEvent",
	core.AuditVerbSetEnvironmentIsolation:   "UpdateEnvironmentIsolatedEvent",
	core.AuditVerbSetEnvironmentIPAllowList: "UpdateIPAllowListEvent",
	// A member approving or revoking an OAuth client's access (w4/m454). The
	// rows the operator's revoke-oauth-grant wrote as oauth.RevokeGrant before
	// it read as the same event until the retention sweep removes them.
	core.AuditVerbGrantOAuthAccess:  "GrantOAuthAccessEvent",
	core.AuditVerbRevokeOAuthAccess: "RevokeOAuthAccessEvent",
	legacyVerbOperatorRevokeGrant:   "RevokeOAuthAccessEvent",
	// A shell session into a service instance (w9/m451): the gateway's start
	// and end rows, and the denied row of either verb that refuses an
	// identified caller's shell (only a denial of these read-relation verbs is
	// ever recorded, so their rows are always StartShellEvent with status
	// error). An agent-session sandbox's SSH authorizes through agentsessions
	// and records neither.
	// A member signing in and out (w9/m452), recorded once in each of their
	// workspaces by internal/signins.
	core.AuditVerbLogin:       "LoginEvent",
	core.AuditVerbLogout:      "LogoutEvent",
	core.AuditVerbStartShell:  "StartShellEvent",
	core.AuditVerbEndShell:    "EndShellEvent",
	"apps.ResolveSSHSession":  "StartShellEvent",
	"apps.CreateShellSession": "StartShellEvent",
	// An ephemeral shell instance started, before its connection's
	// StartShellEvent (w2/138). A cron job's Shell page starts a temporary
	// instance too, which Render's docs do not call ephemeral: it records only
	// the shell's own rows.
	core.AuditVerbCreateEphemeralShell: "CreateEphemeralShellEvent",

	// A project's observability views (w3/m507): New View and Duplicate
	// create one, the trash button deletes one. Render's enum has no update
	// event, and an edit records no row.
	"projects.CreateSavedSearch":    "CreateSavedSearchEvent",
	"projects.DuplicateSavedSearch": "CreateSavedSearchEvent",
	"projects.DeleteSavedSearch":    "DeleteSavedSearchEvent",

	// A sandbox group credential's create, update, delete and restore
	// (w22/m903), in Render's published audit event enum.
	"sandbox.CreateGroupCredential":  "CreateSandboxCredentialEvent",
	"sandbox.UpdateGroupCredential":  "UpdateSandboxCredentialEvent",
	"sandbox.DeleteGroupCredential":  "DeleteSandboxCredentialEvent",
	"sandbox.RestoreGroupCredential": "RestoreSandboxCredentialEvent",
	// A sandbox created (w2/138), naming it once its create answered. An
	// agent session's sandbox is not created by this verb and records none.
	"sandbox.Create": "CreateSandboxEvent",

	// A workspace's metrics stream (w6/309): its PUT, createOtelIntegration or
	// updateOtelIntegration created one where none was set or changed the one
	// set, or its delete removed it. A refused write stays metricsstream.Put.
	core.AuditVerbCreateMetricsStream: "CreateOtelIntegrationEvent",
	core.AuditVerbUpdateMetricsStream: "UpdateOtelIntegrationEvent",
	"metricsstream.Delete":            "DeleteOtelIntegrationEvent",
}

// docsOnlyEvents are Render events render.com/docs/audit-logs (read
// 2026-11-16) documents that the pinned OpenAPI enum does not carry yet. bex
// records them under Render's names, but REST lists them only for
// includeBexEvents=true (w22/060): Render's OpenAPI and the SDKs generated from
// it read the event as a closed enum without them, so one such row made
// render-sdk raise on the whole page. GraphQL and the CSV exports read them.
// An event leaves this set, and joins REST's default, once the pinned enum
// carries it (TestRenderEventNamesAreInThePinnedEnum).
//
// None is left: Render's 2026-12-14 OpenAPI carries UpdateAutoDeployEvent,
// UpdateAutoDeployTriggerEvent, CreateCustomDomainEvent, DeleteCustomDomainEvent
// and UpdateEnvironmentIsolatedEvent (round 14, w2/m1156), so REST lists them
// by default.
var docsOnlyEvents = map[string]bool{}

// renderEventVerbs are the verbs whose rows read as an event of Render's
// published enum, the rows a Render-vocabulary list asks the store for:
// renderEvents' keys, less those mapped onto a docsOnlyEvents name.
var renderEventVerbs = slices.DeleteFunc(slices.Sorted(maps.Keys(renderEvents)), func(verb string) bool {
	return docsOnlyEvents[renderEvents[verb]]
})

// legacyVerbOperatorRevokeGrant is the verb the operator's revoke-oauth-grant
// recorded before w4/m454 gave it RevokeOAuthAccessEvent's own.
const legacyVerbOperatorRevokeGrant = "oauth.RevokeGrant"

// legacyVerbCreateProject keeps older project-create audit rows readable after
// removing the empty-project create method in w35/m915.
const legacyVerbCreateProject = "projects.Create"

func renderEvent(verb string) string {
	if ev, ok := renderEvents[verb]; ok {
		return ev
	}
	return verb
}

// denied is the one place the package reads the binary outcome vocabulary —
// REST's success|error mapping, its metadata denied marker, and GraphQL's
// richer denied status all consult it, so the three can't drift if the
// outcome vocabulary ever grows.
func denied(e Event) bool { return e.Outcome == string(core.AuditDenied) }

// Filter narrows List — the neutral shape the REST/GraphQL adapters translate
// Render's startTime/endTime/direction/cursor/limit query params into.
type Filter struct {
	Since time.Time
	Until time.Time
	// Direction is Render's ordering enum: DirectionForward is oldest-first
	// and every other value newest-first, as Render's audit list takes it on a
	// workspace whose plan has one (read live 2026-12-28, w6/451; w6/364, and
	// w4/013 made the list honor it). Read here in the verb so REST and
	// GraphQL cannot diverge.
	Direction string
	Cursor    string
	// Limit is clamped, not rejected, when non-positive or above the audit cap
	// (both fall back to the default page, not to the cap): the
	// store substitutes a real default page (store.DefaultAuditPageSize)
	// rather than reading <=0 as "unbounded", which is the discriminator
	// core.ErrLimitNotPositive documents between the two limit policies. The
	// deploys/jobs lists reject a negative one for exactly the opposite
	// reason.
	Limit int
	// Empty is an explicit zero limit, which Render's audit logs answer with
	// no row (core.ZeroEmpty, read live 2026-12-24, w6/m1164). It is judged
	// after the plan gate, as Render's plan refusal answers whatever the
	// limit.
	Empty bool
	// RenderEventsOnly keeps only the rows whose verb renderEvents maps onto
	// an event of Render's published enum (w22/m903), which leaves out the
	// docsOnlyEvents (w22/060). REST sets it unless the caller asks for
	// includeBexEvents=true, because Render's SDKs read the event as a closed
	// enum and refuse a page holding any other name; GraphQL, bex's own
	// dialect, reads every row.
	//
	// It is also the read Render's window governs (filterFromQuery, w6/451).
	// The two that read every row leave a bound that was not sent open and
	// take any range: the dashboard's Audit Log table sends no window, and its
	// CSV exports ask for bex's events too.
	RenderEventsOnly bool
}

// FilterOf builds a Filter from the params in the string form every adapter
// has them in (a query value, a GraphQL argument) — one translator for both
// surfaces, the deploys.FilterOf/jobs.FilterFromStrings precedent, so a REST
// call and a GraphQL query with the same params cannot page differently.
//
// A malformed time bound is a named 400, NOT a silently dropped filter. Both
// adapters used to parse these inline with `if err == nil { assign }`, so
// `?startTime=yesterday` answered with the store's default page of the
// caller's whole history, UNFILTERED by the window they asked for — a wrong
// answer shaped exactly like the right one, with no error to notice. (The read
// was never row-unbounded: Limit stayed 0 and the store substitutes
// store.DefaultAuditPageSize. It is the dropped FILTER that is the defect.)
//
// That is w3/m8's rule, "nothing accepted is ignored", applied to the time
// bounds.
func FilterOf(startTime, endTime *string, direction, cursor string, limit int) (Filter, error) {
	// A bound that does not parse, "" included (nil is omitted), is judged
	// before the cursor in Render's schema decoder's words, which count the
	// other (core.SchemaDecodedTimes, read live 2026-12-25, w6/417).
	bounds, err := core.SchemaDecodedTimes.ParseArgs([]string{"startTime", "endTime"}, []*string{startTime, endTime})
	if err != nil {
		return Filter{}, err
	}
	if err := core.CheckBareCursor(cursor, nil, ids.Audit); err != nil {
		return Filter{}, err
	}
	if startTime != nil && endTime != nil {
		if err := checkWindow(bounds[0], bounds[1]); err != nil {
			return Filter{}, err
		}
	}
	return Filter{Direction: direction, Cursor: cursor, Limit: limit, Since: bounds[0], Until: bounds[1]}, nil
}

// windowRefusal is a refusal of a list's window alone. It says nothing of the
// workspace or the organization named, so REST answers it before it reads
// one, as Render's lists do.
type windowRefusal struct{ error }

func (w windowRefusal) Unwrap() error { return w.error }

// checkWindow refuses a window that ends before it starts as Render's two
// audit log lists do, in their sentence, both times to the second in the
// offset they were sent in (read live 2026-12-27, w6/m1173). Equal bounds
// pass.
func checkWindow(since, until time.Time) error {
	if !until.Before(since) {
		return nil
	}
	return windowRefusal{core.BadRequestSentence("end time (" + until.Format(time.RFC3339) + ") cannot be before start time (" + since.Format(time.RFC3339) + ")")}
}

// Render's two audit log lists open renderLookback back when no startTime is
// sent, and read at most renderMaxRange (read live 2026-12-28, w6/451).
const (
	renderLookback = 24 * time.Hour
	renderMaxRange = 90 * 24 * time.Hour
)

// Render's refusals of a window its lists do not read.
var (
	errStartInFuture = windowRefusal{core.BadRequestSentence("start time cannot be in the future")}
	errRangeTooLong  = windowRefusal{core.BadRequestSentence("time range cannot exceed 90 days")}
)

// checkRenderWindow refuses a whole window, its left-out bounds filled in, as
// Render's two audit log lists do (read live 2026-12-28, w6/451): its order
// first, then a start in the future, then its length, which an end in the
// future does not add to, then an end before firstDay, the first day of the
// log. 90 days exactly pass, and so does an end at firstDay's first instant. A
// zero firstDay is not known and refuses nothing.
func checkRenderWindow(since, until, now, firstDay time.Time) error {
	if err := checkWindow(since, until); err != nil {
		return err
	}
	if since.After(now) {
		return errStartInFuture
	}
	if until.After(now) {
		until = now
	}
	if until.Sub(since) > renderMaxRange {
		return errRangeTooLong
	}
	if !firstDay.IsZero() && until.Before(firstDay) {
		return windowRefusal{core.BadRequestSentence("no audit logs available for the requested time range (earliest available: " + firstDay.Format(time.DateOnly) + ")")}
	}
	return nil
}

// firstDay is the UTC day the log begins on, for checkRenderWindow. Render's
// is a fixed day; bex's is the one of the oldest row its last sweep left, or
// the one that sweep deleted up to when it left none (w6/475). It is read from
// that sweep and not from the clock, which passes a row's retention up to a
// sweep before the row is deleted, and longer when a sweep fails: a window that
// still holds a row is listed. It is read from the rows and not from the
// retention, which can be longer than the rows go back: a shorter one deleted
// them before it was raised (w6/498). Zero until a sweep succeeds.
func (s *Service) firstDay() time.Time {
	begins := s.logBegins.Load()
	if begins == nil {
		return time.Time{}
	}
	return begins.UTC().Truncate(24 * time.Hour)
}

// List returns ownerID's audit trail — newest-first unless
// filter.Direction is DirectionForward (Render's GET
// /owners/{id}/audit-logs) — admin-scoped (RelCanManage), the same bar
// workspace rename/delete uses: only a workspace's own admins may see who did
// what to it. ownerID must be the caller's own workspace — AuthorizeOn checks
// the named object directly, so a caller from another workspace naming this
// one by id gets ErrForbidden, never a leak of its trail through a guessed id.
// An organization's audit-log key reads the log of every workspace its org
// holds when it asks (w1/m657, ADR115 D11).
func (s *Service) List(ctx context.Context, ownerID string, filter Filter) ([]Event, error) {
	ownerID, err := s.AuthorizeWorkspaceAuditLog(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return s.listAuthorized(ctx, ownerID, filter)
}

// logReader authorizes reading the log of the workspace or the organization id
// names, and returns the read. Both adapters open a log through one, so they
// can put the refusals of a filter after the authorization's. The verb is
// named, so a denial is recorded as List's or ListOrganization's.
type logReader func(ctx context.Context, id string) (func(Filter) ([]Event, error), error)

func (s *Service) workspaceLog(ctx context.Context, id string) (func(Filter) ([]Event, error), error) {
	ownerID, err := s.AuthorizeWorkspaceAuditLogAs(ctx, "audit.List", id)
	if err != nil {
		return nil, err
	}
	return func(f Filter) ([]Event, error) { return s.listAuthorized(ctx, ownerID, f) }, nil
}

func (s *Service) organizationLog(ctx context.Context, id string) (func(Filter) ([]Event, error), error) {
	orgKey, err := s.AuthorizeOrganizationAuditLogAs(ctx, "audit.ListOrganization", id)
	if err != nil {
		return nil, err
	}
	return func(f Filter) ([]Event, error) { return s.listOrganizationAuthorized(ctx, id, orgKey, f) }, nil
}

// listAuthorized is List for a caller the adapter already authorized (with
// the List verb): the plan gate and the read. Adapters authorize first
// (AuthorizeWorkspaceAuditLogAs) so an unauthorized caller reads the authz
// refusal before any filter argument is judged.
func (s *Service) listAuthorized(ctx context.Context, ownerID string, filter Filter) ([]Event, error) {
	// Render: audit logs are a Pro-and-higher feature (w8/m138), and their
	// history starts at the upgrade to Pro: "Retention starts only when you
	// upgrade to Pro or higher. Earlier data is unavailable." (w9/098). Events
	// are still recorded on Hobby; only this read hides them, so REST, GraphQL
	// and the dashboard's CSV export all start at the same instant.
	plan, visibleFrom, gated, err := s.WorkspaceAuditPlanOf(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	if gated && !core.PlanAllows(plan, core.FeatureAuditLogs) {
		return nil, core.NewPlanFeatureError("", plan, core.FeatureAuditLogs)
	}
	return s.list(ctx, ownerID, visibleFrom, filter)
}

// list reads one log, a workspace's or an org's (its rows are keyed by the
// org id), from visibleFrom on.
func (s *Service) list(ctx context.Context, key string, visibleFrom time.Time, filter Filter) ([]Event, error) {
	if visibleFrom.After(filter.Since) {
		filter.Since = visibleFrom
	}
	if s.Store == nil {
		return nil, core.ErrAuditUnavailable
	}
	if filter.Empty {
		return []Event{}, nil
	}
	storeFilter := store.AuditFilter{
		Since: filter.Since, Until: filter.Until, Cursor: filter.Cursor, Limit: filter.Limit,
		OldestFirst: filter.Direction == DirectionForward,
	}
	if filter.RenderEventsOnly {
		storeFilter.Verbs = renderEventVerbs
	}
	rows, err := s.Store.ListAuditEvents(ctx, key, storeFilter)
	if err != nil {
		return nil, err
	}
	out := make([]Event, len(rows))
	for i, r := range rows {
		out[i] = view(r)
	}
	return out, nil
}

// DefaultRetentionDays is the default of Service.RetentionDays, and
// DefaultEventRetentionDays that of EventRetentionDays. Render documents "at
// least the last 90 days" of audit log events (render.com/docs/audit-logs) and
// still listed one 147 days old on 2026-12-30 (w6/498), the oldest its account
// holds, so its own limit is not known; a year covers what was read.
const (
	DefaultRetentionDays      = 90
	DefaultEventRetentionDays = 365
)

// RetentionInterval is the sweep cadence — daily, the same cadence usage's
// compaction loop (w8/m4) uses for its retention pass.
const RetentionInterval = 24 * time.Hour

// Run starts the retention sweep loop; blocks until ctx is cancelled. Only
// meaningful with Store wired (BEX_CP_DB_URI) — cmd/api/main.go starts this
// in a goroutine alongside the usage retention loop.
func (s *Service) Run(ctx context.Context) {
	s.RunWithInterval(ctx, RetentionInterval)
}

func (s *Service) RunWithInterval(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	s.purge(ctx) // once at startup so restarts don't defer the first sweep a full interval
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.purge(ctx)
		}
	}
}

// eventRetentionDays is EventRetentionDays with its defaults applied.
func (s *Service) eventRetentionDays() int {
	switch {
	case s.EventRetentionDays >= 1:
		return s.EventRetentionDays
	case s.RetentionDays >= 1:
		return s.RetentionDays
	default:
		return DefaultEventRetentionDays
	}
}

func (s *Service) purge(ctx context.Context) {
	days := s.RetentionDays
	if days < 1 {
		days = DefaultRetentionDays
	}
	now := s.Now().UTC()
	before, eventsBefore := now.AddDate(0, 0, -days), now.AddDate(0, 0, -s.eventRetentionDays())
	sweep := func(what string, before time.Time, run func(context.Context, time.Time) (int64, error)) bool {
		n, err := run(ctx, before)
		if err != nil {
			log.Printf("audit: %s before %s: %v", what, before.Format(time.RFC3339), err)
			return false
		}
		if n > 0 {
			log.Printf("audit: %s before %s: %d rows", what, before.Format(time.RFC3339), n)
		}
		return true
	}
	if !sweep("purge events", eventsBefore, s.Store.PurgeAuditEvents) ||
		!sweep("purge events no log lists", before, s.Store.PurgeUnlistedAuditEvents) ||
		!sweep("clear event sources", before, s.Store.ClearAuditSources) {
		return
	}
	begins, err := s.Store.OldestAuditEvent(ctx)
	if err != nil {
		log.Printf("audit: read the oldest event: %v", err)
		return
	}
	if begins.IsZero() {
		begins = eventsBefore
	}
	s.logBegins.Store(&begins)
	if !sweep("purge SSH sessions", before, s.Store.PurgeSSHSessions) ||
		!sweep("purge CLI telemetry events", before, s.Store.PurgeCLITelemetryEvents) ||
		!sweep("purge product analytics", before, s.Store.PurgeProductAnalytics) {
		return
	}
	tombstonesBefore := now.Add(-store.ProjectionTombstoneRetention)
	if _, err := s.Store.PruneProjectionTombstones(ctx, tombstonesBefore); err != nil {
		log.Printf("audit: prune projection tombstones before %s: %v", tombstonesBefore.Format(time.RFC3339), err)
	}
}
