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
	"regexp"
	"strings"
	"testing"
)

// TestMCPToolsNeverCallBexRender is w4/113. The consumer of an MCP tool schema
// is an agent deciding what product it is driving, and one unannotated constant
// told 180 of 188 tools that the caller's workspace was a "Render workspace".
//
// The line this pins: bex may REFER to Render when explaining compatibility —
// "Tracks Render's MCP tool" tells an agent something true and useful —
// and must never CALL ITSELF Render. A possessive ("Render's MCP", "Render's
// schema") is a reference; a bare noun phrase naming the caller's own resource
// is a mislabel.
// Each phrase names something belonging to the CALLER. None of them can be
// read as bex describing Render's product.
var mcpRenderMislabels = []string{
	"render workspace",
	"render account",
	"your render",
	"the render service",
	"render resource",
}

func TestMCPToolsNeverCallBexRender(t *testing.T) {
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		text := tool.Description
		if tool.InputSchema != nil {
			raw, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatalf("marshal input schema for %s: %v", tool.Name, err)
			}
			text += " " + string(raw)
		}
		lower := strings.ToLower(text)
		for _, phrase := range mcpRenderMislabels {
			if strings.Contains(lower, phrase) {
				t.Errorf("tool %s names the caller's own resource as Render (%q) — bex may refer to Render, never call itself Render", tool.Name, phrase)
			}
		}
	}
}

// TestMCPMayStillReferToRender keeps the guard above from being read as "purge
// the word Render". The compatibility descriptions are deliberate and stay.
func TestMCPMayStillReferToRender(t *testing.T) {
	var referring int
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		if strings.Contains(tool.Description, "Render's") {
			referring++
		}
	}
	if referring == 0 {
		t.Fatal("no tool explains its relationship to Render any more — the compatibility context is deliberate (w4/113)")
	}
}

// TestMCPOwnToolsSayWhatTheyDo is w36/042: "bex extension over Render's MCP"
// told the calling agent nothing it could act on, and took the place of what a
// tool returns. Which tools only bex has is mcp_parity_ledger_test.go's to
// record. The tools Render also has are left out: some of bex's optional
// arguments on them carry the phrase, and rewording one is a divergence.
func TestMCPOwnToolsSayWhatTheyDo(t *testing.T) {
	contract, err := loadRenderMCPContract()
	if err != nil {
		t.Fatal(err)
	}
	check := func(tool, where, text string) {
		if _, shared := contract.Tool(tool); !shared && strings.Contains(strings.ToLower(text), "bex extension") {
			t.Errorf("%s: %s says %q: say what the tool does or returns instead", tool, where, "bex extension")
		}
	}
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		check(tool.Name, "description", tool.Description)
	}
	walkBexToolSchemas(t, func(tool, side string, tree any) {
		walkDescriptions(tree, side, func(path, desc string) { check(tool, path, desc) })
	})
}

// TestMCPImageCreateIsReachable is w4/114: create_web_service and
// create_cron_job required buildCommand and startCommand — inherited verbatim
// from Render's tool, which is coherent there because Render's tool is git-only
// — while bex's handler refuses both for a prebuilt image. No value satisfied
// both, so every image-backed service type (web, private, worker, cron) was
// unreachable over MCP while REST and GraphQL created them happily.
//
// The requirement was never the schema's to enforce: resolveBuildStrategy
// refuses a native runtime without both commands on every surface, which is
// what the apps-package half of this pins.
func TestMCPImageCreateIsReachable(t *testing.T) {
	required := map[string]map[string]bool{}
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		if tool.InputSchema == nil {
			continue
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatalf("marshal input schema for %s: %v", tool.Name, err)
		}
		var sch struct {
			Required []string `json:"required"`
		}
		if err := json.Unmarshal(raw, &sch); err != nil {
			t.Fatalf("parse input schema for %s: %v", tool.Name, err)
		}
		set := map[string]bool{}
		for _, r := range sch.Required {
			set[r] = true
		}
		required[tool.Name] = set
	}

	for tool, stillRequired := range map[string][]string{
		"create_web_service": {"name"},
		"create_cron_job":    {"name", "schedule"},
	} {
		set, ok := required[tool]
		if !ok {
			t.Errorf("%s is not registered", tool)
			continue
		}
		for _, field := range []string{"buildCommand", "startCommand"} {
			if set[field] {
				t.Errorf("%s still requires %s, so a prebuilt image cannot be created: the schema refuses its absence and the handler refuses its presence", tool, field)
			}
		}
		// The relaxation is exactly two fields wide.
		for _, field := range stillRequired {
			if !set[field] {
				t.Errorf("%s no longer requires %s — the fix was meant to be two fields wide", tool, field)
			}
		}
	}
}

// renderBaseServerInstructions is render-oss/render-mcp-server@5a70a99
// cmd/server.go baseServerInstructions (#316), which every initialize answers.
const renderBaseServerInstructions = "Choosing a Render resource: use Render Workflows (`create_workflow`) for durable execution, " +
	"multi-step pipelines, AI agent orchestration, fan-out, automatic retries, or long-running/on-demand background jobs " +
	"written in TypeScript (`@renderinc/sdk/workflows`) or Python (`render`). Use `create_web_service` for HTTP/public web apps, " +
	"`create_static_site` for static sites, and `create_cron_job` for simple recurring schedules. For untouched third-party " +
	"queue workers (such as Celery or BullMQ) or multi-service stacks, use a Blueprint (`create_blueprint`)."

// TestMCPInitializeAnswersRendersInstructions is w22/088: /mcp's initialize
// answers Render's instructions after the Workflows sentence, so every tool
// they name is one /mcp serves, and a narrow toolset mount, which serves tools
// they do not name, answers none.
func TestMCPInitializeAnswersRendersInstructions(t *testing.T) {
	srv := fullyWiredServer()
	served := map[string]bool{}
	for _, tool := range listBexTools(t, srv).Tools {
		served[tool.Name] = true
	}

	got := initializeMCP(t, srv.mcpHTTPHandler()).Instructions
	if want := renderBaseServerInstructions[strings.Index(renderBaseServerInstructions, "Use `create_web_service`"):]; got != want {
		t.Errorf("/mcp instructions = %q, want Render's after its Workflows sentence: %q", got, want)
	}
	for _, name := range []string{"create_web_service", "create_static_site", "create_cron_job", "create_blueprint"} {
		if !strings.Contains(got, "`"+name+"`") {
			t.Errorf("/mcp instructions do not name %s", name)
		}
	}
	for _, m := range regexp.MustCompile("`([a-z]+(?:_[a-z]+)+)`").FindAllStringSubmatch(got, -1) {
		if !served[m[1]] {
			t.Errorf("/mcp instructions name %s, a tool /mcp does not serve", m[1])
		}
	}
	for name := range mcpKnownUpstreamOnly {
		if strings.Contains(got, name) {
			t.Errorf("/mcp instructions name %s, a tool bex declines", name)
		}
	}
	lower := strings.ToLower(got)
	for _, phrase := range mcpRenderMislabels {
		if strings.Contains(lower, phrase) {
			t.Errorf("/mcp instructions call bex Render (%q)", phrase)
		}
	}

	if got := initializeMCP(t, srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)).Instructions; got != "" {
		t.Errorf("/mcp/%s instructions = %q, want none", ToolsetCloudAgents, got)
	}
}

// Both endpoints declare tools and nothing else, as mcp-go declares for
// Render's server (w34-routine/560). The go-sdk adds logging by default, and
// prompts or resources as soon as one is registered: bex answers those methods
// "not supported" (mcpRefusedMethods), so a feature that registers one fails
// here until its methods are served.
func TestMCPInitializeDeclaresOnlyTools(t *testing.T) {
	srv := fullyWiredServer()
	for path, h := range map[string]http.Handler{
		"/mcp":               srv.mcpHTTPHandler(),
		cloudAgentsMountPath: srv.mcpToolsetHTTPHandler(ToolsetCloudAgents),
	} {
		if got := string(initializeMCP(t, h).Capabilities); got != `{"tools":{"listChanged":true}}` {
			t.Errorf("%s initialize declares %s, want only tools", path, got)
		}
	}
}

// mcpInitialized is what the tests read of an initialize result; Capabilities
// is raw so that one the go-sdk's type does not name still shows.
type mcpInitialized struct {
	Capabilities json.RawMessage `json:"capabilities"`
	Instructions string          `json:"instructions"`
}

func initializeMCP(t *testing.T, h http.Handler) mcpInitialized {
	t.Helper()
	rec := postMCP(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("initialize => %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Result *mcpInitialized `json:"result"`
	}
	answer := rec.Body.String()
	if message, ok := devinStreamMessage(rec); ok {
		answer = message // /mcp/cloud-agents' answer is an event of Devin's stream
	}
	if err := json.Unmarshal([]byte(answer), &env); err != nil || env.Result == nil {
		t.Fatalf("decode initialize %q: %v", rec.Body.String(), err)
	}
	return *env.Result
}
