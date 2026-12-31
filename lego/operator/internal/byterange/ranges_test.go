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

package byterange

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func rangeSpecs(n int, extra ...string) string {
	specs := make([]string, 0, n+len(extra))
	for i := range n {
		specs = append(specs, fmt.Sprintf("%d-%d", i, i))
	}
	return "bytes=" + strings.Join(append(specs, extra...), ",")
}

func oneByteSpans(n int) []Range {
	spans := make([]Range, n)
	for i := range spans {
		spans[i] = Range{First: int64(i), Last: int64(i)}
	}
	return spans
}

func TestParseAndFormat(t *testing.T) {
	const size int64 = 6695
	firstTen := Range{First: 0, Last: 9}
	twentieths := Range{First: 20, Last: 29}
	whole := Range{First: 0, Last: size - 1}
	zeros := strings.Repeat("0", 3000)

	cases := []struct {
		name   string
		value  string
		size   int64
		wantOK bool
		want   []Range
	}{
		// Ignored (ok=false)
		{"non-digit", "bytes=abc", size, false, nil},
		{"wrong unit", "items=0-9", size, false, nil},
		{"space before eq", "bytes =0-9", size, false, nil},
		{"space inside spec", "bytes=0 - 9", size, false, nil},
		{"empty", "", size, false, nil},
		{"empty spec", "bytes=0-9,", size, false, nil},
		{"plus sign", "bytes=+0-9", size, false, nil},
		{"hex", "bytes=0x0-9", size, false, nil},
		{"overlapping", "bytes=0-9,9-19", size, false, nil},
		{"descending", "bytes=20-29,0-9", size, false, nil},
		{"over 499 specs", rangeSpecs(MaxEdgeRangeSpecs + 1), size, false, nil},
		{"empty body suffix", "bytes=-1", 0, false, nil},
		{"empty body suffix after a dropped spec", "bytes=1-0,-1", 0, false, nil},
		{"over 499 with unsat", rangeSpecs(MaxEdgeRangeSpecs, "99999999-"), size, false, nil},

		// Unsatisfiable (ok=true, empty ranges)
		{"empty set", "bytes=", size, true, nil},
		{"space set", "bytes= ", size, true, nil},
		{"bare dash", "bytes=-", size, true, nil},
		{"zero suffix", "bytes=-0", size, true, nil},
		{"inverted", "bytes=9-2", size, true, nil},
		{"past end", "bytes=6695-6695", size, true, nil},
		{"start overflow", "bytes=99999999999999999999-", size, true, nil},
		{"suffix overflow", "bytes=-99999999999999999999", size, true, nil},
		{"empty body", "bytes=0-0", 0, true, nil},
		{"empty body bare dash", "bytes=-", 0, true, nil},
		{"empty body zero suffix", "bytes=-0,0-1", 0, true, nil},
		{"empty body suffix overflow", "bytes=-99999999999999999999", 0, true, nil},

		// Satisfiable
		{"single", "bytes=0-9", size, true, []Range{firstTen}},
		{"case insensitive", "BYTES=0-9", size, true, []Range{firstTen}},
		{"trimmed spaces", " bytes= 0-9 ", size, true, []Range{firstTen}},
		{"leading zeros", "bytes=" + zeros + "0-" + zeros + "9", size, true, []Range{firstTen}},
		{"suffix", "bytes=-10", size, true, []Range{{First: 6685, Last: 6694}}},
		{"suffix past size", "bytes=-99999999", size, true, []Range{whole}},
		{"open end", "bytes=0-", size, true, []Range{whole}},
		{"end overflow clamps", "bytes=0-99999999999999999999", size, true, []Range{whole}},
		{"mixed unsat dropped", "bytes=99999999-,0-9,9-2,-0,20-29", size, true, []Range{firstTen, twentieths}},
		{"adjacent", "bytes=0-9,10-19", size, true, []Range{firstTen, {First: 10, Last: 19}}},
		{"499 specs", rangeSpecs(MaxEdgeRangeSpecs), size, true, oneByteSpans(MaxEdgeRangeSpecs)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Parse(tc.value, tc.size)
			if ok != tc.wantOK || !slices.Equal(got, tc.want) {
				t.Fatalf("Parse(%q, %d) = (%v, %v), want (%v, %v)", tc.value, tc.size, got, ok, tc.want, tc.wantOK)
			}
			if ok {
				hdr := Format(got, tc.size)
				again, ok2 := Parse(hdr, tc.size)
				if !ok2 || !slices.Equal(again, got) {
					t.Fatalf("Format(%v, %d) = %q re-parsed as (%v, %v)", got, tc.size, hdr, again, ok2)
				}
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	f.Add("bytes=0-9", int64(100))
	f.Add("bytes=0-9,20-29", int64(100))
	f.Add("bytes=", int64(100))
	f.Add("bytes=0-9", int64(0))
	f.Add("bytes=-1", int64(1))
	f.Add("bytes=0-9,9-19", int64(100))
	f.Fuzz(func(t *testing.T, value string, size int64) {
		if size < 0 {
			size = -(size + 1)
		}
		ranges, ok := Parse(value, size)
		if !ok {
			if ranges != nil {
				t.Fatalf("Parse(%q, %d) ignored header with non-nil ranges %v", value, size, ranges)
			}
			return
		}
		if len(ranges) > MaxEdgeRangeSpecs {
			t.Fatalf("Parse(%q, %d) returned %d ranges > %d", value, size, len(ranges), MaxEdgeRangeSpecs)
		}
		prev := int64(-1)
		for _, r := range ranges {
			if r.First <= prev || r.Last < r.First || r.Last >= size || r.Length() <= 0 {
				t.Fatalf("Parse(%q, %d) = %v: invalid range %v", value, size, ranges, r)
			}
			prev = r.Last
		}
		hdr := Format(ranges, size)
		again, ok := Parse(hdr, size)
		if !ok || !slices.Equal(again, ranges) {
			t.Fatalf("Format(%v, %d) = %q reads back as (%v, %v)", ranges, size, hdr, again, ok)
		}
	})
}

func TestIfRangeMatches(t *testing.T) {
	const lm = "Tue, 17 Nov 2026 10:00:00 GMT"
	cases := []struct {
		name         string
		ifRange      string
		etag         string
		lastModified string
		want         bool
	}{
		{"strong etag match", `"v1"`, `"v1"`, lm, true},
		{"strong etag match trimmed", ` "v1" `, ` "v1" `, "", true},
		{"empty strong etag match", `""`, `""`, "", true},
		{"strong etag mismatch", `"v2"`, `"v1"`, lm, false},
		{"weak if-range against strong etag", `W/"v1"`, `"v1"`, lm, false},
		{"lowercase weak if-range", `w/"v1"`, `"v1"`, lm, false},
		{"strong if-range against weak etag", `"v1"`, `W/"v1"`, lm, false},
		{"weak if-range against weak etag", `W/"v1"`, `W/"v1"`, lm, false},
		{"unclosed quote", `"v1`, `"v1"`, lm, false},
		{"embedded quote", `"v1" "v2"`, `"v1" "v2"`, lm, false},
		{"etag absent", `"v1"`, "", lm, false},
		{"exact http-date match", lm, `"v1"`, lm, true},
		{"rfc850 same second", "Tuesday, 17-Nov-26 10:00:00 GMT", "", lm, true},
		{"http-date earlier", "Tue, 17 Nov 2026 09:59:59 GMT", "", lm, false},
		{"http-date later", "Tue, 17 Nov 2026 10:00:01 GMT", "", lm, false},
		{"http-date absent last-modified", lm, `"v1"`, "", false},
		{"malformed date", "not-a-date", `"v1"`, lm, false},
		{"blank if-range", "   ", `"v1"`, lm, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IfRangeMatches(tc.ifRange, tc.etag, tc.lastModified); got != tc.want {
				t.Fatalf("IfRangeMatches(%q, %q, %q) = %v, want %v", tc.ifRange, tc.etag, tc.lastModified, got, tc.want)
			}
		})
	}
}
