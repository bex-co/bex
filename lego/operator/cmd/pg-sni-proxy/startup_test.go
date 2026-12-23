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
func startupProcess(router *dbRouter) sniproxytest.Build {
	return func(mgr manager.Manager, addr, metricsAddr string) (*sniproxy.Process, error) {
		limiter := sniproxy.NewLimiter(defaultMaxConns, defaultMaxConnsPerSource)
		limiter.SetHandshakeLimit(defaultMaxHandshakesPerNetwork)
		p := &proxy{Config: sniproxy.Config{Addr: addr, MetricsAddr: metricsAddr}, router: router, limiter: limiter}
		return p.process(mgr, logr.Discard())
	}
}

func TestANewPodOpensNothingWhileItCannotListDatabases(t *testing.T) {
	t.Parallel()
	sniproxytest.RequireNothingOpensWhileTheListFails(t, "databases", startupProcess(newRouter("db.bex.co")))
}

// An empty table is already loaded: with no database to route, the pod opens
// at once instead of waiting out the cache sync timeout (w1/196).
func TestANewPodWithNoDatabaseOpensAtOnce(t *testing.T) {
	t.Parallel()
	api := sniproxytest.API{Mode: sniproxytest.Answers, Resource: "databases"}
	s := sniproxytest.Start(t, api.Start(t), time.Minute, startupProcess(newRouter("db.bex.co")))
	s.AwaitOpen(t, 30*time.Second)
}

// The list answers late, so a proxy that opens before it has every route
// opens before it has any. A malformed allowlist leaves its database unrouted
// and must not hold the rest back.
func TestANewPodAcceptsItsFirstClientOnlyOnceEveryDatabaseHasItsRoute(t *testing.T) {
	t.Parallel()
	items := make([]client.Object, 0, 41)
	for i := range 40 {
		items = append(items, &sniproxy.Database{
			ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("db%02d", i), Namespace: fmt.Sprintf("tea-%02d", i%7)},
			Spec:       sniproxy.DatabaseSpec{Public: true, Plan: "free", Pooler: i%2 == 0},
		})
	}
	items = append(items, &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "malformed", Namespace: "tea-00"},
		Spec: sniproxy.DatabaseSpec{
			Public: true, Plan: "free", IPAllowList: []sniproxy.IPAllowEntry{{CIDR: "not-a-cidr"}},
		},
	})
	router := newRouter("db.bex.co")
	api := sniproxytest.API{Mode: sniproxytest.Answers, Resource: "databases", Items: items, Delay: 300 * time.Millisecond}
	s := sniproxytest.Start(t, api.Start(t), time.Minute, startupProcess(router))

	s.AwaitOpen(t, 30*time.Second)
	source := netip.MustParseAddr("203.0.113.7")
	for _, item := range items[:40] {
		host := item.GetName() + ".db.bex.co"
		if _, ok := router.resolve(host, source); !ok {
			t.Errorf("%s had no route when the proxy first accepted a connection", host)
		}
	}
	if router.Healthy() {
		t.Error("the malformed database was not applied before the proxy opened")
	}
}
