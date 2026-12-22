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

package cachepolicy

import "strings"

// NoneMatch reports whether an If-None-Match value is "*" or names etag by weak
// comparison (RFC 9110 §8.8.3.2, §13.1.2), scanning entity-tags as net/http's
// file server does: an entity-tag may hold a comma, and a malformed one
// (unquoted, unterminated, or holding a byte etagc excludes) ends the value.
// A request's field lines are one list: join them with commas (§5.3).
func NoneMatch(tags, etag string) bool {
	etag = strings.TrimPrefix(etag, "W/")
	for {
		tags = strings.TrimLeft(tags, " \t,")
		if tags == "" {
			return false
		}
		if tags[0] == '*' {
			return true
		}
		tag, rest, ok := cutOpaqueTag(strings.TrimPrefix(tags, "W/"))
		if !ok {
			return false
		}
		if tag == etag {
			return true
		}
		tags = rest
	}
}

// cutOpaqueTag splits s after the quoted opaque-tag it starts with: a DQUOTE,
// etagc bytes (%x21 / %x23-7E / obs-text, RFC 9110 §8.8.3) and a DQUOTE.
func cutOpaqueTag(s string) (tag, rest string, ok bool) {
	if !strings.HasPrefix(s, `"`) {
		return "", "", false
	}
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			return s[:i+1], s[i+1:], true
		case c != 0x21 && (c < 0x23 || c > 0x7e) && c < 0x80:
			return "", "", false
		}
	}
	return "", "", false
}
