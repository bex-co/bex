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

package apps

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/snapshotticket"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type fakeSnapshotLister struct {
	objects []DiskSnapshotObject
	err     error
	prefix  string // captured, so a test can assert what was listed
}

func (f *fakeSnapshotLister) ListSnapshots(_ context.Context, prefix string) ([]DiskSnapshotObject, error) {
	f.prefix = prefix
	return f.objects, f.err
}

var snapshotSecret = []byte("disk-snapshot-signing-key")

func newSnapshotService(objects ...DiskSnapshotObject) (*Service, *fakeSnapshotLister, string) {
	app := diskEligibleApp("web")
	app.Labels[core.LabelTenant] = "tea-snap"
	lister := &fakeSnapshotLister{objects: objects}
	svc, _, _ := newDiskService(app)
	svc.DiskSnapshots = lister
	svc.SnapshotSecret = snapshotSecret
	view, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
	if err != nil {
		panic(err)
	}
	return svc, lister, view.ID
}

func snapshotObject(day int) DiskSnapshotObject {
	at := time.Date(2026, 8, day, 2, 0, 0, 0, time.UTC)
	return DiskSnapshotObject{
		Key:       "tea-snap/web/" + at.Format(time.RFC3339) + ".tar.gz.age",
		CreatedAt: at,
	}
}

func TestListDiskSnapshotsReturnsRendersShapeNewestFirst(t *testing.T) {
	svc, lister, diskID := newSnapshotService(snapshotObject(1), snapshotObject(3), snapshotObject(2))

	views, err := svc.ListDiskSnapshots(context.Background(), diskID)
	if err != nil {
		t.Fatalf("ListDiskSnapshots: %v", err)
	}
	if len(views) != 3 {
		t.Fatalf("got %d snapshots, want 3", len(views))
	}
	// Newest first — the one a caller almost always wants is the last taken.
	if !views[0].CreatedAt.After(views[1].CreatedAt) || !views[1].CreatedAt.After(views[2].CreatedAt) {
		t.Fatalf("snapshots are not newest-first: %v %v %v", views[0].CreatedAt, views[1].CreatedAt, views[2].CreatedAt)
	}
	if views[0].CreatedAt != time.Date(2026, 8, 3, 2, 0, 0, 0, time.UTC) {
		t.Fatalf("createdAt = %v, want the time encoded in the object name", views[0].CreatedAt)
	}
	if views[0].SnapshotKey == "" || views[0].InstanceID == "" {
		t.Fatalf("view = %+v, want Render's snapshotKey and instanceId populated", views[0])
	}
	// The listing must be scoped to this disk's own prefix.
	if lister.prefix != "tea-snap/web/" {
		t.Fatalf("listed prefix %q, want this disk's own", lister.prefix)
	}
}

// A stray object in the same prefix must never be offered as restorable.
func TestListDiskSnapshotsIgnoresNonSnapshotObjects(t *testing.T) {
	svc, _, diskID := newSnapshotService(
		snapshotObject(1),
		DiskSnapshotObject{Key: "tea-snap/web/README.txt", CreatedAt: time.Now()},
	)

	views, err := svc.ListDiskSnapshots(context.Background(), diskID)
	if err != nil {
		t.Fatalf("ListDiskSnapshots: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("got %d snapshots, want only the real one", len(views))
	}
}

func TestRestoreRequestsTheSnapshotOnTheSpec(t *testing.T) {
	svc, _, diskID := newSnapshotService(snapshotObject(1))
	views, err := svc.ListDiskSnapshots(context.Background(), diskID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	sink := &captureAuditSink{}
	svc.Audit = sink
	if _, err := svc.RestoreDiskSnapshot(context.Background(), diskID, views[0].SnapshotKey); err != nil {
		t.Fatalf("RestoreDiskSnapshot: %v", err)
	}
	// The audit row carries the restored disk: Render's disk_snapshot_restored
	// requires diskId (w2/064).
	if len(sink.events) != 1 || sink.events[0].Verb != core.AuditVerbRestoreDiskSnapshot || sink.events[0].DiskID != diskID {
		t.Fatalf("audit events = %+v, want one %s naming %s", sink.events, core.AuditVerbRestoreDiskSnapshot, diskID)
	}
	if got := sink.events[0].DiskSnapshotCreatedAt; got == nil || !got.Equal(views[0].CreatedAt) {
		t.Fatalf("snapshot creation timestamp = %v, want %s", got, views[0].CreatedAt)
	}
	stored := &appv1alpha1.App{}
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, stored); err != nil {
		t.Fatalf("get app: %v", err)
	}
	if stored.Spec.Disk.RestoreSnapshot != snapshotObject(1).Key {
		t.Fatalf("spec.disk.restoreSnapshot = %q, want the requested object", stored.Spec.Disk.RestoreSnapshot)
	}
	// Each request is stamped, so asking again for the same snapshot (or after
	// a failed restore) is a new request to the operator (w6/089).
	first := stored.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation]
	if first == "" {
		t.Fatal("restore request carries no requested-at stamp")
	}
	svc.Base.Clock = func() time.Time { return time.Now().Add(time.Minute) }
	legacy, err := snapshotticket.Mint(snapshotSecret, diskID, snapshotObject(1).Key, time.Time{}, svc.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RestoreDiskSnapshot(context.Background(), diskID, legacy); err != nil {
		t.Fatalf("second RestoreDiskSnapshot: %v", err)
	}
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, stored); err != nil {
		t.Fatalf("get app: %v", err)
	}
	if got := sink.events[1].DiskSnapshotCreatedAt; got == nil || !got.Equal(views[0].CreatedAt) {
		t.Fatalf("legacy snapshot creation timestamp = %v, want %s", got, views[0].CreatedAt)
	}
	if again := stored.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation]; again == first {
		t.Fatalf("a second request kept the first stamp %q", first)
	}
}

// Every rejection has to happen BEFORE the spec is touched: a bad key must not
// stop the service, because stopping it is the first step of a restore.
func TestRestoreRefusesBadKeysWithoutTouchingTheService(t *testing.T) {
	now := time.Now().UTC()
	expired, err := snapshotticket.Mint(snapshotSecret, "dsk-whatever", "tea-snap/web/old.tar.gz.age", time.Time{}, now.Add(-48*time.Hour))
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	foreign, err := snapshotticket.Mint(snapshotSecret, "dsk-someone-else", "tea-other/app/x.tar.gz.age", time.Time{}, now)
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	forged, err := snapshotticket.Mint([]byte("not-our-secret"), "dsk-1", "tea-snap/web/x.tar.gz.age", time.Time{}, now)
	if err != nil {
		t.Fatalf("mint: %v", err)
	}

	for name, key := range map[string]string{
		"expired": expired, "another disk": foreign, "forged": forged, "empty": "", "garbage": "nonsense",
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, diskID := newSnapshotService(snapshotObject(1))

			_, err := svc.RestoreDiskSnapshot(context.Background(), diskID, key)
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("RestoreDiskSnapshot(%s) = %v, want bad request", name, err)
			}
			stored := &appv1alpha1.App{}
			if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, stored); err != nil {
				t.Fatalf("get app: %v", err)
			}
			if stored.Spec.Disk.RestoreSnapshot != "" {
				t.Fatalf("a refused restore still requested %q", stored.Spec.Disk.RestoreSnapshot)
			}
		})
	}
}

// With no store configured the verbs must say so, not panic or pretend the disk
// has no snapshots (which would read as "nothing to restore").
func TestSnapshotVerbsReportUnavailableWithoutAStore(t *testing.T) {
	app := diskEligibleApp("web")
	svc, _, _ := newDiskService(app)
	view, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}

	if _, err := svc.ListDiskSnapshots(context.Background(), view.ID); !errors.Is(err, core.ErrUnavailable) {
		t.Fatalf("ListDiskSnapshots = %v, want unavailable", err)
	}
	if _, err := svc.RestoreDiskSnapshot(context.Background(), view.ID, "any"); !errors.Is(err, core.ErrUnavailable) {
		t.Fatalf("RestoreDiskSnapshot = %v, want unavailable", err)
	}
}

// An unwired snapshot store is not a failure — it is a deployment that never
// turned the feature on. It must reach clients as a MACHINE-READABLE code, not
// as prose: a dashboard matching on message text has to guess, and a message
// sanitized in transit degrades to "internal error", which tells a tenant their
// service is broken when nothing is. Observed on production 2026-08-24
// (w1/m87/t005).
func TestSnapshotVerbsReportNotConfiguredWithAStableCode(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	disk, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}
	// svc has no DiskSnapshots store wired — the production default today.

	_, listErr := svc.ListDiskSnapshots(context.Background(), disk.ID)
	_, restoreErr := svc.RestoreDiskSnapshot(context.Background(), disk.ID, "any-key")

	for name, err := range map[string]error{"list": listErr, "restore": restoreErr} {
		if err == nil {
			t.Fatalf("%s: expected an error with no store configured", name)
		}
		// 503-class, so every transport keeps the shared status mapping.
		if !errors.Is(err, core.ErrUnavailable) {
			t.Errorf("%s: want ErrUnavailable class, got %v", name, err)
		}
		// Public, so the GraphQL sanitizer keeps it instead of flattening it.
		if !core.IsPublicError(err) {
			t.Errorf("%s: error must be public or it is sanitized to \"internal error\": %v", name, err)
		}
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != DiskSnapshotsNotConfiguredCode {
			t.Errorf("%s: want code %s, got %v", name, DiskSnapshotsNotConfiguredCode, err)
		}
		if strings.Contains(err.Error(), "internal error") {
			t.Errorf("%s: message must not read as an internal failure: %q", name, err.Error())
		}
	}
}

// The not-configured answer must be the SAME on every surface, and it must
// survive each one's error handling. REST maps the ErrUnavailable class to 503;
// GraphQL puts Code into extensions but FLATTENS anything IsPublicError rejects
// into "internal error"; MCP carries the coded error through. All three read
// the one CodedError the verb returns, so this pins that both snapshot verbs
// produce it — not just the one that happened to be looked at (w1/m87/t007).
func TestSnapshotNotConfiguredIsOneAnswerForEverySurface(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	disk, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}
	_, listErr := svc.ListDiskSnapshots(context.Background(), disk.ID)
	_, restoreErr := svc.RestoreDiskSnapshot(context.Background(), disk.ID, "any-key")

	for name, e := range map[string]error{"list": listErr, "restore": restoreErr} {
		var coded *core.CodedError
		if !errors.As(e, &coded) || coded.Code != DiskSnapshotsNotConfiguredCode {
			t.Fatalf("%s: want a %s CodedError, got %v", name, DiskSnapshotsNotConfiguredCode, e)
		}
		if coded.Extensions()["code"] != DiskSnapshotsNotConfiguredCode {
			t.Errorf("%s: GraphQL extensions would not carry the code", name)
		}
		if !errors.Is(e, core.ErrUnavailable) {
			t.Errorf("%s: REST would not map this to 503", name)
		}
		if !core.IsPublicError(e) {
			t.Errorf("%s: GraphQL would sanitize this to \"internal error\"", name)
		}
		if strings.Contains(strings.ToLower(e.Error()), "internal") {
			t.Errorf("%s: message reads as an internal failure: %q", name, e.Error())
		}
	}
}

// A drifted or unconverged CR whose spec.disk is nil while the authoritative
// control-plane disk row still exists must not panic on RestoreDiskSnapshot.
func TestRestoreDiskSnapshotReconstructsNilSpecDisk(t *testing.T) {
	svc, _, diskID := newSnapshotService(snapshotObject(1))
	views, err := svc.ListDiskSnapshots(context.Background(), diskID)
	if err != nil || len(views) == 0 {
		t.Fatalf("ListDiskSnapshots: %v (%d)", err, len(views))
	}

	// Simulate CR drift: clear spec.disk while leaving the disks row intact.
	stored := &appv1alpha1.App{}
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, stored); err != nil {
		t.Fatalf("get app: %v", err)
	}
	stored.Spec.Disk = nil
	if err := svc.Client.Update(context.Background(), stored); err != nil {
		t.Fatalf("clear spec.disk: %v", err)
	}

	if _, err := svc.RestoreDiskSnapshot(context.Background(), diskID, views[0].SnapshotKey); err != nil {
		t.Fatalf("RestoreDiskSnapshot with nil spec.disk: %v", err)
	}
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, stored); err != nil {
		t.Fatalf("get app after restore: %v", err)
	}
	if stored.Spec.Disk == nil {
		t.Fatal("spec.disk stayed nil after RestoreDiskSnapshot")
	}
	if stored.Spec.Disk.Name != "data" || stored.Spec.Disk.MountPath != "/var/data" || stored.Spec.Disk.SizeGB != 10 {
		t.Fatalf("reconstructed spec.disk = %+v, want data /var/data 10GB", stored.Spec.Disk)
	}
	if stored.Spec.Disk.RestoreSnapshot != snapshotObject(1).Key {
		t.Fatalf("spec.disk.restoreSnapshot = %q, want %q", stored.Spec.Disk.RestoreSnapshot, snapshotObject(1).Key)
	}
}

// Renaming, remounting, or growing a disk while a snapshot restore intent is
// recorded on App.Spec.Disk must preserve RestoreSnapshot and its requested-at
// annotation so an active restore is never cancelled (w35/m824).
func TestUpdateDiskPreservesRestoreSnapshot(t *testing.T) {
	svc, _, diskID := newSnapshotService(snapshotObject(1))
	views, err := svc.ListDiskSnapshots(context.Background(), diskID)
	if err != nil || len(views) == 0 {
		t.Fatalf("ListDiskSnapshots: %v (%d)", err, len(views))
	}
	if _, err := svc.RestoreDiskSnapshot(context.Background(), diskID, views[0].SnapshotKey); err != nil {
		t.Fatalf("RestoreDiskSnapshot: %v", err)
	}

	readApp := func() *appv1alpha1.App {
		t.Helper()
		var stored appv1alpha1.App
		if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &stored); err != nil {
			t.Fatalf("get app: %v", err)
		}
		return &stored
	}
	before := readApp()
	wantKey := snapshotObject(1).Key
	wantStamp := before.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation]
	if before.Spec.Disk.RestoreSnapshot != wantKey || wantStamp == "" {
		t.Fatalf("restore precondition failed: disk=%+v stamp=%q", before.Spec.Disk, wantStamp)
	}

	for _, tc := range []struct {
		label     string
		name      *string
		mountPath *string
		sizeGB    *int32
		wantName  string
		wantPath  string
		wantSize  int32
	}{
		{"rename", ptr.To("data-renamed"), nil, nil, "data-renamed", "/var/data", 10},
		{"remount", nil, ptr.To("/var/data-2"), nil, "data-renamed", "/var/data-2", 10},
		{"grow", nil, nil, ptr.To(int32(25)), "data-renamed", "/var/data-2", 25},
	} {
		if _, err := svc.UpdateDisk(context.Background(), diskID, tc.name, tc.mountPath, tc.sizeGB); err != nil {
			t.Fatalf("UpdateDisk(%s): %v", tc.label, err)
		}
		after := readApp()
		if after.Spec.Disk == nil || after.Spec.Disk.Name != tc.wantName || after.Spec.Disk.MountPath != tc.wantPath || after.Spec.Disk.SizeGB != tc.wantSize {
			t.Fatalf("after %s: spec.disk = %+v, want %s %s %dGB", tc.label, after.Spec.Disk, tc.wantName, tc.wantPath, tc.wantSize)
		}
		if after.Spec.Disk.RestoreSnapshot != wantKey {
			t.Fatalf("after %s: spec.disk.restoreSnapshot = %q, want %q preserved", tc.label, after.Spec.Disk.RestoreSnapshot, wantKey)
		}
		if after.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation] != wantStamp {
			t.Fatalf("after %s: DiskRestoreRequestedAtAnnotation = %q, want %q preserved", tc.label, after.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation], wantStamp)
		}
	}
}
