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
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var _ = Describe("App Controller", func() {
	Context("When reconciling a resource", func() {
		const resourceName = "test-resource"

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: "default",
		}
		service := &appv1alpha1.App{}

		BeforeEach(func() {
			By("creating the custom resource for the Kind App")
			err := k8sClient.Get(ctx, typeNamespacedName, service)
			if err != nil && errors.IsNotFound(err) {
				resource := &appv1alpha1.App{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: "default",
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			resource := &appv1alpha1.App{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, resource)).To(Succeed())

			// The reconcile under test stamps the finalizer; nothing in envtest
			// runs the next pass, so clear it or the namespace keeps a terminating
			// App for the rest of the suite.
			resource.Finalizers = nil
			Expect(k8sClient.Update(ctx, resource)).To(Succeed())

			By("Cleanup the specific resource instance App")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})
		It("stamps the finalizer before creating any child workload, then requeues", func() {
			By("Reconciling the created resource")
			controllerReconciler := &AppReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			res, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			// The first pass stamps the finalizer and asks for the short settle
			// requeue; the workload appears on the pass after that write is
			// persisted. A child created first would be orphaned when the App is
			// deleted mid-reconcile, so both halves of the ordering are asserted.
			Expect(res.RequeueAfter).To(Equal(settleRequeue))

			var current appv1alpha1.App
			Expect(k8sClient.Get(ctx, typeNamespacedName, &current)).To(Succeed())
			Expect(current.Finalizers).To(ContainElement(finalizer))

			err = k8sClient.Get(ctx, typeNamespacedName, &appsv1.Deployment{})
			Expect(errors.IsNotFound(err)).To(BeTrue(), "a spec-less App must get no Deployment until the finalizer is stamped, got %v", err)
		})
	})

	Context("When reconciling an exposed App on the kubernetes runtime", func() {
		const name = "multi-host-app"
		ctx := context.Background()
		nn := types.NamespacedName{Name: name, Namespace: "default"}

		// k8sClient is only set in BeforeSuite — build the reconciler lazily, never
		// in the container body (tree construction runs before the suite starts).
		var r *AppReconciler
		BeforeEach(func() {
			r = &AppReconciler{
				Client: k8sClient, Scheme: k8sClient.Scheme(),
				Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			}
		})
		// First pass only adds the finalizer and requeues; later passes stop at
		// Deploying (no kubelet in envtest), which is past the Ingress write.
		reconcileN := func() {
			for range 3 {
				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				Expect(err).NotTo(HaveOccurred())
			}
		}
		getIngress := func() *networkingv1.Ingress {
			ing := &networkingv1.Ingress{}
			Expect(k8sClient.Get(ctx, nn, ing)).To(Succeed())
			return ing
		}

		AfterEach(func() {
			app := &appv1alpha1.App{}
			if err := k8sClient.Get(ctx, nn, app); err == nil {
				Expect(k8sClient.Delete(ctx, app)).To(Succeed())
				reconcileN() // let the finalizer path run
			}
		})

		It("keeps the single-host Ingress byte-stable and grows it additively", func() {
			By("creating an App with only the legacy spec.host set")
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Image: "traefik/whoami",
					Port:  3000,
					Host:  "app.1.2.3.4.sslip.io",
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			reconcileN()

			By("asserting the live-App invariants: one rule, legacy TLS secret name")
			ing := getIngress()
			Expect(ing.Spec.Rules).To(HaveLen(1))
			Expect(ing.Spec.Rules[0].Host).To(Equal("app.1.2.3.4.sslip.io"))
			Expect(ing.Spec.TLS).To(HaveLen(1))
			Expect(ing.Spec.TLS[0].SecretName).To(Equal(name + "-tls"))
			Expect(ing.Annotations).To(HaveKeyWithValue("cert-manager.io/cluster-issuer", "letsencrypt-prod"))

			By("adding expose + a custom domain")
			Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
			app.Spec.Expose = true
			app.Spec.Hosts = []string{"www.example.com"}
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			reconcileN()

			By("asserting hosts grew additively with per-host TLS secrets")
			ing = getIngress()
			Expect(ing.Spec.Rules).To(HaveLen(3))
			Expect(ing.Spec.Rules[0].Host).To(Equal("app.1.2.3.4.sslip.io"))
			Expect(ing.Spec.Rules[1].Host).To(Equal(name + ".onbex.co"))
			Expect(ing.Spec.Rules[2].Host).To(Equal("www.example.com"))
			Expect(ing.Spec.TLS).To(HaveLen(3))
			// No Secret is ready, so prioritizeIngressTLS puts the platform
			// host's secretless entry first (w4/650).
			Expect(ing.Spec.TLS[0].Hosts).To(Equal([]string{name + ".onbex.co"}))
			Expect(ing.Spec.TLS[0].SecretName).To(BeEmpty(), "the *.onbex.co wildcard serves the platform host")
			Expect(ing.Spec.TLS[1].Hosts).To(Equal([]string{"app.1.2.3.4.sslip.io"}))
			Expect(ing.Spec.TLS[1].SecretName).To(Equal(name+"-tls"), "first host must keep the legacy secret")
			Expect(ing.Spec.TLS[2].Hosts).To(Equal([]string{"www.example.com"}))
			Expect(ing.Spec.TLS[2].SecretName).To(Equal(name + "-tls-www.example.com"))
			Expect(ing.Annotations).To(HaveKeyWithValue("cert-manager.io/cluster-issuer", "letsencrypt-prod"))

			By("clearing all exposure removes the Ingress")
			Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
			app.Spec.Host = ""
			app.Spec.Expose = false
			app.Spec.Hosts = nil
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			reconcileN()
			err := k8sClient.Get(ctx, nn, &networkingv1.Ingress{})
			Expect(errors.IsNotFound(err)).To(BeTrue(), "Ingress should be deleted when no hosts remain")
		})
	})

	Context("health-check gating: spec.healthCheckPath → ReadinessProbe (kubernetes runtime)", func() {
		ctx := context.Background()
		reconcileN := func(nn types.NamespacedName) {
			r := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, BaseDomain: "probe.test"}
			for range 3 {
				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				Expect(err).NotTo(HaveOccurred())
			}
		}
		getDep := func(nn types.NamespacedName) *appsv1.Deployment {
			dep := &appsv1.Deployment{}
			Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
			return dep
		}
		// create + reconcile a service-shaped App, return its pod template.
		appPodSpec := func(name string, spec appv1alpha1.AppSpec) corev1.PodSpec {
			nn := types.NamespacedName{Name: name, Namespace: "default"}
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}, Spec: spec}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			reconcileN(nn)
			podSpec := getDep(nn).Spec.Template.Spec
			Expect(k8sClient.Delete(ctx, app)).To(Succeed()) // finalizer needs a reconcile to release
			reconcileN(nn)
			return podSpec
		}
		appContainer := func(name string, spec appv1alpha1.AppSpec) corev1.Container {
			return appPodSpec(name, spec).Containers[0]
		}

		It("sets an HTTP ReadinessProbe from an explicit healthCheckPath on the container port", func() {
			c := appContainer("healthz-app", appv1alpha1.AppSpec{
				Image: "traefik/whoami", Port: 3000, HealthCheckPath: "/healthz",
			})
			Expect(c.ReadinessProbe).NotTo(BeNil(), "an HTTP service must carry a readiness probe")
			Expect(c.ReadinessProbe.HTTPGet).NotTo(BeNil())
			Expect(c.ReadinessProbe.HTTPGet.Path).To(Equal("/healthz"))
			Expect(c.ReadinessProbe.HTTPGet.Port.IntVal).To(Equal(int32(3000)), "probe targets the app port")
			Expect(c.ReadinessProbe.TCPSocket).To(BeNil(), "an explicit path selects the strict HTTP mode")
		})

		// The counterpart of the case above, and the reason the CRD carries no
		// default: Kubernetes scores an HTTP probe healthy only on
		// 200 <= code < 400. Defaulting an unset path to GET / therefore made a
		// service whose root is a legitimate 404 — an API with no root route —
		// permanently un-Ready and impossible to deploy, while Render (which
		// defaults to a TCP socket probe) deploys it untouched.
		It("probes TCP, not HTTP, when healthCheckPath is unset — a 404 root must still deploy", func() {
			c := appContainer("default-health-app", appv1alpha1.AppSpec{
				Image: "traefik/whoami", Port: 3000,
			})
			Expect(c.ReadinessProbe).NotTo(BeNil())
			Expect(c.ReadinessProbe.TCPSocket).NotTo(BeNil(), "unset path must not impose an HTTP success range")
			Expect(c.ReadinessProbe.TCPSocket.Port.IntVal).To(Equal(int32(3000)))
			Expect(c.ReadinessProbe.HTTPGet).To(BeNil())
			Expect(c.StartupProbe).NotTo(BeNil())
			Expect(c.StartupProbe.TCPSocket).NotTo(BeNil(), "both probes share one handler")
		})

		// Render: "…responds with a 2xx or 3xx status code within five seconds."
		// Unset, Kubernetes defaults this to 1s, which a server-side-rendered
		// page cannot reliably meet — the pod flaps instead of failing honestly.
		It("gives every probe Render's five-second budget", func() {
			c := appContainer("probe-timeout-app", appv1alpha1.AppSpec{
				Image: "traefik/whoami", Port: 3000, HealthCheckPath: "/healthz",
			})
			Expect(c.ReadinessProbe.TimeoutSeconds).To(Equal(int32(5)))
			Expect(c.StartupProbe.TimeoutSeconds).To(Equal(int32(5)))
		})

		// A slow boot must not be killed by whichever of the three rollout
		// timers happens to be tightest. Asserted as an equality against the
		// Deployment's own deadline rather than as a repeated literal — three
		// literals that agree today is exactly how ∞/600s/180s happened.
		It("spends the startup budget over 15 minutes, equal to progressDeadlineSeconds", func() {
			nn := types.NamespacedName{Name: "slow-boot-app", Namespace: "default"}
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
				Spec:       appv1alpha1.AppSpec{Image: "traefik/whoami", Port: 3000},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			reconcileN(nn)
			dep := getDep(nn)
			c := dep.Spec.Template.Spec.Containers[0]

			Expect(dep.Spec.ProgressDeadlineSeconds).NotTo(BeNil())
			budget := c.StartupProbe.PeriodSeconds * c.StartupProbe.FailureThreshold
			Expect(budget).To(Equal(*dep.Spec.ProgressDeadlineSeconds),
				"startupProbe budget and progressDeadlineSeconds must be the same number")
			Expect(budget).To(Equal(int32(deploybudgets.RolloutBudget/time.Second)), "Render cancels a deploy after 15 minutes")

			Expect(k8sClient.Delete(ctx, app)).To(Succeed())
			reconcileN(nn)
		})

		It("omits every probe on a background_worker (no HTTP port)", func() {
			c := appContainer("worker-no-probe", appv1alpha1.AppSpec{
				Image: "traefik/whoami", Port: 3000, Type: appv1alpha1.TypeBackgroundWorker,
			})
			Expect(c.ReadinessProbe).To(BeNil(), "a worker exposes no HTTP port, so no readiness probe")
			Expect(c.StartupProbe).To(BeNil(), "…and no startup probe either")
			Expect(c.LivenessProbe).To(BeNil(), "…and no liveness probe either")
		})

		// Render's second steady-state stage (m81, unconditional parity — the
		// m81/t001 decision recorded in deployment_projection.go): 60s of
		// consecutive failures restarts the container. Kubelet suspends
		// liveness while the startup probe runs, so this cannot kill a slow
		// boot.
		It("restarts a wedged instance after 60s via a livenessProbe on the shared handler", func() {
			c := appContainer("liveness-app", appv1alpha1.AppSpec{
				Image: "traefik/whoami", Port: 3000, HealthCheckPath: "/healthz",
			})
			Expect(c.LivenessProbe).NotTo(BeNil(), "Render restarts an instance after 60s of failures")
			Expect(c.LivenessProbe.HTTPGet).NotTo(BeNil())
			Expect(c.LivenessProbe.HTTPGet.Path).To(Equal(c.ReadinessProbe.HTTPGet.Path),
				"the three probes share one handler and cannot disagree about what healthy means")
			Expect(c.LivenessProbe.TimeoutSeconds).To(Equal(int32(5)))
			Expect(c.LivenessProbe.PeriodSeconds*c.LivenessProbe.FailureThreshold).To(Equal(int32(60)),
				"Render restarts after 60 seconds of consecutive failures")
			Expect(c.StartupProbe).NotTo(BeNil(),
				"liveness without a startup probe would kill a slow boot")
		})

		// w4/m190: Render sends the service's hostname as Host. The connection
		// still targets the pod (HTTPGet.Host empty); only the header changes.
		It("sends the platform hostname as Host on every HTTP probe of an exposed web service", func() {
			c := appContainer("host-probe-app", appv1alpha1.AppSpec{
				Image: "traefik/whoami", Port: 3000, HealthCheckPath: "/cgi-bin/health",
				Expose: true, Subdomain: "host-probe-x1",
			})
			for _, p := range []*corev1.Probe{c.StartupProbe, c.ReadinessProbe, c.LivenessProbe} {
				Expect(p).NotTo(BeNil())
				Expect(p.HTTPGet.Host).To(BeEmpty(), "the probe must still connect to the pod")
				Expect(p.HTTPGet.HTTPHeaders).To(Equal([]corev1.HTTPHeader{
					{Name: "Host", Value: "host-probe-x1.probe.test"},
					{Name: "User-Agent", Value: "Render/1.0"}, // w8-routine/437
				}))
			}
		})

		It("maps maxShutdownDelaySeconds onto the pod grace period for every long-running type", func() {
			seconds := int32(90)
			for _, tc := range []struct {
				name        string
				serviceType string
				drain       int64
			}{
				// Pods drain before SIGTERM (w1/m154), and the grace period
				// covers the drain so the delay still counts from SIGTERM. A
				// worker drains too: Render sends its original instance SIGTERM
				// 60 s after the new one starts (w6/178).
				{name: "shutdown-web", serviceType: appv1alpha1.TypeWebService, drain: drainSeconds},
				{name: "shutdown-private", serviceType: appv1alpha1.TypePrivateService, drain: drainSeconds},
				{name: "shutdown-worker", serviceType: appv1alpha1.TypeBackgroundWorker, drain: drainSeconds},
			} {
				podSpec := appPodSpec(tc.name, appv1alpha1.AppSpec{
					Image: "traefik/whoami", Port: 3000, Type: tc.serviceType,
					MaxShutdownDelaySeconds: &seconds,
				})
				Expect(podSpec.TerminationGracePeriodSeconds).NotTo(BeNil(), tc.name)
				Expect(*podSpec.TerminationGracePeriodSeconds).To(Equal(tc.drain+int64(seconds)), tc.name)
				lifecycle := podSpec.Containers[0].Lifecycle
				if tc.drain == 0 {
					Expect(lifecycle).To(BeNil(), tc.name)
					continue
				}
				Expect(lifecycle).NotTo(BeNil(), tc.name)
				Expect(lifecycle.PreStop.Sleep).NotTo(BeNil(), "%s: a native sleep needs no shell in the tenant image", tc.name)
				Expect(lifecycle.PreStop.Sleep.Seconds).To(Equal(tc.drain), tc.name)
			}
		})

		It("leaves the desired grace period absent for an undrained pod with no delay and receives Kubernetes' 30-second default", func() {
			Expect(terminationGracePeriodSeconds(nil, 0)).To(BeNil(), "the reconciler must not author a default for an undrained pod")
			// A disk-attached service is the one that does not drain.
			worker := appPodSpec("shutdown-default-worker", appv1alpha1.AppSpec{
				Image: "traefik/whoami", Port: 3000, Type: appv1alpha1.TypeBackgroundWorker, Tier: "starter",
				Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
			})
			Expect(worker.Containers[0].Lifecycle).To(BeNil())
			// The API server defaults PodSpec.terminationGracePeriodSeconds on
			// storage, so the retrieved Deployment contains 30 even though the
			// reconciler submitted nil (asserted directly above).
			Expect(worker.TerminationGracePeriodSeconds).NotTo(BeNil())
			Expect(*worker.TerminationGracePeriodSeconds).To(Equal(int64(30)))
		})

		It("drains a web pod ahead of the 30-second default when no delay is set", func() {
			web := appPodSpec("shutdown-default", appv1alpha1.AppSpec{
				Image: "traefik/whoami", Port: 3000,
			})
			Expect(web.TerminationGracePeriodSeconds).NotTo(BeNil())
			Expect(*web.TerminationGracePeriodSeconds).To(Equal(drainSeconds+30),
				"the drain plus Kubernetes' 30-second default after SIGTERM")
		})

		It("rejects maxShutdownDelaySeconds outside 1-300 at the CRD boundary", func() {
			for i, seconds := range []int32{0, 301} {
				app := &appv1alpha1.App{
					ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("shutdown-invalid-%d", i), Namespace: "default"},
					Spec: appv1alpha1.AppSpec{
						Image: "traefik/whoami", MaxShutdownDelaySeconds: &seconds,
					},
				}
				Expect(k8sClient.Create(ctx, app)).NotTo(Succeed())
			}
		})
	})

	Context("When building an App from git in-cluster", func() {
		const name = "gitbuild-app"
		ctx := context.Background()
		nn := types.NamespacedName{Name: name, Namespace: "default"}

		var r *AppReconciler
		BeforeEach(func() {
			r = &AppReconciler{
				Client: k8sClient, Scheme: k8sClient.Scheme(),
				Mode: ModeKubernetes, Registry: "zot.test:5000", BuildNamespace: "default",
			}
		})
		reconcileN := func() {
			for range 3 {
				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				Expect(err).NotTo(HaveOccurred())
			}
		}
		AfterEach(func() {
			if app := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, app) == nil {
				Expect(k8sClient.Delete(ctx, app)).To(Succeed())
				savedRegistry := r.Registry
				r.Registry = "" // this unit suite has no registry server; deletion semantics have focused tests
				reconcileN()
				r.Registry = savedRegistry
			}
			_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
				Name: build.JobName(name, "gen-1"), Namespace: "default"}})
		})

		It("reuses the exact-lifetime completed BuildKit Job and deploys its image", func() {
			By("creating a repo-backed App (no prebuilt image)")
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Repo: "https://github.com/bex-co/hello", Branch: "main",
					Builder: "dockerfile", Port: 3000,
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())

			By("simulating the finished in-cluster build: a Complete Job named per release")
			// The image tag is the App's release generation (1 at create); Build()
			// validates this already-Complete Job's App UID instead of starting another
			// build, so reconciliation proceeds straight to the built image.
			image := "zot.test:5000/" + name + ":gen-1"
			job := build.BuildJob(build.Options{
				Name: name, AppUID: string(app.UID), Revision: "gen-1", Registry: "zot.test:5000",
				Namespace: "default", Repo: app.Spec.Repo, Ref: "main",
			}, image)
			Expect(k8sClient.Create(ctx, job)).To(Succeed())
			now := metav1.Now()
			job.Status.StartTime = &now
			job.Status.CompletionTime = &now
			job.Status.Conditions = []batchv1.JobCondition{
				{Type: batchv1.JobSuccessCriteriaMet, Status: corev1.ConditionTrue},
				{Type: batchv1.JobComplete, Status: corev1.ConditionTrue},
			}
			Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())

			By("reconciling: the Deployment runs the in-cluster-built image (no host docker)")
			reconcileN()
			dep := &appsv1.Deployment{}
			Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
			Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal(image))

			By("the App records the built image so a no-op reconcile never rebuilds")
			got := &appv1alpha1.App{}
			Expect(k8sClient.Get(ctx, nn, got)).To(Succeed())
			Expect(got.Status.Image).To(Equal(image))
		})
	})

	Context("Lifecycle verbs: restart, suspend, resume (kubernetes runtime)", func() {
		const name = "lifecycle-app"
		ctx := context.Background()
		nn := types.NamespacedName{Name: name, Namespace: "default"}

		var r *AppReconciler
		BeforeEach(func() {
			r = &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes}
		})
		reconcileN := func() {
			for range 3 {
				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				Expect(err).NotTo(HaveOccurred())
			}
		}
		getDep := func() *appsv1.Deployment {
			dep := &appsv1.Deployment{}
			Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
			return dep
		}
		getApp := func() *appv1alpha1.App {
			app := &appv1alpha1.App{}
			Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
			return app
		}

		AfterEach(func() {
			if app := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, app) == nil {
				Expect(k8sClient.Delete(ctx, app)).To(Succeed())
				reconcileN()
			}
		})

		It("rolls on restartedAt, hibernates on suspend, restores on resume", func() {
			By("creating a running-shaped App with 2 replicas and a host")
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: map[string]string{
					labelAppID: "srv-c185th5c2rvvnhbfiltg",
				}},
				Spec: appv1alpha1.AppSpec{
					Image: "traefik/whoami", Port: 3000, Replicas: 2,
					Host: "lifecycle.1.2.3.4.sslip.io",
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			reconcileN()
			dep := getDep()
			Expect(*dep.Spec.Replicas).To(Equal(int32(2)))
			Expect(dep.Spec.Template.Labels[labelAppID]).To(Equal("srv-c185th5c2rvvnhbfiltg"),
				"the node meter must receive immutable resource attribution")
			Expect(dep.Spec.Template.Annotations).NotTo(HaveKey("app.bex.co/restarted-at"))

			By("restart: setting spec.restartedAt stamps the pod template")
			serveEnvtestRelease(nn, reconcileN)
			app = getApp()
			app.Spec.RestartedAt = "2026-07-05T00:00:00Z"
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			reconcileN()
			dep = getDep()
			Expect(dep.Spec.Template.Annotations).To(HaveKeyWithValue("app.bex.co/restarted-at", "2026-07-05T00:00:00Z"))
			Expect(*dep.Spec.Replicas).To(Equal(int32(2)), "restart must not touch scale")

			By("suspend: scales to 0, phase Hibernated, Ingress kept, spec.replicas kept")
			app = getApp()
			app.Spec.Suspended = true
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			reconcileN()
			Expect(*getDep().Spec.Replicas).To(Equal(int32(0)))
			app = getApp()
			Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseHibernated))
			Expect(app.Spec.Replicas).To(Equal(int32(2)), "suspend must not rewrite the stored count")
			Expect(k8sClient.Get(ctx, nn, &networkingv1.Ingress{})).To(Succeed(), "suspend keeps the Ingress (host + certs)")

			By("resume: restores spec.replicas and leaves Hibernated")
			app.Spec.Suspended = false
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			reconcileN()
			Expect(*getDep().Spec.Replicas).To(Equal(int32(2)))
			// envtest has no kubelet, so readiness never arrives: Deploying, not Running
			Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseDeploying))
		})

		It("projects spec.env (a user PORT selects the serving port) and spec.envFromSecret onto the container", func() {
			By("creating the env Secret the spec references, so the release has something to snapshot")
			// w1/m152: without a real source there is nothing to copy, and
			// copyConfigSecret deliberately skips a missing source rather than wedging
			// the deploy. Creating it keeps this spec honest — it used to reference a
			// Secret that never existed — and lets the snapshot assertions below prove
			// the copy carries the values, not just the name.
			Expect(k8sClient.Create(ctx, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: name + "-env", Namespace: "default"},
				Data:       map[string][]byte{"FROM_SECRET": []byte("v1")},
			})).To(Succeed())

			By("creating an App with user env, its own PORT, and an envFrom secret ref")
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Image: "traefik/whoami", Port: 3000,
					Env: []appv1alpha1.EnvVar{
						{Name: "GREETING", Value: "hello"},
						{Name: "PORT", Value: "9999"}, // Render: the service's own PORT wins (w5/m149)
					},
					EnvFromSecret: name + "-env",
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			reconcileN()

			c := getDep().Spec.Template.Spec.Containers[0]
			By("user env is present and the service's own PORT is the serving port")
			envVal := func(key string) string {
				v := ""
				for _, e := range c.Env {
					if e.Name == key {
						v = e.Value
					}
				}
				return v
			}
			Expect(envVal("GREETING")).To(Equal("hello"))
			Expect(envVal("PORT")).To(Equal("9999"), "the process reads the PORT it routes on")
			Expect(c.Env[len(c.Env)-1].Name).To(Equal("PORT"), "PORT is appended last so it wins over envFrom")
			Expect(c.Ports).To(ContainElement(HaveField("ContainerPort", int32(9999))))
			svc := &corev1.Service{}
			Expect(k8sClient.Get(ctx, nn, svc)).To(Succeed())
			Expect(svc.Spec.Ports[0].Port).To(Equal(int32(9999)), "the Service routes to the service's PORT")
			withPort := &appv1alpha1.App{}
			Expect(k8sClient.Get(ctx, nn, withPort)).To(Succeed())
			Expect(withPort.Status.EnvPort).To(Equal(int32(9999)))
			Expect(withPort.ServingPort()).To(Equal(int32(9999)))

			By("envFromSecret wires an envFrom SecretRef, pointing at the release's snapshot")
			Expect(c.EnvFrom).To(HaveLen(1))
			Expect(c.EnvFrom[0].SecretRef).NotTo(BeNil())
			// w1/m152: the template references the release's IMMUTABLE copy, not the
			// mutable `<name>-env` that a later save rewrites in place. That is the
			// whole point — a running release keeps its own values, and a canceled
			// deploy has something to restore. The name carries the generation the
			// snapshot was taken for.
			fresh := &appv1alpha1.App{}
			Expect(k8sClient.Get(ctx, nn, fresh)).To(Succeed())
			Expect(fresh.Status.ConfigSnapshotGeneration).To(Equal(fresh.Status.ReleaseGeneration),
				"a dispatched release must have snapshotted its configuration")
			Expect(c.EnvFrom[0].SecretRef.Name).To(
				Equal(appv1alpha1.ReleaseSnapshotName(name+"-env", fresh.Status.ReleaseGeneration)))

			By("the snapshot holds the values the release ran with")
			snap := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      appv1alpha1.ReleaseSnapshotName(name+"-env", fresh.Status.ReleaseGeneration),
				Namespace: "default",
			}, snap)).To(Succeed())
			Expect(snap.Labels).To(HaveKeyWithValue(appv1alpha1.ReleaseSnapshotOfLabel, name+"-env"))
			Expect(snap.Data).To(HaveKeyWithValue("FROM_SECRET", []byte("v1")),
				"the snapshot must carry the values, not just the name")

			By("a later save to the mutable Secret does not change what this release reads")
			// The acceptance criterion of t001: a running release's pods keep reading
			// their release's values after a later save, including a crash-restarted pod,
			// because the template names the immutable copy.
			live := &corev1.Secret{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name + "-env", Namespace: "default"}, live)).To(Succeed())
			live.Data = map[string][]byte{"FROM_SECRET": []byte("v2-should-not-reach-this-release")}
			Expect(k8sClient.Update(ctx, live)).To(Succeed())
			reconcileN()
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      appv1alpha1.ReleaseSnapshotName(name+"-env", fresh.Status.ReleaseGeneration),
				Namespace: "default",
			}, snap)).To(Succeed())
			Expect(snap.Data).To(HaveKeyWithValue("FROM_SECRET", []byte("v1")),
				"copy-once: the snapshot holds what the release ran with, never a later save")

			By("a release that predates snapshots still references the mutable Secret")
			// The lazy-migration guarantee: nothing rolls on operator upgrade. With no
			// snapshot recorded for the current generation the projection is byte-identical
			// to the pre-m152 behaviour.
			legacy := fresh.DeepCopy()
			legacy.Status.ConfigSnapshotGeneration = 0
			Expect(envFromSources(legacy)[0].SecretRef.Name).To(Equal(name + "-env"))
		})
	})

	Context("Maintenance mode (kubernetes runtime)", func() {
		const name = "maintenance-app"
		ctx := context.Background()
		nn := types.NamespacedName{Name: name, Namespace: "default"}

		var r *AppReconciler
		BeforeEach(func() {
			r = &AppReconciler{
				Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes,
				ActivatorService: "bex-activator", ActivatorPort: 8888,
				MaintenanceService: "bex-activator", MaintenanceNamespace: "default", MaintenancePort: 8888,
			}
		})
		reconcileN := func() {
			for range 3 {
				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				Expect(err).NotTo(HaveOccurred())
			}
		}
		getDep := func() *appsv1.Deployment {
			dep := &appsv1.Deployment{}
			Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
			return dep
		}
		getApp := func() *appv1alpha1.App {
			app := &appv1alpha1.App{}
			Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
			return app
		}
		getIngress := func() *networkingv1.Ingress {
			ing := &networkingv1.Ingress{}
			Expect(k8sClient.Get(ctx, nn, ing)).To(Succeed())
			return ing
		}
		backendOf := func(ing *networkingv1.Ingress, ruleIdx int) (string, int32) {
			b := ing.Spec.Rules[ruleIdx].HTTP.Paths[0].Backend.Service
			return b.Name, b.Port.Number
		}

		AfterEach(func() {
			if app := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, app) == nil {
				Expect(k8sClient.Delete(ctx, app)).To(Succeed())
				reconcileN()
			}
		})

		It("routes every host to the activator while enabled, restores on disable, pods untouched throughout", func() {
			By("creating a running App with two hosts")
			// A paid (always-on) tier isolates maintenance routing from free-tier
			// auto-sleep: since w6/m116 a free web App with idleTTLSeconds:0 sleeps
			// on the platform default, and in envtest (no kubelet, so pods never
			// become ready) the activator would hold its route the whole time —
			// which is the free-tier wake path's job, not what this spec asserts.
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Image: "traefik/whoami", Port: 3000, Replicas: 2, Tier: "starter",
					Host:  "maint.1.2.3.4.sslip.io",
					Hosts: []string{"www.maint-example.com"},
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			// It has served: a never-served App waits on the activator for its
			// first release (w4/m235), and envtest has no kubelet to serve one.
			app.Status.ActiveRevision = "rev-1"
			Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
			reconcileN()
			ing := getIngress()
			Expect(ing.Spec.Rules).To(HaveLen(2))
			for i := range ing.Spec.Rules {
				svc, port := backendOf(ing, i)
				Expect(svc).To(Equal(name))
				Expect(port).To(Equal(int32(3000)))
			}
			Expect(*getDep().Spec.Replicas).To(Equal(int32(2)))

			By("enabling maintenance mode: every host's Ingress backend swaps to the activator")
			app = getApp()
			app.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			reconcileN()
			ing = getIngress()
			Expect(ing.Spec.Rules).To(HaveLen(2))
			for i := range ing.Spec.Rules {
				svc, port := backendOf(ing, i)
				Expect(svc).To(Equal("bex-activator"))
				Expect(port).To(Equal(int32(8888)))
			}
			By("the Deployment is left running at its configured replica count — no scale change")
			Expect(*getDep().Spec.Replicas).To(Equal(int32(2)))
			Expect(getDep().Spec.Template.Spec.Containers).To(HaveLen(1), "pods themselves are untouched")

			By("disabling maintenance mode restores the app's own Service as the backend")
			app = getApp()
			app.Spec.MaintenanceMode.Enabled = false
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			reconcileN()
			ing = getIngress()
			for i := range ing.Spec.Rules {
				svc, port := backendOf(ing, i)
				Expect(svc).To(Equal(name))
				Expect(port).To(Equal(int32(3000)))
			}
			Expect(*getDep().Spec.Replicas).To(Equal(int32(2)))
		})

		It("maintenance remains public while suspension independently scales the workload to zero", func() {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Image: "traefik/whoami", Port: 3000,
					Host:            "maint.1.2.3.4.sslip.io",
					Suspended:       true,
					MaintenanceMode: &appv1alpha1.MaintenanceModeSpec{Enabled: true},
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			reconcileN()

			By("suspend scales to 0 regardless of maintenance mode")
			Expect(*getDep().Spec.Replicas).To(Equal(int32(0)))
			Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseHibernated))

			By("maintenance keeps the Ingress pointed at the responder")
			svc, port := backendOf(getIngress(), 0)
			Expect(svc).To(Equal("bex-activator"))
			Expect(port).To(Equal(int32(8888)))
		})

		It("maintenance takes routing precedence over an already auto-hibernated workload", func() {
			By("creating a free-tier App idle past its TTL — it auto-hibernates")
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Image: "traefik/whoami", Port: 3000, Replicas: 2,
					Host:           "maint.1.2.3.4.sslip.io",
					IdleTTLSeconds: 300,
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			reconcileN()
			app = getApp()
			base := app.DeepCopy()
			if app.Annotations == nil {
				app.Annotations = map[string]string{}
			}
			app.Annotations[annotLastActive] = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
			Expect(k8sClient.Patch(ctx, app, client.MergeFrom(base))).To(Succeed())
			reconcileN()
			Expect(*getDep().Spec.Replicas).To(Equal(int32(0)), "idle past its TTL, the app auto-hibernates")
			Expect(getApp().Status.Phase).To(Equal(appv1alpha1.PhaseHibernated))

			By("enabling maintenance keeps the legacy free workload asleep")
			app = getApp()
			app.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			reconcileN()
			Expect(*getDep().Spec.Replicas).To(Equal(int32(0)), "maintenance routing must not override auto-sleep replicas")

			By("the Ingress still routes to the activator throughout (auto-hibernate, then maintenance)")
			svc, port := backendOf(getIngress(), 0)
			Expect(svc).To(Equal("bex-activator"))
			Expect(port).To(Equal(int32(8888)))
		})
	})
})
