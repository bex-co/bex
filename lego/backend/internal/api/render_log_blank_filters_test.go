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

package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logs"
)

// w6/383: Render's /v1/logs, /logs/values and /logs/subscribe take a blank
// value of every array filter, alone and beside another value (read live
// 2026-12-24 with the reference account's Render CLI login, on its running
// web service), where bex's gate refused one alone with `invalid query
// parameter "<name>"`:
//
//   - a blank text, level, host, statusCode, method, path, sandbox, task or
//     taskRun reads as though the filter were absent, and beside another
//     value as that value alone (`level=&level=debug` reads no line);
//   - a blank build reads the lines that name no build (`type=build&build=`
//     reads none, `label=type&build=` lists app and request), and beside a
//     build id the id alone, as a blank instance reads the lines that name no
//     instance (w6/363);
//   - a blank type names no line (`type=` reads none), and beside a type
//     reads that type.
//
// The tail streams each, and a value beside the blank is judged as it is
// alone. bex's store is a Loki that records what each read asks of it, so a
// blank's reading is the store reads of the request that reads alike.
// GraphQL and MCP read a blank alike.
func TestRenderLogReadsReadABlankFilterValueAsRendersDo(t *testing.T) {
	const instanceID = "srv-1-abcde"
	app := eventsApp()
	var mu sync.Mutex
	var storeReads []string
	loki := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		storeReads = append(storeReads, r.URL.Path+" "+r.URL.Query().Get("query"))
		mu.Unlock()
		if strings.Contains(r.URL.Path, "/label/") {
			_, _ = w.Write([]byte(`{"status":"success","data":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[]}}`))
	}))
	t.Cleanup(loki.Close)
	h, srv := serverWith(t, &core.Base{Client: fakeClient(app), Namespace: "default", Authz: &fakeChecker{allow: true}, Plans: proPlan()}, Deps{
		LogHistory:     logs.NewLokiSource(loki.URL, loki.Client()),
		LogLabelValues: logs.NewLokiLabelValuesSource(loki.URL, loki.Client()),
		PodLogsFollow: func(ctx context.Context, _, _, _ string, _ time.Time) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("")), nil
		},
	})
	// reading is a read's status, body and the store reads it made.
	type reading struct {
		status int
		body   string
		store  []string
	}
	observe := func(serve func() (int, string)) reading {
		t.Helper()
		mu.Lock()
		storeReads = nil
		mu.Unlock()
		status, body := serve()
		mu.Lock()
		defer mu.Unlock()
		// A read asks the store concurrently, and a text scan may ask a
		// window more than once: the reading is the set of asks.
		store := slices.Clone(storeReads)
		slices.Sort(store)
		return reading{status, body, slices.Compact(store)}
	}
	read := func(path string) reading {
		t.Helper()
		return observe(func() (int, string) {
			rec := do(t, h, http.MethodGet, path, testToken, "")
			return rec.Code, strings.TrimSpace(rec.Body.String())
		})
	}
	now := currentHour()
	window := "&startTime=" + now.Add(-time.Hour).Format(time.RFC3339) + "&endTime=" + now.Format(time.RFC3339)
	for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=type&"} {
		path += "ownerId=tea-a&resource=srv-1" + window
		for blank, alike := range map[string]string{
			// Alone, as though absent.
			"level=": "", "host=": "", "statusCode=": "", "method=": "", "path=": "",
			"text=": "", "sandbox=": "", "task=": "", "taskRun=": "",
			"level=&level=": "", "text=&text=": "",
			// Beside another value, that value alone: bex refuses a sandbox
			// on a service and every task, so those beside a blank too.
			"level=&level=debug": "level=debug", "level=debug&level=": "level=debug",
			"host=&host=a.example": "host=a.example", "statusCode=&statusCode=500": "statusCode=500",
			"method=&method=PATCH": "method=PATCH", "path=&path=/a": "path=/a", "text=&text=zz": "text=zz",
			"sandbox=&sandbox=sbx-x": "sandbox=sbx-x", "task=&task=x": "task=x", "taskRun=&taskRun=x": "taskRun=x",
			// A build: alone the lines that name no build, the app and
			// request lines; beside an id the id alone.
			"build=":             "type=app&type=request",
			"build=&build=bld-x": "build=bld-x",
			"type=build&build=":  "type=bogus",
			"type=app&build=":    "type=app",
			// An instance beside an id reads the id alone (w6/363).
			"instance=&instance=" + instanceID: "instance=" + instanceID,
			// A type names no line, and beside a type reads that type, as
			// one that names no line does (w6/346).
			"type=":              "type=bogus",
			"type=&type=request": "type=request",
		} {
			got, want := read(path+"&"+blank), read(path+"&"+alike)
			if got.status != want.status || got.body != want.body || !slices.Equal(got.store, want.store) {
				t.Errorf("GET %s&%s = %d %s, store %q\nwant it read as &%s: %d %s, store %q", path, blank, got.status, got.body, got.store, alike, want.status, want.body, want.store)
			}
		}
		// A blank alone reads the store, and a filter that names no line
		// does not.
		if got := read(path + "&level="); got.status != http.StatusOK || len(got.store) == 0 {
			t.Errorf("GET %s&level= = %d %s, store %q, want 200 and a store read", path, got.status, got.body, got.store)
		}
		for _, none := range []string{"type=", "type=build&build="} {
			if got := read(path + "&" + none); got.status != http.StatusOK || len(got.store) != 0 {
				t.Errorf("GET %s&%s = %d %s, store %q, want 200 and no store read", path, none, got.status, got.body, got.store)
			}
		}
		// A value beside a blank is judged as it is alone.
		for query, want := range map[string]string{
			"instance=&instance=bogus": "invalid instance ID bogus",
			"instance=bogus&instance=": "invalid instance ID bogus",
		} {
			if got := read(path + "&" + query); got.status != http.StatusBadRequest || !strings.Contains(got.body, `"message":"`+want+`"`) {
				t.Errorf("GET %s&%s = %d %s, want 400 %q", path, query, got.status, got.body, want)
			}
		}
	}

	// The tail streams each blank, and judges a value beside one as it does
	// alone.
	tail := func(query string) (int, string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?ownerId=tea-a&resource=srv-1&"+query, nil).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer "+testToken)
		req.Header.Set("Accept", "text/event-stream")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	for _, name := range renderLogArrayFilters {
		if name == "resource" {
			continue
		}
		for _, query := range []string{name + "=", name + "=&" + name + "="} {
			if status, body := tail(query); status != http.StatusOK || strings.Contains(body, "invalid") {
				t.Errorf("GET /logs/subscribe?%s = %d %s, want it to stream", query, status, body)
			}
		}
	}
	if status, body := tail("instance=&instance=bogus"); status != http.StatusBadRequest || !strings.Contains(body, "invalid instance ID bogus") {
		t.Errorf("GET /logs/subscribe?instance=&instance=bogus = %d %s, want 400 invalid instance ID bogus", status, body)
	}

	gql := func(args string) reading {
		t.Helper()
		return observe(func() (int, string) {
			rec := do(t, h, http.MethodPost, "/graphql", testToken, `{"query":"{ logs(resource:\"srv-1\", startTime:\"`+now.Add(-time.Hour).Format(time.RFC3339)+`\", endTime:\"`+now.Format(time.RFC3339)+`\"`+args+`){ logs { message } } }"}`)
			return rec.Code, rec.Body.String()
		})
	}
	caller := core.Identity{Subject: "client-1", Method: "api_key"}
	mcpRead := func(args map[string]any) reading {
		t.Helper()
		args["resource"] = []string{"srv-1"}
		args["startTime"] = now.Add(-time.Hour).Format(time.RFC3339)
		args["endTime"] = now.Format(time.RFC3339)
		return observe(func() (int, string) {
			res := mcpCall(t, srv, caller, "list_logs", args)
			if res.IsError {
				return http.StatusBadRequest, mcpText(res)
			}
			return http.StatusOK, mcpText(res)
		})
	}
	// GraphQL takes one type: the lines that name no build are REST's
	// app and request lines.
	appAndRequest := read("/v1/logs?ownerId=tea-a&resource=srv-1&type=app&type=request" + window)
	for _, tc := range []struct {
		name      string
		got, want reading
	}{
		{"GraphQL level:[\"\"]", gql(`, level:[\"\"]`), gql(``)},
		{"GraphQL level:[\"\",\"debug\"]", gql(`, level:[\"\", \"debug\"]`), gql(`, level:[\"debug\"]`)},
		{"GraphQL build:[\"\"]", gql(`, build:[\"\"]`), appAndRequest},
		{"MCP level:[\"\"]", mcpRead(map[string]any{"level": []string{""}}), mcpRead(map[string]any{})},
		{"MCP host:[\"\",\"a.example\"]", mcpRead(map[string]any{"host": []string{"", "a.example"}}), mcpRead(map[string]any{"host": []string{"a.example"}})},
		{"MCP build:[\"\"]", mcpRead(map[string]any{"build": []string{""}}), mcpRead(map[string]any{"type": []string{"app", "request"}})},
	} {
		if tc.got.status != tc.want.status || !slices.Equal(tc.got.store, tc.want.store) {
			t.Errorf("%s = %d %s, store %q; want %d %s, store %q", tc.name, tc.got.status, tc.got.body, tc.got.store, tc.want.status, tc.want.body, tc.want.store)
		}
	}
}
