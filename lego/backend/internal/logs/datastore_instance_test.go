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
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/345: Render labels a database's lines resource, level and type alone
// (read-only on its reference database, 2026-12-23): `/logs/values?label=
// instance` answers [], and an instance filter of a well-formed id answers an
// empty page and an idle tail. bex's Postgres lines named their CNPG pod.
// w6/365: Render refuses a Key Value's instance id (`red-…`) as it refuses a
// database's (w6/353), so a Key Value's lines carry none either.
var pgLabels = []string{"resource", LabelLevel, LabelType}

// datastores are the two managed datastores of newMixedResourceService and
// newManagedTailService, by the line each reads.
var datastores = []struct{ id, line string }{{postgresID, "pg checkpoint"}, {keyValueID, "kv ready"}}

func labelNames(l renderLog) []string {
	out := make([]string, 0, len(l.Labels))
	for _, label := range l.Labels {
		out = append(out, label.Name)
	}
	return out
}

// checkDatastoreLine fails a datastore's line that names an instance, or a
// Postgres's whose labels are not Render's database labels.
func checkDatastoreLine(t *testing.T, what, id string, l renderLog) {
	t.Helper()
	got := labelNames(l)
	if slices.Contains(got, LabelInstance) || (isPostgresResource(id) && !slices.Equal(got, pgLabels)) {
		t.Errorf("%s %s line %q labels %v, want no instance (a Postgres's %v)", what, id, l.Message, got, pgLabels)
	}
}

// A Postgres's or a Key Value's line names no instance on REST, MCP and
// GraphQL, read from the store or from its pods, nor on the SSE and WebSocket
// tails, and it lists no instance value.
func TestADatastoreLineNamesNoInstanceOnEverySurface(t *testing.T) {
	const start, end = "2026-07-05T00:00:00Z", "2026-07-05T01:00:00Z"
	stored, _ := newMixedResourceService()
	fromPods, _ := newMixedResourceService()
	fromPods.History, fromPods.LabelValues = nil, nil
	for name, svc := range map[string]*Service{"store": stored, "pods": fromPods} {
		cs := connectTestMCP(t, svc)
		schema, err := gqlSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		for _, ds := range datastores {
			window := url.Values{"resource": {ds.id}, "startTime": {start}, "endTime": {end}}
			page := decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?"+window.Encode()))
			if len(page.Logs) == 0 {
				t.Fatalf("%s: REST read no %s line", name, ds.id)
			}
			for _, l := range page.Logs {
				checkDatastoreLine(t, name+": REST", ds.id, l)
			}

			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
				"resource": []string{ds.id}, "startTime": start, "endTime": end,
			}})
			if err != nil || res.IsError {
				t.Fatalf("%s: MCP list_logs %s: err=%v res=%+v", name, ds.id, err, res)
			}
			var mcpPage renderLogList
			rendertest.DecodeMCPText(t, res, &mcpPage)
			if !slices.EqualFunc(mcpPage.Logs, page.Logs, func(a, b renderLog) bool { return slices.Equal(a.Labels, b.Labels) }) {
				t.Errorf("%s: MCP %s labels %+v, want REST's %+v", name, ds.id, mcpPage.Logs, page.Logs)
			}

			args := fmt.Sprintf(`resource:%q, startTime:%q, endTime:%q`, ds.id, start, end)
			data := runQuery(t, schema, `{ logs(`+args+`) { logs { instance } } values: logLabelValues(`+args+`, label:"instance") }`)
			rows := data["logs"].(map[string]any)["logs"].([]any)
			if len(rows) == 0 {
				t.Fatalf("%s: GraphQL read no %s line", name, ds.id)
			}
			for _, row := range rows {
				if got := row.(map[string]any)["instance"]; got != "" {
					t.Errorf("%s: GraphQL %s instance = %v, want none", name, ds.id, got)
				}
			}
			if raw, _ := json.Marshal(data["values"]); string(raw) != "[]" {
				t.Errorf("%s: GraphQL %s instance values = %s, want []", name, ds.id, raw)
			}

			window.Set("label", LabelInstance)
			rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+window.Encode())
			if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
				t.Errorf("%s: REST %s instance values => %d %s, want []", name, ds.id, rec.Code, rec.Body.String())
			}
			res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_log_label_values", Arguments: map[string]any{
				"resource": []string{ds.id}, "label": LabelInstance, "startTime": start, "endTime": end,
			}})
			var mcpValues []string
			if err != nil || res.IsError {
				t.Fatalf("%s: MCP list_log_label_values %s: err=%v res=%+v", name, ds.id, err, res)
			}
			rendertest.DecodeMCPText(t, res, &mcpValues)
			if mcpValues == nil || len(mcpValues) != 0 {
				t.Errorf("%s: MCP %s instance values = %q, want []", name, ds.id, mcpValues)
			}
		}
	}

	// The live tail, over SSE and the CLI's WebSocket.
	for _, ds := range datastores {
		mux := http.NewServeMux()
		newManagedTailService().RegisterREST(mux)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource="+ds.id+"&startTime="+fixtureDay, nil)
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
			checkDatastoreLine(t, "SSE", ds.id, l)
		}
		if frames == 0 {
			t.Fatalf("SSE tail sent no %s line:\n%s", ds.id, rec.Body.String())
		}

		srv := revalidationTestServer(newManagedTailService())
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource="+ds.id+"&startTime="+fixtureDay, nil)
		if err != nil {
			srv.Close()
			t.Fatalf("WS dial %s: %v", ds.id, err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, frame, err := conn.ReadMessage()
		_ = conn.Close()
		srv.Close()
		if err != nil {
			t.Fatalf("WS tail sent no %s line: %v", ds.id, err)
		}
		var l renderLog
		if err := json.Unmarshal(frame, &l); err != nil {
			t.Fatalf("WS frame %s: %v", frame, err)
		}
		checkDatastoreLine(t, "WS", ds.id, l)
	}
}

// An instance filter selects none of a Postgres's or a Key Value's lines, as
// Render's database answers one it accepts: an empty page with the window's
// cursors, no label value and an idle tail, on REST, MCP, GraphQL and the
// tail alike. That holds for a well-formed id of another resource, bare or in
// slashes, and an empty value; the id bex named its pod by is refused, as
// Render's own id is (w6/353). In a read beside a service the service's
// instance reads its lines alone.
func TestADatastoreInstanceFilterReadsNoLine(t *testing.T) {
	const start, end = "2026-07-05T00:00:00Z", "2026-07-05T01:00:00Z"
	const service = "srv-c185th5c2rvvnhbfiltg"
	svc, _ := newMixedResourceService()
	// The service has a public id, so its instance has one Render's filter takes.
	var app appv1alpha1.App
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &app); err != nil {
		t.Fatal(err)
	}
	app.Labels[core.LabelAppID] = service
	if err := svc.Client.Update(context.Background(), &app); err != nil {
		t.Fatal(err)
	}
	history := svc.History
	var webPods []string // the pods the last read of the service's lines selected
	svc.History = func(ctx context.Context, namespace string, q LogQuery) ([]LogEntry, error) {
		if q.App == "web" {
			webPods = q.Instance
		}
		return history(ctx, namespace, q)
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	cs := connectTestMCP(t, svc)
	pods := map[string]string{
		postgresID: ids.ServiceInstanceID(postgresID, postgresID+"-1"),
		keyValueID: ids.ServiceInstanceID(keyValueID, keyValueID+"-0"),
	}
	for _, ds := range datastores {
		for _, instance := range []string{service + "-abcde", "/" + service + "-abcde/", ""} {
			name := ds.id + " instance=" + instance
			rest := url.Values{"resource": {ds.id}, "instance": {instance}, "startTime": {start}, "endTime": {end}}
			rec := serveREST(svc, http.MethodGet, "/v1/logs?"+rest.Encode())
			page := decodeLogList(t, rec)
			if len(page.Logs) != 0 || page.HasMore || page.NextStartTime != start || page.NextEndTime != end {
				t.Errorf("REST %s => %s, want an empty page with the window's cursors", name, rec.Body.String())
			}
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
				"resource": []string{ds.id}, "instance": []string{instance}, "startTime": start, "endTime": end,
			}})
			if err != nil || res.IsError {
				t.Fatalf("MCP %s: err=%v res=%+v", name, err, res)
			}
			var mcpPage renderLogList
			rendertest.DecodeMCPText(t, res, &mcpPage)
			if len(mcpPage.Logs) != 0 {
				t.Errorf("MCP %s = %q, want no line", name, renderLogMessages(mcpPage))
			}
			for _, label := range []string{LabelType, LabelInstance} {
				rest.Set("label", label)
				if rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+rest.Encode()); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
					t.Errorf("REST %s values %s => %d %s, want []", label, name, rec.Code, rec.Body.String())
				}
			}
			args := fmt.Sprintf(`resource:%q, instance:[%q], startTime:%q, endTime:%q`, ds.id, instance, start, end)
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
			req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?"+url.Values{"resource": {ds.id}, "instance": {instance}, "startTime": {fixtureDay}}.Encode(), nil)
			req.Header.Set("Accept", "text/event-stream")
			serveSubscribe(t, mux, tail, req)
			if body := tail.Body.String(); tail.Code != http.StatusOK || strings.Contains(body, "data:") || !strings.Contains(body, ": keepalive") {
				t.Errorf("tail %s = %d %q, want keepalives and no line", name, tail.Code, body)
			}
		}

		pod := pods[ds.id]
		if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+ds.id+"&instance="+pod+"&startTime="+start+"&endTime="+end); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid instance ID "+pod) {
			t.Errorf("REST instance=%s => %d %s, want 400 invalid instance ID", pod, rec.Code, rec.Body.String())
		}

		web := ids.ServiceInstanceID(service, "web-1")
		mixed := url.Values{"resource": {"web", ds.id}, "instance": {web}, "startTime": {start}, "endTime": {end}}
		if got := renderLogMessages(decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?"+mixed.Encode()))); !slices.Contains(got, "web app line") || slices.Contains(got, ds.line) || !slices.Equal(webPods, []string{"web-1"}) {
			t.Errorf("REST web+%s instance=%s = %q of pods %q, want the web service's lines of web-1 alone", ds.id, web, got, webPods)
		}
		mixed.Del("instance")
		mixed.Set("label", LabelInstance)
		if rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+mixed.Encode()); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `["`+web+`"]` {
			t.Errorf("REST web+%s instance values => %d %s, want the web service's alone", ds.id, rec.Code, rec.Body.String())
		}
	}

	// Authorization still comes first.
	svc.Base.Authz = denyLogChecker{}
	for _, ds := range datastores {
		if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+ds.id+"&instance=*&startTime="+start); rec.Code != http.StatusForbidden {
			t.Errorf("denied %s instance=* => %d %s, want 403", ds.id, rec.Code, rec.Body.String())
		}
	}
}
