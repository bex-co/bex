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
	"maps"
	"strconv"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	controllerconfig "sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A static site's build pushing its image and its publish Job ending each wake
// the App at once (plane_wake.go, w37/m1139). Before, the reconciler learned
// either on its next poll, buildObserveRequeue (5 s) and
// publish.ObserveInterval (3 s) later, which was most of the time a static
// site took from the end of its build command to live. The publish's last
// step exiting 0 wakes it too, and is the publish's success: the Job reads
// Complete only once the kubelet has torn the pod down, 2–3 s later on
// production (w37/045). The build runs in a namespace of its own, as on
// production, so no watch on the App's namespace can stand in for these.
//
// The App lives in an apps namespace of its own too, and the manager watches
// only that one and the build's. Its one worker would otherwise also serve the
// Apps the suite's other specs left in "default". On a failing CI run 25 of
// them were still deleting, and each pass of their finalizer waited on a failed
// lookup of the registry host this spec named then: a round of them outlasted
// wake, so the spec passed or failed by which specs the seed had run before it.
var _ = Describe("A static site's build and publish wake its App when they end (w37/m1139)", func() {
	const (
		ns      = "m1139-apps"
		buildNS = "m1139-build"
		// wake bounds an event-driven pass: well under both polls.
		wake = time.Second
	)

	It("creates the publish Job within a second of the push, and is live within two of the publish's Job and one of a redeploy's upload", func() {
		for _, name := range []string{ns, buildNS} {
			namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}
			if err := k8sClient.Create(ctx, namespace); err != nil {
				Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name}, namespace)).To(Succeed())
			}
		}
		for _, namespace := range []string{ns, buildNS} {
			credential := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "static-s3-wake", Namespace: namespace},
				Data:       map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("a"), "AWS_SECRET_ACCESS_KEY": []byte("s")},
			}
			Expect(k8sClient.Create(ctx, credential)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), credential) })
		}

		skipNameValidation := true
		mgr, err := ctrl.NewManager(cfg, ctrl.Options{
			Scheme: k8sClient.Scheme(), Metrics: metricsserver.Options{BindAddress: "0"},
			Controller: controllerconfig.Controller{SkipNameValidation: &skipNameValidation},
			Cache:      cache.Options{DefaultNamespaces: map[string]cache.Config{ns: {}, buildNS: {}}},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect((&AppReconciler{
			Client: mgr.GetClient(), Scheme: mgr.GetScheme(), AppsNamespace: ns,
			Mode: ModeKubernetes, BuildNamespace: buildNS,
			// A port nothing listens on: the pass that creates the publish
			// Job first asks the registry for the image's digest, and a
			// name's failed lookup took up to 0.7 s of wake on one host.
			Registry:   "127.0.0.1:1",
			BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			StaticStore:         publish.Store{Bucket: "bex-static", Endpoint: "https://s3.example.com", Secret: "static-s3-wake"},
			StaticServerService: "bex-static-server", StaticServerPort: 8080,
			ActivatorService: "bex-activator", ActivatorNamespace: "bex-system", ActivatorPort: 8888,
		}).SetupWithManager(mgr)).To(Succeed())
		managerCtx, stop := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- mgr.Start(managerCtx) }()
		DeferCleanup(func() {
			stop()
			Eventually(done, 10*time.Second).Should(Receive(BeNil()))
		})

		nn := types.NamespacedName{Name: "m1139-wake", Namespace: ns}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: ns,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/octocat/Spoon-Knife", Branch: "main",
				BuildCommand: "mkdir -p out && echo hi > out/index.html", PublishPath: "out", Expose: true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		background := metav1.DeletePropagationBackground
		DeferCleanup(func() {
			_ = k8sClient.Delete(context.Background(), app)
			for _, job := range []types.NamespacedName{
				{Namespace: buildNS, Name: build.JobName(nn.Name, "gen-1")},
				{Namespace: buildNS, Name: publish.JobName(nn.Name, "rev-1")},
				{Namespace: buildNS, Name: build.JobName(nn.Name, "gen-2")},
				{Namespace: buildNS, Name: publish.JobName(nn.Name, "rev-2")},
			} {
				_ = k8sClient.Delete(context.Background(), &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: job.Name, Namespace: job.Namespace}},
					&client.DeleteOptions{PropagationPolicy: &background})
			}
		})

		By("dispatching the build in the build namespace")
		buildJob := &batchv1.Job{}
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Namespace: buildNS, Name: build.JobName(nn.Name, "gen-1")}, buildJob)
		}, 20*time.Second, 50*time.Millisecond).Should(Succeed())
		Eventually(func() appv1alpha1.AppPhase { return envtestApp(nn).Status.Phase }, 10*time.Second, 20*time.Millisecond).
			Should(Equal(appv1alpha1.PhaseBuilding))

		By("the build pod running, short of its push: nothing to publish yet")
		pod := envtestJobPod(buildJob, "")
		pod.Status.Phase = corev1.PodRunning
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
			Name: "push", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.Now()}},
		}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())

		By("the push exiting 0")
		pushed := exitStep(pod, "push")
		publishJob := &batchv1.Job{}
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Namespace: buildNS, Name: publish.JobName(nn.Name, "rev-1")}, publishJob)
		}, wake, 10*time.Millisecond).Should(Succeed(), "the publish Job must follow the push at once, not on the build's %s poll", buildObserveRequeue)
		GinkgoWriter.Printf("publish Job %s after the push\n", time.Since(pushed).Round(time.Millisecond))

		By("the publish Job ending")
		Eventually(func() appv1alpha1.AppPhase { return envtestApp(nn).Status.Phase }, 5*time.Second, 10*time.Millisecond).
			Should(Equal(appv1alpha1.PhaseDeploying))
		completeEnvtestJob(publishJob, metav1.Now())
		published := time.Now()
		Eventually(func() string { return envtestApp(nn).Status.ActiveRevision }, wake, 10*time.Millisecond).
			Should(Equal("rev-1"), "the release must be recorded at the publish's end, not on its %s poll", publish.ObserveInterval)
		// The first publish keeps the host on the activator for
		// staticHandoverDelay, which the static-server's reload needs well
		// under a second of; it was 2 s (w37/m1139).
		Eventually(func() appv1alpha1.AppPhase { return envtestApp(nn).Status.Phase }, 2*wake, 10*time.Millisecond).
			Should(Equal(appv1alpha1.PhaseRunning), "a first publish must be live within %s of its end, the handover included", 2*wake)
		GinkgoWriter.Printf("live %s after the publish\n", time.Since(published).Round(time.Millisecond))

		By("a redeploy, built and pushed")
		current := envtestApp(nn)
		current.Spec.RestartedAt = "2026-12-23T07:04:00Z"
		current.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(current.Generation+1, 10)
		Expect(k8sClient.Update(ctx, current)).To(Succeed())
		rebuild := &batchv1.Job{}
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Namespace: buildNS, Name: build.JobName(nn.Name, "gen-2")}, rebuild)
		}, 10*time.Second, 20*time.Millisecond).Should(Succeed())
		exitStep(envtestJobPod(rebuild, ""), "push")
		republish := &batchv1.Job{}
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Namespace: buildNS, Name: publish.JobName(nn.Name, "rev-2")}, republish)
		}, wake, 10*time.Millisecond).Should(Succeed())

		By("the redeploy's upload exiting 0, its Job not Complete")
		publishing := envtestJobPod(republish, republish.UID)
		Eventually(func() appv1alpha1.AppPhase { return envtestApp(nn).Status.Phase }, 5*time.Second, 10*time.Millisecond).
			Should(Equal(appv1alpha1.PhaseDeploying))
		uploaded := exitStep(publishing, "upload")
		Eventually(func(g Gomega) {
			app := envtestApp(nn)
			g.Expect(app.Status.ActiveRevision).To(Equal("rev-2"))
			g.Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		}, wake, 10*time.Millisecond).Should(Succeed(),
			"a redeploy must be live within %s of its upload's exit, not when its Job reads Complete, nor on the %s poll", wake, publish.ObserveInterval)
		GinkgoWriter.Printf("redeploy live %s after its upload\n", time.Since(uploaded).Round(time.Millisecond))
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(republish), republish)).To(Succeed())
		Expect(republish.Status.Conditions).To(BeEmpty(), "the Job must still be short of Complete")
	})
})

// envtestJobPod creates job's pod as the Job controller would, with the Job's labels
// and, when controller is set, the Job as its controller (Ensure counts only
// a stored pod of its own Job).
func envtestJobPod(job *batchv1.Job, controller types.UID) *corev1.Pod {
	GinkgoHelper()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: job.Name + "-pod", Namespace: job.Namespace, Labels: map[string]string{"job-name": job.Name}},
		Spec:       *job.Spec.Template.Spec.DeepCopy(),
	}
	maps.Copy(pod.Labels, job.Spec.Template.Labels)
	if controller != "" {
		pod.OwnerReferences = []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "Job", Name: job.Name, UID: controller, Controller: new(true)}}
	}
	Expect(k8sClient.Create(ctx, pod)).To(Succeed())
	DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), pod) })
	return pod
}

// exitStep records pod's container step as exited 0, as the kubelet reports
// it before it has torn the pod down, and returns when.
func exitStep(pod *corev1.Pod, step string) time.Time {
	GinkgoHelper()
	pod.Status.Phase = corev1.PodRunning
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name: step, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			ExitCode: 0, StartedAt: metav1.Now(), FinishedAt: metav1.Now(),
		}},
	}}
	at := time.Now()
	Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
	return at
}
