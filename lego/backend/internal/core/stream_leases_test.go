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

package core

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func leaseAs(subject string) context.Context {
	return WithIdentity(context.Background(), Identity{Subject: subject})
}

func inWorkspace(workspace string) func() (string, error) {
	return func() (string, error) { return workspace, nil }
}

// A replica's leases hold each of a policy's three caps, an empty workspace
// counts against no workspace's, and a released lease goes to the next.
func TestStreamLeasesHoldEachCap(t *testing.T) {
	var leases StreamLeases
	p := StreamPolicy{Kind: "test", StreamCaps: StreamCaps{Max: 4, PerSubject: 2, PerWorkspace: 2}}
	take := func(subject, workspace string) (func(), error) {
		_, release, err := leases.Acquire(leaseAs(subject), p, inWorkspace(workspace))
		return release, err
	}
	first, err := take("a", "ws-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := take("a", "ws-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := take("a", "ws-2"); !errors.Is(err, ErrStreamLimit) {
		t.Fatalf("a's third stream = %v, want ErrStreamLimit", err)
	}
	if _, err := take("b", "ws-1"); !errors.Is(err, ErrStreamLimit) {
		t.Fatalf("ws-1's third stream = %v, want ErrStreamLimit", err)
	}
	if _, err := take("b", ""); err != nil {
		t.Fatalf("a stream in no workspace: %v", err)
	}
	if _, err := take("c", ""); err != nil {
		t.Fatalf("a second stream in no workspace: %v", err)
	}
	if _, err := take("d", "ws-3"); !errors.Is(err, ErrStreamLimit) {
		t.Fatalf("the fifth stream = %v, want ErrStreamLimit", err)
	}
	if got := leases.Held(); got != 4 || !leases.Full(p) {
		t.Fatalf("held %d, full %t after refusals; want 4, full", got, leases.Full(p))
	}
	first()
	first()
	if got := leases.Held(); got != 3 {
		t.Fatalf("held %d after one release twice, want 3", got)
	}
	refused := errors.New("not yours")
	if _, _, err := leases.Acquire(leaseAs("e"), p, func() (string, error) { return "", refused }); !errors.Is(err, refused) {
		t.Fatalf("a refused workspace = %v, want its refusal", err)
	}
	if got := leases.Held(); got != 3 {
		t.Fatalf("held %d after a refused workspace, want 3", got)
	}
	if _, err := take("a", "ws-1"); err != nil {
		t.Fatalf("a's stream after its release: %v", err)
	}
}

type recordedLeases struct {
	mu       sync.Mutex
	acquired []StreamLease
	caps     []StreamCaps
	released []string
	refuse   error
}

func (r *recordedLeases) AcquireStreamLease(_ context.Context, lease StreamLease, _ time.Time, _ time.Duration, caps StreamCaps) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refuse != nil {
		return r.refuse
	}
	r.acquired = append(r.acquired, lease)
	r.caps = append(r.caps, caps)
	return nil
}

func (r *recordedLeases) RenewStreamLease(context.Context, string, time.Time) error { return nil }

func (r *recordedLeases) ReleaseStreamLease(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.released = append(r.released, id)
	return nil
}

// With a store, a lease is the store's to grant, named by its kind; a store
// refusal frees this replica's count, and a store failure falls back to this
// replica's own caps.
func TestStreamLeasesShareThroughTheStore(t *testing.T) {
	shared := &recordedLeases{}
	var leases StreamLeases
	p := StreamPolicy{Kind: StreamKindMCPListen, StreamCaps: StreamCaps{Max: 5, PerSubject: 1}, Store: shared}
	_, release, err := leases.Acquire(leaseAs("a"), p, inWorkspace("ws-1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := leases.Acquire(leaseAs("a"), p, inWorkspace("ws-1")); err != nil {
		t.Fatalf("the store, not this replica, judges the subject's cap: %v", err)
	}
	if len(shared.acquired) != 2 {
		t.Fatalf("store saw %d leases, want 2", len(shared.acquired))
	}
	if got, want := shared.acquired[0], (StreamLease{Kind: StreamKindMCPListen, ID: shared.acquired[0].ID, Subject: "a", Workspace: "ws-1"}); got != want || got.ID == "" || shared.caps[0] != p.StreamCaps {
		t.Fatalf("store lease %+v caps %+v, want %+v under %+v", got, shared.caps[0], want, p.StreamCaps)
	}
	release()
	release()
	if len(shared.released) != 1 || shared.released[0] != shared.acquired[0].ID {
		t.Fatalf("released %v, want the first lease once", shared.released)
	}

	shared.refuse = ErrStreamLimit
	if _, _, err := leases.Acquire(leaseAs("b"), p, inWorkspace("ws-2")); !errors.Is(err, ErrStreamLimit) {
		t.Fatalf("store refusal = %v, want ErrStreamLimit", err)
	}
	if got := leases.Held(); got != 1 {
		t.Fatalf("held %d after a store refusal, want 1", got)
	}

	shared.refuse = errors.New("postgres unavailable")
	if _, _, err := leases.Acquire(leaseAs("c"), p, inWorkspace("ws-3")); err != nil {
		t.Fatalf("store outage: %v, want this replica's caps", err)
	}
	if _, _, err := leases.Acquire(leaseAs("c"), p, inWorkspace("ws-3")); !errors.Is(err, ErrStreamLimit) {
		t.Fatalf("c's second stream in an outage = %v, want this replica's subject cap", err)
	}
}

// leftWhileRecorded is a store whose client leaves while its lease is recorded.
type leftWhileRecorded struct {
	recordedLeases
	leave context.CancelFunc
}

func (s *leftWhileRecorded) AcquireStreamLease(ctx context.Context, lease StreamLease, now time.Time, ttl time.Duration, caps StreamCaps) error {
	if err := s.recordedLeases.AcquireStreamLease(ctx, lease, now, ttl, caps); err != nil {
		return err
	}
	s.leave()
	return ctx.Err()
}

// A client that leaves while its lease is recorded leaves no lease behind: its
// stream still knows the lease, and releases it as it ends.
func TestAClientThatLeavesWhileItsLeaseIsRecordedLeavesNone(t *testing.T) {
	ctx, leave := context.WithCancel(leaseAs("a"))
	shared := &leftWhileRecorded{leave: leave}
	var leases StreamLeases
	p := StreamPolicy{Kind: "test", StreamCaps: StreamCaps{Max: 5, PerSubject: 1}, Store: shared}
	_, release, err := leases.Acquire(ctx, p, inWorkspace("ws-1"))
	if err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil {
		t.Fatal("the client did not leave")
	}
	release()
	if len(shared.released) != 1 || shared.released[0] != shared.acquired[0].ID {
		t.Fatalf("released %v, want the lease recorded, %s", shared.released, shared.acquired[0].ID)
	}
	if got := leases.Held(); got != 0 {
		t.Fatalf("held %d after the release, want 0", got)
	}
}

// A refused stream answers 429 with Render's error body and says when to try
// again.
func TestWriteStreamRefusal(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteStreamRefusal(rec, StreamPolicy{}, "too many active test streams")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("refusal %d Retry-After %q, want 429 and 60", rec.Code, rec.Header().Get("Retry-After"))
	}
	if body := rec.Body.String(); body != `{"error":"too many active test streams","id":"too_many_requests","message":"too many active test streams"}`+"\n" {
		t.Fatalf("refusal body %s", body)
	}
}
