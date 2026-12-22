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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"

	"github.com/bex-co/bex/lego/operator/internal/staticserver"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	siteHost   = "site.onbex.co"
	sitePrefix = "ws/site/rev-1/"
	indexHTML  = "<!doctype html><title>site</title>"
	renderYAML = "services: []\n"
)

type hostResolver map[string]staticserver.Site

func (r hostResolver) Resolve(host string) (staticserver.Site, bool) {
	s, ok := r[host]
	return s, ok
}

// mapOrigin serves objects by key; a key in errs fails with that error.
type mapOrigin struct {
	objs map[string]string
	errs map[string]error
}

func (o mapOrigin) Get(_ context.Context, key string) (staticserver.Object, error) {
	if err, ok := o.errs[key]; ok {
		return staticserver.Object{}, err
	}
	body, ok := o.objs[key]
	if !ok {
		return staticserver.Object{}, staticserver.ErrNotFound
	}
	return staticserver.Object{Body: []byte(body)}, nil
}

// serveSite dispatches one request through the startup server construction
// around the real site handler — the layer where a reserved /healthz used to
// shadow the tenant (w4/m162).
func serveSite(site staticserver.Site, origin mapOrigin, method, target string) *httptest.ResponseRecorder {
	site.Prefix = sitePrefix
	h := staticserver.New(hostResolver{siteHost: site}, origin, 1<<20)
	rr := httptest.NewRecorder()
	newServer(":0", h).Handler.ServeHTTP(rr, httptest.NewRequest(method, "https://"+siteHost+target, nil))
	return rr
}

func publishedSite(extra map[string]string) mapOrigin {
	objs := map[string]string{
		sitePrefix + "index.html":  indexHTML,
		sitePrefix + "render.yaml": renderYAML,
	}
	for k, v := range extra {
		objs[sitePrefix+k] = v
	}
	return mapOrigin{objs: objs}
}

// TestHealthPathsReachTheSite: with no rules every health spelling takes the
// documented extensionless SPA fallback, exactly like the trailing-slash
// control; HEAD carries headers only.
func TestHealthPathsReachTheSite(t *testing.T) {
	for _, target := range []string{"/healthz", "/healthz?qa=r52", "/health%7a", "/healthz/"} {
		rr := serveSite(staticserver.Site{}, publishedSite(nil), http.MethodGet, target)
		if rr.Code != http.StatusOK || rr.Body.String() != indexHTML {
			t.Fatalf("GET %s = %d %q, want the site's index", target, rr.Code, rr.Body.String())
		}
		if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Fatalf("GET %s Content-Type = %q", target, got)
		}
	}
	rr := serveSite(staticserver.Site{}, publishedSite(nil), http.MethodHead, "/healthz")
	if rr.Code != http.StatusOK || rr.Body.Len() != 0 || rr.Header().Get("Content-Type") == "" {
		t.Fatalf("HEAD /healthz = %d %q %v", rr.Code, rr.Body.String(), rr.Header())
	}
}

// TestHealthPathRulesObjectsAndHeaders: a saved rewrite serves its target with
// the target's normal headers, a published /healthz object wins over it, and a
// custom header rule for the path applies.
func TestHealthPathRulesObjectsAndHeaders(t *testing.T) {
	rewrite := staticserver.Site{Routes: []appv1alpha1.StaticRoute{
		{Type: "rewrite", Source: "/healthz", Destination: "/render.yaml"},
	}}
	direct := serveSite(rewrite, publishedSite(nil), http.MethodGet, "/render.yaml")
	rr := serveSite(rewrite, publishedSite(nil), http.MethodGet, "/healthz")
	if rr.Code != http.StatusOK || rr.Body.String() != renderYAML {
		t.Fatalf("rewritten /healthz = %d %q, want the target bytes", rr.Code, rr.Body.String())
	}
	for _, h := range []string{"Content-Type", "Cache-Control"} {
		if rr.Header().Get(h) != direct.Header().Get(h) {
			t.Fatalf("rewritten /healthz %s = %q, direct target %q", h, rr.Header().Get(h), direct.Header().Get(h))
		}
	}

	rr = serveSite(rewrite, publishedSite(map[string]string{"healthz": "own"}), http.MethodGet, "/healthz")
	if rr.Code != http.StatusOK || rr.Body.String() != "own" {
		t.Fatalf("published /healthz = %d %q, want the object over the rule", rr.Code, rr.Body.String())
	}

	headers := staticserver.Site{Headers: []appv1alpha1.StaticHeader{{Path: "/healthz", Name: "X-Probe", Value: "tenant"}}}
	rr = serveSite(headers, publishedSite(nil), http.MethodGet, "/healthz")
	if got := rr.Header().Get("X-Probe"); got != "tenant" {
		t.Fatalf("custom header on /healthz = %q, want tenant", got)
	}
}

// TestHealthPathErrorsKeepTheSiteContract: origin failures, other methods,
// unknown hosts and degraded mode answer /healthz as any other path.
func TestHealthPathErrorsKeepTheSiteContract(t *testing.T) {
	failing := publishedSite(nil)
	failing.errs = map[string]error{sitePrefix + "healthz": errors.New("boom")}
	if rr := serveSite(staticserver.Site{}, failing, http.MethodGet, "/healthz"); rr.Code != http.StatusBadGateway {
		t.Fatalf("origin error on /healthz = %d, want 502", rr.Code)
	}

	rr := serveSite(staticserver.Site{}, publishedSite(nil), http.MethodPost, "/healthz")
	if rr.Code != http.StatusOK || rr.Body.Len() != 0 || rr.Header().Get("Allow") != "" {
		t.Fatalf("POST /healthz = %d %q Allow %q, want a bare 200", rr.Code, rr.Body, rr.Header().Get("Allow"))
	}

	h := staticserver.New(hostResolver{}, publishedSite(nil), 1<<20)
	rr = httptest.NewRecorder()
	newServer(":0", h).Handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://unknown.onbex.co/healthz", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("unknown host /healthz = %d, want 404", rr.Code)
	}

	rr = httptest.NewRecorder()
	newServer(":0", http.HandlerFunc(originNotConfigured)).Handler.ServeHTTP(rr,
		httptest.NewRequest(http.MethodGet, "https://"+siteHost+"/healthz", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("degraded /healthz = %d, want 503", rr.Code)
	}
}

// TestStartupServerServesBrotli: through the startup server construction over a
// real connection, an eligible published asset is br-encoded for a br offer
// (decoding to the exact bytes) and identity otherwise (w8/m79). The small br
// body carries its length and the identity body none, as Render's edge frames
// them (w6/214).
func TestStartupServerServesBrotli(t *testing.T) {
	script := strings.Repeat("console.log('w8/m79 startup');\n", 2048)
	origin := publishedSite(map[string]string{"app.js": script})
	h := staticserver.New(hostResolver{siteHost: {Prefix: sitePrefix}}, origin, 1<<20)
	server := httptest.NewServer(newServer(":0", h).Handler)
	defer server.Close()

	for _, offer := range []string{"br", "identity"} {
		req, err := http.NewRequest(http.MethodGet, server.URL+"/app.js", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = siteHost
		req.Header.Set("Accept-Encoding", offer)
		res, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		body := raw
		if offer == "br" {
			if res.Header.Get("Content-Encoding") != "br" || len(raw) >= len(script) {
				t.Fatalf("br offer => Content-Encoding %q, %d bytes for %d",
					res.Header.Get("Content-Encoding"), len(raw), len(script))
			}
			if body, err = io.ReadAll(brotli.NewReader(bytes.NewReader(raw))); err != nil {
				t.Fatal(err)
			}
		} else if res.Header.Get("Content-Encoding") != "" {
			t.Fatalf("identity offer => Content-Encoding %q", res.Header.Get("Content-Encoding"))
		}
		wantLength := int64(len(raw))
		if offer == "identity" {
			wantLength = -1
		}
		if res.StatusCode != http.StatusOK || string(body) != script || res.ContentLength != wantLength {
			t.Fatalf("%s offer => %d length %d, body differs from the published asset", offer, res.StatusCode, res.ContentLength)
		}
		if res.Header.Get("Vary") != "Accept-Encoding" {
			t.Fatalf("%s offer Vary = %q, want Accept-Encoding", offer, res.Header.Get("Vary"))
		}
	}
}

// TestServerTimeoutsConfigured asserts the static server sets bounding timeouts
// so a slow-header/slow-read/idle client cannot pin a goroutine + fd open on the
// shared single-replica server (finding 12).
func TestServerTimeoutsConfigured(t *testing.T) {
	srv := newServer(":8080", http.NewServeMux())
	if srv.ReadHeaderTimeout <= 0 {
		t.Errorf("ReadHeaderTimeout = %v, want > 0", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout <= 0 {
		t.Errorf("ReadTimeout = %v, want > 0", srv.ReadTimeout)
	}
	if srv.WriteTimeout <= 0 {
		t.Errorf("WriteTimeout = %v, want > 0", srv.WriteTimeout)
	}
	if srv.IdleTimeout <= 0 {
		t.Errorf("IdleTimeout = %v, want > 0", srv.IdleTimeout)
	}
}

// The static server logs in zap's production mode: JSON at info level, with
// sampling. Development mode logged at debug in a console format and turned a
// DPanic into a panic of a server that serves every static site on its replica.
func TestTheStaticServerLogsInProductionModeByDefault(t *testing.T) {
	var out bytes.Buffer
	logger := newLogger(&out)

	logger.V(1).Info("debug detail")
	logger.Info("serving", "addr", ":8080")

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1 (debug is off): %q", len(lines), out.String())
	}
	var record map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &record); err != nil {
		t.Fatalf("log line is not JSON: %q (%v)", lines[0], err)
	}
	if record["msg"] != "serving" {
		t.Fatalf("record = %v", record)
	}
}

// fetch GETs url as host (none: the server's own) and returns the answer and
// its body.
func fetch(t *testing.T, method, url, host string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(body)
}

// The startup construction over real connections (w37/m1133): the metrics
// listener serves the exposition at /metrics and nothing else, and a site's own
// /metrics on the tenant listener is the site's (w4/m162), here its SPA
// fallback page.
func TestTheMetricsListenerIsApartFromTheTenantListener(t *testing.T) {
	metrics := staticserver.NewMetrics()
	site := staticserver.New(hostResolver{siteHost: {Prefix: sitePrefix}}, publishedSite(nil), 1<<20).Instrument(metrics)
	public := httptest.NewServer(newServer(":0", site).Handler)
	defer public.Close()
	internal := httptest.NewServer(newMetricsServer(":0", metrics.Handler()).Handler)
	defer internal.Close()

	res, body := fetch(t, http.MethodGet, public.URL+"/metrics", siteHost)
	if res.StatusCode != http.StatusOK || body != indexHTML {
		t.Fatalf("tenant GET /metrics = %d %q, want the site's index", res.StatusCode, body)
	}
	res, body = fetch(t, http.MethodGet, internal.URL+"/metrics", "")
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("internal GET /metrics = %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	for _, series := range []string{
		`bex_static_server_requests_total{outcome="miss"} 1`,
		`bex_static_server_origin_fetches_total{path="get",result="not_found"} 3`,
		`bex_static_server_origin_fetches_total{path="get",result="ok"} 1`,
		`bex_static_server_sheds_total{reason="fetch_global"} 0`,
	} {
		if !strings.Contains(body, series+"\n") {
			t.Errorf("exposition lacks %s", series)
		}
	}
	if strings.Contains(body, siteHost) || strings.Contains(body, sitePrefix) {
		t.Error("the exposition names the site")
	}
	for _, path := range []string{"/", "/healthz", "/index.html"} {
		if res, _ := fetch(t, http.MethodGet, internal.URL+path, siteHost); res.StatusCode != http.StatusNotFound {
			t.Errorf("internal GET %s = %d, want 404: it serves no site", path, res.StatusCode)
		}
	}
	if res, _ := fetch(t, http.MethodPost, internal.URL+"/metrics", ""); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("internal POST /metrics = %d, want 405", res.StatusCode)
	}
}

// A local cluster's static server has no object store: it answers 503 on the
// tenant listener and still serves its metrics, so its scrape target is up.
func TestTheDegradedServerServesItsMetrics(t *testing.T) {
	metrics := staticserver.NewMetrics()
	public := httptest.NewServer(newServer(":0", metrics.Degraded(http.HandlerFunc(originNotConfigured))).Handler)
	defer public.Close()
	internal := httptest.NewServer(newMetricsServer(":0", metrics.Handler()).Handler)
	defer internal.Close()

	res, body := fetch(t, http.MethodGet, public.URL+"/metrics", siteHost)
	if res.StatusCode != http.StatusServiceUnavailable || strings.Contains(body, "bex_static_server") {
		t.Fatalf("degraded tenant GET /metrics = %d %q, want the degraded 503", res.StatusCode, body)
	}
	res, body = fetch(t, http.MethodGet, internal.URL+"/metrics", "")
	degraded := `bex_static_server_requests_total{outcome="degraded"} 1` + "\n"
	if res.StatusCode != http.StatusOK || !strings.Contains(body, degraded) {
		t.Fatalf("degraded internal GET /metrics = %d, want the degraded request counted:\n%s", res.StatusCode, body)
	}
}

func TestServeShutsEveryListenerDownWhenStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	site := newServer("127.0.0.1:0", http.NotFoundHandler())
	internal := newMetricsServer("127.0.0.1:0", http.NotFoundHandler())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, 0, site, internal) }()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve after a stop = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not return after its context ended")
	}
	for _, srv := range []*http.Server{site, internal} {
		if !shutDown(srv) {
			t.Errorf("serve left %s listening", srv.Addr)
		}
	}
}

// shutDown reports whether srv was shut down: a server that was refuses to
// serve again at once, and one that was not is closed here.
func shutDown(srv *http.Server) bool {
	served := make(chan error, 1)
	go func() { served <- srv.ListenAndServe() }()
	select {
	case err := <-served:
		return errors.Is(err, http.ErrServerClosed)
	case <-time.After(2 * time.Second):
		_ = srv.Close()
		return false
	}
}

// One listener that cannot serve stops the process, the other with it.
func TestServeStopsWhenAListenerFails(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = taken.Close() }()
	site := newServer("127.0.0.1:0", http.NotFoundHandler())
	if err := serve(t.Context(), 0, site, newMetricsServer(taken.Addr().String(), http.NotFoundHandler())); err == nil {
		t.Fatal("serve with a taken metrics address = nil, want its listen error")
	}
	if !shutDown(site) {
		t.Error("serve left the site listener listening")
	}
}

// A stopped server keeps serving through its drain window, while its
// endpoint is withdrawn, and only then shuts down.
func TestServeDrainsBeforeItStops(t *testing.T) {
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := free.Addr().String()
	_ = free.Close()
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	site := newServer(addr, ok)
	ctx, cancel := context.WithCancel(t.Context())
	const window = 400 * time.Millisecond
	done := make(chan error, 1)
	go func() { done <- serve(ctx, window, site) }()
	get := func() error {
		res, err := http.Get("http://" + addr + "/")
		if err == nil {
			_ = res.Body.Close()
		}
		return err
	}
	for start := time.Now(); get() != nil; time.Sleep(10 * time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatal("the server never served")
		}
	}
	cancel()
	stopped := time.Now()
	time.Sleep(window / 2)
	if err := get(); err != nil {
		t.Fatalf("a request inside the drain window: %v, want it served", err)
	}
	if err := <-done; err != nil || time.Since(stopped) < window {
		t.Fatalf("serve returned %v after %v, want nil after the %v window", err, time.Since(stopped), window)
	}
	if !shutDown(site) {
		t.Error("serve left the site listener listening after the drain")
	}
}

func readDeployment(t *testing.T) appsv1.Deployment {
	t.Helper()
	raw, err := os.ReadFile("../../config/staticserver/deployment.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var dep appsv1.Deployment
	if err := yaml.Unmarshal(raw, &dep); err != nil {
		t.Fatal(err)
	}
	return dep
}

// The shipped Deployment lets a stopping pod finish its drain window and its
// grace before the kubelet kills it, brings the replacement up first, and
// tells each pod its peers Service and its own address.
func TestTheDeploymentGivesTheDrainItsBound(t *testing.T) {
	dep := readDeployment(t)
	need := int64(math.Ceil((drainWindow + shutdownGrace).Seconds()))
	if grace := dep.Spec.Template.Spec.TerminationGracePeriodSeconds; grace == nil || *grace <= need {
		t.Fatalf("terminationGracePeriodSeconds = %v, want more than the %ds drain window plus grace", grace, need)
	}
	rolling := dep.Spec.Strategy.RollingUpdate
	if dep.Spec.Strategy.Type != appsv1.RollingUpdateDeploymentStrategyType || rolling == nil ||
		rolling.MaxUnavailable == nil || rolling.MaxUnavailable.IntValue() != 0 ||
		rolling.MaxSurge == nil || rolling.MaxSurge.IntValue() < 1 {
		t.Fatalf("strategy = %+v, want a RollingUpdate that surges before an old pod drains", dep.Spec.Strategy)
	}
	raw, err := os.ReadFile("../../config/staticserver/service-peers.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var peers corev1.Service
	if err := yaml.Unmarshal(raw, &peers); err != nil {
		t.Fatal(err)
	}
	env := map[string]corev1.EnvVar{}
	for _, e := range dep.Spec.Template.Spec.Containers[0].Env {
		env[e.Name] = e
	}
	// config/default prefixes every name with bex-.
	want := "bex-" + peers.Name + "." + peers.Namespace + ".svc.cluster.local:" + peers.Spec.Ports[0].TargetPort.String()
	if got := env["BEX_STATIC_PEERS"].Value; got != want || peers.Spec.ClusterIP != corev1.ClusterIPNone {
		t.Errorf("BEX_STATIC_PEERS = %q over a Service with clusterIP %q, want %q on a headless one",
			got, peers.Spec.ClusterIP, want)
	}
	ref := env["BEX_STATIC_SELF"].ValueFrom
	if ref == nil || ref.FieldRef == nil || ref.FieldRef.FieldPath != "status.podIP" {
		t.Errorf("BEX_STATIC_SELF = %+v, want the pod's IP", env["BEX_STATIC_SELF"])
	}
	for k, v := range peers.Spec.Selector {
		if dep.Spec.Template.Labels[k] != v {
			t.Errorf("the peers Service selects %s=%s, which the pods do not carry", k, v)
		}
	}
}
