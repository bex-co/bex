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

package usage

import (
	"context"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m307: build_seconds counts what Render counts as pipeline minutes — the
// build and the pre-deploy command, succeeded or failed, from when the pod
// started — and never the platform's own failures or node wait.

var meterWindow = time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)

func meterTime(minutes int) *metav1.Time {
	t := metav1.NewTime(meterWindow.Add(time.Duration(minutes) * time.Minute))
	return &t
}

// meterJob is a Job that started at startMin and either completed or failed at
// endMin (minutes into the window).
func meterJob(name, namespace string, labels map[string]string, startMin, endMin int, failed bool) *batchv1.Job {
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: labels}}
	job.Status.StartTime = meterTime(startMin)
	if failed {
		job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, LastTransitionTime: *meterTime(endMin)}}
	} else {
		job.Status.CompletionTime = meterTime(endMin)
		job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	}
	return job
}

func meterService(t *testing.T, objs ...client.Object) *Service {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := batchv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	return &Service{Base: &core.Base{Client: cl, Namespace: "default"}, BuildNamespace: "bex-build"}
}

func buildLabels(revision string) map[string]string {
	return map[string]string{appv1alpha1.LabelBuild: "web", appv1alpha1.LabelBuildRevision: revision}
}

func TestBuildSecondsCountsFailedBuildsButNotThePlatformsFailures(t *testing.T) {
	tenantFailed := meterJob("bld-tenant", "bex-build", buildLabels("gen-1"), 0, 4, true)
	tenantFailed.Annotations = map[string]string{appv1alpha1.AnnotationBuildFault: appv1alpha1.BuildFaultTenant}
	infraFailed := meterJob("bld-infra", "bex-build", buildLabels("gen-2"), 10, 30, true)
	infraFailed.Annotations = map[string]string{appv1alpha1.AnnotationBuildFault: appv1alpha1.BuildFaultInfra}
	unstamped := meterJob("bld-old", "bex-build", buildLabels("gen-3"), 40, 42, true)
	unstamped.Status.Conditions[0].Reason = "PodFailurePolicy" // the tenant's exit, by the Job's own reason
	// No stamp, but the Job used up its retries: the platform's failure.
	retriesSpent := meterJob("bld-retries", "bex-build", buildLabels("gen-5"), 43, 48, true)
	retriesSpent.Status.Conditions[0].Reason = "BackoffLimitExceeded"
	running := meterJob("bld-running", "bex-build", buildLabels("gen-4"), 50, 0, false)
	running.Status.CompletionTime, running.Status.Conditions = nil, nil

	svc := meterService(t, tenantFailed, infraFailed, unstamped, retriesSpent, running)
	secs, ok := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), nil)
	if !ok {
		t.Fatal("listing failed")
	}
	if want := int64((4 + 2) * 60); secs != want {
		t.Errorf("build_seconds = %d, want %d: tenant failures bill; a platform failure (stamped or by reason) and a running build do not", secs, want)
	}
}

// w33/m590: a build that ran out of its memory is the tenant's failed build,
// billed as one (ADR030 §13): its Job fails at once by the pod failure policy,
// and the operator stamps the tenant's fault even on a Job an older operator
// made, which spent its retries on the OOM and reads BackoffLimitExceeded.
func TestBuildSecondsBillsABuildThatRanOutOfMemory(t *testing.T) {
	firstAttempt := meterJob("bld-oom", "bex-build", buildLabels("gen-1"), 0, 3, true)
	firstAttempt.Status.Conditions[0].Reason = "PodFailurePolicy"
	firstAttempt.Annotations = map[string]string{appv1alpha1.AnnotationBuildFault: appv1alpha1.BuildFaultTenant}
	retried := meterJob("bld-oom-retried", "bex-build", buildLabels("gen-2"), 10, 35, true)
	retried.Status.Conditions[0].Reason = "BackoffLimitExceeded"
	retried.Annotations = map[string]string{appv1alpha1.AnnotationBuildFault: appv1alpha1.BuildFaultTenant}

	svc := meterService(t, firstAttempt, retried)
	secs, ok := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), nil)
	if !ok {
		t.Fatal("listing failed")
	}
	if want := int64((3 + 25) * 60); secs != want {
		t.Errorf("build_seconds = %d, want %d: a build that ran out of memory bills as the tenant's", secs, want)
	}
}

func TestBuildSecondsStartsWhenTheBuildPodWasPlaced(t *testing.T) {
	job := meterJob("bld-web", "bex-build", buildLabels("gen-1"), 0, 20, false)
	// It waited 5 minutes for a build node: the platform's time.
	job.Annotations = map[string]string{appv1alpha1.AnnotationBuildPlacedAt: meterTime(5).UTC().Format(time.RFC3339)}
	bogus := meterJob("bld-bogus", "bex-build", buildLabels("gen-2"), 30, 40, false)
	bogus.Annotations = map[string]string{appv1alpha1.AnnotationBuildPlacedAt: meterTime(50).UTC().Format(time.RFC3339)}

	svc := meterService(t, job, bogus)
	secs, ok := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), nil)
	if !ok {
		t.Fatal("listing failed")
	}
	if want := int64((15 + 10) * 60); secs != want {
		t.Errorf("build_seconds = %d, want %d: from placement, and a placement after the end falls back to startTime", secs, want)
	}
}

// TestBuildSecondsEndsAtTheImagePush (w33/012): a succeeded build ends at its
// image push, where `==> Build successful 🎉`, build_ended and the rollout
// are; the cache-save that kept its Job running 70 s longer (eden-dash-v3,
// 2026-11-22) is not a build command, and Render bills the time its build
// commands run.
func TestBuildSecondsEndsAtTheImagePush(t *testing.T) {
	stamp := func(job *batchv1.Job, placedSec, pushedSec int) *batchv1.Job {
		at := func(sec int) string {
			return meterWindow.Add(time.Duration(sec) * time.Second).UTC().Format(time.RFC3339)
		}
		job.Annotations = map[string]string{appv1alpha1.AnnotationBuildPlacedAt: at(placedSec), appv1alpha1.AnnotationBuildEndedAt: at(pushedSec)}
		return job
	}
	// Placed at 0:30, pushed at 4:30, Job complete 70 s later once cache-save stored the cache.
	pushed := meterJob("bld-pushed", "bex-build", buildLabels("gen-1"), 0, 0, false)
	pushed.Status.CompletionTime = &metav1.Time{Time: meterWindow.Add(270*time.Second + 70*time.Second)}
	stamp(pushed, 30, 270)
	// cache-save was OOM-killed after the push, and the pod failure policy
	// failed the Job: the build still succeeded at its push, by the stamp.
	cacheFailed := stamp(meterJob("bld-cache-failed", "bex-build", buildLabels("gen-2"), 10, 14, true), 10*60, 12*60)
	cacheFailed.Status.Conditions[0].Reason = "PodFailurePolicy"
	// The pod was disrupted after the push and its rebuilds spent the
	// backoff: a platform failure by the Job's reason, but the tenant's build
	// had succeeded.
	retried := stamp(meterJob("bld-retried", "bex-build", buildLabels("gen-3"), 20, 30, true), 20*60, 23*60)
	retried.Status.Conditions[0].Reason = "BackoffLimitExceeded"
	// A stamped end the Job never reached, or one before the build started,
	// is not a push: such a Job bills to its own end.
	late := stamp(meterJob("bld-late", "bex-build", buildLabels("gen-4"), 40, 42, false), 40*60, 45*60)
	early := stamp(meterJob("bld-early", "bex-build", buildLabels("gen-5"), 50, 52, false), 50*60, 49*60)
	// Pushed just before the hour, Job complete just after: metered in the
	// hour its Job ended, so the hour it was pushed in bills nothing for it.
	straddle := stamp(meterJob("bld-straddle", "bex-build", buildLabels("gen-6"), 55, 61, false), 55*60, 59*60)

	svc := meterService(t, pushed, cacheFailed, retried, late, early, straddle)
	secs, ok := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), nil)
	if !ok {
		t.Fatal("listing failed")
	}
	if want := int64(240 + 2*60 + 3*60 + 2*60 + 2*60); secs != want {
		t.Errorf("build_seconds = %d, want %d: a succeeded build bills placement to push, failed Job or not, never cache-save's tail", secs, want)
	}
	next, _ := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow.Add(time.Hour), meterWindow.Add(2*time.Hour), nil)
	if want := int64(4 * 60); next != want {
		t.Errorf("next hour's build_seconds = %d, want %d: the build pushed at 9:59 whose Job ended at 10:01", next, want)
	}
}

// w8-routine/612: the minutes a native build waited for Docker Hub's rate limit
// are the platform's, as the wait for a build node is, whether the build then
// succeeded or failed on the tenant's code. The stamp takes off no more than a
// build may wait and never more than the build ran, and one that cannot be read
// takes off nothing.
func TestBuildSecondsLeavesOutTheWaitForDockerHub(t *testing.T) {
	const ran = 20 * 60
	for name, tc := range map[string]struct {
		stamp  string
		failed bool
		fault  string
		want   int64
	}{
		"no wait":                             {"", false, "", ran},
		"waited, then succeeded":              {"420", false, "", ran - 420},
		"waited, then failed on their code":   {"420", true, appv1alpha1.BuildFaultTenant, ran - 420},
		"waited, and the platform failed":     {"420", true, appv1alpha1.BuildFaultInfra, 0},
		"waited as long as a build may":       {"900", false, "", ran - 900},
		"more than a build may wait":          {"1199", false, "", ran - 900},
		"far more, on a failed build":         {"86400", true, appv1alpha1.BuildFaultTenant, ran - 900},
		"negative":                            {"-420", false, "", ran},
		"not a number":                        {"7m", false, "", ran},
		"not whole seconds":                   {"420.5", false, "", ran},
		"a number no wait could ever come to": {"99999999999999999999", false, "", ran},
	} {
		job := meterJob("bld-web", "bex-build", buildLabels("gen-1"), 0, 25, tc.failed)
		job.Annotations = map[string]string{appv1alpha1.AnnotationBuildPlacedAt: meterTime(5).UTC().Format(time.RFC3339)}
		if !tc.failed {
			// Pushed at 9:25, and its cache-save ran on for three minutes.
			job.Annotations[appv1alpha1.AnnotationBuildEndedAt] = meterTime(25).UTC().Format(time.RFC3339)
			job.Status.CompletionTime = meterTime(28)
		}
		if tc.stamp != "" {
			job.Annotations[appv1alpha1.AnnotationBuildRegistryWaited] = tc.stamp
		}
		if tc.fault != "" {
			job.Annotations[appv1alpha1.AnnotationBuildFault] = tc.fault
		}
		// Another build of the hour, shorter than the wait it is stamped with:
		// it bills nothing, and takes nothing off this one.
		short := meterJob("bld-short", "bex-build", buildLabels("gen-2"), 40, 44, false)
		short.Annotations = map[string]string{appv1alpha1.AnnotationBuildRegistryWaited: "900"}

		secs, ok := meterService(t, job, short).queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), nil)
		if !ok || secs != tc.want {
			t.Errorf("%s: build_seconds = %d (%v), want %d", name, secs, ok, tc.want)
		}
	}
}

func TestBuildSecondsCountsPreDeployRunsInTheAppsNamespace(t *testing.T) {
	predeploy := func(name, revision string, startMin, endMin int, failed bool) *batchv1.Job {
		return meterJob(name, "tea-a", map[string]string{
			core.PodLabelPreDeploy: "web", appv1alpha1.LabelBuildRevision: revision,
		}, startMin, endMin, failed)
	}
	build := meterJob("bld-web", "bex-build", buildLabels("gen-1"), 0, 10, false)
	migrate := predeploy("predeploy-web-gen-1", "gen-1", 11, 13, false)
	failedMigrate := predeploy("predeploy-web-gen-2", "gen-2", 20, 21, true)
	// A pre-deploy Job has no pod failure policy: its BackoffLimitExceeded is
	// the tenant's failed migration, not the platform's.
	failedMigrate.Status.Conditions[0].Reason = "BackoffLimitExceeded"
	platform := predeploy("predeploy-web-gen-3", "gen-3", 30, 40, false)
	otherApp := meterJob("predeploy-api-gen-1", "tea-a", map[string]string{core.PodLabelPreDeploy: "api"}, 0, 50, false)

	svc := meterService(t, build, migrate, failedMigrate, platform, otherApp)
	secs, ok := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), map[string]bool{"gen-3": true})
	if !ok {
		t.Fatal("listing failed")
	}
	if want := int64((10 + 2 + 1) * 60); secs != want {
		t.Errorf("build_seconds = %d, want %d: the build plus both pre-deploy runs, not the platform's or another App's", secs, want)
	}
}

func kpackBuild(name, revision string, created time.Time, status string, endedAt time.Time) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(appv1alpha1.KpackGroupVersion.WithKind("Build"))
	u.SetNamespace("bex-build")
	u.SetName(name)
	u.SetLabels(buildLabels(revision)) // kpack copies the Image's labels onto its Builds
	u.SetCreationTimestamp(metav1.NewTime(created))
	_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{
		"type": "Succeeded", "status": status, "lastTransitionTime": endedAt.UTC().Format(time.RFC3339),
	}}, "status", "conditions")
	return u
}

func TestBuildSecondsCountsBuildpackBuilds(t *testing.T) {
	ok1 := kpackBuild("bld-web-gen-1-abc-build-1", "gen-1", meterTime(0).Time, "True", meterTime(6).Time)
	_ = unstructured.SetNestedField(ok1.Object, "bld-web-gen-1-abc-build-1-pod", "status", "podName")
	failed := kpackBuild("bld-web-gen-1-abc-build-2", "gen-1", meterTime(10).Time, "False", meterTime(13).Time)
	running := kpackBuild("bld-web-gen-1-abc-build-3", "gen-1", meterTime(20).Time, "Unknown", meterTime(25).Time)
	exempt := kpackBuild("bld-web-gen-2-def-build-1", "gen-2", meterTime(30).Time, "True", meterTime(40).Time)
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "bld-web-gen-1-abc-build-1-pod", Namespace: "bex-build",
		Labels: map[string]string{appv1alpha1.LabelBuild: "web"}}}
	pod.Status.StartTime = meterTime(2) // two minutes for a node

	svc := meterService(t, ok1, failed, running, exempt, pod)
	secs, ok := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), map[string]bool{"gen-2": true})
	if !ok {
		t.Fatal("listing failed")
	}
	if want := int64((4 + 3) * 60); secs != want {
		t.Errorf("build_seconds = %d, want %d: both terminal builds of the tenant's release, from pod start or creation", secs, want)
	}
}

// A buildpack build runs as a source Job, the build clone and the push of its
// checkout, under the release's build Job name, then as the kpack Build that
// builds from it (w41/m14). The build is metered once: the source Job's run
// and the kpack Build's, each from its own pod's start, and a platform-opened
// release's neither.
func TestBuildSecondsCountsABuildpackBuildsSourceJobAndKpackBuildOnce(t *testing.T) {
	source := meterJob("bld-web-gen-1", "bex-build", buildLabels("gen-1"), 0, 2, false)
	source.Annotations = map[string]string{appv1alpha1.AnnotationBuildPlacedAt: meterTime(1).UTC().Format(time.RFC3339)}
	sourcePod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "bld-web-gen-1-x7k2p", Namespace: "bex-build",
		Labels: buildLabels("gen-1")}}
	sourcePod.Status.StartTime = meterTime(1)
	kpack := kpackBuild("bld-web-gen-1-abc-build-1", "gen-1", meterTime(3).Time, "True", meterTime(9).Time)
	_ = unstructured.SetNestedField(kpack.Object, "bld-web-gen-1-abc-build-1-build-pod", "status", "podName")
	kpackPod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "bld-web-gen-1-abc-build-1-build-pod", Namespace: "bex-build",
		Labels: buildLabels("gen-1")}}
	kpackPod.Status.StartTime = meterTime(4)
	rebuiltSource := meterJob("bld-web-gen-2", "bex-build", buildLabels("gen-2"), 20, 22, false)
	rebuilt := kpackBuild("bld-web-gen-2-def-build-1", "gen-2", meterTime(23).Time, "True", meterTime(30).Time)

	svc := meterService(t, source, sourcePod, kpack, kpackPod, rebuiltSource, rebuilt)
	secs, ok := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), map[string]bool{"gen-2": true})
	if !ok {
		t.Fatal("listing failed")
	}
	if want := int64((1 + 5) * 60); secs != want {
		t.Errorf("build_seconds = %d, want %d: the source Job's minute from placement and the kpack Build's five from its pod's start, once each", secs, want)
	}
}

// kpack builds in a namespace of its own, where its Builds and their pods are
// read. One that ended beside the build Jobs in the same hour, before the
// operator moved kpack, is still metered.
func TestBuildSecondsCountsKpackBuildsInBothNamespaces(t *testing.T) {
	moved := kpackBuild("bld-web-gen-2-def-build-1", "gen-2", meterTime(10).Time, "True", meterTime(18).Time)
	moved.SetNamespace("bex-build-kpack")
	_ = unstructured.SetNestedField(moved.Object, "bld-web-gen-2-def-build-1-build-pod", "status", "podName")
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "bld-web-gen-2-def-build-1-build-pod", Namespace: "bex-build-kpack",
		Labels: buildLabels("gen-2")}}
	pod.Status.StartTime = meterTime(11)
	before := kpackBuild("bld-web-gen-1-abc-build-1", "gen-1", meterTime(0).Time, "True", meterTime(3).Time)

	svc := meterService(t, moved, pod, before)
	svc.KpackNamespace = "bex-build-kpack"
	secs, ok := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), nil)
	if want := int64((7 + 3) * 60); !ok || secs != want {
		t.Errorf("build_seconds = %d (ok=%v), want %d: seven minutes from the moved build's pod start and three from the earlier one", secs, ok, want)
	}
}

func TestBuildSecondsWithoutKpackInstalled(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = batchv1.AddToScheme(scheme)
	job := meterJob("bld-web", "bex-build", buildLabels("gen-1"), 0, 3, false)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).WithInterceptorFuncs(interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if u, ok := list.(*unstructured.UnstructuredList); ok {
				return &meta.NoKindMatchError{GroupKind: u.GroupVersionKind().GroupKind()}
			}
			return c.List(ctx, list, opts...)
		},
	}).Build()
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, BuildNamespace: "bex-build"}
	secs, ok := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), nil)
	if !ok || secs != 180 {
		t.Errorf("build_seconds = %d (ok=%v), want 180: a cluster without kpack meters its Jobs as before", secs, ok)
	}
}

// w35/m1087: a static restore/publish Job (labeled app.bex.co/publish, not
// app.bex.co/build) runs during a static site's deploy_only and must record
// zero pipeline minutes.
func TestBuildSecondsIgnoresStaticPublishRestoreJobs(t *testing.T) {
	publishJob := meterJob("pub-web-rev-2", "bex-build", map[string]string{"app.bex.co/publish": "web"}, 0, 5, false)
	svc := meterService(t, publishJob)
	secs, ok := svc.queryBuildSeconds(context.Background(), "web", "tea-a", meterWindow, meterWindow.Add(time.Hour), nil)
	if !ok || secs != 0 {
		t.Fatalf("build_seconds = %d (ok=%v), want 0: static publish/restore Jobs do not bill pipeline minutes", secs, ok)
	}
}
