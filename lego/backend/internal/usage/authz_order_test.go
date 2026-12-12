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

package usage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestAuthzBeforePeriodValidation pins the guard-ordering invariant for the
// usage reads: workspace/billing-role authorization runs before `period`
// validation on every surface (REST GET /v1/usage, GraphQL `usage`, MCP
// get_usage), so an unauthorized caller gets 403/FORBIDDEN — never a 400 for
// a malformed period. An authorized caller with a malformed period still
// gets the named 400, so the "nothing accepted is ignored" rule (period.go)
// is unchanged for callers who may read the workspace.
func TestAuthzBeforePeriodValidation(t *testing.T) {
	newSvc := func(authz core.Checker) *Service {
		svc := svcWithTenant(seedStore(), "tea-001")
		svc.Base.Authz = authz
		return svc
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user:alice"})

	t.Run("REST unauthorized caller gets 403 before period is judged", func(t *testing.T) {
		svc := newSvc(denyAll{})
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		for _, target := range []string{
			"/v1/usage?period=bogus",
			"/v1/usage?period=bogus&ownerId=tea-001",
		} {
			req := httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctx)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("GET %s => %d %s, want 403", target, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("REST caller naming a workspace they are not a member of gets 403 before period is judged", func(t *testing.T) {
		svc := newSvc(nil) // allow-all checker: only membership can refuse
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		req := httptest.NewRequest(http.MethodGet, "/v1/usage?period=bogus&ownerId=tea-zzz", nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("GET other-workspace bogus period => %d %s, want 403", rec.Code, rec.Body.String())
		}
	})

	t.Run("REST authorized caller with malformed period still gets 400", func(t *testing.T) {
		svc := newSvc(nil)
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		req := httptest.NewRequest(http.MethodGet, "/v1/usage?period=bogus", nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "period must be a calendar month") {
			t.Fatalf("GET bogus period => %d %s, want 400 naming the period", rec.Code, rec.Body.String())
		}
	})

	t.Run("GraphQL unauthorized caller gets FORBIDDEN before period is judged", func(t *testing.T) {
		schema, err := buildTestSchema(newSvc(denyAll{}))
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			RequestString: `{ usage(period: "bogus") { workspaceId } }`,
			Context:       ctx,
		})
		raw, _ := json.Marshal(res.Errors)
		if len(res.Errors) == 0 || !strings.Contains(string(raw), "FORBIDDEN") {
			t.Fatalf("unauthorized GraphQL bogus period => %+v, want FORBIDDEN", res.Errors)
		}

		schema, err = buildTestSchema(newSvc(nil))
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		res = graphql.Do(graphql.Params{
			Schema:        schema,
			RequestString: `{ usage(period: "bogus") { workspaceId } }`,
			Context:       ctx,
		})
		raw, _ = json.Marshal(res.Errors)
		if len(res.Errors) == 0 || !strings.Contains(string(raw), "period must be a calendar month") {
			t.Fatalf("authorized GraphQL bogus period => %+v, want the period 400", res.Errors)
		}
	})

	t.Run("MCP unauthorized caller gets FORBIDDEN before period is judged", func(t *testing.T) {
		callTool := func(t *testing.T, svc *Service, args map[string]any) (bool, string) {
			t.Helper()
			srv := mcp.NewServer(&mcp.Implementation{Name: "usage-test", Version: "0"}, nil)
			svc.RegisterMCP(srv)
			serverT, clientT := mcp.NewInMemoryTransports()
			if _, err := srv.Connect(ctx, serverT, nil); err != nil {
				t.Fatalf("MCP server connect: %v", err)
			}
			cs, err := mcp.NewClient(&mcp.Implementation{Name: "usage-test-client", Version: "0"}, nil).Connect(ctx, clientT, nil)
			if err != nil {
				t.Fatalf("MCP client connect: %v", err)
			}
			defer cs.Close()
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_usage", Arguments: args})
			if err != nil {
				t.Fatalf("MCP transport error: %v", err)
			}
			var sb strings.Builder
			for _, c := range res.Content {
				if tc, ok := c.(*mcp.TextContent); ok {
					sb.WriteString(tc.Text)
				}
			}
			return res.IsError, sb.String()
		}

		isErr, text := callTool(t, newSvc(denyAll{}), map[string]any{"period": "bogus"})
		if !isErr || !strings.Contains(text, "FORBIDDEN") {
			t.Fatalf("unauthorized MCP bogus period => isErr=%v %q, want FORBIDDEN", isErr, text)
		}
		isErr, text = callTool(t, newSvc(nil), map[string]any{"period": "bogus"})
		if !isErr || !strings.Contains(text, "period must be a calendar month") {
			t.Fatalf("authorized MCP bogus period => isErr=%v %q, want the period error", isErr, text)
		}
	})
}
