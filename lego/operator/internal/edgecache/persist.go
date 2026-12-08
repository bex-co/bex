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

package edgecache

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A tier replica's cache outlives its proxy process and its pod (w9/m850,
// ADR004 § Edge caching, "The cache outlives a tier pod"). Every entry carries
// the stamps it was filled under, and an entry reaches a cache whose stamps
// differ from them by no path: not reloaded from disk after a restart in place
// (here), not handed over by a leaving peer and not read from a peer on a miss
// (transfer.go). So whatever replica holds an entry and however it got there,
// one filled before a manual purge, a successful deploy or a profile switch the
// cache has taken is never served again.

// stamps are what an entry was filled under: the purge stamp and the cache
// revision a tier pod's control file carried (control.go), and the profile.
// Every change of them empties the cache, so the entries a cache holds carry
// its current stamps.
type stamps struct {
	purgedAt, revision, profile string
}

// metaSuffix names an entry's metadata file in a persisting cache
// (Config.Persist): one per stored entry, beside its body file.
const metaSuffix = ".meta"

// record is an entry as it leaves the process: its metadata file in a
// persisting cache, and the head of a transfer between peers. One encoding
// serves both, so a reloaded and a transferred entry are the same entry.
type record struct {
	Key    string      `json:"key"`
	Status int         `json:"status"`
	Header http.Header `json:"header"`
	Size   int64       `json:"size"`
	// Body is the body file's name in the cache's directory, none for an empty
	// body. A transfer sends the body after the record instead.
	Body                 string        `json:"body,omitempty"`
	Born                 time.Time     `json:"born"`
	Expires              time.Time     `json:"expires"`
	RetainUntil          time.Time     `json:"retainUntil"`
	Stored               time.Time     `json:"stored"`
	StaleWhileRevalidate time.Duration `json:"staleWhileRevalidate,omitempty"`
	StaleIfError         time.Duration `json:"staleIfError,omitempty"`
	MustRevalidate       bool          `json:"mustRevalidate,omitempty"`
	PurgedAt             string        `json:"purgedAt,omitempty"`
	Revision             string        `json:"revision,omitempty"`
	Profile              string        `json:"profile"`
}

func recordOf(e *entry) record {
	body := ""
	if e.file != "" {
		body = filepath.Base(e.file)
	}
	return record{
		Key: e.key, Status: e.status, Header: e.header, Size: e.size, Body: body,
		Born: e.born, Expires: e.expires, RetainUntil: e.retainUntil, Stored: e.stored,
		StaleWhileRevalidate: e.staleWhileRevalidate, StaleIfError: e.staleIfError, MustRevalidate: e.mustRevalidate,
		PurgedAt: e.stamps.purgedAt, Revision: e.stamps.revision, Profile: e.stamps.profile,
	}
}

var errBadRecord = errors.New("edgecache: malformed entry record")

// encodeRecord is e's record, its body named by file name in a metadata file
// (withFile) and not at all in a transfer. JSON carries only UTF-8, and would
// replace any other byte of a header value with U+FFFD, so an entry whose key
// or header is not UTF-8 has no record: it is neither reloaded nor
// transferred, and only refills.
func encodeRecord(e *entry, withFile bool) ([]byte, error) {
	rec := recordOf(e)
	if !withFile {
		rec.Body = ""
	}
	if !utf8.ValidString(rec.Key) {
		return nil, errBadRecord
	}
	for name, values := range rec.Header {
		if !utf8.ValidString(name) {
			return nil, errBadRecord
		}
		for _, v := range values {
			if !utf8.ValidString(v) {
				return nil, errBadRecord
			}
		}
	}
	return json.Marshal(rec)
}

// decodeRecord reads one record; anything but a whole, well-formed one is
// errBadRecord. A metadata file a crash cut short does not parse, since the
// record's closing brace is its last byte.
func decodeRecord(raw []byte) (record, error) {
	var rec record
	if err := json.Unmarshal(raw, &rec); err != nil {
		return rec, errBadRecord
	}
	if rec.Key == "" || rec.Status < 100 || rec.Status > 599 || rec.Size < 0 || rec.Header == nil ||
		strings.ContainsAny(rec.Body, `/\`) || rec.Body == "." || rec.Body == ".." {
		return rec, errBadRecord
	}
	return rec, nil
}

// entry is rec's entry, its body (if any) in file.
func (rec record) entry(file string) *entry {
	return &entry{
		key: rec.Key, status: rec.Status, header: rec.Header, file: file, size: rec.Size,
		born: rec.Born, expires: rec.Expires, retainUntil: rec.RetainUntil, stored: rec.Stored,
		staleWhileRevalidate: rec.StaleWhileRevalidate, staleIfError: rec.StaleIfError, mustRevalidate: rec.MustRevalidate,
		stamps: stamps{purgedAt: rec.PurgedAt, revision: rec.Revision, profile: rec.Profile},
	}
}

// writeMeta gives e, about to be stored in a persisting cache, its metadata
// file: a new file of its own, never one another entry holds, written whole
// before the entry is stored. A failure leaves e without one: it is stored all
// the same and only does not outlive the process.
func (h *Handler) writeMeta(e *entry) {
	if !h.cfg.Persist || e.meta != "" {
		return
	}
	raw, err := encodeRecord(e, true)
	if err != nil {
		return
	}
	f, err := os.CreateTemp(h.cfg.Dir, "*"+metaSuffix)
	if err != nil {
		return
	}
	_, werr := f.Write(raw)
	if cerr := f.Close(); werr != nil || cerr != nil {
		_ = os.Remove(f.Name())
		return
	}
	e.meta = f.Name()
}

// load reads what a persisting cache's directory holds when the process
// starts: the entries a previous process stored there, whole, with their
// bodies. A metadata file that does not parse, a body file of another size
// than its record says, a body no record names (a fill cut short) and every
// older record of a key are removed. The entries wait in h.reloaded, served by
// nothing, until the first control read keeps those its stamps allow
// (restore).
func (h *Handler) load() error {
	dir := h.cfg.Dir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	names, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	latest := map[string]*entry{}
	for _, name := range names {
		if name.IsDir() || !strings.HasSuffix(name.Name(), metaSuffix) {
			continue
		}
		e, ok := readMeta(dir, filepath.Join(dir, name.Name()))
		if !ok {
			continue
		}
		// Of two records of a key the later is kept: the other is what a
		// replacement left as the process died.
		if prev, dup := latest[e.key]; !dup || e.stored.After(prev.stored) {
			latest[e.key] = e
		}
	}
	keep := map[string]bool{}
	for _, e := range latest {
		keep[e.meta] = true
		if e.file != "" {
			keep[e.file] = true
		}
	}
	for _, name := range names {
		if path := filepath.Join(dir, name.Name()); !keep[path] {
			if err := os.RemoveAll(path); err != nil {
				return err
			}
		}
	}
	h.reloaded = make([]*entry, 0, len(latest))
	for _, e := range latest {
		h.reloaded = append(h.reloaded, e)
	}
	// The most recently stored first: restore keeps them in that order.
	slices.SortFunc(h.reloaded, func(a, b *entry) int { return b.stored.Compare(a.stored) })
	return nil
}

// readMeta reads the entry the metadata file at meta records, reporting false
// when it is not whole or its body file is not the size it records.
func readMeta(dir, meta string) (*entry, bool) {
	raw, err := os.ReadFile(meta)
	if err != nil {
		return nil, false
	}
	rec, err := decodeRecord(raw)
	if err != nil {
		return nil, false
	}
	file := ""
	if rec.Body != "" {
		file = filepath.Join(dir, rec.Body)
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() || info.Size() != rec.Size {
			return nil, false
		}
	} else if rec.Size != 0 {
		return nil, false
	}
	e := rec.entry(file)
	e.meta = meta
	return e, true
}

// restore ends a persisting cache's reload at its first control read, once
// the cache's stamps are the ones the read gave: it keeps every reloaded entry
// filled under those same stamps and still retainable, most recently stored
// first and within the cache's bounds, and removes the rest. An entry kept
// answers as it would have before the restart. A purge, a deploy or a switch
// the file does not show yet empties the cache when it does, as it empties a
// proxy that never stopped. It reports how many entries it kept and dropped.
func (h *Handler) restore() (kept, dropped int) {
	h.mu.Lock()
	defer h.unlock()
	now := h.cfg.Now()
	for _, e := range h.reloaded {
		size, index := h.charge(e)
		if _, live := h.entries[e.key]; live || e.stamps != h.stamps || !e.isRetainable(now) ||
			!h.within(h.size+size, h.index+index) {
			h.unlinkLocked(e)
			dropped++
			continue
		}
		h.entries[e.key] = h.lru.PushBack(e)
		h.size += size
		h.index += index
		h.retainFileLocked(e.file)
		kept++
	}
	h.reloaded = nil
	return kept, dropped
}
