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
	"net/url"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestEnvGroupListFilterKeepsNoneInAnInvertedWindow: Render lists no group for
// a window that ends before it starts, and refuses none (w6/m1173).
func TestEnvGroupListFilterKeepsNoneInAnInvertedWindow(t *testing.T) {
	at := time.Date(2026, 7, 1, 0, 30, 0, 0, time.UTC)
	for _, name := range []string{"created", "updated"} {
		u, _ := url.Parse("/v1/env-groups?" + name + "Before=2026-07-01T00:00:00Z&" + name + "After=2026-07-01T01:00:00Z")
		filter, err := envGroupListFilter(u)
		if err != nil {
			t.Fatalf("%s inverted = %v, want it taken", name, err)
		}
		if matchesEnvGroupFilter(store.EnvGroup{CreatedAt: at, UpdatedAt: at}, filter) {
			t.Errorf("%s inverted keeps a group", name)
		}
	}
	u, _ := url.Parse("/v1/env-groups?createdBefore=2026-07-01T00:00:00Z&createdAfter=2026-07-01T00:00:00Z")
	if _, err := envGroupListFilter(u); err != nil {
		t.Errorf("equal pair = %v, want valid", err)
	}
}
