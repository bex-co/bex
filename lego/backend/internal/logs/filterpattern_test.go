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

package logs

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

const accessLine = `10.244.36.215 - - [22/Oct/2026 03:44:30] "GET / HTTP/1.1" 200 -`

// w8/176: Render's `text` filter takes literals, `*` wildcards and /RE2/.
func TestTextFilterWildcardsAndRegex(t *testing.T) {
	for _, tc := range []struct {
		term string
		want bool
	}{
		{"HTTP/1.1", true},
		{"GET*200", true},
		{"*GET*200*", true},
		{"GET*", true},
		{"200*GET", false},
		{"get*200", true}, // wildcards fold case like literals
		{"/GET.*200/", true},
		{"/GET/", true},
		{`/HTTP\/1\.[0-9]/`, true},
		{`/get/`, true}, // and so does a regex (w6/540)
		{`/(?-i)get/`, false},
		{`/\D200/`, true},
		{"/nomatch/", false},
	} {
		q := LogQuery{Search: []string{tc.term}}.normalized()
		if got := q.matchesText(accessLine); got != tc.want {
			t.Errorf("text %q = %v, want %v", tc.term, got, tc.want)
		}
	}
	// Several terms stay ORed.
	q := LogQuery{Search: []string{"/nomatch/", "GET*200"}}.normalized()
	if !q.matchesText(accessLine) {
		t.Error("terms must be ORed")
	}
}

func TestInvalidFilterRegexIsANamedBadRequest(t *testing.T) {
	for name, q := range map[string]LogQuery{
		"text":       {Search: []string{"/(/"}},
		"path":       {Path: []string{"/(/"}},
		"statusCode": {StatusCode: []string{"/[/"}},
		"too long":   {Search: []string{strings.Repeat("a", maxFilterPatternLen+1)}},
	} {
		err := q.validate()
		if !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s: err = %v, want a bad request", name, err)
		}
	}
	// The refusal names the filter and RE2's objection, never the value:
	// regexp's own error quotes the expression (w34-routine/436).
	if err := (LogQuery{Search: []string{"/(/"}}).validate(); err == nil || err.Error() != "bad request: invalid text filter: a /…/ value must be an RE2 regular expression (missing closing ))" {
		t.Errorf("error %v must name the filter and the rule", err)
	}
	if err := (LogQuery{Search: []string{"GET*200", "/a.b/"}, Path: []string{"*", "/^x$/"}}).validate(); err != nil {
		t.Errorf("valid patterns refused: %v", err)
	}
}

// A structured filter compares without case, and a /regex/ is of the whole
// value (w6/540).
func TestLabelMatcherRegexAndWildcards(t *testing.T) {
	for _, tc := range []struct {
		values []string
		want   string
		match  []string
		reject []string
	}{
		{[]string{"/42"}, `x="/42"`, nil, nil},
		{[]string{"/api"}, `x=~"(?i)^(/api)$"`, []string{"/api", "/API"}, []string{"/api/a"}},
		{[]string{"/api/*"}, `x=~"(?i)^(/api/.*)$"`, []string{"/api/a", "/Api/A"}, []string{"/x/api/a"}},
		{[]string{"4*", "304"}, `x=~"^(4.*|304)$"`, []string{"404", "304"}, []string{"204"}},
		{[]string{`/^\/$/`}, "", []string{"/"}, []string{"/a", ""}},
		{[]string{"/4../"}, "", []string{"404"}, []string{"200", "x500-404-y"}},
		{[]string{"/GE/"}, "", []string{"ge"}, []string{"GET"}},
		{[]string{"/get|POST/", "DELETE"}, "", []string{"GET", "post", "Delete"}, []string{"PUT", "GETS"}},
	} {
		m := labelMatcher("x", tc.values, false)
		if tc.want != "" && m != tc.want {
			t.Errorf("%v: matcher = %s, want %s", tc.values, m, tc.want)
		}
		if tc.match == nil && tc.reject == nil {
			continue
		}
		re := regexp.MustCompile(labelValuePattern("x", tc.values))
		for _, v := range tc.match {
			if !re.MatchString(v) {
				t.Errorf("%v: %q should match %s", tc.values, v, re)
			}
		}
		for _, v := range tc.reject {
			if re.MatchString(v) {
				t.Errorf("%v: %q should not match %s", tc.values, v, re)
			}
		}
	}
}
