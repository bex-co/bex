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
