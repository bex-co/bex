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

package api

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

var pathParam = regexp.MustCompile(`\{[^}]*\}`)

// restWriteRoutes is every method and path of the REST mux that takes a body,
// its path parameters filled in, keyed by its pattern.
func restWriteRoutes(t *testing.T) map[string][2]string {
	t.Helper()
	routes := map[string][2]string{}
	for _, pattern := range serveMuxPatterns(matrixServer(t).restHandler(revokeRegistrar{})) {
		method, path := splitPattern(pattern)
		if method == "" || method == http.MethodGet || method == http.MethodHead {
			continue
		}
		routes[pattern] = [2]string{method, pathParam.ReplaceAllString(path, "x")}
	}
	if len(routes) < 100 {
		t.Fatalf("found %d REST writes, want the whole mux", len(routes))
	}
	return routes
}

// TestRESTWritesDecodeStrictlyAndRefuseInvalidText is w2/m1039's census: every
// REST write on the live mux reaches its handler marked for strict decoding
// (an unknown field or a second JSON value is a 400, not an empty value that
// wipes what the route stored), unless restLenientJSONRoutes names it with its
// reason, and a NUL or invalid UTF-8 in its body is 400 INVALID_TEXT before the
// handler runs. A new route is covered without editing this test.
func TestRESTWritesDecodeStrictlyAndRefuseInvalidText(t *testing.T) {
	for pattern, route := range restWriteRoutes(t) {
		method, path := route[0], route[1]
		if path == agentsessions.AttachmentUploadPath {
			continue // an upload stream, bounded and read by its own handler (ADR095 D2)
		}
		var strict, reached bool
		probe := withRESTJSONBody(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			reached, strict = true, core.StrictJSONDecoding(r.Context())
		}))
		send := func(body string) *httptest.ResponseRecorder {
			reached = false
			rec := httptest.NewRecorder()
			probe.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
			return rec
		}
		if send(`{"name":"x"}`); !reached {
			t.Errorf("%s: a clean body did not reach the handler", pattern)
		}
		_, lenient := restLenientJSONRoutes[pattern]
		if strict == lenient {
			t.Errorf("%s: strict decoding = %v with lenient opt-out = %v; every REST write is strict unless restLenientJSONRoutes names it", pattern, strict, lenient)
		}
		for name, body := range map[string]string{
			"NUL":            `{"name":"a\u0000b"}`,
			"nested NUL":     `{"outer":{"list":["ok",{"deep":"\u0000"}]}}`,
			"NUL key":        `{"na\u0000me":"x"}`,
			"invalid UTF-8":  "{\"name\":\"a\xffb\"}",
			"truncated rune": "{\"name\":\"\xe2\x82\"}",
		} {
			rec := send(body)
			if reached || rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), core.InvalidTextCode) {
				t.Errorf("%s with %s: %d %s (reached=%v), want 400 %s before the handler", pattern, name, rec.Code, rec.Body.String(), reached, core.InvalidTextCode)
			}
			if strings.Contains(rec.Body.String(), "\x00") || strings.Contains(rec.Body.String(), "\xff") {
				t.Errorf("%s with %s echoes the bad bytes: %q", pattern, name, rec.Body.String())
			}
		}
	}
}

// A secret file's contents may hold a NUL (w4/814), on REST as on GraphQL and
// MCP, but still not invalid UTF-8; no other field of that body may.
func TestRESTBodyTextKeepsSecretFileContents(t *testing.T) {
	probe := func(method, path, body string) int {
		reached := false
		rec := httptest.NewRecorder()
		withRESTJSONBody(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })).
			ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if reached {
			return http.StatusOK
		}
		return rec.Code
	}
	for _, tc := range []struct {
		name, method, path, body string
		want                     int
	}{
		{"single file content", "PUT", "/v1/services/x/secret-files/a", `{"content":"a\u0000b"}`, 200},
		{"single file bad UTF-8", "PUT", "/v1/services/x/secret-files/a", "{\"content\":\"a\xff\"}", 400},
		{"environment secretFiles", "PATCH", "/v1/services/x/environment", `{"secretFiles":[{"name":"a","content":"\u0000"}]}`, 200},
		{"environment env var value", "PATCH", "/v1/services/x/environment", `{"envVars":[{"key":"A","value":"\u0000"}]}`, 400},
		{"content elsewhere", "POST", "/v1/services/x/restart", `{"content":"\u0000"}`, 400},
	} {
		if got := probe(tc.method, tc.path, tc.body); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

// A body that is not a JSON object, an empty body and an upload stream pass to
// the handler unread by the text guard.
func TestRESTBodyTextLeavesNonObjectBodiesToTheHandler(t *testing.T) {
	for _, body := range []string{"", "not json \x00", `["a\u0000"]`, `{"a":"b"} {"c":"d"}`} {
		var got []byte
		rec := httptest.NewRecorder()
		withRESTJSONBody(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got, _ = io.ReadAll(r.Body) })).
			ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/x", strings.NewReader(body)))
		if string(got) != body {
			t.Errorf("body %q reached the handler as %q (status %d)", body, got, rec.Code)
		}
	}
}

// End to end through the whole handler: an unknown field on the routes that
// used to read it as an empty value is a 400 naming the field, and malformed
// JSON is reported as such (w34-routine/180, 184, 190, 194).
func TestRESTExtensionWritesRefuseUnknownFieldsEndToEnd(t *testing.T) {
	srv := matrixServer(t)
	h, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, path, body, want string }{
		{"PATCH", "/v1/api-keys/key-x?ownerId=x", `{"permissionz":{"grant":[]}}`, `unknown field \"permissionz\"`},
		{"PATCH", "/v1/api-keys/key-x?ownerId=x", `{"permissions":`, "invalid JSON request body"},
		{"POST", "/v1/api-keys", `{"name":"k","ownerId":"x","permisions":{}}`, `unknown field \"permisions\"`},
		{"POST", "/v1/blueprints/x/sync", `{"bexYml":"a: b"}`, `unknown field \"bexYml\"`},
		{"POST", "/v1/blueprints/x/sync", `{`, "invalid JSON request body"},
		{"POST", "/v1/sandboxes/x/exec", `{"cmd":"ls"}`, `unknown field \"cmd\"`},
		{"POST", "/v1/sandboxes/x/exec", `{"command":`, "invalid JSON request body"},
		{"POST", "/v1/api-keys", `{"name":"k"} {"name":"j"}`, "exactly one JSON value"},
	} {
		rec := do(t, h, tc.method, tc.path, testToken, tc.body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s %s %s = %d %s, want 400 containing %q", tc.method, tc.path, tc.body, rec.Code, rec.Body.String(), tc.want)
		}
	}
	// An empty body keeps its meaning where the body is optional.
	if rec := do(t, h, "POST", "/v1/blueprints/x/sync", testToken, ""); rec.Code == http.StatusBadRequest && strings.Contains(rec.Body.String(), "JSON") {
		t.Errorf("empty blueprint sync body = %d %s, want the handler's own answer", rec.Code, rec.Body.String())
	}
}

// The JSON-bodied public routes are mounted outside the REST mount: none is
// served by the REST mux, so the strict decoding above never reaches a signed
// sender's payload.
func TestRESTPublicJSONRoutesAreOutsideTheRESTMount(t *testing.T) {
	patterns := map[string]bool{}
	for _, p := range serveMuxPatterns(matrixServer(t).restHandler(revokeRegistrar{})) {
		patterns[p] = true
	}
	for route, reason := range restPublicJSONRoutes {
		if reason == "" || patterns[route] {
			t.Errorf("%s: reason %q, in REST mux = %v; a public route names why and is not a REST route", route, reason, patterns[route])
		}
	}
	for route, reason := range restLenientJSONRoutes {
		if reason == "" || !patterns[route] {
			t.Errorf("%s: reason %q, in REST mux = %v; an opt-out names why and is a live REST route", route, reason, patterns[route])
		}
	}
}

// A handler that assigns core.DecodeJSON's error to _ answers 200 to a body it
// never read: malformed JSON became an empty request (w34-routine/190, 194).
// Handlers read the error, and treat io.EOF as the empty body where one is
// allowed.
func TestNoHandlerDiscardsADecodeError(t *testing.T) {
	discard := regexp.MustCompile(`(?m)^\s*_\s*(,\s*_\s*)?=\s*(core\.)?(DecodeJSON|DecodeBody\[[^\]]*\])\(`)
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if loc := discard.FindIndex(src); loc != nil {
			t.Errorf("%s:%d discards a decode error", path, 1+strings.Count(string(src[:loc[0]]), "\n"))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
