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

// w2/m1204: a row is exported before the ceiling only once its kind's settled
// predicate holds for its hour. Each case below seeds the meter state that
// can still add to an hour, checks the outbox holds the row, then moves the
// state on and checks the outbox admits it.

// settledAdmits reports whether the outbox's settled branch admits the
// workspace's pending row of kind and service at window, with the ceiling far
// enough back that it admits nothing by itself.
func settledAdmits(t *testing.T, s *PGStore, ws, kind, service string, window, now time.Time) bool {
	t.Helper()
	seal := UsageSeal{Before: now.Add(-30 * 24 * time.Hour), SettledBefore: now.Add(-65 * time.Minute)}
	rows, err := s.SelectWorkspaceUnemittedUsage(context.Background(), ws, now.Add(-31*24*time.Hour), seal, 1000, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Kind == kind && r.ServiceID == service && r.WindowStart.Equal(window) {
			return true
		}
	}
	return false
}

func TestSettledPredicatesPG(t *testing.T) {
	s, ws := sandboxCPUTestStore(t, "settled-predicates")
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Hour).Add(10 * time.Minute)
	h := now.Truncate(time.Hour).Add(-3 * time.Hour)
	seed := func(row HourlyRow) {
		t.Helper()
		row.WorkspaceID, row.WindowStart = ws, h
		if row.ResourceKind == "" {
			row.ResourceKind = ResourceKindService
		}
		if row.Quantity == 0 {
			row.Quantity = 60
		}
		if err := s.UpsertUsageHourly(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	watermarks := func(marks ...UsageSettledWatermark) {
		t.Helper()
		if err := s.ReplaceUsageSettledWatermarks(ctx, SettledKinds(), marks); err != nil {
			t.Fatal(err)
		}
	}
	admits := func(kind, service string) bool {
		t.Helper()
		return settledAdmits(t, s, ws, kind, service, h, now)
	}

	t.Run("a rollup kind waits for its workspace's watermark", func(t *testing.T) {
		seed(HourlyRow{ServiceID: "srv-1", Kind: UsageKindInstanceSeconds, Tier: "starter"})
		if admits(UsageKindInstanceSeconds, "srv-1") {
			t.Fatal("admitted with no watermark")
		}
		watermarks(UsageSettledWatermark{WorkspaceID: ws, Kind: UsageKindInstanceSeconds, SettledBefore: h})
		if admits(UsageKindInstanceSeconds, "srv-1") {
			t.Fatal("admitted with the watermark at the row's own hour")
		}
		watermarks(UsageSettledWatermark{WorkspaceID: "tea-other", Kind: UsageKindInstanceSeconds, SettledBefore: now})
		if admits(UsageKindInstanceSeconds, "srv-1") {
			t.Fatal("admitted on another workspace's watermark")
		}
		watermarks(UsageSettledWatermark{WorkspaceID: ws, Kind: UsageKindInstanceSeconds, SettledBefore: h.Add(time.Hour)})
		if !admits(UsageKindInstanceSeconds, "srv-1") {
			t.Fatal("held with the watermark past the row's hour")
		}
	})

	t.Run("disk and custom domains read the fleet watermark", func(t *testing.T) {
		seed(HourlyRow{ServiceID: "srv-1", Kind: UsageKindDiskGBSeconds})
		if admits(UsageKindDiskGBSeconds, "srv-1") {
			t.Fatal("disk admitted with no watermark")
		}
		watermarks(UsageSettledWatermark{WorkspaceID: FleetWatermark, Kind: UsageKindDiskGBSeconds, SettledBefore: h.Add(time.Hour)})
		if !admits(UsageKindDiskGBSeconds, "srv-1") {
			t.Fatal("disk held with the fleet watermark past its hour")
		}
	})

	t.Run("egress waits for the ceiling once a workspace has object storage, whose logs arrive late", func(t *testing.T) {
		seed(HourlyRow{ServiceID: "srv-1", Kind: UsageKindEgressBytes})
		watermarks(UsageSettledWatermark{WorkspaceID: ws, Kind: UsageKindEgressBytes, SettledBefore: now})
		if !admits(UsageKindEgressBytes, "srv-1") {
			t.Fatal("a service's egress held with the watermark past its hour")
		}
		b, err := s.EnsureSystemObjectBucket(ctx, ws, "render-oregon", "oregon")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _, _ = s.Pool.Exec(ctx, `DELETE FROM object_buckets WHERE id = $1`, b.ID) }()
		seed(HourlyRow{ServiceID: ws, ResourceKind: ResourceKindObjectStorage, Kind: UsageKindEgressBytes})
		if admits(UsageKindEgressBytes, ws) {
			t.Fatal("object storage egress admitted on the rollup's watermark")
		}
		if admits(UsageKindEgressBytes, "srv-1") {
			t.Fatal("a service's egress admitted before the downloads that spend the same allowance")
		}
	})

	t.Run("a kind with no predicate waits for the ceiling", func(t *testing.T) {
		seed(HourlyRow{ServiceID: ws, ResourceKind: ResourceKindObjectStorage, Kind: UsageKindObjectStorageGBSeconds})
		watermarks(UsageSettledWatermark{WorkspaceID: ws, Kind: UsageKindObjectStorageGBSeconds, SettledBefore: now})
		if admits(UsageKindObjectStorageGBSeconds, ws) {
			t.Fatal("object storage admitted: it has no settled predicate")
		}
	})

	t.Run("the cron minimum is always settled", func(t *testing.T) {
		seed(HourlyRow{ServiceID: "srv-cron", Kind: UsageKindCronMinimumMicroUSD, Quantity: 1000})
		if !admits(UsageKindCronMinimumMicroUSD, "srv-cron") {
			t.Fatal("cron minimum held")
		}
	})

	observe := func(phase string, at time.Time) {
		t.Helper()
		if err := s.ObserveSandboxMeter(ctx, SandboxMeterObservation{
			WorkspaceID: ws, SandboxID: "sbx-a", Phase: phase, Tier: "1c-2g", WeightMilli: 1000, MemoryMiB: 2048,
			PodName: "os-a-0", UsageBilled: true, ObservedAt: at,
		}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("sandbox compute and memory wait for a running sandbox's next sample", func(t *testing.T) {
		observe("running", h.Add(10*time.Minute))
		observe("running", h.Add(50*time.Minute))
		for _, kind := range []string{UsageKindSandboxComputeSeconds, UsageKindSandboxMemoryGBSeconds} {
			seed(HourlyRow{ServiceID: "sbx-a", ResourceKind: ResourceKindSandbox, Kind: kind, Tier: "1c-2g"})
			if admits(kind, "sbx-a") {
				t.Fatalf("%s admitted while the running sandbox was last seen inside the hour", kind)
			}
		}
		observe("running", h.Add(61*time.Minute))
		for _, kind := range []string{UsageKindSandboxComputeSeconds, UsageKindSandboxMemoryGBSeconds} {
			if !admits(kind, "sbx-a") {
				t.Fatalf("%s held after the sandbox was seen past the hour", kind)
			}
		}
	})

	t.Run("sandbox CPU waits for every interval to be read through the hour", func(t *testing.T) {
		seed(HourlyRow{ServiceID: "sbx-a", ResourceKind: ResourceKindSandbox, Kind: UsageKindSandboxCPUSeconds, Tier: "1c-2g"})
		if admits(UsageKindSandboxCPUSeconds, "sbx-a") {
			t.Fatal("CPU admitted with the interval unread")
		}
		windows, err := s.ClaimSandboxCPUWindows(ctx, now, now, 10)
		if err != nil || len(windows) != 1 || !windows[0].To.Equal(h.Add(time.Hour)) {
			t.Fatalf("windows = %+v, %v; want the hour's one", windows, err)
		}
		// A read error defers the window: the hour stays held.
		if err := s.DeferSandboxCPUWindow(ctx, windows[0], now); err != nil {
			t.Fatal(err)
		}
		if admits(UsageKindSandboxCPUSeconds, "sbx-a") {
			t.Fatal("CPU admitted with its window deferred")
		}
		if ok, err := s.AccrueSandboxCPUWindow(ctx, windows[0], 12); err != nil || !ok {
			t.Fatalf("accrue = %t, %v", ok, err)
		}
		if !admits(UsageKindSandboxCPUSeconds, "sbx-a") {
			t.Fatal("CPU held after the interval was read through the hour")
		}
	})

	t.Run("snapshot storage waits for its objects to be sized and accrued", func(t *testing.T) {
		if err := s.StartSandboxStorage(ctx, ws, "sbx-s", StorageKindRootfs, "os-s", h.Add(5*time.Minute)); err != nil {
			t.Fatal(err)
		}
		seed(HourlyRow{ServiceID: "sbx-s", ResourceKind: ResourceKindSandbox, Kind: UsageKindSandboxSnapshotGBSeconds})
		if admits(UsageKindSandboxSnapshotGBSeconds, "sbx-s") {
			t.Fatal("storage admitted with an open object unsized")
		}
		if err := s.SetSandboxStorageBytes(ctx, ws, "sbx-s", h.Add(5*time.Minute), 2_000_000_000); err != nil {
			t.Fatal(err)
		}
		if admits(UsageKindSandboxSnapshotGBSeconds, "sbx-s") {
			t.Fatal("storage admitted with the object sized but not accrued through the hour")
		}
		if _, err := s.AccrueSandboxStorage(ctx, now, 10); err != nil {
			t.Fatal(err)
		}
		if !admits(UsageKindSandboxSnapshotGBSeconds, "sbx-s") {
			t.Fatal("storage held after the object accrued past the hour")
		}
	})
}

// The shadow stamps each settled row once with its quantity then, leaves rows
// the ceiling already reached alone, and flags an allowance meter's row that
// settled after a later row of its workspace's month had: had settled export
// sent that later row, its billed quantity would have left this one out.
func TestMarkSettledUsageFlagsALateEarlierRowPG(t *testing.T) {
	s, ws := sandboxCPUTestStore(t, "settled-shadow")
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Hour).Add(10 * time.Minute)
	h := now.Truncate(time.Hour).Add(-4 * time.Hour)
	if h.Month() != h.Add(time.Hour).Month() {
		h = h.Add(-2 * time.Hour) // keep both hours in one month
	}
	ceiling := now.Add(-48 * time.Hour)
	settledBefore := now.Add(-65 * time.Minute)
	write := func(service, kind string, window time.Time, quantity int64) {
		t.Helper()
		if err := s.UpsertUsageHourly(ctx, HourlyRow{WorkspaceID: ws, ServiceID: service, Kind: kind,
			ResourceKind: ResourceKindService, WindowStart: window, Quantity: quantity}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ReplaceUsageSettledWatermarks(ctx, RollupSettledKinds, []UsageSettledWatermark{
		{WorkspaceID: ws, Kind: UsageKindEgressBytes, SettledBefore: now.Truncate(time.Hour)},
		{WorkspaceID: ws, Kind: UsageKindInstanceSeconds, SettledBefore: now.Truncate(time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	write("srv-b", UsageKindEgressBytes, h.Add(time.Hour), 10)
	write("srv-b", UsageKindInstanceSeconds, h.Add(time.Hour), 10)
	write("srv-old", UsageKindEgressBytes, ceiling.Add(-time.Hour), 10) // the ceiling's to ship
	stamps, err := s.MarkSettledUsage(ctx, ceiling, settledBefore, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(stamps) != 2 || stamps[0].LateBehind || stamps[1].LateBehind {
		t.Fatalf("first stamps = %+v, want the two in-time rows, neither late", stamps)
	}
	var settledQuantity int64
	var settledAt time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT settled_quantity, settled_at FROM usage_hourly
		WHERE workspace_id = $1 AND service_id = 'srv-b' AND kind = $2`, ws, UsageKindEgressBytes).Scan(&settledQuantity, &settledAt); err != nil {
		t.Fatal(err)
	}
	if settledQuantity != 10 || !settledAt.Equal(now) {
		t.Errorf("stamped %d at %s, want 10 at %s", settledQuantity, settledAt, now)
	}

	// Earlier rows arrive after the later ones settled.
	write("srv-a", UsageKindEgressBytes, h, 5)
	write("srv-a", UsageKindInstanceSeconds, h, 5)
	write("srv-z", UsageKindEgressBytes, h, 0) // a zero spends no allowance
	stamps, err = s.MarkSettledUsage(ctx, ceiling, settledBefore, nil, now.Add(5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	late := map[string]bool{}
	for _, st := range stamps {
		late[st.Kind] = late[st.Kind] || st.LateBehind
	}
	if len(stamps) != 3 || !late[UsageKindEgressBytes] || late[UsageKindInstanceSeconds] {
		t.Fatalf("second stamps = %+v, want three, the egress one late and the instance one not (it has no allowance)", stamps)
	}
	if again, err := s.MarkSettledUsage(ctx, ceiling, settledBefore, nil, now.Add(10*time.Minute)); err != nil || len(again) != 0 {
		t.Fatalf("a third pass stamped %+v, %v; want nothing new", again, err)
	}
}

// A replace sets the given kinds' watermarks and leaves other kinds' alone.
func TestReplaceUsageSettledWatermarksPG(t *testing.T) {
	s, ws := sandboxCPUTestStore(t, "settled-replace")
	ctx := context.Background()
	if _, err := s.Pool.Exec(ctx, `DELETE FROM usage_settled_watermarks`); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	if err := s.ReplaceUsageSettledWatermarks(ctx, SettledKinds(), []UsageSettledWatermark{
		{WorkspaceID: ws, Kind: UsageKindEgressBytes, SettledBefore: at},
		{WorkspaceID: FleetWatermark, Kind: UsageKindDiskGBSeconds, SettledBefore: at},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceUsageSettledWatermarks(ctx, RollupSettledKinds, []UsageSettledWatermark{
		{WorkspaceID: ws, Kind: UsageKindBuildSeconds, SettledBefore: at.Add(time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	marks, err := s.UsageSettledWatermarks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]time.Time{}
	for _, m := range marks {
		got[m.WorkspaceID+"/"+m.Kind] = m.SettledBefore
	}
	want := map[string]time.Time{ws + "/" + UsageKindBuildSeconds: at.Add(time.Hour), "/" + UsageKindDiskGBSeconds: at}
	if len(got) != len(want) {
		t.Fatalf("watermarks = %v, want %v", got, want)
	}
	for k, v := range want {
		if !got[k].Equal(v) {
			t.Errorf("%s = %s, want %s", k, got[k], v)
		}
	}
}

// unmeteredUsageHoles is UsageCoverageFrontiers' streams that have a hole.
func unmeteredUsageHoles(ctx context.Context, s *PGStore, now time.Time) ([]UsageHole, error) {
	frontiers, err := s.UsageCoverageFrontiers(ctx, now)
	var holes []UsageHole
	for _, f := range frontiers {
		if !f.Window.IsZero() {
			holes = append(holes, f)
		}
	}
	return holes, err
}
