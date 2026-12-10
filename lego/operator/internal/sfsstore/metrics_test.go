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
	"testing"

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
	for _, name := range []string{"bex_sfs_store_capacity_bytes", "bex_sfs_store_available_bytes"} {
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
