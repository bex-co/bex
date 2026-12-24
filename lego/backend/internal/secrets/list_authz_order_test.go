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

package secrets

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
)

// list_authz_order_test.go pins the env-var/secret-file list authz invariant:
// a list read authorizes before judging its limit argument, the way the
// sibling deploy, jobs, events, audit, builds, deliveries, env-group,
// environment, keyvalue and project lists do. An unauthorized caller naming a
// bad limit reads the authz refusal, never the limit's 400 — otherwise the
// 400/403 split tells an unauthorized caller the limit was wrong. An
// authorized caller still reads the limit's 400. GraphQL and MCP share the
// one Service list verb, so both adapters authorize first (REST passes no
// judged argument: PageParams clamps).

func listAuthzSchema(t *testing.T, svc *Service) graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func listAuthzMCPClient(t *testing.T, ctx context.Context, svc *Service) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	c1, c2 := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, c1, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, c2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func mcpAuthzCallText(res *mcp.CallToolResult, err error) string {
	if err != nil {
		return err.Error()
	}
	if res == nil {
		return "<nil result>"
	}
	raw, _ := json.Marshal(res.Content)
	if res.IsError {
		return "isError: " + string(raw)
	}
	return string(raw)
}

var secretListCases = []struct {
	field string
	sel   string
	tool  string
	verb  string
}{
	{"envVars", "envVar { key }", "list_env_vars", AuditVerbListEnvVarsPage},
	{"secretFiles", "secretFile { name }", "list_secret_files", AuditVerbListSecretFilesPage},
}

// TestGraphQLSecretListsAuthorizeBeforeJudgingLimit is the invariant through
// the envVars and secretFiles fields: denied + bad limit reads forbidden,
// never the limit's 400, and every denial records exactly the verb the
// service call recorded.
func TestGraphQLSecretListsAuthorizeBeforeJudgingLimit(t *testing.T) {
	for _, tc := range secretListCases {
		sink := &recordingAuditSink{}
		svc := auditedService(false, sink)
		schema := listAuthzSchema(t, svc)
		ctx := auditCtx()

		queries := []string{}
		for _, bad := range []int{-1, 0, 101} {
			queries = append(queries, fmt.Sprintf(`{ %s(serviceId: "web", limit: %d) { %s } }`, tc.field, bad, tc.sel))
		}
		queries = append(queries, fmt.Sprintf(`{ %s(serviceId: "web") { %s } }`, tc.field, tc.sel))
		for _, q := range queries {
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
			if len(res.Errors) == 0 {
				t.Fatalf("denied %s: want an error, got none", q)
			}
			if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
				t.Errorf("denied %s error = %q, want it to name forbidden, not the argument", q, msg)
			}
		}

		if len(sink.events) != len(queries) {
			t.Fatalf("%s: recorded %d audit events, want exactly %d: %+v", tc.field, len(sink.events), len(queries), sink.events)
		}
		for _, ev := range sink.events {
			if ev.Verb != tc.verb || ev.Outcome != core.AuditDenied {
				t.Errorf("%s: recorded %s %s, want a denied %s", tc.field, ev.Outcome, ev.Verb, tc.verb)
			}
		}
	}
}

// TestMCPSecretListsAuthorizeBeforeJudgingLimit is the same invariant
// through the list_env_vars and list_secret_files tools.
func TestMCPSecretListsAuthorizeBeforeJudgingLimit(t *testing.T) {
	for _, tc := range secretListCases {
		sink := &recordingAuditSink{}
		svc := auditedService(false, sink)
		ctx := auditCtx()
		cs := listAuthzMCPClient(t, ctx, svc)

		bads := []int{-1, 0, 101}
		for _, bad := range bads {
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name:      tc.tool,
				Arguments: map[string]any{"serviceId": "web", "limit": bad},
			})
			if msg := mcpAuthzCallText(res, err); !strings.Contains(msg, "forbidden") {
				t.Errorf("denied %s(limit %d) = %q, want it to name forbidden, not the argument", tc.tool, bad, msg)
			}
		}

		if len(sink.events) != len(bads) {
			t.Fatalf("%s: recorded %d audit events, want exactly %d: %+v", tc.tool, len(sink.events), len(bads), sink.events)
		}
		for _, ev := range sink.events {
			if ev.Verb != tc.verb || ev.Outcome != core.AuditDenied {
				t.Errorf("%s: recorded %s %s, want a denied %s", tc.tool, ev.Outcome, ev.Verb, tc.verb)
			}
		}
	}
}

// TestAuthorizedSecretListsStillJudgeLimit pins the reorder changes nothing
// past authorization: an authorized caller still reads each surface's 400
// for a bad limit.
func TestAuthorizedSecretListsStillJudgeLimit(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	svc := newService(newFakeSecretStore(), sampleApp("web"))
	ctx := context.Background()
	schema := listAuthzSchema(t, svc)
	cs := listAuthzMCPClient(t, ctx, svc)

	for _, tc := range secretListCases {
		for _, bad := range []int{-1, 0, 101} {
			res := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       ctx,
				RequestString: fmt.Sprintf(`{ %s(serviceId: "web", limit: %d) { %s } }`, tc.field, bad, tc.sel),
			})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
				t.Errorf("authorized %s(limit: %d) errors = %v, want %q", tc.field, bad, res.Errors, coretest.LimitRefusal(bad))
			}
			mcpRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name:      tc.tool,
				Arguments: map[string]any{"serviceId": "web", "limit": bad},
			})
			if msg := mcpAuthzCallText(mcpRes, err); !strings.Contains(msg, coretest.LimitRefusal(bad)) {
				t.Errorf("authorized %s(limit %d) = %q, want %q", tc.tool, bad, msg, coretest.LimitRefusal(bad))
			}
		}
	}
}
