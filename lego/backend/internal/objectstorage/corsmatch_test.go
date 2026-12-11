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

package objectstorage_test

import (
	"net/http"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

func headerRule(headers ...string) []objectstorage.CORSRule {
	return []objectstorage.CORSRule{{Allowed: objectstorage.CORSAllowed{
		Origins: []string{"https://app.example"}, Methods: []string{"GET", "PUT"}, Headers: headers,
	}}}
}

// S3: "Each AllowedHeaders string in your configuration can contain at most one
// * wildcard character. For example, <AllowedHeader>x-amz-*</AllowedHeader>
// will enable all Amazon-specific headers." (w8-routine/454)
func TestAnAllowedHeaderWithOneStarMatchesItsPrefixAndSuffix(t *testing.T) {
	for pattern, cases := range map[string]map[string]bool{
		"x-amz-*": {
			"x-amz-date": true, "X-AMZ-DATE": true, "x-amz-meta-foo": true, "x-amz-checksum-crc32": true,
			"x-amzdate": false, "x-amz": false, "content-length": false, "y-x-amz-date": false,
		},
		"*-token": {
			"x-csrf-token": true, "X-Upload-TOKEN": true,
			"token": false, "x-tokens": false, "x-token-id": false,
		},
		"x-*-id": {
			"x-request-id": true, "X-A-B-ID": true,
			// The prefix and suffix may not share characters.
			"x-id": false, "x-request-ids": false, "y-request-id": false,
		},
		"*":            {"anything": true, "X-Amz-Date": true},
		"content-type": {"Content-Type": true, "content-typex": false, "content": false},
	} {
		for header, want := range cases {
			_, got := objectstorage.MatchCORS(headerRule(pattern), "https://app.example", "PUT", []string{header})
			if got != want {
				t.Errorf("AllowedHeader %q admits %q = %v, want %v", pattern, header, got, want)
			}
		}
	}

	// Every requested header must be admitted by some entry of the rule.
	rules := headerRule("x-amz-*", "content-type")
	if _, ok := objectstorage.MatchCORS(rules, "https://app.example", "PUT", []string{"content-type", "x-amz-date", "x-amz-checksum-crc32"}); !ok {
		t.Error("content-type, x-amz-date and x-amz-checksum-crc32 are each admitted by an entry, and the preflight was refused")
	}
	if _, ok := objectstorage.MatchCORS(rules, "https://app.example", "PUT", []string{"x-amz-date", "content-length"}); ok {
		t.Error("content-length is admitted by no entry, and the preflight was allowed")
	}
	// The pattern does not widen the origin or the methods.
	if _, ok := objectstorage.MatchCORS(rules, "https://evil.example", "PUT", []string{"x-amz-date"}); ok {
		t.Error("another origin was admitted by a header pattern")
	}
	if _, ok := objectstorage.MatchCORS(rules, "https://app.example", "DELETE", []string{"x-amz-date"}); ok {
		t.Error("a method outside the rule was admitted by a header pattern")
	}
}

func TestAPreflightAllowsOnlyTheHeadersItAskedFor(t *testing.T) {
	rules := headerRule("x-amz-*", "content-type")
	// S3 sends only the allowed headers that were requested: none asked, none
	// sent, and never the pattern x-amz-* as if it were a header name.
	m, ok := objectstorage.MatchCORS(rules, "https://app.example", "GET", nil)
	if !ok {
		t.Fatal("a preflight that asks for no headers was refused")
	}
	h := http.Header{}
	m.SetPreflight(h, "https://app.example", nil)
	if _, sent := h["Access-Control-Allow-Headers"]; sent {
		t.Errorf("a preflight that asked for no headers got Allow-Headers %q", h.Get("Access-Control-Allow-Headers"))
	}
	if h.Get("Access-Control-Allow-Origin") != "https://app.example" || h.Get("Access-Control-Allow-Methods") != "GET, PUT" {
		t.Errorf("the rest of the preflight answer is missing: %v", h)
	}

	m, ok = objectstorage.MatchCORS(rules, "https://app.example", "PUT", []string{"X-Amz-Date", "content-type"})
	if !ok {
		t.Fatal("the preflight was refused")
	}
	h = http.Header{}
	m.SetPreflight(h, "https://app.example", []string{"X-Amz-Date", "content-type"})
	if got := h.Get("Access-Control-Allow-Headers"); got != "X-Amz-Date, content-type" {
		t.Errorf("Allow-Headers = %q, want the requested headers echoed", got)
	}
}
