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

package logs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w6/328: Render's /v1/logs and /v1/logs/values answer a window they will not
// read with their own sentences (read live 2026-12-22): a startTime equal to
// or after endTime is "start time must be before end time", and a startTime
// after now with no endTime "start time must not be in the future". A future
// startTime with a later endTime is a window that has not begun, an empty
// page, and an endTime alone hours back is read. bex's GraphQL reads answer
// alike, and its MCP tools relay them as Render's do (w6/381). The store is
// asked only for the windows that are read.
func TestLogWindowsAnswerRendersRefusalsOnEverySurface(t *testing.T) {
	f := newFakeLoki("")
	defer f.srv.Close()
	f.status = http.StatusBadRequest // Loki's answer to a start after its end
	svc := newService(nil, sampleApp("web"))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())
	svc.LabelValues = NewLokiLabelValuesSource(f.srv.URL, f.srv.Client())
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	cs := mcpLogsClient(t, svc)

	// Each read answers the refusal's text, or "" when it reads the window;
	// body is the store's answer to a window that is read. The label reads
	// ask for `type`, which the store answers: `level` answers Render's fixed
	// list without a read (w6/344).
	const values = `{"status":"success","data":[]}`
	reads := []struct {
		name, body string
		run        func(start, end string) string
	}{
		{"REST /v1/logs", lokiResp(), func(start, end string) string {
			return restRefusal(t, serveREST(svc, "GET", "/v1/logs?resource=web&"+windowParams(start, end).Encode()))
		}},
		{"REST /v1/logs/values", values, func(start, end string) string {
			return restRefusal(t, serveREST(svc, "GET", "/v1/logs/values?resource=web&label=type&"+windowParams(start, end).Encode()))
		}},
		{"GraphQL logs", lokiResp(), func(start, end string) string {
			return gqlRefusal(schema, `{ logs(resource:"web", `+windowArgs(start, end)+`) { hasMore logs { message } } }`)
		}},
		{"GraphQL logLabelValues", values, func(start, end string) string {
			return gqlRefusal(schema, `{ logLabelValues(resource:"web", label:"type", `+windowArgs(start, end)+`) }`)
		}},
		{"MCP list_logs", lokiResp(), func(start, end string) string {
			return mcpRelayedRefusal(t, cs, "list_logs", windowMap(map[string]any{"resource": []string{"web"}}, start, end))
		}},
		{"MCP list_log_label_values", values, func(start, end string) string {
			return mcpRelayedRefusal(t, cs, "list_log_label_values", windowMap(map[string]any{"resource": []string{"web"}, "label": "type"}, start, end))
		}},
	}

	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	const order, future = "start time must be before end time", "start time must not be in the future"
	for _, tc := range []struct {
		name, start, end, want string
	}{
		{"equal", at(-30 * time.Minute), at(-30 * time.Minute), order},
		{"inverted", at(-30 * time.Minute), at(-2 * time.Hour), order},
		{"future start alone", at(10 * time.Minute), "", future},
		{"future start, past end", at(10 * time.Minute), at(-30 * time.Minute), order},
		{"future equal", at(10 * time.Minute), at(10 * time.Minute), order},
		{"not begun", at(time.Hour), at(2 * time.Hour), ""},
	} {
		for _, r := range reads {
			f.lastPath = ""
			if got := r.run(tc.start, tc.end); got != tc.want {
				t.Errorf("%s, %s: refusal %q, want %q", r.name, tc.name, got, tc.want)
			}
			if f.lastPath != "" {
				t.Errorf("%s, %s: the store was asked for %s, want never", r.name, tc.name, f.lastPath)
			}
		}
	}

	// An endTime alone two hours back is read, as on Render (w6/316).
	f.status = http.StatusOK
	for _, r := range reads {
		f.body, f.lastPath = r.body, ""
		if got := r.run("", at(-2*time.Hour)); got != "" {
			t.Errorf("%s, an endTime alone two hours back: refusal %q, want a read", r.name, got)
		}
		if f.lastPath == "" {
			t.Errorf("%s, an endTime alone two hours back: the store was never asked", r.name)
		}
	}
}

// w6/338: Render's /v1/logs/subscribe refuses the same windows before it
// upgrades (read live 2026-12-22): a startTime equal to or after endTime, and
// a startTime alone after now. bex's tail answers them on NDJSON, SSE and
// WebSocket alike, and for a project view, before any streaming header. Only
// the caller's own window is judged: a reconnect resumes from a line's
// timestamp (Last-Event-ID), which may lie ahead of the API's clock, and a
// future endTime alone is followed.
func TestLogTailAnswersRendersWindowRefusalsOnEveryTransport(t *testing.T) {
	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z first boot ok"}}, sampleApp("web"), podFor("web", "web-1"))
	srv := revalidationTestServer(svc)
	defer srv.Close()
	projectSvc, _ := projectFixture()

	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	const order, future = "start time must be before end time", "start time must not be in the future"
	message := func(body string) string {
		var refusal struct{ Message string }
		_ = json.Unmarshal([]byte(body), &refusal)
		return refusal.Message
	}
	for _, tc := range []struct {
		name, start, end, want string
	}{
		{"equal", at(-30 * time.Minute), at(-30 * time.Minute), order},
		{"inverted", at(-30 * time.Minute), at(-2 * time.Hour), order},
		{"future start alone", at(10 * time.Minute), "", future},
		{"future start, past end", at(10 * time.Minute), at(-30 * time.Minute), order},
		{"future equal", at(10 * time.Minute), at(10 * time.Minute), order},
	} {
		window := windowParams(tc.start, tc.end)
		for _, transport := range []string{"ndjson", "sse", "ws"} {
			status, _, body := subscribeRefusal(t, srv.URL, transport, "/v1/logs/subscribe?resource=web&"+window.Encode())
			if status != http.StatusBadRequest || message(body) != tc.want {
				t.Errorf("%s over %s = %d %s, want 400 %q", tc.name, transport, status, body, tc.want)
			}
		}
		for _, doc := range []string{"", `{"filters":[],"version":1}`} {
			view := url.Values{"project": {"prj-observed"}, "type": {"app"}}
			if doc != "" {
				view.Set("filterDocument", doc)
			}
			for key, value := range window {
				view[key] = value
			}
			if rec := subscribeProject(t, projectSvc, view, time.Second); rec.Code != http.StatusBadRequest || message(rec.Body.String()) != tc.want {
				t.Errorf("%s on a project view (filterDocument %q) = %d %s, want 400 %q", tc.name, doc, rec.Code, rec.Body.String(), tc.want)
			}
		}
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, tc := range []struct {
		name, query, resume string
	}{
		{"a resume ahead of now", "", at(time.Minute)},
		{"a resume ahead of now, past a startTime", "&startTime=" + url.QueryEscape(at(-time.Hour)), at(time.Minute)},
		{"a future endTime alone", "&endTime=" + url.QueryEscape(at(time.Hour)), ""},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource=web"+tc.query, nil)
		req.Header.Set("Accept", "text/event-stream")
		if tc.resume != "" {
			req.Header.Set("Last-Event-ID", tc.resume)
		}
		serveSubscribe(t, mux, rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s = %d %s, want the tail followed", tc.name, rec.Code, rec.Body.String())
		}
	}
}

// w6/339: Render's logs reads refuse a startTime more than 30 days back with
// "start time must not be before 30 days ago", at the same age on a workspace
// that keeps 7 days of logs and one that keeps 14, yet read one up to an hour
// past the 30 days (read live 2026-12-23). The window's order is judged
// first. bex's REST reads answer alike, and its MCP tools relay the sentence
// as Render's do (w6/381), and neither asks the store.
// GraphQL, the dashboard's reads, clamps such a start as it clamps any start
// past the cap: an old deploy's log panel and an older page of a 30-day view
// opened an hour ago still read.
//
// w6/350: an endTime alone seven days back or more names an inverted window,
// since the omitted start lies seven days back, and every surface answers the
// order sentence without asking the store; six days back reads.
//
// w22/173: a clamped read asks the store from exactly the cap's floor it
// resolved, whatever the skew between the wall and monotonic clocks, and that
// floor is judged against the test's own clock readings on the monotonic
// clock, so a wall-clock step cannot fail it either.
func TestRenderLogReadsRefuseAStartBeforeTheirFloor(t *testing.T) {
	withRenderStartFloor(t)
	f := newFakeLoki("")
	defer f.srv.Close()
	svc := newService(nil, sampleApp("web"))
	// Every store read carries the floor its read resolved (capFloor), with
	// that read's monotonic reading; logLabelValues never calls History.
	var mu sync.Mutex
	var floor time.Time
	resolved := func(q LogQuery) {
		mu.Lock()
		defer mu.Unlock()
		floor = q.capFloor
	}
	history := NewLokiSource(f.srv.URL, f.srv.Client())
	svc.History = func(ctx context.Context, namespace string, q LogQuery) ([]LogEntry, error) {
		resolved(q)
		return history(ctx, namespace, q)
	}
	labelValues := NewLokiLabelValuesSource(f.srv.URL, f.srv.Client())
	svc.LabelValues = func(ctx context.Context, namespace, label string, q LogQuery) ([]string, error) {
		resolved(q)
		return labelValues(ctx, namespace, label, q)
	}
	svc.MaxQueryHours = 720
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	cs := mcpLogsClient(t, svc)

	const values = `{"status":"success","data":[]}`
	type read struct {
		name, body string
		run        func(start, end string) string
	}
	render := []read{
		{"REST /v1/logs", lokiResp(), func(start, end string) string {
			return restRefusal(t, serveREST(svc, "GET", "/v1/logs?resource=web&"+windowParams(start, end).Encode()))
		}},
		{"REST /v1/logs/values", values, func(start, end string) string {
			return restRefusal(t, serveREST(svc, "GET", "/v1/logs/values?resource=web&label=type&"+windowParams(start, end).Encode()))
		}},
		{"MCP list_logs", lokiResp(), func(start, end string) string {
			return mcpRelayedRefusal(t, cs, "list_logs", windowMap(map[string]any{"resource": []string{"web"}}, start, end))
		}},
		{"MCP list_log_label_values", values, func(start, end string) string {
			return mcpRelayedRefusal(t, cs, "list_log_label_values", windowMap(map[string]any{"resource": []string{"web"}, "label": "type"}, start, end))
		}},
	}
	graphQL := []read{
		{"GraphQL logs", lokiResp(), func(start, end string) string {
			return gqlRefusal(schema, `{ logs(resource:"web", `+windowArgs(start, end)+`) { hasMore logs { message } } }`)
		}},
		{"GraphQL logLabelValues", values, func(start, end string) string {
			return gqlRefusal(schema, `{ logLabelValues(resource:"web", label:"type", `+windowArgs(start, end)+`) }`)
		}},
	}

	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	const day = 24 * time.Hour
	const order, tooOld = "start time must be before end time", "start time must not be before 30 days ago"
	for _, tc := range []struct {
		name, start, end string
		want             string // Render's answer, "" for a read
		graphQL          string // GraphQL's answer
		clamped          bool   // GraphQL reads it from the cap, 720 hours back
	}{
		{"31 days back alone", at(-31 * day), "", tooOld, "", true},
		{"31 days back, to 30 days less an hour back", at(-31 * day), at(-30*day + time.Hour), tooOld, "", false},
		{"31 days back, to an hour ahead", at(-31 * day), at(time.Hour), tooOld, "", true},
		{"a year back alone", at(-365 * day), "", tooOld, "", true},
		{"2020, to an earlier end", "2020-01-02T00:00:00Z", "2020-01-01T00:00:00Z", order, order, false},
		{"an endTime alone 31 days back", "", at(-31 * day), order, order, false},
		{"an endTime alone 8 days back", "", at(-8 * day), order, order, false},
		{"an endTime alone 7 days back", "", at(-7 * day), order, order, false},
		{"an endTime alone 6 days back", "", at(-6 * day), "", "", false},
		{"30 days and 59 minutes back", at(-30*day - 59*time.Minute), "", "", "", true},
		{"30 days back, as render logs --start 30d sends it", at(-30 * day), "", "", "", false},
		{"30 days before an end at now, the dashboard's newest-line read", at(-30 * day), at(0), "", "", false},
	} {
		for _, r := range render {
			f.body, f.lastPath = r.body, ""
			f.resetReads()
			if got := r.run(tc.start, tc.end); got != tc.want {
				t.Errorf("%s, %s: refusal %q, want %q", r.name, tc.name, got, tc.want)
			}
			if asked := f.lastPath != ""; asked != (tc.want == "") {
				t.Errorf("%s, %s: the store asked = %t, want %t", r.name, tc.name, asked, tc.want == "")
			}
		}
		for _, r := range graphQL {
			f.body, f.lastPath = r.body, ""
			f.resetReads()
			mu.Lock()
			floor = time.Time{}
			mu.Unlock()
			before := time.Now()
			if got := r.run(tc.start, tc.end); got != tc.graphQL {
				t.Errorf("%s, %s: refusal %q, want %q", r.name, tc.name, got, tc.graphQL)
			}
			after := time.Now()
			if !tc.clamped {
				continue
			}
			mu.Lock()
			read := floor
			mu.Unlock()
			if read.Before(before.Add(-720*time.Hour)) || read.After(after.Add(-720*time.Hour)) {
				t.Errorf("%s, %s: resolved floor %s, want the 720 hours before now", r.name, tc.name, read)
			}
			if from, _ := lokiWindow(t, f); !from.Equal(read) {
				t.Errorf("%s, %s: store read from %s, want the floor the read resolved, %s", r.name, tc.name, from.UTC(), read.UTC())
			}
		}
	}
}

// Render's /v1/logs/subscribe refuses a startTime past the same floor before
// it upgrades (read live 2026-12-23, w6/339), and an endTime alone a week or
// more back in the order sentence, where two hours back upgrades (w6/350).
// bex's tail answers both on every transport and for a project view, and
// still follows a start inside the floor and an endTime alone inside the week.
func TestLogTailAnswersRendersFloorRefusal(t *testing.T) {
	withRenderStartFloor(t)
	svc := newService(map[string][]string{"web-1": {time.Now().UTC().Format(time.RFC3339) + " first boot ok"}}, sampleApp("web"), podFor("web", "web-1"))
	srv := revalidationTestServer(svc)
	defer srv.Close()
	projectSvc, _ := projectFixture()

	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	const day = 24 * time.Hour
	const order, tooOld = "start time must be before end time", "start time must not be before 30 days ago"
	message := func(body string) string {
		var refusal struct{ Message string }
		_ = json.Unmarshal([]byte(body), &refusal)
		return refusal.Message
	}
	for _, tc := range []struct {
		name, start, end, want string
	}{
		{"31 days back alone", at(-31 * day), "", tooOld},
		{"31 days back, to a day back", at(-31 * day), at(-day), tooOld},
		{"2020, to an earlier end", "2020-01-02T00:00:00Z", "2020-01-01T00:00:00Z", order},
		{"an endTime alone 31 days back", "", at(-31 * day), order},
		{"an endTime alone 8 days back", "", at(-8 * day), order},
	} {
		window := windowParams(tc.start, tc.end)
		for _, transport := range []string{"ndjson", "sse", "ws"} {
			status, _, body := subscribeRefusal(t, srv.URL, transport, "/v1/logs/subscribe?resource=web&"+window.Encode())
			if status != http.StatusBadRequest || message(body) != tc.want {
				t.Errorf("%s over %s = %d %s, want 400 %q", tc.name, transport, status, body, tc.want)
			}
		}
		view := url.Values{"project": {"prj-observed"}, "type": {"app"}}
		for key, value := range window {
			view[key] = value
		}
		if rec := subscribeProject(t, projectSvc, view, time.Second); rec.Code != http.StatusBadRequest || message(rec.Body.String()) != tc.want {
			t.Errorf("%s on a project view = %d %s, want 400 %q", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for name, window := range map[string]string{
		"a tail from 30 days and 59 minutes back":   "startTime=" + url.QueryEscape(at(-30*day-59*time.Minute)),
		"a tail with an endTime alone 2 hours back": "endTime=" + url.QueryEscape(at(-2*time.Hour)),
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource=web&"+window, nil)
		req.Header.Set("Accept", "text/event-stream")
		serveSubscribe(t, mux, rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s = %d %s, want it followed", name, rec.Code, rec.Body.String())
		}
	}
}

// restRefusal is a REST answer's 400 message, or "" for a 200.
func restRefusal(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code == http.StatusOK {
		return ""
	}
	var body struct{ Message string }
	if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("answer %d %s, want 200 or a 400 message", rec.Code, rec.Body.String())
	}
	return body.Message
}

// gqlRefusal is a GraphQL answer's first error, or "" when it has none.
func gqlRefusal(schema graphql.Schema, query string) string {
	if res := graphql.Do(graphql.Params{Schema: schema, RequestString: query, Context: context.Background()}); len(res.Errors) > 0 {
		return res.Errors[0].Message
	}
	return ""
}

// mcpRefusal is a tool call's error text, or "" when it succeeded.
func mcpRefusal(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	if !res.IsError {
		return ""
	}
	return res.Content[0].(*mcp.TextContent).Text
}

// relayLead is how Render's MCP handler leads a refusal of the REST read it
// forwards a call to (mcputil.RelayedRefusal).
const relayLead = "received response code 400: "

// mcpRelayedRefusal is a logs tool's refusal of a call the read refused,
// without the lead it is relayed with, so it reads as REST's sentence; "" for
// a call that is read. One that is not relayed reads "not relayed: <text>".
func mcpRelayedRefusal(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) string {
	t.Helper()
	text := mcpRefusal(t, cs, tool, args)
	if text == "" {
		return ""
	}
	if sentence, ok := strings.CutPrefix(text, relayLead); ok {
		return sentence
	}
	return "not relayed: " + text
}

// An endTime in the future alone still reads the lines up to now: the default
// week counts back from now, not from the end, where it held nothing yet.
func TestLogsUpToAFutureEndLookBackFromNow(t *testing.T) {
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-9","container":"app"}`,
		"values": `[["1751673601000000000","a line from before now"]]`,
	}))
	defer f.srv.Close()
	svc := newService(nil, sampleApp("web"))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())

	before := time.Now()
	if env := decodeLogList(t, serveREST(svc, "GET", "/v1/logs?resource=web&endTime=2030-01-01T00:00:00Z")); len(env.Logs) != 1 {
		t.Fatalf("a future endTime alone = %d lines, want the one before now", len(env.Logs))
	}
	start, err := strconv.ParseInt(f.lastValues.Get("start"), 10, 64)
	if from := time.Unix(0, start); err != nil || from.Before(before.Add(-renderLookback)) || from.After(time.Now().Add(-renderLookback)) {
		t.Errorf("Loki window starts at %s, want seven days before now (w6/350)", from.UTC())
	}

	if since, _ := resolveCursorWindow(time.Time{}, time.Now().AddDate(4, 0, 0)); since.After(time.Now()) {
		t.Errorf("the page cursors start at %s, in the future", since)
	}
}

// w8/123: no line is stamped after now, so a far-future endTime reads the
// window up to now. Loki was sent the caller's end, and once that lay more
// than its 720-hour maximum past the defaulted start it refused the query (a
// 500); just under it, the scan walked weeks of empty future and timed out.
func TestLogsUpToAFarFutureEndQueryLokiOnlyUpToNow(t *testing.T) {
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-9","container":"app"}`,
		"values": `[["1751673601000000000","a line from before now"]]`,
	}))
	defer f.srv.Close()
	svc := newService(nil, sampleApp("web"))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())

	for _, path := range []string{
		"/v1/logs?resource=web&endTime=2030-01-01T00:00:00Z",
		"/v1/logs?resource=web&endTime=2030-01-01T00:00:00Z&direction=forward",
	} {
		before := time.Now()
		if env := decodeLogList(t, serveREST(svc, "GET", path)); len(env.Logs) != 1 {
			t.Fatalf("%s = %d lines, want the one before now", path, len(env.Logs))
		}
		start, _ := strconv.ParseInt(f.lastValues.Get("start"), 10, 64)
		end, err := strconv.ParseInt(f.lastValues.Get("end"), 10, 64)
		if err != nil || time.Unix(0, end).After(time.Now().Add(lokiFutureGrace)) || time.Unix(0, end).Before(before) {
			t.Errorf("%s: Loki end = %s, want now plus at most the clock grace", path, time.Unix(0, end).UTC())
		}
		if span := time.Duration(end - start); span > renderLookback+lokiFutureGrace+time.Second {
			t.Errorf("%s: Loki window spans %s, want at most the %s default plus the clock grace", path, span, renderLookback)
		}
	}
}

// The query-hours cap measures the window that can hold lines: up to now,
// not up to a future end (w8/123). A start past the cap is clamped to it, not
// refused (w8/374). Render's surfaces refuse a start more than 30 days and an
// hour back first (w6/339), so only GraphQL's reads clamp one that old.
func TestLogQueryCapClampsAStartPastIt(t *testing.T) {
	withRenderStartFloor(t)
	svc := newService(nil, sampleApp("web"))
	svc.MaxQueryHours = 720
	limit := 720 * time.Hour
	before := time.Now()
	past := before.Add(-300 * 24 * time.Hour)
	for _, tc := range []struct {
		name       string
		start, end time.Time
		// wantSince is the clamped start; zero means "now minus the cap",
		// which lies between the test's own clock readings.
		wantSince time.Time
		// pastFloor is a start Render's surfaces refuse, which GraphQL reads.
		pastFloor bool
	}{
		{"inside the cap, future end", before.Add(-24 * time.Hour), before.Add(40 * 24 * time.Hour), before.Add(-24 * time.Hour), false},
		{"30 days and half an hour back, future end", before.Add(-limit - 30*time.Minute), before.Add(24 * time.Hour), time.Time{}, false},
		{"30 days back, no end", before.Add(-limit), time.Time{}, time.Time{}, false},
		{"31 days back, future end", before.Add(-31 * 24 * time.Hour), before.Add(24 * time.Hour), time.Time{}, true},
		{"400 days back, no end", before.Add(-400 * 24 * time.Hour), time.Time{}, time.Time{}, true},
		{"a year back, past end", past.Add(-365 * 24 * time.Hour), past, past.Add(-limit), true},
		{"not begun", before.Add(24 * time.Hour), before.Add(40 * 24 * time.Hour), before.Add(24 * time.Hour), false},
	} {
		windows := map[string]func(*LogQuery) error{"graphQLWindow": svc.graphQLWindow}
		if !tc.pastFloor {
			windows["renderWindow"] = svc.renderWindow
		}
		for name, window := range windows {
			q := LogQuery{Since: tc.start, End: tc.end}
			if err := window(&q); err != nil {
				t.Errorf("%s, %s: err = %v, want the window clamped", name, tc.name, err)
				continue
			}
			if !q.End.Equal(tc.end) {
				t.Errorf("%s, %s: end = %s, want the caller's %s", name, tc.name, q.End.UTC(), tc.end.UTC())
			}
			if tc.wantSince.IsZero() {
				if q.Since.Before(before.Add(-limit)) || q.Since.After(time.Now().Add(-limit)) {
					t.Errorf("%s, %s: start = %s, want now minus %s", name, tc.name, q.Since.UTC(), limit)
				}
			} else if !q.Since.Equal(tc.wantSince) {
				t.Errorf("%s, %s: start = %s, want %s", name, tc.name, q.Since.UTC(), tc.wantSince.UTC())
			}
		}
	}

	for name, window := range map[string]func(*LogQuery) error{"renderWindow": svc.renderWindow, "graphQLWindow": svc.graphQLWindow} {
		if err := window(&LogQuery{Since: past, End: past.Add(-time.Minute)}); err == nil {
			t.Errorf("%s: an inverted window => nil, want a 400", name)
		}
	}
}

// BEX_MAX_QUERY_HOURS bounds every log read by clamping (w8/374): REST's query
// and label discovery, GraphQL's logs and logLabelValues, and MCP's list_logs
// and list_log_label_values all answer a start past the cap, and the store is
// asked only for the cap's span before the window's end. This is the scan
// bound w9/004 and w9/m1/t008 added, without a 400 Render does not send for a
// start inside its 30-day floor (w6/339).
func TestMaxQueryHoursClampsEveryLogRead(t *testing.T) {
	withRenderStartFloor(t)
	f := newFakeLoki("")
	defer f.srv.Close()
	svc := newService(nil, sampleApp("web"))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())
	svc.LabelValues = NewLokiLabelValuesSource(f.srv.URL, f.srv.Client())
	svc.MaxQueryHours = 24
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	lines := lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-9","container":"app"}`,
		"values": `[["1751673601000000000","a line"]]`,
	})
	const values = `{"status":"success","data":["app"]}`
	gql := func(q string) error {
		if res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: context.Background()}); len(res.Errors) > 0 {
			return res.Errors[0]
		}
		return nil
	}
	cs := mcpLogsClient(t, svc)
	mcpCall := func(tool string, args map[string]any) error {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err == nil && res.IsError {
			err = fmt.Errorf("tool error: %+v", res.Content)
		}
		return err
	}
	rest := func(path string) error {
		if rec := serveREST(svc, "GET", path); rec.Code != http.StatusOK {
			return fmt.Errorf("%d %s", rec.Code, rec.Body.String())
		}
		return nil
	}
	reads := []struct {
		name string
		body string
		run  func(start, end string) error
	}{
		{"REST /v1/logs", lines, func(start, end string) error {
			return rest("/v1/logs?resource=web&" + windowParams(start, end).Encode())
		}},
		{"REST /v1/logs/values", values, func(start, end string) error {
			return rest("/v1/logs/values?resource=web&label=type&" + windowParams(start, end).Encode())
		}},
		{"GraphQL logs", lines, func(start, end string) error {
			return gql(`{ logs(resource:"web", ` + windowArgs(start, end) + `) { logs { message } } }`)
		}},
		{"GraphQL logLabelValues", values, func(start, end string) error {
			return gql(`{ logLabelValues(resource:"web", label:"type", ` + windowArgs(start, end) + `) }`)
		}},
		{"MCP list_logs", lines, func(start, end string) error {
			return mcpCall("list_logs", windowMap(map[string]any{"resource": []string{"web"}}, start, end))
		}},
		{"MCP list_log_label_values", values, func(start, end string) error {
			return mcpCall("list_log_label_values", windowMap(map[string]any{"resource": []string{"web"}, "label": "type"}, start, end))
		}},
	}

	end := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	for _, r := range reads {
		f.body = r.body
		f.resetReads()
		if err := r.run(end.Add(-20*24*time.Hour).Format(time.RFC3339), end.Format(time.RFC3339)); err != nil {
			t.Errorf("%s over 20 days to %s: %v, want the window clamped", r.name, end, err)
			continue
		}
		// A type discovery reads on to the end of its window's last UTC day
		// (wholeDays), from the cap all the same.
		wantTo := end.Add(time.Nanosecond)
		if strings.Contains(strings.ToLower(r.name), "values") {
			wantTo = dayEnd(utcDay(end)).Add(time.Nanosecond)
		}
		from, to := lokiWindow(t, f)
		if !from.Equal(end.Add(-24*time.Hour)) || !to.Equal(wantTo) {
			t.Errorf("%s: store read %s .. %s, want from the 24 hours before %s to %s", r.name, from.UTC(), to.UTC(), end.UTC(), wantTo.UTC())
		}

		f.body = r.body
		f.resetReads()
		before := time.Now()
		if err := r.run(before.AddDate(0, 0, -20).UTC().Format(time.RFC3339), ""); err != nil {
			t.Errorf("%s from 20 days back: %v, want the window clamped", r.name, err)
			continue
		}
		if from, _ := lokiWindow(t, f); from.Before(before.Add(-24*time.Hour)) || from.After(time.Now().Add(-24*time.Hour)) {
			t.Errorf("%s from 20 days back: store read from %s, want the 24 hours before now", r.name, from.UTC())
		}
	}
}

// The tails that read the store, a sandbox group's and a one-off job's, start
// where a history read of their window does (w36/m1045).
func TestMaxQueryHoursClampsStoreBackedTails(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: "tea-home", core.LabelAppID: jobLogSrvID}
	svc := newService(nil, app)
	svc.Base.Workspace = homeWorkspaceOnly{}
	svc.Jobs = jobLookup{jobLogID: {ID: jobLogID, ServiceName: jobLogSrvID, TenantID: "tea-home"}}
	svc.Sandboxes = &scriptedSandboxes{workspace: "tea-home", visible: []string{sbxMine}}
	svc.MaxQueryHours = 24
	now := time.Now().Truncate(time.Second)
	end := now.Add(-48 * time.Hour)
	for _, resource := range []string{sbxGroup, jobLogID} {
		for _, tc := range []struct {
			name     string
			end      time.Time
			earliest time.Time
		}{
			{"to 48 hours back", end, end.Add(-24 * time.Hour)},
			{"with no end", time.Time{}, now.Add(-24 * time.Hour)},
		} {
			ctx, cancel := context.WithCancel(core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"}))
			var from time.Time
			svc.History = func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
				from = q.Since
				cancel()
				return nil, nil
			}
			err := svc.FollowLogs(ctx, LogQuery{App: resource, Since: now.Add(-20 * 24 * time.Hour), End: tc.end}, func(LogEntry) error { return nil })
			cancel()
			if !errors.Is(err, context.Canceled) {
				t.Errorf("%s, 20 days %s: %v, want the tail followed", resource, tc.name, err)
			}
			if from.Before(tc.earliest) || from.After(tc.earliest.Add(time.Minute)) {
				t.Errorf("%s, 20 days %s: store read from %s, want %s", resource, tc.name, from.UTC(), tc.earliest.UTC())
			}
		}
	}
}

// A clamped window's page cursors name the clamped start (w8/374), so a client
// paging on from them reads the same window. A start half an hour past 30 days
// is inside Render's floor (w6/339) and past the 720-hour cap.
func TestClampedLogWindowCursorsNameTheClampedStart(t *testing.T) {
	withRenderStartFloor(t)
	now := time.Now()
	older, newer := now.Add(-48*time.Hour), now.Add(-47*time.Hour)
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-9","container":"app"}`,
		"values": fmt.Sprintf(`[["%d","newer"],["%d","older"]]`, newer.UnixNano(), older.UnixNano()),
	}))
	defer f.srv.Close()
	svc := newService(nil, sampleApp("web"))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())
	svc.MaxQueryHours = 720
	path := "/v1/logs?resource=web&limit=1&startTime=" + now.Add(-720*time.Hour-30*time.Minute).UTC().Format(time.RFC3339)

	before := time.Now()
	env := decodeLogList(t, serveREST(svc, "GET", path))
	if len(env.Logs) != 1 || env.Logs[0].Message != "newer" || !env.HasMore {
		t.Fatalf("a start past the cap with limit 1 = %+v, want the newest line and hasMore", env)
	}
	nextStart, err := time.Parse(time.RFC3339Nano, env.NextStartTime)
	if err != nil || nextStart.Before(before.Add(-720*time.Hour)) || nextStart.After(time.Now().Add(-720*time.Hour)) {
		t.Errorf("nextStartTime = %q, want the clamped start, 720 hours before now", env.NextStartTime)
	}
	if want := newer.Add(-time.Nanosecond).UTC().Format(time.RFC3339Nano); env.NextEndTime != want {
		t.Errorf("nextEndTime = %q, want %q, just before the page's oldest line", env.NextEndTime, want)
	}

	f.body = lokiResp()
	before = time.Now()
	env = decodeLogList(t, serveREST(svc, "GET", path))
	nextStart, err = time.Parse(time.RFC3339, env.NextStartTime)
	if len(env.Logs) != 0 || env.HasMore || err != nil ||
		nextStart.Before(before.Add(-720*time.Hour).Truncate(time.Second)) || nextStart.After(time.Now().Add(-720*time.Hour)) {
		t.Errorf("an empty read past the cap = %+v, want an empty last page whose cursor starts at the clamped start", env)
	}
}

// lokiWindow is the [start, end) the store's requests covered together.
func lokiWindow(t *testing.T, f *fakeLoki) (time.Time, time.Time) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reads) == 0 {
		t.Fatal("the store was never asked")
	}
	var from, to time.Time
	for _, read := range f.reads {
		start, errStart := strconv.ParseInt(read.Get("start"), 10, 64)
		end, errEnd := strconv.ParseInt(read.Get("end"), 10, 64)
		if errStart != nil || errEnd != nil {
			t.Fatalf("store window %v: %v %v", read, errStart, errEnd)
		}
		if s := time.Unix(0, start); from.IsZero() || s.Before(from) {
			from = s
		}
		if e := time.Unix(0, end); e.After(to) {
			to = e
		}
	}
	return from, to
}

// resetReads forgets the requests f has seen, before a read lokiWindow judges.
func (f *fakeLoki) resetReads() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.firstValues, f.reads = nil, nil
}

// windowParams, windowArgs and windowMap name the window on each surface,
// leaving out a bound that is "".
func windowParams(start, end string) url.Values {
	v := url.Values{}
	if start != "" {
		v.Set("startTime", start)
	}
	if end != "" {
		v.Set("endTime", end)
	}
	return v
}

func windowArgs(start, end string) string {
	var args []string
	for _, bound := range [][2]string{{"startTime", start}, {"endTime", end}} {
		if bound[1] != "" {
			args = append(args, bound[0]+`:"`+bound[1]+`"`)
		}
	}
	return strings.Join(args, ", ")
}

func windowMap(args map[string]any, start, end string) map[string]any {
	if start != "" {
		args["startTime"] = start
	}
	if end != "" {
		args["endTime"] = end
	}
	return args
}
