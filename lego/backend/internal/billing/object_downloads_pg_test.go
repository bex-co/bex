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

package billing

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestObjectDownloadsAreBilledAboveTheBandwidthAllowanceOnce: object storage
// downloads and a service's traffic spend one allowance and bill at one rate
// beyond it. The invoice and the estimate agree, and the reading the S3 surface
// keeps of the same downloads bills nothing.
func TestObjectDownloadsAreBilledAboveTheBandwidthAllowanceOnce(t *testing.T) {
	st, _ := writeOffTestStore(t)
	ctx := context.Background()
	now := time.Date(2027, 3, 20, 12, 0, 0, 0, time.UTC)
	h := now.Add(-80 * time.Hour) // past the export ceiling
	const gib = int64(pricing.BytesPerGiB)

	for name, c := range map[string]struct {
		service, downloads int64
		wantGiB            int64
		wantUSD            string
	}{
		"inside the allowance":           {service: 2 * gib, downloads: 3 * gib, wantUSD: "0.00"},
		"beyond it, downloads included":  {service: 3 * gib, downloads: 102 * gib, wantGiB: 100, wantUSD: "1.50"},
		"downloads alone, no service":    {downloads: 105 * gib, wantGiB: 100, wantUSD: "1.50"},
		"a service alone, no downloads":  {service: 105 * gib, wantGiB: 100, wantUSD: "1.50"},
		"nothing sent but the budgeting": {wantUSD: "0.00"},
	} {
		t.Run(name, func(t *testing.T) {
			ws := settledTenant(t, st, "downloads") // Hobby: 5 GB included
			if c.service > 0 {
				writeUsage(t, st, ws, own(ws, "srv-1"), store.UsageKindEgressBytes, h, c.service)
			}
			for kind, n := range map[string]int64{store.UsageKindEgressBytes: c.downloads, store.UsageKindObjectStorageEgressBytes: max(c.downloads, gib)} {
				if err := st.UpsertUsageHourly(ctx, store.HourlyRow{WorkspaceID: ws, ServiceID: ws, Kind: kind,
					ResourceKind: store.ResourceKindObjectStorage, WindowStart: h, Quantity: n}); err != nil {
					t.Fatal(err)
				}
			}

			ing := &fakeIngester{}
			e := newEmitter(st, ing, now)
			e.Plans = planReader{plan: store.PlanHobby}
			e.emitOnce(ctx, false)
			e.emitOnce(ctx, false) // a second pass finds nothing left
			sent := map[string]string{}
			for _, ev := range ing.allEvents() {
				if name, value, skip := stripeMeterEvent(ev); !skip && ev.CustomerID == ws {
					sent[name+"/"+ev.Properties["service_id"]] = value
				}
			}
			var billed int64
			for _, row := range exportedRows(t, st, ws, store.UsageKindEgressBytes) {
				if !row.emitted {
					t.Errorf("the row of %s was not exported", row.service)
				}
				billed += row.billed
			}
			if billed != c.wantGiB*gib || (len(sent) == 0) != (c.wantGiB == 0) {
				t.Errorf("billed %d bytes, sent to Stripe as %v, want %d GiB", billed, sent, c.wantGiB)
			}
			for key := range sent {
				if !strings.HasPrefix(key, "egress_gib/") {
					t.Errorf("Stripe was sent %s, want the bandwidth meter alone", key)
				}
			}

			rows, err := st.UsageMonthToDate(ctx, ws, now)
			if err != nil {
				t.Fatal(err)
			}
			included, err := pricing.IncludedForWorkspace(ctx, planReader{plan: store.PlanHobby}, ws)
			if err != nil {
				t.Fatal(err)
			}
			if got := pricing.Default.EstimateIncluding(rows, included).TotalUSD; got != c.wantUSD {
				t.Errorf("the estimate is $%s, want $%s", got, c.wantUSD)
			}
		})
	}
}
