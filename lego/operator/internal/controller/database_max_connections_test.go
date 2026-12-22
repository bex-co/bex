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
	"strconv"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestEveryPlansServerRunsItsConnectionLimit: w6/134, w6/m1152. Each plan's
// PostgreSQL runs max_connections at the plan's Render figure
// (render.com/docs/compute-plans) plus PostgreSQL's three superuser-reserved
// slots, as Render's configuration file runs 103 on a 100-connection plan
// (docs/render-artifacts/postgres-wal-settings.md), on the upstream operand
// and on a bex operand alike. No legacy declared value, in any spelling,
// reaches postgresql.conf beside it: PgBouncer's pool and the SNI proxies'
// route admission are sized from the plan's figure.
func TestEveryPlansServerRunsItsConnectionLimit(t *testing.T) {
	serverParameters := func(plan tiers.PostgresTier, declared map[string]string) map[string]any {
		spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: plan.StorageGB, version: "16", dbname: "app", owner: "app", parameters: declared})
		return spec["postgresql"].(map[string]any)["parameters"].(map[string]any)
	}
	declarations := []map[string]string{
		nil,
		{"max_connections": "500"},
		{" MAX_Connections ": "20", "work_mem": "8MB"},
	}
	// Render's 2c-8g (200, w6/m332): the figure is the plan's, not a constant.
	larger := tiers.Postgres.Resolve("basic-4gb")
	larger.ID, larger.MaxConnections = "2c-8g", 200
	ids := tiers.Postgres.IDs()
	plans := make([]tiers.PostgresTier, 0, len(ids)+1)
	plans = append(plans, larger)
	for _, id := range ids {
		plan, _ := tiers.Postgres.ByID(id)
		plans = append(plans, plan)
	}
	for _, operand := range []string{"upstream", "bex"} {
		t.Run(operand, func(t *testing.T) {
			if operand == "bex" {
				withBexOperands(t, map[string]string{"16": "ghcr.io/bex-co/bex-operator:16.15-postgres-abc@sha256:0123"})
			}
			for _, plan := range plans {
				want := strconv.Itoa(int(plan.MaxConnections) + 3)
				for _, declared := range declarations {
					params := serverParameters(plan, declared)
					if params["max_connections"] != want {
						t.Errorf("plan %q declaring %v: max_connections = %v, want the plan's %d plus 3, %s", plan.ID, declared, params["max_connections"], plan.MaxConnections, want)
					}
					for name := range params {
						if name != "max_connections" && strings.EqualFold(strings.TrimSpace(name), "max_connections") {
							t.Errorf("plan %q: declared %q reached postgresql.conf beside the plan's limit", plan.ID, name)
						}
					}
					if declared["work_mem"] != "" && params["work_mem"] != declared["work_mem"] {
						t.Errorf("plan %q: declared work_mem dropped with max_connections: %v", plan.ID, params)
					}
				}
			}
		})
	}
}

// TestARestoredCopyStartsOnTheServerFigure: w6/m1152. A restore or a
// point-in-time copy is a new Cluster, so it starts on the plan's server
// figure, whatever its source ran or declared, with no restart to reach it.
func TestARestoredCopyStartsOnTheServerFigure(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-copy", Namespace: "tea-a", UID: "db-uid"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb"},
	}
	_, reconcile := clusterReconcileHarness(t, db)
	plan, gb := resolvePlan(db.Spec)
	copied := reconcile(clusterParams{
		plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app", namespace: db.Namespace,
		store: &testStore, recovery: &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-source", TargetTime: "2026-12-14T00:00:00Z"},
		parameters: map[string]string{"max_connections": "100"},
	})
	if _, restored, _ := unstructured.NestedMap(copied.Object, "spec", "bootstrap", "recovery"); !restored {
		t.Fatal("the copy does not bootstrap from its source's backups")
	}
	if got, _, _ := unstructured.NestedString(copied.Object, "spec", "postgresql", "parameters", paramMaxConnections); got != "103" {
		t.Errorf("a restored copy starts on max_connections %q, want the plan's 100 plus 3", got)
	}
}

// TestHoldServerConnections: w6/m1152. A running Cluster keeps the figure its
// spec runs, or PostgreSQL's default where it names none, unless that is below
// the floor (a read replica's primary's figure).
func TestHoldServerConnections(t *testing.T) {
	cluster := func(figure string) *unstructured.Unstructured {
		u := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{}}}
		if figure != "" {
			_ = unstructured.SetNestedField(u.Object, figure, "spec", "postgresql", "parameters", paramMaxConnections)
		}
		return u
	}
	for _, tc := range []struct {
		name, live string
		floor      int
		want       string // "" is no figure
	}{
		{"running 100 keeps it", "100", 0, "100"},
		{"running 103 keeps it", "103", 0, "103"},
		{"no figure keeps PostgreSQL's default", "", 0, ""},
		{"a replica at its primary's figure keeps it", "100", 100, "100"},
		{"a replica above its primary's figure keeps it", "103", 100, "103"},
		{"a replica below its primary's figure is raised", "100", 103, "103"},
		{"a replica with no figure takes its primary's", "", 100, "100"},
		{"an unreadable figure is raised to the floor", "many", 103, "103"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			desired := map[string]any{"postgresql": map[string]any{"parameters": map[string]any{paramMaxConnections: "103", "work_mem": "4MB"}}}
			holdRestartParameter(cluster(tc.live), desired, paramMaxConnections, 0, tc.floor)
			got, found, _ := unstructured.NestedString(desired, "postgresql", "parameters", paramMaxConnections)
			if tc.want == "" && found || got != tc.want {
				t.Errorf("max_connections = %q (set %v), want %q", got, found, tc.want)
			}
			if work, _, _ := unstructured.NestedString(desired, "postgresql", "parameters", "work_mem"); work != "4MB" {
				t.Errorf("the hold changed another parameter: work_mem = %q", work)
			}
		})
	}
}

// TestReplicaServerConnections: w6/m1152. A replica that restarts anyway
// takes the plan's figure where its primary runs less; one that does not
// keeps its own, never below its primary's.
func TestReplicaServerConnections(t *testing.T) {
	cluster := func(figure string) *unstructured.Unstructured {
		u := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{}}}
		_ = unstructured.SetNestedField(u.Object, figure, "spec", "postgresql", "parameters", paramMaxConnections)
		return u
	}
	for _, tc := range []struct {
		name          string
		live, primary string
		server        int32
		restarts      bool
		want          string
	}{
		{"restarting under a held primary takes the plan's figure", "100", "100", 103, true, "103"},
		{"restarting under a primary on the figure", "100", "103", 103, true, "103"},
		{"restarting never goes below its primary", "100", "203", 103, true, "203"},
		{"running keeps its figure", "100", "100", 103, false, "100"},
		{"running keeps a figure above its primary's", "103", "100", 103, false, "103"},
		{"running below its primary is raised to it", "100", "103", 103, false, "103"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			desired := map[string]any{"postgresql": map[string]any{"parameters": map[string]any{paramMaxConnections: tc.primary}}}
			replicaServerConnections(cluster(tc.live), desired, tc.server, tc.restarts)
			if got, _, _ := unstructured.NestedString(desired, "postgresql", "parameters", paramMaxConnections); got != tc.want {
				t.Errorf("max_connections = %q, want %q", got, tc.want)
			}
		})
	}
}
