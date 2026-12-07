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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	controllerconfig "sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m816 t001: one of two serving instances that the kubelet restarted for
// its failing health check is recorded on the App's status with its cause,
// its 137 and what the check got back, read from the pod's events through the
// API reader. Its sibling, stopped by the platform with 143 and no liveness
// kill on record, adds nothing.
var _ = Describe("App health-check restart", func() {
	It("records the restarted instance's exit with its cause", func() {
		skipNameValidation := true
		mgr, err := ctrl.NewManager(cfg, ctrl.Options{
			Scheme: k8sClient.Scheme(), Metrics: metricsserver.Options{BindAddress: "0"},
			Controller: controllerconfig.Controller{SkipNameValidation: &skipNameValidation},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect((&AppReconciler{Client: mgr.GetClient(), APIReader: mgr.GetAPIReader(), Scheme: mgr.GetScheme(), Mode: ModeKubernetes}).
			SetupWithManager(mgr)).To(Succeed())
		managerCtx, stop := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- mgr.Start(managerCtx) }()
		DeferCleanup(func() {
			stop()
			Eventually(done, 10*time.Second).Should(Receive(BeNil()))
		})

		nn := types.NamespacedName{Name: "health-check-restart", Namespace: "default"}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
			Spec:       appv1alpha1.AppSpec{Image: "nginx:1", Port: 3000, Replicas: 2},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), app) })
		dep := &appsv1.Deployment{}
		Eventually(func() error { return k8sClient.Get(ctx, nn, dep) }, 10*time.Second, 100*time.Millisecond).Should(Succeed())
		settled := metav1.NewTime(time.Now().Add(-2 * time.Hour).Truncate(time.Second))
		dep.Status.ObservedGeneration = dep.Generation
		dep.Status.Replicas, dep.Status.UpdatedReplicas, dep.Status.ReadyReplicas, dep.Status.AvailableReplicas = 2, 2, 2, 2
		dep.Status.Conditions = []appsv1.DeploymentCondition{{Type: appsv1.DeploymentProgressing, Status: corev1.ConditionTrue,
			Reason: reasonNewReplicaSetAvailable, LastUpdateTime: settled, LastTransitionTime: settled}}
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())

		probe := &corev1.Probe{ProbeHandler: healthProbeExecHandler("/healthz", 3000, ""), PeriodSeconds: 10, TimeoutSeconds: 5}
		newPod := func(name string) *corev1.Pod {
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace, Labels: dep.Spec.Template.Labels},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: "nginx:1", LivenessProbe: probe}}},
			}
			Expect(k8sClient.Create(ctx, pod)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), pod) })
			setReady(pod, true)
			return pod
		}
		restarted, stopped := newPod(nn.Name+"-a"), newPod(nn.Name+"-b")
		Eventually(func(g Gomega) {
			current := &appv1alpha1.App{}
			g.Expect(k8sClient.Get(ctx, nn, current)).To(Succeed())
			g.Expect(current.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
			g.Expect(current.Status.ActiveRevision).NotTo(BeEmpty())
		}, 10*time.Second, 100*time.Millisecond).Should(Succeed())

		now := time.Now().Truncate(time.Second)
		event := func(pod *corev1.Pod, suffix, reason, message string, at time.Time) {
			e := &corev1.Event{
				ObjectMeta: metav1.ObjectMeta{Name: pod.Name + "." + suffix, Namespace: nn.Namespace},
				InvolvedObject: corev1.ObjectReference{Kind: "Pod", APIVersion: "v1", Namespace: nn.Namespace, Name: pod.Name, UID: pod.UID,
					FieldPath: "spec.containers{" + appContainerName + "}"},
				Reason: reason, Message: message, Type: corev1.EventTypeNormal, Count: 1,
				FirstTimestamp: metav1.NewTime(at), LastTimestamp: metav1.NewTime(at), Source: corev1.EventSource{Component: "kubelet"},
			}
			Expect(k8sClient.Create(ctx, e)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), e) })
		}
		event(restarted, "unhealthy", unhealthyEventReason,
			"Liveness probe failed: health-probe: HTTP health check failed with status code 500", now.Add(-62*time.Second))
		event(restarted, "killing", killingEventReason, "Container app failed liveness probe, will be restarted", now.Add(-61*time.Second))
		event(stopped, "killing", killingEventReason, "Stopping container app", now.Add(-61*time.Second))

		exited := func(pod *corev1.Pod, code int32) {
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: pod.Name, Namespace: pod.Namespace}, pod)).To(Succeed())
			started := true
			pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionFalse,
				LastTransitionTime: metav1.NewTime(now.Add(-105 * time.Second))}}
			pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
				Name: appContainerName, Image: "nginx:1", ImageID: "nginx:1", RestartCount: 1, Started: &started,
				State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(now)}},
				LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
					ExitCode: code, Reason: "Error", StartedAt: metav1.NewTime(now.Add(-time.Hour)), FinishedAt: metav1.NewTime(now.Add(-time.Second)),
				}},
			}}
			Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		}
		exited(stopped, 143)
		exited(restarted, 137)

		Eventually(func(g Gomega) {
			current := &appv1alpha1.App{}
			g.Expect(k8sClient.Get(ctx, nn, current)).To(Succeed())
			g.Expect(current.Status.InstanceExits).To(HaveLen(1))
			exit := current.Status.InstanceExits[0]
			g.Expect(exit.Instance).To(Equal(restarted.Name))
			g.Expect(exit.Unhealthy).To(BeTrue())
			g.Expect(exit.ExitCode).To(Equal(int32(137)))
			g.Expect(exit.RestartCount).To(Equal(int32(1)))
			g.Expect(exit.HealthCheckResult).To(Equal("HTTP health check failed with status code 500"))
		}, 15*time.Second, 100*time.Millisecond).Should(Succeed())
		Consistently(func(g Gomega) {
			current := &appv1alpha1.App{}
			g.Expect(k8sClient.Get(ctx, nn, current)).To(Succeed())
			g.Expect(current.Status.InstanceExits).To(HaveLen(1))
		}, 2*time.Second, 200*time.Millisecond).Should(Succeed())
	})
})
