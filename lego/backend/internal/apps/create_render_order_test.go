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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestRESTCreateJudgesTheEnvironmentBeforeANameLeftOut is Render's order
// (read live 2026-12-25, w6/m1169): its service create answers an
// environmentId that names nothing before a name left out or blank, and a name
// left out once the environment is found. A create that names itself reads
// the environment in Create, as it did.
func TestRESTCreateJudgesTheEnvironmentBeforeANameLeftOut(t *testing.T) {
	svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, &recordingStore{})
	svc.Environments = fixedEnvironmentResolver{"env-staging": store.Environment{ID: "env-staging", ProjectID: "prj-platform", TenantID: "tea-a"}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "oauth2"})
	const image = `"type":"web_service","image":{"imagePath":"nginx:alpine"}`
	nameRequired := resourcemeta.ServiceCreateNameRequired().Error()
	for _, tc := range []struct {
		body   string
		status int
		want   string
	}{
		{`{` + image + `,"environmentId":"env-gone"}`, http.StatusNotFound, "not found"},
		{`{` + image + `,"name":"","environmentId":"env-gone"}`, http.StatusNotFound, "not found"},
		{`{` + image + `,"environmentId":"env-staging"}`, http.StatusBadRequest, nameRequired},
		{`{` + image + `,"name":""}`, http.StatusBadRequest, nameRequired},
		// numInstances answers before the name, as on Render.
		{`{` + image + `,"serviceDetails":{"numInstances":0}}`, http.StatusBadRequest, "bad request: numInstances must be 1-100"},
	} {
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(tc.body)).WithContext(ctx))
		var refused struct{ Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &refused)
		if rec.Code != tc.status || refused.Message != tc.want {
			t.Errorf("POST /v1/services %s = %d %s, want %d %q", tc.body, rec.Code, rec.Body.String(), tc.status, tc.want)
		}
	}
	var apps appv1alpha1.AppList
	if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 0 {
		t.Fatalf("a refused create wrote %d services (%v)", len(apps.Items), err)
	}
}
