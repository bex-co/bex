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

package jobs

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type recordingFactWriter struct{ facts []store.ServiceEventFact }

func (w *recordingFactWriter) InsertServiceEventFact(_ context.Context, f store.ServiceEventFact) (bool, error) {
	for _, existing := range w.facts {
		if existing.SourceKey == f.SourceKey {
			return false, nil // idempotent, like the real store's ON CONFLICT DO NOTHING
		}
	}
	w.facts = append(w.facts, f)
	return true, nil
}

// TestRecordJobRunEnded proves job_run_ended (w7/m66, w38/m1052) fires for a
// job that ended (succeeded, failed or canceled), populates structured failure
// metadata only for failed jobs with observed pod/deadline reasons, and emits
// nothing for still-running or pending jobs.
func TestRecordJobRunEnded(t *testing.T) {
	finished := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name           string
		status         string
		appJob         *appv1alpha1.AppJob
		want           string // expected fact status, or "" for no fact
		wantReasonCode string
		wantExitCode   *int32
		wantMemory     string
		wantMessage    string
	}{
		{
			name:   "succeeded omits failure metadata even if AppJob carries fields",
			status: store.JobSucceeded,
			appJob: &appv1alpha1.AppJob{Status: appv1alpha1.AppJobStatus{
				Reason: appv1alpha1.CronRunReasonOOMKilled, ExitCode: new(int32(137)), MemoryLimit: "512Mi",
			}},
			want: store.EventStatusSucceeded,
		},
		{
			name:   "canceled omits failure metadata",
			status: store.JobCanceled,
			appJob: &appv1alpha1.AppJob{Status: appv1alpha1.AppJobStatus{
				Reason: appv1alpha1.AppJobReasonCanceled, ExitCode: new(int32(143)),
			}},
			want: store.EventStatusCanceled,
		},
		{
			name:   "failed without AppJob emits bare failed fact",
			status: store.JobFailed,
			want:   store.EventStatusFailed,
		},
		{
			name:   "failed non-zero exit",
			status: store.JobFailed,
			appJob: &appv1alpha1.AppJob{Status: appv1alpha1.AppJobStatus{
				Phase:    appv1alpha1.AppJobFailed,
				Reason:   appv1alpha1.CronRunReasonNonZeroExit,
				ExitCode: new(int32(42)),
			}},
			want:           store.EventStatusFailed,
			wantReasonCode: store.EventReasonNonZeroExit,
			wantExitCode:   new(int32(42)),
		},
		{
			name:   "failed OOMKilled with memory limit",
			status: store.JobFailed,
			appJob: &appv1alpha1.AppJob{Status: appv1alpha1.AppJobStatus{
				Phase:       appv1alpha1.AppJobFailed,
				Reason:      appv1alpha1.CronRunReasonOOMKilled,
				ExitCode:    new(int32(137)),
				MemoryLimit: "2Gi",
			}},
			want:           store.EventStatusFailed,
			wantReasonCode: store.EventReasonOOMKilled,
			wantExitCode:   new(int32(137)),
			wantMemory:     "2Gi",
		},
		{
			name:   "failed evicted with kubelet ephemeral-storage message is sanitized",
			status: store.JobFailed,
			appJob: &appv1alpha1.AppJob{Status: appv1alpha1.AppJobStatus{
				Phase:          appv1alpha1.AppJobFailed,
				Reason:         appv1alpha1.CronRunReasonEvicted,
				ExitCode:       new(int32(137)),
				EvictionReason: "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi.",
			}},
			want:           store.EventStatusFailed,
			wantReasonCode: store.EventReasonEvicted,
			wantMessage:    "Size of ephemeral filesystem exceeded the limit of 1GB.",
		},
		{
			name:   "failed evicted with node pressure strips node figures",
			status: store.JobFailed,
			appJob: &appv1alpha1.AppJob{Status: appv1alpha1.AppJobStatus{
				Phase:          appv1alpha1.AppJobFailed,
				Reason:         appv1alpha1.CronRunReasonEvicted,
				EvictionReason: "The node was low on resource: memory. Threshold quantity: 100Mi, available: 80Mi.",
			}},
			want:           store.EventStatusFailed,
			wantReasonCode: store.EventReasonEvicted,
			wantMessage:    "The machine running the instance ran low on memory.",
		},
		{
			name:   "failed evicted without kubelet message keeps empty message",
			status: store.JobFailed,
			appJob: &appv1alpha1.AppJob{Status: appv1alpha1.AppJobStatus{
				Phase:  appv1alpha1.AppJobFailed,
				Reason: appv1alpha1.CronRunReasonEvicted,
			}},
			want:           store.EventStatusFailed,
			wantReasonCode: store.EventReasonEvicted,
		},
		{
			name:   "failed 30-day deadline exceeded",
			status: store.JobFailed,
			appJob: &appv1alpha1.AppJob{Status: appv1alpha1.AppJobStatus{
				Phase:  appv1alpha1.AppJobFailed,
				Reason: appv1alpha1.CronRunReasonDeadlineExceeded,
			}},
			want:           store.EventStatusFailed,
			wantReasonCode: store.EventReasonTimedOut,
		},
		{
			name:   "failed image pull",
			status: store.JobFailed,
			appJob: &appv1alpha1.AppJob{Status: appv1alpha1.AppJobStatus{
				Phase:  appv1alpha1.AppJobFailed,
				Reason: appv1alpha1.AppJobReasonImagePullFailed,
			}},
			want:           store.EventStatusFailed,
			wantReasonCode: store.EventReasonImagePullBackoff,
		},
		{
			name:   "failed unmapped reason leaves reason_code empty",
			status: store.JobFailed,
			appJob: &appv1alpha1.AppJob{Status: appv1alpha1.AppJobStatus{
				Phase:  appv1alpha1.AppJobFailed,
				Reason: appv1alpha1.AppJobReasonConfigUnavailable,
			}},
			want: store.EventStatusFailed,
		},
		{name: "running emits nothing", status: store.JobRunning},
		{name: "pending emits nothing", status: store.JobPending},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			writer := &recordingFactWriter{}
			svc := &Service{Base: &core.Base{}, EventFacts: writer}
			svc.recordJobRunEnded(context.Background(), "srv-1",
				store.Job{ID: "job-1", Status: c.status, FinishedAt: &finished}, c.appJob)
			if c.want == "" {
				if len(writer.facts) != 0 {
					t.Fatalf("status %q recorded %d facts, want 0", c.status, len(writer.facts))
				}
				return
			}
			if len(writer.facts) != 1 {
				t.Fatalf("status %q recorded %d facts, want 1", c.status, len(writer.facts))
			}
			f := writer.facts[0]
			if f.Type != store.EventFactJobRunEnded || f.Status != c.want ||
				f.SourceKey != "job:job-1:run_ended" || f.AppID != "srv-1" || !f.At.Equal(finished) {
				t.Fatalf("job_run_ended fact = %+v", f)
			}
			if f.ReasonCode != c.wantReasonCode || f.MemoryLimit != c.wantMemory || f.Message != c.wantMessage {
				t.Fatalf("failure details = reason:%q mem:%q msg:%q, want %q %q %q", f.ReasonCode, f.MemoryLimit, f.Message, c.wantReasonCode, c.wantMemory, c.wantMessage)
			}
			if (f.ExitCode == nil) != (c.wantExitCode == nil) || (c.wantExitCode != nil && *f.ExitCode != *c.wantExitCode) {
				t.Fatalf("exitCode = %v, want %v", f.ExitCode, c.wantExitCode)
			}
		})
	}
}

// TestRecordJobRunEndedNoOpWithoutWriterOrApp proves the two degrade paths:
// no EventFacts writer (store off) and a hand-applied service (no app id) both
// no-op silently rather than panic.
func TestRecordJobRunEndedNoOpWithoutWriterOrApp(t *testing.T) {
	// nil EventFacts: no panic, no-op.
	svc := &Service{Base: &core.Base{}}
	svc.recordJobRunEnded(context.Background(), "srv-1", store.Job{ID: "job-1", Status: store.JobSucceeded}, nil)

	// empty appID (hand-applied service, no Postgres row to key a fact on): no fact.
	writer := &recordingFactWriter{}
	svc2 := &Service{Base: &core.Base{}, EventFacts: writer}
	svc2.recordJobRunEnded(context.Background(), "", store.Job{ID: "job-1", Status: store.JobSucceeded}, nil)
	if len(writer.facts) != 0 {
		t.Fatalf("empty appID recorded %d facts, want 0", len(writer.facts))
	}
}

// TestSyncJobRecordsCompletionForCronJobID pins w35/m936: a one-off job on a
// crn- cron job stores the crn- id in ServiceName; syncJob must recognize it
// as a service id so job_run_ended is recorded.
func TestSyncJobRecordsCompletionForCronJobID(t *testing.T) {
	const crnID = "crn-d0ibji4funbc73fd4h30"
	now := time.Date(2026, time.December, 13, 12, 0, 0, 0, time.UTC)
	j := store.Job{
		ID:           "job-c185th5c2rvvnhbfiltg",
		ServiceName:  crnID,
		TenantID:     "tea-a",
		StartCommand: "echo hi",
		Status:       store.JobRunning,
		CreatedAt:    now.Add(-time.Minute),
	}
	st := newMemJobStore(j)
	writer := &recordingFactWriter{}
	svc := &Service{Base: &core.Base{}, Store: st, EventFacts: writer}
	appJob := &appv1alpha1.AppJob{
		ObjectMeta: metav1.ObjectMeta{Name: j.ID, Namespace: "tea-a", Labels: map[string]string{core.LabelWorkspace: "tea-a"}},
		Status:     appv1alpha1.AppJobStatus{Phase: appv1alpha1.AppJobSucceeded, FinishedAt: new(metav1.NewTime(now))},
	}
	svc.syncJob(context.Background(), j, appJob, now)
	if len(writer.facts) != 1 || writer.facts[0].AppID != crnID || writer.facts[0].Type != store.EventFactJobRunEnded {
		t.Fatalf("recorded facts = %+v, want one job_run_ended for %s", writer.facts, crnID)
	}
}
