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
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestAFloodThroughTheFallbackIsAdmittedAtExactlyTheCap: when the shared
// store is down, racing refusals on the local fallback neither mint tokens
// nor lose them, so a flood gets the burst plus the rate and no more or
// less. Each reading of the clock is 100 microseconds after the one before,
// so 64,000 requests are 6.4 seconds of a flood; the reading is taken
// before the call, as every caller takes it, so goroutines reach the
// limiter out of order.
func TestAFloodThroughTheFallbackIsAdmittedAtExactlyTheCap(t *testing.T) {
	const workers, each, step = 32, 2000, 100 * time.Microsecond
	down := failingRateLimitStore{err: errors.New("postgres down")}
	wide := NewKeyedRateLimiter[string](60*100000, 100000, time.Minute, time.Minute)
	wide.SetSharedStore(down, "general:wide", nil)
	narrow := NewKeyedRateLimiter[string](50*60, 100, time.Minute, time.Minute)
	narrow.SetSharedStore(down, "general:narrow", nil)
	wideBucket, narrowBucket := wide.Handle("id:u1"), narrow.Handle("id:u1")

	base := time.Now()
	var readings, admitted atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range each {
				now := base.Add(time.Duration(readings.Add(1)) * step)
				if _, wait, _ := TakeRateLimitBuckets(t.Context(), now, 1, wideBucket, narrowBucket); wait == 0 {
					admitted.Add(1)
				}
			}
		})
	}
	wg.Wait()
	want := 100 + 50*(workers*each*step).Seconds()
	if got := float64(admitted.Load()); math.Abs(got-want) > 1 {
		t.Errorf("a flood of %d requests over %v through the fallback: %v admitted, want the cap's %v", workers*each, workers*each*step, got, want)
	}
}
