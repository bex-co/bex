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
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w2/m1204: after each complete pass the rollup writes, per workspace and
// kind, the hour before which every meter has finished with that workspace's
// rows of that kind, and the export ships a row once its hour is before it.

func watermarkOf(marks []store.UsageSettledWatermark, workspace, kind string) (time.Time, bool) {
	for _, m := range marks {
		if m.WorkspaceID == workspace && m.Kind == kind {
			return m.SettledBefore, true
		}
	}
	return time.Time{}, false
}

// A hole holds its own workspace and kind, and nothing else: not the
// workspace's other kinds, not another workspace's rows of the kind. Disk is
// not a rollup kind, so its hole holds no rollup watermark.
func TestRollupWatermarksHoldOnlyTheirWorkspaceAndKind(t *testing.T) {
	end := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	hole := end.Add(-3 * time.Hour)
	marks := rollupWatermarks([]store.UsageHole{
		{WorkspaceID: "tea-a", ServiceID: "srv-1", Kind: store.UsageKindEgressBytes, Source: store.UsageSourceHTTP},
		{WorkspaceID: "tea-a", ServiceID: "srv-2", Kind: store.UsageKindEgressBytes, Source: store.UsageSourceDirect, Window: hole},
		{WorkspaceID: "tea-a", ServiceID: "srv-1", Kind: store.UsageKindInstanceSeconds, Source: store.UsageSourceInstance},
		{WorkspaceID: "tea-b", ServiceID: "srv-3", Kind: store.UsageKindEgressBytes, Source: store.UsageSourceHTTP},
		{WorkspaceID: "tea-a", ServiceID: "srv-1", Kind: store.UsageKindDiskGBSeconds, Source: store.UsageSourceDisk, Window: hole},
		// A hole after the pass's last window (a later hour not metered yet)
		// does not lift the cap.
		{WorkspaceID: "tea-b", ServiceID: "srv-3", Kind: store.UsageKindBuildSeconds, Source: store.UsageSourceBuild, Window: end.Add(time.Hour)},
	}, end)
	for _, c := range []struct {
		workspace, kind string
		want            time.Time
	}{
		{"tea-a", store.UsageKindEgressBytes, hole},
		{"tea-a", store.UsageKindInstanceSeconds, end},
		{"tea-b", store.UsageKindEgressBytes, end},
		{"tea-b", store.UsageKindBuildSeconds, end},
	} {
		if got, ok := watermarkOf(marks, c.workspace, c.kind); !ok || !got.Equal(c.want) {
			t.Errorf("%s %s settled before %s (%t), want %s", c.workspace, c.kind, got, ok, c.want)
		}
	}
	if _, ok := watermarkOf(marks, "tea-a", store.UsageKindDiskGBSeconds); ok {
		t.Error("disk got a per-workspace watermark; its meter runs behind one fleet cursor")
	}
	if len(marks) != 4 {
		t.Errorf("marks = %+v, want 4", marks)
	}
}

// The disk watermark is the hour after the meter's cursor, or its oldest
// fillable hole in any workspace, since the meter re-meters every disk from
// there.
func TestDiskWatermarkStopsAtTheOldestDiskHole(t *testing.T) {
	end := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	cursor := end.Add(-time.Hour)
	if at := diskWatermark(nil, cursor, end); !at.Equal(end) {
		t.Errorf("no hole: %s; want %s", at, end)
	}
	hole := end.Add(-20 * time.Hour)
	frontiers := []store.UsageHole{
		{WorkspaceID: "tea-b", Kind: store.UsageKindDiskGBSeconds, Source: store.UsageSourceDisk, Window: hole},
		{WorkspaceID: "tea-a", Kind: store.UsageKindEgressBytes, Source: store.UsageSourceHTTP, Window: end.Add(-30 * time.Hour)},
	}
	if at := diskWatermark(frontiers, cursor, end); !at.Equal(hole) {
		t.Errorf("disk hole: %s; want the hole %s, not the egress hole", at, hole)
	}
	if at := diskWatermark(nil, end.Add(-5*time.Hour), end); !at.Equal(end.Add(-4 * time.Hour)) {
		t.Errorf("a cursor behind the pass: %s; want the hour after it", at)
	}
	if at := cursorWatermark(end, end); !at.Equal(end) {
		t.Errorf("a cursor at the pass's end: %s; want it capped at %s", at, end)
	}
}

func settledTestService(t *testing.T, st *memUsageStore, prom string, now time.Time) *Service {
	return &Service{Base: &core.Base{Client: buildFakeClientWithDatastores(t), Namespace: "default", Clock: func() time.Time { return now }},
		Store: st, PromBase: prom}
}

// A complete pass replaces every watermark it can vouch for; a pass that
// could not list the Apps leaves the rollup kinds' watermarks as the last
// complete pass wrote them, and still moves disk and custom domains, which
// read only their own cursors.
func TestRollupWritesTheWatermarksItCanVouchFor(t *testing.T) {
	app := store.App{ID: "srv-w", TenantID: "tea-w", Name: "web", Tier: "starter"}
	st := newMemUsageStore(app)
	st.streams = []store.UsageHole{
		{WorkspaceID: "tea-w", ResourceKind: store.ResourceKindService, ServiceID: "srv-w", Kind: store.UsageKindInstanceSeconds, Source: store.UsageSourceInstance},
		{WorkspaceID: "tea-w", ResourceKind: store.ResourceKindService, ServiceID: "srv-w", Kind: store.UsageKindEgressBytes, Source: store.UsageSourceHTTP},
	}
	tick := time.Date(2026, 12, 20, 10, 2, 0, 0, time.UTC)
	window := tick.Truncate(time.Hour).Add(-time.Hour)
	st.meterCursors = map[string]time.Time{store.UsageKindCustomDomainSeconds: window.Add(-time.Hour)}
	prom := fakeProm(1)
	defer prom.Close()
	svc := settledTestService(t, st, prom.URL, tick)

	svc.rollup(context.Background(), tick)
	marks, _ := st.UsageSettledWatermarks(context.Background())
	for _, kind := range []string{store.UsageKindInstanceSeconds, store.UsageKindEgressBytes} {
		if got, ok := watermarkOf(marks, "tea-w", kind); !ok || !got.Equal(tick.Truncate(time.Hour)) {
			t.Errorf("%s settled before %s (%t), want the end of the window just metered", kind, got, ok)
		}
	}
	if got, ok := watermarkOf(marks, store.FleetWatermark, store.UsageKindCustomDomainSeconds); !ok || !got.Equal(window.Add(time.Hour)) {
		t.Errorf("custom domains settled before %s (%t), want the hour after the cursor the pass advanced to", got, ok)
	}

	// The next pass cannot list the Apps: the rollup kinds keep the hour the
	// last complete pass vouched for.
	st.mu.Lock()
	st.appsErr = errors.New("db down")
	st.mu.Unlock()
	next := tick.Add(time.Hour)
	svc.rollup(context.Background(), next)
	marks, _ = st.UsageSettledWatermarks(context.Background())
	if got, _ := watermarkOf(marks, "tea-w", store.UsageKindEgressBytes); !got.Equal(tick.Truncate(time.Hour)) {
		t.Errorf("after an incomplete pass egress settled before %s, want the last complete pass's %s", got, tick.Truncate(time.Hour))
	}
	if got, _ := watermarkOf(marks, store.FleetWatermark, store.UsageKindCustomDomainSeconds); !got.Equal(next.Truncate(time.Hour)) {
		t.Errorf("custom domains settled before %s, want %s: its meter needs no App list", got, next.Truncate(time.Hour))
	}
}

// A failure that leaves no coverage trace (here a store failure reading an
// App's one-off jobs) could hide a resource with no stream yet, so that pass
// writes no rollup watermark.
func TestAnUntracedFailureHoldsTheRollupWatermarks(t *testing.T) {
	app := store.App{ID: "srv-u", TenantID: "tea-u", Name: "web", Tier: "starter"}
	st := newMemUsageStore(app)
	st.streams = []store.UsageHole{{WorkspaceID: "tea-u", ResourceKind: store.ResourceKindService, ServiceID: "srv-u",
		Kind: store.UsageKindBuildSeconds, Source: store.UsageSourceBuild}}
	st.jobsErr = errors.New("db down")
	prom := fakeProm(1)
	defer prom.Close()
	tick := time.Date(2026, 12, 20, 10, 2, 0, 0, time.UTC)
	settledTestService(t, st, prom.URL, tick).rollup(context.Background(), tick)
	marks, _ := st.UsageSettledWatermarks(context.Background())
	if got, ok := watermarkOf(marks, "tea-u", store.UsageKindBuildSeconds); ok {
		t.Errorf("build settled before %s after an untraced failure; want no rollup watermark", got)
	}
	if st.watermarkWrites != 1 {
		t.Errorf("watermark writes = %d, want 1: disk and custom domains still move", st.watermarkWrites)
	}
}

// Every replica publishes, per kind, the oldest watermark the shared table
// holds, and 0 for a kind with none, so the stalled-watermark alert reads the
// same value whichever replica holds the rollup lock.
func TestPublishSettledWatermarksOldestPerKind(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 30, 0, 0, time.UTC)
	st := newMemUsageStore()
	old, fresh := now.Truncate(time.Hour).Add(-9*time.Hour), now.Truncate(time.Hour)
	st.watermarks = []store.UsageSettledWatermark{
		{WorkspaceID: "tea-a", Kind: store.UsageKindEgressBytes, SettledBefore: fresh},
		{WorkspaceID: "tea-b", Kind: store.UsageKindEgressBytes, SettledBefore: old},
		{WorkspaceID: store.FleetWatermark, Kind: store.UsageKindDiskGBSeconds, SettledBefore: fresh},
	}
	metrics := NewMetrics(prometheus.NewRegistry())
	svc := &Service{Base: &core.Base{Clock: func() time.Time { return now }}, Store: st, Metrics: metrics}
	svc.publishUnmeteredHours(context.Background())
	for kind, want := range map[string]time.Time{store.UsageKindEgressBytes: old, store.UsageKindDiskGBSeconds: fresh} {
		if got := testutil.ToFloat64(metrics.oldestSettled.WithLabelValues(kind)); got != float64(want.Unix()) {
			t.Errorf("%s = %v, want %v", kind, got, want.Unix())
		}
	}
	for _, kind := range slices.Concat(store.RollupSettledKinds, store.FleetSettledKinds) {
		if kind == store.UsageKindEgressBytes || kind == store.UsageKindDiskGBSeconds {
			continue
		}
		if got := testutil.ToFloat64(metrics.oldestSettled.WithLabelValues(kind)); got != 0 {
			t.Errorf("%s = %v, want 0 with no watermark", kind, got)
		}
	}
}
