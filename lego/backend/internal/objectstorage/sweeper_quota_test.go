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

package objectstorage_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// These tests hold the sweep to what bex has counted between two observations
// (ADR112 D8): an observation takes over what was counted before its listing
// began and nothing else, and a region that count has filled is listed early.

// duringList runs during while a listing is under way.
type duringList struct {
	objectstorage.Store
	during func()
}

func (d duringList) List(ctx context.Context, prefix, startAfter string, limit int) (objectstorage.ListPage, error) {
	page, err := d.Store.List(ctx, prefix, startAfter, limit)
	d.during()
	return page, err
}

func (e *sweepEnv) count(bytes, objects int64) {
	e.t.Helper()
	if err := e.PG.AddObjectStorageWrite(context.Background(), e.WS, "oregon", bytes, objects); err != nil {
		e.t.Fatal(err)
	}
}

func (e *sweepEnv) wantCounted(bytes, objects int64) {
	e.t.Helper()
	b, o, err := e.PG.ObjectStorageWriteTotals(context.Background(), e.WS, "oregon")
	if err != nil {
		e.t.Fatal(err)
	}
	if b != bytes || o != objects {
		e.t.Fatalf("the counter holds %d bytes in %d objects, want %d in %d", b, o, bytes, objects)
	}
}

func TestAWriteMadeDuringAListingIsStillCountedAfterIt(t *testing.T) {
	var e *sweepEnv
	e = newSweepEnv(t, "sweep-during", func(region objectstorage.Region, st objectstorage.Store) objectstorage.Store {
		return duringList{st, func() {
			if region == objectstorage.Oregon {
				e.count(700, 1)
				e.Now = e.Now.Add(20 * time.Minute) // the listing is a long one
			}
		}}
	})
	b := e.bucket("photos", objectstorage.Oregon)
	e.Now = time.Now() // the counter is stamped by the database's clock
	for range 3 {
		// A workspace that writes during every listing loses no write and counts
		// none twice, however many listings pass.
		start := e.Now
		e.count(500, 1)
		e.mustSweep()
		e.wantCounted(700, 1)
		if at := e.usage()[b.ID].ObservedAt; !at.Equal(start.UTC().Truncate(time.Second)) {
			t.Fatalf("the observation is stamped %s, want the start of its listing, %s", at, start)
		}
	}
}

// observed records that the last listing of the workspace's bucket, at the
// environment's clock, saw objects objects and nearly no bytes.
func (e *sweepEnv) observed(b store.ObjectBucket, objects int64) {
	e.t.Helper()
	if err := e.PG.UpsertObjectStorageUsage(context.Background(), store.ObjectStorageUsage{
		BucketID: b.ID, WorkspaceID: e.WS, Region: b.Region, Bytes: objects, Objects: objects, ObservedAt: e.Now,
	}); err != nil {
		e.t.Fatal(err)
	}
}

// listedAfter sweeps with the clock at since after the observation and reports
// whether the region was listed.
func (e *sweepEnv) listedAfter(since time.Duration) bool {
	e.t.Helper()
	before := len(listRequests(e.Fakes[objectstorage.Oregon]))
	e.Now = testNow.Add(since)
	e.mustSweep()
	return len(listRequests(e.Fakes[objectstorage.Oregon])) > before
}

func TestARegionItsCounterHasFilledIsListedOnTheNextPass(t *testing.T) {
	e := newSweepEnv(t, "sweep-early")
	e.Sweeper.MinGap = 45 * time.Minute // production's, which newSweepEnv turns off
	ctx := context.Background()
	b, err := e.Svc.SystemBucket(ctx, e.WS, objectstorage.Oregon)
	if err != nil {
		t.Fatal(err)
	}
	e.observed(b, 1_000) // not due again for 9 hours and 45 minutes

	const size = objectstorage.MaxObjectBytesPresigned
	fits := int(objectstorage.MaxWorkspaceBytes / size)
	mint := func(i int) error {
		_, err := e.Svc.MintPut(ctx, e.WS, objectstorage.Oregon, fmt.Sprintf("k%d", i), size)
		return err
	}
	for i := range fits - 1 {
		if err := mint(i); err != nil {
			t.Fatal(err)
		}
	}
	if e.listedAfter(time.Hour) {
		t.Fatal("a region with room for one more 5 GiB upload was listed before its gap had passed")
	}
	if err := mint(fits); err != nil {
		t.Fatal(err)
	}
	if err := mint(fits + 1); err == nil {
		t.Fatal("the region is not full")
	}
	if !e.listedAfter(time.Hour) {
		t.Fatal("a region its counter has filled was not listed on the next pass")
	}
	// None of the uploads came, so the region has its room back.
	e.wantCounted(0, 0)
	if err := mint(fits + 2); err != nil {
		t.Errorf("a mint after the listing = %v", err)
	}
}

func TestAFullRegionWaitsLongerTheMoreObjectsItHeld(t *testing.T) {
	e := newSweepEnv(t, "sweep-early-gap")
	e.Sweeper.MinGap = 45 * time.Minute
	b := e.bucket("photos", objectstorage.Oregon)
	for _, tc := range []struct {
		objects int64
		gap     time.Duration
	}{
		{objectstorage.SweepEarlyHourlyObjects, 45 * time.Minute},
		{objectstorage.SweepEarlyHourlyObjects + 1, time.Hour + 45*time.Minute},
		{100_000, 39*time.Hour + 45*time.Minute},
		{objectstorage.MaxWorkspaceObjects - 1, 71*time.Hour + 45*time.Minute}, // the ordinary gap
	} {
		t.Run(fmt.Sprint(tc.objects), func(t *testing.T) {
			e.Now = testNow
			e.observed(b, tc.objects)
			e.count(objectstorage.MaxWorkspaceBytes, 0)
			if e.listedAfter(tc.gap - time.Nanosecond) {
				t.Errorf("listed before %s had passed", tc.gap)
			}
			if !e.listedAfter(tc.gap) {
				t.Errorf("not listed after %s", tc.gap)
			}
			e.wantCounted(0, 0)
		})
	}
}

// A region that is full by what it stores gains nothing from an early listing:
// there is nothing counted that a listing could take back.
func TestARegionFullByWhatItStoresKeepsItsGap(t *testing.T) {
	e := newSweepEnv(t, "sweep-stored-full")
	e.Sweeper.MinGap = 45 * time.Minute
	b := e.bucket("photos", objectstorage.Oregon)
	if err := e.PG.UpsertObjectStorageUsage(context.Background(), store.ObjectStorageUsage{
		BucketID: b.ID, WorkspaceID: e.WS, Region: b.Region, Bytes: objectstorage.MaxWorkspaceBytes, Objects: 1_000, ObservedAt: testNow,
	}); err != nil {
		t.Fatal(err)
	}
	if e.listedAfter(time.Hour) {
		t.Error("a region with nothing counted since its observation was listed before its gap had passed")
	}
}
