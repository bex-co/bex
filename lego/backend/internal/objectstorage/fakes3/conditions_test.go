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

package fakes3

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// conditionalStatus must judge If-Match strongly and If-None-Match weakly
// (RFC 9110 §13.1.1–13.1.2), exactly as objectstorage.GetOptions.
// ConditionStatus does for HEAD, or GET and HEAD answer the same request
// differently.
func TestConditionalStatusWeakAndStrong(t *testing.T) {
	o := &Object{ETag: `"abc123"`, LastModified: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
	for name, tc := range map[string]struct {
		header, value string
		want          int
	}{
		"If-Match weak tag refuses":             {"If-Match", `W/"abc123"`, http.StatusPreconditionFailed},
		"If-Match strong tag serves":            {"If-Match", `"abc123"`, 0},
		"If-Match without quotes refuses":       {"If-Match", `abc123`, http.StatusPreconditionFailed},
		"If-None-Match weak tag not modified":   {"If-None-Match", `W/"abc123"`, http.StatusNotModified},
		"If-None-Match strong tag not modified": {"If-None-Match", `"abc123"`, http.StatusNotModified},
		"If-None-Match without quotes serves":   {"If-None-Match", `abc123`, 0},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/b/k", nil)
			req.Header.Set(tc.header, tc.value)
			if got := conditionalStatus(req, o); got != tc.want {
				t.Fatalf("conditionalStatus = %d, want %d", got, tc.want)
			}
		})
	}
}
