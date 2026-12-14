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
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func assertSessionRequiredErr(t *testing.T, label string, err error) {
	t.Helper()
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("%s = %v, want core.ErrForbidden (%s)", label, err, CodeSessionRequired)
	}
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != CodeSessionRequired {
		t.Fatalf("%s = %v, want CodedError %q", label, err, CodeSessionRequired)
	}
}

func newSessionTestService(t *testing.T, authz core.Checker) (*Service, *fakeStore, string) {
	t.Helper()
	st := newFakeStore()
	const selID = "gcs-pending-1"
	if err := st.CreateGitHubClaimSelection(context.Background(), store.GitHubClaimSelection{
		ID:          selID,
		WorkspaceID: core.DefaultTenant,
		Subject:     testCallerSubject,
		Candidates: []store.GitHubClaimCandidate{
			{InstallationID: 42, AccountLogin: "octo"},
			{InstallationID: 43, AccountLogin: "other-org"},
		},
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}); err != nil {
		t.Fatalf("seed selection: %v", err)
	}
	st.conns = append(st.conns, store.GitConnection{
		WorkspaceID:    core.DefaultTenant,
		InstallationID: 7,
		AccountLogin:   "existing-org",
	})
	svc := &Service{
		Base:        &core.Base{Namespace: "default", Authz: authz},
		GitHub:      &fakeClient{login: "octo", repos: []Repo{{ID: 1, FullName: "octo/app", Private: true}}},
		Store:       st,
		Verifier:    &fakeVerifier{ok: true},
		StateSecret: []byte("test-only-high-entropy-state-secret"),
	}
	return svc, st, selID
}

// TestBrowserOnlyGitHubVerbsRejectNonSessionCallers pins w34-routine/191:
// StartConnect, StartClaim, GetClaimSelection, and SelectClaim must refuse API
// keys, OAuth tokens, non-human session identities, delegated identities, and
// anonymous callers with 403 GIT_SESSION_REQUIRED across service, REST, and
// GraphQL — minting zero connect transactions and leaving pending selections
// intact — while signed-in browser sessions keep succeeding and API keys can
// still read connections/repos and disconnect.
func TestBrowserOnlyGitHubVerbsRejectNonSessionCallers(t *testing.T) {
	nonBrowserCallers := []struct {
		name string
		ctx  context.Context
	}{
		{
			name: "API key",
			ctx: core.WithIdentity(context.Background(), core.Identity{
				Subject:  "api-key-client-uuid",
				ClientID: "api-key-client-uuid",
				Method:   core.MethodOAuth2,
				Human:    false,
			}),
		},
		{
			name: "human OAuth token with write scope",
			ctx: core.WithIdentity(context.Background(), core.Identity{
				Subject:         testCallerSubject,
				ClientID:        "third-party-client",
				Method:          core.MethodOAuth2,
				Human:           true,
				CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
			}),
		},
		{
			name: "background synthetic session",
			ctx: core.WithIdentity(context.Background(), core.Identity{
				Subject: testCallerSubject,
				Method:  core.MethodSession,
				Human:   false,
			}),
		},
		{
			name: "delegated S3 key",
			ctx: core.WithIdentity(context.Background(), core.Identity{
				Subject:      testCallerSubject,
				Method:       core.MethodS3Key,
				Human:        true,
				AuditSubject: "sak-1",
			}),
		},
		{
			name: "delegated session with AuditSubject",
			ctx: core.WithIdentity(context.Background(), core.Identity{
				Subject:      testCallerSubject,
				Method:       core.MethodSession,
				Human:        true,
				AuditSubject: "sak-1",
			}),
		},
	}

	adminAuthz := allowChecker{core.RelCanManage: true, core.RelCanView: true, core.RelCanCreate: true}

	t.Run("service verbs refuse non-browser callers and mint zero transactions", func(t *testing.T) {
		for _, tc := range nonBrowserCallers {
			t.Run(tc.name, func(t *testing.T) {
				svc, st, selID := newSessionTestService(t, adminAuthz)

				_, err := svc.StartConnect(tc.ctx, "")
				assertSessionRequiredErr(t, "StartConnect", err)

				_, err = svc.StartClaim(tc.ctx, "", ClaimOptions{})
				assertSessionRequiredErr(t, "StartClaim", err)

				_, err = svc.GetClaimSelection(tc.ctx, "", selID)
				assertSessionRequiredErr(t, "GetClaimSelection", err)

				_, err = svc.SelectClaim(tc.ctx, "", selID, 42)
				assertSessionRequiredErr(t, "SelectClaim", err)

				if len(st.txns) != 0 {
					t.Errorf("non-browser calls minted %d transactions, want 0", len(st.txns))
				}
				if _, ok := st.selections[selID]; !ok {
					t.Error("non-browser SelectClaim consumed pending selection")
				}
				if len(st.conns) != 1 {
					t.Errorf("connections count = %d, want unchanged 1", len(st.conns))
				}
			})
		}
	})

	t.Run("REST routes refuse non-browser callers with 403 GIT_SESSION_REQUIRED", func(t *testing.T) {
		for _, tc := range nonBrowserCallers {
			t.Run(tc.name, func(t *testing.T) {
				svc, st, selID := newSessionTestService(t, adminAuthz)
				m := mux(svc)

				calls := []struct{ method, path string }{
					{http.MethodPost, "/v1/git/connect"},
					{http.MethodPost, "/v1/git/claim"},
					{http.MethodPost, "/v1/git/claim?chooser=bogus"},
					{http.MethodGet, "/v1/git/claim/selections/" + selID},
					{http.MethodPost, "/v1/git/claim/selections/" + selID + "?installationId=42"},
					{http.MethodPost, "/v1/git/claim/selections/" + selID},
				}
				for _, c := range calls {
					req := httptest.NewRequest(c.method, c.path, nil).WithContext(tc.ctx)
					rec := httptest.NewRecorder()
					m.ServeHTTP(rec, req)
					if rec.Code != http.StatusForbidden {
						t.Errorf("%s %s = %d %s, want 403", c.method, c.path, rec.Code, rec.Body.String())
						continue
					}
					var body map[string]any
					if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
						t.Errorf("%s %s decode body: %v (%s)", c.method, c.path, err, rec.Body.String())
						continue
					}
					if body["code"] != CodeSessionRequired {
						t.Errorf("%s %s code = %v, want %q", c.method, c.path, body["code"], CodeSessionRequired)
					}
				}
				if len(st.txns) != 0 {
					t.Errorf("REST calls minted %d transactions, want 0", len(st.txns))
				}
				if _, ok := st.selections[selID]; !ok {
					t.Error("REST SelectClaim consumed pending selection")
				}
			})
		}
	})

	t.Run("GraphQL resolvers refuse non-browser callers with GIT_SESSION_REQUIRED", func(t *testing.T) {
		for _, tc := range nonBrowserCallers {
			t.Run(tc.name, func(t *testing.T) {
				svc, st, selID := newSessionTestService(t, adminAuthz)
				schema, err := graphql.NewSchema(graphql.SchemaConfig{
					Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
					Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
				})
				if err != nil {
					t.Fatal(err)
				}
				docs := []string{
					`mutation { connectGit { connected installUrl } }`,
					`mutation { claimGit { claimUrl } }`,
					`query { gitClaimSelection(id: "` + selID + `") { id candidates { installationId } } }`,
					`mutation { selectGitClaim(selectionId: "` + selID + `", installationId: 42) { connected installationId } }`,
				}
				for _, doc := range docs {
					res := graphql.Do(graphql.Params{Schema: schema, Context: tc.ctx, RequestString: doc})
					if len(res.Errors) != 1 {
						t.Errorf("%s errors = %v, want 1", doc, res.Errors)
						continue
					}
					if got, _ := res.Errors[0].Extensions["code"].(string); got != CodeSessionRequired {
						t.Errorf("%s extensions.code = %q (err=%v), want %q", doc, got, res.Errors[0].Message, CodeSessionRequired)
					}
				}
				if len(st.txns) != 0 {
					t.Errorf("GraphQL calls minted %d transactions, want 0", len(st.txns))
				}
				if _, ok := st.selections[selID]; !ok {
					t.Error("GraphQL selectGitClaim consumed pending selection")
				}
			})
		}
	})

	t.Run("anonymous caller without Authz gets GIT_SESSION_REQUIRED", func(t *testing.T) {
		svc, st, selID := newSessionTestService(t, nil)
		_, err := svc.StartConnect(context.Background(), "")
		assertSessionRequiredErr(t, "anonymous StartConnect", err)
		_, err = svc.StartClaim(context.Background(), "", ClaimOptions{})
		assertSessionRequiredErr(t, "anonymous StartClaim", err)
		_, err = svc.GetClaimSelection(context.Background(), "", selID)
		assertSessionRequiredErr(t, "anonymous GetClaimSelection", err)
		_, err = svc.SelectClaim(context.Background(), "", selID, 42)
		assertSessionRequiredErr(t, "anonymous SelectClaim", err)
		if len(st.txns) != 0 {
			t.Errorf("anonymous calls minted %d transactions, want 0", len(st.txns))
		}
	})

	t.Run("unauthorized API key gets bare Forbidden before session check", func(t *testing.T) {
		svc, _, selID := newSessionTestService(t, allowChecker{core.RelCanView: true})
		apiKeyCtx := nonBrowserCallers[0].ctx
		m := mux(svc)
		for _, c := range []struct{ method, path string }{
			{http.MethodPost, "/v1/git/connect"},
			{http.MethodPost, "/v1/git/claim?chooser=bogus"},
			{http.MethodGet, "/v1/git/claim/selections/" + selID},
			{http.MethodPost, "/v1/git/claim/selections/" + selID + "?installationId=bogus"},
		} {
			req := httptest.NewRequest(c.method, c.path, nil).WithContext(apiKeyCtx)
			rec := httptest.NewRecorder()
			m.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("unauthorized %s %s = %d %s, want 403", c.method, c.path, rec.Code, rec.Body.String())
				continue
			}
			var body map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if body["code"] == CodeSessionRequired {
				t.Errorf("unauthorized %s %s leaked %q instead of bare FORBIDDEN", c.method, c.path, CodeSessionRequired)
			}
		}
	})

	t.Run("callback rejects non-session bearer without consuming the nonce", func(t *testing.T) {
		svc, st, _ := newSessionTestService(t, adminAuthz)
		state, err := svc.mintConnectState(testCallerCtx(), core.DefaultTenant, testCallerSubject, ClaimOptions{})
		if err != nil {
			t.Fatalf("mintConnectState: %v", err)
		}
		if len(st.txns) != 1 {
			t.Fatalf("seeded txns = %d, want 1", len(st.txns))
		}
		m := mux(svc)
		path := "/v1/git/callback?installation_id=42&code=oauth-code&state=" + url.QueryEscape(state)
		// Even a human OAuth token carrying the initiator's own Subject must not
		// complete or spend the browser callback's single-use nonce.
		humanOAuthCtx := nonBrowserCallers[1].ctx
		req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(humanOAuthCtx)
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("human OAuth callback = %d %s, want 403", rec.Code, rec.Body.String())
		}
		if len(st.txns) != 1 {
			t.Fatalf("human OAuth callback spent the single-use nonce (remaining=%d)", len(st.txns))
		}
		// The real browser session can still complete the untouched nonce.
		browserReq := httptest.NewRequest(http.MethodGet, path, nil).WithContext(testCallerCtx())
		browserRec := httptest.NewRecorder()
		m.ServeHTTP(browserRec, browserReq)
		if browserRec.Code != http.StatusOK {
			t.Fatalf("browser callback after rejected OAuth attempt = %d %s, want 200", browserRec.Code, browserRec.Body.String())
		}
	})

	t.Run("browser session succeeds on all four verbs and API key retains reads and disconnect", func(t *testing.T) {
		svc, st, selID := newSessionTestService(t, adminAuthz)
		browserCtx := testCallerCtx()

		if conn, err := svc.StartConnect(browserCtx, ""); err != nil || conn.InstallURL == "" {
			t.Fatalf("browser StartConnect = %+v, %v", conn, err)
		}
		if claim, err := svc.StartClaim(browserCtx, "", ClaimOptions{}); err != nil || claim.ClaimURL == "" {
			t.Fatalf("browser StartClaim = %+v, %v", claim, err)
		}
		if sel, err := svc.GetClaimSelection(browserCtx, "", selID); err != nil || len(sel.Candidates) != 2 {
			t.Fatalf("browser GetClaimSelection = %+v, %v", sel, err)
		}
		if conn, err := svc.SelectClaim(browserCtx, "", selID, 42); err != nil || conn.InstallationID != 42 {
			t.Fatalf("browser SelectClaim = %+v, %v", conn, err)
		}

		apiKeyCtx := nonBrowserCallers[0].ctx
		if conns, err := svc.ListConnections(apiKeyCtx, ""); err != nil || len(conns) != 2 {
			t.Fatalf("API key ListConnections = %+v, %v", conns, err)
		}
		if conn, err := svc.GetConnection(apiKeyCtx, ""); err != nil || !conn.Connected {
			t.Fatalf("API key GetConnection = %+v, %v", conn, err)
		}
		if repos, err := svc.ListRepos(apiKeyCtx, ""); err != nil || len(repos) == 0 {
			t.Fatalf("API key ListRepos = %+v, %v", repos, err)
		}
		if err := svc.Disconnect(apiKeyCtx, "", 42); err != nil {
			t.Fatalf("API key Disconnect(42) = %v", err)
		}
		if len(st.conns) != 1 {
			t.Fatalf("connections after API key Disconnect = %d, want 1", len(st.conns))
		}
	})
}
