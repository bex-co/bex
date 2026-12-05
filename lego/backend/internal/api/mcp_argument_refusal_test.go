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
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestMCPArgumentRefusalsAnswerRendersSentence is w5/208: Render's MCP server
// checks no input schema, so its handler answers a missing, mistyped or
// off-enum argument in pkg/validate's or its own words, and a tool sharing
// Render's name answers that whole sentence where the SDK's schema check
// refused the call. Each want is upstream's text at the pinned commit.
func TestMCPArgumentRefusalsAnswerRendersSentence(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")
	repo := "https://github.com/acme/app"
	for _, tc := range []struct {
		name string
		tool string
		args map[string]any
		want string
	}{
		// The note's three create_blueprint calls (pkg/validate/params.go,
		// pkg/blueprint/tools.go validateCreateBlueprintParams).
		{"missing", "create_blueprint", map[string]any{}, "required parameter not present: repoUrl"},
		{"mistyped", "create_blueprint", map[string]any{"repoUrl": 1}, "parameter repoUrl is not of expected type: string"},
		{"off-enum", "create_blueprint", map[string]any{"repoUrl": repo, "existingResources": "keep"}, "existingResources must be adopt or create_new"},
		{"mistyped bool", "create_blueprint", map[string]any{"repoUrl": repo, "autoSync": "yes"}, "parameter autoSync is not of expected type: bool"},
		{"null", "get_service", map[string]any{"serviceId": nil}, "parameter serviceId is not of expected type: string"},
		// A JSON number is a float64 to mcp-go, and a bex union type still
		// refuses what Render's reader refuses.
		{"number as string", "list_deploys", map[string]any{"serviceId": "web", "limit": "5"}, "parameter limit is not of expected type: float64"},
		{"union", "trigger_deploy", map[string]any{"serviceId": "web", "clearCache": 123}, "parameter clearCache is not of expected type: bool"},
		// Arrays: OptionalToolArrayParam and its items.
		{"not an array", "list_logs", map[string]any{"resource": "web"}, "parameter resource is not a valid array"},
		{"array item", "list_logs", map[string]any{"resource": []any{1}}, "parameter resource is not of expected type"},
		// validate.EnvVars has one sentence for any list it cannot read, and
		// updateEnvVars its own for none.
		{"envVars entry", "update_environment_variables", map[string]any{"serviceId": "web", "envVars": []any{map[string]any{"key": 1, "value": "x"}}}, "parameter envVars is not of expected type"},
		{"envVars string", "update_environment_variables", map[string]any{"serviceId": "web", "envVars": "A=1"}, "parameter envVars is not of expected type"},
		{"envVars missing", "update_environment_variables", map[string]any{"serviceId": "web"}, "Environment variables are required"},
		// get_metrics puts "<arg> parameter error: " in front.
		{"metrics missing", "get_metrics", map[string]any{"resourceId": "web"}, "metricTypes parameter error: required parameter not present: metricTypes"},
		{"metrics mistyped", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "resolution": "60"}, "resolution parameter error: parameter resolution is not of expected type: float64"},
		{"metrics item", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []any{1}}, "metricTypes must be an array of strings"},
		// The handler sentences of renderEnumRefusals.
		{"service type", "list_services", map[string]any{"type": "worker"}, `invalid type "worker": must be one of web_service, static_site, private_service, background_worker, cron_job`},
		{"list mode", "list_services", map[string]any{"mode": "tiny"}, `invalid mode "tiny": must be full or compact`},
		{"direction", "list_logs", map[string]any{"resource": []string{"web"}, "direction": "sideways"}, `invalid direction "sideways": must be one of: backward, forward`},
		{"aggregation", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "cpuUsageAggregationMethod": "P99"}, "invalid cpuUsageAggregationMethod: P99. Must be one of: AVG, MAX, MIN"},
		{"service plan", "create_web_service", map[string]any{"name": "w", "runtime": "node", "plan": "huge"}, "invalid service plan: huge"},
		{"key value plan", "create_key_value", map[string]any{"name": "kv", "plan": "huge"}, "invalid Key Value plan: huge"},
		// Render has no sentence for these, so the SDK's text stays, with
		// the value redacted: a runtime Render forwards to its REST API, the
		// custom plan Render answers with its dashboard's URL, a limit only
		// bex's integer schema refuses, a bex-only argument and a bex-only
		// tool.
		{"forwarded enum", "create_web_service", map[string]any{"name": "w", "runtime": "cobol"}, `validating "arguments": validating root: validating /properties/runtime: enum: the value is not allowed`},
		{"custom plan", "create_postgres", map[string]any{"name": "pg", "plan": "custom"}, `validating "arguments": validating root: validating /properties/plan: enum: the value is not allowed`},
		{"bex narrower", "list_deploys", map[string]any{"serviceId": "web", "limit": 1.5}, `validating "arguments": validating root: validating /properties/limit: type: the value has type "number", want "integer"`},
		{"bex argument", "create_web_service", map[string]any{"name": "w", "runtime": "image", "image": "nginx", "dryRun": "yes"}, `validating "arguments": validating root: validating /properties/dryRun: type: the value has type "string", want "boolean"`},
		{"bex tool missing", "get_agent_session", map[string]any{}, `validating "arguments": validating root: required: missing properties: ["id"]`},
		{"bex tool mistyped", "update_agent_environment", map[string]any{"agentModelMonthlySpendCapUsd": "x"}, `validating "arguments": validating root: validating /properties/agentModelMonthlySpendCapUsd: type: the value has type "string", want one of "null, number"`},
	} {
		t.Run(tc.name+" "+tc.tool, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatalf("protocol error: %v", err)
			}
			if !res.IsError || len(res.Content) != 1 {
				t.Fatalf("isError=%v content=%d, want one refusal", res.IsError, len(res.Content))
			}
			text, _ := res.Content[0].(*mcp.TextContent)
			if text == nil || text.Text != tc.want {
				t.Errorf("refusal = %+v\nwant      %q", res.Content[0], tc.want)
			}
		})
	}
}

// TestRenderEnumRefusalsNameAPinnedEnum keeps renderEnumRefusals on the pin: a
// key whose tool or argument upstream renamed, or whose argument lost its
// enum, would never fire again and is stale.
func TestRenderEnumRefusalsNameAPinnedEnum(t *testing.T) {
	pin, err := renderMCPPin()
	if err != nil {
		t.Fatal(err)
	}
	for key := range renderEnumRefusals {
		tool, arg, _ := strings.Cut(key, ".")
		up, ok := pin.Tool(tool)
		if !ok || len(up.ArgTypes[arg].Enum) == 0 {
			t.Errorf("%s: the pin has no enum for it", key)
		}
	}
	// list_services' sentence lists upstream's service types.
	up, _ := pin.Tool("list_services")
	got, _ := renderEnumRefusals["list_services.type"]("x")
	for _, v := range up.ArgTypes["type"].Enum {
		if !strings.Contains(got, v) {
			t.Errorf("list_services.type sentence %q omits the pinned %q", got, v)
		}
	}
}

// TestRenderArgumentRefusalLeavesOtherTextAlone: a handler's own refusal, a
// refusal outside the SDK's root shape and an unknown tool keep their text.
func TestRenderArgumentRefusalLeavesOtherTextAlone(t *testing.T) {
	args := json.RawMessage(`{"existingResources":"keep"}`)
	for _, tc := range []struct{ tool, text string }{
		{"create_blueprint", "existingResources must be adopt or create_new"},
		{"create_blueprint", `validating "arguments": unmarshaling arguments: unexpected end of JSON input`},
		{"create_blueprint", `validating "arguments": validating root: validating /properties/existingResources: unexpected additional properties ["x"]`},
		{"no_such_tool", `validating "arguments": validating root: required: missing properties: ["repoUrl"]`},
		{"create_blueprint", `validating "arguments": validating root: required: missing properties: ["notUpstream"]`},
	} {
		if got, ok := renderArgumentRefusal(tc.tool, args, tc.text); ok {
			t.Errorf("%s %q => %q, want it left alone", tc.tool, tc.text, got)
		}
	}
}
