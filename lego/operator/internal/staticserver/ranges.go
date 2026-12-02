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
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
)

// maxEdgeRangeSpecs is the most range specs Render's edge reads in one Range
// header: 499 got a 206 and 500 the whole body, whether or not every spec was
// satisfiable (captured 2026-12-02 on two sites, w6/215).
const maxEdgeRangeSpecs = 499

// byteRange is the inclusive span first..last of a body.
type byteRange struct{ first, last int64 }

// edgeRanges reads a Range header value as Render's static-site edge does for
// a body of size bytes (captured 2026-12-02 on freelance-euradicle and
// sveltekit-static, on a small image, a 64 MB video and a br body, w6/215).
// ok=false means that edge ignores the header and answers 200 with the whole
// body. ok with no ranges means nothing is satisfiable, which it answers 416.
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
//     body.
//   - The ranges left must ascend without overlapping, adjacent ones allowed
//     ("0-9,10-19" is read, "0-9,9-19" and "20-29,0-9" ignored), and the
//     header may name at most maxEdgeRangeSpecs specs.
func edgeRanges(value string, size int64) (ranges []byteRange, ok bool) {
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
	if len(specs) > maxEdgeRangeSpecs {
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
		if n := len(ranges); n > 0 && r.first <= ranges[n-1].last {
			return nil, false
		}
		ranges = append(ranges, r)
	}
	return ranges, true
}

// spanOf is the span a spec's first and last positions, decimal digits or
// empty, name in a body of size bytes; ok=false when no byte satisfies it.
// strconv fails on such a position only when it is empty or past int64.
func spanOf(first, last string, size int64) (r byteRange, ok bool) {
	if size == 0 || first == "" && last == "" {
		return byteRange{}, false
	}
	if first == "" {
		suffix, err := strconv.ParseInt(last, 10, 64)
		if err != nil || suffix == 0 {
			return byteRange{}, false
		}
		return byteRange{max(0, size-suffix), size - 1}, true
	}
	start, err := strconv.ParseInt(first, 10, 64)
	if err != nil || start >= size {
		return byteRange{}, false
	}
	r = byteRange{start, size - 1}
	if end, err := strconv.ParseInt(last, 10, 64); err == nil {
		if end < start {
			return byteRange{}, false
		}
		r.last = min(end, r.last)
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

// edgeRangeHeader is the Range header http.ServeContent reads for a body of
// size bytes that answers at most maxRanges ranges (none: no Range addresses
// it), and whether that differs from the one hdr holds. "" drops the header,
// so the request gets 200 and the whole body: the edge ignores it, or it names
// more ranges than the body answers. Otherwise it names exactly the ranges
// edgeRanges reads, which ServeContent sends as one 206 or a multipart one,
// or, when none is satisfiable, a first byte at the end, which it answers 416
// with Content-Range bytes */<size>. A body of no bytes keeps ServeContent's
// 200 for that.
func edgeRangeHeader(hdr http.Header, size int64, maxRanges int) (value string, changed bool) {
	sent, present := hdr["Range"]
	if !present {
		return "", false
	}
	if maxRanges > 0 {
		if ranges, ok := edgeRanges(hdr.Get("Range"), size); ok && len(ranges) <= maxRanges {
			value = formatRanges(ranges, size)
		}
	}
	return value, len(sent) != 1 || sent[0] != value
}

// formatRanges writes ranges as a Range header, and none as a first byte at
// the end of a body of size bytes.
func formatRanges(ranges []byteRange, size int64) string {
	b := []byte("bytes=")
	if len(ranges) == 0 {
		return string(append(strconv.AppendInt(b, size, 10), '-'))
	}
	for i, r := range ranges {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendInt(b, r.first, 10)
		b = append(b, '-')
		b = strconv.AppendInt(b, r.last, 10)
	}
	return string(b)
}
