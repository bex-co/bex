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
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
)

// Handler is one proxy's connection handler, with an empty routing table and
// what admission reads.
type Handler func(conn net.Conn, trusted []netip.Prefix, limiter *sniproxy.Limiter, meter *sniproxy.ByteMeter)

// outcome is what a client sees of the connection it opened.
type outcome string

const (
	// held: the connection stays open, waiting for the rest of its handshake.
	held outcome = "held open"
	// shed: the connection is closed at once.
	shed outcome = "closed at once"
	// timedOut: the connection is closed once the pre-header timeout passes.
	timedOut outcome = "closed at the pre-header timeout"
)

// opening is one connection of an admission case.
type opening struct {
	// first is what the client sends first: a PROXY header, other bytes, or
	// nothing.
	first string
	// afterEarlierLeave closes every earlier connection, and waits for its
	// handler to return, before this one opens.
	afterEarlierLeave bool
	want              outcome
}

// from is the PROXY v1 header a trusted peer sends for client.
func from(client string) string {
	return "PROXY TCP4 " + client + " 203.0.113.1 40000 5432\r\n"
}

// admissionCases are what both proxies' handlers must do with a connection
// before it has said what it wants.
var admissionCases = []struct {
	name string
	// untrusted runs the case with no peer trusted to send a PROXY header.
	untrusted               bool
	preHeader               time.Duration
	maxSource, maxHandshake int
	openings                []opening
	// shed counts the connections a cap shed, by reason.
	shed map[string]float64
}{
	{
		name:      "a client that sends nothing is closed when its pre-header timeout passes",
		preHeader: 200 * time.Millisecond,
		openings:  []opening{{first: "", want: timedOut}},
	},
	{
		name:     "a malformed PROXY header is closed, and no cap counts it",
		openings: []opening{{first: "PROXY TCP4 not-an-address 203.0.113.1 40000 5432\r\n", want: shed}},
	},
	{
		name:      "a PROXY header from a peer nobody trusts is closed, and no cap counts it",
		untrusted: true,
		openings:  []opening{{first: from("203.0.113.9"), want: shed}},
	},
	{
		name:      "the per-source cap counts the client a PROXY header names, not the peer",
		maxSource: 1,
		openings: []opening{
			{first: from("203.0.113.9"), want: held},
			{first: from("203.0.113.10"), want: held},
			{first: from("203.0.113.9"), want: shed},
		},
		shed: map[string]float64{sniproxy.ScopeSource: 1},
	},
	{
		name:      "a client that sends no PROXY header counts as its peer",
		maxSource: 1,
		openings: []opening{
			{first: "\x16", want: held},
			{first: "\x16", want: shed},
		},
		shed: map[string]float64{sniproxy.ScopeSource: 1},
	},
	{
		name:         "the handshake cap counts one network's unfinished handshakes",
		maxHandshake: 2,
		openings: []opening{
			{first: from("198.51.100.1"), want: held},
			{first: from("198.51.100.2"), want: held},
			{first: from("198.51.100.3"), want: shed},
			{first: from("192.0.2.1"), want: held},
		},
		shed: map[string]float64{sniproxy.ScopeHandshake: 1},
	},
	{
		name:      "a client shed at the handshake cap gives its source slot back",
		maxSource: 1, maxHandshake: 1,
		openings: []opening{
			{first: from("198.51.100.1"), want: held},
			{first: from("198.51.100.2"), want: shed},
			{first: from("198.51.100.2"), afterEarlierLeave: true, want: held},
		},
		shed: map[string]float64{sniproxy.ScopeHandshake: 1},
	},
	{
		name:      "a connection that ends frees its source and handshake slots",
		maxSource: 1, maxHandshake: 1,
		openings: []opening{
			{first: from("198.51.100.1"), want: held},
			{first: from("198.51.100.1"), afterEarlierLeave: true, want: held},
		},
	},
}

// RequireAdmission runs the admission cases both proxies share against handle
// (w22/m1217): sniproxy.Admit's deadline, PROXY trust and caps, as a client
// sees them, and the reasons a cap meters. The cases set the process's
// pre-header timeout, so they run one at a time, and so must the test.
func RequireAdmission(t *testing.T, handle Handler) {
	t.Helper()
	for _, tc := range admissionCases {
		t.Run(tc.name, func(t *testing.T) {
			preHeader := tc.preHeader
			if preHeader == 0 {
				// Long enough that a held connection outlives its checks.
				preHeader = 5 * time.Second
			}
			previous := sniproxy.SetPreHeaderTimeout(preHeader)
			t.Cleanup(func() { sniproxy.SetPreHeaderTimeout(previous) })
			var trusted []netip.Prefix
			if !tc.untrusted {
				trusted = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
			}
			limiter := sniproxy.NewLimiter(0, tc.maxSource)
			limiter.SetHandshakeLimit(tc.maxHandshake)
			registry := prometheus.NewRegistry()
			meter := sniproxy.NewByteMeter(registry, "admission_test", "test")

			addr, awaitHandlers := serveEach(t, func(conn net.Conn) { handle(conn, trusted, limiter, meter) })
			var open []net.Conn
			for i, o := range tc.openings {
				if o.afterEarlierLeave {
					for _, conn := range open {
						_ = conn.Close()
					}
					awaitHandlers(t)
				}
				// Before the dial: the proxy's timeout runs from its accept, and
				// a test that stalled after dialing read the timeout as a
				// connection closed at once (w6/442).
				opened := time.Now()
				conn, err := net.Dial("tcp", addr)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = conn.Close() })
				open = append(open, conn)
				if _, err := conn.Write([]byte(o.first)); err != nil {
					t.Fatal(err)
				}
				if got := observe(conn, o.want, preHeader, opened); got != o.want {
					t.Fatalf("connection %d (%q) was %s, want %s", i+1, o.first, got, o.want)
				}
			}
			for _, reason := range []string{sniproxy.ScopeSource, sniproxy.ScopeHandshake, sniproxy.ScopeResource, "global"} {
				if got := rejected(t, registry, reason); got != tc.shed[reason] {
					t.Errorf("connections shed for %s = %v, want %v", reason, got, tc.shed[reason])
				}
			}
		})
	}
}

// serveEach hands every connection addr accepts to handle, until the test
// ends, and returns what waits for the handlers of every connection a client
// has already seen handled. A count, not a sync.WaitGroup: a client learns its
// connection was accepted over the socket, which the race detector cannot see,
// so to it each Add from zero would race the Wait before.
func serveEach(t *testing.T, handle func(net.Conn)) (addr string, awaitHandlers func(*testing.T)) {
	t.Helper()
	ln, err := net.Listen("tcp", loopbackAnyPort)
	if err != nil {
		t.Fatal(err)
	}
	var running atomic.Int64
	awaitHandlers = func(t *testing.T) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); running.Load() > 0; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%d connection handlers still run 5 s after their clients left", running.Load())
			}
		}
	}
	t.Cleanup(func() {
		_ = ln.Close()
		awaitHandlers(t)
	})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			running.Add(1)
			go func() {
				defer running.Add(-1)
				handle(conn)
			}()
		}
	}()
	return ln.Addr().String(), awaitHandlers
}

// observe reads conn until it can tell want from the other outcomes: a held
// connection is still open when a short read gives up, and a closed one ends
// the read, at once or once the pre-header timeout has passed since opened.
func observe(conn net.Conn, want outcome, preHeader time.Duration, opened time.Time) outcome {
	wait := 3 * time.Second
	if want == held {
		wait = 300 * time.Millisecond
	}
	_ = conn.SetReadDeadline(time.Now().Add(wait))
	_, err := conn.Read(make([]byte, 1))
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return held
	}
	if time.Since(opened) < preHeader*3/4 {
		return shed
	}
	return timedOut
}

// rejected is the count of connections registry's meter shed for reason.
func rejected(t *testing.T, registry *prometheus.Registry, reason string) float64 {
	t.Helper()
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		if family.GetName() != "bex_admission_test_connections_rejected_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "reason" && label.GetValue() == reason {
					return metric.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}
