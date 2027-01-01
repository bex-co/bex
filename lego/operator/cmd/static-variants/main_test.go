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

package main

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/andybalholm/brotli"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/stagesignal"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
	"github.com/bex-co/bex/lego/operator/internal/staticserver"
)

// threshold is the server's encode bound: a compressible file larger than it
// gets variants.
const threshold = 8 << 20

// compressible is size bytes of JSON lines.
func compressible(size int) []byte {
	var b bytes.Buffer
	b.Grow(size + 64)
	for i := 0; b.Len() < size; i++ {
		fmt.Fprintf(&b, "{\"id\":%d,\"name\":\"item-%d\"},\n", i, i*7)
	}
	return b.Bytes()[:size]
}

func writeFile(t *testing.T, root, rel string, body []byte) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

// dirs is one run's site, output and staging directories.
type dirs struct{ site, out, staging string }

func newDirs(t *testing.T) dirs {
	t.Helper()
	base := t.TempDir()
	d := dirs{
		site:    filepath.Join(base, "out"),
		out:     filepath.Join(base, "variants", "encoded"),
		staging: filepath.Join(base, "variants", "partial"),
	}
	if err := os.MkdirAll(d.site, 0o755); err != nil {
		t.Fatal(err)
	}
	return d
}

// relativeDirs is newDirs by relative paths, for a site path near the store's
// 1,024 bytes: macOS refuses a whole path that long.
func relativeDirs(t *testing.T) dirs {
	t.Helper()
	t.Chdir(filepath.Dir(newDirs(t).site))
	return dirs{site: "out", out: filepath.Join("variants", "encoded"), staging: filepath.Join("variants", "partial")}
}

// testPrefix is the revision prefix the publish Job passes (-prefix).
const testPrefix = "tea-x/web/rev-3/"

// runStep runs the step as the publish Job does and returns what it printed.
func (d dirs) runStep(t *testing.T, extra ...string) string {
	t.Helper()
	var stderr bytes.Buffer
	flags := []string{"-site", d.site, "-out", d.out, "-staging", d.staging, "-prefix", testPrefix}
	variants(slices.Concat(flags, extra), &stderr)
	return stderr.String()
}

// written lists the variants under the output directory, slash-separated:
// every file there but the manifest and what names the images left.
func (d dirs) written(t *testing.T) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(d.out, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(d.out, p)
		if !e.IsDir() && rel != identity.StaticManifestName && rel != staticmanifest.LeftFile {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	return files
}

// manifest is what the manifest the step wrote lists, name to size, read as
// the format documents it (docs/ADR029-static-sites.md § Revision manifest),
// or nil when it wrote none.
func (d dirs) manifest(t *testing.T) map[string]int64 {
	t.Helper()
	gz, err := os.ReadFile(filepath.Join(d.out, identity.StaticManifestName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	text := string(decode(t, "gzip", gz))
	records, ok := strings.CutPrefix(text, "bex-static-manifest 1\n")
	if !ok {
		t.Fatalf("manifest begins %.40q, want its header", text)
	}
	listed := map[string]int64{}
	prev := ""
	for records != "" {
		name, rest, _ := strings.Cut(records, "\x00")
		digits, rest, ok := strings.Cut(rest, "\n")
		size, err := strconv.ParseInt(digits, 10, 64)
		if !ok || err != nil || name <= prev {
			t.Fatalf("malformed or unsorted manifest record %q after %q", name, prev)
		}
		listed[name], prev, records = size, name, rest
	}
	return listed
}

// sizes is what the manifest lists for files: each path's length.
func sizes(files map[string][]byte) map[string]int64 {
	listed := map[string]int64{}
	for rel, body := range files {
		listed[rel] = int64(len(body))
	}
	return listed
}

// variantSizes adds the variants the step wrote under the output directory
// to listed, as the manifest names them: "/<coding>/<path>".
func (d dirs) variantSizes(t *testing.T, listed map[string]int64) map[string]int64 {
	t.Helper()
	for _, rel := range d.written(t) {
		info, err := os.Stat(filepath.Join(d.out, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		listed["/"+rel] = info.Size()
	}
	return listed
}

func (d dirs) assertNoPartial(t *testing.T) {
	t.Helper()
	left, err := os.ReadDir(d.staging)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("%d partial variants left behind", len(left))
	}
}

func decode(t *testing.T, coding string, encoded []byte) []byte {
	t.Helper()
	var r io.Reader = brotli.NewReader(bytes.NewReader(encoded))
	if coding == "gzip" {
		zr, err := gzip.NewReader(bytes.NewReader(encoded))
		if err != nil {
			t.Fatal(err)
		}
		r = zr
	}
	decoded, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("decode %s: %v", coding, err)
	}
	return decoded
}

// A 20 MiB JSON file and a 60 MiB .wasm get a br and a gzip variant that
// decode to the file, at staticmanifest.VariantPath; a file at the bound, a
// small .js and an .mp4 get none, and the step prints nothing.
func TestTheStepWritesVariantsOfLargeCompressibleFilesOnly(t *testing.T) {
	d := newDirs(t)
	files := map[string][]byte{
		"data/large.json":           compressible(20 << 20),
		"Build/WebBuild.wasm":       compressible(60 << 20),
		"at-the-bound.json":         compressible(threshold),
		"assets/app.js":             compressible(4 << 20),
		"media/movie.mp4":           compressible(40 << 20),
		"a dir/naïve file.txt":      compressible(threshold + 1),
		"index.html":                []byte("<h1>hi</h1>"),
		"Build/WebBuild.data":       compressible(threshold + 1),
		"fonts/sans.woff2":          compressible(threshold + 1),
		"downloads/archive.json.gz": compressible(threshold + 1),
	}
	for rel, body := range files {
		writeFile(t, d.site, rel, body)
	}
	if printed := d.runStep(t); printed != "" {
		t.Errorf("the step printed %q, want nothing", printed)
	}
	want := make([]string, 0, 3*len(staticserver.VariantCodings))
	for _, rel := range []string{"Build/WebBuild.wasm", "a dir/naïve file.txt", "data/large.json"} {
		for _, coding := range staticserver.VariantCodings {
			want = append(want, staticmanifest.VariantPath(coding, rel))
		}
	}
	slices.Sort(want)
	if got := d.written(t); !slices.Equal(got, want) {
		t.Fatalf("variants written = %q, want %q", got, want)
	}
	if got, want := d.manifest(t), d.variantSizes(t, sizes(files)); !maps.Equal(got, want) {
		t.Errorf("manifest = %v, want every file and variant with its size, %v", got, want)
	}
	for _, rel := range []string{"Build/WebBuild.wasm", "data/large.json"} {
		for _, coding := range staticserver.VariantCodings {
			encoded, err := os.ReadFile(filepath.Join(d.out, filepath.FromSlash(staticmanifest.VariantPath(coding, rel))))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(decode(t, coding, encoded), files[rel]) {
				t.Errorf("%s variant of %s does not decode to the file", coding, rel)
			}
			if len(encoded) >= len(files[rel])/2 {
				t.Errorf("%s variant of %s is %d bytes for %d, want compressed", coding, rel, len(encoded), len(files[rel]))
			}
		}
	}
	d.assertNoPartial(t)
}

// A symlink in the staged site is never followed: neither a link to a large
// file outside the site nor a link to a directory outside it gets a variant,
// and nothing is written outside the output directory.
func TestTheStepNeverFollowsASymlink(t *testing.T) {
	d := newDirs(t)
	outside := t.TempDir()
	writeFile(t, outside, "secret.json", compressible(threshold+1))
	writeFile(t, outside, "dir/inner.json", compressible(threshold+1))
	if err := os.Symlink(filepath.Join(outside, "secret.json"), filepath.Join(d.site, "linked.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "dir"), filepath.Join(d.site, "linked-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", filepath.Join(d.site, "etc")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, d.site, "real.json", compressible(threshold+1))
	d.runStep(t)
	want := []string{staticmanifest.VariantPath("br", "real.json"), staticmanifest.VariantPath("gzip", "real.json")}
	slices.Sort(want)
	if got := d.written(t); !slices.Equal(got, want) {
		t.Fatalf("variants written = %q, want only the regular file's %q", got, want)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 2 {
		t.Errorf("the directory outside the site now holds %d entries, want its 2", len(entries))
	}
	listed := d.variantSizes(t, map[string]int64{"real.json": threshold + 1})
	if got := d.manifest(t); !maps.Equal(got, listed) {
		t.Errorf("manifest = %v, want the regular file and its variants only, %v", got, listed)
	}
}

// Git metadata, which the server never serves, is neither listed nor
// compressed, whether a directory or a submodule's .git file.
func TestTheStepLeavesGitMetadataOut(t *testing.T) {
	d := newDirs(t)
	writeFile(t, d.site, ".git/objects/pack/huge.json", compressible(threshold+1))
	writeFile(t, d.site, ".git/HEAD", []byte("ref: refs/heads/main\n"))
	writeFile(t, d.site, "vendor/lib/.git", []byte("gitdir: ../../.git/modules/lib\n"))
	writeFile(t, d.site, "vendor/lib/lib.js", []byte("lib()"))
	writeFile(t, d.site, ".github/workflow.yml", []byte("on: push"))
	d.runStep(t)
	if got := d.written(t); len(got) != 0 {
		t.Errorf("variants written = %q, want none for git metadata", got)
	}
	want := map[string]int64{"vendor/lib/lib.js": 5, ".github/workflow.yml": 8}
	if got := d.manifest(t); !maps.Equal(got, want) {
		t.Errorf("manifest = %v, want %v", got, want)
	}
}

// Past the byte budget the step stops: whatever fit is kept whole, the
// variants it was writing are removed, nothing is left half-written, the
// encoders together never write more than the budget, and the step reports
// why it stopped without failing.
func TestTheStepStopsCleanlyAtItsByteBudget(t *testing.T) {
	d := newDirs(t)
	names := []string{"a.json", "b.json", "c.json", "d.json"}
	for _, name := range names {
		writeFile(t, d.site, name, compressible(threshold+1))
	}
	// Room for a few of the eight variants (about 0.3 MiB each) and not all.
	const budget = 1 << 20
	printed := d.runStep(t, "-max-bytes", fmt.Sprint(budget))
	got := d.written(t)
	if len(got) == 0 || len(got) >= 2*len(names) {
		t.Fatalf("variants written = %q, want some and not every variant", got)
	}
	var total int64
	for _, rel := range got {
		coding, file, _ := strings.Cut(rel, "/")
		encoded, err := os.ReadFile(filepath.Join(d.out, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		total += int64(len(encoded))
		if !bytes.Equal(decode(t, coding, encoded), compressible(threshold+1)) {
			t.Errorf("kept variant %s of %s is not whole", coding, file)
		}
	}
	if total > budget {
		t.Errorf("the encoders wrote %d variant bytes, past the %d-byte budget", total, budget)
	}
	if !strings.Contains(printed, "byte budget") {
		t.Errorf("the step printed %q, want the byte budget named", printed)
	}
	// Every file is listed, and only the variants written.
	listed := map[string]int64{}
	for _, name := range names {
		listed[name] = threshold + 1
	}
	if got, want := d.manifest(t), d.variantSizes(t, listed); !maps.Equal(got, want) {
		t.Errorf("manifest = %v, want every file and only the variants written, %v", got, want)
	}
	d.assertNoPartial(t)
}

// The encoders share the budget: what they take together never passes it,
// whichever of them asks, and what one could not write is given back.
func TestTheBudgetIsSharedExactly(t *testing.T) {
	b := &budget{left: 1000, deadline: time.Now().Add(time.Minute)}
	var wg sync.WaitGroup
	var taken atomic.Int64
	for range 50 {
		wg.Go(func() {
			for range 100 {
				if b.take(7) {
					taken.Add(7)
				}
			}
		})
	}
	wg.Wait()
	if taken.Load() != 994 || b.left != 6 {
		t.Fatalf("taken %d, left %d; want 994 taken and 6 left of 1000", taken.Load(), b.left)
	}
	w := &budgetWriter{w: shortWriter{}, b: b}
	if n, err := w.Write([]byte("abcdef")); n != 3 || err != nil || b.left != 3 {
		t.Fatalf("short write = %d, %v, left %d; want 3 written and 3 left", n, err, b.left)
	}
}

// shortWriter writes half of what it is given.
type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) / 2, nil }

// Past the time budget the step stops the same way.
func TestTheStepStopsCleanlyAtItsTimeBudget(t *testing.T) {
	d := newDirs(t)
	writeFile(t, d.site, "a.json", compressible(threshold+1))
	printed := d.runStep(t, "-max-duration", "0s")
	if got := d.written(t); len(got) != 0 {
		t.Fatalf("variants written = %q, want none", got)
	}
	if !strings.Contains(printed, "time budget") {
		t.Errorf("the step printed %q, want the time budget named", printed)
	}
	if got, want := d.manifest(t), map[string]int64{"a.json": threshold + 1}; !maps.Equal(got, want) {
		t.Errorf("manifest = %v, want the file and no variant, %v", got, want)
	}
	d.assertNoPartial(t)
}

// A site the manifest cannot describe gets none, silently, and nothing half
// written: a path that is not UTF-8, which the store would hold under no
// name the manifest can be sure of, and a directory the walk cannot read,
// whose files the manifest would leave out. Its variants are written as
// before.
func TestTheStepWritesNoManifestItCannotBeSureOf(t *testing.T) {
	t.Run("an unreadable directory", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a directory whatever its mode")
		}
		d := newDirs(t)
		writeFile(t, d.site, "index.html", []byte("home"))
		writeFile(t, d.site, "locked/page.html", []byte("page"))
		locked := filepath.Join(d.site, "locked")
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		if printed := d.runStep(t); printed != "" {
			t.Errorf("the step printed %q, want nothing", printed)
		}
		if got := d.manifest(t); got != nil {
			t.Errorf("manifest = %v, want none", got)
		}
		d.assertNoPartial(t)
	})
}

// A file whose key the store cannot name (not UTF-8, holding a line feed,
// past 1,024 bytes under the revision prefix), which the upload leaves out,
// is not in the manifest, and a directory under a bad name leaves nothing in
// it there; the manifest is still written and lists every other file, a
// UTF-8 name that is not ASCII among them (w8-routine/m988).
func TestTheManifestLeavesOutWhatTheStoreCannotName(t *testing.T) {
	d := newDirs(t)
	// APFS (macOS) refuses the name, so no site built there holds one.
	if err := os.WriteFile(filepath.Join(d.site, "caf\xe9-l1.txt"), []byte("x"), 0o644); errors.Is(err, syscall.EILSEQ) {
		t.Skip("this filesystem refuses a name that is not UTF-8")
	} else if err != nil {
		t.Fatal(err)
	}
	deep := strings.Repeat(strings.Repeat("d", 200)+"/", 5) + "f.txt"
	for _, rel := range []string{"docs/\xff/x.html", "a\nb.txt", deep} {
		writeFile(t, d.site, rel, []byte("x"))
	}
	files := map[string][]byte{
		"café.txt": []byte("utf-8"), "index.html": []byte("home"), "large.json": compressible(threshold + 1),
	}
	for rel, body := range files {
		writeFile(t, d.site, rel, body)
	}
	if printed := d.runStep(t); printed != "" {
		t.Errorf("the step printed %q, want nothing", printed)
	}
	if got, want := d.manifest(t), d.variantSizes(t, sizes(files)); !maps.Equal(got, want) {
		t.Fatalf("manifest = %v, want %v", got, want)
	}
	d.assertNoPartial(t)
}

// The manifest lists a file whose key is exactly the store's 1,024 bytes and
// leaves out one a byte longer, as the upload stores them; a file gets each
// variant whose own key the store can name and no other, and is served
// identity without them.
func TestTheStepNamesOnlyKeysTheStoreCanName(t *testing.T) {
	d := relativeDirs(t)
	variantPrefix := identity.StaticVariantPrefix(testPrefix)
	dirs := strings.Repeat(strings.Repeat("d", 199)+"/", 4)
	// path is the site path whose key under testPrefix is keyBytes long.
	path := func(keyBytes int, ext string) string {
		return dirs + strings.Repeat("n", keyBytes-len(testPrefix)-len(dirs)-len(ext)) + ext
	}
	// The br variant's key is the longest the store names; the gzip one's is
	// two bytes longer.
	brOnly := path(identity.MaxStaticKeyBytes-len(variantPrefix+"br/")+len(testPrefix), ".json")
	noVariant := path(identity.MaxStaticKeyBytes, ".json")
	tooLong := path(identity.MaxStaticKeyBytes+1, ".json")
	large := compressible(threshold + 1)
	for _, rel := range []string{brOnly, noVariant, tooLong} {
		writeFile(t, d.site, rel, large)
	}
	d.runStep(t)
	if got, want := d.written(t), []string{staticmanifest.VariantPath("br", brOnly)}; !slices.Equal(got, want) {
		t.Fatalf("variants written = %.60q, want only the br variant of the file whose br key fits", got)
	}
	if key := variantPrefix + staticmanifest.VariantPath("br", brOnly); len(key) != identity.MaxStaticKeyBytes {
		t.Fatalf("the br variant's key is %d bytes, want exactly %d", len(key), identity.MaxStaticKeyBytes)
	}
	want := d.variantSizes(t, map[string]int64{brOnly: int64(len(large)), noVariant: int64(len(large))})
	if got := d.manifest(t); !maps.Equal(got, want) {
		t.Fatalf("manifest lists %d names, want the two files whose keys fit and the one variant written", len(got))
	}
}

// A file the step cannot read gets no variant, and the others still do.
func TestTheStepSkipsAnUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	d := newDirs(t)
	writeFile(t, d.site, "locked.json", compressible(threshold+1))
	if err := os.Chmod(filepath.Join(d.site, "locked.json"), 0); err != nil {
		t.Fatal(err)
	}
	writeFile(t, d.site, "open.json", compressible(threshold+1))
	d.runStep(t)
	want := []string{staticmanifest.VariantPath("br", "open.json"), staticmanifest.VariantPath("gzip", "open.json")}
	if got := d.written(t); !slices.Equal(got, want) {
		t.Fatalf("variants written = %q, want only open.json's %q", got, want)
	}
}

// A large file that is not the one the walk listed any more, a FIFO no one
// writes or another regular file, gets no variant and does not hold the step:
// the site's other files get theirs.
func TestTheStepEncodesNoFileSwappedInAfterTheListing(t *testing.T) {
	for name, swap := range map[string]func(path string) error{
		"a FIFO no one writes": func(p string) error { return syscall.Mkfifo(p, 0o644) },
		"another regular file": func(p string) error { return os.WriteFile(p, compressible(threshold+1), 0o644) },
	} {
		t.Run(name, func(t *testing.T) {
			d := newDirs(t)
			for _, dir := range []string{d.out, d.staging} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			site, err := os.OpenRoot(d.site)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = site.Close() }()
			names := []string{"a.json", "b.json"}
			large := make([]siteFile, 0, len(names))
			for _, rel := range names {
				writeFile(t, d.site, rel, compressible(threshold+1))
				listed, err := site.Lstat(rel)
				if err != nil {
					t.Fatal(err)
				}
				large = append(large, siteFile{rel: rel, listed: listed})
			}
			swapped := filepath.Join(d.site, "a.json")
			// Moved, not removed: a new file could be given its inode.
			if err := errors.Join(os.Rename(swapped, filepath.Join(t.TempDir(), "a")), swap(swapped)); err != nil {
				t.Fatal(err)
			}

			done := make(chan error, 1)
			go func() {
				done <- encodeAll(site, large, identity.StaticVariantPrefix(testPrefix), d.out, d.staging,
					&budget{left: 512 << 20, deadline: time.Now().Add(time.Minute)}, &staticmanifest.Manifest{})
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("the variants stopped: %v", err)
				}
			case <-time.After(30 * time.Second):
				t.Fatal("the step waited on a file swapped in")
			}
			want := []string{staticmanifest.VariantPath("br", "b.json"), staticmanifest.VariantPath("gzip", "b.json")}
			if got := d.written(t); !slices.Equal(got, want) {
				t.Errorf("variants written = %q, want only b.json's %q", got, want)
			}
			d.assertNoPartial(t)
		})
	}
}

// Bad arguments or a missing site directory stop the step without a panic or
// an exit status: the publish goes on, served identity.
func TestTheStepNeverFailsThePublish(t *testing.T) {
	var stderr bytes.Buffer
	variants([]string{"-no-such-flag"}, &stderr)
	scratch := t.TempDir()
	out, staging := filepath.Join(scratch, "o"), filepath.Join(scratch, "s")
	missingSite := []string{"-site", "/no/such/dir", "-out", out, "-staging", staging, "-prefix", testPrefix}
	variants(missingSite, &stderr)
	variants(nil, &stderr)
	if !strings.Contains(stderr.String(), "required") || !strings.Contains(stderr.String(), "stopped") {
		t.Errorf("the step printed %q, want each problem named", stderr.String())
	}
	// An empty site still leaves an output directory for the upload to sync.
	d := newDirs(t)
	d.runStep(t)
	if info, err := os.Stat(d.out); err != nil || !info.IsDir() {
		t.Fatalf("output directory = %v, %v; want it to exist", info, err)
	}
}

// The step holds -running locked from the moment the file appears until
// every variant and the manifest are in place: the upload beside it stores
// them once the lock is free (w37/045). A lock the step cannot take stops
// nothing.
func TestTheStepHoldsItsLockUntilItsOutputIsInPlace(t *testing.T) {
	d := newDirs(t)
	running := filepath.Join(filepath.Dir(d.out), "running")
	if err := os.MkdirAll(filepath.Dir(running), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, d.site, "a.json", compressible(threshold+1))
	done := make(chan string, 1)
	go func() { done <- d.runStep(t, "-running", running) }()
	held := false
	for watching := true; watching; {
		select {
		case printed := <-done:
			if printed != "" {
				t.Errorf("the step printed %q, want nothing", printed)
			}
			watching = false
		default:
			switch lockState(t, running) {
			case "held":
				held = true
			case "free":
				// Released: everything the upload stores is already there.
				if got := d.written(t); len(got) != len(staticserver.VariantCodings) || d.manifest(t) == nil {
					t.Fatalf("the lock was free with variants %q and manifest %v, want both variants and the manifest",
						got, d.manifest(t))
				}
			}
			time.Sleep(time.Millisecond)
		}
	}
	if !held {
		t.Error("the step never held its lock while it ran")
	}
	if got := lockState(t, running); got != "free" {
		t.Errorf("after the step the lock is %s, want free", got)
	}

	t.Run("a lock it cannot take", func(t *testing.T) {
		d := newDirs(t)
		writeFile(t, d.site, "a.json", compressible(threshold+1))
		unlockable := filepath.Join(t.TempDir(), "no", "such", "running")
		if printed := d.runStep(t, "-running", unlockable); !strings.Contains(printed, "static-variants: ") {
			t.Errorf("the step printed %q, want the lock's failure", printed)
		}
		if got := d.written(t); len(got) != len(staticserver.VariantCodings) || d.manifest(t) == nil {
			t.Errorf("variants %q, manifest %v; want both written as without the lock", got, d.manifest(t))
		}
	})
}

// lockState is "absent", "held" or "free": whether the file at path exists
// and another open file holds it locked.
func lockState(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "absent"
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); errors.Is(err, syscall.EWOULDBLOCK) {
		return "held"
	} else if err != nil {
		t.Fatal(err)
	}
	return "free"
}

// With the staging step beside it (w37/m1147), the step holds its lock
// while it waits for the site, so the upload waits for it, and reads the
// site only once the staging step says it is staged. A site that was not
// staged gets no variant and no manifest, and the step exits
// stagesignal.NotStagedExit.
func TestTheStepWaitsForTheStagingStepBesideIt(t *testing.T) {
	for name, staged := range map[string]bool{"staged": true, "not staged": false} {
		t.Run(name, func(t *testing.T) {
			d := newDirs(t)
			scratch := t.TempDir()
			running, signal := filepath.Join(scratch, "running"), filepath.Join(scratch, "variants")
			type result struct {
				code    int
				printed string
			}
			done := make(chan result, 1)
			go func() {
				var stderr bytes.Buffer
				code := variants([]string{"-site", d.site, "-out", d.out, "-staging", d.staging, "-prefix", testPrefix,
					"-running", running, "-staged", signal}, &stderr)
				done <- result{code, stderr.String()}
			}()
			for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
				if info, err := os.Lstat(signal); err == nil && info.Mode()&fs.ModeNamedPipe != 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the step made no FIFO")
				}
			}
			w, err := os.OpenFile(signal, os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = w.Close() }()
			if _, err := w.Write([]byte{stagesignal.Started}); err != nil {
				t.Fatal(err)
			}
			// The staging step copies the site while the step waits.
			writeFile(t, d.site, "a.json", compressible(threshold+1))
			time.Sleep(50 * time.Millisecond)
			if got := lockState(t, running); got != "held" {
				t.Fatalf("while it waits for the site the lock is %s, want held", got)
			}
			// The output directory, made as the encoding starts, is not there.
			nothingWritten := func() bool { _, err := os.Stat(d.out); return errors.Is(err, fs.ErrNotExist) }
			if !nothingWritten() {
				t.Fatal("the step wrote its output before the site was staged")
			}
			if staged {
				if _, err := w.Write([]byte{stagesignal.Staged}); err != nil {
					t.Fatal(err)
				}
			}
			_ = w.Close()
			r := <-done
			if staged {
				if r.code != 0 || r.printed != "" || len(d.written(t)) != len(staticserver.VariantCodings) || d.manifest(t) == nil {
					t.Fatalf("step = %d, %q, variants %q; want 0, nothing printed and every variant", r.code, r.printed, d.written(t))
				}
			} else if r.code != stagesignal.NotStagedExit || !strings.Contains(r.printed, "no variant was written") ||
				!nothingWritten() {
				t.Fatalf("step = %d, %q; want %d and no output", r.code, r.printed, stagesignal.NotStagedExit)
			}
			if got := lockState(t, running); got != "free" {
				t.Errorf("after the step the lock is %s, want free", got)
			}
		})
	}
}
