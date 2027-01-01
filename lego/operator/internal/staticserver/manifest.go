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
	"sync"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
)

// Revision manifests (w37/m1137, ADR029 § Revision manifest). A request the
// site has no file for used to cost a store request for each object it could
// have been: an SPA deep link asked for the path, path.html and
// path/index.html before its rewrite, a miss asked for 404.html, and a large
// file asked for each stored variant. The publish now writes the list of the
// revision's files and stored variants, with their sizes, beside the
// revision, and the server reads it once per revision: a name it does not
// list is a miss with no store request and no negative cache entry, and a
// file it lists past maxOriginObjectBytes is read by its metadata alone
// (headOrigin), so no body is started and dropped.
//
// It is an optimization, never a source of truth for what exists. A revision
// published before it, or whose manifest is missing, unreadable or past its
// bound, is served as before, every candidate asked of the store.
//
// Package staticmanifest is the contract both sides share, beside where the
// manifest lives (identity.StaticManifestKey): what the publish writes and how
// it is read. This file is the server's use of it.

// parseManifest is staticmanifest.Parse for a fetch: what the manifest
// decompresses into is reserved from the fetch's byte budget
// (reserveFetchBytes), as a body is.
func parseManifest(ctx context.Context, gz []byte, budget int64) (*staticmanifest.Index, error) {
	m, err := staticmanifest.Parse(gz, budget, func(n int64) bool { return reserveFetchBytes(ctx, n) })
	if errors.Is(err, staticmanifest.ErrNoRoom) {
		return nil, ErrOverloaded
	}
	return m, err
}

// manifestKey is the store key of the manifest of the revision s serves.
func (s Site) manifestKey() string {
	return identity.StaticManifestKey(s.revisionPrefix())
}

// UseManifests makes h read each revision's manifest before it asks the
// store for an object of the revision, and returns h. It needs a cache to
// keep them in: without one h asks for every object, as before.
func (h *Handler) UseManifests() *Handler {
	h.manifests = true
	return h
}

// unlisted is a name the revision's manifest does not list: a miss, answered
// without a store request and never cached, so a scan of random paths leaves
// no negative entries behind.
var unlisted = missing

// listed is what the manifest of site's revision says of name
// (staticmanifest.Name): whether the store may hold it, and the size it lists,
// -1 when there is no manifest to ask. A form of an image left to the pass after
// the deploy is listed by the late manifest, once there is one.
func (h *Handler) listed(ctx context.Context, site Site, name string) (size int64, ok bool) {
	first := h.manifestOf(ctx, site)
	if first.manifest == nil {
		return -1, true
	}
	size, ok = first.manifest.Size(name)
	if !ok && first.manifest.FormOfImageLeft(name) {
		if late := h.lateManifestOf(ctx, site, first); late != nil {
			size, ok = late.Size(name)
		}
	}
	return size, ok
}

// manifestOf is the manifest of the revision site serves (readManifest), read
// once through the cache, the fetch gate and the singleflight like an object,
// or an Object without one when there is none to use. A revision with none, or
// an unreadable one, is cached as a miss for good; a fetch that failed or was
// shed is not, so the next request asks again, and this one is served without
// it (manifestRead).
func (h *Handler) manifestOf(ctx context.Context, site Site) Object {
	budget := h.cache.manifestBudget()
	if !h.manifests || budget <= 0 {
		return Object{}
	}
	ask := func() Object {
		obj, _ := h.readManifest(ctx, site, site.manifestKey(), budget, missing)
		return obj
	}
	if read, _ := ctx.Value(manifestReadKey{}).(*manifestRead); read != nil {
		read.mu.Lock()
		defer read.mu.Unlock()
		if !read.done {
			read.obj, read.done = ask(), true
		}
		return read.obj
	}
	return ask()
}

// manifestRead is one request's answer from manifestOf: the lookups a request
// makes (a deep link's three candidates, its rewrite and its 404.html) ask
// once for a manifest that could not be read, not once each.
type manifestRead struct {
	mu   sync.Mutex
	done bool
	obj  Object
}

type manifestReadKey struct{}

// withManifestRead gives the request ctx belongs to its manifestRead.
func (h *Handler) withManifestRead(ctx context.Context) context.Context {
	if !h.manifests {
		return ctx
	}
	return context.WithValue(ctx, manifestReadKey{}, &manifestRead{})
}

// readManifest reads the manifest at key, of site's revision, within budget: an
// Object with it and when the store got it. One that is not there reads as
// miss, and is cached so. One that is unreadable, or past budget, is cached as
// a miss for good. One that lists images as left holds for as long as miss does:
// a late manifest with any is not the last.
func (h *Handler) readManifest(ctx context.Context, site Site, key string, budget int64, miss Object) (Object, error) {
	read := storeRead{site: site, key: key, size: -1, miss: miss,
		finish: func(ctx context.Context, obj Object) (Object, error) {
			m, err := parseManifest(ctx, obj.Body, budget)
			switch {
			case errors.Is(err, ErrOverloaded):
				return Object{}, err
			case err != nil:
				return missing, nil
			}
			read := Object{manifest: m, LastModified: obj.LastModified}
			if m.HasImagesLeft() {
				read.expires = miss.expires
			}
			return read, nil
		}}
	obj, _, err := h.cachedOrShared(ctx, site.cacheKeyOf(key), func(recheck bool) (Object, error) { return h.fetchKey(ctx, read, recheck) })
	return obj, err
}

const (
	// lateManifestSoonest and lateManifestEvery bound how long the server goes by
	// a late manifest that is not there yet, or not the last, before it asks for
	// it again (lateManifestAgain).
	lateManifestSoonest = 3 * time.Second
	lateManifestEvery   = 30 * time.Second
	// lateManifestWait is the longest a request waits for that answer: the
	// image it is for is served without it, and may be in the cache already.
	lateManifestWait = time.Second
)

// lateManifestAgain is how long after a request found no late manifest, or one
// that is not the last, the server asks for it again, for a revision published
// age ago: a quarter of that.
// Most passes end seconds after their deploy, and a long one is found late by a
// part of the time it took.
func lateManifestAgain(age time.Duration) time.Duration {
	return min(max(age/4, lateManifestSoonest), lateManifestEvery)
}

// lateManifestOf is the late manifest of the revision site serves
// (w8-routine/m1003, ADR029 § Images left), or nil: the forms of the images left
// to the passes after the deploy, which its manifest, in first, lists. It is asked
// for only for such an image, by all requests together at most once every
// lateManifestAgain, or lateManifestEvery where the store failed or took too
// long, and once more when no pass that writes it can still be running
// (staticmanifest.LateWindow). The last one stays once read, as first does, and
// the two share one manifest's budget.
//
// Until there is another, the one read before holds (w8-routine/620), or an
// empty one cached in its place. Unlike a negative entry that always finds room,
// so a full cache does not have every request ask.
func (h *Handler) lateManifestOf(ctx context.Context, site Site, first Object) *staticmanifest.Index {
	key := identity.StaticLateManifestKey(site.revisionPrefix())
	held, ok := h.cache.get(site.cacheKeyOf(key))
	now := time.Now()
	switch {
	case ok && !held.over(now):
		return held.manifest
	case !ok:
		held = Object{manifest: &staticmanifest.Index{}}
	}
	held.expires = time.Time{}
	if age := now.Sub(first.LastModified); age < staticmanifest.LateWindow {
		held.expires = now.Add(lateManifestAgain(age))
	}
	waiting, cancel := context.WithTimeout(ctx, lateManifestWait)
	defer cancel()
	late, err := h.readManifest(waiting, site, key, h.cache.manifestBudget()-first.manifest.Charge(), held)
	if err == nil {
		return late.manifest
	}
	if ctx.Err() == nil {
		held.expires = time.Now().Add(lateManifestEvery)
		h.cache.put(site.AppID, site.cacheKeyOf(key), held)
	}
	return held.manifest
}
