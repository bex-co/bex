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

package staticserver

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/byterange"
)

// zeroStream is a streamed object of size zero bytes, generated as it is
// read, so a test can stream far more than it holds. Each open and close is
// signalled on its channels.
type zeroStream struct {
	size int64
	// gate, when set, holds each body's reads until it is closed.
	gate chan struct{}
	// failAfter, when positive, ends each body with an error after that many
	// bytes, as a store connection that drops mid-object.
	failAfter int64
	opened    chan struct{}
	closed    chan struct{}
}

func newZeroStream(size int64) *zeroStream {
	return &zeroStream{size: size, opened: make(chan struct{}, 64), closed: make(chan struct{}, 64)}
}

func (z *zeroStream) object() Object {
	return Object{ContentType: "application/octet-stream", Size: z.size, StoreETag: `"zero"`, Open: z.open}
}

func (z *zeroStream) open(ctx context.Context, start, end int64) (io.ReadCloser, error) {
	z.opened <- struct{}{}
	return &zeroBody{ctx: ctx, z: z, left: end - start + 1}, nil
}

var errStoreDropped = errors.New("store connection dropped")

type zeroBody struct {
	ctx  context.Context
	z    *zeroStream
	left int64
	read int64
	once sync.Once
}

func (b *zeroBody) Read(p []byte) (int, error) {
	if b.z.gate != nil {
		select {
		case <-b.z.gate:
		case <-b.ctx.Done():
		}
	}
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	if b.left == 0 {
		return 0, io.EOF
	}
	if b.z.failAfter > 0 && b.read >= b.z.failAfter {
		return 0, errStoreDropped
	}
	n := int64(len(p))
	n = min(n, b.left)
	clear(p[:n])
	b.left -= n
	b.read += n
	return int(n), nil
}

func (b *zeroBody) Close() error {
	b.once.Do(func() { b.z.closed <- struct{}{} })
	return nil
}

func newZeroStreamServer(t *testing.T, z *zeroStream) (*Handler, *httptest.Server) {
	t.Helper()
	h, _ := newTestHandler(t, Site{}, map[string]Object{key("big.bin"): z.object()})
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return h, server
}

func getFrom(t *testing.T, ctx context.Context, server *httptest.Server, client string) (*http.Response, error) {
	t.Helper()
	return getRangeFrom(t, ctx, server, client, "")
}

// getRangeFrom is getFrom with a Range header, when rng is set.
func getRangeFrom(t *testing.T, ctx context.Context, server *httptest.Server, client, rng string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/big.bin", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = testHost
	if client != "" {
		req.Header.Set("True-Client-IP", client)
	}
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	return server.Client().Do(req)
}

// farParts is a Range of two large parts of a zeroStream of 1 GiB, far enough
// apart that each is a span of the store of its own.
const farParts = "bytes=0-268435455,900000000-900000099"

func getMultipart(t *testing.T, ctx context.Context, server *httptest.Server) *http.Response {
	t.Helper()
	res, err := getRangeFrom(t, ctx, server, "", farParts)
	if err != nil {
		t.Fatal(err)
	}
	if mediaType, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type")); res.StatusCode != http.StatusPartialContent || mediaType != "multipart/byteranges" {
		_ = res.Body.Close()
		t.Fatalf("GET %s => %d %q, want a multipart 206", farParts, res.StatusCode, res.Header.Get("Content-Type"))
	}
	return res
}

// assertOneSpanOpened checks that a multipart answer cut off in its first part
// never opened its second.
func assertOneSpanOpened(t *testing.T, z *zeroStream) {
	t.Helper()
	if n := len(z.opened); n != 1 {
		t.Errorf("the store was opened %d times, want once: no span opens after the response ends", n)
	}
}

func waitFor(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func waitForNoStreams(t *testing.T, h *Handler) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(h.streams.slots) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("%d stream slots still held", len(h.streams.slots))
		}
		time.Sleep(time.Millisecond)
	}
}

// Many concurrent downloads of a file far past the in-memory bound keep the
// server's heap within a fixed bound, and the bound does not grow with the
// file: a server that buffered the object would hold concurrency × size. The
// heap is what it measures, not the write deadline, which a starved ship-gate
// host outlasted mid-download (w6/m1172): the deadline is the slow-client
// tests' to check.
func TestStreamsKeepTheHeapFlatWhateverTheFileSize(t *testing.T) {
	saved := streamWriteTimeout
	streamWriteTimeout = time.Hour
	t.Cleanup(func() { streamWriteTimeout = saved })
	const concurrency = 4
	const heapBound = 48 << 20
	for _, size := range []int64{64 << 20, 256 << 20} {
		_, server := newZeroStreamServer(t, newZeroStream(size))
		var before runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)

		stop, peaked := make(chan struct{}), make(chan uint64)
		go func() {
			var peak uint64
			var m runtime.MemStats
			for {
				runtime.ReadMemStats(&m)
				peak = max(peak, m.HeapInuse)
				select {
				case <-stop:
					peaked <- peak
					return
				case <-time.After(2 * time.Millisecond):
				}
			}
		}()
		var wg sync.WaitGroup
		received := make([]int64, concurrency)
		errs := make([]error, concurrency)
		for i := range concurrency {
			wg.Go(func() {
				res, err := getFrom(t, t.Context(), server, "")
				if err != nil {
					errs[i] = err
					return
				}
				defer func() { _ = res.Body.Close() }()
				received[i], errs[i] = io.Copy(io.Discard, res.Body)
			})
		}
		wg.Wait()
		close(stop)
		peak := <-peaked
		for i := range concurrency {
			if errs[i] != nil || received[i] != size {
				t.Fatalf("download %d of %d MiB: %d bytes, %v", i, size>>20, received[i], errs[i])
			}
		}
		growth := int64(peak) - int64(before.HeapInuse)
		t.Logf("%d downloads of %d MiB: heap in use grew %.1f MiB at its peak", concurrency, size>>20, float64(growth)/(1<<20))
		if growth > heapBound {
			t.Errorf("%d downloads of %d MiB grew the heap by %d MiB, want under %d MiB", concurrency, size>>20, growth>>20, heapBound>>20)
		}
	}
}

func TestStreamCapsShedTheOverflowWith503(t *testing.T) {
	t.Run("replica cap", func(t *testing.T) {
		z := newZeroStream(8 << 20)
		z.gate = make(chan struct{})
		h, server := newZeroStreamServer(t, z)
		h.streams = newFetchGate(2, 0)
		h.admission.wait = 0
		results := holdDownloads(t, server, z, "198.51.100.1", "198.51.100.2")

		res, err := getFrom(t, t.Context(), server, "198.51.100.3")
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusServiceUnavailable || res.Header.Get("Retry-After") == "" {
			t.Fatalf("a third stream over a cap of 2 => %d (Retry-After %q), want 503 with Retry-After", res.StatusCode, res.Header.Get("Retry-After"))
		}
		close(z.gate)
		for got := range results {
			if got != z.size {
				t.Errorf("a held download read %d bytes, want %d", got, z.size)
			}
		}
		waitForNoStreams(t, h)
		if got := downloadAll(t, server, "198.51.100.3"); got != z.size {
			t.Errorf("after the streams ended a new one read %d bytes, want %d", got, z.size)
		}
	})

	t.Run("client cap", func(t *testing.T) {
		z := newZeroStream(8 << 20)
		z.gate = make(chan struct{})
		h, server := newZeroStreamServer(t, z)
		h.clientStreams = newKeyedLimiter(1)
		h.admission.wait = 0
		results := holdDownloads(t, server, z, "198.51.100.1")

		res, err := getFrom(t, t.Context(), server, "198.51.100.1")
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("a second stream of one client over its cap of 1 => %d, want 503", res.StatusCode)
		}
		other := holdDownloads(t, server, z, "198.51.100.2")
		close(z.gate)
		for got := range results {
			if got != z.size {
				t.Errorf("the first client's download read %d bytes, want %d", got, z.size)
			}
		}
		for got := range other {
			if got != z.size {
				t.Errorf("another client's download read %d bytes, want %d", got, z.size)
			}
		}
	})
}

// holdDownloads starts one download per client and returns once each holds
// its stream (its store body is open); the channel yields the bytes each
// read once z's gate opens.
func holdDownloads(t *testing.T, server *httptest.Server, z *zeroStream, clients ...string) <-chan int64 {
	t.Helper()
	results := make(chan int64, len(clients))
	var wg sync.WaitGroup
	for _, client := range clients {
		wg.Go(func() {
			res, err := getFrom(t, context.Background(), server, client)
			if err != nil {
				t.Error(err)
				results <- -1
				return
			}
			defer func() { _ = res.Body.Close() }()
			n, _ := io.Copy(io.Discard, res.Body)
			results <- n
		})
		waitFor(t, z.opened, "a download to open its stream")
	}
	go func() { wg.Wait(); close(results) }()
	return results
}

func downloadAll(t *testing.T, server *httptest.Server, client string) int64 {
	t.Helper()
	res, err := getFrom(t, t.Context(), server, client)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET => %d, want 200", res.StatusCode)
	}
	n, err := io.Copy(io.Discard, res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestASlowClientIsCutOffAtTheWriteDeadline(t *testing.T) {
	saved := streamWriteTimeout
	streamWriteTimeout = 300 * time.Millisecond
	t.Cleanup(func() { streamWriteTimeout = saved })
	z := newZeroStream(1 << 30)
	h, server := newZeroStreamServer(t, z)

	res, err := getFrom(t, t.Context(), server, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET => %d, want 200", res.StatusCode)
	}
	// The client reads nothing more: once the socket buffers fill, a write
	// waits past its deadline and the server ends the response.
	waitFor(t, z.closed, "the store body to close after the write deadline")
	waitForNoStreams(t, h)
	if n, _ := io.Copy(io.Discard, res.Body); n >= z.size {
		t.Errorf("the stalled client still received the whole %d bytes", n)
	}
}

func TestAClientThatGoesAwayClosesTheStoreBody(t *testing.T) {
	z := newZeroStream(1 << 30)
	h, server := newZeroStreamServer(t, z)
	ctx, cancel := context.WithCancel(t.Context())
	res, err := getFrom(t, ctx, server, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(io.Discard, res.Body, 1<<20); err != nil {
		t.Fatal(err)
	}
	cancel()
	_ = res.Body.Close()
	waitFor(t, z.closed, "the store body to close after the client left")
	waitForNoStreams(t, h)
}

// ServeContent reads a multipart answer's parts from a goroutine of its own
// (w6/216). A client that stops reading is cut off at the write deadline as
// for one range: the response ends while that goroutine may still be reading
// the store, which stops at once, closes its body and opens no later span.
func TestASlowClientOfAMultipartAnswerIsCutOff(t *testing.T) {
	saved := streamWriteTimeout
	streamWriteTimeout = 300 * time.Millisecond
	t.Cleanup(func() { streamWriteTimeout = saved })
	z := newZeroStream(1 << 30)
	h, server := newZeroStreamServer(t, z)
	res := getMultipart(t, t.Context(), server)
	defer func() { _ = res.Body.Close() }()
	waitFor(t, z.closed, "the store body to close after the write deadline")
	waitForNoStreams(t, h)
	assertOneSpanOpened(t, z)
}

func TestAClientThatLeavesAMultipartAnswerClosesTheStoreBody(t *testing.T) {
	z := newZeroStream(1 << 30)
	h, server := newZeroStreamServer(t, z)
	ctx, cancel := context.WithCancel(t.Context())
	res := getMultipart(t, ctx, server)
	if _, err := io.CopyN(io.Discard, res.Body, 1<<20); err != nil {
		t.Fatal(err)
	}
	cancel()
	_ = res.Body.Close()
	waitFor(t, z.closed, "the store body to close after the client left")
	waitForNoStreams(t, h)
	assertOneSpanOpened(t, z)
}

// stalledBody is a store body whose read waits for its request's context,
// as a store that stopped sending does; reading is closed once a read waits.
type stalledBody struct {
	ctx     context.Context
	reading chan struct{}
}

func (b stalledBody) Read([]byte) (int, error) {
	close(b.reading)
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (stalledBody) Close() error { return nil }

// ServeContent may still be inside a read of a multipart answer's store when
// the response ends (w6/216). stop cancels that read rather than waiting on
// the store for it, and reports the response's ranges read short.
func TestStreamBodyStopCancelsAReadWaitingOnTheStore(t *testing.T) {
	reading := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	b := &streamBody{size: 100, ctx: ctx, cancel: cancel, open: func(ctx context.Context, _, _ int64) (io.ReadCloser, error) {
		return stalledBody{ctx: ctx, reading: reading}, nil
	}}
	if err := b.begin([]byterange.Range{{First: 0, Last: 99}}); err != nil {
		t.Fatal(err)
	}
	read := make(chan error, 1)
	go func() {
		_, err := b.Read(make([]byte, 10))
		read <- err
	}()
	waitFor(t, reading, "the read to wait on the store")
	stopped := make(chan bool, 1)
	go func() { stopped <- b.stop() }()
	select {
	case short := <-stopped:
		if !short {
			t.Error("stop reported the ranges read in full, want short")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stop waited on the store's read")
	}
	if err := <-read; err == nil {
		t.Error("the read waiting on the store returned no error")
	}
	if _, err := b.Read(make([]byte, 10)); !errors.Is(err, errStreamStopped) {
		t.Errorf("a read after stop = %v, want %v", err, errStreamStopped)
	}
}

// A store connection that drops mid-object ends the response short of its
// Content-Length, so the client sees a truncated body, never a complete one.
func TestAStoreErrorMidStreamTruncatesTheResponse(t *testing.T) {
	z := newZeroStream(64 << 20)
	z.failAfter = 1 << 20
	h, server := newZeroStreamServer(t, z)
	res, err := getFrom(t, t.Context(), server, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK || res.ContentLength != z.size {
		t.Fatalf("GET => %d with Content-Length %d, want 200 and %d", res.StatusCode, res.ContentLength, z.size)
	}
	n, err := io.Copy(io.Discard, res.Body)
	if err == nil || n >= z.size {
		t.Fatalf("read %d bytes with error %v, want a truncated body and an error", n, err)
	}
	waitFor(t, z.closed, "the store body to close")
	waitForNoStreams(t, h)
}

// A compressible file's identity body streams with no Content-Length
// (w6/214), so a store connection that drops mid-object aborts the response:
// the client still sees a truncated body, never a complete chunked one.
// The same holds for a 404.html page that large.
func TestAStoreErrorMidStreamTruncatesAnUnframedResponse(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		site       Site
		status     int
	}{
		{"file", "/big.wasm", Site{}, http.StatusOK},
		{"404 page", "/missing", Site{NoSPAFallback: true}, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			z := newZeroStream(64 << 20)
			z.failAfter = 1 << 20
			obj := z.object()
			obj.ContentType = "application/wasm"
			if tc.status == http.StatusNotFound {
				obj.ContentType = "text/html"
			}
			h, _ := newTestHandler(t, tc.site, map[string]Object{key("big.wasm"): obj, key("404.html"): obj})
			server := httptest.NewServer(h)
			t.Cleanup(server.Close)
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = testHost
			req.Header.Set("Accept-Encoding", "identity")
			res, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			if res.StatusCode != tc.status || !unframed(res) {
				t.Fatalf("GET => %d with Content-Length %d TE %v, want %d chunked", res.StatusCode, res.ContentLength, res.TransferEncoding, tc.status)
			}
			if n, err := io.Copy(io.Discard, res.Body); err == nil || n >= z.size {
				t.Fatalf("read %d bytes with error %v, want a truncated body and an error", n, err)
			}
			waitFor(t, z.closed, "the store body to close")
			waitForNoStreams(t, h)
		})
	}
}

// The per-write deadline replaces the server's whole-response WriteTimeout
// (120 s in cmd/staticserver), so a download that takes longer than it over a
// slow link still completes.
func TestAStreamOutlastsTheServerWriteTimeout(t *testing.T) {
	z := newZeroStream(32 << 20)
	h, _ := newTestHandler(t, Site{}, map[string]Object{key("big.bin"): z.object()})
	server := httptest.NewUnstartedServer(h)
	server.Config.WriteTimeout = 200 * time.Millisecond
	server.Start()
	t.Cleanup(server.Close)

	res, err := getFrom(t, t.Context(), server, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var n int64
	started := time.Now()
	for {
		m, err := io.CopyN(io.Discard, res.Body, 1<<20)
		n += m
		if err != nil {
			if !errors.Is(err, io.EOF) {
				t.Fatalf("after %d bytes in %v: %v", n, time.Since(started), err)
			}
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if n != z.size {
		t.Fatalf("read %d bytes, want %d", n, z.size)
	}
	if elapsed := time.Since(started); elapsed < 4*server.Config.WriteTimeout {
		t.Fatalf("the download took %v, too fast to outlast the %v WriteTimeout", elapsed, server.Config.WriteTimeout)
	}
}
