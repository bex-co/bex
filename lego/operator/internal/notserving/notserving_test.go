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
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
)

func TestSuspendedPageMatchesRenderCapture(t *testing.T) {
	for _, tc := range []struct {
		name    string
		page    string
		wantLen int
		wantSHA string
	}{
		{
			name:    "owner-suspended",
			page:    SuspendedPage,
			wantLen: 256,
			wantSHA: "edac3af0989730bc91bcaf03e3fb27bc8606f72cea98756b1df8dbdb217984f0",
		},
		{
			name:    "platform-suspended",
			page:    PlatformSuspendedPage,
			wantLen: 243,
			wantSHA: "e5805ccce9532a696c4103997ad9e6d34037dfac71e46dd615641cd7869b3956",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.page) != tc.wantLen {
				t.Fatalf("len = %d, want %d", len(tc.page), tc.wantLen)
			}
			sum := sha256.Sum256([]byte(tc.page))
			if got := hex.EncodeToString(sum[:]); got != tc.wantSHA {
				t.Fatalf("sha256 = %s, want %s", got, tc.wantSHA)
			}
		})
	}
}

func TestWriteSuspendedMatrix(t *testing.T) {
	accepts := []string{"text/html", "application/json", "*/*", ""}
	for _, tc := range []struct {
		name        string
		opts        SuspendedOptions
		method      string
		wantRouting string
		wantCache   string
		wantVary    string
		wantPage    string
	}{
		{"owner web GET", SuspendedOptions{}, http.MethodGet, RoutingSuspendByUser, "DYNAMIC", "", SuspendedPage},
		{"owner web HEAD", SuspendedOptions{}, http.MethodHead, RoutingSuspendByUser, "DYNAMIC", "", SuspendedPage},
		{"owner web POST", SuspendedOptions{}, http.MethodPost, RoutingSuspendByUser, "DYNAMIC", "", SuspendedPage},
		{"owner web PUT", SuspendedOptions{}, http.MethodPut, RoutingSuspendByUser, "DYNAMIC", "", SuspendedPage},
		{"owner web DELETE", SuspendedOptions{}, http.MethodDelete, RoutingSuspendByUser, "DYNAMIC", "", SuspendedPage},
		{"owner web OPTIONS", SuspendedOptions{}, http.MethodOptions, RoutingSuspendByUser, "DYNAMIC", "", SuspendedPage},
		{"owner static GET", SuspendedOptions{StaticSite: true}, http.MethodGet, RoutingSuspendByUser, "BYPASS", "Accept-Encoding", SuspendedPage},
		{"owner static HEAD", SuspendedOptions{StaticSite: true}, http.MethodHead, RoutingSuspendByUser, "BYPASS", "Accept-Encoding", SuspendedPage},
		{"owner static POST", SuspendedOptions{StaticSite: true}, http.MethodPost, RoutingSuspendByUser, "DYNAMIC", "", SuspendedPage},
		{"owner static PUT", SuspendedOptions{StaticSite: true}, http.MethodPut, RoutingSuspendByUser, "DYNAMIC", "", SuspendedPage},
		{"platform web GET", SuspendedOptions{Platform: true}, http.MethodGet, RoutingSuspend, "DYNAMIC", "", PlatformSuspendedPage},
		{"platform web HEAD", SuspendedOptions{Platform: true}, http.MethodHead, RoutingSuspend, "DYNAMIC", "", PlatformSuspendedPage},
		{"platform web POST", SuspendedOptions{Platform: true}, http.MethodPost, RoutingSuspend, "DYNAMIC", "", PlatformSuspendedPage},
		{"platform static GET", SuspendedOptions{Platform: true, StaticSite: true}, http.MethodGet, RoutingSuspend, "DYNAMIC", "", PlatformSuspendedPage},
		{"platform static HEAD", SuspendedOptions{Platform: true, StaticSite: true}, http.MethodHead, RoutingSuspend, "DYNAMIC", "", PlatformSuspendedPage},
		{"platform static POST", SuspendedOptions{Platform: true, StaticSite: true}, http.MethodPost, RoutingSuspend, "DYNAMIC", "", PlatformSuspendedPage},
	} {
		for _, accept := range accepts {
			t.Run(tc.name+"/Accept="+accept, func(t *testing.T) {
				rec := httptest.NewRecorder()
				// Pre-populate Retry-After and Cache-Control (as a static-site
				// custom header rule might) to confirm WriteSuspended strips them.
				rec.Header().Set("Retry-After", "99")
				rec.Header().Set("Cache-Control", "public, max-age=3600")

				req := httptest.NewRequest(tc.method, "https://suspended.onbex.co/", nil)
				if accept != "" {
					req.Header.Set("Accept", accept)
				}
				WriteSuspended(rec, req, tc.opts)

				if rec.Code != http.StatusServiceUnavailable {
					t.Fatalf("status = %d, want 503", rec.Code)
				}
				if got := rec.Header().Get(RoutingHeader); got != tc.wantRouting {
					t.Errorf("%s = %q, want %q", RoutingHeader, got, tc.wantRouting)
				}
				if got := rec.Header().Get(cachepolicy.StatusHeader); got != tc.wantCache {
					t.Errorf("%s = %q, want %q", cachepolicy.StatusHeader, got, tc.wantCache)
				}
				if got := rec.Header().Get("Vary"); got != tc.wantVary {
					t.Errorf("Vary = %q, want %q", got, tc.wantVary)
				}
				if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
					t.Errorf("Content-Type = %q, want text/html; charset=utf-8", got)
				}
				if got, want := rec.Header().Get("Content-Length"), strconv.Itoa(len(tc.wantPage)); got != want {
					t.Errorf("Content-Length = %q, want %q", got, want)
				}
				if got := rec.Header().Get("Retry-After"); got != "" {
					t.Errorf("Retry-After = %q, want absent", got)
				}
				if got := rec.Header().Get("Cache-Control"); got != "" {
					t.Errorf("Cache-Control = %q, want absent", got)
				}
				wantBody := tc.wantPage
				if tc.method == http.MethodHead {
					wantBody = ""
				}
				if got := rec.Body.String(); got != wantBody {
					t.Errorf("body = %q, want %q", got, wantBody)
				}
			})
		}
	}
}
