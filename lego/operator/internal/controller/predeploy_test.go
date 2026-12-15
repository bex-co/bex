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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// networkPolicyGets records the key of every NetworkPolicy read through it.
type networkPolicyGets struct {
	client.Client
	keys []types.NamespacedName
}

func (c *networkPolicyGets) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if _, ok := obj.(*networkingv1.NetworkPolicy); ok {
		c.keys = append(c.keys, key)
	}
	return c.Client.Get(ctx, key, obj, opts...)
}

// The pre-deploy gate (w1/m33): spec.preDeployCommand runs as a Job against the
// new revision's image and the rollout waits on it. envtest has no kubelet, so
// the Job never runs on its own — the specs drive its terminal condition by
// hand to exercise the success and failure branches, matching the build
// completion specs.
var _ = Describe("Pre-deploy gate (kubernetes runtime)", func() {
	ctx := context.Background()

	var r *AppReconciler
	BeforeEach(func() {
		r = &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes}
	})

	reconcile1 := func(nn types.NamespacedName) {
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
	}
	getApp := func(nn types.NamespacedName) *appv1alpha1.App {
		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		return app
	}
	getDep := func(nn types.NamespacedName) (*appsv1.Deployment, error) {
		dep := &appsv1.Deployment{}
		err := k8sClient.Get(ctx, nn, dep)
		return dep, err
	}
	// completeJob / failJob drive a pre-deploy Job to a terminal condition,
	// standing in for the pod outcome envtest can't produce. The companion
	// conditions (SuccessCriteriaMet / FailureTarget) and the completionTime rule
	// are what the apiserver's Job status validation requires.
	completeJob := func(nn types.NamespacedName) {
		job := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, nn, job)).To(Succeed())
		now := metav1.Now()
		job.Status.StartTime = &now
		job.Status.CompletionTime = &now
		job.Status.Conditions = []batchv1.JobCondition{
			{Type: batchv1.JobSuccessCriteriaMet, Status: corev1.ConditionTrue},
			{Type: batchv1.JobComplete, Status: corev1.ConditionTrue},
		}
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
	}
	failJob := func(nn types.NamespacedName, msg string) {
		job := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, nn, job)).To(Succeed())
		now := metav1.Now()
		job.Status.StartTime = &now
		job.Status.Conditions = []batchv1.JobCondition{
			{Type: batchv1.JobFailureTarget, Status: corev1.ConditionTrue, Reason: "Test", Message: msg},
			{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "Test", Message: msg},
		}
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
	}

	Context("when spec.preDeployCommand is set", func() {
		const name = "predeploy-app"
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		jobNN := types.NamespacedName{Name: predeploy.JobName(name, "gen-1"), Namespace: "default"}

		AfterEach(func() {
			if app := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, app) == nil {
				Expect(k8sClient.Delete(ctx, app)).To(Succeed())
				reconcile1(nn) // release the finalizer
			}
			_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: jobNN.Name, Namespace: "default"}})
		})

		It("gates the rollout on the Job, then deploys once it succeeds", func() {
			By("creating a prebuilt-image App with a pre-deploy command")
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Image: "traefik/whoami", Port: 3000,
					PreDeployCommand: "echo migrating",
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())

			By("reconciling: the pre-deploy Job is created and the Deployment is withheld")
			reconcile1(nn) // finalizer
			reconcile1(nn) // pre-deploy gate
			job := &batchv1.Job{}
			Expect(k8sClient.Get(ctx, jobNN, job)).To(Succeed())
			Expect(job.Spec.Template.Spec.Containers[0].Image).To(Equal("traefik/whoami"))
			Expect(job.Spec.Template.Spec.Containers[0].Command).To(Equal([]string{"echo", "migrating"}))
			_, err := getDep(nn)
			Expect(errors.IsNotFound(err)).To(BeTrue(), "Deployment must not roll until pre-deploy succeeds")
			Expect(getApp(nn).Status.PreDeploy.Status).To(Equal(appv1alpha1.PreDeployRunning))

			By("the Job succeeding: the Deployment now rolls to the image")
			completeJob(jobNN)
			reconcile1(nn)
			dep, err := getDep(nn)
			Expect(err).NotTo(HaveOccurred())
			Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("traefik/whoami"))
			got := getApp(nn)
			Expect(got.Status.PreDeploy.Status).To(Equal(appv1alpha1.PreDeploySucceeded))
			Expect(got.Status.PreDeploy.FinishedAt).NotTo(BeEmpty())
		})
	})

	Context("when a pre-deploy fails after a prior revision is live", func() {
		const name = "predeploy-fail-app"
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		job2NN := types.NamespacedName{Name: predeploy.JobName(name, "gen-2"), Namespace: "default"}

		AfterEach(func() {
			if app := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, app) == nil {
				Expect(k8sClient.Delete(ctx, app)).To(Succeed())
				reconcile1(nn)
			}
			_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: job2NN.Name, Namespace: "default"}})
		})

		It("fails the deploy and leaves the previous revision serving", func() {
			By("deploying revision 1 with no pre-deploy step")
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Image: "traefik/whoami:v1", Port: 3000},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			reconcile1(nn) // finalizer
			reconcile1(nn) // rollout
			dep, err := getDep(nn)
			Expect(err).NotTo(HaveOccurred())
			Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("traefik/whoami:v1"))

			By("revision 1 becoming ready and serving (envtest has no kubelet)")
			dep.Status.ObservedGeneration = dep.Generation
			dep.Status.Replicas = 1
			dep.Status.UpdatedReplicas = 1
			dep.Status.ReadyReplicas = 1
			dep.Status.AvailableReplicas = 1
			Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
			v1Pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: name + "-v1", Namespace: "default", Labels: dep.Spec.Template.Labels},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "traefik/whoami:v1"}}},
			}
			Expect(k8sClient.Create(ctx, v1Pod)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), v1Pod) })
			v1Pod.Status.Phase = corev1.PodRunning
			v1Pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
			Expect(k8sClient.Status().Update(ctx, v1Pod)).To(Succeed())
			reconcile1(nn)
			Expect(getApp(nn).Status.ActiveRevision).NotTo(BeEmpty(), "revision 1 must be the serving release")

			By("updating to revision 2: a new image plus a pre-deploy command")
			app = getApp(nn)
			app.Spec.Image = "traefik/whoami:v2"
			app.Spec.PreDeployCommand = "exit 1"
			Expect(k8sClient.Update(ctx, app)).To(Succeed())

			By("reconciling: the Deployment still runs v1 while the migration is pending")
			reconcile1(nn)
			dep, err = getDep(nn)
			Expect(err).NotTo(HaveOccurred())
			Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("traefik/whoami:v1"))

			By("the migration exiting 1: the deploy fails and v1 keeps serving")
			// envtest has no kubelet: stand in for the Job's pod and its exit.
			job2 := &batchv1.Job{}
			Expect(k8sClient.Get(ctx, job2NN, job2)).To(Succeed())
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name: job2NN.Name + "-x7k2p", Namespace: "default",
					Labels: map[string]string{batchv1.ControllerUidLabel: string(job2.UID)},
				},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers:    []corev1.Container{{Name: "predeploy", Image: "traefik/whoami:v2"}},
				},
			}
			Expect(k8sClient.Create(ctx, pod)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(ctx, pod) })
			pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
				Name: "predeploy", Image: "traefik/whoami:v2",
				State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, Reason: "Error"}},
			}}
			Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
			failJob(job2NN, "Job has reached the specified backoff limit")
			_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).To(HaveOccurred()) // a failed migration surfaces as a reconcile error
			dep, derr := getDep(nn)
			Expect(derr).NotTo(HaveOccurred())
			Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("traefik/whoami:v1"),
				"the previous revision must stay live on a pre-deploy failure")
			got := getApp(nn)
			// w1/m149: the step runs before the rollout, so v1 never stopped
			// serving and the phase keeps describing it (w6/m124's rule for builds).
			Expect(got.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
			Expect(got.Status.PreDeploy.Status).To(Equal(appv1alpha1.PreDeployFailed))
			Expect(got.Status.PreDeploy.Message).To(Equal("The pre-deploy command exited with code 1; check the pre-deploy logs"))

			By("re-reconciling the terminal step: quiet, still Running, same verdict")
			_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
			got = getApp(nn)
			Expect(got.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
			Expect(got.Status.PreDeploy.Message).To(Equal("The pre-deploy command exited with code 1; check the pre-deploy logs"))
		})
	})

	Context("when BEX_BUILD_NAMESPACE is set", func() {
		const name = "predeploy-colocated-app"
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		jobNN := types.NamespacedName{Name: predeploy.JobName(name, "gen-1"), Namespace: "default"}

		AfterEach(func() {
			if app := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, app) == nil {
				Expect(k8sClient.Delete(ctx, app)).To(Succeed())
				reconcile1(nn) // release the finalizer
			}
			// Background: the default orphan propagation leaves a finalizer that
			// only the garbage collector, absent in envtest, removes, and the next
			// spec here would meet this Job as another App lifetime's.
			_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: jobNN.Name, Namespace: "default"}},
				client.PropagationPolicy(metav1.DeletePropagationBackground))
		})

		It("reads no execution-egress policy from the build namespace on any pass (w22/m1132)", func() {
			// The per-App execution-egress grant left the build namespace with
			// the pre-deploy Job (ADR043 D8). Every pass then still swept for it,
			// and on production that was 1.46 GETs a second, every one a 404.
			r.BuildNamespace = "bex-build"
			reads := &networkPolicyGets{Client: k8sClient}
			r.BuildClient = reads
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Image: "traefik/whoami", Port: 3000,
					PreDeployCommand: "echo migrating",
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())

			By("gating a release on its pre-deploy Job, rolling it, and passing again")
			reconcile1(nn) // finalizer
			reconcile1(nn) // pre-deploy gate
			completeJob(jobNN)
			reconcile1(nn) // rollout
			reconcile1(nn) // steady pass
			Expect(getApp(nn).Status.PreDeploy.Status).To(Equal(appv1alpha1.PreDeploySucceeded))

			By("removing the command, so the next release has no pre-deploy step")
			app = getApp(nn)
			app.Spec.PreDeployCommand = ""
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			reconcile1(nn)
			reconcile1(nn)

			Expect(reads.keys).NotTo(ContainElement(types.NamespacedName{
				Name: build.JobName(name, "execution-egress"), Namespace: "bex-build",
			}))
		})

		It("still runs the Job in the App's own namespace (ADR043 D8)", func() {
			// A build namespace no longer routes the pre-deploy step: a Job in the
			// shared build namespace cannot reach the workspace's managed Postgres
			// through the tenant default-deny, so the migration's connections timed
			// out there. The Job runs beside the App instead — no secret mirroring,
			// no cross-namespace egress exception.
			r.BuildNamespace = "bex-build"
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Image: "traefik/whoami", Port: 3000,
					PreDeployCommand: "echo migrating",
					EnvFromSecret:    "predeploy-colocated-env",
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())

			reconcile1(nn) // finalizer
			reconcile1(nn) // pre-deploy gate
			job := &batchv1.Job{}
			Expect(k8sClient.Get(ctx, jobNN, job)).To(Succeed(), "the Job must be co-located with the App")
			err := k8sClient.Get(ctx, types.NamespacedName{Name: jobNN.Name, Namespace: "bex-build"}, &batchv1.Job{})
			Expect(errors.IsNotFound(err)).To(BeTrue(), "no pre-deploy Job may be created in the build namespace")

			By("not mirroring the referenced env Secret into the build namespace")
			err = k8sClient.Get(ctx, types.NamespacedName{Name: "predeploy-colocated-env", Namespace: "bex-build"}, &corev1.Secret{})
			Expect(errors.IsNotFound(err)).To(BeTrue())

			By("not creating the cross-namespace execution egress exception")
			err = k8sClient.Get(ctx, types.NamespacedName{
				Name: build.JobName(name, "execution-egress"), Namespace: "bex-build",
			}, &networkingv1.NetworkPolicy{})
			Expect(errors.IsNotFound(err)).To(BeTrue())
		})
	})

	Context("when spec.preDeployCommand is unset", func() {
		const name = "no-predeploy-app"
		nn := types.NamespacedName{Name: name, Namespace: "default"}

		AfterEach(func() {
			if app := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, app) == nil {
				Expect(k8sClient.Delete(ctx, app)).To(Succeed())
				reconcile1(nn)
			}
		})

		It("rolls the Deployment immediately with no pre-deploy Job", func() {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Image: "traefik/whoami", Port: 3000},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			reconcile1(nn) // finalizer
			reconcile1(nn) // rollout
			dep, err := getDep(nn)
			Expect(err).NotTo(HaveOccurred())
			Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("traefik/whoami"))
			Expect(getApp(nn).Status.PreDeploy).To(BeNil())
			// No pre-deploy Job exists for an unset command.
			job := &batchv1.Job{}
			err = k8sClient.Get(ctx, types.NamespacedName{Name: predeploy.JobName(name, "gen-1"), Namespace: "default"}, job)
			Expect(errors.IsNotFound(err)).To(BeTrue())
		})
	})
})
