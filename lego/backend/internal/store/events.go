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

package store

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// events.go is the read view behind the per-service events feed. It composes
// three durable sources:
//
//   - deploys      — one row per rollout; its created_at and finished_at are two
//     transitions, so one row projects into up to TWO events.
//   - audit_events — one row per authorized write verb, since w3/m7 carrying the
//     TARGET it acted on (core.ServiceTarget), which is what makes it
//     attributable to a service at all.
//   - service_event_facts — closed, typed observations and signed-Git decisions
//     that are neither deploy-row timestamps nor authorized API writes.
//
// The merge is done in SQL (one UNION ALL, one ORDER BY, one LIMIT), not in Go:
// paging a multi-source feed from Go would mean over-fetching every side on every
// page and re-merging, and the keyset below is exactly what Postgres is good at.
// The event VOCABULARY (which verb is which event type) stays in Go — this layer
// never interprets a verb, it only filters on the sets the caller passes in.

// Event source discriminators — which table an event row was projected from.
const (
	EventSourceDeploy = "deploy"
	EventSourceAudit  = "audit"
	EventSourceFact   = "fact"
	// EventSourceAgent rows come from agent_session_turn_events (ADR094 D9),
	// read only by the webhook feed.
	EventSourceAgent = "agent"
)

// Deploy-event phases: one deploys row yields a started event at created_at and,
// once terminal, an ended event at finished_at.
const (
	EventPhaseStarted = "started"
	EventPhaseEnded   = "ended"
)

// ServiceEventRow is one row of the composed feed — the raw projection, before
// internal/events maps it onto Render's event vocabulary. Deploy rows fill
// DeployID/Trigger/Status and Caller (the opener's subject, w4/072); audit rows
// fill Verb/Caller and the typed per-verb detail fields. No column here can
// carry a free-form value: deploy rows hold ids, a status enum, and the same
// identity subject audit_events.caller stores; audit rows hold a verb name, a
// caller subject, and typed scalars mirroring audit_events' typed columns.
type ServiceEventRow struct {
	// Key is the row's stable identity within the feed: "<source row id>:<phase>"
	// for a deploy ("dep-abc:started"), "<audit row id>:" for an audit event. It
	// is the sort tiebreak and the cursor's second component — unique by
	// construction, since a source row id is unique and a row projects each phase
	// at most once. internal/events hashes it into the public evt-… id.
	Key string
	At  time.Time
	// Source is EventSourceDeploy, EventSourceAudit, or EventSourceFact.
	Source string
	// Phase is EventPhaseStarted/EventPhaseEnded for a deploy row; empty for audit.
	Phase string

	// Deploy rows only, except that a pipeline_minutes_exhausted fact carries
	// its refused deploy's Trigger, Caller and ClearCache (w9/m345).
	DeployID string
	// Trigger is the deploy's own ("create" for the app's first deploy,
	// "api", …) on both phases, so the ended phase too can tell a first
	// deploy, whose events name no opener (w37/070).
	Trigger string
	Status  string // the deploy's terminal status; the ended phase only
	// PreDeployStatus is the deploy's pre-deploy step outcome (w1/m33): '' |
	// 'running' | 'succeeded' | 'failed'; the ended phase only.
	PreDeployStatus string
	// FailureReason is the human-actionable cause stamped when the reconciler
	// closes the deploy failed (w1/m138); the ended phase only. Empty on
	// non-failed deploys — the deploys table stores it that way.
	FailureReason string
	// CancelReason is the neutral cause of a non-user cancel (w4/089) —
	// "Superseded by dep-…", or the suspend that ended the rollout (w4/m171) —
	// on deploy_ended and on lifecycle facts joined to that deploy. Empty for
	// user cancels and non-canceled rows.
	CancelReason string
	// StallReason is why an OPEN deploy is not progressing (w4/m112) — the
	// operator's live diagnosis of the current revision's pods. The STARTED
	// phase only, and only while the deploy is open: the row's own column is
	// cleared as it goes terminal. An observation, not a verdict.
	StallReason string
	// ClearCache records a deploy opened with clearCache=clear (w4/413);
	// the started phase only.
	ClearCache bool
	// RollbackOf is the deploy a rollback deploy restores (w4/690), Render's
	// trigger.rollbackTargetDeployId; the started phase and the deploy
	// trigger facts only, empty for every other deploy.
	RollbackOf string
	// TriggeredWithAPIKey and TriggerUserAgent say a deploy was opened with
	// an API key or token, and the client that sent it (w1/m805, w1/260);
	// attached after the page is read to the rows that carry a deploy's
	// trigger, the zero values on every other.
	TriggeredWithAPIKey bool
	TriggerUserAgent    string
	// UpdatedProperty names the setting that triggered this rollout, if recorded.
	UpdatedProperty string
	// End is the structured cause of a failed rollout (w8/m146), or of a
	// failed build, read from the deploy's build_ended fact (its exit status
	// and whether it ran out of memory, with the limit in BuildMemoryLimit,
	// w6/396); the ended phase of a deploy row only, attached after the page
	// is read.
	End DeployEnd
	// PreDeployEnd is the structured cause of a failed pre-deploy step
	// (w33/m751): pre_deploy_exit_code, pre_deploy_oom_killed, and the
	// 30-minute deadline when failure_reason is DeployReasonPreDeployWindowExceeded.
	// Attached by attachDeployEnds on pre_deploy_ended facts and
	// pre_deploy_failed deploy_ended rows.
	PreDeployEnd DeployEnd
	// DeployBuildID is the build source build (bld-...) this deploy shipped
	// (deploys.build_id, w2/m254, w4/710); attached with End by attachDeployEnds
	// for deploy rows, empty for deploys not from a build source.
	DeployBuildID string
	// DeployRepo is the Git repository recorded on the deploy row when it
	// opened (deploys.repo, w36/m834 t004); attached with End by
	// attachDeployEnds so deploy events classify Git vs image from row
	// provenance instead of the service's mutable current Spec.
	DeployRepo string
	// ImageSHA is the digest the deploy's image resolved to when it went live
	// (deploys.image_sha, w8/m122), Render's imageSHA a tag-only image
	// deploy's event title names (w37/m1121); attached with End by
	// attachDeployEnds for deploy rows, "" while unknown.
	ImageSHA string
	// DeployPlan is the compute plan the deploy's release ran (deploys.plan,
	// w5/m930), whose memory limit an out-of-memory deploy_ended or
	// pre_deploy_ended names; attached with End by attachDeployEnds, "" on
	// rows written before it.
	DeployPlan string
	// CanceledBy is who asked for the deploy's cancel (w1/m762); attached
	// with End to the ended phase of a deploy row. On a canceled
	// cron_job_run_ended fact it is who canceled the run, attached by
	// attachFactMessages (w3-routine/300). The zero value otherwise.
	CanceledBy DeployCanceler
	// DiskUsage is a disk-usage fact's details (w2/m255), attached after the
	// page is read; nil on every other row.
	DiskUsage *DiskUsageDetails
	// Deployed image URI; empty for non-deploy rows. (w1/m47)
	Image string
	// Commit ID (git revision); empty for non-deploy rows. (w1/m47)
	CommitID string
	// Commit message; empty for non-deploy rows. (w1/m47)
	CommitMessage string
	// When the deploy started executing; nil for non-deploy or not-yet-started. (w1/m47)
	StartedAt *time.Time
	// When the deploy finished (terminal status reached); nil for non-deploy or ongoing. (w1/m47)
	FinishedAt *time.Time

	// Audit rows and deploy rows (w4/072). Same subject form as audit_events.caller.
	Verb   string // e.g. "apps.Suspend"; empty on deploy rows
	Caller string // core.Identity.Subject; empty when the source has none
	// Typed per-verb detail fields from audit_events — nil for every other verb.
	PlanFrom           *string
	PlanTo             *string
	InstanceCountFrom  *int32
	InstanceCountTo    *int32
	AutoscalingMinFrom *int32
	AutoscalingMaxFrom *int32
	AutoscalingMinTo   *int32
	AutoscalingMaxTo   *int32
	AutoDeployEnabled  *bool
	// service_moved placement pair (w6/m134): public prj-/env- ids, nil = no
	// placement on that side. Nil for every other verb.
	ProjectFrom     *string
	ProjectTo       *string
	EnvironmentFrom *string
	EnvironmentTo   *string
	// Managed-datastore configuration values (w3/m82): what a field-level
	// datastore effect set its field TO. Nil for every other verb.
	HighAvailabilityEnabled *bool
	ConnectionPoolEnabled   *bool
	DiskSizeGB              *int32
	MaxmemoryPolicy         *string
	PersistenceMode         *string
	// DiskID is the dsk- id a disk verb acted on: the disk a snapshot restore
	// restored (w2/064), or the disk created, resized or deleted (w3/m317).
	// Nil for every other verb and for rows written before it was recorded.
	DiskID *string
	// AuditChanges are the maintenance-mode, disk-resize and auto-deploy facts
	// (w3/m317): attached after a feed page is read (attachAuditChanges),
	// selected directly by the by-id lookup.
	AuditChanges

	// Typed service_event_facts columns. FactType is the closed discriminator;
	// all remaining values are bounded scalars used only by the types that own
	// them. Image and CommitID reuse the deploy columns above.
	FactType   string
	ReasonCode string
	InstanceID string
	FromCount  *int32
	ToCount    *int32
	BranchFrom string
	BranchTo   string
	CommitURL  string
	// FactStatus is a lifecycle-step fact's terminal outcome (build_ended,
	// pre_deploy_ended, job_run_ended): succeeded|failed|canceled, or "" for the
	// started/observed kinds. A distinct column from the deploy-arm Status above,
	// which carries a deploy row's terminal status (w7/m66).
	FactStatus string
	// FactExitCode belongs to cron_job_run_ended (w4/m114) and job_run_ended
	// (w38/m1052): the failed run's container exit status, to a failed
	// build_ended (w6/396): the build's exit status, and to a server_failed
	// whose process exited with one (w8/m158). FactRunID is the
	// run's public crr- id on cron starts (w4/259) and ends. FactMemoryLimit is
	// the killed container's memory limit on an OOM-killed cron_job_run_ended
	// (w22/m848), job_run_ended (w38/m1052), or server_failed (w5/m930; "" on
	// facts recorded before it), attached from service_event_facts.memory_limit.
	FactExitCode    *int32
	FactRunID       string
	FactMemoryLimit string
	// LeaderID is a datastore fact's new primary (postgres_cluster_leader_changed,
	// w2/m171). Datastore facts have no service-list home, so only the by-id
	// read (GetServiceEvent) fills it.
	LeaderID string
	// VersionFrom / VersionTo are a datastore upgrade fact's PostgreSQL major
	// versions (postgres_upgrade_*, w4/m379); by-id read only, like LeaderID.
	VersionFrom string
	VersionTo   string
	// ArtifactBuildID / ArtifactMessage are an artifact_fetch_failed fact's
	// build source build id (bld-...) and pull failure message (w4/m510),
	// attached after a page or by-id lookup is read.
	ArtifactBuildID string
	ArtifactMessage string
	// ServerFailedMessage is what a server_failed fact keeps as its message:
	// what the instance's failing health check last got back, in Render's
	// words (w6/m634), or an evicted instance's evictionReason (w10/m780);
	// empty when none was recorded. Attached like ArtifactMessage, from the
	// same column.
	ServerFailedMessage string
	// ImagePullMessage is an image_pull_failed fact's cause, one of Render's
	// four (w4/m669) or the platform's own failure; empty on a fact recorded before it was kept. Attached
	// like ArtifactMessage, from the same column.
	ImagePullMessage string
	// BuildMemoryLimit is the memory limit ("8G") of a build_ended fact whose
	// build ran out of it (reason code oom_killed, w33/m590). Attached like
	// ArtifactMessage, from the same column, and with End to the ended phase
	// of that build's build_failed deploy row (w6/396).
	BuildMemoryLimit string
	// JobEvictionReason is why the kubelet evicted a failed job_run_ended pod,
	// in Render's words (w38/m1052); empty when none was recorded. Attached
	// like ArtifactMessage, from the same column.
	JobEvictionReason string
	// CurrentCPU, TargetCPU, CurrentMemory, and TargetMemory are an
	// autoscaling_started or autoscaling_ended fact's rounded utilization
	// percentages and configured targets (w33/m752, w37/034). Nil on
	// bounds-only transitions and pre-migration rows. Attached by
	// attachAutoscalingMetrics (with paired :started fallback for historical
	// autoscaling_ended rows written before w37/034).
	CurrentCPU    *int32
	TargetCPU     *int32
	CurrentMemory *int32
	TargetMemory  *int32
	// WALCoverageEnd is postgres_wal_archive_failed's last successful WAL
	// archival time (w37/m1014). Nil when unobserved or on any other event.
	WALCoverageEnd *time.Time
	// RuntimeSeconds is the whole-second duration of a completed or failed
	// Postgres backup or PITR checkpoint (w37/m1114). Nil when unobserved.
	RuntimeSeconds *int32
	// SourceDatabaseID and RecoveryTargetTime are a postgres_restore_succeeded
	// fact's source database id and optional PITR target time (w37/m1114).
	SourceDatabaseID   string
	RecoveryTargetTime *time.Time
}

// ServiceEventLookup is one globally-addressed event plus the resource identity
// materialized beside its source key. ServiceID is the canonical public id:
// apps.id (srv-…) for a service, or the typed dpg-/red- target for a datastore.
type ServiceEventLookup struct {
	Event     ServiceEventRow
	ServiceID string
}

// AutoDeployFilter constrains the auto_deploy_enabled column of
// apps.SetAutoDeploy rows on the audit arm. It is used when the caller filters
// by an auto-deploy event type so that the discrimination (enabled vs disabled
// vs legacy changed) runs in SQL before the LIMIT rather than in Go after it. A
// Go-side drop after LIMIT would return short (or empty) pages, which a cursor
// client reads as end-of-feed.
//
// It is a bit set, not an enum (w1/m165): Render's type filter takes several
// types at once (`type=autodeploy_enabled,autodeploy_disabled`), so the allowed
// sub-types are OR-ed together. It constrains ONLY SetAutoDeploy rows — every
// other verb in the same multi-type request passes through untouched.
type AutoDeployFilter int16

const (
	// AutoDeployFilterNone imposes no constraint — all auto_deploy_enabled values pass.
	AutoDeployFilterNone AutoDeployFilter = 0
	// AutoDeployFilterEnabled selects rows where auto_deploy_enabled = true.
	AutoDeployFilterEnabled AutoDeployFilter = 1
	// AutoDeployFilterDisabled selects rows where auto_deploy_enabled = false.
	AutoDeployFilterDisabled AutoDeployFilter = 2
	// AutoDeployFilterChanged selects rows where auto_deploy_enabled IS NULL (legacy rows).
	AutoDeployFilterChanged AutoDeployFilter = 4
)

// EdgeCacheFilter is AutoDeployFilter's twin for the edge-cache toggle rows
// (w9/m345), apps.SetCacheProfile and apps.SetPlanEdgeCache (w9/088): which of
// edge_cache_enabled (edge_cache_enabled_to = true) and edge_cache_disabled
// (false) a type filter keeps, OR-ed. The zero value keeps both. A row whose
// save left caching on or off (NULL) is never an event, so the query drops it
// whatever the filter.
type EdgeCacheFilter int16

const (
	// EdgeCacheFilterNone keeps both edge-cache types.
	EdgeCacheFilterNone     EdgeCacheFilter = 0
	EdgeCacheFilterEnabled  EdgeCacheFilter = 1
	EdgeCacheFilterDisabled EdgeCacheFilter = 2
)

// ToggleEvent is the event type of an audit row whose verb records which way
// it turned a setting (auto_deploy_enabled, edge_cache_enabled_to): on, off,
// or none (false) for a row that records neither. The events feed and the
// webhook dispatcher share it so the two cannot read a toggle differently.
func ToggleEvent(to *bool, on, off string) (string, bool) {
	switch {
	case to == nil:
		return "", false
	case *to:
		return on, true
	default:
		return off, true
	}
}

// ServiceEventFilter narrows ListServiceEvents.
//
// Verbs and Phases are how the caller's event-TYPE filter is pushed down into
// SQL. They are the only two knobs the vocabulary needs, and passing them
// (rather than filtering the result in Go) is what keeps a page exactly `Limit`
// long: a Go-side filter after the LIMIT returns short — sometimes empty —
// pages, which a cursor client reads as the end of the feed and stops on.
// Empty Verbs excludes every audit row; empty Phases excludes every deploy row.
type ServiceEventFilter struct {
	// Since/Until bound At inclusively (Render's startTime/endTime).
	Since time.Time
	Until time.Time
	// AfterAt/AfterKey resume strictly after a previously returned event —
	// keyset paging on the feed's total order (At DESC, Key DESC), so a row
	// inserted between two pages shifts nothing already returned. Zero AfterAt
	// starts at the head.
	AfterAt  time.Time
	AfterKey string
	// Verbs are the audit verbs that map to an event type the caller asked for
	// (internal/events owns the mapping; the store never interprets a verb).
	Verbs []string
	// Phases are the deploy transitions the caller asked for (EventPhaseStarted
	// and/or EventPhaseEnded).
	Phases []string
	// FactTypes are the closed service_event_facts kinds requested by the caller.
	FactTypes []string
	// AutoDeploy pushes down the auto-deploy boolean discrimination into SQL when
	// the Verbs set includes apps.SetAutoDeploy: the OR of the sub-types to keep,
	// applied to SetAutoDeploy rows only. AutoDeployFilterNone (zero value) means
	// no additional constraint on auto_deploy_enabled.
	AutoDeploy AutoDeployFilter
	// EdgeCache narrows the edge-cache toggle rows (core.EdgeCacheToggleVerbs)
	// to the edge-cache types asked for, in SQL like AutoDeploy; zero keeps both.
	EdgeCache EdgeCacheFilter
	// WithoutRestarts leaves out a Restart's started phase, before the LIMIT:
	// Render's Restart opens no deploy (w1/m1201).
	WithoutRestarts bool
	// Limit caps the page (<1 or >core.MaxPageLimit clamps to core.DefaultPageLimit,
	// but for the first 1000 a zero limit reads, core.ZeroFirstThousand).
	Limit int
}

// factCarriesDeployTrigger is true for the fact rows f that carry their deploy's
// trigger, opener and clear-cache flag: a pipeline_minutes_exhausted event's
// refused deploy (w9/m345), and a build_started event's deploy, whose trigger
// Render requires on Build Started (w4/639).
const factCarriesDeployTrigger = `f.fact_type IN ('` + string(EventFactPipelineMinutesExhausted) + `', '` + string(EventFactBuildStarted) + `')`

// carriesDeployTrigger is true for the rows that carry a deploy's trigger: a
// deploy's started phase, and factCarriesDeployTrigger's facts.
func (r ServiceEventRow) carriesDeployTrigger() bool {
	switch r.Source {
	case EventSourceDeploy:
		return r.Phase == EventPhaseStarted
	case EventSourceFact:
		t := ServiceEventFactType(r.FactType)
		return t == EventFactPipelineMinutesExhausted || t == EventFactBuildStarted
	}
	return false
}

func (r ServiceEventRow) isFailedPreDeployFact() bool {
	return r.Source == EventSourceFact && r.FactType == string(EventFactPreDeployEnded) && r.FactStatus == EventStatusFailed
}

// cronRunEndedUser is the user a cron_job_run_ended fact f names (w4/631),
// from its run's cron_run_actors row ca: the canceler of a canceled run, else
// the user who triggered it. A scheduled run nobody canceled names no one.
const cronRunEndedUser = `CASE WHEN f.fact_type = 'cron_job_run_ended' THEN COALESCE(
               CASE WHEN f.status = '` + EventStatusCanceled + `' THEN NULLIF(ca.canceled_by, '') END,
               NULLIF(ca.triggered_by, ''), '') END`

// upgradeStartedCallerJoin joins a postgres_upgrade_started datastore fact df
// to the caller of the newest successful version write before it (w4/654): the
// upgrade is observed, not requested, so the PATCH that set spec.version is
// the only record of who started it.
const upgradeStartedCallerJoin = `LEFT JOIN LATERAL (
    SELECT ua.caller FROM audit_events ua
    WHERE df.fact_type = '` + string(DatastoreFactPostgresUpgradeStarted) + `'
      AND ua.target = 'database:' || df.datastore_id
      AND ua.workspace_id = df.workspace_id
      AND ua.verb = '` + core.AuditVerbPostgresVersionChanged + `'
      AND ua.outcome = 'allowed'
      AND ua.at <= df.at
    ORDER BY ua.at DESC, ua.id DESC
    LIMIT 1
) uc ON true`

// backupStartedCallerJoin joins a postgres_backup_completed or
// postgres_backup_failed datastore fact df to the caller of the
// postgres.CreateExport audit row carrying the matching export_id (w37/m1114).
// Pre-migration exports wrote export_id = NULL and match nothing, so they carry
// no caller.
const backupStartedCallerJoin = `LEFT JOIN LATERAL (
    SELECT COALESCE(NULLIF(ba.service_event_actor, ''), ba.caller) AS caller
    FROM audit_events ba
    WHERE df.fact_type IN ('` + string(DatastoreFactPostgresBackupCompleted) + `', '` + string(DatastoreFactPostgresBackupFailed) + `')
      AND df.backup_name <> ''
      AND ba.export_id = df.backup_name
      AND ba.target = 'database:' || df.datastore_id
      AND ba.workspace_id = df.workspace_id
      AND ba.verb = '` + core.AuditVerbPostgresBackupStarted + `'
      AND ba.outcome = 'allowed'
    ORDER BY ba.at DESC, ba.id DESC
    LIMIT 1
) bc ON true`

// cronRunActorsJoin joins a cron_job_run_ended fact f to its run's actors.
const cronRunActorsJoin = `LEFT JOIN cron_run_actors ca
  ON f.fact_type = 'cron_job_run_ended' AND f.run_id <> '' AND ca.app_id = f.app_id AND ca.run_id = f.run_id`

// serviceEventsQuery is the composed view: two projections of `deploys`, one of
// `audit_events`, and one of `service_event_facts`, ordered by the feed's total
// order and paged by keyset.
//
// Audit ownership is captured once in service_event_index, just as the by-id
// read uses it. Rejoining reusable target names would assign a deleted app's
// history to its replacement. Unindexed legacy rows remain audit-log evidence;
// they cannot safely be attributed to a current service.
const serviceEventsQuery = `
WITH feed AS (
    SELECT d.id || ':` + EventPhaseStarted + `' AS key,
           d.created_at                        AS at,
           '` + EventSourceDeploy + `'::text   AS source,
           '` + EventPhaseStarted + `'::text   AS phase,
           d.id                                AS deploy_id,
           d.trigger                           AS trigger,
           ''::text                            AS status,
           ''::text                            AS pre_deploy_status,
           ''::text                            AS failure_reason,
           ''::text                            AS cancel_reason,
           -- w4/m112's stall reason: only an OPEN (started) deploy carries one;
           -- an ended row is terminal, where failure_reason owns the story. It
           -- was added to the outer SELECT and to the by-id query and missed
           -- here, so every read of a service's activity feed failed on a
           -- column the feed CTE did not have. Found by w4/117's Postgres run.
           d.stall_reason                      AS stall_reason,
           ''::text                            AS verb,
           d.triggered_by                      AS caller,
           NULL::text                          AS plan_from,
           NULL::text                          AS plan_to,
           NULL::integer                       AS instance_count_from,
           NULL::integer                       AS instance_count_to,
           NULL::integer                       AS autoscaling_min_from,
           NULL::integer                       AS autoscaling_max_from,
           NULL::integer                       AS autoscaling_min_to,
           NULL::integer                       AS autoscaling_max_to,
           NULL::boolean                       AS auto_deploy_enabled,
           NULL::text                          AS project_from,
           NULL::text                          AS project_to,
           NULL::text                          AS environment_from,
           NULL::text                          AS environment_to,
           NULL::boolean                       AS high_availability_enabled,
           NULL::boolean                       AS connection_pool_enabled,
           NULL::integer                       AS disk_size_gb,
           NULL::text                          AS maxmemory_policy,
           NULL::text                          AS persistence_mode,
           d.image                             AS image,
           d.commit                            AS commit_id,
           d.commit_message                    AS commit_message,
           d.started_at                        AS started_at,
           d.finished_at                       AS finished_at,
           ''::text                            AS fact_type,
           ''::text                            AS reason_code,
           ''::text                            AS instance_id,
           NULL::integer                       AS fact_from_count,
           NULL::integer                       AS fact_to_count,
           ''::text                            AS branch_from,
           ''::text                            AS branch_to,
           ''::text                            AS commit_url,
           ''::text                            AS fact_status,
           NULL::integer                       AS fact_exit_code,
           ''::text                            AS fact_run_id,
           d.clear_cache                       AS clear_cache,
           -- w4/690: the deploy a rollback restores, Render's
           -- trigger.rollbackTargetDeployId; '' for any other deploy.
           d.rollback_of                       AS rollback_of,
           NULL::text                          AS disk_id
    FROM deploys d
    WHERE d.app_id = $1 AND '` + EventPhaseStarted + `' = ANY($4)
      AND NOT ($14::boolean AND d.trigger = '` + TriggerRestart + `')
  UNION ALL
    SELECT d.id || ':` + EventPhaseEnded + `',
           d.finished_at,
           '` + EventSourceDeploy + `'::text,
           '` + EventPhaseEnded + `'::text,
           d.id,
           d.trigger,
           d.status,
           d.pre_deploy_status,
           d.failure_reason,
           d.cancel_reason,
           ''::text, -- stall_reason: an ended deploy is terminal
           ''::text,
           d.triggered_by,
           NULL::text,
           NULL::text,
           NULL::integer,
           NULL::integer,
           NULL::integer,
           NULL::integer,
           NULL::integer,
           NULL::integer,
           NULL::boolean,
           NULL::text,
           NULL::text,
           NULL::text,
           NULL::text,
           NULL::boolean,
           NULL::boolean,
           NULL::integer,
           NULL::text,
           NULL::text,
           d.image,
           d.commit,
           d.commit_message,
           d.started_at,
           d.finished_at,
           ''::text,
           CASE WHEN ` + supersededCancelSQL + ` THEN '` + EventReasonSuperseded + `' ELSE '' END,
           ''::text,
           NULL::integer,
           NULL::integer,
           ''::text,
           ''::text,
           ''::text,
           ''::text,
           NULL::integer,
           ''::text,
           false,
           ''::text, -- rollback_of: the started phase only
           NULL::text
    FROM deploys d
    WHERE d.app_id = $1 AND d.finished_at IS NOT NULL AND '` + EventPhaseEnded + `' = ANY($4)
  UNION ALL
    SELECT a.id || ':',
           a.at,
           '` + EventSourceAudit + `'::text,
           ''::text,
           ''::text,
           ''::text,
           ''::text,
           ''::text,
           ''::text,
           ''::text,
           ''::text, -- stall_reason: audit rows are not deploys
           a.verb,
           a.caller,
           a.plan_from,
           a.plan_to,
           a.instance_count_from,
           a.instance_count_to,
           a.autoscaling_min_from,
           a.autoscaling_max_from,
           a.autoscaling_min_to,
           a.autoscaling_max_to,
           a.auto_deploy_enabled,
           a.project_from,
           a.project_to,
           a.environment_from,
           a.environment_to,
           a.high_availability_enabled,
           a.connection_pool_enabled,
           a.disk_size_gb,
           a.maxmemory_policy,
           a.persistence_mode,
           ''::text,
           ''::text,
           ''::text,
           NULL::timestamptz,
           NULL::timestamptz,
           ''::text,
           ''::text,
           ''::text,
           NULL::integer,
           NULL::integer,
           ''::text,
           ''::text,
           ''::text,
           ''::text,
           NULL::integer,
           ''::text,
           false,
           ''::text,
           a.disk_id
    FROM audit_events a
    JOIN service_event_index i ON i.source = 'audit' AND i.source_row_id = a.id
    WHERE i.app_id = $1 AND i.workspace_id = $2
      AND a.outcome = 'allowed'
      AND a.verb = ANY($3)
      AND ($10::smallint IS NULL
           OR a.verb <> '` + core.AuditVerbSetAutoDeploy + `'
           OR ($10 & 1 <> 0 AND a.auto_deploy_enabled = true)
           OR ($10 & 2 <> 0 AND a.auto_deploy_enabled = false)
           OR ($10 & 4 <> 0 AND a.auto_deploy_enabled IS NULL))
      AND (a.verb <> ALL($13::text[])
           OR ($12::smallint IS NULL AND a.edge_cache_enabled_to IS NOT NULL)
           OR ($12 & 1 <> 0 AND a.edge_cache_enabled_to = true)
           OR ($12 & 2 <> 0 AND a.edge_cache_enabled_to = false))
      -- Pre-w4/m510 apps.LinkBuildSource rows carried neither side because their
      -- sibling feed_only SetSourceAndRegistryCredential row already appeared in
      -- the feed; skip them here so those historical links are not duplicated.
      AND (a.verb <> '` + core.AuditVerbLinkBuildSource + `'
           OR a.build_source_from IS NOT NULL
           OR a.build_source_to IS NOT NULL)
  UNION ALL
    SELECT 'fact:' || f.source_key,
           f.at,
           '` + EventSourceFact + `'::text,
           ''::text,
           f.deploy_id,
           -- pipeline_minutes_exhausted carries its refused deploy's trigger
           -- (Render's details.trigger, w9/m345): the trigger, opener and
           -- clear-cache flag; every other fact carries none.
           CASE WHEN ` + factCarriesDeployTrigger + ` THEN COALESCE(dc.trigger, '') ELSE '' END,
           ''::text,
           ''::text,
           ''::text,
           COALESCE(dc.cancel_reason, ''),
           ''::text, -- stall_reason: a fact is a point observation
           ''::text,
           CASE WHEN ` + factCarriesDeployTrigger + ` THEN COALESCE(dc.triggered_by, '')
                ELSE COALESCE(` + cronRunEndedUser + `, '') END,
           NULL::text,
           NULL::text,
           NULL::integer,
           NULL::integer,
           NULL::integer,
           NULL::integer,
           NULL::integer,
           NULL::integer,
           NULL::boolean,
           NULL::text,
           NULL::text,
           NULL::text,
           NULL::text,
           NULL::boolean,
           NULL::boolean,
           NULL::integer,
           NULL::text,
           NULL::text,
           f.image,
           f.commit_id,
           ''::text,
           NULL::timestamptz,
           NULL::timestamptz,
           f.fact_type,
           f.reason_code,
           f.instance_id,
           f.from_count,
           f.to_count,
           f.branch_from,
           f.branch_to,
           f.commit_url,
           f.status,
           f.exit_code,
           f.run_id,
           ` + factCarriesDeployTrigger + ` AND COALESCE(dc.clear_cache, false),
           CASE WHEN ` + factCarriesDeployTrigger + ` THEN COALESCE(dc.rollback_of, '') ELSE '' END,
           NULL::text
    FROM service_event_facts f
    LEFT JOIN deploys dc ON dc.id = f.deploy_id AND f.deploy_id <> ''
    ` + cronRunActorsJoin + `
    WHERE f.app_id = $1 AND f.fact_type = ANY($11)
)
SELECT key, at, source, phase, deploy_id, trigger, status, pre_deploy_status, failure_reason, cancel_reason, stall_reason, verb, caller,
       plan_from, plan_to, instance_count_from, instance_count_to,
       autoscaling_min_from, autoscaling_max_from, autoscaling_min_to, autoscaling_max_to,
       auto_deploy_enabled, project_from, project_to, environment_from, environment_to,
       high_availability_enabled, connection_pool_enabled, disk_size_gb, maxmemory_policy, persistence_mode,
       image, commit_id, commit_message, started_at, finished_at,
       fact_type, reason_code, instance_id, fact_from_count, fact_to_count,
       branch_from, branch_to, commit_url, fact_status, fact_exit_code, fact_run_id, clear_cache, rollback_of, disk_id
FROM feed
WHERE ($5::timestamptz IS NULL OR at >= $5)
  AND ($6::timestamptz IS NULL OR at <= $6)
  AND ($7::timestamptz IS NULL OR (at, key) < ($7, $8))
ORDER BY at DESC, key DESC
LIMIT $9`

// ListServiceEvents returns one service's composed activity feed, newest first.
// Audit, deploy, and fact rows all use the immutable control-plane app id.
func (s *PGStore) ListServiceEvents(ctx context.Context, appID, ownerWorkspace string, f ServiceEventFilter) ([]ServiceEventRow, error) {
	// A zero limit's first 1000 (core.ZeroFirstThousand) is the one page
	// past Render's 100 a caller can ask for (w6/m1164).
	limit := f.Limit
	if (limit < 1 || limit > core.MaxPageLimit) && !core.ZeroFirstThousand.IsPage(limit) {
		limit = core.DefaultPageLimit
	}
	rows, err := s.Pool.Query(ctx, serviceEventsQuery,
		appID, ownerWorkspace, f.Verbs, f.Phases,
		nullTime(f.Since), nullTime(f.Until), nullTime(f.AfterAt), f.AfterKey,
		limit, nullFilterBits(f.AutoDeploy), f.FactTypes, nullFilterBits(f.EdgeCache), core.EdgeCacheToggleVerbs, f.WithoutRestarts)
	if err != nil {
		return nil, fmt.Errorf("list service events: %w", err)
	}
	defer rows.Close()
	var out []ServiceEventRow
	for rows.Next() {
		r, err := scanServiceEventRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachAuditChanges(ctx, out); err != nil {
		return nil, err
	}
	return out, s.attachIndexedEventDetails(ctx, out)
}

// AuditChanges are the audit_events columns event details need beyond the
// feed's UNION: Render's maintenance-mode, disk-resize, auto-deploy and
// autoscaling-target members, the env group a link names, and a rename's or a
// custom-domain event's names. Nil for every other verb and for rows recorded
// before they existed.
type AuditChanges struct {
	MaintenanceModeTo  *bool
	DiskSizeFromGB     *int32
	MaintenanceURIFrom *string
	MaintenanceURITo   *string
	AutoDeployReason   *string
	AutoDeployTrigger  *string
	// The group an env-group link or unlink named (w4/563).
	EnvGroupID   *string
	EnvGroupName *string
	// An autoscaling change's CPU and memory targets on each side (w4/m335).
	AutoscalingCPUFrom    *int32
	AutoscalingCPUTo      *int32
	AutoscalingMemoryFrom *int32
	AutoscalingMemoryTo   *int32
	// Whether the settings before an autoscaling change were running (w4/597).
	AutoscalingEnabledFrom *bool
	// A rename's label on each side, and a custom-domain event's hostname
	// (w4/m337).
	DisplayNameFrom *string
	DisplayNameTo   *string
	Domain          *string
	// What an edge-cache profile save turned caching to (w9/m345).
	EdgeCacheEnabledTo *bool
	// A managed-Postgres replica change's counts on each side (w4/m379).
	ReadReplicasFrom *int32
	ReadReplicasTo   *int32
	// Whether a Postgres disk autoscaling toggle enabled or disabled it (w37/m1014).
	DiskAutoscalingEnabled *bool
	// A build-source link change's previous and new build source ids (w4/m510).
	BuildSourceFrom *string
	BuildSourceTo   *string
	// When a restored disk snapshot was taken (w33/m753).
	DiskSnapshotCreatedAt *time.Time
	// The person who created a key used for a lifecycle action (w1/261).
	ServiceEventActor *string
	// The platform hold a Resume lifted for a caller who held none (w37/028).
	SuspenderActor *string
}

// auditChangesColumns are AuditChanges' columns of audit_events aliased a, in
// scanDestinations' order.
const auditChangesColumns = `a.maintenance_mode_to, a.disk_size_from_gb, a.maintenance_uri_from, a.maintenance_uri_to,
       a.auto_deploy_reason, a.auto_deploy_trigger, a.env_group_id, a.env_group_name,
       a.autoscaling_cpu_from, a.autoscaling_cpu_to, a.autoscaling_memory_from, a.autoscaling_memory_to,
       a.display_name_from, a.display_name_to, a.domain, a.autoscaling_enabled_from, a.edge_cache_enabled_to,
       a.read_replicas_from, a.read_replicas_to, a.build_source_from, a.build_source_to, a.disk_snapshot_created_at, a.service_event_actor, a.disk_autoscaling_enabled,
       a.suspender_actor`

func (c *AuditChanges) scanDestinations() []any {
	return []any{&c.MaintenanceModeTo, &c.DiskSizeFromGB, &c.MaintenanceURIFrom, &c.MaintenanceURITo,
		&c.AutoDeployReason, &c.AutoDeployTrigger, &c.EnvGroupID, &c.EnvGroupName,
		&c.AutoscalingCPUFrom, &c.AutoscalingCPUTo, &c.AutoscalingMemoryFrom, &c.AutoscalingMemoryTo,
		&c.DisplayNameFrom, &c.DisplayNameTo, &c.Domain, &c.AutoscalingEnabledFrom, &c.EdgeCacheEnabledTo,
		&c.ReadReplicasFrom, &c.ReadReplicasTo, &c.BuildSourceFrom, &c.BuildSourceTo, &c.DiskSnapshotCreatedAt, &c.ServiceEventActor, &c.DiskAutoscalingEnabled,
		&c.SuspenderActor}
}

// auditRowID is an audit row's id from its feed key ("<audit row id>:").
func auditRowID(feedKey string) string { return strings.TrimSuffix(feedKey, ":") }

// auditChangeVerbs are the verbs whose rows carry attachAuditChanges' facts.
var auditChangeVerbs = map[string]bool{
	core.AuditVerbMaintenanceModeEnabled: true, core.AuditVerbMaintenanceModeURIUpdated: true,
	core.AuditVerbUpdateDisk: true, core.AuditVerbSetAutoDeploy: true,
	core.AuditVerbLinkService: true, core.AuditVerbUnlinkService: true, core.AuditVerbLinkEnvGroup: true,
	core.AuditVerbSetAutoscaling: true, core.AuditVerbDeleteAutoscaling: true,
	core.AuditVerbSetDisplayName: true, core.AuditVerbAddDomain: true, core.AuditVerbDeleteDomain: true, core.AuditVerbVerifyDomain: true,
	core.AuditVerbSetCacheProfile: true, core.AuditVerbSetPlanEdgeCache: true,
	core.AuditVerbLinkBuildSource: true,
}

// attachAuditChanges fills AuditChanges on a page's audit rows from
// audit_events in one read (w3/m317), so the feed's UNION projection stays as
// it is.
func (s *PGStore) attachAuditChanges(ctx context.Context, rows []ServiceEventRow) error {
	at := map[string][]int{}
	for i, r := range rows {
		if r.Source == EventSourceAudit && (auditChangeVerbs[r.Verb] || core.AuditVerbHasServiceEventActor(r.Verb)) {
			id := auditRowID(r.Key)
			at[id] = append(at[id], i)
		}
	}
	if len(at) == 0 {
		return nil
	}
	found, err := s.Pool.Query(ctx,
		`SELECT a.id, `+auditChangesColumns+` FROM audit_events a WHERE a.id = ANY($1)`,
		slices.Collect(maps.Keys(at)))
	if err != nil {
		return fmt.Errorf("read audit change details: %w", err)
	}
	defer found.Close()
	for found.Next() {
		var id string
		var c AuditChanges
		if err := found.Scan(append([]any{&id}, c.scanDestinations()...)...); err != nil {
			return fmt.Errorf("read audit change details: %w", err)
		}
		for _, i := range at[id] {
			rows[i].AuditChanges = c
		}
	}
	return found.Err()
}

// attachDeployEnds reads deploy end reasons, build provenance, the resolved
// image digest and API trigger metadata in one query for the feed rows that
// need them. A build_failed deploy's end reason is its build's, from the
// build_ended fact the reconciler recorded for it (withBuildFailure), so its
// deploy_ended reports the same failure as that build_ended (w6/396).
func (s *PGStore) attachDeployEnds(ctx context.Context, rows []ServiceEventRow) error {
	at := map[string][]int{}
	for i, r := range rows {
		if r.DeployID == "" {
			continue
		}
		if r.Source == EventSourceDeploy || r.isFailedPreDeployFact() || r.carriesDeployTrigger() {
			at[r.DeployID] = append(at[r.DeployID], i)
		}
	}
	if len(at) == 0 {
		return nil
	}
	ids := slices.Collect(maps.Keys(at))
	found, err := s.Pool.Query(ctx,
		`SELECT d.id, d.end_exit_code, d.end_oom_killed, d.end_timed_out_seconds, d.end_eviction_reason,
		        d.pre_deploy_exit_code, COALESCE(d.pre_deploy_oom_killed, false), d.failure_reason,
		        COALESCE(d.build_id, ''), COALESCE(src.image, ''), d.repo, d.canceled_by, d.canceled_with_api_key,
		        d.triggered_with_api_key, d.trigger_user_agent, d.updated_property, d.plan, d.image_sha,
		        b.exit_code, COALESCE(b.reason_code, ''), COALESCE(b.message, '')
		 FROM deploys d
		 LEFT JOIN deploys src ON src.id = 'dep-' || substr(d.build_id, 5)
		 LEFT JOIN service_event_facts b
		   ON d.status = $3 AND b.source_key = 'deploy:' || d.id || ':build_ended' AND b.status = $2
		 WHERE d.id = ANY($1)`, ids, EventStatusFailed, DeployBuildFailed)
	if err != nil {
		return fmt.Errorf("read deploy end reasons: %w", err)
	}
	defer found.Close()
	for found.Next() {
		var id, failureReason, buildID, buildImage, repo, userAgent, updatedProperty, plan, imageSHA string
		var buildReason, buildMessage string
		var end, preDeployEnd, buildEnd DeployEnd
		var by DeployCanceler
		var withAPIKey bool
		if err := found.Scan(
			&id, &end.ExitCode, &end.OOMKilled, &end.TimedOutSeconds, &end.EvictionReason,
			&preDeployEnd.ExitCode, &preDeployEnd.OOMKilled, &failureReason,
			&buildID, &buildImage, &repo, &by.Subject, &by.APIKey, &withAPIKey, &userAgent, &updatedProperty, &plan, &imageSHA,
			&buildEnd.ExitCode, &buildReason, &buildMessage,
		); err != nil {
			return fmt.Errorf("read deploy end reasons: %w", err)
		}
		if appv1alpha1.IsPreDeployWindowExceeded(strings.TrimSpace(failureReason)) {
			preDeployEnd.TimedOutSeconds = int32(deploybudgets.PreDeployBudget / time.Second)
		}
		for _, i := range at[id] {
			row := &rows[i]
			row.DeployPlan = plan
			if row.carriesDeployTrigger() {
				row.TriggeredWithAPIKey, row.TriggerUserAgent = withAPIKey, userAgent
				row.UpdatedProperty = updatedProperty
			}
			switch {
			case row.Source == EventSourceDeploy:
				if row.Phase == EventPhaseEnded {
					row.End, row.CanceledBy = end, by
					switch row.Status {
					case DeployPreDeployFailed:
						row.PreDeployEnd = preDeployEnd
					case DeployBuildFailed:
						row.End = buildEnd
						if buildReason == EventReasonOOMKilled {
							row.End.OOMKilled, row.BuildMemoryLimit = true, buildMessage
						}
					}
				}
				row.DeployBuildID = buildID
				// The image source build a linked service's deploy ships
				// (Deploy.BuildImage, w34-routine/640).
				row.Image = cmp.Or(row.Image, buildImage)
				row.DeployRepo = repo
				row.ImageSHA = imageSHA
			case row.isFailedPreDeployFact():
				row.PreDeployEnd = preDeployEnd
			}
		}
	}
	return found.Err()
}

// getServiceEventQuery starts from service_event_index's owner/event primary
// key, then follows the recorded source identity to one row. The index stores
// no details payload: deploy/audit/fact columns remain single-sourced and the
// projection is deliberately identical to ListServiceEvents' row shape.
//
// EventSourceFact spans TWO tables (w3/m82): an App's service_event_facts and a
// managed datastore's datastore_event_facts, which the index writes with the
// same 'fact:<source_key>' identity and the same source/source_row_id pair.
// Both are joined and the fact columns coalesced across them, so a datastore
// availability or backup notification hydrates by the id it delivered instead
// of 404ing the way it did while only the App table was reachable. Source keys
// are namespaced by producer, so at most one side ever matches; if both did,
// each join is still by primary key and the row count is unchanged.
const getServiceEventQuery = `
WITH hit AS MATERIALIZED (
    SELECT event_key, source, source_row_id, phase, service_id, app_id
    FROM service_event_index
    WHERE workspace_id = $1 AND event_id = $2
)` + indexedEventProjection

// indexedEventProjection reads the index rows of a `hit` CTE (event_key,
// source, source_row_id, phase, service_id, app_id) as full event rows. It is
// the one projection GetServiceEvent and ListDatabaseEvents share, so an event
// a list answers is the event its evt- id answers.
const indexedEventProjection = `
SELECT h.event_key AS key,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' AND h.phase = '` + EventPhaseStarted + `' THEN d.created_at
           WHEN h.source = '` + EventSourceDeploy + `' THEN d.finished_at
           WHEN h.source = '` + EventSourceAudit + `' THEN a.at
           ELSE COALESCE(f.at, df.at)
       END AS at,
       h.source,
       h.phase,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' THEN d.id
           WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.deploy_id, '')
           ELSE ''
       END AS deploy_id,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' THEN d.trigger
           WHEN h.source = '` + EventSourceFact + `' AND ` + factCarriesDeployTrigger + ` THEN COALESCE(fd.trigger, '')
           ELSE ''
       END AS trigger,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' AND h.phase = '` + EventPhaseEnded + `' THEN d.status
           ELSE ''
       END AS status,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' AND h.phase = '` + EventPhaseEnded + `' THEN d.pre_deploy_status
           ELSE ''
       END AS pre_deploy_status,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' AND h.phase = '` + EventPhaseEnded + `' THEN d.failure_reason
           ELSE ''
       END AS failure_reason,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' AND h.phase = '` + EventPhaseEnded + `' THEN d.cancel_reason
           WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(fd.cancel_reason, '')
           ELSE ''
       END AS cancel_reason,
       -- w4/m112: why an OPEN deploy is not progressing. Only the STARTED
       -- phase carries it — an ended row is terminal, where failure_reason
       -- above owns the story — so the feed and the deploy detail page read
       -- the same column and cannot disagree.
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' AND h.phase = '` + EventPhaseStarted + `' THEN d.stall_reason
           ELSE ''
       END AS stall_reason,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.verb ELSE '' END AS verb,
       CASE
           WHEN h.source = '` + EventSourceAudit + `' THEN a.caller
           WHEN h.source = '` + EventSourceDeploy + `' THEN d.triggered_by
           WHEN h.source = '` + EventSourceFact + `' AND ` + factCarriesDeployTrigger + ` THEN COALESCE(fd.triggered_by, '')
           WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(` + cronRunEndedUser + `, uc.caller, bc.caller, '')
           ELSE ''
       END AS caller,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.plan_from END AS plan_from,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.plan_to END AS plan_to,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.instance_count_from END AS instance_count_from,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.instance_count_to END AS instance_count_to,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.autoscaling_min_from END AS autoscaling_min_from,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.autoscaling_max_from END AS autoscaling_max_from,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.autoscaling_min_to END AS autoscaling_min_to,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.autoscaling_max_to END AS autoscaling_max_to,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.auto_deploy_enabled END AS auto_deploy_enabled,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.project_from END AS project_from,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.project_to END AS project_to,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.environment_from END AS environment_from,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.environment_to END AS environment_to,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.high_availability_enabled END AS high_availability_enabled,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.connection_pool_enabled END AS connection_pool_enabled,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.disk_size_gb END AS disk_size_gb,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.maxmemory_policy END AS maxmemory_policy,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.persistence_mode END AS persistence_mode,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' THEN d.image
           WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.image, '')
           ELSE ''
       END AS image,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' THEN d.commit
           WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.commit_id, '')
           ELSE ''
       END AS commit_id,
       CASE WHEN h.source = '` + EventSourceDeploy + `' THEN d.commit_message ELSE '' END AS commit_message,
       CASE WHEN h.source = '` + EventSourceDeploy + `' THEN d.started_at END AS started_at,
       CASE WHEN h.source = '` + EventSourceDeploy + `' THEN d.finished_at END AS finished_at,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.fact_type, df.fact_type, '') ELSE '' END AS fact_type,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' AND h.phase = '` + EventPhaseEnded + `' AND ` + supersededCancelSQL + ` THEN '` + EventReasonSuperseded + `'
           WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.reason_code, df.reason_code, '')
           ELSE ''
       END AS reason_code,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.instance_id, '') ELSE '' END AS instance_id,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN f.from_count END AS fact_from_count,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN f.to_count END AS fact_to_count,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.branch_from, '') ELSE '' END AS branch_from,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.branch_to, '') ELSE '' END AS branch_to,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.commit_url, '') ELSE '' END AS commit_url,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.status, '') ELSE '' END AS fact_status,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN f.exit_code END AS fact_exit_code,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(f.run_id, '') ELSE '' END AS fact_run_id,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' AND h.phase = '` + EventPhaseStarted + `' THEN d.clear_cache
           WHEN h.source = '` + EventSourceFact + `' AND ` + factCarriesDeployTrigger + ` THEN COALESCE(fd.clear_cache, false)
           ELSE false
       END AS clear_cache,
       CASE
           WHEN h.source = '` + EventSourceDeploy + `' AND h.phase = '` + EventPhaseStarted + `' THEN d.rollback_of
           WHEN h.source = '` + EventSourceFact + `' AND ` + factCarriesDeployTrigger + ` THEN COALESCE(fd.rollback_of, '')
           ELSE ''
       END AS rollback_of,
       CASE WHEN h.source = '` + EventSourceAudit + `' THEN a.disk_id END AS disk_id,
       COALESCE(h.app_id, h.service_id),
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(df.leader_id, '') ELSE '' END AS leader_id,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(df.version_from, '') ELSE '' END AS version_from,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(df.version_to, '') ELSE '' END AS version_to,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN df.wal_coverage_end END AS wal_coverage_end,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN df.runtime_seconds END AS runtime_seconds,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN COALESCE(df.source_database_id, '') ELSE '' END AS source_database_id,
       CASE WHEN h.source = '` + EventSourceFact + `' THEN df.recovery_target_time END AS recovery_target_time,
       -- AuditChanges (w3/m317), read off the audit row this query already
       -- joins rather than in attachAuditChanges' second round trip; the join
       -- matches audit hits only, so any other hit reads NULLs.
       ` + auditChangesColumns + `
FROM hit h
LEFT JOIN deploys d
  ON h.source = '` + EventSourceDeploy + `' AND d.id = h.source_row_id
LEFT JOIN audit_events a
  ON h.source = '` + EventSourceAudit + `' AND a.id = h.source_row_id
LEFT JOIN service_event_facts f
  ON h.source = '` + EventSourceFact + `' AND f.source_key = h.source_row_id
LEFT JOIN datastore_event_facts df
  ON h.source = '` + EventSourceFact + `' AND df.source_key = h.source_row_id
LEFT JOIN deploys fd
  ON h.source = '` + EventSourceFact + `' AND fd.id = COALESCE(f.deploy_id, '') AND COALESCE(f.deploy_id, '') <> ''
` + cronRunActorsJoin + `
` + upgradeStartedCallerJoin + `
` + backupStartedCallerJoin + `
WHERE (h.source = '` + EventSourceDeploy + `' AND d.id IS NOT NULL
       AND (h.phase = '` + EventPhaseStarted + `'
            OR (h.phase = '` + EventPhaseEnded + `' AND d.finished_at IS NOT NULL)))
   OR (h.source = '` + EventSourceAudit + `' AND a.id IS NOT NULL AND a.outcome = 'allowed')
   OR (h.source = '` + EventSourceFact + `' AND COALESCE(f.source_key, df.source_key) IS NOT NULL)`

// GetServiceEvent returns one event only when the owner workspace and public id
// both match. A foreign id and an absent id therefore share ErrNotFound, and no
// query hashes or scans historical source rows at request time.
func (s *PGStore) GetServiceEvent(ctx context.Context, workspaceID, eventID string) (ServiceEventLookup, error) {
	var out ServiceEventLookup
	if err := s.Pool.QueryRow(ctx, getServiceEventQuery, workspaceID, eventID).Scan(indexedEventScanDestinations(&out)...); err != nil {
		return ServiceEventLookup{}, classify("service event", err)
	}
	one := []ServiceEventRow{out.Event}
	if err := s.attachIndexedEventDetails(ctx, one); err != nil {
		return ServiceEventLookup{}, err
	}
	out.Event = one[0]
	return out, nil
}

// indexedEventScanDestinations are indexedEventProjection's columns, in order.
func indexedEventScanDestinations(out *ServiceEventLookup) []any {
	r := &out.Event
	return serviceEventScanDestinations(r, append([]any{
		&out.ServiceID, &r.LeaderID, &r.VersionFrom, &r.VersionTo, &r.WALCoverageEnd,
		&r.RuntimeSeconds, &r.SourceDatabaseID, &r.RecoveryTargetTime,
	}, r.AuditChanges.scanDestinations()...)...)
}

// attachIndexedEventDetails fills what indexedEventProjection's rows keep
// beyond it, as GetServiceEvent and ListDatabaseEvents both read it.
func (s *PGStore) attachIndexedEventDetails(ctx context.Context, rows []ServiceEventRow) error {
	for _, attach := range []func(context.Context, []ServiceEventRow) error{
		s.attachDeployEnds, s.attachDiskUsage, s.attachAutoscalingMetrics, s.attachFactMessages,
	} {
		if err := attach(ctx, rows); err != nil {
			return err
		}
	}
	return nil
}

// DatabaseEventFilter narrows ListDatabaseEvents: a window and the sources
// that produce the event types asked for (internal/events owns the mapping).
type DatabaseEventFilter struct {
	// Since and Until bound the events' time inclusively; a zero Until is open.
	Since time.Time
	Until time.Time
	// Verbs are the datastore audit verbs to read; FactTypes the observed
	// fact types, nil for every one.
	Verbs     []string
	FactTypes []string
	// Ascending reads oldest first; the default is newest first.
	Ascending bool
	// Limit is how many events to read (at least one).
	Limit int
}

// databaseEventsQuery lists one managed Postgres's events (w37/m969): its
// audit effects (target database:<dpg-id>) and its observed facts, each
// through the service_event_index row its evt- id names, read by the same
// indexedEventProjection GetServiceEvent reads. The index rows are joined in
// each arm, before the LIMIT, so an unindexed row never shortens a page. %[1]s
// is the order (DESC or ASC). Each arm sorts and limits on its own source's
// (target|datastore, at) index, so a page reads about a page of each, and the
// open upper bound is 'infinity' rather than an OR, which a generic plan would
// keep as a filter instead of an index bound.
const databaseEventsQueryFormat = `
WITH hit AS MATERIALIZED (
    SELECT event_key, source, source_row_id, phase, service_id, app_id, at
    FROM (
        (SELECT i.event_key, i.source, i.source_row_id, i.phase, i.service_id, i.app_id, a.at
         FROM audit_events a
         JOIN service_event_index i
           ON i.source = '` + EventSourceAudit + `' AND i.source_row_id = a.id AND i.phase = '' AND i.workspace_id = $1
         WHERE a.target = $2 AND a.outcome = 'allowed' AND a.verb = ANY($4)
           AND a.at >= $6 AND a.at <= COALESCE($7::timestamptz, 'infinity')
         ORDER BY a.at %[1]s, i.event_key %[1]s
         LIMIT $8)
      UNION ALL
        (SELECT i.event_key, i.source, i.source_row_id, i.phase, i.service_id, i.app_id, f.at
         FROM datastore_event_facts f
         JOIN service_event_index i
           ON i.source = '` + EventSourceFact + `' AND i.source_row_id = f.source_key AND i.phase = '' AND i.workspace_id = $1
         WHERE f.datastore_id = $3 AND f.workspace_id = $1
           AND ($5::text[] IS NULL OR f.fact_type = ANY($5))
           AND f.at >= $6 AND f.at <= COALESCE($7::timestamptz, 'infinity')
         ORDER BY f.at %[1]s, i.event_key %[1]s
         LIMIT $8)
    ) events
    ORDER BY at %[1]s, event_key %[1]s
    LIMIT $8
)` + indexedEventProjection + `
ORDER BY at %[1]s, key %[1]s`

var (
	databaseEventsNewestFirst = fmt.Sprintf(databaseEventsQueryFormat, "DESC")
	databaseEventsOldestFirst = fmt.Sprintf(databaseEventsQueryFormat, "ASC")
)

// ListDatabaseEvents returns a managed Postgres's events in workspaceID, as
// GetServiceEvent answers each: newest first unless f.Ascending, at most
// f.Limit of them.
func (s *PGStore) ListDatabaseEvents(ctx context.Context, workspaceID, databaseID string, f DatabaseEventFilter) ([]ServiceEventLookup, error) {
	query := databaseEventsNewestFirst
	if f.Ascending {
		query = databaseEventsOldestFirst
	}
	out, err := collectWith(func(row pgx.Row) (ServiceEventLookup, error) {
		var event ServiceEventLookup
		return event, row.Scan(indexedEventScanDestinations(&event)...)
	})(s.Pool.Query(ctx, query, workspaceID, core.DatabaseTarget(databaseID), databaseID,
		f.Verbs, f.FactTypes, f.Since, nullTime(f.Until), max(f.Limit, 1)))
	if err != nil {
		return nil, fmt.Errorf("list database events: %w", err)
	}
	rows := make([]ServiceEventRow, len(out))
	for i := range out {
		rows[i] = out[i].Event
	}
	if err := s.attachIndexedEventDetails(ctx, rows); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Event = rows[i]
	}
	return out, nil
}

// AlertFactMessages returns, by feed key, what each fact row of the feed keeps
// beyond it, for the alert email and the push the row alone cannot word: what a
// server_failed instance's failing health check last got back (w6/m634), why it
// was evicted (w10/m780), and an image_pull_failed fact's cause (w4/m669). For
// an IsExitFailure row that is the one value of the sentence about it
// (w3-routine/289), its exit status or its memory limit ("512MB"). Rows of any
// other kind, and facts that recorded nothing, are left out.
func (s *PGStore) AlertFactMessages(ctx context.Context, feed []WebhookEventRow) (map[string]string, error) {
	rows := make([]ServiceEventRow, len(feed))
	for i, r := range feed {
		rows[i] = ServiceEventRow{Key: r.Key, Source: r.Source, FactType: r.FactType, ReasonCode: r.ReasonCode}
	}
	if err := s.attachFactMessages(ctx, rows); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows {
		if msg := cmp.Or(r.ServerFailedMessage, r.ImagePullMessage, exitValue(r)); msg != "" {
			out[r.Key] = msg
		}
	}
	return out, nil
}

// IsExitFailure reports whether r is the server_failed of an instance whose
// process exited or was killed for memory.
func IsExitFailure(r WebhookEventRow) bool {
	switch r.ReasonCode {
	case EventReasonNonZeroExit, EventReasonOOMKilled, EventReasonEarlyExit:
		return r.FactType == string(EventFactServerFailed)
	}
	return false
}

// exitValue is the exit status or the memory limit that ended the process of an
// IsExitFailure row, and "" for any other row or when none was recorded.
func exitValue(r ServiceEventRow) string {
	if r.FactType != string(EventFactServerFailed) {
		return ""
	}
	switch {
	case r.ReasonCode == EventReasonNonZeroExit && r.FactExitCode != nil:
		return strconv.Itoa(int(*r.FactExitCode))
	case r.ReasonCode == EventReasonOOMKilled && r.FactMemoryLimit != "":
		return storageQuantityLabel(r.FactMemoryLimit)
	}
	return ""
}

// autoscalingMetricsSnapshot holds the four optional utilization columns of an
// autoscaling fact row.
type autoscalingMetricsSnapshot struct {
	currentCPU    *int32
	targetCPU     *int32
	currentMemory *int32
	targetMemory  *int32
}

func (m autoscalingMetricsSnapshot) present() bool {
	return m.currentCPU != nil || m.targetCPU != nil || m.currentMemory != nil || m.targetMemory != nil
}

// pairedAutoscalingStartedKey returns the paired :started source_key for an
// autoscaling:<appID>:<transitionID>:ended fact so historical autoscaling_ended
// rows written before w37/034 recover their triggering utilization snapshot.
func pairedAutoscalingStartedKey(endedKey string) (string, bool) {
	if !strings.HasPrefix(endedKey, "autoscaling:") || !strings.HasSuffix(endedKey, ":ended") {
		return "", false
	}
	return strings.TrimSuffix(endedKey, ":ended") + ":started", true
}

// attachAutoscalingMetrics fills CurrentCPU, TargetCPU, CurrentMemory, and
// TargetMemory on autoscaling_started and autoscaling_ended fact rows in one
// read (w33/m752, w37/034), keeping the feed's UNION projection unchanged.
// For historical autoscaling_ended rows whose own utilization columns are NULL,
// it falls back to the paired :started fact's snapshot in the same query.
func (s *PGStore) attachAutoscalingMetrics(ctx context.Context, rows []ServiceEventRow) error {
	keys := map[string]struct{}{}
	targets := make([]int, 0)
	for i, r := range rows {
		if r.Source != EventSourceFact {
			continue
		}
		ft := ServiceEventFactType(r.FactType)
		if ft != EventFactAutoscalingStarted && ft != EventFactAutoscalingEnded {
			continue
		}
		key := factSourceKey(r.Key)
		keys[key] = struct{}{}
		if ft == EventFactAutoscalingEnded {
			if startedKey, ok := pairedAutoscalingStartedKey(key); ok {
				keys[startedKey] = struct{}{}
			}
		}
		targets = append(targets, i)
	}
	if len(targets) == 0 {
		return nil
	}
	found, err := s.Pool.Query(ctx,
		`SELECT source_key, current_cpu, target_cpu, current_memory, target_memory
		 FROM service_event_facts WHERE source_key = ANY($1)`,
		slices.Collect(maps.Keys(keys)))
	if err != nil {
		return fmt.Errorf("read autoscaling metrics: %w", err)
	}
	defer found.Close()
	byKey := make(map[string]autoscalingMetricsSnapshot, len(keys))
	for found.Next() {
		var key string
		var snap autoscalingMetricsSnapshot
		if err := found.Scan(&key, &snap.currentCPU, &snap.targetCPU, &snap.currentMemory, &snap.targetMemory); err != nil {
			return fmt.Errorf("read autoscaling metrics: %w", err)
		}
		byKey[key] = snap
	}
	if err := found.Err(); err != nil {
		return err
	}
	for _, i := range targets {
		key := factSourceKey(rows[i].Key)
		snap := byKey[key]
		if !snap.present() && ServiceEventFactType(rows[i].FactType) == EventFactAutoscalingEnded {
			if startedKey, ok := pairedAutoscalingStartedKey(key); ok {
				snap = byKey[startedKey]
			}
		}
		rows[i].CurrentCPU, rows[i].TargetCPU = snap.currentCPU, snap.targetCPU
		rows[i].CurrentMemory, rows[i].TargetMemory = snap.currentMemory, snap.targetMemory
	}
	return nil
}

// attachFactMessages fills the details fact rows keep beyond the feed's
// UNION, in one read: an artifact_fetch_failed fact's ArtifactBuildID and
// ArtifactMessage (w4/m510), a server_failed fact's ServerFailedMessage
// (w6/m634, w10/m780), FactMemoryLimit (w5/m930) and FactExitCode, an image_pull_failed fact's ImagePullMessage (w4/m669),
// an OOM-killed cron_job_run_ended fact's FactMemoryLimit (w22/m848) and a
// canceled one's CanceledBy, which Caller cannot tell from the run's trigger
// when the platform stopped it (w3-routine/300), an
// OOM-killed or evicted job_run_ended fact's FactMemoryLimit / JobEvictionReason
// (w38/m1052), and an OOM-killed build_ended fact's BuildMemoryLimit
// (w33/m590), matching attachDiskUsage so the UNION stays unchanged.
func (s *PGStore) attachFactMessages(ctx context.Context, rows []ServiceEventRow) error {
	at := map[string][]int{}
	for i, r := range rows {
		if r.Source == EventSourceFact && factNeedsDetails(r) {
			key := factSourceKey(r.Key)
			at[key] = append(at[key], i)
		}
	}
	if len(at) == 0 {
		return nil
	}
	found, err := s.Pool.Query(ctx,
		`SELECT f.source_key, f.build_id, f.message, f.memory_limit, f.exit_code, COALESCE(ca.canceled_by, '')
		 FROM service_event_facts f `+cronRunActorsJoin+`
		 WHERE f.source_key = ANY($1)`,
		slices.Collect(maps.Keys(at)))
	if err != nil {
		return fmt.Errorf("read fact details: %w", err)
	}
	defer found.Close()
	for found.Next() {
		var key, buildID, message, memoryLimit, canceledBy string
		var exitCode *int32
		if err := found.Scan(&key, &buildID, &message, &memoryLimit, &exitCode, &canceledBy); err != nil {
			return fmt.Errorf("read fact details: %w", err)
		}
		for _, i := range at[key] {
			switch ServiceEventFactType(rows[i].FactType) {
			case EventFactServerFailed:
				rows[i].ServerFailedMessage, rows[i].FactMemoryLimit, rows[i].FactExitCode = message, memoryLimit, exitCode
			case EventFactImagePullFailed:
				rows[i].ImagePullMessage = message
			case EventFactCronRunEnded:
				rows[i].FactMemoryLimit = memoryLimit
				if rows[i].FactStatus == EventStatusCanceled {
					rows[i].CanceledBy.Subject = canceledBy
				}
			case EventFactJobRunEnded:
				rows[i].FactMemoryLimit = memoryLimit
				if rows[i].ReasonCode == EventReasonEvicted {
					rows[i].JobEvictionReason = message
				}
			case EventFactBuildEnded:
				rows[i].BuildMemoryLimit = message
			default:
				rows[i].ArtifactBuildID = buildID
				rows[i].ArtifactMessage = message
			}
		}
	}
	return found.Err()
}

func factNeedsDetails(r ServiceEventRow) bool {
	switch ServiceEventFactType(r.FactType) {
	case EventFactArtifactFetchFailed, EventFactServerFailed, EventFactImagePullFailed:
		return true
	case EventFactCronRunEnded:
		return r.ReasonCode == EventReasonOOMKilled || r.FactStatus == EventStatusCanceled
	case EventFactBuildEnded:
		return r.ReasonCode == EventReasonOOMKilled
	case EventFactJobRunEnded:
		return r.ReasonCode == EventReasonOOMKilled || r.ReasonCode == EventReasonEvicted
	default:
		return false
	}
}

// ServiceEventWorkspaces returns every workspace that indexes an evt-… id,
// ordered by workspace id; none for an unknown id. A routing read only (w4/m172): the
// verb picks one of them, authorizes there and loads the event through the
// workspace-scoped GetServiceEvent. Event ids are DERIVED from the source row's
// event key (ids.Derive), not minted per workspace, and the key itself embeds a
// globally unique source id — but a workspace:default audit row is indexed
// under every matching owner (migration 0083), so the same id can legitimately
// resolve to several workspaces. The full, deterministic list is returned so
// the caller can prefer one it is a member of instead of the store guessing.
func (s *PGStore) ServiceEventWorkspaces(ctx context.Context, eventID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT workspace_id FROM service_event_index WHERE event_id = $1 ORDER BY workspace_id`, eventID)
	if err != nil {
		return nil, classify("service event", err)
	}
	workspaces, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, classify("service event", err)
	}
	return workspaces, nil
}

// nullFilterBits maps a zero AutoDeployFilter or EdgeCacheFilter to SQL NULL,
// so its predicate in serviceEventsQuery ($10, $12) imposes no discrimination.
func nullFilterBits[F AutoDeployFilter | EdgeCacheFilter](f F) *int16 {
	if f == 0 {
		return nil
	}
	v := int16(f)
	return &v
}

// nullTime maps a zero time.Time to a SQL NULL, so one query text serves the
// bounded and unbounded cases (the `$n IS NULL OR …` guards above) instead of
// concatenating predicates per call.
func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func scanServiceEventRow(row pgx.Row) (ServiceEventRow, error) {
	var r ServiceEventRow
	err := row.Scan(serviceEventScanDestinations(&r)...)
	return r, err
}

func serviceEventScanDestinations(r *ServiceEventRow, trailing ...any) []any {
	destinations := []any{
		&r.Key, &r.At, &r.Source, &r.Phase, &r.DeployID, &r.Trigger, &r.Status, &r.PreDeployStatus, &r.FailureReason, &r.CancelReason, &r.StallReason, &r.Verb, &r.Caller,
		&r.PlanFrom, &r.PlanTo, &r.InstanceCountFrom, &r.InstanceCountTo,
		&r.AutoscalingMinFrom, &r.AutoscalingMaxFrom, &r.AutoscalingMinTo, &r.AutoscalingMaxTo,
		&r.AutoDeployEnabled, &r.ProjectFrom, &r.ProjectTo, &r.EnvironmentFrom, &r.EnvironmentTo,
		&r.HighAvailabilityEnabled, &r.ConnectionPoolEnabled, &r.DiskSizeGB, &r.MaxmemoryPolicy, &r.PersistenceMode,
		&r.Image, &r.CommitID, &r.CommitMessage, &r.StartedAt, &r.FinishedAt,
		&r.FactType, &r.ReasonCode, &r.InstanceID, &r.FromCount, &r.ToCount,
		&r.BranchFrom, &r.BranchTo, &r.CommitURL, &r.FactStatus, &r.FactExitCode, &r.FactRunID, &r.ClearCache, &r.RollbackOf, &r.DiskID,
	}
	return append(destinations, trailing...)
}
