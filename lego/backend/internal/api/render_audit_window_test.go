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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/audit"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// windowedAuditStore lists the canned rows inside the window asked for,
// newest first, as the store's query does.
type windowedAuditStore struct{ fakeOrganizationAuditStore }

func (s windowedAuditStore) ListAuditEvents(ctx context.Context, key string, filter store.AuditFilter) ([]store.AuditRow, error) {
	rows, err := s.fakeOrganizationAuditStore.ListAuditEvents(ctx, key, filter)
	return slices.DeleteFunc(rows, func(r store.AuditRow) bool {
		return !filter.Since.IsZero() && r.At.Before(filter.Since) || !filter.Until.IsZero() && r.At.After(filter.Until)
	}), err
}

// auditWindowLists are Render's two audit log lists, each by a workspace or
// an organization whose log holds auditWindowRows and by one the caller is
// not in.
var auditWindowLists = []struct{ key, rest, nowhere, field, arg string }{
	{"tea-a", "/v1/owners/tea-a/audit-logs", "/v1/owners/tea-nowhere/audit-logs", "auditLogs", "ownerId"},
	{"org-a", "/v1/organizations/org-a/audit-logs", "/v1/organizations/org-nowhere/audit-logs", "organizationAuditLogs", "organizationId"},
}

// auditWindowNow is the instant the live reads below were taken at.
var auditWindowNow = time.Date(2026, 12, 28, 8, 34, 30, 0, time.UTC)

// auditWindowRows are the ages of each log's rows, newest first. The last two
// are older than any window Render's lists read back from now, one of them
// past the default retention and not swept yet. Every other row is an event
// only bex has.
var auditWindowRows = []struct {
	age  time.Duration
	verb string
}{
	{time.Hour, "apps.Create"},
	{2 * time.Hour, "members.ResendInvite"},
	{25 * time.Hour, "apps.Delete"},
	{40 * 24 * time.Hour, "members.ResendInvite"},
	{89 * 24 * time.Hour, "apps.Suspend"},
	{90*24*time.Hour + time.Hour, "members.ResendInvite"},
	{200 * 24 * time.Hour, "apps.Resume"},
}

// auditWindowServer is the composed server over those rows, for a workspace on
// plan, with its handler that validates no response: bex's own events are
// outside Render's enum by design.
func auditWindowServer(t *testing.T, plan string) (validated, plain http.Handler) {
	t.Helper()
	var rows []store.AuditRow
	for _, list := range auditWindowLists {
		for i, row := range auditWindowRows {
			rows = append(rows, store.AuditRow{ID: fmt.Sprintf("aud-%s-%d", list.key, i), WorkspaceID: list.key, Verb: row.verb,
				Resource: core.WorkspaceObject(list.key), Outcome: string(core.AuditAllowed), At: auditWindowNow.Add(-row.age)})
		}
	}
	st := windowedAuditStore{fakeOrganizationAuditStore{&fakeAuditStore{rows: rows}}}
	_, validated, plain = auditServerOver(t, plan, st, func() time.Time { return auditWindowNow })
	return validated, plain
}

// auditServerOver is the composed server over st at clock, for a workspace on
// plan, with its handler that validates no response and its audit service.
func auditServerOver(t *testing.T, plan string, st audit.AuditStore, clock func() time.Time) (svc *audit.Service, validated, plain http.Handler) {
	t.Helper()
	base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: nowhereChecker{}, Clock: clock,
		Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })}
	svc = &audit.Service{Base: base, Store: st}
	validated, srv := serverWith(t, base, Deps{Audit: svc})
	plain, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	return svc, validated, plain
}

// nowhereChecker refuses the workspace and the organization the caller is not
// in.
type nowhereChecker struct{}

func (nowhereChecker) Check(_ context.Context, _, _, object string) (bool, error) {
	return !strings.HasSuffix(object, "-nowhere"), nil
}

// auditREST is a list's refusal, or the indexes of the rows it lists.
func auditREST(t *testing.T, h http.Handler, target string) (status int, message string, rows []int) {
	t.Helper()
	rec := do(t, h, http.MethodGet, target, testToken, "")
	if rec.Code != http.StatusOK {
		var refusal struct{ Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &refusal)
		return rec.Code, refusal.Message, nil
	}
	var page []struct{ AuditLog struct{ ID string } }
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	for _, row := range page {
		rows = append(rows, auditRowIndex(t, row.AuditLog.ID))
	}
	return rec.Code, "", rows
}

func auditRowIndex(t *testing.T, id string) int {
	t.Helper()
	var index int
	if _, err := fmt.Sscanf(id[strings.LastIndex(id, "-")+1:], "%d", &index); err != nil {
		t.Fatalf("row %q: %v", id, err)
	}
	return index
}

func auditAgo(age time.Duration) string { return auditWindowNow.Add(-age).Format(time.RFC3339) }

// TestRenderAuditLogListsReadRendersWindow sends both audit log lists the
// windows Render was read for (live 2026-12-27 and 2026-12-28, w6/m1173 and
// w6/451) through the composed server. A bound left out is filled in before
// the pair is judged, its order first, then a start in the future, then its
// length up to now. The answer comes after an undeclared parameter, a time
// that does not parse, a limit and a cursor, and before the direction, the
// plan and the workspace or organization.
func TestRenderAuditLogListsReadRendersWindow(t *testing.T) {
	const day = 24 * time.Hour
	const inFuture, tooLong = "start time cannot be in the future", "time range cannot exceed 90 days"
	inverted := func(end, start string) string {
		return "end time (" + end + ") cannot be before start time (" + start + ")"
	}
	pro, _ := auditWindowServer(t, "pro")
	hobby, _ := auditWindowServer(t, "hobby")
	cases := []struct {
		name, query, refusal string
		rows                 []int
	}{
		{name: "no window opens 24 hours back", query: "", rows: []int{0}},
		{name: "24 hours whatever the page asked for", query: "limit=1000&direction=forward", rows: []int{0}},
		{name: "start alone", query: "startTime=" + auditAgo(30*day), rows: []int{0, 2}},
		{name: "start alone, 90 days", query: "startTime=" + auditAgo(90*day), rows: []int{0, 2, 4}},
		{name: "start alone, over 90 days", query: "startTime=" + auditAgo(90*day+time.Second), refusal: tooLong},
		{name: "the zero time is a start as any other", query: "startTime=0001-01-01T00:00:00Z", refusal: tooLong},
		{name: "start alone in the future", query: "startTime=" + auditAgo(-day), refusal: inverted(auditAgo(0), auditAgo(-day))},
		{name: "end alone inside the day", query: "endTime=" + auditAgo(30*time.Minute), rows: []int{0}},
		{name: "end alone over a day back", query: "endTime=" + auditAgo(2*day), refusal: inverted(auditAgo(2*day), auditAgo(day))},
		{name: "end alone in the future", query: "endTime=" + auditAgo(-100*day), rows: []int{0}},
		{name: "both in the future", query: "startTime=" + auditAgo(-day) + "&endTime=" + auditAgo(-2*day), refusal: inFuture},
		{name: "both in the future, over 90 days", query: "startTime=" + auditAgo(-day) + "&endTime=" + auditAgo(-200*day), refusal: inFuture},
		{name: "both in the future, inverted", query: "startTime=" + auditAgo(-2*day) + "&endTime=" + auditAgo(-day), refusal: inverted(auditAgo(-day), auditAgo(-2*day))},
		{name: "an end in the future adds no length", query: "startTime=" + auditAgo(80*day) + "&endTime=" + auditAgo(-20*day), rows: []int{0, 2}},
		{name: "over 90 days up to now, an end in the future", query: "startTime=" + auditAgo(91*day) + "&endTime=" + auditAgo(-20*day), refusal: tooLong},
		{name: "90 days exactly, a year back", query: "startTime=2026-01-01T00:00:00Z&endTime=2026-04-01T00:00:00Z"},
		{name: "90 days and a nanosecond", query: "startTime=2026-01-01T00:00:00Z&endTime=2026-04-01T00:00:00.000000001Z", refusal: tooLong},
		{name: "a window past the last 90 days", query: "startTime=" + auditAgo(210*day) + "&endTime=" + auditAgo(150*day), rows: []int{6}},
		{name: "over 90 days, inverted", query: "startTime=2026-12-01T00:00:00Z&endTime=2026-01-01T00:00:00Z", refusal: inverted("2026-01-01T00:00:00Z", "2026-12-01T00:00:00Z")},
		{name: "any direction", query: "direction=sideways&startTime=" + auditAgo(91*day), refusal: tooLong},
		{name: "a zero limit", query: "limit=0&startTime=" + auditAgo(91*day), refusal: tooLong},
		{name: "includeBexEvents=false is the default", query: "includeBexEvents=false&startTime=" + auditAgo(91*day), refusal: tooLong},
		{name: "after an undeclared parameter", query: "foo=1&startTime=" + auditAgo(91*day), refusal: `could not parse filter parameters: schema: invalid path "foo"`},
		{name: "after a time that does not parse", query: "endTime=nope&startTime=" + auditAgo(91*day), refusal: `could not parse filter parameters: schema: error converting value for "endTime". Details: parsing time "nope" as "2006-01-02T15:04:05Z07:00": cannot parse "nope" as "2006"`},
		{name: "after a limit that does not parse", query: "limit=abc&startTime=" + auditAgo(91*day), refusal: `invalid limit: "abc"`},
		{name: "after a limit too large", query: "limit=5000&startTime=" + auditAgo(91*day), refusal: "invalid limit: too large"},
		{name: "after a cursor", query: "cursor=zzz&startTime=" + auditAgo(91*day), refusal: `invalid cursor: "zzz"`},
	}
	for _, list := range auditWindowLists {
		for _, tc := range cases {
			status, message, rows := auditREST(t, pro, list.rest+"?"+tc.query)
			if tc.refusal == "" {
				if status != http.StatusOK || !slices.Equal(rows, tc.rows) {
					t.Errorf("%s: GET %s?%s = %d %s %v, want 200 with rows %v", tc.name, list.rest, tc.query, status, message, rows, tc.rows)
				}
				continue
			}
			for _, asked := range []struct {
				h      http.Handler
				target string
			}{{pro, list.rest}, {pro, list.nowhere}, {hobby, list.rest}} {
				if status, message, _ := auditREST(t, asked.h, asked.target+"?"+tc.query); status != http.StatusBadRequest || message != tc.refusal {
					t.Errorf("%s: GET %s?%s = %d %q, want 400 %q", tc.name, asked.target, tc.query, status, message, tc.refusal)
				}
			}
		}
		// A window Render reads tells a caller who is not in the workspace
		// nothing: the owner's refusal follows.
		if status, message, _ := auditREST(t, pro, list.nowhere+"?startTime="+auditAgo(30*day)); status != http.StatusForbidden {
			t.Errorf("GET %s = %d %q, want 403", list.nowhere, status, message)
		}
	}
	// The plan answers a Hobby workspace's window that Render reads.
	for _, query := range []string{"", "?limit=0", "?direction=sideways", "?startTime=" + auditAgo(30*day)} {
		if status, message, _ := auditREST(t, hobby, "/v1/owners/tea-a/audit-logs"+query); status != http.StatusBadRequest || message != "audit logs not available for this plan" {
			t.Errorf("a Hobby workspace's list%s = %d %q, want the plan's 400 in Render's words", query, status, message)
		}
	}
}

// TestWholeAuditLogReadsKeepEveryRow holds the reads that list every row to
// the ones they listed before Render's window reached REST's default
// (w6/451): the dashboard's Audit Log table pages GraphQL with no window, its
// CSV exports ask REST for bex's events too, up to 90 whole days with an end
// that may lie in the future, and a script may ask either for any range. A
// workspace's older rows are in no other place its admin can read.
func TestWholeAuditLogReadsKeepEveryRow(t *testing.T) {
	const day = 24 * time.Hour
	validated, plain := auditWindowServer(t, "pro")
	every := []int{0, 1, 2, 3, 4, 5, 6}
	exported := auditAgo(89 * day)[:len("2026-01-02")] + "T00:00:00Z"
	today := auditAgo(0)[:len("2026-01-02")] + "T23:59:59.999999Z"
	for _, list := range auditWindowLists {
		for _, tc := range []struct {
			name, start, end string
			rows             []int
		}{
			{"no window", "", "", every},
			{"the longest export", exported, today, []int{0, 1, 2, 3, 4}},
			{"start alone, a year back", auditAgo(365 * day), "", every},
			{"end alone, over a day back", "", auditAgo(2 * day), []int{3, 4, 5, 6}},
			{"over 90 days", auditAgo(300 * day), auditAgo(30 * day), []int{3, 4, 5, 6}},
			{"in the future", auditAgo(-day), auditAgo(-2 * day), nil},
		} {
			query, args := "includeBexEvents=true", list.arg+": \""+list.key+"\", limit: 100"
			for name, bound := range map[string]string{"startTime": tc.start, "endTime": tc.end} {
				if bound != "" {
					query += "&" + name + "=" + bound
					args += ", " + name + ": \"" + bound + "\""
				}
			}
			if status, message, rows := auditREST(t, plain, list.rest+"?"+query); status != http.StatusOK || !slices.Equal(rows, tc.rows) {
				t.Errorf("%s: GET %s?%s = %d %s %v, want rows %v", tc.name, list.rest, query, status, message, rows, tc.rows)
			}
			var rows []int
			for _, row := range gql(t, validated, "{ "+list.field+"("+args+") { id } }")[list.field].([]any) {
				rows = append(rows, auditRowIndex(t, row.(map[string]any)["id"].(string)))
			}
			if !slices.Equal(rows, tc.rows) {
				t.Errorf("%s: %s(%s) = %v, want rows %v", tc.name, list.field, args, rows, tc.rows)
			}
		}
	}
}

// sweptAuditStore's sweep deletes the rows older than its cutoff, as the
// store's does, unless the database is down.
type sweptAuditStore struct {
	windowedAuditStore
	down bool
}

func (s *sweptAuditStore) PurgeAuditEvents(_ context.Context, before time.Time) (int64, error) {
	if s.down {
		return 0, errors.New("database is down")
	}
	s.rows = slices.DeleteFunc(s.rows, func(r store.AuditRow) bool { return r.At.Before(before) })
	return 0, nil
}

// TestRenderAuditLogListsRefuseAWindowBeforeTheLogBegins sends both audit log
// lists windows older than the log (read live on Render 2026-12-28, w6/475).
// Render names the day its log begins, last of the window's refusals and
// before a zero limit, the direction, the plan and the workspace or
// organization. bex's day is the one of the oldest row its last sweep left, or
// the one it deleted up to when it left none, so a window that holds a row no
// sweep has deleted yet lists it: before the first sweep, after one that
// failed, and between two. A retention longer than the rows go back, as one
// raised after a shorter one deleted them, promises none of the days between
// (w6/498).
func TestRenderAuditLogListsRefuseAWindowBeforeTheLogBegins(t *testing.T) {
	const hour, day = time.Hour, 24 * time.Hour
	// The first sweep deletes up to 2026-09-29T08:34:30Z, 90 days back.
	firstDay := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return firstDay.Add(d).Format(time.RFC3339) }
	window := func(start, end time.Duration) string { return "startTime=" + at(start) + "&endTime=" + at(end) }
	begins := func(first string) string {
		return "no audit logs available for the requested time range (earliest available: " + first + ")"
	}

	type server struct {
		plan             string
		now              time.Time
		st               *sweptAuditStore
		svc              *audit.Service
		validated, plain http.Handler
	}
	serve := func(plan string) *server {
		var rows []store.AuditRow
		for _, list := range auditWindowLists {
			for i, offset := range []time.Duration{10 * hour, 7 * hour, -10 * day} {
				rows = append(rows, store.AuditRow{ID: fmt.Sprintf("aud-%s-%d", list.key, i), WorkspaceID: list.key, Verb: "apps.Create",
					Resource: core.WorkspaceObject(list.key), Outcome: string(core.AuditAllowed), At: firstDay.Add(offset)})
			}
		}
		s := &server{plan: plan, now: auditWindowNow}
		s.st = &sweptAuditStore{windowedAuditStore: windowedAuditStore{fakeOrganizationAuditStore{&fakeAuditStore{rows: rows}}}}
		s.svc, s.validated, s.plain = auditServerOver(t, plan, s.st, func() time.Time { return s.now })
		s.svc.EventRetentionDays = 90
		return s
	}
	sweep := func(s *server) {
		ctx, stop := context.WithCancel(context.Background())
		stop() // Run sweeps once, then ends.
		s.svc.Run(ctx)
	}
	lists := func(when string, s *server, query string, want ...int) {
		t.Helper()
		for _, list := range auditWindowLists {
			if status, message, rows := auditREST(t, s.plain, list.rest+"?"+query); status != http.StatusOK || !slices.Equal(rows, want) {
				t.Errorf("%s: GET %s?%s = %d %q %v, want 200 with rows %v", when, list.rest, query, status, message, rows, want)
			}
		}
	}
	refuses := func(when string, s *server, query, refusal string) {
		t.Helper()
		for _, list := range auditWindowLists {
			for _, target := range []string{list.rest, list.nowhere} {
				if status, message, _ := auditREST(t, s.validated, target+"?"+query); status != http.StatusBadRequest || message != refusal {
					t.Errorf("%s, on %s: GET %s?%s = %d %q, want 400 %q", when, s.plan, target, query, status, message, refusal)
				}
			}
		}
	}

	pro, hobby := serve("pro"), serve("hobby")
	old := window(-20*day, -time.Second)
	lists("before a sweep", pro, old, 2)
	pro.st.down = true
	sweep(pro)
	lists("after a sweep that failed", pro, old, 2)
	pro.st.down = false

	for _, s := range []*server{pro, hobby} {
		sweep(s)
		for _, query := range []string{old, old + "&limit=0", old + "&direction=sideways", old + "&includeBexEvents=false",
			window(-90*day-time.Second, -time.Second)} {
			refuses("after a sweep", s, query, begins("2026-09-29"))
		}
		refuses("over 90 days", s, window(-91*day, -time.Second), "time range cannot exceed 90 days")
		refuses("inverted", s, window(-day, -2*day), "end time ("+at(-2*day)+") cannot be before start time ("+at(-day)+")")
		refuses("after a cursor", s, old+"&cursor=zzz", `invalid cursor: "zzz"`)
	}
	lists("an end at the day's first instant", pro, window(-20*day, 0))
	lists("the same instant in another offset", pro, "startTime="+at(-20*day)+"&endTime=2026-09-28T19:00:00-05:00")
	lists("the rest of the first day", pro, window(0, day), 0)
	lists("a read of every row", pro, old+"&includeBexEvents=true")
	for _, list := range auditWindowLists {
		args := list.arg + `: "` + list.key + `", startTime: "` + at(-20*day) + `", endTime: "` + at(-time.Second) + `"`
		if rows := gql(t, pro.validated, "{ "+list.field+"("+args+") { id } }")[list.field].([]any); len(rows) != 0 {
			t.Errorf("%s(%s) = %v, want no rows", list.field, args, rows)
		}
	}

	// 23 hours on, the row the sweep left is past its 90 days and stored.
	pro.now = pro.now.Add(23 * hour)
	lists("between two sweeps", pro, window(9*hour, 11*hour), 0)
	refuses("between two sweeps", pro, old, begins("2026-09-29"))
	pro.now = pro.now.Add(hour)
	sweep(pro)
	refuses("after the next sweep", pro, window(9*hour, 11*hour), begins("2026-09-30"))

	raised := serve("pro")
	sweep(raised)
	raised.svc.EventRetentionDays = 365
	sweep(raised)
	refuses("after the retention was raised", raised, old, begins("2026-09-29"))
	refuses("after the retention was raised", raised, window(-80*day, -79*day), begins("2026-09-29"))
	lists("the first day after the retention was raised", raised, window(-20*day, day), 0)
	raised.now = raised.now.Add(30 * day)
	sweep(raised)
	lists("a month on", raised, window(0, day), 0)
	refuses("a month on", raised, old, begins("2026-09-29"))
}
