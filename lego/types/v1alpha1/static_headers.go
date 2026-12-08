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

import (
	"net/textproto"
	"strings"
)

// reservedStaticHeaders are body-framing and hop-by-hop names a header rule
// must never set: the server owns them, and a rule such as Content-Length: 1
// made every matching response abort mid-body, taking the site down (w4/204).
var reservedStaticHeaders = map[string]struct{}{
	"Content-Length": {}, "Transfer-Encoding": {}, "Connection": {}, "Keep-Alive": {},
	"Upgrade": {}, "Te": {}, "Trailer": {}, "Proxy-Connection": {},
}

// ReservedStaticHeader reports whether a static-site header rule may not set
// name. The API refuses such rules and the static server skips them.
func ReservedStaticHeader(name string) bool {
	_, reserved := reservedStaticHeaders[textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(name))]
	return reserved
}

// CrossTenantSetCookie reports whether a static-site header rule sets a
// Set-Cookie carrying a Domain attribute (any value). On shared hosting
// without PSL private-suffix isolation, any Domain attribute lets the cookie
// scope to the parent domain and sibling tenants; host-only cookies (no Domain
// attribute) stay isolated. Per RFC 6265 §5.2, attributes follow the first
// ';', each splits on its first '=', and leading/trailing whitespace around
// the attribute name is ignored. The API refuses such rules and the static
// server skips them on emit.
func CrossTenantSetCookie(name, value string) bool {
	if !strings.EqualFold(strings.TrimSpace(name), "Set-Cookie") {
		return false
	}
	_, attrs, hasAttrs := strings.Cut(value, ";")
	if !hasAttrs {
		return false
	}
	for p := range strings.SplitSeq(attrs, ";") {
		attrName, _, hasEq := strings.Cut(p, "=")
		if hasEq && strings.EqualFold(strings.TrimSpace(attrName), "domain") {
			return true
		}
	}
	return false
}
