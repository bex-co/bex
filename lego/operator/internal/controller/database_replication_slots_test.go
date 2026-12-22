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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// replicationSlotEntries is every spelling of max_replication_slots a
// projected parameter map carries, with its value.
func replicationSlotEntries(spec map[string]any) map[string]string {
	params, _, _ := unstructured.NestedStringMap(spec, "postgresql", "parameters")
	entries := map[string]string{}
	for name, value := range params {
		if strings.EqualFold(strings.TrimSpace(name), paramMaxReplicationSlots) {
			entries[name] = value
		}
	}
	return entries
}

// TestClusterSpecRunsRendersReplicationSlots: w6/315. A new Cluster runs
// Render's max_replication_slots 10 on every plan, where CloudNativePG ran
// 32, and a legacy declared value of any spelling gives way to it. A
// publisher keeps 32, as does a subscriber on a major below 18, where
// max_replication_slots also caps its subscriptions' replication origins.
func TestClusterSpecRunsRendersReplicationSlots(t *testing.T) {
	for _, id := range tiers.Postgres.IDs() {
		plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: id})
		spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app"})
		if got := replicationSlotEntries(spec); len(got) != 1 || got[paramMaxReplicationSlots] != "10" {
			t.Errorf("%s: max_replication_slots = %v, want Render's 10", id, got)
		}
	}
	plan, _ := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"})
	publisher := &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "app"}
	subscriber := &appv1alpha1.DatabaseLogicalReplication{SubscriberRole: "app"}
	for _, tc := range []struct {
		name       string
		lr         *appv1alpha1.DatabaseLogicalReplication
		version    string
		running    string
		parameters map[string]string
		want       string
	}{
		{name: "a legacy declared value", parameters: map[string]string{"max_replication_slots": "64"}, version: "17", want: "10"},
		{name: "a legacy declared spelling", parameters: map[string]string{" Max_Replication_Slots ": "64"}, version: "17", want: "10"},
		{name: "a publisher", lr: publisher, version: "17", want: "32"},
		{name: "a publisher on 18", lr: publisher, version: "18", want: "32"},
		{name: "a publisher with a legacy declared value", lr: publisher, version: "17", parameters: map[string]string{"MAX_REPLICATION_SLOTS": "4"}, want: "32"},
		{name: "a subscriber on 16", lr: subscriber, version: "16", want: "32"},
		{name: "a subscriber on 17", lr: subscriber, version: "17", want: "32"},
		{name: "a subscriber on 18", lr: subscriber, version: "18", want: "10"},
		{name: "a subscriber whose spec moved to 18 before its upgrade ran", lr: subscriber, version: "18", running: "17", want: "32"},
		{name: "a subscriber that bex creates subscriptions on", version: "17", want: "32",
			lr: &appv1alpha1.DatabaseLogicalReplication{Subscriptions: []appv1alpha1.DatabaseLogicalSubscription{{Name: "orders"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: 10, version: tc.version, runningVersion: tc.running,
				dbname: "app", owner: "app", logicalReplication: tc.lr, parameters: tc.parameters})
			if got := replicationSlotEntries(spec); len(got) != 1 || got[paramMaxReplicationSlots] != tc.want {
				t.Errorf("max_replication_slots = %v, want only %s", got, tc.want)
			}
		})
	}
}

// TestReconcileClusterHoldsReplicationSlotsUntilTheClusterRolls: w6/315. A
// Cluster created before runs the 32 CloudNativePG's webhook wrote into its
// spec and keeps it through any reconcile that rolls nothing, so the operator
// rollout restarts no database, and neither does enabling or disabling a
// publisher. It takes 10 with a restart it takes anyway: a new operand image,
// the restart verb, an added instance, hibernation, a resume or a plan
// change. A Cluster whose spec names no figure keeps none.
func TestReconcileClusterHoldsReplicationSlotsUntilTheClusterRolls(t *testing.T) {
	withBexOperands(t, map[string]string{"17": memoryTestOperand})
	publisher := &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "app"}
	for _, tc := range []struct {
		name      string
		figure    string // the live Cluster's; "" names none
		publishes bool
		live      func(u *unstructured.Unstructured)
		change    func(db *appv1alpha1.Database, p *clusterParams)
		want      string // "" is no figure: CloudNativePG's 32
	}{
		{name: "nothing else changes", figure: "32", want: "32"},
		{name: "a spec that names no figure", want: ""},
		{name: "a reloadable parameter changes", figure: "32", change: func(_ *appv1alpha1.Database, p *clusterParams) {
			p.parameters = map[string]string{"work_mem": "8MB"}
		}, want: "32"},
		{name: "publishing starts", figure: "10", change: func(_ *appv1alpha1.Database, p *clusterParams) {
			p.logicalReplication = publisher
		}, want: "10"},
		{name: "publishing stops", figure: "32", publishes: true, change: func(_ *appv1alpha1.Database, p *clusterParams) {
			p.logicalReplication = nil
		}, want: "32"},
		{name: "a new operand image", figure: "32", live: func(u *unstructured.Unstructured) {
			_ = unstructured.SetNestedField(u.Object, "ghcr.io/bex-co/bex-operator:17.8-postgres-old@sha256:0456", "spec", "imageName")
		}, want: "10"},
		{name: "the restart verb", figure: "32", change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.RestartedAt = "2026-12-22T00:00:00Z"
		}, want: "10"},
		{name: "the restart verb on a publisher", figure: "10", publishes: true, change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.RestartedAt = "2026-12-22T00:00:00Z"
		}, want: "32"},
		{name: "an added instance", figure: "32", change: func(_ *appv1alpha1.Database, p *clusterParams) {
			p.highAvailability = true
		}, want: "10"},
		{name: "hibernation", figure: "32", change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.Suspended = true
		}, want: "10"},
		{name: "a resume", figure: "32", live: func(u *unstructured.Unstructured) {
			u.SetAnnotations(withEntry(u.GetAnnotations(), hibernationAnnotation, "on"))
		}, want: "10"},
		{name: "a plan change", figure: "32", change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.Plan = "pro-4gb"
		}, want: "10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: "tea-a", UID: "db-uid"},
				Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Version: "17"},
			}
			cl, reconcile := clusterReconcileHarness(t, db)
			plan, gb := resolvePlan(db.Spec)
			p := clusterParams{plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app", namespace: db.Namespace}
			if tc.publishes {
				p.logicalReplication = publisher
			}
			want := "10"
			if tc.publishes {
				want = "32"
			}
			if got := replicationSlotEntries(reconcile(p).Object["spec"].(map[string]any)); len(got) != 1 || got[paramMaxReplicationSlots] != want {
				t.Fatalf("a new Cluster runs max_replication_slots %v, want %s", got, want)
			}
			// A Cluster running tc.figure: one created before w6/315 names
			// the 32 CloudNativePG's webhook writes into every spec it admits.
			live := reconcile(p)
			unstructured.RemoveNestedField(live.Object, "spec", "postgresql", "parameters", paramMaxReplicationSlots)
			if tc.figure != "" {
				_ = unstructured.SetNestedField(live.Object, tc.figure, "spec", "postgresql", "parameters", paramMaxReplicationSlots)
			}
			if tc.live != nil {
				tc.live(live)
			}
			if err := cl.Update(context.Background(), live); err != nil {
				t.Fatal(err)
			}
			if tc.change != nil {
				tc.change(db, &p)
				p.plan, p.storageGB = resolvePlan(db.Spec)
			}
			// A second pass converges: a held Cluster stays held, a rolled
			// one keeps the figure it rolled to.
			for range 2 {
				params, _, _ := unstructured.NestedStringMap(reconcile(p).Object, "spec", "postgresql", "parameters")
				if got, found := params[paramMaxReplicationSlots]; got != tc.want || found != (tc.want != "") {
					t.Fatalf("max_replication_slots = %q (set %v), want %q", got, found, tc.want)
				}
			}
		})
	}
}
