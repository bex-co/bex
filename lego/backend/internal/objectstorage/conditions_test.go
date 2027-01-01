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
		// If-Match compares strongly (RFC 9110 §13.1.1): a weak tag never
		// matches, so HEAD must refuse exactly as the GET Wasabi answers.
		"If-Match weak tag refuses": {
			objectstorage.GetOptions{IfMatch: "W/" + etag}, http.StatusPreconditionFailed,
		},
		"If-Match without quotes refuses": {
			objectstorage.GetOptions{IfMatch: "abc123"}, http.StatusPreconditionFailed,
		},
		// If-None-Match compares weakly (§13.1.2): a weak tag matches.
		"If-None-Match weak tag not modified": {
			objectstorage.GetOptions{IfNoneMatch: "W/" + etag}, http.StatusNotModified,
		},
		"If-None-Match without quotes serves": {
			objectstorage.GetOptions{IfNoneMatch: "abc123"}, 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := tc.opts.ConditionStatus(etag, modified); got != tc.want {
				t.Fatalf("ConditionStatus = %d, want %d", got, tc.want)
			}
		})
	}
}
