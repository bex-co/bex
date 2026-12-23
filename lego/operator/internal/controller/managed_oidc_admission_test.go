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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w41/m9, docs/ADR116-managed-oidc.md D9 amendment: bex-operator-workloads
// admits the Managed OIDC driver's volume, read-only, in every workload kind
// that carries it (an instance's Deployment, a cron run's CronJob, a
// pre-deploy Job), and refuses any other CSI driver and a writable one.
var _ = Describe("Managed OIDC volume admission (w41/m9)", func() {
	It("admits managed-oidc.csi.bex.co read-only and refuses another driver or a writable one", func() {
		const workspace, roleName = "tea-00000000000000000000", "bex-operator-oidc-csi-admission"
		env := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
		DeferCleanup(env.Stop)
		config, err := env.Start()
		Expect(err).NotTo(HaveOccurred())
		config.QPS, config.Burst = 100, 200
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		for _, object := range yamlObjects("../../../../deploy/gitops/base/operator-workload-admission.yaml") {
			Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
		}
		Expect(admin.Create(ctx, &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: roleName}, Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{"apps"}, Resources: []string{"deployments"}, Verbs: []string{"*"}},
			{APIGroups: []string{"batch"}, Resources: []string{"jobs", "cronjobs"}, Verbs: []string{"*"}},
		}})).To(Succeed())
		Expect(admin.Create(ctx, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: roleName},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: roleName},
			Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: operatorIdentity}}})).To(Succeed())
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: workspace, Labels: map[string]string{
			"app.kubernetes.io/managed-by": "bex-controlplane", "app.kubernetes.io/part-of": "bex",
			"app.bex.co/regime": "hosting", labelWorkspace: workspace,
		}}})).To(Succeed())
		operatorConfig := rest.CopyConfig(config)
		operatorConfig.Impersonate.UserName = operatorIdentity
		operator, err := client.New(operatorConfig, client.Options{Scheme: admin.Scheme()})
		Expect(err).NotTo(HaveOccurred())

		withVolume := func(workload client.Object, csi *corev1.CSIVolumeSource) client.Object {
			fresh := admissionFreshWorkload(workload)
			tmpl := admissionPodTemplate(fresh)
			tmpl.Spec.Volumes = append(tmpl.Spec.Volumes, corev1.Volume{Name: managedOIDCVolumeName, VolumeSource: corev1.VolumeSource{CSI: csi}})
			return fresh
		}
		attrs := map[string]string{appv1alpha1.ManagedOIDCCSIProviders: "aws"}
		ours := &corev1.CSIVolumeSource{Driver: appv1alpha1.ManagedOIDCCSIDriver, ReadOnly: new(true), VolumeAttributes: attrs}
		writable := &corev1.CSIVolumeSource{Driver: appv1alpha1.ManagedOIDCCSIDriver, VolumeAttributes: attrs}
		other := &corev1.CSIVolumeSource{Driver: "secrets-store.csi.k8s.io", ReadOnly: new(true)}
		refused := MatchError(ContainSubstring("may mount no CSI volume but managed-oidc.csi.bex.co's"))

		kinds := map[string]bool{}
		for _, workload := range admissionTierWorkloads(workspace, "", "free") {
			name := fmt.Sprintf("%T %s", workload, workload.GetName())
			kinds[fmt.Sprintf("%T", workload)] = true
			// The policy takes effect a moment after it is created.
			Eventually(func() error { return operator.Create(ctx, withVolume(workload, other), client.DryRunAll) }, 20*time.Second, 100*time.Millisecond).
				Should(refused, name+" another driver")
			Expect(operator.Create(ctx, withVolume(workload, writable), client.DryRunAll)).To(refused, name+" writable")
			Expect(operator.Create(ctx, withVolume(workload, ours), client.DryRunAll)).To(Succeed(), name+" with the driver's volume")
		}
		Expect(kinds).To(HaveLen(3), "a Deployment, a CronJob and a Job: %v", kinds)
	})
})
