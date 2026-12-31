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

// Package byterange parses and formats HTTP Range headers using Render's
// edge-calibrated byte-range rules (captured 2026-12-02, w6/215), shared
// between staticserver and edgecache.
package byterange

import (
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
)

// MaxEdgeRangeSpecs is the most range specs Render's edge reads in one Range
// header: 499 got a 206 and 500 the whole body, whether or not every spec was
// satisfiable (captured 2026-12-02 on two sites, w6/215).
const MaxEdgeRangeSpecs = 499

// Range is the inclusive byte span First..Last of a body.
type Range struct {
	First int64
	Last  int64
}

// Length returns the number of bytes in the inclusive span First..Last.
func (r Range) Length() int64 {
	return r.Last - r.First + 1
}

// Parse reads a Range header value as Render's edge does for a body of size
// bytes (captured 2026-12-02 on freelance-euradicle and sveltekit-static, on a
// small image, a 64 MB video and a br body, w6/215). ok=false means that edge
// ignores the header and answers 200 with the whole body. ok with no ranges
// means nothing is satisfiable, which it answers 416.
//   - The unit is "bytes" in any case, followed at once by "=": "bytes =0-9"
//     and "items=0-9" are ignored.
//   - Space and tab may surround the value, the set and each spec, never sit
//     inside a spec: "bytes= 0-9 , 20-29" is read, "bytes=0 - 9" ignored.
//   - A spec is first-last, first- or -suffix in decimal digits alone, so
//     "+0-9", "0x0-9", "0-9;x" and "--1" are ignored, as is an empty spec
//     ("bytes=,", "bytes=0-9,"). An empty set ("bytes=") is a 416.
//   - A spec no byte satisfies is dropped: a first byte past the end or past
//     int64, a last byte before the first ("9-2"), a zero suffix ("-0"), a
//     suffix past int64, and a bare "-". A last byte past the end or past
//     int64 is the last byte, and a suffix longer than the body is the whole
//     body. Of a body of no bytes that is no range at all, so the header is
//     ignored ("-1", "0-1,-1"; captured 2026-12-31 on the empty 200 of four
//     static sites, w8-routine/596), where any other spec is dropped.
//   - The ranges left must ascend without overlapping, adjacent ones allowed
//     ("0-9,10-19" is read, "0-9,9-19" and "20-29,0-9" ignored), and the
//     header may name at most MaxEdgeRangeSpecs specs.
func Parse(value string, size int64) (ranges []Range, ok bool) {
	value = textproto.TrimString(value)
	const unit = "bytes="
	if len(value) < len(unit) || !strings.EqualFold(value[:len(unit)], unit) {
		return nil, false
	}
	set := textproto.TrimString(value[len(unit):])
	if set == "" {
		return nil, true
	}
	specs := strings.Split(set, ",")
	if len(specs) > MaxEdgeRangeSpecs {
		return nil, false
	}
	for _, spec := range specs {
		first, last, found := strings.Cut(textproto.TrimString(spec), "-")
		if !found || !isDigits(first) || !isDigits(last) {
			return nil, false
		}
		r, satisfiable := spanOf(first, last, size)
		if !satisfiable {
			continue
		}
		if r.Length() < 1 {
			return nil, false
		}
		if n := len(ranges); n > 0 && r.First <= ranges[n-1].Last {
			return nil, false
		}
		ranges = append(ranges, r)
	}
	return ranges, true
}

// spanOf is the span a spec's first and last positions, decimal digits or
// empty, name in a body of size bytes, of no length for a suffix of no bytes;
// ok=false when no byte satisfies it. strconv fails on such a position only
// when it is empty or past int64.
func spanOf(first, last string, size int64) (r Range, ok bool) {
	if first == "" {
		suffix, err := strconv.ParseInt(last, 10, 64)
		if err != nil || suffix == 0 {
			return Range{}, false
		}
		return Range{First: max(0, size-suffix), Last: size - 1}, true
	}
	start, err := strconv.ParseInt(first, 10, 64)
	if err != nil || start >= size {
		return Range{}, false
	}
	r = Range{First: start, Last: size - 1}
	if end, err := strconv.ParseInt(last, 10, 64); err == nil {
		if end < start {
			return Range{}, false
		}
		r.Last = min(end, r.Last)
	}
	return r, true
}

func isDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Format writes ranges as a Range header, and none as a first byte at the end
// of a body of size bytes (which http.ServeContent answers with 416).
func Format(ranges []Range, size int64) string {
	b := []byte("bytes=")
	if len(ranges) == 0 {
		return string(append(strconv.AppendInt(b, size, 10), '-'))
	}
	for i, r := range ranges {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendInt(b, r.First, 10)
		b = append(b, '-')
		b = strconv.AppendInt(b, r.Last, 10)
	}
	return string(b)
}

// IfRangeMatches reports whether an If-Range header value matches a
// representation's ETag or Last-Modified validator per RFC 9110 §13.1.5.
// Entity-tags are compared using strong comparison only (weak W/ tags never
// match). HTTP-dates must match Last-Modified exactly.
func IfRangeMatches(ifRange, etag, lastModified string) bool {
	ifRange = textproto.TrimString(ifRange)
	if ifRange == "" {
		return false
	}
	if strings.HasPrefix(ifRange, "W/") || strings.HasPrefix(ifRange, "w/") {
		return false
	}
	if strings.HasPrefix(ifRange, `"`) {
		etag = textproto.TrimString(etag)
		return isStrongETag(ifRange) && isStrongETag(etag) && ifRange == etag
	}
	irTime, err := http.ParseTime(ifRange)
	if err != nil {
		return false
	}
	lmTime, err := http.ParseTime(textproto.TrimString(lastModified))
	if err != nil {
		return false
	}
	return irTime.Equal(lmTime)
}

func isStrongETag(s string) bool {
	return len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' && strings.IndexByte(s[1:len(s)-1], '"') == -1
}
