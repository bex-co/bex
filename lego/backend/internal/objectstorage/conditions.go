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

package objectstorage

import (
	"net/http"
	"strings"
	"time"
)

// ConditionStatus evaluates the four conditional fields of a read, or of a copy's source,
// against an object as S3 does, in RFC 7232's order: 412 when If-Match fails,
// or, only without If-Match, If-Unmodified-Since fails; 304 when
// If-None-Match matches or, without it, If-Modified-Since says the object is
// unchanged, 0 when the object is to be served. A copy treats 304 as a failed
// precondition too (412).
func (o GetOptions) ConditionStatus(etag string, lastModified time.Time) int {
	if o.IfMatch != "" {
		if !etagListHas(o.IfMatch, etag, true) {
			return http.StatusPreconditionFailed
		}
	} else if !o.IfUnmodifiedSince.IsZero() && lastModified.After(o.IfUnmodifiedSince) {
		return http.StatusPreconditionFailed
	}
	if o.IfNoneMatch != "" {
		if etagListHas(o.IfNoneMatch, etag, false) {
			return http.StatusNotModified
		}
		return 0
	}
	if !o.IfModifiedSince.IsZero() && !lastModified.After(o.IfModifiedSince) {
		return http.StatusNotModified
	}
	return 0
}

// etagListHas reports whether a comma-separated list of entity tags, as a client sends in
// If-Match or If-None-Match, holds etag or "*". If-Match (strong) compares entity tags
// byte for byte and a weak tag never matches (RFC 9110 §13.1.1); If-None-Match (weak)
// compares them without the W/ prefix (§13.1.2). HEAD and a copy's source are judged
// here while GET forwards the raw headers to Wasabi, so the two compares must be the
// ones Wasabi makes or the same request answers differently by method.
func etagListHas(list, etag string, strong bool) bool {
	for _, tag := range strings.Split(list, ",") {
		if tag = strings.TrimSpace(tag); tag == "*" {
			return true
		} else if strong {
			if tag == etag && !isWeak(tag) && !isWeak(etag) {
				return true
			}
		} else if opaque(tag) == opaque(etag) {
			return true
		}
	}
	return false
}

func isWeak(tag string) bool { return strings.HasPrefix(tag, "W/") }

// etagEqual compares two part entity tags without their quotes or weak prefix,
// for CompleteMultipartUpload's check of a client's part list against the
// held parts (multipart.go), whose clients spell the returned tags freely.
// The conditional headers above do not use it: they compare as RFC 9110 says.
func etagEqual(a, b string) bool {
	norm := func(s string) string { return strings.Trim(opaque(s), `"`) }
	return norm(a) == norm(b)
}

// opaque is an entity tag without its weak prefix; its quotes stay, so an
// unquoted spelling never compares equal to the quoted tag Wasabi sends.
func opaque(tag string) string { return strings.TrimPrefix(strings.TrimSpace(tag), "W/") }
