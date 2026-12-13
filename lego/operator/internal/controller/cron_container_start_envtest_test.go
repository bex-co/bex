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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w35/m934: real-apiserver round-trip proving App.status.runs[] persists
// containerStartedAt and containerStartTracked through the generated CRD schema:
// a run that waits 3 minutes for a node records no container start while
// pending, records running.startedAt once its container starts, and retains
// containerStartedAt across Pod and Job GC.
var _ = Describe("Cron run container start tracking (w35/m934)", func() {
	const testImage = "busybox:1.37"

	It("persists containerStartedAt separately from Job startTime through the CRD schema", func() {
		name := fmt.Sprintf("cron-cstart-%d", GinkgoParallelProcess())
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

		t0 := time.Date(2026, time.December, 13, 10, 0, 0, 0, time.UTC)
		jobStart := metav1.NewTime(t0)
		containerStart := metav1.NewTime(t0.Add(3 * time.Minute))
		finished := metav1.NewTime(t0.Add(4 * time.Minute))

		job := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name: name + "-wait", Namespace: nn.Namespace,
				Labels: map[string]string{labelApp: name},
			},
			Spec: batchv1.JobSpec{
				BackoffLimit:          new(int32(0)),
				ActiveDeadlineSeconds: new(cronRunActiveDeadlineSeconds),
				Template: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						RestartPolicy: corev1.RestartPolicyNever,
						Containers:    []corev1.Container{{Name: appContainerName, Image: testImage}},
					},
				},
			},
		}
		Expect(controllerutil.SetControllerReference(&cron, job, k8sClient.Scheme())).To(Succeed())
		Expect(k8sClient.Create(ctx, job)).To(Succeed())
		job.Status.StartTime = &jobStart
		job.Status.Active = 1
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())

		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: job.Name + "-pod", Namespace: nn.Namespace,
				Labels: map[string]string{
					labelApp:                   name,
					batchv1.ControllerUidLabel: string(job.UID),
				},
			},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever,
				Containers:    []corev1.Container{{Name: appContainerName, Image: testImage}},
			},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		pod.Status.Phase = corev1.PodPending
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())

		By("recording ContainerStartTracked=true and empty ContainerStartedAt while waiting for a node")
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		got := envtestApp(nn)
		Expect(got.Status.Runs).To(HaveLen(1))
		Expect(got.Status.Runs[0].StartedAt).To(Equal(t0.Format(time.RFC3339)))
		Expect(got.Status.Runs[0].ContainerStartedAt).To(BeEmpty())
		Expect(got.Status.Runs[0].ContainerStartTracked).To(BeTrue())
		Expect(got.Status.Runs[0].EffectiveStartedAt()).To(BeEmpty())

		By("recording ContainerStartedAt once the app container starts")
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: pod.Name, Namespace: nn.Namespace}, pod)).To(Succeed())
		pod.Status.Phase = corev1.PodRunning
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
			Name:  appContainerName,
			State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: containerStart}},
		}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		got = envtestApp(nn)
		Expect(got.Status.Runs[0].StartedAt).To(Equal(t0.Format(time.RFC3339)))
		Expect(got.Status.Runs[0].ContainerStartedAt).To(Equal(containerStart.UTC().Format(time.RFC3339)))
		Expect(got.Status.Runs[0].EffectiveStartedAt()).To(Equal(containerStart.UTC().Format(time.RFC3339)))

		By("preserving ContainerStartedAt after completion and Pod/Job GC")
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: pod.Name, Namespace: nn.Namespace}, pod)).To(Succeed())
		pod.Status.Phase = corev1.PodSucceeded
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
			Name: appContainerName,
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				StartedAt: containerStart, FinishedAt: finished, ExitCode: 0,
			}},
		}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: job.Name, Namespace: nn.Namespace}, job)).To(Succeed())
		job.Status.Active = 0
		job.Status.Succeeded = 1
		job.Status.CompletionTime = &finished
		job.Status.Conditions = []batchv1.JobCondition{
			{Type: batchv1.JobSuccessCriteriaMet, Status: corev1.ConditionTrue, LastTransitionTime: finished},
			{Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: finished},
		}
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
		_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		Expect(k8sClient.Delete(ctx, pod)).To(Succeed())
		Expect(k8sClient.Delete(ctx, job)).To(Succeed())
		_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		got = envtestApp(nn)
		Expect(got.Status.Runs[0].Status).To(Equal(appv1alpha1.CronRunSucceeded))
		Expect(got.Status.Runs[0].ContainerStartedAt).To(Equal(containerStart.UTC().Format(time.RFC3339)))
		Expect(got.Status.Runs[0].FinishedAt).To(Equal(finished.UTC().Format(time.RFC3339)))
		Expect(got.Status.Runs[0].ContainerStartTracked).To(BeTrue())
	})
})
