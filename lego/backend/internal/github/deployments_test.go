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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

// deploymentsServer answers an installation's token mint, the installation
// itself and the deployments calls with what each test sets, and keeps the
// bodies it was sent by path.
type deploymentsServer struct {
	mintStatus    int
	mintHeader    map[string]string
	installation  string
	installStatus int
	apiStatus     int
	apiBody       string
	sent          map[string]string
	asked         []string
}

func (d *deploymentsServer) client(t *testing.T) *Client {
	t.Helper()
	d.sent = map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		d.sent[r.URL.Path] = string(body)
		d.asked = append(d.asked, r.Method+" "+r.URL.RequestURI())
		switch r.URL.Path {
		case "/app/installations/7/access_tokens":
			for name, value := range d.mintHeader {
				w.Header().Set(name, value)
			}
			w.WriteHeader(d.mintStatus)
			fmt.Fprint(w, `{"token":"ghs_deployments","expires_at":"2026-12-31T13:00:00Z"}`)
		case "/app/installations/7":
			w.WriteHeader(d.installStatus)
			fmt.Fprint(w, d.installation)
		default:
			if got := r.Header.Get("Authorization"); got != "token tok" {
				t.Errorf("%s sent authorization %q", r.URL.Path, got)
			}
			w.WriteHeader(d.apiStatus)
			fmt.Fprint(w, d.apiBody)
		}
	}))
	t.Cleanup(srv.Close)
	keyPEM, _ := testKeyPEM(t)
	c, err := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex-co"})
	if err != nil {
		t.Fatal(err)
	}
	c.baseURL = srv.URL
	c.httpClient.Transport = retryTransport{base: http.DefaultTransport, wait: func(int) time.Duration { return 0 }}
	return c
}

func sameJSON(t *testing.T, got, want string) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal([]byte(got), &a); err != nil {
		t.Fatalf("body %q: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestDeploymentsTokenReachesOneRepositorysDeployments(t *testing.T) {
	server := &deploymentsServer{mintStatus: http.StatusCreated}
	c := server.client(t)
	token, err := c.MintDeploymentsToken(t.Context(), 7, "app")
	if err != nil || token != "ghs_deployments" {
		t.Fatalf("token = %q, %v", token, err)
	}
	// metadata: read comes with every installation token.
	sameJSON(t, server.sent["/app/installations/7/access_tokens"],
		`{"repositories":["app"],"permissions":{"deployments":"write","metadata":"read"}}`)
}

// GitHub answers a permission that was not granted and a repository that was
// not given with the same 422.
func TestDeploymentsTokenTellsRefusalsApart(t *testing.T) {
	const granted, withheld = `{"id":7,"permissions":{"deployments":"write"}}`, `{"id":7,"permissions":{"deployments":"read","contents":"read"}}`
	for name, tc := range map[string]struct {
		server                           deploymentsServer
		notGranted, refused, rateLimited bool
	}{
		"not granted":         {server: deploymentsServer{mintStatus: 422, installStatus: 200, installation: withheld}, notGranted: true},
		"repository gone":     {server: deploymentsServer{mintStatus: 422, installStatus: 200, installation: granted}, refused: true},
		"installation gone":   {server: deploymentsServer{mintStatus: 404}, refused: true},
		"rate limit":          {server: deploymentsServer{mintStatus: 403, mintHeader: map[string]string{"Retry-After": "90"}}, rateLimited: true},
		"GitHub failure":      {server: deploymentsServer{mintStatus: 502}},
		"cannot say which":    {server: deploymentsServer{mintStatus: 422, installStatus: 503}},
		"rate limit on which": {server: deploymentsServer{mintStatus: 422, installStatus: 429}, rateLimited: true},
	} {
		t.Run(name, func(t *testing.T) {
			token, err := tc.server.client(t).MintDeploymentsToken(t.Context(), 7, "app")
			if err == nil || token != "" {
				t.Fatalf("token = %q, %v, want an error", token, err)
			}
			var apiErr *APIError
			limited := errors.As(err, &apiErr) && apiErr.RateLimited
			if got := errors.Is(err, ErrDeploymentsNotGranted); got != tc.notGranted {
				t.Errorf("not granted = %v (%v)", got, err)
			}
			if got := RepositoryRefused(err); got != tc.refused {
				t.Errorf("refused = %v (%v)", got, err)
			}
			if limited != tc.rateLimited {
				t.Errorf("rate limited = %v (%v)", limited, err)
			}
		})
	}
}

func TestCreateDeploymentWritesRendersFields(t *testing.T) {
	server := &deploymentsServer{apiStatus: http.StatusCreated, apiBody: `{"id":42,"ref":"main","sha":"abc"}`}
	c := server.client(t)
	created, err := c.CreateDeployment(t.Context(), "tok", "acme", "shop", "main", "main - web")
	if err != nil || created.ID != 42 || created.SHA != "abc" {
		t.Fatalf("created = %+v, %v", created, err)
	}
	// An empty list turns the commit status check off; a missing one checks all.
	sameJSON(t, server.sent["/repos/acme/shop/deployments"],
		`{"ref":"main","environment":"main - web","production_environment":true,"auto_merge":false,"required_contexts":[]}`)

	server.apiBody = `{"message":"Auto-merged main into feature"}`
	if _, err := c.CreateDeployment(t.Context(), "tok", "acme", "shop", "main", "main - web"); err == nil {
		t.Error("an answer with no deployment in it is not a created one")
	}
}

func TestCreateDeploymentStatusLeavesEmptyLinksOut(t *testing.T) {
	server := &deploymentsServer{apiStatus: http.StatusCreated, apiBody: `{"id":1}`}
	c := server.client(t)
	full := DeploymentStatus{State: DeploymentSuccess, LogURL: "https://dash/web/srv/deploys/dep", EnvironmentURL: "https://web.onbex.co"}
	if err := c.CreateDeploymentStatus(t.Context(), "tok", "acme", "shop", 42, full); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, server.sent["/repos/acme/shop/deployments/42/statuses"],
		`{"state":"success","log_url":"https://dash/web/srv/deploys/dep","environment_url":"https://web.onbex.co"}`)
	if err := c.CreateDeploymentStatus(t.Context(), "tok", "acme", "shop", 42, DeploymentStatus{State: DeploymentInactive}); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, server.sent["/repos/acme/shop/deployments/42/statuses"], `{"state":"inactive"}`)

	server.apiStatus = http.StatusNotFound
	if err := c.CreateDeploymentStatus(t.Context(), "tok", "acme", "shop", 42, full); !RepositoryRefused(err) {
		t.Errorf("a repository that is gone = %v", err)
	}
	server.apiStatus = http.StatusInternalServerError
	if err := c.CreateDeploymentStatus(t.Context(), "tok", "acme", "shop", 42, full); err == nil || RepositoryRefused(err) {
		t.Errorf("a GitHub failure = %v", err)
	}
}

func TestAppDeploymentsListsThisAppsAlone(t *testing.T) {
	server := &deploymentsServer{apiStatus: http.StatusOK, apiBody: `[
		{"id":3,"ref":"main","created_at":"2026-12-31T12:00:03Z","creator":{"login":"bex-co[bot]"}},
		{"id":2,"ref":"main","created_at":"2026-12-31T12:00:02Z","creator":{"login":"render[bot]"}},
		{"id":1,"ref":"main","created_at":"2026-12-31T12:00:01Z","creator":{"login":"bex-co"}}]`}
	c := server.client(t)
	got, err := c.AppDeployments(t.Context(), "tok", "acme", "shop", "main - web & co")
	if err != nil || len(got) != 1 || got[0].ID != 3 || !got[0].CreatedAt.Equal(time.Date(2026, 12, 31, 12, 0, 3, 0, time.UTC)) {
		t.Fatalf("deployments = %+v, %v", got, err)
	}
	if want := "GET /repos/acme/shop/deployments?per_page=30&environment=main+-+web+%26+co"; server.asked[0] != want {
		t.Errorf("asked %q, want %q", server.asked[0], want)
	}
}
