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

package sfsstore

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// scrape gathers the collector the way the agent's /metrics does.
func scrape(t *testing.T, s *Store) map[string][]*dto.Metric {
	t.Helper()
	registry := prometheus.NewRegistry()
	registry.MustRegister(NewCollector(s))
	families, err := registry.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	byName := map[string][]*dto.Metric{}
	for _, family := range families {
		byName[family.GetName()] = family.GetMetric()
	}
	return byName
}

func usedByWorkspace(metrics []*dto.Metric) map[string]float64 {
	used := map[string]float64{}
	for _, m := range metrics {
		for _, label := range m.GetLabel() {
			if label.GetName() == "workspace" {
				used[label.GetValue()] = m.GetGauge().GetValue()
			}
		}
	}
	return used
}

func TestMetricsHaveOneUsageSeriesPerWorkspaceAndDropADeletedOne(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	mustPut(t, s, wsA, sfs2)
	mustPut(t, s, wsB, sfs1)
	k.use(t, s, wsA, sfs1, 3*gib)
	k.use(t, s, wsA, sfs2, 1*gib)
	k.use(t, s, wsB, sfs1, 5*gib)

	metrics := scrape(t, s)
	used := usedByWorkspace(metrics["bex_sfs_workspace_used_bytes"])
	if len(metrics["bex_sfs_workspace_used_bytes"]) != 2 || used[wsA] != float64(4*gib) || used[wsB] != float64(5*gib) {
		t.Fatalf("bex_sfs_workspace_used_bytes = %v, want one series per workspace with its total", used)
	}
	for _, name := range []string{"bex_sfs_store_capacity_bytes", "bex_sfs_store_available_bytes", "bex_sfs_store_inodes", "bex_sfs_store_inodes_free"} {
		if m := metrics[name]; len(m) != 1 || m[0].GetGauge().GetValue() <= 0 {
			t.Errorf("%s = %v, want the root filesystem's size", name, m)
		}
	}
	if m := metrics["bex_sfs_rebalance_errors_total"]; len(m) != 1 || m[0].GetCounter().GetValue() != 0 {
		t.Errorf("bex_sfs_rebalance_errors_total = %v, want 0", m)
	}

	if err := s.Delete(wsA); err != nil {
		t.Fatal(err)
	}
	reapAll(t, s)
	used = usedByWorkspace(scrape(t, s)["bex_sfs_workspace_used_bytes"])
	if _, ok := used[wsA]; ok || len(used) != 1 {
		t.Fatalf("after deleting %s, bex_sfs_workspace_used_bytes = %v, want only %s", wsA, used, wsB)
	}

	k.fail = errors.New("EIO")
	s.cfg.WorkspaceLimit = 1 * gib // every limit has to change, and every write fails
	_ = s.RebalanceAll()
	if m := scrape(t, s)["bex_sfs_rebalance_errors_total"]; len(m) != 1 || m[0].GetCounter().GetValue() != 1 {
		t.Fatalf("bex_sfs_rebalance_errors_total after a failed pass = %v, want 1", m)
	}
}

func TestMetricsShowFilesAndTheTrash(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	mustPut(t, s, wsA, sfs1)
	k.charge(k.project(t, s, wsA, sfs1), Amount{Bytes: gib, Files: 7})

	gauge := func(metrics map[string][]*dto.Metric, name string) float64 {
		t.Helper()
		if len(metrics[name]) != 1 {
			t.Fatalf("%s = %v, want one series", name, metrics[name])
		}
		return metrics[name][0].GetGauge().GetValue()
	}
	metrics := scrape(t, s)
	if got := usedByWorkspace(metrics["bex_sfs_workspace_used_inodes"]); len(got) != 1 || got[wsA] != 7 {
		t.Errorf("bex_sfs_workspace_used_inodes = %v, want 7 for %s", got, wsA)
	}
	if entries, oldest := gauge(metrics, "bex_sfs_trash_entries"), gauge(metrics, "bex_sfs_trash_oldest_seconds"); entries != 0 || oldest != 0 {
		t.Errorf("an empty trash has %v entries, the oldest %vs old", entries, oldest)
	}

	// The deleted workspace's usage stays until its files are gone, and an
	// entry's age is its name's, so it survives a restart.
	if err := s.Delete(wsA); err != nil {
		t.Fatal(err)
	}
	old := fmt.Sprintf("%s.%s.%d", wsB, sfs1, time.Now().Add(-2*time.Hour).UnixNano())
	if err := os.Mkdir(s.trashPath(old), 0o755); err != nil {
		t.Fatal(err)
	}
	metrics = scrape(t, s)
	if got := usedByWorkspace(metrics["bex_sfs_workspace_used_inodes"]); got[wsA] != 7 {
		t.Errorf("bex_sfs_workspace_used_inodes after the delete = %v, want 7 for %s", got, wsA)
	}
	if entries, oldest := gauge(metrics, "bex_sfs_trash_entries"), gauge(metrics, "bex_sfs_trash_oldest_seconds"); entries != 2 || oldest < 7200 || oldest > 7260 {
		t.Errorf("the trash has %v entries, the oldest %vs old; want 2 and two hours", entries, oldest)
	}
	k.charge(firstProjectID, Amount{Files: 1})
	reapAll(t, s)
	metrics = scrape(t, s)
	if got := metrics["bex_sfs_workspace_used_inodes"]; len(got) != 0 {
		t.Errorf("bex_sfs_workspace_used_inodes of an empty store = %v", got)
	}
	if m := metrics["bex_sfs_trash_errors_total"]; len(m) != 1 || m[0].GetCounter().GetValue() != 0 {
		t.Errorf("bex_sfs_trash_errors_total = %v, want 0", m)
	}
}
