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

package staticserver

import "sync"

// cache is a byte-budgeted in-memory object cache. Keys are Site.cacheKey:
// the App's UID, then "<appID>/<revision>/<path>". Within one App a revision
// prefix is immutable, so an entry is never stale and needs no TTL (a new
// deploy is a new revision => a new key); the UID keeps a site recreated under
// the same name, whose revisions restart at rev-1, off its predecessor's
// entries (w8/146).
// When an insert would exceed the budget, entries are evicted (in map order,
// which Go randomizes) until it fits, then the object is stored if it fits at
// all. A single object larger than the whole budget is served but not cached.
//
// Negative entries (Object.negative: a confirmed miss, or encoding.go's
// "incompressible" marker) have their own small per-site budget and only ever
// displace other negative entries; a real object may displace them to fit. A
// flood of unique missing paths therefore cannot push real objects out.
type cache struct {
	mu             sync.Mutex
	budget         int64
	perSiteBudget  int64
	negativeBudget int64 // per-site share for negative entries (about 3000), inside perSiteBudget
	used           int64
	siteUsed       map[string]int64
	siteNegUsed    map[string]int64
	entrySites     map[string]string
	entries        map[string]Object
	negatives      int // how many of entries are negative
	// metrics, when set, reads the budget used and the entries after each
	// change, and counts evictions.
	metrics *Metrics
}

// entryOverhead is the fixed per-entry allocation charged on top of the body:
// the key and content-type strings, the two map slots, and the Object struct.
// Without it a zero-byte body would cost nothing to cache, and a tenant could
// publish millions of empty files and warm them into entries that never
// trigger eviction — the byte budget would read as unexhausted while the
// metadata alone grows the shared server toward its memory limit
// (codex-security round 12, finding 2).
const entryOverhead = 256

// entryCharge is the budget cost of caching obj under key: retained body
// capacity plus the entry's own metadata. It is the ONE cost model — put and
// evictOne share it — so an entry is always released for exactly what it was
// charged. Capacity (not length) is charged because the body comes from
// io.ReadAll, whose final slice can carry up to ~2x its length in spare
// capacity that stays allocated while the entry lives.
func entryCharge(key string, obj Object) int64 {
	return int64(cap(obj.Body)) + int64(len(key)) + int64(len(obj.ContentType)) + int64(len(obj.etag)) + int64(len(obj.StoreETag)) + entryOverhead
}

func newCache(budget int64) *cache {
	perSiteBudget := min(budget, 32<<20)
	return &cache{
		budget:         budget,
		perSiteBudget:  perSiteBudget,
		negativeBudget: min(perSiteBudget/8, 1<<20),
		siteUsed:       map[string]int64{},
		siteNegUsed:    map[string]int64{},
		entrySites:     map[string]string{},
		entries:        map[string]Object{},
	}
}

func (c *cache) get(key string) (Object, bool) {
	if c == nil || c.budget <= 0 {
		return Object{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	obj, ok := c.entries[key]
	return obj, ok
}

func (c *cache) put(site, key string, obj Object) {
	if c == nil || c.budget <= 0 {
		return
	}
	size := entryCharge(key, obj)
	if size > c.budget || size > c.perSiteBudget {
		return // too big to cache; served uncached
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[key]; exists {
		return
	}
	// Under the lock, after whatever this put evicted or stored.
	defer func() { c.metrics.cacheState(c.used, len(c.entries)-c.negatives, c.negatives) }()
	if obj.negative {
		if size > c.negativeBudget {
			return
		}
		// Only this site's negative entries may make room, and only up to its
		// negative share; past the site or global budget the miss is not cached.
		for c.siteNegUsed[site]+size > c.negativeBudget {
			if !c.evictOne(site, true) {
				return
			}
		}
		if c.siteUsed[site]+size > c.perSiteBudget || c.used+size > c.budget {
			return
		}
	} else {
		for c.siteUsed[site]+size > c.perSiteBudget {
			if !c.evictOne(site, false) {
				return
			}
		}
		for c.used+size > c.budget {
			if !c.evictOne("", false) {
				return
			}
		}
	}
	c.entries[key] = obj
	c.used += size
	c.siteUsed[site] += size
	if obj.negative {
		c.siteNegUsed[site] += size
		c.negatives++
	}
	c.entrySites[key] = site
}

// evictOne removes one entry, restricted to site when non-empty and to negative
// entries when negativeOnly (the caller knows one exists, so the scan ends).
func (c *cache) evictOne(site string, negativeOnly bool) bool {
	for key, obj := range c.entries {
		if negativeOnly && !obj.negative {
			continue
		}
		entrySite := c.entrySites[key]
		if site != "" && entrySite != site {
			continue
		}
		size := entryCharge(key, obj)
		delete(c.entries, key)
		delete(c.entrySites, key)
		c.used -= size
		release(c.siteUsed, entrySite, size)
		if obj.negative {
			release(c.siteNegUsed, entrySite, size)
			c.negatives--
		}
		c.metrics.cacheEvicted(obj.negative)
		return true
	}
	return false
}

// release subtracts size from m[site], dropping the key at zero.
func release(m map[string]int64, site string, size int64) {
	if m[site] <= size {
		delete(m, site)
		return
	}
	m[site] -= size
}
