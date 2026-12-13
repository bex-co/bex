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
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// w9/m1032. A cold miss streams to its clients while the cache fills, and the
// fill runs at the origin's pace, not at the pace of the slowest client.

// streamWait is how long a test waits for something that must happen while
// the origin is still stalled: far under the ten seconds eventually allows,
// far over what an in-process copy takes.
const streamWait = 3 * time.Second

// gatedWriter is a client: it keeps a body check, signals its first byte, and
// holds each Write after the first until gate closes (nil: never holds).
type gatedWriter struct {
	*bodyCheck
	first chan struct{}
	gate  chan struct{}
	once  sync.Once
}

func newGatedWriter(from int64, gate chan struct{}) *gatedWriter {
	return &gatedWriter{bodyCheck: &bodyCheck{header: http.Header{}, from: from}, first: make(chan struct{}), gate: gate}
}

func (g *gatedWriter) Write(p []byte) (int, error) {
	n, err := g.bodyCheck.Write(p)
	g.once.Do(func() { close(g.first) })
	if g.gate != nil {
		<-g.gate
	}
	return n, err
}

// serveGated sends h one GET on a gated writer in a goroutine and returns the
// writer and a channel closed when the response is over.
func serveGated(h http.Handler, target string, from int64, header map[string]string, gate chan struct{}) (*gatedWriter, chan struct{}) {
	g := newGatedWriter(from, gate)
	done := make(chan struct{})
	go func() {
		defer close(done)
		r := httptest.NewRequest("GET", target, nil)
		for k, v := range header {
			r.Header.Set(k, v)
		}
		h.ServeHTTP(g, r)
	}()
	return g, done
}

func awaitFirstByte(t *testing.T, what string, g *gatedWriter) {
	t.Helper()
	select {
	case <-g.first:
	case <-time.After(streamWait):
		t.Fatalf("%s got no byte within %s while the origin had sent half the body: it waits for the fill to end", what, streamWait)
	}
}

// While the origin has sent half of an announced body and stalls, a client
// that joins the fill, whole or ranged, gets its first byte at once, and a
// cold ranged request gets its own.
func TestAColdMissStreamsItsFirstByteWhileTheOriginIsStalled(t *testing.T) {
	h, o, release, dir := newStallingCache(t, Config{MaxBytes: 64 * mib, MaxObjectBytes: 16 * mib})
	size := 8 * mib
	slow := fmt.Sprintf("http://app.test/slow.bin?size=%d", size)
	leader, leaderDone := serveGated(h, slow, 0, nil, nil)
	awaitFirstByte(t, "the leader", leader)
	eventually(t, "the origin stalled at half", func() bool { return o.stalled.Load() == 1 })

	joiner, joinerDone := serveGated(h, slow, 0, nil, nil)
	awaitFirstByte(t, "a client joining the fill", joiner)
	ranged, rangedDone := serveGated(h, slow, 1000, map[string]string{"Range": "bytes=1000-1999"}, nil)
	awaitFirstByte(t, "a ranged client joining the fill", ranged)

	cold := fmt.Sprintf("http://app.test/slow2.bin?size=%d", size)
	coldRanged, coldRangedDone := serveGated(h, cold, 10, map[string]string{"Range": "bytes=10-109"}, nil)
	awaitFirstByte(t, "the leader of a cold ranged request", coldRanged)

	release()
	for _, d := range []chan struct{}{leaderDone, joinerDone, rangedDone, coldRangedDone} {
		within(t, "the response", d)
	}
	assertLarge(t, "the leader", leader.bodyCheck, http.StatusOK, statusMiss, size)
	assertLarge(t, "the joiner", joiner.bodyCheck, http.StatusOK, statusHit, size)
	assertLarge(t, "the ranged joiner", ranged.bodyCheck, http.StatusPartialContent, statusHit, 1000)
	assertLarge(t, "the cold ranged leader", coldRanged.bodyCheck, http.StatusPartialContent, statusMiss, 100)
	eventually(t, "both fills stored", func() bool {
		return storedFile(h, slow) != "" && storedFile(h, cold) != ""
	})
	assertStoredOnly(t, h, dir, size, size)
}

// A client of a cold miss that stops reading does not hold the fill back: the
// object is complete in the store while that client is still stuck on its
// first write.
func TestASlowClientDoesNotSlowTheFill(t *testing.T) {
	h, o, _, dir := newStallingCache(t, Config{MaxBytes: 64 * mib, MaxObjectBytes: 16 * mib})
	size := 8 * mib
	target := fmt.Sprintf("http://app.test/big.bin?size=%d", size)
	gate := make(chan struct{})
	releaseGate := sync.OnceFunc(func() { close(gate) })
	t.Cleanup(releaseGate)
	leader, leaderDone := serveGated(h, target, 0, nil, gate)
	awaitFirstByte(t, "the leader", leader)
	deadline := time.Now().Add(streamWait)
	for storedFile(h, target) == "" {
		if time.Now().After(deadline) {
			t.Fatalf("the %d MiB fill was not stored within %s of a client that reads nothing: the fill moves at the client's pace (leader has %d bytes)", size>>20, streamWait, leader.n)
		}
		time.Sleep(time.Millisecond)
	}
	releaseGate()
	within(t, "the leader's response", leaderDone)
	assertLarge(t, "the stuck leader", leader.bodyCheck, http.StatusOK, statusMiss, size)
	if o.hits.Load() != 1 {
		t.Fatalf("origin hits = %d, want 1", o.hits.Load())
	}
	assertStoredOnly(t, h, dir, size)
}

// abortingOrigin serves /abort.bin as an announced body of ?size= bytes: half
// of it, then, once release closes, a cut connection. After heal it serves the
// whole body.
type abortingOrigin struct {
	largeOrigin
	release chan struct{}
	healed  atomic.Bool
	sent    atomic.Int64
}

func (o *abortingOrigin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if o.healed.Load() {
		o.largeOrigin.ServeHTTP(w, r)
		return
	}
	size, _ := strconv.ParseInt(r.URL.Query().Get("size"), 10, 64)
	w.Header().Set("Cache-Control", "max-age=600")
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	_, _ = io.CopyN(w, io.NewSectionReader(patternAt{}, 0, size), size/2)
	w.(http.Flusher).Flush()
	o.sent.Add(1)
	<-o.release
	panic(http.ErrAbortHandler)
}

// getAll reads the whole body of one GET to the cache served over HTTP.
func getAll(url string, header map[string]string) (int, error) {
	req, _ := http.NewRequest("GET", url, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	n, err := io.Copy(io.Discard, resp.Body)
	return int(n), err
}

// An origin that closes half way through an announced body ends each client's
// response with a reset, not a short body that looks complete, and nothing is
// stored, on disk or after a restart; the next request fills once.
func TestAnOriginThatClosesMidFillResetsEachClientAndStoresNothing(t *testing.T) {
	o := &abortingOrigin{release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(o.release) })
	t.Cleanup(release)
	h, dir := newDiskCache(t, o, Config{MaxBytes: 64 * mib, MaxObjectBytes: 16 * mib, Persist: true})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	size := 4 * mib
	target := fmt.Sprintf("%s/abort.bin?size=%d", srv.URL, size)

	type result struct {
		n   int
		err error
	}
	results := make(chan result, 3)
	start := func(header map[string]string) {
		go func() {
			n, err := getAll(target, header)
			results <- result{n, err}
		}()
	}
	start(nil)
	eventually(t, "the origin's first half", func() bool { return o.sent.Load() == 1 })
	start(nil)
	start(map[string]string{"Range": fmt.Sprintf("bytes=0-%d", size-1)})
	time.Sleep(100 * time.Millisecond) // the two join the fill
	release()
	for range 3 {
		select {
		case r := <-results:
			if r.err == nil {
				t.Fatalf("a client of the cut fill read %d bytes of %d and no error: the short body looks complete", r.n, size)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("a client of the cut fill never ended")
		}
	}
	eventually(t, "the failed fill released", func() bool { return h.fillBytes.used.Load() == 0 && len(files(t, dir)) == 0 })
	if len(h.entries) != 0 {
		t.Fatalf("the cache holds %d entries after a cut fill", len(h.entries))
	}

	// A restart finds no partial entry either.
	again := mustNew(t, mustURL(t, srv.URL), Config{Dir: dir, Profile: ProfileAll, MaxBytes: 64 * mib, MaxObjectBytes: 16 * mib, Persist: true})
	if len(again.entries) != 0 || len(again.reloaded) != 0 || len(files(t, dir)) != 0 {
		t.Fatalf("after a restart: %d entries, %d reloaded, files %v; want none", len(again.entries), len(again.reloaded), files(t, dir))
	}

	o.healed.Store(true)
	assertLarge(t, "the next request", serveLarge(h, "GET", fmt.Sprintf("http://app.test/abort.bin?size=%d", size), 0, nil), http.StatusOK, statusMiss, size)
}

// A purge that comes during a fill does not cut it short: every client gets
// the whole body, and none of it is stored.
func TestAPurgeDuringAFillLetsItsClientsFinishAndStoresNothing(t *testing.T) {
	h, o, release, dir := newStallingCache(t, Config{MaxBytes: 64 * mib, MaxObjectBytes: 16 * mib})
	size := 8 * mib
	slow := fmt.Sprintf("http://app.test/slow.bin?size=%d", size)
	leader, leaderDone := serveGated(h, slow, 0, nil, nil)
	awaitFirstByte(t, "the leader", leader)
	eventually(t, "the origin stalled at half", func() bool { return o.stalled.Load() == 1 })
	joiner, joinerDone := serveGated(h, slow, 0, nil, nil)
	awaitFirstByte(t, "the joiner", joiner)

	h.Purge()
	release()
	within(t, "the leader", leaderDone)
	within(t, "the joiner", joinerDone)
	assertLarge(t, "the leader", leader.bodyCheck, http.StatusOK, statusMiss, size)
	assertLarge(t, "the joiner", joiner.bodyCheck, http.StatusOK, statusHit, size)
	eventually(t, "the purged fill gone", func() bool { return len(files(t, dir)) == 0 && h.fillBytes.used.Load() == 0 })
	if storedFile(h, slow) != "" {
		t.Fatal("a fill that a purge overtook was stored")
	}
}

// A body that grows past the cap with no announced length is no live fill:
// every client still gets all of it, and the copy is dropped.
func TestAnUnannouncedBodyPastTheCapPassesThroughToEveryClient(t *testing.T) {
	h, _, release, dir := newStallingCache(t, Config{MaxBytes: 64 * mib, MaxObjectBytes: mib})
	size := 3 * mib
	target := fmt.Sprintf("http://app.test/slow.bin?size=%d&chunked", size)
	leader, leaderDone := serveGated(h, target, 0, nil, nil)
	awaitFirstByte(t, "the leader", leader)
	other, otherDone := serveGated(h, target, 0, nil, nil)
	release()
	within(t, "the leader", leaderDone)
	within(t, "the other client", otherDone)
	assertLarge(t, "the leader", leader.bodyCheck, http.StatusOK, statusMiss, size)
	if other.n != size || other.mismatch || other.code != http.StatusOK {
		t.Fatalf("the other client got %d with %d bytes (mismatch %v), want the whole %d", other.code, other.n, other.mismatch, size)
	}
	eventually(t, "the copy dropped", func() bool { return len(files(t, dir)) == 0 && h.fillBytes.used.Load() == 0 })
}

// A HEAD that joins a running fill is answered from the announced header at
// once, and a range past what the origin has sent waits for those bytes and
// then reads the origin's own, correctly offset.
func TestAHeadAndAFarRangeJoinARunningFill(t *testing.T) {
	h, o, release, dir := newStallingCache(t, Config{MaxBytes: 64 * mib, MaxObjectBytes: 16 * mib})
	size := 8 * mib
	slow := fmt.Sprintf("http://app.test/slow.bin?size=%d", size)
	leader, leaderDone := serveGated(h, slow, 0, nil, nil)
	awaitFirstByte(t, "the leader", leader)
	eventually(t, "the origin stalled at half", func() bool { return o.stalled.Load() == 1 })

	head := httptest.NewRecorder()
	headDone := make(chan struct{})
	go func() {
		defer close(headDone)
		h.ServeHTTP(head, httptest.NewRequest("HEAD", slow, nil))
	}()
	within(t, "a HEAD during the fill", headDone)
	if head.Code != http.StatusOK || head.Header().Get("Content-Length") != strconv.FormatInt(size, 10) || head.Body.Len() != 0 {
		t.Fatalf("HEAD during the fill = %d, length %q, %d body bytes", head.Code, head.Header().Get("Content-Length"), head.Body.Len())
	}

	from := size - 5000
	far, farDone := serveGated(h, slow, from, map[string]string{"Range": fmt.Sprintf("bytes=%d-%d", from, from+99)}, nil)
	select {
	case <-far.first:
		t.Fatal("a range past what the origin has sent answered before the origin sent it")
	case <-time.After(200 * time.Millisecond):
	}
	release()
	within(t, "the far range", farDone)
	within(t, "the leader", leaderDone)
	assertLarge(t, "the far range", far.bodyCheck, http.StatusPartialContent, statusHit, 100)
	assertLarge(t, "the leader", leader.bodyCheck, http.StatusOK, statusMiss, size)
	eventually(t, "the fill stored", func() bool { return storedFile(h, slow) != "" })
	assertStoredOnly(t, h, dir, size)
}
