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
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w2/m1204: BEX_STRIPE_EXPORT_SETTLED. off keeps the ceiling alone; shadow
// keeps it but stamps rows as they settle and counts what settled export would
// have sent wrong; on ships settled rows every fast pass.

func TestParseSettledMode(t *testing.T) {
	for in, want := range map[string]SettledMode{"": SettledOff, "off": SettledOff, "shadow": SettledShadow, "on": SettledOn} {
		if got, err := ParseSettledMode(in); err != nil || got != want {
			t.Errorf("ParseSettledMode(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"1", "true", "ON", "shadows"} {
		if _, err := ParseSettledMode(bad); err == nil {
			t.Errorf("ParseSettledMode(%q) accepted", bad)
		}
	}
}

// Each mode's passes: off never reads the settled predicate, shadow stamps on
// every pass and exports nothing early, on admits settled rows in both passes.
func TestSettledModesSealAndStamp(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 7, 0, 0, time.UTC)
	settledBefore := now.Add(-DefaultSettledAfter)
	for _, c := range []struct {
		mode        SettledMode
		wantSettled time.Time
		// Without fast kinds or settled export a fast pass has nothing it
		// could select.
		wantSelects, wantStamps int
	}{
		{SettledOff, time.Time{}, 1, 0},
		{"", time.Time{}, 1, 0},
		{SettledShadow, time.Time{}, 1, 2},
		{SettledOn, settledBefore, 2, 0},
	} {
		t.Run(string(c.mode), func(t *testing.T) {
			st := &fakeEmitterStore{}
			e := newEmitter(st, &fakeIngester{}, now)
			e.Settled = c.mode
			e.emitOnce(context.Background(), false)
			e.emitOnce(context.Background(), true)
			if len(st.selCalls) != c.wantSelects {
				t.Fatalf("selects = %d, want %d", len(st.selCalls), c.wantSelects)
			}
			for i, call := range st.selCalls {
				if !call.seal.SettledBefore.Equal(c.wantSettled) {
					t.Errorf("pass %d seal SettledBefore = %s, want %s", i, call.seal.SettledBefore, c.wantSettled)
				}
			}
			if !st.selCalls[0].sealBefore.Equal(e.ceiling(now)) || (len(st.selCalls) > 1 && !st.selCalls[1].sealBefore.IsZero()) {
				t.Errorf("selects = %+v; want the ceiling on the full pass only", st.selCalls)
			}
			if len(st.settledCalls) != c.wantStamps {
				t.Fatalf("stamp passes = %d, want %d", len(st.settledCalls), c.wantStamps)
			}
			for _, call := range st.settledCalls {
				if !call.floor.Equal(e.ceiling(now)) || !call.seal.SettledBefore.Equal(settledBefore) {
					t.Errorf("stamps from %s before %s, want from the ceiling %s before %s", call.floor, call.seal.SettledBefore, e.ceiling(now), settledBefore)
				}
			}
			// A fast pass reads nothing below the ceiling: the full pass
			// ships those rows.
			if len(st.selCalls) > 1 && !st.selCalls[1].floor.Equal(e.ceiling(now)) {
				t.Errorf("fast pass floor = %s, want the ceiling %s", st.selCalls[1].floor, e.ceiling(now))
			}
		})
	}
}

// With settled export on or in shadow, the fast pass runs even with no fast
// kind, since it is what ships (or stamps) settled rows within minutes.
func TestSettledExportRunsTheFastPassWithoutFastKinds(t *testing.T) {
	for _, mode := range []SettledMode{SettledShadow, SettledOn} {
		st := &fakeEmitterStore{}
		e := newEmitter(st, &fakeIngester{}, time.Date(2026, 12, 20, 10, 7, 0, 0, time.UTC))
		e.Settled, e.Interval, e.FastInterval = mode, time.Hour, 5*time.Millisecond
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		e.Run(ctx)
		cancel()
		// on selects settled rows on each fast pass, shadow stamps them.
		passes := len(st.selCalls)
		if mode == SettledShadow {
			passes = len(st.settledCalls)
		}
		if passes < 3 {
			t.Errorf("%s: %d passes in 200ms of a 5ms fast interval, want the fast pass running", mode, passes)
		}
	}
}

// The shadow counts a row whose quantity moved after it settled when the
// ceiling ships it, and an allowance meter's row its stamp found late.
func TestSettledShadowCountsMismatches(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 7, 0, 0, time.UTC)
	window := now.Add(-50 * time.Hour)
	settled, same := int64(40), int64(60)
	moved := row("tea-a", "sbx-1", store.UsageKindSandboxCPUSeconds, "1c-2g", "sandbox", 60, window)
	moved.SettledQuantity = &settled
	kept := row("tea-a", "sbx-2", store.UsageKindSandboxCPUSeconds, "1c-2g", "sandbox", 60, window)
	kept.SettledQuantity = &same
	never := row("tea-a", "sbx-3", store.UsageKindSandboxCPUSeconds, "1c-2g", "sandbox", 60, window)
	st := &fakeEmitterStore{queue: [][]store.HourlyRow{{moved, kept, never}},
		settledStamps: []store.SettledStamp{{Kind: store.UsageKindEgressBytes, LateBehind: true}, {Kind: store.UsageKindEgressBytes}}}
	metrics := NewMetrics(prometheus.NewRegistry())
	e := newEmitter(st, &fakeIngester{}, now)
	e.Settled, e.Metrics = SettledShadow, metrics

	e.emitOnce(context.Background(), false)
	if got := testutil.ToFloat64(metrics.settledMismatch.WithLabelValues(store.UsageKindSandboxCPUSeconds, mismatchQuantity)); got != 1 {
		t.Errorf("quantity mismatches = %v, want 1: the row that moved, not the one that kept its value or never settled", got)
	}
	if got := testutil.ToFloat64(metrics.settledMismatch.WithLabelValues(store.UsageKindEgressBytes, mismatchOrder)); got != 1 {
		t.Errorf("order mismatches = %v, want 1", got)
	}
	if st.stampedCount() != 3 {
		t.Errorf("stamped %d, want all three shipped at the ceiling", st.stampedCount())
	}
}
