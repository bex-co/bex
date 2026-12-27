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
	"cmp"
	"context"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const memoryTestOperand = "ghcr.io/bex-co/bex-operator:17.9-postgres-abc@sha256:0123"

// clusterMemory is a Cluster spec's CPU and memory, failing the test unless
// its requests equal its limits (a Guaranteed Pod).
func clusterMemory(t *testing.T, spec map[string]any) (cpu, memory string) {
	t.Helper()
	read := func(kind, name string) string {
		value, _, _ := unstructured.NestedString(spec, "resources", kind, name)
		return value
	}
	cpu, memory = read("requests", "cpu"), read("requests", "memory")
	if read("limits", "cpu") != cpu || read("limits", "memory") != memory {
		t.Errorf("resources %v: requests differ from limits, so the Pod is not Guaranteed", spec["resources"])
	}
	return cpu, memory
}

// TestANewClusterRunsThePlansContainerMemory: w6/m1156. A new free or
// basic-256mb Cluster's instances run in 512Mi, where 256Mi was OOM-killed at
// about 95 of the plan's 100 sessions, while PostgreSQL's own memory stays on
// the plan's 256 MB: shared_buffers 64MB, as Render runs on a basic_256mb
// (docs/render-artifacts/postgres-wal-settings.md), and duckdb.max_memory 32
// (MB). Every other plan runs in its RAM.
func TestANewClusterRunsThePlansContainerMemory(t *testing.T) {
	withBexOperands(t, map[string]string{"17": memoryTestOperand})
	for _, id := range tiers.Postgres.IDs() {
		plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: id})
		spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app"})
		want := plan.Memory
		if id == "free" || id == "basic-256mb" {
			want = "512Mi"
		}
		if cpu, memory := clusterMemory(t, spec); cpu != plan.CPU || memory != want {
			t.Errorf("%s: a new Cluster runs %s/%s, want %s/%s", id, cpu, memory, plan.CPU, want)
		}
		if want != "512Mi" {
			continue
		}
		params, _, _ := unstructured.NestedMap(spec, "postgresql", "parameters")
		if params["shared_buffers"] != "64MB" || params["duckdb.max_memory"] != "32" {
			t.Errorf("%s: shared_buffers %v, duckdb.max_memory %v; want 64MB and 32, from the plan's 256 MB", id, params["shared_buffers"], params["duckdb.max_memory"])
		}
	}
}

// TestReconcileClusterHoldsThePlansRAMUntilTheClusterRolls: w6/m1156. A
// basic-256mb Cluster created on 256Mi keeps it through a reconcile that rolls
// nothing, a reloadable parameter change included, so the operator rollout
// restarts no database. It takes the 512Mi container with a restart it takes
// anyway: a new operand image, the restart verb, an added instance,
// hibernation, a resume, or a plan change from another size.
func TestReconcileClusterHoldsThePlansRAMUntilTheClusterRolls(t *testing.T) {
	withBexOperands(t, map[string]string{"17": memoryTestOperand})
	for _, tc := range []struct {
		name string
		// from is the plan the Cluster was created on, basic-256mb when empty.
		from   string
		live   func(u *unstructured.Unstructured)
		change func(db *appv1alpha1.Database, p *clusterParams)
		want   string
	}{
		{name: "nothing else changes", want: "256Mi"},
		{name: "a reloadable parameter changes", change: func(_ *appv1alpha1.Database, p *clusterParams) {
			p.parameters = map[string]string{"work_mem": "8MB"}
		}, want: "256Mi"},
		{name: "free becomes basic-256mb, the same size", from: "free", change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.Plan = "basic-256mb"
		}, want: "256Mi"},
		{name: "a new operand image", live: func(u *unstructured.Unstructured) {
			_ = unstructured.SetNestedField(u.Object, "ghcr.io/bex-co/bex-operator:17.8-postgres-old@sha256:0456", "spec", "imageName")
		}, want: "512Mi"},
		{name: "the restart verb", change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.RestartedAt = "2026-12-21T00:00:00Z"
		}, want: "512Mi"},
		{name: "an added instance", change: func(_ *appv1alpha1.Database, p *clusterParams) {
			p.highAvailability = true
		}, want: "512Mi"},
		{name: "hibernation", change: func(db *appv1alpha1.Database, _ *clusterParams) {
			db.Spec.Suspended = true
		}, want: "512Mi"},
		{name: "a resume", live: func(u *unstructured.Unstructured) {
			u.SetAnnotations(withEntry(u.GetAnnotations(), hibernationAnnotation, "on"))
		}, want: "512Mi"},
		{name: "a plan change from basic-1gb", live: func(u *unstructured.Unstructured) {
			_ = unstructured.SetNestedField(u.Object, postgresResources("500m", "1Gi"), "spec", "resources")
		}, want: "512Mi"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: "tea-a", UID: "db-uid"},
				Spec:       appv1alpha1.DatabaseSpec{Plan: cmp.Or(tc.from, "basic-256mb"), Version: "17"},
			}
			cl, reconcile := clusterReconcileHarness(t, db)
			plan, gb := resolvePlan(db.Spec)
			p := clusterParams{plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app", namespace: db.Namespace}
			if _, memory := clusterMemory(t, reconcile(p).Object["spec"].(map[string]any)); memory != "512Mi" {
				t.Fatalf("a new Cluster runs %s, want 512Mi", memory)
			}
			// A Cluster created before w6/m1156, on the plan's RAM.
			live := reconcile(p)
			_ = unstructured.SetNestedField(live.Object, postgresResources("100m", "256Mi"), "spec", "resources")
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
			// one keeps the container it rolled to.
			for range 2 {
				got := reconcile(p)
				cpu, memory := clusterMemory(t, got.Object["spec"].(map[string]any))
				if cpu != "100m" || memory != tc.want {
					t.Fatalf("the Cluster runs %s/%s, want 100m/%s", cpu, memory, tc.want)
				}
				if p.parameters["work_mem"] != "" {
					if work, _, _ := unstructured.NestedString(got.Object, "spec", "postgresql", "parameters", "work_mem"); work != "8MB" {
						t.Errorf("the hold withheld a reloadable parameter: work_mem = %q", work)
					}
				}
			}
		})
	}
}

// TestHoldContainerMemoryHoldsOnlyThePlansRAM: the hold keeps only a Cluster
// that runs exactly its plan's CPU and RAM, and only on a plan whose
// container is larger; anything else is left to clusterPodsRoll.
func TestHoldContainerMemoryHoldsOnlyThePlansRAM(t *testing.T) {
	small := tiers.Postgres.Resolve("basic-256mb")
	large := tiers.Postgres.Resolve("basic-1gb")
	live := func(resources map[string]any, version string) *unstructured.Unstructured {
		u := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"resources": resources}}}
		u.SetResourceVersion(version)
		return u
	}
	for _, tc := range []struct {
		name string
		live *unstructured.Unstructured
		plan tiers.PostgresTier
		held bool
	}{
		{"a running Cluster on the plan's RAM", live(postgresResources("100m", "256Mi"), "7"), small, true},
		{"the RAM spelled in bytes", live(postgresResources("0.1", "268435456"), "7"), small, true},
		{"a new Cluster", live(nil, ""), small, false},
		{"already on the container memory", live(postgresResources("100m", "512Mi"), "7"), small, false},
		{"another plan's resources", live(postgresResources("500m", "1Gi"), "7"), small, false},
		{"the plan's RAM with another CPU", live(postgresResources("500m", "256Mi"), "7"), small, false},
		{"a limit above the request", live(map[string]any{
			"requests": map[string]any{"cpu": "100m", "memory": "256Mi"},
			"limits":   map[string]any{"cpu": "100m", "memory": "512Mi"},
		}, "7"), small, false},
		{"a plan whose container is its RAM", live(postgresResources("500m", "1Gi"), "7"), large, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			desired := map[string]any{"resources": postgresResources(tc.plan.CPU, tc.plan.ServerMemory())}
			projected, held := holdContainerMemory(tc.live, desired, tc.plan)
			if held != tc.held {
				t.Fatalf("held = %v, want %v", held, tc.held)
			}
			running, _, _ := unstructured.NestedMap(tc.live.Object, "spec", "resources")
			switch {
			case held && !sameResourceQuantities(desired["resources"].(map[string]any), running):
				t.Errorf("held desired %v, want the running %v", desired["resources"], running)
			case held && !sameResourceQuantities(projected.(map[string]any), postgresResources(tc.plan.CPU, tc.plan.ServerMemory())):
				t.Errorf("projected %v, want the plan's container", projected)
			case !held && !sameResourceQuantities(desired["resources"].(map[string]any), postgresResources(tc.plan.CPU, tc.plan.ServerMemory())):
				t.Errorf("an unheld Cluster's desired resources changed to %v", desired["resources"])
			}
		})
	}
}

// TestAReadReplicaFollowsItsPrimarysContainer: a replica copies its live
// primary's resources (readReplicaClusterSpec), so it keeps the RAM its
// primary holds, and rolls to the container once its primary has.
func TestAReadReplicaFollowsItsPrimarysContainer(t *testing.T) {
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-256mb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
	replica := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"instances": int64(1), "resources": postgresResources("100m", "256Mi"),
	}}}
	replica.SetResourceVersion("7")
	for _, tc := range []struct {
		name, primary string
		rolls         bool
	}{
		{"its primary holds the plan's RAM", "256Mi", false},
		{"its primary rolled to the container", "512Mi", true},
	} {
		primary := map[string]any{"resources": postgresResources("100m", tc.primary)}
		spec := readReplicaClusterSpec(db, "a", primary, nil)
		if _, memory := clusterMemory(t, spec); memory != tc.primary {
			t.Errorf("%s: the replica runs %s, want its primary's %s", tc.name, memory, tc.primary)
		}
		if got := clusterPodsRoll(replica, spec, false, ""); got != tc.rolls {
			t.Errorf("%s: the replica rolls = %v, want %v", tc.name, got, tc.rolls)
		}
	}
}

// plannerSettings are the five planner and memory settings Render's
// configuration file sets (w6/310).
var plannerSettings = []string{"effective_cache_size", "work_mem", "maintenance_work_mem", "random_page_cost", "effective_io_concurrency"}

// TestClusterSpecRunsRendersPlannerSettings: w6/310. A basic-256mb runs the
// planner and memory settings Render's configuration file runs on its
// basic_256mb (docs/render-artifacts/postgres-wal-settings.md, 2026-12-21),
// where PostgreSQL's defaults plan for 4 GB of cache and spinning disks. A
// larger plan's memory settings are the same shares of its RAM, never of the
// 512Mi container a 256 MB plan runs in. Every image gets them, and a legacy
// declared value of any spelling wins, with no second entry beside it.
func TestClusterSpecRunsRendersPlannerSettings(t *testing.T) {
	render := map[string]any{"effective_cache_size": "192MB", "work_mem": "1654kB", "maintenance_work_mem": "16MB", "random_page_cost": "1.1", "effective_io_concurrency": "200"}
	want := map[string]map[string]any{
		"free":        render,
		"basic-256mb": render,
		"basic-1gb":   {"effective_cache_size": "768MB", "work_mem": "6616kB", "maintenance_work_mem": "64MB", "random_page_cost": "1.1", "effective_io_concurrency": "200"},
		"pro-4gb":     {"effective_cache_size": "3072MB", "work_mem": "26464kB", "maintenance_work_mem": "256MB", "random_page_cost": "1.1", "effective_io_concurrency": "200"},
	}
	parameters := func(id string, tenant map[string]string) map[string]any {
		plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: id})
		spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app", parameters: tenant})
		params, _, _ := unstructured.NestedMap(spec, "postgresql", "parameters")
		return params
	}
	for _, operand := range []string{"upstream", "bex"} {
		t.Run(operand, func(t *testing.T) {
			operands := map[string]string{}
			if operand == "bex" {
				operands["17"] = memoryTestOperand
			}
			withBexOperands(t, operands)
			for id, settings := range want {
				params := parameters(id, nil)
				for _, name := range plannerSettings {
					if params[name] != settings[name] {
						t.Errorf("%s: %s = %v, want %v", id, name, params[name], settings[name])
					}
				}
			}
			declared := map[string]string{"Work_Mem": "8MB", " random_page_cost": "4", "effective_cache_size": "1GB"}
			params := parameters("basic-256mb", declared)
			for key, value := range declared {
				if name := strings.ToLower(strings.TrimSpace(key)); params[name] != value {
					t.Errorf("declared %q=%s: parameters[%q] = %v, want the tenant's value", key, value, name, params[name])
				}
			}
			for _, key := range []string{"Work_Mem", " random_page_cost"} {
				if v, ok := params[key]; ok {
					t.Errorf("declared %q: projected in its own spelling (%v) beside the canonical name", key, v)
				}
			}
			if params["maintenance_work_mem"] != "16MB" || params["effective_io_concurrency"] != "200" {
				t.Errorf("an undeclared setting lost the platform's value: %v", params)
			}
		})
	}
}

// TestARunningClusterTakesThePlannerSettingsWithoutARoll: w6/310. A
// basic-256mb Cluster from before, on PostgreSQL's defaults and the plan's
// 256Mi, takes all five on its next reconcile with nothing that rolls its
// Pods: its resources and image stay. All five reload, so CloudNativePG
// applies them with no restart.
func TestARunningClusterTakesThePlannerSettingsWithoutARoll(t *testing.T) {
	withBexOperands(t, map[string]string{"17": memoryTestOperand})
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: "tea-a", UID: "db-uid"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-256mb", Version: "17"},
	}
	cl, reconcile := clusterReconcileHarness(t, db)
	plan, gb := resolvePlan(db.Spec)
	p := clusterParams{plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app", namespace: db.Namespace}
	live := reconcile(p)
	_ = unstructured.SetNestedField(live.Object, postgresResources("100m", "256Mi"), "spec", "resources")
	for _, name := range plannerSettings {
		unstructured.RemoveNestedField(live.Object, "spec", "postgresql", "parameters", name)
	}
	if err := cl.Update(context.Background(), live); err != nil {
		t.Fatal(err)
	}
	got := reconcile(p)
	params, _, _ := unstructured.NestedStringMap(got.Object, "spec", "postgresql", "parameters")
	for _, name := range plannerSettings {
		if params[name] == "" {
			t.Errorf("the running Cluster did not take %s: %v", name, params)
		}
	}
	if _, memory := clusterMemory(t, got.Object["spec"].(map[string]any)); memory != "256Mi" {
		t.Errorf("the Cluster runs %s, want the 256Mi it ran: the settings rolled its Pods", memory)
	}
	if image, _, _ := unstructured.NestedString(got.Object, "spec", "imageName"); image != memoryTestOperand {
		t.Errorf("imageName = %q, want %q kept", image, memoryTestOperand)
	}
}
