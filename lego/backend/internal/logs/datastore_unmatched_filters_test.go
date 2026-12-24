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
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// datastoreFilterCases are the filters Render's reference database answered,
// read-only on 2026-12-22 (w6/333): a type list naming app reads its lines,
// and every other filter below answers 200 with no line.
var datastoreFilterCases = []struct {
	filters url.Values
	reads   bool
}{
	{nil, true},
	{url.Values{"type": {"app"}}, true},
	{url.Values{"type": {"app", "request"}}, true},
	{url.Values{"type": {"app", "bogus"}}, true},
	{url.Values{"type": {"app", "all"}}, true},
	{url.Values{"type": {"request"}}, false},
	{url.Values{"type": {"build"}}, false},
	{url.Values{"type": {"all"}}, false},
	{url.Values{"type": {"bogus"}}, false},
	{url.Values{"type": {"application"}}, false},
	{url.Values{"type": {""}}, false},
	{url.Values{"method": {"GET"}}, false},
	{url.Values{"statusCode": {"200"}}, false},
	{url.Values{"host": {"example.com"}}, false},
	{url.Values{"path": {"/x"}}, false},
	{url.Values{"build": {"dep-1"}}, false},
	{url.Values{"type": {"app"}, "method": {"GET"}}, false},
}

// A Postgres or Key Value answers a filter its lines cannot match as Render's
// database does: an empty page with hasMore false and the window's cursors,
// and no label value, on REST, GraphQL and MCP alike, where bex answered a 400
// (or, for type=all, every line). A type list naming app reads the lines.
func TestADatastoreAnswersAFilterItsLinesCannotMatchWithNoLine(t *testing.T) {
	svc, _ := newMixedResourceService()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	cs := connectTestMCP(t, svc)
	const start, end = "2026-07-05T00:00:00Z", "2026-07-05T01:00:00Z"
	// The label each probes is one its lines carry: a Postgres's lines name no
	// instance (w6/345), and a Key Value's no type and no instance (w6/365), so
	// its instance values are none whatever the filter.
	for _, ds := range []struct {
		id, line, label string
		values          []string
	}{
		{postgresID, "pg checkpoint", LabelType, []string{LogTypeApp}},
		{keyValueID, "kv ready", LabelInstance, nil},
	} {
		for _, tc := range datastoreFilterCases {
			name := ds.id + "?" + tc.filters.Encode()
			wantLines, wantValues := []string{}, []string{}
			if tc.reads {
				wantLines, wantValues = []string{ds.line}, ds.values
			}
			rest := url.Values{"resource": {ds.id}, "startTime": {start}, "endTime": {end}}
			args := map[string]any{"resource": []string{ds.id}, "startTime": start, "endTime": end}
			for k, v := range tc.filters {
				rest[k], args[k] = v, v
			}

			rec := serveREST(svc, http.MethodGet, "/v1/logs?"+rest.Encode())
			page := decodeLogList(t, rec)
			if got := renderLogMessages(page); !slices.Equal(got, wantLines) {
				t.Errorf("REST %s = %q, want %q", name, got, wantLines)
			}
			if !tc.reads && (page.HasMore || page.NextStartTime != start || page.NextEndTime != end) {
				t.Errorf("REST %s envelope = %s, want hasMore false and the window's cursors", name, rec.Body.String())
			}

			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("MCP %s: err=%v res=%+v", name, err, res)
			}
			var mcpPage renderLogList
			rendertest.DecodeMCPText(t, res, &mcpPage)
			if got := renderLogMessages(mcpPage); !slices.Equal(got, wantLines) {
				t.Errorf("MCP %s = %q, want %q", name, got, wantLines)
			}

			rest.Set("label", ds.label)
			rec = serveREST(svc, http.MethodGet, "/v1/logs/values?"+rest.Encode())
			var values []string
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &values) != nil || !slices.Equal(values, wantValues) {
				t.Errorf("REST values %s => %d %s, want %q", name, rec.Code, rec.Body.String(), wantValues)
			}
			args["label"] = ds.label
			res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_log_label_values", Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("MCP values %s: err=%v res=%+v", name, err, res)
			}
			var mcpValues []string
			rendertest.DecodeMCPText(t, res, &mcpValues)
			if !slices.Equal(mcpValues, wantValues) {
				t.Errorf("MCP values %s = %q, want %q", name, mcpValues, wantValues)
			}

			if len(tc.filters["type"]) > 1 {
				continue // GraphQL's type is one value.
			}
			gqlArgs := fmt.Sprintf(`resource:%q, startTime:%q, endTime:%q`, ds.id, start, end)
			for k, v := range tc.filters {
				if k == "type" {
					gqlArgs += fmt.Sprintf(`, type:%q`, v[0])
				} else {
					gqlArgs += fmt.Sprintf(`, %s:[%q]`, k, v[0])
				}
			}
			data := runQuery(t, schema, `{ logs(`+gqlArgs+`) { logs { message } } values: logLabelValues(`+gqlArgs+`, label:"`+ds.label+`") }`)
			var gqlLines []string
			for _, row := range data["logs"].(map[string]any)["logs"].([]any) {
				gqlLines = append(gqlLines, row.(map[string]any)["message"].(string))
			}
			if !slices.Equal(gqlLines, wantLines) {
				t.Errorf("GraphQL %s = %q, want %q", name, gqlLines, wantLines)
			}
			raw, _ := json.Marshal(data["values"])
			var gqlValues []string
			if json.Unmarshal(raw, &gqlValues) != nil || !slices.Equal(gqlValues, wantValues) {
				t.Errorf("GraphQL values %s = %s, want %q", name, raw, wantValues)
			}
		}
	}

	// Authorization still comes first: a caller who may not read the logs
	// reads 403, never an empty page that says the filter was judged.
	svc.Base.Authz = denyLogChecker{}
	for _, query := range []string{"type=bogus", "type=request", "method=GET"} {
		for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=instance&"} {
			rec := serveREST(svc, http.MethodGet, path+"resource="+postgresID+"&"+query+"&startTime="+start)
			if rec.Code != http.StatusForbidden {
				t.Errorf("denied %s?%s => %d %s, want 403", path, query, rec.Code, rec.Body.String())
			}
		}
	}
}

// A datastore tail with a filter its lines cannot match stays open on
// keepalives and carries no line, as `render logs -r dpg-… --tail
// --type=request` (or --method=GET) did on Render's reference database for
// as long as it was left open (2026-12-22); a type list naming app streams
// the lines.
func TestADatastoreTailOfAFilterItsLinesCannotMatchStaysOpenAndIdle(t *testing.T) {
	for _, ds := range []struct{ id, line string }{
		{postgresID, "password authentication failed"},
		{keyValueID, "Ready to accept connections"},
	} {
		for _, tc := range datastoreFilterCases {
			name := ds.id + "?" + tc.filters.Encode()
			svc := newManagedTailService()
			svc.TailHeartbeatInterval = 20 * time.Millisecond
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			query := url.Values{"resource": {ds.id}, "startTime": {fixtureDay}}
			for k, v := range tc.filters {
				query[k] = v
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?"+query.Encode(), nil)
			req.Header.Set("Accept", "text/event-stream")
			serveSubscribe(t, mux, rec, req)
			body := rec.Body.String()
			switch {
			case rec.Code != http.StatusOK || strings.Contains(body, "event: error"):
				t.Errorf("tail %s = %d %q, want a stream", name, rec.Code, body)
			case tc.reads && !strings.Contains(body, ds.line):
				t.Errorf("tail %s lacks %q:\n%s", name, ds.line, body)
			case !tc.reads && (strings.Contains(body, "data:") || !strings.Contains(body, ": keepalive")):
				t.Errorf("tail %s = %q, want keepalives and no line", name, body)
			}
		}
	}

	// The pinned CLI's WebSocket tail is pinged and sent no frame.
	svc := newManagedTailService()
	svc.TailHeartbeatInterval = 20 * time.Millisecond
	srv := revalidationTestServer(svc)
	defer srv.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource="+postgresID+"&type=request&startTime="+fixtureDay, nil)
	if err != nil {
		t.Fatalf("WS dial: %v", err)
	}
	defer func() { _ = conn.Close() }()
	pinged := make(chan struct{}, 1)
	conn.SetPingHandler(func(string) error {
		select {
		case pinged <- struct{}{}:
		default:
		}
		return nil
	})
	read := make(chan error, 1)
	go func() {
		_, frame, err := conn.ReadMessage()
		if err == nil {
			err = fmt.Errorf("unexpected frame %s", frame)
		}
		read <- err
	}()
	select {
	case <-pinged:
	case err := <-read:
		t.Fatalf("WS type=request tail ended or sent a line: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("WS type=request tail sent no keepalive")
	}
}
