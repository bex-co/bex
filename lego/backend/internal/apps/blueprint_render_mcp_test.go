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

package apps

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m283: Render's Blueprint MCP tools (render-mcp-server 16fe2e9) on bex —
// create_blueprint plans and applies nothing, approve_blueprint applies,
// get/plan/update take Render's blueprintId.
func TestRenderBlueprintMCPTools(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	sink := &captureAuditSink{}
	svc.Audit = sink
	server := mcp.NewServer(&mcp.Implementation{Name: "m283", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "m283", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	call := func(tool string, args map[string]any) (map[string]any, bool) {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			rendertest.AssertRenderMCPResult(t, tool, res)
		}
		var out map[string]any
		raw, _ := json.Marshal(res.StructuredContent)
		_ = json.Unmarshal(raw, &out)
		if res.IsError && len(res.Content) > 0 {
			if text, ok := res.Content[0].(*mcp.TextContent); ok {
				out = map[string]any{"error": text.Text}
			}
		}
		return out, res.IsError
	}
	apps := func() int {
		t.Helper()
		var list appv1alpha1.AppList
		if err := svc.Client.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		return len(list.Items)
	}

	// Each refusal is upstream's sentence alone, with no "bad request: "
	// (render-mcp-server pkg/blueprint/repourl.go and tools.go, w5/207).
	const (
		notHTTPSOrSSH = "repoUrl must be an HTTPS or SSH repository URL starting with https:// or ssh://"
		queryOrFrag   = "repoUrl must be a repository URL without a query or fragment; specify the branch with branch"
		noRepoName    = "repoUrl must include a repository name"
	)
	const repo = "https://github.com/a/app"
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"repoUrl": "git@github.com:a/app.git"}, notHTTPSOrSSH},
		{map[string]any{"repoUrl": "http://github.com/a/app"}, notHTTPSOrSSH},
		{map[string]any{"repoUrl": "https://github.com/a/app?ref=dev"}, queryOrFrag},
		{map[string]any{"repoUrl": "https://github.com/a/app#dev"}, queryOrFrag},
		{map[string]any{"repoUrl": "https://github.com/"}, noRepoName},
		{map[string]any{"repoUrl": repo, "name": "  "}, "name cannot be empty; omit it to use the repository name"},
		{map[string]any{"repoUrl": repo, "branch": ""}, "branch cannot be empty; omit it to use the repository's default branch"},
		{map[string]any{"repoUrl": repo, "path": " "}, "path cannot be empty; omit it to use render.yaml"},
	} {
		if got, refused := call("create_blueprint", tc.args); !refused || got["error"] != tc.want {
			t.Errorf("create_blueprint %v = %v (refused %v), want %q", tc.args, got, refused, tc.want)
		}
	}

	created, refused := call("create_blueprint", map[string]any{"repoUrl": "ssh://git@github.com/a/app.git"})
	if refused || created["planningOutcome"] != PlanningPlanned {
		t.Fatalf("create_blueprint = %v (refused %v), want a planned first sync", created, refused)
	}
	bp := created["blueprint"].(map[string]any)
	id := bp["id"].(string)
	if bp["name"] != "app" || bp["repo"] != "https://github.com/a/app.git" || bp["status"] != store.BlueprintStatusCreated {
		t.Fatalf("blueprint = %v, want name app from the repo, the https form of the ssh URL, status created", bp)
	}
	if n := apps(); n != 0 {
		t.Fatalf("create_blueprint applied %d resources, want none before approval", n)
	}
	if mode := st.blueprints[ids.BlueprintStorageID(id)].ExistingResources; mode != store.BlueprintExistingCreateNew {
		t.Errorf("existingResources = %q, want Render MCP's create_new default", mode)
	}

	// Pausing auto-sync before the first approval leaves it created, as on
	// Render.
	if paused, refused := call("update_blueprint", map[string]any{"blueprintId": id, "autoSync": false}); refused ||
		paused["blueprint"].(map[string]any)["status"] != store.BlueprintStatusCreated {
		t.Fatalf("unapproved Blueprint with autoSync off = %v, want status created", paused)
	}
	if _, refused := call("update_blueprint", map[string]any{"blueprintId": id, "autoSync": true}); refused {
		t.Fatal("re-enabling autoSync was refused")
	}
	// The tool authorizes from its closure; a derived verb recorded
	// "apps.registerOnboardingMCP.func5" (w21/087).
	for _, ev := range sink.events {
		if strings.Contains(ev.Verb, "func") {
			t.Errorf("an MCP Blueprint call recorded the closure verb %q", ev.Verb)
		}
	}
	if n := sink.countVerb(AuditVerbUpdateBlueprint); n < 2 {
		t.Errorf("two update_blueprint calls recorded %d %s rows, want at least 2", n, AuditVerbUpdateBlueprint)
	}
	got, refused := call("get_blueprint", map[string]any{"blueprintId": id})
	if refused || got["id"] != id || got["status"] != store.BlueprintStatusCreated {
		t.Fatalf("get_blueprint = %v (refused %v)", got, refused)
	}
	if _, ok := got["resources"].([]any); !ok {
		t.Errorf("get_blueprint resources = %v, want the REST detail's array", got["resources"])
	}

	if _, refused := call("approve_blueprint", map[string]any{"blueprintId": id}); !refused {
		t.Fatal("approve_blueprint applied without the required manual env var")
	}
	// An agent answers the plan's own requiredManualEnvVars entry: create_new
	// suffixes the service name.
	required := created["sync"].(map[string]any)["requiredManualEnvVars"].([]any)[0].(map[string]any)
	approved, refused := call("approve_blueprint", map[string]any{"blueprintId": id, "manualEnvVars": []any{
		map[string]any{"serviceType": required["serviceType"], "serviceName": required["serviceName"], "key": "API_TOKEN", "value": "s3cret"}}})
	if refused || approved["state"] != store.BlueprintSyncStateSuccess {
		t.Fatalf("approve_blueprint = %v (refused %v)", approved, refused)
	}
	if n := apps(); n != 1 {
		t.Fatalf("after approve_blueprint: %d resources, want 1", n)
	}

	plan, refused := call("plan_blueprint", map[string]any{"blueprintId": id})
	if refused || plan["planningOutcome"] != PlanningNoChanges {
		t.Fatalf("plan_blueprint = %v, want no_changes", plan)
	}

	// Upstream's update.go sentences, word for word (w5/207).
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"blueprintId": id}, "Provide at least one of name, branch, path, or autoSync."},
		{map[string]any{"blueprintId": id, "name": "  "}, "The name setting cannot be empty or contain only whitespace. Omit it to keep its current value."},
		{map[string]any{"blueprintId": id, "branch": ""}, "The branch setting cannot be empty or contain only whitespace. Omit it to keep its current value."},
		{map[string]any{"blueprintId": id, "path": " "}, "The path setting cannot be empty or contain only whitespace. Omit it to keep its current value."},
	} {
		if got, refused := call("update_blueprint", tc.args); !refused || got["error"] != tc.want {
			t.Errorf("update_blueprint %v = %v (refused %v), want %q", tc.args, got, refused, tc.want)
		}
	}
	// The stored path is the normalized one: a padded spelling is no change,
	// and upstream appends its no-op notice as a second text block alongside
	// the JSON result (pkg/blueprint/tools.go:179-181).
	noOpRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_blueprint",
		Arguments: map[string]any{"blueprintId": id, "name": "app", "path": " render.yaml"},
	})
	if err != nil || noOpRes.IsError {
		t.Fatalf("no-op update_blueprint: err=%v res=%+v", err, noOpRes)
	}
	rendertest.AssertRenderMCPResult(t, "update_blueprint", noOpRes)
	if len(noOpRes.Content) != 2 {
		t.Fatalf("no-op update_blueprint content blocks = %d, want 2 (JSON + no-op notice)", len(noOpRes.Content))
	}
	if notice, ok := noOpRes.Content[1].(*mcp.TextContent); !ok || notice.Text != blueprintUpdateNoOpNotice {
		t.Fatalf("no-op update_blueprint content[1] = %#v, want %q", noOpRes.Content[1], blueprintUpdateNoOpNotice)
	}
	var same map[string]any
	rawNoOp, _ := json.Marshal(noOpRes.StructuredContent)
	_ = json.Unmarshal(rawNoOp, &same)
	if same["planningOutcome"] != nil || same["error"] != nil {
		t.Fatalf("no-op update_blueprint = %v, want planning skipped", same)
	}
	renamedRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_blueprint",
		Arguments: map[string]any{"blueprintId": id, "name": "stack", "autoSync": false},
	})
	if err != nil || renamedRes.IsError {
		t.Fatalf("rename update_blueprint: err=%v res=%+v", err, renamedRes)
	}
	rendertest.AssertRenderMCPResult(t, "update_blueprint", renamedRes)
	if len(renamedRes.Content) != 1 {
		t.Fatalf("changed update_blueprint content blocks = %d, want 1 (no no-op notice)", len(renamedRes.Content))
	}
	var renamed map[string]any
	rawRenamed, _ := json.Marshal(renamedRes.StructuredContent)
	_ = json.Unmarshal(rawRenamed, &renamed)
	if renamed["planningOutcome"] != nil || renamed["blueprint"].(map[string]any)["name"] != "stack" {
		t.Fatalf("rename update_blueprint = %v, want renamed without a plan", renamed)
	}
	if got := renamed["blueprint"].(map[string]any)["status"]; got != store.BlueprintStatusPaused {
		t.Errorf("approved Blueprint with autoSync off reads %v, want paused", got)
	}
	moved, refused := call("update_blueprint", map[string]any{"blueprintId": id, "branch": "dev"})
	if refused || moved["planningOutcome"] != PlanningNoChanges || moved["blueprint"].(map[string]any)["branch"] != "dev" {
		t.Fatalf("branch update_blueprint = %v, want the move planned", moved)
	}
}

func TestParseBlueprintRepoURL(t *testing.T) {
	for _, c := range []struct{ in, url, name string }{
		{"https://github.com/a/app", "https://github.com/a/app", "app"},
		{"https://github.com/a/app.git/", "https://github.com/a/app.git", "app"},
		{"ssh://git@github.com:22/a/app.git", "https://github.com/a/app.git", "app"},
	} {
		url, name, err := parseBlueprintRepoURL(c.in)
		if err != nil || url != c.url || name != c.name {
			t.Errorf("parseBlueprintRepoURL(%q) = %q, %q, %v; want %q, %q", c.in, url, name, err, c.url, c.name)
		}
	}
}

// w5/181: a planned create without a branch reads the repository's default
// branch, as Render does; main only when GitHub has no opinion.
func TestPlannedBlueprintCreateReadsTheDefaultBranch(t *testing.T) {
	for _, c := range []struct {
		name, defaultBranch, want string
	}{
		{"github default", "trunk", "trunk"},
		{"no opinion", "", DefaultBlueprintBranch},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, _, ctx := newOnboardingService(t, onboardingManifest)
			svc.GitHub = &fakeCloneTokens{ok: true, defaultBranch: c.defaultBranch}
			res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
				Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"},
			})
			if err != nil {
				t.Fatal(err)
			}
			if res.Blueprint == nil || res.Blueprint.Branch != c.want {
				t.Fatalf("branch = %+v, want %q", res.Blueprint, c.want)
			}
		})
	}
}

// TestMCPListBlueprintsPagesApprovedBlueprints (w5/m774): list_blueprints is
// render-mcp-server #245's page: Render's array of approved Blueprints, at
// most limit (1-100, default 20), then the last one's cursor, and an empty
// page with cursor "". A Blueprint awaiting its first approval is left out.
func TestMCPListBlueprintsPagesApprovedBlueprints(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	synced := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var approved []string
	for i, name := range []string{"one", "two", "three", "pending"} {
		durable := ids.New(ids.Blueprint)
		bp := store.Blueprint{ID: durable, TenantID: "tea-a", Name: name, Repo: "https://github.com/a/app",
			Branch: "main", Path: "render.yaml", Status: store.BlueprintStatusInSync}
		if i < 3 {
			bp.LastSyncAt = &synced
			approved = append(approved, ids.BlueprintPublicID(durable))
		}
		st.blueprints[durable] = bp
	}
	slices.Sort(approved)

	server := mcp.NewServer(&mcp.Implementation{Name: "m774", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "m774", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	page := func(args map[string]any) ([]string, string) {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_blueprints", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("list_blueprints(%v) = %+v, %v", args, res, err)
		}
		rendertest.AssertRenderMCPResult(t, "list_blueprints", res)
		var rows []struct {
			ID string `json:"id"`
		}
		cursor := rendertest.DecodeMCPListWithCursor(t, res, &rows)
		got := make([]string, len(rows))
		for i, r := range rows {
			got[i] = r.ID
		}
		return got, cursor
	}

	if got, cursor := page(map[string]any{}); !slices.Equal(got, approved) || cursor != approved[2] {
		t.Fatalf("list_blueprints = %v (cursor %q), want the approved %v", got, cursor, approved)
	}
	first, cursor := page(map[string]any{"limit": 2})
	if !slices.Equal(first, approved[:2]) || cursor != approved[1] {
		t.Fatalf("limit 2 = %v (cursor %q), want %v", first, cursor, approved[:2])
	}
	if rest, cursor := page(map[string]any{"limit": 2, "cursor": cursor}); !slices.Equal(rest, approved[2:]) || cursor != approved[2] {
		t.Fatalf("next page = %v (cursor %q), want %v", rest, cursor, approved[2:])
	}
	if rest, cursor := page(map[string]any{"cursor": approved[2]}); len(rest) != 0 || cursor != "" {
		t.Fatalf("past the last = %v (cursor %q), want an empty page and cursor \"\"", rest, cursor)
	}
	for _, limit := range []int{0, -1, 101} {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_blueprints", Arguments: map[string]any{"limit": limit}})
		// Upstream's sentence alone, with no "bad request: " (w5/207).
		if err != nil || !res.IsError || res.Content[0].(*mcp.TextContent).Text != "limit must be an integer from 1 to 100" {
			t.Errorf("limit %d = %+v, %v; want Render's limit refusal", limit, res, err)
		}
	}
}
