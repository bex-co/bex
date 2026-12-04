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
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// maxFreshnessTTL is the RFC 9111 §1.2.2 upper bound for delta-seconds
// (2^31 - 1 seconds, matching upstreamAge's 31-bit clamp).
const maxFreshnessTTL = time.Duration(math.MaxInt32) * time.Second

// cacheDirectives holds the parsed RFC 9111 §5.2 / RFC 5861 response
// directives from a Cache-Control or CDN-Cache-Control header field.
type cacheDirectives struct {
	noStore              bool
	private              bool
	noCache              bool
	public               bool
	mustRevalidate       bool
	hasSMax              bool
	sMaxAge              time.Duration
	hasMax               bool
	maxAge               time.Duration
	hasSWR               bool
	staleWhileRevalidate time.Duration
	hasSIE               bool
	staleIfError         time.Duration
}

func (d cacheDirectives) disablesCache() bool {
	return d.noStore || d.private || d.noCache
}

func (d cacheDirectives) freshness() (time.Duration, bool) {
	if d.hasSMax {
		return d.sMaxAge, true
	}
	if d.hasMax {
		return d.maxAge, true
	}
	return 0, false
}

// hasControl reports whether this header field expresses a caching opt-out or
// an explicit freshness lifetime, so an empty, unrecognized, or TTL-less
// CDN-Cache-Control (such as "public") never discards Cache-Control.
func (d cacheDirectives) hasControl() bool {
	return d.disablesCache() || d.hasSMax || d.hasMax
}

// parseCacheControl parses every line of a Cache-Control or CDN-Cache-Control
// header into one cacheDirectives value per RFC 9111 §5.2.
func parseCacheControl(values []string) cacheDirectives {
	var d cacheDirectives
	for _, line := range values {
		parseCacheControlLine(line, &d)
	}
	return d
}

func parseCacheControlLine(s string, d *cacheDirectives) {
	for i := 0; i < len(s); {
		name, val, hasVal, valValid, next := scanDirective(s, i)
		i = next
		if name != "" {
			applyDirective(d, name, val, hasVal, valValid)
		}
	}
}

func scanDirective(s string, i int) (name, val string, hasVal, valValid bool, next int) {
	n := len(s)
	for i < n && (s[i] == ',' || isOWS(s[i])) {
		i++
	}
	if i >= n {
		return "", "", false, false, n
	}

	nameStart := i
	for i < n && s[i] != '=' && s[i] != ',' && !isOWS(s[i]) {
		i++
	}
	name = strings.ToLower(s[nameStart:i])
	i = skipOWS(s, i)

	if i >= n || s[i] == ',' {
		return name, "", false, false, i
	}
	if s[i] != '=' {
		return name, "", false, false, skipToComma(s, i)
	}

	val, valValid, i = scanDirectiveValue(s, i+1)
	return name, val, true, valValid, i
}

func scanDirectiveValue(s string, i int) (val string, valid bool, next int) {
	i = skipOWS(s, i)
	if i < len(s) && s[i] == '"' {
		val, valid, i = scanQuotedString(s, i)
	} else {
		start := i
		for i < len(s) && s[i] != ',' && !isOWS(s[i]) {
			i++
		}
		val, valid = s[start:i], true
	}
	i = skipOWS(s, i)
	if i < len(s) && s[i] != ',' {
		// Trailing unquoted tokens before the comma make the parameter value
		// malformed; skip to the next directive.
		return "", false, skipToComma(s, i)
	}
	return val, valid, i
}

func applyDirective(d *cacheDirectives, name, val string, hasVal, valValid bool) {
	switch name {
	case "no-store":
		d.noStore = true
	case "private":
		d.private = true
	case "no-cache":
		d.noCache = true
	case "public":
		d.public = true
	case "must-revalidate", "proxy-revalidate":
		d.mustRevalidate = true
	case "max-age":
		recordDelta(&d.maxAge, &d.hasMax, hasVal, valValid, val)
	case "s-maxage":
		recordDelta(&d.sMaxAge, &d.hasSMax, hasVal, valValid, val)
	case "stale-while-revalidate":
		recordDelta(&d.staleWhileRevalidate, &d.hasSWR, hasVal, valValid, val)
	case "stale-if-error":
		recordDelta(&d.staleIfError, &d.hasSIE, hasVal, valValid, val)
	}
}

func recordDelta(dst *time.Duration, set *bool, hasVal, valValid bool, val string) {
	if !hasVal || !valValid {
		return
	}
	if dur, ok := parseDeltaSeconds(val); ok && (!*set || dur < *dst) {
		*dst, *set = dur, true
	}
}

func isOWS(c byte) bool {
	return c == ' ' || c == '\t'
}

func skipOWS(s string, i int) int {
	for i < len(s) && isOWS(s[i]) {
		i++
	}
	return i
}

// scanQuotedString scans an RFC 9110 §5.6.4 quoted-string starting at the
// opening '"' at s[i]. It returns the unescaped content, whether a closing '"'
// was found, and the index immediately after the closing '"' (or len(s) if
// unterminated).
func scanQuotedString(s string, i int) (string, bool, int) {
	i++ // skip opening '"'
	var b strings.Builder
	for i < len(s) {
		switch s[i] {
		case '\\':
			if i+1 < len(s) {
				b.WriteByte(s[i+1])
				i += 2
				continue
			}
			return "", false, len(s)
		case '"':
			return b.String(), true, i + 1
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return "", false, len(s)
}

func skipToComma(s string, i int) int {
	for i < len(s) && s[i] != ',' {
		if s[i] == '"' {
			_, _, i = scanQuotedString(s, i)
			continue
		}
		i++
	}
	return i
}

// parseDeltaSeconds parses an RFC 9111 §1.2.2 delta-seconds value (1*DIGIT),
// clamping overflow to maxFreshnessTTL (2^31 - 1 seconds). Empty, negative, or
// non-digit values return (0, false) so callers ignore them.
func parseDeltaSeconds(s string) (time.Duration, bool) {
	if s == "" {
		return 0, false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	seconds, err := strconv.ParseUint(s, 10, 31)
	if err != nil {
		if errors.Is(err, strconv.ErrRange) {
			return maxFreshnessTTL, true
		}
		return 0, false
	}
	return time.Duration(seconds) * time.Second, true
}

// parseExpires computes the RFC 9111 §5.3 freshness lifetime from Expires
// relative to Date (falling back to now when Date is absent or unparseable).
// ok is false when no Expires header is present; when ok is true, a zero TTL
// means the response is already expired (including invalid values like "0").
func parseExpires(header http.Header, now time.Time) (time.Duration, bool) {
	values := header.Values("Expires")
	if len(values) == 0 {
		return 0, false
	}
	base := now
	if rawDate := strings.TrimSpace(header.Get("Date")); rawDate != "" {
		if parsedDate, err := http.ParseTime(rawDate); err == nil {
			base = parsedDate
		}
	}
	var minTTL time.Duration
	for i, raw := range values {
		exp, err := http.ParseTime(strings.TrimSpace(raw))
		if err != nil || !exp.After(base) {
			return 0, true
		}
		d := min(exp.Sub(base), maxFreshnessTTL)
		if i == 0 || d < minTTL {
			minTTL = d
		}
	}
	return minTTL, true
}
