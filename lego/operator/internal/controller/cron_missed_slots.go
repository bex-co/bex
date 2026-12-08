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
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// maxMissedCronSlots is the missed-tick ceiling below Kubernetes's hard-coded
// 100-tick TooManyMissedTimes cliff (k8s.io/kubernetes/pkg/controller/cronjob).
// Leaving spec.startingDeadlineSeconds unset preserves Render's single delayed
// run behind an active execution, so any frequent schedule whose run lasts more
// than 100 intervals (valid within Render's 12-hour ActiveDeadlineSeconds)
// would otherwise wedge permanently. Bounding at 50 keeps a wide safety margin
// under 100 while leaving short overlaps untouched.
const maxMissedCronSlots = 50

// cronScheduleParser matches bex-api's 5-field UTC cron contract (no descriptors
// or timezone prefixes), using the same robfig/cron/v3 engine as the Kubernetes
// CronJob controller.
var cronScheduleParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// parseStandardCronSchedule parses a standard 5-field UTC cron expression.
// Rejecting TZ=/CRON_TZ= prefixes avoids robfig/cron's unspaced-prefix panic
// and keeps schedule evaluation strictly in UTC, matching Render and Kubernetes.
func parseStandardCronSchedule(schedule string) (cron.Schedule, bool) {
	trimmed := strings.TrimSpace(schedule)
	if len(strings.Fields(trimmed)) != 5 || strings.HasPrefix(trimmed, "TZ=") || strings.HasPrefix(trimmed, "CRON_TZ=") {
		return nil, false
	}
	sched, err := cronScheduleParser.Parse(trimmed)
	if err != nil {
		return nil, false
	}
	return sched, true
}

// boundedLastScheduleTime evaluates schedule in UTC over (reference, now].
// When at most maxMissed ticks fall in that window, it returns (zero, false) so
// the caller leaves status.lastScheduleTime untouched. When more than maxMissed
// ticks have accumulated, it returns one second before the single most recent
// missed tick — strictly after reference and leaving exactly one missed tick in
// (returned, now], so Kubernetes never hits TooManyMissedTimes and still runs
// Render's single delayed slot once the active Job completes.
func boundedLastScheduleTime(schedule string, reference, now time.Time, maxMissed int) (time.Time, bool) {
	ref := reference.UTC()
	nowUTC := now.UTC()
	// A 5-field cron fires at most once per minute, so > maxMissed ticks in
	// (ref, now] requires strictly more than maxMissed minutes between them.
	if ref.IsZero() || nowUTC.IsZero() || maxMissed < 1 || nowUTC.Sub(ref) <= time.Duration(maxMissed)*time.Minute {
		return time.Time{}, false
	}
	sched, ok := parseStandardCronSchedule(schedule)
	if !ok {
		return time.Time{}, false
	}

	missed := 0
	var lastMissed time.Time
	for t := sched.Next(ref); !t.IsZero() && !t.After(nowUTC); t = sched.Next(t) {
		missed++
		lastMissed = t
		if missed > maxMissed {
			break
		}
	}
	if missed <= maxMissed {
		return time.Time{}, false
	}

	// Binary-search minute boundaries to find the largest tick <= nowUTC in
	// O(log(span)) steps, avoiding linear walks if reference is very stale.
	lo := lastMissed
	hi := nowUTC.Truncate(time.Minute)
	for lo.Before(hi) {
		mid := lo.Add(hi.Sub(lo) / 2).Truncate(time.Minute)
		next := sched.Next(mid)
		if !next.IsZero() && !next.After(hi) {
			lo = next
		} else {
			hi = mid
		}
	}

	bounded := lo.Add(-time.Second)
	if !bounded.After(ref) {
		return time.Time{}, false
	}
	return bounded, true
}

func (r *AppReconciler) nowCron() time.Time {
	if r.cronNow != nil {
		return r.cronNow().UTC()
	}
	return time.Now().UTC()
}

// boundMissedCronSlots advances cj.Status.LastScheduleTime before Kubernetes's
// 100-missed-slot TooManyMissedTimes cliff can permanently halt scheduling,
// leaving exactly one delayed slot pending behind an active scheduled or manual
// run (w22/m846). Call it on a persisted CronJob after
// skipSlotsMissedWhileSuspended so an owner-suspension resume still skips all
// missed slots. Evaluating against the target schedule also bounds missed ticks
// before a schedule change (e.g. daily to every-minute) is written.
func (r *AppReconciler) boundMissedCronSlots(ctx context.Context, cj *batchv1.CronJob, schedule string, now time.Time) error {
	if cj.ResourceVersion == "" && cj.CreationTimestamp.IsZero() {
		return nil
	}
	ref := cj.CreationTimestamp.Time
	if cj.Status.LastScheduleTime != nil {
		ref = cj.Status.LastScheduleTime.Time
	}
	bounded, ok := boundedLastScheduleTime(schedule, ref, now, maxMissedCronSlots)
	if !ok {
		return nil
	}
	before := cj.DeepCopy()
	ts := metav1.NewTime(bounded)
	cj.Status.LastScheduleTime = &ts
	return r.buildPlaneClient().Status().Patch(ctx, cj, client.MergeFrom(before))
}
