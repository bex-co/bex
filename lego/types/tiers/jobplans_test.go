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

package tiers

import "testing"

// TestJobPlansMatchRendersTable pins each one-off job plan id to the bex rung
// with Render's CPU and memory for it (render.com/docs/one-off-jobs).
func TestJobPlansMatchRendersTable(t *testing.T) {
	render := map[string][2]string{
		"plan-srv-006": {"500m", "512Mi"},
		"plan-srv-008": {"1", "2Gi"},
		"plan-srv-010": {"2", "4Gi"},
		"plan-srv-011": {"4", "8Gi"},
		"plan-srv-013": {"4", "16Gi"},
		"plan-srv-014": {"8", "32Gi"},
		"plan-crn-003": {"500m", "512Mi"},
		"plan-crn-005": {"1", "2Gi"},
		"plan-crn-007": {"2", "4Gi"},
		"plan-crn-008": {"4", "8Gi"},
	}
	for id, want := range render {
		tier, cron, ok := JobPlanTier(id)
		if !ok {
			t.Fatalf("%s: unknown", id)
		}
		if cron != (id[5:8] == "crn") {
			t.Fatalf("%s: cron = %v", id, cron)
		}
		cpu, memory, _, ok := Compute.Resources(tier)
		if !ok || cpu != want[0] || memory != want[1] {
			t.Fatalf("%s → %s runs %s/%s, Render's is %s/%s", id, tier, cpu, memory, want[0], want[1])
		}
		if back, ok := JobPlanID(tier, cron); !ok || back != id {
			t.Fatalf("JobPlanID(%s, %v) = %q, want %q", tier, cron, back, id)
		}
	}
	if len(JobPlanIDs(false))+len(JobPlanIDs(true)) != len(render) {
		t.Fatalf("plan ids = %v %v", JobPlanIDs(false), JobPlanIDs(true))
	}
	for _, id := range []string{"plan-srv-012", "starter", "", "plan-crn-006"} {
		if _, _, ok := JobPlanTier(id); ok {
			t.Fatalf("%q must not be a job plan (Free has none)", id)
		}
	}
	if _, ok := JobPlanID("free", false); ok {
		t.Fatal("free has no job plan")
	}
}
