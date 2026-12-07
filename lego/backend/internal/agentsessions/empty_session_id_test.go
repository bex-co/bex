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

package agentsessions

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// strictObjectChecker simulates OpenFGA rejecting empty-id objects (such as
// "agent_session:") with an HTTP 400 error on both Check and CheckFresh.
type strictObjectChecker struct {
	calls int
}

func (c *strictObjectChecker) checkObject(object string) (bool, error) {
	c.calls++
	typ, id, found := strings.Cut(object, ":")
	if !found || typ == "" || id == "" {
		return false, errors.New("openfga: 400 invalid object")
	}
	return false, nil
}

func (c *strictObjectChecker) Check(_ context.Context, _, _, object string) (bool, error) {
	return c.checkObject(object)
}

func (c *strictObjectChecker) CheckFresh(_ context.Context, _, _, object string) (bool, error) {
	return c.checkObject(object)
}

var _ core.FreshChecker = (*strictObjectChecker)(nil)

// TestEmptySessionIDReturnsForbiddenAcrossMCPAndGraphQL is w34-routine/022:
// passing id: "" to session-scoped MCP tools or GraphQL agentSession must
// return FORBIDDEN without calling OpenFGA (never "authorization service unavailable").
func TestEmptySessionIDReturnsForbiddenAcrossMCPAndGraphQL(t *testing.T) {
	svc, _, _, _ := fixture()
	checker := &strictObjectChecker{}
	svc.Authz = checker

	client := newMCPClient(t, caller("alice"), svc)
	tools := []struct {
		name string
		args map[string]any
	}{
		{"get_agent_session", map[string]any{"id": ""}},
		{"get_agent_session_tree", map[string]any{"id": ""}},
		{"get_agent_session_transcript", map[string]any{"id": ""}},
		{"get_agent_session_model_cost", map[string]any{"id": ""}},
		{"get_agent_session_tool_output", map[string]any{"id": "", "turn": 0, "toolCallId": "call-1"}},
		{"list_agent_session_attachments", map[string]any{"id": ""}},
		{"list_agent_session_queued_messages", map[string]any{"id": ""}},
		{"update_agent_session", map[string]any{"id": "", "resetGithubCli": true}},
	}
	for _, tc := range tools {
		res := callTool(t, client, "alice", tc.name, tc.args)
		got := toolText(res, 0)
		if !res.IsError || !strings.Contains(got, "FORBIDDEN") || strings.Contains(got, "authorization service unavailable") {
			t.Errorf("MCP %s(id=\"\"): isError=%v text=%q, want FORBIDDEN (never authz unavailable)", tc.name, res.IsError, got)
		}
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("graphql schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       caller("alice"),
		RequestString: `query { agentSession(id: "") { id } }`,
	})
	if len(res.Errors) == 0 {
		t.Fatalf("GraphQL agentSession(id:\"\") returned no errors; want FORBIDDEN")
	}
	msg := res.Errors[0].Message
	if !strings.Contains(msg, "forbidden") || strings.Contains(msg, "authorization service unavailable") {
		t.Errorf("GraphQL agentSession(id:\"\") error = %q, want forbidden (never authz unavailable)", msg)
	}
	if checker.calls != 0 {
		t.Errorf("empty session id reached OpenFGA %d times, want 0", checker.calls)
	}
}
