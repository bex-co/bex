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
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
)

// Keys move between a tier's replicas whenever one leaves or joins (w9/m850):
// rendezvous hashing (peers.go) gives a leaving replica's keys to the others
// and a joining one the keys it wins. Both moves are warm:
//
//   - Read-through: when the owner of a resource misses it, it asks the other
//     peers for a stored copy (a peek) before it fills from the app. A
//     replica that joins, or that takes over a lost replica's keys, takes
//     them over from whoever holds them.
//   - Handoff: a replica told to stop pushes its entries, hottest first, to
//     the peers that own them once it is gone, until its budget ends
//     (Handoff). What it does not reach refills.
//
// A transfer is between replicas only. It carries HopHeader and
// TransferHeader, and a replica answers it only from a peer: a peek from a
// current one, a push from a current one or one that left within
// peerLeaveGrace, since a leaving replica pushes after its peers dropped it.
// From anyone else the header is dropped and the request served as any other;
// the app never sees it. A transferred entry keeps its stamps, and a replica
// stores one only under the same stamps as its own (persist.go).

// TransferHeader marks a transfer between replicas: "peek" asks for the page
// stored for the request, "push" hands one over.
const TransferHeader = "X-Bex-Edge-Cache-Transfer"

const (
	transferPeek        = "peek"
	transferPush        = "push"
	transferContentType = "application/x-bex-edge-cache-entry"
	// maxRecordBytes bounds a transfer's record, its key and header, well over
	// what a request's or response's header may hold.
	maxRecordBytes = 4 << 20
	// peekTimeout bounds asking a peer for its copy, body included; the
	// transport bounds connecting and waiting for the answer far tighter, so
	// a peer that is gone costs a miss little before it goes to the app.
	peekTimeout = 10 * time.Second
	// readThroughWindow is how long after its peers last changed an owner
	// asks them before the app. Keys move only when the tier's membership
	// does, and the ones that moved are asked for within it; past it a miss
	// goes straight to the app, so a page that is never stored (BYPASS,
	// DYNAMIC) costs no extra round trip in a settled tier.
	readThroughWindow = time.Hour
)

// newTransferClient is the client a replica peeks and pushes with: a peer
// that does not connect within a quarter of a second, or answer within two
// seconds of the request, is skipped. A peer never redirects a transfer, so no
// redirect is followed.
func newTransferClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 250 * time.Millisecond, KeepAlive: 30 * time.Second}).DialContext,
			DisableCompression:    true,
			MaxIdleConns:          64,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       90 * time.Second,
			ResponseHeaderTimeout: 2 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// serveTransfer answers r when it is a transfer from a peer, and reports
// whether it did. A transfer header from anywhere else is dropped, and r is
// served as any other request.
func (h *Handler) serveTransfer(w http.ResponseWriter, r *http.Request) bool {
	mode := r.Header.Get(TransferHeader)
	switch {
	case mode == "":
		return false
	case mode == transferPeek && r.Method == http.MethodGet && h.fromPeer(r, false):
		h.servePeek(w, r)
	case mode == transferPush && r.Method == http.MethodPost && h.fromPeer(r, true):
		h.servePush(w, r)
	default:
		r.Header.Del(TransferHeader)
		return false
	}
	return true
}

// servePeek answers a peer's peek with the fresh page this replica holds for
// the request, as its own cache would answer it with no fill (its key's, or an
// unencoded page of the resource), or 204 with none.
func (h *Handler) servePeek(w http.ResponseWriter, r *http.Request) {
	e, body := h.peekStored(r)
	if e == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	defer closeBody(body)
	head, err := transferHead(e)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", transferContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(int64(len(head))+e.size, 10))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, transferPayload(head, e, body))
}

func (h *Handler) peekStored(r *http.Request) (*entry, *os.File) {
	if !h.requestEligible(r) {
		return nil, nil
	}
	acceptValues := r.Header.Values("Accept-Encoding")
	prefs := parseAcceptEncoding(acceptValues...)
	if prefs.bucket == 0 && !prefs.identity {
		return nil, nil
	}
	resource := resourceKey(r)
	if e, body := h.freshStored(variantKey(resource, prefs.bucket), acceptValues, prefs); e != nil {
		return e, body
	}
	return h.unencodedVariant(resource, prefs)
}

// freshStored is the fresh page stored under key that a client sending
// acceptValues accepts, its body open, or nil.
func (h *Handler) freshStored(key string, acceptValues []string, prefs acceptPrefs) (*entry, *os.File) {
	h.mu.Lock()
	defer h.unlock()
	el, ok := h.entries[key]
	if !ok {
		return nil, nil
	}
	e := el.Value.(*entry)
	if !e.isFresh(h.cfg.Now()) || !encodingAcceptedPrefs(prefs, acceptValues, e.header.Values("Content-Encoding")) {
		return nil, nil
	}
	body, err := openBody(e)
	if err != nil {
		return nil, nil
	}
	return e, body
}

// servePush stores an entry a peer hands over (admit): 204 when it is kept,
// 409 when it is not.
func (h *Handler) servePush(w http.ResponseWriter, r *http.Request) {
	e, err := h.receive(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	defer h.fillBytes.release(e.size)
	if h.admit(e) {
		w.WriteHeader(http.StatusNoContent)
	} else {
		w.WriteHeader(http.StatusConflict)
	}
}

// admit stores e, an entry a leaving peer handed over, when it was filled
// under this cache's stamps, is still retainable, is of a key this cache does
// not hold, and fits without evicting an entry this cache can still serve. It
// goes in at the cold end, behind what this replica serves itself.
func (h *Handler) admit(e *entry) bool {
	h.writeMeta(e)
	h.mu.Lock()
	defer h.unlock()
	now := h.cfg.Now()
	if _, held := h.entries[e.key]; held || e.stamps != h.stamps || !e.isRetainable(now) {
		h.unlinkLocked(e)
		return false
	}
	for el := h.lru.Back(); el != nil && !el.Value.(*entry).isRetainable(now); el = h.lru.Back() {
		h.removeLocked(el)
	}
	size, index := h.charge(e)
	if !h.within(h.size+size, h.index+index) {
		h.unlinkLocked(e)
		return false
	}
	h.entries[e.key] = h.lru.PushBack(e)
	h.size += size
	h.index += index
	h.retainFileLocked(e.file)
	return true
}

// readThrough answers r, whose key missed this replica and whose fill f it
// leads, from a copy another peer holds, when this replica owns r's resource
// and its peers changed within readThroughWindow. The copy is stored as a fill
// would be and answered HIT. It reports false, with nothing written and f
// still open, when no peer holds a copy that answers r and was filled under
// the stamps the fill began under (filling).
func (h *Handler) readThrough(w http.ResponseWriter, r *http.Request, f *flight, acceptValues []string, prefs acceptPrefs, generation uint64, filling stamps) bool {
	resource := resourceKey(r)
	set := h.peers.Load()
	if set == nil || h.cfg.Now().Sub(set.changed) >= readThroughWindow || cachepolicy.Rendezvous(resource, set.addrs) != set.self {
		return false
	}
	for _, peer := range set.others() {
		e := h.peek(r, peer)
		if e == nil {
			continue
		}
		if e.stamps != filling || !h.answersPeek(e, resource, f.key, acceptValues, prefs) {
			discardReceived(e)
			h.fillBytes.release(e.size)
			continue
		}
		// Not stored when a purge came first or the page does not fit the
		// cache, and a fill from the app would not be stored either.
		var body *os.File
		stored := h.storeForFlight(e, generation, false, f)
		h.fillBytes.release(e.size)
		if stored {
			f.settle(e, statusHit)
			body, stored = h.openStored(e)
		} else {
			f.settle(nil, "")
		}
		if !stored {
			w.Header().Set(StatusHeader, statusMiss)
			h.proxy.ServeHTTP(w, r)
			return true
		}
		h.writeEntryWithStatus(w, r.Method, r.Header, e, body, statusHit)
		return true
	}
	return false
}

// answersPeek reports whether e, received from a peer, is a page servePeek
// gives a request for resource under key: fresh, in an encoding the request
// accepts, and stored under that key or, unencoded, under another of the same
// resource's.
func (h *Handler) answersPeek(e *entry, resource, key string, acceptValues []string, prefs acceptPrefs) bool {
	return (e.key == key || resourceOf(e.key) == resource && unencoded(e.header)) &&
		e.isFresh(h.cfg.Now()) &&
		encodingAcceptedPrefs(prefs, acceptValues, e.header.Values("Content-Encoding"))
}

// peek asks peer for the page it holds for r, returning it as an entry not
// yet stored, its size held in the fill budget (receive), or nil. The peer is
// asked by what r's key is made of (resourceKey) and the encodings r accepts,
// and nothing else of r's target is used.
func (h *Handler) peek(r *http.Request, peer string) *entry {
	ctx, cancel := context.WithTimeout(r.Context(), peekTimeout)
	defer cancel()
	target := url.URL{Scheme: "http", Host: peer, Path: r.URL.Path, RawPath: r.URL.RawPath,
		ForceQuery: r.URL.ForceQuery, RawQuery: r.URL.RawQuery}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil
	}
	req.Host = r.Host
	for _, v := range r.Header.Values("Accept-Encoding") {
		req.Header.Add("Accept-Encoding", v)
	}
	for _, name := range keyFieldNames(r.Header) {
		req.Header[name] = slices.Clone(r.Header[name])
	}
	req.Header.Set(HopHeader, "1")
	req.Header.Set(TransferHeader, transferPeek)
	resp, err := h.transfers.Do(req)
	if err != nil {
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != transferContentType {
		return nil
	}
	e, err := h.receive(resp.Body)
	if err != nil {
		return nil
	}
	return e
}

// Handoff pushes this replica's entries, hottest first, each to the peer
// that owns its resource once this replica has left, until ctx ends or none is
// left to push. A replica runs it when told to stop. It reports how many
// entries the peers took and how many they refused or could not be sent.
func (h *Handler) Handoff(ctx context.Context) (taken, missed int) {
	pushed := map[*entry]bool{}
	for ctx.Err() == nil {
		others := h.peers.Load().others()
		batch := h.unpushed(pushed)
		if len(others) == 0 || len(batch) == 0 {
			break
		}
		for _, e := range batch {
			if ctx.Err() != nil {
				break
			}
			pushed[e] = true
			if h.push(ctx, cachepolicy.Rendezvous(resourceOf(e.key), others), e) {
				taken++
			} else {
				missed++
			}
		}
	}
	return taken, missed
}

// unpushed is every retainable entry not in pushed, most recently used first.
func (h *Handler) unpushed(pushed map[*entry]bool) []*entry {
	h.mu.Lock()
	defer h.unlock()
	now := h.cfg.Now()
	var batch []*entry
	for el := h.lru.Front(); el != nil; el = el.Next() {
		if e := el.Value.(*entry); !pushed[e] && e.isRetainable(now) {
			batch = append(batch, e)
		}
	}
	return batch
}

// push hands e to peer, reporting whether peer kept it.
func (h *Handler) push(ctx context.Context, peer string, e *entry) bool {
	body, ok := h.openStored(e)
	if !ok {
		return false
	}
	defer closeBody(body)
	head, err := transferHead(e)
	if err != nil {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+peer+"/", transferPayload(head, e, body))
	if err != nil {
		return false
	}
	req.ContentLength = int64(len(head)) + e.size
	req.Header.Set("Content-Type", transferContentType)
	req.Header.Set(HopHeader, "1")
	req.Header.Set(TransferHeader, transferPush)
	resp, err := h.transfers.Do(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent
}

// resourceOf is the resource a cache key is a variant of (variantKey).
func resourceOf(key string) string {
	if i := strings.LastIndexByte(key, 0); i >= 0 {
		return key[:i]
	}
	return key
}

// transferHead is e's record as a transfer sends it, ending in a newline,
// before its body: the record names no file.
func transferHead(e *entry) ([]byte, error) {
	head, err := encodeRecord(e, false)
	if err != nil {
		return nil, err
	}
	return append(head, '\n'), nil
}

// transferPayload is a transfer of e: head, then its body from body or, in
// memory, from e.
func transferPayload(head []byte, e *entry, body *os.File) io.Reader {
	if body != nil {
		return io.MultiReader(bytes.NewReader(head), io.LimitReader(body, e.size))
	}
	return io.MultiReader(bytes.NewReader(head), bytes.NewReader(e.body))
}

var (
	errTransferTooLarge = errors.New("edgecache: transferred body over the object cap")
	errTransferNoRoom   = errors.New("edgecache: no room in the fill budget for a transferred body")
)

// receive reads a transfer into an entry not yet stored: its record, then its
// body, into a new file in a disk cache. A body over the object cap, one the
// fill budget has no room for, or one that ends short, is refused, and nothing
// of it is kept. The body's size stays reserved in the fill budget, as a
// fill's copy does, until the caller stores or drops the entry and releases
// it.
func (h *Handler) receive(r io.Reader) (*entry, error) {
	br := bufio.NewReaderSize(r, 32<<10)
	head, err := readRecordLine(br)
	if err != nil {
		return nil, err
	}
	rec, err := decodeRecord(head)
	if err != nil {
		return nil, err
	}
	if rec.Size > h.cfg.MaxObjectBytes {
		return nil, errTransferTooLarge
	}
	if !h.fillBytes.reserve(rec.Size) {
		return nil, errTransferNoRoom
	}
	e, err := h.receiveBody(br, rec)
	if err != nil {
		h.fillBytes.release(rec.Size)
		return nil, err
	}
	return e, nil
}

// receiveBody reads rec's body from br into the entry it records.
func (h *Handler) receiveBody(br *bufio.Reader, rec record) (*entry, error) {
	e := rec.entry("")
	if h.cfg.Dir == "" {
		e.body = make([]byte, rec.Size)
		if _, err := io.ReadFull(br, e.body); err != nil {
			return nil, err
		}
		return e, nil
	}
	if rec.Size == 0 {
		return e, nil
	}
	f, err := os.CreateTemp(h.cfg.Dir, "fill-*")
	if err != nil {
		return nil, err
	}
	n, err := io.Copy(f, io.LimitReader(br, rec.Size))
	if cerr := f.Close(); err == nil && cerr != nil {
		err = cerr
	}
	if err == nil && n != rec.Size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return nil, err
	}
	e.file = f.Name()
	return e, nil
}

// readRecordLine reads a transfer's record, up to its newline, refusing one
// over maxRecordBytes.
func readRecordLine(br *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		chunk, err := br.ReadSlice('\n')
		line = append(line, chunk...)
		if len(line) > maxRecordBytes {
			return nil, errBadRecord
		}
		switch {
		case err == nil:
			return line[:len(line)-1], nil
		case !errors.Is(err, bufio.ErrBufferFull):
			return nil, err
		}
	}
}

// discardReceived removes the body file of e, an entry received and not
// stored.
func discardReceived(e *entry) {
	if e.file != "" {
		_ = os.Remove(e.file)
	}
}

func closeBody(body *os.File) {
	if body != nil {
		_ = body.Close()
	}
}
