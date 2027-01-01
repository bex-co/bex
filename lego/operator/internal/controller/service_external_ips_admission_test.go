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
	"cmp"
	"fmt"
	"slices"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// serviceExternalIPsRule is bex-service-external-ips' message.
const serviceExternalIPsRule = "a Service takes no external IP it did not already have"

// The deployed bex-service-external-ips policy gives no Service an external IP
// it did not already have, whoever writes it: the operator in a workspace, the
// OpenSandbox server in a sandbox namespace with the rights the
// NamespaceReconciler binds it there, and an administrator.
var _ = Describe("Service external IP admission", func() {
	It("gives no writer's Service an external IP it did not already have", func() {
		const (
			workspace     = "tea-00000000000000000000"
			sandbox       = workspace + "-sandbox"
			sandboxServer = "system:serviceaccount:opensandbox-system:opensandbox-server"
		)
		env := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
		DeferCleanup(env.Stop)
		config, err := env.Start()
		Expect(err).NotTo(HaveOccurred())
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		as := func(user string) client.Client {
			GinkgoHelper()
			impersonated := rest.CopyConfig(config)
			impersonated.Impersonate.UserName = user
			c, err := client.New(impersonated, client.Options{Scheme: admin.Scheme()})
			Expect(err).NotTo(HaveOccurred())
			return c
		}
		service := func(namespace, name string, externalIPs ...string) *corev1.Service {
			return &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
				Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 80}}, ExternalIPs: externalIPs}}
		}
		for _, name := range []string{workspace, sandbox} {
			Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}})).To(Succeed())
		}
		// One stored before the policy, as a Service made before it would be.
		exposed := service(workspace, "exposed", "192.0.2.1")
		Expect(admin.Create(ctx, exposed)).To(Succeed())

		// Each writer's own rights, so that a refusal is the policy's and not RBAC's.
		for _, object := range yamlObjects(operatorRoleFile) {
			Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
		}
		Expect(admin.Create(ctx, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "manager-role"},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "manager-role"},
			Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: operatorIdentity}}})).To(Succeed())
		for _, object := range yamlObjects("../../../../deploy/gitops/base/tenant-namespace-clusterroles.yaml") {
			if object.GetName() == "bex-tenant-sandbox-server" {
				Expect(admin.Create(ctx, object)).To(Succeed())
			}
		}
		Expect(admin.Create(ctx, &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "bex-tenant-sandbox-server", Namespace: sandbox},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "bex-tenant-sandbox-server"},
			Subjects: []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: "opensandbox-server", Namespace: "opensandbox-system"}}})).To(Succeed())

		for _, object := range yamlObjects("../../../../deploy/gitops/base/service-external-ips-admission.yaml") {
			Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
		}
		Eventually(func() string {
			return operatorRefusal(admin.Create(ctx, service(workspace, "probe", "192.0.2.1"), client.DryRunAll))
		}, 20*time.Second, 100*time.Millisecond).Should(Equal(serviceExternalIPsRule), "the binding must become active")

		var wrong []string
		verdict := func(name string, err error, want string) {
			if got := operatorRefusal(err); got != want {
				wrong = append(wrong, fmt.Sprintf("%s: %s", name, cmp.Or(got, "admitted")))
			}
		}
		writers := []struct {
			name, namespace string
			client          client.Client
		}{
			{"the operator", workspace, as(operatorIdentity)},
			{"the OpenSandbox server", sandbox, as(sandboxServer)},
			{"an administrator", workspace, admin},
		}
		for i, writer := range writers {
			c, ns := writer.client, writer.namespace
			verdict(writer.name+" creating a Service", c.Create(ctx, service(ns, "new"), client.DryRunAll), "")
			verdict(writer.name+" creating one with an external IP", c.Create(ctx, service(ns, "new", "192.0.2.1"), client.DryRunAll), serviceExternalIPsRule)
			stored := service(ns, fmt.Sprintf("stored-%d", i))
			Expect(admin.Create(ctx, stored)).To(Succeed())
			stored.Spec.ExternalIPs = []string{"192.0.2.1"}
			verdict(writer.name+" giving a stored one an external IP", c.Update(ctx, stored, client.DryRunAll), serviceExternalIPsRule)
		}

		By("letting a Service keep or drop the external IPs it has, and take no other")
		for name, change := range map[string]struct {
			ips  []string
			rule string
		}{
			"keeping its external IP": {[]string{"192.0.2.1"}, ""},
			"dropping it":             {nil, ""},
			"adding a second":         {[]string{"192.0.2.1", "192.0.2.2"}, serviceExternalIPsRule},
			"swapping it for another": {[]string{"192.0.2.2"}, serviceExternalIPsRule},
		} {
			for _, writer := range writers {
				if writer.namespace != exposed.Namespace {
					continue
				}
				current := &corev1.Service{}
				Expect(admin.Get(ctx, client.ObjectKeyFromObject(exposed), current)).To(Succeed())
				current.Labels = map[string]string{"admission-test": "update"}
				current.Spec.ExternalIPs = change.ips
				verdict(writer.name+" updating one that has an external IP, "+name, writer.client.Update(ctx, current, client.DryRunAll), change.rule)
			}
		}
		slices.Sort(wrong)
		Expect(wrong).To(BeEmpty(), "each Service that takes an external IP must be refused, and the others admitted")
	})
})
