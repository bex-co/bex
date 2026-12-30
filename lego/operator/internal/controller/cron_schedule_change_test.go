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
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w3-routine/335: a schedule change writes the last schedule time, then the
// spec. Whichever write fails, the CronJob never holds the new schedule with
// the old time, which would start a slot from before the change, and the next
// pass finishes the change.
func TestAFailedWriteOfAScheduleChangeLeavesNoPassedSlotToRun(t *testing.T) {
	const before, after = "0 13 * * *", "17 13 * * *"
	lastRun := time.Date(2026, 12, 30, 13, 0, 0, 0, time.UTC)
	changed := lastRun.Add(19 * time.Minute)
	retried := changed.Add(5 * time.Second)
	refused := errors.New("the API server is unavailable")
	for _, tc := range []struct {
		name         string
		failStatus   bool
		wantLastTime time.Time
	}{
		{name: "the time is not written", failStatus: true, wantLastTime: lastRun},
		{name: "the spec is not written", wantLastTime: changed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "daily", Namespace: "tea-x", UID: "cron-daily"},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: after},
			}
			cj := &batchv1.CronJob{
				ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.CronJobName(app.Name), Namespace: app.Namespace, CreationTimestamp: metav1.NewTime(lastRun.Add(-time.Hour))},
				Spec:       batchv1.CronJobSpec{Schedule: before, Suspend: new(false)},
				Status:     batchv1.CronJobStatus{LastScheduleTime: new(metav1.NewTime(lastRun))},
			}
			failing := true
			scheme := wakeScheme()
			cl := fake.NewClientBuilder().WithScheme(scheme).
				WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}, &batchv1.CronJob{}).
				WithObjects(app, cj).
				WithInterceptorFuncs(interceptor.Funcs{
					SubResourcePatch: func(ctx context.Context, c client.Client, sub string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
						if _, ok := obj.(*batchv1.CronJob); ok && failing && tc.failStatus {
							return refused
						}
						return c.SubResource(sub).Patch(ctx, obj, patch, opts...)
					},
					Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
						if _, ok := obj.(*batchv1.CronJob); ok && failing {
							return refused
						}
						return c.Update(ctx, obj, opts...)
					},
				}).Build()
			r := wakeReconciler(cl, scheme)
			converge := func(now time.Time) error {
				r.cronNow = func() time.Time { return now }
				_, err := r.convergeCronRuntime(t.Context(), app, cronMissedSlotsTemplate(app.Name))
				return err
			}
			check := func(schedule string, last time.Time) {
				t.Helper()
				var stored batchv1.CronJob
				if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
					t.Fatal(err)
				}
				if stored.Spec.Schedule != schedule || !stored.Status.LastScheduleTime.Time.Equal(last) {
					t.Fatalf("stored schedule %q, last schedule time %v; want %q, %v", stored.Spec.Schedule, stored.Status.LastScheduleTime, schedule, last)
				}
			}

			if err := converge(changed); !errors.Is(err, refused) {
				t.Fatalf("converge error = %v, want the refused write", err)
			}
			check(before, tc.wantLastTime)

			failing = false
			if err := converge(retried); err != nil {
				t.Fatal(err)
			}
			check(after, retried)
		})
	}
}

// w3-routine/335: a pass that reads the CronJob from before a change already
// applied does not move the last schedule time again, which would skip a slot
// the new schedule has named since.
func TestAStaleReadOfAScheduleChangeMovesNothing(t *testing.T) {
	changed := time.Date(2026, 12, 30, 13, 19, 0, 0, time.UTC)
	cj := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{Name: "daily", Namespace: "tea-x"},
		Spec:       batchv1.CronJobSpec{Schedule: "0 13 * * *"},
	}
	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&batchv1.CronJob{}).WithObjects(cj).Build()
	r := wakeReconciler(cl, scheme)

	var stored batchv1.CronJob
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
		t.Fatal(err)
	}
	stale := stored.DeepCopy()
	if err := r.skipPassedSlots(t.Context(), &stored, "20 13 * * *", changed); err != nil {
		t.Fatal(err)
	}
	stored.Spec.Schedule = "20 13 * * *"
	if err := cl.Update(t.Context(), &stored); err != nil {
		t.Fatal(err)
	}

	if err := r.skipPassedSlots(t.Context(), stale, "20 13 * * *", changed.Add(2*time.Minute)); !apierrors.IsConflict(err) {
		t.Fatalf("a stale read's write = %v, want a conflict", err)
	}
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
		t.Fatal(err)
	}
	if !stored.Status.LastScheduleTime.Time.Equal(changed) {
		t.Fatalf("last schedule time = %v, want the change at %v", stored.Status.LastScheduleTime, changed)
	}
}
