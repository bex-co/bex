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

package sniproxy

import (
	"math/rand"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// coversList is covers over the DatabaseList holding keys.
func coversList(l *Loaded, keys []types.NamespacedName) bool {
	items := make([]Database, 0, len(keys))
	for _, key := range keys {
		items = append(items, Database{ObjectMeta: metav1.ObjectMeta{Namespace: key.Namespace, Name: key.Name}})
	}
	return l.covers(&DatabaseList{Items: items})
}

// TestLoadedCoversExactlyTheAppliedKeys (w1/196) pins the contract the
// proxy's start relies on: the table covers a list exactly when every key on
// the list was applied, so an empty table loads at once and a resource that
// leaves the list is never waited for. Each round applies its universe in a
// random order with duplicate and unknown reports sprinkled in, probes random
// sublists along the way, and ends — as await does — at the first cover.
// The oracle models that contract independently of the implementation: any
// divergence fails.
func TestLoadedCoversExactlyTheAppliedKeys(t *testing.T) {
	t.Parallel()
	const seed = 196196
	rng := rand.New(rand.NewSource(seed))

	var (
		emptyCovers      int // covers over an empty list is true: an empty table loads at once
		shrunkCovers     int // covers over a list missing universe members follows the members left
		fullCovers       int // covers over the whole universe ends the round
		unknownApplied   int // Applied for a key the universe never held
		duplicateApplied int // Applied twice for one key
	)
	const rounds = 120
	for r := range rounds {
		universe := make([]types.NamespacedName, r%6)
		for i := range universe {
			universe[i] = types.NamespacedName{Namespace: "tea-load", Name: string(rune('a'+r%26)) + string(rune('0'+i))}
		}
		pending := append([]types.NamespacedName(nil), universe...)
		rng.Shuffle(len(pending), func(i, j int) { pending[i], pending[j] = pending[j], pending[i] })

		loaded := &Loaded{}
		applied := map[types.NamespacedName]bool{}
		latched := false
		cover := func(list []types.NamespacedName) bool {
			want := true
			for _, key := range list {
				if !applied[key] {
					want = false
					break
				}
			}
			if got := coversList(loaded, list); got != want {
				t.Fatalf("round %d: covers(%v) = %v, want %v (applied %v)",
					r, list, got, want, applied)
			}
			return want
		}

		for _, key := range pending {
			if rng.Intn(4) == 0 {
				loaded.Applied(types.NamespacedName{Namespace: "tea-load", Name: "stranger"})
				unknownApplied++
			}
			loaded.Applied(key)
			applied[key] = true
			if len(applied) > 1 && rng.Intn(2) == 0 {
				for dup := range applied {
					loaded.Applied(dup)
					duplicateApplied++
					break
				}
			}
			if sub := pending[:rng.Intn(len(pending))]; !latched && cover(sub) {
				latched = true
				if len(sub) == 0 {
					emptyCovers++
				} else {
					shrunkCovers++
				}
			}
		}
		// Await's last poll lists the whole table: every member applied, so
		// it covers — unless an earlier sublist already did.
		if !latched {
			if !cover(universe) {
				t.Fatalf("round %d: covers of the fully applied universe is false", r)
			}
			fullCovers++
		}
	}
	for name, got := range map[string]int{
		"empty cover": emptyCovers, "shrunk cover": shrunkCovers, "full cover": fullCovers,
		"unknown Applied": unknownApplied, "duplicate Applied": duplicateApplied,
	} {
		if got == 0 {
			t.Fatalf("seed %d never exercised %s", seed, name)
		}
	}
}
