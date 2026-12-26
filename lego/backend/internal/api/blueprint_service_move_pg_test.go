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
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// moveSync is a Blueprint sync that moves service api between shop/staging and
// shop/production on real Postgres, with a projector pass and a look at every
// surface after each of its writes.
type moveSync struct {
	t     *testing.T
	st    *store.PGStore
	srv   *Server
	inner client.Client
	owner string
	id    core.Identity
	role  *placementRoleChecker

	appWrites, rowWrites int             // of api, by the sync that runs
	onApp, onRow         func(int) error // decide each before it lands
	after                func(when string)

	// Each write of any service's App or row, a new one's included, of a group or
	// its variables, of a Postgres or Key Value, or of the environments' own
	// settings is decided by onWrite before it lands and looked at by landed after.
	onWrite func(kind string) error
	landed  func(kind string)
	groups  *movingGroups
	values  *movingValues
}

// movingRows is the store with the sync's row writes observed.
type movingRows struct {
	*store.PGStore
	m *moveSync
}

func (r movingRows) SetAppEnvironment(ctx context.Context, appID, projectID, environmentID string, exit core.EnvironmentExitGuard) (*core.ServiceMove, error) {
	r.m.rowWrites++
	if r.m.onRow != nil {
		if err := r.m.onRow(r.m.rowWrites); err != nil {
			return nil, err
		}
	}
	var move *core.ServiceMove
	err := r.m.write("row", func() (err error) {
		move, err = r.PGStore.SetAppEnvironment(ctx, appID, projectID, environmentID, exit)
		return err
	})
	if err == nil && r.m.after != nil {
		r.m.after(fmt.Sprintf("row write %d", r.m.rowWrites))
	}
	return move, err
}

func (r movingRows) CreateApp(ctx context.Context, a store.App) (created store.App, err error) {
	err = r.m.write("new row", func() (err error) {
		created, err = r.PGStore.CreateApp(ctx, a)
		return err
	})
	return created, err
}

// RunGroupingTx is a sync's write of the environments' own settings, which
// lands when the transaction commits.
func (r movingRows) RunGroupingTx(ctx context.Context, fn func(store.GroupingStore) error) error {
	settings := &movingSettings{m: r.m}
	err := r.PGStore.RunGroupingTx(ctx, func(groups store.GroupingStore) error {
		settings.GroupingStore = groups
		return fn(settings)
	})
	if err == nil && settings.written && r.m.landed != nil {
		r.m.landed("settings")
	}
	return err
}

type movingSettings struct {
	store.GroupingStore
	m       *moveSync
	written bool
}

func (s *movingSettings) UpdateEnvironmentACL(ctx context.Context, id string, patch store.EnvironmentACLPatch) (before, after store.Environment, err error) {
	if !s.written && s.m.onWrite != nil {
		if err := s.m.onWrite("settings"); err != nil {
			return before, after, err
		}
	}
	s.written = true
	return s.GroupingStore.UpdateEnvironmentACL(ctx, id, patch)
}

// newMoveSync starts in a workspace, a cluster and a store of its own, so the
// cases of a test run side by side: their time is round trips to Postgres, and
// one store holds the locks of two workspaces at most.
func newMoveSync(t *testing.T, pool *pgxpool.Pool) *moveSync {
	t.Helper()
	st := store.NewPGStore(pool)
	owner, err := st.CreateWorkspace(context.Background(), "service-move-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })
	m := &moveSync{
		t: t, st: st, inner: fakeClientOn(newTestScheme()), owner: owner.ID, role: &placementRoleChecker{admin: true},
		id: core.Identity{Subject: "client-1", Method: "session"},
	}
	m.groups = &movingGroups{GroupStore: st, m: m}
	m.values = &movingValues{memSecretStore: newMemSecretStore(), m: m}
	base := serverBase(t, st)
	base.Authz, base.KeyCreators = m.role, coretest.KeyCreators{"client-1": "identity-1"}
	base.Workspace = coretest.Workspaces{owner.ID} // each call asks several times
	base.Client = interceptor.NewClient(m.inner.(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			created := func() error { return cl.Create(ctx, obj, opts...) }
			var how client.CreateOptions
			how.ApplyOptions(opts)
			if _, ok := obj.(*appv1alpha1.App); !ok || len(how.DryRun) > 0 {
				return created()
			}
			return m.write("new App", created)
		},
		Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			patched := func() error { return cl.Patch(ctx, obj, patch, opts...) }
			switch obj.(type) {
			case *appv1alpha1.Database:
				return m.write("Postgres", patched)
			case *appv1alpha1.KeyValue:
				return m.write("Key Value", patched)
			}
			a, ok := obj.(*appv1alpha1.App)
			if !ok {
				return patched()
			}
			write := func() error { return m.write("App", patched) }
			if a.Labels[core.LabelServiceName] != "api" {
				return write()
			}
			m.appWrites++
			if m.onApp != nil {
				if err := m.onApp(m.appWrites); err != nil {
					return err
				}
			}
			err := write()
			if err == nil && m.after != nil {
				m.after(fmt.Sprintf("App write %d", m.appWrites))
			}
			return err
		},
	})
	_, m.srv = serverWith(t, base, Deps{
		WorkspaceStore: ownRows{PGStore: st, owner: owner.ID}, Store: movingRows{st, m}, ProjectsStore: st, EnvironmentsStore: st, AppPlacements: st,
		Secrets: m.values, EnvGroupsStore: m.groups,
	})
	return m
}

// write runs one write under onWrite and landed.
func (m *moveSync) write(kind string, run func() error) error {
	if m.onWrite != nil {
		if err := m.onWrite(kind); err != nil {
			return err
		}
	}
	err := run()
	if err == nil && m.landed != nil {
		m.landed(kind)
	}
	return err
}

func (m *moveSync) sync(manifest string) error {
	m.appWrites, m.rowWrites = 0, 0
	_, err := m.srv.Apps.DeployStack(core.WithIdentity(context.Background(), m.id), apps.DeployRequest{OwnerID: m.owner, Manifest: manifest})
	return err
}

// syncStopped runs one sync that ends, as its process would, where a hook
// panics: nothing it would do after a refusal runs.
func (m *moveSync) syncStopped(manifest string) (stopped bool) {
	defer func() { stopped = recover() != nil }()
	_ = m.sync(manifest)
	return false
}

// project runs one projector pass.
func (m *moveSync) project() {
	m.t.Helper()
	if err := store.NewReconciler(m.inner, ownRows{PGStore: m.st, owner: m.owner}).ReconcileOnce(context.Background()); err != nil {
		m.t.Errorf("projector pass: %v", err)
	}
}

// serviceState is where api is and what a Developer reads of it.
type serviceState struct {
	row, label, isolation string // environment names; isolation is the label's
	value                 string // DB_URL in its App
	rest, graphql, mcp    string // the variables each surface answers, "" for a refusal
	groupLinks            bool   // the group production has links it
}

func (m *moveSync) app() *appv1alpha1.App {
	m.t.Helper()
	var list appv1alpha1.AppList
	if err := m.inner.List(context.Background(), &list, client.MatchingLabels{core.LabelTenant: m.owner}); err != nil || len(list.Items) != 1 {
		m.t.Fatalf("%d Apps, %v", len(list.Items), err)
	}
	return &list.Items[0]
}

func (m *moveSync) environmentName(environmentID string) string {
	m.t.Helper()
	if environmentID == "" {
		return ""
	}
	e, err := m.st.GetEnvironment(context.Background(), environmentID)
	if err != nil {
		m.t.Fatal(err)
	}
	return e.Name
}

func (m *moveSync) look() serviceState {
	m.t.Helper()
	ctx, a := context.Background(), m.app()
	service := a.Labels[core.LabelAppID]
	row, err := m.st.GetApp(ctx, service)
	if err != nil {
		m.t.Fatal(err)
	}
	name := m.environmentName
	s := serviceState{row: name(row.EnvironmentID), label: name(a.Labels[core.LabelEnvironment]), isolation: name(a.Labels[core.LabelNetworkIsolation]), value: a.Spec.Env[0].Value}
	admin := m.role.admin
	m.role.admin = false
	defer func() { m.role.admin = admin }()
	rest := func(path string) string {
		rec, mux := httptest.NewRecorder(), m.srv.restHandler(authRegistrar())
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(core.WithIdentity(ctx, m.id)))
		if rec.Code != http.StatusOK {
			return ""
		}
		return rec.Body.String()
	}
	s.rest = regexp.MustCompile(`"revision":"[^"]*",?`).ReplaceAllString(rest("/v1/services/"+service+"/env-vars"), "")
	if out := graphqlDo(m.t, m.srv, m.id, fmt.Sprintf(`{envVars(serviceId:%q){envVar{key value}}}`, service)); out["errors"] == nil {
		s.graphql = fmt.Sprint(out["data"])
	}
	if res := mcpCall(m.t, m.srv, m.id, "list_env_vars", map[string]any{"serviceId": service}); !res.IsError {
		s.mcp = regexp.MustCompile(`"revision":"[^"]*",?`).ReplaceAllString(mcpText(res), "")
	}
	s.groupLinks = strings.Contains(rest("/v1/env-groups?ownerId="+m.owner), service)
	return s
}

// A Blueprint sync that moves a service gives it its new environment and the
// file's settings for it as one. After every write, and after a projector pass
// there, the service is in the environment whose settings it has, isolated as
// that one is, and a Developer reads what a protected environment holds on no
// surface. A sync whose write is refused leaves the service as it was, one that
// is stopped anywhere leaves it so that the same holds, and the next one
// finishes the move.
func TestASyncMovesAServiceWithItsSettingsPG(t *testing.T) {
	_, pool, _ := ownerGuardPG(t)
	const (
		protected = "        permissions: {protection: enabled}\n"
		isolated  = "        networking: {isolation: enabled}\n"
		group     = "        envVarGroups: [{name: shared, envVars: [{key: SHARED, value: x}]}]\n"
	)
	service := func(env string) string {
		return "        services: [{type: web, name: api, runtime: image, image: {url: docker.io/library/nginx:alpine}, envVars: [" + env + "]}]\n"
	}
	file := func(staging, production string) string {
		return "projects:\n  - name: shop\n    environments:\n      - name: staging\n" + staging + "      - name: production\n" + production
	}
	before := service("{key: DB_URL, value: before}")
	// The new place also has a variable seeded into the store and a group of its own.
	after := service("{key: DB_URL, value: after}, {key: TOKEN, generateValue: true}, {fromGroup: shared}")
	for name, tc := range map[string]struct {
		from, to string // the rules of staging and production
	}{
		"into an isolated environment":                {to: isolated},
		"from a protected into an isolated":           {from: protected, to: isolated},
		"from an isolated into a protected":           {from: isolated, to: protected},
		"into a protected and isolated environment":   {to: protected + isolated},
		"out of a protected and isolated environment": {from: protected + isolated},
		"between two protected environments":          {from: protected, to: protected},
		"between two others":                          {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			first, second := file(tc.from+before, tc.to+group), file(tc.from, tc.to+group+after)
			rules := map[string]string{"staging": tc.from, "production": tc.to}
			holds := func(when string, s serviceState) {
				t.Helper()
				settings := map[string]string{"before": "staging", "after": "production"}[s.value]
				if s.label != settings {
					t.Errorf("%s: the App is in %s with %s's settings", when, s.label, settings)
				}
				if isolation := strings.Contains(rules[s.label], "isolation"); isolation != (s.isolation == s.label) || !isolation && s.isolation != "" {
					t.Errorf("%s: the App in %s is isolated with %q", when, s.label, s.isolation)
				}
				for surface, read := range map[string]string{"REST": s.rest, "GraphQL": s.graphql, "MCP": s.mcp} {
					if strings.Contains(rules["staging"], "protection") && strings.Contains(read, "before") ||
						strings.Contains(rules["production"], "protection") && (strings.Contains(read, "after") || strings.Contains(read, "TOKEN")) {
						t.Errorf("%s: %s answers a Developer %s", when, surface, read)
					}
				}
			}
			start := func(t *testing.T) (*moveSync, serviceState) {
				t.Helper()
				m := newMoveSync(t, pool)
				if err := m.sync(first); err != nil {
					t.Fatal(err)
				}
				m.project()
				was := m.look()
				if was.row != "staging" || was.label != "staging" {
					t.Fatalf("api starts in %+v", was)
				}
				holds("at first", was)
				return m, was
			}
			finish := func(t *testing.T, m *moveSync, when string) {
				t.Helper()
				m.onApp, m.onRow = nil, nil
				if err := m.sync(second); err != nil {
					t.Fatalf("%s: the next sync = %v", when, err)
				}
				m.project()
				s := m.look()
				if s.row != "production" || s.label != "production" || s.value != "after" || m.app().Annotations[core.AnnotServiceMove] != "" {
					t.Errorf("%s: the next sync leaves api in %+v", when, s)
				}
				holds(when+", and synced again", s)
			}

			m, _ := start(t)
			m.after = func(when string) {
				holds(when, m.look())
				m.project()
				holds(when+" and a projector pass", m.look())
			}
			if err := m.sync(second); err != nil {
				t.Fatal(err)
			}
			appWrites, rowWrites := m.appWrites, m.rowWrites
			m.after = nil
			finish(t, m, "a sync nothing refused")
			if appWrites == 0 || rowWrites == 0 {
				t.Fatalf("the sync wrote the App %d times and the row %d times", appWrites, rowWrites)
			}

			for _, w := range []struct {
				kind   string
				writes int
				set    func(*moveSync, func(int) error)
			}{
				{"App", appWrites, func(m *moveSync, fn func(int) error) { m.onApp = fn }},
				{"row", rowWrites, func(m *moveSync, fn func(int) error) { m.onRow = fn }},
			} {
				for n := 1; n <= w.writes; n++ {
					when := fmt.Sprintf("%s write %d refused", w.kind, n)
					m, was := start(t)
					w.set(m, func(write int) error {
						if write == n {
							return errors.New("refused")
						}
						return nil
					})
					if err := m.sync(second); err == nil {
						t.Fatalf("%s: the sync succeeded", when)
					}
					landed := m.look()
					if holds(when, landed); landed.value == "before" && landed != was {
						t.Errorf("%s: api is left in\n%+v\nwant\n%+v", when, landed, was)
					}
					m.project()
					holds(when+", and a projector pass", m.look())
					finish(t, m, when)

					when = fmt.Sprintf("stopped at %s write %d", w.kind, n)
					m, _ = start(t)
					w.set(m, func(write int) error {
						if write == n {
							panic("the process stopped")
						}
						return nil
					})
					if !m.syncStopped(second) {
						t.Fatalf("%s: the sync went on", when)
					}
					holds(when, m.look())
					m.project()
					holds(when+", and a projector pass", m.look())
					finish(t, m, when)
				}
			}
		})
	}
}
