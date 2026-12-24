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
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// TestMCPListLogsIsRESTsBody pins w4/m378 t002: list_logs answers the REST
// logs envelope — every line with an id and labels as the ordered
// [{name, value}] array keyed resource, never bex's internal map keyed service
// — equal to GET /v1/logs for the same window. list_log_label_values answers
// Render's bare string array.
func TestMCPListLogsIsRESTsBody(t *testing.T) {
	svc := newService(nil, sampleApp("web"))
	svc.PodLogs, svc.PodLogsFollow = nil, nil
	svc.History = buildless(func(context.Context, string, LogQuery) ([]LogEntry, error) {
		return []LogEntry{
			{Timestamp: "2026-07-05T00:00:02Z", Message: "second", Labels: map[string]string{
				"service": "web", LabelInstance: "web-abc", LabelType: LogTypeApp, LabelLevel: "info", "container": "app",
			}},
			{Timestamp: "2026-07-05T00:00:01Z", Message: "first", Labels: map[string]string{
				"service": "web", LabelInstance: "web-abc", LabelType: LogTypeApp, LabelLevel: "error",
			}},
		}, nil
	})
	const window = "startTime=2026-07-05T00:00:00Z&endTime=2026-07-05T01:00:00Z"
	rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&"+window)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST = %d %s", rec.Code, rec.Body)
	}
	var rest renderLogList
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil || len(rest.Logs) != 2 {
		t.Fatalf("REST body = %s (%v)", rec.Body, err)
	}

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{"web"}, "startTime": "2026-07-05T00:00:00Z", "endTime": "2026-07-05T01:00:00Z",
	}})
	if err != nil || res.IsError {
		t.Fatalf("list_logs: %v %+v", err, res)
	}
	rendertest.AssertRenderMCPResult(t, "list_logs", res)
	var got renderLogList
	rendertest.DecodeMCPText(t, res, &got)
	if !reflect.DeepEqual(got, rest) {
		t.Errorf("MCP list_logs = %+v,\nwant REST's %+v", got, rest)
	}
	// Byte for byte, not just value for value (w4/m378 t007): REST's body and
	// the MCP text are one marshal of renderLogList, whose field order is
	// Render's generated client's, the type Render's own server marshals.
	if text, body := rendertest.MCPText(t, res), strings.TrimSuffix(rec.Body.String(), "\n"); text != body {
		t.Errorf("MCP list_logs text =\n%s\nwant REST's bytes\n%s", text, body)
	}
	if text := rendertest.MCPText(t, res); strings.Contains(text, `"service"`) || strings.Contains(text, "container") || !strings.Contains(text, `{"name":"resource","value":"web"}`) {
		t.Errorf("MCP list_logs text = %s, want Render's resource label and no service/container", text)
	}
	if got.Logs[0].ID == "" {
		t.Error("MCP list_logs lines carry no id")
	}

	svc.LabelValues = func(context.Context, string, string, LogQuery) ([]string, error) {
		return []string{"503", "200"}, nil
	}
	values, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_log_label_values", Arguments: map[string]any{
		"resource": []string{"web"}, "label": "statusCode", "startTime": "2026-07-05T00:00:00Z", "endTime": "2026-07-05T01:00:00Z",
	}})
	if err != nil || values.IsError {
		t.Fatalf("list_log_label_values: %v %+v", err, values)
	}
	rendertest.AssertRenderMCPResult(t, "list_log_label_values", values)
	if text := rendertest.MCPText(t, values); text != `["200","503"]` {
		t.Errorf("list_log_label_values = %s, want Render's sorted bare array", text)
	}
	if values.StructuredContent != nil {
		t.Errorf("list_log_label_values structuredContent = %v, want text only", values.StructuredContent)
	}
}

// TestMCPListLogsAndLabelValuesRejectMalformedTimestamps guards w9/m799/t001
// (w31/003) and w2/m1010: a present startTime/endTime on list_logs and
// list_log_label_values, "" included, goes to time.Parse(time.RFC3339, …) and
// its error is the answer, as Render's handler (pkg/logs/tools.go) does:
// never scrubbed to "internal error" and never read as an omitted bound.
func TestMCPListLogsAndLabelValuesRejectMalformedTimestamps(t *testing.T) {
	svc := newService(nil, sampleApp("web"))
	cs := mcpLogsClient(t, svc)
	ctx := context.Background()

	for _, tool := range []string{"list_logs", "list_log_label_values"} {
		for _, field := range []string{"startTime", "endTime"} {
			for _, tc := range []struct{ name, value, want string }{
				{"malformed", "yesterday", `parsing time "yesterday" as "2006-01-02T15:04:05Z07:00": cannot parse "yesterday" as "2006"`},
				{"empty", "", `parsing time "" as "2006-01-02T15:04:05Z07:00": cannot parse "" as "2006"`},
			} {
				t.Run(tool+"/"+field+"/"+tc.name, func(t *testing.T) {
					args := map[string]any{"resource": []string{"web"}, field: tc.value}
					if tool == "list_log_label_values" {
						args["label"] = "level"
					}
					res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
					if err != nil {
						t.Fatalf("protocol error: %v", err)
					}
					if !res.IsError {
						t.Fatalf("got success %+v, want error", res.Content)
					}
					if text := rendertest.MCPText(t, res); text != tc.want {
						t.Errorf("%s %s=%q error = %q, want %q", tool, field, tc.value, text, tc.want)
					}
				})
			}
		}
	}
}

// TestLogsLimitBoundsAcrossSurfaces guards w9/m799/t002 (w31/012): explicit
// out-of-range limits fail on MCP (1..100, Render's bare sentence, preserving
// missing-resource precedence), GraphQL and REST (1..1000, w2/110), while
// omitted limits keep each surface's default.
func TestLogsLimitBoundsAcrossSurfaces(t *testing.T) {
	svc := newService(nil, sampleApp("web"))
	svc.PodLogs, svc.PodLogsFollow = nil, nil
	svc.History = buildless(func(context.Context, string, LogQuery) ([]LogEntry, error) {
		return []LogEntry{{Timestamp: "2026-07-05T00:00:01Z", Message: "ok"}}, nil
	})
	cs := mcpLogsClient(t, svc)
	ctx := context.Background()
	const start, end = "2026-07-05T00:00:00Z", "2026-07-05T01:00:00Z"

	// Missing resource still takes precedence over an invalid limit.
	noRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{"limit": 0}})
	if err != nil || !noRes.IsError || rendertest.MCPText(t, noRes) != "required parameter not present: resource" {
		t.Errorf("list_logs missing resource with limit=0 = %+v, %v", noRes, err)
	}

	for _, bad := range []int{0, -5, 101, 9999} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
			"resource": []string{"web"}, "startTime": start, "endTime": end, "limit": bad,
		}})
		if err != nil || !res.IsError {
			t.Fatalf("MCP list_logs limit=%d = %+v, %v; want error", bad, res, err)
		}
		want := fmt.Sprintf("invalid limit %d: must be between 1 and 100", bad)
		if got := rendertest.MCPText(t, res); got != want {
			t.Errorf("MCP list_logs limit=%d = %q, want %q", bad, got, want)
		}
	}
	for _, args := range []map[string]any{
		{"resource": []string{"web"}, "startTime": start, "endTime": end},
		{"resource": []string{"web"}, "startTime": start, "endTime": end, "limit": 1},
		{"resource": []string{"web"}, "startTime": start, "endTime": end, "limit": 100},
	} {
		if res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: args}); err != nil || res.IsError {
			t.Errorf("MCP list_logs %v = %+v, %v; want success", args, res, err)
		}
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	// Render's sentences for a limit outside 1 to 1000 (w6/361).
	refusal := map[int]string{0: "limit must be greater than 0", -5: "invalid limit: negative", 1001: "invalid limit: too large", 9999: "invalid limit: too large"}
	for bad, want := range refusal {
		q := fmt.Sprintf(`{ logs(resource:"web", startTime:%q, endTime:%q, limit:%d) { hasMore } }`, start, end, bad)
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: ctx})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, want) {
			t.Errorf("GraphQL logs limit=%d errors = %v, want %q", bad, res.Errors, want)
		}
	}
	for _, q := range []string{
		fmt.Sprintf(`{ logs(resource:"web", startTime:%q, endTime:%q) { hasMore } }`, start, end),
		fmt.Sprintf(`{ logs(resource:"web", startTime:%q, endTime:%q, limit:1) { hasMore } }`, start, end),
		fmt.Sprintf(`{ logs(resource:"web", startTime:%q, endTime:%q, limit:100) { hasMore } }`, start, end),
		fmt.Sprintf(`{ logs(resource:"web", startTime:%q, endTime:%q, limit:1000) { hasMore } }`, start, end),
	} {
		if res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: ctx}); len(res.Errors) > 0 {
			t.Errorf("GraphQL %s unexpected errors: %v", q, res.Errors)
		}
	}

	// Direct REST handler (without OpenAPI middleware) enforces 1..1000.
	for _, bad := range []int{0, -5, 1001} {
		rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&startTime="+start+"&endTime="+end+"&limit="+strconv.Itoa(bad))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), refusal[bad]) {
			t.Errorf("REST limit=%d = %d %s, want 400 %q", bad, rec.Code, rec.Body, refusal[bad])
		}
	}
	for _, okLimit := range []string{"", "&limit=1", "&limit=100", "&limit=1000"} {
		rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&startTime="+start+"&endTime="+end+okLimit)
		if rec.Code != http.StatusOK {
			t.Errorf("REST %q = %d %s, want 200", okLimit, rec.Code, rec.Body)
		}
	}
}

// TestMCPBlankResourceEntriesReachTheRead: w9/m801 (w31/510) answered a
// resource array of blanks with Render's required-resource sentence. Render's
// handler refuses only a call that sends no resource: an array that is sent,
// empty or of blanks, reaches its read, which refuses it as naming nothing,
// and the handler relays that refusal (read live 2026-12-24, w6/381). A call
// that sends none, with a blank project, environment or region, still reads
// the handler's own sentence rather than falling through to NOT_FOUND.
func TestMCPBlankResourceEntriesReachTheRead(t *testing.T) {
	svc := newService(nil, sampleApp("web"))
	cs := mcpLogsClient(t, svc)
	const (
		relayed = relayLead + "must specify at least one resource in filters"
		own     = "required parameter not present: resource"
	)
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"list_logs", map[string]any{"resource": []string{}}, relayed},
		{"list_logs", map[string]any{"resource": []string{"   "}}, relayed},
		{"list_logs", map[string]any{"resource": []string{"", "\t"}}, relayed},
		{"list_logs", map[string]any{"resource": []string{"   "}, "project": "   ", "environment": " ", "region": "  "}, relayed},
		{"list_log_label_values", map[string]any{"label": "level", "resource": []string{}}, relayed},
		{"list_log_label_values", map[string]any{"label": "level", "resource": []string{"   "}}, relayed},
		{"list_log_label_values", map[string]any{"label": "level", "resource": []string{""}, "project": "  "}, relayed},
		{"list_logs", map[string]any{"project": "   ", "environment": " ", "region": "  "}, own},
		{"list_log_label_values", map[string]any{"label": "level", "project": "  "}, own},
	} {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil {
			t.Fatalf("%s(%v): %v", tc.tool, tc.args, err)
		}
		got := res.Content[0].(*mcp.TextContent).Text
		if !res.IsError || got != tc.want {
			t.Errorf("%s(%v) = isError=%v %q, want %q", tc.tool, tc.args, res.IsError, got, tc.want)
		}
	}
}
