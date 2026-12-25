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
			body := `{"name":"web","type":"` + svcType + `","repo":"https://github.com/o/r","serviceDetails":{"plan":"starter","disk":{"name":"data","mountPath":"/var/data"` +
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
		{surface: "REST POST /v1/services web_service", call: restCreate("web_service"), leftOut: 1},
		{surface: "REST POST /v1/services private_service", call: restCreate("private_service"), leftOut: 1},
		{surface: "REST POST /v1/services background_worker", call: restCreate("background_worker"), leftOut: 1},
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
