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
package controller

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func manualIntentFixture(t *testing.T) (*AppReconciler, *appv1alpha1.App, corev1.PodTemplateSpec) {
	t.Helper()
	app := cronAppAt(nil, nil)
	return manualIntentFixtureForApp(t, app)
}

func manualIntentFixtureForApp(t *testing.T, app *appv1alpha1.App) (*AppReconciler, *appv1alpha1.App, corev1.PodTemplateSpec) {
	t.Helper()
	app.UID = "manual-intent-app"
	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).WithObjects(app).Build()
	template := corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelApp: app.Name}}, Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, Containers: []corev1.Container{{Name: "app", Image: "busybox:latest"}}}}
	return wakeReconciler(cl, scheme), app, template
}

func reconcileManualIntent(t *testing.T, r *AppReconciler, app *appv1alpha1.App, template corev1.PodTemplateSpec) {
	t.Helper()
	if _, err := r.convergeCronRuntime(t.Context(), app, template); err != nil {
		t.Fatal(err)
	}
	if err := updateStatusIfChanged(t.Context(), r.Client, app); err != nil {
		t.Fatal(err)
	}
}

func persistManualIntent(t *testing.T, r *AppReconciler, app *appv1alpha1.App) {
	t.Helper()
	if err := r.Update(t.Context(), app); err != nil {
		t.Fatal(err)
	}
}

func assertManualJobAbsent(t *testing.T, r *AppReconciler, app *appv1alpha1.App, runAt string) {
	t.Helper()
	key := client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, runAt)}
	if err := r.Get(t.Context(), key, &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Fatalf("canceled manual intent was recreated after history eviction: job=%s get=%v", key.Name, err)
	}
}

func TestCanceledManualIntentStaysHandledAfterHistoryEviction(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	reconcileManualIntent(t, r, app, template)
	original := app.Spec.RunAt
	name := appv1alpha1.ManualCronRunJobName(app.Name, original)
	app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: name, RequestedAt: "2026-09-17T19:14:20Z"}
	persistManualIntent(t, r, app)
	reconcileManualIntent(t, r, app, template)
	reconcileManualIntent(t, r, app, template)
	assertManualJobAbsent(t, r, app, original)
	if app.Status.ManualRunHandledAt != original {
		t.Fatal("history eviction lost durable acknowledgement")
	}
	assertManualScheduleSuspended(t, r, app, false)

	// Model eleven subsequent completed scheduler executions. The history builder
	// sees their actual Job objects and evicts the original canceled run itself.
	for i := range maxCronRuns + 1 {
		started := metav1.NewTime(time.Date(2026, time.September, 17, 20, i, 0, 0, time.UTC))
		job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-later-%02d", app.Name, i), Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name}},
			Status: batchv1.JobStatus{StartTime: &started, Conditions: []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: started}}}}
		if err := r.Create(t.Context(), job); err != nil {
			t.Fatal(err)
		}
	}
	reconcileManualIntent(t, r, app, template)
	for _, run := range app.Status.Runs {
		if run.Name == name {
			t.Fatal("reproduction did not evict original history")
		}
	}
	t.Logf("canceled manual Job absent; history now contains %d newer runs and RunAt remains %s", len(app.Status.Runs), app.Spec.RunAt)
	app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: app.Name + "-later-cancellation", RequestedAt: "2026-09-17T21:00:00Z"}
	app.Spec.Suspended = true
	persistManualIntent(t, r, app)
	reconcileManualIntent(t, r, app, template)
	app.Spec.Suspended = false
	persistManualIntent(t, r, app)
	// A fresh reconciler and API read prevent an in-memory flag from hiding loss.
	r = &AppReconciler{Client: r.Client, Scheme: r.Scheme, Mode: ModeKubernetes}
	if err := r.Get(context.Background(), client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	reconcileManualIntent(t, r, app, template)
	assertManualJobAbsent(t, r, app, original)

	app.Spec.RunAt = "2026-09-17T21:05:00Z"
	persistManualIntent(t, r, app)
	reconcileManualIntent(t, r, app, template)
	if err := r.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)}, &batchv1.Job{}); err != nil {
		t.Fatalf("fresh manual trigger did not execute: %v", err)
	}
	assertManualScheduleSuspended(t, r, app, true)
}

func assertManualScheduleSuspended(t *testing.T, r *AppReconciler, app *appv1alpha1.App, suspended bool) {
	t.Helper()
	var cron batchv1.CronJob
	if err := r.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.CronJobName(app.Name)}, &cron); err != nil {
		t.Fatal(err)
	}
	if cron.Spec.Suspend == nil || *cron.Spec.Suspend != suspended {
		t.Fatalf("schedule suspension = %v, want %v", cron.Spec.Suspend, suspended)
	}
}

func TestLegacyManualIntentAdoptsExistingHistory(t *testing.T) {
	for _, status := range []string{appv1alpha1.CronRunRunning, appv1alpha1.CronRunSucceeded, appv1alpha1.CronRunFailed, appv1alpha1.CronRunCanceled} {
		t.Run(status, func(t *testing.T) {
			r, app, template := manualIntentFixture(t)
			name := appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)
			app.Status.Runs = []appv1alpha1.CronRun{{Name: name, Status: status}}
			if err := r.Status().Update(t.Context(), app); err != nil {
				t.Fatal(err)
			}
			reconcileManualIntent(t, r, app, template)
			assertManualJobAbsent(t, r, app, app.Spec.RunAt)
			assertManualScheduleSuspended(t, r, app, false)
			var stored appv1alpha1.App
			if err := r.Get(t.Context(), client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if stored.Status.ManualRunHandledAt != app.Spec.RunAt {
				t.Fatal("legacy materialization evidence was not acknowledged")
			}
			// A missing previously running Job has an unknown outcome. Handling
			// must never fabricate successful, failed, or canceled run history.
			if status == appv1alpha1.CronRunRunning && len(stored.Status.Runs) != 0 {
				t.Fatalf("fabricated history for missing running Job: %+v", stored.Status.Runs)
			}
		})
	}
}

// A very old RunAt and fully observed generation cannot distinguish lost
// historical evidence from a trigger a suspension caught inside its start
// hold, before its Job existed. Either way the suspension ends it as it ends
// any run in progress (w5/m775): it is recorded canceled and handled, and the
// resume never starts it. Before, it started on resume. A user's suspend names
// it in spec.cancelRun; a platform suspension names none, and this is that
// case.
func TestLegacyManualIntentWithoutEvidenceIsCanceledBySuspension(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	app.Spec.Suspended = true
	app.Status.ObservedGeneration = app.Generation
	persistManualIntent(t, r, app)
	manual := appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)
	for range 2 {
		reconcileManualIntent(t, r, app, template)
	}
	assertManualJobAbsent(t, r, app, app.Spec.RunAt)
	if app.Status.ManualRunHandledAt != app.Spec.RunAt {
		t.Fatalf("handled = %q, want the caught trigger %q handled", app.Status.ManualRunHandledAt, app.Spec.RunAt)
	}
	if len(app.Status.Runs) != 1 || app.Status.Runs[0].Name != manual || app.Status.Runs[0].Status != appv1alpha1.CronRunCanceled || app.Status.Runs[0].FinishedAt == "" {
		t.Fatalf("history = %+v, want the caught trigger recorded canceled once", app.Status.Runs)
	}
	app.Spec.Suspended = false
	persistManualIntent(t, r, app)
	for range 2 {
		reconcileManualIntent(t, r, app, template)
	}
	assertManualJobAbsent(t, r, app, app.Spec.RunAt)
	assertCronRunCanceled(t, app.Status.Runs, manual)
	assertManualScheduleSuspended(t, r, app, false)
}

func TestLegacyTerminalManualJobAcknowledgedBeforeHistoryTruncation(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	// The old manual Job has never appeared in status, and is older than the
	// entire retained history. Its terminal evidence still must be acknowledged.
	for i := range maxCronRuns + 2 {
		name := appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)
		if i > 0 {
			name = fmt.Sprintf("%s-newer-%d", app.Name, i)
		}
		started := metav1.NewTime(time.Date(2026, time.October, 1, 1, i, 0, 0, time.UTC))
		job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name}},
			Status: batchv1.JobStatus{StartTime: &started, Conditions: []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}}}
		if err := r.Create(t.Context(), job); err != nil {
			t.Fatal(err)
		}
	}
	reconcileManualIntent(t, r, app, template)
	for _, run := range app.Status.Runs {
		if run.Name == appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt) {
			t.Fatal("fixture did not exclude old terminal Job from bounded history")
		}
	}
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt), Namespace: app.Namespace}}
	if err := r.Delete(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	reconcileManualIntent(t, r, app, template)
	assertManualJobAbsent(t, r, app, app.Spec.RunAt)
	assertManualScheduleSuspended(t, r, app, false)
}

func TestManualIntentAcknowledgementKeepsExistingJobActive(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	reconcileManualIntent(t, r, app, template)
	for range 2 {
		reconcileManualIntent(t, r, app, template)
		assertManualScheduleSuspended(t, r, app, true)
	}
	var job batchv1.Job
	if err := r.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)}, &job); err != nil {
		t.Fatal(err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := r.Status().Update(t.Context(), &job); err != nil {
		t.Fatal(err)
	}
	reconcileManualIntent(t, r, app, template)
	assertManualScheduleSuspended(t, r, app, false)
}

func TestManualIntentCancellationPersistsBeforeDeletion(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	name := appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)
	app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: name}
	persistManualIntent(t, r, app)
	if err := r.Create(t.Context(), &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name}}}); err != nil {
		t.Fatal(err)
	}
	base := r.Client
	rejectAcknowledgement := true
	deletions := 0
	r.Client = interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{
		SubResourcePatch: func(ctx context.Context, cl client.Client, subresource string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			if rejectAcknowledgement {
				return errors.New("status temporarily unavailable")
			}
			return cl.SubResource(subresource).Patch(ctx, obj, patch, opts...)
		},
		Delete: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			var stored appv1alpha1.App
			if err := base.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				return err
			}
			if stored.Status.ManualRunHandledAt != app.Spec.RunAt {
				t.Error("deleting the only evidence before acknowledgement persisted")
			}
			deletions++
			return cl.Delete(ctx, obj, opts...)
		},
	})
	if _, err := r.convergeCronRuntime(t.Context(), app, template); err == nil {
		t.Fatal("failed acknowledgement unexpectedly succeeded")
	}
	if deletions != 0 || app.Status.ManualRunHandledAt != "" {
		t.Fatal("failed persistence deleted Job or retained an in-memory acknowledgement")
	}
	rejectAcknowledgement = false
	reconcileManualIntent(t, r, app, template)
	if deletions != 1 {
		t.Fatalf("cancellation retries = %d deletions, want 1", deletions)
	}
}

func TestManualIntentCrashAfterCreateAdoptsJobWithoutReexecution(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	base := r.Client
	rejectAcknowledgement := true
	creates := 0
	r.Client = interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if _, ok := obj.(*batchv1.Job); ok {
				creates++
			}
			return cl.Create(ctx, obj, opts...)
		},
		SubResourcePatch: func(ctx context.Context, cl client.Client, subresource string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			if rejectAcknowledgement {
				return errors.New("crash after Job creation")
			}
			return cl.SubResource(subresource).Patch(ctx, obj, patch, opts...)
		},
	})
	if _, err := r.convergeCronRuntime(t.Context(), app, template); err == nil {
		t.Fatal("fixture did not interrupt acknowledgement")
	}
	if app.Status.ManualRunHandledAt != "" || creates != 1 {
		t.Fatalf("crash window not reproduced: marker=%q creates=%d", app.Status.ManualRunHandledAt, creates)
	}
	rejectAcknowledgement = false
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	reconcileManualIntent(t, r, app, template)
	if app.Status.ManualRunHandledAt != app.Spec.RunAt || creates != 1 {
		t.Fatalf("retry did not adopt existing Job once: marker=%q creates=%d", app.Status.ManualRunHandledAt, creates)
	}
	assertManualScheduleSuspended(t, r, app, true)
}

func TestManualIntentConflictCannotOverwriteNewerAcknowledgement(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)}
	persistManualIntent(t, r, app)
	stale := app.DeepCopy()
	app.Spec.RunAt = "2026-10-01T23:00:00Z"
	persistManualIntent(t, r, app)
	reconcileManualIntent(t, r, app, template)
	newToken := app.Status.ManualRunHandledAt
	_, err := r.convergeCronRuntime(t.Context(), stale, template)
	if !apierrors.IsConflict(err) {
		t.Fatalf("stale acknowledgement should conflict: %v", err)
	}
	if _, err := r.failStep(t.Context(), stale, err); !apierrors.IsConflict(err) {
		t.Fatalf("conflict should requeue from fresh state: %v", err)
	}
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	if app.Status.ManualRunHandledAt != newToken || newToken != app.Spec.RunAt {
		t.Fatalf("older reconcile replaced newer acknowledgement: %q, want %q", app.Status.ManualRunHandledAt, newToken)
	}
	if app.Status.Phase == appv1alpha1.PhaseFailed {
		t.Fatal("status conflict was recorded as service failure")
	}
}

func TestManualIntentNewTriggerDuringAcknowledgementPreemptsUnobservedJob(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	base := r.Client
	original := app.Spec.RunAt
	newRunAt := "2026-10-01T23:01:00Z"
	race := true
	creates := 0
	r.Client = interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if job, ok := obj.(*batchv1.Job); ok {
				creates++
				if job.Name == appv1alpha1.ManualCronRunJobName(app.Name, original) {
					job.Finalizers = []string{"test.bex.co/pods-running"}
				}
			}
			return cl.Create(ctx, obj, opts...)
		},
		SubResourcePatch: func(ctx context.Context, cl client.Client, subresource string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			if race {
				race = false
				var newer appv1alpha1.App
				if err := base.Get(ctx, client.ObjectKeyFromObject(app), &newer); err != nil {
					return err
				}
				// The backend has no run-history row to select for CancelRun yet.
				newer.Spec.RunAt = newRunAt
				if err := base.Update(ctx, &newer); err != nil {
					return err
				}
			}
			return cl.SubResource(subresource).Patch(ctx, obj, patch, opts...)
		},
	})
	_, err := r.convergeCronRuntime(t.Context(), app, template)
	if !apierrors.IsConflict(err) {
		t.Fatalf("new trigger did not race old acknowledgement: %v", err)
	}
	if _, err := r.failStep(t.Context(), app, err); !apierrors.IsConflict(err) {
		t.Fatal(err)
	}
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	if len(app.Status.Runs) != 0 || app.Spec.CancelRun != nil || app.Spec.RunAt != newRunAt {
		t.Fatal("fixture did not reproduce an unobserved older manual Job")
	}
	// Neither an unrelated App-owned Job nor another App lifetime may be
	// preempted merely because it shares the app label or a manual annotation.
	foreignRunAt := "2026-10-01T22:00:00Z"
	foreign := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: appv1alpha1.ManualCronRunJobName(app.Name, foreignRunAt), Namespace: app.Namespace,
		Labels: map[string]string{labelApp: app.Name}, Annotations: map[string]string{annotationManualRunAt: foreignRunAt},
		OwnerReferences: []metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: app.Name, UID: "other-app-lifetime", Controller: new(true)}},
	}}
	unrelated := foreign.DeepCopy()
	unrelated.Name = app.Name + "-other-purpose"
	unrelated.OwnerReferences[0].UID = app.UID
	for _, job := range []*batchv1.Job{foreign, unrelated} {
		if err := base.Create(t.Context(), job); err != nil {
			t.Fatal(err)
		}
	}
	reconcileManualIntent(t, r, app, template)
	assertManualJobAbsent(t, r, app, newRunAt)
	assertManualScheduleSuspended(t, r, app, true)
	var originalJob batchv1.Job
	if err := r.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, original)}, &originalJob); err != nil {
		t.Fatal(err)
	}
	if originalJob.DeletionTimestamp.IsZero() {
		t.Fatal("unobserved older manual execution was not preempted")
	}
	assertCronRunCanceled(t, app.Status.Runs, originalJob.Name)
	for _, job := range []*batchv1.Job{foreign, unrelated} {
		if err := r.Get(t.Context(), client.ObjectKeyFromObject(job), job); err != nil || !job.DeletionTimestamp.IsZero() {
			t.Fatalf("unrelated Job was preempted: %s: %v", job.Name, err)
		}
	}
	originalJob.Finalizers = nil
	if err := r.Update(t.Context(), &originalJob); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		reconcileManualIntent(t, r, app, template)
	}
	if creates != 2 || app.Status.ManualRunHandledAt != newRunAt {
		t.Fatalf("new intent must execute once after old Pods end: creates=%d marker=%q", creates, app.Status.ManualRunHandledAt)
	}
	assertManualScheduleSuspended(t, r, app, true)
}

func TestManualIntentAcknowledgementUsesControlPlaneClient(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	r.BuildClient = fake.NewClientBuilder().WithScheme(r.Scheme).WithStatusSubresource(&batchv1.Job{}).Build()
	if _, err := r.ensureManualRun(t.Context(), app, template); err != nil {
		t.Fatal(err)
	}
	var stored appv1alpha1.App
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status.ManualRunHandledAt != app.Spec.RunAt {
		t.Fatal("acknowledgement did not reach the control-plane App")
	}
}

func TestLegacyActiveManualJobAdoptionAllowsUnobservedPreemption(t *testing.T) {
	app := cronAppAt(nil, nil)
	// Exercise fitted names too: a prefix guess cannot identify long-named Apps.
	app.Name = "tea-" + strings.Repeat("legacy-cron", 5)
	r, app, template := manualIntentFixtureForApp(t, app)
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt), Namespace: app.Namespace,
		Labels: map[string]string{labelApp: app.Name}, Finalizers: []string{"test.bex.co/pods-running"},
		OwnerReferences: []metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: app.Name, UID: app.UID, Controller: new(true)}},
	}}
	if err := r.Create(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	// Stop after adoption, before cronRuns can write the first history row.
	if err := r.adoptManualRun(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	app.Spec.RunAt = "2026-10-01T23:02:00Z"
	persistManualIntent(t, r, app)
	reconcileManualIntent(t, r, app, template)
	assertManualJobAbsent(t, r, app, app.Spec.RunAt)
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(job), job); err != nil {
		t.Fatal(err)
	}
	if job.DeletionTimestamp.IsZero() {
		t.Fatal("adopted legacy Job was not preempted before replacement")
	}
	assertCronRunCanceled(t, app.Status.Runs, job.Name)
}

// w4/m300 P2: a run canceled before its Job existed never executes and is
// recorded Canceled, once.
func TestUnmaterializedCancelRecordsTheRunWithoutExecutingIt(t *testing.T) {
	app := cronAppAt(nil, nil)
	name := appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)
	app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: name, RequestedAt: "2026-11-10T07:39:43Z", Unmaterialized: true}
	r, app, template := manualIntentFixtureForApp(t, app)
	reconcileManualIntent(t, r, app, template)
	reconcileManualIntent(t, r, app, template)
	assertManualJobAbsent(t, r, app, app.Spec.RunAt)
	var recorded []appv1alpha1.CronRun
	for _, run := range app.Status.Runs {
		if run.Name == name {
			recorded = append(recorded, run)
		}
	}
	if len(recorded) != 1 || recorded[0].Status != appv1alpha1.CronRunCanceled || recorded[0].FinishedAt != "2026-11-10T07:39:43Z" {
		t.Fatalf("history = %+v, want the canceled run recorded once", app.Status.Runs)
	}
	if app.Status.ManualRunHandledAt != app.Spec.RunAt || app.Status.CancelRunRecorded != name+"@2026-11-10T07:39:43Z" {
		t.Fatalf("status = handled %q recorded %q", app.Status.ManualRunHandledAt, app.Status.CancelRunRecorded)
	}
}

// w4/m300 P3: a second trigger replaces a run that never got a Job. The first
// reads Canceled, the replacement runs, and after eviction the first is not
// added back.
func TestReplacedUnmaterializedRunIsRecordedOnceAndReplacementRuns(t *testing.T) {
	app := cronAppAt(nil, nil)
	first := appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)
	app.Spec.RunAt = "2026-11-10T07:41:10.5Z"
	app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: first, RequestedAt: app.Spec.RunAt, Unmaterialized: true}
	r, app, template := manualIntentFixtureForApp(t, app)
	reconcileManualIntent(t, r, app, template)
	if err := r.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)}, &batchv1.Job{}); err != nil {
		t.Fatalf("replacement did not run: %v", err)
	}
	if err := r.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: first}, &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Fatalf("replaced run got a Job: %v", err)
	}
	if i := slicesIndex(app.Status.Runs, first); i < 0 || app.Status.Runs[i].Status != appv1alpha1.CronRunCanceled {
		t.Fatalf("history = %+v, want the replaced run canceled", app.Status.Runs)
	}
	for i := range maxCronRuns + 1 {
		started := metav1.NewTime(time.Date(2026, time.November, 10, 8, i, 0, 0, time.UTC))
		job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-later-%02d", app.Name, i), Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name}},
			Status: batchv1.JobStatus{StartTime: &started, Conditions: []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: started}}}}
		if err := r.Create(t.Context(), job); err != nil {
			t.Fatal(err)
		}
	}
	reconcileManualIntent(t, r, app, template)
	reconcileManualIntent(t, r, app, template)
	if slicesIndex(app.Status.Runs, first) >= 0 {
		t.Fatalf("an evicted canceled run came back: %+v", app.Status.Runs)
	}
}

// w4/m300 t010: a reconcile reads the App, then spends seconds before it
// reaches the manual run. A cancel or a replacing trigger that lands meanwhile
// wins: the stale pass creates no Job for the run already reported canceled.
func TestAStaleReconcileDoesNotMaterializeACanceledOrReplacedRun(t *testing.T) {
	for _, tc := range []struct {
		name   string
		update func(app *appv1alpha1.App)
	}{
		{"canceled", func(app *appv1alpha1.App) {
			app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt), RequestedAt: "2026-11-12T05:39:39.69Z", Unmaterialized: true}
		}},
		{"replaced", func(app *appv1alpha1.App) {
			app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt), RequestedAt: "2026-11-12T05:40:11.74Z", Unmaterialized: true}
			app.Spec.RunAt = "2026-11-12T05:40:11.74Z"
		}},
		{"suspended", func(app *appv1alpha1.App) { app.Spec.Suspended = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, stale, template := manualIntentFixture(t)
			current := stale.DeepCopy()
			tc.update(current)
			persistManualIntent(t, r, current)
			if _, err := r.ensureManualRun(t.Context(), stale, template); err != nil {
				t.Fatal(err)
			}
			assertManualJobAbsent(t, r, stale, stale.Spec.RunAt)
		})
	}
	// Unchanged intent still runs.
	r, app, template := manualIntentFixture(t)
	if _, err := r.ensureManualRun(t.Context(), app, template); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)}, &batchv1.Job{}); err != nil {
		t.Fatalf("a current trigger was not materialized: %v", err)
	}
}

// w4/m300 t010: canceling a manual run whose Job exists suspends the Job
// before the foreground delete, so a Job that has not made its Pod yet never
// makes one. A scheduled run's Job, which the CronJob controls, is deleted
// without that update: the workload admission policy refuses it
// (w3-routine/243, pinned against the real policy in
// container_policy_admission_test.go).
func TestCancelSuspendsOnlyAnAppControlledJobBeforeDeletingIt(t *testing.T) {
	for _, tc := range []struct {
		name          string
		job           func(app *appv1alpha1.App) (string, metav1.OwnerReference)
		wantSuspended bool
	}{
		{"manual run", func(app *appv1alpha1.App) (string, metav1.OwnerReference) {
			return appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt), *metav1.NewControllerRef(app, appv1alpha1.SchemeGroupVersion.WithKind("App"))
		}, true},
		{"scheduled run", func(app *appv1alpha1.App) (string, metav1.OwnerReference) {
			cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.CronJobName(app.Name), Namespace: app.Namespace, UID: "cron-uid"}}
			return app.Name + "-29950090", *metav1.NewControllerRef(cron, batchv1.SchemeGroupVersion.WithKind("CronJob"))
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := cronAppAt(nil, nil)
			app.UID = "manual-intent-app"
			name, owner := tc.job(app)
			app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: name, RequestedAt: "2026-11-12T05:39:39.69Z"}
			r, app, _ := manualIntentFixtureForApp(t, app)
			job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name},
				OwnerReferences: []metav1.OwnerReference{owner}, Finalizers: []string{"test.bex.co/pods-running"},
			}}
			if err := r.Create(t.Context(), job); err != nil {
				t.Fatal(err)
			}
			pending, err := r.cancelRequestedCronRun(t.Context(), app)
			if err != nil || !pending {
				t.Fatalf("cancel = %v, %v; want deletion in progress", pending, err)
			}
			if err := r.Get(t.Context(), client.ObjectKeyFromObject(job), job); err != nil {
				t.Fatal(err)
			}
			suspended := ptr.Deref(job.Spec.Suspend, false)
			if suspended != tc.wantSuspended || job.DeletionTimestamp.IsZero() {
				t.Fatalf("job suspended=%v deleting=%v; want suspended=%v and deleting", suspended, !job.DeletionTimestamp.IsZero(), tc.wantSuspended)
			}
		})
	}
}

// w4/m300 t010: a run whose Job started only after its cancel was canceled
// before it started. Its record never reads startedAt after finishedAt; a run
// canceled while running keeps its start.
func TestACanceledRunNeverStartsAfterItFinished(t *testing.T) {
	for _, tc := range []struct {
		name    string
		started time.Time
		want    string
	}{
		{"started after the cancel", time.Date(2026, time.November, 12, 5, 40, 13, 0, time.UTC), ""},
		{"started before the cancel", time.Date(2026, time.November, 12, 5, 40, 1, 0, time.UTC), "2026-11-12T05:40:01Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := cronAppAt(nil, nil)
			name := app.Name + "-scheduled-1"
			app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: name, RequestedAt: "2026-11-12T05:40:11.74Z"}
			r, app, _ := manualIntentFixtureForApp(t, app)
			started := metav1.NewTime(tc.started)
			job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name}}, Status: batchv1.JobStatus{StartTime: &started}}
			if err := r.Create(t.Context(), job); err != nil {
				t.Fatal(err)
			}
			obs, err := r.observeCronRuns(t.Context(), app, &batchv1.CronJob{}, r.nowCron())
			runs := obs.runs
			if err != nil {
				t.Fatal(err)
			}
			i := slicesIndex(runs, name)
			if i < 0 || runs[i].Status != appv1alpha1.CronRunCanceled || runs[i].StartedAt != tc.want {
				t.Fatalf("runs = %+v, want %s canceled with startedAt %q", runs, name, tc.want)
			}
		})
	}
}

func slicesIndex(runs []appv1alpha1.CronRun, name string) int {
	for i, run := range runs {
		if run.Name == name {
			return i
		}
	}
	return -1
}

// w4/m322: a manual run's Job was renamed. A Job the previous release created
// for the current runAt, under the old name, is this run: the operator
// acknowledges it instead of starting the run a second time.
func TestManualRunAdoptsAJobNamedByThePreviousRelease(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	legacy := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: appv1alpha1.LegacyManualCronRunJobName(app.Name, app.Spec.RunAt), Namespace: app.Namespace,
		Labels:          map[string]string{labelApp: app.Name},
		OwnerReferences: []metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: app.Name, UID: app.UID, Controller: new(true)}},
	}}
	if err := r.Create(t.Context(), legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ensureManualRun(t.Context(), app, template); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)}, &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Fatalf("a second Job was created for a run the previous release started: %v", err)
	}
	var stored appv1alpha1.App
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status.ManualRunHandledAt != app.Spec.RunAt {
		t.Fatal("the adopted run was not acknowledged")
	}
}

// w4/m300 t010, production 2026-11-16: a cancel sent 0.3 s after its trigger
// still started a Pod in 2 of 9 tries, because the operator had created the
// Job first. A fresh trigger is held, uncreated, for manualRunStartHold, so a
// cancel sent right after it keeps the run from ever executing.
func TestAFreshTriggerIsHeldSoAnImmediateCancelNeverStartsIt(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	app.Spec.RunAt = time.Now().UTC().Format(time.RFC3339Nano)
	persistManualIntent(t, r, app)
	res, err := r.convergeCronRuntime(t.Context(), app, template)
	if err != nil {
		t.Fatal(err)
	}
	if res.RequeueAfter <= 0 || res.RequeueAfter > manualRunStartHold {
		t.Fatalf("requeue = %v, want within (0, %v]", res.RequeueAfter, manualRunStartHold)
	}
	assertManualJobAbsent(t, r, app, app.Spec.RunAt)

	// The cancel lands during the hold; once the hold is over the run is
	// recorded canceled and its Job is never created.
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt), RequestedAt: time.Now().UTC().Format(time.RFC3339Nano), Unmaterialized: true}
	persistManualIntent(t, r, app)
	time.Sleep(res.RequeueAfter)
	reconcileManualIntent(t, r, app, template)
	assertManualJobAbsent(t, r, app, app.Spec.RunAt)
	if i := slicesIndex(app.Status.Runs, app.Spec.CancelRun.Name); i < 0 || app.Status.Runs[i].Status != appv1alpha1.CronRunCanceled {
		t.Fatalf("runs = %+v, want the held run recorded canceled", app.Status.Runs)
	}
}

func TestManualRunHoldRemaining(t *testing.T) {
	at := time.Date(2026, time.November, 16, 5, 48, 12, 0, time.UTC)
	runAt := at.Format(time.RFC3339Nano)
	for _, tc := range []struct {
		name  string
		runAt string
		now   time.Time
		want  time.Duration
	}{
		{"just triggered", runAt, at.Add(300 * time.Millisecond), manualRunStartHold - 300*time.Millisecond},
		{"hold over", runAt, at.Add(manualRunStartHold), 0},
		{"long past", runAt, at.Add(time.Hour), 0},
		{"unparseable is never held", "not-a-time", at, 0},
		{"a runAt ahead of this clock is held at most the hold", runAt, at.Add(-time.Minute), manualRunStartHold},
	} {
		if got := manualRunHoldRemaining(tc.runAt, tc.now); got != tc.want {
			t.Errorf("%s: hold = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// w22/m847: Trigger(M1) while S is active followed by Cancel(M1) before any
// operator reconcile must drain BOTH cancellation intents: S is foreground-
// deleted with its requested finish time and never updated (the workload policy
// refuses an update to its CronJob-controlled Job, w3-routine/243), M1 is
// recorded canceled and never created, the schedule pauses while S terminates
// and resumes once S is gone, and neither run replays after history eviction
// and subsequent cancels (w4/m114 invariant).
func TestTriggerWhileActiveThenCancelCancelsBothAndNeverReplays(t *testing.T) {
	app := cronAppAt(nil, nil)
	app.Spec.RunAt = "2026-12-07T10:00:00Z"
	sName := app.Name + "-scheduled-s"
	m1Name := appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)
	const (
		tTrigger  = "2026-12-07T10:00:00Z"
		tCancelM1 = "2026-12-07T10:00:00.25Z"
	)
	app.Spec.CancelRuns = []appv1alpha1.CronRunCancellation{
		{Name: sName, RequestedAt: tTrigger, Unmaterialized: false},
		{Name: m1Name, RequestedAt: tCancelM1, Unmaterialized: true},
	}
	app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: m1Name, RequestedAt: tCancelM1, Unmaterialized: true}

	r, app, template := manualIntentFixtureForApp(t, app)
	cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.CronJobName(app.Name), Namespace: app.Namespace, UID: "cron-uid"}}
	started := metav1.NewTime(time.Date(2026, time.December, 7, 9, 59, 0, 0, time.UTC))
	sJob := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: sName, Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name},
			Finalizers:      []string{"test.bex.co/pods-running"},
			OwnerReferences: []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "CronJob", Name: cron.Name, UID: cron.UID, Controller: new(true)}},
		},
		Status: batchv1.JobStatus{StartTime: &started},
	}
	if err := r.Create(t.Context(), cron); err != nil {
		t.Fatal(err)
	}
	if err := r.Create(t.Context(), sJob); err != nil {
		t.Fatal(err)
	}

	// Pass 1: schedule paused while S is foreground-deleted; S deleting, unsuspended;
	// M1 never created; both S and M1 recorded Canceled with exact timestamps.
	reconcileManualIntent(t, r, app, template)
	assertManualScheduleSuspended(t, r, app, true)
	assertManualJobAbsent(t, r, app, app.Spec.RunAt)
	var liveS batchv1.Job
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(sJob), &liveS); err != nil {
		t.Fatal(err)
	}
	if ptr.Deref(liveS.Spec.Suspend, false) || liveS.DeletionTimestamp.IsZero() {
		t.Fatalf("S Job suspend=%v deleting=%v, want foreground-deleting and never suspended", liveS.Spec.Suspend, !liveS.DeletionTimestamp.IsZero())
	}
	if idx := slicesIndex(app.Status.Runs, sName); idx < 0 || app.Status.Runs[idx].Status != appv1alpha1.CronRunCanceled || app.Status.Runs[idx].FinishedAt != tTrigger {
		t.Fatalf("S history entry = %+v, want Canceled at %s", app.Status.Runs, tTrigger)
	}
	if idx := slicesIndex(app.Status.Runs, m1Name); idx < 0 || app.Status.Runs[idx].Status != appv1alpha1.CronRunCanceled || app.Status.Runs[idx].FinishedAt != tCancelM1 {
		t.Fatalf("M1 history entry = %+v, want Canceled at %s", app.Status.Runs, tCancelM1)
	}
	if app.Status.ManualRunHandledAt != app.Spec.RunAt {
		t.Fatalf("ManualRunHandledAt = %q, want %q", app.Status.ManualRunHandledAt, app.Spec.RunAt)
	}
	if !appv1alpha1.CronRunCancelRecorded(app.Status, app.Spec.CancelRuns[1]) {
		t.Fatalf("M1 token not recorded in status: %+v", app.Status)
	}

	// Clear S's finalizer: schedule unpauses, M1 still absent, both remain Canceled.
	liveS.Finalizers = nil
	if err := r.Update(t.Context(), &liveS); err != nil {
		t.Fatal(err)
	}
	reconcileManualIntent(t, r, app, template)
	assertManualScheduleSuspended(t, r, app, false)
	assertManualJobAbsent(t, r, app, app.Spec.RunAt)
	if idx := slicesIndex(app.Status.Runs, sName); idx < 0 || app.Status.Runs[idx].Status != appv1alpha1.CronRunCanceled || app.Status.Runs[idx].FinishedAt != tTrigger {
		t.Fatalf("S after deletion = %+v, want Canceled at %s", app.Status.Runs, tTrigger)
	}
	if idx := slicesIndex(app.Status.Runs, m1Name); idx < 0 || app.Status.Runs[idx].Status != appv1alpha1.CronRunCanceled || app.Status.Runs[idx].FinishedAt != tCancelM1 {
		t.Fatalf("M1 after deletion = %+v, want Canceled at %s", app.Status.Runs, tCancelM1)
	}

	// Evict both S and M1 with 11 newer completed runs, then overwrite cancel slots
	// with a later cancel (w4/m114 replay scenario): M1 must never recreate or reappear.
	for i := range maxCronRuns + 1 {
		st := metav1.NewTime(time.Date(2026, time.December, 7, 11, i, 0, 0, time.UTC))
		j := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-later-%02d", app.Name, i), Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name}},
			Status:     batchv1.JobStatus{StartTime: &st, Conditions: []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: st}}},
		}
		if err := r.Create(t.Context(), j); err != nil {
			t.Fatal(err)
		}
	}
	reconcileManualIntent(t, r, app, template)
	laterCancel := appv1alpha1.CronRunCancellation{Name: app.Name + "-later-cancel", RequestedAt: "2026-12-07T12:00:00Z"}
	app.Spec.CancelRuns = []appv1alpha1.CronRunCancellation{laterCancel}
	app.Spec.CancelRun = &laterCancel
	persistManualIntent(t, r, app)
	reconcileManualIntent(t, r, app, template)
	assertManualJobAbsent(t, r, app, app.Spec.RunAt)
	if slicesIndex(app.Status.Runs, m1Name) >= 0 {
		t.Fatalf("evicted M1 reappeared after later cancel: %+v", app.Status.Runs)
	}
}

// w22/m847: Trigger(M1) while S active -> Trigger(M2) -> Cancel(M2) before any
// reconcile records S, M1, and M2 as Canceled, tracks both unmaterialized tokens
// in CancelRunsRecorded, and never re-adds either M1 or M2 after history eviction.
func TestChainedUnmaterializedCancelsRecordAllAndNeverReappearAfterEviction(t *testing.T) {
	app := cronAppAt(nil, nil)
	const (
		t1 = "2026-12-07T10:00:00Z"
		t2 = "2026-12-07T10:00:01Z"
		t3 = "2026-12-07T10:00:02Z"
	)
	sName := app.Name + "-scheduled-s"
	m1Name := appv1alpha1.ManualCronRunJobName(app.Name, t1)
	m2Name := appv1alpha1.ManualCronRunJobName(app.Name, t2)
	app.Spec.RunAt = t2
	app.Spec.CancelRuns = []appv1alpha1.CronRunCancellation{
		{Name: sName, RequestedAt: t1},
		{Name: m1Name, RequestedAt: t2, Unmaterialized: true},
		{Name: m2Name, RequestedAt: t3, Unmaterialized: true},
	}
	app.Spec.CancelRun = &app.Spec.CancelRuns[2]

	r, app, template := manualIntentFixtureForApp(t, app)
	sJob := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: sName, Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name}}}
	if err := r.Create(t.Context(), sJob); err != nil {
		t.Fatal(err)
	}
	reconcileManualIntent(t, r, app, template)
	reconcileManualIntent(t, r, app, template)

	assertManualJobAbsent(t, r, app, t1)
	assertManualJobAbsent(t, r, app, t2)
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(sJob), &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Fatalf("S Job still present: %v", err)
	}
	for _, want := range []struct{ name, at string }{{sName, t1}, {m1Name, t2}, {m2Name, t3}} {
		idx := slicesIndex(app.Status.Runs, want.name)
		if idx < 0 || app.Status.Runs[idx].Status != appv1alpha1.CronRunCanceled || app.Status.Runs[idx].FinishedAt != want.at {
			t.Fatalf("run %s = %+v, want Canceled at %s", want.name, app.Status.Runs, want.at)
		}
	}
	if !appv1alpha1.CronRunCancelRecorded(app.Status, app.Spec.CancelRuns[1]) || !appv1alpha1.CronRunCancelRecorded(app.Status, app.Spec.CancelRuns[2]) {
		t.Fatalf("CancelRunsRecorded = %v, want both M1 and M2 recorded", app.Status.CancelRunsRecorded)
	}

	// Evict all three with 11 newer runs while spec.cancelRuns is untouched:
	// neither M1 nor M2 may be re-added to status.runs.
	for i := range maxCronRuns + 1 {
		st := metav1.NewTime(time.Date(2026, time.December, 7, 11, i, 0, 0, time.UTC))
		j := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-evict-%02d", app.Name, i), Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name}},
			Status:     batchv1.JobStatus{StartTime: &st, Conditions: []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: st}}},
		}
		if err := r.Create(t.Context(), j); err != nil {
			t.Fatal(err)
		}
	}
	reconcileManualIntent(t, r, app, template)
	reconcileManualIntent(t, r, app, template)
	if slicesIndex(app.Status.Runs, m1Name) >= 0 || slicesIndex(app.Status.Runs, m2Name) >= 0 {
		t.Fatalf("evicted unmaterialized cancels reappeared: %+v", app.Status.Runs)
	}
}

// w22/m847: a stale reconcile must recognize cancellation recorded in
// fresh.Spec.CancelRuns even when legacy fresh.Spec.CancelRun names another run.
func TestManualRunSupersededChecksCancelRuns(t *testing.T) {
	r, stale, template := manualIntentFixture(t)
	m1Name := appv1alpha1.ManualCronRunJobName(stale.Name, stale.Spec.RunAt)
	current := stale.DeepCopy()
	other := appv1alpha1.CronRunCancellation{Name: stale.Name + "-other", RequestedAt: "2026-12-07T10:00:05Z"}
	current.Spec.CancelRuns = []appv1alpha1.CronRunCancellation{
		{Name: m1Name, RequestedAt: "2026-12-07T10:00:01Z", Unmaterialized: true},
		other,
	}
	current.Spec.CancelRun = &other
	persistManualIntent(t, r, current)
	if _, err := r.ensureManualRun(t.Context(), stale, template); err != nil {
		t.Fatal(err)
	}
	assertManualJobAbsent(t, r, stale, stale.Spec.RunAt)
}
