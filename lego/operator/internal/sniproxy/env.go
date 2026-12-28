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

package sniproxy

import (
	"fmt"
	"math"
	"net/netip"
	"os"
	"strconv"
	"time"

	"github.com/go-logr/logr"

	"github.com/bex-co/bex/lego/types/env"
)

// Environment is where a proxy reads its configuration at startup
// (w22/m1217). Each variable is Prefix and its suffix, ADDR, METRICS_ADDR,
// MAX_CONNS, MAX_CONNS_PER_WORKSPACE, MAX_CONNS_PER_SOURCE,
// MAX_HANDSHAKES_PER_NETWORK, IDLE_TIMEOUT, MAX_LIFETIME or DRAIN_SECONDS,
// except the trusted PROXY peers, which both proxies read from
// BEX_PROXY_PROTOCOL_TRUSTED_CIDRS. The other fields are the defaults.
type Environment struct {
	// Prefix is BEX_PROXY_ for pg-sni-proxy and BEX_KV_PROXY_ for
	// kv-sni-proxy, the names their DaemonSets set.
	Prefix string
	// Addr and MetricsAddr are the client and Prometheus listeners' addresses.
	Addr, MetricsAddr string
	// MaxConns, MaxConnsPerWorkspace, MaxConnsPerSource and
	// MaxHandshakesPerNetwork are the Limiter's caps; 0 disables one.
	MaxConns, MaxConnsPerWorkspace, MaxConnsPerSource, MaxHandshakesPerNetwork int
}

// Config is what a proxy read from its Environment.
type Config struct {
	Addr, MetricsAddr                                                          string
	TrustedProxyCIDRs                                                          []netip.Prefix
	MaxConns, MaxConnsPerWorkspace, MaxConnsPerSource, MaxHandshakesPerNetwork int
	// Idle and MaxLifetime bound each stream (StreamBounds), and DrainTimeout
	// the drain a release's SIGTERM starts (DrainSeconds).
	Idle, MaxLifetime, DrainTimeout time.Duration
}

// Load reads e. A malformed cap or stream bound is a tuning knob: it is logged
// and its default used. A malformed trusted CIDR list or drain bound is not:
// Load logs it and returns false, and the proxy exits rather than start with a
// value nobody chose.
func (e Environment) Load(log logr.Logger) (Config, bool) {
	trusted, err := ParseTrustedProxyCIDRs(os.Getenv("BEX_PROXY_PROTOCOL_TRUSTED_CIDRS"))
	if err != nil {
		log.Error(err, "invalid BEX_PROXY_PROTOCOL_TRUSTED_CIDRS")
		return Config{}, false
	}
	cfg := Config{
		Addr:                    env.Or(e.Prefix+"ADDR", e.Addr),
		MetricsAddr:             env.Or(e.Prefix+"METRICS_ADDR", e.MetricsAddr),
		TrustedProxyCIDRs:       trusted,
		MaxConns:                envInt(log, e.Prefix+"MAX_CONNS", e.MaxConns),
		MaxConnsPerWorkspace:    envInt(log, e.Prefix+"MAX_CONNS_PER_WORKSPACE", e.MaxConnsPerWorkspace),
		MaxConnsPerSource:       envInt(log, e.Prefix+"MAX_CONNS_PER_SOURCE", e.MaxConnsPerSource),
		MaxHandshakesPerNetwork: envInt(log, e.Prefix+"MAX_HANDSHAKES_PER_NETWORK", e.MaxHandshakesPerNetwork),
	}
	cfg.Idle, cfg.MaxLifetime = StreamBounds(log, e.Prefix+"IDLE_TIMEOUT", e.Prefix+"MAX_LIFETIME")
	if cfg.DrainTimeout, err = DrainSeconds(e.Prefix + "DRAIN_SECONDS"); err != nil {
		log.Error(err, "invalid drain bound")
		return Config{}, false
	}
	return cfg, true
}

// NewLimiter builds a Limiter with c's caps.
func (c Config) NewLimiter() *Limiter {
	limiter := NewLimiter(c.MaxConns, c.MaxConnsPerSource)
	limiter.SetWorkspaceLimit(c.MaxConnsPerWorkspace)
	limiter.SetHandshakeLimit(c.MaxHandshakesPerNetwork)
	return limiter
}

// envInt reads an integer env var, falling back to def when unset or malformed
// (a malformed value is logged, never fatal — these are tuning knobs).
func envInt(log logr.Logger, name string, def int) int {
	raw := os.Getenv(name)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		log.Error(err, "invalid integer env var; using default", "var", name, "default", def)
		return def
	}
	return n
}

// envDuration reads a Go duration env var, falling back to def when unset or
// malformed (a malformed value is logged, never fatal).
func envDuration(log logr.Logger, name string, def time.Duration) time.Duration {
	raw := os.Getenv(name)
	if raw == "" {
		return def
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		log.Error(err, "invalid duration env var; using default", "var", name, "default", def)
		return def
	}
	return d
}

// StreamBounds reads a proxy's copy-loop bounds for CopyBidirectional from its
// idle and lifetime env vars (Go durations). Neither is set by default (w6/149):
// a routed stream stays open however long it is silent and however old, as a
// direct Valkey or PostgreSQL connection does, until its client, the edge load
// balancer or the backend ends it. Both are incident levers, and the admission
// caps, not these bounds, are what keep idle streams from filling a process.
func StreamBounds(log logr.Logger, idleEnv, lifetimeEnv string) (idle, lifetime time.Duration) {
	return envDuration(log, idleEnv, 0), envDuration(log, lifetimeEnv, 0)
}

// DrainSeconds reads a proxy's drain bound from the env var name (w6/m515): a
// whole number of seconds, zero included. Unset is zero, which closes every
// stream at once on SIGTERM, as before. Unlike the tuning knobs above, a
// malformed value is an error, so the proxy refuses to start rather than roll
// on with a bound nobody chose.
func DrainSeconds(name string) (time.Duration, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 || n > math.MaxInt64/int64(time.Second) {
		return 0, fmt.Errorf("%s must be a whole number of seconds, got %q", name, raw)
	}
	return time.Duration(n) * time.Second, nil
}
