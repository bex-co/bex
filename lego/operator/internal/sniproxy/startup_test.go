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

package sniproxy_test

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
	"github.com/bex-co/bex/lego/operator/internal/sniproxy/sniproxytest"
)

// heldReconciler applies each Database at once, except held, whose reconcile
// waits for release.
type heldReconciler struct {
	loaded  *sniproxy.Loaded
	held    string
	holding chan struct{}
	release chan struct{}
	once    sync.Once
}

func (r *heldReconciler) Reconcile(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
	if req.Name == r.held {
		r.once.Do(func() { close(r.holding) })
		select {
		case <-r.release:
		case <-ctx.Done():
			return reconcile.Result{}, ctx.Err()
		}
	}
	r.loaded.Applied(req.NamespacedName)
	return reconcile.Result{}, nil
}

// process sets up a Database watcher with reconciler r, plus extra runnables.
func process(r *heldReconciler, extra ...manager.Runnable) sniproxytest.Build {
	return func(mgr manager.Manager, addr, metricsAddr string) (*sniproxy.Process, error) {
		if err := ctrl.NewControllerManagedBy(mgr).For(&sniproxy.Database{}).Complete(r); err != nil {
			return nil, err
		}
		for _, runnable := range extra {
			if err := mgr.Add(runnable); err != nil {
				return nil, err
			}
		}
		registry := prometheus.NewRegistry()
		return &sniproxy.Process{
			Manager: mgr, Routes: &sniproxy.DatabaseList{}, Loaded: r.loaded,
			Addr: addr, MetricsAddr: metricsAddr,
			Limiter: sniproxy.NewLimiter(16, 0), Meter: sniproxy.NewByteMeter(registry, "test_proxy", "postgres"),
			Gatherer: registry, Log: logr.Discard(),
			Handle: func(conn net.Conn) { _ = conn.Close() },
		}, nil
	}
}

func databases(names ...string) []client.Object {
	items := make([]client.Object, 0, len(names))
	for _, name := range names {
		items = append(items, &sniproxy.Database{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tea-one"}})
	}
	return items
}

func newHeldReconciler(held string) *heldReconciler {
	return &heldReconciler{
		loaded: &sniproxy.Loaded{}, held: held, holding: make(chan struct{}), release: make(chan struct{}),
	}
}

// A synced cache is not a loaded table: the reconciler adds routes one
// resource at a time after the sync, so the proxy opens only once it has
// applied the last one (w1/196).
func TestRunOpensNothingUntilTheReconcilerHasAppliedEveryListedResource(t *testing.T) {
	t.Parallel()
	r := newHeldReconciler("held")
	t.Cleanup(func() { close(r.release) })
	api := sniproxytest.API{Mode: sniproxytest.Answers, Resource: "databases", Items: databases("a", "held", "b")}
	s := sniproxytest.Start(t, api.Start(t), time.Minute, process(r))

	select {
	case <-r.holding:
	case <-time.After(30 * time.Second):
		t.Fatal("the held Database was never reconciled")
	}
	s.RequireClosed(t, 500*time.Millisecond)
	r.release <- struct{}{}
	s.AwaitOpen(t, 10*time.Second)
}

// A manager that exits after the routes have loaded leaves the table frozen,
// so the proxy stops at once and exits non-zero, and the kubelet restarts it.
func TestRunReturnsAnErrorWhenItsManagerExitsAfterTheRoutesLoaded(t *testing.T) {
	t.Parallel()
	r := newHeldReconciler("")
	lost := make(chan struct{})
	failing := manager.RunnableFunc(func(ctx context.Context) error {
		select {
		case <-lost:
			return errors.New("lost the API server")
		case <-ctx.Done():
			return nil
		}
	})
	api := sniproxytest.API{Mode: sniproxytest.Answers, Resource: "databases", Items: databases("a")}
	s := sniproxytest.Start(t, api.Start(t), time.Minute, process(r, failing))
	s.AwaitOpen(t, 30*time.Second)

	close(lost)
	if err := s.Wait(t, 10*time.Second); err == nil {
		t.Fatal("Run returned nil when its manager exited on its own, so the proxy would exit 0")
	}
}

// A release's signal that comes while the list is unanswered ends the start at
// once, as it ends a serving proxy's drain, with nothing to report.
func TestRunReturnsNilOnTheSignalBeforeTheRoutesLoad(t *testing.T) {
	t.Parallel()
	api := sniproxytest.API{Mode: sniproxytest.NeverAnswers, Resource: "databases"}
	s := sniproxytest.Start(t, api.Start(t), time.Minute, process(newHeldReconciler("")))
	s.RequireClosed(t, 300*time.Millisecond)

	s.Signal()
	if err := s.Wait(t, 10*time.Second); err != nil {
		t.Fatalf("Run returned %v on the signal", err)
	}
}
