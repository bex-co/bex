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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/652: a failed release's hold (projectRolloutHold) goes with its
// pod template. Left on the Deployment, Kubernetes copied its minReadySeconds
// onto the ReplicaSet of the served release, which was the current one again.
// Instances Ready for less than that were not available, and the next release's
// rollout removes old instances that are not available first: the service
// answered 502 until a new one was ready. Envtest runs no Deployment
// controller, so these specs pin what the operator writes for it.
var _ = Describe("A release that fails while it holds the serving instances (w34-routine/652)", func() {
	DescribeTable("hands the Deployment back holding nothing",
		func(name string, hold int32, atRest appsv1.DeploymentStrategy, shape func(*appv1alpha1.AppSpec)) {
			nn := types.NamespacedName{Name: name, Namespace: "default"}
			r := &AppReconciler{
				Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes,
				HTTPClient: imageConfigRegistry(GinkgoT(), `"8080/tcp":{}`),
			}
			run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
				Spec: appv1alpha1.AppSpec{
					Image: "docker.io/example/app:v1", Type: appv1alpha1.TypeWebService,
					PortMode: appv1alpha1.PortModeWebImageV1, Replicas: 1, Tier: "standard",
				},
			}
			shape(&app.Spec)
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			DeferCleanup(func() { deleteOwner(ctx, envtestApp(nn), run) })
			reconcileToFixedPoint(run)
			if app = envtestApp(nn); webImageHTTPSelectionPending(app) {
				app.Status.ImageNetwork.HTTPSelection = appv1alpha1.HTTPSelectionDetected
				Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
				reconcileToFixedPoint(run)
			}
			serveEnvtestRelease(nn, func() { reconcileToFixedPoint(run) })
			served := envtestDeployment(nn)

			By("another image rolls, holding the serving instances")
			r.HTTPClient = imageConfigRegistry(GinkgoT(), `"9090/tcp":{}`)
			app = envtestApp(nn)
			app.Spec.Image = "docker.io/example/app:v2"
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			reconcileToFixedPoint(run)
			held := envtestDeployment(nn)
			Expect(held.Spec.Template.Labels[labelRevision]).To(Equal("rev-2"))
			Expect(held.Spec.MinReadySeconds).To(Equal(hold), "the fixture must exercise a hold")

			By("its instance crashes until the release fails")
			crashed := simulateTemplatePod(nn, "failed", false)
			crashed.Status = crashLoopPodStatus(metav1.NewTime(time.Now().Add(-time.Minute)), crashSettleRestarts)
			Expect(k8sClient.Status().Update(ctx, crashed)).To(Succeed())
			holdsNothing := func(when string) {
				GinkgoHelper()
				got := envtestDeployment(nn)
				Expect(got.Spec.Template).To(Equal(served.Spec.Template), "%s: the served release's template", when)
				Expect(got.Spec.MinReadySeconds).To(BeZero(), "%s: a Ready instance is available at once", when)
				Expect(got.Spec.Strategy).To(Equal(atRest), when)
			}
			for range 5 {
				_, err := run()
				Expect(err).NotTo(HaveOccurred())
				if envtestDeployment(nn).Spec.Template.Labels[labelRevision] == "rev-1" {
					break
				}
			}
			Expect(failedRolloutOverServed(envtestApp(nn))).To(BeTrue(), "the release failed over the served one")
			holdsNothing("the pass that puts the template back")
			reconcileToFixedPoint(run)
			holdsNothing("every later pass")

			By("a hold left on by an operator that did not lift it is lifted too")
			left := envtestDeployment(nn)
			base := left.DeepCopy()
			left.Spec.MinReadySeconds, left.Spec.Strategy = held.Spec.MinReadySeconds, held.Spec.Strategy
			Expect(k8sClient.Patch(ctx, left, client.MergeFrom(base))).To(Succeed())
			_, err := run()
			Expect(err).NotTo(HaveOccurred())
			holdsNothing("the first pass over a Deployment left held")
			settled := envtestDeployment(nn).ResourceVersion
			reconcileToFixedPoint(run)
			Expect(envtestDeployment(nn).ResourceVersion).To(Equal(settled), "lifted once, the hold is not written again")
		},
		Entry("a web service", "failed-hold-web", webImageHTTPSelectionHoldSeconds, defaultRollingUpdateStrategy(),
			func(*appv1alpha1.AppSpec) {}),
		Entry("a web service with several instances", "failed-hold-many", webImageHTTPSelectionHoldSeconds, defaultRollingUpdateStrategy(),
			func(s *appv1alpha1.AppSpec) { s.Replicas = 3 }),
		Entry("a port change of a private service", "failed-hold-private", portChangeHoldSeconds, defaultRollingUpdateStrategy(),
			func(s *appv1alpha1.AppSpec) {
				s.Type, s.PortMode = appv1alpha1.TypePrivateService, appv1alpha1.PortModeImageV1
			}),
		Entry("a web service with a disk, which keeps its Recreate", "failed-hold-disk", webImageHTTPSelectionHoldSeconds,
			appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType},
			func(s *appv1alpha1.AppSpec) {
				s.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1}
			}),
	)
})
