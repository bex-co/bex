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
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/yaml"

	"github.com/bex-co/bex/lego/backend/internal/api"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/serve"
)

// BEX_PPROF_ADDR (w22/m1089): pprof is unauthenticated, so bex-api serves it
// only on a loopback IP. Unset serves none; anything that would listen beyond
// the pod's own loopback refuses startup.
func TestLoadConfigPprofAddr(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{})
	if err != nil || cfg.PprofAddr != "" {
		t.Fatalf("unset: PprofAddr=%q err=%v, want none", cfg.PprofAddr, err)
	}
	for in, want := range map[string]string{"127.0.0.1:6060": "127.0.0.1:6060", " [::1]:6060 ": "[::1]:6060", "127.0.0.2:7070": "127.0.0.2:7070"} {
		cfg, _, err := loadFor(t, map[string]string{"BEX_PPROF_ADDR": in})
		if err != nil {
			t.Errorf("%q: %v", in, err)
		} else if cfg.PprofAddr != want {
			t.Errorf("%q: PprofAddr=%q, want %q", in, cfg.PprofAddr, want)
		}
	}
	for _, bad := range []string{":6060", "0.0.0.0:6060", "[::]:6060", "10.244.0.5:6060", "localhost:6060", "127.0.0.1", "127.0.0.1:0", "6060"} {
		if _, _, err := loadFor(t, map[string]string{"BEX_PPROF_ADDR": bad}); err == nil || !strings.Contains(err.Error(), "BEX_PPROF_ADDR") {
			t.Errorf("%q: err = %v, want a startup refusal", bad, err)
		}
	}
}

var pprofPaths = []string{"/debug/pprof/", "/debug/pprof/cmdline", "/debug/pprof/goroutine?debug=1", "/debug/pprof/heap", "/debug/pprof/symbol"}

// The public listener answers no pprof path. net/http/pprof, which this
// binary imports, registers every one of them on http.DefaultServeMux, so the
// check first proves they are live there: a mux that fell through to it would
// serve the process's command line and memory to the internet.
func TestThePublicListenerServesNoPprof(t *testing.T) {
	for _, path := range pprofPaths {
		rec := httptest.NewRecorder()
		http.DefaultServeMux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("DefaultServeMux answers %s with %d: the hazard this test guards against is gone, so the test proves nothing", path, rec.Code)
		}
	}
	srv := api.NewServer(&core.Base{Client: fake.NewClientBuilder().Build(), Namespace: "default"}, api.Deps{})
	srv.HydraAdminURL = "http://127.0.0.1:1" // never dialled: no request here carries a token
	product, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	root := publicRoot(&serve.Readiness{}, product)
	for _, path := range pprofPaths {
		rec := httptest.NewRecorder()
		root.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code == http.StatusOK {
			t.Errorf("the public listener answers %s with 200: pprof is unauthenticated and must stay on loopback", path)
		}
	}
}

// The pprof server serves the profiles on the address it is given and stops
// with ctx.
func TestThePprofServerServesProfilesUntilShutdown(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	startPprofServer(ctx, addr)
	index := func() (string, error) {
		resp, err := http.Get("http://" + addr + "/debug/pprof/")
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		return string(b), err
	}
	body, err := index()
	for deadline := time.Now().Add(5 * time.Second); err != nil && time.Now().Before(deadline); body, err = index() {
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("the pprof server never answered: %v", err)
	}
	if !strings.Contains(body, "goroutine") || !strings.Contains(body, "profile") {
		t.Fatalf("the index lists no profiles:\n%s", body)
	}
	cancel()
	for deadline := time.Now().Add(15 * time.Second); err == nil; _, err = index() {
		if time.Now().After(deadline) {
			t.Fatal("the pprof server still answers after its context ended")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// apiContainer is the api container of the deployment production runs
// (config/prod patches neither its env nor its resources).
func apiContainer(t *testing.T) corev1.Container {
	t.Helper()
	raw, err := os.ReadFile("../../../operator/config/api/deployment.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var dep appsv1.Deployment
	if err := yaml.Unmarshal(raw, &dep); err != nil {
		t.Fatal(err)
	}
	for _, c := range dep.Spec.Template.Spec.Containers {
		if c.Name == "api" {
			return c
		}
	}
	t.Fatal("config/api/deployment.yaml has no api container")
	return corev1.Container{}
}

// The deployment turns pprof on, at an address loadConfig accepts: one that
// only `kubectl port-forward` reaches.
func TestTheDeploymentServesPprofOnLoopback(t *testing.T) {
	var addr string
	for _, e := range apiContainer(t).Env {
		if e.Name == "BEX_PPROF_ADDR" {
			addr = e.Value
		}
	}
	if addr == "" {
		t.Fatal("config/api/deployment.yaml sets no BEX_PPROF_ADDR: bex-api cannot be profiled on production")
	}
	if _, _, err := loadFor(t, map[string]string{"BEX_PPROF_ADDR": addr}); err != nil {
		t.Fatalf("BEX_PPROF_ADDR=%q: %v", addr, err)
	}
}

// minAPICPUMilli leaves room for bex-api's bursts: at 200m a replica was
// CFS-throttled in up to 84% of its periods, and the same routes and the App
// projection pass ran up to 10x slower than on its unthrottled sibling
// (w22/m1089).
const minAPICPUMilli = 1000

func TestTheAPICPULimitLeavesRoomForBursts(t *testing.T) {
	limits := apiContainer(t).Resources.Limits
	if got := limits.Cpu().MilliValue(); got < minAPICPUMilli {
		t.Fatalf("bex-api's CPU limit is %dm, below %dm: its bursts are throttled and every route waits (w22/m1089)", got, minAPICPUMilli)
	}
}
