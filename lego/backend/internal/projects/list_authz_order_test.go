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
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// list_authz_order_test.go pins the project-list authz invariant: a list read
// authorizes before judging its limit argument, the way the sibling deploy,
// jobs, events, audit, builds, deliveries, env-group, environment and keyvalue
// lists do. An unauthorized caller naming a bad limit reads the authz
// refusal, never the limit's 400 — otherwise the 400/403 split tells an
// unauthorized caller the limit was wrong. An authorized caller still reads
// the limit's 400. GraphQL and MCP share the one Service list verb, so both
// adapters authorize first (REST already lists through the authorizing
// listBare before judging its time windows).

// denyAllProjects refuses every relation on every object: the unauthorized
// caller for these cells.
type denyAllProjects struct{}

func (denyAllProjects) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

func deniedProjectsService() *Service {
	st := newFakeProjectStore(
		store.Project{ID: "prj-1", TenantID: "tea-a", Name: "alpha"},
	)
	return &Service{Base: &core.Base{Authz: denyAllProjects{}, Workspace: defaultProjectWorkspace{}}, Store: st}
}

func projectsTestSchema(t *testing.T, svc *Service) graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func projectsMCPClient(t *testing.T, ctx context.Context, svc *Service) *mcp.ClientSession {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// TestGraphQLProjectsAuthorizesBeforeJudgingLimit is the invariant through
// the projects field: denied + bad limit reads forbidden, never the limit's
// 400.
func TestGraphQLProjectsAuthorizesBeforeJudgingLimit(t *testing.T) {
	schema := projectsTestSchema(t, deniedProjectsService())
	ctx := limitTestCtx()

	for _, bad := range []int{-1, 0, 101} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ projects(ownerId: "tea-a", limit: %d) { id } }`, bad),
		})
		if len(res.Errors) == 0 {
			t.Fatalf("denied projects(limit: %d): want an error, got none", bad)
		}
		if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
			t.Errorf("denied projects(limit: %d) error = %q, want it to name forbidden, not the argument", bad, msg)
		}
	}

	// Control: the same caller with valid arguments is still refused.
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `{ projects(ownerId: "tea-a") { id } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "forbidden") {
		t.Errorf("denied valid projects = %+v, want a forbidden error", res.Errors)
	}
}

// TestMCPListProjectsAuthorizesBeforeJudgingLimit is the same invariant
// through the list_projects tool.
func TestMCPListProjectsAuthorizesBeforeJudgingLimit(t *testing.T) {
	ctx := limitTestCtx()
	cs := projectsMCPClient(t, ctx, deniedProjectsService())

	for _, bad := range []int{-1, 0, 101} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_projects",
			Arguments: map[string]any{"limit": bad},
		})
		msg := mcpProjectsCallText(res, err)
		if !strings.Contains(msg, "forbidden") {
			t.Errorf("denied list_projects(limit %d) = %q, want it to name forbidden, not the argument", bad, msg)
		}
	}
}

// TestAuthorizedProjectListsStillJudgeLimit pins the reorder changes nothing
// past authorization: an authorized caller still reads each surface's 400 for
// a bad limit.
func TestAuthorizedProjectListsStillJudgeLimit(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	svc := seedThreeProjects(t)
	ctx := limitTestCtx()
	schema := projectsTestSchema(t, svc)

	for _, bad := range []int{-1, 0, 101} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ projects(ownerId: "tea-a", limit: %d) { id } }`, bad),
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
			t.Errorf("authorized projects(limit: %d) errors = %v, want %q", bad, res.Errors, coretest.LimitRefusal(bad))
		}
	}

	cs := projectsMCPClient(t, ctx, svc)
	for _, bad := range []int{-1, 0, 101} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_projects",
			Arguments: map[string]any{"limit": bad},
		})
		if err != nil {
			t.Fatalf("MCP limit=%d transport err: %v", bad, err)
		}
		raw, _ := json.Marshal(res.Content)
		if !res.IsError || !strings.Contains(string(raw), coretest.LimitRefusal(bad)) {
			t.Errorf("MCP limit=%d isErr=%v content=%s, want %q", bad, res.IsError, raw, coretest.LimitRefusal(bad))
		}
	}
}

func mcpProjectsCallText(res *mcp.CallToolResult, err error) string {
	if err != nil {
		return err.Error()
	}
	if res == nil {
		return "<nil result>"
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	if res.IsError {
		return "isError: " + sb.String()
	}
	return sb.String()
}
