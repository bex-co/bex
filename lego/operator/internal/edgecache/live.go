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

// w9/m1032. A cold miss of an announced, cacheable body in disk mode is
// streamed: one goroutine reads the origin and writes the fill's file at the
// origin's pace, and every client of the fill, the one that started it and
// each that joins it, reads the file as it grows. No client holds the fill
// back, and none waits for it to end to get its first byte.

// errFillAborted ends a client's response when the fill it follows failed
// after its bytes began: a client sees a reset, never a short body that
// looks complete.
var errFillAborted = errors.New("edgecache: the fill ended before the whole body")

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
}

func (b *liveBody) Close() error { return b.file.Close() }

// ReadAt reads what the fill has written at off, waiting for at least one
// byte, and returns as soon as it has some: a short read with a nil error,
// which io.SectionReader and io.Copy accept and an io.ReaderAt's contract
// does not, so a client's bytes are never held back for a full buffer. It
// ends with errFillAborted when the fill failed before reaching off.
func (b *liveBody) ReadAt(p []byte, off int64) (int, error) {
	l := b.live
	for {
		l.mu.Lock()
		written, done, err, wake := l.written, l.done, l.err, l.wake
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

// startLive takes over the body of resp, an announced 200 that st keeps, when
// the cache is in disk mode: it creates the fill's file, publishes the fill to
// the flight's clients and starts the goroutine that fills it. It reports
// false, having changed nothing, when the file cannot be created.
func (h *Handler) startLive(resp *http.Response, st *fill) bool {
	if st.dir == "" || st.head || st.background || resp.StatusCode != http.StatusOK || resp.ContentLength <= 0 {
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
	st.flight.publish(st.live)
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
	if err == nil && st.written != lv.entry.size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		// Nothing is stored; every client still reading ends with a reset.
		lv.change(0, false, err)
		st.discard()
		if st.stale != nil {
			h.evictIfSame(st.key, st.stale, st.generation)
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
// body ends (nil) or fails.
func copyLive(lv *liveFill, st *fill, body io.Reader, buf []byte) error {
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			if _, err := st.file.Write(buf[:n]); err != nil {
				return err
			}
			st.written += int64(n)
			// The last bytes are published once the entry is stored, so
			// a request that follows a finished response finds it.
			if st.written < lv.entry.size {
				lv.change(st.written, false, nil)
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
		if st.written > lv.entry.size {
			return io.ErrShortWrite
		}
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
	if h.writeEntryFrom(newFlushWriter(w), r.Method, r.Header, lv.entry, body, cacheStatus, withAge) != nil && r.Context().Value(http.ServerContextKey) != nil {
		panic(http.ErrAbortHandler)
	}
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
