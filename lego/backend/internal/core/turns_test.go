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
	"testing"
	"testing/synctest"
	"time"
)

var errHeld = errors.New("held")

// Calls of one key work one at a time, and each finds the lock another replica
// holds only once it is let go. A call of another key does not wait for them.
func TestTurnsRunOneCallOfAKeyAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var turns Turns
		began := time.Now()
		var mu sync.Mutex
		trying, done := 0, 0
		var wg sync.WaitGroup
		for range 5 {
			wg.Go(func() {
				err := turns.Take(t.Context(), "a", began.Add(20*time.Second), errHeld, errOutlasted, func() error {
					mu.Lock()
					trying++
					if trying != 1 {
						t.Errorf("%d calls try at once", trying)
					}
					mu.Unlock()
					defer func() { mu.Lock(); trying--; mu.Unlock() }()
					if time.Since(began) < 2*time.Second {
						return errHeld
					}
					time.Sleep(time.Second)
					done++
					return nil
				})
				if err != nil {
					t.Error(err)
				}
			})
		}
		synctest.Wait()
		if err := turns.Take(t.Context(), "b", began.Add(time.Second), errHeld, errOutlasted, func() error { return nil }); err != nil || time.Since(began) != 0 {
			t.Errorf("another key = %v after %s, want its turn at once", err, time.Since(began))
		}
		wg.Wait()
		if took := time.Since(began); done != 5 || took < 7*time.Second || took > 8*time.Second {
			t.Errorf("%d calls worked in %s, want 5 in about 7s", done, took)
		}
		if len(turns.keys) != 0 {
			t.Errorf("keys kept after the last call: %v", turns.keys)
		}
	})
}

// A lock that is never let go ends the call that tries and the ones behind it
// at the bound, or with their own request, and an error of the work ends the
// wait at once.
func TestTurnsEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var turns Turns
		began := time.Now()
		var wg sync.WaitGroup
		for range 3 {
			wg.Go(func() {
				err := turns.Take(t.Context(), "a", began.Add(10*time.Second), errHeld, errOutlasted, func() error { return errHeld })
				if took := time.Since(began); !errors.Is(err, errOutlasted) || took < 9*time.Second || took > 10*time.Second {
					t.Errorf("err = %v after %s, want the refusal at about 10s", err, took)
				}
			})
			wg.Go(func() {
				gone, cancel := context.WithTimeout(t.Context(), 3*time.Second)
				defer cancel()
				err := turns.Take(gone, "a", began.Add(10*time.Second), errHeld, errOutlasted, func() error { return errHeld })
				if took := time.Since(began); !errors.Is(err, context.DeadlineExceeded) || took != 3*time.Second {
					t.Errorf("err = %v after %s, want the request's deadline at 3s", err, took)
				}
			})
		}
		wg.Wait()
		boom := errors.New("boom")
		if err := turns.Take(t.Context(), "a", time.Now().Add(time.Second), errHeld, errOutlasted, func() error { return boom }); !errors.Is(err, boom) {
			t.Errorf("err = %v, want the work's own", err)
		}
		if len(turns.keys) != 0 {
			t.Errorf("keys kept after the last call: %v", turns.keys)
		}
	})
}
