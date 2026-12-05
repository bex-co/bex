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
	"maps"
	"net/http"
	"slices"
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
	srv.DashboardURL = testDashboardURL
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
		// A datastore's custom plan names the dashboard page, bex's own
		// (w5/209).
		{"custom postgres plan", "create_postgres", map[string]any{"name": "pg", "plan": "custom"}, "MCP server doesn't support custom Postgres plans. If you're looking to create a Postgres instance with a custom plan, use the dashboard at: " + testDashboardURL + "/new/database"},
		{"custom key value plan", "create_key_value", map[string]any{"name": "kv", "plan": "custom"}, "MCP server doesn't support custom Key Value plans. If you're looking to create a Key Value instance with a custom plan, use the dashboard at: " + testDashboardURL + "/new/redis"},
		// Render's handlers read get_metrics' resourceId and the logs tools'
		// resource before anything else, where bex's schema leaves them
		// optional for its stand-ins (w5/209): the handler's refusal, and
		// the schema's when it refused something else, are Render's.
		{"metrics no resource", "get_metrics", map[string]any{"metricTypes": []string{"cpu_usage"}}, "resourceId parameter error: required parameter not present: resourceId"},
		{"metrics no resource, no types", "get_metrics", map[string]any{"metricTypes": []string{}}, "resourceId parameter error: required parameter not present: resourceId"},
		{"metrics nothing", "get_metrics", map[string]any{}, "resourceId parameter error: required parameter not present: resourceId"},
		{"metrics legacy resource", "get_metrics", map[string]any{"resource": []string{"web"}}, "metricTypes parameter error: required parameter not present: metricTypes"},
		{"logs no resource", "list_logs", map[string]any{"startTime": "yesterday"}, "required parameter not present: resource"},
		{"logs no resource, bad direction", "list_logs", map[string]any{"direction": "sideways"}, "required parameter not present: resource"},
		{"label values no resource", "list_log_label_values", map[string]any{"label": "level"}, "required parameter not present: resource"},
		{"label values forwarded label", "list_log_label_values", map[string]any{"label": "region"}, "required parameter not present: resource"},
		{"label values nothing", "list_log_label_values", map[string]any{}, "required parameter not present: label"},
		{"label values mistyped label", "list_log_label_values", map[string]any{"label": 1}, "parameter label is not of expected type: string"},
		// Render resolves workspaceId through pkg/validate before the tool
		// runs.
		{"workspaceId number", "list_services", map[string]any{"workspaceId": 1}, "parameter workspaceId is not of expected type: string"},
		{"workspaceId null", "get_service", map[string]any{"serviceId": "web", "workspaceId": nil}, "parameter workspaceId is not of expected type: string"},
		{"workspaceId blank", "list_services", map[string]any{"workspaceId": ""}, "workspaceId cannot be empty"},
		// Render has no sentence for these, so the SDK's text stays, with
		// the value redacted: a runtime Render forwards to its REST API
		// (w5/210), a limit only bex's integer schema refuses, a bex-only
		// argument and a bex-only tool.
		{"forwarded enum", "create_web_service", map[string]any{"name": "w", "runtime": "cobol"}, `validating "arguments": validating root: validating /properties/runtime: enum: the value is not allowed`},
		{"forwarded label", "list_log_label_values", map[string]any{"label": "region", "resource": []string{"web"}}, `validating "arguments": validating root: validating /properties/label: enum: the value is not allowed`},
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

const testDashboardURL = "https://dashboard.bex.example"

// TestRenderEnumRefusalsNameAPinnedEnum keeps renderEnumRefusals,
// renderCustomPlans and renderReadsFirst on the pin: a key whose tool or
// argument upstream renamed, or whose argument lost its enum or its
// requirement, would never fire again and is stale.
func TestRenderEnumRefusalsNameAPinnedEnum(t *testing.T) {
	pin, err := renderMCPPin()
	if err != nil {
		t.Fatal(err)
	}
	keys := slices.Collect(maps.Keys(renderEnumRefusals))
	for key := range renderCustomPlans {
		keys = append(keys, key)
	}
	for _, key := range keys {
		tool, arg, _ := strings.Cut(key, ".")
		up, ok := pin.Tool(tool)
		if !ok || len(up.ArgTypes[arg].Enum) == 0 {
			t.Errorf("%s: the pin has no enum for it", key)
		}
	}
	for tool, names := range renderReadsFirst {
		up, ok := pin.Tool(tool)
		if !ok || !slices.Contains(up.Required, names[0]) {
			t.Errorf("renderReadsFirst[%s]: the pin does not require %s", tool, names[0])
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
		if got, ok := renderArgumentRefusal(tc.tool, args, tc.text, testDashboardURL); ok {
			t.Errorf("%s %q => %q, want it left alone", tc.tool, tc.text, got)
		}
	}
	// With no dashboard to name, a custom plan keeps the SDK's text.
	custom := `validating "arguments": validating root: validating /properties/plan: enum: the value is not allowed`
	if got, ok := renderArgumentRefusal("create_postgres", json.RawMessage(`{"name":"pg","plan":"custom"}`), custom, ""); ok {
		t.Errorf("custom plan with no dashboard => %q, want it left alone", got)
	}
}

// TestMCPResourceRefusalsLeaveRESTAlone: Render's MCP sentence for a call
// naming no resource is MCP's only; REST keeps naming the project scope bex
// reads in its place (w5/209).
func TestMCPResourceRefusalsLeaveRESTAlone(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	id := core.Identity{Subject: "user-1", Method: "session"}
	for _, tc := range []struct{ path, want string }{
		{"/v1/logs", "bad request: resource is required unless project is provided"},
		{"/v1/metrics/cpu", "bad request: resource is required unless project or environment is provided"},
	} {
		status, body := restAs(t, srv, id, http.MethodGet, tc.path, "")
		if status != http.StatusBadRequest || body["message"] != tc.want {
			t.Errorf("GET %s = %d %v, want 400 %q", tc.path, status, body, tc.want)
		}
	}
}
