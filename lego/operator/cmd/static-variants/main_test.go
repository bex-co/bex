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
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"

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

// runStep runs the step as the publish Job does and returns what it printed.
func (d dirs) runStep(t *testing.T, extra ...string) string {
	t.Helper()
	var stderr bytes.Buffer
	variants(append([]string{"-site", d.site, "-out", d.out, "-staging", d.staging}, extra...), &stderr)
	return stderr.String()
}

// written lists the files under the output directory, slash-separated.
func (d dirs) written(t *testing.T) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(d.out, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !e.IsDir() {
			rel, _ := filepath.Rel(d.out, p)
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
// decode to the file, at staticserver.VariantPath; a file at the bound, a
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
			want = append(want, staticserver.VariantPath(coding, rel))
		}
	}
	slices.Sort(want)
	if got := d.written(t); !slices.Equal(got, want) {
		t.Fatalf("variants written = %q, want %q", got, want)
	}
	for _, rel := range []string{"Build/WebBuild.wasm", "data/large.json"} {
		for _, coding := range staticserver.VariantCodings {
			encoded, err := os.ReadFile(filepath.Join(d.out, filepath.FromSlash(staticserver.VariantPath(coding, rel))))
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
	want := []string{staticserver.VariantPath("br", "real.json"), staticserver.VariantPath("gzip", "real.json")}
	slices.Sort(want)
	if got := d.written(t); !slices.Equal(got, want) {
		t.Fatalf("variants written = %q, want only the regular file's %q", got, want)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 2 {
		t.Errorf("the directory outside the site now holds %d entries, want its 2", len(entries))
	}
}

// Past the byte budget the step stops: whatever fit is kept whole, the
// variant it was writing is removed, nothing is left half-written, and the
// step reports why it stopped without failing.
func TestTheStepStopsCleanlyAtItsByteBudget(t *testing.T) {
	d := newDirs(t)
	writeFile(t, d.site, "a.json", compressible(threshold+1))
	writeFile(t, d.site, "b.json", compressible(threshold+1))
	// Enough for a.json's br variant (about 0.3 MiB) and not for both files.
	printed := d.runStep(t, "-max-bytes", fmt.Sprint(600<<10))
	got := d.written(t)
	if len(got) == 0 || len(got) >= 4 || got[0] != staticserver.VariantPath("br", "a.json") {
		t.Fatalf("variants written = %q, want a.json's br variant and not every variant", got)
	}
	for _, rel := range got {
		coding, file, _ := strings.Cut(rel, "/")
		encoded, err := os.ReadFile(filepath.Join(d.out, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(decode(t, coding, encoded), compressible(threshold+1)) {
			t.Errorf("kept variant %s of %s is not whole", coding, file)
		}
	}
	if !strings.Contains(printed, "byte budget") {
		t.Errorf("the step printed %q, want the byte budget named", printed)
	}
	d.assertNoPartial(t)
}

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
	d.assertNoPartial(t)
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
	want := []string{staticserver.VariantPath("br", "open.json"), staticserver.VariantPath("gzip", "open.json")}
	if got := d.written(t); !slices.Equal(got, want) {
		t.Fatalf("variants written = %q, want only open.json's %q", got, want)
	}
}

// Bad arguments or a missing site directory stop the step without a panic or
// an exit status: the publish goes on, served identity.
func TestTheStepNeverFailsThePublish(t *testing.T) {
	var stderr bytes.Buffer
	variants([]string{"-no-such-flag"}, &stderr)
	scratch := t.TempDir()
	out, staging := filepath.Join(scratch, "o"), filepath.Join(scratch, "s")
	missingSite := []string{"-site", "/no/such/dir", "-out", out, "-staging", staging}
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
