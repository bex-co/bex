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

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
)

// cache is a byte-budgeted object cache. Keys are Site.cacheKey: the App's
// UID, then "<appID>/<revision>/<path>". Within one App a revision prefix is
// immutable, so an entry is never stale and needs no TTL (a new deploy is a
// new revision => a new key), but for a late manifest until the last one is
// there (Object.expires), which the next one read replaces; the UID keeps a site recreated under the same
// name, whose revisions restart at rev-1, off its predecessor's entries
// (w8/146). When an insert would exceed a budget, the least recently used
// entries are evicted until it fits, then the object is stored if it fits at
// all. A single object larger than a budget is served but not cached. Every
// entry is on the cache's own recency list and its site's, so an eviction
// costs O(1) whichever budget asks for it (w37/m1135).
//
// Negative entries (Object.negative: a confirmed miss, or encoding.go's
// "incompressible" marker) have their own small per-site budget and only ever
// displace other negative entries, through their site's list of them; a real
// object may displace them to fit. A flood of unique missing paths therefore
// cannot push real objects out.
//
// Bodies are held in memory, or, with a directory (newDiskCache), in files
// under it (w37/m1135). The in-memory budget then holds only each entry's
// metadata, its index, and the files have a budget of their own, charged by
// the 4 KiB blocks they occupy. A file is written before its entry is listed,
// and a request that finds the entry holds it as a reader while its file is
// open: an eviction then leaves the file, and its charges, in place until the
// last reader closes it (release). So an eviction never fails a response
// reading the file, and the files never hold more than their budget.
// Negative entries and a streamed object's metadata never have a file, so a
// flood of unique missing paths creates none.
type cache struct {
	mu sync.Mutex
	// budget bounds the bytes the cache holds in memory, perSiteBudget one
	// site's share of it, and negativeBudget a site's share for negative
	// entries (about 3000), inside perSiteBudget.
	budget         int64
	perSiteBudget  int64
	negativeBudget int64
	used           int64
	// dir, when set, holds as files the bodies of entries that are neither
	// negative nor streamed. diskBudget bounds the blocks the files occupy and
	// perSiteDiskBudget a site's share.
	dir               string
	diskBudget        int64
	perSiteDiskBudget int64
	diskUsed          int64
	entries           map[string]*cacheEntry
	sites             map[string]*siteCache
	lru               lruList
	negatives         int // how many of entries are negative
	files             int // how many of entries have a file
	seq               uint64
	// metrics, when set, reads the budgets used and the entries after each
	// change, and counts evictions and disk errors.
	metrics *Metrics
	// loggedDiskError is when a disk error was last logged (UnixNano).
	loggedDiskError atomic.Int64
}

// entryOverhead is the fixed per-entry allocation charged on top of the body:
// the key and content-type strings, the map slot, the entry with its three
// list links and the Object it holds (TestTheIndexChargeCoversItsMemory).
// Without it a zero-byte body would cost nothing to cache, and a tenant could
// publish millions of empty files and warm them into entries that never
// trigger eviction — the byte budget would read as unexhausted while the
// metadata alone grows the shared server toward its memory limit
// (codex-security round 12, finding 2).
const entryOverhead = 352

// fileEntryOverhead is what an entry whose body is a file adds to its
// in-memory charge: the file's path.
const fileEntryOverhead = 64

// fileBlock is the filesystem block a file's charge rounds up to, so many
// small files cannot outgrow the directory's size limit by the space each
// one's last block leaves unused.
const fileBlock = 4 << 10

// One site's share of the in-memory budget, and of the disk budget.
const (
	defaultMaxSiteCacheBytes = 32 << 20
	defaultMaxSiteDiskBytes  = 512 << 20
)

// entryCharge is the in-memory cost of an entry holding obj under key:
// retained body capacity plus the entry's own metadata. Capacity (not length)
// is charged because a body read whole can carry spare capacity that stays
// allocated while the entry lives. newEntry adds what a filed entry costs.
func entryCharge(key string, obj Object) int64 {
	charge := int64(cap(obj.Body)) + int64(len(key)) + int64(len(obj.ContentType)) + int64(len(obj.etag)) + int64(len(obj.StoreETag)) + entryOverhead
	if obj.manifest != nil {
		charge += obj.manifest.Charge()
	}
	return charge
}

// fileCharge is the disk cost of a file of n bytes: its blocks, one at least.
func fileCharge(n int64) int64 {
	return max(1, (n+fileBlock-1)/fileBlock) * fileBlock
}

// cacheEntry is one cached object. Its obj holds no Body when the body is
// the file at file.
type cacheEntry struct {
	key  string
	site *siteCache
	obj  Object
	file string
	// ram and disk are what the entry is charged in memory and on disk,
	// from when its room is reserved until it is freed.
	ram, disk int64
	// readers counts the requests holding the entry's file open, and
	// evicted marks an entry no longer listed whose file they still hold.
	readers int32
	evicted bool
	links   [lruLists]lruLinks
}

// siteCache is one site's share of the cache: what its entries are charged,
// and its recency lists.
type siteCache struct {
	name                    string
	used, negUsed, diskUsed int64
	lru, negatives          lruList
}

// The recency lists an entry is on, by the index of its links in them.
const (
	linkAll      = iota // the cache's
	linkSite            // its site's
	linkNegative        // its site's negative entries
	lruLists
)

type lruLinks struct{ prev, next *cacheEntry }

// lruList is a doubly linked list of entries through their links[which],
// most recently used at front.
type lruList struct {
	which       int
	front, back *cacheEntry
}

func (l *lruList) pushFront(e *cacheEntry) {
	ln := &e.links[l.which]
	ln.prev, ln.next = nil, l.front
	if l.front != nil {
		l.front.links[l.which].prev = e
	} else {
		l.back = e
	}
	l.front = e
}

func (l *lruList) remove(e *cacheEntry) {
	ln := &e.links[l.which]
	if ln.prev != nil {
		ln.prev.links[l.which].next = ln.next
	} else {
		l.front = ln.next
	}
	if ln.next != nil {
		ln.next.links[l.which].prev = ln.prev
	} else {
		l.back = ln.prev
	}
	*ln = lruLinks{}
}

func (l *lruList) touch(e *cacheEntry) {
	if l.front != e {
		l.remove(e)
		l.pushFront(e)
	}
}

// newCache builds a cache holding its bodies in memory within budget bytes.
func newCache(budget int64) *cache {
	perSiteBudget := min(budget, defaultMaxSiteCacheBytes)
	return &cache{
		budget:         budget,
		perSiteBudget:  perSiteBudget,
		negativeBudget: min(perSiteBudget/8, 1<<20),
		entries:        map[string]*cacheEntry{},
		sites:          map[string]*siteCache{},
		lru:            lruList{which: linkAll},
	}
}

// fileShards is how many directories the files are spread over: one level,
// named by two hex digits. A second level would add up to 65,536
// directories, whose blocks the file charges do not count.
const fileShards = 256

// newDiskCache builds a cache holding its bodies as files under dir within
// diskBytes, and its index in memory within indexBytes. It empties dir
// first: files a previous run left there have no index to name them.
func newDiskCache(dir string, diskBytes, indexBytes int64) (*cache, error) {
	if dir == "" || diskBytes <= 0 {
		return nil, errors.New("staticserver: a disk cache needs a directory and a byte budget")
	}
	if err := cachepolicy.EmptyDir(dir); err != nil {
		return nil, err
	}
	for i := range fileShards {
		if err := os.Mkdir(filepath.Join(dir, fmt.Sprintf("%02x", i)), 0o700); err != nil {
			return nil, err
		}
	}
	c := newCache(indexBytes)
	c.dir, c.diskBudget, c.perSiteDiskBudget = dir, diskBytes, min(diskBytes, defaultMaxSiteDiskBytes)
	return c, nil
}

// newEntry is obj as an entry under key, with what it is charged: in memory
// its metadata, and its body unless the body is filed; on disk its file's
// blocks. A manifest is held in memory, where each lookup reads it.
func (c *cache) newEntry(key string, obj Object) *cacheEntry {
	e := &cacheEntry{key: key, obj: obj}
	if c.dir != "" && obj.Open == nil && !obj.negative && obj.manifest == nil {
		e.obj.Body, e.obj.Size = nil, int64(len(obj.Body))
		e.disk = fileCharge(e.obj.Size)
		e.ram = fileEntryOverhead
	}
	e.ram += entryCharge(key, e.obj)
	return e
}

// get returns the entry under key, as most recently used. An entry with a
// file comes back with the file open (Object.file), which the caller closes.
func (c *cache) get(key string) (Object, bool) {
	if c == nil || c.budget <= 0 {
		return Object{}, false
	}
	c.mu.Lock()
	e := c.entries[key]
	if e == nil {
		c.mu.Unlock()
		return Object{}, false
	}
	c.touch(e)
	obj := e.obj
	if e.file == "" {
		c.mu.Unlock()
		return obj, true
	}
	// Opened outside the lock: as a reader the request keeps the file in
	// place until it closes it.
	e.readers++
	c.mu.Unlock()
	f, err := os.Open(e.file)
	if err != nil {
		// Gone or unreadable: drop the entry, so the object is fetched and
		// filed again.
		c.diskError(diskOpen, err)
		c.release(e, true)
		return Object{}, false
	}
	obj.file = &cachedFile{File: f, c: c, e: e}
	return obj, true
}

// manifestBudget is the most a revision's manifest may cost the cache
// (staticmanifest.Index.Charge): a quarter of its site's share, within
// staticmanifest.MaxBytes, so a site's manifest leaves room for its objects. It is
// 0 when the cache keeps nothing, and no manifest is read then: each would be
// read again for every miss.
func (c *cache) manifestBudget() int64 {
	return min(staticmanifest.MaxBytes, c.perSiteBudget/4)
}

// over reports whether o has to be asked for again.
func (o Object) over(now time.Time) bool { return !o.expires.IsZero() && !now.Before(o.expires) }

// has reports whether key is cached and still holds, without opening its file.
func (c *cache) has(key string) bool {
	if c == nil || c.budget <= 0 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[key]
	return e != nil && !e.obj.over(time.Now())
}

func (c *cache) put(site, key string, obj Object) {
	if c == nil || c.budget <= 0 {
		return
	}
	// Each site's share is within its budget, so a site's share bounds both.
	e := c.newEntry(key, obj)
	if e.ram > c.perSiteBudget || e.disk > c.perSiteDiskBudget || obj.negative && e.ram > c.negativeBudget {
		return // too big to cache; served uncached
	}
	if name, ok := c.reserve(site, e); ok && name != "" {
		c.commit(e, name, writeFile(name, obj.Body))
	}
}

// reserve makes room for e and charges it to site. An entry held in memory is
// listed at once; a filed one gets the name of the file to write, and its
// room is held until commit lists it, so it can be found only once its file
// is whole.
func (c *cache) reserve(site string, e *cacheEntry) (name string, ok bool) {
	var removed []string
	defer func() { removeFiles(removed) }() // once unlocked
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.report()
	if old := c.entries[e.key]; old != nil {
		if !old.obj.over(time.Now()) {
			return "", false
		}
		c.evict(old, &removed)
	}
	if !c.makeRoom(site, e, &removed) {
		return "", false
	}
	c.charge(site, e)
	if e.disk == 0 {
		c.link(e)
		return "", true
	}
	c.seq++
	return filepath.Join(c.dir, fmt.Sprintf("%02x", c.seq%fileShards), fmt.Sprintf("%x", c.seq)), true
}

// commit lists e once its file is written to name, or gives its room back
// when the write failed or the key was cached meanwhile.
func (c *cache) commit(e *cacheEntry, name string, err error) {
	var removed []string
	defer func() { removeFiles(removed) }()
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.report()
	switch {
	case err != nil:
		c.uncharge(e)
		c.diskError(diskWrite, err)
	case c.entries[e.key] != nil:
		c.uncharge(e)
		removed = append(removed, name)
	default:
		e.file = name
		c.link(e)
	}
}

// makeRoom evicts the least recently used entries until e fits: a negative
// entry displaces only its site's negative entries, and never past the
// site's or the cache's budget; any other entry displaces its site's
// entries until its site's shares have room, then anyone's. The files it
// frees are added to removed, for the caller to remove once it has unlocked.
// It reports whether e fits.
func (c *cache) makeRoom(site string, e *cacheEntry, removed *[]string) bool {
	if e.obj.negative {
		for s := c.sites[site]; s != nil && s.negUsed+e.ram > c.negativeBudget; {
			c.evictLRU(s.negatives.back, removed)
		}
		var siteUsed int64
		if s := c.sites[site]; s != nil {
			siteUsed = s.used
		}
		return siteUsed+e.ram <= c.perSiteBudget && c.used+e.ram <= c.budget
	}
	for s := c.sites[site]; s != nil && (s.used+e.ram > c.perSiteBudget || s.diskUsed+e.disk > c.perSiteDiskBudget); {
		if s.lru.back == nil {
			return false // the rest is files being written or still read
		}
		c.evictLRU(s.lru.back, removed)
	}
	for c.used+e.ram > c.budget || c.diskUsed+e.disk > c.diskBudget {
		if c.lru.back == nil {
			return false
		}
		c.evictLRU(c.lru.back, removed)
	}
	return true
}

// evictLRU is evict, counted, of the entry a budget's recency list ends with.
func (c *cache) evictLRU(e *cacheEntry, removed *[]string) {
	c.evict(e, removed)
	c.metrics.cacheEvicted(e.obj.negative)
}

// evict unlists e. Its charges are given back and its file removed now or,
// while a request reads the file, once the last one closes it (release).
func (c *cache) evict(e *cacheEntry, removed *[]string) {
	c.unlink(e)
	e.evicted = true
	if e.readers == 0 {
		c.free(e, removed)
	}
}

func (c *cache) free(e *cacheEntry, removed *[]string) {
	c.uncharge(e)
	if e.file != "" {
		*removed = append(*removed, e.file)
	}
}

// release ends one request's hold on e's file. drop evicts e too: its file
// could not be opened.
func (c *cache) release(e *cacheEntry, drop bool) {
	var removed []string
	defer func() { removeFiles(removed) }()
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.report()
	e.readers--
	switch {
	case drop && !e.evicted:
		c.evict(e, &removed)
	case e.evicted && e.readers == 0:
		c.free(e, &removed)
	}
}

// charge adds e's charges to the budgets, site's included.
func (c *cache) charge(site string, e *cacheEntry) {
	s := c.sites[site]
	if s == nil {
		s = &siteCache{name: site, lru: lruList{which: linkSite}, negatives: lruList{which: linkNegative}}
		c.sites[site] = s
	}
	e.site = s
	c.used += e.ram
	c.diskUsed += e.disk
	s.used += e.ram
	s.diskUsed += e.disk
	if e.obj.negative {
		s.negUsed += e.ram
	}
}

// uncharge takes e's charges back, dropping a site left with none: every
// entry costs some memory, so such a site holds nothing.
func (c *cache) uncharge(e *cacheEntry) {
	s := e.site
	c.used -= e.ram
	c.diskUsed -= e.disk
	s.used -= e.ram
	s.diskUsed -= e.disk
	if e.obj.negative {
		s.negUsed -= e.ram
	}
	if s.used == 0 {
		delete(c.sites, s.name)
	}
}

// link lists a charged e, as most recently used.
func (c *cache) link(e *cacheEntry) {
	c.entries[e.key] = e
	c.lru.pushFront(e)
	e.site.lru.pushFront(e)
	if e.obj.negative {
		e.site.negatives.pushFront(e)
		c.negatives++
	}
	if e.file != "" {
		c.files++
	}
}

func (c *cache) unlink(e *cacheEntry) {
	delete(c.entries, e.key)
	c.lru.remove(e)
	e.site.lru.remove(e)
	if e.obj.negative {
		e.site.negatives.remove(e)
		c.negatives--
	}
	if e.file != "" {
		c.files--
	}
}

func (c *cache) touch(e *cacheEntry) {
	c.lru.touch(e)
	e.site.lru.touch(e)
	if e.obj.negative {
		e.site.negatives.touch(e)
	}
}

// report hands the metrics what the cache holds, under the lock.
func (c *cache) report() {
	c.metrics.cacheState(cacheCounts{
		bytes: c.used, diskBytes: c.diskUsed,
		positive: len(c.entries) - c.negatives, negative: c.negatives, files: c.files,
	})
}

// writeFile writes body to a new file at name.
func writeFile(name string, body []byte) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}

func removeFiles(names []string) {
	for _, name := range names {
		_ = os.Remove(name)
	}
}

// diskErrorLogEvery is how often a failing disk is logged: each failure is
// counted, and served uncached.
const diskErrorLogEvery = time.Minute

func (c *cache) diskError(op diskOp, err error) {
	c.metrics.cacheDiskError(op)
	now, last := time.Now().UnixNano(), c.loggedDiskError.Load()
	if now-last < int64(diskErrorLogEvery) || !c.loggedDiskError.CompareAndSwap(last, now) {
		return
	}
	log.Log.WithName("staticserver").Error(err, "object cache file "+string(op)+" failed; serving uncached", "dir", c.dir)
}

// cachedFile is a cached body's file, open for one request: closing it ends
// the request's hold on the entry (cache.release).
type cachedFile struct {
	*os.File
	c    *cache
	e    *cacheEntry
	once sync.Once
}

func (f *cachedFile) Close() (err error) {
	f.once.Do(func() {
		err = f.File.Close()
		f.c.release(f.e, false)
	})
	return err
}

// requestFiles holds the cached files one request opened (Handler.cached),
// which it closes once the request is answered.
type requestFiles struct {
	mu    sync.Mutex
	files []*cachedFile
}

type requestFilesKey struct{}

func withRequestFiles(ctx context.Context, files *requestFiles) context.Context {
	return context.WithValue(ctx, requestFilesKey{}, files)
}

func (f *requestFiles) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, file := range f.files {
		_ = file.Close()
	}
	f.files = nil
}

// cached is the cache's entry under key, read for the request ctx belongs
// to: a file it opens stays open until that request is answered. Outside a
// request nothing would close it, so a filed entry reads as a miss there.
func (h *Handler) cached(ctx context.Context, key string) (Object, bool) {
	obj, ok := h.cache.get(key)
	if obj.file == nil {
		return obj, ok
	}
	files, _ := ctx.Value(requestFilesKey{}).(*requestFiles)
	if files == nil {
		_ = obj.file.Close()
		return Object{}, false
	}
	files.mu.Lock()
	files.files = append(files.files, obj.file)
	files.mu.Unlock()
	return obj, true
}

// errCachedMeanwhile is what a shared fetch or encode answers when the object
// it was started for was cached since its caller looked (cachedOrShared).
var errCachedMeanwhile = errors.New("staticserver: cached since the lookup")

// cachedOrShared is key's cache entry, read for this request, else what miss
// answers: a fetch or an encode shared by the requests that miss key at once.
// recheck asks miss to look first for an entry cached since this request's
// lookup, which it answers errCachedMeanwhile: each request then reads the
// entry from the cache itself, since a file the cache opens belongs to one
// request. Only the first try rechecks, so a key evicted just after it was
// cached costs one more miss, and a third finding it gone gives up with
// errCachedMeanwhile.
func (h *Handler) cachedOrShared(ctx context.Context, key string, miss func(recheck bool) (Object, error)) (obj Object, hit bool, err error) {
	for try := range 3 {
		if obj, ok := h.cached(ctx, key); ok && !obj.over(time.Now()) {
			return obj, true, nil
		}
		if obj, err = miss(try == 0); !errors.Is(err, errCachedMeanwhile) {
			return obj, false, err
		}
	}
	return Object{}, false, err
}

// errCacheRead is a filed body that could not be read: its request is
// answered, and nothing derived from it is cached.
var errCacheRead = errors.New("staticserver: cached file read failed")

// fileBody reads a cached body from its file, keeping the first read error,
// a file that ends before the body's length included: a response whose file
// failed part way is aborted (abortOnReadError) rather than ended as if whole.
type fileBody struct {
	*io.SectionReader
	err error
}

func (b *fileBody) Read(p []byte) (int, error) {
	n, err := b.SectionReader.Read(p)
	if err == io.EOF {
		if at, _ := b.Seek(0, io.SeekCurrent); at < b.Size() {
			err = io.ErrUnexpectedEOF
		}
	}
	if err != nil && err != io.EOF && b.err == nil {
		b.err = err
	}
	return n, err
}

// readFailed reports whether rd, a body's reader, failed to read its file.
func readFailed(rd io.Reader) bool {
	fb, ok := rd.(*fileBody)
	return ok && fb.err != nil
}
