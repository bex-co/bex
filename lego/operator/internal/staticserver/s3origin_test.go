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
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	smithy "github.com/aws/smithy-go"
	. "github.com/onsi/gomega"
)

func TestS3OriginCheckVerifiesSignedListAccess(t *testing.T) {
	requests := 0
	origin := newTestS3Origin(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			t.Errorf("S3 check request was not SigV4 signed")
		}
		if r.Method == http.MethodHead && r.URL.Path == "/bex-static/site/rev-1/index.html" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/bex-static" ||
			r.URL.Query().Get("list-type") != "2" || r.URL.Query().Get("max-keys") != "1" {
			t.Errorf("unexpected S3 check request: %s %s", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/xml")
		if _, err := fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Name>bex-static</Name><KeyCount>1</KeyCount><MaxKeys>1</MaxKeys><IsTruncated>false</IsTruncated>
  <Contents><Key>site/rev-1/index.html</Key><Size>5</Size></Contents>
</ListBucketResult>`); err != nil {
			t.Errorf("write S3 list response: %v", err)
		}
	}))
	if err := origin.Check(context.Background()); err != nil {
		t.Fatalf("Check() = %v, want success", err)
	}
	if requests != 2 {
		t.Fatalf("Check() made %d requests, want signed ListObjects + HeadObject", requests)
	}
}

func TestS3OriginCheckFailsClosedWhenObjectReadIsDenied(t *testing.T) {
	origin := newTestS3Origin(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusForbidden)
			if _, err := fmt.Fprint(w, `<Error><Code>AccessDenied</Code><Message>denied</Message></Error>`); err != nil {
				t.Errorf("write S3 denial response: %v", err)
			}
			return
		}
		if _, err := fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Name>bex-static</Name><KeyCount>1</KeyCount><MaxKeys>1</MaxKeys><IsTruncated>false</IsTruncated>
  <Contents><Key>site/rev-1/index.html</Key><Size>5</Size></Contents>
</ListBucketResult>`); err != nil {
			t.Errorf("write S3 list response: %v", err)
		}
	}))
	if err := origin.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "object read access") {
		t.Fatalf("Check() = %v, want actionable GetObject failure", err)
	}
}

func TestS3OriginCheckFailsClosedOnDeniedCredential(t *testing.T) {
	origin := newTestS3Origin(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusForbidden)
		if _, err := fmt.Fprint(w, `<Error><Code>AccessDenied</Code><Message>denied</Message></Error>`); err != nil {
			t.Errorf("write S3 denial response: %v", err)
		}
	}))
	if err := origin.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "verify read access") {
		t.Fatalf("Check() = %v, want actionable access failure", err)
	}
}

func TestIsNotFoundRecognizesKeyTooLong(t *testing.T) {
	// Defense in depth for w6/047: the handler rejects over-long keys up front,
	// but should one ever reach the store, its KeyTooLongError client error means
	// "can never exist" and must map to ErrNotFound (404), not a 502.
	err := fmt.Errorf("get %q: %w", "key", &smithy.GenericAPIError{Code: "KeyTooLongError", Message: "your key is too long"})
	if !isNotFound(err) {
		t.Errorf("isNotFound(KeyTooLongError) = false, want true")
	}
}

// newTestS3Origin is the real S3Origin, signing with test credentials, against
// handler as its S3 endpoint for the bex-static bucket.
func newTestS3Origin(t *testing.T, handler http.Handler) *S3Origin {
	t.Helper()
	return newTestS3OriginServer(t, handler, nil)
}

// newTestS3OriginServer is newTestS3Origin that also reports each connection
// state change of its store to connState, when set.
func newTestS3OriginServer(t *testing.T, handler http.Handler, connState func(net.Conn, http.ConnState)) *S3Origin {
	t.Helper()
	t.Setenv("AWS_ACCESS_KEY_ID", "test-access")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test-secret")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	server := httptest.NewUnstartedServer(handler)
	server.Config.ConnState = connState
	server.Start()
	t.Cleanup(server.Close)
	origin, err := NewS3Origin(context.Background(), server.URL, "us-east-1", "bex-static")
	if err != nil {
		t.Fatal(err)
	}
	return origin
}

// storeObject is one object a heldStore serves: its bytes, the length it
// reports for them (-1 for none: the body is sent chunked), and whether its
// body waits for the store's release once the headers are sent.
type storeObject struct {
	body   []byte
	length int
	held   bool
}

// heldStore is an S3 endpoint serving objects by key. A body shorter than
// the length it reports is cut off there, as a store that drops mid-object.
type heldStore struct {
	objects map[string]storeObject
	release chan struct{}
	// headers counts the responses whose headers were sent.
	headers atomic.Int64

	mu   sync.Mutex
	gets map[string]int
}

func newHeldStore(objects map[string]storeObject) *heldStore {
	return &heldStore{objects: objects, release: make(chan struct{}), gets: map[string]int{}}
}

func (s *heldStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/bex-static/")
	s.mu.Lock()
	s.gets[key]++
	s.mu.Unlock()
	obj, ok := s.objects[key]
	if !ok {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `<Error><Code>NoSuchKey</Code><Message>not found</Message></Error>`)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	if obj.length >= 0 {
		w.Header().Set("Content-Length", strconv.Itoa(obj.length))
	}
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush()
	s.headers.Add(1)
	if obj.held {
		select {
		case <-s.release:
		case <-r.Context().Done():
			return
		}
	}
	_, _ = w.Write(obj.body)
}

func (s *heldStore) getsOf(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gets[key]
}

// newS3Handler serves the test site from store through the real S3Origin, with
// a fetch byte budget of budget bytes and the default slots.
func newS3Handler(t *testing.T, store http.Handler, budget int64) *Handler {
	t.Helper()
	h := New(staticResolver{host: testHost, site: Site{AppID: appID, Revision: rev}}, newTestS3Origin(t, store), 1<<20)
	h.gate = newFetchGate(defaultMaxConcurrentFetches, budget, defaultMaxSiteFetches)
	return h
}

// budgetFree reports whether n bytes of h's fetch budget are free, leaving it
// as it was.
func budgetFree(h *Handler, n int64) bool {
	if !h.gate.bytes.TryAcquire(n) {
		return false
	}
	h.gate.bytes.Release(n)
	return true
}

// w37/m1134: a known length is read into one slice of exactly that size, so a
// miss neither grows and copies its body chunk by chunk nor leaves the cache
// spare capacity to charge (io.ReadAll's floor is 512 bytes).
func TestS3OriginReadsAKnownLengthIntoAnExactSlice(t *testing.T) {
	objects := map[string]storeObject{}
	sizes := []int{0, 100, 1 << 20}
	for _, size := range sizes {
		objects[fmt.Sprintf("site/rev-1/%d.txt", size)] = storeObject{body: bytes.Repeat([]byte("x"), size), length: size}
	}
	origin := newTestS3Origin(t, newHeldStore(objects))
	for _, size := range sizes {
		obj, err := origin.Get(t.Context(), fmt.Sprintf("site/rev-1/%d.txt", size))
		if err != nil {
			t.Fatalf("Get %d bytes: %v", size, err)
		}
		if len(obj.Body) != size || cap(obj.Body) != size || obj.Body == nil || !bytes.Equal(obj.Body, objects[fmt.Sprintf("site/rev-1/%d.txt", size)].body) {
			t.Errorf("Get %d bytes => len %d cap %d (nil %t), want the exact bytes in an exact slice", size, len(obj.Body), cap(obj.Body), obj.Body == nil)
		}
	}
}

func TestDrainHoldsABodyToItsReportedLength(t *testing.T) {
	length := func(n int64) *int64 { return &n }
	read := func(body []byte, size *int64) ([]byte, bool, error) {
		rc := &closeRecorder{Reader: bytes.NewReader(body)}
		got, err := drain(rc, size)
		return got, rc.closed, err
	}
	for _, size := range []*int64{nil, length(-1), length(100)} {
		got, closed, err := read(bytes.Repeat([]byte("y"), 100), size)
		if err != nil || len(got) != 100 || !closed {
			t.Errorf("drain(100 bytes, %v) = %d bytes, %v, closed %t", size, len(got), err, closed)
		}
	}
	if _, closed, err := read(bytes.Repeat([]byte("y"), 50), length(100)); !errors.Is(err, io.ErrUnexpectedEOF) || !closed {
		t.Errorf("a body short of its length => %v (closed %t), want io.ErrUnexpectedEOF", err, closed)
	}
	if _, closed, err := read(bytes.Repeat([]byte("y"), 101), length(100)); !errors.Is(err, errBodyPastLength) || !closed {
		t.Errorf("a body past its length => %v (closed %t), want errBodyPastLength", err, closed)
	}
	if _, _, err := read(nil, length(maxOriginObjectBytes+1)); !errors.Is(err, errUnboundedBody) {
		t.Errorf("a length past the bound => %v, want errUnboundedBody", err)
	}
	if _, _, err := read(make([]byte, maxOriginObjectBytes+1), nil); !errors.Is(err, errUnboundedBody) {
		t.Errorf("an unknown length past the bound => %v, want errUnboundedBody", err)
	}
}

type closeRecorder struct {
	io.Reader
	closed bool
}

func (c *closeRecorder) Close() error { c.closed = true; return nil }

// w37/m1134: the SDK's client kept 10 idle connections per host, so each burst
// past 10 concurrent fetches handshook again for every connection over 10.
func TestS3OriginKeepsAConnectionForEachConcurrentFetch(t *testing.T) {
	const burst = 32
	var dialed atomic.Int64
	arrivals := newBarrier(burst)
	origin := newTestS3OriginServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Hold the burst until all of it is in flight, so each request needs
		// a connection of its own.
		select {
		case <-arrivals.arrive():
		case <-time.After(10 * time.Second):
			t.Error("the burst never arrived whole")
		}
		w.Header().Set("Content-Length", "2")
		_, _ = w.Write([]byte("ok"))
	}), func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			dialed.Add(1)
		}
	})
	fetchBurst := func() {
		var done sync.WaitGroup
		for i := range burst {
			done.Go(func() {
				if obj, err := origin.Get(t.Context(), fmt.Sprintf("site/rev-1/%d.css", i)); err != nil || string(obj.Body) != "ok" {
					t.Errorf("Get = %q, %v", obj.Body, err)
				}
			})
		}
		done.Wait()
	}
	fetchBurst()
	if n := dialed.Load(); n != burst {
		t.Fatalf("the first burst opened %d connections, want %d", n, burst)
	}
	// Let each connection's reader hand it back to the pool.
	time.Sleep(100 * time.Millisecond)
	fetchBurst()
	if n := dialed.Load(); n != burst {
		t.Errorf("the second burst opened %d new connections, want every one of the first burst's reused", n-burst)
	}
}

// barrier releases its arrivals n at a time.
type barrier struct {
	mu      sync.Mutex
	n, seen int
	open    chan struct{}
}

func newBarrier(n int) *barrier { return &barrier{n: n, open: make(chan struct{})} }

// arrive counts one arrival and returns the channel its group is released on.
func (b *barrier) arrive() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	open := b.open
	if b.seen++; b.seen == b.n {
		close(open)
		b.seen, b.open = 0, make(chan struct{})
	}
	return open
}

// w37/m1134: a fetch slot no longer reserves maxOriginObjectBytes up front.
// Each fetch reserves the length the store reports for its body before
// reading a byte, so the budget bounds what the bodies being read buffer, and
// a body with no room is not read: 503 + Retry-After, never cached as a miss.
func TestABodyIsReservedAtTheLengthTheStoreReports(t *testing.T) {
	const size, files, fit = 1 << 20, 6, 3
	objects := map[string]storeObject{}
	for i := range files {
		objects[key(fmt.Sprintf("hold%d.txt", i))] = storeObject{body: bytes.Repeat([]byte("a"), size), length: size, held: true}
	}
	store := newHeldStore(objects)
	h := newS3Handler(t, store, fit*size)

	type answer struct {
		path string
		rec  *httptest.ResponseRecorder
	}
	answers := make(chan answer, files)
	for i := range files {
		go func() {
			p := fmt.Sprintf("/hold%d.txt", i)
			answers <- answer{p, do(h, http.MethodGet, p)}
		}()
	}
	// The bodies that fit wait for the store; the rest are refused at once.
	shed := make([]string, 0, files-fit)
	for range files - fit {
		a := <-answers
		if a.rec.Code != http.StatusServiceUnavailable || a.rec.Header().Get("Retry-After") != "1" {
			t.Fatalf("GET %s past the budget => %d Retry-After %q, want 503 and 1", a.path, a.rec.Code, a.rec.Header().Get("Retry-After"))
		}
		shed = append(shed, a.path)
	}
	select {
	case a := <-answers:
		t.Fatalf("GET %s answered %d while its body was held", a.path, a.rec.Code)
	case <-time.After(50 * time.Millisecond):
	}
	if budgetFree(h, 1) {
		t.Fatalf("%d bodies of %d bytes being read leave the %d-byte budget free", fit, size, fit*size)
	}
	close(store.release)
	for range fit {
		if a := <-answers; a.rec.Code != http.StatusOK || a.rec.Body.Len() != size {
			t.Fatalf("GET %s => %d with %d bytes, want 200 and the file", a.path, a.rec.Code, a.rec.Body.Len())
		}
	}
	if !budgetFree(h, fit*size) {
		t.Fatal("the bodies read kept their reservation")
	}
	for _, p := range shed {
		if rec := do(h, http.MethodGet, p); rec.Code != http.StatusOK || store.getsOf(key(strings.TrimPrefix(p, "/"))) != 2 {
			t.Fatalf("GET %s after its shed => %d after %d store reads, want 200 from a second read", p, rec.Code, store.getsOf(key(strings.TrimPrefix(p, "/"))))
		}
	}
}

// A body the store sends with no length may be as large as the bound, so it
// reserves the bound, and a reported length beside it reserves only itself.
func TestABodyOfUnknownLengthIsReservedAtTheBound(t *testing.T) {
	const small = 1 << 20
	store := newHeldStore(map[string]storeObject{
		key("chunked0.txt"): {body: []byte("sent chunked"), length: -1, held: true},
		key("chunked1.txt"): {body: []byte("sent chunked"), length: -1, held: true},
		key("small.txt"):    {body: bytes.Repeat([]byte("b"), small), length: small, held: true},
	})
	h := newS3Handler(t, store, maxOriginObjectBytes+small)

	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- do(h, http.MethodGet, "/chunked0.txt") }()
	NewWithT(t).Eventually(func() bool { return budgetFree(h, small+1) }, 5*time.Second, time.Millisecond).Should(BeFalse(), "the chunked body reserved the bound")

	if rec := do(h, http.MethodGet, "/chunked1.txt"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("a second chunked body => %d, want 503", rec.Code)
	}
	second := make(chan *httptest.ResponseRecorder, 1)
	go func() { second <- do(h, http.MethodGet, "/small.txt") }()
	NewWithT(t).Eventually(func() bool { return budgetFree(h, 1) }, 5*time.Second, time.Millisecond).Should(BeFalse(), "the known length took the room left")

	close(store.release)
	if rec := <-first; rec.Code != http.StatusOK || rec.Body.String() != "sent chunked" {
		t.Fatalf("the chunked body => %d %q", rec.Code, rec.Body)
	}
	if rec := <-second; rec.Code != http.StatusOK || rec.Body.Len() != small {
		t.Fatalf("the known length => %d with %d bytes", rec.Code, rec.Body.Len())
	}
	if !budgetFree(h, maxOriginObjectBytes+small) {
		t.Fatal("a reservation was kept")
	}
}

// Files at the bound, together: the budget admits as many as it holds and sheds
// the rest before reading them, and a store that then drops the bodies it
// announced leaves nothing reserved and nothing cached.
func TestABurstAtTheBoundIsShedPastTheBudget(t *testing.T) {
	const files, fit = 4, 2
	objects := map[string]storeObject{}
	for i := range files {
		// Announced at the bound, never sent: the store drops each.
		objects[key(fmt.Sprintf("huge%d.bin", i))] = storeObject{length: maxOriginObjectBytes, held: true}
	}
	store := newHeldStore(objects)
	h := newS3Handler(t, store, fit*maxOriginObjectBytes)

	codes := make(chan int, files)
	for i := range files {
		go func() { codes <- do(h, http.MethodGet, fmt.Sprintf("/huge%d.bin", i)).Code }()
	}
	for range files - fit {
		if code := <-codes; code != http.StatusServiceUnavailable {
			t.Fatalf("a file past the budget => %d, want 503", code)
		}
	}
	if budgetFree(h, 1) {
		t.Fatal("the files being read do not hold the budget")
	}
	close(store.release)
	for range fit {
		if code := <-codes; code != http.StatusBadGateway {
			t.Fatalf("a body the store dropped => %d, want 502", code)
		}
	}
	if !budgetFree(h, fit*maxOriginObjectBytes) {
		t.Fatal("a dropped body kept its reservation")
	}
	if rec := do(h, http.MethodGet, "/huge0.bin"); rec.Code != http.StatusBadGateway || store.getsOf(key("huge0.bin")) != 2 {
		t.Fatalf("asked again => %d after %d store reads, want the store asked again", rec.Code, store.getsOf(key("huge0.bin")))
	}
}

// A store that sends less than the length it reported is an origin error, and
// the short body is neither served nor cached.
func TestABodyShortOfItsLengthIsAnOriginError(t *testing.T) {
	store := newHeldStore(map[string]storeObject{key("short.txt"): {body: bytes.Repeat([]byte("c"), 1000), length: 2000}})
	h := newS3Handler(t, store, defaultMaxInflightBytes)
	for read := 1; read <= 2; read++ {
		if rec := do(h, http.MethodGet, "/short.txt"); rec.Code != http.StatusBadGateway || store.getsOf(key("short.txt")) != read {
			t.Fatalf("GET %d of a short body => %d after %d store reads", read, rec.Code, store.getsOf(key("short.txt")))
		}
	}
	if !budgetFree(h, defaultMaxInflightBytes) {
		t.Fatal("a short body kept its reservation")
	}
}
