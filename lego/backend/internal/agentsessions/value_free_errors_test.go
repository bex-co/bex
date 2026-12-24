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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A refusal names the field and what it accepts, and never repeats what the
// caller sent: a secret pasted into the wrong field must not come back in a
// message, REST params, GraphQL extensions or an MCP tool error (ADR006,
// w22/m1214; w34-routine/441, 471, 514).

// marker stands for a secret sent as an argument's value; envMarker is the
// same in an env var name's shape, for the fields that check that first.
const (
	marker    = "SECRET-MARKER-7f3a"
	envMarker = "SECRET_MARKER_7F3A"
)

// markerPattern finds either marker in any case, so a value lowercased or
// trimmed on its way back still counts.
var markerPattern = regexp.MustCompile(`(?i)secret[-_]marker[-_]7f3a`)

// refusedWithoutTheValue fails unless err is code's refusal wrapping sentinel
// and no marker reaches its message, its REST params or its GraphQL
// extensions. It returns the refusal.
func refusedWithoutTheValue(t *testing.T, label string, err error, code string, sentinel error) *core.CodedError {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != code || !errors.Is(err, sentinel) {
		t.Fatalf("%s = %#v, want %s wrapping %v", label, err, code, sentinel)
	}
	params, _ := json.Marshal(coded.Params)
	extensions, _ := json.Marshal(coded.Extensions())
	for part, text := range map[string]string{"message": err.Error(), "params": string(params), "extensions": string(extensions)} {
		if markerPattern.MatchString(text) {
			t.Errorf("%s: the %s repeats the value: %s", label, part, text)
		}
	}
	return coded
}

// withoutTheValue fails when text, a whole REST body, GraphQL errors list or
// MCP tool error, repeats a marker.
func withoutTheValue(t *testing.T, label, text string) {
	t.Helper()
	if markerPattern.MatchString(text) {
		t.Errorf("%s repeats the value: %s", label, text)
	}
}

// gqlRefusal runs query with vars as who and returns the first error's code
// and the whole errors list as JSON, messages and extensions included.
func gqlRefusal(t *testing.T, svc *Service, who, query string, vars map[string]any) (string, string) {
	t.Helper()
	result := graphql.Do(graphql.Params{Schema: environmentSchema(t, svc), Context: caller(who), RequestString: query, VariableValues: vars})
	if len(result.Errors) == 0 {
		t.Fatalf("GraphQL %s answered %v, want a refusal", query, result.Data)
	}
	all, _ := json.Marshal(result.Errors)
	code, _ := result.Errors[0].Extensions["code"].(string)
	return code, string(all)
}

// restRefusal serves one request as who through a and returns the status, the
// code and the raw body.
func restRefusal(a *automationAdapters, method, path string, body any, who string) (int, string, string) {
	a.t.Helper()
	status, out := a.rest(method, path, body, who)
	raw, _ := json.Marshal(out)
	code, _ := out["code"].(string)
	return status, code, string(raw)
}

// w34-routine/441: the agent environment's agent, model, provider and
// template refusals name the field, the entry's index and what it accepts.
func TestEnvironmentRefusalsDoNotRepeatTheValue(t *testing.T) {
	enablePlatformCatalog(t)
	for _, tc := range []struct {
		field string
		body  map[string]any
		code  string
		says  string
	}{
		{"acknowledgeAgentDataUse", map[string]any{"acknowledgeAgentDataUse": []any{marker}}, AgentListInvalidCode, "acknowledgeAgentDataUse[0] must be an agent profile that needs a data-use acknowledgement"},
		{"enabledAgents", map[string]any{"enabledAgents": []any{"claude", marker}}, AgentListInvalidCode, "enabledAgents[1] must be an agent profile: one of "},
		{"enabledModels", map[string]any{"enabledModels": []any{catalogDefault, marker}}, ModelListInvalidCode, "enabledModels[1] is not a platform catalog model; the catalog offers " + catalogDefault},
		{"enabledProviders", map[string]any{"enabledProviders": []any{marker}}, ModelListInvalidCode, "enabledProviders[0] is not a provider of the platform catalog, whose providers are deepseek, anthropic"},
		{"defaultTemplate", map[string]any{"defaultTemplate": marker}, CodeEnvironmentTemplateInvalid, "defaultTemplate is not an agent template; use one of agent (2 CPU, 4 GB), agent-4c-8g (4 CPU, 8 GB)"},
		{"defaultModel", map[string]any{"defaultModel": marker}, CodeEnvironmentModelNotOffered, "; defaultModel is not one of them"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			svc := environmentService("tea-a", newFakeEnvironments())
			var input EnvironmentInput
			raw, _ := json.Marshal(tc.body)
			if err := json.Unmarshal(raw, &input); err != nil {
				t.Fatal(err)
			}
			_, err := svc.UpdateEnvironment(caller("admin"), "tea-a", input)
			coded := refusedWithoutTheValue(t, "service", err, tc.code, core.ErrBadRequest)
			if coded.Params["field"] != tc.field || !strings.Contains(coded.Error(), tc.says) {
				t.Errorf("refusal = %q %v, want field %s saying %q", coded.Error(), coded.Params, tc.field, tc.says)
			}

			a := newModelSurfaces(t, svc).a
			if status, code, body := restRefusal(a, http.MethodPatch, "/v1/agent-environment?ownerId=tea-a", tc.body, "admin"); status != http.StatusBadRequest || code != tc.code {
				t.Errorf("REST = %d %s", status, body)
			} else {
				withoutTheValue(t, "REST", body)
			}
			if _, text := a.mcp("update_agent_environment", withOwner(tc.body), "admin"); !strings.HasPrefix(text, tc.code+": ") {
				t.Errorf("MCP = %q, want %s", text, tc.code)
			} else {
				withoutTheValue(t, "MCP", text)
			}
			code, errs := gqlRefusal(t, svc, "admin", `mutation($input: AgentEnvironmentInput!) { updateAgentEnvironment(ownerId: "tea-a", input: $input) { defaultTemplate } }`,
				map[string]any{"input": tc.body})
			if code != tc.code {
				t.Errorf("GraphQL = %s, want %s", errs, tc.code)
			}
			withoutTheValue(t, "GraphQL", errs)
		})
	}
}

// w34-routine/441's session side, and the other refusals a create, a child
// or a tool-output read built from what the caller sent.
func TestSessionRefusalsDoNotRepeatTheValue(t *testing.T) {
	enablePlatformCatalog(t)
	create := func(edit func(*CreateRequest)) error {
		t.Helper()
		svc, _, _ := sessionWithEnvironment(t, nil)
		svc.Skills, svc.AttachmentCopier = newFakeSkills(), &fakeCopier{}
		in := createInput()
		in.AgentConfig = AgentConfig{Agent: "claude", Task: "fix the tests"}
		edit(&in)
		_, err := svc.Create(caller("alice"), in)
		return err
	}

	err := create(func(in *CreateRequest) { in.AgentConfig.Model = marker })
	if coded := refusedWithoutTheValue(t, "agentConfig.model", err, CodeSessionModelNotOffered, core.ErrBadRequest); coded.Params["field"] != "agentConfig.model" ||
		!strings.HasSuffix(coded.Error(), "; agentConfig.model is not one of them") {
		t.Errorf("model refusal = %q %v", coded.Error(), coded.Params)
	}
	err = create(func(in *CreateRequest) { in.AgentConfig.Template = marker })
	if coded := refusedWithoutTheValue(t, "agentConfig.template", err, "AGENT_SESSION_INPUT_INVALID", core.ErrBadRequest); coded.Params["field"] != "agentConfig.template" ||
		!strings.HasPrefix(coded.Error(), "agentConfig.template is not an agent template; use one of agent") {
		t.Errorf("template refusal = %q %v", coded.Error(), coded.Params)
	}
	err = create(func(in *CreateRequest) { in.Tags = []string{"triage", marker} })
	if coded := refusedWithoutTheValue(t, "tags", err, tagsInvalidCode, core.ErrBadRequest); coded.Params["index"] != 1 ||
		coded.Error() != "tags[1] must match [a-z0-9:_-]{1,64}" {
		t.Errorf("tag refusal = %q %v", coded.Error(), coded.Params)
	}
	err = create(func(in *CreateRequest) { in.SecretNames = []string{envMarker} })
	if coded := refusedWithoutTheValue(t, "secretNames", err, codeSecretNotFound, core.ErrNotFound); coded.Params["field"] != "secretNames" || coded.Params["index"] != 0 {
		t.Errorf("secretNames refusal params = %v, want the field and index 0", coded.Params)
	}
	err = create(func(in *CreateRequest) {
		in.Secrets = []SecretInput{{Name: envMarker, Value: "one"}, {Name: envMarker, Value: "two"}}
	})
	if coded := refusedWithoutTheValue(t, "duplicate inline secret", err, "AGENT_SECRET_DUPLICATE", core.ErrBadRequest); coded.Params["index"] != 1 {
		t.Errorf("duplicate secret params = %v, want index 1", coded.Params)
	}
	err = create(func(in *CreateRequest) { in.Secrets = []SecretInput{{Name: "BEX_" + envMarker, Value: "one"}} })
	refusedWithoutTheValue(t, "reserved secret name", err, "AGENT_SECRET_NAME_RESERVED", core.ErrBadRequest)
	err = create(func(in *CreateRequest) { in.Skills = []SkillInvocation{{Name: strings.ToLower(marker)}} })
	if coded := refusedWithoutTheValue(t, "skills", err, codeSkillNotFound, core.ErrNotFound); coded.Params["field"] != "skills" || coded.Params["index"] != 0 {
		t.Errorf("skills refusal params = %v, want the field and index 0", coded.Params)
	}

	attach, _, _, _, _, _ := attachmentFixture()
	if coded := refusedWithoutTheValue(t, "attachmentIds", attach.validateAttachmentIDs([]string{marker}), "AGENT_ATTACHMENT_INVALID", core.ErrBadRequest); coded.Params["index"] != 0 {
		t.Errorf("attachmentIds params = %v, want index 0", coded.Params)
	}
	attachMux := http.NewServeMux()
	attach.RegisterREST(attachMux)
	if status, code, body := restRefusal(&automationAdapters{t: t, svc: attach, mux: attachMux}, http.MethodGet, AttachmentUploadPath+"/"+marker+"?ownerId=tea-a", nil, "alice"); status != http.StatusNotFound || code != "AGENT_ATTACHMENT_NOT_FOUND" {
		t.Errorf("attachment lookup = %d %s", status, body)
	} else {
		withoutTheValue(t, "attachment lookup", body)
	}

	parent := store.AgentSession{SecretNames: []string{"API_TOKEN"}}
	_, err = (&Service{}).inheritSecrets(context.Background(), parent, SessionSecretsInput{SecretNames: []string{"API_TOKEN", envMarker}})
	if coded := refusedWithoutTheValue(t, "child secretNames", err, ChildSecretNotInheritedCode, core.ErrBadRequest); coded.Params["index"] != 1 ||
		!strings.HasPrefix(coded.Error(), "secretNames[1] is not one of the parent session's secrets") {
		t.Errorf("child secretNames refusal = %q %v", coded.Error(), coded.Params)
	}
	_, err = (&Service{}).inheritSecrets(context.Background(), parent, SessionSecretsInput{Secrets: []SecretInput{{Name: envMarker, Value: "v"}}})
	refusedWithoutTheValue(t, "child inline secrets", err, ChildSecretNotInheritedCode, core.ErrBadRequest)

	err = validateRepoSteps("setup", []RepoStep{{Name: marker, Run: "make"}, {Name: marker, Run: "make"}}, 10, 1024)
	if coded := refusedWithoutTheValue(t, "duplicate step name", err, "AGENT_REPO_ENVIRONMENT_INVALID", core.ErrBadRequest); coded.Params["index"] != 1 {
		t.Errorf("duplicate step params = %v, want index 1", coded.Params)
	}
	err = validateRepoSteps("setup", []RepoStep{{Name: marker, Run: " "}}, 10, 1024)
	refusedWithoutTheValue(t, "empty step command", err, "AGENT_REPO_ENVIRONMENT_INVALID", core.ErrBadRequest)

	refusedWithoutTheValue(t, "session id", validateSessionID(marker), "AGENT_SESSION_ID_INVALID", core.ErrBadRequest)
	refusedWithoutTheValue(t, "queued message id", validateQueuedMessageID(marker), "AGENT_QUEUED_MESSAGE_ID_INVALID", core.ErrBadRequest)

	svc, _, _, _ := fixture()
	view, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.toolOutputFetched(caller("alice"), view.ID, 0, marker)
	refusedWithoutTheValue(t, "toolCallId", err, "AGENT_SESSION_TOOL_OUTPUT_NOT_FOUND", core.ErrNotFound)
}

// w34-routine/471: a list filter refusal names the filter, never its value,
// in the service, on REST and on GraphQL.
func TestListFilterRefusalsDoNotRepeatTheValue(t *testing.T) {
	for _, tc := range []struct {
		field string
		req   ListRequest
	}{
		{"archived", ListRequest{Archived: marker}},
		{"phases", ListRequest{Phases: []string{marker}}},
		{"states", ListRequest{States: []string{marker}}},
		{"prStates", ListRequest{PRStates: []string{marker}}},
		{"phase", ListRequest{Phases: []string{marker}, QueryParams: true}},
		{"state", ListRequest{States: []string{marker}, QueryParams: true}},
		{"prState", ListRequest{PRStates: []string{marker}, QueryParams: true}},
		{"parentSessionId", ListRequest{ParentSessionID: marker}},
		{"automationId", ListRequest{AutomationID: marker}},
	} {
		_, err := tc.req.storeQuery()
		if coded := refusedWithoutTheValue(t, tc.field, err, "AGENT_SESSION_FILTER_INVALID", core.ErrBadRequest); coded.Params["field"] != tc.field {
			t.Errorf("%s params = %v, want the field", tc.field, coded.Params)
		}
	}

	svc, _, _, _ := fixture()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	a := &automationAdapters{t: t, svc: svc, mux: mux}
	for _, query := range []string{"archived", "phase", "state", "prState", "mine", "parentSessionId", "automationId"} {
		status, code, body := restRefusal(a, http.MethodGet, "/v1/agent-sessions?ownerId=tea-a&"+query+"="+marker, nil, "alice")
		if status != http.StatusBadRequest || code != "AGENT_SESSION_FILTER_INVALID" {
			t.Errorf("REST %s = %d %s", query, status, body)
		}
		withoutTheValue(t, "REST "+query, body)
	}
	for arg, typ := range map[string]string{"archived": "String", "phases": "[String!]", "states": "[String!]", "prStates": "[String!]", "parentSessionId": "String", "automationId": "String"} {
		value := any(marker)
		if strings.HasPrefix(typ, "[") {
			value = []any{marker}
		}
		code, errs := gqlRefusal(t, svc, "alice", `query($v: `+typ+`) { agentSessions(ownerId: "tea-a", `+arg+`: $v) { id } }`, map[string]any{"v": value})
		if code != "AGENT_SESSION_FILTER_INVALID" {
			t.Errorf("GraphQL %s = %s", arg, errs)
		}
		withoutTheValue(t, "GraphQL "+arg, errs)
	}
}

// w34-routine/587: a filter refusal lists the values the filter takes, under
// the name the call sent it as: REST's repeatable query parameter, or the entry
// of GraphQL's and MCP's list. A valid entry before it is not blamed.
func TestListFilterRefusalsNameTheArgumentAndItsValues(t *testing.T) {
	svc, _, _, _ := fixture()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	a := &automationAdapters{t: t, svc: svc, mux: mux}
	for _, tc := range []struct {
		param, list, valid, values string
		taken                      func(values []string) ListRequest
	}{
		{"phase", "phases", "running", "creating|running|resuming|redispatching|completed|failed|canceling|canceled",
			func(v []string) ListRequest { return ListRequest{Phases: v} }},
		{"state", "states", "working", "working|succeeded|failed|canceled",
			func(v []string) ListRequest { return ListRequest{States: v} }},
		{"prState", "prStates", "open", "open|merged|closed",
			func(v []string) ListRequest { return ListRequest{PRStates: v} }},
	} {
		all := tc.taken(strings.Split(tc.values, "|"))
		if _, err := all.storeQuery(); err != nil {
			t.Errorf("%s refuses a value its refusal lists: %v", tc.list, err)
		}
		want := tc.param + " must be one of " + tc.values
		if _, out := a.rest(http.MethodGet, "/v1/agent-sessions?ownerId=tea-a&"+tc.param+"="+tc.valid+"&"+tc.param+"="+marker, nil, "alice"); out["message"] != want {
			t.Errorf("REST %s = %v, want %q", tc.param, out, want)
		}
		want = tc.list + "[1] must be one of " + tc.values
		if _, errs := gqlRefusal(t, svc, "alice", `query($v: [String!]) { agentSessions(ownerId: "tea-a", `+tc.list+`: $v) { id } }`, map[string]any{"v": []any{tc.valid, marker}}); !strings.Contains(errs, `"message":"`+want+`"`) {
			t.Errorf("GraphQL %s = %s, want %q", tc.list, errs, want)
		}
		res, err := newMCPClient(t, caller("alice"), svc).CallTool(caller("alice"), &mcp.CallToolParams{Name: "list_agent_sessions", Arguments: map[string]any{tc.list: []string{tc.valid, marker}}})
		if err != nil {
			t.Fatal(err)
		}
		if text, _ := res.Content[0].(*mcp.TextContent); !res.IsError || text == nil || !strings.Contains(text.Text, want) {
			t.Errorf("MCP %s = %+v, want %q", tc.list, res.Content[0], want)
		}
	}
}

// w34-routine/471: an id or name that names nothing answers the kind of thing
// it should have named on every surface, never the reference itself.
func TestLookupRefusalsDoNotRepeatTheValue(t *testing.T) {
	svc, _ := automationTestService("tea-a", newFakeAutomations())
	svc.Skills = newFakeSkills()
	svc.ModelKeys = &fakeModelKeys{}
	svc.SecretScopes = newFakeSecretScopes()
	svc.RepoEnvs = newFakeRepoEnvs()
	svc.RepoBuilds = &recordingRepoBuilds{}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	a := &automationAdapters{t: t, svc: svc, mux: mux}
	for _, tc := range []struct {
		name, code, value string
		method, path      string // REST, the value appended
		query             string // GraphQL, the value as $v
		tool, arg         string // MCP, the value as arg
	}{
		{"skill", codeSkillNotFound, marker, http.MethodGet, "/v1/agent-skills/",
			`query($v: String!) { agentSkill(ownerId: "tea-a", skill: $v) { id } }`, "get_agent_skill", "skill"},
		{"automation", CodeAutomationNotFound, marker, http.MethodGet, "/v1/agent-automations/",
			`query($v: String!) { agentAutomation(ownerId: "tea-a", id: $v) { id } }`, "get_agent_automation", "automation"},
		{"repository environment build", "AGENT_REPO_ENVIRONMENT_BUILD_NOT_FOUND", marker, http.MethodGet, "/v1/agent-repo-environment-builds/",
			`query($v: String!) { agentRepoEnvironmentBuild(ownerId: "tea-a", id: $v) { id } }`, "get_agent_repo_environment_build", "id"},
		{"secret", codeSecretNotFound, envMarker, http.MethodDelete, "/v1/agent-secrets/",
			`mutation($v: String!) { deleteAgentSecret(ownerId: "tea-a", name: $v) }`, "delete_agent_secret", "name"},
		{"repository environment", "AGENT_REPO_ENVIRONMENT_NOT_FOUND", marker, http.MethodDelete, "/v1/agent-repo-environments/acme/", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if status, code, body := restRefusal(a, tc.method, tc.path+tc.value+"?ownerId=tea-a", nil, "admin"); status != http.StatusNotFound || code != tc.code {
				t.Errorf("REST = %d %s, want 404 %s", status, body, tc.code)
			} else {
				withoutTheValue(t, "REST", body)
			}
			if tc.query != "" {
				code, errs := gqlRefusal(t, svc, "admin", tc.query, map[string]any{"v": tc.value})
				if code != tc.code {
					t.Errorf("GraphQL = %s, want %s", errs, tc.code)
				}
				withoutTheValue(t, "GraphQL", errs)
			}
			if tc.tool != "" {
				if _, text := a.mcp(tc.tool, withOwner(map[string]any{tc.arg: tc.value}), "admin"); !strings.HasPrefix(text, tc.code+": ") {
					t.Errorf("MCP = %q, want %s", text, tc.code)
				} else {
					withoutTheValue(t, "MCP", text)
				}
			}
		})
	}
}

// w34-routine/514: an automation body that does not decode, and a schedule
// that does not parse, are refused without repeating a value, a Go type or a
// struct name. An identifier-shaped unknown field is named (ADR006's
// exception, core.SafeJSONDecodeError); its value never is.
func TestAutomationRefusalsDoNotRepeatTheValue(t *testing.T) {
	a := newAutomationAdapters(t)
	withTemplate := func(edit func(tpl map[string]any)) map[string]any {
		body := automationBody("nightly")
		edit(body["template"].(map[string]any))
		return body
	}
	for _, tc := range []struct {
		name  string
		body  map[string]any
		field string
		says  string
	}{
		{"an unknown field not shaped like an identifier", withTemplate(func(tpl map[string]any) { tpl[marker+" key"] = "x" }), "template", "request body contains an unknown field"},
		{"an unknown identifier-shaped field with a secret value", withTemplate(func(tpl map[string]any) { tpl["bogusField"] = marker }), "template", `request body contains unknown field "bogusField"`},
		{"a secret where a number goes", withTemplate(func(tpl map[string]any) { tpl["maxSpendUSD"] = marker }), "template", `request body contains an invalid value for field "maxSpendUSD"`},
		{"a number where a string goes", withTemplate(func(tpl map[string]any) { tpl["task"] = 123 }), "template", `request body contains an invalid value for field "task"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, req := range []struct{ method, path string }{
				{http.MethodPost, "/v1/agent-automations?ownerId=tea-a"},
				{http.MethodPatch, "/v1/agent-automations/aut-00000000000000000000?ownerId=tea-a"},
			} {
				status, out := a.rest(req.method, req.path, tc.body, "dev")
				raw, _ := json.Marshal(out)
				params, _ := out["params"].(map[string]any)
				if status != http.StatusBadRequest || out["code"] != CodeAutomationInvalid || params["field"] != tc.field || !strings.Contains(out["message"].(string), tc.says) {
					t.Errorf("%s = %d %s, want 400 %s on %s saying %q", req.method, status, raw, CodeAutomationInvalid, tc.field, tc.says)
				}
				withoutTheValue(t, req.method, string(raw))
				if text := string(raw); strings.Contains(text, "plain") || strings.Contains(text, "Go ") || strings.Contains(text, "AutomationTemplate") {
					t.Errorf("%s names a Go type: %s", req.method, text)
				}
			}
		})
	}

	// The GraphQL input's own decode, which the schema's types leave little to
	// refuse, takes the same path.
	_, err := automationInputArg(map[string]any{"name": "x", "template": map[string]any{"task": "t", marker + " key": 1}})
	refusedWithoutTheValue(t, "GraphQL input", err, CodeAutomationInvalid, core.ErrBadRequest)

	cron := automationBody("nightly")
	cron["triggers"] = []any{map[string]any{"type": "schedule", "schedule": map[string]any{"frequency": "custom", "cron": marker, "timezone": "UTC"}}}
	const cronRule = "cron must be a valid five-field expression: minute hour day-of-month month day-of-week"
	if status, code, body := restRefusal(a, http.MethodPost, "/v1/agent-automations?ownerId=tea-a", cron, "dev"); status != http.StatusBadRequest ||
		code != CodeAutomationScheduleInvalid || !strings.Contains(body, cronRule) {
		t.Errorf("REST cron = %d %s", status, body)
	} else {
		withoutTheValue(t, "REST cron", body)
	}
	if _, text := a.mcp("create_agent_automation", withOwner(cron), "dev"); text != CodeAutomationScheduleInvalid+": "+cronRule {
		t.Errorf("MCP cron = %q", text)
	}
	code, errs := gqlRefusal(t, a.svc, "dev", `mutation($input: AgentAutomationInput!) { createAgentAutomation(ownerId: "tea-a", input: $input) { id } }`,
		map[string]any{"input": map[string]any{"name": "nightly", "triggers": cron["triggers"], "template": map[string]any{
			"task": "update the dependencies", "repo": "bex-co/example", "agentConfig": map[string]any{"agent": "codex", "model": "gpt-5"}}}})
	if code != CodeAutomationScheduleInvalid {
		t.Errorf("GraphQL cron = %s", errs)
	}
	withoutTheValue(t, "GraphQL cron", errs)
}

// w22/m1215: an egress refusal names the entry by its index in the list the
// caller sent, never its value: the agent environment's customHosts on every
// surface, and a session's egressAllowlist. A list the caller did not send in
// that order, the workspace's hosts merged with the request's, names none.
func TestEgressRefusalsNameTheIndexNotTheValue(t *testing.T) {
	host := strings.ToLower(marker) + ".example.com"
	for _, tc := range []struct {
		name   string
		hosts  []any
		reason string
		index  int
	}{
		{"whitespace", []any{"docs.example.com", host + " "}, "whitespace", 1},
		{"scheme", []any{"https://" + host}, "not_a_hostname", 0},
		{"private name", []any{"docs.example.com", strings.ToLower(marker) + ".internal"}, "private_name", 1},
		{"duplicate", []any{host, "docs.example.com", strings.ToUpper(host)}, "duplicate", 2},
		{"github baseline", []any{host, "docs.example.com", "github.com"}, "already_baseline", 2},
		{"model provider", []any{host, "api.anthropic.com"}, "already_baseline", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := environmentService("tea-a", newFakeEnvironments())
			body := map[string]any{"customHosts": tc.hosts}
			var input EnvironmentInput
			raw, _ := json.Marshal(body)
			if err := json.Unmarshal(raw, &input); err != nil {
				t.Fatal(err)
			}
			_, err := svc.UpdateEnvironment(caller("admin"), "tea-a", input)
			coded := refusedWithoutTheValue(t, "service", err, "AGENT_ENVIRONMENT_HOSTS_INVALID", core.ErrBadRequest)
			if coded.Params["field"] != "customHosts" || coded.Params["reason"] != tc.reason || coded.Params["index"] != tc.index {
				t.Errorf("params = %v, want customHosts %s at %d", coded.Params, tc.reason, tc.index)
			}

			a := newModelSurfaces(t, svc).a
			if status, code, out := restRefusal(a, http.MethodPatch, "/v1/agent-environment?ownerId=tea-a", body, "admin"); status != http.StatusBadRequest || code != "AGENT_ENVIRONMENT_HOSTS_INVALID" {
				t.Errorf("REST = %d %s", status, out)
			} else {
				withoutTheValue(t, "REST", out)
			}
			if _, text := a.mcp("update_agent_environment", withOwner(body), "admin"); !strings.HasPrefix(text, "AGENT_ENVIRONMENT_HOSTS_INVALID: ") {
				t.Errorf("MCP = %q", text)
			} else {
				withoutTheValue(t, "MCP", text)
			}
			code, errs := gqlRefusal(t, svc, "admin", `mutation($input: AgentEnvironmentInput!) { updateAgentEnvironment(ownerId: "tea-a", input: $input) { customHosts } }`,
				map[string]any{"input": body})
			if code != "AGENT_ENVIRONMENT_HOSTS_INVALID" || !strings.Contains(errs, fmt.Sprintf(`"index":%d`, tc.index)) {
				t.Errorf("GraphQL = %s, want the index %d", errs, tc.index)
			}
			withoutTheValue(t, "GraphQL", errs)
		})
	}

	svc, _, _ := sessionWithEnvironment(t, nil)
	in := createInput()
	in.AgentConfig = AgentConfig{Agent: "claude", Task: "fix the tests"}
	in.EgressAllowlist = []string{"docs.example.com", "https://" + host}
	_, err := svc.Create(caller("alice"), in)
	if coded := refusedWithoutTheValue(t, "egressAllowlist", err, "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID", core.ErrBadRequest); coded.Params["index"] != 1 {
		t.Errorf("egressAllowlist params = %v, want index 1", coded.Params)
	}

	// A workspace host saved before a rule tightened fails only in the merged
	// list, where a position names nothing the caller sent.
	_, _, err = createEgress(AgentConfig{Agent: "codex"}, []string{"a.example.com", strings.ToLower(marker) + ".internal"}, []string{"b.example.com"}, false)
	if coded := refusedWithoutTheValue(t, "merged", err, "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID", core.ErrBadRequest); coded.Params["reason"] != "private_name" {
		t.Errorf("merged params = %v, want private_name", coded.Params)
	} else if _, named := coded.Params["index"]; named {
		t.Errorf("merged params = %v, want no index", coded.Params)
	}
}

// w22/m1215: an outputSchema the JSON Schema compiler refuses is named by
// the rule, and where the compiler places it by the JSON pointer and the
// metaschema keyword, never by the compiler's text, which quotes a $ref's URL,
// a pattern or the value that failed.
func TestOutputSchemaRefusalsNameTheRuleNotTheValue(t *testing.T) {
	for _, tc := range []struct {
		name   string
		schema map[string]any
		want   string
	}{
		{"a remote $ref", map[string]any{"$ref": "https://" + marker + ".example/s.json"}, "$ref must point inside the schema"},
		{"a relative $ref", map[string]any{"properties": map[string]any{"a": map[string]any{"$ref": marker + ".json"}}}, "$ref must point inside the schema"},
		{"a dangling local $ref", map[string]any{"$ref": "#/$defs/" + marker}, "$ref must name a location the schema has"},
		{"a malformed pattern", map[string]any{"properties": map[string]any{"a": map[string]any{"pattern": "(" + marker}}}, "/properties/a/pattern fails the JSON Schema Draft 7 metaschema's format rule"},
		{"an anchor", map[string]any{"$anchor": "1" + marker}, "/$anchor fails the JSON Schema 2020-12 metaschema's pattern rule"},
		{"an enum that is not a list", map[string]any{"enum": marker}, "/enum fails the JSON Schema Draft 7 metaschema's type rule"},
		{"another dialect", map[string]any{"$schema": "https://" + marker + ".example/schema"}, "$schema must be " + outputSchemaDraft7 + "# or " + outputSchemaDraft2020},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, _, _ := fixture()
			req := createInput()
			req.OutputSchema = tc.schema
			_, err := svc.Create(caller("alice"), req)
			coded := refusedWithoutTheValue(t, "Create outputSchema", err, codeOutputSchemaInvalid, core.ErrBadRequest)
			if !strings.Contains(coded.Error(), tc.want) {
				t.Errorf("Create outputSchema = %q, want it to name %q", coded.Error(), tc.want)
			}
		})
	}
}
