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
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w6/363: Render answers an `instance` filter whose every value is empty
// (`instance=`) with the lines that name no instance (read live, read-only,
// with the reference account's Render CLI login, 2026-12-24). On a web
// service that is its request lines: a read naming no type, or type=request,
// answers every request line and none of the instances' own; type=build
// answers the empty page, and so does a database, whose lines name no
// instance in the API either. One empty value beside an instance id reads as
// the id alone. /logs/values agrees: type lists `request`, instance lists
// nothing. The tail streams the same lines. A deploy's rollout lines name no
// instance either: a read naming no type and type=app read them (w6/m1166).

const emptyInstanceRes = "srv-emptyinst000000001"

const (
	emptyInstanceAppLine     = "app listening on 10000"
	emptyInstanceRequestLine = "GET /ok 200"
	emptyInstanceBuildLine   = "buildkit step 1/3"
	emptyInstancePGLine      = "checkpoint complete"
)

type emptyInstanceFixture struct {
	svc        *Service
	schema     graphql.Schema
	cs         *mcp.ClientSession
	start, end string
	appInst    string // the app pod's public id
}

func newEmptyInstanceFixture(t *testing.T) emptyInstanceFixture {
	t.Helper()
	base := time.Date(2026, 12, 24, 6, 0, 0, 0, time.UTC)
	app := logTenantNSApp("web", logTestWS, emptyInstanceRes)
	app.Spec.Repo = rolloutRepo
	pod := podFor(app.Name, "web-pod-1")
	pod.Namespace = app.Namespace
	pg := sampleDatabase(postgresID)
	pgPod := databasePod(postgresID, postgresID+"-1")
	text := func(s string) func(int64) string { return func(int64) string { return s } }

	loki := newFrontendLoki(t,
		fakeStream{
			labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "container": "app", "type": LogTypeApp, "pod": pod.Name, "level": "info"},
			stamps: []int64{base.Add(5 * time.Second).UnixNano()},
			text:   text(emptyInstanceAppLine),
		},
		// Traefik's access log: a request stream carries no pod.
		fakeStream{
			labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "type": LogTypeRequest, "level": "info", "method": "GET", "status": "200"},
			stamps: []int64{base.Add(6 * time.Second).UnixNano()},
			text:   text(emptyInstanceRequestLine),
		},
		fakeStream{
			labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "container": "build", "type": LogTypeBuild, "pod": buildPod(4, "ei111")},
			stamps: []int64{base.Add(3 * time.Second).UnixNano()},
			text:   text(emptyInstanceBuildLine),
		},
		fakeStream{
			labels: map[string]string{"namespace": "default", "database": postgresID, "pod": pgPod.Name, "level": "info"},
			stamps: []int64{base.Add(7 * time.Second).UnixNano()},
			text:   text(emptyInstancePGLine),
		},
	)
	svc := newService(nil, app, pod, pg, pgPod)
	svc.History = NewLokiSource(loki.srv.URL, loki.srv.Client())
	svc.LabelValues = NewLokiLabelValuesSource(loki.srv.URL, loki.srv.Client())
	// A deploy whose narrated lines fall in the window: an empty instance
	// reads its rollout's, app lines that name no instance (w6/m1166), and
	// none of its build's.
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{{
			ID: "dep-ei00000000000000001", Generation: 4, Status: "live", Built: true, Commit: "abc1234",
			CreatedAt: base.Add(time.Second), StartedAt: base.Add(2 * time.Second), FinishedAt: base.Add(4 * time.Second),
			LiveURLs: []string{"https://web.onbex.co"},
		}}, nil
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	return emptyInstanceFixture{
		svc: svc, schema: schema, cs: connectTestMCP(t, svc),
		start: base.Format(time.RFC3339), end: base.Add(time.Minute).Format(time.RFC3339),
		appInst: ids.ServiceInstanceID(emptyInstanceRes, pod.Name),
	}
}

// lines reads resource's messages on surface with the given type and
// instance values.
func (fx emptyInstanceFixture) lines(t *testing.T, surface, resource, logType string, instance []string) []string {
	t.Helper()
	switch surface {
	case "REST":
		q := url.Values{"resource": {resource}, "instance": instance, "startTime": {fx.start}, "endTime": {fx.end}}
		if logType != "" {
			q.Set("type", logType)
		}
		return renderLogMessages(decodeLogList(t, serveREST(fx.svc, http.MethodGet, "/v1/logs?"+q.Encode())))
	case "GraphQL":
		args := fmt.Sprintf(`resource:%q, instance:%s, startTime:%q, endTime:%q`, resource, jsonList(instance), fx.start, fx.end)
		if logType != "" {
			args += fmt.Sprintf(`, type:%q`, logType)
		}
		data := runQuery(t, fx.schema, `{ logs(`+args+`) { logs { message } } }`)
		var out []string
		for _, raw := range data["logs"].(map[string]any)["logs"].([]any) {
			out = append(out, raw.(map[string]any)["message"].(string))
		}
		return out
	default:
		args := map[string]any{"resource": []string{resource}, "startTime": fx.start, "endTime": fx.end}
		if instance != nil {
			args["instance"] = instance
		}
		if logType != "" {
			args["type"] = []string{logType}
		}
		res, err := fx.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("MCP list_logs(%s %s %q): %v %+v", resource, logType, instance, err, res)
		}
		var out renderLogList
		rendertest.DecodeMCPText(t, res, &out)
		return renderLogMessages(out)
	}
}

// values reads the values label takes in resource's lines on surface.
func (fx emptyInstanceFixture) values(t *testing.T, surface, resource, label string, instance []string) []string {
	t.Helper()
	switch surface {
	case "REST":
		q := url.Values{"resource": {resource}, "label": {label}, "instance": instance, "startTime": {fx.start}, "endTime": {fx.end}}
		rec := serveREST(fx.svc, http.MethodGet, "/v1/logs/values?"+q.Encode())
		var out []string
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("REST values (%s %s %q) = %d %s", resource, label, instance, rec.Code, rec.Body.String())
		}
		return out
	case "GraphQL":
		data := runQuery(t, fx.schema, fmt.Sprintf(`{ logLabelValues(resource:%q, label:%q, instance:%s, startTime:%q, endTime:%q) }`, resource, label, jsonList(instance), fx.start, fx.end))
		out := []string{}
		for _, v := range data["logLabelValues"].([]any) {
			out = append(out, v.(string))
		}
		return out
	default:
		args := map[string]any{"resource": []string{resource}, "label": label, "instance": instance, "startTime": fx.start, "endTime": fx.end}
		res, err := fx.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_log_label_values", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("MCP list_log_label_values(%s %s %q): %v %+v", resource, label, instance, err, res)
		}
		out := []string{}
		rendertest.DecodeMCPText(t, res, &out)
		return out
	}
}

func jsonList(values []string) string {
	raw, _ := json.Marshal(append([]string{}, values...))
	return string(raw)
}

func TestAnEmptyInstanceReadsTheLinesThatNameNone(t *testing.T) {
	fx := newEmptyInstanceFixture(t)
	empty := []string{""}
	// The deploy's live line and its URL block, newest first as a read
	// answers them.
	rollout := append([]string{rendersLive}, rendersBlock(rendersURLLine("https://web.onbex.co"))...)
	slices.Reverse(rollout)
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		for _, tc := range []struct {
			name, resource, logType string
			instance                []string
			want                    []string
		}{
			{"no type", emptyInstanceRes, "", empty, append([]string{emptyInstanceRequestLine}, rollout...)},
			{"two empty values", emptyInstanceRes, "", []string{"", ""}, append([]string{emptyInstanceRequestLine}, rollout...)},
			{"type=request", emptyInstanceRes, LogTypeRequest, empty, []string{emptyInstanceRequestLine}},
			{"type=app", emptyInstanceRes, LogTypeApp, empty, rollout},
			// Neither the build pod's lines nor the deploy's narration.
			{"type=build", emptyInstanceRes, LogTypeBuild, empty, nil},
			{"a database", postgresID, "", empty, nil},
			// One empty value beside an id reads as the id alone.
			{"beside an id", emptyInstanceRes, "", []string{"", fx.appInst}, []string{emptyInstanceAppLine}},
			// The control: an id reads its instance's own lines.
			{"an id", emptyInstanceRes, "", []string{fx.appInst}, []string{emptyInstanceAppLine}},
		} {
			if got := fx.lines(t, surface, tc.resource, tc.logType, tc.instance); !slices.Equal(got, tc.want) {
				t.Errorf("%s %s instance=%q = %q, want %q", surface, tc.name, tc.instance, got, tc.want)
			}
		}
		// The build read without the filter holds lines the empty value
		// leaves out, so its empty page above is the filter's. It holds no
		// rollout line.
		if got := fx.lines(t, surface, emptyInstanceRes, LogTypeBuild, nil); !slices.Contains(got, emptyInstanceBuildLine) ||
			!slices.Contains(got, rolloutBuilding) || slices.Contains(got, rendersLive) {
			t.Errorf("%s type=build with no instance = %q, want the build pod's and the deploy's build lines", surface, got)
		}

		for _, tc := range []struct {
			name, resource, label string
			want                  []string
		}{
			{"type", emptyInstanceRes, LabelType, []string{LogTypeRequest}},
			{"instance", emptyInstanceRes, LabelInstance, []string{}},
			{"build", emptyInstanceRes, LabelBuild, []string{}},
			{"resource", emptyInstanceRes, LabelResource, []string{emptyInstanceRes}},
			{"database type", postgresID, LabelType, []string{}},
			{"database resource", postgresID, LabelResource, []string{}},
		} {
			if got := fx.values(t, surface, tc.resource, tc.label, empty); !slices.Equal(got, tc.want) {
				t.Errorf("%s values %s instance=\"\" = %q, want %q", surface, tc.name, got, tc.want)
			}
		}
	}
}

// The tail streams what the read answers: a service's request lines, and
// none of its instances' own, on the Render CLI's WebSocket and on SSE alike.
func TestAnEmptyInstanceTailStreamsTheLinesThatNameNone(t *testing.T) {
	// serve starts a service of its own for each read. Its request line is
	// stamped a second ahead, so the store answers it only once the tail has
	// had that second to send the app line, stamped half a second earlier: an
	// empty-instance read, which ends at the request line, would show an app
	// line it should not send.
	serve := func(t *testing.T) (*httptest.Server, string) {
		t.Helper()
		opened := time.Now().UTC()
		app := logTenantNSApp("web", logTestWS, emptyInstanceRes)
		pod := podFor(app.Name, "web-pod-1")
		pod.Namespace = app.Namespace
		loki := newFrontendLoki(t, fakeStream{
			labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "type": LogTypeRequest, "level": "info", "method": "GET", "status": "200"},
			stamps: []int64{opened.Add(time.Second).UnixNano()},
			text:   func(int64) string { return emptyInstanceRequestLine },
		})
		svc := newService(map[string][]string{pod.Name: {opened.Add(500*time.Millisecond).Format(time.RFC3339Nano) + " " + emptyInstanceAppLine}}, app, pod)
		svc.History = NewLokiSource(loki.srv.URL, loki.srv.Client())
		svc.RequestPollInterval = 10 * time.Millisecond
		svc.TailRelistInterval = 20 * time.Millisecond
		srv := revalidationTestServer(svc)
		t.Cleanup(srv.Close)
		return srv, opened.Add(-time.Second).Format(time.RFC3339)
	}

	// read follows a new service's tail until it has sent every line in want,
	// in any order, and reports every message it sent up to then.
	read := func(t *testing.T, transport string, q url.Values, want ...string) []string {
		t.Helper()
		srv, startTime := serve(t)
		q = maps.Clone(q)
		q.Set("startTime", startTime)
		var got []string
		complete := func() bool {
			return !slices.ContainsFunc(want, func(line string) bool { return !slices.Contains(got, line) })
		}
		deadline := time.Now().Add(5 * time.Second)
		if transport == "WebSocket" {
			conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?"+q.Encode(), nil)
			if err != nil {
				t.Fatalf("WebSocket %s: %v", q.Encode(), err)
			}
			defer conn.Close()
			_ = conn.SetReadDeadline(deadline)
			for {
				_, payload, err := conn.ReadMessage()
				if err != nil {
					t.Fatalf("WebSocket %s after %q: %v", q.Encode(), got, err)
				}
				var line renderLog
				if err := json.Unmarshal(payload, &line); err != nil {
					t.Fatalf("frame %s: %v", payload, err)
				}
				if got = append(got, line.Message); complete() {
					return got
				}
			}
		}
		ctx, cancel := context.WithDeadline(context.Background(), deadline)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/v1/logs/subscribe?"+q.Encode(), nil)
		req.Header.Set("Accept", "text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("SSE %s: %v", q.Encode(), err)
		}
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			data, ok := strings.CutPrefix(sc.Text(), "data: ")
			if !ok {
				continue
			}
			var line renderLog
			if err := json.Unmarshal([]byte(data), &line); err != nil {
				t.Fatalf("SSE event %s: %v", data, err)
			}
			if got = append(got, line.Message); complete() {
				return got
			}
		}
		t.Fatalf("SSE %s ended after %q: %v", q.Encode(), got, sc.Err())
		return nil
	}

	for _, transport := range []string{"WebSocket", "SSE"} {
		q := url.Values{"resource": {emptyInstanceRes}}
		// The control: with no instance filter the tail sends both lines, or
		// read fails at its deadline. It sends each as it gets it, the app line
		// from the pod and the request line from the store, so their order is
		// not fixed (ADR010).
		read(t, transport, q, emptyInstanceAppLine, emptyInstanceRequestLine)
		for _, logType := range []string{"", LogTypeRequest} {
			q.Set("instance", "")
			q.Del("type")
			if logType != "" {
				q.Set("type", logType)
			}
			if got := read(t, transport, q, emptyInstanceRequestLine); !slices.Equal(got, []string{emptyInstanceRequestLine}) {
				t.Errorf("%s type=%q instance= = %q, want the request line alone", transport, logType, got)
			}
		}
	}
}

// On the pinned Loki (BEX_TEST_LOKI_URL), the selector an empty instance
// becomes reads the streams with no pod label: a service's request lines,
// none of its app or build lines, and no pod value.
func TestAnEmptyInstanceSelectsTheStreamsWithNoPodOnThePinnedLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	ns := fmt.Sprintf("w6-363-%d", time.Now().UnixNano())
	now := time.Now()
	since := now.Add(-time.Minute)
	n := 0
	push := func(labels map[string]string, line string) {
		t.Helper()
		n++
		labels["namespace"], labels["app"] = ns, "web"
		values := [][2]string{{strconv.FormatInt(since.Add(time.Duration(n)*time.Second).UnixNano(), 10), line}}
		body, _ := json.Marshal(map[string]any{"streams": []any{map[string]any{"stream": labels, "values": values}}})
		resp, err := http.Post(base+"/loki/api/v1/push", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("push: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			t.Fatalf("push: HTTP %d", resp.StatusCode)
		}
	}
	push(map[string]string{"container": "app", "type": LogTypeApp, "pod": "web-1", "level": "info"}, emptyInstanceAppLine)
	push(map[string]string{"type": LogTypeRequest, "method": "GET", "status": "200", "level": "info"}, emptyInstanceRequestLine)
	push(map[string]string{"container": "build", "type": LogTypeBuild, "pod": "bld-web-gen-4-ei111"}, emptyInstanceBuildLine)

	query := func(types ...string) LogQuery {
		return LogQuery{App: "web", Types: types, Instance: []string{noInstance}, Since: since, End: now, Limit: 100, Direction: DirectionForward}.normalized()
	}
	for _, tc := range []struct {
		types []string
		want  []string
	}{
		{nil, []string{emptyInstanceRequestLine}},
		{[]string{LogTypeRequest}, []string{emptyInstanceRequestLine}},
		{[]string{LogTypeApp}, []string{}},
		{[]string{LogTypeBuild}, []string{}},
	} {
		entries, err := NewLokiSource(base, nil)(context.Background(), ns, query(tc.types...))
		if err != nil {
			t.Fatalf("type=%v: %v", tc.types, err)
		}
		if got := entryStamps(entries); !slices.Equal(got, tc.want) {
			t.Errorf("type=%v with an empty instance = %q, want %q", tc.types, got, tc.want)
		}
	}
	values := NewLokiLabelValuesSource(base, nil)
	for label, want := range map[string][]string{LabelType: {LogTypeRequest}, LabelInstance: nil} {
		got, err := values(context.Background(), ns, label, query())
		if err != nil {
			t.Fatalf("%s values: %v", label, err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s values with an empty instance = %q, want %q", label, got, want)
		}
	}
}
