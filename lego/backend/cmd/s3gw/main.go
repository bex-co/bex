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

// Command s3gw is bex-s3, the S3-compatible API (ADR112 D3): the REST protocol
// aws-cli, rclone and boto3 speak, at objects.<BEX_BASE_DOMAIN>. It runs from the
// bex-api image as a Deployment of its own, so a stream of up to 5 GiB for up to
// 30 minutes does not share pods with REST, GraphQL and MCP, and a rollout waits
// for it: on SIGTERM it stops taking new requests and lets its streams finish.
//
// Its environment is what the S3 surface reads and nothing else: the control
// plane's database, OpenFGA, OpenBao and Kratos' admin API (to authorize as an
// access key's creator and hold the workspace's login requirements), and the
// read-write Wasabi pair. Without the database or the Wasabi pair it stays up
// and answers 503 ServiceUnavailable, as objectgw does, so a cluster without
// them does not crash-loop. It mounts no REST, GraphQL, MCP or OAuth route.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/dbrole"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/s3gw"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/serve"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/twofactor"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		log.Fatalf("bex-s3: %v", err)
	}
	if err := run(ctx, cfg, listen{s3: s3gw.Addr, probes: s3gw.ProbeAddr, drain: drainWindow, poll: dbrole.ReleasePoll}); err != nil {
		log.Fatalf("bex-s3: %v", err)
	}
}

// listen is where and how run serves; the tests give their own.
type listen struct {
	s3, probes  string
	drain, poll time.Duration
}

// run serves until ctx ends and the last stream has finished. An error is one
// that a restart may fix.
func run(ctx context.Context, cfg *config, on listen) error {
	registry := prometheus.NewRegistry()
	registry.MustRegister(prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))

	// Probes answer from here on, so a gateway that still waits for its database
	// is alive and not Ready instead of restarted.
	ready := &serve.Readiness{}
	ready.StartWaiting()
	probe := probeServer(on.probes, ready, registry)
	probeDone := make(chan error, 1)
	go func() { probeDone <- probe.ListenAndServe() }()

	var gw *s3gw.Gateway
	if reason := cfg.degradedReason(); reason != "" {
		log.Printf("bex-s3: %s; serving 503 until it is installed", reason)
		gw = s3gw.NewDegraded()
	} else {
		pool, err := store.NewControlPlanePool(ctx, cfg.DBURI, store.ConsumerPoolConns)
		if err != nil {
			return fmt.Errorf("database config: %w", err)
		}
		defer pool.Close()
		// The login may hold what s3gw.sql grants and nothing else. A table, column
		// or grant it lacks is a pod that is not Ready and says why, while the old
		// pods serve, never one failed request in a hundred.
		if err := dbrole.S3Gateway.WaitForRelease(ctx, pool, on.poll); err != nil {
			if ctx.Err() != nil {
				log.Printf("bex-s3: stopped while it waited for its database")
				return nil
			}
			return fmt.Errorf("database preflight: %w", err)
		}
		var finish func()
		gw, finish = build(ctx, cfg, registry, store.NewPGStore(pool))
		defer finish()
	}

	public := s3gw.NewServer(on.s3, gw)
	log.Printf("bex-s3: S3 on %s, probes and metrics on %s", on.s3, on.probes)
	ready.Started()

	// The S3 listener keeps serving through the drain window while readiness
	// says draining, then Shutdown waits for every stream to finish, up to the
	// stream deadline plus a margin that fits the pod's grace period.
	err := runUntilStopped(ctx, public, ready, on.drain)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("bex-s3: serve: %v", err)
	}
	probeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = probe.Shutdown(probeCtx)
	if err := <-probeDone; err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("bex-s3: probe server: %v", err)
	}
	return nil
}

// runUntilStopped serves srv until ctx ends and then drains it: readiness flips to
// draining, srv keeps taking new requests for window so the edge stops routing
// here, then Shutdown refuses new connections and waits for every stream in
// flight to finish, up to the stream deadline plus the margin.
func runUntilStopped(ctx context.Context, srv *http.Server, ready *serve.Readiness, window time.Duration) error {
	return serve.UntilShutdown(ctx, srv, serve.Options{
		Readiness:       ready,
		DrainWindow:     window,
		ShutdownTimeout: objectstorage.StreamDeadline + shutdownMargin,
	})
}

// drainWindow is how long the S3 listener keeps taking new requests after
// SIGTERM, while readiness reports draining, so Traefik and kube-proxy stop
// routing here before the listener closes. shutdownMargin is what the stream
// deadline gets on top: the pod's terminationGracePeriodSeconds (2,100) covers
// the window, the deadline (1,800) and this.
const (
	drainWindow    = 10 * time.Second
	shutdownMargin = 60 * time.Second
)

// openBaoRole reads the access keys' secrets and nothing else
// (scripts/ops/bao-k8s-auth.sh, ADR112 D3).
const openBaoRole = "bex-s3gw"

// build wires the S3 surface over the control plane, OpenFGA, OpenBao, Kratos
// and Wasabi. It returns what to call once the server has drained, which writes
// the last of the meters.
//
// What st is wired to is what the gateway's database login must be able to do
// (dbrole/s3gw.sql). The Base gets no workspace resolver: a request names its
// key's workspace in every call, so nothing resolves one from a membership.
func build(ctx context.Context, cfg *config, registry *prometheus.Registry, st *store.PGStore) (*s3gw.Gateway, func()) {
	// Billing: a write that grows what a workspace under billing enforcement
	// stores is refused, as bex-api refuses it (ADR112 D3, w22/m1211).
	//
	// QueuedRole: a key acts with no more than its creator's role, also while
	// OpenFGA has yet to take it (ADR024 § Guardrails).
	base := &core.Base{
		Namespace: cfg.Namespace, Authz: authz.NewOpenFGAChecker(cfg.OpenFGAURL, cfg.OpenFGAToken), Audit: st, Billing: st,
		QueuedRole: core.QueuedRoleAfterGlance(st),
	}

	// The workspace's login requirements (two-factor, Google login, an org's
	// login methods) hold for an S3 key as they do for an SSH key. They need
	// Kratos' admin API; without it a workspace that requires one fails closed.
	// The same API says whether a key's creator has verified their email.
	var emailVerification func(context.Context, string) (human, verified bool, err error)
	tf := twofactor.Config{Settings: st, Metrics: twofactor.NewMetrics(registry)}
	if cfg.KratosAdminURL != "" {
		ids := workspaces.NewKratosIdentities(cfg.KratosAdminURL)
		tf.Enrollment, tf.Google, tf.Passwords = ids, ids, ids
		emailVerification = (&workspaces.CredentialOwners{Identities: ids}).EmailVerification
	}
	base.TwoFactor = twofactor.New(tf)

	svc := objectstorage.NewService(st, objectstorage.NewStores(cfg.ObjectStorage))
	svc.SetUsageSink(st)
	finish := runMeter(ctx, svc)
	keys := accessKeys(cfg, st)
	metrics := s3gw.NewMetrics(registry, svc.StreamLoad)
	return s3gw.New(s3gw.Config{Service: svc, Keys: keys, Base: base, EmailVerification: emailVerification, TrustedProxies: cfg.TrustedProxies, Metrics: metrics}), finish
}

// runMeter flushes svc's transfer meters until the function it returns is called,
// which writes the last of them. ctx ending does not stop it: SIGTERM ends ctx,
// and what a stream sends while the server drains is billed too.
func runMeter(ctx context.Context, svc *objectstorage.Service) (finish func()) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.RunMeter(ctx, objectstorage.TransferFlushInterval)
	}()
	return func() {
		cancel()
		<-done
	}
}

// accessKeys reads the S3 access keys: the rows from repo, the secrets from
// OpenBao as openBaoRole.
func accessKeys(cfg *config, repo objectstorage.AccessKeyRepository) *objectstorage.AccessKeys {
	return objectstorage.NewAccessKeys(repo, secrets.NewOpenBaoStoreAs(cfg.OpenBaoURL, cfg.OpenBaoJWTPath, openBaoRole))
}

// probeServer serves /healthz (liveness, always 200 once the process is up),
// /readyz (200 until draining) and /metrics, on the port nothing else uses, so a
// bucket named healthz or metrics is never shadowed.
func probeServer(addr string, ready *serve.Readiness, registry *prometheus.Registry) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("GET /readyz", ready.Handler())
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	return &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
}
