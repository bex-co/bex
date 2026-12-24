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
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/publish"
)

const (
	sitePrefix    = "tea-x/web/rev-3/"
	variantPrefix = "tea-x/web/rev-3.encoded/"
	manifestKey   = variantPrefix + "manifest.gz"
)

var testEnv = map[string]string{"AWS_ACCESS_KEY_ID": "AKIDEXAMPLE", "AWS_SECRET_ACCESS_KEY": "secret"}

// runPublish runs static-publish with args against the store at endpoint
// and returns its exit status and what it printed.
func runPublish(t *testing.T, endpoint string, args ...string) (int, string) {
	t.Helper()
	var stderr bytes.Buffer
	args = append(args[:1:1], append([]string{"-endpoint", endpoint, "-bucket", "bex-static"}, args[1:]...)...)
	code := run(context.Background(), args, func(k string) string { return testEnv[k] }, &stderr)
	return code, stderr.String()
}

// writeTree writes files (slash paths) under a new directory.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The stored type of every file is the one `aws s3 sync` stored: the golden
// file is what amazon/aws-cli:2.22.35 sent for each name, captured against a
// recording endpoint, every extension of Python 3.12.6's tables in two cases
// and the edge cases (no extension, dotfiles, compression suffixes, a dot in
// a directory). Never with a charset: the static server declares it.
func TestGuessTypeIsTheSyncsType(t *testing.T) {
	f, err := os.Open("testdata/awscli-2.22.35-types.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows := 0
	for scanner := bufio.NewScanner(f); scanner.Scan(); rows++ {
		name, want, ok := strings.Cut(scanner.Text(), "\t")
		if !ok {
			t.Fatalf("malformed golden line %q", scanner.Text())
		}
		if got := guessType(name); got != want {
			t.Errorf("guessType(%q) = %q, the sync stored %q", name, got, want)
		}
		if strings.Contains(want, ";") {
			t.Errorf("the sync stored a parameter on %q: %q", name, want)
		}
	}
	if rows < 390 {
		t.Fatalf("golden file has %d rows, want every captured name", rows)
	}
	for name, want := range map[string]string{
		"index.html": "text/html", "assets/app.js": "text/javascript", "README.md": "text/markdown",
		"clip.webm": "video/webm", "font.woff2": "", "x.tar.gz": "application/x-tar", "x.svgz": "image/svg+xml",
		".html": "", "LICENSE": "", "v1.2/file": "",
	} {
		if got := guessType(name); got != want {
			t.Errorf("guessType(%q) = %q, want %q", name, got, want)
		}
	}
}

// uploadFixture uploads a site and its variants over a store holding an
// earlier attempt's keys and other revisions', and returns the store.
func uploadFixture(t *testing.T) *fakeStore {
	t.Helper()
	store, server := newFakeStore(t)
	store.seed(sitePrefix+"stale.html", "text/html", []byte("old"))
	store.seed(variantPrefix+"br/stale.js", "", []byte("old"))
	store.seed(manifestKey, "", []byte("an earlier attempt's"))
	store.seed("tea-x/web/rev-30/index.html", "text/html", []byte("another revision"))
	store.seed("tea-x/web/rev-2.encoded/manifest.gz", "", []byte("another revision's"))
	site := writeTree(t, map[string]string{
		"index.html": "<h1>hi</h1>", "assets/app.js": "x()", "docs/a b#1?.md": "# md", "clip.webm": "v",
		".nojekyll": "", "LICENSE": "MIT", "日本/索引.html": "u",
	})
	if err := os.Symlink("/etc/passwd", filepath.Join(site, "leak")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("assets", filepath.Join(site, "linked-dir")); err != nil {
		t.Fatal(err)
	}
	variants := writeTree(t, map[string]string{"br/assets/app.js": "B", "gzip/assets/app.js": "G", "manifest.gz": "M"})
	code, said := runPublish(t, server.URL, "upload", "-prefix", sitePrefix, "-site", site, "-variants", variants)
	if code != 0 {
		t.Fatalf("upload = %d, %s", code, said)
	}
	return store
}

// An upload stores the site typed as the sync typed it, leaves symlinks out,
// removes the keys an earlier attempt left under the revision and nothing
// outside it, and stores the variants untyped.
func TestUploadStoresTheSiteAndItsVariants(t *testing.T) {
	store := uploadFixture(t)
	wantSite := []string{sitePrefix + ".nojekyll", sitePrefix + "LICENSE", sitePrefix + "assets/app.js", sitePrefix + "clip.webm",
		sitePrefix + "docs/a b#1?.md", sitePrefix + "index.html", sitePrefix + "日本/索引.html"}
	if got := store.keys(sitePrefix); !slices.Equal(got, wantSite) {
		t.Fatalf("site keys = %q, want %q", got, wantSite)
	}
	for key, want := range map[string]string{
		"index.html": "text/html", "assets/app.js": "text/javascript", "docs/a b#1?.md": "text/markdown",
		"clip.webm": "video/webm", "日本/索引.html": "text/html", "LICENSE": "", ".nojekyll": "",
	} {
		if got := store.object(sitePrefix + key).contentType; got != want && (want != "" || got != "application/octet-stream") {
			t.Errorf("%s stored as %q, want %q", key, got, want)
		}
	}
	if got := string(store.object(sitePrefix + "index.html").body); got != "<h1>hi</h1>" {
		t.Errorf("index.html = %q", got)
	}
	wantVariants := []string{variantPrefix + "br/assets/app.js", variantPrefix + "gzip/assets/app.js", manifestKey}
	if got := store.keys(variantPrefix); !slices.Equal(got, wantVariants) {
		t.Fatalf("variant keys = %q, want %q", got, wantVariants)
	}
	for _, key := range wantVariants {
		if o := store.object(key); (o.contentType != "" && o.contentType != "application/octet-stream") || o.encodingSent {
			t.Errorf("%s stored with type %q, encoding sent %t; want neither", key, o.contentType, o.encodingSent)
		}
	}
	if got := string(store.object(manifestKey).body); got != "M" {
		t.Errorf("manifest = %q, want this attempt's", got)
	}
	if store.object("tea-x/web/rev-30/index.html") == nil || store.object("tea-x/web/rev-2.encoded/manifest.gz") == nil {
		t.Error("the upload touched another revision")
	}
}

// The revision's manifest is removed before anything else, the variants go
// after the site, and the manifest after every variant, once.
func TestUploadRemovesTheManifestFirstAndStoresItLast(t *testing.T) {
	reqs := uploadFixture(t).requests()
	if reqs[0] != "DELETE "+manifestKey {
		t.Errorf("first request = %q, want the manifest's removal", reqs[0])
	}
	lastSite, firstVariant := -1, -1
	var variantPuts []string
	for i, r := range reqs {
		if strings.HasPrefix(r, "PUT "+sitePrefix) {
			lastSite = i
		}
		if strings.HasPrefix(r, "PUT "+variantPrefix) {
			if firstVariant < 0 {
				firstVariant = i
			}
			variantPuts = append(variantPuts, r)
		}
	}
	if lastSite < 0 || firstVariant < lastSite {
		t.Errorf("a variant was stored before the site: %q", reqs)
	}
	if len(variantPuts) != 3 || variantPuts[2] != "PUT "+manifestKey {
		t.Errorf("variant uploads = %q, want the variants, then the manifest once", variantPuts)
	}
}

// holdStep stands in for the variants step beside the upload: it holds the
// file at path locked, as cmd/static-variants does while it runs, until the
// returned func ends the step.
func holdStep(t *testing.T, path string) (end func()) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return func() { _ = f.Close() }
}

// Beside the variants step (w37/045), the upload stores the site while the
// step runs, and its variants and manifest only once the step has released
// its lock, whatever the step left: a step killed before its manifest leaves
// its finished variants stored and no manifest, so the revision is served as
// one published before manifests.
func TestUploadStoresTheVariantsOnceTheStepBesideItEnds(t *testing.T) {
	for name, left := range map[string]map[string]string{
		"the step ending":       {"br/app.js": "B", "gzip/app.js": "G", "manifest.gz": "M"},
		"the step killed early": {"br/app.js": "B"},
	} {
		t.Run(name, func(t *testing.T) {
			store, server := newFakeStore(t)
			store.seed(variantPrefix+"br/stale.js", "", []byte("an earlier attempt's"))
			site := writeTree(t, map[string]string{"index.html": "ok", "app.js": "x()"})
			volume := t.TempDir()
			tree, running := filepath.Join(volume, "encoded"), filepath.Join(volume, "running")
			if err := os.Mkdir(tree, 0o755); err != nil {
				t.Fatal(err)
			}
			end := holdStep(t, running)
			type result struct {
				code int
				said string
			}
			done := make(chan result, 1)
			go func() {
				code, said := runPublish(t, server.URL, "upload", "-prefix", sitePrefix, "-site", site, "-variants", tree, "-variants-running", running)
				done <- result{code, said}
			}()
			for deadline := time.Now().Add(10 * time.Second); len(store.keys(sitePrefix)) < 2; time.Sleep(5 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatalf("the site was not stored while the step ran: %q", store.requests())
				}
			}
			time.Sleep(50 * time.Millisecond)
			select {
			case r := <-done:
				t.Fatalf("the upload ended (%d, %s) while the step held its lock", r.code, r.said)
			default:
			}
			if got := store.keys(variantPrefix); !slices.Equal(got, []string{variantPrefix + "br/stale.js"}) {
				t.Fatalf("variant keys while the step ran = %q, want only the earlier attempt's", got)
			}
			for rel, body := range left {
				p := filepath.Join(tree, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			end()
			r := <-done
			if r.code != 0 || r.said != "" {
				t.Fatalf("upload = %d, %q; want 0 and nothing printed", r.code, r.said)
			}
			want := make([]string, 0, len(left))
			for rel := range left {
				want = append(want, variantPrefix+rel)
			}
			slices.Sort(want)
			if got := store.keys(variantPrefix); !slices.Equal(got, want) {
				t.Fatalf("variant keys = %q, want what the step left, %q", got, want)
			}
		})
	}
}

// A variants step that never takes its lock (it never started) holds the
// upload only stepStartWait, and the upload then stores what the step's
// volume holds.
func TestUploadDoesNotWaitOnAVariantsStepThatNeverStarted(t *testing.T) {
	defer func(wait time.Duration) { stepStartWait = wait }(stepStartWait)
	stepStartWait = 100 * time.Millisecond
	store, server := newFakeStore(t)
	site := writeTree(t, map[string]string{"index.html": "ok"})
	tree := t.TempDir()
	began := time.Now()
	code, said := runPublish(t, server.URL, "upload", "-prefix", sitePrefix, "-site", site, "-variants", tree,
		"-variants-running", filepath.Join(t.TempDir(), "running"))
	if code != 0 || !strings.Contains(said, "did not start") {
		t.Fatalf("upload = %d, %q; want 0, naming the step that did not start", code, said)
	}
	if waited := time.Since(began); waited < stepStartWait || waited > 5*time.Second {
		t.Errorf("the upload waited %s, want about %s", waited, stepStartWait)
	}
	if got := store.keys(sitePrefix); !slices.Equal(got, []string{sitePrefix + "index.html"}) {
		t.Errorf("site keys = %q", got)
	}
}

// Files from partSize up go in the sync's 8 MiB parts, so their store ETag is
// the one the sync gave them.
func TestUploadStoresALargeFileInTheSyncsParts(t *testing.T) {
	store, server := newFakeStore(t)
	big := bytes.Repeat([]byte("0123456789abcdef"), (partSize+partSize/2)/16)
	exact := bytes.Repeat([]byte{'x'}, partSize)
	site := writeTree(t, map[string]string{"video.mp4": string(big), "exact.bin": string(exact), "small.txt": "s"})
	if code, said := runPublish(t, server.URL, "upload", "-prefix", sitePrefix, "-site", site); code != 0 {
		t.Fatalf("upload = %d, %s", code, said)
	}
	if o := store.object(sitePrefix + "video.mp4"); o == nil || !bytes.Equal(o.body, big) ||
		o.etag != multipartETag([][]byte{big[:partSize], big[partSize:]}) || o.contentType != "video/mp4" {
		t.Fatalf("video.mp4 = %+v, want two 8 MiB-cut parts typed video/mp4", o)
	}
	if o := store.object(sitePrefix + "exact.bin"); o == nil || o.etag != multipartETag([][]byte{exact}) {
		t.Fatalf("a file of exactly partSize = %+v, want one part, as the sync's threshold is inclusive", o)
	}
	if o := store.object(sitePrefix + "small.txt"); o == nil || o.etag != md5ETag([]byte("s")) {
		t.Fatalf("small.txt = %+v, want one request", o)
	}
}

// A file the sync would have skipped with a warning is left out and the
// upload exits 2, the sync's status, after storing every other file.
func TestUploadSkipsWhatTheSyncSkippedAndSaysSo(t *testing.T) {
	store, server := newFakeStore(t)
	site := writeTree(t, map[string]string{"index.html": "ok"})
	if err := syscall.Mkfifo(filepath.Join(site, "pipe"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	code, said := runPublish(t, server.URL, "upload", "-prefix", sitePrefix, "-site", site)
	if code != 2 || !strings.Contains(said, `"pipe"`) {
		t.Fatalf("upload = %d, %q; want 2 naming the FIFO", code, said)
	}
	if got := store.keys(sitePrefix); !slices.Equal(got, []string{sitePrefix + "index.html"}) {
		t.Fatalf("site keys = %q", got)
	}
}

// A site that cannot be stored fails the attempt; variants that cannot be
// stored leave the site published; a manifest that cannot be removed stops
// the attempt before the site is touched.
func TestUploadFailures(t *testing.T) {
	site := writeTree(t, map[string]string{"index.html": "ok", "app.js": "x"})
	variants := writeTree(t, map[string]string{"br/app.js": "B", "manifest.gz": "M"})
	for name, tc := range map[string]struct {
		fail     func(op, key string) bool
		want     int
		siteKeys int
	}{
		"site":             {func(op, key string) bool { return op == "PUT" && key == sitePrefix+"app.js" }, 1, -1},
		"site listing":     {func(op, key string) bool { return op == "LIST" && key == sitePrefix }, 1, 0},
		"variants":         {func(op, key string) bool { return strings.HasPrefix(key, variantPrefix) && op != "DELETE" }, 0, 2},
		"manifest removal": {func(op, key string) bool { return op == "DELETE" && key == manifestKey }, 1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			store, server := newFakeStore(t)
			store.fail = tc.fail
			code, said := runPublish(t, server.URL, "upload", "-prefix", sitePrefix, "-site", site, "-variants", variants)
			if code != tc.want {
				t.Fatalf("upload = %d, %s; want %d", code, said, tc.want)
			}
			if got := len(store.keys(sitePrefix)); tc.siteKeys >= 0 && got != tc.siteKeys {
				t.Fatalf("site keys = %d, want %d", got, tc.siteKeys)
			}
		})
	}
}

// Requests carry no checksum the store did not ask for: not every
// S3-compatible store takes the SDK's trailing CRC.
func TestRequestsCarryNoUnaskedChecksum(t *testing.T) {
	store, server := newFakeStore(t)
	site := writeTree(t, map[string]string{"index.html": "ok", "big.bin": strings.Repeat("b", partSize)})
	if code, said := runPublish(t, server.URL, "upload", "-prefix", sitePrefix, "-site", site); code != 0 {
		t.Fatalf("upload = %d, %s", code, said)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	for i, h := range store.headers {
		for name := range h {
			if n := strings.ToLower(name); strings.HasPrefix(n, "x-amz-checksum-") || n == "x-amz-sdk-checksum-algorithm" || n == "x-amz-trailer" {
				t.Errorf("%s sent %s", store.log[i], name)
			}
		}
	}
}

const (
	sourcePrefix  = "tea-x/web/rev-1/"
	sourceEncoded = "tea-x/web/rev-1.encoded/"
)

// A copy restores the retained publication into the revision in the store,
// reading no object's bytes: keys whatever their characters, each with its
// type, the variants and the manifest after them, and nothing of an earlier
// attempt left beside them.
func TestCopyRestoresTheRetainedPublicationInTheStore(t *testing.T) {
	store, server := newFakeStore(t)
	names := map[string]string{"index.html": "text/html", "a b.html": "text/html", "q?x=1.css": "text/css", "h#1.js": "text/javascript",
		"p%20.txt": "text/plain", "plus+.txt": "text/plain", "日本/索引.html": "text/html", "LICENSE": ""}
	for name, typ := range names {
		store.seed(sourcePrefix+name, typ, []byte("v1 "+name))
	}
	store.seed(sourceEncoded+"br/index.html", "", []byte("B"))
	store.seed(sourceEncoded+"manifest.gz", "", []byte("M1"))
	store.seed(sitePrefix+"left-by-an-earlier-attempt.html", "text/html", []byte("x"))
	store.seed(variantPrefix+"gzip/old.js", "", []byte("x"))
	store.seed(manifestKey, "", []byte("stale"))
	term := filepath.Join(t.TempDir(), "termination-log")

	code, said := runPublish(t, server.URL, "copy", "-source", sourcePrefix, "-prefix", sitePrefix, "-termination-log", term)
	if code != 0 {
		t.Fatalf("copy = %d, %s", code, said)
	}
	want := make([]string, 0, len(names))
	for name, typ := range names {
		want = append(want, sitePrefix+name)
		o := store.object(sitePrefix + name)
		if o == nil || string(o.body) != "v1 "+name || o.contentType != typ {
			t.Errorf("%q restored as %+v, want its bytes typed %q", name, o, typ)
		}
	}
	slices.Sort(want)
	if got := store.keys(sitePrefix); !slices.Equal(got, want) {
		t.Fatalf("revision keys = %q, want %q", got, want)
	}
	if got := store.keys(variantPrefix); !slices.Equal(got, []string{variantPrefix + "br/index.html", manifestKey}) {
		t.Fatalf("variant keys = %q", got)
	}
	if got := string(store.object(manifestKey).body); got != "M1" {
		t.Errorf("manifest = %q, want the retained one", got)
	}
	reqs := store.requests()
	for _, r := range reqs {
		if strings.HasPrefix(r, "GET ") || strings.HasPrefix(r, "PUT ") {
			t.Errorf("copy moved bytes through itself: %q", r)
		}
	}
	if !slices.Contains(reqs, "DELETE "+manifestKey) || slices.Index(reqs, "DELETE "+manifestKey) > slices.Index(reqs, "COPY "+sitePrefix+"index.html") {
		t.Errorf("the stale manifest was not removed before the copy: %q", reqs)
	}
	var variantCopies []string
	for _, r := range reqs {
		if strings.HasPrefix(r, "COPY "+variantPrefix) {
			variantCopies = append(variantCopies, r)
		}
	}
	if len(variantCopies) != 2 || variantCopies[1] != "COPY "+manifestKey {
		t.Errorf("variant copies = %q, want the variant, then the manifest once", variantCopies)
	}
	if b, _ := os.ReadFile(term); len(b) != 0 {
		t.Errorf("a successful copy wrote %q", b)
	}
}

// An object from partSize up is copied in the sync's parts, so it keeps the
// store ETag a large file's validator comes from, and its type.
func TestCopyKeepsALargeObjectsETag(t *testing.T) {
	store, server := newFakeStore(t)
	big := bytes.Repeat([]byte("z"), 2*partSize+5)
	store.seedParts(sourcePrefix+"movie.mp4", "video/mp4", big, partSize)
	if code, said := runPublish(t, server.URL, "copy", "-source", sourcePrefix, "-prefix", sitePrefix); code != 0 {
		t.Fatalf("copy = %d, %s", code, said)
	}
	src, dst := store.object(sourcePrefix+"movie.mp4"), store.object(sitePrefix+"movie.mp4")
	if dst == nil || !bytes.Equal(dst.body, big) || dst.etag != src.etag || dst.contentType != "video/mp4" {
		t.Fatalf("copy = %+v, want the source's bytes, ETag %s and type", dst, src.etag)
	}
}

// Restoring nothing fails in the fetch's own sentence, and a store that
// cannot be read in the fetch's fixed platform-fault sentence, never the
// store's words.
func TestCopyRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		fail func(op, key string) bool
		seed bool
		code int
		want string
	}{
		"empty":      {nil, false, 3, "the retained publication tea-x/web/rev-1/ is empty or no longer available, so there is nothing to restore"},
		"unreadable": {func(op, key string) bool { return op == "LIST" }, true, 1, "the retained publication tea-x/web/rev-1/ could not be read from the static-site store; this is a platform fault, not a problem with your site"},
		"unwritable": {func(op, key string) bool { return op == "COPY" }, true, 1, "the retained publication tea-x/web/rev-1/ could not be restored into the new revision; this is a platform fault, not a problem with your site"},
	} {
		t.Run(name, func(t *testing.T) {
			store, server := newFakeStore(t)
			if tc.seed {
				store.seed(sourcePrefix+"index.html", "text/html", []byte("v1"))
			}
			store.seed("tea-x/web/rev-10/index.html", "text/html", []byte("not rev-1"))
			store.fail = tc.fail
			term := filepath.Join(t.TempDir(), "termination-log")
			code, _ := runPublish(t, server.URL, "copy", "-source", sourcePrefix, "-prefix", sitePrefix, "-termination-log", term)
			said, _ := os.ReadFile(term)
			if code != tc.code || strings.TrimSpace(string(said)) != tc.want || strings.Contains(string(said), "AccessDenied") {
				t.Fatalf("copy = %d, %q; want %d, %q", code, said, tc.code, tc.want)
			}
			if got := store.keys(sitePrefix); len(got) != 0 && tc.code == 3 {
				t.Fatalf("an empty source restored %q", got)
			}
		})
	}
}

// Variants are best effort: a revision published before them restores with
// none (and none of an earlier attempt's), and one whose variants cannot be
// copied still restores its files.
func TestCopyVariantsAreBestEffort(t *testing.T) {
	t.Run("none retained", func(t *testing.T) {
		store, server := newFakeStore(t)
		store.seed(sourcePrefix+"index.html", "text/html", []byte("v1"))
		store.seed(variantPrefix+"br/index.html", "", []byte("an earlier attempt's"))
		if code, said := runPublish(t, server.URL, "copy", "-source", sourcePrefix, "-prefix", sitePrefix); code != 0 {
			t.Fatalf("copy = %d, %s", code, said)
		}
		if got := store.keys(variantPrefix); len(got) != 0 {
			t.Fatalf("variant keys = %q, want none", got)
		}
	})
	t.Run("uncopyable", func(t *testing.T) {
		store, server := newFakeStore(t)
		store.seed(sourcePrefix+"index.html", "text/html", []byte("v1"))
		store.seed(sourceEncoded+"br/index.html", "", []byte("B"))
		store.fail = func(op, key string) bool { return op == "COPY" && strings.HasPrefix(key, variantPrefix) }
		if code, said := runPublish(t, server.URL, "copy", "-source", sourcePrefix, "-prefix", sitePrefix); code != 0 {
			t.Fatalf("copy = %d, %s", code, said)
		}
		if store.object(sitePrefix+"index.html") == nil {
			t.Fatal("the site was not restored")
		}
	})
}

func TestCopySourceEncodesEveryReservedByte(t *testing.T) {
	for key, want := range map[string]string{
		"a/b c.html":   "bex-static/a/b%20c.html",
		"a/q?x#y.css":  "bex-static/a/q%3Fx%23y.css",
		"a/p%20+&=.js": "bex-static/a/p%2520%2B%26%3D.js",
		"a/日.html":     "bex-static/a/%E6%97%A5.html",
		"a/~_-.txt":    "bex-static/a/~_-.txt",
	} {
		if got := copySource("bex-static", key); got != want {
			t.Errorf("copySource(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestRunRefusesMalformedArguments(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"sync"},
		{"upload", "-endpoint", "http://s", "-bucket", "b", "-prefix", "p/"},
		{"upload", "-endpoint", "http://s", "-bucket", "b", "-prefix", "no-slash", "-site", "/out"},
		{"copy", "-endpoint", "http://s", "-bucket", "b", "-prefix", "p/", "-source", "q"},
	} {
		if code := run(context.Background(), args, func(string) string { return "" }, &bytes.Buffer{}); code != 1 {
			t.Errorf("run(%q) = %d, want 1", args, code)
		}
	}
}

// The steps the publish Job runs are this command's: each container's own
// command line, with only its volumes and the endpoint moved to the test's.
func TestThePublishJobsStepsRunAgainstTheStore(t *testing.T) {
	store, server := newFakeStore(t)
	o := publish.Options{
		Image: "zot.bex-registry.svc:5000/web:gen-3", PublishPath: "dist", AppID: "web", AppUID: "uid-web",
		Workspace: "tea-x", Revision: "rev-3", Namespace: "bex-build", HelperImage: "ghcr.io/bex-co/bex:test",
		Store: publish.Store{Bucket: "bex-static", Endpoint: "https://s3.example.invalid", Secret: "bex-static-publish-s3"},
	}
	site := writeTree(t, map[string]string{"index.html": "v3"})
	variants := writeTree(t, map[string]string{"manifest.gz": "M3"})
	// The variants step beside the upload has ended: its lock is free.
	running := filepath.Join(t.TempDir(), "running")
	holdStep(t, running)()
	containers := publish.PublishJob(o).Spec.Template.Spec.Containers
	upload := containers[len(containers)-1]
	if upload.Name != "upload" || upload.Command[0] != publish.PublishBinary {
		t.Fatalf("upload runs %q", upload.Command)
	}
	args := retarget(upload.Command[1:], map[string]string{"https://s3.example.invalid": server.URL, "/out": site,
		"/variants/encoded": variants, "/variants/running": running})
	var said bytes.Buffer
	if code := run(context.Background(), args, func(k string) string { return testEnv[k] }, &said); code != 0 {
		t.Fatalf("upload step = %d, %s", code, said.String())
	}
	if got := store.keys("tea-x/web/"); !slices.Equal(got, []string{manifestKey, sitePrefix + "index.html"}) {
		t.Fatalf("stored %q", got)
	}

	o.Image, o.PublishPath, o.SourcePrefix, o.Revision = "", "", sitePrefix, "rev-4"
	said.Reset()
	term := filepath.Join(t.TempDir(), "termination-log")
	restore := publish.PublishJob(o).Spec.Template.Spec.Containers[0]
	args = retarget(restore.Command[1:], map[string]string{"https://s3.example.invalid": server.URL, "/dev/termination-log": term})
	if code := run(context.Background(), args, func(k string) string { return testEnv[k] }, &said); code != 0 {
		t.Fatalf("restore step = %d, %s", code, said.String())
	}
	if got := store.keys("tea-x/web/rev-4"); !slices.Equal(got, []string{"tea-x/web/rev-4.encoded/manifest.gz", "tea-x/web/rev-4/index.html"}) {
		t.Fatalf("restored %q", got)
	}
}

// retarget replaces each argument that moves names with its new value.
func retarget(args []string, moves map[string]string) []string {
	out := slices.Clone(args)
	for i, a := range out {
		if to, ok := moves[a]; ok {
			out[i] = to
		}
	}
	return out
}
