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
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A finalizer models foreground deletion waiting for a still-executing Pod.
// The fake client has no CronJob scheduler: the second case explicitly seeds
// the scheduled Job that escaped the API's stale active-run history.
func TestCronPreemptionWaitsForEveryActiveRun(t *testing.T) {
	for _, namedCancellation := range []bool{true, false} {
		name := "unobserved-scheduled-run"
		if namedCancellation {
			name = "requested-cancellation"
		}
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			scheme := wakeScheme()
			app := cronAppAt(nil, nil)
			app.UID = "cron-preemption-app"
			active := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
				Name: app.Name + "-scheduled", Namespace: app.Namespace,
				Labels: map[string]string{labelApp: app.Name}, Finalizers: []string{"test.bex.co/pods-running"},
				OwnerReferences: []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "CronJob", Name: appv1alpha1.CronJobName(app.Name), UID: "cron-scheduler", Controller: new(true)}},
			}}
			target := "already-gone-run"
			if namedCancellation {
				target = active.Name
			}
			app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: target, RequestedAt: "2026-10-01T21:18:49Z"}
			initialCron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.CronJobName(app.Name), Namespace: app.Namespace, UID: "cron-scheduler"}}
			terminal := active.DeepCopy()
			terminal.Name = app.Name + "-completed"
			terminal.Finalizers = nil
			terminal.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
			foreign := active.DeepCopy()
			foreign.Name = app.Name + "-foreign"
			foreign.OwnerReferences[0].UID = "other-cron"
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, active, initialCron, terminal, foreign).WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).WithInterceptorFuncs(interceptor.Funcs{
				Delete: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
					if _, ok := obj.(*batchv1.Job); ok {
						var cron batchv1.CronJob
						err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.CronJobName(app.Name)}, &cron)
						if err != nil || cron.Spec.Suspend == nil || !*cron.Spec.Suspend {
							t.Errorf("deleting active Job before pausing schedule: cron read=%v", err)
						}
					}
					return cl.Delete(ctx, obj, opts...)
				},
			}).Build()
			r := wakeReconciler(cl, scheme)
			template := corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelApp: app.Name}}, Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, Containers: []corev1.Container{{Name: "app", Image: "busybox:latest"}}}}
			manualKey := client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)}
			// A release decision the pass has set but not yet written (w5/121).
			app.Status.ReleaseGeneration = 7
			for range 2 {
				res, err := r.convergeCronRuntime(ctx, app, template)
				if err != nil {
					t.Fatal(err)
				}
				var cron batchv1.CronJob
				if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.CronJobName(app.Name)}, &cron); err != nil {
					t.Fatal(err)
				}
				if cron.Spec.Suspend == nil || !*cron.Spec.Suspend {
					t.Error("schedule resumed during preemption; a pending tick can start a second run")
				}
				if err := cl.Get(ctx, manualKey, &batchv1.Job{}); !apierrors.IsNotFound(err) {
					t.Errorf("manual replacement materialized before old Pods were gone: %v", err)
				}
				assertCronRunCanceled(t, app.Status.Runs, active.Name)
				if res.RequeueAfter == 0 {
					t.Error("pending preemption must requeue")
				}
			}
			if app.Status.ReleaseGeneration != 7 {
				t.Errorf("recording the cancellation discarded the pass's unsaved status: release generation %d", app.Status.ReleaseGeneration)
			}
			for _, untouched := range []*batchv1.Job{terminal, foreign} {
				var live batchv1.Job
				if err := cl.Get(ctx, client.ObjectKeyFromObject(untouched), &live); err != nil || !live.DeletionTimestamp.IsZero() {
					t.Errorf("unrelated or terminal Job was deleted: %s %v", untouched.Name, err)
				}
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if !namedCancellation {
				assertCronRunCanceled(t, stored.Status.Runs, active.Name)
			}
			var terminating batchv1.Job
			if err := cl.Get(ctx, client.ObjectKeyFromObject(active), &terminating); err != nil {
				t.Fatal(err)
			}
			if terminating.DeletionTimestamp.IsZero() {
				t.Fatal("active run was not preempted")
			}
			terminating.Finalizers = nil
			if err := cl.Update(ctx, &terminating); err != nil {
				t.Fatal(err)
			}
			// Foreground deletion is now complete. The pending manual trigger must
			// progress, without opening the recurring schedule in between.
			for range 3 {
				if _, err := r.convergeCronRuntime(ctx, app, template); err != nil {
					t.Fatal(err)
				}
			}
			assertCronRunCanceled(t, app.Status.Runs, active.Name)
			if err := cl.Get(ctx, manualKey, &batchv1.Job{}); err != nil {
				t.Fatalf("replacement did not start after preemption: %v", err)
			}
			var cron batchv1.CronJob
			if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.CronJobName(app.Name)}, &cron); err != nil {
				t.Fatal(err)
			}
			if cron.Spec.Suspend == nil || !*cron.Spec.Suspend {
				t.Error("schedule not paused during manual execution")
			}
		})
	}
}

func assertCronRunCanceled(t *testing.T, runs []appv1alpha1.CronRun, name string) {
	t.Helper()
	for _, run := range runs {
		if run.Name == name && run.Status == appv1alpha1.CronRunCanceled {
			return
		}
	}
	t.Errorf("cancellation for %s not persisted before Job deletion", name)
}

// TestARecordedCancellationKeepsItsFinishTime (w5/121): a preempted run is
// recorded canceled once. A pass that waits for its Pods to go sends no second
// record, so the run keeps the finish time it was first given.
func TestARecordedCancellationKeepsItsFinishTime(t *testing.T) {
	app := cronAppAt(nil, nil)
	app.UID = "cron-preemption-app"
	cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.CronJobName(app.Name), Namespace: app.Namespace, UID: "cron-scheduler"}}
	active := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: app.Name + "-scheduled", Namespace: app.Namespace,
		Labels: map[string]string{labelApp: app.Name}, Finalizers: []string{"test.bex.co/pods-running"},
		OwnerReferences: []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "CronJob", Name: cron.Name, UID: cron.UID, Controller: new(true)}},
	}}
	const canceledAt = "2026-01-02T03:04:05Z"
	app.Status.Runs = []appv1alpha1.CronRun{{Name: active.Name, Status: appv1alpha1.CronRunCanceled, FinishedAt: canceledAt}}
	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, cron, active).WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
	r := wakeReconciler(cl, scheme)

	if pending, err := r.preemptCronRuns(t.Context(), app, cron); err != nil || !pending {
		t.Fatalf("preemptCronRuns = %v, %v; want the run still pending", pending, err)
	}
	if got := app.Status.Runs[0].FinishedAt; got != canceledAt {
		t.Fatalf("the canceled run finished at %s, want the recorded %s", got, canceledAt)
	}
}

// w5/m775: a suspend stops every run in progress, as Render's suspend cancels
// the run in progress: the run the API named, a scheduled run it could not
// name, and the manual run, which preemption for a trigger keeps. Each is
// recorded canceled before its Job is deleted, the named one at the time the
// API recorded the cancel, and the pass comes back until their Pods are gone.
func TestASuspendStopsEveryRunInProgress(t *testing.T) {
	ctx := t.Context()
	scheme := wakeScheme()
	app := cronAppAt(nil, nil)
	app.UID = "cron-suspend-app"
	app.Spec.Suspended = true
	const requestedAt = "2026-12-04T10:00:00.5Z"
	cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.CronJobName(app.Name), Namespace: app.Namespace, UID: "cron-scheduler"}}
	scheduled := func(name string) *batchv1.Job {
		return &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: app.Namespace,
			Labels: map[string]string{labelApp: app.Name}, Finalizers: []string{"test.bex.co/pods-running"},
			OwnerReferences: []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "CronJob", Name: cron.Name, UID: cron.UID, Controller: new(true)}},
		}}
	}
	named, unnamed := scheduled(app.Name+"-29000001"), scheduled(app.Name+"-29000002")
	manual := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt), Namespace: app.Namespace,
		Labels: map[string]string{labelApp: app.Name}, Annotations: map[string]string{annotationManualRunAt: app.Spec.RunAt},
		Finalizers:      []string{"test.bex.co/pods-running"},
		OwnerReferences: []metav1.OwnerReference{{APIVersion: "app.bex.co/v1alpha1", Kind: "App", Name: app.Name, UID: app.UID, Controller: new(true)}},
	}}
	app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: named.Name, RequestedAt: requestedAt}
	app.Status.ManualRunHandledAt = app.Spec.RunAt
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, cron, named, unnamed, manual).WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
	r := wakeReconciler(cl, scheme)
	template := corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelApp: app.Name}}, Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, Containers: []corev1.Container{{Name: "app", Image: "busybox:latest"}}}}

	res, err := r.convergeCronRuntime(ctx, app, template)
	if err != nil {
		t.Fatal(err)
	}
	if res.RequeueAfter != time.Second {
		t.Errorf("requeue = %v while the runs' Pods stop, want 1s", res.RequeueAfter)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	for _, job := range []*batchv1.Job{named, unnamed, manual} {
		var live batchv1.Job
		if err := cl.Get(ctx, client.ObjectKeyFromObject(job), &live); err != nil || live.DeletionTimestamp.IsZero() {
			t.Errorf("run %s was not stopped: %v", job.Name, err)
		}
		assertCronRunCanceled(t, stored.Status.Runs, job.Name)
	}
	if i := slicesIndex(stored.Status.Runs, named.Name); i < 0 || stored.Status.Runs[i].FinishedAt != requestedAt {
		t.Errorf("the named run was recorded %+v, want it finished at the cancel's %s", stored.Status.Runs, requestedAt)
	}

	// The Pods are gone: nothing is left to wait for.
	for _, job := range []*batchv1.Job{named, unnamed, manual} {
		var live batchv1.Job
		if err := cl.Get(ctx, client.ObjectKeyFromObject(job), &live); err != nil {
			t.Fatal(err)
		}
		live.Finalizers = nil
		if err := cl.Update(ctx, &live); err != nil {
			t.Fatal(err)
		}
	}
	if res, err = r.convergeCronRuntime(ctx, app, template); err != nil || res != (ctrl.Result{}) {
		t.Fatalf("settled suspended pass = %+v, %v; want no requeue", res, err)
	}
	for _, job := range []*batchv1.Job{named, unnamed, manual} {
		assertCronRunCanceled(t, app.Status.Runs, job.Name)
	}
}
