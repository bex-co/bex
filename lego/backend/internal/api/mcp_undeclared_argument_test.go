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
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestMCPRenderToolsIgnoreAnUndeclaredArgument is w5/211 through the composed
// Server.MCPServer(): Render's MCP server checks no input schema, so a tool
// sharing its name answers a call that carries an argument it does not
// declare, as Render's handler does, while every bex-only tool keeps refusing
// one.
func TestMCPRenderToolsIgnoreAnUndeclaredArgument(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")
	call := func(t *testing.T, tool string, args map[string]any) (*mcp.CallToolResult, string) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: protocol error: %v", tool, err)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res, sb.String()
	}

	t.Run("list_services with limit lists the services", func(t *testing.T) {
		res, text := call(t, "list_services", map[string]any{"limit": 5})
		if res.IsError {
			t.Fatalf("list_services {limit: 5} => isError: %s", text)
		}
		var services []struct{ ID, Name string }
		if err := json.Unmarshal([]byte(text), &services); err != nil || len(services) != 1 || services[0].Name != "web" {
			t.Fatalf("list_services {limit: 5} = %s (%v), want the one service web", text, err)
		}
	})

	// get_service's schema is inferred from its argument struct, where
	// list_services' is built with mcputil.InputSchema.
	t.Run("get_service with an extra argument answers the service", func(t *testing.T) {
		res, text := call(t, "get_service", map[string]any{"serviceId": "web", "includeEnv": true})
		if res.IsError || !strings.Contains(text, `"name":"web"`) {
			t.Fatalf("get_service {serviceId, includeEnv} => isError=%v %s, want the service", res.IsError, text)
		}
	})

	t.Run("the arguments the tool declares still apply", func(t *testing.T) {
		res, text := call(t, "list_services", map[string]any{"mode": "compact", "limit": 5, "cursor": "x"})
		if res.IsError || text != `[{"id":"web","name":"web","type":"web_service"}]` {
			t.Fatalf("list_services {mode: compact, limit, cursor} => isError=%v %s, want the compact list", res.IsError, text)
		}
		res, text = call(t, "list_services", map[string]any{"type": "worker", "limit": 5})
		if want := `invalid type "worker": must be one of web_service, static_site, private_service, background_worker, cron_job`; !res.IsError || text != want {
			t.Fatalf("list_services {type: worker, limit} => isError=%v %q, want %q", res.IsError, text, want)
		}
	})

	t.Run("a bex-only tool still refuses an undeclared argument without echoing its name", func(t *testing.T) {
		res, text := call(t, "scale_service", map[string]any{"serviceId": "web", "numInstances": 2, "bogus": 1})
		if want := `validating "arguments": validating root: unexpected additional properties`; !res.IsError || text != want || strings.Contains(text, "bogus") {
			t.Fatalf("scale_service with bogus => isError=%v %q, want %q", res.IsError, text, want)
		}
	})
}

// TestMCPRenderToolsAdvertiseUpstreamsTopLevel: a tool sharing Render's name
// closes its top level only where upstream's tools/list does, which the pin
// records (none does at b9c331b), while a nested object stays closed, as
// upstream advertises its envVars items (pkg/service/tools.go),
// and every bex-only tool keeps additionalProperties: false, refusing an
// argument it does not declare (w5/211).
func TestMCPRenderToolsAdvertiseUpstreamsTopLevel(t *testing.T) {
	pin, err := loadRenderMCPContract()
	if err != nil {
		t.Fatal(err)
	}
	shared, envVarTools, manualEnvVarTools := 0, 0, 0
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatalf("%s: %v", tool.Name, err)
		}
		var schema struct {
			AdditionalProperties json.RawMessage `json:"additionalProperties"`
			Properties           struct {
				EnvVars struct {
					Items struct {
						AdditionalProperties json.RawMessage `json:"additionalProperties"`
					} `json:"items"`
				} `json:"envVars"`
				ManualEnvVars struct {
					Items struct {
						AdditionalProperties json.RawMessage `json:"additionalProperties"`
					} `json:"items"`
				} `json:"manualEnvVars"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatalf("%s: %v", tool.Name, err)
		}
		got := string(bytes.TrimSpace(schema.AdditionalProperties))
		up, ok := pin.Tool(tool.Name)
		if !ok {
			if got != "false" {
				t.Errorf("bex-only %s: top-level additionalProperties = %q, want false", tool.Name, got)
			}
			continue
		}
		shared++
		// The entry stays advertised closed while the call drops an
		// undeclared key, as Render's reader ignores it (w5/212).
		if _, ok := up.ArgTypes["envVars"]; ok {
			envVarTools++
			if got := string(schema.Properties.EnvVars.Items.AdditionalProperties); got != "false" {
				t.Errorf("%s envVars items: additionalProperties = %q, want false, as upstream advertises", tool.Name, got)
			}
		}
		// approve_blueprint's manualEnvVars items stay closed and reject any
		// unsupported key with Render's field-name-free sentence (w9/m797).
		if _, ok := up.ArgTypes["manualEnvVars"]; ok {
			manualEnvVarTools++
			if got := string(schema.Properties.ManualEnvVars.Items.AdditionalProperties); got != "false" {
				t.Errorf("%s manualEnvVars items: additionalProperties = %q, want false, as upstream advertises", tool.Name, got)
			}
		}
		if want := string(bytes.TrimSpace(up.AdditionalProperties)); got != want {
			t.Errorf("%s: top-level additionalProperties = %q, want upstream's %q", tool.Name, got, want)
		}
	}
	if shared != 33 || envVarTools != 4 || manualEnvVarTools != 1 {
		t.Errorf("checked %d tools sharing Render's name, %d with envVars, %d with manualEnvVars, want 33, 4 and 1 (check the upstream pin)", shared, envVarTools, manualEnvVarTools)
	}
}

// TestMCPRenderEnvVarEntriesIgnoreAnUndeclaredKey is w5/212 through the
// composed Server.MCPServer(): Render's envVars reader (render-mcp-server
// pkg/validate/params.go EnvVars) takes an entry's key and value and ignores
// any other key, so each tool sharing its name sets A=1 from an entry that
// also carries secret, where bex's SDK refused the whole call over the
// entry's closed schema. bex's generateValue still reads on the creates, an
// entry Render cannot read is still refused in its words, and a bex-only tool
// still refuses the extra key.
func TestMCPRenderEnvVarEntriesIgnoreAnUndeclaredKey(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{Secrets: newMemSecretStore()})
	cs := mcpSessionAs(t, srv, "user-1")
	answer := func(t *testing.T, tool string, args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: protocol error: %v", tool, err)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res.IsError, sb.String()
	}
	call := func(t *testing.T, tool string, args map[string]any) {
		t.Helper()
		if isError, text := answer(t, tool, args); isError {
			t.Fatalf("%s %v => isError: %s", tool, args, text)
		}
	}
	// A service is named by its name here: the fixture resolves no minted id.
	envVar := func(t *testing.T, service, key string) string {
		t.Helper()
		isError, text := answer(t, "get_env_var", map[string]any{"serviceId": service, "key": key})
		var v struct{ Value string }
		if err := json.Unmarshal([]byte(text), &v); isError || err != nil {
			t.Fatalf("get_env_var %s %s => isError=%v %s", service, key, isError, text)
		}
		return v.Value
	}
	entries := func() []any {
		return []any{
			map[string]any{"key": "A", "value": "1", "secret": true},
			map[string]any{"key": "B", "generateValue": true, "sync": false},
		}
	}

	t.Run("create_web_service dryRun", func(t *testing.T) {
		call(t, "create_web_service", map[string]any{"name": "dry-web", "runtime": "image", "image": "nginx:alpine", "envVars": entries(), "dryRun": true})
	})
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"create_web_service", map[string]any{"name": "env-web", "runtime": "image", "image": "nginx:alpine"}},
		{"create_cron_job", map[string]any{"name": "env-cron", "runtime": "image", "image": "busybox:1.36", "schedule": "0 * * * *"}},
		{"create_static_site", map[string]any{"name": "env-static", "repo": "https://github.com/acme/site", "buildCommand": "npm run build", "publishPath": "dist"}},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			tc.args["envVars"] = entries()
			call(t, tc.tool, tc.args)
			name := tc.args["name"].(string)
			if got := envVar(t, name, "A"); got != "1" {
				t.Errorf("%s: A = %q, want 1", tc.tool, got)
			}
			if got := envVar(t, name, "B"); got == "" {
				t.Errorf("%s: generateValue B is empty, want a generated value", tc.tool)
			}
		})
	}

	t.Run("update_environment_variables", func(t *testing.T) {
		// Render's update reads no generateValue either: the literal value wins.
		call(t, "update_environment_variables", map[string]any{"serviceId": "web", "deploy": false, "envVars": []any{
			map[string]any{"key": "A", "value": "1", "secret": true},
			map[string]any{"key": "C", "value": "3", "generateValue": true},
		}})
		for key, want := range map[string]string{"A": "1", "C": "3"} {
			if got := envVar(t, "web", key); got != want {
				t.Errorf("update_environment_variables: %s = %q, want %q", key, got, want)
			}
		}
	})

	t.Run("an entry Render cannot read is refused in its words", func(t *testing.T) {
		isError, text := answer(t, "update_environment_variables", map[string]any{"serviceId": "web", "envVars": []any{
			map[string]any{"key": "A", "secret": true},
		}})
		if want := "parameter envVars is not of expected type"; !isError || text != want {
			t.Errorf("update_environment_variables {key, secret} => isError=%v %q, want %q", isError, text, want)
		}
	})

	t.Run("a bex-only tool still refuses the extra key without echoing its name", func(t *testing.T) {
		isError, text := answer(t, "update_env_vars", map[string]any{"serviceId": "web", "envVars": []any{
			map[string]any{"key": "A", "value": "1", "secret": true},
		}})
		if want := `validating "arguments": validating root: validating /properties/envVars: validating /properties/envVars/items: unexpected additional properties`; !isError || text != want || strings.Contains(text, "secret") {
			t.Errorf("update_env_vars {key, value, secret} => isError=%v %q, want %q", isError, text, want)
		}
	})
}

// TestMCPApproveBlueprintManualEnvVarsRefusesUnsupportedKey is w9/m797
// (w31/515, w31/505): unlike envVars (w5/212), Render's approve_blueprint
// (pkg/blueprint/approve.go:40-46) explicitly rejects any key outside
// {serviceType, serviceName, key, value} before calling REST, answering
// `manualEnvVars[i] contains an unsupported field; use serviceType, serviceName, key, value`
// without echoing the supplied field name or value, and without calling
// ApproveBlueprint.
func TestMCPApproveBlueprintManualEnvVarsRefusesUnsupportedKey(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")
	answer := func(t *testing.T, args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "approve_blueprint", Arguments: args})
		if err != nil {
			t.Fatalf("approve_blueprint: protocol error: %v", err)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res.IsError, sb.String()
	}
	entry := func(extra map[string]any) map[string]any {
		e := map[string]any{"serviceType": "web", "serviceName": "web", "key": "A", "value": "1"}
		maps.Copy(e, extra)
		return e
	}
	cleanErr, cleanText := answer(t, map[string]any{"blueprintId": "exs-bogus", "manualEnvVars": []any{entry(nil)}})
	if !cleanErr {
		t.Fatalf("approve_blueprint clean entry => success %q, want the verb's refusal for a bogus blueprint", cleanText)
	}
	const want = "manualEnvVars[0] contains an unsupported field; use serviceType, serviceName, key, value"
	for _, extra := range []map[string]any{
		{"sync": false},
		{"extraSecretField": "top-secret-val"},
	} {
		dirtyErr, dirtyText := answer(t, map[string]any{"blueprintId": "exs-bogus", "manualEnvVars": []any{entry(extra)}})
		if !dirtyErr || dirtyText != want {
			t.Errorf("approve_blueprint extra=%v => isError=%v %q, want %q", extra, dirtyErr, dirtyText, want)
		}
		if dirtyText == cleanText {
			t.Errorf("approve_blueprint extra=%v reached ApproveBlueprint (%q) instead of refusing at validation", extra, dirtyText)
		}
		for k := range extra {
			if strings.Contains(dirtyText, k) {
				t.Errorf("approve_blueprint extra=%v echoed caller field name %q in %q", extra, k, dirtyText)
			}
		}
	}
}
