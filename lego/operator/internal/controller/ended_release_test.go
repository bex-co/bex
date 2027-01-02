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

// w8-routine/641: the served release is down when a newer one is canceled, so
// the rolling update has no available instance to remove the canceled one for.
// The operator stops it, and never one that may answer requests.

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

func TestCanceledInstanceStopsWhileTheServedOneIsDown(t *testing.T) {
	for _, service := range releaseServices {
		for name, instance := range map[string]corev1.PodStatus{"never ready": instanceNeverReady, "not started": instancePending} {
			t.Run(service.name+"/"+name, func(t *testing.T) {
				r, cl, nn := endedBesideADownOne(t, firstReleaseApp(service.serviceType, service.tier), longDown, nil, instance)
				cancelReleaseAt(t, cl, nn, 2)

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
			})
		}
	}
}

// A newer release written over the ended one has the Deployment controller make
// room by removing the oldest instances, the served release's. That release goes
// back first, the ended one stops, and the newer one rolls beside the served.
func TestWaitingReleaseRollsBesideTheDownServedOne(t *testing.T) {
	for _, service := range releaseServices {
		for _, ended := range releaseEnds {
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

// The canceled release answers, or may again in a moment, and nothing else does.
// It stays until the rolling update has another one ready.
func TestCanceledReleaseThatMayAnswerIsNotStopped(t *testing.T) {
	for name, instances := range map[string][]corev1.PodStatus{
		"ready":                                   {instanceReady},
		"was ready, and failed its last check":    {instanceFailsItsTest},
		"one of two was ready":                    {instanceNeverReady, instanceReady},
		"was ready, with a new instance starting": {instanceFailsItsTest, instancePending},
	} {
		for _, next := range []string{"nothing waits", "one rolls at once"} {
			t.Run(name+"/"+next, func(t *testing.T) {
				r, cl, nn := endedBesideADownOne(t, firstReleaseApp(appv1alpha1.TypeWebService, "starter"), longDown, nil, instances...)
				want := "rev-1"
				if next == "one rolls at once" {
					want = "rev-3"
					deployImageAt(t, cl, nn, "nginx:3", 3)
				}
				cancelReleaseAt(t, cl, nn, 2)
				for range 3 {
					reconcileOnce(t, r, nn)
					seeTemplate(t, cl, nn, longDown)
				}
				requireEnded(t, cl, nn, "after the cancel", int32(len(instances)))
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
