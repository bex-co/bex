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

// TTLCache is the shared positive-result cache behind both the auth gate and
// the OpenFGA checker, so its three load-bearing properties get direct tests
// here: an expired entry is never served (and is dropped on lookup, not left
// to linger), eviction is exact (the three Delete variants touch only what they
// match), and the map stays bounded at CacheMax while never confusing one
// key's value for another's.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func ttlLen[V any](c *TTLCache[V]) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.m)
}

func ttlHasKey[V any](c *TTLCache[V], key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.m[key]
	return ok
}

func TestTTLCacheServesOnlyLiveEntries(t *testing.T) {
	c := NewTTLCache[int]()
	future := time.Now().Add(time.Hour)
	c.Put("live", 1, future)
	if v, ok := c.Get("live"); !ok || v != 1 {
		t.Fatalf("live entry = %v/%v, want 1/true", v, ok)
	}

	c.Put("dead", 2, time.Now().Add(-time.Nanosecond))
	if v, ok := c.Get("dead"); ok {
		t.Fatalf("expired entry served as %v", v)
	}
	if ttlHasKey(c, "dead") {
		t.Error("an expired entry must be dropped on Get, not left to linger until CacheMax")
	}
	if _, ok := c.Get("missing"); ok {
		t.Error("absent key reported present")
	}

	// A later Put revives the same key with a fresh expiry.
	c.Put("dead", 3, future)
	if v, ok := c.Get("dead"); !ok || v != 3 {
		t.Fatalf("revived entry = %v/%v, want 3/true", v, ok)
	}
}

func TestTTLCacheExpiresOverTime(t *testing.T) {
	c := NewTTLCache[int]()
	c.Put("k", 7, time.Now().Add(20*time.Millisecond))
	if _, ok := c.Get("k"); !ok {
		t.Fatal("entry must be live inside its TTL")
	}
	time.Sleep(120 * time.Millisecond)
	if _, ok := c.Get("k"); ok {
		t.Fatal("entry must expire once its TTL passes")
	}
}

// TestTTLCacheSweepDropsOnlyExpired: Sweep empties the cache of values past
// their expiry though nothing looks their keys up again, and of nothing else.
func TestTTLCacheSweepDropsOnlyExpired(t *testing.T) {
	now := time.Now()
	c := &TTLCache[int]{Now: func() time.Time { return now }}
	c.Sweep() // the zero value has no map yet
	c.Put("short", 1, now.Add(time.Minute))
	c.Put("long", 2, now.Add(time.Hour))

	c.Sweep()
	if got := ttlLen(c); got != 2 {
		t.Fatalf("a sweep left %d live entries, want 2", got)
	}
	now = now.Add(time.Minute)
	c.Sweep()
	if ttlHasKey(c, "short") {
		t.Error("an expired entry survived the sweep")
	}
	if v, ok := c.Get("long"); !ok || v != 2 {
		t.Errorf("live entry = %v/%v after the sweep, want 2", v, ok)
	}
}

func TestTTLCacheDeleteIsExact(t *testing.T) {
	c := NewTTLCache[int]()
	future := time.Now().Add(time.Hour)
	c.Put("a", 1, future)
	c.Put("ab", 2, future)
	c.Delete("a")
	if _, ok := c.Get("a"); ok {
		t.Error("Delete must evict its key")
	}
	if v, ok := c.Get("ab"); !ok || v != 2 {
		t.Error("Delete must not touch a key it merely prefixes")
	}
	c.Delete("absent") // no-op, must not panic
}

func TestTTLCacheDeleteIfMatchesValues(t *testing.T) {
	c := NewTTLCache[int]()
	future := time.Now().Add(time.Hour)
	c.Put("k1", 1, future)
	c.Put("k2", 2, future)
	c.Put("k3", 1, future)
	c.DeleteIf(func(v int) bool { return v == 1 })
	for _, key := range []string{"k1", "k3"} {
		if _, ok := c.Get(key); ok {
			t.Errorf("DeleteIf left %q", key)
		}
	}
	if v, ok := c.Get("k2"); !ok || v != 2 {
		t.Error("DeleteIf must not touch non-matching values")
	}
}

func TestTTLCacheDeleteKeyIfMatchesKeys(t *testing.T) {
	c := NewTTLCache[int]()
	future := time.Now().Add(time.Hour)
	c.Put("subject\x00a", 1, future)
	c.Put("subject\x00b", 2, future)
	c.Put("subjectx\x00c", 3, future) // shares the "subject" string prefix
	c.DeleteKeyIf(func(key string) bool { return strings.HasPrefix(key, "subject\x00") })
	for _, key := range []string{"subject\x00a", "subject\x00b"} {
		if _, ok := c.Get(key); ok {
			t.Errorf("DeleteKeyIf left %q", key)
		}
	}
	if v, ok := c.Get("subjectx\x00c"); !ok || v != 3 {
		t.Error("DeleteKeyIf must match the separator, not just the string prefix")
	}
}

func TestTTLCacheStaysBoundedAtCacheMax(t *testing.T) {
	future := time.Now().Add(time.Hour)

	t.Run("expired entries are swept before anything live is dropped", func(t *testing.T) {
		c := NewTTLCache[int]()
		past := time.Now().Add(-time.Hour)
		for i := range CacheMax {
			c.Put("dead-"+strconv.Itoa(i), i, past)
		}
		if got := ttlLen(c); got != CacheMax {
			t.Fatalf("cache holds %d expired entries, want %d", got, CacheMax)
		}
		c.Put("live", 42, future)
		if v, ok := c.Get("live"); !ok || v != 42 {
			t.Fatalf("live entry = %v/%v after the sweep", v, ok)
		}
		if got := ttlLen(c); got != 1 {
			t.Fatalf("cache holds %d entries, want 1: the sweep must drop the expired, not the new entry", got)
		}
	})

	t.Run("all-live cache resets instead of growing", func(t *testing.T) {
		c := NewTTLCache[int]()
		for i := range CacheMax {
			c.Put("k-"+strconv.Itoa(i), i, future)
		}
		c.Put("overflow", -1, future)
		if got := ttlLen(c); got > CacheMax {
			t.Fatalf("cache holds %d entries, want <= %d", got, CacheMax)
		}
		if v, ok := c.Get("overflow"); !ok || v != -1 {
			t.Fatalf("overflow entry = %v/%v; the Put that filled past the cap must still be stored", v, ok)
		}
		// Whatever survives still maps a key to its own value — a reset must
		// never let one entry answer for another.
		c.mu.Lock()
		for key, entry := range c.m {
			if entry.v >= 0 && key != "k-"+strconv.Itoa(entry.v) {
				t.Errorf("key %q carries %d", key, entry.v)
			}
		}
		c.mu.Unlock()
	})
}

func TestTTLCacheConcurrentAccess(t *testing.T) {
	c := NewTTLCache[int]()
	future := time.Now().Add(time.Hour)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 500 {
				key := fmt.Sprintf("%d-%d", g, j)
				c.Put(key, j, future)
				if v, ok := c.Get(key); ok && v != j {
					t.Errorf("key %q = %d, want %d", key, v, j)
				}
				if j%7 == 0 {
					c.Delete(key)
				}
				if j%23 == 0 {
					c.DeleteIf(func(v int) bool { return v == j+1 })
					c.DeleteKeyIf(func(k string) bool { return strings.HasSuffix(k, "-0") && g == 0 })
				}
			}
		}()
	}
	wg.Wait()

	c.DeleteKeyIf(func(string) bool { return true })
	if got := ttlLen(c); got != 0 {
		t.Fatalf("cache holds %d entries after DeleteKeyIf(all), want 0", got)
	}
	if _, ok := c.Get("0-0"); ok {
		t.Error("DeleteKeyIf(all) left an entry readable")
	}
}

// An injected clock decides both Get's expiry check and Put's sweep, so a test
// (or twofactor's 60 s caches) can cross a TTL without sleeping.
func TestTTLCacheUsesTheInjectedClock(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	c := NewTTLCache[int]()
	c.Now = func() time.Time { return now }

	c.Put("k", 1, now.Add(time.Minute))
	now = now.Add(time.Minute - time.Second)
	if v, ok := c.Get("k"); !ok || v != 1 {
		t.Fatalf("Get a second before the expiry = %v/%v, want 1/true", v, ok)
	}
	now = now.Add(2 * time.Second)
	if v, ok := c.Get("k"); ok {
		t.Fatalf("Get after the expiry = %v, want a miss", v)
	}

	// At the cap the sweep uses the same clock: entries expired by it go first.
	for i := range CacheMax {
		c.Put("old-"+strconv.Itoa(i), i, now.Add(time.Minute))
	}
	now = now.Add(2 * time.Minute)
	c.Put("fresh", 1, now.Add(time.Minute))
	if got := ttlLen(c); got != 1 {
		t.Fatalf("cache holds %d entries after the sweep, want only the fresh one", got)
	}
}

// The zero value is usable, so a struct can embed caches without constructors.
func TestTTLCacheZeroValueIsReady(t *testing.T) {
	var c TTLCache[string]
	if _, ok := c.Get("x"); ok {
		t.Fatal("an empty cache served a value")
	}
	c.Put("x", "v", time.Now().Add(time.Hour))
	if v, ok := c.Get("x"); !ok || v != "v" {
		t.Fatalf("Get = %q/%v, want v/true", v, ok)
	}
	c.Delete("x")
	if _, ok := c.Get("x"); ok {
		t.Fatal("Delete left the entry")
	}
}

func TestTTLCacheLoadRunsOncePerKeyAcrossConcurrentCallersAndCachesSuccess(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	c := NewTTLCache[int]()
	c.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }

	var loads atomic.Int32
	release := make(chan struct{})
	load := func(context.Context) (int, error) {
		loads.Add(1)
		<-release
		return 42, nil
	}
	var wg sync.WaitGroup
	results := make([]int, 8)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := c.Load(context.Background(), "k", time.Minute, load)
			if err != nil {
				t.Errorf("Load: %v", err)
			}
			results[i] = v
		}()
	}
	// Let every caller queue behind the one flight before it finishes.
	for loads.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if loads.Load() != 1 {
		t.Fatalf("loads = %d, want one for 8 concurrent callers of the same key", loads.Load())
	}
	for i, v := range results {
		if v != 42 {
			t.Fatalf("caller %d got %d, want 42", i, v)
		}
	}

	// A success is cached for the TTL, then loaded again.
	if _, err := c.Load(context.Background(), "k", time.Minute, load); err != nil || loads.Load() != 1 {
		t.Fatalf("a cached Load ran the loader again: loads=%d err=%v", loads.Load(), err)
	}
	mu.Lock()
	now = now.Add(time.Minute + time.Second)
	mu.Unlock()
	if _, err := c.Load(context.Background(), "k", time.Minute, load); err != nil || loads.Load() != 2 {
		t.Fatalf("Load after the TTL: loads=%d err=%v, want a second load", loads.Load(), err)
	}
}

func TestTTLCacheLoadNeverCachesAnError(t *testing.T) {
	c := NewTTLCache[int]()
	boom := errors.New("upstream down")
	if _, err := c.Load(context.Background(), "k", time.Minute, func(context.Context) (int, error) { return 0, boom }); !errors.Is(err, boom) {
		t.Fatalf("Load error = %v, want the loader's", err)
	}
	if v, err := c.Load(context.Background(), "k", time.Minute, func(context.Context) (int, error) { return 7, nil }); err != nil || v != 7 {
		t.Fatalf("Load after the failure = %v/%v, want a fresh successful load", v, err)
	}
}

// A caller that missed the cache while another's load ran, and reaches the
// flight only after that load ended, takes the value it cached: one load in
// all (w36/061). An eviction between the two leaves nothing to take, so it
// loads again.
func TestTTLCacheLateMissTakesTheValueJustCachedUnlessEvicted(t *testing.T) {
	evictions := map[string]func(*TTLCache[int]){
		"none":        nil,
		"Delete":      func(c *TTLCache[int]) { c.Delete("k") },
		"DeleteIf":    func(c *TTLCache[int]) { c.DeleteIf(func(v int) bool { return v == 42 }) },
		"DeleteKeyIf": func(c *TTLCache[int]) { c.DeleteKeyIf(func(k string) bool { return k == "k" }) },
	}
	for name, evict := range evictions {
		t.Run(name, func(t *testing.T) {
			c := NewTTLCache[int]()
			var loads atomic.Int32
			load := func(context.Context) (int, error) { return 40 + int(loads.Add(1)), nil }
			if v, err := c.Load(context.Background(), "k", time.Minute, load); err != nil || v != 41 {
				t.Fatalf("first Load = %d, %v", v, err)
			}
			want, wantLoads := 41, int32(1)
			if evict != nil {
				c.Put("k", 42, time.Now().Add(time.Minute)) // what the eviction matches
				evict(c)
				want, wantLoads = 42, 2
			}
			// The late caller, past its miss.
			v, err := c.loadMissed(context.Background(), "k", time.Minute, load)
			if err != nil || v != want || loads.Load() != wantLoads {
				t.Fatalf("late caller got %d (%v) after %d loads, want %d after %d", v, err, loads.Load(), want, wantLoads)
			}
		})
	}
}

// An eviction while a load runs keeps that load's value out of the cache: its
// callers get it, and the next caller loads again, so a revocation is never
// undone by a load that began before it.
func TestTTLCacheEvictionDuringALoadKeepsItsValueOut(t *testing.T) {
	for name, evict := range map[string]func(*TTLCache[int]){
		"Delete":      func(c *TTLCache[int]) { c.Delete("k") },
		"DeleteIf":    func(c *TTLCache[int]) { c.DeleteIf(func(int) bool { return true }) },
		"DeleteKeyIf": func(c *TTLCache[int]) { c.DeleteKeyIf(func(string) bool { return true }) },
	} {
		t.Run(name, func(t *testing.T) {
			c := NewTTLCache[int]()
			entered, release := make(chan struct{}), make(chan struct{})
			done := make(chan int, 1)
			go func() {
				v, _ := c.Load(context.Background(), "k", time.Minute, func(context.Context) (int, error) {
					close(entered)
					<-release
					return 1, nil
				})
				done <- v
			}()
			<-entered
			evict(c)
			close(release)
			if v := <-done; v != 1 {
				t.Fatalf("the load's caller got %d, want its value 1", v)
			}
			if v, ok := c.Get("k"); ok {
				t.Fatalf("the cache holds %d from a load the eviction overtook", v)
			}
			if v, err := c.Load(context.Background(), "k", time.Minute, func(context.Context) (int, error) { return 2, nil }); err != nil || v != 2 {
				t.Fatalf("the next Load = %d, %v, want a load of its own", v, err)
			}
		})
	}
}

// A caller arriving after an eviction, while the overtaken load still runs,
// does not join that flight: it loads afresh and its value is the one cached.
// The overtaken load's own caller keeps its answer, and its value caches
// nothing — not under the fresh load's value either.
func TestTTLCacheCallerAfterEvictionDuringALoadLoadsAfresh(t *testing.T) {
	for name, evict := range map[string]func(*TTLCache[int]){
		"Delete":      func(c *TTLCache[int]) { c.Delete("k") },
		"DeleteIf":    func(c *TTLCache[int]) { c.DeleteIf(func(int) bool { return true }) },
		"DeleteKeyIf": func(c *TTLCache[int]) { c.DeleteKeyIf(func(string) bool { return true }) },
	} {
		t.Run(name, func(t *testing.T) {
			c := NewTTLCache[int]()
			entered, release := make(chan struct{}), make(chan struct{})
			first := make(chan int, 1)
			go func() {
				v, _ := c.Load(context.Background(), "k", time.Minute, func(context.Context) (int, error) {
					close(entered)
					<-release
					return 1, nil
				})
				first <- v
			}()
			<-entered
			evict(c)
			second := make(chan int, 1)
			go func() {
				v, _ := c.Load(context.Background(), "k", time.Minute, func(context.Context) (int, error) { return 2, nil })
				second <- v
			}()
			select {
			case v := <-second:
				if v != 2 {
					t.Fatalf("the post-eviction caller got %d, want its own load's 2", v)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("the post-eviction caller joined the overtaken flight instead of loading afresh")
			}
			close(release)
			if v := <-first; v != 1 {
				t.Fatalf("the overtaken load's caller got %d, want its value 1", v)
			}
			if v, ok := c.Get("k"); !ok || v != 2 {
				t.Fatalf("Get(k) = %d, %v after both loads, want the fresh load's 2", v, ok)
			}
		})
	}
}

// An eviction of another key while a load runs leaves that load's value to
// the cache: the sandbox ports proxy deletes and reloads each open port's key
// every 2 s, side by side, and a cache-wide guard cached almost none of them.
func TestTTLCacheEvictionOfAnotherKeyDuringALoadKeepsItsValue(t *testing.T) {
	for name, evict := range map[string]func(*TTLCache[int]){
		"Delete":      func(c *TTLCache[int]) { c.Delete("other") },
		"DeleteKeyIf": func(c *TTLCache[int]) { c.DeleteKeyIf(func(k string) bool { return k == "other" }) },
	} {
		t.Run(name, func(t *testing.T) {
			c := NewTTLCache[int]()
			entered, release := make(chan struct{}), make(chan struct{})
			done := make(chan struct{})
			go func() {
				defer close(done)
				_, _ = c.Load(context.Background(), "k", time.Minute, func(context.Context) (int, error) {
					close(entered)
					<-release
					return 1, nil
				})
			}()
			<-entered
			evict(c)
			close(release)
			<-done
			if v, ok := c.Get("k"); !ok || v != 1 {
				t.Fatalf("Get(k) = %d, %v after an eviction of another key during its load, want the load's 1", v, ok)
			}
		})
	}
}

// One caller giving up must not fail the callers sharing its flight: the load
// runs detached from every caller's context, and the one whose own context
// ended returns promptly with its own error.
func TestSingleFlightOneCallersCancellationDoesNotFailTheOthers(t *testing.T) {
	c := NewTTLCache[int]()
	release := make(chan struct{})
	var loads atomic.Int32
	var sawCancel atomic.Bool
	load := func(ctx context.Context) (int, error) {
		loads.Add(1)
		<-release
		sawCancel.Store(ctx.Err() != nil)
		return 9, nil
	}

	cancelled, cancel := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() { _, err := c.Load(cancelled, "k", time.Minute, load); first <- err }()
	for loads.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	second := make(chan int, 1)
	go func() {
		v, _ := c.Load(context.Background(), "k", time.Minute, load)
		second <- v
	}()
	time.Sleep(20 * time.Millisecond)

	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatalf("the cancelled caller = %v, want context.Canceled without waiting for the load", err)
	}
	close(release)
	if v := <-second; v != 9 {
		t.Fatalf("the other caller = %d, want the shared load's 9", v)
	}
	if sawCancel.Load() {
		t.Fatal("the loader saw a cancelled context: it must run detached from its callers")
	}
	if loads.Load() != 1 {
		t.Fatalf("loads = %d, want 1", loads.Load())
	}
}
