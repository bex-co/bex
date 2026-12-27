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
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's Update Service saves and deploys nothing (w8/m135): bex-api holds a
// Settings PATCH for the next deploy with the pending marker. The release
// serving keeps running the settings it was adopted with — probe, shutdown
// delay, command — and runs no pre-deploy; the next deploy applies every held
// field together. Before, the operator projected the saved spec straight into
// the template, so a held field rolled the pods with no deploy.
var _ = Describe("Saved settings wait for the next deploy (w8/m135)", func() {
	// Each spec runs its own App: a deleted one lingers in envtest, which runs
	// no garbage collector.
	var name string
	var nn types.NamespacedName
	use := func(n string) { name, nn = n, types.NamespacedName{Name: n, Namespace: "default"} }
	var r *AppReconciler
	BeforeEach(func() {
		r = &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes}
	})
	pass := func(n int) {
		GinkgoHelper()
		for range n {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
	}
	getApp := func() *appv1alpha1.App { GinkgoHelper(); return envtestApp(nn) }
	template := func() *corev1.PodTemplateSpec {
		GinkgoHelper()
		return envtestDeployment(nn).Spec.Template.DeepCopy()
	}
	appContainer := func(t *corev1.PodTemplateSpec) corev1.Container {
		GinkgoHelper()
		c := findContainer(t.Spec.Containers, appContainerName)
		Expect(c).NotTo(BeNil())
		return *c
	}
	update := func(mutate func(*appv1alpha1.App)) {
		GinkgoHelper()
		app := getApp()
		mutate(app)
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
	}
	// saveOnly is a Render Update Service PATCH as bex-api writes it: the
	// fields and the pending marker for the generation the write produces.
	saveOnly := func(mutate func(*appv1alpha1.AppSpec)) {
		GinkgoHelper()
		update(func(app *appv1alpha1.App) {
			mutate(&app.Spec)
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationPendingSourceGeneration, fmt.Sprint(app.Generation+1))
		})
	}
	// heldSave is saveOnly as bex-api writes it since w22/m787: behind a
	// release stamped and not yet adopted, the first held save also records
	// the spec that release was requested with (core.HoldForNextDeploy).
	heldSave := func(mutate func(*appv1alpha1.AppSpec)) {
		GinkgoHelper()
		update(func(app *appv1alpha1.App) {
			stamp, _ := appv1alpha1.GenerationAnnotation(app, appv1alpha1.AnnotationReleaseGeneration)
			rec, err := appv1alpha1.RequestedReleaseOf(app)
			Expect(err).NotTo(HaveOccurred())
			if stamp > app.Status.ReleaseGeneration && (rec == nil || rec.Generation != stamp) {
				Expect(appv1alpha1.SetRequestedRelease(app, stamp, app.Spec)).To(Succeed())
			}
			mutate(&app.Spec)
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationPendingSourceGeneration, fmt.Sprint(app.Generation+1))
		})
	}
	// deploy is a deploy verb: it stamps the generation it opens. selecting,
	// when set, selects a recorded release as a Restart or rollback does.
	deploy := func(selecting func(app *appv1alpha1.App, gen int64)) int64 {
		GinkgoHelper()
		update(func(app *appv1alpha1.App) {
			app.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, fmt.Sprint(app.Generation+1))
			if selecting != nil {
				selecting(app, app.Generation+1)
			}
		})
		return getApp().Generation
	}
	undeployed := func() bool {
		GinkgoHelper()
		_, err := r.reconcileSavedConfigurationStatus(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		return getApp().Status.UndeployedChanges
	}
	preDeployJob := func(gen int64) (*batchv1.Job, error) {
		job := &batchv1.Job{}
		err := k8sClient.Get(ctx, client.ObjectKey{Namespace: "default", Name: predeploy.JobName(name, fmt.Sprintf("gen-%d", gen))}, job)
		return job, err
	}

	AfterEach(func() {
		if app := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, app) == nil {
			deleteOwner(ctx, app, func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) })
		}
		background := metav1.DeletePropagationBackground
		for gen := range 8 {
			for _, job := range []string{predeploy.JobName(name, fmt.Sprintf("gen-%d", gen)), build.JobName(name, fmt.Sprintf("gen-%d", gen))} {
				_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: job, Namespace: "default"}},
					&client.DeleteOptions{PropagationPolicy: &background})
			}
		}
	})

	It("holds every saved field until a deploy, which applies them together", func() {
		use("save-only-settings")
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Image: "busybox:1.36", Port: 3000, Replicas: 1, HealthCheckPath: "/hz"},
		})).To(Succeed())
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"), "precondition: generation 1 serves")
		Expect(undeployed()).To(BeFalse())
		served := template()

		By("save-only PATCHes of the probe, the shutdown delay and the command")
		// The shutdown delay is outside the record's selected fields: only the
		// served release's settings fingerprint can tell it is not deployed.
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.MaxShutdownDelaySeconds = new(int32(40)) })
		pass(2)
		Expect(undeployed()).To(BeTrue(), "a saved shutdown delay is reported as not yet deployed")
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.HealthCheckPath = "/hz2" })
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.StartCommand = "node index.js" })
		pass(3)
		app := getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)), "a save opens no release")
		Expect(app.Status.ActiveRevision).To(Equal("rev-1"))
		Expect(equality.Semantic.DeepEqual(*served, *template())).To(BeTrue(),
			"the serving pods must keep the settings they were deployed with")

		By("a save-only PATCH of the pre-deploy command runs nothing")
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.PreDeployCommand = "echo x" })
		pass(3)
		app = getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)))
		_, err := preDeployJob(app.Generation)
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "a save runs no pre-deploy command")
		Expect(equality.Semantic.DeepEqual(*served, *template())).To(BeTrue())
		Expect(undeployed()).To(BeTrue(), "the saved settings are reported as not yet deployed")

		By("a deploy that is canceled leaves the served release and the saved settings pending")
		canceled := deploy(nil)
		pass(2)
		_, err = preDeployJob(canceled)
		Expect(err).NotTo(HaveOccurred(), "the deploy runs the saved pre-deploy command")
		update(func(app *appv1alpha1.App) {
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationCanceledReleaseGeneration, fmt.Sprint(canceled))
		})
		pass(3)
		Expect(equality.Semantic.DeepEqual(*served, *template())).To(BeTrue(), "the cancel keeps the served release")
		Expect(undeployed()).To(BeTrue(), "a canceled deploy leaves the saved settings pending")

		By("the next deploy applies every saved field together")
		next := deploy(nil)
		pass(2)
		job, err := preDeployJob(next)
		Expect(err).NotTo(HaveOccurred())
		completeEnvtestJob(job, metav1.Now())
		pass(3)
		applied := template()
		c := appContainer(applied)
		Expect(probedHealthCheckPath(c)).To(HaveValue(Equal("/hz2")))
		Expect(fmt.Sprint(c.Command, c.Args)).To(ContainSubstring("node index.js"))
		Expect(*applied.Spec.TerminationGracePeriodSeconds).To(Equal(*served.Spec.TerminationGracePeriodSeconds+10),
			"the 40-second shutdown delay replaces the 30-second default")
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", next)))
		Expect(undeployed()).To(BeFalse(), "the deploy cleared the pending settings")

		By("a later save of the same values is no change")
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.HealthCheckPath = "/hz2" })
		pass(2)
		Expect(undeployed()).To(BeFalse())
	})

	// w6/163: a dashboard Settings save deploys at once, and an Update Service
	// save seconds later holds its change for the next deploy. Written after
	// the operator adopted that deploy, the save leaves the deploy running the
	// shutdown delay it was opened for, and waits for the next deploy. Written
	// before the adoption, it needs the record of that deploy's spec (below,
	// w22/m787).
	It("runs a deploy adopted before a later save with its own settings, and holds the save (w6/163)", func() {
		use("save-behind-adopted-deploy")
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Image: "busybox:1.36", Port: 3000, Replicas: 1},
		})).To(Succeed())
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"), "precondition: generation 1 serves")
		served := *template().Spec.TerminationGracePeriodSeconds
		delay := func() int64 { GinkgoHelper(); return *template().Spec.TerminationGracePeriodSeconds - served + 30 }

		By("an Update Service save, then a Settings save that deploys 300 seconds")
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.MaxShutdownDelaySeconds = new(int32(1)) })
		update(func(app *appv1alpha1.App) {
			app.Spec.MaxShutdownDelaySeconds = new(int32(300))
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, fmt.Sprint(app.Generation+1))
		})
		settings := getApp().Generation
		pass(1)
		Expect(getApp().Status.ReleaseGeneration).To(Equal(settings), "the operator adopted the Settings deploy")

		By("an Update Service save of 120 seconds once the deploy is adopted")
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.MaxShutdownDelaySeconds = new(int32(120)) })
		pass(3)
		Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseDeploying), "precondition: the Settings deploy rolls out")
		Expect(undeployed()).To(BeTrue(), "the 120-second save is not deployed")
		Expect(getApp().Status.UndeployedChangesApplying).To(BeFalse(), "the deploy rolling out does not carry the save (w34-routine/658)")
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", settings)), "the Settings deploy reached live")
		Expect(delay()).To(Equal(int64(300)), "the deploy runs the delay it was opened for")
		Expect(undeployed()).To(BeTrue(), "the 120-second save waits for the next deploy")

		By("the next deploy applies the saved delay")
		next := deploy(nil)
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", next)))
		Expect(delay()).To(Equal(int64(120)))
		Expect(undeployed()).To(BeFalse())
	})

	// w22/m787: Render's Update Service answers at once behind a deploy the
	// operator has not adopted yet, and that deploy still runs the settings
	// it was requested with. bex-api no longer waits for the adoption: the
	// save records the deploy's spec, and the operator adopts the deploy on
	// it. Without the record, the operator releases no deploy stamped below a
	// pending save, so the deploy was held with the save (w6/163).
	It("runs a deploy stamped before a save on the spec it was requested with, and holds the save (w22/m787)", func() {
		use("save-before-adoption")
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Image: "busybox:1.36", Port: 3000, Replicas: 1},
		})).To(Succeed())
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"), "precondition: generation 1 serves")
		served := *template().Spec.TerminationGracePeriodSeconds
		delay := func() int64 { GinkgoHelper(); return *template().Spec.TerminationGracePeriodSeconds - served + 30 }
		command := func() string { GinkgoHelper(); c := appContainer(template()); return fmt.Sprint(c.Command, c.Args) }

		By("a Settings save deploys 300 seconds; an Update Service save lands before the operator adopts it")
		update(func(app *appv1alpha1.App) {
			app.Spec.MaxShutdownDelaySeconds = new(int32(300))
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, fmt.Sprint(app.Generation+1))
		})
		settings := getApp().Generation
		heldSave(func(spec *appv1alpha1.AppSpec) {
			spec.MaxShutdownDelaySeconds = new(int32(120))
			spec.StartCommand = "node next.js"
		})
		Expect(getApp().Status.ReleaseGeneration).To(Equal(int64(1)), "precondition: the operator has not adopted the deploy")
		Expect(undeployed()).To(BeTrue(), "the save is not deployed")
		Expect(getApp().Status.UndeployedChangesApplying).To(BeFalse(), "the deploy ahead does not carry the save")

		By("the operator adopts the deploy on its own settings, and it reaches live")
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		app := getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(settings), "the deploy is adopted, not held with the save")
		Expect(app.Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", settings)))
		Expect(delay()).To(Equal(int64(300)), "the deploy runs the delay it was requested with")
		Expect(command()).NotTo(ContainSubstring("node next.js"), "the deploy does not run the start command saved after it")
		Expect(app.Spec.StartCommand).To(Equal("node next.js"), "the save stays saved")
		Expect(undeployed()).To(BeTrue(), "the save waits for the next deploy")

		By("the next deploy applies the save")
		next := deploy(nil)
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", next)))
		Expect(delay()).To(Equal(int64(120)))
		Expect(command()).To(ContainSubstring("node next.js"))
		Expect(undeployed()).To(BeFalse())
	})

	// An App a save held before w22/m787 has no record of the deploy's spec:
	// the operator keeps today's hold, and the next deploy runs the save.
	It("holds a deploy stamped before a save with no record of its spec until the next deploy", func() {
		use("save-before-adoption-unrecorded")
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Image: "busybox:1.36", Port: 3000, Replicas: 1},
		})).To(Succeed())
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"), "precondition: generation 1 serves")
		served := template()

		update(func(app *appv1alpha1.App) {
			app.Spec.MaxShutdownDelaySeconds = new(int32(300))
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, fmt.Sprint(app.Generation+1))
		})
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.MaxShutdownDelaySeconds = new(int32(120)) })
		pass(3)
		app := getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)), "with no record the deploy is held with the save")
		Expect(app.Status.PendingReleaseGeneration).To(BeZero(), "and owed nothing")
		Expect(equality.Semantic.DeepEqual(*served, *template())).To(BeTrue())

		next := deploy(nil)
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", next)))
		Expect(*template().Spec.TerminationGracePeriodSeconds).To(Equal(*served.Spec.TerminationGracePeriodSeconds+90),
			"the next deploy runs the 120-second save")
	})

	// w22/m787, Run K's order: a build is in progress, a deploy is queued
	// behind it in the latest-pending slot, and an Update Service save of the
	// branch and the shutdown delay lands before the queued deploy is adopted,
	// after the operator saw the deploy or before it did. The build in
	// progress finishes on its own settings, the pass that serves it comes
	// back for the queued deploy at once, which builds its own branch and runs
	// its own delay, and the save waits for the deploy after it.
	DescribeTable("runs a deploy queued behind a build on its own settings after a save, then the next deploy runs the save (w22/m787)",
		func(app string, operatorSawTheDeploy bool) {
			use(app)
			const commitX = "1111111111111111111111111111111111111111"
			Expect(k8sClient.Create(ctx, &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
					Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
				Spec: appv1alpha1.AppSpec{Repo: "https://github.com/bex-co/hello", Branch: "main", BuildCommit: commitX,
					Builder: "dockerfile", Port: 3000, Replicas: 1},
			})).To(Succeed())
			pass(3)
			completeBuildJob(name, "gen-1")
			pass(1)
			markEnvtestDeploymentReady(nn)
			pass(2)
			Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"), "precondition: generation 1 serves")
			served := *template().Spec.TerminationGracePeriodSeconds
			delay := func() int64 { GinkgoHelper(); return *template().Spec.TerminationGracePeriodSeconds - served + 30 }
			ref := func(gen int64) string {
				GinkgoHelper()
				j, err := buildJobFor(name, fmt.Sprintf("gen-%d", gen))
				Expect(err).NotTo(HaveOccurred(), "generation %d's build was dispatched", gen)
				for _, c := range append(j.Spec.Template.Spec.InitContainers, j.Spec.Template.Spec.Containers...) {
					if v := envValue(c.Env, "REF"); v != "" {
						return v
					}
				}
				return ""
			}
			// serveBuild finishes gen's build and rollout, and answers the
			// result of the pass that records it serving.
			serveBuild := func(gen int64) reconcile.Result {
				GinkgoHelper()
				completeBuildJob(name, fmt.Sprintf("gen-%d", gen))
				pass(1)
				markEnvtestDeploymentReady(nn)
				res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				Expect(err).NotTo(HaveOccurred())
				Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", gen)), "generation %d serves", gen)
				return res
			}

			By("generation 2 builds; a deploy of 300 seconds is queued behind it")
			building := deploy(func(app *appv1alpha1.App, _ int64) { app.Spec.BuildCommit = "" })
			pass(1)
			Expect(getApp().Status.ReleaseGeneration).To(Equal(building), "precondition: generation 2 is building")
			queued := deploy(func(app *appv1alpha1.App, _ int64) { app.Spec.MaxShutdownDelaySeconds = new(int32(300)) })
			if operatorSawTheDeploy {
				pass(1)
				Expect(getApp().Status.PendingReleaseGeneration).To(Equal(queued), "precondition: the deploy waits in the latest-pending slot")
			}

			By("an Update Service save of the branch and 120 seconds lands while the deploy waits")
			heldSave(func(spec *appv1alpha1.AppSpec) {
				spec.Branch = "next"
				spec.MaxShutdownDelaySeconds = new(int32(120))
			})
			pass(2)
			Expect(getApp().Status.ReleaseGeneration).To(Equal(building), "the build in progress keeps running")
			Expect(getApp().Status.PendingReleaseGeneration).To(Equal(queued), "the queued deploy is owed behind it")
			Expect(undeployed()).To(BeTrue(), "the save is not deployed")
			Expect(getApp().Status.UndeployedChangesApplying).To(BeFalse(), "neither the build in progress nor the queued deploy carries the save")

			By("the build in progress serves, then the queued deploy builds its own branch and runs its own delay")
			Expect(serveBuild(building).RequeueAfter).To(Equal(pendingReleaseRequeue), "the pass that serves comes back for the queued deploy")
			pass(1)
			Expect(getApp().Status.ReleaseGeneration).To(Equal(queued), "the queued deploy is adopted once the build ahead serves")
			Expect(ref(queued)).To(Equal("main"), "the queued deploy builds the branch it was requested with")
			serveBuild(queued)
			pass(1)
			Expect(delay()).To(Equal(int64(300)), "the queued deploy runs the delay it was requested with")
			Expect(getApp().Spec.Branch).To(Equal("next"), "the save stays saved")
			Expect(undeployed()).To(BeTrue(), "the save waits for the next deploy")
			pass(2)
			_, err := buildJobFor(name, fmt.Sprintf("gen-%d", getApp().Generation))
			Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the save builds nothing until a deploy")

			By("the next deploy builds the saved branch and runs the saved delay")
			next := deploy(nil)
			pass(1)
			Expect(ref(next)).To(Equal("next"))
			serveBuild(next)
			pass(1)
			Expect(delay()).To(Equal(int64(120)))
			Expect(undeployed()).To(BeFalse())
		},
		Entry("after the operator saw the queued deploy", "save-behind-queued-deploy", true),
		Entry("before the operator saw the queued deploy", "save-before-queued-deploy-seen", false),
	)

	// w34-routine/660: a save that a service's first build misses read as if
	// nothing waited for a deploy until that build was live. It is compared with
	// what the release being built was adopted with, and one made before the
	// operator took the release up goes out with it.
	Context("before a first release has served (w34-routine/660)", func() {
		nothing := savedConfigurationStatus{}
		waits := savedConfigurationStatus{different: true, reason: appv1alpha1.UndeployedReasonSaved}
		applying := savedConfigurationStatus{different: true, applying: true, reason: appv1alpha1.UndeployedReasonSaved}
		// reads checks the recorded status ahead of the operator's pass over the
		// App, and after it: they are two controllers.
		reads := func(want savedConfigurationStatus, when string) {
			GinkgoHelper()
			for _, order := range []string{"before the pass", "after it"} {
				undeployed()
				Expect(savedConfigurationStatusOf(&getApp().Status)).To(Equal(want), "%s, %s", when, order)
				// The pass that sees a failed build returns its error.
				_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			}
			undeployed()
			Expect(savedConfigurationStatusOf(&getApp().Status)).To(Equal(want), "%s, a pass later", when)
		}
		command := func(c string) { GinkgoHelper(); heldSave(func(spec *appv1alpha1.AppSpec) { spec.StartCommand = c }) }
		// builds creates a service, saves a command before the operator sees it
		// and returns once the first build runs.
		builds := func(app string) {
			GinkgoHelper()
			use(app)
			Expect(k8sClient.Create(ctx, &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
					Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
				Spec: appv1alpha1.AppSpec{Repo: "https://github.com/bex-co/hello", Branch: "main", Builder: "dockerfile", StartCommand: "node created.js", Port: 3000, Replicas: 1},
			})).To(Succeed())
			command("node first.js")
			reads(nothing, "a save before the build starts")
			pass(1)
			_, err := buildJobFor(name, "gen-1")
			Expect(err).NotTo(HaveOccurred(), "precondition: the first release builds")
			Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseBuilding))
			reads(nothing, "that save once the build runs")
		}
		setAndClear := func(when string) {
			GinkgoHelper()
			command("node next.js")
			reads(waits, "a save "+when)
			command("node first.js")
			reads(nothing, "the release's own command put back "+when)
		}

		It("reads a save during the first build as waiting, through its rollout and once it serves", func() {
			builds("first-build-save")
			setAndClear("while it builds")
			heldSave(func(spec *appv1alpha1.AppSpec) { spec.Tier = "pro" })
			reads(waits, "a plan saved while it builds")
			heldSave(func(spec *appv1alpha1.AppSpec) { spec.Tier = "" })
			reads(nothing, "the plan put back")

			By("the build ends and the release rolls out")
			completeBuildJob(name, "gen-1")
			pass(2)
			Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseDeploying))
			setAndClear("while it rolls out")
			command("node next.js")
			reads(waits, "a save while it rolls out")

			By("it serves the command it was adopted with")
			markEnvtestDeploymentReady(nn)
			pass(2)
			Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"))
			c := appContainer(template())
			Expect(fmt.Sprint(c.Command, c.Args)).To(ContainSubstring("node first.js"))
			reads(waits, "the save once the first release serves")
		})

		// The operator takes the first release up before its build has a slot, and
		// the build runs what it took up.
		It("reads a save as waiting while the first build waits for a linked service", func() {
			use("first-build-held-dependency")
			dependency := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}, Spec: appv1alpha1.AppSpec{Image: "busybox:1.36", Port: 3000, Replicas: 1}}
			Expect(k8sClient.Create(ctx, dependency)).To(Succeed())
			DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, dependency))).To(Succeed()) })
			use("first-build-held")
			Expect(k8sClient.Create(ctx, &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
					Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1", appv1alpha1.AnnotationWaitForServices: dependency.Name}},
				Spec: appv1alpha1.AppSpec{Repo: "https://github.com/bex-co/hello", Branch: "main", Builder: "dockerfile", Port: 3000, Replicas: 1},
			})).To(Succeed())
			pass(3)
			Expect(getApp().Status.BuildHold).NotTo(BeNil(), "precondition: the build is held")
			heldSave(func(spec *appv1alpha1.AppSpec) { spec.Branch = "next" })
			reads(waits, "a branch saved while the build is held")

			update(func(app *appv1alpha1.App) { delete(app.Annotations, appv1alpha1.AnnotationWaitForServices) })
			pass(2)
			job, err := buildJobFor(name, "gen-1")
			Expect(err).NotTo(HaveOccurred(), "the build starts once the hold is over")
			var refs []string
			for _, c := range append(job.Spec.Template.Spec.InitContainers, job.Spec.Template.Spec.Containers...) {
				if v := envValue(c.Env, "REF"); v != "" {
					refs = append(refs, v)
				}
			}
			Expect(refs).To(HaveEach("main"), "it builds the branch it was requested with")
			Expect(refs).NotTo(BeEmpty())
			reads(waits, "the branch once the build runs")
		})

		It("reads a save as applying only while a deploy behind the first build carries it", func() {
			builds("first-build-queued-deploy")
			command("node next.js")
			reads(waits, "a save while it builds")
			deploy(nil)
			reads(applying, "the save once a deploy is requested behind the build")
			command("node later.js")
			reads(waits, "a save after that deploy")
		})

		It("reads a save as waiting after the first build failed, until a deploy takes it up", func() {
			builds("first-build-failed")
			command("node next.js")
			reads(waits, "a save while it builds")
			failBuildJob(name, "gen-1")
			_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseFailed))
			reads(waits, "that save once the build failed")
			command("node first.js")
			reads(nothing, "the failed release's command put back")
			setAndClear("after the build failed")
			command("node fixed.js")
			reads(waits, "a save after the build failed")

			next := deploy(nil)
			pass(2)
			Expect(getApp().Status.ReleaseGeneration).To(Equal(next))
			reads(nothing, "the save once the next deploy builds it")
		})

		It("reads a save as waiting after the first deploy was canceled", func() {
			builds("first-build-canceled")
			command("node next.js")
			update(func(app *appv1alpha1.App) {
				metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationCanceledReleaseGeneration, "1")
			})
			reads(waits, "a save during a build that was canceled")
			Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseCanceled))
			setAndClear("after the cancel")
		})
	})

	// runsPlan reads the plan the serving template runs from its app
	// container's CPU and memory, its serving pool and WEB_CONCURRENCY.
	runsPlan := func() (tier, pool, concurrency string) {
		GinkgoHelper()
		t := template()
		tier, ok := templateTier(*t)
		Expect(ok).To(BeTrue(), "the template runs a catalog plan")
		if a := t.Spec.Affinity; a != nil && a.NodeAffinity != nil && a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution != nil {
			pool = a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions[0].Values[0]
		}
		for _, env := range appContainer(t).Env {
			if env.Name == webConcurrencyEnvName {
				concurrency = env.Value
			}
		}
		return tier, pool, concurrency
	}

	// Render's Update Service saves a plan without deploying it, and "your
	// service's compute plan does not change until the first successful deploy
	// after you update it" (render.com/docs/compute-plans). bex-api holds a
	// REST or MCP plan change like any other saved field (w6/m609): the
	// serving pods keep their plan's CPU, memory, node pool and worker count
	// until a deploy, and status.servedTier, which billing reads, keeps naming
	// it.
	It("holds a saved plan until a deploy applies it, through a cancel (w6/m609)", func() {
		use("save-only-plan")
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Image: "busybox:1.36", Port: 3000, Replicas: 1, Tier: "starter", PreDeployCommand: "echo migrate"},
		})).To(Succeed())
		pass(2)
		job, err := preDeployJob(1)
		Expect(err).NotTo(HaveOccurred())
		completeEnvtestJob(job, metav1.Now())
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"), "precondition: generation 1 serves")
		tier, pool, concurrency := runsPlan()
		Expect([]string{tier, pool, concurrency}).To(Equal([]string{"starter", "", "1"}))
		Expect(getApp().Status.ServedTier).To(Equal("starter"))
		served := template()

		By("an Update Service save of Pro Plus rolls nothing and runs no pre-deploy")
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.Tier = "pro-plus" })
		pass(3)
		app := getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(int64(1)), "a save opens no release")
		_, err = preDeployJob(app.Generation)
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "a save runs no pre-deploy command")
		tier, pool, concurrency = runsPlan()
		Expect(tier).To(Equal("starter"), "the pods keep Starter's CPU and memory")
		Expect(pool).To(BeEmpty(), "and stay off Pro Plus's xl pool")
		Expect(concurrency).To(Equal("1"), "and keep Starter's WEB_CONCURRENCY")
		Expect(equality.Semantic.DeepEqual(*served, *template())).To(BeTrue())
		Expect(app.Status.ServedTier).To(Equal("starter"), "billing keeps reading Starter")
		Expect(undeployed()).To(BeTrue(), "the saved plan is reported as not yet deployed")

		By("a deploy that is canceled keeps Starter and the saved plan pending")
		canceled := deploy(nil)
		pass(2)
		_, err = preDeployJob(canceled)
		Expect(err).NotTo(HaveOccurred(), "the deploy runs its pre-deploy command first")
		update(func(app *appv1alpha1.App) {
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationCanceledReleaseGeneration, fmt.Sprint(canceled))
		})
		pass(3)
		Expect(equality.Semantic.DeepEqual(*served, *template())).To(BeTrue(), "the cancel keeps the served release")
		Expect(getApp().Status.ServedTier).To(Equal("starter"))
		Expect(undeployed()).To(BeTrue())

		By("the next deploy applies Pro Plus in one release")
		next := deploy(nil)
		pass(2)
		job, err = preDeployJob(next)
		Expect(err).NotTo(HaveOccurred())
		completeEnvtestJob(job, metav1.Now())
		pass(3)
		tier, pool, concurrency = runsPlan()
		Expect(tier).To(Equal("pro-plus"))
		Expect(pool).To(Equal("xl"))
		Expect(concurrency).To(Equal("4"))
		Expect(getApp().Status.ServedTier).To(Equal("pro-plus"), "billing moves to Pro Plus with the rollout")
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", next)))
		Expect(undeployed()).To(BeFalse())

		By("a Restart applies a plan saved since, as the special form of manual deploy Render's is")
		// render.com/docs/deploys: "a service restart is actually a special
		// form of manual deploy", and the plan changes with "the first
		// successful deploy after you update it". The Restart runs the live
		// release's commit and recorded settings with the saved plan, as it
		// did before w6/m609 (ADR004 § Settings saves wait for a deploy).
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.Tier = "starter" })
		pass(3)
		tier, _, _ = runsPlan()
		Expect(tier).To(Equal("pro-plus"), "the save alone rolls nothing")
		Expect(undeployed()).To(BeTrue())
		restart := deploy(func(app *appv1alpha1.App, gen int64) {
			app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: gen, SourceGeneration: next,
				Image: app.Status.Image, PreserveGroupValues: true}
		})
		pass(2)
		if job, err := preDeployJob(restart); err == nil {
			completeEnvtestJob(job, metav1.Now())
		}
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", restart)))
		tier, _, _ = runsPlan()
		Expect(tier).To(Equal("starter"))
		Expect(getApp().Status.ServedTier).To(Equal("starter"))
		Expect(undeployed()).To(BeFalse())
	})

	// A plan saved on a suspended service waits through Resume, which deploys
	// nothing on Render either: the resumed pods keep the plan they were
	// suspended on (ADR004 § Resume, then deploy). A rollback is a deploy, so
	// it applies the saved plan with its target's image, as a Restart does
	// (w6/m609 t002, ADR004 § Settings saves wait for a deploy).
	It("keeps a saved plan through Suspend and Resume, and a rollback applies it (w6/m609)", func() {
		use("save-only-plan-resume")
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Image: "busybox:1.36", Port: 3000, Replicas: 1, Tier: "starter"},
		})).To(Succeed())
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"), "precondition: generation 1 serves")
		first := strings.TrimPrefix(getApp().Status.Image, "/") // no registry in this suite

		By("a deploy of a newer image serves on Starter")
		second := deploy(func(app *appv1alpha1.App, _ int64) { app.Spec.Image = "busybox:1.37" })
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", second)))
		Expect(appContainer(template()).Image).To(HaveSuffix("busybox:1.37"))

		By("Standard saved while suspended stays saved through Resume")
		update(func(app *appv1alpha1.App) { app.Spec.Suspended = true })
		pass(3)
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.Tier = "standard" })
		pass(3)
		update(func(app *appv1alpha1.App) { app.Spec.Suspended = false })
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		app := getApp()
		Expect(app.Status.ReleaseGeneration).To(Equal(second), "a resume opens no release")
		Expect(app.Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", second)))
		tier, _, _ := runsPlan()
		Expect(tier).To(Equal("starter"), "the resumed pods keep Starter's CPU and memory")
		Expect(app.Status.ServedTier).To(Equal("starter"), "billing keeps reading Starter")
		Expect(undeployed()).To(BeTrue(), "the saved plan is still not deployed")

		By("a rollback to generation 1 runs its image on the saved Standard plan")
		rollback := deploy(func(app *appv1alpha1.App, gen int64) {
			app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: gen, SourceGeneration: 1,
				Image: first, PreserveGroupValues: true}
		})
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", rollback)))
		Expect(appContainer(template()).Image).To(HaveSuffix("busybox:1.36"), "the rollback runs its target's image")
		tier, _, _ = runsPlan()
		Expect(tier).To(Equal("standard"))
		Expect(getApp().Status.ServedTier).To(Equal("standard"), "billing moves to Standard with the rollback")
	})

	It("keeps a hibernating Free service asleep on Free while a saved Starter plan waits (w6/m609)", func() {
		use("save-only-plan-free")
		// The activator is the wake path a Free service sleeps behind.
		r.ActivatorService, r.ActivatorPort = "bex-activator", 8888
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Image: "busybox:1.36", Port: 3000, Replicas: 1, Tier: "free"},
		})).To(Succeed())
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal("rev-1"), "precondition: generation 1 serves")
		replicas := func() int32 { GinkgoHelper(); return *envtestDeployment(nn).Spec.Replicas }

		By("idle past Free's window, it hibernates")
		update(func(app *appv1alpha1.App) {
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, annotLastActive, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339))
		})
		pass(3)
		Expect(replicas()).To(BeZero())
		Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseHibernated))

		By("a saved Starter plan leaves it asleep on Free")
		saveOnly(func(spec *appv1alpha1.AppSpec) { spec.Tier = "starter" })
		pass(3)
		Expect(replicas()).To(BeZero(), "a saved paid plan does not stop Free's spin-down")
		Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseHibernated))
		tier, _, _ := runsPlan()
		Expect(tier).To(Equal("free"))
		Expect(getApp().Status.ServedTier).To(Equal("free"))
		Expect(undeployed()).To(BeTrue())

		By("the deploy applies Starter, which never spins down")
		next := deploy(nil)
		pass(3)
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(getApp().Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", next)))
		Expect(replicas()).To(Equal(int32(1)))
		tier, _, _ = runsPlan()
		Expect(tier).To(Equal("starter"))
		Expect(getApp().Status.ServedTier).To(Equal("starter"))
		Expect(undeployed()).To(BeFalse())
	})
})
