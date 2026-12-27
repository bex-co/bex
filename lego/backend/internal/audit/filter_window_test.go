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

package audit

import (
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func TestFilterOfRefusesAnInvertedWindow(t *testing.T) {
	// Render prints both times to the second, in the offset sent (w6/m1173).
	early, late := "2026-07-01T00:00:00-05:00", "2026-07-01T06:00:00.25Z"
	_, err := FilterOf(&late, &early, "", "", 0)
	if !errors.Is(err, core.ErrBadRequest) ||
		err.Error() != "end time (2026-07-01T00:00:00-05:00) cannot be before start time (2026-07-01T06:00:00Z)" {
		t.Fatalf("inverted = %v", err)
	}
	if _, err := FilterOf(&early, &early, "", "", 0); err != nil {
		t.Fatalf("equal pair = %v, want valid", err)
	}
}
