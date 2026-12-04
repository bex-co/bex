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

package store

import (
	"context"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// settleStore is placementStore with what the placement repair reads and
// writes beside it: environments in creation order and the audit rows.
type settleStore struct {
	*placementStore
	ordered map[string][]Environment
	rows    []core.AuditEvent
}

func (s *settleStore) SettleProjectOnlyServices(context.Context) ([]core.ServicePlacementChange, error) {
	return nil, nil
}

func (s *settleStore) ListEnvironments(_ context.Context, projectID string) ([]Environment, error) {
	return s.ordered[projectID], nil
}

func (s *settleStore) Record(_ context.Context, ev core.AuditEvent) error {
	s.rows = append(s.rows, ev)
	return nil
}

// w1/m764 t004: a Postgres or Key Value in a project with no environment moves
// into the project's first environment that is not protected, isolated or
// IP-restricted, or leaves the project when it has none. Only labels change,
// a second run changes nothing, and a datastore placed in the last two minutes
// is left to the membership write still placing it.
func TestSettleProjectOnlyDatastores(t *testing.T) {
	restricted := []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24"}}
	for _, kind := range []string{"postgres", "keyvalue"} {
		for _, tc := range []struct {
			name, project, wantProject, wantEnvironment string
			touched                                     time.Duration
		}{
			{"first open environment", "prj-a", "prj-a", "env-open", time.Hour},
			{"only restricted environments", "prj-b", "", "", time.Hour},
			{"no environment", "prj-empty", "", "", time.Hour},
			{"placed a moment ago", "prj-a", "prj-a", "", time.Minute},
			{"never touched", "prj-a", "prj-a", "env-open", 0},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				r, base, cl := placementReconciler(t)
				base.projects["prj-empty"] = Project{ID: "prj-empty", TenantID: "tea-a"}
				st := &settleStore{placementStore: base, ordered: map[string][]Environment{
					"prj-a": {
						{ID: "env-protected", ProjectID: "prj-a", TenantID: "tea-a", ProtectedStatus: core.ProtectedStatusProtected, IPAllowList: core.DefaultEnvironmentAllowList()},
						{ID: "env-isolated", ProjectID: "prj-a", TenantID: "tea-a", NetworkIsolationEnabled: true, IPAllowList: core.DefaultEnvironmentAllowList()},
						{ID: "env-restricted", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: restricted},
						{ID: "env-open", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: core.DefaultEnvironmentAllowList()},
						{ID: "env-later", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: core.DefaultEnvironmentAllowList()},
					},
					"prj-b": {{ID: "env-b", ProjectID: "prj-b", TenantID: "tea-a", ProtectedStatus: core.ProtectedStatusProtected, IPAllowList: core.DefaultEnvironmentAllowList()}},
				}}
				r.Store = st
				obj := projectOnlyFixture(kind, tc.project)
				if tc.touched > 0 {
					resourcemeta.Touch(obj, time.Now().Add(-tc.touched))
				}
				if err := cl.Create(t.Context(), obj); err != nil {
					t.Fatal(err)
				}
				settled, err := r.SettleProjectOnlyResources(t.Context())
				if err != nil {
					t.Fatalf("settle: %v", err)
				}
				if err := cl.Get(t.Context(), client.ObjectKeyFromObject(obj), obj); err != nil {
					t.Fatal(err)
				}
				if got := obj.GetLabels(); got[core.LabelProject] != tc.wantProject || got[core.LabelEnvironment] != tc.wantEnvironment {
					t.Fatalf("placement = %v, want project %q environment %q", got, tc.wantProject, tc.wantEnvironment)
				}
				own, layer := placementLayers(obj)
				if len(layer) != 0 || len(own) != 1 {
					t.Errorf("rules changed: own %v inherited %v", own, layer)
				}
				moved := tc.wantProject != "prj-a" || tc.wantEnvironment != ""
				if moved != (len(settled) == 1) || moved != (len(st.rows) == 1) {
					t.Fatalf("settled %+v, rows %+v; moved=%v", settled, st.rows, moved)
				}
				if moved {
					if row := st.rows[0]; row.Caller != placementRepairCaller || row.CallerMethod != "internal" || row.Resource != core.WorkspaceObject("tea-a") {
						t.Errorf("audit row = %+v, want the repair's system row in tea-a", row)
					}
				}
				rv := obj.GetResourceVersion()
				if again, err := r.SettleProjectOnlyResources(t.Context()); err != nil || (moved && len(again) != 0) {
					t.Fatalf("second run = %+v, %v; want nothing", again, err)
				}
				if err := cl.Get(t.Context(), client.ObjectKeyFromObject(obj), obj); err != nil {
					t.Fatal(err)
				}
				if moved && obj.GetResourceVersion() != rv {
					t.Fatal("a second run rewrote a settled datastore")
				}
			})
		}
	}
}

// projectOnlyFixture is placementFixture in project with no environment and
// so no inherited layer: a project-only datastore.
func projectOnlyFixture(kind, project string) client.Object {
	obj := placementFixture(kind, "tea-a", project, "")
	delete(obj.GetLabels(), core.LabelEnvironment)
	switch obj := obj.(type) {
	case *appv1alpha1.Database:
		obj.Spec.EnvironmentIPAllowList = nil
	case *appv1alpha1.KeyValue:
		obj.Spec.EnvironmentIPAllowList = nil
	}
	return obj
}

// A datastore of another control plane, or of a workspace whose ownership
// cannot be established, is left as it is.
func TestSettleProjectOnlyLeavesWhatItDoesNotOwn(t *testing.T) {
	r, base, cl := placementReconciler(t)
	st := &settleStore{placementStore: base, ordered: map[string][]Environment{
		"prj-a": {{ID: "env-a", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: core.DefaultEnvironmentAllowList()}},
	}}
	r.Store = st
	obj := projectOnlyFixture("postgres", "prj-a")
	obj.GetLabels()[ControlPlaneLabel] = "another-plane"
	if err := cl.Create(t.Context(), obj); err != nil {
		t.Fatal(err)
	}
	if settled, err := r.SettleProjectOnlyResources(t.Context()); err != nil || len(settled) != 0 {
		t.Fatalf("settle = %+v, %v; want nothing", settled, err)
	}
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(obj), obj); err != nil {
		t.Fatal(err)
	}
	if got := obj.GetLabels(); got[core.LabelProject] != "prj-a" || got[core.LabelEnvironment] != "" {
		t.Fatalf("another control plane's datastore changed: %v", got)
	}
}

func TestFirstOpenEnvironmentSkipsEveryRestriction(t *testing.T) {
	open := Environment{ID: "env-open", IPAllowList: core.DefaultEnvironmentAllowList()}
	got, ok := firstOpenEnvironment([]Environment{
		{ID: "env-protected", ProtectedStatus: core.ProtectedStatusProtected, IPAllowList: core.DefaultEnvironmentAllowList()},
		{ID: "env-isolated", NetworkIsolationEnabled: true, IPAllowList: core.DefaultEnvironmentAllowList()},
		{ID: "env-deny-all", IPAllowList: []core.IPAllowListEntry{}},
		open,
		{ID: "env-later", IPAllowList: core.DefaultEnvironmentAllowList()},
	})
	if !ok || got.ID != open.ID {
		t.Fatalf("first open = %+v, %v; want env-open", got, ok)
	}
	if _, ok := firstOpenEnvironment(nil); ok {
		t.Fatal("no environment chose one")
	}
}
