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
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// PlanMemoryLimit is the memory limit ("512Mi") of an instance on the compute
// plan tier, "" being Free: the limit an out-of-memory event names. "" for a
// plan the catalog does not know.
func PlanMemoryLimit(tier string) string {
	_, memory, _, ok := tiers.Compute.Resources(cmp.Or(tier, "free"))
	if !ok {
		return ""
	}
	return memory
}

// ServiceEventFactType is the closed vocabulary persisted outside deploy and
// audit rows. Keep this in the store package: the control-plane reconciler and
// signed Git webhook produce facts without importing the presentation feature.
type ServiceEventFactType string

const (
	EventFactImagePullFailed ServiceEventFactType = "image_pull_failed"
	// EventFactArtifactFetchFailed is Render's artifact_fetch_failed (w4/m510):
	// a deploy of a build-source build whose image could not be pulled.
	EventFactArtifactFetchFailed ServiceEventFactType = "artifact_fetch_failed"
	EventFactServiceSuspended    ServiceEventFactType = "service_suspended"
	EventFactServiceResumed      ServiceEventFactType = "service_resumed"
	// Free-tier idle auto-sleep (w6/m47). Deliberately NOT the suspended/resumed
	// pair: those stay exclusively user-driven, so a webhook or push subscriber
	// watching for an unexpected suspension is not woken by every routine sleep
	// cycle of a free service.
	EventFactServiceHibernated ServiceEventFactType = "service_hibernated"
	EventFactServiceWoken      ServiceEventFactType = "service_woken"
	EventFactServerFailed      ServiceEventFactType = "server_failed"
	// EventFactServerHardwareFailure replaces server_failed when the instance
	// was lost with its node (Ready reason NodeLost, w5/m142) — Render's
	// server_hardware_failure. server_available closes it the same way.
	EventFactServerHardwareFailure ServiceEventFactType = "server_hardware_failure"
	EventFactServerAvailable       ServiceEventFactType = "server_available"
	EventFactBranchChanged         ServiceEventFactType = "branch_changed"
	EventFactBranchDeleted         ServiceEventFactType = "branch_deleted"
	EventFactCommitIgnored         ServiceEventFactType = "commit_ignored"
	EventFactAutoscalingStarted    ServiceEventFactType = "autoscaling_started"
	EventFactAutoscalingEnded      ServiceEventFactType = "autoscaling_ended"
	// Deploy-lifecycle facts (w7/m66): the build, pre-deploy, and one-off-job
	// beats Render shows as distinct timeline entries. The *_ended kinds carry a
	// closed Status (succeeded|failed|canceled); the operator observes them
	// through the same control-plane reconciler path image_pull_failed rides.
	EventFactBuildStarted             ServiceEventFactType = "build_started"
	EventFactBuildEnded               ServiceEventFactType = "build_ended"
	EventFactPreDeployStarted         ServiceEventFactType = "pre_deploy_started"
	EventFactPreDeployEnded           ServiceEventFactType = "pre_deploy_ended"
	EventFactInitialDeployHookStarted ServiceEventFactType = "initial_deploy_hook_started"
	EventFactInitialDeployHookEnded   ServiceEventFactType = "initial_deploy_hook_ended"
	EventFactJobRunEnded              ServiceEventFactType = "job_run_ended"
	EventFactCronRunStarted           ServiceEventFactType = "cron_job_run_started"
	EventFactCronRunEnded             ServiceEventFactType = "cron_job_run_ended"
	// EventFactPipelineMinutesExhausted is a deploy whose build the operator
	// refused because the workspace has used its plan's pipeline minutes and
	// cannot buy more (w9/m345): Render's pipeline_minutes_exhausted, one per
	// refused deploy, recorded by the reconciler from the same Build condition
	// that closes the deploy build_failed.
	EventFactPipelineMinutesExhausted ServiceEventFactType = "pipeline_minutes_exhausted"
	// Platform-initiated zero-downtime handovers triggered by drain-guard before
	// a node roll or Cluster Autoscaler scale-down (w4/m504).
	EventFactZeroDowntimeRedeployStarted ServiceEventFactType = "zero_downtime_redeploy_started"
	EventFactZeroDowntimeRedeployEnded   ServiceEventFactType = "zero_downtime_redeploy_ended"
	// A platform hold added to or lifted from a service's suspension
	// (w5/m776): Render's suspender_added / suspender_removed with the
	// suspender kind (billing, stuck_crashlooping) as its ReasonCode, read
	// out as the event's actor. The owner's hold is the audit arm's
	// apps.Suspend / apps.Resume, which names the caller, except the hold a
	// resume deploy that did not go live leaves in place (ResumeKeptHoldFact,
	// reason user, w5/203).
	EventFactSuspenderAdded   ServiceEventFactType = "suspender_added"
	EventFactSuspenderRemoved ServiceEventFactType = "suspender_removed"
)

var serviceEventFactTypes = map[ServiceEventFactType]bool{
	EventFactImagePullFailed:             true,
	EventFactArtifactFetchFailed:         true,
	EventFactServiceSuspended:            true,
	EventFactServiceResumed:              true,
	EventFactServiceHibernated:           true,
	EventFactServiceWoken:                true,
	EventFactServerFailed:                true,
	EventFactServerHardwareFailure:       true,
	EventFactServerAvailable:             true,
	EventFactBranchChanged:               true,
	EventFactBranchDeleted:               true,
	EventFactCommitIgnored:               true,
	EventFactAutoscalingStarted:          true,
	EventFactAutoscalingEnded:            true,
	EventFactBuildStarted:                true,
	EventFactBuildEnded:                  true,
	EventFactPreDeployStarted:            true,
	EventFactPreDeployEnded:              true,
	EventFactInitialDeployHookStarted:    true,
	EventFactInitialDeployHookEnded:      true,
	EventFactJobRunEnded:                 true,
	EventFactCronRunStarted:              true,
	EventFactCronRunEnded:                true,
	EventFactServiceDiskUsageHigh:        true,
	EventFactServiceDiskUsageRecovered:   true,
	EventFactPipelineMinutesExhausted:    true,
	EventFactZeroDowntimeRedeployStarted: true,
	EventFactZeroDowntimeRedeployEnded:   true,
	EventFactSuspenderAdded:              true,
	EventFactSuspenderRemoved:            true,
}

// Closed lifecycle-step outcomes for a *_ended fact's Status column — the same
// structural discipline as reason_code: a step outcome is never an arbitrary
// string. Mirror service_event_facts' status CHECK (migration 0057).
const (
	EventStatusSucceeded = "succeeded"
	EventStatusFailed    = "failed"
	EventStatusCanceled  = "canceled"
)

var serviceEventStatuses = map[string]bool{
	"":                   true,
	EventStatusSucceeded: true,
	EventStatusFailed:    true,
	EventStatusCanceled:  true,
}

const (
	EventReasonImagePullBackoff = "image_pull_backoff"
	EventReasonReadinessFailed  = "readiness_failed"
	EventReasonRootDirectory    = "root_directory"
	EventReasonBuildFilter      = "build_filter"
	EventReasonSkipPhrase       = "skip_phrase"
	// EventReasonSuperseded is a deploy canceled because a newer release
	// replaced it (w4/089) — distinct from a user-initiated cancel, which
	// carries no reason code.
	EventReasonSuperseded = "superseded"
	// Why a cron run failed (w4/m114), one per field of the reason object on
	// Render's "Cron Job Run Ended" event.
	EventReasonNonZeroExit = "non_zero_exit"
	EventReasonOOMKilled   = "oom_killed"
	EventReasonEvicted     = "evicted"
	EventReasonTimedOut    = "timed_out"
	// Why a Postgres backup or checkpoint failed (w37/m1114), mapped to Render's
	// RETRIES_EXHAUSTED alongside EventReasonTimedOut → TIMED_OUT.
	EventReasonRetriesExhausted = "retries_exhausted"
	// A service's process that ended on its own with status 0: the earlyExit
	// reason of Render's "Server Failed" event (w8/m158). A crash and a memory
	// kill of a service use non_zero_exit and oom_killed.
	EventReasonEarlyExit = "early_exit"
	// EventReasonHealthCheckRestart is a running service's instance that had
	// been serving and that the platform restarted because its health check
	// kept failing (w5/m816): Render's "If an instance fails consecutive
	// health checks for 60 seconds, Render automatically restarts the
	// instance". Its server_failed reads Render's reason.unhealthy with what
	// the check got back, and reason.nonZeroExit with the process's answer to
	// the restart when that was not 0 (ExitCode).
	EventReasonHealthCheckRestart = "health_check_restart"
	// EventReasonDiskRestoreFailed is a service that a failed restore of its
	// disk from a snapshot left stopped, until the owner restores again. The
	// feeds carry it as Render's reason.unhealthy, whose sentence says so.
	EventReasonDiskRestoreFailed = "disk_restore_failed"
	// Why drain-guard handed an App off a node (w4/m504), mapped to Render's
	// zero_downtime_redeploy_started details.trigger.
	EventReasonNodeReplacement   = appv1alpha1.PlatformRedeployTriggerNodeReplacement
	EventReasonNodeConsolidation = appv1alpha1.PlatformRedeployTriggerNodeConsolidation
)

var serviceEventReasonCodes = map[string]bool{
	"":                            true,
	EventReasonImagePullBackoff:   true,
	EventReasonReadinessFailed:    true,
	EventReasonRootDirectory:      true,
	EventReasonBuildFilter:        true,
	EventReasonSkipPhrase:         true,
	EventReasonSuperseded:         true,
	EventReasonNonZeroExit:        true,
	EventReasonOOMKilled:          true,
	EventReasonEvicted:            true,
	EventReasonTimedOut:           true,
	EventReasonEarlyExit:          true,
	EventReasonHealthCheckRestart: true,
	EventReasonDiskRestoreFailed:  true,
	EventReasonNodeReplacement:    true,
	EventReasonNodeConsolidation:  true,
	core.SuspenderBilling:         true,
	core.SuspenderCrashLoop:       true,
	core.SuspenderUser:            true,
}

// observedOutageReasons are the reasons an observed outage may name
// (observedServiceStateFor): "" when its cause was not recorded.
var observedOutageReasons = map[string]bool{
	"":                           true,
	EventReasonReadinessFailed:   true,
	EventReasonDiskRestoreFailed: true,
	EventReasonNonZeroExit:       true,
	EventReasonOOMKilled:         true,
	EventReasonEarlyExit:         true,
	EventReasonImagePullBackoff:  true,
}

// PlatformSuspenderFacts are the suspender_added / suspender_removed facts for
// a platform action that moved appID's suspenders from before to after
// (core.AppSuspenders), one per platform suspender that changed, dated at.
// The owner's suspender is left out: the caller's own Suspend or Resume
// records it on the audit arm.
func PlatformSuspenderFacts(appID string, before, after []string, at time.Time) []ServiceEventFact {
	at = at.UTC()
	var facts []ServiceEventFact
	diff := func(from, to []string, typ ServiceEventFactType) {
		for _, suspender := range to {
			if suspender == core.SuspenderUser || slices.Contains(from, suspender) {
				continue
			}
			facts = append(facts, ServiceEventFact{
				SourceKey:  fmt.Sprintf("suspender:%s:%s:%s:%d", appID, typ, suspender, at.UnixNano()),
				AppID:      appID,
				Type:       typ,
				At:         at,
				ReasonCode: suspender,
			})
		}
	}
	diff(before, after, EventFactSuspenderAdded)
	diff(after, before, EventFactSuspenderRemoved)
	return facts
}

// ResumeLoggedSuspender is the platform hold a Resume of a logs as lifted on
// its own audit row (core.AuditEvent.SuspenderActor), read before the Resume
// lifts anything: a crash loop's, when the owner holds no suspension
// (w37/028). That row is then the hold's one suspender_removed, with the user
// who resumed it as resumedByUser and no suspender_removed of the user's
// beside it, as the user ruled on 2026-12-25 from Render's dashboard code. ""
// when the owner holds the suspension: the Resume logs the owner's hold, and
// the platform's holds it lifts are the platform's facts (w37/m977).
func ResumeLoggedSuspender(a *appv1alpha1.App) string {
	if a.UserSuspended() || a.Annotations[core.AnnotCrashLoopSuspended] == "" {
		return ""
	}
	return core.SuspenderCrashLoop
}

// ResumePlatformSuspenders is a's suspenders (core.AppSuspenders), read
// before a Resume lifts them, as the platform's facts for that lift take
// them: without the hold the Resume's audit row logs (ResumeLoggedSuspender),
// so the feed logs that lift once.
func ResumePlatformSuspenders(a *appv1alpha1.App) []string {
	logged := ResumeLoggedSuspender(a)
	return slices.DeleteFunc(core.AppSuspenders(a), func(s string) bool { return s == logged })
}

// ResumeKeptHoldFact is the suspender_added fact for a Resume whose deploy
// closed without going live, or that a hold ended (w37/m977), which leaves
// the hold suspender it logged lifted in place (w5/m773): the user's, or a
// crash loop's the Resume logged for a user who held none (w37/028). The
// Resume's audit row logged suspender_removed when that deploy opened, so the
// feed logs the hold back, with suspender as its actor, and its last
// suspender event agrees with the service's suspenders (w5/203). generation
// is the resume's release, so a settle retried logs it once.
func ResumeKeptHoldFact(appID, generation, suspender string, at time.Time) ServiceEventFact {
	return ServiceEventFact{
		SourceKey:  fmt.Sprintf("suspender:%s:%s:%s:resume-%s", appID, EventFactSuspenderAdded, suspender, generation),
		AppID:      appID,
		Type:       EventFactSuspenderAdded,
		At:         at.UTC(),
		ReasonCode: suspender,
	}
}

// RecordResumeKeptHold logs back the hold a Resume logged lifted
// (ResumeKeptHoldFact) when it ended without lifting it: the owner's, or,
// when the owner holds none, the crash loop's (ResumeLoggedSuspender). mark is
// the Resume's release (appv1alpha1.AnnotationResumeReleaseGeneration), read
// before its deploy settled or a hold ended it (w37/m977), "" when no Resume
// rolled, and a is the App as that left it. A failure is logged, not returned.
func RecordResumeKeptHold(ctx context.Context, w EventFactWriter, appID, mark string, a *appv1alpha1.App, at time.Time) {
	suspender := core.SuspenderUser
	if !a.UserSuspended() {
		suspender = ResumeLoggedSuspender(a)
	}
	if mark == "" || suspender == "" {
		return
	}
	if _, err := w.InsertServiceEventFact(ctx, ResumeKeptHoldFact(appID, mark, suspender, at)); err != nil {
		log.Printf("store: %s: log the suspender a resume keeps: %v", appID, err)
	}
}

// RecordPlatformSuspenders writes PlatformSuspenderFacts through w. A failure
// is logged, not returned: the platform action it records already stands.
func RecordPlatformSuspenders(ctx context.Context, w EventFactWriter, appID string, before, after []string, at time.Time) {
	for _, fact := range PlatformSuspenderFacts(appID, before, after, at) {
		if _, err := w.InsertServiceEventFact(ctx, fact); err != nil {
			log.Printf("store: %s: record %s %s: %v", appID, fact.Type, fact.ReasonCode, err)
		}
	}
}

// ServiceEventFact is a closed, non-secret event record. SourceKey is a stable
// producer identity used for idempotency; it is never exposed directly.
type ServiceEventFact struct {
	SourceKey  string
	AppID      string
	Type       ServiceEventFactType
	At         time.Time
	DeployID   string
	Image      string
	ReasonCode string
	InstanceID string
	FromCount  *int32
	ToCount    *int32
	BranchFrom string
	BranchTo   string
	CommitID   string
	CommitURL  string
	// Status is the terminal outcome of a lifecycle-step fact (build_ended,
	// pre_deploy_ended, initial_deploy_hook_ended, job_run_ended): one of
	// EventStatus* or "" for the started/observed kinds that have no outcome.
	// Closed set (w7/m66, w33/m750).
	Status string
	// ExitCode is a cron_job_run_ended (w4/m114) or job_run_ended (w38/m1052)
	// detail: a failed run's container exit status (with ReasonCode
	// non_zero_exit or oom_killed), a failed build_ended's exit status
	// (w6/396, status.buildRun.exitCode), and that of a server_failed whose
	// process exited with one (w8/m158). RunID is the run's public crr- id on both
	// cron_job_run_started (w4/259) and cron_job_run_ended. MemoryLimit is the
	// killed container's memory limit (e.g. "512Mi") on an OOM-killed
	// cron_job_run_ended (w22/m848), job_run_ended (w38/m1052), or
	// server_failed (w5/m930).
	ExitCode    *int32
	RunID       string
	MemoryLimit string
	// DiskUsage is a service_disk_usage_high/_recovered fact's details
	// (w2/m255); written only through RecordDiskUsageCrossing.
	DiskUsage *DiskUsageDetails
	// BuildID and Message belong to artifact_fetch_failed (w4/m510): the build
	// source build (bld-...) that could not be fetched and the pull failure
	// message Render requires. A readiness_failed server_failed's Message is
	// what its failing health check last got back (w6/m634), an evicted
	// server_failed or job_run_ended's Message is Render's evictionReason
	// (w10/m780, w38/m1052), and an oom_killed build_ended's the memory limit
	// its build ran out of (w33/m590).
	BuildID string
	Message string
	// CurrentCPU, TargetCPU, CurrentMemory, and TargetMemory belong to
	// autoscaling_started and autoscaling_ended (w33/m752, w37/034): rounded
	// utilization percentages and configured targets captured when a
	// utilization-driven transition began. Persisted only on
	// EventFactAutoscalingStarted and EventFactAutoscalingEnded; left NULL on
	// all other fact types. REST/MCP emit the four integers on
	// autoscaling_started only; GraphQL derives Render's autoscalingReason on
	// both.
	CurrentCPU    *int32
	TargetCPU     *int32
	CurrentMemory *int32
	TargetMemory  *int32
	// ContainerStartedAt and ContainerStartTracked belong to cron_job_run_ended
	// (w35/m934): when the run's app container actually started executing
	// (NULL if it never started or on pre-migration rows) and whether container
	// start tracking was active for the run (so NULL with tracked=true never
	// falls back to the Job's start time). Persisted only on
	// EventFactCronRunEnded; left NULL/FALSE on all other fact types.
	ContainerStartedAt    *time.Time
	ContainerStartTracked bool
}

// DefaultArtifactFetchFailedMessage is the fallback pull-failure message for
// artifact_fetch_failed when the operator condition carried no message text.
const DefaultArtifactFetchFailedMessage = "The build image could not be pulled"

// EventFactWriter is the narrow producer seam used by apps and webhook code.
type EventFactWriter interface {
	InsertServiceEventFact(ctx context.Context, fact ServiceEventFact) (bool, error)
}

func validateServiceEventFact(f ServiceEventFact) error {
	if f.SourceKey == "" || f.AppID == "" || !serviceEventFactTypes[f.Type] {
		return fmt.Errorf("invalid service event fact identity/type")
	}
	if !serviceEventReasonCodes[f.ReasonCode] {
		return fmt.Errorf("invalid service event reason code %q", f.ReasonCode)
	}
	if !serviceEventStatuses[f.Status] {
		return fmt.Errorf("invalid service event status %q", f.Status)
	}
	terminal := f.Type == EventFactBuildEnded || f.Type == EventFactPreDeployEnded ||
		f.Type == EventFactInitialDeployHookEnded ||
		f.Type == EventFactJobRunEnded || f.Type == EventFactCronRunEnded
	if terminal && f.Status == "" {
		return fmt.Errorf("terminal service event fact %q requires status", f.Type)
	}
	if !terminal && f.Status != "" {
		return fmt.Errorf("nonterminal service event fact %q cannot carry status", f.Type)
	}
	return validateDiskUsageDetails(f)
}

// InsertServiceEventFact appends a fact exactly once. A producer retry with the
// same SourceKey is a successful no-op.
func (s *PGStore) InsertServiceEventFact(ctx context.Context, fact ServiceEventFact) (bool, error) {
	if err := validateServiceEventFact(fact); err != nil {
		return false, err
	}
	if fact.DiskUsage != nil {
		return false, fmt.Errorf("disk usage facts are recorded with RecordDiskUsageCrossing: %w", ErrInvalid)
	}
	if fact.At.IsZero() {
		fact.At = time.Now().UTC()
	}
	tag, err := s.Pool.Exec(ctx, insertServiceEventFactSQL, fact.insertArgs()...)
	if err != nil {
		return false, classify("service event fact", err)
	}
	return tag.RowsAffected() > 0, nil
}

// InsertServiceEventFacts appends a producer's bounded observation set in one
// database round trip. Each fact keeps InsertServiceEventFact's independent
// source-key idempotency; validation completes before anything is queued.
func (s *PGStore) InsertServiceEventFacts(ctx context.Context, facts []ServiceEventFact) error {
	batch := &pgx.Batch{}
	exits := make([]bool, len(facts))
	for i := range facts {
		if err := validateServiceEventFact(facts[i]); err != nil {
			return err
		}
		if facts[i].DiskUsage != nil {
			return fmt.Errorf("disk usage facts are recorded with RecordDiskUsageCrossing: %w", ErrInvalid)
		}
		if facts[i].At.IsZero() {
			facts[i].At = time.Now().UTC()
		}
		fact := facts[i]
		if fact.isInstanceExit() {
			// An exit read after its outage was already recorded is that
			// outage's cause, and the outage has its event (w8/m158 t009).
			// A health-check restart comes long after the outage it belongs
			// to began, and adds nothing while that outage lasts (w5/m816).
			from, to := fact.At.Add(-instanceExitOutageLag), fact.At.Add(instanceExitOutageFallbackLead)
			if fact.ReasonCode == EventReasonHealthCheckRestart {
				from, to = fact.At.Add(-healthCheckRestartOutageLead), fact.At.Add(instanceExitOutageLag)
			}
			args := append(fact.insertArgs(), from, to)
			batch.Queue(insertInstanceExitFactSQL, args...)
			exits[i] = true
			continue
		}
		batch.Queue(insertServiceEventFactSQL, fact.insertArgs()...)
	}
	if batch.Len() == 0 {
		return nil
	}
	results := s.Pool.SendBatch(ctx, batch)
	var recorded []ServiceEventFact
	for i := range facts {
		tag, err := results.Exec()
		if err != nil {
			_ = results.Close()
			return classify("service event fact", err)
		}
		if exits[i] && tag.RowsAffected() > 0 {
			recorded = append(recorded, facts[i])
		}
	}
	if err := results.Close(); err != nil {
		return classify("service event fact", err)
	}
	for _, exit := range recorded {
		if err := s.pairInstanceExit(ctx, exit); err != nil {
			return classify("service event fact", err)
		}
	}
	return nil
}

// pairInstanceExit gives a recorded exit-caused server_failed its
// server_available when the sampler never saw the outage (w8/m158 t010): a
// crash that restarted between two passes left the checkpoint healthy, so no
// recovery edge ever came and the event stayed open. When the checkpoint's last
// healthy Ready transition is after the exit, the recovery was already seen,
// and the server_available is recorded at that transition. Otherwise the
// checkpoint takes the outage from the exit on, and the next healthy pass
// records the server_available as any outage's. A checkpoint already down has
// its outage, and its recovery pairs with this exit; a sleeping one pairs a
// waking instance's failure through its wake (w4/m230). A service the sampler
// has not yet seen healthy (availability "", or no checkpoint row at all: a new
// service crashing in its first pass interval) is not down either, so it takes
// the outage too, and its first healthy pass is the recovery (w4/608).
func (s *PGStore) pairInstanceExit(ctx context.Context, exit ServiceEventFact) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var phase, availability string
		var healthyAt *time.Time
		err := tx.QueryRow(ctx,
			`SELECT service_phase, availability, healthy_transition_at FROM service_event_checkpoints WHERE app_id = $1 FOR UPDATE`,
			exit.AppID).Scan(&phase, &availability, &healthyAt)
		if errors.Is(err, pgx.ErrNoRows) {
			// The outage is this service's first checkpoint. What was logged
			// before it is history it reports nothing for, as for a first
			// observation's baseline.
			tag, err := tx.Exec(ctx,
				`INSERT INTO service_event_checkpoints (app_id, service_phase, availability, suspended, updated_at)
				 VALUES ($1, '', 'unhealthy', false, $2) ON CONFLICT (app_id) DO NOTHING`,
				exit.AppID, exit.At)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			_, err = tx.Exec(ctx, `DELETE FROM service_suspension_changes WHERE app_id = $1`, exit.AppID)
			return err
		}
		if err != nil {
			return err
		}
		if availability == "unhealthy" || phase == string(appv1alpha1.PhaseHibernated) {
			return nil
		}
		if availability == "healthy" && healthyAt != nil && healthyAt.After(exit.At) {
			recovered := ServiceEventFact{
				SourceKey: exit.SourceKey + ":recovered",
				AppID:     exit.AppID,
				Type:      EventFactServerAvailable,
				At:        healthyAt.UTC(),
			}
			_, err := tx.Exec(ctx, insertServiceEventFactSQL, recovered.insertArgs()...)
			return err
		}
		_, err = tx.Exec(ctx,
			`UPDATE service_event_checkpoints SET availability = 'unhealthy', updated_at = $2 WHERE app_id = $1`,
			exit.AppID, exit.At)
		return err
	})
}

// insertArgs is the fact's insertServiceEventFactSQL arguments, in column order.
func (f ServiceEventFact) insertArgs() []any {
	var currentCPU, targetCPU, currentMemory, targetMemory *int32
	if f.Type == EventFactAutoscalingStarted || f.Type == EventFactAutoscalingEnded {
		currentCPU, targetCPU = f.CurrentCPU, f.TargetCPU
		currentMemory, targetMemory = f.CurrentMemory, f.TargetMemory
	}
	var containerStartedAt *time.Time
	var containerStartTracked bool
	if f.Type == EventFactCronRunEnded {
		if f.ContainerStartedAt != nil && !f.ContainerStartedAt.IsZero() {
			t := f.ContainerStartedAt.UTC()
			containerStartedAt = &t
			containerStartTracked = true
		} else {
			containerStartTracked = f.ContainerStartTracked
		}
	}
	return []any{
		f.SourceKey, f.AppID, f.Type, f.At, f.DeployID, f.Image,
		f.ReasonCode, f.InstanceID, f.FromCount, f.ToCount,
		f.BranchFrom, f.BranchTo, f.CommitID, f.CommitURL, f.Status,
		f.ExitCode, f.RunID, f.BuildID, storable(f.Message), f.MemoryLimit,
		currentCPU, targetCPU, currentMemory, targetMemory,
		containerStartedAt, containerStartTracked,
	}
}

const insertServiceEventFactSQL = `
INSERT INTO service_event_facts (
    source_key, app_id, fact_type, at, deploy_id, image, reason_code,
    instance_id, from_count, to_count, branch_from, branch_to, commit_id, commit_url, status,
    exit_code, run_id, build_id, message, memory_limit,
    current_cpu, target_cpu, current_memory, target_memory,
    container_started_at, container_start_tracked
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26)
ON CONFLICT (source_key) DO NOTHING`

// BuiltDeployIDs is the set of an App's deploys that actually ran a build —
// the deploys the Events tab shows a Build started entry for. The deploy-log
// narrator reads it so it cannot tell a build story for a deploy the Events
// feed has no build record of (w4/m110 t004): a rollback and a rollout that
// reuses the active artifact both open a deploy row with real timestamps, and
// timestamps alone cannot distinguish them from a build.
//
// Scoped to one App and capped like every other feed read. An App with no
// build facts yields an empty (non-nil) set, never an error.
func (s *PGStore) BuiltDeployIDs(ctx context.Context, appID string, limit int) (map[string]bool, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, builtDeployIDsSQL, appID, limit)
	if err != nil {
		return nil, classify("built deploy ids", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, classify("built deploy ids", err)
		}
		out[id] = true
	}
	return out, classify("built deploy ids", rows.Err())
}

// buildStartedKeySuffix ends the source key of a deploy's build_started fact,
// after `deploy:` and the deploy's id.
const buildStartedKeySuffix = ":build_started"

const builtDeployIDsSQL = `
SELECT deploy_id
FROM service_event_facts
WHERE app_id = $1 AND fact_type = 'build_started' AND deploy_id <> ''
ORDER BY at DESC
LIMIT $2`

// ObservedServiceState is the small level-triggered snapshot the control-plane
// reconciler derives from typed App status. Availability is empty outside a
// running service, healthy, or unhealthy.
type ObservedServiceState struct {
	AppID        string
	At           time.Time
	ServicePhase string
	// Suspended is the App's spec.suspended at observation time — the ONLY
	// signal that separates a user-driven suspension from free-tier idle
	// auto-hibernation, since both observe the same Hibernated phase (w6/m47).
	Suspended bool
	// SpecReadAt is when the pass that made this observation read the desired
	// rows its Suspended comes from (the pass start). Zero means unknown. When
	// a logged action or the checkpoint changed after it, this observation's flag
	// gives way to theirs (replaySuspensionChanges, deferStaleSuspension).
	SpecReadAt time.Time
	// StatusReadAt is when the pass that made this observation read the App's
	// status, which every field below it comes from. Zero means unknown. An
	// observation whose status is older than what the checkpoint holds records
	// nothing (staleStatus), and a stop it shows is dated at it (statusSeenAt).
	StatusReadAt time.Time
	// Asleep marks a Hibernated service the operator parked for idleness (its
	// current Ready reason is AutoHibernated), not for a suspension: it stays
	// down until a request wakes it. A Resume that leaves it asleep is
	// recorded when the flag falls, not at a later request's wake (w4/562).
	Asleep       bool
	Availability string
	// AvailabilityObserved distinguishes "do not advance this dimension" from
	// the observed empty state used while a service is hibernated.
	AvailabilityObserved bool
	ReasonCode           string
	// ConcreteFailure marks an unhealthy conclusion backed by a concrete
	// container failure (concreteContainerFailure: CrashLoopBackOff,
	// ImagePullBackOff, CreateContainerConfigError, CreateContainerError)
	// rather than an instance
	// that is still starting. Only a concrete failure is an availability
	// conclusion while a service comes up from Hibernated (heldAvailability).
	ConcreteFailure bool
	// ReadyUnconfirmed marks a healthy conclusion that may describe the
	// instance a Suspend just stopped: Ready was written for an earlier
	// generation of the App, or only Serving says so, whose pod listing can
	// still hold an instance about to go. It ends a resumed start only when its
	// transition is newer than the Resume (resumedStart).
	ReadyUnconfirmed bool
	// NodeLost marks an unhealthy conclusion whose Ready reason is NodeLost
	// or NodeUnreachable: the instance went down with its node, so the edge
	// is server_hardware_failure rather than server_failed.
	NodeLost bool
	// NodeUnreachable marks a NodeLost conclusion whose node only stopped
	// reporting, with the pod still bound to it and untouched (Ready reason
	// NodeUnreachable). The reconciler holds it for nodeUnreachableHold from
	// its Ready transition (holdUnreachableNode, w9/m1192).
	NodeUnreachable bool
	InstanceID      string
	// ReadyTransitionAt is the Ready condition's LastTransitionTime backing
	// this availability conclusion (w6/m41) — the operator-side timestamp the
	// reconciler's stale-conclusion guard orders an unhealthy edge against the
	// last recorded healthy checkpoint, and the value recorded as that
	// checkpoint's healthy_transition_at when the conclusion is healthy. Zero
	// when availability was not derived from a Ready condition (e.g.
	// hibernation) or the condition carried no timestamp; the guard treats
	// zero as "cannot order" and fails open toward recording. A crash under an
	// open deploy carries the Serving condition's stop instead when it is later
	// than Ready's (the rollout start), and both the edge and the stale guard
	// use it (w5/083).
	ReadyTransitionAt time.Time
	// HealthCheckResult is what the failing health check of a readiness_failed
	// conclusion last got back, in Render's words (the App's
	// status.healthCheckFailure, w6/m634, or the restart of a crash loop in
	// status.instanceExits); empty when the operator recorded none. The
	// server_failed it concludes keeps it as its Message.
	HealthCheckResult string
	// ExitCode and MemoryLimit are the exit a crash loop's conclusion names
	// (withOutageCause, w3-routine/289): the status of a non_zero_exit, and the
	// limit an oom_killed ran out of. The server_failed it concludes keeps both.
	ExitCode    *int32
	MemoryLimit string
	// AvailabilitySuppressed marks a pass whose availability conclusion a
	// reconciler guard blanked: the debounce's first unhealthy pass, or a
	// stale re-read (suppressAvailability). Its phase still records, but it
	// leaves the checkpoint's updated_at alone — the conclusion it carried
	// began before this pass, so this pass is no floor for the next edge. It
	// cannot be inferred from AvailabilityObserved: a pass that concluded
	// nothing (a rollout in progress) is unobserved too, and its phase change
	// must move the floor.
	AvailabilitySuppressed bool
}

// serviceCheckpointSQL reads one service's checkpoint, and whether logged
// Suspends or Resumes await replay: the steady state has none, and then the
// pass costs no extra query.
const serviceCheckpointSQL = `SELECT service_phase, availability, suspended, updated_at,
	status_read_at, starting_since,
	EXISTS (SELECT 1 FROM service_suspension_changes c WHERE c.app_id = $1)
FROM service_event_checkpoints WHERE app_id = $1`

// selectServiceCheckpointSQL is serviceCheckpointSQL with the checkpoint's row
// locked. The flag is read under the statement's snapshot, taken before any
// wait for the lock, so it can name rows another pass has replayed since: the
// read that follows may find none.
const selectServiceCheckpointSQL = serviceCheckpointSQL + ` FOR UPDATE`

// readServiceCheckpoint reads appID's checkpoint with query, one of the two
// above.
func readServiceCheckpoint(ctx context.Context, q rowQuerier, query, appID string) (cp serviceCheckpoint, logged bool, err error) {
	var statusReadAt, startingSince *time.Time
	err = q.QueryRow(ctx, query, appID).Scan(&cp.Phase, &cp.Availability, &cp.Suspended, &cp.ChangedAt, &statusReadAt, &startingSince, &logged)
	if statusReadAt != nil {
		cp.StatusReadAt = *statusReadAt
	}
	if startingSince != nil {
		cp.StartingSince = *startingSince
	}
	return cp, logged, err
}

// healthyTransitionAt is what an observation records as the checkpoint's
// healthy_transition_at — the reference rejectStaleUnhealthy orders future
// unhealthy edges against. It is set only by an observed healthy conclusion;
// nullTime maps a missing condition timestamp to SQL NULL, and anything else
// leaves the column alone (NULL included), so a checkpoint whose transition time
// is unknown fails open toward recording.
func healthyTransitionAt(o ObservedServiceState) *time.Time {
	if o.AvailabilityObserved && o.Availability == "healthy" {
		return nullTime(o.ReadyTransitionAt.UTC())
	}
	return nil
}

// serviceCheckpoint is the part of a service's event checkpoint the edge rules
// compare an observation to: the phase, availability and suspension reason it
// last recorded, when it last changed, and when the newest status a pass
// changed it from was read (zero when unknown).
type serviceCheckpoint struct {
	Phase        string
	Availability string
	Suspended    bool
	ChangedAt    time.Time
	StatusReadAt time.Time
	// StartingSince is when a Resume undid a Suspend that no pass had seen stop
	// the service, until a pass sees the instance it started (resumedStart).
	// Zero means no such start.
	StartingSince time.Time
}

// serviceStep is what one observation records against a checkpoint: the
// observation as the edge rules read it, the facts it crosses and the
// checkpoint it leaves.
type serviceStep struct {
	obs   ObservedServiceState
	facts []ServiceEventFact
	next  serviceCheckpoint
}

// nextServiceStep decides what o records against cp. The write under the
// checkpoint's lock and the unlocked check before it (recordsNothing) both
// decide through it, so the check cannot skip what the write would record.
func nextServiceStep(cp serviceCheckpoint, o ObservedServiceState) serviceStep {
	flagRead := o.Suspended
	o = deferStaleSuspension(o, cp.Suspended, cp.ChangedAt)
	if suspendedOnItsWayDown(cp, o, flagRead) {
		o = clearAvailability(o)
		o.ServicePhase = cp.Phase
	}
	o, startingSince := resumedStart(cp, o)
	o = heldAvailability(cp.Phase, cp.Availability, o)
	if !o.AvailabilityObserved {
		o.Availability = cp.Availability
	}
	next := cp
	next.StartingSince = startingSince
	next.Phase = checkpointServicePhase(cp.Phase, o.ServicePhase)
	next.Availability = o.Availability
	next.Suspended = checkpointServiceSuspended(cp.Phase, o.ServicePhase, cp.Suspended, o.Suspended, o.Asleep)
	return serviceStep{obs: o, facts: observedStateFacts(o, cp.Phase, cp.Availability, cp.Suspended, cp.ChangedAt), next: next}
}

// moves reports whether the step changes cp's phase, availability, suspension
// or resumed start: what the checkpoint's UPDATE guards on.
func (s serviceStep) moves(cp serviceCheckpoint) bool {
	return s.movesState(cp) || !s.next.StartingSince.Equal(cp.StartingSince)
}

// movesState reports whether the step changes cp's phase, availability or
// suspension, the changes cp.ChangedAt dates. The end of a resumed start is not
// one: a Suspend recorded during it keeps its time (quickSuspendPair).
func (s serviceStep) movesState(cp serviceCheckpoint) bool {
	return s.next.Phase != cp.Phase || s.next.Availability != cp.Availability || s.next.Suspended != cp.Suspended
}

// recordsNothing reports whether recording obs over cp, with logged telling
// whether logged actions await replay, writes nothing: obs's status is stale,
// or nothing awaits replay and obs crosses no edge and moves no column. Most
// passes find nothing new, so RecordObservedServiceState asks this of a
// checkpoint read without its lock, and locks it only when the answer is no
// (w22/140).
func recordsNothing(cp serviceCheckpoint, logged bool, obs ObservedServiceState) bool {
	if staleStatus(obs, cp) {
		return true
	}
	if logged {
		return false
	}
	step := nextServiceStep(cp, obs)
	return len(step.facts) == 0 && !step.moves(cp)
}

// RecordObservedServiceState atomically advances a service checkpoint and
// appends any phase/availability edges it crossed. The first observation is a
// baseline; replaying the same observation is a no-op.
//
// The Suspends and Resumes the verbs logged since the checkpoint last advanced
// replay first, one at a time and in the order they were accepted
// (replaySuspensionChanges), so an action is reported however little time separates
// it from the next one (w21/065). Only then does this pass's own observation
// apply.
//
// An observation that records nothing (recordsNothing) takes no lock: every
// pass observes every service, and locking a row it then leaves as it was cost
// a WAL flush at commit for each (w22/140). Its unlocked read is a snapshot no
// later than the locked read would be, so returning on it is the locked
// transaction run then. Anything else runs that transaction, which reads the
// checkpoint again under the lock.
//
// A service deleted since the caller read it records nothing either: its
// checkpoint went with its row (ON DELETE CASCADE), and the baseline written
// in its place finds no row to reference (serviceCheckpointAppFK, w37/055).
func (s *PGStore) RecordObservedServiceState(ctx context.Context, obs ObservedServiceState) ([]ServiceEventFact, error) {
	if obs.AppID == "" {
		return nil, fmt.Errorf("observed service state requires app id")
	}
	if obs.Availability != "" && obs.Availability != "healthy" && obs.Availability != "unhealthy" {
		return nil, fmt.Errorf("invalid availability %q", obs.Availability)
	}
	if !observedOutageReasons[obs.ReasonCode] {
		return nil, fmt.Errorf("invalid observed reason code %q", obs.ReasonCode)
	}
	if obs.AvailabilitySuppressed && obs.AvailabilityObserved {
		return nil, fmt.Errorf("observed service state cannot be both suppressed and observed")
	}
	if obs.At.IsZero() {
		obs.At = time.Now().UTC()
	}

	unlocked, awaitingReplay, err := readServiceCheckpoint(ctx, s.Pool, serviceCheckpointSQL, obs.AppID)
	switch {
	case err == nil && recordsNothing(unlocked, awaitingReplay, obs):
		return nil, nil
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("record observed service state: %w", err)
	}

	var inserted []ServiceEventFact
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var cp serviceCheckpoint
		var logged bool
		readCheckpoint := func() (err error) {
			cp, logged, err = readServiceCheckpoint(ctx, tx, selectServiceCheckpointSQL, obs.AppID)
			return err
		}
		err := readCheckpoint()
		if errors.Is(err, pgx.ErrNoRows) {
			// The first observation is held like any other from an empty
			// baseline, so an unhealthy one latches nothing (w4/350).
			baseline := heldAvailability("", "", obs).Availability
			tag, insertErr := tx.Exec(ctx,
				`INSERT INTO service_event_checkpoints (app_id, service_phase, availability, suspended, updated_at, healthy_transition_at, status_read_at)
				 VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (app_id) DO NOTHING`,
				obs.AppID, obs.ServicePhase, baseline, obs.Suspended, obs.At, healthyTransitionAt(obs), nullTime(obs.StatusReadAt))
			if insertErr != nil {
				return insertErr
			}
			if tag.RowsAffected() > 0 {
				// What was logged before the baseline is history it reports
				// nothing for.
				_, err := tx.Exec(ctx, `DELETE FROM service_suspension_changes WHERE app_id = $1`, obs.AppID)
				return err
			}
			err = readCheckpoint()
		}
		if err != nil {
			return err
		}
		if staleStatus(obs, cp) {
			return nil
		}

		insertFact := func(fact ServiceEventFact) error {
			if _, err := tx.Exec(ctx, insertServiceEventFactSQL, fact.insertArgs()...); err != nil {
				return err
			}
			inserted = append(inserted, fact)
			return nil
		}
		// apply records one observation against cp and moves cp to the state it
		// leaves the checkpoint in.
		apply := func(o ObservedServiceState) error {
			step := nextServiceStep(cp, o)
			o = step.obs
			for _, fact := range step.facts {
				// The process exiting is the outage's cause, and the exit already
				// has its own server_failed with the cause on it (w8/m158). The
				// sampled outage adds none; its server_available still follows.
				if fact.isSampledOutage() {
					// The outage starts at its Ready transition, which follows the
					// process's exit within seconds; only an outage dated by the
					// pass that saw it (no transition to trust) looks a minute back.
					lead := instanceExitOutageFallbackLead
					if !o.ReadyTransitionAt.IsZero() && fact.At.Equal(o.ReadyTransitionAt) {
						lead = instanceExitOutageLead
					}
					var exited bool
					if err := tx.QueryRow(ctx, instanceExitExplainsOutageSQL, fact.AppID,
						fact.At.Add(-lead), fact.At.Add(instanceExitOutageLag), fact.At).Scan(&exited); err != nil {
						return err
					}
					if exited {
						continue
					}
				}
				if err := insertFact(fact); err != nil {
					return err
				}
			}
			// IS DISTINCT FROM makes the steady state a no-op instead of a row
			// write: the reconciler records an observation for EVERY app on every
			// resync (30s) and every Kick (after each successful API write), and
			// almost none of them changed. Same shape as SetDeployPreDeployStatus's
			// guard in store.go.
			//
			// updated_at is the floor availabilityEdgeAt orders the next edge
			// after, so it moves with every recorded change of state (movesState)
			// except a suppressed pass's (w5/m113): on a readiness loss the
			// debounced first pass still records Running → Deploying, and that
			// write must not lift the floor past the Ready transition the
			// confirmed server_failed carries.
			//
			// healthy_transition_at moves only inside this change-guarded write, so
			// a healthy conclusion re-observed with an older or missing timestamp
			// never erases a newer recorded one (COALESCE keeps the stored value
			// when this pass has none to offer).
			// suspended joins the guard tuple, not just the SET list: a user who
			// suspends an already auto-hibernated App changes only this flag (the
			// phase is Hibernated either way), and losing that write would make the
			// later wake edge report service_woken for a real user Resume.
			//
			// status_read_at takes the pass's status read with every change the
			// pass writes, a replayed action's included: what it recorded
			// depended on that status, so no older one may contradict it
			// (staleStatus, w3-routine/250). GREATEST skips a NULL.
			if !step.moves(cp) {
				return nil
			}
			dated := step.movesState(cp) && !o.AvailabilitySuppressed
			if _, err := tx.Exec(ctx,
				`UPDATE service_event_checkpoints
				 SET service_phase = $2, availability = $3, suspended = $4,
				     updated_at = CASE WHEN $7 THEN $5 ELSE updated_at END,
				     healthy_transition_at = COALESCE($6, healthy_transition_at),
				     status_read_at = GREATEST(status_read_at, $8),
				     starting_since = $9
				 WHERE app_id = $1
				   AND (service_phase, availability, suspended, starting_since) IS DISTINCT FROM ($2, $3, $4, $9::timestamptz)`,
				o.AppID, step.next.Phase, step.next.Availability, step.next.Suspended, o.At, healthyTransitionAt(o), dated, nullTime(obs.StatusReadAt), nullTime(step.next.StartingSince)); err != nil {
				return err
			}
			// Mirrors the UPDATE.
			cp = step.next
			if dated {
				cp.ChangedAt = o.At
			}
			return nil
		}

		if !logged {
			return apply(obs)
		}
		changes, err := pendingSuspensionChanges(ctx, tx, obs.AppID)
		if err != nil {
			return err
		}
		through, keep, err := replaySuspensionChanges(changes, obs, func() serviceCheckpoint { return cp }, apply)
		if err != nil {
			return err
		}
		// Nothing to delete while nothing replayed, or only a held Resume did
		// (replaySuspensionChanges).
		if through == 0 || through == keep && changes[0].Seq == keep {
			return nil
		}
		_, err = tx.Exec(ctx,
			`DELETE FROM service_suspension_changes WHERE app_id = $1 AND seq <= $2 AND seq <> $3`,
			obs.AppID, through, keep)
		return err
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" && pgErr.ConstraintName == serviceCheckpointAppFK {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("record observed service state: %w", err)
	}
	return inserted, nil
}

// serviceCheckpointAppFK ties a service's event checkpoint to its apps row.
// Named so a service deleted mid-pass is recognized by identity rather than by
// a bare SQLSTATE: any other foreign key a write refuses is still a failure.
const serviceCheckpointAppFK = "service_event_checkpoints_app_id_fkey"

// LastHealthyTransitionAt returns the Ready=True transition time recorded with
// the service's CURRENT healthy checkpoint — the reference the reconciler's
// stale-conclusion guard (w6/m41, rejectStaleUnhealthy) orders an unhealthy
// edge against. Zero when there is no healthy checkpoint right now or its
// transition time is unknown (pre-migration row, timestamp-less condition):
// the guard cannot order and must fail open toward recording real outages,
// never toward silence.
func (s *PGStore) LastHealthyTransitionAt(ctx context.Context, appID string) (time.Time, error) {
	var at *time.Time
	err := s.Pool.QueryRow(ctx,
		`SELECT healthy_transition_at FROM service_event_checkpoints
		 WHERE app_id = $1 AND availability = 'healthy'`,
		appID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("last healthy transition: %w", err)
	}
	if at == nil {
		return time.Time{}, nil
	}
	return at.UTC(), nil
}

// checkpointServicePhase keeps a suspended edge pending through the transient
// startup phases that can appear between a resume request and Running. Without
// this, a polling reconciler that samples Hibernated -> Deploying -> Running
// forgets the Hibernated baseline and loses the real service_resumed edge.
func checkpointServicePhase(previous, observed string) string {
	if previous == string(appv1alpha1.PhaseHibernated) && observed != string(appv1alpha1.PhaseHibernated) && observed != string(appv1alpha1.PhaseRunning) {
		return previous
	}
	return observed
}

// heldAvailability leaves availability unobserved where a pass's conclusion is
// no availability edge, so server_available stays the partner of a recorded
// server_failed (w4/m230, w4/350):
//
//   - Waking. An idle wake or a user Resume reads Deploying with
//     Ready=False/RolloutProgressing until its instance is ready, and no deploy
//     row is open to exempt it, so the reconciler concludes readiness_failed.
//     Recorded, that sighting turned the wake's healthy pass into an unpaired
//     server_available ("Service recovered"). The rule keys on the Hibernated
//     baseline, never on the reason alone: a running service whose only
//     instance goes unready without a deploy still records server_failed. A
//     concrete container failure is a real conclusion even here — a service
//     that cannot wake is down — so it is kept, and observedStateFacts records
//     it.
//   - Sleeping while failed. A recorded failure stays open through the
//     hibernation, so the wake that brings the service back healthy records the
//     recovery that closes it.
//   - Never seen healthy (w4/350). An empty baseline outside a wake has no
//     recorded availability to lose, so an unhealthy conclusion there records
//     no failure, and latching it turned the first healthy pass into an
//     unpaired server_available. That is a first deploy crash-looping after
//     its row closed, or a checkpoint first written mid-outage. The datastore
//     projector refuses the same (nextDatastoreAvailability). The cost: a
//     service whose only healthy window fell between two passes now records
//     neither edge, where it used to record a lone recovery.
func heldAvailability(previousPhase, previousAvailability string, obs ObservedServiceState) ObservedServiceState {
	hibernated := string(appv1alpha1.PhaseHibernated)
	unhealthy := obs.AvailabilityObserved && obs.Availability == "unhealthy"
	waking := previousPhase == hibernated && obs.ServicePhase != hibernated && unhealthy && !obs.ConcreteFailure
	sleepingFailed := obs.ServicePhase == hibernated && previousAvailability == "unhealthy"
	neverHealthy := previousAvailability == "" && previousPhase != hibernated && unhealthy
	if waking || sleepingFailed || neverHealthy {
		obs = clearAvailability(obs)
	}
	return obs
}

// resumedStartBudget is how long an instance that a Resume started right after
// its Suspend may take to be seen ready before an unready reading of it is an
// outage. The operator gives a served release the same five minutes to come
// back after a wake or a resume (servedWakeBudget, release_plan.go).
const resumedStartBudget = 5 * time.Minute

// resumedStart is o as the edge rules should read it over cp while the instance
// of a Resume that undid its Suspend starts, and the checkpoint's StartingSince
// after it (w8-routine/649).
//
// A Suspend undone before any pass saw the service stopped leaves the checkpoint
// Running and healthy (quickSuspendPair), though the operator did stop the
// instance and starts another. What the passes read until it is ready is that
// start, and not an event of its own:
//
//   - Not ready yet. The suspend canceled any deploy, so no open one explains
//     Ready=False, and it read as an outage: server_failed, then
//     server_available. It is held as a wake from Hibernated is
//     (heldAvailability).
//   - Stopped. A pass can read the stop only after the Resume, which read as a
//     service that fell asleep and then woke.
//
// Whatever names a failure still counts at once: a concrete container failure,
// a lost node, a failed disk restore. So does the reading that the instance is
// not ready once resumedStartBudget has passed, whether or not a pass ever saw
// it ready. Ready has been False since the stop, so a failure of this start is
// dated by the pass that records it, as a failed wake's is.
//
// The start ends with the first healthy reading of the new instance, a recorded
// failure, or the service going down again. A healthy reading the operator may
// have written before it acted on the Resume ends nothing (ReadyUnconfirmed).
// One that reports an earlier Resume's wake begins a start instead: a pair right
// after that wake may have stopped the instance it shows.
func resumedStart(cp serviceCheckpoint, o ObservedServiceState) (ObservedServiceState, time.Time) {
	hibernated, running := string(appv1alpha1.PhaseHibernated), string(appv1alpha1.PhaseRunning)
	since := cp.StartingSince
	wokeUnconfirmed := cp.hibernated() && cp.Suspended && !o.Suspended && o.ServicePhase == running && o.ReadyUnconfirmed
	if suspendUndone(cp.Phase, cp.Suspended, o) || wokeUnconfirmed {
		since = o.At
	}
	if since.IsZero() {
		return o, since
	}
	spent := !o.At.Before(since.Add(resumedStartBudget))
	if o.ServicePhase == hibernated {
		if spent || o.Suspended || o.Asleep {
			return o, time.Time{}
		}
		o.ServicePhase = cp.Phase
		return clearAvailability(o), since
	}
	switch {
	case !o.AvailabilityObserved:
		return o, since
	case o.Availability == "healthy":
		if spent || !o.ReadyUnconfirmed || o.ReadyTransitionAt.After(since) {
			since = time.Time{}
		}
		return o, since
	case !spent && !o.ConcreteFailure && o.ReasonCode == EventReasonReadinessFailed:
		return clearAvailability(o), since
	}
	o.ReadyTransitionAt = time.Time{}
	return o, time.Time{}
}

// suspendUndone reports that o undoes a recorded suspension over a service that
// no pass saw stopped.
func suspendUndone(previousPhase string, previousSuspended bool, o ObservedServiceState) bool {
	hibernated := string(appv1alpha1.PhaseHibernated)
	return previousSuspended && !o.Suspended && previousPhase != hibernated && o.ServicePhase != hibernated
}

// suspendedOnItsWayDown reports that o shows a suspended service up which cp
// already has stopped by that suspension, and that it is no wake to report
// (w8-routine/651). flagRead is the suspension flag the pass read itself.
//
//   - Its instance was ready before cp last changed. A Suspend came just as a
//     resumed instance got ready: one pass read the status from before that and
//     recorded the Resume and the Suspend, and this one reads the status from
//     before the stop.
//   - The flag is cp's and not the pass's own (deferStaleSuspension), so the
//     pass cannot tell a resumed service from this one. The next pass can.
//
// An instance ready after cp last changed is a wake that no pass has reported,
// whatever the flag says now: the Suspend that followed it failed to log, or
// the platform lifted a hold, which it never logs.
func suspendedOnItsWayDown(cp serviceCheckpoint, o ObservedServiceState, flagRead bool) bool {
	if !cp.hibernated() || !cp.Suspended || !o.Suspended || o.ServicePhase != string(appv1alpha1.PhaseRunning) {
		return false
	}
	return !flagRead || o.Availability == "healthy" && !o.ReadyTransitionAt.After(cp.ChangedAt)
}

// checkpointServiceSuspended pins the recorded suspend reason to whatever phase
// checkpointServicePhase kept. When a Hibernated baseline is held through the
// transient startup phases, the reason it hibernated must be held with it —
// otherwise the eventual Running observation (spec.suspended already back to
// false) reads every user Resume as an idle wake.
//
// The same holds while the phase stays Hibernated (w4/508): a Resume clears
// spec.suspended before the phase moves, so a pass that lands between the flag
// flip and the wake sees Hibernated -> Hibernated with suspended=false. Writing
// that down erased the reason, and the following Hibernated -> Running pass
// read a user Resume as an idle wake (service_woken, no resume push). While
// the phase is Hibernated the recorded reason may therefore rise (suspending
// an already-sleeping App) but never fall; the wake edge consumes it. It
// falls only once the operator has re-parked the resumed service for
// idleness (asleep): that Resume is recorded then, and the service's next
// wake is an idle one (w4/562).
func checkpointServiceSuspended(previousPhase, observedPhase string, previousSuspended, observedSuspended, asleep bool) bool {
	if checkpointServicePhase(previousPhase, observedPhase) != observedPhase {
		return previousSuspended
	}
	hibernated := string(appv1alpha1.PhaseHibernated)
	if observedPhase == hibernated {
		if asleep && !observedSuspended {
			return false
		}
		// Entering Hibernated keeps a reason recorded while still Running, so
		// a Resume that cleared the flag first cannot turn the episode into an
		// idle sleep (w4/527).
		return previousSuspended || observedSuspended
	}
	return observedSuspended
}

// availabilityEdgeAt is when an availability edge actually happened (w4/196):
// the operator's Ready transition backing the conclusion, not the pass that
// noticed it — that pass runs a reconcile poll and a debounce tick later, and
// stamping it understated a live ~45 s outage as 13 s. The transition is used
// only when it falls after the checkpoint's last change (an edge cannot
// predate the state it leaves; Ready's LastTransitionTime moves on status
// flips only, so it can be older than a Serving-backed healthy conclusion, or
// than a rollout's undecided phase write) and not after the observation
// itself; otherwise the observation stands. A guard-suppressed pass is not a
// change for this purpose (ObservedServiceState.AvailabilitySuppressed).
func availabilityEdgeAt(transition, previousChangedAt, observed time.Time) time.Time {
	if transition.IsZero() || !transition.After(previousChangedAt) || transition.After(observed) {
		return observed
	}
	return transition
}

// An instance's exit and a sampled outage are one outage when the exit comes
// at most instanceExitOutageLead before the outage's start (the operator
// writes Ready=False on its pass after the process died) or at most
// instanceExitOutageLag after it (the two clocks, to the second), and no
// server_available lies between them (w8/m158 t009). An outage with no Ready
// transition to date it is dated by the pass that confirmed it, up to a
// resync and a debounce late, so it looks instanceExitOutageFallbackLead back;
// so does an exit read after an outage was recorded, which cannot tell how
// that outage was dated. Either fact may be recorded first; whichever comes
// second adds no server_failed. An exit further away, or one whose outage has
// already recovered, is not this outage's cause: a separate outage half a
// minute after a crash is its own. A crash that restarted before the sampler
// confirmed an outage gets its server_available from pairInstanceExit (t010).
const (
	instanceExitOutageLead         = 15 * time.Second
	instanceExitOutageFallbackLead = time.Minute
	instanceExitOutageLag          = 5 * time.Second
)

// healthCheckRestartOutageLead is how long before a health-check restart
// (w5/m816) the sampled outage it belongs to may have begun. The instance left
// rotation after 15 s of failed checks, the restart comes 45 s later, and the
// process may take its shutdown delay (at most 300 s) to exit. While the whole
// service is down that outage is the event, as one outage is one event; a
// restart of one instance among serving ones has none open and is its own.
const healthCheckRestartOutageLead = 15 * time.Minute

// isInstanceExit reports whether f is an exit-caused server_failed of a
// running service (instanceExitFacts), not the sampled outage. An eviction
// is one too (w10/m780): the instance ended, and the start of its
// replacement is the outage; so is a health-check restart (w5/m816), which
// is never the cause of a sampled outage (instanceExitExplainsOutageSQL): it
// follows one.
func (f ServiceEventFact) isInstanceExit() bool {
	if f.Type != EventFactServerFailed || f.InstanceID == "" {
		return false
	}
	switch f.ReasonCode {
	case EventReasonNonZeroExit, EventReasonOOMKilled, EventReasonEarlyExit, EventReasonEvicted, EventReasonHealthCheckRestart:
		return true
	}
	return false
}

// isSampledOutage reports whether f is the server_failed of an outage a pass
// observed (observedStateFacts), which names no instance, and not an exit's
// own. A failed disk restore's is left out: no exit causes it.
func (f ServiceEventFact) isSampledOutage() bool {
	return f.Type == EventFactServerFailed && f.InstanceID == "" && f.ReasonCode != EventReasonDiskRestoreFailed
}

// instanceExitExplainsOutageSQL reports whether app $1 has an exit-caused
// server_failed between $2 and $3 with no server_available between it and
// the outage starting at $4. An exit's fact names its instance; a sampled
// outage names the exit it was caused by, but no instance (isSampledOutage).
const instanceExitExplainsOutageSQL = `SELECT EXISTS (
	SELECT 1 FROM service_event_facts e
	WHERE e.app_id = $1 AND e.fact_type = 'server_failed'
	  AND e.reason_code IN ('non_zero_exit', 'oom_killed', 'early_exit', 'evicted') AND e.instance_id <> ''
	  AND e.at >= $2 AND e.at <= $3
	  AND NOT EXISTS (
	      SELECT 1 FROM service_event_facts a
	      WHERE a.app_id = $1 AND a.fact_type = 'server_available'
	        AND a.at > LEAST(e.at, $4::timestamptz) AND a.at <= GREATEST(e.at, $4::timestamptz)))`

// insertInstanceExitFactSQL is insertServiceEventFactSQL for an exit fact: it
// inserts nothing when a sampled outage (isSampledOutage) starting between $27
// and $28, with no server_available between it and the exit, already has its
// server_failed.
const insertInstanceExitFactSQL = `
INSERT INTO service_event_facts (
    source_key, app_id, fact_type, at, deploy_id, image, reason_code,
    instance_id, from_count, to_count, branch_from, branch_to, commit_id, commit_url, status,
    exit_code, run_id, build_id, message, memory_limit,
    current_cpu, target_cpu, current_memory, target_memory,
    container_started_at, container_start_tracked
)
SELECT $1, $2, $3, $4::timestamptz, $5, $6, $7, $8, $9::integer, $10::integer, $11, $12, $13, $14, $15, $16::integer, $17, $18, $19, $20, $21::integer, $22::integer, $23::integer, $24::integer, $25::timestamptz, $26::boolean
WHERE NOT EXISTS (
    SELECT 1 FROM service_event_facts o
    WHERE o.app_id = $2 AND o.fact_type = 'server_failed' AND o.instance_id = '' AND o.reason_code <> 'disk_restore_failed'
      AND o.at >= $27 AND o.at <= $28
      AND NOT EXISTS (
          SELECT 1 FROM service_event_facts a
          WHERE a.app_id = $2 AND a.fact_type = 'server_available'
            AND a.at > LEAST(o.at, $4::timestamptz) AND a.at <= GREATEST(o.at, $4::timestamptz)))
ON CONFLICT (source_key) DO NOTHING`

// withOutageDetails is fact carrying what obs recorded beside its reason when it
// is an outage's server_failed: a failing health check's result as its Message
// (w6/m634), a crash loop's exit status and memory limit (w3-routine/289).
func withOutageDetails(fact ServiceEventFact, obs ObservedServiceState) ServiceEventFact {
	if fact.isSampledOutage() {
		fact.Message, fact.ExitCode, fact.MemoryLimit = obs.HealthCheckResult, obs.ExitCode, obs.MemoryLimit
	}
	return fact
}

// failureFactType names an availability failure edge: an instance lost with
// its node is Render's server_hardware_failure, anything else server_failed.
func failureFactType(obs ObservedServiceState) ServiceEventFactType {
	if obs.NodeLost {
		return EventFactServerHardwareFailure
	}
	return EventFactServerFailed
}

// deferStaleSuspension keeps the checkpoint's suspension flag when this
// observation read the spec before the checkpoint last changed (w5/m369). A
// logged Suspend replays into the checkpoint as it is accepted; a pass that
// read the desired rows just before that write still carries suspended=false,
// and taking it at its word would turn the Suspend into a resume that never
// happened. (A pass whose own read the log shows to be older never reaches this:
// the log's flag replaces it, replaySuspensionChanges.)
//
// The checkpoint keeps one change time (updated_at) for every recorded change,
// so another replica's phase or availability write also defers a flag change
// read before it. Either way the cost is one pass, never a fact: the next pass
// reads the spec after the change. A replayed Suspend moving updated_at also
// lifts the availability-edge floor (availabilityEdgeAt) to the Suspend, so an
// outage that began moments before it is dated at its observation instead.
func deferStaleSuspension(obs ObservedServiceState, previousSuspended bool, previousChangedAt time.Time) ObservedServiceState {
	if obs.Suspended != previousSuspended && !obs.SpecReadAt.IsZero() && previousChangedAt.After(obs.SpecReadAt) {
		obs.Suspended = previousSuspended
	}
	return obs
}

// staleStatus reports an observation whose App status was read before the
// checkpoint last changed, or before the status a pass changed it from was
// read (w3-routine/250). Every bex-api replica runs passes, and a pass reads
// every App's status before it records the first one, so it can record after
// another replica's pass that read a newer status. Taken at its word, a pass
// that saw a just-suspended service still Running, recording after one that
// saw it stopped, reported a service_resumed, and the next pass a second
// service_suspended, within a second of one Suspend.
//
// Such an observation records nothing, its flag included, and replays nothing:
// the checkpoint already holds something newer than it saw. The cost is one
// pass, never a fact: the next pass reads the status after the change, and the
// logged actions wait for it. It is decided against the checkpoint as the pass
// found it, before any logged action replays.
//
// Both references are needed. updated_at is a recording pass's own time, later
// than the status it read, and the time of a replayed action, which a status
// read before it knows nothing of. status_read_at covers a pass whose replay
// left the phase where it was: it knew a newer status than updated_at says, and
// it covers a suppressed pass, which leaves updated_at alone.
func staleStatus(obs ObservedServiceState, cp serviceCheckpoint) bool {
	if obs.StatusReadAt.IsZero() {
		return false
	}
	return cp.ChangedAt.After(obs.StatusReadAt) || cp.StatusReadAt.After(obs.StatusReadAt)
}

// suspensionChange is one accepted Suspend (Suspended) or Resume, as the verbs
// log it for the event projector to replay (w21/065).
type suspensionChange struct {
	Seq       int64
	Suspended bool
	At        time.Time
}

// SuspensionLogger is an optional store extension, implemented by *PGStore:
// each Suspend and each lifted suspension logged for the event projector, so
// its service_suspended/service_resumed events never depend on a reconcile
// pass sampling the flag between two actions (w21/065). bex-api logs a
// Suspend and a Resume that lifts at once; the reconciler logs the lift a
// Resume's deploy brings once it is live (w5/m773).
type SuspensionLogger interface {
	RecordServiceSuspensionChange(ctx context.Context, appID string, suspended bool, at time.Time) error
}

// The events go missing silently if the production store stops implementing it.
var _ SuspensionLogger = (*PGStore)(nil)

// RecordServiceSuspensionChange logs an accepted Suspend or Resume for the
// event projector (w21/065, replacing w5/m369's one-bit mark, from w4/604).
//
// service_suspended and service_resumed come from RecordObservedServiceState
// comparing what a pass samples to the checkpoint, so two actions closer
// together than a pass reached it as one sample, and a Suspend's mark that
// landed before the pass had recorded the previous Resume overwrote it: six
// runs 5 s apart gave 4 of 12 events. Logged, every action reaches the
// projector, in order. at should follow the verb's audit row, so the feed lists
// "Suspended by" before "Service suspended".
func (s *PGStore) RecordServiceSuspensionChange(ctx context.Context, appID string, suspended bool, at time.Time) error {
	if _, err := s.Pool.Exec(ctx,
		`INSERT INTO service_suspension_changes (app_id, suspended, at) VALUES ($1, $2, $3)`,
		appID, suspended, at.UTC()); err != nil {
		return fmt.Errorf("record suspension change: %w", err)
	}
	return nil
}

// pendingSuspensionChanges returns the service's logged actions that no pass
// has replayed, oldest first. It runs inside the transaction that holds the
// checkpoint's row lock, so concurrent passes replay each action once.
func pendingSuspensionChanges(ctx context.Context, tx pgx.Tx, appID string) ([]suspensionChange, error) {
	rows, err := tx.Query(ctx,
		`SELECT seq, suspended, at FROM service_suspension_changes WHERE app_id = $1 ORDER BY seq`, appID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (suspensionChange, error) {
		var c suspensionChange
		err := row.Scan(&c.Seq, &c.Suspended, &c.At)
		c.At = c.At.UTC()
		return c, err
	})
}

// serviceCheckpoint.hibernated reports a checkpoint that has the service stopped.
func (c serviceCheckpoint) hibernated() bool { return c.Phase == string(appv1alpha1.PhaseHibernated) }

// replaySuspensionChanges turns the logged actions into what a pass sampling
// after every one of them would have recorded (w21/065), and ends with the
// pass's own observation. It calls apply for each step, in order, and checkpoint
// reports the checkpoint as the steps so far left it. Both stores run it, so
// production and its test mirror cannot drift. It returns the seq of the last
// change it replayed (0 when none), and of the one among them that must stay
// logged (0 when none); the changes after through stay logged too.
//
// Only the actions accepted before the pass read the App's status replay
// (w3-routine/250): the rules below read that status as the service's state
// after every action they replay, and of a later one it knows nothing. A
// Suspend that came after a wake had finished would otherwise read as one that
// ended the wake, and the pass that then saw the service up would report a
// second wake. A later action waits, logged, for a pass that read the status
// after it, as the Kick after every Suspend and Resume asks for.
//
// Each action replays against the checkpoint's own phase, frozen: the log knows
// the order of the flag, not when the operator moved the phase, and the pass
// that follows records the phase edges itself. The usual edge rules then do the
// rest: a Suspend and a Resume on a service that stayed up are a quick pair
// dated at the two actions, a Suspend of a sleeping service is recorded at its
// action.
//
// Two cases need more than that. A Resume of a service stopped by its
// suspension wakes it, and that wake reports service_resumed at Ready (w4/562),
// so the Resume is held, and stays logged while the checkpoint has the service
// stopped. A Suspend that comes before the wake finishes ends it unreported: the
// Resume owes its event now, so it is recorded as a Resume of a service that
// stays asleep (the same rule), then the Suspend is recorded, and each action
// has its own event, as on Render (w4/527). And when the pass itself reports a
// wake that completed between two logged actions, that wake edge replays at the
// instant the instance went Ready, between them, so the actions after it see a
// service that is up. The pass's own flag gives way to the log's when a logged
// action is newer than the pass's read of the spec.
func replaySuspensionChanges(changes []suspensionChange, obs ObservedServiceState, checkpoint func() serviceCheckpoint, apply func(ObservedServiceState) error) (through, keep int64, err error) {
	if !obs.StatusReadAt.IsZero() {
		changes = changes[:countChangesBy(changes, obs.StatusReadAt)]
	}
	// Another pass replayed them while this one waited for the checkpoint's
	// lock, or every one came after this pass read the status.
	if len(changes) == 0 {
		return 0, 0, apply(obs)
	}
	var owed *suspensionChange // the held Resume of a stopped service
	var flag bool              // the suspension flag after the last change replayed
	wakeAt := pendingWakeAt(checkpoint(), obs, changes)
	for i, change := range changes {
		if i > 0 && !wakeAt.IsZero() && change.At.After(wakeAt) {
			step := obs
			step.At, step.SpecReadAt, step.Suspended = wakeAt, time.Time{}, flag
			wakeAt, owed = time.Time{}, nil // the edge reports the Resume that woke it
			if err := apply(step); err != nil {
				return 0, 0, err
			}
		}
		flag = change.Suspended
		cp := checkpoint()
		steps := []ObservedServiceState{{AppID: obs.AppID, At: change.At, ServicePhase: cp.Phase, Suspended: change.Suspended}}
		if cp.hibernated() {
			switch {
			case !change.Suspended && cp.Suspended:
				held := change
				owed, steps = &held, nil
			case change.Suspended && owed != nil:
				resume := ObservedServiceState{AppID: obs.AppID, At: owed.At, ServicePhase: cp.Phase, Asleep: true}
				owed, steps = nil, append([]ObservedServiceState{resume}, steps...)
			}
		}
		for _, step := range steps {
			if err := apply(step); err != nil {
				return 0, 0, err
			}
		}
	}
	last := changes[len(changes)-1]
	if obs.SpecReadAt.IsZero() || last.At.After(obs.SpecReadAt) {
		// The log is the truth now: no later "read before the checkpoint
		// changed" check (deferStaleSuspension) may put the stale flag back.
		obs.Suspended, obs.SpecReadAt = last.Suspended, time.Time{}
	}
	if err := apply(obs); err != nil {
		return 0, 0, err
	}
	if owed != nil && checkpoint().hibernated() {
		return last.Seq, owed.Seq, nil
	}
	return last.Seq, 0, nil
}

// countChangesBy counts the logged changes, oldest first, accepted at or
// before at.
func countChangesBy(changes []suspensionChange, at time.Time) int {
	n := 0
	for n < len(changes) && !changes[n].At.After(at) {
		n++
	}
	return n
}

// pendingWakeAt is when the wake the pass itself reports completed, zero when it
// reports none. A pass that sees the service Running over a checkpoint that has
// it stopped reports a wake that completed, unless its instance was ready before
// the checkpoint last changed (suspendedOnItsWayDown). Its Ready time says when;
// with none, it is taken to follow the last Resume logged, the one that most
// likely started it, and a Suspend after that Resume came to a service already up.
func pendingWakeAt(cp serviceCheckpoint, obs ObservedServiceState, changes []suspensionChange) (at time.Time) {
	if !cp.hibernated() || obs.ServicePhase != string(appv1alpha1.PhaseRunning) {
		return at
	}
	if !obs.ReadyTransitionAt.IsZero() {
		if obs.ReadyTransitionAt.After(cp.ChangedAt) {
			at = obs.ReadyTransitionAt
		}
		return at
	}
	for _, change := range changes {
		if !change.Suspended {
			at = change.At
		}
	}
	return at
}

// quickSuspendPair dates a Suspend undone before the service stopped (w4/555).
// The pass that notices the Resume reports both, but the suspension happened
// no later than the pass that first recorded it, the checkpoint's last change.
// The resume keeps this pass's time and stays at least a microsecond, the
// precision timestamptz keeps, after the suspension, so a feed ordered newest
// first reads it on top. Source keys keep this pass's time, so a replay is
// still a no-op.
func quickSuspendPair(suspended, resumed ServiceEventFact, suspensionRecordedAt time.Time) []ServiceEventFact {
	if !suspensionRecordedAt.IsZero() && suspensionRecordedAt.Before(suspended.At) {
		suspended.At = suspensionRecordedAt
	}
	if latest := resumed.At.Add(-time.Microsecond); suspended.At.After(latest) {
		suspended.At = latest
	}
	return []ServiceEventFact{suspended, resumed}
}

// statusSeenAt is the latest instant o's status is known to describe: when the
// pass read it, else the observation's own time.
func (o ObservedServiceState) statusSeenAt() time.Time {
	if !o.StatusReadAt.IsZero() && o.StatusReadAt.Before(o.At) {
		return o.StatusReadAt
	}
	return o.At
}

func observedStateFacts(obs ObservedServiceState, previousPhase, previousAvailability string, previousSuspended bool, previousChangedAt time.Time) []ServiceEventFact {
	makeFact := func(suffix string, typ ServiceEventFactType) ServiceEventFact {
		return ServiceEventFact{
			SourceKey:  fmt.Sprintf("observed:%s:%s:%d", obs.AppID, suffix, obs.At.UnixNano()),
			AppID:      obs.AppID,
			Type:       typ,
			At:         obs.At,
			ReasonCode: obs.ReasonCode,
			InstanceID: obs.InstanceID,
		}
	}
	// A stop the status shows happened by the time the pass read it, which can
	// be a pass's length before the pass records it (w3-routine/250): dated
	// when recorded, it could follow a Resume accepted in between, and the feed
	// would read the Resume first.
	stopped := func(fact ServiceEventFact) ServiceEventFact {
		fact.At = obs.statusSeenAt()
		return fact
	}
	var facts []ServiceEventFact
	// A Suspend undone before the service ever stopped (w4/527): the flag rose
	// and fell while the phase stayed up, so no phase edge will report it.
	// Render records both actions however quickly they follow each other.
	hibernated := string(appv1alpha1.PhaseHibernated)
	if suspendUndone(previousPhase, previousSuspended, obs) {
		facts = append(facts, quickSuspendPair(makeFact("suspended", EventFactServiceSuspended), makeFact("resumed", EventFactServiceResumed), previousChangedAt)...)
	}
	// A sleeping Free service has no phase edge to report either action
	// (w4/562): the owner's Suspend is recorded when the flag rises, and a
	// Resume that leaves it asleep when the operator re-parks it for idleness.
	// A Resume that wakes it is still the wake edge's to report, at Ready.
	if previousPhase == hibernated && obs.ServicePhase == hibernated {
		switch {
		case !previousSuspended && obs.Suspended:
			facts = append(facts, makeFact("suspended", EventFactServiceSuspended))
		case previousSuspended && !obs.Suspended && obs.Asleep:
			facts = append(facts, makeFact("resumed", EventFactServiceResumed))
		}
	}
	if obs.ServicePhase != previousPhase {
		switch obs.ServicePhase {
		case string(appv1alpha1.PhaseHibernated):
			// Both mechanisms land on Hibernated; spec.suspended is what tells
			// them apart. Keep the source-key suffixes distinct so an App that
			// sleeps and is later suspended at the same instant cannot collide.
			// The reason may already be recorded: the pass a Suspend's write
			// kicks sees the service still Running with spec.suspended set, and
			// a Resume can clear the flag before any pass sees Hibernated
			// (w4/527).
			switch {
			case previousSuspended && !obs.Suspended && obs.Asleep:
				// Suspended, and resumed before any pass saw it down, and the
				// operator has already re-parked it for idleness: both
				// actions happened, and no wake will report the resume
				// (w4/562).
				facts = append(facts, quickSuspendPair(makeFact("suspended", EventFactServiceSuspended), makeFact("resumed", EventFactServiceResumed), previousChangedAt)...)
			case obs.Suspended || previousSuspended:
				facts = append(facts, stopped(makeFact("suspended", EventFactServiceSuspended)))
			default:
				facts = append(facts, stopped(makeFact("hibernated", EventFactServiceHibernated)))
			}
		case string(appv1alpha1.PhaseRunning):
			if previousPhase == string(appv1alpha1.PhaseHibernated) {
				// Symmetric with the sleep side: how it went down decides how
				// coming back up reads. spec.suspended is false in BOTH cases by
				// the time Running is observed, so only the checkpoint knows.
				fact := makeFact("woken", EventFactServiceWoken)
				if previousSuspended {
					fact = makeFact("resumed", EventFactServiceResumed)
				}
				// The service came back when its instance went Ready, not
				// when this pass noticed — 3–15 s later live (w4/m230). The
				// source key keeps obs.At, so a replay stays a no-op.
				fact.At = availabilityEdgeAt(obs.ReadyTransitionAt, previousChangedAt, obs.statusSeenAt())
				facts = append(facts, fact)
			}
		}
	}
	if obs.Availability != previousAvailability {
		edge := func(suffix string, typ ServiceEventFactType) ServiceEventFact {
			fact := makeFact(suffix, typ)
			fact.At = availabilityEdgeAt(obs.ReadyTransitionAt, previousChangedAt, obs.At)
			return fact
		}
		switch {
		case previousAvailability == "healthy" && obs.Availability == "unhealthy":
			facts = append(facts, withOutageDetails(edge("failed", failureFactType(obs)), obs))
		case previousAvailability == "" && obs.Availability == "unhealthy" && previousPhase == string(appv1alpha1.PhaseHibernated):
			// A wake or resume whose instance fails concretely
			// (heldAvailability keeps only those): the service is down to
			// every caller, and the recovery that follows needs a failure to
			// pair with (w4/m230). Ready has been False since the service
			// slept, so its transition dates the sleep, not this failure: the
			// observation is the edge's time.
			fact := makeFact("failed", failureFactType(obs))
			facts = append(facts, withOutageDetails(fact, obs))
		case previousAvailability == "unhealthy" && obs.Availability == "healthy":
			facts = append(facts, edge("available", EventFactServerAvailable))
		}
	}
	return facts
}
