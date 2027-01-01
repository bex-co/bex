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
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// zeroBytes reads zero bytes without end, and as a writer takes no other.
type zeroBytes struct{}

func (zeroBytes) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func (zeroBytes) Write(p []byte) (int, error) {
	if len(bytes.Trim(p, "\x00")) > 0 {
		return 0, errors.New("a byte that is not zero")
	}
	return len(p), nil
}

// TestDecodePaceOnTheDeployedTraefik: on bex's Traefik build, behind two web
// services' own chains, an answer of 1 GiB the edge decodes and gzips again
// reaches its client whole, with the header of a short one, in no less than
// its workspace's pace, 256 MiB at once and 100 MiB a second past them. An
// answer of another workspace, short of its own burst, does not wait for it.
// An image without traefik-patches/0031 fails it. Opt-in: needs Docker.
func TestDecodePaceOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to time the decoded answers of the deployed Traefik build")
	}
	const mib = 1 << 20
	answers := map[string][]byte{}
	for _, size := range []int64{1, 200, 1024} {
		var body bytes.Buffer
		w, err := zstd.NewWriter(&body)
		if err == nil {
			_, err = io.CopyN(w, zeroBytes{}, size*mib)
		}
		if err = errors.Join(err, w.Close()); err != nil {
			t.Fatal(err)
		}
		answers["/"+strconv.FormatInt(size, 10)] = body.Bytes()
	}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		rw.Header().Set("Content-Type", "text/plain; charset=utf-8")
		rw.Header().Set("Content-Encoding", "zstd")
		_, _ = rw.Write(answers[req.URL.Path])
	})
	chain, middlewares := serviceChain("tea-one", appv1alpha1.TypeWebService)
	other, more := serviceChain("tea-two", appv1alpha1.TypeWebService)
	maps.Copy(middlewares, more)
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "decode-pace", chain: chain, other: other, middlewares: tenantEdgeMiddlewares(middlewares),
		tls: true, readyPath: "/1", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})

	h2 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: true, DisableCompression: true, ResponseHeaderTimeout: 30 * time.Second}
	t.Cleanup(h2.CloseIdleConnections)
	// read reads host's answer of size MiB whole, and returns its header and
	// how long it took.
	read := func(host string, size int64) (http.Header, time.Duration, error) {
		req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/%d", tlsBase, size), nil)
		if err != nil {
			return nil, 0, err
		}
		req.Host = host + ".onbex.co"
		req.Header.Set("Accept-Encoding", "gzip")
		start := time.Now()
		resp, err := h2.RoundTrip(req)
		if err != nil {
			return nil, 0, err
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, 0, err
		}
		n, err := io.Copy(zeroBytes{}, body)
		if err == nil && (resp.StatusCode != http.StatusOK || n != size*mib) {
			err = fmt.Errorf("%s: %d with %d bytes, want %d MiB", host, resp.StatusCode, n, size)
		}
		for _, own := range []string{"Date", "Cf-Ray", "Rndr-Id"} {
			resp.Header.Del(own)
		}
		return resp.Header, time.Since(start), err
	}

	short, _, err := read("probe", 1)
	if err != nil {
		t.Fatal(err)
	}
	type answer struct {
		took time.Duration
		err  error
	}
	beside := make(chan answer, 1)
	go func() {
		time.Sleep(2 * time.Second) // the first workspace's burst is gone
		_, took, err := read("other", 200)
		beside <- answer{took, err}
	}()
	long, took, err := read("probe", 1024)
	if err != nil {
		t.Error(err)
	}
	if pace := (1024 - 256) * time.Second / 100; took < pace {
		t.Errorf("1 GiB decoded in %v, want %v or more", took, pace)
	}
	if !maps.EqualFunc(short, long, slices.Equal) {
		t.Errorf("1 GiB reads the header %v, want that of 1 MiB, %v", long, short)
	}
	// Were the two workspaces' pace one, its 200 MiB would take 4 s.
	if got := <-beside; got.err != nil || got.took > 3*time.Second {
		t.Errorf("another workspace's 200 MiB took %v, %v", got.took, got.err)
	}
}
