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

package deploys

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestDeployImageOnEverySurface: Render's image.sha, the digest a live image
// deploy ran (w8/m122), and image.registryCredential, the name of the
// credential it pulled with (w27/007), reach REST and MCP inside the image
// object and GraphQL as imageSha and imageRegistryCredential, omitted while
// unknown and for an anonymous pull. A Git-backed deploy keeps no image
// object, so its built digest and the credential its Dockerfile build signed in
// with are reported nowhere.
func TestDeployImageOnEverySurface(t *testing.T) {
	sha := "sha256:" + strings.Repeat("c", 64)
	at := time.Date(2026, 10, 20, 5, 43, 56, 0, time.UTC)
	const ref = "docker.io/ealen/echo-server:0.9.2"
	ds := newFakeStore()
	ds.byApp["srv-1"] = []store.Deploy{
		{ID: "dep-git", AppID: "srv-1", Trigger: store.TriggerAPI, Status: store.DeployDeactivated,
			ResolvedImage: "zot.bex-registry.svc:5000/ws/web:gen-1@" + sha, ImageSHA: sha, RegistryCredentialName: "base images",
			CreatedAt: at.Add(-2 * time.Hour), UpdatedAt: at},
		{ID: "dep-failed", AppID: "srv-1", Trigger: store.TriggerAPI, Status: store.DeployUpdateFailed,
			Image: "docker.io/ealen/echo-server:nope", CreatedAt: at.Add(-time.Hour), UpdatedAt: at},
		{ID: "dep-live", AppID: "srv-1", Trigger: store.TriggerCreate, Status: store.DeployLive,
			Image: ref, ResolvedImage: ref, ImageSHA: sha, RegistryCredentialName: "docker hub", CreatedAt: at, UpdatedAt: at},
	}
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	want := map[string]any{ // the REST/MCP image object per deploy; nil = absent
		"dep-live":   map[string]any{"ref": ref, "sha": sha, "registryCredential": "docker hub"},
		"dep-failed": map[string]any{"ref": "docker.io/ealen/echo-server:nope"},
		"dep-git":    nil,
	}
	wantSha := map[string]any{"dep-live": sha, "dep-failed": "", "dep-git": ""}
	wantCredential := map[string]any{"dep-live": "docker hub", "dep-failed": nil, "dep-git": nil}
	check := func(surface, id string, raw map[string]any) {
		t.Helper()
		got, ok := raw["image"]
		if want[id] == nil {
			if ok {
				t.Errorf("%s %s image = %v, want no image object", surface, id, got)
			}
			return
		}
		if !reflect.DeepEqual(got, want[id]) {
			t.Errorf("%s %s image = %v, want %v", surface, id, got, want[id])
		}
	}

	do := newRESTHarness(t, svc)
	for id := range want {
		var raw map[string]any
		if err := json.Unmarshal(do("GET", "/v1/services/web/deploys/"+id).Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		check("REST get", id, raw)
	}
	var restList []struct {
		Deploy map[string]any `json:"deploy"`
	}
	if err := json.Unmarshal(do("GET", "/v1/services/web/deploys").Body.Bytes(), &restList); err != nil || len(restList) != len(want) {
		t.Fatalf("REST list = %+v (err %v), want every deploy", restList, err)
	}
	for _, item := range restList {
		check("REST list", item.Deploy["id"].(string), item.Deploy)
	}

	res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: context.Background(), RequestString: `{
		live: deploy(serviceId: "web", deployId: "dep-live") { imageSha imageRegistryCredential }
		deploys(serviceId: "web") { id image imageSha imageRegistryCredential }
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	data := res.Data.(map[string]any)
	if got := data["live"].(map[string]any); got["imageSha"] != sha || got["imageRegistryCredential"] != "docker hub" {
		t.Errorf("GraphQL deploy = %v, want imageSha %s pulled with docker hub", got, sha)
	}
	for _, d := range data["deploys"].([]any) {
		row := d.(map[string]any)
		if id := row["id"].(string); row["imageSha"] != wantSha[id] {
			t.Errorf("GraphQL list %s imageSha = %v, want %q", id, row["imageSha"], wantSha[id])
		} else if row["imageRegistryCredential"] != wantCredential[id] {
			t.Errorf("GraphQL list %s imageRegistryCredential = %v, want %v", id, row["imageRegistryCredential"], wantCredential[id])
		}
	}

	cs := newMCPSession(t, svc)
	for id := range want {
		one, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_deploy",
			Arguments: map[string]any{"serviceId": "web", "deployId": id}})
		if err != nil || one.IsError {
			t.Fatalf("get_deploy %s: %v isErr=%v", id, err, one.IsError)
		}
		var raw map[string]any
		if err := decodeStructured(one.StructuredContent, &raw); err != nil {
			t.Fatal(err)
		}
		check("MCP get_deploy", id, raw)
	}
	for _, d := range callListDeploys(t, cs, map[string]any{"serviceId": "web"}).Deploys {
		encoded, _ := json.Marshal(d)
		var raw map[string]any
		if err := json.Unmarshal(encoded, &raw); err != nil {
			t.Fatal(err)
		}
		check("MCP list_deploys", d.ID, raw)
	}
}
