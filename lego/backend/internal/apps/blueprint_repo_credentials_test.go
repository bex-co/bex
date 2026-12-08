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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type countingBlueprintFetcher struct {
	inner fakeBlueprintFetcher
	calls int
}

func (f *countingBlueprintFetcher) ResolveBlueprintCommit(ctx context.Context, tenantID, repo, branch string) (string, error) {
	f.calls++
	return f.inner.ResolveBlueprintCommit(ctx, tenantID, repo, branch)
}

func (f *countingBlueprintFetcher) FetchBlueprintFileAtCommit(ctx context.Context, tenantID, repo, commit, filePath string) (string, error) {
	f.calls++
	return f.inner.FetchBlueprintFileAtCommit(ctx, tenantID, repo, commit, filePath)
}

// TestParseBlueprintRepoURLRefusesEmbeddedCredentials pins w34-routine/087:
// parseBlueprintRepoURL must reject embedded credentials on https:// and ssh://
// URLs without echoing the secret, while keeping clean HTTPS and ssh://git@
// URLs working.
func TestParseBlueprintRepoURLRefusesEmbeddedCredentials(t *testing.T) {
	const secret = "fake_pat_qa_000"
	for _, raw := range []string{
		"https://user:" + secret + "@github.com/bex-co/bex",
		"https://" + secret + "@github.com/bex-co/bex",
		"https://@github.com/bex-co/bex",
		"ssh://user:" + secret + "@github.com/bex-co/bex.git",
		"ssh://git:" + secret + "@github.com/bex-co/bex.git",
		"ssh://" + secret + "@github.com/bex-co/bex.git",
	} {
		gotURL, gotName, err := parseBlueprintRepoURL(raw)
		if !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("parseBlueprintRepoURL(%q) = (%q, %q, %v); want core.ErrBadRequest", raw, gotURL, gotName, err)
			continue
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("parseBlueprintRepoURL(%q) error echoed secret: %q", raw, err.Error())
		}
		if !strings.Contains(err.Error(), store.RepoRule) {
			t.Errorf("parseBlueprintRepoURL(%q) error = %q, want store.RepoRule %q", raw, err.Error(), store.RepoRule)
		}
	}

	for _, tc := range []struct {
		raw, wantURL, wantName string
	}{
		{"https://github.com/org/repo", "https://github.com/org/repo", "repo"},
		{"ssh://git@github.com/org/repo.git", "https://github.com/org/repo.git", "repo"},
		{"ssh://git@github.com:22/org/repo.git", "https://github.com/org/repo.git", "repo"},
	} {
		gotURL, gotName, err := parseBlueprintRepoURL(tc.raw)
		if err != nil || gotURL != tc.wantURL || gotName != tc.wantName {
			t.Errorf("parseBlueprintRepoURL(%q) = (%q, %q, %v); want (%q, %q, nil)", tc.raw, gotURL, gotName, err, tc.wantURL, tc.wantName)
		}
	}
}

// TestBlueprintCreatePreviewAndDeployRejectEmbeddedCredentialsAcrossSurfaces
// pins w34-routine/087 across MCP, REST, GraphQL, and Service entry points:
// every Blueprint create/preview/deploy verb rejects embedded credentials with
// 400 bad request, echoes no secret, calls no GitFetcher, and writes no row.
func TestBlueprintCreatePreviewAndDeployRejectEmbeddedCredentialsAcrossSurfaces(t *testing.T) {
	const secret = "fake_pat_qa_000"
	badRepos := []struct {
		name string
		repo string
	}{
		{"user and token", "https://user:" + secret + "@github.com/org/repo"},
		{"token only", "https://" + secret + "@github.com/org/repo"},
	}

	newEnv := func(t *testing.T) (*Service, *fakeBlueprintStore, *countingBlueprintFetcher, context.Context, *http.ServeMux, graphql.Schema, *mcp.ClientSession) {
		t.Helper()
		svc, st, ctx := newOnboardingService(t, onboardingManifest)
		fetcher := &countingBlueprintFetcher{inner: fakeBlueprintFetcher{contents: onboardingManifest}}
		svc.GitFetcher = fetcher
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		schema := mustSchema(t, svc)
		srv := mcp.NewServer(&mcp.Implementation{Name: "bp-cred-test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		serverT, clientT := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(ctx, serverT, nil); err != nil {
			t.Fatal(err)
		}
		mc, err := mcp.NewClient(&mcp.Implementation{Name: "bp-cred-test", Version: "0"}, nil).Connect(ctx, clientT, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = mc.Close() })
		return svc, st, fetcher, ctx, mux, schema, mc
	}

	assertNoSideEffects := func(t *testing.T, st *fakeBlueprintStore, fetcher *countingBlueprintFetcher) {
		t.Helper()
		if fetcher.calls != 0 {
			t.Fatalf("GitFetcher called %d times, want 0", fetcher.calls)
		}
		if len(st.blueprints) != 0 {
			t.Fatalf("stored %d blueprints, want 0", len(st.blueprints))
		}
	}

	for _, tc := range badRepos {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("MCP create_blueprint", func(t *testing.T) {
				_, st, fetcher, ctx, _, _, mc := newEnv(t)
				res, err := mc.CallTool(ctx, &mcp.CallToolParams{
					Name: "create_blueprint",
					Arguments: map[string]any{
						"name":    "bp-cred",
						"repoUrl": tc.repo,
						"branch":  "main",
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				if !res.IsError {
					t.Fatalf("create_blueprint succeeded, want error: %+v", res)
				}
				msg := mcpResultText(res)
				if !strings.Contains(msg, store.RepoRule) || strings.Contains(msg, secret) {
					t.Fatalf("create_blueprint error = %q, want store.RepoRule without secret", msg)
				}
				assertNoSideEffects(t, st, fetcher)
			})

			t.Run("REST POST /v1/blueprints planned", func(t *testing.T) {
				_, st, fetcher, ctx, mux, _, _ := newEnv(t)
				body, _ := json.Marshal(map[string]any{
					"name":    "bp-cred-rest",
					"ownerId": "tea-a",
					"source":  map[string]any{"repo": tc.repo, "branch": "main"},
				})
				req := httptest.NewRequest(http.MethodPost, "/v1/blueprints", bytes.NewReader(body)).WithContext(ctx)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("POST /v1/blueprints (planned) status = %d body = %s, want 400", rec.Code, rec.Body.String())
				}
				if !strings.Contains(rec.Body.String(), store.RepoRule) || strings.Contains(rec.Body.String(), secret) {
					t.Fatalf("body = %q, want store.RepoRule without secret", rec.Body.String())
				}
				assertNoSideEffects(t, st, fetcher)
			})

			t.Run("REST POST /v1/blueprints legacy", func(t *testing.T) {
				_, st, fetcher, ctx, mux, _, _ := newEnv(t)
				body, _ := json.Marshal(map[string]any{
					"name":    "bp-cred-legacy",
					"ownerId": "tea-a",
					"repo":    tc.repo,
					"branch":  "main",
				})
				req := httptest.NewRequest(http.MethodPost, "/v1/blueprints", bytes.NewReader(body)).WithContext(ctx)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("POST /v1/blueprints (legacy) status = %d body = %s, want 400", rec.Code, rec.Body.String())
				}
				if !strings.Contains(rec.Body.String(), store.RepoRule) || strings.Contains(rec.Body.String(), secret) {
					t.Fatalf("body = %q, want store.RepoRule without secret", rec.Body.String())
				}
				assertNoSideEffects(t, st, fetcher)
			})

			t.Run("GraphQL createPlannedBlueprint", func(t *testing.T) {
				_, st, fetcher, ctx, _, schema, _ := newEnv(t)
				res := graphql.Do(graphql.Params{
					Schema:  schema,
					Context: ctx,
					RequestString: `mutation($o:String!,$n:String!,$r:String!){
						createPlannedBlueprint(ownerId:$o, name:$n, repo:$r, branch:"main"){ blueprint { id repo } planningOutcome }
					}`,
					VariableValues: map[string]any{"o": "tea-a", "n": "bp-cred-gql", "r": tc.repo},
				})
				if len(res.Errors) == 0 {
					t.Fatalf("createPlannedBlueprint succeeded: %+v", res.Data)
				}
				msg := res.Errors[0].Message
				if !strings.Contains(msg, store.RepoRule) || strings.Contains(msg, secret) {
					t.Fatalf("error = %q, want store.RepoRule without secret", msg)
				}
				assertNoSideEffects(t, st, fetcher)
			})

			t.Run("GraphQL createBlueprint", func(t *testing.T) {
				_, st, fetcher, ctx, _, schema, _ := newEnv(t)
				res := graphql.Do(graphql.Params{
					Schema:  schema,
					Context: ctx,
					RequestString: `mutation($o:String!,$n:String!,$r:String!){
						createBlueprint(ownerId:$o, name:$n, repo:$r, branch:"main"){ id repo }
					}`,
					VariableValues: map[string]any{"o": "tea-a", "n": "bp-cred-gql-legacy", "r": tc.repo},
				})
				if len(res.Errors) == 0 {
					t.Fatalf("createBlueprint succeeded: %+v", res.Data)
				}
				msg := res.Errors[0].Message
				if !strings.Contains(msg, store.RepoRule) || strings.Contains(msg, secret) {
					t.Fatalf("error = %q, want store.RepoRule without secret", msg)
				}
				assertNoSideEffects(t, st, fetcher)
			})

			t.Run("Service CreateBlueprint", func(t *testing.T) {
				svc, st, fetcher, ctx, _, _, _ := newEnv(t)
				_, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{
					Name:   "bp-cred-direct",
					Repo:   tc.repo,
					Branch: "main",
				})
				if !errors.Is(err, core.ErrBadRequest) {
					t.Fatalf("CreateBlueprint err = %v, want core.ErrBadRequest", err)
				}
				if !strings.Contains(err.Error(), store.RepoRule) || strings.Contains(err.Error(), secret) {
					t.Fatalf("err = %q, want store.RepoRule without secret", err.Error())
				}
				assertNoSideEffects(t, st, fetcher)
			})

			t.Run("Service DeployStack", func(t *testing.T) {
				svc, st, fetcher, ctx, _, _, _ := newEnv(t)
				_, err := svc.DeployStack(ctx, DeployRequest{
					OwnerID:  "tea-a",
					Repo:     tc.repo,
					Branch:   "main",
					Manifest: recreateManifest,
				})
				if !errors.Is(err, core.ErrBadRequest) {
					t.Fatalf("DeployStack err = %v, want core.ErrBadRequest", err)
				}
				if !strings.Contains(err.Error(), store.RepoRule) || strings.Contains(err.Error(), secret) {
					t.Fatalf("err = %q, want store.RepoRule without secret", err.Error())
				}
				assertNoSideEffects(t, st, fetcher)
			})

			t.Run("MCP preview_blueprint", func(t *testing.T) {
				_, st, fetcher, ctx, _, _, mc := newEnv(t)
				res, err := mc.CallTool(ctx, &mcp.CallToolParams{
					Name: "preview_blueprint",
					Arguments: map[string]any{
						"repo":   tc.repo,
						"branch": "main",
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				if !res.IsError {
					t.Fatalf("preview_blueprint succeeded, want error: %+v", res)
				}
				msg := mcpResultText(res)
				if !strings.Contains(msg, store.RepoRule) || strings.Contains(msg, secret) {
					t.Fatalf("preview_blueprint error = %q, want store.RepoRule without secret", msg)
				}
				assertNoSideEffects(t, st, fetcher)
			})

			t.Run("REST POST /v1/blueprints/preview", func(t *testing.T) {
				_, st, fetcher, ctx, mux, _, _ := newEnv(t)
				body, _ := json.Marshal(map[string]any{
					"ownerId": "tea-a",
					"repo":    tc.repo,
					"branch":  "main",
				})
				req := httptest.NewRequest(http.MethodPost, "/v1/blueprints/preview", bytes.NewReader(body)).WithContext(ctx)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("POST /v1/blueprints/preview status = %d body = %s, want 400", rec.Code, rec.Body.String())
				}
				if !strings.Contains(rec.Body.String(), store.RepoRule) || strings.Contains(rec.Body.String(), secret) {
					t.Fatalf("body = %q, want store.RepoRule without secret", rec.Body.String())
				}
				assertNoSideEffects(t, st, fetcher)
			})

			t.Run("GraphQL blueprintPreview", func(t *testing.T) {
				_, st, fetcher, ctx, _, schema, _ := newEnv(t)
				res := graphql.Do(graphql.Params{
					Schema:  schema,
					Context: ctx,
					RequestString: `query($o:String!,$r:String!){
						blueprintPreview(ownerId:$o, repo:$r, branch:"main"){ found error }
					}`,
					VariableValues: map[string]any{"o": "tea-a", "r": tc.repo},
				})
				if len(res.Errors) == 0 {
					t.Fatalf("blueprintPreview succeeded: %+v", res.Data)
				}
				msg := res.Errors[0].Message
				if !strings.Contains(msg, store.RepoRule) || strings.Contains(msg, secret) {
					t.Fatalf("error = %q, want store.RepoRule without secret", msg)
				}
				assertNoSideEffects(t, st, fetcher)
			})
		})
	}

	// Positive controls: valid HTTPS and GitHub SSH URLs still create and preview.
	for _, tc := range []struct {
		name     string
		repo     string
		wantRepo string
	}{
		{"https", "https://github.com/org/repo", "https://github.com/org/repo"},
		{"ssh", "ssh://git@github.com/org/repo.git", "https://github.com/org/repo.git"},
	} {
		t.Run("valid_"+tc.name, func(t *testing.T) {
			svc, _, fetcher, ctx, _, _, mc := newEnv(t)
			res, err := mc.CallTool(ctx, &mcp.CallToolParams{
				Name: "create_blueprint",
				Arguments: map[string]any{
					"name":    "bp-ok",
					"repoUrl": tc.repo,
					"branch":  "main",
				},
			})
			if err != nil || res.IsError {
				t.Fatalf("create_blueprint(%q) failed: err=%v text=%q", tc.repo, err, mcpResultText(res))
			}
			var out map[string]any
			raw, _ := json.Marshal(res.StructuredContent)
			_ = json.Unmarshal(raw, &out)
			bp := out["blueprint"].(map[string]any)
			if bp["repo"] != tc.wantRepo {
				t.Fatalf("blueprint.repo = %v, want %q", bp["repo"], tc.wantRepo)
			}
			p, err := svc.PreviewBlueprint(ctx, "tea-a", tc.repo, "main", "", "")
			if err != nil || !p.Found {
				t.Fatalf("PreviewBlueprint(%q) = %+v, %v; want found", tc.repo, p, err)
			}
			if fetcher.calls == 0 {
				t.Fatalf("expected GitFetcher to be called for valid repo %q", tc.repo)
			}
		})
	}
}

// TestBlueprintReadsRedactLegacyRepoUserinfoAcrossSurfaces pins w34-routine/087's
// read-side defense in depth: a legacy Blueprint row persisted with embedded
// credentials is redacted by toBlueprintView across MCP, REST, and GraphQL.
func TestBlueprintReadsRedactLegacyRepoUserinfoAcrossSurfaces(t *testing.T) {
	const secret = "fake_pat_qa_000"
	const wantClean = "https://github.com/bex-co/bex"

	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	syncedAt := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)

	legacyID1 := ids.New(ids.Blueprint)
	legacyPub1 := ids.BlueprintPublicID(legacyID1)
	st.blueprints[legacyID1] = store.Blueprint{
		ID:         legacyID1,
		TenantID:   "tea-a",
		Name:       "legacy-user-pass",
		Repo:       "https://user:" + secret + "@github.com/bex-co/bex",
		Branch:     "main",
		Path:       CanonicalBlueprintFilename,
		Status:     store.BlueprintStatusInSync,
		LastSyncAt: &syncedAt,
	}

	legacyID2 := ids.New(ids.Blueprint)
	legacyPub2 := ids.BlueprintPublicID(legacyID2)
	st.blueprints[legacyID2] = store.Blueprint{
		ID:         legacyID2,
		TenantID:   "tea-a",
		Name:       "legacy-token-only",
		Repo:       " https://" + secret + "@github.com/bex-co/bex ",
		Branch:     "main",
		Path:       CanonicalBlueprintFilename,
		Status:     store.BlueprintStatusInSync,
		LastSyncAt: &syncedAt,
	}

	// Direct toBlueprintView check.
	if got := toBlueprintView(st.blueprints[legacyID1]).Repo; got != wantClean {
		t.Fatalf("toBlueprintView(user:token).Repo = %q, want %q", got, wantClean)
	}
	if got := toBlueprintView(st.blueprints[legacyID2]).Repo; got != wantClean {
		t.Fatalf("toBlueprintView(token).Repo = %q, want %q", got, wantClean)
	}

	// MCP get_blueprint and list_blueprints.
	srv := mcp.NewServer(&mcp.Implementation{Name: "bp-redact-test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	mc, err := mcp.NewClient(&mcp.Implementation{Name: "bp-redact-test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mc.Close() })

	for _, pubID := range []string{legacyPub1, legacyPub2} {
		res, err := mc.CallTool(ctx, &mcp.CallToolParams{
			Name:      "get_blueprint",
			Arguments: map[string]any{"blueprintId": pubID},
		})
		if err != nil || res.IsError {
			t.Fatalf("MCP get_blueprint(%s): err=%v res=%+v", pubID, err, res)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		if strings.Contains(string(raw), secret) {
			t.Fatalf("MCP get_blueprint(%s) leaked secret: %s", pubID, raw)
		}
		var detail map[string]any
		_ = json.Unmarshal(raw, &detail)
		if detail["repo"] != wantClean {
			t.Fatalf("MCP get_blueprint(%s).repo = %v, want %q", pubID, detail["repo"], wantClean)
		}
	}

	listRes, err := mc.CallTool(ctx, &mcp.CallToolParams{Name: "list_blueprints", Arguments: map[string]any{}})
	if err != nil || listRes.IsError {
		t.Fatalf("MCP list_blueprints: err=%v res=%+v", err, listRes)
	}
	listText := mcpResultText(listRes)
	if strings.Contains(listText, secret) || !strings.Contains(listText, wantClean) {
		t.Fatalf("MCP list_blueprints = %s, want redacted %q without secret", listText, wantClean)
	}

	// REST GET /v1/blueprints and GET /v1/blueprints/{id}.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	req := httptest.NewRequest(http.MethodGet, "/v1/blueprints?ownerId=tea-a", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST GET /v1/blueprints status = %d body = %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), secret) || !strings.Contains(rec.Body.String(), wantClean) {
		t.Fatalf("REST GET /v1/blueprints = %s, want redacted %q without secret", rec.Body.String(), wantClean)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/blueprints/"+legacyPub1+"?ownerId=tea-a", nil).WithContext(ctx)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST GET /v1/blueprints/{id} status = %d body = %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), secret) || !strings.Contains(rec.Body.String(), wantClean) {
		t.Fatalf("REST GET /v1/blueprints/{id} = %s, want redacted %q without secret", rec.Body.String(), wantClean)
	}

	// GraphQL blueprint and blueprints.
	schema := mustSchema(t, svc)
	gqlList := graphql.Do(graphql.Params{
		Schema:         schema,
		Context:        ctx,
		RequestString:  `query($o:String!){ blueprints(ownerId:$o){ id repo } }`,
		VariableValues: map[string]any{"o": "tea-a"},
	})
	if len(gqlList.Errors) > 0 {
		t.Fatalf("GraphQL blueprints errors: %v", gqlList.Errors)
	}
	rawGQL, _ := json.Marshal(gqlList.Data)
	if strings.Contains(string(rawGQL), secret) || !strings.Contains(string(rawGQL), wantClean) {
		t.Fatalf("GraphQL blueprints = %s, want redacted %q without secret", rawGQL, wantClean)
	}

	gqlGet := graphql.Do(graphql.Params{
		Schema:         schema,
		Context:        ctx,
		RequestString:  `query($id:String!,$o:String!){ blueprint(id:$id, ownerId:$o){ id repo } }`,
		VariableValues: map[string]any{"id": legacyPub1, "o": "tea-a"},
	})
	if len(gqlGet.Errors) > 0 {
		t.Fatalf("GraphQL blueprint errors: %v", gqlGet.Errors)
	}
	rawGQL, _ = json.Marshal(gqlGet.Data)
	if strings.Contains(string(rawGQL), secret) || !strings.Contains(string(rawGQL), wantClean) {
		t.Fatalf("GraphQL blueprint = %s, want redacted %q without secret", rawGQL, wantClean)
	}
}
