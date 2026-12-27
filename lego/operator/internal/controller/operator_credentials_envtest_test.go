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

	It("open a session only with the session credential, and never in an administrative namespace or a node agent", func() {
		administrative := []string{"kube-system", "secrets", "auth", "bex-sfs", "argocd", "bex-capi", "capi-system",
			"capi-kubeadm-bootstrap-system", "capi-kubeadm-control-plane-system", "caph-system"}
		// A Pod of each bex-system DaemonSet that holds its node's privileges,
		// named as its controller names it.
		nodeAgents := []string{"bex-oidc-csi-7xk2p", "bex-egress-meter-q4n8d", "bex-listener-reader-b9r6t"}
		createPod := func(namespace, name string) {
			GinkgoHelper()
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "example.invalid/app:1"}}}}
			Expect(k8sClient.Create(ctx, pod)).To(Succeed(), namespace+"/"+name)
			DeferCleanup(func() { Expect(k8sClient.Delete(ctx, pod, client.GracePeriodSeconds(0))).To(Succeed()) })
		}
		for _, namespace := range append([]string{"bex-system", workspace}, administrative...) {
			Expect(client.IgnoreAlreadyExists(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}))).To(Succeed())
			createPod(namespace, "web")
		}
		for _, pod := range nodeAgents {
			createPod("bex-system", pod)
			// The same name in a workspace is no node agent.
			createPod(workspace, pod)
		}

		everyday, lifetime := credential()
		Expect(lifetime).To(Equal(12 * time.Hour))
		session, lifetime := credential("--exec")
		Expect(lifetime).To(Equal(time.Hour))
		Eventually(func() error { return open(session, "POST", "kube-system", "web", "exec") }, 20*time.Second, 100*time.Millisecond).
			Should(MatchError(ContainSubstring(policy)), "the policy must become active")

		for _, subresource := range sessions {
			for _, verb := range verbs {
				for _, namespace := range []string{"bex-system", workspace} {
					label := verb + " " + subresource + " in " + namespace
					Expect(open(session, verb, namespace, "web", subresource)).To(admitted, label)
					err := open(everyday, verb, namespace, "web", subresource)
					Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%s: %v", label, err)
				}
				for _, namespace := range administrative {
					err := open(session, verb, namespace, "web", subresource)
					Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%s %s in %s: %v", verb, subresource, namespace, err)
					Expect(err).To(MatchError(ContainSubstring(policy)), namespace)
				}
				for _, pod := range nodeAgents {
					label := verb + " " + subresource + " in " + pod
					err := open(session, verb, "bex-system", pod, subresource)
					Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%s: %v", label, err)
					Expect(err).To(MatchError(ContainSubstring(policy)), label)
					Expect(err).To(MatchError(ContainSubstring("a Pod with its node's privileges")), label)
					Expect(open(session, verb, workspace, pod, subresource)).To(admitted, label+" in a workspace")
				}
			}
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
