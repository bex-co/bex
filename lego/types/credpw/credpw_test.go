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

package credpw

import (
	"regexp"
	"strings"
	"testing"
)

// renderShape is Render's password: 32 letters and digits (w22/078), which
// none of the callers' URIs, pgpass lines or JDBC query strings escape.
var renderShape = regexp.MustCompile(`^[A-Za-z0-9]{32}$`)

func TestGenerateIsRendersShapeAndFresh(t *testing.T) {
	seen := make(map[string]struct{}, 64)
	var drawn strings.Builder
	for i := 0; i < 64; i++ {
		pw, err := Generate()
		if err != nil {
			t.Fatalf("Generate: %v", err)
		}
		if !renderShape.MatchString(pw) {
			t.Fatalf("Generate() = %q, want 32 letters and digits", pw)
		}
		if _, dup := seen[pw]; dup {
			t.Fatalf("Generate() repeated %q across 64 draws", pw)
		}
		seen[pw] = struct{}{}
		drawn.WriteString(pw)
	}
	// 2048 draws reach every one of the 62 symbols but with negligible
	// odds (about 62·e^-33), so a symbol never drawn is a narrowed alphabet.
	for _, symbol := range alphabet {
		if !strings.ContainsRune(drawn.String(), symbol) {
			t.Errorf("%q never drawn in 2048 characters: the alphabet is narrowed", symbol)
		}
	}
}
