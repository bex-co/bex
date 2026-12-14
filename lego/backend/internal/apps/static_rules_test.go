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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// staticRulesREST is a static_site behind the REST mux.
func staticRulesREST(t *testing.T) func(method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	svc, _ := newService(nil, sampleStaticApp("site"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	return func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(method, "/v1/services/site"+path, strings.NewReader(body)))
		return rec
	}
}

func listedRoutes(t *testing.T, do func(method, path, body string) *httptest.ResponseRecorder) []renderRoute {
	t.Helper()
	var rows []routeWithCursor
	if err := json.Unmarshal(do(http.MethodGet, "/routes", "").Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	out := make([]renderRoute, len(rows))
	for i, row := range rows {
		out[i] = row.Route
	}
	return out
}

// Render's single-rule route operations (w8/137): add-route appends, or
// inserts at its priority; patch-route moves a rule and shifts the others;
// delete-route removes one rule. Before, only the bulk GET/PUT were served,
// so these answered 405 or a bare 404.
func TestStaticRouteSingleRuleOperations(t *testing.T) {
	do := staticRulesREST(t)
	for _, src := range []string{"/a", "/b"} {
		if rec := do(http.MethodPost, "/routes", `{"type":"redirect","source":"`+src+`","destination":"/x"}`); rec.Code != http.StatusCreated {
			t.Fatalf("add-route %s = %d %s, want 201", src, rec.Code, rec.Body.String())
		}
	}
	rec := do(http.MethodPost, "/routes", `{"type":"rewrite","source":"/first","destination":"/y","priority":0}`)
	var added renderRoute
	if err := json.Unmarshal(rec.Body.Bytes(), &added); rec.Code != http.StatusCreated || err != nil || added.Source != "/first" || added.Priority != 0 || added.ID == "" {
		t.Fatalf("add-route at priority 0 = %d %s, want the bare route at 0", rec.Code, rec.Body.String())
	}
	sources := func() []string {
		var out []string
		for _, r := range listedRoutes(t, do) {
			out = append(out, r.Source)
		}
		return out
	}
	// sampleStaticApp starts with its own "/*" rule.
	if got := sources(); !slices.Equal(got, []string{"/first", "/*", "/a", "/b"}) {
		t.Fatalf("routes = %v, want /first inserted at 0", got)
	}

	rec = do(http.MethodPatch, "/routes/"+added.ID, `{"priority":3}`)
	var moved map[string]renderRoute
	if err := json.Unmarshal(rec.Body.Bytes(), &moved); rec.Code != http.StatusOK || err != nil || moved["headers"].Source != "/first" || moved["headers"].Priority != 3 {
		t.Fatalf("patch-route = %d %s, want /first at priority 3", rec.Code, rec.Body.String())
	}
	if got := sources(); !slices.Equal(got, []string{"/*", "/a", "/b", "/first"}) {
		t.Fatalf("routes = %v, want /first moved last", got)
	}
	if rec := do(http.MethodPatch, "/routes/"+added.ID, `{"priority":4}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch-route past the end = %d %s, want 400", rec.Code, rec.Body.String())
	}

	if rec := do(http.MethodDelete, "/routes/"+added.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete-route = %d %s, want 204", rec.Code, rec.Body.String())
	}
	if got := sources(); !slices.Equal(got, []string{"/*", "/a", "/b"}) {
		t.Fatalf("routes = %v, want /first gone", got)
	}
	for _, rec := range []*httptest.ResponseRecorder{do(http.MethodDelete, "/routes/rte-nope", ""), do(http.MethodPatch, "/routes/rte-nope", `{"priority":0}`)} {
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "route not found") {
			t.Fatalf("unknown route = %d %s, want a named 404", rec.Code, rec.Body.String())
		}
	}
}

// Render's add-headers and delete-header (w8/137).
func TestStaticHeaderSingleRuleOperations(t *testing.T) {
	do := staticRulesREST(t)
	rec := do(http.MethodPost, "/headers", `{"path":"/*","name":"X-Content-Type-Options","value":"nosniff"}`)
	var added map[string]renderHeader
	if err := json.Unmarshal(rec.Body.Bytes(), &added); rec.Code != http.StatusCreated || err != nil || added["headers"].Name != "X-Content-Type-Options" || added["headers"].ID == "" {
		t.Fatalf("add-headers = %d %s, want 201 wrapping the header", rec.Code, rec.Body.String())
	}
	// sampleStaticApp starts with its own X-Frame-Options rule; the new one
	// lists after it.
	var rows []headerWithCursor
	_ = json.Unmarshal(do(http.MethodGet, "/headers", "").Body.Bytes(), &rows)
	if len(rows) != 2 || rows[1].Header.ID != added["headers"].ID {
		t.Fatalf("headers = %+v, want the added rule last", rows)
	}
	if rec := do(http.MethodDelete, "/headers/"+added["headers"].ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete-header = %d %s, want 204", rec.Code, rec.Body.String())
	}
	rows = nil
	_ = json.Unmarshal(do(http.MethodGet, "/headers", "").Body.Bytes(), &rows)
	if len(rows) != 1 || rows[0].Header.Name != "X-Frame-Options" {
		t.Fatalf("headers = %+v, want only the fixture's rule", rows)
	}
	if rec := do(http.MethodDelete, "/headers/hdr-nope", ""); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "header not found") {
		t.Fatalf("unknown header = %d %s, want a named 404", rec.Code, rec.Body.String())
	}
}

// TestRESTCreateStaticSiteRoutePriority covers w4/751: POST /v1/services for a
// static site honors routePost.priority (0-based; ties and omitted priorities
// keep array order, with omitted priorities placed after prioritized ones),
// rejects negative priorities, and leaves bulk PUT /routes unchanged.
func TestRESTCreateStaticSiteRoutePriority(t *testing.T) {
	postStrict := func(t *testing.T, body string) (*httptest.ResponseRecorder, http.Handler) {
		t.Helper()
		svc, _ := newService(nil)
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		h := validated(t, mux)
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(core.WithStrictJSONDecoding(t.Context()), http.MethodPost, "/v1/services", strings.NewReader(body))
		h.ServeHTTP(rec, req)
		return rec, h
	}

	createdID := func(t *testing.T, rec *httptest.ResponseRecorder) string {
		t.Helper()
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /v1/services = %d %s, want 201", rec.Code, rec.Body.String())
		}
		var created struct {
			Service struct {
				ID string `json:"id"`
			} `json:"service"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		return created.Service.ID
	}

	readRoutes := func(t *testing.T, h http.Handler, id string) []renderRoute {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/"+id+"/routes", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /routes = %d %s, want 200", rec.Code, rec.Body.String())
		}
		var rows []routeWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		out := make([]renderRoute, len(rows))
		for i, row := range rows {
			out[i] = row.Route
		}
		return out
	}

	t.Run("serviceDetails routes reversed priority", func(t *testing.T) {
		body := `{
			"type": "static_site",
			"name": "prio-pair",
			"repo": "https://github.com/acme/site",
			"serviceDetails": {
				"publishPath": "dist",
				"routes": [
					{"type": "redirect", "source": "/second", "destination": "/b", "priority": 1},
					{"type": "rewrite", "source": "/first", "destination": "/a", "priority": 0}
				]
			}
		}`
		rec, h := postStrict(t, body)
		id := createdID(t, rec)
		got := readRoutes(t, h, id)
		if len(got) != 2 || got[0].Source != "/first" || got[0].Priority != 0 || got[1].Source != "/second" || got[1].Priority != 1 {
			t.Fatalf("routes = %+v, want [/first@0, /second@1]", got)
		}

		// Bulk PUT takes routePut (no priority): strict decoding refuses priority.
		putRec := httptest.NewRecorder()
		putReq := httptest.NewRequestWithContext(
			core.WithStrictJSONDecoding(t.Context()),
			http.MethodPut,
			"/v1/services/"+id+"/routes",
			strings.NewReader(`[{"type":"redirect","source":"/a","destination":"/b","priority":0}]`),
		)
		h.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusBadRequest {
			t.Fatalf("PUT /routes with priority = %d %s, want 400", putRec.Code, putRec.Body.String())
		}
	})

	t.Run("mixed prioritized, ties, sparse and omitted", func(t *testing.T) {
		body := `{
			"type": "static_site",
			"name": "prio-mixed",
			"repo": "https://github.com/acme/site",
			"serviceDetails": {
				"publishPath": "dist",
				"routes": [
					{"type": "redirect", "source": "/u1", "destination": "/x"},
					{"type": "redirect", "source": "/t1", "destination": "/x", "priority": 1},
					{"type": "rewrite", "source": "/p0", "destination": "/index.html", "priority": 0},
					{"type": "redirect", "source": "/u2", "destination": "/x"},
					{"type": "redirect", "source": "/t2", "destination": "/x", "priority": 1},
					{"type": "redirect", "source": "/p10", "destination": "/x", "priority": 10}
				]
			}
		}`
		rec, h := postStrict(t, body)
		routes := readRoutes(t, h, createdID(t, rec))
		sources := make([]string, len(routes))
		for i, r := range routes {
			sources[i] = r.Source
			if r.Priority != i {
				t.Errorf("route[%d].Priority = %d, want %d", i, r.Priority, i)
			}
		}
		want := []string{"/p0", "/t1", "/t2", "/p10", "/u1", "/u2"}
		if !slices.Equal(sources, want) {
			t.Fatalf("route sources = %v, want %v", sources, want)
		}
	})

	t.Run("top-level routes honor priority", func(t *testing.T) {
		body := `{
			"type": "static_site",
			"name": "prio-top",
			"repo": "https://github.com/acme/site",
			"publishPath": "dist",
			"routes": [
				{"type": "redirect", "source": "/later", "destination": "/b", "priority": 2},
				{"type": "redirect", "source": "/unprio", "destination": "/c"},
				{"type": "rewrite", "source": "/first", "destination": "/a", "priority": 0}
			]
		}`
		rec, h := postStrict(t, body)
		routes := readRoutes(t, h, createdID(t, rec))
		sources := make([]string, len(routes))
		for i, r := range routes {
			sources[i] = r.Source
		}
		want := []string{"/first", "/later", "/unprio"}
		if !slices.Equal(sources, want) {
			t.Fatalf("route sources = %v, want %v", sources, want)
		}
	})

	t.Run("negative priority refused", func(t *testing.T) {
		body := `{
			"type": "static_site",
			"name": "prio-neg",
			"repo": "https://github.com/acme/site",
			"serviceDetails": {
				"publishPath": "dist",
				"routes": [
					{"type": "redirect", "source": "/bad", "destination": "/x", "priority": -1}
				]
			}
		}`
		rec, _ := postStrict(t, body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "priority must be 0 or more") {
			t.Fatalf("negative priority = %d %s, want 400 naming priority", rec.Code, rec.Body.String())
		}
	})
}

// w34-routine/129: SetRoutes, SetHeaders, and MoveRoute must skip the App CR
// patch (preserving ResourceVersion and updatedAt) and emit zero audit rows
// when the validated normalized rules already match the stored spec, while
// real changes and validation/type/deletion refusals behave unchanged.
func TestStaticRuleNoOpUpdatesSkipPatchAndAuditAcrossSurfaces(t *testing.T) {
	initialUpdatedAt := time.Date(2026, 11, 27, 0, 39, 13, 361315315, time.UTC)
	laterUpdatedAt := initialUpdatedAt.Add(2 * time.Minute)
	wantInitial := initialUpdatedAt.Format(time.RFC3339Nano)

	newTrackedSite := func(routes []appv1alpha1.StaticRoute, headers []appv1alpha1.StaticHeader) (*Service, *captureAuditSink, func() *appv1alpha1.App) {
		app := sampleStaticApp("site")
		app.Spec.Routes = routes
		app.Spec.Headers = headers
		resourcemeta.Touch(app, initialUpdatedAt)
		svc, cl := newService(nil, app)
		svc.Clock = func() time.Time { return laterUpdatedAt }
		sink := &captureAuditSink{}
		svc.Audit = sink
		return svc, sink, func() *appv1alpha1.App { return getApp(t, cl, "site") }
	}

	t.Run("SetRoutes no-op across REST, GraphQL, and MCP", func(t *testing.T) {
		cases := []struct {
			name      string
			initial   []appv1alpha1.StaticRoute
			restBody  string
			gqlRoutes []any
			mcpRoutes []any
			wantCount int
		}{{
			name:      "empty to empty",
			initial:   nil,
			restBody:  `[]`,
			gqlRoutes: []any{},
			mcpRoutes: []any{},
			wantCount: 0,
		}, {
			name:     "identical non-empty with trimmed whitespace",
			initial:  []appv1alpha1.StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
			restBody: `[{"type":" rewrite ","source":" /* ","destination":" /index.html "}]`,
			gqlRoutes: []any{
				map[string]any{"type": " rewrite ", "source": " /* ", "destination": " /index.html "},
			},
			mcpRoutes: []any{
				map[string]any{"type": " rewrite ", "source": " /* ", "destination": " /index.html "},
			},
			wantCount: 1,
		}}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				svc, sink, fetch := newTrackedSite(tc.initial, nil)
				before := fetch()
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				h := validated(t, mux)

				assertNoOp := func(surface string) {
					t.Helper()
					after := fetch()
					if after.ResourceVersion != before.ResourceVersion {
						t.Errorf("%s no-op SetRoutes patched CR: rv %q -> %q", surface, before.ResourceVersion, after.ResourceVersion)
					}
					if got := resourcemeta.UpdatedAt(after); got != wantInitial {
						t.Errorf("%s no-op SetRoutes bumped updatedAt: %q -> %q", surface, wantInitial, got)
					}
					if n := sink.countVerb(core.AuditVerbSetRoutes); n != 0 {
						t.Errorf("%s no-op SetRoutes recorded %d audit rows, want 0", surface, n)
					}
				}

				// REST PUT /v1/services/{id}/routes
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPut, "/v1/services/site/routes", strings.NewReader(tc.restBody))
				req.Header.Set("Content-Type", "application/json")
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("REST PUT /routes = %d %s, want 200", rec.Code, rec.Body.String())
				}
				var restRoutes []renderRoute
				if err := json.Unmarshal(rec.Body.Bytes(), &restRoutes); err != nil {
					t.Fatal(err)
				}
				if len(restRoutes) != tc.wantCount {
					t.Fatalf("REST PUT /routes returned %d items, want %d", len(restRoutes), tc.wantCount)
				}
				assertNoOp("REST")

				// GraphQL setStaticRoutes
				res := graphql.Do(graphql.Params{
					Schema:  mustSchema(t, svc),
					Context: context.Background(),
					RequestString: `mutation($routes: [StaticRouteInput]) {
						setStaticRoutes(id: "site", routes: $routes) { id updatedAt routes { type source destination } }
					}`,
					VariableValues: map[string]any{"routes": tc.gqlRoutes},
				})
				if len(res.Errors) > 0 {
					t.Fatalf("GraphQL setStaticRoutes errors: %v", res.Errors)
				}
				raw, _ := json.Marshal(res.Data)
				var gqlResp struct {
					SetStaticRoutes struct {
						UpdatedAt string            `json:"updatedAt"`
						Routes    []StaticRouteView `json:"routes"`
					} `json:"setStaticRoutes"`
				}
				if err := json.Unmarshal(raw, &gqlResp); err != nil {
					t.Fatal(err)
				}
				if gqlResp.SetStaticRoutes.UpdatedAt != wantInitial {
					t.Errorf("GraphQL setStaticRoutes updatedAt = %q, want %q", gqlResp.SetStaticRoutes.UpdatedAt, wantInitial)
				}
				if len(gqlResp.SetStaticRoutes.Routes) != tc.wantCount {
					t.Fatalf("GraphQL setStaticRoutes returned %d items, want %d", len(gqlResp.SetStaticRoutes.Routes), tc.wantCount)
				}
				assertNoOp("GraphQL")

				// MCP update_static_routes
				call, cleanup := appsMCPClient(t, svc)
				defer cleanup()
				mcpOut := call("update_static_routes", map[string]any{"serviceId": "site", "routes": tc.mcpRoutes})
				if gotRoutes, _ := mcpOut["routes"].([]any); len(gotRoutes) != tc.wantCount {
					t.Fatalf("MCP update_static_routes returned %d items, want %d (%v)", len(gotRoutes), tc.wantCount, mcpOut)
				}
				assertNoOp("MCP")

				// A real route change still patches, advances updatedAt, and audits once.
				if _, err := svc.SetRoutes(context.Background(), "site", []StaticRouteView{
					{Type: "redirect", Source: "/old", Destination: "/new"},
				}); err != nil {
					t.Fatalf("changed SetRoutes: %v", err)
				}
				after := fetch()
				if after.ResourceVersion == before.ResourceVersion {
					t.Error("changed SetRoutes did not patch CR")
				}
				if got := resourcemeta.UpdatedAt(after); got == wantInitial {
					t.Errorf("changed SetRoutes did not advance updatedAt (%q)", got)
				}
				if n := sink.countVerb(core.AuditVerbSetRoutes); n != 1 {
					t.Errorf("changed SetRoutes recorded %d audit rows, want 1", n)
				}
			})
		}
	})

	t.Run("SetHeaders no-op across REST, GraphQL, and MCP", func(t *testing.T) {
		cases := []struct {
			name       string
			initial    []appv1alpha1.StaticHeader
			restBody   string
			gqlHeaders []any
			mcpHeaders []any
			wantCount  int
		}{{
			name:       "empty to empty",
			initial:    nil,
			restBody:   `[]`,
			gqlHeaders: []any{},
			mcpHeaders: []any{},
			wantCount:  0,
		}, {
			name:     "identical non-empty with trimmed path",
			initial:  []appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Frame-Options", Value: "DENY"}},
			restBody: `[{"path":" /* ","name":"X-Frame-Options","value":"DENY"}]`,
			gqlHeaders: []any{
				map[string]any{"path": " /* ", "name": "X-Frame-Options", "value": "DENY"},
			},
			mcpHeaders: []any{
				map[string]any{"path": " /* ", "name": "X-Frame-Options", "value": "DENY"},
			},
			wantCount: 1,
		}}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				svc, sink, fetch := newTrackedSite(nil, tc.initial)
				before := fetch()
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				h := validated(t, mux)

				assertNoOp := func(surface string) {
					t.Helper()
					after := fetch()
					if after.ResourceVersion != before.ResourceVersion {
						t.Errorf("%s no-op SetHeaders patched CR: rv %q -> %q", surface, before.ResourceVersion, after.ResourceVersion)
					}
					if got := resourcemeta.UpdatedAt(after); got != wantInitial {
						t.Errorf("%s no-op SetHeaders bumped updatedAt: %q -> %q", surface, wantInitial, got)
					}
					if n := sink.countVerb(core.AuditVerbSetHeaders); n != 0 {
						t.Errorf("%s no-op SetHeaders recorded %d audit rows, want 0", surface, n)
					}
				}

				// REST PUT /v1/services/{id}/headers
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPut, "/v1/services/site/headers", strings.NewReader(tc.restBody))
				req.Header.Set("Content-Type", "application/json")
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("REST PUT /headers = %d %s, want 200", rec.Code, rec.Body.String())
				}
				var restHeaders []renderHeader
				if err := json.Unmarshal(rec.Body.Bytes(), &restHeaders); err != nil {
					t.Fatal(err)
				}
				if len(restHeaders) != tc.wantCount {
					t.Fatalf("REST PUT /headers returned %d items, want %d", len(restHeaders), tc.wantCount)
				}
				assertNoOp("REST")

				// GraphQL setStaticHeaders
				res := graphql.Do(graphql.Params{
					Schema:  mustSchema(t, svc),
					Context: context.Background(),
					RequestString: `mutation($headers: [StaticHeaderInput]) {
						setStaticHeaders(id: "site", headers: $headers) { id updatedAt headers { path name value } }
					}`,
					VariableValues: map[string]any{"headers": tc.gqlHeaders},
				})
				if len(res.Errors) > 0 {
					t.Fatalf("GraphQL setStaticHeaders errors: %v", res.Errors)
				}
				raw, _ := json.Marshal(res.Data)
				var gqlResp struct {
					SetStaticHeaders struct {
						UpdatedAt string             `json:"updatedAt"`
						Headers   []StaticHeaderView `json:"headers"`
					} `json:"setStaticHeaders"`
				}
				if err := json.Unmarshal(raw, &gqlResp); err != nil {
					t.Fatal(err)
				}
				if gqlResp.SetStaticHeaders.UpdatedAt != wantInitial {
					t.Errorf("GraphQL setStaticHeaders updatedAt = %q, want %q", gqlResp.SetStaticHeaders.UpdatedAt, wantInitial)
				}
				if len(gqlResp.SetStaticHeaders.Headers) != tc.wantCount {
					t.Fatalf("GraphQL setStaticHeaders returned %d items, want %d", len(gqlResp.SetStaticHeaders.Headers), tc.wantCount)
				}
				assertNoOp("GraphQL")

				// MCP update_static_headers
				call, cleanup := appsMCPClient(t, svc)
				defer cleanup()
				mcpOut := call("update_static_headers", map[string]any{"serviceId": "site", "headers": tc.mcpHeaders})
				if gotHeaders, _ := mcpOut["headers"].([]any); len(gotHeaders) != tc.wantCount {
					t.Fatalf("MCP update_static_headers returned %d items, want %d (%v)", len(gotHeaders), tc.wantCount, mcpOut)
				}
				assertNoOp("MCP")

				// A real header change still patches, advances updatedAt, and audits once.
				if _, err := svc.SetHeaders(context.Background(), "site", []StaticHeaderView{
					{Path: "/*", Name: "X-Content-Type-Options", Value: "nosniff"},
				}); err != nil {
					t.Fatalf("changed SetHeaders: %v", err)
				}
				after := fetch()
				if after.ResourceVersion == before.ResourceVersion {
					t.Error("changed SetHeaders did not patch CR")
				}
				if got := resourcemeta.UpdatedAt(after); got == wantInitial {
					t.Errorf("changed SetHeaders did not advance updatedAt (%q)", got)
				}
				if n := sink.countVerb(core.AuditVerbSetHeaders); n != 1 {
					t.Errorf("changed SetHeaders recorded %d audit rows, want 1", n)
				}
			})
		}
	})

	t.Run("MoveRoute no-op and real move via Service and REST", func(t *testing.T) {
		svc, sink, fetch := newTrackedSite([]appv1alpha1.StaticRoute{
			{Type: "redirect", Source: "/a", Destination: "/x"},
			{Type: "redirect", Source: "/b", Destination: "/y"},
			{Type: "redirect", Source: "/b", Destination: "/y"},
		}, nil)
		before := fetch()
		routes := toRenderRouteObjects(publicID(before), staticRouteViews(before.Spec.Routes))
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		h := validated(t, mux)

		// Moving route 0 to priority 0 (from == priority) via REST is a no-op.
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/v1/services/site/routes/"+routes[0].ID, strings.NewReader(`{"priority":0}`))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("REST PATCH same priority = %d %s, want 200", rec.Code, rec.Body.String())
		}
		var moved map[string]renderRoute
		if err := json.Unmarshal(rec.Body.Bytes(), &moved); err != nil {
			t.Fatal(err)
		}
		if moved["headers"].ID != routes[0].ID || moved["headers"].Priority != 0 {
			t.Fatalf("REST PATCH same priority body = %+v, want route 0 at priority 0", moved)
		}
		after := fetch()
		if after.ResourceVersion != before.ResourceVersion || resourcemeta.UpdatedAt(after) != wantInitial {
			t.Errorf("no-op MoveRoute(0->0) mutated CR: rv %q->%q, updatedAt %q->%q",
				before.ResourceVersion, after.ResourceVersion, wantInitial, resourcemeta.UpdatedAt(after))
		}
		if n := sink.countVerb(core.AuditVerbSetRoutes); n != 0 {
			t.Errorf("no-op MoveRoute(0->0) recorded %d audit rows, want 0", n)
		}

		// Moving an identical duplicate route onto its duplicate's slot leaves the
		// spec slice identical and is also a no-op.
		if _, err := svc.MoveRoute(context.Background(), "site", routes[1].ID, 2); err != nil {
			t.Fatalf("MoveRoute identical duplicate: %v", err)
		}
		after = fetch()
		if after.ResourceVersion != before.ResourceVersion || resourcemeta.UpdatedAt(after) != wantInitial {
			t.Errorf("no-op MoveRoute(duplicate 1->2) mutated CR: rv %q->%q, updatedAt %q->%q",
				before.ResourceVersion, after.ResourceVersion, wantInitial, resourcemeta.UpdatedAt(after))
		}
		if n := sink.countVerb(core.AuditVerbSetRoutes); n != 0 {
			t.Errorf("no-op MoveRoute(duplicate 1->2) recorded %d audit rows, want 0", n)
		}

		// Validation errors still fire without patching or auditing.
		if _, err := svc.MoveRoute(context.Background(), "site", "rte-missing", 0); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("MoveRoute missing route = %v, want ErrNotFound", err)
		}
		if _, err := svc.MoveRoute(context.Background(), "site", routes[0].ID, 9); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("MoveRoute out-of-range priority = %v, want ErrBadRequest", err)
		}
		if n := sink.countVerb(core.AuditVerbSetRoutes); n != 0 {
			t.Errorf("refused MoveRoute recorded %d audit rows, want 0", n)
		}

		// Moving route 0 to priority 2 genuinely reorders the slice, patches once,
		// advances updatedAt, and records one audit row.
		if _, err := svc.MoveRoute(context.Background(), "site", routes[0].ID, 2); err != nil {
			t.Fatalf("changed MoveRoute(0->2): %v", err)
		}
		after = fetch()
		if after.ResourceVersion == before.ResourceVersion || resourcemeta.UpdatedAt(after) == wantInitial {
			t.Errorf("changed MoveRoute did not patch CR or advance updatedAt: rv=%q updatedAt=%q",
				after.ResourceVersion, resourcemeta.UpdatedAt(after))
		}
		if len(after.Spec.Routes) != 3 || after.Spec.Routes[2].Source != "/a" {
			t.Errorf("changed MoveRoute order = %+v, want /a moved to index 2", after.Spec.Routes)
		}
		if n := sink.countVerb(core.AuditVerbSetRoutes); n != 1 {
			t.Errorf("changed MoveRoute recorded %d audit rows, want 1", n)
		}
	})

	t.Run("non-static-site and deleting-site refusals still fire on empty no-ops", func(t *testing.T) {
		web := &appv1alpha1.App{
			ObjectMeta: sampleStaticApp("web").ObjectMeta,
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1"},
		}
		gone := sampleStaticApp("gone")
		gone.Spec.Routes = nil
		gone.Spec.Headers = nil
		now := metav1.Now()
		gone.DeletionTimestamp = &now
		gone.Finalizers = []string{"app.bex.co/finalizer"}

		svc, _ := newService(nil, web, gone)
		sink := &captureAuditSink{}
		svc.Audit = sink

		if _, err := svc.SetRoutes(context.Background(), "web", nil); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("SetRoutes(nil) on web_service = %v, want ErrBadRequest", err)
		}
		if _, err := svc.SetHeaders(context.Background(), "web", nil); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("SetHeaders(nil) on web_service = %v, want ErrBadRequest", err)
		}
		if _, err := svc.MoveRoute(context.Background(), "web", "rte-any", 0); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("MoveRoute on web_service = %v, want ErrBadRequest", err)
		}
		if _, err := svc.SetRoutes(context.Background(), "gone", nil); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("SetRoutes(nil) on deleting site = %v, want ErrNotFound", err)
		}
		if _, err := svc.SetHeaders(context.Background(), "gone", nil); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("SetHeaders(nil) on deleting site = %v, want ErrNotFound", err)
		}
		if _, err := svc.MoveRoute(context.Background(), "gone", "rte-any", 0); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("MoveRoute on deleting site = %v, want ErrNotFound", err)
		}
		if len(sink.events) != 0 {
			t.Errorf("refused empty static-rule calls recorded audit events %+v, want 0", sink.events)
		}
	})
}
