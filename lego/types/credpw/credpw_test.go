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

// renderTypeScriptKeyValueURL is @renderinc/sdk 1.15.0's Key Value
// connection-string pattern, verbatim (dist/experimental/keyValue/provider.js:7).
// JavaScript's \w is Go's [0-9A-Za-z_]. Its password class has no `-`, so the
// base64url passwords minted before w22/078 broke about two stores in five
// there (w22/m985).
var renderTypeScriptKeyValueURL = regexp.MustCompile(`rediss?:\/\/(([\w.~_-]+):([\w.~_]+)@)?([\w.~_-]+):([0-9]+)`)

// parseLikeRenderTypeScriptSDK reads username, password, host and port from
// groups 2 to 5 of an unanchored match, as the SDK does, so a password it
// cannot hold either fails the match or yields wrong fields.
func parseLikeRenderTypeScriptSDK(url string) (username, password, host, port string, ok bool) {
	m := renderTypeScriptKeyValueURL.FindStringSubmatch(url)
	if m == nil {
		return "", "", "", "", false
	}
	return m[2], m[3], m[4], m[5], true
}

func TestGenerateMintsPasswordsRendersTypeScriptSDKParses(t *testing.T) {
	for range 10000 {
		pw, err := Generate()
		if err != nil {
			t.Fatalf("Generate: %v", err)
		}
		url := "rediss://red-d4abc0123456789abcde:" + pw + "@oregon-keyvalue.onbex.co:6379"
		user, got, host, port, ok := parseLikeRenderTypeScriptSDK(url)
		if !ok || user != "red-d4abc0123456789abcde" || got != pw || host != "oregon-keyvalue.onbex.co" || port != "6379" {
			t.Fatalf("Render's TypeScript SDK parses %q as user %q password %q host %q port %q (matched %v)", url, user, got, host, port, ok)
		}
	}
}

// The pattern the test above holds passwords to does refuse a password with
// `-`, so passing it means something.
func TestRendersTypeScriptSDKRefusesAPasswordWithADash(t *testing.T) {
	if _, _, _, _, ok := parseLikeRenderTypeScriptSDK("rediss://red-d4abc:Q9x-Zk3pLm8@frankfurt-keyvalue.onbex.co:6379"); ok {
		t.Fatal("the SDK's pattern matched a password holding `-`; the alphabet constraint is moot")
	}
}

// TestShapedIsRendersShape is w22/m1092: the operator replaces a Key Value
// password only when Shaped refuses it, so it must accept exactly what
// Generate mints and refuse the older stores' base64url passwords.
func TestShapedIsRendersShape(t *testing.T) {
	for range 1000 {
		pw, err := Generate()
		if err != nil {
			t.Fatalf("Generate: %v", err)
		}
		if !Shaped([]byte(pw)) {
			t.Fatalf("Shaped(%q) = false for a minted password", pw)
		}
	}
	for _, pw := range []string{
		"",
		"Q9xZk3pLm8",                        // short
		"Q9xZk3pLm8Q9xZk3pLm8Q9xZk3pLm8Q9x", // 33
		"Q9x-k3pLm8Q9xZk3pLm8Q9xZk3pLm8Q9",  // base64url's `-`
		"Q9x_k3pLm8Q9xZk3pLm8Q9xZk3pLm8Q9",  // base64url's `_`
		"Q9xék3pLm8Q9xZk3pLm8Q9xZk3pLm8Q",   // 32 bytes, one not ASCII
	} {
		if renderShape.MatchString(pw) {
			t.Fatalf("fixture %q is Render's shape; the case tests nothing", pw)
		}
		if Shaped([]byte(pw)) {
			t.Errorf("Shaped(%q) = true, want false", pw)
		}
	}
}
