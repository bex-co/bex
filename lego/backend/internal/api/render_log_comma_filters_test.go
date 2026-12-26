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
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w6/399: Render's /v1/logs, /logs/values and /logs/subscribe split each
// value of every list filter at its commas, an encoded comma too, and read
// the parts as values sent one by one (read live 2026-12-25 with the
// reference account's Render CLI login, on its running web services), where
// bex read `level=info,warning` as one level that names no line:
//
//   - `level=info,warning`, `type=request,app`, `statusCode=403,404`,
//     `method=POST,GET`, `path=/zzz,/graphql`, `build=<a>,<b>` and
//     `resource=<a>,<b>` read both values' lines;
//   - a part keeps its spaces (`level=warning, info` reads the warning lines
//     alone), and a blank part reads as a blank value (w6/383): `level=,`
//     every line, `type=,` none, `task=,` every line;
//   - a comma in a text term, a path, a `*` pattern or a `/…/` regex splits
//     it too: `text=/agent-t{1}raffic/` reads its lines and
//     `text=/agent-t{1,3}raffic/` none, as its parts are literals;
//   - each part is judged as it is alone: `instance=<id>,bogus` answers 400
//     `invalid instance ID bogus` and `resource=<srv>,srv-zzz…` 404 `not
//     found: service: srv-zzz…`, on the tail before it streams too.
//
// Render's MCP server sends each array element to that read as one value
// (render-mcp-server pkg/logs/tools.go), so its tools split alike, and
// GraphQL splits its lists, its type and its text the same way. bex's store
// is a Loki that records what each read asks of it, so a split's reading is
// the store reads of the request that sends the parts one by one.
func TestRenderLogReadsSplitACommaJoinedFilterValueAsRendersDo(t *testing.T) {
	api := eventsApp()
	api.Name = "api"
	api.Labels = map[string]string{store.LabelAppID: "srv-2", core.LabelTenant: "tea-a"}
	p := newLogReadProbe(t, eventsApp(), api)
	for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=type&"} {
		path += "ownerId=tea-a&resource=srv-1" + p.window
		for split, alike := range map[string]string{
			"level=info,warning":               "level=info&level=warning",
			"level=info%2Cwarning":             "level=info&level=warning",
			"level=warning,%20info":            "level=warning&level=%20info",
			"level=,":                          "",
			"level=,debug":                     "level=debug",
			"type=request,app":                 "type=request&type=app",
			"type=app,bogus":                   "type=app",
			"type=,":                           "type=bogus",
			"type=,request":                    "type=request",
			"instance=srv-1-abcde,srv-1-zzzzz": "instance=srv-1-abcde&instance=srv-1-zzzzz",
			"instance=,":                       "instance=&instance=",
			"instance=,srv-1-abcde":            "instance=srv-1-abcde",
			"host=x.example,a.example":         "host=x.example&host=a.example",
			"host=,":                           "",
			"statusCode=403,404":               "statusCode=403&statusCode=404",
			"statusCode=,403":                  "statusCode=403",
			"method=POST,GET":                  "method=POST&method=GET",
			"method=,":                         "",
			"path=/zzz,/graphql":               "path=/zzz&path=/graphql",
			"path=*,*":                         "path=*&path=*",
			"path=,":                           "",
			"text=agent,zzz":                   "text=agent&text=zzz",
			"text=,":                           "",
			"text=,zzz":                        "text=zzz",
			"text=/a%7B1,3%7D/":                "text=/a%7B1&text=3%7D/",
			"text=/zz/,/agent/":                "text=/zz/&text=/agent/",
			"build=bld-x,bld-y":                "build=bld-x&build=bld-y",
			"build=,":                          "build=",
			"build=,bld-y":                     "build=bld-y",
			"type=build&build=,":               "type=bogus",
			"sandbox=sbx-a,sbx-b":              "sandbox=sbx-a&sandbox=sbx-b",
			"sandbox=,":                        "",
			"task=,":                           "",
			"taskRun=,":                        "",
			"task=foo,bar":                     "task=foo&task=bar",
			"taskRun=foo,bar":                  "taskRun=foo&taskRun=bar",
		} {
			got, want := p.read(path+"&"+split), p.read(path+"&"+alike)
			if got.status != want.status || got.body != want.body || !slices.Equal(got.store, want.store) {
				t.Errorf("GET %s&%s = %d %s, store %q\nwant it read as &%s: %d %s, store %q", path, split, got.status, got.body, got.store, alike, want.status, want.body, want.store)
			}
		}
		// Both levels read the store, where one value naming neither would
		// read it once for a level no line has.
		if got, one := p.read(path+"&level=info,warning"), p.read(path+"&level=info"); got.status != http.StatusOK || len(got.store) == 0 || slices.Equal(got.store, one.store) {
			t.Errorf("GET %s&level=info,warning = %d %s, store %q; want 200 and store reads other than level=info's %q", path, got.status, got.body, got.store, one.store)
		}
		// A task's blank parts are no task, which bex refuses by name.
		if got := p.read(path + "&task=foo,"); got.status != http.StatusBadRequest || !strings.Contains(got.body, `log filter \"task\" is not supported`) {
			t.Errorf("GET %s&task=foo, = %d %s, want bex's refusal of a task", path, got.status, got.body)
		}
		// Each part is judged as it is alone.
		if got := p.read(path + "&instance=srv-1-abcde,bogus"); got.status != http.StatusBadRequest || !strings.Contains(got.body, `"message":"invalid instance ID bogus"`) {
			t.Errorf("GET %s&instance=srv-1-abcde,bogus = %d %s, want 400 invalid instance ID bogus", path, got.status, got.body)
		}
	}

	// A resource list reads every resource it names, and a blank part none.
	for _, path := range []string{"/v1/logs?ownerId=tea-a", "/v1/logs/values?label=type&ownerId=tea-a"} {
		path += p.window
		for split, alike := range map[string]string{
			"resource=srv-1,srv-2":       "resource=srv-1&resource=srv-2",
			"resource=srv-1%2Csrv-2":     "resource=srv-1&resource=srv-2",
			"resource=srv-1,":            "resource=srv-1",
			"resource=,srv-2":            "resource=srv-2",
			"resource=,":                 "resource=&resource=",
			"resource=srv-1,srv-zzzzzzz": "resource=srv-1&resource=srv-zzzzzzz",
		} {
			got, want := p.read(path+"&"+split), p.read(path+"&"+alike)
			if got.status != want.status || got.body != want.body || !slices.Equal(got.store, want.store) {
				t.Errorf("GET %s&%s = %d %s, store %q\nwant it read as &%s: %d %s, store %q", path, split, got.status, got.body, got.store, alike, want.status, want.body, want.store)
			}
		}
		if got, one := p.read(path+"&resource=srv-1,srv-2"), p.read(path+"&resource=srv-1"); got.status != http.StatusOK || len(got.store) <= len(one.store) {
			t.Errorf("GET %s&resource=srv-1,srv-2 = %d %s, store %q; want 200 and more store reads than srv-1's %q", path, got.status, got.body, got.store, one.store)
		}
		if got := p.read(path + "&resource=srv-1,srv-zzzzzzz"); got.status != http.StatusNotFound || !strings.Contains(got.body, `"message":"not found: service: srv-zzzzzzz"`) {
			t.Errorf("GET %s&resource=srv-1,srv-zzzzzzz = %d %s, want 404 not found: service: srv-zzzzzzz", path, got.status, got.body)
		}
	}

	// The tail splits alike: it streams a list, and judges each part before
	// it streams.
	for _, query := range []string{"resource=srv-1,srv-2", "resource=srv-1&type=request,app", "resource=srv-1&level=,", "resource=srv-1&task=,", "resource=srv-1&taskRun=,"} {
		t.Run("tail "+query, func(t *testing.T) {
			t.Parallel()
			if status, body := p.tail("ownerId=tea-a&" + query); status != http.StatusOK || strings.Contains(body, "invalid") || strings.Contains(body, "not supported") {
				t.Errorf("GET /logs/subscribe?%s = %d %s, want it to stream", query, status, body)
			}
		})
	}
	for query, want := range map[string]struct {
		status int
		body   string
	}{
		"resource=srv-1&instance=srv-1-abcde,bogus": {http.StatusBadRequest, "invalid instance ID bogus"},
		"resource=srv-1,srv-zzzzzzz":                {http.StatusNotFound, "not found: service: srv-zzzzzzz"},
	} {
		if status, body := p.tail("ownerId=tea-a&" + query); status != want.status || !strings.Contains(body, want.body) {
			t.Errorf("GET /logs/subscribe?%s = %d %s, want %d %s", query, status, body, want.status, want.body)
		}
	}
	gotStatus, gotBody := p.tail("ownerId=tea-a&resource=,")
	wantStatus, wantBody := p.tail("ownerId=tea-a&resource=&resource=")
	if gotStatus != wantStatus || gotBody != wantBody {
		t.Errorf("GET /logs/subscribe?resource=, = %d %s, want it read as resource=&resource=: %d %s", gotStatus, gotBody, wantStatus, wantBody)
	}

	// GraphQL splits its lists, its type and its text; MCP its arrays.
	rest := func(query string) logReading {
		return p.read("/v1/logs?ownerId=tea-a&resource=srv-1" + p.window + "&" + query)
	}
	for _, tc := range []struct {
		name      string
		got, want logReading
	}{
		{`GraphQL level:["info,warning"]`, p.gql(`, level:[\"info,warning\"]`), p.gql(`, level:[\"info\", \"warning\"]`)},
		{`GraphQL build:[","]`, p.gql(`, build:[\",\"]`), p.gql(`, build:[\"\"]`)},
		{`GraphQL type:"request,app"`, p.gql(`, type:\"request,app\"`), rest("type=request&type=app")},
		{`GraphQL type:","`, p.gql(`, type:\",\"`), rest("type=bogus")},
		{`GraphQL text:"agent,zzz"`, p.gql(`, text:\"agent,zzz\"`), rest("text=agent&text=zzz")},
		{`MCP level:["info,warning"]`, p.mcp(map[string]any{"level": []string{"info,warning"}}), p.mcp(map[string]any{"level": []string{"info", "warning"}})},
		{`MCP type:["request,app"]`, p.mcp(map[string]any{"type": []string{"request,app"}}), p.mcp(map[string]any{"type": []string{"request", "app"}})},
		{`MCP text:["/a{1,3}/"]`, p.mcp(map[string]any{"text": []string{"/a{1,3}/"}}), p.mcp(map[string]any{"text": []string{"/a{1", "3}/"}})},
		{`MCP resource:["srv-1,srv-2"]`, p.mcp(map[string]any{"resource": []string{"srv-1,srv-2"}}), p.mcp(map[string]any{"resource": []string{"srv-1", "srv-2"}})},
		{`MCP resource:["srv-1,"]`, p.mcp(map[string]any{"resource": []string{"srv-1,"}}), p.mcp(map[string]any{"resource": []string{"srv-1"}})},
	} {
		if tc.got.status != tc.want.status || !slices.Equal(tc.got.store, tc.want.store) {
			t.Errorf("%s = %d %s, store %q; want %d %s, store %q", tc.name, tc.got.status, tc.got.body, tc.got.store, tc.want.status, tc.want.body, tc.want.store)
		}
	}
}
