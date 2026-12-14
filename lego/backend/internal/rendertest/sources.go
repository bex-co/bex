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

package rendertest

import (
	"slices"
	"strings"
)

// Source is a resource-metadata source a test server can run without. A
// production bex-api always has each one (BEX_DASHBOARD_URL, the workspace
// store and the identity reader), so a field missing because a test
// server lacks one is a fixture gap, not a divergence from Render. Wrap excuses
// that omission only for a server that really lacks the source; a server
// configured like production is held to the full schema, so a read that drops
// the field fails the test that served it.
type Source string

// Every server has `region`: a resource reads back the Render region it
// records, whatever BEX_REGION is (resourcemeta.ResourceRegion, ADR128).
const (
	// SourceDashboardURL is BEX_DASHBOARD_URL: `dashboardUrl`.
	SourceDashboardURL Source = "dashboardUrl"
	// SourceWorkspaces is the workspace store: `owner` and `ownerId` (with no
	// owner there is no owner email to miss), and a disk's `id`, read from the
	// control-plane row a create writes only for a workspace's service.
	SourceWorkspaces Source = "workspaces"
	// SourceIdentities is the identity reader: a present owner's `email`.
	SourceIdentities Source = "identities"
)

// sourceFields are the JSON pointer tails each source fills, each with a
// placeholder of the type Render's schema gives it, which the SDK corpus
// writes where a test server lacks the source (writeCorpus).
var sourceFields = map[Source]map[string]any{
	SourceDashboardURL: {"dashboardUrl": "https://dashboard.invalid/"},
	SourceWorkspaces: {
		"owner":                  map[string]any{"id": "tea-corpus", "name": "corpus", "email": "corpus@example.invalid", "type": "team"},
		"ownerId":                "tea-corpus",
		"serviceDetails/disk/id": "dsk-corpus",
	},
	SourceIdentities: {"owner/email": "corpus@example.invalid"},
}

// AllSources is every source, for a bare feature mux that runs without the
// platform's metadata wiring.
var AllSources = []Source{SourceDashboardURL, SourceWorkspaces, SourceIdentities}

// withoutUnconfigured drops the missing-property violations the unconfigured
// sources explain, and keeps every other violation.
func withoutUnconfigured(violations []string, unconfigured []Source) []string {
	if len(unconfigured) == 0 {
		return violations
	}
	return slices.DeleteFunc(slices.Clone(violations), func(v string) bool {
		_, explained := unconfiguredPlaceholder(v, unconfigured)
		return explained
	})
}

// unconfiguredPlaceholder is the placeholder of the field violation reports
// missing, when a source in unconfigured fills that field.
func unconfiguredPlaceholder(violation string, unconfigured []Source) (any, bool) {
	for _, source := range unconfigured {
		for field, placeholder := range sourceFields[source] {
			if strings.Contains(violation, missingProperty(field)) {
				return placeholder, true
			}
		}
	}
	return nil, false
}
