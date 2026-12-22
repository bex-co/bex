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

// renderWorkerCounts are the worker counts Render's configuration file runs on
// its reference basic_256mb (docs/render-artifacts/postgres-wal-settings.md,
// read 2026-12-21).
var renderWorkerCounts = map[string]string{
	"max_worker_processes":             "8",
	"max_parallel_workers":             "1",
	"max_parallel_workers_per_gather":  "1",
	"max_parallel_maintenance_workers": "1",
}

// TestClusterSpecRunsRendersWorkerCounts: w6/311. A new Cluster on every plan
// runs Render's max_worker_processes 8 and one parallel worker, where
// CloudNativePG ran 32 and 32 and PostgreSQL 2 and 2, on a bex operand and the
// upstream image alike. A tenant's legacy declared value of any spelling wins
// and gets no second entry beside it.
func TestClusterSpecRunsRendersWorkerCounts(t *testing.T) {
	for _, operand := range []string{"upstream", "bex"} {
		t.Run(operand, func(t *testing.T) {
			if operand == "bex" {
				withBexOperands(t, map[string]string{"17": memoryTestOperand})
			}
			for _, id := range tiers.Postgres.IDs() {
				plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: id})
				spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app"})
				params, _, _ := unstructured.NestedStringMap(spec, "postgresql", "parameters")
				for name, want := range renderWorkerCounts {
					if params[name] != want {
						t.Errorf("%s: %s = %q, want Render's %s", id, name, params[name], want)
					}
				}
			}
			plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-4gb"})
			spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app",
				parameters: map[string]string{" Max_Parallel_Workers_Per_Gather ": "2", "max_worker_processes": "16"}})
			params, _, _ := unstructured.NestedStringMap(spec, "postgresql", "parameters")
			if params[" Max_Parallel_Workers_Per_Gather "] != "2" || params["max_worker_processes"] != "16" {
				t.Errorf("a tenant's declared values did not win: %v", params)
			}
			for name := range params {
				if name != " Max_Parallel_Workers_Per_Gather " && strings.EqualFold(strings.TrimSpace(name), "max_parallel_workers_per_gather") {
					t.Errorf("the default %q stands beside the tenant's declared spelling", name)
				}
			}
			if params["max_parallel_workers"] != "1" || params["max_parallel_maintenance_workers"] != "1" {
				t.Errorf("a declared setting withheld the other defaults: %v", params)
			}
		})
	}
}

// TestReconcileClusterHoldsWorkerProcessesUntilTheClusterRolls: w6/311. A
// Cluster created before, on CloudNativePG's 32 worker processes and two
// parallel workers, takes the three parallel settings on its next reconcile,
// since they reload, and keeps its 32 worker processes through any reconcile
// that rolls nothing, so the operator rollout restarts no database. It takes
// 8 with a restart it takes anyway: a new operand image, the restart verb, an
// added instance, hibernation, a resume or a plan change.
func TestReconcileClusterHoldsWorkerProcessesUntilTheClusterRolls(t *testing.T) {
	withBexOperands(t, map[string]string{"17": memoryTestOperand})
	for _, tc := range []struct {
		name   string
		live   func(u *unstructured.Unstructured)
		change func(db *appv1alpha1.Database, p *clusterParams)
		want   string // "" is no figure: CloudNativePG's 32
	}{
		{name: "nothing else changes", want: ""},
		{name: "a reloadable parameter changes", change: func(_ *appv1alpha1.Database, p *clusterParams) {
			p.parameters = map[string]string{"work_mem": "8MB"}
		}, want: ""},
		{name: "a new operand image", live: func(u *unstructured.Unstructured) {
			_ = unstructured.SetNestedField(u.Object, "ghcr.io/bex-co/bex-operator:17.8-postgres-old@sha256:0456", "spec", "imageName")
		}, want: "8"},
		{name: "the restart verb", change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.RestartedAt = "2026-12-22T00:00:00Z"
		}, want: "8"},
		{name: "an added instance", change: func(_ *appv1alpha1.Database, p *clusterParams) {
			p.highAvailability = true
		}, want: "8"},
		{name: "hibernation", change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.Suspended = true
		}, want: "8"},
		{name: "a resume", live: func(u *unstructured.Unstructured) {
			u.SetAnnotations(withEntry(u.GetAnnotations(), hibernationAnnotation, "on"))
		}, want: "8"},
		{name: "a plan change", change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.Plan = "pro-4gb"
		}, want: "8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: "tea-a", UID: "db-uid"},
				Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Version: "17"},
			}
			cl, reconcile := clusterReconcileHarness(t, db)
			plan, gb := resolvePlan(db.Spec)
			p := clusterParams{plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app", namespace: db.Namespace}
			if got, _, _ := unstructured.NestedString(reconcile(p).Object, "spec", "postgresql", "parameters", paramMaxWorkerProcesses); got != "8" {
				t.Fatalf("a new Cluster runs max_worker_processes %q, want 8", got)
			}
			// A Cluster created before w6/311, on CloudNativePG's and
			// PostgreSQL's figures.
			live := reconcile(p)
			for name := range renderWorkerCounts {
				unstructured.RemoveNestedField(live.Object, "spec", "postgresql", "parameters", name)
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
				if got, found := params[paramMaxWorkerProcesses]; got != tc.want || found != (tc.want != "") {
					t.Fatalf("max_worker_processes = %q (set %v), want %q", got, found, tc.want)
				}
				for _, name := range []string{"max_parallel_workers", "max_parallel_workers_per_gather", "max_parallel_maintenance_workers"} {
					if params[name] != "1" {
						t.Errorf("%s = %q, want 1 with no restart: it reloads", name, params[name])
					}
				}
			}
		})
	}
}

// TestReplicaWorkerProcesses: w6/311. A read replica never runs fewer worker
// processes than its primary. One that restarts anyway takes its primary's
// figure, unless the primary's spec ran more before this pass: the primary
// reaches the lower figure only with the restart this pass starts, so the
// replica keeps the higher one until its next restart. One that does not
// restart keeps its own figure, raised to its primary's if it runs below it.
func TestReplicaWorkerProcesses(t *testing.T) {
	cluster := func(figure, version string) *unstructured.Unstructured {
		u := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{}}}
		u.SetResourceVersion(version)
		if figure != "" {
			_ = unstructured.SetNestedField(u.Object, figure, "spec", "postgresql", "parameters", paramMaxWorkerProcesses)
		}
		return u
	}
	for _, tc := range []struct {
		name          string
		live, primary string // "" is no figure: CloudNativePG's 32
		created       bool
		before        int
		restarts      bool
		want          string
	}{
		{"restarting with its primary, which drops to 8 in this pass, keeps 32", "", "8", false, 32, true, "32"},
		{"restarting after its primary dropped to 8 takes 8", "", "8", false, 8, true, "8"},
		{"restarting after its primary dropped, kept at 32, takes 8", "32", "8", false, 8, true, "8"},
		{"restarting under a primary still on 32 keeps 32", "", "", false, 32, true, ""},
		{"a new replica of a primary dropping in this pass starts on 32", "", "8", true, 32, true, "32"},
		{"a new replica of a primary on 8 starts on 8", "", "8", true, 8, true, "8"},
		{"running keeps CloudNativePG's 32", "", "8", false, 8, false, ""},
		{"running keeps 32 while its primary drops", "", "8", false, 32, false, ""},
		{"running on 8 keeps it", "8", "8", false, 8, false, "8"},
		{"running below its primary is raised to it", "8", "", false, 32, false, "32"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parameters := map[string]any{"work_mem": "4MB"}
			if tc.primary != "" {
				parameters[paramMaxWorkerProcesses] = tc.primary
			}
			desired := map[string]any{"postgresql": map[string]any{"parameters": parameters}}
			version := "7"
			if tc.created {
				version = ""
			}
			replicaWorkerProcesses(cluster(tc.live, version), desired, tc.before, tc.restarts)
			got, found, _ := unstructured.NestedString(desired, "postgresql", "parameters", paramMaxWorkerProcesses)
			if got != tc.want || found != (tc.want != "") {
				t.Errorf("max_worker_processes = %q (set %v), want %q", got, found, tc.want)
			}
			if work, _, _ := unstructured.NestedString(desired, "postgresql", "parameters", "work_mem"); work != "4MB" {
				t.Errorf("another parameter changed: work_mem = %q", work)
			}
		})
	}
}

// TestClusterWorkerProcesses: a Cluster whose spec names no figure runs
// CloudNativePG's 32, and one not yet created runs none.
func TestClusterWorkerProcesses(t *testing.T) {
	for _, tc := range []struct {
		name, figure, version string
		want                  int
	}{
		{"a new Cluster", "8", "", 0},
		{"no figure", "", "7", 32},
		{"8", "8", "7", 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{}}}
			u.SetResourceVersion(tc.version)
			if tc.figure != "" {
				_ = unstructured.SetNestedField(u.Object, tc.figure, "spec", "postgresql", "parameters", paramMaxWorkerProcesses)
			}
			if got := clusterWorkerProcesses(u); got != tc.want {
				t.Errorf("clusterWorkerProcesses = %d, want %d", got, tc.want)
			}
		})
	}
}
