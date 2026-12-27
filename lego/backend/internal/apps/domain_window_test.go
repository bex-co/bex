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
	"testing"
)

// TestFilterDomainsKeepsNoneInAnInvertedWindow: a window no domain was created
// in lists none, as Render's lists with this decoder do (w6/m1173), a domain
// with no recorded time included.
func TestFilterDomainsKeepsNoneInAnInvertedWindow(t *testing.T) {
	early, late := "2026-07-01T00:00:00Z", "2026-07-01T01:00:00Z"
	domains := []DomainView{{Name: "a.example.com", CreatedAt: "2026-07-01T00:30:00Z"}, {Name: "b.example.com"}}
	for name, f := range map[string]domainFilter{
		"inverted": {CreatedBefore: &early, CreatedAfter: &late}, "equal": {CreatedBefore: &early, CreatedAfter: &early},
	} {
		if got, err := filterDomains(domains, f); err != nil || len(got) != 0 {
			t.Errorf("%s = %v, %v, want no domain", name, got, err)
		}
	}
	if got, err := filterDomains(domains, domainFilter{CreatedBefore: &late, CreatedAfter: &early}); err != nil || len(got) != 2 {
		t.Errorf("two sided = %v, %v, want both", got, err)
	}
}
