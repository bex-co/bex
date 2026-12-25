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

package core

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"slices"
	"strings"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// The SELF-CARRYING keyset cursor, shared by every list whose rows cannot be
// resumed from by id (w3/m7 events, w3/m11 webhook deliveries). Most bex lists
// echo a row's ID back as the cursor (deploys, audit, env-vars); that pattern
// fails for two classes of list:
//
//  1. There is no row to look up. A composed feed's entry id is a hash of its
//     source row (ids.Derive) — nothing the store can turn back into "the
//     (timestamp, key) to page after".
//  2. The row may be GONE or CHANGED under the reader. A retention sweep
//     (audit_events) purges rows between two pages; a delivery row is updated
//     in place by retries. An id-as-cursor keyset subquery then silently
//     returns an empty page — pagination that stops early and looks like the
//     end of the list. A cursor that CARRIES its (at, key) keeps paging
//     correctly regardless.
//
// So the cursor is the keyset itself, base64url-encoded to stay opaque — which
// is exactly what Render promises a cursor is ("the cursor of the last
// resource returned"), and what its own cursors look like on the wire.

// cursorSep separates the two keyset components. Safe: an RFC3339Nano
// timestamp contains no '|', and row keys are over the id alphabet (plus ':').
const cursorSep = "|"

// KeysetCursor is a decoded cursor — the position to resume strictly after.
// The zero value is the head of the list.
type KeysetCursor struct {
	At  time.Time
	Key string
}

// EncodeKeysetCursor renders a row's keyset as the opaque cursor a client
// echoes back. Nanosecond precision: two rows in the same microsecond must
// still order and resume deterministically, and the Key tiebreak only helps if
// the timestamp it is paired with round-trips exactly.
func EncodeKeysetCursor(at time.Time, key string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + cursorSep + key))
}

// DecodeKeysetCursor parses a cursor back into its keyset. An empty cursor is
// the head of the list (zero keyset), not an error. A malformed one is
// ErrBadRequest (400) rather than a silently empty page: a client that garbles
// its cursor is a bug worth surfacing, and unlike an id-as-cursor there is no
// legitimate "unknown cursor" case — the value is self-describing, so if it
// doesn't parse, it was never one of ours.
func DecodeKeysetCursor(cursor string) (KeysetCursor, error) {
	if cursor == "" {
		return KeysetCursor{}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return KeysetCursor{}, InvalidCursorError(cursor)
	}
	at, key, ok := strings.Cut(string(raw), cursorSep)
	if !ok {
		return KeysetCursor{}, InvalidCursorError(cursor)
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	// A key with a NUL or invalid UTF-8 was never one of ours, and binding it
	// as Postgres text is a 22021 fault: base64 carries it past the API's
	// query-text check.
	if err != nil || !ValidText(key) {
		return KeysetCursor{}, InvalidCursorError(cursor)
	}
	return KeysetCursor{At: t, Key: key}, nil
}

// InvalidCursorSentence is Render's refusal of a cursor its list never issued
// (read live 2026-12-24, w6/m1165): `invalid cursor: "zzz"`, the value
// between plain quotes. bex repeats it only when it is made of an id's
// characters (IDCharacters, ADR006 § A refusal names the field), and says
// `invalid cursor` otherwise.
func InvalidCursorSentence(cursor string) string { return invalidCursorSentence(cursor, ": ") }

// SandboxInvalidCursorSentence is the sandbox group, build and snapshot lists'
// InvalidCursorSentence, with no colon: `invalid cursor "zzz"`.
func SandboxInvalidCursorSentence(cursor string) string { return invalidCursorSentence(cursor, " ") }

func invalidCursorSentence(cursor, sep string) string {
	if IDCharacters.MatchString(cursor) {
		return "invalid cursor" + sep + `"` + cursor + `"`
	}
	return "invalid cursor"
}

// InvalidCursorError is InvalidCursorSentence as a 400, with no "bad
// request: " before it.
func InvalidCursorError(cursor string) error {
	return BadRequestSentence(InvalidCursorSentence(cursor))
}

// CheckCursorShape refuses, in REST's sentence (InvalidCursorSentence), a
// cursor no GraphQL or MCP list could have issued: one made of characters
// none of their cursors has (an id's, a Secret key's, a domain name's and a
// keyset's base64url), or longer than any (w6/m1165). A list that pages on
// its rows' own cursors judges the rest with CheckBareCursor.
func CheckCursorShape(cursor string) error {
	if len(cursor) > 512 {
		return InvalidCursorError(cursor)
	}
	for i := range len(cursor) {
		switch c := cursor[i]; {
		case '0' <= c && c <= '9', 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', c == '.', c == '_', c == '*', c == '-':
		default:
			return InvalidCursorError(cursor)
		}
	}
	return nil
}

// CheckBareCursor refuses, in REST's sentence, a cursor a GraphQL or MCP list
// could not have issued (w6/392). Those surfaces hand the dashboard, the
// mobile app and agents each row's own cursor bare (an id, an env var's key,
// a file or domain name), so they take one that names a row the list holds
// (named; nil for a list paged in its store) or is an id of a kind its rows
// carry, by its prefix, which keeps a cursor whose row was deleted since its
// page was read paging as the empty tail. Junk, another kind's id and a name
// no row has are refused, as REST's gate refuses a cursor it did not issue.
func CheckBareCursor(cursor string, named func(string) bool, kinds ...ids.Kind) error {
	if cursor == "" {
		return nil
	}
	if err := CheckCursorShape(cursor); err != nil {
		return err
	}
	// A Blueprint's id reads in Render's exs- spelling, its blp- kind's alias.
	storage := ids.BlueprintStorageID(cursor)
	if slices.ContainsFunc(kinds, func(kind ids.Kind) bool { return strings.HasPrefix(storage, kind.Prefix()+"-") }) {
		return nil
	}
	if named != nil && named(cursor) {
		return nil
	}
	return InvalidCursorError(cursor)
}

// NamesRow is CheckBareCursor's named for a list paged in memory: whether
// cursor is the cursor of one of items.
func NamesRow[T any](items []T, cursorOf func(T) string) func(string) bool {
	return func(cursor string) bool {
		return slices.ContainsFunc(items, func(item T) bool { return cursorOf(item) == cursor })
	}
}

// CursorFamily names the kind of row a REST list cursor positions on: one per
// Render list, or per pair of lists that read the same rows (Key Value and
// its /redis spelling, an owner's and an organization's audit logs). A
// cursor issued for one family and sent to another list is that list's
// foreign cursor, which Render answers list by list (api.renderCursors).
// The values are written into issued cursors, so a family keeps its number.
type CursorFamily byte

// The REST list cursor (w6/m1165). Render's cursors are opaque and checked:
// it refuses junk, a bare id and a cursor with one character changed alike
// with `invalid cursor: "<v>"`. bex's lists page on their own cursors (an
// id, an env var's key, a domain name or a keyset), so the REST gate issues
// each of them wrapped in this envelope and takes back only what opens:
//
//	base32hex-lower( check[8] | family[1] | the list's own cursor )
//
// The check is the first 8 bytes of a SHA-256 over the family and the inner
// cursor, as Render's eight checked bytes are. It is not a secret: a made-up
// envelope only hands a handler a cursor it already had to judge, so the
// check makes a mistyped or cut cursor fail and nothing more. The alphabet is
// bex's id alphabet, inside IDCharacters, so the refusal of a changed cursor
// up to 64 characters (an id's envelope is 53 or 55) repeats it as Render's
// does; a keyset's envelope is longer and refused without the value.
var listCursorEncoding = base32.NewEncoding("0123456789abcdefghijklmnopqrstuv").WithPadding(base32.NoPadding)

const listCursorCheckLen = 8

func listCursorCheck(family CursorFamily, inner string) []byte {
	const domain = "bex list cursor\x00"
	msg := make([]byte, 0, len(domain)+1+len(inner))
	msg = append(append(append(msg, domain...), byte(family)), inner...)
	sum := sha256.Sum256(msg)
	return sum[:listCursorCheckLen]
}

// IssueListCursor wraps a list's own cursor in the envelope its REST answer
// carries. An empty inner cursor stays empty.
func IssueListCursor(family CursorFamily, inner string) string {
	if inner == "" {
		return ""
	}
	buf := make([]byte, 0, listCursorCheckLen+1+len(inner))
	buf = append(buf, listCursorCheck(family, inner)...)
	buf = append(buf, byte(family))
	buf = append(buf, inner...)
	return listCursorEncoding.EncodeToString(buf)
}

// OpenListCursor reads back an envelope IssueListCursor wrote: the family it
// was issued for and the list's own cursor. ok is false for anything else,
// one character changed, cut short or spelled in another case included. `=`
// padding is ignored, as Render pages a cursor with padding added.
func OpenListCursor(cursor string) (family CursorFamily, inner string, ok bool) {
	text := strings.TrimRight(cursor, "=")
	raw, err := listCursorEncoding.DecodeString(text)
	// The decoder skips newlines and the unused bits of the last character:
	// only the one spelling IssueListCursor writes opens.
	if err != nil || len(raw) <= listCursorCheckLen+1 || listCursorEncoding.EncodeToString(raw) != text {
		return 0, "", false
	}
	family, inner = CursorFamily(raw[listCursorCheckLen]), string(raw[listCursorCheckLen+1:])
	if subtle.ConstantTimeCompare(raw[:listCursorCheckLen], listCursorCheck(family, inner)) != 1 || !ValidText(inner) {
		return 0, "", false
	}
	return family, inner, true
}
