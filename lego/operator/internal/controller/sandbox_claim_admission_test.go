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
	"bytes"
	"io"
	"os"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// w6/m888 (ADR104 § Shared filesystems): the deployed bex-sandbox-claims
// policy lets a sandbox namespace hold only its shared-filesystems claim on
// bex-sfs, ReadWriteMany and naming no volume, data source or selector, lets
// only the PV controller bind it, and keeps bex-sfs out of every other
// namespace. It judges the class Kubernetes itself reads. bex-sfs provisions a
// claim as its own namespace's directory of the store, so no claim can reach
// another workspace's data.
var _ = Describe("Sandbox claim admission", func() {
	It("admits only the shared-filesystems claim on bex-sfs in sandbox namespaces and bex-sfs nowhere else", func() {
		admissionEnv := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
		DeferCleanup(admissionEnv.Stop)
		config, err := admissionEnv.Start()
		Expect(err).NotTo(HaveOccurred())
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())

		const (
			sandbox    = "tea-00000000000000000000-sandbox"
			workspace  = "tea-00000000000000000000"
			sfs        = "bex-sfs"
			binderName = "persistent-volume-binder"
			binderUser = "system:serviceaccount:kube-system:" + binderName
		)
		for _, ns := range []*corev1.Namespace{
			{ObjectMeta: metav1.ObjectMeta{Name: sandbox, Labels: map[string]string{"app.bex.co/regime": "sandbox"}}},
			{ObjectMeta: metav1.ObjectMeta{Name: workspace}},
		} {
			Expect(admin.Create(ctx, ns)).To(Succeed())
		}
		type claimSpec struct {
			class       *string
			modes       []corev1.PersistentVolumeAccessMode
			volumeName  string
			dataSource  *corev1.TypedLocalObjectReference
			dataSrcRef  *corev1.TypedObjectReference
			selector    *metav1.LabelSelector
			noClassName bool
		}
		claim := func(namespace, name string, s claimSpec) *corev1.PersistentVolumeClaim {
			class := s.class
			if class == nil && !s.noClassName {
				class = new(sfs)
			}
			modes := s.modes
			if modes == nil {
				modes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}
			}
			return &corev1.PersistentVolumeClaim{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
				Spec: corev1.PersistentVolumeClaimSpec{
					StorageClassName: class,
					AccessModes:      modes,
					VolumeName:       s.volumeName,
					DataSource:       s.dataSource,
					DataSourceRef:    s.dataSrcRef,
					Selector:         s.selector,
					Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{
						corev1.ResourceStorage: resource.MustParse("1Gi"),
					}},
				},
			}
		}
		refused := func(err error) bool {
			return apierrors.IsForbidden(err) && strings.Contains(err.Error(), "bex-sandbox-claims")
		}

		// Claims a sandbox namespace held before the policy: one on another
		// class, one with no class.
		legacy := claim(sandbox, "legacy", claimSpec{class: new("hcloud-volumes"), modes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}})
		legacyNoClass := claim(sandbox, "legacy-no-class", claimSpec{noClassName: true, modes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}})
		Expect(admin.Create(ctx, legacy)).To(Succeed())
		Expect(admin.Create(ctx, legacyNoClass)).To(Succeed())

		data, err := os.ReadFile("../../../../deploy/gitops/base/sandbox-claim-admission.yaml")
		Expect(err).NotTo(HaveOccurred())
		decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
		for {
			object := &unstructured.Unstructured{}
			if err := decoder.Decode(object); err == io.EOF {
				break
			} else {
				Expect(err).NotTo(HaveOccurred())
			}
			Expect(admin.Create(ctx, object)).To(Succeed())
		}

		// The binding takes a moment to apply: wait until bex-sfs is refused
		// outside a sandbox namespace.
		Eventually(func() bool {
			return refused(admin.Create(ctx, claim(workspace, "shared-filesystems", claimSpec{}), client.DryRunAll))
		}, 20*time.Second, 100*time.Millisecond).Should(BeTrue(), "bex-sfs must be refused outside a sandbox namespace once the binding is active")

		By("refusing every other claim in a sandbox namespace")
		for name, bad := range map[string]*corev1.PersistentVolumeClaim{
			"another name on bex-sfs":    claim(sandbox, "data", claimSpec{}),
			"another class":              claim(sandbox, "shared-filesystems", claimSpec{class: new("hcloud-volumes")}),
			"no class":                   claim(sandbox, "shared-filesystems", claimSpec{noClassName: true}),
			"ReadWriteOnce":              claim(sandbox, "shared-filesystems", claimSpec{modes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}}),
			"ReadWriteMany and more":     claim(sandbox, "shared-filesystems", claimSpec{modes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany, corev1.ReadOnlyMany}}),
			"a volume named at creation": claim(sandbox, "shared-filesystems", claimSpec{volumeName: "pvc-another-workspace"}),
			"a data source": claim(sandbox, "shared-filesystems", claimSpec{dataSource: &corev1.TypedLocalObjectReference{
				Kind: "PersistentVolumeClaim", Name: "legacy",
			}}),
			"a data source reference": claim(sandbox, "shared-filesystems", claimSpec{dataSrcRef: &corev1.TypedObjectReference{
				Kind: "PersistentVolumeClaim", Name: "legacy",
			}}),
			"a selector": claim(sandbox, "shared-filesystems", claimSpec{selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{"bex.co/workspace": "tea-11111111111111111111"},
			}}),
		} {
			Expect(refused(admin.Create(ctx, bad, client.DryRunAll))).To(BeTrue(), name)
		}

		By("judging the class Kubernetes reads: the beta annotation before spec.storageClassName")
		annotated := func(c *corev1.PersistentVolumeClaim, class string) *corev1.PersistentVolumeClaim {
			c.Annotations = map[string]string{corev1.BetaStorageClassAnnotation: class}
			return c
		}
		for name, bad := range map[string]*corev1.PersistentVolumeClaim{
			"bex-sfs by annotation alone, outside a sandbox namespace":         annotated(claim(workspace, "data", claimSpec{noClassName: true}), sfs),
			"bex-sfs by annotation over another class, outside one":            annotated(claim(workspace, "data", claimSpec{class: new("hcloud-volumes")}), sfs),
			"another class by annotation over bex-sfs, in a sandbox namespace": annotated(claim(sandbox, "shared-filesystems", claimSpec{}), "hcloud-volumes"),
			"no class by annotation over bex-sfs, in a sandbox namespace":      annotated(claim(sandbox, "shared-filesystems", claimSpec{}), ""),
		} {
			Expect(refused(admin.Create(ctx, bad, client.DryRunAll))).To(BeTrue(), name)
		}
		Expect(admin.Create(ctx, annotated(claim(workspace, "data", claimSpec{noClassName: true}), "hcloud-volumes"), client.DryRunAll)).
			To(Succeed(), "another class by annotation outside a sandbox namespace")

		By("admitting other namespaces' claims on other classes")
		Expect(admin.Create(ctx, claim(workspace, "data", claimSpec{class: new("hcloud-volumes"),
			modes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}}), client.DryRunAll)).To(Succeed())

		By("admitting the shared-filesystems claim, and its binding by the PV controller only")
		sfsClaim := claim(sandbox, "shared-filesystems", claimSpec{})
		Expect(admin.Create(ctx, sfsClaim)).To(Succeed())
		Expect(refused(admin.Update(ctx, annotated(sfsClaim.DeepCopy(), "")))).To(BeTrue(), "a claim on bex-sfs stays on it")
		stolen := sfsClaim.DeepCopy()
		stolen.Spec.VolumeName = "pvc-another-workspace"
		Expect(refused(admin.Update(ctx, stolen))).To(BeTrue(), "a volumeName set by anyone but the PV controller")

		Expect(admin.Create(ctx, &rbacv1.ClusterRole{
			ObjectMeta: metav1.ObjectMeta{Name: "test-pv-binder"},
			Rules: []rbacv1.PolicyRule{{
				APIGroups: []string{""}, Resources: []string{"persistentvolumeclaims"}, Verbs: []string{"get", "update"},
			}},
		})).To(Succeed())
		Expect(admin.Create(ctx, &rbacv1.ClusterRoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: "test-pv-binder"},
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "test-pv-binder"},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: binderName, Namespace: "kube-system"}},
		})).To(Succeed())
		binderConfig := rest.CopyConfig(config)
		binderConfig.Impersonate = rest.ImpersonationConfig{UserName: binderUser}
		binder, err := client.New(binderConfig, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		bound := &corev1.PersistentVolumeClaim{}
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(sfsClaim), bound)).To(Succeed())
		bound.Spec.VolumeName = "pvc-shared-filesystems"
		bound.Annotations = map[string]string{"pv.kubernetes.io/bind-completed": "yes"}
		Eventually(func() error { return binder.Update(ctx, bound.DeepCopy()) }, 10*time.Second, 100*time.Millisecond).
			Should(Succeed(), "the PV controller binds the claim")

		Expect(admin.Get(ctx, client.ObjectKeyFromObject(sfsClaim), bound)).To(Succeed())
		Expect(bound.Spec.VolumeName).To(Equal("pvc-shared-filesystems"))
		bound.Labels = map[string]string{"bex.co/touched": "true"}
		bound.Finalizers = nil
		Expect(admin.Update(ctx, bound)).To(Succeed(), "an update that keeps the bound volume, such as dropping the finalizer")

		By("keeping a claim made before the policy deletable, and off bex-sfs")
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(legacy), legacy)).To(Succeed())
		legacy.Finalizers = nil
		Expect(admin.Update(ctx, legacy)).To(Succeed(), "an older claim on another class can still lose its finalizer")
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(legacyNoClass), legacyNoClass)).To(Succeed())
		legacyNoClass.Spec.StorageClassName = new(sfs)
		Expect(refused(admin.Update(ctx, legacyNoClass))).To(BeTrue(), "an older claim with no class moved onto bex-sfs")
	})
})
