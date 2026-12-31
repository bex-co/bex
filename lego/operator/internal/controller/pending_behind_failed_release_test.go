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
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/m1225: Render's default overlap policy, Wait, runs a deploy triggered
// while another is in progress once that one finishes, whatever its result
// (render.com/docs/deploys). On production a deploy waiting behind a disk
// service's first release ended update_failed with that release's reason two
// seconds after it, and no pod of its release ever ran: the pass that adopted
// it reported it Failed while it waited for its disk holder, and once its
// template was written the deployment controller, which keeps the failed
// rollout's ProgressDeadlineExceeded until a Recreate rollout's old pods are
// gone, had it settled failed and stopped.
func TestReleaseWaitingBehindAFailedFirstReleaseRunsItsOwnRollout(t *testing.T) {
	for _, tc := range []struct {
		disk, passes bool
	}{{true, true}, {true, false}, {false, true}, {false, false}} {
		t.Run(fmt.Sprintf("disk=%v,passes=%v", tc.disk, tc.passes), func(t *testing.T) {
			app := activeApp("tea-w22m1225")
			app.UID = "w22m1225-uid"
			app.Spec.Tier = "starter"
			if tc.disk {
				app.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/app/data", SizeGB: 1}
			}
			var uids atomic.Int32
			r, cl, nn := lifecycleFixture(t, app,
				withObjects(&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node-a"}}),
				withInterceptor(interceptor.Funcs{
					Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
						if obj.GetUID() == "" {
							obj.SetUID(types.UID(fmt.Sprintf("%s-uid-%d", obj.GetName(), uids.Add(1))))
						}
						return c.Create(ctx, obj, opts...)
					},
				}))
			f := &diskHoldFixture{t: t, c: cl, r: r, app: app, replicas: 1}

			// Release 1, the first, rolls and its instance runs on node-a
			// without ever passing its health check.
			deployImageAt(t, cl, nn, "nginx:1", 1)
			reconcileTwice(t, r, nn)
			if got := deploymentTemplateRevision(t, cl, nn); got != "rev-1" {
				t.Fatalf("setup: template %q, want release 1 rolling", got)
			}
			f.runInstance("one", "node-a", corev1.PodRunning)
			setDeploymentStatus(t, cl, nn, statusFirstInstanceUnready)

			// A config change is requested behind it and waits.
			deployImageAt(t, cl, nn, "nginx:2", 2)
			reconcileOnce(t, r, nn)
			if got := liveApp(t, cl, nn).Status.ReleaseGeneration; got != 1 {
				t.Fatalf("setup: status.releaseGeneration = %d while release 1 rolls, want release 2 waiting behind it", got)
			}

			// Release 1 passes its deadline, 15 minutes after its rollout
			// began, and settles failed.
			began := liveApp(t, cl, nn)
			if rec := began.Status.ReleaseRollout; rec == nil || rec.Generation != 1 {
				t.Fatalf("setup: releaseRollout = %+v, want release 1's", rec)
			}
			began.Status.ReleaseRollout.StartedAt = metav1.NewMicroTime(time.Now().Add(-16 * time.Minute))
			if err := cl.Status().Update(context.Background(), &began); err != nil {
				t.Fatal(err)
			}
			failedAt := time.Now().Add(-time.Minute)
			setDeploymentStatus(t, cl, nn, statusRolloutFailedAt(0, failedAt))
			reconcileOnce(t, r, nn)
			got := liveApp(t, cl, nn)
			if v := meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionRollout); v == nil || v.Status != metav1.ConditionFalse || v.ObservedGeneration != 1 {
				t.Fatalf("Rollout = %+v, want release 1 settled failed", v)
			}

			stopReleaseOne(t, r, cl, nn)

			// Each later pass adopts release 2 and rolls it. No status the
			// deploy reconciler reads may report release 2 failed before its
			// own rollout has run: Failed beside release 2's generation closes
			// its deploy with release 1's reason.
			requireNotFailed := func(when string) {
				t.Helper()
				got := liveApp(t, cl, nn)
				if got.Status.ReleaseGeneration == 2 && got.Status.Phase == appv1alpha1.PhaseFailed {
					t.Fatalf("%s: phase Failed with release 2 in flight, which closes its deploy with release 1's verdict", when)
				}
				if v := meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionRollout); v != nil && v.ObservedGeneration == 2 && v.Status == metav1.ConditionFalse {
					t.Fatalf("%s: release 2 settled failed (%s) before its own rollout ran", when, v.Message)
				}
			}
			reconcileOnce(t, r, nn)
			requireNotFailed("the pass that adopts release 2")
			if got := liveApp(t, cl, nn).Status.ReleaseGeneration; got != 2 {
				t.Fatalf("status.releaseGeneration = %d after release 1 failed, want release 2 adopted", got)
			}
			if tc.disk {
				holder := f.holder()
				if holder == nil {
					t.Fatal("no holder keeps the volume through release 2's rollout")
				}
				if prePull := f.prePull(); prePull != nil {
					f.endPull(f.prePullPod(prePull, pulledState), pulledState)
				}
				f.mount(f.holderPod(holder, false))
				reconcileOnce(t, r, nn)
				requireNotFailed("the pass after the holder mounted")
			}
			if got := deploymentTemplateRevision(t, cl, nn); got != "rev-2" {
				t.Fatalf("template %q, want release 2's own rollout written", got)
			}

			// The deployment controller observed release 2's template, but a
			// Recreate rollout keeps the failed rollout's verdict until the
			// old instance is gone.
			setDeploymentStatus(t, cl, nn, statusRolloutFailedAt(0, failedAt))
			reconcileOnce(t, r, nn)
			requireNotFailed("the pass that reads the failed rollout's verdict at release 2's template")
			if got := appPhase(t, cl, nn); got != appv1alpha1.PhaseDeploying {
				t.Fatalf("phase = %q, want release 2 Deploying", got)
			}
			if got := deploymentReplicas(t, cl, nn); got != 1 {
				t.Fatalf("replicas = %d, want release 2's instance asked for", got)
			}

			// Release 2 ends on its own result.
			if !tc.passes {
				setDeploymentStatus(t, cl, nn, statusRolloutFailedAt(0, time.Now()))
				reconcileOnce(t, r, nn)
				v := meta.FindStatusCondition(liveApp(t, cl, nn).Status.Conditions, appv1alpha1.ConditionRollout)
				if v == nil || v.Status != metav1.ConditionFalse || v.ObservedGeneration != 2 {
					t.Fatalf("Rollout = %+v, want release 2 settled failed on its own deadline", v)
				}
				return
			}
			setDeploymentStatus(t, cl, nn, statusRolledOut)
			reconcileTwice(t, r, nn)
			got = liveApp(t, cl, nn)
			if got.Status.Phase != appv1alpha1.PhaseRunning || got.Status.ActiveRevision != "rev-2" {
				t.Fatalf("phase %q, active %q: want release 2 live", got.Status.Phase, got.Status.ActiveRevision)
			}
		})
	}
}

// stopReleaseOne runs the pass that stops the failed release 1, whose instance
// would otherwise go on starting until release 2's is ready (w3-routine/365).
func stopReleaseOne(t *testing.T, r *AppReconciler, cl client.Client, nn types.NamespacedName) {
	t.Helper()
	reconcileOnce(t, r, nn)
	if got, gen := deploymentReplicas(t, cl, nn), liveApp(t, cl, nn).Status.ReleaseGeneration; got != 0 || gen != 1 {
		t.Fatalf("replicas = %d with release %d current, want release 1 stopped before release 2 is adopted", got, gen)
	}
}

// statusFirstInstanceUnready is a rollout in progress whose one instance is
// not ready.
var statusFirstInstanceUnready = appsv1.DeploymentStatus{Replicas: 1, UpdatedReplicas: 1, UnavailableReplicas: 1}
