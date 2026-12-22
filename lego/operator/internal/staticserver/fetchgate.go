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

	"golang.org/x/sync/semaphore"
)

// Default origin-fetch admission bounds (finding 12, w37/m1134). A cache miss
// buffers an object up to maxOriginObjectBytes in memory; without a gate a
// burst of distinct misses can buffer an unbounded amount at once and OOM the
// shared server. The slots bound how many fetches reach the store at once,
// and the byte budget how much their bodies buffer: each fetch reserves the
// length the store reports for its body, or the bound when it reports none,
// before reading it (reserveFetchBytes). A slot no longer reserves the bound
// up front, so the slots are sized for a cold page's many small files while
// the budget alone bounds the memory: twelve fetches at the bound fill it.
// The budget keeps the aggregate of cache + live-body + fetch budgets at 50%
// of the pod's 2 GiB limit — see the budget arithmetic on
// defaultMaxLiveBodyBytes in staticserver.go (codex-security round 18) and
// budget_test.go.
const (
	defaultMaxConcurrentFetches = 64
	defaultMaxSiteFetches       = 16
	defaultMaxInflightBytes     = int64(384 << 20) // 384 MiB
)

// fetchGate bounds concurrent work two ways: a slot count caps how much runs
// at once, per replica and per site, and, for origin fetches, a weighted byte
// budget caps the total memory the in-flight fetches buffer (fetchLease). Both
// are non-blocking: on overload acquire fails and the caller sheds with 503
// (or, for an encode, serves identity) rather than parking unbounded
// goroutines/memory.
type fetchGate struct {
	slots chan struct{}
	bytes *semaphore.Weighted
	sites *keyedLimiter
}

// newFetchGate builds a gate. maxConcurrent <= 0 disables the gate entirely
// (unbounded, the pre-fix behavior); maxInflightBytes <= 0 keeps the count bound
// but drops the byte budget.
func newFetchGate(maxConcurrent int, maxInflightBytes int64, perSite ...int) *fetchGate {
	if maxConcurrent <= 0 {
		return nil
	}
	maxPerSite := maxConcurrent
	if len(perSite) > 0 {
		maxPerSite = perSite[0]
	}
	g := &fetchGate{
		slots: make(chan struct{}, maxConcurrent),
		sites: newKeyedLimiter(maxPerSite),
	}
	if maxInflightBytes > 0 {
		g.bytes = semaphore.NewWeighted(maxInflightBytes)
	}
	return g
}

// gateCap names the bound of a fetchGate that refused a take.
type gateCap int

const (
	capFree   gateCap = iota // nothing refused: the slot is taken
	capSite                  // the site's own share
	capGlobal                // the gate's slots, shared by every site
)

// acquire reserves one slot. It returns false immediately when the site's
// share or the gate is at capacity (the caller must not proceed).
func (g *fetchGate) acquire(site string) bool {
	return g.take(site) == capFree
}

// take is acquire, naming the bound that refused it.
func (g *fetchGate) take(site string) gateCap {
	if g == nil {
		return capFree
	}
	if !g.sites.acquire(site) {
		return capSite
	}
	select {
	case g.slots <- struct{}{}:
	default:
		g.sites.release(site)
		return capGlobal
	}
	return capFree
}

// release returns a slot acquired by acquire.
func (g *fetchGate) release(site string) {
	if g == nil {
		return
	}
	<-g.slots
	g.sites.release(site)
}

// fetchLease is one origin fetch's share of its gate's byte budget: the bytes
// its body buffers, reserved once the store reports the body's length
// (reserveFetchBytes) and held until the fetched object is cached (getKey).
// A nil lease, or one over a gate with no budget, reserves without limit.
type fetchLease struct {
	budget *semaphore.Weighted
	held   int64
}

// lease starts an origin fetch's share of g's byte budget, holding nothing yet.
func (g *fetchGate) lease() *fetchLease {
	if g == nil || g.bytes == nil {
		return nil
	}
	return &fetchLease{budget: g.bytes}
}

// reserve adds n bytes to the lease without waiting, and reports false when
// the budget has no room for them.
func (l *fetchLease) reserve(n int64) bool {
	if l == nil || n <= 0 {
		return true
	}
	if !l.budget.TryAcquire(n) {
		return false
	}
	l.held += n
	return true
}

// release gives back everything the lease holds.
func (l *fetchLease) release() {
	if l == nil || l.held == 0 {
		return
	}
	l.budget.Release(l.held)
	l.held = 0
}

type fetchLeaseKey struct{}

func withFetchLease(ctx context.Context, l *fetchLease) context.Context {
	if l == nil {
		return ctx
	}
	return context.WithValue(ctx, fetchLeaseKey{}, l)
}

// reserveFetchBytes reserves n bytes of the fetch ctx belongs to from its
// gate's byte budget, before an Origin buffers a body of that size. false
// means there is no room: the Origin must not read the body, and answers
// ErrOverloaded. Outside a gated fetch it always has room.
func reserveFetchBytes(ctx context.Context, n int64) bool {
	l, _ := ctx.Value(fetchLeaseKey{}).(*fetchLease)
	return l.reserve(n)
}
