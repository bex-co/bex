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
		if actionsByOp[op].class != class {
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

// TestReadsBehindAWriteRelationSaySo: a read whose verb asks for a role
// relation that also gates writes needs bex.write (the user's decision of
// 2026-12-28, w36/050), and its row says so (apiAction.writeScope), so the
// dispatch gate asks for what the verb does. The verb refuses such a token
// itself, by that scope and never with an empty answer. Every other read
// answers a bex.read token.
func TestReadsBehindAWriteRelationSaySo(t *testing.T) {
	answers := driveClassified(t, core.ScopeRead, true, core.OpClassRead)
	refused := 0
	for op, answer := range answers {
		refuses := strings.Contains(answer, core.InsufficientScopeMessage) && strings.Contains(answer, core.ScopeWrite)
		if refuses {
			refused++
		}
		if refuses != actionsByOp[op].writeScope {
			t.Errorf("%s: writeScope is %t and its verb answers a bex.read token %.300s", op, actionsByOp[op].writeScope, answer)
		}
	}
	if len(answers) < 300 || refused < 90 {
		t.Fatalf("drove %d read operations, %d of them refused — the sweep went vacuous", len(answers), refused)
	}
}

// TestReadsBehindAWriteRelationAtDispatch: the gate in front of those reads
// admits a token with both scopes and every caller held to no scope, and names
// the one that is missing to any other.
func TestReadsBehindAWriteRelationAtDispatch(t *testing.T) {
	srv := &Server{}
	for op, action := range actionsByOp {
		if !action.writeScope {
			continue
		}
		for _, id := range []core.Identity{
			oauthID(core.ScopeRead + " " + core.ScopeWrite),
			{Subject: "u", Method: core.MethodSession, Human: true},
			{Subject: "machine", Method: core.MethodOAuth2},
		} {
			if err := srv.requireScopeClass(core.WithIdentity(t.Context(), id), op); err != nil {
				t.Errorf("%s as %s with %q = %v, want it admitted", op, id.Method, id.CanonicalScopes, err)
			}
		}
		for held, missing := range map[string]string{
			core.ScopeRead:      core.ScopeWrite,
			core.ScopeWrite:     core.ScopeRead,
			core.ScopeSensitive: core.ScopeRead,
		} {
			err := srv.requireScopeClass(core.WithIdentity(t.Context(), oauthID(held)), op)
			if !core.IsInsufficientScope(err) || !strings.Contains(err.Error(), missing) {
				t.Errorf("%s with %s = %v, want a refusal requiring %s", op, held, err, missing)
			}
		}
	}
}

// roleGatedReads is one of each family of those reads.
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

// TestARoleGatedReadStillNeedsTheRole pins the other half: a token with both
// scopes is decided by its caller's role, and refused as a role and not as a
// scope. It also shows the sweep above reaches these verbs' gates.
func TestARoleGatedReadStillNeedsTheRole(t *testing.T) {
	answers := driveClassified(t, core.ScopeRead+" "+core.ScopeWrite, false, core.OpClassRead)
	for _, op := range roleGatedReads {
		answer, driven := answers[op]
		if !driven {
			t.Errorf("%s is not a live read operation", op)
			continue
		}
		if strings.Contains(answer, core.InsufficientScopeCode) || !strings.Contains(answer, core.ErrForbidden.Error()) {
			t.Errorf("%s with both scopes and no role answered %.300s, want the role refusal", op, answer)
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
