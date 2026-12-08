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

package sniproxytest

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
)

func noopBuild(onAddrs func(addr, metricsAddr string)) Build {
	return func(mgr manager.Manager, addr, metricsAddr string) (*sniproxy.Process, error) {
		if onAddrs != nil {
			onAddrs(addr, metricsAddr)
		}
		loaded := &sniproxy.Loaded{}
		reconciler := reconcile.Func(func(_ context.Context, req reconcile.Request) (reconcile.Result, error) {
			loaded.Applied(req.NamespacedName)
			return reconcile.Result{}, nil
		})
		if err := ctrl.NewControllerManagedBy(mgr).For(&sniproxy.Database{}).Complete(reconciler); err != nil {
			return nil, err
		}
		registry := prometheus.NewRegistry()
		return &sniproxy.Process{
			Manager: mgr, Routes: &sniproxy.DatabaseList{}, Loaded: loaded,
			Addr: addr, MetricsAddr: metricsAddr,
			Limiter: sniproxy.NewLimiter(16, 0), Meter: sniproxy.NewByteMeter(registry, "test_proxy", "postgres"),
			Gatherer: registry, Log: logr.Discard(),
			Handle: func(conn net.Conn) { _ = conn.Close() },
		}, nil
	}
}

// Regression test for w36/003: Start must not pre-allocate and release
// ephemeral loopback ports before Process.Run listens, because another parallel
// test server can claim that released port and trigger a false positive in
// RequireClosed / RequireNothingOpensWhileTheListFails.
func TestStartUsesKernelAssignedPortsNotReleasedEphemeralPorts(t *testing.T) {
	t.Parallel()
	var gotAddr, gotMetricsAddr string
	api := API{Mode: NeverAnswers, Resource: "databases"}
	s := Start(t, api.Start(t), time.Minute, noopBuild(func(addr, metricsAddr string) {
		gotAddr, gotMetricsAddr = addr, metricsAddr
	}))

	for name, addr := range map[string]string{"addr": gotAddr, "metricsAddr": gotMetricsAddr} {
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("SplitHostPort(%s=%q): %v", name, addr, err)
		}
		if port != "0" {
			// Prove why a non-zero pre-allocated port is a TOCTOU flake: an
			// unrelated listener can immediately claim it while the proxy is
			// still blocked waiting for routes.
			if ln, err := net.Listen("tcp", addr); err == nil {
				t.Cleanup(func() { _ = ln.Close() })
			}
			t.Errorf("%s=%q uses a pre-allocated ephemeral port instead of :0", name, addr)
		}
	}

	// Unrelated loopback listeners opening while the proxy is waiting must not
	// be mistaken for the proxy opening.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	s.RequireClosed(t, 100*time.Millisecond)
	s.Signal()
	if err := s.Wait(t, 10*time.Second); err != nil {
		t.Fatalf("Wait returned %v", err)
	}
}

// Regression test for w36/003: Refuses mode must reject connections via
// rest.Config.Dial instead of pointing at a released ephemeral port that a
// parallel fake API server could claim.
func TestRefusesAPIConfigDoesNotDependOnReleasedEphemeralPort(t *testing.T) {
	t.Parallel()
	cfg := API{Mode: Refuses, Resource: "databases"}.Start(t)
	if cfg.Dial == nil {
		t.Fatalf("Refuses config (%s) has nil Dial; relies on a released ephemeral port", cfg.Host)
	}
	conn, err := cfg.Dial(context.Background(), "tcp", "127.0.0.1:1")
	if conn != nil {
		_ = conn.Close()
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatalf("Refuses Dial returned %v, want ECONNREFUSED", err)
	}
}

// Verify that Start detects listeners opened through Process.Listen and
// records the Prometheus metrics listener so cleanup can drain cleanly.
func TestStartedTracksOpenedAndActiveListeners(t *testing.T) {
	t.Parallel()
	api := API{Mode: Answers, Resource: "databases"}
	s := Start(t, api.Start(t), time.Minute, noopBuild(nil))
	s.AwaitOpen(t, 30*time.Second)

	if addr := s.opened(); addr == "" {
		t.Fatal("opened() returned empty after AwaitOpen succeeded")
	}
	for deadline := time.Now().Add(5 * time.Second); s.activeMetricsAddr() == "" && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
	}
	if addr := s.activeMetricsAddr(); addr == "" {
		t.Fatal("activeMetricsAddr() remained empty after proxy opened")
	}
}

// Verify that trackedListener marks the address inactive before closing the
// underlying listener, preventing accepting() from ever dialing a released port.
func TestTrackedListenerMarksInactiveBeforeClose(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	s := &Started{
		everOpened: []string{addr},
		active:     map[string]struct{}{addr: {}},
	}
	var stillBoundDuringCallback bool
	tl := &trackedListener{
		Listener: ln,
		onClose: func() {
			// Because onClose runs before ln.Close(), dialing addr must still
			// reach this listener rather than a released port.
			conn, dialErr := net.DialTimeout("tcp", addr, 100*time.Millisecond)
			if dialErr == nil {
				stillBoundDuringCallback = true
				_ = conn.Close()
			}
			s.mu.Lock()
			delete(s.active, addr)
			s.mu.Unlock()
		},
	}
	if s.accepting() != addr {
		t.Fatalf("accepting() = %q while listener is active, want %q", s.accepting(), addr)
	}
	if err := tl.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !stillBoundDuringCallback {
		t.Fatal("underlying listener was closed before onClose marked it inactive")
	}
	if s.accepting() != "" {
		t.Fatalf("accepting() = %q after Close, want empty", s.accepting())
	}
	// opened() still remembers the listener so RequireClosed /
	// RequireNothingOpensWhileTheListFails cannot miss a brief open-and-close.
	if s.opened() != addr {
		t.Fatalf("opened() = %q after Close, want %q", s.opened(), addr)
	}
}
