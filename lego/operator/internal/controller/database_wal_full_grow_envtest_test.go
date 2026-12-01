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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// cnpgPhaseNotEnoughDiskSpace is the phase CloudNativePG 1.30.1 registers
// while an instance has stopped for lack of WAL space
// (ensureNoFailoverOnFullDisk, internal/controller/cluster_controller.go).
const cnpgPhaseNotEnoughDiskSpace = "Not enough disk space"

// w6/199: on production a 1 GB database whose WAL filled its disk stayed in
// CrashLoopBackOff after a 1 → 5 GB increase. The operator had raised the
// claim's bound and the Cluster's size, but CloudNativePG, whose Cluster read
// "Not enough disk space", skips the claims' resize until the instance has
// WAL space again, and only a larger claim gives it any. The Database
// controller now grows the claim itself, after its bound.
var _ = Describe("Database whose WAL filled its disk", func() {
	const className = "hcloud-volumes-luks-bounded-wal-full"

	DescribeTable("takes a storage increase while CloudNativePG reports Not enough disk space",
		func(ctx SpecContext, name string, acceptedBefore, suspended bool) {
			sc := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: className},
				Provisioner: "csi.hetzner.cloud", AllowVolumeExpansion: new(true),
				Parameters: map[string]string{"csi.storage.k8s.io/fstype": "ext4", filesystemModeKey: filesystemMode}}
			if err := k8sClient.Create(ctx, sc); err != nil {
				Expect(apierrors.IsAlreadyExists(err)).To(BeTrue())
			}

			db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Finalizers: []string{dbFinalizer}},
				Spec: appv1alpha1.DatabaseSpec{Name: name, Plan: "basic-256mb", StorageGB: 1, Suspended: suspended}}
			Expect(k8sClient.Create(ctx, db)).To(Succeed())
			key := client.ObjectKeyFromObject(db)
			cluster := &unstructured.Unstructured{}
			cluster.SetGroupVersionKind(cnpgClusterGVK)
			claim := &corev1.PersistentVolumeClaim{
				ObjectMeta: metav1.ObjectMeta{Name: name + "-1", Namespace: "default",
					Labels: map[string]string{cnpgClusterLabel: name, appv1alpha1.LabelComponent: componentDatabase}},
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					StorageClassName: new(className),
					Resources:        corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}},
				},
			}
			DeferCleanup(func(ctx SpecContext) {
				_ = k8sClient.Delete(ctx, claim)
				_ = k8sClient.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: volumeLUKSSecretName(claim.Name), Namespace: "default"}})
				_ = k8sClient.Delete(ctx, cluster)
				if err := k8sClient.Get(ctx, key, db); err == nil {
					db.Finalizers = nil
					Expect(k8sClient.Update(ctx, db)).To(Succeed())
					Expect(k8sClient.Delete(ctx, db)).To(Succeed())
				}
			})

			r := &DatabaseReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), StorageClass: className, PostgresStorageClass: className}
			run := func() {
				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
				Expect(err).NotTo(HaveOccurred())
				Expect(k8sClient.Get(ctx, key, cluster)).To(Succeed())
			}
			clusterSize := func() string {
				size, _, _ := unstructured.NestedString(cluster.Object, "spec", "storage", "size")
				return size
			}
			bound := func() string {
				secret := &corev1.Secret{}
				Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: "default", Name: volumeLUKSSecretName(claim.Name)}, secret)).To(Succeed())
				return string(secret.Data[filesystemBytesKey])
			}

			// A running 1 GB database: CloudNativePG made its claim at the
			// Cluster's size, and its bound is that size.
			run()
			Expect(clusterSize()).To(Equal("1Gi"))
			Expect(k8sClient.Create(ctx, claim)).To(Succeed())
			claim.Status.Phase = corev1.ClaimBound
			claim.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}
			Expect(k8sClient.Status().Update(ctx, claim)).To(Succeed())
			Expect(ensureDatastoreVolumeKey(ctx, k8sClient, claim, 1)).To(Succeed())

			// Its WAL fills the disk: the instance manager exits without
			// starting PostgreSQL, and CloudNativePG stops before the claims.
			Expect(unstructured.SetNestedField(cluster.Object, cnpgPhaseNotEnoughDiskSpace, "status", "phase")).To(Succeed())
			Expect(k8sClient.Status().Update(ctx, cluster)).To(Succeed())

			if acceptedBefore {
				// The state production was left in: the operator before this
				// one raised the bound and the Cluster, and the claim stayed.
				Expect(ensureDatastoreVolumeKey(ctx, k8sClient, claim, 5)).To(Succeed())
				Expect(unstructured.SetNestedField(cluster.Object, "5Gi", "spec", "storage", "size")).To(Succeed())
				Expect(k8sClient.Update(ctx, cluster)).To(Succeed())
			}
			Eventually(func() error {
				if err := k8sClient.Get(ctx, key, db); err != nil {
					return err
				}
				db.Spec.StorageGB = 5
				return k8sClient.Update(ctx, db)
			}).Should(Succeed())

			run()
			Expect(clusterSize()).To(Equal("5Gi"))
			Expect(bound()).To(Equal("5368709120"))
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(claim), claim)).To(Succeed())
			Expect(claim.Spec.Resources.Requests.Storage().String()).To(Equal("5Gi"))
			phase, _, _ := unstructured.NestedString(cluster.Object, "status", "phase")
			Expect(phase).To(Equal(cnpgPhaseNotEnoughDiskSpace), "the claim grew while CloudNativePG still reported the full disk")
		},
		Entry("the increase arrives while it is down", "dpg-wal-full-down", false, false),
		Entry("the increase was accepted before the operator grew claims", "dpg-wal-full-before", true, false),
		Entry("the database is suspended, and CloudNativePG waits for it to be healthy to hibernate it", "dpg-wal-full-suspended", false, true),
	)
})
