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
	"fmt"
	"slices"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var (
	workspaceOffice = []core.IPAllowListEntry{{CIDRBlock: "203.0.113.1/32", Description: "office"}}
	workspaceVPN    = []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24", Description: "vpn"}}
)

// saveRules changes the workspace's IP rules on replica s, as its admin does.
func (f *duringChange) saveRules(t *testing.T, s *Server, rules []core.IPAllowListEntry) error {
	_, err := s.Workspaces.SetIPAllowList(f.caller(t), f.project.TenantID, rules)
	return err
}

// empty takes everything out of the workspace's cluster.
func (f *duringChange) empty(t *testing.T) {
	t.Helper()
	for _, obj := range []client.Object{&appv1alpha1.App{}, &appv1alpha1.Database{}, &appv1alpha1.KeyValue{}} {
		if err := f.cl.DeleteAllOf(t.Context(), obj, client.InNamespace(f.project.TenantID)); err != nil {
			t.Fatal(err)
		}
	}
}

// reads has the workspace read rules, nil for one that never saved any, and
// gives them to no resource.
func (f *duringChange) reads(t *testing.T, rules []core.IPAllowListEntry) {
	t.Helper()
	var err error
	if rules == nil {
		_, err = f.st.Pool.Exec(t.Context(), `DELETE FROM workspace_ip_allow_lists WHERE tenant_id = $1`, f.project.TenantID)
	} else {
		err = f.st.SetWorkspaceIPAllowList(t.Context(), f.project.TenantID, rules)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// createUngrouped creates a resource of kind called name on replica s, in no
// environment, and answers its id. It is not f.create, whose token is good in
// its owner's first workspace only.
func (f *duringChange) createUngrouped(t *testing.T, s *Server, kind, name string) (string, error) {
	switch owner := f.project.TenantID; kind {
	case "Postgres":
		v, err := s.Postgres.CreatePostgres(f.caller(t), postgres.CreatePostgresRequest{OwnerID: owner, Name: name, Plan: "basic-256mb"})
		return v.ID, err
	case "Key Value":
		v, err := s.KeyValue.CreateKeyValue(f.caller(t), keyvalue.CreateKeyValueRequest{OwnerID: owner, Name: name, Plan: "starter"})
		return v.ID, err
	default:
		v, err := s.Apps.Create(f.caller(t), apps.CreateRequest{OwnerID: owner, Name: name, Type: appv1alpha1.TypeWebService, Image: "nginx"})
		return v.ID, err
	}
}

// assertWorkspaceRules checks that the workspace has one resource, which
// carries the IP rules the workspace reads.
func (f *duringChange) assertWorkspaceRules(t *testing.T, kind, when string) {
	t.Helper()
	var layers [][]string
	var services appv1alpha1.AppList
	var databases appv1alpha1.DatabaseList
	var keyValues appv1alpha1.KeyValueList
	for _, list := range []client.ObjectList{&services, &databases, &keyValues} {
		if err := f.cl.List(t.Context(), list, client.InNamespace(f.project.TenantID)); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range services.Items {
		layers = append(layers, a.Spec.WorkspaceIPAllowList)
	}
	for _, d := range databases.Items {
		layers = append(layers, d.Spec.WorkspaceIPAllowList)
	}
	for _, kv := range keyValues.Items {
		layers = append(layers, kv.Spec.WorkspaceIPAllowList)
	}
	if len(layers) != 1 {
		t.Fatalf("%s: the workspace has %d resources, want the %s", when, len(layers), kind)
	}
	want, err := core.ReadWorkspaceIPLayer(t.Context(), f.st, f.project.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(layers[0], want) {
		t.Errorf("%s: the %s enforces %v, its workspace reads %v", when, kind, layers[0], want)
	}
}

// w34-routine/637: a workspace's IP rules change, through another replica, at
// any one step of a call that creates a resource in it, or that changes the
// rules too. When both have returned, the resource enforces what the workspace
// reads. So it does when the call failed at its next look at the rules and was
// sent again.
func TestAResourceCreatedDuringAChangeEnforcesWhatItsWorkspaceReadsPG(t *testing.T) {
	_, pool, st := ownerGuardPG(t)
	changes := []struct {
		what     string
		from, to []core.IPAllowListEntry
		breaks   bool
	}{
		{"first rules saved", nil, workspaceOffice, false},
		{"rules replaced", workspaceOffice, workspaceVPN, false},
		{"rules lifted", workspaceOffice, core.DefaultEnvironmentAllowList(), false},
		{"rules replaced, with a failure,", workspaceOffice, workspaceVPN, true},
	}
	// Each prepares the call that creates a resource of kind, or finds one.
	calls := map[string]func(t *testing.T, f *duringChange, kind string) func() error{
		"create": func(t *testing.T, f *duringChange, kind string) func() error {
			name := f.name()
			return func() error {
				_, err := f.createUngrouped(t, f.services, kind, name)
				return err
			}
		},
		"Blueprint create": func(t *testing.T, f *duringChange, kind string) func() error {
			name := f.name()
			return func() error { return f.deploy(t, kind, name, "", "staging") }
		},
		"change of the rules with a": func(t *testing.T, f *duringChange, kind string) func() error {
			if _, err := f.createUngrouped(t, f.otherServices, kind, f.name()); err != nil {
				t.Fatal(err)
			}
			return func() error {
				return f.saveRules(t, f.services, []core.IPAllowListEntry{{CIDRBlock: "192.0.2.0/24"}})
			}
		},
	}
	for how, prepare := range calls {
		for _, kind := range []string{"service", "Postgres", "Key Value"} {
			name := how + " " + kind
			t.Run(name, func(t *testing.T) {
				f := newDuringChange(t, pool, projectOfItsOwn(t, st), strings.ToLower(strings.ReplaceAll(name, " ", "-")))
				t.Parallel()
				for _, change := range changes {
					for at, last := 0, 0; at <= last; at++ {
						*f.steps = callSteps{}
						f.empty(t)
						f.reads(t, change.from)
						call := prepare(t, f, kind)
						*f.steps = callSteps{at: at, breaks: change.breaks, change: func() {
							if err := f.saveRules(t, f.otherServices, change.to); err != nil {
								t.Error(err)
							}
						}}
						err := call()
						if at == 0 { // undisturbed: it only counts the steps
							last = f.steps.taken
						}
						if err != nil && change.breaks {
							err = call()
						}
						when := fmt.Sprintf("%s at step %d of %d", change.what, at, last)
						if err != nil {
							t.Fatalf("%s: %v", when, err)
						}
						f.assertWorkspaceRules(t, kind, when)
					}
				}
			})
		}
	}
}

// w34-routine/637: a resource whose workspace saved its rules without giving
// them to it, as one created during a change once was, has them after one pass
// of the projector. So has one whose App is created again. Another change at
// any one step of that pass is not undone by it.
func TestAPassGivesAResourceItsWorkspacesRulesPG(t *testing.T) {
	_, pool, st := ownerGuardPG(t)
	for _, change := range []struct {
		what     string
		from, to []core.IPAllowListEntry // to is nil for no change during the pass
	}{
		{"nothing", workspaceVPN, nil},
		{"a change", workspaceVPN, core.DefaultEnvironmentAllowList()},
		{"the first rules", nil, workspaceVPN},
	} {
		for _, kind := range []string{"service", "service created again", "Postgres", "Key Value"} {
			t.Run(kind+" and "+change.what, func(t *testing.T) {
				f := newDuringChange(t, pool, projectOfItsOwn(t, st), "pass-"+uniqueRunSuffix())
				t.Parallel()
				if err := store.NewNamespaceReconciler(f.cl, f.st).EnsureWorkspace(t.Context(), f.project.TenantID); err != nil {
					t.Fatal(err)
				}
				kind, again := strings.CutSuffix(kind, " created again")
				for at, last := 0, 0; at <= last; at++ {
					*f.steps = callSteps{}
					f.empty(t)
					f.reads(t, workspaceOffice)
					id, err := f.createUngrouped(t, f.otherServices, kind, f.name())
					if err != nil {
						t.Fatal(err)
					}
					if again {
						f.empty(t)
					}
					f.reads(t, change.from)
					*f.steps = callSteps{at: at, change: func() {
						if change.to == nil {
							return
						}
						if err := f.saveRules(t, f.otherServices, change.to); err != nil {
							t.Error(err)
						}
					}}
					pass := store.NewReconciler(f.steps.cluster(f.cl), steppedProjector{store.NewPGStore(pool), f.steps, id})
					err = pass.ReconcileOnce(t.Context())
					when := fmt.Sprintf("%s at step %d of %d", change.what, at, last)
					// An App that the change wrote since the pass read it is
					// left to the next pass.
					if err != nil && !apierrors.IsConflict(err) {
						t.Fatalf("%s: %v", when, err)
					}
					if at == 0 { // undisturbed
						last = f.steps.taken
					}
					f.assertWorkspaceRules(t, kind, when)
				}
			})
		}
	}
}
