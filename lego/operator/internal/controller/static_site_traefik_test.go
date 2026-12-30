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
	"context"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/staticserver"
)

// probeSite serves its objects at any host.
type probeSite map[string]staticserver.Object

func (p probeSite) Resolve(string) (staticserver.Site, bool) {
	return staticserver.Site{AppID: "probe", Revision: "rev-1"}, true
}

func (p probeSite) Get(_ context.Context, key string) (staticserver.Object, error) {
	if obj, ok := p[strings.TrimPrefix(key, "probe/rev-1/")]; ok {
		return obj, nil
	}
	return staticserver.Object{}, staticserver.ErrNotFound
}

// TestStaticSiteOnTheDeployedTraefik is w8/363's actual-proxy gate: the
// static server behind the deployed Traefik release, with the edge plugin
// interpreted on the entrypoint and a static site's chain on the router.
// Traefik's forwarder asks for gzip on a GET with no Accept-Encoding, yet that
// client gets an icon and a Markdown file (w8-routine/586) identity under its
// strong tag with Content-Length and Accept-Ranges, as on Render. br and gzip
// clients get the weak tag, every client a CSV file as it is, and a
// script still reaches a header-less client through the forwarder's decode,
// under the weak tag Render sends it. Every answer reaches the client with the
// static server's CF-Cache-Status and the edge's rndr-id (w4/m703): a file
// MISS on its first read and HIT after, a missing file BYPASS. A request with
// 256 header fields gets Render's static-site 400 (w8-routine/498). Opt-in:
// needs Docker.
func TestStaticSiteOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to run the static site chain on the deployed Traefik release")
	}
	ico := append([]byte{0, 0, 1, 0}, make([]byte, 15000)...)
	js := []byte(strings.Repeat("console.log('static');\n", 512))
	md, csv := []byte(strings.Repeat("Read *me*.\n", 512)), []byte(strings.Repeat("a,b\n", 512))
	site := probeSite{
		"favicon.ico": {Body: ico, ContentType: "image/vnd.microsoft.icon"},
		"app.js":      {Body: js, ContentType: "text/javascript"},
		"stored.txt":  {Body: []byte("stored"), ContentType: "text/plain"},
		"README.md":   {Body: md, ContentType: "text/markdown; charset=utf-8"},
		"data.csv":    {Body: csv, ContentType: "text/csv; charset=utf-8"},
	}
	port := startEdgeOrigin(t, staticserver.New(site, site, 1<<20))
	dockerArgs, traefikArgs := edgePluginArgs(t, clientIPHeadersPlugin)
	base, _ := runEdgeTraefik(t, port, edgeTraefikConfig{
		label: "static-site", chain: []string{"probe-static-site"}, readyPath: "/favicon.ico",
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-static-site": staticSiteSpec}),
		dockerArgs:  dockerArgs,
		traefikArgs: append(traefikArgs, "--entrypoints.web.http.middlewares=edge-headers@file,client-ip@file"),
	})
	// The client's own transport must not ask for gzip either.
	client := &http.Client{Transport: &http.Transport{DisableCompression: true}}
	get := func(path, offer string) (*http.Response, []byte) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if offer != "" {
			req.Header.Set("Accept-Encoding", offer)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, body
	}

	// identity is a file as it is: a strong tag, which it returns, with its
	// length and ranges.
	identity := func(path, offer string, file []byte) string {
		t.Helper()
		resp, body := get(path, offer)
		strong := resp.Header.Get("ETag")
		if strings.HasPrefix(strong, "W/") || resp.Header.Get("Content-Encoding") != "" || len(resp.Header.Values("Vary")) != 1 ||
			resp.Header.Get("Content-Length") != strconv.Itoa(len(file)) || resp.Header.Get("Accept-Ranges") != "bytes" || string(body) != string(file) {
			t.Fatalf("%s with Accept-Encoding %q: %v (%d bytes), want identity with a strong tag, one Vary, Content-Length and Accept-Ranges", path, offer, resp.Header, len(body))
		}
		return strong
	}
	for path, file := range map[string][]byte{"/favicon.ico": ico, "/README.md": md} {
		strong := identity(path, "", file)
		for _, offer := range []string{"br", "gzip"} {
			if resp, _ := get(path, offer); resp.Header.Get("Content-Encoding") != offer || resp.Header.Get("ETag") != "W/"+strong {
				t.Errorf("%s offered %s: CE %q ETag %q, want %s under W/%s", path, offer, resp.Header.Get("Content-Encoding"), resp.Header.Get("ETag"), offer, strong)
			}
		}
	}
	for _, offer := range []string{"", "br", "gzip"} {
		identity("/data.csv", offer, csv)
	}
	// "*" names no coding, as on Render (w8-routine/557).
	for _, offer := range []string{"", "*"} {
		resp, body := get("/app.js", offer)
		if !strings.HasPrefix(resp.Header.Get("ETag"), "W/") || resp.Header.Get("Content-Encoding") != "" || string(body) != string(js) {
			t.Errorf("script with Accept-Encoding %q: %v (%d bytes), want the identity bytes under the weak tag", offer, resp.Header, len(body))
		}
	}

	for i, tc := range []struct{ path, status string }{
		{"/stored.txt", "MISS"}, {"/stored.txt", "HIT"}, {"/missing.png", "BYPASS"},
	} {
		resp, _ := get(tc.path, "gzip")
		if resp.Header.Get("Cf-Cache-Status") != tc.status || resp.Header.Get("Rndr-Id") == "" || !cfRayShape.MatchString(resp.Header.Get("Cf-Ray")) {
			t.Errorf("#%d %s: CF-Cache-Status %q rndr-id %q cf-ray %q, want %s with the edge's rndr-id and ray",
				i, tc.path, resp.Header.Get("Cf-Cache-Status"), resp.Header.Get("Rndr-Id"), resp.Header.Get("Cf-Ray"), tc.status)
		}
	}

	// Content-Length reaches the client where Render's edge sends it (w6/214):
	// none on a short text body's identity form, which Traefik must not frame
	// on its way through, and the length on its br form.
	resp, body := get("/stored.txt", "identity")
	if _, framed := resp.Header["Content-Length"]; framed || resp.ContentLength != -1 || string(body) != "stored" {
		t.Errorf("text offered identity: length %d %v (%q), want no Content-Length", resp.ContentLength, resp.Header, body)
	}
	resp, body = get("/stored.txt", "br")
	if resp.Header.Get("Content-Encoding") != "br" || resp.ContentLength != int64(len(body)) {
		t.Errorf("text offered br: CE %q length %d for %d bytes, want br framed with its length", resp.Header.Get("Content-Encoding"), resp.ContentLength, len(body))
	}
	wantStaticSiteFieldLimit(t, client, base)
}

// wantStaticSiteFieldLimit is w8-routine/498's check: a static site takes 255
// header fields, Host counted, and answers 256 with Render's empty 400, which
// varies by encoding.
func wantStaticSiteFieldLimit(t *testing.T, client *http.Client, base string) {
	t.Helper()
	for _, n := range []int{255, 256} {
		req, err := http.NewRequest(http.MethodGet, base+"/stored.txt", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header = headerFields(n, "gzip")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if n == 255 {
			if resp.StatusCode != http.StatusOK {
				t.Errorf("255 header fields answered %d, want the file", resp.StatusCode)
			}
			continue
		}
		if resp.StatusCode != http.StatusBadRequest || len(body) != 0 || resp.Header.Get("Rndr-Id") != "" || !cfRayShape.MatchString(resp.Header.Get("Cf-Ray")) {
			t.Errorf("256 header fields answered %d %q, rndr-id %q, cf-ray %q: want an empty 400 with the ray and no Rndr-Id",
				resp.StatusCode, body, resp.Header.Get("Rndr-Id"), resp.Header.Get("Cf-Ray"))
		}
		wantHeaders(t, resp.Header, map[string]string{
			"Content-Length": "0", "Cache-Control": "private, no-store", "Vary": "accept-encoding", "Server": "cloudflare",
		})
	}
}
