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
	"slices"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m726: Render's Free Key Value is in memory, 25 MB with no disk, and an
// upgrade to a paid plan deletes its data. Against a real API server: a new
// Free store's StatefulSet has no claim and Valkey runs with a 25 MB budget
// and no persistence; its move to Starter replaces the StatefulSet with one
// that claims a volume; and a Free store that already has a volume, as every
// one created before w4/m726 does, keeps its claim, memory and persistence.
var _ = Describe("Render's in-memory Free Key Value (w4/m726)", func() {
	var stores int

	newStore := func(persistence string) *appv1alpha1.KeyValue {
		GinkgoHelper()
		stores++
		kv := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("red-free-memory-%d", stores), Namespace: "default"},
			Spec:       appv1alpha1.KeyValueSpec{Name: "free-memory", Plan: "free", PersistenceMode: persistence},
		}
		Expect(k8sClient.Create(ctx, kv)).To(Succeed())
		DeferCleanup(func() {
			// envtest runs no garbage collector: delete the owned objects too,
			// and drop the foreground-deletion finalizer it would clear.
			bg := context.Background()
			sts := &appsv1.StatefulSet{}
			if k8sClient.Get(bg, client.ObjectKeyFromObject(kv), sts) == nil && len(sts.Finalizers) > 0 {
				sts.Finalizers = nil
				_ = k8sClient.Update(bg, sts)
			}
			for _, obj := range []client.Object{
				&appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}},
				&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: keyValueInternalProxyName(kv), Namespace: kv.Namespace}},
				&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}},
				&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: keyValueInternalBackendName(kv), Namespace: kv.Namespace}},
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}},
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: kv.Name + "-auth", Namespace: kv.Namespace}},
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: kv.Name + "-platform", Namespace: kv.Namespace}},
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: volumeLUKSSecretName(keyValuePVCName(kv.Name)), Namespace: kv.Namespace}},
				kv,
			} {
				_ = k8sClient.Delete(bg, obj)
			}
		})
		return kv
	}
	reconcileStore := func(kv *appv1alpha1.KeyValue) *appv1alpha1.KeyValue {
		GinkgoHelper()
		r := &KeyValueReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(kv)})
		Expect(err).NotTo(HaveOccurred())
		stored := &appv1alpha1.KeyValue{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(kv), stored)).To(Succeed())
		return stored
	}
	statefulSet := func(kv *appv1alpha1.KeyValue) *appsv1.StatefulSet {
		GinkgoHelper()
		sts := &appsv1.StatefulSet{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(kv), sts)).To(Succeed())
		return sts
	}
	server := func(sts *appsv1.StatefulSet) corev1.Container {
		GinkgoHelper()
		i := slices.IndexFunc(sts.Spec.Template.Spec.Containers, func(c corev1.Container) bool { return c.Name == keyValueContainerName })
		Expect(i).To(BeNumerically(">=", 0))
		return sts.Spec.Template.Spec.Containers[i]
	}
	argAfter := func(args []string, flag string) string {
		i := slices.Index(args, flag)
		if i < 0 || i+1 >= len(args) {
			return "<absent>"
		}
		return args[i+1]
	}
	volumeKeyMinted := func(kv *appv1alpha1.KeyValue) bool {
		GinkgoHelper()
		err := k8sClient.Get(ctx, client.ObjectKey{Namespace: kv.Namespace, Name: volumeLUKSSecretName(keyValuePVCName(kv.Name))}, &corev1.Secret{})
		Expect(client.IgnoreNotFound(err)).NotTo(HaveOccurred())
		return err == nil
	}

	It("runs a new Free store in memory with 25 MB, and moves it onto a volume when it upgrades", func() {
		kv := newStore(appv1alpha1.KeyValuePersistenceOff)
		stored := reconcileStore(kv)

		sts := statefulSet(kv)
		Expect(sts.Spec.VolumeClaimTemplates).To(BeEmpty(), "a new Free store claimed a volume")
		Expect(sts.Spec.Template.Spec.InitContainers).To(BeEmpty(), "an in-memory store has no persistence to hand off")
		data := slices.IndexFunc(sts.Spec.Template.Spec.Volumes, func(v corev1.Volume) bool { return v.Name == "data" })
		Expect(data).To(BeNumerically(">=", 0))
		Expect(sts.Spec.Template.Spec.Volumes[data].EmptyDir).NotTo(BeNil(), "the working directory is the pod's own")
		valkey := server(sts)
		Expect(valkey.Resources.Limits.Memory().String()).To(Equal("64Mi"))
		Expect(argAfter(valkey.Args, "--maxmemory")).To(Equal("26214400"), "Render's 25 MB")
		Expect(argAfter(valkey.Args, "--appendonly")).To(Equal("no"))
		Expect(argAfter(valkey.Args, "--save")).To(Equal(""))
		Expect(volumeKeyMinted(kv)).To(BeFalse(), "an in-memory store has no claim to encrypt")

		storage := meta.FindStatusCondition(stored.Status.Conditions, conditionStorageReady)
		Expect(storage).NotTo(BeNil())
		Expect(storage.Status).To(Equal(metav1.ConditionTrue))
		Expect(storage.Reason).To(Equal(appv1alpha1.ReasonStorageInMemory))
		Expect(stored.Status.AllocatedStorageGB).To(BeZero(), "bex-api reads a zero allocation as in memory")

		By("upgrading it to Starter, which deletes its in-memory StatefulSet first")
		stored.Spec.Plan = "starter"
		stored.Spec.PersistenceMode = "journal-snapshot"
		Expect(k8sClient.Update(ctx, stored)).To(Succeed())
		stored = reconcileStore(kv)
		old := statefulSet(kv)
		Expect(old.DeletionTimestamp).NotTo(BeNil(), "the claimless StatefulSet was not replaced")
		Expect(old.Spec.VolumeClaimTemplates).To(BeEmpty())
		Expect(stored.Status.Phase).To(Equal(appv1alpha1.KVPhaseProvisioning))
		Expect(meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady).Message).To(ContainSubstring("its data is deleted"))

		By("waiting while the StatefulSet's pod goes, then creating one with a volume")
		Expect(reconcileStore(kv).Status.Phase).To(Equal(appv1alpha1.KVPhaseProvisioning))
		old.Finalizers = nil // the garbage collector's part
		Expect(k8sClient.Update(ctx, old)).To(Succeed())
		Eventually(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(kv), &appsv1.StatefulSet{}))
		}).Should(BeTrue())
		stored = reconcileStore(kv)

		sts = statefulSet(kv)
		Expect(sts.UID).NotTo(Equal(old.UID))
		Expect(sts.Spec.VolumeClaimTemplates).To(HaveLen(1))
		Expect(sts.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests.Storage().String()).To(Equal("1Gi"))
		Expect(volumeKeyMinted(kv)).To(BeTrue(), "the new claim's passphrase")
		Expect(sts.Spec.Template.Spec.Volumes).NotTo(ContainElement(HaveField("Name", "data")), "the claim, not an emptyDir, is the data volume now")
		valkey = server(sts)
		Expect(valkey.Resources.Limits.Memory().String()).To(Equal("256Mi"))
		Expect(argAfter(valkey.Args, "--appendonly")).To(Equal("yes"))
		Expect(sts.Spec.Template.Annotations[keyValuePersistenceSourceAnnotation]).To(Equal("new:journal-snapshot"))
		Expect(stored.Status.AllocatedStorageGB).To(BeEquivalentTo(1))
	})

	It("keeps a Free store that has a volume, one created before w4/m726, on its volume, memory and persistence", func() {
		kv := newStore("journal-snapshot")
		kv.Status.AllocatedStorageGB = 1
		Expect(k8sClient.Status().Update(ctx, kv)).To(Succeed())
		stored := reconcileStore(kv)

		sts := statefulSet(kv)
		Expect(sts.Spec.VolumeClaimTemplates).To(HaveLen(1))
		Expect(sts.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests.Storage().String()).To(Equal("1Gi"))
		valkey := server(sts)
		Expect(valkey.Resources.Limits.Memory().String()).To(Equal("128Mi"), "the memory free stores had before w4/m726")
		Expect(argAfter(valkey.Args, "--maxmemory")).To(Equal("107374182"), "80% of 128Mi, as before")
		Expect(argAfter(valkey.Args, "--appendonly")).To(Equal("yes"))
		Expect(stored.Status.AllocatedStorageGB).To(BeEquivalentTo(1))

		template := sts.Spec.Template.DeepCopy()
		reconcileStore(kv)
		Expect(statefulSet(kv).Spec.Template).To(Equal(*template), "a second pass rolled the older Free store")
	})
})
