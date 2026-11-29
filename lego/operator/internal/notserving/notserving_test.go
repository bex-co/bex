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

package notserving

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/edgecache"
)

func TestWriteSuspendedHeaders(t *testing.T) {
	for _, tc := range []struct {
		name              string
		platformSuspended bool
		method            string
		wantRouting       string
		wantCache         string
	}{
		{"owner GET", false, http.MethodGet, RoutingSuspendByUser, "BYPASS"},
		{"owner HEAD", false, http.MethodHead, RoutingSuspendByUser, "BYPASS"},
		{"owner POST", false, http.MethodPost, RoutingSuspendByUser, "DYNAMIC"},
		{"owner PUT", false, http.MethodPut, RoutingSuspendByUser, "DYNAMIC"},
		{"owner DELETE", false, http.MethodDelete, RoutingSuspendByUser, "DYNAMIC"},
		{"owner OPTIONS", false, http.MethodOptions, RoutingSuspendByUser, "DYNAMIC"},
		{"platform GET", true, http.MethodGet, RoutingSuspend, "DYNAMIC"},
		{"platform HEAD", true, http.MethodHead, RoutingSuspend, "DYNAMIC"},
		{"platform POST", true, http.MethodPost, RoutingSuspend, "DYNAMIC"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, "https://suspended.onbex.co/", nil)
			WriteSuspended(rec, req, tc.platformSuspended)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503", rec.Code)
			}
			if got := rec.Header().Get(RoutingHeader); got != tc.wantRouting {
				t.Errorf("%s = %q, want %q", RoutingHeader, got, tc.wantRouting)
			}
			if got := rec.Header().Get(edgecache.StatusHeader); got != tc.wantCache {
				t.Errorf("%s = %q, want %q", edgecache.StatusHeader, got, tc.wantCache)
			}
			if got := rec.Header().Get("Retry-After"); got != SuspendedRetryAfter {
				t.Errorf("Retry-After = %q, want %q", got, SuspendedRetryAfter)
			}
		})
	}
}
