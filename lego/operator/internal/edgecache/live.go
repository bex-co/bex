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

package edgecache

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"sync"
)

// w9/m1032. A cold miss of a cacheable body in disk mode is streamed: one
// goroutine reads the origin and writes the fill's file at the origin's pace,
// and the client that started the fill reads the file as it grows. When the
// origin announced the body's length, each client that joins the fill reads
// it too, so none waits for it to end to get its first byte. A body of
// unknown length is not published to them: it may outgrow the cap, and its
// waiters then fetch for themselves, as they did before. Either way no client
// holds the fill back.

// errFillAborted ends a client's response when the fill it follows failed
// after its bytes began: a client sees a reset, never a short body that
// looks complete.
var errFillAborted = errors.New("edgecache: the fill ended before the whole body")

// errOutgrown ends an unannounced fill that grew past the cap or the fill
// budget: nothing is stored, and its leader reads the origin's remaining
// bytes through its tail once it has read the file.
var errOutgrown = errors.New("edgecache: the body outgrew its fill")

// errServeLive tells ReverseProxy that decide took the body over and the
// leader is answered from the fill's file (runFlight).
var errServeLive = errors.New("edgecache: serve the fill from its file")

// liveFill is a fill in progress whose file clients read while it is written.
type liveFill struct {
	// entry carries the status, header and announced size; it holds no body.
	entry *entry
	path  string

	mu      sync.Mutex
	written int64
	done    bool
	err     error
	// outgrown marks an unannounced fill whose file stopped at written: the
	// rest of the body goes to the leader through tail, which only fillLive
	// writes.
	outgrown bool
	tail     *io.PipeWriter
	// wake is closed, and replaced, at each change.
	wake chan struct{}
}

func newLiveFill(e *entry, path string) *liveFill {
	return &liveFill{entry: e, path: path, wake: make(chan struct{})}
}

func (l *liveFill) change(written int64, done bool, err error) {
	l.mu.Lock()
	if written > l.written {
		l.written = written
	}
	l.done, l.err = l.done || done, errors.Join(l.err, err)
	close(l.wake)
	l.wake = make(chan struct{})
	l.mu.Unlock()
}

// outgrow marks the file complete at what it holds: a reader past it turns to
// its tail.
func (l *liveFill) outgrow() {
	l.mu.Lock()
	l.outgrown = true
	close(l.wake)
	l.wake = make(chan struct{})
	l.mu.Unlock()
}

// announced reports whether the origin announced the body's length.
func (l *liveFill) announced() bool { return l.entry.size >= 0 }

// open gives a client its own handle on the fill's file, which stays readable
// whatever becomes of the file's name.
func (l *liveFill) open(ctx context.Context) (*liveBody, error) {
	f, err := os.Open(l.path)
	if err != nil {
		return nil, err
	}
	return &liveBody{live: l, file: f, ctx: ctx}, nil
}

// liveBody is one client's read handle on a liveFill: an io.ReaderAt whose
// reads wait for the fill to write the bytes they ask for.
type liveBody struct {
	live *liveFill
	file *os.File
	ctx  context.Context
	// tail is the leader's of an unannounced fill: the bytes past the file,
	// should the body outgrow it.
	tail *io.PipeReader
}

func (b *liveBody) Close() error {
	if b.tail != nil {
		// A body that outgrows the file from here on is not read: the
		// fill stops at its next write to the tail.
		_ = b.tail.Close()
	}
	return b.file.Close()
}

// ReadAt reads what the fill has written at off, waiting for at least one
// byte, and returns as soon as it has some: a short read with a nil error,
// which io.SectionReader and io.Copy accept and an io.ReaderAt's contract
// does not, so a client's bytes are never held back for a full buffer. It
// ends with errFillAborted when the fill failed before reaching off.
func (b *liveBody) ReadAt(p []byte, off int64) (int, error) {
	l := b.live
	for {
		l.mu.Lock()
		written, done, err, outgrown, wake := l.written, l.done, l.err, l.outgrown, l.wake
		l.mu.Unlock()
		if off < written {
			n, rerr := b.file.ReadAt(p[:min(int64(len(p)), written-off)], off)
			if n > 0 {
				return n, nil
			}
			return 0, rerr
		}
		if err != nil {
			return 0, errFillAborted
		}
		if outgrown {
			return 0, errOutgrown
		}
		if done {
			return 0, io.EOF
		}
		select {
		case <-wake:
		case <-b.ctx.Done():
			return 0, b.ctx.Err()
		}
	}
}

// liveStream reads an unannounced fill's body in order for its leader: the
// file as it grows, then, if the body outgrew it, the tail.
type liveStream struct {
	body    *liveBody
	off     int64
	tailing bool
}

func (s *liveStream) Read(p []byte) (int, error) {
	if !s.tailing {
		n, err := s.body.ReadAt(p, s.off)
		s.off += int64(n)
		if !errors.Is(err, errOutgrown) {
			return n, err
		}
		s.tailing = true
	}
	return s.body.tail.Read(p)
}

// startLive takes over the body of resp, a 200 with a body that st keeps, when
// the cache is in disk mode: it creates the fill's file, publishes the fill to
// the flight's clients when its length is announced, and starts the goroutine
// that fills it. A ranged leader of a body of unknown length keeps its own
// path (handleRangedFill). It reports false, having changed nothing, when the
// file cannot be created.
func (h *Handler) startLive(resp *http.Response, st *fill) bool {
	announced := resp.ContentLength > 0
	if st.dir == "" || st.head || st.background || resp.StatusCode != http.StatusOK ||
		resp.ContentLength == 0 || (!announced && st.ranged) {
		return false
	}
	file, err := os.CreateTemp(st.dir, "fill-*")
	if err != nil {
		return false
	}
	live := newLiveFill(nil, file.Name())
	leader, err := live.open(st.clientCtx)
	if err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return false
	}
	st.file, st.liveBody = file, leader
	body := resp.Body
	resp.Body = http.NoBody
	e := newEntry(st.key, st.status, st.header, nil, file.Name(), resp.ContentLength, h.cfg.Now(), st.policy)
	e.stamps = st.stamps
	live.entry, st.live = e, live
	if announced {
		st.flight.publish(st.live)
	} else {
		leader.tail, live.tail = io.Pipe()
		// A leader that leaves while it waits on its tail stops waiting.
		context.AfterFunc(st.clientCtx, func() { _ = leader.tail.Close() })
	}
	// The leader's disconnecting no longer cancels the origin's response:
	// the clients that joined the fill, and the store, still want it.
	st.liveStarted.Store(true)
	go h.fillLive(st, body)
	return true
}

// fillLive reads body, the origin's response, into the fill's file at the
// origin's pace, then stores the entry and settles the flight. It owns what
// runFlight leaves it: the fill's budget, the stale entry's file reference
// and the origin's request.
func (h *Handler) fillLive(st *fill, body io.ReadCloser) {
	lv := st.live
	defer func() {
		st.release()
		st.flight.settle(nil, "")
		if st.stale != nil {
			h.mu.Lock()
			h.releaseFileLocked(st.stale.file)
			h.unlock()
		}
		st.cancelOrigin()
	}()
	buf := proxyBuffers.Get()
	defer proxyBuffers.Put(buf)
	err := copyLive(lv, st, body, buf)
	_ = body.Close()
	if err == nil && lv.announced() && st.written != lv.entry.size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		// Nothing is stored. Every client still reading ends with a reset,
		// except the leader of an outgrown fill, whose tail ends cleanly
		// once the file is gone: it has had the whole body.
		var tailErr error
		if !errors.Is(err, errOutgrown) {
			lv.change(0, false, err)
			tailErr = errFillAborted
		}
		st.discard()
		if st.stale != nil {
			h.evictIfSame(st.key, st.stale, st.generation)
		}
		if lv.tail != nil {
			_ = lv.tail.CloseWithError(tailErr)
		}
		return
	}
	// Stored before the clients see the last bytes. A purge during the fill is seen by
	// the store, which keeps nothing: the clients have the whole body from the
	// file all the same.
	e := st.entry(h.cfg.Now())
	if e != nil && h.storeForFlight(e, st.generation, false, st.flight) {
		st.flight.settle(e, statusHit)
	} else if st.stale != nil {
		h.evictIfSame(st.key, st.stale, st.generation)
	}
	lv.change(st.written, true, nil)
}

// copyLive writes body to the fill's file, publishing each chunk, until the
// body ends (nil), fails, or, with no length announced, outgrows the cap or
// the fill budget (relayLive).
func copyLive(lv *liveFill, st *fill, body io.Reader, buf []byte) error {
	announced := lv.announced()
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			if !announced && !st.fits(st.written+int64(n)) {
				return relayLive(lv, st, buf[:n], rerr, body, buf)
			}
			if _, err := st.file.Write(buf[:n]); err != nil {
				return err
			}
			st.written += int64(n)
			// The last bytes are published once the entry is stored, so
			// a request that follows a finished response finds it. With
			// no length announced every byte might be the last, and the
			// end is published the same way.
			if !announced || st.written < lv.entry.size {
				lv.change(st.written, false, nil)
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
		if announced && st.written > lv.entry.size {
			return io.ErrShortWrite
		}
	}
}

// relayLive ends an unannounced fill whose body outgrew what it may keep,
// pending being the chunk that did not fit and rerr the error its read
// returned. The clients waiting on the fill fetch for themselves at once, as
// from a fill that drops its copy; the leader, once it has read the file, is
// sent pending and the rest of the origin's body through its tail, at its own
// pace, since nothing is kept. It returns errOutgrown when the body ended or
// the leader left, and the origin's error when the body failed.
func relayLive(lv *liveFill, st *fill, pending []byte, rerr error, body io.Reader, buf []byte) error {
	st.flight.settle(nil, "")
	lv.outgrow()
	for {
		if len(pending) > 0 {
			if _, err := lv.tail.Write(pending); err != nil {
				return errOutgrown
			}
		}
		switch {
		case rerr == io.EOF:
			return errOutgrown
		case rerr != nil:
			return rerr
		}
		var n int
		n, rerr = body.Read(buf)
		pending = buf[:n]
	}
}

// flushWriter flushes after each write, so a client of a live fill gets its
// bytes as the origin's arrive, whatever the server's buffer holds.
type flushWriter struct {
	http.ResponseWriter
	rc *http.ResponseController
}

func newFlushWriter(w http.ResponseWriter) *flushWriter {
	return &flushWriter{ResponseWriter: w, rc: http.NewResponseController(w)}
}

func (f *flushWriter) Write(p []byte) (int, error) {
	n, err := f.ResponseWriter.Write(p)
	if err == nil {
		_ = f.rc.Flush()
	}
	return n, err
}

func (f *flushWriter) Unwrap() http.ResponseWriter { return f.ResponseWriter }

// serveLive answers r from lv as writeEntry answers it from a stored entry,
// reading the file as the fill writes it. A failure after the first byte
// aborts the response, so the client sees a reset and not a short body.
func (h *Handler) serveLive(w http.ResponseWriter, r *http.Request, lv *liveFill, body *liveBody, cacheStatus string, withAge bool) {
	defer func() { _ = body.Close() }()
	var err error
	if lv.announced() {
		err = h.writeEntryFrom(newFlushWriter(w), r.Method, r.Header, lv.entry, body, cacheStatus, withAge)
	} else {
		err = streamLive(newFlushWriter(w), lv.entry, body, cacheStatus)
	}
	if err != nil && r.Context().Value(http.ServerContextKey) != nil {
		panic(http.ErrAbortHandler)
	}
}

// streamLive answers the leader of an unannounced fill as the origin did,
// with no length, from the file as it grows and then from its tail. Only a
// plain GET leads such a fill (startLive, decide), so no validator or range
// applies.
func streamLive(w http.ResponseWriter, e *entry, body *liveBody, cacheStatus string) error {
	entryHeader(w, e, cacheStatus).Del("Content-Length")
	w.WriteHeader(e.status)
	buf := proxyBuffers.Get()
	defer proxyBuffers.Put(buf)
	_, err := io.CopyBuffer(w, &liveStream{body: body}, buf)
	return err
}

// publish makes lv the flight's live fill and wakes the clients waiting for it.
func (f *flight) publish(lv *liveFill) {
	f.live.Store(lv)
	f.readyOnce.Do(func() { close(f.ready) })
}

// waitLive waits until the flight's response is known to be live or the
// flight is over, and returns the live fill or nil. It reports false when
// ctx ended first.
func (f *flight) waitLive(ctx context.Context) (*liveFill, bool) {
	select {
	case <-f.ready:
		return f.live.Load(), true
	case <-ctx.Done():
		return nil, false
	}
}
