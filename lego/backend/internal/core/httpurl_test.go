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

package core

import "testing"

func TestValidOptionalPort(t *testing.T) {
	cases := []struct {
		port string
		want bool
	}{
		{"", true},
		{"1", true},
		{"80", true},
		{"443", true},
		{"8443", true},
		{"65535", true},
		{"0", false},
		{"65536", false},
		{"99999", false},
		{"99999999999999999999", false},
		{"-1", false},
		{"+443", false},
		{"abc", false},
	}
	for _, c := range cases {
		if got := ValidOptionalPort(c.port); got != c.want {
			t.Errorf("ValidOptionalPort(%q) = %v, want %v", c.port, got, c.want)
		}
	}
}

func TestValidAbsoluteHTTPURL(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"https://status.example.com/maintenance", true},
		{"http://example.com", true},
		{"  https://example.com/x  ", true}, // trimmed
		{"https://example.com:8443/x", true},
		{"https://example.com:1/x", true},
		{"https://example.com:65535/x", true},
		{"https://[::1]:8443/x", true},
		{"", false},
		{"ftp://example.com", false},
		{"example.com", false},             // no scheme
		{"https://", false},                // no host
		{"https://:443/x", false},          // hostless port-only
		{"https://[]/x", false},            // empty IPv6 host
		{"https://[]:443/x", false},        // empty IPv6 host with port
		{"https://example.com:0/x", false}, // port 0
		{"https://example.com:65536/x", false},
		{"https://example.com:99999/x", false},
		{"https://[::1]:99999/x", false},
		{"javascript:alert(1)", false}, // not http(s)
		// codex-security target #7: userinfo must be rejected so a credential
		// can't be stored + replayed, and an allowlist can't be confused by
		// authority ambiguity.
		{"https://user:pass@evil.example.com/", false},
		{"https://trusted-host@evil.example.com/", false},
		{"http://user@internal.svc/", false},
	}
	for _, c := range cases {
		if got := ValidAbsoluteHTTPURL(c.raw); got != c.want {
			t.Errorf("ValidAbsoluteHTTPURL(%q) = %v, want %v", c.raw, got, c.want)
		}
	}
}
