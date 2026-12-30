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
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestSeriesCodesOnTheDeployedTraefik: whatever status codes an app answers,
// the deployed edge's request series name them by the set that labels the
// request log (internal/core/requestlabels.go in lego/backend, which holds
// traefik-patches/0026 to it), and the requests and the bytes they count, which
// bill HTTP egress, add up to what the client read. An image without the patch
// fails it. Opt-in: needs Docker.
func TestSeriesCodesOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the request series of the deployed Traefik build")
	}
	origin := startEdgeOrigin(t, http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		code, _ := strconv.Atoi(strings.Trim(req.URL.Path, "/"))
		rw.Header().Set("Content-Type", "text/plain")
		rw.WriteHeader(code)
		if code != http.StatusNoContent && code != http.StatusNotModified {
			_, _ = rw.Write(make([]byte, code)) // each code's own length
		}
	}))
	const label = "series-codes"
	base, _ := runEdgeTraefik(t, origin, edgeTraefikConfig{
		label: label, chain: []string{}, readyPath: "/200",
		dockerArgs: []string{"-p", "127.0.0.1::9100"},
		traefikArgs: []string{"--entrypoints.metrics.address=:9100", "--metrics.prometheus.entryPoint=metrics",
			"--metrics.prometheus.addRoutersLabels=true", "--metrics.prometheus.addServicesLabels=true"},
	})
	metrics := "http://" + publishedAddr(t, fmt.Sprintf("bex-%s-it-%d", label, os.Getpid()), "9100") + "/metrics"
	// read is one family's series of the origin's router, by code, less what
	// before holds of them.
	read := func(family string, before map[string]float64) map[string]float64 {
		t.Helper()
		resp, err := http.Get(metrics)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		page, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]float64{}
		for _, m := range regexp.MustCompile(`(?m)^`+family+`\{code="([^"]*)",[^}]*router="web@file"[^}]*\} (\S+)$`).FindAllStringSubmatch(string(page), -1) {
			value, err := strconv.ParseFloat(m[2], 64)
			if err != nil {
				t.Fatal(err)
			}
			if value -= before[m[1]]; value != 0 {
				out[m[1]] += value
			}
		}
		return out
	}
	const requests, responseBytes = "traefik_router_requests_total", "traefik_router_responses_bytes_total"
	total := func(series map[string]float64) (sum float64) {
		for _, v := range series {
			sum += v
		}
		return sum
	}
	// Traefik counts a request once its answer is written, which may be after
	// the client has read it.
	counted := func(before map[string]float64, want float64) map[string]float64 {
		t.Helper()
		for range 50 {
			if got := read(requests, before); total(got) >= want {
				return got
			}
			time.Sleep(100 * time.Millisecond)
		}
		return read(requests, before)
	}
	requestsBefore := counted(nil, 1) // the ones that found the route
	bytesBefore := read(responseBytes, nil)

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	listed := strings.Fields("200 201 202 204 206 301 302 303 304 307 308 400 401 403 404 405 409 410 413 415 422 429 499 500 502 503 504")
	wantRequests, wantBytes := map[string]float64{}, map[string]float64{}
	for code := 200; code <= 999; code++ {
		resp, err := client.Get(fmt.Sprintf("%s/%d", base, code))
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode != code {
			t.Fatalf("/%d answers %d, %v", code, resp.StatusCode, err)
		}
		name := strconv.Itoa(code)
		if !slices.Contains(listed, name) {
			name = name[:1] + "xx"
		}
		wantRequests[name]++
		if n > 0 {
			wantBytes[name] += float64(n)
		}
	}
	if got := counted(requestsBefore, 800); !maps.Equal(got, wantRequests) {
		t.Errorf("requests by code:\n got %d series %v\nwant %d series %v", len(got), got, len(wantRequests), wantRequests)
	}
	if got := read(responseBytes, bytesBefore); !maps.Equal(got, wantBytes) {
		t.Errorf("bytes by code add up to %.0f, want %.0f:\n got %v\nwant %v", total(got), total(wantBytes), got, wantBytes)
	}
}
