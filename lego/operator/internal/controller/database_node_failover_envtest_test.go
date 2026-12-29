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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The node failover check against a real API server, whose resourceVersions and
// status patches the fake client only imitates (w6/m1094/t010).
var _ = Describe("Database node failover", func() {
	It("fails a silent primary over, and yields to a write that lands first", func(ctx SpecContext) {
		const name = "dpg-node-failover-env"
		create := func(obj client.Object) {
			GinkgoHelper()
			Expect(k8sClient.Create(ctx, obj)).To(Succeed())
			DeferCleanup(func(ctx SpecContext) {
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj, client.GracePeriodSeconds(0)))).To(Succeed())
			})
		}
		create(&appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       appv1alpha1.DatabaseSpec{Name: name, Plan: "1c-2g", StorageGB: 10, HighAvailability: true},
		})
		cluster := newCNPGCluster()
		cluster.SetName(name)
		cluster.SetNamespace("default")
		cluster.Object["spec"] = map[string]any{"instances": int64(2), "storage": map[string]any{"size": "10Gi"}}
		create(cluster)
		setStatus := func(fields map[string]any) {
			GinkgoHelper()
			live := newCNPGCluster()
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(cluster), live)).To(Succeed())
			for field, value := range fields {
				Expect(unstructured.SetNestedField(live.Object, value, "status", field)).To(Succeed())
			}
			Expect(k8sClient.Status().Update(ctx, live)).To(Succeed())
		}
		target := func() string {
			GinkgoHelper()
			live := newCNPGCluster()
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(cluster), live)).To(Succeed())
			got, _, _ := unstructured.NestedString(live.Object, "status", "targetPrimary")
			return got
		}
		healthy := map[string]any{
			"phase": cnpgPhaseHealthy, "currentPrimary": name + "-1", "targetPrimary": name + "-1",
			"instanceNames": []any{name + "-1", name + "-2"},
		}
		setStatus(healthy)
		for instance, node := range map[string]string{name + "-1": name + "-node-a", name + "-2": name + "-node-b"} {
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: instance, Namespace: "default"},
				Spec:       corev1.PodSpec{NodeName: node, Containers: []corev1.Container{{Name: "postgres", Image: "postgres"}}},
			}
			create(pod)
			pod.Status.PodIP = "10.0.0.1"
			pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
			Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
			create(&coordinationv1.Lease{ObjectMeta: metav1.ObjectMeta{Name: node, Namespace: corev1.NamespaceNodeLease}})
		}
		create(&coordinationv1.Lease{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       coordinationv1.LeaseSpec{HolderIdentity: new(name + "-1")},
		})

		now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
		var interrupt func()
		check := &DatabaseNodeFailover{
			Client: k8sClient, Live: k8sClient,
			Now: func() time.Time { return now },
			// The last thing the check does before it writes.
			Answers: func(context.Context, string) bool {
				if interrupt != nil {
					interrupt()
				}
				return false
			},
		}
		silence := func(d time.Duration) {
			GinkgoHelper()
			for end := now.Add(d); now.Before(end); {
				now = now.Add(time.Second)
				var lease coordinationv1.Lease
				Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: corev1.NamespaceNodeLease, Name: name + "-node-b"}, &lease)).To(Succeed())
				lease.Spec.RenewTime = &metav1.MicroTime{Time: now}
				Expect(k8sClient.Update(ctx, &lease)).To(Succeed())
				check.pass(ctx)
			}
		}

		By("losing the race to CloudNativePG's own failover")
		interrupt = func() { setStatus(map[string]any{"targetPrimary": "pending"}) }
		silence(30 * time.Second)
		Expect(target()).To(Equal("pending"), "the check overwrote a target primary it had not read")

		By("failing over once the Cluster is settled again")
		interrupt = nil
		setStatus(healthy)
		silence(2 * time.Second)
		Expect(target()).To(Equal(name + "-2"))
	})
})
