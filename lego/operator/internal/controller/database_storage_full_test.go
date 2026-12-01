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

package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// fullUsage is a sample of a bounded 1 GB database's volume with 4 MiB left:
// ext4 keeps about 5% of the filesystem for itself.
func fullUsage(sizeGB int32) DatabaseDiskUsage {
	capacity := int64(sizeGB) << 30 * 95 / 100
	return DatabaseDiskUsage{PVC: "dpg-full-1", UsedBytes: capacity - 4<<20, CapacityBytes: capacity, AvailableBytes: 4 << 20, HasAvailable: true}
}

func TestDatabaseDiskUsageFull(t *testing.T) {
	gib := int64(1) << 30
	tests := []struct {
		name   string
		sizeGB int32
		usage  DatabaseDiskUsage
		want   bool
	}{
		{"no available sample", 1, DatabaseDiskUsage{UsedBytes: gib, CapacityBytes: gib}, false},
		{"bounded 1 GB with 4 MiB left", 1, fullUsage(1), true},
		{"just under the floor", 1, DatabaseDiskUsage{CapacityBytes: gib, AvailableBytes: storageFullFreeBytes - 1, HasAvailable: true}, true},
		{"at the floor", 1, DatabaseDiskUsage{CapacityBytes: gib, AvailableBytes: storageFullFreeBytes, HasAvailable: true}, false},
		// 95% used with nothing available: ext4's reserved blocks, which
		// capacity less used would have counted as room.
		{"reserved blocks count as gone", 10, DatabaseDiskUsage{UsedBytes: 95 * gib / 10, CapacityBytes: 10 * gib, AvailableBytes: 0, HasAvailable: true}, true},
		// A storage increase from 1 to 5 GB the filesystem has not reached.
		{"a pending increase is not full", 5, fullUsage(1), false},
		{"a whole-volume 10 GiB claim under a 1 GB database", 1, DatabaseDiskUsage{UsedBytes: 10 * gib, CapacityBytes: 10 * gib, AvailableBytes: 0, HasAvailable: true}, true},
		{"a whole-volume claim past its 1 GB size with room", 1, DatabaseDiskUsage{UsedBytes: 2 * gib, CapacityBytes: 10 * gib, AvailableBytes: 8 * gib, HasAvailable: true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.usage.full(tt.sizeGB); got != tt.want {
				t.Fatalf("full(%d) = %v, want %v for %+v", tt.sizeGB, got, tt.want, tt.usage)
			}
		})
	}
}

type storageFullFixture struct {
	t         *testing.T
	cl        client.Client
	r         *DatabaseReconciler
	recorder  *record.FakeRecorder
	key       client.ObjectKey
	now       time.Time
	usage     DatabaseDiskUsage
	sampleErr error
	samples   int
	requeue   time.Duration
}

func newStorageFullFixture(t *testing.T, db *appv1alpha1.Database) *storageFullFixture {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	// The autoscaler's quota pre-flight lists ResourceQuotas.
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	f := &storageFullFixture{
		t:        t,
		cl:       fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.Database{}).WithObjects(db).Build(),
		recorder: record.NewFakeRecorder(20),
		key:      client.ObjectKeyFromObject(db),
		now:      time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
		usage:    fullUsage(1),
	}
	f.r = &DatabaseReconciler{
		Client: f.cl, Scheme: scheme, Recorder: f.recorder,
		Now: func() time.Time { return f.now },
		DiskUsageReader: func(context.Context, string, string) (DatabaseDiskUsage, error) {
			f.samples++
			return f.usage, f.sampleErr
		},
	}
	return f
}

// apply runs one sampling pass at now+offset from the fixture's start and
// returns the stored Database.
func (f *storageFullFixture) apply(at time.Duration) appv1alpha1.Database {
	f.t.Helper()
	start := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	f.now = start.Add(at)
	db := f.get()
	requeue, err := f.r.applyDiskUsage(context.Background(), &db)
	if err != nil {
		f.t.Fatalf("apply at +%s: %v", at, err)
	}
	f.requeue = requeue
	return f.get()
}

func (f *storageFullFixture) get() appv1alpha1.Database {
	f.t.Helper()
	var db appv1alpha1.Database
	if err := f.cl.Get(context.Background(), f.key, &db); err != nil {
		f.t.Fatal(err)
	}
	return db
}

// update changes the stored Database, as bex-api's writes do.
func (f *storageFullFixture) update(edit func(*appv1alpha1.Database)) {
	f.t.Helper()
	db := f.get()
	edit(&db)
	if err := f.cl.Update(context.Background(), &db); err != nil {
		f.t.Fatal(err)
	}
}

func (f *storageFullFixture) events() []string {
	var out []string
	for {
		select {
		case ev := <-f.recorder.Events:
			out = append(out, ev)
		default:
			return out
		}
	}
}

func runningDatabase(plan string, sizeGB int32) *appv1alpha1.Database {
	return &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-full", Namespace: "tea-full"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: plan, StorageGB: sizeGB},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, Provisioned: true, AllocatedStorageGB: sizeGB},
	}
}

func storageFullRecord(db appv1alpha1.Database) map[string]string {
	out := map[string]string{}
	for _, k := range storageFullAnnotations {
		if v, ok := db.Annotations[k]; ok {
			out[k] = v
		}
	}
	return out
}

func TestAFullDatabaseIsSuspendedOnceItStaysFull(t *testing.T) {
	f := newStorageFullFixture(t, runningDatabase("free", 1))

	first := f.apply(0)
	if first.Spec.Suspended || first.Annotations[appv1alpha1.AnnotationStorageFullSince] != "2026-11-30T12:00:00Z" {
		t.Fatalf("first full sample: suspended=%v record=%v, want the run's start recorded", first.Spec.Suspended, storageFullRecord(first))
	}
	if got := f.apply(storageFullConfirm - time.Second); got.Spec.Suspended {
		t.Fatal("suspended before the database stayed full for the confirmation window")
	}
	if len(f.events()) != 0 {
		t.Fatal("an event before the suspension")
	}

	suspended := f.apply(storageFullConfirm)
	if !suspended.Spec.Suspended {
		t.Fatal("a database full for the confirmation window was not suspended")
	}
	want := map[string]string{
		appv1alpha1.AnnotationStorageFullSuspended: "2026-11-30T12:05:00Z",
		appv1alpha1.AnnotationStorageFullGB:        "1",
	}
	if got := storageFullRecord(suspended); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("record = %v, want %v", got, want)
	}
	events := f.events()
	if len(events) != 1 || !strings.Contains(events[0], "Warning StorageFullSuspended") {
		t.Fatalf("events = %q, want one StorageFullSuspended warning", events)
	}

	// Suspended: nothing to sample, and nothing changes.
	samples := f.samples
	if again := f.apply(storageFullConfirm + time.Minute); !again.Spec.Suspended || fmt.Sprint(storageFullRecord(again)) != fmt.Sprint(want) {
		t.Fatalf("a suspended pass changed the record: %v", storageFullRecord(again))
	}
	if f.samples != samples {
		t.Fatal("a suspended database was sampled")
	}
}

func TestAResumedFullDatabaseIsSuspendedAgainAfterTheGraceWindow(t *testing.T) {
	f := newStorageFullFixture(t, runningDatabase("free", 1))
	f.apply(0)
	f.apply(storageFullConfirm)
	// bex-api's resume: spec.suspended back to false, the marker untouched.
	f.update(func(db *appv1alpha1.Database) { db.Spec.Suspended = false })

	resumedAt := storageFullConfirm + time.Minute
	resumed := f.apply(resumedAt)
	want := map[string]string{
		appv1alpha1.AnnotationStorageFullResumed: "2026-11-30T12:06:00Z",
		appv1alpha1.AnnotationStorageFullGB:      "1",
		appv1alpha1.AnnotationStorageFullSince:   "2026-11-30T12:06:00Z",
	}
	if resumed.Spec.Suspended || fmt.Sprint(storageFullRecord(resumed)) != fmt.Sprint(want) {
		t.Fatalf("after the resume: suspended=%v record=%v, want %v", resumed.Spec.Suspended, storageFullRecord(resumed), want)
	}
	if got := f.apply(resumedAt + storageFullResumeGrace - time.Second); got.Spec.Suspended {
		t.Fatal("suspended again inside the grace window")
	}
	again := f.apply(resumedAt + storageFullResumeGrace)
	if !again.Spec.Suspended || again.Annotations[appv1alpha1.AnnotationStorageFullSuspended] != "2026-11-30T12:36:00Z" {
		t.Fatalf("still full after the grace window: suspended=%v record=%v, want suspended again", again.Spec.Suspended, storageFullRecord(again))
	}
	if _, kept := again.Annotations[appv1alpha1.AnnotationStorageFullResumed]; kept {
		t.Fatal("the second suspension kept the first resume's time")
	}
}

func TestAResumedDatabaseWithMoreStorageIsNeverSuspendedAgain(t *testing.T) {
	f := newStorageFullFixture(t, runningDatabase("basic-256mb", 1))
	f.apply(0)
	f.apply(storageFullConfirm)
	// Resume, then 1 → 5 GB. The sample still reads the 1 GB filesystem
	// until CloudNativePG and the node grow it.
	f.update(func(db *appv1alpha1.Database) { db.Spec.Suspended = false })
	f.update(func(db *appv1alpha1.Database) { db.Spec.StorageGB = 5 })

	for _, at := range []time.Duration{6 * time.Minute, time.Hour, 2 * time.Hour} {
		got := f.apply(at)
		if got.Spec.Suspended {
			t.Fatalf("suspended again at +%s after a storage increase", at)
		}
		if left := storageFullRecord(got); len(left) != 0 {
			t.Fatalf("the increase left a record at +%s: %v", at, left)
		}
	}
}

// 100 → 105 GB: the old ~98 GiB filesystem is already 90% of the new size,
// so it still reads full until the node grows it. The increase restarts the
// grace window, so a slow grow suspends nothing, and the room it gives ends
// the record.
func TestAnIncreaseTheFilesystemHasNotReachedRestartsTheGraceWindow(t *testing.T) {
	db := runningDatabase("basic-256mb", 100)
	db.Annotations = map[string]string{
		appv1alpha1.AnnotationStorageFullResumed: "2026-11-30T11:40:00Z", // its window ends at 12:10
		appv1alpha1.AnnotationStorageFullGB:      "100",
		appv1alpha1.AnnotationStorageFullSince:   "2026-11-30T11:40:00Z",
	}
	f := newStorageFullFixture(t, db)
	f.usage = fullUsage(100)
	f.update(func(db *appv1alpha1.Database) { db.Spec.StorageGB = 105 })

	if got := f.apply(0); got.Annotations[appv1alpha1.AnnotationStorageFullResumed] != "2026-11-30T12:00:00Z" ||
		got.Annotations[appv1alpha1.AnnotationStorageFullGB] != "105" {
		t.Fatalf("record after the increase = %v, want a window from now at 105 GB", storageFullRecord(got))
	}
	if got := f.apply(storageFullResumeGrace - time.Second); got.Spec.Suspended {
		t.Fatal("suspended while the filesystem was still growing")
	}
	f.usage.AvailableBytes = 5 << 30
	if got := f.apply(storageFullResumeGrace); got.Spec.Suspended || len(storageFullRecord(got)) != 0 {
		t.Fatalf("suspended=%v record=%v once the filesystem grew, want no record", got.Spec.Suspended, storageFullRecord(got))
	}
}

// A database made on the whole-volume class keeps Hetzner's 10 GiB volume
// under 1 or 5 GB: an increase to 5 GB adds no room to a full one, which is
// suspended again once the window after the increase ends.
func TestAnIncreaseThatAddsNoRoomSuspendsAfterItsWindow(t *testing.T) {
	f := newStorageFullFixture(t, runningDatabase("basic-256mb", 1))
	f.usage = DatabaseDiskUsage{PVC: "dpg-full-1", UsedBytes: 10 << 30, CapacityBytes: 10 << 30, AvailableBytes: 0, HasAvailable: true}
	f.apply(0)
	f.apply(storageFullConfirm)
	f.update(func(db *appv1alpha1.Database) { db.Spec.Suspended, db.Spec.StorageGB = false, 5 })

	increasedAt := storageFullConfirm + time.Minute
	f.apply(increasedAt)
	if got := f.apply(increasedAt + storageFullResumeGrace - time.Second); got.Spec.Suspended {
		t.Fatal("suspended inside the window after the increase")
	}
	got := f.apply(increasedAt + storageFullResumeGrace)
	if !got.Spec.Suspended || got.Annotations[appv1alpha1.AnnotationStorageFullGB] != "5" {
		t.Fatalf("suspended=%v record=%v, want suspended again at 5 GB", got.Spec.Suspended, storageFullRecord(got))
	}
}

func TestRoomAgainEndsTheRecord(t *testing.T) {
	db := runningDatabase("free", 1)
	db.Annotations = map[string]string{
		appv1alpha1.AnnotationStorageFullResumed: "2026-11-30T11:50:00Z",
		appv1alpha1.AnnotationStorageFullGB:      "1",
		appv1alpha1.AnnotationStorageFullSince:   "2026-11-30T11:50:00Z",
		"unrelated":                              "kept",
	}
	f := newStorageFullFixture(t, db)
	f.usage.AvailableBytes = 200 << 20 // the owner deleted data
	got := f.apply(0)
	if left := storageFullRecord(got); len(left) != 0 || got.Annotations["unrelated"] != "kept" {
		t.Fatalf("annotations after room = %v, want the record gone and the rest kept", got.Annotations)
	}
}

func TestAFullDatabaseThatCanGrowGrowsInstead(t *testing.T) {
	db := runningDatabase("basic-256mb", 10)
	db.Spec.DiskAutoscaling = true
	f := newStorageFullFixture(t, db)
	f.usage = fullUsage(10)
	got := f.apply(0)
	if got.Spec.StorageGB != 15 || got.Spec.Suspended {
		t.Fatalf("storage=%d suspended=%v, want the database grown to 15 GB", got.Spec.StorageGB, got.Spec.Suspended)
	}
	if left := storageFullRecord(got); len(left) != 0 {
		t.Fatalf("a growing database started a full record: %v", left)
	}
}

func TestAFullDatabaseThatCannotGrowIsSuspended(t *testing.T) {
	tests := []struct {
		name   string
		sizeGB int32
		edit   func(*appv1alpha1.Database)
	}{
		{"autoscaling off", 10, func(*appv1alpha1.Database) {}},
		{"inside the autoscale wait", 15, func(db *appv1alpha1.Database) {
			db.Spec.DiskAutoscaling = true
			db.Annotations = map[string]string{annotDiskAutoscaleAt: "2026-11-30T11:00:00Z"}
		}},
		{"at the 16 TB cap", 16384, func(db *appv1alpha1.Database) { db.Spec.DiskAutoscaling = true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := runningDatabase("basic-256mb", tt.sizeGB)
			tt.edit(db)
			f := newStorageFullFixture(t, db)
			f.usage = fullUsage(tt.sizeGB)
			f.apply(0)
			got := f.apply(storageFullConfirm)
			if !got.Spec.Suspended || got.Spec.StorageGB != tt.sizeGB {
				t.Fatalf("suspended=%v storage=%d, want suspended at %d GB", got.Spec.Suspended, got.Spec.StorageGB, tt.sizeGB)
			}
			if got.Annotations[appv1alpha1.AnnotationStorageFullGB] != fmt.Sprint(tt.sizeGB) {
				t.Fatalf("record = %v", storageFullRecord(got))
			}
		})
	}
}

func TestASampleFailureNeverSuspends(t *testing.T) {
	db := runningDatabase("free", 1)
	db.Annotations = map[string]string{appv1alpha1.AnnotationStorageFullSince: "2026-11-30T11:00:00Z"}
	f := newStorageFullFixture(t, db)
	f.sampleErr = fmt.Errorf("prometheus unavailable")
	got := f.apply(0)
	if got.Spec.Suspended {
		t.Fatal("a failed sample suspended the database")
	}
	if got.Annotations[appv1alpha1.AnnotationStorageFullSince] != "2026-11-30T11:00:00Z" {
		t.Fatalf("a failed sample changed the record: %v", storageFullRecord(got))
	}
}

func TestADatabaseThatNeverServedOrIsUpgradingIsNotSuspended(t *testing.T) {
	for name, edit := range map[string]func(*appv1alpha1.Database){
		"never served": func(db *appv1alpha1.Database) {
			db.Status.Provisioned, db.Status.Phase = false, appv1alpha1.DBPhaseProvisioning
		},
		"upgrading": func(db *appv1alpha1.Database) { db.Status.Phase = appv1alpha1.DBPhaseUpgrading },
	} {
		t.Run(name, func(t *testing.T) {
			db := runningDatabase("free", 1)
			edit(db)
			f := newStorageFullFixture(t, db)
			f.apply(0)
			if got := f.apply(time.Hour); got.Spec.Suspended {
				t.Fatal("suspended")
			}
		})
	}
}

// A database that has never served has no volume worth sampling: only
// autoscaling acts on one.
func TestADatabaseThatNeverServedIsNotSampled(t *testing.T) {
	db := runningDatabase("free", 1)
	db.Status.Provisioned, db.Status.Phase = false, appv1alpha1.DBPhaseProvisioning
	f := newStorageFullFixture(t, db)
	f.apply(0)
	if f.samples != 0 || f.requeue != 0 {
		t.Fatalf("samples=%d requeue=%s, want no sample and no requeue", f.samples, f.requeue)
	}
}

// Sampling every running database each minute costs each a whole reconcile:
// one far from full is sampled every five minutes, one nearing full or with a
// record every minute.
func TestADatabaseFarFromFullIsSampledLessOften(t *testing.T) {
	gib := int64(1) << 30
	tests := []struct {
		name  string
		used  int64
		since string
		want  time.Duration
	}{
		{"half full", gib / 2, "", storageFullIdleInterval},
		{"past the watch share", gib * 85 / 100, "", databaseDiskAutoscaleInterval},
		{"full, its run started", gib - 4<<20, "2026-11-30T11:59:00Z", databaseDiskAutoscaleInterval},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := runningDatabase("free", 1)
			if tt.since != "" {
				db.Annotations = map[string]string{appv1alpha1.AnnotationStorageFullSince: tt.since}
			}
			f := newStorageFullFixture(t, db)
			f.usage = DatabaseDiskUsage{PVC: "dpg-full-1", UsedBytes: tt.used, CapacityBytes: gib, AvailableBytes: gib - tt.used, HasAvailable: true}
			f.apply(0)
			if f.requeue != tt.want {
				t.Fatalf("requeue = %s, want %s", f.requeue, tt.want)
			}
		})
	}
}

// A database its owner suspended keeps its owner's suspension: no marker, and
// a run of full samples starts again once it runs.
func TestAnOwnersSuspensionGetsNoMarker(t *testing.T) {
	db := runningDatabase("free", 1)
	db.Spec.Suspended = true
	db.Annotations = map[string]string{appv1alpha1.AnnotationStorageFullSince: "2026-11-30T11:00:00Z"}
	f := newStorageFullFixture(t, db)
	got := f.apply(time.Hour)
	if left := storageFullRecord(got); len(left) != 0 {
		t.Fatalf("an owner's suspension got a record: %v", left)
	}
	if f.samples != 0 {
		t.Fatal("a suspended database was sampled")
	}
}
