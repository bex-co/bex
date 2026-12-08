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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func countMissedCronTicks(t *testing.T, schedule string, ref, now time.Time) (int, time.Time) {
	t.Helper()
	sched, ok := parseStandardCronSchedule(schedule)
	if !ok {
		t.Fatalf("parseStandardCronSchedule(%q) failed unexpectedly", schedule)
	}
	refUTC, nowUTC := ref.UTC(), now.UTC()
	count := 0
	var last time.Time
	for tick := sched.Next(refUTC); !tick.IsZero() && !tick.After(nowUTC); tick = sched.Next(tick) {
		count++
		last = tick
	}
	return count, last
}

func TestBoundedLastScheduleTime(t *testing.T) {
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		schedule       string
		ref            time.Time
		now            time.Time
		maxMissed      int
		wantBounded    bool
		wantLastMissed time.Time
	}{
		{
			name:        "every-minute 0 missed ticks",
			schedule:    "* * * * *",
			ref:         base,
			now:         base.Add(30 * time.Second),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "every-minute 1 missed tick",
			schedule:    "* * * * *",
			ref:         base,
			now:         base.Add(time.Minute),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "every-minute exact threshold 50 missed ticks is no-op",
			schedule:    "* * * * *",
			ref:         base,
			now:         base.Add(50*time.Minute + 30*time.Second),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "every-minute exact minute boundary at 50 ticks is no-op",
			schedule:    "* * * * *",
			ref:         base,
			now:         base.Add(50 * time.Minute),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "every-minute sub-minute ref with exact 50m span (50 ticks) is no-op",
			schedule:    "* * * * *",
			ref:         base.Add(59 * time.Second),
			now:         base.Add(50*time.Minute + 59*time.Second),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:           "every-minute sub-minute ref with 50m+1ms span (51 ticks) bounds",
			schedule:       "* * * * *",
			ref:            base.Add(59*time.Second + 999*time.Millisecond),
			now:            base.Add(51 * time.Minute),
			maxMissed:      maxMissedCronSlots,
			wantBounded:    true,
			wantLastMissed: base.Add(51 * time.Minute),
		},
		{
			name:           "every-minute 51 missed ticks at exact minute boundary",
			schedule:       "* * * * *",
			ref:            base,
			now:            base.Add(51 * time.Minute),
			maxMissed:      maxMissedCronSlots,
			wantBounded:    true,
			wantLastMissed: base.Add(51 * time.Minute),
		},
		{
			name:           "every-minute 51 missed ticks mid-minute",
			schedule:       "* * * * *",
			ref:            base,
			now:            base.Add(51*time.Minute + 42*time.Second),
			maxMissed:      maxMissedCronSlots,
			wantBounded:    true,
			wantLastMissed: base.Add(51 * time.Minute),
		},
		{
			name:           "every-minute 180 missed ticks (3h)",
			schedule:       "* * * * *",
			ref:            base,
			now:            base.Add(3*time.Hour + 17*time.Second),
			maxMissed:      maxMissedCronSlots,
			wantBounded:    true,
			wantLastMissed: base.Add(3 * time.Hour),
		},
		{
			name:           "every-minute 720 missed ticks (12h Render limit)",
			schedule:       "* * * * *",
			ref:            base,
			now:            base.Add(12 * time.Hour),
			maxMissed:      maxMissedCronSlots,
			wantBounded:    true,
			wantLastMissed: base.Add(12 * time.Hour),
		},
		{
			name:        "every-5-minutes 50 missed ticks is no-op",
			schedule:    "*/5 * * * *",
			ref:         base,
			now:         base.Add(250*time.Minute + 4*time.Minute),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:           "every-5-minutes 51 missed ticks",
			schedule:       "*/5 * * * *",
			ref:            base,
			now:            base.Add(255 * time.Minute),
			maxMissed:      maxMissedCronSlots,
			wantBounded:    true,
			wantLastMissed: base.Add(255 * time.Minute),
		},
		{
			name:           "every-5-minutes 132 missed ticks (11h)",
			schedule:       "*/5 * * * *",
			ref:            base,
			now:            base.Add(11*time.Hour + 3*time.Minute),
			maxMissed:      maxMissedCronSlots,
			wantBounded:    true,
			wantLastMissed: base.Add(11 * time.Hour),
		},
		{
			name:           "every-5-minutes 144 missed ticks (12h)",
			schedule:       "*/5 * * * *",
			ref:            base,
			now:            base.Add(12*time.Hour + 2*time.Minute + 10*time.Second),
			maxMissed:      maxMissedCronSlots,
			wantBounded:    true,
			wantLastMissed: base.Add(12 * time.Hour),
		},
		{
			name:        "hourly over 12h (12 missed ticks) is no-op",
			schedule:    "0 * * * *",
			ref:         base,
			now:         base.Add(12*time.Hour + 2*time.Minute),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:           "hourly over 72h (72 missed ticks) bounds to newest hour",
			schedule:       "0 * * * *",
			ref:            base,
			now:            base.Add(72*time.Hour + 15*time.Minute),
			maxMissed:      maxMissedCronSlots,
			wantBounded:    true,
			wantLastMissed: base.Add(72 * time.Hour),
		},
		{
			name:           "stale reference 90 days ago bounds cleanly without linear walk",
			schedule:       "* * * * *",
			ref:            base,
			now:            base.Add(90*24*time.Hour + 45*time.Second),
			maxMissed:      maxMissedCronSlots,
			wantBounded:    true,
			wantLastMissed: base.Add(90 * 24 * time.Hour),
		},
		{
			name:        "invalid schedule is fail-safe no-op",
			schedule:    "99 99 * * *",
			ref:         base,
			now:         base.Add(12 * time.Hour),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "empty schedule is fail-safe no-op",
			schedule:    "",
			ref:         base,
			now:         base.Add(12 * time.Hour),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "descriptor schedule is fail-safe no-op",
			schedule:    "@every 1s",
			ref:         base,
			now:         base.Add(12 * time.Hour),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "malformed TZ prefix without space does not panic",
			schedule:    "TZ=America/Los_Angeles",
			ref:         base,
			now:         base.Add(12 * time.Hour),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "CRON_TZ prefix with 4 fields is rejected",
			schedule:    "CRON_TZ=UTC * * * *",
			ref:         base,
			now:         base.Add(12 * time.Hour),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "impossible date schedule (Feb 31) is fail-safe no-op",
			schedule:    "0 0 31 2 *",
			ref:         base,
			now:         base.Add(12 * time.Hour),
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "now before reference is no-op",
			schedule:    "* * * * *",
			ref:         base.Add(time.Hour),
			now:         base,
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "zero reference is no-op",
			schedule:    "* * * * *",
			ref:         time.Time{},
			now:         base,
			maxMissed:   maxMissedCronSlots,
			wantBounded: false,
		},
		{
			name:        "non-positive maxMissed is no-op",
			schedule:    "* * * * *",
			ref:         base,
			now:         base.Add(12 * time.Hour),
			maxMissed:   0,
			wantBounded: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := boundedLastScheduleTime(tc.schedule, tc.ref, tc.now, tc.maxMissed)
			if ok != tc.wantBounded {
				t.Fatalf("boundedLastScheduleTime(%q) ok = %v (got=%v), want %v", tc.schedule, ok, got, tc.wantBounded)
			}
			if !ok {
				if !got.IsZero() {
					t.Fatalf("expected zero time on no-op, got %v", got)
				}
				return
			}
			want := tc.wantLastMissed.Add(-time.Second)
			if !got.Equal(want) {
				t.Fatalf("bounded = %v, want %v (lastMissed=%v)", got, want, tc.wantLastMissed)
			}
			if got.Location() != time.UTC {
				t.Fatalf("bounded location = %v, want UTC", got.Location())
			}
			if !got.After(tc.ref.UTC()) {
				t.Fatalf("bounded %v must be strictly after reference %v", got, tc.ref)
			}
			if !got.Before(tc.wantLastMissed) {
				t.Fatalf("bounded %v must be strictly before last missed tick %v", got, tc.wantLastMissed)
			}
			// Verify the core invariant: exactly 1 missed tick remains in (bounded, now].
			remaining, lastTick := countMissedCronTicks(t, tc.schedule, got, tc.now)
			if remaining != 1 || !lastTick.Equal(tc.wantLastMissed) {
				t.Fatalf("after bounding to %v, ticks in (bounded, now] = %d (last=%v), want 1 (%v)", got, remaining, lastTick, tc.wantLastMissed)
			}
		})
	}
}

func TestBoundedLastScheduleTimeDSTInvariant(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Skipf("timezone data unavailable: %v", err)
	}
	// 2026-03-08 02:00 PST springs forward to 03:00 PDT in America/Los_Angeles.
	// Cron evaluation must stay in UTC regardless of input time.Location.
	ref := time.Date(2026, 3, 8, 1, 0, 0, 0, loc)  // 09:00:00Z
	now := time.Date(2026, 3, 8, 4, 30, 0, 0, loc) // 11:30:00Z (2h30m = 150 UTC minutes later)

	got, ok := boundedLastScheduleTime("* * * * *", ref, now, maxMissedCronSlots)
	if !ok {
		t.Fatal("expected bounded time across 150 UTC minutes spanning a local DST transition")
	}
	want := time.Date(2026, 3, 8, 11, 29, 59, 0, time.UTC)
	if !got.Equal(want) || got.Location() != time.UTC {
		t.Fatalf("got %v (%v), want %v (UTC)", got, got.Location(), want)
	}
	remaining, lastTick := countMissedCronTicks(t, "* * * * *", got, now)
	if remaining != 1 || !lastTick.Equal(time.Date(2026, 3, 8, 11, 30, 0, 0, time.UTC)) {
		t.Fatalf("remaining ticks = %d (last=%v), want 1 at 11:30:00Z", remaining, lastTick)
	}
}

func cronMissedSlotsTemplate(appName string) corev1.PodTemplateSpec {
	return corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelApp: appName}},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers:    []corev1.Container{{Name: "app", Image: "busybox:latest"}},
		},
	}
}

func TestConvergeCronRuntimeBoundsLongScheduledRun(t *testing.T) {
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	now := base.Add(3*time.Hour + 20*time.Second) // 180 missed ticks on * * * * *

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "every-min", Namespace: "tea-x", UID: "cron-bound-sched"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *"},
	}
	cj := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:              appv1alpha1.CronJobName(app.Name),
			Namespace:         app.Namespace,
			UID:               "cj-sched",
			CreationTimestamp: metav1.NewTime(base),
		},
		Spec: batchv1.CronJobSpec{Schedule: app.Spec.Schedule, Suspend: new(false)},
	}
	lastSched := metav1.NewTime(base)
	cj.Status.LastScheduleTime = &lastSched

	scheduledJob := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:            app.Name + "-29419200",
			Namespace:       app.Namespace,
			Labels:          map[string]string{labelApp: app.Name},
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(cj, batchv1.SchemeGroupVersion.WithKind("CronJob"))},
		},
		Status: batchv1.JobStatus{Active: 1},
	}

	statusPatches := 0
	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}, &batchv1.CronJob{}).
		WithObjects(app, cj, scheduledJob).
		WithInterceptorFuncs(interceptor.Funcs{
			SubResourcePatch: func(ctx context.Context, c client.Client, subResourceName string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
				if _, ok := obj.(*batchv1.CronJob); ok && subResourceName == "status" {
					statusPatches++
				}
				return c.SubResource(subResourceName).Patch(ctx, obj, patch, opts...)
			},
		}).Build()

	r := wakeReconciler(cl, scheme)
	r.cronNow = func() time.Time { return now }
	template := cronMissedSlotsTemplate(app.Name)

	res, err := r.convergeCronRuntime(t.Context(), app, template)
	if err != nil {
		t.Fatal(err)
	}
	if res.RequeueAfter <= 0 || res.RequeueAfter > time.Minute {
		t.Fatalf("active scheduled run RequeueAfter = %v, want (0, 1m]", res.RequeueAfter)
	}
	if statusPatches != 1 {
		t.Fatalf("status patches = %d, want 1", statusPatches)
	}

	var stored batchv1.CronJob
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
		t.Fatal(err)
	}
	wantBounded := base.Add(3 * time.Hour).Add(-time.Second)
	if stored.Status.LastScheduleTime == nil || !stored.Status.LastScheduleTime.Time.Equal(wantBounded) {
		t.Fatalf("LastScheduleTime = %v, want %v", stored.Status.LastScheduleTime, wantBounded)
	}
	remaining, lastTick := countMissedCronTicks(t, app.Spec.Schedule, stored.Status.LastScheduleTime.Time, now)
	if remaining != 1 || !lastTick.Equal(base.Add(3*time.Hour)) {
		t.Fatalf("remaining missed ticks = %d (last=%v), want 1 at %v", remaining, lastTick, base.Add(3*time.Hour))
	}

	// Completing the scheduled Job and reconciling a few seconds later does not
	// re-patch LastScheduleTime and keeps the single delayed slot pending.
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(scheduledJob), scheduledJob); err != nil {
		t.Fatal(err)
	}
	scheduledJob.Status.Active = 0
	scheduledJob.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := cl.Status().Update(t.Context(), scheduledJob); err != nil {
		t.Fatal(err)
	}
	now = now.Add(15 * time.Second)
	if _, err := r.convergeCronRuntime(t.Context(), app, template); err != nil {
		t.Fatal(err)
	}
	if statusPatches != 1 {
		t.Fatalf("expected no redundant status patch after bounding, got %d patches", statusPatches)
	}
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
		t.Fatal(err)
	}
	if *stored.Spec.Suspend {
		t.Fatal("schedule must stay active after scheduled Job completes")
	}
	remaining, _ = countMissedCronTicks(t, app.Spec.Schedule, stored.Status.LastScheduleTime.Time, now)
	if remaining != 1 {
		t.Fatalf("after completion remaining ticks = %d, want 1", remaining)
	}
}

func TestConvergeCronRuntimeBoundsTwelveHourEveryMinuteRunThroughout(t *testing.T) {
	// Walk Render's full 12-hour ActiveDeadlineSeconds minute-by-minute on
	// * * * * * using only the controller's own RequeueAfter cadence (no
	// external events). Missed ticks must stay strictly below Kubernetes's
	// 100-tick cliff at every instant and never drop below 1 once the first
	// tick passes.
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	now := base

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "twelve-hour", Namespace: "tea-x", UID: "cron-12h"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *"},
	}
	lastSched := metav1.NewTime(base)
	cj := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:              appv1alpha1.CronJobName(app.Name),
			Namespace:         app.Namespace,
			UID:               "cj-12h",
			CreationTimestamp: metav1.NewTime(base),
		},
		Spec:   batchv1.CronJobSpec{Schedule: app.Spec.Schedule, Suspend: new(false)},
		Status: batchv1.CronJobStatus{LastScheduleTime: &lastSched},
	}

	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}, &batchv1.CronJob{}).
		WithObjects(app, cj).Build()
	r := wakeReconciler(cl, scheme)
	r.cronNow = func() time.Time { return now }
	template := cronMissedSlotsTemplate(app.Name)

	end := base.Add(12 * time.Hour)
	for !now.After(end) {
		res, err := r.convergeCronRuntime(t.Context(), app, template)
		if err != nil {
			t.Fatalf("at %v: %v", now, err)
		}
		if res.RequeueAfter <= 0 || res.RequeueAfter > time.Minute {
			t.Fatalf("at %v: RequeueAfter = %v, want (0, 1m]", now, res.RequeueAfter)
		}
		var stored batchv1.CronJob
		if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
			t.Fatal(err)
		}
		missed, _ := countMissedCronTicks(t, app.Spec.Schedule, stored.Status.LastScheduleTime.Time, now)
		if missed > maxMissedCronSlots {
			t.Fatalf("at %v: missed ticks = %d, exceeded maxMissedCronSlots=%d (cliff is 100)", now, missed, maxMissedCronSlots)
		}
		if now.After(base) && missed < 1 {
			t.Fatalf("at %v: missed ticks = %d, dropped Render's delayed run", now, missed)
		}
		now = now.Add(res.RequeueAfter)
	}
}

func TestConvergeCronRuntimeBoundsLongManualRunBeforeUnpause(t *testing.T) {
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	now := base.Add(3*time.Hour + 10*time.Second) // 180 missed ticks on * * * * *
	const runAt = "2026-12-08T00:00:00Z"

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "manual-3h", Namespace: "tea-x", UID: "cron-manual-3h"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *", RunAt: runAt},
		Status:     appv1alpha1.AppStatus{ManualRunHandledAt: runAt},
	}
	lastSched := metav1.NewTime(base)
	cj := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:              appv1alpha1.CronJobName(app.Name),
			Namespace:         app.Namespace,
			UID:               "cj-manual-3h",
			CreationTimestamp: metav1.NewTime(base),
		},
		Spec:   batchv1.CronJobSpec{Schedule: app.Spec.Schedule, Suspend: new(true)},
		Status: batchv1.CronJobStatus{LastScheduleTime: &lastSched},
	}
	manualJob := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:            appv1alpha1.ManualCronRunJobName(app.Name, runAt),
			Namespace:       app.Namespace,
			Labels:          map[string]string{labelApp: app.Name},
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(app, appv1alpha1.SchemeGroupVersion.WithKind("App"))},
		},
		Status: batchv1.JobStatus{Active: 1},
	}

	unpauseChecked := false
	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}, &batchv1.CronJob{}).
		WithObjects(app, cj, manualJob).
		WithInterceptorFuncs(interceptor.Funcs{
			Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				if updated, ok := obj.(*batchv1.CronJob); ok && updated.Spec.Suspend != nil && !*updated.Spec.Suspend {
					unpauseChecked = true
					// Verify LastScheduleTime is already bounded BEFORE Suspend flips to false.
					var live batchv1.CronJob
					if err := c.Get(ctx, client.ObjectKeyFromObject(updated), &live); err != nil {
						t.Errorf("reading CronJob before unpause: %v", err)
					} else if live.Status.LastScheduleTime == nil {
						t.Errorf("unpausing CronJob with nil LastScheduleTime")
					} else {
						missed, _ := countMissedCronTicks(t, app.Spec.Schedule, live.Status.LastScheduleTime.Time, now)
						if missed != 1 {
							t.Errorf("unpausing CronJob with %d missed ticks, want 1", missed)
						}
					}
				}
				return c.Update(ctx, obj, opts...)
			},
		}).Build()

	r := wakeReconciler(cl, scheme)
	r.cronNow = func() time.Time { return now }
	template := cronMissedSlotsTemplate(app.Name)

	// While manual Job is still active, schedule stays paused and requeues every 10s.
	res, err := r.convergeCronRuntime(t.Context(), app, template)
	if err != nil {
		t.Fatal(err)
	}
	if res.RequeueAfter != 10*time.Second {
		t.Fatalf("active manual run RequeueAfter = %v, want 10s", res.RequeueAfter)
	}
	var stored batchv1.CronJob
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
		t.Fatal(err)
	}
	if !*stored.Spec.Suspend {
		t.Fatal("schedule must remain suspended while manual Job is active")
	}
	wantAt3h := base.Add(3 * time.Hour).Add(-time.Second)
	if stored.Status.LastScheduleTime == nil || !stored.Status.LastScheduleTime.Time.Equal(wantAt3h) {
		t.Fatalf("LastScheduleTime during active manual run = %v, want %v", stored.Status.LastScheduleTime, wantAt3h)
	}

	// Jump another 3 hours (180 more ticks) and complete the manual Job in one step:
	// boundMissedCronSlots must patch LastScheduleTime BEFORE CreateOrUpdate unpauses.
	now = now.Add(3 * time.Hour)
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(manualJob), manualJob); err != nil {
		t.Fatal(err)
	}
	manualJob.Status.Active = 0
	manualJob.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := cl.Status().Update(t.Context(), manualJob); err != nil {
		t.Fatal(err)
	}
	if _, err := r.convergeCronRuntime(t.Context(), app, template); err != nil {
		t.Fatal(err)
	}
	if !unpauseChecked {
		t.Fatal("expected CronJob Update flipping Suspend=false")
	}
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
		t.Fatal(err)
	}
	if *stored.Spec.Suspend {
		t.Fatal("schedule should unpause once manual Job completes")
	}
	wantAt6h := base.Add(6 * time.Hour).Add(-time.Second)
	if stored.Status.LastScheduleTime == nil || !stored.Status.LastScheduleTime.Time.Equal(wantAt6h) {
		t.Fatalf("LastScheduleTime after manual run completion = %v, want %v", stored.Status.LastScheduleTime, wantAt6h)
	}
}

func TestConvergeCronRuntimeBoundsNilLastScheduleTimeUsingCreationTimestamp(t *testing.T) {
	// A */5 * * * * cron created 11 hours ago (132 missed ticks) with
	// LastScheduleTime == nil during a long first manual run falls back to
	// CreationTimestamp, matching Kubernetes's own reference-time rule.
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	now := base.Add(11*time.Hour + 2*time.Minute)
	const runAt = "2026-12-08T00:00:00Z"

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "every-5m", Namespace: "tea-x", UID: "cron-5m-first"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "*/5 * * * *", RunAt: runAt},
		Status:     appv1alpha1.AppStatus{ManualRunHandledAt: runAt},
	}
	cj := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:              appv1alpha1.CronJobName(app.Name),
			Namespace:         app.Namespace,
			UID:               "cj-5m-first",
			CreationTimestamp: metav1.NewTime(base),
		},
		Spec: batchv1.CronJobSpec{Schedule: app.Spec.Schedule, Suspend: new(true)},
	}
	manualJob := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:            appv1alpha1.ManualCronRunJobName(app.Name, runAt),
			Namespace:       app.Namespace,
			Labels:          map[string]string{labelApp: app.Name},
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(app, appv1alpha1.SchemeGroupVersion.WithKind("App"))},
		},
		Status: batchv1.JobStatus{Active: 1},
	}

	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}, &batchv1.CronJob{}).
		WithObjects(app, cj, manualJob).Build()
	r := wakeReconciler(cl, scheme)
	r.cronNow = func() time.Time { return now }

	if _, err := r.convergeCronRuntime(t.Context(), app, cronMissedSlotsTemplate(app.Name)); err != nil {
		t.Fatal(err)
	}
	var stored batchv1.CronJob
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
		t.Fatal(err)
	}
	wantBounded := base.Add(11 * time.Hour).Add(-time.Second)
	if stored.Status.LastScheduleTime == nil || !stored.Status.LastScheduleTime.Time.Equal(wantBounded) {
		t.Fatalf("LastScheduleTime = %v, want %v", stored.Status.LastScheduleTime, wantBounded)
	}
	remaining, lastTick := countMissedCronTicks(t, app.Spec.Schedule, stored.Status.LastScheduleTime.Time, now)
	if remaining != 1 || !lastTick.Equal(base.Add(11*time.Hour)) {
		t.Fatalf("remaining ticks = %d (last=%v), want 1 at %v", remaining, lastTick, base.Add(11*time.Hour))
	}
}

func TestConvergeCronRuntimeLeavesShortOverlapUntouched(t *testing.T) {
	// An hourly cron whose run overlaps the next tick by 2 minutes (1 missed
	// tick <= 50) must NOT patch LastScheduleTime at all.
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	now := base.Add(time.Hour + 2*time.Minute)

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "hourly-overlap", Namespace: "tea-x", UID: "cron-hourly"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "0 * * * *"},
	}
	lastSched := metav1.NewTime(base)
	cj := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:              appv1alpha1.CronJobName(app.Name),
			Namespace:         app.Namespace,
			UID:               "cj-hourly",
			CreationTimestamp: metav1.NewTime(base),
		},
		Spec:   batchv1.CronJobSpec{Schedule: app.Spec.Schedule, Suspend: new(false)},
		Status: batchv1.CronJobStatus{LastScheduleTime: &lastSched},
	}

	statusPatches := 0
	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}, &batchv1.CronJob{}).
		WithObjects(app, cj).
		WithInterceptorFuncs(interceptor.Funcs{
			SubResourcePatch: func(ctx context.Context, c client.Client, subResourceName string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
				if _, ok := obj.(*batchv1.CronJob); ok && subResourceName == "status" {
					statusPatches++
				}
				return c.SubResource(subResourceName).Patch(ctx, obj, patch, opts...)
			},
		}).Build()
	r := wakeReconciler(cl, scheme)
	r.cronNow = func() time.Time { return now }

	if _, err := r.convergeCronRuntime(t.Context(), app, cronMissedSlotsTemplate(app.Name)); err != nil {
		t.Fatal(err)
	}
	if statusPatches != 0 {
		t.Fatalf("status patches = %d, want 0 for 1 missed hourly tick", statusPatches)
	}
	var stored batchv1.CronJob
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
		t.Fatal(err)
	}
	if !stored.Status.LastScheduleTime.Time.Equal(base) {
		t.Fatalf("LastScheduleTime = %v, want unchanged %v", stored.Status.LastScheduleTime, base)
	}
}

func TestConvergeCronRuntimeOwnerResumeAfterFiveHoursSkipsAllMissedSlots(t *testing.T) {
	// An owner-suspended * * * * * cron resumed after 5 hours (300 missed ticks)
	// must skip ALL missed slots (LastScheduleTime == now), not leave 1 delayed tick.
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	now := base.Add(5*time.Hour + 15*time.Second)

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "resume-5h", Namespace: "tea-x", UID: "cron-resume-5h"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *", Suspended: false},
	}
	lastSched := metav1.NewTime(base)
	cj := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:              appv1alpha1.CronJobName(app.Name),
			Namespace:         app.Namespace,
			UID:               "cj-resume-5h",
			CreationTimestamp: metav1.NewTime(base),
			Annotations:       map[string]string{annotationCronUserSuspended: "true"},
		},
		Spec:   batchv1.CronJobSpec{Schedule: app.Spec.Schedule, Suspend: new(true)},
		Status: batchv1.CronJobStatus{LastScheduleTime: &lastSched},
	}

	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}, &batchv1.CronJob{}).
		WithObjects(app, cj).Build()
	r := wakeReconciler(cl, scheme)
	r.cronNow = func() time.Time { return now }

	if _, err := r.convergeCronRuntime(t.Context(), app, cronMissedSlotsTemplate(app.Name)); err != nil {
		t.Fatal(err)
	}
	var stored batchv1.CronJob
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
		t.Fatal(err)
	}
	if *stored.Spec.Suspend || stored.Annotations[annotationCronUserSuspended] != "" {
		t.Fatalf("after resume: suspend=%v annotations=%v, want active and unmarked", *stored.Spec.Suspend, stored.Annotations)
	}
	if stored.Status.LastScheduleTime == nil || !stored.Status.LastScheduleTime.Time.Equal(now) {
		t.Fatalf("LastScheduleTime = %v, want %v (all missed slots skipped)", stored.Status.LastScheduleTime, now)
	}
	remaining, _ := countMissedCronTicks(t, app.Spec.Schedule, stored.Status.LastScheduleTime.Time, now)
	if remaining != 0 {
		t.Fatalf("remaining missed ticks after owner resume = %d, want 0", remaining)
	}
}

func TestConvergeCronRuntimeBoundsWhenScheduleTightens(t *testing.T) {
	// Tightening a daily cron (last scheduled 10h ago) to * * * * * must bound
	// LastScheduleTime against the new schedule before writing the updated spec.
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	now := base.Add(10*time.Hour + 5*time.Second)

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "tighten", Namespace: "tea-x", UID: "cron-tighten"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *"},
	}
	lastSched := metav1.NewTime(base)
	cj := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:              appv1alpha1.CronJobName(app.Name),
			Namespace:         app.Namespace,
			UID:               "cj-tighten",
			CreationTimestamp: metav1.NewTime(base),
		},
		Spec:   batchv1.CronJobSpec{Schedule: "0 0 * * *", Suspend: new(false)},
		Status: batchv1.CronJobStatus{LastScheduleTime: &lastSched},
	}

	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}, &batchv1.CronJob{}).
		WithObjects(app, cj).Build()
	r := wakeReconciler(cl, scheme)
	r.cronNow = func() time.Time { return now }

	if _, err := r.convergeCronRuntime(t.Context(), app, cronMissedSlotsTemplate(app.Name)); err != nil {
		t.Fatal(err)
	}
	var stored batchv1.CronJob
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(cj), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Spec.Schedule != "* * * * *" {
		t.Fatalf("Schedule = %q, want * * * * *", stored.Spec.Schedule)
	}
	wantBounded := base.Add(10 * time.Hour).Add(-time.Second)
	if stored.Status.LastScheduleTime == nil || !stored.Status.LastScheduleTime.Time.Equal(wantBounded) {
		t.Fatalf("LastScheduleTime = %v, want %v", stored.Status.LastScheduleTime, wantBounded)
	}
}
