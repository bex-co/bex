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

package apps

import (
	"cmp"
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type blueprintSyncListener interface {
	ListenBlueprintSyncs(context.Context, func(store.BlueprintSyncChange))
}

type syncWatcher struct {
	syncID  string // empty for history
	waiting bool
	wake    chan struct{}
}

// The API router shares one listener across the active streams. Each
// browser needs at most one outstanding hint to re-read its snapshot.
type blueprintSyncBus struct {
	mu    sync.Mutex
	subs  map[string]map[*syncWatcher]struct{}
	stop  context.CancelFunc
	ready bool
}

func (b *blueprintSyncBus) watch(listener blueprintSyncListener, bpID, syncID string, waiting bool) (<-chan struct{}, func()) {
	w := &syncWatcher{syncID: syncID, waiting: waiting, wake: make(chan struct{}, 1)}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.subs) == 0 {
		b.subs = make(map[string]map[*syncWatcher]struct{})
		ctx, stop := context.WithCancel(context.Background())
		b.stop = stop
		go listener.ListenBlueprintSyncs(ctx, func(c store.BlueprintSyncChange) {
			b.notify(ctx, c)
		})
	}
	if b.subs[bpID] == nil {
		b.subs[bpID] = make(map[*syncWatcher]struct{})
	}
	b.subs[bpID][w] = struct{}{}
	if b.ready {
		w.signal()
	}
	return w.wake, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subs[bpID], w)
		if len(b.subs[bpID]) == 0 {
			delete(b.subs, bpID)
		}
		if len(b.subs) == 0 {
			b.stop()
			b.ready = false
		}
	}
}

func (b *blueprintSyncBus) notify(ctx context.Context, c store.BlueprintSyncChange) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	if c.BlueprintID == "" {
		// LISTEN is active. Refresh every subscriber, covering the gap
		// between the initial query and registration, or a reconnect.
		b.ready = true
		for _, group := range b.subs {
			for sub := range group {
				sub.signal()
			}
		}
		return
	}
	for sub := range b.subs[c.BlueprintID] {
		if (sub.syncID == "" && !c.DetailOnly) || sub.syncID == c.SyncID || (sub.waiting && c.NewPlan) {
			sub.signal()
		}
	}
}

func (w *syncWatcher) signal() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// DefaultBlueprintStreamCaps bound the dashboard's Blueprint update streams. A
// Blueprint's history page and each of its sync pages hold one while shown, so
// one person's 20 is twenty such tabs at once and a workspace's 100 that many
// across its members; past either, the page reads by polling instead
// (use-blueprint-sync-watch.ts). 1,000 across the replicas is about a quarter
// of one replica's memory at most: a stream costs about 40 KiB and three
// goroutines beside its request's headers, and checks its access once a minute
// and on every hint.
var DefaultBlueprintStreamCaps = core.StreamCaps{Max: 1000, PerSubject: 20, PerWorkspace: 100}

const blueprintStreamRefusal = "too many active Blueprint update streams"

// blueprintSyncSubscription serves a dashboard SSE hint. The normal
// GraphQL reads remain authoritative, including their visibility, waiting
// plan and expiration rules. The stream carries no record data. Each stream
// holds a lease of s.BlueprintStreamCaps for as long as it is open.
func (s *Service) blueprintSyncSubscription() http.HandlerFunc {
	var bus blueprintSyncBus
	var leases core.StreamLeases
	return func(w http.ResponseWriter, r *http.Request) {
		policy := core.StreamPolicy{Kind: core.StreamKindBlueprintSync, StreamCaps: cmp.Or(s.BlueprintStreamCaps, DefaultBlueprintStreamCaps), Store: s.StreamLeaseStore}
		if leases.Full(policy) {
			core.WriteStreamRefusal(w, policy, blueprintStreamRefusal)
			return
		}
		q := r.URL.Query()
		ctx, bpID, err := s.authorizeBlueprintSyncsList(r.Context(), r.PathValue("id"), q.Get("ownerId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		owner := s.resolveTenantID(ctx)
		check := func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(core.WithoutRequestMemo(ctx), core.RequestBudget)
			defer cancel()
			if err := s.RequireKeyGrant(ctx, core.KeyBlueprintsView); err != nil {
				return err
			}
			if err := s.AuthorizeFresh(ctx, core.RelCanView); err != nil {
				return err
			}
			current, err := s.Blueprints.BlueprintWorkspace(ctx, bpID)
			if err != nil {
				return store.MapError(err)
			}
			if current != owner {
				return core.NotFound("blueprint")
			}
			return nil
		}
		if err := check(ctx); err != nil {
			core.WriteErr(w, err)
			return
		}
		syncID := strings.TrimSpace(q.Get("syncId"))
		waiting := false
		if syncID != "" {
			plans, err := s.blueprintPlans()
			if err != nil {
				core.WriteErr(w, err)
				return
			}
			detail, err := s.visibleBlueprintSync(ctx, plans, bpID, syncID)
			if err != nil {
				core.WriteErr(w, err)
				return
			}
			syncID = detail.ID
			waiting = detail.State == store.BlueprintSyncStateCreated
		}
		listener, ok := s.Blueprints.(blueprintSyncListener)
		if !ok {
			core.WriteErrStatus(w, http.StatusServiceUnavailable, "Blueprint updates unavailable")
			return
		}
		_, release, err := leases.Acquire(ctx, policy, func() (string, error) { return owner, nil })
		if err != nil {
			core.WriteStreamRefusal(w, policy, blueprintStreamRefusal)
			return
		}
		defer release()
		wake, unsubscribe := bus.watch(listener, bpID, syncID, waiting)
		defer unsubscribe()
		ctx, cancel := core.WithRevalidation(ctx, core.DefaultStreamRevalidateInterval, check)
		defer cancel()
		rc := http.NewResponseController(w)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache, no-transform")
		w.Header().Set("X-Accel-Buffering", "no")
		// Extend only the current frame's deadline. A slow peer cannot stall
		// the listener or keep the subscription forever.
		write := func(frame string) bool {
			_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
			_, err := io.WriteString(w, frame)
			ok := err == nil && rc.Flush() == nil
			_ = rc.SetWriteDeadline(time.Time{})
			return ok
		}
		if !write(": connected\n\n") {
			return
		}
		ping := time.NewTicker(15 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.GoingAway:
				return
			case <-ping.C:
				if !write(": keepalive\n\n") {
					return
				}
			case <-wake:
				if check(ctx) != nil || !write("data: {}\n\n") {
					return
				}
			}
		}
	}
}
