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

package staticserver

import (
	"fmt"
	"net/http"
	"testing"
)

// The marks are bounded: a path marked twice keeps one place, a HEAD's take
// clears its mark once, and once the ring is full a new mark overwrites the
// oldest, but not a path's newer mark where a taken one stood.
func TestMissMarksKeepTheNewestWithinTheirBound(t *testing.T) {
	m := newEdgeMarks(3)
	m.mark("a")
	m.mark("b")
	m.mark("b")
	if len(m.marks) != 2 {
		t.Fatalf("marked %d paths, want 2: b marked twice keeps one place", len(m.marks))
	}
	if !m.take("a") || m.take("a") {
		t.Fatal("a take cleared no mark, or the same mark twice")
	}
	m.mark("a") // a again, in the third place
	m.mark("c") // the first place, where a's taken mark stood
	m.mark("d") // the second place, b's, now the oldest
	if !m.take("a") || m.take("b") || !m.take("c") || !m.take("d") {
		t.Fatalf("want a, c and d marked and b overwritten")
	}
	if len(m.marks) != 0 {
		t.Fatalf("%d marks left after taking every one", len(m.marks))
	}

	// A flood of missing paths holds no more than the bound.
	h, _ := newTestHandler(t, Site{NoSPAFallback: true}, nil)
	for i := range maxMissMarks + 100 {
		do(h, http.MethodGet, fmt.Sprintf("/flood-%d", i))
	}
	if n := len(h.missMarks.marks); n != maxMissMarks {
		t.Fatalf("a flood left %d marks, want the bound %d", n, maxMissMarks)
	}
}
