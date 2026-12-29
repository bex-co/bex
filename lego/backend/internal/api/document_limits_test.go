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
	"encoding/json"
	"net/http"
	"runtime"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// answersWithin runs call and fails when it allocates more than limit bytes.
func answersWithin(t *testing.T, surface string, limit uint64, call func()) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	call()
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > limit {
		t.Errorf("%s allocated %d MiB, want at most %d", surface, got>>20, limit>>20)
	}
}

// A skill or a Blueprint past its limits gets the same answer on every
// surface, through the whole server, within a fixed amount of memory.
func TestDocumentsPastTheirLimitsAcrossSurfaces(t *testing.T) {
	ws, admin := ids.New(ids.Workspace), sessionOf("documents-admin")
	skills := &apiTestSkillStore{rows: map[string]store.AgentSkill{}, versions: map[string][]store.AgentSkillVersion{}}
	srv := NewServer(&core.Base{
		Authz:     apiSkillAuthz{admin.Subject: true},
		Workspace: apiSkillWorkspaceResolver{ws: ws, members: map[string]bool{admin.Subject: true}},
	}, Deps{AgentSkillStore: skills})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	status, created := restAs(t, srv, admin, http.MethodPost, "/v1/agent-skills?ownerId="+ws, `{"name":"saved","description":"d","body":"b"}`)
	saved, _ := created["id"].(string)
	if status != http.StatusCreated && status != http.StatusOK || saved == "" {
		t.Fatalf("create a skill = %d %v", status, created)
	}

	// Memory for the request, its decoding on the way in and the answer is
	// part of what each surface may take.
	const skillLimit, blueprintLimit = 64 << 20, 128 << 20
	nested := strings.Repeat("[", 5_000)
	unnested := strings.Repeat("]", 5_000)
	for name, c := range map[string]struct{ content, message string }{
		"frontmatter": {"---\nname: a\ndescription: d\nx: [" + strings.Repeat("a,", 1<<19) + "a]\n---\nb\n", "the SKILL.md frontmatter is at most 32 KiB"},
		"other keys":  {"---\nname: a\ndescription: d\nx: " + nested + "\n" + strings.Repeat("#\n", 5_000) + "a" + unnested + "\n---\nb\n", "a skill's other frontmatter is at most 16 KiB"},
	} {
		t.Run("skill "+name, func(t *testing.T) {
			body := string(mustJSON(t, map[string]string{"content": c.content}))
			for _, request := range [][2]string{{http.MethodPost, "/v1/agent-skills?ownerId=" + ws}, {http.MethodPatch, "/v1/agent-skills/" + saved}} {
				answersWithin(t, request[0], skillLimit, func() {
					status, answer := restAs(t, srv, admin, request[0], request[1], body)
					if status != http.StatusBadRequest || answer["code"] != "AGENT_SKILL_INVALID" || answer["message"] != c.message {
						t.Errorf("REST %s = %d %v, want 400 %q", request[0], status, answer, c.message)
					}
				})
			}
			for _, mutation := range []string{`createAgentSkill(ownerId: "` + ws + `", `, `updateAgentSkill(ownerId: "` + ws + `", skill: "` + saved + `", `} {
				answersWithin(t, mutation, skillLimit, func() {
					answer := graphqlDoVars(t, srv, admin, `mutation($input: AgentSkillInput!) { `+mutation+`input: $input) { id } }`, map[string]any{"input": map[string]any{"content": c.content}})
					if graphqlCode(answer) != "AGENT_SKILL_INVALID" || !strings.Contains(string(mustJSON(t, answer["errors"])), c.message) {
						t.Errorf("GraphQL %s = %v, want %q", mutation, answer["errors"], c.message)
					}
				})
			}
			for tool, args := range map[string]map[string]any{
				"create_agent_skill": {"workspaceId": ws, "content": c.content},
				"update_agent_skill": {"workspaceId": ws, "skill": saved, "content": c.content},
			} {
				answersWithin(t, tool, skillLimit, func() {
					answer := mcpCall(t, srv, admin, tool, args)
					if !answer.IsError || !strings.Contains(mcpText(answer), c.message) {
						t.Errorf("MCP %s = %s, want %q", tool, mcpText(answer), c.message)
					}
				})
			}
		})
	}

	entries := "{type: web, name: web, runtime: docker, envVars: [" + strings.Repeat("{a: b},", 8_000) + "{a: b}]}"
	for name, c := range map[string]struct{ manifest, code string }{
		"field paths":    {"? " + strings.Repeat("k", 40_000) + "\n: [" + strings.Repeat("a,", 9_998) + "a]\n", "BLUEPRINT_YAML_TEXT"},
		"many problems":  {"services: [" + entries + "]\n", "BLUEPRINT_MORE_PROBLEMS"},
		"aliased values": {"services:\n- {type: web, name: web, runtime: docker, dockerCommand: &a " + strings.Repeat("x", 200_000) + ", envVars: [" + strings.Repeat("{key: A, value: *a},", 999) + "{key: A, value: *a}]}\n", "BLUEPRINT_YAML_TEXT"},
	} {
		t.Run("Blueprint "+name, func(t *testing.T) {
			answers := map[string]string{}
			last := func(surface string, problems any) {
				var listed []struct{ Code, Error, Path string }
				if err := json.Unmarshal(mustJSON(t, problems), &listed); err != nil || len(listed) == 0 || len(listed) > 101 {
					t.Fatalf("%s lists %d problems, %v", surface, len(listed), err)
				}
				if got := listed[len(listed)-1]; got.Code != c.code {
					t.Errorf("%s ends with %s, want %s", surface, got.Code, c.code)
				}
				answers[surface] = string(mustJSON(t, listed))
			}
			answersWithin(t, "REST", blueprintLimit, func() {
				status, answer := restAs(t, srv, admin, http.MethodPost, "/v1/blueprints/validate", string(mustJSON(t, map[string]string{"ownerId": ws, "bexYaml": c.manifest})))
				if status != http.StatusOK || answer["valid"] != false {
					t.Fatalf("REST = %d, valid %v", status, answer["valid"])
				}
				last("REST", answer["errors"])
			})
			answersWithin(t, "GraphQL", blueprintLimit, func() {
				answer := graphqlDoVars(t, srv, admin, `query($manifest: String!) { validateBlueprint(ownerId: "`+ws+`", bexYaml: $manifest) { valid errorDetails { code error path } } }`, map[string]any{"manifest": c.manifest})
				if answer["errors"] != nil {
					t.Fatalf("GraphQL = %v", answer["errors"])
				}
				last("GraphQL", answer["data"].(map[string]any)["validateBlueprint"].(map[string]any)["errorDetails"])
			})
			answersWithin(t, "MCP", blueprintLimit, func() {
				answer := mcpCall(t, srv, admin, "validate_bex_yml", map[string]any{"bexYaml": c.manifest})
				if answer.IsError {
					t.Fatalf("MCP = %s", mcpText(answer))
				}
				var validation map[string]any
				if err := json.Unmarshal(mustJSON(t, answer.StructuredContent), &validation); err != nil {
					t.Fatal(err)
				}
				last("MCP", validation["errors"])
			})
			if answers["GraphQL"] != answers["REST"] || answers["MCP"] != answers["REST"] {
				t.Errorf("the surfaces differ:\nREST %.600s\nGraphQL %.600s\nMCP %.600s", answers["REST"], answers["GraphQL"], answers["MCP"])
			}
		})
	}
}
