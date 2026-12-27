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

package staticserver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// TestReservedHeaderRulesCannotBreakResponses is w4/204: a saved
// Content-Length: 1 rule made Go's server abort every matching response
// (HTTP/2 INTERNAL_ERROR, HTTP/1.1 empty reply), taking the site down. A
// real server is used because a recorder does not enforce body framing.
func TestReservedHeaderRulesCannotBreakResponses(t *testing.T) {
	body := "<!doctype html><h1>home</h1>"
	h, _ := newTestHandler(t, Site{Headers: []StaticHeader{
		{Path: "/*", Name: "Content-Length", Value: "1"},
		{Path: "/*", Name: "connection", Value: "close"},
		{Path: "/*", Name: "TE", Value: "trailers"},
		{Path: "/*", Name: "X-Kept", Value: "yes"},
	}}, map[string]Object{key("index.html"): {Body: []byte(body), ContentType: "text/html"}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = testHost
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("GET / failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	got, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || string(got) != body {
		t.Fatalf("GET / = %d %q, %v; want 200 with the whole page", resp.StatusCode, got, err)
	}
	if resp.Header.Get("X-Kept") != "yes" {
		t.Fatal("an ordinary rule next to the reserved ones was dropped")
	}
}

func TestCrossTenantSetCookieRulesAreNotEmitted(t *testing.T) {
	headers := []StaticHeader{
		{Path: "/*", Name: "Set-Cookie", Value: "a=1; Path=/"},
		{Path: "/*", Name: "Set-Cookie", Value: "bad1=1; Domain=onbex.co"},
		{Path: "/*", Name: "Set-Cookie", Value: "bad2=1; Domain = onbex.co"},
		{Path: "/*", Name: "set-cookie", Value: "bad3=1; Domain\t= onbex.co"},
		{Path: "/*", Name: "X-Kept", Value: "yes"},
	}
	h, _ := newTestHandler(t, Site{Headers: headers}, map[string]Object{
		key("index.html"): {Body: []byte("ok"), ContentType: "text/html"},
	})

	// Normal response path (applyHeaders): host-only Set-Cookie survives, Domain cookies are skipped.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://"+testHost+"/", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 1 || got[0] != "a=1; Path=/" {
		t.Errorf("normal response Set-Cookie = %q, want only host-only [a=1; Path=/]", got)
	}
	if rec.Header().Get("X-Kept") != "yes" {
		t.Errorf("X-Kept = %q, want yes", rec.Header().Get("X-Kept"))
	}

	// Error response path (applyErrorHeaders): Domain cookies are also skipped.
	errHdr := make(http.Header)
	applyErrorHeaders(errHdr, headers, "/missing")
	if got := errHdr.Values("Set-Cookie"); len(got) != 1 || got[0] != "a=1; Path=/" {
		t.Errorf("error response Set-Cookie = %q, want only host-only [a=1; Path=/]", got)
	}
	if errHdr.Get("X-Kept") != "yes" {
		t.Errorf("error response X-Kept = %q, want yes", errHdr.Get("X-Kept"))
	}
}

// Page and error responses skip the same reserved and edge-owned names.
func TestReservedAndEdgeOwnedHeaderRulesAreNotEmitted(t *testing.T) {
	headers := []StaticHeader{
		{Path: "/*", Name: "Content-Length", Value: "1"},
		{Path: "/*", Name: "Transfer-Encoding", Value: "chunked"},
		{Path: "/*", Name: "connection", Value: "close"},
		{Path: "/*", Name: "Keep-Alive", Value: "timeout=5"},
		{Path: "/*", Name: "Upgrade", Value: "h2c"},
		{Path: "/*", Name: "TE", Value: "trailers"},
		{Path: "/*", Name: "Trailer", Value: "Expires"},
		{Path: "/*", Name: "Proxy-Connection", Value: "close"},
		{Path: "/*", Name: "x-render-routing", Value: "suspend-by-user"},
		{Path: "/*", Name: "CF-Cache-Status", Value: "HIT"},
		{Path: "/*", Name: " cf-ray ", Value: "forged-ray"},
		{Path: "/*", Name: "RNDR-ID", Value: "forged-id"},
		{Path: "/*", Name: "x-render-origin-server", Value: "forged-origin"},
		{Path: "/*", Name: "X-Kept", Value: "yes"},
	}
	for label, apply := range map[string]func(http.Header, []StaticHeader, string){
		"applyHeaders":      applyHeaders,
		"applyErrorHeaders": applyErrorHeaders,
	} {
		hdr := make(http.Header)
		apply(hdr, headers, "/page")
		if want := (http.Header{"X-Kept": {"yes"}}); !reflect.DeepEqual(hdr, want) {
			t.Errorf("%s emitted %v, want only %v", label, hdr, want)
		}
	}
}
