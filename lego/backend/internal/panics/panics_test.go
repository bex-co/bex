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

package panics_test

import (
	"slices"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/panics"
)

// TestEverySurfaceStartsAtZero: BexApiPanic reads increase(), which cannot see
// a series that first appears at 1, so a replica exports every surface before
// it has met a panic.
func TestEverySurfaceStartsAtZero(t *testing.T) {
	reg := prometheus.NewRegistry()
	panics.Register(reg)
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	if len(families) != 1 || families[0].GetName() != "bex_api_panics_total" {
		t.Fatalf("registered %v, want bex_api_panics_total alone", families)
	}
	var surfaces []string
	for _, m := range families[0].GetMetric() {
		if len(m.GetLabel()) != 1 || m.GetLabel()[0].GetName() != "surface" {
			t.Fatalf("labels %v, want surface alone", m.GetLabel())
		}
		surfaces = append(surfaces, m.GetLabel()[0].GetValue())
		if got := m.GetCounter().GetValue(); got != 0 {
			t.Errorf("%v starts at %v, want 0", m.GetLabel(), got)
		}
	}
	if want := []string{"auth", "graphql", "internal", "mcp", "rest"}; !slices.Equal(surfaces, want) {
		t.Errorf("surfaces %v, want %v", surfaces, want)
	}
}
