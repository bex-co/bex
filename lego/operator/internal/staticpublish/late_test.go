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
	"fmt"
	"image"
	"image/jpeg"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
	"github.com/bex-co/bex/lego/operator/internal/staticserver"
)

const lateKey = variantPrefix + "late.gz"

// manifestOf is a manifest of files, by path with their sizes, with those at
// left listed as left at the sizes it gives.
func manifestOf(t *testing.T, files, left map[string]int64) []byte {
	t.Helper()
	var m staticmanifest.Manifest
	for rel, size := range files {
		m.AddFile(rel, size)
	}
	for rel, size := range left {
		m.AddImageLeft(rel, size)
	}
	var b bytes.Buffer
	if err := m.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// lateManifestOf is a late manifest of forms, by VariantPath with their sizes,
// with those at left listed as still left at the sizes it gives.
func lateManifestOf(t *testing.T, forms, left map[string]int64) []byte {
	t.Helper()
	var m staticmanifest.Manifest
	for variantPath, size := range forms {
		form, sitePath, ok := staticmanifest.CutImageForm(variantPath)
		if !ok {
			t.Fatalf("%q is no form", variantPath)
		}
		m.AddVariant(form, sitePath, size)
	}
	for rel, size := range left {
		m.AddImageStillLeft(rel, size)
	}
	var b bytes.Buffer
	if err := m.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// listedLate is what the late manifest in store lists: the forms, by
// VariantPath, and the images left.
func listedLate(t *testing.T, store *fakeStore) (forms, left map[string]int64) {
	t.Helper()
	o := store.object(lateKey)
	if o == nil {
		t.Fatal("there is no late manifest")
	}
	m, err := staticmanifest.Parse(o.body, staticmanifest.MaxBytes, func(int64) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	forms = map[string]int64{}
	for _, form := range append([]string{"br"}, staticmanifest.ImageForms...) {
		for sitePath, size := range m.Variants(form) {
			forms[staticmanifest.VariantPath(form, sitePath)] = size
		}
	}
	return forms, maps.Collect(m.ImagesLeft())
}

// filesUnder is every file of dir, by its slash path.
func filesUnder(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	if err := fs.WalkDir(os.DirFS(dir), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(filepath.Join(dir, p))
		files[p] = string(b)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

// The pass reads the images the manifest lists as left, and nothing else: no
// image listed as a file of another size or of none, or stored at another
// size, and no path that would leave its directory.
func TestFetchLeftReadsTheImagesLeftAlone(t *testing.T) {
	store, server := newFakeStore(t)
	for rel, body := range map[string]string{"a.png": "aaaa", "b/c d#1?.jpg": "bb", "done.png": "done", "index.html": "hi", "resized.png": "longer than listed", "other.png": "8 bytes.", "unlisted.png": "u"} {
		store.seed(sitePrefix+rel, "", []byte(body))
	}
	store.seed("tea-x/web/secret.png", "", []byte("another revision's"))
	store.seed(manifestKey, "", manifestOf(t,
		map[string]int64{"a.png": 4, "b/c d#1?.jpg": 2, "done.png": 4, "index.html": 2, "resized.png": 6, "gone.png": 3, "other.png": 9, "../secret.png": 18, "/etc/x.png": 5, "a//b.png": 1},
		map[string]int64{"a.png": 4, "b/c d#1?.jpg": 2, "resized.png": 6, "gone.png": 3, "other.png": 8, "unlisted.png": 1, "../secret.png": 18, "/etc/x.png": 5, "a//b.png": 1}))
	dir := filepath.Join(t.TempDir(), "left")
	code, said := runPublish(t, server.URL, "fetch-left", "-prefix", sitePrefix, "-site", dir)
	if code != 0 {
		t.Fatalf("fetch-left = %d, %s", code, said)
	}
	if got, want := filesUnder(t, dir), map[string]string{"a.png": "aaaa", "b/c d#1?.jpg": "bb"}; !maps.Equal(got, want) {
		t.Errorf("read %q, want %q", got, want)
	}
	for _, rel := range []string{"gone.png", "resized.png"} {
		if !strings.Contains(said, rel) {
			t.Errorf("said %q, want %s named", said, rel)
		}
	}
	for _, r := range store.requests() {
		if !strings.HasPrefix(r, "GET ") || strings.Contains(r, "secret") {
			t.Errorf("asked the store %q", r)
		}
	}
}

// Once a pass has ended, the next reads the images its late manifest lists as
// left, and a repeat of the last one nothing.
func TestFetchLeftGoesOnFromTheLateManifest(t *testing.T) {
	sizes := map[string]int64{"a.png": 4, "b.png": 2, "c.png": 1}
	for name, tc := range map[string]struct {
		late []byte
		want map[string]string
	}{
		"one that left two":      {lateManifestOf(t, map[string]int64{"webp/a.png": 3}, map[string]int64{"b.png": 2, "c.png": 1, "other.png": 7}), map[string]string{"b.png": "bb", "c.png": "c"}},
		"one that left none":     {lateManifestOf(t, map[string]int64{"webp/a.png": 3}, nil), map[string]string{}},
		"one that is unreadable": {[]byte("not a manifest at all, just some bytes"), map[string]string{}},
	} {
		store, server := newFakeStore(t)
		for rel, body := range map[string]string{"a.png": "aaaa", "b.png": "bb", "c.png": "c", "other.png": "no file"} {
			store.seed(sitePrefix+rel, "", []byte(body))
		}
		store.seed(manifestKey, "", manifestOf(t, sizes, sizes))
		store.seed(lateKey, "", tc.late)
		dir := t.TempDir()
		if code, said := runPublish(t, server.URL, "fetch-left", "-prefix", sitePrefix, "-site", dir); code != 0 {
			t.Fatalf("%s: fetch-left = %d, %s", name, code, said)
		}
		if got := filesUnder(t, dir); !maps.Equal(got, tc.want) {
			t.Errorf("%s: read %q, want %q", name, got, tc.want)
		}
	}
}

// A revision with no manifest, or bytes that are none, has no image left. A
// store that cannot be read fails the step, for the Job to try again.
func TestFetchLeftWithoutAManifest(t *testing.T) {
	for name, body := range map[string]string{"none": "", "unreadable": "not a manifest at all, just some bytes"} {
		store, server := newFakeStore(t)
		if body != "" {
			store.seed(manifestKey, "", []byte(body))
		}
		dir := t.TempDir()
		if code, said := runPublish(t, server.URL, "fetch-left", "-prefix", sitePrefix, "-site", dir); code != 0 || len(filesUnder(t, dir)) != 0 {
			t.Errorf("%s: fetch-left = %d, %s", name, code, said)
		}
	}
	for _, refused := range []string{manifestKey, lateKey, sitePrefix + "a.png"} {
		store, server := newFakeStore(t)
		store.seed(sitePrefix+"a.png", "", []byte("aaaa"))
		store.seed(manifestKey, "", manifestOf(t, map[string]int64{"a.png": 4}, map[string]int64{"a.png": 4}))
		store.fail = func(_, key string) bool { return key == refused }
		if code, _ := runPublish(t, server.URL, "fetch-left", "-prefix", sitePrefix, "-site", t.TempDir()); code != 1 {
			t.Errorf("fetch-left with %s refused = %d, want 1", refused, code)
		}
	}
}

// One pass reads at most maxLeftBytes, the largest images first.
func TestFetchLeftIsBounded(t *testing.T) {
	sizes := map[string]int64{"a.png": maxLeftBytes / 4, "b.png": maxLeftBytes / 2, "c.png": maxLeftBytes / 4, "d.png": 1, "e.png": maxLeftBytes / 8}
	index, err := staticmanifest.Parse(manifestOf(t, sizes, sizes), staticmanifest.MaxBytes, func(int64) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	images := manifests{first: index}.left()
	got := make([]string, len(images))
	for i := range images {
		got[i] = images[i].path
	}
	if want := []string{"b.png", "a.png", "c.png"}; !slices.Equal(got, want) {
		t.Errorf("images = %q, want %q", got, want)
	}
}

// The forms of the images left go beside the revision and the late manifest after
// them all. No other key is written or removed, whatever the step before left in
// its volume, and storing them again lists the same.
func TestStoreLateStoresTheFormsAndThenTheirManifest(t *testing.T) {
	store, server := newFakeStore(t)
	sizes := map[string]int64{"a.png": 10, "d/b c.jpg": 20}
	kept := map[string]string{sitePrefix + "a.png": "a", variantPrefix + "br/big.json": "B", variantPrefix + "webp/first.png": "W",
		manifestKey: string(manifestOf(t, map[string]int64{"a.png": 10, "d/b c.jpg": 20, "first.png": 5}, sizes))}
	for key, body := range kept {
		store.seed(key, "", []byte(body))
	}
	forms := writeTree(t, map[string]string{"webp/a.png": "WEBP", "smaller/a.png": "SMALL", "webp/d/b c.jpg": "W2",
		"manifest.gz": "forged", "br/big.json": "forged", "late.gz": "forged", "other/x": "x", "webp/first.png": "forged", "webp/none.png": "forged"})
	term := filepath.Join(t.TempDir(), "termination-log")
	for range 2 {
		if code, said := runPublish(t, server.URL, "store-late", "-prefix", sitePrefix, "-variants", forms, "-termination-log", term); code != 0 {
			t.Fatalf("store-late = %d, %s", code, said)
		}
	}
	if b, err := os.ReadFile(term); err == nil {
		t.Errorf("reported %q with no image left", b)
	}
	for key, body := range kept {
		if o := store.object(key); o == nil || string(o.body) != body {
			t.Errorf("%s changed", key)
		}
	}
	want := []string{variantPrefix + "br/big.json", lateKey, manifestKey, variantPrefix + "smaller/a.png", variantPrefix + "webp/a.png", variantPrefix + "webp/d/b c.jpg", variantPrefix + "webp/first.png"}
	if got := store.keys(variantPrefix); !slices.Equal(got, want) {
		t.Errorf("keys = %q, want %q", got, want)
	}
	listed, left := listedLate(t, store)
	if want := map[string]int64{"webp/a.png": 4, "smaller/a.png": 5, "webp/d/b c.jpg": 2}; !maps.Equal(listed, want) || len(left) != 0 {
		t.Errorf("the late manifest lists %v and %v as left, want %v", listed, left, want)
	}
	var puts []string
	for _, r := range store.requests() {
		if key, ok := strings.CutPrefix(r, "PUT "); ok {
			puts = append(puts, key)
		}
	}
	if len(puts) != 5 || puts[3] != lateKey || puts[4] != lateKey {
		t.Errorf("stored %q, want three forms and then the late manifest, and that alone when it is done again", puts)
	}
}

// A pass whose time did not reach every image lists the forms it made, those of
// the passes before and the images still left, and says how many. Only images
// that were left count, whatever the step that decodes them names.
func TestStoreLateListsWhatIsStillLeft(t *testing.T) {
	store, server := newFakeStore(t)
	sizes := map[string]int64{"a.png": 10, "b.png": 20, "c/d.png": 30, "e.png": 40, "f.png": 50}
	files := maps.Clone(sizes)
	files["page.html"] = 6
	store.seed(manifestKey, "", manifestOf(t, files, sizes))
	pass := func(made map[string]string, notReached ...string) string {
		t.Helper()
		made = maps.Clone(made)
		made["left"] = strings.Join(append(notReached, ""), "\x00")
		term := filepath.Join(t.TempDir(), "termination-log")
		if code, said := runPublish(t, server.URL, "store-late", "-prefix", sitePrefix, "-variants", writeTree(t, made), "-termination-log", term); code != 0 {
			t.Fatalf("store-late = %d, %s", code, said)
		}
		b, _ := os.ReadFile(term)
		return string(b)
	}
	want := func(said, wantSaid string, wantForms, wantLeft map[string]int64) {
		t.Helper()
		forms, left := listedLate(t, store)
		if said != wantSaid || !maps.Equal(forms, wantForms) || !maps.Equal(left, wantLeft) {
			t.Errorf("said %q and listed %v with %v left, want %q, %v and %v", said, forms, left, wantSaid, wantForms, wantLeft)
		}
		for form := range forms {
			if store.object(variantPrefix+form) == nil {
				t.Errorf("%s is listed and not there", form)
			}
		}
	}

	// b.png was in hand when the time ended, with one form made.
	said := pass(map[string]string{"webp/a.png": "WA", "smaller/a.png": "SSA", "webp/b.png": "half"}, "b.png", "c/d.png", "e.png", "page.html", "none.png")
	want(said, identity.ImagesLeftReport(3), map[string]int64{"webp/a.png": 2, "smaller/a.png": 3}, map[string]int64{"b.png": 20, "c/d.png": 30, "e.png": 40})
	if store.object(variantPrefix+"webp/b.png") != nil {
		t.Error("a form of an image that is still left was stored")
	}

	// The next one makes two, and names as left one that was done.
	said = pass(map[string]string{"webp/b.png": "WWWB", "webp/c/d.png": "C", "webp/a.png": "forged"}, "e.png", "a.png")
	want(said, identity.ImagesLeftReport(1), map[string]int64{"webp/a.png": 2, "smaller/a.png": 3, "webp/b.png": 4, "webp/c/d.png": 1}, map[string]int64{"e.png": 40})
	if got := string(store.object(variantPrefix + "webp/a.png").body); got != "WA" {
		t.Errorf("a form of a pass before is now %q", got)
	}

	// The last image has no smaller form.
	said = pass(map[string]string{})
	want(said, "", map[string]int64{"webp/a.png": 2, "smaller/a.png": 3, "webp/b.png": 4, "webp/c/d.png": 1}, map[string]int64{})
}

// The passes of a revision together store no more forms than one may.
func TestTheFormsOfAllPassesAreBounded(t *testing.T) {
	store, server := newFakeStore(t)
	sizes := map[string]int64{"a.png": maxFormsBytes, "b.png": 10, "c.png": 10}
	store.seed(manifestKey, "", manifestOf(t, sizes, sizes))
	store.seed(lateKey, "", lateManifestOf(t, map[string]int64{"webp/a.png": maxFormsBytes - 6}, map[string]int64{"b.png": 10, "c.png": 10}))
	forms := writeTree(t, map[string]string{"webp/b.png": "WWWW", "webp/c.png": "WWW", "smaller/c.png": "SS"})
	if code, said := runPublish(t, server.URL, "store-late", "-prefix", sitePrefix, "-variants", forms); code != 0 {
		t.Fatalf("store-late = %d, %s", code, said)
	}
	listed, left := listedLate(t, store)
	var total int64
	for _, size := range listed {
		total += size
	}
	if total > maxFormsBytes || total < maxFormsBytes-3 || len(left) != 0 {
		t.Errorf("%v are listed, %d bytes, and %v left, want %d bytes at most", listed, total, left, int64(maxFormsBytes))
	}
}

// A pass that could not store every form stores no manifest, and one with
// none to store says so with an empty one.
func TestStoreLateNamesNoFormThatIsNotThere(t *testing.T) {
	store, server := newFakeStore(t)
	sizes := map[string]int64{"a.png": 5, "b.png": 5, "c.png": 5}
	store.seed(manifestKey, "", manifestOf(t, sizes, sizes))
	store.fail = func(op, key string) bool { return op == "PUT" && key == variantPrefix+"webp/b.png" }
	forms := writeTree(t, map[string]string{"webp/a.png": "A", "webp/b.png": "B", "webp/c.png": "C"})
	if code, _ := runPublish(t, server.URL, "store-late", "-prefix", sitePrefix, "-variants", forms); code != 1 || store.object(lateKey) != nil {
		t.Errorf("store-late = %d with a form refused, and the late manifest is there: %t", code, store.object(lateKey) != nil)
	}
	store.fail = nil
	if code, said := runPublish(t, server.URL, "store-late", "-prefix", sitePrefix, "-variants", t.TempDir()); code != 0 {
		t.Fatalf("store-late with nothing to store = %d, %s", code, said)
	}
	if forms, left := listedLate(t, store); len(forms) != 0 || len(left) != 0 {
		t.Errorf("the empty late manifest lists %v and %v", forms, left)
	}
}

// A rollback copies what its source's passes had stored. One with a late manifest
// brings it, after the forms and before the first, and says how many images it
// lists as left; one whose first pass was running, or never ended, how many its
// publish left.
func TestACopyCarriesOrReportsTheImagesLeft(t *testing.T) {
	sizes := map[string]int64{"a.png": 4, "b.png": 5}
	for name, tc := range map[string]struct {
		late []byte
		left map[string]int64
		want string
	}{
		"the last pass had ended": {lateManifestOf(t, map[string]int64{"webp/000.png": 1}, nil), sizes, ""},
		"another was to come":     {lateManifestOf(t, map[string]int64{"webp/000.png": 1}, map[string]int64{"b.png": 5}), sizes, identity.ImagesLeftReport(1)},
		"no pass had ended":       {nil, sizes, identity.ImagesLeftReport(2)},
		"nothing was left":        {nil, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			store, server := newFakeStore(t)
			store.seed(sourcePrefix+"a.png", "", []byte("aaaa"))
			store.seed(sourcePrefix+"b.png", "", []byte("bbbbb"))
			// More forms than the copy has requests in flight.
			forms := make([]string, 2*workers, 2*workers+2)
			for i := range forms {
				forms[i] = fmt.Sprintf("webp/%03d.png", i)
				store.seed(sourceEncoded+forms[i], "", []byte("W"))
			}
			store.seed(sourceEncoded+"manifest.gz", "", manifestOf(t, map[string]int64{"a.png": 4, "b.png": 5}, tc.left))
			if tc.late != nil {
				store.seed(sourceEncoded+"late.gz", "", tc.late)
			}
			// An earlier attempt's, of a source that has none.
			store.seed(lateKey, "", []byte("stale"))
			term := filepath.Join(t.TempDir(), "termination-log")
			if code, said := runPublish(t, server.URL, "copy", "-source", sourcePrefix, "-prefix", sitePrefix, "-termination-log", term); code != 0 {
				t.Fatalf("copy = %d, %s", code, said)
			}
			if b, _ := os.ReadFile(term); string(b) != tc.want {
				t.Errorf("reported %q, want %q", b, tc.want)
			}
			if o := store.object(lateKey); (o != nil) != (tc.late != nil) || o != nil && !bytes.Equal(o.body, tc.late) {
				t.Errorf("the late manifest is there: %t, want %t, as it was", o != nil, tc.late != nil)
			}
			var copies []string
			for _, r := range store.requests() {
				if key, ok := strings.CutPrefix(r, "COPY "+variantPrefix); ok {
					copies = append(copies, key)
				} else if r == "PUT "+lateKey {
					copies = append(copies, "late.gz")
				}
			}
			slices.Sort(copies[:min(len(forms), len(copies))])
			want := append(forms, "manifest.gz")
			if tc.late != nil {
				want = append(forms, "late.gz", "manifest.gz")
			}
			if !slices.Equal(copies, want) {
				t.Errorf("copied %q, want %q", copies, want)
			}
		})
	}
}

// A pass over the source that stores more while it is copied changes nothing of
// the copy: its late manifest names the forms that came with it, and the rest as
// left.
func TestACopyBesideAPassNamesNoFormItLacks(t *testing.T) {
	store, server := newFakeStore(t)
	sizes := map[string]int64{"a.png": 4, "b.png": 5}
	store.seed(sourcePrefix+"a.png", "", []byte("aaaa"))
	store.seed(sourcePrefix+"b.png", "", []byte("bbbbb"))
	store.seed(sourceEncoded+"webp/a.png", "", []byte("W"))
	store.seed(sourceEncoded+"manifest.gz", "", manifestOf(t, sizes, sizes))
	store.seed(sourceEncoded+"late.gz", "", lateManifestOf(t, map[string]int64{"webp/a.png": 1}, map[string]int64{"b.png": 5}))
	// It stores them as soon as the forms to copy were listed, which is before the
	// late manifest is read if that comes after, and else before they are copied.
	listed, passed := false, false
	store.fail = func(op, key string) bool {
		listed = listed || op == "LIST" && key == sourceEncoded
		if !passed && listed && (key == sourceEncoded+"late.gz" || key == variantPrefix+"webp/a.png") {
			passed = true
			store.objects[sourceEncoded+"webp/b.png"] = &fakeObject{body: []byte("W")}
			store.objects[sourceEncoded+"late.gz"] = &fakeObject{body: lateManifestOf(t, map[string]int64{"webp/a.png": 1, "webp/b.png": 1}, nil)}
		}
		return false
	}
	term := filepath.Join(t.TempDir(), "termination-log")
	if code, said := runPublish(t, server.URL, "copy", "-source", sourcePrefix, "-prefix", sitePrefix, "-termination-log", term); code != 0 || !passed {
		t.Fatalf("copy = %d, %s, beside a pass: %t", code, said, passed)
	}
	forms, left := listedLate(t, store)
	if b, _ := os.ReadFile(term); string(b) != identity.ImagesLeftReport(1) || !maps.Equal(forms, map[string]int64{"webp/a.png": 1}) || !maps.Equal(left, map[string]int64{"b.png": 5}) {
		t.Errorf("reported %q and listed %v with %v left", b, forms, left)
	}
}

// A publish of a revision again leaves no late manifest of its files before.
func TestUploadRemovesAnEarlierLateManifest(t *testing.T) {
	store, server := newFakeStore(t)
	store.seed(lateKey, "", []byte("of other files"))
	site, variants := writeTree(t, map[string]string{"a.png": "A"}), writeTree(t, map[string]string{"manifest.gz": "M"})
	if code, said := runPublish(t, server.URL, "upload", "-prefix", sitePrefix, "-site", site, "-variants", variants); code != 0 {
		t.Fatalf("upload = %d, %s", code, said)
	}
	if store.object(lateKey) != nil {
		t.Error("the earlier late manifest is still there")
	}
}

// oneSite resolves every host to one site.
type oneSite struct{ staticserver.Site }

func (s oneSite) Resolve(string) (staticserver.Site, bool) { return s.Site, true }

// The whole way of a site's image, by the command lines of the Jobs' own steps,
// against one store: it goes out as published once the publish is stored, and
// as a WebP once an image pass has had the time to run; a rollback to that
// revision has it at once, and one made before that is told to run its own.
func TestAnImageLeftGoesOutAsAWebPAfterItsPass(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "static-variants")
	if out, err := exec.Command("go", "build", "-tags", "noasm", "-o", bin, "../../cmd/static-variants").CombinedOutput(); err != nil {
		t.Fatalf("build static-variants: %v: %s", err, out)
	}
	store, server := newFakeStore(t)
	o := publish.Options{Image: "site", PublishPath: "dist", AppID: "web", AppUID: "uid-web", Workspace: "tea-x", Revision: "rev-3",
		Namespace: "bex-build", HelperImage: "bex", Store: publish.Store{Bucket: "bex-static", Endpoint: "https://s3.example.invalid", Secret: "s"}}
	site := t.TempDir()
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, gradient(320, 240), &jpeg.Options{Quality: 97}); err != nil {
		t.Fatal(err)
	}
	for rel, body := range map[string][]byte{"index.html": []byte("hi"), "img/photo.jpg": photo.Bytes()} {
		p := filepath.Join(site, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// runStep runs c with the pod's volumes at dirs, and returns its
	// termination message.
	runStep := func(c corev1.Container, dirs map[string]string) string {
		t.Helper()
		log := filepath.Join(t.TempDir(), "termination-log")
		moves := map[string]string{"https://s3.example.invalid": server.URL, "/dev/termination-log": log}
		args := retarget(c.Command[1:], moves)
		for i, a := range args {
			for mount, dir := range dirs {
				if a == mount || strings.HasPrefix(a, mount+"/") {
					args[i] = dir + strings.TrimPrefix(a, mount)
				}
			}
		}
		if c.Command[0] == publish.VariantsBinary {
			if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
				t.Fatalf("%s: %v: %s", c.Name, err, out)
			}
		} else {
			var said bytes.Buffer
			if code := run(context.Background(), args, func(k string) string { return testEnv[k] }, &said); code != 0 {
				t.Fatalf("%s = %d: %s", c.Name, code, said.String())
			}
		}
		b, _ := os.ReadFile(log)
		return string(b)
	}
	get := func(revision string) *http.Response {
		t.Helper()
		for k, v := range testEnv {
			t.Setenv(k, v)
		}
		origin, err := staticserver.NewS3Origin(t.Context(), server.URL, "", "bex-static")
		if err != nil {
			t.Fatal(err)
		}
		h := staticserver.New(oneSite{staticserver.Site{AppID: "web", Revision: revision, Prefix: "tea-x/web/" + revision + "/"}}, origin, 8<<20).UseManifests()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://web.example/img/photo.jpg", nil)
		req.Header.Set("Accept", "image/webp,*/*")
		h.ServeHTTP(rec, req)
		return rec.Result()
	}
	wantType := func(revision, want string) {
		t.Helper()
		res := get(revision)
		if got := res.Header.Get("Content-Type"); res.StatusCode != http.StatusOK || got != want {
			t.Errorf("%s sends the photo as %d %q, want %q", revision, res.StatusCode, got, want)
		}
		if polished := res.Header.Get("Cf-Polished"); (polished != "") != (want == "image/webp") {
			t.Errorf("%s says Cf-Polished %q of a %s", revision, polished, want)
		}
	}
	rollback := func(revision string) string {
		t.Helper()
		back := o
		back.Image, back.PublishPath, back.SourcePrefix, back.Revision = "", "", o.Prefix(), revision
		return runStep(publish.PublishJob(back).Spec.Template.Spec.Containers[0], nil)
	}

	steps := publish.PublishJob(o).Spec.Template.Spec.Containers
	volumes := map[string]string{"/out": site, "/variants": t.TempDir()}
	if got := runStep(steps[0], volumes); identity.ParseImagesLeftReport(got) != 1 {
		t.Fatalf("the publish reported %q, want one image left", got)
	}
	runStep(steps[1], volumes)
	wantType("rev-3", "image/jpeg")
	if got := rollback("rev-4"); identity.ParseImagesLeftReport(got) != 1 {
		t.Errorf("a rollback before the pass reported %q, want one image left", got)
	}
	wantType("rev-4", "image/jpeg")

	runPass := func(number int, created time.Time) (said string) {
		t.Helper()
		pass := publish.ImagesJob(o, number, created).Spec.Template.Spec
		volumes := map[string]string{"/left": t.TempDir(), "/forms": t.TempDir()}
		for _, c := range append(slices.Clone(pass.InitContainers), pass.Containers...) {
			said = runStep(c, volumes)
		}
		return said
	}
	// The pod of the first pass waited for a node until its time was over.
	if got := runPass(1, time.Now().Add(-publish.ImagesTimeout)); identity.ParseImagesLeftReport(got) != 1 {
		t.Errorf("a pass with no time reported %q, want one image left", got)
	}
	wantType("rev-3", "image/jpeg")
	if got := rollback("rev-6"); identity.ParseImagesLeftReport(got) != 1 {
		t.Errorf("a rollback between two passes reported %q, want one image left", got)
	}
	if got := runPass(2, time.Now()); got != "" {
		t.Errorf("the next pass reported %q, want nothing left", got)
	}
	wantType("rev-3", "image/webp")
	if got := rollback("rev-5"); got != "" {
		t.Errorf("a rollback after the pass reported %q, want nothing left", got)
	}
	wantType("rev-5", "image/webp")
	wantType("rev-4", "image/jpeg")
	if got := store.keys("tea-x/web/rev-3.encoded/"); !slices.Equal(got, []string{variantPrefix + "late.gz", manifestKey, variantPrefix + "smaller/img/photo.jpg", variantPrefix + "webp/img/photo.jpg"}) {
		t.Errorf("beside the revision: %q", got)
	}
}

// gradient is a w by h image with some detail.
func gradient(w, h int) image.Image {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		x, y := i%w, i/w
		copy(m.Pix[4*i:], []byte{byte(x * 255 / w), byte(y * 255 / h), byte((x ^ y) * 3), 255})
	}
	return m
}
