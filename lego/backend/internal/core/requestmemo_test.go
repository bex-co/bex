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
	"sync/atomic"
	"testing"
	"time"
)

func TestWithoutRequestMemoAndWithRevalidationClearMemo(t *testing.T) {
	memoCtx := WithRequestMemo(context.Background())

	var calls atomic.Int32
	read := func(ctx context.Context) int32 {
		v, err := Memoized(ctx, "k", func() (int32, error) {
			return calls.Add(1), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	if got := read(memoCtx); got != 1 {
		t.Fatalf("first memoized read = %d, want 1", got)
	}
	if got := read(memoCtx); got != 1 {
		t.Fatalf("second memoized read = %d, want cached 1", got)
	}

	// Clearing the memo bypasses the parent cache without mutating it.
	unmemoCtx := WithoutRequestMemo(memoCtx)
	if got := read(unmemoCtx); got != 2 {
		t.Fatalf("first unmemoized read = %d, want 2", got)
	}
	if got := read(unmemoCtx); got != 3 {
		t.Fatalf("second unmemoized read = %d, want 3", got)
	}
	if got := read(memoCtx); got != 1 {
		t.Fatalf("parent memoized read after WithoutRequestMemo = %d, want cached 1", got)
	}

	// Re-arming WithRequestMemo below WithoutRequestMemo creates a new isolated memo.
	freshMemoCtx := WithRequestMemo(unmemoCtx)
	if got := read(freshMemoCtx); got != 4 {
		t.Fatalf("re-armed memo read 1 = %d, want 4", got)
	}
	if got := read(freshMemoCtx); got != 4 {
		t.Fatalf("re-armed memo read 2 = %d, want cached 4", got)
	}

	// WithRevalidation strips any armed requestMemo on every watchdog tick.
	errStop := errors.New("stop after two fresh ticks")
	var tickVals []int32
	revalCtx, stop := WithRevalidation(memoCtx, 10*time.Millisecond, func(ctx context.Context) error {
		v := read(ctx)
		tickVals = append(tickVals, v)
		if len(tickVals) >= 2 {
			return errStop
		}
		return nil
	})
	defer stop()

	select {
	case <-revalCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("WithRevalidation did not cancel on check error")
	}
	if !errors.Is(context.Cause(revalCtx), errStop) {
		t.Fatalf("context.Cause = %v, want %v", context.Cause(revalCtx), errStop)
	}
	if len(tickVals) != 2 || tickVals[0] != 5 || tickVals[1] != 6 {
		t.Fatalf("revalidation ticks saw %v, want [5 6] (uncached on every tick)", tickVals)
	}
}
