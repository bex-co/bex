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
	"errors"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	controllerconfig "sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m364 through the real reconcile loop: a refused metrics read is visible on
// the App, a manual scale while autoscaling is on is stored but leaves the
// running count to the autoscaler, the autoscaler scales up once reads work,
// and turning autoscaling off runs the stored count.
var _ = Describe("Autoscaling with a refused metrics read (w4/m364)", func() {
	It("surfaces the refusal, ignores a manual scale at runtime, and scales once reads work", func() {
		var refused atomic.Bool
		refused.Store(true)
		limit, _ := tierLimits("starter")
		reader := func(context.Context, string, string) ([]PodUsage, error) {
			if refused.Load() {
				return nil, errors.New(`pods.metrics.k8s.io is forbidden`)
			}
			// Two pods at their CPU limit, twice the 50% target: four replicas.
			return []PodUsage{{Pod: "a", CPUCores: limit}, {Pod: "b", CPUCores: limit}}, nil
		}

		skipNameValidation := true
		mgr, err := ctrl.NewManager(cfg, ctrl.Options{
			Scheme: k8sClient.Scheme(), Metrics: metricsserver.Options{BindAddress: "0"},
			Controller: controllerconfig.Controller{SkipNameValidation: &skipNameValidation},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect((&AppReconciler{
			Client: mgr.GetClient(), Scheme: mgr.GetScheme(), Mode: ModeKubernetes, MetricsReader: reader,
		}).SetupWithManager(mgr)).To(Succeed())
		managerCtx, stop := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- mgr.Start(managerCtx) }()
		DeferCleanup(func() {
			stop()
			Eventually(done, 10*time.Second).Should(Receive(BeNil()))
		})

		nn := types.NamespacedName{Name: "autoscale-metrics-refused", Namespace: "default"}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
			Spec: appv1alpha1.AppSpec{
				Image: "nginx:1", Port: 3000, Replicas: 2, Tier: "starter",
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), app) })

		deploymentReplicas := func(g Gomega) int32 {
			dep := &appsv1.Deployment{}
			g.Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
			g.Expect(dep.Spec.Replicas).NotTo(BeNil())
			return *dep.Spec.Replicas
		}
		metricsCondition := func(g Gomega) *metav1.Condition {
			current := &appv1alpha1.App{}
			g.Expect(k8sClient.Get(ctx, nn, current)).To(Succeed())
			return meta.FindStatusCondition(current.Status.Conditions, appv1alpha1.ConditionAutoscalingMetricsAvailable)
		}
		updateApp := func(mutate func(*appv1alpha1.App)) {
			Eventually(func() error {
				current := &appv1alpha1.App{}
				if err := k8sClient.Get(ctx, nn, current); err != nil {
					return err
				}
				mutate(current)
				return k8sClient.Update(ctx, current)
			}, 10*time.Second, 100*time.Millisecond).Should(Succeed())
		}

		By("enabling autoscaling on a service already running two instances")
		Eventually(func() error {
			dep := &appsv1.Deployment{}
			if err := k8sClient.Get(ctx, nn, dep); err != nil {
				return err
			}
			dep.Status = appsv1.DeploymentStatus{
				ObservedGeneration: dep.Generation, Replicas: 2, UpdatedReplicas: 2, ReadyReplicas: 2, AvailableReplicas: 2,
			}
			return k8sClient.Status().Update(ctx, dep)
		}, 10*time.Second, 100*time.Millisecond).Should(Succeed())
		Eventually(func(g Gomega) {
			current := &appv1alpha1.App{}
			g.Expect(k8sClient.Get(ctx, nn, current)).To(Succeed())
			g.Expect(current.Status.ActiveRevision).NotTo(BeEmpty())
		}, 10*time.Second, 100*time.Millisecond).Should(Succeed())
		updateApp(func(a *appv1alpha1.App) {
			a.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{Enabled: true, MinReplicas: 1, MaxReplicas: 4, TargetCPUPercent: new(int32(50))}
		})

		By("the refused read holds the count, records it, and says so on the App")
		Eventually(func(g Gomega) {
			g.Expect(deploymentReplicas(g)).To(Equal(int32(2)))
			current := &appv1alpha1.App{}
			g.Expect(k8sClient.Get(ctx, nn, current)).To(Succeed())
			g.Expect(current.Annotations).To(HaveKeyWithValue(annotAutoscaleReplicas, "2"))
			cond := metricsCondition(g)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(appv1alpha1.AutoscalingMetricsUnavailableReason))
		}, 10*time.Second, 100*time.Millisecond).Should(Succeed())

		By("a manual scale to 3 is stored and leaves the running count")
		updateApp(func(a *appv1alpha1.App) { a.Spec.Replicas = 3 })
		Consistently(func(g Gomega) int32 { return deploymentReplicas(g) }, 3*time.Second, 200*time.Millisecond).Should(Equal(int32(2)))

		By("once reads work the autoscaler scales up and the condition clears")
		refused.Store(false)
		// Any spec write starts a pass; the autoscaler's own 30 s poll would too.
		updateApp(func(a *appv1alpha1.App) { a.Spec.Autoscaling.MaxReplicas = 5 })
		Eventually(func(g Gomega) {
			g.Expect(deploymentReplicas(g)).To(Equal(int32(4)))
			g.Expect(metricsCondition(g)).To(BeNil())
		}, 10*time.Second, 100*time.Millisecond).Should(Succeed())

		By("turning autoscaling off runs the stored manual count")
		updateApp(func(a *appv1alpha1.App) { a.Spec.Autoscaling.Enabled = false })
		Eventually(func(g Gomega) int32 { return deploymentReplicas(g) }, 10*time.Second, 100*time.Millisecond).Should(Equal(int32(3)))
	})

	// w6/m793 through the real reconcile loop: a spiking pre-deploy Job pod and
	// a spiking terminating/unready pod do not trigger scale-up, and an active
	// rolling deploy holds replicas without reading metrics until settled.
	It("ignores non-serving pod spikes and pauses scaling during active rollouts (w6/m793)", func() {
		limit, _ := tierLimits("starter")
		var metricsReads atomic.Int32
		var podsCreated atomic.Bool
		var spikeServing atomic.Bool
		reader := func(context.Context, string, string) ([]PodUsage, error) {
			metricsReads.Add(1)
			if !podsCreated.Load() {
				return nil, nil
			}
			servingCPU := limit * 0.25 // well below 50% target → stay at 2
			if spikeServing.Load() {
				servingCPU = limit // 2× target → scale to 4
			}
			return []PodUsage{
				{Pod: "rollout-safe-serving-1", CPUCores: servingCPU},
				{Pod: "rollout-safe-serving-2", CPUCores: servingCPU},
				{Pod: "rollout-safe-predeploy", CPUCores: limit * 4},
				{Pod: "rollout-safe-terminating", CPUCores: limit * 4},
				{Pod: "rollout-safe-unready", CPUCores: limit * 4},
			}, nil
		}

		nn := types.NamespacedName{Name: "rollout-safe", Namespace: "default"}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
			Spec: appv1alpha1.AppSpec{
				Image: "nginx:1", Port: 3000, Replicas: 1, Tier: "starter",
				Autoscaling: &appv1alpha1.AutoscalingSpec{Enabled: true, MinReplicas: 2, MaxReplicas: 4, TargetCPUPercent: new(int32(50))},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), app) })

		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, MetricsReader: reader,
		}
		_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(dep.Spec.Replicas).To(HaveValue(Equal(int32(2))))
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Autoscaling).To(BeNil())
		rev := dep.Spec.Template.Labels[labelRevision]
		Expect(rev).NotTo(BeEmpty())

		createPod := func(name string, labels map[string]string, ready bool, finalizer string) *corev1.Pod {
			p := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace, Labels: labels},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "nginx:1"}}},
			}
			if finalizer != "" {
				p.Finalizers = []string{finalizer}
			}
			Expect(k8sClient.Create(ctx, p)).To(Succeed())
			condStatus := corev1.ConditionFalse
			if ready {
				condStatus = corev1.ConditionTrue
			}
			p.Status = corev1.PodStatus{
				Phase:      corev1.PodRunning,
				Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: condStatus}},
			}
			Expect(k8sClient.Status().Update(ctx, p)).To(Succeed())
			DeferCleanup(func() {
				cur := &corev1.Pod{}
				if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: name, Namespace: nn.Namespace}, cur); err == nil {
					if len(cur.Finalizers) > 0 {
						patch := client.MergeFrom(cur.DeepCopy())
						cur.Finalizers = nil
						_ = k8sClient.Patch(context.Background(), cur, patch)
					}
					_ = k8sClient.Delete(context.Background(), cur)
				}
			})
			return p
		}

		servingLabels := map[string]string{labelApp: nn.Name, labelAppID: appIDOrName(app), labelRevision: rev}
		createPod("rollout-safe-serving-1", servingLabels, true, "")
		createPod("rollout-safe-serving-2", servingLabels, true, "")

		// Settle the initial deploy so the service reaches Running and
		// observeRelease populates obs.dep on subsequent rolling deploys.
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		dep.Status = appsv1.DeploymentStatus{
			ObservedGeneration: dep.Generation,
			Replicas:           2,
			UpdatedReplicas:    2,
			ReadyReplicas:      2,
			AvailableReplicas:  2,
		}
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		createPod("rollout-safe-predeploy", map[string]string{labelApp: nn.Name, "app.bex.co/component": "pre-deploy"}, true, "")
		createPod("rollout-safe-unready", servingLabels, false, "")
		termPod := createPod("rollout-safe-terminating", servingLabels, true, "test.bex.co/hold-drain")
		Expect(k8sClient.Delete(ctx, termPod)).To(Succeed())
		podsCreated.Store(true)

		By("during an active rolling deploy (surging), metrics are not read and replicas hold at 2")
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		dep.Status = appsv1.DeploymentStatus{
			ObservedGeneration: dep.Generation,
			Replicas:           3,
			UpdatedReplicas:    1,
			ReadyReplicas:      2,
			AvailableReplicas:  2,
		}
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
		spikeServing.Store(true)
		beforeReads := metricsReads.Load()
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(metricsReads.Load()).To(Equal(beforeReads))
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(2)))

		By("once settled, non-serving pod spikes are ignored and replicas hold at 2")
		spikeServing.Store(false)
		dep.Status = appsv1.DeploymentStatus{
			ObservedGeneration: dep.Generation,
			Replicas:           2,
			UpdatedReplicas:    2,
			ReadyReplicas:      2,
			AvailableReplicas:  2,
		}
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(metricsReads.Load()).To(BeNumerically(">", beforeReads))
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(2)))

		By("when the Ready serving pods themselves spike, the autoscaler scales up to 4")
		spikeServing.Store(true)
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(4)))
	})

	// w6/m794 through the real reconcile loop: policy bounds take effect on the
	// next reconcile (bypassing the scale-down window, metrics outages, and
	// out-of-bounds active transitions), and an unschedulable scale-up past
	// autoscaleTransitionTimeout ends and recovers so low load scales down.
	It("enforces edited bounds immediately and recovers a stalled scale-up transition (w6/m794)", func() {
		limit, _ := tierLimits("starter")
		var metricsErr atomic.Bool
		var lowLoad atomic.Bool
		reader := func(context.Context, string, string) ([]PodUsage, error) {
			if metricsErr.Load() {
				return nil, errors.New("metrics-server unavailable")
			}
			cpu := limit * 0.25 // steady
			if lowLoad.Load() {
				cpu = limit * 0.05 // scale down to min
			}
			return []PodUsage{
				{Pod: "bounds-p1", CPUCores: cpu},
				{Pod: "bounds-p2", CPUCores: cpu},
				{Pod: "bounds-p3", CPUCores: cpu},
				{Pod: "bounds-p4", CPUCores: cpu},
			}, nil
		}

		nn := types.NamespacedName{Name: "autoscale-bounds-recovery", Namespace: "default"}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: nn.Name, Namespace: nn.Namespace,
				Annotations: map[string]string{
					annotAutoscaleReplicas:    "4",
					annotAutoscaleScaleDown:   time.Now().Add(-time.Minute).UTC().Format(time.RFC3339),
					annotAutoscaleScaleDownTo: "3",
				},
			},
			Spec: appv1alpha1.AppSpec{
				Image: "nginx:1", Port: 3000, Replicas: 4, Tier: "starter",
				Autoscaling: &appv1alpha1.AutoscalingSpec{
					Enabled: true, MinReplicas: 1, MaxReplicas: 6, TargetCPUPercent: new(int32(50)),
				},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), app) })

		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, MetricsReader: reader,
		}
		reconcile := func() {
			_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
		reconcile()
		reconcile()

		dep := &appsv1.Deployment{}
		setDepStatus := func(replicas, updated, ready, avail int32) {
			Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
			dep.Status = appsv1.DeploymentStatus{
				ObservedGeneration: dep.Generation,
				Replicas:           replicas,
				UpdatedReplicas:    updated,
				ReadyReplicas:      ready,
				AvailableReplicas:  avail,
			}
			Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
		}
		setDepStatus(4, 4, 4, 4)
		reconcile()

		By("lowering maxInstances below current scales down immediately despite an unelapsed window")
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Spec.Autoscaling.MaxReplicas = 2
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcile()

		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(2)))
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(scaleDownPending(app)).To(BeFalse())
		Expect(app.Status.Autoscaling).NotTo(BeNil())
		Expect(app.Status.Autoscaling.State).To(Equal(appv1alpha1.AutoscalingTransitionStarted))
		Expect(app.Status.Autoscaling.FromReplicas).To(Equal(int32(4)))
		Expect(app.Status.Autoscaling.ToReplicas).To(Equal(int32(2)))

		// Complete 4→2 transition.
		setDepStatus(2, 2, 2, 2)
		reconcile()
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Autoscaling.State).To(Equal(appv1alpha1.AutoscalingTransitionEnded))

		By("raising minInstances above current scales up immediately even when metrics fail")
		metricsErr.Store(true)
		app.Spec.Autoscaling.MinReplicas = 4
		app.Spec.Autoscaling.MaxReplicas = 6
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcile()

		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(4)))
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Autoscaling.State).To(Equal(appv1alpha1.AutoscalingTransitionStarted))
		Expect(app.Status.Autoscaling.FromReplicas).To(Equal(int32(2)))
		Expect(app.Status.Autoscaling.ToReplicas).To(Equal(int32(4)))

		By("lowering maxInstances mid-transition supersedes the Started target immediately")
		app.Spec.Autoscaling.MinReplicas = 1
		app.Spec.Autoscaling.MaxReplicas = 3
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcile()

		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(3)))
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Autoscaling.State).To(Equal(appv1alpha1.AutoscalingTransitionStarted))
		Expect(app.Status.Autoscaling.FromReplicas).To(Equal(int32(4)))
		Expect(app.Status.Autoscaling.ToReplicas).To(Equal(int32(3)))

		By("a stalled unschedulable scale-up past autoscaleTransitionTimeout ends, falls back to ready replicas, and scales down on low load")
		metricsErr.Store(false)
		lowLoad.Store(true)
		app.Spec.Autoscaling.MinReplicas = 1
		app.Spec.Autoscaling.MaxReplicas = 6
		app.Annotations[annotAutoscaleReplicas] = "5"
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "stalled-3-5", FromReplicas: 3, ToReplicas: 5,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().Add(-autoscaleTransitionTimeout - time.Minute).UTC().Format(time.RFC3339Nano),
		}
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		// 4 pods Ready, 5th pod Pending/unschedulable.
		setDepStatus(5, 5, 4, 4)

		reconcile()
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(4)))
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Autoscaling.TransitionID).To(Equal("stalled-3-5"))
		Expect(app.Status.Autoscaling.State).To(Equal(appv1alpha1.AutoscalingTransitionEnded))
		Expect(app.Status.Autoscaling.FinishedAt).NotTo(BeEmpty())

		// Deployment settles at 4 ready pods; next reconcile stamps scale-down window.
		setDepStatus(4, 4, 4, 4)
		reconcile()
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(scaleDownPending(app)).To(BeTrue())

		// Fast-forward scale-down window; Deployment scales down to min=1.
		app.Annotations[annotAutoscaleScaleDown] = time.Now().Add(-scaleDownStabilizationWindow - time.Minute).UTC().Format(time.RFC3339)
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcile()
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(1)))
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Autoscaling.State).To(Equal(appv1alpha1.AutoscalingTransitionStarted))
		Expect(app.Status.Autoscaling.FromReplicas).To(Equal(int32(4)))
		Expect(app.Status.Autoscaling.ToReplicas).To(Equal(int32(1)))
	})

	// w10/m802 through the real CRD and reconcile loop: App.status.runningReplicas
	// tracks the active Deployment's live ready pods (4 while spec.replicas = 1),
	// drops to 0 when suspended, and stays nil for cron_job Apps.
	It("records live ready replicas on App.status.runningReplicas for autoscaled services (w10/m802)", func() {
		limit, _ := tierLimits("starter")
		var spike atomic.Bool
		reader := func(context.Context, string, string) ([]PodUsage, error) {
			if spike.Load() {
				// 1 pod at 4x the 50% target (200% of limit) scales 1 -> 4.
				return []PodUsage{{Pod: "rr-web-1", CPUCores: limit * 2}}, nil
			}
			return []PodUsage{{Pod: "rr-web-1", CPUCores: limit * 0.25}}, nil
		}
		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, MetricsReader: reader,
		}

		nn := types.NamespacedName{Name: "running-replicas-web", Namespace: "default"}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeWebService, Image: "nginx:1", Port: 3000, Replicas: 1, Tier: "starter",
				Autoscaling: &appv1alpha1.AutoscalingSpec{
					Enabled: true, MinReplicas: 1, MaxReplicas: 6, TargetCPUPercent: new(int32(50)),
				},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), app) })

		_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		rev := dep.Spec.Template.Labels[labelRevision]
		servingLabels := map[string]string{labelApp: nn.Name, labelAppID: appIDOrName(app), labelRevision: rev}
		createReadyPod := func(name string) {
			p := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace, Labels: servingLabels},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "nginx:1"}}},
			}
			Expect(k8sClient.Create(ctx, p)).To(Succeed())
			p.Status = corev1.PodStatus{
				Phase:      corev1.PodRunning,
				Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}},
			}
			Expect(k8sClient.Status().Update(ctx, p)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), p) })
		}

		createReadyPod("rr-web-1")
		dep.Status = appsv1.DeploymentStatus{
			ObservedGeneration: dep.Generation, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1,
		}
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		current := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, nn, current)).To(Succeed())
		Expect(current.Status.RunningReplicas).NotTo(BeNil())
		Expect(*current.Status.RunningReplicas).To(Equal(int32(1)))

		By("autoscaling scales Deployment to 4 and stamps status.runningReplicas = 4 while spec.replicas stays 1")
		spike.Store(true)
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(4)))

		createReadyPod("rr-web-2")
		createReadyPod("rr-web-3")
		createReadyPod("rr-web-4")
		dep.Status = appsv1.DeploymentStatus{
			ObservedGeneration: dep.Generation, Replicas: 4, UpdatedReplicas: 4, ReadyReplicas: 4, AvailableReplicas: 4,
		}
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		Expect(k8sClient.Get(ctx, nn, current)).To(Succeed())
		Expect(current.Spec.Replicas).To(Equal(int32(1)))
		Expect(current.Status.RunningReplicas).NotTo(BeNil())
		Expect(*current.Status.RunningReplicas).To(Equal(int32(4)))

		By("suspending the service sets status.runningReplicas to 0")
		current.Spec.Suspended = true
		Expect(k8sClient.Update(ctx, current)).To(Succeed())
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, nn, current)).To(Succeed())
		Expect(current.Status.RunningReplicas).NotTo(BeNil())
		Expect(*current.Status.RunningReplicas).To(Equal(int32(0)))

		By("a cron_job leaves status.runningReplicas nil")
		cronNN := types.NamespacedName{Name: "running-replicas-cron", Namespace: "default"}
		cron := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: cronNN.Name, Namespace: cronNN.Namespace},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeCronJob, Image: "busybox:1", Schedule: "0 * * * *", Command: "echo ok",
			},
		}
		Expect(k8sClient.Create(ctx, cron)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), cron) })
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: cronNN})
		Expect(err).NotTo(HaveOccurred())
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: cronNN})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, cronNN, cron)).To(Succeed())
		Expect(cron.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(cron.Status.RunningReplicas).To(BeNil())
	})
})
