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
	"sync"
	"time"
)

// Turns lets one call of this process at a time have what a key names, first
// come first served. A call that waits for its turn holds nothing, where one
// that waited in Postgres would hold a connection. The zero value is ready to
// use.
type Turns struct {
	mu   sync.Mutex
	keys map[string]*turn
}

type turn struct {
	taken chan struct{} // holds one value while a call has the turn
	calls int           // that have the turn or wait for it
}

// Enter returns when the caller has key's turn, which leave ends, or with ctx's
// error when ctx ends first.
func (t *Turns) Enter(ctx context.Context, key string) (leave func(), err error) {
	t.mu.Lock()
	k := t.keys[key]
	if k == nil {
		if t.keys == nil {
			t.keys = map[string]*turn{}
		}
		k = &turn{taken: make(chan struct{}, 1)}
		t.keys[key] = k
	}
	k.calls++
	t.mu.Unlock()
	drop := func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if k.calls--; k.calls == 0 {
			delete(t.keys, key)
		}
	}
	select {
	case k.taken <- struct{}{}:
		return func() {
			<-k.taken
			drop()
		}, nil
	case <-ctx.Done():
		drop()
		return nil, ctx.Err()
	}
}

// Take runs locked in key's turn. locked takes a lock the other replicas want
// too, and works under it; one that finds the lock held answers held, having
// done nothing, and Take tries it again as Contention paces it. Only the call
// whose turn it is tries: each try opens a connection to bex-db, and 20 calls
// that each tried for themselves opened about 500 (w34-routine/601). The wait,
// not locked's own work, ends at until, and the answer is then outlasted.
func (t *Turns) Take(ctx context.Context, key string, until time.Time, held, outlasted error, locked func() error) error {
	waitCtx, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	ended := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return outlasted
	}
	leave, err := t.Enter(waitCtx, key)
	if err != nil {
		return ended()
	}
	defer leave()
	tries := Contention{Bound: time.Until(until)}
	for {
		if err := locked(); !errors.Is(err, held) {
			return err
		}
		if err := tries.Wait(waitCtx, outlasted); err != nil {
			return ended()
		}
	}
}
