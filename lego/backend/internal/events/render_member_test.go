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
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestRenderEventDetailsMatchTheirMember projects one stored row of every
// Render-documented type bex records and checks its details against the member
// of Render's details union that type names (w3/m302). missing is the
// Render-required fields bex does not record, each a divergence ADR018's
// "Service event types and details" row records: an
// actor's email, ids of objects bex has no record of and autoscaling
// criteria. Anything else, a renamed or mistyped key included, fails, and
// since w37/m890 that takes in a terminal deploy, build or pre-deploy event
// with no integer status. want is detail values a row must read besides: the
// pre-deploy pair's ids, as Render's events read live (w37/m890, w37/057).
func TestRenderEventDetailsMatchTheirMember(t *testing.T) {
	route := rendertest.Load(t).Operation("retrieve-event")
	at := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
	two, three, sixty := int32(2), int32(3), int32(60)
	one, oomCode := int32(1), int32(137)
	disk := "dsk-0123456789abcdefghij"
	instance := "srv-0123456789abcdefghij-abcde"
	// Render's pre_deploy_ended names neither its deploy nor its run.
	namesNothing := map[string]any{"deployId": "", "deployCommandExecutionId": ""}
	for _, tc := range []struct {
		row     store.ServiceEventRow
		missing []string
		want    map[string]any
	}{
		{row: store.ServiceEventRow{Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-1", Trigger: store.TriggerManual, Caller: "usr-1"}, missing: []string{"trigger/user/email"}},
		{row: store.ServiceEventRow{Key: "dep-bs:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-bs", DeployBuildID: "bld-0123456789abcdefghij", Trigger: store.TriggerAPI}},
		{row: store.ServiceEventRow{Source: store.EventSourceDeploy, Phase: "ended", DeployID: "dep-1", Status: "live"}},
		{row: store.ServiceEventRow{Key: "dep-bs:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-bs", DeployBuildID: "bld-0123456789abcdefghij", Status: "live"}},
		// w4/639 + w4/710: Build Started/Ended carry buildId (and trigger /
		// buildStatus / reason); Pre Deploy Started/Ended carry
		// deployCommandExecutionId, and the ended members Render's integer
		// status (w37/m890).
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeBuildStarted, DeployID: "dep-0123456789abcdefghij"}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeBuildEnded, DeployID: "dep-0123456789abcdefghij", FactStatus: store.EventStatusSucceeded}},
		{row: store.ServiceEventRow{Key: "build:failed", Source: store.EventSourceFact, FactType: TypeBuildEnded, DeployID: "dep-0123456789abcdefghij", FactStatus: store.EventStatusFailed}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypePreDeployStarted, DeployID: "dep-0123456789abcdefghij"},
			want: map[string]any{"deployId": "dep-0123456789abcdefghij", "deployCommandExecutionId": "dce-0123456789abcdefghij"}},
		{row: store.ServiceEventRow{Key: "pre:legacy", Source: store.EventSourceFact, FactType: TypePreDeployEnded, DeployID: "dep-1", FactStatus: store.EventStatusFailed}, want: namesNothing},
		// w33/m751: structured failure and cancel reasons on pre_deploy_ended and
		// pre_deploy_failed deploy_ended validate against Render's member schemas.
		{row: store.ServiceEventRow{Key: "pre:exit", Source: store.EventSourceFact, FactType: TypePreDeployEnded, DeployID: "dep-1", FactStatus: store.EventStatusFailed, PreDeployEnd: store.DeployEnd{ExitCode: &one}}, want: namesNothing},
		{row: store.ServiceEventRow{Key: "pre:oom", Source: store.EventSourceFact, FactType: TypePreDeployEnded, DeployID: "dep-1", FactStatus: store.EventStatusFailed, PreDeployEnd: store.DeployEnd{ExitCode: &oomCode, OOMKilled: true}}, want: namesNothing},
		{row: store.ServiceEventRow{Key: "pre:timeout", Source: store.EventSourceFact, FactType: TypePreDeployEnded, DeployID: "dep-1", FactStatus: store.EventStatusFailed, PreDeployEnd: store.DeployEnd{TimedOutSeconds: 1800}}, want: namesNothing},
		{row: store.ServiceEventRow{Key: "pre:superseded", Source: store.EventSourceFact, FactType: TypePreDeployEnded, DeployID: "dep-1", FactStatus: store.EventStatusCanceled, CancelReason: "Superseded by dep-2"}, want: namesNothing},
		{row: store.ServiceEventRow{Key: "dep-pre:exit", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-1", Status: store.DeployPreDeployFailed, PreDeployEnd: store.DeployEnd{ExitCode: &one}}},
		{row: store.ServiceEventRow{Key: "dep-pre:oom", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-1", Status: store.DeployPreDeployFailed, PreDeployEnd: store.DeployEnd{ExitCode: &oomCode, OOMKilled: true}}},
		{row: store.ServiceEventRow{Key: "dep-pre:timeout", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-1", Status: store.DeployPreDeployFailed, PreDeployEnd: store.DeployEnd{TimedOutSeconds: 1800}}},
		// w33/m750: Initial Deploy Hook Started/Ended carry Render's required
		// details.deployId with zero missing or extra fields.
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeInitialDeployHookStarted, DeployID: "dep-1"}},
		{row: store.ServiceEventRow{Key: "hook:ok", Source: store.EventSourceFact, FactType: TypeInitialDeployHookEnded, DeployID: "dep-1", FactStatus: store.EventStatusSucceeded}},
		{row: store.ServiceEventRow{Key: "hook:fail", Source: store.EventSourceFact, FactType: TypeInitialDeployHookEnded, DeployID: "dep-1", FactStatus: store.EventStatusFailed}},
		{row: store.ServiceEventRow{Key: "job:job-0123456789abcdefghij:run_ended", Source: store.EventSourceFact, FactType: TypeJobRunEnded, FactStatus: store.EventStatusSucceeded}},
		// w38/m1052: failed job_run_ended emits Render's structured FailureReason
		// (nonZeroExit, oomKilled.memoryLimit, evicted/evictionReason, 30-day timeout)
		// while legacy failed facts without a recorded cause omit reason.
		{row: store.ServiceEventRow{Key: "job:job-0123456789abcdefghij:run_ended", Source: store.EventSourceFact, FactType: TypeJobRunEnded, FactStatus: store.EventStatusFailed}},
		{row: store.ServiceEventRow{Key: "job:job-0123456789abcdefghij:run_ended", Source: store.EventSourceFact, FactType: TypeJobRunEnded, FactStatus: store.EventStatusFailed, ReasonCode: store.EventReasonNonZeroExit, FactExitCode: &three}},
		{row: store.ServiceEventRow{Key: "job:job-0123456789abcdefghij:run_ended", Source: store.EventSourceFact, FactType: TypeJobRunEnded, FactStatus: store.EventStatusFailed, ReasonCode: store.EventReasonOOMKilled, FactExitCode: &oomCode, FactMemoryLimit: "2Gi"}},
		{row: store.ServiceEventRow{Key: "job:job-0123456789abcdefghij:run_ended", Source: store.EventSourceFact, FactType: TypeJobRunEnded, FactStatus: store.EventStatusFailed, ReasonCode: store.EventReasonEvicted, JobEvictionReason: "Size of ephemeral filesystem exceeded the limit of 1GB."}},
		{row: store.ServiceEventRow{Key: "job:job-0123456789abcdefghij:run_ended", Source: store.EventSourceFact, FactType: TypeJobRunEnded, FactStatus: store.EventStatusFailed, ReasonCode: store.EventReasonTimedOut}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeCronJobRunStarted, FactRunID: "crn-0123456789abcdefghij"}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeCronJobRunEnded, FactRunID: "crn-0123456789abcdefghij", FactStatus: store.EventStatusFailed, ReasonCode: store.EventReasonEvicted}},
		// w22/m848: an OOM-killed cron run emits its recorded container memory limit.
		{row: store.ServiceEventRow{Key: "cron:oom", Source: store.EventSourceFact, FactType: TypeCronJobRunEnded, FactRunID: "crn-0123456789abcdefghij", FactStatus: store.EventStatusFailed, ReasonCode: store.EventReasonOOMKilled, FactMemoryLimit: "2Gi"}},
		// w35/m932: a pull-failed cron run emits cron_job_run_ended (unsuccessful, no FailureReason) and a sibling image_pull_failed event.
		{row: store.ServiceEventRow{Key: "cron:pull-ended", Source: store.EventSourceFact, FactType: TypeCronJobRunEnded, FactRunID: "crn-0123456789abcdefghij", FactStatus: store.EventStatusFailed, ReasonCode: store.EventReasonImagePullBackoff}},
		{row: store.ServiceEventRow{Key: "cron:pull-failed", Source: store.EventSourceFact, FactType: TypeImagePullFailed, FactRunID: "crn-0123456789abcdefghij", Image: "docker.io/acme/job:gone", ImagePullMessage: "the image docker.io/acme/job:gone was not found in its registry", ReasonCode: store.EventReasonImagePullBackoff}},
		// w4/631: a user-canceled run names its user.
		{row: store.ServiceEventRow{Key: "cron:canceled", Source: store.EventSourceFact, FactType: TypeCronJobRunEnded, FactRunID: "crn-0123456789abcdefghij", FactStatus: store.EventStatusCanceled, Caller: "usr-1"}, missing: []string{"user/email"}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeServerFailed, InstanceID: instance, ReasonCode: store.EventReasonReadinessFailed}},
		// w8/m158: a running service's process that crashed, was killed for
		// memory or ended on its own, each with the instance that failed.
		{row: store.ServiceEventRow{Key: "exit:crash", Source: store.EventSourceFact, FactType: TypeServerFailed, InstanceID: instance, ReasonCode: store.EventReasonNonZeroExit, FactExitCode: &three}},
		{row: store.ServiceEventRow{Key: "exit:oom", Source: store.EventSourceFact, FactType: TypeServerFailed, InstanceID: instance, ReasonCode: store.EventReasonOOMKilled}},
		{row: store.ServiceEventRow{Key: "exit:early", Source: store.EventSourceFact, FactType: TypeServerFailed, InstanceID: instance, ReasonCode: store.EventReasonEarlyExit}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeServerAvailable, InstanceID: instance}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeImagePullFailed, Image: "docker.io/library/nginx:1", ReasonCode: store.EventReasonImagePullBackoff}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeArtifactFetchFailed, DeployID: "dep-1", ArtifactBuildID: "bld-0123456789abcdefghij", ArtifactMessage: "image pull failed: manifest unknown", ReasonCode: store.EventReasonImagePullBackoff}},
		{row: store.ServiceEventRow{Key: "aud-link:", Source: store.EventSourceAudit, Verb: core.AuditVerbLinkBuildSource, AuditChanges: store.AuditChanges{BuildSourceTo: new("bds-0123456789abcdefghij")}}},
		{row: store.ServiceEventRow{Key: "aud-relink:", Source: store.EventSourceAudit, Verb: core.AuditVerbLinkBuildSource, AuditChanges: store.AuditChanges{BuildSourceFrom: new("bds-0123456789abcdefghij"), BuildSourceTo: new("bds-abcdefghij0123456789")}}},
		{row: store.ServiceEventRow{Key: "aud-unlink:", Source: store.EventSourceAudit, Verb: core.AuditVerbLinkBuildSource, AuditChanges: store.AuditChanges{BuildSourceFrom: new("bds-0123456789abcdefghij")}}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeCommitIgnored, CommitID: "abc123", CommitURL: "https://github.com/o/r/commit/abc123", ReasonCode: store.EventReasonSkipPhrase}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeBranchDeleted, BranchFrom: "feature"}, missing: []string{"newBranch"}},
		{row: store.ServiceEventRow{Key: "as:legacy", Source: store.EventSourceFact, FactType: TypeAutoscalingStarted, FromCount: &two, ToCount: &three}},
		// w33/m752: autoscaling_started with CPU-only, memory-only, and combined
		// (including 0% CPU) utilization telemetry validates cleanly against
		// Render's Autoscaling Started schema; autoscaling_ended omits all four.
		{row: store.ServiceEventRow{Key: "as:cpu", Source: store.EventSourceFact, FactType: TypeAutoscalingStarted, FromCount: &two, ToCount: &three, CurrentCPU: new(int32(90)), TargetCPU: new(int32(70))}},
		{row: store.ServiceEventRow{Key: "as:mem", Source: store.EventSourceFact, FactType: TypeAutoscalingStarted, FromCount: &two, ToCount: &three, CurrentMemory: new(int32(82)), TargetMemory: new(int32(60))}},
		{row: store.ServiceEventRow{Key: "as:both", Source: store.EventSourceFact, FactType: TypeAutoscalingStarted, FromCount: &three, ToCount: &one, CurrentCPU: new(int32(0)), TargetCPU: new(int32(70)), CurrentMemory: new(int32(82)), TargetMemory: new(int32(60))}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeAutoscalingEnded, FromCount: &three, ToCount: &two, CurrentCPU: new(int32(90)), TargetCPU: new(int32(70))}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeZeroDowntimeRedeployStarted, ReasonCode: store.EventReasonNodeReplacement}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypeZeroDowntimeRedeployEnded}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.Suspend", Caller: "usr-1"}, missing: []string{"suspendedByUser/email"}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.Resume", Caller: "usr-1"}, missing: []string{"resumedByUser/email"}},
		// w37/028: a resume of a crash loop's hold alone is that hold's lift.
		{row: store.ServiceEventRow{Key: "aud-crash:", Source: store.EventSourceAudit, Verb: "apps.Resume", Caller: "usr-1", AuditChanges: store.AuditChanges{SuspenderActor: new(core.SuspenderCrashLoop)}}, missing: []string{"resumedByUser/email"}},
		// w5/m776: a platform hold's suspender, its kind as the actor.
		{row: store.ServiceEventRow{Key: "suspender:billing", Source: store.EventSourceFact, FactType: TypeSuspenderAdded, ReasonCode: core.SuspenderBilling}},
		{row: store.ServiceEventRow{Key: "suspender:crash", Source: store.EventSourceFact, FactType: TypeSuspenderRemoved, ReasonCode: core.SuspenderCrashLoop}},
		// w5/203: the user's hold a resume deploy that did not go live keeps.
		{row: store.ServiceEventRow{Key: "suspender:user", Source: store.EventSourceFact, FactType: TypeSuspenderAdded, ReasonCode: core.SuspenderUser}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: core.AuditVerbDeploysRestart, Caller: "usr-1"}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.SetPlan", PlanFrom: new("starter"), PlanTo: new("standard")}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.Scale", InstanceCountFrom: &two, InstanceCountTo: &three}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.SetAutoscaling", AutoscalingMinTo: &two, AutoscalingMaxTo: &three, AuditChanges: store.AuditChanges{AutoscalingCPUTo: &sixty}}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.SetAutoscaling", AutoscalingMinFrom: &two, AutoscalingMaxFrom: &three, AutoscalingMinTo: &two, AutoscalingMaxTo: &three, AuditChanges: store.AuditChanges{AutoscalingMemoryFrom: &sixty, AutoscalingCPUTo: &sixty}}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.DeleteAutoscaling", AutoscalingMinFrom: &two, AutoscalingMaxFrom: &three, AuditChanges: store.AuditChanges{AutoscalingCPUFrom: &sixty}}},
		// A row recorded before the targets were (w4/m335).
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.SetAutoscaling", AutoscalingMinTo: &two, AutoscalingMaxTo: &three}, missing: []string{"toConfig/criteria"}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.SetAutoDeploy", AutoDeployEnabled: new(true), AuditChanges: store.AuditChanges{AutoDeployTrigger: new("checksPass")}}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.SetAutoDeploy", AutoDeployEnabled: new(false), AuditChanges: store.AuditChanges{AutoDeployTrigger: new("commit"), AutoDeployReason: new("rollback")}}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.SetMaintenanceMode", AuditChanges: store.AuditChanges{MaintenanceModeTo: new(false)}}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.SetMaintenanceModeURI", AuditChanges: store.AuditChanges{MaintenanceURIFrom: new("https://status.example.com"), MaintenanceURITo: new("")}}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.AddDisk", Caller: "usr-1", DiskID: &disk, DiskSizeGB: &two}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.UpdateDisk", Caller: "usr-1", DiskID: &disk, DiskSizeGB: &three, AuditChanges: store.AuditChanges{DiskSizeFromGB: &two}}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.DeleteDisk", Caller: "usr-1", DiskID: &disk}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: "apps.RestoreDiskSnapshot", Caller: "usr-1", DiskID: &disk, AuditChanges: store.AuditChanges{DiskSnapshotCreatedAt: &at}}},
		// w4/m379: the Postgres and Key Value members. The user's email is
		// resolved at read time, which this projection-only test does not do.
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresCreated, Caller: "usr-1"}, missing: []string{"user/email"}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresRestarted}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresPoolerChanged, ConnectionPoolEnabled: new(true)}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresDiskSizeChanged, DiskSizeGB: &sixty, AuditChanges: store.AuditChanges{DiskSizeFromGB: &three}}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresHAChanged, HighAvailabilityEnabled: new(false), Caller: "usr-1"}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresBackupStarted, Caller: "usr-1"}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypePostgresBackupCompleted, Caller: "usr-1", RuntimeSeconds: &sixty}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypePostgresBackupFailed, Caller: "usr-1", RuntimeSeconds: &sixty, ReasonCode: store.EventReasonTimedOut}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypePostgresPITRCheckpointCompleted, RuntimeSeconds: &sixty}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypePostgresPITRCheckpointFailed, RuntimeSeconds: &sixty}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresReadReplicasChanged, AuditChanges: store.AuditChanges{ReadReplicasFrom: &two, ReadReplicasTo: &three}}},
		{row: store.ServiceEventRow{Key: "pg-unavail:readiness", Source: store.EventSourceFact, FactType: TypePostgresUnavailable, ReasonCode: store.EventReasonReadinessFailed}},
		{row: store.ServiceEventRow{Key: "pg-unavail:oom", Source: store.EventSourceFact, FactType: TypePostgresUnavailable, ReasonCode: store.EventReasonOOMKilled}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypePostgresUpgradeStarted, VersionFrom: "16", VersionTo: "17"}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypePostgresUpgradeSucceeded, VersionFrom: "16", VersionTo: "17"}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypePostgresUpgradeFailed, VersionFrom: "16", VersionTo: "17"}},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: TypePostgresReadReplicaStale}},
		{row: store.ServiceEventRow{Source: store.EventSourceAudit, Verb: core.AuditVerbKeyValueConfigChanged, PersistenceMode: new("off")}},
	} {
		tc.row.Key, tc.row.At = cmp.Or(tc.row.Key, fmt.Sprintf("k:%s:%s:%s", tc.row.Source, tc.row.FactType, tc.row.Verb)), at
		event := toRenderEvent(view(tc.row, "srv-0123456789abcdefghij"))
		t.Run(event.Type, func(t *testing.T) {
			body, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			for _, field := range tc.missing {
				want = append(want, rendertest.MissingEventDetail(event.Type, field))
			}
			// The type itself is not this test's subject: Render documents
			// members for suspender_added/_removed but leaves both out of its
			// type enum, and that violation is the Allowlist's event/type entry.
			got := slices.DeleteFunc(rendertest.Validate(route, http.StatusOK, http.Header{"Content-Type": {"application/json"}}, body),
				func(v string) bool { return strings.HasPrefix(v, "/type: ") })
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("%s details %s\n got violations %q\nwant %q", event.Type, body, got, want)
			}
			var read struct {
				Details map[string]any `json:"details"`
			}
			if err := json.Unmarshal(body, &read); err != nil {
				t.Fatal(err)
			}
			for key, value := range tc.want {
				if got, ok := read.Details[key]; !ok || got != value {
					t.Errorf("%s details.%s = %v (present %v), want %q", event.Type, key, got, ok, value)
				}
			}
		})
	}
}

// TestChangeEventDetailsCarryTheRecordedFacts pins w3/m317's projection: the
// disk, maintenance-mode and auto-deploy facts land on Render's keys with their
// recorded values, and a row recorded before they were kept carries none of
// those keys rather than an invented zero.
func TestChangeEventDetailsCarryTheRecordedFacts(t *testing.T) {
	ten, twenty := int32(10), int32(20)
	disk := "dsk-0123456789abcdefghij"
	for _, tc := range []struct {
		row  store.ServiceEventRow
		want map[string]any
	}{
		{store.ServiceEventRow{Verb: "apps.AddDisk", DiskID: &disk, DiskSizeGB: &ten}, map[string]any{"diskId": disk, "sizeGB": 10.0}},
		{store.ServiceEventRow{Verb: "apps.UpdateDisk", DiskID: &disk, DiskSizeGB: &twenty, AuditChanges: store.AuditChanges{DiskSizeFromGB: &ten}}, map[string]any{"diskId": disk, "fromSizeGB": 10.0, "toSizeGB": 20.0}},
		{store.ServiceEventRow{Verb: "apps.DeleteDisk", DiskID: &disk, DiskSizeGB: &ten}, map[string]any{"diskId": disk}},
		{store.ServiceEventRow{Verb: "apps.SetMaintenanceMode", AuditChanges: store.AuditChanges{MaintenanceModeTo: new(true)}}, map[string]any{"enabled": true}},
		{store.ServiceEventRow{Verb: "apps.SetMaintenanceModeURI", AuditChanges: store.AuditChanges{MaintenanceURIFrom: new(""), MaintenanceURITo: new("https://status.example.com")}}, map[string]any{"fromURI": "", "toURI": "https://status.example.com"}},
		{store.ServiceEventRow{Verb: "apps.SetAutoDeploy", AutoDeployEnabled: new(false), AuditChanges: store.AuditChanges{AutoDeployTrigger: new("checksPass"), AutoDeployReason: new("setting_change")}}, map[string]any{"reason": "setting_change", "fromTrigger": "checksPass"}},
		{store.ServiceEventRow{Verb: "apps.SetAutoDeploy", AutoDeployEnabled: new(true), AuditChanges: store.AuditChanges{AutoDeployTrigger: new("commit")}}, map[string]any{"newTrigger": "commit"}},
		// Rows recorded before w3/m317.
		{store.ServiceEventRow{Verb: "apps.AddDisk"}, map[string]any{}},
		{store.ServiceEventRow{Verb: "apps.UpdateDisk"}, map[string]any{}},
		{store.ServiceEventRow{Verb: "apps.SetMaintenanceMode"}, map[string]any{}},
		{store.ServiceEventRow{Verb: "apps.SetMaintenanceModeURI"}, map[string]any{}},
		{store.ServiceEventRow{Verb: "apps.SetAutoDeploy", AutoDeployEnabled: new(false)}, map[string]any{}},
	} {
		tc.row.Source, tc.row.Key = store.EventSourceAudit, "aud-1:"
		event := toRenderEvent(view(tc.row, "srv-0123456789abcdefghij"))
		body, err := json.Marshal(event.Details)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(got, tc.want) {
			t.Errorf("%s (%s) details = %s, want %v", event.Type, tc.row.Verb, body, tc.want)
		}
	}
}

// TestAutoscalingEventDetailsCarryTheTargets pins w4/m335: each side of
// autoscaling_config_changed is Render's autoscaling config, its criteria the
// recorded CPU and memory targets, so a change to a target alone shows on both
// sides. A disable keeps the config turned off, as Render's does; a side with
// no config reads as GET …/autoscaling does without autoscaling; and a row
// recorded before the targets were carries no criteria.
func TestAutoscalingEventDetailsCarryTheTargets(t *testing.T) {
	one, three, sixty, seventy := int32(1), int32(3), int32(60), int32(70)
	const off = `{"enabled":false,"min":0,"max":0,"criteria":{"cpu":{"enabled":false,"percentage":0},"memory":{"enabled":false,"percentage":0}}}`
	for _, tc := range []struct {
		name string
		row  store.ServiceEventRow
		want string
	}{
		{"a target change", store.ServiceEventRow{Verb: "apps.SetAutoscaling", AutoscalingMinFrom: &one, AutoscalingMaxFrom: &three, AutoscalingMinTo: &one, AutoscalingMaxTo: &three,
			AuditChanges: store.AuditChanges{AutoscalingCPUFrom: &seventy, AutoscalingCPUTo: &sixty, AutoscalingMemoryTo: &seventy}},
			`{"fromConfig":{"enabled":true,"min":1,"max":3,"criteria":{"cpu":{"enabled":true,"percentage":70},"memory":{"enabled":false,"percentage":0}}},` +
				`"toConfig":{"enabled":true,"min":1,"max":3,"criteria":{"cpu":{"enabled":true,"percentage":60},"memory":{"enabled":true,"percentage":70}}}}`},
		{"disabling", store.ServiceEventRow{Verb: "apps.DeleteAutoscaling", AutoscalingMinFrom: &one, AutoscalingMaxFrom: &three, AuditChanges: store.AuditChanges{AutoscalingMemoryFrom: &sixty}},
			`{"fromConfig":{"enabled":true,"min":1,"max":3,"criteria":{"cpu":{"enabled":false,"percentage":0},"memory":{"enabled":true,"percentage":60}}},` +
				`"toConfig":{"enabled":false,"min":1,"max":3,"criteria":{"cpu":{"enabled":false,"percentage":0},"memory":{"enabled":true,"percentage":60}}}}`},
		{"enabling the settings a disable kept (w4/597)", store.ServiceEventRow{Verb: "apps.SetAutoscaling", AutoscalingMinFrom: &one, AutoscalingMaxFrom: &three, AutoscalingMinTo: &one, AutoscalingMaxTo: &three,
			AuditChanges: store.AuditChanges{AutoscalingEnabledFrom: new(false), AutoscalingCPUFrom: &sixty, AutoscalingCPUTo: &sixty}},
			`{"fromConfig":{"enabled":false,"min":1,"max":3,"criteria":{"cpu":{"enabled":true,"percentage":60},"memory":{"enabled":false,"percentage":0}}},` +
				`"toConfig":{"enabled":true,"min":1,"max":3,"criteria":{"cpu":{"enabled":true,"percentage":60},"memory":{"enabled":false,"percentage":0}}}}`},
		{"recorded before the targets", store.ServiceEventRow{Verb: "apps.SetAutoscaling", AutoscalingMinTo: &one, AutoscalingMaxTo: &three},
			`{"fromConfig":` + off + `,"toConfig":{"enabled":true,"min":1,"max":3}}`},
	} {
		tc.row.Source, tc.row.Key = store.EventSourceAudit, "aud-1:"
		event := toRenderEvent(view(tc.row, "srv-0123456789abcdefghij"))
		body, err := json.Marshal(event.Details)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != tc.want {
			t.Errorf("%s: details %s\nwant %s", tc.name, body, tc.want)
		}
	}
}

// TestRenameAndDomainEventDetailsNameThem pins w4/m337: a rename sends both
// names as from/to, a custom-domain event its hostname, and a row recorded
// before either keeps empty details.
func TestRenameAndDomainEventDetailsNameThem(t *testing.T) {
	for _, tc := range []struct {
		row  store.ServiceEventRow
		want string
	}{
		{store.ServiceEventRow{Verb: "apps.SetDisplayName", AuditChanges: store.AuditChanges{DisplayNameFrom: new("api"), DisplayNameTo: new("Checkout API")}}, `{"from":"api","to":"Checkout API"}`},
		{store.ServiceEventRow{Verb: "apps.SetDisplayName"}, `{}`},
		{store.ServiceEventRow{Verb: "apps.AddDomain", AuditChanges: store.AuditChanges{Domain: new("app.example.com")}}, `{"domain":"app.example.com"}`},
		{store.ServiceEventRow{Verb: "apps.VerifyDomain", AuditChanges: store.AuditChanges{Domain: new("app.example.com")}}, `{"domain":"app.example.com"}`},
		{store.ServiceEventRow{Verb: "apps.DeleteDomain", AuditChanges: store.AuditChanges{Domain: new("app.example.com")}}, `{"domain":"app.example.com"}`},
		{store.ServiceEventRow{Verb: "apps.DeleteDomain"}, `{}`},
	} {
		tc.row.Source, tc.row.Key = store.EventSourceAudit, "aud-1:"
		event := toRenderEvent(view(tc.row, "srv-0123456789abcdefghij"))
		body, err := json.Marshal(event.Details)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != tc.want {
			t.Errorf("%s (%s): details %s, want %s", event.Type, tc.row.Verb, body, tc.want)
		}
	}
}

// TestAutoscalingStartedDetailsEmitUtilizationTelemetry pins w33/m752's JSON
// wire projection: evaluated CPU/memory fields serialize as integers (including
// explicit 0%), omitted dimensions and pre-migration rows stay absent, and
// autoscaling_ended never emits utilization keys.
func TestAutoscalingStartedDetailsEmitUtilizationTelemetry(t *testing.T) {
	one, two, three := int32(1), int32(2), int32(3)
	for _, tc := range []struct {
		name string
		row  store.ServiceEventRow
		want string
	}{
		{
			name: "cpu only",
			row:  store.ServiceEventRow{FactType: TypeAutoscalingStarted, FromCount: &one, ToCount: &two, CurrentCPU: new(int32(90)), TargetCPU: new(int32(70))},
			want: `{"fromInstances":1,"toInstances":2,"currentCPU":90,"targetCPU":70}`,
		},
		{
			name: "memory only",
			row:  store.ServiceEventRow{FactType: TypeAutoscalingStarted, FromCount: &one, ToCount: &two, CurrentMemory: new(int32(82)), TargetMemory: new(int32(60))},
			want: `{"fromInstances":1,"toInstances":2,"currentMemory":82,"targetMemory":60}`,
		},
		{
			name: "combined with zero cpu",
			row:  store.ServiceEventRow{FactType: TypeAutoscalingStarted, FromCount: &three, ToCount: &one, CurrentCPU: new(int32(0)), TargetCPU: new(int32(70)), CurrentMemory: new(int32(18)), TargetMemory: new(int32(80))},
			want: `{"fromInstances":3,"toInstances":1,"currentCPU":0,"targetCPU":70,"currentMemory":18,"targetMemory":80}`,
		},
		{
			name: "legacy started without metrics",
			row:  store.ServiceEventRow{FactType: TypeAutoscalingStarted, FromCount: &two, ToCount: &three},
			want: `{"fromInstances":2,"toInstances":3}`,
		},
		{
			name: "ended strips metrics",
			row:  store.ServiceEventRow{FactType: TypeAutoscalingEnded, FromCount: &two, ToCount: &three, CurrentCPU: new(int32(90)), TargetCPU: new(int32(70)), CurrentMemory: new(int32(82)), TargetMemory: new(int32(60))},
			want: `{"fromInstances":2,"toInstances":3}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.row.Source, tc.row.Key = store.EventSourceFact, "fact:as:"+tc.name
			event := toRenderEvent(view(tc.row, "srv-0123456789abcdefghij"))
			body, err := json.Marshal(event.Details)
			if err != nil {
				t.Fatal(err)
			}
			if string(body) != tc.want {
				t.Errorf("details = %s, want %s", body, tc.want)
			}
		})
	}
}

// w37/034: deriveAutoscalingReason maps utilization snapshots to Render's
// GraphQL AutoscalingReason on both autoscaling_started and autoscaling_ended,
// while leaving REST/MCP autoscaling_ended strictly {fromInstances,toInstances}.
func TestDeriveAutoscalingReason(t *testing.T) {
	one, two, three := int32(1), int32(2), int32(3)
	for _, tc := range []struct {
		name          string
		from, to      *int32
		currentCPU    *int32
		targetCPU     *int32
		currentMemory *int32
		targetMemory  *int32
		want          *AutoscalingReason
	}{
		{
			name: "cpu above target", from: &one, to: &three,
			currentCPU: new(int32(92)), targetCPU: new(int32(80)),
			want: &AutoscalingReason{Direction: AutoscalingDirectionAboveTarget, Resource: AutoscalingResourceCPU},
		},
		{
			name: "memory above target", from: &one, to: &two,
			currentMemory: new(int32(88)), targetMemory: new(int32(75)),
			want: &AutoscalingReason{Direction: AutoscalingDirectionAboveTarget, Resource: AutoscalingResourceMemory},
		},
		{
			name: "both above target higher cpu ratio wins", from: &one, to: &three,
			currentCPU: new(int32(85)), targetCPU: new(int32(70)),
			currentMemory: new(int32(92)), targetMemory: new(int32(80)),
			want: &AutoscalingReason{Direction: AutoscalingDirectionAboveTarget, Resource: AutoscalingResourceCPU},
		},
		{
			name: "both above target higher memory ratio wins despite equal diff", from: &one, to: &three,
			currentCPU: new(int32(95)), targetCPU: new(int32(80)),
			currentMemory: new(int32(45)), targetMemory: new(int32(30)),
			want: &AutoscalingReason{Direction: AutoscalingDirectionAboveTarget, Resource: AutoscalingResourceMemory},
		},
		{
			name: "both above target exact ratio tie prefers cpu", from: &one, to: &three,
			currentCPU: new(int32(100)), targetCPU: new(int32(50)),
			currentMemory: new(int32(80)), targetMemory: new(int32(40)),
			want: &AutoscalingReason{Direction: AutoscalingDirectionAboveTarget, Resource: AutoscalingResourceCPU},
		},
		{
			name: "scale down all metrics below target including zero", from: &three, to: &one,
			currentCPU: new(int32(0)), targetCPU: new(int32(70)),
			currentMemory: new(int32(18)), targetMemory: new(int32(80)),
			want: &AutoscalingReason{Direction: AutoscalingDirectionBelowTarget, Resource: AutoscalingResourceAllMetrics},
		},
		{
			name: "scale down single dimension below target", from: &three, to: &two,
			currentCPU: new(int32(0)), targetCPU: new(int32(70)),
			want: &AutoscalingReason{Direction: AutoscalingDirectionBelowTarget, Resource: AutoscalingResourceAllMetrics},
		},
		{
			name: "scale down contradictory above target yields nil", from: &three, to: &one,
			currentCPU: new(int32(90)), targetCPU: new(int32(70)),
			want: nil,
		},
		{
			name: "scale up without above target utilization yields nil", from: &one, to: &two,
			currentCPU: new(int32(50)), targetCPU: new(int32(70)),
			want: nil,
		},
		{
			name: "bounds-only or legacy nil metrics yields nil", from: &one, to: &three,
			want: nil,
		},
		{
			name: "partial cpu pair yields nil", from: &one, to: &three,
			currentCPU: new(int32(90)),
			want:       nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, factType := range []string{TypeAutoscalingStarted, TypeAutoscalingEnded} {
				row := store.ServiceEventRow{
					Source: store.EventSourceFact, Key: "fact:as:" + factType + ":" + tc.name,
					FactType: factType, FromCount: tc.from, ToCount: tc.to,
					CurrentCPU: tc.currentCPU, TargetCPU: tc.targetCPU,
					CurrentMemory: tc.currentMemory, TargetMemory: tc.targetMemory,
				}
				ev := view(row, "srv-0123456789abcdefghij")
				got := ev.Details.AutoscalingReason
				if tc.want == nil {
					if got != nil {
						t.Errorf("%s: AutoscalingReason = %+v, want nil", factType, got)
					}
				} else if got == nil || *got != *tc.want {
					t.Errorf("%s: AutoscalingReason = %+v, want %+v", factType, got, tc.want)
				}
				if factType == TypeAutoscalingEnded {
					if ev.Details.CurrentCPU != nil || ev.Details.TargetCPU != nil ||
						ev.Details.CurrentMemory != nil || ev.Details.TargetMemory != nil {
						t.Errorf("autoscaling_ended leaked utilization fields onto Details: %+v", ev.Details)
					}
				}
			}
		})
	}
}
