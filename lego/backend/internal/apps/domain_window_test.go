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

package apps

import (
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func TestFilterDomainsRefusesAnInvertedWindow(t *testing.T) {
	early, late := "2026-07-01T00:00:00Z", "2026-07-01T01:00:00Z"
	_, err := filterDomains(nil, domainFilter{CreatedBefore: &early, CreatedAfter: &late})
	if !errors.Is(err, core.ErrBadRequest) || err.Error() != "bad request: createdAfter must be before or equal to createdBefore" {
		t.Fatalf("inverted = %v", err)
	}
	if _, err := filterDomains(nil, domainFilter{CreatedBefore: &early, CreatedAfter: &early}); err != nil {
		t.Fatalf("equal pair = %v, want valid", err)
	}
}
