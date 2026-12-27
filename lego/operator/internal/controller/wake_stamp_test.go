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

	appsv1 "k8s.io/api/apps/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/657: the operator starts a parked Free web service itself, for a
// deploy or a resume, and no request stamped that wake. The activator then took
// the instance that was starting for one failing its health check, and answered
// visitors 502 until it was ready. The pass that starts the service stamps the
// wake before the scale-up or a phase can show it, and the public route stays on
// the activator until an instance is ready.

// wakeStamp is the App's wake stamp, the zero time when it has none.
func wakeStamp(app *appv1alpha1.App) time.Time {
	at, _ := time.Parse(time.RFC3339, app.Annotations[appv1alpha1.AnnotationWakeStarted])
	return at
}

// watchForUnstampedStart fails t when a write starts the App's Deployment, or
// moves its phase to Deploying, before the stored App carries a wake stamp.
func watchForUnstampedStart(t *testing.T) (opt fixtureOption, arm func()) {
	armed := false
	check := func(c client.WithWatch, obj client.Object) {
		started := ""
		switch o := obj.(type) {
		case *appsv1.Deployment:
			if specReplicas(o) > 0 {
				started = "scaled the Deployment up"
			}
		case *appv1alpha1.App:
			if o.Status.Phase == appv1alpha1.PhaseDeploying {
				started = "wrote phase Deploying"
			}
		}
		if !armed || started == "" {
			return
		}
		var app appv1alpha1.App
		if err := c.Get(context.Background(), client.ObjectKeyFromObject(obj), &app); err != nil || wakeStamp(&app).IsZero() {
			t.Errorf("%s with no wake stamped (%v)", started, err)
		}
	}
	return withInterceptor(interceptor.Funcs{
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			check(c, obj)
			return c.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if dep, ok := obj.(*appsv1.Deployment); ok {
				check(c, dep)
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
		SubResourceUpdate: func(ctx context.Context, c client.Client, sub string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
			if app, ok := obj.(*appv1alpha1.App); ok {
				check(c.(client.WithWatch), app)
			}
			return c.SubResource(sub).Update(ctx, obj, opts...)
		},
	}), func() { armed = true }
}

func TestStartingAParkedFreeServiceStampsTheWake(t *testing.T) {
	hold := func(annotation string) func(*appv1alpha1.App) {
		return func(a *appv1alpha1.App) { a.HoldSuspension(annotation, "2026-12-01T00:00:00Z", time.Now()) }
	}
	lift := func(annotation string) func(*appv1alpha1.App) {
		return func(a *appv1alpha1.App) { a.LiftSuspension(annotation) }
	}
	type step = func(*appv1alpha1.App)
	cases := map[string]struct{ park, start step }{
		"the user's resume":        {hold(appv1alpha1.AnnotationUserSuspended), lift(appv1alpha1.AnnotationUserSuspended)},
		"a new month's Free hours": {hold(appv1alpha1.AnnotationFreeHoursSuspended), lift(appv1alpha1.AnnotationFreeHoursSuspended)},
		"a new month's bandwidth":  {hold(appv1alpha1.AnnotationBandwidthSuspended), lift(appv1alpha1.AnnotationBandwidthSuspended)},
		"a lifted high egress":     {hold(appv1alpha1.AnnotationHighEgressSuspended), lift(appv1alpha1.AnnotationHighEgressSuspended)},
		"a lifted crash loop":      {hold(appv1alpha1.AnnotationCrashLoopSuspended), lift(appv1alpha1.AnnotationCrashLoopSuspended)},
		"a paid invoice":           {hold(appv1alpha1.AnnotationBillingEnforcement), lift(appv1alpha1.AnnotationBillingEnforcement)},
		"a move to a paid plan": {hold(appv1alpha1.AnnotationFreeHoursSuspended), func(a *appv1alpha1.App) {
			a.LiftSuspension(appv1alpha1.AnnotationFreeHoursSuspended)
			a.Spec.Tier = "starter"
			a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
		}},
		"a deploy while asleep": {nil, func(a *appv1alpha1.App) {
			a.Spec.Image = "nginx:2"
			a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
		}},
		"an upgrade while asleep": {nil, func(a *appv1alpha1.App) {
			a.Spec.Tier = "starter"
			a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			opt, arm := watchForUnstampedStart(t)
			r, cl, nn := lifecycleFixture(t, activeApp("tea-657"), opt)
			serveReleaseOne(t, r, cl, nn)
			if tc.park == nil {
				parkIdle(t, r, cl, nn)
			} else {
				updateApp(t, cl, nn, func(a *appv1alpha1.App) { tc.park(a); a.Generation = 2 })
				reconcileTwice(t, r, nn)
				setDeploymentStatus(t, cl, nn, statusDrained)
			}
			if app := liveApp(t, cl, nn); app.Status.Phase != appv1alpha1.PhaseHibernated || !wakeStamp(&app).IsZero() {
				t.Fatalf("setup: phase %q with wake stamp %v, want it parked and never woken", app.Status.Phase, wakeStamp(&app))
			}

			arm()
			updateApp(t, cl, nn, func(a *appv1alpha1.App) { tc.start(a); a.Generation = 3 })
			reconcileTwice(t, r, nn)
			app := liveApp(t, cl, nn)
			if got := deploymentReplicas(t, cl, nn); got != 1 {
				t.Fatalf("replicas = %d, want the service started", got)
			}
			if at := wakeStamp(&app); time.Since(at) > time.Minute {
				t.Fatalf("wake stamp = %v, want now", at)
			}
			if got := ingressBackendName(t, cl, nn); got != activatorAliasName(nn.Name) {
				t.Fatalf("route = %q while no instance is ready, want the activator", got)
			}

			// The wake is stamped once: later passes over the starting instance
			// must not keep an instance that never becomes ready "waking".
			const earlier = "2026-12-01T00:00:00Z"
			updateApp(t, cl, nn, func(a *appv1alpha1.App) { a.Annotations[appv1alpha1.AnnotationWakeStarted] = earlier })
			reconcileTwice(t, r, nn)
			if app = liveApp(t, cl, nn); app.Annotations[appv1alpha1.AnnotationWakeStarted] != earlier {
				t.Errorf("a pass over a starting instance stamped the wake again")
			}
			setDeploymentStatus(t, cl, nn, statusServedPodReady)
			reconcileTwice(t, r, nn)
			if got := ingressBackendName(t, cl, nn); got != nn.Name {
				t.Errorf("route = %q once an instance is ready, want the service's own", got)
			}
		})
	}
}

// An instance that fails its health check is not a wake: the activator answers
// it 502 (w9/m789). Nor is a paid service's start, which no visitor waits
// behind the activator for.
func TestOnlyAStartFromZeroOfAFreeServiceStampsTheWake(t *testing.T) {
	t.Run("a failed health check", func(t *testing.T) {
		r, cl, nn := lifecycleFixture(t, activeApp("tea-657"))
		serveReleaseOne(t, r, cl, nn)
		setDeploymentStatus(t, cl, nn, statusUnavailableSince(time.Now(), ""))
		reconcileTwice(t, r, nn)
		if got := ingressBackendName(t, cl, nn); got != activatorAliasName(nn.Name) {
			t.Fatalf("setup: route = %q, want the readiness hold", got)
		}
		if app := liveApp(t, cl, nn); !wakeStamp(&app).IsZero() {
			t.Fatalf("a failing instance was stamped as a wake at %v", wakeStamp(&app))
		}
	})
	t.Run("a paid service's resume", func(t *testing.T) {
		app := activeApp("tea-657")
		app.Spec.Tier = "starter"
		r, cl, nn := lifecycleFixture(t, app)
		serveReleaseOne(t, r, cl, nn)
		setSuspendedAt(t, cl, nn, true, 2)
		reconcileTwice(t, r, nn)
		setDeploymentStatus(t, cl, nn, statusDrained)
		setSuspendedAt(t, cl, nn, false, 3)
		reconcileTwice(t, r, nn)
		if got := deploymentReplicas(t, cl, nn); got != 1 {
			t.Fatalf("replicas = %d, want the service resumed", got)
		}
		if app := liveApp(t, cl, nn); !wakeStamp(&app).IsZero() {
			t.Fatalf("a paid service was stamped as waking at %v", wakeStamp(&app))
		}
	})
}
