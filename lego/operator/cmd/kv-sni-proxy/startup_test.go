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
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/go-logr/logr"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
	"github.com/bex-co/bex/lego/operator/internal/sniproxy/sniproxytest"
)

// w1/196: the proxy waited on a cache that held no informer yet, so its pod
// was Ready, and accepted clients, before it had loaded a single route. In a
// roll, the node's old pod stops once the new one is Ready.

// startupProcess sets up the proxy as main does, with router as its table.
func startupProcess(router *kvRouter) sniproxytest.Build {
	return func(mgr manager.Manager, addr, metricsAddr string) (*sniproxy.Process, error) {
		limiter := sniproxy.NewLimiter(defaultMaxConns, defaultMaxConnsPerSource)
		limiter.SetHandshakeLimit(defaultMaxHandshakesPerNetwork)
		p := &proxy{Config: sniproxy.Config{Addr: addr, MetricsAddr: metricsAddr}, router: router, limiter: limiter}
		return p.process(mgr, logr.Discard())
	}
}

func TestANewPodOpensNothingWhileItCannotListKeyValues(t *testing.T) {
	t.Parallel()
	sniproxytest.RequireNothingOpensWhileTheListFails(t, "keyvalues", startupProcess(newRouter("kv.bex.co")))
}

// An empty table is already loaded: with no store to route, the pod opens at
// once instead of waiting out the cache sync timeout (w1/196).
func TestANewPodWithNoKeyValueOpensAtOnce(t *testing.T) {
	t.Parallel()
	api := sniproxytest.API{Mode: sniproxytest.Answers, Resource: "keyvalues"}
	s := sniproxytest.Start(t, api.Start(t), time.Minute, startupProcess(newRouter("kv.bex.co")))
	s.AwaitOpen(t, 30*time.Second)
}

// The list answers late, so a proxy that opens before it has every route
// opens before it has any. A malformed allowlist leaves its store unrouted and
// must not hold the rest back.
func TestANewPodAcceptsItsFirstClientOnlyOnceEveryKeyValueHasItsRoute(t *testing.T) {
	t.Parallel()
	store := func(name, namespace string, allow ...sniproxy.IPAllowEntry) *sniproxy.KeyValue {
		return &sniproxy.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec:       sniproxy.KeyValueSpec{Public: true, Plan: "free", IPAllowList: allow},
			Status:     sniproxy.KeyValueStatus{ExternalHost: name + ".kv.bex.co"},
		}
	}
	items := make([]client.Object, 0, 41)
	for i := range 40 {
		items = append(items, store(fmt.Sprintf("red-%02d", i), fmt.Sprintf("tea-%02d", i%7)))
	}
	items = append(items, store("red-malformed", "tea-00", sniproxy.IPAllowEntry{CIDR: "not-a-cidr"}))
	router := newRouter("kv.bex.co")
	api := sniproxytest.API{Mode: sniproxytest.Answers, Resource: "keyvalues", Items: items, Delay: 300 * time.Millisecond}
	s := sniproxytest.Start(t, api.Start(t), time.Minute, startupProcess(router))

	s.AwaitOpen(t, 30*time.Second)
	source := netip.MustParseAddr("203.0.113.7")
	for _, item := range items[:40] {
		host := item.GetName() + ".kv.bex.co"
		if _, verdict := router.resolve(host, source); verdict != admitted {
			t.Errorf("%s had no route when the proxy first accepted a connection", host)
		}
	}
	if router.Healthy() {
		t.Error("the malformed store was not applied before the proxy opened")
	}
}
