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
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var _ = Describe("Database monitoring queries", func() {
	It("adds owned, hot-reloaded queries to an existing primary and preserves them on retries", func(ctx SpecContext) {
		name := "dpg-monitoring-envtest"
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Finalizers: []string{dbFinalizer}},
			Spec:       appv1alpha1.DatabaseSpec{Name: name, Plan: "free", StorageGB: 1},
		}
		Expect(k8sClient.Create(ctx, db)).To(Succeed())
		key := client.ObjectKeyFromObject(db)
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		config := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name + "-monitoring", Namespace: key.Namespace}}
		DeferCleanup(func(ctx SpecContext) {
			_ = k8sClient.Delete(ctx, cluster)
			_ = k8sClient.Delete(ctx, config)
			Expect(k8sClient.Get(ctx, key, db)).To(Succeed())
			db.Finalizers = nil
			Expect(k8sClient.Update(ctx, db)).To(Succeed())
			Expect(k8sClient.Delete(ctx, db)).To(Succeed())
		})
		errMonitoringClient := errors.New("temporary monitoring write failure")
		unavailable := interceptor.NewClient(fake.NewClientBuilder().Build(), interceptor.Funcs{
			Get: func(_ context.Context, _ client.WithWatch, _ client.ObjectKey, _ client.Object, _ ...client.GetOption) error {
				return errMonitoringClient
			},
		})
		r := &DatabaseReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), ConfigMapClient: unavailable}
		run := func() {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())
			Expect(k8sClient.Get(ctx, key, cluster)).To(Succeed())
		}
		run()
		originalUID := cluster.GetUID()
		oldRefs, _, err := unstructured.NestedSlice(cluster.Object, "spec", "monitoring", "customQueriesConfigMap")
		Expect(err).NotTo(HaveOccurred())
		Expect(oldRefs).To(BeEmpty())
		r.ConfigMapClient = k8sClient
		run()
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(config), config)).To(Succeed())
		Expect(config.OwnerReferences).To(ConsistOf(*metav1.NewControllerRef(db, appv1alpha1.SchemeGroupVersion.WithKind("Database"))))
		Expect(config.Labels).To(HaveKeyWithValue(cnpgReloadLabel, ""))
		Expect(config.Data).To(HaveKeyWithValue(postgresMonitoringKey, postgresMonitoringQueries))
		configVersion := config.ResourceVersion
		expectReference := func() {
			refs, _, err := unstructured.NestedSlice(cluster.Object, "spec", "monitoring", "customQueriesConfigMap")
			Expect(err).NotTo(HaveOccurred())
			Expect(refs).To(Equal([]any{map[string]any{"name": config.Name, "key": postgresMonitoringKey}}))
			disabled, _, err := unstructured.NestedBool(cluster.Object, "spec", "monitoring", "disableDefaultQueries")
			Expect(err).NotTo(HaveOccurred())
			Expect(disabled).To(BeFalse())
			ttl, _, err := unstructured.NestedString(cluster.Object, "spec", "monitoring", "metricsQueriesTTL")
			Expect(err).NotTo(HaveOccurred())
			Expect(ttl).To(Equal("25s"))
			Expect(cluster.GetUID()).To(Equal(originalUID))
			Expect(cluster.GetAnnotations()).NotTo(HaveKey(restartAnnotation))
		}
		expectReference()
		primarySpec, _, err := unstructured.NestedMap(cluster.Object, "spec")
		Expect(err).NotTo(HaveOccurred())
		replicaSpec := readReplicaClusterSpec(db, "reporting", primarySpec, nil)
		Expect(replicaSpec["monitoring"]).To(Equal(primarySpec["monitoring"]))
		run()
		expectReference()
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(config), config)).To(Succeed())
		Expect(config.ResourceVersion).To(Equal(configVersion))
		r.ConfigMapClient = unavailable
		run()
		expectReference()

		r.ConfigMapClient = k8sClient
		config.OwnerReferences = nil
		config.Data[postgresMonitoringKey] = "other publisher's queries"
		Expect(k8sClient.Update(ctx, config)).To(Succeed())
		run()
		refs, _, err := unstructured.NestedSlice(cluster.Object, "spec", "monitoring", "customQueriesConfigMap")
		Expect(err).NotTo(HaveOccurred())
		Expect(refs).To(BeEmpty())
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(config), config)).To(Succeed())
		Expect(config.Data).To(HaveKeyWithValue(postgresMonitoringKey, "other publisher's queries"))
		Expect(config.OwnerReferences).To(BeEmpty())
	})
})
