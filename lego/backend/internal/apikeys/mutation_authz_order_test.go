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

package apikeys

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// mutation_authz_order_test.go pins the REST half of the
// authorize-before-judging contract for PATCH /v1/api-keys/{id}: the route
// judged the body's permissions presence (400) before UpdateAPIKeyPermissions
// authorized, so a caller the verb would refuse read the 400 naming the
// missing field instead of the authz refusal. An authorized caller still
// reads "permissions: required" unchanged.
func TestPermissionsPatchAuthorizesBeforeJudgingPermissions(t *testing.T) {
	svc, _, _ := scopedService(roleChecker{"dev": "developer"})
	key, err := svc.CreateAPIKey(asPerson("dev"), "", "ci", nil)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	patch := func(subject, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, "/v1/api-keys/"+key.ID, strings.NewReader(body))
		req = req.WithContext(asPerson(subject))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// Denied: a caller holding no relation in the workspace, with no
	// permissions in the body, reads the authz refusal — never the 400.
	if rec := patch("outsider", `{}`); rec.Code == http.StatusBadRequest || strings.Contains(rec.Body.String(), "permissions: required") {
		t.Errorf("denied patch with no permissions = %d %s, want the authz refusal, not the field's 400", rec.Code, rec.Body.String())
	}
	// Control: the same denied caller with a valid grant is still refused.
	if rec := patch("outsider", `{"permissions":{"all":true}}`); rec.Code < 400 {
		t.Errorf("denied patch with a grant = %d, want a refusal", rec.Code)
	}
	// Control: the key's creator (authorized) still reads the required 400.
	if rec := patch("dev", `{}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "permissions: required") {
		t.Errorf("authorized patch with no permissions = %d %s, want 400 permissions: required", rec.Code, rec.Body.String())
	}
}

// A key the workspace does not hold is 404 whatever its grant says: the key
// is found before the grant is judged, so a bad grant cannot tell a missing
// key from a present one (w34-routine/233). The key's creator still reads
// the grant's 400 on a key that is there.
func TestPermissionsUpdateFindsTheKeyBeforeJudgingTheGrant(t *testing.T) {
	svc, _, _ := scopedService(roleChecker{"adm": "admin"})
	key, err := svc.CreateAPIKey(asPerson("adm"), "", "ci", nil)
	if err != nil {
		t.Fatal(err)
	}
	bad := core.KeyGrant{All: true, Grants: []core.KeyGrantEntry{{Permission: "services"}}}
	if _, err := svc.UpdateAPIKeyPermissions(asPerson("adm"), "", "rnd_d0000000000000000000", bad); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a missing key with a bad grant = %v, want not found", err)
	}
	if _, err := svc.UpdateAPIKeyPermissions(asPerson("adm"), "", key.ID, bad); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("the creator's bad grant = %v, want the grant's 400", err)
	}
}
