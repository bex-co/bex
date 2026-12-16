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

package usage

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Production, 30 days: every replica ran the rollup, so two reading a cursor
// before either wrote could write one hour twice in different tiers
// (w2/m1203). With the lock, the second replica skips the pass.
func TestRollupPassRunsOnOneReplicaAtATimePG(t *testing.T) {
	st, _, ctx := newCronMinimumStore(t)
	a := &Service{Store: st, Exclusive: st.RunExclusive}
	b := &Service{Store: st, Exclusive: st.RunExclusive}

	var running, maxRunning, passes atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	pass := func(context.Context) {
		n := running.Add(1)
		for {
			m := maxRunning.Load()
			if n <= m || maxRunning.CompareAndSwap(m, n) {
				break
			}
		}
		if passes.Add(1) == 1 {
			close(entered)
			<-release
		}
		running.Add(-1)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); a.exclusive(ctx, pass) }()
	<-entered
	b.exclusive(ctx, pass) // a holds the lock: b skips
	close(release)
	wg.Wait()

	if passes.Load() != 1 || maxRunning.Load() != 1 {
		t.Fatalf("passes = %d, max concurrent = %d, want one pass on one replica", passes.Load(), maxRunning.Load())
	}
	// Released afterwards: the next tick runs.
	b.exclusive(ctx, pass)
	if passes.Load() != 2 {
		t.Fatalf("passes after release = %d, want 2", passes.Load())
	}
}

func TestWithoutAnExclusiveEveryPassRuns(t *testing.T) {
	s := &Service{}
	n := 0
	s.exclusive(context.Background(), func(context.Context) { n++ })
	s.exclusive(context.Background(), func(context.Context) { n++ })
	if n != 2 {
		t.Fatalf("passes = %d, want 2", n)
	}
}

func TestNextRollupTickIsTheNextHourBoundaryPlusOffset(t *testing.T) {
	base := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name  string
		start time.Time
		want  time.Time
	}{
		{"on the hour", base, base.Add(2 * time.Minute)},
		{"just before the boundary", base.Add(-6 * time.Second), base.Add(2 * time.Minute)},
		{"mid hour", base.Add(30 * time.Minute), base.Add(time.Hour + 2*time.Minute)},
		{"on the tick", base.Add(2 * time.Minute), base.Add(time.Hour + 2*time.Minute)},
		{"offset zone input", base.In(time.FixedZone("x", 3600)).Add(59*time.Minute + 54*time.Second), base.Add(time.Hour + 2*time.Minute)},
	} {
		if got := nextRollupTick(c.start, RollupOffset); !got.Equal(c.want) {
			t.Errorf("%s: next tick = %s, want %s", c.name, got, c.want)
		}
	}
}
