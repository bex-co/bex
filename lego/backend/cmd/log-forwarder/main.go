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

// Command log-forwarder is the log stream forwarder (ADR129): it reads each
// streaming workspace's lines from Loki and writes them as RFC 5424 syslog over
// TLS to the endpoint the workspace set through /v1/logs/streams. It runs from
// the bex-api image as a Deployment of its own, apart from bex-api, with egress
// to the public internet only (deploy/gitops/base/log-forwarder-egress.yaml)
// and a dialer that refuses a non-public address at every dial.
//
// Its environment is what it reads and nothing else: the control plane's
// database (the settings), OpenBao (the tokens), Loki (the lines) and the
// cluster's App, Database and KeyValue objects (which resource a line is).
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/dbrole"
	"github.com/bex-co/bex/lego/backend/internal/logforward"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/metricsstream"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/serve"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/netutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	probeAddr = ":9090"
	// openBaoRole reads the log stream tokens and nothing else
	// (scripts/ops/bao-k8s-auth.sh, ADR129 D4).
	openBaoRole = "bex-log-forwarder"
)

type config struct {
	DBURI, OpenBaoURL, OpenBaoJWTPath, LokiURL string
	// PromURL, when set, turns on the metrics stream exporter (w6/m1003).
	PromURL string
}

func loadConfig(getenv func(string) string) (*config, error) {
	get := func(k string) string { return strings.TrimSpace(getenv(k)) }
	cfg := &config{
		DBURI: get("BEX_CP_DB_URI"), OpenBaoURL: get("BEX_OPENBAO_URL"),
		OpenBaoJWTPath: get("BEX_OPENBAO_JWT_PATH"), LokiURL: get("BEX_LOKI_URL"), PromURL: get("BEX_PROM_URL"),
	}
	var missing []string
	for name, v := range map[string]string{"BEX_CP_DB_URI": cfg.DBURI, "BEX_OPENBAO_URL": cfg.OpenBaoURL, "BEX_LOKI_URL": cfg.LokiURL} {
		if v == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s not set", strings.Join(missing, ", "))
	}
	return cfg, nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		log.Fatalf("log-forwarder: %v", err)
	}
	pool, err := store.NewControlPlanePool(ctx, cfg.DBURI, store.ConsumerPoolConns)
	if err != nil {
		log.Fatalf("log-forwarder: database config: %v", err)
	}
	defer pool.Close()
	if err := appv1alpha1.AddToScheme(scheme.Scheme); err != nil {
		log.Fatalf("log-forwarder: register schemes: %v", err)
	}
	kube, err := client.New(ctrl.GetConfigOrDie(), client.Options{Scheme: scheme.Scheme})
	if err != nil {
		log.Fatalf("log-forwarder: Kubernetes client: %v", err)
	}

	registry := prometheus.NewRegistry()
	registry.MustRegister(prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	tokens := secrets.NewOpenBaoStoreAs(cfg.OpenBaoURL, cfg.OpenBaoJWTPath, openBaoRole)
	fwd := &logforward.Forwarder{
		Settings:  store.NewPGStore(pool),
		Tokens:    tokens,
		Resources: logforward.K8sLister{Client: kube},
		Deploys:   store.NewPGStore(pool),
		Source:    &logforward.Loki{Base: cfg.LokiURL},
		Dial:      logforward.DialTLS(10 * time.Second),
		Metrics:   logforward.NewMetrics(registry),
	}
	logforward.RegisterGauges(registry, fwd.Health)

	if cfg.PromURL != "" {
		pg := store.NewPGStore(pool)
		exporter := &metricsstream.Exporter{
			Settings:   pg,
			Tokens:     tokens,
			Workloads:  metricsstream.K8sWorkloads{Client: kube},
			Datastores: metricsstream.K8sWorkloads{Client: kube},
			Query:      metricsstream.PrometheusQuery(&http.Client{Timeout: 30 * time.Second}, cfg.PromURL),
			// Slow locks are counted from the Postgres log lines in Loki (ADR129 D13).
			LockWaits: metrics.NewLokiLockWaitsSource(cfg.LokiURL, &http.Client{Timeout: 30 * time.Second}),
			// A status code the edge's counters name by class is read from the
			// request log in Loki, and its count kept in the database (ADR129 D12).
			RequestLines: metrics.NewStreamCodes(cfg.LokiURL, &http.Client{Timeout: 30 * time.Second}),
			CodeTotals:   pg,
			// Deliveries dial public addresses only, as the log senders do (ADR129 D3).
			HTTP: &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
				DialContext:         netutil.SafeDialContext(10 * time.Second),
				TLSHandshakeTimeout: 10 * time.Second,
			}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
			Metrics: metricsstream.NewExporterMetrics(registry),
		}
		go exporter.Run(ctx)
	}

	ready := &serve.Readiness{}
	ready.StartWaiting()
	go func() {
		if err := readyWithRelease(ctx, pool, ready, dbrole.ReleasePoll); err != nil {
			log.Fatalf("log-forwarder: database preflight: %v", err)
		}
	}()
	probe := &http.Server{Addr: probeAddr, Handler: probeMux(registry, ready), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := probe.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("log-forwarder: probe server: %v", err)
		}
	}()
	log.Printf("log-forwarder: running; probes and metrics on %s", probeAddr)
	fwd.Run(ctx)
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = probe.Shutdown(shutdown)
}

// readyWithRelease makes the pod Ready once its database has this release's
// migrations and its login every privilege of log-forwarder.sql, and returns what
// waiting cannot fix. The forwarder does not wait for it: the old pod is gone
// before this one starts (Recreate), so a wait would stop every stream, where a
// missing grant stops only the query that needs it. The pod that is not Ready
// says what it misses.
func readyWithRelease(ctx context.Context, pool *pgxpool.Pool, ready *serve.Readiness, poll time.Duration) error {
	err := dbrole.LogForwarder.WaitForRelease(ctx, pool, poll)
	if err == nil {
		ready.Started()
	} else if ctx.Err() != nil {
		return nil
	}
	return err
}

// probeMux serves /healthz, /readyz and /metrics.
func probeMux(registry *prometheus.Registry, ready *serve.Readiness) http.Handler {
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}
	mux.HandleFunc("GET /healthz", ok)
	mux.Handle("GET /readyz", ready.Handler())
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	return mux
}
