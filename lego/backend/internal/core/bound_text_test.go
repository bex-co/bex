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

import (
	"strings"
	"testing"
)

func TestBoundText(t *testing.T) {
	for name, c := range map[string]struct {
		in   string
		max  int
		want string
	}{
		"at the cap":                     {"abcd", 4, "abcd"},
		"ASCII past the cap":             {"abcde", 4, "abcd"},
		"a character that just fits":     {"ab\u00e9d", 4, "ab\u00e9"},
		"two bytes across the cap":       {"abc\u00e9", 4, "abc"},
		"three bytes, one inside":        {"abc\u20ac", 4, "abc"},
		"three bytes, two inside":        {"ab\u20ac", 4, "ab"},
		"four bytes, three inside":       {"a\U0001F600", 4, "a"},
		"nothing fits":                   {"\U0001F600", 3, ""},
		"no room":                        {"abc", 0, ""},
		"negative room":                  {"abc", -1, ""},
		"NUL and bad bytes under a cap":  {"a\x00b\xc3", 10, "ab"},
		"dropped bytes free their space": {"\xff\x00abcd", 4, "abcd"},
	} {
		got := BoundText(c.in, c.max)
		if got != c.want {
			t.Errorf("%s: BoundText(%q, %d) = %q, want %q", name, c.in, c.max, got, c.want)
		}
		if !ValidText(got) || len(got) > max(c.max, 0) {
			t.Errorf("%s: %q is not text of at most %d bytes", name, got, c.max)
		}
	}
	if long := BoundText(strings.Repeat("\u20ac", 1000), 500); len(long) != 498 {
		t.Errorf("a long value kept %d bytes, want the 498 whole characters take", len(long))
	}
}
