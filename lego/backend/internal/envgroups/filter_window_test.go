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

package envgroups

import (
	"errors"
	"net/url"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func TestEnvGroupListFilterRefusesAnInvertedWindow(t *testing.T) {
	for _, name := range []string{"created", "updated"} {
		u, _ := url.Parse("/v1/env-groups?" + name + "Before=2026-07-01T00:00:00Z&" + name + "After=2026-07-01T01:00:00Z")
		_, err := envGroupListFilter(u)
		if !errors.Is(err, core.ErrBadRequest) || err.Error() != "bad request: "+name+"After must be before or equal to "+name+"Before" {
			t.Errorf("%s inverted = %v", name, err)
		}
	}
	u, _ := url.Parse("/v1/env-groups?createdBefore=2026-07-01T00:00:00Z&createdAfter=2026-07-01T00:00:00Z")
	if _, err := envGroupListFilter(u); err != nil {
		t.Errorf("equal pair = %v, want valid", err)
	}
}
