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

package registrycreds

import (
	"slices"
	"testing"
)

func TestFilterCredentialViewsIsRESTsList(t *testing.T) {
	views := []CredentialView{
		{ID: "rgc-1", Name: "a", Host: "ghcr.io", Username: "u1", CreatedAt: "2026-07-01T00:00:00Z", UpdatedAt: "2026-07-01T00:00:00Z"},
		{ID: "rgc-2", Name: "b", Host: "docker.io", Username: "u2", CreatedAt: "2026-07-09T00:00:00Z", UpdatedAt: "2026-07-09T00:00:00Z"},
		{ID: "rgc-3", Name: "c", Host: "docker.io", Username: "u2", CreatedAt: "2026-07-10T00:00:00Z", UpdatedAt: "2026-07-10T00:00:00Z"},
	}
	ids := func(args map[string]any) []string {
		t.Helper()
		out, err := filterCredentialViews(args, views)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range out {
			got = append(got, v.ID)
		}
		return got
	}
	for name, tc := range map[string]struct {
		args map[string]any
		want []string
	}{
		"no filter":       {map[string]any{}, []string{"rgc-1", "rgc-2", "rgc-3"}},
		"a name":          {map[string]any{"name": []any{"b"}}, []string{"rgc-2"}},
		"a username":      {map[string]any{"username": []any{"u2"}}, []string{"rgc-2", "rgc-3"}},
		"a window":        {map[string]any{"createdAfter": "2026-07-05T00:00:00Z", "createdBefore": "2026-07-10T00:00:00Z"}, []string{"rgc-2"}},
		"a page of one":   {map[string]any{"limit": 1}, []string{"rgc-1"}},
		"the next page":   {map[string]any{"limit": 1, "cursor": "rgc-1"}, []string{"rgc-2"}},
		"a filter + page": {map[string]any{"username": []any{"u2"}, "limit": 1}, []string{"rgc-2"}},
		// A zero is every row, as REST reads it (w6/m1164).
		"a limit of zero":             {map[string]any{"limit": 0}, []string{"rgc-1", "rgc-2", "rgc-3"}},
		"a limit of zero after rgc-1": {map[string]any{"limit": 0, "cursor": "rgc-1"}, []string{"rgc-2", "rgc-3"}},
	} {
		if got := ids(tc.args); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	for name, args := range map[string]map[string]any{
		"an unknown registry type": {"type": []any{"nowhere"}},
		"a bad time":               {"updatedAfter": "x"},
		"a negative limit":         {"limit": -1},
	} {
		if _, err := filterCredentialViews(args, views); err == nil {
			t.Errorf("%s: no refusal", name)
		}
	}
}
