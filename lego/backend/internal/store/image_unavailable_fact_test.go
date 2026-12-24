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
	"context"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m671: the operator's ImageAvailable condition turning False is one
// image_pull_failed event with no deploy, however many passes see it; a
// recovery and a later outage is a second. The message names the cause and
// says the running instances are unaffected.
func TestAnUnavailableImageIsOneEventPerOutage(t *testing.T) {
	ctx := context.Background()
	rec, st, _ := newTestReconciler(t)
	tenant, err := st.CreateTenant(ctx, "image-check", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web", Image: "ttl.sh/m671:1h", Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	const image = "ttl.sh/m671@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cause := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound, appv1alpha1.DeployReasonParam{Name: "image", Value: image})
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: tenant.ID, Generation: 3},
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseRunning, Image: image, ActiveRevision: "rev-3",
			ImageCheck: &appv1alpha1.ImageCheckStatus{Image: image, Refusals: 1},
		},
	}
	d := DesiredApp{App: row}
	setAvailable := func(status metav1.ConditionStatus, at time.Time) {
		meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionImageAvailable, Status: status, Reason: appv1alpha1.ReasonImageNotFound,
			Message: cause, LastTransitionTime: metav1.NewTime(at),
		})
	}
	unavailable := func() []ServiceEventFact {
		var facts []ServiceEventFact
		for _, f := range st.eventFacts {
			if f.Type == EventFactImagePullFailed {
				facts = append(facts, f)
			}
		}
		return facts
	}

	// Served, or one refusal that has not turned the condition: no event.
	setAvailable(metav1.ConditionTrue, time.Date(2026, 11, 26, 8, 0, 0, 0, time.UTC))
	rec.recordObservations(ctx, d, app, nil)
	if got := unavailable(); len(got) != 0 {
		t.Fatalf("an available image recorded %+v", got)
	}

	first := time.Date(2026, 11, 26, 14, 15, 0, 0, time.UTC)
	setAvailable(metav1.ConditionFalse, first)
	for range 3 {
		rec.recordObservations(ctx, d, app, nil)
	}
	got := unavailable()
	if len(got) != 1 {
		t.Fatalf("one outage seen three times = %d events, want 1", len(got))
	}
	fact := got[0]
	want := cause + ". Running instances are unaffected, but any action that pulls the image again, such as a restart or a scale-up, will fail until the image is reachable again"
	if fact.DeployID != "" || fact.Image != image || fact.Message != want || !fact.At.Equal(first) || !IsImageAvailabilityFact("fact:"+fact.SourceKey) {
		t.Fatalf("event = %+v, want no deploy, image %q, message %q at %s", fact, image, want, first)
	}

	// The operator recovers it, then finds a second outage.
	setAvailable(metav1.ConditionTrue, first.Add(6*time.Hour))
	rec.recordObservations(ctx, d, app, nil)
	second := first.Add(30 * time.Hour)
	setAvailable(metav1.ConditionFalse, second)
	rec.recordObservations(ctx, d, app, nil)
	rec.recordObservations(ctx, d, app, nil)
	if got := unavailable(); len(got) != 2 {
		t.Fatalf("two outages = %d events, want 2", len(got))
	}
}

func TestImageUnavailableFactNeedsAFalseConditionWithACause(t *testing.T) {
	at := metav1.NewTime(time.Date(2026, 11, 26, 14, 15, 0, 0, time.UTC))
	check := &appv1alpha1.ImageCheckStatus{Image: "nginx:1", Refusals: 2}
	for name, c := range map[string]metav1.Condition{
		"true":      {Type: appv1alpha1.ConditionImageAvailable, Status: metav1.ConditionTrue, Message: "served", LastTransitionTime: at},
		"no time":   {Type: appv1alpha1.ConditionImageAvailable, Status: metav1.ConditionFalse, Message: "gone"},
		"no cause":  {Type: appv1alpha1.ConditionImageAvailable, Status: metav1.ConditionFalse, LastTransitionTime: at},
		"elsewhere": {Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, Message: "gone", LastTransitionTime: at},
	} {
		app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{Image: "nginx:1", ImageCheck: check, Conditions: []metav1.Condition{c}}}
		if fact, ok := imageUnavailableFact("srv-1", app); ok {
			t.Errorf("%s: recorded %+v", name, fact)
		}
	}
	// The image named is the one the check read, not one a deploy in flight
	// already serves; a condition without the check's record is not its.
	gone := metav1.Condition{Type: appv1alpha1.ConditionImageAvailable, Status: metav1.ConditionFalse, Message: "gone", LastTransitionTime: at}
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{Image: "nginx:2", ImageCheck: check, Conditions: []metav1.Condition{gone}}}
	if fact, ok := imageUnavailableFact("srv-1", app); !ok || fact.Image != "nginx:1" || !strings.HasPrefix(fact.Message, "gone. ") {
		t.Fatalf("fact = %+v (%v)", fact, ok)
	}
	app.Status.ImageCheck = nil
	if fact, ok := imageUnavailableFact("srv-1", app); ok {
		t.Fatalf("recorded without the check's record: %+v", fact)
	}
	if IsImageAvailabilityFact("fact:deploy:dep-1:image_pull_failed") ||
		IsImageAvailabilityFact("fact:release:srv-1:3:image_pull_failed:1") ||
		IsImageAvailabilityFact("fact:cron:srv-cron:nightly-100:image_pull_failed") {
		t.Fatal("a deploy's or cron run's pull failure reads as the availability check's")
	}
}

// w35/m932: an active image-backed cron job whose image disappears records one
// availability-check image_pull_failed fact (IsImageAvailabilityFact == true),
// and when its run fails its pull it also records cron_job_run_ended
// (image_pull_backoff) plus one run-scoped image_pull_failed fact
// (IsImageAvailabilityFact == false), each deduplicated across re-reconciles.
func TestCronJobUnavailableImageAndPullFailedRunRecordDistinctFacts(t *testing.T) {
	ctx := context.Background()
	rec, st, _ := newTestReconciler(t)
	tenant, err := st.CreateTenant(ctx, "cron-image-check", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	const image = "docker.io/acme/cron@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	row, err := st.CreateApp(ctx, App{
		TenantID: tenant.ID, Name: "nightly", Image: "docker.io/acme/cron:v1",
		Tier: "starter", Type: appv1alpha1.TypeCronJob,
	})
	if err != nil {
		t.Fatal(err)
	}
	cause := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound,
		appv1alpha1.DeployReasonParam{Name: "image", Value: image})
	checkAt := time.Date(2026, 12, 13, 1, 0, 0, 0, time.UTC)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "nightly", Namespace: tenant.ID, Generation: 1},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: "docker.io/acme/cron:v1", Schedule: "*/5 * * * *"},
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseRunning, Image: image, ActiveRevision: "rev-1",
			ImageCheck: &appv1alpha1.ImageCheckStatus{Image: image, Refusals: 2},
			Conditions: []metav1.Condition{{
				Type: appv1alpha1.ConditionImageAvailable, Status: metav1.ConditionFalse,
				Reason: appv1alpha1.ReasonImageNotFound, Message: cause,
				LastTransitionTime: metav1.NewTime(checkAt),
			}},
			Runs: []appv1alpha1.CronRun{{
				Name:           "nightly-29320001",
				StartedAt:      checkAt.Add(5 * time.Minute).Format(time.RFC3339),
				FinishedAt:     checkAt.Add(6*time.Minute + 30*time.Second).Format(time.RFC3339),
				Status:         appv1alpha1.CronRunFailed,
				FailureReason:  appv1alpha1.CronRunReasonImagePullFailed,
				FailureMessage: cause,
				Image:          image,
			}},
		},
	}
	d := DesiredApp{App: row}
	for range 3 {
		rec.recordObservations(ctx, d, app, nil)
	}

	var availFacts, runPullFacts, endedFacts []ServiceEventFact
	for _, f := range st.eventFacts {
		switch f.Type {
		case EventFactImagePullFailed:
			if IsImageAvailabilityFact("fact:" + f.SourceKey) {
				availFacts = append(availFacts, f)
			} else {
				runPullFacts = append(runPullFacts, f)
			}
		case EventFactCronRunEnded:
			endedFacts = append(endedFacts, f)
		}
	}
	if len(availFacts) != 1 || availFacts[0].Image != image {
		t.Fatalf("availability facts = %+v, want 1 for %s", availFacts, image)
	}
	if len(runPullFacts) != 1 || runPullFacts[0].Image != image || runPullFacts[0].Message != cause {
		t.Fatalf("run image_pull_failed facts = %+v, want 1 for %s", runPullFacts, image)
	}
	if len(endedFacts) != 1 || endedFacts[0].ReasonCode != EventReasonImagePullBackoff || endedFacts[0].Status != EventStatusFailed {
		t.Fatalf("cron_job_run_ended facts = %+v, want 1 failed image_pull_backoff", endedFacts)
	}
}

// A fact message copied from a condition message (or a cron run's failure
// message built from a kubelet Waiting message) is written to the
// service_event_facts.message text column, which Postgres refuses to hold
// NUL or invalid UTF-8 (SQLSTATE 22021) — failing the whole fact batch every
// pass, as an unstorable deploy failure_reason kept its row open. The
// helpers bound the copy the way deployCloseFailureReason does.
func TestImagePullFactMessagesAreStorable(t *testing.T) {
	msg := "image pull is failing: registry said \x00\xffnot found"
	want := "image pull failed: registry said not found"
	if got := imagePullFailedCause(msg); got != want {
		t.Fatalf("imagePullFailedCause = %q, want %q", got, want)
	}
	if got := artifactFetchFailedMessage(msg); got != "image pull is failing: registry said not found" {
		t.Fatalf("artifactFetchFailedMessage = %q, want the message without the unstorable bytes", got)
	}

	at := metav1.NewTime(time.Date(2026, 11, 26, 14, 15, 0, 0, time.UTC))
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{
		Image:      "nginx:1",
		ImageCheck: &appv1alpha1.ImageCheckStatus{Image: "nginx:1", Refusals: 2},
		Conditions: []metav1.Condition{{
			Type: appv1alpha1.ConditionImageAvailable, Status: metav1.ConditionFalse,
			Message: "gone \x00\xffnow", LastTransitionTime: at,
		}},
	}}
	fact, ok := imageUnavailableFact("srv-1", app)
	if !ok {
		t.Fatal("no availability fact recorded")
	}
	if strings.ContainsRune(fact.Message, 0) || fact.Message != strings.ToValidUTF8(fact.Message, "") {
		t.Fatalf("availability fact message = %q, want NUL and invalid bytes dropped", fact.Message)
	}
	if !strings.HasPrefix(fact.Message, "gone now. ") {
		t.Fatalf("availability fact message = %q, want the cause without the unstorable bytes", fact.Message)
	}
}

// The image check's True is written on every newly served image and records
// nothing, so it wakes no projector pass; its False does (w4/m671).
func TestStatusFingerprintCountsAnUnavailableImageOnly(t *testing.T) {
	base := &appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning}
	with := func(status metav1.ConditionStatus) *appv1alpha1.AppStatus {
		s := base.DeepCopy()
		s.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionImageAvailable, Status: status, Reason: "r"}}
		return s
	}
	if statusFingerprint(base) != statusFingerprint(with(metav1.ConditionTrue)) {
		t.Error("ImageAvailable True moved the fingerprint")
	}
	if statusFingerprint(base) == statusFingerprint(with(metav1.ConditionFalse)) {
		t.Error("ImageAvailable False did not move the fingerprint")
	}
}
