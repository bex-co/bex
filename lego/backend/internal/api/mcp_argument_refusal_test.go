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
		{"envVars null", "update_environment_variables", map[string]any{"serviceId": "web", "envVars": nil}, "parameter envVars is not of expected type"},
		{"envVars missing", "update_environment_variables", map[string]any{"serviceId": "web"}, "Environment variables are required"},
		{"deploy null", "update_environment_variables", map[string]any{"serviceId": "web", "envVars": []any{map[string]any{"key": "A", "value": "1"}}, "deploy": nil}, "parameter deploy is not of expected type: bool"},
		// Non-nullable upstream pointer/slice arguments reject explicit null in
		// Render's exact words across all 10 shared Render tools (w9/m797 / w31/504).
		{"list_blueprints limit null", "list_blueprints", map[string]any{"limit": nil}, "parameter limit is not of expected type: float64"},
		{"create_blueprint branch null", "create_blueprint", map[string]any{"repoUrl": repo, "branch": nil}, "parameter branch is not of expected type: string"},
		{"create_blueprint autoSync null", "create_blueprint", map[string]any{"repoUrl": repo, "autoSync": nil}, "parameter autoSync is not of expected type: bool"},
		{"update_blueprint autoSync null", "update_blueprint", map[string]any{"blueprintId": "exs-1", "autoSync": nil}, "parameter autoSync is not of expected type: bool"},
		{"approve_blueprint manualEnvVars null", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": nil}, "parameter manualEnvVars is not a valid array"},
		{"create_postgres diskSizeGb null", "create_postgres", map[string]any{"name": "pg", "plan": "free", "diskSizeGb": nil}, "parameter diskSizeGb is not of expected type: float64"},
		{"get_metrics metricTypes null", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": nil}, "metricTypes parameter error: parameter metricTypes is not a valid array"},
		{"get_metrics resolution null", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "resolution": nil}, "resolution parameter error: parameter resolution is not of expected type: float64"},
		{"get_metrics quantile null", "get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"http_latency"}, "httpLatencyQuantile": nil}, "httpLatencyQuantile parameter error: parameter httpLatencyQuantile is not of expected type: float64"},
		{"list_events startTime null", "list_events", map[string]any{"serviceId": "web", "startTime": nil}, "parameter startTime is not of expected type: string"},
		{"list_events eventTypes null", "list_events", map[string]any{"serviceId": "web", "eventTypes": nil}, "parameter eventTypes is not a valid array"},
		{"list_logs resource null", "list_logs", map[string]any{"resource": nil}, "parameter resource is not a valid array"},
		{"list_logs level null", "list_logs", map[string]any{"resource": []string{"web"}, "level": nil}, "parameter level is not a valid array"},
		{"list_log_label_values resource null", "list_log_label_values", map[string]any{"label": "level", "resource": nil}, "parameter resource is not a valid array"},
		// approve_blueprint manualEnvVars item refusals (w9/m797 / w31/505, w31/515):
		// value-free and field-name-free sentences matching pkg/blueprint/approve.go.
		{"manualEnvVars empty obj", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{}}}, "manualEnvVars[0].serviceType is required and must be a string"},
		{"manualEnvVars missing value", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "a", "key": "K"}}}, "manualEnvVars[0].value is required and must be a string"},
		{"manualEnvVars null value", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": nil}}}, "manualEnvVars[0].value is required and must be a string"},
		{"manualEnvVars int value", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": 123}}}, "manualEnvVars[0].value is required and must be a string"},
		{"manualEnvVars extra field", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": "V", "extraSecretField": "x"}}}, "manualEnvVars[0] contains an unsupported field; use serviceType, serviceName, key, value"},
		{"manualEnvVars second item extra field", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{
			map[string]any{"serviceType": "web", "serviceName": "a", "key": "K", "value": "V"},
			map[string]any{"serviceType": "web", "serviceName": "a", "key": "K2", "value": "V2", "sync": false},
		}}, "manualEnvVars[1] contains an unsupported field; use serviceType, serviceName, key, value"},
		{"manualEnvVars empty serviceType", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "", "serviceName": "a", "key": "K", "value": "V"}}}, "manualEnvVars[0].serviceType cannot be empty"},
		{"manualEnvVars invalid serviceType", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{map[string]any{"serviceType": "workflow", "serviceName": "a", "key": "K", "value": "V"}}}, "manualEnvVars[0].serviceType must be one of: web, pserv, worker, cron, buildSource"},
		{"manualEnvVars non-object item", "approve_blueprint", map[string]any{"blueprintId": "exs-1", "manualEnvVars": []any{"bad"}}, "parameter manualEnvVars is not of expected type"},
		// Fractional limit refusals on list_blueprints and list_logs (w9/m797 / w31/511).
		{"list_blueprints fractional limit", "list_blueprints", map[string]any{"limit": 1.5}, "limit must be an integer from 1 to 100"},
		{"list_logs fractional limit", "list_logs", map[string]any{"resource": []string{"web"}, "limit": 1.5}, "invalid limit 1.5: must be a whole number between 1 and 100"},
		{"list_logs fractional limit no resource", "list_logs", map[string]any{"limit": 1.5}, "required parameter not present: resource"},
		// list_services mode type/enum edge cases (mode: "" succeeds, tested below).
		{"list mode null", "list_services", map[string]any{"mode": nil}, "parameter mode is not of expected type: string"},
		{"list mode int", "list_services", map[string]any{"mode": 123}, "parameter mode is not of expected type: string"},
		{"list type empty", "list_services", map[string]any{"type": ""}, `invalid type "": must be one of web_service, static_site, private_service, background_worker, cron_job`},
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
	for key := range renderNonIntegerRefusals {
		tool, arg, _ := strings.Cut(key, ".")
		up, ok := pin.Tool(tool)
		if !ok || (up.ArgTypes[arg].Type != "integer" && up.ArgTypes[arg].Type != "number") {
			t.Errorf("renderNonIntegerRefusals[%s]: pin type = %q, want integer or number", key, up.ArgTypes[arg].Type)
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

// TestMCPListServicesEmptyModeDefaultsToFull verifies w9/m797 (w31/505 pt. 2):
// list_services(mode: "") returns the full service list with isError: false,
// matching render-mcp-server pkg/service/tools.go:96-102, while tools/list
// still advertises enum ["full", "compact"].
func TestMCPListServicesEmptyModeDefaultsToFull(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")

	callText := func(args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_services", Arguments: args})
		if err != nil {
			t.Fatalf("list_services %v: protocol error: %v", args, err)
		}
		if res.IsError || len(res.Content) != 1 {
			t.Fatalf("list_services %v => isError=%v content=%+v, want full service list", args, res.IsError, res.Content)
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	wantFull := callText(map[string]any{})
	if got := callText(map[string]any{"mode": ""}); got != wantFull {
		t.Errorf("list_services(mode: \"\") = %s, want full list %s", got, wantFull)
	}
	if got := callText(map[string]any{"mode": "full"}); got != wantFull {
		t.Errorf("list_services(mode: \"full\") = %s, want full list %s", got, wantFull)
	}

	listed, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var found bool
	for _, tool := range listed.Tools {
		if tool.Name != "list_services" {
			continue
		}
		found = true
		raw, _ := json.Marshal(tool.InputSchema)
		var sch struct {
			Properties struct {
				Mode struct {
					Enum []string `json:"enum"`
				} `json:"mode"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(raw, &sch); err != nil {
			t.Fatalf("decode list_services schema: %v", err)
		}
		if !slices.Equal(sch.Properties.Mode.Enum, []string{"full", "compact"}) {
			t.Errorf("list_services.mode.enum = %v, want [full compact]", sch.Properties.Mode.Enum)
		}
	}
	if !found {
		t.Fatal("list_services missing from tools/list")
	}
}
