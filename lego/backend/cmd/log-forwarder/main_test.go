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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/dbrole"
	"github.com/bex-co/bex/lego/backend/internal/logforward"
	"github.com/bex-co/bex/lego/backend/internal/serve"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func TestLoadConfigNamesWhatIsMissing(t *testing.T) {
	env := map[string]string{"BEX_CP_DB_URI": "postgres://x", "BEX_OPENBAO_URL": "http://bao", "BEX_LOKI_URL": " http://loki "}
	get := func(k string) string { return env[k] }
	cfg, err := loadConfig(get)
	if err != nil || cfg.LokiURL != "http://loki" {
		t.Fatalf("loadConfig = %+v, %v", cfg, err)
	}
	delete(env, "BEX_OPENBAO_URL")
	delete(env, "BEX_LOKI_URL")
	_, err = loadConfig(get)
	if err == nil || !strings.Contains(err.Error(), "BEX_OPENBAO_URL") || !strings.Contains(err.Error(), "BEX_LOKI_URL") || strings.Contains(err.Error(), "BEX_CP_DB_URI") {
		t.Fatalf("loadConfig error = %v, want the two missing names only", err)
	}
}

func TestProbesAndMetrics(t *testing.T) {
	reg := prometheus.NewRegistry()
	logforward.NewMetrics(reg)
	h := probeMux(reg, &serve.Readiness{})
	for _, path := range []string{"/healthz", "/readyz"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Errorf("%s = %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	// A counter vector with no series yet is absent; the plain counters show.
	if !strings.Contains(w.Body.String(), "bex_log_forwarder_lines_sent_total") {
		t.Errorf("/metrics lacks the forwarder's counters: %s", w.Body.String())
	}
}

// The forwarder's one pod starts beside the bex-api that migrates its database
// and grants its login. It is Ready once both are done, and not before.
func TestThePodIsReadyWithItsReleasesMigrationsAndGrants(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	uri := testenv.EmptyDatabase(t)
	role := dbrole.LogForwarder
	var loginURI string
	role.Name, loginURI = testenv.NewLogin(t, uri)
	admin, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	pool, err := pgxpool.New(ctx, loginURI)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ready := &serve.Readiness{}
	ready.StartWaiting()
	h := probeMux(prometheus.NewRegistry(), ready)
	status := func() int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		return w.Code
	}
	done := make(chan error, 1)
	go func() { done <- readyWithRelease(ctx, pool, ready, 10*time.Millisecond) }()
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := status(); got != http.StatusServiceUnavailable {
		t.Errorf("/readyz = %d before the grants, want 503", got)
	}
	if _, err := role.GrantMissing(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil || status() != http.StatusOK {
		t.Errorf("after the grants: %v, /readyz %d, want 200", err, status())
	}

	// SIGTERM while it waits is a clean end, not a failed preflight.
	if _, err := admin.Exec(ctx, "REVOKE SELECT ON log_stream_settings FROM "+role.Name); err != nil {
		t.Fatal(err)
	}
	go func() { done <- readyWithRelease(ctx, pool, ready, 10*time.Millisecond) }()
	time.Sleep(50 * time.Millisecond)
	stop()
	if err := <-done; err != nil {
		t.Errorf("readyWithRelease after SIGTERM = %v", err)
	}
}
