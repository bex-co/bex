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

// TestRESTCreateJudgesTheEnvironmentBeforeTheCountAndTheName is Render's
// order (read live 2026-12-25 to 2026-12-27, w6/m1169, w6/437): its service
// create answers an env var with an empty key, then an environmentId that
// names nothing, and once the environment is found numInstances, on a create
// that names itself too, and then a name left out or blank. A create it
// refuses for neither reads the environment in Create, as it did.
func TestRESTCreateJudgesTheEnvironmentBeforeTheCountAndTheName(t *testing.T) {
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
		{`{` + image + `,"environmentId":"env-gone","envVars":[{"key":"","value":"x"}]}`, http.StatusBadRequest, "empty environment variable key"},
		{`{` + image + `,"environmentId":"env-gone","serviceDetails":{"numInstances":0}}`, http.StatusNotFound, "not found"},
		{`{` + image + `,"name":"web","environmentId":"env-gone","serviceDetails":{"numInstances":0}}`, http.StatusNotFound, "not found"},
		{`{` + image + `,"environmentId":"env-staging","serviceDetails":{"numInstances":0}}`, http.StatusBadRequest, "numInstances is not positive: 0"},
		{`{` + image + `,"name":"web","environmentId":"env-staging","serviceDetails":{"numInstances":0}}`, http.StatusBadRequest, "numInstances is not positive: 0"},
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
