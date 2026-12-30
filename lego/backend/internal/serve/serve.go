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

// Package serve is the shared HTTP serve/shutdown lifecycle for the backend
// binaries (w1/m30 + w1/m52). It closes the two halves of the roll-window race:
//
//   - w1/m30: on SIGTERM, drain in-flight requests instead of serving through
//     the whole termination grace period ([UntilShutdown]'s Shutdown call).
//   - w1/m52: on SIGTERM, keep ACCEPTING new requests for a drain window while
//     the readiness probe reports draining — Traefik/kube-proxy keep routing to
//     a terminating pod for a few seconds after the kill, and those late-routed
//     requests must succeed, not hit a closed listener (the 502s in the
//     2026-07-18 incident). The image is a static binary with no shell, so the
//     usual `preStop: exec sleep` is unavailable; the drain lives in-process.
//
// A third piece came later (w8-routine/446): a stream its client cannot resume,
// such as a sandbox command's output, is held past the in-flight budget until
// it ends, up to a bound of its own ([Streams]).
package serve

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Readiness is the /readyz answer: 200 until [Readiness.StartDraining], 503
// after. It is deliberately separate from /healthz (liveness) — flipping the
// one probe both point at would make the kubelet restart a pod that is merely
// draining. One Readiness is shared by every server in the process; the first
// server to begin draining flips it for all of them (the pod is one endpoint).
//
// A process that cannot serve yet, because it waits for its database, answers
// 503 from StartWaiting to Started: alive, and not Ready.
type Readiness struct {
	waiting, draining atomic.Bool
}

// StartWaiting makes the handler answer 503 until Started.
func (r *Readiness) StartWaiting() { r.waiting.Store(true) }

// Started ends StartWaiting. It does not undo StartDraining.
func (r *Readiness) Started() { r.waiting.Store(false) }

// StartDraining makes the handler answer 503 from now on. Idempotent.
func (r *Readiness) StartDraining() { r.draining.Store(true) }

// Handler serves GET /readyz: 200 "ok" while ready, 503 "starting" between
// StartWaiting and Started, 503 "draining" after StartDraining. Regular request handling is unaffected either way — the whole
// point of the drain window is that real requests keep succeeding while the
// probe says "stop routing new work here".
func (r *Readiness) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if r.draining.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("draining"))
			return
		}
		if r.waiting.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("starting"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

// Options bounds UntilShutdown's termination sequence. The zero value is the
// pre-m52 behavior: no drain window, 10s in-flight shutdown timeout.
type Options struct {
	// Readiness, when non-nil, is flipped to draining the moment ctx is
	// cancelled — before the drain window starts.
	Readiness *Readiness
	// DrainWindow is how long the server keeps serving NEW requests after ctx
	// is cancelled, so endpoints/ingress catch up with the readiness flip
	// before the listener closes. It must fit inside the pod's
	// terminationGracePeriodSeconds together with ShutdownTimeout.
	DrainWindow time.Duration
	// ShutdownTimeout bounds the in-flight drain (http.Server.Shutdown) after
	// the drain window. Zero means 10s, the w1/m30 budget.
	ShutdownTimeout time.Duration
	// Streams, when non-nil, are the responses that outlive ShutdownTimeout
	// (w8-routine/446): once it has passed, the server waits on for the
	// streams still held, until StreamTimeout after the listener closed. Then
	// it ends them with ErrShutdown and gives them StreamGrace to tell their
	// clients. A request that is not held is cut at ShutdownTimeout, as
	// before. DrainWindow, StreamTimeout and StreamGrace must fit inside
	// terminationGracePeriodSeconds.
	Streams *Streams
	// StreamTimeout bounds a held stream, counted from the moment the
	// listener closes. Zero, or one no longer than ShutdownTimeout, holds
	// nothing past ShutdownTimeout.
	StreamTimeout time.Duration
}

const (
	defaultShutdownTimeout = 10 * time.Second
	// StreamGrace is how long a held stream ended at StreamTimeout gets to
	// tell its client why, before UntilShutdown returns.
	StreamGrace = 10 * time.Second
	// shutdownSettle lets http.Server.Shutdown see the connection of a stream
	// that just ended go idle: Shutdown polls at most every 500 ms.
	shutdownSettle = time.Second
)

// UntilShutdown runs srv.ListenAndServe in a goroutine and blocks until either
// the server stops on its own (a bind/startup error, returned as-is) or ctx is
// cancelled — on cancel it flips readiness, keeps serving through the drain
// window, then gracefully shuts the server down within ShutdownTimeout, or
// StreamTimeout while opts.Streams holds a stream, and returns nil on a clean
// drain.
func UntilShutdown(ctx context.Context, srv *http.Server, opts Options) error {
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()
	select {
	case err := <-serveErr:
		// The server stopped before any signal — e.g. the port was already
		// bound. ErrServerClosed only arises from the Shutdown in the ctx.Done
		// path below, so here it means a clean stop; anything else is a real
		// startup error the caller should fail fast on.
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		if opts.Readiness != nil {
			opts.Readiness.StartDraining()
		}
		if opts.DrainWindow > 0 {
			time.Sleep(opts.DrainWindow)
		}
		return shutdown(srv, opts)
	}
}

// shutdown closes the listener and waits for the requests in flight, until
// cutOff says the ones still open may be cut. It returns nil once every
// connection is idle, unless held streams had to be ended at their bound;
// otherwise the cause cutOff gave.
func shutdown(srv *http.Server, opts Options) error {
	ctx, cut := context.WithCancelCause(context.Background())
	defer cut(nil)
	go func() { cut(cutOff(ctx, opts)) }()
	err := srv.Shutdown(ctx)
	if err != nil && ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if err == nil && opts.Streams.ended() {
		return streamsEnded(opts)
	}
	return err
}

// cutOff waits until the requests still open may be cut, and returns why. A
// request gets ShutdownTimeout; a held stream gets StreamTimeout and then
// StreamGrace. It returns nil at once when ctx ends, which is Shutdown having
// returned.
func cutOff(ctx context.Context, opts Options) error {
	timeout := opts.ShutdownTimeout
	if timeout <= 0 {
		timeout = defaultShutdownTimeout
	}
	if !sleep(ctx, timeout) {
		return nil
	}
	cut := fmt.Errorf("requests still open %s after the listener closed: %w", timeout, context.DeadlineExceeded)
	if opts.Streams == nil || opts.StreamTimeout <= timeout || opts.Streams.Open() == 0 {
		return cut
	}
	log.Printf("serve: %d streams still open; holding them for up to %s after the listener closed", opts.Streams.Open(), opts.StreamTimeout)
	bound, cancel := context.WithTimeout(ctx, opts.StreamTimeout-timeout)
	defer cancel()
	if opts.Streams.wait(bound) == nil {
		sleep(ctx, shutdownSettle)
		return cut
	}
	if ctx.Err() != nil {
		return nil
	}
	log.Printf("serve: %d streams still open %s after the listener closed; ending them", opts.Streams.Open(), opts.StreamTimeout)
	opts.Streams.end()
	grace, cancelGrace := context.WithTimeout(ctx, StreamGrace)
	defer cancelGrace()
	if opts.Streams.wait(grace) == nil {
		// A stream releases its hold before net/http has finished its
		// response: let that end, as above but inside StreamGrace, so its
		// client reads the reason and the end of the stream, not a cut
		// (w5/223).
		sleep(grace, shutdownSettle)
	}
	return streamsEnded(opts)
}

// streamsEnded is shutdown's error once it ended held streams at their bound.
func streamsEnded(opts Options) error {
	return fmt.Errorf("streams still open %s after the listener closed: %w", opts.StreamTimeout, context.DeadlineExceeded)
}

// sleep waits d and reports true, or reports false once ctx ends first.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// ErrShutdown is the cause a held stream's context ends with once its
// server's StreamTimeout has passed: the process is about to exit.
var ErrShutdown = errors.New("the server shut down")

// Streams counts the responses a terminating server serves to their end
// instead of cutting them at ShutdownTimeout (w8-routine/446): a stream its
// client cannot resume, such as a sandbox command's output, which the pinned
// Render CLI never reconnects. The zero value is ready to use, and a nil
// *Streams holds nothing.
type Streams struct {
	once  sync.Once
	bound context.Context
	stop  context.CancelCauseFunc

	mu   sync.Mutex
	open int
	idle chan struct{} // closed when open drops back to zero
}

func (s *Streams) init() {
	s.once.Do(func() { s.bound, s.stop = context.WithCancelCause(context.Background()) })
}

// Hold counts one stream in until release, which must be called once the
// stream ends. The returned context is ctx, also ended with ErrShutdown once
// the server's StreamTimeout has passed, so the stream can say why it ends.
func (s *Streams) Hold(ctx context.Context) (held context.Context, release func()) {
	if s == nil {
		return ctx, func() {}
	}
	s.init()
	s.mu.Lock()
	if s.open == 0 {
		s.idle = make(chan struct{})
	}
	s.open++
	s.mu.Unlock()
	held, cancel := context.WithCancelCause(ctx)
	unhook := context.AfterFunc(s.bound, func() { cancel(context.Cause(s.bound)) })
	return held, sync.OnceFunc(func() {
		unhook()
		cancel(nil)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.open--
		if s.open == 0 {
			close(s.idle)
		}
	})
}

// Open reports how many streams are held.
func (s *Streams) Open() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.open
}

// wait returns once no stream is held, or ctx's error once ctx ends first.
func (s *Streams) wait(ctx context.Context) error {
	s.mu.Lock()
	if s.open == 0 {
		s.mu.Unlock()
		return nil
	}
	idle := s.idle
	s.mu.Unlock()
	select {
	case <-idle:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// end ends every held stream's context, and every later one's, with
// ErrShutdown.
func (s *Streams) end() {
	s.init()
	s.stop(ErrShutdown)
}

// ended reports whether end has been called.
func (s *Streams) ended() bool {
	if s == nil {
		return false
	}
	s.init()
	return s.bound.Err() != nil
}
