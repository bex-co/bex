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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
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
	if _, err := svc.RestoreDiskSnapshot(context.Background(), diskID, views[0].SnapshotKey, ""); err != nil {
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
	// Calling again while the first restore is still pending must be rejected
	// with 409 DISK_RESTORE_IN_PROGRESS without touching the CR (w35/m826).
	svc.Base.Clock = func() time.Time { return time.Now().Add(time.Minute) }
	if _, err := svc.RestoreDiskSnapshot(context.Background(), diskID, views[0].SnapshotKey, ""); !isDiskRestoreInProgress(err) {
		t.Fatalf("concurrent RestoreDiskSnapshot = %v, want %s", err, DiskRestoreInProgressCode)
	}
	// Once the operator records the first restore completed, asking again for
	// the same snapshot (even with a legacy ticket lacking SnapshotCreatedAt)
	// is allowed and gets a fresh requested-at stamp.
	metav1.SetMetaDataAnnotation(&stored.ObjectMeta, appv1alpha1.DiskRestoredAnnotation,
		appv1alpha1.DiskRestoreRequestKey(stored.Spec.Disk.RestoreSnapshot, first))
	if err := svc.Client.Update(context.Background(), stored); err != nil {
		t.Fatalf("mark first restore completed: %v", err)
	}
	legacy, err := snapshotticket.Mint(snapshotSecret, diskID, snapshotObject(1).Key, time.Time{}, svc.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RestoreDiskSnapshot(context.Background(), diskID, legacy, ""); err != nil {
		t.Fatalf("second RestoreDiskSnapshot after completion: %v", err)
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

			_, err := svc.RestoreDiskSnapshot(context.Background(), diskID, key, "")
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
	if _, err := svc.RestoreDiskSnapshot(context.Background(), view.ID, "any", ""); !errors.Is(err, core.ErrUnavailable) {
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
	_, restoreErr := svc.RestoreDiskSnapshot(context.Background(), disk.ID, "any-key", "")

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
	_, restoreErr := svc.RestoreDiskSnapshot(context.Background(), disk.ID, "any-key", "")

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

	if _, err := svc.RestoreDiskSnapshot(context.Background(), diskID, views[0].SnapshotKey, ""); err != nil {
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
	if _, err := svc.RestoreDiskSnapshot(context.Background(), diskID, views[0].SnapshotKey, ""); err != nil {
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

func isDiskRestoreInProgress(err error) bool {
	var coded *core.CodedError
	return errors.Is(err, core.ErrConflict) && errors.As(err, &coded) && coded.Code == DiskRestoreInProgressCode
}

func TestRestoreDiskSnapshotConcurrentGuardAndFailedRetry(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	readApp := func(svc *Service) *appv1alpha1.App {
		t.Helper()
		var stored appv1alpha1.App
		if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &stored); err != nil {
			t.Fatalf("get app: %v", err)
		}
		return &stored
	}

	t.Run("rejects pending and running restores with 409 DISK_RESTORE_IN_PROGRESS without mutating CR", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			reason string
		}{
			{"pending intent before operator reconciles", ""},
			{"operator DiskRestorePending condition", appv1alpha1.DiskReasonRestorePending},
			{"operator DiskRestoreRunning condition", appv1alpha1.DiskReasonRestoreRunning},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc, _, diskID := newSnapshotService(snapshotObject(1), snapshotObject(2))
				svc.Base.Clock = func() time.Time { return now }
				views, err := svc.ListDiskSnapshots(ctx, diskID)
				if err != nil || len(views) != 2 {
					t.Fatalf("ListDiskSnapshots: %v (%d)", err, len(views))
				}
				if _, err := svc.RestoreDiskSnapshot(ctx, diskID, views[0].SnapshotKey, ""); err != nil {
					t.Fatalf("first RestoreDiskSnapshot: %v", err)
				}
				if tc.reason != "" {
					stored := readApp(svc)
					stored.Status.Conditions = []metav1.Condition{{
						Type:               appv1alpha1.ConditionDiskReady,
						Status:             metav1.ConditionFalse,
						Reason:             tc.reason,
						LastTransitionTime: metav1.NewTime(now.Add(5 * time.Second)),
					}}
					if err := svc.Client.Update(ctx, stored); err != nil {
						t.Fatalf("update status: %v", err)
					}
				}
				before := readApp(svc)
				svc.Base.Clock = func() time.Time { return now.Add(time.Minute) }

				// Direct service call
				if _, err := svc.RestoreDiskSnapshot(ctx, diskID, views[1].SnapshotKey, ""); !isDiskRestoreInProgress(err) {
					t.Fatalf("RestoreDiskSnapshot = %v, want 409 %s", err, DiskRestoreInProgressCode)
				}

				// REST
				mux := diskRESTMux(t, svc)
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, "/v1/disks/"+diskID+"/snapshots/restore",
					strings.NewReader(fmt.Sprintf(`{"snapshotKey":%q}`, views[1].SnapshotKey)))
				mux.ServeHTTP(rec, req)
				if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), DiskRestoreInProgressCode) {
					t.Fatalf("REST = %d %s, want 409 %s", rec.Code, rec.Body.String(), DiskRestoreInProgressCode)
				}

				// GraphQL
				schema := mustSchema(t, svc)
				res := graphql.Do(graphql.Params{
					Schema:        schema,
					Context:       ctx,
					RequestString: fmt.Sprintf(`mutation { restoreDiskSnapshot(id: %q, snapshotKey: %q) { id } }`, diskID, views[1].SnapshotKey),
				})
				if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != DiskRestoreInProgressCode {
					t.Fatalf("GraphQL errors = %+v, want code %s", res.Errors, DiskRestoreInProgressCode)
				}

				// MCP
				session := connectDiskMCP(t, svc)
				mcpRes, callErr := session.CallTool(ctx, &mcp.CallToolParams{
					Name:      "restore_disk_snapshot",
					Arguments: map[string]any{"diskId": diskID, "snapshotKey": views[1].SnapshotKey},
				})
				if callErr != nil || !mcpRes.IsError || !strings.Contains(mcpText(t, mcpRes), DiskRestoreInProgressCode) {
					t.Fatalf("MCP restore = %+v err=%v, want error containing %s", mcpRes, callErr, DiskRestoreInProgressCode)
				}

				// Zero CR mutation across all surfaces.
				after := readApp(svc)
				if after.Spec.Disk.RestoreSnapshot != before.Spec.Disk.RestoreSnapshot ||
					after.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation] != before.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation] {
					t.Fatalf("refused concurrent restore mutated CR: before=%+v/%q after=%+v/%q",
						before.Spec.Disk, before.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation],
						after.Spec.Disk, after.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation])
				}
			})
		}
	})

	t.Run("allows retry after DiskRestoreFailed and then guards the new in-flight retry", func(t *testing.T) {
		svc, _, diskID := newSnapshotService(snapshotObject(1), snapshotObject(2))
		svc.Base.Clock = func() time.Time { return now }
		views, err := svc.ListDiskSnapshots(ctx, diskID)
		if err != nil {
			t.Fatalf("ListDiskSnapshots: %v", err)
		}
		if _, err := svc.RestoreDiskSnapshot(ctx, diskID, views[0].SnapshotKey, ""); err != nil {
			t.Fatalf("first restore: %v", err)
		}
		stored := readApp(svc)
		failedReq := appv1alpha1.DiskRestoreRequestKey(stored.Spec.Disk.RestoreSnapshot, stored.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation])
		metav1.SetMetaDataAnnotation(&stored.ObjectMeta, appv1alpha1.DiskRestoreFailedAnnotation, failedReq)
		if err := svc.Client.Update(ctx, stored); err != nil {
			t.Fatalf("update failed annotation: %v", err)
		}
		stored.Status.Conditions = []metav1.Condition{{
			Type:               appv1alpha1.ConditionDiskReady,
			Status:             metav1.ConditionFalse,
			Reason:             appv1alpha1.DiskReasonRestoreFailed,
			Message:            "restore failed",
			LastTransitionTime: metav1.NewTime(now.Add(30 * time.Second)),
		}}
		if err := svc.Client.Update(ctx, stored); err != nil {
			t.Fatalf("update status: %v", err)
		}

		// Retry with a different snapshot succeeds.
		svc.Base.Clock = func() time.Time { return now.Add(2 * time.Minute) }
		if _, err := svc.RestoreDiskSnapshot(ctx, diskID, views[1].SnapshotKey, ""); err != nil {
			t.Fatalf("retry after DiskRestoreFailed: %v", err)
		}
		retried := readApp(svc)
		if retried.Spec.Disk.RestoreSnapshot != snapshotObject(1).Key {
			t.Fatalf("RestoreSnapshot = %q, want %q", retried.Spec.Disk.RestoreSnapshot, snapshotObject(1).Key)
		}

		// Immediately calling again before operator clears the old condition must now conflict.
		svc.Base.Clock = func() time.Time { return now.Add(3 * time.Minute) }
		if _, err := svc.RestoreDiskSnapshot(ctx, diskID, views[0].SnapshotKey, ""); !isDiskRestoreInProgress(err) {
			t.Fatalf("concurrent call during retry = %v, want 409 %s", err, DiskRestoreInProgressCode)
		}
	})
}

func TestRestoreDiskSnapshotInstanceIDValidationAcrossSurfaces(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	setupWithPod := func(t *testing.T) (*Service, string, string, string, string) {
		t.Helper()
		svc, _, diskID := newSnapshotService(snapshotObject(1))
		svc.Base.Clock = func() time.Time { return now }
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "web-7c9f8b7b4c-abcde",
				Namespace: "default",
				Labels:    map[string]string{core.PodLabelApp: "web"},
			},
			Status: corev1.PodStatus{Phase: corev1.PodRunning},
		}
		if err := svc.Client.Create(ctx, pod); err != nil {
			t.Fatalf("create pod: %v", err)
		}
		views, err := svc.ListDiskSnapshots(ctx, diskID)
		if err != nil || len(views) == 0 {
			t.Fatalf("ListDiskSnapshots: %v", err)
		}
		liveInstanceID := ids.ServiceInstanceID(views[0].InstanceID, pod.Name)
		return svc, diskID, views[0].SnapshotKey, views[0].InstanceID, liveInstanceID
	}

	t.Run("accepts omitted, disk.AppID, and live pod instanceId across REST, GraphQL, and MCP", func(t *testing.T) {
		for _, surface := range []string{"rest", "graphql", "mcp"} {
			for _, idKind := range []string{"omitted", "appID", "liveInstance"} {
				t.Run(surface+"/"+idKind, func(t *testing.T) {
					svc, diskID, snapKey, appInstanceID, liveInstanceID := setupWithPod(t)
					instanceID := ""
					switch idKind {
					case "appID":
						instanceID = appInstanceID
					case "liveInstance":
						instanceID = liveInstanceID
					}

					switch surface {
					case "rest":
						body := fmt.Sprintf(`{"snapshotKey":%q}`, snapKey)
						if instanceID != "" {
							body = fmt.Sprintf(`{"snapshotKey":%q,"instanceId":%q}`, snapKey, instanceID)
						}
						rec := httptest.NewRecorder()
						req := httptest.NewRequest(http.MethodPost, "/v1/disks/"+diskID+"/snapshots/restore", strings.NewReader(body))
						diskRESTMux(t, svc).ServeHTTP(rec, req)
						if rec.Code != http.StatusOK {
							t.Fatalf("REST = %d %s, want 200", rec.Code, rec.Body.String())
						}
					case "graphql":
						query := fmt.Sprintf(`mutation { restoreDiskSnapshot(id: %q, snapshotKey: %q) { id } }`, diskID, snapKey)
						if instanceID != "" {
							query = fmt.Sprintf(`mutation { restoreDiskSnapshot(id: %q, snapshotKey: %q, instanceId: %q) { id } }`, diskID, snapKey, instanceID)
						}
						res := graphql.Do(graphql.Params{Schema: mustSchema(t, svc), Context: ctx, RequestString: query})
						if len(res.Errors) > 0 {
							t.Fatalf("GraphQL errors = %+v", res.Errors)
						}
					case "mcp":
						args := map[string]any{"diskId": diskID, "snapshotKey": snapKey}
						if instanceID != "" {
							args["instanceId"] = instanceID
						}
						mcpRes, err := connectDiskMCP(t, svc).CallTool(ctx, &mcp.CallToolParams{Name: "restore_disk_snapshot", Arguments: args})
						if err != nil || mcpRes.IsError {
							t.Fatalf("MCP restore = %+v err=%v", mcpRes, err)
						}
					}
				})
			}
		}
	})

	t.Run("rejects bogus or foreign instanceId with 400 and zero CR mutation across REST, GraphQL, and MCP", func(t *testing.T) {
		svc, diskID, snapKey, _, _ := setupWithPod(t)
		for _, badID := range []string{"srv-foreign", "web-zzzzz", "bogus-instance"} {
			// REST
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/disks/"+diskID+"/snapshots/restore",
				strings.NewReader(fmt.Sprintf(`{"snapshotKey":%q,"instanceId":%q}`, snapKey, badID)))
			diskRESTMux(t, svc).ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("REST(%q) = %d %s, want 400", badID, rec.Code, rec.Body.String())
			}

			// GraphQL
			res := graphql.Do(graphql.Params{
				Schema:        mustSchema(t, svc),
				Context:       ctx,
				RequestString: fmt.Sprintf(`mutation { restoreDiskSnapshot(id: %q, snapshotKey: %q, instanceId: %q) { id } }`, diskID, snapKey, badID),
			})
			if len(res.Errors) == 0 {
				t.Fatalf("GraphQL(%q) succeeded, want bad_request error", badID)
			}

			// MCP
			mcpRes, err := connectDiskMCP(t, svc).CallTool(ctx, &mcp.CallToolParams{
				Name:      "restore_disk_snapshot",
				Arguments: map[string]any{"diskId": diskID, "snapshotKey": snapKey, "instanceId": badID},
			})
			if err != nil || !mcpRes.IsError || !strings.Contains(mcpText(t, mcpRes), "instanceId") {
				t.Fatalf("MCP(%q) = %+v err=%v, want instanceId error", badID, mcpRes, err)
			}

			var stored appv1alpha1.App
			if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &stored); err != nil {
				t.Fatalf("get app: %v", err)
			}
			if stored.Spec.Disk.RestoreSnapshot != "" || stored.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation] != "" {
				t.Fatalf("bad instanceId %q mutated CR: spec=%+v annotations=%v", badID, stored.Spec.Disk, stored.Annotations)
			}
		}
	})
}

func TestMCPListDiskSnapshotsIncludesRestoreStatus(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	svc, _, diskID := newSnapshotService(snapshotObject(1))
	svc.Base.Clock = func() time.Time { return now }

	session := connectDiskMCP(t, svc)
	call := func() listSnapshotsResult {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_disk_snapshots",
			Arguments: map[string]any{"diskId": diskID},
		})
		if err != nil || res.IsError {
			t.Fatalf("list_disk_snapshots = %+v err=%v", res, err)
		}
		var out listSnapshotsResult
		if err := json.Unmarshal([]byte(mcpText(t, res)), &out); err != nil {
			t.Fatalf("unmarshal list_disk_snapshots: %v (%s)", err, mcpText(t, res))
		}
		return out
	}

	got := call()
	if got.Restore == nil || got.Restore.State != DiskRestoreStateIdle {
		t.Fatalf("idle restore = %+v, want state idle", got.Restore)
	}

	if _, err := svc.RestoreDiskSnapshot(ctx, diskID, got.Snapshots[0].SnapshotKey, ""); err != nil {
		t.Fatalf("RestoreDiskSnapshot: %v", err)
	}
	got = call()
	if got.Restore == nil || got.Restore.State != DiskRestoreStatePending || got.Restore.RequestedAt == nil {
		t.Fatalf("pending restore = %+v, want pending with requestedAt", got.Restore)
	}
}

func connectDiskMCP(t *testing.T, svc *Service) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "disk-snapshots-test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(context.Background(), serverT, nil); err != nil {
		t.Fatalf("mcp server connect: %v", err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "disk-snapshots-test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		t.Fatalf("mcp client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}
