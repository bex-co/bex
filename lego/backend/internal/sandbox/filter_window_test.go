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

package sandbox

import (
	"errors"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func timeOrZero(at *time.Time) time.Time {
	if at == nil {
		return time.Time{}
	}
	return *at
}

func TestValidatePtrWindowRefusesAnInvertedWindow(t *testing.T) {
	early := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	err := validatePtrWindow(&late, &early)
	if !errors.Is(err, core.ErrBadRequest) || err.Error() != "bad request: createdAfter must be before or equal to createdBefore" {
		t.Fatalf("inverted = %v", err)
	}
	for _, c := range [][2]*time.Time{{&early, &early}, {&late, nil}, {nil, &early}, {nil, nil}} {
		if err := validatePtrWindow(c[0], c[1]); err != nil {
			t.Errorf("window %v = %v, want valid", c, err)
		}
	}
}

// Every list's createdAfter/createdBefore window is exclusive on both ends,
// matching Render (core.TimeWindow, and the store's created_at SQL): a row
// stamped exactly at either bound is outside. The sandbox group lists judge
// the same window over in-memory rows and must agree cell for cell.
func TestCreatedWithinMatchesTheSharedExclusiveWindow(t *testing.T) {
	early := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	mid := early.Add(time.Hour)
	late := early.Add(2 * time.Hour)
	for _, c := range []struct {
		name       string
		at         time.Time
		after      *time.Time
		before     *time.Time
		wantInside bool
	}{
		{"at the after bound", early, &early, &late, false},
		{"at the before bound", late, &early, &late, false},
		{"inside", mid, &early, &late, true},
		{"before the window", early.Add(-time.Second), &early, &late, false},
		{"after the window", late.Add(time.Second), &early, &late, false},
		{"at an equal pair", early, &early, &early, false},
		{"no bounds", early, nil, nil, true},
		{"after bound only, at it", early, &early, nil, false},
		{"before bound only, at it", early, nil, &early, false},
	} {
		box := Sandbox{CreatedAt: &c.at}
		if got := createdWithin(box, c.after, c.before); got != c.wantInside {
			t.Errorf("%s: createdWithin(%v, after=%v, before=%v) = %v, want %v", c.name, c.at, c.after, c.before, got, c.wantInside)
		}
		if got := inExclusiveWindow(c.at, c.after, c.before); got != c.wantInside {
			t.Errorf("%s: inExclusiveWindow = %v, want %v", c.name, got, c.wantInside)
		}
		shared := core.TimeWindow{After: timeOrZero(c.after), Before: timeOrZero(c.before)}
		if got := shared.ContainsTime(c.at); got != c.wantInside {
			t.Errorf("%s: core.TimeWindow.ContainsTime = %v, want %v (the shared window this list must match)", c.name, got, c.wantInside)
		}
	}
	if createdWithin(Sandbox{}, &early, nil) {
		t.Error("a sandbox with no creation time inside a bounded window: admitted, want excluded")
	}
}
