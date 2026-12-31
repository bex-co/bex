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
	"io"
	"net/http"
	"strconv"

	"github.com/andybalholm/brotli"
)

// An external rewrite's answer that its destination sent unencoded goes out in
// Brotli to a client that takes it, as from Render's static sites (captured
// 2026-12-31 on eight destinations, w8-routine/595,
// docs/render-artifacts/edge-headers.md § An answer its destination did not
// compress). Render's origin encodes one of a type it compresses, whatever its
// method, status and size, with a Vary line of its own, and its CDN decodes it
// for a client that does not take Brotli. Unlike a file's, the body is encoded
// as it streams and kept nowhere.
const (
	// rewriteBrotliQuality and rewriteBrotliWindowBits are Render's own
	// settings: with them this library's body is Render's to the byte, for four
	// answers of 693 bytes to 1.4 MB.
	rewriteBrotliQuality    = 4
	rewriteBrotliWindowBits = 16
	// rewriteEncodeLease is the live-body budget one such encode holds: its
	// encoder, which the small window keeps far below a file's
	// (brotliEncoderStateBytes), and its pending output
	// (TestRewriteEncoderFitsItsLease).
	rewriteEncodeLease = 2 << 20
	// maxConcurrentRewriteEncodes and maxSiteRewriteEncodes bound the answers in
	// encoding. One lasts as long as its destination and its client take, so it
	// has none of the slots the files' short encodes share (Handler.encodes), and
	// goes out unencoded where it finds no slot here.
	maxConcurrentRewriteEncodes = 32
	maxSiteRewriteEncodes       = 8
)

// rewriteEncoding is how the body of a rewritten answer goes out: encoded in
// coding, or as the destination sent it. unframed marks one that Render's CDN
// decodes, bex's edge too, which names no length of its own.
type rewriteEncoding struct {
	coding   string
	unframed bool
	// release gives back what encoding the body holds.
	release func()
}

// encodeRewrite picks the encoding of resp, the answer to r whose fields are in
// hdr, and sets the fields that follow it, as Render's origin and CDN do. An
// answer encoded by its destination, of another type, under no-transform or
// with no body passes as it came, with its length. So does a 206, whose
// Content-Range would no longer count the bytes sent: Render encodes the part,
// which bex does for no service (ADR018 § Deploys, signed-off difference (3)).
//
// Any other goes out in the coding its client takes from Render's origin
// (rewriteCoding), under the destination's ETag and Accept-Ranges. Where that
// is none, Render's CDN has decoded it, and names no length and no ranges and a
// strong ETag weak, and so reads the gzip bex's edge asked for on its own, for a
// client that names no coding, and decodes. A HEAD its destination was asked as
// one reads the length of an empty body's Brotli, 1.
func (h *Handler) encodeRewrite(r *http.Request, site Site, resp *http.Response, hdr http.Header) rewriteEncoding {
	asItCame := rewriteEncoding{release: func() {}}
	if bodyless(resp.StatusCode) {
		hdr.Del("Content-Length")
		return asItCame
	}
	decodedAnswer := func() rewriteEncoding {
		hdr.Del("Content-Length")
		hdr.Del("Accept-Ranges")
		weakenETag(hdr)
		return rewriteEncoding{unframed: true, release: func() {}}
	}
	if r.Header.Get(noAcceptEncodingHeader) != "" && hdr.Get("Content-Encoding") == codingGzip {
		return decodedAnswer()
	}
	if resp.ContentLength == 0 || resp.StatusCode == http.StatusPartialContent || encodingCandidate(hdr) != originCompressed {
		return asItCame
	}
	coding, decoded := rewriteCoding(r)
	if coding == "" && !decoded {
		return asItCame
	}
	hdr.Add("Vary", "Accept-Encoding")
	hdr.Del("Content-Length")
	enc := asItCame
	head := resp.Request.Method == http.MethodHead
	if coding != "" && !head {
		if release, ok := h.admitRewriteEncode(site.AppID); ok {
			enc.release = release
		} else {
			coding = ""
		}
	}
	if coding == "" {
		return decodedAnswer()
	}
	hdr.Set("Content-Encoding", coding)
	if head {
		hdr.Set("Content-Length", "1")
	}
	enc.coding = coding
	return enc
}

// rewriteCoding is the coding Render's origin encodes an answer to r in, and
// whether its CDN decodes that for the client. The CDN asks the origin for
// Brotli whatever the client takes, and passes it on to one that takes any,
// however it weighs it against gzip. A GET with a Range is the exception: the
// origin reads what the client takes itself, so gzip is encoded for a client
// that takes no Brotli, and nothing for one that takes neither.
func rewriteCoding(r *http.Request) (coding string, decoded bool) {
	brQ, gzipQ := codingWeights(r.Header)
	switch {
	case brQ > 0:
		return codingBrotli, false
	case r.Method != http.MethodGet || r.Header.Get("Range") == "":
		return "", true
	case gzipQ > 0 && r.Header.Get(noAcceptEncodingHeader) == "":
		return codingGzip, false
	}
	return "", false
}

// admitRewriteEncode takes one of appID's slots for encoding a rewritten
// answer and leases its memory.
func (h *Handler) admitRewriteEncode(appID string) (release func(), ok bool) {
	if !h.external.encodes.acquire(appID) {
		h.metrics.encodeFellBack(fallbackSlotBusy)
		return nil, false
	}
	if !h.liveBodies.TryAcquire(rewriteEncodeLease) {
		h.external.encodes.release(appID)
		h.metrics.encodeFellBack(fallbackEncodeLeaseBusy)
		return nil, false
	}
	return func() {
		h.liveBodies.Release(rewriteEncodeLease)
		h.external.encodes.release(appID)
	}, true
}

// encodedAnswer writes the body it is given to w encoded, after writeHeader. It
// holds the first maxRangedBrotliBytes back, so that an answer no longer than
// that names its length, as Render's origin does, unless a Flush sends it on.
type encodedAnswer struct {
	w           http.ResponseWriter
	writeHeader func()
	// proxy takes turns encoding: at most one answer at a time uses the CPU
	// for it, and never while it waits for its client.
	proxy *externalProxy
	enc   interface {
		io.WriteCloser
		Flush() error
	}
	out  bytes.Buffer // encoded and not sent yet
	sent bool         // the header has gone out
}

func newEncodedAnswer(w http.ResponseWriter, writeHeader func(), coding string, proxy *externalProxy) *encodedAnswer {
	a := &encodedAnswer{w: w, writeHeader: writeHeader, proxy: proxy}
	if coding == codingGzip {
		a.enc, _ = gzip.NewWriterLevel(&a.out, gzipLevel) // the level is a valid one
	} else {
		a.enc = brotli.NewWriterOptions(&a.out, brotli.WriterOptions{Quality: rewriteBrotliQuality, LGWin: rewriteBrotliWindowBits})
	}
	return a
}

func (a *encodedAnswer) Write(p []byte) (int, error) {
	if err := a.encode(func() error { _, err := a.enc.Write(p); return err }); err != nil {
		return 0, err
	}
	if a.sent || a.out.Len() > maxRangedBrotliBytes {
		return len(p), a.send()
	}
	return len(p), nil
}

// Flush sends what has been written, so that a stream's pieces arrive as the
// destination sends them.
func (a *encodedAnswer) Flush() error {
	if err := a.encode(a.enc.Flush); err != nil {
		return err
	}
	if err := a.send(); err != nil {
		return err
	}
	return http.NewResponseController(a.w).Flush()
}

// Close ends the body, and names its length if none of it has gone out yet and
// it is short enough.
func (a *encodedAnswer) Close() error {
	if err := a.encode(a.enc.Close); err != nil {
		return err
	}
	if !a.sent && a.out.Len() <= maxRangedBrotliBytes {
		a.w.Header().Set("Content-Length", strconv.Itoa(a.out.Len()))
	}
	return a.send()
}

func (a *encodedAnswer) encode(step func() error) error {
	a.proxy.encoding.Lock()
	defer a.proxy.encoding.Unlock()
	return step()
}

func (a *encodedAnswer) send() error {
	if !a.sent {
		a.sent = true
		a.writeHeader()
	}
	_, err := a.out.WriteTo(a.w)
	return err
}
