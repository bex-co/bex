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

package apps

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/100: normalizeHealthCheckPath accepts only empty (TCP probe) or
// a valid HTTP origin-form request target rooted at "/", refusing control
// characters, whitespace, invalid percent-escapes, fragments, scheme-relative
// URLs, and oversized paths.
func TestNormalizeHealthCheckPathValidation(t *testing.T) {
	t.Run("accepts valid paths", func(t *testing.T) {
		for _, tc := range []struct {
			in   string
			want string
		}{
			{"", ""},
			{"   ", ""},
			{"/", "/"},
			{"/healthz", "/healthz"},
			{" /healthz ", "/healthz"},
			{"/api/v1/health?check=db", "/api/v1/health?check=db"},
			{"/hc?echo_code=302&echo_header=Location:/x", "/hc?echo_code=302&echo_header=Location:/x"},
			{"/health%20check?msg=ok%21&a=1+2", "/health%20check?msg=ok%21&a=1+2"},
			{"/" + strings.Repeat("a", maxHealthCheckPathLen-1), "/" + strings.Repeat("a", maxHealthCheckPathLen-1)},
		} {
			got, err := normalizeHealthCheckPath(tc.in)
			if err != nil {
				t.Errorf("normalizeHealthCheckPath(%q) unexpected error: %v", tc.in, err)
				continue
			}
			if got != tc.want {
				t.Errorf("normalizeHealthCheckPath(%q) = %q, want %q", tc.in, got, tc.want)
			}
		}
	})

	t.Run("rejects malformed paths", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			in   string
			want string
		}{
			{"missing leading slash", "healthz", "healthCheckPath must start with /"},
			{"absolute URL", "http://evil.com/health", "healthCheckPath must start with /"},
			{"invalid percent escape in path", "/health%ZZ", "healthCheckPath must "},
			{"truncated percent escape", "/health%2", "healthCheckPath must "},
			{"invalid percent escape in query", "/health?q=%ZZ", "healthCheckPath must "},
			{"CRLF header injection", "/health\r\nBad: 1", "healthCheckPath must "},
			{"trailing CRLF", "/health\r\n", "healthCheckPath must "},
			{"NUL byte", "/health\x00", "healthCheckPath must "},
			{"DEL byte", "/health\x7f", "healthCheckPath must "},
			{"tab character", "/health\tcheck", "healthCheckPath must "},
			{"internal space", "/health with space", "healthCheckPath must "},
			{"unicode whitespace", "/health\u00a0check", "healthCheckPath must "},
			{"scheme-relative URL", "//evil.com/health", "healthCheckPath must "},
			{"bare double slash", "//", "healthCheckPath must "},
			{"fragment", "/health#frag", "healthCheckPath must "},
			{"over length cap", "/" + strings.Repeat("a", maxHealthCheckPathLen), "healthCheckPath must "},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got, err := normalizeHealthCheckPath(tc.in)
				if !errors.Is(err, core.ErrBadRequest) {
					t.Fatalf("normalizeHealthCheckPath(%q) = (%q, %v), want ErrBadRequest", tc.in, got, err)
				}
				if !strings.Contains(err.Error(), tc.want) {
					t.Errorf("error = %q, want substring %q", err.Error(), tc.want)
				}
			})
		}
	})
}

// w34-routine/100: malformed healthCheckPath values are refused with 400 across
// REST, GraphQL, MCP, and Blueprint validation without persisting any mutation.
func TestMalformedHealthCheckPathRejectedAcrossSurfaces(t *testing.T) {
	web := sampleApp("web")
	web.Spec.Type = appv1alpha1.TypeWebService
	web.Spec.Tier = "free"
	web.Spec.HealthCheckPath = "/healthz"

	svc, cl := newService(nil, web)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rest := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}

	schema := mustSchema(t, svc)

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(context.Background(), serverT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	badPaths := []string{
		"/health%ZZ",
		"/health\r\nBad: 1",
		"/health with space",
		"//evil.com/health",
		"/health#frag",
		"/health?q=%ZZ",
	}

	for _, bad := range badPaths {
		t.Run(bad, func(t *testing.T) {
			encoded, err := json.Marshal(bad)
			if err != nil {
				t.Fatal(err)
			}

			// REST POST /v1/services (create)
			createBody := `{"name":"new-web","type":"web_service","image":{"imagePath":"nginx:1"},"serviceDetails":{"healthCheckPath":` + string(encoded) + `}}`
			if rec := rest("POST", "/v1/services", createBody); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "healthCheckPath must ") {
				t.Errorf("REST POST create(%q) = %d %s", bad, rec.Code, rec.Body)
			}

			// REST PATCH /v1/services/{id}
			patchBody := `{"serviceDetails":{"healthCheckPath":` + string(encoded) + `}}`
			if rec := rest("PATCH", "/v1/services/web", patchBody); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "healthCheckPath must ") {
				t.Errorf("REST PATCH(%q) = %d %s", bad, rec.Code, rec.Body)
			}

			// GraphQL createService
			gqlCreate := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       context.Background(),
				RequestString: `mutation($p: String!) { createService(name: "new-web", type: "web_service", image: "nginx:1", healthCheckPath: $p) { id } }`,
				VariableValues: map[string]any{
					"p": bad,
				},
			})
			if len(gqlCreate.Errors) != 1 || !strings.Contains(gqlCreate.Errors[0].Message, "healthCheckPath must ") {
				t.Errorf("GraphQL createService(%q) errors = %v", bad, gqlCreate.Errors)
			}

			// GraphQL setHealthCheckPath
			gqlSet := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       context.Background(),
				RequestString: `mutation($p: String!) { setHealthCheckPath(id: "web", path: $p) { id healthCheckPath } }`,
				VariableValues: map[string]any{
					"p": bad,
				},
			})
			if len(gqlSet.Errors) != 1 || !strings.Contains(gqlSet.Errors[0].Message, "healthCheckPath must ") {
				t.Errorf("GraphQL setHealthCheckPath(%q) errors = %v", bad, gqlSet.Errors)
			}

			// MCP create_web_service
			res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
				Name: "create_web_service",
				Arguments: map[string]any{
					"name":            "new-web",
					"image":           "nginx:1",
					"runtime":         "image",
					"buildCommand":    "",
					"startCommand":    "",
					"healthCheckPath": bad,
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			body, _ := json.Marshal(res.Content)
			if !res.IsError || !strings.Contains(string(body), "healthCheckPath must ") {
				t.Errorf("MCP create_web_service(%q) = %s", bad, body)
			}

			// MCP update_service
			res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
				Name: "update_service",
				Arguments: map[string]any{
					"serviceId":       "web",
					"healthCheckPath": bad,
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			body, _ = json.Marshal(res.Content)
			if !res.IsError || !strings.Contains(string(body), "healthCheckPath must ") {
				t.Errorf("MCP update_service(%q) = %s", bad, body)
			}

			// Blueprint validation (used by MCP validate_bex_yml, REST POST /v1/blueprints/validate, GraphQL validateBlueprint)
			manifest := "services:\n  - type: web\n    name: bp-web\n    runtime: image\n    image:\n      url: nginx:1\n    healthCheckPath: " + string(encoded) + "\n"
			v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
			if err != nil {
				t.Fatalf("ValidateBlueprint(%q) err: %v", bad, err)
			}
			if v.Valid || len(v.Errors) == 0 {
				t.Errorf("ValidateBlueprint(%q) = %+v, want invalid", bad, v)
			} else {
				found := false
				for _, e := range v.Errors {
					if strings.Contains(e.Error, "healthCheckPath must ") {
						found = true
						if e.Path == nil || !strings.HasSuffix(*e.Path, ".healthCheckPath") {
							t.Errorf("ValidateBlueprint(%q) error path = %v, want *.healthCheckPath", bad, e.Path)
						}
					}
				}
				if !found {
					t.Errorf("ValidateBlueprint(%q) errors = %+v, want a healthCheckPath error", bad, v.Errors)
				}
			}
		})
	}

	// Confirm the existing service kept its valid path and no new service was created.
	var apps appv1alpha1.AppList
	if err := cl.List(context.Background(), &apps); err != nil {
		t.Fatal(err)
	}
	if len(apps.Items) != 1 || apps.Items[0].Spec.HealthCheckPath != "/healthz" {
		t.Fatalf("refused writes mutated cluster state: %+v", apps.Items)
	}

	// Valid paths and clearing to TCP ("") still work across surfaces.
	if rec := rest("PATCH", "/v1/services/web", `{"serviceDetails":{"healthCheckPath":"/api/v1/health?check=db"}}`); rec.Code != http.StatusOK {
		t.Fatalf("REST valid PATCH = %d %s", rec.Code, rec.Body)
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "/api/v1/health?check=db" {
		t.Fatalf("stored path = %q, want /api/v1/health?check=db", got)
	}
	if rec := rest("PATCH", "/v1/services/web", `{"serviceDetails":{"healthCheckPath":""}}`); rec.Code != http.StatusOK {
		t.Fatalf("REST clear PATCH = %d %s", rec.Code, rec.Body)
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "" {
		t.Fatalf("stored path after clear = %q, want empty", got)
	}
}
