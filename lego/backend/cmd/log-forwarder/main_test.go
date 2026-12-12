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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/logforward"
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
	h := probeMux(reg)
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
