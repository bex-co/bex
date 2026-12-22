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

package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w2/m1009: the sandbox group, image and snapshot lists refuse a cursor they
// did not issue on REST, GraphQL and MCP alike, because the Core verbs check
// it rather than only REST's request gate (w34-routine/104); and the MCP
// tools answer the next page's cursor, none on the last (w34-routine/118).

// newestFirstGroups is the fake group store in the real store's order, newest
// first, so a cursor means the same thing on every call.
type newestFirstGroups struct{ *fakeGroupStore }

func (s newestFirstGroups) SandboxGroups(ctx context.Context, workspace string) ([]store.SandboxGroup, error) {
	rows, err := s.fakeGroupStore.SandboxGroups(ctx, workspace)
	slices.SortFunc(rows, func(a, b store.SandboxGroup) int { return strings.Compare(b.ID, a.ID) })
	return rows, err
}

// cursorFixture is a workspace with three groups, and three images and three
// snapshots in the first group; each id list is newest first, as listed.
type cursorFixture struct {
	svc                       *Service
	group                     string
	groups, builds, snapshots []string
}

func newCursorFixture(t *testing.T) cursorFixture {
	t.Helper()
	var f cursorFixture
	groups := &fakeGroupStore{groups: map[string]store.SandboxGroup{}}
	var builds []store.SandboxBuild
	var snaps []store.SandboxSnapshot
	now := time.Now().UTC().Truncate(time.Second)
	for i := range 3 {
		g := ids.New(ids.SandboxGroup)
		groups.groups[g] = store.SandboxGroup{ID: g, WorkspaceID: "tea-a", Name: fmt.Sprintf("g%d", i), ConcurrencyLimit: 2}
		f.groups = append([]string{g}, f.groups...)
	}
	f.group = f.groups[0]
	for i := range 3 {
		b := store.SandboxBuild{ID: ids.New(ids.SandboxBuild), WorkspaceID: "tea-a", SandboxGroupID: f.group,
			Name: fmt.Sprintf("img-%d", i), Status: store.SandboxBuildSucceeded, CreatedAt: now}
		builds = append([]store.SandboxBuild{b}, builds...)
		f.builds = append([]string{b.ID}, f.builds...)
		s := store.SandboxSnapshot{ID: ids.New(ids.SandboxSnapshot), WorkspaceID: "tea-a", SandboxGroupID: f.group, SourceSandboxID: "sbx-1",
			Kind: store.SandboxSnapshotFilesystem, Status: store.SandboxSnapshotAvailable, Plan: string(DefaultPlan), RequestedAt: now}
		snaps = append([]store.SandboxSnapshot{s}, snaps...)
		f.snapshots = append([]string{s.ID}, f.snapshots...)
	}
	f.svc = &Service{
		Base:      &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Groups:    newestFirstGroups{groups},
		Images:    &Images{Store: fakeImageLimitStore{rows: builds}},
		Snapshots: &Snapshots{Store: fakeSnapshotLimitStore{rows: snaps}},
	}
	return f
}

// cursorList is one sandbox list on each surface: REST's path, GraphQL's
// field and arguments, MCP's tool, arguments and result key, and the kind of
// id its cursor is.
type cursorList struct {
	name      string
	restPath  string
	gqlField  string
	gqlArgs   string
	tool      string
	toolArgs  map[string]any
	resultKey string
	kind      ids.Kind
	want      []string
}

func (f cursorFixture) lists() []cursorList {
	return []cursorList{
		{"groups", "/v1/sandbox-groups?ownerId=tea-a", "sandboxGroups", ``,
			"list_sandbox_groups", map[string]any{}, "sandboxGroups", ids.SandboxGroup, f.groups},
		{"images", "/v1/sandbox-groups/" + f.group + "/builds?ownerId=tea-a", "sandboxImages", fmt.Sprintf(`sandboxGroupId: %q, `, f.group),
			"list_sandbox_images", map[string]any{"sandboxGroupId": f.group}, "sandboxImages", ids.SandboxBuild, f.builds},
		{"snapshots", "/v1/sandbox-groups/" + f.group + "/snapshots?ownerId=tea-a", "sandboxSnapshots", fmt.Sprintf(`sandboxGroupId: %q, `, f.group),
			"list_sandbox_snapshots", map[string]any{"sandboxGroupId": f.group}, "sandboxSnapshots", ids.SandboxSnapshot, f.snapshots},
	}
}

func (f cursorFixture) rest(t *testing.T, path string) (int, string) {
	t.Helper()
	mux := http.NewServeMux()
	f.svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(callerCtx()))
	return rec.Code, rec.Body.String()
}

func TestSandboxListsRefuseACursorTheyDidNotIssueOnEverySurface(t *testing.T) {
	f := newCursorFixture(t)
	gql := newGQLDriver(t, f.svc)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	for _, list := range f.lists() {
		// A cursor of another list's kind: a group list is handed a build id,
		// and the image and snapshot lists a group id.
		otherKind := ids.New(ids.SandboxGroup)
		if list.kind == ids.SandboxGroup {
			otherKind = ids.New(ids.SandboxBuild)
		}
		for _, cursor := range []string{"not-a-cursor", otherKind} {
			t.Run(list.name+" "+cursor, func(t *testing.T) {
				wantMessage := fmt.Sprintf("cursor is not one this list issued; they look like %s-…", list.kind.Prefix())
				code, body := f.rest(t, list.restPath+"&cursor="+cursor)
				if code != http.StatusBadRequest || errCode(body) != CodeInvalidCursor || !strings.Contains(body, jsonEscaped(wantMessage)) {
					t.Errorf("REST = %d %s, want 400 %s %q", code, body, CodeInvalidCursor, wantMessage)
				}
				// The refusal states the rule and never repeats the cursor
				// (ADR006, w22/m1214).
				if strings.Contains(body, cursor) {
					t.Errorf("REST refusal %s repeats the cursor %q", body, cursor)
				}
				if out := gql.run(list.gqlField, fmt.Sprintf(`{ %s(%scursor: %q) { id } }`, list.gqlField, list.gqlArgs, cursor), nil); out.Code != CodeInvalidCursor {
					t.Errorf("GraphQL = %+v, want %s", out, CodeInvalidCursor)
				}
				args := map[string]any{"cursor": cursor}
				for k, v := range list.toolArgs {
					args[k] = v
				}
				if out := mcpd.call(list.tool, args); out.Code != CodeInvalidCursor {
					t.Errorf("MCP %s = %+v, want %s", list.tool, out, CodeInvalidCursor)
				}
			})
		}
	}
}

func TestSnapshotListRefusesAWellFormedCursorNamingNoSnapshot(t *testing.T) {
	f := newCursorFixture(t)
	gql := newGQLDriver(t, f.svc)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	list := f.lists()[2]
	cursor := ids.New(ids.SandboxSnapshot)
	code, body := f.rest(t, list.restPath+"&cursor="+cursor)
	if code != http.StatusBadRequest || errCode(body) != CodeInvalidCursor {
		t.Errorf("REST = %d %s, want 400 %s", code, body, CodeInvalidCursor)
	}
	if out := gql.run(list.gqlField, fmt.Sprintf(`{ %s(%scursor: %q) { id } }`, list.gqlField, list.gqlArgs, cursor), nil); out.Code != CodeInvalidCursor {
		t.Errorf("GraphQL = %+v, want %s", out, CodeInvalidCursor)
	}
	args := map[string]any{"cursor": cursor}
	for k, v := range list.toolArgs {
		args[k] = v
	}
	if out := mcpd.call(list.tool, args); out.Code != CodeInvalidCursor {
		t.Errorf("MCP = %+v, want %s", out, CodeInvalidCursor)
	}
	// The group and image lists keep Render's silent end of list.
	if code, _ := f.rest(t, f.lists()[0].restPath+"&cursor="+ids.New(ids.SandboxGroup)); code != http.StatusOK {
		t.Errorf("group list with an unknown well-formed cursor = %d, want 200", code)
	}
}

// jsonEscaped is s as it appears inside a JSON string.
func jsonEscaped(s string) string {
	raw, _ := json.Marshal(s)
	return strings.Trim(string(raw), `"`)
}

func TestSandboxListToolsPageToTheEndWithTheirCursor(t *testing.T) {
	f := newCursorFixture(t)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	for _, list := range f.lists() {
		t.Run(list.name, func(t *testing.T) {
			var seen []string
			cursor := ""
			for page := 1; ; page++ {
				args := map[string]any{"limit": 1}
				for k, v := range list.toolArgs {
					args[k] = v
				}
				if cursor != "" {
					args["cursor"] = cursor
				}
				out := mcpd.call(list.tool, args)
				if out.Code != "" {
					t.Fatalf("page %d = %+v", page, out)
				}
				result, _ := out.Raw["result"].(map[string]any)
				items, _ := result[list.resultKey].([]any)
				if len(items) != 1 {
					t.Fatalf("page %d = %v, want one item", page, result)
				}
				id, _ := items[0].(map[string]any)["id"].(string)
				seen = append(seen, id)
				next, hasNext := result["cursor"].(string)
				if len(seen) == len(list.want) {
					if hasNext {
						t.Fatalf("the last page answered cursor %q, want none", next)
					}
					break
				}
				if next != id {
					t.Fatalf("page %d answered cursor %q, want its item's id %s", page, next, id)
				}
				cursor = next
			}
			if !slices.Equal(seen, list.want) {
				t.Errorf("paged %v, want each item once, newest first: %v", seen, list.want)
			}
		})
	}
}
