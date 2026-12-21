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

package store

import (
	"context"
	"testing"
	"time"
)

// A free cron job meters into cron_instance_seconds from pricing.yaml
// cronJob.billedFrom (w4/m715), not instance_seconds. The freehours sweeper's
// budget input must count both run-time kinds — a window writes one or the
// other, never both — while paid-tier and non-service rows stay out, on the
// hourly leg and on the compacted monthly leg alike.
func TestFreeInstanceSecondsCountsCronAcrossCutoverPG(t *testing.T) {
	s, ws := sandboxCPUTestStore(t, "free-hours-cron")
	ctx := context.Background()
	monthStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := monthStart.Add(48 * time.Hour)
	put := func(id, kind, tier, resourceKind string, at time.Time, quantity int64) {
		t.Helper()
		if err := s.UpsertUsageHourly(ctx, HourlyRow{
			WorkspaceID: ws, ServiceID: id, ResourceKind: resourceKind,
			Kind: kind, Tier: tier, WindowStart: at, Quantity: quantity,
			SourceHealth: []UsageSourceObservation{{Source: UsageSourceInstance, State: UsageSourceHealthy, ExpectedFrom: at}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Pre-cutover free cron hours share instance_seconds; post-cutover hours
	// ride cron_instance_seconds.
	put("crn-a", UsageKindInstanceSeconds, "free", ResourceKindService, monthStart.Add(10*time.Hour), 3600)
	put("crn-a", UsageKindCronInstanceSeconds, "free", ResourceKindService, monthStart.Add(30*time.Hour), 3600)
	// An hour with no run time meters a zero, which the sweep's index leaves
	// out (0430, w22/105) and the sum never needed.
	put("crn-a", UsageKindCronInstanceSeconds, "free", ResourceKindService, monthStart.Add(31*time.Hour), 0)
	// Paid-tier cron run time and non-service rows never count.
	put("crn-b", UsageKindCronInstanceSeconds, "standard", ResourceKindService, monthStart.Add(30*time.Hour), 99999)
	put("pg-a", UsageKindCronInstanceSeconds, "free", ResourceKindPostgres, monthStart.Add(30*time.Hour), 99999)

	compact := func(serviceID, kind, tier, resourceKind string, quantity int64) {
		t.Helper()
		if _, err := s.Pool.Exec(ctx, `
			INSERT INTO usage_monthly (workspace_id, service_id, kind, tier, resource_kind, month, quantity)
			VALUES ($1, $2, $3, $4, $5, $6::date, $7)`,
			ws, serviceID, kind, tier, resourceKind, monthStart.Format(time.DateOnly), quantity); err != nil {
			t.Fatal(err)
		}
	}
	compact("crn-a", UsageKindInstanceSeconds, "free", ResourceKindService, 3600)
	compact("crn-a", UsageKindCronInstanceSeconds, "free", ResourceKindService, 3600)
	compact("crn-c", UsageKindInstanceSeconds, "free", ResourceKindService, 0)
	compact("crn-b", UsageKindCronInstanceSeconds, "standard", ResourceKindService, 99999)

	got, err := s.FreeInstanceSecondsByWorkspace(ctx, monthStart, now)
	if err != nil {
		t.Fatal(err)
	}
	if got[ws] != 14400 {
		t.Fatalf("free seconds for %s = %v, want 14400 (3600 pre-cutover + 3600 post-cutover, hourly + monthly)", ws, got)
	}

	// The one-workspace read a Free web service create asks (w4/m725) counts
	// exactly what the sweeper counts, and a workspace with no Free run time
	// has spent nothing.
	if one, err := s.FreeInstanceSecondsOf(ctx, ws, monthStart, now); err != nil || one != got[ws] {
		t.Fatalf("FreeInstanceSecondsOf(%s) = %d, %v; want the sweeper's %d", ws, one, err, got[ws])
	}
	if none, err := s.FreeInstanceSecondsOf(ctx, "tea-no-free-hours", monthStart, now); err != nil || none != 0 {
		t.Fatalf("FreeInstanceSecondsOf(a workspace with no Free run time) = %d, %v; want 0", none, err)
	}
}
