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
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/635: a release that is canceled, or that Render's Override policy
// replaces, while another waits. Its instances must go when it does, as they do
// with nothing waiting, and nothing that served may go with them.

// releaseServices are the service types a release rolls a Deployment for.
var releaseServices = []struct{ name, serviceType, tier string }{
	{"free web service", appv1alpha1.TypeWebService, "free"},
	{"paid web service", appv1alpha1.TypeWebService, "starter"},
	{"private service", appv1alpha1.TypePrivateService, ""},
	{"background worker", appv1alpha1.TypeBackgroundWorker, ""},
}

// replacedFirstRelease is the fixture's first release, rolling with an instance
// that is not ready.
func replacedFirstRelease(t *testing.T, serviceType, tier string) (*AppReconciler, client.Client, types.NamespacedName) {
	t.Helper()
	app := firstReleaseApp(serviceType, tier)
	app.UID = "uid-web" // the fake client assigns none; the pre-deploy Job is keyed on it
	r, cl, nn := lifecycleFixture(t, app, withInterceptor(deploymentGenerations))
	reconcileTwice(t, r, nn)
	if got := deploymentTemplateRevision(t, cl, nn); got != "rev-1" || deploymentReplicas(t, cl, nn) != 1 {
		t.Fatalf("setup: template %q at %d replicas, want release 1 rolling", got, deploymentReplicas(t, cl, nn))
	}
	setDeploymentStatus(t, cl, nn, statusFirstInstanceUnready)
	return r, cl, nn
}

// releaseEnd is a way a release ends. before sets the policy up, and end is
// what ends release generation, once a newer one was requested if one is.
type releaseEnd struct {
	name   string
	before func(*appv1alpha1.App)
	end    func(t *testing.T, cl client.Client, nn types.NamespacedName, generation int64)
}

// releaseEnds are the two ways a newer deploy finds the one in progress ended.
var releaseEnds = []releaseEnd{
	{"canceled", func(*appv1alpha1.App) {}, cancelReleaseAt},
	{"replaced under Override", func(a *appv1alpha1.App) {
		if a.Labels == nil {
			a.Labels = map[string]string{}
		}
		a.Labels[appv1alpha1.LabelOverlappingDeployPolicy] = appv1alpha1.OverlappingDeployPolicyOverride
	}, func(*testing.T, client.Client, types.NamespacedName, int64) {}},
}

// cancelReleaseAt is bex-api's stamp for a cancel of release generation.
func cancelReleaseAt(t *testing.T, cl client.Client, nn types.NamespacedName, generation int64) {
	t.Helper()
	stampCancel(t, cl, nn, generation, "")
}

// requirePass runs one pass, which must ask for another, and checks the release
// the Deployment carries, its scale and the release the App stored as current.
func requirePass(t *testing.T, r *AppReconciler, cl client.Client, nn types.NamespacedName, when, revision string, replicas int32, release int64) {
	t.Helper()
	res, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn})
	if err != nil {
		t.Fatal(err)
	}
	if res.RequeueAfter <= 0 {
		t.Fatalf("%s: nothing asks for the next pass", when)
	}
	if got, scale, gen := deploymentTemplateRevision(t, cl, nn), deploymentReplicas(t, cl, nn), liveApp(t, cl, nn).Status.ReleaseGeneration; got != revision || scale != replicas || gen != release {
		t.Fatalf("%s: template %s at %d replicas with release %d current, want %s at %d with %d",
			when, got, scale, gen, revision, replicas, release)
	}
}

// A rolling update keeps the old instance until a new one is ready, so the
// ended first release went on beside the waiting one, and took the service's
// traffic if it turned healthy. It stops before the waiting one starts.
func TestWaitingReleaseRollsOnceTheEndedFirstReleaseHasStopped(t *testing.T) {
	for _, service := range releaseServices {
		for _, ended := range releaseEnds {
			t.Run(service.name+"/"+ended.name, func(t *testing.T) {
				r, cl, nn := replacedFirstRelease(t, service.serviceType, service.tier)
				updateApp(t, cl, nn, ended.before)
				deployImageAt(t, cl, nn, "nginx:2", 2)
				ended.end(t, cl, nn, 1)

				requirePass(t, r, cl, nn, "the stop", "rev-1", 0, 1)
				requirePass(t, r, cl, nn, "before the deployment controller has scaled it down", "rev-1", 0, 1)
				setDeploymentStatus(t, cl, nn, statusDrained)
				requirePass(t, r, cl, nn, "once it has", "rev-2", 1, 2)
				if live := liveApp(t, cl, nn); live.Status.Phase != appv1alpha1.PhaseDeploying || live.Status.ActiveRevision != "" {
					t.Fatalf("phase %q active %q, want the waiting release Deploying and the ended one never served",
						live.Status.Phase, live.Status.ActiveRevision)
				}
				setDeploymentStatus(t, cl, nn, statusRolledOut)
				reconcileTwice(t, r, nn)
				if live := liveApp(t, cl, nn); live.Status.Phase != appv1alpha1.PhaseRunning || live.Status.ActiveRevision != "rev-2" {
					t.Fatalf("phase %q active %q, want the waiting release live", live.Status.Phase, live.Status.ActiveRevision)
				}
			})
		}
	}
}

// The waiting release's pre-deploy step runs with the canceled one stopped, not
// beside it.
func TestCanceledFirstReleaseStaysStoppedThroughTheNextOnesStep(t *testing.T) {
	r, cl, nn := replacedFirstRelease(t, appv1alpha1.TypeWebService, "starter")
	updateApp(t, cl, nn, func(a *appv1alpha1.App) { a.Spec.PreDeployCommand = "migrate" })
	deployImageAt(t, cl, nn, "nginx:2", 2)
	cancelReleaseAt(t, cl, nn, 1)
	requirePass(t, r, cl, nn, "the stop", "rev-1", 0, 1)
	setDeploymentStatus(t, cl, nn, statusDrained)
	requirePass(t, r, cl, nn, "the step starts", "rev-1", 0, 2)
	requirePass(t, r, cl, nn, "the step runs", "rev-1", 0, 2)
	passPreDeploy(t, cl, nn, 2)
	requirePass(t, r, cl, nn, "the step passed", "rev-2", 1, 2)
}

// A deploy requested so soon after a cancel with nothing waiting that the
// Deployment controller has not scaled the canceled release down yet.
func TestDeployRightAfterACancelWaitsForTheCanceledRelease(t *testing.T) {
	r, cl, nn := replacedFirstRelease(t, appv1alpha1.TypePrivateService, "")
	cancelReleaseAt(t, cl, nn, 1)
	reconcileOnce(t, r, nn)
	if got := deploymentReplicas(t, cl, nn); got != 0 {
		t.Fatalf("setup: replicas = %d, want the canceled release stopped", got)
	}
	deployImageAt(t, cl, nn, "nginx:2", 2)
	requirePass(t, r, cl, nn, "before the scale is observed", "rev-1", 0, 0)
	setDeploymentStatus(t, cl, nn, statusDrained)
	requirePass(t, r, cl, nn, "once it is", "rev-2", 1, 2)
}

// An instance that is ready answers requests, and with no release before it
// nothing else does. A cancel that lands between that and the pass that records
// the release live leaves it to the rolling update, which keeps it until the
// next one is ready (w8-routine/m160 decides which of the two such a cancel is).
func TestEndedFirstReleaseThatIsReadyIsNotStopped(t *testing.T) {
	for _, ended := range releaseEnds {
		t.Run(ended.name, func(t *testing.T) {
			r, cl, nn := replacedFirstRelease(t, appv1alpha1.TypeWebService, "starter")
			putReleasePod(t, cl, nn, corev1.PodStatus{Phase: corev1.PodRunning,
				Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}})
			updateApp(t, cl, nn, ended.before)
			deployImageAt(t, cl, nn, "nginx:2", 2)
			ended.end(t, cl, nn, 1)
			requirePass(t, r, cl, nn, "the next release", "rev-2", 1, 2)
			if got := liveDeployment(t, cl, nn).Spec.Strategy.RollingUpdate; got == nil || got.MaxUnavailable.IntValue() != 0 {
				t.Fatalf("strategy = %+v, want no ready instance removed before a new one is ready", got)
			}
		})
	}
}

// Over a release that served, a cancel never scales the service down, and the
// Deployment never runs the canceled release while the next one is held: it
// would take the served one's place as soon as it turned healthy.
func TestEndedReleaseOverAServedOneGivesWayToIt(t *testing.T) {
	for _, service := range releaseServices {
		for _, ended := range releaseEnds {
			for _, next := range []string{"rolls at once", "runs a step first"} {
				t.Run(service.name+"/"+ended.name+"/the next one "+next, func(t *testing.T) {
					app := firstReleaseApp(service.serviceType, service.tier)
					app.UID = "uid-web" // the fake client assigns none; the pre-deploy Job is keyed on it
					r, cl, nn := lifecycleFixture(t, app, withInterceptor(deploymentGenerations))
					served := rollFailingReleaseTwo(t, r, cl, nn)
					updateApp(t, cl, nn, func(a *appv1alpha1.App) {
						ended.before(a)
						if next == "runs a step first" {
							a.Spec.PreDeployCommand = "migrate"
						}
					})
					deployImageAt(t, cl, nn, "nginx:3", 3)
					ended.end(t, cl, nn, 2)

					if next == "runs a step first" {
						for _, when := range []string{"the step starts", "the step runs"} {
							requirePass(t, r, cl, nn, when, "rev-1", 1, 3)
							if got := deploymentTemplate(t, cl, nn); !equality.Semantic.DeepEqual(got, served) {
								t.Fatalf("%s: the template is not the one release 1 served with", when)
							}
							setDeploymentStatus(t, cl, nn, statusServedPodReady)
						}
						passPreDeploy(t, cl, nn, 3)
					}
					requirePass(t, r, cl, nn, "the next release", "rev-3", 1, 3)
					if got := liveApp(t, cl, nn).Status.ActiveRevision; got != "rev-1" {
						t.Fatalf("activeRevision = %q, want rev-1 until release 3 serves", got)
					}
					if got := liveDeployment(t, cl, nn).Spec.Strategy.RollingUpdate; got == nil || got.MaxUnavailable.IntValue() != 0 {
						t.Fatalf("strategy = %+v, want every served instance kept until a new one is ready", got)
					}
				})
			}
		}
	}
}

// With nothing waiting the served release's own template goes back, so its
// instances are never replaced.
func TestCanceledReleaseWithNothingWaitingLeavesTheServedOne(t *testing.T) {
	for _, service := range releaseServices {
		t.Run(service.name, func(t *testing.T) {
			r, cl, nn := lifecycleFixture(t, firstReleaseApp(service.serviceType, service.tier))
			served := rollFailingReleaseTwo(t, r, cl, nn)
			cancelReleaseAt(t, cl, nn, 2)
			reconcileTwice(t, r, nn)
			if got := deploymentTemplate(t, cl, nn); !equality.Semantic.DeepEqual(got, served) {
				t.Fatalf("template %q, want the one release 1 served with", got.Labels[labelRevision])
			}
			if got := deploymentReplicas(t, cl, nn); got != 1 {
				t.Fatalf("replicas = %d, want the served release kept running", got)
			}
		})
	}
}

// w8-routine/640: the release in flight is canceled after the one that waited
// behind it was, with a third requested since. The App's one cancel stamp names
// the newer of the two canceled.

// stampCancel writes bex-api's cancel stamp of release canceled, with survivor
// in the surviving release's place ("" for none).
func stampCancel(t *testing.T, cl client.Client, nn types.NamespacedName, canceled int64, survivor string) {
	t.Helper()
	updateApp(t, cl, nn, func(a *appv1alpha1.App) {
		a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = strconv.FormatInt(canceled, 10)
		delete(a.Annotations, appv1alpha1.AnnotationSurvivingReleaseGeneration)
		if survivor != "" {
			a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration] = survivor
		}
	})
}

// cancelWaitingThenRequest cancels the release requested behind inFlight, which
// survivor stands for in the stamp, and then requests another: the release in
// flight goes on through both.
func cancelWaitingThenRequest(t *testing.T, r *AppReconciler, cl client.Client, nn types.NamespacedName, inFlight int64, survivor string) (newest int64) {
	t.Helper()
	waiting, newest := inFlight+1, inFlight+2
	carried := "rev-" + strconv.FormatInt(inFlight, 10)
	deployImageAt(t, cl, nn, "nginx:waiting", waiting)
	requirePass(t, r, cl, nn, "with one waiting", carried, 1, inFlight)
	stampCancel(t, cl, nn, waiting, survivor)
	deployImageAt(t, cl, nn, "nginx:newest", newest)
	requirePass(t, r, cl, nn, "once the waiting one is canceled and another requested", carried, 1, inFlight)
	return newest
}

// A first release canceled that way is stopped, and the newest one starts, as
// when it is canceled with nothing canceled before it.
func TestFirstReleaseCanceledAfterTheWaitingOneStops(t *testing.T) {
	for _, service := range releaseServices {
		t.Run(service.name, func(t *testing.T) {
			r, cl, nn := replacedFirstRelease(t, service.serviceType, service.tier)
			cancelWaitingThenRequest(t, r, cl, nn, 1, "1")

			stampCancel(t, cl, nn, 2, appv1alpha1.NoSurvivingRelease)
			requirePass(t, r, cl, nn, "the stop", "rev-1", 0, 1)
			setDeploymentStatus(t, cl, nn, statusDrained)
			requirePass(t, r, cl, nn, "once it has stopped", "rev-3", 1, 3)
			setDeploymentStatus(t, cl, nn, statusRolledOut)
			reconcileTwice(t, r, nn)
			if live := liveApp(t, cl, nn); live.Status.Phase != appv1alpha1.PhaseRunning || live.Status.ActiveRevision != "rev-3" {
				t.Fatalf("phase %q active %q, want the newest release live", live.Status.Phase, live.Status.ActiveRevision)
			}
		})
	}
}

// Over a release that served, the one canceled gives way to it or to the newest
// one, and the service is never scaled down.
func TestReleaseCanceledAfterTheWaitingOneGivesWayToTheServedOne(t *testing.T) {
	for _, service := range releaseServices {
		for _, next := range []string{"rolls at once", "runs a step first"} {
			t.Run(service.name+"/the next one "+next, func(t *testing.T) {
				app := firstReleaseApp(service.serviceType, service.tier)
				app.UID = "uid-web" // the fake client assigns none; the pre-deploy Job is keyed on it
				r, cl, nn := lifecycleFixture(t, app, withInterceptor(deploymentGenerations))
				served := rollFailingReleaseTwo(t, r, cl, nn)
				cancelWaitingThenRequest(t, r, cl, nn, 2, "2")
				if next == "runs a step first" {
					updateApp(t, cl, nn, func(a *appv1alpha1.App) { a.Spec.PreDeployCommand = "migrate" })
				}

				stampCancel(t, cl, nn, 3, appv1alpha1.NoSurvivingRelease)
				if next == "runs a step first" {
					for _, when := range []string{"the step starts", "the step runs"} {
						requirePass(t, r, cl, nn, when, "rev-1", 1, 4)
						if got := deploymentTemplate(t, cl, nn); !equality.Semantic.DeepEqual(got, served) {
							t.Fatalf("%s: the template is not the one release 1 served with", when)
						}
						setDeploymentStatus(t, cl, nn, statusServedPodReady)
					}
					passPreDeploy(t, cl, nn, 4)
				}
				requirePass(t, r, cl, nn, "the newest release", "rev-4", 1, 4)
				if got := liveApp(t, cl, nn).Status.ActiveRevision; got != "rev-1" {
					t.Fatalf("activeRevision = %q, want rev-1 until release 4 serves", got)
				}
				if got := liveDeployment(t, cl, nn).Spec.Strategy.RollingUpdate; got == nil || got.MaxUnavailable.IntValue() != 0 {
					t.Fatalf("strategy = %+v, want every served instance kept until a new one is ready", got)
				}
			})
		}
	}
}

// Nobody canceled the release in flight here. Its stamp names it, or, from a
// bex-api before w8-routine/640 that a newer request overtook, names none: the
// release serves, and the newest one runs after it.
func TestReleaseInFlightGoesOnPastACancelOfTheWaitingOne(t *testing.T) {
	for _, tc := range []struct {
		name     string
		inFlight int64
	}{{"never served", 1}, {"over a served release", 2}} {
		revision := "rev-" + strconv.FormatInt(tc.inFlight, 10)
		for name, survivor := range map[string]string{"named": strconv.FormatInt(tc.inFlight, 10), "not named": ""} {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				r, cl, nn := lifecycleFixture(t, firstReleaseApp(appv1alpha1.TypeWebService, "starter"), withInterceptor(deploymentGenerations))
				if tc.inFlight == 1 {
					reconcileTwice(t, r, nn)
				} else {
					rollFailingReleaseTwo(t, r, cl, nn)
				}
				newest := cancelWaitingThenRequest(t, r, cl, nn, tc.inFlight, survivor)
				setDeploymentStatus(t, cl, nn, statusRolledOut)
				served := false
				for range 4 {
					reconcileOnce(t, r, nn)
					served = served || liveApp(t, cl, nn).Status.ActiveRevision == revision
				}
				if !served {
					t.Fatalf("%s never served", revision)
				}
				if got := liveApp(t, cl, nn).Status.ReleaseGeneration; got != newest {
					t.Fatalf("release %d current, want the newest one, %d, after it", got, newest)
				}
			})
		}
	}
}

// A stamp an older bex-api wrote for the cancel of the release in flight names
// no survivor either, and reads the same. The release goes on, as it did, and
// stops once bex-api says it was canceled.
func TestUnsaidCancelOfTheReleaseInFlightSettlesOnceSaid(t *testing.T) {
	r, cl, nn := replacedFirstRelease(t, appv1alpha1.TypeWebService, "free")
	cancelWaitingThenRequest(t, r, cl, nn, 1, "")
	requirePass(t, r, cl, nn, "unsaid", "rev-1", 1, 1)
	stampCancel(t, cl, nn, 2, appv1alpha1.NoSurvivingRelease)
	requirePass(t, r, cl, nn, "said", "rev-1", 0, 1)
	setDeploymentStatus(t, cl, nn, statusDrained)
	requirePass(t, r, cl, nn, "once it has stopped", "rev-3", 1, 3)
}

// The stamp can move twice before the operator looks, as when it restarts: the
// release it still holds was canceled, the next one runs, and a third behind
// that was canceled too. The one the stamp names runs, not the one still held.
func TestCancelStampedOverAnEarlierOneEndsTheReleaseStillHeld(t *testing.T) {
	r, cl, nn := replacedFirstRelease(t, appv1alpha1.TypeWebService, "starter")
	deployImageAt(t, cl, nn, "nginx:2", 2)
	deployImageAt(t, cl, nn, "nginx:2", 3)
	stampCancel(t, cl, nn, 3, "2")
	requirePass(t, r, cl, nn, "the stop", "rev-1", 0, 1)
	setDeploymentStatus(t, cl, nn, statusDrained)
	requirePass(t, r, cl, nn, "once it has stopped", "rev-2", 1, 2)
}

// A disk's volume is held on its node while the served release's instance takes
// it back, and the holder ends once that instance has it, though the next
// release is still held.
func TestServedReleaseTakesItsDiskBackWhileTheNextIsHeld(t *testing.T) {
	f := newFailedDiskRollout(t)
	setDeploymentStatus(t, f.c, f.nn, statusFirstInstanceUnready)
	updateApp(t, f.c, f.nn, func(a *appv1alpha1.App) { a.Spec.PreDeployCommand = "migrate" })
	deployImageAt(t, f.c, f.nn, "nginx:3", 3)
	cancelReleaseAt(t, f.c, f.nn, 2)

	reconcileOnce(t, f.r, f.nn)
	holder := f.holder()
	if holder == nil || diskJobNode(holder) != "node-a" {
		t.Fatalf("holder = %v, want one on node-a, where the canceled instance has the volume", holder)
	}
	f.expectNotRestored("with the holder just created")
	if prePull := f.prePull(); prePull != nil {
		f.endPull(f.prePullPod(prePull, pulledState), pulledState)
	}
	f.mount(f.holderPod(holder, false))
	reconcileOnce(t, f.r, f.nn)
	if got := deploymentTemplate(t, f.c, f.nn); !equality.Semantic.DeepEqual(got, f.served) {
		t.Fatalf("template %q, want release 1's once the volume is held", got.Labels[labelRevision])
	}

	f.deleteInstance(f.failed)
	restored := f.runInstance("restored", "node-a", corev1.PodPending)
	reconcileOnce(t, f.r, f.nn)
	if f.holder() == nil {
		t.Fatal("the holder ended before the served release's instance had the volume")
	}
	f.mount(restored)
	reconcileOnce(t, f.r, f.nn)
	if f.holder() != nil {
		t.Fatal("the holder outlived the mount it was held for")
	}
}

// A port change moves the Services to its first ready instance, before the
// release counts as served (w4/428). Canceled there, it hands them back with the
// Deployment, or they would stay on instances that are going.
func TestEarlyRoutedReleaseHandsTheServicesBackBehindAHeldOne(t *testing.T) {
	ctx := t.Context()
	network := func(revision string, primary int32, ports ...int32) *appv1alpha1.ImageNetworkStatus {
		return &appv1alpha1.ImageNetworkStatus{Image: "registry.test/db@sha256:" + revision, Revision: revision, PrimaryPort: primary, Ports: ports}
	}
	served, canceled := network("rev-1", 8123, 8123, 9000), network("rev-2", 9000, 9000)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: defaultAppsNamespace, UID: "uid-db", Generation: 3},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypePrivateService, Image: "registry.test/db:3", Subdomain: "db-qa",
			PortMode: appv1alpha1.PortModeImageV1, Replicas: 1},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "rev-1", ReleaseGeneration: 3,
			ServingNetwork: canceled, PriorServingNetwork: served, ImageNetwork: network("rev-3", 9000, 9000)},
	}
	r, cl, nn := lifecycleFixture(t, app)
	template := func(generation int64, serving *appv1alpha1.ImageNetworkStatus) *appsv1.Deployment {
		of := app.DeepCopy()
		of.Status.ReleaseGeneration, of.Status.ImageNetwork, of.Status.ServingNetwork = generation, serving, serving
		return project(of, deploymentParams{image: serving.Image, port: int(serving.PrimaryPort), replicas: 1})
	}
	recorded := app.DeepCopy()
	recorded.Status.ReleaseGeneration = 1
	want := template(1, served).Spec.Template
	if err := r.recordReleasePodTemplate(ctx, recorded, want); err != nil {
		t.Fatal(err)
	}
	dep := template(2, canceled)
	if err := cl.Create(ctx, dep); err != nil {
		t.Fatal(err)
	}

	live := liveApp(t, cl, nn)
	prior := &priorRelease{dep: dep, port: 9000}
	wait, err := r.restoreServedBehindHeld(ctx, &live, replicaPlan{prior: prior, replicas: 1})
	if err != nil || wait != 0 {
		t.Fatalf("wait %v, err %v, want the served release back at once", wait, err)
	}
	if prior.port != 8123 {
		t.Fatalf("the pass routes to port %d, want the served release's 8123", prior.port)
	}
	if got := deploymentTemplateRevision(t, cl, nn); got != "rev-1" {
		t.Fatalf("template %q, want the served release's", got)
	}
	if !equality.Semantic.DeepEqual(live.Status.ServingNetwork, served) || live.Status.PriorServingNetwork != nil {
		t.Fatalf("serving %+v prior %+v, want the served network back and no record", live.Status.ServingNetwork, live.Status.PriorServingNetwork)
	}
	var svc corev1.Service
	if err := cl.Get(ctx, nn, &svc); err != nil {
		t.Fatal(err)
	}
	if svc.Spec.Selector[labelRevision] != "rev-1" || svc.Spec.Ports[0].Port != 8123 {
		t.Fatalf("Service selects %v on %d, want the served release's instances on 8123", svc.Spec.Selector, svc.Spec.Ports[0].Port)
	}
}

// passPreDeploy records release generation's pre-deploy step as passed.
func passPreDeploy(t *testing.T, cl client.Client, nn types.NamespacedName, generation int64) {
	t.Helper()
	live := liveApp(t, cl, nn)
	if pd := live.Status.PreDeploy; pd == nil || pd.Generation != generation || pd.Status != appv1alpha1.PreDeployRunning {
		t.Fatalf("preDeploy = %+v, want release %d's step running", ptr.Deref(pd, appv1alpha1.PreDeployStatus{}), generation)
	}
	live.Status.PreDeploy.Status = appv1alpha1.PreDeploySucceeded
	live.Status.PreDeploy.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	if err := cl.Status().Update(context.Background(), &live); err != nil {
		t.Fatal(err)
	}
}
