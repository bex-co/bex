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
	"fmt"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// graphql.go is the GraphQL fragment: one read query, serviceEvents(serviceId, …),
// for the dashboard's Events tab (w5/007) — the same service-scoped-list naming
// deploys(serviceId) established. It exposes the same objects the REST fragment
// renders (same ids, same types, same details, same cursors), because both go
// through the one Service.List; TestEventSurfaceParity holds them to it.
//
// The arguments mirror Render's REST query params 1:1 (type/startTime/endTime/
// cursor/limit), including the now-1h default window — a dashboard tab that wants
// yesterday passes startTime, exactly as a REST client must — and including
// `type`'s comma-separated multi-type form ("deploy_ended,server_failed").

var triggerGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DeployTrigger",
	Fields: graphql.Fields{
		"firstBuild": gqlutil.BoolField(func(t Trigger) any { return t.FirstBuild }),
		"envUpdated": gqlutil.BoolField(func(t Trigger) any { return t.EnvUpdated }),
		// A manual deploy a token opened is an API deploy, not a Dashboard
		// click, as Deploy.triggerDetails.type says (w1/m805).
		"manual":           gqlutil.BoolField(func(t Trigger) any { return t.Manual && !t.WithAPIKey }),
		"deployedByRender": gqlutil.BoolField(func(t Trigger) any { return t.DeployedByRender }),
		"clearCache":       gqlutil.BoolField(func(t Trigger) any { return t.ClearCache }),
		"rollback":         gqlutil.BoolField(func(t Trigger) any { return t.Rollback }),
		// Render's optional trigger fields (w4/690); null when absent.
		"rollbackTargetDeployId": gqlutil.OptionalStrField(func(t Trigger) any { return t.RollbackTargetDeployID }),
		"newCommit":              gqlutil.OptionalStrField(func(t Trigger) any { return t.NewCommit }),
		"updatedProperty":        gqlutil.OptionalStrField(func(t Trigger) any { return t.UpdatedProperty }),
		// bex extension — see Trigger.DeployHook (w4/104).
		"deployHook": gqlutil.BoolField(func(t Trigger) any { return t.DeployHook }),
		"withApiKey": gqlutil.BoolField(func(t Trigger) any { return t.WithAPIKey }),
		"userAgent":  gqlutil.OptionalStrField(func(t Trigger) any { return t.UserAgent }),
		"user":       gqlutil.UserRefField(func(t Trigger) *core.UserRef { return t.User }),
	},
})

// edgeCacheTriggerGQLType is Render's trigger on the edge-cache events
// (w9/m345), distinct from DeployTrigger as on Render.
var edgeCacheTriggerGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EdgeCacheTrigger",
	Fields: graphql.Fields{
		// A caller's cache write is manual; a plan change's toggle is the
		// system's (w9/088).
		"manual": gqlutil.BoolField(func(t EdgeCacheTrigger) any { return !t.System }),
		"system": gqlutil.BoolField(func(t EdgeCacheTrigger) any { return t.System }),
		"user":   gqlutil.UserRefField(func(t EdgeCacheTrigger) *core.UserRef { return t.User }),
	},
})

// endReasonIDGQLType, failureReasonGQLType and endReasonGQLType are Render's
// buildDeployEndReason on deploy_ended / build_ended / pre_deploy_ended
// (w8/m146, w33/m751).
var endReasonIDGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildDeployEndReasonId",
	Fields: graphql.Fields{
		"id": gqlutil.StrField(func(r EndReasonID) any { return r.ID }),
	},
})

var oomKilledGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OomKilled",
	Fields: graphql.Fields{
		"memoryLimit": gqlutil.StrField(func(o OOMKilledInfo) any { return o.MemoryLimit }),
	},
})

var failureReasonGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "FailureReason",
	Fields: graphql.Fields{
		"earlyExit":       gqlutil.BoolField(func(f FailureReason) any { return f.EarlyExit }),
		"evicted":         gqlutil.BoolField(func(f FailureReason) any { return f.Evicted }),
		"evictionReason":  gqlutil.StrField(func(f FailureReason) any { return f.EvictionReason }),
		"nonZeroExit":     gqlutil.IntField(func(f FailureReason) any { return f.NonZeroExit }),
		"timedOutSeconds": gqlutil.IntField(func(f FailureReason) any { return f.TimedOutSeconds }),
		"oomKilled": &graphql.Field{Type: oomKilledGQLType, Resolve: gqlutil.Field(func(f FailureReason) any {
			if f.OOMKilled == nil {
				return nil
			}
			return *f.OOMKilled
		})},
	},
})

func endReasonIDField(get func(EndReason) *EndReasonID) *graphql.Field {
	return &graphql.Field{Type: endReasonIDGQLType, Resolve: gqlutil.Field(func(r EndReason) any {
		if id := get(r); id != nil {
			return *id
		}
		return nil
	})}
}

var endReasonGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildDeployEndReason",
	Fields: graphql.Fields{
		"buildFailed": endReasonIDField(func(r EndReason) *EndReasonID { return r.BuildFailed }),
		"newBuild":    endReasonIDField(func(r EndReason) *EndReasonID { return r.NewBuild }),
		"newDeploy":   endReasonIDField(func(r EndReason) *EndReasonID { return r.NewDeploy }),
		"failure": &graphql.Field{Type: failureReasonGQLType, Resolve: gqlutil.Field(func(r EndReason) any {
			if r.Failure == nil {
				return nil
			}
			return *r.Failure
		})},
		// The canceler Render's dashboard reads on deploy_ended (w1/m762):
		// the person who canceled the deploy, else null, and whether an API
		// key asked. REST and MCP keep Render's public reason, without them.
		"canceledBy":         gqlutil.UserRefField(func(r EndReason) *core.UserRef { return r.CanceledBy }),
		"canceledWithApiKey": gqlutil.ReqBoolField(func(r EndReason) any { return r.CanceledWithAPIKey }),
	},
})

var autoscalingDirectionGQLEnum = graphql.NewEnum(graphql.EnumConfig{
	Name: "AutoscalingDirection",
	Values: graphql.EnumValueConfigMap{
		AutoscalingDirectionAboveTarget: &graphql.EnumValueConfig{Value: AutoscalingDirectionAboveTarget},
		AutoscalingDirectionBelowTarget: &graphql.EnumValueConfig{Value: AutoscalingDirectionBelowTarget},
		AutoscalingDirectionUnknown:     &graphql.EnumValueConfig{Value: AutoscalingDirectionUnknown},
	},
})

var autoscalingResourceGQLEnum = graphql.NewEnum(graphql.EnumConfig{
	Name: "AutoscalingResource",
	Values: graphql.EnumValueConfigMap{
		AutoscalingResourceAllMetrics:         &graphql.EnumValueConfig{Value: AutoscalingResourceAllMetrics},
		AutoscalingResourceConcurrentRequests: &graphql.EnumValueConfig{Value: AutoscalingResourceConcurrentRequests},
		AutoscalingResourceCPU:                &graphql.EnumValueConfig{Value: AutoscalingResourceCPU},
		AutoscalingResourceMemory:             &graphql.EnumValueConfig{Value: AutoscalingResourceMemory},
		AutoscalingResourceUnknown:            &graphql.EnumValueConfig{Value: AutoscalingResourceUnknown},
	},
})

// autoscalingReasonGQLType is Render's GraphQL AutoscalingReason on
// AutoscalingStarted and AutoscalingEnded (w37/034).
var autoscalingReasonGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AutoscalingReason",
	Fields: graphql.Fields{
		"direction": gqlutil.Typed(graphql.NewNonNull(autoscalingDirectionGQLEnum), func(r AutoscalingReason) any { return r.Direction }),
		"resource":  gqlutil.Typed(graphql.NewNonNull(autoscalingResourceGQLEnum), func(r AutoscalingReason) any { return r.Resource }),
	},
})

// eventDetailsGQLType is the per-type payload, flattened: a field is null for a
// type that does not define it (GraphQL has no ergonomic union-per-type here, and
// a client selects only the fields its type needs anyway).
var eventDetailsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ServiceEventDetails",
	Fields: graphql.Fields{
		"deployId":     gqlutil.StrField(func(d Details) any { return d.DeployID }),
		"deployStatus": gqlutil.StrField(func(d Details) any { return d.DeployStatus }),
		// preDeployStatus is the deploy's pre-deploy step outcome (w1/m33) — the
		// dashboard's Events tab shows it to tell a migration failure apart from a
		// health-check failure. Empty when no pre-deploy step ran.
		"preDeployStatus": gqlutil.StrField(func(d Details) any { return d.PreDeployStatus }),
		// fullDeployStatus is the deploy object's own status, present only when
		// the deploy failed (w1/m138) — Render's deployStatus collapses every
		// failure kind to "failed". bex extra.
		"fullDeployStatus": gqlutil.StrField(func(d Details) any { return d.FullDeployStatus }),
		// failureReason is the human-actionable cause of a failed deploy,
		// present only on failures (w1/m138). bex extra.
		"failureReason": gqlutil.StrField(func(d Details) any { return d.FailureReason }),
		// cancelReason is the neutral cause of a non-user cancel (w4/089) —
		// "Superseded by dep-…". Empty for user cancels. bex extra.
		"cancelReason": gqlutil.StrField(func(d Details) any { return d.CancelReason }),
		// w4/m112: why an OPEN deploy is not progressing; deploy_started only.
		"stallReason": gqlutil.StrField(func(d Details) any { return d.StallReason }),
		// The failure, stall and cancel sentences by code (w4/566, w4/591), as
		// on Deploy.
		"failureReasonTemplate": gqlutil.DeployReasonField(func(d Details) string { return d.FailureReason }),
		"stallReasonTemplate":   gqlutil.DeployReasonField(func(d Details) string { return d.StallReason }),
		"cancelReasonTemplate":  gqlutil.DeployReasonField(func(d Details) string { return d.CancelReason }),
		// status is a lifecycle-step event's terminal outcome (w7/m66, w33/m750):
		// build_ended / pre_deploy_ended / initial_deploy_hook_ended / job_run_ended → succeeded|failed|canceled.
		"status": gqlutil.StrField(func(d Details) any { return d.Status }),
		// Deploy enrichment for dashboard Events view (w1/m47): image, commit info, timing
		"image": gqlutil.StrField(func(d Details) any { return d.Image }),
		// deploy_started / deploy_ended (w37/m1121): the digest image resolved
		// to when the deploy went live, Render's imageSHA that titles a
		// tag-only image deploy; null while unknown or for a Git-backed deploy.
		"imageSha":        gqlutil.OptionalStrField(func(d Details) any { return d.ImageSHA }),
		"commitId":        gqlutil.StrField(func(d Details) any { return d.CommitID }),
		"commitMessage":   gqlutil.StrField(func(d Details) any { return d.CommitMessage }),
		"startedAt":       gqlutil.StrField(func(d Details) any { return formatTime(d.StartedAt) }),
		"finishedAt":      gqlutil.StrField(func(d Details) any { return formatTime(d.FinishedAt) }),
		"actor":           gqlutil.StrField(func(d Details) any { return d.Actor }),
		"suspendedByUser": gqlutil.UserRefField(func(d Details) *core.UserRef { return d.SuspendedByUser }),
		"resumedByUser":   gqlutil.UserRefField(func(d Details) *core.UserRef { return d.ResumedByUser }),
		// user includes the key creator for a restart or disk restore (w1/261).
		"user": gqlutil.UserRefField(func(d Details) *core.UserRef { return d.User }),
		"triggeredByUser": &graphql.Field{
			Type: graphql.String, Resolve: gqlutil.Field(func(d Details) any { return d.TriggeredByUser }),
		},
		"reasonCode":        gqlutil.StrField(func(d Details) any { return d.ReasonCode }),
		"instanceId":        gqlutil.StrField(func(d Details) any { return d.InstanceID }),
		"snapshotCreatedAt": gqlutil.OptionalStrField(func(d Details) any { return d.render.SnapshotCreatedAt }),
		"commitUrl":         gqlutil.StrField(func(d Details) any { return d.CommitURL }),
		"fromInstances":     gqlutil.IntField(func(d Details) any { return d.render.FromInstances }),
		"toInstances":       gqlutil.IntField(func(d Details) any { return d.render.ToInstances }),
		// Legacy aliases kept for existing GraphQL/mobile clients; prefer
		// fromInstances/toInstances, which match Render's REST/MCP names for
		// both autoscaling_* and instance_count_changed.
		"fromCount": gqlutil.IntField(func(d Details) any { return d.FromCount }),
		"toCount":   gqlutil.IntField(func(d Details) any { return d.ToCount }),
		// autoscaling_started (w33/m752): observed CPU and memory utilization
		// percentages and configured targets; null on autoscaling_ended,
		// bounds-only transitions, and pre-migration rows.
		"currentCPU":    gqlutil.IntField(func(d Details) any { return d.CurrentCPU }),
		"targetCPU":     gqlutil.IntField(func(d Details) any { return d.TargetCPU }),
		"currentMemory": gqlutil.IntField(func(d Details) any { return d.CurrentMemory }),
		"targetMemory":  gqlutil.IntField(func(d Details) any { return d.TargetMemory }),
		// autoscaling_started and autoscaling_ended (w37/034): Render's typed
		// AutoscalingReason { direction resource }; named autoscalingReason
		// because reason owns BuildDeployEndReason.
		"autoscalingReason": &graphql.Field{Type: autoscalingReasonGQLType, Resolve: gqlutil.Field(func(d Details) any {
			if d.AutoscalingReason == nil {
				return nil
			}
			return *d.AutoscalingReason
		})},
		"branchFrom": gqlutil.StrField(func(d Details) any { return d.BranchFrom }),
		"branchTo":   gqlutil.StrField(func(d Details) any { return d.BranchTo }),
		// cron_job_run_ended (w4/m114) and job_run_ended (w38/m1052): the run's
		// crr- id (cron only), and the failed run's container exit status
		// beside reasonCode non_zero_exit / oom_killed; a failed build_ended's
		// exit status, its reason.failure.nonZeroExit (w6/396).
		"cronJobRunId": gqlutil.StrField(func(d Details) any { return d.CronJobRunID }),
		"exitCode":     gqlutil.IntField(func(d Details) any { return d.ExitCode }),
		// server_failed (w8/m158), cron_job_run_ended (w22/m848), and
		// job_run_ended (w38/m1052) with reasonCode oom_killed: the container's
		// memory limit when killed, as a Kubernetes quantity ("512Mi", "2Gi").
		"memoryLimit": gqlutil.StrField(func(d Details) any { return d.MemoryLimit }),
		// server_failed with reasonCode readiness_failed (w6/m634) or
		// health_check_restart (w5/m816): REST's and MCP's
		// failureReason.unhealthy, what the failing health check last got
		// back in Render's words, or the generic sentence when none was
		// recorded. A restart's exitCode is its failureReason.nonZeroExit.
		// With reasonCode disk_restore_failed it says the service is stopped
		// because the restore of its disk failed.
		"unhealthy": gqlutil.StrField(func(d Details) any { return d.unhealthy }),
		// server_failed (w10/m780) and job_run_ended (w38/m1052) with
		// reasonCode evicted: REST's and MCP's failureReason.evictionReason,
		// why the kubelet evicted the instance, in Render's words.
		"evictionReason": gqlutil.StrField(func(d Details) any { return d.EvictionReason }),
		// deploy_ended / build_ended / pre_deploy_ended (w8/m146, w33/m751): Render's buildDeployEndReason.
		"reason": &graphql.Field{Type: endReasonGQLType, Resolve: gqlutil.Field(func(d Details) any {
			if d.EndReason == nil {
				return nil
			}
			return *d.EndReason
		})},
		// postgres_cluster_leader_changed (w2/m171): the new primary, Render's leaderId.
		"leaderId": gqlutil.StrField(func(d Details) any { return d.LeaderID }),
		// postgres_unavailable (w37/m1014): true when an instance OOM kill
		// caused the outage, null otherwise.
		"oom": gqlutil.BoolField(func(d Details) any { return d.render.OOM }),
		// postgres_wal_archive_failed (w37/m1014): Render's coverageEnd
		// (RFC3339), when WAL archive coverage stopped advancing; null when
		// unobserved. It, targetTime and snapshotCreatedAt read REST's and
		// MCP's own whole-second string, so the three APIs agree (w6/308).
		"coverageEnd": gqlutil.OptionalStrField(func(d Details) any { return d.render.CoverageEnd }),
		// postgres_ha_status_changed (w37/m1114): true when the platform changed
		// HA rather than a person (null today: every HA change is a user write).
		"system": gqlutil.BoolField(func(d Details) any { return d.render.System }),
		// postgres_backup_{completed,failed} and
		// postgres_pitr_checkpoint_{completed,failed} (w37/m1114): Render's
		// whole-second runtime and closed failure reason (TIMED_OUT |
		// RETRIES_EXHAUSTED; backupFailureReason because reason owns
		// BuildDeployEndReason).
		"runtimeInSeconds":    gqlutil.IntField(func(d Details) any { return d.render.RuntimeInSeconds }),
		"backupFailureReason": gqlutil.OptionalStrField(func(d Details) any { return d.backupFailureReason }),
		// postgres_restore_succeeded (w37/m1114): Render's sourceDatabaseId
		// and RFC3339 targetTime (null when restoring to latest).
		"sourceDatabaseId": gqlutil.OptionalStrField(func(d Details) any { return d.SourceDatabaseID }),
		"targetTime":       gqlutil.OptionalStrField(func(d Details) any { return d.render.TargetTime }),
		// The datastore members REST and MCP send since w4/m379 (w4/655), in
		// Render's names and from the same view: the pool toggle's enabled, the
		// disk resize's sizes in GB, the HA status words, the replica counts,
		// the upgrade's major versions, and key_value_config_restart's reason
		// (restartReason: the end reason object owns "reason") and message.
		// enabled is also maintenance_mode_enabled's, message image_pull_failed's.
		"enabled":      gqlutil.BoolField(func(d Details) any { return d.render.Enabled }),
		"fromDiskSize": gqlutil.IntField(func(d Details) any { return d.render.FromDiskSize }),
		"toDiskSize":   gqlutil.IntField(func(d Details) any { return d.render.ToDiskSize }),
		"fromStatus":   gqlutil.StrField(func(d Details) any { return d.render.FromStatus }),
		"toStatus":     gqlutil.StrField(func(d Details) any { return d.render.ToStatus }),
		"fromReplicas": gqlutil.IntField(func(d Details) any { return d.render.FromReplicas }),
		"toReplicas":   gqlutil.IntField(func(d Details) any { return d.render.ToReplicas }),
		"fromVersion":  gqlutil.StrField(func(d Details) any { return d.render.FromVersion }),
		"toVersion":    gqlutil.StrField(func(d Details) any { return d.render.ToVersion }),
		"restartReason": gqlutil.StrField(func(d Details) any {
			reason, _ := d.render.Reason.(string)
			return reason
		}),
		"message": gqlutil.StrField(func(d Details) any { return d.render.Message }),
		// image_pull_failed's message by code (w4/m669): its cause is a deploy
		// reason sentence, which the dashboard words in its own language, as
		// failureReasonTemplate is for the deploy.
		"messageTemplate": gqlutil.DeployReasonField(func(d Details) string { return d.render.Message }),
		// service_disk_usage_high / _recovered (w2/m255): Render's disk details.
		"diskId":           gqlutil.StrField(func(d Details) any { return d.DiskID }),
		"diskName":         gqlutil.StrField(func(d Details) any { return d.DiskName }),
		"mountPath":        gqlutil.StrField(func(d Details) any { return d.MountPath }),
		"usagePercent":     gqlutil.FloatField(func(d Details) any { return d.UsagePercent }),
		"thresholdPercent": gqlutil.FloatField(func(d Details) any { return d.ThresholdPercent }),
		// disk_created / _updated (w3/m317): the size, and a resize's before.
		"sizeGB":     gqlutil.IntField(func(d Details) any { return d.DiskSizeGB }),
		"fromSizeGB": gqlutil.IntField(func(d Details) any { return d.DiskSizeFromGB }),
		// maintenance_mode_enabled / _uri_updated (w3/m317).
		"maintenanceEnabled": gqlutil.BoolField(func(d Details) any { return d.MaintenanceEnabled }),
		"fromURI":            gqlutil.StrField(func(d Details) any { return d.MaintenanceURIFrom }),
		"toURI":              gqlutil.StrField(func(d Details) any { return d.MaintenanceURITo }),
		// auto_deploy_enabled / _disabled (w3/m317): Render's trigger after an
		// enable or before a disable, and why a disable happened.
		"autoDeployTrigger":        gqlutil.StrField(func(d Details) any { return d.AutoDeployTrigger }),
		"autoDeployDisabledReason": gqlutil.StrField(func(d Details) any { return d.AutoDeployReason }),
		"trigger": &graphql.Field{Type: triggerGQLType, Resolve: gqlutil.Field(func(d Details) any {
			if d.Trigger == nil {
				return nil
			}
			return *d.Trigger
		})},
		// edge_cache_enabled / _disabled / _purged (w9/m345): Render's
		// {manual, user, system} trigger.
		"edgeCacheTrigger": &graphql.Field{Type: edgeCacheTriggerGQLType, Resolve: gqlutil.Field(func(d Details) any {
			if d.EdgeCacheTrigger == nil {
				return nil
			}
			return *d.EdgeCacheTrigger
		})},
		// plan_changed from/to plan name strings.
		"planFrom": gqlutil.StrField(func(d Details) any { return d.PlanFrom }),
		"planTo":   gqlutil.StrField(func(d Details) any { return d.PlanTo }),
		// instance_count_changed from/to instance counts.
		"instanceCountFrom": gqlutil.IntField(func(d Details) any { return d.InstanceCountFrom }),
		"instanceCountTo":   gqlutil.IntField(func(d Details) any { return d.InstanceCountTo }),
		// autoscaling_config_changed before/after min+max.
		"autoscalingMinFrom": gqlutil.IntField(func(d Details) any { return d.AutoscalingMinFrom }),
		"autoscalingMaxFrom": gqlutil.IntField(func(d Details) any { return d.AutoscalingMaxFrom }),
		"autoscalingMinTo":   gqlutil.IntField(func(d Details) any { return d.AutoscalingMinTo }),
		"autoscalingMaxTo":   gqlutil.IntField(func(d Details) any { return d.AutoscalingMaxTo }),
		// and each side's CPU and memory target percentages (w4/m335); null =
		// no such target.
		"autoscalingCPUFrom":    gqlutil.IntField(func(d Details) any { return d.AutoscalingCPUFrom }),
		"autoscalingCPUTo":      gqlutil.IntField(func(d Details) any { return d.AutoscalingCPUTo }),
		"autoscalingMemoryFrom": gqlutil.IntField(func(d Details) any { return d.AutoscalingMemoryFrom }),
		"autoscalingMemoryTo":   gqlutil.IntField(func(d Details) any { return d.AutoscalingMemoryTo }),
		// false when the from side's settings were kept by a disable, not
		// running (w4/597); null on a side with none and on older rows.
		"autoscalingEnabledFrom": gqlutil.BoolField(func(d Details) any { return d.AutoscalingEnabledFrom }),
		// service_moved before/after placement (w6/m134): public prj-/evm- ids,
		// null = no placement on that side.
		"projectFrom":     gqlutil.StrField(func(d Details) any { return d.ProjectFrom }),
		"projectTo":       gqlutil.StrField(func(d Details) any { return d.ProjectTo }),
		"environmentFrom": gqlutil.StrField(func(d Details) any { return d.EnvironmentFrom }),
		"environmentTo":   gqlutil.StrField(func(d Details) any { return d.EnvironmentTo }),
		// env_group_linked / _unlinked (w4/563): the group, by id and by its
		// name at the time.
		"envGroupId":   gqlutil.StrField(func(d Details) any { return d.EnvGroupID }),
		"envGroupName": gqlutil.StrField(func(d Details) any { return d.EnvGroupName }),
		// display_name_changed's label before and after, and a custom_domain_*
		// event's hostname (w4/m337); empty on rows recorded before them.
		"displayNameFrom": gqlutil.StrField(func(d Details) any { return d.DisplayNameFrom }),
		"displayNameTo":   gqlutil.StrField(func(d Details) any { return d.DisplayNameTo }),
		"domain":          gqlutil.StrField(func(d Details) any { return d.Domain }),
		// zero_downtime_redeploy_started (w4/m504): Render's string trigger
		// (node_replacement | node_consolidation); GraphQL's trigger field is
		// the DeployTrigger object.
		"redeployTrigger": gqlutil.StrField(func(d Details) any { return d.RedeployTrigger }),
		// artifact_source_changed / artifact_fetch_failed (w4/m510) and build,
		// build-source deploy, pipeline_minutes_exhausted and pre-deploy ids
		// (w4/710); message is served by the existing message field above via
		// d.render.Message. deployCommandExecutionId reads as REST's (dce- on
		// pre_deploy_started, "" on pre_deploy_ended, w37/057), while deployId
		// keeps the deploy on both, which the dashboard links to.
		"fromBuildSourceId":        gqlutil.StrField(func(d Details) any { return d.FromBuildSourceID }),
		"toBuildSourceId":          gqlutil.StrField(func(d Details) any { return d.ToBuildSourceID }),
		"buildId":                  gqlutil.StrField(func(d Details) any { return d.BuildID }),
		"deployCommandExecutionId": gqlutil.StrField(func(d Details) any { return d.DeployCommandExecutionID }),
	},
})

// formatTime formats a *time.Time to RFC3339Nano string, or empty if nil
// (w1/m47, w3-routine/211). Preserves sub-second precision to match deploys'
// startedAt/finishedAt formatting so duration calculations agree across views.
func formatTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

var eventGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ServiceEvent",
	Fields: graphql.Fields{
		"id":        gqlutil.StrField(func(e Event) any { return e.ID }),
		"type":      gqlutil.StrField(func(e Event) any { return e.Type }),
		"serviceId": gqlutil.StrField(func(e Event) any { return e.ServiceID }),
		"timestamp": gqlutil.StrField(func(e Event) any { return core.EventTimestamp(e.At) }),
		"cursor":    gqlutil.StrField(func(e Event) any { return e.Cursor }),
		"details": gqlutil.Typed(eventDetailsGQLType, func(e Event) any {
			d, render := e.Details, toRenderEvent(e).Details
			d.render = &render
			d.backupFailureReason = render.BackupFailureReason
			d.SourceDatabaseID = render.SourceDatabaseID
			if reason, ok := render.Reason.(*FailureReason); ok && reason.Unhealthy != "" {
				d.unhealthy = &reason.Unhealthy
			}
			return d
		}),
	},
})

// databaseEventsPageGQLType is Render's databaseEvents answer (w37/m969):
// {cursor, events, hasMore}. Each event is the ServiceEvent serviceEvent(id)
// answers for its id. cursor is a timestamp, as Render's: the next page passes
// it as before (after when ascending), and drops by id an event it repeats.
var databaseEventsPageGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseEventsPage",
	Fields: graphql.Fields{
		"cursor": gqlutil.OptionalStrField(func(p DatabasePage) any { return p.Cursor }),
		"events": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(eventGQLType))),
			func(p DatabasePage) any { return p.Events }),
		"hasMore": gqlutil.ReqBoolField(func(p DatabasePage) any { return p.HasMore }),
	},
})

// databaseEventsField is Render's databaseEvents(databaseId, after, before,
// limit, descending, include) (w37/m969). include names bex's event types
// (the type each event carries), descending defaults to true, and a limit is
// capped at bex's page size of 100 where Render's dashboard asks 500: a page
// past it says hasMore and its cursor.
func (s *Service) databaseEventsField() *graphql.Field {
	return &graphql.Field{
		Type:        graphql.NewNonNull(databaseEventsPageGQLType),
		Description: "A managed Postgres's events, newest first, as Render's databaseEvents. Without after, returns the last hour.",
		Args: graphql.FieldConfigArgument{
			"databaseId": gqlutil.ReqArg(graphql.String),
			"after":      gqlutil.Arg(graphql.String),
			"before":     gqlutil.Arg(graphql.String),
			"limit":      gqlutil.Arg(graphql.Int),
			"descending": gqlutil.Arg(graphql.Boolean),
			"include":    gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
		},
		Resolve: func(p graphql.ResolveParams) (any, error) {
			// Authorize the database before judging after/before: an
			// unauthorized caller reads forbidden, never the bound's 400.
			// The verb is explicit so the denial audits as
			// events.ListDatabase, as the s.ListDatabase call recorded.
			d, err := s.authorizeDatabaseForEvents(p.Context, "events.ListDatabase", p.Args["databaseId"].(string))
			if err != nil {
				return nil, err
			}
			// A present bound, "" included, must be RFC3339, as serviceEvents'
			// startTime/endTime are: an explicit "" is refused, never read as
			// the omitted bound's default window (w2/m1008, w2/m1010).
			after, err := core.ParseTimeArg("after", gqlutil.StrPtr(p.Args, "after"))
			if err != nil {
				return nil, err
			}
			before, err := core.ParseTimeArg("before", gqlutil.StrPtr(p.Args, "before"))
			if err != nil {
				return nil, err
			}
			descending, ok := p.Args["descending"].(bool)
			return s.listDatabaseFetched(p.Context, d, DatabaseFilter{
				Types: gqlutil.StringList(p.Args["include"]),
				After: after, Before: before, Limit: gqlutil.ClampedLimit(p.Args),
				Ascending: ok && !descending,
			})
		},
	}
}

// GraphQLQuery returns the list and global single-event fields for the
// composition root to merge into the root Query.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"serviceEvent": &graphql.Field{
			Type: eventGQLType,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
				// Same optional selector REST's GET /v1/events/{eventId} already
				// binds: an evt-… id is global, but the lookup is workspace-scoped,
				// so a webhook subscriber hydrating an event that belongs to a
				// non-default workspace must be able to name it rather than fall
				// back to their oldest membership and read EVENT_NOT_FOUND (w4/128).
				// Membership is still validated in Service.Get's Authorize.
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				ctx := core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId"))
				return s.Get(ctx, p.Args["id"].(string))
			},
		},
		"serviceEvents": &graphql.Field{
			Type:        graphql.NewList(eventGQLType),
			Description: "Service activity, newest first. Without startTime, returns the last hour; pass an explicit range for older history. include lists event types in place of type, and without startTime reads the service's whole history; a restart is not a deploy_started there.",
			Args: graphql.FieldConfigArgument{
				"serviceId": gqlutil.ReqArg(graphql.String),
				"type":      gqlutil.Arg(graphql.String),
				"startTime": gqlutil.Arg(graphql.String),
				"endTime":   gqlutil.Arg(graphql.String),
				"cursor":    gqlutil.Arg(graphql.String),
				"limit":     gqlutil.Arg(graphql.Int),
				// Render's dashboard names the types of a serviceEvents read
				// here (w1/m1201); it takes bex's type names, as
				// databaseEvents' include does.
				"include": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.listWith(p.Context, p.Args["serviceId"].(string), func() (Filter, error) {
					return filterFromArgs(p.Args)
				})
			},
		},
		"databaseEvents": s.databaseEventsField(),
	}
}

// filterFromArgs is the GraphQL twin of filterFromQuery: it pulls the same five
// params out of the resolver's argument map and hands them to the one shared
// translator, so the two surfaces cannot page or refuse differently. An
// explicit limit outside 0-100 and an explicit "" bound are refused as REST's
// gate refuses `?limit=-1` and `?startTime=`, a zero reads REST's first 1000,
// and an omitted one keeps the default.
func filterFromArgs(args map[string]any) (Filter, error) {
	limit, _, err := gqlutil.PageLimitRange(args, core.ZeroFirstThousand)
	if err != nil {
		return Filter{}, err
	}
	arg, types := "include", gqlutil.StringList(args["include"])
	include := len(types) > 0
	if t := gqlutil.StrPtr(args, "type"); t != nil {
		if include {
			return Filter{}, fmt.Errorf("%w: pass type or include, not both", core.ErrBadRequest)
		}
		arg, types = typeArg, []string{*t}
	}
	f, err := FilterOf(arg, types, gqlutil.StrPtr(args, "startTime"), gqlutil.StrPtr(args, "endTime"), gqlutil.Str(args, "cursor"), limit)
	f.Include = include
	return f, err
}
