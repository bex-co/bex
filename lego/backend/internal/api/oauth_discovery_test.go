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
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func TestAudienceValidation(t *testing.T) {
	const resource = "https://api.bex.co/mcp"
	cases := []struct {
		name     string
		aud      []string
		resource string
		want     int
	}{
		{"aud-includes-resource-accepted", []string{"https://other.example", resource}, resource, 200},
		{"aud-mismatch-rejected", []string{"https://someone-else.example"}, resource, 401},
		// Hydra has no RFC 8707 `resource` param; client_credentials API-key
		// tokens carry no audience and must keep working (documented subset).
		{"empty-aud-accepted", nil, resource, 200},
		{"no-resource-configured-no-check", []string{"https://someone-else.example"}, "", 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			hydra := fakeHydra(t, &hits, "", tc.aud...)
			mw := newOryAuth(hydra.URL, "", tc.resource, "", "", false, nil, nil, nil, "").middleware(echoIdentity)
			if w := do(t, mw, http.MethodGet, "/mcp", testToken, ""); w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func TestIssuerValidation(t *testing.T) {
	const issuer = "https://oauth.bex.co"
	cases := []struct {
		name   string
		iss    string // token's introspected issuer
		issuer string // configured expected issuer
		want   int
	}{
		{"iss-matches-accepted", issuer, issuer, 200},
		{"iss-mismatch-rejected", "https://attacker.example", issuer, 401},
		// Defensive shape (mirrors the aud check): a token that carries no iss
		// is not hard-rejected — client_credentials tokens need not include it.
		{"empty-iss-accepted", "", issuer, 200},
		{"no-issuer-configured-no-check", "https://attacker.example", "", 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			hydra := fakeHydra(t, &hits, tc.iss)
			mw := newOryAuth(hydra.URL, "", "", tc.issuer, "", false, nil, nil, nil, "").middleware(echoIdentity)
			if w := do(t, mw, http.MethodGet, "/mcp", testToken, ""); w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func TestWWWAuthenticateResourceMetadata(t *testing.T) {
	t.Run("enriched-when-configured", func(t *testing.T) {
		mw := newOryAuth(fakeHydraURL(t), "", "https://api.bex.co/mcp", "",
			"https://api.bex.co/.well-known/oauth-protected-resource", false, nil, nil, nil, "").middleware(echoIdentity)
		w := do(t, mw, http.MethodGet, "/mcp", "", "") // no credential
		if w.Code != 401 {
			t.Fatalf("status = %d, want 401", w.Code)
		}
		got := w.Header().Get("WWW-Authenticate")
		want := `Bearer resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource"`
		if got != want {
			t.Fatalf("WWW-Authenticate = %q, want %q", got, want)
		}
	})

	t.Run("bare-when-unconfigured", func(t *testing.T) {
		mw := newOryAuth(fakeHydraURL(t), "", "", "", "", false, nil, nil, nil, "").middleware(echoIdentity)
		w := do(t, mw, http.MethodGet, "/mcp", "", "")
		if got := w.Header().Get("WWW-Authenticate"); got != "Bearer" {
			t.Fatalf("WWW-Authenticate = %q, want bare Bearer (unchanged behavior)", got)
		}
	})
}

// bex-api serves the root document and one per MCP endpoint at its
// path-inserted URL (RFC 9728 §3.1), each naming the endpoint as its resource:
// §3.3 has a client refuse a document whose resource is not the URL it was
// inserted into. Render's server serves /.well-known/oauth-protected-resource/mcp
// as its root, naming https://mcp.render.com/mcp (w37/m1144). The root and
// /mcp documents list every advertised scope; /mcp/cloud-agents' lists only
// bex.cloud_agents, as Devin's lists only `devin` (w37/050).
func TestProtectedResourceMetadataEndpoint(t *testing.T) {
	newHandler := func(issuer, resource string) http.Handler {
		t.Helper()
		srv := NewServer(nil, Deps{})
		srv.HydraAdminURL = fakeHydraURL(t)
		srv.OAuthIssuer = issuer
		srv.OAuthResource = resource
		h, err := srv.Handler()
		if err != nil {
			t.Fatalf("Handler: %v", err)
		}
		return h
	}
	// Round-14 #1 / w8/m27 / w2/m78: discovery advertises the closed
	// least-privilege vocabulary so MCP clients request exactly those scopes.
	// bex.api is a platform-client compatibility alias and is not advertised;
	// there is no bex.api.read rename. OAUTH_API_SCOPE is not a derivation
	// base for this list.
	every := []string{core.ScopeRead, core.ScopeWrite, core.ScopeSensitive, core.ScopeCloudAgents}
	documents := []struct {
		path, resource string
		scopes         []string
	}{
		{"/.well-known/oauth-protected-resource", "https://api.bex.co/mcp", every},
		{"/.well-known/oauth-protected-resource/mcp", "https://api.bex.co/mcp", every},
		{"/.well-known/oauth-protected-resource/mcp/cloud-agents", "https://api.bex.co/mcp/cloud-agents", []string{core.ScopeCloudAgents}},
	}

	t.Run("serves-metadata-when-configured", func(t *testing.T) {
		h := newHandler("https://oauth.bex.co", "https://api.bex.co/mcp")
		for _, doc := range documents {
			w := do(t, h, http.MethodGet, doc.path, "", "")
			if w.Code != 200 {
				t.Fatalf("%s: status = %d, want 200 (open, no auth)", doc.path, w.Code)
			}
			var body struct {
				Resource             string   `json:"resource"`
				AuthorizationServers []string `json:"authorization_servers"`
				BearerMethods        []string `json:"bearer_methods_supported"`
				ScopesSupported      []string `json:"scopes_supported"`
			}
			if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
				t.Fatalf("%s: decode: %v", doc.path, err)
			}
			if body.Resource != doc.resource {
				t.Fatalf("%s: resource = %q, want %q", doc.path, body.Resource, doc.resource)
			}
			if len(body.AuthorizationServers) != 1 || body.AuthorizationServers[0] != "https://oauth.bex.co" {
				t.Fatalf("%s: authorization_servers = %v", doc.path, body.AuthorizationServers)
			}
			if len(body.BearerMethods) != 1 || body.BearerMethods[0] != "header" {
				t.Fatalf("%s: bearer_methods_supported = %v, want [header] as Render's", doc.path, body.BearerMethods)
			}
			if !slices.Equal(body.ScopesSupported, doc.scopes) {
				t.Fatalf("%s: scopes_supported = %v, want %v", doc.path, body.ScopesSupported, doc.scopes)
			}
		}
	})

	t.Run("absent-when-unconfigured", func(t *testing.T) {
		h := newHandler("", "")
		for _, doc := range documents {
			if w := do(t, h, http.MethodGet, doc.path, "", ""); w.Code != 404 {
				t.Fatalf("%s: status = %d, want 404 (byte-identical prior behavior)", doc.path, w.Code)
			}
		}
	})
}

// The root document and /mcp's answer every method as mcp.render.com's do
// (2026-12-28), whatever Origin and preflight headers a request carries: GET
// and HEAD the document, and any other method, OPTIONS included, 405 with
// Allow: GET, HEAD and the plain-text body "method not allowed". No answer
// carries an Access-Control-* header or varies on Origin, the allowed dashboard
// origin's included, because render-mcp-server configures no CORS (w37/066).
// A path beside them keeps the API's CORS. /mcp/cloud-agents' answers as
// Devin's (TestCloudAgentsMetadataAnswersAsDevins).
func TestProtectedResourceMetadataAnswersAsRenders(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.OAuthIssuer, srv.OAuthResource = "https://oauth.bex.co", "https://api.bex.co/mcp"
	srv.CORSOrigin = corsTestOrigin
	h := buildHandler(t, srv)
	requests := map[string]map[string]string{
		"bare":                          nil,
		"from the dashboard":            {"Origin": corsTestOrigin},
		"from another origin":           {"Origin": "https://example.com"},
		"preflight from the dashboard":  {"Origin": corsTestOrigin, "Access-Control-Request-Method": http.MethodGet, "Access-Control-Request-Headers": "mcp-protocol-version"},
		"preflight from another origin": {"Origin": "https://example.com", "Access-Control-Request-Method": http.MethodGet},
	}
	paths := []string{protectedResourceMetadataPath, protectedResourceMetadataPath + "/mcp"}
	methods := []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	for _, path := range paths {
		for _, method := range methods {
			for name, header := range requests {
				what := method + " " + path + " " + name
				w := request(h, method, path, "", header)
				for key := range w.Header() {
					if strings.HasPrefix(key, "Access-Control-") {
						t.Errorf("%s: %s = %q, want no CORS header", what, key, w.Header().Get(key))
					}
				}
				if vary := w.Header().Values("Vary"); slices.ContainsFunc(vary, func(v string) bool { return strings.Contains(v, "Origin") || strings.Contains(v, "Access-Control") }) {
					t.Errorf("%s: Vary = %q, want none on Origin or a preflight header", what, vary)
				}
				if method == http.MethodGet || method == http.MethodHead {
					if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" {
						t.Errorf("%s = %d (%s), want the document", what, w.Code, w.Header().Get("Content-Type"))
					}
					continue
				}
				if w.Code != http.StatusMethodNotAllowed || w.Body.String() != "method not allowed\n" ||
					w.Header().Get("Content-Type") != "text/plain; charset=utf-8" || w.Header().Get("Allow") != "GET, HEAD" {
					t.Errorf("%s = %d %q (%s) Allow %q, want Render's 405 \"method not allowed\" with Allow: GET, HEAD",
						what, w.Code, w.Body.String(), w.Header().Get("Content-Type"), w.Header().Get("Allow"))
				}
			}
		}
	}
	if w := corsPreflight(h, protectedResourceMetadataPath+"/v1", http.MethodGet, corsTestOrigin); w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != corsTestOrigin {
		t.Errorf("preflight of a path beside the documents = %d Allow-Origin %q, want the API's CORS 204", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
}

// /mcp/cloud-agents' discovery document answers as mcp.devin.ai's did on
// 2026-12-30 (w37/101), with no token asked: the document for every method, an
// OPTIONS that is no preflight included, and Starlette's CORS answer for a
// preflight. Any origin can read each, and none allows credentials.
func TestCloudAgentsMetadataAnswersAsDevins(t *testing.T) {
	h := devinCORSServer(t)
	const document = `{"authorization_servers":["https://oauth.bex.co"],"bearer_methods_supported":["header"],"resource":"https://api.bex.co/mcp/cloud-agents","scopes_supported":["bex.cloud_agents"]}`
	unread := http.Header{"Vary": {"Origin"}}
	readable := http.Header{"Vary": {"Origin"}, "Access-Control-Allow-Origin": {"*"}, "Access-Control-Expose-Headers": {"WWW-Authenticate"}}
	check := func(method string, header map[string]string, status int, contentType, body string, cors http.Header) {
		t.Helper()
		w := request(h, method, cloudAgentsMetadataPath, "", header)
		if w.Code != status || w.Header().Get("Content-Type") != contentType || strings.TrimSpace(w.Body.String()) != body {
			t.Errorf("%s %v = %d %q (%s), want Devin's %d %q", method, header, w.Code, w.Body.String(), w.Header().Get("Content-Type"), status, body)
		}
		if got := devinCORSHeaders(w.Header()); !maps.EqualFunc(got, cors, slices.Equal) {
			t.Errorf("%s %v: headers %q, want Devin's %q", method, header, got, cors)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, "BREW"} {
		check(method, nil, http.StatusOK, "application/json", document, unread)
		check(method, map[string]string{"Access-Control-Request-Method": http.MethodGet}, http.StatusOK, "application/json", document, unread)
		for _, origin := range []string{"https://example.com", corsTestOrigin, "null", ""} {
			check(method, map[string]string{"Origin": origin}, http.StatusOK, "application/json", document, readable)
			check(method, map[string]string{"Origin": origin, "Cookie": liveCookie}, http.StatusOK, "application/json", document, readable)
		}
	}
	for _, origin := range []string{"https://example.com", corsTestOrigin, "null", ""} {
		const plain = "text/plain; charset=utf-8"
		check(http.MethodOptions, map[string]string{"Origin": origin, "Access-Control-Request-Method": http.MethodGet}, http.StatusOK, plain, "OK", devinPreflightHeaders())
		check(http.MethodOptions, map[string]string{"Origin": origin, "Access-Control-Request-Method": http.MethodGet, "Access-Control-Request-Headers": "mcp-protocol-version"}, http.StatusOK, plain, "OK", devinPreflightHeaders("mcp-protocol-version"))
		check(http.MethodOptions, map[string]string{"Origin": origin, "Access-Control-Request-Method": "BREW"}, http.StatusBadRequest, plain, "Disallowed CORS method", devinPreflightHeaders())
	}
}

// An MCP endpoint's 401 reads as Render's server words its own,
// `Bearer realm="https://mcp.render.com/mcp", resource_metadata="https://mcp.render.com/.well-known/oauth-protected-resource/mcp"`:
// the endpoint as the realm and its own path-inserted metadata URL, for a
// request with no credential and one with a token Hydra does not know alike.
// /mcp/cloud-agents' then asks for its scope, as Devin's 401 ends in
// `scope="devin"` (w37/050). The rest of the API keeps the root document's
// (w37/m1144).
func TestMCPChallengesNameTheirOwnMetadata(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.OAuthIssuer, srv.OAuthResource = "https://oauth.bex.co", "https://api.bex.co/mcp"
	h := buildHandler(t, srv)
	const (
		mcp         = `Bearer realm="https://api.bex.co/mcp", resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource/mcp"`
		cloudAgents = `Bearer realm="https://api.bex.co/mcp/cloud-agents", resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource/mcp/cloud-agents", scope="bex.cloud_agents"`
		api         = `Bearer resource_metadata="https://api.bex.co/.well-known/oauth-protected-resource"`
	)
	for _, tc := range []struct{ method, path, token, want string }{
		{http.MethodPost, "/mcp", "", mcp},
		{http.MethodPost, "/mcp", "unknown-token", mcp},
		{http.MethodGet, "/mcp", "", mcp},
		{http.MethodPost, "/mcp/cloud-agents", "", cloudAgents},
		{http.MethodPost, "/mcp/cloud-agents", "unknown-token", cloudAgents},
		{http.MethodGet, "/v1/services", "", api},
		{http.MethodGet, "/v1/services", "unknown-token", api},
	} {
		w := do(t, h, tc.method, tc.path, tc.token, "")
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: status = %d, want 401", tc.method, tc.path, w.Code)
		}
		if got := w.Header().Get("WWW-Authenticate"); got != tc.want {
			t.Errorf("%s %s (token %q): WWW-Authenticate = %q, want %q", tc.method, tc.path, tc.token, got, tc.want)
		}
	}
}

// A client that checks what RFC 9728 §3.3 has it check, as the MCP Go SDK's
// does, finds each endpoint's authorization server from its 401 alone.
// Before w37/m1144 /mcp/cloud-agents' 401 named the root document, whose
// resource is /mcp, and its own document named /mcp too, so such a client
// refused both and took bex-api's origin for the authorization server. The
// scope it then asks for is the challenge's, the first source of the MCP
// authorization spec's scope selection: bex.cloud_agents on
// /mcp/cloud-agents, and none on /mcp, as on Render's (w37/050).
func TestStrictMCPClientDiscoversEachEndpointsAuthorizationServer(t *testing.T) {
	ts := httptest.NewUnstartedServer(nil)
	origin := "http://" + ts.Listener.Addr().String()
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.OAuthIssuer, srv.OAuthResource = "https://oauth.bex.co", origin+"/mcp"
	ts.Config.Handler = buildHandler(t, srv)
	ts.Start()
	t.Cleanup(ts.Close)
	for path, scope := range map[string]string{"/mcp": "", cloudAgentsMountPath: core.ScopeCloudAgents} {
		endpoint := origin + path
		resp, err := ts.Client().Post(endpoint, "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("POST %s = %d, want 401", path, resp.StatusCode)
		}
		challenges, err := oauthex.ParseWWWAuthenticate(resp.Header.Values("WWW-Authenticate"))
		if err != nil {
			t.Fatalf("%s: the challenge does not parse: %v", path, err)
		}
		var metadataURL, asked string
		for _, c := range challenges {
			if c.Scheme == "bearer" {
				metadataURL, asked = c.Params["resource_metadata"], c.Params["scope"]
			}
		}
		if asked != scope {
			t.Errorf("%s: the challenge asks for scope %q, want %q", path, asked, scope)
		}
		prm, err := oauthex.GetProtectedResourceMetadata(t.Context(), metadataURL, endpoint, ts.Client())
		if err != nil {
			t.Fatalf("%s: a strict client refuses the metadata its 401 names: %v", path, err)
		}
		if len(prm.AuthorizationServers) != 1 || prm.AuthorizationServers[0] != "https://oauth.bex.co" {
			t.Fatalf("%s: authorization_servers = %v", path, prm.AuthorizationServers)
		}
	}
}

func TestResourceMetadataURLDerivation(t *testing.T) {
	cases := []struct {
		issuer, resource, want string
	}{
		{"https://oauth.bex.co", "https://api.bex.co/mcp", "https://api.bex.co/.well-known/oauth-protected-resource"},
		{"https://oauth.bex.co", "http://localhost:8090/mcp", "http://localhost:8090/.well-known/oauth-protected-resource"},
		{"", "https://api.bex.co/mcp", ""},   // discovery off
		{"https://oauth.bex.co", "", ""},     // discovery off
		{"https://oauth.bex.co", ":bad", ""}, // unparseable resource — no endpoint, no hint
	}
	for _, tc := range cases {
		s := &Server{OAuthIssuer: tc.issuer, OAuthResource: tc.resource}
		if got := s.resourceMetadataURL(); got != tc.want {
			t.Fatalf("resourceMetadataURL(%q, %q) = %q, want %q", tc.issuer, tc.resource, got, tc.want)
		}
	}
}
