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

package store

import (
	"slices"
	"testing"
	"time"
)

// w5/m776: a platform action records one fact per platform suspender it
// added or lifted, and none for the owner's, which its own audit row records,
// or for a hold that changed no suspender.
func TestPlatformSuspenderFactsAreTheDiff(t *testing.T) {
	at := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name          string
		before, after []string
		want          []string
	}{
		{"a billing hold added", []string{}, []string{"billing"}, []string{"suspender_added:billing"}},
		{"beside the owner's", []string{"user"}, []string{"billing", "user"}, []string{"suspender_added:billing"}},
		{"lifted, leaving the owner's", []string{"billing", "user"}, []string{"user"}, []string{"suspender_removed:billing"}},
		{"a crash loop", []string{}, []string{"stuck_crashlooping"}, []string{"suspender_added:stuck_crashlooping"}},
		{"a second allowance changes no suspender", []string{"billing"}, []string{"billing"}, nil},
		{"the owner's is never a fact", []string{"user"}, []string{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			keys := map[string]bool{}
			for _, f := range PlatformSuspenderFacts("srv-1", tc.before, tc.after, at) {
				if err := validateServiceEventFact(f); err != nil {
					t.Fatalf("fact %+v is not storable: %v", f, err)
				}
				if f.AppID != "srv-1" || !f.At.Equal(at) || keys[f.SourceKey] {
					t.Errorf("fact %+v: want srv-1 at %v with its own source key", f, at)
				}
				keys[f.SourceKey] = true
				got = append(got, string(f.Type)+":"+f.ReasonCode)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("facts = %v, want %v", got, tc.want)
			}
		})
	}
}
