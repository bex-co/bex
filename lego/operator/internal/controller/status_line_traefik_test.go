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
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestStatusLinesOnTheDeployedTraefik is w8-routine/502's actual-proxy gate.
// On bex's Traefik build, with the entrypoints configured as in production,
// an HTTP/1.1 answer's status line carries the reason phrase Render's hosts
// write, Cloudflare's, whatever phrase the app wrote: Go's where the two
// agree, Cloudflare's own words for 203, 413, 414 and 416, nginx's for
// 495-497 and "<none>" for a code Cloudflare has none for, over HTTPS and
// plain HTTP, and the build's own 520 reads "520 <none>"
// (docs/render-artifacts/edge-headers.md § The HTTP/1.1 reason phrase). An
// app's code past 599 is passed on as Render's hosts pass it, "600 <none>",
// not refused (w8-routine/510). The bex.2 build fails it: it writes Go's
// phrases. Opt-in: needs Docker.
func TestStatusLinesOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the status lines of the deployed Traefik build")
	}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		code, err := strconv.Atoi(strings.TrimPrefix(req.URL.Path, "/status/"))
		if err != nil {
			code = http.StatusOK
		}
		rw.WriteHeader(code)
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "status-lines", chain: []string{}, tls: true, readyPath: "/",
		middlewares: tenantEdgeMiddlewares(nil),
		dockerArgs:  dockerArgs, traefikArgs: traefikArgs,
	})
	h1 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}

	for _, status := range []string{
		"200 OK", "404 Not Found", "418 I'm a teapot", "503 Service Unavailable",
		"203 Non Authoritative Information", "413 Payload Too Large", "414 URI Too Long", "416 Range Not Satisfiable",
		"495 HTTPS Certificate Error", "497 HTTP Request Sent to HTTPS Port",
		"425 <none>", "499 <none>", "520 <none>", "599 <none>", "600 <none>", "999 <none>",
	} {
		for _, ep := range []struct{ name, base string }{{"HTTPS", tlsBase}, {"plain HTTP", base}} {
			code, _, _ := strings.Cut(status, " ")
			resp, _ := edgeRoundTrip(t, h1, http.MethodGet, ep.base+"/status/"+code, http.Header{})
			if resp.Status != status {
				t.Errorf("an app's %s over %s reads %q, want %q", code, ep.name, resp.Status, status)
			}
		}
	}
	if resp, _ := edgeTargetRoundTrip(t, h1, http.MethodGet, tlsBase, "/100%", nil, nil); resp.Status != "520 <none>" {
		t.Errorf("the edge's own answer to /100%% reads %q, want %q", resp.Status, "520 <none>")
	}
}
