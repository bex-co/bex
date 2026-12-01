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

package keyvalue

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m726: the in-memory agreement matrix. Two packages decide whether a
// store persists nothing from the same catalog, through different functions:
// bex-api's inMemory (tiers.Valkey.EffectiveStorageGB == 0, driving the
// KEY_VALUE_FREE_IN_MEMORY refusals, viewPersistenceMode, the inMemory view
// bit and the metrics capacity line) and the operator's
// tiers.Valkey.ForStore(plan, effectiveGB).InMemory (driving the claimless
// StatefulSet, the forced-off server args, the skipped LUKS key and
// persistence initializer, and the upgrade replacement). If either side's
// size arithmetic drifts from the other's, bex-api refuses durability the
// operator provisions, or the operator runs claimless a store bex-api reads
// as durable. This matrix drives both real functions over every plan and the
// storage boundaries and asserts they agree in every cell.
//
// The operator feeds ForStore a grow-only effective size that is always >=
// EffectiveStorageGB (it also folds in StatefulSet/PVC sizes, which only a
// wiped status or a hand-applied CR can make exceed the API-reachable
// inputs), so agreement here covers every state the API writers admit.
func TestInMemoryAgreementMatrix(t *testing.T) {
	plans := append([]string{"", "no-such-plan"}, tiers.Valkey.IDs()...)
	specs := []int32{0, 1, 5}
	allocs := []int32{0, 1, 5}
	nPlans, nSpecs, nAllocs := len(plans), len(specs), len(allocs)
	freeTier, ok := tiers.Valkey.ByID("free")
	if !ok || freeTier.WithVolume == nil {
		t.Fatal("the free tier must carry its pre-m726 WithVolume shape")
	}

	var cells, inMemoryCells, volumeCells, legacyCells, unknownCells int
	for i := 0; i < nPlans; i++ {
		for j := 0; j < nSpecs; j++ {
			for k := 0; k < nAllocs; k++ {
				plan, spec, alloc := plans[i], specs[j], allocs[k]
				cells++
				kv := &appv1alpha1.KeyValue{
					ObjectMeta: metav1.ObjectMeta{Name: "red-matrix", Namespace: "default"},
					Spec:       appv1alpha1.KeyValueSpec{Name: "matrix", Plan: plan, StorageGB: spec, PersistenceMode: "journal-snapshot"},
					Status:     appv1alpha1.KeyValueStatus{AllocatedStorageGB: alloc},
				}
				effective := tiers.Valkey.EffectiveStorageGB(plan, spec, alloc)
				got := inMemory(kv)
				want := effective == 0
				if got != want {
					t.Errorf("plan %q spec %d alloc %d: inMemory = %v, want %v (effective %d)", plan, spec, alloc, got, want, effective)
				}
				// The operator's constructor, fed the same effective size,
				// must reach the same verdict.
				if forStore := tiers.Valkey.ForStore(plan, effective); forStore.InMemory() == got {
					// Agreed: nothing to do; the branch is counted below.
				} else {
					t.Errorf("plan %q spec %d alloc %d: inMemory = %v but ForStore(%q, %d).InMemory() = %v", plan, spec, alloc, got, plan, effective, forStore.InMemory())
				}
				// The view follows the same verdict: off + inMemory exactly
				// when in memory, the spec's own mode otherwise.
				view := kvView(kv)
				if got {
					inMemoryCells++
					if view.PersistenceMode != appv1alpha1.KeyValuePersistenceOff || !view.InMemory {
						t.Errorf("plan %q spec %d alloc %d: in-memory view = mode %q inMemory %v, want off + true", plan, spec, alloc, view.PersistenceMode, view.InMemory)
					}
				} else {
					volumeCells++
					if view.PersistenceMode != "journal_snapshot" || view.InMemory {
						t.Errorf("plan %q spec %d alloc %d: volume view = mode %q inMemory %v, want journal_snapshot + false", plan, spec, alloc, view.PersistenceMode, view.InMemory)
					}
				}
				// A Free store with storage keeps its pre-m726 volume shape:
				// ForStore folds WithVolume into the resolved tier (and
				// clears the marker so it cannot apply twice).
				if plan == "free" && (spec > 0 || alloc > 0) {
					resolved := tiers.Valkey.ForStore(plan, effective)
					if resolved.Memory != freeTier.WithVolume.Memory || resolved.StorageGB != freeTier.WithVolume.StorageGB || resolved.ContainerMemory != "" || resolved.WithVolume != nil {
						t.Errorf("plan %q spec %d alloc %d: legacy shape = %+v, want %+v folded in", plan, spec, alloc, resolved, freeTier.WithVolume)
					}
				}
				if i < 2 {
					unknownCells++
				}
				if plan == "free" && alloc > 0 {
					legacyCells++
				}
			}
		}
	}
	if want := nPlans * nSpecs * nAllocs; cells != want {
		t.Fatalf("matrix covered %d cells, want %d", cells, want)
	}
	// Every claimed branch must have been hit: both verdicts, the legacy
	// Free-with-volume shape, and the empty/unknown plan spellings.
	if inMemoryCells == 0 || volumeCells == 0 || legacyCells == 0 || unknownCells == 0 {
		t.Fatalf("coverage counters = in-memory %d volume %d legacy %d empty/unknown-plan %d, want every branch hit",
			inMemoryCells, volumeCells, legacyCells, unknownCells)
	}
	t.Logf("agreement holds over %d cells (%d in-memory, %d volume)", cells, inMemoryCells, volumeCells)
}

// The anchors the matrix generalizes: a new Free store is in memory, a paid
// store never is, and a Free store that already holds storage (a pre-m726
// volume, or a hand-written spec asking for one) is not.
func TestInMemoryAnchors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		plan  string
		spec  int32
		alloc int32
		want  bool
	}{
		{"a new Free store is in memory", "free", 0, 0, true},
		{"a plan-less store resolves to the free default", "", 0, 0, true},
		{"a starter store has a volume", "starter", 0, 0, false},
		{"a Free store holding an allocation keeps its volume", "free", 0, 1, false},
		{"a Free spec asking for storage is not in memory", "free", 1, 0, false},
	} {
		kv := &appv1alpha1.KeyValue{
			Spec:   appv1alpha1.KeyValueSpec{Plan: tc.plan, StorageGB: tc.spec},
			Status: appv1alpha1.KeyValueStatus{AllocatedStorageGB: tc.alloc},
		}
		if got := inMemory(kv); got != tc.want {
			t.Errorf("%s: inMemory = %v, want %v", tc.name, got, tc.want)
		}
	}
}
