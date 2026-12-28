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

package nodefence

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestHCloudServerID(t *testing.T) {
	h := &HCloud{}
	for pid, want := range map[string]string{
		"hcloud://12345":        "12345",
		"hcloud://":             "",
		"hcloud://12/../34":     "",
		"hcloud://0":            "",
		"hrobot://12345":        "",
		"docker:////tenant-a":   "",
		"hcloud://12345?x=y":    "",
		"hcloud://123456789012": "123456789012",
	} {
		got, ok := h.ServerID(pid)
		if ok != (want != "") || (ok && got != want) {
			t.Errorf("ServerID(%q) = %q, %v; want %q", pid, got, ok, want)
		}
	}
}

// hcloudAPI is a Hetzner Cloud API with one server, 42, in status.
func hcloudAPI(t *testing.T, status *string, calls *[]string) *HCloud {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"unable to authenticate"}}`))
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/servers" && r.URL.Query().Get("per_page") == "1":
			_, _ = w.Write([]byte(`{"servers":[{"id":42,"status":"` + *status + `"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/servers/42":
			_, _ = w.Write([]byte(`{"server":{"id":42,"status":"` + *status + `"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/servers/42/actions/poweroff":
			*status = "off"
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"action":{"id":1,"command":"stop_server","status":"running"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"server not found"}}`))
		}
	}))
	t.Cleanup(srv.Close)
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &HCloud{Endpoint: srv.URL + "/v1/", TokenFile: token, Client: srv.Client()}
}

func TestHCloudPowerOffAndConfirm(t *testing.T) {
	status, calls := "running", []string{}
	h := hcloudAPI(t, &status, &calls)
	ctx := context.Background()
	if off, err := h.PoweredOff(ctx, "42"); err != nil || off {
		t.Fatalf("a running server: off=%v err=%v", off, err)
	}
	if err := h.PowerOff(ctx, "42"); err != nil {
		t.Fatal(err)
	}
	if off, err := h.PoweredOff(ctx, "42"); err != nil || !off {
		t.Fatalf("after the power-off: off=%v err=%v", off, err)
	}
	if err := h.Check(ctx); err != nil {
		t.Fatalf("a token Hetzner takes: %v", err)
	}
	want := []string{"GET /v1/servers/42", "POST /v1/servers/42/actions/poweroff", "GET /v1/servers/42", "GET /v1/servers"}
	if !slices.Equal(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

// Only Hetzner's own "off" confirms. A server it does not know, a status in
// between, or a token it refuses must never read as off.
func TestHCloudOnlyOffConfirms(t *testing.T) {
	for _, status := range []string{"running", "stopping", "starting", "rebuilding", "unknown", ""} {
		s, calls := status, []string{}
		if off, _ := hcloudAPI(t, &s, &calls).PoweredOff(context.Background(), "42"); off {
			t.Errorf("status %q read as off", status)
		}
	}
	s, calls := "off", []string{}
	h := hcloudAPI(t, &s, &calls)
	if off, err := h.PoweredOff(context.Background(), "43"); off || err == nil || !strings.Contains(err.Error(), "not_found") {
		t.Fatalf("an unknown server: off=%v err=%v, want an error", off, err)
	}
	if err := os.WriteFile(h.TokenFile, []byte("wrong"), 0o600); err != nil {
		t.Fatal(err)
	}
	if off, err := h.PoweredOff(context.Background(), "42"); off || err == nil {
		t.Fatalf("a refused token: off=%v err=%v, want an error", off, err)
	}
	if err := h.PowerOff(context.Background(), "42"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("a refused power-off: %v, want HTTP 401", err)
	}
	if err := h.Check(context.Background()); err == nil {
		t.Fatal("a refused token passed the check")
	}
	if err := os.Remove(h.TokenFile); err != nil {
		t.Fatal(err)
	}
	if _, err := h.PoweredOff(context.Background(), "42"); err == nil {
		t.Fatal("no token file, no error")
	}
}

func TestDocker(t *testing.T) {
	d := &Docker{}
	if name, ok := d.ServerID("docker:////bex-tenant-0-abc"); !ok || name != "bex-tenant-0-abc" {
		t.Fatalf("ServerID = %q, %v", name, ok)
	}
	for _, pid := range []string{"docker:////", "docker:////-x", "docker:////a b", "hcloud://1"} {
		if _, ok := d.ServerID(pid); ok {
			t.Errorf("ServerID(%q) accepted", pid)
		}
	}

	var ran [][]string
	running := "true"
	d.Run = func(_ context.Context, args ...string) ([]byte, error) {
		ran = append(ran, args)
		switch args[0] {
		case "kill":
			if running == "false" {
				return []byte("Error response from daemon: container x is not running"), errors.New("exit status 1")
			}
			running = "false"
		case "inspect":
			return []byte(running + "\n"), nil
		}
		return nil, nil
	}
	ctx := context.Background()
	if off, err := d.PoweredOff(ctx, "n"); err != nil || off {
		t.Fatalf("running: off=%v err=%v", off, err)
	}
	if err := d.PowerOff(ctx, "n"); err != nil {
		t.Fatal(err)
	}
	if off, err := d.PoweredOff(ctx, "n"); err != nil || !off {
		t.Fatalf("killed: off=%v err=%v", off, err)
	}
	// Powering off a container that is already off is not an error.
	if err := d.PowerOff(ctx, "n"); err != nil {
		t.Fatal(err)
	}
	if ran[1][0] != "update" || ran[1][1] != "--restart=no" || ran[2][0] != "kill" {
		t.Fatalf("ran %v, want the restart policy cleared before the kill", ran)
	}
	d.Run = func(context.Context, ...string) ([]byte, error) {
		return []byte("Error: No such object: n"), errors.New("exit status 1")
	}
	if off, err := d.PoweredOff(ctx, "n"); off || err == nil {
		t.Fatalf("a missing container: off=%v err=%v, want an error", off, err)
	}
}

// Hetzner's limit is per project, shared with CAPH, the CCM and the CSI
// driver: a 429 is returned as the time it lifts, never retried at once.
func TestHCloudRateLimit(t *testing.T) {
	reset := time.Now().Add(90 * time.Second).Truncate(time.Second)
	for name, header := range map[string]string{"with RateLimit-Reset": strconv.FormatInt(reset.Unix(), 10), "without": ""} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if header != "" {
					w.Header().Set("RateLimit-Reset", header)
				}
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":{"code":"rate_limit_exceeded","message":"limit reached"}}`))
			}))
			t.Cleanup(srv.Close)
			token := filepath.Join(t.TempDir(), "token")
			if err := os.WriteFile(token, []byte("s3cret"), 0o600); err != nil {
				t.Fatal(err)
			}
			h := &HCloud{Endpoint: srv.URL, TokenFile: token, Client: srv.Client()}
			_, err := h.PoweredOff(context.Background(), "42")
			limited, ok := errors.AsType[*RateLimitedError](err)
			if !ok {
				t.Fatalf("err = %v, want a RateLimitedError", err)
			}
			want := reset
			if header == "" {
				want = time.Now().Add(time.Minute)
			}
			if d := limited.Reset.Sub(want); d < -2*time.Second || d > 2*time.Second {
				t.Fatalf("reset = %v, want about %v", limited.Reset, want)
			}
		})
	}
}

// fakeHetzner is a Hetzner Cloud API that holds its servers' labels. A PUT
// replaces a server's whole label set, as Hetzner's does.
type fakeHetzner struct {
	labels map[string]map[string]string
	// refuse answers "METHOD id" with this status until it is cleared.
	refuse map[string]int
	// reset is the RateLimit-Reset a 429 carries.
	reset time.Time
	calls []string
}

// caphLabels are the labels CAPH gives a worker server at its creation.
func caphLabels(machine string) map[string]string {
	return map[string]string{"caph-cluster-bex": "owned", "machine.caph-name": machine, "machine_type": "worker"}
}

func newFakeHetzner(t *testing.T, servers map[string]map[string]string) (*fakeHetzner, *HCloud) {
	t.Helper()
	f := &fakeHetzner{labels: servers, refuse: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := strings.CutPrefix(r.URL.Path, "/v1/servers/")
		f.calls = append(f.calls, r.Method+" "+id)
		fail := func(status int, code string) {
			if status == http.StatusTooManyRequests {
				w.Header().Set("RateLimit-Reset", strconv.FormatInt(f.reset.Unix(), 10))
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":{"code":"` + code + `","message":"refused"}}`))
		}
		if r.Header.Get("Authorization") != "Bearer s3cret" {
			fail(http.StatusUnauthorized, "unauthorized")
			return
		}
		if status := f.refuse[r.Method+" "+id]; status != 0 {
			fail(status, "refused")
			return
		}
		labels, ok := f.labels[id]
		if !ok {
			fail(http.StatusNotFound, "not_found")
			return
		}
		switch r.Method {
		case http.MethodGet:
		case http.MethodPut:
			var in struct {
				Labels map[string]string `json:"labels"`
			}
			if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&in) != nil || in.Labels == nil {
				fail(http.StatusBadRequest, "invalid_input")
				return
			}
			labels = in.Labels
			f.labels[id] = labels
		default:
			fail(http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"server": map[string]any{"id": id, "labels": labels}})
	}))
	t.Cleanup(srv.Close)
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return f, &HCloud{Endpoint: srv.URL + "/v1", TokenFile: token, Client: srv.Client()}
}

// Hetzner's update replaces the whole label set: the label is added to the
// labels the server has, and a server that has it is not written to.
func TestHCloudLabelServerKeepsEveryLabel(t *testing.T) {
	f, h := newFakeHetzner(t, map[string]map[string]string{
		"42": caphLabels("bex-platform-a"),
		"43": {"bex.co/edge": "true", "other": "kept"},
		"44": {"bex.co/edge": "false"},
	})
	ctx := context.Background()
	for id, want := range map[string]bool{"42": true, "43": false, "44": true} {
		if wrote, err := h.LabelServer(ctx, id, "bex.co/edge", "true"); err != nil || wrote != want {
			t.Errorf("LabelServer(%s) = %v, %v; want %v", id, wrote, err, want)
		}
	}
	want42 := caphLabels("bex-platform-a")
	want42["bex.co/edge"] = "true"
	if !maps.Equal(f.labels["42"], want42) {
		t.Errorf("server 42 labels = %v, want %v", f.labels["42"], want42)
	}
	if want := map[string]string{"bex.co/edge": "true", "other": "kept"}; !maps.Equal(f.labels["43"], want) {
		t.Errorf("server 43 labels = %v, want %v", f.labels["43"], want)
	}
	if f.labels["44"]["bex.co/edge"] != "true" {
		t.Errorf("server 44 labels = %v, want bex.co/edge=true", f.labels["44"])
	}
	if slices.Contains(f.calls, "PUT 43") {
		t.Errorf("calls = %v: wrote to a server that already had the label", f.calls)
	}
	if _, err := h.LabelServer(ctx, "99", "bex.co/edge", "true"); err == nil || !strings.Contains(err.Error(), "not_found") {
		t.Fatalf("an unknown server: %v, want not_found", err)
	}
	if _, err := (&Docker{}).LabelServer(ctx, "n", "bex.co/edge", "true"); err == nil {
		t.Fatal("a docker container took a server label")
	}
}
