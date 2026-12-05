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
	"fmt"
	"math/rand"
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w10/m778 (ADR003 § Deleting only what the database deleted): cross-product
// coverage the point tests do not pin — randomized interleavings of service
// deletes, workspace deletes, empty-database swaps and pause flips, asserting
// the safety direction on both prune surfaces after every pass:
//
//   - nothing is ever deleted without its tombstone (apps: app/id,
//     namespaces: workspace/id), and nothing is deleted while paused;
//   - each surface's pass is all-or-nothing over its tombstoned orphans;
//   - every kept orphan is counted exactly once per pass, tombstoneless ones
//     as no_tombstone and tombstoned ones as breaker or paused.
//
// The oracle is built only from the stores' row/tombstone maps and the live
// cluster lists — it never calls admit, refuse or pruneBreakerBound — so it
// checks the wiring (which id is consulted, which objects are acted on), not
// a restatement of the branch logic. The bound formula itself is pinned by
// TestPruneBreakerBound.
func TestPruneSafetyUnderRandomInterleavings(t *testing.T) {
	ctx := context.Background()
	seeds := []int64{1, 7, 13, 29, 101, 2026}
	var cover struct {
		admitApp, admitNS int
		noTombstone       int
		breaker, paused   int
		bigFleet, emptyDB int
	}
	for _, seed := range seeds {
		rng := rand.New(rand.NewSource(seed))
		workspaces := 1 + rng.Intn(36)
		if seed == 1 {
			// Pin one fleet in the 10-percent-of-owned regime.
			workspaces = 45
		}
		f := newPruneFleet(t, workspaces)
		home := f.store
		// Extra services on random workspaces so the bound counts workspaces,
		// not objects, under fuzz too.
		for range 1 + rng.Intn(10) {
			tn := f.tenants[rng.Intn(len(f.tenants))]
			if _, err := home.CreateApp(ctx, App{TenantID: tn.ID, Name: fmt.Sprintf("extra-%d", rng.Intn(1000000)), Image: "img", Port: 80, Replicas: 1, Tier: "free"}); err != nil {
				t.Fatal(err)
			}
		}
		f.pass(t)
		empty := false

		steps := 3 + rng.Intn(6)
		for range steps {
			for range 1 + rng.Intn(4) {
				switch r := rng.Intn(10); {
				case r < 4:
					ids := liveAppIDs(t, f.cl)
					if len(ids) == 0 {
						continue
					}
					_ = currentStore(f).DeleteApp(ctx, ids[rng.Intn(len(ids))])
				case r < 7:
					ids := liveTenantIDs(currentStore(f))
					if len(ids) == 0 {
						continue
					}
					currentStore(f).deleteTenant(ids[rng.Intn(len(ids))])
				case r < 8 && !empty:
					f.pointAt(newMemStore())
					empty = true
				case r < 9 && empty:
					f.pointAt(home)
					empty = false
				default:
					f.apps.Prune.Paused = !f.apps.Prune.Paused
					f.namespaces.Prune.Paused = f.apps.Prune.Paused
				}
			}

			st := currentStore(f)
			paused := f.apps.Prune.Paused
			preApps := liveApps(t, f.cl)
			preNS := liveNamespaces(t, f.cl)
			preTombs := copyTombs(st)
			preCounts := refusalSnapshot(f)

			f.pass(t)

			postApps := liveApps(t, f.cl)
			postNS := liveNamespaces(t, f.cl)
			for id, w := range preApps {
				if _, ok := postApps[id]; ok {
					continue
				}
				cover.admitApp++
				if paused {
					t.Errorf("seed %d: App %s deleted while paused", seed, id)
				}
				if !preTombs[tombstoneApp+"/"+id] {
					t.Errorf("seed %d: App %s (workspace %s) deleted without its tombstone", seed, id, w)
				}
			}
			for name, w := range preNS {
				if _, ok := postNS[name]; ok {
					continue
				}
				cover.admitNS++
				if paused {
					t.Errorf("seed %d: namespace %s deleted while paused", seed, name)
				}
				if !preTombs[tombstoneWorkspace+"/"+w] {
					t.Errorf("seed %d: namespace %s (workspace %s) deleted without its workspace tombstone", seed, name, w)
				}
			}
			assertSurface(t, seed, f, preCounts, pruneKindApp, preApps, postApps, st, preTombs, paused, &cover)
			assertSurface(t, seed, f, preCounts, pruneKindNamespace, preNS, postNS, st, preTombs, paused, &cover)
			if workspaces >= 40 {
				cover.bigFleet++
			}
			if empty {
				cover.emptyDB++
			}
		}
	}
	if cover.admitApp == 0 || cover.admitNS == 0 {
		t.Errorf("never admitted a delete (app=%d ns=%d): the fuzz never exercised the tombstoned path", cover.admitApp, cover.admitNS)
	}
	if cover.noTombstone == 0 {
		t.Error("never held a tombstoneless orphan: the fuzz never exercised the empty/restored-database path")
	}
	if cover.breaker == 0 {
		t.Error("never tripped the breaker: the fuzz never held a bulk delete")
	}
	if cover.paused == 0 {
		t.Error("never held a delete under pause")
	}
	if cover.bigFleet == 0 {
		t.Error("never ran a pass with >= 40 workspaces: the 10-percent-of-owned regime is unexercised")
	}
	if cover.emptyDB == 0 {
		t.Error("never ran a pass against an empty database")
	}
}

// refusalDeltas reports this pass's counter increments by kind and reason.
func refusalSnapshot(f *pruneFleet) map[string]float64 {
	out := map[string]float64{}
	for _, kind := range []string{pruneKindApp, pruneKindNamespace} {
		for _, reason := range []string{pruneRefusedNoTombstone, pruneRefusedBreaker, pruneRefusedPaused} {
			out[kind+"/"+reason] = f.refused(kind, reason)
		}
	}
	return out
}

// assertSurface checks one surface's pass against the pre/post snapshots:
// every kept row-absent object is counted exactly once (tombstoneless as
// no_tombstone, tombstoned as breaker or paused), and the pass is
// all-or-nothing over its tombstoned orphans. preObjs maps the surface's live
// identity (app id, namespace name) to its tombstone scope (app id, workspace
// id); rowPresent reports whether that scope's row exists.
func assertSurface(t *testing.T, seed int64, f *pruneFleet, pre map[string]float64, kind string, preObjs, postObjs map[string]string, st *memStore, tombs map[string]bool, paused bool, cover *struct {
	admitApp, admitNS int
	noTombstone       int
	breaker, paused   int
	bigFleet, emptyDB int
},
) {
	t.Helper()
	st.mu.Lock()
	rows := make(map[string]bool, len(st.apps)+len(st.tenants))
	for id := range st.apps {
		rows["app/"+id] = true
	}
	for id := range st.tenants {
		rows["workspace/"+id] = true
	}
	st.mu.Unlock()
	scope := map[string]string{}
	for id, ws := range preObjs {
		if kind == pruneKindNamespace {
			scope[id] = "workspace/" + ws
		} else {
			scope[id] = "app/" + id
		}
	}
	var wantNo int
	// Every pre-pass tombstoned orphan, whether the pass kept or deleted it.
	var candidates []string
	for id := range preObjs {
		if rows[scope[id]] {
			continue
		}
		if tombs[tombScopeKey(kind, preObjs[id], id)] {
			candidates = append(candidates, id)
		} else if _, ok := postObjs[id]; ok {
			// Kept without a tombstone: the only legal hold is no_tombstone.
			wantNo++
		} else {
			t.Errorf("seed %d: %s %s is gone without its tombstone", seed, kind, id)
		}
	}
	var kept, deleted int
	for _, id := range candidates {
		if _, ok := postObjs[id]; ok {
			kept++
		} else {
			deleted++
		}
	}
	delta := func(reason string) float64 { return f.refused(kind, reason) - pre[kind+"/"+reason] }
	wantHeld := kept
	if got := delta(pruneRefusedNoTombstone); got != float64(wantNo) {
		t.Errorf("seed %d: %s no_tombstone refusals = %v, want %d", seed, kind, got, wantNo)
	}
	held := delta(pruneRefusedBreaker) + delta(pruneRefusedPaused)
	if held != float64(wantHeld) {
		t.Errorf("seed %d: %s breaker+paused refusals = %v, want %d", seed, kind, held, wantHeld)
	}
	if paused && delta(pruneRefusedBreaker) != 0 {
		t.Errorf("seed %d: %s breaker counted %v while paused: pause must name every hold", seed, kind, delta(pruneRefusedBreaker))
	}
	cover.noTombstone += wantNo
	if delta(pruneRefusedBreaker) > 0 {
		cover.breaker++
	}
	if delta(pruneRefusedPaused) > 0 {
		cover.paused++
	}
	if deleted > 0 && deleted != len(candidates) {
		t.Errorf("seed %d: %s pass deleted %d of %d tombstoned orphans: admission is all-or-nothing", seed, kind, deleted, len(candidates))
	}
}

// tombScopeKey maps a kept object's live identity back to its tombstone key:
// Apps are tombstoned by app id, namespaces by their workspace label.
func tombScopeKey(kind, workspace, id string) string {
	if kind == pruneKindNamespace {
		return tombstoneWorkspace + "/" + workspace
	}
	return tombstoneApp + "/" + id
}

func currentStore(f *pruneFleet) *memStore {
	st, ok := f.apps.Store.(*memStore)
	if !ok {
		panic("fuzz uses memStore only")
	}
	return st
}

func copyTombs(m *memStore) map[string]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]bool, len(m.tombstones))
	for k, v := range m.tombstones {
		out[k] = v
	}
	return out
}

func liveApps(t *testing.T, cl client.Client) map[string]string {
	t.Helper()
	var list appv1alpha1.AppList
	if err := cl.List(context.Background(), &list, client.MatchingLabels{LabelManagedBy: ManagedByValue}); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for i := range list.Items {
		id := list.Items[i].Labels[LabelAppID]
		if id == "" {
			continue
		}
		out[id] = list.Items[i].Namespace
	}
	return out
}

func liveNamespaces(t *testing.T, cl client.Client) map[string]string {
	t.Helper()
	var list corev1.NamespaceList
	if err := cl.List(context.Background(), &list, client.MatchingLabels{LabelManagedBy: ManagedByValue}); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for i := range list.Items {
		ws := list.Items[i].Labels[LabelWorkspace]
		if ws == "" {
			continue
		}
		out[list.Items[i].Name] = ws
	}
	return out
}

func liveAppIDs(t *testing.T, cl client.Client) []string {
	ids := []string{}
	for id := range liveApps(t, cl) {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func liveTenantIDs(m *memStore) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := []string{}
	for id := range m.tenants {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
