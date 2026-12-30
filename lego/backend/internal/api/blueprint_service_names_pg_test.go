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
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// namedServices is a render.yaml of one image service for each name, as typed.
func namedServices(names ...string) string {
	var b strings.Builder
	b.WriteString("services:\n")
	for _, name := range names {
		fmt.Fprintf(&b, "  - {type: web, name: %q, runtime: image, image: {url: docker.io/library/nginx:alpine}}\n", name)
	}
	return b.String()
}

// shownServices is the workspace's services as REST lists them: id to name.
func (a *agreementPG) shownServices(t *testing.T) map[string]string {
	t.Helper()
	var page []struct{ Service struct{ ID, Name string } }
	a.rest(t, http.MethodGet, "/v1/services?ownerId="+a.owner, "", http.StatusOK, &page)
	shown := map[string]string{}
	for _, item := range page {
		shown[item.Service.ID] = item.Service.Name
	}
	return shown
}

// noChanges syncs the Blueprint's file, by a plan and by the sync that applies
// at once: neither has anything to do.
func (a *agreementPG) noChanges(t *testing.T, when string) {
	t.Helper()
	if again, changed := a.planThenApprove(t); changed {
		t.Errorf("%s, the file plans %q, want no changes", when, planEntries(again.plan.Actions))
	}
	before := a.shownServices(t)
	a.writes.arm()
	var synced struct{ DetachedResources []any }
	a.rest(t, http.MethodPost, "/v1/blueprints/"+a.bpID+"/sync", "{}", http.StatusOK, &synced)
	for _, w := range a.writes.disarm() {
		if !slices.Equal(w.fields, []string{"annotation:app.bex.co/blueprint-service-name"}) {
			t.Errorf("%s, a sync wrote %s, want nothing but a declared name", when, w)
		}
	}
	if len(synced.DetachedResources) != 0 {
		t.Errorf("%s, a sync detached %v", when, synced.DetachedResources)
	}
	if after := a.shownServices(t); !maps.Equal(after, before) {
		t.Errorf("%s, a sync left the services %q, want %q", when, after, before)
	}
}

// A service of a Blueprint is the one its `name` names, as on Render: two names
// that differ in case or outer spaces are two services, though both map onto
// one resource name (w6/518). What a Blueprint already manages it keeps, under
// whatever name the dashboard gave it since and whichever case or spaces its
// file has.
func TestPGABlueprintFindsAServiceByTheNameItShows(t *testing.T) {
	a := newAgreementPG(t)
	names := func() []string { return slices.Sorted(maps.Values(a.shownServices(t))) }

	a.file = namedServices("web", " web ")
	if _, planned := a.planThenApprove(t); !planned {
		t.Fatal("the first sync found nothing to create")
	}
	if got := names(); !slices.Equal(got, []string{" web ", "web"}) {
		t.Fatalf("services = %q, want one for each name", got)
	}
	a.noChanges(t, "synced once")

	// A Blueprint written before the change recorded no declared names, and its
	// file and its services may differ in case or spaces.
	id := a.serviceID(t, "web")
	a.rest(t, http.MethodPatch, "/v1/services/"+id, `{"name":"Storefront"}`, http.StatusOK, new(any))
	a.noChanges(t, "with a service renamed")
	var list appv1alpha1.AppList
	if err := a.cl.List(a.ctx, &list, client.MatchingLabels{core.LabelTenant: a.owner}); err != nil || len(list.Items) != 2 {
		t.Fatalf("Apps = %d, %v", len(list.Items), err)
	}
	for i := range list.Items {
		app := &list.Items[i]
		if app.Annotations["app.bex.co/blueprint-service-name"] == "" {
			t.Errorf("%s records no declared name", app.Name)
		}
		delete(app.Annotations, "app.bex.co/blueprint-service-name")
		if err := a.cl.Update(a.ctx, app); err != nil {
			t.Fatal(err)
		}
	}
	a.noChanges(t, "with no declared names recorded")

	// The file asks for another service.
	a.file = namedServices("web", " web ", "Web")
	if _, planned := a.planThenApprove(t); !planned {
		t.Fatal("a third name planned nothing")
	}
	if got := names(); !slices.Equal(got, []string{" web ", "Storefront", "Web"}) {
		t.Errorf("services = %q, want the third beside the two", got)
	}
	a.noChanges(t, "with a third")
}

// A file with `Web` alone creates a service beside `web`, on every surface that
// checks or applies one.
func TestPGAFileWithAnotherCaseCreatesAServiceBesideIt(t *testing.T) {
	a := newAgreementPG(t)
	a.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(
		`{"type":"web_service","name":"web","ownerId":%[1]q,"image":{"ownerId":%[1]q,"imagePath":"docker.io/library/nginx:alpine"},"serviceDetails":{"runtime":"image"}}`, a.owner), http.StatusCreated, new(any))
	a.file = namedServices("Web")
	if _, planned := a.planThenApprove(t); !planned {
		t.Fatal("the sync planned nothing")
	}
	if got := slices.Sorted(maps.Values(a.shownServices(t))); !slices.Equal(got, []string{"Web", "web"}) {
		t.Errorf("services = %q, want both", got)
	}
	a.noChanges(t, "synced once")
}

// REST, GraphQL and MCP refuse the same duplicates: two entries with one name
// as typed, and no others that a workspace keeps apart.
func TestPGBlueprintDuplicatesAgreeOnEverySurface(t *testing.T) {
	a := newAgreementPG(t)
	datastores := func(names ...string) string {
		var b strings.Builder
		b.WriteString("databases:\n")
		for _, name := range names {
			fmt.Fprintf(&b, "  - {name: %q, plan: basic-256mb}\n", name)
		}
		b.WriteString("services:\n")
		for _, name := range names {
			fmt.Fprintf(&b, "  - {type: keyvalue, name: %q, plan: starter, ipAllowList: []}\n", name)
		}
		return b.String()
	}
	for _, tc := range []struct {
		name, file string
		duplicates int
	}{
		{"services in other cases and spaces", namedServices("web", "Web", " web ", "w e b"), 0},
		{"services with one name", namedServices("web", "Web", "web"), 1},
		{"datastores in other cases and spaces", datastores("data", "Data", " data "), 0},
		{"datastores with one name", datastores("data", "Data", "data"), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]any{"ownerId": a.owner, "bexYaml": tc.file})
			var rest struct {
				Valid  bool
				Errors []struct{ Error string }
			}
			a.rest(t, http.MethodPost, "/v1/blueprints/validate", string(body), http.StatusOK, &rest)
			var refused []string
			for _, e := range rest.Errors {
				refused = append(refused, e.Error)
			}
			if rest.Valid != (tc.duplicates == 0) || len(refused) != tc.duplicates {
				t.Errorf("REST: valid %v, %q, want %d duplicates", rest.Valid, refused, tc.duplicates)
			}
			onGraphQL := gql(t, a.h, fmt.Sprintf(`{ validateBlueprint(ownerId:%q, bexYaml:%s) { valid errors } }`, a.owner, mustJSON(t, tc.file)))["validateBlueprint"].(map[string]any)
			if got := fmt.Sprint(onGraphQL["errors"]); onGraphQL["valid"] != rest.Valid || got != fmt.Sprint(refused) {
				t.Errorf("GraphQL: %v, want REST's %q", onGraphQL, refused)
			}
			onMCP := callTool[struct {
				Valid  bool
				Errors []struct{ Error string }
			}](t, a.session, "validate_bex_yml", map[string]any{"bexYaml": tc.file})
			if fmt.Sprint(onMCP.Errors) != fmt.Sprint(rest.Errors) || onMCP.Valid != rest.Valid {
				t.Errorf("MCP: %+v, want REST's %q", onMCP, refused)
			}
		})
	}
}
