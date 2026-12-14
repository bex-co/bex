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
	"encoding/json"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/drainguard"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w35/m933: scheduled and manual cron run pods carry safe-to-evict=false (and
// PodFailurePolicy for DisruptionTarget) without opening a deploy on operator
// upgrade, and a platform disruption (DisruptionTarget=True) reads Evicted even
// when the container exited 143/137 or 0 on SIGTERM.
var _ = Describe("Cron run scale-down protection and disruption eviction (w35/m933)", func() {
	const testImage = "busybox:1.37"

	type fixture struct {
		r    *AppReconciler
		nn   types.NamespacedName
		cron batchv1.CronJob
	}

	setUp := func(prefix string) fixture {
		GinkgoHelper()
		name := fmt.Sprintf("%s-%d", prefix, GinkgoParallelProcess())
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		r := &AppReconciler{
			Client:   k8sClient,
			Scheme:   k8sClient.Scheme(),
			Mode:     ModeKubernetes,
			Registry: "zot.test:5000",
		}
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace},
			Spec: appv1alpha1.AppSpec{
				Type:     appv1alpha1.TypeCronJob,
				Image:    testImage,
				Schedule: "*/5 * * * *",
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
		return fixture{r: r, nn: nn, cron: cron}
	}

	pass := func(f fixture) {
		GinkgoHelper()
		_, err := f.r.Reconcile(ctx, reconcile.Request{NamespacedName: f.nn})
		Expect(err).NotTo(HaveOccurred())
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

	It("pins both scheduled and manual run templates against cluster-autoscaler scale-down and configures DisruptionTarget PodFailurePolicy", func() {
		f := setUp("cron-safe-evict")

		Expect(f.cron.Spec.JobTemplate.Spec.Template.Annotations).To(
			HaveKeyWithValue(safeToEvictAnnotation, "false"),
			"scheduled cron template must carry safe-to-evict=false")
		Expect(f.cron.Spec.JobTemplate.Spec.PodFailurePolicy).NotTo(BeNil())
		Expect(f.cron.Spec.JobTemplate.Spec.PodFailurePolicy.Rules).To(HaveLen(1))
		Expect(f.cron.Spec.JobTemplate.Spec.PodFailurePolicy.Rules[0].Action).To(Equal(batchv1.PodFailurePolicyActionFailJob))
		Expect(f.cron.Spec.JobTemplate.Spec.PodFailurePolicy.Rules[0].OnPodConditions).To(ContainElement(
			batchv1.PodFailurePolicyOnPodConditionsPattern{Type: corev1.DisruptionTarget, Status: corev1.ConditionTrue},
		))

		// Trigger a manual run old enough to clear manualRunStartHold.
		runAt := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
		app := envtestApp(f.nn)
		app.Spec.RunAt = runAt
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		pass(f)

		var manualJob batchv1.Job
		Expect(k8sClient.Get(ctx, types.NamespacedName{
			Name:      appv1alpha1.ManualCronRunJobName(f.nn.Name, runAt),
			Namespace: f.nn.Namespace,
		}, &manualJob)).To(Succeed())
		Expect(manualJob.Spec.Template.Annotations).To(
			HaveKeyWithValue(safeToEvictAnnotation, "false"),
			"manual cron run template must carry safe-to-evict=false")
		Expect(manualJob.Spec.PodFailurePolicy).To(Equal(f.cron.Spec.JobTemplate.Spec.PodFailurePolicy))

		// w35/004: both scheduled and manual cron templates carry the exact
		// label contract drain-guard uses to hold CAPI node rollout drains for
		// active cron runs (and release once terminal).
		for _, tmpl := range []struct {
			kind string
			spec corev1.PodTemplateSpec
		}{
			{"scheduled", f.cron.Spec.JobTemplate.Spec.Template},
			{"manual", manualJob.Spec.Template},
		} {
			p := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name:            f.nn.Name + "-" + tmpl.kind + "-pod",
					Namespace:       f.nn.Namespace,
					Labels:          tmpl.spec.Labels,
					OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(&manualJob, batchv1.SchemeGroupVersion.WithKind("Job"))},
				},
				Status: corev1.PodStatus{Phase: corev1.PodRunning},
			}
			Expect(drainguard.ActiveCronRunPod(p)).To(BeTrue(), "%s cron pod must match drainguard.ActiveCronRunPod while Running", tmpl.kind)
			p.Status.Phase = corev1.PodPending
			Expect(drainguard.ActiveCronRunPod(p)).To(BeTrue(), "%s cron pod must match drainguard.ActiveCronRunPod while Pending", tmpl.kind)
			p.Status.Phase = corev1.PodSucceeded
			Expect(drainguard.ActiveCronRunPod(p)).To(BeFalse(), "%s cron pod must not match drainguard.ActiveCronRunPod once Succeeded", tmpl.kind)
		}
	})

	It("upgrades an existing pre-m933 Running cron job in place without opening a deploy or marking undeployed changes", func() {
		name := fmt.Sprintf("cron-upgrade-%d", GinkgoParallelProcess())
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		r := &AppReconciler{
			Client:   k8sClient,
			Scheme:   k8sClient.Scheme(),
			Mode:     ModeKubernetes,
			Registry: "zot.test:5000",
		}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name:       name,
				Namespace:  nn.Namespace,
				Finalizers: []string{finalizer},
			},
			Spec: appv1alpha1.AppSpec{
				Type:     appv1alpha1.TypeCronJob,
				Image:    testImage,
				Schedule: "*/5 * * * *",
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() {
			var cur appv1alpha1.App
			if err := k8sClient.Get(ctx, nn, &cur); err == nil {
				deleteOwner(ctx, &cur, func() (ctrl.Result, error) {
					return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				})
			}
		})

		// Materialize a pre-m933 CronJob and release record that lack the
		// safe-to-evict annotation and PodFailurePolicy, with steady Running status.
		legacyTmpl := r.cronPodSpec(app, testImage, 0, map[string]string{labelApp: app.Name}, launchUnknown, "")
		delete(legacyTmpl.Annotations, safeToEvictAnnotation)
		if len(legacyTmpl.Annotations) == 0 {
			legacyTmpl.Annotations = nil
		}
		cj := &batchv1.CronJob{
			ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.CronJobName(app.Name), Namespace: nn.Namespace},
			Spec: batchv1.CronJobSpec{
				Schedule:          app.Spec.Schedule,
				ConcurrencyPolicy: batchv1.ForbidConcurrent,
				JobTemplate: batchv1.JobTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: legacyTmpl.Labels},
					Spec: batchv1.JobSpec{
						BackoffLimit:          new(int32(cronRunBackoffLimit)),
						ActiveDeadlineSeconds: new(cronRunActiveDeadlineSeconds),
						Template:              legacyTmpl,
					},
				},
			},
		}
		Expect(controllerutil.SetControllerReference(app, cj, k8sClient.Scheme())).To(Succeed())
		Expect(k8sClient.Create(ctx, cj)).To(Succeed())

		rawTmpl, err := json.Marshal(legacyTmpl)
		Expect(err).NotTo(HaveOccurred())
		rawSpec, err := json.Marshal(appv1alpha1.ReleaseRecordSpec{
			Version:             1,
			SettingsFingerprint: releaseSettingsFingerprint(app.Spec),
		})
		Expect(err).NotTo(HaveOccurred())
		recSecret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ReleaseRecordName(app.Name, 1), Namespace: nn.Namespace},
			Data: map[string][]byte{
				appv1alpha1.ReleaseRecordPodTemplateKey: rawTmpl,
				appv1alpha1.ReleaseRecordSpecKey:        rawSpec,
			},
		}
		Expect(controllerutil.SetControllerReference(app, recSecret, k8sClient.Scheme())).To(Succeed())
		Expect(k8sClient.Create(ctx, recSecret)).To(Succeed())

		identity := desiredAppReleaseIdentity(app.Spec)
		app = envtestApp(nn)
		app.Status = appv1alpha1.AppStatus{
			Phase:                      appv1alpha1.PhaseRunning,
			ObservedGeneration:         app.Generation,
			ReleaseGeneration:          1,
			ActiveRevision:             "rev-1",
			Image:                      testImage,
			ArtifactImage:              testImage,
			ArtifactFingerprint:        identity.artifact,
			ReleaseArtifactFingerprint: identity.artifact,
			ReleaseFingerprint:         identity.release,
			ReleaseSettingsFingerprint: releaseSettingsFingerprint(app.Spec),
		}
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())

		// Reconcile under the upgraded operator: must never open a deploy or
		// change release identity, and must add safe-to-evict in place.
		_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		_, err = r.reconcileSavedConfigurationStatus(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		after := envtestApp(nn)
		Expect(after.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(after.Status.ActiveRevision).To(Equal("rev-1"))
		Expect(after.Status.ReleaseGeneration).To(Equal(int64(1)))
		Expect(after.Status.ObservedGeneration).To(Equal(after.Generation))
		Expect(after.Status.ReleaseFingerprint).To(Equal(identity.release))
		Expect(after.Status.UndeployedChanges).To(BeFalse())

		var upgraded batchv1.CronJob
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(name), Namespace: nn.Namespace}, &upgraded)).To(Succeed())
		Expect(upgraded.Spec.JobTemplate.Spec.Template.Annotations).To(HaveKeyWithValue(safeToEvictAnnotation, "false"))
		Expect(upgraded.Spec.JobTemplate.Spec.PodFailurePolicy).NotTo(BeNil())
	})

	It("classifies DisruptionTarget runs exiting 143 or 0 as Failed/Evicted while keeping genuine non-zero exits and normal successes intact", func() {
		f := setUp("cron-disrupt")

		createRunJob := func(suffix string, jobCond batchv1.JobCondition, completed bool, pod *corev1.Pod) (*batchv1.Job, *corev1.Pod) {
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
			DeferCleanup(func() { _ = client.IgnoreNotFound(k8sClient.Delete(ctx, job)) })

			started := metav1.NewTime(time.Now().UTC().Add(-2 * time.Minute).Truncate(time.Second))
			finished := metav1.NewTime(started.Add(30 * time.Second))
			jobCond.LastTransitionTime = finished
			job.Status.StartTime = &started
			if completed {
				job.Status.Succeeded = 1
				job.Status.CompletionTime = &finished
				job.Status.Conditions = []batchv1.JobCondition{
					{Type: batchv1.JobSuccessCriteriaMet, Status: corev1.ConditionTrue, LastTransitionTime: finished},
					jobCond,
				}
			} else {
				job.Status.Failed = 1
				job.Status.Conditions = []batchv1.JobCondition{
					{Type: batchv1.JobFailureTarget, Status: corev1.ConditionTrue, Reason: jobCond.Reason, LastTransitionTime: finished},
					jobCond,
				}
			}
			Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())

			if pod != nil {
				status := pod.Status
				pod.Name, pod.Namespace = job.Name+"-pod", f.nn.Namespace
				pod.Labels = map[string]string{batchv1.ControllerUidLabel: string(job.UID)}
				pod.Spec = corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers:    []corev1.Container{{Name: appContainerName, Image: testImage}},
				}
				Expect(k8sClient.Create(ctx, pod)).To(Succeed())
				DeferCleanup(func() { _ = client.IgnoreNotFound(k8sClient.Delete(ctx, pod)) })
				pod.Status = status
				Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
			}
			return job, pod
		}

		// 1. Evicted run whose process exited 143 on SIGTERM.
		evicted143Pod := disruptedPod("EvictionByEvictionAPI", "Error", 143)
		evicted143Pod.Status.Phase = corev1.PodFailed
		job143, pod143 := createRunJob("evict143", batchv1.JobCondition{
			Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonBackoffLimitExceeded,
		}, false, evicted143Pod)

		// 2. Evicted run whose process caught SIGTERM and exited 0 (JobComplete).
		evicted0Pod := disruptedPod("DeletionByTaintManager", "Completed", 0)
		evicted0Pod.Status.Phase = corev1.PodSucceeded
		job0, pod0 := createRunJob("evict0", batchv1.JobCondition{
			Type: batchv1.JobComplete, Status: corev1.ConditionTrue,
		}, true, evicted0Pod)

		// 3. Disrupted run whose Pod was already deleted before poll (PodFailurePolicy).
		jobPolicy, _ := createRunJob("policy", batchv1.JobCondition{
			Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonPodFailurePolicy,
		}, false, nil)

		// 4. Genuine non-zero exit 143 without DisruptionTarget.
		genuine143Pod := terminatedPod("Error", 143)
		genuine143Pod.Status.Phase = corev1.PodFailed
		jobGenuine, _ := createRunJob("exit143", batchv1.JobCondition{
			Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonBackoffLimitExceeded,
		}, false, genuine143Pod)

		pass(f)

		runs := runsByName(f)
		Expect(runs[job143.Name].Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(runs[job143.Name].FailureReason).To(Equal(appv1alpha1.CronRunReasonEvicted))
		Expect(runs[job143.Name].ExitCode).To(BeNil())

		Expect(runs[job0.Name].Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(runs[job0.Name].FailureReason).To(Equal(appv1alpha1.CronRunReasonEvicted))
		Expect(runs[job0.Name].ExitCode).To(BeNil())
		Expect(envtestApp(f.nn).Status.LastSuccessfulRunAt).To(BeEmpty(), "evicted exit-0 run must not advance LastSuccessfulRunAt")

		Expect(runs[jobPolicy.Name].Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(runs[jobPolicy.Name].FailureReason).To(Equal(appv1alpha1.CronRunReasonEvicted))
		Expect(runs[jobPolicy.Name].ExitCode).To(BeNil())

		Expect(runs[jobGenuine.Name].Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(runs[jobGenuine.Name].FailureReason).To(Equal(appv1alpha1.CronRunReasonNonZeroExit))
		Expect(runs[jobGenuine.Name].ExitCode).To(HaveValue(Equal(int32(143))))

		// Delete both evicted Pods while leaving the Jobs: both runs must keep
		// Failed/Evicted across subsequent reconciles.
		Expect(k8sClient.Delete(ctx, pod143)).To(Succeed())
		Expect(k8sClient.Delete(ctx, pod0)).To(Succeed())
		pass(f)

		runs = runsByName(f)
		Expect(runs[job143.Name].Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(runs[job143.Name].FailureReason).To(Equal(appv1alpha1.CronRunReasonEvicted))
		Expect(runs[job0.Name].Status).To(Equal(appv1alpha1.CronRunFailed))
		Expect(runs[job0.Name].FailureReason).To(Equal(appv1alpha1.CronRunReasonEvicted))
		Expect(envtestApp(f.nn).Status.LastSuccessfulRunAt).To(BeEmpty())

		// 5. Genuine exit 0 without DisruptionTarget still succeeds and advances LastSuccessfulRunAt.
		okPod := terminatedPod("Completed", 0)
		okPod.Status.Phase = corev1.PodSucceeded
		jobOK, _ := createRunJob("ok0", batchv1.JobCondition{
			Type: batchv1.JobComplete, Status: corev1.ConditionTrue,
		}, true, okPod)
		pass(f)

		runs = runsByName(f)
		Expect(runs[jobOK.Name].Status).To(Equal(appv1alpha1.CronRunSucceeded))
		Expect(runs[jobOK.Name].FailureReason).To(BeEmpty())
		Expect(envtestApp(f.nn).Status.LastSuccessfulRunAt).NotTo(BeEmpty())
	})
})
