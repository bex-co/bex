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
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
)

// w37/069: Render's build_* and pre_deploy_* events read their time to the
// microsecond, trailing zeros trimmed (…T04:20:07.5311Z, read live
// 2026-12-29), and so does what the operator records of those steps.
func TestStepTimeKeepsTheMicrosecond(t *testing.T) {
	pst := time.FixedZone("PST", -8*60*60)
	for _, tc := range []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 12, 28, 20, 20, 7, 531100999, pst), "2026-12-29T04:20:07.5311Z"},
		{time.Date(2026, 12, 29, 4, 20, 8, 373257000, time.UTC), "2026-12-29T04:20:08.373257Z"},
		{time.Date(2026, 12, 29, 4, 21, 14, 0, time.UTC), "2026-12-29T04:21:14Z"},
		{time.Date(2026, 12, 29, 4, 21, 14, 999, time.UTC), "2026-12-29T04:21:14Z"},
	} {
		if got := stepTime(tc.at); got != tc.want {
			t.Errorf("stepTime(%s) = %q, want %q", tc.at.Format(time.RFC3339Nano), got, tc.want)
		}
	}
}

// A step's end as Kubernetes keeps it is a whole second, reported about a
// second late. The operator's read as it is reported dates it to the
// microsecond; a late read keeps Kubernetes' second.
func TestStepEndReadsTheOperatorsClockAsTheEndIsReported(t *testing.T) {
	end := time.Date(2026, 12, 29, 4, 20, 14, 0, time.UTC)
	started := end.Add(-6*time.Second + 373257*time.Microsecond)
	for name, tc := range map[string]struct {
		end, seen, start, want time.Time
	}{
		"read in its second":                {end, end.Add(208403 * time.Microsecond), started, end.Add(208403 * time.Microsecond)},
		"read at its second":                {end, end, started, end},
		"read as the kubelet reports it":    {end, end.Add(1240 * time.Millisecond), started, end.Add(1240 * time.Millisecond)},
		"read at the end of the report lag": {end, end.Add(3*time.Second - time.Microsecond), started, end.Add(3*time.Second - time.Microsecond)},
		"read past the report lag":          {end, end.Add(3 * time.Second), started, end},
		"read by a restarted manager":       {end, end.Add(4 * time.Minute), started, end},
		"read by a clock behind the end's":  {end, end.Add(-30 * time.Millisecond), started, end},
		// A step that began late in the second it ended: Kubernetes' second
		// reads before the start, which the operator's clock dated.
		"read late, ended in the second it began": {end, end.Add(5 * time.Second), end.Add(700 * time.Millisecond), end.Add(700 * time.Millisecond)},
		"read late, an unknown start":             {end, end.Add(5 * time.Second), time.Time{}, end},
	} {
		if got := stepEnd(tc.end, tc.seen, tc.start); !got.Equal(tc.want) {
			t.Errorf("%s: stepEnd = %s, want %s", name, got.Format(time.RFC3339Nano), tc.want.Format(time.RFC3339Nano))
		}
	}
}

// expectReadWithin checks recorded, the end of a step Kubernetes ended at
// second, as a pass between before and after read it: that pass's clock when
// it read the end as it was reported, Kubernetes' second when it read it late.
func expectReadWithin(t *testing.T, recorded string, second, before, after time.Time) {
	t.Helper()
	got, err := time.Parse(time.RFC3339Nano, recorded)
	if err != nil {
		t.Fatalf("recorded end %q: %v", recorded, err)
	}
	lagEnd := second.Add(time.Second + endReportLag)
	switch {
	case after.Before(lagEnd):
		if got.Before(before.Truncate(time.Microsecond)) || got.After(after) || !strings.Contains(recorded, ".") {
			t.Fatalf("recorded end %q, want the reading pass's clock, between %s and %s", recorded, stepTime(before), stepTime(after))
		}
	case !before.Before(lagEnd):
		if recorded != stepTime(second) {
			t.Fatalf("recorded end %q read late, want Kubernetes' %s", recorded, stepTime(second))
		}
	}
}

// A build that succeeded ends at its push: to the microsecond the pass that
// read the push as it was reported took it at, as Render's build_ended of a
// succeeded build reads (w37/069), and at the push's own second when the pass
// read it late (w6/m123).
func TestASucceededBuildEndsAtThePassThatReadItsPush(t *testing.T) {
	for name, ago := range map[string]time.Duration{"read as reported": 0, "read late": 10 * time.Second} {
		t.Run(name, func(t *testing.T) {
			app := activeApp("tea-push-fraction")
			app.UID = "uid-web"
			r, cl, nn := lifecycleFixture(t, app)
			buildingReleaseTwo(t, r, cl, nn)
			job := ownBuildJob(t, cl, nn)
			pushed := time.Now().Truncate(time.Second).Add(-ago) // the kubelet's whole second
			started := pushed.Add(-2 * time.Minute)
			job.Status.StartTime = &metav1.Time{Time: started}
			if err := cl.Status().Update(context.Background(), job); err != nil {
				t.Fatal(err)
			}
			writeBuildPod(t, cl, job, corev1.PodStatus{
				Phase:                 corev1.PodSucceeded,
				InitContainerStatuses: []corev1.ContainerStatus{phaseTerminated("buildkit", 0, "Completed", started, pushed.Add(-time.Minute))},
				ContainerStatuses:     []corev1.ContainerStatus{phaseTerminated("push", 0, "Completed", pushed.Add(-time.Minute), pushed)},
			})
			before := time.Now()
			reconcileOnce(t, r, nn)
			after := time.Now()

			run := liveApp(t, cl, nn).Status.BuildRun
			if run == nil || run.Generation != 2 || run.StartedAt != stepTime(started) {
				t.Fatalf("buildRun = %+v, want release 2's window from %s", run, stepTime(started))
			}
			expectReadWithin(t, run.FinishedAt, pushed, before, after)
		})
	}
}

// A failed build keeps its Job's whole second, however promptly it is read,
// as Render's build_ended of a failed build reads (…T04:21:14Z, w37/069).
func TestAFailedBuildKeepsItsJobsWholeSecond(t *testing.T) {
	app := activeApp("tea-failed-whole")
	app.UID = "uid-web"
	r, cl, nn := lifecycleFixture(t, app)
	buildingReleaseTwo(t, r, cl, nn)
	failOwnBuild(t, cl, nn)
	_, _ = r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn}) // a failed build answers its error

	run := liveApp(t, cl, nn).Status.BuildRun
	if run == nil || run.Generation != 2 || run.FinishedAt == "" {
		t.Fatalf("buildRun = %+v, want release 2's window", run)
	}
	if strings.Contains(run.FinishedAt, ".") {
		t.Fatalf("failed build's end = %q, want the Job's whole second", run.FinishedAt)
	}
}

// A pre-deploy step starts at the microsecond its launch was recorded, and
// ends at the one the pass that read its Job's end as it was reported took,
// the moment its verdict settled, as Render's pre_deploy_started and
// pre_deploy_ended read (w37/069).
func TestAPreDeployStepKeepsTheOperatorsMicrosecond(t *testing.T) {
	for name, succeeded := range map[string]bool{"succeeded": true, "failed": false} {
		t.Run(name, func(t *testing.T) {
			app := stepApp(1, "", "echo regular", false, nil)
			cl, _, _ := runStep(t, app)
			launched := storedApp(t, cl, app).Status.PreDeploy
			if launched == nil || launched.LaunchedAt == nil || launched.StartedAt != stepTime(launched.LaunchedAt.Time) || !strings.Contains(launched.StartedAt, ".") {
				t.Fatalf("launched step = %+v, want its start at its launch's microsecond", launched)
			}

			key := client.ObjectKey{Namespace: stepNamespace, Name: predeploy.JobName("web", "gen-1")}
			endJob(t, cl, key, succeeded)
			job, _ := storedJob(t, cl, key)
			ended := jobFinishedAt(job, time.Time{}) // the Job's whole second
			r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			before := time.Now()
			_, _, _ = r.reconcilePreDeploy(context.Background(), app, stepImage, 3000)
			after := time.Now()

			pd := storedApp(t, cl, app).Status.PreDeploy
			if pd == nil || pd.SettledAt == nil || pd.StartedAt != launched.StartedAt {
				t.Fatalf("settled step = %+v, want its verdict with the start it launched at", pd)
			}
			if ended.IsZero() || ended.Nanosecond() != 0 {
				t.Fatalf("setup: the Job ended at %s, want a whole second", ended)
			}
			expectReadWithin(t, pd.FinishedAt, ended, before, after)
			if after.Before(ended.Add(time.Second+endReportLag)) && pd.FinishedAt != stepTime(pd.SettledAt.Time) {
				t.Fatalf("step end %q, want the settling pass's %q", pd.FinishedAt, stepTime(pd.SettledAt.Time))
			}
		})
	}
}
