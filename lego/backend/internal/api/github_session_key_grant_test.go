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
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestGitHubBrowserCeremonyKeyGrantsAndSessionEnforcement pins w34-routine/191
// end-to-end across keyPermissionOps, REST, GraphQL, MCP, and HeldWrites:
//   - All 9 browser-only GitHub connect/claim/selection/callback operations map
//     to {core.KeyNoGrant} while the 3 disconnect operations stay on
//     {core.KeyGitManage} ("Disconnect Git providers").
//   - A scoped API key (even one holding git:read_write) receives 403
//     api_key_permission_denied with required=["-"] (never naming git.manage)
//     and mints zero transactions and zero allowed audit rows.
//   - An All-permissions Admin API key passes the grant gate and is refused by
//     github.Service with 403 GIT_SESSION_REQUIRED, minting zero transactions
//     and leaving zero "allowed" ("status": "success") audit rows.
//   - A scoped API key holding git:read_write still calls disconnect and read
//     endpoints across REST, GraphQL, and MCP.
//   - A signed-in browser session still succeeds on connect, claim, selection
//     read, and selection select.
func TestGitHubBrowserCeremonyKeyGrantsAndSessionEnforcement(t *testing.T) {
	browserOnlyOps := []string{
		"GQL Mutation.claimGit",
		"GQL Mutation.connectGit",
		"GQL Mutation.selectGitClaim",
		"GQL Query.gitClaimSelection",
		"REST GET /v1/git/callback",
		"REST GET /v1/git/claim/selections/{id}",
		"REST POST /v1/git/claim",
		"REST POST /v1/git/claim/selections/{id}",
		"REST POST /v1/git/connect",
	}
	for _, op := range browserOnlyOps {
		if got := keyPermissionOps[op]; !slices.Equal(got, []core.KeyAction{core.KeyNoGrant}) {
			t.Errorf("keyPermissionOps[%q] = %v, want [%s]", op, got, core.KeyNoGrant)
		}
	}
	for _, op := range []string{
		"GQL Mutation.disconnectGit",
		"REST DELETE /v1/git/connection",
		"REST DELETE /v1/git/connections/{installationId}",
	} {
		if got := keyPermissionOps[op]; !slices.Equal(got, []core.KeyAction{core.KeyGitManage}) {
			t.Errorf("keyPermissionOps[%q] = %v, want [%s]", op, got, core.KeyGitManage)
		}
	}
	if got := core.KeyActionName(core.KeyGitManage); got != "Disconnect Git providers" {
		t.Errorf("KeyActionName(KeyGitManage) = %q, want %q", got, "Disconnect Git providers")
	}

	const (
		ws      = "tea-a"
		selID   = "gcs-pending-191"
		humanID = "human-admin"
	)
	ghStore := &callbackGitHubStore{
		connections: map[string]store.GitConnection{
			ws: {WorkspaceID: ws, InstallationID: 7, AccountLogin: "octo"},
		},
		selections: map[string]store.GitHubClaimSelection{
			selID: {
				ID:          selID,
				WorkspaceID: ws,
				Subject:     humanID,
				Candidates: []store.GitHubClaimCandidate{
					{InstallationID: 42, AccountLogin: "octo"},
					{InstallationID: 43, AccountLogin: "octo-2"},
				},
				ExpiresAt: time.Now().Add(5 * time.Minute),
			},
		},
	}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	sink := &lockedAuditSink{}
	base := &core.Base{
		Client:      fakeClient(),
		Namespace:   "default",
		Authz:       &fakeChecker{allow: true},
		Audit:       sink,
		Workspace:   coretest.Workspaces{ws},
		KeyCreators: coretest.KeyCreators{"key-git-rw": humanID, "key-all": humanID},
		KeyGrants:   grants,
	}
	srv := NewServer(base, Deps{
		GitHubClient:          callbackGitHubClient{},
		GitHubStore:           ghStore,
		GitHubInstallVerifier: callbackGitHubClient{},
		GitHubStateSecret:     []byte("test-only-high-entropy-state-secret"),
	})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	// restHeld matches the production REST stack: held audit rows + scope/key-grant gate.
	restMux := srv.restHandler()
	restHandler := withHeldAuditRows(srv.withScopeClassREST(restMux, restMux))
	restHeld := func(id core.Identity, method, path string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, nil).WithContext(core.WithIdentity(context.Background(), id))
		rec := httptest.NewRecorder()
		restHandler.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	gitRWKey := keyOf("key-git-rw")
	grants.set(gitRWKey.Subject, grantOf("git:read_write"))
	allKey := keyOf("key-all")
	grants.set(allKey.Subject, core.AllKeyGrant())
	human := core.Identity{Subject: humanID, Method: core.MethodSession, Human: true}

	wantNoGrant := []string{string(core.KeyNoGrant)}
	restBrowserCalls := []struct{ method, path string }{
		{http.MethodPost, "/v1/git/connect?ownerId=" + ws},
		{http.MethodPost, "/v1/git/claim?ownerId=" + ws},
		{http.MethodGet, "/v1/git/claim/selections/" + selID + "?ownerId=" + ws},
		{http.MethodPost, "/v1/git/claim/selections/" + selID + "?ownerId=" + ws + "&installationId=42"},
		{http.MethodGet, "/v1/git/callback?installation_id=42"},
	}
	gqlBrowserDocs := []struct{ name, doc string }{
		{"connectGit", `mutation { connectGit(ownerId: "` + ws + `") { connected installUrl } }`},
		{"claimGit", `mutation { claimGit(ownerId: "` + ws + `") { claimUrl } }`},
		{"gitClaimSelection", `query { gitClaimSelection(ownerId: "` + ws + `", id: "` + selID + `") { id } }`},
		{"selectGitClaim", `mutation { selectGitClaim(ownerId: "` + ws + `", selectionId: "` + selID + `", installationId: 42) { connected } }`},
	}

	t.Run("scoped git:read_write key gets KeyNoGrant without naming git.manage", func(t *testing.T) {
		for _, c := range restBrowserCalls {
			status, body := restHeld(gitRWKey, c.method, c.path)
			if !grantRefused(status, body) {
				t.Errorf("REST %s %s = %d %v, want 403 %s", c.method, c.path, status, body, core.KeyPermissionDeniedCode)
				continue
			}
			if got := restRequiredGrants(body); !slices.Equal(got, wantNoGrant) {
				t.Errorf("REST %s %s required = %v, want %v", c.method, c.path, got, wantNoGrant)
			}
			if msg, _ := body["message"].(string); strings.Contains(msg, "Git providers") || strings.Contains(msg, string(core.KeyGitManage)) {
				t.Errorf("REST %s %s message %q must not tell callers to grant git.manage", c.method, c.path, msg)
			}
		}
		for _, d := range gqlBrowserDocs {
			out := graphqlDo(t, srv, gitRWKey, d.doc)
			if code := graphqlCode(out); code != core.KeyPermissionDeniedCode {
				t.Errorf("GraphQL %s code = %q, want %q (%v)", d.name, code, core.KeyPermissionDeniedCode, out)
				continue
			}
			if got := graphqlRequiredGrants(out); !slices.Equal(got, wantNoGrant) {
				t.Errorf("GraphQL %s required = %v, want %v", d.name, got, wantNoGrant)
			}
		}
		if len(ghStore.txns) != 0 {
			t.Errorf("scoped key minted %d transactions, want 0", len(ghStore.txns))
		}
		if allowed := allowedVerbs(sink.take()); len(allowed) != 0 {
			t.Errorf("scoped key emitted allowed audit rows: %v", allowed)
		}
	})

	t.Run("All key gets 403 GIT_SESSION_REQUIRED with zero transactions and zero allowed audit rows", func(t *testing.T) {
		for _, c := range restBrowserCalls[:4] {
			status, body := restHeld(allKey, c.method, c.path)
			if status != http.StatusForbidden || body["code"] != github.CodeSessionRequired {
				t.Errorf("All key REST %s %s = %d %v, want 403 %s", c.method, c.path, status, body, github.CodeSessionRequired)
			}
		}
		for _, d := range gqlBrowserDocs {
			out := graphqlDo(t, srv, allKey, d.doc)
			if code := graphqlCode(out); code != github.CodeSessionRequired {
				t.Errorf("All key GraphQL %s code = %q, want %q (%v)", d.name, code, github.CodeSessionRequired, out)
			}
		}
		if len(ghStore.txns) != 0 {
			t.Errorf("All key minted %d transactions, want 0", len(ghStore.txns))
		}
		if _, ok := ghStore.selections[selID]; !ok {
			t.Error("All key consumed pending claim selection")
		}
		if allowed := allowedVerbs(sink.take()); len(allowed) != 0 {
			t.Errorf("refused All key emitted allowed audit rows: %v", allowed)
		}
	})

	t.Run("scoped git:read_write key retains reads and disconnect across REST, GraphQL, and MCP", func(t *testing.T) {
		if status, body := restHeld(gitRWKey, http.MethodGet, "/v1/git/connections?ownerId="+ws); status != http.StatusOK {
			t.Fatalf("REST GET /v1/git/connections = %d %v", status, body)
		}
		if res := mcpCall(t, srv, gitRWKey, "list_git_connections", map[string]any{}); res.IsError {
			t.Fatalf("MCP list_git_connections error: %s", mcpText(res))
		}
		if status, body := restHeld(gitRWKey, http.MethodDelete, "/v1/git/connections/7?ownerId="+ws); status != http.StatusNoContent {
			t.Fatalf("REST DELETE /v1/git/connections/7 = %d %v", status, body)
		}
		ghStore.connections[ws] = store.GitConnection{WorkspaceID: ws, InstallationID: 7, AccountLogin: "octo"}
		if out := graphqlDo(t, srv, gitRWKey, `mutation { disconnectGit(ownerId: "`+ws+`", installationId: 7) }`); out["errors"] != nil {
			t.Fatalf("GraphQL disconnectGit errors = %v", out["errors"])
		}
		sink.take()
	})

	t.Run("signed-in browser session succeeds on connect, claim, selection read, and select", func(t *testing.T) {
		if status, body := restHeld(human, http.MethodPost, "/v1/git/connect?ownerId="+ws); status != http.StatusOK || body["installUrl"] == "" {
			t.Fatalf("browser REST connect = %d %v", status, body)
		}
		if out := graphqlDo(t, srv, human, `mutation { claimGit(ownerId: "`+ws+`") { claimUrl } }`); out["errors"] != nil {
			t.Fatalf("browser GraphQL claimGit errors = %v", out["errors"])
		}
		if status, body := restHeld(human, http.MethodGet, "/v1/git/claim/selections/"+selID+"?ownerId="+ws); status != http.StatusOK {
			t.Fatalf("browser REST get selection = %d %v", status, body)
		}
		if out := graphqlDo(t, srv, human, `mutation { selectGitClaim(ownerId: "`+ws+`", selectionId: "`+selID+`", installationId: 42) { connected installationId } }`); out["errors"] != nil {
			t.Fatalf("browser GraphQL selectGitClaim errors = %v", out["errors"])
		}
		if len(ghStore.txns) != 2 {
			t.Errorf("browser connect + claim minted %d transactions, want 2", len(ghStore.txns))
		}
		allowed := allowedVerbs(sink.take())
		for _, want := range []string{"github.StartConnect", "github.StartClaim", "github.SelectClaim"} {
			if !slices.Contains(allowed, want) {
				t.Errorf("browser calls allowed audit rows = %v, want %q", allowed, want)
			}
		}
	})
}
