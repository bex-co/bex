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
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// storable is s as a text column can store it: PostgreSQL refuses a NUL and
// invalid UTF-8 at bind time (SQLSTATE 22021), which loses the whole row, so
// both are dropped and nothing is cut. Every write of text bex neither wrote
// nor checked at the API boundary (a command, a commit message, an error
// quoting another system) passes through it, or through core.BoundText where
// the column is bounded: TestFreeTextColumnsAreClassified lists those columns
// and TestFreeTextWritersStoreUnstorableText drives each writer. An id never
// does: a changed id could name another row, so it is refused (textBindable).
func storable(s string) string {
	return core.BoundText(s, len(s))
}

// storablePtr is storable for a nullable column.
func storablePtr(s *string) *string {
	if s == nil {
		return nil
	}
	clean := storable(*s)
	return &clean
}

// unstorableEscape finds the escapes jsonb can refuse: a NUL, and a surrogate,
// which may lack its other half.
var unstorableEscape = regexp.MustCompile(`\\u(0000|[dD][89a-fA-F])`)

// storableJSON is raw as a jsonb column can store it. JSON escapes a NUL and
// half a surrogate pair, so the text binds, but jsonb refuses both (SQLSTATE
// 22P05): every string and key loses them. What is not JSON comes back as it
// is, for the column to refuse.
func storableJSON(raw json.RawMessage) json.RawMessage {
	if !utf8.Valid(raw) {
		raw = bytes.ToValidUTF8(raw, nil)
	}
	if !unstorableEscape.Match(raw) || !json.Valid(raw) {
		return raw
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return raw
	}
	clean, err := json.Marshal(withoutNUL(value))
	if err != nil {
		return raw
	}
	return clean
}

// withoutNUL drops the NULs from every string and key of a decoded JSON value.
// Decoding already replaced half a surrogate pair.
func withoutNUL(value any) any {
	switch v := value.(type) {
	case string:
		return strings.ReplaceAll(v, "\x00", "")
	case []any:
		for i := range v {
			v[i] = withoutNUL(v[i])
		}
	case map[string]any:
		clean := make(map[string]any, len(v))
		for key, item := range v {
			clean[strings.ReplaceAll(key, "\x00", "")] = withoutNUL(item)
		}
		return clean
	}
	return value
}
