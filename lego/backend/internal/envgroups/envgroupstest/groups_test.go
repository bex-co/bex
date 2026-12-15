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

package envgroupstest

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

func TestContentReadLockConcurrencyMutualExclusionAndReentrancy(t *testing.T) {
	f := New()
	ctx := context.Background()
	const gid = "evg-test"

	// Two concurrent shared holders overlap while excluding exclusive writers.
	entered := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	release := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	errs := make(chan error, 2)
	for i := range 2 {
		go func(idx int) {
			errs <- f.WithEnvGroupContentReadLock(ctx, gid, func(context.Context) error {
				close(entered[idx])
				<-release[idx]
				return nil
			})
		}(i)
	}
	<-entered[0]
	<-entered[1]

	if err := f.WithEnvGroupContentLock(ctx, gid, func(context.Context) error {
		t.Fatal("exclusive lock entered while two shared locks held")
		return nil
	}); !errors.Is(err, store.ErrEnvGroupChanged) {
		t.Fatalf("exclusive while shared = %v, want ErrEnvGroupChanged", err)
	}

	// Releasing one reader still keeps the second reader's shared exclusion intact.
	close(release[0])
	if err := <-errs; err != nil {
		t.Fatalf("reader 0 = %v", err)
	}
	if err := f.WithEnvGroupContentLock(ctx, gid, func(context.Context) error { return nil }); !errors.Is(err, store.ErrEnvGroupChanged) {
		t.Fatalf("exclusive while second reader held = %v, want ErrEnvGroupChanged", err)
	}

	close(release[1])
	if err := <-errs; err != nil {
		t.Fatalf("reader 1 = %v", err)
	}

	// Exclusive excludes independent shared, permits nested Shared-in-Exclusive and Exclusive-in-Shared-in-Exclusive.
	if err := f.WithEnvGroupContentLock(ctx, gid, func(exclCtx context.Context) error {
		if err := f.WithEnvGroupContentReadLock(ctx, gid, func(context.Context) error {
			t.Fatal("independent shared entered while exclusive held")
			return nil
		}); !errors.Is(err, store.ErrEnvGroupChanged) {
			t.Fatalf("shared while exclusive = %v, want ErrEnvGroupChanged", err)
		}
		return f.WithEnvGroupContentReadLock(exclCtx, gid, func(innerCtx context.Context) error {
			return f.WithEnvGroupContentLock(innerCtx, gid, func(context.Context) error { return nil })
		})
	}); err != nil {
		t.Fatalf("exclusive re-entrancy = %v", err)
	}

	// Shared permits nested Shared and exclusive on a different group, but rejects Exclusive-in-Shared on the same group.
	if err := f.WithEnvGroupContentReadLock(ctx, gid, func(readCtx context.Context) error {
		if err := f.WithEnvGroupContentReadLock(readCtx, gid, func(context.Context) error { return nil }); err != nil {
			return err
		}
		if err := f.WithEnvGroupContentLock(readCtx, gid, func(context.Context) error {
			t.Fatal("Exclusive-in-Shared entered on same group")
			return nil
		}); !errors.Is(err, store.ErrEnvGroupChanged) {
			t.Fatalf("Exclusive-in-Shared = %v, want ErrEnvGroupChanged", err)
		}
		if err := f.WithEnvGroupContentLock(readCtx, "evg-other", func(otherCtx context.Context) error {
			// Multi-group context nesting still remembers outer gid is Shared.
			if err := f.WithEnvGroupContentLock(otherCtx, gid, func(context.Context) error { return nil }); !errors.Is(err, store.ErrEnvGroupChanged) {
				t.Fatalf("Exclusive-in-Shared after nested other group = %v, want ErrEnvGroupChanged", err)
			}
			return nil
		}); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("shared re-entrancy = %v", err)
	}

	// Lock table entry is cleaned up once all holders release.
	f.mu.Lock()
	remaining := len(f.contentLocks)
	f.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("contentLocks map still has %d entries after all locks released", remaining)
	}
}
