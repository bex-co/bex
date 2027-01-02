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

// w8/m117: a cancel ends one deploy. Canceling the newer of two open deploys —
// the release waiting in the latest-pending slot — must leave the older one,
// already in flight, to build and roll out (ADR060 §D1a). bex-api names that
// release when it stamps the cancel; settling the cancel at once instead
// rewound the App below both releases: the older deploy's build was abandoned
// and its row stranded until the gate timeout.
var _ = Describe("Canceling the pending release behind one in flight (w8/m117)", func() {
	ctx := context.Background()
	// Each spec has an App of its own: envtest collects no garbage, and a
	// release record one spec leaves would be the next one's.
	var (
		specs int
		name  string
		nn    types.NamespacedName
		r     *AppReconciler
	)
	BeforeEach(func() {
		specs++
		name = fmt.Sprintf("cancel-pending-%d", specs)
		nn = types.NamespacedName{Name: name, Namespace: "default"}
		r = &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			Mode: ModeKubernetes, Registry: "zot.test:5000", BuildNamespace: "default",
		}
	})
	pass := func(n int) {
		GinkgoHelper()
		for range n {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
	}
	getApp := func() *appv1alpha1.App { GinkgoHelper(); return envtestApp(nn) }
	update := func(mutate func(*appv1alpha1.App)) {
		GinkgoHelper()
		a := getApp()
		if a.Annotations == nil {
			a.Annotations = map[string]string{}
		}
		mutate(a)
		Expect(k8sClient.Update(ctx, a)).To(Succeed())
	}
	jobExists := func(rev string) bool { _, err := buildJobFor(name, rev); return err == nil }
	// trigger is a deploy as bex-api opens one: a fresh restartedAt is a new
	// release identity, stamped with the generation the update moves to.
	trigger := func(minute int) {
		GinkgoHelper()
		update(func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = fmt.Sprintf("2026-10-18T08:%02d:00Z", minute)
			a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(a.Generation+1, 10)
		})
	}
	// cancelLatest is bex-api's cancel stamp for the newest release, naming the
	// release it leaves running (0: none).
	cancelLatest := func(survivor int64) {
		GinkgoHelper()
		update(func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = strconv.FormatInt(a.Generation, 10)
			delete(a.Annotations, appv1alpha1.AnnotationSurvivingReleaseGeneration)
			if survivor > 0 {
				a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration] = strconv.FormatInt(survivor, 10)
			}
		})
	}
	createApp := func() {
		GinkgoHelper()
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Repo: "https://github.com/bex-co/hello", Branch: "main", Builder: "dockerfile",
				Port: 3000, Replicas: 1,
			},
		})).To(Succeed())
		pass(3)
	}
	// duplicateCanceled is the live repro: a new service's first deploy is
	// building when a second one is triggered and then canceled.
	duplicateCanceled := func(survivor int64) {
		GinkgoHelper()
		createApp()
		Expect(jobExists("gen-1")).To(BeTrue())
		trigger(54)
		pass(1)
		Expect(getApp().Status.PendingReleaseGeneration).To(Equal(int64(2)), "precondition: generation 2 is the pending slot")
		cancelLatest(survivor)
		pass(2)
	}

	AfterEach(func() {
		if a := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, a) == nil {
			Expect(k8sClient.Delete(ctx, a)).To(Succeed())
			saved := r.Registry
			r.Registry = ""
			for range 3 {
				_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			}
			r.Registry = saved
		}
		// envtest runs no garbage collector: an owned Deployment left Ready by
		// one spec would read as the next spec's served release.
		_ = k8sClient.Delete(ctx, &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}},
			client.PropagationPolicy(metav1.DeletePropagationBackground))
		for _, rev := range []string{"gen-1", "gen-2", "gen-3", "gen-4"} {
			_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: build.JobName(name, rev), Namespace: "default"}},
				client.PropagationPolicy(metav1.DeletePropagationBackground))
		}
	})

	It("a new service's first deploy builds and serves after its duplicate is canceled", func() {
		duplicateCanceled(1)

		app := getApp()
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseBuilding), "the first deploy is still building, not canceled")
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)), "the release in flight is not rewound")
		Expect(jobExists("gen-1")).To(BeTrue(), "the in-flight build keeps running")

		By("its build completes and rolls out; the canceled release never builds")
		completeBuildJob(name, "gen-1")
		pass(2)
		Expect(getApp().Status.PendingReleaseGeneration).To(BeZero(), "the canceled pending slot is dropped")
		Expect(envtestDeployment(nn).Spec.Template.Spec.Containers[0].Image).To(ContainSubstring(":gen-1"))
		markEnvtestDeploymentReady(nn)
		pass(3)

		app = getApp()
		Expect(app.Status.ActiveRevision).To(Equal("rev-1"), "the first deploy serves")
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)))
		Expect(jobExists("gen-2")).To(BeFalse(), "the canceled release never builds")
	})

	It("a release in flight over a served one keeps its own pod template", func() {
		createApp()
		completeBuildJob(name, "gen-1")
		pass(2)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"), "precondition: generation 1 served")

		By("generation 2 builds, generation 3 waits behind it and is canceled")
		trigger(1)
		pass(1)
		Expect(getApp().Status.ReleaseGeneration).To(Equal(int64(2)))
		trigger(2)
		pass(1)
		cancelLatest(2)
		pass(2)
		Expect(getApp().Status.ReleaseGeneration).To(Equal(int64(2)), "generation 2 stays in flight")

		By("generation 2 rolls out with its own image, not the served release's template")
		completeBuildJob(name, "gen-2")
		pass(2)
		Expect(envtestDeployment(nn).Spec.Template.Spec.Containers[0].Image).To(ContainSubstring(":gen-2"))
		markEnvtestDeploymentReady(nn)
		pass(3)
		Expect(getApp().Status.ActiveRevision).To(Equal("rev-2"))
		Expect(jobExists("gen-3")).To(BeFalse(), "the canceled release never builds")
	})

	// cancelAhead is bex-api's stamp for a cancel of the release in flight while
	// a newer one waits behind it.
	cancelAhead := func(generation int64) {
		GinkgoHelper()
		update(func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = strconv.FormatInt(generation, 10)
		})
	}

	It("a first release canceled while it rolls out is stopped before the waiting one builds (w8-routine/635)", func() {
		createApp()
		completeBuildJob(name, "gen-1")
		pass(2)
		Expect(envtestDeployment(nn).Spec.Template.Labels[labelRevision]).To(Equal("rev-1"), "precondition: the first release rolls out")
		trigger(1)
		pass(1)
		cancelAhead(1)
		pass(1)
		Expect(*envtestDeployment(nn).Spec.Replicas).To(BeZero(), "the canceled release is stopped")
		Expect(jobExists("gen-2")).To(BeFalse(), "the waiting one starts once it has been")

		dep := envtestDeployment(nn)
		dep.Status.ObservedGeneration = dep.Generation
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
		pass(2)
		Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseBuilding))
		Expect(jobExists("gen-2")).To(BeTrue())
		Expect(*envtestDeployment(nn).Spec.Replicas).To(BeZero(), "and stays stopped through the build")
	})

	It("a release canceled while it rolls out over a served one gives way to it while the waiting one builds (w8-routine/635)", func() {
		createApp()
		completeBuildJob(name, "gen-1")
		pass(2)
		serveEnvtestRelease(nn, func() { pass(1) })
		served := envtestDeployment(nn).Spec.Template
		trigger(1)
		pass(1)
		completeBuildJob(name, "gen-2")
		pass(2)
		Expect(envtestDeployment(nn).Spec.Template.Labels[labelRevision]).To(Equal("rev-2"), "precondition: generation 2 rolls out")
		trigger(2)
		pass(1)
		cancelAhead(2)
		servesOn := func(when string) {
			GinkgoHelper()
			dep := envtestDeployment(nn)
			Expect(dep.Spec.Template).To(Equal(served), "%s: the served release's own template", when)
			Expect(*dep.Spec.Replicas).To(Equal(int32(1)), when)
			Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"), when)
		}
		pass(2)
		Expect(jobExists("gen-3")).To(BeTrue())
		Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseBuilding))
		servesOn("while generation 3 builds")

		By("the waiting release's build fails")
		markEnvtestDeploymentReady(nn)
		failBuildJob(name, "gen-3")
		_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		pass(2)
		Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		servesOn("after the build failed")
	})

	It("a build canceled after the release waiting behind it gives way to the newest one (w8-routine/640)", func() {
		duplicateCanceled(1)
		trigger(55)
		pass(2)
		app := getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)), "nobody canceled generation 1 yet: it goes on ahead of generation 3")
		Expect(app.Status.PendingReleaseGeneration).To(Equal(int64(3)))
		Expect(jobExists("gen-3")).To(BeFalse())

		By("bex-api cancels generation 1 too, and stops its build")
		update(func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration] = appv1alpha1.NoSurvivingRelease
		})
		Expect(k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: build.JobName(name, "gen-1"), Namespace: "default"}},
			client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
		pass(2)
		Expect(getApp().Status.ReleaseGeneration).To(Equal(int64(3)))
		Expect(jobExists("gen-3")).To(BeTrue(), "the newest release builds")
		Expect(jobExists("gen-1")).To(BeFalse(), "the canceled one never builds again")
	})

	It("an in-flight build that fails stays failed, not canceled", func() {
		duplicateCanceled(1)

		failBuildJob(name, "gen-1")
		_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		pass(2)
		app := getApp()
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseFailed), "the older deploy's own failure is the App's state")
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)))
		Expect(jobExists("gen-2")).To(BeFalse(), "nothing is promoted: the pending release was canceled")
	})

	It("a cancel that leaves nothing running settles below both releases and stops both builds", func() {
		duplicateCanceled(0)

		app := getApp()
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseCanceled))
		Expect(app.Status.ReleaseGeneration).To(BeZero(), "no release has served")
		Expect(jobExists("gen-1")).To(BeFalse(), "the abandoned build would hold a build slot to the end")
		Expect(jobExists("gen-2")).To(BeFalse())
	})

	It("ending the release a cancel left running settles the cancel and stops its build", func() {
		duplicateCanceled(1)
		Expect(getApp().Status.ReleaseGeneration).To(Equal(int64(1)), "precondition: generation 1 is carried")

		By("bex-api cancels the first deploy too, and its own stop of the build fails")
		update(func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration] = appv1alpha1.NoSurvivingRelease
		})
		pass(2)

		app := getApp()
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseCanceled))
		Expect(app.Status.ReleaseGeneration).To(BeZero())
		Expect(jobExists("gen-1")).To(BeFalse(), "the operator stops the build itself")
		pass(2)
		Expect(jobExists("gen-1")).To(BeFalse(), "and never recreates it")
	})

	It("a suspend ends the carried release, and resuming does not bring it back", func() {
		duplicateCanceled(1)

		update(func(a *appv1alpha1.App) { a.Spec.Suspended = true })
		pass(2)
		Expect(getApp().Status.ReleaseGeneration).To(BeZero(), "the suspend settled the cancel")
		update(func(a *appv1alpha1.App) { a.Spec.Suspended = false })
		pass(2)

		app := getApp()
		Expect(app.Status.ReleaseGeneration).To(BeZero())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseCanceled))
		Expect(app.Status.ActiveRevision).To(BeEmpty(), "neither release served")
	})
	// A saved-image service's deploy that is rolling out holds the newer request
	// in the latest-pending slot, as a source build does (Render's Wait overlap
	// policy, w4/635): the cancel naming the first deploy leaves it rolling.
	createImageApp := func() {
		GinkgoHelper()
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Image: "python:3.12-alpine", Port: 8000, Replicas: 1},
		})).To(Succeed())
		pass(3)
	}
	templateRevision := func() string {
		GinkgoHelper()
		return envtestDeployment(nn).Spec.Template.Labels[labelRevision]
	}

	It("a new image service's first deploy rolls out and serves after its duplicate is canceled", func() {
		createImageApp()
		Expect(getApp().Status.ReleaseGeneration).To(Equal(int64(1)))
		trigger(30)
		pass(1)
		app := getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)), "precondition: the duplicate waits behind the first release")
		Expect(app.Status.PendingReleaseGeneration).To(Equal(int64(2)))
		cancelLatest(1)
		pass(2)

		app = getApp()
		Expect(app.Status.Phase).NotTo(Equal(appv1alpha1.PhaseCanceled), "the first deploy is not canceled with its duplicate")
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)), "the first deploy's release is still in flight")
		Expect(templateRevision()).To(Equal("rev-1"))
		Expect(envtestDeployment(nn).Spec.Template.Spec.Containers[0].Image).To(Equal("python:3.12-alpine"))
		markEnvtestDeploymentReady(nn)
		pass(3)

		app = getApp()
		Expect(app.Status.ActiveRevision).To(Equal("rev-1"), "the first deploy serves under its own generation")
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)))
	})

	// w4/635: the live probe triggered a busybox service a second time while
	// its first deploy read update_in_progress. The first was replaced and its
	// row canceled; under Render's Wait it serves first, then the second runs.
	It("an image deploy rolling out serves before the newer trigger rolls out", func() {
		createImageApp()
		Expect(templateRevision()).To(Equal("rev-1"), "precondition: the first deploy is rolling out")
		trigger(30)
		pass(2)
		app := getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)), "the rollout in progress is not abandoned")
		Expect(app.Status.PendingReleaseGeneration).To(Equal(int64(2)))
		Expect(templateRevision()).To(Equal("rev-1"), "the Deployment keeps rolling the first release")
		Expect(envtestDeployment(nn).Spec.Template.Annotations).NotTo(HaveKey("app.bex.co/restarted-at"),
			"with its own settings, not the newer trigger's")

		markEnvtestDeploymentReady(nn)
		served := make([]string, 0, 4)
		for range 4 {
			pass(1)
			served = append(served, getApp().Status.ActiveRevision)
		}
		Expect(served).To(ContainElement("rev-1"), "the first deploy served before the second was adopted")
		app = getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(2)), "the latest-pending deploy runs once the first serves")
		Expect(app.Status.PendingReleaseGeneration).To(BeZero())
		Expect(templateRevision()).To(Equal("rev-2"))
	})

	// w4/661: a git push, a Blueprint sync or a build-source fan-out clears a
	// Rollback's selection, and a configuration save rolls a release over it;
	// either replaced the Rollback in progress. Under Render's Wait the
	// Rollback goes live first, on its own image and settings, then the newer
	// deploy runs. Canceling the newer deploy meanwhile, which bex-api stamps
	// naming the Rollback as the release it leaves running, ends that deploy
	// alone (w4/666).
	DescribeTable("a Rollback rolling out serves before the newer deploy rolls out",
		func(newer func(a *appv1alpha1.App), cancelNewer bool) {
			appImage := func() string {
				GinkgoHelper()
				return findContainer(envtestDeployment(nn).Spec.Template.Spec.Containers, appContainerName).Image
			}
			createImageApp()
			serveEnvtestRelease(nn, func() { pass(1) })
			update(func(a *appv1alpha1.App) {
				a.Spec.Image = "python:3.13-alpine"
				a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(a.Generation+1, 10)
			})
			pass(2)
			serveEnvtestRelease(nn, func() { pass(1) })
			Expect(getApp().Status.ActiveRevision).To(Equal("rev-2"), "precondition: the image change serves")

			By("rolling back to generation 1, as bex-api does")
			update(func(a *appv1alpha1.App) {
				release := a.Generation + 1
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: release, SourceGeneration: 1, Image: "python:3.12-alpine"}
				a.Spec.RestartedAt = "2026-11-14T10:00:00Z"
				a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(release, 10)
			})
			pass(2)
			rollback := getApp().Status.ReleaseGeneration
			Expect(getApp().Status.SelectedReleaseGeneration).To(Equal(rollback), "precondition: the rollback is adopted")
			Expect(templateRevision()).To(Equal(fmt.Sprintf("rev-%d", rollback)))
			Expect(appImage()).To(Equal("python:3.12-alpine"))

			By("requesting a newer deploy while the rollback rolls out")
			update(newer)
			pass(2)
			app := getApp()
			Expect(app.Status.ReleaseGeneration).To(Equal(rollback), "the rollback in progress is not abandoned")
			Expect(app.Status.PendingReleaseGeneration).To(Equal(rollback + 1))
			Expect(templateRevision()).To(Equal(fmt.Sprintf("rev-%d", rollback)), "the Deployment keeps rolling the rollback")
			Expect(appImage()).To(Equal("python:3.12-alpine"), "on its own image")
			Expect(findContainer(envtestDeployment(nn).Spec.Template.Spec.Containers, appContainerName).Env).
				NotTo(ContainElement(corev1.EnvVar{Name: "NEWER", Value: "1"}), "and its own settings")

			if cancelNewer {
				cancelLatest(rollback)
				pass(2)
				Expect(getApp().Status.ReleaseGeneration).To(Equal(rollback), "the cancel leaves the rollback in flight")
				Expect(templateRevision()).To(Equal(fmt.Sprintf("rev-%d", rollback)))
				Expect(appImage()).To(Equal("python:3.12-alpine"))
			}
			markEnvtestDeploymentReady(nn)
			served := make([]string, 0, 4)
			for range 4 {
				pass(1)
				served = append(served, getApp().Status.ActiveRevision)
			}
			Expect(served).To(ContainElement(fmt.Sprintf("rev-%d", rollback)), "the rollback served before the newer deploy was adopted")
			app = getApp()
			if cancelNewer {
				Expect(app.Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", rollback)), "the rollback goes live")
				Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
				Expect(templateRevision()).To(Equal(fmt.Sprintf("rev-%d", rollback)), "the canceled deploy never rolls")
				Expect(appImage()).To(Equal("python:3.12-alpine"))
				return
			}
			Expect(app.Status.ReleaseGeneration).To(Equal(rollback+1), "the newer deploy runs once the rollback serves")
			Expect(app.Status.PendingReleaseGeneration).To(BeZero())
			Expect(templateRevision()).To(Equal(fmt.Sprintf("rev-%d", rollback+1)))
			Expect(appImage()).To(Equal("python:3.13-alpine"), "the newer deploy runs the saved image")
		},
		Entry("a deploy that clears the selection (git push, Blueprint sync, build-source fan-out)", func(a *appv1alpha1.App) {
			a.Spec.ReleaseConfig = nil
			a.Spec.RestartedAt = "2026-11-14T10:00:10Z"
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: "NEWER", Value: "1"}}
			a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(a.Generation+1, 10)
		}, false),
		Entry("a configuration save, which leaves the selection in the spec", func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: "NEWER", Value: "1"}}
			a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(a.Generation+1, 10)
		}, false),
		Entry("a deploy that clears the selection, then is canceled (w4/666)", func(a *appv1alpha1.App) {
			a.Spec.ReleaseConfig = nil
			a.Spec.RestartedAt = "2026-11-14T10:00:10Z"
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: "NEWER", Value: "1"}}
			a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(a.Generation+1, 10)
		}, true),
	)

	It("two image triggers before the first deploy starts still leave one deploy", func() {
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Image: "python:3.12-alpine", Port: 8000, Replicas: 1},
		})).To(Succeed())
		trigger(32)
		pass(3)
		app := getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(2)), "the never-adopted first release is replaced")
		Expect(app.Status.PendingReleaseGeneration).To(BeZero())
		Expect(templateRevision()).To(Equal("rev-2"))
	})

	It("an image service's cancel that names no survivor still settles below both releases", func() {
		createImageApp()
		trigger(31)
		pass(1)
		cancelLatest(0)
		Eventually(func() appv1alpha1.AppPhase {
			pass(1)
			return getApp().Status.Phase
		}).Should(Equal(appv1alpha1.PhaseCanceled))
		Expect(getApp().Status.ReleaseGeneration).To(BeZero())
	})
})

// w8/m117 t006 (hosted re-check 2026-10-29, pin b63b8a1091d7): a saved image
// with no PORT runs in image-ports mode. Once every pod of the survivor's
// release is Ready, the rollout records it active (w4/405) a pass before the
// network is promoted. The cancel then settled on that release while its
// serving network still named the previous one (or none), and the survivor
// ended update_failed: "served release has no matching image network metadata".
var _ = Describe("Canceling the pending deploy of an image-ports service (w8/m117)", func() {
	DescribeTable("the older deploy serves on its own network", func(established bool) {
		nn := types.NamespacedName{Name: "cancel-pending-image-ports", Namespace: "default"}
		if established {
			nn.Name += "-served"
		}
		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes,
			HTTPClient: imageConfigRegistry(GinkgoT(), `"80/tcp":{}`),
		}
		var phases []appv1alpha1.AppPhase
		run := func() (ctrl.Result, error) {
			res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			if a := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, a) == nil {
				phases = append(phases, a.Status.Phase)
			}
			return res, err
		}
		update := func(mutate func(*appv1alpha1.App)) {
			GinkgoHelper()
			a := envtestApp(nn)
			mutate(a)
			Expect(k8sClient.Update(ctx, a)).To(Succeed())
		}
		trigger := func(at string) {
			GinkgoHelper()
			update(func(a *appv1alpha1.App) {
				a.Spec.RestartedAt = at
				a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(a.Generation+1, 10)
			})
		}
		// detected stands in for the completed initial HTTP probe.
		detected := func() {
			GinkgoHelper()
			a := envtestApp(nn)
			if a.Status.ImageNetwork != nil && a.Status.ImageNetwork.HTTPSelection == "" {
				a.Status.ImageNetwork.HTTPSelection = appv1alpha1.HTTPSelectionDetected
				Expect(k8sClient.Status().Update(ctx, a)).To(Succeed())
			}
		}
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Image: "docker.io/ealen/echo-server:0.9.2", Type: appv1alpha1.TypeWebService,
				PortMode: appv1alpha1.PortModeWebImageV1, Replicas: 1,
			},
		})).To(Succeed())
		DeferCleanup(func() {
			deleteOwner(ctx, envtestApp(nn), run)
			_ = k8sClient.Delete(ctx, &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace}},
				client.PropagationPolicy(metav1.DeletePropagationBackground))
			_ = k8sClient.DeleteAllOf(ctx, &corev1.Pod{}, client.InNamespace(nn.Namespace), client.MatchingLabels{labelApp: nn.Name}, client.GracePeriodSeconds(0))
			_ = k8sClient.DeleteAllOf(ctx, &appsv1.ReplicaSet{}, client.InNamespace(nn.Namespace), client.MatchingLabels{labelApp: nn.Name})
		})
		reconcileToFixedPoint(run)
		detected()
		reconcileToFixedPoint(run)
		if established {
			finishImagePortRollout(nn, run)
			Expect(envtestApp(nn).Status.ServingNetwork.Revision).To(Equal("rev-1"))
			trigger("2026-10-29T09:00:00Z")
			reconcileToFixedPoint(run)
		}
		survivor := envtestApp(nn).Status.ReleaseGeneration
		phases = nil

		By("requesting B, then canceling it naming A as the survivor")
		trigger("2026-10-29T09:01:00Z")
		reconcileToFixedPoint(run)
		Expect(envtestApp(nn).Status.ReleaseGeneration).To(Equal(survivor), "precondition: B waits behind A (w4/635)")
		update(func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = strconv.FormatInt(a.Generation, 10)
			a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration] = strconv.FormatInt(survivor, 10)
		})
		reconcileToFixedPoint(run)
		detected()
		reconcileToFixedPoint(run)
		rev := fmt.Sprintf("rev-%d", survivor)
		Expect(envtestDeployment(nn).Spec.Template.Labels[labelRevision]).To(Equal(rev), "A keeps rolling under its own generation")

		By("every pod of A's release becomes Ready before the Deployment status converges")
		simulateTemplatePod(nn, fmt.Sprintf("survivor-%d", survivor), true)
		reconcileToFixedPoint(run)
		Expect(envtestApp(nn).Status.ActiveRevision).To(Equal(rev), "A is recorded active once its pods serve (w4/405)")

		By("the rollout converges")
		finishImagePortRollout(nn, run)
		app := envtestApp(nn)
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.ReleaseGeneration).To(Equal(survivor))
		Expect(app.Status.ActiveRevision).To(Equal(rev))
		Expect(app.Status.ServingNetwork).NotTo(BeNil())
		Expect(app.Status.ServingNetwork.Revision).To(Equal(rev), "A's network is the one served")
		Expect(phases).NotTo(ContainElement(appv1alpha1.PhaseFailed), "A never fails")
		assertImagePortService(nn, 80)
	}, Entry("a new service", false),
		Entry("an established service", true))
})
