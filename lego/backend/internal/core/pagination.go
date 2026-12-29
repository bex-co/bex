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
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// QueryList is a REST list filter's values as Render's lists read them
// (read live 2026-12-25, w6/414): every value, repeated keys included, is
// decoded and then split at each comma, an encoded `%2C` too, and each piece
// is kept as sent, untrimmed, so ` a` names nothing. A blank piece is dropped
// and a repeated one kept once, in first occurrence order, giving OR
// alternatives within one filter dimension (ListValues). Where a Render list
// reads a blank piece as a value no row holds, its handler asks
// QueryListNamesNothing.
func QueryList(q url.Values, key string) []string {
	return ListValues(ListedValues(q, key))
}

// QueryListNamesNothing reports whether a list filter was sent with blank
// pieces alone (ListNamesNothing).
func QueryListNamesNothing(q url.Values, key string) bool {
	return ListNamesNothing(ListedValues(q, key))
}

// ListedValues is every piece of a REST query filter as Render reads it: the
// repeated and comma-joined values split at each comma, in the order sent,
// each piece as sent, untrimmed. A filter sent bare or blank is one blank
// piece (w6/385, w6/401, w6/414). A piece's own comma arrives as PieceComma.
func ListedValues(query url.Values, name string) []string {
	var values []string
	for _, raw := range query[name] {
		for piece := range strings.SplitSeq(raw, ",") {
			values = append(values, strings.ReplaceAll(piece, PieceComma, ","))
		}
	}
	return values
}

// NamesInQueryOrder is names in the order rawQuery first names each, the ones it
// does not name left out. A pair url.ParseQuery drops, for a `;` or an escape
// that does not unescape, names nothing.
func NamesInQueryOrder(rawQuery string, names []string) []string {
	var out []string
	for pair := range strings.SplitSeq(rawQuery, "&") {
		read, _ := url.ParseQuery(pair)
		for name := range read {
			if slices.Contains(names, name) && !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out
}

// PieceComma stands, in a query the REST gate has decoded, for a comma inside
// one piece of a filter's value: one that arrived escaped twice, which
// Render's filter parser takes as part of the piece (`suspended=a%252Cb`
// answers `invalid suspended value: a,b`, read live 2026-12-27, w6/430). It is
// a noncharacter, which Unicode keeps for a program's internal use.
const PieceComma = "\ufdd0"

// ListValues is the values a list filter's pieces name, as QueryList keeps
// them: each as sent, a blank one dropped and a repeated one kept once. A
// GraphQL or MCP list argument that means what a REST filter means reads its
// elements through it too.
func ListValues(pieces []string) []string {
	var out []string
	for _, piece := range pieces {
		if piece != "" && !slices.Contains(out, piece) {
			out = append(out, piece)
		}
	}
	return out
}

// ListNamesNothing reports whether a list filter holds blank pieces alone.
// GET /services' name, ownerId and environmentId and GET /projects' name read
// a blank piece as a value no row holds, so such a filter reads no row, where
// the Postgres, Key Value and environment lists drop it as though it were
// absent (read live 2026-12-25, w6/414).
func ListNamesNothing(pieces []string) bool {
	return len(pieces) > 0 && len(ListValues(pieces)) == 0
}

// IncludeBexEvents reads bex's includeBexEvents query flag on a Render list
// whose `type` or `event` is a closed enum Render's SDKs parse: the audit-log
// lists (w22/m903) and the service-events list (w22/m984). Absent or false
// answers only Render's vocabulary; true adds bex's own events; any other
// value is a named 400.
func IncludeBexEvents(q url.Values) (bool, error) {
	switch q.Get("includeBexEvents") {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, fmt.Errorf("%w: includeBexEvents must be true or false", ErrBadRequest)
	}
}

// AppendListValue is the agent-session list filters' normalization: trimmed,
// non-empty, first occurrence wins.
func AppendListValue(out []string, value string) []string {
	value = strings.TrimSpace(value)
	if value == "" || slices.Contains(out, value) {
		return out
	}
	return append(out, value)
}

// EnvironmentOwners is the owner list for a list endpoint that filters by
// environmentId: an environment id already names its workspace, so a caller that
// omitted ownerId gets the workspaces its environments live in instead of a
// confident empty list from the default workspace (w4/500). An explicit owners
// list, one with a piece that is not blank, is returned unchanged (the filters
// then intersect, as before). workspace resolves one environment under
// can_view authorization. An environment that does not exist or that the
// caller cannot view contributes no workspace, the same either way, and the
// list answers it afterwards (FirstEnvironmentNotFound) or reads no row of it.
// Any other error (the environments store is unwired or down) leaves the
// caller on the single-workspace default it had before this helper, so the
// list never gets worse than it was. With nothing resolved the caller keeps
// that default as well.
func EnvironmentOwners(ctx context.Context, owners, environmentIDs []string, workspace func(context.Context, string) (string, error)) []string {
	if len(ListValues(owners)) > 0 || len(environmentIDs) == 0 || workspace == nil {
		return owners
	}
	var out []string
	for _, environmentID := range environmentIDs {
		owner, err := workspace(ctx, environmentID)
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden) {
			continue
		}
		if err != nil {
			return owners
		}
		if owner != "" && !slices.Contains(out, owner) {
			out = append(out, owner)
		}
	}
	return out
}

// FirstEnvironmentNotFound is GET /postgres', /key-value's and /redis' answer
// to the first environmentId piece the caller cannot find, after the owners
// and the region (read live 2026-12-25, w6/421): 404 `not found: environment:
// <id>`, the id repeated only when it is made of an id's characters
// (IDCharacters, ADR006), where Render repeats it as sent. An environment that
// exists nowhere and one in a workspace the caller is not in answer alike, so
// the answer is no existence oracle. A blank piece is dropped, and an error
// that does not say the environment cannot be found leaves the filter to read
// no row of it, as before. workspace is EnvironmentOwners', asked for each
// environment by its public evm- id, a legacy env- one respelled.
func FirstEnvironmentNotFound(ctx context.Context, pieces []string, workspace func(context.Context, string) (string, error)) error {
	if workspace == nil {
		return nil
	}
	for _, piece := range ListValues(pieces) {
		if _, err := workspace(ctx, ids.EnvironmentPublicID(piece)); CannotFind(err) {
			return environmentNotFound(piece)
		}
	}
	return nil
}

// CannotFind reports whether err says a workspace, an environment or a
// project is one the caller cannot find: it exists nowhere, or the caller
// holds no role in it. A refusal with a cause of its own (an OAuth scope, a
// login requirement, a key's grant) is not, and keeps its answer.
func CannotFind(err error) bool {
	return errors.Is(err, ErrNotFound) || IsRoleRefusal(err)
}

// OwnerAnswer is how a Render list answers an ownerId piece it cannot find:
// a workspace that exists nowhere or one the caller is not in, alike, so the
// answer is no existence oracle (read live 2026-12-25, w6/421).
type OwnerAnswer int

const (
	// OwnersSkipped lists no row of it: GET /services, /env-groups,
	// /registrycredentials and /build-sources.
	OwnersSkipped OwnerAnswer = iota
	// FirstOwnerNotFound answers the first with 404 `not found: owner: <id>`,
	// a blank piece dropped: GET /postgres, /key-value and /redis.
	FirstOwnerNotFound
	// OwnersNotFound answers 404 `not found: owners <ids>`, every piece it
	// cannot find in the order sent, a repeated one repeated, joined by `, `,
	// a blank piece dropped: GET /disks, /webhooks, /environments,
	// /notification-settings/overrides and /logs/streams/resource.
	OwnersNotFound
	// OwnersNotFoundBlankToo is OwnersNotFound with a blank piece one it
	// cannot find, so `ownerId=` answers `not found: owners `: GET /projects
	// and /blueprints.
	OwnersNotFoundBlankToo
)

// FindOwners reads a REST list's ownerId pieces (ListedValues) as answer
// says: found is the owners find admits, each once in the order sent, and
// named reports whether the pieces name any owner at all, a blank piece being
// none unless answer reads it as one. find authorizes one owner (a list's own
// per-workspace read or authorization); a refusal that says the caller cannot
// find the workspace (CannotFind) is answered as answer says, and any other
// error is returned as it is. A refusal repeats the ids only when each is
// made of an id's characters (IDCharacters, ADR006), and says `not found:
// owner` or `not found: owners` otherwise, where Render repeats any value.
func FindOwners(ctx context.Context, answer OwnerAnswer, pieces []string, find func(context.Context, string) error) (found []string, named bool, err error) {
	var missing []string
	unfound := map[string]bool{}
	for _, piece := range pieces {
		if piece == "" {
			if answer == OwnersNotFoundBlankToo {
				named = true
				missing = append(missing, piece)
			}
			continue
		}
		named = true
		if slices.Contains(found, piece) {
			continue
		}
		if !unfound[piece] {
			err := find(ctx, piece)
			if err == nil {
				found = append(found, piece)
				continue
			}
			if !CannotFind(err) {
				return nil, true, err
			}
			unfound[piece] = true
		}
		switch answer {
		case OwnersSkipped:
		case FirstOwnerNotFound:
			return nil, true, NotFoundSentence("not found: owner" + RepeatedID(": ", piece))
		default:
			missing = append(missing, piece)
		}
	}
	if len(missing) > 0 {
		return nil, true, ownersNotFound(missing)
	}
	return found, named, nil
}

func ownersNotFound(missing []string) error {
	for _, owner := range missing {
		if !IDCharacters.MatchString(owner) {
			return NotFoundSentence("not found: owners")
		}
	}
	return NotFoundSentence("not found: owners " + strings.Join(missing, ", "))
}

// ListForCaller is a Render list over the workspaces it answers for
// (Base.ListOwnerIDs, w8/m149): the owners its ownerId pieces name, read as
// answer says (FindOwners), list running once for each it finds, the rows
// concatenated in the order sent; or, when the pieces name none, every
// workspace the caller belongs to. Each list is scoped to its own workspace,
// so distinct owners never return the same resource. A member workspace the
// caller cannot read is skipped rather than failing an unfiltered list that
// used to answer from one workspace, and a caller with no membership of its
// own keeps the single-workspace default: one list call with "".
func ListForCaller[T any](ctx context.Context, b *Base, answer OwnerAnswer, pieces []string, list func(context.Context, string) ([]T, error)) ([]T, error) {
	listed := map[string][]T{}
	found, named, err := FindOwners(ctx, answer, pieces, func(ctx context.Context, owner string) error {
		items, err := list(ctx, owner)
		listed[owner] = items
		return err
	})
	if err != nil {
		return nil, err
	}
	if named {
		var out []T
		for _, owner := range found {
			out = append(out, listed[owner]...)
		}
		return out, nil
	}
	members, err := b.ListOwnerIDs(ctx, nil)
	if err != nil || len(members) == 0 {
		if err != nil {
			return nil, err
		}
		return list(ctx, "")
	}
	var out []T
	for _, owner := range members {
		items, err := list(ctx, owner)
		if errors.Is(err, ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	return out, nil
}

// ParseTime parses one optional RFC3339 field value and returns a named bad
// request for malformed input — QueryTime's string-argument core, for the
// GraphQL/MCP adapters that receive strings rather than query values. A
// malformed value must never be silently ignored: falling back to a default
// widens the effective window past caps like BEX_MAX_QUERY_HOURS.
//
// The message carries a worked example because a caller who spelled a
// timestamp wrong has no other way to see the expected shape.
func ParseTime(field, value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, timeRefusal(field)
	}
	return parsed, nil
}

// ParseTimeArg is ParseTime for an adapter that can tell an omitted bound
// from one sent empty: a GraphQL argument, an MCP field or a query value read
// as a pointer. nil is omitted and reads as an open bound. A present value
// must parse, "" included, as REST's request gate refuses `?startTime=` and
// Render's MCP tools refuse `startTime: ""` (w2/m1008).
func ParseTimeArg(field string, value *string) (time.Time, error) {
	if value == nil {
		return time.Time{}, nil
	}
	if *value == "" {
		return time.Time{}, timeRefusal(field)
	}
	return ParseTime(field, *value)
}

// ParseTimeWindowArg parses the optional startTime/endTime RFC3339 bounds
// bex's own datastore log and metric reads share (REST
// `?startTime=&endTime=`, GraphQL, and MCP) — one parser so the surfaces
// cannot drift on the accepted format or the non-echoing bad-request error
// naming the offending field. Render's log reads take ListTimes. Each bound is
// omitted (nil, an open bound) or present and valid (ParseTimeArg).
func ParseTimeWindowArg(startTime, endTime *string) (since, end time.Time, err error) {
	if since, err = ParseTimeArg("startTime", startTime); err != nil {
		return time.Time{}, time.Time{}, err
	}
	if end, err = ParseTimeArg("endTime", endTime); err != nil {
		return time.Time{}, time.Time{}, err
	}
	return since, end, nil
}

// ParseTimeArgAs is ParseTimeArg for an MCP tool that shares Render's name:
// a present value, "" included, goes to time.Parse(time.RFC3339, …) and a
// failure is refused in the sentence refuse builds from field and Go's parse
// error, as the Render handler words it (ADR006 § MCP argument refusals).
func ParseTimeArgAs(field string, value *string, refuse func(field string, parseErr error) string) (time.Time, error) {
	if value == nil {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, *value)
	if err != nil {
		return time.Time{}, BadRequestSentence(refuse(field, err))
	}
	return parsed, nil
}

// EventTimestamp is an event's timestamp as Render's events read it, on
// REST, GraphQL, MCP and the webhook that announces the event alike
// (w37/059): UTC, to the microsecond the store keeps, with trailing zeros
// trimmed as RFC3339Nano trims them (…T05:05:03.536704Z, …T05:06:49.5293Z,
// and …T05:06:08Z for a time recorded to the whole second).
func EventTimestamp(at time.Time) string {
	return at.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
}

// QueryArg reads an optional query value as a pointer: nil when the key is
// absent, "" when it is sent empty (`?startTime=`).
func QueryArg(q url.Values, key string) *string {
	if !q.Has(key) {
		return nil
	}
	v := q.Get(key)
	return &v
}

// timeRefusal is the 400 for a bound that is not an RFC3339 timestamp, the
// sentence REST's request gate answers for a date-time query value too.
func timeRefusal(field string) error {
	return fmt.Errorf("%w: %s", ErrBadRequest, TimeRefusalSentence(field))
}

// TimeRefusalSentence names field and the shape it must take.
func TimeRefusalSentence(field string) string {
	return field + " must be an RFC3339 timestamp (e.g. 2026-01-02T15:04:05Z)"
}

// ListTimes is how a Render list reads its time filters (createdBefore,
// finishedAfter, sentBefore, startTime, ...) and words its refusal of one
// that does not parse. Each list's REST handler decodes its query with one of
// two decoders, the one its answer to an undeclared parameter names (read
// live 2026-12-25, w6/417).
type ListTimes uint8

const (
	// FilterFieldTimes is Render's filter parser, which answers an undeclared
	// parameter `invalid filter parameter: <p> is not a valid field`
	// (/services, a service's deploys, jobs, custom domains and events, env
	// groups, projects, registry credentials, build sources): one value each,
	// a repeated or comma-joined one refused (FilterSingleValue), valid ones
	// too, and one that does not parse in FilterTimeLayout refused by
	// UnparsedFilterInput, a blank one included, judged in the order the query
	// names them. GraphQL and MCP read an offset too (ParseArgs).
	FilterFieldTimes ListTimes = iota + 1
	// SchemaDecodedTimes is Render's schema decoder, which answers an
	// undeclared parameter `could not parse filter parameters: schema:
	// invalid path "<p>"` (Postgres, Key Value, disks, environments, a
	// webhook's events, the audit logs, the three log reads): it reads the
	// last comma piece of the last value (LastListedPiece), a blank one
	// included, refuses one that does not parse with `could not parse filter
	// parameters: schema: error converting value for "<f>". Details: <Go's
	// parse error>`, and counts the other refusals of its pass
	// (SchemaOtherErrors).
	SchemaDecodedTimes
)

// Refusal is lt's 400 for field's value that does not parse, beside others
// other refusals of the same pass, which only the schema decoder counts. It
// repeats the value only when it is made of an id's characters (IDCharacters,
// ADR006): otherwise the filter parser's sentence leaves it out and the
// schema decoder's drops its details.
func (lt ListTimes) Refusal(field, value string, others int) error {
	if lt != SchemaDecodedTimes {
		return UnparsedFilterInput(field, value)
	}
	sentence := `could not parse filter parameters: schema: error converting value for "` + field + `"`
	if _, err := time.Parse(time.RFC3339, value); err != nil && IDCharacters.MatchString(value) {
		sentence += ". Details: " + err.Error()
	}
	return BadRequestSentence(sentence + SchemaOtherErrors(others))
}

// ParseArgs parses a GraphQL or MCP list's time arguments, fields and values
// in step, as its REST twin refuses the one value of each it reads: nil is an
// open bound, and a value time.Parse(time.RFC3339) refuses, "" included, is
// refused in lt's words, the first named and, by the schema decoder, the
// others counted.
func (lt ListTimes) ParseArgs(fields []string, values []*string) ([]time.Time, error) {
	parsed := make([]time.Time, len(fields))
	refused := -1
	others := 0
	for i, value := range values {
		if value == nil {
			continue
		}
		t, err := time.Parse(time.RFC3339, *value)
		switch {
		case err == nil:
			parsed[i] = t
		case refused < 0:
			refused = i
		default:
			others++
		}
	}
	if refused >= 0 {
		return nil, lt.Refusal(fields[refused], *values[refused], others)
	}
	return parsed, nil
}

// ParseWindowArgs is ParseArgs for one before/after pair. An inverted one
// holds nothing (TimeWindow).
func (lt ListTimes) ParseWindowArgs(beforeKey string, before *string, afterKey string, after *string) (TimeWindow, error) {
	parsed, err := lt.ParseArgs([]string{beforeKey, afterKey}, []*string{before, after})
	if err != nil {
		return TimeWindow{}, err
	}
	return TimeWindow{Before: parsed[0], After: parsed[1]}, nil
}

// LastListedPiece is the value Render's schema decoder reads of a query
// parameter sent as values: the last comma piece of the last one.
func LastListedPiece(values []string) string {
	if len(values) == 0 {
		return ""
	}
	last := values[len(values)-1]
	return last[strings.LastIndex(last, ",")+1:]
}

// SchemaOtherErrors is Render's schema decoder's count of the n refusals of
// its pass it does not name, gorilla/schema's ` (and 1 other error)`.
func SchemaOtherErrors(n int) string {
	switch {
	case n == 1:
		return " (and 1 other error)"
	case n > 1:
		return fmt.Sprintf(" (and %d other errors)", n)
	}
	return ""
}

// FilterSingleValue is the one value of field a read that decodes its query
// with Render's filter parser takes; ok is false when the read names none. It
// refuses one sent more than once, repeated or comma-separated, as `field
// <name> only accepts one value` (read live 2026-12-22 to 2026-12-25, w6/342,
// w6/388, w6/407 on /metrics, w6/417 on the lists).
func FilterSingleValue(v url.Values, field string) (value string, ok bool, err error) {
	values, ok := v[field]
	switch {
	case !ok:
		return "", false, nil
	case len(values) > 1 || strings.Contains(values[0], ","):
		return "", true, BadRequestSentence("field " + field + " only accepts one value")
	}
	return values[0], true, nil
}

// FilterTimeLayout is how Render's filter parser reads a time: RFC 3339 with
// its zone the letter Z alone, so one with an offset does not parse, `+00:00`
// and `-01:00` included (read live 2026-12-26 on /metrics, w6/419, and
// 2026-12-27 on every list that reads its times so, w6/430). Go's parse still
// reads fractional seconds after the seconds (`.5Z`), as Render's does.
const FilterTimeLayout = "2006-01-02T15:04:05Z"

// UnparsedFilterInput is Render's filter parser's refusal of a value that does
// not parse, a blank one included (read live 2026-12-22, w6/342, and
// 2026-12-25, w6/417). It repeats the value only when it is made of an id's
// characters (IDCharacters, ADR006).
func UnparsedFilterInput(field, value string) error {
	input := "input"
	if IDCharacters.MatchString(value) {
		input += " " + value
	}
	return BadRequestSentence("invalid filter parameter: could not parse " + input + " for field " + field)
}

// QueryTime parses one optional RFC3339 list-filter boundary and returns a
// named bad request for malformed input, so adapters never silently ignore it.
func QueryTime(q url.Values, key string) (time.Time, error) {
	return ParseTime(key, q.Get(key))
}

// TimestampLess orders two RFC3339Nano stamps chronologically. String order is
// wrong for them: RFC3339Nano trims trailing zeros, so "…:28Z" sorts after
// "…:28.5Z" and "…:28.92Z" after "…:28.922Z" (w8/044). An unparseable stamp
// falls back to string order so a malformed line still sorts deterministically.
func TimestampLess(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339Nano, a)
	tb, errB := time.Parse(time.RFC3339Nano, b)
	if errA != nil || errB != nil {
		return a < b
	}
	return ta.Before(tb)
}

// ValidateQueryRange rejects an empty or inverted explicit time range in
// Render's metrics sentence, which its /metrics reads answer word for word
// (read live 2026-12-22, w6/316). Zero bounds stay open so callers can apply
// their own defaults.
func ValidateQueryRange(start, end time.Time) error {
	if !start.IsZero() && !end.IsZero() && !start.Before(end) {
		return BadRequestSentence("end time must be after start time")
	}
	return nil
}

// CapQueryStart moves start forward to maxHours before end, or before now
// when end is open or later: the BEX_MAX_QUERY_HOURS clamp log and metrics
// reads share, as Render documents no range limit on either (w8/374,
// w6/m869). maxHours <= 0 disables it, and an open start stays open.
func CapQueryStart(maxHours int, now, start, end time.Time) time.Time {
	if maxHours <= 0 || start.IsZero() {
		return start
	}
	if end.IsZero() || now.Before(end) {
		end = now
	}
	if floor := end.Add(-time.Duration(maxHours) * time.Hour); floor.After(start) {
		return floor
	}
	return start
}

// ValidateInclusiveQueryRange is ValidateQueryRange for an inclusive
// [start, end] window — the log service's own reads, where a single-instant
// window [t, t] names exactly the lines stamped t (w8/043). Render's logs
// reads refuse [t, t] before it in their own sentence (logs.checkRenderWindow,
// w6/328). Only an inverted range is refused.
func ValidateInclusiveQueryRange(start, end time.Time) error {
	if !start.IsZero() && !end.IsZero() && start.After(end) {
		return fmt.Errorf("%w: startTime must be before or equal to endTime", ErrBadRequest)
	}
	return nil
}

// ValidateBoundOrder is the refusal of a window whose lower bound lies after
// its upper bound, on a list that refuses one: Render's `<upperKey> must be
// after <lowerKey>`, which its project, environment, disk, Postgres and Key
// Value lists answer (read live 2026-12-27, w6/m1173). A pair that is equal,
// which those lists take too, or has an open (zero) end, is valid. Render's
// other lists list nothing for an inverted window (QueryTimeWindow).
func ValidateBoundOrder(lowerKey string, lower time.Time, upperKey string, upper time.Time) error {
	if !lower.IsZero() && !upper.IsZero() && lower.After(upper) {
		return BadRequestSentence(upperKey + " must be after " + lowerKey)
	}
	return nil
}

// Validate refuses a window whose After lies after its Before, naming the
// two parameters beforeKey and afterKey it was read from.
func (w TimeWindow) Validate(beforeKey, afterKey string) error {
	return ValidateBoundOrder(afterKey, w.After, beforeKey, w.Before)
}

// TimeWindow is one Render `<field>Before`/`<field>After` list-filter range.
// The zero value admits everything, and one whose After is not before its
// Before admits nothing (holdsNothing).
type TimeWindow struct{ Before, After time.Time }

// holdsNothing reports a window no instant lies in: an inverted one, and an
// equal one, since both ends are exclusive.
func (w TimeWindow) holdsNothing() bool {
	return !w.Before.IsZero() && !w.After.IsZero() && !w.After.Before(w.Before)
}

// QueryTimeWindow parses one before/after RFC3339 pair — Render's
// createdBefore/createdAfter shape — with QueryTime's named bad request. An
// inverted pair lists nothing, as on Render's service, env group, registry
// credential and build source lists (read live 2026-12-27, w6/m1173); the
// lists that refuse one read it with QueryOrderedTimeWindow.
func QueryTimeWindow(q url.Values, beforeKey, afterKey string) (TimeWindow, error) {
	before, err := QueryTime(q, beforeKey)
	if err != nil {
		return TimeWindow{}, err
	}
	after, err := QueryTime(q, afterKey)
	if err != nil {
		return TimeWindow{}, err
	}
	return TimeWindow{Before: before, After: after}, nil
}

// QueryOrderedTimeWindow is QueryTimeWindow for a list that refuses an After
// later than Before (ValidateBoundOrder).
func QueryOrderedTimeWindow(q url.Values, beforeKey, afterKey string) (TimeWindow, error) {
	w, err := QueryTimeWindow(q, beforeKey, afterKey)
	if err != nil {
		return TimeWindow{}, err
	}
	return w, w.Validate(beforeKey, afterKey)
}

// Contains reports whether an RFC3339 timestamp falls inside the window
// (exclusive on both ends, matching Render). A timestamp this cannot place —
// empty on records pre-dating timestamp stamping, or unparseable — is admitted
// rather than silently dropped: omitted data does not imply exclusion (w2/m51).
// A window that holds nothing drops it all the same.
func (w TimeWindow) Contains(raw string) bool {
	if w.Before.IsZero() && w.After.IsZero() {
		return true
	}
	if w.holdsNothing() {
		return false
	}
	value, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return true
	}
	return w.ContainsTime(value)
}

// ContainsTime is Contains for a view that already holds a time.Time rather
// than Render's wire string. Same window, same exclusive bounds — formatting a
// timestamp only to parse it straight back would be the only alternative, and
// would quietly admit anything that failed to round-trip.
func (w TimeWindow) ContainsTime(value time.Time) bool {
	return (w.Before.IsZero() || value.Before(w.Before)) && (w.After.IsZero() || value.After(w.After))
}

// ParseEnum validates one optional list-filter enum, returning it unchanged
// when empty (absent ⇒ unfiltered) or allowed, and a named bad request
// otherwise. Adapters with typed arguments (GraphQL/MCP) share it with REST so
// one vocabulary and one 400 message serve every surface: the sentence is the
// one REST's request gate answers, "<key> must be one of a|b" (w2/m1012), so
// list the values in Render's order.
func ParseEnum(key, value string, allowed ...string) (string, error) {
	if value == "" || slices.Contains(allowed, value) {
		return value, nil
	}
	return "", fmt.Errorf("%w: %s must be one of %s", ErrBadRequest, key, strings.Join(allowed, "|"))
}

// Filter returns the items satisfying keep, in order. It allocates a new slice
// rather than compacting in place so a caller's input is never mutated.
func Filter[T any](items []T, keep func(T) bool) []T {
	out := make([]T, 0, len(items))
	for _, item := range items {
		if keep(item) {
			out = append(out, item)
		}
	}
	return out
}

// Render's `direction` ordering enum, shared by every list endpoint that
// honors it (logs and audit logs): forward starts with the oldest item in the
// window, and every other value, `backward`, empty, `FORWARD` or `sideways`,
// is the newest-first default, never a refusal (read 2026-12-24 on /v1/logs,
// /logs/values and the tail, w6/364).
const (
	DirectionBackward = "backward"
	DirectionForward  = "forward"
)

// Render's cursor-pagination contract for list endpoints
// (docs/render-artifacts/owners-api.md, pagination.md): the `limit` query
// param defaults to 20 and is clamped to [1, 100]; `cursor` is the opaque
// position of the last item from the prior page.
const (
	DefaultPageLimit = 20
	MaxPageLimit     = 100
)

// ErrLimitNotPositive is the 400 for a `limit` the caller explicitly supplied
// as zero or a negative number.
//
// Which of the two limit policies here a list wants is decided by ONE question:
// does its store read limit <= 0 as "absent" and substitute a cap of its own?
// If so it must REJECT (QueryLimit / this sentinel) — letting the value through
// answers with the full cap dressed as the page the caller asked for, and the
// response looks identical either way, so nothing surfaces the mistake. If
// instead the adapter substitutes a real default, CLAMP (PageParams/PageLimit).
//
// Only a surface that can still see PRESENCE may reject an explicit zero: by
// the time a list filter holds an int, zero is also how "omitted" arrives.
var ErrLimitNotPositive = fmt.Errorf("%w: limit must be a positive integer", ErrBadRequest)

// QueryLimit parses the `limit` query param for a REJECT-policy list (see
// ErrLimitNotPositive). Absent stays 0 — the store's own cap applies — while a
// present-but-unparseable or non-positive value is a 400 rather than a silent
// fall-back to a default page.
//
// This is the deliberate counterpart to PageParams, not a duplicate of it:
// PageParams' absent-means-DefaultPageLimit and unparseable-means-default
// readings are both wrong for these lists.
func QueryLimit(q url.Values) (int, error) {
	v := q.Get("limit")
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, ErrLimitNotPositive
	}
	return n, nil
}

// PageParams parses Render's `cursor` + `limit` query params. after is the
// opaque cursor to resume after (empty ⇒ first page); limit is clamped to
// [1, MaxPageLimit], defaulting to DefaultPageLimit when absent or unparseable.
// This is the CLAMP policy; see ErrLimitNotPositive for when to reject instead.
func PageParams(q url.Values) (after string, limit int) {
	after = q.Get("cursor")
	limit = DefaultPageLimit
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	return after, PageLimit(limit)
}

// PageLimitOrDefault is PageLimit for a typed adapter, where 0 means the
// argument was OMITTED rather than set to zero: absent ⇒ DefaultPageLimit, and
// anything else clamps through PageLimit.
//
// It exists because PageLimit alone is the wrong function for that job and
// fails quietly. PageLimit(0) is 1 — correct for a query string, where
// PageParams has already substituted the default before clamping, and wrong
// for an MCP/GraphQL int, where 0 IS the absent value. A list that reached for
// PageLimit directly therefore served one item per page while its own schema
// advertised twenty, and paged correctly, so only the page size gave it away
// (found in list_environments). Three sibling MCP tools had already hand-rolled
// this two-line branch to avoid that; this is the seam they were reinventing.
//
// Deliberately keyed on == 0, not < 1 — the more forgiving rule is
// PageLimitOrAbsent below. Folding the two together would silently turn a
// negative limit's answer from a default page into a one-item page.
// gqlutil.Page is left on neither: it already detects absence from the
// ARGUMENT MAP, which is strictly better than inferring it from a zero, and
// switching it would change what an explicit `limit: 0` returns.
func PageLimitOrDefault(limit int) int {
	if limit == 0 {
		return DefaultPageLimit
	}
	return PageLimit(limit)
}

// PageLimitOrAbsent is PageLimitOrDefault for a list that reads ANY value
// below one as "absent" — negatives included — rather than only zero. That is
// the more forgiving of the two rules: a caller who sends a nonsensical
// negative gets the default page instead of the one-row floor PageLimit would
// clamp them to.
//
// Neither rule is wrong; what is wrong is a list inventing a third. Each of the
// three feature lists on this rule had spelled it out itself, and one of them
// (blueprint syncs) folded the absent and oversized arms into a single branch,
// so asking for 500 rows returned 20 — fewer than asking for none.
func PageLimitOrAbsent(limit int) int {
	if limit < 1 {
		return DefaultPageLimit
	}
	return min(limit, MaxPageLimit)
}

// PageLimit clamps a caller-supplied page size to Render's public bounds.
// Adapters with typed arguments (GraphQL/MCP) use this to apply the same
// semantics as PageParams without round-tripping through URL strings. When 0
// means "omitted" rather than "zero", use PageLimitOrDefault instead.
func PageLimit(limit int) int {
	switch {
	case limit < 1:
		limit = 1
	case limit > MaxPageLimit:
		limit = MaxPageLimit
	}
	return limit
}

// Page returns the window of items after the `after` cursor (exclusive; empty
// starts at the head), capped at limit. cursorOf yields each item's opaque
// cursor — the value a client echoes back as `cursor` to fetch the next page.
// An `after` that matches no item yields an empty page (Render's end-of-list
// behavior: a shorter/empty page signals the client to stop). Implements the
// contract in docs/render-artifacts/owners-api.md; a nil/empty input is
// returned unchanged.
func Page[T any](items []T, after string, limit int, cursorOf func(T) string) []T {
	start := 0
	if after != "" {
		start = len(items) // unknown cursor ⇒ empty tail
		for i, it := range items {
			if cursorOf(it) == after {
				start = i + 1
				break
			}
		}
	}
	if start >= len(items) {
		return items[len(items):]
	}
	end := start + limit
	if end > len(items) {
		end = len(items)
	}
	return items[start:end]
}

// PageNext is Page plus the cursor that continues it: the page's last item's
// cursor when more items follow it, empty when the page ends the list, so a
// caller knows the last page without asking for an empty one.
func PageNext[T any](items []T, after string, limit int, cursorOf func(T) string) (page []T, next string) {
	page = Page(items, after, limit, cursorOf)
	if n := len(page); n > 0 && cursorOf(page[n-1]) != cursorOf(items[len(items)-1]) {
		next = cursorOf(page[n-1])
	}
	return page, next
}

// StablePage applies cursor pagination only when requested. An omitted
// cursor+limit returns items unchanged, preserving pre-pagination clients'
// complete-list response and ordering. A requested page is sorted by its
// stable unique cursor first, so separate requests cannot duplicate or skip an
// item merely because the backing store returned a different list order.
//
// Callers normalize limit with PageParams or PageLimit before calling.
func StablePage[T any](items []T, after string, limit int, requested bool, cursorOf func(T) string) []T {
	if !requested {
		return items
	}
	return Page(SortedByCursor(items, cursorOf), after, limit, cursorOf)
}

// SortedByCursor is a copy of items in cursor (id) order, the order REST
// answers every list in.
func SortedByCursor[T any](items []T, cursorOf func(T) string) []T {
	ordered := slices.Clone(items)
	slices.SortStableFunc(ordered, func(a, b T) int {
		return cmp.Compare(cursorOf(a), cursorOf(b))
	})
	return ordered
}

// ParseLimit64 parses an optional integer query param value without echoing
// raw caller input or Go's strconv.ParseInt internals (w36/m843 t005,
// w34-routine/224). Empty raw => 0 (downstream default).
func ParseLimit64(key, raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %s must be an integer", ErrBadRequest, key)
	}
	return n, nil
}

// ParseLimitRange64 parses an optional integer query param value and enforces
// 1 <= limit <= max when non-empty.
func ParseLimitRange64(key, raw string, max int64) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	n, err := ParseLimit64(key, raw)
	if err != nil {
		return 0, err
	}
	if err := CheckLimitRange(n, max); err != nil {
		return 0, err
	}
	return n, nil
}

// QueryLimit64 parses an optional `limit` query param for the log endpoints,
// whose downstream takes an int64 and applies its own default. Absent ⇒ 0 (the
// downstream default); present but unparseable ⇒ a named 400 without echoing
// raw caller input.
func QueryLimit64(q url.Values, key string) (int64, error) {
	return ParseLimit64(key, q.Get(key))
}

// The sentence Render's lists answer a zero limit with, where they refuse one
// (read live 2026-12-23, w6/361): its log reads say ZeroLimitSentence, its
// sandbox lists SandboxZeroLimitSentence.
const (
	ZeroLimitSentence        = "limit must be greater than 0"
	SandboxZeroLimitSentence = "invalid limit: must be at least 1"
)

// LimitRangeSentence is Render's refusal of a limit outside [1, max], or ""
// for one inside it (read live 2026-12-23, w6/361): `invalid limit: negative`
// below zero, zero for zero, and `invalid limit: too large` past max.
func LimitRangeSentence(n, max int64, zero string) string {
	switch {
	case n < 0:
		return "invalid limit: negative"
	case n == 0:
		return zero
	case n > max:
		return "invalid limit: too large"
	}
	return ""
}

// CheckLimitRange validates an explicit limit against [1, max] and refuses one
// outside it in Render's sentences (LimitRangeSentence), so GraphQL and MCP
// answer what the REST gate answers for the same value.
func CheckLimitRange(n, max int64) error {
	if sentence := LimitRangeSentence(n, max, ZeroLimitSentence); sentence != "" {
		return fmt.Errorf("%w: %s", ErrBadRequest, sentence)
	}
	return nil
}

// ValidateOptionalPageLimit validates an explicit optional pagination limit
// against Render's [1, MaxPageLimit] contract. A nil pointer means omitted and
// returns (0, false, nil) so each surface keeps its own default (complete list
// or DefaultPageLimit). A non-nil pointer outside [1, MaxPageLimit] fails with
// ErrBadRequest in CheckLimitRange's sentences, as REST's gate answers.
func ValidateOptionalPageLimit(limit *int) (int, bool, error) {
	if limit == nil {
		return 0, false, nil
	}
	if err := CheckLimitRange(int64(*limit), MaxPageLimit); err != nil {
		return 0, true, err
	}
	return *limit, true, nil
}

// ZeroLimit is the page an explicit `limit` of zero stands for on one Render
// list. Render's lists do not agree on it (read live 2026-12-24 with the
// reference account's Render CLI login, w6/m1164): services and the audit
// logs answer a zero with `[]`, a service's events with its first 1000 rows,
// and the other lists that take one with every row, in the order their paged
// reads give them. Each list names its own, and the REST gate's table
// (renderZeroLimits, internal/api) records which. ZeroRefused is a list that
// refuses a zero in CheckLimitRange's sentence.
type ZeroLimit int

const (
	ZeroRefused ZeroLimit = -1
	ZeroEmpty   ZeroLimit = 0
	// ZeroFirstThousand is a service's events, Render's own cap, and every
	// history that grows with use (deploys, jobs, a build source's builds, a
	// blueprint's syncs, a webhook's deliveries), where Render answers every
	// row: bex never reads an unbounded history for one request (codex-security
	// round 6 #7), and the history stores let this page through
	// (store.clampHistoryLimit).
	ZeroFirstThousand ZeroLimit = 1000
	// ZeroEveryRow is every row of a list a workspace's quotas bound: a page no
	// store holds more rows than, and one that a cursor added to it cannot
	// overflow.
	ZeroEveryRow ZeroLimit = math.MaxInt32
)

// Taken reports whether the list takes a zero rather than refusing it.
func (z ZeroLimit) Taken() bool { return z != ZeroRefused }

// IsPage reports whether limit is z's page past the adapter, which only one
// that read an explicit zero hands a verb or a store. ZeroEmpty's page, none,
// is never one: below the adapter a zero is also how "absent" arrives.
func (z ZeroLimit) IsPage(limit int) bool { return z > 0 && limit == int(z) }

// IsZeroLimit reports whether raw is a `limit` that reads as zero, as
// Render's list parser reads one (a base-10 integer): `0`, `-0`, `+0`, `00`.
func IsZeroLimit(raw string) bool {
	n, err := strconv.ParseInt(raw, 10, 64)
	return err == nil && n == 0
}

// PageParams is core.PageParams for a list that takes a zero: a first
// `limit` that reads as zero is z's page.
func (z ZeroLimit) PageParams(q url.Values) (after string, limit int) {
	if z.Taken() && IsZeroLimit(q.Get("limit")) {
		return q.Get("cursor"), int(z)
	}
	return PageParams(q)
}

// OptionalPageLimit is ValidateOptionalPageLimit for a typed adapter (a
// GraphQL argument, an MCP field) of a list that takes a zero: an explicit
// zero is z's page, and every other value is judged as before.
func (z ZeroLimit) OptionalPageLimit(limit *int) (int, bool, error) {
	if z.Taken() && limit != nil && *limit == 0 {
		return int(z), true, nil
	}
	return ValidateOptionalPageLimit(limit)
}

// PageLimitOrDefault is OptionalPageLimit with an omitted limit read as
// DefaultPageLimit.
func (z ZeroLimit) PageLimitOrDefault(limit *int) (int, error) {
	n, set, err := z.OptionalPageLimit(limit)
	if err != nil || set {
		return n, err
	}
	return DefaultPageLimit, nil
}

// QueryPageLimit is the `limit` query param of a list whose handler judges
// it as well as the REST gate: absent or blank is DefaultPageLimit, a zero
// z's page, and any other value that does not parse, or lies outside
// [1, MaxPageLimit], a 400 in ParseLimit64's and CheckLimitRange's sentences.
func (z ZeroLimit) QueryPageLimit(q url.Values) (int, error) {
	raw := q.Get("limit")
	if raw == "" {
		return DefaultPageLimit, nil
	}
	n, err := ParseLimit64("limit", raw)
	if err != nil {
		return 0, err
	}
	limit := int(n)
	return z.PageLimitOrDefault(&limit)
}

// CheckPageLimit is a verb's own judgment of the page an adapter hands it:
// 0 (absent), z's page, or one inside [1, MaxPageLimit] (CheckLimitRange).
func (z ZeroLimit) CheckPageLimit(limit int) error {
	if limit == 0 || z.IsPage(limit) {
		return nil
	}
	return CheckLimitRange(int64(limit), MaxPageLimit)
}

// PageLimit is core.PageLimit for a verb or store a list that takes a zero
// pages through: z's page passes as it is (IsPage).
func (z ZeroLimit) PageLimit(limit int) int {
	if z.IsPage(limit) {
		return limit
	}
	return PageLimit(limit)
}

// PageLimitOrAbsent is core.PageLimitOrAbsent letting z's page through, as
// PageLimit does.
func (z ZeroLimit) PageLimitOrAbsent(limit int) int {
	if z.IsPage(limit) {
		return limit
	}
	return PageLimitOrAbsent(limit)
}

// QueryLimitRange64 parses an optional `limit` query param and, when present,
// enforces 1 <= limit <= max. A parameter sent empty (`?limit=`) is absent, as
// on every Render list and log read (read live 2026-12-23, w6/361), and keeps
// the downstream default.
func QueryLimitRange64(q url.Values, key string, max int64) (int64, error) {
	return ParseLimitRange64(key, q.Get(key), max)
}
