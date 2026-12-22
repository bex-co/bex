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
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// driveClassified calls every live operation of the given scope class, on
// all three surfaces, as an OAuth human whose token carries only scope and whose
// role is allowed or refused everything. It returns each operation's answers.
// The registered handlers are called without the dispatch gate, so an answer is
// the verb's own.
func driveClassified(t *testing.T, scope string, allow bool, class string) map[string]string {
	t.Helper()
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: &fakeChecker{allow: allow}}
	srv := NewServer(base, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	ctx := core.WithIdentity(context.Background(), oauthID(scope))
	answers := map[string]string{}
	// A handler panic on a nil feature dependency comes after its gate, which is
	// what these tests ask about.
	call := func(op string, f func() string) {
		if gateScopeClass(op) != class {
			return
		}
		defer func() { _ = recover() }()
		answers[op] += f()
	}

	mux := srv.restHandler()
	for _, pattern := range serveMuxPatterns(mux) {
		method, path := splitPattern(pattern)
		if method == "" {
			continue
		}
		call("REST "+pattern, func() string {
			req := httptest.NewRequest(method, fillWildcards(path, "tea-a"), strings.NewReader("{}")).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			return rec.Body.String()
		})
	}

	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []struct {
		op, prefix string
		fields     graphql.FieldDefinitionMap
	}{{"query", "GQL Query.", schema.QueryType().Fields()}, {"mutation", "GQL Mutation.", schema.MutationType().Fields()}} {
		for name, field := range root.fields {
			call(root.prefix+name, func() string {
				res := graphql.Do(graphql.Params{Schema: schema, RequestString: gqlOperation(root.op, name, field), Context: ctx})
				out, _ := json.Marshal(res)
				return string(out)
			})
		}
	}

	session, tools := ungatedMCPSession(t, srv, oauthID(scope))
	for _, tool := range tools {
		encoded, _ := json.Marshal(tool.InputSchema)
		var schema map[string]any
		_ = json.Unmarshal(encoded, &schema)
		for _, args := range toolArgVariants(schema) {
			call("MCP "+tool.Name, func() string {
				res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool.Name, Arguments: args})
				if err != nil {
					return err.Error()
				}
				return fmtMCP(res)
			})
		}
	}
	return answers
}

// TestReadTokenPassesEveryReadOperation is w34-routine/229: the dispatch matrix
// lets a bex.read token call an operation it classifies as a read, so the verb
// behind it must not then ask for bex.write because its role relation is one
// that also gates writes. Either the verb is a read (core's readVerbs) or the
// operation is not (scopeClassOverrides).
func TestReadTokenPassesEveryReadOperation(t *testing.T) {
	answers := driveClassified(t, core.ScopeRead, true, core.OpClassRead)
	for op, answer := range answers {
		if strings.Contains(answer, core.InsufficientScopeCode) && strings.Contains(answer, core.ScopeWrite) {
			t.Errorf("%s is classified read and refuses a bex.read token: %.300s", op, answer)
		}
	}
	if len(answers) < 300 {
		t.Fatalf("drove only %d read operations — the sweep went vacuous", len(answers))
	}
	t.Logf("drove %d read operations", len(answers))
}

// roleGatedReads are reads whose role relation is one that also gates writes,
// one of each family w34-routine/229 found refused: a Viewer is refused them by
// role, a bex.read token must not be refused them by scope.
var roleGatedReads = []string{
	"MCP get_agent_session",
	"MCP wait_agent_sessions",
	"MCP list_agent_sessions",
	"MCP list_agent_skills",
	"MCP list_agent_secrets",
	"MCP list_repos",
	"MCP list_ssh_keys",
	"MCP list_api_keys",
	"REST GET /v1/repos",
	"REST GET /v1/owners/{ownerId}/audit-logs",
	"GQL Query.auditLogs",
	"GQL Query.repoBranches",
	"GQL Query.workspacePlanChangeBlockers",
	"GQL Query.workspaceLoginRequirementImpact",
	"GQL Query.workspaceNonCompliantMembers",
	"GQL Query.gitClaimSelection",
}

// TestReadTokenStillNeedsTheRole pins the other half: the scope admits the read,
// and the caller's role still decides it, refused as a role and not as a scope.
// It also shows the sweep above reaches these verbs' gates.
func TestReadTokenStillNeedsTheRole(t *testing.T) {
	answers := driveClassified(t, core.ScopeRead, false, core.OpClassRead)
	for _, op := range roleGatedReads {
		answer, driven := answers[op]
		if !driven {
			t.Errorf("%s is not a live read operation", op)
			continue
		}
		if strings.Contains(answer, core.InsufficientScopeCode) || !strings.Contains(answer, core.ErrForbidden.Error()) {
			t.Errorf("%s with bex.read and no role answered %.300s, want the role refusal", op, answer)
		}
	}
	// A token with neither read nor write is refused by scope, naming the least
	// scope that would do.
	answers = driveClassified(t, core.ScopeSensitive, true, core.OpClassRead)
	for _, op := range roleGatedReads {
		if answer := answers[op]; !strings.Contains(answer, core.InsufficientScopeCode) || !strings.Contains(answer, core.ScopeRead) {
			t.Errorf("%s with bex.sensitive alone answered %.300s, want a refusal requiring bex.read", op, answer)
		}
	}
}

// TestReadTokenCannotWrite: the verbs beside those reads keep asking for
// bex.write themselves, whatever the dispatch gate in front of them says.
func TestReadTokenCannotWrite(t *testing.T) {
	answers := driveClassified(t, core.ScopeRead, true, core.OpClassWrite)
	for _, op := range []string{
		"MCP create_agent_session",
		"MCP cancel_agent_session",
		"MCP archive_agent_session",
		"MCP create_agent_skill",
		"MCP set_agent_secret",
		"MCP suspend_service",
		"GQL Mutation.suspendService",
	} {
		if answer := answers[op]; !strings.Contains(answer, core.InsufficientScopeCode) || !strings.Contains(answer, core.ScopeWrite) {
			t.Errorf("%s with a bex.read token answered %.300s, want a refusal requiring bex.write", op, answer)
		}
	}
}
