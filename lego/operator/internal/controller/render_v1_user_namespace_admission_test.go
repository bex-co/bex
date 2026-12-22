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
	"slices"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var _ = Describe("render-v1 user namespace admission", func() {
	It("holds production's render-v1 workloads to a user namespace and leaves every other one, and the base, as they are", func() {
		const workspace, policyName = "tea-00000000000000000000", "bex-operator-render-v1-user-namespace"
		env := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
		DeferCleanup(env.Stop)
		config, err := env.Start()
		Expect(err).NotTo(HaveOccurred())
		config.QPS, config.Burst = 100, 200
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		apply := func(path string) {
			GinkgoHelper()
			for _, object := range yamlObjects(path) {
				Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
			}
		}
		apply("../../../../deploy/gitops/base/operator-workload-admission.yaml")
		Expect(admin.Create(ctx, &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: policyName}, Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{"apps"}, Resources: []string{"deployments"}, Verbs: []string{"*"}},
			{APIGroups: []string{"batch"}, Resources: []string{"jobs", "cronjobs"}, Verbs: []string{"*"}},
		}})).To(Succeed())
		Expect(admin.Create(ctx, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: policyName},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: policyName},
			Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: operatorIdentity}}})).To(Succeed())
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: workspace, Labels: map[string]string{
			"app.kubernetes.io/managed-by": "bex-controlplane", "app.kubernetes.io/part-of": "bex",
			"app.bex.co/regime": "hosting", labelWorkspace: workspace,
		}}})).To(Succeed())
		operatorConfig := rest.CopyConfig(config)
		operatorConfig.Impersonate.UserName = operatorIdentity
		operator, err := client.New(operatorConfig, client.Options{Scheme: admin.Scheme()})
		Expect(err).NotTo(HaveOccurred())

		scenario := func(workload client.Object) string { return fmt.Sprintf("%T %s", workload, workload.GetName()) }
		renderV1 := func(workload client.Object) bool {
			return admissionPodTemplate(workload).Labels[execution.LabelContainerPolicy] == appv1alpha1.ContainerPolicyRenderV1
		}
		create := func(workload client.Object) error {
			return operator.Create(ctx, admissionFreshWorkload(workload), client.DryRunAll)
		}

		// Local and self-hosted installs run the base with the setting off.
		// What they write there is what production refuses, so nothing is
		// refused for a reason of its own.
		unset := admissionTierWorkloads(workspace, appv1alpha1.ContainerPolicyRenderV1, "free")
		unset = slices.DeleteFunc(unset, func(w client.Object) bool {
			users := admissionPodTemplate(w).Spec.HostUsers
			return !renderV1(w) || users != nil // a pre-deploy pod always has one
		})
		kinds := map[string]bool{}
		for _, workload := range unset {
			kinds[fmt.Sprintf("%T", workload)] = true
			Eventually(func() error { return create(workload) }, 20*time.Second, 100*time.Millisecond).Should(Succeed(), "base: "+scenario(workload))
		}
		Expect(kinds).To(HaveLen(3), "a Deployment, a CronJob and a Job: %v", kinds)

		apply("../../../../deploy/gitops/overlays/prod/render-v1-user-namespace-admission.yaml")
		refused := MatchError(ContainSubstring(policyName))
		for _, workload := range unset {
			Eventually(func() error { return create(workload) }, 20*time.Second, 100*time.Millisecond).Should(refused, scenario(workload))
			host := admissionFreshWorkload(workload)
			admissionPodTemplate(host).Spec.HostUsers = new(true)
			Expect(create(host)).To(refused, scenario(workload)+" on the host's users")
		}

		for _, policy := range []string{appv1alpha1.ContainerPolicyRenderV1, appv1alpha1.ContainerPolicyImageV1, appv1alpha1.ContainerPolicyStrictV1, ""} {
			for _, projected := range admissionTierWorkloads(workspace, policy, "free", "*") {
				workload := admissionFreshWorkload(projected)
				Expect(operator.Create(ctx, workload)).To(Succeed(), scenario(workload))
				workload.SetAnnotations(map[string]string{"admission-test": "valid-update"})
				Expect(operator.Update(ctx, workload)).To(Succeed(), scenario(workload))
				if _, job := workload.(*batchv1.Job); !job && renderV1(workload) {
					dropped := workload.DeepCopyObject().(client.Object)
					admissionPodTemplate(dropped).Spec.HostUsers = nil
					Expect(operator.Update(ctx, dropped, client.DryRunAll)).To(refused, scenario(workload)+" losing the field")
				}
				Expect(operator.Delete(ctx, workload)).To(Succeed(), scenario(workload))
			}
		}
	})
})
