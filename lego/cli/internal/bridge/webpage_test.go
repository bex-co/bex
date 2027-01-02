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

package bridge

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// reasonFor is webPageReason for an answer to url from an API at base.
func reasonFor(t *testing.T, base, asked string, status int, contentType, body string) string {
	t.Helper()
	t.Setenv(renderHost, base)
	t.Setenv(renderAPIKey, "key")
	t.Setenv(renderConfigDir, t.TempDir())
	u, err := url.Parse(asked)
	if err != nil {
		t.Fatal(err)
	}
	return webPageReason(u, &http.Response{
		StatusCode: status, Header: http.Header{"Content-Type": {contentType}},
		Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)),
	})
}

func TestOnlyAWebPageFromTheAPIAddressIsRefused(t *testing.T) {
	const page = "<!DOCTYPE html><title>page</title>"
	for _, tc := range []struct {
		name, base, asked string
		status            int
		contentType, body string
		refused           bool
	}{
		{"page", testAPI, testAPI + "services", 200, "text/html; charset=utf-8", page, true},
		{"page in capitals", testAPI, testAPI + "services", 200, "Text/HTML", page, true},
		{"created page", testAPI, testAPI + "services", 201, "text/html", page, true},
		{"missing page", testAPI, testAPI + "services", 404, "text/html", page, true},
		{"page that takes no POST", testAPI, testAPI + "device-grant", 405, "text/html", page, true},
		{"site without a path", "http://localhost:3000", "http://localhost:3000/services", 200, "text/html", page, true},

		{"JSON", testAPI, testAPI + "services", 200, "application/json", `[]`, false},
		{"JSON of a local API", "http://localhost:8090/v1", "http://localhost:8090/v1/services", 200, "application/json", `[]`, false},
		{"event stream", testAPI, testAPI + "sandboxes/a/stream", 200, "text/event-stream", "data: {}\n\n", false},
		{"file", testAPI, testAPI + "sandboxes/a/file", 200, "application/octet-stream", page, false},
		{"no body", testAPI, testAPI + "services", 200, "text/html", "", false},
		{"no content", testAPI, testAPI + "services/a", 204, "", "", false},
		{"missing resource", testAPI, testAPI + "services/a", 404, "application/json", `{}`, false},
		{"blocked by a proxy", testAPI, testAPI + "services", 403, "text/html", page, false},
		{"gateway's error page", testAPI, testAPI + "services", 502, "text/html", page, false},
		{"file beside the API", testAPI, "https://api.example.test/bucket/index.html", 200, "text/html", page, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := reasonFor(t, tc.base, tc.asked, tc.status, tc.contentType, tc.body); (got != "") != tc.refused {
				t.Errorf("reason %q, want refused %t", got, tc.refused)
			}
		})
	}
}

func TestWebPageReasonAdvice(t *testing.T) {
	// A page from bex's own address is no mistake in the setting.
	if got, want := reasonFor(t, DefaultHost, DefaultHost+"services", 200, "text/html", "page"), "api.bex.co answered with a web page, not the bex API"; got != want {
		t.Errorf("reason %q, want %q", got, want)
	}
	// A credential in the address stays out of the message.
	got := reasonFor(t, "https://me:s3cret@site.example.test/", "https://me:s3cret@site.example.test/services", 200, "text/html", "page")
	if !strings.HasPrefix(got, "site.example.test answered") || strings.Contains(got, "s3cret") {
		t.Errorf("reason %q", got)
	}
}
