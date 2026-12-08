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

package v1alpha1

import "testing"

func TestCrossTenantSetCookie(t *testing.T) {
	blocked := []struct {
		name  string
		value string
	}{
		{"Set-Cookie", "qa=1; Domain=onbex.co"},
		{"Set-Cookie", "qa=1; Domain = onbex.co"},
		{"Set-Cookie", "qa=1; Domain\t=onbex.co"},
		{"Set-Cookie", "qa=1; Domain\t= onbex.co"},
		{"Set-Cookie", "qa=1; domain = .onbex.co"},
		{"Set-Cookie", "qa=1; Path=/; Domain = onbex.co"},
		{"Set-Cookie", "qa=1;; \t DoMaIn \t = onbex.co"},
		{"Set-Cookie", "qa=1; Domain = "},
		{"set-cookie", "qa=1; Domain = onbex.co"},
		{" Set-Cookie ", "qa=1; Domain = onbex.co"},
	}
	for _, tc := range blocked {
		if !CrossTenantSetCookie(tc.name, tc.value) {
			t.Errorf("CrossTenantSetCookie(%q, %q) = false, want true", tc.name, tc.value)
		}
	}

	allowed := []struct {
		name  string
		value string
	}{
		{"Set-Cookie", "a=1; Path=/; HttpOnly; SameSite=Lax"},
		{"Set-Cookie", "domain=1; Path=/"},
		{"Set-Cookie", "domain = 1"},
		{"Set-Cookie", "a=1; Path=/domain=onbex.co"},
		{"Set-Cookie", "a=1; X-Domain = onbex.co"},
		{"Set-Cookie", "a=1; Domain"},
		{"X-Other", "qa=1; Domain = onbex.co"},
	}
	for _, tc := range allowed {
		if CrossTenantSetCookie(tc.name, tc.value) {
			t.Errorf("CrossTenantSetCookie(%q, %q) = true, want false", tc.name, tc.value)
		}
	}
}
