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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/877: a failed publish closes its deploy, so it is final. The publish path
// asked only whether the release was active, so once the failed Job's TTL
// removed it, the next pass created the Job again and could put the files live
// under a deploy that reads failed.
var _ = Describe("A static site's failed publish (w4/877)", func() {
	const ns = "default"
	var (
		name string
		r    *AppReconciler
	)
	nn := func() types.NamespacedName { return types.NamespacedName{Name: name, Namespace: ns} }
	get := func() *appv1alpha1.App {
		GinkgoHelper()
		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, nn(), app)).To(Succeed())
		return app
	}
	reconcileN := func(n int) {
		for range n {
			_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn()})
		}
	}
	publishJob := func(rev string) (*batchv1.Job, error) {
		job := &batchv1.Job{}
		return job, k8sClient.Get(ctx, types.NamespacedName{Name: publish.JobName(name, rev), Namespace: ns}, job)
	}
	completePublish := func() {
		GinkgoHelper()
		job, err := publishJob(releaseRevision(get()))
		Expect(err).NotTo(HaveOccurred())
		completeEnvtestJob(job, metav1.Now())
	}
	// failPublishJob fails the current release's Job with step's own exit, and
	// removes the Job and its pod as the Job's TTL does.
	failPublishJob := func(step string, exitCode int32, said string) (rev string) {
		GinkgoHelper()
		rev = releaseRevision(get())
		job, err := publishJob(rev)
		Expect(err).NotTo(HaveOccurred())
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: job.Name + "-abcde", Namespace: ns, Labels: map[string]string{"job-name": job.Name}},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "upload", Image: "x"}}},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		pod.Status.InitContainerStatuses = []corev1.ContainerStatus{{
			Name:  step,
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: exitCode, Message: said + "\n"}},
		}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		now := metav1.Now()
		job.Status.StartTime = &now
		job.Status.Conditions = append(job.Status.Conditions,
			batchv1.JobCondition{Type: batchv1.JobFailureTarget, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded"},
			batchv1.JobCondition{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded"})
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
		reconcileN(1)
		Expect(k8sClient.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
		Expect(k8sClient.Delete(ctx, pod, client.GracePeriodSeconds(0))).To(Succeed())
		return rev
	}
	expectNoJob := func(rev string) {
		GinkgoHelper()
		_, err := publishJob(rev)
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "a release that failed to publish must not run its publish again: %v", err)
	}
	// save edits the spec; deploy also stamps the release generation as
	// bex-api's deploy verbs do.
	save := func(deploy bool, mutate func(*appv1alpha1.App)) {
		GinkgoHelper()
		app := get()
		mutate(app)
		if deploy {
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(app.Generation+1, 10))
		}
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
	}
	allowList := func() []any {
		GinkgoHelper()
		o := &unstructured.Unstructured{}
		o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name + "-ip-allow", Namespace: ns}, o)).To(Succeed())
		ranges, _, _ := unstructured.NestedSlice(o.Object, "spec", "ipAllowList", "sourceRange")
		return ranges
	}
	ready := func() *metav1.Condition {
		return meta.FindStatusCondition(get().Status.Conditions, appv1alpha1.ConditionReady)
	}
	// verdict is the failure recorded for the current release, which bex-api
	// closes the deploy from.
	verdict := func(conditionType string) *metav1.Condition {
		GinkgoHelper()
		app := get()
		c := meta.FindStatusCondition(app.Status.Conditions, conditionType)
		Expect(c).NotTo(BeNil(), "status: %+v", app.Status)
		Expect(c.Status).To(Equal(metav1.ConditionFalse))
		Expect(c.ObservedGeneration).To(Equal(releaseGeneration(app)))
		return c
	}
	addCredential := func() {
		GinkgoHelper()
		credential := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "static-s3", Namespace: ns},
			Data:       map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("a"), "AWS_SECRET_ACCESS_KEY": []byte("s")},
		}
		Expect(k8sClient.Create(ctx, credential)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, credential) })
	}
	create := func(siteName string, mutate func(*appv1alpha1.AppSpec)) {
		GinkgoHelper()
		name = siteName
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/bex-canary-static", PublishPath: "out", Expose: true,
			},
		}
		mutate(&app.Spec)
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, app) })
	}
	direct := func(*appv1alpha1.AppSpec) {}
	built := func(spec *appv1alpha1.AppSpec) { spec.BuildCommand = "mkdir -p out && cp index.html out/" }

	BeforeEach(func() {
		r = &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			Mode: ModeKubernetes, Registry: "zot.test:5000", BuildNamespace: ns,
			BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			StaticStore:         publish.Store{Bucket: "bex-static", Endpoint: "https://s3.example.com", Secret: "static-s3"},
			StaticServerService: "bex-static-server", StaticServerPort: 8080,
		}
	})

	// expectNextDeployPublishes: only a new release opens the gate again.
	expectNextDeployPublishes := func(build bool) {
		GinkgoHelper()
		save(true, func(a *appv1alpha1.App) { a.Spec.RestartedAt = "2026-12-26T12:00:00Z" })
		reconcileN(2)
		if build {
			completeBuildJob(name, releaseBuildRevision(get()))
			reconcileN(2)
		}
		completePublish()
		reconcileN(2)
		app := get()
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.ActiveRevision).To(Equal(releaseRevision(app)))
	}

	DescribeTable("ends a first deploy",
		func(site string, source func(*appv1alpha1.AppSpec), step string, exitCode int32, conditionType, reason string) {
			addCredential()
			create(site, source)
			reconcileN(3)
			build := step == "extract"
			if build {
				completeBuildJob(name, "gen-1")
				reconcileN(2)
			}

			const said = "what the step said"
			rev := failPublishJob(step, exitCode, said)
			reconcileN(3)
			expectNoJob(rev)
			failure := verdict(conditionType)
			Expect(failure.Reason).To(Equal(reason))
			Expect(failure.Message).To(ContainSubstring(said))
			Expect(get().Status.Phase).To(Equal(appv1alpha1.PhaseFailed))

			By("keeping it so while an operational change moves the App's generation")
			save(false, func(a *appv1alpha1.App) {
				a.Spec.IPAllowListEntries = []appv1alpha1.IPAllowEntry{{CIDR: "198.51.100.0/24"}}
			})
			reconcileN(2)
			expectNoJob(rev)
			Expect(ready().Reason).To(Equal(reason))
			Expect(ready().Message).To(Equal(failure.Message))
			Expect(ready().ObservedGeneration).To(Equal(get().Generation))

			expectNextDeployPublishes(build)
		},
		Entry("whose upload failed", "site-final-first", direct, "clone", int32(1), appv1alpha1.ConditionRollout, reasonPublishFailed),
		Entry("whose own source failed", "site-final-source", direct, "clone", int32(66), appv1alpha1.ConditionBuild, appv1alpha1.ReasonBuildFailedUserError),
		Entry("whose image extraction failed", "site-final-extract", built, "extract", int32(1), appv1alpha1.ConditionRollout, reasonPublishFailed),
	)

	DescribeTable("over a served release leaves that release following the App",
		func(site string, exitCode int32, conditionType, stopped string) {
			addCredential()
			create(site, direct)
			reconcileN(3)
			completePublish()
			reconcileN(2)
			served := get().Status.ActiveRevision
			Expect(served).To(Equal("rev-1"))

			save(true, func(a *appv1alpha1.App) { a.Spec.RestartedAt = "2026-12-26T11:00:00Z" })
			reconcileN(2)
			rev := failPublishJob("clone", exitCode, "what the step said")
			reconcileN(3)
			expectNoJob(rev)
			message := verdict(conditionType).Message
			Expect(ready().Reason).To(Equal(reasonPriorReleaseServing))
			Expect(ready().Message).To(ContainSubstring(stopped))

			By("following an IP rule, a suspension and a resume")
			save(false, func(a *appv1alpha1.App) {
				a.Spec.IPAllowListEntries = []appv1alpha1.IPAllowEntry{{CIDR: "198.51.100.0/24"}}
			})
			reconcileN(1)
			Expect(allowList()).To(Equal([]any{"198.51.100.0/24"}))
			save(false, func(a *appv1alpha1.App) { a.Spec.Suspended = true })
			reconcileN(1)
			Expect(get().Status.Phase).To(Equal(appv1alpha1.PhaseHibernated))
			Expect(ready().Reason).To(Equal(reasonSuspended))
			save(false, func(a *appv1alpha1.App) { a.Spec.Suspended = false })
			reconcileN(1)
			Expect(get().Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
			Expect(get().Status.ActiveRevision).To(Equal(served))
			Expect(verdict(conditionType).Message).To(Equal(message))
			expectNoJob(rev)

			expectNextDeployPublishes(false)
		},
		Entry("when the upload failed", "site-final-served", int32(1), appv1alpha1.ConditionRollout, "the latest publish failed"),
		Entry("when the site's own source failed", "site-final-served-source", int32(66), appv1alpha1.ConditionBuild, "the latest build failed"),
	)

	DescribeTable("that could not start stays open and recovers by itself",
		func(site string, served bool) {
			create(site, direct)
			if served {
				app := get()
				app.Status.ActiveRevision, app.Status.StaticPrefix = "rev-0", name+"/rev-0/"
				app.Status.Phase = appv1alpha1.PhaseRunning
				Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
			}
			reconcileN(4)
			rev := releaseRevision(get())
			expectNoJob(rev)
			Expect(get().Status.Phase).To(Equal(appv1alpha1.PhaseDeploying), "Failed would close the deploy the retry goes on with")
			Expect(ready().Reason).To(Equal(appv1alpha1.ReasonPublishBlocked))
			Expect(ready().Message).To(ContainSubstring("static-s3"))
			Expect(failedPublish(get())).To(BeNil())
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn()})
			Expect(err).To(HaveOccurred(), "the controller retries what it is told failed")

			addCredential()
			reconcileN(1)
			Expect(ready().Reason).NotTo(Equal(appv1alpha1.ReasonPublishBlocked))
			completePublish()
			reconcileN(2)
			Expect(get().Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
			Expect(get().Status.ActiveRevision).To(Equal(rev))
		},
		Entry("on a first deploy", "site-blocked-first", false),
		Entry("over a served release", "site-blocked-served", true),
	)
})
