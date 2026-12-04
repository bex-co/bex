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
	"net/http"
	"strconv"
	"strings"
)

// encodingMask is the bounded bitmask of supported compressed content codings
// ({gzip, br, zstd}) that a client accepts with nonzero quality. There are
// 2^3 = 8 canonical buckets per URL (0 = identity), preventing cache-key
// explosion from arbitrary Accept-Encoding permutations or q-value precision
// while preserving br/zstd/gzip negotiation against origins of any capability.
type encodingMask uint8

const (
	encGzip encodingMask = 1 << iota
	encBrotli
	encZstd

	encAll = encGzip | encBrotli | encZstd
)

const (
	codingIdentity = "identity"
	codingGzip     = "gzip"
	codingBrotli   = "br"
	codingZstd     = "zstd"
)

// bucketKeyNames maps each encodingMask (0..7) to its canonical cache-key
// suffix.
var bucketKeyNames = [8]string{
	0:                             codingIdentity,
	encGzip:                       codingGzip,
	encBrotli:                     codingBrotli,
	encBrotli | encGzip:           "br,gzip",
	encZstd:                       codingZstd,
	encZstd | encGzip:             "zstd,gzip",
	encZstd | encBrotli:           "zstd,br",
	encZstd | encBrotli | encGzip: "zstd,br,gzip",
}

// bucketAcceptHeaders maps each encodingMask (0..7) to the normalized
// Accept-Encoding header forwarded to the origin on a cache fill. Preferred
// modern codings come first (zstd, br, gzip) so origins honoring offer order
// pick the strongest encoding the bucket accepts.
var bucketAcceptHeaders = [8]string{
	0:                             codingIdentity,
	encGzip:                       codingGzip,
	encBrotli:                     codingBrotli,
	encBrotli | encGzip:           "br, gzip",
	encZstd:                       codingZstd,
	encZstd | encGzip:             "zstd, gzip",
	encZstd | encBrotli:           "zstd, br",
	encZstd | encBrotli | encGzip: "zstd, br, gzip",
}

// acceptPrefs is the parsed RFC 9110 §12.5.3 Accept-Encoding preference for a
// request.
type acceptPrefs struct {
	bucket   encodingMask
	identity bool
}

// parseAcceptEncoding parses one or more Accept-Encoding header field values
// per RFC 9110 §12.5.3. An explicit coding weight overrides "*", and duplicate
// entries take the conservative minimum weight so an explicit q=0 refusal is
// never overridden. Unparseable or out-of-range q-values count as 0.
func parseAcceptEncoding(values ...string) acceptPrefs {
	gzipQ, brQ, zstdQ, idQ, starQ := -1.0, -1.0, -1.0, -1.0, -1.0
	for _, line := range values {
		for member := range strings.SplitSeq(line, ",") {
			coding, params, _ := strings.Cut(member, ";")
			switch strings.ToLower(strings.TrimSpace(coding)) {
			case codingGzip, "x-gzip":
				updateMinQ(&gzipQ, parseQValue(params))
			case codingBrotli:
				updateMinQ(&brQ, parseQValue(params))
			case codingZstd:
				updateMinQ(&zstdQ, parseQValue(params))
			case codingIdentity:
				updateMinQ(&idQ, parseQValue(params))
			case "*":
				updateMinQ(&starQ, parseQValue(params))
			}
		}
	}

	starAccepts := starQ > 0
	var bucket encodingMask
	if effectiveAccepted(gzipQ, starAccepts) {
		bucket |= encGzip
	}
	if effectiveAccepted(brQ, starAccepts) {
		bucket |= encBrotli
	}
	if effectiveAccepted(zstdQ, starAccepts) {
		bucket |= encZstd
	}

	identity := true
	if idQ >= 0 {
		identity = idQ > 0
	} else if starQ >= 0 {
		identity = starQ > 0
	}

	return acceptPrefs{bucket: bucket, identity: identity}
}

func updateMinQ(dst *float64, q float64) {
	if *dst < 0 || q < *dst {
		*dst = q
	}
}

func effectiveAccepted(explicit float64, starAccepts bool) bool {
	if explicit >= 0 {
		return explicit > 0
	}
	return starAccepts
}

// parseQValue extracts an RFC 9110 §12.4.2 weight from a semicolon-delimited
// parameter list: 1 when absent, 0 when malformed or outside [0, 1]. Duplicate
// q parameters take the conservative minimum.
func parseQValue(params string) float64 {
	if params == "" {
		return 1
	}
	q := 1.0
	seen := false
	for param := range strings.SplitSeq(params, ";") {
		param = strings.TrimSpace(param)
		if param == "" {
			continue
		}
		name, value, hasEq := strings.Cut(param, "=")
		if !strings.EqualFold(strings.TrimSpace(name), "q") {
			continue
		}
		if !hasEq {
			return 0
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || !(v >= 0 && v <= 1) {
			return 0
		}
		if !seen || v < q {
			q = v
			seen = true
		}
	}
	return q
}

// acceptsIdentity reports a client that takes a page with no content coding:
// every client but one that refused it, by identity;q=0 or, with no identity
// member of its own, by *;q=0 (RFC 9110 §12.5.3).
func acceptsIdentity(header string) bool {
	return parseAcceptEncoding(header).identity
}

// acceptsCoding reports whether acceptValues accepts the specific lower-cased
// non-identity coding per RFC 9110 §12.5.3.
func acceptsCoding(acceptValues []string, target string) bool {
	targetQ, starQ := -1.0, -1.0
	for _, line := range acceptValues {
		for member := range strings.SplitSeq(line, ",") {
			coding, params, _ := strings.Cut(member, ";")
			switch strings.ToLower(strings.TrimSpace(coding)) {
			case target:
				updateMinQ(&targetQ, parseQValue(params))
			case "*":
				updateMinQ(&starQ, parseQValue(params))
			}
		}
	}
	return effectiveAccepted(targetQ, starQ > 0)
}

// encodingAccepted reports whether every non-empty, non-identity coding in
// contentEncoding is accepted by acceptHeader (nonzero q), or contentEncoding
// is unencoded and acceptsIdentity(acceptHeader) holds.
func encodingAccepted(acceptHeader string, contentEncoding []string) bool {
	values := []string{acceptHeader}
	return encodingAcceptedPrefs(parseAcceptEncoding(values...), values, contentEncoding)
}

// encodingAcceptedPrefs checks contentEncoding against pre-parsed prefs (and
// acceptValues if contentEncoding names an unsupported coding such as deflate).
func encodingAcceptedPrefs(prefs acceptPrefs, acceptValues, contentEncoding []string) bool {
	hasCoding := false
	for _, v := range contentEncoding {
		for raw := range strings.SplitSeq(v, ",") {
			c := strings.ToLower(strings.TrimSpace(raw))
			if c == "" || c == codingIdentity {
				continue
			}
			hasCoding = true
			switch c {
			case codingGzip, "x-gzip":
				if prefs.bucket&encGzip == 0 {
					return false
				}
			case codingBrotli:
				if prefs.bucket&encBrotli == 0 {
					return false
				}
			case codingZstd:
				if prefs.bucket&encZstd == 0 {
					return false
				}
			default:
				if !acceptsCoding(acceptValues, c) {
					return false
				}
			}
		}
	}
	if !hasCoding {
		return prefs.identity
	}
	return true
}

// responseCoding extracts the canonical single Content-Encoding bit of header:
// (0, true) when unencoded (absent or only identity), (encGzip|encBrotli|encZstd,
// true) for a single supported coding, or (0, false) for any unsupported or
// multi-coding chain (such as "deflate" or "br, gzip").
func responseCoding(header http.Header) (encodingMask, bool) {
	var coding encodingMask
	for _, v := range header.Values("Content-Encoding") {
		for raw := range strings.SplitSeq(v, ",") {
			c := strings.ToLower(strings.TrimSpace(raw))
			if c == "" || c == codingIdentity {
				continue
			}
			if coding != 0 {
				return 0, false
			}
			switch c {
			case codingGzip:
				coding = encGzip
			case codingBrotli:
				coding = encBrotli
			case codingZstd:
				coding = encZstd
			default:
				return 0, false
			}
		}
	}
	return coding, true
}

// codingFitsBucket reports whether header's Content-Encoding is safe to store
// under bucket: either unencoded or a single supported coding in bucket.
func codingFitsBucket(header http.Header, bucket encodingMask) bool {
	coding, ok := responseCoding(header)
	return ok && (coding == 0 || bucket&coding != 0)
}

// sameContentEncoding reports whether a and b name the same content codings
// in the same order, ignoring case and identity tokens (which decode to
// nothing). A 304 carries no representation, so only a match keeps the stored
// bytes' labeling byte-true; anything else is a relabeling, not a refresh.
func sameContentEncoding(a, b http.Header) bool {
	ac := codingTokens(a)
	bc := codingTokens(b)
	if len(ac) != len(bc) {
		return false
	}
	for i := range ac {
		if ac[i] != bc[i] {
			return false
		}
	}
	return true
}

// codingTokens is the sequence of non-identity content codings a header names,
// lower-cased, in order (order is significant for decoding).
func codingTokens(header http.Header) []string {
	var out []string
	for _, v := range header.Values("Content-Encoding") {
		for raw := range strings.SplitSeq(v, ",") {
			if c := strings.ToLower(strings.TrimSpace(raw)); c != "" && c != codingIdentity {
				out = append(out, c)
			}
		}
	}
	return out
}

// unencoded reports a header that names no content coding beyond identity.
func unencoded(header http.Header) bool {
	for _, v := range header.Values("Content-Encoding") {
		for coding := range strings.SplitSeq(v, ",") {
			if c := strings.TrimSpace(coding); c != "" && !strings.EqualFold(c, codingIdentity) {
				return false
			}
		}
	}
	return true
}
