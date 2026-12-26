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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/types/datacenters"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestCreateRegionPolicyThroughComposedServer drives w8/152's one region
// policy through the composed server, pinned Render OpenAPI validator
// included: on services, Postgres and Key Value a Render region creates the
// resource in BEX_REGION and the read back reports the region it was created
// with, as Render's does (w9/105), while a value outside Render's enum, the
// placement's own fsn1 included, is a 400 before any write that lists Render's
// regions and names no bex placement (w8/415), in the words of Render's own
// create (w6/400).
func TestCreateRegionPolicyThroughComposedServer(t *testing.T) {
	serviceRefusal := func(region string) string {
		return "invalid region" + core.RepeatedID(": ", region) + ". valid regions are: [oregon, frankfurt, ohio, singapore, virginia]"
	}
	datastoreRefusal := func(region string) string {
		if !core.IDCharacters.MatchString(region) {
			region = "region"
		}
		return region + " must be one of [frankfurt, ohio, oregon, singapore, virginia]"
	}
	routes := []struct {
		name, path, body, idPath string
		refusal                  func(region string) string
	}{
		{"services", "/v1/services", `{"name":"web-%s","ownerId":"tea-cli","type":"web_service","image":{"imagePath":"nginx:alpine","ownerId":""},"serviceDetails":{"plan":"starter","region":%q,"runtime":"image"}}`, "service", serviceRefusal},
		{"postgres", "/v1/postgres", `{"name":"db-%s","ownerId":"tea-cli","plan":"free","version":"16","region":%q}`, "", datastoreRefusal},
		{"key-value", "/v1/key-value", `{"name":"kv-%s","ownerId":"tea-cli","plan":"free","region":%q}`, "", datastoreRefusal},
	}
	for _, route := range routes {
		t.Run(route.name, func(t *testing.T) {
			for _, tc := range []struct {
				region string
				want   int
			}{
				{"oregon", http.StatusCreated},
				{"virginia", http.StatusCreated},
				{"frankfurt", http.StatusCreated},
				{"Vietnam", http.StatusBadRequest},
				{"mars", http.StatusBadRequest},
				{"fsn1", http.StatusBadRequest},
			} {
				// A fresh workspace per case: one free datastore each.
				base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
				h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
				w := do(t, h, http.MethodPost, route.path, testToken, fmt.Sprintf(route.body, tc.region, tc.region))
				if w.Code != tc.want {
					t.Errorf("region %q: POST %s = %d, want %d: %s", tc.region, route.path, w.Code, tc.want, w.Body.String())
					continue
				}
				if tc.want != http.StatusCreated {
					var refused struct{ ID, Message string }
					if err := json.Unmarshal(w.Body.Bytes(), &refused); err != nil || refused.ID != "bad_request" ||
						refused.Message != route.refusal(tc.region) {
						t.Errorf("region %q: POST %s body = %s, want %q", tc.region, route.path, w.Body.String(), route.refusal(tc.region))
					}
					continue
				}
				id := createdID(t, w.Body.Bytes(), route.idPath)
				if region := readBackRegion(t, h, route.path+"/"+id); region != tc.region {
					t.Errorf("region %q: readback region = %q, want the created region", tc.region, region)
				}
			}
		})
	}
}

// createdID is the id in a create's response body, inside envelope when the
// route wraps the resource (POST /v1/services answers {"service": ...}).
func createdID(t *testing.T, body []byte, envelope string) string {
	t.Helper()
	var created map[string]json.RawMessage
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if envelope != "" {
		if err := json.Unmarshal(created[envelope], &created); err != nil {
			t.Fatalf("decode %s envelope: %v", envelope, err)
		}
	}
	var id string
	_ = json.Unmarshal(created["id"], &id)
	return id
}

// readBackRegion is the region GET path reports: `region` on a datastore,
// `serviceDetails.region` on a service.
func readBackRegion(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	r := do(t, h, http.MethodGet, path, testToken, "")
	var got struct {
		Region         string `json:"region"`
		ServiceDetails struct {
			Region string `json:"region"`
		} `json:"serviceDetails"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil || r.Code != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", path, r.Code, r.Body.String())
	}
	return got.Region + got.ServiceDetails.Region
}

// TestCLIDefaultKeyValueSharesANoRegionServicesNetwork is w8/m784's contract
// as w10/m1020 leaves it, through the composed server: `bex kv create` with no
// --region sends Render's default, oregon (lego/cli/testdata/
// kv-create-default-request.json, which lego/cli's
// TestKeyValueCreateWithNoRegionSendsRendersDefault records from the pinned
// client), while `services create`, `pg create`, the dashboard, GraphQL, MCP
// and Blueprints send no region and read back frankfurt (ADR128 D4). They read
// back different regions and still share one private network: every region
// maps to the one data center, fsn1, which each records, and the private
// network has no region requirement (store's TestAnOregonServiceReachesAFrankfurtKeyValue,
// ADR128 D5).
func TestCLIDefaultKeyValueSharesANoRegionServicesNetwork(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cli", "testdata", "kv-create-default-request.json"))
	if err != nil {
		t.Fatalf("read the pinned client's kv create body: %v", err)
	}
	var cliBody map[string]any
	if err := json.Unmarshal(raw, &cliBody); err != nil {
		t.Fatal(err)
	}
	cliBody["ownerId"] = "tea-cli"
	kvBody, err := json.Marshal(cliBody)
	if err != nil {
		t.Fatal(err)
	}
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})

	created := func(path, body, envelope string) string {
		t.Helper()
		w := do(t, h, http.MethodPost, path, testToken, body)
		if w.Code != http.StatusCreated {
			t.Fatalf("POST %s = %d: %s", path, w.Code, w.Body.String())
		}
		return createdID(t, w.Body.Bytes(), envelope)
	}

	kv := created("/v1/key-value", string(kvBody), "")
	srv := created("/v1/services", `{"name":"web","ownerId":"tea-cli","type":"web_service","image":{"imagePath":"nginx:alpine","ownerId":""},"serviceDetails":{"plan":"starter","runtime":"image"}}`, "service")
	pg := created("/v1/postgres", `{"name":"db","ownerId":"tea-cli","plan":"free","version":"16"}`, "")
	for path, want := range map[string]string{"/v1/key-value/" + kv: "oregon", "/v1/services/" + srv: "frankfurt", "/v1/postgres/" + pg: "frankfurt"} {
		if got := readBackRegion(t, h, path); got != want {
			t.Errorf("GET %s region = %q, want %q", path, got, want)
		}
	}

	ctx := context.Background()
	var kvs appv1alpha1.KeyValueList
	var apps appv1alpha1.AppList
	var dbs appv1alpha1.DatabaseList
	for _, list := range []client.ObjectList{&kvs, &apps, &dbs} {
		if err := base.Client.List(ctx, list); err != nil {
			t.Fatal(err)
		}
	}
	if len(kvs.Items) != 1 || len(apps.Items) != 1 || len(dbs.Items) != 1 {
		t.Fatalf("stored %d Key Values, %d Apps, %d Databases, want 1 each", len(kvs.Items), len(apps.Items), len(dbs.Items))
	}
	if got := kvs.Items[0].Annotations[resourcemeta.AnnotRegion]; got != "oregon" {
		t.Errorf("the Key Value's region annotation = %q, want oregon", got)
	}
	for _, obj := range []client.Object{&apps.Items[0], &dbs.Items[0]} {
		if got := obj.GetAnnotations()[resourcemeta.AnnotRegion]; got != "frankfurt" {
			t.Errorf("%T created with no region records region %q, want frankfurt", obj, got)
		}
	}
	for _, obj := range []client.Object{&kvs.Items[0], &apps.Items[0], &dbs.Items[0]} {
		if got := obj.GetAnnotations()[resourcemeta.AnnotDataCenter]; got != "fsn1" {
			t.Errorf("%T records data center %q, want fsn1, the one data center every region maps to", obj, got)
		}
	}
}

// regionDataCenterSentence is what the CLI's --region help and MCP's create
// tools say a region is (ADR128, w10/m1021): accepted for Render
// compatibility, while every resource runs in the catalog's one data center.
func regionDataCenterSentence() string {
	return "Accepted for Render compatibility; bex runs every resource in its data center in " + datacenters.Default().Name + "."
}

// TestMCPCreateToolsRegionNamesTheDataCenter: the region of each create tool
// of a resource that runs in a data center tells an agent what a region is on
// bex. The place is read from lego/types/datacenters, so a catalog change that
// leaves a description behind fails here, as does a description that drops the
// sentence; Render's MCP pin excludes descriptions, so its drift check sees
// neither.
func TestMCPCreateToolsRegionNamesTheDataCenter(t *testing.T) {
	tools := map[string]*mcp.Tool{}
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		tools[tool.Name] = tool
	}
	for _, name := range []string{"create_web_service", "create_cron_job", "create_postgres", "create_key_value"} {
		tool := tools[name]
		if tool == nil {
			t.Errorf("bex no longer registers %s", name)
			continue
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatalf("marshal %s input schema: %v", name, err)
		}
		var schema struct {
			Properties map[string]struct {
				Description string `json:"description"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatalf("parse %s input schema: %v", name, err)
		}
		if got, want := schema.Properties["region"].Description, regionDataCenterSentence(); !strings.Contains(got, want) {
			t.Errorf("%s region description = %q, want it to say %q", name, got, want)
		}
	}
}

// TestCLIRegionHelpNamesTheDataCenter: lego/cli imports no lego module, so the
// sentence its --region help ends with (branding.regionHelp, which lego/cli's
// TestRegionHelpNamesTheDataCenter renders) is a literal copy. This fails when
// the catalog's name moves and the copy does not.
func TestCLIRegionHelpNamesTheDataCenter(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cli", "internal", "branding", "branding.go"))
	if err != nil {
		t.Fatalf("read the CLI's branding overlay: %v", err)
	}
	if want := strconv.Quote(regionDataCenterSentence()); !strings.Contains(string(raw), want) {
		t.Errorf("lego/cli/internal/branding/branding.go does not hold %s", want)
	}
}
