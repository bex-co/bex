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

package sandboxbroker

import (
	"bufio"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

func TestMatchPath(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		// Render OpenAPI examples.
		{"/a/*", "/a/b", true},
		{"/a/*", "/a", false},
		{"/a/*", "/a/", false},
		{"/a/*", "/a/b/c", false},
		{"/a/*", "/a/b/", false},
		{"/a/**", "/a/b", true},
		{"/a/**", "/a/b/c", true},
		{"/a/**", "/a/b/c/d", true},
		{"/a/**", "/a", false},
		{"/a/**", "/a/", false},
		// Root and exact matches.
		{"/", "/", true},
		{"/", "/a", false},
		{"/*", "/a", true},
		{"/*", "/", false},
		{"/**", "/a", true},
		{"/**", "/a/b", true},
		{"/**", "/", false},
		{"/v1/items", "/v1/items", true},
		{"/v1/items", "/v1/items/", false},
		// Mid-path wildcards.
		{"/a/*/c", "/a/b/c", true},
		{"/a/*/c", "/a/c", false},
		{"/a/*/c", "/a/b/d/c", false},
		{"/a/**/z", "/a/b/z", true},
		{"/a/**/z", "/a/b/c/z", true},
		{"/a/**/z", "/a/z", false},
		// The input is a decoded path, so ? and # are ordinary characters.
		{"/a/*", "/a/b?c", true},
		{"/a/*", "/a/b?/c", false},
		{"/a/*", "/a/b#/c", false},
		{"/a/b", "/a/b?c", false},
		// Dot-segment traversal defense.
		{"/a/*", "/a/../secret", false},
		{"/a/**", "/a/../secret", false},
		{"/a/**", "/a/b/../../secret", false},
		{"/a/*", "/a/./b", true},
		{"/a/*", "/a/b/../c", true},
		{"/a/*", "/a//b", true},
	}
	for _, tc := range cases {
		got := matchCleanPath(tc.pattern, normalizeRequestPath(tc.path))
		if got != tc.want {
			t.Errorf("matchCleanPath(%q, normalizeRequestPath(%q)) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}

// TestMatchCredentialComparesWholeDecodedPath pins that a path-restricted
// credential is matched against every segment of the decoded path, and that an
// encoded character inside one segment does not by itself lose the credential.
func TestMatchCredentialComparesWholeDecodedPath(t *testing.T) {
	cases := []struct {
		pattern string
		target  string
		want    bool
	}{
		{"/v1/public/*", "/v1/public/item", true},
		{"/v1/public/*", "/v1/public/item?next=/v1/admin", true},
		{"/v1/public/*", "/v1/public/item%2Fadmin", false},
		{"/v1/public/*", "/v1/public/item%3F%2Fadmin%2Fdelete", false},
		{"/v1/public/*", "/v1/public/item%23%2Fadmin", false},
		{"/v1/public/*", "/v1/public/item%2Fadmin%2F..%3F", false},
		{"/v1/public/item", "/v1/public/item%3F%2Fadmin", false},
		{"/v1/*/read", "/v1/x/read", true},
		{"/v1/*/read", "/v1/x%2Fread%3F%2Fadmin/read", false},

		// A dot segment that carries a suffix after ?, # or ; is still one.
		{"/v1/public/**", "/v1/public/a/b", true},
		{"/v1/public/**", "/v1/public/..%3F%2Fadmin", false},
		{"/v1/public/**", "/v1/public/..%23/admin", false},
		{"/v1/public/**", "/v1/public/..;/admin", false},
		{"/v1/public/**", "/v1/public/..%3Bx=1/admin", false},
		{"/v1/public/**", "/v1/public/.;/admin", false},
		{"/v1/public/**", "/v1/public/a%2F%2E%2E%3B%2Fadmin", false},
		{"/v1/public/**", "/v1/public/..a;b/...;/.well-known", true},

		// Encoded characters real APIs need inside a covered path.
		{"/api/v4/projects/**", "/api/v4/projects/group%2Fproj/issues", true},
		{"/**", "/@scope%2Fname", true},
		{"/repos/**", "/repos/o/r/git/ref/heads%2Ffeature%23123", true},
		{"/files/*", "/files/C%23.md", true},
		{"/files/*", "/files/what%3F.txt", true},
	}
	m := &mitmConn{b: &Broker{Logf: t.Logf}, connectHost: "api.example.com"}
	for _, tc := range cases {
		req, err := http.ReadRequest(bufio.NewReader(strings.NewReader("GET " + tc.target + " HTTP/1.1\r\nHost: api.example.com\r\n\r\n")))
		if err != nil {
			t.Fatalf("parse request for %q: %v", tc.target, err)
		}
		creds := []sandbox.BrokerCredential{{ID: "restricted", Domain: "api.example.com", Paths: []string{tc.pattern}}}
		if got := m.matchCredential(creds, req) != nil; got != tc.want {
			t.Errorf("credential for %q matches request %q = %v, want %v", tc.pattern, tc.target, got, tc.want)
		}
	}
}

func TestMatchCredentialAndNonCombination(t *testing.T) {
	creds := []sandbox.BrokerCredential{
		{
			ID:      "cred-z",
			Domain:  "api.example.com",
			Methods: []string{"POST"},
			Paths:   []string{"/v1/**"},
			Value:   "secret-z",
		},
		{
			ID:      "cred-a",
			Domain:  "api.example.com",
			Methods: []string{"GET", "POST"},
			Paths:   []string{"/v1/*"},
			Value:   "secret-a",
		},
		{
			ID:      "cred-any",
			Domain:  "other.example.com",
			Methods: nil,
			Paths:   nil,
			Value:   "secret-any",
		},
	}

	// Overlapping POST /v1/users matches both cred-a and cred-z; cred-a wins deterministically.
	winner, overlap := matchCredentialPaths(creds, "API.Example.COM.", "post", "/v1/users", "")
	if winner == nil || winner.ID != "cred-a" || !overlap {
		t.Fatalf("overlap match = (%v, %v), want (cred-a, true)", winner, overlap)
	}

	// Single match: POST /v1/users/42 matches only cred-z.
	winner, overlap = matchCredentialPaths(creds, "api.example.com", "POST", "/v1/users/42", "")
	if winner == nil || winner.ID != "cred-z" || overlap {
		t.Fatalf("single match = (%v, %v), want (cred-z, false)", winner, overlap)
	}

	// Non-matching method: DELETE /v1/users matches none.
	winner, overlap = matchCredentialPaths(creds, "api.example.com", "DELETE", "/v1/users", "")
	if winner != nil || overlap {
		t.Fatalf("method mismatch = (%v, %v), want (nil, false)", winner, overlap)
	}

	// Non-matching path: GET /v1 matches neither /v1/* nor /v1/**.
	winner, overlap = matchCredentialPaths(creds, "api.example.com", "GET", "/v1", "")
	if winner != nil || overlap {
		t.Fatalf("path mismatch = (%v, %v), want (nil, false)", winner, overlap)
	}

	// Empty methods and empty paths match any method/path on matching domain.
	winner, overlap = matchCredentialPaths(creds, "other.example.com", "PATCH", "/anything/at/all", "")
	if winner == nil || winner.ID != "cred-any" || overlap {
		t.Fatalf("wildcard method/path = (%v, %v), want (cred-any, false)", winner, overlap)
	}
}

// Render: "If multiple enabled credentials match a request, Render currently
// applies whichever matching credential was created earliest"
// (render.com/docs/sandboxes-brokered-credentials, read 2026-12-10).
func TestMatchCredentialEarliestCreatedWins(t *testing.T) {
	first := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	creds := []sandbox.BrokerCredential{
		// Created a minute after cred-z, with the smaller id.
		{ID: "cred-a", Domain: "httpbin.org", Value: "later", CreatedAt: first.Add(time.Minute)},
		{ID: "cred-z", Domain: "httpbin.org", Value: "earlier", CreatedAt: first},
		// Created at the same instant as cred-z: the id breaks the tie.
		{ID: "cred-y", Domain: "httpbin.org", Methods: []string{"POST"}, Value: "tie", CreatedAt: first},
	}

	winner, overlap := matchCredentialPaths(creds, "httpbin.org", "GET", "/headers", "")
	if winner == nil || winner.ID != "cred-z" || !overlap {
		t.Fatalf("GET = (%v, %v), want (cred-z, true): the earliest-created match", winner, overlap)
	}
	winner, overlap = matchCredentialPaths(creds, "httpbin.org", "POST", "/post", "")
	if winner == nil || winner.ID != "cred-y" || !overlap {
		t.Fatalf("POST = (%v, %v), want (cred-y, true): equal creation times fall back to the id", winner, overlap)
	}
	// The caller's slice keeps its order.
	if creds[0].ID != "cred-a" || creds[1].ID != "cred-z" || creds[2].ID != "cred-y" {
		t.Fatalf("matchCredentialPaths reordered its input: %v", creds)
	}
}

func TestAllowsDestination(t *testing.T) {
	allowList := sandbox.NetworkPolicy{
		Default: sandbox.NetworkPolicyAllowList,
		Rules: []sandbox.NetworkPolicyRule{
			{Domain: "api.example.com", Protocol: sandbox.NetworkPolicyProtocolHTTPS},
			{Domain: "*.sub.example.org", Protocol: sandbox.NetworkPolicyProtocolHTTPS},
		},
	}
	cases := []struct {
		policy sandbox.NetworkPolicy
		host   string
		want   bool
	}{
		{sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyDenyAll}, "api.example.com", false},
		{sandbox.NetworkPolicy{}, "api.example.com", false},
		{sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}, "anything.example.com", true},
		{allowList, "api.example.com", true},
		{allowList, "API.EXAMPLE.COM.", true},
		{allowList, "other.example.com", false},
		{allowList, "example.com", false},
		{allowList, "a.sub.example.org", true},
		{allowList, "sub.example.org", false},     // wildcard does not match apex
		{allowList, "a.b.sub.example.org", false}, // single leftmost label only
	}
	for _, tc := range cases {
		if got := AllowsDestination(tc.policy, tc.host); got != tc.want {
			t.Errorf("AllowsDestination(%q, %q) = %v, want %v", tc.policy.Default, tc.host, got, tc.want)
		}
	}
}

func TestInjectAllModesAndDefenseInDepth(t *testing.T) {
	t.Run("header replaces spoofed caller header and supports 1-5 templates", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "https://api.example.com/v1/x", nil)
		req.Header.Add("Authorization", "Bearer spoofed-1")
		req.Header.Add("Authorization", "Bearer spoofed-2")
		req.Header.Set("X-Keep", "yes")
		cred := sandbox.BrokerCredential{
			ID: "h1", Domain: "api.example.com", Value: "tok-123",
			Injection: sandbox.GroupCredentialInjection{
				Type:     sandbox.CredentialInjectionHeader,
				Name:     "Authorization",
				Template: "Bearer ${SECRET}:${SECRET}:${SECRET}:${SECRET}:${SECRET}",
			},
		}
		if err := Inject(req, cred); err != nil {
			t.Fatalf("Inject header: %v", err)
		}
		vals := req.Header.Values("Authorization")
		want := "Bearer tok-123:tok-123:tok-123:tok-123:tok-123"
		if len(vals) != 1 || vals[0] != want {
			t.Fatalf("Authorization = %v, want [%q]", vals, want)
		}
		if req.Header.Get("X-Keep") != "yes" {
			t.Fatal("unrelated header dropped")
		}
	})

	t.Run("header omits template uses raw secret", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "https://api.example.com/v1/x", nil)
		cred := sandbox.BrokerCredential{
			ID: "h2", Domain: "api.example.com", Value: "raw-key",
			Injection: sandbox.GroupCredentialInjection{Type: sandbox.CredentialInjectionHeader, Name: "X-Api-Key"},
		}
		if err := Inject(req, cred); err != nil {
			t.Fatalf("Inject raw header: %v", err)
		}
		if req.Header.Get("X-Api-Key") != "raw-key" {
			t.Fatalf("X-Api-Key = %q, want raw-key", req.Header.Get("X-Api-Key"))
		}
	})

	t.Run("basic replaces caller Authorization", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, "https://api.example.com/v1/x", nil)
		req.Header.Set("Authorization", "Basic c3Bvb2Y6c3Bvb2Y=")
		cred := sandbox.BrokerCredential{
			ID: "b1", Domain: "api.example.com", Value: "pw-secret",
			Injection: sandbox.GroupCredentialInjection{
				Type:     sandbox.CredentialInjectionBasic,
				Template: "svc-user:${SECRET}",
			},
		}
		if err := Inject(req, cred); err != nil {
			t.Fatalf("Inject basic: %v", err)
		}
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte("svc-user:pw-secret"))
		if req.Header.Get("Authorization") != want {
			t.Fatalf("Authorization = %q, want %q", req.Header.Get("Authorization"), want)
		}
	})

	t.Run("cookie replaces matching cookie and preserves unrelated cookies", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "https://api.example.com/v1/x", nil)
		req.Header.Add("Cookie", "theme=dark; session=spoofed; lang=en")
		req.Header.Add("Cookie", "session=spoofed2; keep=1")
		cred := sandbox.BrokerCredential{
			ID: "c1", Domain: "api.example.com", Value: "real-sess",
			Injection: sandbox.GroupCredentialInjection{
				Type:     sandbox.CredentialInjectionCookie,
				Name:     "session",
				Template: "v2-${SECRET}",
			},
		}
		if err := Inject(req, cred); err != nil {
			t.Fatalf("Inject cookie: %v", err)
		}
		got := req.Header.Get("Cookie")
		if got != "theme=dark; lang=en; keep=1; session=v2-real-sess" {
			t.Fatalf("Cookie = %q", got)
		}
	})

	t.Run("query replaces caller param and preserves unrelated params", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "https://api.example.com/v1/x?foo=bar&api_key=spoofed&api_key=spoofed2&z=1", nil)
		cred := sandbox.BrokerCredential{
			ID: "q1", Domain: "api.example.com", Value: "q-secret&more=1",
			Injection: sandbox.GroupCredentialInjection{
				Type: sandbox.CredentialInjectionQuery,
				Name: "api_key",
			},
		}
		if err := Inject(req, cred); err != nil {
			t.Fatalf("Inject query: %v", err)
		}
		q := req.URL.Query()
		if q.Get("foo") != "bar" || q.Get("z") != "1" {
			t.Fatalf("unrelated query params corrupted: %v", q)
		}
		if vals := q["api_key"]; len(vals) != 1 || vals[0] != "q-secret&more=1" {
			t.Fatalf("api_key = %v, want [q-secret&more=1]", vals)
		}
	})

	t.Run("empty secret renders the template with nothing in its place", func(t *testing.T) {
		// Render "replaces each occurrence with the secret value", and an empty
		// value is allowed (w6/253).
		empty := func(typ, name, tmpl string) sandbox.BrokerCredential {
			return sandbox.BrokerCredential{
				ID: "e", Domain: "api.example.com",
				Injection: sandbox.GroupCredentialInjection{Type: typ, Name: name, Template: tmpl},
			}
		}
		req, _ := http.NewRequest(http.MethodGet, "https://api.example.com/v1/x?api_key=spoofed&keep=1", nil)
		req.Header.Set("X-Api-Key", "spoofed")
		req.Header.Set("Cookie", "sid=spoofed; theme=dark")
		for _, cred := range []sandbox.BrokerCredential{
			empty(sandbox.CredentialInjectionHeader, "X-Api-Key", ""),
			empty(sandbox.CredentialInjectionHeader, "Authorization", "Bearer ${SECRET}"),
			empty(sandbox.CredentialInjectionCookie, "sid", ""),
			empty(sandbox.CredentialInjectionQuery, "api_key", ""),
		} {
			if err := Inject(req, cred); err != nil {
				t.Fatalf("Inject %s %s with an empty value: %v", cred.Injection.Type, cred.Injection.Name, err)
			}
		}
		if vals := req.Header.Values("X-Api-Key"); len(vals) != 1 || vals[0] != "" {
			t.Fatalf("X-Api-Key = %q, want one empty value", vals)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer " {
			t.Fatalf("Authorization = %q, want %q", got, "Bearer ")
		}
		if got := req.Header.Get("Cookie"); got != "theme=dark; sid=" {
			t.Fatalf("Cookie = %q, want %q", got, "theme=dark; sid=")
		}
		if q := req.URL.Query(); len(q["api_key"]) != 1 || q.Get("api_key") != "" || q.Get("keep") != "1" {
			t.Fatalf("query = %q, want api_key empty and keep=1", req.URL.RawQuery)
		}

		// Basic still needs username:password after the template.
		for _, tmpl := range []string{"", "svc:${SECRET}"} {
			if err := Inject(req, empty(sandbox.CredentialInjectionBasic, "", tmpl)); err == nil {
				t.Errorf("basic with template %q and an empty value injected, want refused", tmpl)
			}
		}
	})

	t.Run("defense in depth rejects forbidden headers and never leaks secret in error", func(t *testing.T) {
		secret := "ultra-secret-value-xyz"
		for _, forbidden := range []string{"Host", "Connection", "Proxy-Authorization", "Transfer-Encoding", "Content-Length", "X-Forwarded-For", "Forwarded"} {
			req, _ := http.NewRequest(http.MethodGet, "https://api.example.com/v1/x", nil)
			cred := sandbox.BrokerCredential{
				ID: "bad", Domain: "api.example.com", Value: secret,
				Injection: sandbox.GroupCredentialInjection{Type: sandbox.CredentialInjectionHeader, Name: forbidden},
			}
			err := Inject(req, cred)
			if err == nil {
				t.Errorf("expected forbidden header %q to be rejected", forbidden)
				continue
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("error for %q leaked secret value", forbidden)
			}
		}
	})

	// w8-routine/m970 t005: query injection sets only its own pair and leaves
	// the rest of the raw query as the sandbox sent it.
	t.Run("query keeps every other pair byte for byte", func(t *testing.T) {
		for _, tc := range []struct{ name, raw, want string }{
			{
				"sweep query: order, %20, bare flag and comma kept; sandbox's own api_key replaced",
				"z=1&a=hello%20world&flag&list=1,2&api_key=mine",
				"z=1&a=hello%20world&flag&list=1,2&api_key=val+ue%26x",
			},
			{"semicolon kept, pair appended", "a=1;b=2", "a=1;b=2&api_key=val+ue%26x"},
			{"bad escape kept, pair appended", "a=%zz", "a=%zz&api_key=val+ue%26x"},
			{"empty query gains only the pair", "", "api_key=val+ue%26x"},
			{
				"first encoded spelling replaced in place, later ones dropped",
				"x=1&api%5Fkey=one&y=2&api_key=two&z=",
				"x=1&api_key=val+ue%26x&y=2&z=",
			},
			{"a name that does not decode is not ours", "api_key%zz=1&q", "api_key%zz=1&q&api_key=val+ue%26x"},
			{"empty pairs kept", "a=1&&b=2&", "a=1&&b=2&&api_key=val+ue%26x"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				req, _ := http.NewRequest(http.MethodGet, "https://api.example.com/v1/x", nil)
				req.URL.RawQuery = tc.raw
				cred := sandbox.BrokerCredential{
					ID: "q", Domain: "api.example.com", Value: "val ue&x",
					Injection: sandbox.GroupCredentialInjection{Type: sandbox.CredentialInjectionQuery, Name: "api_key"},
				}
				if err := Inject(req, cred); err != nil {
					t.Fatalf("Inject: %v", err)
				}
				if req.URL.RawQuery != tc.want {
					t.Fatalf("RawQuery = %q, want %q", req.URL.RawQuery, tc.want)
				}
			})
		}
	})
}
