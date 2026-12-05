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
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w10/m778 (ADR003 § Deleting only what the database deleted): the projector
// and the namespace reconciler delete an owned object only when the database
// recorded deleting it, hold a pass that would delete in too many workspaces,
// pause on BEX_CP_PRUNE_PAUSED, and count every object they keep.

// pruneFleet is one control plane's projector and namespace reconciler on a
// fake cluster, sharing one store and one metrics registry, with n workspaces
// of one service each already projected.
type pruneFleet struct {
	apps       *Reconciler
	namespaces *NamespaceReconciler
	store      *memStore
	cl         client.Client
	metrics    *ReconcilerMetrics
	tenants    []Tenant
	rows       []App
}

func newPruneFleet(t *testing.T, workspaces int) *pruneFleet {
	t.Helper()
	ctx := context.Background()
	apps, st, cl := newTestReconciler(t)
	f := &pruneFleet{apps: apps, namespaces: NewNamespaceReconciler(cl, st), store: st, cl: cl,
		metrics: NewReconcilerMetrics(prometheus.NewRegistry())}
	f.apps.Prune.Metrics, f.namespaces.Prune.Metrics = f.metrics, f.metrics
	for i := range workspaces {
		tn, err := st.CreateTenant(ctx, fmt.Sprintf("ws-%d", i), "free")
		if err != nil {
			t.Fatal(err)
		}
		row, err := st.CreateApp(ctx, App{TenantID: tn.ID, Name: "web", Image: "img", Port: 80, Replicas: 1, Tier: "free"})
		if err != nil {
			t.Fatal(err)
		}
		f.tenants, f.rows = append(f.tenants, tn), append(f.rows, row)
	}
	f.pass(t)
	if got := f.appCount(t); got != workspaces {
		t.Fatalf("projected %d Apps, want %d", got, workspaces)
	}
	return f
}

// pass runs one projector pass and one namespace pass.
func (f *pruneFleet) pass(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if err := f.namespaces.ReconcileOnce(ctx); err != nil {
		t.Fatalf("namespace pass: %v", err)
	}
	if err := f.apps.ReconcileOnce(ctx); err != nil {
		t.Fatalf("projector pass: %v", err)
	}
}

// pointAt swaps the store both reconcilers read, as BEX_CP_DB_URI would.
func (f *pruneFleet) pointAt(st Store) {
	f.apps.Store, f.namespaces.Store = st, st
}

func (f *pruneFleet) appCount(t *testing.T) int {
	t.Helper()
	var list appv1alpha1.AppList
	if err := f.cl.List(context.Background(), &list, client.MatchingLabels{LabelManagedBy: ManagedByValue}); err != nil {
		t.Fatal(err)
	}
	return len(list.Items)
}

func (f *pruneFleet) appExists(t *testing.T, id string) bool {
	t.Helper()
	var list appv1alpha1.AppList
	if err := f.cl.List(context.Background(), &list, client.MatchingLabels{LabelAppID: id}); err != nil {
		t.Fatal(err)
	}
	return len(list.Items) == 1
}

func (f *pruneFleet) workspaceNamespacesExist(t *testing.T, id string) bool {
	t.Helper()
	hosting, sandbox := namespaceExists(t, f.cl, WorkspaceNamespace(id)), namespaceExists(t, f.cl, SandboxNamespace(id))
	if hosting != sandbox {
		t.Fatalf("workspace %s: hosting namespace exists=%v but sandbox exists=%v", id, hosting, sandbox)
	}
	return hosting
}

func (f *pruneFleet) refused(kind, reason string) float64 {
	return testutil.ToFloat64(f.metrics.pruneRefusals.WithLabelValues(kind, reason))
}

// keepsEverything asserts every App and namespace the fleet projected still
// stands.
func (f *pruneFleet) keepsEverything(t *testing.T) {
	t.Helper()
	for i, tn := range f.tenants {
		if !f.appExists(t, f.rows[i].ID) {
			t.Errorf("App %s was deleted", f.rows[i].ID)
		}
		if !f.workspaceNamespacesExist(t, tn.ID) {
			t.Errorf("workspace %s's namespaces were deleted", tn.ID)
		}
	}
}

// Pointed at an empty, freshly migrated database, both prunes delete nothing,
// pass after pass, and count every object they keep each pass.
func TestPruneKeepsEverythingOnAnEmptyDatabase(t *testing.T) {
	f := newPruneFleet(t, 5)
	f.pointAt(newMemStore())
	for range 3 {
		f.pass(t)
	}
	f.keepsEverything(t)
	if got := f.refused(pruneKindApp, pruneRefusedNoTombstone); got != 15 {
		t.Errorf("app no_tombstone refusals = %v, want 15 (5 Apps x 3 passes)", got)
	}
	if got := f.refused(pruneKindNamespace, pruneRefusedNoTombstone); got != 30 {
		t.Errorf("namespace no_tombstone refusals = %v, want 30 (10 namespaces x 3 passes)", got)
	}
	if got := f.refused(pruneKindApp, pruneRefusedBreaker) + f.refused(pruneKindNamespace, pruneRefusedBreaker); got != 0 {
		t.Errorf("breaker refusals = %v: nothing without a tombstone may reach the breaker", got)
	}
}

// A database restored to before some services and a workspace were created
// lacks their rows and has no tombstone for them: nothing is deleted, while
// the rows it does hold keep projecting.
func TestPruneKeepsWhatARestoredDatabaseNeverHeld(t *testing.T) {
	f := newPruneFleet(t, 6)
	// The restore point predates five services and the sixth workspace.
	restored := f.store
	restored.mu.Lock()
	for _, row := range f.rows[:5] {
		delete(restored.apps, row.ID)
	}
	delete(restored.tenants, f.tenants[5].ID)
	delete(restored.apps, f.rows[5].ID)
	restored.mu.Unlock()
	for range 3 {
		f.pass(t)
	}
	f.keepsEverything(t)
	if got := f.refused(pruneKindApp, pruneRefusedNoTombstone); got != 18 {
		t.Errorf("app no_tombstone refusals = %v, want 18 (6 Apps x 3 passes)", got)
	}
	if got := f.refused(pruneKindNamespace, pruneRefusedNoTombstone); got != 6 {
		t.Errorf("namespace no_tombstone refusals = %v, want 6 (2 namespaces x 3 passes)", got)
	}
}

// An ordinary delete still lands within one pass: the service's App, and a
// deleted workspace's App and both namespaces.
func TestPruneDeletesTombstonedObjectsWithinOnePass(t *testing.T) {
	ctx := context.Background()
	f := newPruneFleet(t, 4)
	if err := f.store.DeleteApp(ctx, f.rows[0].ID); err != nil {
		t.Fatal(err)
	}
	f.store.deleteTenant(f.tenants[1].ID)
	f.pass(t)
	if f.appExists(t, f.rows[0].ID) {
		t.Error("a deleted service's App survived the pass")
	}
	if f.appExists(t, f.rows[1].ID) {
		t.Error("a deleted workspace's App survived the pass")
	}
	if f.workspaceNamespacesExist(t, f.tenants[1].ID) {
		t.Error("a deleted workspace's namespaces survived the pass")
	}
	for i := 2; i < 4; i++ {
		if !f.appExists(t, f.rows[i].ID) || !f.workspaceNamespacesExist(t, f.tenants[i].ID) {
			t.Errorf("live workspace %d lost objects", i)
		}
	}
	for _, reason := range []string{pruneRefusedNoTombstone, pruneRefusedBreaker, pruneRefusedPaused} {
		if got := f.refused(pruneKindApp, reason) + f.refused(pruneKindNamespace, reason); got != 0 {
			t.Errorf("%s refusals = %v on an ordinary delete", reason, got)
		}
	}
}

// A pass whose deletions span more workspaces than max(3, 10% of the owned
// ones) deletes none of them, whatever the tombstones say; at the bound it
// deletes them all.
func TestPruneBreakerHoldsABulkDelete(t *testing.T) {
	f := newPruneFleet(t, 9)
	for _, tn := range f.tenants[:4] {
		f.store.deleteTenant(tn.ID)
	}
	f.pass(t)
	f.keepsEverything(t)
	if got := f.refused(pruneKindApp, pruneRefusedBreaker); got != 4 {
		t.Errorf("app breaker refusals = %v, want 4", got)
	}
	if got := f.refused(pruneKindNamespace, pruneRefusedBreaker); got != 8 {
		t.Errorf("namespace breaker refusals = %v, want 8 (4 workspaces x 2 namespaces)", got)
	}

	// Three workspaces' deletes are within the bound: all of them go.
	g := newPruneFleet(t, 9)
	for _, tn := range g.tenants[:3] {
		g.store.deleteTenant(tn.ID)
	}
	g.pass(t)
	for i, tn := range g.tenants[:3] {
		if g.appExists(t, g.rows[i].ID) || g.workspaceNamespacesExist(t, tn.ID) {
			t.Errorf("workspace %d's delete was held at the bound", i)
		}
	}
}

// The bound counts workspaces, not objects: one workspace's many services go
// in one pass, as an ordinary workspace delete must.
func TestPruneBreakerCountsWorkspacesNotObjects(t *testing.T) {
	ctx := context.Background()
	f := newPruneFleet(t, 2)
	ws := f.tenants[0]
	var extra []App
	for i := range 6 {
		row, err := f.store.CreateApp(ctx, App{TenantID: ws.ID, Name: fmt.Sprintf("svc-%d", i), Image: "img", Port: 80, Replicas: 1, Tier: "free"})
		if err != nil {
			t.Fatal(err)
		}
		extra = append(extra, row)
	}
	f.pass(t)
	f.store.deleteTenant(ws.ID)
	f.pass(t)
	for _, row := range append(extra, f.rows[0]) {
		if f.appExists(t, row.ID) {
			t.Errorf("App %s of the deleted workspace survived", row.Name)
		}
	}
	if got := f.refused(pruneKindApp, pruneRefusedBreaker); got != 0 {
		t.Errorf("breaker held one workspace's delete (%v refusals)", got)
	}
}

func TestPruneBreakerBound(t *testing.T) {
	for _, tc := range []struct{ owned, want int }{{0, 3}, {3, 3}, {39, 3}, {40, 4}, {200, 20}} {
		if got := pruneBreakerBound(tc.owned); got != tc.want {
			t.Errorf("pruneBreakerBound(%d) = %d, want %d", tc.owned, got, tc.want)
		}
	}
}

// BEX_CP_PRUNE_PAUSED holds even a tombstoned delete, says so in the log, and
// lets creates continue; turning it off lets the delete land.
func TestPrunePausedKeepsTombstonedObjects(t *testing.T) {
	ctx := context.Background()
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	f := newPruneFleet(t, 2)
	f.apps.Prune.Paused, f.namespaces.Prune.Paused = true, true
	if err := f.store.DeleteApp(ctx, f.rows[0].ID); err != nil {
		t.Fatal(err)
	}
	f.store.deleteTenant(f.tenants[1].ID)
	added, err := f.store.CreateApp(ctx, App{TenantID: f.tenants[0].ID, Name: "new", Image: "img", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	f.pass(t)
	f.pass(t)
	f.keepsEverything(t)
	if !f.appExists(t, added.ID) {
		t.Error("a paused prune stopped creates")
	}
	if got := f.refused(pruneKindApp, pruneRefusedPaused); got != 4 {
		t.Errorf("app paused refusals = %v, want 4 (2 Apps x 2 passes)", got)
	}
	if got := f.refused(pruneKindNamespace, pruneRefusedPaused); got != 4 {
		t.Errorf("namespace paused refusals = %v, want 4 (2 namespaces x 2 passes)", got)
	}
	// Named once per process, not once per pass.
	if n := strings.Count(logs.String(), "BEX_CP_PRUNE_PAUSED is set"); n != 4 {
		t.Errorf("logged %d paused lines, want 4 (each of the 4 kept objects once):\n%s", n, logs.String())
	}

	f.apps.Prune.Paused, f.namespaces.Prune.Paused = false, false
	f.pass(t)
	if f.appExists(t, f.rows[0].ID) || f.appExists(t, f.rows[1].ID) || f.workspaceNamespacesExist(t, f.tenants[1].ID) {
		t.Error("unpausing did not let the recorded deletes land")
	}
}
