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

package staticmanifest

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"runtime"
	"strings"
	"testing"
)

// anyRoom has room for every manifest.
func anyRoom(int64) bool { return true }

// writeManifest is m gzipped, as the publish stores it.
func writeManifest(t *testing.T, m *Manifest) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := m.Write(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// A manifest's charge covers the heap it holds.
func TestTheChargeCoversTheMemory(t *testing.T) {
	var m Manifest
	for i := range 20000 {
		m.AddFile(fmt.Sprintf("docs/v%d/reference/section-%02d/page-%05d.html", i%5, i%40, i), int64(i*37))
	}
	gz := writeManifest(t, &m)
	var ms runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&ms)
	before := ms.HeapAlloc
	parsed, err := Parse(gz, MaxBytes, anyRoom)
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&ms)
	if held := int64(ms.HeapAlloc) - int64(before); held > parsed.Charge() {
		t.Fatalf("a manifest holds %d bytes of heap, more than the %d it is charged", held, parsed.Charge())
	}
	runtime.KeepAlive(parsed)
}

// The manifest a publish writes is the one the server reads: each name it
// added, file or variant, with its size, and no other, whatever the name
// holds.
func TestAManifestReadsBackWhatThePublishListed(t *testing.T) {
	files := map[string]int64{
		"index.html": 12, "a": 1, "a/b": 2, "ab": 3, "a b/naïve file.txt": 4, "line\nfeed.txt": 5,
		"404.html": 0, "big.wasm": 32<<20 + 1, "-dash": 6, "~tilde": 7,
	}
	var m Manifest
	for name, size := range files {
		m.AddFile("/"+name, size)
	}
	m.AddVariant("br", "/big.wasm", 9_000_000)
	m.AddVariant("gzip", "big.wasm", 11_000_000)
	parsed, err := Parse(writeManifest(t, &m), MaxBytes, anyRoom)
	if err != nil {
		t.Fatal(err)
	}
	for name, size := range files {
		if got, ok := parsed.Size(Name("", "/"+name)); !ok || got != size {
			t.Errorf("size(%q) = %d, %t; want %d", name, got, ok, size)
		}
	}
	for coding, size := range map[string]int64{"br": 9_000_000, "gzip": 11_000_000} {
		if got, ok := parsed.Size(Name(coding, "/big.wasm")); !ok || got != size {
			t.Errorf("%s variant size = %d, %t; want %d", coding, got, ok, size)
		}
	}
	for _, name := range []string{"", "/", "b", "a/", "a/b/c", "index.htm", "index.html\x00", "big.wasm.br", "/br/index.html", "br/big.wasm"} {
		if got, ok := parsed.Size(name); ok {
			t.Errorf("size(%q) = %d, listed; want unlisted", name, got)
		}
	}
}

// The publish writes no manifest it cannot describe the site with.
func TestAManifestThatCannotDescribeTheSiteIsNotWritten(t *testing.T) {
	for _, tc := range []struct {
		name string
		add  func(*Manifest)
	}{
		{"a path that is not UTF-8", func(m *Manifest) { m.AddFile("caf\xe9.html", 1) }},
		{"a NUL", func(m *Manifest) { m.AddFile("a\x00b", 1) }},
		{"past its bound", func(m *Manifest) {
			for i := range MaxBytes / 16 {
				m.AddFile(fmt.Sprintf("%010d", i), 1)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var m Manifest
			m.AddFile("index.html", 1)
			tc.add(&m)
			m.AddFile("later.html", 1)
			if err := m.Write(io.Discard); !errors.Is(err, ErrNone) {
				t.Errorf("Write = %v, want ErrNone", err)
			}
		})
	}
}

// gzipped is text as a gzip stream.
func gzipped(t *testing.T, text string) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	if _, err := io.WriteString(zw, text); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// withISize is gz with its trailer's recorded size replaced by n.
func withISize(gz []byte, n uint32) []byte {
	out := bytes.Clone(gz)
	binary.LittleEndian.PutUint32(out[len(out)-4:], n)
	return out
}

// A manifest that is not exactly what a publish writes is refused, and one
// past the budget is refused before a byte of it is decompressed.
func TestParseRefusesAnythingButAWellFormedManifest(t *testing.T) {
	good := gzipped(t, header+"a.html\x001\nb.html\x002\n")
	bomb := gzipped(t, header+strings.Repeat("a", 64<<20))
	for _, tc := range []struct {
		name string
		gz   []byte
		want error
	}{
		{"empty", nil, ErrUnreadable},
		{"truncated", append(bytes.Clone(good[:12]), good[len(good)-8:]...), ErrUnreadable},
		{"no header", gzipped(t, "a.html\x001\n"), ErrUnreadable},
		{"a later format", gzipped(t, "bex-static-manifest 2\na.html\x001\n"), ErrUnreadable},
		{"unsorted", gzipped(t, header+"b.html\x001\na.html\x002\n"), ErrUnreadable},
		{"a name twice", gzipped(t, header+"a.html\x001\na.html\x001\n"), ErrUnreadable},
		{"an empty name", gzipped(t, header+"\x001\n"), ErrUnreadable},
		{"no size", gzipped(t, header+"a.html\x00\n"), ErrUnreadable},
		{"a padded size", gzipped(t, header+"a.html\x0001\n"), ErrUnreadable},
		{"a negative size", gzipped(t, header+"a.html\x00-1\n"), ErrUnreadable},
		{"a size past int64", gzipped(t, header+"a.html\x0099999999999999999999\n"), ErrUnreadable},
		{"no final line feed", gzipped(t, header+"a.html\x001"), ErrUnreadable},
		{"a second gzip member", append(bytes.Clone(good), good...), ErrUnreadable},
		{"a trailer that understates", withISize(good, 10), ErrUnreadable},
		{"a trailer that overstates", withISize(good, uint32(len(header)+64)), ErrUnreadable},
		{"a gzip bomb", bomb, ErrTooLarge},
		{"a gzip bomb that understates", withISize(bomb, 64), ErrUnreadable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if m, err := Parse(tc.gz, MaxBytes, anyRoom); !errors.Is(err, tc.want) {
				t.Errorf("Parse = %v, %v; want %v", m, err, tc.want)
			}
		})
	}
	if _, err := Parse(good, 16, anyRoom); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Parse over a 16-byte budget = %v, want ErrTooLarge", err)
	}
	if m, err := Parse(good, MaxBytes, anyRoom); err != nil || len(m.starts) != 2 {
		t.Errorf("Parse(well-formed) = %v, %v; want its two records", m, err)
	}
}

// A manifest whose gzip trailer records more than the budget is refused
// before a byte of it is decompressed, however much it would decompress to.
func TestAGzipBombIsRefusedBeforeItIsDecompressed(t *testing.T) {
	bomb := gzipped(t, header+strings.Repeat("a", 64<<20))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := Parse(bomb, MaxBytes, anyRoom)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Parse(bomb) = %v, want ErrTooLarge", err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 1<<20 {
		t.Errorf("Parse allocated %d bytes for a 64 MiB bomb, want it refused before decompressing", allocated)
	}
}

// The images left are listed under names of their own beside the files and
// forms, which read as they did, and come back by path with their sizes.
func TestAManifestListsTheImagesLeft(t *testing.T) {
	files := map[string]int64{"index.html": 12, "a.png": 100, "left/b c.jpg": 200, "left/zé.png": 300, "leftover.png": 400, "sme/x.png": 5}
	left := map[string]int64{"left/b c.jpg": 200, "left/zé.png": 300, "a.png": 100}
	var m Manifest
	for name, size := range files {
		m.AddFile(name, size)
	}
	m.AddVariant(ImageWebP, "leftover.png", 40)
	m.AddVariant(ImageWebP, "a.png", 10)
	for name, size := range left {
		if !m.AddImageLeft(name, size) {
			t.Errorf("no room for %s", name)
		}
	}
	index, err := Parse(writeManifest(t, &m), MaxBytes, anyRoom)
	if err != nil {
		t.Fatal(err)
	}
	if got := maps.Collect(index.ImagesLeft()); !maps.Equal(got, left) {
		t.Errorf("images left = %v, want %v", got, left)
	}
	for range index.ImagesLeft() {
		break // the first is enough
	}
	for name, size := range files {
		if got, ok := index.Size(name); !ok || got != size {
			t.Errorf("Size(%q) = %d, %t; want %d", name, got, ok, size)
		}
	}
	for name, want := range map[string]bool{
		"/webp/a.png": true, "/smaller/a.png": true, "/webp/left/b c.jpg": true, "/webp/leftover.png": false, "/webp/index.html": false,
		"/br/a.png": false, "/left/a.png": false, "a.png": false, "webp/a.png": false, "": false, "/": false, "/webp": false, "/webp/": false,
	} {
		if got := index.FormOfImageLeft(name); got != want {
			t.Errorf("FormOfImageLeft(%q) = %t, want %t", name, got, want)
		}
	}
	if none, err := Parse(writeManifest(t, &Manifest{}), MaxBytes, anyRoom); err != nil || len(maps.Collect(none.ImagesLeft())) != 0 {
		t.Errorf("an empty manifest lists images left (%v)", err)
	}
}

// An image left that does not fit stays unlisted, where a file that does not
// would cost the revision its manifest.
func TestImagesLeftNeverCostTheManifest(t *testing.T) {
	var m Manifest
	for i := range MaxBytes / 32 {
		m.AddFile(fmt.Sprintf("%019d.png", i), 1)
	}
	listed := 0
	for i := range MaxBytes / 32 {
		if m.AddImageLeft(fmt.Sprintf("%019d.png", i), 1) {
			listed++
		}
	}
	index, err := Parse(writeManifest(t, &m), MaxBytes, anyRoom)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(maps.Collect(index.ImagesLeft())); got != listed || listed == 0 || listed == MaxBytes/32 {
		t.Errorf("%d images left of %d are listed, and %d were reported so", got, MaxBytes/32, listed)
	}
	if _, ok := index.Size(fmt.Sprintf("%019d.png", MaxBytes/32-1)); !ok {
		t.Error("a file is missing")
	}
}

// A late manifest lists the forms made so far and the images still left, each
// read back by what it is, and says whether another is to come.
func TestALateManifestListsWhatIsStillLeft(t *testing.T) {
	var m Manifest
	m.AddVariant(ImageWebP, "a.png", 10)
	m.AddVariant(ImageSmaller, "a.png", 20)
	m.AddVariant(ImageWebP, "d/b.png", 30)
	m.AddImageStillLeft("c.png", 400)
	late, err := Parse(writeManifest(t, &m), MaxBytes, anyRoom)
	if err != nil {
		t.Fatal(err)
	}
	for form, want := range map[string]map[string]int64{ImageWebP: {"a.png": 10, "d/b.png": 30}, ImageSmaller: {"a.png": 20}, "br": {}} {
		if got := maps.Collect(late.Variants(form)); !maps.Equal(got, want) {
			t.Errorf("%s forms = %v, want %v", form, got, want)
		}
	}
	if got := maps.Collect(late.ImagesLeft()); !maps.Equal(got, map[string]int64{"c.png": 400}) || !late.HasImagesLeft() {
		t.Errorf("images left = %v, and there are some: %t", got, late.HasImagesLeft())
	}
	m = Manifest{}
	m.AddVariant(ImageWebP, "a.png", 10)
	if last, err := Parse(writeManifest(t, &m), MaxBytes, anyRoom); err != nil || last.HasImagesLeft() {
		t.Errorf("a manifest that lists no image left says that it does (%v)", err)
	}
}

// The images listed as left are as many as the late manifest has room for the
// forms of, beside the first in the server's budget for both, and for an image
// that is still left in place of its forms.
func TestTheLateManifestHasRoomForEveryImageLeft(t *testing.T) {
	const size = 1_234_567
	var m Manifest
	images := 0
	for {
		name := fmt.Sprintf("img/a directory/%09d.jpg", images)
		m.AddFile(name, size)
		if !m.AddImageLeft(name, size) {
			break
		}
		images++
	}
	first, err := Parse(writeManifest(t, &m), MaxBytes, anyRoom)
	if err != nil {
		t.Fatal(err)
	}
	var late Manifest
	for name := range first.ImagesLeft() {
		for _, form := range ImageForms {
			late.AddVariant(form, name, size-1)
		}
	}
	second, err := Parse(writeManifest(t, &late), MaxBytes-first.Charge(), anyRoom)
	if err != nil {
		t.Fatalf("the late manifest of %d images does not fit beside the first: %v", images, err)
	}
	if room := MaxBytes - first.Charge() - second.Charge(); images < 20000 || room > 1<<10 {
		t.Errorf("%d images are listed, with %d bytes to spare", images, room)
	}
	late = Manifest{}
	for name, size := range first.ImagesLeft() {
		late.AddImageStillLeft(name, size)
	}
	if still, err := Parse(writeManifest(t, &late), MaxBytes-first.Charge(), anyRoom); err != nil || len(maps.Collect(still.ImagesLeft())) != images {
		t.Errorf("a late manifest with all %d images still left does not fit (%v)", images, err)
	}
}
