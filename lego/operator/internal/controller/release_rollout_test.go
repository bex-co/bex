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
	"slices"
	"strconv"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// rolloutTemplate is a serving template labelled with rev.
func rolloutTemplate(rev string) corev1.PodTemplateSpec {
	return corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelRevision: rev}}}
}

// w32/m560: the first write of a release's own template starts its record,
// once. A resync, a cancel's revert to an older release and a template that is
// not the release's own leave it; a newer release replaces it. Whether the
// instance names its command (w32/m575) is decided with the start.
func TestStampReleaseRolloutStartsEachReleasesRecordOnce(t *testing.T) {
	t0 := time.Date(2026, 11, 22, 9, 11, 43, 123456000, time.UTC)
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{ReleaseGeneration: 4}}

	stampReleaseRollout(app, rolloutTemplate("rev-3"), "npm start", true, 1, t0)
	if app.Status.ReleaseRollout != nil {
		t.Fatalf("the served release's template stamped release 4: %+v", app.Status.ReleaseRollout)
	}
	stampReleaseRollout(app, rolloutTemplate("rev-4"), "npm start", true, 1, t0)
	want := appv1alpha1.ReleaseRolloutStatus{Generation: 4, StartedAt: metav1.NewMicroTime(t0), Command: "npm start", WebConcurrency: 1, InstanceAnnounces: true}
	if rec := app.Status.ReleaseRollout; rec == nil || rec.Generation != want.Generation || !rec.StartedAt.Equal(&want.StartedAt) ||
		rec.Command != want.Command || rec.WebConcurrency != want.WebConcurrency || rec.InstanceAnnounces != want.InstanceAnnounces {
		t.Fatalf("first write: record = %+v, want %+v", rec, want)
	}
	app.Status.ReleaseRollout.AppStarts = []metav1.Time{metav1.NewTime(t0.Add(9 * time.Second).Truncate(time.Second))}

	stampReleaseRollout(app, rolloutTemplate("rev-4"), "node other.js", false, 2, t0.Add(time.Minute))
	if rec := app.Status.ReleaseRollout; !rec.StartedAt.Equal(&want.StartedAt) || rec.Command != "npm start" || len(rec.AppStarts) != 1 ||
		!rec.InstanceAnnounces {
		t.Fatalf("a resync moved the record: %+v", rec)
	}

	app.Status.ReleaseGeneration = 3
	stampReleaseRollout(app, rolloutTemplate("rev-3"), "npm start", false, 1, t0.Add(2*time.Minute))
	if rec := app.Status.ReleaseRollout; rec.Generation != 4 || !rec.StartedAt.Equal(&want.StartedAt) || !rec.InstanceAnnounces {
		t.Fatalf("a revert to release 3 restamped the record: %+v", rec)
	}

	app.Status.ReleaseGeneration = 5
	stampReleaseRollout(app, rolloutTemplate("rev-5"), "", true, 0, t0.Add(3*time.Minute))
	if rec := app.Status.ReleaseRollout; rec.Generation != 5 || !rec.StartedAt.Time.Equal(t0.Add(3*time.Minute)) ||
		rec.Command != "" || rec.WebConcurrency != 0 || len(rec.AppStarts) != 0 || rec.InstanceAnnounces {
		t.Fatalf("a newer release must replace the record whole, and a launch with no command announces nothing: %+v", rec)
	}

	app.Status.ReleaseGeneration = 6
	stampReleaseRollout(app, rolloutTemplate("rev-6"), "npm start", false, 1, t0.Add(4*time.Minute))
	if rec := app.Status.ReleaseRollout; rec.Generation != 6 || rec.Command != "npm start" || rec.InstanceAnnounces {
		t.Fatalf("a release on an image built before native-init's line must keep the narrated line: %+v", rec)
	}
}

// w32/m560: Render's `==> Running '<command>'` names a native runtime's start
// command, as configured; a Docker or prebuilt image's program is not named,
// with or without a Docker Command.
func TestNativeLaunchCommandIsOnlyANativeImagesStartCommand(t *testing.T) {
	const command = "uvicorn app.main:app --host 0.0.0.0 --port $PORT"
	const built = "zot/web@sha256:a"
	source := func(runtime, builder string) *appv1alpha1.App {
		return &appv1alpha1.App{Spec: appv1alpha1.AppSpec{
			Repo: "https://github.com/x/y", Runtime: runtime, Builder: builder, StartCommand: command,
		}}
	}
	prebuilt := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Image: "docker.io/library/python:3.13", StartCommand: command}}
	for _, tc := range []struct {
		name   string
		app    *appv1alpha1.App
		image  string
		launch launchMode
		want   string
	}{
		{"a native build's CMD", source("python", ""), built, launchUnknown, command},
		{"a native image recorded as launching its own CMD", source("python", ""), built, launchImage, command},
		{"a native image given the command as arguments", source("docker", ""), built, launchNativeArgs, command},
		{"a native build without a start command", &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Repo: "https://github.com/x/y", Runtime: "node"}}, built, launchUnknown, ""},
		{"a Dockerfile build's Docker Command", source("docker", ""), built, launchUnknown, ""},
		{"a recorded shell launch", source("python", ""), built, launchShell, ""},
		{"a prebuilt image's Docker Command", prebuilt, prebuilt.Spec.Image, launchUnknown, ""},
	} {
		if got := nativeLaunchCommand(tc.app, tc.image, tc.launch); got != tc.want {
			t.Errorf("%s: command = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// appPod is a pod of revision whose app container shows state and, after a
// restart, last.
func appPod(name, revision string, state, last corev1.ContainerState) corev1.Pod {
	return corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{labelRevision: revision}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{
			{Name: appContainerName, State: state, LastTerminationState: last},
		}},
	}
}

func runningSince(t time.Time) corev1.ContainerState {
	return corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(t)}}
}

func exitedRun(started, finished time.Time) corev1.ContainerState {
	return exitedRunWith(1, "", started, finished)
}

func exitedRunWith(code int32, reason string, started, finished time.Time) corev1.ContainerState {
	return corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
		ExitCode: code, Reason: reason, StartedAt: metav1.NewTime(started), FinishedAt: metav1.NewTime(finished),
	}}
}

// startTimes is starts as time values, for comparison.
func startTimes(starts []metav1.Time) []time.Time {
	out := make([]time.Time, 0, len(starts))
	for _, s := range starts {
		out = append(out, s.UTC())
	}
	return out
}

// w32/m560: each run of the release's app container is one start, read from
// its current state and, after a restart, the run before. Another release's
// pods, a pod being deleted and a sidecar are not the release's app.
func TestWithAppStartsReadsEachRunOfTheReleasesAppContainerOnce(t *testing.T) {
	t0 := time.Date(2026, 11, 22, 22, 14, 58, 0, time.UTC)
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	none := corev1.ContainerState{}

	deleting := appPod("web-gone", "rev-4", runningSince(at(1)), none)
	deleting.DeletionTimestamp = &metav1.Time{Time: at(30)}
	sidecar := appPod("web-side", "rev-4", none, none)
	sidecar.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "health", State: runningSince(at(2))}}
	pods := []corev1.Pod{
		appPod("web-old", "rev-3", runningSince(at(-600)), none),
		deleting,
		sidecar,
		appPod("web-a", "rev-4", runningSince(at(8)), exitedRun(at(0), at(4))),
		appPod("web-b", "rev-4", exitedRun(at(0), at(5)), none),
	}
	got := withAppStarts(nil, pods, "rev-4")
	if want := []time.Time{at(0), at(8)}; !equalTimes(startTimes(got), want) {
		t.Fatalf("starts = %v, want %v: the first run once, then the restart", startTimes(got), want)
	}
	if again := withAppStarts(got, pods, "rev-4"); &again[0] != &got[0] || len(again) != len(got) {
		t.Fatalf("an unchanged reading must return the record itself, got %v", startTimes(again))
	}

	// A start read late is placed in order, and the oldest are kept.
	full := make([]metav1.Time, 0, appv1alpha1.MaxReleaseRolloutAppStarts-1)
	for i := range appv1alpha1.MaxReleaseRolloutAppStarts - 1 {
		full = append(full, metav1.NewTime(at(100+i)))
	}
	got = withAppStarts(full, []corev1.Pod{appPod("web-a", "rev-4", runningSince(at(500)), exitedRun(at(50), at(60)))}, "rev-4")
	if len(got) != appv1alpha1.MaxReleaseRolloutAppStarts || !got[0].Time.Equal(at(50)) || !got[len(got)-1].Time.Equal(at(108)) {
		t.Fatalf("bounded starts = %v, want the oldest %d from %v", startTimes(got), appv1alpha1.MaxReleaseRolloutAppStarts, at(50))
	}
	if again := withAppStarts(got, []corev1.Pod{appPod("web-a", "rev-4", runningSince(at(900)), none)}, "rev-4"); len(again) != len(got) {
		t.Fatalf("a full record must not grow: %v", startTimes(again))
	}
}

// w6/m772: a restart is a run of the release's app container after its first
// run on the same pod, recorded with that pod: the current run once the
// container counts a restart, the run before once it counts two. A first run,
// another release's pods, a pod being deleted and a sidecar are not restarts.
func TestWithAppRestartsRecordsEachRestartWithItsInstance(t *testing.T) {
	t0 := time.Date(2026, 12, 4, 21, 9, 21, 0, time.UTC)
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	none := corev1.ContainerState{}
	restarted := func(pod corev1.Pod, count int32) corev1.Pod {
		pod.Status.ContainerStatuses[0].RestartCount = count
		return pod
	}
	waiting := corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}
	deleting := restarted(appPod("web-gone", "rev-4", runningSince(at(9)), exitedRun(at(0), at(1))), 1)
	deleting.DeletionTimestamp = &metav1.Time{Time: at(30)}
	sidecar := appPod("web-side", "rev-4", none, none)
	sidecar.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "health", State: runningSince(at(9)), RestartCount: 3}}
	ignored := []corev1.Pod{
		appPod("web-first", "rev-4", runningSince(at(0)), none),
		restarted(appPod("web-old", "rev-3", runningSince(at(9)), exitedRun(at(0), at(1))), 1),
		deleting,
		sidecar,
		// A container in its back-off after its first run: run 1 is not a
		// restart whichever way the kubelet counts it.
		restarted(appPod("web-backoff", "rev-4", waiting, exitedRun(at(0), at(1))), 1),
	}
	obs := func(t time.Time) *metav1.MicroTime {
		mt := metav1.NewMicroTime(t)
		return &mt
	}
	seenAt := at(12).Add(415230 * time.Microsecond)
	if got := withAppRestarts(nil, ignored, "rev-4", seenAt); len(got) != 0 {
		t.Fatalf("restarts = %+v, want none: no pod of the release restarted its app container", got)
	}

	pods := []corev1.Pod{
		restarted(appPod("web-a", "rev-4", runningSince(at(12)), exitedRun(at(5), at(10))), 2),
		restarted(appPod("web-b", "rev-4", runningSince(at(6)), exitedRun(at(0), at(1))), 1),
	}
	got := withAppRestarts(nil, pods, "rev-4", seenAt)
	want := []appv1alpha1.ReleaseRolloutRestart{
		{StartedAt: metav1.NewTime(at(5)), Instance: "web-a", ObservedAt: obs(seenAt)},
		{StartedAt: metav1.NewTime(at(6)), Instance: "web-b", ObservedAt: obs(seenAt)},
		{StartedAt: metav1.NewTime(at(12)), Instance: "web-a", ObservedAt: obs(seenAt)},
	}
	if !equalRestarts(got, want) {
		t.Fatalf("restarts = %+v, want %+v: each restart once with its pod and observed moment, oldest first", got, want)
	}
	laterPass := seenAt.Add(3 * time.Second)
	if again := withAppRestarts(got, pods, "rev-4", laterPass); &again[0] != &got[0] || len(again) != len(got) {
		t.Fatalf("an unchanged reading must return the record itself without moving ObservedAt, got %+v", again)
	}

	// w6/227: two pods restarting in the same whole second observed on
	// different passes keep their own distinct microsecond ObservedAt stamps,
	// and a pass clock slightly behind kubelet's StartedAt clamps to StartedAt.
	obsA := at(20).Add(180500 * time.Microsecond)
	obsB := at(20).Add(620750 * time.Microsecond)
	two := withAppRestarts(nil, []corev1.Pod{restarted(appPod("web-a", "rev-4", runningSince(at(20)), none), 1)}, "rev-4", obsA)
	two = withAppRestarts(two, []corev1.Pod{
		restarted(appPod("web-a", "rev-4", runningSince(at(20)), none), 1),
		restarted(appPod("web-b", "rev-4", runningSince(at(20)), none), 1),
	}, "rev-4", obsB)
	wantTwo := []appv1alpha1.ReleaseRolloutRestart{
		{StartedAt: metav1.NewTime(at(20)), Instance: "web-a", ObservedAt: obs(obsA)},
		{StartedAt: metav1.NewTime(at(20)), Instance: "web-b", ObservedAt: obs(obsB)},
	}
	if !equalRestarts(two, wantTwo) {
		t.Fatalf("same-second restarts = %+v, want %+v with distinct ObservedAt", two, wantTwo)
	}
	skewed := withAppRestarts(nil, []corev1.Pod{restarted(appPod("web-c", "rev-4", runningSince(at(25)), none), 1)}, "rev-4", at(25).Add(-200*time.Millisecond))
	if wantSkew := []appv1alpha1.ReleaseRolloutRestart{{StartedAt: metav1.NewTime(at(25)), Instance: "web-c", ObservedAt: obs(at(25))}}; !equalRestarts(skewed, wantSkew) {
		t.Fatalf("clock-skewed restart = %+v, want ObservedAt clamped to StartedAt %+v", skewed, wantSkew)
	}

	// The record is bounded like the starts, keeping the oldest.
	full := make([]appv1alpha1.ReleaseRolloutRestart, 0, appv1alpha1.MaxReleaseRolloutAppStarts)
	for i := range appv1alpha1.MaxReleaseRolloutAppStarts {
		full = append(full, appv1alpha1.ReleaseRolloutRestart{StartedAt: metav1.NewTime(at(100 + i)), Instance: "web-a"})
	}
	if again := withAppRestarts(full, []corev1.Pod{restarted(appPod("web-a", "rev-4", runningSince(at(50)), none), 9)}, "rev-4", laterPass); len(again) != len(full) {
		t.Fatalf("a full record must not grow: %+v", again)
	}
}

func equalRestarts(a, b []appv1alpha1.ReleaseRolloutRestart) bool {
	return slices.EqualFunc(a, b, func(x, y appv1alpha1.ReleaseRolloutRestart) bool {
		if x.Instance != y.Instance || !x.StartedAt.Time.Equal(y.StartedAt.Time) {
			return false
		}
		if (x.ObservedAt == nil) != (y.ObservedAt == nil) {
			return false
		}
		return x.ObservedAt == nil || x.ObservedAt.Time.Equal(y.ObservedAt.Time)
	})
}

// w32/m591: the earliest non-OOM termination of the release's app container is
// recorded from either LastTerminationState.Terminated or State.Terminated.
// Later restarts do not overwrite it, an earlier termination seen out of order
// across pods wins, OOMKilled is ignored, other revisions / deleting pods /
// sidecars are ignored, and exit code 0 is preserved.
func TestWithFirstAppExitRecordsEarliestNonOOMExit(t *testing.T) {
	t0 := time.Date(2026, 11, 22, 22, 14, 58, 0, time.UTC)
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	none := corev1.ContainerState{}

	deleting := appPod("web-gone", "rev-4", exitedRunWith(9, "Error", at(0), at(1)), none)
	deleting.DeletionTimestamp = &metav1.Time{Time: at(30)}
	sidecar := appPod("web-side", "rev-4", none, none)
	sidecar.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "health", State: exitedRunWith(7, "Error", at(0), at(1))}}
	zeroFinish := appPod("web-zero-time", "rev-4", corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 4}}, none)
	ignored := []corev1.Pod{
		appPod("web-old", "rev-3", exitedRunWith(2, "Error", at(-10), at(-5)), none),
		deleting,
		sidecar,
		zeroFinish,
		appPod("web-oom", "rev-4", runningSince(at(10)), exitedRunWith(137, containerReasonOOMKilled, at(0), at(2))),
	}
	if got := withFirstAppExit(nil, ignored, "rev-4"); got != nil {
		t.Fatalf("ignored pods recorded %+v, want nil", got)
	}

	// First exit read from LastTerminationState.Terminated.
	first := withFirstAppExit(nil, []corev1.Pod{
		appPod("web-a", "rev-4", runningSince(at(10)), exitedRunWith(1, "Error", at(0), at(5))),
	}, "rev-4")
	if first == nil || !first.FinishedAt.Time.Equal(at(5)) || first.ExitCode != 1 {
		t.Fatalf("first exit = %+v, want at %v code 1", first, at(5))
	}

	// A later restart or equal timestamp returns the recorded pointer unchanged.
	later := []corev1.Pod{
		appPod("web-a", "rev-4", exitedRunWith(2, "Error", at(10), at(20)), exitedRunWith(3, "Error", at(0), at(5))),
	}
	if again := withFirstAppExit(first, later, "rev-4"); again != first || again.ExitCode != 1 {
		t.Fatalf("later/equal exit overwrote record: got %+v (same ptr %v), want %+v", again, again == first, first)
	}

	// An earlier termination seen out of order on another pod (via State.Terminated) wins,
	// and exit code 0 is preserved as 0.
	earlier := withFirstAppExit(first, []corev1.Pod{
		appPod("web-b", "rev-4", exitedRunWith(0, "Completed", at(0), at(3)), none),
	}, "rev-4")
	if earlier == nil || !earlier.FinishedAt.Time.Equal(at(3)) || earlier.ExitCode != 0 {
		t.Fatalf("earlier exit = %+v, want at %v code 0", earlier, at(3))
	}

	// An even earlier OOMKilled termination is ignored.
	if afterOOM := withFirstAppExit(earlier, []corev1.Pod{
		appPod("web-c", "rev-4", exitedRunWith(137, containerReasonOOMKilled, at(0), at(1)), none),
	}, "rev-4"); afterOOM != earlier {
		t.Fatalf("OOMKilled overwrote record: %+v", afterOOM)
	}
}

func equalTimes(a, b []time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Equal(b[i]) {
			return false
		}
	}
	return true
}

// w32/m560: starts are the deploy's only while its rollout runs. Once the
// release serves, fails or is canceled over the served release, a restart
// is the service's own; a template that is not the release's is not its
// rollout.
func TestReleaseRolloutRunsUntilTheReleaseSettles(t *testing.T) {
	rolling := func() *appv1alpha1.App {
		return &appv1alpha1.App{Status: appv1alpha1.AppStatus{
			ReleaseGeneration: 4, ActiveRevision: "rev-3",
			ReleaseRollout: &appv1alpha1.ReleaseRolloutStatus{Generation: 4},
		}}
	}
	dep := func(rev string) *appsv1.Deployment {
		return &appsv1.Deployment{Spec: appsv1.DeploymentSpec{Template: rolloutTemplate(rev)}}
	}
	if !releaseRolloutRunning(rolling(), dep("rev-4")) {
		t.Fatal("a release rolling out over the served one must be running")
	}
	for _, tc := range []struct {
		name   string
		mutate func(*appv1alpha1.App)
		rev    string
	}{
		{"no record", func(a *appv1alpha1.App) { a.Status.ReleaseRollout = nil }, "rev-4"},
		{"an older release's record", func(a *appv1alpha1.App) { a.Status.ReleaseRollout.Generation = 3 }, "rev-4"},
		{"the served template restored", func(*appv1alpha1.App) {}, "rev-3"},
		{"the release serves", func(a *appv1alpha1.App) { a.Status.ActiveRevision = "rev-4" }, "rev-4"},
		{"the rollout ran out of its budget", func(a *appv1alpha1.App) {
			a.Status.RolloutFailure = &appv1alpha1.RolloutFailureStatus{Generation: 4, TimedOutSeconds: rolloutBudgetSeconds}
		}, "rev-4"},
		{"the rollout's verdict is recorded", func(a *appv1alpha1.App) {
			a.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, ObservedGeneration: 4}}
		}, "rev-4"},
		{"canceled over the served release", func(a *appv1alpha1.App) {
			a.Annotations = map[string]string{appv1alpha1.AnnotationCanceledReleaseGeneration: "4"}
			a.Generation = 4
		}, "rev-4"},
	} {
		app := rolling()
		tc.mutate(app)
		if releaseRolloutRunning(app, dep(tc.rev)) {
			t.Errorf("%s: rollout still running", tc.name)
		}
	}
	app := rolling()
	app.Status.RolloutFailure = &appv1alpha1.RolloutFailureStatus{Generation: 3}
	app.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, ObservedGeneration: 3}}
	if !releaseRolloutRunning(app, dep("rev-4")) {
		t.Error("an earlier release's failure must not end this rollout")
	}
	// A crash loop records its exit while the kubelet still restarts it
	// (w3-routine/289): the next start is still the deploy's.
	app = rolling()
	app.Status.RolloutFailure = &appv1alpha1.RolloutFailureStatus{Generation: 4, ExitCode: new(int32(7))}
	if !releaseRolloutRunning(app, dep("rev-4")) {
		t.Error("an exit recorded before the rollout settled must not end it")
	}
}

var _ = Describe("The operator records each release's rollout (w32/m560)", func() {
	ctx := context.Background()
	var r *AppReconciler
	BeforeEach(func() {
		r = &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes}
	})
	create := func(name string, spec appv1alpha1.AppSpec) (types.NamespacedName, func() (ctrl.Result, error)) {
		GinkgoHelper()
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace}, Spec: spec})).To(Succeed())
		run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		DeferCleanup(func() {
			deleteOwner(ctx, envtestApp(nn), run)
			background := metav1.DeletePropagationBackground
			for _, rev := range []string{"gen-1", "gen-2"} {
				_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: build.JobName(name, rev), Namespace: nn.Namespace}},
					&client.DeleteOptions{PropagationPolicy: &background})
			}
		})
		reconcileToFixedPoint(run)
		return nn, run
	}
	rollout := func(nn types.NamespacedName) *appv1alpha1.ReleaseRolloutStatus {
		GinkgoHelper()
		return envtestApp(nn).Status.ReleaseRollout
	}
	// appPodOf stands in for the kubelet: a pod of the Deployment's current
	// template whose app container is in state after last.
	appPodOf := func(nn types.NamespacedName, name string, ready bool, restarts int32, state, last corev1.ContainerState) {
		GinkgoHelper()
		pod := &corev1.Pod{}
		err := k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: nn.Namespace}, pod)
		if err != nil {
			pod = &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace, Labels: envtestDeployment(nn).Spec.Template.Labels},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: "traefik/whoami"}}},
			}
			Expect(k8sClient.Create(ctx, pod)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(ctx, pod, client.GracePeriodSeconds(0)) })
		}
		readiness := corev1.ConditionFalse
		if ready {
			readiness = corev1.ConditionTrue
		}
		pod.Status = corev1.PodStatus{
			Phase:      corev1.PodRunning,
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: readiness}},
			ContainerStatuses: []corev1.ContainerStatus{{
				Name: appContainerName, Ready: ready, RestartCount: restarts, State: state, LastTerminationState: last,
			}},
		}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
	}
	// starts are the recorded app starts in Unix seconds, the kubelet's
	// precision.
	starts := func(nn types.NamespacedName) []int64 {
		GinkgoHelper()
		recorded := rollout(nn).AppStarts
		out := make([]int64, 0, len(recorded))
		for _, s := range recorded {
			out = append(out, s.Unix())
		}
		return out
	}

	It("stamps an image web service's rollout once, adds its app container's starts until it serves, and replaces the record for a newer release", func() {
		nn, run := create("rollout-web", appv1alpha1.AppSpec{Image: "traefik/whoami", Port: 3000, Tier: "pro"})
		app := envtestApp(nn)
		rec := app.Status.ReleaseRollout
		Expect(rec).NotTo(BeNil(), "the first template write starts the record")
		Expect(rec.Generation).To(Equal(releaseGeneration(app)))
		Expect(rec.StartedAt.IsZero()).To(BeFalse())
		Expect(rec.Command).To(BeEmpty(), "an image runs its own program")
		Expect(rec.WebConcurrency).To(Equal(int32(2)), "a new pro web service gets its plan's CPU count")
		Expect(rec.AppStarts).To(BeEmpty(), "no instance has started")
		first := rec.Generation
		started := rec.StartedAt

		By("a resync keeps the start")
		reconcileToFixedPoint(run)
		Expect(rollout(nn).StartedAt.Equal(&started)).To(BeTrue(), "the start moved to %v", rollout(nn).StartedAt)

		By("each start of the app container while the rollout runs")
		t0 := time.Now().Add(-2 * time.Minute).Truncate(time.Second)
		appPodOf(nn, "rollout-web-a", false, 0, runningSince(t0), corev1.ContainerState{})
		reconcileToFixedPoint(run)
		Expect(starts(nn)).To(Equal([]int64{t0.Unix()}))
		Expect(rollout(nn).AppRestarts).To(BeEmpty(), "a first run is no restart")
		restarted := t0.Add(20 * time.Second)
		beforeRestart := time.Now().Truncate(time.Microsecond)
		appPodOf(nn, "rollout-web-a", true, 1, runningSince(restarted), exitedRun(t0, t0.Add(4*time.Second)))
		reconcileToFixedPoint(run)
		afterRestart := time.Now()
		Expect(starts(nn)).To(Equal([]int64{t0.Unix(), restarted.Unix()}), "the restart adds its start")
		restarts := rollout(nn).AppRestarts
		Expect(restarts).To(HaveLen(1), "the restart is recorded with its instance (w6/m772)")
		Expect(restarts[0].StartedAt.Unix()).To(Equal(restarted.Unix()))
		Expect(restarts[0].Instance).To(Equal("rollout-web-a"))
		Expect(restarts[0].ObservedAt).NotTo(BeNil(), "the operator stamps when it noticed the restart (w6/227)")
		Expect(restarts[0].ObservedAt.Time.Before(beforeRestart)).To(BeFalse())
		Expect(restarts[0].ObservedAt.Time.After(afterRestart)).To(BeFalse())
		observed := *restarts[0].ObservedAt
		reconcileToFixedPoint(run)
		Expect(rollout(nn).AppRestarts[0].ObservedAt.Equal(&observed)).To(BeTrue(), "a resync keeps ObservedAt")

		By("once the release serves, a restart is the service's own")
		serveEnvtestRelease(nn, func() { reconcileToFixedPoint(run) })
		appPodOf(nn, "rollout-web-a", true, 2, runningSince(restarted.Add(time.Minute)), exitedRun(restarted, restarted.Add(50*time.Second)))
		reconcileToFixedPoint(run)
		Expect(starts(nn)).To(Equal([]int64{t0.Unix(), restarted.Unix()}))
		Expect(rollout(nn).AppRestarts).To(HaveLen(1))
		Expect(rollout(nn).StartedAt.Equal(&started)).To(BeTrue())

		By("a newer release replaces the record")
		app = envtestApp(nn)
		app.Spec.Tier = "pro-ultra"
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(app.Generation+1, 10))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcileToFixedPoint(run)
		app = envtestApp(nn)
		rec = app.Status.ReleaseRollout
		Expect(rec.Generation).To(Equal(releaseGeneration(app)))
		Expect(rec.Generation).To(BeNumerically(">", first))
		Expect(rec.StartedAt.After(started.Time)).To(BeTrue())
		Expect(rec.WebConcurrency).To(Equal(int32(8)), "the new plan's default")
		Expect(rec.AppStarts).To(BeEmpty(), "the served release's pod is not the new release's")
	})

	It("records no WEB_CONCURRENCY default for a worker or a service that sets its own", func() {
		worker, _ := create("rollout-worker", appv1alpha1.AppSpec{Image: "traefik/whoami", Tier: "pro", Type: appv1alpha1.TypeBackgroundWorker})
		own, _ := create("rollout-own-wc", appv1alpha1.AppSpec{Image: "traefik/whoami", Port: 3000, Tier: "pro",
			Env: []appv1alpha1.EnvVar{{Name: webConcurrencyEnvName, Value: "4"}}})
		for _, nn := range []types.NamespacedName{worker, own} {
			rec := rollout(nn)
			Expect(rec).NotTo(BeNil(), "%s rolls out an instance", nn.Name)
			Expect(rec.WebConcurrency).To(BeZero(), "%s gets no default", nn.Name)
		}
	})

	It("records the start command only for a release whose native image launches it", func() {
		native, nativeRun := create("rollout-native", appv1alpha1.AppSpec{
			Repo: "https://github.com/bex-co/hello", Branch: "main", Port: 3000, Replicas: 1,
			Runtime: "node", Builder: build.BuilderNative, BuildCommand: "npm ci", StartCommand: "node main.js --port $PORT",
		})
		docker, dockerRun := create("rollout-docker", appv1alpha1.AppSpec{
			Repo: "https://github.com/bex-co/hello", Branch: "main", Port: 3000, Replicas: 1,
			Builder: "dockerfile", StartCommand: "./server gateway",
		})
		Expect(rollout(native)).To(BeNil(), "nothing rolls out while it builds")
		completeBuildJob(native.Name, "gen-1")
		reconcileToFixedPoint(nativeRun)
		completeBuildJob(docker.Name, "gen-1")
		reconcileToFixedPoint(dockerRun)

		nativeApp := envtestDeployment(native).Spec.Template.Spec.Containers[0]
		Expect(nativeApp.Command).To(BeEmpty(), "the native image's entrypoint, native-init, runs its CMD")
		Expect(rollout(native)).NotTo(BeNil())
		Expect(rollout(native).Command).To(Equal("node main.js --port $PORT"), "quoted as configured")
		Expect(envtestDeployment(docker).Spec.Template.Spec.Containers[0].Command).NotTo(BeEmpty(), "the Docker Command replaces the image's")
		Expect(rollout(docker)).NotTo(BeNil())
		Expect(rollout(docker).Command).To(BeEmpty(), "Render names no Docker Command")
	})

	// w6/394: Render's cron job deploy writes `==> Deploying...` before
	// `==> Your service is live 🎉`, so its rollout's start is recorded as the
	// release's CronJob is applied. It runs no instance at deploy, so the
	// start is all the record holds.
	It("records a cron job's start alone as its release's CronJob is applied, once per release", func() {
		before := time.Now().Truncate(time.Microsecond)
		nn, run := create("rollout-cron", appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeCronJob, Image: "traefik/whoami", Schedule: "0 * * * *", Command: "/whoami --version",
		})
		after := time.Now()
		cj := &batchv1.CronJob{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(nn.Name), Namespace: nn.Namespace}, cj)).To(Succeed())
		app := envtestApp(nn)
		rec := app.Status.ReleaseRollout
		Expect(rec).NotTo(BeNil(), "applying the release's CronJob starts its rollout")
		Expect(app.Status.ActiveRevision).To(Equal(releaseRevision(app)))
		Expect(rec.Generation).To(Equal(releaseGeneration(app)))
		Expect(rec.StartedAt.Time).To(BeTemporally(">=", before))
		Expect(rec.StartedAt.Time).To(BeTemporally("<=", after))
		Expect(rec.Command).To(BeEmpty(), "no instance runs a command at deploy")
		Expect(rec.InstanceAnnounces).To(BeFalse())
		Expect(rec.WebConcurrency).To(BeZero())
		Expect(rec.AppStarts).To(BeEmpty())
		Expect(rec.AppRestarts).To(BeEmpty())
		Expect(rec.FirstExit).To(BeNil())
		first, started := rec.Generation, rec.StartedAt

		By("the run-history poll keeps the start")
		reconcileToFixedPoint(run)
		Expect(rollout(nn).StartedAt.Equal(&started)).To(BeTrue(), "the start moved to %v", rollout(nn).StartedAt)

		By("a newer release replaces the record")
		app = envtestApp(nn)
		app.Spec.Command = "/whoami --help"
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(app.Generation+1, 10))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcileToFixedPoint(run)
		app = envtestApp(nn)
		rec = app.Status.ReleaseRollout
		Expect(rec.Generation).To(Equal(releaseGeneration(app)))
		Expect(rec.Generation).To(BeNumerically(">", first))
		Expect(rec.StartedAt.After(started.Time)).To(BeTrue())
		Expect(app.Status.ActiveRevision).To(Equal(releaseRevision(app)))
	})

	It("records the first non-OOM app exit on a crashing rollout, stops updating once settled, and clears it on a newer release (w32/m591)", func() {
		nn, run := create("rollout-crash", appv1alpha1.AppSpec{Image: "traefik/whoami", Port: 3000, Tier: "starter"})
		Expect(rollout(nn)).NotTo(BeNil())
		Expect(rollout(nn).FirstExit).To(BeNil())

		t0 := time.Now().Add(-2 * time.Minute).Truncate(time.Second)
		firstEnd := t0.Add(4 * time.Second)
		secondEnd := t0.Add(24 * time.Second)
		thirdEnd := t0.Add(54 * time.Second)

		By("run 1 exits with status 1 while rolling out")
		appPodOf(nn, "rollout-crash-a", false, 1, runningSince(t0.Add(14*time.Second)), exitedRunWith(1, "Error", t0, firstEnd))
		reconcileToFixedPoint(run)
		Expect(rollout(nn).FirstExit).NotTo(BeNil())
		Expect(rollout(nn).FirstExit.FinishedAt.Unix()).To(Equal(firstEnd.Unix()))
		Expect(rollout(nn).FirstExit.ExitCode).To(Equal(int32(1)))

		By("the rollout crashes again and settles failed; FirstExit keeps run 1's exit")
		appPodOf(nn, "rollout-crash-a", false, crashSettleRestarts,
			corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: crashLoopBackOff}},
			exitedRunWith(2, "Error", t0.Add(14*time.Second), secondEnd))
		reconcileToFixedPoint(run)
		app := envtestApp(nn)
		Expect(app.Status.RolloutFailure).NotTo(BeNil())
		Expect(app.Status.RolloutFailure.ExitCode).NotTo(BeNil())
		Expect(*app.Status.RolloutFailure.ExitCode).To(Equal(int32(2)), "RolloutFailure records the last exit")
		Expect(app.Status.ReleaseRollout.FirstExit).NotTo(BeNil())
		Expect(app.Status.ReleaseRollout.FirstExit.FinishedAt.Unix()).To(Equal(firstEnd.Unix()), "FirstExit stays at run 1")
		Expect(app.Status.ReleaseRollout.FirstExit.ExitCode).To(Equal(int32(1)))

		By("once settled, even an earlier pod exit is ignored")
		appPodOf(nn, "rollout-crash-a", false, crashSettleRestarts+1,
			corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: crashLoopBackOff}},
			exitedRunWith(9, "Error", t0.Add(-10*time.Second), t0.Add(-5*time.Second)))
		reconcileToFixedPoint(run)
		Expect(rollout(nn).FirstExit.FinishedAt.Unix()).To(Equal(firstEnd.Unix()))
		Expect(rollout(nn).FirstExit.ExitCode).To(Equal(int32(1)))

		By("the Deployment controller observes that the failed release is stopped")
		Expect(envtestDeployment(nn).Spec.Replicas).To(HaveValue(BeZero()))
		markEnvtestDeploymentReady(nn)

		By("a newer release clears FirstExit and records its own")
		app = envtestApp(nn)
		app.Spec.Tier = "pro"
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(app.Generation+1, 10))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcileToFixedPoint(run)
		Expect(rollout(nn).FirstExit).To(BeNil())
		appPodOf(nn, "rollout-crash-b", false, 1, runningSince(thirdEnd.Add(5*time.Second)), exitedRunWith(0, "Completed", thirdEnd.Add(-2*time.Second), thirdEnd))
		reconcileToFixedPoint(run)
		Expect(rollout(nn).FirstExit).NotTo(BeNil())
		Expect(rollout(nn).FirstExit.FinishedAt.Unix()).To(Equal(thirdEnd.Unix()))
		Expect(rollout(nn).FirstExit.ExitCode).To(Equal(int32(0)))
	})
})
