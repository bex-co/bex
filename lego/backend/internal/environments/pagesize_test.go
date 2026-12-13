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

package environments

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestListEnvironmentsPagesAtTheAdvertisedDefault pins the page SIZE of
// list_environments, which nothing checked.
//
// The tool passed core.PageLimit(in.Limit) straight through, and PageLimit(0)
// is 1 — correct for a query string, where PageParams substitutes the default
// before clamping, but wrong for a typed MCP int where 0 IS "omitted". So a
// caller that named a cursor and omitted the limit got ONE environment per
// page while the tool's own jsonschema advertised "1-100, default 20".
//
// It is the kind of defect that survives a test suite: paging still terminated,
// every item still arrived, ordering was right, and only the number of round
// trips an agent had to make revealed it. The assertion is therefore on the
// page size itself, not on the eventual contents.
func TestListEnvironmentsPagesAtTheAdvertisedDefault(t *testing.T) {
	ctx := ctxAs("user-a")
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	// More environments than the default page, so "a full default page" and
	// "everything there is" are distinguishable answers.
	total := core.DefaultPageLimit + 7
	for i := range total {
		if _, err := st.CreateEnvironment(ctx, "prj-1", "tea-a", fmt.Sprintf("env-%03d", i)); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	// The fake stamps no CreatedAt (all zero), so its list order would be
	// map-random; PG always stamps one. Restamp distinct creation times in
	// name order so the store's creation order is deterministic, as in prod.
	for i := range total {
		name := fmt.Sprintf("env-%03d", i)
		for id, e := range st.envs {
			if e.ProjectID == "prj-1" && e.Name == name {
				e.CreatedAt = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Hour)
				st.envs[id] = e
			}
		}
	}
	svc, _ := newServiceWithClient(st)
	client := newMCPClient(t, ctx, svc)

	call := func(t *testing.T, args map[string]any) []EnvironmentView {
		t.Helper()
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_environments", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("list_environments(%v): %v isErr=%v", args, err, res.IsError)
		}
		var out environmentsResult
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return out.Environments
	}

	// An unpaged call returns the store's own order untouched. A page walks
	// that same (creation) order, like REST, so the cursor to resume from
	// is the unpaged list's first element.
	all := call(t, map[string]any{"projectId": "prj-1"})
	if len(all) != total {
		t.Fatalf("unpaged = %d environments, want all %d", len(all), total)
	}
	firstCursor := all[0].ID

	t.Run("a cursor with no limit yields the default page, not one item", func(t *testing.T) {
		got := len(call(t, map[string]any{"projectId": "prj-1", "cursor": firstCursor}))
		if got != core.DefaultPageLimit {
			t.Fatalf("page = %d environments, want DefaultPageLimit (%d); 1 means the "+
				"omitted limit was clamped up from zero instead of defaulted", got, core.DefaultPageLimit)
		}
	})

	t.Run("an explicit limit is honored", func(t *testing.T) {
		if got := len(call(t, map[string]any{"projectId": "prj-1", "limit": 5})); got != 5 {
			t.Fatalf("page = %d environments, want 5", got)
		}
	})
}

// TestListEnvironmentsMCPPaginationReturnsCursor verifies that paged
// list_environments calls include a top-level cursor matching the last item's
// public ID, advance cleanly across pages with no overlaps or gaps, and omit
// cursor on empty or unpaged results (w34-routine/089).
func TestListEnvironmentsMCPPaginationReturnsCursor(t *testing.T) {
	ctx := ctxAs("user-a")
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	st.addProject(store.Project{ID: "prj-empty", TenantID: "tea-a", Name: "empty-stack"})
	// wantIDs is creation order: a paged walk follows the store's creation
	// order like REST's, not id order. The fake stamps no CreatedAt, so
	// restamp distinct times in creation order to pin that order (PG
	// always stamps created_at).
	wantIDs := make([]string, 0, 3)
	for i, name := range []string{"alpha", "beta", "gamma"} {
		env, err := st.CreateEnvironment(ctx, "prj-1", "tea-a", name)
		if err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
		env.CreatedAt = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Hour)
		st.envs[env.ID] = env
		wantIDs = append(wantIDs, ids.EnvironmentPublicID(env.ID))
	}

	svc, _ := newServiceWithClient(st)
	client := newMCPClient(t, ctx, svc)

	callRaw := func(t *testing.T, args map[string]any) (environmentsResult, map[string]any) {
		t.Helper()
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_environments", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("list_environments(%v): %v isErr=%v", args, err, res != nil && res.IsError)
		}
		b, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("marshal structured content: %v", err)
		}
		var out environmentsResult
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("decode environmentsResult: %v", err)
		}
		var raw map[string]any
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatalf("decode raw map: %v", err)
		}
		return out, raw
	}

	// Unpaged call returns all items and omits cursor.
	unpaged, unpagedRaw := callRaw(t, map[string]any{"projectId": "prj-1"})
	if len(unpaged.Environments) != len(wantIDs) {
		t.Fatalf("unpaged count = %d, want %d", len(unpaged.Environments), len(wantIDs))
	}
	if _, hasCursor := unpagedRaw["cursor"]; hasCursor {
		t.Fatalf("unpaged response unexpectedly included cursor: %v", unpagedRaw)
	}

	// Paged walk with limit=1 returns cursor on every non-empty page and omits it on the empty tail.
	var seen []string
	cursor := ""
	for range len(wantIDs) {
		args := map[string]any{"projectId": "prj-1", "limit": 1}
		if cursor != "" {
			args["cursor"] = cursor
		}
		page, raw := callRaw(t, args)
		if len(page.Environments) != 1 {
			t.Fatalf("page(cursor=%q) count = %d, want 1", cursor, len(page.Environments))
		}
		if page.Cursor == "" || page.Cursor != page.Environments[0].ID {
			t.Fatalf("page(cursor=%q) cursor = %q, want %q (raw=%v)", cursor, page.Cursor, page.Environments[0].ID, raw)
		}
		if raw["cursor"] != page.Cursor {
			t.Fatalf("raw cursor = %v, want %q", raw["cursor"], page.Cursor)
		}
		seen = append(seen, page.Environments[0].ID)
		cursor = page.Cursor
	}
	if !slices.Equal(seen, wantIDs) {
		t.Fatalf("paged walk ids = %v, want %v", seen, wantIDs)
	}

	tail, tailRaw := callRaw(t, map[string]any{"projectId": "prj-1", "limit": 1, "cursor": cursor})
	if len(tail.Environments) != 0 {
		t.Fatalf("tail page = %+v, want empty", tail)
	}
	if _, hasCursor := tailRaw["cursor"]; hasCursor {
		t.Fatalf("empty tail page unexpectedly included cursor: %v", tailRaw)
	}

	empty, emptyRaw := callRaw(t, map[string]any{"projectId": "prj-empty", "limit": 1})
	if len(empty.Environments) != 0 {
		t.Fatalf("empty project page = %+v, want empty", empty)
	}
	if _, hasCursor := emptyRaw["cursor"]; hasCursor {
		t.Fatalf("empty project page unexpectedly included cursor: %v", emptyRaw)
	}
}
