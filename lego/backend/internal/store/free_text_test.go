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
	"encoding/json"
	"testing"
)

// storableJSON changes only what jsonb refuses.
func TestStorableJSON(t *testing.T) {
	for in, want := range map[string]string{
		`{"a\u0000":["b\u0000c"]}`:                `{"a":["bc"]}`,
		`"half \ud83d"`:                           "\"half \uFFFD\"",
		"\"bad \xffbyte\"":                        `"bad byte"`,
		`{"n":12345678901234567890,"s":"\u0000"}`: `{"n":12345678901234567890,"s":""}`,
		`"pair \ud83d\ude00"`:                     "\"pair \U0001F600\"",
		`"kept \\u0000 \u003c"`:                   `"kept \\u0000 \u003c"`,
		`{"a": 1}`:                                `{"a": 1}`,
		`not json \u0000`:                         `not json \u0000`,
		``:                                        ``,
	} {
		if got := string(storableJSON(json.RawMessage(in))); got != want {
			t.Errorf("storableJSON(%q) = %q, want %q", in, got, want)
		}
	}
}
