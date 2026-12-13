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
	"encoding/json"
	"testing"
)

// A JSON null for an enum setting on PATCH reads as present and blank, so it
// reaches the enum's refusal instead of being skipped as omitted (w2/113).
func TestPatchEnumNullIsPresent(t *testing.T) {
	for name, body := range map[string]string{
		"top level notifyOnFail": `{"notifyOnFail":null}`,
		"top level subdomain":    `{"renderSubdomainPolicy":null}`,
		"nested subdomain":       `{"serviceDetails":{"renderSubdomainPolicy":null}}`,
	} {
		var req patchServiceRequest
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		set := req.NotifyOnFail.Set || req.RenderSubdomainPolicy.Set
		if req.ServiceDetails != nil {
			set = set || req.ServiceDetails.RenderSubdomainPolicy.Set
		}
		if !set {
			t.Errorf("%s: null read as omitted", name)
		}
	}
	var req patchServiceRequest
	if err := json.Unmarshal([]byte(`{}`), &req); err != nil || req.NotifyOnFail.ptr() != nil || req.RenderSubdomainPolicy.ptr() != nil {
		t.Errorf("an omitted field must stay nil: %v", err)
	}
}
