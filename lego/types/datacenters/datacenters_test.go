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

package datacenters

import (
	"maps"
	"slices"
	"testing"
)

// Every Render region maps to a data center the catalog holds, and the map
// names no region outside Render's enum (ADR128's region map).
func TestEveryRenderRegionMapsToACatalogDataCenter(t *testing.T) {
	mapped := slices.Sorted(maps.Keys(regionDataCenters))
	if !slices.Equal(mapped, RenderRegions) {
		t.Fatalf("mapped regions = %v, want Render's %v", mapped, RenderRegions)
	}
	for _, region := range RenderRegions {
		if _, ok := Lookup(regionDataCenters[region]); !ok {
			t.Errorf("region %q maps to %q, which the catalog does not hold", region, regionDataCenters[region])
		}
	}
}

// The user's decision of 2026-12-10/11: bex has one data center, in
// Falkenstein, Germany, and every Render region maps to it.
func TestTheOneDataCenterIsFalkensteinGermany(t *testing.T) {
	want := DataCenter{ID: "fsn1", Name: "Falkenstein, Germany", City: "Falkenstein", Country: "Germany", Provider: "Hetzner", Status: StatusActive}
	if len(catalog) != 1 || catalog[0] != want {
		t.Fatalf("catalog = %+v, want only %+v", catalog, want)
	}
	if Default() != want {
		t.Fatalf("Default() = %+v, want %+v", Default(), want)
	}
	for _, region := range append(slices.Clone(RenderRegions), "", "fsn1", "local-capd") {
		if got := ForRegion(region); got.ID != Falkenstein {
			t.Errorf("ForRegion(%q) = %q, want fsn1", region, got.ID)
		}
	}
}

// A recorded data center wins over the region's; an unknown or absent one
// falls back to the region's map entry.
func TestRecordedPrefersTheRecordedID(t *testing.T) {
	saved := catalog
	t.Cleanup(func() { catalog = saved })
	catalog = append(slices.Clone(saved), DataCenter{ID: "ash", Name: "Ashburn, USA", Status: StatusActive})

	if got := Recorded("ash", "frankfurt"); got.ID != "ash" {
		t.Fatalf("Recorded(ash, frankfurt) = %q, want the recorded ash", got.ID)
	}
	if got := Recorded("", "virginia"); got.ID != Falkenstein {
		t.Fatalf("Recorded(\"\", virginia) = %q, want the region's fsn1", got.ID)
	}
	if got := Recorded("nowhere", "oregon"); got.ID != Falkenstein {
		t.Fatalf("Recorded(nowhere, oregon) = %q, want the region's fsn1", got.ID)
	}
}
