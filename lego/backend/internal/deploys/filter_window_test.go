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

package deploys

import (
	"testing"
	"time"
)

// TestFilterOfTakesAnInvertedWindowOnEachPair: Render lists no deploy for a
// window that ends before it starts, and refuses none (w6/m1173).
func TestFilterOfTakesAnInvertedWindowOnEachPair(t *testing.T) {
	early, late := "2026-07-01T00:00:00Z", "2026-07-01T01:00:00Z"
	for _, name := range []string{"created", "updated", "finished"} {
		args := map[string][2]*string{"created": {}, "updated": {}, "finished": {}}
		args[name] = [2]*string{&early, &late} // before, after
		f, err := FilterOf(nil, args["created"][0], args["created"][1], args["updated"][0], args["updated"][1], args["finished"][0], args["finished"][1], "", 0)
		if err != nil {
			t.Errorf("%s inverted = %v, want it taken", name, err)
		}
		windows := map[string][2]time.Time{"created": {f.CreatedBefore, f.CreatedAfter}, "updated": {f.UpdatedBefore, f.UpdatedAfter}, "finished": {f.FinishedBefore, f.FinishedAfter}}
		if got := windows[name]; !got[0].Before(got[1]) {
			t.Errorf("%s inverted kept %v, want both bounds", name, got)
		}
	}
	if _, err := FilterOf(nil, &early, &early, nil, nil, nil, nil, "", 0); err != nil {
		t.Errorf("equal pair = %v, want valid", err)
	}
}
