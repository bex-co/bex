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
	"strconv"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/045: the pass that starts a release's pre-deploy step first records the
// release's managed OIDC decision in the App's status, at the resourceVersion
// the pass read. A writer that updates the App in between (the
// saved-configuration pass, bex-api) wins that race, and the API server
// answers 409. A lost race is a retry, not a verdict: the pass requeues, the
// next one starts the step's Job, and the deploy goes live once the step
// passes. It used to end the deploy pre_deploy_failed with "the pre-deploy
// command could not be started: Operation cannot be fulfilled on
// apps.app.bex.co …: the object has been modified" (dev-10, 2026-12-05).
var _ = Describe("A pre-deploy step whose start loses a status-write race (w22/045)", func() {
	var (
		nn           types.NamespacedName
		r            *AppReconciler
		armed, raced bool
		// release is the release whose decision write lost the race.
		release int64
	)
	run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
	settle := func() { GinkgoHelper(); reconcileToFixedPoint(run) }

	// newDecision reports that app's status write records a managed OIDC
	// decision the stored App does not have yet: managedOIDC's first write for
	// a release.
	newDecision := func(app *appv1alpha1.App) bool {
		if app.Status.ManagedOIDC == nil {
			return false
		}
		stored := envtestApp(client.ObjectKeyFromObject(app)).Status.ManagedOIDC
		return stored == nil || stored.Generation != app.Status.ManagedOIDC.Generation
	}
	BeforeEach(func() {
		armed, raced, release = false, false, 0
		base, err := client.NewWithWatch(cfg, client.Options{Scheme: scheme.Scheme})
		Expect(err).NotTo(HaveOccurred())
		// Once armed, the first status write that records a release's
		// decision races another writer, which updates the App first.
		cl := interceptor.NewClient(base, interceptor.Funcs{
			SubResourceUpdate: func(ctx context.Context, c client.Client, sub string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
				if app, ok := obj.(*appv1alpha1.App); ok && armed && !raced && sub == "status" && app.Name == nn.Name && newDecision(app) {
					raced, release = true, app.Status.ManagedOIDC.Generation
					other := envtestApp(nn)
					metav1.SetMetaDataAnnotation(&other.ObjectMeta, "test.bex.co/concurrent-write", "1")
					Expect(k8sClient.Update(ctx, other)).To(Succeed())
				}
				return c.SubResource(sub).Update(ctx, obj, opts...)
			},
		})
		r = &AppReconciler{Client: cl, Scheme: scheme.Scheme, Mode: ModeKubernetes}
	})
	create := func(name string, spec appv1alpha1.AppSpec) {
		GinkgoHelper()
		nn = types.NamespacedName{Name: name, Namespace: "default"}
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace}, Spec: spec})).To(Succeed())
		DeferCleanup(func() {
			deleteOwner(ctx, envtestApp(nn), run)
			background := metav1.DeletePropagationBackground
			for _, rev := range []string{"gen-1", "gen-2", "gen-3"} {
				_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: predeploy.JobName(name, rev), Namespace: nn.Namespace}},
					&client.DeleteOptions{PropagationPolicy: &background})
			}
		})
	}
	stepJob := func(release int64) (*batchv1.Job, error) {
		job := &batchv1.Job{}
		err := k8sClient.Get(ctx, types.NamespacedName{
			Name: predeploy.JobName(nn.Name, appv1alpha1.BuildRevision(release)), Namespace: nn.Namespace,
		}, job)
		return job, err
	}
	// raceThenGoLive runs passes until one loses the armed race, then checks
	// that pass requeued without a verdict, and that the following passes
	// start the step and, once it passes, take the release live.
	raceThenGoLive := func() {
		GinkgoHelper()
		armed = true
		var err error
		for pass := 0; pass < 5 && !raced; pass++ {
			_, err = run()
			if !raced {
				Expect(err).NotTo(HaveOccurred(), "pass %d, before the race", pass)
			}
		}
		Expect(raced).To(BeTrue(), "setup: no pass recorded the release's managed OIDC decision")
		Expect(apierrors.IsConflict(err)).To(BeTrue(), "the pass that lost the race returned %v, want the conflict, so it requeues", err)

		app := envtestApp(nn)
		Expect(app.Status.Phase).NotTo(Equal(appv1alpha1.PhaseFailed))
		if pd := app.Status.PreDeploy; pd != nil && pd.Generation == release {
			Expect(pd.Status).NotTo(Equal(appv1alpha1.PreDeployFailed), "a lost race was recorded as the step's verdict: %s", pd.Message)
		}
		_, err = stepJob(release)
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "setup: the race came before the step's Job, got %v", err)

		By("the next passes start the step")
		settle()
		job, err := stepJob(release)
		Expect(err).NotTo(HaveOccurred(), "the step's Job was created")
		pd := envtestApp(nn).Status.PreDeploy
		Expect(pd).NotTo(BeNil())
		Expect(pd.Generation).To(Equal(release))
		Expect(pd.Status).To(Equal(appv1alpha1.PreDeployRunning))

		By("the step passes and the release goes live")
		completeEnvtestJob(job, metav1.Now())
		settle()
		Expect(envtestApp(nn).Status.PreDeploy.Status).To(Equal(appv1alpha1.PreDeploySucceeded))
		markEnvtestDeploymentReady(nn)
		settle()
		app = envtestApp(nn)
		Expect(app.Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", release)), "the release serves")
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
	}

	It("starts a first release's step on the next pass", func() {
		create("pd-start-race-first", appv1alpha1.AppSpec{Image: "nginx:1", Port: 3000, Replicas: 1, PreDeployCommand: "sleep 40"})
		raceThenGoLive()
		Expect(envtestDeployment(nn).Spec.Template.Spec.Containers[0].Image).To(Equal("nginx:1"))
	})

	It("starts the step of a release over a served one on the next pass", func() {
		create("pd-start-race-served", appv1alpha1.AppSpec{Image: "nginx:1", Port: 3000, Replicas: 1})
		settle()
		markEnvtestDeploymentReady(nn)
		settle()
		Expect(envtestApp(nn).Status.ActiveRevision).To(Equal("rev-1"), "precondition: release 1 serves")

		app := envtestApp(nn)
		app.Spec.Image, app.Spec.PreDeployCommand = "nginx:2", "sleep 40"
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		app = envtestApp(nn)
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(app.Generation, 10))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())

		raceThenGoLive()
		Expect(envtestDeployment(nn).Spec.Template.Spec.Containers[0].Image).To(Equal("nginx:2"))
	})
})
