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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/environments"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// callSteps counts what a bex-api asks of the cluster, of its environments
// table and of its workspaces' IP rules, and runs change once, at the step
// named. With breaks, the next read of an environment or of a workspace's rules
// then fails.
type callSteps struct {
	taken, at int
	change    func()
	breaks    bool
	broken    bool
}

func (s *callSteps) step() {
	if s.taken++; s.taken == s.at {
		s.change()
		s.broken = s.breaks
	}
}

// read takes a step before a read, or fails it.
func (s *callSteps) read() error {
	s.step()
	if s.broken {
		s.broken = false
		return errors.New("connection reset")
	}
	return nil
}

func (s *callSteps) cluster(cl client.Client) client.Client {
	return interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			s.step()
			return cl.Get(ctx, key, obj, opts...)
		},
		List: func(ctx context.Context, cl client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			s.step()
			return cl.List(ctx, list, opts...)
		},
		Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			s.step()
			return cl.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			s.step()
			return cl.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			s.step()
			return cl.Patch(ctx, obj, patch, opts...)
		},
	})
}

// steppedEnvironments is an environments table that takes a step around each
// read of a row and each membership write.
type steppedEnvironments struct {
	*store.PGStore
	steps *callSteps
}

func (s steppedEnvironments) GetEnvironment(ctx context.Context, id string) (store.Environment, error) {
	defer s.steps.step()
	if err := s.steps.read(); err != nil {
		return store.Environment{}, err
	}
	return s.PGStore.GetEnvironment(ctx, id)
}

func (s steppedEnvironments) SetEnvironmentServices(ctx context.Context, environmentID, projectID, tenantID string, serviceIDs []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	s.steps.step()
	defer s.steps.step()
	return s.PGStore.SetEnvironmentServices(ctx, environmentID, projectID, tenantID, serviceIDs, exit)
}

func (s steppedEnvironments) ChangeEnvironmentServices(ctx context.Context, environmentID, projectID, tenantID string, serviceIDs []string, add bool, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	s.steps.step()
	defer s.steps.step()
	return s.PGStore.ChangeEnvironmentServices(ctx, environmentID, projectID, tenantID, serviceIDs, add, exit)
}

// refusableEnvironments is other's environments table. It says when a call
// finds the turn at an environment's settings taken, and so waits for it.
type refusableEnvironments struct {
	*store.PGStore
	f *duringChange
}

func (s refusableEnvironments) WithEnvironmentLock(ctx context.Context, id string, fn func(context.Context) error) error {
	err := s.PGStore.WithEnvironmentLock(ctx, id, fn)
	if errors.Is(err, store.ErrEnvironmentLocked) && s.f.refused != nil {
		s.f.refused()
	}
	return err
}

// steppedRules is the workspaces' IP rules, with a step around each read and
// each save.
type steppedRules struct {
	*store.PGStore
	steps *callSteps
}

func (s steppedRules) WorkspaceIPAllowList(ctx context.Context, id string) ([]core.IPAllowListEntry, bool, error) {
	defer s.steps.step()
	if err := s.steps.read(); err != nil {
		return nil, false, err
	}
	return s.PGStore.WorkspaceIPAllowList(ctx, id)
}

func (s steppedRules) SetWorkspaceIPAllowList(ctx context.Context, id string, entries []core.IPAllowListEntry) error {
	s.steps.step()
	defer s.steps.step()
	return s.PGStore.SetWorkspaceIPAllowList(ctx, id, entries)
}

// duringChange is a workspace served by two bex-api replicas: placing, whose
// every step can be interrupted, and other. Its cluster is its own.
type duringChange struct {
	st             *store.PGStore
	cl             client.Client
	project        store.Project
	prefix         string // of its fixtures' names
	placing, other http.Handler
	services       *Server // placing's
	otherServices  *Server
	steps          *callSteps
	fixtures       int
	refused        func() // runs when a call of other's has to wait for its turn
}

func newDuringChange(t *testing.T, pool *pgxpool.Pool, project store.Project, prefix string) *duringChange {
	t.Helper()
	f := &duringChange{st: store.NewPGStore(pool), cl: fakeClient(), project: project, prefix: prefix, steps: &callSteps{}}
	type rulesStore interface {
		workspaces.WorkspaceStore
		core.WorkspaceIPRulesReader
	}
	replica := func(cl client.Client, own *store.PGStore, envs environments.EnvironmentStore, rules rulesStore) (http.Handler, *Server) {
		base := serverBase(t, own)
		base.Client = cl
		// The caller owns the other subtests' workspaces too; a call that
		// names none runs in this one.
		base.Workspace = fakeWorkspace{"client-1": project.TenantID}
		base.Authz = &placementRoleChecker{admin: true}
		base.KeyCreators = coretest.KeyCreators{"client-1": "identity-1"}
		base.WorkspaceIPRules = rules
		return serverWith(t, base, Deps{
			WorkspaceStore: rules, Store: own, ProjectsStore: own, EnvironmentsStore: envs, AppPlacements: own, BlueprintsStore: own,
		})
	}
	own := store.NewPGStore(pool)
	f.placing, f.services = replica(f.steps.cluster(f.cl), own, steppedEnvironments{own, f.steps}, steppedRules{own, f.steps})
	f.other, f.otherServices = replica(f.cl, f.st, refusableEnvironments{f.st, f}, f.st)
	return f
}

// name is the next fixture's.
func (f *duringChange) name() string {
	f.fixtures++
	return fmt.Sprintf("%s-%d", f.prefix, f.fixtures)
}

// environment creates one of the project's environments.
func (f *duringChange) environment(t *testing.T) store.Environment {
	t.Helper()
	e, err := f.st.CreateEnvironment(t.Context(), f.project.ID, f.project.TenantID, f.name())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// create creates a resource of kind called name on replica h, in environmentID
// when it names one, and answers its id.
func (f *duringChange) create(t *testing.T, h http.Handler, kind, name, environmentID string) (string, error) {
	t.Helper()
	path, body := "/v1/services", map[string]any{"type": "web_service", "image": map[string]any{"ownerId": f.project.TenantID, "imagePath": "nginx"}}
	switch kind {
	case "Postgres":
		path, body = "/v1/postgres", map[string]any{"plan": "basic-256mb", "version": "16"}
	case "Key Value":
		path, body = "/v1/key-value", map[string]any{"plan": "starter"}
	}
	body["name"], body["ownerId"] = name, f.project.TenantID
	if environmentID != "" {
		body["environmentId"] = environmentID
	}
	made, err := post(t, h, path, body)
	if service, ok := made["service"].(map[string]any); ok {
		made = service
	}
	id, _ := made["id"].(string)
	return id, err
}

// post sends body to a composed server's REST path, and answers what it made.
func post(t *testing.T, h http.Handler, path string, body any) (map[string]any, error) {
	t.Helper()
	sent, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	rec := do(t, h, http.MethodPost, path, testToken, string(sent))
	if rec.Code != http.StatusCreated {
		return nil, fmt.Errorf("POST %s = %d %s", path, rec.Code, rec.Body)
	}
	return decodeObject(t, rec.Body.Bytes()), nil
}

// caller is a session of the workspace's admin.
func (f *duringChange) caller(t *testing.T) context.Context {
	return core.WithIdentity(t.Context(), core.Identity{Subject: "client-1", Method: "session"})
}

// deploy applies a Blueprint of one resource of kind, called name, in
// environment, one of the project's environments listed, or "" for none.
func (f *duringChange) deploy(t *testing.T, kind, name, environment string, listed ...string) error {
	t.Helper()
	entry := map[string]string{
		"service":   "        services:\n          - {type: web, name: %s, runtime: image, image: {url: docker.io/library/nginx:alpine}}\n",
		"Postgres":  "        databases:\n          - {name: %s, plan: basic-256mb}\n",
		"Key Value": "        services:\n          - {type: keyvalue, name: %s, plan: starter, ipAllowList: []}\n",
	}[kind]
	manifest := "projects:\n  - name: shop\n    environments:\n"
	for _, e := range listed {
		manifest += fmt.Sprintf("      - name: %s\n", e)
		if e == environment {
			manifest += fmt.Sprintf(entry, name)
		}
	}
	if environment == "" {
		manifest += "ungrouped:\n" + fmt.Sprintf(entry, name)
	}
	_, err := f.services.Apps.DeployStack(f.caller(t), apps.DeployRequest{OwnerID: f.project.TenantID, Manifest: manifest})
	return err
}

// assertEnforced checks that every member of environment e, of which there is
// one, carries the settings e has saved.
func (f *duringChange) assertEnforced(t *testing.T, kind string, e store.Environment, when string) {
	t.Helper()
	e, err := f.st.GetEnvironment(t.Context(), e.ID)
	if err != nil {
		t.Fatal(err)
	}
	var services appv1alpha1.AppList
	var databases appv1alpha1.DatabaseList
	var keyValues appv1alpha1.KeyValueList
	for _, list := range []client.ObjectList{&services, &databases, &keyValues} {
		if err := f.cl.List(t.Context(), list, client.MatchingLabels{core.LabelEnvironment: e.ID}); err != nil {
			t.Fatal(err)
		}
	}
	layers := map[client.Object][]string{}
	for i := range services.Items {
		layers[&services.Items[i]] = services.Items[i].Spec.EnvironmentIPAllowList
	}
	for i := range databases.Items {
		layers[&databases.Items[i]] = databases.Items[i].Spec.EnvironmentIPAllowList
	}
	for i := range keyValues.Items {
		layers[&keyValues.Items[i]] = keyValues.Items[i].Spec.EnvironmentIPAllowList
	}
	if len(layers) != 1 {
		t.Fatalf("%s: the environment has %d members, want the %s", when, len(layers), kind)
	}
	for member, layer := range layers {
		if want := core.EnvironmentLayerCIDRs(e.IPAllowList); !slices.Equal(layer, want) {
			t.Errorf("%s: the %s enforces %v, its environment reads %v", when, kind, layer, want)
		}
		if got := core.HasNetworkIsolation(member.GetLabels()); got != e.NetworkIsolationEnabled {
			t.Errorf("%s: the %s is isolated: %v, its environment reads %v", when, kind, got, e.NetworkIsolationEnabled)
		}
	}
}

// w34-routine/635: an environment's IP rules or its isolation change, through
// another replica, at any one step of a call that places a resource in it. When
// both have returned, the member enforces what the environment reads. So it
// does when the call failed at its next look at the environment and was sent
// again.
func TestAMemberPlacedDuringAChangeEnforcesWhatItsEnvironmentReadsPG(t *testing.T) {
	_, pool, st := ownerGuardPG(t)
	changes := []struct {
		what, body string
		breaks     bool
	}{
		{"IP rules", `{"ipAllowList":[{"cidrBlock":"203.0.113.1/32","description":"office"}]}`, false},
		{"isolation", `{"networkIsolationEnabled":true}`, false},
		{"IP rules, with a failure,", `{"ipAllowList":[{"cidrBlock":"203.0.113.1/32","description":"office"}]}`, true},
	}
	// Each prepares a resource and answers the call that places it in e.
	unplaced := func(t *testing.T, f *duringChange, kind string) string {
		id, err := f.create(t, f.other, kind, f.name(), "")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	placements := map[string]func(t *testing.T, f *duringChange, kind string, e store.Environment) func() error{
		"add": func(t *testing.T, f *duringChange, kind string, e store.Environment) func() error {
			id := unplaced(t, f, kind)
			return func() error {
				_, err := post(t, f.placing, "/v1/environments/"+ids.EnvironmentPublicID(e.ID)+"/resources", map[string]any{"resourceIds": []string{id}})
				return err
			}
		},
		"replace": func(t *testing.T, f *duringChange, kind string, e store.Environment) func() error {
			id := unplaced(t, f, kind)
			set := map[string]func(context.Context, string, []string) (environments.EnvironmentView, error){
				"service": f.services.Environments.SetServices, "Postgres": f.services.Environments.SetDatabases, "Key Value": f.services.Environments.SetKeyValues,
			}[kind]
			return func() error {
				_, err := set(f.caller(t), e.ID, []string{id})
				return err
			}
		},
		"create": func(t *testing.T, f *duringChange, kind string, e store.Environment) func() error {
			name := f.name()
			return func() error {
				_, err := f.create(t, f.placing, kind, name, ids.EnvironmentPublicID(e.ID))
				return err
			}
		},
		"Blueprint create": func(t *testing.T, f *duringChange, kind string, e store.Environment) func() error {
			return func() error { return f.deploy(t, kind, "of-"+e.Name, e.Name, e.Name) }
		},
		"Blueprint move": func(t *testing.T, f *duringChange, kind string, e store.Environment) func() error {
			from := f.environment(t)
			if err := f.deploy(t, kind, "of-"+e.Name, from.Name, from.Name, e.Name); err != nil {
				t.Fatal(err)
			}
			return func() error { return f.deploy(t, kind, "of-"+e.Name, e.Name, from.Name, e.Name) }
		},
	}
	for how, prepare := range placements {
		for _, kind := range []string{"service", "Postgres", "Key Value"} {
			name := how + " " + kind
			t.Run(name, func(t *testing.T) {
				f := newDuringChange(t, pool, projectOfItsOwn(t, st), strings.ToLower(strings.ReplaceAll(name, " ", "-")))
				t.Parallel()
				for _, change := range changes {
					for at, last := 0, 0; at <= last; at++ {
						*f.steps = callSteps{}
						e := f.environment(t)
						place := prepare(t, f, kind, e)
						*f.steps = callSteps{at: at, breaks: change.breaks, change: func() {
							rec := do(t, f.other, http.MethodPatch, "/v1/environments/"+ids.EnvironmentPublicID(e.ID), testToken, change.body)
							if rec.Code != http.StatusOK {
								t.Errorf("change = %d %s", rec.Code, rec.Body)
							}
						}}
						err := place()
						if at == 0 { // undisturbed: it only counts the steps
							last = f.steps.taken
						}
						if err != nil && change.breaks {
							err = place()
						}
						when := fmt.Sprintf("%s changed at step %d of %d", change.what, at, last)
						if err != nil {
							t.Fatalf("%s: %v", when, err)
						}
						f.assertEnforced(t, kind, e, when)
					}
				}
			})
		}
	}
}
