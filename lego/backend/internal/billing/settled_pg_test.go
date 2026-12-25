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
	"fmt"
	"math/rand"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w2/m1204 against Postgres: the emitter's settled export, the monthly
// allowance under it, and attack windows declared, narrowed or withdrawn after
// their hours shipped.

func settledTenant(t *testing.T, st *store.PGStore, prefix string) string {
	t.Helper()
	tenant, err := st.CreateTenant(context.Background(), prefix+"-"+strconv.FormatInt(time.Now().UnixNano(), 36), store.PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	return tenant.ID
}

// own names a resource of ws: usage_hourly's key has no workspace, so two
// workspaces' rows of one service id at one hour would be one row.
func own(ws, id string) string { return id + "-" + ws }

func settle(t *testing.T, st *store.PGStore, marks ...store.UsageSettledWatermark) {
	t.Helper()
	if err := st.ReplaceUsageSettledWatermarks(context.Background(), store.RollupSettledKinds, marks); err != nil {
		t.Fatal(err)
	}
}

func writeUsage(t *testing.T, st *store.PGStore, ws, service, kind string, window time.Time, quantity int64) {
	t.Helper()
	if err := st.UpsertUsageHourly(context.Background(), store.HourlyRow{WorkspaceID: ws, ServiceID: service, Kind: kind,
		ResourceKind: store.ResourceKindService, WindowStart: window, Quantity: quantity}); err != nil {
		t.Fatal(err)
	}
}

type exportedRow struct {
	service  string
	window   time.Time
	quantity int64
	billed   int64 // what was sent; meaningful when emitted
	emitted  bool
	settled  *int64
}

// exportedRows reads ws's rows of kind in UsageBefore's order.
func exportedRows(t *testing.T, st *store.PGStore, ws, kind string) []exportedRow {
	t.Helper()
	rows, err := st.Pool.Query(context.Background(), `
		SELECT service_id, window_start, quantity, COALESCE(billing_export_quantity, quantity),
		       billing_export_state = 'emitted', settled_quantity
		FROM usage_hourly WHERE workspace_id = $1 AND kind = $2
		ORDER BY window_start, resource_kind, service_id`, ws, kind)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []exportedRow
	for rows.Next() {
		var r exportedRow
		if err := rows.Scan(&r.service, &r.window, &r.quantity, &r.billed, &r.emitted, &r.settled); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// inOrderOwed is what rows owe in one in-order pass over the month: each
// above the allowance its predecessors left, an attack hour owing nothing and
// using none of it.
func inOrderOwed(rows []exportedRow, allowance int64, attack func(exportedRow) bool) int64 {
	var before, owed int64
	for _, r := range rows {
		if attack != nil && attack(r) {
			continue
		}
		owed += owedAbove(before, r.quantity, allowance)
		before += r.quantity
	}
	return owed
}

// On: a settled row ships on the fast pass, a row whose workspace has not
// settled its hour waits, and a kind with no settled predicate waits for the
// ceiling. Shadow: nothing ships early, each settled row is stamped once, and
// the ceiling's export counts a row whose quantity moved after it settled.
func TestSettledExportAgainstPostgres(t *testing.T) {
	st, _ := writeOffTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Hour).Add(7 * time.Minute)
	h := now.Truncate(time.Hour).Add(-2 * time.Hour)
	settledWS, waitingWS := settledTenant(t, st, "settled-on"), settledTenant(t, st, "settled-wait")
	writeUsage(t, st, settledWS, own(settledWS, "srv-1"), store.UsageKindInstanceSeconds, h, 3600)
	writeUsage(t, st, waitingWS, own(waitingWS, "srv-2"), store.UsageKindInstanceSeconds, h, 3600)
	if err := st.UpsertUsageHourly(ctx, store.HourlyRow{WorkspaceID: settledWS, ServiceID: settledWS, Kind: store.UsageKindObjectStorageGBSeconds,
		ResourceKind: store.ResourceKindObjectStorage, WindowStart: h, Quantity: 10}); err != nil {
		t.Fatal(err)
	}
	settle(t, st,
		store.UsageSettledWatermark{WorkspaceID: settledWS, Kind: store.UsageKindInstanceSeconds, SettledBefore: h.Add(time.Hour)},
		store.UsageSettledWatermark{WorkspaceID: waitingWS, Kind: store.UsageKindInstanceSeconds, SettledBefore: h},
		store.UsageSettledWatermark{WorkspaceID: settledWS, Kind: store.UsageKindObjectStorageGBSeconds, SettledBefore: now})

	t.Run("shadow", func(t *testing.T) {
		metrics := NewMetrics(prometheus.NewRegistry())
		e := newEmitter(st, &fakeIngester{}, now)
		e.Settled, e.Metrics = SettledShadow, metrics
		e.emitOnce(ctx, true)
		e.emitOnce(ctx, false)
		for _, ws := range []string{settledWS, waitingWS} {
			for _, r := range exportedRows(t, st, ws, store.UsageKindInstanceSeconds) {
				if r.emitted {
					t.Fatalf("shadow shipped %s's row early", ws)
				}
			}
		}
		rows := exportedRows(t, st, settledWS, store.UsageKindInstanceSeconds)
		if len(rows) != 1 || rows[0].settled == nil || *rows[0].settled != 3600 {
			t.Fatalf("settled row = %+v, want it stamped at 3600", rows)
		}
		if rows := exportedRows(t, st, waitingWS, store.UsageKindInstanceSeconds); rows[0].settled != nil {
			t.Fatal("the row whose hour has not settled was stamped")
		}
		// The row moves after it settled (a writer the guards miss), and the
		// ceiling ships it: the shadow counts what settled export would have
		// sent wrong. The quantity is moved behind the trigger's back too, as
		// only rows Stripe has seen are kept.
		if _, err := st.Pool.Exec(ctx, `UPDATE usage_hourly SET quantity = 3000 WHERE workspace_id = $1 AND kind = $2`,
			settledWS, store.UsageKindInstanceSeconds); err != nil {
			t.Fatal(err)
		}
		late := newEmitter(st, &fakeIngester{}, h.Add(50*time.Hour))
		late.Settled, late.Metrics = SettledShadow, metrics
		late.Epoch = h.Add(-time.Hour)
		late.emitOnce(ctx, false)
		if got := testutil.ToFloat64(metrics.settledMismatch.WithLabelValues(store.UsageKindInstanceSeconds, mismatchQuantity)); got != 1 {
			t.Errorf("quantity mismatches = %v, want 1", got)
		}
		if rows := exportedRows(t, st, settledWS, store.UsageKindInstanceSeconds); !rows[0].emitted {
			t.Fatal("the ceiling did not ship the row")
		}
	})

	t.Run("on", func(t *testing.T) {
		writeUsage(t, st, settledWS, own(settledWS, "srv-3"), store.UsageKindInstanceSeconds, h, 1800)
		ing := &fakeIngester{}
		e := newEmitter(st, ing, now)
		e.Settled = SettledOn
		e.emitOnce(ctx, true)
		shipped := map[string]bool{}
		for _, ev := range ing.allEvents() {
			shipped[ev.CustomerID+"/"+ev.Properties["service_id"]+"/"+ev.EventType] = true
		}
		if !shipped[settledWS+"/"+own(settledWS, "srv-3")+"/"+store.UsageKindInstanceSeconds] {
			t.Error("the settled row did not ship on the fast pass")
		}
		if shipped[waitingWS+"/"+own(waitingWS, "srv-2")+"/"+store.UsageKindInstanceSeconds] {
			t.Error("a row whose workspace has not settled its hour shipped")
		}
		if shipped[settledWS+"/"+settledWS+"/"+store.UsageKindObjectStorageGBSeconds] {
			t.Error("a kind with no settled predicate shipped before the ceiling")
		}
	})
}

// Property (w2/m1204/t004): rows of an allowance meter arrive across resources in any
// order, as independent meter cursors write them, and the emitter runs between
// arrivals with settled export on. Each workspace's watermark is the coverage
// walk's answer: the oldest hour any of its resources has not metered, among
// the resources the rollup has reached. Every billed quantity then equals one
// in-order pass, so the allowance is never spent twice. With the watermark
// replaced by "the row exists" (the row's own meter is done), a late earlier
// row of another resource makes both rows spend the same allowance.
func TestSettledExportKeepsAllowancesExactAgainstPostgres(t *testing.T) {
	st, _ := writeOffTestStore(t)
	ctx := context.Background()
	rng := rand.New(rand.NewSource(1204))
	now := time.Now().UTC().Truncate(time.Hour).Add(7 * time.Minute)
	included := pricing.Default.IncludedFor(store.PlanHobby)
	const hours = 5
	base := now.Truncate(time.Hour).Add(-(hours + 3) * time.Hour)
	if base.Month() != now.Truncate(time.Hour).Add(-3*time.Hour).Month() {
		base = base.AddDate(0, 0, -1) // keep every hour in one month
	}
	lateArrivals := 0
	for trial := range 12 {
		for _, kind := range []string{store.UsageKindEgressBytes, store.UsageKindBuildSeconds} {
			allowance := included[kind]
			if allowance <= 0 {
				t.Fatalf("hobby includes no %s", kind)
			}
			ws := settledTenant(t, st, fmt.Sprintf("allowance-%d", trial))
			resources := 2 + rng.Intn(3)
			start := make([]int, resources)   // the hour each resource's stream starts
			written := make([]int, resources) // rows written so far
			for r := range start {
				start[r] = rng.Intn(hours / 2)
			}
			mean := 2 * allowance / int64(resources*hours)
			passed := 0 // hours the rollup has reached
			e := newEmitter(st, &fakeIngester{}, now)
			e.Settled, e.Plans = SettledOn, planReader{plan: store.PlanHobby}
			for {
				var ready []int
				for r := range start {
					if next := start[r] + written[r]; next < hours && next < passed {
						ready = append(ready, r)
					}
				}
				switch {
				case passed < hours && (len(ready) == 0 || rng.Intn(3) == 0):
					passed++
				case len(ready) > 0:
					r := ready[rng.Intn(len(ready))]
					hour := start[r] + written[r]
					if hour < passed-1 {
						lateArrivals++
					}
					writeUsage(t, st, ws, own(ws, fmt.Sprintf("srv-%d", r)), kind, base.Add(time.Duration(hour)*time.Hour), rng.Int63n(2*mean+1))
					written[r]++
				default:
					goto done
				}
				// The walk: the oldest hour any reached resource has not metered.
				mark := passed
				for r := range start {
					if start[r] < passed {
						mark = min(mark, start[r]+written[r])
					}
				}
				settle(t, st, store.UsageSettledWatermark{WorkspaceID: ws, Kind: kind, SettledBefore: base.Add(time.Duration(mark) * time.Hour)})
				e.emitOnce(ctx, true)
			}
		done:
			e.emitOnce(ctx, true)
			rows := exportedRows(t, st, ws, kind)
			var billed int64
			for _, r := range rows {
				if !r.emitted {
					t.Fatalf("trial %d %s: a row never shipped: %+v", trial, kind, r)
				}
				billed += r.billed
			}
			if want := inOrderOwed(rows, allowance, nil); billed != want {
				t.Fatalf("trial %d %s: billed %d, want the in-order %d (allowance %d): rows %+v", trial, kind, billed, want, allowance, rows)
			}
		}
	}
	if lateArrivals == 0 {
		t.Fatal("no row arrived after a later hour was metered; the property was never exercised")
	}
}

// attackFixture is a Hobby workspace with one service's four egress hours,
// three quarters, a half, a half and a quarter of the allowance.
type attackFixture struct {
	t         *testing.T
	st        *store.PGStore
	ws        string
	hours     []time.Time
	allowance int64
	credits   *attackCreditorFake
}

func newAttackFixture(t *testing.T, st *store.PGStore) *attackFixture {
	t.Helper()
	f := &attackFixture{t: t, st: st, ws: settledTenant(t, st, "attack"), credits: &attackCreditorFake{},
		allowance: pricing.Default.IncludedFor(store.PlanHobby)[store.UsageKindEgressBytes]}
	base := time.Now().UTC().Truncate(time.Hour).Add(-10 * time.Hour)
	if base.Month() != base.Add(4*time.Hour).Month() {
		base = base.Add(-6 * time.Hour)
	}
	for i, share := range []int64{3, 2, 2, 1} {
		at := base.Add(time.Duration(i) * time.Hour)
		f.hours = append(f.hours, at)
		writeUsage(t, st, f.ws, own(f.ws, "srv-1"), store.UsageKindEgressBytes, at, share*f.allowance/4)
	}
	return f
}

// export ships every hour, settled export on.
func (f *attackFixture) export() {
	f.t.Helper()
	settle(f.t, f.st, store.UsageSettledWatermark{WorkspaceID: f.ws, Kind: store.UsageKindEgressBytes, SettledBefore: f.hours[3].Add(time.Hour)})
	e := newEmitter(f.st, &fakeIngester{}, time.Now().UTC())
	e.Settled, e.Plans = SettledOn, planReader{plan: store.PlanHobby}
	e.emitOnce(context.Background(), true)
	for _, r := range exportedRows(f.t, f.st, f.ws, store.UsageKindEgressBytes) {
		if !r.emitted {
			f.t.Fatalf("hour %s did not ship", r.window)
		}
	}
}

func (f *attackFixture) declare(from, to int) string {
	f.t.Helper()
	w, err := f.st.DeclareEgressAttackWindow(context.Background(), store.EgressAttackWindowDeclaration{
		WorkspaceID: f.ws, StartsAt: f.hours[from], EndsAt: f.hours[to].Add(time.Hour), Actor: "ops", Reason: "test attack",
	}, time.Now().UTC())
	if err != nil {
		f.t.Fatal(err)
	}
	return w.ID
}

func (f *attackFixture) withdraw(id string) {
	f.t.Helper()
	if _, _, err := f.st.WithdrawEgressAttackWindow(context.Background(), f.ws, id, "ops", "not an attack", time.Now().UTC()); err != nil {
		f.t.Fatal(err)
	}
}

// credit runs the creditor and returns the bytes it recorded this run, signed.
func (f *attackFixture) credit() int64 {
	f.t.Helper()
	before := len(f.credits.calls)
	a := &AttackCredits{Store: f.st, Stripe: f.credits, Plans: planReader{plan: store.PlanHobby}}
	if err := a.RunOnce(context.Background()); err != nil {
		f.t.Fatal(err)
	}
	var bytes int64
	for _, c := range f.credits.calls[before:] {
		if c.WorkspaceID == f.ws {
			bytes += c.Bytes
		}
	}
	return bytes
}

// assertWhole checks the month's billed egress, net of every credit and
// debit, equals the in-order computation with the windows covering covered.
func (f *attackFixture) assertWhole(covered ...int) {
	f.t.Helper()
	var credited int64
	for _, c := range f.credits.calls {
		if c.WorkspaceID == f.ws {
			credited += c.Bytes
		}
	}
	rows := exportedRows(f.t, f.st, f.ws, store.UsageKindEgressBytes)
	var billed int64
	for _, r := range rows {
		billed += r.billed
	}
	want := inOrderOwed(rows, f.allowance, func(r exportedRow) bool {
		for _, i := range covered {
			if r.window.Equal(f.hours[i]) {
				return true
			}
		}
		return false
	})
	if billed-credited != want {
		f.t.Errorf("billed %d - credited %d = %d, want the in-order %d", billed, credited, billed-credited, want)
	}
}

// w2/m1204/t005: with hours shipping minutes after they end, a window is nearly always
// declared after its hours shipped. Declared then, it is credited; withdrawn
// after the credit, debited; narrowed (withdrawn and declared narrower),
// debited for the hours it no longer covers; declared before export, its hours
// ship as 0 and nothing is credited.
func TestAttackWindowsAfterSettledExportAgainstPostgres(t *testing.T) {
	st, _ := writeOffTestStore(t)
	t.Run("declared after export is credited", func(t *testing.T) {
		f := newAttackFixture(t, st)
		f.export()
		f.declare(1, 1)
		if got := f.credit(); got != f.allowance/2 {
			t.Errorf("credit = %d bytes, want %d", got, f.allowance/2)
		}
		f.assertWhole(1)
		if got := f.credit(); got != 0 {
			t.Errorf("a second run recorded %d more", got)
		}
	})
	t.Run("withdrawn after the credit is debited", func(t *testing.T) {
		f := newAttackFixture(t, st)
		f.export()
		id := f.declare(1, 1)
		f.credit()
		f.withdraw(id)
		if got := f.credit(); got != -f.allowance/2 {
			t.Errorf("debit = %d bytes, want %d", got, -f.allowance/2)
		}
		f.assertWhole()
		if last := f.credits.calls[len(f.credits.calls)-1]; last.AmountCents >= 0 {
			t.Errorf("the debit's amount is %d cents; a debit is negative here, a positive invoice item", last.AmountCents)
		}
	})
	t.Run("narrowed is debited for what it no longer covers", func(t *testing.T) {
		f := newAttackFixture(t, st)
		f.export()
		id := f.declare(1, 2)
		if got := f.credit(); got != f.allowance {
			t.Errorf("credit for two hours = %d, want %d", got, f.allowance)
		}
		f.withdraw(id)
		f.declare(1, 1)
		if got := f.credit(); got != -f.allowance/2 {
			t.Errorf("partial debit = %d, want %d", got, -f.allowance/2)
		}
		f.assertWhole(1)
	})
	t.Run("declared before export ships as 0 with no credit", func(t *testing.T) {
		f := newAttackFixture(t, st)
		f.declare(1, 1)
		f.export()
		if rows := exportedRows(t, st, f.ws, store.UsageKindEgressBytes); rows[1].billed != 0 {
			t.Errorf("the attack hour shipped %d, want 0", rows[1].billed)
		}
		if got := f.credit(); got != 0 {
			t.Errorf("credit = %d, want none", got)
		}
		f.assertWhole(1)
	})
}

// w2/m1204/t011: sandboxes observed at random times, the emitter running between
// samples with settled export on. A running sandbox's next sample adds its
// interval to the hours it spans, so an hour shipped before that sample would
// see the addition moved to the open hour (w2/m1203). No addition ever is:
// every hour ships only once no sample can still add to it, so no row lands
// in the real current hour, which the simulation never reaches.
func TestSettledExportNeverShipsAGrowingSandboxHourAgainstPostgres(t *testing.T) {
	st, _ := writeOffTestStore(t)
	ctx := context.Background()
	rng := rand.New(rand.NewSource(2204))
	realHour := time.Now().UTC().Truncate(time.Hour)
	start, end := realHour.Add(-9*time.Hour), realHour.Add(-2*time.Hour)
	ws := settledTenant(t, st, "settled-sandbox")
	type sample struct {
		sandbox, phase string
		at             time.Time
	}
	var samples []sample
	for _, id := range []string{own(ws, "sbx-a"), own(ws, "sbx-b"), own(ws, "sbx-c")} {
		for at := start.Add(time.Duration(rng.Intn(600)) * time.Second); at.Before(end); at = at.Add(time.Duration(30+rng.Intn(40*60)) * time.Second) {
			phase := "running"
			if rng.Intn(5) == 0 {
				phase = "suspended"
			}
			samples = append(samples, sample{id, phase, at})
		}
		samples = append(samples, sample{id, "terminated", end})
	}
	slices.SortFunc(samples, func(a, b sample) int { return a.at.Compare(b.at) })
	exported := 0
	for _, smp := range samples {
		if err := st.ObserveSandboxMeter(ctx, store.SandboxMeterObservation{WorkspaceID: ws, SandboxID: smp.sandbox, Phase: smp.phase,
			Tier: "1c-2g", WeightMilli: 1000, MemoryMiB: 2048, UsageBilled: true, ObservedAt: smp.at}); err != nil {
			t.Fatal(err)
		}
		ing := &fakeIngester{}
		e := newEmitter(st, ing, smp.at.Add(time.Second))
		e.Settled = SettledOn
		e.Epoch = start.Add(-time.Hour)
		e.emitOnce(ctx, true)
		exported += len(ing.allEvents())
	}
	if exported == 0 {
		t.Fatal("nothing shipped; the simulation never exercised settled export")
	}
	var moved int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM usage_hourly WHERE workspace_id = $1 AND window_start >= $2`,
		ws, realHour).Scan(&moved); err != nil {
		t.Fatal(err)
	}
	if moved != 0 {
		t.Fatalf("%d rows in the open hour: an addition reached an hour already shipped", moved)
	}
}
