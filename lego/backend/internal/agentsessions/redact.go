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

package agentsessions

import (
	"cmp"
	"encoding/base64"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf16"
)

// Session secret redaction in bex-api (ADR098 D6). The driver scrubs a
// session secret's value from every part it publishes
// (lego/agent-image/driver/src/redact.ts). A structured result reaches bex-api
// from the submit_result tool instead, a process the coding agent starts
// without the secrets, so bex-api replaces the values itself before it stores
// one. The rules are the driver's, exactly: testdata/secret-redaction.json
// runs against both redactors.

// minRedactedLength is the driver's, in UTF-16 code units as JavaScript counts
// a string's length: a shorter value is not replaced.
const minRedactedLength = 4

// secretValue is one secret a redactor replaces: its name labels the value.
type secretValue struct{ name, value string }

// secretNeedle is one text to replace; units is its length as JavaScript
// counts it, which orders the needles.
type secretNeedle struct {
	text, label string
	units       int
}

// secretRedactor holds every needle, longest first.
type secretRedactor []secretNeedle

// newSecretRedactor orders the needles as the driver does: by length, longest
// first, so an encoding that contains another needle wins, and otherwise in
// the order of secrets and of their encodings.
func newSecretRedactor(secrets []secretValue) secretRedactor {
	var needles secretRedactor
	for _, secret := range secrets {
		if utf16Len(secret.value) < minRedactedLength {
			continue
		}
		for _, text := range secretVariants(secret.value) {
			needles = append(needles, secretNeedle{text: text, label: "[redacted:" + secret.name + "]", units: utf16Len(text)})
		}
	}
	slices.SortStableFunc(needles, func(a, b secretNeedle) int { return cmp.Compare(b.units, a.units) })
	return needles
}

// secretVariants is the value and the encodings the driver also replaces:
// standard base64 with and without its padding, base64url, URL encoding as
// encodeURIComponent writes it and the JSON-escaped form as JSON.stringify
// writes it.
func secretVariants(value string) []string {
	std := base64.StdEncoding.EncodeToString([]byte(value))
	var out []string
	for _, v := range []string{value, std, strings.TrimRight(std, "="), base64.RawURLEncoding.EncodeToString([]byte(value)), encodeURIComponent(value), jsonStringBody(value)} {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// encodeURIComponent is JavaScript's: every UTF-8 byte but a letter, a digit
// and -_.!~*'() becomes %XX. Go's url.QueryEscape and url.PathEscape differ.
func encodeURIComponent(s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// jsonStringBody is JSON.stringify(s) without its quotes. encoding/json
// differs: it escapes <, > and &, U+2028 and U+2029.
func jsonStringBody(s string) string {
	var b strings.Builder
	for i := range len(s) {
		switch c := s[i]; c {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, c)
			} else {
				b.WriteByte(c)
			}
		}
	}
	return b.String()
}

func (r secretRedactor) redactString(s string) string {
	for _, needle := range r {
		s = strings.ReplaceAll(s, needle.text, needle.label)
	}
	return s
}

// redact returns a decoded JSON value with every string replaced in, object
// keys included, and whether anything changed. Numbers, booleans and null
// are kept as they are.
func (r secretRedactor) redact(value any) (any, bool) {
	switch v := value.(type) {
	case string:
		out := r.redactString(v)
		return out, out != v
	case []any:
		out := make([]any, len(v))
		changed := false
		for i, item := range v {
			var c bool
			out[i], c = r.redact(item)
			changed = changed || c
		}
		return out, changed
	case map[string]any:
		out := make(map[string]any, len(v))
		changed := false
		// Sorted, so that when two keys redact to one the same entry wins every time.
		for _, key := range slices.Sorted(maps.Keys(v)) {
			item, c := r.redact(v[key])
			redactedKey := r.redactString(key)
			out[redactedKey] = item
			changed = changed || c || redactedKey != key
		}
		return out, changed
	}
	return value, false
}
