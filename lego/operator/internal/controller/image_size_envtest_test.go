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
	"strconv"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/734: Render refuses a prebuilt image whose compressed size is over
// 10 GB ("The Docker image's compressed size cannot exceed 10 GB",
// render.com/docs/deploying-an-image § Image size). bex refuses it at the
// image metadata read, before any node pulls it, under ImagePullFailed (so
// bex-api records image_pull_failed), and a release that served keeps serving.
var _ = Describe("A prebuilt image over 10 GB compressed (w4/734)", func() {
	const repo = "docker.io/traefik/whoami"
	var (
		nn       types.NamespacedName
		r        *AppReconciler
		registry *movableTagRegistry
		digestA  string
	)
	run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
	pass := func() {
		GinkgoHelper()
		for range 4 {
			_, err := run()
			Expect(err).NotTo(HaveOccurred())
		}
	}
	goLive := func() {
		GinkgoHelper()
		if app := envtestApp(nn); app.Status.ImageNetwork != nil && app.Status.ImageNetwork.HTTPSelection == "" {
			// Stand in for the completed HTTP port probe (w8/m142).
			app.Status.ImageNetwork.HTTPSelection = appv1alpha1.HTTPSelectionDetected
			Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
			pass()
		}
		finishImagePortRollout(nn, run)
		pass()
	}
	// deploy stamps what bex-api's deploy of a saved image does: a release
	// generation and a restart stamp.
	deploy := func(image string) int64 {
		GinkgoHelper()
		app := envtestApp(nn)
		gen := app.Generation + 1
		app.Spec.Image = image
		app.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(gen, 10))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		pass()
		return gen
	}
	newReconciler := func() *AppReconciler {
		return &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes,
			BaseDomain: "onbex.co", ActivatorService: "bex-activator", ActivatorPort: 8888,
			MaintenanceService: "bex-activator", MaintenancePort: 8888,
			HTTPClient: registry.client(),
		}
	}

	BeforeEach(func() {
		registry = newMovableTagRegistry()
		digestA = registry.pushSized("v1", "A", 1_000_000_000)
		nn = types.NamespacedName{Name: fmt.Sprintf("image-size-%d", GinkgoParallelProcess()), Namespace: "default"}
		r = newReconciler()
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Image: repo + ":v1", Type: appv1alpha1.TypeWebService, PortMode: appv1alpha1.PortModeWebImageV1,
				Replicas: 1, Tier: "starter", Expose: true,
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(nn), run) })

		By("serving :v1, a 1 GB image")
		pass()
		goLive()
		Expect(envtestApp(nn).Status.Image).To(Equal(repo + "@" + digestA))
	})

	It("fails the deploy of an image one byte over 10 GB before any pull, while the live release serves", func() {
		registry.pushSized("huge", "B", 6_000_000_000, 4_000_000_001)
		served := envtestDeployment(nn).Spec.Template.DeepCopy()
		gen := deploy(repo + ":huge")

		app := envtestApp(nn)
		rollout := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout)
		Expect(rollout).NotTo(BeNil())
		Expect(rollout.Status).To(Equal(metav1.ConditionFalse))
		Expect(rollout.Reason).To(Equal(appv1alpha1.ReasonImagePullFailed))
		Expect(rollout.ObservedGeneration).To(Equal(gen))
		Expect(rollout.Message).To(Equal(appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageTooLarge,
			appv1alpha1.DeployReasonParam{Name: "image", Value: repo + ":huge"},
			appv1alpha1.DeployReasonParam{Name: "size", Value: "10.01"},
		)))
		Expect(rollout.Message).To(HavePrefix("The image " + repo + ":huge is 10.01 GB compressed, over the 10 GB limit"))
		Expect(app.Status.Phase).NotTo(Equal(appv1alpha1.PhaseDeploying))
		Expect(app.Status.ActiveRevision).To(Equal("rev-1"))
		Expect(app.Status.Image).To(Equal(repo + "@" + digestA))
		// No pod template ever named the oversized image, so no node pulls it.
		Expect(equality.Semantic.DeepEqual(*served, envtestDeployment(nn).Spec.Template)).To(BeTrue())

		By("the verdict is final: later passes do not read the registry again")
		registry.takeManifestReads()
		pass()
		Expect(registry.takeManifestReads()).To(BeEmpty())
		Expect(envtestApp(nn).Status.ActiveRevision).To(Equal("rev-1"))
	})

	It("deploys an image of exactly 10 GB as before", func() {
		digestB := registry.pushSized("big", "C", 6_000_000_000, 4_000_000_000)
		gen := deploy(repo + ":big")
		goLive()
		app := envtestApp(nn)
		Expect(app.Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", gen)))
		Expect(app.Status.Image).To(Equal(repo + "@" + digestB))
		Expect(envtestDeployment(nn).Spec.Template.Spec.Containers[0].Image).To(Equal(repo + "@" + digestB))
	})

	It("fails a new private service whose first image is over the limit, with no Deployment", func() {
		registry.pushSized("huge", "B", 12_345_678_901)
		private := types.NamespacedName{Name: fmt.Sprintf("image-size-private-%d", GinkgoParallelProcess()), Namespace: "default"}
		pr := newReconciler()
		runPrivate := func() (ctrl.Result, error) { return pr.Reconcile(ctx, reconcile.Request{NamespacedName: private}) }
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: private.Name, Namespace: private.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Image: repo + ":huge", Type: appv1alpha1.TypePrivateService, PortMode: appv1alpha1.PortModeImageV1,
				Replicas: 1, Tier: "starter",
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(private), runPrivate) })

		for range 3 {
			_, err := runPrivate()
			Expect(err).NotTo(HaveOccurred())
		}
		app := envtestApp(private)
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseFailed))
		ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
		Expect(ready).NotTo(BeNil())
		Expect(ready.Reason).To(Equal(appv1alpha1.ReasonImagePullFailed))
		Expect(ready.Message).To(ContainSubstring("The image " + repo + ":huge is 12.35 GB compressed"))
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, private, &appsv1.Deployment{}))).To(BeTrue())

		By("the verdict is final here too: later passes do not read the registry again")
		registry.takeManifestReads()
		_, err := runPrivate()
		Expect(err).NotTo(HaveOccurred())
		Expect(registry.takeManifestReads()).To(BeEmpty())
	})
})

// w4/754: Render's 10 GB compressed image size limit covers every image-backed
// service type, not just web and private services with image ports. Background
// workers, cron jobs and pre-w4/m243 configured-port web services read their
// platform manifest once per release through the same gated path and refuse
// an image over 10 GB before any pod or CronJob template names it.
var _ = Describe("A prebuilt worker, cron job or configured-port service over 10 GB compressed (w4/754)", func() {
	const repo = "docker.io/traefik/whoami"
	var (
		registry *movableTagRegistry
		digestA  string
	)
	newReconciler := func() *AppReconciler {
		return &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes,
			BaseDomain: "onbex.co", ActivatorService: "bex-activator", ActivatorPort: 8888,
			MaintenanceService: "bex-activator", MaintenancePort: 8888,
			HTTPClient: registry.client(),
		}
	}
	reconcilePass := func(run func() (ctrl.Result, error)) {
		GinkgoHelper()
		for range 4 {
			_, err := run()
			Expect(err).NotTo(HaveOccurred())
		}
	}
	deployImage := func(nn types.NamespacedName, run func() (ctrl.Result, error), image string) int64 {
		GinkgoHelper()
		app := envtestApp(nn)
		gen := app.Generation + 1
		app.Spec.Image = image
		app.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(gen, 10))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcilePass(run)
		return gen
	}
	envtestCronJob := func(nn types.NamespacedName) *batchv1.CronJob {
		GinkgoHelper()
		cj := &batchv1.CronJob{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: nn.Namespace, Name: appv1alpha1.CronJobName(nn.Name)}, cj)).To(Succeed())
		return cj
	}
	expectRefusedOverServed := func(nn types.NamespacedName, gen int64, image, size string) {
		GinkgoHelper()
		app := envtestApp(nn)
		rollout := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout)
		Expect(rollout).NotTo(BeNil())
		Expect(rollout.Status).To(Equal(metav1.ConditionFalse))
		Expect(rollout.Reason).To(Equal(appv1alpha1.ReasonImagePullFailed))
		Expect(rollout.ObservedGeneration).To(Equal(gen))
		Expect(rollout.Message).To(Equal(appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageTooLarge,
			appv1alpha1.DeployReasonParam{Name: "image", Value: image},
			appv1alpha1.DeployReasonParam{Name: "size", Value: size},
		)))
		Expect(app.Status.Phase).NotTo(Equal(appv1alpha1.PhaseDeploying))
		Expect(app.Status.ActiveRevision).To(Equal("rev-1"))
		Expect(app.Status.Image).To(Equal(repo + "@" + digestA))
	}

	BeforeEach(func() {
		registry = newMovableTagRegistry()
		digestA = registry.pushSized("v1", "A", 1_000_000_000)
	})

	It("refuses an oversized background worker image while rev-1 keeps its template, and deploys exactly 10 GB", func() {
		nn := types.NamespacedName{Name: fmt.Sprintf("image-size-worker-%d", GinkgoParallelProcess()), Namespace: "default"}
		r := newReconciler()
		run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Image: repo + ":v1", Type: appv1alpha1.TypeBackgroundWorker,
				Replicas: 1, Tier: "starter",
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(nn), run) })

		By("serving :v1 with one manifest read for the release")
		reconcilePass(run)
		finishImagePortRollout(nn, run)
		Expect(registry.takeManifestReads()).To(Equal(registry.oneMetadataRead("v1")))
		Expect(envtestApp(nn).Status.Image).To(Equal(repo + "@" + digestA))
		Expect(envtestApp(nn).Status.UndeployedChanges).To(BeFalse())

		By("refusing one byte over 10 GB while rev-1 keeps its pod template")
		registry.pushSized("huge", "B", 6_000_000_000, 4_000_000_001)
		served := envtestDeployment(nn).Spec.Template.DeepCopy()
		gen := deployImage(nn, run, repo+":huge")
		expectRefusedOverServed(nn, gen, repo+":huge", "10.01")
		Expect(equality.Semantic.DeepEqual(*served, envtestDeployment(nn).Spec.Template)).To(BeTrue())

		By("later reconciles hold rev-1 without reading the registry again")
		Expect(registry.takeManifestReads()).To(Equal(registry.oneMetadataRead("huge")))
		reconcilePass(run)
		Expect(registry.takeManifestReads()).To(BeEmpty())

		By("deploying an image of exactly 10 GB with one manifest read")
		digestB := registry.pushSized("big", "C", 6_000_000_000, 4_000_000_000)
		genB := deployImage(nn, run, repo+":big")
		finishImagePortRollout(nn, run)
		Expect(registry.takeManifestReads()).To(Equal(registry.oneMetadataRead("big")))
		app := envtestApp(nn)
		Expect(app.Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", genB)))
		Expect(app.Status.Image).To(Equal(repo + "@" + digestB))
		Expect(app.Status.UndeployedChanges).To(BeFalse())
		Expect(envtestDeployment(nn).Spec.Template.Spec.Containers[0].Image).To(Equal(repo + "@" + digestB))
		reconcilePass(run)
		Expect(registry.takeManifestReads()).To(BeEmpty())
	})

	It("refuses an oversized cron job image before the CronJob template names it, and deploys exactly 10 GB", func() {
		nn := types.NamespacedName{Name: fmt.Sprintf("image-size-cron-%d", GinkgoParallelProcess()), Namespace: "default"}
		r := newReconciler()
		run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Image: repo + ":v1", Type: appv1alpha1.TypeCronJob,
				Schedule: "*/5 * * * *", Command: "echo ok", Tier: "starter",
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(nn), run) })

		By("serving :v1 with one manifest read across repeated reconciles")
		reconcilePass(run)
		Expect(registry.takeManifestReads()).To(Equal(registry.oneMetadataRead("v1")))
		Expect(envtestApp(nn).Status.ActiveRevision).To(Equal("rev-1"))
		Expect(envtestApp(nn).Status.Image).To(Equal(repo + "@" + digestA))
		Expect(envtestApp(nn).Status.UndeployedChanges).To(BeFalse())
		Expect(envtestCronJob(nn).Spec.JobTemplate.Spec.Template.Spec.Containers[0].Image).To(Equal(repo + "@" + digestA))

		By("refusing one byte over 10 GB while rev-1 keeps its CronJob template")
		registry.pushSized("huge", "B", 6_000_000_000, 4_000_000_001)
		served := envtestCronJob(nn).Spec.JobTemplate.Spec.Template.DeepCopy()
		gen := deployImage(nn, run, repo+":huge")
		expectRefusedOverServed(nn, gen, repo+":huge", "10.01")
		ready := meta.FindStatusCondition(envtestApp(nn).Status.Conditions, appv1alpha1.ConditionReady)
		Expect(ready).NotTo(BeNil())
		Expect(ready.Message).To(HavePrefix(imageReadFailed))
		Expect(equality.Semantic.DeepEqual(*served, envtestCronJob(nn).Spec.JobTemplate.Spec.Template)).To(BeTrue())

		By("later reconciles hold rev-1 without reading the registry again")
		Expect(registry.takeManifestReads()).To(Equal(registry.oneMetadataRead("huge")))
		reconcilePass(run)
		Expect(registry.takeManifestReads()).To(BeEmpty())

		By("waiting on a rate-limited registry without disturbing rev-1, then rolling once it answers")
		digestB := registry.pushSized("big", "C", 6_000_000_000, 4_000_000_000)
		registry.setRateLimited(true)
		app := envtestApp(nn)
		genB := app.Generation + 1
		app.Spec.Image = repo + ":big"
		app.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(genB, 10))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		res, err := run()
		Expect(err).NotTo(HaveOccurred())
		Expect(res.RequeueAfter).To(BeNumerically(">", 0))
		waiting := envtestApp(nn)
		Expect(waiting.Status.Phase).To(Equal(appv1alpha1.PhaseDeploying))
		waitingReady := meta.FindStatusCondition(waiting.Status.Conditions, appv1alpha1.ConditionReady)
		Expect(waitingReady).NotTo(BeNil())
		Expect(waitingReady.Reason).To(Equal(reasonImageRegistryRateLimited))
		Expect(equality.Semantic.DeepEqual(*served, envtestCronJob(nn).Spec.JobTemplate.Spec.Template)).To(BeTrue())

		registry.setRateLimited(false)
		r.registryReads().now = func() time.Time { return time.Now().Add(time.Hour) }
		registry.takeManifestReads()
		reconcilePass(run)
		Expect(registry.takeManifestReads()).To(Equal(registry.oneMetadataRead("big")))
		app = envtestApp(nn)
		Expect(app.Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", genB)))
		Expect(app.Status.Image).To(Equal(repo + "@" + digestB))
		Expect(app.Status.UndeployedChanges).To(BeFalse())
		Expect(envtestCronJob(nn).Spec.JobTemplate.Spec.Template.Spec.Containers[0].Image).To(Equal(repo + "@" + digestB))
		reconcilePass(run)
		Expect(registry.takeManifestReads()).To(BeEmpty())
	})

	It("refuses an oversized configured-port web service image while rev-1 serves, and deploys exactly 10 GB", func() {
		nn := types.NamespacedName{Name: fmt.Sprintf("image-size-legacy-web-%d", GinkgoParallelProcess()), Namespace: "default"}
		r := newReconciler()
		run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Image: repo + ":v1", Type: appv1alpha1.TypeWebService, Port: 8080,
				Replicas: 1, Tier: "starter", Expose: true,
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(nn), run) })

		reconcilePass(run)
		finishImagePortRollout(nn, run)
		Expect(registry.takeManifestReads()).To(Equal(registry.oneMetadataRead("v1")))
		Expect(envtestApp(nn).Status.Image).To(Equal(repo + "@" + digestA))

		registry.pushSized("huge", "B", 6_000_000_000, 4_000_000_001)
		served := envtestDeployment(nn).Spec.Template.DeepCopy()
		gen := deployImage(nn, run, repo+":huge")
		expectRefusedOverServed(nn, gen, repo+":huge", "10.01")
		Expect(equality.Semantic.DeepEqual(*served, envtestDeployment(nn).Spec.Template)).To(BeTrue())
		Expect(registry.takeManifestReads()).To(Equal(registry.oneMetadataRead("huge")))
		reconcilePass(run)
		Expect(registry.takeManifestReads()).To(BeEmpty())

		digestB := registry.pushSized("big", "C", 6_000_000_000, 4_000_000_000)
		genB := deployImage(nn, run, repo+":big")
		finishImagePortRollout(nn, run)
		Expect(registry.takeManifestReads()).To(Equal(registry.oneMetadataRead("big")))
		Expect(envtestApp(nn).Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", genB)))
		Expect(envtestDeployment(nn).Spec.Template.Spec.Containers[0].Image).To(Equal(repo + "@" + digestB))
	})

	It("fails a new worker and a new cron job whose first image is over 10 GB, with no workload created", func() {
		registry.pushSized("huge", "B", 12_345_678_901)

		workerNN := types.NamespacedName{Name: fmt.Sprintf("image-size-new-worker-%d", GinkgoParallelProcess()), Namespace: "default"}
		wr := newReconciler()
		runWorker := func() (ctrl.Result, error) { return wr.Reconcile(ctx, reconcile.Request{NamespacedName: workerNN}) }
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: workerNN.Name, Namespace: workerNN.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Image: repo + ":huge", Type: appv1alpha1.TypeBackgroundWorker, Replicas: 1, Tier: "starter",
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(workerNN), runWorker) })

		for range 3 {
			_, err := runWorker()
			Expect(err).NotTo(HaveOccurred())
		}
		worker := envtestApp(workerNN)
		Expect(worker.Status.Phase).To(Equal(appv1alpha1.PhaseFailed))
		ready := meta.FindStatusCondition(worker.Status.Conditions, appv1alpha1.ConditionReady)
		Expect(ready).NotTo(BeNil())
		Expect(ready.Reason).To(Equal(appv1alpha1.ReasonImagePullFailed))
		Expect(ready.Message).To(ContainSubstring("The image " + repo + ":huge is 12.35 GB compressed"))
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, workerNN, &appsv1.Deployment{}))).To(BeTrue())

		cronNN := types.NamespacedName{Name: fmt.Sprintf("image-size-new-cron-%d", GinkgoParallelProcess()), Namespace: "default"}
		cr := newReconciler()
		runCron := func() (ctrl.Result, error) { return cr.Reconcile(ctx, reconcile.Request{NamespacedName: cronNN}) }
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: cronNN.Name, Namespace: cronNN.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Image: repo + ":huge", Type: appv1alpha1.TypeCronJob,
				Schedule: "*/5 * * * *", Command: "echo ok", Tier: "starter",
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(cronNN), runCron) })

		for range 3 {
			_, err := runCron()
			Expect(err).NotTo(HaveOccurred())
		}
		cron := envtestApp(cronNN)
		Expect(cron.Status.Phase).To(Equal(appv1alpha1.PhaseFailed))
		cronReady := meta.FindStatusCondition(cron.Status.Conditions, appv1alpha1.ConditionReady)
		Expect(cronReady).NotTo(BeNil())
		Expect(cronReady.Reason).To(Equal(appv1alpha1.ReasonImagePullFailed))
		Expect(cronReady.Message).To(ContainSubstring("The image " + repo + ":huge is 12.35 GB compressed"))
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, types.NamespacedName{Namespace: cronNN.Namespace, Name: appv1alpha1.CronJobName(cronNN.Name)}, &batchv1.CronJob{}))).To(BeTrue())
	})

	It("leaves an already-serving pre-upgrade worker release untouched without reading its registry", func() {
		nn := types.NamespacedName{Name: fmt.Sprintf("image-size-preupgrade-%d", GinkgoParallelProcess()), Namespace: "default"}
		// Reconcile first without HTTPClient (pre-w4/754 operator) so rev-1 serves the tag with no VerifiedImage.
		oldR := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes}
		runOld := func() (ctrl.Result, error) { return oldR.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Image: repo + ":v1", Type: appv1alpha1.TypeBackgroundWorker, Replicas: 1, Tier: "starter",
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(nn), runOld) })
		reconcilePass(runOld)
		finishImagePortRollout(nn, runOld)
		Expect(envtestApp(nn).Status.VerifiedImage).To(BeNil())
		served := envtestDeployment(nn).Spec.Template.DeepCopy()

		// Upgraded operator with HTTPClient reconciles the same serving release: no registry read, no rollout.
		newR := newReconciler()
		runNew := func() (ctrl.Result, error) { return newR.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		reconcilePass(runNew)
		Expect(registry.takeManifestReads()).To(BeEmpty())
		Expect(equality.Semantic.DeepEqual(*served, envtestDeployment(nn).Spec.Template)).To(BeTrue())
	})

	It("restarts a pre-upgrade configured-port tag image service by digest without marking undeployedChanges (w34-routine/074)", func() {
		nn := types.NamespacedName{Name: fmt.Sprintf("image-restart-tag-%d", GinkgoParallelProcess()), Namespace: "default"}
		// Reconcile rev-1 without HTTPClient (pre-w4/754 operator) so its release record stores the tag with no VerifiedImage.
		oldR := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes}
		runOld := func() (ctrl.Result, error) { return oldR.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Image: repo + ":v1", Type: appv1alpha1.TypeWebService, Port: 8080,
				Replicas: 1, Tier: "starter", Expose: true,
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(nn), runOld) })
		reconcilePass(runOld)
		finishImagePortRollout(nn, runOld)
		Expect(envtestApp(nn).Status.VerifiedImage).To(BeNil())

		// Restart via ReleaseConfig pinning the resolved digest under the upgraded operator.
		newR := newReconciler()
		runNew := func() (ctrl.Result, error) { return newR.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		app := envtestApp(nn)
		gen2 := app.Generation + 1
		app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = fmt.Sprintf("%d", gen2)
		app.Spec.RestartedAt = "2026-12-08T00:00:00Z"
		app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{
			Generation: gen2, SourceGeneration: 1, Image: repo + "@" + digestA, PreserveGroupValues: true,
		}
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcilePass(runNew)
		finishImagePortRollout(nn, runNew)
		_, err := newR.reconcileSavedConfigurationStatus(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		restarted := envtestApp(nn)
		Expect(restarted.Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", gen2)))
		Expect(restarted.Status.UndeployedChanges).To(BeFalse())
		Expect(restarted.Status.UndeployedChangesReason).To(BeEmpty())
		Expect(restarted.Status.VerifiedImage).NotTo(BeNil())
		Expect(restarted.Status.VerifiedImage.Image).To(Equal(repo + "@" + digestA))
		Expect(restarted.Status.VerifiedImage.Source).To(Equal(repo + ":v1"))

		// A subsequent save-only spec.image edit to another tag still flags historical_release.
		restarted.Spec.Image = repo + ":v2"
		Expect(k8sClient.Update(ctx, restarted)).To(Succeed())
		_, err = newR.reconcileSavedConfigurationStatus(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		edited := envtestApp(nn)
		Expect(edited.Status.UndeployedChanges).To(BeTrue())
		Expect(edited.Status.UndeployedChangesReason).To(Equal(appv1alpha1.UndeployedReasonHistoricalRelease))
	})
})
