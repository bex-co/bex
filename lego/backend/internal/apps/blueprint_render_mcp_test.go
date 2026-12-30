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
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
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
	storageID := ids.BlueprintStorageID(id)
	beforeUpdates := st.updateBlueprintCalls
	beforeUpdatedAt := st.blueprints[storageID].UpdatedAt
	for _, args := range []map[string]any{
		{"blueprintId": id, "name": "app", "path": " render.yaml"},
		{"blueprintId": id, "name": "  app  "},
		{"blueprintId": id, "name": "\tapp\n", "branch": " main ", "path": " render.yaml "},
	} {
		beforeAudit := len(sink.events)
		noOpRes, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "update_blueprint",
			Arguments: args,
		})
		if err != nil || noOpRes.IsError {
			t.Fatalf("no-op update_blueprint(%v): err=%v res=%+v", args, err, noOpRes)
		}
		rendertest.AssertRenderMCPResult(t, "update_blueprint", noOpRes)
		if len(noOpRes.Content) != 2 {
			t.Fatalf("no-op update_blueprint(%v) content blocks = %d, want 2 (JSON + no-op notice)", args, len(noOpRes.Content))
		}
		if notice, ok := noOpRes.Content[1].(*mcp.TextContent); !ok || notice.Text != blueprintUpdateNoOpNotice {
			t.Fatalf("no-op update_blueprint(%v) content[1] = %#v, want %q", args, noOpRes.Content[1], blueprintUpdateNoOpNotice)
		}
		var same map[string]any
		rawNoOp, _ := json.Marshal(noOpRes.StructuredContent)
		_ = json.Unmarshal(rawNoOp, &same)
		if same["planningOutcome"] != nil || same["error"] != nil {
			t.Fatalf("no-op update_blueprint(%v) = %v, want planning skipped", args, same)
		}
		if st.updateBlueprintCalls != beforeUpdates {
			t.Fatalf("no-op update_blueprint(%v) wrote store %d times, want 0", args, st.updateBlueprintCalls-beforeUpdates)
		}
		if !st.blueprints[storageID].UpdatedAt.Equal(beforeUpdatedAt) {
			t.Fatalf("no-op update_blueprint(%v) mutated UpdatedAt from %v to %v", args, beforeUpdatedAt, st.blueprints[storageID].UpdatedAt)
		}
		if gotAudit := len(sink.events) - beforeAudit; gotAudit != 1 {
			t.Fatalf("no-op update_blueprint(%v) recorded %d audit rows, want 1 (authz only, no redundant UpdateBlueprint write)", args, gotAudit)
		}
	}
	beforeRenameAudit := len(sink.events)
	renamedRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_blueprint",
		Arguments: map[string]any{"blueprintId": id, "name": "  stack  ", "autoSync": false},
	})
	if err != nil || renamedRes.IsError {
		t.Fatalf("rename update_blueprint: err=%v res=%+v", err, renamedRes)
	}
	// One edit, one row: the tool's own check, not UpdateBlueprint's second
	// authorization of the same edit (w34-routine/120, w37/m947).
	if gotAudit := len(sink.events) - beforeRenameAudit; gotAudit != 1 {
		t.Fatalf("rename update_blueprint recorded %d audit rows, want 1", gotAudit)
	}
	rendertest.AssertRenderMCPResult(t, "update_blueprint", renamedRes)
	if len(renamedRes.Content) != 1 {
		t.Fatalf("changed update_blueprint content blocks = %d, want 1 (no no-op notice)", len(renamedRes.Content))
	}
	if st.updateBlueprintCalls != beforeUpdates+1 {
		t.Fatalf("rename update_blueprint store writes = %d, want 1", st.updateBlueprintCalls-beforeUpdates)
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
	// A case-only change with whitespace is still a real rename, not a no-op.
	caseRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_blueprint",
		Arguments: map[string]any{"blueprintId": id, "name": "  STACK  "},
	})
	if err != nil || caseRes.IsError {
		t.Fatalf("case-only rename update_blueprint: err=%v res=%+v", err, caseRes)
	}
	rendertest.AssertRenderMCPResult(t, "update_blueprint", caseRes)
	if len(caseRes.Content) != 1 {
		t.Fatalf("case-only rename content blocks = %d, want 1", len(caseRes.Content))
	}
	if st.updateBlueprintCalls != beforeUpdates+2 {
		t.Fatalf("case-only rename store writes = %d, want 2", st.updateBlueprintCalls-beforeUpdates)
	}
	var caseRenamed map[string]any
	rawCase, _ := json.Marshal(caseRes.StructuredContent)
	_ = json.Unmarshal(rawCase, &caseRenamed)
	if caseRenamed["blueprint"].(map[string]any)["name"] != "STACK" {
		t.Fatalf("case-only rename blueprint = %v, want name STACK", caseRenamed["blueprint"])
	}
	moved, refused := call("update_blueprint", map[string]any{"blueprintId": id, "branch": "dev"})
	if refused || moved["planningOutcome"] != PlanningNoChanges || moved["blueprint"].(map[string]any)["branch"] != "dev" {
		t.Fatalf("branch update_blueprint = %v, want the move planned", moved)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: onboardingManifest + manualWorker}
	plan, refused = call("plan_blueprint", map[string]any{"blueprintId": id})
	if refused || plan["planningOutcome"] != PlanningPlanned || !noManualPrompts(plan) {
		t.Fatalf("worker update = %v", plan)
	}
	approved, refused = call("approve_blueprint", map[string]any{"blueprintId": id, "syncId": plan["sync"].(map[string]any)["id"]})
	if refused || approved["state"] != store.BlueprintSyncStateSuccess || apps() != 2 {
		t.Fatalf("approving worker update = %v", approved)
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

// TestMCPListBlueprintsAuthorizesBeforeLimit pins w9/m801 (w31/485): an
// unauthorized caller sending limit=0 or limit=101 receives 403 FORBIDDEN
// (with a denied audit row) rather than 400 bad request ahead of authz.
func TestMCPListBlueprintsAuthorizesBeforeLimit(t *testing.T) {
	svc, _, ctx := newOnboardingService(t, onboardingManifest)
	sink := &captureAuditSink{}
	svc.Audit = sink
	svc.Authz = &relationChecker{allow: map[string]bool{}}
	server := mcp.NewServer(&mcp.Implementation{Name: "m801", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "m801", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	for _, limit := range []int{0, 101} {
		before := len(sink.events)
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_blueprints", Arguments: map[string]any{"limit": limit}})
		if err != nil {
			t.Fatalf("list_blueprints(%d): %v", limit, err)
		}
		text := res.Content[0].(*mcp.TextContent).Text
		if !res.IsError || !strings.Contains(text, "FORBIDDEN") {
			t.Errorf("list_blueprints(limit=%d) unauthorized = isError=%v %q, want FORBIDDEN", limit, res.IsError, text)
		}
		if len(sink.events) <= before || sink.events[len(sink.events)-1].Outcome != core.AuditDenied {
			t.Errorf("list_blueprints(limit=%d) unauthorized recorded no denied audit row", limit)
		}
	}
}

// TestMCPBlueprintByIDTrimsAndValidatesPrefix pins w9/m801 (w31/516): all four
// Blueprint by-ID tools trim whitespace-padded exs-/blp- IDs, refuse non-exs-
// IDs (exe-..., "", "   ", srv-...) with Render's exact bare sentence, keep
// NOT_FOUND for nonexistent exs-... IDs, and enforce authz ahead of bad-ID
// refusals.
func TestMCPBlueprintByIDTrimsAndValidatesPrefix(t *testing.T) {
	svc, _, ctx := newOnboardingService(t, onboardingManifest)
	server := mcp.NewServer(&mcp.Implementation{Name: "m801-bp", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "m801-bp", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	call := func(tool string, args map[string]any) (*mcp.CallToolResult, string) {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s(%v): %v", tool, args, err)
		}
		return res, res.Content[0].(*mcp.TextContent).Text
	}

	// Create one Blueprint to exercise padded exs- and legacy blp- on all four tools.
	createdRes, createdText := call("create_blueprint", map[string]any{"repoUrl": "https://github.com/a/app"})
	if createdRes.IsError {
		t.Fatalf("create_blueprint: %s", createdText)
	}
	var created map[string]any
	if err := json.Unmarshal([]byte(createdText), &created); err != nil {
		t.Fatal(err)
	}
	exsID := created["blueprint"].(map[string]any)["id"].(string)
	blpID := ids.BlueprintStorageID(exsID)
	required := created["sync"].(map[string]any)["requiredManualEnvVars"].([]any)[0].(map[string]any)

	// 1. Padded exs- and padded legacy blp- trim and succeed on all four tools.
	for _, padded := range []string{" " + exsID + " ", "\t" + blpID + "\n"} {
		if res, text := call("get_blueprint", map[string]any{"blueprintId": padded}); res.IsError {
			t.Errorf("get_blueprint(%q) failed: %s", padded, text)
		}
		if res, text := call("plan_blueprint", map[string]any{"blueprintId": padded}); res.IsError {
			t.Errorf("plan_blueprint(%q) failed: %s", padded, text)
		}
		if res, text := call("update_blueprint", map[string]any{"blueprintId": padded, "name": "app"}); res.IsError {
			t.Errorf("update_blueprint(%q) failed: %s", padded, text)
		}
	}
	// approve_blueprint with padded exs- succeeds.
	if res, text := call("approve_blueprint", map[string]any{
		"blueprintId": " " + exsID + " ",
		"manualEnvVars": []any{map[string]any{
			"serviceType": required["serviceType"],
			"serviceName": required["serviceName"],
			"key":         "API_TOKEN",
			"value":       "s3cret",
		}},
	}); res.IsError {
		t.Fatalf("approve_blueprint(padded exs-) failed: %s", text)
	}
	// update_blueprint with padded blp- and a branch change exercises UpdateBlueprint + PlanBlueprint paths.
	if res, text := call("update_blueprint", map[string]any{"blueprintId": " " + blpID + " ", "branch": "dev"}); res.IsError {
		t.Fatalf("update_blueprint(padded blp-, branch change) failed: %s", text)
	}

	// 2. Non-exs- / blank IDs return Render's exact bare sentence on all four tools.
	const wantPrefix = "blueprintId must be a Blueprint ID starting with exs-"
	for _, badID := range []string{"exe-00000000000000000000", "", "   ", "srv-00000000000000000000"} {
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"get_blueprint", map[string]any{"blueprintId": badID}},
			{"plan_blueprint", map[string]any{"blueprintId": badID}},
			{"approve_blueprint", map[string]any{"blueprintId": badID}},
			{"update_blueprint", map[string]any{"blueprintId": badID, "name": "x"}},
		} {
			if res, text := call(tc.tool, tc.args); !res.IsError || text != wantPrefix {
				t.Errorf("%s(%q) = isError=%v %q, want %q", tc.tool, badID, res.IsError, text, wantPrefix)
			}
		}
	}

	// 3. Nonexistent well-formed exs-... answers the 404 Render's tools relay
	// (w6/500, w6/526).
	const missingExs = "exs-00000000000000000000"
	const relayed = "received response code 404: not found: " + missingExs
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"get_blueprint", map[string]any{"blueprintId": missingExs}, relayed},
		{"plan_blueprint", map[string]any{"blueprintId": missingExs}, relayed},
		{"approve_blueprint", map[string]any{"blueprintId": missingExs}, relayed},
		{"update_blueprint", map[string]any{"blueprintId": missingExs, "name": "x"}, "The Blueprint could not be retrieved: " + relayed + ". This call did not update it or start planning."},
	} {
		if res, text := call(tc.tool, tc.args); !res.IsError || text != tc.want {
			t.Errorf("%s(%q) = isError=%v %q, want %q", tc.tool, missingExs, res.IsError, text, tc.want)
		}
	}

	// 4. Unauthorized caller with bad ID receives 403 FORBIDDEN (with denied audit row), not 400.
	sink := &captureAuditSink{}
	svc.Audit = sink
	svc.Authz = &relationChecker{allow: map[string]bool{}}
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"get_blueprint", map[string]any{"blueprintId": "exe-00000000000000000000"}},
		{"plan_blueprint", map[string]any{"blueprintId": "exe-00000000000000000000"}},
		{"approve_blueprint", map[string]any{"blueprintId": "exe-00000000000000000000"}},
		{"update_blueprint", map[string]any{"blueprintId": "exe-00000000000000000000", "name": "x"}},
	} {
		before := len(sink.events)
		res, text := call(tc.tool, tc.args)
		if !res.IsError || !strings.Contains(text, "FORBIDDEN") {
			t.Errorf("unauthorized %s(exe-) = isError=%v %q, want FORBIDDEN", tc.tool, res.IsError, text)
		}
		if len(sink.events) <= before || sink.events[len(sink.events)-1].Outcome != core.AuditDenied {
			t.Errorf("unauthorized %s(exe-) emitted no denied audit row", tc.tool)
		}
	}
}

// w36/m952 t005 (w34-routine/288): update_blueprint answered the Blueprint as
// it read before planning, so a branch or path change whose plan changed
// nothing settled the created Blueprint (in_sync, or paused without
// auto-sync, with its lastSync stamped) while the answer still said created,
// contradicting the next get_blueprint. The answer is the Blueprint the plan
// left, as create_blueprint's is.
func TestUpdateBlueprintAnswersTheBlueprintItsPlanSettled(t *testing.T) {
	for _, autoSync := range []bool{true, false} {
		t.Run(fmt.Sprintf("autoSync %v", autoSync), func(t *testing.T) {
			svc, _, ctx := newOnboardingService(t, onboardingManifest)
			server := mcp.NewServer(&mcp.Implementation{Name: "m952", Version: "0"}, nil)
			svc.RegisterMCP(server)
			a, b := mcp.NewInMemoryTransports()
			if _, err := server.Connect(ctx, a, nil); err != nil {
				t.Fatal(err)
			}
			session, err := mcp.NewClient(&mcp.Implementation{Name: "m952", Version: "0"}, nil).Connect(ctx, b, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = session.Close() })
			call := func(tool string, args map[string]any) map[string]any {
				t.Helper()
				res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
				if err != nil || res.IsError {
					var text string
					if res != nil && len(res.Content) > 0 {
						if c, ok := res.Content[0].(*mcp.TextContent); ok {
							text = c.Text
						}
					}
					t.Fatalf("%s: err=%v refused %q", tool, err, text)
				}
				rendertest.AssertRenderMCPResult(t, tool, res)
				var out map[string]any
				raw, _ := json.Marshal(res.StructuredContent)
				_ = json.Unmarshal(raw, &out)
				return out
			}
			created := call("create_blueprint", map[string]any{"repoUrl": "https://github.com/a/app", "autoSync": autoSync, "existingResources": store.BlueprintExistingAdopt})
			id := created["blueprint"].(map[string]any)["id"].(string)
			if created["planningOutcome"] != PlanningPlanned || created["blueprint"].(map[string]any)["status"] != store.BlueprintStatusCreated {
				t.Fatalf("create_blueprint = %v, want a created Blueprint with a planned sync", created)
			}
			// The file's service is already this Blueprint's, so a plan of it
			// changes nothing.
			if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: onboardingManifest}); err != nil {
				t.Fatal(err)
			}
			manageAs(t, svc, id, store.BlueprintClaimService, "api")

			moved := call("update_blueprint", map[string]any{"blueprintId": id, "branch": "release"})
			if moved["planningOutcome"] != PlanningNoChanges {
				t.Fatalf("update_blueprint = %v, want a plan with no changes", moved)
			}
			answered := moved["blueprint"].(map[string]any)
			read := call("get_blueprint", map[string]any{"blueprintId": id})
			want := store.BlueprintStatusInSync
			if !autoSync {
				want = store.BlueprintStatusPaused
			}
			if answered["status"] != want || read["status"] != want {
				t.Errorf("status answered %v, read next %v; want both %s", answered["status"], read["status"], want)
			}
			if answered["lastSync"] == nil || answered["lastSync"] != read["lastSync"] {
				t.Errorf("lastSync answered %v, read next %v; want the same stamp", answered["lastSync"], read["lastSync"])
			}
		})
	}
}

// w34-routine/600: preview_blueprint is the check an agent makes before
// create_blueprint, so the same arguments plan the same operations. The
// preview used to review a bare call as adopt, the one-step create's default,
// and showed an update of the user's service where the create planned a copy.
func TestMCPPreviewBlueprintPlansWhatCreateBlueprintPlans(t *testing.T) {
	const repo = "https://github.com/a/app"
	for _, tc := range []struct{ mode, wantMode, wantOperation string }{
		{"", store.BlueprintExistingCreateNew, "create"},
		{store.BlueprintExistingCreateNew, store.BlueprintExistingCreateNew, "create"},
		{store.BlueprintExistingAdopt, store.BlueprintExistingAdopt, "update"},
	} {
		t.Run("existingResources="+tc.mode, func(t *testing.T) {
			svc, _, ctx := newOnboardingService(t, onboardingManifest)
			if _, err := svc.Create(ctx, CreateRequest{Name: "api", Image: "docker.io/library/nginx:1.26"}); err != nil {
				t.Fatal(err)
			}
			session := blueprintMCPSession(t, svc, ctx)
			previewArgs, createArgs := map[string]any{"repo": repo, "branch": "main"}, map[string]any{"repoUrl": repo, "branch": "main"}
			if tc.mode != "" {
				previewArgs["existingResources"], createArgs["existingResources"] = tc.mode, tc.mode
			}

			var preview BlueprintPreview
			callMCP(t, session, "preview_blueprint", previewArgs, &preview)
			if preview.ExistingResources != tc.wantMode || preview.Validation == nil || !preview.Validation.Valid {
				t.Fatalf("preview = mode %q validation %+v, want a valid %s review", preview.ExistingResources, preview.Validation, tc.wantMode)
			}
			if want := []BlueprintResourceRef{{Kind: string(BlueprintResourceService), Name: "api"}}; !slices.Equal(preview.MatchedResources, want) {
				t.Errorf("matchedResources = %+v, want %+v in either mode", preview.MatchedResources, want)
			}
			reviewed := declaredActions(preview.Validation.Plan.Actions, preview.ResourceSuffix)
			if want := []string{tc.wantOperation + " api"}; !slices.Equal(reviewed, want) {
				t.Fatalf("preview plans %v, want %v", reviewed, want)
			}

			var created BlueprintPlanResult
			callMCP(t, session, "create_blueprint", createArgs, &created)
			if created.PlanningOutcome != PlanningPlanned || created.Sync == nil {
				t.Fatalf("create_blueprint = %+v, want a planned first sync", created)
			}
			row, err := svc.Blueprints.GetBlueprint(ctx, ids.BlueprintStorageID(created.Blueprint.ID), "tea-a")
			if err != nil {
				t.Fatal(err)
			}
			if planned := declaredActions(decodeRawPlanActions(t, created.Sync.RawPlan), row.ResourceSuffix); !slices.Equal(planned, reviewed) {
				t.Errorf("create_blueprint plans %v, but its preview showed %v", planned, reviewed)
			}
		})
	}
}

// A one-step create continues the Blueprint a failed one left; create_blueprint
// never does, so its preview does not show that Blueprint's suffix.
func TestMCPPreviewBlueprintIsNotTheRetryOfAFailedOneStepCreate(t *testing.T) {
	svc, _ := connectionService(t)
	failing := &atomic.Bool{}
	svc.Client = failingAppWrites{Client: svc.Client, failing: failing}
	failing.Store(true)
	if _, err := svc.CreateBlueprint(ownershipCtx(), connOwner, CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathSite,
		ExistingResources: store.BlueprintExistingCreateNew, ResourceSuffix: "f1rs"}); err == nil {
		t.Fatal("the one-step create should fail while the API server refuses writes")
	}
	failing.Store(false)

	var preview BlueprintPreview
	callMCP(t, blueprintMCPSession(t, svc, ownershipCtx()), "preview_blueprint",
		map[string]any{"repo": repoBex, "branch": "main", "path": pathSite}, &preview)
	if !store.ValidBlueprintResourceSuffix(preview.ResourceSuffix) || preview.ResourceSuffix == "f1rs" {
		t.Errorf("preview suffix = %q, want a new one: create_blueprint makes a new Blueprint", preview.ResourceSuffix)
	}
}

// callMCP calls a tool, which must not refuse, and decodes its answer into out.
func callMCP(t *testing.T, session *mcp.ClientSession, tool string, args map[string]any, out any) {
	t.Helper()
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("%s %v: %s", tool, args, mcpResultText(res))
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
}

// declaredActions is a plan as "operation name", with the names the file
// declares: each create_new plan has a suffix of its own.
func declaredActions(actions []BlueprintPlanAction, suffix string) []string {
	out := make([]string, 0, len(actions))
	for _, action := range actions {
		name := action.Name
		if suffix != "" {
			name = strings.TrimSuffix(name, "-"+suffix)
		}
		out = append(out, string(action.Operation)+" "+name)
	}
	return out
}
