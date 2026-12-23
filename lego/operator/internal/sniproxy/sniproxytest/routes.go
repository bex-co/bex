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
	"net/netip"
	"sync/atomic"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
)

// Routing is one proxy's routing table, as the shared watcher cases drive it.
type Routing[T any, PT interface {
	*T
	client.Object
}] struct {
	// NewRouter builds the proxy's router for the configured domain, and
	// what reports whether that router routes host to source.
	NewRouter func(domain string) (router sniproxy.Router[PT], routes func(host string, source netip.Addr) bool)
	// Public is a public resource that a router for domain, lower case,
	// routes at name.domain, with allow its allow list.
	Public func(name, namespace, domain string, allow ...sniproxy.IPAllowEntry) PT
}

// RequireRoutes runs the watcher cases both proxies share (w22/m1217) against
// r: sniproxy.Watcher keeping r's router, the health it publishes, and the
// domain both routers normalize. Each case is a bug one proxy once had and the
// other did not.
func RequireRoutes[T any, PT interface {
	*T
	client.Object
}](t *testing.T, r Routing[T, PT]) {
	t.Helper()
	const domain, namespace = "proxy.bex.test", routedNamespace
	source := netip.MustParseAddr("203.0.113.9")
	malformed := sniproxy.IPAllowEntry{CIDR: "not-a-cidr"}

	// w1/m76: deleting a malformed resource clears its mark, and the Key
	// Value watcher returned before it published health on deletion.
	t.Run("deleting the last malformed resource restores health", func(t *testing.T) {
		held := r.Public("held", namespace, domain, malformed)
		// A finalizer keeps it listed with a deletion timestamp once deleted.
		held.SetFinalizers([]string{"test.bex.co/hold"})
		gone := r.Public("gone", namespace, domain, malformed)
		w := newWatched(t, r, domain, held, gone, r.Public("good", namespace, domain))
		for _, name := range []string{"held", "gone"} {
			if err := w.reconcile(name); err == nil {
				t.Fatalf("reconciling %s, whose allow list is malformed, returned no error", name)
			}
		}
		if err := w.reconcile("good"); err != nil {
			t.Fatal(err)
		}
		w.requireHealth(t, 0)
		if !w.routes("good."+domain, source) {
			t.Fatal("a malformed resource held back a well-formed one's route")
		}
		w.delete(t, held)
		if err := w.reconcile("held"); err != nil {
			t.Fatal(err)
		}
		w.requireHealth(t, 0) // gone is still malformed.
		w.delete(t, gone)
		if err := w.reconcile("gone"); err != nil {
			t.Fatal(err)
		}
		w.requireHealth(t, 1)
	})

	t.Run("a deleted resource loses its route", func(t *testing.T) {
		good := r.Public("good", namespace, domain)
		w := newWatched(t, r, domain, good)
		if err := w.reconcile("good"); err != nil || !w.routes("good."+domain, source) {
			t.Fatalf("a public resource was not routed: %v", err)
		}
		w.delete(t, good)
		if err := w.reconcile("good"); err != nil {
			t.Fatal(err)
		}
		if w.routes("good."+domain, source) {
			t.Fatal("a deleted resource kept its route")
		}
		w.requireHealth(t, 1)
	})

	// #226: only the Postgres router lowercased its domain, so a cased
	// BEX_KV_DOMAIN dropped every Key Value client before its handshake.
	t.Run("a cased domain with a trailing dot routes every casing of a name", func(t *testing.T) {
		w := newWatched(t, r, "Proxy.BEX.test.", r.Public("store", namespace, domain))
		if err := w.reconcile("store"); err != nil {
			t.Fatal(err)
		}
		for _, host := range []string{"store.proxy.bex.test", "STORE.PROXY.BEX.TEST", "Store.Proxy.Bex.Test."} {
			if !w.routes(host, source) {
				t.Errorf("%s is not routed under the domain Proxy.BEX.test.", host)
			}
		}
		if w.routes("store.other.test", source) {
			t.Error("a name under another domain was routed")
		}
	})

	t.Run("a failed read leaves the table as it was, for the retry", func(t *testing.T) {
		w := newWatched(t, r, domain, r.Public("good", namespace, domain))
		if err := w.reconcile("good"); err != nil {
			t.Fatal(err)
		}
		w.failGets.Store(true)
		if err := w.reconcile("good"); err == nil {
			t.Fatal("a failed read returned no error, so the resource is never retried")
		}
		if !w.routes("good."+domain, source) {
			t.Fatal("a failed read dropped the route")
		}
		w.requireHealth(t, 1)
	})
}

// routedNamespace holds every resource of the watcher cases.
const routedNamespace = "tea-1"

// watched is a Watcher over a fake API server holding a case's resources.
type watched[PT client.Object] struct {
	watcher  reconcile.Reconciler
	client   client.Client
	routes   func(host string, source netip.Addr) bool
	registry *prometheus.Registry
	failGets atomic.Bool
}

func newWatched[T any, PT interface {
	*T
	client.Object
}](t *testing.T, r Routing[T, PT], domain string, objs ...client.Object) *watched[PT] {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := sniproxy.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	w := &watched[PT]{registry: prometheus.NewRegistry()}
	w.client = fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if w.failGets.Load() {
				return errors.New("the API server is away")
			}
			return c.Get(ctx, key, obj, opts...)
		},
	}).Build()
	router, routes := r.NewRouter(domain)
	meter := sniproxy.NewByteMeter(w.registry, "routes_test", "test")
	meter.SetHealthy(true)
	w.watcher = &sniproxy.Watcher[T, PT]{Client: w.client, Router: router, Meter: meter, Loaded: &sniproxy.Loaded{}}
	w.routes = routes
	return w
}

func (w *watched[PT]) reconcile(name string) error {
	_, err := w.watcher.Reconcile(context.Background(), reconcile.Request{
		NamespacedName: types.NamespacedName{Namespace: routedNamespace, Name: name},
	})
	return err
}

func (w *watched[PT]) delete(t *testing.T, obj client.Object) {
	t.Helper()
	if err := w.client.Delete(context.Background(), obj); err != nil {
		t.Fatal(err)
	}
}

func (w *watched[PT]) requireHealth(t *testing.T, want float64) {
	t.Helper()
	families, err := w.registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		if family.GetName() == "bex_routes_test_healthy" {
			if got := family.GetMetric()[0].GetGauge().GetValue(); got != want {
				t.Fatalf("the healthy gauge = %v, want %v", got, want)
			}
			return
		}
	}
	t.Fatal("no healthy gauge")
}
