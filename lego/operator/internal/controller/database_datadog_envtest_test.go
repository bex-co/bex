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
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m1097 t003: a Database's Datadog monitoring reaches the API server as the
// agent's Secret, the monitor role on the primary Cluster and the mark every
// instance Pod inherits; a change of site follows, and removal takes it away.
// A Database that never had a key renders the Cluster it always did and
// touches no Secret for it.
var _ = Describe("Database Datadog monitoring", func() {
	datadogRoleOf := func(cluster *unstructured.Unstructured) map[string]any {
		roles, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "managed", "roles")
		for _, role := range roles {
			if entry, ok := role.(map[string]any); ok && entry["name"] == appv1alpha1.DatadogMonitorRole {
				return entry
			}
		}
		return nil
	}

	It("projects the agent's Secret, role and Pod mark, follows the site and removes them", func(ctx SpecContext) {
		name := "dpg-datadog-envtest"
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Finalizers: []string{dbFinalizer}},
			Spec: appv1alpha1.DatabaseSpec{Name: name, Plan: "basic-256mb", StorageGB: 1,
				Datadog: &appv1alpha1.DatabaseDatadog{Site: "US1", APIKeySecretName: name + "-datadog-0011223344556677"}},
		}
		Expect(k8sClient.Create(ctx, db)).To(Succeed())
		key := client.ObjectKeyFromObject(db)
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		agent := &corev1.Secret{}
		agentKey := client.ObjectKey{Namespace: key.Namespace, Name: appv1alpha1.DatadogAgentSecretName(name)}
		DeferCleanup(func(ctx SpecContext) {
			_ = k8sClient.Delete(ctx, cluster)
			_ = k8sClient.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: agentKey.Name, Namespace: agentKey.Namespace}})
			Expect(k8sClient.Get(ctx, key, db)).To(Succeed())
			db.Finalizers = nil
			Expect(k8sClient.Update(ctx, db)).To(Succeed())
			Expect(k8sClient.Delete(ctx, db)).To(Succeed())
		})
		r := &DatabaseReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
		run := func() {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())
			Expect(k8sClient.Get(ctx, key, cluster)).To(Succeed())
		}
		run()

		Expect(k8sClient.Get(ctx, agentKey, agent)).To(Succeed())
		Expect(agent.Type).To(Equal(corev1.SecretTypeBasicAuth))
		Expect(metav1.IsControlledBy(agent, db)).To(BeTrue())
		Expect(string(agent.Data["username"])).To(Equal(appv1alpha1.DatadogMonitorRole))
		password := string(agent.Data["password"])
		Expect(password).To(HaveLen(48))
		Expect(agent.Data).To(HaveKey("cpu.yaml"))
		Expect(agent.Data).To(HaveKey("memory.yaml"))
		Expect(agent.Data).To(HaveKey("network.yaml"))
		Expect(string(agent.Data["disk.yaml"])).To(ContainSubstring("'^/var/lib/postgresql/data$'"))
		Expect(string(agent.Data["postgres.yaml"])).To(ContainSubstring(`password: "` + password + `"`))

		Expect(datadogRoleOf(cluster)).To(Equal(map[string]any{
			"name": "datadog", "ensure": "present", "login": true,
			"inRoles":        []any{"pg_monitor"},
			"passwordSecret": map[string]any{"name": agentKey.Name},
		}))
		labels, _, _ := unstructured.NestedStringMap(cluster.Object, "spec", "inheritedMetadata", "labels")
		Expect(labels).To(HaveKeyWithValue(appv1alpha1.LabelDatadogAgent, appv1alpha1.DatadogAgentEnabled))
		annotations, _, _ := unstructured.NestedStringMap(cluster.Object, "spec", "inheritedMetadata", "annotations")
		Expect(annotations).To(Equal(map[string]string{
			appv1alpha1.AnnotationDatadogSite:         "US1",
			appv1alpha1.AnnotationDatadogAPIKeySecret: name + "-datadog-0011223344556677",
			appv1alpha1.AnnotationDatadogAgentSecret:  agentKey.Name,
			appv1alpha1.AnnotationDatadogDatabaseID:   name,
			// The plan's RAM as Render sells it, not its 512Mi container
			// (w6/m1157).
			appv1alpha1.AnnotationDatadogPlanMemory: "256Mi",
			appv1alpha1.AnnotationDatadogPlanCPU:    "100m",
		}))
		primarySpec, _, _ := unstructured.NestedMap(cluster.Object, "spec")
		replica := readReplicaClusterSpec(db, "reporting", primarySpec, nil)
		replicaAnnotations, _, _ := unstructured.NestedStringMap(replica, "inheritedMetadata", "annotations")
		Expect(replicaAnnotations).To(HaveKeyWithValue(appv1alpha1.AnnotationDatadogDatabaseID, appv1alpha1.ReadReplicaID(name, "reporting")))
		Expect(replicaAnnotations).To(HaveKeyWithValue(appv1alpha1.AnnotationDatadogAgentSecret, agentKey.Name))
		Expect(replicaAnnotations).To(HaveKeyWithValue(appv1alpha1.AnnotationDatadogPlanMemory, "256Mi"))
		Expect(replicaAnnotations).To(HaveKeyWithValue(appv1alpha1.AnnotationDatadogPlanCPU, "100m"))

		By("moving to EU1, the Pods' mark follows and the password stays")
		Expect(k8sClient.Get(ctx, key, db)).To(Succeed())
		db.Spec.Datadog.Site = "EU1"
		Expect(k8sClient.Update(ctx, db)).To(Succeed())
		run()
		annotations, _, _ = unstructured.NestedStringMap(cluster.Object, "spec", "inheritedMetadata", "annotations")
		Expect(annotations).To(HaveKeyWithValue(appv1alpha1.AnnotationDatadogSite, "EU1"))
		Expect(k8sClient.Get(ctx, agentKey, agent)).To(Succeed())
		Expect(string(agent.Data["password"])).To(Equal(password))

		By("removing the key, the Secret goes, the role is dropped and no Pod is marked")
		Expect(k8sClient.Get(ctx, key, db)).To(Succeed())
		db.Spec.Datadog = nil
		Expect(k8sClient.Update(ctx, db)).To(Succeed())
		run()
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, agentKey, agent))).To(BeTrue())
		Expect(datadogRoleOf(cluster)).To(Equal(map[string]any{"name": "datadog", "ensure": "absent"}))
		labels, _, _ = unstructured.NestedStringMap(cluster.Object, "spec", "inheritedMetadata", "labels")
		Expect(labels).NotTo(HaveKey(appv1alpha1.LabelDatadogAgent))
		_, hasAnnotations, _ := unstructured.NestedFieldNoCopy(cluster.Object, "spec", "inheritedMetadata", "annotations")
		Expect(hasAnnotations).To(BeFalse())
	})

	It("leaves a Database with no key as it was, without a Secret call", func(ctx SpecContext) {
		name := "dpg-no-datadog-envtest"
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Finalizers: []string{dbFinalizer}},
			Spec:       appv1alpha1.DatabaseSpec{Name: name, Plan: "basic-256mb", StorageGB: 1},
		}
		Expect(k8sClient.Create(ctx, db)).To(Succeed())
		key := client.ObjectKeyFromObject(db)
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		DeferCleanup(func(ctx SpecContext) {
			_ = k8sClient.Delete(ctx, cluster)
			Expect(k8sClient.Get(ctx, key, db)).To(Succeed())
			db.Finalizers = nil
			Expect(k8sClient.Update(ctx, db)).To(Succeed())
			Expect(k8sClient.Delete(ctx, db)).To(Succeed())
		})
		var agentCalls int
		watching, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		secrets := interceptor.NewClient(watching, interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, k client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if strings.HasSuffix(k.Name, "-datadog-agent") {
					agentCalls++
				}
				return c.Get(ctx, k, obj, opts...)
			},
			Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
				if strings.HasSuffix(obj.GetName(), "-datadog-agent") {
					agentCalls++
				}
				return c.Delete(ctx, obj, opts...)
			},
		})
		r := &DatabaseReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), SecretClient: secrets}
		for range 2 {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())
		}
		Expect(agentCalls).To(BeZero())
		Expect(k8sClient.Get(ctx, key, cluster)).To(Succeed())
		Expect(datadogRoleOf(cluster)).To(BeNil())
		labels, _, _ := unstructured.NestedStringMap(cluster.Object, "spec", "inheritedMetadata", "labels")
		Expect(labels).NotTo(HaveKey(appv1alpha1.LabelDatadogAgent))
		_, hasAnnotations, _ := unstructured.NestedFieldNoCopy(cluster.Object, "spec", "inheritedMetadata", "annotations")
		Expect(hasAnnotations).To(BeFalse())
	})
})
