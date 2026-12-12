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

// Package datacenters is where bex runs resources: the catalog of its data
// centers and the map from each Render region to one of them
// (docs/ADR128-regions-and-data-centers.md, w10/m1020). A Render region is
// compatibility metadata a resource reads back; its data center is where it
// runs. bex-api and the operator both read this one definition, so another
// data center is a catalog row and a map entry, not a redesign.
package datacenters

import "slices"

// StatusActive marks a data center that new resources are placed in.
const StatusActive = "active"

// DataCenter is one place bex runs resources.
type DataCenter struct {
	// ID is the provider's location code, the value a resource records
	// (appv1alpha1.AnnotationDataCenter): "fsn1".
	ID string
	// Name is how bex names it to people: "Falkenstein, Germany".
	Name     string
	City     string
	Country  string
	Provider string
	Status   string
}

// Falkenstein is Hetzner's fsn1, where every bex resource runs today.
const Falkenstein = "fsn1"

// catalog lists every data center, the default first.
var catalog = []DataCenter{{
	ID:       Falkenstein,
	Name:     "Falkenstein, Germany",
	City:     "Falkenstein",
	Country:  "Germany",
	Provider: "Hetzner",
	Status:   StatusActive,
}}

// RenderRegions is Render's region enum, as pinned in both its OpenAPI spec and
// its Blueprint schema: every region the API, a Blueprint, the Render CLI or
// Terraform may name.
var RenderRegions = []string{"frankfurt", "ohio", "oregon", "singapore", "virginia"}

// LegacyRegion is what a resource that records no region reads back: Render's
// default, oregon, which every resource created without a region read back
// before new ones recorded frankfurt (w8/m784, w10/m1020).
const LegacyRegion = "oregon"

// EffectiveRegion is the region a resource that records region reads back:
// region when it is a Render region, else LegacyRegion.
func EffectiveRegion(region string) string {
	if slices.Contains(RenderRegions, region) {
		return region
	}
	return LegacyRegion
}

// regionDataCenters maps each Render region to the data center a resource
// that names it is created in. Every region maps to Falkenstein while bex has
// one data center; a second one moves the regions nearest it (ADR128).
var regionDataCenters = map[string]string{
	"frankfurt": Falkenstein,
	"ohio":      Falkenstein,
	"oregon":    Falkenstein,
	"singapore": Falkenstein,
	"virginia":  Falkenstein,
}

// Default is the data center a resource is in when nothing maps it elsewhere.
func Default() DataCenter {
	return catalog[0]
}

// Lookup returns the data center with id.
func Lookup(id string) (DataCenter, bool) {
	for _, dc := range catalog {
		if dc.ID == id {
			return dc, true
		}
	}
	return DataCenter{}, false
}

// ForRegion is the data center a resource that names region is created in: the
// region's mapped one, or Default for a value outside Render's enum (BEX_REGION's
// own spelling, a dev cluster's, or none).
func ForRegion(region string) DataCenter {
	if dc, ok := Lookup(regionDataCenters[region]); ok {
		return dc
	}
	return Default()
}

// Recorded is the data center a resource records (id, from
// appv1alpha1.AnnotationDataCenter), or the one its region maps to when it
// records none or one the catalog does not hold.
func Recorded(id, region string) DataCenter {
	if dc, ok := Lookup(id); ok {
		return dc
	}
	return ForRegion(region)
}
