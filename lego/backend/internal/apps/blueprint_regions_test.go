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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// Every resource kind a Blueprint lets name a region is read, wherever the
// file places it, and each region is listed once, sorted (w10/m1021).
func TestBlueprintFileRegionsListsEachRegionTheFileNames(t *testing.T) {
	const manifest = `buildSources:
  - name: bds-sg
    git:
      repo: https://github.com/acme/mono
      runtime: docker
      region: singapore
services:
  - type: web
    name: web-or
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
    region: oregon
  - type: keyvalue
    name: cache
    region: ohio
    ipAllowList: []
databases:
  - name: db
    region: oregon
projects:
  - name: shop
    environments:
      - name: production
        services:
          - type: worker
            name: jobs
            runtime: image
            image:
              url: docker.io/library/nginx:1.27
            region: frankfurt
`
	_, ir, problems := compileBlueprintIRFor(manifest, "")
	if len(problems) > 0 {
		t.Fatalf("compile: %+v", problems)
	}
	if got, want := blueprintFileRegions(ir), []string{"frankfurt", "ohio", "oregon", "singapore"}; !slices.Equal(got, want) {
		t.Fatalf("regions = %v, want %v", got, want)
	}
	_, ir, problems = compileBlueprintIRFor(onboardingManifest, "")
	if len(problems) > 0 {
		t.Fatalf("compile: %+v", problems)
	}
	if got := blueprintFileRegions(ir); got == nil || len(got) != 0 {
		t.Fatalf("regions of a file naming none = %#v, want an empty list", got)
	}
}

// A Blueprint plan says where the regions its file names run (w10/m1021,
// ADR128): bex's GraphQL lists them, each with its data center, on the
// preview and validate plan and on the planned sync, from its plan through to
// its own page; a file naming none lists none. Render's REST answers keep
// their shape: no `regions` key.
func TestBlueprintPlansListTheFileRegionsOnGraphQLOnly(t *testing.T) {
	const regionsManifest = `
services:
  - type: web
    name: api
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
    region: virginia
  - type: worker
    name: jobs
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
    region: oregon
  - type: web
    name: site
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
    region: oregon
`
	type region struct {
		Region     string `json:"region"`
		DataCenter struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"dataCenter"`
	}
	falkenstein := func(names ...string) []region {
		out := make([]region, len(names))
		for i, name := range names {
			out[i].Region, out[i].DataCenter.ID, out[i].DataCenter.Name = name, "fsn1", "Falkenstein, Germany"
		}
		return out
	}
	const selection = `regions { region dataCenter { id name } }`

	for _, tc := range []struct {
		name     string
		manifest string
		want     []region
	}{
		{"names oregon and virginia", regionsManifest, falkenstein("oregon", "virginia")},
		{"names no region", onboardingManifest, falkenstein()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, ctx := newOnboardingService(t, tc.manifest)
			schema := blueprintSchema(t, svc)
			doGQL := func(query string, dst any) {
				t.Helper()
				out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
				if len(out.Errors) > 0 {
					t.Fatalf("GraphQL errors: %v", out.Errors)
				}
				raw, err := json.Marshal(out.Data)
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(raw, dst); err != nil {
					t.Fatal(err)
				}
			}
			check := func(surface string, got []region) {
				t.Helper()
				if !slices.Equal(got, tc.want) {
					t.Errorf("%s regions = %+v, want %+v", surface, got, tc.want)
				}
			}

			type plan struct {
				Regions []region `json:"regions"`
			}
			var reviewed struct {
				ValidateBlueprint struct {
					Plan plan `json:"plan"`
				} `json:"validateBlueprint"`
				BlueprintPreview struct {
					Validation struct {
						Plan plan `json:"plan"`
					} `json:"validation"`
				} `json:"blueprintPreview"`
			}
			doGQL(fmt.Sprintf(`{
				validateBlueprint(bexYaml:%q, ownerId:"tea-a") { plan { %s } }
				blueprintPreview(repo:"https://github.com/a/app", branch:"main", ownerId:"tea-a") { validation { plan { %s } } }
			}`, tc.manifest, selection, selection), &reviewed)
			check("validateBlueprint", reviewed.ValidateBlueprint.Plan.Regions)
			check("blueprintPreview", reviewed.BlueprintPreview.Validation.Plan.Regions)

			var created struct {
				CreatePlannedBlueprint struct {
					Blueprint struct {
						ID string `json:"id"`
					} `json:"blueprint"`
					Sync struct {
						ID      string   `json:"id"`
						Regions []region `json:"regions"`
					} `json:"sync"`
				} `json:"createPlannedBlueprint"`
			}
			doGQL(fmt.Sprintf(`mutation { createPlannedBlueprint(name:"regions", repo:"https://github.com/a/app", branch:"main", ownerId:"tea-a") {
				blueprint { id } sync { id %s }
			} }`, selection), &created)
			check("createPlannedBlueprint", created.CreatePlannedBlueprint.Sync.Regions)
			bpID := created.CreatePlannedBlueprint.Blueprint.ID

			var replanned struct {
				PlanBlueprintSync struct {
					Sync struct {
						ID      string   `json:"id"`
						Regions []region `json:"regions"`
					} `json:"sync"`
				} `json:"planBlueprintSync"`
			}
			doGQL(fmt.Sprintf(`mutation { planBlueprintSync(id:%q, ownerId:"tea-a") { sync { id %s } } }`, bpID, selection), &replanned)
			check("planBlueprintSync", replanned.PlanBlueprintSync.Sync.Regions)

			// The plan as stored: the waiting plan and the sync's own page.
			var read struct {
				BlueprintPlannedSync struct {
					Regions []region `json:"regions"`
				} `json:"blueprintPlannedSync"`
				BlueprintSync struct {
					Regions []region `json:"regions"`
				} `json:"blueprintSync"`
			}
			doGQL(fmt.Sprintf(`{
				blueprintPlannedSync(id:%q, ownerId:"tea-a") { %s }
				blueprintSync(id:%q, syncId:%q, ownerId:"tea-a") { %s }
			}`, bpID, selection, bpID, replanned.PlanBlueprintSync.Sync.ID, selection), &read)
			check("blueprintPlannedSync", read.BlueprintPlannedSync.Regions)
			check("blueprintSync", read.BlueprintSync.Regions)

			// REST answers Render's shapes, which carry no regions.
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			post := func(path, body string) string {
				t.Helper()
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx))
				if rec.Code/100 != 2 {
					t.Fatalf("POST %s = %d %s", path, rec.Code, rec.Body)
				}
				return rec.Body.String()
			}
			for path, body := range map[string]string{
				"/v1/blueprints/validate":                         fmt.Sprintf(`{"ownerId":"tea-a","bexYaml":%q}`, tc.manifest),
				"/v1/blueprints":                                  `{"name":"rest-copy","ownerId":"tea-a","source":{"repo":"https://github.com/a/app","branch":"main"}}`,
				"/v1/blueprints/" + bpID + "/syncs?ownerId=tea-a": "",
			} {
				if answer := post(path, body); strings.Contains(answer, `"regions"`) || !strings.Contains(answer, "{") {
					t.Errorf("REST POST %s = %s, want Render's shape with no regions", path, answer)
				}
			}
		})
	}
}
