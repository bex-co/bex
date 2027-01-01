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

// Package staticmanifest is the contract between what a static site's publish
// stores beside a revision and the static server that serves it (w37/m1137,
// docs/ADR029-static-sites.md § Revision manifest): what a manifest lists,
// under which names, and how it is written and read. The publish's steps
// (cmd/static-variants, internal/staticpublish) and the server
// (internal/staticserver) share it; it links nothing of theirs.
package staticmanifest

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The forms of an image stored beside a revision's codings (w8-routine/m1002,
// ADR029 § Images). Each is there only if it is smaller than what it is sent
// in place of, so the manifest says which bodies a request can get: the WebP
// is smaller than the other form and the published file, and the other form,
// in the image's own format, than the published file.
const (
	ImageWebP    = "webp"
	ImageSmaller = "smaller"
)

// ImageForms are the forms of an image that may be stored.
var ImageForms = []string{ImageWebP, ImageSmaller}

// imageLeft names, as a coding does, an image left to the pass after the deploy
// (w8-routine/m1003), which is every one a publish lists since w8-routine/611:
// the revision's late manifest (identity.StaticLateManifestKey) lists its forms,
// once there is one, or lists it as left again where another pass is to make
// them (w8-routine/620). Nothing is stored under it.
const imageLeft = "left"

// LeftFile is the file beside the forms in which the step of a pass that makes
// them tells the step that stores them which images it did not get to: their
// paths, each ended by a NUL.
const LeftFile = imageLeft

// MaxBytes bounds what a manifest costs the server to hold: its decompressed
// bytes and four bytes of index a record. The publish writes none past it, and
// the server reads none past it or a quarter of a site's cache share. About
// 130,000 files of 50-byte paths.
const MaxBytes = 8 << 20

// LateWindow is the longest after a publish that a revision's late manifest may
// change. The operator starts no pass that could still store one after it
// (controller.staticImagesStartWindow, publish.ImagesTimeout), and the server
// then asks for none any more.
const LateWindow = 6 * time.Hour

// header starts a manifest's decompressed bytes. Each record follows as name
// NUL size LF, sorted by name: a file's path under the revision
// ("docs/intro.html"), or "/" and a stored variant's VariantPath
// ("/br/data.json"), or an image left ("/left/img/a.png", imageLeft), which no
// file's path begins with. A path holds no NUL,
// so a name ends at the first one even when it holds a line feed. A
// manifest with any other header is unreadable, so a later format reads as
// none on a server that predates it. A record of a kind the server does not
// know is one it never asks for.
const header = "bex-static-manifest 1\n"

// recordIndex is the index the server keeps of each record.
const recordIndex = 4

// VariantPath is where the coding variant of the file at sitePath lives
// under its revision's identity.StaticVariantPrefix: "<coding>/<site path>".
// An image's form goes by its name as a coding does.
func VariantPath(coding, sitePath string) string {
	return coding + "/" + strings.TrimPrefix(sitePath, "/")
}

// CutImageForm is the form and the site path that variantPath is the
// VariantPath of, where it is that of a form of an image.
func CutImageForm(variantPath string) (form, sitePath string, ok bool) {
	form, sitePath, ok = strings.Cut(variantPath, "/")
	return form, sitePath, ok && slices.Contains(ImageForms, form)
}

// Name is the name a manifest lists the file at sitePath under, or its stored
// coding variant when coding is set.
func Name(coding, sitePath string) string {
	if coding == "" {
		return strings.TrimPrefix(sitePath, "/")
	}
	return "/" + VariantPath(coding, sitePath)
}

// Manifest is a revision's manifest as the publish (cmd/static-variants)
// builds it, or its late one as the image pass does (internal/staticpublish). Its zero value is empty and ready to use.
type Manifest struct {
	records []string
	bytes   int
	// late is what the forms of the images left may take of a late manifest.
	late int
	// unwritable marks a manifest that would mislead or not fit: a path
	// that is not UTF-8, or more records than MaxBytes holds.
	unwritable bool
}

// ErrNone is Manifest.Write's answer for a manifest it must not write.
var ErrNone = errors.New("staticmanifest: no manifest for this revision")

// AddFile lists the published file at sitePath, size bytes long.
func (m *Manifest) AddFile(sitePath string, size int64) {
	m.add(Name("", sitePath), size)
}

// AddVariant lists the stored coding variant of the file at sitePath, size
// bytes long.
func (m *Manifest) AddVariant(coding, sitePath string, size int64) {
	m.add(Name(coding, sitePath), size)
}

// AddImageLeft lists the image at sitePath, size bytes published, as one left
// to the pass after the deploy, and reports whether it did. An image there is
// no room for stays unlisted, and the manifest stays whole: the server holds a
// revision's two manifests within MaxBytes together, so there has to be room
// for the image's forms in the late one too, about 30,000 images in all.
func (m *Manifest) AddImageLeft(sitePath string, size int64) bool {
	name := Name(imageLeft, sitePath)
	late := m.late
	for _, form := range ImageForms { // each smaller than the image
		late += len(record(Name(form, sitePath), size)) + recordIndex
	}
	if m.unwritable || 2*(len(header)+indexOverhead)+m.bytes+len(record(name, size))+recordIndex+late > MaxBytes {
		return false
	}
	m.late = late
	m.add(name, size)
	return !m.unwritable
}

// AddImageStillLeft lists the image at sitePath, size bytes published, in a late
// manifest, as one that a pass did not get to and the next one is to. It has the
// room AddImageLeft kept for the image's forms.
func (m *Manifest) AddImageStillLeft(sitePath string, size int64) {
	m.add(Name(imageLeft, sitePath), size)
}

func record(name string, size int64) string {
	return name + "\x00" + strconv.FormatInt(size, 10) + "\n"
}

func (m *Manifest) add(name string, size int64) {
	if m.unwritable {
		return
	}
	// The store holds a key only as UTF-8, and a key it holds otherwise
	// would have no name the manifest can be sure of.
	if name == "" || !utf8.ValidString(name) || strings.IndexByte(name, 0) >= 0 || size < 0 {
		m.drop()
		return
	}
	r := record(name, size)
	m.bytes += len(r) + recordIndex
	if len(header)+m.bytes > MaxBytes {
		m.drop()
		return
	}
	m.records = append(m.records, r)
}

func (m *Manifest) drop() { m.records, m.unwritable = nil, true }

// Write writes the manifest to w, gzipped, or ErrNone when it must not
// be written.
func (m *Manifest) Write(w io.Writer) error {
	if m.unwritable {
		return ErrNone
	}
	// NUL sorts before every byte of a name, so records sort as their names.
	slices.Sort(m.records)
	gz := gzip.NewWriter(w)
	if _, err := io.WriteString(gz, header); err != nil {
		return err
	}
	for _, r := range m.records {
		if _, err := io.WriteString(gz, r); err != nil {
			return err
		}
	}
	return gz.Close()
}

// Index is a manifest as its reader holds it: the decompressed records, and
// where each starts. Two allocations, whatever the count, and no pointer for
// the collector to follow but theirs.
type Index struct {
	records string
	starts  []uint32
}

// indexOverhead is what an Index holds beyond its records and their index:
// itself and its two headers.
const indexOverhead = 64

// Charge is the in-memory cost of m (TestTheChargeCoversTheMemory).
func (m *Index) Charge() int64 {
	return int64(len(m.records)) + recordIndex*int64(cap(m.starts)) + indexOverhead
}

// Size is the size m lists for name, a file's path or a variant's name, and
// whether m lists it.
func (m *Index) Size(name string) (int64, bool) {
	i, found := m.search(name)
	if !found {
		return 0, false
	}
	return m.sizeAt(i, name), true
}

// search is where the record of name is, or would be, and whether it is there.
func (m *Index) search(name string) (int, bool) {
	return slices.BinarySearchFunc(m.starts, name, func(start uint32, name string) int {
		return strings.Compare(m.name(start), name)
	})
}

// sizeAt is the size of record i, whose name is name.
func (m *Index) sizeAt(i int, name string) int64 {
	end := len(m.records)
	if i+1 < len(m.starts) {
		end = int(m.starts[i+1])
	}
	start := int(m.starts[i]) + len(name) + 1
	n, _ := strconv.ParseInt(m.records[start:end-1], 10, 64) // Parse read it
	return n
}

// ImagesLeft is every image m lists as left, by its path under the revision,
// with the size it was published at.
func (m *Index) ImagesLeft() iter.Seq2[string, int64] { return m.Variants(imageLeft) }

// HasImagesLeft reports whether m lists an image as left. A late manifest that
// does is not the revision's last.
func (m *Index) HasImagesLeft() bool {
	for range m.ImagesLeft() {
		return true
	}
	return false
}

// Variants is every file m lists a coding variant of, by its path under the
// revision, with the variant's size.
func (m *Index) Variants(coding string) iter.Seq2[string, int64] {
	return func(yield func(string, int64) bool) {
		prefix := Name(coding, "")
		for i, _ := m.search(prefix); i < len(m.starts); i++ {
			name := m.name(m.starts[i])
			sitePath, ok := strings.CutPrefix(name, prefix)
			if !ok || !yield(sitePath, m.sizeAt(i, name)) {
				return
			}
		}
	}
}

// FormOfImageLeft reports whether name is that of a form of an image m lists
// as left, which the revision's late manifest may list.
func (m *Index) FormOfImageLeft(name string) bool {
	variant, ok := strings.CutPrefix(name, "/")
	if !ok {
		return false
	}
	_, sitePath, ok := CutImageForm(variant)
	if ok {
		_, ok = m.Size(Name(imageLeft, sitePath))
	}
	return ok
}

// name is the name of the record at start.
func (m *Index) name(start uint32) string {
	rest := m.records[start:]
	return rest[:strings.IndexByte(rest, 0)]
}

// Why Parse refuses a manifest. One that is unreadable or past its bound stays
// so; one there was no room for just then is worth asking again.
var (
	ErrUnreadable = errors.New("staticmanifest: unreadable revision manifest")
	ErrTooLarge   = errors.New("staticmanifest: revision manifest past its bound")
	ErrNoRoom     = errors.New("staticmanifest: no room to read the revision manifest")
)

// gzipFrame is a gzip member's header and trailer, with no file name.
const gzipFrame = 18

// Parse reads the gzipped manifest gz, holding at most budget bytes (Charge,
// less its overhead). It asks reserve for the size its gzip trailer records
// before any byte is decompressed, and that is the only allocation it
// decompresses into, so a gzip bomb costs nothing; a stream that runs past it,
// or ends short, is unreadable, as gzip's own checksum makes any other change.
func Parse(gz []byte, budget int64, reserve func(n int64) bool) (*Index, error) {
	if len(gz) < gzipFrame {
		return nil, ErrUnreadable
	}
	n := int64(binary.LittleEndian.Uint32(gz[len(gz)-4:]))
	if n > budget {
		return nil, ErrTooLarge
	}
	if !reserve(n) {
		return nil, ErrNoRoom
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, ErrUnreadable
	}
	var b strings.Builder
	b.Grow(int(n))
	if _, err := io.CopyN(&b, zr, n); err != nil {
		return nil, ErrUnreadable
	}
	var past [1]byte
	if _, err := io.ReadFull(zr, past[:]); !errors.Is(err, io.EOF) {
		return nil, ErrUnreadable
	}
	data := b.String()
	records, ok := strings.CutPrefix(data, header)
	if !ok {
		return nil, ErrUnreadable
	}
	count := strings.Count(records, "\x00")
	if int64(len(records))+recordIndex*int64(count) > budget {
		return nil, ErrTooLarge
	}
	if !reserve(recordIndex * int64(count)) {
		return nil, ErrNoRoom
	}
	m := &Index{records: records, starts: make([]uint32, 0, count)}
	prev := ""
	for at := 0; at < len(records); {
		name, next, ok := readRecord(records, at)
		// Strictly increasing, so a name is listed once and found by
		// binary search.
		if !ok || len(m.starts) > 0 && name <= prev {
			return nil, ErrUnreadable
		}
		m.starts = append(m.starts, uint32(at))
		prev, at = name, next
	}
	return m, nil
}

// readRecord reads the record at records[at:]: its name, and where the
// next one starts. ok=false means it is malformed: an empty name, or a size
// that is not a decimal int64 in its shortest form.
func readRecord(records string, at int) (name string, next int, ok bool) {
	rest := records[at:]
	nul := strings.IndexByte(rest, 0)
	if nul <= 0 {
		return "", 0, false
	}
	lf := strings.IndexByte(rest[nul:], '\n')
	if lf < 0 {
		return "", 0, false
	}
	digits := rest[nul+1 : nul+lf]
	if size, err := strconv.ParseInt(digits, 10, 64); err != nil || size < 0 || digits != strconv.FormatInt(size, 10) {
		return "", 0, false
	}
	return rest[:nul], at + nul + lf + 1, true
}
