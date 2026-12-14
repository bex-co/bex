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

package members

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
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// membership_refusal_parity_test.go is w5/m101 t004, amended by w10/m1106:
// the membership refusals must reach REST, GraphQL and MCP with the SAME
// machine-readable code, the same status class, and a message that names the
// recovery path. A code added on one adapter and missed on the others fails
// here.
//
// The shared plumbing does the carrying (core.CodedError → WriteErr's `code`
// field, gqlerrors extensions, core.MCPError's prefix), which is precisely what
// this test pins: it would catch a refusal returned as a bare fmt.Errorf on any
// one verb.
func TestMembershipRefusalsCarryTheSameCodeOnEverySurface(t *testing.T) {
	cases := []struct {
		name         string
		verb         string // "remove" | "changeRole"
		target       string
		role         string
		otherAdmin   bool // a second admin besides the caller, admin-2
		wantStatus   int
		wantCode     string
		wantRecovery string // substring the message must contain
	}{
		{
			// owner-1 is a second admin, so the last-admin rule can never be
			// what refuses.
			name: "self removal", verb: "remove", target: "admin-2", otherAdmin: true,
			wantStatus: http.StatusConflict, wantCode: ErrorCannotRemoveSelf, wantRecovery: "leave the workspace",
		},
		{
			// Render's last-admin dialog, word for word (w10/m1106).
			name: "the last admin's own role change", verb: "changeRole", target: "admin-2", role: "DEVELOPER",
			wantStatus: http.StatusBadRequest, wantCode: ErrorLastAdmin,
			wantRecovery: "Workspaces must have at least one admin. To update your role, first assign another member the admin role.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newSvc := func() *Service {
				st := newFakeStore(store.PlanPro)
				st.seedMember("admin-2", "admin")
				st.seedMember("dev-1", "developer")
				if tc.otherAdmin {
					st.seedMember("owner-1", "admin")
				}
				return svc(st, newFakeGranter(), nil, nil)
			}
			ctx := ctxWith("admin-2")

			restCode, restStatus, restMsg := refusalOverREST(t, newSvc(), ctx, tc.verb, tc.target, tc.role)
			if restStatus != tc.wantStatus {
				t.Errorf("REST status = %d, want %d", restStatus, tc.wantStatus)
			}
			gqlCode, gqlMsg := refusalOverGraphQL(t, newSvc(), ctx, tc.verb, tc.target, tc.role)
			mcpMsg := refusalOverMCP(t, newSvc(), ctx, tc.verb, tc.target, tc.role)

			for surface, got := range map[string]string{"REST": restCode, "GraphQL": gqlCode} {
				if got != tc.wantCode {
					t.Errorf("%s code = %q, want %q", surface, got, tc.wantCode)
				}
			}
			// MCP has no structured error envelope: core.MCPError prefixes the
			// code onto the message so an agent can tell "not allowed" from
			// "transient".
			if !strings.HasPrefix(mcpMsg, tc.wantCode+": ") {
				t.Errorf("MCP error = %q, want %q prefix", mcpMsg, tc.wantCode)
			}
			for surface, msg := range map[string]string{"REST": restMsg, "GraphQL": gqlMsg, "MCP": mcpMsg} {
				if !strings.Contains(msg, tc.wantRecovery) {
					t.Errorf("%s message %q does not name the recovery path (%q)", surface, msg, tc.wantRecovery)
				}
			}
		})
	}
}

// An Admin beside a second Admin sets their own role on every surface, as on
// Render (w10/m1106), and each answers with the caller's own row at the new
// role. Render's owners route is TestMembershipInvariantsE2E's (internal/api).
func TestAnAdminChangesTheirOwnRoleOnEverySurface(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			st := ownerWorkspace(t, "owner-1", "admin-2")
			s := svc(st, newFakeGranter(), nil, rowChecker{st: st})
			ctx := ctxWith("admin-2")
			var answered string
			switch surface {
			case "REST":
				mux := http.NewServeMux()
				s.RegisterREST(mux)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/workspaces/tea-1/members/admin-2",
					strings.NewReader(`{"role":"DEVELOPER"}`)).WithContext(ctx))
				var v MemberView
				if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &v) != nil || !v.IsSelf {
					t.Fatalf("REST = %d %s, want 200 with the caller's own row", rec.Code, rec.Body)
				}
				answered = v.Role
			case "GraphQL":
				mutation := graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: s.GraphQLMutation()})
				query := graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()})
				schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: query, Mutation: mutation})
				if err != nil {
					t.Fatalf("schema: %v", err)
				}
				res := graphql.Do(graphql.Params{
					Schema: schema, Context: ctx,
					RequestString: `mutation { changeWorkspaceMemberRole(workspaceId: "tea-1", userId: "admin-2", role: "DEVELOPER") { role isSelf } }`,
				})
				if len(res.Errors) != 0 {
					t.Fatalf("GraphQL errors = %v", res.Errors)
				}
				row := res.Data.(map[string]any)["changeWorkspaceMemberRole"].(map[string]any)
				if row["isSelf"] != true {
					t.Fatalf("GraphQL answered %v, want the caller's own row", row)
				}
				answered, _ = row["role"].(string)
			case "MCP":
				text, isError := callMCPTool(t, s, ctx, "change_workspace_member_role", map[string]any{"userId": "admin-2", "role": "DEVELOPER"})
				if isError || !strings.Contains(text, `"DEVELOPER"`) {
					t.Fatalf("MCP = %s (error %v), want the caller's own row at DEVELOPER", text, isError)
				}
				answered = "DEVELOPER"
			}
			if answered != "DEVELOPER" || st.members["admin-2"].Role != "developer" {
				t.Fatalf("answered %q, row %q; want DEVELOPER and developer", answered, st.members["admin-2"].Role)
			}
		})
	}
}

func refusalOverREST(t *testing.T, s *Service, ctx context.Context, verb, target, role string) (code string, status int, msg string) {
	t.Helper()
	mux := http.NewServeMux()
	s.RegisterREST(mux)
	var req *http.Request
	if verb == "remove" {
		req = httptest.NewRequest(http.MethodDelete, "/v1/workspaces/tea-1/members/"+target, nil)
	} else {
		req = httptest.NewRequest(http.MethodPatch, "/v1/workspaces/tea-1/members/"+target,
			strings.NewReader(`{"role":"`+role+`"}`))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(ctx))
	var body struct{ Code, Message string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("REST decode %s: %v", rec.Body, err)
	}
	return body.Code, rec.Code, body.Message
}

func refusalOverGraphQL(t *testing.T, s *Service, ctx context.Context, verb, target, role string) (code, msg string) {
	t.Helper()
	mutation := graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: s.GraphQLMutation()})
	query := graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()})
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: query, Mutation: mutation})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	req := `mutation($w: String!, $s: String!) { removeWorkspaceMember(workspaceId: $w, userId: $s) }`
	vars := map[string]any{"w": "tea-1", "s": target}
	if verb != "remove" {
		req = `mutation($w: String!, $s: String!, $r: String!) {
			changeWorkspaceMemberRole(workspaceId: $w, userId: $s, role: $r) { userId role } }`
		vars["r"] = role
	}
	result := graphql.Do(graphql.Params{Schema: schema, RequestString: req, VariableValues: vars, Context: ctx})
	if len(result.Errors) != 1 {
		t.Fatalf("graphql errors = %v, want exactly one refusal", result.Errors)
	}
	gerr := result.Errors[0]
	c, _ := gerr.Extensions["code"].(string)
	return c, gerr.Message
}

func refusalOverMCP(t *testing.T, s *Service, ctx context.Context, verb, target, role string) string {
	t.Helper()
	name, args := "remove_workspace_member", map[string]any{"userId": target}
	if verb != "remove" {
		name, args = "change_workspace_member_role", map[string]any{"userId": target, "role": role}
	}
	text, isError := callMCPTool(t, s, ctx, name, args)
	if !isError {
		t.Fatalf("MCP tool succeeded on a refusal: %s", text)
	}
	return text
}

// callMCPTool calls one of s's MCP tools in workspace tea-1 and returns its
// text and whether it answered an error (a transport error is returned as
// that error's text).
func callMCPTool(t *testing.T, s *Service, ctx context.Context, name string, args map[string]any) (string, bool) {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	s.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	mcpCtx := core.WithWorkspace(ctx, "tea-1")
	if _, err := srv.Connect(mcpCtx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(mcpCtx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return err.Error(), true
	}
	var out strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			out.WriteString(text.Text)
		}
	}
	return out.String(), res.IsError
}

// refusalOverGraphQLByUserID refuses a removal sent as `userId`, the spelling
// the members list hands out.
func refusalOverGraphQLByUserID(t *testing.T, s *Service, ctx context.Context, userID string) (code, msg string) {
	t.Helper()
	mutation := graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: s.GraphQLMutation()})
	query := graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()})
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: query, Mutation: mutation})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	result := graphql.Do(graphql.Params{
		Schema:         schema,
		RequestString:  `mutation($w: String!, $u: String!) { removeWorkspaceMember(workspaceId: $w, userId: $u) }`,
		VariableValues: map[string]any{"w": "tea-1", "u": userID},
		Context:        ctx,
	})
	if len(result.Errors) != 1 {
		t.Fatalf("graphql errors = %v, want exactly one refusal", result.Errors)
	}
	c, _ := result.Errors[0].Extensions["code"].(string)
	return c, result.Errors[0].Message
}
