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

// sfs-agent is the shared-filesystem store's agent (w6/m888,
// docs/ADR104-sandbox-render-parity.md § Shared filesystems), a sidecar of
// the sfs-store pod running as root with CAP_SYS_ADMIN. It creates each SFS
// directory with its own XFS project and hard limits for bex-api, holds every
// workspace to its totals, deletes a filesystem or a workspace's tree and
// removes its files in the background, and exports the bex_sfs_* metrics
// (internal/sfsstore).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/bex-co/bex/lego/operator/internal/sfsstore"
)

const (
	quotaXFS  = "xfs"
	quotaNone = "none"
)

type options struct {
	root, listen, metricsListen, quota string
	filesystemLimit, workspaceLimit    uint64
	workspaceFileLimit                 uint64
	rebalanceInterval                  time.Duration
}

func parseFlags(args []string) (options, error) {
	var o options
	var filesystemLimit, workspaceLimit string
	flags := flag.NewFlagSet("sfs-agent", flag.ContinueOnError)
	flags.StringVar(&o.root, "root", "/srv/sfs/data",
		"the exported tree, holding one <workspace>-sandbox directory per workspace")
	flags.StringVar(&o.listen, "listen", ":8080", "address of the API bex-api calls")
	flags.StringVar(&o.metricsListen, "metrics-listen", ":9100", "address serving /metrics and /healthz")
	flags.StringVar(&filesystemLimit, "filesystem-limit", "100Gi",
		"cap of each shared filesystem (a Kubernetes quantity)")
	flags.StringVar(&workspaceLimit, "workspace-limit", "200Gi",
		"cap of a workspace's shared filesystems together (a Kubernetes quantity)")
	flags.Uint64Var(&o.workspaceFileLimit, "workspace-file-limit", 26_214_400,
		"cap of the files and directories in a workspace's shared filesystems together; any one of them may hold them all")
	flags.DurationVar(&o.rebalanceInterval, "rebalance-interval", 15*time.Second,
		"how often every workspace's limits are recomputed")
	flags.StringVar(&o.quota, "quota", quotaXFS,
		"xfs: enforce limits with XFS project quotas; "+
			"none: no limits, usage from walking the tree (local clusters without XFS quotas)")
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	if flags.NArg() > 0 {
		return o, fmt.Errorf("unexpected arguments %q", flags.Args())
	}
	var err error
	if o.filesystemLimit, err = parseBytes("filesystem-limit", filesystemLimit); err != nil {
		return o, err
	}
	if o.workspaceLimit, err = parseBytes("workspace-limit", workspaceLimit); err != nil {
		return o, err
	}
	if o.workspaceFileLimit == 0 {
		return o, errors.New("--workspace-file-limit must be positive")
	}
	if o.rebalanceInterval <= 0 {
		return o, fmt.Errorf("--rebalance-interval=%s must be positive", o.rebalanceInterval)
	}
	if o.quota != quotaXFS && o.quota != quotaNone {
		return o, fmt.Errorf("--quota=%q must be %s or %s", o.quota, quotaXFS, quotaNone)
	}
	return o, nil
}

func parseBytes(name, raw string) (uint64, error) {
	q, err := resource.ParseQuantity(raw)
	if err != nil {
		return 0, fmt.Errorf("--%s=%q: %w", name, raw, err)
	}
	n, ok := q.AsInt64()
	if !ok || n <= 0 {
		return 0, fmt.Errorf("--%s=%q must be a positive whole number of bytes", name, raw)
	}
	return uint64(n), nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(logger, os.Args[1:]); err != nil {
		logger.Error("sfs-agent exited with error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, args []string) error {
	o, err := parseFlags(args)
	if err != nil {
		return err
	}
	cfg := sfsstore.Config{
		Root:               o.root,
		FilesystemLimit:    o.filesystemLimit,
		WorkspaceLimit:     o.workspaceLimit,
		WorkspaceFileLimit: o.workspaceFileLimit,
		Logger:             logger,
	}
	// The store pod's nfs container creates the export root too; whichever
	// container starts first makes it, so neither waits on the other.
	if err := os.MkdirAll(o.root, 0o755); err != nil {
		return err
	}
	if o.quota == quotaXFS {
		kernel, err := sfsstore.OpenXFS(o.root)
		if err != nil {
			return err
		}
		defer closeQuietly(kernel)
		cfg.Kernel = kernel
	}
	store, err := sfsstore.New(cfg)
	if err != nil {
		return err
	}

	registry := prometheus.NewRegistry()
	registry.MustRegister(sfsstore.NewCollector(store))
	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	metricsMux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})
	servers := []*http.Server{
		{Addr: o.listen, Handler: sfsstore.NewHandler(store, logger), ReadHeaderTimeout: 10 * time.Second},
		{Addr: o.metricsListen, Handler: metricsMux, ReadHeaderTimeout: 10 * time.Second},
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	errCh := make(chan error, len(servers))
	for _, srv := range servers {
		go func() {
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("serve %s: %w", srv.Addr, err)
			}
		}()
	}
	var background sync.WaitGroup
	background.Go(func() { store.Run(ctx, o.rebalanceInterval) })
	background.Go(func() { store.Reap(ctx) })
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		background.Wait()
	}()
	logger.Info("starting sfs-agent", "root", o.root, "quota", o.quota, "listen", o.listen,
		"metrics_listen", o.metricsListen, "filesystem_limit_bytes", o.filesystemLimit,
		"workspace_limit_bytes", o.workspaceLimit, "workspace_file_limit", o.workspaceFileLimit,
		"rebalance_interval", o.rebalanceInterval.String())

	var serveErr error
	select {
	case serveErr = <-errCh:
		stop()
	case <-ctx.Done():
		logger.Info("shutting down sfs-agent")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, srv := range servers {
		_ = srv.Shutdown(shutdownCtx)
	}
	select {
	case <-stopped:
	case <-shutdownCtx.Done():
	}
	return serveErr
}

func closeQuietly(c io.Closer) {
	_ = c.Close()
}
