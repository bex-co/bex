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
	"maps"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
)

// testLateKey is the store key of the test site's late manifest.
var testLateKey = identity.StaticLateManifestKey(testSite.revisionPrefix())

// leftObjects is a site published at the time published: the images at left,
// which its manifest lists as left, and done.png, which it does not.
func leftObjects(t *testing.T, published time.Time, left ...string) map[string]Object {
	t.Helper()
	objs := map[string]Object{}
	var m staticmanifest.Manifest
	for _, rel := range append([]string{"done.png"}, left...) {
		objs[key(rel)] = Object{Body: publishedImage, LastModified: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)}
		m.AddFile(rel, int64(len(publishedImage)))
	}
	for _, rel := range left {
		if !m.AddImageLeft(rel, int64(len(publishedImage))) {
			t.Fatalf("no room for %s", rel)
		}
	}
	objs[testManifestKey] = Object{Body: writeManifest(t, &m), LastModified: published}
	return objs
}

// storeLate stores both forms of the images at rels in origin, and the late
// manifest that lists them, as a pass that has ended does.
func storeLate(t *testing.T, origin *fakeOrigin, rels ...string) {
	t.Helper()
	storeLateLeaving(t, origin, nil, rels...)
}

// storeLateLeaving is storeLate for a pass that left the images at left to
// another.
func storeLateLeaving(t *testing.T, origin *fakeOrigin, left []string, rels ...string) {
	t.Helper()
	var m staticmanifest.Manifest
	for _, rel := range left {
		m.AddImageStillLeft(rel, int64(len(publishedImage)))
	}
	origin.mu.Lock()
	defer origin.mu.Unlock()
	for _, rel := range rels {
		for form, body := range map[string][]byte{staticmanifest.ImageWebP: webpImage, staticmanifest.ImageSmaller: smallerImage} {
			origin.objs[testSite.variantKeyFor(form, "/"+rel)] = Object{Body: body}
			m.AddVariant(form, rel, int64(len(body)))
		}
	}
	origin.objs[testLateKey] = Object{Body: writeManifest(t, &m)}
}

func lateHandler(t *testing.T, objs map[string]Object) (*Handler, *fakeOrigin) {
	t.Helper()
	h, origin := newTestHandler(t, Site{}, objs)
	return h.UseManifests(), origin
}

func assertPublished(t *testing.T, h *Handler, path string) {
	t.Helper()
	for _, value := range []string{browserAccept, "*/*"} {
		assertImageAnswer(t, h, http.MethodGet, path, accept(value), publishedImage, "image/png", "Accept-Encoding", "")
	}
}

func assertLateForms(t *testing.T, h *Handler, path string) {
	t.Helper()
	const vary, polished = "accept, accept-encoding", "ok, orig_size=200"
	assertImageAnswer(t, h, http.MethodGet, path, accept(browserAccept), webpImage, webpType, vary, polished)
	assertImageAnswer(t, h, http.MethodHead, path, accept(browserAccept), webpImage, webpType, vary, polished)
	assertImageAnswer(t, h, http.MethodGet, path, accept("*/*"), smallerImage, "image/png", vary, polished)
}

// An image goes out as published until the pass after the deploy has made its
// forms, and in them soon after, on a server that runs on: its Vary and
// Cf-Polished change with it, and its tag does not.
func TestAnImageLeftGoesOutInItsLateForms(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, origin := lateHandler(t, leftObjects(t, time.Now(), "a/left.png"))
		assertPublished(t, h, "/a/left.png")
		time.Sleep(lateManifestSoonest / 2)
		storeLate(t, origin, "a/left.png")
		assertPublished(t, h, "/a/left.png")
		time.Sleep(lateManifestSoonest / 2)
		assertLateForms(t, h, "/a/left.png")
		assertPublished(t, h, "/done.png")
		time.Sleep(48 * time.Hour)
		assertLateForms(t, h, "/a/left.png")
		assertStoreGets(t, origin, map[string]int{
			testManifestKey: 1, testLateKey: 2, key("a/left.png"): 1, key("done.png"): 1,
			testSite.variantKeyFor(staticmanifest.ImageWebP, "/a/left.png"): 1, testSite.variantKeyFor(staticmanifest.ImageSmaller, "/a/left.png"): 1,
		})
	})
}

// However often visitors come, they meet the forms within three seconds of a
// short pass's end, and of a longer one within a quarter of the time since the
// publish, and half a minute.
func TestLateFormsAreFoundInAPartOfTheTimeTheyTook(t *testing.T) {
	for _, tc := range []struct{ took, within time.Duration }{
		{time.Second, 3 * time.Second}, {10 * time.Second, 3 * time.Second}, {time.Minute, 15 * time.Second},
		{5 * time.Minute, 30 * time.Second}, {50 * time.Minute, 30 * time.Second},
	} {
		synctest.Test(t, func(t *testing.T) {
			h, origin := lateHandler(t, leftObjects(t, time.Now(), "left.png"))
			sent := func() bool {
				return doWith(h, http.MethodGet, "/left.png", accept(browserAccept)).Header().Get("Content-Type") == webpType
			}
			for start := time.Now(); time.Since(start) < tc.took; time.Sleep(100 * time.Millisecond) {
				if sent() {
					t.Fatal("a form was sent before there was one")
				}
			}
			storeLate(t, origin, "left.png")
			stored := time.Now()
			for !sent() && time.Since(stored) <= tc.within {
				time.Sleep(100 * time.Millisecond)
			}
			if late := time.Since(stored); late > tc.within {
				t.Errorf("forms stored %v after the publish were not sent %v later, want them within %v", tc.took, late, tc.within)
			}
		})
	}
}

// A site has the forms of each pass soon after it has ended, while the images
// still left go out as published, and keeps those it has whatever becomes of the
// next answer. Once a pass has left none, nothing is asked any more.
func TestEachPassAddsItsForms(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, origin := lateHandler(t, leftObjects(t, time.Now(), "a.png", "b.png", "c.png"))
		assertPublished(t, h, "/a.png")
		storeLateLeaving(t, origin, []string{"b.png", "c.png"}, "a.png")
		time.Sleep(time.Minute)
		assertLateForms(t, h, "/a.png")
		assertPublished(t, h, "/b.png")
		assertPublished(t, h, "/c.png")

		refuse := func(err error) {
			origin.mu.Lock()
			defer origin.mu.Unlock()
			if origin.errs[testLateKey] = err; err == nil {
				delete(origin.errs, testLateKey)
			}
		}
		refuse(errors.New("the store is down"))
		asked := storeGets(origin)[testLateKey]
		time.Sleep(lateManifestEvery)
		assertLateForms(t, h, "/a.png")
		assertPublished(t, h, "/b.png")
		if got := storeGets(origin)[testLateKey]; got != asked+1 {
			t.Errorf("a store that fails was asked %d times at once, want once", got-asked)
		}
		refuse(ErrNotFound)
		time.Sleep(lateManifestEvery)
		assertLateForms(t, h, "/a.png")

		refuse(nil)
		storeLateLeaving(t, origin, []string{"c.png"}, "a.png", "b.png")
		time.Sleep(lateManifestEvery)
		assertLateForms(t, h, "/a.png")
		assertLateForms(t, h, "/b.png")
		assertPublished(t, h, "/c.png")

		storeLate(t, origin, "a.png", "b.png") // c.png gets no smaller
		time.Sleep(lateManifestEvery)
		assertPublished(t, h, "/c.png")
		asked = storeGets(origin)[testLateKey]
		for range 20 {
			assertLateForms(t, h, "/b.png")
			assertPublished(t, h, "/c.png")
			time.Sleep(lateManifestEvery)
		}
		if got := storeGets(origin)[testLateKey]; got != asked {
			t.Errorf("asked %d times after the last pass", got-asked)
		}
	})
}

// A store that does not answer holds up nobody who can have the forms the server
// knows of for longer than it does without any.
func TestAStuckLateManifestKeepsTheFormsThereAre(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, origin := lateHandler(t, leftObjects(t, time.Now(), "a.png", "b.png"))
		storeLateLeaving(t, origin, []string{"b.png"}, "a.png")
		assertLateForms(t, h, "/a.png")
		time.Sleep(lateManifestEvery)
		h.origin = stuckOrigin{origin, testLateKey}
		start := time.Now()
		for range 10 {
			assertLateForms(t, h, "/a.png")
		}
		if waited := time.Since(start); waited > lateManifestWait {
			t.Errorf("30 requests waited %v, want %v at most", waited, lateManifestWait)
		}
	})
}

// What asking costs the store: nothing for a revision with no image left, or
// for its other images; for one that has one a known number of requests in the
// time a pass may take, however many visitors come; one more at the end of it,
// and none after that.
func TestTheLateManifestIsAskedForAtAKnownCost(t *testing.T) {
	t.Run("there is none", func(t *testing.T) { lateManifestCost(t, false) })
	t.Run("the last pass left some", func(t *testing.T) { lateManifestCost(t, true) })
}

func lateManifestCost(t *testing.T, stored bool) {
	synctest.Test(t, func(t *testing.T) {
		h, origin := lateHandler(t, leftObjects(t, time.Now(), "left.png"))
		if stored {
			storeLateLeaving(t, origin, []string{"left.png"})
		}
		visit := func(path string) { doWith(h, http.MethodGet, path, accept(browserAccept)) }
		visit("/done.png")
		visit("/missing.png")
		if got := storeGets(origin)[testLateKey]; got != 0 {
			t.Errorf("asked %d times for the late manifest with no visitor to an image left", got)
		}
		start := time.Now()
		for time.Since(start) < staticmanifest.LateWindow {
			visit("/left.png")
			visit("/left.png")
			time.Sleep(time.Second)
		}
		want := storeGets(origin)[testLateKey]
		if every := int(staticmanifest.LateWindow / lateManifestEvery); want < every || want > every+15 {
			t.Errorf("asked %d times in the time a pass may take, want %d and a few more", want, every)
		}
		for range 1000 {
			visit("/left.png")
			time.Sleep(time.Minute)
		}
		if got := storeGets(origin)[testLateKey]; got != want+1 {
			t.Errorf("asked %d times in all, want %d", got, want+1)
		}
	})
}

// A server that starts long after the publish asks once: it sends the forms if
// they are there, and does not ask again if they are not.
func TestAServerThatStartsLateAsksOnce(t *testing.T) {
	for _, stored := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			h, origin := lateHandler(t, leftObjects(t, time.Now().Add(-30*24*time.Hour), "left.png"))
			if stored {
				storeLateLeaving(t, origin, []string{"done.png"}, "left.png")
			}
			for range 3 {
				if stored {
					assertLateForms(t, h, "/left.png")
				} else {
					assertPublished(t, h, "/left.png")
				}
				time.Sleep(time.Hour)
			}
			if got := storeGets(origin)[testLateKey]; got != 1 {
				t.Errorf("asked %d times, want once", got)
			}
		})
	}
}

// slowOrigin is a store that takes a while to answer.
type slowOrigin struct{ *fakeOrigin }

func (o slowOrigin) Get(ctx context.Context, key string) (Object, error) {
	time.Sleep(100 * time.Millisecond)
	return o.fakeOrigin.Get(ctx, key)
}

// Visitors who come at once share one read of each manifest.
func TestVisitorsAtOnceShareTheLateManifest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, origin := lateHandler(t, leftObjects(t, time.Now(), "left.png"))
		storeLate(t, origin, "left.png")
		h.origin = slowOrigin{origin}
		var wg sync.WaitGroup
		for range 100 {
			wg.Go(func() {
				if rec := doWith(h, http.MethodGet, "/left.png", accept(browserAccept)); rec.Body.String() != string(webpImage) {
					t.Errorf("got %d %.20q, want the WebP", rec.Code, rec.Body)
				}
			})
		}
		wg.Wait()
		if got := storeGets(origin); got[testLateKey] != 1 || got[testManifestKey] != 1 {
			t.Errorf("store requests = %v, want one for each manifest", got)
		}
	})
}

// stuckOrigin is a store that never answers for the key stuck.
type stuckOrigin struct {
	*fakeOrigin
	stuck string
}

func (o stuckOrigin) Get(ctx context.Context, key string) (Object, error) {
	if key == o.stuck {
		<-ctx.Done()
		return Object{}, ctx.Err()
	}
	return o.fakeOrigin.Get(ctx, key)
}

// A store that does not answer holds a visitor up for a moment, and the ones
// after it not at all until it is asked again.
func TestAStuckLateManifestHoldsNobodyUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, origin := lateHandler(t, leftObjects(t, time.Now(), "left.png"))
		h.origin = stuckOrigin{origin, testLateKey}
		start := time.Now()
		for range 10 {
			assertPublished(t, h, "/left.png")
		}
		if waited := time.Since(start); waited > lateManifestWait {
			t.Errorf("20 requests waited %v, want %v at most", waited, lateManifestWait)
		}
	})
}

// A site whose share of the cache is full still asks once, however little room
// its files leave: what says that there is no late manifest yet takes the room
// of something else.
func TestAFullCacheStillAsksOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		objs := leftObjects(t, time.Now(), "left.png")
		var m staticmanifest.Manifest
		const files = 200
		for i := range files {
			objs[key(fmt.Sprintf("%d.css", i))] = Object{Body: []byte("a{}")}
		}
		for k, obj := range objs {
			if rel, ok := strings.CutPrefix(k, testSite.revisionPrefix()); ok {
				m.AddFile(rel, obj.size())
			}
		}
		m.AddImageLeft("left.png", int64(len(publishedImage)))
		objs[testManifestKey] = Object{Body: writeManifest(t, &m), LastModified: time.Now()}
		for spare := range 10 {
			h, origin := lateHandler(t, objs)
			h.cache = newCache(int64(40<<10 + 50*spare))
			for i := range files {
				do(h, http.MethodGet, fmt.Sprintf("/%d.css", i))
			}
			for range 5 {
				assertPublished(t, h, "/left.png")
			}
			if got := storeGets(origin)[testLateKey]; got != 1 {
				t.Errorf("in %d bytes: asked %d times for the late manifest, want once", h.cache.budget, got)
			}
		}
	})
}

// A late manifest that cannot be read leaves the published file, at the same
// cost: a store that fails is asked again after a while, bytes that are no
// manifest are not.
func TestALateManifestThatCannotBeRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, origin := lateHandler(t, leftObjects(t, time.Now(), "left.png"))
		storeLate(t, origin, "left.png")
		origin.mu.Lock()
		origin.errs[testLateKey] = errors.New("the store is down")
		origin.mu.Unlock()
		for range 5 {
			assertPublished(t, h, "/left.png")
		}
		if got := storeGets(origin)[testLateKey]; got != 1 {
			t.Errorf("a store that fails was asked %d times at once, want once", got)
		}
		origin.mu.Lock()
		delete(origin.errs, testLateKey)
		origin.mu.Unlock()
		time.Sleep(lateManifestEvery)
		assertLateForms(t, h, "/left.png")

		objs := leftObjects(t, time.Now(), "left.png")
		objs[testLateKey] = Object{Body: []byte("not a manifest at all, just some bytes")}
		h, origin = lateHandler(t, objs)
		for range 5 {
			assertPublished(t, h, "/left.png")
			time.Sleep(lateManifestEvery)
		}
		if got := storeGets(origin)[testLateKey]; got != 1 {
			t.Errorf("an unreadable late manifest was asked for %d times, want once", got)
		}
	})
}

// A pass may end with images it did not get to, and a publish of an earlier
// bex may have made a form of one: each image goes out in the forms the two
// manifests list for it, and nothing more is asked once the pass has ended.
func TestTheTwoManifestsListAnImagesFormsTogether(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		objs := leftObjects(t, time.Now(), "left.png", "never.png")
		var m staticmanifest.Manifest
		for _, rel := range []string{"left.png", "never.png"} {
			m.AddFile(rel, int64(len(publishedImage)))
			m.AddImageLeft(rel, int64(len(publishedImage)))
		}
		m.AddVariant(staticmanifest.ImageWebP, "left.png", int64(len(webpImage)))
		objs[testManifestKey] = Object{Body: writeManifest(t, &m), LastModified: time.Now()}
		objs[testSite.variantKeyFor(staticmanifest.ImageWebP, "/left.png")] = Object{Body: webpImage}
		h, origin := lateHandler(t, objs)
		const vary, polished = "accept, accept-encoding", "ok, orig_size=200"
		assertImageAnswer(t, h, http.MethodGet, "/left.png", accept(browserAccept), webpImage, webpType, vary, polished)
		assertImageAnswer(t, h, http.MethodGet, "/left.png", accept("*/*"), publishedImage, "image/png", vary, polished)
		storeLate(t, origin, "left.png")
		time.Sleep(lateManifestEvery)
		for range 3 {
			assertLateForms(t, h, "/left.png")
			assertPublished(t, h, "/never.png")
			time.Sleep(lateManifestEvery)
		}
		if got := storeGets(origin)[testLateKey]; got != 2 {
			t.Errorf("asked %d times for the late manifest, want 2", got)
		}
	})
}

// The two manifests of a revision share one's room in the site's cache: a
// late one that does not fit beside the first reads as none.
func TestTheTwoManifestsShareOneBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		objs := leftObjects(t, time.Now(), "left.png")
		h, origin := lateHandler(t, maps.Clone(objs))
		storeLate(t, origin, "left.png")
		h.cache.perSiteBudget = 4 * (h.manifestOf(t.Context(), testSite).manifest.Charge() + 8)
		assertPublished(t, h, "/left.png")
	})
}
