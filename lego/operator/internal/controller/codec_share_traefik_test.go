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
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andybalholm/brotli"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestCodecShareOnTheDeployedTraefik: on bex's Traefik build, behind two
// services' own chains, the memory an open answer's decoder holds comes from
// the share of the service's workspace, which its redirect names. Once one
// workspace's share is taken its next answer passes on in the app's coding,
// while the other's is decoded and gzipped, the first's with gzip or none is
// read as ever, and once its answers end so is its next one. Nothing the edge
// keeps for itself reaches the app or the client. An image without
// traefik-patches/0013 fails it. Opt-in: needs Docker.
func TestCodecShareOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the codec shares of the deployed Traefik build")
	}
	doc := bytes.Repeat([]byte("bex codec share probe line\n"), 4000)
	// The app sends half of the page, which decodes by itself, and the rest
	// at once, or on an /open path once the test ends the open answers.
	first, rest := map[string][]byte{}, map[string][]byte{}
	for _, coding := range []string{"br", "gzip"} {
		var body bytes.Buffer
		var w interface {
			io.WriteCloser
			Flush() error
		} = brotli.NewWriter(&body)
		if coding == "gzip" {
			w = gzip.NewWriter(&body)
		}
		_, err := w.Write(doc[:len(doc)/2])
		if err = errors.Join(err, w.Flush()); err != nil {
			t.Fatal(err)
		}
		half := body.Len()
		_, err = w.Write(doc[len(doc)/2:])
		if err = errors.Join(err, w.Close()); err != nil {
			t.Fatal(err)
		}
		first[coding], rest[coding] = body.Bytes()[:half], body.Bytes()[half:]
	}
	ended := make(chan struct{})
	end := sync.OnceFunc(func() { close(ended) })
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		for name := range req.Header {
			if strings.HasPrefix(name, "Edge") {
				t.Errorf("%s: the app reads %q", req.URL.Path, name)
			}
		}
		coding, _, open := strings.Cut(strings.TrimPrefix(req.URL.Path, "/"), "/")
		rw.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if body, ok := first[coding]; ok {
			rw.Header().Set("Content-Encoding", coding)
			_, _ = rw.Write(body)
			if rw.(http.Flusher).Flush(); open {
				<-ended
			}
			_, _ = rw.Write(rest[coding])
			return
		}
		_, _ = rw.Write(doc)
	})
	service := func(workspace string) (chain []string, middlewares map[string]any) {
		app := &appv1alpha1.App{}
		app.Name, app.Namespace = workspace, workspace
		names, specs := edgeCompressionMiddlewares(app)
		middlewares = map[string]any{httpsRedirectName(app): httpsRedirectSpecFor(app)}
		for i, name := range names {
			middlewares[name] = specs[i]
		}
		return slices.Concat([]string{httpsRedirectName(app)}, names), middlewares
	}
	chain, middlewares := service("tea-one")
	other, more := service("tea-two")
	maps.Copy(middlewares, more)
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "codec-share", chain: chain, other: other, middlewares: tenantEdgeMiddlewares(middlewares),
		tls: true, readyPath: "/", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})
	t.Cleanup(end) // before the origin closes, which waits for its answers

	h2 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: true, DisableCompression: true, ResponseHeaderTimeout: 30 * time.Second}
	t.Cleanup(h2.CloseIdleConnections)
	get := func(host, path, acceptEncoding, want string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, tlsBase+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host + ".onbex.co"
		if acceptEncoding != "" {
			req.Header.Set("Accept-Encoding", acceptEncoding)
		}
		resp, err := h2.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		if got := resp.Header.Get("Content-Encoding"); resp.StatusCode != http.StatusOK || got != want {
			t.Errorf("%s%s, Accept-Encoding %q: %d in %q, want %q", host, path, acceptEncoding, resp.StatusCode, got, want)
		}
		for name := range resp.Header {
			if strings.HasPrefix(name, "Edge") {
				t.Errorf("%s%s: the client reads %q", host, path, name)
			}
		}
		return resp
	}
	read := func(host, path, acceptEncoding, want string) {
		t.Helper()
		resp := get(host, path, acceptEncoding, want)
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		switch want {
		case "gzip":
			body = gunzipBytes(t, body)
		case "br":
			body, err = io.ReadAll(brotli.NewReader(bytes.NewReader(body)))
			if err != nil {
				t.Fatal(err)
			}
		}
		if !bytes.Equal(body, doc) {
			t.Errorf("%s%s, Accept-Encoding %q: %d bytes, want the app's %d", host, path, acceptEncoding, len(body), len(doc))
		}
	}

	read("probe", "/br", "gzip", "gzip")
	// Four decoders of brotli's usual 4 MiB window are what fits half of a
	// workspace's 64 MiB.
	open := make([]*http.Response, 4)
	for i := range open {
		open[i] = get("probe", "/br/open", "gzip", "gzip")
	}
	read("probe", "/br", "gzip", "br")
	read("probe", "/gzip", "", "")
	read("probe", "/plain", "gzip", "gzip")
	read("other", "/br", "gzip", "gzip")
	end()
	for _, resp := range open {
		if body, err := io.ReadAll(resp.Body); err != nil || !bytes.Equal(gunzipBytes(t, body), doc) {
			t.Errorf("an open answer ends in %d bytes, %v", len(body), err)
		}
		_ = resp.Body.Close()
	}
	read("probe", "/br", "gzip", "gzip")
}
