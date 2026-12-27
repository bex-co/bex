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
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// Migration 0274 admits the object storage meters and adds gb_remainder.
func TestObjectStorageMetersMigrationAdmitsTheMeters(t *testing.T) {
	ctx := context.Background()
	pool := newReplayTestStore(t).Pool
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	hasColumn := func() bool {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'object_storage_usage' AND column_name = 'gb_remainder')`).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	// accepts reports whether usage_hourly takes a row of kind, in a savepoint
	// so a refused insert does not end the transaction.
	accepts := func(kind string) bool {
		t.Helper()
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = sp.Rollback(ctx) }()
		var ws string
		if err := sp.QueryRow(ctx, `INSERT INTO tenants (id, name, plan) VALUES ('tea-mig' || substr(md5(random()::text), 1, 8), 'mig' || md5(random()::text), 'hobby') RETURNING id`).Scan(&ws); err != nil {
			t.Fatal(err)
		}
		_, err = sp.Exec(ctx, `INSERT INTO usage_hourly (workspace_id, service_id, kind, resource_kind, window_start, quantity)
			VALUES ($1, $1, $2, 'object_storage', '2026-01-01', 1)`, ws, kind)
		return err == nil
	}
	kinds := []string{"object_storage_gb_seconds", "object_storage_ingress_bytes", "object_storage_egress_bytes"}

	for _, k := range kinds {
		if !accepts(k) {
			t.Fatalf("0274 left usage_hourly refusing %s", k)
		}
	}
	if accepts("object_storage_cost_microusd") {
		t.Fatal("usage_hourly accepts a kind no migration added")
	}
	if !hasColumn() {
		t.Fatal("0274 left object_storage_usage without gb_remainder")
	}
}

func objectUsageKindTotal(t *testing.T, s *PGStore, ws, kind string) (total int64, rows int) {
	t.Helper()
	err := s.Pool.QueryRow(context.Background(), `
		SELECT COALESCE(sum(quantity), 0)::bigint, count(*)::int FROM usage_hourly
		WHERE workspace_id = $1 AND kind = $2 AND resource_kind = 'object_storage' AND service_id = $1 AND tier = ''`,
		ws, kind).Scan(&total, &rows)
	if err != nil {
		t.Fatal(err)
	}
	return total, rows
}

func objectUsageByHour(t *testing.T, s *PGStore, ws, kind string) map[string]int64 {
	t.Helper()
	rows, err := s.Pool.Query(context.Background(),
		`SELECT window_start, quantity FROM usage_hourly WHERE workspace_id = $1 AND kind = $2 AND resource_kind = 'object_storage'`, ws, kind)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]int64{}
	for rows.Next() {
		var at time.Time
		var q int64
		if err := rows.Scan(&at, &q); err != nil {
			t.Fatal(err)
		}
		got[at.UTC().Format("15:04")] = q
	}
	return got
}

func TestObjectStorageObservationAccruesGBSecondsAcrossHours(t *testing.T) {
	s, ws := objectBucketStore(t, "objmeter-accrue")
	ctx := context.Background()
	a, b := newObjectBucket(t, s, ws, "bucket-a", 10), newObjectBucket(t, s, ws, "bucket-b", 10)
	const gb = int64(1_000_000_000)
	t0 := time.Date(2026, 11, 10, 10, 30, 0, 0, time.UTC)
	observe := func(at time.Time, rows ...ObjectStorageUsage) {
		t.Helper()
		for i := range rows {
			rows[i].WorkspaceID, rows[i].Region = ws, "oregon"
		}
		if err := s.RecordObjectStorageObservation(ctx, ws, "oregon", rows, 0, 0, at); err != nil {
			t.Fatal(err)
		}
	}

	// The first observation of a bucket accrues nothing: no time is invented
	// before it.
	observe(t0, ObjectStorageUsage{BucketID: a.ID, Bytes: 10 * gb, Objects: 1}, ObjectStorageUsage{BucketID: b.ID})
	if total, rows := objectUsageKindTotal(t, s, ws, UsageKindObjectStorageGBSeconds); total != 0 || rows != 0 {
		t.Fatalf("the first observation accrued %d GB-seconds in %d rows, want none", total, rows)
	}

	// Two hours at 10 GB, split at the UTC hour boundaries: 30 min, 1 h, 30 min.
	observe(t0.Add(2*time.Hour), ObjectStorageUsage{BucketID: a.ID, Bytes: 10 * gb, Objects: 1}, ObjectStorageUsage{BucketID: b.ID})
	want := map[string]int64{"10:00": 10 * 1800, "11:00": 10 * 3600, "12:00": 10 * 1800}
	if got := objectUsageByHour(t, s, ws, UsageKindObjectStorageGBSeconds); !equalHours(got, want) {
		t.Fatalf("after two hours at 10 GB: %v, want %v", got, want)
	}

	// The bucket grows to 20 GB over the next hour: the interval accrues at the
	// mean of the two observations, 15 GB, half of it in each hour it crosses.
	observe(t0.Add(3*time.Hour), ObjectStorageUsage{BucketID: a.ID, Bytes: 20 * gb, Objects: 2}, ObjectStorageUsage{BucketID: b.ID})
	want = map[string]int64{"10:00": 10 * 1800, "11:00": 10 * 3600, "12:00": 10*1800 + 15*1800, "13:00": 15 * 1800}
	if got := objectUsageByHour(t, s, ws, UsageKindObjectStorageGBSeconds); !equalHours(got, want) {
		t.Fatalf("after growing to 20 GB: %v, want %v", got, want)
	}

	// The row the sweep reads is the latest observation.
	if rows, err := s.ListObjectStorageUsage(ctx, ws); err != nil || len(rows) != 2 {
		t.Fatalf("usage rows = %+v, %v; want one per bucket", rows, err)
	}
	if bytes, objects, _ := s.ObjectStorageUsageTotals(ctx, ws, "oregon"); bytes != 20*gb || objects != 2 {
		t.Fatalf("totals = %d bytes, %d objects, want 20 GB, 2", bytes, objects)
	}
}

func equalHours(got, want map[string]int64) bool {
	if len(got) != len(want) {
		return false
	}
	for k, v := range want {
		if got[k] != v {
			return false
		}
	}
	return true
}

// The sub-unit byte-seconds of one sweep carry into the next, so an hourly
// cadence cannot round a small workspace's storage down to nothing.
func TestObjectStorageObservationCarriesTheRemainderBetweenSweeps(t *testing.T) {
	s, ws := objectBucketStore(t, "objmeter-remainder")
	ctx := context.Background()
	bucket := newObjectBucket(t, s, ws, "bucket-a", 10)
	t0 := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	// 1.5 GB for one second is 1.5 GB-seconds; observed twice, one second apart,
	// the right total is 3, where rounding each sweep down on its own gives 2.
	for i := range 3 {
		err := s.RecordObjectStorageObservation(ctx, ws, "oregon",
			[]ObjectStorageUsage{{BucketID: bucket.ID, Bytes: 1_500_000_000, Objects: 1}}, 0, 0, t0.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
	}
	if total, _ := objectUsageKindTotal(t, s, ws, UsageKindObjectStorageGBSeconds); total != 3 {
		t.Fatalf("1.5 GB for 2 seconds = %d GB-seconds, want 3", total)
	}
}

func TestObjectStorageObservationDropsWhatItNoLongerSeesAndAccruesItsLastInterval(t *testing.T) {
	s, ws := objectBucketStore(t, "objmeter-vanish")
	ctx := context.Background()
	bucket := newObjectBucket(t, s, ws, "bucket-a", 10)
	orphan := "orphan:" + ws + ":oregon"
	const gb = int64(1_000_000_000)
	t0 := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	observe := func(at time.Time, rows ...ObjectStorageUsage) {
		t.Helper()
		for i := range rows {
			rows[i].WorkspaceID, rows[i].Region = ws, "oregon"
		}
		if err := s.RecordObjectStorageObservation(ctx, ws, "oregon", rows, 0, 0, at); err != nil {
			t.Fatal(err)
		}
	}
	observe(t0, ObjectStorageUsage{BucketID: bucket.ID}, ObjectStorageUsage{BucketID: orphan, Bytes: 4 * gb, Objects: 1})
	// The orphan is gone an hour later: it was there for half of the hour on
	// average (4 GB, then 0), and its row goes.
	observe(t0.Add(time.Hour), ObjectStorageUsage{BucketID: bucket.ID})
	if got := objectUsageByHour(t, s, ws, UsageKindObjectStorageGBSeconds); !equalHours(got, map[string]int64{"10:00": 2 * 3600}) {
		t.Fatalf("the vanished row accrued %v, want 2 GB x 3600 s in the 10:00 hour", got)
	}
	rows, _ := s.ListObjectStorageUsage(ctx, ws)
	if len(rows) != 1 || rows[0].BucketID != bucket.ID {
		t.Fatalf("rows after the orphan vanished = %+v, want only the bucket", rows)
	}
	if bytes, _, _ := s.ObjectStorageUsageTotals(ctx, ws, "oregon"); bytes != 0 {
		t.Fatalf("a vanished row still counts towards the quota: %d bytes", bytes)
	}
}

func TestObjectStorageObservationNeverAccruesBackwards(t *testing.T) {
	s, ws := objectBucketStore(t, "objmeter-clock")
	ctx := context.Background()
	bucket := newObjectBucket(t, s, ws, "bucket-a", 10)
	t0 := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	observe := func(at time.Time) {
		t.Helper()
		err := s.RecordObjectStorageObservation(ctx, ws, "oregon",
			[]ObjectStorageUsage{{BucketID: bucket.ID, WorkspaceID: ws, Region: "oregon", Bytes: 5_000_000_000, Objects: 1}}, 0, 0, at)
		if err != nil {
			t.Fatal(err)
		}
	}
	observe(t0)
	observe(t0.Add(time.Hour))
	before, _ := objectUsageKindTotal(t, s, ws, UsageKindObjectStorageGBSeconds)
	observe(t0) // a replica whose clock is an hour behind
	observe(t0.Add(time.Hour))
	after, _ := objectUsageKindTotal(t, s, ws, UsageKindObjectStorageGBSeconds)
	if before != 5*3600 || after != before {
		t.Fatalf("GB-seconds %d then %d after a stale observation, want %d both times", before, after, 5*3600)
	}
}

func TestObjectStorageObservationOfAGoneWorkspaceRecordsUsageRowsButNoMeter(t *testing.T) {
	s, _ := objectBucketStore(t, "objmeter-gone")
	ctx := context.Background()
	ghost := "tea-ghost" + uniqueMachineRun()
	t.Cleanup(func() { _, _ = s.Pool.Exec(ctx, `DELETE FROM object_storage_usage WHERE workspace_id=$1`, ghost) })
	t0 := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{t0, t0.Add(time.Hour)} {
		err := s.RecordObjectStorageObservation(ctx, ghost, "oregon",
			[]ObjectStorageUsage{{BucketID: "obk-ghostbucket" + ghost, WorkspaceID: ghost, Region: "oregon", Bytes: 9_000_000_000, Objects: 1}}, 0, 0, at)
		if err != nil {
			t.Fatalf("an observation of a deleted workspace failed on the usage_hourly foreign key: %v", err)
		}
	}
	if total, rows := objectUsageKindTotal(t, s, ghost, UsageKindObjectStorageGBSeconds); total != 0 || rows != 0 {
		t.Fatalf("a workspace with no tenant row accrued %d in %d rows", total, rows)
	}
}

// An observation takes over what was counted when its listing started and leaves
// the rest, whatever either clock says.
func TestObjectStorageObservationLeavesWhatWasCountedSinceItsListingStarted(t *testing.T) {
	s, ws := objectBucketStore(t, "objmeter-counter")
	ctx := context.Background()
	bucket := newObjectBucket(t, s, ws, "bucket-a", 10)
	counted := func() [2]int64 {
		t.Helper()
		bytes, objects, err := s.ObjectStorageWriteTotals(ctx, ws, "oregon")
		if err != nil {
			t.Fatal(err)
		}
		return [2]int64{bytes, objects}
	}
	for _, at := range []time.Time{time.Now().Add(-time.Hour), time.Now().Add(time.Hour)} {
		if err := s.AddObjectStorageWrite(ctx, ws, "oregon", 500, 2); err != nil {
			t.Fatal(err)
		}
		if err := s.AddObjectStorageWrite(ctx, ws, "frankfurt", 9, 1); err != nil {
			t.Fatal(err)
		}
		start := counted()
		if err := s.AddObjectStorageWrite(ctx, ws, "oregon", 70, 1); err != nil {
			t.Fatal(err)
		}
		if err := s.RecordObjectStorageObservation(ctx, ws, "oregon", []ObjectStorageUsage{{BucketID: bucket.ID}}, start[0], start[1], at); err != nil {
			t.Fatal(err)
		}
		if got, want := counted(), [2]int64{70, 1}; got != want {
			t.Fatalf("after an observation stamped %s the counter holds %v, want %v", at, got, want)
		}
	}
	if bytes, objects, err := s.ObjectStorageWriteTotals(ctx, ws, "frankfurt"); err != nil || bytes != 18 || objects != 2 {
		t.Errorf("the other region's counter = %d bytes in %d objects, %v; want it untouched", bytes, objects, err)
	}
	// Taking the same amount over twice does not go below nothing.
	for range 2 {
		if err := s.RecordObjectStorageObservation(ctx, ws, "oregon", nil, 70, 1, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if got := counted(); got != [2]int64{} {
		t.Errorf("the counter holds %v, want nothing", got)
	}
}

func TestTheLargestRegionSumsAWorkspacesBucketsInOneRegion(t *testing.T) {
	s, ws := objectBucketStore(t, "objmeter-largest")
	ctx := context.Background()
	a, b := newObjectBucket(t, s, ws, "bucket-a", 10), newObjectBucket(t, s, ws, "bucket-b", 10)
	const huge = int64(1) << 60 // more than any other test's workspace stores
	for _, u := range []ObjectStorageUsage{
		{BucketID: a.ID, Region: "oregon", Bytes: huge},
		{BucketID: b.ID, Region: "oregon", Bytes: 5},
		{BucketID: "orphan:" + ws + ":frankfurt", Region: "frankfurt", Bytes: huge + 1},
	} {
		u.WorkspaceID, u.ObservedAt = ws, time.Now()
		if err := s.UpsertObjectStorageUsage(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.ObjectStorageLargestRegionBytes(ctx); err != nil || got != huge+5 {
		t.Fatalf("the largest region = %d, %v; want %d", got, err, huge+5)
	}
}

func TestAddObjectStorageUsageSumsPerHourAndSkipsGoneWorkspaces(t *testing.T) {
	s, ws := objectBucketStore(t, "objmeter-add")
	ctx := context.Background()
	hour := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	ghost := "tea-ghost" + uniqueMachineRun()
	err := s.AddObjectStorageUsage(ctx, rand.Text(), []ObjectStorageUsageDelta{
		{WorkspaceID: ws, Kind: UsageKindObjectStorageIngressBytes, Window: hour.Add(17 * time.Minute), Quantity: 100},
		{WorkspaceID: ws, Kind: UsageKindObjectStorageIngressBytes, Window: hour, Quantity: 23},
		{WorkspaceID: ws, Kind: UsageKindObjectStorageEgressBytes, Window: hour, Quantity: 7},
		{WorkspaceID: ws, Kind: UsageKindObjectStorageEgressBytes, Window: hour.Add(time.Hour), Quantity: 0},
		{WorkspaceID: ghost, Kind: UsageKindObjectStorageEgressBytes, Window: hour, Quantity: 5},
	})
	if err != nil {
		t.Fatalf("a delta for a deleted workspace failed the batch: %v", err)
	}
	if total, rows := objectUsageKindTotal(t, s, ws, UsageKindObjectStorageIngressBytes); total != 123 || rows != 1 {
		t.Fatalf("ingress = %d in %d rows, want 123 in one hour row", total, rows)
	}
	if total, rows := objectUsageKindTotal(t, s, ws, UsageKindObjectStorageEgressBytes); total != 7 || rows != 1 {
		t.Fatalf("egress = %d in %d rows, want 7 in one row (a zero delta writes none)", total, rows)
	}
	if total, _ := objectUsageKindTotal(t, s, ghost, UsageKindObjectStorageEgressBytes); total != 0 {
		t.Fatalf("a deleted workspace received %d bytes of usage", total)
	}
	// Adding again adds.
	if err := s.AddObjectStorageUsage(ctx, rand.Text(), []ObjectStorageUsageDelta{{WorkspaceID: ws, Kind: UsageKindObjectStorageEgressBytes, Window: hour, Quantity: 3}}); err != nil {
		t.Fatal(err)
	}
	if total, _ := objectUsageKindTotal(t, s, ws, UsageKindObjectStorageEgressBytes); total != 10 {
		t.Fatalf("egress after a second add = %d, want 10", total)
	}
	if err := s.AddObjectStorageUsage(ctx, rand.Text(), []ObjectStorageUsageDelta{{WorkspaceID: ws, Kind: UsageKindBuildSeconds, Window: hour, Quantity: 1}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a kind that is not an object storage meter = %v, want ErrInvalid (it would be billed as another meter)", err)
	}
}

func TestDeleteTenantRetiresObjectBucketsAndFinishPurgeDropsThem(t *testing.T) {
	s, ws := objectBucketStore(t, "objpurge-retire")
	_, other := objectBucketStore(t, "objpurge-other")
	ctx := context.Background()
	b := newObjectBucket(t, s, ws, "photos", 10)
	sys, err := s.EnsureSystemObjectBucket(ctx, ws, "render-oregon", "oregon")
	if err != nil {
		t.Fatal(err)
	}
	keep := newObjectBucket(t, s, other, "photos", 10)
	at := time.Now().UTC()
	for _, u := range []ObjectStorageUsage{
		{BucketID: b.ID, WorkspaceID: ws, Region: "oregon", Bytes: 5, Objects: 1, ObservedAt: at},
		{BucketID: "orphan:" + ws + ":oregon", WorkspaceID: ws, Region: "oregon", Bytes: 6, Objects: 1, ObservedAt: at},
		{BucketID: keep.ID, WorkspaceID: other, Region: "oregon", Bytes: 7, Objects: 1, ObservedAt: at},
	} {
		if err := s.UpsertObjectStorageUsage(ctx, u); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.DeleteTenant(ctx, ws); err != nil {
		t.Fatal(err)
	}
	// The rows survive, retired: no pub- host can resolve them, the names are
	// free, and the purge still has its record of what is owed.
	for _, id := range []string{b.ID, sys.ID} {
		if _, err := s.GetObjectBucketByID(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("retired bucket %s still resolves: %v", id, err)
		}
	}
	var retired, live int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE deleted_at IS NOT NULL), count(*) FILTER (WHERE deleted_at IS NULL)
		FROM object_buckets WHERE workspace_id = $1`, ws).Scan(&retired, &live); err != nil {
		t.Fatal(err)
	}
	if retired != 2 || live != 0 {
		t.Fatalf("after DeleteTenant: %d retired and %d live rows, want 2 and 0", retired, live)
	}
	if _, err := s.GetObjectBucketByID(ctx, keep.ID); err != nil {
		t.Fatalf("another workspace's bucket was retired: %v", err)
	}

	counts := func() (buckets, usage int) {
		t.Helper()
		if err := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM object_buckets WHERE workspace_id = $1),
			(SELECT count(*) FROM object_storage_usage WHERE workspace_id = $1)`, ws).Scan(&buckets, &usage); err != nil {
			t.Fatal(err)
		}
		return buckets, usage
	}
	// A finish whose cutoff is before the retirement keeps every row: the rows
	// are how the sweep finds the prefix to purge again.
	if err := s.FinishObjectStoragePurge(ctx, ws, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if buckets, usage := counts(); buckets != 2 || usage != 2 {
		t.Fatalf("a finish with the rows retired after its cutoff left %d bucket rows and %d usage rows, want 2 and 2", buckets, usage)
	}

	if err := s.FinishObjectStoragePurge(ctx, ws, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if buckets, usage := counts(); buckets != 0 || usage != 0 {
		t.Fatalf("after the purge finished: %d bucket rows and %d usage rows remain", buckets, usage)
	}
	if bytes, _, _ := s.ObjectStorageUsageTotals(ctx, other, "oregon"); bytes != 7 {
		t.Fatalf("finishing one workspace's purge touched another's usage: %d bytes, want 7", bytes)
	}
}

func TestDeleteTenantOfAMissingWorkspaceRetiresNothing(t *testing.T) {
	s, ws := objectBucketStore(t, "objpurge-missing")
	ctx := context.Background()
	b := newObjectBucket(t, s, ws, "photos", 10)
	ghost := "tea-ghost" + uniqueMachineRun()
	if err := s.DeleteTenant(ctx, ghost); !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeleteTenant of a missing workspace = %v, want ErrNotFound", err)
	}
	if _, err := s.GetObjectBucketByID(ctx, b.ID); err != nil {
		t.Fatalf("a failed delete retired a live workspace's bucket: %v", err)
	}
}

func TestFinishObjectStoragePurgeKeepsALiveRowAndItsUsage(t *testing.T) {
	s, ws := objectBucketStore(t, "objpurge-race")
	ctx := context.Background()
	old := newObjectBucket(t, s, ws, "old", 10)
	if _, err := s.RetireObjectBuckets(ctx, ws); err != nil {
		t.Fatal(err)
	}
	// A bucket created in the race with the delete.
	racer := newObjectBucket(t, s, ws, "racer", 10)
	at := time.Now().UTC()
	for _, id := range []string{old.ID, racer.ID} {
		if err := s.UpsertObjectStorageUsage(ctx, ObjectStorageUsage{BucketID: id, WorkspaceID: ws, Region: "oregon", Bytes: 1, Objects: 1, ObservedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.FinishObjectStoragePurge(ctx, ws, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetObjectBucketByID(ctx, racer.ID); err != nil {
		t.Fatalf("a purge dropped a live bucket row: %v", err)
	}
	rows, _ := s.ListObjectStorageUsage(ctx, ws)
	if len(rows) != 2 {
		t.Fatalf("usage rows beside a live bucket = %d, want both kept until it is retired and purged", len(rows))
	}
}

// The record of a finished purge is what lets the sweep look under a prefix no
// other row names any more, so it is written only once the tenant row and every
// bucket row are gone, and listed only while that is still true.
func TestFinishedObjectStoragePurgeIsRecordedAndListedForALaterLook(t *testing.T) {
	s, ws := objectBucketStore(t, "objpurged-record")
	_, live := objectBucketStore(t, "objpurged-live")
	ctx := context.Background()
	usageBack, bucketBack := ids.New(ids.Workspace), ids.New(ids.Workspace)
	t.Cleanup(func() {
		bg := context.Background()
		for _, id := range []string{ws, live, usageBack, bucketBack} {
			_, _ = s.Pool.Exec(bg, `DELETE FROM object_storage_purged_workspaces WHERE workspace_id = $1`, id)
			_, _ = s.Pool.Exec(bg, `DELETE FROM object_storage_usage WHERE workspace_id = $1`, id)
			_, _ = s.Pool.Exec(bg, `DELETE FROM object_buckets WHERE workspace_id = $1`, id)
		}
	})
	recorded := func(id string) bool {
		t.Helper()
		var ok bool
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM object_storage_purged_workspaces WHERE workspace_id = $1)`, id).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	// listed is the store's order over this test's workspaces only: other tests
	// share the table.
	listed := func() []string {
		t.Helper()
		all, err := s.ListPurgedObjectStorageWorkspaces(ctx, 1_000_000)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, id := range all {
			if slices.Contains([]string{ws, live, usageBack, bucketBack}, id) {
				out = append(out, id)
			}
		}
		return out
	}

	// A finish while the tenant row stands records nothing, even with every
	// bucket row dropped.
	newObjectBucket(t, s, live, "photos", 10)
	if _, err := s.RetireObjectBuckets(ctx, live); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishObjectStoragePurge(ctx, live, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if recorded(live) {
		t.Fatal("a finished purge of a workspace whose tenant row stands was recorded as purged")
	}

	// A finish inside the hold keeps the rows and records nothing yet.
	newObjectBucket(t, s, ws, "photos", 10)
	if err := s.DeleteTenant(ctx, ws); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishObjectStoragePurge(ctx, ws, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if recorded(ws) {
		t.Fatal("a finish that kept the retired rows recorded the workspace as purged")
	}
	if err := s.FinishObjectStoragePurge(ctx, ws, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := listed(); !slices.Equal(got, []string{ws}) {
		t.Fatalf("after the purge dropped the rows the store lists %v, want [%s]", got, ws)
	}

	// Never checked comes before checked, and a check sends a workspace back.
	for _, id := range []string{usageBack, bucketBack} {
		if _, err := s.Pool.Exec(ctx, `INSERT INTO object_storage_purged_workspaces (workspace_id, purged_at) VALUES ($1, now())`, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.MarkPurgedObjectStorageWorkspaceChecked(ctx, ws, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := listed(); len(got) != 3 || got[2] != ws {
		t.Fatalf("the store lists %v, want the two never checked before %s, which was", got, ws)
	}
	if err := s.MarkPurgedObjectStorageWorkspaceChecked(ctx, usageBack, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := listed(); !slices.Equal(got, []string{bucketBack, ws, usageBack}) {
		t.Fatalf("the store lists %v, want the least recently checked first: [%s %s %s]", got, bucketBack, ws, usageBack)
	}

	// A workspace that has a row again belongs to the purge of retired
	// workspaces, not to a look under its prefix.
	if err := s.UpsertObjectStorageUsage(ctx, ObjectStorageUsage{BucketID: "orphan:" + usageBack + ":oregon", WorkspaceID: usageBack, Region: "oregon", Bytes: 1, Objects: 1, ObservedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateObjectBucket(ctx, ObjectBucket{WorkspaceID: bucketBack, Name: "photos", Region: "oregon"}, 10); err != nil {
		t.Fatal(err)
	}
	if got := listed(); !slices.Equal(got, []string{ws}) {
		t.Fatalf("with a usage row and a bucket row back the store lists %v, want only [%s]", got, ws)
	}
	if got, err := s.ListPurgedObjectStorageWorkspaces(ctx, 1); err != nil || len(got) != 1 {
		t.Fatalf("a limit of 1 listed %v, %v; want one workspace", got, err)
	}
}

func TestListObjectStorageWorkspacesFindsLiveRetiredAndGoneWorkspaces(t *testing.T) {
	s, live := objectBucketStore(t, "objlist-live")
	_, usageOnly := objectBucketStore(t, "objlist-usage")
	_, deleted := objectBucketStore(t, "objlist-deleted")
	_, never := objectBucketStore(t, "objlist-never")
	ctx := context.Background()
	gone := "tea-gone" + uniqueMachineRun()
	t.Cleanup(func() {
		_, _ = s.Pool.Exec(ctx, `DELETE FROM object_buckets WHERE workspace_id=$1`, gone)
	})

	newObjectBucket(t, s, live, "photos", 10)
	at := time.Now().UTC()
	if err := s.UpsertObjectStorageUsage(ctx, ObjectStorageUsage{BucketID: "orphan:" + usageOnly + ":oregon", WorkspaceID: usageOnly, Region: "oregon", Bytes: 1, Objects: 1, ObservedAt: at}); err != nil {
		t.Fatal(err)
	}
	// A second region observed two hours earlier: the workspace is as stale as
	// its stalest region, which is what the sweep orders by.
	older := at.Add(-2 * time.Hour)
	if err := s.UpsertObjectStorageUsage(ctx, ObjectStorageUsage{BucketID: "orphan:" + usageOnly + ":frankfurt", WorkspaceID: usageOnly, Region: "frankfurt", Bytes: 1, Objects: 1, ObservedAt: older}); err != nil {
		t.Fatal(err)
	}
	newObjectBucket(t, s, deleted, "photos", 10)
	if err := s.DeleteTenant(ctx, deleted); err != nil {
		t.Fatal(err)
	}
	// Rows whose tenant is gone and were never retired.
	if _, err := s.CreateObjectBucket(ctx, ObjectBucket{WorkspaceID: gone, Name: "photos", Region: "oregon"}, 10); err != nil {
		t.Fatal(err)
	}

	got, err := s.ListObjectStorageWorkspaces(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]ObjectStorageWorkspace{}
	order := map[string]int{}
	for i, w := range got {
		byID[w.ID] = w
		order[w.ID] = i
	}
	for id, retired := range map[string]bool{live: false, usageOnly: false, deleted: true, gone: true} {
		w, ok := byID[id]
		if !ok || w.Retired != retired {
			t.Errorf("workspace %s = %+v (listed %v), want retired=%v", id, w, ok, retired)
		}
	}
	if _, ok := byID[never]; ok {
		t.Errorf("a workspace with no object storage row is listed: the sweep would list Wasabi for nothing")
	}
	if got := byID[usageOnly].LastObserved; got.Sub(older).Abs() > time.Millisecond {
		t.Errorf("LastObserved of a workspace observed at %s and %s = %s, want the older", at, older, got)
	}
	if got := byID[live].LastObserved; !got.IsZero() {
		t.Errorf("LastObserved of a workspace the sweep never recorded = %s, want zero", got)
	}
	// Retired workspaces lead, the one never attempted before the one attempted.
	if order[deleted] > order[live] || order[gone] > order[usageOnly] {
		t.Errorf("a live workspace is listed before a retired one: %v", order)
	}
	if err := s.MarkObjectStoragePurgeAttempt(ctx, deleted, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, _ = s.ListObjectStorageWorkspaces(ctx)
	order = map[string]int{}
	for i, w := range got {
		order[w.ID] = i
	}
	if order[deleted] < order[gone] {
		t.Errorf("a purge just attempted (%d) leads one never attempted (%d): a failing purge would starve the rest", order[deleted], order[gone])
	}
}

// TestObjectStorageEgressSinceSumsEveryWorkspaceFromTheGivenHour is the number the
// month-to-date egress alert reads (ADR112 D4): all workspaces together, the
// egress kind only, nothing before the start. Other tests share the database, so
// the window is a year no other test writes to.
func TestObjectStorageEgressSinceSumsEveryWorkspaceFromTheGivenHour(t *testing.T) {
	s, ws := objectBucketStore(t, "objegress-a")
	_, other := objectBucketStore(t, "objegress-b")
	ctx := context.Background()
	monthStart := time.Date(2037, 3, 1, 0, 0, 0, 0, time.UTC)
	before, err := s.ObjectStorageEgressSince(ctx, monthStart)
	if err != nil {
		t.Fatal(err)
	}
	if before != 0 {
		t.Fatalf("the test year is not empty: %d", before)
	}
	err = s.AddObjectStorageUsage(ctx, rand.Text(), []ObjectStorageUsageDelta{
		{WorkspaceID: ws, Kind: UsageKindObjectStorageEgressBytes, Window: monthStart.Add(-time.Hour), Quantity: 1000}, // last month
		{WorkspaceID: ws, Kind: UsageKindObjectStorageEgressBytes, Window: monthStart, Quantity: 10},                   // the first hour counts
		{WorkspaceID: ws, Kind: UsageKindObjectStorageEgressBytes, Window: monthStart.Add(30 * 24 * time.Hour), Quantity: 20},
		{WorkspaceID: other, Kind: UsageKindObjectStorageEgressBytes, Window: monthStart.Add(5 * time.Hour), Quantity: 300},
		{WorkspaceID: ws, Kind: UsageKindObjectStorageIngressBytes, Window: monthStart.Add(time.Hour), Quantity: 5000}, // not egress
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ObjectStorageEgressSince(ctx, monthStart)
	if err != nil || got != 330 {
		t.Fatalf("egress since the month's start = %d, %v; want 330 (10 + 20 + 300: both workspaces, not last month, not ingress)", got, err)
	}
	if got, _ := s.ObjectStorageEgressSince(ctx, monthStart.Add(time.Hour)); got != 320 {
		t.Errorf("one hour later = %d, want 320", got)
	}
	// A time inside an hour starts at the hour: the hour's row is not split.
	if got, _ := s.ObjectStorageEgressSince(ctx, monthStart.Add(30*time.Minute)); got != 330 {
		t.Errorf("half past the first hour = %d, want 330", got)
	}
}

// TestEgressSumHasAnIndex: the month-to-date egress gauge reads one kind
// across workspaces by window every minute on every replica, and no other
// usage_hourly index serves that (0465). The index is partial, so it holds only
// the egress rows, and the sum can be answered from it.
func TestEgressSumHasAnIndex(t *testing.T) {
	ctx := context.Background()
	pool := newReplayTestStore(t).Pool
	const name = "usage_hourly_object_storage_egress_idx"
	var def string
	if err := pool.QueryRow(ctx, `SELECT indexdef FROM pg_indexes WHERE tablename = 'usage_hourly' AND indexname = $1`, name).Scan(&def); errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("0465 left no index for the egress sum")
	} else if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"window_start", "INCLUDE (workspace_id, quantity)", "object_storage_egress_bytes", "object_storage"} {
		if !strings.Contains(def, want) {
			t.Errorf("the index is %q, want it to name %q", def, want)
		}
	}
}

// TestAMetersBatchIsAddedOncePerReceipt: a batch sent again after its answer was
// lost adds nothing, whichever replica takes it.
func TestAMetersBatchIsAddedOncePerReceipt(t *testing.T) {
	s, ws := objectBucketStore(t, "objmeter-receipt")
	ctx := context.Background()
	hour := time.Now().UTC().Truncate(time.Hour)
	batch := []ObjectStorageUsageDelta{{WorkspaceID: ws, Kind: UsageKindEgressBytes, Window: hour, Quantity: 100}}
	receipt := rand.Text()
	var sent sync.WaitGroup
	for range 4 {
		sent.Go(func() {
			if err := s.AddObjectStorageUsage(ctx, receipt, batch); err != nil {
				t.Error(err)
			}
		})
	}
	sent.Wait()
	if total, rows := objectUsageKindTotal(t, s, ws, UsageKindEgressBytes); total != 100 || rows != 1 {
		t.Errorf("one batch sent four times added %d in %d rows, want 100 in one", total, rows)
	}
	if err := s.AddObjectStorageUsage(ctx, "", batch); !errors.Is(err, ErrInvalid) {
		t.Errorf("a batch with no receipt = %v, want ErrInvalid", err)
	}
	// A receipt is forgotten by age alone.
	if err := s.PruneObjectStorageReceipts(ctx, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.AddObjectStorageUsage(ctx, receipt, batch); err != nil {
		t.Fatal(err)
	}
	if total, _ := objectUsageKindTotal(t, s, ws, UsageKindEgressBytes); total != 100 {
		t.Errorf("a prune of older receipts forgot a fresh one: %d", total)
	}
}

// TestALateDownloadCountsInTheMonthItWasMade: an access log arrives hours after
// the download. It counts in the download's own hour while that hour is not
// exported, in the open hour after that, and nowhere once its month has closed.
func TestALateDownloadCountsInTheMonthItWasMade(t *testing.T) {
	utc := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2027, month, day, hour, minute, 0, 0, time.UTC)
	}
	for name, c := range map[string]struct {
		at, now, want time.Time
		dropped       bool
	}{
		"an hour late":                       {at: utc(1, 20, 9, 30), now: utc(1, 20, 11, 5), want: utc(1, 20, 9, 0)},
		"inside the export ceiling":          {at: utc(1, 18, 10, 30), now: utc(1, 20, 11, 5), want: utc(1, 18, 10, 0)},
		"past the export ceiling":            {at: utc(1, 18, 9, 30), now: utc(1, 20, 11, 5), want: utc(1, 20, 11, 0)},
		"across the month's end":             {at: utc(1, 31, 23, 59), now: utc(2, 1, 4, 0), want: utc(1, 31, 23, 0)},
		"past the ceiling, its month closed": {at: utc(1, 31, 9, 0), now: utc(2, 3, 4, 0), dropped: true},
		"a clock that runs ahead":            {at: utc(1, 20, 12, 1), now: utc(1, 20, 11, 59), want: utc(1, 20, 11, 0)},
	} {
		got, ok := downloadWindow(c.at, c.now)
		if ok == c.dropped || (ok && !got.Equal(c.want)) {
			t.Errorf("%s: counts at %s (%t), want %s", name, got, ok, c.want)
		}
	}
}

// TestAMetersBatchFromBeforeDownloadsBilledIsNotBilled: a server that waited for
// the migration, or for the database, hands in hours that are not billable: ones
// before downloads began to bill, and ones whose month has closed. The reading
// takes them all.
func TestAMetersBatchFromBeforeDownloadsBilledIsNotBilled(t *testing.T) {
	s, ws := objectBucketStore(t, "objmeter-early")
	ctx := context.Background()
	began, err := func() (at time.Time, err error) {
		return at, s.Pool.QueryRow(ctx, `SELECT started_at FROM object_storage_download_meter`).Scan(&at)
	}()
	if err != nil {
		t.Fatal(err)
	}
	early, closed := began.Add(-time.Hour), time.Now().AddDate(0, -2, 0)
	var batch []ObjectStorageUsageDelta
	for _, at := range []time.Time{early, closed, time.Now()} {
		for _, kind := range []string{UsageKindEgressBytes, UsageKindObjectStorageEgressBytes} {
			batch = append(batch, ObjectStorageUsageDelta{WorkspaceID: ws, Kind: kind, Window: at.UTC().Truncate(time.Hour), Quantity: 10})
		}
	}
	if err := s.AddObjectStorageUsage(ctx, rand.Text(), batch); err != nil {
		t.Fatal(err)
	}
	if billed, _ := objectUsageKindTotal(t, s, ws, UsageKindEgressBytes); billed != 10 {
		t.Errorf("billed %d bytes, want 10: this hour's alone", billed)
	}
	if read, _ := objectUsageKindTotal(t, s, ws, UsageKindObjectStorageEgressBytes); read != 30 {
		t.Errorf("the reading took %d bytes, want 30", read)
	}
}

// TestDownloadsShowOnceAsBandwidth: from the hour downloads bill, the usage read
// shows them as egress_bytes alone; before it, as the reading they were.
func TestDownloadsShowOnceAsBandwidth(t *testing.T) {
	s, ws := objectBucketStore(t, "objshow")
	ctx := context.Background()
	var began time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT started_at FROM object_storage_download_meter`).Scan(&began); err != nil {
		t.Fatal(err)
	}
	add := func(kind string, at time.Time, n int64) {
		t.Helper()
		if err := s.UpsertUsageHourly(ctx, HourlyRow{WorkspaceID: ws, ServiceID: ws, ResourceKind: ResourceKindObjectStorage, Kind: kind, WindowStart: at, Quantity: n}); err != nil {
			t.Fatal(err)
		}
	}
	shown := func(now time.Time) map[string]int64 {
		t.Helper()
		rows, err := s.UsageMonthToDate(ctx, ws, now)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int64{}
		for _, r := range rows {
			got[r.Kind] += r.Total
		}
		return got
	}
	nextMonth := MonthStartUTC(began).AddDate(0, 1, 0)
	add(UsageKindObjectStorageEgressBytes, nextMonth, 900)
	add(UsageKindEgressBytes, nextMonth, 700)
	if got := shown(nextMonth.Add(2 * time.Hour)); len(got) != 1 || got[UsageKindEgressBytes] != 700 {
		t.Errorf("a month downloads bill in shows %v, want egress_bytes 700 alone", got)
	}
	lastMonth := MonthStartUTC(began).AddDate(0, -1, 0)
	add(UsageKindObjectStorageEgressBytes, lastMonth, 300)
	if got := shown(lastMonth.Add(2 * time.Hour)); len(got) != 1 || got[UsageKindObjectStorageEgressBytes] != 300 {
		t.Errorf("a month before downloads billed shows %v, want its reading of 300", got)
	}
	// A compacted month reads the same.
	if _, err := s.Pool.Exec(ctx, `
		INSERT INTO usage_monthly (workspace_id, service_id, kind, tier, resource_kind, month, quantity)
		SELECT workspace_id, service_id, kind, tier, resource_kind, date_trunc('month', window_start AT TIME ZONE 'UTC')::date, quantity
		FROM usage_hourly WHERE workspace_id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM usage_hourly WHERE workspace_id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if got := shown(nextMonth.Add(2 * time.Hour)); len(got) != 1 || got[UsageKindEgressBytes] != 700 {
		t.Errorf("compacted, a month downloads bill in shows %v, want egress_bytes 700 alone", got)
	}
	if got := shown(lastMonth.Add(2 * time.Hour)); len(got) != 1 || got[UsageKindObjectStorageEgressBytes] != 300 {
		t.Errorf("compacted, a month before downloads billed shows %v, want its reading of 300", got)
	}
}

// TestTheEgressAlertSeesAURLUsedManyTimes: the alert's sum takes each workspace
// by the larger of its two meters, so it never adds one download twice and never
// misses what a reused URL sent.
func TestTheEgressAlertSeesAURLUsedManyTimes(t *testing.T) {
	s, reuser := objectBucketStore(t, "objgauge-a")
	_, lister := objectBucketStore(t, "objgauge-b")
	ctx := context.Background()
	since := time.Date(2038, 5, 1, 0, 0, 0, 0, time.UTC) // a month no other test writes to
	for _, row := range []HourlyRow{
		{WorkspaceID: reuser, Kind: UsageKindObjectStorageEgressBytes, Quantity: 10}, // one URL
		{WorkspaceID: reuser, Kind: UsageKindEgressBytes, Quantity: 200},             // used twenty times
		{WorkspaceID: lister, Kind: UsageKindObjectStorageEgressBytes, Quantity: 30},
		{WorkspaceID: lister, Kind: UsageKindEgressBytes, Quantity: 5},
	} {
		row.ServiceID, row.ResourceKind, row.WindowStart = row.WorkspaceID, ResourceKindObjectStorage, since
		if err := s.UpsertUsageHourly(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.ObjectStorageEgressSince(ctx, since); err != nil || got != 230 {
		t.Errorf("egress = %d, %v, want 230 (200 and 30)", got, err)
	}
}
