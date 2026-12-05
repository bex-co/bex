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

	t.Run("a bex-only tool still refuses an undeclared argument", func(t *testing.T) {
		res, text := call(t, "scale_service", map[string]any{"serviceId": "web", "numInstances": 2, "bogus": 1})
		if want := `validating "arguments": validating root: unexpected additional properties ["bogus"]`; !res.IsError || text != want {
			t.Fatalf("scale_service with bogus => isError=%v %q, want %q", res.IsError, text, want)
		}
	})
}

// TestMCPRenderToolsAdvertiseUpstreamsTopLevel: a tool sharing Render's name
// closes its top level only where upstream's tools/list does, which the pin
// records (none does at b9c331b), while a nested object stays closed, as
// upstream advertises create_web_service's envVars items (pkg/service/tools.go),
// and every bex-only tool keeps additionalProperties: false, refusing an
// argument it does not declare (w5/211).
func TestMCPRenderToolsAdvertiseUpstreamsTopLevel(t *testing.T) {
	pin, err := loadRenderMCPContract()
	if err != nil {
		t.Fatal(err)
	}
	shared := 0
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
			} `json:"properties"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatalf("%s: %v", tool.Name, err)
		}
		if tool.Name == "create_web_service" {
			if got := string(schema.Properties.EnvVars.Items.AdditionalProperties); got != "false" {
				t.Errorf("create_web_service envVars items: additionalProperties = %q, want false, as upstream advertises", got)
			}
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
		if want := string(bytes.TrimSpace(up.AdditionalProperties)); got != want {
			t.Errorf("%s: top-level additionalProperties = %q, want upstream's %q", tool.Name, got, want)
		}
	}
	if shared != 33 {
		t.Errorf("checked %d tools sharing Render's name, want 33 (check the upstream pin)", shared)
	}
}
