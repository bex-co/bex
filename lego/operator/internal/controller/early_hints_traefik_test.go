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

package controller

import (
	"crypto/tls"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/http2/hpack"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestEarlyHintsOnTheDeployedTraefik is w8-routine/m1006's actual-proxy gate. On
// the deployed Traefik build, with the chains of a web service, its edge cache
// and a static site as in production, an HTTP/2 GET or HEAD of a page whose last
// answer named preload links reads them in a 103 Early Hints while the app still
// works, and "earlyhints" in the Server-Timing of its answer, as Render's edge
// answers (docs/render-artifacts/edge-headers.md § Early Hints). No 103 comes
// over HTTP/1.1, to a POST, for another host's page or for a route that refuses
// or stands in for the service: an IP rule, a suspended service and a
// maintenance page. A link only a signed-in visitor, or one with a query, was
// given reaches nobody, where Render's edge sends it to all. bex.72 sends no 103
// at all. Opt-in: needs Docker.
func TestEarlyHintsOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the early hints of the deployed Traefik build")
	}
	// What the app answers next, and what it waits for first.
	type answer struct {
		status int
		header http.Header
		wait   chan struct{}
	}
	var next atomic.Pointer[answer]
	next.Store(&answer{})
	origin := http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		a := next.Load()
		if a.wait != nil {
			select {
			case <-a.wait:
			case <-time.After(5 * time.Second): // no 103 came
			}
		}
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		maps.Copy(rw.Header(), a.header)
		if a.status != 0 {
			rw.WriteHeader(a.status)
		}
		_, _ = rw.Write([]byte(strings.Repeat("<p>page</p>\n", 200)))
	})

	routers, middlewares := earlyHintsRoutes()
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "early-hints", tls: true, routers: routers, certs: [][]string{{"*.onbex.co"}},
		middlewares: middlewares, readyPath: "/", dockerArgs: dockerArgs,
		traefikArgs: append(traefikArgs, "--accesslog=true"),
	})

	// ask sends one request and returns the Link of the 103 it read, "" with none,
	// and the answer's fields.
	ask := func(host, method, path string, a answer, header ...string) (hint string, fields []hpack.HeaderField) {
		t.Helper()
		next.Store(&a)
		c := h2Dial(t, tlsBase)
		defer func() { _ = c.conn.Close() }()
		c.requestTo(t, 1, true, method, host+".onbex.co", path, header...)
		what := method + " " + host + path
		fields = c.answer(t, 1, what)
		if fields[0].Value == "103" {
			if len(fields) != 2 || fields[1].Name != "link" {
				t.Errorf("%s: the 103 reads %v, want one link alone", what, fields)
			}
			hint = fields[len(fields)-1].Value
			if a.wait != nil { // the app has not answered yet
				close(a.wait)
			}
			fields = c.answer(t, 1, what)
		}
		return hint, fields
	}
	timing := func(fields []hpack.HeaderField) (values []string, last bool) {
		for i, f := range fields {
			if f.Name == "server-timing" {
				values, last = append(values, f.Value), i == len(fields)-1
			}
		}
		return values, last
	}
	linked := func(links ...string) answer { return answer{header: http.Header{"Link": links}} }
	const (
		css, cssHint = `</a.css>; rel="preload"; as="style"`, "</a.css>; as=style; rel=preload"
		js, jsHint   = "</b.js>; rel=preload; as=script; nopush", "</b.js>; as=script; nopush; rel=preload"
		mine         = "</files/1.css>; rel=preload; as=style"
	)
	page := linked(css)

	for i, step := range []struct {
		host, method, path string
		answer             answer
		header             []string
		want               string
	}{
		{"probe", "GET", "/", page, nil, ""},
		{"probe", "GET", "/", page, nil, cssHint},
		{"probe", "GET", "/?utm_source=x", page, nil, cssHint},
		{"probe", "HEAD", "/", page, nil, cssHint},
		{"probe", "GET", "/", page, []string{"cookie", "a=b", "authorization", "Basic YTpi", "accept-encoding", "gzip, br"}, cssHint},
		{"probe", "POST", "/", linked(js), nil, ""},
		{"probe", "GET", "/", linked(css, "</c>; rel=next", js+", <https://cdn.example>; rel=preconnect, </d>; rel=prefetch"), nil, cssHint},
		{"probe", "GET", "/", linked(`</c.js>; rel=modulepreload, <//d.example>; rel=dns-prefetch, </c>; rel=canonical, </a.css>; rel="preload stylesheet"`), nil, cssHint + ", " + jsHint + ", <https://cdn.example>; rel=preconnect, </d>; rel=prefetch"},
		{"probe", "GET", "/", page, nil, ""},

		{"probe", "GET", "/data", answer{header: http.Header{"Content-Type": {"application/json"}, "Link": {css}}}, nil, ""},
		{"probe", "GET", "/data", page, nil, cssHint},

		// Another service and another host of it, with the same path.
		{"other", "GET", "/", linked(js), nil, ""},
		{"probe", "GET", "/", page, nil, cssHint},
		{"other", "GET", "/", linked(js), nil, jsHint},
		// The same host's route while it refuses this client, or its service is
		// suspended or under maintenance.
		{"probe", "GET", "/", page, []string{"x-route", "denied"}, ""},
		{"probe", "GET", "/", page, []string{"x-route", "suspended"}, ""},
		{"probe", "GET", "/", page, []string{"x-route", "maintained"}, ""},
		{"probe", "GET", "/", page, nil, cssHint},

		{"cached", "GET", "/", page, nil, ""},
		{"cached", "GET", "/", page, nil, cssHint},
		{"site", "GET", "/p/1", page, nil, ""},
		{"site", "GET", "/p/1", page, nil, cssHint},
		{"site", "GET", "/p/1", page, []string{"x-route", "suspended"}, ""},

		// A link that may be one visitor's alone.
		{"probe", "GET", "/inbox", linked(mine, css), []string{"cookie", "session=1"}, ""},
		{"probe", "GET", "/inbox", page, nil, cssHint}, // which the root gives anyone
		{"probe", "GET", "/share?key=1", linked(mine), nil, ""},
		{"probe", "GET", "/share?key=1", linked(mine), nil, ""},
		{"probe", "GET", "/cart", answer{header: http.Header{"Link": {mine}, "Set-Cookie": {"cart=1"}, "Cache-Control": {"max-age=0, private, must-revalidate"}}}, nil, ""},
		{"probe", "GET", "/cart", page, nil, ""},
		// A page that now asks for a sign-in.
		{"probe", "GET", "/cart", answer{status: http.StatusFound, header: http.Header{"Location": {"/login"}}}, nil, cssHint},
		{"probe", "GET", "/cart", page, nil, ""},
	} {
		got, fields := ask(step.host, step.method, step.path, step.answer, step.header...)
		if got != step.want {
			t.Errorf("step %d, %s %s%s: the 103 reads %q, want %q", i, step.method, step.host, step.path, got, step.want)
		}
		if values, last := timing(fields); len(values) > 1 || (len(values) == 1 && values[0] == "earlyhints" && last) != (step.want != "") {
			t.Errorf("step %d, %s %s%s: server-timing %q, the last field: %v, after the 103 %q", i, step.method, step.host, step.path, values, last, got)
		}
	}

	// While the app works, and beside its own Server-Timing, in that field's
	// place.
	slow := page
	slow.wait = make(chan struct{})
	slow.header = http.Header{"Link": {css}, "Server-Timing": {"db;dur=5"}}
	hint, fields := ask("probe", "GET", "/", slow)
	if values, last := timing(fields); hint != cssHint || len(values) != 1 || values[0] != "db;dur=5, earlyhints" || last {
		t.Errorf("a slow answer: 103 %q, server-timing %q, the last field: %v", hint, values, last)
	}

	// Over HTTP/1.1 no interim answer and no Server-Timing.
	next.Store(&page)
	http1 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	t.Cleanup(http1.CloseIdleConnections)
	for range 2 {
		resp, _, interims := interimRoundTrip(t, http1, tlsBase, "/")
		if len(interims) > 0 || resp.Header.Get("Server-Timing") != "" {
			t.Errorf("HTTP/1.1: interims %v, Server-Timing %q, want neither", interims, resp.Header.Get("Server-Timing"))
		}
	}

	// The request log lists one request, by its answer.
	ask("probe", "GET", "/logged", page)
	ask("probe", "GET", "/logged", page)
	out, err := exec.Command("docker", "logs", fmt.Sprintf("bex-early-hints-it-%d", os.Getpid())).CombinedOutput()
	if err != nil {
		t.Fatalf("docker logs: %v", err)
	}
	if got := strings.Count(string(out), `"GET /logged HTTP/2.0" 200 `); got != 2 || strings.Count(string(out), "/logged") != 2 || strings.Contains(string(out), `" 103 `) {
		t.Errorf("the access log lists %d of 2 requests by their 200:\n%s", got, out)
	}
}

// earlyHintsRoutes are the chains the operator gives a route
// (reconcileIngressWithMiddlewares, reconcileStaticRouteWithMiddlewares), and
// those of the same host while it refuses or stands in for the service, which a
// request asks for by X-Route.
func earlyHintsRoutes() (routers, middlewares map[string]any) {
	app := &appv1alpha1.App{}
	app.Name = "probe"
	compression, specs := edgeCompressionMiddlewares(app)
	middlewares = tenantEdgeMiddlewares(map[string]any{
		"https": httpsRedirectSpec, "suspended-https": suspendedWebRedirectSpec,
		"static-https": staticSiteRedirectSpec, "suspended-static-https": suspendedStaticSiteRedirectSpec,
		"probe-origin-server": originServerSpec(true, false), "other-origin-server": originServerSpec(true, false),
		"cached-origin-server": originServerSpec(false, true), "maintained-origin-server": originServerSpec(false, false),
		"site-static-site": staticSiteSpec, "deny": cidrMiddlewareSpec([]string{"192.0.2.0/24"}),
	})
	for i, name := range compression {
		middlewares[name] = specs[i]
	}
	routers = map[string]any{}
	route := func(host, only string, chain ...string) {
		rule := "Host(`" + host + ".onbex.co`)"
		if only != "" {
			rule += " && Header(`X-Route`, `" + only + "`)"
		}
		routers[host+only] = map[string]any{"rule": rule, "service": "origin", "middlewares": chain, "entryPoints": []string{"websecure"}, "tls": map[string]any{}}
	}
	served := func(originServer string) []string {
		return slices.Concat([]string{"https"}, compression, []string{originServer})
	}
	route("probe", "", served("probe-origin-server")...)
	route("other", "", served("other-origin-server")...)
	route("cached", "", served("cached-origin-server")...)
	route("site", "", "static-https", "site-static-site")
	route("probe", "denied", slices.Insert(served("probe-origin-server"), 1, "deny")...)
	route("probe", "suspended", "suspended-https")
	route("probe", "maintained", served("maintained-origin-server")...)
	route("site", "suspended", "suspended-static-https", "site-static-site")
	routers["ready"] = map[string]any{"rule": "PathPrefix(`/`)", "service": "origin", "entryPoints": []string{"web"}, "priority": 1}
	return routers, middlewares
}
