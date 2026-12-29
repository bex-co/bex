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

package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/getkin/kin-openapi/routers"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// renderForeignCursor is how a Render list answers a cursor another list
// issued: one that opens (core.OpenListCursor) to another family.
type renderForeignCursor int

const (
	// foreignEmpty is 200 `[]`.
	foreignEmpty renderForeignCursor = iota
	// foreignNotFound is 404 `not found`.
	foreignNotFound
	// foreignNamed is 404 `not found: <noun>: <the id the cursor carries>`.
	foreignNamed
	// foreignInvalid is 400 `invalid cursor`, without the value.
	foreignInvalid
	// foreignRefused is the list's refusal of a cursor no list issued, the
	// sandbox group family's `invalid cursor "<v>"` with invalid_cursor.
	foreignRefused
)

// renderCursor is one Render list's cursor rule.
type renderCursor struct {
	// family is what the list's cursors carry (core.CursorFamily); zero for a
	// list bex does not serve.
	family core.CursorFamily
	// foreign is the answer to a cursor another family's list issued.
	foreign renderForeignCursor
	// noun names the row in a foreignNamed 404.
	noun string
	// read is Render's live answer this row records.
	read string
}

// renderCursors is every pinned operation that declares `cursor`, with the
// family its cursors carry and Render's answer to another list's cursor (read
// live 2026-12-24 with the reference account's Render CLI login, w6/m1165).
// Render refuses a cursor no list issued with `invalid cursor: "<v>"` on every
// one of them but the sandbox group family (sandbox.InvalidCursorError), and
// answers another list's cursor list by list: an owner row's cursor was sent
// to each list, and a service row's cursor to /owners.
//
// The gate (judgeRenderCursor) wraps every row a served list answers in the
// envelope core.IssueListCursor writes, and opens it on the way back in, so
// a handler still pages on its own cursor (an id, a key, a domain name or a
// keyset). A cursor that does not open is refused after an undeclared
// parameter and a time filter that does not parse (before them on
// renderParentFirstLists), and before an enum, ownerId, limit and the parent's
// lookup, as Render orders them. One that opens to another family is answered
// here: a refusal at once, and a 404 or `[]` once the handler has answered the
// first page, so a missing parent or a refused filter still answers first.
//
// Render's 500 for an owner's audit logs and workflow versions is not copied:
// they answer `[]`, the answer of the histories beside them. A list the read
// could not reach (no row, or a plan that refuses it) takes the answer of the
// list nearest it, named in its row. TestEveryPinnedListHasACursorRule fails
// on a re-pin that adds a list until it has a row.
var renderCursors = map[string]renderCursor{
	// 404 `not found`.
	"list-services":                 {family: 1, foreign: foreignNotFound, read: "an owner's cursor: 404 not found"},
	"list-deploys":                  {family: 2, foreign: foreignNotFound, read: "an owner's cursor: 404 not found; another web service's deploy cursor: 200, a page of 20 from its position"},
	"get-env-vars-for-service":      {family: 3, foreign: foreignNotFound, read: "an owner's cursor: 404 not found"},
	"list-secret-files-for-service": {family: 4, foreign: foreignNotFound, read: "an owner's cursor: 404 not found"},
	"list-registry-credentials":     {family: 21, foreign: foreignNotFound, read: "an owner's cursor: 404 not found"},
	"list-build-sources":            {family: 25, foreign: foreignNotFound, read: "an owner's cursor: 404 not found"},
	"list-builds-in-build-source": {family: 26, foreign: foreignNotFound,
		read: "not read: no build source to read; a service's deploys' answer, the history it is"},
	"get-env-vars-for-build-source": {family: 27, foreign: foreignNotFound,
		read: "not read: no build source to read; a service's env vars' answer"},
	"list-secret-files-for-build-source": {family: 28, foreign: foreignNotFound,
		read: "not read: no build source to read; a service's secret files' answer"},

	// 404 naming the id the cursor carries.
	"list-env-groups":     {family: 15, foreign: foreignNamed, noun: "env group", read: "an owner's cursor: 404 not found: env group: <id>"},
	"list-owners":         {family: 16, foreign: foreignNamed, noun: "owner not found", read: "a service's cursor: 404 not found: owner not found: <id>"},
	"list-custom-domains": {family: 8, foreign: foreignNamed, noun: "custom domain", read: "an owner's cursor: 404 not found: custom domain: <id>"},
	"list-job":            {family: 9, foreign: foreignNamed, noun: "job", read: "an owner's cursor: 404 not found: job: <id>"},

	// 200 `[]`.
	"list-events":                 {family: 5, foreign: foreignEmpty, read: "an owner's cursor: 200 []; another web service's event cursor: 200, a page of 20 from its position"},
	"list-resource-log-streams":   {family: 10, foreign: foreignEmpty, read: "an owner's cursor: 200 []"},
	"list-key-value":              {family: 11, foreign: foreignEmpty, read: "an owner's cursor: 200 []"},
	"list-redis":                  {family: 11, foreign: foreignEmpty, read: "an owner's cursor: 200 []; the rows of list-key-value"},
	"list-postgres":               {family: 12, foreign: foreignEmpty, read: "an owner's cursor: 200 []"},
	"list-projects":               {family: 13, foreign: foreignEmpty, read: "an owner's cursor: 200 []"},
	"list-blueprints":             {family: 18, foreign: foreignEmpty, read: "an owner's cursor: 200 []"},
	"list-disks":                  {family: 20, foreign: foreignEmpty, read: "an owner's cursor: 200 []"},
	"list-webhooks":               {family: 22, foreign: foreignEmpty, read: "an owner's cursor: 200 []"},
	"list-notification-overrides": {family: 24, foreign: foreignEmpty, read: "an owner's cursor: 200 []"},
	"listWorkflows":               {family: 29, foreign: foreignEmpty, read: "an owner's cursor: 200 []"},
	"list-environments": {family: 14, foreign: foreignEmpty,
		read: "not read: the project's one environment held no cursor to send; projects' answer"},
	"list-blueprint-syncs": {family: 19, foreign: foreignEmpty,
		read: "not read: no blueprint; blueprints' answer"},
	"list-webhook-events": {family: 23, foreign: foreignEmpty,
		read: "not read: no webhook; webhooks' answer"},
	// Render's 500, not copied: the histories' `[]`.
	"list-owner-audit-logs": {family: 17, foreign: foreignEmpty, read: "an owner's cursor: 500 internal server error"},
	"list-organization-audit-logs": {family: 17, foreign: foreignEmpty,
		read: "not read: the reference plan answers `audit logs not available for this plan`; the owner list's rule"},

	// 400 `invalid cursor`, without the value.
	"list-headers": {family: 6, foreign: foreignInvalid, read: "an owner's cursor: 400 invalid cursor"},
	"list-routes":  {family: 7, foreign: foreignInvalid, read: "an owner's cursor: 400 invalid cursor"},

	// The sandbox family: `invalid cursor: "<v>"` without a code, and another
	// list's cursor `invalid cursor`; the group list and a group's builds and
	// snapshots `invalid cursor "<v>"` with invalid_cursor for every cursor
	// they did not issue.
	"list-sandboxes": {family: 31, foreign: foreignInvalid, read: "zzz: 400 invalid cursor: \"zzz\"; an owner's cursor: 400 invalid cursor"},
	"list-sandbox-executions": {family: 33, foreign: foreignInvalid,
		read: "zzz, asked of a missing sandbox: 400 invalid cursor: \"zzz\"; another list's cursor: /sandboxes' answer"},
	"list-sandbox-groups":    {family: 32, foreign: foreignRefused, read: "zzz, !!x, an owner's cursor and a bare group id: 400 invalid cursor \"<v>\", invalid_cursor"},
	"list-sandbox-builds":    {family: 34, foreign: foreignRefused, read: "zzz, !!x, an owner's cursor and a bare group id: 400 invalid cursor \"<v>\", invalid_cursor"},
	"list-sandbox-snapshots": {family: 35, foreign: foreignRefused, read: "zzz, !!x, an owner's cursor and a bare group id: 400 invalid cursor \"<v>\", invalid_cursor"},

	// Render lists bex does not serve (renderOperationOmissions), recorded so a
	// later serving starts from the read.
	"listWorkflowVersions": {foreign: foreignEmpty, read: "zzz: 400 invalid cursor: \"zzz\"; an owner's cursor: 500 internal server error, whose `[]` the histories give"},
	"listTasks":            {foreign: foreignEmpty, read: "zzz: 400 invalid cursor: \"zzz\"; an owner's cursor: 200 []"},
	"listTaskRuns":         {foreign: foreignEmpty, read: "zzz: 400 invalid cursor: \"zzz\"; an owner's cursor: 200 []"},
	"listFlows":            {foreign: foreignEmpty, read: "zzz: 400 invalid cursor: \"zzz\"; another list's cursor not read"},
	"listFlowRuns":         {foreign: foreignEmpty, read: "zzz: 400 invalid cursor: \"zzz\"; another list's cursor not read"},
	"listFlowRunSteps":     {foreign: foreignEmpty, read: "not read: Render judges the flow run id first (`invalid flow run ID`)"},
}

// refusal is the list's refusal of a cursor it did not issue.
func (c renderCursor) refusal(cursor string) error {
	if c.foreign == foreignRefused {
		return sandbox.InvalidCursorError(cursor)
	}
	return core.InvalidCursorError(cursor)
}

// foreignCursorRefused is the 400 `invalid cursor` a list whose answer to
// another list's cursor is foreignInvalid gives, without the value.
var foreignCursorRefused = core.BadRequestSentence("invalid cursor")

// foreignAnswer writes the list's answer to another family's cursor, which
// carried inner, in place of the first page its handler answered: a 404 or
// `[]` (the refusals were judged before the handler ran).
func (c renderCursor) foreignAnswer(w http.ResponseWriter, inner string) {
	switch {
	case c.foreign == foreignNotFound, c.foreign == foreignNamed && !core.IDCharacters.MatchString(inner):
		core.WriteErrStatus(w, http.StatusNotFound, "not found")
	case c.foreign == foreignNamed:
		core.WriteErrStatus(w, http.StatusNotFound, "not found: "+c.noun+": "+inner)
	default:
		core.WriteJSON(w, http.StatusOK, []any{})
	}
}

// judgedCursor is what judgeRenderCursor made of a request's cursor.
type judgedCursor struct {
	rule renderCursor
	// refusal is the answer to a cursor the list did not issue, written once
	// an undeclared parameter and a time filter have had their turn.
	refusal error
	// foreignInner is the cursor another family's envelope carried, answered
	// in place of the first page once the handler has answered.
	foreignInner string
}

// listed reports whether the list issues cursors the gate wraps.
func (j judgedCursor) listed() bool { return j.rule.family != 0 }

// judgeRenderCursor opens the cursor sent to the list operationID names and
// leaves the list's own cursor in its place, on the request the handler reads
// and on the validation clone. A blank first cursor is absent, and only the
// first one counts, as on Render.
func judgeRenderCursor(operationID string, r, validationRequest *http.Request) (*http.Request, judgedCursor) {
	judged := judgedCursor{rule: renderCursors[operationID]}
	values := r.URL.Query()["cursor"]
	if !judged.listed() || len(values) == 0 {
		return r, judged
	}
	if values[0] != "" {
		family, inner, opened := core.OpenListCursor(values[0])
		switch {
		case !opened:
			judged.refusal = judged.rule.refusal(values[0])
		case family == judged.rule.family:
			return withQueryValue(r, validationRequest, "cursor", inner), judged
		case judged.rule.foreign == foreignRefused:
			judged.refusal = judged.rule.refusal(values[0])
		case judged.rule.foreign == foreignInvalid:
			judged.refusal = foreignCursorRefused
		default:
			judged.foreignInner = inner
		}
	}
	return withoutQuery(r, validationRequest, []string{"cursor"}), judged
}

// withQueryValue leaves value as the only value of the query parameter name,
// on the request the handler reads and on the validation clone.
func withQueryValue(r, validationRequest *http.Request, name, value string) *http.Request {
	query := url.QueryEscape(name) + "=" + url.QueryEscape(value)
	if others := withoutQueryNames(r.URL.RawQuery, []string{name}); others != "" {
		query = others + "&" + query
	}
	return withRawQuery(r, validationRequest, query)
}

// renderTimeFilterNames are the date-time query parameters the operation
// declares: a list's time filters.
func renderTimeFilterNames(route *routers.Route) []string {
	var names []string
	for _, p := range route.Operation.Parameters {
		if p.Value != nil && p.Value.In == "query" && p.Value.Schema != nil && p.Value.Schema.Value != nil &&
			p.Value.Schema.Value.Format == "date-time" {
			names = append(names, p.Value.Name)
		}
	}
	return names
}

// renderUnparsedTimes names, in the order rawQuery names them, the time
// filters (renderTimeFilterNames) whose value Render's schema decoder reads,
// the last comma piece of the last one (core.LastListedPiece), is not an RFC
// 3339 time.
func renderUnparsedTimes(route *routers.Route, rawQuery string) []string {
	query, _ := url.ParseQuery(rawQuery)
	return slices.DeleteFunc(core.NamesInQueryOrder(rawQuery, renderTimeFilterNames(route)), func(name string) bool {
		_, err := time.Parse(time.RFC3339, core.LastListedPiece(query[name]))
		return err == nil
	})
}

// cursorResponse holds a list's answer so the gate can wrap the cursors it
// carries, or answer another family's cursor or a refused query in its place.
type cursorResponse struct {
	w      http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (c *cursorResponse) Header() http.Header { return c.w.Header() }

// Unwrap lets a refusal the handler writes find the writers around the gate
// (core.FilterErrorCodes).
func (c *cursorResponse) Unwrap() http.ResponseWriter { return c.w }

func (c *cursorResponse) WriteHeader(status int) {
	if c.status == 0 {
		c.status = status
	}
}

func (c *cursorResponse) Write(b []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	return c.body.Write(b)
}

// holdResponse is what next answers r, held before it reaches w.
func holdResponse(next http.Handler, w http.ResponseWriter, r *http.Request) *cursorResponse {
	held := &cursorResponse{w: w}
	next.ServeHTTP(held, r)
	if held.status == 0 {
		held.status = http.StatusOK
	}
	return held
}

// serveListCursors runs the list's handler and answers what it answered, with
// every row's cursor issued in the family's envelope; a first page answered
// for another family's cursor is replaced by the list's answer to it.
func (j judgedCursor) serveListCursors(next http.Handler, w http.ResponseWriter, r *http.Request) {
	held := holdResponse(next, w, r)
	body := held.body.Bytes()
	if held.status == http.StatusOK {
		w.Header().Del("Content-Length")
		if j.foreignInner != "" {
			j.rule.foreignAnswer(w, j.foreignInner)
			return
		}
		if issued, ok := issueRowCursors(body, j.rule.family); ok {
			body = issued
		}
	}
	w.WriteHeader(held.status)
	_, _ = w.Write(body)
}

// answerRefusedQuery is a renderParentFirstLists list's answer to a query it
// refuses, once its handler has looked up the parent, of that kind: the refusal
// in place of the page, and otherwise what the handler answered. A parent the
// caller may not see answers the 404 of one that exists nowhere, so that a
// refused query does not tell them apart (ADR072 § Named exemptions).
func answerRefusedQuery(next http.Handler, w http.ResponseWriter, r *http.Request, parent string, refusal error) {
	held := holdResponse(next, w, r)
	switch held.status {
	case http.StatusForbidden, http.StatusNotFound:
		refusal = core.NotFound(parent)
	case http.StatusOK:
	default:
		w.WriteHeader(held.status)
		_, _ = w.Write(held.body.Bytes())
		return
	}
	w.Header().Del("Content-Length")
	core.WriteErr(w, refusal)
}

// issueRowCursors rewrites the top-level `cursor` string of every object in a
// JSON array to its envelope, leaving every other byte as the handler wrote
// it, in one pass. ok is false for a body that is not such an array.
func issueRowCursors(body []byte, family core.CursorFamily) ([]byte, bool) {
	dec := json.NewDecoder(bytes.NewReader(body))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil, false
	}
	var out bytes.Buffer
	var skip json.RawMessage
	last := 0
	for dec.More() {
		if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
			return nil, false
		}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return nil, false
			}
			if key != "cursor" {
				if dec.Decode(&skip) != nil {
					return nil, false
				}
				continue
			}
			afterKey := int(dec.InputOffset())
			tok, err := dec.Token()
			inner, isString := tok.(string)
			if err != nil || !isString {
				return nil, false
			}
			end := int(dec.InputOffset())
			if inner == "" {
				continue
			}
			if out.Len() == 0 {
				out.Grow(len(body) + len(body)/2)
			}
			// The quoted value starts after the colon and any spaces.
			at := afterKey + bytes.IndexByte(body[afterKey:end], '"')
			out.Write(body[last:at])
			out.WriteByte('"')
			out.WriteString(core.IssueListCursor(family, inner))
			out.WriteByte('"')
			last = end
		}
		if _, err := dec.Token(); err != nil {
			return nil, false
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false
	}
	if last == 0 {
		return body, true
	}
	out.Write(body[last:])
	return out.Bytes(), true
}
