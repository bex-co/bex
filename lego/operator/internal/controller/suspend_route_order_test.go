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
	"slices"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/659: a suspend stopped the instances first and moved the public
// route after. A Traefik rebuild between the two writes kept a route with no
// instance behind it for up to two seconds, and visitors read 502 before the
// suspended page. The route moves first now, and a route that cannot be written
// never keeps the service running.

// suspendWrites records, in order, the writes that move a service's public
// route to the activator ("route") and that scale its Deployment to zero
// ("stop"). refuse, when set, answers each Ingress write first. Within a pass
// the route reads as it did at the pass's first read, as from an informer cache
// that has not seen the pass's own write, so writing it twice conflicts.
type suspendWrites struct {
	armed  bool
	order  []string
	refuse func() error
	seen   *networkingv1.Ingress
}

// pass runs one pass of r over nn.
func (w *suspendWrites) pass(t *testing.T, r *AppReconciler, nn types.NamespacedName) (time.Duration, error) {
	t.Helper()
	w.seen = nil
	res, err := r.Reconcile(t.Context(), reconcile.Request{NamespacedName: nn})
	return res.RequeueAfter, err
}

func (w *suspendWrites) mustPass(t *testing.T, r *AppReconciler, nn types.NamespacedName) time.Duration {
	t.Helper()
	wait, err := w.pass(t, r, nn)
	if err != nil {
		t.Fatal(err)
	}
	return wait
}

func (w *suspendWrites) option() fixtureOption {
	record := func(c client.Client, obj client.Object) error {
		if !w.armed {
			return nil
		}
		switch o := obj.(type) {
		case *networkingv1.Ingress:
			if w.refuse != nil {
				if err := w.refuse(); err != nil {
					return err
				}
			}
			if o.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name == activatorAliasName(o.Name) {
				w.order = append(w.order, "route")
			}
		case *appsv1.Deployment:
			var stored appsv1.Deployment
			if err := c.Get(context.Background(), client.ObjectKeyFromObject(o), &stored); err == nil &&
				specReplicas(&stored) > 0 && specReplicas(o) == 0 {
				w.order = append(w.order, "stop")
			}
		}
		return nil
	}
	return withInterceptor(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			ing, ok := obj.(*networkingv1.Ingress)
			ok = ok && w.armed && key.Name == "web"
			if ok && w.seen != nil {
				w.seen.DeepCopyInto(ing)
				return nil
			}
			err := c.Get(ctx, key, obj, opts...)
			if ok && err == nil {
				w.seen = ing.DeepCopy()
			}
			return err
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if err := record(c, obj); err != nil {
				return err
			}
			return c.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if err := record(c, obj); err != nil {
				return err
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
}

// suspendStage brings a serving service to the state its suspend finds it in.
type suspendStage func(*testing.T, *AppReconciler, client.Client, types.NamespacedName)

// suspendStages are the passes that stop a suspended service: the rollout's own
// and each hold of a newer release over the one that serves.
func suspendStages() map[string]suspendStage {
	return map[string]suspendStage{
		"nothing else in progress": func(*testing.T, *AppReconciler, client.Client, types.NamespacedName) {},
		"a build waiting for its slot": func(t *testing.T, r *AppReconciler, cl client.Client, nn types.NamespacedName) {
			r.MaxConcurrentBuilds = 1
			releaseTwoFromSource(t, cl, nn)
			reconcileOnce(t, r, nn)
			if got := appPhase(t, cl, nn); got != appv1alpha1.PhaseBuilding {
				t.Fatalf("setup: phase = %q, want Building", got)
			}
		},
		"a failed build": func(t *testing.T, r *AppReconciler, cl client.Client, nn types.NamespacedName) {
			releaseTwoFromSource(t, cl, nn)
			storeReleaseTwoBuildFailure(t, cl, nn, appv1alpha1.ConditionBuild)
			reconcileTwice(t, r, nn)
		},
		"a rollout in progress": func(t *testing.T, r *AppReconciler, cl client.Client, nn types.NamespacedName) {
			deployImageAt(t, cl, nn, "nginx:2", 2)
			reconcileOnce(t, r, nn)
			setDeploymentStatus(t, cl, nn, statusServedPodReady)
		},
		"a failed rollout": func(t *testing.T, r *AppReconciler, cl client.Client, nn types.NamespacedName) {
			deployImageAt(t, cl, nn, failingImage, 2)
			reconcileOnce(t, r, nn)
			setDeploymentStatus(t, cl, nn, statusRolloutFailedAt(1, time.Now()))
			reconcileTwice(t, r, nn)
		},
	}
}

// servingBeforeSuspend is a paid web service that serves on its own route, in
// the state stage leaves it.
func servingBeforeSuspend(t *testing.T, w *suspendWrites, stage suspendStage, change func(*appv1alpha1.App)) (*AppReconciler, client.Client, types.NamespacedName) {
	t.Helper()
	app := activeApp("tea-659")
	app.UID, app.Spec.Tier = "uid-web", "starter"
	if change != nil {
		change(app)
	}
	r, cl, nn := lifecycleFixture(t, app, w.option(), withObjects(buildSlotTaken(app.Namespace)))
	serveReleaseOne(t, r, cl, nn)
	stage(t, r, cl, nn)
	if got := ingressBackendName(t, cl, nn); got != nn.Name || deploymentReplicas(t, cl, nn) != 1 {
		t.Fatalf("setup: route = %q with %d replicas, want the service's own with 1", got, deploymentReplicas(t, cl, nn))
	}
	w.armed = true
	return r, cl, nn
}

func suspendNow(t *testing.T, cl client.Client, nn types.NamespacedName, annotation string) {
	t.Helper()
	updateApp(t, cl, nn, func(a *appv1alpha1.App) {
		a.HoldSuspension(annotation, "2026-12-27T00:00:00Z", time.Now())
		a.Generation = 9
	})
}

func TestASuspendMovesTheRouteBeforeItStopsTheInstance(t *testing.T) {
	conflicts := 1
	cases := map[string]struct {
		annotation string
		refuse     func() error
	}{
		"its owner's":      {annotation: appv1alpha1.AnnotationUserSuspended},
		"a billing hold's": {annotation: appv1alpha1.AnnotationBillingEnforcement},
		"over a route another writer just changed": {annotation: appv1alpha1.AnnotationUserSuspended, refuse: func() error {
			if conflicts--; conflicts < 0 {
				return nil
			}
			return apierrors.NewConflict(networkingv1.Resource("ingresses"), "web", errors.New("changed"))
		}},
	}
	for name, tc := range cases {
		for during, stage := range suspendStages() {
			t.Run(name+"/"+during, func(t *testing.T) {
				conflicts = 1
				w := &suspendWrites{refuse: tc.refuse}
				r, cl, nn := servingBeforeSuspend(t, w, stage, nil)
				suspendNow(t, cl, nn, tc.annotation)
				w.mustPass(t, r, nn)
				if want := []string{"route", "stop"}; !slices.Equal(w.order, want) {
					t.Fatalf("writes = %v, want %v", w.order, want)
				}
				w.mustPass(t, r, nn)
				w.seen = nil
				if got := ingressBackendName(t, cl, nn); got != activatorAliasName(nn.Name) || deploymentReplicas(t, cl, nn) != 0 {
					t.Fatalf("settled on route %q with %d replicas, want the activator with none", got, deploymentReplicas(t, cl, nn))
				}
			})
		}
	}
}

func TestASuspendNeverWaitsForARouteItCannotWrite(t *testing.T) {
	check := func(name string, stage suspendStage, change func(*appv1alpha1.App)) {
		t.Run(name, func(t *testing.T) {
			w := &suspendWrites{refuse: func() error { return errors.New("the route cannot be written") }}
			r, cl, nn := servingBeforeSuspend(t, w, stage, change)
			suspendNow(t, cl, nn, appv1alpha1.AnnotationBillingEnforcement)
			if _, err := w.pass(t, r, nn); err == nil {
				t.Error("the pass reported no error, want the route's, so it is retried")
			}
			if want := []string{"stop"}; !slices.Equal(w.order, want) {
				t.Fatalf("writes = %v, want %v in the first pass", w.order, want)
			}
			w.refuse = nil
			w.mustPass(t, r, nn)
			w.mustPass(t, r, nn)
			w.seen = nil
			if got := ingressBackendName(t, cl, nn); got != activatorAliasName(nn.Name) {
				t.Errorf("route = %q once it can be written, want the activator", got)
			}
		})
	}
	for during, stage := range suspendStages() {
		check(during, stage, nil)
	}
	check("a service with a disk", suspendStages()["nothing else in progress"], withDisk)
}

// An instance with a disk has no preStop drain (drainSecondsFor): it stops at
// once, so it keeps running until Traefik has had time to take the new route.
func TestASuspendKeepsAnInstanceWithNoDrainUntilItsRouteHasMoved(t *testing.T) {
	serving := suspendStages()["nothing else in progress"]
	t.Run("then stops it", func(t *testing.T) {
		w := &suspendWrites{}
		r, cl, nn := servingBeforeSuspend(t, w, serving, withDisk)
		suspendNow(t, cl, nn, appv1alpha1.AnnotationUserSuspended)
		// The route write itself brings the next pass at once.
		for range 3 {
			if wait := w.mustPass(t, r, nn); wait <= 0 || wait > suspendRoutingGrace {
				t.Fatalf("requeue = %v, want what is left of %v", wait, suspendRoutingGrace)
			}
		}
		if want := []string{"route"}; !slices.Equal(w.order, want) {
			t.Fatalf("writes within the grace = %v, want %v", w.order, want)
		}
		r.suspendRouteMoved.Store(liveUID(t, cl, nn), time.Now().Add(-suspendRoutingGrace))
		w.mustPass(t, r, nn)
		if want := []string{"route", "stop"}; !slices.Equal(w.order, want) {
			t.Fatalf("writes after the grace = %v, want %v", w.order, want)
		}
	})
	t.Run("again after a resume", func(t *testing.T) {
		w := &suspendWrites{}
		r, cl, nn := servingBeforeSuspend(t, w, serving, withDisk)
		suspendNow(t, cl, nn, appv1alpha1.AnnotationUserSuspended)
		w.mustPass(t, r, nn)
		r.suspendRouteMoved.Store(liveUID(t, cl, nn), time.Now().Add(-time.Hour))
		updateApp(t, cl, nn, func(a *appv1alpha1.App) { a.LiftSuspension(appv1alpha1.AnnotationUserSuspended) })
		w.mustPass(t, r, nn)
		suspendNow(t, cl, nn, appv1alpha1.AnnotationUserSuspended)
		w.mustPass(t, r, nn)
		if want := []string{"route", "route"}; !slices.Equal(w.order, want) {
			t.Fatalf("writes = %v, want %v: the second suspend has a grace of its own", w.order, want)
		}
	})
	t.Run("not when it does not serve", func(t *testing.T) {
		w := &suspendWrites{}
		r, cl, nn := servingBeforeSuspend(t, w, serving, withDisk)
		setDeploymentStatus(t, cl, nn, statusUnavailableSince(time.Now(), ""))
		suspendNow(t, cl, nn, appv1alpha1.AnnotationCrashLoopSuspended)
		w.mustPass(t, r, nn)
		if want := []string{"route", "stop"}; !slices.Equal(w.order, want) {
			t.Fatalf("writes = %v, want %v at once", w.order, want)
		}
	})
}

func liveUID(t *testing.T, cl client.Client, nn types.NamespacedName) types.UID {
	t.Helper()
	app := liveApp(t, cl, nn)
	return app.UID
}
