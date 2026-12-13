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
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Invariant: resource authorization runs before query-argument validation on
// every surface (REST, GraphQL, MCP), so an unauthorized caller reads the
// authz refusal (403), never a 400 naming the bad argument. An authorized
// caller keeps exactly the 400 the service has always answered. The session
// and skill-version subresource reads authorized inside the service verb but
// their adapters judged limit/turn/version first.
func TestSubresourceReadsAuthorizeBeforeJudgingArguments(t *testing.T) {
	svc, st, _, id := steerableFixture(t)
	_ = st
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rest := func(path, who string) int {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(caller(who)))
		return rec.Code
	}
	cases := []struct{ name, badPath, goodPath string }{
		{"transcript bad afterSeq", "/v1/agent-sessions/" + id + "/transcript?afterSeq=abc", "/v1/agent-sessions/" + id + "/transcript"},
		{"transcript bad limit", "/v1/agent-sessions/" + id + "/transcript?limit=abc", "/v1/agent-sessions/" + id + "/transcript"},
		{"tool output bad turn", "/v1/agent-sessions/" + id + "/tool-outputs/call-1?turn=abc", "/v1/agent-sessions/" + id + "/tool-outputs/call-1?turn=1"},
		{"attachments bad limit", "/v1/agent-sessions/" + id + "/attachments?limit=abc", "/v1/agent-sessions/" + id + "/attachments"},
		{"attachments bad turn", "/v1/agent-sessions/" + id + "/attachments?turn=abc", "/v1/agent-sessions/" + id + "/attachments"},
	}
	for _, tc := range cases {
		if got, want := rest(tc.badPath, "bob"), rest(tc.goodPath, "bob"); got != want {
			t.Errorf("REST %s: unauthorized+bad = %d, unauthorized+good = %d (want the authz refusal both times)", tc.name, got, want)
		}
		if got := rest(tc.badPath, "alice"); got != http.StatusBadRequest {
			t.Errorf("REST %s: authorized+bad = %d, want 400", tc.name, got)
		}
	}
}

// GraphQL and MCP judge an explicit non-positive limit before the service
// verb authorized; the same ordering as REST must hold there.
func TestSubresourceLimitReadsAuthorizeBeforeJudgingLimit(t *testing.T) {
	svc, st, fga, _ := fixture()
	sid := seedSession(st, fga, func(r *store.AgentSession) { r.Phase = PhaseCompleted })
	seedCompletedTurn(st, sid, 1, `{"type":"text","text":"one"}`)

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlCode := func(query, who string) string {
		r := graphql.Do(graphql.Params{Schema: schema, Context: caller(who), RequestString: query})
		if len(r.Errors) == 0 {
			return ""
		}
		code, _ := r.Errors[0].Extensions["code"].(string)
		if code != "" {
			return code
		}
		return r.Errors[0].Message
	}
	gqlCases := []struct{ name, bad, good string }{
		{"transcript", fmt.Sprintf(`{ agentSessionTranscript(id:%q, limit:0) { nextAfterSeq } }`, sid), fmt.Sprintf(`{ agentSessionTranscript(id:%q) { nextAfterSeq } }`, sid)},
		{"attachments", fmt.Sprintf(`{ agentSessionAttachments(id:%q, limit:0) { id } }`, sid), fmt.Sprintf(`{ agentSessionAttachments(id:%q) { id } }`, sid)},
	}
	for _, tc := range gqlCases {
		bad := gqlCode(tc.bad, "bob")
		if good := gqlCode(tc.good, "bob"); bad != good {
			t.Errorf("GraphQL %s: unauthorized+badlimit code %q, unauthorized+good code %q (want the authz refusal both times)", tc.name, bad, good)
		}
		if code := gqlCode(tc.bad, "alice"); code == "" || code == gqlCode(tc.good, "bob") {
			t.Errorf("GraphQL %s: authorized+badlimit code %q, want the limit refusal", tc.name, code)
		}
	}

	// The MCP identity binds at Connect, so each caller gets its own client.
	bobClient := newMCPClient(t, caller("bob"), svc)
	aliceClient := newMCPClient(t, caller("alice"), svc)
	mcpCases := []struct {
		name string
		tool string
		args map[string]any
	}{
		{"transcript MCP", "get_agent_session_transcript", map[string]any{"id": sid}},
		{"attachments MCP", "list_agent_session_attachments", map[string]any{"id": sid}},
	}
	for _, tc := range mcpCases {
		good := tc.args
		bad := map[string]any{"id": sid, "limit": 0}
		unauthGood := callTool(t, bobClient, "bob", tc.tool, good)
		unauthBad := callTool(t, bobClient, "bob", tc.tool, bad)
		if !unauthBad.IsError || toolText(unauthBad, 0) != toolText(unauthGood, 0) {
			t.Errorf("%s: unauthorized+badlimit = error %q, unauthorized+good = %q (want the authz refusal both times)", tc.name, toolText(unauthBad, 0), toolText(unauthGood, 0))
		}
		authBad := callTool(t, aliceClient, "alice", tc.tool, bad)
		if !authBad.IsError || !strings.Contains(toolText(authBad, 0), "limit must be a positive integer") {
			t.Errorf("%s: authorized+badlimit = %q, want the positive-limit refusal", tc.name, toolText(authBad, 0))
		}
	}
}

func TestSkillVersionReadsAuthorizeBeforeJudgingArguments(t *testing.T) {
	s := newSkillVersionSurfaces(t)
	created, err := s.svc.CreateAgentSkill(caller("admin"), "tea-a", AgentSkillInput{Content: str(deploySkill)})
	if err != nil {
		t.Fatal(err)
	}
	// REST: viewer lacks the create relation the versions read needs.
	restCases := []struct{ name, badPath, goodPath string }{
		{"versions bad limit", "/v1/agent-skills/" + created.ID + "/versions?ownerId=tea-a&limit=abc", "/v1/agent-skills/" + created.ID + "/versions?ownerId=tea-a"},
		{"version bad version", "/v1/agent-skills/" + created.ID + "/versions/abc?ownerId=tea-a", "/v1/agent-skills/" + created.ID + "/versions/1?ownerId=tea-a"},
	}
	for _, tc := range restCases {
		badCode, _ := s.rest(tc.badPath, "viewer")
		goodCode, _ := s.rest(tc.goodPath, "viewer")
		if badCode != goodCode {
			t.Errorf("REST %s: unauthorized+bad = %d, unauthorized+good = %d (want the authz refusal both times)", tc.name, badCode, goodCode)
		}
		if code, _ := s.rest(tc.badPath, "dev"); code != http.StatusBadRequest {
			t.Errorf("REST %s: authorized+bad = %d, want 400", tc.name, code)
		}
	}

	badQ := fmt.Sprintf(`{ agentSkillVersions(ownerId:"tea-a", id:%q, limit:0) { skillId } }`, created.ID)
	goodQ := fmt.Sprintf(`{ agentSkillVersions(ownerId:"tea-a", id:%q) { skillId } }`, created.ID)
	_, badCode := s.gql(badQ, "viewer")
	_, goodCode := s.gql(goodQ, "viewer")
	if badCode != goodCode {
		t.Errorf("GraphQL skill versions: unauthorized+badlimit code %q, unauthorized+good code %q", badCode, goodCode)
	}
	if _, code := s.gql(badQ, "dev"); code == goodCode {
		t.Errorf("GraphQL skill versions: authorized+badlimit code %q, want the limit refusal, not the authz refusal", code)
	}

	_, unauthGood := s.mcp("list_agent_skill_versions", map[string]any{"ownerId": "tea-a", "skill": created.ID}, "viewer")
	_, unauthBad := s.mcp("list_agent_skill_versions", map[string]any{"ownerId": "tea-a", "skill": created.ID, "limit": 0}, "viewer")
	if unauthBad != unauthGood {
		t.Errorf("MCP skill versions: unauthorized+badlimit %q, unauthorized+good %q (want the authz refusal both times)", unauthBad, unauthGood)
	}
	if _, msg := s.mcp("list_agent_skill_versions", map[string]any{"ownerId": "tea-a", "skill": created.ID, "limit": 0}, "dev"); !strings.Contains(msg, "limit must be a positive integer") {
		t.Errorf("MCP skill versions: authorized+badlimit %q, want the positive-limit refusal", msg)
	}
}
