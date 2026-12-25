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
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// An organization's audit-log key (w1/m657, ADR115 D11) passes the dispatch
// gate on exactly Render's two audit-log reads. Every other live REST, GraphQL
// and MCP operation refuses it with a scoped key's refusal, whatever that
// operation asks of a scoped key (core.KeyAnyGrant included), and so does an
// operation added later.
func TestOrganizationKeyPassesOnlyTheAuditLogReads(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	grants.set("org-key", core.OrganizationKeyGrant("org-a"))
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "org-key", ClientID: "org-key", Method: core.MethodOAuth2})

	live := liveScopeOperations(t)
	var passed []string
	for _, op := range live {
		err := srv.requireScopeClass(ctx, op)
		if err == nil {
			passed = append(passed, op)
			continue
		}
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode || !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s refused the org key with %v, want 403 %s", op, err, core.KeyPermissionDeniedCode)
			continue
		}
		// What the key can do, never a permission it could not hold (w1/169).
		if coded.Error() != organizationKeyRefusalMessage {
			t.Errorf("%s refused the org key with %q, want %q", op, coded.Error(), organizationKeyRefusalMessage)
		}
	}
	slices.Sort(passed)
	want := organizationKeyOperations()
	if !slices.Equal(passed, want) {
		t.Fatalf("the org key passed %v, want exactly %v", passed, want)
	}
	if err := srv.requireScopeClass(ctx, "REST GET /v1/brand-new"); err == nil {
		t.Error("an operation added later let the org key through")
	}
	// A GraphQL document is one decision over every top-level field, so a
	// permitted name cannot carry a refused one.
	if err := srv.requireKeyGrant(ctx, "REST GET /v1/owners/{ownerId}/audit-logs", "GQL Query.auditLogs"); err == nil {
		t.Error("a document mixing an allowed and a refused operation passed")
	}
}

// Through REST the same: the two reads reach their handlers, the rest is
// refused before any handler runs.
func TestOrganizationKeyRESTRefusal(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	grants.set("org-key", core.OrganizationKeyGrant("org-a"))
	key := core.Identity{Subject: "org-key", ClientID: "org-key", Method: core.MethodOAuth2}
	for _, path := range []string{"/v1/services", "/v1/users", "/v1/owners", "/v1/api-keys"} {
		if status, body := restAs(t, srv, key, "GET", path, ""); !grantRefused(status, body) {
			t.Errorf("GET %s with the org key = %d %v, want the scoped-key refusal", path, status, body)
		}
	}
	// The audit-log route is let through the gate; with no audit store here
	// its handler answers unavailable, never the gate's refusal.
	if status, body := restAs(t, srv, key, "GET", "/v1/owners/tea-a/audit-logs", ""); grantRefused(status, body) {
		t.Errorf("the workspace audit log refused the org key at the gate: %d %v", status, body)
	}
}

// An org grant covers no catalog action, not even one any key may call, so
// a field-level projection or a stream's watchdog that asks the grant refuses
// it too.
func TestOrganizationKeyGrantAllowsNothing(t *testing.T) {
	g := core.OrganizationKeyGrant("org-a")
	for _, actions := range [][]core.KeyAction{{core.KeyAnyGrant}, {core.KeyAuditLogsView}, {core.KeyNoGrant}, nil} {
		if g.Allows(actions...) {
			t.Errorf("an org grant allows %v", actions)
		}
	}
}

// organizationKeyOperations is every operation an organization's audit-log key
// may call, sorted.
func organizationKeyOperations() []string {
	var out []string
	for op, action := range actionsByOp {
		if action.organizationKey {
			out = append(out, op)
		}
	}
	slices.Sort(out)
	return out
}

// The refusal an org key meets says what the key can do (w1/169): on REST
// GET /v1/users, GraphQL workspaces and MCP list_workspaces, which every
// workspace key may call, it named "none" before. The status, the code and
// the required list are a scoped key's, and a workspace key's refusal of the
// same calls is unchanged.
func TestOrganizationKeyRefusalSaysWhatTheKeyCanDo(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	org := keyOf("org-key")
	grants.set(org.Subject, core.OrganizationKeyGrant("org-a"))
	clearAll := keyOf("key-clear-all") // Render's "Clear all": no permission
	grants.set(clearAll.Subject, grantOf())

	for _, route := range organizationKeyOperations() {
		if !strings.Contains(organizationKeyRefusalMessage, strings.TrimPrefix(route, "REST ")) {
			t.Errorf("the org key's refusal does not name %s: %q", route, organizationKeyRefusalMessage)
		}
	}

	t.Run("REST", func(t *testing.T) {
		for _, path := range []string{"/v1/users", "/v1/owners", "/v1/owners/tea-a", "/v1/services"} {
			status, body := restAs(t, srv, org, http.MethodGet, path, "")
			if !grantRefused(status, body) || body["message"] != organizationKeyRefusalMessage {
				t.Errorf("GET %s with the org key = %d %v, want 403 %s with %q", path, status, body, core.KeyPermissionDeniedCode, organizationKeyRefusalMessage)
			}
		}
		_, body := restAs(t, srv, org, http.MethodGet, "/v1/users", "")
		params, _ := body["params"].(map[string]any)
		if required, _ := params["required"].([]any); !slices.Equal(required, []any{string(core.KeyAnyGrant)}) {
			t.Errorf("the org key's refusal of GET /v1/users requires %v, want the scoped key's [%s]", params["required"], core.KeyAnyGrant)
		}
		if status, body := restAs(t, srv, clearAll, http.MethodGet, "/v1/users", ""); grantRefused(status, body) {
			t.Errorf("a Clear all workspace key was refused GET /v1/users: %v", body)
		}
		want := core.NewKeyPermissionDeniedError(actionsByOp["REST GET /v1/services"].key).Error()
		if status, body := restAs(t, srv, clearAll, http.MethodGet, "/v1/services", ""); !grantRefused(status, body) || body["message"] != want {
			t.Errorf("GET /v1/services with a Clear all workspace key = %d %v, want 403 with %q", status, body, want)
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		out := graphqlDo(t, srv, org, `{ workspaces { id } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || graphqlMessage(out) != organizationKeyRefusalMessage {
			t.Errorf("workspaces with the org key = %v, want %s with %q", out, core.KeyPermissionDeniedCode, organizationKeyRefusalMessage)
		}
		if out := graphqlDo(t, srv, clearAll, `{ workspaces { id } }`); graphqlCode(out) == core.KeyPermissionDeniedCode {
			t.Errorf("a Clear all workspace key was refused workspaces: %v", out)
		}
		want := core.NewKeyPermissionDeniedError(actionsByOp["GQL Query.services"].key).Error()
		if out := graphqlDo(t, srv, clearAll, `{ services { id } }`); graphqlCode(out) != core.KeyPermissionDeniedCode || graphqlMessage(out) != want {
			t.Errorf("services with a Clear all workspace key = %v, want %q", out, want)
		}
	})

	t.Run("MCP", func(t *testing.T) {
		res := mcpCall(t, srv, org, "list_workspaces", map[string]any{})
		if !res.IsError || !strings.Contains(mcpText(res), organizationKeyRefusalMessage) {
			t.Errorf("list_workspaces with the org key = %s, want %q", mcpText(res), organizationKeyRefusalMessage)
		}
		if res := mcpCall(t, srv, clearAll, "list_workspaces", map[string]any{}); strings.Contains(mcpText(res), "not granted") {
			t.Errorf("a Clear all workspace key was refused list_workspaces: %s", mcpText(res))
		}
		want := core.NewKeyPermissionDeniedError(actionsByOp["MCP list_services"].key).Error()
		if res := mcpCall(t, srv, clearAll, "list_services", map[string]any{}); !res.IsError || !strings.Contains(mcpText(res), want) {
			t.Errorf("list_services with a Clear all workspace key = %s, want %q", mcpText(res), want)
		}
	})
}

// A workspace key's refusal of every live operation is unchanged by the org
// key's message: it names what the operation needs, or says no key may.
func TestWorkspaceKeyRefusalNamesWhatTheOperationNeeds(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	clearAll := keyOf("key-clear-all")
	grants.set(clearAll.Subject, grantOf())
	ctx := core.WithIdentity(context.Background(), clearAll)
	for _, op := range liveScopeOperations(t) {
		err := srv.requireKeyGrant(ctx, op)
		if err == nil {
			continue
		}
		action, listed := actionOf(op)
		if !listed {
			t.Errorf("no row of apiActions lists %s", op)
			continue
		}
		want := core.NewKeyPermissionDeniedError(newKeyGrantCheck(op, "").required()).Error()
		if action.refusesEveryKey() {
			want = core.ErrAPIKeyRefused.Error()
		}
		if err.Error() != want {
			t.Errorf("%s refused a Clear all workspace key with %q, want %q", op, err.Error(), want)
		}
	}
}
