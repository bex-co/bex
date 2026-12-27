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
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The two credentials scripts/operator-kubeconfig.sh mints, minted by it from
// the deployed manifest and used against a real API server
// (docs/ADR019-infra-credentials.md).
var _ = Describe("Operator credentials", func() {
	const (
		manifest  = "../../../../deploy/gitops/base/operator-daytoday-rbac.yaml"
		script    = "../../../../scripts/operator-kubeconfig.sh"
		dayToDay  = "bex-operator-day-to-day"
		policy    = "bex-operator-exec-namespaces"
		workspace = "tea-00000000000000000000"
	)
	sessions := []string{"exec", "attach", "portforward"}
	verbs := []string{"GET", "POST"}
	var dir string

	// mint runs the script as an administrator and returns the kubeconfig's
	// path beside the script's own verdict.
	mint := func(args ...string) (string, string, error) {
		GinkgoHelper()
		out := filepath.Join(dir, "minted.kubeconfig")
		kubectl, err := filepath.Abs(testEnv.ControlPlane.KubectlPath)
		Expect(err).NotTo(HaveOccurred())
		cmd := exec.CommandContext(ctx, "bash", append(append([]string{script}, args...), out)...)
		cmd.Env = append(os.Environ(), "KUBECONFIG="+filepath.Join(dir, "admin.kubeconfig"), "BEX_OPERATOR_TOKEN_TTL=",
			"PATH="+filepath.Dir(kubectl)+string(os.PathListSeparator)+os.Getenv("PATH"))
		output, err := cmd.CombinedOutput()
		return out, string(output), err
	}
	// credential mints one and returns a client that uses it, with its lifetime.
	credential := func(args ...string) (*kubernetes.Clientset, time.Duration) {
		GinkgoHelper()
		var path string
		// The role and its binding take effect a moment after they are created.
		Eventually(func() error {
			minted, output, err := mint(args...)
			path = minted
			AddReportEntry("operator-kubeconfig.sh", output, ReportEntryVisibilityFailureOrVerbose)
			return err
		}, time.Minute, 200*time.Millisecond).Should(Succeed())
		config, err := clientcmd.BuildConfigFromFlags("", path)
		Expect(err).NotTo(HaveOccurred())
		config.QPS = -1 // hundreds of session requests to a local API server
		payload, err := base64.RawURLEncoding.DecodeString(strings.Split(config.BearerToken, ".")[1])
		Expect(err).NotTo(HaveOccurred())
		var claims struct{ Iat, Exp int64 }
		Expect(json.Unmarshal(payload, &claims)).To(Succeed())
		clientset, err := kubernetes.NewForConfig(config)
		Expect(err).NotTo(HaveOccurred())
		return clientset, time.Duration(claims.Exp-claims.Iat) * time.Second
	}
	// open asks for a session on a Pod no node runs: an admitted request ends
	// as "does not have a host assigned", a refused one as Forbidden.
	open := func(c *kubernetes.Clientset, verb, namespace, pod, session string) error {
		request := c.CoreV1().RESTClient().Verb(verb).Namespace(namespace).Resource("pods").Name(pod).SubResource(session)
		if session != "portforward" {
			request = request.VersionedParams(&corev1.PodExecOptions{Command: []string{"true"}, Stdout: true}, scheme.ParameterCodec)
		}
		return request.Do(ctx).Error()
	}
	admitted := MatchError(ContainSubstring("does not have a host assigned"))

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "admin.kubeconfig"), testEnv.KubeConfig, 0o600)).To(Succeed())
		for _, object := range yamlObjects(manifest) {
			Expect(k8sClient.Create(ctx, object)).To(Succeed(), object.GetName())
			DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, object))).To(Succeed()) })
		}
	})

	It("open a session only with the session credential, and only where the policy opens one", func() {
		everyday, lifetime := credential()
		Expect(lifetime).To(Equal(12 * time.Hour))
		session, lifetime := credential("--exec")
		Expect(lifetime).To(Equal(time.Hour))
		Eventually(func() error { return open(session, "POST", "kube-system", "web", "exec") }, 20*time.Second, 100*time.Millisecond).
			Should(MatchError(ContainSubstring(policy)), "the policy must become active")

		// check creates the Pod and asks each credential for every kind of
		// session in it: the session credential opens those in opens alone.
		check := func(namespace, name string, opens []string) {
			GinkgoHelper()
			Expect(client.IgnoreAlreadyExists(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}))).To(Succeed())
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "example.invalid/app:1"}}}}
			Expect(k8sClient.Create(ctx, pod)).To(Succeed(), namespace+"/"+name)
			DeferCleanup(func() { Expect(k8sClient.Delete(ctx, pod, client.GracePeriodSeconds(0))).To(Succeed()) })
			for _, subresource := range sessions {
				for _, verb := range verbs {
					label := verb + " " + subresource + " in " + namespace + "/" + name
					Expect(open(everyday, verb, namespace, name, subresource)).To(Satisfy(apierrors.IsForbidden), label)
					err := open(session, verb, namespace, name, subresource)
					if slices.Contains(opens, subresource) {
						Expect(err).To(admitted, label)
						continue
					}
					Expect(err).To(Satisfy(apierrors.IsForbidden), label)
					Expect(err).To(MatchError(ContainSubstring(policy)), label)
				}
			}
		}

		By("opening every kind in bex-system's services and where customers' code runs")
		for _, name := range []string{"bex-api-6c9f7d5b8-x2k4q", "bex-controller-manager-5d8f6c7b9-t7w3z", "bex-db-1"} {
			check("bex-system", name, sessions)
		}
		for _, namespace := range []string{workspace, workspace + "-sandbox"} {
			check(namespace, "web", sessions)
		}

		By("opening only a port-forward in monitoring, where people reach Prometheus, Loki and Grafana")
		forward := []string{"portforward"}
		for _, name := range []string{"prometheus-server-7b5c9d6f8-m4n8p", "prometheus-alertmanager-0", "grafana-84d7c6b5f-r6v2j",
			"loki-0", "prometheus-kube-state-metrics-6d7f8c9b5-k2m4n"} {
			check("monitoring", name, forward)
		}

		By("opening none in another platform namespace, one nobody has listed, or a name like a workspace's")
		for _, namespace := range []string{"kube-system", "secrets", "auth", "bex-sfs", "argocd", "bex-capi", "capi-system",
			"capi-kubeadm-bootstrap-system", "capi-kubeadm-control-plane-system", "caph-system",
			"traefik", "opensandbox-system", "opensandbox-snapshot", "kpack", "cnpg-system", "cert-manager",
			"dashboard", "bex-registry", "bex-build", "default",
			"not-listed-yet", workspace + "-other", "not-" + workspace} {
			check(namespace, "web", nil)
		}

		By("opening none in a Pod with its node's privileges, which the same name in a workspace is not")
		for name, namespace := range map[string]string{"bex-oidc-csi-7xk2p": "bex-system", "bex-egress-meter-q4n8d": "bex-system",
			"bex-listener-reader-b9r6t": "bex-system", "etcd-metrics-c3f7h": "monitoring", "log-shipper-v8x2z": "monitoring",
			"prometheus-prometheus-node-exporter-j5q9w": "monitoring"} {
			check(namespace, name, nil)
			Expect(open(session, "POST", namespace, name, "portforward")).To(MatchError(ContainSubstring("a Pod with its node's privileges")), name)
			check(workspace, name, sessions)
		}

		By("leaving each credential the rest of its work and no more")
		pods := metav1.DeleteOptions{DryRun: []string{metav1.DryRunAll}}
		Expect(everyday.CoreV1().Pods(workspace).GetLogs("web", &corev1.PodLogOptions{}).Do(ctx).Error()).NotTo(Satisfy(apierrors.IsForbidden))
		Expect(everyday.CoreV1().Pods(workspace).Delete(ctx, "web", pods)).To(Succeed())
		Expect(session.CoreV1().Pods(workspace).Delete(ctx, "web", pods)).To(Satisfy(apierrors.IsForbidden))
		_, err := session.CoreV1().Secrets(workspace).List(ctx, metav1.ListOptions{})
		Expect(err).To(Satisfy(apierrors.IsForbidden))
	})

	It("are not minted for a day-to-day role that opens sessions", func() {
		credential()
		var role rbacv1.ClusterRole
		Expect(k8sClient.Get(ctx, client.ObjectKey{Name: dayToDay}, &role)).To(Succeed())
		for _, subresource := range sessions {
			for _, verb := range []string{"get", "create"} {
				widened := role.DeepCopy()
				widened.ResourceVersion = ""
				widened.Rules = append(widened.Rules, rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"pods/" + subresource}, Verbs: []string{verb}})
				Expect(k8sClient.Update(ctx, widened)).To(Succeed())
				var path, output string
				Eventually(func() error {
					var err error
					path, output, err = mint()
					return err
				}, time.Minute, 200*time.Millisecond).ShouldNot(Succeed(), "%s pods/%s", verb, subresource)
				Expect(output).To(ContainSubstring("can it %s pods/%s?", verb, subresource))
				Expect(path).NotTo(BeAnExistingFile())
			}
		}
	})
})
