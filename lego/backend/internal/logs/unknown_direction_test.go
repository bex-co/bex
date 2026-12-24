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
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// w6/364: Render's live log reads take only `forward` as oldest-first and read
// every other `direction`, `FORWARD`, `sideways` and an empty one included, as
// the default, backward, on /logs, /logs/values and the tail; of several, the
// last (read 2026-12-24 on the reference account). bex refused such a value
// with `direction must be one of forward|backward`. Render's MCP server still
// refuses it (render-mcp-server pkg/logs/tools.go parseLogDirection).
func TestAnUnknownDirectionReadsTheDefaultPage(t *testing.T) {
	const start, end = "2026-10-18T06:00:00Z", "2026-10-18T06:05:00Z"
	stamp := func(s string) time.Time {
		at, _ := time.Parse(time.RFC3339Nano, s)
		return at
	}
	svc := storedService(lineAt(stamp("2026-10-18T06:02:30.455Z"), "first"), lineAt(stamp("2026-10-18T06:02:33.177Z"), "second"))
	window := url.Values{"resource": {"web"}, "startTime": {start}, "endTime": {end}, "limit": {"1"}}
	defaultValues := serveREST(svc, http.MethodGet, "/v1/logs/values?label=level&"+window.Encode()).Body.String()
	if !strings.Contains(defaultValues, `"info"`) {
		t.Fatalf("level values = %s, want Render's list", defaultValues)
	}

	// Each read takes one line: the newest on a backward page, the oldest on
	// a forward one.
	for _, tc := range []struct {
		directions []string
		want       string
	}{
		{nil, "second"},
		{[]string{""}, "second"},
		{[]string{"backward"}, "second"},
		{[]string{"sideways"}, "second"},
		{[]string{"FORWARD"}, "second"},
		{[]string{"Forward"}, "second"},
		{[]string{"forward "}, "second"},
		{[]string{"BACKWARD"}, "second"},
		{[]string{"forward"}, "first"},
		{[]string{"forward", "backward"}, "second"},
		{[]string{"backward", "forward"}, "first"},
		{[]string{"sideways", "forward"}, "first"},
	} {
		q := url.Values{}
		for k, v := range window {
			q[k] = v
		}
		if tc.directions != nil {
			q["direction"] = tc.directions
		}
		rec := serveREST(svc, http.MethodGet, "/v1/logs?"+q.Encode())
		if rec.Code != http.StatusOK {
			t.Errorf("REST direction=%q => %d %s, want 200", tc.directions, rec.Code, rec.Body.String())
			continue
		}
		page := decodeLogList(t, rec)
		if len(page.Logs) != 1 || page.Logs[0].Message != tc.want || !page.HasMore {
			t.Errorf("REST direction=%q page = %+v, want %q and more", tc.directions, page, tc.want)
		}
		q.Set("label", LabelLevel)
		if rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+q.Encode()); rec.Code != http.StatusOK || rec.Body.String() != defaultValues {
			t.Errorf("REST values direction=%q => %d %s, want 200 %s", tc.directions, rec.Code, rec.Body.String(), defaultValues)
		}
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for direction, want := range map[string]string{"sideways": "second", "FORWARD": "second", "": "second", "forward": "first"} {
		raw, _ := json.Marshal(runQuery(t, schema, `{ logs(resource:"web", startTime:"`+start+`", endTime:"`+end+`", limit:1, direction:"`+direction+`") { logs { message } } }`)["logs"])
		var page wirePage
		if err := json.Unmarshal(raw, &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Logs) != 1 || page.Logs[0].Message != want {
			t.Errorf("GraphQL logs direction=%q = %s, want %q", direction, raw, want)
		}
		values := runQuery(t, schema, `{ logLabelValues(resource:"web", label:"level", startTime:"`+start+`", endTime:"`+end+`", direction:"`+direction+`") }`)
		if got, _ := json.Marshal(values["logLabelValues"]); strings.TrimSpace(defaultValues) != string(got) {
			t.Errorf("GraphQL logLabelValues direction=%q = %s, want %s", direction, got, defaultValues)
		}
	}

	// MCP keeps refusing what Render's MCP server refuses; the composed
	// server words it as Render's does (api.renderLogDirectionRefusal).
	cs := mcpLogsClient(t, svc)
	for tool, extra := range map[string]map[string]any{"list_logs": nil, "list_log_label_values": {"label": "level"}} {
		args := map[string]any{"resource": []string{"web"}, "startTime": start, "endTime": end, "direction": "FORWARD"}
		for k, v := range extra {
			args[k] = v
		}
		if res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args}); err != nil || !res.IsError {
			t.Errorf("MCP %s direction=FORWARD = %+v, %v, want refused", tool, res, err)
		}
	}
}

// The tail takes an unknown direction as Render's does: it streams, on SSE and
// on the Render CLI's WebSocket alike, where bex had refused it before a
// header (w6/364).
func TestAnUnknownDirectionTailStreams(t *testing.T) {
	tailSrv := revalidationTestServer(newManagedTailService())
	defer tailSrv.Close()
	for _, direction := range []string{"sideways", "FORWARD", ""} {
		tail := url.Values{"resource": {"web"}, "direction": {direction}}
		mux := http.NewServeMux()
		newManagedTailService().RegisterREST(mux)
		sse := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?"+tail.Encode(), nil)
		req.Header.Set("Accept", "text/event-stream")
		serveSubscribe(t, mux, sse, req)
		if sse.Code != http.StatusOK {
			t.Errorf("SSE tail direction=%q => %d %s, want 200", direction, sse.Code, sse.Body.String())
		}
		conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(tailSrv.URL, "http")+"/v1/logs/subscribe?"+tail.Encode(), nil)
		if err != nil {
			status := 0
			if resp != nil {
				status = resp.StatusCode
			}
			t.Errorf("WebSocket tail direction=%q = %d %v, want an upgrade", direction, status, err)
			continue
		}
		_ = conn.Close()
	}
}
