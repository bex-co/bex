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

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/641 and w8-routine/646: the served release is down when a newer one
// is canceled, or fails, so the rolling update has no available instance to
// remove the ended one for. The operator stops it, and never one that may answer
// requests.

// How a release ends with no newer one to end it. The next pass settles the two
// that fail.
var (
	endedCanceled = releaseEnds[0]
	endedFailed   = releaseEnd{"failed at its deadline", func(*appv1alpha1.App) {}, failReleaseAt}
	endedCrashed  = releaseEnd{"failed at startup", func(*appv1alpha1.App) {}, crashReleaseAt}
)

// failReleaseAt is the Deployment past its deadline, as unavailable as it was.
func failReleaseAt(t *testing.T, cl client.Client, nn types.NamespacedName, _ int64) {
	t.Helper()
	status := liveDeployment(t, cl, nn).Status
	status.Conditions = append(slices.Clone(status.Conditions), statusRolloutFailedAt(0, time.Now()).Conditions...)
	setDeploymentStatus(t, cl, nn, status)
}

// crashReleaseAt has every instance of release generation waiting out the
// back-off of a command that keeps exiting.
func crashReleaseAt(t *testing.T, cl client.Client, nn types.NamespacedName, generation int64) {
	t.Helper()
	var pods corev1.PodList
	if err := cl.List(context.Background(), &pods, client.InNamespace(nn.Namespace), client.MatchingLabels{labelRevision: "rev-" + strconv.FormatInt(generation, 10)}); err != nil {
		t.Fatal(err)
	}
	for _, pod := range pods.Items {
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: appContainerName, RestartCount: crashSettleRestarts,
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 1}}}}
		if err := cl.Status().Update(context.Background(), &pod); err != nil {
			t.Fatal(err)
		}
	}
}

// setStarted is when the instances of putReplicaSet started.
var setStarted = time.Now().Add(-20 * time.Minute).Truncate(time.Second)

// instanceStatus is an instance that started at setStarted and whose Ready last
// changed after later: the kubelet's first sync stamps both at once.
func instanceStatus(ready corev1.ConditionStatus, later time.Duration) corev1.PodStatus {
	started := metav1.NewTime(setStarted)
	return corev1.PodStatus{Phase: corev1.PodRunning, StartTime: &started, Conditions: []corev1.PodCondition{
		{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: started},
		{Type: corev1.PodReady, Status: ready, LastTransitionTime: metav1.NewTime(setStarted.Add(later))},
	}}
}

var (
	instanceNeverReady   = instanceStatus(corev1.ConditionFalse, 0)
	instanceReady        = instanceStatus(corev1.ConditionTrue, 20*time.Second)
	instanceFailsItsTest = instanceStatus(corev1.ConditionFalse, 25*time.Second)
	instancePending      = corev1.PodStatus{Phase: corev1.PodPending}
)

// putReplicaSet stores the ReplicaSet the Deployment controller made for
// revision, with an instance in each of the given states.
func putReplicaSet(t *testing.T, cl client.Client, nn types.NamespacedName, revision string, instances ...corev1.PodStatus) {
	t.Helper()
	dep := liveDeployment(t, cl, nn)
	tmpl := *dep.Spec.Template.DeepCopy()
	tmpl.Labels[labelRevision], tmpl.Labels[appsv1.DefaultDeploymentUniqueLabelKey] = revision, revision
	rs := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{Name: nn.Name + "-" + revision, Namespace: nn.Namespace, Labels: tmpl.Labels, Generation: 1,
			CreationTimestamp: metav1.NewTime(setStarted.Add(-time.Second)),
			OwnerReferences:   []metav1.OwnerReference{*metav1.NewControllerRef(&dep, appsv1.SchemeGroupVersion.WithKind("Deployment"))}},
		Spec:   appsv1.ReplicaSetSpec{Replicas: new(int32(len(instances))), Selector: &metav1.LabelSelector{MatchLabels: tmpl.Labels}, Template: tmpl},
		Status: appsv1.ReplicaSetStatus{ObservedGeneration: 1},
	}
	if err := cl.Create(context.Background(), rs); err != nil {
		t.Fatal(err)
	}
	for i, status := range instances {
		if err := cl.Create(context.Background(), &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: rs.Name + "-" + strconv.Itoa(i), Namespace: nn.Namespace,
			Labels: tmpl.Labels, CreationTimestamp: metav1.NewTime(setStarted)}, Status: status}); err != nil {
			t.Fatal(err)
		}
	}
}

func replicaSet(t *testing.T, cl client.Client, nn types.NamespacedName, revision string) *appsv1.ReplicaSet {
	t.Helper()
	rs := &appsv1.ReplicaSet{}
	if err := cl.Get(context.Background(), types.NamespacedName{Namespace: nn.Namespace, Name: nn.Name + "-" + revision}, rs); err != nil {
		t.Fatal(err)
	}
	return rs
}

// requireEnded checks how many instances release 2, which ended, is to run, and
// that release 1, which served, keeps its one.
func requireEnded(t *testing.T, cl client.Client, nn types.NamespacedName, when string, instances int32) {
	t.Helper()
	if one, two := *replicaSet(t, cl, nn, "rev-1").Spec.Replicas, *replicaSet(t, cl, nn, "rev-2").Spec.Replicas; one != 1 || two != instances {
		t.Fatalf("%s: release 1 runs %d instances and release 2 %d, want 1 and %d", when, one, two, instances)
	}
}

// seeStop is the ReplicaSet controller seeing the scale of revision's.
func seeStop(t *testing.T, cl client.Client, nn types.NamespacedName, revision string) {
	t.Helper()
	rs := replicaSet(t, cl, nn, revision)
	rs.Status.ObservedGeneration = rs.Generation
	if err := cl.Status().Update(context.Background(), rs); err != nil {
		t.Fatal(err)
	}
}

// controllerGenerations is deploymentGenerations with a ReplicaSet's generation
// moved by its scale. scaled, when set, decides the write first.
func controllerGenerations(scaled func() error) interceptor.Funcs {
	funcs := deploymentGenerations
	funcs.SubResourceUpdate = func(ctx context.Context, c client.Client, sub string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
		if sub == "scale" && scaled != nil {
			if err := scaled(); err != nil {
				return err
			}
		}
		if err := c.SubResource(sub).Update(ctx, obj, opts...); err != nil || sub != "scale" {
			return err
		}
		rs := &appsv1.ReplicaSet{}
		if err := c.Get(ctx, client.ObjectKeyFromObject(obj), rs); err != nil {
			return err
		}
		rs.Generation++
		return c.Update(ctx, rs)
	}
	return funcs
}

// endedBesideADownOne is a service whose served release, 1, has had no ready
// instance for down, and whose release 2 rolls with the given instances.
func endedBesideADownOne(t *testing.T, app *appv1alpha1.App, down time.Duration, scaled func() error, ended ...corev1.PodStatus) (*AppReconciler, client.Client, types.NamespacedName) {
	t.Helper()
	app.UID = "uid-web" // the fake client assigns none; the pre-deploy Job is keyed on it
	r, cl, nn := lifecycleFixture(t, app, withInterceptor(controllerGenerations(scaled)))
	rollFailingReleaseTwo(t, r, cl, nn)
	setDeploymentStatus(t, cl, nn, statusUnavailableSince(time.Now().Add(-down), ""))
	putReplicaSet(t, cl, nn, "rev-1", instanceFailsItsTest)
	putReplicaSet(t, cl, nn, "rev-2", ended...)
	return r, cl, nn
}

// seeTemplate is the Deployment controller seeing the Deployment as it is, with
// no instance ready for down.
func seeTemplate(t *testing.T, cl client.Client, nn types.NamespacedName, down time.Duration) {
	t.Helper()
	setDeploymentStatus(t, cl, nn, statusUnavailableSince(time.Now().Add(-down), ""))
}

const longDown = servedWakeBudget + time.Minute

func TestEndedInstanceStopsWhileTheServedOneIsDown(t *testing.T) {
	for _, service := range releaseServices {
		for _, ended := range []releaseEnd{endedCanceled, endedFailed, endedCrashed} {
			for name, instance := range map[string]corev1.PodStatus{"never ready": instanceNeverReady, "not started": instancePending} {
				t.Run(service.name+"/"+ended.name+"/"+name, func(t *testing.T) {
					r, cl, nn := endedBesideADownOne(t, firstReleaseApp(service.serviceType, service.tier), longDown, nil, instance)
					ended.end(t, cl, nn, 2)

					reconcileOnce(t, r, nn)
					if got := deploymentTemplateRevision(t, cl, nn); got != "rev-1" {
						t.Fatalf("template %s, want the served release's back", got)
					}
					// Scaled now, the Deployment controller would start it again.
					requireEnded(t, cl, nn, "before the Deployment controller has the served template", 1)
					reconcileOnce(t, r, nn)
					requireEnded(t, cl, nn, "still before it", 1)
					seeTemplate(t, cl, nn, longDown)
					reconcileOnce(t, r, nn)
					requireEnded(t, cl, nn, "after it", 0)
					seeStop(t, cl, nn, "rev-2")
					reconcileTwice(t, r, nn)
					if got := deploymentReplicas(t, cl, nn); got != 1 {
						t.Fatalf("replicas = %d, want the service kept running", got)
					}
					if got := liveApp(t, cl, nn).Status.ActiveRevision; got != "rev-1" {
						t.Fatalf("activeRevision = %q, want the served release's", got)
					}
				})
			}
		}
	}
}

// A newer release written over the ended one has the Deployment controller make
// room by removing the oldest instances, the served release's. That release goes
// back first, the ended one stops, and the newer one rolls beside the served.
func TestWaitingReleaseRollsBesideTheDownServedOne(t *testing.T) {
	for _, service := range releaseServices {
		for _, ended := range append(slices.Clone(releaseEnds), endedFailed, endedCrashed) {
			for _, next := range []string{"rolls at once", "runs a step first"} {
				t.Run(service.name+"/"+ended.name+"/the next one "+next, func(t *testing.T) {
					r, cl, nn := endedBesideADownOne(t, firstReleaseApp(service.serviceType, service.tier), longDown, nil, instanceNeverReady)
					updateApp(t, cl, nn, func(a *appv1alpha1.App) {
						ended.before(a)
						if next == "runs a step first" {
							a.Spec.PreDeployCommand = "migrate"
						}
					})
					deployImageAt(t, cl, nn, "nginx:3", 3)
					ended.end(t, cl, nn, 2)

					requirePass(t, r, cl, nn, "the served release goes back", "rev-1", 1, 2)
					requireEnded(t, cl, nn, "with it", 1)
					seeTemplate(t, cl, nn, longDown)
					requirePass(t, r, cl, nn, "the ended one stops", "rev-1", 1, 2)
					requireEnded(t, cl, nn, "with it", 0)
					requirePass(t, r, cl, nn, "before its ReplicaSet was seen stopped", "rev-1", 1, 2)
					seeStop(t, cl, nn, "rev-2")
					if next == "runs a step first" {
						requirePass(t, r, cl, nn, "the step starts", "rev-1", 1, 3)
						passPreDeploy(t, cl, nn, 3)
					}
					requirePass(t, r, cl, nn, "the next release", "rev-3", 1, 3)
					requireEnded(t, cl, nn, "at the end", 0)
				})
			}
		}
	}
}

// The served release went down during the canceled one's rollout. Back on its
// template, the next release would wait out servedWakeBudget for it
// (actStartServed), so it rolls at once, and the canceled one stops beside it.
func TestWaitingReleaseIsNotHeldForAServedOneJustDown(t *testing.T) {
	r, cl, nn := endedBesideADownOne(t, firstReleaseApp(appv1alpha1.TypeWebService, "starter"), time.Minute, nil, instanceNeverReady)
	deployImageAt(t, cl, nn, "nginx:3", 3)
	cancelReleaseAt(t, cl, nn, 2)
	requirePass(t, r, cl, nn, "the next release", "rev-3", 1, 3)
	requireEnded(t, cl, nn, "before the Deployment controller has it", 1)
	seeTemplate(t, cl, nn, time.Minute)
	requirePass(t, r, cl, nn, "the stop", "rev-3", 1, 3)
	requireEnded(t, cl, nn, "after it", 0)
}

// The ended release answers, or may again in a moment, and nothing else does. It
// stays until the rolling update has another one ready.
func TestEndedReleaseThatMayAnswerIsNotStopped(t *testing.T) {
	for name, instances := range map[string][]corev1.PodStatus{
		"ready":                                   {instanceReady},
		"was ready, and failed its last check":    {instanceFailsItsTest},
		"one of three was ready":                  {instanceNeverReady, instanceReady, instancePending},
		"was ready, with a new instance starting": {instanceFailsItsTest, instancePending},
	} {
		for _, ended := range []releaseEnd{endedCanceled, endedFailed} {
			for _, next := range []string{"nothing waits", "one rolls at once"} {
				t.Run(name+"/"+ended.name+"/"+next, func(t *testing.T) {
					r, cl, nn := endedBesideADownOne(t, firstReleaseApp(appv1alpha1.TypeWebService, "starter"), longDown, nil, instances...)
					want := "rev-1"
					if next == "one rolls at once" {
						want = "rev-3"
						deployImageAt(t, cl, nn, "nginx:3", 3)
					}
					ended.end(t, cl, nn, 2)
					for range 3 {
						reconcileOnce(t, r, nn)
						seeTemplate(t, cl, nn, longDown)
					}
					requireEnded(t, cl, nn, "after its end", int32(len(instances)))
					dep := liveDeployment(t, cl, nn)
					if got := dep.Spec.Template.Labels[labelRevision]; got != want || specReplicas(&dep) != 1 {
						t.Fatalf("template %s at %d replicas, want %s at 1", got, specReplicas(&dep), want)
					}
					if got := dep.Spec.Strategy.RollingUpdate; got == nil || got.MaxUnavailable.IntValue() != 0 {
						t.Fatalf("strategy = %+v, want no available instance removed before another is", got)
					}
				})
			}
		}
	}
}

// With no template of the served release left, its instances are gone for good
// and the Deployment goes on with the failed release: nothing else is there.
func TestFailedReleaseWithNothingToGoBackToIsNotStopped(t *testing.T) {
	r, cl, nn := endedBesideADownOne(t, firstReleaseApp(appv1alpha1.TypeWebService, "starter"), longDown, nil, instanceNeverReady)
	if err := cl.Delete(context.Background(), replicaSet(t, cl, nn, "rev-1")); err != nil {
		t.Fatal(err)
	}
	record := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: nn.Namespace, Name: appv1alpha1.ReleaseRecordName(nn.Name, 1)}}
	if err := cl.Delete(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	failReleaseAt(t, cl, nn, 2)
	for range 3 {
		reconcileOnce(t, r, nn)
		failReleaseAt(t, cl, nn, 2)
	}
	if got, sets := deploymentTemplateRevision(t, cl, nn), *replicaSet(t, cl, nn, "rev-2").Spec.Replicas; got != "rev-2" || sets != 1 || deploymentReplicas(t, cl, nn) != 1 {
		t.Fatalf("template %s, its ReplicaSet at %d, want release 2 left at 1", got, sets)
	}
}

// A verdict counts against the release it names, and only until that one serves.
func TestReleaseEnded(t *testing.T) {
	for name, tc := range map[string]struct {
		revision string
		served   string
		current  int64
		failed   int64
		canceled string
		want     bool
	}{
		"failed over a served one":             {revision: "rev-2", served: "rev-1", current: 2, failed: 2, want: true},
		"failed, with a newer one adopted":     {revision: "rev-2", served: "rev-1", current: 3, failed: 2, want: true},
		"the newer one":                        {revision: "rev-3", served: "rev-1", current: 3, failed: 2},
		"a first release that failed":          {revision: "rev-1", current: 2, failed: 1, want: true},
		"in flight":                            {revision: "rev-2", served: "rev-1", current: 2},
		"served, and failed on a later wake":   {revision: "rev-2", served: "rev-2", current: 2, failed: 2},
		"served, with a newer one that failed": {revision: "rev-1", served: "rev-1", current: 2, failed: 2},
		"canceled":                             {revision: "rev-2", served: "rev-1", current: 1, canceled: "2", want: true},
		"runs on past a cancel of a newer one": {revision: "rev-2", served: "rev-1", current: 2, canceled: "3"},
		"no release's":                         {revision: "", served: "rev-1", current: 2, failed: 2},
	} {
		t.Run(name, func(t *testing.T) {
			app := firstReleaseApp(appv1alpha1.TypeWebService, "starter")
			app.Status.ActiveRevision, app.Status.ReleaseGeneration = tc.served, tc.current
			if tc.canceled != "" {
				app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = tc.canceled
			}
			if tc.failed != 0 {
				app.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, ObservedGeneration: tc.failed}}
			}
			if got := releaseEnded(app, tc.revision); got != tc.want {
				t.Fatalf("releaseEnded = %v, want %v", got, tc.want)
			}
		})
	}
}

// Only the ended release's own ReplicaSets are stopped.
func TestStoppingACanceledReleaseLeavesEveryOther(t *testing.T) {
	r, cl, nn := endedBesideADownOne(t, firstReleaseApp(appv1alpha1.TypeWebService, "starter"), longDown, nil, instanceNeverReady)
	ctx := context.Background()
	foreign := replicaSet(t, cl, nn, "rev-2")
	foreign.ObjectMeta = metav1.ObjectMeta{Name: "foreign", Namespace: nn.Namespace, Labels: foreign.Labels, CreationTimestamp: foreign.CreationTimestamp,
		OwnerReferences: []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: "Deployment", Name: "other", UID: "someone-else", Controller: new(true)}}}
	if err := cl.Create(ctx, foreign); err != nil {
		t.Fatal(err)
	}
	cancelReleaseAt(t, cl, nn, 2)
	deployImageAt(t, cl, nn, "nginx:3", 3)
	putReplicaSet(t, cl, nn, "rev-3", instanceNeverReady)
	updateDeploymentRevision(t, cl, nn, "rev-3")
	seeTemplate(t, cl, nn, longDown)
	reconcileOnce(t, r, nn)
	requireEnded(t, cl, nn, "after the stop", 0)
	if err := cl.Get(ctx, client.ObjectKeyFromObject(foreign), foreign); err != nil {
		t.Fatal(err)
	}
	if got := *replicaSet(t, cl, nn, "rev-3").Spec.Replicas; got != 1 || *foreign.Spec.Replicas != 1 {
		t.Fatalf("the newer release runs %d instances and another Deployment %d, want both left at 1", got, *foreign.Spec.Replicas)
	}
}

func updateDeploymentRevision(t *testing.T, cl client.Client, nn types.NamespacedName, revision string) {
	t.Helper()
	dep := liveDeployment(t, cl, nn)
	dep.Spec.Template.Labels[labelRevision] = revision
	if err := cl.Update(context.Background(), &dep); err != nil {
		t.Fatal(err)
	}
}

// A conflict is a ReplicaSet that changed since it was read, as when an instance
// of it turned ready: it is read again. Any other refusal holds nothing up.
func TestRefusedStopNeverHoldsTheNextRelease(t *testing.T) {
	sets := schema.GroupResource{Group: "apps", Resource: "replicasets"}
	for name, tc := range map[string]struct {
		refusal error
		holds   bool
	}{
		"conflict":  {apierrors.NewConflict(sets, "web-rev-2", nil), true},
		"forbidden": {apierrors.NewForbidden(sets, "web-rev-2", nil), false},
	} {
		t.Run(name, func(t *testing.T) {
			asked := 0
			r, cl, nn := endedBesideADownOne(t, firstReleaseApp(appv1alpha1.TypeWebService, "starter"), longDown,
				func() error { asked++; return tc.refusal }, instanceNeverReady)
			deployImageAt(t, cl, nn, "nginx:3", 3)
			cancelReleaseAt(t, cl, nn, 2)
			requirePass(t, r, cl, nn, "the served release goes back", "rev-1", 1, 2)
			seeTemplate(t, cl, nn, longDown)
			revision, release := "rev-3", int64(3)
			if tc.holds {
				revision, release = "rev-1", 2
			}
			requirePass(t, r, cl, nn, "the refused stop", revision, 1, release)
			requireEnded(t, cl, nn, "after it", 1)
			if asked != 1 {
				t.Fatalf("asked %d times in the pass, want once", asked)
			}
		})
	}
}

func TestMayAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		instances []corev1.PodStatus
		created   time.Duration // after the ReplicaSet
		pinned    string        // the release the Service sends to alone
		want      bool
	}{
		"no instance yet":              {},
		"never ready":                  {instances: []corev1.PodStatus{instanceNeverReady}},
		"not started":                  {instances: []corev1.PodStatus{instancePending}},
		"ready":                        {instances: []corev1.PodStatus{instanceReady}, want: true},
		"failed a check since":         {instances: []corev1.PodStatus{instanceFailsItsTest}, want: true},
		"took the place of an earlier": {instances: []corev1.PodStatus{instanceNeverReady}, created: time.Hour, want: true},
		"ready, the Services' own":     {instances: []corev1.PodStatus{instanceReady}, pinned: "rev-2", want: true},
		"ready, left out of Services":  {instances: []corev1.PodStatus{instanceReady}, pinned: "rev-1"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			r, cl, nn := endedBesideADownOne(t, firstReleaseApp(appv1alpha1.TypeWebService, "starter"), longDown, nil, tc.instances...)
			rs, app := replicaSet(t, cl, nn, "rev-2"), liveApp(t, cl, nn)
			rs.CreationTimestamp = metav1.NewTime(setStarted.Add(-tc.created))
			if tc.pinned != "" {
				var svc corev1.Service
				if err := cl.Get(ctx, nn, &svc); err != nil {
					t.Fatal(err)
				}
				svc.Spec.Selector[labelRevision] = tc.pinned
				if err := cl.Update(ctx, &svc); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := r.mayAnswer(ctx, &app, rs); err != nil || got != tc.want {
				t.Fatalf("mayAnswer = %v, %v, want %v", got, err, tc.want)
			}
		})
	}
}

// routedPast is an image service whose release 2 took the routing early, off the
// served release 1, and then failed: the Deployment is back on release 1's
// template, or on that of release 3, which waited.
func routedPast(t *testing.T, template string, served, ended corev1.PodStatus) (*AppReconciler, client.Client, *appv1alpha1.App) {
	t.Helper()
	network := func(revision string, primary int32, ports ...int32) *appv1alpha1.ImageNetworkStatus {
		return &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@sha256:" + revision, Revision: revision, PrimaryPort: primary, Ports: ports}
	}
	app := webImageApp(2)
	app.Namespace = defaultAppsNamespace
	app.Status.ActiveRevision = "rev-1"
	app.Status.PriorServingNetwork, app.Status.ServingNetwork = network("rev-1", 3000, 22, 3000), network("rev-2", 8080, 8080)
	app.Status.ImageNetwork = app.Status.ServingNetwork.DeepCopy()
	app.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, ObservedGeneration: 2}}
	r, cl, nn := lifecycleFixture(t, app)
	if err := r.applyServingServices(t.Context(), app, 8080); err != nil {
		t.Fatal(err)
	}
	if template == "rev-3" {
		app.Status.ReleaseGeneration, app.Status.ImageNetwork = 3, network("rev-3", 80, 80)
	}
	dep := project(app, webParams())
	dep.UID, dep.Spec.Template.Labels[labelRevision] = "uid-dep", template
	if err := cl.Create(t.Context(), dep); err != nil {
		t.Fatal(err)
	}
	putReplicaSet(t, cl, nn, "rev-1", served)
	putReplicaSet(t, cl, nn, "rev-2", ended, instanceNeverReady)
	return r, cl, app
}

// requireRouting checks the release the stable Service sends to, the port it
// has first, and how many instances the failed release is to run.
func requireRouting(t *testing.T, cl client.Client, app *appv1alpha1.App, when, revision string, port, instances int32) {
	t.Helper()
	var svc corev1.Service
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(app), &svc); err != nil {
		t.Fatal(err)
	}
	got := *replicaSet(t, cl, client.ObjectKeyFromObject(app), "rev-2").Spec.Replicas
	if svc.Spec.Selector[labelRevision] != revision || svc.Spec.Ports[0].Port != port || got != instances {
		t.Fatalf("%s: the Service sends to %v on %d and release 2 runs %d, want %s on %d and %d",
			when, svc.Spec.Selector, svc.Spec.Ports[0].Port, got, revision, port, instances)
	}
}

// A failed release that took the traffic before its verdict keeps it while the
// served release is down, and that one gets it back as soon as it is ready.
func TestRoutingStaysWithAFailedReleaseThatAloneAnswers(t *testing.T) {
	for _, template := range []string{"rev-1", "rev-3"} {
		for name, ended := range map[string]corev1.PodStatus{"ready": instanceReady, "failed its last check": instanceFailsItsTest} {
			t.Run(template+"/"+name, func(t *testing.T) {
				r, cl, app := routedPast(t, template, instanceFailsItsTest, ended)
				for _, when := range []string{"at the verdict", "on a later pass"} {
					if err := r.restoreServedRouting(t.Context(), app); err != nil {
						t.Fatal(err)
					}
					if _, halted, err := r.stopEndedRelease(t.Context(), app); halted || err != nil {
						t.Fatalf("%s: halted %v, err %v", when, halted, err)
					}
					requireRouting(t, cl, app, when, "rev-2", 8080, 2)
				}
				if app.Status.PriorServingNetwork == nil {
					t.Fatal("the served release's network is gone: nothing to go back to")
				}

				var pod corev1.Pod
				if err := cl.Get(t.Context(), types.NamespacedName{Namespace: app.Namespace, Name: app.Name + "-rev-1-0"}, &pod); err != nil {
					t.Fatal(err)
				}
				pod.Status = instanceReady
				if err := cl.Status().Update(t.Context(), &pod); err != nil {
					t.Fatal(err)
				}
				waits := template == "rev-3"
				if _, halted, err := r.stopEndedRelease(t.Context(), app); halted != waits || err != nil {
					t.Fatalf("with the served release ready: halted %v, err %v, want %v: only a newer release waits for the stop", halted, err, waits)
				}
				requireRouting(t, cl, app, "with the served release ready", "rev-1", 22, 0)
				if got := app.Status.ServingNetwork.Revision; got != "rev-1" || app.Status.PriorServingNetwork != nil {
					t.Fatalf("serving network %s, prior %v, want the served release's and none", got, app.Status.PriorServingNetwork)
				}
			})
		}
	}
}

// Nothing holds the Services on a failed release that never answered, or beside
// a served release that does.
func TestRoutingLeavesAFailedReleaseThatIsNotNeeded(t *testing.T) {
	for name, tc := range map[string]struct{ served, ended corev1.PodStatus }{
		"the served release is ready": {instanceReady, instanceReady},
		"it never answered":           {instanceFailsItsTest, instanceNeverReady},
	} {
		t.Run(name, func(t *testing.T) {
			r, cl, app := routedPast(t, "rev-1", tc.served, tc.ended)
			if err := r.restoreServedRouting(t.Context(), app); err != nil {
				t.Fatal(err)
			}
			requireRouting(t, cl, app, "at the verdict", "rev-1", 22, 2)
		})
	}
}

// A newer release that takes the routing from a failed one leaves the served
// release's network on record, so that its own failure goes back to that one.
func TestRoutingTakenFromAFailedReleaseGoesBackToTheServedOne(t *testing.T) {
	r, cl, app := routedPast(t, "rev-3", instanceFailsItsTest, instanceReady)
	dep := liveDeployment(t, cl, client.ObjectKeyFromObject(app))
	putReplicaSet(t, cl, client.ObjectKeyFromObject(app), "rev-3", instanceReady)
	if _, err := r.promoteEarly(t.Context(), app, &dep, dep.Spec.Template.DeepCopy(), app.Status.ImageNetwork.Image, 80, 1); err != nil {
		t.Fatal(err)
	}
	if serving, prior := app.Status.ServingNetwork, app.Status.PriorServingNetwork; serving.Revision != "rev-3" || prior == nil || prior.Revision != "rev-1" {
		t.Fatalf("serving %+v, prior %+v, want release 3's with the served release's on record", serving, prior)
	}
}

// The served release goes back ahead of a newer one only where the rollout would
// take its instances, and where the newer one does not then wait for it.
func TestServedGivesWay(t *testing.T) {
	now := time.Now()
	for name, tc := range map[string]struct {
		down  time.Duration
		ready int32
		disk  bool
		alone bool // no newer release waits
		want  bool
	}{
		"up":                            {ready: 1},
		"down for longer than the wait": {down: longDown, want: true},
		"just down":                     {down: time.Minute},
		"just down in part":             {down: time.Minute, ready: 1, want: true},
		"down, nothing waits":           {down: longDown, alone: true},
		"down, with a disk":             {down: longDown, disk: true},
	} {
		t.Run(name, func(t *testing.T) {
			app := firstReleaseApp(appv1alpha1.TypeWebService, "starter")
			app.Status.ActiveRevision, app.Status.ReleaseGeneration = "rev-1", 3
			if tc.alone {
				app.Status.ReleaseGeneration = 1
			}
			if tc.disk {
				app.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1}
			}
			dep := &appsv1.Deployment{Status: appsv1.DeploymentStatus{ReadyReplicas: tc.ready}}
			if tc.down > 0 {
				dep.Status.Conditions = statusUnavailableSince(now.Add(-tc.down), "").Conditions
			}
			if got := servedGivesWay(app, dep, now); got != tc.want {
				t.Fatalf("servedGivesWay = %v, want %v", got, tc.want)
			}
		})
	}
}
