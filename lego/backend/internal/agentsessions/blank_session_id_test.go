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
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// createSessionOn starts a session on one surface with field set to value, and
// answers the refusal's text, "" for one that started.
func createSessionOn(t *testing.T, svc *Service, surface, field string, value any) string {
	t.Helper()
	a := newModelSurfaces(t, svc).a
	body := map[string]any{"ownerId": "tea-a", "repo": "bex-co/example", field: value,
		"agentConfig": map[string]any{"agent": "codex", "model": "gpt-5", "task": "fix the tests"}}
	switch surface {
	case "REST":
		if status, _, text := restRefusal(a, http.MethodPost, "/v1/agent-sessions", body, "alice"); status != http.StatusCreated {
			return text
		}
		return ""
	case "GraphQL":
		result := graphql.Do(graphql.Params{Schema: environmentSchema(t, svc), Context: caller("alice"), VariableValues: map[string]any{"v": value},
			RequestString: `mutation($v: String) { createAgentSession(ownerId: "tea-a", repo: "bex-co/example", agentConfig: {agent: "codex", model: "gpt-5", task: "fix the tests"}, ` + field + `: $v) { id } }`})
		if len(result.Errors) == 0 {
			return ""
		}
		text, _ := json.Marshal(result.Errors)
		return string(text)
	default:
		_, text := a.mcp(surface, body, "alice")
		return text
	}
}

// blankSessionIDs are the sessions a create names, with the surfaces that take
// each one and the refusal a blank one reads.
var blankSessionIDs = []struct {
	field, refusal string
	surfaces       []string
}{
	{"resumeSessionId", "resumeSessionId must name the session to wake; leave it out to start a new one",
		[]string{"REST", "create_agent_session", "spawn_agent_session"}},
	{"parentSessionId", "parentSessionId must name the session to start this one under; leave it out to start one with no parent",
		[]string{"REST", "GraphQL", "create_agent_session", "spawn_agent_session"}},
}

// w34-routine/619: a caller whose variable is empty sends resumeSessionId "".
// Read as left out, it started a new session where the caller meant to wake
// one, or one with no parent, outside that parent's spend ceiling.
func TestCreateRefusesABlankSessionID(t *testing.T) {
	for _, tc := range blankSessionIDs {
		for _, surface := range tc.surfaces {
			for _, blank := range []string{"", "   "} {
				t.Run(tc.field+"/"+surface+"/"+blank, func(t *testing.T) {
					svc, st, _, lifecycle := fixture()
					text := createSessionOn(t, svc, surface, tc.field, blank)
					if !strings.Contains(text, tc.refusal) || !strings.Contains(text, "AGENT_SESSION_INPUT_INVALID") {
						t.Errorf("%s %q = %q, want AGENT_SESSION_INPUT_INVALID: %s", tc.field, blank, text, tc.refusal)
					}
					if len(st.rows) != 0 || lifecycle.created != 0 {
						t.Errorf("a refused create left %d sessions and %d sandboxes", len(st.rows), lifecycle.created)
					}
				})
			}
		}
	}
}

// A null on REST and GraphQL is an id left out (MCP's input schema refuses
// one): a new session starts, with no parent.
func TestCreateReadsANullSessionIDAsLeftOut(t *testing.T) {
	for _, tc := range blankSessionIDs {
		for _, surface := range tc.surfaces {
			if surface != "REST" && surface != "GraphQL" {
				continue
			}
			t.Run(tc.field+"/"+surface, func(t *testing.T) {
				svc, st, _, _ := fixture()
				if text := createSessionOn(t, svc, surface, tc.field, nil); text != "" {
					t.Fatalf("%s null refused: %s", tc.field, text)
				}
				if len(st.rows) != 1 {
					t.Errorf("%d sessions, want the new one", len(st.rows))
				}
			})
		}
	}
}
