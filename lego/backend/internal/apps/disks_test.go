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
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// diskApp is a store-managed, paid, single-instance service — the only shape
// that may carry a disk.
func diskEligibleApp(name string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: "default",
			Labels: map[string]string{
				store.LabelManagedBy: store.ManagedByValue,
				store.LabelAppID:     "srv-" + name,
				core.LabelTenant:     "tea-disks",
			},
		},
		Spec:   appv1alpha1.AppSpec{Image: name + ":v1", Replicas: 1, Tier: "starter"},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning},
	}
}

func newDiskService(app *appv1alpha1.App) (*Service, client.Client, *recordingStore) {
	st := &recordingStore{disks: map[string]store.Disk{}}
	svc, cl := newService(st, app)
	return svc, cl, st
}

func TestAddDiskWritesTheRowAndProjectsTheSpec(t *testing.T) {
	svc, cl, st := newDiskService(diskEligibleApp("web"))

	view, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 25)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}
	if view.SizeGB != 25 || view.MountPath != "/var/data" || view.ServiceID != "srv-web" {
		t.Fatalf("view = %+v, want the disk attached to srv-web at /var/data", view)
	}
	if len(st.disks) != 1 {
		t.Fatalf("store holds %d disks, want the one row that is the billing record", len(st.disks))
	}
	// The spec is what the operator acts on: without it the row would bill for
	// a volume that was never attached.
	spec := getApp(t, cl, "web").Spec.Disk
	if spec == nil || spec.MountPath != "/var/data" || spec.SizeGB != 25 {
		t.Fatalf("spec.disk = %+v, want the projected disk", spec)
	}
}

func TestAddDiskRefusesASecondDisk(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	if _, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10); err != nil {
		t.Fatalf("first AddDisk: %v", err)
	}

	_, err := svc.AddDisk(context.Background(), "web", "more", "/var/more", 10)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second AddDisk error = %v, want a conflict — a service may have at most one disk", err)
	}
}

// Each refusal mirrors a CRD-level CEL rule. They are asserted here too because
// an API that accepted them would write a billing row for a disk the API server
// then rejects, leaving the tenant charged for a volume that never existed.
func TestAddDiskRefusesIneligibleServices(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mutate  func(*appv1alpha1.App)
		wantMsg string
	}{
		{"cron job", func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeCronJob }, "cannot have a disk"},
		{"static site", func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeStaticSite }, "cannot have a disk"},
		{"free tier", func(a *appv1alpha1.App) { a.Spec.Tier = "free" }, "paid compute plan"},
		{"two instances", func(a *appv1alpha1.App) { a.Spec.Replicas = 2 }, "more than one instance"},
		{"autoscaling on", func(a *appv1alpha1.App) {
			a.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{Enabled: true, MaxReplicas: 3}
		}, "autoscaling"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := diskEligibleApp("web")
			tc.mutate(app)
			svc, _, st := newDiskService(app)

			_, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("AddDisk error = %v, want bad request", err)
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("error %q does not explain the refusal (%q)", err, tc.wantMsg)
			}
			if len(st.disks) != 0 {
				t.Fatal("a refused disk still wrote a billable row")
			}
		})
	}
}

func TestAddDiskRefusesReservedAndMalformedMountPaths(t *testing.T) {
	for _, tc := range []struct{ name, path, wantMsg string }{
		{"relative", "data", "absolute"},
		{"root", "/", "root directory"},
		{"trailing slash", "/var/data/", "root directory"},
		{"build output", "/opt/render/project/src", "reserved"},
		{"projected secrets", "/etc/secrets", "reserved"},
		// w9/090: the health-probe volume's mount; a disk there makes the
		// Deployment Invalid, which reaches the customer only as a platform error.
		{"health probe", "/bex-health", "reserved"},
		// w35/m824: non-canonical paths, colons, and control chars must not
		// bypass the reserved-mount or root guards or fail K8s pod admission.
		{"duplicate slash over reserved", "/etc//secrets", "reserved"},
		{"dot segment over reserved", "/etc/./secrets", "reserved"},
		{"parent traversal over reserved", "/data/../etc/secrets", "reserved"},
		{"parent traversal to root", "/bex-health/..", "root directory"},
		{"dot segment over health probe", "/bex-health/.", "reserved"},
		{"duplicate slash non-reserved", "/var//data", "canonical"},
		{"dot segment non-reserved", "/var/./data", "canonical"},
		{"parent traversal non-reserved", "/var/a/../data", "canonical"},
		{"colon in mount path", "/data:bad", "control characters"},
		{"newline in mount path", "/data\nfoo", "control characters"},
		{"null byte in mount path", "/data\x00foo", "control characters"},
		{"del char in mount path", "/data\x7ffoo", "control characters"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateDiskMountPath(tc.path); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("validateDiskMountPath(%q) = %v, want bad request containing %q", tc.path, err, tc.wantMsg)
			}
			svc, _, _ := newDiskService(diskEligibleApp("web"))
			_, err := svc.AddDisk(context.Background(), "web", "data", tc.path, 10)
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("AddDisk(%q) error = %v, want bad request", tc.path, err)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("error %q does not explain the refusal (%q)", err, tc.wantMsg)
			}
		})
	}
	// Subdirectories of reserved paths and valid canonical paths remain legal.
	for _, validPath := range []string{
		"/opt/render/project/src/uploads",
		"/etc/secrets/sub",
		"/var/data",
		"/var/.hidden",
		"/var/a..b",
	} {
		svc, _, _ := newDiskService(diskEligibleApp("web"))
		if _, err := svc.AddDisk(context.Background(), "web", "data", validPath, 10); err != nil {
			t.Fatalf("valid mount path %q refused: %v", validPath, err)
		}
	}

	// UpdateDisk, CreateApp (via REST POST /v1/services and validateCreateDisk),
	// and Blueprint validation must all apply the same canonical mount-path and
	// control-char guards.
	t.Run("UpdateDisk CreateApp and Blueprint reject non-canonical paths", func(t *testing.T) {
		svc, _, _ := newDiskService(diskEligibleApp("web"))
		disk, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("AddDisk: %v", err)
		}
		createSvc, _ := newService(nil)
		createMux := diskRESTMux(t, createSvc)
		for _, badPath := range []string{
			"/etc//secrets", "/etc/./secrets", "/data/../etc/secrets",
			"/bex-health/..", "/bex-health/.", "/data:bad", "/data\nfoo",
		} {
			if _, err := svc.UpdateDisk(context.Background(), disk.ID, nil, ptr.To(badPath), nil); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("UpdateDisk(%q) = %v, want ErrBadRequest", badPath, err)
			}
			if _, err := validateCreateDisk(appv1alpha1.TypeWebService, "starter", 1, false,
				&ServiceDiskView{Name: "data", MountPath: badPath, SizeGB: 10}, 0); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("validateCreateDisk(%q) = %v, want ErrBadRequest", badPath, err)
			}
			body, _ := json.Marshal(map[string]any{
				"name": "web-bad", "type": "web_service", "repo": "https://github.com/o/r",
				"serviceDetails": map[string]any{
					"plan": "starter",
					"disk": map[string]any{"name": "data", "mountPath": badPath, "sizeGB": 10},
				},
			})
			rec := httptest.NewRecorder()
			createMux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(string(body))))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("POST /v1/services with mountPath=%q => %d (%s), want 400", badPath, rec.Code, rec.Body.String())
			}
		}

		// Blueprint validation uses validateCreateDisk for render.yaml services.
		for _, badPath := range []string{"/etc//secrets", "/bex-health/..", "/data:bad"} {
			manifest := fmt.Sprintf("services:\n  - type: web\n    name: web\n    runtime: image\n    image:\n      url: nginx:1\n    plan: starter\n    disk:\n      name: data\n      mountPath: %q\n      sizeGB: 1\n", badPath)
			v, err := workspaceValidator(t).ValidateBlueprint(ownershipCtx(), connOwner, manifest, "")
			if err != nil {
				t.Fatalf("ValidateBlueprint(%q): %v", badPath, err)
			}
			if v.Valid {
				t.Errorf("ValidateBlueprint(%q) valid = true, want false", badPath)
			}
		}
	})

	t.Run("validateDiskName rejects control characters", func(t *testing.T) {
		for _, badName := range []string{"data\nfoo", "data\rfoo", "data\x00foo", "data\tfoo", "data\x7ffoo"} {
			if err := validateDiskName(badName); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "control characters") {
				t.Errorf("validateDiskName(%q) = %v, want ErrBadRequest naming control characters", badName, err)
			}
		}
		svc, _, _ := newDiskService(diskEligibleApp("web"))
		if _, err := svc.AddDisk(context.Background(), "web", "data\nfoo", "/var/data", 10); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("AddDisk with control char in name = %v, want ErrBadRequest", err)
		}
	})
}

// TestAddDiskMountPathLengthBoundary pins the length half of the
// client/server mount-path agreement (dashboard's diskMountPathError mirrors
// it): 255 bytes are allowed, 256 refused, and the cap counts bytes, not
// characters, so a short-looking multibyte path can still refuse.
func TestAddDiskMountPathLengthBoundary(t *testing.T) {
	at255 := "/" + strings.Repeat("a", 254)
	if len(at255) != 255 {
		t.Fatalf("fixture is %d bytes, want 255", len(at255))
	}
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	if _, err := svc.AddDisk(context.Background(), "web", "data", at255, 10); err != nil {
		t.Fatalf("255-byte mount path refused: %v", err)
	}
	over := "/" + strings.Repeat("b", 255)
	multibyte := "/" + strings.Repeat("é", 128) // 1 + 2*128 = 257 bytes
	for _, tc := range []struct{ name, path string }{
		{"256 ascii bytes", over},
		{"129 characters but 257 bytes", multibyte},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, st := newDiskService(diskEligibleApp("web"))
			_, err := svc.AddDisk(context.Background(), "web", "data", tc.path, 10)
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("AddDisk(%d bytes) error = %v, want bad request", len(tc.path), err)
			}
			if err == nil || !strings.Contains(err.Error(), "at most 255") {
				t.Fatalf("error %q does not name the 255 cap", err)
			}
			if len(st.disks) != 0 {
				t.Fatal("a refused disk still wrote a billable row")
			}
		})
	}
}

func TestUpdateDiskGrowsButNeverShrinks(t *testing.T) {
	svc, cl, _ := newDiskService(diskEligibleApp("web"))
	created, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}

	grown, err := svc.UpdateDisk(context.Background(), created.ID, nil, nil, ptr.To(int32(50)))
	if err != nil {
		t.Fatalf("grow: %v", err)
	}
	if grown.SizeGB != 50 {
		t.Fatalf("sizeGB = %d, want 50", grown.SizeGB)
	}
	if got := getApp(t, cl, "web").Spec.Disk; got == nil || got.SizeGB != 50 {
		t.Fatalf("spec.disk = %+v, want the grow projected so the operator expands the volume", got)
	}

	_, err = svc.UpdateDisk(context.Background(), created.ID, nil, nil, ptr.To(int32(20)))
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("shrink error = %v, want bad request — shrinking destroys the filesystem", err)
	}
	if got := getApp(t, cl, "web").Spec.Disk; got.SizeGB != 50 {
		t.Fatalf("a refused shrink still changed spec.disk to %dGB", got.SizeGB)
	}
}

// TestDiskVerbsRecordRendersDiskDetails pins w3/m317: each disk verb's audit
// row carries what Render's Disk Created {diskId, sizeGB}, Disk Updated
// {diskId, fromSizeGB, toSizeGB} and Disk Deleted {diskId} require, and a
// refused resize records nothing.
func TestDiskVerbsRecordRendersDiskDetails(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	sink := &captureAuditSink{}
	svc.Audit = sink
	ctx := context.Background()
	created, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}
	if _, err := svc.UpdateDisk(ctx, created.ID, nil, nil, ptr.To(int32(50))); err != nil {
		t.Fatalf("grow: %v", err)
	}
	if _, err := svc.UpdateDisk(ctx, created.ID, nil, nil, ptr.To(int32(20))); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("shrink error = %v, want bad request", err)
	}
	if _, err := svc.DeleteDisk(ctx, created.ID); err != nil {
		t.Fatalf("DeleteDisk: %v", err)
	}

	var got []string
	for _, ev := range sink.events {
		if ev.Outcome == core.AuditAllowed {
			got = append(got, fmt.Sprintf("%s %s %v→%v", ev.Verb, ev.DiskID, ptrValue(ev.DiskSizeFromGB), ptrValue(ev.DiskSizeGB)))
		}
	}
	want := []string{
		core.AuditVerbAddDisk + " " + created.ID + " <nil>→10",
		core.AuditVerbUpdateDisk + " " + created.ID + " 10→50",
		core.AuditVerbDeleteDisk + " " + created.ID + " <nil>→<nil>",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("disk audit rows = %q, want %q", got, want)
	}
}

func TestDeleteDiskDetachesAndStopsBilling(t *testing.T) {
	svc, cl, st := newDiskService(diskEligibleApp("web"))
	created, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}

	if _, err := svc.DeleteDisk(context.Background(), created.ID); err != nil {
		t.Fatalf("DeleteDisk: %v", err)
	}
	// Clearing the spec is what releases the volume; closing the row is what
	// stops the meter. Both must happen or the tenant keeps paying.
	if got := getApp(t, cl, "web").Spec.Disk; got != nil {
		t.Fatalf("spec.disk = %+v, want nil after delete", got)
	}
	if st.disks[created.ID].DeletedAt == nil {
		t.Fatal("the disk row is still open; the meter would keep billing a deleted volume")
	}
	if _, err := svc.GetDisk(context.Background(), created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("GetDisk after delete = %v, want not found", err)
	}
}

// A delete the dunning gate refuses closes no disk row and detaches nothing.
func TestARefusedDiskDeleteKeepsTheDisk(t *testing.T) {
	svc, cl, st := newDiskService(diskEligibleApp("web"))
	created, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}
	svc.Billing = &enforcingBillingGate{enforced: "tea-disks"}
	if _, err := svc.DeleteDisk(context.Background(), created.ID); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("DeleteDisk under enforcement = %v, want BILLING_ENFORCED", err)
	}
	if st.disks[created.ID].DeletedAt != nil {
		t.Error("the refused delete closed the disk row")
	}
	if getApp(t, cl, "web").Spec.Disk == nil {
		t.Error("the refused delete detached the disk")
	}
}

func TestServiceViewCarriesTheDisk(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	if _, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10); err != nil {
		t.Fatalf("AddDisk: %v", err)
	}

	view, err := svc.Get(context.Background(), "web")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if view.Disk == nil || view.Disk.MountPath != "/var/data" || view.Disk.SizeGB != 10 {
		t.Fatalf("service view disk = %+v, want the attached disk", view.Disk)
	}
}

// Render's schema nests the attached disk inside serviceDetails (its
// `serviceDisk`), so a Render client reads serviceDetails.disk. bex exposed it
// only on the GraphQL sibling view until the w1/m86 parity audit: REST and MCP
// both render through renderService, which knew nothing about disks, so every
// Render-shaped client saw a diskless service no matter what was attached.
func TestRenderedServiceDetailsCarryTheDisk(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	if _, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10); err != nil {
		t.Fatalf("AddDisk: %v", err)
	}
	view, err := svc.Get(context.Background(), "web")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	details := toRenderService(view).ServiceDetails
	disk, ok := details["disk"].(map[string]any)
	if !ok {
		t.Fatalf("serviceDetails.disk absent; a Render client reads it there. got keys %v", details)
	}
	if disk["mountPath"] != "/var/data" || disk["sizeGB"] != int32(10) || disk["name"] != "data" {
		t.Errorf("serviceDetails.disk = %+v, want the attached disk's three Render fields", disk)
	}
}

// A diskless service must OMIT the key rather than carry a null or a zero
// disk — every other optional serviceDetails field behaves that way, and a
// present-but-empty disk would read as "there is one, sized 0".
func TestRenderedServiceDetailsOmitDiskWhenThereIsNone(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	view, err := svc.Get(context.Background(), "web")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if _, present := toRenderService(view).ServiceDetails["disk"]; present {
		t.Error("serviceDetails.disk present on a diskless service")
	}
}

// --- w1/m88: Render REST parity ---

func diskRESTMux(t *testing.T, svc *Service) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	return mux
}

func listDisksREST(t *testing.T, mux *http.ServeMux, query string) []DiskView {
	t.Helper()
	rec := httptest.NewRecorder()
	// The workspace-wide branch (no serviceId, or several) reads the caller's
	// workspace, so the request has to carry the one the fixture App belongs to
	// — otherwise it lists a different tenant's disks, which is correctly none.
	req := httptest.NewRequest("GET", "/v1/disks?"+query, nil)
	req = req.WithContext(core.WithWorkspace(req.Context(), "tea-disks"))
	validated(t, mux).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/disks?%s => 200, got %d: %s", query, rec.Code, rec.Body)
	}
	var out []struct {
		Disk DiskView `json:"disk"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode list: %v (%s)", err, rec.Body)
	}
	disks := make([]DiskView, 0, len(out))
	for _, row := range out {
		disks = append(disks, row.Disk)
	}
	return disks
}

// Render documents diskId, name and two time windows on list-disks, and the
// pinned spec declares them — so before w1/m88 they passed the OpenAPI gate and
// were then silently dropped, handing the caller an UNFILTERED list with no
// error and no way to tell. A wrong answer delivered confidently is worse than
// a refusal; these assertions fail the moment a filter stops filtering.
func TestListDisksHonorsRendersDocumentedFilters(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	disk, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}
	mux := diskRESTMux(t, svc)

	if got := listDisksREST(t, mux, "serviceId=srv-web"); len(got) != 1 {
		t.Fatalf("service-scoped list => 1 disk, got %d", len(got))
	}
	// A filter that matches keeps the disk; one that does not must exclude it.
	for _, tc := range []struct {
		query string
		want  int
	}{
		{"serviceId=srv-web&diskId=" + disk.ID, 1},
		{"serviceId=srv-web&diskId=dsk-nope", 0},
		{"serviceId=srv-web&name=data", 1},
		{"serviceId=srv-web&name=other", 0},
		{"serviceId=srv-web", 1},
		{"serviceId=srv-web&createdBefore=2000-01-01T00:00:00Z", 0},
		{"serviceId=srv-web&createdAfter=2000-01-01T00:00:00Z", 1},
		{"serviceId=srv-web&updatedBefore=2000-01-01T00:00:00Z", 0},
	} {
		if got := listDisksREST(t, mux, tc.query); len(got) != tc.want {
			t.Errorf("?%s => %d disks, want %d", tc.query, len(got), tc.want)
		}
	}
}

// Render types serviceId as an ARRAY. Reading only the first value silently
// narrows a two-service query to one service's disks.
func TestListDisksUnionsRepeatedServiceID(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	if _, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10); err != nil {
		t.Fatalf("AddDisk: %v", err)
	}
	mux := diskRESTMux(t, svc)

	// The real service plus one that does not exist: the union must still
	// return the real one rather than resolving only the first value.
	if got := listDisksREST(t, mux, "serviceId=srv-nope&serviceId=srv-web"); len(got) != 1 {
		t.Errorf("repeated serviceId => 1 disk, got %d (only the first value was honored?)", len(got))
	}
}

// Render's create bodies carry serviceDetails.disk. Because Render-matched
// routes decode strictly, the field's absence was not "ignored" — it was a 400
// on `unknown field "disk"`, so a Render client could not create a
// disk-bearing service at all.
func TestCreateServiceAcceptsRendersServiceDetailsDisk(t *testing.T) {
	svc, _ := newService(nil)
	mux := diskRESTMux(t, svc)

	body := `{"name":"web","type":"web_service","repo":"https://github.com/o/r","serviceDetails":{"runtime":"docker","plan":"starter","disk":{"name":"data","mountPath":"/var/data","sizeGB":25}}}`
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create with serviceDetails.disk => 201, got %d: %s", rec.Code, rec.Body)
	}

	var out struct {
		Service struct {
			ServiceDetails struct {
				Disk *ServiceDiskView `json:"disk"`
			} `json:"serviceDetails"`
		} `json:"service"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode create: %v (%s)", err, rec.Body)
	}
	got := out.Service.ServiceDetails.Disk
	if got == nil || got.MountPath != "/var/data" || got.SizeGB != 25 {
		t.Fatalf("created service's disk = %+v, want the declared disk", got)
	}
}

// Render's serviceDisk requires only name + mountPath at create — sizeGB is
// optional there ("Defaults to 1"), while the standalone POST /v1/disks requires
// it. That asymmetry is Render's; bex reproduces it rather than smoothing it
// out, so the create path must fill the default instead of refusing.
func TestCreateServiceDiskDefaultsSizeWhenOmitted(t *testing.T) {
	svc, _ := newService(nil)
	mux := diskRESTMux(t, svc)

	body := `{"name":"web","type":"web_service","repo":"https://github.com/o/r","serviceDetails":{"runtime":"docker","plan":"starter","disk":{"name":"data","mountPath":"/var/data"}}}`
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create with sizeGB omitted => 201, got %d: %s", rec.Code, rec.Body)
	}
	var out struct {
		Service struct {
			ServiceDetails struct {
				Disk *ServiceDiskView `json:"disk"`
			} `json:"serviceDetails"`
		} `json:"service"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Service.ServiceDetails.Disk == nil || out.Service.ServiceDetails.Disk.SizeGB != 1 {
		t.Fatalf("omitted sizeGB => Render's documented 1 GB, got %+v", out.Service.ServiceDetails.Disk)
	}
}

// Render's disks start at 1 GB and its own templates declare `sizeGB: 1` and
// `sizeGB: 5`. Hetzner's smallest volume is 10 GB, so a 1-9 GB disk sits on a
// 10 GB volume, but bex absorbs that: the disk row (the billing record), the
// projected spec and every read-back carry the size the user asked for
// (w8/215, reversing w1/078's 10 GB floor).
func TestSubTenGBDisksKeepTheRequestedSize(t *testing.T) {
	for _, size := range []int32{1, 5, 9} {
		svc, cl, st := newDiskService(diskEligibleApp("web"))
		view, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", size)
		if err != nil {
			t.Fatalf("sizeGB=%d refused: %v", size, err)
		}
		if view.SizeGB != size || st.disks[view.ID].SizeGB != size {
			t.Fatalf("sizeGB=%d: view %d, billed row %d; both must be the requested size", size, view.SizeGB, st.disks[view.ID].SizeGB)
		}
		if spec := getApp(t, cl, "web").Spec.Disk; spec == nil || spec.SizeGB != size {
			t.Fatalf("sizeGB=%d: spec.disk = %+v, want the requested size (the operator never rounds it)", size, spec)
		}
		got, err := svc.GetDisk(context.Background(), view.ID)
		if err != nil || got.SizeGB != size {
			t.Fatalf("sizeGB=%d: GetDisk = %+v, %v", size, got, err)
		}
		if service, err := svc.Get(context.Background(), "web"); err != nil || service.Disk == nil || service.Disk.SizeGB != size {
			t.Fatalf("sizeGB=%d: service view disk = %+v, %v", size, service.Disk, err)
		}
	}

	// Zero and negative sizes stay refused on update; zero only defaults on create.
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	disk, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []int32{0, -1} {
		if _, err := svc.UpdateDisk(context.Background(), disk.ID, nil, nil, ptr.To(bad)); !errors.Is(err, core.ErrBadRequest) ||
			!strings.Contains(err.Error(), "at least 1") {
			t.Errorf("UpdateDisk(sizeGB=%d) = %v, want the 1 GB minimum", bad, err)
		}
	}
}

// Grow-only holds below the provider floor too: 1 → 5 is a grow (the 10 GB
// volume already holds it, and the meter now bills 5), 5 → 1 is a shrink.
func TestSmallDiskGrowsButNeverShrinks(t *testing.T) {
	svc, cl, st := newDiskService(diskEligibleApp("web"))
	disk, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 1)
	if err != nil {
		t.Fatal(err)
	}
	grown, err := svc.UpdateDisk(context.Background(), disk.ID, nil, nil, ptr.To(int32(5)))
	if err != nil || grown.SizeGB != 5 || st.disks[disk.ID].SizeGB != 5 {
		t.Fatalf("grow 1→5 = %+v, %v (row %d)", grown, err, st.disks[disk.ID].SizeGB)
	}
	if spec := getApp(t, cl, "web").Spec.Disk; spec.SizeGB != 5 {
		t.Fatalf("spec.disk.sizeGB = %d, want 5", spec.SizeGB)
	}
	if _, err := svc.UpdateDisk(context.Background(), disk.ID, nil, nil, ptr.To(int32(1))); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("shrink 5→1 = %v, want bad request", err)
	}
	// A metadata edit leaves the small size alone.
	mountPath := "/var/data2"
	if updated, err := svc.UpdateDisk(context.Background(), disk.ID, nil, &mountPath, nil); err != nil || updated.SizeGB != 5 {
		t.Fatalf("metadata edit = %+v, %v; want sizeGB 5 kept", updated, err)
	}
}

// REST: Render's POST /v1/disks and service create both take sizeGB 1, and
// every read-back reports 1.
func TestRESTAcceptsAOneGBDisk(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	mux := diskRESTMux(t, svc)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/disks",
		strings.NewReader(`{"serviceId":"web","name":"data","mountPath":"/var/data","sizeGB":1}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/disks sizeGB 1 => %d: %s", rec.Code, rec.Body)
	}
	var created DiskView
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.SizeGB != 1 {
		t.Fatalf("created = %+v, %v; want sizeGB 1", created, err)
	}
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/disks/"+created.ID, nil))
	var read DiskView
	if err := json.Unmarshal(rec.Body.Bytes(), &read); rec.Code != http.StatusOK || err != nil || read.SizeGB != 1 {
		t.Fatalf("GET /v1/disks/%s => %d %s", created.ID, rec.Code, rec.Body)
	}
	if got := listDisksREST(t, mux, "serviceId=web"); len(got) != 1 || got[0].SizeGB != 1 {
		t.Fatalf("list = %+v, want the 1 GB disk", got)
	}

	creator, _ := newService(nil)
	rec = httptest.NewRecorder()
	diskRESTMux(t, creator).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(
		`{"name":"web","type":"web_service","repo":"https://github.com/o/r","serviceDetails":{"runtime":"docker","plan":"starter","disk":{"name":"data","mountPath":"/var/data","sizeGB":1}}}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("service create with a 1 GB disk => %d: %s", rec.Code, rec.Body)
	}
	var out struct {
		Service struct {
			ServiceDetails struct {
				Disk *ServiceDiskView `json:"disk"`
			} `json:"serviceDetails"`
		} `json:"service"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Service.ServiceDetails.Disk == nil ||
		out.Service.ServiceDetails.Disk.SizeGB != 1 {
		t.Fatalf("created service disk = %+v, %v; want sizeGB 1", out.Service.ServiceDetails.Disk, err)
	}
}

// GraphQL: addDisk at 1 GB and a grow to 5 GB read back as asked.
func TestGraphQLAcceptsAOneGBDisk(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	schema := mustSchema(t, svc)
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { addDisk(serviceId: "web", name: "data", mountPath: "/var/data", sizeGB: 1) { id sizeGB } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("addDisk sizeGB 1: %v", res.Errors)
	}
	added := res.Data.(map[string]any)["addDisk"].(map[string]any)
	if added["sizeGB"] != 1 {
		t.Fatalf("addDisk.sizeGB = %v, want 1", added["sizeGB"])
	}
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { updateDisk(id: "` + added["id"].(string) + `", sizeGB: 5) { sizeGB } }`})
	if len(res.Errors) > 0 || res.Data.(map[string]any)["updateDisk"].(map[string]any)["sizeGB"] != 5 {
		t.Fatalf("updateDisk sizeGB 5 = %+v", res)
	}
}

// MCP: add_disk at 1 GB and update_disk to 5 GB read back as asked.
func TestMCPAcceptsAOneGBDisk(t *testing.T) {
	svc, _, _ := newDiskService(diskEligibleApp("web"))
	session := displayNameMCPSession(t, svc)
	call := func(name string, args map[string]any) DiskView {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s: err=%v result=%+v", name, err, res)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out DiskView
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	added := call("add_disk", map[string]any{"serviceId": "web", "name": "data", "mountPath": "/var/data", "sizeGB": 1})
	if added.SizeGB != 1 {
		t.Fatalf("add_disk sizeGB = %d, want 1", added.SizeGB)
	}
	if got := call("get_disk", map[string]any{"diskId": added.ID}); got.SizeGB != 1 {
		t.Fatalf("get_disk sizeGB = %d, want 1", got.SizeGB)
	}
	if grown := call("update_disk", map[string]any{"diskId": added.ID, "sizeGB": 5}); grown.SizeGB != 5 {
		t.Fatalf("update_disk sizeGB = %d, want 5", grown.SizeGB)
	}
}

// With the control-plane store, serviceDetails.disk carries the disk's dsk-
// id from its row, as Render's serviceDisk does (w3/053).
func TestServiceDetailsDiskCarriesItsID(t *testing.T) {
	st := &recordingStore{}
	svc, _ := newService(st)
	mux := diskRESTMux(t, svc)
	body := `{"name":"web","type":"web_service","repo":"https://github.com/o/r","serviceDetails":{"runtime":"docker","plan":"starter","disk":{"name":"data","mountPath":"/var/data","sizeGB":25}}}`
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create => %d: %s", rec.Code, rec.Body)
	}
	var created struct {
		Service struct {
			ID      string `json:"id"`
			OwnerID string `json:"ownerId"`
		} `json:"service"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Service.ID == "" {
		t.Fatalf("create body: %v %s", err, rec.Body)
	}
	diskID := ids.New(ids.Disk)
	st.disks = map[string]store.Disk{diskID: {ID: diskID, TenantID: created.Service.OwnerID, AppID: created.Service.ID, Name: "data", MountPath: "/var/data", SizeGB: 25}}

	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/"+created.Service.ID, nil))
	var got struct {
		ServiceDetails struct {
			Disk struct {
				ID string `json:"id"`
			} `json:"disk"`
		} `json:"serviceDetails"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.ServiceDetails.Disk.ID != diskID {
		t.Fatalf("serviceDetails.disk.id = %q (%v), want %s: %s", got.ServiceDetails.Disk.ID, err, diskID, rec.Body)
	}
}

// authorizeDisk must authorize the caller before returning 404 on a missing
// disk ID so probing nonexistent dsk-... IDs cannot distinguish 404 from 403
// or bypass denied-audit recording (w35/m823).
func TestAuthorizeDiskMissingIDAuthorizesBeforeNotFound(t *testing.T) {
	const missingID = "dsk-00000000000000000000"
	type diskVerb struct {
		name     string
		verb     string
		relation string
		call     func(ctx context.Context, svc *Service, id string) error
	}
	verbs := []diskVerb{
		{
			name: "GetDisk", verb: "apps.GetDisk", relation: core.RelCanView,
			call: func(ctx context.Context, svc *Service, id string) error { _, err := svc.GetDisk(ctx, id); return err },
		},
		{
			name: "UpdateDisk", verb: core.AuditVerbUpdateDisk, relation: core.RelCanCreate,
			call: func(ctx context.Context, svc *Service, id string) error {
				_, err := svc.UpdateDisk(ctx, id, ptr.To("renamed"), nil, nil)
				return err
			},
		},
		{
			name: "DeleteDisk", verb: core.AuditVerbDeleteDisk, relation: core.RelCanCreate,
			call: func(ctx context.Context, svc *Service, id string) error {
				_, err := svc.DeleteDisk(ctx, id)
				return err
			},
		},
		{
			name: "ListDiskSnapshots", verb: "apps.ListDiskSnapshots", relation: core.RelCanView,
			call: func(ctx context.Context, svc *Service, id string) error {
				_, err := svc.ListDiskSnapshots(ctx, id)
				return err
			},
		},
		{
			name: "DiskSnapshotHealth", verb: "apps.DiskSnapshotHealth", relation: core.RelCanView,
			call: func(ctx context.Context, svc *Service, id string) error {
				_, err := svc.DiskSnapshotHealth(ctx, id)
				return err
			},
		},
		{
			name: "RestoreDiskSnapshot", verb: core.AuditVerbRestoreDiskSnapshot, relation: core.RelCanCreate,
			call: func(ctx context.Context, svc *Service, id string) error {
				_, err := svc.RestoreDiskSnapshot(ctx, id, "any-key", "")
				return err
			},
		},
	}

	setup := func(allow map[string]bool) (*Service, *captureAuditSink) {
		svc, _, _ := newDiskService(diskEligibleApp("web"))
		svc.Workspace = fakeWorkspace{"user-a": "tea-disks"}
		svc.Authz = &relationChecker{allow: allow}
		svc.DiskSnapshots = &fakeSnapshotLister{}
		svc.SnapshotSecret = snapshotSecret
		sink := &captureAuditSink{}
		svc.Audit = sink
		return svc, sink
	}

	t.Run("denied caller gets 403 and denied audit row on every verb", func(t *testing.T) {
		for _, v := range verbs {
			t.Run(v.name, func(t *testing.T) {
				svc, sink := setup(map[string]bool{})
				err := v.call(ctxAs("user-a"), svc, missingID)
				if !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("%s(missing) = %v, want ErrForbidden", v.name, err)
				}
				if len(sink.events) != 1 || sink.events[0].Outcome != core.AuditDenied || sink.events[0].Verb != v.verb {
					t.Fatalf("%s audit = %+v, want one denied row for %s", v.name, sink.events, v.verb)
				}
			})
		}
	})

	for _, role := range []struct {
		name  string
		allow map[string]bool
	}{
		{"viewer", map[string]bool{core.RelCanView: true}},
		{"contributor", map[string]bool{core.RelCanView: true, core.RelCanOperate: true}},
		{"billing", map[string]bool{core.RelCanView: true, core.RelCanViewBilling: true}},
	} {
		t.Run(role.name+" denied on missing write, 404 on missing read", func(t *testing.T) {
			for _, v := range verbs {
				t.Run(v.name, func(t *testing.T) {
					svc, sink := setup(role.allow)
					err := v.call(ctxAs("user-a"), svc, missingID)
					if v.relation == core.RelCanCreate {
						if !errors.Is(err, core.ErrForbidden) {
							t.Fatalf("%s(%s, missing) = %v, want ErrForbidden", role.name, v.name, err)
						}
						if len(sink.events) != 1 || sink.events[0].Outcome != core.AuditDenied || sink.events[0].Verb != v.verb {
							t.Fatalf("%s(%s) audit = %+v, want one denied row for %s", role.name, v.name, sink.events, v.verb)
						}
					} else {
						if !errors.Is(err, core.ErrNotFound) {
							t.Fatalf("%s(%s, missing) = %v, want ErrNotFound", role.name, v.name, err)
						}
						if len(sink.events) != 0 {
							t.Fatalf("%s(%s) audit = %+v, want zero audit rows", role.name, v.name, sink.events)
						}
					}
				})
			}
		})
	}

	t.Run("authorized caller gets 404 with zero bogus success audit rows", func(t *testing.T) {
		for _, v := range verbs {
			t.Run(v.name, func(t *testing.T) {
				svc, sink := setup(map[string]bool{core.RelCanView: true, core.RelCanCreate: true})
				err := v.call(ctxAs("user-a"), svc, missingID)
				if !errors.Is(err, core.ErrNotFound) {
					t.Fatalf("%s(missing) = %v, want ErrNotFound", v.name, err)
				}
				if len(sink.events) != 0 {
					t.Fatalf("%s(missing) audit = %+v, want zero bogus audit rows", v.name, sink.events)
				}
			})
		}
	})

	t.Run("existing foreign-workspace disk stays forbidden", func(t *testing.T) {
		foreignApp := diskEligibleApp("foreign")
		foreignApp.Labels[core.LabelTenant] = "tea-foreign"
		foreignApp.Labels[store.LabelAppID] = "srv-foreign"
		st := &recordingStore{disks: map[string]store.Disk{
			"dsk-foreign": {
				ID: "dsk-foreign", TenantID: "tea-foreign", AppID: "srv-foreign",
				Name: "data", MountPath: "/var/data", SizeGB: 10,
			},
		}}
		svc, _ := newService(st, foreignApp)
		svc.Workspace = fakeWorkspace{"user-a": "tea-disks"}
		svc.Authz = ownWorkspaceChecker{workspace: "workspace:tea-disks"}

		if _, err := svc.GetDisk(ctxAs("user-a"), "dsk-foreign"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("GetDisk(foreign) = %v, want ErrForbidden", err)
		}
		if _, err := svc.DeleteDisk(ctxAs("user-a"), "dsk-foreign"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("DeleteDisk(foreign) = %v, want ErrForbidden", err)
		}
	})
}

type ownWorkspaceChecker struct{ workspace string }

func (c ownWorkspaceChecker) Check(_ context.Context, _, _, object string) (bool, error) {
	return object == c.workspace, nil
}

// GET /v1/disks judges createdBefore/createdAfter/updatedBefore/updatedAfter
// before the owners it cannot find and a service, as Render's list does (read
// live 2026-12-25, w6/421; it authorized first under w35/m823).
func TestListDisksRESTJudgesTimeWindowsBeforeOwnersAndServices(t *testing.T) {
	app := diskEligibleApp("web")
	svc, _, _ := newDiskService(app)
	svc.Workspace = fakeWorkspace{"user-a": "tea-disks"}
	svc.Authz = ownWorkspaceChecker{workspace: "workspace:tea-disks"}
	mux := diskRESTMux(t, svc)

	reqWithUser := func(rawURL string) *http.Request {
		return httptest.NewRequest("GET", rawURL, nil).WithContext(ctxAs("user-a"))
	}

	for _, tc := range []struct {
		name     string
		url      string
		wantCode int
	}{
		{"bad createdBefore beats a foreign ownerId", "/v1/disks?ownerId=tea-foreign&createdBefore=not-a-timestamp", http.StatusBadRequest},
		{"bad updatedAfter beats a foreign ownerId", "/v1/disks?ownerId=tea-foreign&updatedAfter=not-a-timestamp", http.StatusBadRequest},
		{"a foreign ownerId is one it cannot find", "/v1/disks?ownerId=tea-foreign", http.StatusNotFound},
		{"a foreign ownerId beats a serviceId", "/v1/disks?ownerId=tea-foreign&serviceId=srv-web", http.StatusNotFound},
		{"bad createdBefore beats a nonexistent serviceId", "/v1/disks?serviceId=srv-00000000000000000000&createdBefore=not-a-timestamp", http.StatusBadRequest},
		{"a nonexistent serviceId has no disk", "/v1/disks?serviceId=srv-00000000000000000000", http.StatusOK},
		{"authorized existing service still validates createdBefore", "/v1/disks?serviceId=srv-web&createdBefore=not-a-timestamp", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, reqWithUser(tc.url))
			if rec.Code != tc.wantCode {
				t.Fatalf("GET %s => %d (%s), want %d", tc.url, rec.Code, rec.Body.String(), tc.wantCode)
			}
		})
	}
}

// Empty ({}) and unchanged UpdateDisk requests must be idempotent no-ops across
// direct service calls, REST, GraphQL, and MCP: zero Postgres updates, zero App
// CR patches (ResourceVersion and updatedAt unchanged), and zero audit/event rows
// (w35/m824).
func TestUpdateDiskNoOpLeavesStoreCRAndAuditUntouched(t *testing.T) {
	svc, cl, st := newDiskService(diskEligibleApp("web"))
	sink := &captureAuditSink{}
	svc.Audit = sink
	ctx := context.Background()

	created, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}
	beforeApp := getApp(t, cl, "web")
	beforeRV := beforeApp.ResourceVersion
	beforeUpdatedAt := beforeApp.Annotations[resourcemeta.UpdatedAtAnnotation]
	beforeDiskUpdatedAt := st.disks[created.ID].UpdatedAt
	sink.events = nil

	assertNoSideEffects := func(t *testing.T, label string, got DiskView) {
		t.Helper()
		if got.ID != created.ID || got.Name != "data" || got.MountPath != "/var/data" || got.SizeGB != 10 {
			t.Fatalf("%s returned %+v, want %+v", label, got, created)
		}
		if st.diskUpdateCalls != 0 {
			t.Fatalf("%s wrote store %d times, want 0", label, st.diskUpdateCalls)
		}
		if !st.disks[created.ID].UpdatedAt.Equal(beforeDiskUpdatedAt) {
			t.Fatalf("%s changed store disk.UpdatedAt", label)
		}
		afterApp := getApp(t, cl, "web")
		if afterApp.ResourceVersion != beforeRV {
			t.Fatalf("%s patched App CR ResourceVersion %q -> %q", label, beforeRV, afterApp.ResourceVersion)
		}
		if afterApp.Annotations[resourcemeta.UpdatedAtAnnotation] != beforeUpdatedAt {
			t.Fatalf("%s changed App updatedAt %q -> %q", label, beforeUpdatedAt, afterApp.Annotations[resourcemeta.UpdatedAtAnnotation])
		}
		if len(sink.events) != 0 {
			t.Fatalf("%s emitted audit events %+v, want 0", label, sink.events)
		}
	}

	// Direct calls: empty, identical, and whitespace-padded identical.
	for _, tc := range []struct {
		label     string
		name      *string
		mountPath *string
		sizeGB    *int32
	}{
		{"empty", nil, nil, nil},
		{"identical all fields", ptr.To("data"), ptr.To("/var/data"), ptr.To(int32(10))},
		{"whitespace-padded identical", ptr.To(" data "), ptr.To(" /var/data "), nil},
	} {
		got, err := svc.UpdateDisk(ctx, created.ID, tc.name, tc.mountPath, tc.sizeGB)
		if err != nil {
			t.Fatalf("UpdateDisk(%s): %v", tc.label, err)
		}
		assertNoSideEffects(t, "UpdateDisk/"+tc.label, got)
	}

	// REST PATCH /v1/disks/{diskId} with {} and identical fields.
	mux := diskRESTMux(t, svc)
	for _, body := range []string{`{}`, `{"name":"data","mountPath":"/var/data","sizeGB":10}`} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/disks/"+created.ID, strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("REST PATCH %s => %d: %s", body, rec.Code, rec.Body.String())
		}
		var got DiskView
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode REST PATCH: %v", err)
		}
		assertNoSideEffects(t, "REST/"+body, got)
	}

	// GraphQL updateDisk with omitted and identical fields.
	schema := mustSchema(t, svc)
	for _, query := range []string{
		`mutation { updateDisk(id: "` + created.ID + `") { id name mountPath sizeGB } }`,
		`mutation { updateDisk(id: "` + created.ID + `", name: "data", mountPath: "/var/data", sizeGB: 10) { id name mountPath sizeGB } }`,
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s: %v", query, res.Errors)
		}
		row := res.Data.(map[string]any)["updateDisk"].(map[string]any)
		assertNoSideEffects(t, "GraphQL", DiskView{
			ID:        row["id"].(string),
			Name:      row["name"].(string),
			MountPath: row["mountPath"].(string),
			SizeGB:    int32(row["sizeGB"].(int)),
		})
	}

	// MCP update_disk with empty and identical fields.
	session := displayNameMCPSession(t, svc)
	for _, args := range []map[string]any{
		{"diskId": created.ID},
		{"diskId": created.ID, "name": "data", "mountPath": "/var/data", "sizeGB": 10},
	} {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "update_disk", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("MCP update_disk %v: err=%v res=%+v", args, err, res)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var got DiskView
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("decode MCP update_disk: %v", err)
		}
		assertNoSideEffects(t, "MCP", got)
	}

	// Invalid patches still fail validation with 400 before the no-op check.
	if _, err := svc.UpdateDisk(ctx, created.ID, nil, ptr.To("/etc//secrets"), nil); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("invalid mountPath = %v, want ErrBadRequest", err)
	}
	if _, err := svc.UpdateDisk(ctx, created.ID, ptr.To("data\nbad"), nil, nil); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("invalid name = %v, want ErrBadRequest", err)
	}
	if _, err := svc.UpdateDisk(ctx, created.ID, nil, nil, ptr.To(int32(5))); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("shrink = %v, want ErrBadRequest", err)
	}

	// Positive control: a real change persists, patches the CR, and emits one audit row.
	updated, err := svc.UpdateDisk(ctx, created.ID, ptr.To("renamed"), ptr.To("/var/data-2"), ptr.To(int32(20)))
	if err != nil {
		t.Fatalf("real UpdateDisk: %v", err)
	}
	if updated.Name != "renamed" || updated.MountPath != "/var/data-2" || updated.SizeGB != 20 {
		t.Fatalf("real UpdateDisk = %+v, want renamed /var/data-2 20GB", updated)
	}
	if st.diskUpdateCalls != 1 {
		t.Fatalf("store update calls = %d, want 1", st.diskUpdateCalls)
	}
	if after := getApp(t, cl, "web"); after.ResourceVersion == beforeRV || after.Spec.Disk.Name != "renamed" || after.Spec.Disk.MountPath != "/var/data-2" || after.Spec.Disk.SizeGB != 20 {
		t.Fatalf("CR after real update = RV %q spec %+v", after.ResourceVersion, after.Spec.Disk)
	}
	if len(sink.events) != 1 || sink.events[0].Verb != core.AuditVerbUpdateDisk {
		t.Fatalf("audit events after real update = %+v, want one %s", sink.events, core.AuditVerbUpdateDisk)
	}
}

// MCP get_service and list_services share renderServices with REST, so they
// emit serviceDetails.disk.id (dsk-...) and registryCredential: {id, name}
// matching REST GET /v1/services/{id} while keeping nested owner REST-only
// (w35/m824).
func TestMCPServicesIncludeDiskIDAndRegistryCredentialMatchingREST(t *testing.T) {
	const credID = "rgc-mcp-parity-1"
	const credName = "Docker Hub Prod"

	app := diskEligibleApp("web")
	app.Spec.RegistryCredentialID = ptr.To(credID)
	svc, _, _ := newDiskService(app)
	svc.RegistryCreds = &fakePullSecrets{credNames: map[string]string{credID: credName}}
	svc.Owners = fixedOwnerResolver{
		"tea-disks": {ID: "tea-disks", Name: "Disks WS", Email: "ops@example.com", Type: "team"},
	}
	svc.Metadata = resourcemeta.Config{DashboardBaseURL: "https://dashboard.bex.co"}
	ctx := core.WithWorkspace(context.Background(), "tea-disks")

	disk, err := svc.AddDisk(ctx, "web", "data", "/var/data", 25)
	if err != nil {
		t.Fatalf("AddDisk: %v", err)
	}

	// REST baseline.
	mux := diskRESTMux(t, svc)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/srv-web", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST GET /v1/services/srv-web => %d: %s", rec.Code, rec.Body.String())
	}
	var restObj map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &restObj); err != nil {
		t.Fatalf("decode REST: %v", err)
	}
	if _, hasOwner := restObj["owner"]; !hasOwner {
		t.Fatalf("REST response missing nested owner: %s", rec.Body.String())
	}

	assertServiceEnrichment := func(t *testing.T, label string, obj map[string]any) {
		t.Helper()
		if _, hasOwner := obj["owner"]; hasOwner {
			t.Errorf("%s included REST-only nested owner: %v", label, obj["owner"])
		}
		if got, want := obj["dashboardUrl"], restObj["dashboardUrl"]; got != want {
			t.Errorf("%s dashboardUrl = %v, want %v", label, got, want)
		}
		rc, _ := obj["registryCredential"].(map[string]any)
		restRC, _ := restObj["registryCredential"].(map[string]any)
		if rc == nil || rc["id"] != credID || rc["name"] != credName || rc["id"] != restRC["id"] || rc["name"] != restRC["name"] {
			t.Errorf("%s registryCredential = %v, want %v", label, rc, restRC)
		}
		details, _ := obj["serviceDetails"].(map[string]any)
		diskObj, _ := details["disk"].(map[string]any)
		restDetails, _ := restObj["serviceDetails"].(map[string]any)
		restDisk, _ := restDetails["disk"].(map[string]any)
		if diskObj == nil || diskObj["id"] != disk.ID || diskObj["id"] != restDisk["id"] {
			t.Errorf("%s serviceDetails.disk = %v, want id %q matching REST %v", label, diskObj, disk.ID, restDisk)
		}
	}

	session := displayNameMCPSession(t, svc)

	// MCP get_service.
	getRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_service", Arguments: map[string]any{"serviceId": "srv-web"},
	})
	if err != nil || getRes.IsError {
		t.Fatalf("MCP get_service: err=%v res=%+v", err, getRes)
	}
	var mcpGet map[string]any
	raw, _ := json.Marshal(getRes.StructuredContent)
	if err := json.Unmarshal(raw, &mcpGet); err != nil {
		t.Fatalf("decode MCP get_service: %v", err)
	}
	assertServiceEnrichment(t, "MCP get_service", mcpGet)

	// MCP list_services (text payload is JSON array).
	listRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_services"})
	if err != nil || listRes.IsError {
		t.Fatalf("MCP list_services: err=%v res=%+v", err, listRes)
	}
	var mcpList []map[string]any
	tc, ok := listRes.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("list_services content[0] = %T, want *mcp.TextContent", listRes.Content[0])
	}
	if err := json.Unmarshal([]byte(tc.Text), &mcpList); err != nil || len(mcpList) != 1 {
		t.Fatalf("decode MCP list_services: err=%v items=%d text=%s", err, len(mcpList), tc.Text)
	}
	assertServiceEnrichment(t, "MCP list_services", mcpList[0])
}

// w35/m825 t001: validateDisk checks both Spec.Tier and App.RunningTier() so a
// Free-running service with a save-only paid upgrade cannot attach a disk until
// the paid plan is deployed, a paid service with a save-only Free downgrade
// cannot enter an invalid free+disk state, and initial paid creates (where
// Status.ServedTier == "") keep working across REST, GraphQL, MCP, and Blueprints.
func TestAddDiskRespectsRunningTierForSaveOnlyPlans(t *testing.T) {
	t.Run("free-running with save-only starter refuses AddDisk across REST GraphQL and MCP", func(t *testing.T) {
		app := diskEligibleApp("web")
		app.Spec.Tier = "starter"
		app.Status.ServedTier = "free"
		svc, cl, st := newDiskService(app)
		ctx := core.WithWorkspace(context.Background(), "tea-disks")

		_, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
		if !errors.Is(err, core.ErrBadRequest) ||
			!strings.Contains(err.Error(), "paid compute plan") ||
			!strings.Contains(err.Error(), "deploy the saved starter plan first") {
			t.Fatalf("AddDisk = %v, want 400 naming paid plan and deploy-first", err)
		}
		if len(st.disks) != 0 || getApp(t, cl, "web").Spec.Disk != nil {
			t.Fatalf("refused AddDisk persisted state: disks=%d spec=%+v", len(st.disks), getApp(t, cl, "web").Spec.Disk)
		}

		// REST POST /v1/disks
		mux := diskRESTMux(t, svc)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/disks",
			strings.NewReader(`{"serviceId":"srv-web","name":"data","mountPath":"/var/data","sizeGB":10}`)).WithContext(ctx))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "deploy the saved starter plan first") {
			t.Fatalf("REST POST /v1/disks => %d %s, want 400 deploy-first", rec.Code, rec.Body.String())
		}

		// GraphQL addDisk
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.diskGQLQueryFields()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.diskGQLMutationFields()}),
		})
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `mutation { addDisk(serviceId: "srv-web", name: "data", mountPath: "/var/data", sizeGB: 10) { id } }`,
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "deploy the saved starter plan first") {
			t.Fatalf("GraphQL addDisk errors = %+v, want deploy-first error", res.Errors)
		}

		// MCP add_disk
		msg := callAppsMCPError(t, svc, "add_disk", map[string]any{
			"serviceId": "srv-web", "name": "data", "mountPath": "/var/data", "sizeGB": 10,
		})
		if !strings.Contains(msg, "deploy the saved starter plan first") {
			t.Fatalf("MCP add_disk error = %q, want deploy-first error", msg)
		}
	})

	t.Run("paid-running with save-only free downgrade refuses AddDisk", func(t *testing.T) {
		app := diskEligibleApp("web")
		app.Spec.Tier = "free"
		app.Status.ServedTier = "starter"
		svc, cl, st := newDiskService(app)

		_, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "paid compute plan") {
			t.Fatalf("AddDisk with saved free downgrade = %v, want 400 paid compute plan", err)
		}
		if len(st.disks) != 0 || getApp(t, cl, "web").Spec.Disk != nil {
			t.Fatalf("refused AddDisk persisted state: disks=%d spec=%+v", len(st.disks), getApp(t, cl, "web").Spec.Disk)
		}
	})

	t.Run("paid-running with save-only paid upgrade and post-deploy starter allow AddDisk", func(t *testing.T) {
		for _, tc := range []struct{ name, specTier, servedTier string }{
			{"paid-to-paid save-only", "pro", "starter"},
			{"after deploy reaches starter", "starter", "starter"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				app := diskEligibleApp("web")
				app.Spec.Tier = tc.specTier
				app.Status.ServedTier = tc.servedTier
				svc, _, _ := newDiskService(app)

				if _, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10); err != nil {
					t.Fatalf("AddDisk(%s): %v", tc.name, err)
				}
			})
		}
	})

	t.Run("initial paid create with inline disk succeeds across REST dryRun GraphQL and Blueprint", func(t *testing.T) {
		svc, _ := newService(&recordingStore{disks: map[string]store.Disk{}})
		mux := diskRESTMux(t, svc)
		body := `{"name":"web-new","type":"web_service","repo":"https://github.com/o/r","serviceDetails":{"runtime":"docker","plan":"starter","disk":{"name":"data","mountPath":"/var/data","sizeGB":10}}}`

		recDry := httptest.NewRecorder()
		mux.ServeHTTP(recDry, httptest.NewRequest("POST", "/v1/services?dryRun=true", strings.NewReader(body)))
		if recDry.Code != http.StatusOK {
			t.Fatalf("POST /v1/services?dryRun=true => %d %s, want 200", recDry.Code, recDry.Body.String())
		}

		recCreate := httptest.NewRecorder()
		mux.ServeHTTP(recCreate, httptest.NewRequest("POST", "/v1/services", strings.NewReader(body)))
		if recCreate.Code != http.StatusCreated {
			t.Fatalf("POST /v1/services => %d %s, want 201", recCreate.Code, recCreate.Body.String())
		}

		manifest := "services:\n  - type: web\n    name: web-bp\n    runtime: image\n    image:\n      url: nginx:1\n    plan: starter\n    disk:\n      name: data\n      mountPath: /var/data\n      sizeGB: 10\n"
		v, err := workspaceValidator(t).ValidateBlueprint(ownershipCtx(), connOwner, manifest, "")
		if err != nil || !v.Valid {
			t.Fatalf("ValidateBlueprint: err=%v valid=%v result=%+v", err, v.Valid, v)
		}
	})
}

// w35/m825 t002: UpdateDisk requires a payment method on file (RequireBillingFor
// with paidIntent=true) whenever sizeGB grows, matching AddDisk, while keeping
// non-billable renames, remounts, and no-ops on RequireBillingMutation.
func TestUpdateDiskPaymentGateRequiresCardOnlyOnGrowth(t *testing.T) {
	t.Run("growth without payment method fails with PAYMENT_METHOD_REQUIRED", func(t *testing.T) {
		svc, cl, st := newDiskService(diskEligibleApp("web"))
		sink := &captureAuditSink{}
		svc.Audit = sink
		ctx := core.WithWorkspace(context.Background(), "tea-disks")

		created, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("AddDisk: %v", err)
		}
		sink.events = nil

		gate := &rejectingPaymentGate{}
		svc.Payment = gate

		_, err = svc.UpdateDisk(ctx, created.ID, nil, nil, ptr.To(int32(25)))
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("UpdateDisk grow err = %v, want ErrPaymentRequired", err)
		}
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.PaymentRequiredCode {
			t.Fatalf("UpdateDisk grow code = %v, want %s", err, core.PaymentRequiredCode)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-disks" {
			t.Fatalf("payment gate calls = %v, want [tea-disks]", gate.calls)
		}
		if st.disks[created.ID].SizeGB != 10 || getApp(t, cl, "web").Spec.Disk.SizeGB != 10 {
			t.Fatalf("refused grow mutated size: store=%d cr=%d", st.disks[created.ID].SizeGB, getApp(t, cl, "web").Spec.Disk.SizeGB)
		}
		if len(sink.events) != 0 {
			t.Fatalf("refused grow emitted audit events: %+v", sink.events)
		}

		// REST surfaces 402 PAYMENT_METHOD_REQUIRED.
		mux := diskRESTMux(t, svc)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/disks/"+created.ID, strings.NewReader(`{"sizeGB":25}`)).WithContext(ctx))
		if rec.Code != http.StatusPaymentRequired || !strings.Contains(rec.Body.String(), core.PaymentRequiredCode) {
			t.Fatalf("REST PATCH /v1/disks/%s => %d %s, want 402 %s", created.ID, rec.Code, rec.Body.String(), core.PaymentRequiredCode)
		}
	})

	t.Run("non-billable rename remount no-op and shrink skip payment gate", func(t *testing.T) {
		svc, _, _ := newDiskService(diskEligibleApp("web"))
		ctx := core.WithWorkspace(context.Background(), "tea-disks")
		created, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("AddDisk: %v", err)
		}

		gate := &rejectingPaymentGate{}
		svc.Payment = gate

		renamed, err := svc.UpdateDisk(ctx, created.ID, ptr.To("renamed"), nil, nil)
		if err != nil || renamed.Name != "renamed" {
			t.Fatalf("rename without payment method = %+v, %v", renamed, err)
		}
		remounted, err := svc.UpdateDisk(ctx, created.ID, nil, ptr.To("/var/new"), nil)
		if err != nil || remounted.MountPath != "/var/new" {
			t.Fatalf("remount without payment method = %+v, %v", remounted, err)
		}
		noop, err := svc.UpdateDisk(ctx, created.ID, nil, nil, ptr.To(int32(10)))
		if err != nil || noop.SizeGB != 10 {
			t.Fatalf("same-size no-op without payment method = %+v, %v", noop, err)
		}
		if _, err := svc.UpdateDisk(ctx, created.ID, nil, nil, ptr.To(int32(5))); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("shrink without payment method = %v, want 400", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("non-growth updates consulted payment gate: %v", gate.calls)
		}
	})

	t.Run("growth with payment method on file succeeds", func(t *testing.T) {
		svc, cl, _ := newDiskService(diskEligibleApp("web"))
		ctx := core.WithWorkspace(context.Background(), "tea-disks")
		created, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("AddDisk: %v", err)
		}

		gate := &acceptingPaymentGate{}
		svc.Payment = gate

		grown, err := svc.UpdateDisk(ctx, created.ID, nil, nil, ptr.To(int32(30)))
		if err != nil || grown.SizeGB != 30 {
			t.Fatalf("UpdateDisk grow with payment method = %+v, %v", grown, err)
		}
		if gate.calls != 1 {
			t.Fatalf("payment gate calls = %d, want 1", gate.calls)
		}
		if got := getApp(t, cl, "web").Spec.Disk.SizeGB; got != 30 {
			t.Fatalf("spec.disk.sizeGB = %d, want 30", got)
		}
	})

	t.Run("delinquent workspace is refused on both rename and growth", func(t *testing.T) {
		svc, _, _ := newDiskService(diskEligibleApp("web"))
		ctx := core.WithWorkspace(context.Background(), "tea-disks")
		created, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("AddDisk: %v", err)
		}

		svc.Payment = &acceptingPaymentGate{}
		svc.Billing = &enforcingBillingGate{enforced: "tea-disks"}

		if _, err := svc.UpdateDisk(ctx, created.ID, ptr.To("renamed"), nil, nil); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("delinquent rename err = %v, want ErrBillingEnforced", err)
		}
		if _, err := svc.UpdateDisk(ctx, created.ID, nil, nil, ptr.To(int32(20))); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("delinquent grow err = %v, want ErrBillingEnforced", err)
		}
	})

	// A PATCH naming the values already in effect changes nothing — the
	// verb's unchanged branch writes nothing and records nothing — so it
	// answers the current view under enforcement without consulting either
	// gate, as the datastore no-op PATCH (#482) and the autoscaling
	// unchanged sync do. A shrink is still the 400 validation refusal, not
	// the billing one.
	t.Run("no-op under enforcement answers the current view", func(t *testing.T) {
		svc, cl, st := newDiskService(diskEligibleApp("web"))
		ctx := core.WithWorkspace(context.Background(), "tea-disks")
		created, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("AddDisk: %v", err)
		}

		gate := &enforcingBillingGate{enforced: "tea-disks"}
		svc.Payment = &rejectingPaymentGate{}
		svc.Billing = gate

		noop, err := svc.UpdateDisk(ctx, created.ID, ptr.To("data"), ptr.To("/var/data"), ptr.To(int32(10)))
		if err != nil || noop.Name != "data" || noop.MountPath != "/var/data" || noop.SizeGB != 10 {
			t.Fatalf("no-op UpdateDisk under enforcement = %+v, %v", noop, err)
		}
		if _, err := svc.UpdateDisk(ctx, created.ID, nil, nil, nil); err != nil {
			t.Fatalf("empty UpdateDisk under enforcement: %v", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("no-op UpdateDisk consulted the billing gate: %v", gate.calls)
		}
		if st.disks[created.ID].SizeGB != 10 || getApp(t, cl, "web").Spec.Disk.SizeGB != 10 {
			t.Fatalf("no-op mutated size: store=%d cr=%d", st.disks[created.ID].SizeGB, getApp(t, cl, "web").Spec.Disk.SizeGB)
		}
		if _, err := svc.UpdateDisk(ctx, created.ID, nil, nil, ptr.To(int32(5))); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("shrink under enforcement = %v, want 400", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("shrink consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("growth on untiered CR still requires payment method", func(t *testing.T) {
		app := diskEligibleApp("web")
		svc, cl, _ := newDiskService(app)
		ctx := core.WithWorkspace(context.Background(), "tea-disks")
		created, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("AddDisk: %v", err)
		}
		live := getApp(t, cl, "web")
		live.Spec.Tier = ""
		if err := cl.Update(ctx, live); err != nil {
			t.Fatalf("clear tier: %v", err)
		}

		gate := &rejectingPaymentGate{}
		svc.Payment = gate
		if _, err := svc.UpdateDisk(ctx, created.ID, nil, nil, ptr.To(int32(20))); !errors.Is(err, core.ErrPaymentRequired) || len(gate.calls) != 1 {
			t.Fatalf("untiered grow err=%v calls=%v, want ErrPaymentRequired", err, gate.calls)
		}
	})
}
