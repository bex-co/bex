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
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// typesNamingNoLine are the `type` filters Render's reference web service
// answered with 200, no line, hasMore false and the window's cursors, on
// `/v1/logs` and `/v1/logs/values`, and with an open tail that sent no line
// while the untyped one streamed (read-only, 2026-12-23, w6/346).
var typesNamingNoLine = [][]string{{"all"}, {"bogus"}, {"application"}, {""}, {"APP"}, {"all", "bogus"}}

// typesReadAs pairs a filter mixing a value that names no line with the
// canonical filter Render reads it as: `type=app&type=bogus` read the app
// lines, `type=all&type=request` the request lines.
var typesReadAs = []struct{ sent, as []string }{
	{[]string{"app", "bogus"}, []string{"app"}},
	{[]string{"all", "request"}, []string{"request"}},
	{[]string{"application", "build"}, []string{"build"}},
	{[]string{"", "app", "request"}, []string{"app", "request"}},
}

// A service matches each `type` value as sent, as Render's does: a filter
// whose values name no line answers an empty page with the window's cursors,
// no value for a label its lines carry and Render's fixed list for one it
// lists, on REST, GraphQL and MCP alike, where bex read `all` and `""` as
// every line, `application` as app and refused any other value with a 400.
func TestAServiceReadsTypesAsSent(t *testing.T) {
	svc, _ := newMixedResourceService()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	cs := connectTestMCP(t, svc)
	const start, end = "2026-07-05T00:00:00Z", "2026-07-05T01:00:00Z"

	type answer struct {
		lines                   []string
		hasMore                 bool
		nextStart, nextEnd      string
		types, levels, instance []string
	}
	read := func(name string, resources, types []string) answer {
		t.Helper()
		rest := url.Values{"resource": resources, "startTime": {start}, "endTime": {end}}
		args := map[string]any{"resource": resources, "startTime": start, "endTime": end}
		if types != nil {
			rest["type"], args["type"] = types, types
		}
		page := decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?"+rest.Encode()))
		got := answer{lines: renderLogMessages(page), hasMore: page.HasMore, nextStart: page.NextStartTime, nextEnd: page.NextEndTime}

		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("MCP %s: err=%v res=%+v", name, err, res)
		}
		var mcpPage renderLogList
		rendertest.DecodeMCPText(t, res, &mcpPage)
		if lines := renderLogMessages(mcpPage); !slices.Equal(lines, got.lines) {
			t.Errorf("MCP %s = %q, REST %q", name, lines, got.lines)
		}

		for label, into := range map[string]*[]string{LabelType: &got.types, LabelLevel: &got.levels, LabelInstance: &got.instance} {
			rest.Set("label", label)
			rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+rest.Encode())
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), into) != nil {
				t.Fatalf("REST values %s label=%s => %d %s", name, label, rec.Code, rec.Body.String())
			}
			args["label"] = label
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_log_label_values", Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("MCP values %s label=%s: err=%v res=%+v", name, label, err, res)
			}
			var mcpValues []string
			rendertest.DecodeMCPText(t, res, &mcpValues)
			if !slices.Equal(mcpValues, *into) {
				t.Errorf("MCP values %s label=%s = %q, REST %q", name, label, mcpValues, *into)
			}
			delete(args, "label")
		}

		if len(types) > 1 || len(resources) > 1 {
			return got // GraphQL's resource and type are one value each.
		}
		gqlArgs := fmt.Sprintf(`resource:%q, startTime:%q, endTime:%q`, resources[0], start, end)
		if types != nil {
			gqlArgs += fmt.Sprintf(`, type:%q`, types[0])
		}
		data := runQuery(t, schema, `{ logs(`+gqlArgs+`) { logs { message } } types: logLabelValues(`+gqlArgs+`, label:"type") levels: logLabelValues(`+gqlArgs+`, label:"level") }`)
		lines := []string{}
		for _, row := range data["logs"].(map[string]any)["logs"].([]any) {
			lines = append(lines, row.(map[string]any)["message"].(string))
		}
		if !slices.Equal(lines, got.lines) {
			t.Errorf("GraphQL %s = %q, REST %q", name, lines, got.lines)
		}
		for key, want := range map[string][]string{"types": got.types, "levels": got.levels} {
			raw, _ := json.Marshal(data[key])
			var values []string
			if json.Unmarshal(raw, &values) != nil || !slices.Equal(values, want) {
				t.Errorf("GraphQL %s %s = %s, REST %q", name, key, raw, want)
			}
		}
		return got
	}

	for _, resources := range [][]string{{"web"}, {"web", postgresID}} {
		for _, types := range typesNamingNoLine {
			name := fmt.Sprintf("%q type=%q", resources, types)
			got := read(name, resources, types)
			if len(got.lines) != 0 || got.hasMore || got.nextStart != start || got.nextEnd != end {
				t.Errorf("%s = %+v, want no line, hasMore false and the window's cursors", name, got)
			}
			if len(got.types) != 0 || len(got.instance) != 0 || !slices.Equal(got.levels, renderListedValues[LabelLevel]) {
				t.Errorf("%s values: type %q, instance %q, level %q; want none, none and Render's eight levels", name, got.types, got.instance, got.levels)
			}
		}
		for _, tc := range typesReadAs {
			name := fmt.Sprintf("%q type=%q", resources, tc.sent)
			got, want := read(name, resources, tc.sent), read(name+" as sent", resources, tc.as)
			if len(want.lines) == 0 || !slices.Equal(got.lines, want.lines) || !slices.Equal(got.types, want.types) {
				t.Errorf("%s = %q (types %q), want the lines of type=%q: %q (types %q)", name, got.lines, got.types, tc.as, want.lines, want.types)
			}
		}
	}
	if got := read("web type=app&type=bogus", []string{"web"}, []string{"app", "bogus"}); !slices.Equal(got.lines, []string{"web app line"}) {
		t.Errorf("type=app&type=bogus = %q, want the app line", got.lines)
	}
	if got := read("web type=app&type=bogus beside a database", []string{"web", postgresID}, []string{"app", "bogus"}); !slices.Equal(got.lines, []string{"pg checkpoint", "web app line"}) {
		t.Errorf("type=app&type=bogus beside a database = %q, want both app lines", got.lines)
	}

	// A project view's type picks the view, so one that names no view is a
	// 400, as type=build is.
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{ logs(project:"prj-observed", type:"all") { logs { message } } }`})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "a project log view reads type=app or type=request") {
		t.Errorf("project view type=all errors = %v, want the view refusal", res.Errors)
	}

	// On a plan without request logs, a type naming no line asks for none:
	// it reads the empty page, while type=request beside it is refused as
	// type=request alone is.
	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return "hobby", nil })
	window := "&startTime=" + start + "&endTime=" + end
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&type=bogus"+window); rec.Code != http.StatusOK || len(decodeLogList(t, rec).Logs) != 0 {
		t.Errorf("Hobby type=bogus => %d %s, want an empty page", rec.Code, rec.Body.String())
	}
	alone := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&type=request"+window)
	mixed := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&type=request&type=bogus"+window)
	if alone.Code == http.StatusOK || mixed.Code != alone.Code || mixed.Body.String() != alone.Body.String() {
		t.Errorf("Hobby type=request&type=bogus => %d %s, want type=request's %d %s", mixed.Code, mixed.Body.String(), alone.Code, alone.Body.String())
	}

	// Authorization still comes first: a caller who may not read the logs
	// reads 403, never an empty page that says the filter was judged.
	svc.Base.Authz = denyLogChecker{}
	for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=type&", "/v1/logs/subscribe?"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path+"resource=web&type=bogus"+window, nil)
		req.Header.Set("Accept", "text/event-stream")
		serveSubscribe(t, svcMux(svc), rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("denied %stype=bogus => %d %s, want 403", path, rec.Code, rec.Body.String())
		}
	}
}

// A service's tail of a type that names no line stays open on keepalives and
// carries no line, on the dashboard's SSE and on the pinned Render CLI's
// WebSocket, as Render's tail with `type=bogus`, `type=all` or `type=` did for
// 25 seconds while the untyped one streamed 122 lines (2026-12-23); one
// naming app beside it streams the app lines.
func TestAServiceTailOfATypeNamingNoLineStaysOpenAndIdle(t *testing.T) {
	for _, resources := range [][]string{{"web"}, {"web", postgresID}} {
		for _, types := range append(slices.Clone(typesNamingNoLine), []string{"app", "bogus"}) {
			name := fmt.Sprintf("%q type=%q", resources, types)
			svc := newManagedTailService()
			svc.TailHeartbeatInterval = 20 * time.Millisecond
			query := url.Values{"resource": resources, "type": types, "startTime": {fixtureDay}}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?"+query.Encode(), nil)
			req.Header.Set("Accept", "text/event-stream")
			serveSubscribe(t, svcMux(svc), rec, req)
			body := rec.Body.String()
			reads := slices.Contains(types, LogTypeApp)
			switch {
			case rec.Code != http.StatusOK || strings.Contains(body, "event: error"):
				t.Errorf("tail %s = %d %q, want a stream", name, rec.Code, body)
			case reads && !strings.Contains(body, "from web"):
				t.Errorf("tail %s lacks the app line:\n%s", name, body)
			case !reads && (strings.Contains(body, "data:") || !strings.Contains(body, ": keepalive")):
				t.Errorf("tail %s = %q, want keepalives and no line", name, body)
			}
		}
	}

	svc := newManagedTailService()
	svc.TailHeartbeatInterval = 20 * time.Millisecond
	srv := revalidationTestServer(svc)
	defer srv.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource=web&type=bogus&startTime="+fixtureDay, nil)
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
	frames := make(chan error, 1)
	go func() {
		_, frame, err := conn.ReadMessage()
		if err == nil {
			err = fmt.Errorf("unexpected frame %s", frame)
		}
		frames <- err
	}()
	select {
	case <-pinged:
	case err := <-frames:
		t.Fatalf("WS type=bogus tail ended or sent a line: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("WS type=bogus tail sent no keepalive")
	}
}

func svcMux(svc *Service) *http.ServeMux {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	return mux
}
