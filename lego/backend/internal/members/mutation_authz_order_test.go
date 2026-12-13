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
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	mcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// mutation_authz_order_test.go pins the authz-before-validation invariant for
// the member mutations' required userId: GraphQL and MCP judged an empty or
// missing userId ("userId: required") before the verb authorized can_manage,
// so a denied caller read the 400 naming the missing argument instead of the
// authz refusal. The verbs authorize first (ChangeRole and
// ChangeOrganizationRole behind their credential-class gates); the adapters
// now run that head before judging userId. An authorized caller still reads
// the required 400. REST is untouched: its path segment cannot be empty.

func mutationOrderSvc(authz core.Checker) *Service {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	return svc(st, newFakeGranter(), nil, authz)
}

func mutationOrderGraphQL(t *testing.T, s *Service, ctx context.Context, req string, vars map[string]any) (code, msg string) {
	t.Helper()
	mutation := graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: s.GraphQLMutation()})
	query := graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()})
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: query, Mutation: mutation})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	result := graphql.Do(graphql.Params{Schema: schema, RequestString: req, VariableValues: vars, Context: ctx})
	if len(result.Errors) != 1 {
		t.Fatalf("graphql errors = %v, want exactly one refusal", result.Errors)
	}
	c, _ := result.Errors[0].Extensions["code"].(string)
	return c, result.Errors[0].Message
}

func mutationOrderMCP(t *testing.T, s *Service, ctx context.Context, tool string, args map[string]any) string {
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
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return err.Error()
	}
	if !res.IsError {
		t.Fatalf("MCP tool %s succeeded, want a refusal: %+v", tool, res)
	}
	var out strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			out.WriteString(text.Text)
		}
	}
	return out.String()
}

// TestMemberMutationsAuthorizeBeforeJudgingUserID is the invariant through the
// real GraphQL and MCP verbs: denied + empty userId => the authz refusal,
// never the required 400; authorized + empty userId => the required 400.
func TestMemberMutationsAuthorizeBeforeJudgingUserID(t *testing.T) {
	denied := mutationOrderSvc(denyChecker{})
	allowed := mutationOrderSvc(nil)
	ctx := ctxWith("admin-1")

	gqlCases := []struct {
		name string
		req  string
		vars map[string]any
	}{
		{"changeWorkspaceMemberRole", `mutation($w: String!, $r: String!) { changeWorkspaceMemberRole(workspaceId: $w, role: $r) { userId } }`, map[string]any{"w": "tea-1", "r": "ADMIN"}},
		{"removeWorkspaceMember", `mutation($w: String!) { removeWorkspaceMember(workspaceId: $w) }`, map[string]any{"w": "tea-1"}},
		{"changeOrganizationMemberRole", `mutation($o: String!, $r: String!) { changeOrganizationMemberRole(organizationId: $o, role: $r) { userId } }`, map[string]any{"o": "org-1", "r": "MEMBER"}},
		{"removeOrganizationMember", `mutation($o: String!) { removeOrganizationMember(organizationId: $o) }`, map[string]any{"o": "org-1"}},
	}
	ran := 0
	for _, tc := range gqlCases {
		ran++
		code, msg := mutationOrderGraphQL(t, denied, ctx, tc.req, tc.vars)
		if strings.Contains(msg, "userId: required") || !strings.Contains(strings.ToLower(msg), "forbidden") {
			t.Errorf("denied GraphQL %s without userId = (%s) %q, want the authz refusal, never the required 400", tc.name, code, msg)
		}
		_, msg = mutationOrderGraphQL(t, allowed, ctx, tc.req, tc.vars)
		if !strings.Contains(msg, "userId: required") {
			t.Errorf("authorized GraphQL %s without userId = %q, want userId: required", tc.name, msg)
		}
	}
	if ran != len(gqlCases) {
		t.Fatalf("ran %d GraphQL cells, want %d", ran, len(gqlCases))
	}

	mcpCases := []struct {
		tool string
		args map[string]any
	}{
		{"change_workspace_member_role", map[string]any{"role": "ADMIN"}},
		{"remove_workspace_member", map[string]any{}},
		{"change_organization_member_role", map[string]any{"organizationId": "org-1", "role": "MEMBER"}},
		{"remove_organization_member", map[string]any{"organizationId": "org-1"}},
	}
	ran = 0
	for _, tc := range mcpCases {
		ran++
		msg := mutationOrderMCP(t, denied, ctx, tc.tool, tc.args)
		if strings.Contains(msg, "userId: required") || !strings.Contains(strings.ToLower(msg), "forbidden") {
			t.Errorf("denied MCP %s without userId = %q, want the authz refusal, never the required 400", tc.tool, msg)
		}
		msg = mutationOrderMCP(t, allowed, ctx, tc.tool, tc.args)
		if !strings.Contains(msg, "userId: required") {
			t.Errorf("authorized MCP %s without userId = %q, want userId: required", tc.tool, msg)
		}
	}
	if ran != len(mcpCases) {
		t.Fatalf("ran %d MCP cells, want %d", ran, len(mcpCases))
	}
}
