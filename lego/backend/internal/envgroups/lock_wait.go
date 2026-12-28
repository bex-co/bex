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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// contentLockWait is how long a call keeps trying for a content lock another
// call holds. A save holds it for about half a second on production, so 20 at
// once are done in about 12. What is left of the 25 seconds a GraphQL document
// gets, the shortest budget a caller has, is for the call's own work.
var contentLockWait = 18 * time.Second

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
	queue   *core.Turns
	refusal error // the answer when the lock never comes free
	// recheck, when set, repeats after a wait, or on a group a sync holds, the
	// checks a reading call passed before it: meanwhile its access may have been
	// revoked, or the group moved, linked or held. A write or a delete repeats
	// its own each time, under the lock.
	recheck groupCheck
	until   time.Time // when the wait ends; zero while there was none
}

func (s *Service) newLockWait(gid string, refusal error, recheck groupCheck) *lockWait {
	return &lockWait{gid: gid, queue: &s.lockQueue, refusal: refusal, recheck: recheck}
}

// take runs locked, which takes the lock and works under it. While another call
// holds the lock, it waits for its turn among this process's calls and tries
// again (core.Turns): other replicas want the lock too. None of locked's work
// has run when the lock was held.
func (w *lockWait) take(ctx context.Context, locked func() error) error {
	err := locked()
	if !errors.Is(err, store.ErrEnvGroupLocked) {
		return err
	}
	if w.until.IsZero() {
		w.until = time.Now().Add(contentLockWait)
	}
	return w.queue.Take(ctx, w.gid, w.until, store.ErrEnvGroupLocked, w.refusal, locked)
}

// admit is recheck on the row a call found under the lock.
func (w *lockWait) admit(ctx context.Context, g store.EnvGroup) error {
	if w.recheck == nil || w.until.IsZero() && len(g.SyncHolds) == 0 {
		return nil
	}
	return w.recheck(ctx, g)
}
