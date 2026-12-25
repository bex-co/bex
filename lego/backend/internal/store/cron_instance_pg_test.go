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

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m715 t002: migration 0356 adds cron_instance_seconds and
// usage_retired_resources.service_type; its down migration removes both cleanly
// and its up migration re-applies cleanly.
func TestCronInstanceMigrationDownUpPG(t *testing.T) {
	s, ws := sandboxCPUTestStore(t, "cron-instance-migration")
	ctx := context.Background()
	window := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	row := HourlyRow{
		WorkspaceID: ws, ServiceID: "crn-1", ResourceKind: ResourceKindService,
		Kind: UsageKindCronInstanceSeconds, Tier: "starter", WindowStart: window, Quantity: 120,
		SourceHealth: []UsageSourceObservation{{Source: UsageSourceInstance, State: UsageSourceHealthy, ExpectedFrom: window}},
	}
	if err := s.UpsertUsageHourly(ctx, row); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		b, err := migrationsFS.ReadFile("migrations/0356_cron_instance_meter." + name + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, read("down")); err != nil {
		t.Fatalf("down: %v", err)
	}
	var left int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM usage_hourly WHERE kind = $1) + (SELECT count(*) FROM usage_source_streams WHERE kind = $1)`,
		UsageKindCronInstanceSeconds).Scan(&left); err != nil || left != 0 {
		t.Fatalf("after down %d cron_instance_seconds rows/streams remain (%v)", left, err)
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT refused`); err != nil {
		t.Fatal(err)
	}
	if err := upsertUsageHourly(ctx, tx, row); err == nil {
		t.Fatal("after down cron_instance_seconds was accepted")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT refused`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, read("up")); err != nil {
		t.Fatalf("re-apply up: %v", err)
	}
	if err := upsertUsageHourly(ctx, tx, row); err != nil {
		t.Fatalf("after re-apply cron_instance_seconds was refused: %v", err)
	}
}

// w4/m715 t002: a deleted cron job retains service_type = 'cron_job' in
// usage_retired_resources, its coverage transitions cleanly from
// instance_seconds to cron_instance_seconds across the cutover with no holes,
// and UsageMonthToDate + CompactUsage preserve both kinds without re-pricing.
func TestCronInstanceRetirementCoverageAndCompactionPG(t *testing.T) {
	s, ws := sandboxCPUTestStore(t, "cron-instance-lifecycle")
	ctx := context.Background()

	// Create and delete a cron job; the apps_retire_usage trigger must capture service_type.
	cronApp, err := s.CreateApp(ctx, App{
		TenantID: ws, Name: "nightly", Type: appv1alpha1.TypeCronJob,
		Image: "busybox:1", Branch: "main", Port: 3000, Replicas: 1, Tier: "standard",
	})
	if err != nil {
		t.Fatalf("CreateApp: %v", err)
	}
	if err := s.DeleteApp(ctx, cronApp.ID); err != nil {
		t.Fatalf("DeleteApp: %v", err)
	}
	retired, err := s.ListRetiredUsageResources(ctx, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("ListRetiredUsageResources: %v", err)
	}
	if len(retired) != 1 || retired[0].ResourceID != cronApp.ID || retired[0].ServiceType != appv1alpha1.TypeCronJob {
		t.Fatalf("retired = %+v, want one cron_job record for %s", retired, cronApp.ID)
	}
	debts := RetiredUsageDebtsOf(retired)
	if debts.Unfillable(ResourceKindService, cronApp.ID, UsageKindCronInstanceSeconds) {
		t.Error("a retired cron job's cron_instance_seconds must be fillable, not unfillable")
	}

	// Coverage across a mid-month cutover: pre-cutover hours on instance_seconds,
	// post-cutover hours on cron_instance_seconds. Closing the prior
	// instance_seconds stream at the cutover boundary keeps coverage Complete.
	monthStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cutover := monthStart.Add(2 * time.Hour)
	for _, h := range []time.Time{monthStart, monthStart.Add(time.Hour)} {
		if err := s.UpsertUsageHourly(ctx, HourlyRow{
			WorkspaceID: ws, ServiceID: "crn-live", ResourceKind: ResourceKindService,
			Kind: UsageKindInstanceSeconds, Tier: "standard", WindowStart: h, Quantity: 60,
			SourceHealth: []UsageSourceObservation{{Source: UsageSourceInstance, State: UsageSourceHealthy, ExpectedFrom: monthStart}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, h := range []time.Time{cutover, cutover.Add(time.Hour)} {
		if err := s.UpsertUsageHourly(ctx, HourlyRow{
			WorkspaceID: ws, ServiceID: "crn-live", ResourceKind: ResourceKindService,
			Kind: UsageKindCronInstanceSeconds, Tier: "standard", WindowStart: h, Quantity: 90,
			SourceHealth: []UsageSourceObservation{{Source: UsageSourceInstance, State: UsageSourceHealthy, ExpectedFrom: cutover}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	// A zero-run post-cutover cron job must still appear in UsageMonthToDate like instance_seconds.
	if err := s.UpsertUsageHourly(ctx, HourlyRow{
		WorkspaceID: ws, ServiceID: "crn-zero", ResourceKind: ResourceKindService,
		Kind: UsageKindCronInstanceSeconds, Tier: "starter", WindowStart: cutover, Quantity: 0,
	}); err != nil {
		t.Fatal(err)
	}

	now := cutover.Add(2 * time.Hour)
	cov, err := s.CurrentUsageCoverage(ctx, ws, now)
	if err != nil {
		t.Fatalf("CurrentUsageCoverage: %v", err)
	}
	if !cov.Known || !cov.Complete || len(cov.DegradedSources) != 0 || !cov.Through.Equal(now) {
		t.Fatalf("coverage = %+v, want Known=true Complete=true Through=%s DegradedSources=[]", cov, now)
	}
	holes, err := unmeteredUsageHoles(ctx, s, now)
	if err != nil {
		t.Fatalf("UnmeteredUsageHoles: %v", err)
	}
	for _, hole := range holes {
		if hole.ServiceID == "crn-live" {
			t.Errorf("unexpected unmetered hole across cron cutover: %+v", hole)
		}
	}

	// UsageMonthToDate before and after CompactUsage preserves both kinds identically.
	beforeCompact, err := s.UsageMonthToDate(ctx, ws, now)
	if err != nil {
		t.Fatalf("UsageMonthToDate before compact: %v", err)
	}
	wantTotals := map[string]int64{
		"crn-live/" + UsageKindInstanceSeconds:     120,
		"crn-live/" + UsageKindCronInstanceSeconds: 180,
		"crn-zero/" + UsageKindCronInstanceSeconds: 0,
	}
	checkTotals := func(label string, rows []UsageSummaryRow) {
		t.Helper()
		got := map[string]int64{}
		for _, r := range rows {
			got[r.ServiceID+"/"+r.Kind] = r.Total
		}
		if len(got) != len(wantTotals) {
			t.Fatalf("%s: got %v, want %v", label, got, wantTotals)
		}
		for k, want := range wantTotals {
			if v, ok := got[k]; !ok || v != want {
				t.Errorf("%s: %s = %d (present %v), want %d", label, k, v, ok, want)
			}
		}
	}
	checkTotals("before compact", beforeCompact)

	res, err := s.CompactUsage(ctx, now)
	if err != nil || res.HourlyRows != 5 || res.Months != 1 {
		t.Fatalf("CompactUsage = %+v, %v; want 5 hourly rows into 1 month", res, err)
	}
	afterCompact, err := s.UsageMonthToDate(ctx, ws, now)
	if err != nil {
		t.Fatalf("UsageMonthToDate after compact: %v", err)
	}
	checkTotals("after compact", afterCompact)
}
