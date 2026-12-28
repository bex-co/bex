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
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"k8s.io/utils/ptr"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/620: a disk only grows, so a size nobody asked for can be undone
// only by deleting the disk and its data. A size that was sent is taken or
// refused, 0 included; only one left out takes the surface's default.

const diskFloorRefusal = "sizeGB must be at least 1"

// diskSizeCall sends one request whose sizeGB member is size (empty leaves it
// out) and returns the disks it recorded, which is what the meter bills, with
// the refusal's text, empty when the request was accepted.
type diskSizeCall func(t *testing.T, size string) (billed []int32, refusal string)

func billedSizes(st *recordingStore) []int32 {
	var sizes []int32
	for _, d := range st.disks {
		sizes = append(sizes, d.SizeGB)
	}
	return sizes
}

func sizeMember(format, size string) string {
	if size == "" {
		return ""
	}
	return fmt.Sprintf(format, size)
}

func gqlRefusal(res *graphql.Result) string {
	if len(res.Errors) == 0 {
		return ""
	}
	return res.Errors[0].Message
}

func TestOnlyALeftOutDiskSizeTakesADefault(t *testing.T) {
	restCreate := func(svcType string) diskSizeCall {
		return func(t *testing.T, size string) ([]int32, string) {
			svc, st, ctx := newDiskStoreService()
			body := `{"name":"web","type":"` + svcType + `","repo":"https://github.com/o/r","serviceDetails":{"runtime":"docker","plan":"starter","disk":{"name":"data","mountPath":"/var/data"` +
				sizeMember(`,"sizeGB":%s`, size) + `}}}`
			rec := httptest.NewRecorder()
			validated(t, diskRESTMux(t, svc)).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(body)).WithContext(ctx))
			if rec.Code == http.StatusCreated {
				return billedSizes(st), ""
			}
			if len(st.appCreates) != 0 {
				t.Error("a refused create wrote a service")
			}
			return billedSizes(st), rec.Body.String()
		}
	}
	for _, tc := range []struct {
		surface string
		call    diskSizeCall
		// leftOut is the size a request without sizeGB gets; 0 when the
		// surface requires one.
		leftOut int32
		// floor is the refusal of a size below 1, diskFloorRefusal when empty.
		floor string
	}{
		{surface: "REST POST /v1/services web_service", call: restCreate("web_service"), leftOut: 1, floor: "must but between 1 and 1000"},
		{surface: "REST POST /v1/services private_service", call: restCreate("private_service"), leftOut: 1, floor: "must but between 1 and 1000"},
		{surface: "REST POST /v1/services background_worker", call: restCreate("background_worker"), leftOut: 1, floor: "must but between 1 and 1000"},
		{surface: "REST POST /v1/disks", call: func(t *testing.T, size string) ([]int32, string) {
			svc, _, st := newDiskService(diskEligibleApp("web"))
			_, msg := restDiskCall(t, svc, "POST", "/v1/disks",
				`{"serviceId":"web","name":"data","mountPath":"/var/data"`+sizeMember(`,"sizeGB":%s`, size)+`}`)
			return billedSizes(st), msg
		}},
		{surface: "MCP add_disk", call: func(t *testing.T, size string) ([]int32, string) {
			svc, _, st := newDiskService(diskEligibleApp("web"))
			args := map[string]any{"serviceId": "web", "name": "data", "mountPath": "/var/data"}
			if size != "" {
				args["sizeGB"] = json.Number(size)
			}
			res := callMCPTool(t, svc, "add_disk", args)
			if !res.IsError {
				return billedSizes(st), ""
			}
			return billedSizes(st), mcpResultText(res)
		}, leftOut: 10},
		{surface: "GraphQL addDisk", call: func(t *testing.T, size string) ([]int32, string) {
			svc, _, st := newDiskService(diskEligibleApp("web"))
			res := graphql.Do(graphql.Params{Schema: mustSchema(t, svc), Context: context.Background(), RequestString: `mutation {
				addDisk(serviceId: "web", name: "data", mountPath: "/var/data"` + sizeMember(`, sizeGB: %s`, size) + `) { id } }`})
			return billedSizes(st), gqlRefusal(res)
		}, leftOut: 10},
		{surface: "GraphQL createService", call: func(t *testing.T, size string) ([]int32, string) {
			svc, st, ctx := newDiskStoreService()
			res := graphql.Do(graphql.Params{Schema: mustSchema(t, svc), Context: ctx, RequestString: `mutation {
				createService(name: "web", type: "web_service", repo: "https://github.com/o/r", plan: "starter",
					disk: {name: "data", mountPath: "/var/data"` + sizeMember(`, sizeGB: %s`, size) + `}) { id } }`})
			return billedSizes(st), gqlRefusal(res)
		}, leftOut: 10},
		{surface: "Blueprint apply", call: func(t *testing.T, size string) ([]int32, string) {
			st := &recordingStore{}
			svc, ctx := ownSourceService(newFakeBlueprintStore(), st)
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: diskManifest(size)}); err != nil {
				return billedSizes(st), err.Error()
			}
			return billedSizes(st), ""
		}, leftOut: 10, floor: "minimum: got"},
	} {
		t.Run(tc.surface, func(t *testing.T) {
			for _, size := range []string{"0", "-1"} {
				if billed, refusal := tc.call(t, size); len(billed) != 0 || !strings.Contains(refusal, cmp.Or(tc.floor, diskFloorRefusal)) {
					t.Errorf("sizeGB %s: refusal %q with disks of %v GB, want %q and none", size, refusal, billed, cmp.Or(tc.floor, diskFloorRefusal))
				}
			}
			if billed, refusal := tc.call(t, "1"); len(billed) != 1 || billed[0] != 1 {
				t.Errorf("sizeGB 1: disks of %v GB (refusal %q), want one of 1 GB", billed, refusal)
			}
			billed, refusal := tc.call(t, "")
			if tc.leftOut == 0 {
				if len(billed) != 0 || refusal == "" {
					t.Errorf("sizeGB left out: disks of %v GB, want a refusal", billed)
				}
			} else if len(billed) != 1 || billed[0] != tc.leftOut {
				t.Errorf("sizeGB left out: disks of %v GB (refusal %q), want one of %d GB", billed, refusal, tc.leftOut)
			}
		})
	}
}

// diskManifest is templateSmallDisk with size GB, or with no size named.
func diskManifest(size string) string {
	return strings.Replace(templateSmallDisk(0), "      sizeGB: 0\n", sizeMember("      sizeGB: %s\n", size), 1)
}

// Render's Blueprint default stays 10 GB, in the plan and in the price it
// shows, and the schema refuses a 0.
func TestBlueprintWithoutADiskSizePlansTenGB(t *testing.T) {
	v, err := workspaceValidator(t).ValidateBlueprint(ownershipCtx(), connOwner, diskManifest(""), "")
	if err != nil || !v.Valid || v.EstimatedPricing == nil || len(v.EstimatedPricing.Lines) != 1 || v.EstimatedPricing.Lines[0].StorageGB != 10 {
		t.Fatalf("validate without a size = %+v, %v; want valid and priced at 10 GB", v, err)
	}
	v, err = workspaceValidator(t).ValidateBlueprint(ownershipCtx(), connOwner, diskManifest("0"), "")
	if err != nil || v.Valid || len(v.Errors) == 0 {
		t.Fatalf("validate sizeGB 0 = %+v, %v; want invalid", v, err)
	}
}

// Only a new disk takes the default: the size a service's disk already has,
// whichever default gave it, is what every later read and write keeps.
func TestAnExistingDiskKeepsItsSize(t *testing.T) {
	app := diskEligibleApp("web")
	app.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}
	svc, cl, st := newDiskService(app)
	disk, err := st.CreateDisk(context.Background(), "tea-disks", "srv-web", "data", "/var/data", 10)
	if err != nil {
		t.Fatal(err)
	}
	if code, msg := restDiskCall(t, svc, "PATCH", "/v1/disks/"+disk.ID, `{"mountPath":"/srv/data"}`); code != http.StatusOK {
		t.Fatalf("remount => %d %s", code, msg)
	}
	if row, spec := st.disks[disk.ID], getApp(t, cl, "web").Spec.Disk; row.SizeGB != 10 || spec.SizeGB != 10 || spec.MountPath != "/srv/data" {
		t.Fatalf("after a remount the row is %d GB and spec.disk %+v, want both at 10 GB", row.SizeGB, spec)
	}
}

// A Blueprint disk that names no size leaves the size of the disk the service
// has, whichever side of the 10 GB default it is on, in the plan, the price and
// the apply (w34-routine/623). 1500 GB is a disk support raised past the cap.
func TestABlueprintThatNamesNoDiskSizeKeepsTheDisksSize(t *testing.T) {
	remounted := strings.Replace(diskManifest(""), "/var/lib/prometheus", "/prometheus", 1)
	for _, size := range []int32{1, 5, 10, 25, 1500} {
		t.Run(fmt.Sprintf("%d GB", size), func(t *testing.T) {
			st := &recordingStore{}
			svc, ctx := ownSourceService(newFakeBlueprintStore(), st)
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: diskManifest("1")}); err != nil {
				t.Fatalf("create: %v", err)
			}
			growRecordedDisk(t, svc, st, size, true)
			for _, step := range []struct {
				name, manifest, mountPath string
				changes                   int
			}{
				{"the same disk", diskManifest(""), "/var/lib/prometheus", 0},
				{"a new mount path", remounted, "/prometheus", 1},
			} {
				v, err := svc.ValidateBlueprint(ctx, connOwner, step.manifest, "")
				if err != nil || !v.Valid || v.Plan == nil || len(v.Plan.Actions) != 1 || len(v.EstimatedPricing.Lines) != 1 {
					t.Fatalf("%s: validate = %+v, %v; want valid", step.name, v, err)
				}
				if changed := v.Plan.Actions[0].ChangedFields; len(changed) != step.changes {
					t.Errorf("%s: the plan changes %v, want %d fields", step.name, changed, step.changes)
				}
				if priced := v.EstimatedPricing.Lines[0].StorageGB; priced != size {
					t.Errorf("%s: priced at %d GB, want %d", step.name, priced, size)
				}
				if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: step.manifest}); err != nil {
					t.Fatalf("%s: apply: %v", step.name, err)
				}
				requireRecordedDisk(t, svc, st, size, step.mountPath)
			}
		})
	}
}

// The row is what is billed, and the App can lag it: a disk just attached, or
// grown while the App's write failed. A sync that names no size leaves the row's
// and brings the App up to it.
func TestABlueprintThatNamesNoDiskSizeKeepsTheRowsSize(t *testing.T) {
	remounted := strings.Replace(diskManifest(""), "/var/lib/prometheus", "/prometheus", 1)
	for name, lag := range map[string]func(*appv1alpha1.App){
		"the App shows no disk yet":      func(a *appv1alpha1.App) { a.Spec.Disk = nil },
		"the App shows the smaller size": func(*appv1alpha1.App) {},
	} {
		t.Run(name, func(t *testing.T) {
			st := &recordingStore{}
			svc, ctx := ownSourceService(newFakeBlueprintStore(), st)
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: diskManifest("1")}); err != nil {
				t.Fatalf("create: %v", err)
			}
			growRecordedDisk(t, svc, st, 5, false)
			app := onlyApp(t, svc)
			lag(app)
			if err := svc.Client.Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: remounted}); err != nil {
				t.Fatalf("apply: %v", err)
			}
			requireRecordedDisk(t, svc, st, 5, "/prometheus")
		})
	}
}

// A size the file names is still what the sync asks for: a larger one grows the
// disk, and a smaller one is refused in Render's words, by validate and by the
// apply, with nothing written.
func TestABlueprintThatNamesADiskSizeStillAppliesIt(t *testing.T) {
	st := &recordingStore{}
	svc, ctx := ownSourceService(newFakeBlueprintStore(), st)
	for _, size := range []string{"5", "25"} {
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: diskManifest(size)}); err != nil {
			t.Fatalf("apply %s GB: %v", size, err)
		}
	}
	requireRecordedDisk(t, svc, st, 25, "/var/lib/prometheus")
	const refusal = "cannot decrease disk size from 25 to 10"
	v, err := svc.ValidateBlueprint(ctx, connOwner, diskManifest("10"), "")
	if err != nil || v.Valid || len(v.Errors) != 1 {
		t.Fatalf("validate 10 GB over 25 = %+v, %v; want one refusal", v, err)
	}
	if got := v.Errors[0]; ptr.Deref(got.Path, "") != "services[0].disk.sizeGB" || !strings.HasSuffix(got.Error, refusal) {
		t.Errorf("validate 10 GB over 25 = %q at %q, want %q at services[0].disk.sizeGB", got.Error, ptr.Deref(got.Path, ""), refusal)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: diskManifest("10")}); err == nil || !strings.HasSuffix(err.Error(), "disk.sizeGB: "+refusal) {
		t.Fatalf("apply 10 GB over 25 = %v, want %q at disk.sizeGB", err, refusal)
	}
	requireRecordedDisk(t, svc, st, 25, "/var/lib/prometheus")
}

func onlyApp(t *testing.T, svc *Service) *appv1alpha1.App {
	t.Helper()
	var apps appv1alpha1.AppList
	if err := svc.Client.List(context.Background(), &apps); err != nil || len(apps.Items) != 1 {
		t.Fatalf("apps = %d, %v; want one", len(apps.Items), err)
	}
	return &apps.Items[0]
}

// growRecordedDisk gives the one disk row size GB, outside any Blueprint, and
// the App too when onApp.
func growRecordedDisk(t *testing.T, svc *Service, st *recordingStore, size int32, onApp bool) {
	t.Helper()
	for id := range st.disks {
		if _, err := st.UpdateDisk(context.Background(), id, nil, nil, &size); err != nil {
			t.Fatal(err)
		}
	}
	if onApp {
		app := onlyApp(t, svc)
		app.Spec.Disk.SizeGB = size
		if err := svc.Client.Update(context.Background(), app); err != nil {
			t.Fatal(err)
		}
	}
}

func requireRecordedDisk(t *testing.T, svc *Service, st *recordingStore, size int32, mountPath string) {
	t.Helper()
	if billed := billedSizes(st); len(billed) != 1 || billed[0] != size {
		t.Errorf("billed disks of %v GB, want one of %d GB", billed, size)
	}
	if spec := onlyApp(t, svc).Spec.Disk; spec == nil || spec.SizeGB != size || spec.MountPath != mountPath {
		t.Errorf("spec.disk = %+v, want %d GB at %s", spec, size, mountPath)
	}
}
