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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

// IfRangeMatches follows what S3 answers: a quoted tag matches disregarding a weak
// prefix, and a date matches when the object has not changed since.
func TestIfRangeMatches(t *testing.T) {
	modified := time.Date(2026, 12, 30, 12, 0, 0, 500_000_000, time.UTC)
	const etag = `"abc123"`
	second := modified.Truncate(time.Second).UTC().Format(http.TimeFormat)
	for name, tc := range map[string]struct {
		ifRange  string
		etag     string
		modified time.Time
		want     bool
	}{
		"strong tag":       {etag, etag, modified, true},
		"weak tag":         {"W/" + etag, etag, modified, true},
		"unquoted tag":     {"abc123", etag, modified, false},
		"stale tag":        {`"other"`, etag, modified, false},
		"matching date":    {second, etag, modified, true},
		"stale date":       {modified.Add(-time.Hour).UTC().Format(http.TimeFormat), etag, modified, false},
		"later date":       {modified.Add(time.Hour).UTC().Format(http.TimeFormat), etag, modified, true},
		"any tag":          {"*", etag, modified, false},
		"empty value":      {"", etag, modified, false},
		"no etag to match": {`""`, "", modified, false},
		"date, no modify":  {second, etag, time.Time{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := objectstorage.IfRangeMatches(tc.ifRange, tc.etag, tc.modified); got != tc.want {
				t.Fatalf("IfRangeMatches(%q, %q) = %v, want %v", tc.ifRange, tc.etag, got, tc.want)
			}
		})
	}
}

// ConditionStatus follows RFC 7232's order (RFC 9110 §13.2.2): If-Match is
// judged first, and If-Unmodified-Since only when If-Match is absent; likewise
// If-Modified-Since only when If-None-Match is absent. HEAD answers from this
// evaluator while GET answers from Wasabi, so the two must read the same order.
func TestConditionStatusPrecedence(t *testing.T) {
	modified := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	before := modified.Add(-time.Hour)
	after := modified.Add(time.Hour)
	const etag = `"abc123"`

	for name, tc := range map[string]struct {
		opts objectstorage.GetOptions
		want int
	}{
		"If-Match matches and If-Unmodified-Since fails serves": {
			objectstorage.GetOptions{IfMatch: etag, IfUnmodifiedSince: before}, 0,
		},
		"If-Match matches and If-Unmodified-Since passes serves": {
			objectstorage.GetOptions{IfMatch: etag, IfUnmodifiedSince: after}, 0,
		},
		"If-Match fails despite If-Unmodified-Since passing refuses": {
			objectstorage.GetOptions{IfMatch: `"other"`, IfUnmodifiedSince: after}, http.StatusPreconditionFailed,
		},
		"If-Unmodified-Since alone fails refuses": {
			objectstorage.GetOptions{IfUnmodifiedSince: before}, http.StatusPreconditionFailed,
		},
		"If-Unmodified-Since alone passes serves": {
			objectstorage.GetOptions{IfUnmodifiedSince: after}, 0,
		},
		"If-None-Match differs and If-Modified-Since says unchanged serves": {
			objectstorage.GetOptions{IfNoneMatch: `"other"`, IfModifiedSince: after}, 0,
		},
		"If-Modified-Since alone says unchanged not modified": {
			objectstorage.GetOptions{IfModifiedSince: after}, http.StatusNotModified,
		},
		"If-Match matches and If-None-Match matches not modified": {
			objectstorage.GetOptions{IfMatch: etag, IfNoneMatch: etag}, http.StatusNotModified,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := tc.opts.ConditionStatus(etag, modified); got != tc.want {
				t.Fatalf("ConditionStatus = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestSingleRange holds which Range headers AWS S3 answered with a part, with 416 and with the
// whole object, on a public object and on an empty one on 2027-01-01 (#781).
func TestSingleRange(t *testing.T) {
	for _, c := range []struct {
		header, want string
		fits, empty  bool // satisfiable for an object of 100 bytes, and for an empty one
	}{
		{"bytes=0-9", "bytes=0-9", true, false}, {"bytes=0-", "bytes=0-", true, false}, {"bytes=99-500", "bytes=99-500", true, false},
		{"bytes=0000-0009", "bytes=0-9", true, false}, {"bytes=100-", "bytes=100-", false, false},
		{"bytes=-5", "bytes=-5", true, true}, {"bytes=-500", "bytes=-500", true, true}, {"bytes=-0", "bytes=-0", false, false},
		{"bytes=0-9,20-29", "", true, true}, {"bytes=0-9,", "", true, true}, {"bytes=5-2", "", true, true}, {"bytes=-", "", true, true},
		{"bytes=", "", true, true}, {"bytes=abc", "", true, true}, {"chars=0-9", "", true, true}, {"Bytes=0-9", "", true, true},
		{"bytes = 0-9", "", true, true}, {"bytes=+5-9", "", true, true}, {"bytes=--5", "", true, true},
		{"bytes=99999999999999999999-", "", true, true}, {"bytes=0-99999999999999999999", "", true, true}, {"", "", true, true},
	} {
		if got := objectstorage.SingleRange(c.header); got != c.want {
			t.Errorf("SingleRange(%q) = %q, want %q", c.header, got, c.want)
		}
		if fits, empty := objectstorage.RangeSatisfiable(c.header, 100), objectstorage.RangeSatisfiable(c.header, 0); fits != c.fits || empty != c.empty {
			t.Errorf("RangeSatisfiable(%q) = %t of 100 bytes and %t of none, want %t and %t", c.header, fits, empty, c.fits, c.empty)
		}
	}
}

// TestRangeBounds holds the part a HEAD names for each range S3 answers with a part: the
// range clamped to the object, a suffix counted back from its end, and no part for what
// is no single satisfiable range or for an empty object.
func TestRangeBounds(t *testing.T) {
	for _, c := range []struct {
		header      string
		size        int64
		first, last int64
		ok          bool
	}{
		{"bytes=0-9", 100, 0, 9, true}, {"bytes=0-", 100, 0, 99, true}, {"bytes=99-500", 100, 99, 99, true},
		{"bytes=-5", 100, 95, 99, true}, {"bytes=-500", 100, 0, 99, true}, {"bytes=-0", 100, 0, 0, false},
		{"bytes=100-", 100, 0, 0, false}, {"bytes=0-9,20-29", 100, 0, 0, false}, {"bytes=abc", 100, 0, 0, false},
		{"bytes=-5", 0, 0, 0, false}, {"bytes=0-9", 0, 0, 0, false}, {"", 100, 0, 0, false},
	} {
		if first, last, ok := objectstorage.RangeBounds(c.header, c.size); first != c.first || last != c.last || ok != c.ok {
			t.Errorf("RangeBounds(%q, %d) = %d-%d %t, want %d-%d %t", c.header, c.size, first, last, ok, c.first, c.last, c.ok)
		}
	}
}
