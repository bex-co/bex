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
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// viewerRoleChecker makes the subjects it names Viewers (can_view only) and
// every other member able to do anything.
type viewerRoleChecker map[string]bool

func (v viewerRoleChecker) Check(_ context.Context, subject, relation, _ string) (bool, error) {
	if v[strings.TrimPrefix(subject, "user:")] {
		return relation == core.RelCanView, nil
	}
	return true, nil
}

// TestSandboxGroupRenameThroughTheComposedGraphQLPG (w1/m760 t002): Render's
// dashboard operation, sent unchanged to bex-api's GraphQL endpoint, renames a
// group and answers {id, name}. The field keeps the group update's access: an
// API key without Sandboxes Groups is refused by the key gate, a Viewer as the
// limit update refuses them, and another workspace's group is the not-found of
// an id that names no group.
func TestSandboxGroupRenameThroughTheComposedGraphQLPG(t *testing.T) {
	ctx, _, st := ownerGuardPG(t)
	run := uniqueRunSuffix()
	owner, viewer, outsider := "rename-owner-"+run, "rename-viewer-"+run, "rename-outsider-"+run
	keyRead, keyWrite := "rename-key-read-"+run, "rename-key-write-"+run
	workspace := func(owner string) store.Tenant {
		t.Helper()
		tenant, err := st.CreateWorkspace(ctx, "sbgroup-rename-"+ids.New(ids.Workspace), store.PlanHobby, owner)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
		return tenant
	}
	mine, theirs := workspace(owner), workspace(outsider)
	// The keys act as members of mine: the resolver lists a subject's
	// workspaces, and a key's subject is its client id.
	for subject, role := range map[string]string{viewer: "viewer", keyRead: "admin", keyWrite: "admin"} {
		if err := st.AddMember(ctx, subject, mine.ID, role); err != nil {
			t.Fatal(err)
		}
	}
	group, err := st.CreateSandboxGroup(ctx, mine.ID, "agents", store.SandboxGroupRegion, "", 100, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSandboxGroup(ctx, mine.ID, "nightly", store.SandboxGroupRegion, "", 100, 10); err != nil {
		t.Fatal(err)
	}
	foreign, err := st.CreateSandboxGroup(ctx, theirs.ID, "theirs", store.SandboxGroupRegion, "", 100, 10)
	if err != nil {
		t.Fatal(err)
	}

	upstream := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(upstream.Close)
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	grants.set(keyRead, grantOf("sandboxes:read"))
	grants.set(keyWrite, grantOf("sandboxes:read_write"))
	base := serverBase(t, st)
	base.Authz = viewerRoleChecker{viewer: true}
	base.KeyGrants = grants
	_, srv := serverWith(t, base, Deps{
		WorkspaceStore: st, Store: st,
		SandboxClient: sandbox.NewClient(upstream.URL), SandboxGroups: st,
	})
	session := func(subject string) core.Identity {
		return core.Identity{Subject: subject, Method: core.MethodSession, Human: true}
	}
	// Render's operation text, as its dashboard sends it, with our variables.
	rename := func(id core.Identity, groupID, name string) map[string]any {
		t.Helper()
		return graphqlDo(t, srv, id, fmt.Sprintf(`mutation updateSandboxGroupName { updateSandboxGroup(id: %q, patch: { name: %q }) { id name } }`, groupID, name))
	}
	stored := func(workspace, id string) string {
		t.Helper()
		g, err := st.SandboxGroup(ctx, workspace, id)
		if err != nil {
			t.Fatal(err)
		}
		return g.Name
	}

	out := rename(session(owner), group.ID, "renamed")
	if got := out["data"].(map[string]any)["updateSandboxGroup"]; !reflect.DeepEqual(got, map[string]any{"id": group.ID, "name": "renamed"}) {
		t.Fatalf("Render's rename = %v, want {id, name: renamed}", out)
	}
	if code := graphqlCode(rename(session(owner), group.ID, "nightly")); code != sandbox.CodeSandboxGroupNameTaken {
		t.Errorf("rename to a taken name = %q, want %s", code, sandbox.CodeSandboxGroupNameTaken)
	}

	// A key without Sandboxes Groups is stopped by the key gate; one with it
	// renames.
	if code := graphqlCode(rename(keyOf(keyRead), group.ID, "by-read-key")); code != core.KeyPermissionDeniedCode {
		t.Errorf("a Sandboxes Read key's rename = %q, want %s", code, core.KeyPermissionDeniedCode)
	}
	if out := rename(keyOf(keyWrite), group.ID, "by-write-key"); graphqlCode(out) != "" {
		t.Errorf("a Sandboxes Read & Write key's rename = %v", out)
	}
	if name := stored(mine.ID, group.ID); name != "by-write-key" {
		t.Fatalf("stored name = %q, want by-write-key", name)
	}

	// A Viewer is refused as the limit update refuses them.
	limit := graphqlDo(t, srv, session(viewer), fmt.Sprintf(`mutation { updateSandboxGroup(id: %q, concurrencyLimit: 2) { id } }`, group.ID))
	if code := graphqlCode(rename(session(viewer), group.ID, "by-viewer")); code != "FORBIDDEN" || code != graphqlCode(limit) {
		t.Errorf("a Viewer's rename = %q, want the limit update's %q", code, graphqlCode(limit))
	}

	// Another workspace's group is an unknown id's not-found, whichever way
	// round.
	unknown := ids.New(ids.SandboxGroup)
	for _, tc := range []struct {
		caller, hidden string
	}{{owner, foreign.ID}, {outsider, group.ID}} {
		missing, hidden := graphqlCode(rename(session(tc.caller), unknown, "x")), graphqlCode(rename(session(tc.caller), tc.hidden, "x"))
		if missing != sandbox.CodeSandboxGroupNotFound || hidden != missing {
			t.Errorf("%s renaming a group it cannot see = %q, an unknown id = %q; want both %s", tc.caller, hidden, missing, sandbox.CodeSandboxGroupNotFound)
		}
	}
	if name := stored(mine.ID, group.ID); name != "by-write-key" {
		t.Fatalf("a refused rename stored %q", name)
	}
	if name := stored(theirs.ID, foreign.ID); name != "theirs" {
		t.Fatalf("a refused rename stored %q in the other workspace", name)
	}
}
