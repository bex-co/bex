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

	"github.com/bex-co/bex/lego/operator/internal/byterange"
)

// edgeRangeHeader is the Range header http.ServeContent reads for a body of
// size bytes that answers at most maxRanges ranges (none: no Range addresses
// it), and whether that differs from the one hdr holds. "" drops the header,
// so the request gets 200 and the whole body: the edge ignores it, or it names
// more ranges than the body answers. Otherwise it names exactly the ranges
// byterange.Parse reads, which ServeContent sends as one 206 or a multipart
// one, or, when none is satisfiable, a first byte at the end, which it answers
// 416 with Content-Range bytes */<size>. A body of no bytes keeps
// ServeContent's 200 for that.
func edgeRangeHeader(hdr http.Header, size int64, maxRanges int) (value string, changed bool) {
	sent, present := hdr["Range"]
	if !present {
		return "", false
	}
	if maxRanges > 0 {
		if ranges, ok := byterange.Parse(hdr.Get("Range"), size); ok && len(ranges) <= maxRanges {
			value = byterange.Format(ranges, size)
		}
	}
	return value, len(sent) != 1 || sent[0] != value
}
