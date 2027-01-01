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

package core

import (
	"context"
	"log"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// AuditOutcome is the result of an authorized write attempt (w4/m10).
type AuditOutcome string

const (
	AuditAllowed AuditOutcome = "allowed"
	AuditDenied  AuditOutcome = "denied"
)

// AuditEvent is one recorded write-verb authorization decision: who attempted
// what, against which object, and whether it was allowed. Never carries
// request bodies or arbitrary values — Verb/Resource/Target are derived from
// the call site, the OpenFGA object string, and the verb's resource NAME. The
// typed detail fields (MaintenanceModeTo, PlanFrom/PlanTo,
// InstanceCountFrom/InstanceCountTo, Autoscaling*From/*To, AutoDeployEnabled,
// and the datastore configuration values below) are non-secret scalars
// required by Render's event contracts. The strings a tenant chose are the
// maintenance page URI, a rename's display names and a custom domain's
// hostname, each of which the service itself already shows to any reader.
// There is no free-form path for a secret to reach an event.
type AuditEvent struct {
	// ID is normally empty (the sink mints one). A writer that may deliver the
	// same fact more than once — a redelivered webhook — sets a derived id so
	// the repeat records nothing.
	ID           string
	Caller       string // core.Identity.Subject; empty for an unauthenticated caller and for a refused one the log may not name (withholdOutsider)
	CallerMethod string // core.Identity.Method ("oauth2" | "session")
	// ServiceEventActor is the recorded creator of the key that performed a
	// service lifecycle action. The workspace audit log uses Caller.
	ServiceEventActor string
	// SuspenderActor is the platform hold an apps.Resume lifted for a caller
	// who held none (SuspenderCrashLoop, w37/028): the row is that hold's
	// suspender_removed, its caller the resumedByUser. Empty on every other
	// row.
	SuspenderActor string
	Verb           string // the verb's short name, e.g. "apps.Suspend" (derived, never hand-set)
	Resource       string // the OpenFGA object authorized against, e.g. "workspace:tea-abc"
	Target         string // the resource acted ON, e.g. "service:my-api"; empty for a workspace-wide verb
	// TargetName is the non-secret display name for a typed target. Datastore
	// webhook payloads require both the immutable dpg-/red- id (Target) and this
	// human name; ordinary audit rows may leave it empty.
	TargetName string
	Outcome    AuditOutcome
	At         time.Time
	// MaintenanceModeTo is Render's MaintenanceModeEnabledEvent metadata.to.
	// Nil for every other verb; a pointer preserves an explicit false value.
	MaintenanceModeTo *bool
	// Per-verb typed detail fields — exactly as maintenance_mode_to, one column per
	// value, no free-form object. Nil for every verb that does not define them.
	PlanFrom           *string
	PlanTo             *string
	InstanceCountFrom  *int32
	InstanceCountTo    *int32
	AutoscalingMinFrom *int32
	AutoscalingMaxFrom *int32
	AutoscalingMinTo   *int32
	AutoscalingMaxTo   *int32
	// The CPU and memory targets on each side of an autoscaling change
	// (w4/m335); nil when that side was disabled or set no such target.
	AutoscalingCPUFrom    *int32
	AutoscalingCPUTo      *int32
	AutoscalingMemoryFrom *int32
	AutoscalingMemoryTo   *int32
	// AutoscalingEnabledFrom is whether the settings before the change were
	// running, not kept by a disable (w4/597); nil when that side had none.
	AutoscalingEnabledFrom *bool
	AutoDeployEnabled      *bool
	// Managed-datastore configuration values (w3/m82). Each is the value the
	// corresponding field was set TO by a successful PATCH — the
	// AutoDeployEnabled shape, not a from/to pair, because Render's datastore
	// event names describe the resulting configuration. Nil for every verb that
	// does not define them; MaxmemoryPolicy/PersistenceMode are the closed
	// Key Value enums, never free-form.
	HighAvailabilityEnabled *bool
	ConnectionPoolEnabled   *bool
	DiskAutoscalingEnabled  *bool
	DiskSizeGB              *int32
	MaxmemoryPolicy         *string
	PersistenceMode         *string
	// RoleFrom/RoleTo are the member-role detail of the team-membership verbs
	// (w1/m33): a role change records old→new; an invite/acceptance records the
	// granted role in RoleTo alone. Roles are the closed members.Roles ladder,
	// never free-form.
	RoleFrom *string
	RoleTo   *string
	// RevokedKeyCount is how many API keys a membership removal revoked
	// (w2/m163). A removal disposes of the machine credentials the departing
	// member created in that workspace, which can break automation the workspace
	// still depends on — so the count is part of the record, not a side effect
	// nobody can see afterwards. Nil for every verb that revokes no keys; 0
	// means "checked, the member had none", which is different from nil.
	RevokedKeyCount *int32
	// BillingExcludedTo is the value a billing-exclusion toggle was set TO
	// (docs/ADR040-billing-metronome.md §7): true = comped/exempt out of
	// Stripe, false = billable again. Nil for every other verb. Admin-only,
	// set through the control-plane internal API.
	BillingExcludedTo *bool
	// ProjectFrom/ProjectTo and EnvironmentFrom/EnvironmentTo are the typed
	// placement detail of the two service-move verbs (w6/m134): public prj-/env-
	// ids, nil = no placement on that side (assign/unassign). Nil for every
	// other verb; never a display name or a Kubernetes name.
	ProjectFrom     *string
	ProjectTo       *string
	EnvironmentFrom *string
	EnvironmentTo   *string
	// DiskID is the dsk- id a disk verb acted on: the disk a snapshot restore
	// replaced the contents of (w2/064), or the disk created, resized or
	// deleted (w3/m317). Empty for every other verb.
	DiskID string
	// ExportID is the exp- id a postgres.CreateExport row opened (w37/m1114),
	// so observed postgres_backup_completed / postgres_backup_failed facts can
	// join back to the caller who started that export. Empty for every other
	// verb.
	ExportID string
	// DiskSizeFromGB is a disk resize's size before it (Render's DiskUpdated
	// fromSizeGB, and postgres_disk_size_changed's fromDiskSize, w4/m379);
	// DiskSizeGB is the size it was created with or resized to.
	DiskSizeFromGB *int32
	// DiskSnapshotCreatedAt is when the restored snapshot was taken (Render's
	// disk_snapshot_restored details.snapshotCreatedAt, w33/m753). Nil for
	// every other verb and for pre-migration rows.
	DiskSnapshotCreatedAt *time.Time

	OverlappingDeployPolicy string

	// ReadReplicasFrom/ReadReplicasTo are a managed-Postgres replica change's
	// counts before and after it (Render's postgres_read_replicas_changed,
	// w4/m379). Nil for every other verb.
	ReadReplicasFrom *int32
	ReadReplicasTo   *int32
	// MaintenanceURIFrom/MaintenanceURITo are a maintenance-page change's
	// before/after (Render's MaintenanceModeURIUpdated fromURI/toURI): the
	// service's own maintenanceMode.uri, which any reader of the service sees.
	MaintenanceURIFrom *string
	MaintenanceURITo   *string
	// AutoDeployReason is why auto-deploy was turned off (Render's
	// AutoDeployDisabled reason, AutoDeployReason*); AutoDeployTrigger is the
	// trigger before a disable or after an enable (fromTrigger / newTrigger).
	// Both closed vocabularies; nil on enable rows' reason and older rows.
	AutoDeployReason  *string
	AutoDeployTrigger *string
	// Relation is the RelCan… the decision was made against. Empty on typed
	// system events that are not an authorization check (billing lifecycle).
	Relation string
	// OAuthClientID / OAuthAudience / OAuthScopes are the verified grant facts
	// for a human OAuth caller. Empty on session, machine, system, and
	// pre-migration rows. Never a bearer token or free-form metadata.
	OAuthClientID string
	OAuthAudience string
	OAuthScopes   []string
	// OAuthGrantScopes are the scopes a member granted an OAuth client, as
	// Hydra holds them, identity scopes included (GrantOAuthAccessEvent,
	// w4/m454). They describe the grant the row is about, not the caller's own
	// credential, which OAuthScopes describes. Nil for every other verb.
	OAuthGrantScopes []string
	// EnvGroupID/EnvGroupName name the group an env-group link or unlink
	// attached or detached (w4/563): its evg- id and its name at the time.
	// Empty for every other verb.
	EnvGroupID   string
	EnvGroupName string
	// DisplayNameFrom/DisplayNameTo are a rename's label before and after, the
	// service's immutable name on a side with no label; Domain is the hostname
	// a custom-domain verb added, removed or verified (w4/m337). Empty for
	// every other verb.
	DisplayNameFrom string
	DisplayNameTo   string
	Domain          string
	// RepoFrom/RepoTo are the repository URL a service or Blueprint stored
	// before and after a signed push moved it to the name GitHub now gives the
	// repository (w10/m490, RecordRepoMoved). Empty for every other verb.
	RepoFrom string
	RepoTo   string
	// BuildSourceFrom/BuildSourceTo are the previously and newly linked build
	// source bds- ids on a service's build-source link change (w4/m510,
	// AuditVerbLinkBuildSource): empty on the absent side (attach or detach)
	// and empty on every other verb.
	BuildSourceFrom string
	BuildSourceTo   string
	// EdgeCacheEnabledTo is what an edge-cache profile save (w9/m345), or a
	// plan change's edge-cache effect (w9/088), turned caching TO: true for
	// Render's edge_cache_enabled, false for edge_cache_disabled. Nil when a
	// save left caching on or off, which Render has no event for, and for
	// every other verb.
	EdgeCacheEnabledTo *bool
	// TwoFactorRequiredTo is the value a workspace admin set the two-factor
	// requirement TO (w22/m402): true = required, false = no longer required.
	// Nil for every other verb.
	TwoFactorRequiredTo *bool
	// GoogleLoginRequiredTo is the value a workspace admin set the Google-login
	// requirement TO (w7/m465). Nil for every other verb.
	GoogleLoginRequiredTo *bool
	// LoginMethodsFrom and LoginMethodsTo are the allowed login methods an
	// Org Owner changed the org's from and to (w1/m792): Render's names
	// joined by commas, "" for any method. Nil for every other verb.
	LoginMethodsFrom *string
	LoginMethodsTo   *string
	// SourceIP and UserAgent are where the actor acted from (Render's
	// source_ip and user_agent metadata, w9/m450): the trusted-proxy client
	// address and the User-Agent of the request that caused the row, bounded
	// by AuditUserAgent. A writer that knows them (the SSH gateway's session
	// rows) sets them; otherwise the sink path fills them from the request in
	// ctx when the row's caller is that request's own caller
	// (attachRequestOrigin). Empty on every row no request of the actor caused:
	// sweeps, webhooks, operator commands, workers.
	SourceIP  string
	UserAgent string
	// InstanceID is the service instance a shell session ran on (Render's
	// shell metadata.instance, w9/m451); empty for every other verb.
	InstanceID string
	// EnvVarKeys are the variable names an env var row created, changed or
	// deleted (Render's CreateEnvVarsEvent, UpdateEnvVarsEvent and
	// DeleteEnvVarsEvent, w9/m449), sorted. Names only: a value never enters
	// an audit row. Nil for every other verb.
	EnvVarKeys []string
	// SecretFileNames are the secret files an environment group's env var row
	// created, changed or deleted, sorted: Render records a group's files under
	// the same three events as its variables (w9-routine/100). Names only. Nil
	// for every other verb.
	SecretFileNames []string
	// FeedOnly marks a row a service's activity feed and webhooks read but the
	// workspace audit log skips, because Render's own rows written beside it
	// report the same change there (w9/m449): an env var save's per-kind rows,
	// an auto-deploy trigger change, a service linked to a build source.
	FeedOnly bool
}

// MaxAuditUserAgentBytes bounds the user agent an audit row stores. Browsers
// send about 150 bytes; nothing a reader needs is past this.
const MaxAuditUserAgentBytes = 512

// AuditUserAgent is ua as an audit row stores it: valid UTF-8 (an invalid byte
// is replaced, never left for Postgres to refuse the whole row over), with no
// control characters, and cut at a rune boundary to MaxAuditUserAgentBytes.
func AuditUserAgent(ua string) string {
	return BoundText(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(ua, "\uFFFD")), MaxAuditUserAgentBytes)
}

// attachRequestOrigin fills ev's SourceIP/UserAgent from the request in ctx
// (WithRequestOrigin), only when ev's caller is the identity that request
// authenticated: a row the actor's own request caused. A system row (no
// caller), a row naming someone other than the requester (a webhook that
// attributes a portal change to the person who opened it), and a row written
// outside an HTTP request (no origin) keep both empty. A writer that set
// either field keeps its own.
func attachRequestOrigin(ctx context.Context, ev *AuditEvent) {
	if ev.Caller == "" || ev.SourceIP != "" || ev.UserAgent != "" {
		return
	}
	origin, ok := RequestOriginFrom(ctx)
	if !ok {
		return
	}
	if id, ok := IdentityFrom(ctx); !ok || id.AuditActor() != ev.Caller {
		return
	}
	ev.SourceIP, ev.UserAgent = origin.SourceIP, AuditUserAgent(origin.UserAgent)
}

type deferAllowedWriteAuditKey struct{}

type auditVerbKey struct{}

// WithAuditVerb names the operation ctx's work performs, for the authorizations
// it reaches through a stack that holds no verb method for callerVerb to read: a
// worker's step (core.Poll), a handler mounted as a method value, a closure, a
// goroutine, or a helper chain under one of those. Such a path would otherwise
// record the nearest frame ("core.runStep", "logs.followAll.func1"), which tells
// a reader of the audit log nothing (w21/093). It fills in only where the walk
// finds no verb: an exported method on the stack still names its own verb, so
// naming an operation never renames a verb it calls. verb is spelled
// "<feature>.<Action>", as a derived one is.
//
// Prefer the ...As entry points where one call site is the whole path; this is
// for a chain too deep to hand a verb down, and for goroutines, which inherit ctx.
func WithAuditVerb(ctx context.Context, verb string) context.Context {
	return context.WithValue(ctx, auditVerbKey{}, verb)
}

// CurrentVerb is the audit verb the caller's own authorizations would record: the
// verb method on the stack above it, or the operation ctx names (WithAuditVerb)
// where none is. A function that hands authorizing work to a closure whose name
// it cannot pass down (a transaction's callback) reads it here first and gives
// the closure WithAuditVerb(ctx, CurrentVerb(ctx)).
func CurrentVerb(ctx context.Context) string { return callerVerb(ctx, verbFrameSkip) }

func auditVerbFrom(ctx context.Context) (string, bool) {
	verb, ok := ctx.Value(auditVerbKey{}).(string)
	return verb, ok && verb != ""
}

const (
	// AuditVerbMaintenanceModeEnabled and AuditVerbMaintenanceModeURIUpdated
	// are Render's two field-level maintenance effects. Unlike ordinary verbs,
	// both may be emitted by one atomic ConfigureMaintenanceMode write.
	AuditVerbMaintenanceModeEnabled    = "apps.SetMaintenanceMode"
	AuditVerbMaintenanceModeURIUpdated = "apps.SetMaintenanceModeURI"
	// AuditVerbSetPlan, AuditVerbScale, AuditVerbSetAutoscaling,
	// AuditVerbDeleteAutoscaling, AuditVerbSetAutoDeploy are spelled exactly as
	// callerVerb() would derive them — duplicated here as constants so the
	// recording helpers can reference them without re-deriving via the call stack.
	AuditVerbSetPlan           = "apps.SetPlan"
	AuditVerbScale             = "apps.Scale"
	AuditVerbSetAutoscaling    = "apps.SetAutoscaling"
	AuditVerbDeleteAutoscaling = "apps.DeleteAutoscaling"
	AuditVerbSetAutoDeploy     = "apps.SetAutoDeploy"
	// AuditVerbDeploysRestart is every restart's verb, server_restarted
	// (w4/379): REST and MCP restart run deploys.Restart too. It is recorded
	// once the restart was accepted (w8/379): a restart refused after
	// authorization (nothing live, a cron job, a suspended service) used to
	// land in the feed and fire the webhook as a restart.
	AuditVerbDeploysRestart = "deploys.Restart"
	// AuditVerbAddDomain / AuditVerbVerifyDomain / AuditVerbDeleteDomain are the
	// three custom-domain verbs, spelled as callerVerb() derives them so the
	// recording helpers below can name them without walking the stack.
	//
	// They are recorded ONLY after the claim actually changed (w4/m122). The
	// events feed projects allowed audit rows into past-tense facts, so
	// emitting them at authorize time reported attempts as accomplishments: a
	// domain whose DNS record had not propagated produced a
	// `custom_domain_verified` row on every Re-check — five of them, live, for
	// a domain that never verified — and an add refused as a reserved platform
	// hostname produced a `custom_domain_added` row for a domain that was never
	// attached. Verification failing is the NORMAL first outcome, so this was
	// the common path, not an edge case.
	AuditVerbSuspend                        = "apps.Suspend"
	AuditVerbResume                         = "apps.Resume"
	AuditVerbSetSubdomainPolicy             = "apps.SetSubdomainPolicy"
	AuditVerbSetRootDir                     = "apps.SetRootDir"
	AuditVerbSetDockerfilePath              = "apps.SetDockerfilePath"
	AuditVerbSetDockerContext               = "apps.SetDockerContext"
	AuditVerbSetPort                        = "apps.SetPort"
	AuditVerbSetBuildFilter                 = "apps.SetBuildFilter"
	AuditVerbSetCommands                    = "apps.SetCommands"
	AuditVerbSetSourceAndRegistryCredential = "apps.SetSourceAndRegistryCredential"
	AuditVerbSetPreDeployCommand            = "apps.SetPreDeployCommand"
	AuditVerbSetMaxShutdownDelay            = "apps.SetMaxShutdownDelay"
	AuditVerbSetHealthCheckPath             = "apps.SetHealthCheckPath"
	AuditVerbSetCronJob                     = "apps.SetCronJob"
	AuditVerbSetNotifyOnFail                = "apps.SetNotifyOnFail"
	AuditVerbSetNotificationsToSend         = "apps.SetNotificationsToSend"
	AuditVerbSetPreviewNotificationsEnabled = "apps.SetPreviewNotificationsEnabled"
	AuditVerbSetCacheProfile                = "apps.SetCacheProfile"
	AuditVerbPurgeCache                     = "apps.PurgeCache"
	AuditVerbSetRuntime                     = "apps.SetRuntime"
	AuditVerbSetPublishPath                 = "apps.SetPublishPath"
	AuditVerbSetRoutes                      = "apps.SetRoutes"
	AuditVerbSetHeaders                     = "apps.SetHeaders"
	AuditVerbSetIdleTTL                     = "apps.SetIdleTTL"
	AuditVerbSetDisplayName                 = "apps.SetDisplayName"
	// AuditVerbSetIPAllowList is the inbound-rules verb. apps.SetIPAllowList
	// records it once its patch lands (after the protected-environment Admin
	// guard and plan checks, w6/m815); a Blueprint sync or deploy that changes
	// the rules records it once its patch lands too (w9/092).
	AuditVerbSetIPAllowList       = "apps.SetIPAllowList"
	AuditVerbRegenerateDeployHook = "deploys.RegenerateDeployHook"
	// The environment write verbs (w4/m122). They share one authorize point
	// (secrets.scope) and every one of them has a refusal or a no-op after it:
	// a bad key name, the aggregate quota, an unknown
	// key on delete, a revision conflict, and seed-once's "already present".
	// The env-group link verbs (w4/m122): each is idempotent, so re-linking an
	// already-linked service wrote nothing and still reported "Env group
	// linked"; LinkEnvGroup additionally refuses an unknown group name after
	// authorizing.
	// The one-off job verbs (w4/m122): a create whose Kubernetes submit is
	// refused (w4/m116 taught it to report that) and a cancel of an
	// already-terminal job both used to report the job started or canceled.
	// The disk verbs (w4/m122, secondary finding). These already deferred their
	// allowed-write audit — but no recorder was ever written, so the deferral
	// suppressed the row and nothing re-emitted it: disk_created, disk_updated,
	// disk_deleted and the restore event (then disk_restored) could never
	// appear in any service's feed.
	// The mirror image of this milestone's main defect, and true since the
	// feature landed. Denials always recorded, so the workspace audit log was
	// unaffected.
	AuditVerbAddDisk             = "apps.AddDisk"
	AuditVerbUpdateDisk          = "apps.UpdateDisk"
	AuditVerbDeleteDisk          = "apps.DeleteDisk"
	AuditVerbRestoreDiskSnapshot = "apps.RestoreDiskSnapshot"

	// AuditVerbUpdatePaymentMethod is a completed payment-method setup
	// (w2/067): written by the Stripe webhook that completes the Checkout
	// Session, attributed to the member who opened it — Render's
	// UpdateWorkspacePaymentMethodEvent.
	AuditVerbUpdatePaymentMethod        = "billing.UpdatePaymentMethod"
	AuditVerbOrgUpdatePaymentMethod     = "billing.UpdateOrgPaymentMethod"
	AuditVerbSetOverlappingDeployPolicy = "workspaces.SetOverlappingDeployPolicy"

	AuditVerbJobCreate = "jobs.Create"
	AuditVerbJobCancel = "jobs.Cancel"

	// AuditVerbSetRequireTwoFactor is a workspace admin turning the two-factor
	// requirement on or off (w22/m402), Render's ChangeTeam2FAEnforcementEvent.
	// It names the real workspaces.Service method, so the denied rows
	// authorizeAndAudit derives from the call stack carry the same verb as the
	// allowed row RecordTwoFactorEnforcement writes.
	AuditVerbSetRequireTwoFactor = "workspaces.SetRequireTwoFactor"

	// AuditVerbSetRequireGoogleLogin is a workspace admin turning the
	// Google-login requirement on or off (w7/m465), Render's
	// ChangeTeamAllowedLoginMethodsEvent. Like AuditVerbSetRequireTwoFactor it
	// names the real workspaces.Service method.
	AuditVerbSetRequireGoogleLogin = "workspaces.SetRequireGoogleLogin"

	// AuditVerbSendTwoFactorReminders is one reminder to enable 2FA emailed
	// to a member (w1/m647), by an admin's Send reminders or by turning the
	// requirement on. It names the real workspaces.Service method, so a
	// refused send's denied row carries the same verb. Render's audit log has
	// no event for it.
	AuditVerbSendTwoFactorReminders = "workspaces.SendTwoFactorReminders"

	// AuditVerbViewEnvVarValues and AuditVerbViewConnectionInfo are the reads
	// Render audits (w4/m321): ViewEnvVarValuesEvent "logs when environment
	// variable values are viewed", and ViewConnectionInfoEvent "tracks access
	// to database connection URLs and passwords for both Postgres and Key Value
	// instances". RecordSecretsViewed writes them once per successful request.
	AuditVerbViewEnvVarValues   = "secrets.ViewEnvVarValues"
	AuditVerbViewConnectionInfo = "datastores.ViewConnectionInfo"

	// AuditVerbDownloadDatabaseBackup is Render's DownloadDatabaseBackupEvent, "a
	// logical backup of a Render Postgres database was downloaded" (w21/105).
	// bex's download is a presigned URL straight from the object store, so the one
	// moment bex-api sees it is the list that mints the URL: Service.ListExports
	// writes this row once per request that returned at least one URL, through
	// RecordSecretsViewed, and none for a list that returned none.
	AuditVerbDownloadDatabaseBackup = "postgres.DownloadDatabaseBackup"

	// AuditVerbDownloadDocument is Render's DocumentDownloadEvent: a member
	// downloaded one of the documents bex offers (w4/m1211).
	// RecordDocumentDownloaded writes it once per file served.
	AuditVerbDownloadDocument = "documents.DownloadDocument"

	// AuditVerbStartShell / AuditVerbEndShell are a shell session into a
	// service instance opening and closing (w9/m451), Render's StartShellEvent
	// and EndShellEvent: the SSH gateway writes them for native SSH and the
	// dashboard Shell alike (sshgateway.RecordShellEvent). A refused shell from
	// an identified caller is the denied authorization row of the verb that
	// refused it (apps.ResolveSSHSession at the gateway, apps.CreateShellSession
	// at ticket mint), which the audit log also reports as StartShellEvent.
	AuditVerbStartShell = "shell.StartShell"
	AuditVerbEndShell   = "shell.EndShell"

	// AuditVerbCreateEphemeralShell is an ephemeral shell instance started
	// (`render ssh --ephemeral`, w6/m1000), Render's CreateEphemeralShellEvent
	// (w2/138): the verb's own name, so a refused create's denied row reads as
	// the same event. Its row is written once the instance runs, naming the
	// service and the instance the connection's StartShellEvent names.
	AuditVerbCreateEphemeralShell = "jobs.CreateEphemeralShell"

	AuditVerbLinkService      = "envgroups.LinkService"
	AuditVerbUnlinkService    = "envgroups.UnlinkService"
	AuditVerbLinkEnvGroup     = "envgroups.LinkEnvGroup"
	AuditVerbSetEnvVars       = "secrets.SetEnvVars"
	AuditVerbSetEnvVar        = "secrets.SetEnvVar"
	AuditVerbDeleteEnvVar     = "secrets.DeleteEnvVar"
	AuditVerbSeedEnvVars      = "secrets.SeedEnvVars"
	AuditVerbPatchEnvironment = "secrets.PatchEnvironment"
	// Secret-file writes (w4/479): the per-file, replace-all and delete entrypoints.
	AuditVerbSetSecretFile    = "secrets.SetSecretFile"
	AuditVerbSetSecretFiles   = "secrets.SetSecretFiles"
	AuditVerbDeleteSecretFile = "secrets.DeleteSecretFile"
	AuditVerbAddDomain        = "apps.AddDomain"
	AuditVerbVerifyDomain     = "apps.VerifyDomain"
	AuditVerbDeleteDomain     = "apps.DeleteDomain"
	// AuditVerbProjectServiceMoved / AuditVerbEnvironmentServiceMoved are the
	// per-service effects of one successful bulk membership replacement
	// (projects.SetServices / environments.SetServices, w6/m134). Like the
	// maintenance-mode pair they are fixed vocabulary recorded only after the
	// authoritative write succeeds — one row per service whose placement
	// actually changed, so a no-op or failed replacement records none. The
	// enclosing SetServices verbs' own fan-out rows remain non-events.
	AuditVerbProjectServiceMoved     = "projects.MoveService"
	AuditVerbEnvironmentServiceMoved = "environments.MoveService"
	// The datastore placement writes a Postgres or Key Value moves through,
	// shared by the postgres and keyvalue features and by the store's
	// placement repair, which records them for what it moves (w1/m764).
	AuditVerbPostgresSetEnvironmentID = "postgres.SetEnvironmentID"
	AuditVerbPostgresUngroup          = "postgres.Ungroup"
	AuditVerbKeyValueSetEnvironmentID = "keyvalue.SetEnvironmentID"
	AuditVerbKeyValueUngroup          = "keyvalue.Ungroup"
	// AuditVerbSetWorkspaceIPAllowList is a workspace's inbound IP rules
	// change (w9/m388), recorded once after the rules are saved — Render's
	// UpdateIPAllowListEvent.
	AuditVerbSetWorkspaceIPAllowList = "workspaces.SetIPAllowList"
	// Render's per-kind env var rows (w9/m449): one env var save records
	// CreateEnvVarsEvent for the keys it added, UpdateEnvVarsEvent for the keys
	// whose value it changed and DeleteEnvVarsEvent for the keys it removed,
	// each naming its keys, beside the save's own feed_only row
	// (RecordEnvVarWrite). An environment group's variable and secret-file
	// writes record the same three (RecordEnvGroupContents, w9-routine/100).
	// Fixed vocabulary, not methods.
	AuditVerbCreateEnvVars = "secrets.CreateEnvVars"
	AuditVerbUpdateEnvVars = "secrets.UpdateEnvVars"
	AuditVerbDeleteEnvVars = "secrets.DeleteEnvVars"
	// AuditVerbCreateCronJob / AuditVerbDeleteCronJob are apps.Create and
	// apps.Delete for a cron job, Render's CreateCronJobEvent and
	// DeleteCronJobEvent (w9/m449); every other service type keeps apps.Create
	// and apps.Delete (CreateServerEvent, DeleteServerEvent).
	AuditVerbCreateCronJob = "apps.CreateCronJob"
	AuditVerbDeleteCronJob = "apps.DeleteCronJob"
	// AuditVerbCreateMetricsStream / AuditVerbUpdateMetricsStream are a
	// workspace metrics stream's write once it lands (w6/309), Render's
	// CreateOtelIntegrationEvent ("A metrics stream was created") and
	// UpdateOtelIntegrationEvent ("A metrics stream was changed"): REST's PUT
	// and GraphQL's createOtelIntegration and updateOtelIntegration are one
	// operation, which creates the stream when the workspace had none and
	// changes it otherwise. A refused write is metricsstream.Put's denial.
	AuditVerbCreateMetricsStream = "metricsstream.Create"
	AuditVerbUpdateMetricsStream = "metricsstream.Update"
	// AuditVerbSetAutoDeployTrigger is an auto-deploy trigger change that left
	// auto-deploy on (commit ⇄ checksPass), Render's UpdateAutoDeployTriggerEvent
	// (w9/m449). It names the real apps.Service method, whose denials carry it.
	// The change's apps.SetAutoDeploy row stays the service feed's and
	// webhooks' record of it (feed_only).
	AuditVerbSetAutoDeployTrigger = "apps.SetAutoDeployTrigger"
	// AuditVerbLinkBuildSource is a service's build-source link change (attach,
	// switch, or detach): Render's UpdateServiceBuildSourceEvent in the
	// workspace audit log (w9/m449) and Render's artifact_source_changed in the
	// service events feed and webhooks (w4/m510).
	AuditVerbLinkBuildSource = "apps.LinkBuildSource"
	// AuditVerbLinkBuildSourceEnvGroup / AuditVerbUnlinkBuildSourceEnvGroup are
	// an env group linked to or unlinked from a build source, Render's
	// LinkBuildSourceEnvGroupEvent and UnlinkBuildSourceEnvGroupEvent (w9/m449).
	// A build source has no service feed, so nothing reads envgroups.LinkService
	// for it.
	AuditVerbLinkBuildSourceEnvGroup   = "envgroups.LinkBuildSource"
	AuditVerbUnlinkBuildSourceEnvGroup = "envgroups.UnlinkBuildSource"
	// An environment's three access settings (w9/m449), one row per setting a
	// save changed: protection (Render's ChangeEnvironmentProtectionEvent),
	// network isolation (UpdateEnvironmentIsolatedEvent) and the IP allow list
	// (UpdateIPAllowListEvent).
	AuditVerbSetEnvironmentProtection  = "environments.SetProtection"
	AuditVerbSetEnvironmentIsolation   = "environments.SetNetworkIsolation"
	AuditVerbSetEnvironmentIPAllowList = "environments.SetIPAllowList"
	// AuditVerbSetPlanEdgeCache is apps.SetPlan's edge-cache effect (w9/088),
	// and that of a Blueprint sync or deploy that changes the plan (w9/091).
	// Edge caching needs a paid plan, so a plan change to Free turns a saved
	// caching profile off and a change back to a paid plan turns it on again.
	// It is fixed vocabulary, recorded beside the plan change's own row only
	// when the change turned the cache, with the caller who changed the plan.
	// Its own verb marks the toggle as the platform's (Render's
	// trigger.system), and keeps the workspace audit log from saying the
	// caller saved a cache profile.
	AuditVerbSetPlanEdgeCache = "apps.SetPlanEdgeCache"
	// Fixed datastore effects that have exact Render webhook counterparts. These
	// are recorded only after the underlying mutation succeeds, then consumed by
	// the outbound-webhook projection. Keeping them fixed prevents arbitrary
	// event vocabulary from entering the audit feed.
	AuditVerbPostgresCreated            = "postgres.CreatePostgres"
	AuditVerbPostgresRestarted          = "postgres.Restart"
	AuditVerbPostgresCredentialsCreated = "postgres.CreateUser"
	AuditVerbPostgresCredentialsDeleted = "postgres.DeleteUser"
	AuditVerbPostgresBackupStarted      = "postgres.CreateExport"
	AuditVerbPostgresPlanChanged        = "postgres.SetPlan"
	AuditVerbPostgresUpdated            = "postgres.UpdatePostgres"
	AuditVerbKeyValueCreated            = "keyvalue.CreateKeyValue"
	AuditVerbKeyValuePlanChanged        = "keyvalue.SetPlan"
	AuditVerbKeyValueUpdated            = "keyvalue.UpdateKeyValue"
	// A datastore write that changed the inbound IP rules in effect
	// (core.AllowListChanged): Render's UpdateIPAllowListEvent, recorded once
	// the write lands whichever entry point made it, the PATCH, PUT
	// …/ip-allow-list, GraphQL or MCP (w8-routine/433).
	AuditVerbPostgresIPAllowListChanged = "postgres.SetIPAllowList"
	AuditVerbKeyValueIPAllowListChanged = "keyvalue.SetIPAllowList"
	// Field-level datastore configuration effects (w3/m82). Like the
	// maintenance-mode pair these are fixed vocabulary recorded only after the
	// PATCH that changed the field succeeds — so one atomic UpdatePostgres can
	// emit more than one of them — and each carries the value it set as a typed
	// scalar. The generic AuditVerbPostgresUpdated / AuditVerbKeyValueUpdated
	// rows remain for the fields Render's event vocabulary has no name for
	// (rename, parameter overrides).
	AuditVerbPostgresHAChanged       = "postgres.SetHighAvailability"
	AuditVerbPostgresPoolerChanged   = "postgres.SetPooler"
	AuditVerbPostgresDiskSizeChanged = "postgres.SetDiskSize"
	// Thin w5/m138 effects: Render's events name only the database.
	AuditVerbPostgresReadReplicasChanged    = "postgres.SetReadReplicas"
	AuditVerbPostgresDiskAutoscalingChanged = "postgres.SetDiskAutoscaling"
	AuditVerbKeyValueConfigChanged          = "keyvalue.UpdateConfig"
	// AuditVerbPostgresVersionChanged is the successful write of a new
	// spec.version (w4/654). It is no event of its own: the upgrade's events
	// are observed facts, and postgres_upgrade_started reads its user from
	// the newest such row before it.
	AuditVerbPostgresVersionChanged = "postgres.SetVersion"
	// A Postgres's owner's suspend and resume, recorded once the write changed
	// spec.suspended (w37/m1013). They are database events (suspender_added,
	// suspender_removed) but no webhook: Render's catalog has no datastore
	// suspend type, so they stay out of eventvocab.DatastoreAuditTypes.
	AuditVerbPostgresSuspended = "postgres.Suspend"
	AuditVerbPostgresResumed   = "postgres.Resume"
	// A Key Value's suspend and resume, recorded once the write changed
	// spec.suspended as a Postgres's are (w22/149). They are no event yet.
	AuditVerbKeyValueSuspended = "keyvalue.Suspend"
	AuditVerbKeyValueResumed   = "keyvalue.Resume"
	// Team-membership effects (w1/m33). Invite and ChangeRole are spelled exactly
	// as callerVerb() derives them (deferred-success recording, like SetPlan);
	// AcceptInvite is recorded explicitly — redemption happens on the auth gate's
	// login path (email match) or the token verb, neither of which passes a
	// write-relation authorize for the joined workspace.
	AuditVerbMemberInvited     = "members.Invite"
	AuditVerbMemberRoleChanged = "members.ChangeRole"
	AuditVerbMemberRemoved     = "members.Remove"
	AuditVerbInviteAccepted    = "members.AcceptInvite"
	// AuditVerbMemberLeft is a member leaving of their own accord (w5/m102).
	// Deliberately distinct from members.Remove: the events feed must be able to
	// say whether somebody left or was removed by an admin — the caller and the
	// target are the same subject here, which is exactly what Remove refuses.
	AuditVerbMemberLeft = "members.Leave"
	// AuditVerbBillingExclusionChanged records an admin toggling a workspace's
	// Stripe billing exclusion (docs/ADR040-billing-metronome.md §7). It is
	// written directly by the control-plane internal API (not via a Base
	// authorize), so it carries no target — it is workspace-wide.
	AuditVerbBillingExclusionChanged = "billing.SetExclusion"
	AuditVerbBillingCompChanged      = "billing.SetComp"
	AuditVerbBillingGraceExtended    = "billing.ExtendGrace"
	AuditVerbBillingRecoveryForced   = "billing.ForceRecovery"
	AuditVerbBillingEnforced         = "billing.EnforceWorkspace"
	AuditVerbBillingRecovered        = "billing.RecoverWorkspace"
	// AuditVerbScopeClass records a dispatch-time operation-class refusal.
	// Allows are not written (volume). Target is the classified operation
	// name, never a bearer or request body.
	AuditVerbScopeClass = "api.ScopeClass"
	// AuditVerbGrantOAuthAccess and AuditVerbRevokeOAuthAccess are a member
	// approving an OAuth client (an MCP agent such as Claude Code) on the
	// consent page and revoking it under Connected agents (w4/m454), Render's
	// GrantOAuthAccessEvent and RevokeOAuthAccessEvent. One grant covers every
	// workspace its member belongs to, so each is recorded once in each of
	// them, by internal/oauthgrant. The operator's revoke-oauth-grant records
	// AuditVerbRevokeOAuthAccess too, once, in the ops workspace.
	AuditVerbGrantOAuthAccess  = "oauth.GrantAccess"
	AuditVerbRevokeOAuthAccess = "oauth.RevokeAccess"
	// AuditVerbLogin and AuditVerbLogout are a member signing in and out
	// (w9/m452), Render's LoginEvent and LogoutEvent, each recorded once in
	// every workspace the member belongs to by internal/signins: a sign-in
	// when bex-api first sees a new Kratos session, a sign-out when the
	// dashboard or the CLI reports one.
	AuditVerbLogin  = "auth.Login"
	AuditVerbLogout = "auth.Logout"
)

// EdgeCacheToggleVerbs are the verbs whose rows record which way they turned
// the edge cache in EdgeCacheEnabledTo: a caller's profile save (w9/m345) and
// a plan change's system toggle (w9/088). The events feed, its store queries
// and the webhook dispatcher all read them from here.
var EdgeCacheToggleVerbs = []string{AuditVerbSetCacheProfile, AuditVerbSetPlanEdgeCache}

// DatabaseAuditEffect is the closed set of successful Database mutations that
// project to Render webhook events.
type DatabaseAuditEffect int

const (
	DatabaseCreated DatabaseAuditEffect = iota
	DatabaseRestarted
	DatabaseCredentialsCreated
	DatabaseCredentialsDeleted
	DatabaseBackupStarted
	DatabasePlanChanged
	DatabaseUpdated
	// Field effects whose Render events carry no value of their own (w5/m138).
	DatabaseReadReplicasChanged
	DatabaseVersionChanged
	DatabaseIPAllowListChanged
)

var databaseAuditVerbs = map[DatabaseAuditEffect]string{
	DatabaseCreated:             AuditVerbPostgresCreated,
	DatabaseRestarted:           AuditVerbPostgresRestarted,
	DatabaseCredentialsCreated:  AuditVerbPostgresCredentialsCreated,
	DatabaseCredentialsDeleted:  AuditVerbPostgresCredentialsDeleted,
	DatabaseBackupStarted:       AuditVerbPostgresBackupStarted,
	DatabasePlanChanged:         AuditVerbPostgresPlanChanged,
	DatabaseUpdated:             AuditVerbPostgresUpdated,
	DatabaseReadReplicasChanged: AuditVerbPostgresReadReplicasChanged,
	DatabaseVersionChanged:      AuditVerbPostgresVersionChanged,
	DatabaseIPAllowListChanged:  AuditVerbPostgresIPAllowListChanged,
}

// KeyValueAuditEffect is the closed successful-write vocabulary for Key Value.
type KeyValueAuditEffect int

const (
	KeyValuePlanChanged KeyValueAuditEffect = iota
	KeyValueUpdated
	KeyValueCreated
	KeyValueIPAllowListChanged
)

var keyValueAuditVerbs = map[KeyValueAuditEffect]string{
	KeyValuePlanChanged:        AuditVerbKeyValuePlanChanged,
	KeyValueUpdated:            AuditVerbKeyValueUpdated,
	KeyValueCreated:            AuditVerbKeyValueCreated,
	KeyValueIPAllowListChanged: AuditVerbKeyValueIPAllowListChanged,
}

// WithDeferredAllowedWriteAudit keeps denied authorization attempts visible
// while deferring an allowed write event until the caller confirms its state
// mutation succeeded. Composite atomic verbs use it when their successful
// effects must be represented by more than one Render event.
func WithDeferredAllowedWriteAudit(ctx context.Context) context.Context {
	return context.WithValue(ctx, deferAllowedWriteAuditKey{}, true)
}

// DefersAllowedWriteAudit reports whether ctx defers allowed-write rows: a
// verb that records its own row once its write lands skips it when its caller
// deferred them, since that caller records the action it is part of.
func DefersAllowedWriteAudit(ctx context.Context) bool { return defersAllowedWriteAudit(ctx) }

func defersAllowedWriteAudit(ctx context.Context) bool {
	deferred, _ := ctx.Value(deferAllowedWriteAuditKey{}).(bool)
	return deferred
}

// MaintenanceURIChange is a maintenance-page change's before and after.
type MaintenanceURIChange struct{ From, To string }

// RecordMaintenanceModeEffects records the successful field-level effects of
// one atomic maintenance-mode write: uri when the page changed (Render's
// fromURI/toURI), enabledChanged when the toggle did. URI precedes enabled
// when both changed, matching the documented deterministic ordering. The fixed
// verbs keep this narrow: callers cannot inject arbitrary audit vocabulary.
func (b *Base) RecordMaintenanceModeEffects(
	ctx context.Context,
	app *appv1alpha1.App,
	uri *MaintenanceURIChange,
	enabledChanged *bool,
) {
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve maintenance resource: %v", err)
		return
	}
	target := canonicalAppTarget(app)
	if uri != nil {
		ev := b.verbAuditEvent(ctx, AuditVerbMaintenanceModeURIUpdated, resource, target)
		ev.Relation = RelCanCreate
		ev.MaintenanceURIFrom, ev.MaintenanceURITo = &uri.From, &uri.To
		b.recordAudit(ctx, ev)
	}
	if enabledChanged != nil {
		ev := b.verbAuditEvent(ctx, AuditVerbMaintenanceModeEnabled, resource, target)
		ev.Relation = RelCanCreate
		ev.MaintenanceModeTo = enabledChanged
		b.recordAudit(ctx, ev)
	}
}

// ServiceTarget is the AuditEvent.Target of a verb acting on one service — the
// dimension the audit log lacked until w3/m7 (Resource is the OpenFGA object,
// i.e. the WORKSPACE a verb was authorized against, which cannot say WHICH
// service was suspended). With it, the per-service events feed (internal/events)
// projects audit_events + deploys through the immutable service-event ownership
// index. The target is an identifier, never a configuration value.
//
// canonicalAppTarget uses the public srv- id for a managed App. Legacy and
// bare-CR targets fall back to the Kubernetes name; persisted event ownership
// is captured in the index, so later service-name reuse never rebinds history.
func ServiceTarget(identifier string) string { return "service:" + identifier }

// DatabaseTarget is ServiceTarget's sibling for a managed Postgres Database
// (AuthorizeDatabase).
func DatabaseTarget(name string) string { return "database:" + name }

// KeyValueTarget is ServiceTarget's sibling for a managed KeyValue
// (AuthorizeKeyValue).
func KeyValueTarget(name string) string { return "keyvalue:" + name }

// EnvGroupTarget is ServiceTarget's sibling for an environment group, by its
// evg- id.
func EnvGroupTarget(id string) string { return EnvGroupTargetKind + ":" + id }

// EnvGroupTargetKind is the kind SplitTarget reads out of an EnvGroupTarget.
const EnvGroupTargetKind = "envGroup"

// ProjectTarget, EnvironmentTarget, WebhookTarget and BlueprintTarget are
// EnvGroupTarget's siblings for the workspace-level resources a create, delete
// or move acts on, each by its public id, so every such row names what it
// touched (w4/m321 t011).
func ProjectTarget(id string) string { return "project:" + id }

// EnvironmentTarget: see ProjectTarget.
func EnvironmentTarget(id string) string { return "environment:" + id }

// WebhookTarget: see ProjectTarget.
func WebhookTarget(id string) string { return "webhook:" + id }

// BlueprintTarget: see ProjectTarget.
func BlueprintTarget(id string) string { return "blueprint:" + id }

// SavedSearchTarget: see ProjectTarget; a project's observability view by its
// svs- id (w3/m507).
func SavedSearchTarget(id string) string { return "savedSearch:" + id }

// SandboxTarget: see ProjectTarget; a sandbox by its sbx- id, for the
// operators' hold on its public URLs (w22/m938).
func SandboxTarget(id string) string { return "sandbox:" + id }

// APIKeyTarget: see ProjectTarget; an API key by its client id, the id its
// list answers (never its secret), for an organization's audit-log key minted
// or revoked (w2/138).
func APIKeyTarget(id string) string { return "apiKey:" + id }

// MemberTarget is the audit target of a verb acting on one workspace MEMBER
// (role change, removal). The subject is the member's identity id, stored as
// is; the audit read answers it as the member's usr- id
// (audit.resolveMemberTargets). The events feed never reads this kind (members
// have no per-service feed), so it exists for the workspace audit trail alone.
func MemberTarget(subject string) string { return "member:" + subject }

// InviteTarget is MemberTarget's sibling for a pending invite (revoke, resend,
// acceptance). Invite ids are opaque inv-… identifiers.
func InviteTarget(inviteID string) string { return "invite:" + inviteID }

// OAuthClientTargetKind is the target kind of an OAuth access grant or
// revocation (w4/m454): the client by its Hydra client_id, its client_name the
// row's TargetName.
const OAuthClientTargetKind = "oauth-client"

// OAuthClientTarget is the audit target of a member's OAuth access decision.
func OAuthClientTarget(clientID string) string { return OAuthClientTargetKind + ":" + clientID }

// OAuthGrantTargetKind is the target kind of the operator's revocation of one
// member's grant (revoke-oauth-grant): the client by its client_id, the member
// whose grant it was the row's TargetName.
const OAuthGrantTargetKind = "oauth-grant"

// OAuthGrantTarget is the audit target of the operator's revocation.
func OAuthGrantTarget(clientID string) string { return OAuthGrantTargetKind + ":" + clientID }

// OAuthAllClientsTargetKind is the target kind of a revocation that ended
// every OAuth client's access at once. It names no client, since the
// revocation covers more than Hydra lists; the operator's has the member whose
// grants they were as the row's TargetName.
const OAuthAllClientsTargetKind = "oauth-clients"

// OAuthAllClientsTarget is the audit target of that revocation.
const OAuthAllClientsTarget = OAuthAllClientsTargetKind + ":all"

// WebhookAttemptTarget identifies a manual delivery action in the workspace
// audit trail. Endpoint and attempt IDs are opaque, non-secret identifiers;
// joining both prevents an attempt ID from losing its endpoint scope without
// placing the request payload, destination URL, or idempotency key in audit
// storage.
func WebhookAttemptTarget(endpointID, attemptID string) string {
	return "webhook_attempt:" + endpointID + "/" + attemptID
}

// SplitTarget is the constructors' inverse — the one place the
// "<kind>:<name>" target format is decoded (the audit read surface keys its
// Render metadata by kind, w4/m26), kept beside the mint sites above so the
// format stays a single contract. ok is false for an empty or kindless
// target (a workspace-wide verb records none).
func SplitTarget(target string) (kind, name string, ok bool) {
	kind, name, ok = strings.Cut(target, ":")
	if !ok || kind == "" || name == "" {
		return "", "", false
	}
	return kind, name, true
}

// RecordPlanChanged records the typed from/to detail for a successful SetPlan,
// or for a Blueprint sync or deploy that changed a service's plan (w9/091),
// with ctx's caller (none for an automatic sync). Called after the write path
// confirms success; SetPlan pairs it with WithDeferredAllowedWriteAudit on the
// AuthorizeApp call. edgeCacheTo is what the change turned app's edge cache
// to, nil when it left the cache as it was (w9/088): its
// AuditVerbSetPlanEdgeCache row lands with the plan row or not at all.
func (b *Base) RecordPlanChanged(ctx context.Context, app *appv1alpha1.App, fromPlan, toPlan string, edgeCacheTo *bool) {
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve plan-change resource: %v", err)
		return
	}
	target := canonicalAppTarget(app)
	ev := b.verbAuditEvent(ctx, AuditVerbSetPlan, resource, target)
	ev.PlanFrom = &fromPlan
	ev.PlanTo = &toPlan
	if edgeCacheTo == nil {
		b.recordAudit(ctx, ev)
		return
	}
	toggle := b.verbAuditEvent(ctx, AuditVerbSetPlanEdgeCache, resource, target)
	toggle.EdgeCacheEnabledTo = edgeCacheTo
	b.recordAudits(ctx, ev, toggle)
}

// RecordScaleEffect records the typed from/to detail for a successful Scale,
// or for a Blueprint sync or deploy that changed the instance count (w9/092).
// Called after the write path confirms success; Scale pairs it with
// WithDeferredAllowedWriteAudit on the AuthorizeApp call.
func (b *Base) RecordScaleEffect(ctx context.Context, app *appv1alpha1.App, fromCount, toCount int32) {
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve scale resource: %v", err)
		return
	}
	ev := b.verbAuditEvent(ctx, AuditVerbScale, resource, canonicalAppTarget(app))
	ev.InstanceCountFrom = &fromCount
	ev.InstanceCountTo = &toCount
	b.recordAudit(ctx, ev)
}

// RecordAutoscalingChanged records the typed from/to detail for a successful
// SetAutoscaling or DeleteAutoscaling, or a Blueprint sync's or deploy's
// autoscaling change (w9/092): each side's bounds and targets. from is nil
// when the service had no settings, and Enabled false when a disable kept
// them; to is nil when autoscaling was disabled.
// Called after the write path confirms success, paired with
// WithDeferredAllowedWriteAudit on the AuthorizeApp call.
func (b *Base) RecordAutoscalingChanged(ctx context.Context, app *appv1alpha1.App, from, to *appv1alpha1.AutoscalingSpec) {
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve autoscaling resource: %v", err)
		return
	}
	verb := AuditVerbSetAutoscaling
	if to == nil {
		verb = AuditVerbDeleteAutoscaling
	}
	ev := b.verbAuditEvent(ctx, verb, resource, canonicalAppTarget(app))
	if from != nil {
		ev.AutoscalingMinFrom, ev.AutoscalingMaxFrom = &from.MinReplicas, &from.MaxReplicas
		ev.AutoscalingCPUFrom, ev.AutoscalingMemoryFrom = from.TargetCPUPercent, from.TargetMemoryPercent
		ev.AutoscalingEnabledFrom = &from.Enabled
	}
	if to != nil {
		ev.AutoscalingMinTo, ev.AutoscalingMaxTo = &to.MinReplicas, &to.MaxReplicas
		ev.AutoscalingCPUTo, ev.AutoscalingMemoryTo = to.TargetCPUPercent, to.TargetMemoryPercent
	}
	b.recordAudit(ctx, ev)
}

// Render's autoDeployTrigger values (components.schemas.autoDeployTrigger).
const (
	AutoDeployTriggerOff        = "off"
	AutoDeployTriggerCommit     = "commit"
	AutoDeployTriggerChecksPass = "checksPass"
)

// Render's AutoDeployDisabled reasons (w3/m317): a settings change, a
// rollback on any surface (w41/004), a deploy of a specific commit through
// the dashboard or a deploy hook's ref (w4/m431), or a build source's build of
// a commit behind its branch head, on every surface (w41/m2). Render's API and
// CLI service deploys keep auto-deploy on, so they write none of these.
const (
	AutoDeployReasonSettingChange = "setting_change"
	AutoDeployReasonRollback      = "rollback"
	AutoDeployReasonManualDeploy  = "manual_deploy"
)

// SetAutoDeployDisabledReason stamps why a rollback or a specific-commit deploy
// turned auto-deploy off on a (w4/m992); "" drops the stamp, as every write that
// sets auto-deploy by hand does.
func SetAutoDeployDisabledReason(a *appv1alpha1.App, reason string) {
	if reason == "" {
		delete(a.Annotations, appv1alpha1.AnnotationAutoDeployDisabledReason)
		return
	}
	if a.Annotations == nil {
		a.Annotations = map[string]string{}
	}
	a.Annotations[appv1alpha1.AnnotationAutoDeployDisabledReason] = reason
}

// AutoDeployDisabledReason is Render's server.autoDeployDisabledReason:
// rollback or manual_deploy while that switch-off stands, "" otherwise.
func AutoDeployDisabledReason(a *appv1alpha1.App) string {
	if a.Spec.AutoDeploy {
		return ""
	}
	switch r := a.Annotations[appv1alpha1.AnnotationAutoDeployDisabledReason]; r {
	case AutoDeployReasonRollback, AutoDeployReasonManualDeploy:
		return r
	}
	return ""
}

// RenderAutoDeployTrigger is Render's autoDeployTrigger for spec.autoDeploy
// and its checks gate: off, commit (a push redeploys) or checksPass (a push
// redeploys once its GitHub checks pass, w1/m181).
func RenderAutoDeployTrigger(autoDeploy bool, trigger string) string {
	switch {
	case !autoDeploy:
		return AutoDeployTriggerOff
	case trigger == AutoDeployTriggerChecksPass:
		return AutoDeployTriggerChecksPass
	default:
		return AutoDeployTriggerCommit
	}
}

// RecordAutoDeployEnabled records auto-deploy turned on, with the trigger now
// in force (Render's AutoDeployEnabled newTrigger). Called after the write
// path confirms success, paired with WithDeferredAllowedWriteAudit on the
// AuthorizeApp call.
func (b *Base) RecordAutoDeployEnabled(ctx context.Context, app *appv1alpha1.App, newTrigger string) {
	b.recordAutoDeploy(ctx, app, true, newTrigger, nil)
}

// RecordAutoDeployDisabled records auto-deploy turned off, with the trigger it
// turned off and why, one of AutoDeployReason* (Render's AutoDeployDisabled
// fromTrigger and reason). Called like RecordAutoDeployEnabled.
func (b *Base) RecordAutoDeployDisabled(ctx context.Context, app *appv1alpha1.App, fromTrigger, reason string) {
	b.recordAutoDeploy(ctx, app, false, fromTrigger, &reason)
}

func (b *Base) recordAutoDeploy(ctx context.Context, app *appv1alpha1.App, enabled bool, trigger string, reason *string) {
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve auto-deploy resource: %v", err)
		return
	}
	ev := b.verbAuditEvent(ctx, AuditVerbSetAutoDeploy, resource, canonicalAppTarget(app))
	ev.AutoDeployEnabled, ev.AutoDeployTrigger, ev.AutoDeployReason = &enabled, &trigger, reason
	b.recordAudit(ctx, ev)
}

// RecordAutoDeployTriggerChanged records a trigger change that left
// auto-deploy on (commit ⇄ checksPass), with the trigger now in force
// (w9/m449). The service feed and webhooks still read it as
// auto_deploy_enabled with that trigger, from a feed_only apps.SetAutoDeploy
// row; the workspace audit log reads Render's UpdateAutoDeployTriggerEvent
// from the apps.SetAutoDeployTrigger row beside it.
func (b *Base) RecordAutoDeployTriggerChanged(ctx context.Context, app *appv1alpha1.App, newTrigger string) {
	row, ok := b.appRows(ctx, app, "auto-deploy")
	if !ok {
		return
	}
	enabled := true
	feed := row(AuditVerbSetAutoDeploy)
	feed.AutoDeployEnabled, feed.AutoDeployTrigger, feed.FeedOnly = &enabled, &newTrigger, true
	changed := row(AuditVerbSetAutoDeployTrigger)
	changed.AutoDeployTrigger = &newTrigger
	b.recordAudits(ctx, feed, changed)
}

// appRows resolves app's workspace once and returns a builder of rows that
// name app as their target; false, logged, when the workspace cannot be
// resolved.
func (b *Base) appRows(ctx context.Context, app *appv1alpha1.App, what string) (func(verb string) AuditEvent, bool) {
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve %s resource: %v", what, err)
		return nil, false
	}
	target := canonicalAppTarget(app)
	return func(verb string) AuditEvent { return b.verbAuditEvent(ctx, verb, resource, target) }, true
}

// RecordDomainEffect records one custom-domain verb that actually changed a
// claim. The caller authorizes under WithDeferredAllowedWriteAudit, so nothing
// is written at authorize time; this is the only path that produces the row,
// and it runs after the mutation succeeded (w4/m122).
//
// The row names the domain's hostname (w4/m337), so a service with several
// domains says which one changed.
func (b *Base) RecordDomainEffect(ctx context.Context, app *appv1alpha1.App, verb, hostname string) {
	switch verb {
	case AuditVerbAddDomain, AuditVerbVerifyDomain, AuditVerbDeleteDomain:
	default:
		log.Printf("audit: refusing to record %q as a domain effect", verb)
		return
	}
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve domain resource: %v", err)
		return
	}
	ev := b.verbAuditEvent(ctx, verb, resource, canonicalAppTarget(app))
	ev.Domain = hostname
	b.recordAudit(ctx, ev)
}

// appConfigVerbs are the service-configuration verbs recorded after their write
// lands rather than at authorize time (w4/m122). Fixed vocabulary, so a caller
// cannot invent an action: RecordAppConfigChanged refuses anything not here.
var appConfigVerbs = map[string]bool{
	AuditVerbSuspend: true, AuditVerbResume: true, AuditVerbDeploysRestart: true,
	AuditVerbSetSubdomainPolicy: true, AuditVerbSetRootDir: true,
	AuditVerbSetDockerfilePath: true, AuditVerbSetDockerContext: true, AuditVerbSetPort: true,
	AuditVerbSetBuildFilter: true, AuditVerbSetCommands: true,
	AuditVerbSetSourceAndRegistryCredential: true,
	AuditVerbSetPreDeployCommand:            true, AuditVerbSetMaxShutdownDelay: true,
	AuditVerbSetHealthCheckPath: true, AuditVerbSetCronJob: true,
	AuditVerbSetNotifyOnFail: true, AuditVerbSetNotificationsToSend: true,
	AuditVerbSetPreviewNotificationsEnabled: true,
	AuditVerbSetCacheProfile:                true, AuditVerbPurgeCache: true, AuditVerbSetRuntime: true,
	AuditVerbSetPublishPath: true, AuditVerbSetRoutes: true, AuditVerbSetHeaders: true,
	AuditVerbSetIdleTTL: true, AuditVerbSetDisplayName: true,
	AuditVerbSetIPAllowList:       true,
	AuditVerbRegenerateDeployHook: true,
	AuditVerbSetEnvVars:           true, AuditVerbSetEnvVar: true, AuditVerbDeleteEnvVar: true,
	AuditVerbSeedEnvVars: true, AuditVerbPatchEnvironment: true,
	AuditVerbSetSecretFile: true, AuditVerbSetSecretFiles: true, AuditVerbDeleteSecretFile: true,
	AuditVerbLinkService: true, AuditVerbUnlinkService: true, AuditVerbLinkEnvGroup: true,
	AuditVerbJobCreate: true, AuditVerbJobCancel: true,
}

// RecordAppConfigChanged records one service-configuration verb that actually
// completed. Its callers authorize under WithDeferredAllowedWriteAudit, so a
// denial still records but an allowed write records nothing until the mutation
// succeeds — which is the whole point (w4/m122).
//
// These verbs all follow the repo's authorize-before-validate contract, so the
// type gates and range checks they enforce run AFTER authorization: setting a
// Dockerfile path on an image-backed service, a port on a static site, a
// publish path on a web service, a start command on a static site. Every one of
// those is an ordinary mistake an ordinary UI or CLI flow makes, and every one
// of them used to land in the Activity feed as an accomplished fact.
//
// Scope note: this closes the FAILED-operation half. An unchanged re-save still
// records — the verb ran, the write landed, and the resulting state does match
// what the event says, which is a materially weaker inaccuracy than an event
// for an operation that was refused. The verbs that also suppress a no-op
// (SetPlan, Scale, SetIdleTTL, SetDisplayName, the domain verbs, maintenance
// mode) compare before/after themselves, because only they know what "changed"
// means.
func (b *Base) RecordAppConfigChanged(ctx context.Context, app *appv1alpha1.App, verb string) {
	if !appConfigVerbs[verb] {
		log.Printf("audit: refusing to record %q as a service-configuration effect", verb)
		return
	}
	b.recordAppConfig(ctx, app, verb, nil)
}

// RecordAppConfigChanges is RecordAppConfigChanged for several verbs on one
// app, a Blueprint apply that changed several settings (w9/092): one
// workspace resolution, and the rows land together or not at all.
func (b *Base) RecordAppConfigChanges(ctx context.Context, app *appv1alpha1.App, verbs ...string) {
	if len(verbs) == 0 {
		return
	}
	for _, verb := range verbs {
		if !appConfigVerbs[verb] {
			log.Printf("audit: refusing to record %q as a service-configuration effect", verb)
			return
		}
	}
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve service-configuration resource: %v", err)
		return
	}
	target := canonicalAppTarget(app)
	evs := make([]AuditEvent, 0, len(verbs))
	for _, verb := range verbs {
		evs = append(evs, b.verbAuditEvent(ctx, verb, resource, target))
	}
	b.recordAudits(ctx, evs...)
}

// WithResolvedWorkspace is ctx with its acting workspace resolved once, for a
// run of recorders that would otherwise each resolve it (a Blueprint apply's
// setting changes, w9/092). Use it only for those calls: a verb that names
// another workspace on its context must resolve its own.
func (b *Base) WithResolvedWorkspace(ctx context.Context) context.Context {
	ctx, _, _ = b.resolveWorkspaceMemo(ctx)
	return ctx
}

// recordAppConfig records verb on app's service, with detail filling the
// verb's typed fields when it has any.
func (b *Base) recordAppConfig(ctx context.Context, app *appv1alpha1.App, verb string, detail func(*AuditEvent)) {
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve %s resource: %v", verb, err)
		return
	}
	ev := b.verbAuditEvent(ctx, verb, resource, canonicalAppTarget(app))
	if detail != nil {
		detail(&ev)
	}
	b.recordAudit(ctx, ev)
}

// RecordResumed is RecordAppConfigChanged for a Resume. suspender is the
// platform hold the row logs as lifted for a caller who held none
// (AuditEvent.SuspenderActor, w37/028); "" logs the caller's own hold.
func (b *Base) RecordResumed(ctx context.Context, app *appv1alpha1.App, suspender string) {
	b.recordAppConfig(ctx, app, AuditVerbResume, func(ev *AuditEvent) {
		ev.SuspenderActor = suspender
	})
}

// RecordDisplayNameChanged is RecordAppConfigChanged for a rename, naming the
// label on each side (w4/m337).
func (b *Base) RecordDisplayNameChanged(ctx context.Context, app *appv1alpha1.App, from, to string) {
	b.recordAppConfig(ctx, app, AuditVerbSetDisplayName, func(ev *AuditEvent) {
		ev.DisplayNameFrom, ev.DisplayNameTo = from, to
	})
}

// RecordCacheProfileChanged is RecordAppConfigChanged for an edge-cache profile
// save (w9/m345). enabledTo is what the save turned caching to, nil when it
// left caching on or off: such a row stays in the workspace audit log without
// becoming an event.
func (b *Base) RecordCacheProfileChanged(ctx context.Context, app *appv1alpha1.App, enabledTo *bool) {
	b.recordAppConfig(ctx, app, AuditVerbSetCacheProfile, func(ev *AuditEvent) {
		ev.EdgeCacheEnabledTo = enabledTo
	})
}

// RecordEnvGroupLinkChanged is RecordAppConfigChanged for an env-group link or
// unlink, naming the group (w4/563): the Link and Unlink controls, a group
// created with services, a Blueprint fromGroup, and a group deleted while
// linked.
//
// A build source's link or unlink records Render's build-source verbs instead
// (w9/m449): a build source has no service feed to keep envgroups.LinkService.
func (b *Base) RecordEnvGroupLinkChanged(ctx context.Context, app *appv1alpha1.App, verb, groupID, groupName string) {
	if verb != AuditVerbLinkService && verb != AuditVerbUnlinkService {
		log.Printf("audit: refusing to record %q as an env-group link", verb)
		return
	}
	if IsBuildSource(app) {
		verb = map[string]string{
			AuditVerbLinkService:   AuditVerbLinkBuildSourceEnvGroup,
			AuditVerbUnlinkService: AuditVerbUnlinkBuildSourceEnvGroup,
		}[verb]
	}
	b.recordAppConfig(ctx, app, verb, func(ev *AuditEvent) {
		ev.EnvGroupID, ev.EnvGroupName = groupID, groupName
	})
}

// EnvVarChanges is what one env var write did to a service's variables: the
// keys it added, the keys whose value it changed and the keys it removed, each
// sorted. Names only.
type EnvVarChanges struct{ Created, Updated, Deleted []string }

// DiffEnvVars is the EnvVarChanges that turned prior into next.
func DiffEnvVars(prior, next map[string]string) EnvVarChanges {
	var c EnvVarChanges
	for _, key := range SortedKeys(next) {
		old, ok := prior[key]
		switch {
		case !ok:
			c.Created = append(c.Created, key)
		case old != next[key]:
			c.Updated = append(c.Updated, key)
		}
	}
	for _, key := range SortedKeys(prior) {
		if _, ok := next[key]; !ok {
			c.Deleted = append(c.Deleted, key)
		}
	}
	return c
}

// Replaced is c for a write that puts one variable or file in place of the one
// it names: what it changed reads as created and deleted. Render's per-key PUTs
// log it so (docs/render-artifacts/audit-logs-api.md, w9-routine/100).
func (c EnvVarChanges) Replaced() EnvVarChanges {
	created, deleted := slices.Concat(c.Created, c.Updated), slices.Concat(c.Deleted, c.Updated)
	slices.Sort(created)
	slices.Sort(deleted)
	return EnvVarChanges{Created: created, Deleted: deleted}
}

// envVarRows is one Render row per kind of change, naming the variables and
// secret files of that kind; a kind nothing falls under has none.
func envVarRows(row func(verb string) AuditEvent, vars, files EnvVarChanges) []AuditEvent {
	var evs []AuditEvent
	for _, kind := range []struct {
		verb        string
		vars, files []string
	}{
		{AuditVerbCreateEnvVars, vars.Created, files.Created},
		{AuditVerbUpdateEnvVars, vars.Updated, files.Updated},
		{AuditVerbDeleteEnvVars, vars.Deleted, files.Deleted},
	} {
		if len(kind.vars) == 0 && len(kind.files) == 0 {
			continue
		}
		ev := row(kind.verb)
		ev.EnvVarKeys, ev.SecretFileNames = kind.vars, kind.files
		evs = append(evs, ev)
	}
	return evs
}

// RecordEnvGroupContents records what one completed write did to an
// environment group's variables and secret files, as Render's env var events
// on the group (w9-routine/100). The rows land together; a write that changed
// nothing records none.
func (b *Base) RecordEnvGroupContents(ctx context.Context, workspaceID, groupID, groupName string, vars, files EnvVarChanges) {
	b.recordAudits(ctx, envVarRows(func(verb string) AuditEvent {
		ev := b.verbAuditEvent(ctx, verb, WorkspaceObject(workspaceID), EnvGroupTarget(groupID))
		ev.Relation, ev.TargetName = RelCanCreate, groupName
		return ev
	}, vars, files)...)
}

// RecordEnvVarWrite records a completed env var write of app (w9/m449): verb's
// own row, which the service's activity feed reads, and one Render row per kind
// of change, CreateEnvVarsEvent, UpdateEnvVarsEvent and DeleteEnvVarsEvent,
// each naming its keys. The verb's row is feed_only, so the workspace audit
// log shows only Render's rows and a save that changed nothing shows none,
// unless filesChanged: Render documents no event for a service's secret file,
// so a save that changed one keeps its own row there too. The rows land
// together.
func (b *Base) RecordEnvVarWrite(ctx context.Context, app *appv1alpha1.App, verb string, changes EnvVarChanges, filesChanged bool) {
	if !appConfigVerbs[verb] {
		log.Printf("audit: refusing to record %q as an env var write", verb)
		return
	}
	row, ok := b.appRows(ctx, app, verb)
	if !ok {
		return
	}
	own := row(verb)
	own.FeedOnly = !filesChanged
	b.recordAudits(ctx, append([]AuditEvent{own}, envVarRows(row, changes, EnvVarChanges{})...)...)
}

// RecordServiceBuildSourceLinked records a service's build-source link change
// (w9/m449, w4/m510): one apps.LinkBuildSource row carrying the previous and
// new build source ids (empty on the absent side), read as
// UpdateServiceBuildSourceEvent by the workspace audit log and as Render's
// artifact_source_changed by the service events feed and webhooks. A no-op
// (both sides equal) records nothing.
func (b *Base) RecordServiceBuildSourceLinked(ctx context.Context, app *appv1alpha1.App, fromBuildSourceID, toBuildSourceID string) {
	if fromBuildSourceID == toBuildSourceID {
		return
	}
	row, ok := b.appRows(ctx, app, "build source link")
	if !ok {
		return
	}
	ev := row(AuditVerbLinkBuildSource)
	ev.BuildSourceFrom = fromBuildSourceID
	ev.BuildSourceTo = toBuildSourceID
	b.recordAudits(ctx, ev)
}

// AuditVerbUpdateBlueprint is a Blueprint's settings edit (apps.UpdateBlueprint
// and MCP's update_blueprint check); RecordBlueprintRepoMoved records a moved
// repository under it.
const AuditVerbUpdateBlueprint = "apps.UpdateBlueprint"

// RepoMoveCaller is the caller a followed repository rename's audit row names:
// the git webhook, which moved it on GitHub's word, as a worker's system rows
// name the worker (RecordDatabaseSystemEffect).
const RepoMoveCaller = "git-webhook"

// RecordServiceRepoMoved records that a GitHub App-signed push moved app's
// stored repository URL from one name to the other, following GitHub's rename
// or transfer of the repository (w10/m490). It is the source change it is,
// apps.SetSourceAndRegistryCredential, recorded as the system's, in the
// service's own workspace: nobody asked. The caller records it once per move
// that landed.
func (b *Base) RecordServiceRepoMoved(ctx context.Context, app *appv1alpha1.App, from, to string) {
	b.recordRepoMoved(ctx, AuditVerbSetSourceAndRegistryCredential, app.Labels[LabelTenant], canonicalAppTarget(app), from, to)
}

// RecordBlueprintRepoMoved is RecordServiceRepoMoved for a Blueprint, recorded
// as the Blueprint settings edit it is.
func (b *Base) RecordBlueprintRepoMoved(ctx context.Context, workspaceID, blueprintID, from, to string) {
	b.recordRepoMoved(ctx, AuditVerbUpdateBlueprint, workspaceID, BlueprintTarget(blueprintID), from, to)
}

// recordRepoMoved writes a followed rename's row in the resource's own
// workspace (the single workspace when it has none, store-less).
func (b *Base) recordRepoMoved(ctx context.Context, verb, workspaceID, target, from, to string) {
	resource := DefaultWorkspace
	if workspaceID != "" {
		resource = WorkspaceObject(workspaceID)
	}
	b.recordAudit(ctx, AuditEvent{Verb: verb, Resource: resource, Target: target, Outcome: AuditAllowed, At: b.Now(),
		Caller: RepoMoveCaller, CallerMethod: "internal", RepoFrom: from, RepoTo: to})
}

// RecordDiskChanged records a disk verb that completed with Render's disk
// details: the disk's id on every one (a snapshot restore's since w2/064, the
// rest since w3/m317), the size it was created with or resized to (sizeGB /
// toSizeGB) and a resize's size before it (fromSizeGB). The disk verbs pair it
// with WithDeferredAllowedWriteAudit on the authorize call; a Blueprint sync or
// deploy that adds or changes a disk records AddDisk or UpdateDisk once its
// row lands (w9/092).
func (b *Base) RecordDiskChanged(ctx context.Context, app *appv1alpha1.App, verb, diskID string, fromGB, toGB *int32) {
	b.recordDiskAudit(ctx, app, verb, diskID, fromGB, toGB, nil)
}

// RecordDiskSnapshotRestored records an accepted disk snapshot restore with
// the restored disk's id and the snapshot's UTC creation timestamp (Render's
// disk_snapshot_restored details.snapshotCreatedAt, w33/m753).
func (b *Base) RecordDiskSnapshotRestored(ctx context.Context, app *appv1alpha1.App, diskID string, snapshotCreatedAt *time.Time) {
	b.recordDiskAudit(ctx, app, AuditVerbRestoreDiskSnapshot, diskID, nil, nil, snapshotCreatedAt)
}

func (b *Base) recordDiskAudit(ctx context.Context, app *appv1alpha1.App, verb, diskID string, fromGB, toGB *int32, snapshotCreatedAt *time.Time) {
	switch verb {
	case AuditVerbAddDisk, AuditVerbUpdateDisk, AuditVerbDeleteDisk, AuditVerbRestoreDiskSnapshot:
	default:
		log.Printf("audit: refusing to record %q as a disk effect", verb)
		return
	}
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve %s resource: %v", verb, err)
		return
	}
	ev := b.verbAuditEvent(ctx, verb, resource, canonicalAppTarget(app))
	ev.DiskID, ev.DiskSizeFromGB, ev.DiskSizeGB = diskID, fromGB, toGB
	ev.DiskSnapshotCreatedAt = snapshotCreatedAt
	b.recordAudit(ctx, ev)
}

// ServiceMove is one service's before/after project/environment placement —
// the typed detail of a RecordServiceMoved row. Fields are public prj-/env-
// ids; nil = no placement on that side, so assign, move, and unassign are all
// the same shape.
type ServiceMove struct {
	ProjectFrom     *string
	ProjectTo       *string
	EnvironmentFrom *string
	EnvironmentTo   *string
}

// ServicePlacementChange pairs a moved service's identity with its placement
// diff — what the store's bulk SetServices replacements report for every
// service whose placement actually changed (w6/m134). ServiceID is the public
// srv- id; ServiceName the store row's app name, which the funnels' k8s-side
// fan-outs key on. Defined here, not in store, so the projects and
// environments funnels and the recording seam below share one shape.
type ServicePlacementChange struct {
	ServiceID   string
	ServiceName string
	ServiceMove
}

// EnvironmentExitGuard authorizes taking resources out of the named
// environments: each one asks what its access settings ask of a move
// (EnvironmentAccess.Gate), which for a protected one is its workspace's fresh
// can_manage (w4/m232, w6/m1175). An ExitGuardLoader builds it with every read
// already done, so a writer may call it inside its own transaction, after its
// rows are locked and before commit, with no second connection or network call;
// an error rolls the write back.
type EnvironmentExitGuard func(environmentIDs ...string) error

// ExitGuardLoader builds workspaceID's EnvironmentExitGuard. The environments
// feature implements it; every placement writer loads a guard before its write
// and calls it with the environments the write leaves, whichever verb or
// resource names the move (w4/m232).
type ExitGuardLoader func(ctx context.Context, workspaceID string) (EnvironmentExitGuard, error)

// Load is l's guard for workspaceID, or one that allows every exit when no
// loader is wired: without the environments feature there is no environment to
// leave.
func (l ExitGuardLoader) Load(ctx context.Context, workspaceID string) (EnvironmentExitGuard, error) {
	if l == nil {
		return func(...string) error { return nil }, nil
	}
	return l(ctx, workspaceID)
}

// LeftEnvironments is every environment a placement diff takes a service out
// of: an EnvironmentFrom whose service ends anywhere else (another
// environment, or none).
func LeftEnvironments(changes []ServicePlacementChange) []string {
	var left []string
	for _, c := range changes {
		if c.EnvironmentFrom == nil || *c.EnvironmentFrom == "" {
			continue
		}
		if c.EnvironmentTo != nil && *c.EnvironmentTo == *c.EnvironmentFrom {
			continue
		}
		left = append(left, *c.EnvironmentFrom)
	}
	return left
}

// RecordServiceMoves records one typed move row per placement change from a
// successful bulk membership replacement (w6/m134). Each service's App CR is
// resolved read-only (recording no extra audit rows) so the audit target is
// spelled exactly as every other row of that service's feed; a change whose
// CR is missing (hand-applied, or concurrently deleted) is skipped, mirroring
// the funnels' own stale-name tolerance.
func (b *Base) RecordServiceMoves(ctx context.Context, verb string, changes []ServicePlacementChange) {
	if b.Client == nil || len(changes) == 0 {
		return
	}
	// One workspace resolution for the whole loop: GetApp and RecordServiceMoved
	// (via resourceWorkspace) both resolve the acting workspace, and resolution
	// is ctx-dependent only — memoizing it here is the same hoist AuthorizeApp's
	// candidate loops apply (w4/m30).
	ctx, _, _ = b.resolveWorkspaceMemo(ctx)
	for _, c := range changes {
		app, err := b.GetApp(ctx, RelCanView, c.ServiceID)
		if err != nil {
			log.Printf("audit: resolve moved service %s: %v", c.ServiceID, err)
			continue
		}
		b.RecordServiceMoved(ctx, verb, app, c.ServiceMove)
	}
}

// RecordServiceMoved records the typed placement detail for one service whose
// project/environment membership changed in a successful bulk SetServices
// replacement (w6/m134). verb is one of the two fixed move verbs. Called once
// per service whose placement actually changed, after the authoritative store
// write succeeds — paired with the funnels' diff so no-op and failed writes
// record none, exactly like RecordPlanChanged's deferred-success discipline.
// A Blueprint regroup of an existing service records it the same way, with
// the move its row write reports (w9/093).
func (b *Base) RecordServiceMoved(ctx context.Context, verb string, app *appv1alpha1.App, move ServiceMove) {
	resource, err := b.resourceWorkspace(ctx, app.Labels)
	if err != nil {
		log.Printf("audit: resolve service-move resource: %v", err)
		return
	}
	ev := b.verbAuditEvent(ctx, verb, resource, canonicalAppTarget(app))
	ev.ProjectFrom = move.ProjectFrom
	ev.ProjectTo = move.ProjectTo
	ev.EnvironmentFrom = move.EnvironmentFrom
	ev.EnvironmentTo = move.EnvironmentTo
	b.recordAudit(ctx, ev)
}

// RecordMemberInvited records a successful workspace invite with its typed
// role detail (w1/m33). Recorded only after the invite row is written — paired
// with WithDeferredAllowedWriteAudit on the verb's authorize, because the
// invite id (the target) does not exist at authorize time. TargetName carries
// the invited email: the invite's human identifier, shown to the same
// manage-tier audience the pending-invites list already shows it to.
func (b *Base) RecordMemberInvited(ctx context.Context, workspaceID, inviteID, email, role string) {
	ev := b.verbAuditEvent(ctx, AuditVerbMemberInvited, WorkspaceObject(workspaceID), InviteTarget(inviteID))
	ev.TargetName = email
	ev.RoleTo = &role
	b.recordAudit(ctx, ev)
}

// RecordMemberRoleChanged records a successful member role change with the
// typed old→new pair, exactly like apps' RecordPlanChanged. Paired with
// WithDeferredAllowedWriteAudit on the verb's authorize so a refused change
// (plan-gated role, last admin) leaves only the denial/attempt trail.
func (b *Base) RecordMemberRoleChanged(ctx context.Context, workspaceID, subject, fromRole, toRole string) {
	ev := b.verbAuditEvent(ctx, AuditVerbMemberRoleChanged, WorkspaceObject(workspaceID), MemberTarget(subject))
	ev.RoleFrom = &fromRole
	ev.RoleTo = &toRole
	b.recordAudit(ctx, ev)
}

// RecordMemberRemoved records a successful removal together with how many of
// the member's API keys it revoked (w2/m163). Paired with
// WithDeferredAllowedWriteAudit on the verb's authorize, because the count is
// not known until the disposal has actually run — a refused or failed removal
// must not claim it revoked anything.
func (b *Base) RecordMemberRemoved(ctx context.Context, workspaceID, subject string, revokedKeys int) {
	ev := b.verbAuditEvent(ctx, AuditVerbMemberRemoved, WorkspaceObject(workspaceID), MemberTarget(subject))
	count := int32(revokedKeys)
	ev.RevokedKeyCount = &count
	b.recordAudit(ctx, ev)
}

// RecordMemberLeft records a member leaving a workspace themselves, with how
// many of their own API keys in that workspace the leave revoked (the same
// disposal Remove performs). Paired with WithDeferredAllowedWriteAudit for the
// same reason: the count is not known until the disposal has run.
func (b *Base) RecordMemberLeft(ctx context.Context, workspaceID, subject string, revokedKeys int) {
	ev := b.verbAuditEvent(ctx, AuditVerbMemberLeft, WorkspaceObject(workspaceID), MemberTarget(subject))
	count := int32(revokedKeys)
	ev.RevokedKeyCount = &count
	b.recordAudit(ctx, ev)
}

// RecordInviteAccepted writes the members.AcceptInvite audit event through
// sink — a package-level recorder (rather than only a Base helper) because one
// of its two callers is the auth gate's login-time email-match redemption
// (internal/api/tenancy.go), which has no feature Base. The caller identity is
// the ACCEPTING one — the invited teammate joining, not an admin acting on
// them.
func RecordInviteAccepted(ctx context.Context, sink AuditSink, at time.Time, workspaceID, inviteID, email, role, callerSubject, callerMethod string) {
	RecordAuditEvent(ctx, sink, AuditEvent{
		Caller:       callerSubject,
		CallerMethod: callerMethod,
		Verb:         AuditVerbInviteAccepted,
		Resource:     WorkspaceObject(workspaceID),
		Target:       InviteTarget(inviteID),
		TargetName:   email,
		Outcome:      AuditAllowed,
		At:           at,
		RoleTo:       &role,
	})
}

// RecordAllowedWrite writes the one allowed row of a verb whose authorizations
// ran under WithDeferredAllowedWriteAudit, once its write has landed: a verb
// that authorizes more than once, or whose write can still be refused after
// authorization (a delete of an environment that is not empty), then records
// one row per action and none for an action that did not happen (w4/m321).
// target and targetName name the resource the action created, deleted or
// changed, once it exists; both are "" for a workspace-wide verb.
func (b *Base) RecordAllowedWrite(ctx context.Context, verb, relation, workspaceID, target, targetName string) {
	ev := b.verbAuditEvent(ctx, verb, WorkspaceObject(workspaceID), target)
	ev.Relation, ev.TargetName = relation, targetName
	b.recordAudit(ctx, ev)
}

// RecordRefusedWrite writes the refused row of a workspace-wide verb that
// decided its caller through HoldsFresh, which records nothing: one done
// without a credential of theirs, as a stored identity (an avatar upload). ctx
// carries that identity, and the row names it only when the workspace's log may
// (withholdOutsider), as an authorization's own refusal does.
func (b *Base) RecordRefusedWrite(ctx context.Context, verb, relation, workspaceID string) {
	b.emit(ctx, verb, relation, WorkspaceObject(workspaceID), "", ErrForbidden)
}

// RecordEphemeralShellCreated writes AuditVerbCreateEphemeralShell's row once
// the instance runs, in the service's workspace: the service by its srv- id
// and, as Render's metadata.instance, the instance (`<shellId>.<serviceId>`)
// the connection's StartShellEvent names. Its gate is can_view_sensitive, a
// read relation whose allowed row authorization never writes.
func (b *Base) RecordEphemeralShellCreated(ctx context.Context, workspaceID, serviceID, instance string) {
	ev := b.verbAuditEvent(ctx, AuditVerbCreateEphemeralShell, WorkspaceObject(workspaceID), ServiceTarget(serviceID))
	ev.Relation, ev.InstanceID = RelCanViewSensitive, instance
	b.recordAudit(ctx, ev)
}

func (b *Base) RecordOverlappingDeployPolicy(ctx context.Context, workspaceID, policy string) {
	ev := b.verbAuditEvent(ctx, AuditVerbSetOverlappingDeployPolicy, WorkspaceObject(workspaceID), "")
	ev.Relation = RelCanManage
	ev.OverlappingDeployPolicy = policy
	b.recordAudit(ctx, ev)
}

// RecordSecretsViewed records one successful read that returned secret values
// or a bearer download URL (AuditVerbViewEnvVarValues, AuditVerbViewConnectionInfo,
// AuditVerbDownloadDatabaseBackup) of target, in the workspace that owns it: one
// row per request, never one per value or URL, and only once the read has
// succeeded. A denied read is already its authorization's row. verb must be one of
// auditedViews (audit_object.go), the closed set of reads that record a success.
func (b *Base) RecordSecretsViewed(ctx context.Context, verb, workspaceID, target, targetName string) {
	b.recordView(ctx, verb, workspaceID, target, targetName)
}

// RecordDatabaseEffect records one successful, sourceable managed-Postgres
// effect for the outbound-webhook feed. Callers pair it with
// WithDeferredAllowedWriteAudit so failed validation/writes never emit.
func (b *Base) RecordDatabaseEffect(ctx context.Context, d *appv1alpha1.Database, effect DatabaseAuditEffect) {
	if effect == DatabaseCreated {
		b.RecordServiceCreated(ctx, d.Labels[LabelTenant])
		b.ObserveProductActivity(ctx, ProductActivity{WorkspaceID: d.Labels[LabelTenant], ResourceID: d.Name, ResourceType: "postgres", EventType: "created"})
	}
	ev, ok := b.databaseEffectEvent(ctx, d, effect)
	if !ok {
		return
	}
	b.recordAudit(ctx, ev)
}

// RecordDatabaseSystemEffect records a Postgres change bex-api made on its
// own, with no caller identity — the free-expiry sweeper's stages (w8/m126).
// caller names the worker, as the billing worker's rows do.
func (b *Base) RecordDatabaseSystemEffect(ctx context.Context, d *appv1alpha1.Database, verb, caller string) {
	ev, ok := b.databaseAuditEvent(WithActingTenant(ctx, d.Labels[LabelTenant]), d, verb)
	if !ok {
		return
	}
	ev.Caller, ev.CallerMethod = caller, "internal"
	b.recordAudit(ctx, ev)
}

// The operators' hold on a workspace's public sandbox URLs (w22/m938,
// docs/runbooks/sandbox-port-abuse.md). Render has no such event, so the
// workspace's audit log shows the verb as it is.
const (
	AuditVerbHoldSandboxPorts    = "sandbox.HoldPublicURLs"
	AuditVerbReleaseSandboxPorts = "sandbox.ReleasePublicURLs"
)

// RecordWorkspaceSystemEffect records a change bex's operators made in a
// workspace through a control-plane verb, with no caller identity: caller
// names who acted, as RecordDatabaseSystemEffect's rows do. target is "" for
// the whole workspace.
func (b *Base) RecordWorkspaceSystemEffect(ctx context.Context, workspaceID, verb, target, caller string) {
	b.recordAudit(ctx, AuditEvent{Caller: caller, CallerMethod: "internal", Verb: verb,
		Resource: WorkspaceObject(workspaceID), Target: target, Outcome: AuditAllowed, At: b.Now()})
}

// RecordDatabasePlanChanged records a successful managed-Postgres SetPlan with
// the typed from/to plan pair, exactly like apps' RecordPlanChanged. Following
// that precedent it is recorded even when fromPlan == toPlan: the verb names
// the call the caller actually made, and the equal pair states truthfully that
// nothing changed — never the generic Update* verb of a call they didn't make.
func (b *Base) RecordDatabasePlanChanged(ctx context.Context, d *appv1alpha1.Database, fromPlan, toPlan string) {
	ev, ok := b.databaseEffectEvent(ctx, d, DatabasePlanChanged)
	if !ok {
		return
	}
	ev.PlanFrom = &fromPlan
	ev.PlanTo = &toPlan
	b.recordAudit(ctx, ev)
}

// RecordDatabaseHighAvailabilityChanged records a successful managed-Postgres
// high-availability toggle with the value it was set TO. Recorded only after
// the CR patch succeeds, and only when the field actually changed, so an
// idempotent PATCH emits nothing and the value before is always the opposite:
// Retrieve event renders Render's fromStatus/toStatus pair from it (w4/m379).
func (b *Base) RecordDatabaseHighAvailabilityChanged(ctx context.Context, d *appv1alpha1.Database, enabled bool) {
	ev, ok := b.databaseAuditEvent(ctx, d, AuditVerbPostgresHAChanged)
	if !ok {
		return
	}
	ev.HighAvailabilityEnabled = &enabled
	b.recordAudit(ctx, ev)
}

// RecordDatabaseConnectionPoolChanged is the pooler sibling of
// RecordDatabaseHighAvailabilityChanged — Render's
// postgres_connection_pool_enabled_changed.
func (b *Base) RecordDatabaseConnectionPoolChanged(ctx context.Context, d *appv1alpha1.Database, enabled bool) {
	ev, ok := b.databaseAuditEvent(ctx, d, AuditVerbPostgresPoolerChanged)
	if !ok {
		return
	}
	ev.ConnectionPoolEnabled = &enabled
	b.recordAudit(ctx, ev)
}

// RecordDatabaseDiskAutoscalingChanged is the disk-autoscaling sibling of
// RecordDatabaseConnectionPoolChanged — Render's
// postgres_disk_autoscaling_enabled_changed (w37/m1014).
func (b *Base) RecordDatabaseDiskAutoscalingChanged(ctx context.Context, d *appv1alpha1.Database, enabled bool) {
	ev, ok := b.databaseAuditEvent(ctx, d, AuditVerbPostgresDiskAutoscalingChanged)
	if !ok {
		return
	}
	ev.DiskAutoscalingEnabled = &enabled
	b.recordAudit(ctx, ev)
}

// RecordDatabaseBackupStarted records a successful logical export request
// (postgres.CreateExport) with its exp-... export id so observed completion
// and failure facts can attribute the backup back to its starter (w37/m1114).
func (b *Base) RecordDatabaseBackupStarted(ctx context.Context, d *appv1alpha1.Database, exportID string) {
	ev, ok := b.databaseEffectEvent(ctx, d, DatabaseBackupStarted)
	if !ok {
		return
	}
	ev.ExportID = exportID
	b.recordAudit(ctx, ev)
}

// RecordDatabaseDiskSizeChanged records a successful managed-Postgres storage
// resize with the size before and after it, in GB — Render's
// postgres_disk_size_changed fromDiskSize/toDiskSize (w4/m379).
func (b *Base) RecordDatabaseDiskSizeChanged(ctx context.Context, d *appv1alpha1.Database, fromGB, toGB int32) {
	ev, ok := b.databaseAuditEvent(ctx, d, AuditVerbPostgresDiskSizeChanged)
	if !ok {
		return
	}
	ev.DiskSizeFromGB, ev.DiskSizeGB = &fromGB, &toGB
	b.recordAudit(ctx, ev)
}

// RecordDatabaseReadReplicasChanged records a successful managed-Postgres
// read-replica change with the replica count before and after it — Render's
// postgres_read_replicas_changed fromReplicas/toReplicas (w4/m379).
func (b *Base) RecordDatabaseReadReplicasChanged(ctx context.Context, d *appv1alpha1.Database, from, to int32) {
	ev, ok := b.databaseEffectEvent(ctx, d, DatabaseReadReplicasChanged)
	if !ok {
		return
	}
	ev.ReadReplicasFrom, ev.ReadReplicasTo = &from, &to
	b.recordAudit(ctx, ev)
}

// RecordKeyValueConfigChanged records a successful Key Value persistence-
// setting change — the write the operator converges by rewriting the Valkey
// server args, which rolls the StatefulSet's single pod (Render's
// key_value_config_restart). Both the persistence mode and the eviction policy
// are recorded, not only the changed one: the event states the configuration
// the instance restarted INTO.
// Empty values (never configured, so the server default applies) stay nil.
func (b *Base) RecordKeyValueConfigChanged(ctx context.Context, kv *appv1alpha1.KeyValue, maxmemoryPolicy, persistenceMode string) {
	ev, ok := b.keyValueAuditEvent(ctx, kv, AuditVerbKeyValueConfigChanged)
	if !ok {
		return
	}
	if maxmemoryPolicy != "" {
		ev.MaxmemoryPolicy = &maxmemoryPolicy
	}
	if persistenceMode != "" {
		ev.PersistenceMode = &persistenceMode
	}
	b.recordAudit(ctx, ev)
}

func (b *Base) databaseEffectEvent(ctx context.Context, d *appv1alpha1.Database, effect DatabaseAuditEffect) (AuditEvent, bool) {
	verb, ok := databaseAuditVerbs[effect]
	if !ok {
		log.Printf("audit: unknown database effect %d", effect)
		return AuditEvent{}, false
	}
	return b.databaseAuditEvent(ctx, d, verb)
}

// databaseAuditEvent builds the workspace-resolved, dpg-targeted skeleton every
// managed-Postgres effect row shares — the enumerated effects above and the
// field-level configuration verbs alike.
func (b *Base) databaseAuditEvent(ctx context.Context, d *appv1alpha1.Database, verb string) (AuditEvent, bool) {
	resource, err := b.resourceWorkspace(ctx, d.Labels)
	if err != nil {
		log.Printf("audit: resolve database-effect resource: %v", err)
		return AuditEvent{}, false
	}
	ev := b.verbAuditEvent(ctx, verb, resource, DatabaseTarget(d.Name))
	ev.TargetName = d.Spec.Name
	return ev, true
}

// RecordKeyValueEffect records a successful Key Value mutation. Plan changes
// project to Render's plan_changed webhook; the generic update effect preserves
// the ordinary audit row when a deferred PATCH changes other fields only.
// KeyValueCreated is audit-only by design — Render publishes no Key Value
// create event type, and bex does not invent names for lifecycle writes it
// documents as unsupported (docs/render-artifacts/datastore-webhook-events.md),
// so it is deliberately absent from eventvocab.DatastoreAuditTypes.
func (b *Base) RecordKeyValueEffect(ctx context.Context, kv *appv1alpha1.KeyValue, effect KeyValueAuditEffect) {
	if effect == KeyValueCreated {
		b.RecordServiceCreated(ctx, kv.Labels[LabelTenant])
		b.ObserveProductActivity(ctx, ProductActivity{WorkspaceID: kv.Labels[LabelTenant], ResourceID: kv.Name, ResourceType: "keyvalue", EventType: "created"})
	}
	ev, ok := b.keyValueEffectEvent(ctx, kv, effect)
	if !ok {
		return
	}
	b.recordAudit(ctx, ev)
}

// RecordKeyValuePlanChanged records a successful Key Value SetPlan with the
// typed from/to plan pair — the keyvalue mirror of RecordDatabasePlanChanged
// (see there for the recorded-even-when-idempotent rationale).
func (b *Base) RecordKeyValuePlanChanged(ctx context.Context, kv *appv1alpha1.KeyValue, fromPlan, toPlan string) {
	ev, ok := b.keyValueEffectEvent(ctx, kv, KeyValuePlanChanged)
	if !ok {
		return
	}
	ev.PlanFrom = &fromPlan
	ev.PlanTo = &toPlan
	b.recordAudit(ctx, ev)
}

func (b *Base) keyValueEffectEvent(ctx context.Context, kv *appv1alpha1.KeyValue, effect KeyValueAuditEffect) (AuditEvent, bool) {
	verb, ok := keyValueAuditVerbs[effect]
	if !ok {
		log.Printf("audit: unknown key-value effect %d", effect)
		return AuditEvent{}, false
	}
	return b.keyValueAuditEvent(ctx, kv, verb)
}

// keyValueAuditEvent is databaseAuditEvent's Key Value twin.
func (b *Base) keyValueAuditEvent(ctx context.Context, kv *appv1alpha1.KeyValue, verb string) (AuditEvent, bool) {
	resource, err := b.resourceWorkspace(ctx, kv.Labels)
	if err != nil {
		log.Printf("audit: resolve key-value plan-change resource: %v", err)
		return AuditEvent{}, false
	}
	ev := b.verbAuditEvent(ctx, verb, resource, KeyValueTarget(kv.Name))
	ev.TargetName = kv.Spec.Name
	return ev, true
}

// verbAuditEvent builds a pre-populated AuditEvent for a deferred allowed-write
// record. The verb and resource come from the caller (they cannot be derived
// from the call stack inside a recording helper); the identity comes from ctx.
func (b *Base) verbAuditEvent(ctx context.Context, verb, resource, target string) AuditEvent {
	ev := AuditEvent{Verb: verb, Resource: resource, Target: target, Outcome: AuditAllowed, At: b.Now()}
	if id, ok := IdentityFrom(ctx); ok {
		ev.Caller, ev.CallerMethod = id.AuditActor(), id.CallerMethod()
		id.AttachOAuthProvenance(&ev)
	}
	return ev
}

// AuditSink persists audit events. Base.emit bounds every call to
// auditRecordTimeout and always swallows a Record error (logged, never
// returned) — a sink outage adds at most that much latency to the verb it's
// recording, never fails or indefinitely stalls it.
type AuditSink interface {
	Record(ctx context.Context, ev AuditEvent) error
}

// AuditBatchSink is an AuditSink that writes several rows all or none
// (*store.PGStore, in one transaction). Rows that record one fact, a plan
// change and the edge-cache toggle it caused, go through it so neither lands
// alone; a sink without it (the in-memory test sinks) gets them one by one.
type AuditBatchSink interface {
	AuditSink
	RecordAll(ctx context.Context, evs []AuditEvent) error
}

// auditRecordTimeout bounds Base.emit's sink call, and the membership read a
// refusal makes before it (belongsTo): recording must never indefinitely block
// the verb path it's instrumenting (a stalled sink adds at most this much
// latency, not an unbounded stall). Short relative to
// apikeys.Service.TouchAPIKey's fully-detached 10s fire-and-forget — this call
// is still synchronous on the verb's own path, so it stays tight.
const auditRecordTimeout = 2 * time.Second

// maxFallbackCandidateAudits caps how many rejected name-collision candidates
// AuthorizeApp's LabelServiceName fallback loop individually audits on one
// request (w4/015). Legitimate collisions (a handful of tenants naming a
// service "web") keep one row per candidate — each genuinely a distinct
// authorization decision — while a probe against a pathologically common name
// can no longer serialize an unbounded run of synchronous audit writes
// (auditRecordTimeout each) nor amplify one denied request into hundreds of
// audit_events inserts; denials past the cap are still fully checked, and one
// aggregate row against the CALLER's workspace records that the probe
// continued past the individually-audited candidates. Worst-case added
// latency on the denial path: (maxFallbackCandidateAudits+1) *
// auditRecordTimeout, and as much again for the membership reads.
const maxFallbackCandidateAudits = 3

// noopAuditSink is the store-less default: recording is a no-op, the same
// degrade-by-omission every other store-backed feature uses.
type noopAuditSink struct{}

func (noopAuditSink) Record(context.Context, AuditEvent) error { return nil }

// NoopAuditSink is Base's effective sink when Audit is nil.
var NoopAuditSink AuditSink = noopAuditSink{}

// writeRelations are the Rel… constants that gate a mutation. These emit an
// audit event on every call, allowed or denied, except a readVerbs verb's or a
// deferred verb's allowed call (WithDeferredAllowedWriteAudit).
var writeRelations = map[string]bool{
	RelCanOperate:       true,
	RelCanCreate:        true,
	RelCanManageKeys:    true,
	RelCanManageSSHKeys: true,
	RelCanManage:        true,
	RelCanManageBilling: true,
	RelCanJoin:          true,
	RelCanJoinAsAdmin:   true,
}

// freshRelations are the relations every gate decides uncached
// (checkAuthzFresh): each write relation, and the two reads whose answer is a
// secret or a bill. A member removed or demoted on one replica loses those at
// once on every replica, instead of up to PositiveTTL later (ADR064 §5,
// w22/m1213). The other reads keep the positive cache. Kept apart from
// writeRelations because that set also decides which allowed checks are
// audited, and an allowed read still writes no row.
var freshRelations = func() map[string]bool {
	fresh := map[string]bool{RelCanViewSensitive: true, RelCanViewBilling: true}
	for relation := range writeRelations {
		fresh[relation] = true
	}
	return fresh
}()

// readVerbs are the verbs a write relation gates that change nothing: admin
// and operator reads (the audit log itself, invites, keys, agent sessions).
// The billing reads left this list in w9/m620: can_view_billing is a read
// relation, so its allowed reads go unrecorded by that rule. Like a read relation they record their denials only
// (w4/m321): Render's audit log records actions, and in one workspace's day
// these reads were 392 of 861 rows, every page of the log writing another.
// Names are callerVerb's; TestReadVerbsNameServiceMethods keeps them real,
// and api's audit verb sweeps fail a read left off the list.
// Being here changes only what is recorded, never what a token reaches: an
// OAuth token needs the scope of the verb's relation (checkCapability).
// Verbs that also write (apps.PlanBlueprint persists its plan, a turn ticket
// is a live credential) are not here.
var readVerbs = map[string]bool{
	"registrycreds.ServicesForRegistryCredential":    true,
	"registrycreds.ValidateRegistryCredentialUpdate": true,
	"audit.List":                         true,
	"audit.ListOrganization":             true,
	"members.ListOrganizationInvites":    true,
	"members.ListInvites":                true,
	"apikeys.ListAPIKeys":                true,
	"apikeys.ListAccountAPIKeys":         true,
	"apikeys.ListOrganizationAPITokens":  true, // w1/m657: an Owner's read on can_manage
	"apikeys.PermissionCatalog":          true,
	"sshkeys.List":                       true,
	"workspaces.WorkspaceCreationPolicy": true,
	// w37/m947: reading a creation attempt (Query.workspaceCreationAttempt,
	// polled while its payment setup is pending). The creation's rows are
	// Prepare's and Finalize's.
	"workspaces.ResumeWorkspaceCreation": true,
	"workspaces.PlanChangeBlockers":      true, // w3/m708: the plan page's blockers
	"workspaces.PlanChangeEffects":       true, // w3/165: the downgrade confirmation's effects
	// The login-requirement previews and the members who miss one: Admin and
	// Owner reads on can_manage.
	"workspaces.LoginRequirementImpact":             true,
	"workspaces.OrganizationLoginRequirementImpact": true,
	"workspaces.EnforcedLoginCheck":                 true,
	"workspaces.NonCompliantMembers":                true,
	"github.GetClaimSelection":                      true,
	"github.ListRepos":                              true,
	"github.ListBranches":                           true,
	"github.BranchesNamed":                          true,
	"github.ProbeRepoTree":                          true,
	"github.DetectRepoRuntime":                      true,
	"apps.NameAvailable":                            true,
	"agentsessions.Capabilities":                    true,
	"agentsessions.List":                            true,
	"agentsessions.Get":                             true,
	"agentsessions.QueuedMessages":                  true,
	"agentsessions.Wait":                            true,
	"agentsessions.Transcript":                      true,
	"agentsessions.ToolOutput":                      true,
	"agentsessions.ModelCost":                       true,
	"agentsessions.Tree":                            true,
	"agentsessions.ListAttachments":                 true,
	"agentsessions.GetAttachment":                   true,
	"agentsessions.AttachmentURL":                   true,
	"agentsessions.AttachmentInline":                true,
	"agentsessions.AgentSkills":                     true,
	"agentsessions.AgentSkill":                      true,
	"agentsessions.AgentSkillVersions":              true,
	"agentsessions.AgentSkillVersion":               true,
	"agentsessions.AgentSecrets":                    true,
	"agentsessions.AgentAutomations":                true,
	"agentsessions.AgentAutomation":                 true,
	"agentsessions.AgentAutomationRuns":             true,
	// The Repository environments card's reads (w4/683): Workspace Settings
	// and the card's 10 s build poll would otherwise write a row per visit.
	"agentsessions.RepoEnvironments":      true,
	"agentsessions.RepoEnvironmentBuilds": true,
	"agentsessions.RepoEnvironmentBuild":  true,
}

// readRelations are the Rel… constants that gate a read. A successful read
// stays unrecorded (volume-prohibitive — every list/get/metrics call would
// double audit_events' write rate) except the views of auditedViews, which a
// verb records itself once the read succeeded (RecordSecretsViewed,
// RecordObjectViewed), never through this rule; a DENIED read is a security-relevant
// event (someone probed a resource they can't see) and is recorded exactly
// like a denied write (w4/m20/t001, closing the deliberate w4/m10 cut noted
// in docs/ADR006-bex-api.md § Audit log). No entry-point split: Authorize,
// AuthorizeTarget/AuthorizeApp-family and AuthorizeOn all funnel through
// authorizeAndAudit, so a denied AuthorizeOn-style workspace-wide read check
// records exactly like a denied resource-scoped one — Target is simply
// whatever the entry point already passes (empty for workspace-wide, the
// resource name for AuthorizeApp/AuthorizeDatabase/AuthorizeKeyValue), the
// same split write-verb recording already uses.
var readRelations = map[string]bool{
	RelCanView:          true,
	RelCanViewLogs:      true,
	RelCanViewSensitive: true,
	RelCanViewBilling:   true,
	RelCanViewActivity:  true,
}

// auditsDenial reports whether a DENIED check of relation records an audit
// event — the one predicate authorizeAndRecord and AuthorizeApp's aggregate
// fallback row both consult, so the aggregate row can't silently drift from
// the per-candidate rows when a relation class changes.
func auditsDenial(relation string) bool {
	return writeRelations[relation] || readRelations[relation]
}

// receiverRE strips a method's pointer-receiver type (e.g. "(*Service).") out
// of its runtime-reported name, so "apps.(*Service).Suspend" reads as
// "apps.Suspend" — a short, greppable verb.
var receiverRE = regexp.MustCompile(`\(\*?\w+\)\.`)

// verbFrameSkip is the runtime.Caller depth from inside callerVerb up to the
// verb method that called Authorize/AuthorizeTarget/AuthorizeOn: 0 is
// callerVerb's own frame, 1 is the entry point (callerVerb's direct caller), 2
// is the verb that called it — AGENTS.md's "every verb starts with s.Authorize"
// invariant is what makes this constant, not a per-call guess.
//
// Named so every entry point in base.go cannot drift to different skip
// counts — and note this is why each of them calls callerVerb(verbFrameSkip)
// itself rather than delegating to a sibling: one entry point implemented in
// terms of another would add a frame, silently rename every recorded verb to
// "Base.Authorize…", and (since w3/m7 keys the events feed off the verb name)
// empty every service's activity feed without failing anything.
const verbFrameSkip = 2

// helperWalkLimit bounds how many unexported-helper frames callerVerb walks
// past looking for the exported verb — deeper than any real helper chain
// (setSuspended → writeThroughStore is 2), small enough that a pathological
// stack can't make every authorize call crawl it.
const helperWalkLimit = 8

// callerVerb resolves the short "<package>.<Method>" name of the verb that
// called into an authorize entry point, starting skip frames up the stack. Where
// the walk ends on a frame that is no verb method (a closure, a plain function, a
// method value the standard library calls) and ctx names the operation
// (WithAuditVerb), that name stands in for the frame's.
//
// The frame at skip is usually the verb itself ("every verb starts with
// s.Authorize…"). But a verb may share its write path with siblings through an
// UNEXPORTED helper method (apps.Suspend → setSuspended → writeThroughStore →
// AuthorizeApp, the w2/m30 consolidation), and recording the helper's name
// would collapse distinct verbs into one meaningless "apps.writeThroughStore"
// row — un-mapping every one of them from the events feed's and the outbound
// webhooks' verb-keyed vocabularies at once (found live by w3/m11/t008). So:
// walk upward past unexported *methods* — shared helpers by construction —
// until the exported verb method appears. Plain functions and closures are
// never skipped: a test's stand-in verb (audit_test.go's suspendLikeVerb) and
// a handler closure are terminal callers, not shared write paths.
//
// A bad skip count is a bug caught by audit_test.go's expected-verb
// assertions, not a panic (an unresolved frame degrades to "unknown", never
// blocks the verb).
func callerVerb(ctx context.Context, skip int) string {
	// One unwind for the whole candidate window (runtime.Callers), not one
	// full-stack runtime.Caller per candidate — this runs on every write-verb
	// authorize. +1: Callers counts skip from itself where Caller counts from
	// its caller.
	pcs := make([]uintptr, helperWalkLimit+1)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(skip+1, pcs)])
	first := ""
	for {
		frame, more := frames.Next()
		name := frame.Function
		if name == "" {
			break
		}
		if j := strings.LastIndex(name, "/"); j >= 0 {
			name = name[j+1:]
		}
		short := receiverRE.ReplaceAllString(name, "")
		if first == "" {
			first = short
		}
		if !unexportedHelperMethod(name, short) {
			if named, ok := auditVerbFrom(ctx); ok && !verbMethod(name, short) {
				return named
			}
			return short
		}
		if !more {
			break
		}
	}
	if named, ok := auditVerbFrom(ctx); ok {
		return named
	}
	if first == "" {
		return "unknown"
	}
	return first // nothing but helpers in budget: degrade to the nearest frame
}

// verbMethod reports whether a resolved frame is an exported METHOD with no
// closure suffix ("apps.(*Service).Suspend" → "apps.Suspend"): the shape of a
// verb. Any other frame callerVerb stops on (a closure, a plain function) names
// no verb.
func verbMethod(name, short string) bool {
	method, ok := methodName(name, short)
	return ok && method[0] >= 'A' && method[0] <= 'Z'
}

// methodName is the bare method name of a frame that is a method with no closure
// suffix; ok is false for a plain function or a closure.
func methodName(name, short string) (method string, ok bool) {
	if !receiverRE.MatchString(name) {
		return "", false
	}
	_, method, ok = strings.Cut(short, ".")
	if !ok || strings.Contains(method, ".") {
		return "", false
	}
	return method, true
}

// unexportedHelperMethod reports whether a resolved frame is an unexported
// METHOD ("apps.(*Service).writeThroughStore" → "apps.writeThroughStore") —
// the shared-helper shape callerVerb walks past. name is the runtime name
// after path-trimming (receiver still present); short is the receiver-stripped
// "<pkg>.<func>" form.
func unexportedHelperMethod(name, short string) bool {
	// A plain function, or a closure ("….func1"), is terminal, never walked past.
	method, ok := methodName(name, short)
	return ok && method[0] >= 'a' && method[0] <= 'z'
}

// emit records one audit event for an authorize call: a write relation's
// success and denial alike, a read relation's denial only —
// authorizeAndAudit filters before calling. A denial is written at once; a
// success waits in the call's HeldWrites, when it has one, for the write to
// land (w37/m947). A sink error is logged and swallowed, never returned: audit
// recording must never fail the verb it's recording.
func (b *Base) emit(ctx context.Context, verb, relation, resource, target string, authzErr error) {
	ev := b.verbAuditEvent(ctx, verb, resource, target)
	ev.Relation = relation
	if authzErr != nil {
		ev.Outcome = AuditDenied
		b.withholdOutsider(ctx, &ev)
	} else if b.hold(ctx, ev) {
		return
	}
	b.recordAudit(ctx, ev)
}

// withholdOutsider takes the caller off a refused row whose log they do not
// belong to (belongsTo): a log says that somebody was refused, on what and
// when, and names only its own people and keys (docs/ADR072's by-id matrix).
// With no caller, attachRequestOrigin leaves the address and user agent empty
// too. CallerMethod stays: it tells such a row from one no caller made.
func (b *Base) withholdOutsider(ctx context.Context, ev *AuditEvent) {
	id, ok := IdentityFrom(ctx)
	if !ok || b.belongsTo(ctx, id, ev.Resource) {
		return
	}
	ev.Caller, ev.OAuthClientID, ev.OAuthAudience, ev.OAuthScopes = "", "", "", nil
	if ev.Target == MemberTarget(id.Subject) {
		ev.Target = "" // the caller is what they acted on (members.LeaveWorkspace)
	}
}

// belongsTo reports whether the log that resource files a row in may name id:
// a member or an API key of the workspace, whoever can view the organization,
// or an organization's audit-log key where it may read. A membership that
// cannot be read counts as none, so an outage names nobody. The default
// workspace is the platform's own and has no members, and no log lists the rows
// of any other object (an agent session's).
func (b *Base) belongsTo(ctx context.Context, id Identity, resource string) bool {
	if id.AuditSubject != "" {
		return true // the row names an S3 key, which is the workspace's own
	}
	ctx, cancel := context.WithTimeout(ctx, auditRecordTimeout)
	defer cancel()
	workspaceID, isWorkspace := strings.CutPrefix(resource, WorkspaceObjectPrefix)
	switch {
	case isWorkspace && b.Workspace != nil && workspaceID != "" && workspaceID != DefaultTenant:
		if b.requireMember(ctx, id, workspaceID) == nil {
			return true
		}
	case strings.HasPrefix(resource, OrganizationObjectPrefix) && b.Authz != nil:
		// Not checkAuthz: what the caller's token may do says nothing about
		// whether they belong.
		if allowed, err := b.Authz.Check(ctx, "user:"+id.Subject, RelCanView, resource); err == nil && allowed {
			return true
		}
	default:
		return true
	}
	orgID, isOrgKey, err := b.OrganizationKey(ctx)
	return err == nil && isOrgKey && b.organizationKeyReads(ctx, orgID, resource) == nil
}

// recordAudit is the one bounded, fail-open sink path for both authorization
// events and typed system events.
func (b *Base) recordAudit(ctx context.Context, ev AuditEvent) {
	if b.Audit != nil && ev.Outcome == AuditAllowed && AuditVerbHasServiceEventActor(ev.Verb) {
		if id, ok := IdentityFrom(ctx); ok && id.IsAPIKey() && id.AuditActor() == ev.Caller {
			if subject := b.ActingSubject(ctx); subject != id.Subject {
				ev.ServiceEventActor = subject
			}
		}
	}
	RecordAuditEvent(ctx, b.Audit, ev)
}

// AuditVerbHasServiceEventActor identifies the audit verbs that name the
// person behind a service lifecycle action in the events feed.
func AuditVerbHasServiceEventActor(verb string) bool {
	switch verb {
	case AuditVerbSuspend, AuditVerbResume, AuditVerbDeploysRestart, AuditVerbRestoreDiskSnapshot,
		AuditVerbPostgresHAChanged, AuditVerbPostgresBackupStarted:
		return true
	default:
		return false
	}
}

// recordAudits is recordAudit for rows that must land together: one RecordAll
// on a batch sink, as bounded and fail-open as RecordAuditEvent.
func (b *Base) recordAudits(ctx context.Context, evs ...AuditEvent) {
	RecordAuditEvents(ctx, b.Audit, evs...)
}

// RecordAuditEvents is RecordAuditEvent for rows that record one fact and must
// land together: one RecordAll on a batch sink, one Record each otherwise,
// bounded and fail-open the same way. An account-level fact told to each of its
// member's workspaces (an OAuth revocation, w4/m454) goes through it.
func RecordAuditEvents(ctx context.Context, sink AuditSink, evs ...AuditEvent) {
	if len(evs) == 0 {
		return
	}
	batch, ok := sink.(AuditBatchSink)
	if !ok {
		for _, ev := range evs {
			RecordAuditEvent(ctx, sink, ev)
		}
		return
	}
	if err := RecordAuditBatch(ctx, batch, evs...); err != nil {
		log.Printf("audit: record %d rows (%s %s first): %v", len(evs), evs[0].Verb, evs[0].Resource, err)
	}
}

// RecordAuditBatch is RecordAuditEvents' batch path with the error returned
// instead of logged, for a writer that retries a fact whose rows did not land
// (a sign-in, w9/m452; an OAuth grant, w4/m454). It is as bounded as every other
// sink path, and fills each row's origin from the request in ctx the same way.
func RecordAuditBatch(ctx context.Context, sink AuditBatchSink, evs ...AuditEvent) error {
	if len(evs) == 0 {
		return nil
	}
	for i := range evs {
		attachRequestOrigin(ctx, &evs[i])
	}
	recordCtx, cancel := context.WithTimeout(ctx, auditRecordTimeout)
	defer cancel()
	return sink.RecordAll(recordCtx, evs)
}

// RecordAuditEvent writes ev through sink with the same bounded, fail-open
// semantics as Base's own recording — for the recorders that live outside a
// feature service (the auth gate's invite redemption, internal/api/tenancy.go).
// A nil sink is the store-off no-op; a Record error is logged, never returned.
func RecordAuditEvent(ctx context.Context, sink AuditSink, ev AuditEvent) {
	if sink == nil {
		sink = NoopAuditSink
	}
	attachRequestOrigin(ctx, &ev)
	recordCtx, cancel := context.WithTimeout(ctx, auditRecordTimeout)
	defer cancel()
	if err := sink.Record(recordCtx, ev); err != nil {
		log.Printf("audit: record %s %s: %v", ev.Verb, ev.Resource, err)
	}
}
