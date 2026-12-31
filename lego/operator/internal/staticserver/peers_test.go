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
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// peerSite is the site a test pool serves.
var peerSite = Site{AppID: appID, Revision: rev, Incarnation: "uid-1", PlatformHost: true}

// replica is one static-server of a test pool, on its own listener.
type replica struct {
	h       *Handler
	m       *Metrics
	addr    string
	srv     *httptest.Server
	handler http.Handler
}

// newPool starts two replicas of site over one store, each routing among
// both. wrap, when set, wraps a replica's handler, to watch what it is sent.
func newPool(t *testing.T, site Site, origin Origin, wrap func(i int, next http.Handler) http.Handler) []*replica {
	t.Helper()
	const n = 2
	lns := make([]net.Listener, n)
	addrs := make([]string, n)
	for i := range lns {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		lns[i], addrs[i] = ln, ln.Addr().String()
	}
	pool := make([]*replica, n)
	for i, ln := range lns {
		h := New(staticResolver{host: testHost, site: site}, origin, 64<<20)
		h.external = newExternalProxy(func(net.IP) bool { return false }) // the test dials loopback
		p := newPeers(addrs[i], "peers", "0")
		p.setMembers(addrs)
		m := NewMetrics()
		h.UsePeers(p).Instrument(m)
		rep := &replica{h: h, m: m, addr: addrs[i], handler: h}
		if wrap != nil {
			rep.handler = wrap(i, h)
		}
		rep.srv = httptest.NewUnstartedServer(rep.handler)
		_ = rep.srv.Listener.Close()
		rep.srv.Listener = ln
		rep.srv.Start()
		t.Cleanup(rep.srv.Close)
		pool[i] = rep
	}
	return pool
}

// pathOwnedBy is a path under prefix that replica i owns.
func pathOwnedBy(t *testing.T, pool []*replica, site Site, i int, prefix, ext string) string {
	t.Helper()
	return ownedBy(t, pool[0].h.peers, site, pool[i].addr, func(n int) string { return fmt.Sprintf("%s%d%s", prefix, n, ext) })
}

// rawClient sends requests as written: no Accept-Encoding of its own, no
// decoding.
var rawClient = &http.Client{Transport: &http.Transport{DisableCompression: true}}

func getVia(t *testing.T, r *replica, path string, header http.Header) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, r.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = testHost
	maps.Copy(req.Header, header)
	res, err := rawClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, body
}

func forwards(m *Metrics, r peerResult) float64 {
	return testutil.ToFloat64(m.peerForwards.WithLabelValues(string(r)))
}

func answered(m *Metrics) float64 {
	var n float64
	for _, v := range requestCounts(m) {
		n += v
	}
	return n
}

// routedSelf is the address of a handler newRoutedHandler builds: nothing
// listens there, so only its peers answer what it forwards.
const routedSelf = "127.0.0.1:1"

// newRoutedHandler serves site over origin, routing among itself and members.
func newRoutedHandler(site Site, origin Origin, members ...string) (*Handler, *Peers) {
	h := New(staticResolver{host: testHost, site: site}, origin, 1<<20)
	p := newPeers(routedSelf, "peers", "0")
	p.setMembers(members)
	h.UsePeers(p)
	return h, p
}

// ownedBy is a path from candidates, numbered from 0, that owner owns on site.
func ownedBy(t *testing.T, p *Peers, site Site, owner string, candidate func(n int) string) string {
	t.Helper()
	for n := range 1000 {
		if path := candidate(n); p.owner(site.cacheKey(path)) == owner {
			return path
		}
	}
	t.Fatalf("no path owned by %s", owner)
	return ""
}

// Requests for a path alternate over two replicas in every coding, and the
// store is asked for it once: whichever replica a request reaches, the one
// that owns the path answers it, with exactly the headers it sends a visitor
// directly, one CF-Cache-Status among them.
func TestAPoolFetchesEachPathOnce(t *testing.T) {
	origin := newFakeOrigin(map[string]Object{})
	paths := make([]string, 0, 24)
	for i := range 24 {
		p := fmt.Sprintf("/assets/f%d.css", i)
		if i%3 == 0 {
			p = fmt.Sprintf("/img/f%d.png", i)
		}
		paths = append(paths, p)
		origin.objs[key(strings.TrimPrefix(p, "/"))] = Object{Body: repeated(fmt.Sprintf("/* file %d */\n", i)), ContentType: contentType(p, "")}
	}
	pool := newPool(t, peerSite, origin, nil)
	codings := []http.Header{{}, {"Accept-Encoding": {"br"}}, {"Accept-Encoding": {"gzip"}}, {"Range": {"bytes=0-9"}}}
	for _, p := range paths {
		want := origin.objs[key(strings.TrimPrefix(p, "/"))].Body
		for i := range 8 {
			header := codings[i/2%len(codings)]
			res, body := getVia(t, pool[i%2], p, header)
			status := res.Header.Values("Cf-Cache-Status")
			wantStatus := "HIT"
			if i == 0 {
				wantStatus = "MISS"
			}
			if len(status) != 1 || status[0] != wantStatus {
				t.Fatalf("GET %s %v via replica %d: CF-Cache-Status %q, want one %s", p, header, i%2, status, wantStatus)
			}
			if header.Get("Range") == "" {
				if got := decodeHTTPBody(t, res.Header.Get("Content-Encoding"), body); !bytes.Equal(got, want) {
					t.Fatalf("GET %s %v via replica %d: %d bytes, want the file's %d", p, header, i%2, len(got), len(want))
				}
			} else if ranged, whole := res.StatusCode == http.StatusPartialContent && bytes.Equal(body, want[:10]),
				res.StatusCode == http.StatusOK && bytes.Equal(body, want); !ranged && !whole { // a compressible file's identity body takes no range
				t.Fatalf("GET %s %v via replica %d = %d with %d bytes", p, header, i%2, res.StatusCode, len(body))
			}
			// The other replica answers the same request with the same
			// headers, whichever of the two owns the path.
			if i%2 == 1 {
				direct, _ := getVia(t, pool[0], p, header)
				res.Header.Del("Date")
				direct.Header.Del("Date")
				if fmt.Sprint(res.Header) != fmt.Sprint(direct.Header) {
					t.Fatalf("GET %s %v: replica 1 answered %v, replica 0 %v", p, header, res.Header, direct.Header)
				}
			}
		}
		if n := origin.gets[key(strings.TrimPrefix(p, "/"))]; n != 1 {
			t.Fatalf("%s fetched %d times across the pool, want once", p, n)
		}
	}
	for i, r := range pool {
		if forwards(r.m, peerForwarded) == 0 || answered(r.m) == 0 {
			t.Errorf("replica %d forwarded %v and answered %v requests, want both to own some paths", i, forwards(r.m, peerForwarded), answered(r.m))
		}
		if fb := forwards(r.m, peerFallback); fb != 0 {
			t.Errorf("replica %d fell back %v times", i, fb)
		}
	}
}

func decodeHTTPBody(t *testing.T, coding string, body []byte) []byte {
	t.Helper()
	if coding == "" {
		return body
	}
	return decodeBody(t, coding, body)
}

// A request carrying the hop marker is served where it arrives only when a
// peer sent it. From anyone else the marker is dropped and the request is
// routed like any other.
func TestAHopMarkerIsHonoredFromAPeerOnly(t *testing.T) {
	origin := newFakeOrigin(map[string]Object{})
	pool := newPool(t, peerSite, origin, nil)
	p := pathOwnedBy(t, pool, peerSite, 1, "/page", ".html")
	origin.objs[key(strings.TrimPrefix(p, "/"))] = Object{Body: []byte("page"), ContentType: "text/html"}
	serveVia := func(remote string, hop bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "http://"+testHost+p, nil)
		req.RemoteAddr = remote
		if hop {
			req.Header.Set(peerHopHeader, "1")
		}
		rec := httptest.NewRecorder()
		pool[0].h.ServeHTTP(rec, req)
		return rec
	}
	if rec := serveVia("203.0.113.7:4444", true); rec.Code != http.StatusOK || rec.Body.String() != "page" {
		t.Fatalf("a visitor's forged marker = %d %q", rec.Code, rec.Body)
	}
	if forwards(pool[0].m, peerForwarded) != 1 || answered(pool[0].m) != 0 || answered(pool[1].m) != 1 {
		t.Fatalf("a forged marker: replica 0 forwarded %v and answered %v, the owner answered %v; want it routed to the owner",
			forwards(pool[0].m, peerForwarded), answered(pool[0].m), answered(pool[1].m))
	}
	if rec := serveVia("127.0.0.1:5555", true); rec.Code != http.StatusOK || rec.Body.String() != "page" {
		t.Fatalf("a peer's forward = %d %q", rec.Code, rec.Body)
	}
	if forwards(pool[0].m, peerForwarded) != 1 || answered(pool[0].m) != 1 {
		t.Fatalf("a peer's forward was forwarded again (%v forwards), want it served where it arrived", forwards(pool[0].m, peerForwarded))
	}
	serveVia("127.0.0.1:5555", false)
	if forwards(pool[0].m, peerForwarded) != 2 {
		t.Fatal("a peer's own request without the marker was not routed")
	}
}

// The owner reads a forwarded request as the edge sent it: its host, the
// visitor's forwarding headers and address, and no body; an external rewrite
// it proxies carries the visitor's scheme and never the pool's marker; and
// the answer streams back as it is written.
func TestAForwardKeepsTheVisitorsRequest(t *testing.T) {
	events := make(chan struct{})
	var upstreamGot atomic.Pointer[http.Header]
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Clone()
		upstreamGot.Store(&h)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: 1\n\n")
		_ = http.NewResponseController(w).Flush()
		<-events // the visitor has read the first event
		_, _ = io.WriteString(w, "data: 2\n\n")
	}))
	defer upstream.Close()
	var once sync.Once
	release := func() { once.Do(func() { close(events) }) }
	defer release()
	site := peerSite
	site.Routes = []StaticRoute{{Type: "rewrite", Source: "/api/*", Destination: upstream.URL + "/:splat"}}
	origin := newFakeOrigin(map[string]Object{})
	var ownerGot atomic.Pointer[http.Request]
	pool := newPool(t, site, origin, func(i int, next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if i == 1 {
				ownerGot.Store(r.Clone(context.Background()))
			}
			next.ServeHTTP(w, r)
		})
	})
	p := pathOwnedBy(t, pool, site, 1, "/f", ".txt")
	origin.objs[key(strings.TrimPrefix(p, "/"))] = Object{Body: []byte("text"), ContentType: "text/plain"}

	req, _ := http.NewRequest(http.MethodGet, pool[0].srv.URL+p, strings.NewReader("ignored"))
	req.Host = testHost
	req.Header = http.Header{
		"X-Forwarded-Proto":    {"https"},
		"X-Forwarded-For":      {"198.51.100.1"},
		"X-Forwarded-Host":     {testHost},
		"Forwarded":            {"for=198.51.100.1"},
		trueClientIPHeader:     {"198.51.100.1"},
		noAcceptEncodingHeader: {"1"},
		"Accept-Encoding":      {"gzip"},
	}
	res, err := rawClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	got := ownerGot.Load()
	if got == nil {
		t.Fatal("the owner was not sent the request")
	}
	for name, want := range map[string]string{
		"X-Forwarded-Proto": "https", "X-Forwarded-For": "198.51.100.1", "X-Forwarded-Host": testHost,
		"Forwarded": "for=198.51.100.1", trueClientIPHeader: "198.51.100.1", noAcceptEncodingHeader: "1", "Accept-Encoding": "gzip", peerHopHeader: "1",
	} {
		if v := got.Header.Values(name); len(v) != 1 || v[0] != want {
			t.Errorf("the owner got %s %q, want %q", name, v, want)
		}
	}
	if got.Host != testHost || got.ContentLength != 0 {
		t.Errorf("the owner got Host %q and a %d-byte body, want %q and none", got.Host, got.ContentLength, testHost)
	}

	// No True-Client-IP: the owner charges the visitor's address.
	getVia(t, pool[0], p, http.Header{})
	if v := ownerGot.Load().Header.Get(trueClientIPHeader); v != "127.0.0.1" {
		t.Errorf("the owner got True-Client-IP %q, want the visitor's address", v)
	}

	api := pathOwnedBy(t, pool, site, 1, "/api/stream", "")
	req, _ = http.NewRequest(http.MethodGet, pool[0].srv.URL+api, nil)
	req.Host = testHost
	req.Header.Set("X-Forwarded-Proto", "https")
	res, err = rawClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	first := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(res.Body).ReadString('\n')
		first <- line
	}()
	select {
	case line := <-first:
		if line != "data: 1\n" {
			t.Fatalf("first event %q", line)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the forwarded event stream was buffered")
	}
	release()
	if h := upstreamGot.Load(); h == nil || h.Get(peerHopHeader) != "" || h.Get("X-Forwarded-Proto") != "https" {
		t.Fatalf("the rewrite destination got %v, want X-Forwarded-Proto https and no hop marker", h)
	}
}

// A forward the owner streams for longer than the server's WriteTimeout runs
// to its end: each write extends the deadline, by streamWriteTimeout.
func TestAForwardExtendsTheWriteDeadline(t *testing.T) {
	defer func(d time.Duration) { streamWriteTimeout = d }(streamWriteTimeout)
	streamWriteTimeout = 400 * time.Millisecond // above each 150 ms gap, below the whole
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for i := range 5 {
			_, _ = fmt.Fprintf(w, "chunk %d\n", i)
			_ = http.NewResponseController(w).Flush()
			time.Sleep(150 * time.Millisecond)
		}
	}))
	defer slow.Close()
	h, p := newRoutedHandler(peerSite, newFakeOrigin(nil), slow.Listener.Addr().String())
	path := ownedBy(t, p, peerSite, slow.Listener.Addr().String(), func(n int) string { return fmt.Sprintf("/big%d.bin", n) })
	srv := httptest.NewUnstartedServer(h)
	srv.Config.WriteTimeout = 300 * time.Millisecond
	srv.Start()
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	req.Host = testHost
	res, err := rawClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil || strings.Count(string(body), "chunk") != 5 {
		t.Fatalf("a 750 ms forward under a 300 ms WriteTimeout read %q, %v; want all five chunks", body, err)
	}
}

// An owner that cannot be reached costs no visitor an error: the replica
// serves the request itself, and passes over that owner until it is looked
// up again.
func TestAnUnreachableOwnerIsServedHere(t *testing.T) {
	dead, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadAddr := dead.Addr().String()
	_ = dead.Close()
	origin := newFakeOrigin(map[string]Object{})
	h, p := newRoutedHandler(peerSite, origin, deadAddr)
	m := NewMetrics()
	h.Instrument(m)
	owned := make([]string, 0, 2)
	for _, prefix := range []string{"/p", "/q"} {
		path := ownedBy(t, p, peerSite, deadAddr, func(n int) string { return fmt.Sprintf("%s%d.html", prefix, n) })
		owned = append(owned, path)
		origin.objs[key(strings.TrimPrefix(path, "/"))] = Object{Body: []byte(path), ContentType: "text/html"}
	}
	for i, path := range owned {
		rec := doWith(h, http.MethodGet, path, nil)
		if rec.Code != http.StatusOK || rec.Body.String() != path {
			t.Fatalf("GET %s with its owner down = %d %q, want it served here", path, rec.Code, rec.Body)
		}
		if got := forwards(m, peerFallback); got != 1 {
			t.Fatalf("after %d requests %v fell back, want only the first: the owner is passed over once it failed", i+1, got)
		}
	}
	select {
	case <-p.refreshNow:
	default:
		t.Fatal("a failed forward did not ask for a fresh lookup of the peers")
	}
}

// Only a request for a live site's own content is routed: an unknown host, a
// suspended site, another method, git metadata and a path Render answers with
// its empty 200 are answered where they arrive.
func TestWhatIsNotForwarded(t *testing.T) {
	var reached atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	defer trap.Close()
	for _, tc := range []struct {
		name, method, host, path string
		site                     Site
		want                     int
	}{
		{"unknown host", http.MethodGet, "other.onbex.co", "/x", peerSite, http.StatusNotFound},
		{"suspended", http.MethodGet, testHost, "/x", func() Site { s := peerSite; s.Unavailable = true; return s }(), http.StatusServiceUnavailable},
		{"POST", http.MethodPost, testHost, "/x", peerSite, http.StatusOK},
		{"git metadata", http.MethodGet, testHost, "/.git/config", peerSite, http.StatusNotFound},
		{"not UTF-8", http.MethodGet, testHost, "/%ff", peerSite, http.StatusOK},
		{"a key of 950 bytes", http.MethodGet, testHost, "/" + repeatX(renderEmptyMissKeyBytes), peerSite, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, p := newRoutedHandler(tc.site, newFakeOrigin(nil), trap.Listener.Addr().String())
			p.markDown(routedSelf) // every path is the trap's
			req := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want || reached.Load() != 0 {
				t.Fatalf("%s %s%s = %d with %d forwards, want %d answered here", tc.method, tc.host, tc.path, rec.Code, reached.Load(), tc.want)
			}
		})
	}
	h, p := newRoutedHandler(peerSite, newFakeOrigin(nil), trap.Listener.Addr().String())
	p.markDown(routedSelf)
	do(h, http.MethodGet, "/x")
	if reached.Load() != 1 {
		t.Fatal("the control request for the trap's path was not forwarded")
	}
}

// Rendezvous ownership: every replica with the same view names the same
// owner, the paths split evenly, and a replica joining takes paths only for
// itself, moving none between the others.
func TestRendezvousOwnership(t *testing.T) {
	two := []string{"10.0.0.1:8080", "10.0.0.2:8080"}
	a, b := newPeers(two[0], "peers", "8080"), newPeers(two[1], "peers", "8080")
	a.setMembers(two)
	b.setMembers(two)
	three := append([]string{"10.0.0.3:8080"}, two...)
	c := newPeers(three[0], "peers", "8080")
	c.setMembers(three)
	owned := map[string]int{}
	for i := range 10000 {
		k := fmt.Sprintf("uid\x00rev-1\x00/assets/%d.js", i)
		before := a.owner(k)
		if b.owner(k) != before {
			t.Fatalf("replicas with one view disagree on %q", k)
		}
		owned[before]++
		if after := c.owner(k); after != before && after != three[0] {
			t.Fatalf("a third replica moved %q from %s to %s", k, before, after)
		}
	}
	if n := owned[two[0]]; n < 4500 || n > 5500 {
		t.Fatalf("two replicas own %v of 10000 paths, want about half each", owned)
	}
	ownedOfThree := map[string]int{}
	for i := range 10000 {
		ownedOfThree[c.owner(fmt.Sprintf("uid\x00rev-1\x00/assets/%d.js", i))]++
	}
	for _, addr := range three {
		if n := ownedOfThree[addr]; n < 2900 || n > 3800 {
			t.Fatalf("three replicas own %v of 10000 paths, want about a third each", ownedOfThree)
		}
	}
}

// The peers are the Service's addresses and this replica: a failed lookup
// keeps the last ones, and only a peer's address is trusted with the marker.
func TestPeersFollowTheirService(t *testing.T) {
	var calls atomic.Int32
	answers := make(chan []string, 4)
	answers <- []string{"10.0.0.2", "10.0.0.1", "not-an-ip", "::ffff:10.0.0.3"}
	p, err := NewPeers("peers.bex-system.svc:8080", "10.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	p.lookup = func(context.Context, string) ([]string, error) {
		calls.Add(1)
		select {
		case hosts := <-answers:
			return hosts, nil
		default:
			return nil, errors.New("no such host")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p.Start(ctx)
	members := func() string { return strings.Join(p.members.Load().addrs, " ") }
	if got := members(); got != "10.0.0.1:8080 10.0.0.2:8080 10.0.0.3:8080" {
		t.Fatalf("members %q", got)
	}
	for remote, want := range map[string]bool{"10.0.0.2:5000": true, "[::ffff:10.0.0.3]:1": true, "10.0.0.1:5000": false, "10.0.0.9:5000": false} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		if got := p.fromPeer(req); got != want {
			t.Errorf("a request from %s from a peer: %t, want %t", remote, got, want)
		}
	}
	p.markDown("10.0.0.2:8080")
	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if calls.Load() < 2 {
		t.Fatal("a peer marked down did not prompt a fresh lookup")
	}
	if got := members(); got != "10.0.0.1:8080 10.0.0.2:8080 10.0.0.3:8080" {
		t.Fatalf("a failed lookup changed the members to %q", got)
	}
	for i := range 200 {
		if p.owner(fmt.Sprintf("k%d", i)) == "10.0.0.2:8080" {
			t.Fatal("a peer marked down still owns paths")
		}
	}
	if _, err := NewPeers("no-port", "10.0.0.1"); err == nil {
		t.Error("a peers Service without a port was accepted")
	}
	if _, err := NewPeers("peers:8080", ""); err == nil {
		t.Error("peer routing without this replica's IP was accepted")
	}
}

// Without peers a handler serves every request itself, and still drops a
// visitor's marker.
func TestAHandlerWithoutPeersDropsTheMarker(t *testing.T) {
	var got sync.Map
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got.Store("hop", r.Header.Get(peerHopHeader))
	}))
	defer upstream.Close()
	site := Site{Routes: []StaticRoute{{Type: "rewrite", Source: "/api/*", Destination: upstream.URL + "/:splat"}}}
	h, _ := newTestHandler(t, site, nil)
	h.external = newExternalProxy(func(net.IP) bool { return false })
	doWith(h, http.MethodGet, "/api/x", http.Header{peerHopHeader: {"1"}})
	if v, ok := got.Load("hop"); !ok || v != "" {
		t.Fatalf("the rewrite destination got the hop marker %q", v)
	}
}
