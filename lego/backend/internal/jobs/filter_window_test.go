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
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// bound reads an empty test value as an omitted bound (nil), the way a surface
// that never saw the argument hands it over.
func bound(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func TestFilterFromStringsRefusesAnInvertedWindowOnEachPair(t *testing.T) {
	early, late := "2026-07-01T00:00:00Z", "2026-07-01T01:00:00Z"
	for _, name := range []string{"created", "started", "finished"} {
		args := map[string][2]string{"created": {}, "started": {}, "finished": {}}
		args[name] = [2]string{early, late}
		_, err := FilterFromStrings(nil, bound(args["created"][0]), bound(args["created"][1]), bound(args["started"][0]), bound(args["started"][1]), bound(args["finished"][0]), bound(args["finished"][1]), "", 0)
		want := "bad request: " + name + "After must be before or equal to " + name + "Before"
		if !errors.Is(err, core.ErrBadRequest) || err.Error() != want {
			t.Errorf("%s inverted = %v, want %q", name, err, want)
		}
	}
	if _, err := FilterFromStrings(nil, &early, &early, nil, nil, nil, nil, "", 0); err != nil {
		t.Errorf("equal pair = %v, want valid", err)
	}
}
