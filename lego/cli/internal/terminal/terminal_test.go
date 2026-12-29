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

package terminal

import (
	"bytes"
	"testing"
)

func TestTextIsSafeToPrint(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"plain", "a\tb\nc\n", "a\tb\nc\n"},
		{"colors stay and are reset", "\x1b[31mred\nnext\n", "\x1b[31mred\x1b[0m\nnext\n"},
		{"an open sequence ends with its line", "a\x1b]52;c;QQ==\nb\n", "a\nb\n"},
	} {
		var out bytes.Buffer
		n, err := Writer{&out}.Write([]byte(tc.in))
		if out.String() != tc.want || n != len(tc.in) || err != nil {
			t.Errorf("%s: wrote %q (%d, %v), want %q", tc.name, out.String(), n, err, tc.want)
		}
	}
}
