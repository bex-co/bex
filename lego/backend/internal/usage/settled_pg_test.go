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

package usage

import (
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w2/m1204/t001 against Postgres: the watermark a pass writes is the coverage
// walk's answer. A new App's creation hour it could not meter, and a deleted
// App's last hour, each hold their workspace and kind; a disk hole holds only
// disk.
func TestSettledWatermarksFollowTheCoverageWalkPG(t *testing.T) {
	st, pool, ctx := newCronMinimumStore(t)
	tenant, err := st.CreateTenant(ctx, "settled-walk", store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	ws := tenant.ID
	through := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour)
	healthy := func(service, kind, source string, from time.Time, hours ...int) {
		t.Helper()
		for _, h := range hours {
			if err := st.UpsertUsageRows(ctx, []store.HourlyRow{{WorkspaceID: ws, ServiceID: service, Kind: kind,
				ResourceKind: store.ResourceKindService, WindowStart: through.Add(time.Duration(h) * time.Hour), Quantity: 60,
				SourceHealth: []store.UsageSourceObservation{{Source: source, State: store.UsageSourceHealthy, ExpectedFrom: from}}}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A live App metered through the pass's window, instance and egress.
	healthy("srv-live", store.UsageKindInstanceSeconds, store.UsageSourceInstance, through.Add(-2*time.Hour), -2, -1, 0)
	healthy("srv-live", store.UsageKindEgressBytes, store.UsageSourceHTTP, through.Add(-2*time.Hour), -2, -1, 0)
	// An App created this hour whose first hour could not be metered.
	if err := st.RecordUsageSourceHealth(ctx, []store.UsageSourceRecord{{WorkspaceID: ws, ResourceKind: store.ResourceKindService,
		ServiceID: "srv-new", Kind: store.UsageKindInstanceSeconds, WindowStart: through,
		UsageSourceObservation: store.UsageSourceObservation{Source: store.UsageSourceInstance, State: store.UsageSourceUnavailable, ExpectedFrom: through}}}); err != nil {
		t.Fatal(err)
	}
	// An App deleted in the window, its last hour not metered yet.
	healthy("srv-gone", store.UsageKindInstanceSeconds, store.UsageSourceInstance, through.Add(-2*time.Hour), -2, -1)
	if _, err := pool.Exec(ctx, `DELETE FROM usage_retired_resources WHERE resource_id = 'srv-gone'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO usage_retired_resources (resource_kind, resource_id, workspace_id, name, created_at, retired_at)
		VALUES ('service', 'srv-gone', $1, 'gone', $2, $3)`, ws, through.Add(-2*time.Hour), through.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.CloseUsageSourceStreams(ctx, store.UsageResourceRef{ResourceKind: store.ResourceKindService, ServiceID: "srv-gone"}, through.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// A disk metered an hour, missed the next, and metered the window.
	healthy("srv-live", store.UsageKindDiskGBSeconds, store.UsageSourceDisk, through.Add(-2*time.Hour), -2, 0)

	svc := &Service{Base: &core.Base{Clock: time.Now}, Store: st}
	read := func() map[string]time.Time {
		t.Helper()
		svc.writeSettledWatermarks(ctx, through, true)
		marks, err := st.UsageSettledWatermarks(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]time.Time{}
		for _, m := range marks {
			out[m.WorkspaceID+"/"+m.Kind] = m.SettledBefore
		}
		return out
	}
	end := through.Add(time.Hour)
	marks := read()
	for key, want := range map[string]time.Time{
		ws + "/" + store.UsageKindInstanceSeconds: through,                 // held by the new App and the deleted one
		ws + "/" + store.UsageKindEgressBytes:     end,                     // the disk hole holds only disk
		"/" + store.UsageKindDiskGBSeconds:        through.Add(-time.Hour), // the fleet disk watermark stops at it
	} {
		if got, ok := marks[key]; !ok || !got.Equal(want) {
			t.Errorf("%s = %s (%t), want %s", key, got, ok, want)
		}
	}

	healthy("srv-new", store.UsageKindInstanceSeconds, store.UsageSourceInstance, through, 0)
	if got := read()[ws+"/"+store.UsageKindInstanceSeconds]; !got.Equal(through) {
		t.Errorf("with only the deleted App's last hour left, instance = %s, want %s", got, through)
	}
	healthy("srv-gone", store.UsageKindInstanceSeconds, store.UsageSourceInstance, through.Add(-2*time.Hour), 0)
	if got := read()[ws+"/"+store.UsageKindInstanceSeconds]; !got.Equal(end) {
		t.Errorf("with every hour metered, instance = %s, want %s", got, end)
	}
}
