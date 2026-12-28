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
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// pinnedCursorLists is every operation of the pinned document that declares
// a `cursor` query parameter.
func pinnedCursorLists(t *testing.T) map[string]bool {
	t.Helper()
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, item := range contract.document.Paths.Map() {
		for _, op := range item.Operations() {
			for _, p := range op.Parameters {
				if p.Value != nil && p.Value.In == "query" && p.Value.Name == "cursor" {
					out[op.OperationID] = true
				}
			}
		}
	}
	return out
}

// TestEveryPinnedListHasACursorRule is w6/m1165/t001's table check: every
// pinned list that declares `cursor` has a row with Render's read, every one
// bex serves issues a family of its own, and only the lists that read the
// same rows share one.
func TestEveryPinnedListHasACursorRule(t *testing.T) {
	declared := pinnedCursorLists(t)
	if len(declared) < 42 {
		t.Fatalf("the pinned document declares cursor on %d lists, want at least the 42 of 2026-12-24", len(declared))
	}
	for op := range declared {
		if _, ok := renderCursors[op]; !ok {
			t.Errorf("%s declares cursor and has no row in renderCursors", op)
		}
	}
	shares := map[string]string{"list-redis": "list-key-value", "list-organization-audit-logs": "list-owner-audit-logs"}
	owner := map[core.CursorFamily]string{}
	for _, op := range slices.Sorted(maps.Keys(renderCursors)) {
		rule := renderCursors[op]
		if !declared[op] {
			t.Errorf("renderCursors[%s]: the pinned document declares no cursor on it", op)
		}
		if rule.read == "" {
			t.Errorf("renderCursors[%s] records no read", op)
		}
		if (rule.foreign == foreignNamed) != (rule.noun != "") {
			t.Errorf("renderCursors[%s]: a noun is for a named 404 and only for it", op)
		}
		if rule.family == 0 {
			continue
		}
		if first, taken := owner[rule.family]; taken && shares[op] != first && shares[first] != op {
			t.Errorf("renderCursors[%s] shares family %d with %s, which reads other rows", op, rule.family, first)
		}
		owner[rule.family] = op
	}
	for op := range servedListHandlers {
		if declared[op] && renderCursors[op].family == 0 {
			t.Errorf("%s is served and issues no cursor family", op)
		}
	}
	if renderCursors["listWorkflows"].family == 0 {
		t.Error("listWorkflows is served (its [] stub) and issues no cursor family")
	}
}

// cursorRefusal is the sentence and code a list refuses a cursor it did not
// issue with.
func cursorRefusal(op, cursor string) (message, code string) {
	err := renderCursors[op].refusal(cursor)
	var coded *core.CodedError
	if errors.As(err, &coded) {
		return coded.Error(), coded.Code
	}
	return err.Error(), ""
}

// restReply is one REST read's status, message, code and rows.
type restReply struct {
	status        int
	message, code string
	body          string
}

func (e *censusEnv) restRaw(path, rawQuery string) restReply {
	e.t.Helper()
	target := "/v1/" + path
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	rec := do(e.t, e.handlerFor(path), http.MethodGet, target, testToken, "")
	out := restReply{status: rec.Code, body: rec.Body.String()}
	if rec.Code >= 400 {
		var body struct{ Message, Code string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		out.message, out.code = body.Message, body.Code
	}
	return out
}

// restQuery is the twin's fixed query plus pairs, each name's values in
// the order given.
func restQuery(tw listTwin, pairs ...string) url.Values {
	q := url.Values{}
	for k, v := range tw.restFixed {
		q.Set(k, v)
	}
	for i := 0; i < len(pairs); i += 2 {
		q.Add(pairs[i], pairs[i+1])
	}
	return q
}

// changedCursor is cursor with the character at i replaced.
func changedCursor(cursor string, i int) string {
	b := []byte(cursor)
	if b[i] == '0' {
		b[i] = '1'
	} else {
		b[i] = '0'
	}
	return string(b)
}

// TestRESTListsRefuseACursorNoListIssued is w6/m1165's malformed cursor
// through the composed server: every served list refuses junk, the bare
// cursor its handler pages on (an id, an env var's key, a domain name), and
// a cursor it issued with one character changed or cut short, in Render's
// sentence: `invalid cursor: "<v>"`, the value repeated only when made of an
// id's characters, and the sandbox group family's `invalid cursor "<v>"` with
// invalid_cursor. A blank first cursor is absent and only the first counts.
func TestRESTListsRefuseACursorNoListIssued(t *testing.T) {
	env := newCensusEnv(t)
	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		rule, ok := renderCursors[op]
		if !ok {
			continue
		}
		t.Run(op, func(t *testing.T) {
			env.t = t
			tw := env.twin(op)
			all := env.restRows(tw.rest, url.Values{"limit": {"100"}})
			if all.status == http.StatusOK && len(tw.restFixed) > 0 {
				all = env.restRows(tw.rest, restQuery(tw, "limit", "100"))
			}
			issued := core.IssueListCursor(rule.family, "srv-d0000000000000000000")
			// A bare id, an env var's key and a domain name, which bex's
			// handlers page on, and the bare cursor of each row.
			bare := []string{"srv-d0000000000000000000", "PORT", "app.example.com"}
			for i, cursor := range all.cursors {
				if cursor == "" {
					// Render's registry credentials and log streams carry none.
					bare = append(bare, all.ids[i])
					continue
				}
				family, inner, opened := core.OpenListCursor(cursor)
				if !opened || family != rule.family {
					t.Fatalf("row cursor %q does not open to family %d", cursor, rule.family)
				}
				issued = cursor
				bare = append(bare, inner)
			}
			cases := append([]string{"zzz", "!!not-a-cursor", "YWJj", strings.Repeat("a", 300),
				changedCursor(issued, 0), changedCursor(issued, len(issued)/2), changedCursor(issued, len(issued)-1),
				issued[:len(issued)-1], issued[:len(issued)-2], strings.ToUpper(issued)}, bare...)
			for _, cursor := range cases {
				got := env.restRaw(tw.rest, restQuery(tw, "cursor", cursor).Encode())
				message, code := cursorRefusal(op, cursor)
				if got.status != http.StatusBadRequest || got.message != message || got.code != code {
					t.Errorf("cursor=%q = %d %q %q, want 400 %q %q", cursor, got.status, got.message, got.code, message, code)
				}
			}
			// Blank, then repeated: only the first counts.
			first := env.restRaw(tw.rest, restQuery(tw).Encode())
			if got := env.restRaw(tw.rest, restQuery(tw, "cursor", "").Encode()); got.status != first.status || got.body != first.body {
				t.Errorf("cursor= = %d %s, want the first page %d %s", got.status, got.body, first.status, first.body)
			}
			if got := env.restRaw(tw.rest, restQuery(tw, "cursor", "", "cursor", "zzz").Encode()); got.status != first.status || got.body != first.body {
				t.Errorf("cursor=&cursor=zzz = %d %s, want the first page", got.status, got.body)
			}
			message, _ := cursorRefusal(op, "zzz")
			if got := env.restRaw(tw.rest, restQuery(tw, "cursor", "zzz", "cursor", "").Encode()); got.status != http.StatusBadRequest || got.message != message {
				t.Errorf("cursor=zzz&cursor= = %d %s, want 400 %q", got.status, got.body, message)
			}
			// The cursor comes before the limit, whatever the limit says.
			for _, limit := range []string{"0", "101", "abc", "-1"} {
				cursor := restQuery(tw, "cursor", "zzz").Encode()
				for _, q := range []string{cursor + "&limit=" + limit, "limit=" + limit + "&" + cursor} {
					if got := env.restRaw(tw.rest, q); got.status != http.StatusBadRequest || got.message != message {
						t.Errorf("%s = %d %s, want the cursor's 400 %q", q, got.status, got.body, message)
					}
				}
			}
		})
	}
	env.t = t
	// The workflows stub, which issues no row, refuses the same.
	if got := env.restRaw("workflows", "cursor=zzz"); got.status != http.StatusBadRequest || got.message != `invalid cursor: "zzz"` {
		t.Errorf("GET /v1/workflows?cursor=zzz = %d %s", got.status, got.body)
	}
}

// TestRESTListsJudgeTheCursorInRendersOrder is the read's order through the
// composed server: an undeclared parameter (but on renderParentFirstLists,
// w6/457) and a time filter that does not parse answer before a cursor no list
// issued; an enum filter, ownerId, limit and the parent's lookup answer after
// it. The sandbox lists judge their
// status, list-sandboxes its sandboxGroupId and the group lists a malformed
// group id in their path before it too (w6/378), and list-services its
// region (w6/385), env and suspended (w6/401).
func TestRESTListsJudgeTheCursorInRendersOrder(t *testing.T) {
	env := newCensusEnv(t)
	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		if _, ok := renderCursors[op]; !ok {
			continue
		}
		t.Run(op, func(t *testing.T) {
			env.t = t
			tw := env.twin(op)
			message, code := cursorRefusal(op, "zzz")
			refusesCursor := func(path string, q url.Values) {
				t.Helper()
				if got := env.restRaw(path, q.Encode()); got.status != http.StatusBadRequest || got.message != message || got.code != code {
					t.Errorf("GET %s?%s = %d %s, want the cursor's 400 %q", path, q.Encode(), got.status, got.body, message)
				}
			}
			answersFirst := func(q, without url.Values) {
				t.Helper()
				want := env.restRaw(tw.rest, without.Encode())
				if got := env.restRaw(tw.rest, q.Encode()); got.status != want.status || got.message != want.message {
					t.Errorf("GET %s?%s = %d %s, want %d %s as without the cursor", tw.rest, q.Encode(), got.status, got.body, want.status, want.body)
				} else if want.message == message {
					t.Errorf("GET %s?%s answers the cursor's refusal without one", tw.rest, without.Encode())
				}
			}
			if renderParentFirstLists[op] != "" {
				refusesCursor(tw.rest, restQuery(tw, "cursor", "zzz", "bogus", "1"))
			} else if answer := env.restRaw(tw.rest, restQuery(tw, "bogus", "1").Encode()); answer.status == http.StatusBadRequest {
				answersFirst(restQuery(tw, "cursor", "zzz", "bogus", "1"), restQuery(tw, "bogus", "1"))
			}
			ownerFirst := renderSandboxListOwners[op]
			for name, enum := range restFilterParams(t, op) {
				switch {
				case strings.HasSuffix(name, "Before"), strings.HasSuffix(name, "After"), strings.HasSuffix(name, "Time"):
					answersFirst(restQuery(tw, "cursor", "zzz", name, "yesterday"), restQuery(tw, name, "yesterday"))
				case name == "status" && renderSandboxStatusChecks[op] != nil:
					answersFirst(restQuery(tw, "cursor", "zzz", name, "not_a_value"), restQuery(tw, name, "not_a_value"))
				case op == "list-routes" && name == "type", op == "list-registry-credentials" && name == "type":
					// Neither list refuses a type (w6/m1173).
					refusesCursor(tw.rest, restQuery(tw, "cursor", "zzz", name, "not_a_value"))
				case name == "sandboxGroupId", op == "list-services" && (name == "region" || name == "env" || name == "suspended"),
					op == "list-custom-domains" && enum, op == "list-build-sources" && name == "includePreviews",
					op == "list-events" && name == "type":
					// list-events refuses a type first of all (w6/422).
					answersFirst(restQuery(tw, "cursor", "zzz", name, "bogus"), restQuery(tw, name, "bogus"))
				case enum:
					refusesCursor(tw.rest, restQuery(tw, "cursor", "zzz", name, "not_a_value"))
				case name == "ownerId" && !ownerFirst:
					refusesCursor(tw.rest, restQuery(tw, "cursor", "zzz", name, "tea-bogus"))
				}
			}
			// A missing parent is looked up after the cursor; a malformed
			// sandbox group id is refused before it.
			for placeholder, id := range env.fixture {
				if !strings.Contains(tw.rest, id) || placeholder == "" {
					continue
				}
				if !strings.HasPrefix(id, "sbg-") {
					refusesCursor(strings.Replace(tw.rest, id, "missing-parent", 1), restQuery(tw, "cursor", "zzz"))
					continue
				}
				refusesCursor(strings.Replace(tw.rest, id, "sbg-00000000000000000000", 1), restQuery(tw, "cursor", "zzz"))
				malformed := strings.Replace(tw.rest, id, "missing-parent", 1)
				if got := env.restRaw(malformed, restQuery(tw, "cursor", "zzz").Encode()); got.status != http.StatusBadRequest || got.message != "invalid sandbox group ID" {
					t.Errorf("GET %s?cursor=zzz = %d %s, want the group id's 400", malformed, got.status, got.body)
				}
			}
			if strings.HasPrefix(tw.rest, "services/web/") {
				refusesCursor(strings.Replace(tw.rest, "services/web/", "services/srv-missing/", 1), restQuery(tw, "cursor", "zzz"))
			}
		})
	}
}

// TestRESTListsAnswerAnotherListsCursorAsRendersDo is w6/m1165/t002 through
// the composed server: a cursor bex issued for one list and sent to another
// answers that list's recorded answer (renderCursors): an owner's cursor
// everywhere, a service's on /owners, as Render's read sent them. A refused
// filter and a missing parent still answer first.
func TestRESTListsAnswerAnotherListsCursorAsRendersDo(t *testing.T) {
	env := newCensusEnv(t)
	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		rule, ok := renderCursors[op]
		if !ok {
			continue
		}
		t.Run(op, func(t *testing.T) {
			env.t = t
			tw := env.twin(op)
			inner, family := "tea-a", renderCursors["list-owners"].family
			if op == "list-owners" {
				inner, family = "srv-d0000000000000000000", renderCursors["list-services"].family
			}
			foreign := core.IssueListCursor(family, inner)
			first := env.restRaw(tw.rest, restQuery(tw).Encode())
			got := env.restRaw(tw.rest, restQuery(tw, "cursor", foreign).Encode())
			var status int
			var message, code string
			switch rule.foreign {
			case foreignInvalid:
				status, message = http.StatusBadRequest, "invalid cursor"
			case foreignRefused:
				status, code = http.StatusBadRequest, "invalid_cursor"
				message, _ = cursorRefusal(op, foreign)
			case foreignNotFound:
				status, message = http.StatusNotFound, "not found"
			case foreignNamed:
				status, message = http.StatusNotFound, "not found: "+rule.noun+": "+inner
			case foreignEmpty:
				status = http.StatusOK
			}
			if first.status != http.StatusOK && status != http.StatusBadRequest {
				// The census server cannot read the list (no audit store): the
				// handler's answer stands.
				status, message, code = first.status, first.message, first.code
			}
			if got.status != status || got.message != message || got.code != code {
				t.Fatalf("another list's cursor = %d %q %q (%s), want %d %q %q", got.status, got.message, got.code, got.body, status, message, code)
			}
			if status == http.StatusOK && strings.TrimSpace(got.body) != "[]" {
				t.Errorf("another list's cursor = %s, want []", got.body)
			}
			if status == http.StatusBadRequest {
				return
			}
			// A missing parent answers first.
			if strings.HasPrefix(tw.rest, "services/web/") {
				missing := strings.Replace(tw.rest, "services/web/", "services/srv-missing/", 1)
				want := env.restRaw(missing, restQuery(tw).Encode())
				if got := env.restRaw(missing, restQuery(tw, "cursor", foreign).Encode()); got.status != want.status || got.message != want.message {
					t.Errorf("a missing service's list with another list's cursor = %d %s, want %d %s", got.status, got.body, want.status, want.body)
				}
			}
		})
	}
}

// censusUnpaged is the served lists whose census store does not page on the
// cursor the handler reads, each with where paging is pinned instead.
var censusUnpaged = map[string]string{
	"list-events":         "fakeEventStore records the keyset and returns every row: events_surface_test's cursor resumes at the last item's keyset",
	"list-webhook-events": "the census webhook store answers each page from its own rows: webhooks' TestDeliveryPagination",
	"list-blueprints":     "censusBlueprintStore lists one Blueprint under two workspaces, so its id repeats: apps' blueprint list tests",
}

// TestRESTListsPageToTheEndWithTheCursorsTheyIssue pages every served list
// one row at a time with the cursor each page's last row carries, and reaches
// every row a page of 100 lists, in its order.
func TestRESTListsPageToTheEndWithTheCursorsTheyIssue(t *testing.T) {
	env := newCensusEnv(t)
	paged := 0
	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		if _, ok := renderCursors[op]; !ok {
			continue
		}
		t.Run(op, func(t *testing.T) {
			env.t = t
			tw := env.twin(op)
			all := env.restRows(tw.rest, restQuery(tw, "limit", "100"))
			if all.status != http.StatusOK || len(all.ids) < 2 || slices.Contains(all.cursors, "") {
				t.Skipf("%d rows with cursors %v: nothing to page", len(all.ids), all.cursors)
			}
			var got []string
			cursor := ""
			for range len(all.ids) + 1 {
				q := []string{"limit", "1"}
				if cursor != "" {
					q = append(q, "cursor", cursor)
				}
				page := env.restRows(tw.rest, restQuery(tw, q...))
				if page.status != http.StatusOK {
					t.Fatalf("cursor=%s = %d %s", cursor, page.status, page.body)
				}
				if len(page.ids) == 0 {
					break
				}
				got = append(got, page.ids...)
				cursor = page.cursors[len(page.cursors)-1]
			}
			reason, unpaged := censusUnpaged[op]
			switch {
			case unpaged && slices.Equal(got, all.ids):
				t.Errorf("the census server pages it now (%s): remove it from censusUnpaged", reason)
			case unpaged:
			case !slices.Equal(got, all.ids):
				t.Errorf("paging one row at a time read %v, want %v", got, all.ids)
			default:
				paged++
			}
		})
	}
	if paged < 15 {
		t.Errorf("only %d lists were paged past their first row", paged)
	}
}

// TestServiceEventsPageFromAnotherServicesCursor is the read's other parent:
// a cursor another service's events issued pages this service's events from
// its position, since the keyset it carries is the position itself.
func TestServiceEventsPageFromAnotherServicesCursor(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	// Render's types only, as the census holds them: the fake does not page.
	fake.rows = slices.DeleteFunc(fake.rows, func(r store.ServiceEventRow) bool { return r.Verb == "secrets.SetEnvVar" })
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, _ := serverWith(t, base, Deps{EventStore: fake})
	position := at.Add(-90 * time.Second)
	other := issuedCursor("list-events", core.EncodeKeysetCursor(position, "aud-9:"))
	rec := do(t, h, http.MethodGet, "/v1/services/web/events?startTime=2026-07-01T00:00:00Z&cursor="+other, testToken, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("another service's event cursor = %d %s, want 200", rec.Code, rec.Body)
	}
	if fake.gotFil.AfterKey != "aud-9:" || !fake.gotFil.AfterAt.Equal(position) {
		t.Errorf("the read resumed at key=%q at=%s, want the other service's position", fake.gotFil.AfterKey, fake.gotFil.AfterAt)
	}
}

// innerCursor is the list's own cursor a REST cursor carries, or "" when the
// value is not one the gate issued.
func innerCursor(cursor string) string {
	_, inner, _ := core.OpenListCursor(cursor)
	return inner
}

// issuedCursor is the REST cursor the gate issues for a row op's handler
// pages on as inner.
func issuedCursor(op, inner string) string {
	return core.IssueListCursor(renderCursors[op].family, inner)
}

// TestIssueRowCursorsRewritesOnlyEachRowsOwnCursor pins the splice: only a
// row's top-level cursor becomes its envelope, every other byte stays as the
// handler wrote it, and a body that is not a list of rows passes untouched.
func TestIssueRowCursorsRewritesOnlyEachRowsOwnCursor(t *testing.T) {
	body := "[{\"service\":{\"id\":\"srv-1\",\"cursor\":\"nested\",\"name\":\"a\\u003cb\"},\"cursor\" : \"srv-1\"},\n {\"cursor\":\"\"}, {\"other\":1}]\n"
	got, ok := issueRowCursors([]byte(body), 1)
	want := "[{\"service\":{\"id\":\"srv-1\",\"cursor\":\"nested\",\"name\":\"a\\u003cb\"},\"cursor\" : \"" + core.IssueListCursor(1, "srv-1") + "\"},\n {\"cursor\":\"\"}, {\"other\":1}]\n"
	if !ok || string(got) != want {
		t.Fatalf("issueRowCursors =\n%s (%v), want\n%s", got, ok, want)
	}
	for _, untouched := range []string{`{"cursor":"srv-1"}`, `[1,2]`, `[{"cursor":5}]`, `[] []`, ``} {
		if _, ok := issueRowCursors([]byte(untouched), 1); ok {
			t.Errorf("issueRowCursors(%s) rewrote a body that is not a list of rows with string cursors", untouched)
		}
	}
	if got, ok := issueRowCursors([]byte("[]\n"), 1); !ok || string(got) != "[]\n" {
		t.Errorf("issueRowCursors([]) = %q %v", got, ok)
	}
}
