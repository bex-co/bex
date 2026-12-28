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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var _ = Describe("reconciling a static_site App", func() {
	const ns = "default"

	// A reconciler with the static-site plane configured.
	staticReconciler := func() *AppReconciler {
		return &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			StaticStore: publish.Store{
				Bucket: "bex-static", Endpoint: "https://s3.example.com", Secret: "static-s3",
			},
			StaticServerService: "bex-static-server", StaticServerPort: 8080,
		}
	}

	reconcileN := func(r *AppReconciler, nn types.NamespacedName) {
		for range 3 {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
	}

	// reconcileFailing drives the reconcile for an invalid spec: the finalizer pass
	// requeues cleanly, then the reconcile that reaches the static-site path calls
	// r.fail — which sets Phase=Failed and returns the error (so controller-runtime
	// requeues). We tolerate that error and assert on the recorded phase instead.
	reconcileFailing := func(r *AppReconciler, nn types.NamespacedName) {
		for range 3 {
			_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		}
	}

	It("serves from the static-server without a Deployment/Service", func() {
		const name = "site-serve"
		nn := types.NamespacedName{Name: name, Namespace: ns}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Type:        appv1alpha1.TypeStaticSite,
				Repo:        "https://github.com/bex-co/site", // no build inputs => direct publish (w9/010)
				PublishPath: "dist",
				Expose:      true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())

		// Pre-mark this generation as already published so the reconcile skips the
		// publish Job (which can't complete under envtest — no kubelet) and takes
		// the serving path.
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Status.ActiveRevision = revFor(app)
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())

		reconcileN(staticReconciler(), nn)

		By("creating no Deployment and no Service for the served content")
		var dep appsv1.Deployment
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, nn, &dep))).To(BeTrue())

		By("routing the host Ingress at the shared static-server")
		var ing networkingv1.Ingress
		Expect(k8sClient.Get(ctx, nn, &ing)).To(Succeed())
		Expect(ing.Spec.Rules).To(HaveLen(1))
		Expect(ing.Spec.Rules[0].Host).To(Equal(name + ".onbex.co"))
		backend := ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service
		aliasName := staticServerAliasName(name)
		Expect(backend.Name).To(Equal(aliasName))
		Expect(backend.Port.Number).To(Equal(int32(8080)))
		var alias corev1.Service
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: aliasName, Namespace: ns}, &alias)).To(Succeed())
		Expect(alias.Spec.Type).To(Equal(corev1.ServiceTypeExternalName))
		Expect(alias.Spec.ExternalName).To(Equal("bex-static-server.bex-system.svc.cluster.local"))
		Expect(alias.Spec.Ports).To(HaveLen(1))
		Expect(alias.Spec.Ports[0].Name).To(Equal("http"))
		Expect(alias.Spec.Ports[0].Port).To(Equal(int32(8080)))
		Expect(alias.Labels).To(HaveKeyWithValue(labelApp, name))
		Expect(alias.Labels).To(HaveKeyWithValue(labelPlatformAliasPurpose, platformAliasStatic))
		Expect(alias.Labels).To(HaveKeyWithValue("app.kubernetes.io/managed-by", "bex-operator"))
		Expect(alias.OwnerReferences).To(HaveLen(1))
		Expect(alias.OwnerReferences[0].UID).To(Equal(app.UID))

		By("reporting Running with the served URL")
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.URL).To(Equal("https://" + name + ".onbex.co"))
		Expect(app.Status.StaticPrefix).To(BeEmpty())
	})

	It("keeps the host Ingress + certificate on the static-server when suspended (w3/m46)", func() {
		const name = "site-suspend"
		nn := types.NamespacedName{Name: name, Namespace: ns}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Type:        appv1alpha1.TypeStaticSite,
				Repo:        "https://github.com/bex-co/site",
				PublishPath: "dist",
				Expose:      true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Status.ActiveRevision = revFor(app)
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())

		By("serving while running")
		reconcileN(staticReconciler(), nn)
		var ing networkingv1.Ingress
		Expect(k8sClient.Get(ctx, nn, &ing)).To(Succeed())
		Expect(ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name).To(Equal(staticServerAliasName(name)))
		Expect(ing.Spec.TLS).NotTo(BeEmpty())

		By("suspending the site")
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Spec.Suspended = true
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcileN(staticReconciler(), nn)

		By("keeping the Ingress + TLS pointed at the static-server (not deleting it) so the managed cert survives")
		Expect(k8sClient.Get(ctx, nn, &ing)).To(Succeed())
		Expect(ing.Spec.Rules).To(HaveLen(1))
		Expect(ing.Spec.Rules[0].Host).To(Equal(name + ".onbex.co"))
		Expect(ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name).To(Equal(staticServerAliasName(name)))
		// The per-host TLS entry (cert-manager Certificate + Traefik-served cert)
		// is retained — the crux of the fix: a suspended site keeps its managed
		// cert instead of falling back to Traefik's default self-signed cert.
		Expect(ing.Spec.TLS).NotTo(BeEmpty())

		By("reporting Hibernated with the URL kept")
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseHibernated))
		Expect(app.Status.URL).To(Equal("https://" + name + ".onbex.co"))
	})

	// w4/160: with the activator configured, a suspended static site answers
	// through the same suspended responder as a suspended web service (a 503
	// that says "suspended"), not the static-server's "no static site for host"
	// 404. The host and certificate stay (w3/m46), and resume points the
	// Ingress back at the static-server.
	It("routes a suspended site to the activator's suspended responder, and back on resume (w4/160)", func() {
		const name = "site-suspend-activator"
		nn := types.NamespacedName{Name: name, Namespace: ns}
		withActivator := func() *AppReconciler {
			r := staticReconciler()
			r.ActivatorService = "bex-activator"
			r.ActivatorNamespace = "bex-system"
			r.ActivatorPort = 8888
			return r
		}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Type:        appv1alpha1.TypeStaticSite,
				Repo:        "https://github.com/bex-co/site",
				PublishPath: "dist",
				Expose:      true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Status.ActiveRevision = revFor(app)
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		reconcileN(withActivator(), nn)

		By("suspending the site")
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Spec.Suspended = true
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcileN(withActivator(), nn)

		var ing networkingv1.Ingress
		Expect(k8sClient.Get(ctx, nn, &ing)).To(Succeed())
		backend := ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service
		Expect(backend.Name).To(Equal(activatorAliasName(name)))
		Expect(backend.Port.Number).To(Equal(int32(8888)))
		Expect(ing.Spec.Rules[0].Host).To(Equal(name + ".onbex.co"))
		Expect(ing.Spec.TLS).NotTo(BeEmpty(), "the managed certificate is kept while suspended")
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseHibernated))
		Expect(app.Status.URL).To(Equal("https://"+name+".onbex.co"), "the activator finds the site by its URL")

		By("resuming the site")
		app.Spec.Suspended = false
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcileN(withActivator(), nn)
		Expect(k8sClient.Get(ctx, nn, &ing)).To(Succeed())
		Expect(ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name).To(Equal(staticServerAliasName(name)))
	})

	// w5/m773: a Resume brings a site back through a new deploy that is live
	// before the site serves again. The release it opened publishes while the
	// site still reads suspended: it is recorded as the active release, on
	// Hibernated, with the host still on the suspended answer, which is what
	// bex-api reads as the deploy going live before it lifts the suspension.
	It("publishes the release a Resume opened behind the suspended answer (w5/m773)", func() {
		const name = "site-resume-deploy"
		nn := types.NamespacedName{Name: name, Namespace: ns}
		withActivator := func() *AppReconciler {
			r := staticReconciler()
			r.ActivatorService = "bex-activator"
			r.ActivatorNamespace = "bex-system"
			r.ActivatorPort = 8888
			return r
		}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Type:        appv1alpha1.TypeStaticSite,
				Repo:        "https://github.com/bex-co/site",
				PublishPath: "dist",
				Expose:      true,
				Suspended:   true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Status.ActiveRevision = revFor(app)
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		reconcileN(withActivator(), nn)

		By("opening the resume's release, its publish done")
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Spec.PublishPath = "public"
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		release := fmt.Sprint(app.Generation)
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, release)
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationResumeReleaseGeneration, release)
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.ResumeRolling()).To(BeTrue())
		app.Status.ActiveRevision = revFor(app)
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		reconcileN(withActivator(), nn)

		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseHibernated))
		Expect(app.Status.ActiveRevision).To(Equal(revFor(app)))
		Expect(app.Status.ReleaseGeneration).To(Equal(app.Generation), "the resume's release is the one recorded")
		var ing networkingv1.Ingress
		Expect(k8sClient.Get(ctx, nn, &ing)).To(Succeed())
		Expect(ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name).To(Equal(activatorAliasName(name)),
			"the host keeps the suspended answer until the suspension lifts")

		By("serving it once bex-api lifts the suspension")
		app.Spec.Suspended = false
		delete(app.Annotations, appv1alpha1.AnnotationResumeReleaseGeneration)
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcileN(withActivator(), nn)
		Expect(k8sClient.Get(ctx, nn, &ing)).To(Succeed())
		Expect(ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name).To(Equal(staticServerAliasName(name)))
	})

	It("keeps an already-published labeled site on the empty/legacy prefix across reconcile", func() {
		const name = "site-upgrade-prefix"
		const ws = "tea-aaaaaaaaaaaaaaaaaaaa"
		// Canonical ADR043 placement: namespace == workspace (a labeled App in
		// the shared namespace is refused since codex-security 2026-08 F11).
		_ = k8sClient.Create(ctx, &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{Name: ws},
		}) // AlreadyExists is fine: two specs share this workspace id
		nn := types.NamespacedName{Name: name, Namespace: ws}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: ws,
				Labels: map[string]string{labelWorkspace: ws},
			},
			Spec: appv1alpha1.AppSpec{
				Type:        appv1alpha1.TypeStaticSite,
				Repo:        "https://github.com/bex-co/site",
				PublishPath: "dist",
				Expose:      true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Status.ActiveRevision = revFor(app)
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())

		reconcileN(staticReconciler(), nn)

		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.StaticPrefix).To(BeEmpty(),
			"inventing W/A/<rev>/ without a publish would serve an empty prefix")
	})

	It("direct-publishes a no-build static_site by cloning the repo (w9/010)", func() {
		const name = "site-direct"
		nn := types.NamespacedName{Name: name, Namespace: ns}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Type:        appv1alpha1.TypeStaticSite,
				Repo:        "https://github.com/bex-co/bex",
				RootDir:     "examples/static-site",
				PublishPath: ".",
				Expose:      true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		credential := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "static-s3", Namespace: ns},
			Data: map[string][]byte{
				"AWS_ACCESS_KEY_ID":     []byte("test-access"),
				"AWS_SECRET_ACCESS_KEY": []byte("test-secret"),
			},
		}
		Expect(k8sClient.Create(ctx, credential)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, credential) })

		// Round-13 #6: the reconcile no longer blocks inside publish — Ensure
		// dispatches the Job and returns RequeueAfter, so the Job is completed by
		// hand between two reconcile rounds (envtest has no kubelet to run it).
		done := make(chan struct{})
		go func() {
			defer GinkgoRecover()
			defer close(done)
			r := staticReconciler()
			for range 3 {
				_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			}
		}()

		By("dispatching a clone-mode publish Job and no build Job")
		var job batchv1.Job
		jobNN := types.NamespacedName{Name: "pub-" + name + "-rev-1", Namespace: ns}
		Eventually(func() error { return k8sClient.Get(ctx, jobNN, &job) }, "30s", "250ms").Should(Succeed())
		Eventually(done, "30s").Should(BeClosed())
		By("persisting the publish-dispatch marker deletion's purge decision reads (w2/076)")
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Annotations).To(HaveKeyWithValue(annotStaticPublishDispatched, string(app.UID)))
		Expect(job.Spec.Template.Spec.InitContainers).To(HaveLen(1))
		clone := job.Spec.Template.Spec.InitContainers[0]
		Expect(clone.Name).To(Equal("clone"))
		Expect(clone.Image).To(Equal(publish.DefaultGitImage))
		env := map[string]string{}
		for _, e := range clone.Env {
			env[e.Name] = e.Value
		}
		Expect(env["REPO"]).To(Equal("https://github.com/bex-co/bex"))
		Expect(env["SRC_DIR"]).To(Equal("examples/static-site"))
		var bld batchv1.Job
		Expect(apierrors.IsNotFound(
			k8sClient.Get(ctx, types.NamespacedName{Name: "bld-" + name + "-gen-1", Namespace: ns}, &bld),
		)).To(BeTrue())

		By("completing the publish Job by hand and reconciling again")
		now := metav1.Now()
		job.Status.StartTime = &now
		job.Status.CompletionTime = &now
		job.Status.Conditions = append(job.Status.Conditions,
			batchv1.JobCondition{Type: batchv1.JobSuccessCriteriaMet, Status: corev1.ConditionTrue},
			batchv1.JobCondition{Type: batchv1.JobComplete, Status: corev1.ConditionTrue},
		)
		Expect(k8sClient.Status().Update(ctx, &job)).To(Succeed())
		r := staticReconciler()
		_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})

		By("serving from the static-server with no image recorded")
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.ActiveRevision).To(Equal("rev-1"))
		Expect(app.Status.Image).To(BeEmpty())
		Expect(app.Status.StaticPrefix).To(Equal("site-direct/rev-1/"))
		var ing networkingv1.Ingress
		Expect(k8sClient.Get(ctx, nn, &ing)).To(Succeed())
		Expect(ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name).To(Equal(staticServerAliasName(name)))
	})

	// w6/038: a failed publish used to reach the user as "BackoffLimitExceeded:
	// Job has reached the specified backoff limit" — true and useless, with no
	// mention anywhere of the wrong Publish Directory that actually caused it.
	// This pins the whole seam: what the failing container recorded becomes the
	// App's own Ready-condition message, which is what bex-api stamps on the
	// deploy row's failureReason and the dashboard renders.
	It("explains a failed publish in the failing container's own words, not Kubernetes' backoff reason", func() {
		const name = "site-publish-failed"
		nn := types.NamespacedName{Name: name, Namespace: ns}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Type:        appv1alpha1.TypeStaticSite,
				Repo:        "https://github.com/bex-co/bex",
				PublishPath: "totally-nonexistent-output-dir-xyz",
				Expose:      true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		credential := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "static-s3", Namespace: ns},
			Data: map[string][]byte{
				"AWS_ACCESS_KEY_ID":     []byte("test-access"),
				"AWS_SECRET_ACCESS_KEY": []byte("test-secret"),
			},
		}
		Expect(k8sClient.Create(ctx, credential)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, credential) })

		done := make(chan struct{})
		go func() {
			defer GinkgoRecover()
			defer close(done)
			r := staticReconciler()
			for range 3 {
				_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			}
		}()
		var job batchv1.Job
		jobNN := types.NamespacedName{Name: "pub-" + name + "-rev-1", Namespace: ns}
		Eventually(func() error { return k8sClient.Get(ctx, jobNN, &job) }, "30s", "250ms").Should(Succeed())
		Eventually(done, "30s").Should(BeClosed())

		By("failing the Job the way Kubernetes does, with the container's own words on its pod")
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: job.Name + "-abcde", Namespace: ns,
				Labels: map[string]string{"job-name": job.Name},
			},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "upload", Image: "x"}}},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, pod) })
		pod.Status.InitContainerStatuses = []corev1.ContainerStatus{{
			Name: "clone",
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				ExitCode: 1,
				Message:  `the publish directory "totally-nonexistent-output-dir-xyz" does not exist in the repository at "HEAD"` + "\n",
			}},
		}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		now := metav1.Now()
		job.Status.StartTime = &now
		job.Status.Conditions = append(job.Status.Conditions,
			batchv1.JobCondition{Type: batchv1.JobFailureTarget, Status: corev1.ConditionTrue,
				Reason: "BackoffLimitExceeded", Message: "Job has reached the specified backoff limit"},
			batchv1.JobCondition{Type: batchv1.JobFailed, Status: corev1.ConditionTrue,
				Reason: "BackoffLimitExceeded", Message: "Job has reached the specified backoff limit"},
		)
		Expect(k8sClient.Status().Update(ctx, &job)).To(Succeed())

		r := staticReconciler()
		_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})

		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseFailed))
		cond := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
		Expect(cond).NotTo(BeNil())
		Expect(cond.Reason).To(Equal("PublishFailed"))
		Expect(cond.Message).To(ContainSubstring("totally-nonexistent-output-dir-xyz"),
			"the user must learn WHICH directory is missing")
		Expect(cond.Message).NotTo(ContainSubstring("BackoffLimitExceeded"),
			"Kubernetes' generic backoff reason must not be what the user is left with")
	})

	It("records a workspace-scoped staticPrefix after a completed labeled publish", func() {
		const name = "site-labeled-publish"
		const ws = "tea-aaaaaaaaaaaaaaaaaaaa"
		// Canonical ADR043 placement (see the site-upgrade-prefix spec above).
		_ = k8sClient.Create(ctx, &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{Name: ws},
		}) // AlreadyExists is fine: two specs share this workspace id
		nn := types.NamespacedName{Name: name, Namespace: ws}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: ws,
				Labels: map[string]string{labelWorkspace: ws},
			},
			Spec: appv1alpha1.AppSpec{
				Type:        appv1alpha1.TypeStaticSite,
				Repo:        "https://github.com/bex-co/bex",
				RootDir:     "examples/static-site",
				PublishPath: ".",
				Expose:      true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		credential := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "static-s3-labeled", Namespace: ws},
			Data: map[string][]byte{
				"AWS_ACCESS_KEY_ID":     []byte("test-access"),
				"AWS_SECRET_ACCESS_KEY": []byte("test-secret"),
			},
		}
		Expect(k8sClient.Create(ctx, credential)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, credential) })
		r := staticReconciler()
		r.StaticStore.Secret = "static-s3-labeled"

		done := make(chan struct{})
		go func() {
			defer GinkgoRecover()
			defer close(done)
			for range 3 {
				_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			}
		}()
		var job batchv1.Job
		jobNN := types.NamespacedName{Name: "pub-" + name + "-rev-1", Namespace: ws}
		Eventually(func() error { return k8sClient.Get(ctx, jobNN, &job) }, "30s", "250ms").Should(Succeed())
		Eventually(done, "30s").Should(BeClosed())
		now := metav1.Now()
		job.Status.StartTime = &now
		job.Status.CompletionTime = &now
		job.Status.Conditions = append(job.Status.Conditions,
			batchv1.JobCondition{Type: batchv1.JobSuccessCriteriaMet, Status: corev1.ConditionTrue},
			batchv1.JobCondition{Type: batchv1.JobComplete, Status: corev1.ConditionTrue},
		)
		Expect(k8sClient.Status().Update(ctx, &job)).To(Succeed())
		_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})

		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.StaticPrefix).To(Equal(ws + "/" + name + "/rev-1/"))
	})

	// w4/m197 (QA a79): a built site published v1 (rev-1) and v2 (rev-3), then
	// saved a publish directory that does not exist. Rolling back to v1 must
	// copy v1's retained publication — not extract v1's image through today's
	// directory, and not rebuild with today's command.
	retainedRollback := func(name string) (types.NamespacedName, *batchv1.Job) {
		nn := types.NamespacedName{Name: name, Namespace: ns}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: ns,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "4"},
			},
			Spec: appv1alpha1.AppSpec{
				Type:         appv1alpha1.TypeStaticSite,
				Repo:         "https://github.com/bex-co/bex",
				RootDir:      "examples/static-site",
				BuildCommand: "mkdir -p dist && printf 'qa-a79-v2' > dist/index.html",
				PublishPath:  "qa-a79-missing-output",
				Expose:       true,
				ReleaseConfig: &appv1alpha1.ReleaseConfigReference{
					Generation: 4, Image: "zot/site:gen-1@sha256:aa", StaticPrefix: name + "/rev-1/",
				},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Status.ActiveRevision = "rev-3"
		app.Status.StaticPrefix = name + "/rev-3/"
		app.Status.ReleaseGeneration = 3
		app.Status.Image = "zot/site:gen-3@sha256:bb"
		app.Status.Phase = appv1alpha1.PhaseRunning
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		credential := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "static-s3", Namespace: ns},
			Data: map[string][]byte{
				"AWS_ACCESS_KEY_ID":     []byte("test-access"),
				"AWS_SECRET_ACCESS_KEY": []byte("test-secret"),
			},
		}
		Expect(k8sClient.Create(ctx, credential)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, credential) })

		done := make(chan struct{})
		go func() {
			defer GinkgoRecover()
			defer close(done)
			r := staticReconciler()
			for range 3 {
				_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			}
		}()
		job := &batchv1.Job{}
		jobNN := types.NamespacedName{Name: "pub-" + name + "-rev-4", Namespace: ns}
		Eventually(func() error { return k8sClient.Get(ctx, jobNN, job) }, "30s", "250ms").Should(Succeed())
		Eventually(done, "30s").Should(BeClosed())
		return nn, job
	}

	It("restores a rollback from the retained publication, whatever the saved publish directory (w4/m197)", func() {
		const name = "site-retained-rollback"
		nn, job := retainedRollback(name)

		By("dispatching a retained-copy publish: no extract of the image, no build")
		Expect(job.Spec.Template.Spec.InitContainers).To(HaveLen(1))
		fetch := job.Spec.Template.Spec.InitContainers[0]
		Expect(fetch.Name).To(Equal("fetch"))
		env := map[string]string{}
		for _, e := range fetch.Env {
			env[e.Name] = e.Value
		}
		Expect(env).To(HaveKeyWithValue("SOURCE_URI", "s3://bex-static/"+name+"/rev-1/"))
		Expect(env).NotTo(HaveKey("PUBLISH_PATH"))
		Expect(job.Spec.Template.Spec.ImagePullSecrets).To(BeEmpty())
		var bld batchv1.Job
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx,
			types.NamespacedName{Name: "bld-" + name + "-gen-4", Namespace: ns}, &bld))).To(BeTrue())

		By("keeping v2 served while the copy runs")
		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.ActiveRevision).To(Equal("rev-3"))
		Expect(app.Status.StaticPrefix).To(Equal(name + "/rev-3/"))

		By("switching to the copied revision only once the copy completes")
		now := metav1.Now()
		job.Status.StartTime = &now
		job.Status.CompletionTime = &now
		job.Status.Conditions = append(job.Status.Conditions,
			batchv1.JobCondition{Type: batchv1.JobSuccessCriteriaMet, Status: corev1.ConditionTrue},
			batchv1.JobCondition{Type: batchv1.JobComplete, Status: corev1.ConditionTrue},
		)
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
		_, _ = staticReconciler().Reconcile(ctx, reconcile.Request{NamespacedName: nn})

		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.ActiveRevision).To(Equal("rev-4"))
		Expect(app.Status.StaticPrefix).To(Equal(name + "/rev-4/"))
		Expect(app.Status.Image).To(Equal("zot/site:gen-1@sha256:aa"))
		Expect(app.Spec.PublishPath).To(Equal("qa-a79-missing-output"), "saved settings stay as saved")
		Expect(app.Spec.BuildCommand).To(ContainSubstring("qa-a79-v2"))

		By("recording the new revision and backfilling the outgoing served one")
		for gen, prefix := range map[int64]string{4: name + "/rev-4/", 3: name + "/rev-3/"} {
			var rec corev1.Secret
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.StaticPublicationRecordName(name, gen), Namespace: ns}, &rec)).To(Succeed())
			Expect(string(rec.Data[appv1alpha1.StaticPublicationPrefixKey])).To(Equal(prefix))
			Expect(metav1.IsControlledBy(&rec, app)).To(BeTrue())
		}
	})

	It("keeps the prior publication serving when the retained source is unavailable (w4/m197)", func() {
		const name = "site-retained-missing"
		nn, job := retainedRollback(name)

		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: job.Name + "-abcde", Namespace: ns,
				Labels: map[string]string{"job-name": job.Name},
			},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "upload", Image: "x"}}},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, pod) })
		pod.Status.InitContainerStatuses = []corev1.ContainerStatus{{
			Name: "fetch",
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				ExitCode: 3,
				Message:  "the retained publication " + name + "/rev-1/ is empty or no longer available, so there is nothing to restore\n",
			}},
		}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		now := metav1.Now()
		job.Status.StartTime = &now
		job.Status.Conditions = append(job.Status.Conditions,
			batchv1.JobCondition{Type: batchv1.JobFailureTarget, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded"},
			batchv1.JobCondition{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded"},
		)
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
		_, _ = staticReconciler().Reconcile(ctx, reconcile.Request{NamespacedName: nn})

		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.ActiveRevision).To(Equal("rev-3"), "an empty restore must never become the served revision")
		Expect(app.Status.StaticPrefix).To(Equal(name + "/rev-3/"))
		rollout := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout)
		Expect(rollout).NotTo(BeNil())
		Expect(rollout.Reason).To(Equal("PublishFailed"))
		Expect(rollout.ObservedGeneration).To(Equal(int64(4)))
		Expect(rollout.Message).To(ContainSubstring("is empty or no longer available"))
		var rec corev1.Secret
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, types.NamespacedName{
			Name: appv1alpha1.StaticPublicationRecordName(name, 4), Namespace: ns}, &rec))).To(BeTrue())
	})

	It("waits before dispatch when the publish credential Secret is missing", func() {
		const name = "site-no-publish-credential"
		nn := types.NamespacedName{Name: name, Namespace: ns}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/site", PublishPath: "dist", Expose: true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())

		reconcileFailing(staticReconciler(), nn)

		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseDeploying), "nothing ran, so the deploy stays open for the retry (w4/877)")
		Expect(app.Status.Conditions).To(ContainElement(And(
			HaveField("Type", "Ready"),
			HaveField("Reason", appv1alpha1.ReasonPublishBlocked),
			HaveField("Message", ContainSubstring("static publish credential Secret default/static-s3 is unavailable")),
		)))
		var publishJob batchv1.Job
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx,
			types.NamespacedName{Name: "pub-" + name + "-rev-1", Namespace: ns}, &publishJob))).To(BeTrue())
		Expect(app.Annotations).NotTo(HaveKey(annotStaticPublishDispatched))

		By("deleting the never-published site without its credential (w2/076)")
		Expect(k8sClient.Delete(ctx, app)).To(Succeed())
		Eventually(func() bool {
			_, _ = staticReconciler().Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			return apierrors.IsNotFound(k8sClient.Get(ctx, nn, &appv1alpha1.App{}))
		}, "30s", "250ms").Should(BeTrue())
	})

	It("holds a published site's deletion while the publish credential is missing (w2/076)", func() {
		const name = "site-published-no-credential"
		nn := types.NamespacedName{Name: name, Namespace: ns}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/site", PublishPath: "dist", Expose: true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Status.ActiveRevision = revFor(app)
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		reconcileFailing(staticReconciler(), nn) // adds the finalizer

		Expect(k8sClient.Delete(ctx, app)).To(Succeed())
		var err error
		for range 3 {
			_, err = staticReconciler().Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		}
		Expect(err).To(MatchError(ContainSubstring("static publish credential Secret default/static-s3 is unavailable")))
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.DeletionTimestamp.IsZero()).To(BeFalse())

		// Envtest cannot run a purge Job; drop the finalizer so the shared
		// namespace stays clean for later specs.
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Finalizers = nil
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
	})

	It("fails a static_site with no publishPath", func() {
		const name = "site-nopublish"
		nn := types.NamespacedName{Name: name, Namespace: ns}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/site", Expose: true},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		reconcileFailing(staticReconciler(), nn)

		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseFailed))
	})

	// w3-routine/278: a custom domain that has not verified yet is enough to turn
	// the platform subdomain off, and leaves the site with no host at all. Its
	// owner chose that, so nothing failed: deploys, suspends and resumes go on,
	// and only the route and the URL are gone, as on a web service.
	Context("with its platform subdomain off and no other host (w3-routine/278)", func() {
		update := func(nn types.NamespacedName, mutate func(*appv1alpha1.App)) {
			GinkgoHelper()
			app := envtestApp(nn)
			mutate(app)
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
		}
		setPolicy := func(nn types.NamespacedName, policy string) {
			GinkgoHelper()
			update(nn, func(app *appv1alpha1.App) { app.Spec.SubdomainPolicy = policy })
		}
		// deploy opens a new release, stamped at the generation it writes, and
		// returns its revision.
		deploy := func(nn types.NamespacedName, at string) string {
			GinkgoHelper()
			update(nn, func(app *appv1alpha1.App) {
				app.Spec.RestartedAt = at
				metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(app.Generation+1, 10))
			})
			return revFor(envtestApp(nn))
		}
		finishPublish := func(name, rev string) {
			GinkgoHelper()
			job := &batchv1.Job{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: publish.JobName(name, rev), Namespace: ns}, job)).To(Succeed())
			completeEnvtestJob(job, metav1.Now())
		}
		expectNoIngress := func(nn types.NamespacedName) {
			GinkgoHelper()
			Expect(apierrors.IsNotFound(k8sClient.Get(ctx, nn, &networkingv1.Ingress{}))).To(BeTrue(), "a site with no host has no Ingress")
		}
		expectUnrouted := func(nn types.NamespacedName, phase appv1alpha1.AppPhase, readyReason string) {
			GinkgoHelper()
			app := envtestApp(nn)
			ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
			Expect(ready).NotTo(BeNil())
			Expect(ready.Reason).To(Equal(readyReason), ready.Message)
			Expect(app.Status.Phase).To(Equal(phase))
			Expect(app.Status.URL).To(BeEmpty())
			Expect(app.Status.URLs).To(BeEmpty())
			Expect(meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionPublicRouting)).To(BeNil(),
				"the owner chose to have no address, so there is no routing to report")
			expectNoIngress(nn)
		}
		expectRouted := func(nn types.NamespacedName) {
			GinkgoHelper()
			ing := &networkingv1.Ingress{}
			Expect(k8sClient.Get(ctx, nn, ing)).To(Succeed())
			Expect(ing.Spec.Rules).To(HaveLen(1))
			Expect(ing.Spec.Rules[0].Host).To(Equal(nn.Name + ".onbex.co"))
			Expect(ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name).To(Equal(staticServerAliasName(nn.Name)))
			app := envtestApp(nn)
			Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
			Expect(app.Status.URL).To(Equal("https://" + nn.Name + ".onbex.co"))
		}
		withActivator := func() *AppReconciler {
			r := staticReconciler()
			r.ActivatorService, r.ActivatorNamespace, r.ActivatorPort = "bex-activator", "bex-system", 8888
			return r
		}
		create := func(name, policy string) types.NamespacedName {
			GinkgoHelper()
			nn := types.NamespacedName{Name: name, Namespace: ns}
			Expect(k8sClient.Create(ctx, &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns,
					Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
				Spec: appv1alpha1.AppSpec{
					Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/site", PublishPath: "dist",
					Expose: true, SubdomainPolicy: policy,
				},
			})).To(Succeed())
			return nn
		}
		served := func(name string) types.NamespacedName {
			GinkgoHelper()
			nn := create(name, "")
			app := envtestApp(nn)
			app.Status.ActiveRevision = "rev-1"
			Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
			reconcileN(withActivator(), nn)
			expectRouted(nn)
			return nn
		}
		BeforeEach(func() {
			credential := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "static-s3", Namespace: ns},
				Data:       map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("a"), "AWS_SECRET_ACCESS_KEY": []byte("s")},
			}
			Expect(k8sClient.Create(ctx, credential)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(ctx, credential) })
		})

		// unrouted is a served site whose owner then turned the subdomain off. Its
		// passes may fail, so each spec reports its own case.
		unrouted := func(name string) types.NamespacedName {
			GinkgoHelper()
			nn := served(name)
			setPolicy(nn, appv1alpha1.SubdomainPolicyDisabled)
			reconcileFailing(withActivator(), nn)
			return nn
		}

		It("keeps running with no URL, and routes again once the subdomain is back", func() {
			nn := unrouted("site-nohost")
			expectUnrouted(nn, appv1alpha1.PhaseRunning, "Published")

			setPolicy(nn, appv1alpha1.SubdomainPolicyEnabled)
			reconcileN(withActivator(), nn)
			expectRouted(nn)
		})

		It("takes a deploy live, which serves once the subdomain is back", func() {
			nn := unrouted("site-nohost-deploy")
			rev := deploy(nn, "2026-12-27T09:00:00Z")
			reconcileFailing(withActivator(), nn)
			finishPublish(nn.Name, rev)
			reconcileFailing(withActivator(), nn)
			app := envtestApp(nn)
			Expect(app.Status.ActiveRevision).To(Equal(rev), "the deploy goes live")
			Expect(app.Status.StaticPrefix).To(HaveSuffix("/" + rev + "/"))
			expectUnrouted(nn, appv1alpha1.PhaseRunning, "Published")

			setPolicy(nn, appv1alpha1.SubdomainPolicyEnabled)
			reconcileN(withActivator(), nn)
			expectRouted(nn)
			Expect(envtestApp(nn).Status.ActiveRevision).To(Equal(rev))
		})

		It("reads suspended while suspended, and running once resumed", func() {
			nn := unrouted("site-nohost-suspend")
			update(nn, func(app *appv1alpha1.App) { app.Spec.Suspended = true })
			reconcileFailing(withActivator(), nn)
			expectUnrouted(nn, appv1alpha1.PhaseHibernated, reasonSuspended)

			update(nn, func(app *appv1alpha1.App) { app.Spec.Suspended = false })
			reconcileN(withActivator(), nn)
			expectUnrouted(nn, appv1alpha1.PhaseRunning, "Published")
		})

		It("publishes the first deploy of a site created with it off", func() {
			nn := create("site-nohost-first", appv1alpha1.SubdomainPolicyDisabled)
			reconcileN(withActivator(), nn)
			finishPublish(nn.Name, "rev-1")
			reconcileN(withActivator(), nn)
			expectUnrouted(nn, appv1alpha1.PhaseRunning, "Published")
			Expect(envtestApp(nn).Status.ActiveRevision).To(Equal("rev-1"))
		})

		It("drops the route at once when it is turned off while a deploy publishes", func() {
			nn := served("site-nohost-publishing")
			deploy(nn, "2026-12-27T09:00:00Z")
			reconcileN(withActivator(), nn)
			setPolicy(nn, appv1alpha1.SubdomainPolicyDisabled)
			reconcileN(withActivator(), nn)
			Expect(envtestApp(nn).Status.ActiveRevision).To(Equal("rev-1"), "precondition: the deploy still publishes")
			expectNoIngress(nn)
		})

		It("still fails a site that has no host because the installation has no base domain", func() {
			nn := create("site-nobasedomain", "")
			app := envtestApp(nn)
			app.Status.ActiveRevision = "rev-1"
			Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
			r := withActivator()
			r.BaseDomain = ""
			reconcileFailing(r, nn)
			app = envtestApp(nn)
			Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseFailed))
			Expect(meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady).Reason).To(Equal("BadSpec"))
		})
	})

	It("fails a static_site when the object store is unconfigured", func() {
		const name = "site-nostore"
		nn := types.NamespacedName{Name: name, Namespace: ns}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/site", PublishPath: "dist", Expose: true,
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())

		// A reconciler with no StaticStore/StaticServerService configured.
		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
		}
		reconcileFailing(r, nn)

		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseFailed))
	})
})

// revFor is the revision string reconcileStaticSite computes for an App.
func revFor(app *appv1alpha1.App) string {
	return fmt.Sprintf("rev-%d", app.Generation)
}
