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

package projects

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// mutation_authz_order_test.go pins the REST half of the
// authorize-before-judging contract for the project writes: POST judged
// name/ownerId presence and PATCH judged a blank name (400) before
// CreateWithEnvironments/Rename authorized, so a caller the verb would
// refuse read the 400 naming the bad argument instead of the authz
// refusal. An authorized caller still reads the same 400s. (GraphQL
// passes both fields to the verb and MCP authorizes before judging the
// name, so neither adapter needs a head.)
func TestProjectWritesAuthorizeBeforeJudgingArguments(t *testing.T) {
	serve := func(svc *Service, method, path, body string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req = req.WithContext(limitTestCtx())
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	denied := deniedProjectsService()
	// Denied + missing name/ownerId: the authz refusal, never the 400.
	if rec := serve(denied, http.MethodPost, "/v1/projects", `{}`); rec.Code == http.StatusBadRequest || strings.Contains(rec.Body.String(), "name and ownerId are required") {
		t.Errorf("denied create with no name/ownerId = %d %s, want the authz refusal, not the fields' 400", rec.Code, rec.Body.String())
	}
	// Denied + blank rename: the authz refusal, never the 400.
	if rec := serve(denied, http.MethodPatch, "/v1/projects/prj-1", `{"name":"  "}`); rec.Code == http.StatusBadRequest || strings.Contains(rec.Body.String(), "must not be blank") {
		t.Errorf("denied rename with blank name = %d %s, want the authz refusal, not the blank-name 400", rec.Code, rec.Body.String())
	}
	// Controls: the same denied caller with valid arguments is still refused.
	if rec := serve(denied, http.MethodPost, "/v1/projects", `{"name":"x","ownerId":"tea-a","environments":[{"name":"prod"}]}`); rec.Code < 400 {
		t.Errorf("denied create with valid arguments = %d, want a refusal", rec.Code)
	}
	if rec := serve(denied, http.MethodPatch, "/v1/projects/prj-1", `{"name":"bravo"}`); rec.Code < 400 {
		t.Errorf("denied rename with a valid name = %d, want a refusal", rec.Code)
	}

	// Controls: an authorized caller still reads the same 400s.
	allowed := seedThreeProjects(t)
	if rec := serve(allowed, http.MethodPost, "/v1/projects", `{}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "name and ownerId are required") {
		t.Errorf("authorized create with no name/ownerId = %d %s, want 400 name and ownerId are required", rec.Code, rec.Body.String())
	}
	if rec := serve(allowed, http.MethodPatch, "/v1/projects/prj-1", `{"name":"  "}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "must not be blank") {
		t.Errorf("authorized rename with blank name = %d %s, want 400 name: must not be blank", rec.Code, rec.Body.String())
	}
}
