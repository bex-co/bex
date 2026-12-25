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

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// TestListCursorOpensOnlyWhatWasIssued pins the envelope against Render's
// read of 2026-12-24 (w6/m1165): what a list issued opens to the family and
// cursor it carries, `=` padding added included, and junk, a bare id, a key,
// and an issued cursor with one character changed, cut short or spelled in
// capitals do not.
func TestListCursorOpensOnlyWhatWasIssued(t *testing.T) {
	const id = "srv-d0000000000000000000"
	issued := IssueListCursor(1, id)
	if !IDCharacters.MatchString(issued) || len(issued) != 53 {
		t.Fatalf("an id's cursor %q (%d characters) is not made of an id's characters within 64", issued, len(issued))
	}
	for _, ok := range []string{issued, issued + "=", issued + "===="} {
		if family, inner, opened := OpenListCursor(ok); !opened || family != 1 || inner != id {
			t.Errorf("OpenListCursor(%q) = %d %q %v, want 1 %q true", ok, family, inner, opened, id)
		}
	}
	changed := func(i int) string {
		b := []byte(issued)
		if b[i] == '0' {
			b[i] = '1'
		} else {
			b[i] = '0'
		}
		return string(b)
	}
	for name, bad := range map[string]string{
		"empty": "", "junk": "zzz", "punctuation": "!!not-a-cursor", "a bare id": id, "a key": "FOO_BAR",
		"a domain": "www.example.com", "the first character changed": changed(0), "the middle changed": changed(20),
		"the last character changed": changed(len(issued) - 1), "cut short by one": issued[:len(issued)-1],
		"cut short by a byte": issued[:len(issued)-2], "capitals": strings.ToUpper(issued), "a newline inside": issued[:10] + "\n" + issued[10:],
		"an empty cursor's envelope": listCursorEncoding.EncodeToString(append(listCursorCheck(1, ""), 1)),
	} {
		if family, inner, opened := OpenListCursor(bad); opened {
			t.Errorf("%s: OpenListCursor(%q) opened to %d %q", name, bad, family, inner)
		}
	}
	if IssueListCursor(1, "") != "" {
		t.Error("an empty cursor is issued as something")
	}
	if family, _, _ := OpenListCursor(IssueListCursor(2, id)); family != 2 {
		t.Errorf("a cursor issued for family 2 opened to family %d", family)
	}
}

// TestInvalidCursorRepeatsOnlyAnIDsCharacters is ADR006's rule for the
// refusal's value.
func TestInvalidCursorRepeatsOnlyAnIDsCharacters(t *testing.T) {
	for cursor, want := range map[string]string{
		"zzz":                      `invalid cursor: "zzz"`,
		"srv-d0000000000000000000": `invalid cursor: "srv-d0000000000000000000"`,
		"!!not-a-cursor":           "invalid cursor",
		"FOO_BAR":                  "invalid cursor",
		strings.Repeat("a", 65):    "invalid cursor",
	} {
		if got := InvalidCursorSentence(cursor); got != want {
			t.Errorf("InvalidCursorSentence(%q) = %q, want %q", cursor, got, want)
		}
	}
}

// TestCheckBareCursor is w6/392's rule for a GraphQL or MCP list's bare
// cursor: one that names a row, or is an id of a kind the list's rows carry
// (a row deleted since its page was read), pages; anything else is refused
// in REST's sentence.
func TestCheckBareCursor(t *testing.T) {
	rows := []string{"web", "srv-aaaaaaaaaaaaaaaaaaaa"}
	named := NamesRow(rows, func(s string) string { return s })
	for _, tc := range []struct {
		cursor string
		kinds  []ids.Kind
		want   string
	}{
		{cursor: ""},
		{cursor: "web", kinds: []ids.Kind{ids.Service}},
		{cursor: "srv-bbbbbbbbbbbbbbbbbbbb", kinds: []ids.Kind{ids.Service, ids.CronJob}},
		{cursor: "crn-bbbbbbbbbbbbbbbbbbbb", kinds: []ids.Kind{ids.Service, ids.CronJob}},
		{cursor: "exs-d0000000000000000000", kinds: []ids.Kind{ids.Blueprint}},
		{cursor: "zzz", kinds: []ids.Kind{ids.Service}, want: `invalid cursor: "zzz"`},
		{cursor: "tea-d0000000000000000000", kinds: []ids.Kind{ids.Service}, want: `invalid cursor: "tea-d0000000000000000000"`},
		{cursor: "srv-bbbbbbbbbbbbbbbbbbbb", want: `invalid cursor: "srv-bbbbbbbbbbbbbbbbbbbb"`},
		{cursor: "!!x", kinds: []ids.Kind{ids.Service}, want: "invalid cursor"},
	} {
		err := CheckBareCursor(tc.cursor, named, tc.kinds...)
		if got := errText(err); got != tc.want {
			t.Errorf("CheckBareCursor(%q, %v) = %q, want %q", tc.cursor, tc.kinds, got, tc.want)
		}
	}
	if err := CheckBareCursor("zzz", nil); errText(err) != `invalid cursor: "zzz"` {
		t.Errorf("a list paged in its store with no kind refused zzz with %v", err)
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
