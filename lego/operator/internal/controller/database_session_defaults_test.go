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

// renderSessionSettings are the keepalive, standby and time zone settings
// Render's configuration file runs on its reference basic_256mb
// (docs/render-artifacts/postgres-wal-settings.md, read 2026-12-21).
var renderSessionSettings = map[string]string{
	"tcp_keepalives_idle":         "300",
	"tcp_keepalives_interval":     "60",
	"tcp_keepalives_count":        "5",
	"max_standby_archive_delay":   "-1",
	"max_standby_streaming_delay": "-1",
	"timezone":                    "UTC",
	"log_timezone":                "UTC",
}

// TestClusterSpecRunsRendersSessionSettings: w6/313. Every tenant Postgres, on
// every plan, major and image, with a standby or without, probes an idle
// connection after 5 minutes, never cancels a standby's query for a replay
// conflict and reads UTC, where it ran the kernel's 2 hours, PostgreSQL's 30 s
// and initdb's Etc/UTC. A read replica runs the same. A tenant's legacy
// declared value of any spelling wins and gets no second entry beside it.
func TestClusterSpecRunsRendersSessionSettings(t *testing.T) {
	for _, operand := range []string{"upstream", "bex"} {
		t.Run(operand, func(t *testing.T) {
			if operand == "bex" {
				withBexOperands(t, map[string]string{
					"13": "ghcr.io/bex-co/bex-operator:13.23-postgres-abc@sha256:0123",
					"18": "ghcr.io/bex-co/bex-operator:18.7-postgres-abc@sha256:0123",
				})
			}
			for _, id := range tiers.Postgres.IDs() {
				for _, version := range []string{"13", "18"} {
					plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: id})
					spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, version: version, dbname: "app", owner: "app", highAvailability: plan.SupportsHighAvailability()})
					params, _, _ := unstructured.NestedStringMap(spec, "postgresql", "parameters")
					for name, want := range renderSessionSettings {
						if params[name] != want {
							t.Errorf("%s on %s: %s = %q, want Render's %s", id, version, name, params[name], want)
						}
					}
				}
			}
			plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"})
			primary := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, version: "18", dbname: "app", owner: "app"})
			db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a"},
				Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
			replica, _, _ := unstructured.NestedStringMap(readReplicaClusterSpec(db, "a", primary, nil), "postgresql", "parameters")
			for name, want := range renderSessionSettings {
				if replica[name] != want {
					t.Errorf("read replica: %s = %q, want Render's %s", name, replica[name], want)
				}
			}
			declared := map[string]string{"TimeZone": "Europe/Berlin", " Max_Standby_Streaming_Delay ": "30s", "tcp_keepalives_idle": "60"}
			spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, version: "18", dbname: "app", owner: "app", parameters: declared})
			params, _, _ := unstructured.NestedStringMap(spec, "postgresql", "parameters")
			for key, value := range declared {
				if params[key] != value {
					t.Errorf("declared %s=%s: parameters = %v, want the tenant's value", key, value, params)
				}
			}
			for name := range params {
				canonical := strings.ToLower(strings.TrimSpace(name))
				if _, isDeclared := declared[name]; !isDeclared && (canonical == "timezone" || canonical == "max_standby_streaming_delay") {
					t.Errorf("the default %q stands beside the tenant's declared spelling", name)
				}
			}
			for _, name := range []string{"log_timezone", "max_standby_archive_delay", "tcp_keepalives_interval", "tcp_keepalives_count"} {
				if params[name] != renderSessionSettings[name] {
					t.Errorf("a declared setting withheld %s: %v", name, params)
				}
			}
		})
	}
}

// TestARunningClusterTakesTheSessionSettingsWithoutARoll: w6/313. A Cluster
// created before, with none of the seven settings, takes all of them on its
// next reconcile, since each reloads, with its image and container kept, so
// the operator rollout restarts no database.
func TestARunningClusterTakesTheSessionSettingsWithoutARoll(t *testing.T) {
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
	for name := range renderSessionSettings {
		unstructured.RemoveNestedField(live.Object, "spec", "postgresql", "parameters", name)
	}
	if err := cl.Update(context.Background(), live); err != nil {
		t.Fatal(err)
	}
	got := reconcile(p)
	params, _, _ := unstructured.NestedStringMap(got.Object, "spec", "postgresql", "parameters")
	for name, want := range renderSessionSettings {
		if params[name] != want {
			t.Errorf("the running Cluster runs %s = %q, want %s: %v", name, params[name], want, params)
		}
	}
	if _, memory := clusterMemory(t, got.Object["spec"].(map[string]any)); memory != "256Mi" {
		t.Errorf("the Cluster runs %s, want the 256Mi it ran: the settings rolled its Pods", memory)
	}
	if image, _, _ := unstructured.NestedString(got.Object, "spec", "imageName"); image != memoryTestOperand {
		t.Errorf("imageName = %q, want %q kept", image, memoryTestOperand)
	}
}
