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
	"crypto/rand"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w2/m1203: a usage_hourly row Stripe has seen never changes, whichever writer
// reaches it. Each case below seeds an exported row, runs one writer against
// it, and asserts the row still reads what Stripe was sent.

type exportedUsageFixture struct {
	t      *testing.T
	ctx    context.Context
	st     *PGStore
	pool   *pgxpool.Pool
	tenant string
	window time.Time // an hour long past, so the open hour is a different row
}

func newExportedUsageFixture(t *testing.T) *exportedUsageFixture {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := NewPGStore(pool)
	tenant, err := st.CreateTenant(ctx, "usage-final", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenant.ID) })
	return &exportedUsageFixture{t: t, ctx: ctx, st: st, pool: pool, tenant: tenant.ID,
		window: time.Now().UTC().Truncate(time.Hour).Add(-5 * time.Hour)}
}

// seed writes a pending row of quantity and exports it as far as state says:
// "attempted" stamps the attempt (still pending), "emitted" completes it.
func (f *exportedUsageFixture) seed(row HourlyRow, state string) {
	f.t.Helper()
	row.WorkspaceID, row.WindowStart = f.tenant, f.window
	if row.ResourceKind == "" {
		row.ResourceKind = ResourceKindService
	}
	if err := f.st.UpsertUsageHourly(f.ctx, row); err != nil {
		f.t.Fatal(err)
	}
	attempt := UsageExportAttempt{Row: row, TransactionID: "tx-" + f.tenant + row.Kind + row.ServiceID, EventName: row.Kind}
	if err := f.st.MarkUsageAttempted(f.ctx, []UsageExportAttempt{attempt}, time.Now()); err != nil {
		f.t.Fatal(err)
	}
	if state == "emitted" {
		if err := f.st.RecordUsageExportResult(f.ctx, []UsageExportAttempt{attempt}, nil, time.Now()); err != nil {
			f.t.Fatal(err)
		}
	}
}

// quantities reads the workspace's rows of kind by window.
func (f *exportedUsageFixture) quantities(kind string) map[time.Time]int64 {
	f.t.Helper()
	rows, err := f.pool.Query(f.ctx, `SELECT window_start, quantity FROM usage_hourly WHERE workspace_id = $1 AND kind = $2`, f.tenant, kind)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	out := map[time.Time]int64{}
	for rows.Next() {
		var w time.Time
		var q int64
		if err := rows.Scan(&w, &q); err != nil {
			f.t.Fatal(err)
		}
		out[w.UTC()] = q
	}
	return out
}

func (f *exportedUsageFixture) lateRecords() int64 {
	f.t.Helper()
	n, err := f.st.UsageLateWriteRecords(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	return n
}

func counted(kind, outcome string) float64 {
	return testutil.ToFloat64(usageWritesAfterExport.WithLabelValues(kind, outcome))
}

func TestOverwriteRefusesAnExportedRowAndCountsIt(t *testing.T) {
	for _, state := range []string{"attempted", "emitted"} {
		t.Run(state, func(t *testing.T) {
			f := newExportedUsageFixture(t)
			kind := UsageKindInstanceSeconds
			f.seed(HourlyRow{ServiceID: "srv-" + state, Kind: kind, Tier: "starter", Quantity: 3600}, state)
			before := counted(kind, usageWriteRefused)

			rewrite := HourlyRow{WorkspaceID: f.tenant, ServiceID: "srv-" + state, Kind: kind, Tier: "starter",
				ResourceKind: ResourceKindService, WindowStart: f.window, Quantity: 1800}
			if err := f.st.UpsertUsageHourly(f.ctx, rewrite); err != nil {
				t.Fatalf("a refused overwrite must not fail the meter: %v", err)
			}
			if got := f.quantities(kind)[f.window]; got != 3600 {
				t.Fatalf("exported row = %d, want it unchanged at 3600", got)
			}
			if got := counted(kind, usageWriteRefused) - before; got != 1 {
				t.Fatalf("refusals counted = %v, want 1", got)
			}
			// Re-metering the same value is a re-run, not a breach.
			rewrite.Quantity = 3600
			if err := f.st.UpsertUsageHourly(f.ctx, rewrite); err != nil {
				t.Fatal(err)
			}
			if got := counted(kind, usageWriteRefused) - before; got != 1 {
				t.Fatalf("refusals counted after an identical rewrite = %v, want still 1", got)
			}
		})
	}
}

func TestOverwriteUpdatesAPendingRow(t *testing.T) {
	f := newExportedUsageFixture(t)
	row := HourlyRow{WorkspaceID: f.tenant, ServiceID: "srv-pending", Kind: UsageKindInstanceSeconds, Tier: "starter",
		ResourceKind: ResourceKindService, WindowStart: f.window, Quantity: 100}
	for _, q := range []int64{100, 250} {
		row.Quantity = q
		if err := f.st.UpsertUsageHourly(f.ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.quantities(UsageKindInstanceSeconds)[f.window]; got != 250 {
		t.Fatalf("pending row = %d, want the rewrite 250", got)
	}
}

// exportedRowWriters is every path that adds to or overwrites usage_hourly. A
// new writer belongs in this table: its guard is what this test proves.
var exportedRowWriters = []struct {
	name         string
	kind         string
	resourceKind string
	service      string
	// write applies a late amount of 700 to f.window; it must not error.
	write func(f *exportedUsageFixture, row HourlyRow)
	// redirects is whether the amount lands in the open hour (additions) or is
	// dropped (overwrites).
	redirects bool
}{
	{name: "upsert", kind: UsageKindInstanceSeconds, resourceKind: ResourceKindService, service: "srv-w",
		write: func(f *exportedUsageFixture, row HourlyRow) {
			row.Quantity = 700
			if err := f.st.UpsertUsageHourly(f.ctx, row); err != nil {
				f.t.Fatal(err)
			}
		}},
	{name: "sandbox compute", kind: UsageKindSandboxComputeSeconds, resourceKind: ResourceKindSandbox, service: "sbx-w", redirects: true,
		write: func(f *exportedUsageFixture, row HourlyRow) {
			err := pgx.BeginFunc(f.ctx, f.pool, func(tx pgx.Tx) error {
				_, err := addSandboxUsage(f.ctx, tx, f.tenant, row.ServiceID, row.Kind, row.Tier, []sandboxUsageChunk{{window: f.window, quantity: 700}})
				return err
			})
			if err != nil {
				f.t.Fatal(err)
			}
		}},
	{name: "sandbox storage", kind: UsageKindSandboxSnapshotGBSeconds, resourceKind: ResourceKindSandbox, service: "obj-w", redirects: true,
		write: func(f *exportedUsageFixture, row HourlyRow) {
			err := pgx.BeginFunc(f.ctx, f.pool, func(tx pgx.Tx) error {
				_, err := addSandboxUsage(f.ctx, tx, f.tenant, row.ServiceID, row.Kind, "", []sandboxUsageChunk{{window: f.window, quantity: 700}})
				return err
			})
			if err != nil {
				f.t.Fatal(err)
			}
		}},
	{name: "object storage", kind: UsageKindObjectStorageGBSeconds, resourceKind: ResourceKindObjectStorage, redirects: true,
		write: func(f *exportedUsageFixture, row HourlyRow) {
			if err := f.st.AddObjectStorageUsage(f.ctx, rand.Text(), []ObjectStorageUsageDelta{{WorkspaceID: f.tenant, Kind: row.Kind, Window: f.window, Quantity: 700}}); err != nil {
				f.t.Fatal(err)
			}
		}},
	{name: "bypassing the Go guards", kind: UsageKindInstanceSeconds, resourceKind: ResourceKindService, service: "srv-raw",
		write: func(f *exportedUsageFixture, row HourlyRow) {
			if _, err := f.pool.Exec(f.ctx, `UPDATE usage_hourly SET quantity = 700, unbilled = true
				WHERE workspace_id = $1 AND service_id = $2 AND kind = $3 AND window_start = $4`,
				f.tenant, row.ServiceID, row.Kind, f.window); err != nil {
				f.t.Fatal(err)
			}
		}},
}

func TestNoWriterChangesAnExportedRow(t *testing.T) {
	for _, w := range exportedRowWriters {
		for _, state := range []string{"attempted", "emitted"} {
			t.Run(w.name+"/"+state, func(t *testing.T) {
				f := newExportedUsageFixture(t)
				service := w.service
				if service == "" {
					service = f.tenant // an object storage row is the workspace's own
				}
				row := HourlyRow{ServiceID: service, Kind: w.kind, ResourceKind: w.resourceKind, Quantity: 1000}
				f.seed(row, state)
				row.WorkspaceID, row.WindowStart = f.tenant, f.window
				lateBefore := f.lateRecords()

				w.write(f, row)

				got := f.quantities(w.kind)
				if got[f.window] != 1000 {
					t.Fatalf("exported row = %d, want it unchanged at 1000", got[f.window])
				}
				var unbilled bool
				if err := f.pool.QueryRow(f.ctx, `SELECT unbilled FROM usage_hourly WHERE workspace_id = $1 AND kind = $2 AND window_start = $3`,
					f.tenant, w.kind, f.window).Scan(&unbilled); err != nil || unbilled {
					t.Fatalf("exported row unbilled = %v (err %v), want false", unbilled, err)
				}
				var open int64
				for window, q := range got {
					if window != f.window {
						open += q
					}
				}
				// Only a write that bypasses the Go guards reaches the trigger.
				wantLate := int64(0)
				if w.name == "bypassing the Go guards" {
					wantLate = 1
				}
				if got := f.lateRecords() - lateBefore; got != wantLate {
					t.Fatalf("trigger recorded %d late writes, want %d", got, wantLate)
				}
				if w.redirects && open != 700 {
					t.Fatalf("open-hour rows hold %d, want the late 700 added there", open)
				}
				if !w.redirects && open != 0 {
					t.Fatalf("a refused write left %d in other hours", open)
				}
			})
		}
	}
}

func TestTheTriggerKeepsAnExportedRowAndRecordsTheWrite(t *testing.T) {
	f := newExportedUsageFixture(t)
	row := HourlyRow{ServiceID: "srv-trigger", Kind: UsageKindInstanceSeconds, Tier: "starter", Quantity: 1000}
	f.seed(row, "attempted")
	before := f.lateRecords()

	if _, err := f.pool.Exec(f.ctx, `UPDATE usage_hourly SET quantity = 5, unbilled = true
		WHERE workspace_id = $1 AND service_id = 'srv-trigger' AND window_start = $2`, f.tenant, f.window); err != nil {
		t.Fatal(err)
	}
	if got := f.quantities(UsageKindInstanceSeconds)[f.window]; got != 1000 {
		t.Fatalf("quantity = %d, want 1000 kept", got)
	}
	if got := f.lateRecords() - before; got != 1 {
		t.Fatalf("late writes recorded = %d, want 1", got)
	}
	var oldQ, newQ int64
	if err := f.pool.QueryRow(f.ctx, `SELECT old_quantity, new_quantity FROM usage_late_writes
		WHERE workspace_id = $1 ORDER BY id DESC LIMIT 1`, f.tenant).Scan(&oldQ, &newQ); err != nil || oldQ != 1000 || newQ != 5 {
		t.Fatalf("late write = old %d new %d (err %v), want 1000 -> 5", oldQ, newQ, err)
	}

	// The export-state columns the emitter and the repair path write stay writable.
	attempt := UsageExportAttempt{Row: HourlyRow{WorkspaceID: f.tenant, ServiceID: "srv-trigger", Kind: UsageKindInstanceSeconds,
		Tier: "starter", ResourceKind: ResourceKindService, WindowStart: f.window}, TransactionID: "tx-" + f.tenant + row.Kind + row.ServiceID, EventName: row.Kind}
	if err := f.st.RecordUsageExportResult(f.ctx, []UsageExportAttempt{attempt}, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := f.pool.QueryRow(f.ctx, `SELECT billing_export_state FROM usage_hourly WHERE workspace_id = $1 AND service_id = 'srv-trigger'`, f.tenant).Scan(&state); err != nil || state != "emitted" {
		t.Fatalf("state = %q (err %v), want emitted", state, err)
	}
	if got := f.lateRecords() - before; got != 1 {
		t.Fatalf("stamping an export result recorded a late write: %d", got)
	}
}

func TestThePendingRowIsNotGuardedByTheTrigger(t *testing.T) {
	f := newExportedUsageFixture(t)
	f.seed(HourlyRow{ServiceID: "srv-open", Kind: UsageKindInstanceSeconds, Tier: "starter", Quantity: 1}, "attempted")
	before := f.lateRecords()
	if _, err := f.pool.Exec(f.ctx, `UPDATE usage_hourly SET billing_export_state = 'pending', billing_export_attempted_at = NULL
		WHERE workspace_id = $1`, f.tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE usage_hourly SET quantity = 9 WHERE workspace_id = $1`, f.tenant); err != nil {
		t.Fatal(err)
	}
	if got := f.quantities(UsageKindInstanceSeconds)[f.window]; got != 9 {
		t.Fatalf("a reset pending row = %d, want 9", got)
	}
	if got := f.lateRecords() - before; got != 0 {
		t.Fatalf("late writes recorded for a pending row = %d", got)
	}
}
