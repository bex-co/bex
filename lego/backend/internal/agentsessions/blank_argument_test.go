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
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// keyHeaderSurface is REST with the key in its Idempotency-Key header.
const keyHeaderSurface = "REST header"

// sendOn sends body on one surface: to a REST path, as the variables of a
// GraphQL mutation, or to the MCP tool the surface names. It answers the
// refusal's text, "" for a call that went through.
func sendOn(t *testing.T, a *automationAdapters, surface, path, mutation string, body map[string]any, as string) string {
	t.Helper()
	switch surface {
	case "REST":
		if status, _, text := restRefusal(a, http.MethodPost, path, body, as); status >= http.StatusBadRequest {
			return text
		}
		return ""
	case keyHeaderSurface:
		key, _ := body["idempotencyKey"].(string)
		delete(body, "idempotencyKey")
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw))).WithContext(caller(as))
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		a.mux.ServeHTTP(rec, req)
		if rec.Code >= http.StatusBadRequest {
			return rec.Body.String()
		}
		return ""
	case "GraphQL":
		result := graphql.Do(graphql.Params{Schema: environmentSchema(t, a.svc), Context: caller(as), RequestString: mutation, VariableValues: body})
		if len(result.Errors) == 0 {
			return ""
		}
		text, _ := json.Marshal(result.Errors)
		return string(text)
	default:
		_, text := a.mcp(surface, body, as)
		return text
	}
}

// createSessionOn starts a session on one surface with field set to value.
func createSessionOn(t *testing.T, svc *Service, surface, field string, value any) string {
	t.Helper()
	body := map[string]any{"ownerId": "tea-a", "repo": "bex-co/example",
		"agentConfig": map[string]any{"agent": "codex", "model": "gpt-5", "task": "fix the tests"}}
	body[field] = value
	declared, sent := "", ""
	if field != "repo" {
		declared, sent = ", $"+field+": String", ", "+field+": $"+field
	}
	return sendOn(t, newModelSurfaces(t, svc).a, surface, "/v1/agent-sessions", `mutation($ownerId: String, $repo: String!, $agentConfig: AgentSessionConfigInput!`+declared+`) {
		createAgentSession(ownerId: $ownerId, repo: $repo, agentConfig: $agentConfig`+sent+`) { id } }`, body, "alice")
}

const blankKey = "idempotencyKey must be 1-128 printable ASCII characters; leave it out to send the request without one"

// blankCreateArguments are what a create names, with the surfaces where each
// one can be left out and the refusal a blank one reads.
var blankCreateArguments = []struct {
	field, code, refusal string
	surfaces             []string
}{
	{"resumeSessionId", "AGENT_SESSION_INPUT_INVALID", "resumeSessionId must name the session to wake; leave it out to start a new one",
		[]string{"REST", "create_agent_session", "spawn_agent_session"}},
	{"parentSessionId", "AGENT_SESSION_INPUT_INVALID", "parentSessionId must name the session to start this one under; leave it out to start one with no parent",
		[]string{"REST", "GraphQL", "create_agent_session", "spawn_agent_session"}},
	{"repo", "AGENT_SESSION_INPUT_INVALID", "repo must name the repository to work on; leave it out for a session with no repository",
		[]string{"REST", "create_agent_session", "spawn_agent_session"}},
	{"idempotencyKey", "AGENT_SESSION_IDEMPOTENCY_KEY_INVALID", blankKey,
		[]string{"REST", keyHeaderSurface, "GraphQL", "create_agent_session", "spawn_agent_session"}},
}

// w34-routine/619, 622: a caller whose variable is empty sends "". Read as left
// out, a blank resumeSessionId started a new session where the caller meant to
// wake one, a blank parentSessionId one outside that parent's spend ceiling, a
// blank repo one with nothing to work on, and a blank idempotencyKey a second
// one for the retry it was to guard.
func TestCreateRefusesABlankArgument(t *testing.T) {
	for _, tc := range blankCreateArguments {
		for _, surface := range tc.surfaces {
			for _, blank := range []string{"", "   "} {
				t.Run(tc.field+"/"+surface+"/"+blank, func(t *testing.T) {
					svc, st, _, lifecycle := fixture()
					text := createSessionOn(t, svc, surface, tc.field, blank)
					if !strings.Contains(text, tc.refusal) || !strings.Contains(text, tc.code) {
						t.Errorf("%s %q = %q, want %s: %s", tc.field, blank, text, tc.code, tc.refusal)
					}
					if len(st.rows) != 0 || lifecycle.created != 0 {
						t.Errorf("a refused create left %d sessions and %d sandboxes", len(st.rows), lifecycle.created)
					}
				})
			}
		}
	}
}

// A null on REST and GraphQL is an argument left out (MCP's input schema
// refuses one): a new session starts.
func TestCreateReadsANullArgumentAsLeftOut(t *testing.T) {
	for _, tc := range blankCreateArguments {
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

// createAgentSession requires repo, so there a blank one is how a caller, the
// dashboard included, asks for a session with no repository.
func TestABlankRepoStartsASessionWithNoneOnGraphQL(t *testing.T) {
	for _, blank := range []string{"", "   "} {
		svc, st, _, _ := fixture()
		if text := createSessionOn(t, svc, "GraphQL", "repo", blank); text != "" {
			t.Fatalf("repo %q refused: %s", blank, text)
		}
		for _, row := range st.rows {
			if row.Repo != "" || row.Branch != "" {
				t.Errorf("repo %q started a session on %q %q, want none", blank, row.Repo, row.Branch)
			}
		}
		if len(st.rows) != 1 {
			t.Errorf("repo %q started %d sessions, want one", blank, len(st.rows))
		}
	}
}

// w34-routine/622: a message sent with a blank key had no guard, so its retry
// ran a second turn.
func TestSteerRefusesABlankIdempotencyKey(t *testing.T) {
	steer := func(t *testing.T, svc *Service, id, surface string, key any) string {
		body := map[string]any{"prompt": "and the docs", "idempotencyKey": key}
		if surface != "REST" && surface != keyHeaderSurface {
			body["id"] = id
		}
		return sendOn(t, newModelSurfaces(t, svc).a, surface, "/v1/agent-sessions/"+id+"/steer",
			`mutation($id: String!, $prompt: String!, $idempotencyKey: String) { steerAgentSession(id: $id, prompt: $prompt, idempotencyKey: $idempotencyKey) { id } }`, body, "alice")
	}
	for _, surface := range []string{"REST", keyHeaderSurface, "GraphQL", "send_agent_session_message", "steer_agent_session"} {
		t.Run(surface, func(t *testing.T) {
			svc, st, _, id := steerableFixture(t)
			for _, blank := range []string{"", "   "} {
				if text := steer(t, svc, id, surface, blank); !strings.Contains(text, blankKey) || !strings.Contains(text, "AGENT_SESSION_IDEMPOTENCY_KEY_INVALID") {
					t.Errorf("idempotencyKey %q = %q, want %s", blank, text, blankKey)
				}
			}
			if turns := st.rows[id].Turns; turns != 1 {
				t.Errorf("a refused message left the session at turn %d, want 1", turns)
			}
			if surface != "REST" && surface != "GraphQL" {
				return
			}
			if text := steer(t, svc, id, surface, nil); text != "" || st.rows[id].Turns != 2 {
				t.Errorf("idempotencyKey null = %q at turn %d, want a second turn", text, st.rows[id].Turns)
			}
		})
	}
}

// saveAutomationRepo saves an automation on repo through surface, a new one or
// the one id names, and returns the refusal's text, or none.
func saveAutomationRepo(t *testing.T, a *automationAdapters, surface, id string, repo any) string {
	t.Helper()
	const create = `mutation($input: AgentAutomationInput!) { createAgentAutomation(ownerId: "tea-a", input: $input) { id } }`
	body := automationBody("nightly")
	body["template"].(map[string]any)["repo"] = repo
	path, mutation, tool := "/v1/agent-automations?ownerId=tea-a", create, "create_agent_automation"
	if id != "" {
		mutation, tool = strings.Replace(create, `createAgentAutomation(ownerId: "tea-a"`, `updateAgentAutomation(ownerId: "tea-a", id: "`+id+`"`, 1), "update_agent_automation"
	}
	switch surface {
	case "GraphQL":
		body = map[string]any{"input": body}
	case "MCP":
		surface, body = tool, withOwner(body)
		if id != "" {
			body["automation"] = id
		}
	case "REST":
		if id != "" {
			if status, _, text := restRefusal(a, http.MethodPatch, "/v1/agent-automations/"+id+"?ownerId=tea-a", body, "dev"); status != http.StatusOK {
				return text
			}
			return ""
		}
	}
	return sendOn(t, a, surface, path, mutation, body, "dev")
}

// w34-routine/622: an automation saved with a blank repository started a
// session with nothing to work on, on every fire.
func TestAutomationRefusesABlankRepository(t *testing.T) {
	const refusal = "template.repo must name the repository to work on; leave it out for a session with no repository"
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			a := newAutomationAdapters(t)
			refused := func(id string) {
				t.Helper()
				for _, blank := range []string{"", "   "} {
					if text := saveAutomationRepo(t, a, surface, id, blank); !strings.Contains(text, refusal) || !strings.Contains(text, "AGENT_SESSION_INPUT_INVALID") {
						t.Errorf("template.repo %q = %q, want %s", blank, text, refusal)
					}
				}
			}
			refused("")
			if len(a.fake.rows) != 0 {
				t.Fatalf("a refused create left %d automations", len(a.fake.rows))
			}
			if text := saveAutomationRepo(t, a, surface, "", "bex-co/example"); text != "" || len(a.fake.rows) != 1 {
				t.Fatalf("create = %q with %d automations, want one", text, len(a.fake.rows))
			}
			for id, row := range a.fake.rows {
				refused(id)
				if after := a.fake.rows[id]; after.Version != row.Version || string(after.Template) != string(row.Template) {
					t.Errorf("a refused update left version %d template %s, was %d %s", after.Version, after.Template, row.Version, row.Template)
				}
				if surface == "MCP" {
					continue
				}
				if text := saveAutomationRepo(t, a, surface, id, nil); text != "" || strings.Contains(string(a.fake.rows[id].Template), `"repo"`) {
					t.Errorf("template.repo null = %q, template %s, want one with no repository", text, a.fake.rows[id].Template)
				}
			}
		})
	}
}
