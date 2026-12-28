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
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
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

// w3-routine/281: a deploy that is not live leaves the served release following
// the App. Its route moved with the hosts while status kept the old address, so
// the service page and the API gave a URL that no longer answered until the next
// deploy went live.
var _ = Describe("A served service's address while its newest deploy is not live (w3-routine/281)", func() {
	const (
		ns     = "default"
		custom = "www.example.com"
	)
	publishJob := func(name, rev string) *batchv1.Job {
		GinkgoHelper()
		job := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: ns, Name: publish.JobName(name, rev)}, job)).To(Succeed())
		return job
	}

	DescribeTable("follows a change to its hosts",
		func(name string, spec appv1alpha1.AppSpec, conditionType string) {
			nn := types.NamespacedName{Name: name, Namespace: ns}
			platform := name + ".onbex.co"
			static := spec.Type == appv1alpha1.TypeStaticSite
			built := !static || spec.BuildCommand != ""
			r := &AppReconciler{
				Client: k8sClient, Scheme: k8sClient.Scheme(),
				Mode: ModeKubernetes, Registry: "zot.test:5000", BuildNamespace: ns,
				BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
				StaticStore:         publish.Store{Bucket: "bex-static", Endpoint: "https://s3.example.com", Secret: "static-s3"},
				StaticServerService: "bex-static-server", StaticServerPort: 8080,
			}
			pass := func(n int) {
				GinkgoHelper()
				for range n {
					_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
					Expect(err).NotTo(HaveOccurred())
				}
			}
			save := func(mutate func(*appv1alpha1.AppSpec)) {
				GinkgoHelper()
				app := envtestApp(nn)
				mutate(&app.Spec)
				Expect(k8sClient.Update(ctx, app)).To(Succeed())
				pass(1)
			}
			// expectServedAt is what every reader of the address sees, beside the
			// route itself.
			expectServedAt := func(hosts ...string) {
				GinkgoHelper()
				app := envtestApp(nn)
				Expect(app.Status.ActiveRevision).To(Equal("rev-1"))
				ing := &networkingv1.Ingress{}
				err := k8sClient.Get(ctx, nn, ing)
				routing := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionPublicRouting)
				if len(hosts) == 0 {
					Expect(apierrors.IsNotFound(err)).To(BeTrue(), "a service with no host has no Ingress")
					Expect(app.Status.URL).NotTo(HavePrefix("https://"), "no public address is left")
					Expect(app.Status.URLs).To(BeEmpty())
					Expect(routing).To(BeNil(), "the owner chose to have no address")
					return
				}
				Expect(err).NotTo(HaveOccurred())
				var routed, urls []string
				for _, rule := range ing.Spec.Rules {
					routed = append(routed, rule.Host)
					urls = append(urls, "https://"+rule.Host)
				}
				Expect(routed).To(Equal(hosts))
				Expect(app.Status.URL).To(Equal(urls[0]))
				Expect(app.Status.URLs).To(Equal(urls))
				Expect(routing).NotTo(BeNil())
				Expect(routing.Message).To(Equal("serving at " + strings.Join(hosts, ", ")))
			}
			subdomain := func(policy string) func(*appv1alpha1.AppSpec) {
				return func(s *appv1alpha1.AppSpec) { s.SubdomainPolicy = policy }
			}
			customHosts := func(hosts ...string) func(*appv1alpha1.AppSpec) {
				return func(s *appv1alpha1.AppSpec) { s.Hosts = hosts }
			}

			credential := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "static-s3", Namespace: ns},
				Data:       map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("a"), "AWS_SECRET_ACCESS_KEY": []byte("s")},
			}
			Expect(k8sClient.Create(ctx, credential)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(ctx, credential) })
			spec.Repo, spec.Expose = "https://github.com/bex-co/site", true
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns,
					Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
				Spec: spec,
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			failing := ""
			DeferCleanup(func() {
				_ = k8sClient.Delete(ctx, app)
				for _, gen := range []string{"1", failing} {
					for _, job := range []string{build.JobName(name, "gen-"+gen), publish.JobName(name, "rev-"+gen)} {
						_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: job, Namespace: ns}})
					}
				}
			})

			By("serving the first deploy")
			pass(3)
			if built {
				completeBuildJob(name, "gen-1")
				pass(2)
			}
			if static {
				completeEnvtestJob(publishJob(name, "rev-1"), metav1.Now())
			} else {
				markEnvtestDeploymentReady(nn)
			}
			pass(2)
			expectServedAt(platform)

			By("changing the hosts while a second deploy is on its way")
			app = envtestApp(nn)
			failing = strconv.FormatInt(app.Generation+1, 10)
			app.Spec.RestartedAt = "2026-12-27T09:00:00Z"
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, failing)
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			pass(2)
			inFlight := envtestApp(nn).Status.Phase
			Expect(inFlight).To(BeElementOf(appv1alpha1.PhaseBuilding, appv1alpha1.PhaseDeploying))
			save(customHosts(custom))
			expectServedAt(platform, custom)
			save(customHosts())
			expectServedAt(platform)
			Expect(envtestApp(nn).Status.Phase).To(Equal(inFlight), "the deploy goes on")

			By("failing that deploy")
			if built {
				failBuildJob(name, "gen-"+failing)
			} else {
				failEnvtestJob(publishJob(name, "rev-"+failing), batchv1.JobReasonBackoffLimitExceeded, "upload failed")
			}
			_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) // the pass that sees the failure returns it
			pass(1)
			verdict := func() metav1.Condition {
				GinkgoHelper()
				app := envtestApp(nn)
				c := meta.FindStatusCondition(app.Status.Conditions, conditionType)
				Expect(c).NotTo(BeNil(), "status: %+v", app.Status)
				Expect(c.Status).To(Equal(metav1.ConditionFalse))
				Expect(strconv.FormatInt(c.ObservedGeneration, 10)).To(Equal(failing))
				return *c
			}
			failure := verdict()
			expectServing := func(phase appv1alpha1.AppPhase, reason string, hosts ...string) {
				GinkgoHelper()
				expectServedAt(hosts...)
				app := envtestApp(nn)
				Expect(app.Status.Phase).To(Equal(phase))
				Expect(meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady).Reason).To(Equal(reason))
				Expect(verdict()).To(Equal(failure), "the failed deploy stays failed")
			}
			expectServing(appv1alpha1.PhaseRunning, reasonPriorReleaseServing, platform)

			By("turning the platform subdomain off, then adding a custom domain")
			save(subdomain(appv1alpha1.SubdomainPolicyDisabled))
			expectServing(appv1alpha1.PhaseRunning, reasonPriorReleaseServing)
			save(customHosts(custom))
			expectServing(appv1alpha1.PhaseRunning, reasonPriorReleaseServing, custom)

			By("suspending and resuming it")
			save(func(s *appv1alpha1.AppSpec) { s.Suspended = true })
			expectServing(appv1alpha1.PhaseHibernated, reasonSuspended, custom)
			save(func(s *appv1alpha1.AppSpec) { s.Suspended = false })
			if !static {
				markEnvtestDeploymentReady(nn)
				pass(1)
			}
			expectServing(appv1alpha1.PhaseRunning, reasonPriorReleaseServing, custom)

			By("turning the platform subdomain on again")
			save(subdomain(appv1alpha1.SubdomainPolicyEnabled))
			expectServing(appv1alpha1.PhaseRunning, reasonPriorReleaseServing, platform, custom)
		},
		Entry("on a web service whose build failed", "hosts-failed-web",
			appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Builder: "dockerfile", Port: 3000, Replicas: 1},
			appv1alpha1.ConditionBuild),
		Entry("on a static site whose build failed", "hosts-failed-build",
			appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, BuildCommand: "make site", PublishPath: "out"},
			appv1alpha1.ConditionBuild),
		Entry("on a static site whose publish failed", "hosts-failed-publish",
			appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, PublishPath: "out"},
			appv1alpha1.ConditionRollout),
	)
})
