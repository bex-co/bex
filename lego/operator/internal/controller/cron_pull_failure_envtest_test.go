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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w35/m932: a cron run whose Pod cannot pull its image (404, 401/403, invalid
// reference) or cannot create its container (CreateContainerConfigError) fails
// within predeploy.ImagePullGrace with CronRunReasonImagePullFailed and
// foreground-deletes its Job so the next scheduled slot runs on time, instead
// of hanging until the 12-hour activeDeadlineSeconds. A transient registry
// error (429/5xx) keeps retrying until cronRunTransientPullTimeout.
var _ = Describe("Cron run image pull failure bounds (w35/m932)", func() {
	const testImage = "docker.io/acme/cron-worker:missing"

	type fixture struct {
		r    *AppReconciler
		nn   types.NamespacedName
		cron batchv1.CronJob
		now  *time.Time
	}

	setUp := func(prefix string) fixture {
		GinkgoHelper()
		name := fmt.Sprintf("%s-%d", prefix, GinkgoParallelProcess())
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		now := time.Now().UTC().Truncate(time.Second)
		r := &AppReconciler{
			Client:   k8sClient,
			Scheme:   k8sClient.Scheme(),
			Mode:     ModeKubernetes,
			Registry: "zot.test:5000",
			cronNow:  func() time.Time { return now },
		}
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace},
			Spec: appv1alpha1.AppSpec{
				Type:     appv1alpha1.TypeCronJob,
				Image:    testImage,
				Schedule: "* * * * *",
			},
		})).To(Succeed())
		DeferCleanup(func() {
			var app appv1alpha1.App
			if err := k8sClient.Get(ctx, nn, &app); err == nil {
				deleteOwner(ctx, &app, func() (ctrl.Result, error) {
					return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				})
			}
		})
		for range 3 {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
		var cron batchv1.CronJob
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(name), Namespace: nn.Namespace}, &cron)).To(Succeed())
		return fixture{r: r, nn: nn, cron: cron, now: &now}
	}

	pass := func(f fixture) ctrl.Result {
		GinkgoHelper()
		res, err := f.r.Reconcile(ctx, reconcile.Request{NamespacedName: f.nn})
		Expect(err).NotTo(HaveOccurred())
		return res
	}

	// createScheduledRun creates a CronJob-owned active Job and its waiting Pod.
	// The Pod's CreationTimestamp is assigned by the envtest apiserver, so the
	// fixture's clock starts relative to it.
	createScheduledRun := func(f fixture, suffix, waitReason, waitMessage string) (*batchv1.Job, *corev1.Pod) {
		GinkgoHelper()
		job := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name: f.nn.Name + "-" + suffix, Namespace: f.nn.Namespace,
				Labels:          map[string]string{labelApp: f.nn.Name},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(&f.cron, batchv1.SchemeGroupVersion.WithKind("CronJob"))},
			},
			Spec: f.cron.Spec.JobTemplate.Spec,
		}
		Expect(k8sClient.Create(ctx, job)).To(Succeed())
		started := metav1.NewTime(job.CreationTimestamp.Time)
		job.Status.StartTime = &started
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())

		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: job.Name + "-pod", Namespace: f.nn.Namespace,
				Labels: map[string]string{batchv1.ControllerUidLabel: string(job.UID)},
			},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever,
				Containers:    []corev1.Container{{Name: appContainerName, Image: testImage}},
			},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		pod.Status = corev1.PodStatus{
			Phase: corev1.PodPending,
			ContainerStatuses: []corev1.ContainerStatus{{
				Name:  appContainerName,
				Image: testImage,
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
					Reason:  waitReason,
					Message: waitMessage,
				}},
			}},
		}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		return job, pod
	}

	finishDelete := func(job *batchv1.Job, pod *corev1.Pod) {
		GinkgoHelper()
		var live batchv1.Job
		if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(job), &live); err == nil {
			live.Finalizers = nil
			Expect(k8sClient.Update(ctx, &live)).To(Succeed())
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), &batchv1.Job{}))
			}).Should(BeTrue())
		}
		_ = client.IgnoreNotFound(k8sClient.Delete(ctx, pod))
	}

	runsByName := func(f fixture) map[string]appv1alpha1.CronRun {
		GinkgoHelper()
		app := envtestApp(f.nn)
		out := make(map[string]appv1alpha1.CronRun, len(app.Status.Runs))
		for _, run := range app.Status.Runs {
			out[run.Name] = run
		}
		return out
	}

	It("fails a missing-tag scheduled run after the pull grace and lets the next slot succeed", func() {
		f := setUp("cron-pull-404")
		job, pod := createScheduledRun(f, "29320001", "ImagePullBackOff",
			`Back-off pulling image "`+testImage+`": ErrImagePull: rpc error: code = NotFound desc = manifest unknown`)

		By("staying Running before the pull grace elapses and scheduling a timely requeue")
		*f.now = pod.CreationTimestamp.Add(predeploy.ImagePullGrace - 15*time.Second)
		res := pass(f)
		Expect(res.RequeueAfter).To(BeNumerically("<=", 16*time.Second))
		Expect(runsByName(f)[job.Name].Status).To(Equal(appv1alpha1.CronRunRunning))
		var live batchv1.Job
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), &live)).To(Succeed())
		Expect(live.DeletionTimestamp.IsZero()).To(BeTrue())

		By("failing with ImagePullFailed once the pull grace passes and foreground-deleting the Job")
		*f.now = pod.CreationTimestamp.Add(predeploy.ImagePullGrace + time.Second)
		res = pass(f)
		Expect(res.RequeueAfter).To(Equal(time.Second))

		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), &live)).To(Succeed())
		Expect(live.DeletionTimestamp.IsZero()).To(BeFalse(), "the stuck Job must be deleted to free the slot")

		failedRun := runsByName(f)[job.Name]
		Expect(failedRun.Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(failedRun.FailureReason).To(Equal(appv1alpha1.CronRunReasonImagePullFailed))
		Expect(failedRun.Image).To(Equal(testImage))
		code, _, ok := appv1alpha1.ParseDeployReason(failedRun.FailureMessage)
		Expect(ok).To(BeTrue(), "message = %q", failedRun.FailureMessage)
		Expect(code).To(Equal(appv1alpha1.DeployReasonImageNotFound))

		By("preserving the failed run after foreground deletion completes and letting the next slot run on time")
		finishDelete(job, pod)
		pass(f)
		var cron batchv1.CronJob
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&f.cron), &cron)).To(Succeed())
		Expect(cron.Spec.Suspend).To(HaveValue(BeFalse()))
		Expect(runsByName(f)[job.Name]).To(Equal(failedRun))

		nextSlot := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name: f.nn.Name + "-29320002", Namespace: f.nn.Namespace,
				Labels:          map[string]string{labelApp: f.nn.Name},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(&f.cron, batchv1.SchemeGroupVersion.WithKind("CronJob"))},
			},
			Spec: f.cron.Spec.JobTemplate.Spec,
		}
		Expect(k8sClient.Create(ctx, nextSlot)).To(Succeed())
		completeEnvtestJob(nextSlot, metav1.NewTime(f.now.Add(time.Minute)))
		pass(f)
		runs := runsByName(f)
		Expect(runs[nextSlot.Name].Status).To(Equal(appv1alpha1.CronRunSucceeded))
		Expect(runs[job.Name].Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(runs[job.Name].FailureReason).To(Equal(appv1alpha1.CronRunReasonImagePullFailed))
	})

	It("retries a 429 rate-limited pull past the pull grace and fails only after the transient bound", func() {
		f := setUp("cron-pull-429")
		job, pod := createScheduledRun(f, "29320010", "ImagePullBackOff",
			`Back-off pulling image "`+testImage+`": ErrImagePull: 429 Too Many Requests: toomanyrequests`)

		By("continuing to retry at 2 minutes and 9 minutes")
		for _, elapsed := range []time.Duration{2 * time.Minute, cronRunTransientPullTimeout - time.Minute} {
			*f.now = pod.CreationTimestamp.Add(elapsed)
			pass(f)
			Expect(runsByName(f)[job.Name].Status).To(Equal(appv1alpha1.CronRunRunning))
			var live batchv1.Job
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), &live)).To(Succeed())
			Expect(live.DeletionTimestamp.IsZero()).To(BeTrue(), "429 must keep retrying at %v", elapsed)
		}

		By("failing at the transient bound with Render's rate-limit cause")
		*f.now = pod.CreationTimestamp.Add(cronRunTransientPullTimeout)
		pass(f)
		var live batchv1.Job
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), &live)).To(Succeed())
		Expect(live.DeletionTimestamp.IsZero()).To(BeFalse())
		run := runsByName(f)[job.Name]
		Expect(run.Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(run.FailureReason).To(Equal(appv1alpha1.CronRunReasonImagePullFailed))
		code, _, ok := appv1alpha1.ParseDeployReason(run.FailureMessage)
		Expect(ok).To(BeTrue())
		Expect(code).To(Equal(appv1alpha1.DeployReasonImageRegistryRateLimited))
		finishDelete(job, pod)
	})

	It("fails CreateContainerConfigError after the pull grace", func() {
		f := setUp("cron-pull-cfg")
		job, pod := createScheduledRun(f, "29320020", appv1alpha1.ReasonCreateContainerConfigError,
			`secret "cron-env" not found`)

		*f.now = pod.CreationTimestamp.Add(30 * time.Second)
		pass(f)
		Expect(runsByName(f)[job.Name].Status).To(Equal(appv1alpha1.CronRunRunning))

		*f.now = pod.CreationTimestamp.Add(predeploy.ImagePullGrace + time.Second)
		pass(f)
		run := runsByName(f)[job.Name]
		Expect(run.Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(run.FailureReason).To(Equal(appv1alpha1.CronRunReasonImagePullFailed))
		Expect(run.FailureMessage).To(ContainSubstring(`secret "cron-env" not found`))
		finishDelete(job, pod)
	})

	It("ends a run whose container cannot be created 10 minutes after its pod was scheduled", func() {
		f := setUp("cron-create-err")
		job, pod := createScheduledRun(f, "29320030", createContainerError,
			`failed to create containerd container: unable to find user nosuch: no matching entries in passwd file`)
		// The pod waited five minutes for its node.
		scheduled := pod.CreationTimestamp.Add(5 * time.Minute)
		pod.Status.Conditions = []corev1.PodCondition{{
			Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(scheduled),
		}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())

		*f.now = scheduled.Add(predeploy.ContainerCreateGrace - 5*time.Second)
		res := pass(f)
		Expect(runsByName(f)[job.Name].Status).To(Equal(appv1alpha1.CronRunRunning))
		Expect(res.RequeueAfter).To(And(BeNumerically(">", 0), BeNumerically("<=", 5*time.Second)))

		*f.now = scheduled.Add(predeploy.ContainerCreateGrace)
		pass(f)
		run := runsByName(f)[job.Name]
		Expect(run.Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(run.FailureReason).To(Equal(appv1alpha1.CronRunReasonImagePullFailed))
		Expect(run.FailureMessage).To(ContainSubstring(predeploy.UncreatedContainerAdvice))
		Expect(run.ContainerStartedAt).To(BeEmpty())
		Expect(run.ContainerStartTracked).To(BeTrue(), "a run that never started bills nothing")
		var live batchv1.Job
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), &live)).To(Succeed())
		Expect(live.DeletionTimestamp.IsZero()).To(BeFalse())
		finishDelete(job, pod)
	})

	It("keeps the schedule paused while a pull-failed manual run deletes, then unpauses without replaying it", func() {
		f := setUp("cron-pull-manual")
		app := envtestApp(f.nn)
		runAt := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
		app.Spec.RunAt = runAt
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		pass(f)

		manualName := appv1alpha1.ManualCronRunJobName(f.nn.Name, runAt)
		var manual batchv1.Job
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: manualName, Namespace: f.nn.Namespace}, &manual)).To(Succeed())
		started := metav1.NewTime(manual.CreationTimestamp.Time)
		manual.Status.StartTime = &started
		Expect(k8sClient.Status().Update(ctx, &manual)).To(Succeed())

		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: manual.Name + "-pod", Namespace: f.nn.Namespace,
				Labels: map[string]string{batchv1.ControllerUidLabel: string(manual.UID)},
			},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever,
				Containers:    []corev1.Container{{Name: appContainerName, Image: testImage}},
			},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		pod.Status = corev1.PodStatus{
			Phase: corev1.PodPending,
			ContainerStatuses: []corev1.ContainerStatus{{
				Name:  appContainerName,
				Image: testImage,
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
					Reason:  "ErrImagePull",
					Message: "401 Unauthorized",
				}},
			}},
		}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())

		*f.now = pod.CreationTimestamp.Add(predeploy.ImagePullGrace + time.Second)
		pass(f)
		var live batchv1.Job
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&manual), &live)).To(Succeed())
		Expect(live.DeletionTimestamp.IsZero()).To(BeFalse())
		Expect(live.Spec.Suspend).To(HaveValue(BeTrue()), "manual App-controlled Job is suspended before delete")
		Expect(runsByName(f)[manualName].Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(runsByName(f)[manualName].FailureReason).To(Equal(appv1alpha1.CronRunReasonImagePullFailed))

		By("keeping the schedule paused until foreground deletion finishes")
		pass(f)
		var cron batchv1.CronJob
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&f.cron), &cron)).To(Succeed())
		Expect(cron.Spec.Suspend).To(HaveValue(BeTrue()))

		By("unpausing the schedule once the manual Job is gone without recreating it")
		finishDelete(&manual, pod)
		pass(f)
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&f.cron), &cron)).To(Succeed())
		Expect(cron.Spec.Suspend).To(HaveValue(BeFalse()))
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(&manual), &batchv1.Job{}))).To(BeTrue())
		Expect(runsByName(f)[manualName].Status).To(Equal(appv1alpha1.CronRunFailed))
	})

	It("end-to-end (w35/m932 t004): deletes image, periodic check warns, triggered run fails within grace, next slot runs", func() {
		const repo = "docker.io/acme/cron-e2e"
		reg := newMovableTagRegistry()
		digest := reg.push("v1", "A")
		pinned := repo + "@" + digest
		nn := types.NamespacedName{Name: fmt.Sprintf("cron-pull-e2e-%d", GinkgoParallelProcess()), Namespace: "default"}
		now := time.Now().UTC().Truncate(time.Second)
		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes,
			Registry:           "zot.test:5000",
			HTTPClient:         reg.client(),
			ImageCheckInterval: DefaultImageCheckInterval,
			imageCheckNow:      func() time.Time { return now },
			cronNow:            func() time.Time { return now },
		}
		r.imageCheckReads().now = func() time.Time { return now }
		r.imageCheckPace.spacing = time.Nanosecond

		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeCronJob, Image: repo + ":v1", Schedule: "*/5 * * * *",
			},
		})).To(Succeed())
		DeferCleanup(func() {
			var app appv1alpha1.App
			if err := k8sClient.Get(ctx, nn, &app); err == nil {
				deleteOwner(ctx, &app, func() (ctrl.Result, error) {
					return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				})
			}
		})
		for range 3 {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
		app := envtestApp(nn)
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.Image).To(Equal(pinned))
		var cron batchv1.CronJob
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(nn.Name), Namespace: nn.Namespace}, &cron)).To(Succeed())
		reg.takeManifestReads()

		By("1. periodic check passes while image exists, then warns after image is deleted")
		res, err := r.reconcileImageCheck(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(meta.FindStatusCondition(envtestApp(nn).Status.Conditions, appv1alpha1.ConditionImageAvailable).Status).To(Equal(metav1.ConditionTrue))

		reg.forget(digest)
		now = now.Add(res.RequeueAfter + time.Second).Truncate(time.Second)
		res, err = r.reconcileImageCheck(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		now = now.Add(res.RequeueAfter + time.Second).Truncate(time.Second)
		_, err = r.reconcileImageCheck(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		avail := meta.FindStatusCondition(envtestApp(nn).Status.Conditions, appv1alpha1.ConditionImageAvailable)
		Expect(avail).NotTo(BeNil())
		Expect(avail.Status).To(Equal(metav1.ConditionFalse))
		Expect(avail.Reason).To(Equal(appv1alpha1.ReasonImageNotFound))
		Expect(avail.Message).To(ContainSubstring(pinned))

		By("2. triggering a manual run whose Pod hits ImagePullBackOff (404) fails within the pull grace")
		app = envtestApp(nn)
		runAt := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
		app.Spec.RunAt = runAt
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		manualName := appv1alpha1.ManualCronRunJobName(nn.Name, runAt)
		var manual batchv1.Job
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: manualName, Namespace: nn.Namespace}, &manual)).To(Succeed())
		started := metav1.NewTime(manual.CreationTimestamp.Time)
		manual.Status.StartTime = &started
		Expect(k8sClient.Status().Update(ctx, &manual)).To(Succeed())

		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: manual.Name + "-pod", Namespace: nn.Namespace,
				Labels: map[string]string{batchv1.ControllerUidLabel: string(manual.UID)},
			},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever,
				Containers:    []corev1.Container{{Name: appContainerName, Image: pinned}},
			},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		pod.Status = corev1.PodStatus{
			Phase: corev1.PodPending,
			ContainerStatuses: []corev1.ContainerStatus{{
				Name: appContainerName, Image: pinned,
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
					Reason:  "ImagePullBackOff",
					Message: `Back-off pulling image "` + pinned + `": ErrImagePull: rpc error: code = NotFound desc = manifest unknown`,
				}},
			}},
		}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())

		now = pod.CreationTimestamp.Add(predeploy.ImagePullGrace + time.Second)
		_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		var liveManual batchv1.Job
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&manual), &liveManual)).To(Succeed())
		Expect(liveManual.DeletionTimestamp.IsZero()).To(BeFalse())
		finishDelete(&manual, pod)
		_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		app = envtestApp(nn)
		Expect(app.Status.Runs).To(HaveLen(1))
		Expect(app.Status.Runs[0].Name).To(Equal(manualName))
		Expect(app.Status.Runs[0].Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(app.Status.Runs[0].FailureReason).To(Equal(appv1alpha1.CronRunReasonImagePullFailed))
		Expect(app.Status.Runs[0].Image).To(Equal(pinned))
		code, _, ok := appv1alpha1.ParseDeployReason(app.Status.Runs[0].FailureMessage)
		Expect(ok).To(BeTrue())
		Expect(code).To(Equal(appv1alpha1.DeployReasonImageNotFound))

		By("3. schedule unpauses cleanly and the next scheduled slot runs and succeeds")
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&cron), &cron)).To(Succeed())
		Expect(cron.Spec.Suspend).To(HaveValue(BeFalse()))
		nextSlot := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name: nn.Name + "-29329999", Namespace: nn.Namespace,
				Labels:          map[string]string{labelApp: nn.Name},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(&cron, batchv1.SchemeGroupVersion.WithKind("CronJob"))},
			},
			Spec: cron.Spec.JobTemplate.Spec,
		}
		Expect(k8sClient.Create(ctx, nextSlot)).To(Succeed())
		completeEnvtestJob(nextSlot, metav1.NewTime(now.Add(5*time.Minute)))
		_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		app = envtestApp(nn)
		Expect(app.Status.Runs).To(HaveLen(2))
		Expect(app.Status.Runs[0].Name).To(Equal(nextSlot.Name))
		Expect(app.Status.Runs[0].Status).To(Equal(appv1alpha1.CronRunSucceeded))
		Expect(app.Status.Runs[1].Name).To(Equal(manualName))
		Expect(app.Status.Runs[1].Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(app.Status.Runs[1].FailureReason).To(Equal(appv1alpha1.CronRunReasonImagePullFailed))
	})
})
