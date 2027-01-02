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

package staticpublish

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	movedFrom = "tea-x/web/rev-3/"
	movedTo   = "st-tea-x/web/rev-3/"
)

// moveFixture is a store with a revision of four files, one of them stored in
// parts, its variants and manifests, and neighbors whose keys begin like it.
func moveFixture(t *testing.T) (*fakeStore, *Roots) {
	t.Helper()
	store, server := newFakeStore(t)
	for name, body := range map[string]string{
		"rev-3/index.html": "home", "rev-3/caf\u00e9 #1.txt": "odd", "rev-3/empty": "",
		"rev-3.encoded/br/app.js": "br", "rev-3.encoded/manifest.gz": "first", "rev-3.encoded/late.gz": "late",
		"rev-30/index.html": "another revision", "rev-30.encoded/manifest.gz": "another's",
	} {
		store.seed("tea-x/web/"+name, "", []byte(body))
	}
	store.seed("tea-x/web-2/rev-3/index.html", "", []byte("another site"))
	store.seedParts(movedFrom+"app.js", "", bytes.Repeat([]byte("z"), partSize+5), partSize)
	return store, OpenRoots(server.URL, store.bucket, "", "id", "key")
}

// whole reports whether the revision at movedTo is the one at movedFrom, bytes and
// store ETags alike, its variants included.
func whole(store *fakeStore) bool {
	under := func(prefix string) []string {
		var names []string
		root := strings.TrimSuffix(prefix, "/")
		for _, tree := range []string{prefix, root + ".encoded/"} {
			for _, key := range store.keys(tree) {
				names = append(names, strings.TrimPrefix(key, root))
			}
		}
		return names
	}
	names := under(movedFrom)
	for _, name := range names {
		a, b := store.object(strings.TrimSuffix(movedFrom, "/")+name), store.object(strings.TrimSuffix(movedTo, "/")+name)
		if b == nil || !bytes.Equal(a.body, b.body) || a.etag != b.etag {
			return false
		}
	}
	return len(names) > 0 && slices.Equal(names, under(movedTo))
}

// A copied revision is the original, its variants and manifests included, and no
// neighbor of it is touched.
func TestCopyRevisionCopiesTheWholeRevisionAlone(t *testing.T) {
	store, roots := moveFixture(t)
	before := store.keys("")
	if err := roots.CopyRevision(context.Background(), movedFrom, movedTo); err != nil {
		t.Fatal(err)
	}
	if !whole(store) {
		t.Errorf("the copy holds %q", store.keys("st-"))
	}
	if got := len(store.keys("")); got != len(before)+7 {
		t.Errorf("the store holds %d objects after the copy of 7, had %d", got, len(before))
	}
	for _, r := range store.requests() {
		if op, _, _ := strings.Cut(r, " "); op == "GET" || op == "PUT" || op == "PART" || op == "DELETE" {
			t.Errorf("the copy asked for %q: every byte stays in the store, and nothing is removed", r)
		}
	}
}

// Whichever of its requests the store refuses, a copy reports it, leaves the
// original as it was, and completes when it is made again.
func TestCopyRevisionInterruptedAtAnyRequest(t *testing.T) {
	for stop := 1; ; stop++ {
		store, roots := moveFixture(t)
		original := len(store.keys("tea-x/"))
		n := 0
		store.fail = func(string, string) bool { n++; return n == stop }
		err := roots.CopyRevision(context.Background(), movedFrom, movedTo)
		store.fail = nil
		if n < stop {
			if err != nil || stop < 10 {
				t.Fatalf("a copy nothing interrupted = %v, after %d requests", err, n)
			}
			return
		}
		if err == nil {
			t.Fatalf("a copy whose request %d was refused reported success", stop)
		}
		if got := len(store.keys("tea-x/")); got != original {
			t.Fatalf("request %d refused: the original has %d objects, had %d", stop, got, original)
		}
		if err := roots.CopyRevision(context.Background(), movedFrom, movedTo); err != nil || !whole(store) {
			t.Fatalf("request %d refused: the second copy = %v, whole %t", stop, err, whole(store))
		}
	}
}

// A copy made again takes only what the first one lacks, and the manifests, which
// an image pass may have changed since without changing their size.
func TestCopyRevisionGoesOnFromWhereItStopped(t *testing.T) {
	store, roots := moveFixture(t)
	if err := roots.CopyRevision(context.Background(), movedFrom, movedTo); err != nil {
		t.Fatal(err)
	}
	delete(store.objects, movedTo+"app.js")
	store.seed("tea-x/web/rev-3.encoded/late.gz", "", []byte("newr"))
	before := len(store.requests())
	if err := roots.CopyRevision(context.Background(), movedFrom, movedTo); err != nil || !whole(store) {
		t.Fatalf("the second copy = %v, whole %t", err, whole(store))
	}
	var copied []string
	for _, r := range store.requests()[before:] {
		if op, key, _ := strings.Cut(r, " "); op == "COPY" || op == "CREATE" {
			copied = append(copied, key)
		}
	}
	slices.Sort(copied)
	if want := []string{"st-tea-x/web/rev-3.encoded/late.gz", "st-tea-x/web/rev-3.encoded/manifest.gz", movedTo + "app.js"}; !slices.Equal(copied, want) {
		t.Errorf("copied %q again, want %q", copied, want)
	}
}

// A copy the store did not keep whole is an error, so nothing points at it.
func TestCopyRevisionComparesTheCopy(t *testing.T) {
	store, roots := moveFixture(t)
	store.fail = func(op, key string) bool {
		if op == "LIST" && strings.HasPrefix(key, "st-") {
			delete(store.objects, movedTo+"index.html")
		}
		return false
	}
	if err := roots.CopyRevision(context.Background(), movedFrom, movedTo); err == nil || !strings.Contains(err.Error(), "lacks 1 of its 4 objects") {
		t.Errorf("a copy with a file missing = %v", err)
	}
}

// A revision that is gone from the old root leaves its copy alone.
func TestCopyRevisionOfNothingKeepsTheCopy(t *testing.T) {
	store, roots := moveFixture(t)
	store.seed("st-tea-x/web/rev-4/index.html", "", []byte("moved and erased already"))
	if err := roots.CopyRevision(context.Background(), "tea-x/web/rev-4/", "st-tea-x/web/rev-4/"); err != nil {
		t.Fatal(err)
	}
	if store.object("st-tea-x/web/rev-4/index.html") == nil {
		t.Error("copying nothing removed the copy")
	}
}

// Erase removes what is under the prefix and nothing else, over any number of
// pages, and refuses a prefix that names no site.
func TestEraseRemovesThePrefixAlone(t *testing.T) {
	store, roots := moveFixture(t)
	for _, prefix := range []string{"", "/", " /", "tea-x/web"} {
		if err := roots.Erase(context.Background(), prefix); err == nil {
			t.Errorf("Erase(%q) was not refused", prefix)
		}
	}
	if err := roots.Erase(context.Background(), "tea-x/web/"); err != nil {
		t.Fatal(err)
	}
	if got := store.keys(""); !slices.Equal(got, []string{"tea-x/web-2/rev-3/index.html"}) {
		t.Errorf("left %q, want the other site's file alone", got)
	}
}

// A run told that its key may be new asks again while the store does not know
// it, and stores every byte once it does. Any other gives up at once.
func TestARunWaitsForANewKey(t *testing.T) {
	pause := newKeyRetry
	newKeyRetry = time.Millisecond
	t.Cleanup(func() { newKeyRetry = pause })
	site := writeTree(t, map[string]string{"index.html": "home", "about.html": "about"})
	for name, tc := range map[string]struct {
		refuse string
		args   []string
		code   int
	}{
		"a new key, unknown at first":    {"LIST", []string{"-new-key-wait", "1m"}, 0},
		"a new key, refused mid-way":     {"PUT", []string{"-new-key-wait", "1m"}, 0},
		"a key that is not new":          {"LIST", nil, 1},
		"a key that is refused for good": {"LIST always", []string{"-new-key-wait", "20ms"}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			store, server := newFakeStore(t)
			refused := 0
			op, always := strings.CutSuffix(tc.refuse, " always")
			store.fail = func(got, _ string) bool {
				if got == op && (always || refused < 3) {
					refused++
					return true
				}
				return false
			}
			code, said := runPublish(t, server.URL, append([]string{"upload", "-site", site, "-prefix", movedTo}, tc.args...)...)
			if code != tc.code {
				t.Fatalf("upload = %d, %s; want %d", code, said, tc.code)
			}
			if home := store.object(movedTo + "index.html"); code == 0 && (home == nil || string(home.body) != "home") {
				t.Errorf("stored index.html = %+v", home)
			}
		})
	}
}
