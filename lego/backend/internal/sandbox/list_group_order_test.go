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
	"net/http"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A refused sandbox list ensures no default group, as a refused create does
// (#569, #688, #696, #709): the group a list/sandboxGroupId names is loaded
// before any sandbox is listed, because listing stamps a workspace's unbound
// (legacy) sandboxes into its default group, ensuring it on the way
// (withGroups). The log reads already judge the group before listing
// (authorizeLogGroup); the sandbox lists judge it the same way. A list that
// succeeds still stamps its legacy sandboxes into the default group.
func TestRefusedSandboxListEnsuresNoDefaultGroup(t *testing.T) {
	wired := func(t *testing.T) (*Service, *countingGroupStore) {
		t.Helper()
		f := newIdleFixture(t)
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{
			defaultGroup: store.SandboxGroup{
				ID: ids.New(ids.SandboxGroup), WorkspaceID: "tea-a",
				Name: store.DefaultSandboxGroupName, IsDefault: true,
			},
			groups: map[string]store.SandboxGroup{},
		}}
		f.svc.Groups = groups
		// One legacy sandbox with no group binding: reading it is what
		// ensures the default group (withGroups).
		f.os.add("os-legacy-1", "Running", f.now.Add(-time.Minute), "0", nil)
		return f.svc, groups
	}
	unknownGroup := ids.New(ids.SandboxGroup)

	t.Run("the sandbox list naming an unknown group", func(t *testing.T) {
		svc, groups := wired(t)
		_, err := svc.listFiltered(callerCtx(), nil, "", unknownGroup)
		if core.ErrorStatus(err) != http.StatusNotFound || codeOf(err) != CodeSandboxGroupNotFound {
			t.Fatalf("list naming an unknown group = %v, want %s", err, CodeSandboxGroupNotFound)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused list ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})

	t.Run("a group's sandbox list naming an unknown group", func(t *testing.T) {
		svc, groups := wired(t)
		_, err := svc.ListGroupSandboxes(callerCtx(), GroupSandboxQuery{GroupID: unknownGroup})
		if core.ErrorStatus(err) != http.StatusNotFound || codeOf(err) != CodeSandboxGroupNotFound {
			t.Fatalf("group sandboxes of an unknown group = %v, want %s", err, CodeSandboxGroupNotFound)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused group list ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})

	t.Run("a successful list still ensures the default group", func(t *testing.T) {
		svc, groups := wired(t)
		out, err := svc.listFiltered(callerCtx(), nil, "", "")
		if err != nil {
			t.Fatalf("plain list = %v, want success", err)
		}
		if groups.ensureDefault != 1 {
			t.Fatalf("successful list ensured the default group %d times, want 1", groups.ensureDefault)
		}
		found := false
		for _, box := range out {
			if box.ID == "os-legacy-1" {
				found = true
				if box.SandboxGroupID != groups.defaultGroup.ID {
					t.Fatalf("legacy sandbox lists in group %q, want the default %q", box.SandboxGroupID, groups.defaultGroup.ID)
				}
			}
		}
		if !found {
			t.Fatalf("plain list = %v ids, want os-legacy-1 among them", sandboxIDs(out))
		}
	})
}

func sandboxIDs(boxes []Sandbox) []string {
	out := make([]string, len(boxes))
	for i, box := range boxes {
		out[i] = box.ID
	}
	return out
}
