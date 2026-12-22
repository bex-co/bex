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

package objectstorage

import (
	"errors"
	"strings"
	"testing"
)

// A region or location constraint bex does not serve is refused naming the
// regions bex has, never the value asked for: it may be a secret pasted into
// the path or the XML (w34-routine/464).
func TestRegionNotOfferedNeverRepeatsTheValue(t *testing.T) {
	const marker = "SECRET-MARKER-7f3a"
	_, parseErr := ParseRegion(marker)
	_, constraintErr := RegionFromLocationConstraint(marker)
	for name, err := range map[string]error{"ParseRegion": parseErr, "RegionFromLocationConstraint": constraintErr} {
		var named *RegionNotOfferedError
		if !errors.Is(err, ErrRegionNotOffered) || !errors.As(err, &named) {
			t.Fatalf("%s = %v, want a RegionNotOfferedError", name, err)
		}
		if msg := err.Error(); strings.Contains(msg, marker) || !strings.Contains(msg, "oregon and frankfurt") {
			t.Errorf("%s = %q, want the offered regions without the value", name, msg)
		}
	}
}
