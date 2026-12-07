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
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestListAPIKeysAuthorizesBeforeFlagValidation pins the w36/m836 t004
// invariant for the api-key list: resource authorization precedes query-param
// validation, so a caller who may not list gets 403 even when ?allMembers is
// malformed — never 400. Only REST can express a malformed flag (GraphQL and
// MCP type it as boolean), so only REST is pinned here.
func TestListAPIKeysAuthorizesBeforeFlagValidation(t *testing.T) {
	svc, _, _ := scopedService(roleChecker{"admin": "admin"})
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	serve := func(ctx string, target string) int {
		rec := httptest.NewRecorder()
		var ctxVal = asPerson(ctx)
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctxVal))
		return rec.Code
	}

	// An outsider (no membership in tea-a) is refused before the flag is
	// judged, whatever it holds.
	for _, raw := range []string{"", "true", "false", "yes", "1x", "maybe"} {
		if code := serve("stranger", "/v1/api-keys?allMembers="+raw); code != http.StatusForbidden {
			t.Errorf("outsider allMembers=%q => %d, want 403", raw, code)
		}
	}

	// An authorized caller still gets 400 for a malformed flag without hitting
	// the key store (even if APIKeys is unavailable), and 200 for a good one.
	savedStore := svc.APIKeys
	svc.APIKeys = nil
	for _, bad := range []string{"yes", "1x", "maybe"} {
		if code := serve("admin", "/v1/api-keys?allMembers="+bad); code != http.StatusBadRequest {
			t.Errorf("admin allMembers=%q (nil store) => %d, want 400", bad, code)
		}
	}
	svc.APIKeys = savedStore
	if code := serve("admin", "/v1/api-keys?allMembers=true"); code != http.StatusOK {
		t.Errorf("admin allMembers=true => %d, want 200", code)
	}
}
