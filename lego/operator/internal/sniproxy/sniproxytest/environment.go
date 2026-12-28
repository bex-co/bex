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
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
)

// Names are the variables a proxy reads at startup, written out in its own
// test: its DaemonSet sets them, so none may change (w22/m1217).
type Names struct {
	Addr, MetricsAddr                          string
	MaxConns, MaxConnsPerWorkspace             string
	MaxConnsPerSource, MaxHandshakesPerNetwork string
	IdleTimeout, MaxLifetime, DrainSeconds     string
}

// trustedCIDRs is the variable both proxies read their trusted PROXY peers from.
const trustedCIDRs = "BEX_PROXY_PROTOCOL_TRUSTED_CIDRS"

// RequireEnvironment checks that env reads each of names, and with none set
// gives defaults; that a malformed cap or stream bound is logged and falls back
// to its default; and that a malformed trusted CIDR list or drain bound stops
// the proxy with the line it has always logged. It sets the process's
// environment, so the test must not run in parallel.
func RequireEnvironment(t *testing.T, env sniproxy.Environment, names Names, defaults sniproxy.Config) {
	t.Helper()
	all := []string{
		names.Addr, names.MetricsAddr, names.MaxConns, names.MaxConnsPerWorkspace,
		names.MaxConnsPerSource, names.MaxHandshakesPerNetwork,
		names.IdleTimeout, names.MaxLifetime, names.DrainSeconds, trustedCIDRs,
	}
	for _, name := range all {
		t.Setenv(name, "")
	}
	load := func(t *testing.T) (sniproxy.Config, bool, []string) {
		t.Helper()
		var logged []string
		log := funcr.New(func(_, args string) { logged = append(logged, args) }, funcr.Options{})
		cfg, ok := env.Load(log)
		return cfg, ok, logged
	}
	if cfg, ok, logged := load(t); !ok || !reflect.DeepEqual(cfg, defaults) || len(logged) > 0 {
		t.Fatalf("with nothing set, Load = %+v, %v and logged %q, want the defaults %+v", cfg, ok, logged, defaults)
	}

	trusted := []netip.Prefix{netip.MustParsePrefix("10.10.0.7/32")}
	keep := func(*sniproxy.Config) {}
	for _, read := range []struct {
		name, value string
		// set is what value changes from the defaults; nil when the proxy
		// must not start.
		set func(*sniproxy.Config)
		// logs is the message Load logs for value, if any.
		logs string
	}{
		{names.Addr, ":15432", func(c *sniproxy.Config) { c.Addr = ":15432" }, ""},
		{names.MetricsAddr, ":19092", func(c *sniproxy.Config) { c.MetricsAddr = ":19092" }, ""},
		{names.MaxConns, "11", func(c *sniproxy.Config) { c.MaxConns = 11 }, ""},
		{names.MaxConnsPerWorkspace, "17", func(c *sniproxy.Config) { c.MaxConnsPerWorkspace = 17 }, ""},
		{names.MaxConnsPerWorkspace, "0", func(c *sniproxy.Config) { c.MaxConnsPerWorkspace = 0 }, ""},
		{names.MaxConnsPerSource, "12", func(c *sniproxy.Config) { c.MaxConnsPerSource = 12 }, ""},
		{names.MaxHandshakesPerNetwork, "13", func(c *sniproxy.Config) { c.MaxHandshakesPerNetwork = 13 }, ""},
		{names.IdleTimeout, "14s", func(c *sniproxy.Config) { c.Idle = 14 * time.Second }, ""},
		{names.MaxLifetime, "15m", func(c *sniproxy.Config) { c.MaxLifetime = 15 * time.Minute }, ""},
		{names.DrainSeconds, "16", func(c *sniproxy.Config) { c.DrainTimeout = 16 * time.Second }, ""},
		{trustedCIDRs, "10.10.0.7/32", func(c *sniproxy.Config) { c.TrustedProxyCIDRs = trusted }, ""},
		// A malformed tuning knob is logged, and its default kept.
		{names.MaxConns, "many", keep, "invalid integer env var; using default"},
		{names.MaxConnsPerWorkspace, "half", keep, "invalid integer env var; using default"},
		{names.MaxHandshakesPerNetwork, "1.5", keep, "invalid integer env var; using default"},
		{names.IdleTimeout, "soon", keep, "invalid duration env var; using default"},
		{names.MaxLifetime, "60", keep, "invalid duration env var; using default"},
		// A malformed trusted peer or drain bound stops the proxy. Host bits
		// set would trust the peer's whole network.
		{trustedCIDRs, "10.10.0.7/24", nil, "invalid BEX_PROXY_PROTOCOL_TRUSTED_CIDRS"},
		{names.DrainSeconds, "-1", nil, "invalid drain bound"},
		{names.DrainSeconds, "30s", nil, "invalid drain bound"},
	} {
		t.Run(read.name+"="+read.value, func(t *testing.T) {
			t.Setenv(read.name, read.value)
			cfg, ok, logged := load(t)
			if read.set == nil {
				if ok {
					t.Fatalf("Load = %+v, true, want the proxy to stop", cfg)
				}
			} else {
				want := defaults
				read.set(&want)
				if !ok || !reflect.DeepEqual(cfg, want) {
					t.Fatalf("Load = %+v, %v, want %+v", cfg, ok, want)
				}
			}
			if read.logs == "" && len(logged) > 0 {
				t.Fatalf("logged %q, want nothing", logged)
			}
			if read.logs != "" && !slices.ContainsFunc(logged, func(line string) bool {
				return strings.Contains(line, `"msg"="`+read.logs+`"`)
			}) {
				t.Fatalf("logged %q, want %q", logged, read.logs)
			}
		})
	}
}
