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
	"encoding/json"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// cnpgDefaultStopDelay is the stopDelay CNPG's CRD writes into every Cluster
// that names none: the grace period every instance Pod had before bex set it.
const cnpgDefaultStopDelay int64 = 1800

// TestAStoppedInstanceIsGoneWithinTheStopDelay: every Cluster, primary or read
// replica, with a standby or without, gives its instance Pods
// instanceStopDelaySeconds to stop, not CNPG's 30 minutes, and that still
// leaves the longest clean stop production has seen room to finish.
func TestAStoppedInstanceIsGoneWithinTheStopDelay(t *testing.T) {
	// The longest clean stop on production (ADR009 § Failover): the smart
	// shutdown's 10 s, then 16 s of CHECKPOINT, fast shutdown and archive.
	const longestCleanStop = smartShutdownTimeoutSeconds + 16
	if instanceStopDelaySeconds < 4*longestCleanStop {
		t.Fatalf("stopDelay %d s leaves less than four times the %d s clean stop", instanceStopDelaySeconds, longestCleanStop)
	}
	if instanceStopDelaySeconds > cnpgDefaultStopDelay/10 {
		t.Fatalf("stopDelay %d s is no bound on an instance manager that never exits", instanceStopDelaySeconds)
	}
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-x", Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-4gb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
	for _, ha := range []bool{false, true} {
		primary := cnpgClusterSpec(failoverClusterParams(t, ha))
		if got := primary["stopDelay"]; got != instanceStopDelaySeconds {
			t.Errorf("HA %v: primary stopDelay = %v, want %d", ha, got, instanceStopDelaySeconds)
		}
		if got := readReplicaClusterSpec(db, "a", primary, nil)["stopDelay"]; got != instanceStopDelaySeconds {
			t.Errorf("HA %v: read replica stopDelay = %v, want %d", ha, got, instanceStopDelaySeconds)
		}
	}
}

// withoutProjected drops key from the spec bex last projected onto u, as an
// operator before the key existed left it.
func withoutProjected(t *testing.T, u *unstructured.Unstructured, key string) {
	t.Helper()
	var projected map[string]any
	if err := json.Unmarshal([]byte(u.GetAnnotations()[annotationProjectedSpec]), &projected); err != nil {
		t.Fatal(err)
	}
	delete(projected, key)
	encoded, err := json.Marshal(projected)
	if err != nil {
		t.Fatal(err)
	}
	u.SetAnnotations(withEntry(u.GetAnnotations(), annotationProjectedSpec, string(encoded)))
}

// TestReconcileClusterHoldsTheStopDelayUntilTheClusterRolls: the stop delay
// is every instance Pod's grace period, which CNPG changes only by recreating
// the Pods. So a Cluster that runs CNPG's default keeps it until its Pods roll
// anyway, and then takes bex's and keeps it.
func TestReconcileClusterHoldsTheStopDelayUntilTheClusterRolls(t *testing.T) {
	for _, tc := range []struct {
		name   string
		live   *int64 // the running Cluster's stopDelay; nil names none
		change func(db *appv1alpha1.Database, p *clusterParams)
		want   *int64 // nil: no stopDelay in the spec
	}{
		{name: "nothing changes", live: new(cnpgDefaultStopDelay), want: new(cnpgDefaultStopDelay)},
		{name: "a spec that names none", want: nil},
		{name: "a reloadable parameter changes", live: new(cnpgDefaultStopDelay), change: func(_ *appv1alpha1.Database, p *clusterParams) {
			p.parameters = map[string]string{"work_mem": "8MB"}
		}, want: new(cnpgDefaultStopDelay)},
		{name: "the restart verb", live: new(cnpgDefaultStopDelay), change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.RestartedAt = "2027-01-02T00:00:00Z"
		}, want: new(instanceStopDelaySeconds)},
		{name: "a plan change", live: new(cnpgDefaultStopDelay), change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.Plan = "pro-4gb"
		}, want: new(instanceStopDelaySeconds)},
		{name: "an added standby", live: new(cnpgDefaultStopDelay), change: func(_ *appv1alpha1.Database, p *clusterParams) {
			p.highAvailability = true
		}, want: new(instanceStopDelaySeconds)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: "tea-a", UID: "db-uid"},
				Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb"},
			}
			cl, reconcile := clusterReconcileHarness(t, db)
			plan, gb := resolvePlan(db.Spec)
			p := clusterParams{plan: plan, storageGB: gb, namespace: db.Namespace}
			if got, _, _ := unstructured.NestedInt64(reconcile(p).Object, "spec", "stopDelay"); got != instanceStopDelaySeconds {
				t.Fatalf("a new Cluster's stopDelay = %d, want %d", got, instanceStopDelaySeconds)
			}

			// A Cluster projected before bex set the delay.
			live := reconcile(p)
			withoutProjected(t, live, "stopDelay")
			unstructured.RemoveNestedField(live.Object, "spec", "stopDelay")
			if tc.live != nil {
				_ = unstructured.SetNestedField(live.Object, *tc.live, "spec", "stopDelay")
			}
			if err := cl.Update(context.Background(), live); err != nil {
				t.Fatal(err)
			}
			if tc.change != nil {
				tc.change(db, &p)
				p.plan, p.storageGB = resolvePlan(db.Spec)
			}
			// A second pass converges: a held Cluster stays held, a rolled
			// one keeps the delay it rolled to.
			for pass := range 2 {
				got, found, _ := unstructured.NestedInt64(reconcile(p).Object, "spec", "stopDelay")
				switch {
				case tc.want == nil && found:
					t.Fatalf("pass %d: stopDelay = %d, want none", pass, got)
				case tc.want != nil && (!found || got != *tc.want):
					t.Fatalf("pass %d: stopDelay = %d (set %v), want %d", pass, got, found, *tc.want)
				}
			}
		})
	}
}

// TestAReadReplicaHoldsItsStopDelayUntilItRolls: a replica copies its
// primary's stop delay, but it is a Cluster of its own, so a running replica
// keeps the grace period its Pods have until they roll anyway.
func TestAReadReplicaHoldsItsStopDelayUntilItRolls(t *testing.T) {
	plan, _ := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"})
	primary := cnpgClusterSpec(clusterParams{plan: plan, storageGB: 10, version: "16", dbname: "app", owner: "app", namespace: "default"})
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-r", Namespace: "default", UID: "owned-db"}, Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb"}}
	r := databaseStorageFixture(t, db, 10)
	src := readReplicaSource{settled: true, major: "16", spec: primary}
	pass := func(replica appv1alpha1.DatabaseReadReplica) *unstructured.Unstructured {
		t.Helper()
		cluster, _, _, err := r.reconcileReadReplicaCluster(context.Background(), db, replica, src)
		if err != nil {
			t.Fatal(err)
		}
		return cluster
	}
	stopDelay := func(u *unstructured.Unstructured) int64 {
		got, _, _ := unstructured.NestedInt64(u.Object, "spec", "stopDelay")
		return got
	}
	replica := appv1alpha1.DatabaseReadReplica{Name: "r1"}
	if got := stopDelay(pass(replica)); got != instanceStopDelaySeconds {
		t.Fatalf("a new replica's stopDelay = %d, want %d", got, instanceStopDelaySeconds)
	}

	// A replica projected before bex set the delay runs CNPG's.
	live := &unstructured.Unstructured{}
	live.SetGroupVersionKind(cnpgClusterGVK)
	if err := r.Get(context.Background(), client.ObjectKey{Namespace: db.Namespace, Name: appv1alpha1.ReadReplicaClusterName(db.Name, replica.IDKey())}, live); err != nil {
		t.Fatal(err)
	}
	withoutProjected(t, live, "stopDelay")
	_ = unstructured.SetNestedField(live.Object, cnpgDefaultStopDelay, "spec", "stopDelay")
	if err := r.Update(context.Background(), live); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got := stopDelay(pass(replica)); got != cnpgDefaultStopDelay {
			t.Fatalf("a running replica's stopDelay = %d, want its own %d until it rolls", got, cnpgDefaultStopDelay)
		}
	}

	// The replica's restart rolls its Pods: the delay rides along and stays.
	replica.RestartedAt = "2027-01-02T00:00:00Z"
	for range 2 {
		if got := stopDelay(pass(replica)); got != instanceStopDelaySeconds {
			t.Fatalf("a restarted replica's stopDelay = %d, want %d", got, instanceStopDelaySeconds)
		}
	}
}
