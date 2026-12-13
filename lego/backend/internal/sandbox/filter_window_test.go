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
