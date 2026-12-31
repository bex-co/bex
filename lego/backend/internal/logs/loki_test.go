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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// --- LogQL builder (pure) ---

func TestLokiQueryFor(t *testing.T) {
	cases := []struct {
		name string
		ns   string
		q    LogQuery
		want string
	}{
		{
			// No type filter => every type: the App's container streams (container
			// "app") UNION the request streams (no container label at all).
			name: "no type filter unions app + request streams",
			ns:   "default",
			q:    LogQuery{App: "web"},
			want: `{namespace="default", app="web", container=~"app|"}`,
		},
		{
			name: "type=app selects the App container's streams",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}},
			want: `{namespace="default", app="web", container="app"}`,
		},
		{
			name: "type=request selects the access-log streams",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeRequest}},
			want: `{namespace="default", app="web", type="request"}`,
		},
		{
			// Loki only drops lines that cannot hold the term; Go's matcher decides.
			name: "text search sends Loki a superset prefilter and matches locally",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}, Search: []string{"ERROR boot"}},
			want: `{namespace="default", app="web", container="app"} |~ "(?i)error boot"`,
		},
		{
			// Bounded fields are label matchers — the cheap, indexed half.
			name: "level / instance are label matchers on app streams",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}, Level: []string{"error"}, Instance: []string{"web-1"}},
			want: `{namespace="default", app="web", container="app", level="error", pod="web-1"}`,
		},
		{
			// statusCode is the store's `status` label; a wildcard becomes an
			// anchored regex, so 4* matches 404 and not 200.
			name: "statusCode wildcard + method are label matchers on request streams",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeRequest}, StatusCode: []string{"4*"}, Method: []string{"GET"}},
			want: `{namespace="default", app="web", type="request", method="GET", status=~"^(4.*)$"}`,
		},
		{
			// Several values for one filter is an OR (Render's array semantics).
			name: "multiple values for one filter OR together",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}, Level: []string{"error", "warning"}},
			want: `{namespace="default", app="web", container="app", level=~"^(error|warning)$"}`,
		},
		{
			// w8/031: the pinned CLI only sends Render's names, which the
			// shipper stores.
			name: "a Render level name is the label's own value",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}, Level: []string{"warning"}},
			want: `{namespace="default", app="web", container="app", level="warning"}`,
		},
		{
			// w3/086: an App line stores Render's eight levels, so each
			// selects its own lines. `fatal`, which Render does not name, reads
			// none (w6/540).
			name: "notice and critical select their own App lines",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}, Level: []string{"notice", "CRITICAL", "emergency", "fatal"}},
			want: `{namespace="default", app="web", container="app", level=~"(?i)^(notice|critical|emergency|fatal)$"}`,
		},
		{
			// w4/838: an App line with no severity reads Render's `info`; the
			// ones stored before as `unknown` are still selected by `info`, and
			// by `unknown` alone.
			name: "info also selects the App lines stored as unknown",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}, Level: []string{"INFO"}},
			want: `{namespace="default", app="web", container="app", level=~"^(info|unknown)$"}`,
		},
		{
			name: "unknown still selects the App lines stored before w4/838",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}, Level: []string{"unknown"}},
			want: `{namespace="default", app="web", container="app", level="unknown"}`,
		},
		{
			// A datastore's lines carry its own pipeline's buckets, so `info`
			// selects its info lines alone.
			name: "info on a Key Value is its info lines alone",
			ns:   "default",
			q:    LogQuery{KeyValue: "red-c185th5c2rvvnhbfiltg", Level: []string{"info"}},
			want: `{namespace="default", keyvalue="red-c185th5c2rvvnhbfiltg", level="info"}`,
		},
		{
			// w4/842: a sandbox's line with no severity reads `info` too, and
			// the ones stored before as `unknown` are still selected by it.
			name: "info on a sandbox also selects its lines stored as unknown",
			ns:   "tea-x-sandbox",
			q:    LogQuery{sandboxes: []string{"sbx-d4b2c0j5lhkc73a1b2f0"}, Level: []string{"info"}},
			want: `{namespace="tea-x-sandbox", type="sandbox", sandbox=~"^(?:sbx-d4b2c0j5lhkc73a1b2f0)$", level=~"^(info|unknown)$"}`,
		},
		{
			name: "unknown on a sandbox still selects its lines stored before w4/842",
			ns:   "tea-x-sandbox",
			q:    LogQuery{sandboxes: []string{"sbx-d4b2c0j5lhkc73a1b2f0"}, Level: []string{"unknown"}},
			want: `{namespace="tea-x-sandbox", type="sandbox", sandbox=~"^(?:sbx-d4b2c0j5lhkc73a1b2f0)$", level="unknown"}`,
		},
		{
			// path/host are NEVER labels (unbounded — the cardinality budget): they
			// are parsed out of the JSON access line at query time.
			name: "path and host are line filters over the access line, not labels",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeRequest}, Path: []string{"/healthz"}, Host: []string{"web.onbex.co"}},
			want: `{namespace="default", app="web", type="request"} | json request_path="RequestPath", request_host="RequestHost" | request_path=~"(?i)^(/healthz)$" | request_host=~"(?i)^(web\\.onbex\\.co)$"`,
		},
		{
			name: "a wildcard value becomes an anchored regex, other metachars stay literal",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeRequest}, Path: []string{"/api/*"}},
			want: `{namespace="default", app="web", type="request"} | json request_path="RequestPath", request_host="RequestHost" | request_path=~"(?i)^(/api/.*)$"`,
		},
		{
			// w7/m28: build pod logs ship with type="build"; lokiTypeMatcher must
			// select them by that label, not by container (they aren't "app").
			name: "type=build selects build pod streams",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeBuild}},
			want: `{namespace="default", app="web", type="build"}`,
		},
		{
			// A service name carrying LogQL/regex metacharacters must not break out
			// of the label matcher or inject a selector — label injection guard.
			name: "label injection is escaped",
			ns:   "default",
			q:    LogQuery{App: `web"} |= "secret`, Types: []string{LogTypeApp}},
			want: `{namespace="default", app="web\"} |= \"secret", container="app"}`,
		},
		{
			// The same guard on a caller-supplied FILTER value: a quote can't close
			// the matcher, and a regex metacharacter stays a literal.
			name: "filter-value injection is escaped",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}, Level: []string{`error"} |= "secret`}},
			want: `{namespace="default", app="web", container="app", level=~"(?i)^(error\"\\} \\|= \"secret)$"}`,
		},
		{
			name: "filter-value regex metachars are quoted in the regex branch",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}, Instance: []string{"web-1", "web.2"}},
			want: `{namespace="default", app="web", container="app", pod=~"^(web-1|web\\.2)$"}`,
		},
		{
			// A regex metacharacter in the search still matches literally in the Go
			// matcher, and reaches the prefilter quoted: `.*` is a wildcard whose
			// one literal part is `.`.
			name: "search regex metachars stay literal in the prefilter",
			ns:   "default",
			q:    LogQuery{App: "web", Types: []string{LogTypeApp}, Search: []string{".*"}},
			want: `{namespace="default", app="web", container="app"} |~ "(?i)\\."`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := lokiQueryFor(c.ns, c.q.normalized()); got != c.want {
				t.Errorf("lokiQueryFor:\n got %s\nwant %s", got, c.want)
			}
		})
	}
}

// --- Range + limit resolution (pure) ---

func TestLokiRange(t *testing.T) {
	now := time.Date(2026, 7, 9, 12, 0, 0, 0, time.UTC)
	since := time.Date(2026, 7, 9, 10, 0, 0, 0, time.UTC)
	end := time.Date(2026, 7, 9, 11, 0, 0, 0, time.UTC)

	// No bounds => [now-lookback, now].
	s, e := lokiRange(LogQuery{}, now)
	if !e.Equal(now) || !s.Equal(now.Add(-lokiLookback)) {
		t.Errorf("empty query: got [%s, %s], want [%s, %s]", s, e, now.Add(-lokiLookback), now)
	}
	// Explicit bounds win over the defaults; now is ignored.
	s, e = lokiRange(LogQuery{Since: since, End: end}, now)
	if !s.Equal(since) || !e.Equal(end) {
		t.Errorf("explicit bounds: got [%s, %s], want [%s, %s]", s, e, since, end)
	}
	// Only End set => start defaults off End, not now.
	s, _ = lokiRange(LogQuery{End: end}, now)
	if !s.Equal(end.Add(-lokiLookback)) {
		t.Errorf("end-only start: got %s, want %s", s, end.Add(-lokiLookback))
	}
	// A far-future End reads only as far as a line can be stamped (w8/123).
	limit := now.Add(lokiFutureGrace)
	s, e = lokiRange(LogQuery{End: now.AddDate(4, 0, 0)}, now)
	if !e.Equal(limit) || !s.Equal(limit.Add(-lokiLookback)) {
		t.Errorf("future end: got [%s, %s], want [%s, %s]", s, e, limit.Add(-lokiLookback), limit)
	}
	if got := lokiEndParam(LogQuery{End: now.AddDate(4, 0, 0)}, e); got != strconv.FormatInt(limit.UnixNano(), 10) {
		t.Errorf("future end param = %s, want the clamp itself (exclusive)", got)
	}
	// An End a node with a fast clock can stamp stays the caller's, inclusive.
	skewed := now.Add(time.Second)
	if _, e = lokiRange(LogQuery{End: skewed}, now); !e.Equal(skewed) {
		t.Errorf("skewed end = %s, want the caller's %s", e, skewed)
	}
}

// w22/173: a window's bounds read from time.Now() come back on the wall clock
// alone, the clock Loki reads, so a scan's arithmetic between them cannot
// follow the monotonic clock away from the start the read resolved.
func TestLokiRangeIsOnTheWallClockAlone(t *testing.T) {
	now := time.Now()
	monotonic := func(t time.Time) bool { return strings.Contains(t.String(), " m=") }
	if !monotonic(now) {
		t.Fatal("time.Now() carries no monotonic reading here; the test cannot tell")
	}
	for name, q := range map[string]LogQuery{
		"no bounds":                  {},
		"a start":                    {Since: now.Add(-time.Hour)},
		"an end":                     {End: now.Add(-time.Minute)},
		"a start clamped to the cap": {Since: now.Add(-1000 * time.Hour), capFloor: now.Add(-720 * time.Hour)},
		"a start raised to the App":  {Since: now.Add(-time.Hour), notBefore: now.Add(-time.Minute)},
	} {
		if s, e := lokiRange(q, now); monotonic(s) || monotonic(e) {
			t.Errorf("%s: window [%s, %s], want no monotonic reading on either bound", name, s, e)
		}
	}
}

func TestLokiLimit(t *testing.T) {
	if got := lokiLimit(LogQuery{Limit: 0}); got != defaultLogTail {
		t.Errorf("zero limit => %d, want default %d", got, defaultLogTail)
	}
	if got := lokiLimit(LogQuery{Limit: -5}); got != defaultLogTail {
		t.Errorf("negative limit => %d, want default %d", got, defaultLogTail)
	}
	if got := lokiLimit(LogQuery{Limit: 20}); got != 20 {
		t.Errorf("explicit limit => %d, want 20", got)
	}
}

// --- Stream parser (pure) ---

// lokiResp builds a query_range JSON body from stream label sets + [ns,line] pairs.
func lokiResp(streams ...map[string]any) string {
	results := make([]string, 0, len(streams))
	for _, st := range streams {
		labels := st["stream"].(string)
		values := st["values"].(string)
		results = append(results, fmt.Sprintf(`{"stream":%s,"values":%s}`, labels, values))
	}
	return fmt.Sprintf(`{"status":"success","data":{"resultType":"streams","result":[%s]}}`,
		strings.Join(results, ","))
}

func TestParseLokiStreams(t *testing.T) {
	// Two streams (two pods); parser interleaves oldest-first across them.
	body := lokiResp(
		map[string]any{
			"stream": `{"app":"web","pod":"web-1","container":"app"}`,
			"values": `[["1751673603000000000","later from 1"],["1751673601000000000","hello from 1"]]`,
		},
		map[string]any{
			"stream": `{"app":"web","pod":"web-2","container":"app"}`,
			"values": `[["1751673602000000000","hello from 2"]]`,
		},
	)
	var lr lokiRangeResponse
	if err := decodeJSON(body, &lr); err != nil {
		t.Fatalf("decode: %v", err)
	}
	entries, err := parseLokiStreams(lr, LogQuery{App: "web", Limit: 100})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	want := []string{"hello from 1", "hello from 2", "later from 1"}
	if len(entries) != len(want) {
		t.Fatalf("want %d entries, got %d: %+v", len(want), len(entries), entries)
	}
	for i, w := range want {
		if entries[i].Message != w {
			t.Errorf("entry %d = %q, want %q", i, entries[i].Message, w)
		}
	}
	// Labels land in the pod-log path's shape so toRenderLog/logID are identical.
	if entries[0].Labels["service"] != "web" || entries[0].Labels["instance"] != "web-1" || entries[0].Labels["container"] != "app" {
		t.Errorf("render labels wrong: %+v", entries[0].Labels)
	}
	// Timestamps are RFC3339Nano UTC, matching parseLogLine.
	if _, err := time.Parse(time.RFC3339Nano, entries[0].Timestamp); err != nil {
		t.Errorf("timestamp not RFC3339Nano: %q", entries[0].Timestamp)
	}
}

func TestParseLokiStreamsCapsToLimit(t *testing.T) {
	body := lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-1","container":"app"}`,
		"values": `[["1751673603000000000","c"],["1751673602000000000","b"],["1751673601000000000","a"]]`,
	})
	var lr lokiRangeResponse
	_ = decodeJSON(body, &lr)
	entries, err := parseLokiStreams(lr, LogQuery{App: "web", Limit: 2})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// Newest 2 kept, oldest-first: b, c.
	if len(entries) != 2 || entries[0].Message != "b" || entries[1].Message != "c" {
		t.Fatalf("want newest 2 [b c], got %+v", entries)
	}
}

func TestParseLokiStreamsDropsBadAndErrors(t *testing.T) {
	// A non-numeric timestamp drops just that line.
	body := lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-1","container":"app"}`,
		"values": `[["not-a-number","junk"],["1751673601000000000","good"]]`,
	})
	var lr lokiRangeResponse
	_ = decodeJSON(body, &lr)
	entries, err := parseLokiStreams(lr, LogQuery{App: "web", Limit: 100})
	if err != nil || len(entries) != 1 || entries[0].Message != "good" {
		t.Fatalf("bad timestamp should drop one line: %+v (err %v)", entries, err)
	}
	// A non-success status is surfaced honestly, not swallowed.
	if _, err := parseLokiStreams(lokiRangeResponse{Status: "error"}, LogQuery{}); err == nil {
		t.Error("status=error should surface an error")
	}
}

// canonicalHistoryMessage mirrors bufio.ScanLines' dropCR: at most one trailing
// "\n" then one "\r" leaves, and nothing else does. It is the single boundary
// (w4/m96) that keeps a historical record's bytes equal to the live reader's.
func TestCanonicalHistoryMessage(t *testing.T) {
	cases := []struct{ name, in, logType, want string }{
		{"lf terminator dropped", "qa-cron-success\n", LogTypeApp, "qa-cron-success"},
		{"crlf terminator dropped", "qa-cron-success\r\n", LogTypeApp, "qa-cron-success"},
		{"trailing spaces preserved", "value  \n", LogTypeApp, "value  "},
		{"blank record stays blank, not dropped", "\n", LogTypeApp, ""},
		{"unterminated line untouched", "no terminator", LogTypeApp, "no terminator"},
		{"lone cr at eof dropped (ScanLines parity)", "progress\r", LogTypeApp, "progress"},
		{"only the trailing terminator, interior lf kept", "a\nb\n", LogTypeApp, "a\nb"},
		{"json-escaped newline in data is not framing", `{"k":"a\nb"}` + "\n", LogTypeApp, `{"k":"a\nb"}`},
		{"request access line lf dropped", `{"RequestPath":"/x"}` + "\n", LogTypeRequest, `{"RequestPath":"/x"}`},
		{"postgres line lf dropped", "LOG:  ready\n", "postgres", "LOG:  ready"},
		{"keyvalue line lf dropped", "Ready to accept\n", "keyvalue", "Ready to accept"},
		{"build record left byte-for-byte (file source)", "buildkit step\n", LogTypeBuild, "buildkit step\n"},
	}
	for _, c := range cases {
		if got := canonicalHistoryMessage(c.in, c.logType); got != c.want {
			t.Errorf("%s: canonicalHistoryMessage(%q, %q) = %q, want %q", c.name, c.in, c.logType, got, c.want)
		}
	}
}

// The filed shape: three cron executions stored WITH the transport LF must read
// back as three canonical records (not six on live overlap), while a build
// stream in the same response keeps its framing untouched.
func TestParseLokiStreamsCanonicalizesContainerFramingExceptBuild(t *testing.T) {
	body := lokiResp(
		map[string]any{
			"stream": `{"app":"web","pod":"web-1","container":"app","type":"app"}`,
			"values": `[["1751673601000000000","qa-cron-success\n"],["1751673603000000000","kept trailing  \n"]]`,
		},
		map[string]any{
			"stream": `{"app":"web","pod":"bld-1","container":"buildkit","type":"build"}`,
			"values": `[["1751673602000000000","buildkit step\n"]]`,
		},
	)
	var lr lokiRangeResponse
	if err := decodeJSON(body, &lr); err != nil {
		t.Fatalf("decode: %v", err)
	}
	entries, err := parseLokiStreams(lr, LogQuery{App: "web", Limit: 100})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// oldest-first: app "qa-cron-success", build "buildkit step\n", app "kept trailing  ".
	want := []string{"qa-cron-success", "buildkit step\n", "kept trailing  "}
	if len(entries) != len(want) {
		t.Fatalf("want %d entries, got %d: %+v", len(want), len(entries), entries)
	}
	for i, w := range want {
		if entries[i].Message != w {
			t.Errorf("entry %d message = %q, want %q", i, entries[i].Message, w)
		}
	}
}

// The whole point of the fix: one emitted record derives ONE id and ONE message
// across the durable-history read (retained LF) and the live/fallback pod reader
// (bufio.Scanner). If the historical LF ever returns, this fails.
func TestHistoryAndLivePayloadAndIDConverge(t *testing.T) {
	const nanos = 1757222584824789480
	ts := time.Unix(0, nanos).UTC().Format(time.RFC3339Nano)

	body := lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-1","container":"app","type":"app"}`,
		"values": fmt.Sprintf(`[["%d","qa-cron-success\n"]]`, nanos),
	})
	var lr lokiRangeResponse
	if err := decodeJSON(body, &lr); err != nil {
		t.Fatalf("decode: %v", err)
	}
	hist, err := parseLokiStreams(lr, LogQuery{App: "web", Limit: 10})
	if err != nil || len(hist) != 1 {
		t.Fatalf("history parse: %+v (err %v)", hist, err)
	}
	// Live: the kubelet stream is "<rfc3339> <content>"; ScanLines already
	// stripped the LF before parseContainerLogLine ever sees the token.
	live := parseContainerLogLine("web", "web-1", core.AppContainer, LogTypeApp, ts+" qa-cron-success")

	if hist[0].Message != live.Message {
		t.Fatalf("message diverges: history %q vs live %q", hist[0].Message, live.Message)
	}
	if hist[0].Timestamp != live.Timestamp {
		t.Fatalf("timestamp diverges: history %q vs live %q", hist[0].Timestamp, live.Timestamp)
	}
	if logID(hist[0]) != logID(live) {
		t.Fatalf("log id diverges: history %q vs live %q", logID(hist[0]), logID(live))
	}
}

// w4/256: a 70,065-byte record came back whole from history but capped from
// live, so the dashboard keyed two rows for one record. History applies the
// live reader's cap — same bytes, same marker, same id — while below- and
// at-cap records stay byte-identical, and the cap holds for every log type.
func TestHistoryAndLiveConvergeAcrossTheMessageCap(t *testing.T) {
	const nanos = 1760177677536529519
	ts := time.Unix(0, nanos).UTC().Format(time.RFC3339Nano)
	payload := func(reps int) string {
		return `{"case":"qa-a176","pad":"` + strings.Repeat("雪🚀β|", reps) + `"}`
	}
	atCap := strings.Repeat("a", maxLogMessageBytes)
	for _, tc := range []struct {
		name, msg, logType string
		capped             bool
	}{
		{"short", `{"case":"qa-a176-short","text":"雪🚀β"}`, LogTypeApp, false},
		{"below", payload(5000), LogTypeApp, false},
		{"exactly at cap", atCap, LogTypeApp, false},
		{"above, split rune", payload(7000), LogTypeApp, true},
		{"above, build", payload(7000), LogTypeBuild, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.msg)
			if err != nil {
				t.Fatal(err)
			}
			body := lokiResp(map[string]any{
				"stream": fmt.Sprintf(`{"app":"web","pod":"web-1","container":"app","type":%q}`, tc.logType),
				"values": fmt.Sprintf(`[["%d",%s]]`, nanos, raw),
			})
			var lr lokiRangeResponse
			if err := decodeJSON(body, &lr); err != nil {
				t.Fatalf("decode: %v", err)
			}
			hist, err := parseLokiStreams(lr, LogQuery{App: "web", Limit: 10})
			if err != nil || len(hist) != 1 {
				t.Fatalf("history parse: %d entries (err %v)", len(hist), err)
			}
			live := parseContainerLogLine("web", "web-1", core.AppContainer, tc.logType, ts+" "+tc.msg)

			got := hist[0].Message
			if got != live.Message || logID(hist[0]) != logID(live) {
				t.Fatalf("history (%d bytes) and live (%d bytes) diverge", len(got), len(live.Message))
			}
			if !tc.capped {
				if got != tc.msg {
					t.Fatalf("under-cap message changed: %d bytes, want %d", len(got), len(tc.msg))
				}
				return
			}
			prefix, ok := strings.CutSuffix(got, " …[truncated]")
			if !ok || !utf8.ValidString(got) || len(prefix) > maxLogMessageBytes || !strings.HasPrefix(tc.msg, prefix) {
				t.Fatalf("capped message malformed: %d bytes, tail %q", len(got), got[max(0, len(got)-20):])
			}
		})
	}
}

// --- End-to-end over a fake Loki HTTP server ---

// fakeLoki captures the first and last request (path + query), and every
// request's query since reads was last cleared, and replies with body. A
// day-ordered discovery reads several days at once (readByDay), so the
// handler holds mu. A body with no build stream holds no build line, so a
// read of build streams (a type-less App read's build part, w6/m1163) is
// answered empty and not captured, as a store with no build would answer it.
// A body of label values is a store holding a line of each in every window:
// the read checking a listed value against the window's lines
// (lokiValuesInWindow) finds one, and is captured in checks alone.
type fakeLoki struct {
	srv         *httptest.Server
	mu          sync.Mutex
	firstValues url.Values
	lastValues  url.Values
	reads       []url.Values
	checks      []url.Values
	lastPath    string
	status      int
	body        string
}

// buildless is a fake store h that holds no build line: it answers every
// read with the same lines, so its read of build streams (a type-less App
// read's build part, w6/m1163) answers none, as a store with no build would.
func buildless(h LogHistorySource) LogHistorySource {
	return func(ctx context.Context, namespace string, q LogQuery) ([]LogEntry, error) {
		if slices.Equal(q.Types, []string{LogTypeBuild}) {
			return nil, nil
		}
		return h(ctx, namespace, q)
	}
}

// buildlessLoki is a fake Loki handler h that holds no build stream: a read
// of build streams answers none.
func buildlessLoki(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Query().Get("query"), `type="build"`) {
			h(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/query_range") {
			_, _ = w.Write([]byte(lokiResp()))
			return
		}
		_, _ = w.Write([]byte(`{"status":"success","data":[]}`))
	}
}

func newFakeLoki(body string) *fakeLoki {
	f := &fakeLoki{status: http.StatusOK, body: body}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if strings.Contains(r.URL.Query().Get("query"), `type="build"`) && !strings.Contains(f.body, `"type":"build"`) {
			buildlessLoki(nil)(w, r)
			return
		}
		if r.URL.Path == "/loki/api/v1/query_range" && f.status == http.StatusOK && strings.HasPrefix(f.body, `{"status":"success","data":[`) {
			f.checks = append(f.checks, r.URL.Query())
			_, _ = w.Write([]byte(lokiResp(map[string]any{"stream": `{"app":"web"}`, "values": `[["1751673601000000000","a line"]]`})))
			return
		}
		if f.firstValues == nil {
			f.firstValues = r.URL.Query()
		}
		f.lastValues = r.URL.Query()
		f.reads = append(f.reads, r.URL.Query())
		f.lastPath = r.URL.Path
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(f.body))
	}))
	return f
}

func TestLokiSourceRequestAndDecode(t *testing.T) {
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-1","container":"app"}`,
		"values": `[["1751673601000000000","hello"]]`,
	}))
	defer f.srv.Close()

	src := NewLokiSource(f.srv.URL, f.srv.Client())
	since := time.Date(2026, 7, 9, 10, 0, 0, 0, time.UTC)
	end := time.Date(2026, 7, 9, 11, 0, 0, 0, time.UTC)
	entries, err := src(context.Background(), "default", LogQuery{App: "web", Search: []string{"hel"}, Since: since, End: end, Limit: 50})
	if err != nil {
		t.Fatalf("source: %v", err)
	}
	if len(entries) != 1 || entries[0].Message != "hello" {
		t.Fatalf("want one decoded entry: %+v", entries)
	}

	// The first request pushed the filters/bounds/limit to Loki (real time range).
	got := f.firstValues
	if q := got.Get("query"); q != `{namespace="default", app="web", container=~"app|"} |~ "(?i)hel"` {
		t.Errorf("query pushed to loki wrong: %s", q)
	}
	if got.Get("direction") != "backward" {
		t.Errorf("direction = %q, want backward", got.Get("direction"))
	}
	if got.Get("limit") != "1000" {
		t.Errorf("limit = %q, want 1000", got.Get("limit"))
	}
	// The inclusive End shifts the first hour slice by 1ns, so the window's
	// start is read by the last request.
	if s, _ := strconv.ParseInt(f.lastValues.Get("start"), 10, 64); s != since.UnixNano() {
		t.Errorf("start = %q, want %d", got.Get("start"), since.UnixNano())
	}
	// Loki's end is exclusive; a caller's End is inclusive (w8/043).
	if e, _ := strconv.ParseInt(got.Get("end"), 10, 64); e != end.UnixNano()+1 {
		t.Errorf("end = %q, want %d", got.Get("end"), end.UnixNano()+1)
	}
}

func TestLokiSourceAppliesUnicodeTextSearchLocally(t *testing.T) {
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-1","container":"app"}`,
		"values": `[["1751673601000000000","QA CAFÉ Ελληνικά"],["1751673602000000000","QA café ελληνικά"],["1751673603000000000","QA lambda λ"],["1751673604000000000","QA plain"]]`,
	}))
	defer f.srv.Close()

	src := NewLokiSource(f.srv.URL, f.srv.Client())
	entries, err := src(context.Background(), "default", LogQuery{App: "web", Search: []string{"ι"}, Limit: 100})
	if err != nil {
		t.Fatalf("source: %v", err)
	}
	var msgs []string
	for _, e := range entries {
		msgs = append(msgs, e.Message)
	}
	if fmt.Sprint(msgs) != "[QA CAFÉ Ελληνικά QA café ελληνικά]" {
		t.Fatalf("messages = %v", msgs)
	}
	if strings.Contains(f.lastValues.Get("query"), " |~ ") {
		t.Fatalf("unicode text search must not use Loki regexp prefilter: %s", f.lastValues.Get("query"))
	}
}

// w8/m58 t007: a raw text search kept only matches from each fetch, so a full
// raw page with no match advanced coverage past the whole slice and skipped a
// stored match behind it (live sweep179: HTTP 200, logs [], hasMore false).
// This fake honors the requested start, end, limit and direction over one
// short interval, so the match sits inside the saturated slice.
func TestLokiSourceLocalTextSearchReachesMatchBehindRawPage(t *testing.T) {
	base := time.Now().Add(-30 * time.Minute).Truncate(time.Second)
	type line struct {
		ns  int64
		msg string
	}
	build := func(match string, newest bool) []line {
		var lines []line
		for i := 0; i < 1006; i++ {
			lines = append(lines, line{base.Add(time.Duration(i) * time.Millisecond).UnixNano(), fmt.Sprintf("filler-%04d", i)})
		}
		at := 0 // oldest: behind 1,005 newer lines for a backward read
		if newest {
			at = len(lines) - 1 // newest: behind 1,005 older lines for a forward read
		}
		lines[at].msg = match
		return lines
	}
	serve := func(lines []line, requests *[]url.Values) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			v := r.URL.Query()
			*requests = append(*requests, v)
			start, _ := strconv.ParseInt(v.Get("start"), 10, 64)
			end, _ := strconv.ParseInt(v.Get("end"), 10, 64)
			limit, _ := strconv.Atoi(v.Get("limit"))
			var in []line
			for _, l := range lines {
				if l.ns >= start && l.ns < end { // Loki: start inclusive, end exclusive
					in = append(in, l)
				}
			}
			if v.Get("direction") == "backward" && len(in) > limit {
				in = in[len(in)-limit:]
			} else if len(in) > limit {
				in = in[:limit]
			}
			var values []string
			for _, l := range in {
				values = append(values, fmt.Sprintf("[%q,%q]", strconv.FormatInt(l.ns, 10), l.msg))
			}
			_, _ = w.Write([]byte(lokiResp(map[string]any{"stream": `{"app":"web","pod":"web-1","container":"app"}`, "values": "[" + strings.Join(values, ",") + "]"})))
		}))
	}
	for _, tc := range []struct {
		name, match, term string
		direction         string
		mode              string
	}{
		{"ascii backward raw", "QA179 marker", "QA179", DirectionBackward, ""},
		{"ascii forward raw", "QA179 marker", "QA179", DirectionForward, ""},
		{"unicode backward raw", "older CAFÉ Ελληνικά", "ι", DirectionBackward, ""},
		{"unicode forward raw", "older CAFÉ Ελληνικά", "ι", DirectionForward, ""},
		{"ascii backward display", "QA179 marker", "QA179", DirectionBackward, TextModeDisplay},
		{"ascii forward display", "QA179 marker", "QA179", DirectionForward, TextModeDisplay},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := build(tc.match, tc.direction == DirectionForward)
			var requests []url.Values
			srv := serve(lines, &requests)
			defer srv.Close()
			q := LogQuery{App: "web", Search: []string{tc.term}, Direction: tc.direction, TextMode: tc.mode, Limit: 100}
			entries, err := NewLokiSource(srv.URL, srv.Client())(context.Background(), "default", q)
			if err != nil {
				t.Fatalf("source: %v", err)
			}
			if len(entries) != 1 || entries[0].Message != tc.match {
				t.Fatalf("entries = %+v after %d requests, want the one match behind the full raw page", entries, len(requests))
			}

			// An inclusive End on the match's exact nanosecond still reaches it.
			at := lines[0]
			if tc.direction == DirectionForward {
				at = lines[len(lines)-1]
			}
			q.End = time.Unix(0, at.ns).UTC()
			if tc.direction == DirectionForward {
				q.Since = time.Unix(0, lines[0].ns).UTC()
			}
			entries, err = NewLokiSource(srv.URL, srv.Client())(context.Background(), "default", q)
			if err != nil || len(entries) != 1 || entries[0].Message != tc.match {
				t.Fatalf("end-bound control = %+v, %v; want the match", entries, err)
			}
		})
	}
}

func TestLokiSourceDownSurfacesError(t *testing.T) {
	// Loki returning 5xx is surfaced (no silent empty page), like Prometheus.
	f := newFakeLoki("boom")
	f.status = http.StatusServiceUnavailable
	defer f.srv.Close()
	src := NewLokiSource(f.srv.URL, f.srv.Client())
	if _, err := src(context.Background(), "default", LogQuery{App: "web", Limit: 20}); err == nil {
		t.Error("loki 503 should surface an error")
	}

	// Unreachable endpoint also errors rather than hanging or faking data.
	src2 := NewLokiSource("http://127.0.0.1:0", &http.Client{Timeout: time.Second})
	if _, err := src2(context.Background(), "default", LogQuery{App: "web", Limit: 20}); err == nil {
		t.Error("unreachable loki should surface an error")
	}
}

// --- Service routing: History set => QueryLogs reads Loki, not pods ---

func TestQueryLogsRoutesToHistory(t *testing.T) {
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-9","container":"app"}`,
		"values": `[["1751673601000000000","from loki history"]]`,
	}))
	defer f.srv.Close()

	// PodLogs is deliberately a different line: proving the read came from Loki.
	svc := newService(map[string][]string{webInst: {"2026-07-05T00:00:01Z from live pod"}},
		sampleApp("web"), podFor("web", webInst))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())

	entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "web"})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	if len(entries) != 1 || entries[0].Message != "from loki history" {
		t.Fatalf("QueryLogs should read Loki history, got %+v", entries)
	}
	// Limit still clamps to Render's default (20) via normalized() before the call.
	if got := f.lastValues.Get("limit"); got != strconv.Itoa(defaultLogLimit) {
		t.Errorf("limit not clamped to default: %q", got)
	}
}

// A Postgres's history is read by its database label alone, so the lines the
// shipper stores as type app since w6/326 and those it stored as type postgres
// before are both read, and both as Render's type app; a type filter naming
// app reads them as no type filter does.
func TestManagedPostgresHistoryIsDatabaseScoped(t *testing.T) {
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"database":"` + postgresID + `","pod":"` + postgresID + `-1","container":"postgres","type":"postgres"}`,
		"values": `[["1751673601000000000","duration: 2100 ms statement: select 1"]]`,
	}, map[string]any{
		"stream": `{"database":"` + postgresID + `","pod":"` + postgresID + `-1","container":"postgres","type":"app"}`,
		"values": `[["1751673602000000000","duration: 2200 ms statement: select 2"]]`,
	}))
	defer f.srv.Close()

	svc := newService(nil, sampleDatabase(postgresID))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())
	for _, types := range [][]string{nil, {LogTypeApp}, {LogTypeApp, LogTypeRequest}} {
		entries, err := svc.QueryLogs(context.Background(), LogQuery{App: postgresID, Types: types, Search: []string{"select"}})
		if err != nil || len(entries) != 2 {
			t.Fatalf("type %v: Postgres history = %+v, err=%v", types, entries, err)
		}
		if got := f.lastValues.Get("query"); got != `{namespace="default", database=~"`+postgresID+`(-r-[0-9a-f]{10})?"} |~ "(?i)select"` {
			t.Fatalf("type %v: Postgres selector = %q", types, got)
		}
		for _, e := range entries {
			if e.Labels["service"] != postgresID || e.Labels[LabelType] != LogTypeApp {
				t.Fatalf("type %v: Postgres entry attribution = %+v", types, e.Labels)
			}
		}
	}

	// A request filter reads none of its lines, as on Render (w6/333), and
	// never widens the datastore selector: the store is not read at all.
	f.lastValues = nil
	if entries, err := svc.QueryLogs(context.Background(), LogQuery{App: postgresID, Method: []string{"GET"}}); err != nil || len(entries) != 0 || f.lastValues != nil {
		t.Fatalf("Postgres method filter = %+v, %v (store read %v), want no line", entries, err, f.lastValues)
	}
}

// w7/m28: type=build with the store routes to Loki with type="build" selector;
// without the store it returns ErrLogStoreUnavailable (not a silent empty).
func TestQueryLogsBuildType(t *testing.T) {
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"bld-web-gen-7-abc","container":"buildkitd","type":"build"}`,
		"values": `[["1751673601000000000","Step 1/4 : FROM alpine"]]`,
	}))
	defer f.srv.Close()

	svc := newService(map[string][]string{webInst: {"2026-07-05T00:00:01Z not this"}},
		sampleApp("web"), podFor("web", webInst))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())

	entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}})
	if err != nil {
		t.Fatalf("QueryLogs type=build with store: %v", err)
	}
	if len(entries) != 1 || entries[0].Message != "Step 1/4 : FROM alpine" {
		t.Fatalf("want one build log entry, got %+v", entries)
	}
	if entries[0].Labels["type"] != LogTypeBuild {
		t.Errorf("entry label type = %q, want %q", entries[0].Labels["type"], LogTypeBuild)
	}
	// The Loki query used the type="build" selector.
	if q := f.lastValues.Get("query"); q != `{namespace="default", app="web", app_id=~"web|", type="build"}` {
		t.Errorf("Loki query wrong: %s", q)
	}

	// Without the store: type=build => ErrLogStoreUnavailable (never silent empty).
	svcNoDB := newService(map[string][]string{webInst: {"2026-07-05T00:00:01Z hi"}},
		sampleApp("web"), podFor("web", webInst))
	_, err = svcNoDB.QueryLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}})
	if !errors.Is(err, core.ErrLogStoreUnavailable) {
		t.Errorf("type=build without store => ErrLogStoreUnavailable, got %v", err)
	}
}

func TestLogsAvailableWithHistoryOnly(t *testing.T) {
	// History wired but PodLogs nil: the read verbs are available (not 503) and
	// serve from Loki — a Loki-only deployment is valid.
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-1","container":"app"}`,
		"values": `[["1751673601000000000","hi"]]`,
	}))
	defer f.srv.Close()
	cl := fakeClientWith(sampleApp("web"), podFor("web", "web-1"))
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, History: NewLokiSource(f.srv.URL, f.srv.Client())}

	if _, err := svc.QueryLogs(context.Background(), LogQuery{App: "web"}); err != nil {
		t.Errorf("QueryLogs with History-only should succeed, got %v", err)
	}
	if _, err := svc.Logs(context.Background(), "web", 0); err != nil {
		t.Errorf("Logs with History-only should succeed, got %v", err)
	}
}

func TestLogsUnavailableWithNeitherSource(t *testing.T) {
	cl := fakeClientWith(sampleApp("web"))
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}} // no History, no PodLogs
	if _, err := svc.QueryLogs(context.Background(), LogQuery{App: "web"}); !errors.Is(err, core.ErrLogsUnavailable) {
		t.Errorf("neither source => ErrLogsUnavailable, got %v", err)
	}
}

// --- Cardinality guard ---

// `path` (and `host`) are unbounded per request: promoting either to a Loki label
// would multiply streams per App without bound — a cardinality incident, and the
// exact regression this test exists to catch. They must appear only after the
// selector's closing brace, as line filters.
func TestPathAndHostNeverBecomeLabels(t *testing.T) {
	q := LogQuery{
		App:   "web",
		Types: []string{LogTypeRequest},
		Path:  []string{"/a/very/specific/path"},
		Host:  []string{"web.onbex.co"},
	}
	selector := lokiSelectorFor("default", q)
	for _, unbounded := range []string{"/a/very/specific/path", "web.onbex.co", "request_path", "request_host"} {
		if strings.Contains(selector, unbounded) {
			t.Errorf("%q must not appear in the stream selector (cardinality): %s", unbounded, selector)
		}
	}
	// …but the full query does filter on them, after the selector.
	full := lokiQueryFor("default", q)
	body := strings.TrimPrefix(full, selector)
	if !strings.Contains(body, "/a/very/specific/path") || !strings.Contains(body, `web\\.onbex\\.co`) {
		t.Errorf("path/host must still be honored as line filters: %s", full)
	}
	// The discovery API is selector-only, so it can never carry them either.
	if strings.Contains(lokiSelectorFor("default", q), "|") {
		t.Errorf("the label-values selector must carry no line pipeline: %s", selector)
	}
}

// w6/239: Render's logging docs give `path:api/resource/*/subresource` as a
// working search example. Because Traefik logs RequestPath with a leading `/`,
// non-regex path values without a leading `/` or `*` normalize as `/`-prefixed
// while slash-prefixed, leading-`*`, and `/regex/` values stay unchanged. Each
// compares without case, and a regex is of the whole path (w6/540).
func TestPathFilterLeadingSlashNormalization(t *testing.T) {
	prefix := `{namespace="default", app="web", type="request"} | json request_path="RequestPath", request_host="RequestHost" | `
	for _, tc := range []struct {
		name   string
		paths  []string
		negate bool
		want   string
		match  []string
		reject []string
	}{
		{
			name:   "Render documented wildcard example without leading slash",
			paths:  []string{"api/resource/*/subresource"},
			want:   `request_path=~"(?i)^(/api/resource/.*/subresource)$"`,
			match:  []string{"/api/resource/42/subresource", "/api/resource/a/b/subresource"},
			reject: []string{"/v1/api/resource/42/subresource", "/api/resource/42/subresource/extra"},
		},
		{
			name:   "slashless literal matches slash-prefixed path",
			paths:  []string{"api/orders"},
			want:   `request_path=~"(?i)^(/api/orders)$"`,
			match:  []string{"/api/orders", "/API/Orders"},
			reject: []string{"/api/orders/1", "/v2/api/orders"},
		},
		{
			name:   "slash-prefixed literal and wildcard stay unchanged",
			paths:  []string{"/api/*"},
			want:   `request_path=~"(?i)^(/api/.*)$"`,
			match:  []string{"/api/orders", "/api/"},
			reject: []string{"/v1/api/orders"},
		},
		{
			name:   "a regex is of the whole path",
			paths:  []string{"/.api.(v[12]|x).*/"},
			want:   `request_path=~"(?i)^(/\\.api\\.\\(v\\[12\\]\\|x\\)\\.\\*/|(?:.api.(v[12]|x).*))$"`,
			match:  []string{"/api/v1/orders", "/API/x"},
			reject: []string{"/v1/api/v1", "/api/v3"},
		},
		{
			name:   "a path between slashes is that path as well as a regex",
			paths:  []string{"/api/"},
			want:   `request_path=~"(?i)^(/api/|(?:api))$"`,
			match:  []string{"/api/"},
			reject: []string{"/api/orders", "/v1/api", "/api"},
		},
		{
			name:   "a wildcard alone is every path and no line without one",
			paths:  []string{"**"},
			want:   `request_path=~"^(/.*.*)$"`,
			match:  []string{"/", "/a/b"},
			reject: []string{""},
		},
		{
			name:   "a path without letters needs no regex",
			paths:  []string{"/"},
			want:   `request_path="/"`,
			match:  []string{"/"},
			reject: []string{"/a"},
		},
		{
			name:   "slashless literal with trailing slash is not promoted to regex",
			paths:  []string{"api/"},
			want:   `request_path=~"(?i)^(/api/)$"`,
			match:  []string{"/api/"},
			reject: []string{"/api", "/v1/api/orders"},
		},
		{
			name:   "slashless wildcard with trailing slash is not promoted to regex",
			paths:  []string{"api/*/"},
			want:   `request_path=~"(?i)^(/api/.*/)$"`,
			match:  []string{"/api/42/", "/api/a/b/"},
			reject: []string{"/api/42", "/v1/api/42/"},
		},
		{
			name:   "slashless literal with regex metachar and trailing slash stays literal",
			paths:  []string{"api(/"},
			want:   `request_path=~"(?i)^(/api\\(/)$"`,
			match:  []string{"/api(/"},
			reject: []string{"/api/"},
		},
		{
			name:   "leading wildcard keeps matching root-level and nested paths",
			paths:  []string{"*/subresource"},
			want:   `request_path=~"(?i)^(.*/subresource)$"`,
			match:  []string{"/subresource", "/api/resource/42/subresource"},
			reject: []string{"/subresource/extra"},
		},
		{
			name:   "multi-value OR mixes slashless, slash-prefixed, and regex",
			paths:  []string{"api/orders", "/healthz", "/.v[0-9].*/"},
			want:   `request_path=~"(?i)^(/api/orders|/healthz|/\\.v\\[0-9\\]\\.\\*/|(?:.v[0-9].*))$"`,
			match:  []string{"/api/orders", "/healthz", "/v2/items"},
			reject: []string{"/other"},
		},
		{
			name:   "negated slashless literal",
			paths:  []string{"api/orders"},
			negate: true,
			want:   `request_path!~"(?i)^(/api/orders)$"`,
		},
		{
			name:   "negated slashless wildcard",
			paths:  []string{"api/resource/*/subresource"},
			negate: true,
			want:   `request_path!~"(?i)^(/api/resource/.*/subresource)$"`,
		},
		{
			name:   "negated slashless literal with trailing slash",
			paths:  []string{"api/"},
			negate: true,
			want:   `request_path!~"(?i)^(/api/)$"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := LogQuery{App: "web", Types: []string{LogTypeRequest}, Path: tc.paths}
			if tc.negate {
				q.negated = []string{LabelPath}
			}
			got := lokiQueryFor("default", q.normalized())
			if got != prefix+tc.want {
				t.Fatalf("lokiQueryFor:\n got %s\nwant %s", got, prefix+tc.want)
			}
			if len(tc.match) == 0 && len(tc.reject) == 0 {
				return
			}
			var matchFn func(string) bool
			if rhs, ok := strings.CutPrefix(tc.want, `request_path=`); ok {
				if pat, isRe := strings.CutPrefix(rhs, "~"); isRe {
					unquoted, err := strconv.Unquote(pat)
					if err != nil {
						t.Fatalf("unquote regex %s: %v", pat, err)
					}
					re := regexp.MustCompile(unquoted)
					matchFn = re.MatchString
				} else {
					lit, err := strconv.Unquote(rhs)
					if err != nil {
						t.Fatalf("unquote literal %s: %v", rhs, err)
					}
					matchFn = func(s string) bool { return s == lit }
				}
			}
			for _, p := range tc.match {
				if !matchFn(p) {
					t.Errorf("%s should match %q", tc.want, p)
				}
			}
			for _, p := range tc.reject {
				if matchFn(p) {
					t.Errorf("%s should not match %q", tc.want, p)
				}
			}
		})
	}
}

func TestLokiPathWithoutLeadingSlashMatchesRequestLines(t *testing.T) {
	now := time.Now().UTC()
	records := []struct {
		id, path string
	}{
		{"r1", "/api/resource/42/subresource"},
		{"r2", "/v1/api/resource/42/subresource"},
		{"r3", "/api/orders"},
		{"r4", "/api/"},
		{"r5", "/subresource"},
	}
	var streams []fakeStream
	for i, r := range records {
		line, _ := json.Marshal(map[string]any{"RequestHost": "web.onbex.co", "RequestPath": r.path, "request_Rndr-Id": r.id})
		msg := string(line)
		streams = append(streams, fakeStream{
			labels: map[string]string{"namespace": "default", "app": "web", "type": LogTypeRequest, "method": "GET", "status": "200", "level": "info"},
			stamps: []int64{now.Add(time.Duration(i-30) * time.Second).UnixNano()},
			text:   func(int64) string { return msg },
		})
	}
	f := newFrontendLoki(t, streams...)
	src := NewLokiSource(f.srv.URL, f.srv.Client())
	for _, tc := range []struct {
		paths []string
		want  []string
	}{
		{[]string{"api/resource/*/subresource"}, []string{"r1"}},
		{[]string{"api/orders"}, []string{"r3"}},
		{[]string{"api/"}, []string{"r4"}},
		{[]string{"*/subresource"}, []string{"r1", "r2", "r5"}},
	} {
		entries, err := src(context.Background(), "default", LogQuery{
			App: "web", Types: []string{LogTypeRequest}, Path: tc.paths,
			Since: now.Add(-time.Minute), End: now.Add(time.Second), Limit: 20,
		}.normalized())
		if err != nil {
			t.Fatalf("Path=%v: %v", tc.paths, err)
		}
		var got []string
		for _, e := range entries {
			for _, r := range records {
				if strings.Contains(e.Message, `requestID="`+r.id+`"`) {
					got = append(got, r.id)
				}
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("Path=%v matched %v, want %v", tc.paths, got, tc.want)
		}
	}
}

// --- Direction: which end of the window `limit` keeps ---

func TestDirectionSelectsWhichLinesSurvive(t *testing.T) {
	body := lokiResp(map[string]any{
		"stream": `{"app":"web","pod":"web-1","container":"app"}`,
		"values": `[["1751673603000000000","c"],["1751673602000000000","b"],["1751673601000000000","a"]]`,
	})
	var lr lokiRangeResponse
	_ = decodeJSON(body, &lr)

	// forward => the OLDEST 2 of the window; backward (default) => the newest 2.
	fwd, err := parseLokiStreams(lr, LogQuery{App: "web", Limit: 2, Direction: DirectionForward})
	if err != nil || len(fwd) != 2 || fwd[0].Message != "a" || fwd[1].Message != "b" {
		t.Fatalf("forward should keep the oldest 2 [a b], got %+v (err %v)", fwd, err)
	}
	back, err := parseLokiStreams(lr, LogQuery{App: "web", Limit: 2, Direction: DirectionBackward})
	if err != nil || len(back) != 2 || back[0].Message != "b" || back[1].Message != "c" {
		t.Fatalf("backward should keep the newest 2 [b c], got %+v (err %v)", back, err)
	}
	// Either way the slice stays oldest-first — direction picks lines, not order.
	if fwd[0].Timestamp > fwd[1].Timestamp || back[0].Timestamp > back[1].Timestamp {
		t.Error("entries must stay oldest-first regardless of direction")
	}
}

// --- Request-line labels: the split is truthful on the wire ---

func TestRequestStreamLabelsRenderTruthfully(t *testing.T) {
	body := lokiResp(map[string]any{
		"stream": `{"app":"web","type":"request","method":"GET","status":"200"}`,
		"values": `[["1751673601000000000","{\"RequestPath\":\"/\",\"DownstreamStatus\":200}"]]`,
	})
	var lr lokiRangeResponse
	_ = decodeJSON(body, &lr)
	entries, err := parseLokiStreams(lr, LogQuery{App: "web", Limit: 10})
	if err != nil || len(entries) != 1 {
		t.Fatalf("parse: %v %+v", err, entries)
	}
	got := entries[0].Labels
	if got[LabelType] != LogTypeRequest || got[LabelMethod] != "GET" || got[LabelStatusCode] != "200" {
		t.Errorf("request line must carry type/method/statusCode: %+v", got)
	}
	// A request line came from the edge, not a replica: no instance/container is
	// invented for it.
	if _, ok := got["instance"]; ok {
		t.Errorf("request line must not claim an instance: %+v", got)
	}
	if _, ok := got["container"]; ok {
		t.Errorf("request line must not claim a container: %+v", got)
	}
	// The REST projection reports the truthful type, not a hardcoded "app".
	if rl := toRenderLog(entries[0]); rl.Labels[len(rl.Labels)-1].Name != LabelType || rl.Labels[len(rl.Labels)-1].Value != LogTypeRequest {
		t.Errorf("REST log line type label wrong: %+v", rl.Labels)
	}
}

// --- Label-value discovery ---

func TestLogLabelValuesScopedToTheService(t *testing.T) {
	f := newFakeLoki(`{"status":"success","data":["request","app"]}`)
	defer f.srv.Close()

	svc := &Service{
		Base:        &core.Base{Client: fakeClientWith(sampleApp("web"), sampleApp("other")), Namespace: "default"},
		History:     NewLokiSource(f.srv.URL, f.srv.Client()),
		LabelValues: NewLokiLabelValuesSource(f.srv.URL, f.srv.Client()),
	}

	values, err := svc.LogLabelValues(context.Background(), LabelType, LogQuery{App: "web"})
	if err != nil {
		t.Fatalf("LogLabelValues: %v", err)
	}
	if !slices.Equal(values, []string{LogTypeApp, LogTypeRequest}) {
		t.Errorf("values = %v", values)
	}
	// TENANCY: the label-values call is scoped to the requested App's streams, so
	// service B's pods/types can never surface in service A's discovery. An
	// unscoped query here would enumerate the whole store.
	q := f.lastValues.Get("query")
	if !strings.Contains(q, `app="web"`) || !strings.Contains(q, `namespace="default"`) {
		t.Errorf("discovery must be scoped to the App's streams, got %q", q)
	}
	if strings.Contains(q, "other") {
		t.Errorf("another service must never appear in the selector: %q", q)
	}

	// Render's label names map onto the store's: statusCode -> status, instance -> pod.
	if _, err := svc.LogLabelValues(context.Background(), LabelStatusCode, LogQuery{App: "web"}); err != nil {
		t.Fatalf("statusCode discovery: %v", err)
	}
	if path := f.lastPath; !strings.Contains(path, "/label/status/values") {
		t.Errorf("statusCode must discover the store's `status` label, got %s", path)
	}
	if _, err := svc.LogLabelValues(context.Background(), LabelInstance, LogQuery{App: "web"}); err != nil {
		t.Fatalf("instance discovery: %v", err)
	}
	if path := f.lastPath; !strings.Contains(path, "/label/pod/values") {
		t.Errorf("instance must discover the store's `pod` label, got %s", path)
	}

	// An unknown label is a bad request naming it — not an empty list, which would
	// read as "this service has no such values".
	if _, err := svc.LogLabelValues(context.Background(), "bogus", LogQuery{App: "web"}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("unknown label => ErrBadRequest, got %v", err)
	}
}

// With no store wired, every label of an App whose values the lines carry is
// refused honestly rather than answered with an empty list or a guess: `host`
// too, which is read from the request lines (w4/m883), not made up from the
// App's own URLs. `level` and `method` need no store: they answer Render's
// fixed lists, in its order (w6/344).
func TestLogLabelValuesNeedTheStore(t *testing.T) {
	app := sampleApp("web")
	app.Status.URLs = []string{"https://web.onbex.co/"}
	svc := &Service{Base: &core.Base{Client: fakeClientWith(app), Namespace: "default"}}
	for _, label := range []string{LabelHost, LabelType, LabelStatusCode, LabelInstance} {
		if got, err := svc.LogLabelValues(context.Background(), label, LogQuery{App: "web"}); !errors.Is(err, core.ErrLogStoreUnavailable) {
			t.Errorf("%s discovery without the store = %v, %v; want ErrLogStoreUnavailable", label, got, err)
		}
	}
	for label, want := range map[string][]string{LabelLevel: renderLevels, LabelMethod: renderMethods} {
		if got, err := svc.LogLabelValues(context.Background(), label, LogQuery{App: "web"}); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s discovery without the store = %v, %v; want Render's list %v", label, got, err, want)
		}
	}
}

// --- Fallback mode: refuse what the pod-log path cannot honor ---

func TestFallbackRefusesStoreOnlyFilters(t *testing.T) {
	svc := newService(map[string][]string{webInst: {"2026-07-05T00:00:01Z hi"}},
		sampleApp("web"), podFor("web", webInst))

	for name, q := range map[string]LogQuery{
		"level":      {App: "web", Level: []string{"error"}},
		"statusCode": {App: "web", StatusCode: []string{"500"}},
		"method":     {App: "web", Method: []string{"GET"}},
		"path":       {App: "web", Path: []string{"/x"}},
		"host":       {App: "web", Host: []string{"web.onbex.co"}},
	} {
		if _, err := svc.QueryLogs(context.Background(), q); !errors.Is(err, core.ErrLogStoreUnavailable) {
			t.Errorf("%s without the store => ErrLogStoreUnavailable, got %v", name, err)
		}
		// The live tail routes request filters to request lines (w8/m147), whose
		// only producer is the store poll: without a store it is unavailable,
		// as a type=request tail is. `level` is the pod producer's, below.
		if name == "level" {
			continue
		}
		if err := svc.FollowLogs(context.Background(), q, func(LogEntry) error { return nil }); !errors.Is(err, core.ErrLogStoreUnavailable) {
			t.Errorf("%s on the tail without the store => ErrLogStoreUnavailable, got %v", name, err)
		}
		// Over app lines alone, a request filter is the caller's error, not the
		// store's: the 400 names it.
		q.Types = []string{LogTypeApp}
		err := svc.FollowLogs(context.Background(), q, func(LogEntry) error { return nil })
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), name) {
			t.Errorf("type=app + %s on the tail => a 400 naming %s, got %v", name, name, err)
		}
	}

	// Request logs differ from the filters above since w4/m237: the stream
	// has a store producer for them, so without a store the honest refusal is
	// ErrLogStoreUnavailable — on the query AND the tail.
	requestOnly := LogQuery{App: "web", Types: []string{LogTypeRequest}}
	if _, err := svc.QueryLogs(context.Background(), requestOnly); !errors.Is(err, core.ErrLogStoreUnavailable) {
		t.Errorf("request without the store => ErrLogStoreUnavailable, got %v", err)
	}
	if err := svc.FollowLogs(context.Background(), requestOnly, func(LogEntry) error { return nil }); !errors.Is(err, core.ErrLogStoreUnavailable) {
		t.Errorf("request on the tail without the store => ErrLogStoreUnavailable, got %v", err)
	}

	// type=build without the store is ErrLogStoreUnavailable (w7/m28 — same honesty rule as request).
	_, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}})
	if !errors.Is(err, core.ErrLogStoreUnavailable) {
		t.Errorf("type=build without store => ErrLogStoreUnavailable, got %v", err)
	}
}

// w8/m58: REST (the CLI), GraphQL (the dashboard) and MCP share one history
// path, so a raw Unicode search behind a full page of nonmatching lines
// returns the same two original messages on every adapter.
func TestRawUnicodeHistoryAgreesAcrossAdapters(t *testing.T) {
	base := time.Now().Add(-20 * time.Minute)
	type line struct {
		ns  int64
		msg string
	}
	lines := []line{{base.UnixNano(), "CAFÉ Ελληνικά"}, {base.Add(time.Millisecond).UnixNano(), "café ελληνικά"}}
	for i := 0; i < 1005; i++ {
		lines = append(lines, line{base.Add(time.Second + time.Duration(i)*time.Millisecond).UnixNano(), fmt.Sprintf("padding-%04d", i)})
	}
	loki := httptest.NewServer(buildlessLoki(func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		start, _ := strconv.ParseInt(v.Get("start"), 10, 64)
		end, _ := strconv.ParseInt(v.Get("end"), 10, 64)
		limit, _ := strconv.Atoi(v.Get("limit"))
		var in []string
		for _, l := range lines {
			if l.ns >= start && l.ns < end {
				in = append(in, fmt.Sprintf("[%q,%q]", strconv.FormatInt(l.ns, 10), l.msg))
			}
		}
		if len(in) > limit { // backward keeps the newest
			in = in[len(in)-limit:]
		}
		_, _ = w.Write([]byte(lokiResp(map[string]any{"stream": `{"app":"web","pod":"web-1","container":"app"}`, "values": "[" + strings.Join(in, ",") + "]"})))
	}))
	defer loki.Close()
	svc := newService(nil, sampleApp("web"), podFor("web", "web-1"))
	svc.History = NewLokiSource(loki.URL, loki.Client())
	want := []string{"café ελληνικά", "CAFÉ Ελληνικά"} // backward (default): newest first

	rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&text=%CE%B9&limit=100")
	var env renderLogList
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &env) != nil {
		t.Fatalf("REST => %d %s", rec.Code, rec.Body.String())
	}
	var restMsgs []string
	for _, l := range env.Logs {
		restMsgs = append(restMsgs, l.Message)
	}
	if !slices.Equal(restMsgs, want) || env.HasMore {
		t.Fatalf("REST messages = %q hasMore=%v, want %q", restMsgs, env.HasMore, want)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	rows := runQuery(t, schema, `{ logs(resource:"web", text:"ι", limit:100) { logs { message } } }`)["logs"].(map[string]any)["logs"].([]any)
	var gqlMsgs []string
	for _, row := range rows {
		gqlMsgs = append(gqlMsgs, row.(map[string]any)["message"].(string))
	}
	if !slices.Equal(gqlMsgs, want) {
		t.Fatalf("GraphQL messages = %q, want %q", gqlMsgs, want)
	}

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{"resource": []string{"web"}, "text": []string{"ι"}, "limit": 100}})
	if err != nil || result.IsError {
		t.Fatalf("MCP list_logs = %+v, %v", result, err)
	}
	text := result.Content[0].(*mcp.TextContent).Text
	for _, m := range want {
		if !strings.Contains(text, m) {
			t.Fatalf("MCP result lacks %q: %s", m, text)
		}
	}
	if strings.Contains(text, "padding-") {
		t.Fatalf("MCP returned nonmatching lines: %s", text)
	}
}
