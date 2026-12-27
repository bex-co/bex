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

package coretest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// OpenStream serves r on h in process, without a socket, so a test can open as
// many streams as a stream kind's caps allow and one more. A stream the handler
// starts (its first flush) answers 200 and stays open until end is called or
// the test ends, which waits for its handler to return; any other answer is the
// status and header the handler returned with, and end does nothing.
func OpenStream(t *testing.T, h http.Handler, r *http.Request) (status int, header http.Header, end func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(r.Context())
	w := &startedStream{ResponseRecorder: httptest.NewRecorder(), started: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(w, r.WithContext(ctx))
	}()
	stop := sync.OnceFunc(func() {
		cancel()
		<-done
	})
	select {
	case <-w.started:
		t.Cleanup(stop)
		return http.StatusOK, nil, stop
	case <-done:
		cancel()
		return w.Code, w.Header(), func() {}
	case <-time.After(10 * time.Second):
		stop()
		t.Fatalf("%s %s neither started a stream nor answered", r.Method, r.URL)
		return 0, nil, nil
	}
}

// startedStream is a recorder that says when its stream started.
type startedStream struct {
	*httptest.ResponseRecorder
	once    sync.Once
	started chan struct{}
}

func (w *startedStream) Flush() {
	w.ResponseRecorder.Flush()
	w.once.Do(func() { close(w.started) })
}

// StreamCapsShape is how many workspaces, and people in each, CheckStreamCaps
// opens streams as: one more of each than caps fill.
func StreamCapsShape(caps core.StreamCaps) (workspaces, people int) {
	return int(caps.Max)/caps.PerWorkspace + 1, caps.PerWorkspace/caps.PerSubject + 1
}

// CheckStreamCaps opens streams through open, as person p of workspace w,
// until each of caps holds in turn: one person's, one workspace's and the
// replicas'. The stream past each is refused 429 with Retry-After, and once one
// stream closes the next is admitted. open answers as OpenStream does.
func CheckStreamCaps(t *testing.T, caps core.StreamCaps, open func(w, p int) (status int, header http.Header, end func())) {
	t.Helper()
	workspaces, people := StreamCapsShape(caps)
	fill := func(w, p int) (ends []func()) {
		t.Helper()
		for n := range caps.PerSubject {
			status, _, end := open(w, p)
			if status != http.StatusOK {
				t.Fatalf("workspace %d person %d: stream %d of %d = %d, want 200", w, p, n+1, caps.PerSubject, status)
			}
			ends = append(ends, end)
		}
		return ends
	}
	refused := func(why string, w, p int) {
		t.Helper()
		status, header, _ := open(w, p)
		if status != http.StatusTooManyRequests || header.Get("Retry-After") == "" {
			t.Fatalf("%s: workspace %d person %d's stream = %d Retry-After %q, want 429 with Retry-After", why, w, p, status, header.Get("Retry-After"))
		}
	}
	fill(0, 0)
	refused("past one person's cap", 0, 0)
	for p := 1; p < people-1; p++ {
		fill(0, p)
	}
	refused("past one workspace's cap", 0, people-1)
	var ends []func()
	for w := 1; w < workspaces-1; w++ {
		for p := range people - 1 {
			ends = append(ends, fill(w, p)...)
		}
	}
	refused("past the replicas' cap", workspaces-1, 0)
	ends[0]()
	if status, _, _ := open(workspaces-1, 0); status != http.StatusOK {
		t.Fatalf("a stream once another closed = %d, want 200", status)
	}
}
