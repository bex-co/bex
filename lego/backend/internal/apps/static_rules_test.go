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
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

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
	var moved renderRoute
	if err := json.Unmarshal(rec.Body.Bytes(), &moved); rec.Code != http.StatusOK || err != nil || moved.Source != "/first" || moved.Priority != 3 {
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
	var added renderHeader
	if err := json.Unmarshal(rec.Body.Bytes(), &added); rec.Code != http.StatusCreated || err != nil || added.Name != "X-Content-Type-Options" || added.ID == "" {
		t.Fatalf("add-headers = %d %s, want 201 with the header", rec.Code, rec.Body.String())
	}
	// sampleStaticApp starts with its own X-Frame-Options rule; the new one
	// lists after it.
	var rows []headerWithCursor
	_ = json.Unmarshal(do(http.MethodGet, "/headers", "").Body.Bytes(), &rows)
	if len(rows) != 2 || rows[1].Header.ID != added.ID {
		t.Fatalf("headers = %+v, want the added rule last", rows)
	}
	if rec := do(http.MethodDelete, "/headers/"+added.ID, ""); rec.Code != http.StatusNoContent {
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

// Render documents list-routes and list-headers for "a particular service",
// with no 400 among their answers, and Render's SDK walks both for every
// service. A non-static service answered them 400 (w22/075);
// it now lists no rules on REST and MCP, even with rules left on its spec,
// which apply only to a static_site. The writes stay refused.
func TestNonStaticServiceListsNoEdgeRules(t *testing.T) {
	for _, typ := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker, appv1alpha1.TypeCronJob} {
		t.Run(typ, func(t *testing.T) {
			app := sampleApp("svc")
			app.Spec.Type = typ
			app.Spec.Routes = []appv1alpha1.StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}}
			app.Spec.Headers = []appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Frame-Options", Value: "DENY"}}
			svc, _ := newService(nil, app)
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			do := func(method, path, body string) *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				validated(t, mux).ServeHTTP(rec, httptest.NewRequest(method, "/v1/services/svc"+path, strings.NewReader(body)))
				return rec
			}
			for _, path := range []string{"/routes", "/routes?limit=20", "/headers", "/headers?limit=20"} {
				if rec := do(http.MethodGet, path, ""); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
					t.Errorf("GET %s = %d %s, want 200 []", path, rec.Code, rec.Body.String())
				}
			}
			for _, write := range [][2]string{
				{http.MethodPut, "/routes"}, {http.MethodPost, "/routes"},
				{http.MethodPut, "/headers"}, {http.MethodPost, "/headers"},
			} {
				body := `{"type":"redirect","source":"/a","destination":"/b"}`
				if strings.HasSuffix(write[1], "headers") {
					body = `{"path":"/*","name":"X-A","value":"1"}`
				}
				if write[0] == http.MethodPut {
					body = "[" + body + "]"
				}
				if rec := do(write[0], write[1], body); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), strings.TrimPrefix(write[1], "/")+" apply only to a static site") {
					t.Errorf("%s %s = %d %s, want the 400 refusal", write[0], write[1], rec.Code, rec.Body.String())
				}
			}

			call, cleanup := appsMCPClient(t, svc)
			defer cleanup()
			for tool, key := range map[string]string{"list_static_routes": "routes", "list_static_headers": "headers"} {
				if got, ok := call(tool, map[string]any{"serviceId": "svc"})[key].([]any); !ok || len(got) != 0 {
					t.Errorf("MCP %s = %#v, want an empty %s list", tool, got, key)
				}
			}
		})
	}

	// A static site still lists its rules.
	do := staticRulesREST(t)
	if got := listedRoutes(t, do); len(got) != 1 || got[0].Source != "/*" {
		t.Fatalf("static site routes = %+v, want the fixture's rule", got)
	}
	var headers []headerWithCursor
	if rec := do(http.MethodGet, "/headers", ""); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &headers) != nil || len(headers) != 1 || headers[0].Header.Name != "X-Frame-Options" {
		t.Fatalf("static site headers = %d %s, want the fixture's rule", rec.Code, rec.Body.String())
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
					RequestString: `mutation($routes: [StaticRouteInput!]!) {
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
					RequestString: `mutation($headers: [StaticHeaderInput!]!) {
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
		var moved renderRoute
		if err := json.Unmarshal(rec.Body.Bytes(), &moved); err != nil {
			t.Fatal(err)
		}
		if moved.ID != routes[0].ID || moved.Priority != 0 {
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

// w33/m1109: Single-rule static edits (AddRoute, MoveRoute, DeleteRoute,
// AddHeader, DeleteHeader) execute under PatchLocked optimistic locking,
// re-validating bounds/limits/no-ops and capturing the exact returned rule on
// every retry so concurrent writes never lose updates, bypass caps, or panic
// in rest.go.
func TestStaticRuleSingleEditsRetryUnderOptimisticLocking(t *testing.T) {
	initialTime := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	concurrentTime := initialTime.Add(1 * time.Minute)
	callerTime := initialTime.Add(2 * time.Minute)

	newRacedREST := func(
		t *testing.T,
		routes []appv1alpha1.StaticRoute,
		headers []appv1alpha1.StaticHeader,
		concurrentEdit func(*appv1alpha1.App),
	) (svc *Service, sink *captureAuditSink, do func(method, path, body string) *httptest.ResponseRecorder, fetch func() *appv1alpha1.App, patchCount *int) {
		t.Helper()
		app := sampleStaticApp("site")
		app.Spec.Routes = routes
		app.Spec.Headers = headers
		resourcemeta.Touch(app, initialTime)
		svc, baseCl := newService(nil, app)
		svc.Clock = func() time.Time { return callerTime }
		sink = &captureAuditSink{}
		svc.Audit = sink

		raced := false
		var attempts int
		svc.Client = interceptor.NewClient(baseCl.(client.WithWatch), interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
				attempts++
				if obj.GetName() == "site" && !raced && concurrentEdit != nil {
					raced = true
					var live appv1alpha1.App
					if err := c.Get(ctx, client.ObjectKeyFromObject(obj), &live); err != nil {
						return err
					}
					concurrentEdit(&live)
					resourcemeta.Touch(&live, concurrentTime)
					if err := c.Update(ctx, &live); err != nil {
						return err
					}
				}
				return c.Patch(ctx, obj, p, opts...)
			},
		})
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		h := validated(t, mux)
		do = func(method, path, body string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(method, "/v1/services/site"+path, strings.NewReader(body))
			if body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			h.ServeHTTP(rec, req)
			return rec
		}
		fetch = func() *appv1alpha1.App { return getApp(t, baseCl, "site") }
		return svc, sink, do, fetch, &attempts
	}

	t.Run("concurrent AddRoute preserves both edits and captures exact priority and duplicate ID", func(t *testing.T) {
		_, sink, do, fetch, attempts := newRacedREST(t,
			[]appv1alpha1.StaticRoute{{Type: "redirect", Source: "/a", Destination: "/x"}},
			nil,
			func(live *appv1alpha1.App) {
				// Concurrent caller appends an identical route to the one we are adding.
				live.Spec.Routes = append(live.Spec.Routes, appv1alpha1.StaticRoute{Type: "redirect", Source: "/b", Destination: "/y"})
			},
		)

		rec := do(http.MethodPost, "/routes", `{"type":"redirect","source":"/b","destination":"/y"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /routes = %d %s, want 201", rec.Code, rec.Body.String())
		}
		var added renderRoute
		if err := json.Unmarshal(rec.Body.Bytes(), &added); err != nil {
			t.Fatal(err)
		}
		if *attempts != 2 {
			t.Fatalf("patch attempts = %d, want 2 (1 conflict + 1 retry)", *attempts)
		}
		got := fetch().Spec.Routes
		if len(got) != 3 || got[0].Source != "/a" || got[1].Source != "/b" || got[2].Source != "/b" {
			t.Fatalf("stored routes = %+v, want [/a, /b, /b]", got)
		}
		all := listedRoutes(t, do)
		if added.Priority != 2 || added.ID != all[2].ID || added.ID == all[1].ID {
			t.Fatalf("returned route = %+v, listed = %+v, want exact occurrence-1 rule at priority 2", added, all)
		}
		if n := sink.countVerb(core.AuditVerbSetRoutes); n != 1 {
			t.Errorf("audit rows = %d, want 1", n)
		}
	})

	t.Run("concurrent AddRoute at priority 0 preserves concurrent prepend", func(t *testing.T) {
		_, sink, do, fetch, attempts := newRacedREST(t,
			[]appv1alpha1.StaticRoute{{Type: "redirect", Source: "/a", Destination: "/x"}},
			nil,
			func(live *appv1alpha1.App) {
				live.Spec.Routes = append([]appv1alpha1.StaticRoute{{Type: "rewrite", Source: "/concurrent", Destination: "/c"}}, live.Spec.Routes...)
			},
		)

		rec := do(http.MethodPost, "/routes", `{"type":"rewrite","source":"/new","destination":"/n","priority":0}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /routes = %d %s, want 201", rec.Code, rec.Body.String())
		}
		var added renderRoute
		if err := json.Unmarshal(rec.Body.Bytes(), &added); err != nil {
			t.Fatal(err)
		}
		if *attempts != 2 {
			t.Fatalf("patch attempts = %d, want 2", *attempts)
		}
		got := fetch().Spec.Routes
		if len(got) != 3 || got[0].Source != "/new" || got[1].Source != "/concurrent" || got[2].Source != "/a" {
			t.Fatalf("stored routes = %+v, want [/new, /concurrent, /a]", got)
		}
		if added.Source != "/new" || added.Priority != 0 {
			t.Fatalf("returned route = %+v, want /new at priority 0", added)
		}
		if n := sink.countVerb(core.AuditVerbSetRoutes); n != 1 {
			t.Errorf("audit rows = %d, want 1", n)
		}
	})

	t.Run("concurrent AddRoute across 100-rule boundary fails with 400 on retry", func(t *testing.T) {
		seed := make([]appv1alpha1.StaticRoute, maxStaticRoutes-1)
		for i := range seed {
			seed[i] = appv1alpha1.StaticRoute{Type: "redirect", Source: fmt.Sprintf("/r-%d", i), Destination: "/dest"}
		}
		_, sink, do, fetch, attempts := newRacedREST(t, seed, nil, func(live *appv1alpha1.App) {
			live.Spec.Routes = append(live.Spec.Routes, appv1alpha1.StaticRoute{Type: "redirect", Source: "/r-99", Destination: "/dest"})
		})

		rec := do(http.MethodPost, "/routes", `{"type":"redirect","source":"/r-100","destination":"/dest"}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "must not exceed 100") {
			t.Fatalf("POST /routes past cap on retry = %d %s, want 400 naming limit", rec.Code, rec.Body.String())
		}
		if *attempts != 1 {
			t.Fatalf("patch attempts = %d, want 1 (retry refused before second patch)", *attempts)
		}
		after := fetch()
		if len(after.Spec.Routes) != maxStaticRoutes {
			t.Fatalf("stored routes = %d, want %d", len(after.Spec.Routes), maxStaticRoutes)
		}
		if got := resourcemeta.UpdatedAt(after); got != concurrentTime.Format(time.RFC3339Nano) {
			t.Errorf("updatedAt = %q, want concurrent writer's %q", got, concurrentTime.Format(time.RFC3339Nano))
		}
		if n := sink.countVerb(core.AuditVerbSetRoutes); n != 0 {
			t.Errorf("audit rows = %d, want 0", n)
		}
	})

	t.Run("concurrent AddHeader preserves both edits and enforces 100-header cap on retry", func(t *testing.T) {
		_, sink, do, fetch, attempts := newRacedREST(t,
			nil,
			[]appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Frame-Options", Value: "DENY"}},
			func(live *appv1alpha1.App) {
				live.Spec.Headers = append(live.Spec.Headers, appv1alpha1.StaticHeader{Path: "/*", Name: "X-Added", Value: "v1"})
			},
		)

		rec := do(http.MethodPost, "/headers", `{"path":"/*","name":"X-Added","value":"v1"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /headers = %d %s, want 201", rec.Code, rec.Body.String())
		}
		var added renderHeader
		if err := json.Unmarshal(rec.Body.Bytes(), &added); err != nil {
			t.Fatal(err)
		}
		if *attempts != 2 {
			t.Fatalf("patch attempts = %d, want 2", *attempts)
		}
		got := fetch().Spec.Headers
		if len(got) != 3 || got[1].Name != "X-Added" || got[2].Name != "X-Added" {
			t.Fatalf("stored headers = %+v, want 3 headers preserving concurrent add", got)
		}
		var rows []headerWithCursor
		if err := json.Unmarshal(do(http.MethodGet, "/headers", "").Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 3 || added.ID != rows[2].Header.ID || added.ID == rows[1].Header.ID {
			t.Fatalf("returned header = %+v, listed = %+v, want exact occurrence-1 header", added, rows)
		}
		if n := sink.countVerb(core.AuditVerbSetHeaders); n != 1 {
			t.Errorf("audit rows = %d, want 1", n)
		}

		// 100-header cap across concurrent retry.
		seed := make([]appv1alpha1.StaticHeader, maxStaticHeaders-1)
		for i := range seed {
			seed[i] = appv1alpha1.StaticHeader{Path: fmt.Sprintf("/p-%d", i), Name: "X-Test", Value: "1"}
		}
		_, capSink, capDo, capFetch, capAttempts := newRacedREST(t, nil, seed, func(live *appv1alpha1.App) {
			live.Spec.Headers = append(live.Spec.Headers, appv1alpha1.StaticHeader{Path: "/p-99", Name: "X-Test", Value: "1"})
		})
		capRec := capDo(http.MethodPost, "/headers", `{"path":"/p-100","name":"X-Test","value":"1"}`)
		if capRec.Code != http.StatusBadRequest || !strings.Contains(capRec.Body.String(), "must not exceed 100") {
			t.Fatalf("POST /headers past cap on retry = %d %s, want 400 naming limit", capRec.Code, capRec.Body.String())
		}
		if *capAttempts != 1 || len(capFetch().Spec.Headers) != maxStaticHeaders || capSink.countVerb(core.AuditVerbSetHeaders) != 0 {
			t.Fatalf("cap retry state: attempts=%d len=%d audits=%d", *capAttempts, len(capFetch().Spec.Headers), capSink.countVerb(core.AuditVerbSetHeaders))
		}
	})

	t.Run("MoveRoute handles concurrent shrink out-of-bounds, target delete, concurrent no-op, and shifted move without panic", func(t *testing.T) {
		seed := []appv1alpha1.StaticRoute{
			{Type: "redirect", Source: "/a", Destination: "/x"},
			{Type: "redirect", Source: "/b", Destination: "/y"},
			{Type: "redirect", Source: "/c", Destination: "/z"},
		}

		// 1. Concurrent delete shrinks list so target priority (2) is out of bounds -> 400, no panic, no audit.
		_, sink, do, fetch, attempts := newRacedREST(t, slices.Clone(seed), nil, func(live *appv1alpha1.App) {
			live.Spec.Routes = live.Spec.Routes[:2] // deletes /c
		})
		idA := toRenderRouteObjects(publicID(fetch()), staticRouteViews(fetch().Spec.Routes))[0].ID
		rec := do(http.MethodPatch, "/routes/"+idA, `{"priority":2}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "between 0 and 1") {
			t.Fatalf("MoveRoute after concurrent shrink = %d %s, want 400 between 0 and 1", rec.Code, rec.Body.String())
		}
		if *attempts != 1 || len(fetch().Spec.Routes) != 2 || sink.countVerb(core.AuditVerbSetRoutes) != 0 {
			t.Fatalf("shrink retry state: attempts=%d len=%d audits=%d", *attempts, len(fetch().Spec.Routes), sink.countVerb(core.AuditVerbSetRoutes))
		}

		// 2. Concurrent delete removes target route ID -> 404, no panic, no updatedAt bump, no audit.
		_, sink, do, fetch, attempts = newRacedREST(t, slices.Clone(seed), nil, func(live *appv1alpha1.App) {
			live.Spec.Routes = []appv1alpha1.StaticRoute{live.Spec.Routes[0], live.Spec.Routes[2]} // deletes /b
		})
		idB := toRenderRouteObjects(publicID(fetch()), staticRouteViews(fetch().Spec.Routes))[1].ID
		rec = do(http.MethodPatch, "/routes/"+idB, `{"priority":0}`)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "route not found") {
			t.Fatalf("MoveRoute after concurrent target delete = %d %s, want 404", rec.Code, rec.Body.String())
		}
		if after := fetch(); *attempts != 1 || resourcemeta.UpdatedAt(after) != concurrentTime.Format(time.RFC3339Nano) || sink.countVerb(core.AuditVerbSetRoutes) != 0 {
			t.Fatalf("target-deleted retry state: attempts=%d updatedAt=%q audits=%d", *attempts, resourcemeta.UpdatedAt(after), sink.countVerb(core.AuditVerbSetRoutes))
		}

		// 3. Concurrent move already placed target at requested priority -> no-op 200, no second patch, no audit.
		_, sink, do, fetch, attempts = newRacedREST(t, slices.Clone(seed), nil, func(live *appv1alpha1.App) {
			live.Spec.Routes = movedRoutes(live.Spec.Routes, 0, 2) // moves /a to index 2
		})
		idA = toRenderRouteObjects(publicID(fetch()), staticRouteViews(fetch().Spec.Routes))[0].ID
		rec = do(http.MethodPatch, "/routes/"+idA, `{"priority":2}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("MoveRoute concurrent no-op = %d %s, want 200", rec.Code, rec.Body.String())
		}
		var moved renderRoute
		if err := json.Unmarshal(rec.Body.Bytes(), &moved); err != nil {
			t.Fatal(err)
		}
		if moved.ID != idA || moved.Priority != 2 || moved.Source != "/a" {
			t.Fatalf("MoveRoute concurrent no-op body = %+v, want /a at priority 2", moved)
		}
		if after := fetch(); *attempts != 1 || resourcemeta.UpdatedAt(after) != concurrentTime.Format(time.RFC3339Nano) || sink.countVerb(core.AuditVerbSetRoutes) != 0 {
			t.Fatalf("concurrent no-op state: attempts=%d updatedAt=%q audits=%d", *attempts, resourcemeta.UpdatedAt(after), sink.countVerb(core.AuditVerbSetRoutes))
		}

		// 4. Concurrent append shifts list -> retry succeeds, preserves /d, returns exact moved rule.
		_, sink, do, fetch, attempts = newRacedREST(t, slices.Clone(seed), nil, func(live *appv1alpha1.App) {
			live.Spec.Routes = append(live.Spec.Routes, appv1alpha1.StaticRoute{Type: "redirect", Source: "/d", Destination: "/w"})
		})
		idA = toRenderRouteObjects(publicID(fetch()), staticRouteViews(fetch().Spec.Routes))[0].ID
		rec = do(http.MethodPatch, "/routes/"+idA, `{"priority":2}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("MoveRoute after concurrent append = %d %s, want 200", rec.Code, rec.Body.String())
		}
		moved = renderRoute{}
		if err := json.Unmarshal(rec.Body.Bytes(), &moved); err != nil {
			t.Fatal(err)
		}
		got := fetch().Spec.Routes
		if *attempts != 2 || len(got) != 4 || got[2].Source != "/a" || got[3].Source != "/d" {
			t.Fatalf("MoveRoute retry result: attempts=%d routes=%+v, want [/b,/c,/a,/d]", *attempts, got)
		}
		if moved.ID != idA || moved.Priority != 2 || moved.Source != "/a" {
			t.Fatalf("MoveRoute returned = %+v, want /a at priority 2", moved)
		}
		if n := sink.countVerb(core.AuditVerbSetRoutes); n != 1 {
			t.Errorf("audit rows = %d, want 1", n)
		}
	})

	t.Run("DeleteRoute and DeleteHeader retry cleanly on concurrent edit and return 404 when already deleted", func(t *testing.T) {
		// DeleteRoute concurrent edit of another route -> preserves concurrent add and deletes target.
		_, sink, do, fetch, attempts := newRacedREST(t,
			[]appv1alpha1.StaticRoute{
				{Type: "redirect", Source: "/a", Destination: "/x"},
				{Type: "redirect", Source: "/b", Destination: "/y"},
			},
			nil,
			func(live *appv1alpha1.App) {
				live.Spec.Routes = append([]appv1alpha1.StaticRoute{{Type: "redirect", Source: "/concurrent", Destination: "/c"}}, live.Spec.Routes...)
			},
		)
		idB := toRenderRouteObjects(publicID(fetch()), staticRouteViews(fetch().Spec.Routes))[1].ID
		if rec := do(http.MethodDelete, "/routes/"+idB, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE /routes after concurrent add = %d %s, want 204", rec.Code, rec.Body.String())
		}
		gotRoutes := fetch().Spec.Routes
		if *attempts != 2 || len(gotRoutes) != 2 || gotRoutes[0].Source != "/concurrent" || gotRoutes[1].Source != "/a" {
			t.Fatalf("routes after DeleteRoute retry = %+v (attempts=%d), want [/concurrent, /a]", gotRoutes, *attempts)
		}
		if n := sink.countVerb(core.AuditVerbSetRoutes); n != 1 {
			t.Errorf("audit rows = %d, want 1", n)
		}

		// DeleteRoute concurrent delete of same target -> 404, no updatedAt bump, no audit.
		_, sink, do, fetch, attempts = newRacedREST(t,
			[]appv1alpha1.StaticRoute{{Type: "redirect", Source: "/a", Destination: "/x"}},
			nil,
			func(live *appv1alpha1.App) { live.Spec.Routes = nil },
		)
		idA := toRenderRouteObjects(publicID(fetch()), staticRouteViews(fetch().Spec.Routes))[0].ID
		if rec := do(http.MethodDelete, "/routes/"+idA, ""); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "route not found") {
			t.Fatalf("DELETE /routes already deleted = %d %s, want 404", rec.Code, rec.Body.String())
		}
		if after := fetch(); *attempts != 1 || resourcemeta.UpdatedAt(after) != concurrentTime.Format(time.RFC3339Nano) || sink.countVerb(core.AuditVerbSetRoutes) != 0 {
			t.Fatalf("DeleteRoute already-deleted state: attempts=%d updatedAt=%q audits=%d", *attempts, resourcemeta.UpdatedAt(after), sink.countVerb(core.AuditVerbSetRoutes))
		}

		// DeleteHeader concurrent add of another header -> preserves concurrent add and deletes target.
		_, sink, do, fetch, attempts = newRacedREST(t,
			nil,
			[]appv1alpha1.StaticHeader{
				{Path: "/*", Name: "X-Keep", Value: "1"},
				{Path: "/*", Name: "X-Drop", Value: "2"},
			},
			func(live *appv1alpha1.App) {
				live.Spec.Headers = append([]appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Concurrent", Value: "0"}}, live.Spec.Headers...)
			},
		)
		idDrop := toRenderHeaderObjects(publicID(fetch()), staticHeaderViews(fetch().Spec.Headers))[1].ID
		if rec := do(http.MethodDelete, "/headers/"+idDrop, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE /headers after concurrent add = %d %s, want 204", rec.Code, rec.Body.String())
		}
		gotHeaders := fetch().Spec.Headers
		if *attempts != 2 || len(gotHeaders) != 2 || gotHeaders[0].Name != "X-Concurrent" || gotHeaders[1].Name != "X-Keep" {
			t.Fatalf("headers after DeleteHeader retry = %+v (attempts=%d), want [X-Concurrent, X-Keep]", gotHeaders, *attempts)
		}
		if n := sink.countVerb(core.AuditVerbSetHeaders); n != 1 {
			t.Errorf("audit rows = %d, want 1", n)
		}

		// DeleteHeader concurrent delete of same target -> 404, no updatedAt bump, no audit.
		_, sink, do, fetch, attempts = newRacedREST(t,
			nil,
			[]appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Drop", Value: "2"}},
			func(live *appv1alpha1.App) { live.Spec.Headers = nil },
		)
		idDrop = toRenderHeaderObjects(publicID(fetch()), staticHeaderViews(fetch().Spec.Headers))[0].ID
		if rec := do(http.MethodDelete, "/headers/"+idDrop, ""); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "header not found") {
			t.Fatalf("DELETE /headers already deleted = %d %s, want 404", rec.Code, rec.Body.String())
		}
		if after := fetch(); *attempts != 1 || resourcemeta.UpdatedAt(after) != concurrentTime.Format(time.RFC3339Nano) || sink.countVerb(core.AuditVerbSetHeaders) != 0 {
			t.Fatalf("DeleteHeader already-deleted state: attempts=%d updatedAt=%q audits=%d", *attempts, resourcemeta.UpdatedAt(after), sink.countVerb(core.AuditVerbSetHeaders))
		}
	})

	t.Run("site entering deletion during retry returns 404 without patching or auditing", func(t *testing.T) {
		app := sampleStaticApp("site")
		app.Finalizers = []string{"app.bex.co/finalizer"}
		app.Spec.Routes = []appv1alpha1.StaticRoute{{Type: "redirect", Source: "/a", Destination: "/x"}}
		resourcemeta.Touch(app, initialTime)
		svc, baseCl := newService(nil, app)
		svc.Clock = func() time.Time { return callerTime }
		sink := &captureAuditSink{}
		svc.Audit = sink

		raced := false
		attempts := 0
		svc.Client = interceptor.NewClient(baseCl.(client.WithWatch), interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
				attempts++
				if obj.GetName() == "site" && !raced {
					raced = true
					var live appv1alpha1.App
					if err := c.Get(ctx, client.ObjectKeyFromObject(obj), &live); err != nil {
						return err
					}
					if err := c.Delete(ctx, &live); err != nil {
						return err
					}
				}
				return c.Patch(ctx, obj, p, opts...)
			},
		})
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/services/site/routes", strings.NewReader(`{"type":"redirect","source":"/b","destination":"/y"}`))
		req.Header.Set("Content-Type", "application/json")
		validated(t, mux).ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("POST /routes when site starts deleting on retry = %d %s, want 404", rec.Code, rec.Body.String())
		}
		if attempts != 1 || sink.countVerb(core.AuditVerbSetRoutes) != 0 {
			t.Fatalf("deleting retry state: attempts=%d audits=%d", attempts, sink.countVerb(core.AuditVerbSetRoutes))
		}
	})

	t.Run("site hard-deleted or persistently contended during retry returns 404/409 without auditing", func(t *testing.T) {
		// Hard-deleted (no finalizer) between AuthorizeApp and Patch -> 404 service not found, 0 audits.
		app := sampleStaticApp("site")
		svc, baseCl := newService(nil, app)
		sink := &captureAuditSink{}
		svc.Audit = sink
		deleted := false
		svc.Client = interceptor.NewClient(baseCl.(client.WithWatch), interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
				if obj.GetName() == "site" && !deleted {
					deleted = true
					if err := c.Delete(ctx, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "site", Namespace: "default"}}); err != nil {
						return err
					}
				}
				return c.Patch(ctx, obj, p, opts...)
			},
		})
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/services/site/routes", strings.NewReader(`{"type":"redirect","source":"/b","destination":"/y"}`))
		req.Header.Set("Content-Type", "application/json")
		validated(t, mux).ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound || sink.countVerb(core.AuditVerbSetRoutes) != 0 {
			t.Fatalf("hard-deleted mid-patch = %d %s (audits=%d), want 404 and 0 audits", rec.Code, rec.Body.String(), sink.countVerb(core.AuditVerbSetRoutes))
		}

		// Persistent 409 contention -> 409 Conflict, 0 audits.
		svc2, baseCl2 := newService(nil, sampleStaticApp("site"))
		sink2 := &captureAuditSink{}
		svc2.Audit = sink2
		svc2.Client = interceptor.NewClient(baseCl2.(client.WithWatch), interceptor.Funcs{
			Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
				return apierrors.NewConflict(schema.GroupResource{Group: "app.bex.co", Resource: "apps"}, "site", errors.New("changed"))
			},
		})
		mux2 := http.NewServeMux()
		svc2.RegisterREST(mux2)
		rec2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodPost, "/v1/services/site/routes", strings.NewReader(`{"type":"redirect","source":"/b","destination":"/y"}`))
		req2.Header.Set("Content-Type", "application/json")
		validated(t, mux2).ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusConflict || sink2.countVerb(core.AuditVerbSetRoutes) != 0 {
			t.Fatalf("persistent 409 = %d %s (audits=%d), want 409 and 0 audits", rec2.Code, rec2.Body.String(), sink2.countVerb(core.AuditVerbSetRoutes))
		}
	})

	t.Run("two concurrent goroutines adding routes both survive under race detector", func(t *testing.T) {
		app := sampleStaticApp("site")
		app.Spec.Routes = nil
		svc, baseCl := newService(nil, app)

		// Hold both goroutines at their first Get until both have read the same
		// ResourceVersion, guaranteeing a real optimistic-lock collision.
		var gate sync.WaitGroup
		gate.Add(2)
		var firstTwo sync.Mutex
		reads := 0
		svc.Client = interceptor.NewClient(baseCl.(client.WithWatch), interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if err := c.Get(ctx, key, obj, opts...); err != nil {
					return err
				}
				firstTwo.Lock()
				reads++
				n := reads
				firstTwo.Unlock()
				if n <= 2 {
					gate.Done()
					gate.Wait()
				}
				return nil
			},
		})

		errs := make(chan error, 2)
		rules := make(chan StaticRouteRule, 2)
		for _, src := range []string{"/g1", "/g2"} {
			go func(source string) {
				rule, err := svc.AddRoute(context.Background(), "site", StaticRouteView{
					Type: "redirect", Source: source, Destination: "/dest",
				}, nil)
				errs <- err
				rules <- rule
			}(src)
		}
		for range 2 {
			if err := <-errs; err != nil {
				t.Fatalf("concurrent AddRoute failed: %v", err)
			}
		}
		r1, r2 := <-rules, <-rules
		got := getApp(t, baseCl, "site").Spec.Routes
		if len(got) != 2 {
			t.Fatalf("stored routes = %+v, want both concurrent adds preserved", got)
		}
		sources := []string{got[0].Source, got[1].Source}
		slices.Sort(sources)
		if !slices.Equal(sources, []string{"/g1", "/g2"}) {
			t.Fatalf("stored route sources = %v, want [/g1, /g2]", sources)
		}
		if r1.Priority == r2.Priority || r1.ID == r2.ID {
			t.Fatalf("concurrent returned rules collided: r1=%+v r2=%+v", r1, r2)
		}
	})
}

// w33/m1109: SetRoutes, SetHeaders, and checkPublishPath (SetPublishPath and
// UpdateSettings) run requireStaticSite before payload validation, so a
// non-static service always gets the static-site-only 400 error even when the
// rule or publishPath payload is invalid.
func TestStaticWriteRequiresStaticSiteBeforePayloadValidation(t *testing.T) {
	newNonStatic := func(name, svcType string) *appv1alpha1.App {
		a := sampleStaticApp(name)
		a.Spec.Type = svcType
		a.Spec.Image = "nginx:1"
		a.Spec.PublishPath = ""
		a.Spec.Routes = nil
		a.Spec.Headers = nil
		if svcType == appv1alpha1.TypeCronJob {
			a.Spec.Schedule = "*/5 * * * *"
			a.Spec.Command = "echo ok"
		}
		return a
	}

	svc, _ := newService(nil, newNonStatic("web", appv1alpha1.TypeWebService), newNonStatic("cron", appv1alpha1.TypeCronJob), sampleStaticApp("site"))
	sink := &captureAuditSink{}
	svc.Audit = sink
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	h := validated(t, mux)
	schema := mustSchema(t, svc)
	callMCP, closeMCP := appsMCPClientRaw(t, svc)
	defer closeMCP()

	for _, name := range []string{"web", "cron"} {
		t.Run(name, func(t *testing.T) {
			assertStaticOnly := func(label string, msg string) {
				t.Helper()
				// The refusal names what the write sent (w34-routine/599).
				want := "routes apply only to a static site"
				switch lower := strings.ToLower(label); {
				case strings.Contains(lower, "headers"):
					want = "headers apply only to a static site"
				case strings.Contains(lower, "publishpath"):
					want = "publishPath applies only to a static site"
				}
				if !strings.Contains(msg, want) {
					t.Errorf("%s error = %q, want %q before payload validation", label, msg, want)
				}
			}

			// SetRoutes with invalid route payload.
			badRoutes := []StaticRouteView{{Type: "bogus", Source: "no-slash", Destination: "no-slash"}}
			if _, err := svc.SetRoutes(context.Background(), name, badRoutes); !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("SetRoutes(%s) = %v, want ErrBadRequest", name, err)
			} else {
				assertStaticOnly("Service.SetRoutes", err.Error())
			}

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPut, "/v1/services/"+name+"/routes", strings.NewReader(`[{"type":"redirect","source":"no-slash","destination":"no-slash"}]`))
			req.Header.Set("Content-Type", "application/json")
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("REST PUT /routes(%s) = %d %s, want 400", name, rec.Code, rec.Body.String())
			}
			assertStaticOnly("REST PUT /routes", rec.Body.String())

			gqlRes := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       context.Background(),
				RequestString: `mutation($id: String!) { setStaticRoutes(id: $id, routes: [{type: "bogus", source: "bad", destination: "bad"}]) { id } }`,
				VariableValues: map[string]any{
					"id": name,
				},
			})
			if len(gqlRes.Errors) == 0 {
				t.Fatalf("GraphQL setStaticRoutes(%s) succeeded, want error", name)
			}
			assertStaticOnly("GraphQL setStaticRoutes", gqlRes.Errors[0].Message)

			mcpRes, mcpText := callMCP("update_static_routes", map[string]any{
				"serviceId": name,
				"routes":    []map[string]any{{"type": "bogus", "source": "bad", "destination": "bad"}},
			})
			if !mcpRes.IsError {
				t.Fatalf("MCP update_static_routes(%s) succeeded, want error", name)
			}
			assertStaticOnly("MCP update_static_routes", mcpText)

			// SetHeaders with invalid header payload.
			badHeaders := []StaticHeaderView{{Path: "no-slash", Name: "Bad Header", Value: "bad\nval"}}
			if _, err := svc.SetHeaders(context.Background(), name, badHeaders); !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("SetHeaders(%s) = %v, want ErrBadRequest", name, err)
			} else {
				assertStaticOnly("Service.SetHeaders", err.Error())
			}

			rec = httptest.NewRecorder()
			req = httptest.NewRequest(http.MethodPut, "/v1/services/"+name+"/headers", strings.NewReader(`[{"path":"no-slash","name":"Bad Header","value":"bad\nval"}]`))
			req.Header.Set("Content-Type", "application/json")
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("REST PUT /headers(%s) = %d %s, want 400", name, rec.Code, rec.Body.String())
			}
			assertStaticOnly("REST PUT /headers", rec.Body.String())

			gqlRes = graphql.Do(graphql.Params{
				Schema:         schema,
				Context:        context.Background(),
				RequestString:  `mutation($id: String!) { setStaticHeaders(id: $id, headers: [{path: "no-slash", name: "Bad Header", value: "bad"}]) { id } }`,
				VariableValues: map[string]any{"id": name},
			})
			if len(gqlRes.Errors) == 0 {
				t.Fatalf("GraphQL setStaticHeaders(%s) succeeded, want error", name)
			}
			assertStaticOnly("GraphQL setStaticHeaders", gqlRes.Errors[0].Message)

			mcpRes, mcpText = callMCP("update_static_headers", map[string]any{
				"serviceId": name,
				"headers":   []map[string]any{{"path": "no-slash", "name": "Bad Header", "value": "bad"}},
			})
			if !mcpRes.IsError {
				t.Fatalf("MCP update_static_headers(%s) succeeded, want error", name)
			}
			assertStaticOnly("MCP update_static_headers", mcpText)

			// SetPublishPath & UpdateSettings with invalid publishPath ("", control char).
			for _, badPath := range []string{"", "dist\nrm -rf /"} {
				if _, err := svc.SetPublishPath(context.Background(), name, badPath); !errors.Is(err, core.ErrBadRequest) {
					t.Fatalf("SetPublishPath(%s, %q) = %v, want ErrBadRequest", name, badPath, err)
				} else {
					assertStaticOnly("Service.SetPublishPath", err.Error())
				}
				p := badPath
				if _, err := svc.ApplyServicePatch(context.Background(), name, ServicePatch{PublishPath: &p}); !errors.Is(err, core.ErrBadRequest) {
					t.Fatalf("ApplyServicePatch(%s, publishPath=%q) = %v, want ErrBadRequest", name, badPath, err)
				} else {
					assertStaticOnly("Service.ApplyServicePatch(publishPath)", err.Error())
				}

				patchBody, _ := json.Marshal(map[string]any{"serviceDetails": map[string]any{"publishPath": badPath}})
				rec = httptest.NewRecorder()
				req = httptest.NewRequest(http.MethodPatch, "/v1/services/"+name, strings.NewReader(string(patchBody)))
				req.Header.Set("Content-Type", "application/json")
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("REST PATCH /v1/services/%s (publishPath=%q) = %d %s, want 400", name, badPath, rec.Code, rec.Body.String())
				}
				assertStaticOnly("REST PATCH serviceDetails.publishPath", rec.Body.String())

				gqlRes = graphql.Do(graphql.Params{
					Schema:         schema,
					Context:        context.Background(),
					RequestString:  `mutation($id: String!, $p: String!) { setPublishPath(id: $id, publishPath: $p) { id } }`,
					VariableValues: map[string]any{"id": name, "p": badPath},
				})
				if len(gqlRes.Errors) == 0 {
					t.Fatalf("GraphQL setPublishPath(%s, %q) succeeded, want error", name, badPath)
				}
				assertStaticOnly("GraphQL setPublishPath", gqlRes.Errors[0].Message)

				mcpRes, mcpText = callMCP("update_service", map[string]any{"serviceId": name, "publishPath": badPath})
				if !mcpRes.IsError {
					t.Fatalf("MCP update_service(%s, publishPath=%q) succeeded, want error", name, badPath)
				}
				assertStaticOnly("MCP update_service(publishPath)", mcpText)
			}
		})
	}

	if len(sink.events) != 0 {
		t.Errorf("non-static refusals recorded audit events %+v, want 0", sink.events)
	}

	// Static sites still receive payload validation errors for the same bad inputs.
	if _, err := svc.SetRoutes(context.Background(), "site", []StaticRouteView{{Type: "bogus", Source: "/a", Destination: "/b"}}); !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), "static_site") {
		t.Errorf("static site bad route = %v, want route validation error", err)
	}
	if _, err := svc.SetHeaders(context.Background(), "site", []StaticHeaderView{{Path: "no-slash", Name: "X-Test", Value: "1"}}); !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), "static_site") {
		t.Errorf("static site bad header = %v, want header validation error", err)
	}
	if _, err := svc.SetPublishPath(context.Background(), "site", ""); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "publishPath") {
		t.Errorf("static site empty publishPath = %v, want publishPath validation error", err)
	}
}

// w33/m1109: Bulk static edge-rule writes across GraphQL, direct REST (even
// without OpenAPI middleware), and MCP reject omitted, null, and [null] inputs
// without wiping seeded rules, while explicit [] still clears all rules.
func TestStaticBulkRuleNullWipeRejectionAcrossSurfaces(t *testing.T) {
	seedSite := func(t *testing.T) (*Service, *captureAuditSink, func() *appv1alpha1.App) {
		t.Helper()
		app := sampleStaticApp("site")
		app.Spec.Routes = []appv1alpha1.StaticRoute{{Type: "redirect", Source: "/keep", Destination: "/dest"}}
		app.Spec.Headers = []appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Keep", Value: "1"}}
		svc, cl := newService(nil, app)
		sink := &captureAuditSink{}
		svc.Audit = sink
		return svc, sink, func() *appv1alpha1.App { return getApp(t, cl, "site") }
	}

	t.Run("GraphQL setStaticRoutes and setStaticHeaders reject omitted, null, and [null] and allow []", func(t *testing.T) {
		svc, sink, fetch := seedSite(t)
		schema := mustSchema(t, svc)

		badCases := []struct {
			name string
			doc  string
			vars map[string]any
		}{
			{"routes omitted", `mutation { setStaticRoutes(id: "site") { id } }`, nil},
			{"routes literal null", `mutation { setStaticRoutes(id: "site", routes: null) { id } }`, nil},
			{"routes literal [null]", `mutation { setStaticRoutes(id: "site", routes: [null]) { id } }`, nil},
			{"routes var omitted", `mutation($routes: [StaticRouteInput!]!) { setStaticRoutes(id: "site", routes: $routes) { id } }`, map[string]any{}},
			{"routes var null", `mutation($routes: [StaticRouteInput!]!) { setStaticRoutes(id: "site", routes: $routes) { id } }`, map[string]any{"routes": nil}},
			{"routes var [null]", `mutation($routes: [StaticRouteInput!]!) { setStaticRoutes(id: "site", routes: $routes) { id } }`, map[string]any{"routes": []any{nil}}},
			{"headers omitted", `mutation { setStaticHeaders(id: "site") { id } }`, nil},
			{"headers literal null", `mutation { setStaticHeaders(id: "site", headers: null) { id } }`, nil},
			{"headers literal [null]", `mutation { setStaticHeaders(id: "site", headers: [null]) { id } }`, nil},
			{"headers var omitted", `mutation($headers: [StaticHeaderInput!]!) { setStaticHeaders(id: "site", headers: $headers) { id } }`, map[string]any{}},
			{"headers var null", `mutation($headers: [StaticHeaderInput!]!) { setStaticHeaders(id: "site", headers: $headers) { id } }`, map[string]any{"headers": nil}},
			{"headers var [null]", `mutation($headers: [StaticHeaderInput!]!) { setStaticHeaders(id: "site", headers: $headers) { id } }`, map[string]any{"headers": []any{nil}}},
		}
		for _, tc := range badCases {
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: tc.doc, VariableValues: tc.vars})
			if len(res.Errors) == 0 {
				t.Errorf("%s: expected GraphQL error, got data=%v", tc.name, res.Data)
			}
		}

		// Seeded rules and audit log must be untouched.
		got := fetch()
		if len(got.Spec.Routes) != 1 || got.Spec.Routes[0].Source != "/keep" {
			t.Fatalf("routes wiped after GraphQL null inputs: %+v", got.Spec.Routes)
		}
		if len(got.Spec.Headers) != 1 || got.Spec.Headers[0].Name != "X-Keep" {
			t.Fatalf("headers wiped after GraphQL null inputs: %+v", got.Spec.Headers)
		}
		if len(sink.events) != 0 {
			t.Errorf("rejected GraphQL null calls recorded audit events %+v, want 0", sink.events)
		}

		// Defense-in-depth on direct helper invocation.
		for _, args := range []map[string]any{
			{},
			{"routes": nil},
			{"routes": "not-a-list"},
			{"routes": []any{nil}},
		} {
			if _, err := gqlRouteInputs(args, "routes", true); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("gqlRouteInputs(%v, required=true) = %v, want ErrBadRequest", args, err)
			}
		}
		for _, args := range []map[string]any{
			{},
			{"headers": nil},
			{"headers": "not-a-list"},
			{"headers": []any{nil}},
		} {
			if _, err := gqlHeaderInputs(args, "headers", true); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("gqlHeaderInputs(%v, required=true) = %v, want ErrBadRequest", args, err)
			}
		}
		if _, err := gqlRouteInputs(map[string]any{"routes": []any{nil}}, "routes", false); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("gqlRouteInputs([nil], required=false) = %v, want ErrBadRequest", err)
		}
		if _, err := gqlHeaderInputs(map[string]any{"headers": []any{nil}}, "headers", false); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("gqlHeaderInputs([nil], required=false) = %v, want ErrBadRequest", err)
		}

		// Explicit [] still clears routes and headers.
		res := graphql.Do(graphql.Params{
			Schema:         schema,
			Context:        context.Background(),
			RequestString:  `mutation($routes: [StaticRouteInput!]!) { setStaticRoutes(id: "site", routes: $routes) { routes { source } } }`,
			VariableValues: map[string]any{"routes": []any{}},
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL setStaticRoutes([]) errors: %v", res.Errors)
		}
		res = graphql.Do(graphql.Params{
			Schema:         schema,
			Context:        context.Background(),
			RequestString:  `mutation($headers: [StaticHeaderInput!]!) { setStaticHeaders(id: "site", headers: $headers) { headers { name } } }`,
			VariableValues: map[string]any{"headers": []any{}},
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL setStaticHeaders([]) errors: %v", res.Errors)
		}
		got = fetch()
		if len(got.Spec.Routes) != 0 || len(got.Spec.Headers) != 0 {
			t.Fatalf("explicit [] did not clear rules: routes=%+v headers=%+v", got.Spec.Routes, got.Spec.Headers)
		}
	})

	t.Run("REST direct putRoutes and putHeaders reject null and [null] without OpenAPI middleware and allow []", func(t *testing.T) {
		svc, sink, fetch := seedSite(t)
		mux := http.NewServeMux()
		svc.RegisterREST(mux) // Intentionally unwrapped: tests handler-level defense-in-depth.

		put := func(path, body string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPut, "/v1/services/site"+path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			mux.ServeHTTP(rec, req)
			return rec
		}

		for _, tc := range []struct {
			path string
			body string
			want string
		}{
			{"/routes", "null", "JSON array"},
			{"/routes", "[null]", "type"},
			{"/headers", "null", "JSON array"},
			{"/headers", "[null]", "path"},
		} {
			rec := put(tc.path, tc.body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("direct PUT %s %s = %d %s, want 400 containing %q", tc.path, tc.body, rec.Code, rec.Body.String(), tc.want)
			}
		}

		got := fetch()
		if len(got.Spec.Routes) != 1 || got.Spec.Routes[0].Source != "/keep" || len(got.Spec.Headers) != 1 || got.Spec.Headers[0].Name != "X-Keep" {
			t.Fatalf("rules wiped after direct REST null inputs: routes=%+v headers=%+v", got.Spec.Routes, got.Spec.Headers)
		}
		if len(sink.events) != 0 {
			t.Errorf("rejected REST null calls recorded audit events %+v, want 0", sink.events)
		}

		// Explicit [] clears all rules cleanly.
		if rec := put("/routes", "[]"); rec.Code != http.StatusOK {
			t.Fatalf("direct PUT /routes [] = %d %s, want 200", rec.Code, rec.Body.String())
		}
		if rec := put("/headers", "[]"); rec.Code != http.StatusOK {
			t.Fatalf("direct PUT /headers [] = %d %s, want 200", rec.Code, rec.Body.String())
		}
		got = fetch()
		if len(got.Spec.Routes) != 0 || len(got.Spec.Headers) != 0 {
			t.Fatalf("direct PUT [] did not clear rules: routes=%+v headers=%+v", got.Spec.Routes, got.Spec.Headers)
		}
	})

	t.Run("MCP update_static_routes and update_static_headers reject omitted, null, and [null] and allow []", func(t *testing.T) {
		svc, sink, fetch := seedSite(t)
		callMCP, closeMCP := appsMCPClientRaw(t, svc)
		defer closeMCP()

		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"update_static_routes", map[string]any{"serviceId": "site"}},
			{"update_static_routes", map[string]any{"serviceId": "site", "routes": nil}},
			{"update_static_routes", map[string]any{"serviceId": "site", "routes": []any{nil}}},
			{"update_static_headers", map[string]any{"serviceId": "site"}},
			{"update_static_headers", map[string]any{"serviceId": "site", "headers": nil}},
			{"update_static_headers", map[string]any{"serviceId": "site", "headers": []any{nil}}},
		} {
			res, text := callMCP(tc.tool, tc.args)
			if !res.IsError {
				t.Errorf("MCP %s(%v) succeeded (%s), want error", tc.tool, tc.args, text)
			}
		}

		got := fetch()
		if len(got.Spec.Routes) != 1 || got.Spec.Routes[0].Source != "/keep" || len(got.Spec.Headers) != 1 || got.Spec.Headers[0].Name != "X-Keep" {
			t.Fatalf("rules wiped after MCP null/omitted inputs: routes=%+v headers=%+v", got.Spec.Routes, got.Spec.Headers)
		}
		if len(sink.events) != 0 {
			t.Errorf("rejected MCP null calls recorded audit events %+v, want 0", sink.events)
		}

		// Explicit [] clears all rules cleanly.
		if res, text := callMCP("update_static_routes", map[string]any{"serviceId": "site", "routes": []any{}}); res.IsError {
			t.Fatalf("MCP update_static_routes([]) failed: %s", text)
		}
		if res, text := callMCP("update_static_headers", map[string]any{"serviceId": "site", "headers": []any{}}); res.IsError {
			t.Fatalf("MCP update_static_headers([]) failed: %s", text)
		}
		got = fetch()
		if len(got.Spec.Routes) != 0 || len(got.Spec.Headers) != 0 {
			t.Fatalf("MCP [] did not clear rules: routes=%+v headers=%+v", got.Spec.Routes, got.Spec.Headers)
		}
	})
}

func appsMCPClientRaw(t *testing.T, svc *Service) (func(name string, args map[string]any) (*mcp.CallToolResult, string), func()) {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("mcp server connect: %v", err)
	}
	cl := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	cs, err := cl.Connect(ctx, ct, nil)
	if err != nil {
		_ = ss.Close()
		t.Fatalf("mcp client connect: %v", err)
	}
	call := func(name string, args map[string]any) (*mcp.CallToolResult, string) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("mcp %s transport error: %v", name, err)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res, sb.String()
	}
	return call, func() { _ = cs.Close(); _ = ss.Close() }
}

// TestStaticRuleIdentityParityAcrossSurfaces covers w33/m1111: REST, GraphQL
// (reads and writes), and MCP (list and update tools) return byte-identical
// canonical rte-/hdr- rule IDs and 0-based route priorities — including for
// duplicate rules, across reorders, when addressed by srv- ID / slug / display
// name, when empty ([] not null), and with non-static GraphQL staying null.
func TestStaticRuleIdentityParityAcrossSurfaces(t *testing.T) {
	const canonicalID = "srv-m1111rules0000000a"
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})

	newSite := func(routes []appv1alpha1.StaticRoute, headers []appv1alpha1.StaticHeader) (*Service, http.Handler, graphql.Schema) {
		t.Helper()
		a := sampleStaticApp("tea-a-site")
		a.Namespace = "tea-a"
		a.Labels = map[string]string{
			core.LabelTenant:      "tea-a",
			core.LabelServiceName: "site",
			core.LabelAppID:       canonicalID,
		}
		a.Spec.DisplayName = "Marketing"
		a.Spec.Routes = routes
		a.Spec.Headers = headers

		web := sampleApp("tea-a-web")
		web.Namespace = "tea-a"
		web.Labels = map[string]string{
			core.LabelTenant:      "tea-a",
			core.LabelServiceName: "web",
			core.LabelAppID:       "srv-m1111web000000000a",
		}
		web.Spec.Type = appv1alpha1.TypeWebService

		svc, _ := newTenantService(fakeWorkspace{"id-a": "tea-a"}, a, web)
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		return svc, validated(t, mux), mustSchema(t, svc)
	}

	doREST := func(t *testing.T, h http.Handler, method, service, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/v1/services/"+service+path, strings.NewReader(body))
		req = req.WithContext(ctx)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	restGetRoutes := func(t *testing.T, h http.Handler, service string) []StaticRouteRule {
		t.Helper()
		rec := doREST(t, h, http.MethodGet, service, "/routes", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("REST GET /routes (%s) = %d %s", service, rec.Code, rec.Body.String())
		}
		var rows []routeWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatalf("decode REST routes: %v", err)
		}
		out := make([]StaticRouteRule, len(rows))
		for i, r := range rows {
			if r.Cursor != r.Route.ID {
				t.Fatalf("route cursor %q != id %q", r.Cursor, r.Route.ID)
			}
			out[i] = r.Route
		}
		return out
	}

	restGetHeaders := func(t *testing.T, h http.Handler, service string) []StaticHeaderRule {
		t.Helper()
		rec := doREST(t, h, http.MethodGet, service, "/headers", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("REST GET /headers (%s) = %d %s", service, rec.Code, rec.Body.String())
		}
		var rows []headerWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatalf("decode REST headers: %v", err)
		}
		out := make([]StaticHeaderRule, len(rows))
		for i, r := range rows {
			if r.Cursor != r.Header.ID {
				t.Fatalf("header cursor %q != id %q", r.Cursor, r.Header.ID)
			}
			out[i] = r.Header
		}
		return out
	}

	gqlExec := func(t *testing.T, schema graphql.Schema, query string, vars map[string]any) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{
			Schema:         schema,
			Context:        ctx,
			RequestString:  query,
			VariableValues: vars,
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL errors: %v", res.Errors)
		}
		raw, err := json.Marshal(res.Data)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	decodeInto := func(t *testing.T, v any, dst any) {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
	}

	t.Run("duplicate rules, reorders, name-vs-ID addressing, and cross-surface REST edits", func(t *testing.T) {
		initialRoutes := []appv1alpha1.StaticRoute{
			{Type: "redirect", Source: "/old", Destination: "/new"},
			{Type: "rewrite", Source: "/app/*", Destination: "/index.html"},
			{Type: "redirect", Source: "/old", Destination: "/new"}, // duplicate rule exercises ordinal
		}
		initialHeaders := []appv1alpha1.StaticHeader{
			{Path: "/*", Name: "X-Frame-Options", Value: "DENY"},
			{Path: "/*.css", Name: "Cache-Control", Value: "max-age=60"},
			{Path: "/*", Name: "X-Frame-Options", Value: "DENY"}, // duplicate rule exercises ordinal
		}
		svc, h, schema := newSite(initialRoutes, initialHeaders)
		callMCP, closeMCP := appsMCPClientWithCtx(t, svc, ctx)
		defer closeMCP()

		wantRoutes := restGetRoutes(t, h, canonicalID)
		wantHeaders := restGetHeaders(t, h, canonicalID)
		if len(wantRoutes) != 3 || len(wantHeaders) != 3 {
			t.Fatalf("seeded rules len = %d routes, %d headers; want 3 each", len(wantRoutes), len(wantHeaders))
		}
		if !strings.HasPrefix(wantRoutes[0].ID, "rte-") || !strings.HasPrefix(wantHeaders[0].ID, "hdr-") {
			t.Fatalf("unexpected ID prefixes: route=%q header=%q", wantRoutes[0].ID, wantHeaders[0].ID)
		}
		if wantRoutes[0].ID == wantRoutes[2].ID {
			t.Fatalf("duplicate routes share id %q", wantRoutes[0].ID)
		}
		if wantHeaders[0].ID == wantHeaders[2].ID {
			t.Fatalf("duplicate headers share id %q", wantHeaders[0].ID)
		}
		for i, r := range wantRoutes {
			if r.Priority != i {
				t.Fatalf("wantRoutes[%d].Priority = %d, want %d", i, r.Priority, i)
			}
		}

		// Verify GraphQL reads (service & server) and MCP reads match REST byte-for-byte
		// across canonical srv- ID, slug, and display name.
		for _, form := range []string{canonicalID, "site", "Marketing"} {
			data := gqlExec(t, schema, `query($id: String!) {
				service(id: $id) {
					routes { id type source destination priority }
					headers { id path name value }
				}
				server(id: $id) {
					routes { id type source destination priority }
					headers { id path name value }
				}
			}`, map[string]any{"id": form})
			for _, alias := range []string{"service", "server"} {
				node := data[alias].(map[string]any)
				var gotRoutes []StaticRouteRule
				var gotHeaders []StaticHeaderRule
				decodeInto(t, node["routes"], &gotRoutes)
				decodeInto(t, node["headers"], &gotHeaders)
				if !slices.Equal(gotRoutes, wantRoutes) {
					t.Errorf("GraphQL %s(id:%q).routes = %+v, want %+v", alias, form, gotRoutes, wantRoutes)
				}
				if !slices.Equal(gotHeaders, wantHeaders) {
					t.Errorf("GraphQL %s(id:%q).headers = %+v, want %+v", alias, form, gotHeaders, wantHeaders)
				}
			}

			mcpRawRoutes := callMCP("list_static_routes", map[string]any{"serviceId": form})
			if first, ok := mcpRawRoutes.(map[string]any)["routes"].([]any)[0].(map[string]any); !ok {
				t.Fatalf("MCP list_static_routes(%q) first item unexpected shape: %#v", form, mcpRawRoutes)
			} else if _, hasPrio := first["priority"]; !hasPrio {
				t.Errorf("MCP list_static_routes(%q)[0] omitted priority key for priority 0: %#v", form, first)
			}
			var mcpRoutes struct {
				Routes []StaticRouteRule `json:"routes"`
			}
			decodeInto(t, mcpRawRoutes, &mcpRoutes)
			if !slices.Equal(mcpRoutes.Routes, wantRoutes) {
				t.Errorf("MCP list_static_routes(%q) = %+v, want %+v", form, mcpRoutes.Routes, wantRoutes)
			}

			var mcpHeaders struct {
				Headers []StaticHeaderRule `json:"headers"`
			}
			decodeInto(t, callMCP("list_static_headers", map[string]any{"serviceId": form}), &mcpHeaders)
			if !slices.Equal(mcpHeaders.Headers, wantHeaders) {
				t.Errorf("MCP list_static_headers(%q) = %+v, want %+v", form, mcpHeaders.Headers, wantHeaders)
			}
		}

		// Reorder via GraphQL setStaticRoutes (moving the rewrite to index 0) using slug;
		// IDs must follow their rules while priority shifts to the new 0-based index.
		reorderedInput := []any{
			map[string]any{"type": "rewrite", "source": "/app/*", "destination": "/index.html"},
			map[string]any{"type": "redirect", "source": "/old", "destination": "/new"},
			map[string]any{"type": "redirect", "source": "/old", "destination": "/new"},
		}
		gqlWrite := gqlExec(t, schema, `mutation($id: String!, $routes: [StaticRouteInput!]!) {
			setStaticRoutes(id: $id, routes: $routes) {
				routes { id type source destination priority }
			}
		}`, map[string]any{"id": "site", "routes": reorderedInput})
		var afterGQLReorder []StaticRouteRule
		decodeInto(t, gqlWrite["setStaticRoutes"].(map[string]any)["routes"], &afterGQLReorder)

		wantReordered := []StaticRouteRule{
			{ID: wantRoutes[1].ID, Type: "rewrite", Source: "/app/*", Destination: "/index.html", Priority: 0},
			{ID: wantRoutes[0].ID, Type: "redirect", Source: "/old", Destination: "/new", Priority: 1},
			{ID: wantRoutes[2].ID, Type: "redirect", Source: "/old", Destination: "/new", Priority: 2},
		}
		if !slices.Equal(afterGQLReorder, wantReordered) {
			t.Fatalf("GraphQL setStaticRoutes reorder = %+v, want %+v", afterGQLReorder, wantReordered)
		}
		if got := restGetRoutes(t, h, canonicalID); !slices.Equal(got, wantReordered) {
			t.Fatalf("REST GET /routes after GraphQL reorder = %+v, want %+v", got, wantReordered)
		}

		// MCP update_static_routes addressed by display name returns identical canonical IDs/priorities.
		var mcpUpdateRoutes struct {
			Routes []StaticRouteRule `json:"routes"`
		}
		decodeInto(t, callMCP("update_static_routes", map[string]any{
			"serviceId": "Marketing",
			"routes":    reorderedInput,
		}), &mcpUpdateRoutes)
		if !slices.Equal(mcpUpdateRoutes.Routes, wantReordered) {
			t.Fatalf("MCP update_static_routes(Marketing) = %+v, want %+v", mcpUpdateRoutes.Routes, wantReordered)
		}

		// Reorder headers via GraphQL setStaticHeaders and verify MCP update_static_headers matches REST.
		reorderedHeadersInput := []any{
			map[string]any{"path": "/*.css", "name": "Cache-Control", "value": "max-age=60"},
			map[string]any{"path": "/*", "name": "X-Frame-Options", "value": "DENY"},
			map[string]any{"path": "/*", "name": "X-Frame-Options", "value": "DENY"},
		}
		gqlHdrWrite := gqlExec(t, schema, `mutation($id: String!, $headers: [StaticHeaderInput!]!) {
			setStaticHeaders(id: $id, headers: $headers) {
				headers { id path name value }
			}
		}`, map[string]any{"id": "Marketing", "headers": reorderedHeadersInput})
		var afterGQLHdr []StaticHeaderRule
		decodeInto(t, gqlHdrWrite["setStaticHeaders"].(map[string]any)["headers"], &afterGQLHdr)
		wantReorderedHdrs := []StaticHeaderRule{wantHeaders[1], wantHeaders[0], wantHeaders[2]}
		if !slices.Equal(afterGQLHdr, wantReorderedHdrs) {
			t.Fatalf("GraphQL setStaticHeaders reorder = %+v, want %+v", afterGQLHdr, wantReorderedHdrs)
		}

		var mcpUpdateHeaders struct {
			Headers []StaticHeaderRule `json:"headers"`
		}
		decodeInto(t, callMCP("update_static_headers", map[string]any{
			"serviceId": "site",
			"headers":   reorderedHeadersInput,
		}), &mcpUpdateHeaders)
		if !slices.Equal(mcpUpdateHeaders.Headers, wantReorderedHdrs) {
			t.Fatalf("MCP update_static_headers(site) = %+v, want %+v", mcpUpdateHeaders.Headers, wantReorderedHdrs)
		}
		if got := restGetHeaders(t, h, canonicalID); !slices.Equal(got, wantReorderedHdrs) {
			t.Fatalf("REST GET /headers after reorder = %+v, want %+v", got, wantReorderedHdrs)
		}

		// Rule IDs obtained from GraphQL and MCP work directly with REST single-rule PATCH/DELETE.
		gqlRouteID := afterGQLReorder[0].ID
		rec := doREST(t, h, http.MethodPatch, canonicalID, "/routes/"+gqlRouteID, `{"priority":2}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("REST PATCH using GraphQL route ID %s = %d %s", gqlRouteID, rec.Code, rec.Body.String())
		}
		var moved StaticRouteRule
		if err := json.Unmarshal(rec.Body.Bytes(), &moved); err != nil || moved.ID != gqlRouteID || moved.Priority != 2 {
			t.Fatalf("REST PATCH body = %s, want id=%s priority=2", rec.Body.String(), gqlRouteID)
		}

		mcpRouteID := mcpUpdateRoutes.Routes[1].ID
		if rec := doREST(t, h, http.MethodDelete, canonicalID, "/routes/"+mcpRouteID, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("REST DELETE using MCP route ID %s = %d %s", mcpRouteID, rec.Code, rec.Body.String())
		}

		mcpHeaderID := mcpUpdateHeaders.Headers[0].ID
		if rec := doREST(t, h, http.MethodDelete, canonicalID, "/headers/"+mcpHeaderID, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("REST DELETE using MCP header ID %s = %d %s", mcpHeaderID, rec.Code, rec.Body.String())
		}

		gqlHeaderID := afterGQLHdr[1].ID
		if rec := doREST(t, h, http.MethodDelete, canonicalID, "/headers/"+gqlHeaderID, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("REST DELETE using GraphQL header ID %s = %d %s", gqlHeaderID, rec.Code, rec.Body.String())
		}
	})

	t.Run("empty rule lists serialize as [] and non-static GraphQL stays null", func(t *testing.T) {
		svc, h, schema := newSite(nil, nil)
		callMCP, closeMCP := appsMCPClientWithCtx(t, svc, ctx)
		defer closeMCP()

		// REST GET/PUT serialize empty lists as [].
		for _, tc := range []struct {
			method, path, body string
		}{
			{http.MethodGet, "/routes", ""},
			{http.MethodPut, "/routes", "[]"},
			{http.MethodGet, "/headers", ""},
			{http.MethodPut, "/headers", "[]"},
		} {
			rec := doREST(t, h, tc.method, canonicalID, tc.path, tc.body)
			if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
				t.Errorf("REST %s %s = %d %q, want 200 []", tc.method, tc.path, rec.Code, rec.Body.String())
			}
		}

		// GraphQL reads and writes on an empty static site serialize as [] (not null),
		// while a non-static service returns null for both fields.
		data := gqlExec(t, schema, `{
			site: service(id: "site") { routes { id priority } headers { id } }
			web: service(id: "web") { routes { id priority } headers { id } }
		}`, nil)
		siteNode := data["site"].(map[string]any)
		if routes, ok := siteNode["routes"].([]any); !ok || len(routes) != 0 {
			t.Errorf("GraphQL empty static site routes = %#v, want empty []", siteNode["routes"])
		}
		if headers, ok := siteNode["headers"].([]any); !ok || len(headers) != 0 {
			t.Errorf("GraphQL empty static site headers = %#v, want empty []", siteNode["headers"])
		}
		webNode := data["web"].(map[string]any)
		if webNode["routes"] != nil {
			t.Errorf("GraphQL non-static routes = %#v, want null", webNode["routes"])
		}
		if webNode["headers"] != nil {
			t.Errorf("GraphQL non-static headers = %#v, want null", webNode["headers"])
		}

		mutData := gqlExec(t, schema, `mutation {
			r: setStaticRoutes(id: "site", routes: []) { routes { id priority } }
			h: setStaticHeaders(id: "site", headers: []) { headers { id } }
		}`, nil)
		if routes, ok := mutData["r"].(map[string]any)["routes"].([]any); !ok || len(routes) != 0 {
			t.Errorf("GraphQL setStaticRoutes([]) = %#v, want empty []", mutData["r"])
		}
		if headers, ok := mutData["h"].(map[string]any)["headers"].([]any); !ok || len(headers) != 0 {
			t.Errorf("GraphQL setStaticHeaders([]) = %#v, want empty []", mutData["h"])
		}

		// MCP list and update serialize empty arrays as [] (never null).
		for _, tc := range []struct {
			tool string
			args map[string]any
			key  string
		}{
			{"list_static_routes", map[string]any{"serviceId": "site"}, "routes"},
			{"update_static_routes", map[string]any{"serviceId": "site", "routes": []any{}}, "routes"},
			{"list_static_headers", map[string]any{"serviceId": "site"}, "headers"},
			{"update_static_headers", map[string]any{"serviceId": "site", "headers": []any{}}, "headers"},
		} {
			raw, err := json.Marshal(callMCP(tc.tool, tc.args))
			if err != nil {
				t.Fatal(err)
			}
			var decoded map[string]any
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatal(err)
			}
			if list, ok := decoded[tc.key].([]any); !ok || len(list) != 0 {
				t.Errorf("MCP %s = %s, want %q: []", tc.tool, raw, tc.key)
			}
		}
	})
}

// TestRESTListHeadersNameFilterCaseInsensitive covers w33/m1111: REST
// GET /v1/services/{id}/headers?name= compares HTTP header names
// case-insensitively per RFC 9110 §5.1 while preserving exact stored casing,
// canonical IDs, cursor paging, and case-sensitive ?path= / ?value= matching.
func TestRESTListHeadersNameFilterCaseInsensitive(t *testing.T) {
	app := sampleStaticApp("site")
	app.Spec.Headers = []appv1alpha1.StaticHeader{
		{Path: "/assets/*", Name: "Cache-Control", Value: "public, max-age=31536000"},
		{Path: "/*", Name: "X-Frame-Options", Value: "DENY"},
		{Path: "/*.css", Name: "Cache-Control", Value: "max-age=60"},
		{Path: "/*", Name: "X-Custom-Mixed", Value: "CaseSensitiveVal"},
	}
	svc, _ := newService(nil, app)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	h := validated(t, mux)

	get := func(query string) []headerWithCursor {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/site/headers"+query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /headers%s = %d %s, want 200", query, rec.Code, rec.Body.String())
		}
		var rows []headerWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatalf("decode GET /headers%s (%s): %v", query, rec.Body.String(), err)
		}
		return rows
	}

	all := get("")
	if len(all) != 4 {
		t.Fatalf("all headers len = %d, want 4", len(all))
	}

	// Single-name queries in lowercase, uppercase, and mixed case all match both Cache-Control rules
	// with their original stored casing and canonical IDs intact.
	for _, query := range []string{"?name=cache-control", "?name=CACHE-CONTROL", "?name=CaChE-cOnTrOl"} {
		got := get(query)
		if len(got) != 2 || got[0].Header.ID != all[0].Header.ID || got[1].Header.ID != all[2].Header.ID {
			t.Errorf("GET /headers%s = %+v, want [%s, %s]", query, got, all[0].Header.ID, all[2].Header.ID)
		}
		for _, row := range got {
			if row.Header.Name != "Cache-Control" {
				t.Errorf("GET /headers%s returned Name=%q, want preserved Cache-Control", query, row.Header.Name)
			}
		}
	}

	// Multi-value queries (both repeated keys and Render's comma-separated explode=false form).
	for _, tc := range []struct {
		query   string
		wantIDs []string
	}{
		{"?name=cache-control&name=x-frame-options", []string{all[0].Header.ID, all[1].Header.ID, all[2].Header.ID}},
		{"?name=CACHE-CONTROL,x-frame-options", []string{all[0].Header.ID, all[1].Header.ID, all[2].Header.ID}},
		{"?name=x-custom-mixed&name=X-FRAME-OPTIONS", []string{all[1].Header.ID, all[3].Header.ID}},
	} {
		got := get(tc.query)
		gotIDs := make([]string, len(got))
		for i, row := range got {
			gotIDs[i] = row.Header.ID
		}
		if !slices.Equal(gotIDs, tc.wantIDs) {
			t.Errorf("GET /headers%s IDs = %v, want %v", tc.query, gotIDs, tc.wantIDs)
		}
	}

	// Non-matching name returns JSON [] (never null).
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/site/headers?name=x-does-not-exist", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("non-matching ?name= = %d %q, want 200 []", rec.Code, rec.Body.String())
	}

	// ?path= and ?value= stay case-sensitive while combining cleanly with case-insensitive ?name=.
	if got := get("?path=/Assets/*"); len(got) != 0 {
		t.Errorf("?path=/Assets/* = %+v, want empty (path filter stays case-sensitive)", got)
	}
	if got := get("?value=casesensitiveval"); len(got) != 0 {
		t.Errorf("?value=casesensitiveval = %+v, want empty (value filter stays case-sensitive)", got)
	}
	if got := get("?value=MAX-AGE=60"); len(got) != 0 {
		t.Errorf("?value=MAX-AGE=60 = %+v, want empty (value filter stays case-sensitive)", got)
	}
	if got := get("?path=/*.css&name=cache-control&value=max-age=60"); len(got) != 1 || got[0].Header.ID != all[2].Header.ID {
		t.Errorf("combined exact path/value + lowercase name = %+v, want %s", got, all[2].Header.ID)
	}
	if got := get("?name=x-custom-mixed&value=CaseSensitiveVal"); len(got) != 1 || got[0].Header.ID != all[3].Header.ID {
		t.Errorf("lowercase name + exact value = %+v, want %s", got, all[3].Header.ID)
	}

	// Cursor paging combined with case-insensitive ?name=.
	page1 := get("?name=cache-control&limit=1")
	if len(page1) != 1 || page1[0].Header.ID != all[0].Header.ID || page1[0].Cursor != all[0].Header.ID {
		t.Fatalf("page1 = %+v, want %s", page1, all[0].Header.ID)
	}
	page2 := get("?name=CACHE-CONTROL&limit=1&cursor=" + page1[0].Cursor)
	if len(page2) != 1 || page2[0].Header.ID != all[2].Header.ID || page2[0].Cursor != all[2].Header.ID {
		t.Fatalf("page2 = %+v, want %s", page2, all[2].Header.ID)
	}
	page3 := get("?name=cache-control&limit=1&cursor=" + page2[0].Cursor)
	if len(page3) != 0 {
		t.Fatalf("page3 = %+v, want empty", page3)
	}
}
