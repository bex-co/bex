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

// Command sandbox-ports is the sandbox ports edge (w22/m937,
// docs/ADR104-sandbox-render-parity.md § Ports and public URLs): it serves a
// sandbox's exposed ports at https://<sandboxId>--<port>.<BEX_BASE_DOMAIN>,
// HTTP and WebSocket, with no credential, as Render serves
// https://{SANDBOX_ID}--{PORT_NUMBER}.onrender.run.
//
// It holds no secret: it asks bex-api's resolve listener where each host goes
// (BEX_SANDBOX_PORTS_RESOLVE_URL) and Cilium admits only this identity there
// and only Traefik here. Killing public sandbox ports is scaling it to zero in
// GitOps.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandboxports"
	"github.com/bex-co/bex/lego/backend/internal/serve"
)

const (
	publicAddr   = ":8080"
	internalAddr = ":9090"
	// defaultResolveURL is bex-api's sandbox-ports listener
	// (BEX_SANDBOX_PORTS_RESOLVE_ADDR on bex-api).
	defaultResolveURL = "http://bex-api.bex-system.svc.cluster.local:8095"
	// resolveTimeout bounds one resolve; bex-api's own reads stop at 5 s.
	resolveTimeout = 6 * time.Second
	// drainWindow is how long the public listener keeps taking new requests
	// after SIGTERM while /readyz says draining, so Traefik stops routing here
	// first. shutdownTimeout is what open requests get after it; a WebSocket
	// still open then is cut and its client reconnects to another replica.
	// Both fit the pod's 30 s terminationGracePeriodSeconds.
	drainWindow     = 5 * time.Second
	shutdownTimeout = 20 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	resolveURL := strings.TrimSpace(os.Getenv("BEX_SANDBOX_PORTS_RESOLVE_URL"))
	if resolveURL == "" {
		resolveURL = defaultResolveURL
	}
	// Every resolve goes to one host, up to 16 at once from the watch pass;
	// the default 2 idle connections would re-dial on each pass.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 32
	// The replica's ceiling on open requests (ADR104 D11, w22/m938); unset is
	// sandboxports.DefaultMaxOpen. The Deployment sets it beside the memory
	// limit sized for it.
	maxOpen, err := maxOpenFromEnv(os.Getenv("BEX_SANDBOX_PORTS_MAX_OPEN"))
	if err != nil {
		log.Fatalf("sandbox-ports: %v", err)
	}
	metrics := sandboxports.NewMetrics()
	proxy := &sandboxports.Proxy{
		Resolver: &sandboxports.APIResolver{BaseURL: resolveURL, HTTP: &http.Client{Timeout: resolveTimeout, Transport: transport}},
		Metrics:  metrics,
		MaxOpen:  maxOpen,
	}
	// The watch outlives the signal: a request still open while the edge
	// drains is ended by a hide as on any other replica.
	watch, stopWatch := context.WithCancel(context.Background())
	defer stopWatch()
	go proxy.Run(watch)

	ready := &serve.Readiness{}
	internal := &http.Server{Addr: internalAddr, Handler: sandboxports.InternalHandler(metrics, ready),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second}
	internalDone := make(chan error, 1)
	go func() { internalDone <- internal.ListenAndServe() }()
	log.Printf("sandbox-ports: public %s, internal %s, resolving at %s, at most %d open requests", publicAddr, internalAddr, resolveURL, maxOpen)

	// No read or write timeout on the public listener: a WebSocket or a
	// stream lives as long as its two ends do. Only a slow header is cut.
	public := &http.Server{Addr: publicAddr, Handler: proxy, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	if err := serve.UntilShutdown(ctx, public, serve.Options{
		Readiness:       ready,
		DrainWindow:     drainWindow,
		ShutdownTimeout: shutdownTimeout,
	}); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		log.Fatalf("sandbox-ports: serve: %v", err)
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = internal.Shutdown(shutdown)
	if err := <-internalDone; err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("sandbox-ports: internal listener: %v", err)
	}
}

// maxOpenFromEnv reads BEX_SANDBOX_PORTS_MAX_OPEN: "" is
// sandboxports.DefaultMaxOpen, else a positive integer.
func maxOpenFromEnv(v string) (int, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return sandboxports.DefaultMaxOpen, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, errors.New("BEX_SANDBOX_PORTS_MAX_OPEN must be a positive integer, got " + strconv.Quote(v))
	}
	return n, nil
}
