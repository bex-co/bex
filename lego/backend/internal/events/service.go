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

// Package events is the per-service activity feed (w3/m7): Render's
// GET /services/{id}/events, composed from the durable control-plane facts bex
// already needs for deploy history, audit, and observed transitions.
//
// # Sources
//
// Public events are derived from three closed sources. There is no generic
// event payload or adapter-side emitter:
//
//	deploys       → deploy_started (created_at) and deploy_ended (finished_at)
//	audit_events  → every other type, one row per authorized write verb, keyed by
//	                target = core.ServiceTarget(app) and mapped through eventTypes
//	service_event_facts
//	              → typed operator-observed and signed-Git decisions which are
//	                neither a deploy timestamp nor an authorized API write
//
// # Vocabulary (Render's names where its OpenAPI defines one, bex-named otherwise)
//
// Render's list-events enum has 39 types; bex emits the subset its three sources
// can support truthfully, under Render's exact names:
//
//	deploy_started              deploys row opened (details.triggeredByUser = opener when known)
//	deploy_ended                deploys row closed (details.deployStatus succeeded|failed; triggeredByUser as above)
//	suspender_added             apps.Suspend      (details.actor = "user", suspendedByUser = the caller),
//	                            or a platform hold added (fact; details.actor = billing | stuck_crashlooping, w5/m776),
//	                            or the hold a resume deploy that did not go live keeps (fact; details.actor = "user",
//	                            or stuck_crashlooping when the resume logged that hold, w5/203, w37/028)
//	suspender_removed           apps.Resume       (details.actor = "user", resumedByUser = the caller;
//	                            actor = stuck_crashlooping when only a crash loop held the service, w37/028),
//	                            or a platform hold lifted (fact; details.actor as above)
//	server_restarted            deploys.Restart   (details.triggeredByUser = the caller)
//	plan_changed                apps.SetPlan, or a Blueprint sync or deploy that changed the plan (details.from/to = plan name strings)
//	instance_count_changed      apps.Scale        (details.from/to = instance counts)
//	autoscaling_config_changed  apps.SetAutoscaling / apps.DeleteAutoscaling (details.previous/current min+max)
//	edge_cache_enabled          apps.SetCacheProfile turning caching on  (details.trigger {manual, user, system}, w9/m345)
//	edge_cache_disabled         apps.SetCacheProfile turning caching off (same trigger; a save that keeps caching on is no event)
//	                            apps.SetPlanEdgeCache: a plan change to or from Free that turned the
//	                            saved profile's cache off or on (trigger.system, w9/088)
//	edge_cache_purged           apps.PurgeCache                          (same trigger)
//	pipeline_minutes_exhausted  a deploy whose build the operator refused for exhausted pipeline
//	                            minutes, a typed fact beside its deploy_ended (details.buildId +
//	                            the deploy's trigger, w9/m345)
//
// and these bex-named types, for writes Render's vocabulary has no name for:
//
//	env_vars_changed            secrets.Set/DeleteEnvVar(s)     (KEYS and VALUES both absent — see Redaction)
//	service_environment_changed secrets.PatchEnvironment / Set,DeleteSecretFile(s) (env vars + files; names and values absent)
//	service_moved               projects.MoveService / environments.MoveService (w6/m134: one row per
//	                            service whose project/environment placement changed in a successful
//	                            bulk SetServices replacement; details carry the before/after public
//	                            prj-/evm- ids — NOT the env-var fact service_environment_changed is)
//	env_group_linked/unlinked   envgroups.Link/UnlinkService
//	auto_deploy_enabled         apps.SetAutoDeploy(enabled=true)  — new rows only
//	auto_deploy_disabled        apps.SetAutoDeploy(enabled=false) — new rows only
//	auto_deploy_changed         apps.SetAutoDeploy — legacy rows without a recorded boolean
//	idle_timeout_changed        apps.SetIdleTTL                 (a bex-only feature: "sleep = free")
//	root_directory_changed      apps.SetRootDir
//	dockerfile_path_changed     apps.SetDockerfilePath
//	docker_context_changed      apps.SetDockerContext           (w8/m128)
//	port_changed                apps.SetPort                    (a bex-only field: Render detects the bound port)
//	build_filter_changed        apps.SetBuildFilter
//	commands_changed            apps.SetCommands
//	source_changed              apps.SetSourceAndRegistryCredential / apps.SetRegistryCredential (legacy rows may still name apps.SetSource)
//	display_name_changed        apps.SetDisplayName
//	pre_deploy_command_changed  apps.SetPreDeployCommand, also recorded by apps.SetPlan when a move to
//	                            Free clears the command (w4/762)
//	max_shutdown_delay_changed  apps.SetMaxShutdownDelay
//	publish_path_changed        apps.SetPublishPath
//	routes_changed              apps.SetRoutes, apps.AddRoute, apps.MoveRoute, apps.DeleteRoute
//	headers_changed             apps.SetHeaders, apps.AddHeader, apps.DeleteHeader
//	custom_domain_added/removed/verified apps.Add/Delete/VerifyDomain
//	notify_on_fail_changed      apps.SetNotifyOnFail/SetNotificationsToSend (w4/m21 + w3/m15, a bex-only name — Render has no dedicated event type)
//	subdomain_policy_changed    apps.SetSubdomainPolicy         (w7/m31, a bex-only name — Render's renderSubdomainPolicy has no dedicated event type)
//	maintenance_mode_enabled    apps.SetMaintenanceMode         (w1/m37, matching Render's webhook/audit vocabulary; audit metadata.to distinguishes enable from disable)
//	maintenance_mode_uri_updated
//	                            apps.SetMaintenanceModeURI      (w1/m37, matching Render's webhook/audit vocabulary)
//
// A Blueprint sync or deploy that changes an existing service's setting records
// the verb that setting's own setter records, so it reads as that setter's type:
// the plan since w9/091, and since w9/092 the instance count, autoscaling, disk,
// source, custom domains, auto-deploy and the build and routing settings
// (apps.SetRootDir … apps.SetHeaders, apps.SetIPAllowList). Since w9/093 one
// that moves the service into another project or environment records
// environments.MoveService, read as service_moved.
//
// # Redaction (structural, not filtered)
//
// No arbitrary value can reach an event: an audit row carries a verb NAME, a
// caller subject, and (since w3/m7) a target resource NAME — never a generic
// verb-arguments object. The typed detail fields (plan from/to, instance counts,
// autoscaling min/max, auto_deploy_enabled) are non-secret scalars stored in
// dedicated typed columns on audit_events — the same structural discipline as
// maintenance_mode_to. An env-var write is therefore visible as "alice changed
// env vars at 03:12" and cannot be anything more, however the feed is queried.
//
// # Deploy-lifecycle facts (w7/m66)
//
// The build, pre-deploy, and one-off-job beats Render shows as distinct timeline
// entries are observed control-plane facts on the same service_event_facts path
// image_pull_failed rides — no faking, a durable source each:
//
//	build_started / build_ended            reconciler observing a repo-backed
//	                                       deploy's BuildKit build phase (ADR034),
//	                                       or the Cancel verb closing one directly
//	                                       (w6/m128, the one lifecycle transition
//	                                       the reconciler never revisits);
//	                                       build_ended.details.status is
//	                                       succeeded|failed|canceled
//	pre_deploy_started / pre_deploy_ended  reconciler observing status.preDeploy
//	                                       (w1/m33); the ended details.status is
//	                                       succeeded|failed (in addition to the
//	                                       preDeployStatus still on deploy_ended)
//	initial_deploy_hook_started /          reconciler observing
//	initial_deploy_hook_ended              status.initialDeployHook (w33/m435,
//	                                       w33/m750); details.deployId names the
//	                                       deploy and GraphQL details.status is
//	                                       succeeded|failed on ended
//	cron_job_run_started /                 the reconciler observing status.runs
//	cron_job_run_ended                     (w4/m118) — every run, scheduled or
//	                                       manually triggered, from the same
//	                                       facts webhooks and push already use;
//	                                       the ended details.status is
//	                                       succeeded|failed|canceled. The intent
//	                                       verbs are deliberately NOT mapped —
//	                                       see eventTypes' doc comment
//	job_run_ended                          internal/jobs observing a one-off job
//	                                       finishing (details.status
//	                                       succeeded|failed) — alongside the
//	                                       existing job_started/job_canceled
//	branch_deleted                         the GitHub webhook's branch-delete
//	                                       signal (push deleted=true, or the
//	                                       `delete` event); auto-deploy is disabled
//
// # Omissions (honest, not faked)
//
//   - provider hardware/maintenance, billing, workflow, and preview-environment
//     events have no accepted bex mechanism or durable source.
//     (maintenance_* now has a source — see the maintenance-mode types above —
//     but only for the tenant-facing toggle this feed's apps.SetMaintenanceMode
//     records; Render's platform-scheduled infra-maintenance concept, if its
//     enum names one, still has none.)
//
// Requires the control-plane store (BEX_CP_DB_URI): all sources live there, so
// with it unwired the verb reports core.ErrEventsUnavailable (503) — omitted, not
// faked, the deploy-history precedent.
package events

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/api/openapi"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/eventvocab"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// EventStore is the Service's seam to the control-plane store: one composed list
// and one owner-indexed source lookup. *store.PGStore satisfies it.
type EventStore interface {
	ListServiceEvents(ctx context.Context, appID, ownerWorkspace string, f store.ServiceEventFilter) ([]store.ServiceEventRow, error)
	// ListDatabaseEvents is a managed Postgres's events, each as
	// GetServiceEvent reads it (w37/m969).
	ListDatabaseEvents(ctx context.Context, workspaceID, databaseID string, f store.DatabaseEventFilter) ([]store.ServiceEventLookup, error)
	GetServiceEvent(ctx context.Context, workspaceID, eventID string) (store.ServiceEventLookup, error)
	// ServiceEventWorkspaces is Get's routing read (w4/m172): every workspace
	// an evt- id is indexed under. Required, not an optional assertion, so a
	// store wrapper cannot drop it and fall back to default-workspace scoping
	// unnoticed (w5/m115).
	ServiceEventWorkspaces(ctx context.Context, eventID string) ([]string, error)
}

// The production store implements every read, routing included.
var _ EventStore = (*store.PGStore)(nil)

// Render's event types (the subset bex can emit truthfully), spelled exactly as
// its list-events enum spells them — a Render-trained client switches on these.
const (
	TypeDeployStarted            = "deploy_started"
	TypeDeployEnded              = "deploy_ended"
	TypeSuspenderAdded           = "suspender_added"
	TypeSuspenderRemoved         = "suspender_removed"
	TypeServerRestarted          = "server_restarted"
	TypePlanChanged              = eventvocab.TypePlanChanged
	TypeInstanceCountChanged     = "instance_count_changed"
	TypeAutoscalingConfigChanged = "autoscaling_config_changed"
	TypeCronJobRunStarted        = "cron_job_run_started"
	TypeCronJobRunEnded          = "cron_job_run_ended"
	TypeImagePullFailed          = "image_pull_failed"
	// Build-source events (w4/m510, ADR097), Render's spellings.
	TypeArtifactSourceChanged = "artifact_source_changed"
	TypeArtifactFetchFailed   = "artifact_fetch_failed"
	TypeServiceSuspended      = "service_suspended"
	TypeServiceResumed        = "service_resumed"
	// Free-tier idle auto-sleep (w6/m47), distinct from the user-driven pair
	// above so the timeline never claims a human suspended a service that
	// simply went to sleep on its idle timeout.
	TypeServiceHibernated = "service_hibernated"
	TypeServiceWoken      = "service_woken"
	TypeServerFailed      = "server_failed"
	// TypeServerHardwareFailure is server_failed for an instance lost with its
	// node (w5/m142), Render's spelling.
	TypeServerHardwareFailure = "server_hardware_failure"
	TypeServerAvailable       = "server_available"
	TypeBranchChanged         = "branch_changed"
	TypeBranchDeleted         = "branch_deleted"
	TypeCommitIgnored         = "commit_ignored"
	TypeAutoscalingStarted    = "autoscaling_started"
	TypeAutoscalingEnded      = "autoscaling_ended"
	// Platform-initiated zero-downtime handovers triggered by drain-guard before
	// a node roll or Cluster Autoscaler scale-down (w4/m504), Render's spellings.
	TypeZeroDowntimeRedeployStarted = "zero_downtime_redeploy_started"
	TypeZeroDowntimeRedeployEnded   = "zero_downtime_redeploy_ended"
	// A service disk crossing 80% of its size, and dropping back below
	// (w2/m255), Render's spellings.
	TypeServiceDiskUsageHigh      = "service_disk_usage_high"
	TypeServiceDiskUsageRecovered = "service_disk_usage_recovered"
	// Deploy-lifecycle facts (w7/m66): the build, pre-deploy, and one-off-job
	// beats Render shows as distinct timeline entries. The *_ended types carry a
	// details.status (succeeded|failed|canceled); observed via the control-plane
	// reconciler + jobs sync, not an API write.
	TypeBuildStarted               = "build_started"
	TypeBuildEnded                 = "build_ended"
	TypePreDeployStarted           = "pre_deploy_started"
	TypePreDeployEnded             = "pre_deploy_ended"
	TypeInitialDeployHookStarted   = "initial_deploy_hook_started"
	TypeInitialDeployHookEnded     = "initial_deploy_hook_ended"
	TypeJobRunEnded                = "job_run_ended"
	TypePostgresCreated            = eventvocab.TypePostgresCreated
	TypePostgresRestarted          = eventvocab.TypePostgresRestarted
	TypePostgresCredentialsCreated = eventvocab.TypePostgresCredentialsCreated
	TypePostgresCredentialsDeleted = eventvocab.TypePostgresCredentialsDeleted
	TypePostgresBackupStarted      = eventvocab.TypePostgresBackupStarted
	// Field-level datastore configuration changes (w3/m82). Like their siblings
	// above they are indexed audit effects with no service-scoped list home;
	// details carry the value the field was set to.
	TypePostgresHAStatusChanged              = eventvocab.TypePostgresHAStatusChanged
	TypePostgresConnectionPoolEnabledChanged = eventvocab.TypePostgresConnectionPoolEnabledChanged
	TypePostgresDiskSizeChanged              = eventvocab.TypePostgresDiskSizeChanged
	// Thin, like Render's envelope: no detail beyond the type (w5/m138).
	TypePostgresReadReplicasChanged           = eventvocab.TypePostgresReadReplicasChanged
	TypePostgresDiskAutoscalingEnabledChanged = eventvocab.TypePostgresDiskAutoscalingEnabledChanged
	TypeKeyValueConfigRestart                 = eventvocab.TypeKeyValueConfigRestart
	// Observed datastore lifecycle (w3/m82): typed datastore_event_facts rows
	// the control-plane reconciler records, not audit effects. Like the audit
	// names above they have no service-scoped list home — a datastore is not an
	// App, so GET /services/{id}/events can never join them — which is why they
	// are absent from allFactTypes and reachable only through Get by evt-… id.
	TypePostgresUnavailable      = eventvocab.TypePostgresUnavailable
	TypePostgresAvailable        = eventvocab.TypePostgresAvailable
	TypeKeyValueUnhealthy        = eventvocab.TypeKeyValueUnhealthy
	TypeKeyValueAvailable        = eventvocab.TypeKeyValueAvailable
	TypePostgresBackupCompleted  = eventvocab.TypePostgresBackupCompleted
	TypePostgresBackupFailed     = eventvocab.TypePostgresBackupFailed
	TypePostgresRestoreSucceeded = eventvocab.TypePostgresRestoreSucceeded
	TypePostgresRestoreFailed    = eventvocab.TypePostgresRestoreFailed
	TypePostgresUpgradeStarted   = eventvocab.TypePostgresUpgradeStarted
	TypePostgresUpgradeSucceeded = eventvocab.TypePostgresUpgradeSucceeded
	TypePostgresUpgradeFailed    = eventvocab.TypePostgresUpgradeFailed
	// Point-in-time recovery (w5/m141), observed facts like their siblings.
	TypePostgresPITRCheckpointStarted   = eventvocab.TypePostgresPITRCheckpointStarted
	TypePostgresPITRCheckpointCompleted = eventvocab.TypePostgresPITRCheckpointCompleted
	TypePostgresPITRCheckpointFailed    = eventvocab.TypePostgresPITRCheckpointFailed
	TypePostgresWALArchiveFailed        = eventvocab.TypePostgresWALArchiveFailed
	// The primary moved (w2/m171), observed like its siblings; details carry
	// the new primary as leaderId.
	TypePostgresClusterLeaderChanged = eventvocab.TypePostgresClusterLeaderChanged
	// A read replica stopped syncing with its primary (w4/m511), observed like
	// its siblings; Render's member carries empty details ({}).
	TypePostgresReadReplicaStale = eventvocab.TypePostgresReadReplicaStale
	// Edge caching (w9/m345): apps.SetCacheProfile turning the cache on or
	// off, and apps.PurgeCache. details.trigger is Render's {manual, user,
	// system}.
	TypeEdgeCacheEnabled  = "edge_cache_enabled"
	TypeEdgeCacheDisabled = "edge_cache_disabled"
	TypeEdgeCachePurged   = "edge_cache_purged"
	// A build the operator refused because the workspace is out of pipeline
	// minutes (w9/m345), an observed fact beside the deploy's deploy_ended;
	// details carry Render's buildId (the deploy, bex's build) and the
	// deploy's trigger.
	TypePipelineMinutesExhausted = "pipeline_minutes_exhausted"
)

// bex-named types — real writes Render's vocabulary has no name for. Named in
// Render's snake_case house style so they read as one vocabulary.
const (
	TypeEnvVarsChanged            = "env_vars_changed"
	TypeServiceEnvironmentChanged = "service_environment_changed"
	// TypeServiceMoved is a project/environment reassignment (w6/m134) —
	// deliberately NOT TypeServiceEnvironmentChanged, which despite its name is
	// the env-var/config-rollout fact. Render's pinned enums have no
	// membership-move type (render-public-api-1.json eventTypeParam +
	// docs/render-artifacts/fixtures/render-webhook-vocabulary-2026-11-02.json,
	// re-checked 2026-08-28), so this is a bex extension.
	TypeServiceMoved     = "service_moved"
	TypeEnvGroupLinked   = "env_group_linked"
	TypeEnvGroupUnlinked = "env_group_unlinked"
	// TypeAutoDeployEnabled and TypeAutoDeployDisabled replace the bex-named
	// TypeAutoDeployChanged for new rows that carry the auto_deploy_enabled boolean.
	// Legacy rows without a recorded value still produce TypeAutoDeployChanged.
	TypeAutoDeployEnabled  = "auto_deploy_enabled"
	TypeAutoDeployDisabled = "auto_deploy_disabled"
	// TypeAutoDeployChanged is the bex-named fallback for legacy audit rows without
	// a recorded auto_deploy_enabled value. New rows always produce
	// TypeAutoDeployEnabled or TypeAutoDeployDisabled.
	TypeAutoDeployChanged       = "auto_deploy_changed"
	TypeIdleTimeoutChanged      = "idle_timeout_changed"
	TypeRootDirectoryChanged    = "root_directory_changed"
	TypeDockerfilePathChanged   = "dockerfile_path_changed"
	TypeDockerContextChanged    = "docker_context_changed"
	TypePortChanged             = "port_changed"
	TypeBuildFilterChanged      = "build_filter_changed"
	TypeCommandsChanged         = "commands_changed"
	TypeSourceChanged           = "source_changed"
	TypeDisplayNameChanged      = "display_name_changed"
	TypePreDeployChanged        = "pre_deploy_command_changed"
	TypeMaxShutdownDelayChanged = "max_shutdown_delay_changed"
	TypePublishPathChanged      = "publish_path_changed"
	TypeRoutesChanged           = "routes_changed"
	TypeHeadersChanged          = "headers_changed"
	// Disk lifecycle types match Render's eventTypeParam / webhook enum
	// (w8/m34): disk_created/disk_deleted — not the earlier bex spellings
	// disk_attached/disk_detached. A snapshot restore is Render's
	// disk_snapshot_restored (w2/064; bex called it disk_restored until then —
	// the type is derived from the verb on read, so older rows answer the new
	// name too).
	TypeDiskCreated               = "disk_created"
	TypeDiskUpdated               = "disk_updated"
	TypeDiskDeleted               = "disk_deleted"
	TypeDiskSnapshotRestored      = "disk_snapshot_restored"
	TypeCustomDomainAdded         = "custom_domain_added"
	TypeCustomDomainRemoved       = "custom_domain_removed"
	TypeCustomDomainVerified      = "custom_domain_verified"
	TypeDeployHookRegenerated     = "deploy_hook_regenerated"
	TypeNotifyOnFailChanged       = "notify_on_fail_changed"
	TypeSubdomainPolicyChanged    = "subdomain_policy_changed"
	TypeIPAllowListChanged        = "ip_allow_list_changed"
	TypeJobStarted                = "job_started"
	TypeJobCanceled               = "job_canceled"
	TypeMaintenanceModeEnabled    = "maintenance_mode_enabled"
	TypeMaintenanceModeURIUpdated = "maintenance_mode_uri_updated"
)

// eventTypes maps an audited verb (core.callerVerb's "<package>.<Method>") to the
// event type it produces. It is the SINGLE source of the vocabulary: the store
// filters audit rows to exactly these verbs (auditVerbs), so a verb absent here
// is not an event and a page is never silently short.
//
// TWO RULES GOVERN WHAT BELONGS HERE. Both exist because every type in this map
// is PAST TENSE: a row in the Activity feed asserts that the thing it names
// happened. Placing a verb here without checking them produces a feed that
// contradicts the resource it describes.
//
//  1. INTENT IS NOT AN EVENT (w4/m118). If the verb only *asks* for something,
//     and a separate observation records what actually happened, map the
//     observation and not the verb — otherwise the feed shows the request and
//     misses, or double-counts, the outcome. The cron and deploy-trigger verbs
//     below are excused under this rule.
//
//  2. AN ATTEMPT IS NOT AN ACCOMPLISHMENT (w4/m122). An audit row for a write
//     relation is emitted inside the AUTHORIZE call (core/base.go), before the
//     verb runs — so a verb that passes authorization and then fails, refuses,
//     or no-ops still lands here as a completed fact. That is not theoretical:
//     five Re-checks of a custom domain whose DNS had not propagated produced
//     five "Custom domain verified" rows for a domain that never verified, and
//     an add refused as a reserved platform hostname produced a
//     "Custom domain added" row for a host that was never attached.
//
//     A verb that can routinely fail, refuse, or no-op AFTER authorization must
//     therefore authorize under core.WithDeferredAllowedWriteAudit — which
//     still records a denial, but records nothing for an allowed write — and
//     record its own row after the mutation succeeds (core.RecordDomainEffect,
//     RecordPlanChanged, RecordAutoDeployChanged, the maintenance-mode and
//     service-moved effects are the existing shapes). "Routinely" is the test:
//     a validation a caller hits only by hand-building a bad request is not
//     routine; a wrong service type, an out-of-range value, a quota, a
//     conflict, or an idempotent no-op is. The no-op case is the one an
//     error-vs-success flag alone would miss, and it is common — re-verifying a
//     verified domain, re-adding an existing host, scaling to the current
//     replica count.
//
//     Verbs already gated this way: the three custom-domain verbs, apps.Scale,
//     apps.SetPlan, apps.SetAutoDeploy, apps.SetAutoscaling,
//     apps.DeleteAutoscaling, the disk verbs, the eleven apps.Set… config
//     verbs, apps.Suspend/Resume, apps.SetSourceAndRegistryCredential, the five
//     secrets environment verbs, the three env-group link verbs, and the two
//     one-off job verbs, apps.SetIdleTTL, apps.SetDisplayName,
//     deploys.RegenerateDeployHook, and deploys.Restart (w8/379).
//     Idle-timeout and display-name
//     re-saves still repair projections but emit no event unless their value
//     changed.
//     A hook rotation always replaces the token, but its fresh authorization
//     check or token write can fail after the first authorization.
//     apps.SetIPAllowList, apps.SetNotifyOnFail, and apps.SetNotificationsToSend
//     now defer their allowed-write audit too (w34-routine/134), so refused and
//     no-op saves emit no row.
//
//     server_restarted maps from deploys.Restart, the one restart verb: REST
//     and MCP restart (apps.Restart) delegate to it (w4/379). The deploy
//     row's deploy_started/deploy_ended still fire alongside, since bex
//     models a restart as a release.
//
// Deliberately absent:
//   - apps.Create — its first deploy already appears as deploy_started with
//     trigger.firstBuild, which is how Render itself shows a service's birth.
//   - apps.Delete — the service (and its feed) is gone; the row survives in the
//     workspace audit log, which is where "who deleted it" belongs.
//   - deploys.Trigger / deploys.TriggerManual — the deploys row each opens IS the deploy_started event;
//     mapping the verb too would show every API deploy twice.
//   - apps.TriggerCronRun / apps.CancelCronRun / apps.CancelCurrentCronRun —
//     the same argument, one surface later (w4/m118). These three are INTENT:
//     somebody asked for a run, or asked for one to stop. The run itself is
//     recorded by the reconciler as a cron_job_run_started / cron_job_run_ended
//     fact, for scheduled and manual runs alike (recordCronRunFacts explicitly
//     "does not special-case how a run was requested"), and the ended fact is
//     the only one of the two sources that carries the terminal status. While
//     the verbs were mapped here and the facts were absent from allFactTypes,
//     the feed showed a manual trigger and nothing else: a schedule that
//     started and failed on its own was invisible in Activity even though
//     Recent Runs, webhooks and push all reported it. Mapping BOTH would have
//     traded that for showing every manual run twice. Webhooks already settled
//     this the same way — see webhooks' TestCronWebhookEventsComeFromObserved-
//     FactsNotIntentVerbs — so the feed now matches its sibling surface. The
//     "who asked" record survives in the workspace audit log, exactly as it
//     does for the deliberately-absent verbs above.
var eventTypes = map[string]string{
	"apps.Suspend": TypeSuspenderAdded,
	"apps.Resume":  TypeSuspenderRemoved,
	// w4/379: apps.Restart delegates to deploys.Restart, whose audit verb is
	// its own entry point; the deploy row still carries
	// deploy_started/deploy_ended alongside.
	"deploys.Restart":             TypeServerRestarted,
	"apps.SetPlan":                TypePlanChanged,
	"apps.Scale":                  TypeInstanceCountChanged,
	"apps.SetAutoscaling":         TypeAutoscalingConfigChanged,
	"apps.DeleteAutoscaling":      TypeAutoscalingConfigChanged,
	"apps.SetAutoDeploy":          TypeAutoDeployChanged,
	"apps.SetNotifyOnFail":        TypeNotifyOnFailChanged,
	"apps.SetNotificationsToSend": TypeNotifyOnFailChanged,
	"apps.SetSubdomainPolicy":     TypeSubdomainPolicyChanged,
	"apps.SetIPAllowList":         TypeIPAllowListChanged,
	"apps.SetIdleTTL":             TypeIdleTimeoutChanged,
	"apps.SetRootDir":             TypeRootDirectoryChanged,
	"apps.SetDockerfilePath":      TypeDockerfilePathChanged,
	"apps.SetDockerContext":       TypeDockerContextChanged,
	// w4/m121: a port change rolls the pods and moves the Service, Ingress and
	// probe with it — a config change the owner should be able to see in
	// Activity, in the same class as the build-setting changes above.
	"apps.SetPort":                        TypePortChanged,
	"apps.SetBuildFilter":                 TypeBuildFilterChanged,
	"apps.SetCommands":                    TypeCommandsChanged,
	"apps.SetSource":                      TypeSourceChanged,
	"apps.SetRegistryCredential":          TypeSourceChanged,
	"apps.SetSourceAndRegistryCredential": TypeSourceChanged,
	core.AuditVerbLinkBuildSource:         TypeArtifactSourceChanged,
	"apps.SetDisplayName":                 TypeDisplayNameChanged,
	"apps.SetPreDeployCommand":            TypePreDeployChanged,
	"apps.SetMaxShutdownDelay":            TypeMaxShutdownDelayChanged,
	"apps.SetPublishPath":                 TypePublishPathChanged,
	"apps.SetRoutes":                      TypeRoutesChanged,
	"apps.SetHeaders":                     TypeHeadersChanged,
	// Render's single-rule edge operations (w8/137) change the same lists.
	"apps.AddRoute":                         TypeRoutesChanged,
	"apps.MoveRoute":                        TypeRoutesChanged,
	"apps.DeleteRoute":                      TypeRoutesChanged,
	"apps.AddHeader":                        TypeHeadersChanged,
	"apps.DeleteHeader":                     TypeHeadersChanged,
	"apps.AddDisk":                          TypeDiskCreated,
	"apps.UpdateDisk":                       TypeDiskUpdated,
	"apps.DeleteDisk":                       TypeDiskDeleted,
	"apps.RestoreDiskSnapshot":              TypeDiskSnapshotRestored,
	"apps.AddDomain":                        TypeCustomDomainAdded,
	"apps.DeleteDomain":                     TypeCustomDomainRemoved,
	"apps.VerifyDomain":                     TypeCustomDomainVerified,
	"secrets.SetEnvVars":                    TypeEnvVarsChanged,
	"secrets.SetEnvVar":                     TypeEnvVarsChanged,
	"secrets.DeleteEnvVar":                  TypeEnvVarsChanged,
	"secrets.SeedEnvVars":                   TypeEnvVarsChanged, // blueprint seed-once (w1/m35)
	"secrets.PatchEnvironment":              TypeServiceEnvironmentChanged,
	"secrets.SetSecretFile":                 TypeServiceEnvironmentChanged,
	"secrets.SetSecretFiles":                TypeServiceEnvironmentChanged,
	"secrets.DeleteSecretFile":              TypeServiceEnvironmentChanged,
	core.AuditVerbProjectServiceMoved:       TypeServiceMoved,
	core.AuditVerbEnvironmentServiceMoved:   TypeServiceMoved,
	"envgroups.LinkService":                 TypeEnvGroupLinked,
	"envgroups.UnlinkService":               TypeEnvGroupUnlinked,
	"envgroups.LinkEnvGroup":                TypeEnvGroupLinked, // blueprint fromGroup (w1/m35)
	"envgroups.UnlinkEnvGroup":              TypeEnvGroupUnlinked,
	"deploys.RegenerateDeployHook":          TypeDeployHookRegenerated,
	"jobs.Create":                           TypeJobStarted,
	"jobs.Cancel":                           TypeJobCanceled,
	core.AuditVerbMaintenanceModeEnabled:    TypeMaintenanceModeEnabled,
	core.AuditVerbMaintenanceModeURIUpdated: TypeMaintenanceModeURIUpdated,
	// w9/m345: a profile save is edge_cache_enabled here, and view reads its
	// edge_cache_enabled_to to tell enabled from disabled. A save that left
	// caching as it was records NULL and the store never returns it. A plan
	// change's edge-cache effect (w9/088) is read the same way.
	core.AuditVerbSetCacheProfile:  TypeEdgeCacheEnabled,
	core.AuditVerbSetPlanEdgeCache: TypeEdgeCacheEnabled,
	core.AuditVerbPurgeCache:       TypeEdgeCachePurged,
}

// indexedAuditEventTypes are webhook-visible datastore effects that have no
// service-scoped list home. They are intentionally separate from eventTypes:
// adding them there would claim Postgres/Key Value rows can appear in
// GET /services/{id}/events and would broaden that query's audit vocabulary.
var indexedAuditEventTypes = eventvocab.DatastoreAuditTypes()

// databaseOnlyAuditEventTypes are a Postgres's audit effects that are its
// events (databaseEvents and the by-id reads) but no webhook (w37/m1013): its
// owner's suspend and resume, Render's SuspenderAdded and SuspenderRemoved.
// Render's webhook catalog has no datastore suspend type, and the dispatcher
// pushes exactly eventvocab.DatastoreAuditTypes' verbs down, so they live here
// rather than there.
var databaseOnlyAuditEventTypes = map[string]string{
	core.AuditVerbPostgresSuspended: TypeSuspenderAdded,
	core.AuditVerbPostgresResumed:   TypeSuspenderRemoved,
}

// databaseAuditEventTypes are every audit verb a Postgres's events come from.
var databaseAuditEventTypes = func() map[string]string {
	types := maps.Clone(indexedAuditEventTypes)
	maps.Copy(types, databaseOnlyAuditEventTypes)
	return types
}()

// allVerbs is eventTypes' key set and allPhases the two deploy transitions —
// the unfiltered query's push-down sets, computed once (they are constants).
var (
	allVerbs     = slices.Sorted(maps.Keys(eventTypes))
	allPhases    = []string{store.EventPhaseStarted, store.EventPhaseEnded}
	allFactTypes = []string{
		TypeImagePullFailed,
		TypeArtifactFetchFailed,
		TypeServiceSuspended,
		TypeServiceResumed,
		TypeServiceHibernated,
		TypeServiceWoken,
		TypeServerFailed,
		TypeServerHardwareFailure,
		TypeServerAvailable,
		TypeBranchChanged,
		TypeBranchDeleted,
		TypeCommitIgnored,
		TypeAutoscalingStarted,
		TypeAutoscalingEnded,
		TypeBuildStarted,
		TypeBuildEnded,
		TypePreDeployStarted,
		TypePreDeployEnded,
		TypeInitialDeployHookStarted,
		TypeInitialDeployHookEnded,
		TypeJobRunEnded,
		// The reconciler records a fact for EVERY cron run, scheduled or
		// manual (recordCronRunFacts, store/reconciler.go). Without these two
		// the unfiltered feed showed only the audit verbs for a manual Trigger
		// Run / Cancel, so a schedule that started and failed on its own was
		// invisible in Activity while Recent Runs, webhooks and push all
		// reported it (w4/m118, live 2026-09-19).
		TypeCronJobRunStarted,
		TypeCronJobRunEnded,
		TypeServiceDiskUsageHigh,
		TypeServiceDiskUsageRecovered,
		TypePipelineMinutesExhausted,
		TypeZeroDowntimeRedeployStarted,
		TypeZeroDowntimeRedeployEnded,
		// A platform hold's suspender_added / suspender_removed (w5/m776);
		// the owner's are apps.Suspend / apps.Resume audit rows.
		TypeSuspenderAdded,
		TypeSuspenderRemoved,
	}
)

// renderTypesIn narrows a type filter to Render's list-events vocabulary: no
// types is all of Render's, and a bex-named type drops out. A filter that
// named only bex's types narrows to none, which List answers as an empty feed
// rather than letting pushDown read it as "every type".
func renderTypesIn(types []string) []string {
	render := renderListEventTypes()
	if len(types) == 0 {
		return render
	}
	var out []string
	for _, t := range types {
		if slices.Contains(render, t) {
			out = append(out, t)
		}
	}
	return out
}

// pushDown translates a caller's event-TYPE filter into the sets the store
// query takes: the audit verbs that produce those types, the deploy phases that
// do, the fact types, and (for the auto-deploy and edge-cache types) the
// AutoDeploy/EdgeCache bits that discriminate one verb's sub-types in SQL
// before the LIMIT. It is what keeps the type filter IN SQL — filtering the
// result in Go after the store's LIMIT would return short (sometimes empty)
// pages, which a cursor client reads as the end of the feed and stops on.
//
// Several types are the UNION of each type's sets (Render's type filter takes a
// comma-separated list — w1/m165). No types asks for everything. An unknown type
// contributes nothing, so a filter of only unknown types is an empty feed — not,
// as a Go-side filter would give, a page of zero items that a client cannot
// distinguish from the end.
func pushDown(types []string) store.ServiceEventFilter {
	if len(types) == 0 {
		return store.ServiceEventFilter{Verbs: allVerbs, Phases: allPhases, FactTypes: allFactTypes}
	}
	var f store.ServiceEventFilter
	for _, t := range types {
		one := pushDownOne(t)
		f.Verbs = appendMissing(f.Verbs, one.Verbs...)
		f.Phases = appendMissing(f.Phases, one.Phases...)
		f.FactTypes = appendMissing(f.FactTypes, one.FactTypes...)
		f.AutoDeploy |= one.AutoDeploy
		f.EdgeCache |= one.EdgeCache
	}
	return f
}

// selectiveTypes are the types that are a deploy's phase, or one of the
// several a verb's row can be, each with the store query for it.
var selectiveTypes = map[string]store.ServiceEventFilter{
	TypeDeployStarted:      {Phases: []string{store.EventPhaseStarted}},
	TypeDeployEnded:        {Phases: []string{store.EventPhaseEnded}},
	TypeAutoDeployEnabled:  {Verbs: []string{core.AuditVerbSetAutoDeploy}, AutoDeploy: store.AutoDeployFilterEnabled},
	TypeAutoDeployDisabled: {Verbs: []string{core.AuditVerbSetAutoDeploy}, AutoDeploy: store.AutoDeployFilterDisabled},
	TypeAutoDeployChanged:  {Verbs: []string{core.AuditVerbSetAutoDeploy}, AutoDeploy: store.AutoDeployFilterChanged},
	TypeEdgeCacheEnabled:   {Verbs: core.EdgeCacheToggleVerbs, EdgeCache: store.EdgeCacheFilterEnabled},
	TypeEdgeCacheDisabled:  {Verbs: core.EdgeCacheToggleVerbs, EdgeCache: store.EdgeCacheFilterDisabled},
}

// pushDownOne is pushDown for exactly one (non-empty) type.
func pushDownOne(eventType string) store.ServiceEventFilter {
	if f, ok := selectiveTypes[eventType]; ok {
		return f
	}
	// A type may come from both arms: suspender_added is the owner's audit
	// row and a platform hold's fact (w5/m776).
	var f store.ServiceEventFilter
	if slices.Contains(allFactTypes, eventType) {
		f.FactTypes = []string{eventType}
	}
	for _, verb := range allVerbs {
		if eventTypes[verb] == eventType {
			f.Verbs = append(f.Verbs, verb)
		}
	}
	return f
}

// appendMissing appends each value not already in dst, keeping first-seen order.
func appendMissing(dst []string, values ...string) []string {
	for _, v := range values {
		if !slices.Contains(dst, v) {
			dst = append(dst, v)
		}
	}
	return dst
}

// DefaultWindow is how far back an events query reaches when the caller names no
// startTime — Render's documented default for this endpoint (now-1h), matched so
// a Render client's unparameterized call means the same thing against bex. Ask
// for more with startTime.
const DefaultWindow = time.Hour

// Trigger is Render's deploy trigger object (deploy_started.details.trigger) —
// which of the mutually-exclusive causes started this rollout. bex fills the
// ones its deploys table records and leaves the rest false rather than guessing.
type Trigger struct {
	FirstBuild       bool
	EnvUpdated       bool
	Manual           bool
	DeployedByRender bool
	ClearCache       bool
	Rollback         bool
	// RollbackTargetDeployID is the deploy a rollback restores (w4/690),
	// Render's "Deploy ID that was rolled back to"; empty unless Rollback.
	RollbackTargetDeployID string
	// NewCommit is the commit a git-push redeploy rolls out (w4/690),
	// Render's "Commit that triggered the deploy"; empty for every other
	// trigger.
	NewCommit string
	// UpdatedProperty names the service setting that caused this rollout.
	UpdatedProperty string
	// User is the human who triggered the deploy (w4/391), absent for
	// git-push and deploy-hook triggers.
	User *core.UserRef
	// WithAPIKey and UserAgent are Render's BuildDeployTrigger members its
	// dashboard words "Triggered via <client>" from (w1/260): the deploy was
	// opened with an API key or token, and the client that sent it, cleaned
	// as an audit row's is. GraphQL only: Render's public event trigger has
	// neither, so REST and MCP never send them.
	WithAPIKey bool
	UserAgent  string
	// DeployHook is a bex extension: Render's trigger vocabulary has no hook
	// flag, so a deploy-hook POST used to be reported as Manual — which reads
	// "somebody clicked Deploy" for a rollout nobody touched, typically a CI
	// system hitting a secret URL (w4/104, observed live 2026-09-19). bex's own
	// deploys list has always distinguished the two ("Deploy Hook" vs "Manual
	// Deploy"), so collapsing them here lost a distinction the product already
	// made. It stays mutually exclusive with Manual, as the whole object is:
	// setting both would just move the false statement rather than remove it,
	// and a Render-only client reading `manual` would still be told a person
	// pressed something. Render clients see every flag false for a hook
	// deploy, which is this object's documented behavior for a cause Render's
	// vocabulary cannot name.
	DeployHook bool
}

// EdgeCacheTrigger is Render's trigger object on edge_cache_enabled,
// edge_cache_disabled and edge_cache_purged (w9/m345), {manual, user, system}.
// User is the caller. System marks a toggle the platform made because the
// caller changed the plan (w9/088); every other change is the caller's own
// cache write, which the adapters render manual. The two flags are exclusive.
type EdgeCacheTrigger struct {
	User   *core.UserRef
	System bool
}

// EndReason is Render's buildDeployEndReason on deploy_ended and build_ended
// (w8/m146): one member, buildFailed and failure on a failed build_ended and
// a build-failed deploy_ended, as Render's (w6/m1167, w6/396), and an empty
// object when the deploy or build ended for no recorded cause (a success, a
// user cancel).
type EndReason struct {
	BuildFailed *EndReasonID   `json:"buildFailed,omitempty"`
	Failure     *FailureReason `json:"failure,omitempty"`
	NewBuild    *EndReasonID   `json:"newBuild,omitempty"`
	NewDeploy   *EndReasonID   `json:"newDeploy,omitempty"`
	// CanceledBy and CanceledWithAPIKey are the members Render's dashboard
	// reads on deploy_ended (w1/m762): the person who canceled the deploy,
	// as resolveUsers names them, and whether an API key asked. GraphQL only:
	// Render's public reason has neither, so REST and MCP never send them.
	// A canceled cron_job_run_ended names its canceler here too, without the
	// flag, which cron runs do not record (w3-routine/300).
	CanceledBy         *core.UserRef `json:"-"`
	CanceledWithAPIKey bool          `json:"-"`
}

// EndReasonID is Render's buildDeployEndReasonID.
type EndReasonID struct {
	ID string `json:"id"`
}

// FailureReason is Render's failureReason, filled only from structured
// operator facts (status.rolloutFailure, status.buildRun), never from
// failureReason text.
// Evicted is required in Render's schema.
type FailureReason struct {
	EarlyExit *bool `json:"earlyExit,omitempty"`
	Evicted   bool  `json:"evicted"`
	// EvictionReason is why the kubelet evicted the instance, in Render's
	// words ("Size of ephemeral filesystem exceeded the limit of 1GB.",
	// w10/m780); omitted when the event recorded none (a cron run's).
	EvictionReason  string         `json:"evictionReason,omitempty"`
	NonZeroExit     *int32         `json:"nonZeroExit,omitempty"`
	OOMKilled       *OOMKilledInfo `json:"oomKilled,omitempty"`
	TimedOutSeconds *int64         `json:"timedOutSeconds,omitempty"`
	// Unhealthy says a service instance failed its health check, or that a
	// failed disk restore left the service stopped (server_failed).
	Unhealthy string `json:"unhealthy,omitempty"`
}

// OOMKilledInfo is Render's oomKilled object. memoryLimit is the plan's
// limit for a service's instance (Details.MemoryLimit), or the killed
// container's recorded memory limit on cron_job_run_ended (w22/m848) and
// job_run_ended (w38/m1052; present and empty only on pre-migration facts
// that recorded none).
type OOMKilledInfo struct {
	MemoryLimit string `json:"memoryLimit"`
}

// withMemoryLimit fills the memory limit of an instance or pre-deploy command
// that was killed for memory: a running instance's (server_failed,
// Details.MemoryLimit), a release's that ran out while starting
// (deploy_ended's reason.failure.oomKilled, w4/630), or a pre-deploy
// command's (pre_deploy_ended and pre_deploy_failed deploy_ended, w33/m751).
// It is the limit recorded with the event: the plan the deploy's release ran
// (store.ServiceEventRow.DeployPlan), or the one a server_failed recorded as
// it happened, so neither a plan saved since nor one deployed since rewrites
// it (w5/m930). A row recorded before either was kept reads the plan a's
// instances run (App.RunningTier); with no service (a nil a) and no record,
// or an unknown plan, it stays empty.
func withMemoryLimit(ev *Event, r store.ServiceEventRow, a *appv1alpha1.App) {
	if !memoryKilled(*ev) {
		return
	}
	memory := r.FactMemoryLimit
	if ev.Type != TypeServerFailed && r.DeployPlan != "" {
		memory = store.PlanMemoryLimit(r.DeployPlan)
	}
	if memory == "" && a != nil {
		memory = store.PlanMemoryLimit(a.RunningTier())
	}
	if memory == "" {
		return
	}
	if ev.Type == TypeServerFailed {
		ev.Details.MemoryLimit = memory
	} else {
		ev.Details.EndReason.Failure.OOMKilled.MemoryLimit = memory
	}
}

// memoryKilled reports whether ev is a service instance or pre-deploy command
// killed for memory, whose limit is its plan's. A build that ran out of
// memory names its build's limit, which its deploy_ended reads with its build
// (buildFailure).
func memoryKilled(ev Event) bool {
	if ev.Type == TypeServerFailed {
		return ev.Details.ReasonCode == store.EventReasonOOMKilled
	}
	end := ev.Details.EndReason
	return (ev.Type == TypeDeployEnded || ev.Type == TypePreDeployEnded) &&
		end != nil && end.BuildFailed == nil && end.Failure != nil && end.Failure.OOMKilled != nil
}

// deployEndReason maps an ended deploy row onto Render's reason (w8/m146):
// a build failure reports its build's failure, the one its build_ended
// reports (the store reads it off that fact into r.End), and names the build's
// exit in words in buildFailed.id (buildExitWords, w6/396), as Render's has
// since 2026-02-10, a supersede names the newer deploy, a cancel someone asked
// for names who asked (w1/m762, resolved by resolveUsers), a
// pre_deploy_failed deploy reports the pre-deploy step's structured cause
// (w33/m751), and an update_failed rollout reports the operator's structured
// cause (failureFromEnd).
func deployEndReason(r store.ServiceEventRow) *EndReason {
	switch {
	case r.Status == store.DeployBuildFailed:
		return &EndReason{
			BuildFailed: &EndReasonID{ID: buildExitWords(r.End.ExitCode)},
			Failure:     buildFailure(r.End.ExitCode, r.End.OOMKilled, r.BuildMemoryLimit),
		}
	case r.Status == store.DeployCanceled:
		if id := store.SupersedingDeployID(r.CancelReason); id != "" {
			return &EndReason{NewDeploy: &EndReasonID{ID: id}}
		}
		if by := r.CanceledBy; by.Subject != "" {
			return &EndReason{CanceledBy: &core.UserRef{ID: by.Subject}, CanceledWithAPIKey: by.APIKey}
		}
	case r.Status == store.DeployPreDeployFailed:
		if f := failureFromEnd(r.PreDeployEnd, false); f != nil {
			return &EndReason{Failure: f}
		}
	case r.Status == store.DeployUpdateFailed:
		if f := failureFromEnd(r.End, true); f != nil {
			return &EndReason{Failure: f}
		}
	}
	return &EndReason{}
}

// preDeployEndReason is pre_deploy_ended's Render buildDeployEndReason
// (w33/m751): a supersede names the newer deploy, and a failure reports the
// step's exit code, OOM kill, or 30-minute timeout without setting earlyExit
// (a pre-deploy command is expected to exit).
func preDeployEndReason(r store.ServiceEventRow) *EndReason {
	switch r.FactStatus {
	case store.EventStatusCanceled:
		if id := store.SupersedingDeployID(r.CancelReason); id != "" {
			return &EndReason{NewDeploy: &EndReasonID{ID: id}}
		}
	case store.EventStatusFailed:
		if f := failureFromEnd(r.PreDeployEnd, false); f != nil {
			return &EndReason{Failure: f}
		}
	}
	return &EndReason{}
}

// buildEndReason is build_ended's reason, as Render's reads (read live
// 2026-12-24, w6/m1167, w6/396): a build a newer deploy superseded names that
// deploy (newDeploy, its dep- id), and a failed build names itself by its bld-
// id (buildFailed, store.DeployBuildID) beside its failure (buildFailure).
func buildEndReason(r store.ServiceEventRow) *EndReason {
	switch r.FactStatus {
	case store.EventStatusCanceled:
		if id := store.SupersedingDeployID(r.CancelReason); id != "" {
			return &EndReason{NewDeploy: &EndReasonID{ID: id}}
		}
	case store.EventStatusFailed:
		reason := &EndReason{Failure: buildFailure(r.FactExitCode, r.ReasonCode == store.EventReasonOOMKilled, r.BuildMemoryLimit)}
		if id := store.DeployBuildID(r.DeployID); id != "" {
			reason.BuildFailed = &EndReasonID{ID: id}
		}
		return reason
	}
	return &EndReason{}
}

// buildFailure is a failed build's Render failureReason, on its build_ended
// and its deploy's deploy_ended alike: evicted false, the build's non-zero
// exit status as nonZeroExit when the operator recorded one (w6/396: Render's
// 1, 2, 134 or 137, and 137 for a build stopped at its 120-minute limit), and
// a build that ran out of its memory as oomKilled with the limit it ran out
// of (w33/m590).
func buildFailure(exit *int32, oomKilled bool, memoryLimit string) *FailureReason {
	f := &FailureReason{}
	if exit != nil && *exit != 0 {
		f.NonZeroExit = exit
	}
	if oomKilled {
		f.OOMKilled = &OOMKilledInfo{MemoryLimit: memoryLimit}
	}
	return f
}

// buildExitWords is the buildFailed.id of a build-failed deploy_ended, as
// Render's has read since 2026-02-10 (w6/396): the build's exit in words, or
// Render's sentence for a build that recorded none.
func buildExitWords(exit *int32) string {
	if exit == nil || *exit == 0 {
		return "Cause of failure could not be determined"
	}
	return fmt.Sprintf("Exited with status %d", *exit)
}

// failureFromEnd builds Render's failureReason object from a structured deploy
// or pre-deploy end record. nonZeroExit is only ever a non-zero status. A
// rollout (rollout == true) reads as Render's does (read live 2026-12-26 and
// 2026-12-27, w37/058): a start command that exited non-zero names its status
// alone, one that exited 0 is earlyExit alone (w8/383), which Render's schema
// says a service besides a cron job should never do, and a release killed for
// memory is oomKilled with neither. A pre-deploy command (rollout == false) is
// expected to exit, so it never sets earlyExit, keeps a memory kill's status
// beside oomKilled, and returns nil when no failure cause was recorded.
func failureFromEnd(end store.DeployEnd, rollout bool) *FailureReason {
	if end.ExitCode == nil && !end.OOMKilled && end.TimedOutSeconds == 0 && end.EvictionReason == "" {
		return nil
	}
	f := &FailureReason{Evicted: end.EvictionReason != "", EvictionReason: end.EvictionReason}
	if end.OOMKilled {
		f.OOMKilled = &OOMKilledInfo{}
	}
	if end.ExitCode != nil && *end.ExitCode != 0 && (!rollout || !end.OOMKilled) {
		f.NonZeroExit = end.ExitCode
	}
	switch {
	case end.TimedOutSeconds > 0:
		seconds := int64(end.TimedOutSeconds)
		f.TimedOutSeconds = &seconds
	// An evicted instance did not exit: the kubelet stopped it (w10/m780).
	case rollout && !f.Evicted && f.NonZeroExit == nil && f.OOMKilled == nil:
		early := true
		f.EarlyExit = &early
	}
	if f.NonZeroExit == nil && f.OOMKilled == nil && f.TimedOutSeconds == nil && !f.Evicted && f.EarlyExit == nil {
		return nil
	}
	return f
}

// Details is the per-type payload, a closed struct rather than a free-form map:
// nothing can be attached to an event that this type does not already name, which
// is the same structural reason a value cannot reach one. Fields are populated
// only for the types that define them (see the package doc); everything else
// serializes as an empty object, matching Render's payload-less types.
type Details struct {
	// deploy_started / deploy_ended
	DeployID     string
	DeployStatus string // "succeeded" | "failed" — Render's deployStatus enum
	// PreDeployStatus is the deploy's pre-deploy step outcome (w1/m33): "running"
	// | "succeeded" | "failed"; empty when no pre-deploy step ran. deploy_ended
	// only. Distinguishes a migration failure from a health-check failure.
	PreDeployStatus string
	// FullDeployStatus is the deploy object's own status (w1/m138): live |
	// build_failed | pre_deploy_failed | update_failed | canceled | … —
	// deploy_ended only. Render's deployStatus collapses every failure kind to
	// "failed"; this bex extra preserves the kind so a consumer can badge the
	// deploy the way the Deploy page does. Populated only when the deploy
	// failed — Render's succeeded/canceled need no disambiguation, so a
	// succeeded or canceled deploy carries neither extra.
	FullDeployStatus string
	// FailureReason is the human-actionable cause stamped when the reconciler
	// closes the deploy failed (w9/011, w1/m138) — the App CR's
	// Ready-condition message or a synthesized health-gate-timeout line.
	// deploy_ended only; empty on non-failed deploys. A bex extra — Render's
	// deploy_ended details carry no failure reason.
	FailureReason string
	// CancelReason is the neutral cause of a non-user cancel (w4/089) —
	// "Superseded by dep-…" on deploy_ended / build_ended when a newer release
	// replaced the deploy. Empty for user cancels. Distinct from FailureReason
	// so clients can render it without error treatment.
	CancelReason string
	// EndReason is Render's buildDeployEndReason (w8/m146): always set on
	// deploy_ended and build_ended (Render requires the field). On
	// cron_job_run_ended it is set when someone canceled the run, for
	// GraphQL's canceledBy alone (w3-routine/300): User is then that person,
	// and otherwise who triggered the run. Nil elsewhere.
	EndReason *EndReason
	// StallReason is why an OPEN deploy is not progressing (w4/m112) — the
	// operator's live diagnosis of the current revision's pods, carried on the
	// deploy_started row while the deploy is in flight. An observation, not a
	// verdict: a deploy carrying one may still go live.
	StallReason string
	// Status is a lifecycle-step fact's terminal outcome (w7/m66): build_ended /
	// pre_deploy_ended / job_run_ended / cron_job_run_ended carry
	// succeeded|failed|canceled; empty for the started/observed kinds and every
	// other type. On cron_job_run_ended it is the only place a run's outcome
	// reaches the feed — the canceled value in particular, since the intent
	// verb that asked for the cancel is deliberately not an event (w4/m118).
	Status  string
	Trigger *Trigger // deploy_started only
	// Deploy details enriched for dashboard (w1/m47): deployed image, commit info, timing
	Image         string     // container image URI; empty for non-deploy events
	ImageSHA      string     // the digest Image resolved to when the deploy went live (w37/m1121); empty while unknown and wherever Image is
	CommitID      string     // git revision; empty for non-deploy events
	CommitMessage string     // commit description; empty for non-deploy events
	StartedAt     *time.Time // when deploy started executing; nil for non-deploy or not-yet-started
	FinishedAt    *time.Time // when deploy reached terminal status; nil for non-deploy or ongoing
	// suspender_added / suspender_removed: Actor is the suspender kind
	// ("user" for a human suspend, w4/391); the human rides in
	// SuspendedByUser / ResumedByUser as Render's {id, email}.
	Actor           string
	SuspendedByUser *core.UserRef
	ResumedByUser   *core.UserRef
	// server_restarted
	TriggeredByUser string
	// plan_changed: Render's required from/to plan name strings
	PlanFrom *string
	PlanTo   *string
	// instance_count_changed: Render's required from/to instance counts
	InstanceCountFrom *int32
	InstanceCountTo   *int32
	// autoscaling_config_changed: before and after min/max; nil = disabled
	AutoscalingMinFrom *int32
	AutoscalingMaxFrom *int32
	AutoscalingMinTo   *int32
	AutoscalingMaxTo   *int32
	// and each side's CPU and memory targets (w4/m335); nil = no such target,
	// or a row recorded before the targets were
	AutoscalingCPUFrom    *int32
	AutoscalingCPUTo      *int32
	AutoscalingMemoryFrom *int32
	AutoscalingMemoryTo   *int32
	// whether the from side's settings were running, not kept by a disable
	// (w4/597); nil on a side with none and on rows recorded before
	AutoscalingEnabledFrom *bool
	// service_moved (w6/m134): the before/after public prj-/evm- ids; nil = no
	// placement on that side, so assign, move, and unassign share one shape.
	ProjectFrom     *string
	ProjectTo       *string
	EnvironmentFrom *string
	EnvironmentTo   *string
	// Datastore configuration changes (w3/m82): the value the field was set TO.
	// postgres_ha_status_changed carries HighAvailabilityEnabled,
	// postgres_connection_pool_enabled_changed ConnectionPoolEnabled,
	// postgres_disk_size_changed DiskSizeGB (its before in DiskSizeFromGB),
	// and key_value_config_restart the resulting MaxmemoryPolicy/PersistenceMode
	// pair. postgres_read_replicas_changed carries both replica counts and the
	// postgres_upgrade_* facts both major versions (w4/m379); nil or empty on
	// rows recorded before them.
	HighAvailabilityEnabled *bool
	ConnectionPoolEnabled   *bool
	DiskAutoscalingEnabled  *bool
	DiskSizeGB              *int32
	MaxmemoryPolicy         *string
	PersistenceMode         *string
	ReadReplicasFrom        *int32
	ReadReplicasTo          *int32
	VersionFrom             string
	VersionTo               string
	// Durable fact details. ReasonCode is a closed public code, never a raw
	// Kubernetes or Git message.
	SnapshotCreatedAt *time.Time
	ReasonCode        string
	InstanceID        string
	FromCount         *int32
	ToCount           *int32
	// autoscaling_started (w33/m752): observed CPU and memory utilization
	// percentages and configured targets when the transition began.
	CurrentCPU    *int32
	TargetCPU     *int32
	CurrentMemory *int32
	TargetMemory  *int32
	// AutoscalingReason is Render's GraphQL AutoscalingReason (direction +
	// resource) on both autoscaling_started and autoscaling_ended (w37/034),
	// derived from the triggering transition's utilization metrics. REST and
	// MCP keep Render's public schemas unchanged (no reason object on either,
	// and no utilization integers on autoscaling_ended).
	AutoscalingReason *AutoscalingReason
	BranchFrom        string
	BranchTo          string
	CommitURL         string
	// cron_job_run_ended (w4/m114): the run's public crr- id (Render's
	// cronJobRunId) and, with ReasonCode non_zero_exit or oom_killed, the failed
	// run's container exit status.
	CronJobRunID string
	// User is Render's {id, email} user. On cron_job_run_ended (w4/631) it is
	// the canceler of a canceled run, else the user who triggered it; nil for a
	// scheduled run nobody canceled. On postgres_created, postgres_restarted,
	// postgres_connection_pool_enabled_changed and postgres_disk_size_changed
	// (w4/m379) it is the caller whose write the event records.
	// On server_restarted and disk_snapshot_restored it is TriggeredByUser with
	// an email, for GraphQL alone: Render's REST has no user there.
	User *core.UserRef
	// JobID is job_run_ended's job-… id, read back from its fact key.
	JobID    string
	ExitCode *int32
	// MemoryLimit is the memory a container was killed at: its plan's limit on
	// an OOM-killed server_failed (w8/m158), the killed container's recorded
	// limit from service_event_facts on an OOM-killed cron_job_run_ended
	// (w22/m848) or job_run_ended (w38/m1052; empty on pre-migration rows), or
	// the build's recorded limit on an OOM-killed build_ended (w33/m590).
	MemoryLimit string
	// HealthCheckResult is what the failing health check of a server_failed
	// whose ReasonCode is readiness_failed or health_check_restart last got
	// back, in Render's words (w6/m634, w5/m816); empty when none was
	// recorded.
	HealthCheckResult string
	// EvictionReason is why the kubelet evicted a server_failed instance
	// (w10/m780) or job_run_ended pod (w38/m1052) whose ReasonCode is evicted,
	// in Render's words.
	EvictionReason string
	// postgres_cluster_leader_changed (w2/m171): the instance that became
	// primary — Render's leaderId.
	LeaderID string
	// postgres_wal_archive_failed (w37/m1014): when WAL archive coverage ended
	// (last successful archival) — Render's coverageEnd.
	CoverageEnd *time.Time
	// System is true when the platform (not a person) changed HA
	// (postgres_ha_status_changed, w37/m1114). Nil today because every HA
	// change in bex is an explicit user write.
	System *bool
	// RuntimeInSeconds is the whole-second duration of a completed or failed
	// Postgres backup or PITR checkpoint (w37/m1114) — Render's runtimeInSeconds.
	RuntimeInSeconds *int32
	// SourceDatabaseID and RecoveryTargetTime are a postgres_restore_succeeded
	// event's source database id and optional PITR target time (w37/m1114) —
	// Render's sourceDatabaseId and targetTime.
	SourceDatabaseID   string
	RecoveryTargetTime *time.Time
	// service_disk_usage_high / _recovered (w2/m255), disk_snapshot_restored
	// (w2/064) and disk_created / _updated / _deleted (w3/m317): Render's disk
	// details. A disk event's size is DiskSizeGB, a resize's before DiskSizeFromGB.
	DiskID           string
	DiskName         string
	MountPath        string
	UsagePercent     *float64
	ThresholdPercent *float64
	DiskSizeFromGB   *int32
	// maintenance_mode_enabled's toggle and maintenance_mode_uri_updated's
	// before/after page (w3/m317).
	MaintenanceEnabled *bool
	MaintenanceURIFrom *string
	MaintenanceURITo   *string
	// auto_deploy_enabled / _disabled (w3/m317): Render's trigger after an
	// enable or before a disable, and why a disable happened.
	AutoDeployTrigger *string
	AutoDeployReason  *string
	// env_group_linked / _unlinked (w4/563): the group, by id and by its name
	// at the time. Empty on rows recorded before groups were named.
	EnvGroupID   string
	EnvGroupName string
	// display_name_changed's label before and after, and a custom_domain_*
	// event's hostname (w4/m337). Empty on rows recorded before them.
	DisplayNameFrom string
	DisplayNameTo   string
	Domain          string
	// edge_cache_enabled / _disabled / _purged (w9/m345): Render's trigger.
	// pipeline_minutes_exhausted carries its refused deploy's trigger in
	// Trigger, and DeployID is Render's buildId there (bex's build is its
	// deploy's own, as on deploy_ended's reason).
	EdgeCacheTrigger *EdgeCacheTrigger
	// zero_downtime_redeploy_started (w4/m504): why drain-guard handed the
	// service off its node (node_replacement | node_consolidation); mapped to
	// Render's string details.trigger on REST/MCP and details.redeployTrigger on
	// GraphQL.
	RedeployTrigger string
	// artifact_source_changed (w4/m510): the previously and newly linked build
	// source bds- ids; empty on the absent side (attach or detach).
	FromBuildSourceID string
	ToBuildSourceID   string
	// BuildID is Render's buildId (w4/m510, w4/710): for build_started,
	// build_ended and pipeline_minutes_exhausted, the deploy's bld- id, a
	// service's as a build-source carrier's (w6/m1167); for deploy_started and
	// deploy_ended, the build-source bld- id when the deploy shipped a linked
	// build source's build (empty otherwise); for artifact_fetch_failed, the
	// build-source bld- id that could not be fetched.
	BuildID string
	// DeployCommandExecutionID is pre_deploy_started's execution id: its
	// deploy's id re-kinded as dce- (w37/057), since bex's pre-deploy run is
	// its deploy's own. Empty on pre_deploy_ended, whose Render event names
	// no run (read live, w37/m890).
	DeployCommandExecutionID string
	Message                  string
	// render is the Render details REST and MCP send for the event's type. Only
	// the copy GraphQL's ServiceEventDetails resolves over carries it, so the
	// members REST derives per type read the same values there (w4/655).
	render *renderDetails
	// unhealthy is render's failureReason.unhealthy, on that same copy only:
	// GraphQL's flat unhealthy (w6/m634), null off a failed health check.
	unhealthy *string
	// backupFailureReason is render's backupFailureReason, on that same copy
	// only so GraphQL's resolver is a direct field return (w37/m1114).
	backupFailureReason string
}

// userRefs are the {id, email} user objects an event's details name — the
// ones resolveUsers fills, or clears when they name no person.
func (d *Details) userRefs() []**core.UserRef {
	refs := []**core.UserRef{&d.SuspendedByUser, &d.ResumedByUser, &d.User}
	if d.Trigger != nil {
		refs = append(refs, &d.Trigger.User)
	}
	if d.EdgeCacheTrigger != nil {
		refs = append(refs, &d.EdgeCacheTrigger.User)
	}
	return refs
}

// Event is the neutral projection every adapter renders. Cursor is the opaque
// position a client echoes back to resume — it encodes the feed's keyset
// (timestamp + row key), NOT the event id: the id is a hash of the source row,
// and a hash cannot be resumed from. It also outlives its row, so a cursor still
// pages correctly after the audit retention sweep deletes the event it named.
type Event struct {
	ID        string
	Type      string
	At        time.Time
	ServiceID string
	Details   Details
	Cursor    string
}

// Filter narrows List — the neutral shape the REST/GraphQL/MCP adapters translate
// Render's type/startTime/endTime/cursor/limit query params into.
type Filter struct {
	Types  []string // event types to include (any of); empty ⇒ all
	Since  time.Time
	Until  time.Time
	Cursor string
	Limit  int
	// OpenStart suppresses the legacy one-hour default for a cursor continuation.
	// MaxQueryHours still bounds the effective query when configured.
	OpenStart bool
	// Include marks Types as GraphQL's `include` list, the argument Render's
	// dashboard reads a service's events by (w1/m1201): with no Since the read
	// reaches the service's whole history, MaxQueryHours or not, and a Restart
	// is no deploy_started, as Render's Restart opens no deploy.
	Include bool
	// RenderTypesOnly lists only Render's list-events vocabulary
	// (renderListEventTypes), narrowed in the store query so a page stays full and
	// its cursor exact. REST sets it unless includeBexEvents=true (w22/m984);
	// GraphQL and MCP leave it false and list every type.
	RenderTypesOnly bool
}

// typeArg is the type filter's name where it is one string, several types
// joined by commas: REST and GraphQL's `type`, and list_events' eventTypes,
// which Render's handler joins into its REST list's `type`. The other is a
// list, GraphQL's include.
const typeArg = "type"

// FilterOf builds a Filter from the five params Render's endpoint takes, as
// every adapter has them (a query value, a GraphQL argument, an MCP tool
// field). One translator for all three, so a REST call and a tool call with
// the same params cannot page or refuse differently. Each eventTypes entry is
// read in Render's comma-separated wire form (splitTypes), so REST's
// `?type=a,b`, GraphQL's `type: "a,b"` and MCP's `eventTypes: ["a","b"]` all
// mean the same union. arg is the name the call sent them under, which a
// refusal gives back.
//
// It refuses what REST's request gate refuses, because GraphQL and MCP do not
// pass that gate and used to answer an empty list or the default window
// instead (w2/m1008): a type outside the vocabulary (KnownEventType), "" too, a
// bound that is present but not RFC3339 (nil is omitted, "" is not), a limit
// outside Render's 1-100 (0 is omitted, the default page, and an adapter
// hands an explicit zero as the first 1000, core.ZeroFirstThousand). A
// startTime after endTime is a window that holds no event, and Render lists
// none for it (read live 2026-12-25 and 2026-12-27, w6/m1173).
func FilterOf(arg string, eventTypes []string, startTime, endTime *string, cursor string, limit int) (Filter, error) {
	// Render's filter parser words a bound that does not parse
	// (core.FilterFieldTimes, w6/417).
	bounds, err := core.FilterFieldTimes.ParseArgs([]string{"startTime", "endTime"}, []*string{startTime, endTime})
	if err != nil {
		return Filter{}, err
	}
	return filterOf(arg, eventTypes, bounds[0], bounds[1], cursor, limit)
}

// filterOf is FilterOf past reading the bounds, for list_events, which reads
// them in Render's own words. A limit is 0 (absent, the default page),
// Render's 1-100, or the first 1000 a zero limit reads, as Render's answered
// 1000 of a service's 1,864 events (core.ZeroFirstThousand, w6/m1164).
func filterOf(arg string, eventTypes []string, since, until time.Time, cursor string, limit int) (Filter, error) {
	if err := core.ZeroFirstThousand.CheckPageLimit(limit); err != nil {
		return Filter{}, err
	}
	types, err := typesOf(arg, eventTypes)
	if err != nil {
		return Filter{}, err
	}
	return Filter{Types: types, Since: since, Until: until, Cursor: cursor, Limit: core.ZeroFirstThousand.PageLimitOrAbsent(limit)}, nil
}

// typesOf is the types a filter's entries name, each entry split at its commas
// (splitTypes) and each type kept once, or errUnknownEventType for the first
// the feed does not know.
func typesOf(arg string, entries []string) ([]string, error) {
	var types []string
	for i, entry := range entries {
		listed := splitTypes(entry)
		if j := slices.IndexFunc(listed, func(t string) bool { return !KnownEventType(t) }); j >= 0 {
			return nil, errUnknownEventType(arg, i, listed[j])
		}
		types = appendMissing(types, listed...)
	}
	return types, nil
}

// renderListEventTypes is Render's list-events `type` enum in the pinned
// OpenAPI's order (render-public-api-1.json eventTypeParam): what REST's
// request gate checks each type against.
var renderListEventTypes = sync.OnceValue(func() []string {
	var spec struct {
		Components struct {
			Parameters struct {
				EventType struct {
					Schema struct {
						AnyOf []struct {
							Enum []string `json:"enum"`
						} `json:"anyOf"`
					} `json:"schema"`
				} `json:"eventTypeParam"`
			} `json:"parameters"`
		} `json:"components"`
	}
	if err := json.Unmarshal(openapi.RenderPublicAPI, &spec); err != nil {
		panic("events: the pinned Render OpenAPI does not parse: " + err.Error())
	}
	anyOf := spec.Components.Parameters.EventType.Schema.AnyOf
	if len(anyOf) != 1 || len(anyOf[0].Enum) == 0 {
		panic("events: the pinned Render OpenAPI's eventTypeParam is not one enum")
	}
	return anyOf[0].Enum
})

// KnownEventType reports whether a type filter names a type REST's gate
// admits or one this feed serves. bex's own types (edge_cache_enabled, which
// the dashboard's edge-cache panel filters on over GraphQL; env_vars_changed)
// stay filterable on GraphQL and MCP, and on REST once includeBexEvents=true
// opts into them (the gate's judgeEventTypes, w22/m984), although REST's
// gate refuses them otherwise; a Render type bex does not emit answers an
// honest empty page.
func KnownEventType(t string) bool {
	if RenderEventType(t) {
		return true
	}
	f := pushDownOne(t)
	return len(f.Verbs)+len(f.Phases)+len(f.FactTypes) > 0
}

// FilterTypes is every type KnownEventType takes: Render's, in its enum's
// order, then bex's own by name.
var FilterTypes = sync.OnceValue(func() []string {
	own := slices.Concat(allFactTypes, slices.Collect(maps.Values(eventTypes)), slices.Collect(maps.Keys(selectiveTypes)))
	slices.Sort(own)
	return appendMissing(slices.Clone(renderListEventTypes()), own...)
})

// errUnknownEventType refuses a type the feed does not know under the name
// the call sent it as: a `type` in Render's sentence (RefuseEventType), or an
// entry of GraphQL's include, bex's own argument, `include[1] must be one of
// …` with Render's types in the pinned OpenAPI's order (w34-routine/582).
func errUnknownEventType(arg string, entry int, sent string) error {
	if arg == typeArg {
		return RefuseEventType(sent)
	}
	return core.BadEntry(arg, entry, "must be one of "+strings.Join(renderListEventTypes(), "|"))
}

// RenderEventType reports whether t is one of Render's list-events types,
// the vocabulary REST's `type` takes unless includeBexEvents=true opts into
// bex's own (KnownEventType).
func RenderEventType(t string) bool { return slices.Contains(renderListEventTypes(), t) }

// RefuseEventType is Render's refusal of an event type its list does not
// know, a blank piece, a padded one and one in another case included (read
// live 2026-12-25, w6/422): 400 `event type is invalid: <v>`. It repeats the
// type only when it is made of an id's characters (core.IDCharacters,
// ADR006) or is one of the feed's own, as a bex type REST refuses without
// includeBexEvents is, where Render repeats any value as sent.
func RefuseEventType(t string) error {
	if core.IDCharacters.MatchString(t) || KnownEventType(t) {
		return core.BadRequestSentence("event type is invalid: " + t)
	}
	return core.BadRequestSentence("event type is invalid")
}

// splitTypes reads Render's `type` filter wire form: one type, or several
// separated by commas, each taken as sent. Render's REST parameter declares a
// single enum value, but the API accepts a comma-joined list — which is
// exactly how Render's own MCP server drives it
// (render-oss/render-mcp-server pkg/event/tools.go: list_events sends
// strings.Join(eventTypes, ",") as one `type` param). A blank or padded entry
// stays one, so filterOf refuses it as Render refuses `?type=`, a stray comma
// and ` deploy_ended`, never read as no type constraint (w34-routine/581,
// w6/422).
func splitTypes(raw string) []string { return strings.Split(raw, ",") }

// pageLimit is a filter's page size: Render's default page when the caller
// named none, and at most Render's 100.
func pageLimit(limit int) int { return core.PageLimitOrAbsent(limit) }

// Service is the events feature. Store nil (BEX_CP_DB_URI unset) ⇒ every read
// reports core.ErrEventsUnavailable: the feed's sources are control-plane
// tables, so there is nothing to degrade to.
type Service struct {
	*core.Base
	Store EventStore
	// Identities resolves suspender/trigger user emails for the {id, email}
	// user objects on event details (w4/391); nil leaves emails empty.
	Identities core.EmailLookup
	// UserIDs answers those users' ids as Render's usr- (w5/m277); optional,
	// nil leaves the subject.
	UserIDs core.UserIDLookup
	// MaxQueryHours, when positive, is how far back from a window's end (or
	// now, when the end is open or later) a read reaches (BEX_MAX_QUERY_HOURS):
	// an older start is clamped to it, as logs and metrics clamp theirs
	// (core.CapQueryStart, w8/374, w6/m869), because Render documents no range
	// limit for events (w2/m1008). Applied HERE, so all three surfaces clamp
	// alike.
	MaxQueryHours int
}

const (
	EventIDInvalidCode    = "EVENT_ID_INVALID"
	EventNotFoundCode     = "EVENT_NOT_FOUND"
	DatabaseIDInvalidCode = "DATABASE_ID_INVALID"
)

// List returns a service's activity feed, newest first (Render's
// GET /services/{id}/events). A hand-applied App has no control-plane row, hence
// no deploys and no audit target: an empty feed, not an error — the deploy-history
// precedent.
func (s *Service) List(ctx context.Context, service string, filter Filter) ([]Event, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanViewActivity, service)
	if err != nil {
		return nil, err
	}
	return s.listFetched(ctx, a, filter)
}

// listWith is List for an adapter whose arguments FilterOf may refuse: it
// authorizes first, so a caller who may not read the feed reads that refusal
// and never learns which argument was wrong, then builds the filter.
func (s *Service) listWith(ctx context.Context, service string, filter func() (Filter, error)) ([]Event, error) {
	a, err := s.AuthorizeAppAs(ctx, "events.List", core.RelCanViewActivity, service)
	if err != nil {
		return nil, err
	}
	f, err := filter()
	if err != nil {
		return nil, err
	}
	return s.listFetched(ctx, a, f)
}

// listFetched is List for a service the caller already authorized, which
// AuthorizeApp returns only while no delete was accepted. Adapters authorize
// first (AuthorizeAppAs with the List verb) so an unauthorized caller reads
// the authz refusal before any filter argument is judged.
func (s *Service) listFetched(ctx context.Context, a *appv1alpha1.App, filter Filter) ([]Event, error) {
	if s.Store == nil {
		return nil, core.ErrEventsUnavailable
	}
	since, until := filter.Since, filter.Until
	if since.IsZero() && !filter.Include {
		if !filter.OpenStart {
			since = s.Now().Add(-DefaultWindow)
		} else if s.MaxQueryHours > 0 {
			if until.IsZero() {
				until = s.Now()
			}
			since = until.Add(-time.Duration(s.MaxQueryHours) * time.Hour)
		}
	}
	since = core.CapQueryStart(s.MaxQueryHours, s.Now(), since, until)
	after, err := core.DecodeKeysetCursor(filter.Cursor)
	if err != nil {
		return nil, err
	}
	appID := a.Labels[store.LabelAppID]
	if appID == "" {
		return []Event{}, nil
	}
	types := filter.Types
	if filter.RenderTypesOnly {
		if types = renderTypesIn(types); len(types) == 0 {
			return []Event{}, nil
		}
	}
	f := pushDown(types)
	f.WithoutRestarts = filter.Include
	f.Since, f.Until, f.AfterAt, f.AfterKey, f.Limit = since, until, after.At, after.Key, filter.Limit
	rows, err := s.Store.ListServiceEvents(ctx, appID, a.Labels[core.LabelTenant], f)
	if err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(rows))
	for _, r := range rows {
		// The service's own id, not the name that addressed it: an event lists
		// the serviceId GET /v1/events/{id} answers (w8/380).
		ev := view(r, appID)
		withoutGitImage(&ev, r, a)
		withMemoryLimit(&ev, r, a)
		out = append(out, ev)
	}
	s.resolveUsers(ctx, out)
	return out, nil
}

// resolveUsers names the person behind each {id, email} user object and each
// triggering user (namePeople), with their email (w4/391) and the usr- id the
// members list answers for them (w5/m277). A lookup failure never fails the
// feed.
//
// A scoped API key without View workspace members (core.KeyWorkspaceMembers),
// the permission that lists the workspace's people and their emails, reads no
// email here — the same rule as a deploy's trigger user or a credential's
// creator (w1/m756): the feed still reads, with ids resolving and emails left
// empty, the identity-outage shape.
//
// A deploy_ended reason's canceledBy (w1/m762) names the person as a
// deploy's own canceledBy does, in the same read: only a person with an
// email, so it is null for an account since deleted, a failed lookup and a
// key without View workspace members.
func (s *Service) resolveUsers(ctx context.Context, events []Event) {
	var emails core.EmailLookup = s.Identities
	if granted, err := s.KeyGrantAllows(ctx, core.KeyWorkspaceMembers); err != nil || !granted {
		emails = nil
	}
	var refs, cancelers []**core.UserRef
	triggered := make([]*string, 0, len(events))
	for i := range events {
		d := &events[i].Details
		refs = append(refs, d.userRefs()...)
		triggered = append(triggered, &d.TriggeredByUser)
		if d.EndReason != nil {
			cancelers = append(cancelers, &d.EndReason.CanceledBy)
		}
	}
	named := s.namePeople(ctx, emails, slices.Concat(refs, cancelers), triggered)
	for _, canceler := range cancelers {
		if *canceler != nil && (!named || (*canceler).Email == "") {
			*canceler = nil
		}
	}
}

// namePeople names the person behind each user object and subject, in one
// read of each lookup (core.ResolveUserRefs): a person's subject by their usr-
// id and email, and a bex API key's client id by its creator's, as a deploy
// that key opened names them since w1/m805 (core.KeyCreatorSubjects, w37/m948).
// The creators cost a second read only on a page that names a key. A key's
// row names its creator however old it is: an audit row stores the key, and so
// does a deploy from before w1/m805.
//
// What names no person once the user ids are read is cleared, as a deploy
// names nobody for it: a key with no recorded creator, a revoked key, a key
// whose creator is gone, any other client. No event answers a raw OAuth client
// or identity UUID as a user. When the user ids cannot be read, everything
// stays as stored and namePeople reports false.
func (s *Service) namePeople(ctx context.Context, emails core.EmailLookup, slots []**core.UserRef, subjects []*string) bool {
	var live []**core.UserRef
	var refs []*core.UserRef
	var stored []string // each live ref's subject before it is named
	for _, slot := range slots {
		if *slot != nil {
			live, refs, stored = append(live, slot), append(refs, *slot), append(stored, (*slot).ID)
		}
	}
	extra := make([]string, len(subjects))
	for i, subject := range subjects {
		extra[i] = *subject
	}
	public := core.ResolveUserRefs(ctx, emails, s.UserIDs, refs, extra...)
	if public == nil {
		return false
	}
	var keys []string
	for _, subject := range slices.Concat(stored, extra) {
		if _, person := public[subject]; !person && subject != "" && !store.DeletedSubject(subject) {
			keys = append(keys, subject)
		}
	}
	var creators, creatorIDs map[string]string
	if s.Base != nil {
		creators = core.KeyCreatorSubjects(ctx, s.KeyCreators, keys)
	}
	if len(creators) > 0 {
		var creatorRefs []*core.UserRef
		for i, ref := range refs {
			if creator, ok := creators[stored[i]]; ok {
				ref.ID, ref.Email = creator, ""
				creatorRefs = append(creatorRefs, ref)
			}
		}
		creatorIDs = core.ResolveUserRefs(ctx, emails, s.UserIDs, creatorRefs, slices.Collect(maps.Values(creators))...)
	}
	// person is the usr- id of the person behind a stored subject, or "".
	person := func(subject string) string {
		if id, ok := public[subject]; ok {
			return id
		}
		return creatorIDs[creators[subject]]
	}
	for i, slot := range live {
		if person(stored[i]) == "" {
			*slot = nil
		}
	}
	for _, subject := range subjects {
		if *subject != "" {
			*subject = person(*subject)
		}
	}
	return true
}

// Get returns one globally-addressed event by its stable evt-… id. An explicit
// ownerId (or a workspace the request already names) scopes the lookup as
// before. Otherwise the event's OWN workspace does (w4/m172), so a member of
// several workspaces hydrates a webhook's evt-… id without guessing ownerId.
// A caller outside the event's workspace gets Authorize's 403, and an id that
// never existed a 404 (ADR072's by-id matrix).
func (s *Service) Get(ctx context.Context, eventID string) (Event, error) {
	kind, ok := ids.KindOf(eventID)
	validID := ok && kind == ids.Event
	if validID && s.Store != nil {
		var err error
		if ctx, err = s.scopeEvent(ctx, eventID); err != nil {
			return Event{}, err
		}
	}
	if err := s.Authorize(ctx, core.RelCanViewActivity); err != nil {
		return Event{}, err
	}
	if !validID {
		return Event{}, core.NewBadRequestError(EventIDInvalidCode, "event id must be a valid evt-… identifier", nil)
	}
	if s.Store == nil {
		return Event{}, core.ErrEventsUnavailable
	}
	lookup, err := s.Store.GetServiceEvent(ctx, s.WorkspaceOrDefault(ctx), eventID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Event{}, eventNotFound(eventID)
		}
		return Event{}, err
	}
	event := view(lookup.Event, lookup.ServiceID)
	// The service is read only when the event needs it, best effort: a service
	// that is gone leaves only the event's own commit to tell a Git-backed
	// deploy, and no plan for an OOM's memory limit.
	var a *appv1alpha1.App
	if memoryKilled(event) || (isDeployEvent(event) && event.Details.Image != "" && event.Details.CommitID == "") {
		if got, err := s.GetApp(ctx, core.RelCanView, lookup.ServiceID); err == nil {
			a = got
		}
	}
	withoutGitImage(&event, lookup.Event, a)
	withMemoryLimit(&event, lookup.Event, a)
	page := []Event{event}
	s.resolveUsers(ctx, page)
	event = page[0]
	// The trigger indexes every safe source row, while this package owns the
	// closed public vocabulary. An indexed-but-unmapped audit effect stays hidden
	// exactly as it does in List and webhook dispatch.
	if event.Type == "" || event.ID != eventID {
		return Event{}, eventNotFound(eventID)
	}
	return event, nil
}

// DatabaseFilter narrows ListDatabase: Render's databaseEvents arguments
// (w37/m969).
type DatabaseFilter struct {
	// Types are the event types to include (Render's include); empty ⇒ all.
	Types []string
	// After and Before bound the events' time inclusively. A zero After is
	// DefaultWindow before now, as serviceEvents' startTime; a zero Before is
	// open.
	After  time.Time
	Before time.Time
	Limit  int
	// Ascending reads oldest first; Render's dashboard reads newest first.
	Ascending bool
}

// DatabasePage is Render's databaseEvents answer.
type DatabasePage struct {
	Events  []Event
	HasMore bool
	// Cursor is when the first event the page left out happened, in
	// RFC3339 to the nanosecond: the bound the next page passes, as before
	// (as after when ascending), which may repeat events of that instant (a
	// client drops them by id). Empty when nothing is left.
	Cursor string
}

// ListDatabase returns a managed Postgres's events, newest first (Render's
// databaseEvents, w37/m969): its datastore audit effects and its observed
// facts, each the Event Get answers for its evt- id. A caller who cannot view
// the database's activity is refused as List refuses one for a service. Render
// has no REST or MCP list of a database's events, so GraphQL alone serves it.
func (s *Service) ListDatabase(ctx context.Context, databaseID string, filter DatabaseFilter) (DatabasePage, error) {
	d, err := s.authorizeDatabaseForEvents(ctx, "events.ListDatabase", databaseID)
	if err != nil {
		return DatabasePage{}, err
	}
	return s.listDatabaseFetched(ctx, d, filter)
}

// authorizeDatabaseForEvents is ListDatabase's head: the workspace gate, the
// id-shape refusal, and the database's own authorization, in that order. The
// GraphQL adapter runs it before judging after/before so an unauthorized
// caller reads the authz refusal, never a bound's 400. The verb is explicit
// so every path audits as events.ListDatabase, as the s.ListDatabase call
// recorded, instead of a closure's frame.
func (s *Service) authorizeDatabaseForEvents(ctx context.Context, verb, databaseID string) (*appv1alpha1.Database, error) {
	if kind, ok := ids.KindOf(databaseID); !ok || kind != ids.Postgres {
		if err := s.AuthorizeAs(ctx, verb, core.RelCanViewActivity); err != nil {
			return nil, err
		}
		return nil, core.NewBadRequestError(DatabaseIDInvalidCode,
			"databaseId must be a managed Postgres's dpg-… id", map[string]any{"databaseId": databaseID})
	}
	d, err := s.AuthorizeDatabaseAs(ctx, verb, core.RelCanViewActivity, databaseID)
	if err != nil {
		return nil, err
	}
	if err := core.NotFoundIfDeleting(d); err != nil {
		return nil, err
	}
	return d, nil
}

// listDatabaseFetched is ListDatabase past authorization: the window and the
// read.
func (s *Service) listDatabaseFetched(ctx context.Context, d *appv1alpha1.Database, filter DatabaseFilter) (DatabasePage, error) {
	if s.Store == nil {
		return DatabasePage{}, core.ErrEventsUnavailable
	}
	since := filter.After
	if since.IsZero() {
		since = s.Now().Add(-DefaultWindow)
	}
	since = core.CapQueryStart(s.MaxQueryHours, s.Now(), since, filter.Before)
	page := DatabasePage{Events: []Event{}}
	// An unlabelled Database records no workspace's events, as a
	// hand-applied App has no feed.
	workspace := d.Labels[core.LabelTenant]
	if workspace == "" {
		return page, nil
	}
	f := databasePushDown(filter.Types)
	limit := pageLimit(filter.Limit)
	f.Since, f.Until, f.Ascending, f.Limit = since, filter.Before, filter.Ascending, limit+1
	rows, err := s.Store.ListDatabaseEvents(ctx, workspace, d.Name, f)
	if err != nil {
		return DatabasePage{}, err
	}
	if len(rows) > limit {
		next := rows[limit].Event.At.UTC().Format(time.RFC3339Nano)
		page.HasMore, page.Cursor, rows = true, next, rows[:limit]
	}
	for _, r := range rows {
		if ev := view(r.Event, r.ServiceID); ev.Type != "" {
			page.Events = append(page.Events, ev)
		}
	}
	s.resolveUsers(ctx, page.Events)
	return page, nil
}

// databaseVerbs are the datastore audit verbs a database's events come from.
var databaseVerbs = slices.Sorted(maps.Keys(databaseAuditEventTypes))

// databasePushDown is pushDown for a database's two sources: the audit verbs
// and the fact types that produce the types asked for. No types reads every
// verb and every fact; an unknown type reads nothing of either.
func databasePushDown(types []string) store.DatabaseEventFilter {
	if len(types) == 0 {
		return store.DatabaseEventFilter{Verbs: databaseVerbs}
	}
	f := store.DatabaseEventFilter{Verbs: []string{}, FactTypes: []string{}}
	for _, verb := range databaseVerbs {
		if slices.Contains(types, databaseAuditEventTypes[verb]) {
			f.Verbs = append(f.Verbs, verb)
		}
	}
	for _, t := range types {
		f.FactTypes = appendMissing(f.FactTypes, t)
	}
	return f
}

// scopeEvent routes an unscoped Get to the event's own workspace. The same id
// can be indexed under several workspaces (a workspace:default audit row is
// attributed to every matching owner); core.Base.ScopeByID chooses among them.
func (s *Service) scopeEvent(ctx context.Context, eventID string) (context.Context, error) {
	return s.ScopeByID(ctx, "", func(ctx context.Context) ([]string, error) {
		return s.Store.ServiceEventWorkspaces(ctx, eventID)
	})
}

func eventNotFound(eventID string) error {
	return core.NewNotFoundError(EventNotFoundCode, "event not found", map[string]any{"id": eventID})
}

// withoutGitImage drops a deploy event's image and its digest when the deploy
// was built from source, judged from the deploy row's recorded provenance
// rather than the service's mutable current Spec (w36/m834 t004). Only deploy
// events: another event's image, such as image_pull_failed's imageURL, is a
// different fact Render requires.
func withoutGitImage(ev *Event, r store.ServiceEventRow, a *appv1alpha1.App) {
	if isDeployEvent(*ev) && store.DeployGitBacked(r.DeployRepo, cmp.Or(r.CommitID, ev.Details.CommitID), "", cmp.Or(r.Image, ev.Details.Image), core.DeploysBuilds(a)) {
		ev.Details.Image, ev.Details.ImageSHA = "", ""
	}
}

func isDeployEvent(ev Event) bool {
	return ev.Type == TypeDeployStarted || ev.Type == TypeDeployEnded
}

// view projects one composed store row onto the Render event vocabulary. The id
// is DERIVED from the source row (ids.Derive), never minted: a client pages,
// re-fetches and dedupes on it, so the same source row must yield the same evt-…
// id on every read, forever.
func view(r store.ServiceEventRow, service string) Event {
	ev := Event{
		ID:        ids.Derive(ids.Event, r.Key),
		At:        r.At,
		ServiceID: service,
		Cursor:    core.EncodeKeysetCursor(r.At, r.Key),
	}
	switch r.Source {
	case store.EventSourceDeploy:
		viewDeploy(&ev, r)
	case store.EventSourceAudit:
		viewAudit(&ev, r)
	case store.EventSourceFact:
		viewFact(&ev, r)
	}
	return ev
}

// viewDeploy fills a deploy row: deploy_started while the deploy is open,
// deploy_ended once it is terminal.
func viewDeploy(ev *Event, r store.ServiceEventRow) {
	ev.Details.DeployID = r.DeployID
	ev.Details.BuildID = r.DeployBuildID
	// Enrich with deploy details for dashboard display (w1/m47)
	ev.Details.Image = store.PublicImageRef(r.Image)
	if ev.Details.Image != "" {
		// Render's image.sha rides with the image, as on Deploy.imageSha.
		ev.Details.ImageSHA = r.ImageSHA
	}
	ev.Details.CommitID = r.CommitID
	ev.Details.CommitMessage = r.CommitMessage
	ev.Details.StartedAt = r.StartedAt
	ev.Details.FinishedAt = r.FinishedAt
	// Same field server_restarted uses: the opener's identity subject
	// (empty for unattributed git/hook triggers and a first deploy) — w4/072.
	ev.Details.TriggeredByUser = deployOpener(r)
	if r.Phase == store.EventPhaseStarted {
		ev.Type = TypeDeployStarted
		ev.Details.Trigger = deployTrigger(r)
		// w4/m112: while this deploy is still open, say why it is not
		// progressing — the same column the deploy detail page reads, so
		// the two surfaces cannot disagree. The store clears it as the row
		// goes terminal, at which point the ended row's failureReason
		// above owns the story.
		ev.Details.StallReason = r.StallReason
	} else {
		ev.Type = TypeDeployEnded
		ev.Details.DeployStatus = store.RenderDeployStatus(r.Status)
		ev.Details.PreDeployStatus = r.PreDeployStatus
		// The richer status and the reason ride only on failures (w1/m138):
		// Render's succeeded/canceled already badge unambiguously. Gated on
		// the closed failure vocabulary, not on "not succeeded" — an
		// unrecognized status string must never be echoed onto a surface
		// (TestEventsNeverCarryValues).
		if store.DeployFailureStatus(r.Status) {
			ev.Details.FullDeployStatus = r.Status
			ev.Details.FailureReason = r.FailureReason
		}
		// w4/089: a supersede cancel carries a neutral cancelReason (+
		// reasonCode) so the events feed can tell it apart from a user
		// cancel, which leaves both empty.
		if r.CancelReason != "" {
			ev.Details.CancelReason = r.CancelReason
			ev.Details.ReasonCode = r.ReasonCode
		}
		ev.Details.EndReason = deployEndReason(r)
	}
}

// viewAudit fills an audit row: its verb names the type, and the type names
// the details the row carries.
func viewAudit(ev *Event, r store.ServiceEventRow) {
	ev.Type = eventTypes[r.Verb]
	if ev.Type == "" {
		ev.Type = databaseAuditEventTypes[r.Verb]
	}
	actor := r.Caller
	if r.ServiceEventActor != nil {
		actor = *r.ServiceEventActor
	}
	// Only disk verbs record a disk (w2/064, w3/m317).
	if r.DiskID != nil {
		ev.Details.DiskID = *r.DiskID
	}
	switch ev.Type {
	case TypeSuspenderAdded, TypeSuspenderRemoved:
		if actor != "" {
			ev.Details.Actor = "user"
			if ev.Type == TypeSuspenderAdded {
				ev.Details.SuspendedByUser = callerRef(actor)
			} else {
				ev.Details.ResumedByUser = callerRef(actor)
			}
		}
		// A Resume of a service only a crash loop held is that hold's lift,
		// resumed by its caller, not a hold of the caller's (w37/028).
		if r.Verb == core.AuditVerbResume && r.SuspenderActor != nil && *r.SuspenderActor == core.SuspenderCrashLoop {
			ev.Details.Actor = core.SuspenderCrashLoop
		}
	case TypeServerRestarted, TypeDiskSnapshotRestored:
		ev.Details.TriggeredByUser, ev.Details.User = actor, callerRef(actor)
		if ev.Type == TypeDiskSnapshotRestored {
			ev.Details.InstanceID = ev.ServiceID
			ev.Details.SnapshotCreatedAt = r.DiskSnapshotCreatedAt
		}
	case TypePlanChanged:
		ev.Details.PlanFrom = r.PlanFrom
		ev.Details.PlanTo = r.PlanTo
	case TypeInstanceCountChanged:
		ev.Details.InstanceCountFrom = r.InstanceCountFrom
		ev.Details.InstanceCountTo = r.InstanceCountTo
	case TypeAutoscalingConfigChanged:
		ev.Details.AutoscalingMinFrom = r.AutoscalingMinFrom
		ev.Details.AutoscalingMaxFrom = r.AutoscalingMaxFrom
		ev.Details.AutoscalingMinTo = r.AutoscalingMinTo
		ev.Details.AutoscalingMaxTo = r.AutoscalingMaxTo
		ev.Details.AutoscalingCPUFrom, ev.Details.AutoscalingCPUTo = r.AutoscalingCPUFrom, r.AutoscalingCPUTo
		ev.Details.AutoscalingMemoryFrom, ev.Details.AutoscalingMemoryTo = r.AutoscalingMemoryFrom, r.AutoscalingMemoryTo
		ev.Details.AutoscalingEnabledFrom = r.AutoscalingEnabledFrom
	case TypeServiceMoved:
		ev.Details.ProjectFrom = r.ProjectFrom
		ev.Details.ProjectTo = r.ProjectTo
		if r.EnvironmentFrom != nil {
			environmentID := ids.EnvironmentPublicID(*r.EnvironmentFrom)
			ev.Details.EnvironmentFrom = &environmentID
		}
		if r.EnvironmentTo != nil {
			environmentID := ids.EnvironmentPublicID(*r.EnvironmentTo)
			ev.Details.EnvironmentTo = &environmentID
		}
	case TypePostgresCreated, TypePostgresRestarted:
		ev.Details.User = callerRef(r.Caller)
	case TypePostgresHAStatusChanged:
		ev.Details.HighAvailabilityEnabled = r.HighAvailabilityEnabled
		ev.Details.User = callerRef(actor)
	case TypePostgresBackupStarted:
		ev.Details.User = callerRef(actor)
	case TypePostgresConnectionPoolEnabledChanged:
		ev.Details.ConnectionPoolEnabled, ev.Details.User = r.ConnectionPoolEnabled, callerRef(r.Caller)
	case TypePostgresDiskAutoscalingEnabledChanged:
		ev.Details.DiskAutoscalingEnabled = r.DiskAutoscalingEnabled
	case TypePostgresDiskSizeChanged:
		ev.Details.DiskSizeFromGB, ev.Details.DiskSizeGB, ev.Details.User = r.DiskSizeFromGB, r.DiskSizeGB, callerRef(r.Caller)
	case TypePostgresReadReplicasChanged:
		ev.Details.ReadReplicasFrom, ev.Details.ReadReplicasTo = r.ReadReplicasFrom, r.ReadReplicasTo
	case TypeDiskCreated, TypeDiskUpdated, TypeDiskDeleted:
		ev.Details.DiskSizeFromGB, ev.Details.DiskSizeGB = r.DiskSizeFromGB, r.DiskSizeGB
	case TypeMaintenanceModeEnabled:
		ev.Details.MaintenanceEnabled = r.MaintenanceModeTo
	case TypeMaintenanceModeURIUpdated:
		ev.Details.MaintenanceURIFrom, ev.Details.MaintenanceURITo = r.MaintenanceURIFrom, r.MaintenanceURITo
	case TypeEnvGroupLinked, TypeEnvGroupUnlinked:
		if r.EnvGroupID != nil {
			ev.Details.EnvGroupID = *r.EnvGroupID
		}
		if r.EnvGroupName != nil {
			ev.Details.EnvGroupName = *r.EnvGroupName
		}
	case TypeDisplayNameChanged:
		if r.DisplayNameFrom != nil && r.DisplayNameTo != nil {
			ev.Details.DisplayNameFrom, ev.Details.DisplayNameTo = *r.DisplayNameFrom, *r.DisplayNameTo
		}
	case TypeArtifactSourceChanged:
		if r.BuildSourceFrom == nil && r.BuildSourceTo == nil {
			// Pre-w4/m510 apps.LinkBuildSource rows carried neither side
			// (their sibling feed_only SetSourceAndRegistryCredential row
			// is already the service event). Drop here so Get answers 404.
			ev.Type = ""
			break
		}
		if r.BuildSourceFrom != nil {
			ev.Details.FromBuildSourceID = *r.BuildSourceFrom
		}
		if r.BuildSourceTo != nil {
			ev.Details.ToBuildSourceID = *r.BuildSourceTo
		}
	case TypeCustomDomainAdded, TypeCustomDomainRemoved, TypeCustomDomainVerified:
		if r.Domain != nil {
			ev.Details.Domain = *r.Domain
		}
	case TypeKeyValueConfigRestart:
		ev.Details.MaxmemoryPolicy = r.MaxmemoryPolicy
		ev.Details.PersistenceMode = r.PersistenceMode
	case TypeEdgeCacheEnabled, TypeEdgeCachePurged:
		// A profile save names the way it turned the cache (w9/m345);
		// one that left it as it was is no event, and Get answers 404.
		if slices.Contains(core.EdgeCacheToggleVerbs, r.Verb) {
			ev.Type, _ = store.ToggleEvent(r.EdgeCacheEnabledTo, TypeEdgeCacheEnabled, TypeEdgeCacheDisabled)
		}
		ev.Details.EdgeCacheTrigger = &EdgeCacheTrigger{System: r.Verb == core.AuditVerbSetPlanEdgeCache, User: callerRef(r.Caller)}
	case TypeAutoDeployChanged:
		// Discriminate: new rows carry the boolean; legacy rows keep the bex name.
		if t, ok := store.ToggleEvent(r.AutoDeployEnabled, TypeAutoDeployEnabled, TypeAutoDeployDisabled); ok {
			ev.Type = t
		}
		ev.Details.AutoDeployTrigger, ev.Details.AutoDeployReason = r.AutoDeployTrigger, r.AutoDeployReason
	}
}

// viewFact fills a fact row: the platform recorded its type and details.
func viewFact(ev *Event, r store.ServiceEventRow) {
	ev.Type = r.FactType
	ev.Details.DeployID = r.DeployID
	ev.Details.Image = store.PublicImageRef(r.Image)
	ev.Details.CommitID = r.CommitID
	ev.Details.ReasonCode = r.ReasonCode
	ev.Details.CancelReason = r.CancelReason
	ev.Details.InstanceID = r.InstanceID
	ev.Details.FromCount = r.FromCount
	ev.Details.ToCount = r.ToCount
	ev.Details.BranchFrom = r.BranchFrom
	ev.Details.BranchTo = r.BranchTo
	ev.Details.CommitURL = r.CommitURL
	ev.Details.Status = r.FactStatus
	ev.Details.CronJobRunID = r.FactRunID
	if ev.Type == TypeCronJobRunEnded || ev.Type == TypePostgresUpgradeStarted ||
		ev.Type == TypePostgresBackupCompleted || ev.Type == TypePostgresBackupFailed {
		ev.Details.User = callerRef(r.Caller)
	}
	if ev.Type == TypeCronJobRunStarted && r.FactRunID == "" {
		if name, ok := store.CronRunNameFromStartedKey(r.Key); ok {
			ev.Details.CronJobRunID = ids.Derive(ids.CronRun, name)
		}
	}
	ev.Details.ExitCode = r.FactExitCode
	ev.Details.LeaderID = r.LeaderID
	ev.Details.VersionFrom, ev.Details.VersionTo = r.VersionFrom, r.VersionTo
	if u := r.DiskUsage; u != nil {
		usage, threshold := u.UsagePercent, u.ThresholdPercent
		ev.Details.DiskID, ev.Details.DiskName, ev.Details.MountPath = u.DiskID, u.DiskName, u.MountPath
		ev.Details.UsagePercent, ev.Details.ThresholdPercent = &usage, &threshold
	}
	switch ev.Type {
	case TypeBuildStarted:
		// w4/710: build_started sends Render's required buildId (its
		// deploy's bld- id, a service's as a build-source carrier's,
		// w6/m1167) and its deploy's trigger (w4/639).
		ev.Details.BuildID = store.DeployBuildID(r.DeployID)
		ev.Details.Trigger = deployTrigger(r)
	case TypeBuildEnded:
		ev.Details.BuildID = store.DeployBuildID(r.DeployID)
		ev.Details.EndReason = buildEndReason(r)
		// GraphQL reads the limit beside reasonCode oom_killed, as it
		// does on server_failed.
		ev.Details.MemoryLimit = r.BuildMemoryLimit
	case TypePreDeployStarted:
		ev.Details.DeployCommandExecutionID, _ = ids.Rekind(ids.DeployCommandExecution, r.DeployID)
	case TypePreDeployEnded:
		ev.Details.EndReason = preDeployEndReason(r)
	case TypePipelineMinutesExhausted:
		// The build and trigger of the deploy whose build was refused
		// (w9/m345); the store joins that deploy's row.
		ev.Details.BuildID = store.DeployBuildID(r.DeployID)
		ev.Details.Trigger = deployTrigger(r)
	case TypeZeroDowntimeRedeployStarted:
		ev.Details.RedeployTrigger = r.ReasonCode
		ev.Details.ReasonCode = ""
	case TypeZeroDowntimeRedeployEnded:
		ev.Details.ReasonCode = ""
	case TypeSuspenderAdded, TypeSuspenderRemoved:
		// A platform hold: the fact's reason is the suspender kind,
		// Render's required actor (w5/m776).
		ev.Details.Actor = r.ReasonCode
		ev.Details.ReasonCode = ""
	case TypeArtifactFetchFailed:
		ev.Details.BuildID = r.ArtifactBuildID
		ev.Details.Message = r.ArtifactMessage
	case TypeServerFailed:
		if r.ReasonCode == store.EventReasonEvicted {
			ev.Details.EvictionReason = r.ServerFailedMessage
		} else {
			ev.Details.HealthCheckResult = r.ServerFailedMessage
		}
	case TypeCronJobRunEnded:
		if r.ReasonCode == store.EventReasonOOMKilled {
			ev.Details.MemoryLimit = r.FactMemoryLimit
		}
		if by := callerRef(r.CanceledBy.Subject); by != nil {
			ev.Details.EndReason = &EndReason{CanceledBy: by}
		}
	case TypeJobRunEnded:
		// Feed keys carry the "fact:" prefix the SQL composition adds;
		// JobIDFromRunEndedKey reads the source key the jobs service
		// recorded, so trim the prefix first.
		ev.Details.JobID, _ = store.JobIDFromRunEndedKey(strings.TrimPrefix(r.Key, "fact:"))
		if r.FactStatus != store.EventStatusFailed {
			ev.Details.ReasonCode = ""
			ev.Details.ExitCode = nil
			break
		}
		switch r.ReasonCode {
		case store.EventReasonOOMKilled:
			ev.Details.MemoryLimit = r.FactMemoryLimit
		case store.EventReasonEvicted:
			ev.Details.EvictionReason = r.JobEvictionReason
		}
	case TypeImagePullFailed:
		ev.Details.Message = r.ImagePullMessage
	case TypeAutoscalingStarted:
		ev.Details.CurrentCPU = r.CurrentCPU
		ev.Details.TargetCPU = r.TargetCPU
		ev.Details.CurrentMemory = r.CurrentMemory
		ev.Details.TargetMemory = r.TargetMemory
		ev.Details.AutoscalingReason = deriveAutoscalingReason(
			r.FromCount, r.ToCount, r.CurrentCPU, r.TargetCPU, r.CurrentMemory, r.TargetMemory,
		)
	case TypeAutoscalingEnded:
		ev.Details.AutoscalingReason = deriveAutoscalingReason(
			r.FromCount, r.ToCount, r.CurrentCPU, r.TargetCPU, r.CurrentMemory, r.TargetMemory,
		)
	case TypePostgresWALArchiveFailed:
		ev.Details.CoverageEnd = r.WALCoverageEnd
	case TypePostgresBackupCompleted, TypePostgresBackupFailed,
		TypePostgresPITRCheckpointCompleted, TypePostgresPITRCheckpointFailed:
		ev.Details.RuntimeInSeconds = r.RuntimeSeconds
	case TypePostgresRestoreSucceeded:
		ev.Details.SourceDatabaseID = r.SourceDatabaseID
		ev.Details.RecoveryTargetTime = r.RecoveryTargetTime
	}
}

// deployTrigger is Render's deploy trigger object for a deploy row's trigger,
// opener, API client and clear-cache flag: deploy_started's, build_started's,
// and the refused deploy's on pipeline_minutes_exhausted.
func deployTrigger(r store.ServiceEventRow) *Trigger {
	t := &Trigger{
		FirstBuild: r.Trigger == store.TriggerCreate,
		// Render's envUpdated says an environment change caused this
		// rollout: an env var, secret file, or env-group write (w6/m51).
		// A settings save rolls as settings_change and reads false
		// (w8/m135). Manual stays false: nobody clicked Deploy.
		EnvUpdated: r.Trigger == store.TriggerConfigChange,
		// Only a dashboard Manual Deploy is manual (w4/413): an
		// API-key POST .../deploys is "api" with manual false, as
		// Render's own record reads.
		Manual:           r.Trigger == store.TriggerManual,
		ClearCache:       r.ClearCache,
		DeployHook:       r.Trigger == store.TriggerDeployHook,
		Rollback:         r.Trigger == store.TriggerRollback,
		DeployedByRender: r.Trigger == store.TriggerDeployedByRender,
		WithAPIKey:       r.TriggeredWithAPIKey,
		UserAgent:        r.TriggerUserAgent,
	}
	if t.Rollback {
		t.RollbackTargetDeployID = r.RollbackOf
	}
	if r.Trigger == store.TriggerNewCommit {
		t.NewCommit = r.CommitID
	}
	if r.Trigger == store.TriggerSettingsChange {
		t.UpdatedProperty = r.UpdatedProperty
	}
	t.User = callerRef(deployOpener(r))
	return t
}

// deployOpener is the subject a deploy's events name as who opened it, ""
// for a service's first deploy: Render's names no one on its deploy_started
// and build_started (read live, w37/070), as bex's deploy reads name no one
// for it (personTriggers in internal/deploys), so none of its events do.
func deployOpener(r store.ServiceEventRow) string {
	if r.Trigger == store.TriggerCreate {
		return ""
	}
	return r.Caller
}

// callerRef is the {id, email} user a row's caller names, nil when the row
// records none.
func callerRef(subject string) *core.UserRef {
	if subject == "" {
		return nil
	}
	return &core.UserRef{ID: subject}
}

// Render's GraphQL AutoscalingDirection and AutoscalingResource enum values
// (w37/034, from Render's public dashboard bundle git-*.js / deploy-*.js).
const (
	AutoscalingDirectionAboveTarget = "ABOVE_TARGET"
	AutoscalingDirectionBelowTarget = "BELOW_TARGET"
	AutoscalingDirectionUnknown     = "UNKNOWN"

	AutoscalingResourceAllMetrics         = "ALL_METRICS"
	AutoscalingResourceConcurrentRequests = "CONCURRENT_REQUESTS"
	AutoscalingResourceCPU                = "CPU"
	AutoscalingResourceMemory             = "MEMORY"
	AutoscalingResourceUnknown            = "UNKNOWN"
)

// AutoscalingReason is Render's GraphQL AutoscalingReason on AutoscalingStarted
// and AutoscalingEnded (w37/034).
type AutoscalingReason struct {
	Direction string
	Resource  string
}

// deriveAutoscalingReason maps a utilization-driven autoscaling transition's
// observed/target CPU and memory percentages and replica counts to Render's
// GraphQL AutoscalingReason. Returns nil when no evaluated dimension is
// recorded (bounds-only or pre-migration rows) or when direction and
// utilization disagree.
func deriveAutoscalingReason(from, to, currentCPU, targetCPU, currentMemory, targetMemory *int32) *AutoscalingReason {
	hasCPU := currentCPU != nil && targetCPU != nil
	hasMem := currentMemory != nil && targetMemory != nil
	if !hasCPU && !hasMem {
		return nil
	}
	cpuAbove := hasCPU && *currentCPU > *targetCPU
	memAbove := hasMem && *currentMemory > *targetMemory

	if from != nil && to != nil && *to < *from {
		if !cpuAbove && !memAbove {
			return &AutoscalingReason{
				Direction: AutoscalingDirectionBelowTarget,
				Resource:  AutoscalingResourceAllMetrics,
			}
		}
		return nil
	}

	if cpuAbove && memAbove {
		// Compare relative overshoot (current/target) to match operator HPA
		// ratio selection, falling back to percentage-point excess if target <= 0.
		cpuScore := int64(*currentCPU) * int64(*targetMemory)
		memScore := int64(*currentMemory) * int64(*targetCPU)
		if *targetCPU <= 0 || *targetMemory <= 0 {
			cpuScore = int64(*currentCPU - *targetCPU)
			memScore = int64(*currentMemory - *targetMemory)
		}
		if cpuScore >= memScore {
			return &AutoscalingReason{
				Direction: AutoscalingDirectionAboveTarget,
				Resource:  AutoscalingResourceCPU,
			}
		}
		return &AutoscalingReason{
			Direction: AutoscalingDirectionAboveTarget,
			Resource:  AutoscalingResourceMemory,
		}
	}
	if cpuAbove {
		return &AutoscalingReason{
			Direction: AutoscalingDirectionAboveTarget,
			Resource:  AutoscalingResourceCPU,
		}
	}
	if memAbove {
		return &AutoscalingReason{
			Direction: AutoscalingDirectionAboveTarget,
			Resource:  AutoscalingResourceMemory,
		}
	}
	return nil
}
