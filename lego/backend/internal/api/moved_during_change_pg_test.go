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
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// interruptible is a project in a workspace of its own, for a test whose calls
// are interrupted at each step.
func interruptible(t *testing.T) (*pgxpool.Pool, store.Project) {
	t.Helper()
	_, pool, st := ownerGuardPG(t)
	return pool, projectOfItsOwn(t, st)
}

// projectOfItsOwn is a project in a new workspace.
func projectOfItsOwn(t *testing.T, st *store.PGStore) store.Project {
	t.Helper()
	ctx := context.Background()
	owner, err := st.CreateWorkspace(ctx, "during-"+ids.New(ids.Workspace), store.PlanScale, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })
	project, err := st.CreateProject(ctx, owner.ID, "shop")
	if err != nil {
		t.Fatal(err)
	}
	return project
}

// patch changes environment e's settings on replica h, or answers why not.
func (f *duringChange) patch(t *testing.T, h http.Handler, e store.Environment, body string) error {
	rec := do(t, h, http.MethodPatch, "/v1/environments/"+ids.EnvironmentPublicID(e.ID), testToken, body)
	if rec.Code != http.StatusOK {
		return fmt.Errorf("change = %d %s", rec.Code, rec.Body)
	}
	return nil
}

// move puts resource id in environment to on replica h, or takes it out of from
// into none when to is nil.
func (f *duringChange) move(t *testing.T, h http.Handler, id string, from store.Environment, to *store.Environment) error {
	if to != nil {
		_, err := post(t, h, "/v1/environments/"+ids.EnvironmentPublicID(to.ID)+"/resources", map[string]any{"resourceIds": []string{id}})
		return err
	}
	rec := do(t, h, http.MethodDelete, "/v1/environments/"+ids.EnvironmentPublicID(from.ID)+"/resources?resourceIds="+id, testToken, "")
	if rec.Code != http.StatusNoContent {
		return fmt.Errorf("removal = %d %s", rec.Code, rec.Body)
	}
	return nil
}

// assertCarries checks that resource id of kind is in environment want, "" for
// none, and carries the settings that one has saved.
func (f *duringChange) assertCarries(t *testing.T, kind, id, want, when string) {
	t.Helper()
	var member client.Object
	var layer []string
	in := ""
	switch kind {
	case "service":
		var list appv1alpha1.AppList
		if err := f.cl.List(t.Context(), &list, client.MatchingLabels{store.LabelAppID: id}); err != nil || len(list.Items) != 1 {
			t.Fatalf("%s: %d Apps of %s, %v", when, len(list.Items), id, err)
		}
		row, err := f.st.GetApp(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		member, layer, in = &list.Items[0], list.Items[0].Spec.EnvironmentIPAllowList, row.EnvironmentID
	default:
		var databases appv1alpha1.DatabaseList
		var keyValues appv1alpha1.KeyValueList
		for _, list := range []client.ObjectList{&databases, &keyValues} {
			if err := f.cl.List(t.Context(), list); err != nil {
				t.Fatal(err)
			}
		}
		for i, d := range databases.Items {
			if d.Name == id {
				member, layer = &databases.Items[i], d.Spec.EnvironmentIPAllowList
			}
		}
		for i, kv := range keyValues.Items {
			if kv.Name == id {
				member, layer = &keyValues.Items[i], kv.Spec.EnvironmentIPAllowList
			}
		}
		in = member.GetLabels()[core.LabelEnvironment]
	}
	var e store.Environment
	var wantLayer []string
	if want != "" {
		var err error
		if e, err = f.st.GetEnvironment(t.Context(), want); err != nil {
			t.Fatal(err)
		}
		wantLayer = core.EnvironmentLayerCIDRs(e.IPAllowList)
	}
	labels := member.GetLabels()
	if in != want || labels[core.LabelEnvironment] != want {
		t.Errorf("%s: the %s is in environment %q and labeled %q, want %q", when, kind, in, labels[core.LabelEnvironment], want)
	}
	if !slices.Equal(layer, wantLayer) {
		t.Errorf("%s: the %s enforces %v, want %v", when, kind, layer, wantLayer)
	}
	if got, isolated := labels[core.LabelNetworkIsolation], core.WithNetworkIsolation(want, e.NetworkIsolationEnabled); got != isolated {
		t.Errorf("%s: the %s is isolated in %q, want %q", when, kind, got, isolated)
	}
}

const (
	officeAndIsolated = `{"ipAllowList":[{"cidrBlock":"203.0.113.1/32","description":"office"}],"networkIsolationEnabled":true}`
	vpnOnly           = `{"ipAllowList":[{"cidrBlock":"198.51.100.0/24","description":"vpn"}]}`
)

// w34-routine/636: a resource moves to another environment, or to none, through
// another replica, at any one step of a call that reaches it: a change of its
// environment's IP rules and isolation, or another move of it. When both have
// returned, it enforces what the environment it is in reads, or nothing in
// none.
func TestAMemberMovedDuringACallEnforcesWhatItsEnvironmentReadsPG(t *testing.T) {
	pool, project := interruptible(t)
	// Each reaches member id of from, called name, on the replica that is
	// interrupted.
	calls := map[string]func(t *testing.T, f *duringChange, kind, name, id string, from, elsewhere store.Environment) error{
		"settings change": func(t *testing.T, f *duringChange, _, _, _ string, from, _ store.Environment) error {
			return f.patch(t, f.placing, from, officeAndIsolated)
		},
		"move": func(t *testing.T, f *duringChange, _, _, id string, from, elsewhere store.Environment) error {
			return f.move(t, f.placing, id, from, &elsewhere)
		},
		"removal": func(t *testing.T, f *duringChange, _, _, id string, from, _ store.Environment) error {
			return f.move(t, f.placing, id, from, nil)
		},
		"Blueprint move": func(t *testing.T, f *duringChange, kind, name, _ string, from, elsewhere store.Environment) error {
			return f.deploy(t, kind, name, elsewhere.Name, from.Name, elsewhere.Name)
		},
		"Blueprint removal": func(t *testing.T, f *duringChange, kind, name, _ string, from, _ store.Environment) error {
			return f.deploy(t, kind, name, "", from.Name)
		},
	}
	for call, run := range calls {
		for _, kind := range []string{"service", "Postgres", "Key Value"} {
			for _, target := range []string{"an open environment", "a restricted one", "none"} {
				if strings.HasSuffix(call, "removal") && target == "none" {
					continue // the same twice
				}
				name := strings.Join([]string{call, kind, target}, " ")
				t.Run(name, func(t *testing.T) {
					// Short: a long name in a Blueprint is only its service's label.
					f := newDuringChange(t, pool, project, "moved-"+uniqueRunSuffix())
					t.Parallel()
					for at, last := 0, 0; at <= last; at++ {
						*f.steps = callSteps{}
						from, elsewhere, to := f.environment(t), f.environment(t), f.environment(t)
						if err := f.patch(t, f.other, elsewhere, officeAndIsolated); err != nil {
							t.Fatal(err)
						}
						want := to.ID
						switch target {
						case "a restricted one":
							if err := f.patch(t, f.other, to, vpnOnly); err != nil {
								t.Fatal(err)
							}
						case "none":
							want = ""
						}
						var id string
						name := f.name()
						if strings.HasPrefix(call, "Blueprint") {
							if err := f.deploy(t, kind, name, from.Name, from.Name); err != nil {
								t.Fatal(err)
							}
							id = f.named(t, kind, name)
						} else {
							var err error
							if id, err = f.create(t, f.other, kind, name, ids.EnvironmentPublicID(from.ID)); err != nil {
								t.Fatal(err)
							}
						}
						var moved error
						*f.steps = callSteps{at: at, change: func() {
							dest := &to
							if target == "none" {
								dest = nil
								// A move that has landed left from behind.
								if f.placedIn(t, kind, id) == elsewhere.ID {
									from = elsewhere
								}
							}
							moved = f.move(t, f.other, id, from, dest)
						}}
						err := run(t, f, kind, name, id, from, elsewhere)
						if at == 0 { // undisturbed: it only counts the steps
							last = f.steps.taken
							continue
						}
						when := fmt.Sprintf("moved at step %d of %d", at, last)
						if moved != nil {
							t.Fatalf("%s: %v", when, moved)
						}
						if err != nil || f.placedIn(t, kind, id) != want {
							// The call moved it on, or was refused: it is the
							// other's to place then, wherever that is.
							want = f.placedIn(t, kind, id)
						}
						f.assertCarries(t, kind, id, want, when)
					}
				})
			}
		}
	}
}

// named is the id of the only resource of kind called name.
func (f *duringChange) named(t *testing.T, kind, name string) string {
	t.Helper()
	if kind == "service" {
		var id string
		if err := f.st.Pool.QueryRow(t.Context(), `SELECT id FROM apps WHERE tenant_id = $1 AND name = $2`, f.project.TenantID, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	var databases appv1alpha1.DatabaseList
	var keyValues appv1alpha1.KeyValueList
	for _, list := range []client.ObjectList{&databases, &keyValues} {
		if err := f.cl.List(t.Context(), list); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range databases.Items {
		if d.Spec.Name == name {
			return d.Name
		}
	}
	for _, kv := range keyValues.Items {
		if kv.Spec.Name == name {
			return kv.Name
		}
	}
	t.Fatalf("no %s is called %s", kind, name)
	return ""
}

// placedIn is the environment resource id of kind is in, "" for none.
func (f *duringChange) placedIn(t *testing.T, kind, id string) string {
	t.Helper()
	if kind == "service" {
		row, err := f.st.GetApp(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return row.EnvironmentID
	}
	var databases appv1alpha1.DatabaseList
	var keyValues appv1alpha1.KeyValueList
	for _, list := range []client.ObjectList{&databases, &keyValues} {
		if err := f.cl.List(t.Context(), list); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range databases.Items {
		if d.Name == id {
			return d.Labels[core.LabelEnvironment]
		}
	}
	for _, kv := range keyValues.Items {
		if kv.Name == id {
			return kv.Labels[core.LabelEnvironment]
		}
	}
	t.Fatalf("no %s %s", kind, id)
	return ""
}

// datastore is the Postgres or Key Value id of kind, nil for a service.
func (f *duringChange) datastore(t *testing.T, kind, id string) client.Object {
	t.Helper()
	var obj client.Object
	switch kind {
	case "Postgres":
		obj = &appv1alpha1.Database{}
	case "Key Value":
		obj = &appv1alpha1.KeyValue{}
	default:
		return nil
	}
	if err := f.cl.Get(t.Context(), client.ObjectKey{Namespace: f.project.TenantID, Name: id}, obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

// served makes datastore id of kind Ready, its operator having seen all of it.
func (f *duringChange) served(t *testing.T, kind, id string) {
	t.Helper()
	obj := f.datastore(t, kind, id)
	if obj == nil {
		return
	}
	rendertest.DatastoreServes(obj)
	if err := f.cl.Update(t.Context(), obj); err != nil {
		t.Fatal(err)
	}
}

// assertAvailable checks that datastore id of kind, which served saw before its
// last write, still reads available after it (w34-routine/638).
func (f *duringChange) assertAvailable(t *testing.T, kind, id string) {
	t.Helper()
	obj := f.datastore(t, kind, id)
	if obj == nil {
		return
	}
	path := "/v1/postgres/"
	if kind == "Key Value" {
		path = "/v1/key-value/"
	}
	rec := do(t, f.other, http.MethodGet, path+id, testToken, "")
	var read struct{ Status string }
	if err := json.Unmarshal(rec.Body.Bytes(), &read); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%s = %d %s", path+id, rec.Code, rec.Body)
	}
	if read.Status != core.DatastoreAvailable || obj.GetGeneration() == 0 {
		t.Errorf("the %s reads %s at generation %d, last seen at 0; want available at a later one", kind, read.Status, obj.GetGeneration())
	}
}

// steppedProjector is the projector's store, which knows one service and takes
// a step around each read that a move or a change of settings could make stale.
type steppedProjector struct {
	*store.PGStore
	steps   *callSteps
	service string
}

func (s steppedProjector) ListDesiredApps(ctx context.Context) ([]store.DesiredApp, error) {
	s.steps.step()
	defer s.steps.step()
	desired, err := s.PGStore.ListDesiredApps(ctx)
	return slices.DeleteFunc(desired, func(d store.DesiredApp) bool { return d.ID != s.service }), err
}

func (s steppedProjector) GetApp(ctx context.Context, id string) (store.App, error) {
	s.steps.step()
	defer s.steps.step()
	return s.PGStore.GetApp(ctx, id)
}

func (s steppedProjector) GetEnvironment(ctx context.Context, id string) (store.Environment, error) {
	s.steps.step()
	defer s.steps.step()
	return s.PGStore.GetEnvironment(ctx, id)
}

func (s steppedProjector) AllWorkspaceIPAllowLists(ctx context.Context) (map[string][]core.IPAllowListEntry, error) {
	s.steps.step()
	defer s.steps.step()
	return s.PGStore.AllWorkspaceIPAllowLists(ctx)
}

func (s steppedProjector) WorkspaceIPAllowList(ctx context.Context, id string) ([]core.IPAllowListEntry, bool, error) {
	s.steps.step()
	defer s.steps.step()
	return s.PGStore.WorkspaceIPAllowList(ctx, id)
}

// w34-routine/636: a member whose environment saved its rules without giving
// them to it, as one placed during a change once was, has them after one pass
// of the projector. So has one whose App is created again. A move or another
// change at any one step of that pass is not undone by it.
func TestAPassGivesAMemberItsEnvironmentsRulesPG(t *testing.T) {
	pool, project := interruptible(t)
	during := map[string]func(t *testing.T, f *duringChange, id string, from, to store.Environment) error{
		"nothing": func(*testing.T, *duringChange, string, store.Environment, store.Environment) error { return nil },
		"a settings change": func(t *testing.T, f *duringChange, _ string, from, _ store.Environment) error {
			return f.patch(t, f.other, from, vpnOnly)
		},
		"a move": func(t *testing.T, f *duringChange, id string, from, to store.Environment) error {
			return f.move(t, f.other, id, from, &to)
		},
		"a removal": func(t *testing.T, f *duringChange, id string, from, _ store.Environment) error {
			return f.move(t, f.other, id, from, nil)
		},
	}
	for what, interrupt := range during {
		for _, kind := range []string{"service", "service created again", "Postgres", "Key Value"} {
			t.Run(kind+" and "+what, func(t *testing.T) {
				f := newDuringChange(t, pool, project, "pass-"+uniqueRunSuffix())
				t.Parallel()
				if err := store.NewNamespaceReconciler(f.cl, f.st).EnsureWorkspace(t.Context(), project.TenantID); err != nil {
					t.Fatal(err)
				}
				kind, again := strings.CutSuffix(kind, " created again")
				clear := func() { // the cluster of what is in it
					for _, obj := range []client.Object{&appv1alpha1.App{}, &appv1alpha1.Database{}, &appv1alpha1.KeyValue{}} {
						if err := f.cl.DeleteAllOf(t.Context(), obj, client.InNamespace(project.TenantID)); err != nil {
							t.Fatal(err)
						}
					}
				}
				for at, last := 0, 0; at <= last; at++ {
					*f.steps = callSteps{}
					clear()
					from, to := f.environment(t), f.environment(t)
					id, err := f.create(t, f.other, kind, f.name(), ids.EnvironmentPublicID(from.ID))
					if err != nil {
						t.Fatal(err)
					}
					isolated, office := true, []core.IPAllowListEntry{{CIDRBlock: "203.0.113.1/32"}}
					if _, _, err := f.st.UpdateEnvironmentACL(t.Context(), from.ID, store.EnvironmentACLPatch{NetworkIsolationEnabled: &isolated, IPAllowList: &office}); err != nil {
						t.Fatal(err)
					}
					if again {
						clear()
					}
					// A change that comes while the pass has the environment's
					// turn is saved, and waits for the pass to end.
					interrupted := make(chan error, 1)
					*f.steps = callSteps{at: at, change: func() {
						done := make(chan struct{})
						go func() {
							defer close(done)
							interrupted <- interrupt(t, f, id, from, to)
						}()
						select {
						case <-done:
						case <-time.After(300 * time.Millisecond):
						}
					}}
					f.served(t, kind, id)
					cl := interceptor.NewClient(f.cl.(client.WithWatch), rendertest.DatastorePatches())
					pass := store.NewReconciler(f.steps.cluster(cl), steppedProjector{store.NewPGStore(pool), f.steps, id})
					err = pass.ReconcileOnce(t.Context())
					when := fmt.Sprintf("%s at step %d of %d", what, at, last)
					if at == 0 { // undisturbed
						last = f.steps.taken
						if err != nil {
							t.Fatal(err)
						}
						f.assertAvailable(t, kind, id)
					} else if err := <-interrupted; err != nil {
						t.Fatalf("%s: %v", when, err)
					}
					if again && at > 0 {
						// One that moved before it had an App to stamp: the
						// pass asks for another.
						if err := pass.ReconcileOnce(t.Context()); err != nil {
							t.Fatal(err)
						}
					}
					f.assertCarries(t, kind, id, f.placedIn(t, kind, id), when)
				}
			})
		}
	}
}
