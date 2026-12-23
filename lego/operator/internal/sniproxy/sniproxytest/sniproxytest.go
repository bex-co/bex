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

// Package sniproxytest starts an SNI proxy's process against a fake Kubernetes
// API server on loopback, so a test can watch when its listeners open
// (w1/196), and holds the cases both proxies run against their own code:
// admission, the environment they read and the watcher that keeps their routes
// (w22/m1217). Only tests import it, so neither proxy links it.
package sniproxytest

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/go-logr/logr"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
)

// ListMode is how the fake API server answers the routed kind's list.
type ListMode string

const (
	Answers      ListMode = "answers the list"
	NeverAnswers ListMode = "never answers the list"
	Forbids      ListMode = "forbids the list"
	// Refuses has no server at all: every connection is refused.
	Refuses ListMode = "refuses connections"
)

// kinds maps each routing view's resource to its kind.
var kinds = map[string]string{"databases": "Database", "keyvalues": "KeyValue"}

// API is a fake API server that serves the discovery documents for the
// routing views' group, and answers lists and watches of Resource as Mode
// says.
type API struct {
	Mode ListMode
	// Resource is "databases" or "keyvalues".
	Resource string
	// Items are what an answered list returns, or a watch streams as its
	// initial events.
	Items []client.Object
	// Delay holds back an answered list, or a watch's initial events.
	Delay time.Duration
}

// Start serves the API until the test ends, and returns the config that
// reaches it.
func (a API) Start(t *testing.T) *rest.Config {
	t.Helper()
	if _, ok := kinds[a.Resource]; !ok {
		t.Fatalf("no routing view serves %q", a.Resource)
	}
	if a.Mode == Refuses {
		return &rest.Config{
			Host: "http://127.0.0.1:1",
			Dial: func(_ context.Context, network, _ string) (net.Conn, error) {
				return nil, &net.OpError{Op: "dial", Net: network, Err: syscall.ECONNREFUSED}
			},
		}
	}
	gv := sniproxy.GroupVersion
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, metav1.APIVersions{
			TypeMeta: metav1.TypeMeta{Kind: "APIVersions"}, Versions: []string{"v1"},
		})
	})
	version := metav1.GroupVersionForDiscovery{GroupVersion: gv.String(), Version: gv.Version}
	mux.HandleFunc("GET /apis", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, metav1.APIGroupList{
			TypeMeta: metav1.TypeMeta{Kind: "APIGroupList", APIVersion: "v1"},
			Groups: []metav1.APIGroup{{
				Name: gv.Group, Versions: []metav1.GroupVersionForDiscovery{version}, PreferredVersion: version,
			}},
		})
	})
	mux.HandleFunc("GET /apis/"+gv.String(), func(w http.ResponseWriter, _ *http.Request) {
		resources := metav1.APIResourceList{
			TypeMeta:     metav1.TypeMeta{Kind: "APIResourceList", APIVersion: "v1"},
			GroupVersion: gv.String(),
		}
		for resource, kind := range kinds {
			resources.APIResources = append(resources.APIResources, metav1.APIResource{
				Name: resource, Namespaced: true, Kind: kind, Verbs: metav1.Verbs{"get", "list", "watch"},
			})
		}
		writeJSON(w, http.StatusOK, resources)
	})
	kind := kinds[a.Resource]
	items := make([]json.RawMessage, 0, len(a.Items))
	for _, item := range a.Items {
		item.GetObjectKind().SetGroupVersionKind(gv.WithKind(kind))
		item.SetResourceVersion("1")
		raw, err := json.Marshal(item)
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, raw)
	}
	quit := make(chan struct{})
	mux.HandleFunc("GET /apis/"+gv.String()+"/{resource}", func(w http.ResponseWriter, r *http.Request) {
		a.serve(w, r, items, quit)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(func() {
		close(quit)
		server.CloseClientConnections()
		server.Close()
	})
	return &rest.Config{Host: server.URL}
}

// serve answers one list or watch of a routing view as a.Mode says, with
// items, a.Items as JSON.
func (a API) serve(w http.ResponseWriter, r *http.Request, items []json.RawMessage, quit <-chan struct{}) {
	if r.PathValue("resource") != a.Resource {
		writeJSON(w, http.StatusNotFound, status(http.StatusNotFound, metav1.StatusReasonNotFound))
		return
	}
	held := func(d time.Duration) bool {
		select {
		case <-time.After(d):
			return true
		case <-r.Context().Done():
		case <-quit:
		}
		return false
	}
	switch a.Mode {
	case NeverAnswers:
		held(time.Hour)
		return
	case Forbids:
		writeJSON(w, http.StatusForbidden, status(http.StatusForbidden, metav1.StatusReasonForbidden))
		return
	}
	if !held(a.Delay) {
		return
	}
	kind := kinds[a.Resource]
	gv := sniproxy.GroupVersion
	const resourceVersion = "2"
	query := r.URL.Query()
	if query.Get("watch") != "true" {
		writeJSON(w, http.StatusOK, map[string]any{
			"apiVersion": gv.String(), "kind": kind + "List",
			"metadata": map[string]any{"resourceVersion": resourceVersion}, "items": items,
		})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	encoder := json.NewEncoder(w)
	if query.Get("sendInitialEvents") == "true" {
		// A watch-list streams the items, then the bookmark that ends them.
		for _, item := range items {
			_ = encoder.Encode(map[string]any{"type": "ADDED", "object": item})
		}
		_ = encoder.Encode(map[string]any{"type": "BOOKMARK", "object": map[string]any{
			"apiVersion": gv.String(), "kind": kind, "metadata": map[string]any{
				"resourceVersion": resourceVersion,
				"annotations":     map[string]string{metav1.InitialEventsAnnotationKey: "true"},
			},
		}})
	}
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	held(time.Hour)
}

func status(code int32, reason metav1.StatusReason) metav1.Status {
	return metav1.Status{
		TypeMeta: metav1.TypeMeta{Kind: "Status", APIVersion: "v1"},
		Status:   metav1.StatusFailure, Code: code, Reason: reason, Message: string(reason),
	}
}

// writeJSON answers with body. A client that left mid-answer is no failure.
func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

const loopbackAnyPort = "127.0.0.1:0"

// Build sets up one proxy's process on mgr, listening on addr and metricsAddr.
type Build func(mgr manager.Manager, addr, metricsAddr string) (*sniproxy.Process, error)

// Started is a process running until the test ends.
type Started struct {
	mu          sync.Mutex
	everOpened  []string
	active      map[string]struct{}
	metricsAddr string
	signal      context.CancelFunc
	done        chan struct{}
	err         error
}

type trackedListener struct {
	net.Listener
	onClose func()
	once    sync.Once
}

func (l *trackedListener) Close() error {
	// Mark closed before releasing the OS port so no other test can bind the
	// same ephemeral port while Started still considers this listener active.
	l.once.Do(l.onClose)
	return l.Listener.Close()
}

var discardLogs sync.Once

// Start sets the process up with build against cfg and runs it. syncTimeout is
// the controller's cache sync timeout, which is 2 min in the proxies.
func Start(t *testing.T, cfg *rest.Config, syncTimeout time.Duration, build Build) *Started {
	t.Helper()
	discardLogs.Do(func() { ctrllog.SetLogger(logr.Discard()) })
	scheme := runtime.NewScheme()
	if err := sniproxy.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	mgr, err := manager.New(cfg, manager.Options{
		Scheme:  scheme,
		Metrics: metricsserver.Options{BindAddress: "0"},
		// Every test registers the same controller name in one process.
		Controller: config.Controller{SkipNameValidation: new(true), CacheSyncTimeout: syncTimeout},
		Logger:     logr.Discard(),
	})
	if err != nil {
		t.Fatal(err)
	}
	s := &Started{active: map[string]struct{}{}, done: make(chan struct{})}
	process, err := build(mgr, loopbackAnyPort, loopbackAnyPort)
	if err != nil {
		t.Fatal(err)
	}
	baseListen := process.Listen
	if baseListen == nil {
		baseListen = net.Listen
	}
	process.Listen = func(network, address string) (net.Listener, error) {
		ln, err := baseListen(network, address)
		if err != nil {
			return nil, err
		}
		addr := ln.Addr().String()
		s.mu.Lock()
		s.everOpened = append(s.everOpened, addr)
		s.active[addr] = struct{}{}
		// Process.Run opens the client listener first and the Prometheus one second.
		if len(s.everOpened) == 2 {
			s.metricsAddr = addr
		}
		s.mu.Unlock()
		return &trackedListener{
			Listener: ln,
			onClose: func() {
				s.mu.Lock()
				delete(s.active, addr)
				if s.metricsAddr == addr {
					s.metricsAddr = ""
				}
				s.mu.Unlock()
			},
		}, nil
	}
	stopping, signal := context.WithCancel(context.Background())
	s.signal = signal
	go func() {
		defer close(s.done)
		s.err = process.Run(stopping)
	}()
	t.Cleanup(func() {
		signal()
		// A drained proxy waits for a Prometheus scrape before it exits.
		deadline := time.After(10 * time.Second)
		for {
			select {
			case <-s.done:
				return
			case <-deadline:
				t.Error("the process did not stop within 10 s of its signal")
				return
			case <-time.After(50 * time.Millisecond):
				addr := s.activeMetricsAddr()
				if addr == "" {
					continue
				}
				reqCtx, cancel := context.WithTimeout(context.Background(), time.Second)
				scrape, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://"+addr+"/metrics", nil)
				if err != nil {
					cancel()
					t.Fatal(err)
				}
				scrape.Close = true
				scrape.Header.Set("X-Prometheus-Scrape-Timeout-Seconds", "10")
				if resp, err := http.DefaultClient.Do(scrape); err == nil {
					_ = resp.Body.Close()
				}
				cancel()
			}
		}
	})
	return s
}

// Signal ends the process's stopping context, as the release's SIGTERM does.
func (s *Started) Signal() { s.signal() }

// Wait returns Run's result, and fails the test unless Run returns within
// limit.
func (s *Started) Wait(t *testing.T, limit time.Duration) error {
	t.Helper()
	select {
	case <-s.done:
		return s.err
	case <-time.After(limit):
		t.Fatalf("Run did not return within %v", limit)
		return nil
	}
}

// opened reports the first address this process ever opened via Listen, or ""
// when it has not opened any listener.
func (s *Started) opened() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.everOpened) == 0 {
		return ""
	}
	return s.everOpened[0]
}

func (s *Started) isActive(addr string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.active[addr]
	return ok
}

func (s *Started) activeMetricsAddr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.metricsAddr
}

// accepting reports the first of this process's active listeners that accepts
// a TCP connection, or "" when none does.
func (s *Started) accepting() string {
	s.mu.Lock()
	addrs := make([]string, 0, len(s.active))
	for addr := range s.active {
		addrs = append(addrs, addr)
	}
	s.mu.Unlock()
	for _, addr := range addrs {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err != nil {
			continue
		}
		_ = conn.Close()
		if s.isActive(addr) {
			return addr
		}
	}
	return ""
}

// AwaitOpen returns as soon as either listener accepts a connection, and
// fails the test unless one does within limit.
func (s *Started) AwaitOpen(t *testing.T, limit time.Duration) {
	t.Helper()
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if s.accepting() != "" {
			return
		}
		select {
		case <-s.done:
			t.Fatalf("Run returned %v before either listener opened", s.err)
		default:
		}
	}
	t.Fatalf("neither listener opened within %v", limit)
}

// RequireClosed fails the test if either listener opens within d.
func (s *Started) RequireClosed(t *testing.T, d time.Duration) {
	t.Helper()
	for deadline := time.Now().Add(d); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if addr := s.opened(); addr != "" {
			t.Fatalf("%s opened before every route loaded", addr)
		}
	}
}

// RequireNothingOpensWhileTheListFails starts the process build sets up
// against an API server that never answers the list of resource, forbids it,
// or refuses every connection. Neither listener may open, so the pod stays
// unready and the node's old pod keeps serving, and Run must return an error,
// on which the proxy exits non-zero, once the controller's cache sync times
// out and ends the manager.
func RequireNothingOpensWhileTheListFails(t *testing.T, resource string, build Build) {
	for _, mode := range []ListMode{NeverAnswers, Forbids, Refuses} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			const syncTimeout = 2 * time.Second
			s := Start(t, API{Mode: mode, Resource: resource}.Start(t), syncTimeout, build)
			deadline := time.After(syncTimeout + 30*time.Second)
			for {
				if addr := s.opened(); addr != "" {
					t.Fatalf("%s opened while the API server %s", addr, mode)
				}
				select {
				case <-s.done:
					if addr := s.opened(); addr != "" {
						t.Fatalf("%s opened while the API server %s", addr, mode)
					}
					if s.err == nil {
						t.Fatal("Run returned nil when its manager failed, so the proxy would exit 0")
					}
					return
				case <-deadline:
					t.Fatal("Run never returned, so the kubelet would never restart the proxy")
				case <-time.After(20 * time.Millisecond):
				}
			}
		})
	}
}
