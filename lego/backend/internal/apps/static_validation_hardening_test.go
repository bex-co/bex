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
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w34-routine/105: static-site route and header validators must reject
// non-canonical IPv4 rewrite destinations (including hex-prefixed final labels
// such as 127.0x1 / 0x7f.0x0.0x0.0x1), malformed redirect hostnames (dot-only,
// empty labels, leading/trailing hyphens or dots, non-canonical IPv4), and
// ASCII control characters in route sources and header paths.
func TestStaticRuleValidationHardeningUnits(t *testing.T) {
	t.Run("rewrite rejects non-canonical IPv4 forms and keeps public domains and canonical public IPs", func(t *testing.T) {
		badRewrites := []string{
			"http://127.1/health",
			"http://0177.0.0.1/health",
			"http://0x7f.0.0.1/health",
			"http://0x7f.0x0.0x0.0x1/health",
			"http://127.0x1/health",
			"http://0x7f.0x1/health",
			"http://0177.0.0.0x1/health",
			"http://0x7f.0x/health",
			"http://2130706433/health",
			"http://0x7f000001/health",
			"http://[::1]/health",
			"http://[::ffff:127.0.0.1]/health",
			"http://[fe80::1%25eth0]/health",
		}
		for _, dest := range badRewrites {
			if err := validatePublicRewriteHost(0, dest); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("validatePublicRewriteHost(%q) = %v, want ErrBadRequest", dest, err)
			}
			if err := validateRoutes([]StaticRouteView{{Type: "rewrite", Source: "/api/*", Destination: dest}}); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("validateRoutes rewrite %q = %v, want ErrBadRequest", dest, err)
			}
		}

		goodRewrites := []string{
			"https://api.example.com/v1",
			"http://api.example.com:8080/v1/*",
			"https://123.example.com/v1",
			"https://0x.example.com/v1",
			"http://203.0.114.7/v1",
			"https://[2606:4700::1111]/v1",
			"https://[2606:4700::1111]:8443/v1/*",
		}
		for _, dest := range goodRewrites {
			if err := validateRoutes([]StaticRouteView{{Type: "rewrite", Source: "/api/*", Destination: dest}}); err != nil {
				t.Errorf("valid rewrite %q refused: %v", dest, err)
			}
		}
	})

	t.Run("external redirect rejects malformed DNS hosts and non-canonical IPv4 while keeping valid hosts and canonical IPs", func(t *testing.T) {
		badRedirects := []string{
			"https://../target",
			"https://./target",
			"https://-/x",
			"https://a..b/x",
			"https://.example.com/x",
			"https://example.com./x",
			"https://example.com../x",
			"https://-example.com/x",
			"https://example-.com/x",
			"https://a.-b.com/x",
			"https://a.b-.com/x",
			"https://" + strings.Repeat("a", 64) + ".example.com/x",
			"https://[example.com]/x",
			"https://[127.0.0.1]/x",
			"https://[fe80::1%25eth0]/x",
			"http://127.1/health",
			"http://0177.0.0.1/",
			"http://0x7f.0.0.1/",
			"http://0x7f.0x0.0x0.0x1/",
			"http://127.0x1/",
			"http://2130706433/",
			"http://0x7f000001/",
		}
		for _, dest := range badRedirects {
			if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/old", Destination: dest}}); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("validateRoutes redirect %q = %v, want ErrBadRequest", dest, err)
			}
		}

		goodRedirects := []string{
			"https://example.com/target",
			"HTTPS://Example.org/x",
			"https://123.example.com/x",
			"https://xn--bcher-kva.example/x",
			"http://localhost:3000/callback",
			"http://127.0.0.1/callback",
			"https://203.0.114.7/x",
			"https://[2606:4700::1111]/x",
			"https://[2606:4700::1111]:8443/x",
		}
		for _, dest := range goodRedirects {
			if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/old", Destination: dest}}); err != nil {
				t.Errorf("valid redirect %q refused: %v", dest, err)
			}
		}
	})

	t.Run("route source, route destination, and header path reject ASCII control characters", func(t *testing.T) {
		badPaths := []string{
			"/a\r\nb",
			"/a\nb",
			"/a\rb",
			"/a\x00b",
			"/a\x7fb",
			"/a\tb",
			"/a\r\n",
			"\r\n/a",
			"/a\x00",
		}
		for _, p := range badPaths {
			if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: p, Destination: "/ok"}}); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("validateRoutes source %q = %v, want ErrBadRequest", p, err)
			}
			if err := validateHeaders([]StaticHeaderView{{Path: p, Name: "X-Test", Value: "ok"}}); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("validateHeaders path %q = %v, want ErrBadRequest", p, err)
			}
		}

		for _, dest := range []string{"/ok\r\n", "\r\n/ok", "https://example.com/ok\r\n", "\thttps://example.com/ok"} {
			if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/old", Destination: dest}}); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("validateRoutes destination %q = %v, want ErrBadRequest", dest, err)
			}
		}

		// Surrounding ASCII spaces (0x20) continue to trim and pass.
		if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: " /qa/* ", Destination: " /ok "}}); err != nil {
			t.Errorf("space-padded route refused: %v", err)
		}
		if err := validateHeaders([]StaticHeaderView{{Path: " /* ", Name: "X-Test", Value: "ok"}}); err != nil {
			t.Errorf("space-padded header path refused: %v", err)
		}
	})
}

func TestStaticRuleValidationHardeningAcrossSurfaces(t *testing.T) {
	type routeCase struct {
		name  string
		route StaticRouteView
	}
	badRoutes := []routeCase{
		{name: "shorthand loopback rewrite", route: StaticRouteView{Type: "rewrite", Source: "/api/*", Destination: "http://127.1/health"}},
		{name: "octal loopback rewrite", route: StaticRouteView{Type: "rewrite", Source: "/api/*", Destination: "http://0177.0.0.1/health"}},
		{name: "hex loopback rewrite", route: StaticRouteView{Type: "rewrite", Source: "/api/*", Destination: "http://0x7f.0.0.1/health"}},
		{name: "hex final label rewrite", route: StaticRouteView{Type: "rewrite", Source: "/api/*", Destination: "http://127.0x1/health"}},
		{name: "integer loopback rewrite", route: StaticRouteView{Type: "rewrite", Source: "/api/*", Destination: "http://2130706433/health"}},
		{name: "dot-only redirect host", route: StaticRouteView{Type: "redirect", Source: "/old", Destination: "https://../target"}},
		{name: "hyphen redirect host", route: StaticRouteView{Type: "redirect", Source: "/old", Destination: "https://-/x"}},
		{name: "empty-label redirect host", route: StaticRouteView{Type: "redirect", Source: "/old", Destination: "https://a..b/x"}},
		{name: "CRLF in route source", route: StaticRouteView{Type: "redirect", Source: "/a\r\nb", Destination: "/ok"}},
		{name: "NUL in route source", route: StaticRouteView{Type: "redirect", Source: "/a\x00b", Destination: "/ok"}},
	}

	type headerCase struct {
		name   string
		header StaticHeaderView
	}
	badHeaders := []headerCase{
		{name: "CRLF in header path", header: StaticHeaderView{Path: "/a\r\nb", Name: "X-Test", Value: "ok"}},
		{name: "LF in header path", header: StaticHeaderView{Path: "/a\nb", Name: "X-Test", Value: "ok"}},
		{name: "NUL in header path", header: StaticHeaderView{Path: "/a\x00b", Name: "X-Test", Value: "ok"}},
	}

	newHarness := func(t *testing.T) (*Service, http.Handler, graphql.Schema, *mcp.ClientSession, func()) {
		t.Helper()
		svc, _ := newService(nil, sampleStaticApp("site"))
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		schema := blueprintSchema(t, svc)

		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		ctx := context.Background()
		serverT, clientT := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(ctx, serverT, nil); err != nil {
			t.Fatalf("mcp server connect: %v", err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
		if err != nil {
			t.Fatalf("mcp client connect: %v", err)
		}
		return svc, validated(t, mux), schema, cs, func() { _ = cs.Close() }
	}

	for _, tc := range badRoutes {
		t.Run("route/"+tc.name, func(t *testing.T) {
			svc, restHandler, schema, cs, cleanup := newHarness(t)
			defer cleanup()
			ctx := context.Background()

			// 1. REST POST /v1/services?dryRun=true
			createBody, _ := json.Marshal(map[string]any{
				"type": "static_site",
				"name": "qa-ss-dryrun",
				"repo": "https://github.com/acme/site",
				"serviceDetails": map[string]any{
					"publishPath": "dist",
					"routes":      []StaticRouteView{tc.route},
				},
			})
			rec := httptest.NewRecorder()
			restHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services?dryRun=true", strings.NewReader(string(createBody))))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("REST POST /v1/services?dryRun=true: status=%d body=%s, want 400", rec.Code, rec.Body.String())
			}

			// 2. REST PUT & POST /v1/services/{id}/routes
			putBody, _ := json.Marshal([]StaticRouteView{tc.route})
			rec = httptest.NewRecorder()
			restHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/v1/services/site/routes", strings.NewReader(string(putBody))))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("REST PUT /routes: status=%d body=%s, want 400", rec.Code, rec.Body.String())
			}
			postBody, _ := json.Marshal(tc.route)
			rec = httptest.NewRecorder()
			restHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/site/routes", strings.NewReader(string(postBody))))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("REST POST /routes: status=%d body=%s, want 400", rec.Code, rec.Body.String())
			}

			// 3. MCP create_static_site (dryRun: true) & update_static_routes
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name: "create_static_site",
				Arguments: map[string]any{
					"name":        "qa-ss-dryrun",
					"repo":        "https://github.com/acme/site",
					"publishPath": "dist",
					"dryRun":      true,
					"routes":      []map[string]any{{"type": tc.route.Type, "source": tc.route.Source, "destination": tc.route.Destination}},
				},
			})
			if err == nil && !res.IsError {
				t.Errorf("MCP create_static_site (dryRun): expected error, got %+v", res.StructuredContent)
			}
			res, err = cs.CallTool(ctx, &mcp.CallToolParams{
				Name: "update_static_routes",
				Arguments: map[string]any{
					"serviceId": "site",
					"routes":    []map[string]any{{"type": tc.route.Type, "source": tc.route.Source, "destination": tc.route.Destination}},
				},
			})
			if err == nil && !res.IsError {
				t.Errorf("MCP update_static_routes: expected error, got %+v", res.StructuredContent)
			}

			// 4. GraphQL setStaticRoutes & validateBlueprint + MCP validate_bex_yml
			gqlRes := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       ctx,
				RequestString: `mutation($routes:[StaticRouteInput]) { setStaticRoutes(id:"site",routes:$routes) { id } }`,
				VariableValues: map[string]any{
					"routes": []any{map[string]any{"type": tc.route.Type, "source": tc.route.Source, "destination": tc.route.Destination}},
				},
			})
			if len(gqlRes.Errors) == 0 {
				t.Errorf("GraphQL setStaticRoutes: expected error, got data=%v", gqlRes.Data)
			}

			manifest := fmt.Sprintf("services:\n  - type: web\n    name: qa-ss-bp\n    runtime: static\n    staticPublishPath: dist\n    routes:\n      - type: %q\n        source: %q\n        destination: %q\n",
				tc.route.Type, tc.route.Source, tc.route.Destination)
			v, err := svc.ValidateBlueprint(ctx, "", manifest, "")
			if err != nil {
				t.Fatalf("ValidateBlueprint: %v", err)
			}
			if v.Valid {
				t.Errorf("ValidateBlueprint accepted invalid route %+v", tc.route)
			}
			gqlBP := graphql.Do(graphql.Params{
				Schema:         schema,
				Context:        ctx,
				RequestString:  `query($y:String!) { validateBlueprint(bexYaml:$y) { valid errors } }`,
				VariableValues: map[string]any{"y": manifest},
			})
			if len(gqlBP.Errors) > 0 {
				t.Fatalf("GraphQL validateBlueprint errors: %v", gqlBP.Errors)
			}
			bpData := gqlBP.Data.(map[string]any)["validateBlueprint"].(map[string]any)
			if bpData["valid"] != false {
				t.Errorf("GraphQL validateBlueprint valid=%v, want false", bpData["valid"])
			}
			mcpBPRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name:      "validate_bex_yml",
				Arguments: map[string]any{"bexYaml": manifest},
			})
			if err != nil {
				t.Fatalf("MCP validate_bex_yml: %v", err)
			}
			var mcpBP map[string]any
			if raw, _ := json.Marshal(mcpBPRes.StructuredContent); json.Unmarshal(raw, &mcpBP) != nil || mcpBP["valid"] != false {
				t.Errorf("MCP validate_bex_yml valid=%v (isError=%v), want false", mcpBP["valid"], mcpBPRes.IsError)
			}
		})
	}

	for _, tc := range badHeaders {
		t.Run("header/"+tc.name, func(t *testing.T) {
			svc, restHandler, schema, cs, cleanup := newHarness(t)
			defer cleanup()
			ctx := context.Background()

			// 1. REST POST /v1/services?dryRun=true
			createBody, _ := json.Marshal(map[string]any{
				"type": "static_site",
				"name": "qa-ss-dryrun",
				"repo": "https://github.com/acme/site",
				"serviceDetails": map[string]any{
					"publishPath": "dist",
					"headers":     []StaticHeaderView{tc.header},
				},
			})
			rec := httptest.NewRecorder()
			restHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services?dryRun=true", strings.NewReader(string(createBody))))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("REST POST /v1/services?dryRun=true: status=%d body=%s, want 400", rec.Code, rec.Body.String())
			}

			// 2. REST PUT & POST /v1/services/{id}/headers
			putBody, _ := json.Marshal([]StaticHeaderView{tc.header})
			rec = httptest.NewRecorder()
			restHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/v1/services/site/headers", strings.NewReader(string(putBody))))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("REST PUT /headers: status=%d body=%s, want 400", rec.Code, rec.Body.String())
			}
			postBody, _ := json.Marshal(tc.header)
			rec = httptest.NewRecorder()
			restHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/site/headers", strings.NewReader(string(postBody))))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("REST POST /headers: status=%d body=%s, want 400", rec.Code, rec.Body.String())
			}

			// 3. MCP create_static_site (dryRun: true) & update_static_headers
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name: "create_static_site",
				Arguments: map[string]any{
					"name":        "qa-ss-dryrun",
					"repo":        "https://github.com/acme/site",
					"publishPath": "dist",
					"dryRun":      true,
					"headers":     []map[string]any{{"path": tc.header.Path, "name": tc.header.Name, "value": tc.header.Value}},
				},
			})
			if err == nil && !res.IsError {
				t.Errorf("MCP create_static_site (dryRun): expected error, got %+v", res.StructuredContent)
			}
			res, err = cs.CallTool(ctx, &mcp.CallToolParams{
				Name: "update_static_headers",
				Arguments: map[string]any{
					"serviceId": "site",
					"headers":   []map[string]any{{"path": tc.header.Path, "name": tc.header.Name, "value": tc.header.Value}},
				},
			})
			if err == nil && !res.IsError {
				t.Errorf("MCP update_static_headers: expected error, got %+v", res.StructuredContent)
			}

			// 4. GraphQL setStaticHeaders & validateBlueprint + MCP validate_bex_yml
			gqlRes := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       ctx,
				RequestString: `mutation($headers:[StaticHeaderInput]) { setStaticHeaders(id:"site",headers:$headers) { id } }`,
				VariableValues: map[string]any{
					"headers": []any{map[string]any{"path": tc.header.Path, "name": tc.header.Name, "value": tc.header.Value}},
				},
			})
			if len(gqlRes.Errors) == 0 {
				t.Errorf("GraphQL setStaticHeaders: expected error, got data=%v", gqlRes.Data)
			}

			manifest := fmt.Sprintf("services:\n  - type: web\n    name: qa-ss-bp\n    runtime: static\n    staticPublishPath: dist\n    headers:\n      - path: %q\n        name: %q\n        value: %q\n",
				tc.header.Path, tc.header.Name, tc.header.Value)
			v, err := svc.ValidateBlueprint(ctx, "", manifest, "")
			if err != nil {
				t.Fatalf("ValidateBlueprint: %v", err)
			}
			if v.Valid {
				t.Errorf("ValidateBlueprint accepted invalid header %+v", tc.header)
			}
			gqlBP := graphql.Do(graphql.Params{
				Schema:         schema,
				Context:        ctx,
				RequestString:  `query($y:String!) { validateBlueprint(bexYaml:$y) { valid errors } }`,
				VariableValues: map[string]any{"y": manifest},
			})
			if len(gqlBP.Errors) > 0 {
				t.Fatalf("GraphQL validateBlueprint errors: %v", gqlBP.Errors)
			}
			bpData := gqlBP.Data.(map[string]any)["validateBlueprint"].(map[string]any)
			if bpData["valid"] != false {
				t.Errorf("GraphQL validateBlueprint valid=%v, want false", bpData["valid"])
			}
			mcpBPRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name:      "validate_bex_yml",
				Arguments: map[string]any{"bexYaml": manifest},
			})
			if err != nil {
				t.Fatalf("MCP validate_bex_yml: %v", err)
			}
			var mcpBP map[string]any
			if raw, _ := json.Marshal(mcpBPRes.StructuredContent); json.Unmarshal(raw, &mcpBP) != nil || mcpBP["valid"] != false {
				t.Errorf("MCP validate_bex_yml valid=%v (isError=%v), want false", mcpBP["valid"], mcpBPRes.IsError)
			}
		})
	}
}
