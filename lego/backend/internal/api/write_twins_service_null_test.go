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

package api

import "testing"

// TestServicePatchRefusesANullSetting pins the census finding of w2/125:
// PATCH /v1/services/{id} read an explicit null for these settings as an
// omission, where GraphQL and MCP refuse it. Each is refused wherever it is
// spelled, and a refusal leaves the stored service as it was.
func TestServicePatchRefusesANullSetting(t *testing.T) {
	spellings := map[string]func(field string) map[string]any{
		"serviceDetails": func(f string) map[string]any { return map[string]any{"serviceDetails": map[string]any{f: nil}} },
		"top level":      func(f string) map[string]any { return map[string]any{f: nil} },
	}
	cases := []struct {
		field    string
		spelling []string
	}{
		{"schedule", []string{"serviceDetails", "top level"}},
		{"publishPath", []string{"serviceDetails"}},
		{"buildCommand", []string{"serviceDetails"}},
		{"runtime", []string{"serviceDetails"}},
		{"idleTTLSeconds", []string{"serviceDetails", "top level"}},
	}
	for _, tc := range cases {
		for _, sp := range tc.spelling {
			t.Run(tc.field+" "+sp, func(t *testing.T) {
				c := newContractHarness(t)
				before, _ := c.resource(kindService)
				out := c.rest("PATCH", "/v1/services/web", spellings[sp](tc.field))
				if !out.refused {
					t.Fatalf("a null %s was accepted", tc.field)
				}
				if after, _ := c.resource(kindService); after != before {
					t.Fatalf("the refusal changed the stored service")
				}
			})
		}
	}
}
