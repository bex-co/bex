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
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/operator/internal/identity"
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
// This file is the contract both sides share, beside where the manifest
// lives (identity.StaticManifestKey): what the publish writes (Manifest) and
// how the server reads it (parseManifest), then the server's use of it.

// maxManifestBytes bounds what a manifest costs the server to hold: its
// decompressed bytes and four bytes of index a record. The publish writes
// none past it, and the server reads none past it or a quarter of a site's
// cache share (cache.manifestBudget). About 130,000 files of 50-byte paths.
const maxManifestBytes = 8 << 20

// manifestHeader starts a manifest's decompressed bytes. Each record follows
// as name NUL size LF, sorted by name: a file's path under the revision
// ("docs/intro.html"), or "/" and a stored variant's VariantPath
// ("/br/data.json"), which no file's path begins with. A path holds no NUL,
// so a name ends at the first one even when it holds a line feed. A
// manifest with any other header is unreadable, so a later format reads as
// none on a server that predates it.
const manifestHeader = "bex-static-manifest 1\n"

// manifestRecordIndex is the index the server keeps of each record.
const manifestRecordIndex = 4

// Manifest is a revision's manifest as the publish (cmd/static-variants)
// builds it. Its zero value is empty and ready to use.
type Manifest struct {
	records []string
	bytes   int
	// unwritable marks a manifest that would mislead or not fit: a path
	// that is not UTF-8, or more records than maxManifestBytes holds.
	unwritable bool
}

// errNoManifest is Manifest.Write's answer for a manifest it must not write.
var errNoManifest = errors.New("staticserver: no manifest for this revision")

// AddFile lists the published file at sitePath, size bytes long.
func (m *Manifest) AddFile(sitePath string, size int64) {
	m.add(manifestName("", sitePath), size)
}

// AddVariant lists the stored coding variant of the file at sitePath, size
// bytes long.
func (m *Manifest) AddVariant(coding, sitePath string, size int64) {
	m.add(manifestName(coding, sitePath), size)
}

// manifestName is the name a manifest lists the file at sitePath under, or
// its stored coding variant when coding is set.
func manifestName(coding, sitePath string) string {
	if coding == "" {
		return strings.TrimPrefix(sitePath, "/")
	}
	return "/" + VariantPath(coding, sitePath)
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
	record := name + "\x00" + strconv.FormatInt(size, 10) + "\n"
	m.bytes += len(record) + manifestRecordIndex
	if len(manifestHeader)+m.bytes > maxManifestBytes {
		m.drop()
		return
	}
	m.records = append(m.records, record)
}

func (m *Manifest) drop() { m.records, m.unwritable = nil, true }

// Write writes the manifest to w, gzipped, or errNoManifest when it must not
// be written.
func (m *Manifest) Write(w io.Writer) error {
	if m.unwritable {
		return errNoManifest
	}
	// NUL sorts before every byte of a name, so records sort as their names.
	slices.Sort(m.records)
	gz := gzip.NewWriter(w)
	if _, err := io.WriteString(gz, manifestHeader); err != nil {
		return err
	}
	for _, record := range m.records {
		if _, err := io.WriteString(gz, record); err != nil {
			return err
		}
	}
	return gz.Close()
}

// manifestIndex is a revision's manifest as the server holds it: the
// decompressed records, and where each starts. Two allocations, whatever the
// count, and no pointer for the collector to follow but theirs.
type manifestIndex struct {
	records string
	starts  []uint32
}

// manifestOverhead is what a manifest's entry holds beyond its records and
// their index: the manifest itself and its two headers.
const manifestOverhead = 64

// charge is the in-memory cost of m (TestTheManifestChargeCoversItsMemory).
func (m *manifestIndex) charge() int64 {
	return int64(len(m.records)) + manifestRecordIndex*int64(cap(m.starts)) + manifestOverhead
}

// size is the size m lists for name, a file's path or a variant's name, and
// whether m lists it.
func (m *manifestIndex) size(name string) (int64, bool) {
	i, found := slices.BinarySearchFunc(m.starts, name, func(start uint32, name string) int {
		return strings.Compare(m.name(start), name)
	})
	if !found {
		return 0, false
	}
	end := len(m.records)
	if i+1 < len(m.starts) {
		end = int(m.starts[i+1])
	}
	start := int(m.starts[i]) + len(name) + 1
	n, _ := strconv.ParseInt(m.records[start:end-1], 10, 64) // parseManifest read it
	return n, true
}

// name is the name of the record at start.
func (m *manifestIndex) name(start uint32) string {
	rest := m.records[start:]
	return rest[:strings.IndexByte(rest, 0)]
}

// Why parseManifest refuses a manifest. A manifest that is unreadable or
// past its bound stays so, so it reads as none for the revision; only a
// fetch byte budget with no room for it is worth asking again.
var (
	errManifestUnreadable = errors.New("staticserver: unreadable revision manifest")
	errManifestTooLarge   = errors.New("staticserver: revision manifest past its bound")
)

// gzipFrame is a gzip member's header and trailer, with no file name.
const gzipFrame = 18

// parseManifest reads the gzipped manifest gz, holding at most budget bytes
// (manifestIndex.charge, less its overhead). The size its gzip trailer records is
// reserved from the fetch's byte budget (reserveFetchBytes), as a body is,
// before any byte is decompressed, and is the only allocation it decompresses
// into, so a gzip bomb costs nothing; a stream that runs past it, or ends
// short, is unreadable, as gzip's own checksum makes any other change.
func parseManifest(ctx context.Context, gz []byte, budget int64) (*manifestIndex, error) {
	if len(gz) < gzipFrame {
		return nil, errManifestUnreadable
	}
	n := int64(binary.LittleEndian.Uint32(gz[len(gz)-4:]))
	if n > budget {
		return nil, errManifestTooLarge
	}
	if !reserveFetchBytes(ctx, n) {
		return nil, ErrOverloaded
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, errManifestUnreadable
	}
	var b strings.Builder
	b.Grow(int(n))
	if _, err := io.CopyN(&b, zr, n); err != nil {
		return nil, errManifestUnreadable
	}
	var past [1]byte
	if _, err := io.ReadFull(zr, past[:]); !errors.Is(err, io.EOF) {
		return nil, errManifestUnreadable
	}
	data := b.String()
	records, ok := strings.CutPrefix(data, manifestHeader)
	if !ok {
		return nil, errManifestUnreadable
	}
	count := strings.Count(records, "\x00")
	if int64(len(records))+manifestRecordIndex*int64(count) > budget {
		return nil, errManifestTooLarge
	}
	if !reserveFetchBytes(ctx, manifestRecordIndex*int64(count)) {
		return nil, ErrOverloaded
	}
	m := &manifestIndex{records: records, starts: make([]uint32, 0, count)}
	prev := ""
	for at := 0; at < len(records); {
		name, next, ok := manifestRecord(records, at)
		// Strictly increasing, so a name is listed once and found by
		// binary search.
		if !ok || len(m.starts) > 0 && name <= prev {
			return nil, errManifestUnreadable
		}
		m.starts = append(m.starts, uint32(at))
		prev, at = name, next
	}
	return m, nil
}

// manifestRecord reads the record at records[at:]: its name, and where the
// next one starts. ok=false means it is malformed: an empty name, or a size
// that is not a decimal int64 in its shortest form.
func manifestRecord(records string, at int) (name string, next int, ok bool) {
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
var unlisted = Object{negative: true}

// listed is what the manifest of site's revision says of name (manifestIndex.size):
// whether the store may hold it, and the size it lists, -1 when there is no
// manifest to ask.
func (h *Handler) listed(ctx context.Context, site Site, name string) (size int64, ok bool) {
	m := h.manifestOf(ctx, site)
	if m == nil {
		return -1, true
	}
	return m.size(name)
}

// manifestOf is the manifest of the revision site serves, read once through
// the cache, the fetch gate and the singleflight like an object, or nil when
// there is none to use. A revision with none, or an unreadable one, is cached
// as a miss for good; a fetch that failed or was shed is not, so the next
// request asks again, and this one is served without it (manifestRead).
func (h *Handler) manifestOf(ctx context.Context, site Site) *manifestIndex {
	budget := h.cache.manifestBudget()
	if !h.manifests || budget <= 0 {
		return nil
	}
	if read, _ := ctx.Value(manifestReadKey{}).(*manifestRead); read != nil {
		read.mu.Lock()
		defer read.mu.Unlock()
		if !read.done {
			read.m, read.done = h.readManifest(ctx, site, budget), true
		}
		return read.m
	}
	return h.readManifest(ctx, site, budget)
}

// manifestRead is one request's answer from manifestOf: the lookups a request
// makes (a deep link's three candidates, its rewrite and its 404.html) ask
// once for a manifest that could not be read, not once each.
type manifestRead struct {
	mu   sync.Mutex
	done bool
	m    *manifestIndex
}

type manifestReadKey struct{}

// withManifestRead gives the request ctx belongs to its manifestRead.
func (h *Handler) withManifestRead(ctx context.Context) context.Context {
	if !h.manifests {
		return ctx
	}
	return context.WithValue(ctx, manifestReadKey{}, &manifestRead{})
}

// readManifest is manifestOf's read, of a manifest within budget.
func (h *Handler) readManifest(ctx context.Context, site Site, budget int64) *manifestIndex {
	key := site.manifestKey()
	ck := site.cacheKeyOf(key)
	obj, _, err := h.cachedOrShared(ctx, ck, func(recheck bool) (Object, error) {
		return h.fetchKey(ctx, site.AppID, key, ck, -1, func(ctx context.Context, obj Object) (Object, error) {
			m, err := parseManifest(ctx, obj.Body, budget)
			switch {
			case errors.Is(err, ErrOverloaded):
				return Object{}, err
			case err != nil:
				return Object{negative: true}, nil
			}
			return Object{manifest: m}, nil
		}, recheck)
	})
	if err != nil {
		return nil
	}
	return obj.manifest
}
