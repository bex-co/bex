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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// movingGroups is the group store with a sync's writes watched. A save of a
// group's variables is one write, which lands when its lock is released.
type movingGroups struct {
	envgroups.GroupStore
	m      *moveSync
	saving bool
}

func (g *movingGroups) WithEnvGroupContentLock(ctx context.Context, id string, fn func(context.Context) error) error {
	if g.saving {
		return g.GroupStore.WithEnvGroupContentLock(ctx, id, fn)
	}
	g.saving = true
	err := g.GroupStore.WithEnvGroupContentLock(ctx, id, fn)
	g.saving = false
	if err == nil && g.m.landed != nil {
		g.m.landed("variables")
	}
	return err
}

func (g *movingGroups) UpdateEnvGroupMeta(ctx context.Context, next store.EnvGroup) (updated store.EnvGroup, err error) {
	err = g.m.write("group", func() (err error) {
		updated, err = g.GroupStore.UpdateEnvGroupMeta(ctx, next)
		return err
	})
	return updated, err
}

func (g *movingGroups) InsertEnvGroup(ctx context.Context, next store.EnvGroup) (inserted store.EnvGroup, err error) {
	err = g.m.write("group", func() (err error) {
		inserted, err = g.GroupStore.InsertEnvGroup(ctx, next)
		return err
	})
	return inserted, err
}

// movingValues is the variable store with the writes of a group's variables
// decided.
type movingValues struct {
	*memSecretStore
	m *moveSync
}

func (v *movingValues) Put(ctx context.Context, path string, data map[string]string) error {
	if strings.HasPrefix(path, "env-groups/") && strings.HasSuffix(path, "/env") && v.m.onWrite != nil {
		if err := v.m.onWrite("variables"); err != nil {
			return err
		}
	}
	return v.memSecretStore.Put(ctx, path, data)
}

// groupState is where group shared is, what it holds, and which calls for that
// a Developer is answered.
type groupState struct {
	in, value string
	services  string // those that link it, each with where its row is
	open      string
}

const everyGroupCall = "REST group, REST read, REST write, GraphQL read, GraphQL write, MCP write"

func (m *moveSync) group() (state groupState) {
	m.t.Helper()
	ctx := context.Background()
	groups, err := m.groups.ListEnvGroups(ctx, m.owner)
	if err != nil {
		m.t.Fatal(err)
	}
	i := slices.IndexFunc(groups, func(g store.EnvGroup) bool { return g.Name == "shared" })
	if i < 0 {
		return groupState{}
	}
	g := groups[i]
	state.in = m.environmentName(g.EnvironmentID)
	for path, data := range m.values.memSecretStore.m {
		if strings.HasSuffix(path, "env-groups/"+g.ID+"/env") {
			state.value = data["KEY"]
		}
	}
	var list appv1alpha1.AppList
	if err := m.inner.List(ctx, &list, client.MatchingLabels{core.LabelTenant: m.owner}); err != nil {
		m.t.Fatal(err)
	}
	var services []string
	for i := range list.Items {
		a := &list.Items[i]
		if refs, _ := rollout.EffectiveGroupSecrets(a); !slices.Contains(refs, g.ID+"-env") {
			continue
		}
		row, err := m.st.GetApp(ctx, a.Labels[core.LabelAppID])
		if err != nil {
			m.t.Fatal(err)
		}
		services = append(services, a.Labels[core.LabelServiceName]+" in "+m.environmentName(row.EnvironmentID))
	}
	slices.Sort(services)
	state.services = strings.Join(services, ", ")

	admin, onWrite, landed := m.role.admin, m.onWrite, m.landed
	m.role.admin, m.onWrite, m.landed = false, nil, nil
	defer func() { m.role.admin, m.onWrite, m.landed = admin, onWrite, landed }()
	rest := func(method, path, body string) (bool, string) {
		rec, mux := httptest.NewRecorder(), m.srv.restHandler(authRegistrar())
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(core.WithIdentity(ctx, m.id)))
		return rec.Code == http.StatusOK, rec.Body.String()
	}
	graphql := func(query string) bool { return graphqlDo(m.t, m.srv, m.id, query)["errors"] == nil }
	// Each write gives the group the value it has, which changes nothing.
	value := fmt.Sprintf(`"value":%q`, state.value)
	_, group := rest(http.MethodGet, "/v1/env-groups/"+g.ID, "")
	read, _ := rest(http.MethodGet, "/v1/env-groups/"+g.ID+"/env-vars/KEY", "")
	written, _ := rest(http.MethodPut, "/v1/env-groups/"+g.ID+"/env-vars/KEY", "{"+value+"}")
	var open []string
	for _, call := range []struct {
		name     string
		answered bool
	}{
		{"REST group", strings.Contains(group, value)},
		{"REST read", read},
		{"REST write", written},
		{"GraphQL read", graphql(fmt.Sprintf(`{envGroupVar(id:%q,key:"KEY"){value}}`, g.ID))},
		{"GraphQL write", graphql(fmt.Sprintf(`mutation{setEnvGroupVar(id:%q,key:"KEY",value:%q)}`, g.ID, state.value))},
		{"MCP write", !mcpCall(m.t, m.srv, m.id, "set_env_group_var", map[string]any{"workspaceId": m.owner, "id": g.ID, "key": "KEY", "value": state.value}).IsError},
	} {
		if call.answered {
			open = append(open, call.name)
		}
	}
	state.open = strings.Join(open, ", ")
	return state
}

// A Blueprint sync that changes an environment group and moves it, or services
// that link it, keeps its variables to the Admins of every environment they are
// for. After every write, and after a projector pass there, a Developer is
// answered on no surface while the group holds a protected environment's
// variables, and no service outside that environment runs with them. A sync
// whose write of the variables is refused leaves the group as it was, one that
// is stopped anywhere leaves it so that the same holds, and the next one
// finishes the move.
func TestASyncMovesAGroupWithItsVariablesPG(t *testing.T) {
	ownerGuardPG(t) // without a database every subtest skips, and none writes
	const protected = "        permissions: {protection: enabled}\n"
	group := func(name, value string) string {
		return "envVarGroups: [{name: " + name + ", envVars: [{key: KEY, value: " + value + "}]}]\n"
	}
	service := func(name, env string) string {
		return "{type: web, name: " + name + ", runtime: image, image: {url: docker.io/library/nginx:alpine}, envVars: [" + env + "]}"
	}
	services := func(list ...string) string { return "        services: [" + strings.Join(list, ", ") + "]\n" }
	const indent, links = "        ", "{fromGroup: shared}"
	both := services(service("api", links), service("jobs", links))
	const movedBoth = "api in production, jobs in production"
	// Each file's staging, production, and what is in neither.
	type file struct{ staging, production, rest string }
	for name, tc := range map[string]struct {
		from, to     string // the rules of staging and production
		first, after file
		in, services string // where the group and its services end
	}{
		"into a protected environment": {to: protected, in: "production", services: movedBoth,
			first: file{staging: indent + group("shared", "before") + both},
			after: file{production: indent + group("shared", "after") + both}},
		"out of a protected environment": {from: protected, in: "production", services: movedBoth,
			first: file{staging: indent + group("shared", "before") + both},
			after: file{production: indent + group("shared", "after") + both}},
		"a group no service links": {to: protected, in: "production",
			first: file{staging: indent + group("shared", "before")},
			after: file{production: indent + group("shared", "after")}},
		"a group the sync creates": {to: protected, in: "production", services: movedBoth,
			first: file{staging: services(service("api", ""), service("jobs", ""))},
			after: file{production: indent + group("shared", "after") + both}},
		"a group its services join": {to: protected, in: "production", services: movedBoth,
			first: file{staging: indent + group("shared", "before") + services(service("api", ""), service("jobs", ""))},
			after: file{production: indent + group("shared", "after") + both}},
		"a group that stays in none": {to: protected, services: movedBoth,
			first: file{staging: both, rest: group("shared", "before")},
			after: file{production: both, rest: group("shared", "after")}},
		"a group with a service there already": {to: protected, in: "production", services: movedBoth,
			first: file{staging: services(service("api", links)), production: services(service("jobs", links)), rest: "ungrouped:\n  " + group("shared", "before")},
			after: file{production: indent + group("shared", "after") + both}},
	} {
		t.Run(name, func(t *testing.T) {
			manifest := func(f file) string {
				return "projects:\n  - name: shop\n    environments:\n      - name: staging\n" + tc.from + f.staging + "      - name: production\n" + tc.to + f.production + f.rest
			}
			first, second := manifest(tc.first), manifest(tc.after)
			// Where the variables the group holds are an Admin's.
			of := map[string]string{}
			if tc.from != "" {
				of["before"] = "staging"
			}
			if tc.to != "" {
				of["after"] = "production"
			}
			holds := func(t *testing.T, when string, s groupState) {
				t.Helper()
				if of[s.value] == "" {
					return
				}
				if s.open != "" {
					t.Errorf("%s: the group in %q holds %s's variables and answers a Developer %s", when, s.in, of[s.value], s.open)
				}
				for _, linked := range strings.Split(s.services, ", ") {
					if _, in, ok := strings.Cut(linked, " in "); ok && in != of[s.value] {
						t.Errorf("%s: the group holds %s's variables and links %s", when, of[s.value], linked)
					}
				}
			}
			start := func(t *testing.T) (*moveSync, groupState) {
				t.Helper()
				m := newMoveSync(t)
				if err := m.sync(first); err != nil {
					t.Fatal(err)
				}
				m.project()
				was := m.group()
				holds(t, "at first", was)
				return m, was
			}
			finish := func(t *testing.T, m *moveSync) {
				t.Helper()
				m.onWrite, m.landed = nil, nil
				if err := m.sync(second); err != nil {
					t.Fatalf("the next sync = %v", err)
				}
				m.project()
				want := groupState{in: tc.in, value: "after", services: tc.services}
				if tc.to == "" {
					want.open = everyGroupCall
				}
				if s := m.group(); s != want {
					t.Errorf("the next sync leaves\n%+v\nwant\n%+v", s, want)
				}
			}

			var writes []string
			ran := false
			t.Run("every write lands", func(t *testing.T) {
				m, _ := start(t)
				ran = true
				m.onWrite = func(kind string) error { writes = append(writes, kind); return nil }
				m.landed = func(kind string) {
					if m.groups.saving {
						return // every read of the group waits for the save
					}
					when := fmt.Sprintf("write %d (%s)", len(writes), kind)
					holds(t, when, m.group())
					m.project()
					holds(t, when+" and a projector pass", m.group())
				}
				if err := m.sync(second); err != nil {
					t.Fatal(err)
				}
				finish(t, m)
			})
			if !ran {
				return // start skipped the subtest: no database to sync into
			}
			if !slices.Contains(writes, "variables") {
				t.Fatalf("the sync wrote %v, want the group's variables among them", writes)
			}
			for n, kind := range writes {
				at := func(m *moveSync, do func() error) {
					write := 0
					m.onWrite = func(string) error {
						if write++; write == n+1 {
							return do()
						}
						return nil
					}
				}
				t.Run(fmt.Sprintf("write %d (%s) refused", n+1, kind), func(t *testing.T) {
					m, was := start(t)
					at(m, func() error { return errors.New("refused") })
					// A deploy the group owes its services may fail without the sync.
					if err := m.sync(second); err == nil && kind != "App" {
						t.Fatal("the sync succeeded")
					}
					s := m.group()
					if holds(t, "then", s); s.value == was.value && s != was {
						t.Errorf("the group is left\n%+v\nwant\n%+v", s, was)
					}
					m.project()
					holds(t, "after a projector pass", m.group())
					finish(t, m)
				})
				if kind == "variables" {
					continue // envgroups' recovery tests stop a save halfway
				}
				t.Run(fmt.Sprintf("stopped at write %d (%s)", n+1, kind), func(t *testing.T) {
					m, _ := start(t)
					at(m, func() error { panic("the process stopped") })
					if !m.syncStopped(second) {
						t.Fatal("the sync went on")
					}
					holds(t, "then", m.group())
					m.project()
					holds(t, "after a projector pass", m.group())
					finish(t, m)
				})
			}
		})
	}
}
