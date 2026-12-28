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

package main

import (
	"net"
	"net/netip"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
	"github.com/bex-co/bex/lego/operator/internal/sniproxy/sniproxytest"
)

// The cases both proxies share (w22/m1217), which the Postgres proxy's tests
// run too: a fix to the code they cover is made once, for both front doors.

func TestAdmissionAsBothProxiesShareIt(t *testing.T) {
	sniproxytest.RequireAdmission(t, func(
		conn net.Conn, trusted []netip.Prefix, limiter *sniproxy.Limiter, meter *sniproxy.ByteMeter,
	) {
		handleConn(conn, newRouter("kv.bex.co"), meter, trusted, limiter, 0, 0, discardLogger{})
	})
}

// The DaemonSet sets these names, so none may change.
func TestMainReadsTheEnvironmentItAlwaysRead(t *testing.T) {
	sniproxytest.RequireEnvironment(t, environment, sniproxytest.Names{
		Addr: "BEX_KV_PROXY_ADDR", MetricsAddr: "BEX_KV_PROXY_METRICS_ADDR",
		MaxConns: "BEX_KV_PROXY_MAX_CONNS", MaxConnsPerSource: "BEX_KV_PROXY_MAX_CONNS_PER_SOURCE",
		MaxConnsPerWorkspace:    "BEX_KV_PROXY_MAX_CONNS_PER_WORKSPACE",
		MaxHandshakesPerNetwork: "BEX_KV_PROXY_MAX_HANDSHAKES_PER_NETWORK",
		IdleTimeout:             "BEX_KV_PROXY_IDLE_TIMEOUT", MaxLifetime: "BEX_KV_PROXY_MAX_LIFETIME",
		DrainSeconds: "BEX_KV_PROXY_DRAIN_SECONDS",
	}, sniproxy.Config{
		Addr: ":6379", MetricsAddr: ":9093",
		MaxConns: 4096, MaxConnsPerWorkspace: 2048, MaxHandshakesPerNetwork: 128,
	})
}

func TestTheWatcherAsBothProxiesShareIt(t *testing.T) {
	sniproxytest.RequireRoutes(t, sniproxytest.Routing[sniproxy.KeyValue, *sniproxy.KeyValue]{
		NewRouter: func(domain string) (sniproxy.Router[*sniproxy.KeyValue], func(string, netip.Addr) string) {
			router := newRouter(domain)
			return router, func(host string, source netip.Addr) string {
				route, verdict := router.resolve(host, source)
				if verdict != admitted {
					return ""
				}
				return route.Backend
			}
		},
		Public: func(name, namespace, domain string, allow ...sniproxy.IPAllowEntry) *sniproxy.KeyValue {
			return &sniproxy.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
				Spec:       sniproxy.KeyValueSpec{Public: true, Plan: "free", IPAllowList: allow},
				Status:     sniproxy.KeyValueStatus{ExternalHost: name + "." + domain},
			}
		},
		MakePrivate: func(kv *sniproxy.KeyValue) { kv.Spec.Public = false },
	})
}
