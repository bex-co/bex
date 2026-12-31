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

package github

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/prometheus/client_golang/prometheus"
)

// testKeyPEM generates an RSA key and returns its PKCS1 PEM plus the key.
func testKeyPEM(t *testing.T) (string, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
	return string(pemBytes), key
}

func TestNewClientRejectsBadConfig(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	cases := []struct {
		name string
		cfg  Config
	}{
		{"empty", Config{}},
		{"missing slug", Config{AppID: "1", PrivateKey: keyPEM}},
		{"non-numeric id", Config{AppID: "abc", PrivateKey: keyPEM, Slug: "x"}},
		{"bad key", Config{AppID: "1", PrivateKey: "not a pem", Slug: "x"}},
		{"OAuth client id only", Config{AppID: "1", PrivateKey: keyPEM, Slug: "x", ClientID: "client"}},
		{"OAuth client secret only", Config{AppID: "1", PrivateKey: keyPEM, Slug: "x", ClientSecret: "secret"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewClient(tc.cfg); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestAppJWTClaims(t *testing.T) {
	keyPEM, key := testKeyPEM(t)
	c, err := NewClient(Config{AppID: "12345", PrivateKey: keyPEM, Slug: "bex"})
	if err != nil {
		t.Fatal(err)
	}
	fixed := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return fixed }

	tokStr, err := c.appJWT()
	if err != nil {
		t.Fatal(err)
	}
	var claims jwt.RegisteredClaims
	parsed, err := jwt.ParseWithClaims(tokStr, &claims, func(tok *jwt.Token) (any, error) {
		if tok.Method.Alg() != jwt.SigningMethodRS256.Alg() {
			return nil, fmt.Errorf("unexpected alg %s", tok.Method.Alg())
		}
		return &key.PublicKey, nil
	}, jwt.WithTimeFunc(func() time.Time { return fixed }))
	if err != nil || !parsed.Valid {
		t.Fatalf("parse jwt: %v valid=%v", err, parsed.Valid)
	}
	if claims.Issuer != "12345" {
		t.Errorf("iss = %q, want 12345", claims.Issuer)
	}
	if got := claims.IssuedAt.Time; !got.Equal(fixed.Add(-60 * time.Second)) {
		t.Errorf("iat = %v, want %v", got, fixed.Add(-60*time.Second))
	}
	if got := claims.ExpiresAt.Time; !got.Equal(fixed.Add(9 * time.Minute)) {
		t.Errorf("exp = %v, want %v", got, fixed.Add(9*time.Minute))
	}
}

func TestMintInstallationToken(t *testing.T) {
	keyPEM, key := testKeyPEM(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/app/installations/99/access_tokens" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		// The Authorization header must be a valid app JWT signed by our key.
		auth := r.Header.Get("Authorization")
		const p = "Bearer "
		if len(auth) <= len(p) || auth[:len(p)] != p {
			t.Fatalf("missing Bearer auth: %q", auth)
		}
		_, err := jwt.Parse(auth[len(p):], func(*jwt.Token) (any, error) { return &key.PublicKey, nil })
		if err != nil {
			t.Errorf("app jwt invalid: %v", err)
		}
		var body struct {
			Repositories []string          `json:"repositories"`
			Permissions  map[string]string `json:"permissions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Repositories) != 0 || body.Permissions["contents"] != "read" || body.Permissions["metadata"] != "read" {
			t.Fatalf("ordinary token must remain read-only across the installation: %+v", body)
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"token":"ghs_abc","expires_at":"2026-07-11T13:00:00Z"}`)
	}))
	defer srv.Close()

	c, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	c.baseURL = srv.URL

	tok, err := c.MintInstallationToken(context.Background(), 99)
	if err != nil {
		t.Fatal(err)
	}
	if tok.Token != "ghs_abc" {
		t.Errorf("token = %q", tok.Token)
	}
	want := time.Date(2026, 7, 11, 13, 0, 0, 0, time.UTC)
	if !tok.ExpiresAt.Equal(want) {
		t.Errorf("expiresAt = %v, want %v", tok.ExpiresAt, want)
	}
}

func TestMintSessionInstallationTokenNarrowsRepositoryAndPermissions(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app/installations/42/access_tokens" || r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("request path=%q content-type=%q", r.URL.Path, r.Header.Get("Content-Type"))
		}
		var body struct {
			Repositories []string          `json:"repositories"`
			Permissions  map[string]string `json:"permissions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Repositories) != 1 || body.Repositories[0] != "repo" || len(body.Permissions) != 3 ||
			body.Permissions["contents"] != "write" || body.Permissions["workflows"] != "write" || body.Permissions["metadata"] != "read" {
			t.Fatalf("scoped token body = %+v", body)
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"token":"ghs_scoped","expires_at":"2026-08-01T13:00:00Z"}`)
	}))
	defer server.Close()

	client, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	client.baseURL = server.URL
	token, err := client.MintSessionInstallationToken(context.Background(), 42, "repo")
	if err != nil || token.Token != "ghs_scoped" {
		t.Fatalf("MintSessionInstallationToken token=%+v err=%v", token, err)
	}
	if _, err := client.MintSessionInstallationToken(context.Background(), 42, "owner/repo"); err == nil {
		t.Fatal("repository owner must not reach GitHub's name-only narrowing field")
	}
}

// w10/014: an installation that has not granted Workflows refuses the whole
// workflows:write mint with 422, so the session still gets a contents:write
// token; a 422 the narrower mint repeats (a repository the installation cannot
// reach) stays an error.
func TestMintSessionInstallationTokenFallsBackWithoutWorkflows(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	var mu sync.Mutex
	var requested []string
	reachable := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Permissions map[string]string `json:"permissions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		perms, _ := json.Marshal(body.Permissions)
		mu.Lock()
		requested = append(requested, string(perms))
		refuse := body.Permissions["workflows"] != "" || !reachable
		mu.Unlock()
		if refuse {
			http.Error(w, `{"message":"The permissions requested are not granted to this installation."}`, http.StatusUnprocessableEntity)
			return
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"token":"ghs_contents","expires_at":"2026-08-01T13:00:00Z"}`)
	}))
	defer server.Close()
	client, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	client.baseURL = server.URL

	token, err := client.MintSessionInstallationToken(context.Background(), 42, "repo")
	if err != nil || token.Token != "ghs_contents" {
		t.Fatalf("fallback mint = %+v %v", token, err)
	}
	want := []string{`{"contents":"write","metadata":"read","workflows":"write"}`, `{"contents":"write","metadata":"read"}`}
	if !slices.Equal(requested, want) {
		t.Fatalf("mints = %v, want %v", requested, want)
	}

	mu.Lock()
	requested, reachable = nil, false
	mu.Unlock()
	var apiErr *APIError
	if _, err := client.MintSessionInstallationToken(context.Background(), 42, "repo"); !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnprocessableEntity {
		t.Fatalf("an unreachable repository = %v, want the 422", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requested) != 2 {
		t.Fatalf("mints = %v, want the workflows mint and the contents one", requested)
	}
}

// w22/133: an installation that refused the full set once is asked for both
// sets at once on its next mints, so each costs one GitHub round trip
// instead of a 422 and a retry, and the full set's token is handed out again
// as soon as GitHub grants it. Each installation is remembered on its own.
func TestMintAsksARefusingInstallationForBothSetsAtOnce(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	var (
		mu        sync.Mutex
		requested []string
		granted   = map[string]bool{}
		together  chan struct{} // non-nil: each request waits for a second one
		arrivals  int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Permissions map[string]string `json:"permissions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		set := "contents"
		if body.Permissions["workflows"] != "" {
			set = "workflows"
		}
		mu.Lock()
		requested = append(requested, set)
		full := granted[r.URL.Path]
		wait := together
		if wait != nil {
			if arrivals++; arrivals == 2 {
				close(wait)
			}
		}
		mu.Unlock()
		if wait != nil {
			select {
			case <-wait:
			case <-time.After(5 * time.Second):
				http.Error(w, "the other set was not asked for at the same time", http.StatusInternalServerError)
				return
			}
		}
		if set == "workflows" && !full {
			http.Error(w, `{"message":"The permissions requested are not granted to this installation."}`, http.StatusUnprocessableEntity)
			return
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, `{"token":"ghs_%s","expires_at":"2026-08-01T13:00:00Z"}`, set)
	}))
	defer server.Close()
	client, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	client.baseURL = server.URL

	mint := func(installationID int64, pair bool, wantToken string, wantRequested ...string) {
		t.Helper()
		mu.Lock()
		requested, together, arrivals = nil, nil, 0
		if pair {
			together = make(chan struct{})
		}
		mu.Unlock()
		token, err := client.MintSessionInstallationToken(context.Background(), installationID, "repo")
		if err != nil || token.Token != wantToken {
			t.Fatalf("installation %d mint = %+v %v, want %s", installationID, token, err, wantToken)
		}
		mu.Lock()
		defer mu.Unlock()
		got := slices.Clone(requested)
		if pair {
			slices.Sort(got)
		}
		if !slices.Equal(got, wantRequested) {
			t.Fatalf("installation %d asked for %v, want %v", installationID, requested, wantRequested)
		}
	}

	mint(42, false, "ghs_contents", "workflows", "contents")
	mint(42, true, "ghs_contents", "contents", "workflows")
	mu.Lock()
	granted["/app/installations/42/access_tokens"] = true
	mu.Unlock()
	mint(42, true, "ghs_workflows", "contents", "workflows")
	mint(42, false, "ghs_workflows", "workflows")
	mint(43, false, "ghs_contents", "workflows", "contents")
}

// w22/133: each access-token POST is timed by its answer, so a mint that
// falls back shows as a 422 and a 201, and a POST that got no answer as an
// error.
func TestMintTimesEachAccessTokenRequest(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Permissions map[string]string `json:"permissions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		switch {
		case body.Permissions["workflows"] != "":
			http.Error(w, `{"message":"The permissions requested are not granted to this installation."}`, http.StatusUnprocessableEntity)
		case body.Permissions["contents"] == "read":
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"token":"ghs_contents","expires_at":"2026-08-01T13:00:00Z"}`)
		}
	}))
	registry := prometheus.NewRegistry()
	client, err := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex", Registerer: registry})
	if err != nil {
		t.Fatal(err)
	}
	client.baseURL = server.URL
	if _, err := client.MintSessionInstallationToken(context.Background(), 42, "repo"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.MintRepositoryReadToken(context.Background(), 42, "repo"); err == nil {
		t.Fatal("a refused mint answered")
	}
	server.Close()
	if _, err := client.MintRepositoryReadToken(context.Background(), 42, "repo"); err == nil {
		t.Fatal("a mint with no server answered")
	}

	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]uint64{}
	for _, family := range families {
		if family.GetName() != "bex_github_installation_token_request_seconds" {
			continue
		}
		for _, metric := range family.GetMetric() {
			got[metric.GetLabel()[0].GetValue()] = metric.GetHistogram().GetSampleCount()
		}
	}
	if want := map[string]uint64{"201": 1, "422": 1, "4xx": 1, "error": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("timed requests = %v, want %v", got, want)
	}
}

// ADR111: a repository environment build's clone token is read-only and
// narrowed to its one repository.
func TestMintRepositoryReadTokenIsReadOnly(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Repositories []string          `json:"repositories"`
			Permissions  map[string]string `json:"permissions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if r.URL.Path != "/app/installations/42/access_tokens" || len(body.Repositories) != 1 || body.Repositories[0] != "repo" ||
			body.Permissions["contents"] != "read" || body.Permissions["metadata"] != "read" || len(body.Permissions) != 2 {
			t.Fatalf("read token request = %s %+v", r.URL.Path, body)
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"token":"ghs_read","expires_at":"2026-08-01T13:00:00Z"}`)
	}))
	defer server.Close()
	client, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	client.baseURL = server.URL
	if token, err := client.MintRepositoryReadToken(context.Background(), 42, "repo"); err != nil || token.Token != "ghs_read" {
		t.Fatalf("MintRepositoryReadToken = %+v / %v", token, err)
	}
	if _, err := client.MintRepositoryReadToken(context.Background(), 42, "owner/repo"); err == nil {
		t.Fatal("an owner/name reached GitHub's name-only narrowing field")
	}
}

// w10/m513: a session's gh route reads Actions, checks, statuses, pull
// requests and contents of its one repository, never anything writable. An
// installation without Actions or Commit statuses refuses that set with 422,
// so the mint falls back to the older manifest's read set; another 422 stays
// an error.
func TestMintRepositoryAPIReadTokenIsReadOnlyWithFallback(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	var mu sync.Mutex
	var requested []string
	granted := map[string]bool{"actions": true, "checks": true, "contents": true, "pull_requests": true, "statuses": true, "metadata": true}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var body struct {
			Repositories []string          `json:"repositories"`
			Permissions  map[string]string `json:"permissions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Repositories) != 1 || body.Repositories[0] != "repo" {
			t.Fatalf("repositories = %v", body.Repositories)
		}
		for name, level := range body.Permissions {
			if level != "read" {
				t.Fatalf("permission %s=%s, want read only", name, level)
			}
		}
		perms, _ := json.Marshal(body.Permissions)
		requested = append(requested, string(perms))
		for name := range body.Permissions {
			if !granted[name] {
				http.Error(w, `{"message":"The permissions requested are not granted to this installation."}`, http.StatusUnprocessableEntity)
				return
			}
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"token":"ghs_api_read","expires_at":"2026-08-01T13:00:00Z"}`)
	}))
	defer server.Close()
	client, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	client.baseURL = server.URL

	full := `{"actions":"read","checks":"read","contents":"read","metadata":"read","pull_requests":"read","statuses":"read"}`
	narrow := `{"checks":"read","contents":"read","metadata":"read","pull_requests":"read"}`
	// grant sets the installation's permissions and forgets what was asked;
	// asked is what was asked since, in the order it arrived.
	grant := func(permissions map[string]bool) {
		mu.Lock()
		defer mu.Unlock()
		requested = nil
		maps.Copy(granted, permissions)
	}
	asked := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(requested)
	}
	if token, err := client.MintRepositoryAPIReadToken(context.Background(), 42, "repo"); err != nil || token.Token != "ghs_api_read" || !slices.Equal(asked(), []string{full}) {
		t.Fatalf("full mint = %+v %v, requested %v", token, err, asked())
	}
	grant(map[string]bool{"actions": false, "statuses": false})
	if token, err := client.MintRepositoryAPIReadToken(context.Background(), 42, "repo"); err != nil || token.Token != "ghs_api_read" || !slices.Equal(asked(), []string{full, narrow}) {
		t.Fatalf("fallback mint = %+v %v, requested %v", token, err, asked())
	}
	// w22/133: the installation refused the full set, so it is asked for both.
	grant(map[string]bool{"pull_requests": false})
	var apiErr *APIError
	if _, err := client.MintRepositoryAPIReadToken(context.Background(), 42, "repo"); !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnprocessableEntity || len(asked()) != 2 {
		t.Fatalf("an installation without the narrow set = %v after %v, want the 422", err, asked())
	}
	grant(map[string]bool{"actions": true, "statuses": true, "pull_requests": true})
	if got := asked(); len(got) != 0 {
		t.Fatalf("asked %v before the mint", got)
	}
	if token, err := client.MintRepositoryAPIReadToken(context.Background(), 42, "repo"); err != nil || token.Token != "ghs_api_read" || len(asked()) != 2 {
		t.Fatalf("a mint once the installation grants the full set = %+v %v after %v", token, err, asked())
	}
	grant(nil)
	if token, err := client.MintRepositoryAPIReadToken(context.Background(), 42, "repo"); err != nil || token.Token != "ghs_api_read" || !slices.Equal(asked(), []string{full}) {
		t.Fatalf("the mint after the full set's grant = %+v %v, requested %v", token, err, asked())
	}
	if _, err := client.MintRepositoryAPIReadToken(context.Background(), 42, "owner/repo"); err == nil {
		t.Fatal("an owner/name reached GitHub's name-only narrowing field")
	}
}

// w10/m522: an admitted gh write gets the read token's reads plus pull
// requests, issues and Actions write, for the one repository, and never a
// write that moves code, refs, statuses, checks or settings. An installation
// that has not granted the whole set refuses it with 422; the mint then reads
// the installation's permissions and asks for their intersection, so the
// writes it did grant keep working.
func TestMintRepositoryAPIWriteTokenNarrowsToGrantedPermissions(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	var requested []string
	installationReads := 0
	granted := map[string]string{"actions": "write", "checks": "write", "contents": "write", "issues": "write", "metadata": "read", "pull_requests": "write", "statuses": "write", "workflows": "write"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/app/installations/42" {
			installationReads++
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 42, "account": map[string]string{"login": "octo"}, "permissions": granted})
			return
		}
		var body struct {
			Repositories []string          `json:"repositories"`
			Permissions  map[string]string `json:"permissions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Repositories) != 1 || body.Repositories[0] != "repo" {
			t.Fatalf("repositories = %v", body.Repositories)
		}
		for _, never := range []string{"contents", "workflows", "statuses", "checks", "administration", "deployments", "environments", "secrets"} {
			if level := body.Permissions[never]; level != "" && level != "read" {
				t.Fatalf("the write token asked for %s=%s", never, level)
			}
		}
		perms, _ := json.Marshal(body.Permissions)
		requested = append(requested, string(perms))
		for name, level := range body.Permissions {
			if have := granted[name]; have == "" || (level == "write" && have != "write") {
				http.Error(w, `{"message":"The permissions requested are not granted to this installation."}`, http.StatusUnprocessableEntity)
				return
			}
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"token":"ghs_api_write","expires_at":"2026-08-01T13:00:00Z"}`)
	}))
	defer server.Close()
	client, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	client.baseURL = server.URL

	full := `{"actions":"write","checks":"read","contents":"read","issues":"write","metadata":"read","pull_requests":"write","statuses":"read"}`
	if token, err := client.MintRepositoryAPIWriteToken(context.Background(), 42, "repo"); err != nil || token.Token != "ghs_api_write" || !slices.Equal(requested, []string{full}) || installationReads != 0 {
		t.Fatalf("full mint = %+v %v, requested %v, installation reads %d", token, err, requested, installationReads)
	}

	// The older self-hosted manifest: Actions and statuses read, no Issues.
	requested = nil
	granted = map[string]string{"actions": "read", "checks": "read", "contents": "write", "metadata": "read", "pull_requests": "write", "statuses": "read", "workflows": "write"}
	narrow := `{"actions":"read","checks":"read","contents":"read","metadata":"read","pull_requests":"write","statuses":"read"}`
	if token, err := client.MintRepositoryAPIWriteToken(context.Background(), 42, "repo"); err != nil || token.Token != "ghs_api_write" || !slices.Equal(requested, []string{full, narrow}) || installationReads != 1 {
		t.Fatalf("narrowed mint = %+v %v, requested %v, installation reads %d", token, err, requested, installationReads)
	}

	// An installation that grants the whole set and still answers 422 keeps
	// GitHub's error rather than asking again for the same set.
	requested = nil
	granted = map[string]string{"actions": "write", "checks": "read", "contents": "read", "issues": "write", "pull_requests": "write", "statuses": "read"}
	var apiErr *APIError
	if _, err := client.MintRepositoryAPIWriteToken(context.Background(), 42, "repo"); !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnprocessableEntity || len(requested) != 1 {
		t.Fatalf("a 422 the permissions do not explain = %v after %v, want the 422 once", err, requested)
	}
	if _, err := client.MintRepositoryAPIWriteToken(context.Background(), 42, "owner/repo"); err == nil {
		t.Fatal("an owner/name reached GitHub's name-only narrowing field")
	}
}

func TestListRepoTreeFetchesNestedDirectoryAtRef(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/repos/acme/mono/contents/services/api" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("ref") != "feature/runtime detection" {
			t.Fatalf("ref = %q", r.URL.Query().Get("ref"))
		}
		if r.Header.Get("Authorization") != "token ghs-tree" {
			t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
		}
		fmt.Fprint(w, `[{"name":"go.mod","type":"file"},{"name":"nested","type":"dir"}]`)
	}))
	defer server.Close()

	client, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	client.baseURL = server.URL
	entries, err := client.ListRepoTree(context.Background(), "ghs-tree", "acme", "mono", "services/api", "feature/runtime detection")
	if err != nil {
		t.Fatal(err)
	}
	want := []RepoTreeEntry{{Name: "go.mod", Type: "file"}, {Name: "nested", Type: "dir"}}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("entries = %+v, want %+v", entries, want)
	}
}

// GitHub reads the default branch when the request names no ref.
func TestListRepoTreeWithoutARefNamesNone(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.String(); got != "/repos/acme/mono/contents" {
			t.Errorf("request = %s, want no ref", got)
		}
		fmt.Fprint(w, `[]`)
	}))
	defer server.Close()

	client, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	client.baseURL = server.URL
	if _, err := client.ListRepoTree(context.Background(), "ghs-tree", "acme", "mono", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyInstallationAdminRequiresExplicitOrganizationAdmin(t *testing.T) {
	for _, tc := range []struct {
		name, state, role string
		want              bool
	}{
		{"active admin", "active", "admin", true},
		{"repository-only member", "active", "member", false},
		{"pending admin", "pending", "admin", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keyPEM, _ := testKeyPEM(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/login/oauth/access_token":
					fmt.Fprint(w, `{"access_token":"ghu_user"}`)
				case "/app/installations/42":
					fmt.Fprint(w, `{"id":42,"target_type":"Organization","account":{"login":"octo-org"}}`)
				case "/user":
					fmt.Fprint(w, `{"login":"octocat"}`)
				case "/user/memberships/orgs/octo-org":
					if r.Header.Get("Authorization") != "Bearer ghu_user" {
						t.Fatalf("membership request auth = %q", r.Header.Get("Authorization"))
					}
					fmt.Fprintf(w, `{"state":%q,"role":%q}`, tc.state, tc.role)
				default:
					t.Fatalf("unexpected GitHub request %s", r.URL.Path)
				}
			}))
			defer server.Close()

			client, err := NewClient(Config{
				AppID: "1", PrivateKey: keyPEM, Slug: "bex",
				ClientID: "client", ClientSecret: "secret",
			})
			if err != nil {
				t.Fatal(err)
			}
			client.baseURL = server.URL
			client.oauthBaseURL = server.URL
			got, err := client.VerifyInstallationAdmin(context.Background(), "code", 42)
			if err != nil || got != tc.want {
				t.Fatalf("VerifyInstallationAdmin = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestVerifyInstallationAdminRequiresPersonalInstallationOwner(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/oauth/access_token":
			fmt.Fprint(w, `{"access_token":"ghu_user"}`)
		case "/app/installations/42":
			fmt.Fprint(w, `{"id":42,"target_type":"User","account":{"login":"owner"}}`)
		case "/user":
			fmt.Fprint(w, `{"login":"collaborator"}`)
		default:
			t.Fatalf("unexpected GitHub request %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client, err := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex", ClientID: "client", ClientSecret: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	client.baseURL, client.oauthBaseURL = server.URL, server.URL
	if ok, err := client.VerifyInstallationAdmin(context.Background(), "code", 42); err != nil || ok {
		t.Fatalf("collaborator accepted for personal installation: ok=%v err=%v", ok, err)
	}
}

func TestListReposPagination(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/installations/7/access_tokens":
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"token":"ghs_x","expires_at":"2026-07-11T13:00:00Z"}`)
		case "/installation/repositories":
			if r.Header.Get("Authorization") != "token ghs_x" {
				t.Errorf("installation call not authed with install token: %q", r.Header.Get("Authorization"))
			}
			if r.URL.Query().Get("page") == "2" {
				fmt.Fprint(w, `{"repositories":[{"id":2,"full_name":"o/two","private":true,"default_branch":"dev","html_url":"h2","clone_url":"c2"}]}`)
				return
			}
			// page 1 points at page 2 via Link.
			w.Header().Set("Link", fmt.Sprintf(`<%s/installation/repositories?page=2>; rel="next"`, srv.URL))
			fmt.Fprint(w, `{"repositories":[{"id":1,"full_name":"o/one","private":false,"default_branch":"main","html_url":"h1","clone_url":"c1"}]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	c, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	c.baseURL = srv.URL

	repos, err := c.ListRepos(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 {
		t.Fatalf("got %d repos, want 2: %+v", len(repos), repos)
	}
	if repos[0].FullName != "o/one" || repos[0].Private {
		t.Errorf("repo0 = %+v", repos[0])
	}
	if repos[1].FullName != "o/two" || !repos[1].Private || repos[1].DefaultBranch != "dev" {
		t.Errorf("repo1 = %+v", repos[1])
	}
}

func TestListReposRejectsCyclicPagination(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/installations/7/access_tokens":
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"token":"ghs_x","expires_at":"2026-07-11T13:00:00Z"}`)
		case "/installation/repositories":
			w.Header().Set("Link", fmt.Sprintf(`<%s/installation/repositories?page=1>; rel="next"`, srv.URL))
			fmt.Fprint(w, `{"repositories":[]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	c, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	c.baseURL = srv.URL
	if _, err := c.ListRepos(context.Background(), 7); !errors.Is(err, errInventoryBound) {
		t.Fatalf("cyclic pagination error = %v, want inventory bound", err)
	}
}

func TestListReposEnforcesInventoryBounds(t *testing.T) {
	cases := []struct {
		name string
		mode string
	}{
		{name: "page", mode: "page"},
		{name: "items", mode: "items"},
		{name: "bytes", mode: "bytes"},
		{name: "origin", mode: "origin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			keyPEM, _ := testKeyPEM(t)
			var calls atomic.Int32
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/app/installations/7/access_tokens":
					w.WriteHeader(http.StatusCreated)
					fmt.Fprint(w, `{"token":"ghs_x","expires_at":"2026-07-11T13:00:00Z"}`)
				case "/installation/repositories":
					calls.Add(1)
					switch tc.mode {
					case "page":
						next := max(pageNumber(r.URL.String()), 1) + 1
						w.Header().Set("Link", fmt.Sprintf(`<%s/installation/repositories?per_page=100&page=%d>; rel="next"`, srv.URL, next))
						fmt.Fprint(w, `{"repositories":[]}`)
					case "items":
						items := strings.TrimSuffix(strings.Repeat(`{"id":1},`, maxInventoryItems+1), ",")
						fmt.Fprintf(w, `{"repositories":[%s]}`, items)
					case "bytes":
						_, _ = w.Write(make([]byte, maxInventoryPageBytes+1))
					case "origin":
						w.Header().Set("Link", `<https://evil.example/installation/repositories?page=2>; rel="next"`)
						fmt.Fprint(w, `{"repositories":[]}`)
					}
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
				}
			}))
			defer srv.Close()

			c, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
			c.baseURL = srv.URL
			if _, err := c.ListRepos(context.Background(), 7); !errors.Is(err, errInventoryBound) {
				t.Fatalf("%s bound error = %v, want inventory bound", tc.mode, err)
			}
			if got := calls.Load(); tc.mode == "page" && got != maxInventoryPages {
				t.Fatalf("page calls = %d, want exactly %d", got, maxInventoryPages)
			}
		})
	}
}

// repoPagesServer mints tokens and hands each repository page's number to
// servePage. A list still waiting after 10 s fails instead of hanging.
func repoPagesServer(t *testing.T, servePage func(w http.ResponseWriter, r *http.Request, url string, page int)) (*Client, context.Context) {
	t.Helper()
	keyPEM, _ := testKeyPEM(t)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("/app/installations/7/access_tokens", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"token":"ghs_x","expires_at":"2026-07-11T13:00:00Z"}`)
	})
	mux.HandleFunc("/installation/repositories", func(w http.ResponseWriter, r *http.Request) {
		servePage(w, r, srv.URL+"/installation/repositories?per_page=100&page=", max(pageNumber(r.URL.String()), 1))
	})
	c, err := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	if err != nil {
		t.Fatal(err)
	}
	c.baseURL = srv.URL
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return c, ctx
}

// TestListReposReadsPagesTogether holds pages 1 and 2 until both were asked
// for, then pages 3 to 6 until all four were: a list that read them one after
// another would never finish.
func TestListReposReadsPagesTogether(t *testing.T) {
	const pages = 9
	firstTwo, nextFour := make(chan struct{}, 2), make(chan struct{}, maxRepoPagesAtOnce)
	// together waits until arrived is full, or the list has given up.
	together := func(r *http.Request, arrived chan struct{}) {
		arrived <- struct{}{}
		for len(arrived) < cap(arrived) && r.Context().Err() == nil {
			time.Sleep(time.Millisecond)
		}
	}
	var inFlight, most atomic.Int32
	var asked [pages + 1]atomic.Int32
	c, ctx := repoPagesServer(t, func(w http.ResponseWriter, r *http.Request, url string, page int) {
		n := inFlight.Add(1)
		defer inFlight.Add(-1)
		for old := most.Load(); n > old && !most.CompareAndSwap(old, n); old = most.Load() {
		}
		if page > pages {
			t.Errorf("asked for page %d of %d", page, pages)
			return
		}
		if asked[page].Add(1) > 1 {
			t.Errorf("page %d asked for twice", page)
			return
		}
		switch {
		case page <= 2:
			together(r, firstTwo)
		case page <= 2+maxRepoPagesAtOnce:
			together(r, nextFour)
		}
		if page < pages {
			w.Header().Set("Link", fmt.Sprintf(`<%s%d>; rel="next", <%s%d>; rel="last"`, url, page+1, url, pages))
		}
		fmt.Fprintf(w, `{"repositories":[{"id":%d}]}`, page)
	})

	repos, err := c.ListRepos(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range repos {
		if r.ID != int64(i+1) {
			t.Fatalf("repositories out of page order: %+v", repos)
		}
	}
	if len(repos) != pages {
		t.Errorf("got %d repositories, want one from each of %d pages", len(repos), pages)
	}
	if got := most.Load(); got != maxRepoPagesAtOnce {
		t.Errorf("%d pages in flight at most, want %d", got, maxRepoPagesAtOnce)
	}
}

// TestListReposOnePageDoesNotWaitForTheSecond: page 2 is asked for before
// page 1 says there is none, and a list of one page neither waits for its
// answer nor fails with it.
func TestListReposOnePageDoesNotWaitForTheSecond(t *testing.T) {
	secondAsked, secondEnded := make(chan struct{}), make(chan struct{})
	c, ctx := repoPagesServer(t, func(w http.ResponseWriter, r *http.Request, _ string, page int) {
		if page == 2 {
			close(secondAsked)
			<-r.Context().Done()
			close(secondEnded)
			return
		}
		select {
		case <-secondAsked:
		case <-r.Context().Done():
		}
		fmt.Fprint(w, `{"repositories":[{"id":1}]}`)
	})
	repos, err := c.ListRepos(ctx, 7)
	if err != nil || len(repos) != 1 {
		t.Fatalf("ListRepos = %+v, %v; want page 1's repository", repos, err)
	}
	select {
	case <-secondEnded:
	case <-ctx.Done():
		t.Error("the read of page 2 outlived the list")
	}
}

// TestListReposFailsWithALaterPage: a page read ahead that the list does need
// fails the list, as it did when pages were read one after another.
func TestListReposFailsWithALaterPage(t *testing.T) {
	c, ctx := repoPagesServer(t, func(w http.ResponseWriter, _ *http.Request, url string, page int) {
		if page == 2 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s2>; rel="next", <%s2>; rel="last"`, url, url))
		fmt.Fprint(w, `{"repositories":[{"id":1}]}`)
	})
	var apiErr *APIError
	if repos, err := c.ListRepos(ctx, 7); !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden {
		t.Fatalf("ListRepos = %+v, %v; want page 2's 403", repos, err)
	}
}

func TestGitHubErrorPassthrough(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"Not Found"}`)
	}))
	defer srv.Close()

	c, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	c.baseURL = srv.URL

	_, err := c.MintInstallationToken(context.Background(), 1)
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("want *APIError, got %T: %v", err, err)
	}
	if apiErr.Status != http.StatusNotFound {
		t.Errorf("status = %d", apiErr.Status)
	}
}

func TestLookupRepo(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	cases := []struct {
		name       string
		token      string
		status     int
		body       string
		wantOK     bool
		wantErr    bool
		wantBranch string
	}{
		// The repository body is decoded, not discarded: its default branch is
		// what an omitted-branch create builds (w8/m76).
		{name: "granted master", token: "ghs_x", status: http.StatusOK, body: `{"full_name":"octo/app","default_branch":"master"}`, wantOK: true, wantBranch: "master"},
		{name: "anonymous trunk", status: http.StatusOK, body: `{"full_name":"octo/app","default_branch":"trunk"}`, wantOK: true, wantBranch: "trunk"},
		{name: "granted main", token: "ghs_x", status: http.StatusOK, body: `{"default_branch":"main"}`, wantOK: true, wantBranch: "main"},
		{name: "not in the grant", token: "ghs_x", status: http.StatusNotFound},
		{name: "server error", token: "ghs_x", status: http.StatusInternalServerError, wantErr: true},
		{name: "undecodable body", token: "ghs_x", status: http.StatusOK, body: `not json`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/octo/app" {
					t.Errorf("unexpected path %s", r.URL.Path)
				}
				wantAuth := ""
				if tc.token != "" {
					wantAuth = "token " + tc.token
				}
				if r.Header.Get("Authorization") != wantAuth {
					t.Errorf("Authorization = %q, want %q", r.Header.Get("Authorization"), wantAuth)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c, _ := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
			c.baseURL = srv.URL
			meta, ok, err := c.LookupRepo(context.Background(), tc.token, "octo", "app")
			if ok != tc.wantOK || (err != nil) != tc.wantErr {
				t.Fatalf("ok=%v err=%v, want ok=%v err=%v", ok, err, tc.wantOK, tc.wantErr)
			}
			if meta.DefaultBranch != tc.wantBranch {
				t.Errorf("default branch = %q, want %q", meta.DefaultBranch, tc.wantBranch)
			}
		})
	}
}

// --- w8/m36 t001/t007: Blueprint source integrity at the HTTP boundary ---

func testFileClient(t *testing.T, srv *httptest.Server) *Client {
	t.Helper()
	keyPEM, _ := testKeyPEM(t)
	c, err := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	c.baseURL = srv.URL
	return c
}

// Exactly-at-limit content is complete and accepted; limit-plus-one — even
// with a valid YAML prefix — is refused rather than truncated (t001).
func TestGetFileContentsEnforcesSizeBound(t *testing.T) {
	for _, tc := range []struct {
		name    string
		size    int
		wantErr bool
	}{
		{"exactly at limit", maxBlueprintFileBytes, false},
		{"limit plus one", maxBlueprintFileBytes + 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := []byte("services: []\n# ")
			body := append(prefix, bytes.Repeat([]byte("x"), tc.size-len(prefix))...)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(body)
			}))
			defer srv.Close()
			fc, err := testFileClient(t, srv).GetFileContents(context.Background(), "", "o", "r", "render.yaml", "main")
			if tc.wantErr {
				if !errors.Is(err, ErrFileTooLarge) {
					t.Fatalf("over-limit file: want ErrFileTooLarge, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("at-limit file: %v", err)
			}
			if len(fc.Contents) != len(body) {
				t.Fatalf("at-limit contents = %d bytes, want complete %d", len(fc.Contents), len(body))
			}
		})
	}
}

// A reader error after a valid YAML prefix stays an error — never a
// successful partial manifest (t001).
func TestGetFileContentsReadErrorIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("hijack unsupported")
			return
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		defer conn.Close()
		_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 100\r\nConnection: close\r\n\r\nservices:\n  - name: app")
		_ = buf.Flush()
	}))
	defer srv.Close()
	if _, err := testFileClient(t, srv).GetFileContents(context.Background(), "", "o", "r", "render.yaml", "main"); err == nil {
		t.Fatal("interrupted response: want error, got success with a partial manifest")
	} else if !strings.Contains(err.Error(), "github: get file") {
		t.Fatalf("interrupted response error = %q, want a github read failure", err)
	}
}

// 404, denied access, rate limits, and interrupted responses never become
// successful empty or partial content, and error output carries neither
// installation tokens nor raw upstream bodies (t001).
func TestGetFileContentsClassifiesFailures(t *testing.T) {
	const upstreamBody = "UPSTREAM-SECRET-BODY"
	const token = "INSTALLATION-TOKEN-SECRET"
	for _, tc := range []struct {
		name            string
		status          int
		body            string
		wantSub         string
		wantAPI         bool
		wantRateLimited bool
	}{
		{"not found", http.StatusNotFound, upstreamBody, "not found", true, false},
		{"unauthorized", http.StatusUnauthorized, upstreamBody, "access denied", true, false},
		{"forbidden", http.StatusForbidden, upstreamBody, "access denied", true, false},
		{"secondary rate limit 403", http.StatusForbidden, `{"message":"You have exceeded a secondary rate limit. ` + upstreamBody + `"}`, "rate limited", true, true},
		{"rate limited", http.StatusTooManyRequests, upstreamBody, "rate limited", true, true},
		{"server error", http.StatusInternalServerError, upstreamBody, "unexpected status 500", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			_, err := testFileClient(t, srv).GetFileContents(context.Background(), token, "o", "r", "render.yaml", "main")
			if err == nil {
				t.Fatalf("status %d: want error, got success", tc.status)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("status %d error = %q, want %q", tc.status, err, tc.wantSub)
			}
			var apiErr *APIError
			if tc.wantAPI && !errors.As(err, &apiErr) {
				t.Errorf("status %d error %q does not wrap *APIError", tc.status, err)
			}
			if apiErr != nil && apiErr.RateLimited != tc.wantRateLimited {
				t.Errorf("status %d RateLimited = %v, want %v", tc.status, apiErr.RateLimited, tc.wantRateLimited)
			}
			if strings.Contains(err.Error(), upstreamBody) {
				t.Errorf("status %d error leaks the upstream body: %q", tc.status, err)
			}
			if strings.Contains(err.Error(), token) {
				t.Errorf("status %d error leaks the installation token: %q", tc.status, err)
			}
		})
	}
}

// An empty or malformed branch HEAD is an actionable error, never provenance
// (t002). Both SHA-1 (40) and SHA-256 (64) lengths validate.
func TestGetRepoCommitSHAValidatesSHA(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sha     string
		wantErr bool
	}{
		{"sha1", "0123456789abcdef0123456789abcdef01234567", false},
		{"sha256", strings.Repeat("ab12", 16), false},
		{"empty", "", true},
		{"not hex", "main", true},
		{"truncated", "0123456789abcdef", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = fmt.Fprintf(w, `{"commit":{"sha":%q}}`, tc.sha)
			}))
			defer srv.Close()
			sha, err := testFileClient(t, srv).GetRepoCommitSHA(context.Background(), "", "o", "r", "main")
			if tc.wantErr {
				if err == nil {
					t.Fatal("malformed commit id: want error, got success")
				}
				return
			}
			if err != nil {
				t.Fatalf("valid commit id: %v", err)
			}
			if sha != tc.sha {
				t.Fatalf("commit = %q, want %q", sha, tc.sha)
			}
		})
	}
}

func TestNextLink(t *testing.T) {
	cases := map[string]string{
		"":                                 "",
		`<https://a/x?page=2>; rel="next"`: "https://a/x?page=2",
		`<https://a/x?page=5>; rel="last"`: "",
		`<https://a/x?page=2>; rel="next", <https://a/x?page=9>; rel="last"`: "https://a/x?page=2",
	}
	for header, want := range cases {
		if got := nextLink(header); got != want {
			t.Errorf("nextLink(%q) = %q, want %q", header, got, want)
		}
	}
}
