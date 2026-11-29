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

// Command image-pull-proxy runs the egress-routed TLS-passthrough HTTP CONNECT
// proxy for external OCI registry traffic (docs/ADR125-stable-tenant-egress.md
// D12). Configured purely via environment variables so manifests never pass
// CLI flags ahead of a binary pin.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/imagepullproxy"
)

const (
	defaultAddr         = ":3128"
	defaultDrainSeconds = 15
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("image-pull-proxy exited with error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	addr := strings.TrimSpace(os.Getenv("BEX_IMAGE_PULL_PROXY_ADDR"))
	if addr == "" {
		addr = defaultAddr
	}
	allowedPorts, err := imagepullproxy.ParseAllowedPorts(os.Getenv("BEX_IMAGE_PULL_PROXY_ALLOWED_PORTS"))
	if err != nil {
		return fmt.Errorf("BEX_IMAGE_PULL_PROXY_ALLOWED_PORTS: %w", err)
	}
	maxConns, err := positiveIntEnv("BEX_IMAGE_PULL_PROXY_MAX_CONNS", imagepullproxy.DefaultMaxConcurrentTunnels)
	if err != nil {
		return err
	}
	dialTimeout, err := positiveDurationEnv("BEX_IMAGE_PULL_PROXY_DIAL_TIMEOUT", imagepullproxy.DefaultDialTimeout)
	if err != nil {
		return err
	}
	idleTimeout, err := positiveDurationEnv("BEX_IMAGE_PULL_PROXY_IDLE_TIMEOUT", imagepullproxy.DefaultIdleTimeout)
	if err != nil {
		return err
	}
	maxDuration, err := positiveDurationEnv("BEX_IMAGE_PULL_PROXY_MAX_DURATION", imagepullproxy.DefaultMaxTunnelDuration)
	if err != nil {
		return err
	}
	drainSeconds, err := nonNegativeIntEnv("BEX_IMAGE_PULL_PROXY_DRAIN_SECONDS", defaultDrainSeconds)
	if err != nil {
		return err
	}

	proxy := imagepullproxy.New(imagepullproxy.Config{
		AllowedPorts:         allowedPorts,
		DialTimeout:          dialTimeout,
		IdleTimeout:          idleTimeout,
		MaxTunnelDuration:    maxDuration,
		MaxConcurrentTunnels: maxConns,
		Logger:               logger,
	})

	srv := &http.Server{
		Addr:              addr,
		Handler:           proxy,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting image-pull-proxy", "addr", addr, "max_conns", maxConns)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	proxy.StartDrain()
	logger.Info("draining image-pull-proxy", "drain_seconds", drainSeconds)
	if drainSeconds > 0 {
		timer := time.NewTimer(time.Duration(drainSeconds) * time.Second)
		select {
		case <-timer.C:
		case err := <-errCh:
			timer.Stop()
			return err
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	shutdownErr := srv.Shutdown(shutdownCtx)
	proxy.CloseActive()
	if err := <-errCh; err != nil {
		return err
	}
	return shutdownErr
}

func positiveIntEnv(name string, def int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("%s=%q must be a positive integer", name, raw)
	}
	return v, nil
}

func nonNegativeIntEnv(name string, def int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("%s=%q must be a non-negative integer", name, raw)
	}
	return v, nil
}

func positiveDurationEnv(name string, def time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return def, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s=%q must be a positive duration", name, raw)
	}
	return d, nil
}
