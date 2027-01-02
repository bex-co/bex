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
		if !etagListHas(o.IfMatch, etag) {
			return http.StatusPreconditionFailed
		}
	} else if !o.IfUnmodifiedSince.IsZero() && lastModified.After(o.IfUnmodifiedSince) {
		return http.StatusPreconditionFailed
	}
	if o.IfNoneMatch != "" {
		if etagListHas(o.IfNoneMatch, etag) {
			return http.StatusNotModified
		}
		return 0
	}
	if !o.IfModifiedSince.IsZero() && !lastModified.After(o.IfModifiedSince) {
		return http.StatusNotModified
	}
	return 0
}

// ConditionsFromHeader reads the four conditional headers a read sends, or, with prefix
// "X-Amz-Copy-Source-", the ones a copy sends about its source. A header that is not a
// valid HTTP date is ignored, as S3 does.
func ConditionsFromHeader(h http.Header, prefix string) GetOptions {
	o := GetOptions{IfMatch: h.Get(prefix + "If-Match"), IfNoneMatch: h.Get(prefix + "If-None-Match")}
	o.IfModifiedSince = httpTime(h.Get(prefix + "If-Modified-Since"))
	o.IfUnmodifiedSince = httpTime(h.Get(prefix + "If-Unmodified-Since"))
	return o
}

// httpTime is v as an HTTP date, or the zero time when v is empty or not one.
func httpTime(v string) time.Time {
	t, err := http.ParseTime(v)
	if err != nil {
		return time.Time{}
	}
	return t
}

// StoreConditions is storeConditions, exported for the public gateway, which forwards
// headers over HTTP instead of through this client but must put them in the form
// Wasabi answers as S3 does.
func (o GetOptions) StoreConditions() (GetOptions, bool) { return o.storeConditions() }

// storeConditions returns o with its conditions in a form Wasabi answers as S3 does, so one
// GET carries them, or false when there is none and bex has to judge them (getJudged).
// Measured on both stores on 2027-01-01 (#771, #780): Wasabi matches a single tag, quoted or
// not, and "If-None-Match: *", but never a weak tag, a list or "If-Match: *", and it does not
// judge a condition that answers 412 and one that answers 304 in S3's order when both are sent.
func (o GetOptions) storeConditions() (GetOptions, bool) {
	out := GetOptions{Range: o.Range}
	if o.IfMatch != "" {
		tag, single := singleTag(o.IfMatch)
		if !single {
			return GetOptions{}, false
		}
		if tag != "*" { // any object matches "*", and a missing one is a 404 without it too
			out.IfMatch = tag
		}
	} else {
		out.IfUnmodifiedSince = o.IfUnmodifiedSince
	}
	if o.IfNoneMatch != "" {
		tag, single := singleTag(o.IfNoneMatch)
		if !single {
			return GetOptions{}, false
		}
		out.IfNoneMatch = tag
	} else {
		out.IfModifiedSince = o.IfModifiedSince
	}
	refuses := out.IfMatch != "" || !out.IfUnmodifiedSince.IsZero()
	holdsBack := out.IfNoneMatch != "" || !out.IfModifiedSince.IsZero()
	if refuses && holdsBack {
		return GetOptions{}, false
	}
	return out, true
}

// singleTag returns the one entity tag of an If-Match or If-None-Match value, quoted and
// without a weak prefix, or "*". It is false for a list.
func singleTag(list string) (string, bool) {
	if strings.Contains(list, ",") {
		return "", false
	}
	if strings.TrimSpace(list) == "*" {
		return "*", true
	}
	return `"` + opaqueTag(list) + `"`, true
}

// IfRangeMatches reports whether an If-Range value names the object identified by
// etag and lastModified, as S3 answers (measured on 2027-01-01): a quoted entity
// tag matches with its weak prefix disregarded, and an HTTP date matches when the
// object has not changed since, so a later date than its Last-Modified does too.
// Anything else matches nothing, a tag without quotes included, which If-Match takes.
func IfRangeMatches(ifRange, etag string, lastModified time.Time) bool {
	v := strings.TrimSpace(ifRange)
	if v == "" {
		return false
	}
	if t, err := http.ParseTime(v); err == nil {
		return !lastModified.IsZero() && !lastModified.Truncate(time.Second).After(t)
	}
	return etag != "" && strings.HasSuffix(v, `"`) && etagEqual(v, etag)
}

// etagListHas reports whether a comma-separated list of entity tags, as a client sends in
// If-Match, holds etag or "*". Quotes and the weak prefix W/ are not part of the compare.
func etagListHas(list, etag string) bool {
	for _, tag := range strings.Split(list, ",") {
		if tag = strings.TrimSpace(tag); tag == "*" || etagEqual(tag, etag) {
			return true
		}
	}
	return false
}

// etagEqual compares two entity tags without their quotes or a weak prefix.
func etagEqual(a, b string) bool { return opaqueTag(a) == opaqueTag(b) }

// opaqueTag is an entity tag without its quotes or a weak prefix.
func opaqueTag(tag string) string {
	return strings.Trim(strings.TrimPrefix(strings.TrimSpace(tag), "W/"), `"`)
}
