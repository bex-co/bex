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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func sampleStaticApp(name string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: appv1alpha1.AppSpec{
			Type:        appv1alpha1.TypeStaticSite,
			Repo:        "https://github.com/acme/site",
			PublishPath: "dist",
			Expose:      true,
			Routes:      []appv1alpha1.StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
			Headers:     []appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Frame-Options", Value: "DENY"}},
		},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, URL: "https://" + name + ".onbex.co"},
	}
}

func TestCreateStaticSite(t *testing.T) {
	svc, cl := newService(nil)
	v, err := svc.Create(context.Background(), CreateRequest{
		Name:        "site",
		Type:        appv1alpha1.TypeStaticSite,
		Repo:        "https://github.com/acme/site",
		PublishPath: "dist",
		Routes:      []StaticRouteView{{Type: "redirect", Source: "/old", Destination: "/new"}},
		Headers:     []StaticHeaderView{{Path: "/*", Name: "X-Foo", Value: "bar"}},
	})
	if err != nil {
		t.Fatalf("Create static_site: %v", err)
	}
	if v.Type != appv1alpha1.TypeStaticSite || v.PublishPath != "dist" {
		t.Errorf("view = %+v, want static_site with publishPath dist", v)
	}
	if len(v.Routes) != 1 || v.Routes[0].Destination != "/new" {
		t.Errorf("routes = %+v", v.Routes)
	}
	a := getApp(t, cl, "site")
	if a.Spec.Type != appv1alpha1.TypeStaticSite || a.Spec.PublishPath != "dist" {
		t.Errorf("spec = %+v", a.Spec)
	}
	// A static site is exposed at the platform hostname like a web service.
	if !a.Spec.Expose {
		t.Errorf("static site should set spec.expose")
	}
	if len(a.Spec.Headers) != 1 || a.Spec.Headers[0].Name != "X-Foo" {
		t.Errorf("headers = %+v", a.Spec.Headers)
	}
}

func TestCreateStaticSiteRequiresPublishPath(t *testing.T) {
	svc, _ := newService(nil)
	_, err := svc.Create(context.Background(), CreateRequest{
		Name: "site", Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/acme/site",
	})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("missing publishPath => ErrBadRequest, got %v", err)
	}
}

func TestPublishPathRejectedForNonStatic(t *testing.T) {
	svc, _ := newService(nil)
	_, err := svc.Create(context.Background(), CreateRequest{
		Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx:1", PublishPath: "dist",
	})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("publishPath on web_service => ErrBadRequest, got %v", err)
	}
}

func TestCreateStaticSiteValidatesRoutes(t *testing.T) {
	svc, _ := newService(nil)
	_, err := svc.Create(context.Background(), CreateRequest{
		Name: "site", Type: appv1alpha1.TypeStaticSite, Repo: "r", PublishPath: "dist",
		Routes: []StaticRouteView{{Type: "bogus", Source: "/a", Destination: "/b"}},
	})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("bad route type => ErrBadRequest, got %v", err)
	}
}

func TestSetRoutesAndHeaders(t *testing.T) {
	svc, cl := newService(nil, sampleStaticApp("site"))
	ctx := context.Background()

	v, err := svc.SetRoutes(ctx, "site", []StaticRouteView{
		{Type: "redirect", Source: "/a", Destination: "/b"},
		{Type: "rewrite", Source: "/*", Destination: "/index.html"},
	})
	if err != nil {
		t.Fatalf("SetRoutes: %v", err)
	}
	if len(v.Routes) != 2 || v.Routes[0].Type != "redirect" {
		t.Errorf("routes = %+v", v.Routes)
	}
	if got := getApp(t, cl, "site").Spec.Routes; len(got) != 2 {
		t.Errorf("spec.routes len = %d, want 2", len(got))
	}

	if _, err := svc.SetHeaders(ctx, "site", []StaticHeaderView{{Path: "/*", Name: "X-A", Value: "1"}}); err != nil {
		t.Fatalf("SetHeaders: %v", err)
	}
	_, hs, err := svc.ListHeaders(ctx, "site")
	if err != nil || len(hs) != 1 || hs[0].Name != "X-A" {
		t.Fatalf("ListHeaders: %v %+v", err, hs)
	}
}

func TestSetRoutesRejectedForNonStatic(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	_, err := svc.SetRoutes(context.Background(), "web", []StaticRouteView{{Type: "redirect", Source: "/a", Destination: "/b"}})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("SetRoutes on web_service => ErrBadRequest, got %v", err)
	}
}

func TestSetPublishPath(t *testing.T) {
	svc, cl := newService(nil, sampleStaticApp("site"))
	if _, err := svc.SetPublishPath(context.Background(), "site", "build"); err != nil {
		t.Fatalf("SetPublishPath: %v", err)
	}
	a := getApp(t, cl, "site")
	if a.Spec.PublishPath != "build" {
		t.Errorf("publishPath = %q, want build", a.Spec.PublishPath)
	}
	// Republish is forced by bumping restartedAt.
	if a.Spec.RestartedAt == "" {
		t.Errorf("SetPublishPath should bump restartedAt to republish")
	}
}

// round-5 finding 11: the content/security setters must reject open-redirect and
// header-injection payloads a bare "/" prefix would otherwise let through, while
// still accepting legitimate values.
func TestStaticSetterValidationHardening(t *testing.T) {
	for _, dest := range []string{"//evil.com", `/\evil.com`, "/ok\r\nSet-Cookie: x"} {
		if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/a", Destination: dest}}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("redirect dest %q => ErrBadRequest, got %v", dest, err)
		}
	}
	if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/a", Destination: "/b/c"}}); err != nil {
		t.Errorf("clean local redirect must pass, got %v", err)
	}
	if err := validateHeaders([]StaticHeaderView{{Path: "/*", Name: "X Bad", Value: "1"}}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("malformed header name => ErrBadRequest, got %v", err)
	}
	if err := validateHeaders([]StaticHeaderView{{Path: "/*", Name: "X-A", Value: "a\r\nX-Injected: 1"}}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("CRLF header value => ErrBadRequest, got %v", err)
	}
	// w4/204: framing and hop-by-hop names are the server's; Content-Length: 1
	// took a whole site down. Content-Type/Encoding stay legitimate overrides.
	for _, name := range []string{"Content-Length", "transfer-encoding", "Connection", "Keep-Alive", "Upgrade", "TE", "Trailer", "Proxy-Connection"} {
		if err := validateHeaders([]StaticHeaderView{{Path: "/*", Name: name, Value: "1"}}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), name) {
			t.Errorf("reserved header %q => %v, want a 400 naming it", name, err)
		}
	}
	for _, name := range []string{"Content-Type", "Content-Encoding", "Cache-Control"} {
		if err := validateHeaders([]StaticHeaderView{{Path: "/*", Name: name, Value: "x"}}); err != nil {
			t.Errorf("override header %q must pass, got %v", name, err)
		}
	}
	if err := validateHeaders([]StaticHeaderView{{Path: "/*", Name: "Content-Security-Policy", Value: "default-src 'self'"}}); err != nil {
		t.Errorf("valid security header must pass, got %v", err)
	}
	if err := validatePublishPath("dist\nrm -rf /"); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("control-char publishPath => ErrBadRequest, got %v", err)
	}
	// Absolute paths stay valid — an image-backed site serves a known in-image dir.
	if err := validatePublishPath("/usr/share/nginx/html"); err != nil {
		t.Errorf("absolute image publishPath must pass, got %v", err)
	}
}

// codex-security round 12, finding 3: routes/headers are durable per-site rule
// state the shared static server linearly scans on every public request, so an
// over-budget list is a clean 400 across every surface — and the caps mirror
// the CRD schema's MaxItems/MaxLength so a hand-applied CR is bounded too.
func TestStaticEdgeRuleBudgets(t *testing.T) {
	tooManyRoutes := make([]StaticRouteView, maxStaticRoutes+1)
	for i := range tooManyRoutes {
		tooManyRoutes[i] = StaticRouteView{Type: "redirect", Source: "/a", Destination: "/b"}
	}
	if err := validateRoutes(tooManyRoutes); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("routes over cap => ErrBadRequest, got %v", err)
	}
	tooManyHeaders := make([]StaticHeaderView, maxStaticHeaders+1)
	for i := range tooManyHeaders {
		tooManyHeaders[i] = StaticHeaderView{Path: "/*", Name: "X-A", Value: "1"}
	}
	if err := validateHeaders(tooManyHeaders); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("headers over cap => ErrBadRequest, got %v", err)
	}
	long := strings.Repeat("a", maxStaticPathLen+1)
	if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/" + long, Destination: "/b"}}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("oversized route source => ErrBadRequest, got %v", err)
	}
	if err := validateHeaders([]StaticHeaderView{{Path: "/*", Name: "X-" + strings.Repeat("a", maxStaticHeaderNameLen), Value: "1"}}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("oversized header name => ErrBadRequest, got %v", err)
	}
	if err := validateHeaders([]StaticHeaderView{{Path: "/*", Name: "X-A", Value: strings.Repeat("a", maxStaticHeaderValueLen+1)}}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("oversized header value => ErrBadRequest, got %v", err)
	}
	// At-cap lists still pass — the budget bounds, it does not shave.
	atCapRoutes := tooManyRoutes[:maxStaticRoutes]
	if err := validateRoutes(atCapRoutes); err != nil {
		t.Errorf("routes at cap must pass, got %v", err)
	}
}

func TestRESTCreateStaticSite(t *testing.T) {
	svc, _ := newService(nil)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	body := `{"name":"site","type":"static_site","repo":"https://github.com/acme/site",
		"serviceDetails":{"publishPath":"dist"},
		"routes":[{"type":"rewrite","source":"/*","destination":"/index.html"}]}`
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create static_site => 201, got %d: %s", rec.Code, rec.Body)
	}
	var got serviceAndDeploy
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// publishPath is nested under serviceDetails, matching Render.
	if got.Service.ServiceDetails["publishPath"] != "dist" {
		t.Errorf("serviceDetails.publishPath = %v, want dist", got.Service.ServiceDetails["publishPath"])
	}
}

func TestRESTPutRoutesAndHeaders(t *testing.T) {
	svc, _ := newService(nil, sampleStaticApp("site"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// PUT /routes replaces the whole list.
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("PUT", "/v1/services/site/routes",
		strings.NewReader(`[{"type":"redirect","source":"/x","destination":"/y"}]`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT routes => 200, got %d: %s", rec.Code, rec.Body)
	}
	var routes []StaticRouteView
	if err := json.Unmarshal(rec.Body.Bytes(), &routes); err != nil {
		t.Fatalf("decode routes: %v", err)
	}
	if len(routes) != 1 || routes[0].Source != "/x" {
		t.Errorf("routes = %+v", routes)
	}

	// GET /headers reads them back.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/site/headers", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET headers => 200, got %d", rec.Code)
	}
}

func TestGraphQLCreateStaticSiteAndSetRoutes(t *testing.T) {
	svc, cl := newService(nil, sampleStaticApp("site"))
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	// The service query exposes publishPath/routes/headers.
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{
		service(id:"site"){ type publishPath routes{ type source destination } headers{ name value } }
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("query errors: %v", res.Errors)
	}

	// setStaticRoutes replaces the routes.
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `mutation {
		setStaticRoutes(id:"site", routes:[{type:"redirect",source:"/a",destination:"/b"}]) {
			routes { source }
		}
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("mutation errors: %v", res.Errors)
	}
	if got := getApp(t, cl, "site").Spec.Routes; len(got) != 1 || got[0].Source != "/a" {
		t.Errorf("spec.routes = %+v after setStaticRoutes", got)
	}
}

func TestToRenderServiceStaticDetails(t *testing.T) {
	rs := toRenderService(view(sampleStaticApp("site")))
	if rs.Type != appv1alpha1.TypeStaticSite {
		t.Errorf("type = %q, want static_site", rs.Type)
	}
	if rs.ServiceDetails["publishPath"] != "dist" {
		t.Errorf("serviceDetails.publishPath = %v, want dist", rs.ServiceDetails["publishPath"])
	}
}

// A redirect may name a fixed external http(s) host, as on Render, and so may a
// rewrite when the host is public (w8/184); no capture or placeholder can reach
// the host (w8/162).
func TestValidateRoutesNamedPlaceholders(t *testing.T) {
	for _, r := range []StaticRouteView{
		{Type: "redirect", Source: "/blog/posts/:postid", Destination: "/blog/:postid"},
		{Type: "redirect", Source: "/updates/:month/:year", Destination: "/changelog/:year/:month"},
		{Type: "rewrite", Source: "/item/:id", Destination: "/other.html"},
		{Type: "redirect", Source: "/combo/:id/*", Destination: "https://example.com/c/:id/*"},
		{Type: "redirect", Source: "/a:b", Destination: "/literal"},
	} {
		if err := validateRoutes([]StaticRouteView{r}); err != nil {
			t.Errorf("valid placeholder route %+v refused: %v", r, err)
		}
	}
	for _, tc := range []struct {
		route StaticRouteView
		want  string
	}{
		{StaticRouteView{Type: "redirect", Source: "/a/:x", Destination: "/b/:y"}, ":y"},
		{StaticRouteView{Type: "redirect", Source: "/a/:x/:x", Destination: "/b/:x"}, ":x"},
		{StaticRouteView{Type: "redirect", Source: "/a/:x", Destination: "https://example.com/b/:y"}, ":y"},
	} {
		err := validateRoutes([]StaticRouteView{tc.route})
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "routes[0]") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("route %+v => %v, want 400 naming routes[0] and %s", tc.route, err, tc.want)
		}
	}
}

// Render's "*" works anywhere in a source and a destination (w4/m698), so
// every writer saves such a rule as written, and a ":name" beside a "*" is
// still checked against the source.
func TestValidateRoutesAcceptsRenderWildcards(t *testing.T) {
	for _, r := range []StaticRouteView{
		{Type: "redirect", Source: "/blog*", Destination: "/posts*"},
		{Type: "redirect", Source: "/old-*", Destination: "/new-*"},
		{Type: "rewrite", Source: "/*/feed", Destination: "/feeds/*.xml"},
		{Type: "rewrite", Source: "/*.html", Destination: "/*/"},
		{Type: "rewrite", Source: "/guides/*", Destination: "/*/index.html"},
		{Type: "redirect", Source: "/*/:id", Destination: "/items/:id/*"},
		{Type: "redirect", Source: "/*/x/*", Destination: "https://cdn.example.com/*/y/*"},
	} {
		if err := validateRoutes([]StaticRouteView{r}); err != nil {
			t.Errorf("wildcard route %+v refused: %v", r, err)
		}
	}
	err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/*/:id", Destination: "/items/:other/*"}})
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), ":other") {
		t.Errorf("undeclared :other beside a * => %v, want a 400 naming it", err)
	}
}

// w21/043: a rule path's budget is bytes, as len() counts it, and the message
// says so: 701 Chinese characters are 2101 bytes. The dashboard row counts the
// same way, so the two agree on which rules fit.
func TestStaticRulePathBudgetIsBytes(t *testing.T) {
	atBudget := "/" + strings.Repeat("a", maxStaticPathLen-1)
	chinese := "/" + strings.Repeat("中", 700)
	if len([]rune(chinese)) != 701 || len(chinese) <= maxStaticPathLen {
		t.Fatalf("fixture: %d characters, %d bytes", len([]rune(chinese)), len(chinese))
	}
	if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: atBudget, Destination: atBudget}}); err != nil {
		t.Fatalf("a rule at the budget refused: %v", err)
	}
	if err := validateHeaders([]StaticHeaderView{{Path: atBudget, Name: "X-A", Value: "1"}}); err != nil {
		t.Fatalf("a header path at the budget refused: %v", err)
	}
	for name, err := range map[string]error{
		"source":      validateRoutes([]StaticRouteView{{Type: "redirect", Source: chinese, Destination: "/x"}}),
		"destination": validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/x", Destination: chinese}}),
		"external":    validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/x", Destination: "https://example.org" + chinese}}),
		"header path": validateHeaders([]StaticHeaderView{{Path: chinese, Name: "X-A", Value: "1"}}),
	} {
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "must not exceed 2048 bytes") {
			t.Errorf("%s over the byte budget => %v, want a 400 saying 2048 bytes", name, err)
		}
	}
}

func TestValidateRoutesExternalRedirect(t *testing.T) {
	for _, dest := range []string{"https://cdn.example.com/maps/*", "http://example.org", "https://example.org:8443/new?x=1", "HTTPS://Example.org/x"} {
		if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/a/*", Destination: dest}}); err != nil {
			t.Errorf("redirect to %q refused: %v", dest, err)
		}
	}
	for _, dest := range []string{
		"https://*.example.com/x", "https://:splat/x", "https://:443/x",
		"https://example.com:0/new", "https://example.com:99999/new",
		"https://user@host.example/x", "https:///x", "https://host.example/\x01", `https://host.example\@evil/x`, "ftp://host.example/x", "//host/x",
	} {
		if err := validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/a", Destination: dest}}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("redirect to %q accepted: %v", dest, err)
		}
	}
}

// w8/184: an external rewrite is accepted for a public host and refused for any
// literal host that can never be public.
func TestValidateRoutesExternalRewrite(t *testing.T) {
	for _, dest := range []string{"https://api.example.com/api/*", "https://api.example.com:8443/v1/:splat", "http://203.0.114.7/x", "https://service-x.onbex.co/*"} {
		if err := validateRoutes([]StaticRouteView{{Type: "rewrite", Source: "/api/*", Destination: dest}}); err != nil {
			t.Errorf("rewrite to %q refused: %v", dest, err)
		}
	}
	for _, dest := range []string{
		"http://10.0.0.1/*", "http://127.0.0.1/*", "http://169.254.169.254/latest/*", "http://192.168.1.2/*", "http://100.64.0.1/*",
		"http://localhost/*", "http://app.localhost/*", "http://bex-api/*", "http://bex-api.bex-system.svc/*",
		"http://kubernetes.default.svc.cluster.local/*", "https://printer.local/*", "https://db.internal/*",
		"https://*.example.com/x", "https://user@host.example/x",
		"https://:443/api/*", "https://example.com:0/api/*", "https://example.com:99999/api/*",
	} {
		err := validateRoutes([]StaticRouteView{{Type: "rewrite", Source: "/api/*", Destination: dest}})
		if !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("rewrite to %q accepted: %v", dest, err)
		}
	}
}

func TestParseMaintenanceURIRejectsInvalidPorts(t *testing.T) {
	if u, err := parseMaintenanceURI("https://example.com:8443/maint"); err != nil || u == nil {
		t.Fatalf("parseMaintenanceURI valid port = %v, %v", u, err)
	}
	for _, raw := range []string{
		"https://:443/maint",
		"https://example.com:0/maint",
		"https://example.com:65536/maint",
		"https://example.com:99999/maint",
	} {
		if _, err := parseMaintenanceURI(raw); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("parseMaintenanceURI(%q) = %v, want ErrBadRequest", raw, err)
		}
	}
}

func TestValidateHeadersSetCookieDomainWhitespace(t *testing.T) {
	rejected := []string{
		"qa=1; Domain=onbex.co",
		"qa=1; Domain = onbex.co",
		"qa=1; Domain\t=onbex.co",
		"qa=1; Domain\t= onbex.co",
		"qa=1; domain = .onbex.co",
		"qa=1; Path=/; Domain = onbex.co",
		"qa=1; \t DoMaIn \t = onbex.co",
	}
	for _, value := range rejected {
		err := validateHeaders([]StaticHeaderView{{Path: "/*", Name: "Set-Cookie", Value: value}})
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "Domain") {
			t.Errorf("Set-Cookie %q => %v, want ErrBadRequest mentioning Domain", value, err)
		}
	}
	accepted := []string{
		"a=1; Path=/; HttpOnly; SameSite=Lax",
		"domain=1; Path=/",
		"domain = 1",
		"a=1; Path=/domain=onbex.co",
		"a=1; X-Domain = onbex.co",
	}
	for _, value := range accepted {
		if err := validateHeaders([]StaticHeaderView{{Path: "/*", Name: "Set-Cookie", Value: value}}); err != nil {
			t.Errorf("host-only Set-Cookie %q must pass, got %v", value, err)
		}
	}
}

func TestSetCookieDomainWhitespaceRejectedAcrossSurfaces(t *testing.T) {
	vectors := []string{
		"qa=1; Domain = onbex.co",
		"qa=1; Domain\t= onbex.co",
	}
	for _, value := range vectors {
		t.Run(value, func(t *testing.T) {
			app := sampleStaticApp("site")
			svc, cl := newService(nil, app)

			// REST PUT /v1/services/{id}/headers
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			putBody, _ := json.Marshal([]StaticHeaderView{{Path: "/*", Name: "Set-Cookie", Value: value}})
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/v1/services/site/headers", strings.NewReader(string(putBody))))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("REST PUT %q: status=%d body=%s, want 400", value, rec.Code, rec.Body.String())
			}

			// REST POST /v1/services/{id}/headers
			postBody, _ := json.Marshal(StaticHeaderView{Path: "/*", Name: "Set-Cookie", Value: value})
			rec = httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/site/headers", strings.NewReader(string(postBody))))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("REST POST %q: status=%d body=%s, want 400", value, rec.Code, rec.Body.String())
			}

			// GraphQL setStaticHeaders
			schema := mustSchema(t, svc)
			result := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       context.Background(),
				RequestString: `mutation($headers:[StaticHeaderInput!]!) { setStaticHeaders(id:"site",headers:$headers) { id } }`,
				VariableValues: map[string]any{
					"headers": []any{map[string]any{"path": "/*", "name": "Set-Cookie", "value": value}},
				},
			})
			if len(result.Errors) == 0 {
				t.Errorf("GraphQL setStaticHeaders %q: expected error, got data=%v", value, result.Data)
			}

			// MCP update_static_headers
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
			defer func() { _ = cs.Close() }()
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name: "update_static_headers",
				Arguments: map[string]any{
					"serviceId": "site",
					"headers":   []map[string]any{{"path": "/*", "name": "Set-Cookie", "value": value}},
				},
			})
			if err == nil && !res.IsError {
				t.Errorf("MCP update_static_headers %q: expected error, got %+v", value, res.StructuredContent)
			}

			// Persisted headers must remain untouched.
			if got := getApp(t, cl, "site").Spec.Headers; len(got) != 1 || got[0].Name != "X-Frame-Options" {
				t.Errorf("persisted headers mutated by rejected write: %+v", got)
			}
		})
	}
}
