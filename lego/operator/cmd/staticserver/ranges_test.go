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

package main

import (
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/staticserver"
)

// rendersEdgeRangeSpecs is the most specs Render's edge reads in one Range:
// 499 got a multipart 206 and 500 the whole body (captured 2026-12-02, w6/215).
const rendersEdgeRangeSpecs = 499

// The binary answers as many ranges as Render's edge, which Go's own cap in
// http.ServeContent (200 from Go 1.26.10) would answer with the whole body
// without the //go:debug setting in main.go (w6/217).
func TestTheServerAnswersAsManyRangesAsRendersEdge(t *testing.T) {
	data := make([]byte, 1000)
	for i := range data {
		data[i] = byte(i * 7)
	}
	origin := publishedSite(map[string]string{"logo.png": string(data)})
	h := newServer(":0", staticserver.New(hostResolver{siteHost: {Prefix: sitePrefix}}, origin, 1<<20)).Handler
	// get sends n one-byte ranges two bytes apart.
	get := func(n int) *httptest.ResponseRecorder {
		specs := make([]string, n)
		for i := range specs {
			specs[i] = fmt.Sprintf("%d-%d", 2*i, 2*i)
		}
		req := httptest.NewRequest(http.MethodGet, "https://"+siteHost+"/logo.png", nil)
		req.Header.Set("Range", "bytes="+strings.Join(specs, ","))
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	if rr := get(rendersEdgeRangeSpecs + 1); rr.Code != http.StatusOK || rr.Body.String() != string(data) {
		t.Errorf("500 ranges => %d with %d bytes, want 200 and the whole body", rr.Code, rr.Body.Len())
	}

	rr := get(rendersEdgeRangeSpecs)
	mediaType, params, err := mime.ParseMediaType(rr.Header().Get("Content-Type"))
	if rr.Code != http.StatusPartialContent || err != nil || mediaType != "multipart/byteranges" {
		t.Fatalf("499 ranges => %d Content-Type %q, want a multipart 206", rr.Code, rr.Header().Get("Content-Type"))
	}
	parts := multipart.NewReader(rr.Body, params["boundary"])
	for i := 0; ; i++ {
		part, err := parts.NextPart()
		if err == io.EOF {
			if i != rendersEdgeRangeSpecs {
				t.Errorf("499 ranges => %d parts", i)
			}
			return
		}
		if err != nil || i == rendersEdgeRangeSpecs {
			t.Fatalf("499 ranges: part %d: %v", i, err)
		}
		body, err := io.ReadAll(part)
		wantRange := fmt.Sprintf("bytes %d-%d/%d", 2*i, 2*i, len(data))
		if err != nil || string(body) != string(data[2*i:2*i+1]) || part.Header.Get("Content-Range") != wantRange {
			t.Fatalf("part %d is %q %q (%v), want %q of the file", i, part.Header.Get("Content-Range"), body, err, wantRange)
		}
	}
}
