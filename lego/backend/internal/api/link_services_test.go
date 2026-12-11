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
	"net/http"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestLinkServicesToBuildSourceThroughTheComposedServer pins w2/m914's wiring:
// Render's link-services-to-build-source on REST and GraphQL links each
// service through apps' own update-service buildSourceId link, so a refusal
// that link makes (a service of another type) fails that service alone, and
// counts the batch against the 150-service ceiling apps keeps.
func TestLinkServicesToBuildSourceThroughTheComposedServer(t *testing.T) {
	ws := ids.New(ids.Workspace)
	webID, workerID, siteID := ids.New(ids.Service), ids.New(ids.Service), ids.New(ids.Service)
	bdsID := ids.New(ids.BuildSource)

	mkApp := func(name, id, svcType string, spec appv1alpha1.AppSpec) *appv1alpha1.App {
		a := &appv1alpha1.App{}
		a.Name, a.Namespace = core.CRName(ws, name), "default"
		a.Generation = 1
		a.Labels = map[string]string{core.LabelTenant: ws, core.LabelServiceName: name, store.LabelAppID: id}
		a.Spec = spec
		a.Spec.Type = svcType
		return a
	}
	web := mkApp("web", webID, appv1alpha1.TypeWebService, appv1alpha1.AppSpec{Image: "nginx:1.27-alpine", AutoDeploy: true})
	worker := mkApp("worker", workerID, appv1alpha1.TypeBackgroundWorker, appv1alpha1.AppSpec{Image: "busybox:1.36"})
	site := mkApp("site", siteID, appv1alpha1.TypeStaticSite, appv1alpha1.AppSpec{Repo: "https://github.com/acme/site", Branch: "main", PublishPath: "dist"})
	carrier := mkApp("shared-build", bdsID, appv1alpha1.TypeBuildSource, appv1alpha1.AppSpec{Image: "ghcr.io/acme/shared:v1"})
	carrier.Status.ActiveRevision, carrier.Status.Image = "1", "ghcr.io/acme/shared:v1"

	cl := fakeClient(web, worker, site, carrier)
	base := &core.Base{Client: cl, Namespace: "default", Authz: &fakeChecker{allow: true}, Workspace: fakeWorkspace{"client-1": ws}}
	h, _ := serverWith(t, base, Deps{DeployStore: newConformMutableDeployStore()})

	type entry struct {
		ServiceID string `json:"serviceId"`
		Status    string `json:"status"`
		DeployID  string `json:"deployId"`
		Error     string `json:"error"`
	}
	check := func(surface string, got []entry, build any) {
		t.Helper()
		want := []entry{{ServiceID: webID, Status: "linked"}, {ServiceID: siteID, Status: "not_linked"}, {ServiceID: workerID, Status: "linked"}}
		if len(got) != len(want) || build != nil {
			t.Fatalf("%s services = %+v, build = %v; want %d entries and no build", surface, got, build, len(want))
		}
		for i, w := range want {
			if got[i].ServiceID != w.ServiceID || got[i].Status != w.Status || got[i].DeployID != "" {
				t.Errorf("%s entry %d = %+v, want %s %s", surface, i, got[i], w.ServiceID, w.Status)
			}
		}
		if !strings.Contains(got[1].Error, "static_site cannot build from a build source") {
			t.Errorf("%s static site error = %q, want the link's refusal", surface, got[1].Error)
		}
		for _, name := range []string{"web", "worker"} {
			var a appv1alpha1.App
			if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: core.CRName(ws, name)}, &a); err != nil || a.Spec.BuildSource == nil || a.Spec.BuildSource.Name != carrier.Name {
				t.Errorf("%s: %s links %+v, %v; want the build source", surface, name, a.Spec.BuildSource, err)
			}
		}
	}

	rest := do(t, h, http.MethodPost, "/v1/build-sources/"+bdsID+"/services", testToken,
		`{"serviceIds":["`+webID+`","`+siteID+`","`+webID+`","`+workerID+`"],"deploy":{"serviceScope":"none"}}`)
	if rest.Code != http.StatusOK {
		t.Fatalf("REST = %d %s", rest.Code, rest.Body)
	}
	var restOut struct {
		Build    any     `json:"build"`
		Services []entry `json:"services"`
	}
	if err := json.Unmarshal(rest.Body.Bytes(), &restOut); err != nil {
		t.Fatal(err)
	}
	check("REST", restOut.Services, restOut.Build)

	payload, _ := json.Marshal(map[string]any{"query": `mutation { linkServicesToBuildSource(buildSourceId: "` + bdsID + `", serviceIds: ["` + webID + `","` + siteID + `","` + webID + `","` + workerID + `"], deploy: {serviceScope: "none"}) { build { id } services { serviceId status deployId error } } }`})
	gql := do(t, h, http.MethodPost, "/graphql", testToken, string(payload))
	var gqlOut struct {
		Data struct {
			Link struct {
				Build    any     `json:"build"`
				Services []entry `json:"services"`
			} `json:"linkServicesToBuildSource"`
		} `json:"data"`
		Errors []struct{ Message string } `json:"errors"`
	}
	if err := json.Unmarshal(gql.Body.Bytes(), &gqlOut); err != nil || len(gqlOut.Errors) > 0 {
		t.Fatalf("GraphQL = %s, %v", gql.Body, err)
	}
	check("GraphQL", gqlOut.Data.Link.Services, gqlOut.Data.Link.Build)

	// An unknown build source is Render's 404, and serviceIds is required.
	if res := do(t, h, http.MethodPost, "/v1/build-sources/"+ids.New(ids.BuildSource)+"/services", testToken, `{"serviceIds":[]}`); res.Code != http.StatusNotFound {
		t.Errorf("unknown build source = %d %s, want 404", res.Code, res.Body)
	}
	if res := do(t, h, http.MethodPost, "/v1/build-sources/"+bdsID+"/services", testToken, `{}`); res.Code != http.StatusBadRequest {
		t.Errorf("no serviceIds = %d %s, want 400", res.Code, res.Body)
	}
}
