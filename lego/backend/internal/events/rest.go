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

package events

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// rest.go is the events REST fragment: Render's GET /services/{serviceId}/events,
// verified field-by-field against its OpenAPI (render-public-api-1.json,
// operationId list-events) rather than the rendered docs.
//
// Honored, exactly as Render spells them:
//
//	query  type       one event type to filter to
//	query  startTime  RFC3339; DEFAULT now-1h (Render's own default — an
//	                  unparameterized call means the same thing on both)
//	query  endTime    RFC3339; default now
//	query  cursor     opaque; resume after the last item of the previous page
//	query  limit      default 20, 1 to 100, and 0 the first 1000 (core.ZeroFirstThousand)
//	200               a BARE ARRAY of {event, cursor} — no outer object, no
//	                  hasMore/nextCursor (Render's list envelope for this endpoint)
//	event             id (evt-…), timestamp, serviceId, type, details — all five
//	                  present on every item, as Render marks them required
//
// deploy_ended, build_ended and pre_deploy_ended carry Render's deprecated
// integer status beside deployStatus / buildStatus / preDeployStatus, with the
// values Render's own events read (renderEndStatuses, w37/m890).
//
// Diverging, deliberately:
//
//   - Required fields bex does not record are omitted, never invented: an
//     actor's email, a deleted branch's successor, autoscaling criteria of
//     pre-w4/m335 rows, and the disk, maintenance-mode and auto-deploy facts
//     of a row recorded before w3/m317 kept them (w3/m302).
//   - Rejecting a malformed cursor with 400 (Render's behavior here is unspecified).
//
// Mounted under /v1/services, like every other apps-adjacent
// route.

// renderEvent is Render's event object.
type renderEvent struct {
	ID        string        `json:"id"`
	Timestamp string        `json:"timestamp"`
	ServiceID string        `json:"serviceId"`
	Type      string        `json:"type"`
	Details   renderDetails `json:"details"`
}

// renderDetails is the per-type payload. Every field is omitempty, so each type
// serializes exactly the members Render defines for it and a payload-less type
// (service_resumed, maintenance_ended, and bex's config-change types) serializes
// as `{}` — Render's own shape for those.
//
// Each Render-documented type uses the keys of the details member its type
// names (w3/m302); the rest are bex extras a Render client ignores.
//
// Deploy detail enrichment (w1/m47): image, commit info, timing — populated for
// deploy events to enable rich dashboard display without additional queries.
type renderDetails struct {
	// DeployID is a pointer so pre_deploy_ended can send Render's empty
	// deployId, which names no deploy (w37/057); nil omits it.
	DeployID        *string `json:"deployId,omitempty"`
	DeployStatus    string  `json:"deployStatus,omitempty"`
	PreDeployStatus string  `json:"preDeployStatus,omitempty"` // bex extra (w1/m33): the deploy's pre-deploy step outcome
	// FullDeployStatus is the deploy object's own status, present only when the
	// deploy failed (w1/m138): Render's deployStatus collapses every failure
	// kind to "failed". bex extra.
	FullDeployStatus string `json:"fullDeployStatus,omitempty"`
	// FailureReason is the human-actionable cause of a failed deploy, present
	// only on failures (w1/m138). bex extra — Render's deploy_ended has none.
	FailureReason string `json:"failureReason,omitempty"`
	// CancelReason is the neutral cause of a non-user cancel (w4/089). bex extra.
	CancelReason string `json:"cancelReason,omitempty"`
	// StallReason is why an OPEN deploy is not progressing (w4/m112). bex extra.
	StallReason string `json:"stallReason,omitempty"`
	// Status is a run's terminal outcome, a string, on job_run_ended and
	// cron_job_run_ended, and Render's deprecated integer beside the named
	// outcome on deploy_ended, build_ended and pre_deploy_ended
	// (renderEndStatus, w37/m890). nil omits it.
	Status any `json:"status,omitempty"`
	// BuildStatus is build_ended's succeeded|failed|canceled (w7/m66).
	BuildStatus string `json:"buildStatus,omitempty"`
	// BuildID is Render's buildId (w9/m345, w4/m510, w4/710): for
	// build_started, build_ended and pipeline_minutes_exhausted, the deploy's
	// bld- id (w6/m1167); for deploy_started and
	// deploy_ended, the build-source bld- id when the deploy shipped one; for
	// artifact_fetch_failed, the build-source bld- id that could not be fetched.
	BuildID string `json:"buildId,omitempty"`
	// DeployCommandExecutionID is Render's required deployCommandExecutionId
	// on the pre-deploy pair (w4/710, w37/057): pre_deploy_started's dce- run
	// id and pre_deploy_ended's "", as Render's events read live (w37/m890).
	// nil omits it on every other type.
	DeployCommandExecutionID *string `json:"deployCommandExecutionId,omitempty"`
	// Trigger is a deploy's *renderTrigger (deploy_started,
	// pipeline_minutes_exhausted), an edge-cache event's
	// *renderEdgeCacheTrigger, or zero_downtime_redeploy_started's trigger
	// string: Render's event members share the key.
	Trigger any `json:"trigger,omitempty"`
	// Deploy enrichment for dashboard (w1/m47)
	Image         string `json:"image,omitempty"`
	CommitID      string `json:"commitId,omitempty"`
	CommitMessage string `json:"commitMessage,omitempty"`
	StartedAt     string `json:"startedAt,omitempty"`  // RFC3339Nano; nil → omitted
	FinishedAt    string `json:"finishedAt,omitempty"` // RFC3339Nano; nil → omitted
	Actor         string `json:"actor,omitempty"`
	// SuspendedByUser / ResumedByUser are Render's {id, email} objects on
	// the suspender pair (w4/391).
	SuspendedByUser *renderUser `json:"suspendedByUser,omitempty"`
	ResumedByUser   *renderUser `json:"resumedByUser,omitempty"`
	TriggeredByUser string      `json:"triggeredByUser,omitempty"`
	// User is cron_job_run_ended's Render {id, email} user (w4/631).
	User              *renderUser `json:"user,omitempty"`
	ReasonCode        string      `json:"reasonCode,omitempty"`
	InstanceID        string      `json:"instanceID,omitempty"`
	DiskInstanceID    string      `json:"instanceId,omitempty"`
	SnapshotCreatedAt string      `json:"snapshotCreatedAt,omitempty"`
	// FromInstances / ToInstances are the instance counts of
	// instance_count_changed and the autoscaling pair. CurrentCPU / TargetCPU /
	// CurrentMemory / TargetMemory are autoscaling_started's rounded utilization
	// percentages and targets (w33/m752).
	FromInstances *int32 `json:"fromInstances,omitempty"`
	ToInstances   *int32 `json:"toInstances,omitempty"`
	CurrentCPU    *int32 `json:"currentCPU,omitempty"`
	TargetCPU     *int32 `json:"targetCPU,omitempty"`
	CurrentMemory *int32 `json:"currentMemory,omitempty"`
	TargetMemory  *int32 `json:"targetMemory,omitempty"`
	// plan_changed ("Instance Type Changed" on Render) and bex's
	// branch_changed and display_name_changed carry a from/to string pair.
	From *string `json:"from,omitempty"`
	To   *string `json:"to,omitempty"`
	// ID / URL are commit_ignored's commit (Render's "Commit Ignored").
	ID  string `json:"id,omitempty"`
	URL string `json:"url,omitempty"`
	// ImageURL / Message are image_pull_failed's image and its cause.
	ImageURL string `json:"imageURL,omitempty"`
	Message  string `json:"message,omitempty"`
	// DeletedBranch is branch_deleted's branch.
	DeletedBranch string `json:"deletedBranch,omitempty"`
	// JobID is job_run_ended's job.
	JobID string `json:"jobId,omitempty"`
	// service_moved (w6/m134): the before/after public prj-/evm- ids. A side
	// with no placement is omitted, so assign shows only *To, unassign only
	// *From, and a move both.
	ProjectFrom     *string `json:"projectFrom,omitempty"`
	ProjectTo       *string `json:"projectTo,omitempty"`
	EnvironmentFrom *string `json:"environmentFrom,omitempty"`
	EnvironmentTo   *string `json:"environmentTo,omitempty"`
	// FromConfig / ToConfig are autoscaling_config_changed's policies.
	FromConfig *autoscalingState `json:"fromConfig,omitempty"`
	ToConfig   *autoscalingState `json:"toConfig,omitempty"`
	// cron_job_run_ended: Render's run id, and its reason object on a run that
	// failed for an observed cause (w4/m114). deploy_ended, build_ended, and
	// pre_deploy_ended always carry Render's buildDeployEndReason here
	// (w8/m146, w33/m751).
	CronJobRunID string `json:"cronJobRunId,omitempty"`
	Reason       any    `json:"reason,omitempty"`
	// postgres_cluster_leader_changed: Render's leaderId, the new primary.
	LeaderID string `json:"leaderId,omitempty"`
	// postgres_unavailable (w37/m1014): Render's oom flag when an instance
	// out-of-memory kill caused the outage (omitted otherwise).
	OOM *bool `json:"oom,omitempty"`
	// postgres_wal_archive_failed (w37/m1014): Render's coverageEnd (RFC3339),
	// when WAL archive coverage stopped advancing (omitted when unobserved).
	CoverageEnd string `json:"coverageEnd,omitempty"`
	// postgres_ha_status_changed (w37/m1114): true when the platform changed HA
	// rather than a person (nil today: every HA change is a user write).
	System *bool `json:"system,omitempty"`
	// postgres_backup_{completed,failed} and
	// postgres_pitr_checkpoint_{completed,failed} (w37/m1114): Render's
	// whole-second runtime and closed failure reason (TIMED_OUT |
	// RETRIES_EXHAUSTED).
	RuntimeInSeconds    *int32 `json:"runtimeInSeconds,omitempty"`
	BackupFailureReason string `json:"backupFailureReason,omitempty"`
	// postgres_restore_succeeded (w37/m1114): Render's sourceDatabaseId and
	// RFC3339 targetTime (omitted when restoring to latest).
	SourceDatabaseID string `json:"sourceDatabaseId,omitempty"`
	TargetTime       string `json:"targetTime,omitempty"`
	// The Postgres transitions Render names both sides of (w4/m379):
	// postgres_disk_size_changed's sizes in GB, postgres_ha_status_changed's
	// status words, postgres_read_replicas_changed's counts and the
	// postgres_upgrade_* major versions. A side bex did not record is omitted.
	FromDiskSize *int32 `json:"fromDiskSize,omitempty"`
	ToDiskSize   *int32 `json:"toDiskSize,omitempty"`
	FromStatus   string `json:"fromStatus,omitempty"`
	ToStatus     string `json:"toStatus,omitempty"`
	FromReplicas *int32 `json:"fromReplicas,omitempty"`
	ToReplicas   *int32 `json:"toReplicas,omitempty"`
	FromVersion  string `json:"fromVersion,omitempty"`
	ToVersion    string `json:"toVersion,omitempty"`
	// service_disk_usage_high / _recovered (w2/m255): Render's disk details.
	DiskID           string   `json:"diskId,omitempty"`
	DiskName         string   `json:"diskName,omitempty"`
	MountPath        string   `json:"mountPath,omitempty"`
	UsagePercent     *float64 `json:"usagePercent,omitempty"`
	ThresholdPercent *float64 `json:"thresholdPercent,omitempty"`
	// env_group_linked / _unlinked (w4/563): the group, by id and by its name
	// at the time (bex extension; these types are bex's own).
	EnvGroupID   string `json:"envGroupId,omitempty"`
	EnvGroupName string `json:"envGroupName,omitempty"`
	// custom_domain_added / _removed / _verified (w4/m337): the domain's
	// hostname (bex extension; these types are bex's own).
	Domain string `json:"domain,omitempty"`
	// disk_created's size, disk_updated's before and after (w3/m317).
	SizeGB     *int32 `json:"sizeGB,omitempty"`
	FromSizeGB *int32 `json:"fromSizeGB,omitempty"`
	ToSizeGB   *int32 `json:"toSizeGB,omitempty"`
	// maintenance_mode_enabled's toggle and maintenance_mode_uri_updated's
	// pages; an empty URI is Render's default page, so it is sent, not omitted.
	Enabled *bool   `json:"enabled,omitempty"`
	FromURI *string `json:"fromURI,omitempty"`
	ToURI   *string `json:"toURI,omitempty"`
	// auto_deploy_disabled's trigger before it (its reason rides on Reason) and
	// auto_deploy_enabled's trigger after it.
	FromTrigger *string `json:"fromTrigger,omitempty"`
	NewTrigger  *string `json:"newTrigger,omitempty"`
	// artifact_source_changed (w4/m510): the previously and newly linked build
	// source ids; the absent side is omitted.
	FromBuildSourceID string `json:"fromBuildSourceId,omitempty"`
	ToBuildSourceID   string `json:"toBuildSourceId,omitempty"`
}

// unhealthyMessage is server_failed's reason when an instance failed its
// health check and no result was recorded. A recorded one is what the check
// got back, in Render's words: "HTTP health check failed with status code
// 503", "HTTP health check failed (timed out after 5 seconds)", or a connect
// that was refused or timed out (w6/m634).
const unhealthyMessage = "The instance failed its health check"

// diskRestoreFailedMessage is server_failed's reason for a service that a
// failed restore of its disk left stopped. Render publishes no reason for one,
// so bex says it in the reason's one free-text field.
const diskRestoreFailedMessage = "Restoring the disk from a snapshot failed, so the service is stopped"

// toFailureReason maps a failure's closed reason code onto Render's
// failureReason object, the one Render's cron run, job and server_failed
// events share; nil when the cause was not observed. timed_out is a cron
// run's 12-hour deadline (CronRunActiveDeadlineSeconds) or a one-off job's
// 30-day deadline (AppJobDeadlineSeconds, w38/m1052). early_exit is a running
// service's process that ended on its own with status 0 (w8/m158). evicted
// is a cron run's, one-off job's, or running instance's evicted pod, which
// carries why when recorded (w10/m780, w38/m1052). health_check_restart is an
// instance restarted because its health check kept failing (w5/m816): Render's
// unhealthy, and its nonZeroExit when the process answered the restart with
// one, as Render's troubleshooting page reads 137: "Your service did not shut
// down gracefully when Render restarted it because of repeated health check
// failures." disk_restore_failed is a service a failed disk restore left
// stopped.
func toFailureReason(eventType string, d Details) *FailureReason {
	switch d.ReasonCode {
	case store.EventReasonNonZeroExit:
		return &FailureReason{NonZeroExit: d.ExitCode}
	case store.EventReasonOOMKilled:
		return &FailureReason{OOMKilled: &OOMKilledInfo{MemoryLimit: d.MemoryLimit}}
	case store.EventReasonEarlyExit:
		early := true
		return &FailureReason{EarlyExit: &early}
	case store.EventReasonEvicted:
		return &FailureReason{Evicted: true, EvictionReason: d.EvictionReason}
	case store.EventReasonTimedOut:
		var timeout int64
		switch eventType {
		case TypeCronJobRunEnded:
			timeout = appv1alpha1.CronRunActiveDeadlineSeconds
		case TypeJobRunEnded:
			timeout = appv1alpha1.AppJobDeadlineSeconds
		default:
			return nil
		}
		return &FailureReason{TimedOutSeconds: &timeout}
	case store.EventReasonReadinessFailed:
		return &FailureReason{Unhealthy: cmp.Or(d.HealthCheckResult, unhealthyMessage)}
	case store.EventReasonHealthCheckRestart:
		return &FailureReason{Unhealthy: cmp.Or(d.HealthCheckResult, unhealthyMessage), NonZeroExit: d.ExitCode}
	case store.EventReasonDiskRestoreFailed:
		return &FailureReason{Unhealthy: diskRestoreFailedMessage}
	}
	return nil
}

// renderBackupFailureReason maps a failed Postgres backup or PITR checkpoint's
// closed reason_code onto Render's GraphQL enum spelling (w37/m1114).
func renderBackupFailureReason(reasonCode string) string {
	switch reasonCode {
	case store.EventReasonTimedOut:
		return "TIMED_OUT"
	case store.EventReasonRetriesExhausted:
		return "RETRIES_EXHAUSTED"
	default:
		return ""
	}
}

// haStatuses is postgres_ha_status_changed's fromStatus/toStatus: Render's
// words are unverified, so bex says enabled/disabled (ADR018). A toggle is
// recorded only when it changed, so the side before is the opposite one; a row
// with no recorded value has neither.
func haStatuses(enabled *bool) (from, to string) {
	if enabled == nil {
		return "", ""
	}
	if *enabled {
		return "disabled", "enabled"
	}
	return "enabled", "disabled"
}

// haMessage is postgres_ha_status_changed's message (w37/m1014): Render's
// server writes it and no public source records its exact wording, so bex
// uses the words Render's dashboard toasts for its own HA toggle (ADR018).
// A row with no recorded value carries none, so the dashboard falls back to
// "HA status changed".
func haMessage(enabled *bool) string {
	if enabled == nil {
		return ""
	}
	if *enabled {
		return "High availability enabled"
	}
	return "High availability disabled"
}

// keyValueConfigRestartReason is key_value_config_restart's reason: bex's only
// restarting Key Value change is a configuration write (the persistence mode;
// an eviction-policy change restarts nothing, w4/m330). Render's own code is
// unverified (ADR018).
const keyValueConfigRestartReason = "config_change"

// keyValueConfigRestartMessage is key_value_config_restart's message, naming
// the persistence mode the instance restarted into when the row recorded it.
func keyValueConfigRestartMessage(persistenceMode *string) string {
	if persistenceMode == nil {
		return "The configuration changed; the instance restarted to apply it."
	}
	return "Persistence mode changed to " + *persistenceMode + "; the instance restarted to apply it."
}

// imagePullFailedMessage is the message of an image_pull_failed fact recorded
// before the fact kept its cause (w4/m669), and of one whose deploy named none.
const imagePullFailedMessage = "The image could not be pulled"

// autoscalingState is one side of autoscaling_config_changed: Render's
// autoscaling config, the body of its PUT …/autoscaling (w4/m335). A disable
// keeps the config turned off, as Render's does (w4/597), so a disable's
// toConfig is its fromConfig turned off and an enable's fromConfig is the kept
// config; a side with no config reads as bex's GET …/autoscaling does without
// autoscaling: zero bounds and no criterion enabled.
// Criteria is nil only on an enabled side recorded before the targets were, as
// an enabled config always has one.
type autoscalingState struct {
	Enabled  bool                 `json:"enabled"`
	Min      int32                `json:"min"`
	Max      int32                `json:"max"`
	Criteria *autoscalingCriteria `json:"criteria,omitempty"`
}

type autoscalingCriteria struct {
	CPU    autoscalingCriterion `json:"cpu"`
	Memory autoscalingCriterion `json:"memory"`
}

type autoscalingCriterion struct {
	Enabled    bool  `json:"enabled"`
	Percentage int32 `json:"percentage"`
}

// autoscalingSide is one side's config; enabled is false for settings a
// disable kept, and nil reads as running wherever there are settings.
func autoscalingSide(enabled *bool, minimum, maximum, cpu, memory *int32) *autoscalingState {
	if minimum == nil || maximum == nil {
		return &autoscalingState{Criteria: &autoscalingCriteria{}}
	}
	side := &autoscalingState{Enabled: enabled == nil || *enabled, Min: *minimum, Max: *maximum}
	if cpu != nil || memory != nil {
		side.Criteria = &autoscalingCriteria{CPU: autoscalingTarget(cpu), Memory: autoscalingTarget(memory)}
	}
	return side
}

func autoscalingTarget(percent *int32) autoscalingCriterion {
	if percent == nil {
		return autoscalingCriterion{}
	}
	return autoscalingCriterion{Enabled: true, Percentage: *percent}
}

// renderTrigger is deploy_started's trigger object — Render's six booleans
// always present, as Render marks them required, plus bex's deployHook.
// renderUser is Render's {id, email} user object (w4/391).
type renderUser struct {
	ID    string `json:"id"`
	Email string `json:"email,omitempty"`
}

func toRenderUser(u *core.UserRef) *renderUser {
	if u == nil {
		return nil
	}
	return &renderUser{ID: u.ID, Email: u.Email}
}

type renderTrigger struct {
	FirstBuild       bool `json:"firstBuild"`
	EnvUpdated       bool `json:"envUpdated"`
	Manual           bool `json:"manual"`
	DeployedByRender bool `json:"deployedByRender"`
	ClearCache       bool `json:"clearCache"`
	Rollback         bool `json:"rollback"`
	// RollbackTargetDeployID and NewCommit are Render's optional trigger
	// fields (w4/690), omitted when the deploy has none.
	RollbackTargetDeployID string `json:"rollbackTargetDeployId,omitempty"`
	NewCommit              string `json:"newCommit,omitempty"`
	UpdatedProperty        string `json:"updatedProperty,omitempty"`
	// DeployHook is additive — a Render client ignores the unknown key, and
	// every Render-named flag keeps its Render meaning. See Trigger.DeployHook.
	DeployHook bool `json:"deployHook"`
	// User is the human who triggered the deploy (w4/391).
	User *renderUser `json:"user,omitempty"`
}

// renderEdgeCacheTrigger is Render's trigger on edge_cache_enabled,
// edge_cache_disabled and edge_cache_purged (w9/m345): manual and system are
// required, user names the person whose write changed the cache.
type renderEdgeCacheTrigger struct {
	Manual bool        `json:"manual"`
	User   *renderUser `json:"user,omitempty"`
	System bool        `json:"system"`
}

// renderCronRunStatus maps the stored lifecycle word onto Render's cronJobRun
// status enum (pending|successful|unsuccessful|canceled), the vocabulary the
// same run carries on GET /v1/cron-jobs/{id}/runs (w4/507). job_run_ended's
// status and the build/pre-deploy statuses keep succeeded|failed|canceled,
// which Render documents for them.
func renderCronRunStatus(status string) string {
	switch status {
	case store.EventStatusSucceeded:
		return "successful"
	case store.EventStatusFailed:
		return "unsuccessful"
	}
	return status
}

// renderEndStatuses is Render's deprecated integer status on deploy_ended,
// build_ended and pre_deploy_ended for each named outcome, as Render's
// list-events and retrieve-event both read it live (w37/m890, 2026-12-26,
// docs/render-artifacts/service-events.md). The pinned OpenAPI types it as an
// integer and lists no values. Each type numbers its outcomes its own way.
var renderEndStatuses = map[string]map[string]int{
	TypeBuildEnded:     {store.EventStatusSucceeded: 2, store.EventStatusFailed: 3, store.EventStatusCanceled: 4},
	TypeDeployEnded:    {store.EventStatusSucceeded: 2, store.EventStatusFailed: 4, store.EventStatusCanceled: 5},
	TypePreDeployEnded: {store.EventStatusSucceeded: 1, store.EventStatusFailed: 2, store.EventStatusCanceled: 3},
}

// renderEndStatus is the integer status of an eventType that ended with
// outcome, or nil, which leaves status out, for an outcome Render's events
// were not read with.
func renderEndStatus(eventType, outcome string) any {
	if n, ok := renderEndStatuses[eventType][outcome]; ok {
		return n
	}
	return nil
}

// stringStatus is a run's string status, or nil, which leaves status out,
// when none was recorded.
func stringStatus(status string) any {
	if status == "" {
		return nil
	}
	return status
}

func toRenderEvent(e Event) renderEvent {
	d := renderDetails{
		DeployStatus:     e.Details.DeployStatus,
		PreDeployStatus:  e.Details.PreDeployStatus,
		FullDeployStatus: e.Details.FullDeployStatus,
		FailureReason:    e.Details.FailureReason,
		CancelReason:     e.Details.CancelReason,
		StallReason:      e.Details.StallReason,
		BuildID:          e.Details.BuildID,
		Image:            e.Details.Image,
		CommitID:         e.Details.CommitID,
		CommitMessage:    e.Details.CommitMessage,
		StartedAt:        formatTime(e.Details.StartedAt),
		FinishedAt:       formatTime(e.Details.FinishedAt),
		Actor:            e.Details.Actor,
		SuspendedByUser:  toRenderUser(e.Details.SuspendedByUser),
		ResumedByUser:    toRenderUser(e.Details.ResumedByUser),
		TriggeredByUser:  e.Details.TriggeredByUser,
		User:             toRenderUser(e.Details.User),
		ReasonCode:       e.Details.ReasonCode,
		InstanceID:       e.Details.InstanceID,
	}
	if e.Details.DeployID != "" {
		d.DeployID = new(e.Details.DeployID)
	}
	if t := e.Details.Trigger; t != nil {
		d.Trigger = &renderTrigger{
			FirstBuild:             t.FirstBuild,
			EnvUpdated:             t.EnvUpdated,
			Manual:                 t.Manual,
			DeployedByRender:       t.DeployedByRender,
			ClearCache:             t.ClearCache,
			Rollback:               t.Rollback,
			DeployHook:             t.DeployHook,
			RollbackTargetDeployID: t.RollbackTargetDeployID,
			NewCommit:              t.NewCommit,
			UpdatedProperty:        t.UpdatedProperty,
			User:                   toRenderUser(t.User),
		}
	}
	if t := e.Details.EdgeCacheTrigger; t != nil {
		// A caller's cache write is manual; a plan change's toggle is the
		// system's, still naming the caller who changed the plan (w9/088).
		d.Trigger = &renderEdgeCacheTrigger{Manual: !t.System, User: toRenderUser(t.User), System: t.System}
	}
	// Each family names its own event types, so one of them at most fills the
	// type's own fields.
	renderRunDetails(&d, &e)
	renderDatastoreDetails(&d, &e)
	renderSettingsDetails(&d, &e)
	return renderEvent{
		ID:        e.ID,
		Timestamp: core.EventTimestamp(e.At),
		ServiceID: e.ServiceID,
		Type:      e.Type,
		Details:   d,
	}
}

// renderRunDetails fills the fields of a deploy, build, run, instance or
// repository event.
func renderRunDetails(d *renderDetails, e *Event) {
	switch e.Type {
	case TypeBranchChanged:
		d.From = &e.Details.BranchFrom
		d.To = &e.Details.BranchTo
	case TypeBranchDeleted:
		d.DeletedBranch = e.Details.BranchFrom
	case TypeCommitIgnored:
		d.ID, d.URL = e.Details.CommitID, e.Details.CommitURL
		d.CommitID = ""
	case TypeServerFailed:
		if reason := toFailureReason(e.Type, e.Details); reason != nil {
			d.Reason = reason
		}
		d.ReasonCode = ""
	case TypeImagePullFailed:
		// The cause the deploy failed with (store.ServiceEventRow.ImagePullMessage).
		d.ImageURL, d.Message = e.Details.Image, cmp.Or(e.Details.Message, imagePullFailedMessage)
		d.Image, d.ReasonCode = "", ""
	case TypeArtifactFetchFailed:
		d.BuildID = e.Details.BuildID
		d.Message = cmp.Or(e.Details.Message, store.DefaultArtifactFetchFailedMessage)
		d.Image, d.ReasonCode, d.DeployID = "", "", nil
	case TypeJobRunEnded:
		d.Status, d.JobID = stringStatus(e.Details.Status), e.Details.JobID
		if reason := toFailureReason(e.Type, e.Details); reason != nil {
			d.Reason = reason
		}
		d.ReasonCode = ""
	case TypeAutoscalingStarted, TypeAutoscalingEnded:
		d.FromInstances = e.Details.FromCount
		d.ToInstances = e.Details.ToCount
		if e.Type == TypeAutoscalingStarted {
			d.CurrentCPU, d.TargetCPU = e.Details.CurrentCPU, e.Details.TargetCPU
			d.CurrentMemory, d.TargetMemory = e.Details.CurrentMemory, e.Details.TargetMemory
		}
	case TypeZeroDowntimeRedeployStarted:
		if e.Details.RedeployTrigger != "" {
			d.Trigger = e.Details.RedeployTrigger
		}
	case TypeCronJobRunStarted:
		d.CronJobRunID = e.Details.CronJobRunID
	case TypeCronJobRunEnded:
		d.CronJobRunID = e.Details.CronJobRunID
		d.Status = stringStatus(renderCronRunStatus(e.Details.Status))
		if reason := toFailureReason(e.Type, e.Details); reason != nil {
			d.Reason = reason
		}
	case TypeBuildEnded:
		d.BuildStatus, d.Status = e.Details.Status, renderEndStatus(e.Type, e.Details.Status)
		if e.Details.EndReason != nil {
			d.Reason = e.Details.EndReason
		}
		// A build that ran out of memory says so in Render's reason
		// (w33/m590), not in bex's reasonCode.
		if d.ReasonCode == store.EventReasonOOMKilled {
			d.ReasonCode = ""
		}
	case TypePreDeployStarted:
		d.DeployCommandExecutionID = new(e.Details.DeployCommandExecutionID)
	case TypePreDeployEnded:
		// Render's pre_deploy_ended names neither its deploy nor its run:
		// both keys are there, empty (read live, w37/m890).
		d.DeployID, d.DeployCommandExecutionID = new(""), new("")
		d.PreDeployStatus, d.Status = e.Details.Status, renderEndStatus(e.Type, e.Details.Status)
		if e.Details.EndReason != nil {
			d.Reason = e.Details.EndReason
		}
	case TypeDeployEnded:
		d.Status = renderEndStatus(e.Type, e.Details.DeployStatus)
		if e.Details.EndReason != nil {
			d.Reason = e.Details.EndReason
		}
	case TypeServerRestarted:
		d.User = nil
	}
}

// renderDatastoreDetails fills the fields of a Postgres or Key Value event.
func renderDatastoreDetails(d *renderDetails, e *Event) {
	switch e.Type {
	case TypePostgresUnavailable:
		if e.Details.ReasonCode == store.EventReasonOOMKilled {
			d.OOM = new(true)
		}
	case TypePostgresWALArchiveFailed:
		if at := e.Details.CoverageEnd; at != nil && !at.IsZero() {
			d.CoverageEnd = at.UTC().Format(time.RFC3339)
		}
	case TypePostgresBackupCompleted, TypePostgresPITRCheckpointCompleted:
		d.RuntimeInSeconds = e.Details.RuntimeInSeconds
	case TypePostgresBackupFailed, TypePostgresPITRCheckpointFailed:
		d.RuntimeInSeconds = e.Details.RuntimeInSeconds
		d.BackupFailureReason = renderBackupFailureReason(e.Details.ReasonCode)
	case TypePostgresRestoreSucceeded:
		d.SourceDatabaseID = e.Details.SourceDatabaseID
		if at := e.Details.RecoveryTargetTime; at != nil && !at.IsZero() {
			d.TargetTime = at.UTC().Format(time.RFC3339)
		}
	case TypePostgresClusterLeaderChanged:
		d.LeaderID = e.Details.LeaderID
	case TypePostgresConnectionPoolEnabledChanged:
		d.Enabled = e.Details.ConnectionPoolEnabled
	case TypePostgresDiskAutoscalingEnabledChanged:
		d.Enabled = e.Details.DiskAutoscalingEnabled
	case TypePostgresDiskSizeChanged:
		d.FromDiskSize, d.ToDiskSize = e.Details.DiskSizeFromGB, e.Details.DiskSizeGB
	case TypePostgresHAStatusChanged:
		d.FromStatus, d.ToStatus = haStatuses(e.Details.HighAvailabilityEnabled)
		d.Message = haMessage(e.Details.HighAvailabilityEnabled)
		d.System = e.Details.System
	case TypePostgresReadReplicasChanged:
		d.FromReplicas, d.ToReplicas = e.Details.ReadReplicasFrom, e.Details.ReadReplicasTo
	case TypePostgresUpgradeStarted, TypePostgresUpgradeSucceeded, TypePostgresUpgradeFailed:
		d.FromVersion, d.ToVersion = e.Details.VersionFrom, e.Details.VersionTo
	case TypeKeyValueConfigRestart:
		d.Reason, d.Message = keyValueConfigRestartReason, keyValueConfigRestartMessage(e.Details.PersistenceMode)
	}
}

// renderSettingsDetails fills the fields of a change to a service's settings,
// disks, domains or linked environment groups.
func renderSettingsDetails(d *renderDetails, e *Event) {
	switch e.Type {
	case TypePlanChanged:
		d.From = e.Details.PlanFrom
		d.To = e.Details.PlanTo
	case TypeInstanceCountChanged:
		d.FromInstances = e.Details.InstanceCountFrom
		d.ToInstances = e.Details.InstanceCountTo
	case TypeAutoscalingConfigChanged:
		d.FromConfig = autoscalingSide(e.Details.AutoscalingEnabledFrom, e.Details.AutoscalingMinFrom, e.Details.AutoscalingMaxFrom, e.Details.AutoscalingCPUFrom, e.Details.AutoscalingMemoryFrom)
		d.ToConfig = autoscalingSide(nil, e.Details.AutoscalingMinTo, e.Details.AutoscalingMaxTo, e.Details.AutoscalingCPUTo, e.Details.AutoscalingMemoryTo)
		if !d.ToConfig.Enabled && d.FromConfig.Enabled {
			kept := *d.FromConfig
			kept.Enabled = false
			d.ToConfig = &kept
		}
	case TypeArtifactSourceChanged:
		d.FromBuildSourceID = e.Details.FromBuildSourceID
		d.ToBuildSourceID = e.Details.ToBuildSourceID
	case TypeServiceMoved:
		d.ProjectFrom = e.Details.ProjectFrom
		d.ProjectTo = e.Details.ProjectTo
		d.EnvironmentFrom = e.Details.EnvironmentFrom
		d.EnvironmentTo = e.Details.EnvironmentTo
	case TypeDiskSnapshotRestored:
		d.User = nil
		d.DiskID = e.Details.DiskID
		d.DiskInstanceID, d.InstanceID = d.InstanceID, ""
		if at := e.Details.SnapshotCreatedAt; at != nil && !at.IsZero() {
			d.SnapshotCreatedAt = at.UTC().Format(time.RFC3339)
		}
	case TypeDiskDeleted:
		d.DiskID = e.Details.DiskID
	case TypeDiskCreated:
		d.DiskID, d.SizeGB = e.Details.DiskID, e.Details.DiskSizeGB
	case TypeDiskUpdated:
		d.DiskID, d.FromSizeGB, d.ToSizeGB = e.Details.DiskID, e.Details.DiskSizeFromGB, e.Details.DiskSizeGB
	case TypeMaintenanceModeEnabled:
		d.Enabled = e.Details.MaintenanceEnabled
	case TypeMaintenanceModeURIUpdated:
		d.FromURI, d.ToURI = e.Details.MaintenanceURIFrom, e.Details.MaintenanceURITo
	case TypeAutoDeployEnabled:
		d.NewTrigger = e.Details.AutoDeployTrigger
	case TypeAutoDeployDisabled:
		d.FromTrigger = e.Details.AutoDeployTrigger
		if reason := e.Details.AutoDeployReason; reason != nil {
			d.Reason = *reason
		}
	case TypeServiceDiskUsageHigh, TypeServiceDiskUsageRecovered:
		d.DiskID, d.DiskName, d.MountPath = e.Details.DiskID, e.Details.DiskName, e.Details.MountPath
		d.UsagePercent, d.ThresholdPercent = e.Details.UsagePercent, e.Details.ThresholdPercent
	case TypeEnvGroupLinked, TypeEnvGroupUnlinked:
		d.EnvGroupID, d.EnvGroupName = e.Details.EnvGroupID, e.Details.EnvGroupName
	case TypeDisplayNameChanged:
		if e.Details.DisplayNameTo != "" {
			d.From, d.To = &e.Details.DisplayNameFrom, &e.Details.DisplayNameTo
		}
	case TypeCustomDomainAdded, TypeCustomDomainRemoved, TypeCustomDomainVerified:
		d.Domain = e.Details.Domain
	}
}

// eventWithCursor is Render's list-item envelope for this endpoint: the cursor is
// a SIBLING of the event, not a member of it.
type eventWithCursor struct {
	Event  renderEvent `json:"event"`
	Cursor string      `json:"cursor"`
}

func toEventList(events []Event) []eventWithCursor {
	out := make([]eventWithCursor, 0, len(events))
	for _, e := range events {
		out = append(out, eventWithCursor{Event: toRenderEvent(e), Cursor: e.Cursor})
	}
	return out
}

// filterFromQuery translates Render's type/startTime/endTime/cursor/limit query
// params into Filter, over the one shared translator (FilterOf) the GraphQL and
// MCP fragments also use. `type` may name several types comma-separated or
// repeated; the Render request gate has already refused the first it does not
// know, first of all (judgeEventTypes in internal/api), and judged the limit
// and bounds, which FilterOf checks again for a handler served without the
// gate.
//
// includeBexEvents is bex's one addition (w22/m984), as on the audit log: the
// list answers only Render's vocabulary, the closed enum its SDKs parse,
// unless it is true, and then the gate also admits bex's types in `type`.
func filterFromQuery(q url.Values) (Filter, error) {
	includeBex, err := core.IncludeBexEvents(q)
	if err != nil {
		return Filter{}, err
	}
	limit, err := core.ZeroFirstThousand.QueryPageLimit(q)
	if err != nil {
		return Filter{}, err
	}
	f, err := FilterOf(typeArg, core.ListedValues(q, "type"), core.QueryArg(q, "startTime"), core.QueryArg(q, "endTime"), q.Get("cursor"), limit)
	if err != nil {
		return Filter{}, err
	}
	f.RenderTypesOnly = !includeBex
	return f, nil
}

// RegisterREST mounts Render's service-scoped list and global retrieve routes.
// Store unwired ⇒ the Service returns core.ErrEventsUnavailable ⇒ 503 on these
// routes only.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	const base = "/v1/services"
	mux.HandleFunc("GET "+base+"/{id}/events", func(w http.ResponseWriter, r *http.Request) {
		events, err := s.listWith(r.Context(), r.PathValue("id"), func() (Filter, error) {
			return filterFromQuery(r.URL.Query())
		})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toEventList(events))
	})
	mux.HandleFunc("GET /v1/events/{eventId}", core.HandleMapped(http.StatusOK, func(r *http.Request) (Event, error) {
		// Render's route has no owner selector because its dashboard resolves the
		// active workspace out of band. Bex accepts the same optional ownerId used
		// by its other caller-scoped REST reads so a dashboard source-event link in
		// a non-default workspace cannot silently fall back to the caller's oldest
		// membership. Authorization still validates membership in Service.Get.
		ctx := core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId"))
		event, err := s.Get(ctx, r.PathValue("eventId"))
		return event, restEventErr(err)
	}, toRenderEvent))
}

// errRESTEventNotFound is REST's not-found of an event, which the composed
// server answers in Render's words, `not found: event: <id>` (renderNotFound
// in package api).
var errRESTEventNotFound = core.NotFound("event")

// restEventErr is Get's err on REST, where Render answers an id that is not an
// event's as one no event has (read live 2026-12-25, w6/409): either reads as
// errRESTEventNotFound. GraphQL and MCP keep Get's own refusals.
func restEventErr(err error) error {
	var coded *core.CodedError
	if errors.As(err, &coded) && (coded.Code == EventIDInvalidCode || coded.Code == EventNotFoundCode) {
		return errRESTEventNotFound
	}
	return err
}
