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
