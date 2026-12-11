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

package agentsessions

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w2/m1009 (w34-routine/118): list_agent_sessions answers the next page's
// cursor as nextCursor, as list_agent_automations and list_agent_skill_versions
// do, and none on the last page.

func listSessionsPage(t *testing.T, call func(args map[string]any) (listResult, string), args map[string]any) listResult {
	t.Helper()
	out, errText := call(args)
	if errText != "" {
		t.Fatalf("list_agent_sessions(%v) = %s", args, errText)
	}
	return out
}

func TestListAgentSessionsNamesANextCursorOnlyWhenMoreSessionsMatch(t *testing.T) {
	svc, st, fga, _ := fixture()
	for range 3 {
		seedSession(st, fga, func(*store.AgentSession) {})
	}
	client := newMCPClient(t, caller("alice"), svc)
	call := func(args map[string]any) (listResult, string) {
		res := callTool(t, client, "alice", "list_agent_sessions", args)
		if res.IsError {
			return listResult{}, toolText(res, 0)
		}
		var out listResult
		if err := json.Unmarshal([]byte(toolText(res, 0)), &out); err != nil {
			t.Fatal(err)
		}
		return out, ""
	}
	page := listSessionsPage(t, call, map[string]any{"ownerId": "tea-a", "limit": 2})
	if len(page.AgentSessions) != 2 || page.NextCursor != page.AgentSessions[1].ID {
		t.Fatalf("limit 2 of 3 = %d sessions, nextCursor %q; want 2 and the second's id", len(page.AgentSessions), page.NextCursor)
	}
	for _, limit := range []int{3, 5} {
		if page := listSessionsPage(t, call, map[string]any{"ownerId": "tea-a", "limit": limit}); len(page.AgentSessions) != 3 || page.NextCursor != "" {
			t.Fatalf("limit %d of 3 = %d sessions, nextCursor %q; want all 3 and none", limit, len(page.AgentSessions), page.NextCursor)
		}
	}
}

// Against the real store's keyset order: limit 1 walks every session once,
// newest first, and the last page carries no nextCursor.
func TestListAgentSessionsPagesToTheEndWithItsNextCursor(t *testing.T) {
	a := newLineageAdapters(t)
	e := a.e
	var want []string
	for range 3 {
		want = append([]string{e.create(t, "").ID}, want...)
	}
	call := func(args map[string]any) (listResult, string) {
		out, errText := a.mcp("list_agent_sessions", args, "alice")
		raw, _ := json.Marshal(out)
		var page listResult
		_ = json.Unmarshal(raw, &page)
		return page, errText
	}
	var seen []string
	cursor := ""
	for range len(want) {
		args := map[string]any{"ownerId": e.ws, "limit": 1}
		if cursor != "" {
			args["cursor"] = cursor
		}
		page := listSessionsPage(t, call, args)
		if len(page.AgentSessions) != 1 {
			t.Fatalf("page after %q = %d sessions, want 1", cursor, len(page.AgentSessions))
		}
		seen = append(seen, page.AgentSessions[0].ID)
		cursor = page.NextCursor
		if len(seen) < len(want) && cursor != page.AgentSessions[0].ID {
			t.Fatalf("page %d nextCursor = %q, want its session %s", len(seen), cursor, page.AgentSessions[0].ID)
		}
	}
	if cursor != "" {
		t.Fatalf("the last page's nextCursor = %q, want none", cursor)
	}
	if !slices.Equal(seen, want) {
		t.Fatalf("paged %v, want each session once, newest first: %v", seen, want)
	}
}
