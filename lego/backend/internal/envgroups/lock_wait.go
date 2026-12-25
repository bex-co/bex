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

package envgroups

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// contentLockWait is how long a call keeps trying for a content lock another
// call holds. A save holds it for about half a second on production, so 20 at
// once are done in about 12. What is left of the 25 seconds a GraphQL document
// gets, the shortest budget a caller has, is for the call's own work.
const contentLockWait = 18 * time.Second

// groupWritesInProgress is the answer to a write or a link that found the
// group's contents held for as long as it may wait. It names no revision to
// refresh: the same call saves once the others are done.
func groupWritesInProgress() error {
	return fmt.Errorf("%w: this change was not saved because other changes to the environment group were being saved at the same time; send the same request again", core.ErrConflict)
}

// groupBeingChanged is groupWritesInProgress for a read.
func groupBeingChanged() error {
	return fmt.Errorf("%w: the environment group is being changed; read it again", core.ErrConflict)
}

// groupCheck judges a caller on a group's row.
type groupCheck func(context.Context, store.EnvGroup) error

// lockWait is one call's wait for a group's content lock (w34-routine/601).
type lockWait struct {
	gid     string
	queue   *lockQueue
	refusal error // the answer when the lock never comes free
	// recheck, when set, repeats after a wait the checks the call passed
	// before it: meanwhile its access may have been revoked, or the group
	// moved or linked.
	recheck groupCheck
	until   time.Time // when the wait ends; zero while there was none
}

func (s *Service) newLockWait(gid string, refusal error, recheck groupCheck) *lockWait {
	return &lockWait{gid: gid, queue: &s.lockQueue, refusal: refusal, recheck: recheck}
}

// take runs locked, which takes the lock and works under it. While another call
// holds the lock, it waits for its turn among this process's calls and tries
// again as core.Contention paces it: other replicas want the lock too. None of
// locked's work has run when the lock was held.
func (w *lockWait) take(ctx context.Context, locked func() error) error {
	err := locked()
	if !errors.Is(err, store.ErrEnvGroupLocked) {
		return err
	}
	if w.until.IsZero() {
		w.until = time.Now().Add(contentLockWait)
	}
	waitCtx, cancel := context.WithDeadline(ctx, w.until)
	defer cancel()
	leave, err := w.queue.enter(waitCtx, w.gid)
	if err != nil {
		return w.ended(ctx)
	}
	defer leave()
	tries := core.Contention{Bound: contentLockWait}
	for {
		if err := locked(); !errors.Is(err, store.ErrEnvGroupLocked) {
			return err
		}
		if err := tries.Wait(waitCtx, w.refusal); err != nil {
			return w.ended(ctx)
		}
	}
}

// ended is the answer to a wait that is over: the request's own end, or the
// refusal.
func (w *lockWait) ended(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return w.refusal
}

// admit is recheck on the row a call found under the lock.
func (w *lockWait) admit(ctx context.Context, g store.EnvGroup) error {
	if w.until.IsZero() || w.recheck == nil {
		return nil
	}
	return w.recheck(ctx, g)
}

// lockQueue lets one waiting call of this process at a time try for a group's
// lock, first come first served. Each try opens a connection to bex-db, and 20
// writes that each tried for themselves opened about 500. The zero value is
// ready to use.
type lockQueue struct {
	mu     sync.Mutex
	groups map[string]*lockTurn
}

type lockTurn struct {
	taken chan struct{} // holds one value while a call has the turn
	calls int           // that have the turn or wait for it
}

// enter returns when the caller has gid's turn, which leave ends, or with ctx's
// error when ctx ends first.
func (q *lockQueue) enter(ctx context.Context, gid string) (leave func(), err error) {
	q.mu.Lock()
	turn := q.groups[gid]
	if turn == nil {
		if q.groups == nil {
			q.groups = map[string]*lockTurn{}
		}
		turn = &lockTurn{taken: make(chan struct{}, 1)}
		q.groups[gid] = turn
	}
	turn.calls++
	q.mu.Unlock()
	drop := func() {
		q.mu.Lock()
		defer q.mu.Unlock()
		if turn.calls--; turn.calls == 0 {
			delete(q.groups, gid)
		}
	}
	select {
	case turn.taken <- struct{}{}:
		return func() {
			<-turn.taken
			drop()
		}, nil
	case <-ctx.Done():
		drop()
		return nil, ctx.Err()
	}
}
