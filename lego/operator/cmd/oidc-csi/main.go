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

// oidc-csi is the managed-oidc.csi.bex.co node driver (w41/m9,
// docs/ADR116-managed-oidc.md D9), a DaemonSet that writes each pod's own
// Managed OIDC token files into its ephemeral inline volume
// (internal/oidccsi).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"

	"github.com/bex-co/bex/lego/operator/internal/oidccsi"
	"github.com/bex-co/bex/lego/types/env"
)

type options struct {
	endpoint, nodeID, stateDir, apiURL, metricsAddr string
	refreshAfter                                    time.Duration
}

func parseFlags(args []string) (options, error) {
	var o options
	// Each setting is a flag or, as the DaemonSet passes it, an environment
	// variable: a manifest that names a flag an older image lacks would stop
	// that binary (scripts/manifest_flag_guard.py).
	refreshAfter, err := time.ParseDuration(env.Or("BEX_OIDC_CSI_REFRESH_AFTER", "5m"))
	if err != nil {
		return o, fmt.Errorf("BEX_OIDC_CSI_REFRESH_AFTER: %w", err)
	}
	flags := flag.NewFlagSet("oidc-csi", flag.ContinueOnError)
	flags.StringVar(&o.endpoint, "endpoint", env.Or("BEX_OIDC_CSI_ENDPOINT", "unix:///csi/csi.sock"),
		"the CSI socket the kubelet dials")
	flags.StringVar(&o.nodeID, "node-id", os.Getenv("BEX_OIDC_CSI_NODE_ID"), "this node's name (required)")
	flags.StringVar(&o.stateDir, "state-dir", env.Or("BEX_OIDC_CSI_STATE_DIR", "/run/bex-oidc-csi"),
		"the in-memory directory holding every volume's token files")
	flags.StringVar(&o.apiURL, "api-url", env.Or("BEX_OIDC_CSI_API_URL", "http://bex-api.bex-system.svc:8091"),
		"bex-api's control-plane URL, which answers each pod's tokens")
	flags.DurationVar(&o.refreshAfter, "refresh-after", refreshAfter,
		"how old a volume's tokens may get before a republish fetches new ones")
	flags.StringVar(&o.metricsAddr, "metrics-addr", env.Or("BEX_OIDC_CSI_METRICS_ADDR", ":9810"),
		"address serving /metrics and /healthz")
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	if flags.NArg() > 0 {
		return o, fmt.Errorf("unexpected arguments %q", flags.Args())
	}
	if o.nodeID == "" {
		return o, errors.New("--node-id is required")
	}
	if o.refreshAfter <= 0 {
		return o, fmt.Errorf("--refresh-after=%s must be positive", o.refreshAfter)
	}
	return o, nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(logger, os.Args[1:]); err != nil {
		logger.Error("oidc-csi exited with error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, args []string) error {
	o, err := parseFlags(args)
	if err != nil {
		return err
	}
	socket, ok := strings.CutPrefix(o.endpoint, "unix://")
	if !ok || !filepath.IsAbs(socket) {
		return fmt.Errorf("--endpoint=%q must be unix:///<absolute path>", o.endpoint)
	}
	if err := os.MkdirAll(o.stateDir, 0o700); err != nil {
		return err
	}
	// Only the driver reads the state dir; the bind mounts give each pod its
	// own directory regardless.
	if err := os.Chmod(o.stateDir, 0o700); err != nil {
		return err
	}
	if err := oidccsi.RequireTmpfs(o.stateDir); err != nil {
		return err
	}
	driver := oidccsi.New(oidccsi.Config{
		NodeID:       o.nodeID,
		StateDir:     o.stateDir,
		APIURL:       o.apiURL,
		RefreshAfter: o.refreshAfter,
		Mounter:      oidccsi.NewMounter(),
		Logger:       logger,
	})

	registry := prometheus.NewRegistry()
	registry.MustRegister(oidccsi.NewCollector(driver))
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	metrics := &http.Server{Addr: o.metricsAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	// A socket an earlier run left behind would refuse the listen.
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(socket), 0o750); err != nil {
		return err
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	server := grpc.NewServer()
	driver.Register(server)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	errCh := make(chan error, 2)
	go func() {
		if err := server.Serve(listener); err != nil {
			errCh <- fmt.Errorf("serve %s: %w", socket, err)
		}
	}()
	go func() {
		if err := metrics.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("serve %s: %w", o.metricsAddr, err)
		}
	}()
	logger.Info("starting oidc-csi", "node", o.nodeID, "endpoint", o.endpoint, "state_dir", o.stateDir,
		"api_url", o.apiURL, "refresh_after", o.refreshAfter.String(), "metrics_addr", o.metricsAddr)

	var serveErr error
	select {
	case serveErr = <-errCh:
	case <-ctx.Done():
		logger.Info("shutting down oidc-csi")
	}
	// A publish in flight finishes; one stuck on bex-api ends with its own
	// timeout, or here.
	stopped := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(15 * time.Second):
		server.Stop()
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = metrics.Shutdown(shutdownCtx)
	return serveErr
}
