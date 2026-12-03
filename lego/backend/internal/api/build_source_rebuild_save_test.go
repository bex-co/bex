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
	"slices"
	"strings"
	"sync"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// heldRelations grants a fixed set of relations on every object, whatever
// workspace the harness resolves, and records each relation it is asked for.
type heldRelations struct {
	mu    sync.Mutex
	held  map[string]bool
	asked []string
}

func (c *heldRelations) Check(_ context.Context, _, relation, _ string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = append(c.asked, relation)
	return c.held[relation], nil
}

func (c *heldRelations) wasAsked(relation string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Contains(c.asked, relation)
}

// w1/m700: a build source's Environment saves with "Save and rebuild", which
// starts its build through the build source's own Trigger build verb. A
// member who may edit the variables (can_create) but not run builds
// (can_operate) saves them and starts no build, on the REST route the
// dashboard's GraphQL and MCP share a verb with; the route reaches only build
// sources, and deploy is refused there as on GraphQL.
func TestBuildSourceRebuildSaveIsAuthorizedAsABuild(t *testing.T) {
	id := ids.New(ids.BuildSource)
	carrier := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: id, Namespace: "default",
			Labels: map[string]string{store.LabelAppID: id, core.LabelTenant: "tea-a"}},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Repo: "https://github.com/acme/mono"},
	}
	checker := &heldRelations{held: map[string]bool{
		core.RelCanView: true, core.RelCanViewSensitive: true, core.RelCanCreate: true,
	}}
	kv := newMemSecretStore()
	base := &core.Base{Client: fakeClient(eventsApp(), carrier), Namespace: "default", Authz: checker}
	h, _ := serverWith(t, base, Deps{Secrets: kv})
	path := "/v1/build-sources/" + id + "/environment"

	res := do(t, h, http.MethodPatch, path, testToken, `{"saveMode":"rebuild","envVars":[{"key":"FAKE_FLAG","value":"fake-value"}]}`)
	if res.Code != http.StatusOK {
		t.Fatalf("PATCH %s = %d %s, want the save to stand", path, res.Code, res.Body.String())
	}
	var result struct {
		RolledOut    bool   `json:"rolledOut"`
		RolloutError string `json:"rolloutError"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.RolledOut || !strings.Contains(strings.ToLower(result.RolloutError), "forbidden") {
		t.Fatalf("result = %+v, want no build and the build's refusal", result)
	}
	if !checker.wasAsked(core.RelCanOperate) {
		t.Fatalf("the build was not authorized as a build (asked %v)", checker.asked)
	}
	saved := false
	for path, values := range kv.m {
		saved = saved || (strings.HasSuffix(path, "/"+id+"/env") && values["FAKE_FLAG"] == "fake-value")
	}
	if !saved {
		t.Fatal("the save did not stand")
	}

	// Nothing to deploy on a build source, on REST as on GraphQL.
	if res := do(t, h, http.MethodPatch, path, testToken, `{"saveMode":"deploy","envVars":[{"key":"FAKE_FLAG","value":"other"}]}`); res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "nothing to deploy") {
		t.Fatalf("deploy save = %d %s, want 400", res.Code, res.Body.String())
	}
	// The route never reaches a service.
	for _, other := range []string{"srv-1", "web"} {
		if res := do(t, h, http.MethodPatch, "/v1/build-sources/"+other+"/environment", testToken, `{"saveMode":"save_only"}`); res.Code != http.StatusNotFound {
			t.Errorf("PATCH /v1/build-sources/%s/environment = %d %s, want 404", other, res.Code, res.Body.String())
		}
	}
}
