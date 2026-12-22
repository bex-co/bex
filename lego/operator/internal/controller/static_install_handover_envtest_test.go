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
	"strconv"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m786: Render installs a static site's dependencies before it publishes,
// with no build command (Anaxagorius/S.I.R.E.#24). A direct publish whose
// clone finds a package.json or a Gemfile in the root directory uploads
// nothing; the operator builds that release natively with no build command,
// whose install step installs them and whose clone writes the clone lines,
// then publishes the built output under the same revision. The next release
// probes again, and one with no manifest publishes straight from its clone.
var _ = Describe("A static site with no build command and a dependency manifest (w6/m786)", func() {
	const ns = "default"
	const handoverExit = 67

	var r *AppReconciler
	BeforeEach(func() {
		r = &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			Mode: ModeKubernetes, Registry: "zot.test:5000", BuildNamespace: ns,
			BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			StaticStore: publish.Store{
				Bucket: "bex-static", Endpoint: "https://s3.example.com", Secret: "static-s3",
			},
			StaticServerService: "bex-static-server", StaticServerPort: 8080,
		}
		credential := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "static-s3", Namespace: ns},
			Data:       map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("a"), "AWS_SECRET_ACCESS_KEY": []byte("s")},
		}
		Expect(k8sClient.Create(ctx, credential)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, credential) })
	})

	passes := func(nn types.NamespacedName) {
		for range 3 {
			_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		}
	}
	rev := func(gen int64) string { return "rev-" + strconv.FormatInt(gen, 10) }
	create := func(name, publishPath string) types.NamespacedName {
		GinkgoHelper()
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/bex", Branch: "main",
				RootDir: "site", PublishPath: publishPath, Expose: true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		nn := types.NamespacedName{Name: name, Namespace: ns}
		DeferCleanup(func() {
			if a := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, a) == nil {
				Expect(k8sClient.Delete(ctx, a)).To(Succeed())
				r.Registry = "" // no registry to sweep images from
				passes(nn)
			}
			background := metav1.DeletePropagationBackground
			for i := 1; i <= 4; i++ {
				gen := strconv.Itoa(i)
				for _, job := range []string{build.JobName(name, "gen-"+gen), publish.JobName(name, "rev-"+gen)} {
					_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: job, Namespace: ns}},
						&client.DeleteOptions{PropagationPolicy: &background})
				}
			}
		})
		return nn
	}
	// deploy is bex deploys create: a new release stamped at the generation
	// it writes.
	deploy := func(nn types.NamespacedName, at string) int64 {
		GinkgoHelper()
		app := envtestApp(nn)
		app.Spec.RestartedAt = at
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(app.Generation+1, 10))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		return envtestApp(nn).Generation
	}
	publishJob := func(nn types.NamespacedName, gen int64) *batchv1.Job {
		GinkgoHelper()
		j := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: publish.JobName(nn.Name, rev(gen)), Namespace: ns}, j)).To(Succeed())
		return j
	}
	stagedBy := func(j *batchv1.Job) string { return j.Spec.Template.Spec.InitContainers[0].Name }
	// endClone plays the Job's pod (envtest runs no kubelet): its clone step
	// exited with exit, from started for three seconds.
	endClone := func(j *batchv1.Job, exit int32, started metav1.Time) {
		GinkgoHelper()
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: j.Name + "-abcde", Namespace: ns, Labels: map[string]string{"job-name": j.Name}},
			Spec: corev1.PodSpec{
				NodeName:       "node-a",
				InitContainers: []corev1.Container{{Name: "clone", Image: "x"}},
				Containers:     []corev1.Container{{Name: "upload", Image: "x"}},
			},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, pod) })
		pod.Status.InitContainerStatuses = []corev1.ContainerStatus{{Name: "clone", State: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{ExitCode: exit, StartedAt: started, FinishedAt: metav1.NewTime(started.Add(3 * time.Second))},
		}}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
	}
	// handOver runs the release's direct publish up to its hand-over.
	handOver := func(nn types.NamespacedName, gen int64, started metav1.Time) {
		GinkgoHelper()
		passes(nn)
		probe := publishJob(nn, gen)
		Expect(stagedBy(probe)).To(Equal("clone"))
		Expect(envValue(probe.Spec.Template.Spec.InitContainers[0].Env, "INSTALL_HANDOVER")).To(Equal("1"))
		Expect(envtestApp(nn).Status.CloneLines).To(Equal(&appv1alpha1.CloneLinesStatus{Generation: gen, Writer: appv1alpha1.CloneLinesNarration}))
		endClone(probe, handoverExit, started)
		failEnvtestJob(probe, batchv1.JobReasonPodFailurePolicy, "")
		passes(nn)
	}
	nativeDockerfile := func(j *batchv1.Job) string {
		for _, c := range append(j.Spec.Template.Spec.InitContainers, j.Spec.Template.Spec.Containers...) {
			if v := envValue(c.Env, "BEX_NATIVE_DOCKERFILE"); v != "" {
				return v
			}
		}
		return ""
	}

	It("builds the release natively to install, publishes its output, and probes the next release again", func() {
		nn := create("m786-handover", "dist")
		started := metav1.NewTime(time.Date(2026, 12, 5, 9, 0, 1, 0, time.UTC))
		handOver(nn, 1, started)

		app := envtestApp(nn)
		Expect(app.Status.InstallHandover).NotTo(BeNil())
		Expect(app.Status.InstallHandover.Generation).To(Equal(int64(1)))
		Expect(app.Status.InstallHandover.CloneStartedAt.Equal(&started)).To(BeTrue(), "the clone's start: %v", app.Status.InstallHandover.CloneStartedAt)
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseBuilding), "the hand-over is the same build to the deploy")
		Expect(app.Status.ActiveRevision).To(BeEmpty(), "the clone uploaded nothing")
		Expect(meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionBuild)).To(BeNil(), "a hand-over is no failure")
		built, err := buildJobFor(nn.Name, "gen-1")
		Expect(err).NotTo(HaveOccurred(), "the handed-over release builds")
		Expect(nativeDockerfile(built)).To(ContainSubstring("/opt/bex/install-deps"),
			"a native static build with no build command, whose install step installs the dependencies")
		cloneLines := app.Status.CloneLines
		Expect(cloneLines).NotTo(BeNil())
		Expect(cloneLines.Generation).To(Equal(int64(1)))
		Expect(cloneLines.Writer).To(Equal(appv1alpha1.CloneLinesBuild))
		Expect(cloneLines.StartedAt.Equal(&started)).To(BeTrue(), "the deploy log keeps `==> Cloning from` at the clone's start: %v", cloneLines.StartedAt)
		Expect(cloneLines.CheckedOutAt).To(BeNil())
		var cloneEnv []corev1.EnvVar
		for _, c := range built.Spec.Template.Spec.InitContainers {
			if c.Name == "clone" {
				cloneEnv = c.Env
			}
		}
		Expect(envValue(cloneEnv, "BEX_CLONE_NARRATED")).To(Equal("1"), "the build's clone leaves that line to the deploy log")

		By("publishing the build's output under the same revision")
		completeBuildJob(nn.Name, "gen-1")
		passes(nn)
		extract := publishJob(nn, 1)
		Expect(stagedBy(extract)).To(Equal("extract"), "the clone's Job gave way to the extract")
		completeEnvtestJob(extract, metav1.Now())
		passes(nn)
		app = envtestApp(nn)
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning), "status: %+v", app.Status)
		Expect(app.Status.ActiveRevision).To(Equal(rev(1)))

		By("handing a redeploy of the same commit over again, as its own build")
		again := deploy(nn, "2026-12-05T09:05:00Z")
		handOver(nn, again, metav1.NewTime(started.Add(5*time.Minute)))
		Expect(envtestApp(nn).Status.InstallHandover.Generation).To(Equal(again))
		_, err = buildJobFor(nn.Name, appv1alpha1.BuildRevision(again))
		Expect(err).NotTo(HaveOccurred(), "the redeploy builds again")
		completeBuildJob(nn.Name, appv1alpha1.BuildRevision(again))
		passes(nn)
		completeEnvtestJob(publishJob(nn, again), metav1.Now())
		passes(nn)
		Expect(envtestApp(nn).Status.ActiveRevision).To(Equal(rev(again)))

		By("publishing a release whose root directory no longer holds a manifest straight from its clone")
		next := deploy(nn, "2026-12-05T09:10:00Z")
		passes(nn)
		clone := publishJob(nn, next)
		Expect(stagedBy(clone)).To(Equal("clone"), "every release probes its own checkout")
		directStarted := metav1.NewTime(time.Date(2026, 12, 5, 9, 10, 4, 0, time.UTC))
		directCheckedOut := metav1.NewTime(directStarted.Add(3 * time.Second))
		endClone(clone, 0, directStarted)
		completeEnvtestJob(clone, metav1.Now())
		passes(nn)
		app = envtestApp(nn)
		Expect(app.Status.ActiveRevision).To(Equal(rev(next)))
		Expect(app.Status.CloneLines).NotTo(BeNil())
		Expect(app.Status.CloneLines.Generation).To(Equal(next))
		Expect(app.Status.CloneLines.Writer).To(Equal(appv1alpha1.CloneLinesNarration))
		Expect(app.Status.CloneLines.AccessLost).To(BeFalse())
		Expect(app.Status.CloneLines.StartedAt.Equal(&directStarted)).To(BeTrue(), "startedAt=%v want %v", app.Status.CloneLines.StartedAt, directStarted)
		Expect(app.Status.CloneLines.CheckedOutAt.Equal(&directCheckedOut)).To(BeTrue(), "checkedOutAt=%v want %v", app.Status.CloneLines.CheckedOutAt, directCheckedOut)
		_, err = buildJobFor(nn.Name, appv1alpha1.BuildRevision(next))
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "a release with no manifest builds nothing: %v", err)
	})

	// A deploy canceled while its clone runs never builds, whatever the
	// clone then finds.
	It("builds nothing for a release canceled during its clone", func() {
		nn := create("m786-handover-canceled", "dist")
		passes(nn)
		probe := publishJob(nn, 1)
		app := envtestApp(nn)
		app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = strconv.FormatInt(app.Generation, 10)
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		passes(nn)
		endClone(probe, handoverExit, metav1.Now())
		failEnvtestJob(probe, batchv1.JobReasonPodFailurePolicy, "")
		passes(nn)
		app = envtestApp(nn)
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseCanceled))
		Expect(app.Status.InstallHandover).To(BeNil())
		_, err := buildJobFor(nn.Name, "gen-1")
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "a canceled release builds nothing: %v", err)
	})

	// Under Render's Override policy a save during a handed-over build of a
	// site that already serves leaves that build unresolved, so the served
	// release holds; the release never goes back to a direct publish that
	// would read its clone's hand-over again every second.
	It("never returns a handed-over release a save overrides to its direct publish", func() {
		nn := create("m786-handover-override", "dist")
		passes(nn)
		first := publishJob(nn, 1)
		endClone(first, 0, metav1.Now())
		completeEnvtestJob(first, metav1.Now())
		passes(nn)
		app := envtestApp(nn)
		Expect(app.Status.ActiveRevision).To(Equal(rev(1)), "status: %+v", app.Status)
		app.Labels = map[string]string{appv1alpha1.LabelOverlappingDeployPolicy: appv1alpha1.OverlappingDeployPolicyOverride}
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		second := deploy(nn, "2026-12-05T09:05:00Z")
		handOver(nn, second, metav1.Now())

		app = envtestApp(nn)
		app.Spec.PublishPath = "out"
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationPendingSourceGeneration, strconv.FormatInt(app.Generation+1, 10))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		for range 3 {
			res, _ := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(res.RequeueAfter).NotTo(Equal(installHandoverRequeue), "the release went back to its direct publish")
		}
		app = envtestApp(nn)
		Expect(app.Status.ReleaseGeneration).To(Equal(second))
		Expect(app.Status.ActiveRevision).To(Equal(rev(1)), "the served release holds")
	})

	// The build Render counts began with the clone: a handed-over build
	// that fails reports its window from the clone's start, so a deploy
	// bex-api first sees failed still dates its build from there.
	It("reports a failed handed-over build's window from the clone's start", func() {
		nn := create("m786-handover-fails", "dist")
		started := metav1.NewTime(time.Date(2026, 12, 5, 9, 0, 1, 0, time.UTC))
		handOver(nn, 1, started)
		job, err := buildJobFor(nn.Name, "gen-1")
		Expect(err).NotTo(HaveOccurred())

		// The build's own window: it started 10 s after the clone did and
		// failed a minute later.
		job.Status.StartTime = &metav1.Time{Time: started.Add(10 * time.Second)}
		failedAt := metav1.NewTime(started.Add(70 * time.Second))
		job.Status.Conditions = []batchv1.JobCondition{
			{Type: batchv1.JobFailureTarget, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonPodFailurePolicy, LastTransitionTime: failedAt},
			{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonPodFailurePolicy, LastTransitionTime: failedAt},
		}
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
		passes(nn)
		app := envtestApp(nn)
		Expect(meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionBuild)).NotTo(BeNil(), "status: %+v", app.Status)
		Expect(app.Status.BuildRun).To(Equal(&appv1alpha1.BuildRunStatus{
			Generation: 1, StartedAt: "2026-12-05T09:00:01Z", FinishedAt: "2026-12-05T09:01:11Z",
		}))
	})
})
