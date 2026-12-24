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
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// w6/350: Render's live /v1/logs and /v1/logs/values start a read with no
// startTime seven days before the request, whatever its endTime, on a
// workspace that keeps 7 days of logs and one that keeps 14 (read live
// 2026-12-23). Its contract documents an hour (w5/197), but its MCP server
// sends no startTime of its own, so its list_logs and list_log_label_values
// read the same week. Every bex read on those surfaces does too, and GraphQL's
// beside them.

// week is how far back Render's omitted startTime lies.
const week = 7 * day

// defaultWindowAges are the fixture lines' ages: four inside the last seven
// days, one of them an hour short of its edge, and two outside it, one an
// hour past the edge.
var defaultWindowAges = []time.Duration{10 * time.Minute, 3 * time.Hour, 3 * day, week - time.Hour, week + time.Hour, 10 * day}

// agesSince are the fixture ages, in minutes, a read with no startTime returns
// when its endTime lies endAge back: those inside [now-week, end].
func agesSince(endAge time.Duration) []int {
	var out []int
	for _, age := range defaultWindowAges {
		if age >= endAge && age < week {
			out = append(out, int(age/time.Minute))
		}
	}
	return out
}

// minutesOld reads a line's age in whole minutes back from its timestamp.
func minutesOld(t *testing.T, now time.Time, stamp string) int {
	t.Helper()
	ts, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		t.Fatalf("timestamp %q: %v", stamp, err)
	}
	return int(now.Sub(ts).Round(time.Minute) / time.Minute)
}

// ageLabel names a fixture line by its age in minutes.
func ageLabel(minutes int) string { return fmt.Sprintf("m%05d", minutes) }

// ageLabelLoki answers Loki's label-values API with one value per fixture
// line on a UTC day the requested [start, end) touches, as Loki's 24-hour
// index lists them (onIndexDay), named by its age (ageLabel), so a discovery
// shows exactly which days the window reached.
func ageLabelLoki(t *testing.T, now time.Time) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(buildlessLoki(func(w http.ResponseWriter, r *http.Request) {
		start, _ := strconv.ParseInt(r.URL.Query().Get("start"), 10, 64)
		end, _ := strconv.ParseInt(r.URL.Query().Get("end"), 10, 64)
		values := []string{}
		for _, age := range defaultWindowAges {
			if onIndexDay(now.Add(-age).UnixNano(), start, end) {
				values = append(values, ageLabel(int(age/time.Minute)))
			}
		}
		body, _ := json.Marshal(map[string]any{"status": "success", "data": values})
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// pagedRead is what one surface answered a logs read without a startTime.
type pagedRead struct {
	stamps        []string
	nextStartTime string
	hasMore       bool
}

// readWithoutAStart reads web's logs with no startTime on REST, GraphQL and
// MCP, up to end when it is set.
func readWithoutAStart(t *testing.T, svc *Service, end string) map[string]pagedRead {
	t.Helper()
	out := map[string]pagedRead{}

	path, gqlEnd, mcpArgs := "/v1/logs?resource=web&limit=100", "", map[string]any{"resource": []string{"web"}, "limit": 100}
	if end != "" {
		path += "&endTime=" + url.QueryEscape(end)
		gqlEnd = fmt.Sprintf(", endTime:%q", end)
		mcpArgs["endTime"] = end
	}
	env := decodeLogList(t, serveREST(svc, http.MethodGet, path))
	read := pagedRead{nextStartTime: env.NextStartTime, hasMore: env.HasMore}
	for _, l := range env.Logs {
		read.stamps = append(read.stamps, l.Timestamp)
	}
	out["REST /v1/logs"] = read

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	data := runQuery(t, schema, `{ logs(resource:"web", limit:100`+gqlEnd+`) { hasMore nextStartTime logs { timestamp } } }`)
	page := data["logs"].(map[string]any)
	read = pagedRead{nextStartTime: page["nextStartTime"].(string), hasMore: page["hasMore"].(bool)}
	for _, row := range page["logs"].([]any) {
		read.stamps = append(read.stamps, row.(map[string]any)["timestamp"].(string))
	}
	out["GraphQL logs"] = read

	res, err := mcpLogsClient(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: mcpArgs})
	if err != nil || res.IsError {
		t.Fatalf("MCP list_logs = %+v, %v", res, err)
	}
	var list renderLogList
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &list); err != nil {
		t.Fatal(err)
	}
	read = pagedRead{nextStartTime: list.NextStartTime, hasMore: list.HasMore}
	for _, l := range list.Logs {
		read.stamps = append(read.stamps, l.Timestamp)
	}
	out["MCP list_logs"] = read
	return out
}

// valuesWithoutAStart reads web's `type` values with no startTime on REST,
// GraphQL and MCP, up to end when it is set: a label the store answers
// (`level` answers Render's fixed list without a read, w6/344).
func valuesWithoutAStart(t *testing.T, svc *Service, end string) map[string][]string {
	t.Helper()
	out := map[string][]string{}

	path, gqlEnd, mcpArgs := "/v1/logs/values?resource=web&label=type&limit=100", "", map[string]any{"resource": []string{"web"}, "label": "type"}
	if end != "" {
		path += "&endTime=" + url.QueryEscape(end)
		gqlEnd = fmt.Sprintf(", endTime:%q", end)
		mcpArgs["endTime"] = end
	}
	rec := serveREST(svc, http.MethodGet, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST /v1/logs/values = %d %s", rec.Code, rec.Body.String())
	}
	var values []string
	if err := json.Unmarshal(rec.Body.Bytes(), &values); err != nil {
		t.Fatal(err)
	}
	out["REST /v1/logs/values"] = values

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	values = nil
	for _, v := range runQuery(t, schema, `{ logLabelValues(resource:"web", label:"type"`+gqlEnd+`) }`)["logLabelValues"].([]any) {
		values = append(values, v.(string))
	}
	out["GraphQL logLabelValues"] = values

	res, err := mcpLogsClient(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_log_label_values", Arguments: mcpArgs})
	if err != nil || res.IsError {
		t.Fatalf("MCP list_log_label_values = %+v, %v", res, err)
	}
	values = nil
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &values); err != nil {
		t.Fatal(err)
	}
	out["MCP list_log_label_values"] = values
	return out
}

// checkLastWeek fails unless every surface returned exactly the lines of
// want's ages, as one complete page whose nextStartTime is seven days before
// the read, whatever its endTime.
func checkLastWeek(t *testing.T, before time.Time, reads map[string]pagedRead, want []int) {
	t.Helper()
	after := time.Now()
	for surface, read := range reads {
		var ages []int
		for _, s := range read.stamps {
			ages = append(ages, minutesOld(t, before, s))
		}
		slices.Sort(ages)
		if !slices.Equal(ages, want) {
			t.Errorf("%s without a startTime read lines %v minutes old, want %v", surface, ages, want)
		}
		if read.hasMore {
			t.Errorf("%s: hasMore = true, want the week read whole", surface)
		}
		start, err := time.Parse(time.RFC3339Nano, read.nextStartTime)
		if err != nil || start.Before(before.Add(-week)) || start.After(after.Add(-week)) {
			t.Errorf("%s: nextStartTime = %q, want seven days before now", surface, read.nextStartTime)
		}
	}
}

func TestEveryRenderSurfaceReadsTheLastWeekWithoutAStart(t *testing.T) {
	now := time.Now()
	stamps := make([]time.Time, len(defaultWindowAges))
	for i, age := range defaultWindowAges {
		stamps[i] = now.Add(-age)
	}
	store := exclusiveEndLoki(t, stamps)
	t.Cleanup(store.Close)
	labels := ageLabelLoki(t, now)
	svc := newService(nil, sampleApp("web"))
	svc.History = buildless(NewLokiSource(store.URL, store.Client()))
	svc.LabelValues = NewLokiLabelValuesSource(labels.URL, labels.Client())

	// With no endTime, and with one a day back: Render's nextStartTime is seven
	// days before the read either way, not a span before the end.
	for _, endAge := range []time.Duration{0, day} {
		end := ""
		if endAge > 0 {
			end = now.Add(-endAge).UTC().Format(time.RFC3339Nano)
		}
		want := agesSince(endAge)
		checkLastWeek(t, now, readWithoutAStart(t, svc, end), want)

		// A type read lists the whole UTC days its week touches (w6/m1162):
		// from the midnight that begins the day seven days back to the end
		// of its last day.
		var wantValues []string
		for _, age := range defaultWindowAges {
			if d := utcDay(now.Add(-age)); !d.Before(utcDay(now.Add(-week))) && !d.After(utcDay(now.Add(-endAge))) {
				wantValues = append(wantValues, ageLabel(int(age/time.Minute)))
			}
		}
		slices.Sort(wantValues)
		for surface, got := range valuesWithoutAStart(t, svc, end) {
			slices.Sort(got)
			if !slices.Equal(got, wantValues) {
				t.Errorf("%s without a startTime, endTime %q = %v, want %v", surface, end, got, wantValues)
			}
		}
	}

	// An explicit startTime still reaches as far back as it names.
	env := decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?resource=web&limit=100&startTime="+now.Add(-11*day).UTC().Format(time.RFC3339)))
	if len(env.Logs) != len(defaultWindowAges) {
		t.Fatalf("an eleven-day startTime read %d lines, want all %d", len(env.Logs), len(defaultWindowAges))
	}
}

// The pod-log fallback (no store) reads the container's whole log, so the
// window holds there only because the adapters set the start before the read.
func TestThePodLogFallbackReadsTheLastWeekWithoutAStart(t *testing.T) {
	now := time.Now()
	lines := make([]string, 0, len(defaultWindowAges))
	for _, age := range defaultWindowAges {
		lines = append(lines, now.Add(-age).UTC().Format(time.RFC3339Nano)+" line "+age.String())
	}
	svc := newService(map[string][]string{"web-1": lines}, sampleApp("web"), podFor("web", "web-1"))

	checkLastWeek(t, now, readWithoutAStart(t, svc, ""), agesSince(0))
}
