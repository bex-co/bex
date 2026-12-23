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
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A sandbox group's log read (w1/m757) resolves its sandboxes exactly as a
// read of their execution history does: the caller's workspace, the group,
// and the per-caller boundary. Whatever the caller may not read answers what
// an id that does not exist answers.

// notFoundShape is a refusal with the id it names taken out, so two
// refusals for different ids compare equal when they say the same thing.
func notFoundShape(t *testing.T, err error) string {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("refusal = %v, want a coded not-found", err)
	}
	return coded.Code + " " + coded.Error()
}

func TestLogScopeIsTheHistoryBoundary(t *testing.T) {
	f := newGroupPagesFixture(t)
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "id-c": f.ws, "id-admin": f.ws, "id-b": f.other}
	f.svc.Base.Authz = adminChecker{}
	otherGroup := f.createGroup(t, "elsewhere") // the default, which cannot be deleted
	g := f.createGroup(t, "logs")
	mine := f.createNamed(t, g.ID, "mine")
	ended := f.createNamed(t, g.ID, "ended")
	f.terminate(t, ended)
	data, code := f.query(t, dashboardCtx("id-c", "cy@example.com"), `mutation($g: String) { createSandbox(sandboxGroupId: $g) { id } }`, map[string]any{"g": g.ID})
	if code != "" {
		t.Fatalf("a second member's create refused: %s", code)
	}
	theirs := data["createSandbox"].(map[string]any)["id"].(string)
	elsewhere := f.createNamed(t, otherGroup.ID, "elsewhere")

	scope := func(subject string, q LogScopeQuery) (LogScope, error) {
		return f.svc.LogScope(identityCtx(subject), q)
	}

	// An ordinary member reads the sandboxes they started, live and ended,
	// in the workspace's own sandbox namespace.
	got, err := scope("id-a", LogScopeQuery{GroupID: g.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got.Workspace != f.ws || got.Namespace != store.SandboxNamespace(f.ws) || !slices.Equal(sortedIDs(got.Sandboxes...), sortedIDs(mine, ended)) {
		t.Fatalf("a member's group read = %+v, want %s and the ended %s in %s, not another member's %s", got, mine, ended, store.SandboxNamespace(f.ws), theirs)
	}
	// An admin reads every hardened sandbox of the group, and no other group's.
	got, err = scope("id-admin", LogScopeQuery{GroupID: g.ID})
	if err != nil || !slices.Equal(sortedIDs(got.Sandboxes...), sortedIDs(mine, ended, theirs)) {
		t.Fatalf("an admin's group read = %+v %v, want %v", got, err, []string{mine, ended, theirs})
	}

	// Named sandboxes: the caller's own, and an ended one, as its history is.
	got, err = scope("id-a", LogScopeQuery{GroupID: g.ID, Sandboxes: []string{mine, ended, mine}})
	if err != nil || !slices.Equal(got.Sandboxes, []string{mine, ended}) {
		t.Fatalf("naming %s and the ended %s = %+v %v", mine, ended, got, err)
	}

	// Another member's sandbox, another group's, another workspace's (here a
	// sandbox the second workspace cannot see either) and an unknown id each
	// answer what the unknown id answers.
	const unknown = "sbx-d4b2c0j5lhkc73a1b2v0"
	_, err = scope("id-a", LogScopeQuery{GroupID: g.ID, Sandboxes: []string{unknown}})
	want := notFoundShape(t, err)
	for name, id := range map[string]string{"another member's": theirs, "another group's": elsewhere} {
		_, err := scope("id-a", LogScopeQuery{GroupID: g.ID, Sandboxes: []string{id}})
		if got := notFoundShape(t, err); got != want {
			t.Errorf("naming %s sandbox answers %q, want what an unknown id answers, %q", name, got, want)
		}
	}
	// The boundary holds for one bad id among good ones.
	if _, err := scope("id-a", LogScopeQuery{GroupID: g.ID, Sandboxes: []string{mine, theirs}}); notFoundShape(t, err) != want {
		t.Errorf("a hidden sandbox beside the caller's own was not refused as unknown: %v", err)
	}

	// A group the caller cannot reach reads as one that does not exist.
	const unknownGroup = "sbg-d4b2c0j5lhkc73a1b2v0"
	_, err = scope("id-b", LogScopeQuery{GroupID: unknownGroup})
	wantGroup := notFoundShape(t, err)
	if _, err := scope("id-b", LogScopeQuery{GroupID: g.ID}); notFoundShape(t, err) != wantGroup {
		t.Errorf("another workspace's member reads the group: %v, want %q", err, wantGroup)
	}
	// An explicit ownerId binds the workspace: the caller's group named under
	// another workspace is not found either.
	if _, err := f.svc.LogScope(core.WithWorkspace(identityCtx("id-a"), f.other), LogScopeQuery{GroupID: g.ID}); err == nil {
		t.Error("the group was read under another workspace's ownerId")
	}

	// A group-wide read keeps the sandboxes that existed in its window.
	future := f.now.Add(time.Hour)
	if got, err := scope("id-a", LogScopeQuery{GroupID: g.ID, Since: future}); err != nil || slices.Contains(got.Sandboxes, ended) || !slices.Contains(got.Sandboxes, mine) {
		t.Errorf("a window after the ended sandbox's end reads %+v %v, want the live one only", got, err)
	}
	if got, err := scope("id-a", LogScopeQuery{GroupID: g.ID, Until: f.now.Add(-time.Hour)}); err != nil || len(got.Sandboxes) != 0 {
		t.Errorf("a window before every sandbox reads %+v %v, want none", got, err)
	}

	// A fresh read (a tail's watchdog) answers the same.
	if got, err := scope("id-a", LogScopeQuery{GroupID: g.ID, Sandboxes: []string{mine}, Fresh: true}); err != nil || !slices.Equal(got.Sandboxes, []string{mine}) {
		t.Errorf("a fresh read = %+v %v", got, err)
	}

	// A group being deleted is gone.
	if _, err := f.st.MarkSandboxGroupDeleting(context.Background(), f.ws, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := scope("id-a", LogScopeQuery{GroupID: g.ID, Sandboxes: []string{mine}}); notFoundShape(t, err) != notFoundShape(t, func() error {
		_, err := scope("id-a", LogScopeQuery{GroupID: unknownGroup})
		return err
	}()) {
		t.Errorf("a deleted group is still read: %v", err)
	}
}

// w36/m1046: a group tail's refresh asks for the sandboxes since the one before
// it. A sandbox that started and ended between the two is among the answers; one
// that had ended by the first, and another member's, are not.
func TestLogScopeFindsASandboxThatLivedBetweenTwoRefreshes(t *testing.T) {
	f := newGroupPagesFixture(t)
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "id-c": f.ws}
	f.svc.Base.Authz = adminChecker{}
	g := f.createGroup(t, "short-lived")
	live := f.createNamed(t, g.ID, "live")
	before := f.createNamed(t, g.ID, "ended before")
	f.terminate(t, before)

	f.now = f.now.Add(10 * time.Second)
	first := f.now
	f.now = f.now.Add(10 * time.Second)
	between := f.createNamed(t, g.ID, "between")
	f.terminate(t, between)
	data, code := f.query(t, dashboardCtx("id-c", "cy@example.com"), `mutation($g: String) { createSandbox(sandboxGroupId: $g) { id } }`, map[string]any{"g": g.ID})
	if code != "" {
		t.Fatalf("a second member's create refused: %s", code)
	}
	f.settleCreates()
	theirs := data["createSandbox"].(map[string]any)["id"].(string)

	got, err := f.svc.LogScope(identityCtx("id-a"), LogScopeQuery{GroupID: g.ID, Since: first, Fresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sortedIDs(got.Sandboxes...), sortedIDs(live, between)) {
		t.Errorf("the refresh answers %v, want the live %s and %s, which lived between the two; not %s, which had ended, nor another member's %s", got.Sandboxes, live, between, before, theirs)
	}
}

// denyLogsChecker models a Viewer (has can_view, lacks can_view_logs) or
// Billing member (lacks both) without calling OpenFGA.
type denyLogsChecker struct {
	allowView bool
}

func (c denyLogsChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	if relation == core.RelCanView {
		return c.allowView, nil
	}
	if relation == core.RelCanViewLogs {
		return false, nil
	}
	return false, nil
}

func (f *groupPagesFixture) openSandboxListCalls() int {
	f.os.mu.Lock()
	defer f.os.mu.Unlock()
	return f.os.listCalls
}

// w36/009: LogGroupWorkspace and LogScope verify can_view, can_view_logs, and
// group existence before listing any group members. LogGroupWorkspace resolves
// the group's workspace and namespace without ever enumerating members, and an
// inverted [Since, Until] window (e.g. retention floor past endTime) skips
// member listing too.
func TestLogGroupAuthorizationRunsBeforeListingSandboxes(t *testing.T) {
	f := newGroupPagesFixture(t)
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "id-viewer": f.ws, "id-billing": f.ws, "id-b": f.other}
	f.svc.Base.Authz = adminChecker{}
	_ = f.createGroup(t, "default")
	g := f.createGroup(t, "logs")
	mine := f.createNamed(t, g.ID, "mine")

	// Control: an authorized LogScope for a valid window DOES list OpenSandbox.
	before := f.openSandboxListCalls()
	if got, err := f.svc.LogScope(identityCtx("id-a"), LogScopeQuery{GroupID: g.ID, Sandboxes: []string{mine}}); err != nil || !slices.Equal(got.Sandboxes, []string{mine}) {
		t.Fatalf("LogScope(control) = %+v, %v", got, err)
	}
	if got := f.openSandboxListCalls() - before; got == 0 {
		t.Fatalf("control LogScope did not list OpenSandbox (listCalls delta = 0); counter is not wired")
	}

	// 1. Authorized LogGroupWorkspace resolves workspace + namespace with 0 listings.
	before = f.openSandboxListCalls()
	wsScope, err := f.svc.LogGroupWorkspace(identityCtx("id-a"), g.ID)
	if err != nil {
		t.Fatalf("LogGroupWorkspace(authorized) = %v", err)
	}
	if wsScope.Workspace != f.ws || wsScope.Namespace != store.SandboxNamespace(f.ws) || len(wsScope.Sandboxes) != 0 {
		t.Fatalf("LogGroupWorkspace = %+v, want workspace %s namespace %s with no sandboxes", wsScope, f.ws, store.SandboxNamespace(f.ws))
	}
	if got := f.openSandboxListCalls() - before; got != 0 {
		t.Errorf("LogGroupWorkspace listed OpenSandbox %d times, want 0", got)
	}

	// 2. Unknown and foreign groups fail before listing.
	const unknownGroup = "sbg-d4b2c0j5lhkc73a1b2v9"
	before = f.openSandboxListCalls()
	_, unknownErr := f.svc.LogGroupWorkspace(identityCtx("id-a"), unknownGroup)
	wantNotFound := notFoundShape(t, unknownErr)
	if _, err := f.svc.LogGroupWorkspace(identityCtx("id-b"), g.ID); notFoundShape(t, err) != wantNotFound {
		t.Errorf("LogGroupWorkspace(foreign) = %v, want %q", err, wantNotFound)
	}
	if _, err := f.svc.LogScope(identityCtx("id-a"), LogScopeQuery{GroupID: unknownGroup}); notFoundShape(t, err) != wantNotFound {
		t.Errorf("LogScope(unknown) = %v, want %q", err, wantNotFound)
	}
	if _, err := f.svc.LogScope(identityCtx("id-b"), LogScopeQuery{GroupID: g.ID}); notFoundShape(t, err) != wantNotFound {
		t.Errorf("LogScope(foreign) = %v, want %q", err, wantNotFound)
	}
	if got := f.openSandboxListCalls() - before; got != 0 {
		t.Errorf("unknown/foreign group log checks listed OpenSandbox %d times, want 0", got)
	}

	// 3. Inverted [Since, Until] on an unfiltered read (e.g. retention floor
	// past End) returns empty without listing members.
	before = f.openSandboxListCalls()
	emptyScope, err := f.svc.LogScope(identityCtx("id-a"), LogScopeQuery{
		GroupID: g.ID,
		Since:   f.now,
		Until:   f.now.Add(-time.Hour),
	})
	if err != nil || len(emptyScope.Sandboxes) != 0 || emptyScope.Workspace != f.ws {
		t.Fatalf("LogScope(until < since) = %+v, %v; want empty sandboxes in %s", emptyScope, err, f.ws)
	}
	if got := f.openSandboxListCalls() - before; got != 0 {
		t.Errorf("LogScope(until < since) listed OpenSandbox %d times, want 0", got)
	}

	// 4. Viewer (has can_view, lacks can_view_logs) and Billing (lacks both)
	// are refused 403 before listing members on both LogGroupWorkspace and
	// LogScope, for both real and unknown groups.
	for _, tc := range []struct {
		name      string
		subject   string
		allowView bool
	}{
		{"viewer", "id-viewer", true},
		{"billing", "id-billing", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.svc.Base.Authz = denyLogsChecker{allowView: tc.allowView}
			before := f.openSandboxListCalls()
			for _, groupID := range []string{g.ID, unknownGroup} {
				if _, err := f.svc.LogGroupWorkspace(identityCtx(tc.subject), groupID); !errors.Is(err, core.ErrForbidden) {
					t.Errorf("LogGroupWorkspace(%s, %s) = %v, want ErrForbidden", tc.name, groupID, err)
				}
				if _, err := f.svc.LogScope(identityCtx(tc.subject), LogScopeQuery{GroupID: groupID, Sandboxes: []string{mine}}); !errors.Is(err, core.ErrForbidden) {
					t.Errorf("LogScope(%s, %s) = %v, want ErrForbidden", tc.name, groupID, err)
				}
			}
			if got := f.openSandboxListCalls() - before; got != 0 {
				t.Errorf("%s log checks listed OpenSandbox %d times before denying 403, want 0", tc.name, got)
			}
		})
	}
}

// w36/m1047: LogScopes authorizes every requested group before listing, lists
// each distinct workspace once, partitions deduplicated named sandbox IDs
// across the groups' visible members, keeps empty groups distinct from
// unfiltered reads, and answers unknown, hidden or out-of-scope IDs with the
// single-group SANDBOX_NOT_FOUND refusal.
func TestLogScopesPartitionsAcrossAuthorizedGroups(t *testing.T) {
	f := newGroupPagesFixture(t)
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "id-c": f.ws, "id-admin": f.ws, "id-viewer": f.ws, "id-billing": f.ws, "id-b": f.other}
	f.svc.Base.Authz = adminChecker{}

	g1 := f.createGroup(t, "group-one")
	g2 := f.createGroup(t, "group-two")
	g3 := f.createGroup(t, "group-three")

	mine1 := f.createNamed(t, g1.ID, "mine-1")
	unselected1 := f.createNamed(t, g1.ID, "unselected-1")
	ended1 := f.createNamed(t, g1.ID, "ended-1")
	f.terminate(t, ended1)
	mine2 := f.createNamed(t, g2.ID, "mine-2")
	unselected2 := f.createNamed(t, g2.ID, "unselected-2")
	mine3 := f.createNamed(t, g3.ID, "mine-3")

	createAsC := func(groupID string) string {
		t.Helper()
		data, code := f.query(t, dashboardCtx("id-c", "cy@example.com"), `mutation($g: String) { createSandbox(sandboxGroupId: $g) { id } }`, map[string]any{"g": groupID})
		if code != "" {
			t.Fatalf("second member create in %s refused: %s", groupID, code)
		}
		return data["createSandbox"].(map[string]any)["id"].(string)
	}
	theirs1 := createAsC(g1.ID)
	theirs2 := createAsC(g2.ID)

	// 1. Valid pair across two same-workspace groups resolves to one ID per
	// group, excludes unselected and hidden members, and lists OpenSandbox once.
	before := f.openSandboxListCalls()
	scopes, err := f.svc.LogScopes(identityCtx("id-a"), LogScopesQuery{
		GroupIDs:  []string{g1.ID, g2.ID},
		Sandboxes: []string{mine1, mine2},
	})
	if err != nil {
		t.Fatalf("LogScopes(valid pair) = %v", err)
	}
	if got := f.openSandboxListCalls() - before; got != 1 {
		t.Errorf("LogScopes for 2 same-workspace groups listed OpenSandbox %d times, want 1", got)
	}
	if len(scopes) != 2 ||
		scopes[0].GroupID != g1.ID || scopes[0].Workspace != f.ws || scopes[0].Namespace != store.SandboxNamespace(f.ws) || !slices.Equal(scopes[0].Sandboxes, []string{mine1}) ||
		scopes[1].GroupID != g2.ID || scopes[1].Workspace != f.ws || scopes[1].Namespace != store.SandboxNamespace(f.ws) || !slices.Equal(scopes[1].Sandboxes, []string{mine2}) {
		t.Fatalf("LogScopes(valid pair) = %+v, want %s:[%s] and %s:[%s] (excluding %s, %s, %s, %s)",
			scopes, g1.ID, mine1, g2.ID, mine2, unselected1, unselected2, theirs1, theirs2)
	}

	// 2. Repeated group IDs and repeated sandbox IDs contribute once, and ended
	// visible sandboxes resolve like live ones.
	scopes, err = f.svc.LogScopes(identityCtx("id-a"), LogScopesQuery{
		GroupIDs:  []string{g1.ID, g2.ID, g1.ID},
		Sandboxes: []string{mine1, mine2, mine1, ended1, mine2},
	})
	if err != nil {
		t.Fatalf("LogScopes(repeated + ended) = %v", err)
	}
	if len(scopes) != 2 || !slices.Equal(scopes[0].Sandboxes, []string{mine1, ended1}) || !slices.Equal(scopes[1].Sandboxes, []string{mine2}) {
		t.Fatalf("LogScopes(repeated + ended) = %+v, want [%s %s] and [%s]", scopes, mine1, ended1, mine2)
	}

	// 3. A group with no selected IDs returns an empty slice (distinct from
	// unfiltered), while still authorizing the group.
	scopes, err = f.svc.LogScopes(identityCtx("id-a"), LogScopesQuery{
		GroupIDs:  []string{g1.ID, g2.ID},
		Sandboxes: []string{mine1},
	})
	if err != nil {
		t.Fatalf("LogScopes(empty second group) = %v", err)
	}
	if len(scopes) != 2 || !slices.Equal(scopes[0].Sandboxes, []string{mine1}) || len(scopes[1].Sandboxes) != 0 {
		t.Fatalf("LogScopes(empty second group) = %+v, want %s:[%s] and %s:[]", scopes, g1.ID, mine1, g2.ID)
	}

	// 4. An admin sees another member's hardened sandboxes across both groups.
	scopes, err = f.svc.LogScopes(identityCtx("id-admin"), LogScopesQuery{
		GroupIDs:  []string{g1.ID, g2.ID},
		Sandboxes: []string{theirs1, theirs2},
	})
	if err != nil || len(scopes) != 2 || !slices.Equal(scopes[0].Sandboxes, []string{theirs1}) || !slices.Equal(scopes[1].Sandboxes, []string{theirs2}) {
		t.Fatalf("admin LogScopes = %+v %v, want [%s] and [%s]", scopes, err, theirs1, theirs2)
	}

	// 5. Unknown, hidden (another member's), and out-of-scope (third group's)
	// sandbox IDs beside a valid ID all return the exact single-group
	// SANDBOX_NOT_FOUND refusal.
	const unknownSandbox = "sbx-d4b2c0j5lhkc73a1b2v9"
	_, singleErr := f.svc.LogScope(identityCtx("id-a"), LogScopeQuery{GroupID: g1.ID, Sandboxes: []string{unknownSandbox}})
	wantSandboxNotFound := notFoundShape(t, singleErr)
	for name, badID := range map[string]string{
		"unknown":      unknownSandbox,
		"hidden":       theirs2,
		"out-of-scope": mine3,
	} {
		_, err := f.svc.LogScopes(identityCtx("id-a"), LogScopesQuery{
			GroupIDs:  []string{g1.ID, g2.ID},
			Sandboxes: []string{mine1, badID},
		})
		if got := notFoundShape(t, err); got != wantSandboxNotFound {
			t.Errorf("LogScopes with %s sandbox (%s) = %q, want %q", name, badID, got, wantSandboxNotFound)
		}
	}

	// 6. Unknown group, foreign workspace's group, mismatched explicit ownerId,
	// and Viewer/Billing roles all fail before listing OpenSandbox.
	const unknownGroup = "sbg-d4b2c0j5lhkc73a1b2v8"
	before = f.openSandboxListCalls()
	_, unknownGroupErr := f.svc.LogScope(identityCtx("id-a"), LogScopeQuery{GroupID: unknownGroup})
	wantGroupNotFound := notFoundShape(t, unknownGroupErr)
	if _, err := f.svc.LogScopes(identityCtx("id-a"), LogScopesQuery{GroupIDs: []string{g1.ID, unknownGroup}, Sandboxes: []string{mine1}}); notFoundShape(t, err) != wantGroupNotFound {
		t.Errorf("LogScopes with unknown second group = %v, want %q", err, wantGroupNotFound)
	}
	if _, err := f.svc.LogScopes(identityCtx("id-b"), LogScopesQuery{GroupIDs: []string{g1.ID, g2.ID}, Sandboxes: []string{mine1}}); notFoundShape(t, err) != wantGroupNotFound {
		t.Errorf("LogScopes from another workspace = %v, want %q", err, wantGroupNotFound)
	}
	if _, err := f.svc.LogScopes(core.WithWorkspace(identityCtx("id-a"), f.other), LogScopesQuery{GroupIDs: []string{g1.ID, g2.ID}, Sandboxes: []string{mine1}}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("LogScopes under non-member ownerId = %v, want ErrForbidden", err)
	}
	if _, err := f.svc.LogScopes(core.WithWorkspace(identityCtx("id-b"), f.other), LogScopesQuery{GroupIDs: []string{g1.ID, g2.ID}, Sandboxes: []string{mine1}}); notFoundShape(t, err) != wantGroupNotFound {
		t.Errorf("LogScopes under mismatched member ownerId = %v, want %q", err, wantGroupNotFound)
	}
	for _, tc := range []struct {
		name      string
		subject   string
		allowView bool
	}{
		{"viewer", "id-viewer", true},
		{"billing", "id-billing", false},
	} {
		f.svc.Base.Authz = denyLogsChecker{allowView: tc.allowView}
		if _, err := f.svc.LogScopes(identityCtx(tc.subject), LogScopesQuery{GroupIDs: []string{g1.ID, g2.ID}, Sandboxes: []string{mine1}}); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("LogScopes(%s) = %v, want ErrForbidden", tc.name, err)
		}
	}
	if got := f.openSandboxListCalls() - before; got != 0 {
		t.Errorf("group-authz / unknown-group LogScopes refusals listed OpenSandbox %d times, want 0", got)
	}

	// 7. A deleting second group fails with SANDBOX_GROUP_NOT_FOUND before listing.
	f.svc.Base.Authz = adminChecker{}
	if _, err := f.st.MarkSandboxGroupDeleting(context.Background(), f.ws, g2.ID); err != nil {
		t.Fatal(err)
	}
	before = f.openSandboxListCalls()
	if _, err := f.svc.LogScopes(identityCtx("id-a"), LogScopesQuery{GroupIDs: []string{g1.ID, g2.ID}, Sandboxes: []string{mine1}}); notFoundShape(t, err) != wantGroupNotFound {
		t.Errorf("LogScopes with deleting second group = %v, want %q", err, wantGroupNotFound)
	}
	if got := f.openSandboxListCalls() - before; got != 0 {
		t.Errorf("deleting second group listed OpenSandbox %d times, want 0", got)
	}
}

// staleLogGrantChecker models a caller whose cached OpenFGA positive decision
// still allows everything while the authoritative fresh check denies one
// relation (e.g. Admin/Developer demoted to Viewer losing can_view_logs, or
// removed from the workspace losing can_view).
type staleLogGrantChecker struct {
	denyFreshRelation string
}

func (staleLogGrantChecker) Check(_ context.Context, _, _, _ string) (bool, error) {
	return true, nil
}

func (c staleLogGrantChecker) CheckFresh(_ context.Context, _, relation, _ string) (bool, error) {
	return relation != c.denyFreshRelation, nil
}

// w36/008: on the same core.WithRequestMemo context, a Fresh: true log scope
// check reloads group existence, fresh permissions (including Admin demotion
// via staleAdminChecker and log-grant revocation via CheckFresh), and newly
// started visible sandboxes — while single-request GraphQL reuse in
// group_sandboxes.go remains intact.
func TestLogScopeFreshReloadsUnderMemoizedContextAndKeepsGraphQLReuse(t *testing.T) {
	f := newGroupPagesFixture(t)
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "id-c": f.ws, "id-admin": f.ws, "id-b": f.other}
	f.svc.Base.Authz = adminChecker{}
	otherGroup := f.createGroup(t, "keep-graphql")
	g := f.createGroup(t, "live-refresh")

	// Start one sandbox owned by id-admin and one owned by id-c.
	createAs := func(subject, email, groupID string) string {
		t.Helper()
		data, code := f.query(t, dashboardCtx(subject, email), `mutation($g: String) { createSandbox(sandboxGroupId: $g) { id } }`, map[string]any{"g": groupID})
		if code != "" {
			t.Fatalf("createSandbox as %s refused: %s", subject, code)
		}
		f.settleCreates()
		return data["createSandbox"].(map[string]any)["id"].(string)
	}
	adminFirst := createAs("id-admin", "admin@example.com", g.ID)
	theirs := createAs("id-c", "cy@example.com", g.ID)

	memoCtx := core.WithRequestMemo(identityCtx("id-admin"))

	// 1. Initial non-fresh LogScope populates requestMemo with the initial two sandboxes.
	got, err := f.svc.LogScope(memoCtx, LogScopeQuery{GroupID: g.ID})
	if err != nil {
		t.Fatalf("initial LogScope: %v", err)
	}
	if !slices.Equal(sortedIDs(got.Sandboxes...), sortedIDs(adminFirst, theirs)) {
		t.Fatalf("initial LogScope = %v, want [%s %s]", got.Sandboxes, adminFirst, theirs)
	}

	// Start a second sandbox in the same group after the memo was populated.
	adminSecond := createAs("id-admin", "admin@example.com", g.ID)

	// Non-fresh call on the same memoized context still reuses the single-request memo.
	cached, err := f.svc.LogScope(memoCtx, LogScopeQuery{GroupID: g.ID})
	if err != nil {
		t.Fatalf("cached LogScope: %v", err)
	}
	if len(cached.Sandboxes) != 2 {
		t.Fatalf("non-fresh LogScope on same memoized ctx = %v (len %d), want cached len 2", cached.Sandboxes, len(cached.Sandboxes))
	}

	// Fresh: true on the exact same memoized context MUST reload and discover adminSecond.
	refreshed, err := f.svc.LogScope(memoCtx, LogScopeQuery{GroupID: g.ID, Fresh: true})
	if err != nil {
		t.Fatalf("fresh LogScope after second sandbox: %v", err)
	}
	if !slices.Equal(sortedIDs(refreshed.Sandboxes...), sortedIDs(adminFirst, adminSecond, theirs)) {
		t.Fatalf("fresh LogScope = %v, want [%s %s %s]", refreshed.Sandboxes, adminFirst, adminSecond, theirs)
	}

	// 2. Replace Admin decision with staleAdminChecker (cached Check still says
	// Admin; CheckFresh says non-Admin, while can_view + can_view_logs hold).
	// On the SAME memoized context, Fresh: true must hide theirs in both named
	// and unfiltered group reads.
	f.svc.Base.Authz = staleAdminChecker{}
	const unknownSandbox = "sbx-d4b2c0j5lhkc73a1b2v7"
	_, unknownErr := f.svc.LogScope(identityCtx("id-a"), LogScopeQuery{GroupID: g.ID, Sandboxes: []string{unknownSandbox}})
	wantSandboxNotFound := notFoundShape(t, unknownErr)

	if _, err := f.svc.LogScope(memoCtx, LogScopeQuery{GroupID: g.ID, Sandboxes: []string{theirs}, Fresh: true}); notFoundShape(t, err) != wantSandboxNotFound {
		t.Fatalf("fresh named LogScope after stale-cache Admin demotion = %v, want %q", err, wantSandboxNotFound)
	}
	afterDemotion, err := f.svc.LogScope(memoCtx, LogScopeQuery{GroupID: g.ID, Fresh: true})
	if err != nil {
		t.Fatalf("fresh unfiltered LogScope after Admin demotion: %v", err)
	}
	if !slices.Equal(sortedIDs(afterDemotion.Sandboxes...), sortedIDs(adminFirst, adminSecond)) {
		t.Fatalf("fresh unfiltered LogScope after Admin demotion = %v, want only admin's own [%s %s] (without %s)",
			afterDemotion.Sandboxes, adminFirst, adminSecond, theirs)
	}

	// 3. Revoking can_view_logs or can_view behind a stale positive cache ends
	// the fresh check with ErrForbidden before listing OpenSandbox.
	for _, rel := range []string{core.RelCanViewLogs, core.RelCanView} {
		f.svc.Base.Authz = staleLogGrantChecker{denyFreshRelation: rel}
		before := f.openSandboxListCalls()
		if _, err := f.svc.LogScope(memoCtx, LogScopeQuery{GroupID: g.ID, Fresh: true}); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("fresh LogScope with revoked %s = %v, want ErrForbidden", rel, err)
		}
		if got := f.openSandboxListCalls() - before; got != 0 {
			t.Errorf("fresh LogScope with revoked %s listed OpenSandbox %d times, want 0", rel, got)
		}
	}

	// 4. Marking the group deleting ends the fresh check on the SAME memoized
	// context with SANDBOX_GROUP_NOT_FOUND before listing OpenSandbox.
	f.svc.Base.Authz = adminChecker{}
	const unknownGroup = "sbg-d4b2c0j5lhkc73a1b2v6"
	_, unknownGroupErr := f.svc.LogScope(identityCtx("id-admin"), LogScopeQuery{GroupID: unknownGroup})
	wantGroupNotFound := notFoundShape(t, unknownGroupErr)

	if _, err := f.st.MarkSandboxGroupDeleting(context.Background(), f.ws, g.ID); err != nil {
		t.Fatal(err)
	}
	before := f.openSandboxListCalls()
	if _, err := f.svc.LogScope(memoCtx, LogScopeQuery{GroupID: g.ID, Fresh: true}); notFoundShape(t, err) != wantGroupNotFound {
		t.Fatalf("fresh LogScope after group delete = %v, want %q", err, wantGroupNotFound)
	}
	if got := f.openSandboxListCalls() - before; got != 0 {
		t.Errorf("fresh LogScope after group delete listed OpenSandbox %d times, want 0", got)
	}

	// 5. Single-request GraphQL reuse in group_sandboxes.go stays intact:
	// ListGroupSandboxes, GroupRuns, and GroupRunningCount on one memoized
	// request share a single OpenSandbox list call.
	_ = createAs("id-a", "ada@example.com", otherGroup.ID)
	gqlCtx := core.WithRequestMemo(dashboardCtx("id-a", "ada@example.com"))
	before = f.openSandboxListCalls()
	if _, err := f.svc.ListGroupSandboxes(gqlCtx, GroupSandboxQuery{GroupID: otherGroup.ID}); err != nil {
		t.Fatalf("ListGroupSandboxes: %v", err)
	}
	if _, err := f.svc.GroupRuns(gqlCtx, otherGroup.ID, nil, nil); err != nil {
		t.Fatalf("GroupRuns: %v", err)
	}
	if count, err := f.svc.GroupRunningCount(gqlCtx, otherGroup.ID); err != nil || count != 1 {
		t.Fatalf("GroupRunningCount = %d, %v; want 1", count, err)
	}
	if got := f.openSandboxListCalls() - before; got != 1 {
		t.Errorf("single-request GraphQL groupSandboxes reuse listed OpenSandbox %d times, want 1", got)
	}
}
