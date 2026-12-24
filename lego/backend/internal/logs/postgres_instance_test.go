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

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// w6/345: Render labels a database's lines resource, level and type alone
// (read-only on its reference database, 2026-12-23): `/logs/values?label=
// instance` answers [], and an instance filter of a well-formed id answers an
// empty page and an idle tail. bex's Postgres lines named their CNPG pod.
var pgLabels = []string{"resource", LabelLevel, LabelType}

func labelNames(l renderLog) []string {
	out := make([]string, 0, len(l.Labels))
	for _, label := range l.Labels {
		out = append(out, label.Name)
	}
	return out
}

// A Postgres's line names no instance on REST, MCP and GraphQL, read from the
// store or from its pods, nor on the SSE and WebSocket tails, and it lists no
// instance value; a Key Value's line still names its pod.
func TestAPostgresLineNamesNoInstanceOnEverySurface(t *testing.T) {
	const start, end = "2026-07-05T00:00:00Z", "2026-07-05T01:00:00Z"
	stored, _ := newMixedResourceService()
	fromPods, _ := newMixedResourceService()
	fromPods.History, fromPods.LabelValues = nil, nil
	for name, svc := range map[string]*Service{"store": stored, "pods": fromPods} {
		window := url.Values{"resource": {postgresID}, "startTime": {start}, "endTime": {end}}
		page := decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?"+window.Encode()))
		if len(page.Logs) == 0 {
			t.Fatalf("%s: REST read no Postgres line", name)
		}
		for _, l := range page.Logs {
			if got := labelNames(l); !slices.Equal(got, pgLabels) {
				t.Errorf("%s: REST Postgres line %q labels %v, want %v", name, l.Message, got, pgLabels)
			}
		}

		cs := connectTestMCP(t, svc)
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
			"resource": []string{postgresID}, "startTime": start, "endTime": end,
		}})
		if err != nil || res.IsError {
			t.Fatalf("%s: MCP list_logs: err=%v res=%+v", name, err, res)
		}
		var mcpPage renderLogList
		rendertest.DecodeMCPText(t, res, &mcpPage)
		if !slices.EqualFunc(mcpPage.Logs, page.Logs, func(a, b renderLog) bool { return slices.Equal(a.Labels, b.Labels) }) {
			t.Errorf("%s: MCP labels %+v, want REST's %+v", name, mcpPage.Logs, page.Logs)
		}

		schema, err := gqlSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		args := fmt.Sprintf(`resource:%q, startTime:%q, endTime:%q`, postgresID, start, end)
		data := runQuery(t, schema, `{ logs(`+args+`) { logs { instance } } values: logLabelValues(`+args+`, label:"instance") }`)
		rows := data["logs"].(map[string]any)["logs"].([]any)
		if len(rows) == 0 {
			t.Fatalf("%s: GraphQL read no Postgres line", name)
		}
		for _, row := range rows {
			if got := row.(map[string]any)["instance"]; got != "" {
				t.Errorf("%s: GraphQL Postgres instance = %v, want none", name, got)
			}
		}
		if raw, _ := json.Marshal(data["values"]); string(raw) != "[]" {
			t.Errorf("%s: GraphQL Postgres instance values = %s, want []", name, raw)
		}

		window.Set("label", LabelInstance)
		rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+window.Encode())
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Errorf("%s: REST Postgres instance values => %d %s, want []", name, rec.Code, rec.Body.String())
		}
		res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_log_label_values", Arguments: map[string]any{
			"resource": []string{postgresID}, "label": LabelInstance, "startTime": start, "endTime": end,
		}})
		var mcpValues []string
		if err != nil || res.IsError {
			t.Fatalf("%s: MCP list_log_label_values: err=%v res=%+v", name, err, res)
		}
		rendertest.DecodeMCPText(t, res, &mcpValues)
		if mcpValues == nil || len(mcpValues) != 0 {
			t.Errorf("%s: MCP Postgres instance values = %q, want []", name, mcpValues)
		}

		// A Key Value's line keeps its pod's instance: Render's could not be
		// read (the reference account has none).
		kv := decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?resource="+keyValueID+"&startTime="+start+"&endTime="+end))
		if len(kv.Logs) == 0 || !slices.Contains(kv.Logs[0].Labels, renderLabel{LabelInstance, ids.ServiceInstanceID(keyValueID, keyValueID+"-0")}) {
			t.Errorf("%s: REST Key Value lines = %+v, want its pod's instance", name, kv.Logs)
		}
	}

	// The live tail, over SSE and the CLI's WebSocket.
	mux := http.NewServeMux()
	newManagedTailService().RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource="+postgresID+"&startTime="+fixtureDay, nil)
	req.Header.Set("Accept", "text/event-stream")
	serveSubscribe(t, mux, rec, req)
	frames := 0
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		payload, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		var l renderLog
		if err := json.Unmarshal([]byte(payload), &l); err != nil {
			t.Fatalf("SSE frame %q: %v", payload, err)
		}
		frames++
		if got := labelNames(l); !slices.Equal(got, pgLabels) {
			t.Errorf("SSE Postgres line %q labels %v, want %v", l.Message, got, pgLabels)
		}
	}
	if frames == 0 {
		t.Fatalf("SSE tail sent no Postgres line:\n%s", rec.Body.String())
	}

	srv := revalidationTestServer(newManagedTailService())
	defer srv.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource="+postgresID+"&startTime="+fixtureDay, nil)
	if err != nil {
		t.Fatalf("WS dial: %v", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, frame, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("WS tail sent no line: %v", err)
	}
	var l renderLog
	if err := json.Unmarshal(frame, &l); err != nil || !slices.Equal(labelNames(l), pgLabels) {
		t.Errorf("WS Postgres frame %s labels %v (%v), want %v", frame, labelNames(l), err, pgLabels)
	}
}

// An instance filter selects none of a Postgres's lines, as Render's database
// answers one it accepts: an empty page with the window's cursors, no label
// value and an idle tail, on REST, MCP, GraphQL and the tail alike. That holds
// for a well-formed id of another resource, a wildcard and an empty value; the
// id bex named its pod by is refused, as Render's own id is (w6/353). A Key
// Value's pod still answers its line, and in a read beside a service the
// service's instance reads its lines alone.
func TestAPostgresInstanceFilterReadsNoLine(t *testing.T) {
	const start, end = "2026-07-05T00:00:00Z", "2026-07-05T01:00:00Z"
	svc, _ := newMixedResourceService()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	cs := connectTestMCP(t, svc)
	for _, instance := range []string{"srv-c185th5c2rvvnhbfiltg-abcde", "*", ""} {
		name := "instance=" + instance
		rest := url.Values{"resource": {postgresID}, "instance": {instance}, "startTime": {start}, "endTime": {end}}
		rec := serveREST(svc, http.MethodGet, "/v1/logs?"+rest.Encode())
		page := decodeLogList(t, rec)
		if len(page.Logs) != 0 || page.HasMore || page.NextStartTime != start || page.NextEndTime != end {
			t.Errorf("REST %s => %s, want an empty page with the window's cursors", name, rec.Body.String())
		}
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
			"resource": []string{postgresID}, "instance": []string{instance}, "startTime": start, "endTime": end,
		}})
		if err != nil || res.IsError {
			t.Fatalf("MCP %s: err=%v res=%+v", name, err, res)
		}
		var mcpPage renderLogList
		rendertest.DecodeMCPText(t, res, &mcpPage)
		if len(mcpPage.Logs) != 0 {
			t.Errorf("MCP %s = %q, want no line", name, renderLogMessages(mcpPage))
		}
		rest.Set("label", LabelType)
		if rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+rest.Encode()); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Errorf("REST type values %s => %d %s, want []", name, rec.Code, rec.Body.String())
		}
		args := fmt.Sprintf(`resource:%q, instance:[%q], startTime:%q, endTime:%q`, postgresID, instance, start, end)
		data := runQuery(t, schema, `{ logs(`+args+`) { logs { message } } values: logLabelValues(`+args+`, label:"type") }`)
		if rows := data["logs"].(map[string]any)["logs"].([]any); len(rows) != 0 {
			t.Errorf("GraphQL %s = %v, want no line", name, rows)
		}
		if raw, _ := json.Marshal(data["values"]); string(raw) != "[]" {
			t.Errorf("GraphQL type values %s = %s, want []", name, raw)
		}

		tailSvc := newManagedTailService()
		tailSvc.TailHeartbeatInterval = 20 * time.Millisecond
		mux := http.NewServeMux()
		tailSvc.RegisterREST(mux)
		tail := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?"+url.Values{"resource": {postgresID}, "instance": {instance}, "startTime": {fixtureDay}}.Encode(), nil)
		req.Header.Set("Accept", "text/event-stream")
		serveSubscribe(t, mux, tail, req)
		if body := tail.Body.String(); tail.Code != http.StatusOK || strings.Contains(body, "data:") || !strings.Contains(body, ": keepalive") {
			t.Errorf("tail %s = %d %q, want keepalives and no line", name, tail.Code, body)
		}
	}

	pgPod := ids.ServiceInstanceID(postgresID, postgresID+"-1")
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+postgresID+"&instance="+pgPod+"&startTime="+start+"&endTime="+end); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid instance ID "+pgPod) {
		t.Errorf("REST instance=%s => %d %s, want 400 invalid instance ID", pgPod, rec.Code, rec.Body.String())
	}

	// A Key Value's and a legacy service's instance ids are none Render
	// takes, so a pattern names them.
	kvPod := "/" + ids.ServiceInstanceID(keyValueID, keyValueID+"-0") + "/"
	if got := renderLogMessages(decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?resource="+keyValueID+"&instance="+url.QueryEscape(kvPod)+"&startTime="+start+"&endTime="+end))); !slices.Equal(got, []string{"kv ready"}) {
		t.Errorf("REST Key Value instance=%s = %q, want its line", kvPod, got)
	}

	web := ids.ServiceInstanceID("web", "web-1")
	mixed := url.Values{"resource": {"web", postgresID}, "instance": {"/^" + web + "$/"}, "startTime": {start}, "endTime": {end}}
	if got := renderLogMessages(decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?"+mixed.Encode()))); !slices.Contains(got, "web app line") || slices.Contains(got, "pg checkpoint") {
		t.Errorf("REST web+Postgres instance=%s = %q, want the web service's lines alone", web, got)
	}
	mixed.Del("instance")
	mixed.Set("label", LabelInstance)
	if rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+mixed.Encode()); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `["`+web+`"]` {
		t.Errorf("REST web+Postgres instance values => %d %s, want the web service's alone", rec.Code, rec.Body.String())
	}

	// Authorization still comes first.
	svc.Base.Authz = denyLogChecker{}
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+postgresID+"&instance=*&startTime="+start); rec.Code != http.StatusForbidden {
		t.Errorf("denied instance=* => %d %s, want 403", rec.Code, rec.Body.String())
	}
}
