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
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const (
	trustedDashboard = "https://dashboard.bex.co"
	siblingOrigin    = "https://forum.bex.co"
	liveCookie       = "ory_kratos_session=live" // fakeKratos: identity-1
)

// cookieOriginFixture is the full handler as production composes it, with the
// dashboard as the one trusted origin, an SSH key already enrolled for
// identity-1 and a running service "web".
type cookieOriginFixture struct {
	h        http.Handler
	keys     *surfaceSSHKeyStore
	kube     client.Client
	enrolled string // the enrolled key's id
}

func newCookieOriginFixture(t *testing.T, corsOrigins string) *cookieOriginFixture {
	t.Helper()
	keys := &surfaceSSHKeyStore{keys: map[string]store.SSHKey{}}
	enrolled := ids.New(ids.SSHKey)
	keys.keys[enrolled] = store.SSHKey{ID: enrolled, Subject: "identity-1", Name: "laptop", PublicKey: surfacePublicKey(t), Fingerprint: "SHA256:laptop"}
	kube := fakeClient(sampleApp("web"))
	base := &core.Base{Client: kube, Namespace: "default", Authz: &fakeChecker{allow: true}}
	srv := NewServer(base, Deps{SSHKeysStore: keys})
	// testToken is a human token of a platform client (identity-1), which
	// may enroll a key like the session can.
	srv.HydraAdminURL = fakeHumanHydra(t).URL
	srv.OAuthPlatformClients = []string{"platform-cli"}
	srv.KratosURL = fakeKratos(t).URL
	srv.CORSOrigin = corsOrigins
	return &cookieOriginFixture{h: buildHandler(t, srv), keys: keys, kube: kube, enrolled: enrolled}
}

func (f *cookieOriginFixture) send(method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func (f *cookieOriginFixture) suspended(t *testing.T) bool {
	t.Helper()
	var app appv1alpha1.App
	if err := f.kube.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &app); err != nil {
		t.Fatal(err)
	}
	return app.Spec.Suspended
}

// headersOf merges header sets, later ones winning.
func headersOf(sets ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, set := range sets {
		maps.Copy(out, set)
	}
	return out
}

// cookieWrites are the state-changing requests a page can send with the
// session cookie and no preflight: a GraphQL mutation as text/plain or with no
// type, a REST create without a JSON type, a bodyless REST action, and (from a
// trusted origin, after a preflight) a DELETE.
func cookieWrites(t *testing.T, f *cookieOriginFixture) []struct {
	name, method, path, body string
	headers                  map[string]string
} {
	gqlCreate := func() string {
		body, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(`mutation { createSSHKey(name: "page", publicKey: %q) { id } }`, surfacePublicKey(t))})
		return string(body)
	}
	restCreate := func() string {
		body, _ := json.Marshal(map[string]string{"name": "page", "publicKey": surfacePublicKey(t)})
		return string(body)
	}
	return []struct {
		name, method, path, body string
		headers                  map[string]string
	}{
		{"GraphQL mutation as text/plain", http.MethodPost, "/graphql", gqlCreate(), map[string]string{"Content-Type": "text/plain"}},
		{"GraphQL mutation as JSON", http.MethodPost, "/graphql", gqlCreate(), map[string]string{"Content-Type": "application/json"}},
		{"REST create as text/plain", http.MethodPost, "/v1/ssh-keys", restCreate(), map[string]string{"Content-Type": "text/plain"}},
		{"REST create with no type", http.MethodPost, "/v1/ssh-keys", restCreate(), map[string]string{}},
		{"bodyless REST action", http.MethodPost, "/v1/services/web/suspend", "", map[string]string{}},
		{"REST delete", http.MethodDelete, "/v1/ssh-keys/" + f.enrolled, "", map[string]string{}},
	}
}

// A write the session cookie signs in from an origin bex does not trust is
// refused 403 before it runs, on every surface: nothing is stored, the service
// keeps running and the enrolled key stays.
func TestCookieWriteFromAnUntrustedOriginIsRefused(t *testing.T) {
	f := newCookieOriginFixture(t, trustedDashboard)
	browsers := map[string]map[string]string{
		"a sibling host":                    {"Origin": siblingOrigin, "Sec-Fetch-Site": "same-site"},
		"a sibling host, no Sec-Fetch-Site": {"Origin": siblingOrigin},
		"another site":                      {"Origin": "https://example.org", "Sec-Fetch-Site": "cross-site"},
		"an opaque origin":                  {"Origin": "null", "Sec-Fetch-Site": "cross-site"},
		"the dashboard's host over http":    {"Origin": "http://dashboard.bex.co", "Sec-Fetch-Site": "cross-site"},
	}
	for browser, origin := range browsers {
		for _, write := range cookieWrites(t, f) {
			t.Run(browser+"/"+write.name, func(t *testing.T) {
				w := f.send(write.method, write.path, write.body, headersOf(write.headers, map[string]string{"Cookie": liveCookie}, origin))
				if w.Code != http.StatusForbidden {
					t.Fatalf("%s %s = %d %s, want 403", write.method, write.path, w.Code, w.Body.String())
				}
				id, message := decodeErrBody(t, w)
				if id != "forbidden" || message != crossOriginRefusal {
					t.Fatalf("body = %s, want the gate's forbidden error", w.Body.String())
				}
			})
		}
	}
	t.Run("MCP", func(t *testing.T) {
		w := f.send(http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, map[string]string{
			"Cookie": liveCookie, "Origin": siblingOrigin, "Sec-Fetch-Site": "same-site",
			"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
		})
		if w.Code != http.StatusForbidden {
			t.Fatalf("POST /mcp = %d %s, want 403", w.Code, w.Body.String())
		}
	})
	if len(f.keys.keys) != 1 || f.keys.keys[f.enrolled].Name != "laptop" {
		t.Fatalf("keys after refused writes = %+v, want only the enrolled one", f.keys.keys)
	}
	if f.suspended(t) {
		t.Fatal("a refused suspend suspended the service")
	}
}

// The callers that send the cookie today keep working: the dashboard in a
// browser (with or without Sec-Fetch-Site), a page on bex-api's own origin, the
// dashboard's server rendering and curl (neither header), and a dev proxy that
// forwards Sec-Fetch-Site: same-origin. A bearer or X-Session-Token is not the
// cookie and is accepted from any origin.
func TestCookieWriteFromATrustedCallerIsServed(t *testing.T) {
	callers := map[string]map[string]string{
		"the dashboard":                       {"Cookie": liveCookie, "Origin": trustedDashboard, "Sec-Fetch-Site": "same-site"},
		"the dashboard, no Sec-Fetch-Site":    {"Cookie": liveCookie, "Origin": trustedDashboard},
		"a page on the API's own origin":      {"Cookie": liveCookie, "Origin": "http://example.com"}, // httptest's Host
		"a same-origin fetch":                 {"Cookie": liveCookie, "Origin": "http://localhost:5173", "Sec-Fetch-Site": "same-origin"},
		"server rendering or curl":            {"Cookie": liveCookie},
		"a bearer from a sibling host":        {"Authorization": "Bearer " + testToken, "Origin": siblingOrigin, "Sec-Fetch-Site": "same-site"},
		"X-Session-Token from a sibling host": {"X-Session-Token": "live-session", "Cookie": liveCookie, "Origin": siblingOrigin, "Sec-Fetch-Site": "same-site"},
	}
	for caller, headers := range callers {
		t.Run(caller, func(t *testing.T) {
			f := newCookieOriginFixture(t, trustedDashboard)
			for _, write := range cookieWrites(t, f) {
				w := f.send(write.method, write.path, write.body, headersOf(write.headers, headers))
				if w.Code >= 300 || strings.Contains(w.Body.String(), `"errors"`) {
					t.Fatalf("%s: %s %s = %d %s", write.name, write.method, write.path, w.Code, w.Body.String())
				}
				if write.path == "/v1/services/web/suspend" {
					if !f.suspended(t) {
						t.Fatal("the suspend was served but the service is not suspended")
					}
				}
			}
			// Four creates (two GraphQL, two REST) joined the enrolled key,
			// which the delete then removed.
			if _, ok := f.keys.keys[f.enrolled]; ok || len(f.keys.keys) != 4 {
				t.Fatalf("keys = %d (enrolled present %v), want 4 new ones", len(f.keys.keys), ok)
			}
		})
	}
}

// Safe methods are not checked: a read, an EventSource or WebSocket upgrade
// (both GET) and the GitHub callback behave as before from any origin.
func TestCookieReadFromAnyOriginIsServed(t *testing.T) {
	f := newCookieOriginFixture(t, trustedDashboard)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		w := f.send(method, "/v1/ssh-keys", "", map[string]string{"Cookie": liveCookie, "Origin": siblingOrigin, "Sec-Fetch-Site": "same-site"})
		if w.Code != http.StatusOK {
			t.Fatalf("%s /v1/ssh-keys from a sibling host = %d %s", method, w.Code, w.Body.String())
		}
	}
}

// The session cookie is read under either of its names, the host-only
// __Host- one first, and is the cookie under both: Kratos decides whose session
// it is, and a write it signs in is still checked for where it came from.
func TestSessionCookieUnderEitherName(t *testing.T) {
	for _, tc := range []struct{ header, want string }{
		{"__Host-ory_kratos_session=host", "host"},
		{"ory_kratos_session=default", "default"},
		{"ory_kratos_session=default; __Host-ory_kratos_session=host", "host"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/graphql", nil)
		r.Header.Set("Cookie", tc.header)
		if got := presentedCredential(r); got.kind != "session" || !got.cookie || got.value != tc.want {
			t.Fatalf("Cookie %q: credential %+v, want the session cookie %q", tc.header, got, tc.want)
		}
	}
	f := newCookieOriginFixture(t, trustedDashboard)
	hostCookie := "__Host-" + liveCookie
	if w := f.send(http.MethodGet, "/v1/ssh-keys", "", map[string]string{"Cookie": hostCookie}); w.Code != http.StatusOK {
		t.Fatalf("GET /v1/ssh-keys with the __Host- cookie = %d %s", w.Code, w.Body.String())
	}
	w := f.send(http.MethodPost, "/v1/services/web/suspend", "", map[string]string{"Cookie": hostCookie, "Origin": siblingOrigin, "Sec-Fetch-Site": "same-site"})
	if w.Code != http.StatusForbidden || f.suspended(t) {
		t.Fatalf("a sibling's suspend with the __Host- cookie = %d %s (suspended %v), want 403", w.Code, w.Body.String(), f.suspended(t))
	}
	w = f.send(http.MethodPost, "/v1/services/web/suspend", "", map[string]string{"Cookie": hostCookie, "Origin": trustedDashboard, "Sec-Fetch-Site": "same-origin"})
	if w.Code >= 300 || !f.suspended(t) {
		t.Fatalf("the dashboard's suspend with the __Host- cookie = %d %s", w.Code, w.Body.String())
	}
}

// Production's Kratos reads its session cookie under one name,
// __Host-ory_kratos_session, which only the dashboard's own host can set.
// bex-api hands Kratos the cookies as the browser sent them, so an
// ory_kratos_session that another bex.co host set for the whole domain signs
// no one in, alone or beside the visitor's own session.
func TestATossedDefaultNameCookieSignsNoOneIn(t *testing.T) {
	kratos := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("__Host-ory_kratos_session")
		if r.URL.Path != "/sessions/whoami" || err != nil || r.Header.Get("X-Session-Token") != "" {
			http.Error(w, `{"error":{"code":401}}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"identity":{"id":%q,"traits":{"email":"someone@example.com"}}}`, "identity-"+cookie.Value)
	}))
	t.Cleanup(kratos.Close)
	gate, err := (&Server{HydraAdminURL: fakeHydraURL(t), KratosURL: kratos.URL}).newAuthGate()
	if err != nil {
		t.Fatalf("newAuthGate: %v", err)
	}
	for _, tc := range []struct{ cookie, want string }{
		{"ory_kratos_session=attacker", ""},
		{"ory_kratos_session=attacker; __Host-ory_kratos_session=visitor", "session/identity-visitor"},
		{"__Host-ory_kratos_session=visitor; ory_kratos_session=attacker", "session/identity-visitor"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/probe", nil)
		r.Header.Set("Cookie", tc.cookie)
		w := httptest.NewRecorder()
		gate.middleware(echoIdentity).ServeHTTP(w, r)
		switch {
		case tc.want == "" && w.Code != http.StatusUnauthorized:
			t.Fatalf("Cookie %q = %d %q, want 401", tc.cookie, w.Code, w.Body.String())
		case tc.want != "" && (w.Code != http.StatusOK || w.Body.String() != tc.want):
			t.Fatalf("Cookie %q = %d %q, want %q", tc.cookie, w.Code, w.Body.String(), tc.want)
		}
	}
}

// BEX_API_CORS_ORIGIN entries that are not bare origins are logged and
// skipped; bex-api still starts, and the entries that are origins are trusted.
func TestCookieWriteOriginsSkipAMalformedEntry(t *testing.T) {
	logged := captureLog(t)
	f := newCookieOriginFixture(t, "https://dashboard.bex.co/, *, https://admin.example/path, https://admin.example")
	for _, entry := range []string{`"https://dashboard.bex.co/"`, `"*"`, `"https://admin.example/path"`} {
		if !strings.Contains(logged.String(), "BEX_API_CORS_ORIGIN entry skipped") || !strings.Contains(logged.String(), entry) {
			t.Errorf("log does not name the skipped entry %s:\n%s", entry, logged.String())
		}
	}
	if strings.Contains(logged.String(), `"https://admin.example"`) {
		t.Errorf("the valid entry was logged as skipped:\n%s", logged.String())
	}
	suspend := func(origin string) int {
		return f.send(http.MethodPost, "/v1/services/web/suspend", "", map[string]string{"Cookie": liveCookie, "Origin": origin, "Sec-Fetch-Site": "same-site"}).Code
	}
	if code := suspend(trustedDashboard); code != http.StatusForbidden {
		t.Fatalf("an origin listed only with a trailing slash = %d, want 403", code)
	}
	if code := suspend("https://admin.example"); code != http.StatusAccepted {
		t.Fatalf("the listed origin = %d, want 202", code)
	}
}
