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

package jobs

import (
	"testing"
	"time"
)

// bound reads an empty test value as an omitted bound (nil), the way a surface
// that never saw the argument hands it over.
func bound(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// TestFilterFromStringsTakesAnInvertedWindowOnEachPair: Render lists no job
// for a window that ends before it starts, and refuses none (w6/m1173).
func TestFilterFromStringsTakesAnInvertedWindowOnEachPair(t *testing.T) {
	early, late := "2026-07-01T00:00:00Z", "2026-07-01T01:00:00Z"
	for _, name := range []string{"created", "started", "finished"} {
		args := map[string][2]string{"created": {}, "started": {}, "finished": {}}
		args[name] = [2]string{early, late}
		f, err := FilterFromStrings(nil, bound(args["created"][0]), bound(args["created"][1]), bound(args["started"][0]), bound(args["started"][1]), bound(args["finished"][0]), bound(args["finished"][1]), "", 0)
		if err != nil {
			t.Errorf("%s inverted = %v, want it taken", name, err)
		}
		windows := map[string][2]time.Time{"created": {f.CreatedBefore, f.CreatedAfter}, "started": {f.StartedBefore, f.StartedAfter}, "finished": {f.FinishedBefore, f.FinishedAfter}}
		if got := windows[name]; !got[0].Before(got[1]) {
			t.Errorf("%s inverted kept %v, want both bounds", name, got)
		}
	}
	if _, err := FilterFromStrings(nil, &early, &early, nil, nil, nil, nil, "", 0); err != nil {
		t.Errorf("equal pair = %v, want valid", err)
	}
}
