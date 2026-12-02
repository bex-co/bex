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

package tiers

import "strings"

// Input aliases map Render CLI/help spellings onto bex's catalog IDs (w8/011).
// Only unambiguous overlaps are accepted — no "nearest larger tier" guesses
// that would mis-size or misprice. Spec-based names with no bex rung stay 400.

// postgresInputAliases: Render's modern Nc-Ng / underscore legacy names that
// match a bex Postgres rung (free and 1c-2g are already identical).
var postgresInputAliases = map[string]string{
	"0.1c-256mb":  "basic-256mb",
	"0.5c-1g":     "basic-1gb",
	"1c-4g":       "pro-4gb",
	"2c-4g":       "basic-4gb",
	"basic_256mb": "basic-256mb",
	"basic_1gb":   "basic-1gb",
	"pro_4gb":     "pro-4gb",
	"basic_4gb":   "basic-4gb",
}

// postgresSpecIDs is the spec-based spelling of each rung that has one — the
// "c-" half of postgresInputAliases, spelled out so the reverse lookup needs
// no string heuristic and cannot depend on map iteration order.
var postgresSpecIDs = map[string]string{
	"basic-256mb": "0.1c-256mb",
	"basic-1gb":   "0.5c-1g",
	"pro-4gb":     "1c-4g",
	"basic-4gb":   "2c-4g",
}

// PostgresSpecID is a Postgres rung's Render spec-based plan id ("0.1c-256mb"
// for basic-256mb), for a message about a plan the caller did not name; a rung
// without one keeps its id (w8/246).
func PostgresSpecID(id string) string {
	if spec, ok := postgresSpecIDs[id]; ok {
		return spec
	}
	return id
}

// valkeyInputAliases: Render's Key Value size plan ids onto bex's rungs, which
// keep Render's legacy names (render.com/docs/compute-plans: "Legacy plan
// names remain valid across all Render tooling"). 3g and 50g have no legacy
// name and are ids themselves (w5/m266).
var valkeyInputAliases = map[string]string{
	"256mb": "starter",
	"1g":    "standard",
	"5g":    "pro",
	"10g":   "pro_plus",
	"20g":   "pro_max",
	"40g":   "pro_ultra",
}

// computeInputAliases: Render's spec-based compute plan IDs (render.com/docs/
// blueprint-spec `plan`, the default for a new service since 2026-10 is
// 0.5c-512mb) whose CPU/RAM equal a bex compute rung exactly (tiers.yaml). The
// larger and odd-shaped sizes (2c-8g, 12c-96g, ...) have no bex rung and stay
// unknown (w1/m170).
var computeInputAliases = map[string]string{
	"0.5c-512mb": "starter",
	"1c-2g":      "standard",
	"2c-4g":      "pro",
	"4c-8g":      "pro-plus",
	"4c-16g":     "pro-max",
	"8c-32g":     "pro-ultra",
}

// computeSpecIDs is each compute rung's Render plan ID — computeInputAliases
// spelled the other way, written out as postgresSpecIDs is so a second alias
// for one rung cannot make the reverse lookup depend on map iteration order.
// TestComputeSpecID holds the two directions together.
var computeSpecIDs = map[string]string{
	"starter":   "0.5c-512mb",
	"standard":  "1c-2g",
	"pro":       "2c-4g",
	"pro-plus":  "4c-8g",
	"pro-max":   "4c-16g",
	"pro-ultra": "8c-32g",
}

// ComputeSpecID is a compute rung's Render plan ID ("0.5c-512mb" for starter),
// the name Render's dashboard shows beside the legacy one since 2026-08-26
// (w6/m483). A rung without one, free included, keeps its id.
func ComputeSpecID(id string) string {
	if spec, ok := computeSpecIDs[id]; ok {
		return spec
	}
	return id
}

// SpaceVariants returns every id's Render Blueprint space spelling — the id
// with each underscore spelled as a space — for the ids that carry one, so
// entry surfaces (REST schema gates, MCP input schemas) admit exactly the
// multi-word spellings the catalog normalization accepts. Derived from the
// catalog rather than listed, so a new multi-word tier cannot drift apart.
func SpaceVariants(ids []string) []string {
	var out []string
	for _, id := range ids {
		if space := strings.ReplaceAll(id, "_", " "); space != id {
			out = append(out, space)
		}
	}
	return out
}

// CanonicalID maps a Postgres plan input (bex id or accepted Render alias) to
// the Database CRD's spec.plan spelling. Unknown inputs are returned unchanged
// so ByID can still reject them.
func (c PostgresCatalog) CanonicalID(id string) string {
	if id == "" {
		return id
	}
	if _, ok := c.byID[id]; ok {
		return id
	}
	if canon, ok := postgresInputAliases[id]; ok {
		return canon
	}
	return id
}

// CanonicalID maps a Key Value plan input (bex id or accepted Render alias) to
// the KeyValue CRD's spec.plan spelling. Render's Blueprint schema spells the
// legacy names with a space ("pro plus"), its API with an underscore.
func (c ValkeyCatalog) CanonicalID(id string) string {
	if id == "" {
		return id
	}
	if _, ok := c.byID[id]; ok {
		return id
	}
	// Render's Blueprint schema spells a legacy name with a space; the catalog
	// keys it with the underscore its API uses.
	underscored := strings.ReplaceAll(id, " ", "_")
	if _, ok := c.byID[underscored]; ok {
		return underscored
	}
	if canon, ok := valkeyInputAliases[id]; ok {
		return canon
	}
	return id
}
