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
	"testing"
	"unicode"
	"unicode/utf8"
)

// renderMCPToolTitles is the annotations.title render-oss/render-mcp-server
// gives each tool bex shares with it (pkg/*/tools.go at b9c331b, the tools
// pin's commit, read 2026-12-06). The pin itself leaves titles out because
// they drift editorially, so they are recorded here; a tool bex newly shares
// with Render fails TestMCPToolsCarryDirectoryAnnotations until its title is.
var renderMCPToolTitles = map[string]string{
	"approve_blueprint":            "Approve Blueprint sync",
	"cancel_cron_job_run":          "Cancel cron job run",
	"create_blueprint":             "Create Blueprint",
	"create_cron_job":              "Create cron job",
	"create_key_value":             "Create Key Value instance",
	"create_postgres":              "Create Postgres instance",
	"create_static_site":           "Create static site",
	"create_web_service":           "Create web service",
	"get_blueprint":                "Get Blueprint details",
	"get_deploy":                   "Get deploy details",
	"get_key_value":                "Get Key Value instance details",
	"get_metrics":                  "Get resource metrics",
	"get_postgres":                 "Get Postgres instance details",
	"get_selected_workspace":       "Get selected workspace",
	"get_service":                  "Get service details",
	"list_blueprints":              "List Blueprints",
	"list_deploys":                 "List deploys",
	"list_environment_variables":   "List environment variable names",
	"list_events":                  "List service events",
	"list_key_value":               "List Key Value instances",
	"list_log_label_values":        "List log label values",
	"list_logs":                    "List logs",
	"list_postgres_instances":      "List Postgres instances",
	"list_projects":                "List projects",
	"list_services":                "List services",
	"list_workspaces":              "List workspaces",
	"plan_blueprint":               "Plan Blueprint sync",
	"query_render_postgres":        "Query Postgres",
	"resume_service":               "Resume service",
	"run_cron_job":                 "Run cron job",
	"select_workspace":             "Select workspace",
	"suspend_service":              "Suspend service",
	"trigger_deploy":               "Trigger deploy",
	"update_blueprint":             "Update Blueprint",
	"update_environment_variables": "Update environment variables",
}

// TestMCPToolsCarryDirectoryAnnotations is what Anthropic's connector
// directory checks before it lists a remote MCP server (w4/796): "every tool
// includes a title and the applicable readOnlyHint or destructiveHint"
// (claude.com/docs/connectors/building/submission, read 2026-12-06), the title
// as annotations.title (anthropics/claude-plugins-official's directory
// checklist). Render's server, listed there, sends exactly that. It reads the
// tools/list an agent downloads, so a tool registered without a Title, a hint
// left to the spec's default, or a shared tool whose title is not Render's
// fails here.
func TestMCPToolsCarryDirectoryAnnotations(t *testing.T) {
	pin, err := loadRenderMCPContract()
	if err != nil {
		t.Fatalf("load pin: %v", err)
	}
	rec := postMCP(t, mcpStreamableHandler(fullyWiredServer().MCPServer(), mcpEndpoint{path: "/mcp"}), mcpToolsListBody, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("tools/list => %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Result struct {
			Tools []struct {
				Name        string                     `json:"name"`
				Title       *string                    `json:"title"`
				Annotations map[string]json.RawMessage `json:"annotations"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	if len(env.Result.Tools) == 0 {
		t.Fatal("tools/list listed no tools: the check would be vacuous")
	}
	byTitle := make(map[string]string, len(env.Result.Tools))
	shared := 0
	for _, tool := range env.Result.Tools {
		var title string
		if err := json.Unmarshal(tool.Annotations["title"], &title); err != nil || title == "" {
			t.Errorf("%s has no annotations.title: set Title beside its Name", tool.Name)
		} else {
			first, _ := utf8.DecodeRuneInString(title)
			if !unicode.IsUpper(first) {
				t.Errorf("%s: title %q is not in sentence case, as Render's titles are", tool.Name, title)
			}
			if other, dup := byTitle[title]; dup {
				t.Errorf("%s and %s share the title %q: a client shows the title in place of the name", other, tool.Name, title)
			}
			byTitle[title] = tool.Name
		}
		if tool.Title != nil {
			t.Errorf("%s also sends a top-level title %q; Render's server sends annotations.title alone", tool.Name, *tool.Title)
		}
		hints := map[string]bool{}
		for _, hint := range []string{"readOnlyHint", "destructiveHint"} {
			var v bool
			if err := json.Unmarshal(tool.Annotations[hint], &v); err != nil {
				t.Errorf("%s: annotations.%s is %s, not a boolean", tool.Name, hint, tool.Annotations[hint])
			}
			hints[hint] = v
		}
		if hints["readOnlyHint"] && hints["destructiveHint"] {
			t.Errorf("%s is both read-only and destructive", tool.Name)
		}
		if _, ok := pin.Tool(tool.Name); !ok {
			continue
		}
		shared++
		want, ok := renderMCPToolTitles[tool.Name]
		if !ok {
			t.Errorf("%s is shared with Render: record Render's title in renderMCPToolTitles", tool.Name)
		} else if title != want {
			t.Errorf("%s: title %q, Render's is %q", tool.Name, title, want)
		}
	}
	if shared != len(renderMCPToolTitles) {
		t.Errorf("bex shares %d tools with Render but renderMCPToolTitles records %d: remove a title bex no longer serves", shared, len(renderMCPToolTitles))
	}
}
