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
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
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
	// A sample that fails reads the CloudNativePG Cluster's phase.
	scheme.AddKnownTypeWithName(cnpgClusterGVK, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(cnpgClusterGVK.GroupVersion().WithKind(cnpgClusterGVK.Kind+"List"), &unstructured.UnstructuredList{})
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

// clusterPhase stores the database's CloudNativePG Cluster with phase as its
// status, as CloudNativePG registers it.
func (f *storageFullFixture) clusterPhase(phase string) {
	f.t.Helper()
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cluster.SetNamespace(f.key.Namespace)
	cluster.SetName(f.key.Name)
	if err := unstructured.SetNestedField(cluster.Object, phase, "status", "phase"); err != nil {
		f.t.Fatal(err)
	}
	if err := f.cl.Create(context.Background(), cluster); err != nil {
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
	// until CloudNativePG and the node grow it; those pending samples hold
	// the increase's window instead of ending the record.
	f.update(func(db *appv1alpha1.Database) { db.Spec.Suspended = false })
	f.update(func(db *appv1alpha1.Database) { db.Spec.StorageGB = 5 })

	if got := f.apply(6 * time.Minute); got.Spec.Suspended {
		t.Fatal("suspended while the increase was still landing inside its window")
	}
	// The growth lands with room inside the window, ending the record.
	f.usage = DatabaseDiskUsage{PVC: "dpg-full-1", UsedBytes: 2 << 30, CapacityBytes: 5 << 30, AvailableBytes: 3 << 30, HasAvailable: true}
	for _, at := range []time.Duration{10 * time.Minute, time.Hour, 2 * time.Hour} {
		got := f.apply(at)
		if got.Spec.Suspended {
			t.Fatalf("suspended again at +%s after the growth landed with room", at)
		}
		if left := storageFullRecord(got); len(left) != 0 {
			t.Fatalf("room left a record at +%s: %v", at, left)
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

// A resumed database whose increase has not reached its volume keeps the
// window the increase started: the pending samples neither end the record
// nor suspend it, and a growth that never lands suspends again once the
// window ends. Room landing ends the record.
func TestAPendingIncreaseHoldsTheWindowThenSuspends(t *testing.T) {
	f := newStorageFullFixture(t, runningDatabase("basic-256mb", 1))
	f.apply(0)
	f.apply(storageFullConfirm)
	// Resume, then 1 → 5 GB. The sample still reads the 1 GB filesystem
	// until CloudNativePG and the node grow it.
	f.update(func(db *appv1alpha1.Database) { db.Spec.Suspended = false })
	f.update(func(db *appv1alpha1.Database) { db.Spec.StorageGB = 5 })

	resumedAt := storageFullConfirm + time.Minute
	resumed := f.apply(resumedAt)
	want := map[string]string{
		appv1alpha1.AnnotationStorageFullResumed: "2026-11-30T12:06:00Z",
		appv1alpha1.AnnotationStorageFullGB:      "5",
		appv1alpha1.AnnotationStorageFullSince:   "2026-11-30T12:06:00Z",
	}
	if resumed.Spec.Suspended || fmt.Sprint(storageFullRecord(resumed)) != fmt.Sprint(want) {
		t.Fatalf("while the increase is pending: suspended=%v record=%v, want held %v",
			resumed.Spec.Suspended, storageFullRecord(resumed), want)
	}
	if got := f.apply(resumedAt + storageFullResumeGrace - time.Second); got.Spec.Suspended {
		t.Fatal("suspended while the increase was still landing inside its window")
	}
	again := f.apply(resumedAt + storageFullResumeGrace)
	if !again.Spec.Suspended || again.Annotations[appv1alpha1.AnnotationStorageFullSuspended] != "2026-11-30T12:36:00Z" ||
		again.Annotations[appv1alpha1.AnnotationStorageFullGB] != "5" {
		t.Fatalf("growth never landed: suspended=%v record=%v, want suspended again at 5 GB",
			again.Spec.Suspended, storageFullRecord(again))
	}

	// Resume again; the growth lands with room this time, ending the record.
	f.update(func(db *appv1alpha1.Database) { db.Spec.Suspended = false })
	f.usage.AvailableBytes = 200 << 20
	if got := f.apply(resumedAt + storageFullResumeGrace + time.Minute); got.Spec.Suspended ||
		len(storageFullRecord(got)) != 0 {
		t.Fatalf("room landing: suspended=%v record=%v, want running with no record",
			got.Spec.Suspended, storageFullRecord(got))
	}
}

// An increase made before the full run confirms still starts a window: the
// size the run started at is recorded with its first sample, so the sync
// sees the growth past it. The pending volume then holds the window instead
// of suspending at the confirmation.
func TestAPreConfirmIncreaseStartsAWindow(t *testing.T) {
	f := newStorageFullFixture(t, runningDatabase("basic-256mb", 1))
	f.apply(0)
	f.update(func(db *appv1alpha1.Database) { db.Spec.StorageGB = 5 })

	increasedAt := 2 * time.Minute
	got := f.apply(increasedAt)
	want := map[string]string{
		appv1alpha1.AnnotationStorageFullSince:   "2026-11-30T12:00:00Z",
		appv1alpha1.AnnotationStorageFullResumed: "2026-11-30T12:02:00Z",
		appv1alpha1.AnnotationStorageFullGB:      "5",
	}
	if got.Spec.Suspended || fmt.Sprint(storageFullRecord(got)) != fmt.Sprint(want) {
		t.Fatalf("after the pre-confirm increase: suspended=%v record=%v, want %v",
			got.Spec.Suspended, storageFullRecord(got), want)
	}
	if held := f.apply(storageFullConfirm + time.Minute); held.Spec.Suspended {
		t.Fatal("suspended at the confirmation while the increase's window runs")
	}
	if ended := f.apply(increasedAt + storageFullResumeGrace); !ended.Spec.Suspended {
		t.Fatalf("suspended=%v record=%v, want suspended again once the increase's window ends",
			ended.Spec.Suspended, storageFullRecord(ended))
	}
}

// waitingForGrowth is the pending middle of full: still no writable space,
// but the filesystem has not reached the requested size yet, so the growth
// is still landing rather than room.
func TestDatabaseDiskUsageWaitingForGrowth(t *testing.T) {
	gib := int64(1) << 30
	tests := []struct {
		name   string
		sizeGB int32
		usage  DatabaseDiskUsage
		want   bool
	}{
		{"no available sample", 5, DatabaseDiskUsage{UsedBytes: gib, CapacityBytes: gib}, false},
		{"full at its size", 1, fullUsage(1), false},
		{"pending 1 to 5 GB growth", 5, fullUsage(1), true},
		{"room on a not-yet-grown filesystem", 5, DatabaseDiskUsage{PVC: "dpg-full-1", UsedBytes: gib - 200<<20, CapacityBytes: gib - 50<<20, AvailableBytes: 200 << 20, HasAvailable: true}, false},
		{"whole-volume claim past its size", 1, DatabaseDiskUsage{UsedBytes: 10 * gib, CapacityBytes: 10 * gib, AvailableBytes: 0, HasAvailable: true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.usage.waitingForGrowth(tt.sizeGB); got != tt.want {
				t.Fatalf("waitingForGrowth(%d) = %v, want %v for %+v", tt.sizeGB, got, tt.want, tt.usage)
			}
		})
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

// A full database grows instead of being suspended, once 6 hours have passed
// since its last increase of either kind (w6/202).
func TestAFullDatabaseThatCanGrowGrowsInstead(t *testing.T) {
	for name, annotations := range map[string]map[string]string{
		"no increase yet":                 nil,
		"6 hours after an autoscale":      {annotDiskAutoscaleAt: "2026-11-30T06:00:00Z"},
		"6 hours after a manual increase": {appv1alpha1.AnnotationStorageIncreasedAt: "2026-11-30T06:00:00Z"},
	} {
		t.Run(name, func(t *testing.T) {
			db := runningDatabase("basic-256mb", 10)
			db.Spec.DiskAutoscaling = true
			db.Annotations = annotations
			f := newStorageFullFixture(t, db)
			f.usage = fullUsage(10)
			got := f.apply(0)
			if got.Spec.StorageGB != 15 || got.Spec.Suspended {
				t.Fatalf("storage=%d suspended=%v, want the database grown to 15 GB", got.Spec.StorageGB, got.Spec.Suspended)
			}
			if left := storageFullRecord(got); len(left) != 0 {
				t.Fatalf("a growing database started a full record: %v", left)
			}
		})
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
		{"inside the wait after a manual increase", 15, func(db *appv1alpha1.Database) {
			db.Spec.DiskAutoscaling = true
			db.Annotations = map[string]string{appv1alpha1.AnnotationStorageIncreasedAt: "2026-11-30T11:00:00Z"}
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

// A sample that is merely missing changes nothing: PostgreSQL is up, another
// Cluster phase is active, or there is no Cluster to read.
func TestASampleFailureNeverSuspends(t *testing.T) {
	const since = "2026-11-30T11:00:00Z"
	tests := []struct {
		name        string
		record      bool
		phase       string // "" stores no Cluster
		wantRequeue time.Duration
	}{
		{"PostgreSQL up, with record", true, "Cluster in healthy state", databaseDiskAutoscaleInterval},
		{"PostgreSQL up, no record", false, "Cluster in healthy state", storageFullIdleInterval},
		{"no Cluster, with record", true, "", databaseDiskAutoscaleInterval},
		{"no Cluster, no record", false, "", storageFullIdleInterval},
		{"other phase, no record", false, "Setting up primary", storageFullIdleInterval},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := runningDatabase("free", 1)
			if tt.record {
				db.Annotations = map[string]string{appv1alpha1.AnnotationStorageFullSince: since}
			}
			f := newStorageFullFixture(t, db)
			if tt.phase != "" {
				f.clusterPhase(tt.phase)
			}
			f.sampleErr = fmt.Errorf("no complete PVC usage sample")
			got := f.apply(time.Hour)
			if got.Spec.Suspended {
				t.Fatal("a failed sample suspended the database")
			}
			want := map[string]string{}
			if tt.record {
				want[appv1alpha1.AnnotationStorageFullSince] = since
			}
			if fmt.Sprint(storageFullRecord(got)) != fmt.Sprint(want) {
				t.Fatalf("a failed sample changed the record: %v, want %v", storageFullRecord(got), want)
			}
			if f.requeue != tt.wantRequeue {
				t.Fatalf("requeue = %s, want %s", f.requeue, tt.wantRequeue)
			}
		})
	}
}

// w6/234: a write burst that fills a database and crashes PostgreSQL between
// two samples leaves no full-storage record and drops the kubelet series.
// CloudNativePG's "Not enough disk space" phase starts the record on a failed
// sample and suspends the database 5 minutes later when it cannot grow.
func TestADatabaseThatCrashesFullBeforeAnySampleIsSuspended(t *testing.T) {
	tests := []struct {
		name   string
		sizeGB int32
		db     func() *appv1alpha1.Database
		quota  *corev1.ResourceQuota
	}{
		{"autoscaling off", 1, func() *appv1alpha1.Database { return runningDatabase("free", 1) }, nil},
		{"autoscaling inside its wait", 1, func() *appv1alpha1.Database {
			db := runningDatabase("basic-256mb", 1)
			db.Spec.DiskAutoscaling = true
			db.Annotations = map[string]string{appv1alpha1.AnnotationStorageIncreasedAt: "2026-11-30T11:00:00Z"}
			return db
		}, nil},
		{"autoscaling at the 16 TB cap", 16384, func() *appv1alpha1.Database {
			db := runningDatabase("basic-256mb", 16384)
			db.Spec.DiskAutoscaling = true
			return db
		}, nil},
		{"autoscaling blocked by namespace quota", 10, func() *appv1alpha1.Database {
			db := runningDatabase("basic-256mb", 10)
			db.Spec.DiskAutoscaling = true
			return db
		}, &corev1.ResourceQuota{
			ObjectMeta: metav1.ObjectMeta{Name: "tenant-quota", Namespace: "tea-full"},
			Status: corev1.ResourceQuotaStatus{
				Hard: corev1.ResourceList{corev1.ResourceRequestsStorage: resource.MustParse("12Gi")},
				Used: corev1.ResourceList{corev1.ResourceRequestsStorage: resource.MustParse("10Gi")},
			},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newStorageFullFixture(t, tt.db())
			if tt.quota != nil {
				if err := f.cl.Create(context.Background(), tt.quota); err != nil {
					t.Fatal(err)
				}
			}
			f.clusterPhase(cnpgPhaseNotEnoughDiskSpace)
			f.sampleErr = fmt.Errorf("no complete PVC usage sample")

			started := f.apply(0)
			if started.Spec.Suspended || started.Annotations[appv1alpha1.AnnotationStorageFullSince] != "2026-11-30T12:00:00Z" {
				t.Fatalf("first down pass: suspended=%v record=%v, want record started", started.Spec.Suspended, storageFullRecord(started))
			}
			if f.requeue != databaseDiskAutoscaleInterval {
				t.Fatalf("requeue = %s, want %s once the record starts", f.requeue, databaseDiskAutoscaleInterval)
			}
			if held := f.apply(storageFullConfirm - time.Second); held.Spec.Suspended {
				t.Fatal("suspended before the 5-minute confirmation window")
			}

			suspended := f.apply(storageFullConfirm)
			want := map[string]string{
				appv1alpha1.AnnotationStorageFullSuspended: "2026-11-30T12:05:00Z",
				appv1alpha1.AnnotationStorageFullGB:        fmt.Sprint(tt.sizeGB),
			}
			if !suspended.Spec.Suspended || suspended.Spec.StorageGB != tt.sizeGB || fmt.Sprint(storageFullRecord(suspended)) != fmt.Sprint(want) {
				t.Fatalf("after confirmation: suspended=%v storage=%d record=%v, want suspended at %d GB with %v",
					suspended.Spec.Suspended, suspended.Spec.StorageGB, storageFullRecord(suspended), tt.sizeGB, want)
			}
			wantMsg := fmt.Sprintf("PostgreSQL could not start without WAL space on %d GB for 5m0s", tt.sizeGB)
			var sawSuspended bool
			for _, ev := range f.events() {
				if strings.Contains(ev, "Warning StorageFullSuspended") && strings.Contains(ev, wantMsg) {
					sawSuspended = true
				}
			}
			if !sawSuspended {
				t.Fatalf("missing StorageFullSuspended warning naming %q", wantMsg)
			}
		})
	}
}

// w6/234 (Autoscaling first): a database with autoscaling and room to grow
// whose PostgreSQL crashes full before any sample is grown instead of
// suspended, and keeps its grace window while the resize lands.
func TestADatabaseThatCrashesFullBeforeAnySampleGrowsWhenAutoscalingCan(t *testing.T) {
	db := runningDatabase("basic-256mb", 10)
	db.Spec.DiskAutoscaling = true
	f := newStorageFullFixture(t, db)
	f.clusterPhase(cnpgPhaseNotEnoughDiskSpace)
	f.sampleErr = fmt.Errorf("no complete PVC usage sample")

	grown := f.apply(0)
	if grown.Spec.Suspended || grown.Spec.StorageGB != 15 {
		t.Fatalf("grown: suspended=%v storage=%d, want running at 15 GB", grown.Spec.Suspended, grown.Spec.StorageGB)
	}
	if left := storageFullRecord(grown); len(left) != 0 {
		t.Fatalf("a growing database started a full record: %v", left)
	}
	if len(grown.Status.DiskResizeHistory) != 1 || grown.Status.DiskResizeHistory[0].FromGB != 10 || grown.Status.DiskResizeHistory[0].ToGB != 15 {
		t.Fatalf("history = %+v, want 10->15 GB entry", grown.Status.DiskResizeHistory)
	}
	events := f.events()
	if len(events) != 1 || !strings.Contains(events[0], "Normal DiskAutoscaled") || !strings.Contains(events[0], "without WAL space") {
		t.Fatalf("events = %q, want one DiskAutoscaled event naming WAL space", events)
	}

	// While CrashLoopBackOff waits to restart the pod on the grown volume,
	// samples still fail and the Cluster still reads Not enough disk space.
	// The 30-minute increase grace window prevents suspension at +6m.
	f.apply(time.Minute)
	if stillLanding := f.apply(6 * time.Minute); stillLanding.Spec.Suspended {
		t.Fatal("suspended while the autoscaled increase was still landing inside its grace window")
	}
	// Once PostgreSQL starts on the 15 GB volume with room, the record ends.
	f.sampleErr = nil
	f.usage = DatabaseDiskUsage{PVC: "dpg-full-1", UsedBytes: 10 << 30, CapacityBytes: 15 << 30, AvailableBytes: 5 << 30, HasAvailable: true}
	recovered := f.apply(7 * time.Minute)
	if recovered.Spec.Suspended || len(storageFullRecord(recovered)) != 0 {
		t.Fatalf("after growth landed: suspended=%v record=%v, want running with no record", recovered.Spec.Suspended, storageFullRecord(recovered))
	}
}

// A manual storage increase made right before a crash-without-sample keeps the
// 30-minute grace window so the database is not suspended while the resize and
// pod restart land, and suspends once the window ends if room never arrives.
func TestACrashDuringRecentManualIncreaseWaitsTheGraceWindow(t *testing.T) {
	db := runningDatabase("basic-256mb", 5)
	db.Annotations = map[string]string{appv1alpha1.AnnotationStorageIncreasedAt: "2026-11-30T12:00:00Z"}
	f := newStorageFullFixture(t, db)
	f.clusterPhase(cnpgPhaseNotEnoughDiskSpace)
	f.sampleErr = fmt.Errorf("no complete PVC usage sample")

	f.apply(0)
	if held := f.apply(storageFullConfirm); held.Spec.Suspended {
		t.Fatal("suspended at 5 minutes while a fresh storage increase was landing")
	}
	if held := f.apply(storageFullResumeGrace - time.Second); held.Spec.Suspended {
		t.Fatal("suspended inside the 30-minute grace window after a storage increase")
	}
	if ended := f.apply(storageFullResumeGrace); !ended.Spec.Suspended {
		t.Fatalf("suspended=%v record=%v, want suspended once the grace window ends", ended.Spec.Suspended, storageFullRecord(ended))
	}
}

// w6/205: on production a full 1 GB database's checkpoint PANICked 4 min 19 s
// into its run, the instance manager would not start PostgreSQL again, and
// the kubelet stopped reporting its volume, so every later sample failed and
// it was never suspended. CloudNativePG's "Not enough disk space" beside the
// record keeps the run counting.
func TestAFullDatabaseThatCannotStartIsSuspendedWithoutASample(t *testing.T) {
	tests := []struct {
		name string
		db   func() *appv1alpha1.Database
	}{
		{"autoscaling off", func() *appv1alpha1.Database { return runningDatabase("free", 1) }},
		{"autoscaling inside its wait", func() *appv1alpha1.Database {
			db := runningDatabase("basic-256mb", 1)
			db.Spec.DiskAutoscaling = true
			db.Annotations = map[string]string{appv1alpha1.AnnotationStorageIncreasedAt: "2026-11-30T11:00:00Z"}
			return db
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newStorageFullFixture(t, tt.db())
			if got := f.apply(0); got.Annotations[appv1alpha1.AnnotationStorageFullSince] != "2026-11-30T12:00:00Z" {
				t.Fatalf("first full sample: record=%v, want the run's start recorded", storageFullRecord(got))
			}
			// PostgreSQL crashed full, and its volume's series went with it.
			f.clusterPhase(cnpgPhaseNotEnoughDiskSpace)
			f.sampleErr = fmt.Errorf("no complete PVC usage sample")

			down := f.apply(4 * time.Minute)
			if down.Spec.Suspended || down.Annotations[appv1alpha1.AnnotationStorageFullSince] != "2026-11-30T12:00:00Z" {
				t.Fatalf("down inside the window: suspended=%v record=%v, want the run kept", down.Spec.Suspended, storageFullRecord(down))
			}
			if f.requeue != databaseDiskAutoscaleInterval {
				t.Fatalf("requeue = %s, want a full database's %s", f.requeue, databaseDiskAutoscaleInterval)
			}
			suspended := f.apply(storageFullConfirm)
			want := map[string]string{
				appv1alpha1.AnnotationStorageFullSuspended: "2026-11-30T12:05:00Z",
				appv1alpha1.AnnotationStorageFullGB:        "1",
			}
			if !suspended.Spec.Suspended || fmt.Sprint(storageFullRecord(suspended)) != fmt.Sprint(want) {
				t.Fatalf("down for the confirmation window: suspended=%v record=%v, want suspended with %v",
					suspended.Spec.Suspended, storageFullRecord(suspended), want)
			}
			events := f.events()
			if len(events) != 1 || !strings.Contains(events[0], "Warning StorageFullSuspended") ||
				!strings.Contains(events[0], "PostgreSQL could not start without WAL space on 1 GB for 5m0s") {
				t.Fatalf("events = %q, want one StorageFullSuspended warning naming the WAL space", events)
			}
		})
	}
}

// A database resumed while its PostgreSQL still cannot start, and still with
// no sample, is suspended again once the resume's window ends, as a sampled
// one is.
func TestAResumedDatabaseThatCannotStartIsSuspendedAgainWithoutASample(t *testing.T) {
	f := newStorageFullFixture(t, runningDatabase("free", 1))
	f.apply(0)
	f.clusterPhase(cnpgPhaseNotEnoughDiskSpace)
	f.sampleErr = fmt.Errorf("no complete PVC usage sample")
	f.apply(storageFullConfirm)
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
	if again := f.apply(resumedAt + storageFullResumeGrace); !again.Spec.Suspended ||
		again.Annotations[appv1alpha1.AnnotationStorageFullSuspended] != "2026-11-30T12:36:00Z" {
		t.Fatalf("still down after the grace window: suspended=%v record=%v, want suspended again",
			again.Spec.Suspended, storageFullRecord(again))
	}
}

func TestADatabaseThatNeverServedOrIsUpgradingIsNotSuspended(t *testing.T) {
	for name, edit := range map[string]func(*appv1alpha1.Database){
		"never served": func(db *appv1alpha1.Database) {
			db.Status.Provisioned, db.Status.Phase = false, appv1alpha1.DBPhaseProvisioning
		},
		"upgrading": func(db *appv1alpha1.Database) { db.Status.Phase = appv1alpha1.DBPhaseUpgrading },
		"pending major upgrade": func(db *appv1alpha1.Database) {
			db.Spec.Version = "17"
			db.Status.CurrentVersion = "16"
			db.Status.Phase = appv1alpha1.DBPhaseReady
		},
	} {
		t.Run(name, func(t *testing.T) {
			db := runningDatabase("basic-256mb", 10)
			db.Spec.DiskAutoscaling = true
			edit(db)
			f := newStorageFullFixture(t, db)
			f.usage = fullUsage(10)
			first := f.apply(0)
			got := f.apply(time.Hour)
			if got.Spec.Suspended {
				t.Fatal("suspended")
			}
			if name != "never served" {
				if first.Spec.StorageGB != 10 || got.Spec.StorageGB != 10 {
					t.Fatalf("storageGB mutated during %s: first=%d after=%d, want 10", name, first.Spec.StorageGB, got.Spec.StorageGB)
				}
				if f.samples != 0 {
					t.Fatalf("samples = %d during %s, want 0 (applyDiskUsage must short-circuit)", f.samples, name)
				}
			}
			if left := storageFullRecord(got); len(left) != 0 {
				t.Fatalf("storage-full annotations leaked during %s: %v", name, left)
			}
			// Direct confirmStorageFull guard (defense in depth even if called directly).
			live := f.get()
			if err := f.r.confirmStorageFull(context.Background(), &live, 10, "full"); err != nil {
				t.Fatalf("confirmStorageFull: %v", err)
			}
			if after := f.get(); len(storageFullRecord(after)) != 0 || after.Spec.Suspended {
				t.Fatalf("confirmStorageFull mutated database during %s: suspended=%v record=%v", name, after.Spec.Suspended, storageFullRecord(after))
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
