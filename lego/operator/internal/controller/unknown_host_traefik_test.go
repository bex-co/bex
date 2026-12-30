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
	"bufio"
	"cmp"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/yaml"
)

// TestUnknownHostOnTheDeployedTraefik is w8-routine/577's actual-proxy gate. On
// the deployed Traefik build, with a web service's, a static site's and a custom
// domain's route, the platform's shared ones and its certificates, a host reads
// what Render's edge answers it (docs/render-artifacts/edge-headers.md § A host
// the edge does not serve): over TLS one the connection's certificate does not
// name gets Cloudflare's 403 page, a service's own among them, and one with a
// dot at its end the unknown host's 404; on port 80 one no route names error
// 1001 or 1003, and a name two labels under the platform's domain the redirect.
// An absolute-form target's host has to be served, and the Host field decides
// where the edge serves it too. The bex.60 build with the plugin before it
// fails each kind of row. A target that ends in a cut-short escape (/%e), which
// the server answers itself, reads the same answers to its host, and that of a
// host a route takes the 400 of Render's proxy (w8-routine/584): bex.65 fails
// those rows. Opt-in: needs Docker.
func TestUnknownHostOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to ask the deployed Traefik build for hosts it does not serve")
	}
	const web, secure = "web", "websecure"
	routers := map[string]any{}
	route := func(name, rule string, priority int, chain string, entryPoints ...string) {
		for _, entryPoint := range entryPoints {
			router := map[string]any{"rule": rule, "service": "origin", "middlewares": []string{chain}, "entryPoints": []string{entryPoint}, "priority": priority}
			if entryPoint == secure {
				router["tls"] = map[string]any{}
			}
			routers[name+"-"+entryPoint] = router
		}
	}
	route("app", "Host(`probe.onbex.co`)", 0, "service", web, secure)
	route("static", "Host(`static.onbex.co`)", 0, "static", web, secure)
	route("custom", "Host(`custom.example`)", 0, "service", web, secure)
	route("fallback", "Host(`*.onbex.co`)", 1, "unknown", web, secure) // as Traefik reads the fallback Ingress's host
	route("names", manifestMatch(t, "activator", "platform-host-names-http.yaml", web), 1, "unknown", web)
	route("sandboxes", manifestMatch(t, "sandbox-ports", "ingressroute.yaml", web), 10000, "unknown", web)
	route("sandboxes", manifestMatch(t, "sandbox-ports", "ingressroute.yaml", secure), 10000, "service", secure)

	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		_, _ = io.WriteString(rw, "app "+req.Host+" "+req.Header.Get("X-Forwarded-Host"))
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "unknown-host", tls: true, routers: routers,
		certs: [][]string{{"*.onbex.co"}, {"*.onbex.run"}, {"custom.example"}},
		middlewares: tenantEdgeMiddlewares(map[string]any{
			"service": httpsRedirectSpec, "static": staticSiteRedirectSpec, "unknown": platformFallbackRedirectSpec,
		}),
		readyPath: "/", readyStatus: http.StatusForbidden, // an address, over plain HTTP
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})

	const (
		page     = "403 text/html minted: " + forbiddenPage
		noServer = "404 text/plain; charset=utf-8 minted no-server: Not Found\n"
		noZone   = "409 text/plain; charset=UTF-8 minted: error code: 1001\n"
		address  = "403 text/plain; charset=UTF-8 minted: error code: 1003\n"
		cut      = "400 text/plain; charset=utf-8 minted: 400 Bad Request"
		cutTLS   = "520 text/plain; charset=UTF-8 minted: error code: 520\n"
		app      = "probe.onbex.co"
	)
	served := func(host string) string { return "200 text/plain; charset=utf-8 minted: app " + host + " " + host }
	to := func(url string) string {
		return "301 text/html; charset=utf-8 minted " + url + ": <a href=\"" + url + "\">Moved Permanently</a>.\n\n"
	}
	const overTLS, overHTTP2, plain = "TLS", "HTTP/2", "plain HTTP"
	for _, row := range []struct{ over, sni, target, host, want string }{
		{overTLS, app, "/", app, served(app)},
		{overTLS, app, "/", "static.onbex.co", served("static.onbex.co")},
		{overTLS, app, "/", "nobody.onbex.co", served("nobody.onbex.co")}, // the activator answers it
		{overTLS, app, "/", "a.b", page},
		{overTLS, app, "/", "127.0.0.1", page},
		{overTLS, app, "/", "[::1]:8080", page},
		{overTLS, app, "/", "onbex.co", page},
		{overTLS, app, "/", "www." + app, page},
		{overTLS, app, "/", "custom.example", page},
		{overTLS, "custom.example", "/", "custom.example", served("custom.example")},
		{overTLS, "custom.example", "/", app, page},
		{overTLS, "shop.onbex.run", "/", "shop.onbex.run", served("shop.onbex.run")},
		{overTLS, "shop.onbex.run", "/", app, page},
		{overTLS, app, "/%e", "a.b", page}, // ahead of the 520
		{overTLS, "", "/", "a.b", page},    // the default certificate: no route names it
		{overTLS, "", "/", app, served(app)},
		{overTLS, "", "/", "custom.example", served("custom.example")},
		{overHTTP2, app, "/", "a.b", page},
		{overHTTP2, app, "/", "custom.example", page},
		{overHTTP2, app, "/", app, served(app)},

		{overTLS, app, "/", app + ".", noServer},
		{overTLS, app, "/", "Probe.onbex.co.:8080", noServer},
		{overTLS, app, "/", "static.onbex.co.", noServer},
		{overTLS, app, "/", "nobody.onbex.co.", noServer},
		{overTLS, "custom.example", "/", "custom.example.", noServer},
		{overTLS, "shop.onbex.run", "/", "shop.onbex.run.", noServer},
		{overHTTP2, app, "/", app + ".", noServer},
		{plain, "", "/", app + ".", to("https://" + app + "./")},
		{plain, "", "/", "shop.onbex.run.", to("https://shop.onbex.run./")},

		{plain, "", "/", "a.b", noZone},
		{plain, "", "/", "a.b:8080", noZone},
		{plain, "", "/", "onbex.co", noZone},
		{plain, "", "/", "127.0.0.1", address},
		{plain, "", "/", "[::1]", address},
		{plain, "", "/", "localhost", address},
		{plain, "", "/", ".onbex.co", address},
		{plain, "", "/", ".onbex.co:8080", address},
		{plain, "", "/", "www." + app, to("https://www." + app + "/")},
		{plain, "", "/", "a.b.c.onbex.co.:8080", to("https://a.b.c.onbex.co.:8080/")},

		{overTLS, app, "https://nobody.onbex.co/", app, served(app)},
		{overTLS, app, "https://" + app + ":0/", "static.onbex.co:81", served("static.onbex.co:81")},
		{overTLS, app, "https://" + app + ".:81/", "a.b:82", served(app)},
		{overTLS, app, "https://" + app + "/", app + ".", served(app)},
		{overTLS, app, "https://a.b/", app, page},
		{overTLS, app, "https://custom.example/", app, page},
		{plain, "", "http://" + app + ":81/", "static.onbex.co", to("https://" + app + "/")},
		{plain, "", "http://" + app + "/", app + ":82", to("https://" + app + ":82/")},
		{plain, "", "http://a.b/", app, noZone},

		{plain, "", "/%e", "a.b", noZone},
		{plain, "", "/%e", "onbex.co:8080", noZone},
		{plain, "", "/%e", "127.0.0.1", address},
		{plain, "", "/%e", ".onbex.co", address},
		{plain, "", "http://a.b/%e", app, noZone},
		{plain, "", "http://custom.example/%e", "a.b", cut},
		{plain, "", "/%e", app, cut},
		{plain, "", "/%e", app + ".:8080", cut},
		{plain, "", "/%e", "static.onbex.co", cut},
		{plain, "", "/%e", "nobody.onbex.co", cut},
		{plain, "", "/%e", "www." + app, cut},
		{plain, "", "/%e", "custom.example", cut},
		{plain, "", "/%e", "shop.onbex.run", cut},
		{overTLS, "", "/%e", "a.b", page}, // the default certificate
		{overTLS, "", "/%e", "custom.example", cutTLS},
		{overTLS, app, "https://a.b/%e", app, page},
		{overTLS, app, "https://" + app + "/%e", "a.b", cutTLS},
	} {
		got := unknownHostAnswer(t, base, tlsBase, row.over, row.sni, row.target, row.host)
		if got != row.want {
			t.Errorf("%s, server name %q, %s of Host %s: %q; want %q", row.over, row.sni, row.target, row.host, got, row.want)
		}
	}
	t.Run("the order of the unknown host's fields", func(t *testing.T) { testNoServerOrder(t, tlsBase) })
}

// unknownHostAnswer asks the edge for target of host and returns the answer's
// status, type, whether its ray is the edge's own, what routed it or its
// Location, and its body.
func unknownHostAnswer(t *testing.T, base, tlsBase, over, sni, target, host string) string {
	t.Helper()
	var resp *http.Response
	if over == "HTTP/2" {
		transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: sni}, ForceAttemptHTTP2: true, DisableCompression: true}
		defer transport.CloseIdleConnections()
		req, err := http.NewRequest(http.MethodGet, tlsBase+target, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		if resp, err = transport.RoundTrip(req); err != nil {
			t.Fatal(err)
		}
	} else {
		conn := unknownHostDial(t, base, tlsBase, over == "TLS", sni)
		defer func() { _ = conn.Close() }()
		_, _ = io.WriteString(conn, "GET "+target+" HTTP/1.1\r\nHost: "+host+"\r\n\r\n")
		var err error
		if resp, err = http.ReadResponse(bufio.NewReader(conn), nil); err != nil {
			t.Fatalf("%s, %s of Host %s: %v", over, target, host, err)
		}
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	ray := resp.Header.Get("Cf-Ray")
	if cfRayShape.MatchString(ray) {
		ray = "minted"
	}
	if routed := cmp.Or(resp.Header.Get("X-Render-Routing"), resp.Header.Get("Location")); routed != "" {
		ray += " " + routed
	}
	if resp.Header.Get("Server") != "cloudflare" || resp.Close {
		ray += " from " + resp.Header.Get("Server") + ", closed"
	}
	return fmt.Sprintf("%d %s %s: %s", resp.StatusCode, resp.Header.Get("Content-Type"), ray, body)
}

// unknownHostDial is a connection to the edge, over TLS asking for sni's
// certificate.
func unknownHostDial(t *testing.T, base, tlsBase string, useTLS bool, sni string) net.Conn {
	t.Helper()
	var conn net.Conn
	var err error
	if useTLS {
		conn, err = tls.Dial("tcp", strings.TrimPrefix(tlsBase, "https://"), &tls.Config{InsecureSkipVerify: true, ServerName: sni, NextProtos: []string{"http/1.1"}})
	} else {
		conn, err = net.Dial("tcp", strings.TrimPrefix(base, "http://"))
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	return conn
}

// testNoServerOrder reads the header of the 404 a dotted host gets, which names
// its fields as Render's proxy and Cloudflare do and, on a static site, varies by
// encoding, ahead of the rest to a GET and after its cache status to a HEAD or a
// PUT.
func testNoServerOrder(t *testing.T, tlsBase string) {
	const typed = "Date Content-Type Content-Length Connection "
	const named = "x-content-type-options x-render-routing cf-cache-status "
	const last = "Server CF-RAY"
	const upgrade = "\r\nConnection: Upgrade\r\nUpgrade: websocket"
	const upgraded = typed + "X-Content-Type-Options X-Render-Routing cf-cache-status " + last
	for _, row := range []struct{ method, host, status, order string }{
		{"GET", "probe.onbex.co.", "DYNAMIC", typed + named + last},
		{"POST", "probe.onbex.co.", "DYNAMIC", typed + named + last},
		{"GET", "static.onbex.co.", "BYPASS", typed + "Vary " + named + last},
		{"HEAD", "static.onbex.co.", "BYPASS", typed + named + "Vary " + last},
		{"PUT", "static.onbex.co.", "DYNAMIC", typed + named + "Vary " + last},
		{"POST", "static.onbex.co.", "DYNAMIC", typed + named + last},
		// To an Upgrade, in the spelling of Render's proxy (w8-routine/581).
		{"GET", "probe.onbex.co." + upgrade, "DYNAMIC", upgraded},
		{"GET", "static.onbex.co." + upgrade, "BYPASS", upgraded},
		{"PUT", "static.onbex.co." + upgrade, "DYNAMIC", upgraded},
	} {
		conn := unknownHostDial(t, "", tlsBase, true, "probe.onbex.co")
		_, _ = io.WriteString(conn, row.method+" /a.js HTTP/1.1\r\nHost: "+row.host+"\r\nContent-Length: 0\r\n\r\nGET / HTTP/1.1\r\nHost: probe.onbex.co\r\nConnection: close\r\n\r\n")
		b, _ := io.ReadAll(conn)
		_ = conn.Close()
		first, next, _ := strings.Cut(string(b), "HTTP/1.1 200 OK\r\n")
		status, names, header, _ := rawAnswerParts(first)
		if status != "HTTP/1.1 404 Not Found" || header["cf-cache-status"] != row.status || strings.Join(names, " ") != row.order || !strings.Contains(next, "app probe.onbex.co") {
			t.Errorf("%s to %s: %q; want the 404, %s, %s, and the connection kept", row.method, row.host, b, row.status, row.order)
		}
	}
}

// manifestMatch is the rule of the IngressRoute that config/component/file holds
// for entryPoint.
func manifestMatch(t *testing.T, component, file, entryPoint string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "config", component, file))
	if err != nil {
		t.Fatal(err)
	}
	for doc := range strings.SplitSeq(string(raw), "\n---\n") {
		var route struct {
			Kind string `json:"kind"`
			Spec struct {
				EntryPoints []string `json:"entryPoints"`
				Routes      []struct {
					Match string `json:"match"`
				} `json:"routes"`
			} `json:"spec"`
		}
		if err := yaml.Unmarshal([]byte(doc), &route); err != nil {
			t.Fatal(err)
		}
		if route.Kind == "IngressRoute" && len(route.Spec.Routes) == 1 && len(route.Spec.EntryPoints) == 1 && route.Spec.EntryPoints[0] == entryPoint {
			return route.Spec.Routes[0].Match
		}
	}
	t.Fatalf("%s/%s has no IngressRoute on %s", component, file, entryPoint)
	return ""
}

// edgeCertificates writes a self-signed certificate for each list of names into
// dir, which a gate's Traefik reads as /dynamic, and returns the dynamic
// configuration that serves them, the first by default.
func edgeCertificates(t *testing.T, dir string, certs [][]string) map[string]any {
	t.Helper()
	files := make([]any, 0, len(certs))
	for i, names := range certs {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		template := &x509.Certificate{SerialNumber: big.NewInt(int64(i + 1)), DNSNames: names, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		keyDER, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		pair := map[string]any{}
		for name, block := range map[string]*pem.Block{"certFile": {Type: "CERTIFICATE", Bytes: der}, "keyFile": {Type: "PRIVATE KEY", Bytes: keyDER}} {
			file := fmt.Sprintf("%d-%s.pem", i, name)
			if err := os.WriteFile(filepath.Join(dir, file), pem.EncodeToMemory(block), 0o644); err != nil {
				t.Fatal(err)
			}
			pair[name] = "/dynamic/" + file
		}
		files = append(files, pair)
	}
	if len(files) == 0 {
		return nil
	}
	return map[string]any{"certificates": files, "stores": map[string]any{"default": map[string]any{"defaultCertificate": files[0]}}}
}
