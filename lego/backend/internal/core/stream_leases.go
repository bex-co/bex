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
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// ErrStreamLimit refuses a held stream at one of its kind's caps.
var ErrStreamLimit = errors.New("stream capacity reached")

// The held stream kinds. Each kind's leases count against its own caps only.
const (
	StreamKindLogTail       = "logs" // the shared lease table's default kind
	StreamKindBlueprintSync = "blueprint-syncs"
	StreamKindMCPListen     = "mcp-listen"
)

// The shared lease lifetime and heartbeat: a lease a crashed replica left
// frees within DefaultStreamLeaseTTL, and an open stream renews its own every
// DefaultStreamLeaseRenew.
const (
	DefaultStreamLeaseTTL   = 60 * time.Second
	DefaultStreamLeaseRenew = 20 * time.Second
)

const (
	streamLeaseStoreTimeout = 2 * time.Second
	streamLeaseWarnInterval = 30 * time.Second
)

// StreamCaps are the most streams of one kind open at once: in all, for one
// subject, and in one workspace. 0 leaves that dimension uncapped.
type StreamCaps struct {
	Max          int64
	PerSubject   int
	PerWorkspace int
}

// StreamLease is one held stream's row in the shared lease table. An empty
// Subject or Workspace counts against no subject's or workspace's cap.
type StreamLease struct {
	Kind, ID, Subject, Workspace string
}

// StreamLeaseStore shares stream leases across bex-api replicas through
// control-plane Postgres (w8/m579). Implemented by *store.PGStore.
type StreamLeaseStore interface {
	// AcquireStreamLease records lease until now+ttl, or answers
	// ErrStreamLimit when its kind already holds caps across every replica.
	AcquireStreamLease(ctx context.Context, lease StreamLease, now time.Time, ttl time.Duration, caps StreamCaps) error
	RenewStreamLease(ctx context.Context, id string, expiresAt time.Time) error
	ReleaseStreamLease(ctx context.Context, id string) error
}

// StreamPolicy is how one kind of held stream is capped.
type StreamPolicy struct {
	Kind string
	StreamCaps
	// Store, when set, enforces the caps across every replica. On a store
	// error the caps fall back, fail-open, to this replica's own counts. nil
	// keeps them on this replica only.
	Store StreamLeaseStore
	// LeaseTTL and RenewInterval tune the shared lease (0: the defaults).
	LeaseTTL, RenewInterval time.Duration
	// Now is the lease clock (nil: time.Now).
	Now func() time.Time
}

func (p StreamPolicy) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p StreamPolicy) leaseTimings() (ttl, renew time.Duration) {
	ttl = p.LeaseTTL
	if ttl <= 0 {
		ttl = DefaultStreamLeaseTTL
	}
	renew = p.RenewInterval
	if renew <= 0 {
		renew = DefaultStreamLeaseRenew
	}
	if renew >= ttl {
		renew = max(time.Millisecond, ttl/3)
	}
	return ttl, renew
}

func (p StreamPolicy) capped() bool {
	return p.Max > 0 || p.PerSubject > 0 || p.PerWorkspace > 0
}

// StreamLeases holds one kind of stream's leases on this replica. Its zero
// value is ready.
type StreamLeases struct {
	held        atomic.Int64 // counted only under a Max
	mu          sync.Mutex
	bySubject   map[string]int
	byWorkspace map[string]int
}

// Held is how many streams this replica holds under p's Max.
func (l *StreamLeases) Held() int64 { return l.held.Load() }

// Full reports whether this replica already holds p's Max streams, so a
// handler can refuse one before it authorizes it.
func (l *StreamLeases) Full(p StreamPolicy) bool { return p.Max > 0 && l.Held() >= p.Max }

// Acquire takes one lease for the caller's stream in the workspace workspaceOf
// answers. This replica's Max is taken first, so a full replica refuses before
// workspaceOf authorizes anything; then the subject's and workspace's caps,
// across replicas when p.Store is set. A refusal is ErrStreamLimit, or
// workspaceOf's own error. release ends the lease; it is safe to call twice.
func (l *StreamLeases) Acquire(ctx context.Context, p StreamPolicy, workspaceOf func() (string, error)) (workspace string, release func(), err error) {
	if p.Max > 0 && l.held.Add(1) > p.Max {
		l.held.Add(-1)
		return "", nil, ErrStreamLimit
	}
	releaseHeld := func() {
		if p.Max > 0 {
			l.held.Add(-1)
		}
	}
	workspace, err = workspaceOf()
	if err != nil {
		releaseHeld()
		return "", nil, err
	}
	identity, _ := IdentityFrom(ctx)
	lease := StreamLease{Kind: p.Kind, Subject: identity.Subject, Workspace: workspace}
	if p.Store != nil && p.capped() {
		release, err := l.acquireShared(ctx, p, lease, releaseHeld)
		switch {
		case err == nil:
			return workspace, release, nil
		case errors.Is(err, ErrStreamLimit):
			return "", nil, err
		}
		warnStreamLeaseFallback(p.Kind, "acquire", err)
	}
	release, err = l.acquireLocal(p, lease, releaseHeld)
	if err != nil {
		return "", nil, err
	}
	return workspace, release, nil
}

// acquireShared records lease in p.Store and renews it until its release. A
// client that leaves meanwhile does not interrupt the recording, so its lease is
// released with its stream instead of being left to expire.
func (l *StreamLeases) acquireShared(ctx context.Context, p StreamPolicy, lease StreamLease, releaseHeld func()) (func(), error) {
	lease.ID = newStreamLeaseID()
	ttl, renewInterval := p.leaseTimings()
	storeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), streamLeaseStoreTimeout)
	err := p.Store.AcquireStreamLease(storeCtx, lease, p.now(), ttl, p.StreamCaps)
	cancel()
	if errors.Is(err, ErrStreamLimit) {
		releaseHeld()
	}
	if err != nil {
		return nil, err
	}
	renewCtx, cancelRenew := context.WithCancel(context.Background())
	renewed := make(chan struct{})
	go func() {
		defer close(renewed)
		ticker := time.NewTicker(renewInterval)
		defer ticker.Stop()
		for {
			select {
			case <-renewCtx.Done():
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				tCtx, tCancel := context.WithTimeout(renewCtx, streamLeaseStoreTimeout)
				if err := p.Store.RenewStreamLease(tCtx, lease.ID, p.now().Add(ttl)); err != nil && !errors.Is(err, context.Canceled) {
					warnStreamLeaseFallback(p.Kind, "renew", err)
				}
				tCancel()
			}
		}
	}()
	return sync.OnceFunc(func() {
		cancelRenew()
		<-renewed
		relCtx, relCancel := context.WithTimeout(context.Background(), streamLeaseStoreTimeout)
		if err := p.Store.ReleaseStreamLease(relCtx, lease.ID); err != nil {
			warnStreamLeaseFallback(p.Kind, "release", err)
		}
		relCancel()
		releaseHeld()
	}), nil
}

// acquireLocal counts lease against this replica's subject and workspace caps.
func (l *StreamLeases) acquireLocal(p StreamPolicy, lease StreamLease, releaseHeld func()) (func(), error) {
	bySubject := p.PerSubject > 0 && lease.Subject != ""
	byWorkspace := p.PerWorkspace > 0 && lease.Workspace != ""
	l.mu.Lock()
	if l.bySubject == nil {
		l.bySubject = make(map[string]int)
		l.byWorkspace = make(map[string]int)
	}
	if (bySubject && l.bySubject[lease.Subject] >= p.PerSubject) ||
		(byWorkspace && l.byWorkspace[lease.Workspace] >= p.PerWorkspace) {
		l.mu.Unlock()
		releaseHeld()
		return nil, ErrStreamLimit
	}
	if bySubject {
		l.bySubject[lease.Subject]++
	}
	if byWorkspace {
		l.byWorkspace[lease.Workspace]++
	}
	l.mu.Unlock()
	return sync.OnceFunc(func() {
		l.mu.Lock()
		if bySubject {
			decrementStreamCount(l.bySubject, lease.Subject)
		}
		if byWorkspace {
			decrementStreamCount(l.byWorkspace, lease.Workspace)
		}
		l.mu.Unlock()
		releaseHeld()
	}), nil
}

func decrementStreamCount(counts map[string]int, key string) {
	if counts[key] <= 1 {
		delete(counts, key)
		return
	}
	counts[key]--
}

func newStreamLeaseID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("lease-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

var lastStreamLeaseWarn atomic.Int64

func warnStreamLeaseFallback(kind, op string, err error) {
	now := time.Now().UnixNano()
	prev := lastStreamLeaseWarn.Load()
	if now-prev >= int64(streamLeaseWarnInterval) && lastStreamLeaseWarn.CompareAndSwap(prev, now) {
		log.Printf("bex-api: shared %s stream-lease store %s failed (falling back to local caps): %v", kind, op, err)
	}
}

// WriteStreamRefusal answers a held stream refused at one of p's caps: 429,
// with the time a lease a vanished stream left takes to free as Retry-After.
func WriteStreamRefusal(w http.ResponseWriter, p StreamPolicy, message string) {
	ttl, _ := p.leaseTimings()
	w.Header().Set("Retry-After", strconv.Itoa(int(ttl/time.Second)))
	WriteErrStatus(w, http.StatusTooManyRequests, message)
}
