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
	held      bool // for a sync that has not finished
}

// dropUnfinishedCreates deletes the rows of services whose creation stopped
// before their App, which nothing projects and whose name no sync can take.
func (m *moveSync) dropUnfinishedCreates() {
	m.t.Helper()
	if _, err := m.st.Pool.Exec(context.Background(), `DELETE FROM apps WHERE tenant_id = $1 AND creation_pending`, m.owner); err != nil {
		m.t.Fatal(err)
	}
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
	state.in, state.held = m.environmentName(g.EnvironmentID), len(g.SyncHolds) > 0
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
	_, pool, _ := ownerGuardPG(t)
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
	joined := func(production string, group string) file { return file{production: production, rest: group} }
	alone, joins := services(service("api", "")), services(service("api", links))
	for name, tc := range map[string]struct {
		from, to     string // the rules of staging and production
		first, after file
		in, services string // where the group and its services end
		// linked says that a service in production links the group at first, and
		// elsewhere is one the file leaves linked outside production.
		linked    bool
		elsewhere string
		// kept says that the sync changes none of the group's variables, and
		// turned that it also turns production's rules on.
		kept, turned bool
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
		"a group in none that a service there joins": {to: protected, services: "api in production",
			first: joined(alone, group("shared", "before")),
			after: joined(joins, group("shared", "after"))},
		"a group in none that a service joins where protection starts": {to: protected, turned: true, services: "api in production",
			first: joined(alone, group("shared", "before")),
			after: joined(joins, group("shared", "after"))},
		"a group the sync creates in none": {to: protected, services: "api in production",
			first: joined(alone, ""),
			after: joined(joins, group("shared", "after"))},
		"a group in none and a service the sync creates": {to: protected, services: "api in production",
			first: joined("", group("shared", "before")),
			after: joined(joins, group("shared", "after"))},
		"a group in none and a service, both new": {to: protected, services: "api in production",
			first: joined(services(service("jobs", "")), ""),
			after: joined(joins, group("shared", "after"))},
		"a group taken out for a service elsewhere": {to: protected, services: "api in production",
			first: file{staging: indent + group("shared", "before"), production: alone},
			after: joined(joins, "ungrouped:\n  "+group("shared", "after"))},
		"a group taken out of a protected one for a service elsewhere": {from: protected, to: protected, services: "api in production",
			first: file{staging: indent + group("shared", "before"), production: alone},
			after: joined(joins, "ungrouped:\n  "+group("shared", "after"))},
		"a group in none that one service leaves and one joins": {to: protected, services: "api in production, jobs in staging", linked: true, elsewhere: "jobs in staging",
			first: file{production: services(service("api", ""), service("jobs", links)), rest: group("shared", "before")},
			after: file{staging: services(service("jobs", links)), production: joins, rest: group("shared", "after")}},
		"the same with its variables kept": {to: protected, services: "api in production, jobs in staging", linked: true, elsewhere: "jobs in staging", kept: true,
			first: file{production: services(service("api", ""), service("jobs", links)), rest: group("shared", "before")},
			after: file{staging: services(service("jobs", links)), production: joins, rest: group("shared", "before")}},
		"the same with the group not in the file": {to: protected, services: "api in production, jobs in staging", linked: true, elsewhere: "jobs in staging", kept: true,
			first: file{production: services(service("api", ""), service("jobs", links)), rest: group("shared", "before")},
			after: file{staging: services(service("jobs", links)), production: joins}},
		"the same with a service that enters": {to: protected, services: "api in production, jobs in staging", linked: true, elsewhere: "jobs in staging, api in staging", kept: true,
			first: file{staging: joins, production: services(service("jobs", links)), rest: group("shared", "before")},
			after: file{staging: services(service("jobs", links)), production: joins, rest: group("shared", "before")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			manifest := func(f file) string {
				return "projects:\n  - name: shop\n    environments:\n      - name: staging\n" + tc.from + f.staging + "      - name: production\n" + tc.to + f.production + f.rest
			}
			first, second := manifest(tc.first), manifest(tc.after)
			if tc.turned {
				first = strings.Replace(first, tc.to, "", 1)
			}
			// Where the variables the group holds are an Admin's.
			of := map[string]string{}
			switch {
			case tc.linked:
				of["before"] = "production"
			case tc.from != "":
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
					if _, in, ok := strings.Cut(linked, " in "); ok && in != of[s.value] && !strings.Contains(tc.elsewhere, linked) {
						t.Errorf("%s: the group holds %s's variables and links %s", when, of[s.value], linked)
					}
				}
			}
			start := func(t *testing.T) (*moveSync, groupState) {
				t.Helper()
				m := newMoveSync(t, pool)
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
				if tc.kept {
					want.value = "before"
				}
				if tc.to == "" {
					want.open = everyGroupCall
				}
				if s := m.group(); s != want {
					t.Errorf("the next sync leaves\n%+v\nwant\n%+v", s, want)
				}
			}

			var writes []string
			t.Run("every write lands", func(t *testing.T) {
				m, _ := start(t)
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
			if slices.Contains(writes, "variables") == tc.kept {
				t.Fatalf("the sync wrote %v, want the group's variables among them: %t", writes, !tc.kept)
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
					t.Parallel()
					m, was := start(t)
					at(m, func() error { return errors.New("refused") })
					// A deploy the group owes its services may fail without the sync.
					if err := m.sync(second); err == nil && kind != "App" {
						t.Fatal("the sync succeeded")
					}
					s := m.group()
					if holds(t, "then", s); !tc.kept && s.value == was.value && s != was {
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
					t.Parallel()
					m, _ := start(t)
					at(m, func() error { panic("the process stopped") })
					if !m.syncStopped(second) {
						t.Fatal("the sync went on")
					}
					holds(t, "then", m.group())
					m.dropUnfinishedCreates()
					m.project()
					holds(t, "after a projector pass", m.group())
					finish(t, m)
				})
			}
		})
	}
}

// A person who changes a group by hand while a sync links it is judged as after
// the sync: at every step an Admin's change is taken and kept, and a Developer
// links it to no other service. Before the sync's first write, and after one
// whose variables are refused, the group is as open as it was.
func TestAHandEditDuringASyncOfItsGroupPG(t *testing.T) {
	_, pool, _ := ownerGuardPG(t)
	file := func(env, value string) string {
		return "projects:\n  - name: shop\n    environments:\n      - name: staging\n        services: [{type: web, name: jobs, runtime: image, image: {url: docker.io/library/nginx:alpine}}]\n" +
			"      - name: production\n        permissions: {protection: enabled}\n" +
			"        services: [{type: web, name: api, runtime: image, image: {url: docker.io/library/nginx:alpine}, envVars: [" + env + "]}]\n" +
			"envVarGroups: [{name: shared, envVars: [{key: KEY, value: " + value + "}]}]\n"
	}
	first, second := file("", "before"), file("{fromGroup: shared}", "after")
	// call answers one request, with none of the sync's hooks on what it writes.
	call := func(m *moveSync, admin bool, method, path, body string) int {
		t.Helper()
		was, onWrite, landed := m.role.admin, m.onWrite, m.landed
		m.role.admin, m.onWrite, m.landed = admin, nil, nil
		defer func() { m.role.admin, m.onWrite, m.landed = was, onWrite, landed }()
		rec, mux := httptest.NewRecorder(), m.srv.restHandler(authRegistrar())
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(core.WithIdentity(context.Background(), m.id)))
		return rec.Code
	}
	start := func(t *testing.T) (m *moveSync, group, jobs string) {
		t.Helper()
		m = newMoveSync(t, pool)
		if err := m.sync(first); err != nil {
			t.Fatal(err)
		}
		groups, err := m.groups.ListEnvGroups(context.Background(), m.owner)
		if err != nil || len(groups) != 1 {
			t.Fatalf("groups = %+v, %v", groups, err)
		}
		if err := m.st.Pool.QueryRow(context.Background(), `SELECT id FROM apps WHERE tenant_id = $1 AND name = 'jobs'`, m.owner).Scan(&jobs); err != nil {
			t.Fatal(err)
		}
		return m, "/v1/env-groups/" + groups[0].ID, jobs
	}
	t.Run("while it writes", func(t *testing.T) {
		t.Parallel()
		m, group, jobs := start(t)
		edits := 0
		m.landed = func(kind string) {
			if m.groups.saving {
				return
			}
			edits++
			if code := call(m, true, http.MethodPut, group+"/env-vars/MINE", fmt.Sprintf(`{"value":"%d"}`, edits)); code != http.StatusOK {
				t.Errorf("after write %d (%s) an Admin's change = %d", edits, kind, code)
			}
			if code := call(m, false, http.MethodPost, group+"/services/"+jobs, ""); code != http.StatusForbidden {
				t.Errorf("after write %d (%s) a Developer's link = %d, want 403", edits, kind, code)
			}
		}
		if err := m.sync(second); err != nil {
			t.Fatal(err)
		}
		m.landed = nil
		if s := m.group(); edits < 3 || s != (groupState{value: "after", services: "api in production"}) {
			t.Errorf("after %d changes by hand the sync leaves %+v", edits, s)
		}
		for path, data := range m.values.memSecretStore.m {
			if strings.HasSuffix(path, "/env") && data["KEY"] == "after" && data["MINE"] != fmt.Sprint(edits) {
				t.Errorf("the last change by hand reads %q, want %d", data["MINE"], edits)
			}
		}
	})
	t.Run("after refused variables", func(t *testing.T) {
		t.Parallel()
		m, group, jobs := start(t)
		refused := false
		m.onWrite = func(kind string) error {
			if kind != "variables" || refused {
				return nil // what takes them back
			}
			refused = true
			return errors.New("refused")
		}
		if err := m.sync(second); err == nil {
			t.Fatal("the sync succeeded")
		}
		m.onWrite = nil
		if code := call(m, false, http.MethodPut, group+"/env-vars/MINE", `{"value":"x"}`); code != http.StatusOK {
			t.Errorf("a Developer's change = %d", code)
		}
		if code := call(m, false, http.MethodPost, group+"/services/"+jobs, ""); code != http.StatusOK {
			t.Errorf("a Developer's link = %d", code)
		}
	})
}

// A sync that fails leaves a group held only while nothing it wrote keeps the
// group to Admins: not once its link to a service there has landed.
func TestAFailedSyncHoldsAGroupUntilItIsLinkedPG(t *testing.T) {
	_, pool, _ := ownerGuardPG(t)
	const image = "runtime: image, image: {url: docker.io/library/nginx:alpine}"
	file := func(services, value string) string {
		return "projects:\n  - name: shop\n    environments:\n      - name: production\n        permissions: {protection: enabled}\n" +
			"        services: [" + services + "]\nenvVarGroups: [{name: shared, envVars: [{key: KEY, value: " + value + "}]}]\n"
	}
	first := file("{type: web, name: api, "+image+"}", "before")
	second := file("{type: web, name: api, "+image+", envVars: [{fromGroup: shared}]}, {type: web, name: worker, "+image+"}", "after")
	for refused, want := range map[string]groupState{
		"App":     {value: "after", held: true},
		"new App": {value: "after", services: "api in production"},
	} {
		t.Run(refused, func(t *testing.T) {
			t.Parallel()
			m := newMoveSync(t, pool)
			if err := m.sync(first); err != nil {
				t.Fatal(err)
			}
			m.onWrite = func(kind string) error {
				if kind == refused {
					return errors.New("refused")
				}
				return nil
			}
			if err := m.sync(second); err == nil {
				t.Fatal("the sync succeeded")
			}
			if s := m.group(); s != want {
				t.Errorf("the sync leaves\n%+v\nwant\n%+v", s, want)
			}
		})
	}
}
