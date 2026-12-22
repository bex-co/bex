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
	"encoding/json"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m1152: each Postgres runs Render's configured max_connections, the
// plan's 100 plus PostgreSQL's three superuser-reserved slots. w6/311: and
// Render's max_worker_processes 8, where CloudNativePG ran 32. w6/315: and
// Render's max_replication_slots 10, where CloudNativePG ran 32. A new
// Cluster starts on each; a running one keeps its figure until a restart it
// takes anyway, so an operator rollout restarts no database by itself; and no
// read replica ever runs below its primary's max_connections or
// max_worker_processes, or it stops replaying.
var _ = Describe("Database server settings that take a restart", func() {
	serverFigure := func(u *unstructured.Unstructured) string {
		figure, _, _ := unstructured.NestedString(u.Object, "spec", "postgresql", "parameters", paramMaxConnections)
		return figure
	}
	// workers is a Cluster's max_worker_processes, "" where its spec names
	// none and it runs CloudNativePG's 32.
	workers := func(u *unstructured.Unstructured) string {
		figure, _, _ := unstructured.NestedString(u.Object, "spec", "postgresql", "parameters", paramMaxWorkerProcesses)
		return figure
	}
	// slots is a Cluster's max_replication_slots.
	slots := func(u *unstructured.Unstructured) string {
		figure, _, _ := unstructured.NestedString(u.Object, "spec", "postgresql", "parameters", paramMaxReplicationSlots)
		return figure
	}
	// slotsBefore makes a live Cluster look like one the operator created
	// before w6/315: its last projection names no slot count, and its spec
	// the 32 CloudNativePG's defaulting webhook writes into every Cluster.
	slotsBefore := func(ctx SpecContext, u *unstructured.Unstructured) {
		GinkgoHelper()
		annotations := u.GetAnnotations()
		var projected map[string]any
		Expect(json.Unmarshal([]byte(annotations[annotationProjectedSpec]), &projected)).To(Succeed())
		unstructured.RemoveNestedField(projected, "postgresql", "parameters", paramMaxReplicationSlots)
		encoded, err := json.Marshal(projected)
		Expect(err).NotTo(HaveOccurred())
		annotations[annotationProjectedSpec] = string(encoded)
		u.SetAnnotations(annotations)
		Expect(unstructured.SetNestedField(u.Object, "32", "spec", "postgresql", "parameters", paramMaxReplicationSlots)).To(Succeed())
		Expect(k8sClient.Update(ctx, u)).To(Succeed())
	}
	// workersBefore makes a live Cluster look like one the operator created
	// before w6/311: its spec and its last projection name no worker count,
	// so it runs CloudNativePG's 32 and PostgreSQL's two parallel workers.
	workersBefore := func(ctx SpecContext, u *unstructured.Unstructured) {
		GinkgoHelper()
		annotations := u.GetAnnotations()
		var projected map[string]any
		Expect(json.Unmarshal([]byte(annotations[annotationProjectedSpec]), &projected)).To(Succeed())
		for name := range workerParameters() {
			unstructured.RemoveNestedField(u.Object, "spec", "postgresql", "parameters", name)
			unstructured.RemoveNestedField(projected, "postgresql", "parameters", name)
		}
		encoded, err := json.Marshal(projected)
		Expect(err).NotTo(HaveOccurred())
		annotations[annotationProjectedSpec] = string(encoded)
		u.SetAnnotations(annotations)
		Expect(k8sClient.Update(ctx, u)).To(Succeed())
	}
	// runningBefore makes a live Cluster look like one the operator created
	// before w6/m1152: its spec and its last projection both run the plan's
	// 100.
	runningBefore := func(ctx SpecContext, u *unstructured.Unstructured) {
		const figure = "100"
		GinkgoHelper()
		Expect(unstructured.SetNestedField(u.Object, figure, "spec", "postgresql", "parameters", paramMaxConnections)).To(Succeed())
		annotations := u.GetAnnotations()
		var projected map[string]any
		Expect(json.Unmarshal([]byte(annotations[annotationProjectedSpec]), &projected)).To(Succeed())
		Expect(unstructured.SetNestedField(projected, figure, "postgresql", "parameters", paramMaxConnections)).To(Succeed())
		encoded, err := json.Marshal(projected)
		Expect(err).NotTo(HaveOccurred())
		annotations[annotationProjectedSpec] = string(encoded)
		u.SetAnnotations(annotations)
		Expect(k8sClient.Update(ctx, u)).To(Succeed())
	}
	// serving marks a primary Cluster ready on 17, so its replicas follow it.
	serving := func(ctx SpecContext, u *unstructured.Unstructured) {
		GinkgoHelper()
		Expect(unstructured.SetNestedField(u.Object, int64(1), "status", "readyInstances")).To(Succeed())
		Expect(unstructured.SetNestedField(u.Object, int64(17), "status", "pgDataImageInfo", "majorVersion")).To(Succeed())
		Expect(k8sClient.Status().Update(ctx, u)).To(Succeed())
	}
	harness := func(ctx SpecContext, db *appv1alpha1.Database, replicas ...string) (run func(), primary *unstructured.Unstructured, replica func(string) (*unstructured.Unstructured, bool)) {
		Expect(k8sClient.Create(ctx, db)).To(Succeed())
		key := client.ObjectKeyFromObject(db)
		primary = &unstructured.Unstructured{}
		primary.SetGroupVersionKind(cnpgClusterGVK)
		replicaIn := func(ctx SpecContext, name string) (*unstructured.Unstructured, bool) {
			live := &unstructured.Unstructured{}
			live.SetGroupVersionKind(cnpgClusterGVK)
			err := k8sClient.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: appv1alpha1.ReadReplicaClusterName(db.Name, name)}, live)
			if apierrors.IsNotFound(err) {
				return nil, false
			}
			Expect(err).NotTo(HaveOccurred())
			return live, true
		}
		DeferCleanup(func(ctx SpecContext) {
			for _, name := range replicas {
				if live, ok := replicaIn(ctx, name); ok {
					_ = k8sClient.Delete(ctx, live)
				}
			}
			_ = k8sClient.Delete(ctx, primary)
			if err := k8sClient.Get(ctx, key, db); err == nil {
				db.Finalizers = nil
				Expect(k8sClient.Update(ctx, db)).To(Succeed())
				Expect(k8sClient.Delete(ctx, db)).To(Succeed())
			}
		})
		r := &DatabaseReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
		replica = func(name string) (*unstructured.Unstructured, bool) { return replicaIn(ctx, name) }
		run = func() {
			GinkgoHelper()
			// The worker count the primary runs until the restart this pass
			// may start.
			before := clusterWorkerProcesses(primary)
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())
			Expect(k8sClient.Get(ctx, key, db)).To(Succeed())
			Expect(k8sClient.Get(ctx, key, primary)).To(Succeed())
			// No reconcile ever leaves a read replica below its primary.
			for _, name := range replicas {
				if live, ok := replica(name); ok {
					Expect(settingFigure(serverFigure(live))).To(BeNumerically(">=", settingFigure(serverFigure(primary))),
						"replica %s runs below its primary", name)
					Expect(clusterWorkerProcesses(live)).To(BeNumerically(">=", max(before, clusterWorkerProcesses(primary))),
						"replica %s runs fewer worker processes than its primary", name)
				}
			}
		}
		return run, primary, replica
	}
	update := func(ctx SpecContext, db *appv1alpha1.Database, change func(*appv1alpha1.Database)) {
		GinkgoHelper()
		change(db)
		Expect(k8sClient.Update(ctx, db)).To(Succeed())
	}

	It("starts a new Cluster on the server figure and moves a running one only with a restart it takes anyway", func(ctx SpecContext) {
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-maxconn-hold", Namespace: "default", Finalizers: []string{dbFinalizer}},
			Spec: appv1alpha1.DatabaseSpec{Name: "app", Plan: "basic-1gb", StorageGB: 10, Version: "17"}}
		run, cluster, _ := harness(ctx, db)
		run()
		Expect(serverFigure(cluster)).To(Equal("103"), "a new Cluster starts on the plan's 100 plus 3")
		serving(ctx, cluster)

		// An operator rollout restarts no running database by itself.
		runningBefore(ctx, cluster)
		run()
		untouched, _, _ := unstructured.NestedMap(cluster.Object, "spec")
		run()
		Expect(serverFigure(cluster)).To(Equal("100"), "an untouched running Cluster moved to the new figure")
		Expect(cluster.Object["spec"]).To(Equal(untouched), "an untouched running Cluster's spec changed")

		// A new operand digest: the image and the figure land in one update.
		runningBefore(ctx, cluster)
		image, _, _ := unstructured.NestedString(cluster.Object, "spec", "imageName")
		Expect(unstructured.SetNestedField(cluster.Object, "ghcr.io/cloudnative-pg/postgresql:17.0", "spec", "imageName")).To(Succeed())
		Expect(k8sClient.Update(ctx, cluster)).To(Succeed())
		run()
		Expect(cluster.Object["spec"]).To(HaveKeyWithValue("imageName", image))
		Expect(serverFigure(cluster)).To(Equal("103"), "the operand roll did not carry the figure")

		// A plan change: the new resources and the figure land in one update.
		runningBefore(ctx, cluster)
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.Plan = "pro-4gb" })
		run()
		memory, _, _ := unstructured.NestedString(cluster.Object, "spec", "resources", "limits", "memory")
		Expect(memory).To(Equal("4Gi"), "the plan change did not move the resources")
		Expect(serverFigure(cluster)).To(Equal("103"), "the plan change did not carry the figure")

		// Adding the HA standby rolls the existing instance.
		runningBefore(ctx, cluster)
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.HighAvailability = true })
		run()
		Expect(cluster.Object["spec"]).To(HaveKeyWithValue("instances", int64(2)))
		Expect(serverFigure(cluster)).To(Equal("103"), "adding the standby did not carry the figure")

		// The restart verb.
		runningBefore(ctx, cluster)
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano) })
		run()
		Expect(serverFigure(cluster)).To(Equal("103"), "the restart did not carry the figure")

		// Hibernation, and a resume of a Cluster hibernated before the figure:
		// CloudNativePG creates its instances from the current spec.
		runningBefore(ctx, cluster)
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.Suspended = true })
		run()
		Expect(cluster.GetAnnotations()).To(HaveKeyWithValue(hibernationAnnotation, "on"))
		Expect(serverFigure(cluster)).To(Equal("103"), "hibernation did not carry the figure")
		runningBefore(ctx, cluster)
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.Suspended = false })
		run()
		Expect(cluster.GetAnnotations()).NotTo(HaveKey(hibernationAnnotation))
		Expect(serverFigure(cluster)).To(Equal("103"), "the resume did not carry the figure")
		run()
		Expect(serverFigure(cluster)).To(Equal("103"), "the figure did not stay once the Cluster rolled")
	})

	It("never projects a read replica below its primary", func(ctx SpecContext) {
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-maxconn-replica", Namespace: "default", Finalizers: []string{dbFinalizer}},
			Spec: appv1alpha1.DatabaseSpec{Name: "app", Plan: "basic-1gb", StorageGB: 10, Version: "17",
				ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
		run, primary, replica := harness(ctx, db, "a", "b")
		run()
		serving(ctx, primary)
		run()
		a, ok := replica("a")
		Expect(ok).To(BeTrue())
		Expect(serverFigure(a)).To(Equal("103"), "a new replica of a 103 primary")

		// Both running before w6/m1152: neither moves by itself.
		runningBefore(ctx, primary)
		runningBefore(ctx, a)
		run()
		a, _ = replica("a")
		untouched, _, _ := unstructured.NestedMap(a.Object, "spec")
		run()
		a, _ = replica("a")
		Expect(serverFigure(primary)).To(Equal("100"))
		Expect(a.Object["spec"]).To(Equal(untouched), "an untouched replica's spec changed")

		// A new replica of a primary still on 100 starts on 103, so it never
		// restarts again when its primary moves up.
		update(ctx, db, func(db *appv1alpha1.Database) {
			db.Spec.ReadReplicas = append(db.Spec.ReadReplicas, appv1alpha1.DatabaseReadReplica{Name: "b"})
		})
		run()
		b, ok := replica("b")
		Expect(ok).To(BeTrue())
		Expect(serverFigure(b)).To(Equal("103"))
		a, _ = replica("a")
		Expect(serverFigure(a)).To(Equal("100"), "adding a replica moved another one")

		// A plan change rolls the primary and every replica: all take 103 in
		// the same pass.
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.Plan = "pro-4gb" })
		run()
		Expect(serverFigure(primary)).To(Equal("103"))
		a, _ = replica("a")
		Expect(serverFigure(a)).To(Equal("103"), "the replica did not move up with its primary's plan change")

		// The primary rolls for a reason its replica does not share (an added
		// HA standby): the replica is raised to its primary's figure.
		runningBefore(ctx, primary)
		a, _ = replica("a")
		runningBefore(ctx, a)
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.HighAvailability = true })
		run()
		Expect(serverFigure(primary)).To(Equal("103"))
		a, _ = replica("a")
		Expect(serverFigure(a)).To(Equal("103"))

		// Hibernation: the replica's instance is created again from its own
		// spec on resume, before its primary serves.
		runningBefore(ctx, primary)
		a, _ = replica("a")
		runningBefore(ctx, a)
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.Suspended = true })
		run()
		a, _ = replica("a")
		Expect(a.GetAnnotations()).To(HaveKeyWithValue(hibernationAnnotation, "on"))
		Expect(serverFigure(a)).To(Equal("103"), "a hibernating replica would resume below its primary")
	})

	It("holds max_worker_processes until a restart, and moves a read replica one restart after its primary", func(ctx SpecContext) {
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-workers-hold", Namespace: "default", Finalizers: []string{dbFinalizer}},
			Spec: appv1alpha1.DatabaseSpec{Name: "app", Plan: "basic-1gb", StorageGB: 10, Version: "17",
				ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
		run, primary, replica := harness(ctx, db, "a")
		run()
		Expect(workers(primary)).To(Equal("8"), "a new Cluster starts on Render's 8")
		serving(ctx, primary)
		run()
		a, ok := replica("a")
		Expect(ok).To(BeTrue())
		Expect(workers(a)).To(Equal("8"), "a new replica of a primary on 8")

		// Both created before w6/311: neither restarts by itself, and both
		// take the parallel settings, which reload.
		workersBefore(ctx, primary)
		a, _ = replica("a")
		workersBefore(ctx, a)
		run()
		a, _ = replica("a")
		untouched, _, _ := unstructured.NestedMap(a.Object, "spec")
		run()
		a, _ = replica("a")
		Expect(workers(primary)).To(BeEmpty(), "a running primary moved off its 32 with no restart")
		Expect(a.Object["spec"]).To(Equal(untouched), "an untouched replica's spec changed")
		for _, u := range []*unstructured.Unstructured{primary, a} {
			parameters, _, _ := unstructured.NestedStringMap(u.Object, "spec", "postgresql", "parameters")
			Expect(parameters).To(HaveKeyWithValue("max_parallel_workers", "1"))
			Expect(parameters).To(HaveKeyWithValue("max_parallel_workers_per_gather", "1"))
			Expect(parameters).To(HaveKeyWithValue("max_parallel_maintenance_workers", "1"))
		}

		// The restart verb restarts the primary and its replica in one pass.
		// The primary takes 8 with it; the replica keeps 32, which its
		// primary still runs until that restart.
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.RestartedAt = "2026-12-22T00:00:00Z" })
		run()
		a, _ = replica("a")
		Expect(workers(primary)).To(Equal("8"), "the restart did not carry Render's 8")
		Expect(workers(a)).To(Equal("32"), "the replica dropped in the pass that drops its primary")
		run()
		a, _ = replica("a")
		Expect(workers(a)).To(Equal("32"), "the replica dropped with no restart of its own")

		// Its next restart takes 8.
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.RestartedAt = "2026-12-23T00:00:00Z" })
		run()
		a, _ = replica("a")
		Expect(workers(a)).To(Equal("8"), "the replica's next restart did not carry its primary's 8")
	})

	It("holds max_replication_slots until a restart, and a read replica takes its primary's with a restart of its own", func(ctx SpecContext) {
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-slots-hold", Namespace: "default", Finalizers: []string{dbFinalizer}},
			Spec: appv1alpha1.DatabaseSpec{Name: "app", Plan: "basic-1gb", StorageGB: 10, Version: "17",
				ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
		run, primary, replica := harness(ctx, db, "a")
		run()
		Expect(slots(primary)).To(Equal("10"), "a new Cluster starts on Render's 10")
		serving(ctx, primary)
		run()
		a, ok := replica("a")
		Expect(ok).To(BeTrue())
		Expect(slots(a)).To(Equal("10"), "a new replica copies its primary's 10")

		// Both created before w6/315: neither restarts by itself.
		slotsBefore(ctx, primary)
		a, _ = replica("a")
		slotsBefore(ctx, a)
		run()
		a, _ = replica("a")
		untouched, _, _ := unstructured.NestedMap(a.Object, "spec")
		run()
		a, _ = replica("a")
		Expect(slots(primary)).To(Equal("32"), "a running primary moved off its 32 with no restart")
		Expect(a.Object["spec"]).To(Equal(untouched), "an untouched replica's spec changed")

		// The replica's own restart copies the 32 its primary still runs.
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.ReadReplicas[0].RestartedAt = "2026-12-22T00:00:00Z" })
		run()
		a, _ = replica("a")
		Expect(slots(primary)).To(Equal("32"), "a replica's restart moved its primary")
		Expect(slots(a)).To(Equal("32"))

		// Adding the HA standby rolls the primary alone: it takes 10, and the
		// replica keeps its 32 until a restart of its own.
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.HighAvailability = true })
		run()
		a, _ = replica("a")
		Expect(primary.Object["spec"]).To(HaveKeyWithValue("instances", int64(2)))
		Expect(slots(primary)).To(Equal("10"), "adding the standby did not carry Render's 10")
		Expect(slots(a)).To(Equal("32"), "the replica moved with no restart of its own")

		// The restart verb restarts the replica too, which takes 10.
		update(ctx, db, func(db *appv1alpha1.Database) { db.Spec.RestartedAt = "2026-12-23T00:00:00Z" })
		run()
		a, _ = replica("a")
		Expect(slots(primary)).To(Equal("10"))
		Expect(slots(a)).To(Equal("10"), "the replica's restart did not carry its primary's 10")
	})
})
