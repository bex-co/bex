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

// Render's edge answers a Range of up to 499 specs, and the server reads one
// as it does (staticserver.edgeRanges, w6/215). Go reads at most 200 in
// http.ServeContent from 1.26.10 and 1.27.2 and answers more with the whole
// body, so the server raises Go's cap to the edge's (w6/217). The go line of
// go.mod keeps an older Go, which refuses this setting, from building it.
//
//go:debug httpservecontentmaxranges=499

// Command staticserver is the shared static-site origin proxy (w1/m21): the
// always-on serving half of the static_site service type. It watches static_site
// Apps for the host→revision mapping and their edge rules, and serves their
// built output from the object-store origin with signed GETs. The operator
// points each static-site host's Ingress at this server's Service (the same
// by-name backend wiring the wake activator uses). See docs/ADR029-static-sites.md.
package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/bex-co/bex/lego/operator/internal/appwatch"
	"github.com/bex-co/bex/lego/operator/internal/hostingdomain"
	"github.com/bex-co/bex/lego/operator/internal/staticserver"
	"github.com/bex-co/bex/lego/types/env"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var setupLog = ctrl.Log.WithName("staticserver")

const (
	// Public-server timeouts bound slow-header/slow-read/idle connections so a
	// trickle client cannot pin a goroutine + fd open on the shared single-replica
	// server (finding 12). ReadHeaderTimeout caps slow request headers; ReadTimeout
	// caps the whole request read (another method is proxied or answered without
	// reading its body, so a declared-but-withheld body must not pin a goroutine
	// on Go's unread-body drain — w4/029.md #16, w8/319); WriteTimeout caps the
	// response phase (generous so a
	// large-but-legitimate asset over a slow link still completes; a file past
	// the in-memory bound streams under a per-write deadline instead, so its
	// download may take longer, w6/m737); IdleTimeout caps keep-alive idle.
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 120 * time.Second
	idleTimeout       = 120 * time.Second

	// shutdownGrace is how long in-flight responses get to finish after a
	// stop, inside the pod's termination grace period.
	shutdownGrace = 5 * time.Second
)

// newServer builds the static-server HTTP server with the bounding timeouts set
// (finding 12) and its routing, the one construction startup uses. Every path —
// /healthz included — reaches site, so a tenant's objects, rules and fallback
// own it; platform readiness is a TCP probe on this port, not a reserved path
// (w4/m162). The ServeMux stays for its path cleaning ahead of site.
func newServer(addr string, site http.Handler) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("/", site)
	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// newMetricsServer is the internal listener (w37/m1133): the Prometheus
// exposition at /metrics and nothing else. It is not on the Service, so no
// tenant host reaches it, and the tenant listener never serves it: a site's
// /metrics is the site's.
func newMetricsServer(addr string, metrics http.Handler) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", metrics)
	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      readTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// serve runs servers until ctx ends or one of them stops, then shuts every one
// down in order, each waiting up to shutdownGrace for its in-flight responses,
// so the site's listener drains while the metrics one still answers a scrape.
// It returns the error a server stopped with, nil after a clean stop.
func serve(ctx context.Context, servers ...*http.Server) error {
	stopped := make(chan error, len(servers))
	for _, srv := range servers {
		go func() { stopped <- srv.ListenAndServe() }()
	}
	var err error
	select {
	case <-ctx.Done():
	case err = <-stopped:
	}
	shutdown, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	for _, srv := range servers {
		_ = srv.Shutdown(shutdown)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// newLogger is the static server's logger: zap's production mode (JSON at info
// level, with sampling). It is not development mode, where a DPanic panics a
// server that serves every static site on its replica.
func newLogger(out io.Writer) logr.Logger {
	return zap.New(zap.WriteTo(out))
}

func main() {
	ctrl.SetLogger(newLogger(os.Stderr))

	addr := env.Or("BEX_STATIC_ADDR", ":8080")
	metricsAddr := env.Or("BEX_STATIC_METRICS_ADDR", ":9090")
	namespace := os.Getenv("BEX_STATIC_NAMESPACE") // empty => all namespaces
	baseDomain := os.Getenv("BEX_BASE_DOMAIN")
	if err := hostingdomain.ValidateSharedSuffix(baseDomain); err != nil {
		// Per the standing #PSL decision (.pm/DO_NOT_DO.md): the unlisted-suffix
		// finding is ACCEPTED until open signup, and disabling serving over it has
		// caused two production outages — warn loudly, keep serving. Only a
		// malformed domain refuses startup.
		if errors.Is(err, hostingdomain.ErrUnlistedSharedSuffix) {
			setupLog.Error(err,
				"shared tenant hosting suffix is not a private Public Suffix; continuing per the accepted #PSL risk "+
					"(.pm/DO_NOT_DO.md) — cross-tenant cookie isolation is NOT browser-enforced")
		} else {
			setupLog.Error(err, "unsafe shared tenant hosting suffix; refusing startup")
			os.Exit(1)
		}
	}
	endpoint := os.Getenv("BEX_STATIC_S3_ENDPOINT")
	bucket := os.Getenv("BEX_STATIC_S3_BUCKET")
	region := os.Getenv("BEX_STATIC_S3_REGION")
	configured := endpoint != "" && bucket != ""

	// A backstop only: the resolver rebuilds on every static-site watch event.
	resync := time.Minute
	if v := os.Getenv("BEX_STATIC_RESYNC"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			resync = d
		}
	}
	var cacheBytes int64 = staticserver.DefaultCacheBytes
	if v := os.Getenv("BEX_STATIC_CACHE_BYTES"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			cacheBytes = n
		}
	}

	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		setupLog.Error(err, "add client-go scheme")
		os.Exit(1)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		setupLog.Error(err, "add app scheme")
		os.Exit(1)
	}

	ctx := ctrl.SetupSignalHandler()

	// Both modes serve the metrics listener, so a local cluster's scrape
	// target is up too.
	metrics := staticserver.NewMetrics()
	var site http.Handler
	if !configured {
		// Degraded mode: stay Ready (the TCP readiness probe needs only the
		// listener, so the platform can deploy the static-server unconditionally)
		// but answer every request with 503 until the object store is configured
		// (BEX_STATIC_S3_ENDPOINT/BUCKET + the creds Secret).
		setupLog.Info("static origin not configured; serving 503 until BEX_STATIC_S3_ENDPOINT/BUCKET are set")
		site = metrics.Degraded(http.HandlerFunc(originNotConfigured))
	} else {
		cfg, err := ctrl.GetConfig()
		if err != nil {
			setupLog.Error(err, "load kube config")
			os.Exit(1)
		}
		apps, changed, err := appwatch.Start(ctx, cfg, scheme, namespace, func(app *appv1alpha1.App) bool {
			return app.Spec.Type == appv1alpha1.TypeStaticSite
		})
		if err != nil {
			setupLog.Error(err, "watch apps")
			os.Exit(1)
		}
		origin, err := staticserver.NewS3Origin(ctx, endpoint, region, bucket)
		if err != nil {
			setupLog.Error(err, "build s3 origin")
			os.Exit(1)
		}
		if err := origin.Check(ctx); err != nil {
			setupLog.Error(err, "verify static origin credential")
			os.Exit(1)
		}
		resolver := staticserver.NewCachedResolver(apps, namespace, baseDomain)
		if err := resolver.Start(ctx, resync, changed, func(err error) {
			setupLog.Error(err, "refresh static-site snapshot")
		}); err != nil {
			setupLog.Error(err, "build the first static-site snapshot")
			os.Exit(1)
		}
		site = staticserver.New(resolver, origin, cacheBytes).Instrument(metrics)
	}

	setupLog.Info("static-server listening",
		"addr", addr, "metricsAddr", metricsAddr, "bucket", bucket, "namespace", namespace)
	if err := serve(ctx, newServer(addr, site), newMetricsServer(metricsAddr, metrics.Handler())); err != nil {
		setupLog.Error(err, "serve")
		os.Exit(1)
	}
}

// originNotConfigured is the degraded-mode site: every path is 503 until the
// object store is configured.
func originNotConfigured(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "static origin not configured", http.StatusServiceUnavailable)
}
