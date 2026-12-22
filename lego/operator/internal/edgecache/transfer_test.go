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
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
)

// w9/m850. A tier's keys move between replicas when one leaves or joins, and
// both moves are warm: a leaving replica hands its keys to the peers that own
// them once it is gone, and an owner that misses a key reads a peer's copy
// before the app. Neither move ever carries a page filled before a purge the
// receiver has taken.

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func newDiskTier(t *testing.T, app http.Handler) (a, b *replica) {
	return newTierWithConfig(t, app, func() Config {
		return Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, Dir: t.TempDir()}
	})
}

// keysOwnedBy is n paths whose resources rep owns while both replicas serve.
func keysOwnedBy(t *testing.T, rep, other *replica, n int) []string {
	t.Helper()
	var paths []string
	for len(paths) < n {
		paths = append(paths, ownedBy(t, rep, other, ".css", paths...))
	}
	return paths
}

// leaves takes rep out of the tier as its peers see it: the survivor's peer
// set no longer names it, and rep's own view keeps the survivor only.
func leaves(rep, survivor *replica) {
	survivor.h.SetPeers(survivor.addr, []string{survivor.addr})
	rep.h.SetPeers(rep.addr, []string{rep.addr, survivor.addr})
}

func TestALeavingReplicaHandsItsKeysToTheSurvivor(t *testing.T) {
	app := &recorder{}
	a, b := newDiskTier(t, app)
	paths := keysOwnedBy(t, a, b, 5)
	for _, path := range paths {
		b.do(t, path, nil) // forwarded to a, the owner, which fills
	}
	if ownerStored(a.h, len(paths)) != len(paths) || storedCount(b.h) != 0 {
		t.Fatalf("stored %d on the owner and %d on the other, want every key on its owner", storedCount(a.h), storedCount(b.h))
	}
	filled := app.hits.Load()

	taken, missed := a.h.Handoff(t.Context())
	if taken != len(paths) || missed != 0 {
		t.Fatalf("handed off %d, missed %d; want all %d taken", taken, missed, len(paths))
	}
	leaves(a, b)
	a.srv.Close()
	for _, path := range paths {
		resp, body := b.do(t, path, nil)
		if resp.Header.Get(StatusHeader) != statusHit || body != "body:"+path || resp.Header.Get("Age") == "" {
			t.Fatalf("after the owner left %s = %s %q, want the handed-off page as a HIT", path, resp.Header.Get(StatusHeader), body)
		}
	}
	if got := app.hits.Load(); got != filled {
		t.Fatalf("app requests after the owner left = %d, want none", got-filled)
	}
}

// A replica that joins the tier, or replaces one that left, takes over the
// keys it wins from the peer that holds them, without a request to the app.
func TestAJoiningReplicaTakesOverItsKeysFromAPeersCopy(t *testing.T) {
	app := &recorder{}
	a, b := newDiskTier(t, app)
	// b serves alone and fills everything, as the survivor of a lost replica.
	b.h.SetPeers(b.addr, []string{b.addr})
	a.h.SetPeers(a.addr, []string{a.addr})
	b.h.SetPeers(b.addr, []string{b.addr})
	both := []string{a.addr, b.addr}
	var paths []string
	for i := 0; len(paths) < 5; i++ {
		path := fmt.Sprintf("/j%d.css", i)
		if cachepolicy.Rendezvous(resourceKey(request("GET", path)), both) == a.addr {
			paths = append(paths, path)
		}
	}
	for _, path := range paths {
		b.do(t, path, nil)
	}
	if ownerStored(b.h, len(paths)) != len(paths) {
		t.Fatalf("stored %d of %d keys on the surviving replica", storedCount(b.h), len(paths))
	}
	filled := app.hits.Load()

	a.h.SetPeers(a.addr, both)
	b.h.SetPeers(b.addr, both)
	for _, path := range paths {
		for _, rep := range []*replica{a, b} {
			resp, body := rep.do(t, path, map[string]string{"Range": "bytes=0-3"})
			if resp.Header.Get(StatusHeader) != statusHit || resp.StatusCode != http.StatusPartialContent || body != "body" {
				t.Fatalf("%s through %s after a joined = %d %s %q, want the peer's copy as a ranged HIT",
					path, rep.addr, resp.StatusCode, resp.Header.Get(StatusHeader), body)
			}
		}
	}
	if got := app.hits.Load(); got != filled {
		t.Fatalf("app requests after a joined = %d, want none", got-filled)
	}
	if storedCount(a.h) != len(paths) {
		t.Fatalf("the joining owner stored %d of its %d keys", storedCount(a.h), len(paths))
	}
}

// Keys move only when the tier's membership does, so an owner asks its peers
// only within readThroughWindow of the last change. In a settled tier a miss,
// a page that is never stored included, goes straight to the app.
func TestAnOwnerAsksItsPeersOnlyWhileItsKeysAreMoving(t *testing.T) {
	var clock atomic.Int64 // the replicas read it while serving
	clock.Store(time.Now().UnixNano())
	now := func() time.Time { return time.Unix(0, clock.Load()) }
	app := &recorder{}
	a, b := newTierWithConfig(t, app, func() Config {
		return Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, Dir: t.TempDir(), Now: now}
	})
	moving := ownedBy(t, a, b, ".css")
	a.do(t, moving, nil)
	if b.served.Load() != 1 {
		t.Fatalf("the owner's miss right after the tier formed asked %d peers, want 1", b.served.Load())
	}
	clock.Add(int64(readThroughWindow))
	settled := ownedBy(t, a, b, ".css", moving)
	a.do(t, settled, nil)
	if b.served.Load() != 1 {
		t.Fatalf("the owner's miss in a settled tier asked a peer (%d requests)", b.served.Load()-1)
	}
	// Resolving the same peers again is no change; a new address is.
	a.h.SetPeers(a.addr, []string{a.addr, b.addr})
	a.do(t, ownedBy(t, a, b, ".css", moving, settled), nil)
	if b.served.Load() != 1 {
		t.Fatal("re-resolving the same peers reopened the window")
	}
	a.h.SetPeers(a.addr, []string{a.addr, b.addr, "127.0.0.1:1"})
	before := b.served.Load()
	for i := range 20 {
		path := fmt.Sprintf("/joined-%d.css", i)
		if cachepolicy.Rendezvous(resourceKey(request("GET", path)), []string{a.addr, b.addr, "127.0.0.1:1"}) == a.addr {
			a.do(t, path, nil)
			break
		}
	}
	if b.served.Load() != before+1 {
		t.Fatal("the owner's miss after its peers changed asked no peer")
	}
}

// A copy filled before a purge the receiver has taken is never taken over:
// not handed off, not read through. The receiver fills from the app instead.
func TestATransferFilledBeforeTheReceiversPurgeIsRefused(t *testing.T) {
	t.Run("handoff", func(t *testing.T) {
		app := &recorder{}
		a, b := newDiskTier(t, app)
		paths := keysOwnedBy(t, a, b, 3)
		for _, path := range paths {
			a.do(t, path, nil)
		}
		if ownerStored(a.h, len(paths)) != len(paths) {
			t.Fatalf("stored %d of %d pre-purge keys on the owner", storedCount(a.h), len(paths))
		}
		b.h.setControl("2026-12-07T11:00:00Z", "", true) // the purge reached b first
		taken, missed := a.h.Handoff(t.Context())
		if taken != 0 || missed != len(paths) || storedCount(b.h) != 0 {
			t.Fatalf("handed off %d (missed %d, stored %d) pre-purge pages", taken, missed, storedCount(b.h))
		}
		leaves(a, b)
		filled := app.hits.Load()
		for _, path := range paths {
			if resp, _ := b.do(t, path, nil); resp.Header.Get(StatusHeader) != statusMiss {
				t.Fatalf("after the purge %s = %s, want MISS", path, resp.Header.Get(StatusHeader))
			}
		}
		if app.hits.Load() != filled+int64(len(paths)) {
			t.Fatal("the survivor did not refill each key from the app")
		}
	})
	t.Run("read-through", func(t *testing.T) {
		app := &recorder{}
		a, b := newDiskTier(t, app)
		both := []string{a.addr, b.addr}
		var path string
		for i := 0; path == ""; i++ {
			if p := fmt.Sprintf("/r%d.css", i); cachepolicy.Rendezvous(resourceKey(request("GET", p)), both) == a.addr {
				path = p
			}
		}
		b.h.SetPeers(b.addr, []string{b.addr})
		b.do(t, path, nil) // b holds a page filled under the old stamps
		if ownerStored(b.h, 1) != 1 {
			t.Fatalf("stored %d keys on peer b, want 1", storedCount(b.h))
		}
		a.h.setControl("2026-12-07T11:00:00Z", "", true)
		filled := app.hits.Load()
		if resp, _ := a.do(t, path, nil); resp.Header.Get(StatusHeader) != statusMiss || app.hits.Load() != filled+1 {
			t.Fatalf("the owner after its purge = %s with %d app requests, want a MISS from the app",
				resp.Header.Get(StatusHeader), app.hits.Load()-filled)
		}
	})
}

// A transfer is between replicas only. From anywhere else its header is
// dropped and the request served as any other, and the app never sees it.
func TestOnlyAPeerCanPeekOrPush(t *testing.T) {
	app := &recorder{}
	a, b := newDiskTier(t, app)
	path := ownedBy(t, a, b, ".css")
	a.do(t, path, nil)
	if ownerStored(a.h, 1) != 1 {
		t.Fatalf("stored %d keys on owner a, want 1", storedCount(a.h))
	}

	peek := request("GET", path)
	peek.RemoteAddr = "203.0.113.9:5555"
	peek.Header.Set(HopHeader, "1")
	peek.Header.Set(TransferHeader, transferPeek)
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, peek)
	if w.Header().Get("Content-Type") == transferContentType || w.Header().Get(StatusHeader) != statusHit || w.Body.String() != "body:"+path {
		t.Fatalf("a peek from outside the tier = %s %q (%s), want the page as any client gets it",
			w.Header().Get(StatusHeader), w.Body.String(), w.Header().Get("Content-Type"))
	}

	forged := &entry{key: cacheKey(request("GET", "/forged.css")), status: http.StatusOK, header: http.Header{},
		body: []byte("poison"), size: 6, stored: time.Now(), expires: time.Now().Add(time.Hour), retainUntil: time.Now().Add(time.Hour),
		stamps: stamps{profile: ProfileAll}}
	head, err := transferHead(forged)
	if err != nil {
		t.Fatal(err)
	}
	push := httptest.NewRequest(http.MethodPost, "http://app.test/forged.css", transferPayload(head, forged, nil))
	push.RemoteAddr = "203.0.113.9:5555"
	push.Header.Set(HopHeader, "1")
	push.Header.Set(TransferHeader, transferPush)
	w = httptest.NewRecorder()
	b.h.ServeHTTP(w, push)
	if storedCount(b.h) != 0 {
		t.Fatal("a push from outside the tier was stored")
	}
	for _, seen := range app.headers("/forged.css") {
		if seen.Get(TransferHeader) != "" || seen.Get(HopHeader) != "" {
			t.Fatalf("the app saw the replicas' markers: %v", seen)
		}
	}
	if s, _ := read(b.h, "/forged.css"); s == statusHit {
		t.Fatal("a pushed page from outside the tier is served")
	}

	// From a peer, the same push is taken.
	push = httptest.NewRequest(http.MethodPost, "http://app.test/", transferPayload(head, forged, nil))
	push.RemoteAddr = "127.0.0.1:5555"
	push.Header.Set(HopHeader, "1")
	push.Header.Set(TransferHeader, transferPush)
	w = httptest.NewRecorder()
	fresh, _ := newDiskTier(t, app)
	fresh.h.ServeHTTP(w, push)
	if w.Code != http.StatusNoContent || storedCount(fresh.h) != 1 {
		t.Fatalf("a peer's push = %d, stored %d; want it taken", w.Code, storedCount(fresh.h))
	}
}

// A leaving replica pushes after its peers have dropped it, so a push is taken
// from a replica that left within peerLeaveGrace, and from none after.
func TestAPushIsTakenFromAReplicaThatJustLeftAndFromNoneLater(t *testing.T) {
	clock := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	h := mustNew(t, mustURL(t, "http://127.0.0.1:1"), Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16,
		Dir: t.TempDir(), Now: func() time.Time { return clock }})
	h.SetPeers("10.0.0.2:80", []string{"10.0.0.1:80", "10.0.0.2:80"})
	h.SetPeers("10.0.0.2:80", []string{"10.0.0.2:80"}) // 10.0.0.1 left
	push := func(path string) int {
		e := &entry{key: cacheKey(request("GET", path)), status: http.StatusOK, header: http.Header{}, body: []byte("x"), size: 1,
			stored: clock, expires: clock.Add(time.Hour), retainUntil: clock.Add(time.Hour), stamps: stamps{profile: ProfileAll}}
		head, _ := transferHead(e)
		r := httptest.NewRequest(http.MethodPost, "http://10.0.0.2/", transferPayload(head, e, nil))
		r.RemoteAddr = "10.0.0.1:4444"
		r.Header.Set(HopHeader, "1")
		r.Header.Set(TransferHeader, transferPush)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if code := push("/early.css"); code != http.StatusNoContent {
		t.Fatalf("a push from a replica that just left = %d, want 204", code)
	}
	// A peek reads, and only a current peer reads: one that left cannot.
	peek := request("GET", "/early.css")
	peek.RemoteAddr = "10.0.0.1:4444"
	peek.Header.Set(HopHeader, "1")
	peek.Header.Set(TransferHeader, transferPeek)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, peek)
	if w.Header().Get("Content-Type") == transferContentType {
		t.Fatal("a replica that left could peek")
	}
	clock = clock.Add(peerLeaveGrace + time.Second)
	h.SetPeers("10.0.0.2:80", []string{"10.0.0.2:80"})
	if code := push("/late.css"); code == http.StatusNoContent || storedCount(h) != 1 {
		t.Fatalf("a push after the grace = %d, stored %d; want it refused", code, storedCount(h))
	}
}

// A handoff stops when its budget ends and never holds up the replica's
// termination: what it did not push refills.
func TestAHandoffEndsWithItsBudget(t *testing.T) {
	app := &recorder{}
	a, b := newDiskTier(t, app)
	paths := keysOwnedBy(t, a, b, 4)
	for _, path := range paths {
		a.do(t, path, nil)
	}
	if ownerStored(a.h, len(paths)) != len(paths) {
		t.Fatalf("stored %d of %d keys on owner a", storedCount(a.h), len(paths))
	}
	// A survivor that does not answer a push until the test ends.
	release := make(chan struct{})
	stalled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(stalled.Close)
	t.Cleanup(func() { close(release) })
	stalledAddr := stalled.Listener.Addr().String()
	a.h.SetPeers(a.addr, []string{a.addr, stalledAddr})
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	taken, missed := a.h.Handoff(ctx)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("the handoff ran %s past a 200ms budget", elapsed)
	}
	if taken != 0 || missed == 0 || missed >= len(paths) {
		t.Fatalf("taken %d, missed %d of %d: want the budget to end it partway", taken, missed, len(paths))
	}
}

// A transfer over the object cap, or cut short, stores nothing and leaves no
// file behind.
func TestATransferThatDoesNotFitOrEndsShortLeavesNothing(t *testing.T) {
	h, dir := newDiskCache(t, sized(nil), Config{MaxBytes: 1 << 20, MaxObjectBytes: 64})
	e := &entry{key: "k", status: http.StatusOK, header: http.Header{}, body: bytes.Repeat([]byte("x"), 100), size: 100,
		stamps: stamps{profile: ProfileAll}}
	head, _ := transferHead(e)
	if _, err := h.receive(transferPayload(head, e, nil)); err == nil {
		t.Fatal("a body over the object cap was received")
	}
	e.body, e.size = bytes.Repeat([]byte("x"), 50), 50
	head, _ = transferHead(e)
	if _, err := h.receive(io.LimitReader(transferPayload(head, e, nil), int64(len(head))+20)); err == nil {
		t.Fatal("a body cut short was received")
	}
	if _, err := h.receive(strings.NewReader(strings.Repeat("x", maxRecordBytes+1))); err == nil {
		t.Fatal("a record over its bound was received")
	}
	if got := files(t, dir); len(got) != 0 {
		t.Fatalf("%s holds %v", dir, got)
	}
}

// A handed-over page goes in only where it fits: it never evicts a page the
// receiver can still serve, which is its own working set.
func TestAHandedOverPageNeverEvictsTheReceiversOwn(t *testing.T) {
	h, _ := newDiskCache(t, sized(nil), Config{MaxBytes: 2 * diskBlock, MaxIndexBytes: 1 << 20, MaxObjectBytes: diskBlock})
	own := []string{"http://app.test/a?size=10", "http://app.test/b?size=10"}
	for _, target := range own {
		get(h, "GET", target, nil)
	}
	// 10.0.0.1 is leaving: it may push, and owns nothing.
	h.SetPeers("10.0.0.2:80", []string{"10.0.0.1:80", "10.0.0.2:80"})
	h.SetPeers("10.0.0.2:80", []string{"10.0.0.2:80"})
	now := time.Now()
	e := &entry{key: cacheKey(request("GET", "/pushed.css")), status: http.StatusOK, header: http.Header{}, body: []byte("x"), size: 1,
		stored: now, expires: now.Add(time.Hour), retainUntil: now.Add(time.Hour), stamps: stamps{profile: ProfileAll}}
	head, _ := transferHead(e)
	r := httptest.NewRequest(http.MethodPost, "http://10.0.0.2/", transferPayload(head, e, nil))
	r.RemoteAddr = "10.0.0.1:4444"
	r.Header.Set(HopHeader, "1")
	r.Header.Set(TransferHeader, transferPush)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusConflict {
		t.Fatalf("a push into a full cache = %d, want 409", w.Code)
	}
	for _, target := range own {
		if s := get(h, "GET", target, nil).Header().Get(StatusHeader); s != statusHit {
			t.Fatalf("the receiver's own %s after the push = %s, want HIT", target, s)
		}
	}
}
