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
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A brand-new web image service has no release to protect while HTTP port
// discovery runs, so its first deploy writes one pod template — one
// ReplicaSet — and reports its own release serving. Before w2/078 discovery
// probed HTTP on / and the chosen port rewrote the template to TCP, rolling a
// second ReplicaSet, and Serving read PriorReleaseServing on a service that
// never had a prior release. A later deploy must still roll, with the release
// it replaces reported as the prior one.
var _ = Describe("A first web image deploy (w2/078)", func() {
	It("writes one pod template, reports its own release serving, and a later deploy still rolls", func() {
		nn := types.NamespacedName{Name: "first-deploy-one-rollout", Namespace: "default"}
		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes,
			HTTPClient: imageConfigRegistry(GinkgoT(), `"80/tcp":{}`),
		}
		run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
			Spec: appv1alpha1.AppSpec{
				Image: "docker.io/traefik/whoami:v1.10.3", Type: appv1alpha1.TypeWebService,
				PortMode: appv1alpha1.PortModeWebImageV1, Replicas: 1,
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(nn), run) })

		By("discovering the HTTP port under the final TCP probe")
		reconcileToFixedPoint(run)
		app := envtestApp(nn)
		Expect(app.Status.ActiveRevision).To(BeEmpty())
		Expect(webImageHTTPSelectionPending(app)).To(BeTrue(), "the test must exercise a pending discovery")
		first := envtestDeployment(nn).Spec.Template
		assertImagePortRuntime(nn, 80)
		simulateTemplatePod(nn, "first", true)

		By("choosing the port leaves the template, so no second ReplicaSet rolls")
		app.Status.ImageNetwork.HTTPSelection = appv1alpha1.HTTPSelectionDetected
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		reconcileToFixedPoint(run)
		markEnvtestDeploymentReady(nn)
		reconcileToFixedPoint(run)
		Expect(apiequality.Semantic.DeepEqual(envtestDeployment(nn).Spec.Template, first)).To(BeTrue(),
			"the first deploy's pod template changed after discovery: %+v", envtestDeployment(nn).Spec.Template.Spec.Containers[0].ReadinessProbe)

		app = envtestApp(nn)
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.ActiveRevision).To(Equal("rev-1"))
		serving := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionServing)
		Expect(serving).NotTo(BeNil())
		Expect(serving.Status).To(Equal(metav1.ConditionTrue))
		Expect(serving.Reason).To(Equal(appv1alpha1.ReasonReleaseServing), "a first release has no prior release")

		By("a second deploy rolls a new template, while the first release serves as the prior one")
		app.Spec.RestartedAt = "2026-11-09T00:00:00Z"
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcileToFixedPoint(run)
		second := envtestDeployment(nn).Spec.Template
		Expect(apiequality.Semantic.DeepEqual(second, first)).To(BeFalse(), "a real redeploy must roll")
		Expect(second.Labels[labelRevision]).To(Equal("rev-2"))
		app = envtestApp(nn)
		Expect(app.Status.ActiveRevision).To(Equal("rev-1"))
		serving = meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionServing)
		Expect(serving).NotTo(BeNil())
		Expect(serving.Status).To(Equal(metav1.ConditionTrue))
		Expect(serving.Reason).To(Equal(appv1alpha1.ReasonPriorReleaseServing))
		for _, probe := range probesOf(second.Spec.Containers[0]) {
			Expect(probe.TCPSocket).NotTo(BeNil(), "the retained HTTP choice needs no discovery probe")
		}
		// The process keeps Render's PORT through discovery and the next
		// release, whatever port it is served on (w4/615).
		Expect(first.Spec.Containers[0].Env).To(ContainElement(corev1.EnvVar{Name: "PORT", Value: "10000"}))
		Expect(second.Spec.Containers[0].Env).To(ContainElement(corev1.EnvVar{Name: "PORT", Value: "10000"}))
	})
})

// A first deploy of a web image whose server listens on a port its image does
// not declare (traefik/whoami, EXPOSE 80, listening on 10000) rolled two
// ReplicaSets: discovery moved the primary from 80 to 10000, and the probes'
// port and the container ports moved with it (w4/m350 t001; PORT already
// stays 10000, w4/615). Render's default health check is a TCP probe to any
// of the service's open ports, so the first release's template checks any
// open port, pins no container port, and discovery moves only the Services.
var _ = Describe("A first web image deploy on an undeclared port (w4/m350)", func() {
	const probeImage = "ghcr.io/bex-co/bex@sha256:1111"
	firstRelease := func(name string, mutate func(*appv1alpha1.App)) (types.NamespacedName, *AppReconciler, func() (ctrl.Result, error)) {
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, BackupHelperImage: probeImage,
			HTTPClient: imageConfigRegistry(GinkgoT(), `"80/tcp":{}`),
		}
		run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
			Spec: appv1alpha1.AppSpec{
				Image: "docker.io/traefik/whoami:v1.10", Type: appv1alpha1.TypeWebService,
				PortMode: appv1alpha1.PortModeWebImageV1, Replicas: 1,
				Env: []appv1alpha1.EnvVar{{Name: "WHOAMI_PORT_NUMBER", Value: "10000"}},
			},
		}
		if mutate != nil {
			mutate(app)
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(nn), run) })
		reconcileToFixedPoint(run)
		Expect(webImageHTTPSelectionPending(envtestApp(nn))).To(BeTrue(), "the test must exercise a pending discovery")
		return nn, r, run
	}
	// detect stands in for selectWebImageHTTP finding HTTP on 10000 after
	// probing the declared 80 (its own unit tests cover the probe and scan).
	detect := func(nn types.NamespacedName, run func() (ctrl.Result, error)) {
		app := envtestApp(nn)
		network := app.Status.ImageNetwork
		network.Ports, network.PrimaryPort, network.HTTPSelection = []int32{80, 10000}, 10000, appv1alpha1.HTTPSelectionDetected
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		reconcileToFixedPoint(run)
		markEnvtestDeploymentReady(nn)
		reconcileToFixedPoint(run)
	}

	It("rolls one template from dispatch to Running, and its Services target the detected port", func() {
		nn, r, run := firstRelease("first-deploy-undeclared-port", nil)
		first := envtestDeployment(nn).Spec.Template
		c := first.Spec.Containers[0]
		Expect(c.Ports).To(BeEmpty(), "a first release pins no container port while discovery may move it")
		for _, probe := range probesOf(c) {
			Expect(probe).NotTo(BeNil())
			Expect(healthProbeChecksOpenPort(probe.Exec)).To(BeTrue(), "probe %+v: want the any-open-port check", probe.ProbeHandler)
		}
		Expect(c.Env).To(ContainElement(corev1.EnvVar{Name: "PORT", Value: "10000"}))
		simulateTemplatePod(nn, "first", true)

		By("discovery choosing 10000 moves only the Services")
		detect(nn, run)
		Expect(apiequality.Semantic.DeepEqual(envtestDeployment(nn).Spec.Template, first)).To(BeTrue(),
			"the first deploy's pod template changed after discovery: %+v", envtestDeployment(nn).Spec.Template.Spec.Containers[0])
		assertImagePortService(nn, 10000)
		app := envtestApp(nn)
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.ActiveRevision).To(Equal("rev-1"))
		reconcileToFixedPoint(run)
		Expect(apiequality.Semantic.DeepEqual(envtestDeployment(nn).Spec.Template, first)).To(BeTrue(), "the served first release rolled again")

		By("a new image over the serving release checks any open port under w4/m320's hold")
		r.HTTPClient = imageConfigRegistry(GinkgoT(), `"80/tcp":{},"81/tcp":{}`)
		app.Spec.Image = "docker.io/traefik/whoami:v1.11"
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcileToFixedPoint(run)
		app = envtestApp(nn)
		Expect(webImageHTTPSelectionGuardsServing(app)).To(BeTrue())
		candidate := envtestDeployment(nn)
		Expect(candidate.Spec.Template.Labels[labelRevision]).To(Equal("rev-2"))
		Expect(candidate.Spec.Template.Spec.Containers[0].Ports).To(BeEmpty(), "discovery may still move the candidate's primary")
		for _, probe := range probesOf(candidate.Spec.Template.Spec.Containers[0]) {
			Expect(healthProbeChecksOpenPort(probe.Exec)).To(BeTrue(), "probe %+v: want the any-open-port check", probe.ProbeHandler)
		}
		svc := &corev1.Service{}
		Expect(k8sClient.Get(ctx, nn, svc)).To(Succeed())
		Expect(svc.Spec.Selector).To(HaveKeyWithValue(labelRevision, "rev-1"), "the Services pin the serving release until promotion")
		Expect(candidate.Spec.Strategy.RollingUpdate.MaxUnavailable.IntValue()).To(BeZero(), "the serving pods are held")
		Expect(candidate.Spec.MinReadySeconds).To(Equal(webImageHTTPSelectionHoldSeconds), "a Ready candidate is not available before promotion")
		held := candidate.Spec.Template

		By("discovery and promotion keep the candidate's template: one new instance per image change")
		simulateTemplatePod(nn, "second", true)
		detect(nn, run)
		Expect(apiequality.Semantic.DeepEqual(envtestDeployment(nn).Spec.Template, held)).To(BeTrue(),
			"discovery rolled the candidate's template a second time: %+v", envtestDeployment(nn).Spec.Template.Spec.Containers[0])
		assertImagePortService(nn, 10000)
		app = envtestApp(nn)
		Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(app.Status.ActiveRevision).To(Equal("rev-2"), "the candidate's one template was promoted")
		reconcileToFixedPoint(run)
		Expect(apiequality.Semantic.DeepEqual(envtestDeployment(nn).Spec.Template, held)).To(BeTrue(), "the promoted release rolled again")
	})

	It("keeps the check on the port discovery would choose for a service with a Health Check Path (w22/m1236)", func() {
		nn, _, run := firstRelease("first-deploy-undeclared-health", func(a *appv1alpha1.App) { a.Spec.HealthCheckPath = "/health" })
		first := envtestDeployment(nn).Spec.Template
		simulateTemplatePod(nn, "first", true)
		detect(nn, run)
		Expect(apiequality.Semantic.DeepEqual(envtestDeployment(nn).Spec.Template, first)).To(BeTrue(),
			"choosing 10000 changed the template: %+v", envtestDeployment(nn).Spec.Template.Spec.Containers[0])
		Expect(first.Spec.Containers[0].Ports).To(BeEmpty())
		for _, probe := range probesOf(first.Spec.Containers[0]) {
			path, _, port, ok := healthProbeExecArgs(probe.Exec)
			Expect(ok).To(BeTrue())
			Expect(path).To(Equal("/health"))
			Expect(port).To(BeZero())
			declared, discovers := healthProbeDiscoveryPorts(probe.Exec)
			Expect(discovers).To(BeTrue())
			Expect(declared).To(Equal([]int32{80}), "the ports the release was projected with, not 80 and the chosen 10000")
		}
	})
})

// A web image deploy with a Health Check Path whose image declares a port
// nothing listens on below the one its server answers on (w22/m1236) checks
// its path on the port discovery would choose. The candidate turns Ready on
// its real port, the look at Ready chooses that port before the grace, and
// the template does not change when it is chosen, so each deploy, the first
// and a rolling one, rolls one ReplicaSet. Before, the check ran on the
// provisional primary: the candidate stayed unready until the grace, and
// choosing the port moved the check and the container ports, rolling a second.
var _ = Describe("A web image deploy with a Health Check Path (w22/m1236)", func() {
	It("chooses its port at Ready and rolls one template per deploy", func() {
		const probeImage = "ghcr.io/bex-co/bex@sha256:1111"
		closed, served := closedBelowHTTPPort()
		exposed := func(ports ...int32) string {
			keys := make([]string, len(ports))
			for i, port := range ports {
				keys[i] = fmt.Sprintf(`"%d/tcp":{}`, port)
			}
			return strings.Join(keys, ",")
		}
		nn := types.NamespacedName{Name: "health-path-discovered-port", Namespace: "default"}
		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, BackupHelperImage: probeImage,
			HTTPClient: imageConfigRegistry(GinkgoT(), exposed(closed, served)),
			Listeners:  &cannedListeners{open: []int{int(served)}},
		}
		run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
			Spec: appv1alpha1.AppSpec{
				Image: "docker.io/traefik/whoami:v1.10", Type: appv1alpha1.TypeWebService,
				PortMode: appv1alpha1.PortModeWebImageV1, Replicas: 1, HealthCheckPath: "/health",
			},
		})).To(Succeed())
		DeferCleanup(func() { deleteOwner(ctx, envtestApp(nn), run) })

		deploy := func(hash, revision string) {
			GinkgoHelper()
			reconcileToFixedPoint(run)
			Expect(webImageHTTPSelectionPending(envtestApp(nn))).To(BeTrue(), "the test must exercise a pending discovery")
			template := envtestDeployment(nn).Spec.Template
			Expect(template.Labels[labelRevision]).To(Equal(revision))
			c := template.Spec.Containers[0]
			Expect(c.Ports).To(BeEmpty(), "discovery may still move the primary")
			for _, probe := range probesOf(c) {
				declared, ok := healthProbeDiscoveryPorts(probe.Exec)
				Expect(ok).To(BeTrue(), "probe %+v: want the check on the port discovery would choose", probe.ProbeHandler)
				Expect(declared).To(Equal([]int32{closed, served}))
			}

			By("the candidate is Ready on its real port, which the look at Ready chooses before the grace")
			startCandidate(nn, hash)
			reconcileToFixedPoint(run)
			network := envtestApp(nn).Status.ImageNetwork
			Expect(network.HTTPSelection).To(Equal(appv1alpha1.HTTPSelectionDetected))
			Expect(network.PrimaryPort).To(Equal(served))
			markEnvtestDeploymentReady(nn)
			reconcileToFixedPoint(run)

			By("choosing the port and going live leave the template: one ReplicaSet")
			Expect(apiequality.Semantic.DeepEqual(envtestDeployment(nn).Spec.Template, template)).To(BeTrue(),
				"the deploy's pod template changed: %+v", envtestDeployment(nn).Spec.Template.Spec.Containers[0])
			app := envtestApp(nn)
			Expect(app.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
			Expect(app.Status.ActiveRevision).To(Equal(revision))
			assertImagePortService(nn, served)
		}

		deploy("first", "rev-1")

		By("a new image over the serving release")
		r.HTTPClient = imageConfigRegistry(GinkgoT(), exposed(served, closed))
		app := envtestApp(nn)
		app.Spec.Image = "docker.io/traefik/whoami:v1.11"
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		deploy("second", "rev-2")
	})
})

// closedBelowHTTPPort is two loopback ports, the lower one nothing listens on
// and the higher one answering HTTP 200 for as long as the spec runs.
func closedBelowHTTPPort() (closed, served int32) {
	GinkgoHelper()
	ls := make([]net.Listener, 0, 2)
	for range 2 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())
		ls = append(ls, l)
	}
	slices.SortFunc(ls, func(a, b net.Listener) int { return a.Addr().(*net.TCPAddr).Port - b.Addr().(*net.TCPAddr).Port })
	Expect(ls[0].Close()).To(Succeed())
	go func() { _ = http.Serve(ls[1], http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {})) }()
	DeferCleanup(func() { _ = ls[1].Close() })
	return int32(ls[0].Addr().(*net.TCPAddr).Port), int32(ls[1].Addr().(*net.TCPAddr).Port)
}

// startCandidate writes the pod of the Deployment's current template as the
// kubelet would a second after its app container started and passed its
// check: Running and Ready on the loopback address the spec's listeners serve.
func startCandidate(nn types.NamespacedName, hash string) {
	GinkgoHelper()
	pod := simulateTemplatePod(nn, hash, true)
	Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(pod), pod)).To(Succeed())
	pod.Status.Phase, pod.Status.PodIP = corev1.PodRunning, "127.0.0.1"
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name: appContainerName, Image: "whoami", ImageID: "whoami", Ready: true, Started: new(true),
		State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(time.Now().Add(-time.Second))}},
	}}
	Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
}
