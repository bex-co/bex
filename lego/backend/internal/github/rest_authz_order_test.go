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

package github

import (
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// rest_authz_order_test.go pins the authorize-before-judging contract for
// the two claim routes that parse query arguments before calling their
// verb: POST /v1/git/claim judged installationId/chooser and POST
// /v1/git/claim/selections/{id} judged installationId's presence, each
// before the verb's can_manage check — so a caller the verb would refuse
// read the argument's 400 instead of the authz refusal. An authorized
// caller still reads each 400 unchanged.
func TestClaimRoutesAuthorizeBeforeJudgingArguments(t *testing.T) {
	denied := &Service{
		Base:   &core.Base{Namespace: "default", Authz: allowChecker{}},
		GitHub: &fakeClient{}, Store: newFakeStore(),
	}
	deniedMux := mux(denied)
	for _, tc := range []struct{ name, path string }{
		{"select missing installationId", "/v1/git/claim/selections/sel-1"},
		{"select garbled installationId", "/v1/git/claim/selections/sel-1?installationId=abc"},
		{"claim garbled installationId", "/v1/git/claim?installationId=abc"},
		{"claim garbled chooser", "/v1/git/claim?chooser=maybe"},
	} {
		if rec := do(t, deniedMux, http.MethodPost, tc.path); rec.Code == http.StatusBadRequest {
			t.Errorf("denied %s = 400 %s, want the authz refusal, not the argument's 400", tc.name, rec.Body.String())
		}
	}

	// Control: an authorized (can_manage) caller still reads each 400.
	allowed := &Service{
		Base:   &core.Base{Namespace: "default", Authz: allowChecker{core.RelCanManage: true}},
		GitHub: &fakeClient{}, Store: newFakeStore(),
	}
	allowedMux := mux(allowed)
	for _, tc := range []struct{ name, path, want string }{
		{"select missing installationId", "/v1/git/claim/selections/sel-1", "installationId is required"},
		{"claim garbled chooser", "/v1/git/claim?chooser=maybe", "chooser must be true or false"},
	} {
		rec := do(t, allowedMux, http.MethodPost, tc.path)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("authorized %s = %d %s, want 400 %s", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
	}
}

// TestDisconnectRouteAuthorizesBeforeJudgingInstallationID pins the same
// contract for DELETE /v1/git/connections/{installationId}: the adapter
// judged the path id (garbled or non-positive => bare 400) before
// Disconnect's scopeInstallation + can_manage check, so a caller who may
// not manage the workspace read that 400 instead of the authz refusal. The
// verb already authorizes first on the paths it reaches (GraphQL's
// disconnectGit delegates straight to it); the adapter now runs the same
// head before judging, and an authorized caller still reads the bare 400.
func TestDisconnectRouteAuthorizesBeforeJudgingInstallationID(t *testing.T) {
	denied := &Service{
		Base:   &core.Base{Namespace: "default", Authz: allowChecker{}},
		GitHub: &fakeClient{}, Store: newFakeStore(),
	}
	deniedMux := mux(denied)
	for _, tc := range []struct{ name, path string }{
		{"garbled id", "/v1/git/connections/abc"},
		{"zero id", "/v1/git/connections/0"},
		{"negative id", "/v1/git/connections/-1"},
		{"garbled id with owner", "/v1/git/connections/abc?ownerId=tea-owner"},
	} {
		if rec := do(t, deniedMux, http.MethodDelete, tc.path); rec.Code == http.StatusBadRequest {
			t.Errorf("denied %s = 400 %s, want the authz refusal, not the argument's 400", tc.name, rec.Body.String())
		}
	}

	allowed := &Service{
		Base:   &core.Base{Namespace: "default", Authz: allowChecker{core.RelCanManage: true}},
		GitHub: &fakeClient{}, Store: newFakeStore(),
	}
	allowedMux := mux(allowed)
	for _, tc := range []struct{ name, path string }{
		{"garbled id", "/v1/git/connections/abc"},
		{"zero id", "/v1/git/connections/0"},
		{"negative id", "/v1/git/connections/-1"},
	} {
		if rec := do(t, allowedMux, http.MethodDelete, tc.path); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized %s = %d %s, want the bare 400", tc.name, rec.Code, rec.Body.String())
		}
	}
}
