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

package envgroups

import (
	"context"
	"net/http"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render's envGroup omits envVars and secretFiles "if the caller doesn't have
// the permission to read the environment group's secret values". On bex a
// group's variable keys, secret-file names and revision follow that permission
// on REST, MCP and GraphQL alike, for every kind of caller; a scoped API key's
// grant is scoped_key_names_test.go's.

// appCtx is a person's connected app holding scopes.
func appCtx(scopes string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: "tester", ClientID: "app", Method: core.MethodOAuth2, Human: true, CanonicalScopes: scopes,
	})
}

// readGroup reads id on every surface that answers a group.
func (a *groupAnswers) readGroup(id string) {
	a.t.Helper()
	a.rest(http.MethodGet, "/v1/env-groups/"+id, "")
	a.tool("get_env_group", map[string]any{"id": id})
	a.tool("list_env_groups", map[string]any{})
	a.graphql(`{ envGroup(id: "` + id + `") ` + groupFields + ` }`)
	a.graphql(`{ envGroups ` + groupFields + ` }`)
	a.graphql(`{ envGroups(limit: 5) ` + groupFields + ` }`)
}

// renameGroup gives id its own name again, a write whose answer is the group.
func (a *groupAnswers) renameGroup(id string) {
	a.t.Helper()
	a.rest(http.MethodPatch, "/v1/env-groups/"+id, `{"name":"prod-secrets"}`)
	a.tool("rename_env_group", map[string]any{"id": id, "name": "prod-secrets"})
	a.graphql(`mutation { renameEnvGroup(id: "` + id + `", name: "prod-secrets") ` + groupFields + ` }`)
}

func TestAGroupNamesItsContentsOnlyToACallerWhoMayReadThem(t *testing.T) {
	callers := []struct {
		name  string
		ctx   context.Context
		authz core.Checker
		// reads is whether the caller may read the values of a group outside
		// every protected environment, and of one an Admin's alone.
		reads, readsProtected bool
		writes                bool
	}{
		{name: "admin", ctx: testCtx(), reads: true, readsProtected: true, writes: true},
		{name: "developer", ctx: testCtx(), authz: developer, reads: true, writes: true},
		{name: "viewer", ctx: testCtx(), authz: viewer{}},
		{name: "app with bex.read", ctx: appCtx("bex.read")},
		{name: "app with bex.read and bex.sensitive", ctx: appCtx("bex.read bex.sensitive"), authz: developer, reads: true},
		{name: "app with bex.read and bex.write", ctx: appCtx("bex.read bex.write"), writes: true},
	}
	for _, caller := range callers {
		for scopeName, scope := range groupScopes {
			for _, protected := range []bool{true, false} {
				name := caller.name + "/" + scopeName + "/unprotected"
				want := caller.reads
				if protected {
					name = caller.name + "/" + scopeName + "/protected"
					want = caller.readsProtected
				}
				t.Run(name, func(t *testing.T) {
					svc, group := protectedGroup(t, scope, protected, caller.authz)
					a := newGroupAnswers(t, svc, caller.ctx)
					a.readGroup(group.ID)
					if caller.writes {
						a.renameGroup(group.ID)
					}
					if want {
						a.shows()
					} else {
						a.withholds()
					}

					// The dashboard takes the reason the names are missing from
					// envGroupActions, so its row says the same.
					acts, err := svc.ActionCapabilities(caller.ctx, group.ID)
					if err != nil {
						t.Fatal(err)
					}
					for _, act := range acts {
						if act.Action == core.ActionViewEnvVars && (act.Outcome == core.DecisionAllowed) != want {
							t.Errorf("%s = %+v while the names are shown = %t", act.Action, act, want)
						}
					}
				})
			}
		}
	}
}

// A protection that cannot be read withholds the names from a caller it could
// refuse, and an Admin, whom it never refuses, does not depend on it.
func TestAGroupKeepsItsNamesWhenItsProtectionCannotBeRead(t *testing.T) {
	names := func(t *testing.T, authz core.Checker) *groupAnswers {
		svc, group := protectedGroup(t, prodEnv, true, authz)
		svc.Protection = failingProtection{}
		a := newGroupAnswers(t, svc, testCtx())
		a.tool("get_env_group", map[string]any{"id": group.ID})
		a.tool("list_env_groups", map[string]any{})
		a.graphql(`{ envGroup(id: "` + group.ID + `") ` + groupFields + ` }`)
		a.graphql(`{ envGroups ` + groupFields + ` }`)
		return a
	}
	t.Run("developer", func(t *testing.T) { names(t, developer).withholds() })
	t.Run("admin", func(t *testing.T) { names(t, nil).shows() })
}

// One list asks each environment and each linked service once, however many
// groups share them.
func TestAListReadsWhatItsGroupsShareOnce(t *testing.T) {
	svc, _ := protectedGroup(t, "", false, nil)
	for _, name := range []string{"second", "third"} {
		if _, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: name, ServiceIDs: []string{"web"}}); err != nil {
			t.Fatal(err)
		}
	}
	svc.Authz = developer
	asked := 0
	svc.ServiceEnvironment = func(context.Context, string) (string, error) {
		asked++
		return prodEnv, nil
	}
	groups, err := svc.ListEnvGroups(testCtx(), "")
	if err != nil || len(groups) != 3 {
		t.Fatalf("list = %d groups (%v), want 3", len(groups), err)
	}
	shown := svc.namesShown(testCtx())
	for _, g := range groups {
		if !shown(g) {
			t.Errorf("group %s hides its names from a Developer outside a protected environment", g.Name)
		}
	}
	if asked != 1 {
		t.Errorf("the linked service's environment was read %d times, want once", asked)
	}
}
