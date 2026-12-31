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
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w6/540: how Render's /v1/logs, /logs/values and /logs/subscribe compare a
// filter with a line, read live on 2026-12-31 with the reference account's
// Render CLI login on its running web services, and list_logs of its MCP
// server alike:
//
//   - a level, method, host or path compares without case, and a `/…/` one is
//     an expression of the whole value;
//   - a `/…/` text is found anywhere in a line, without case;
//   - a `*` alone counts for nothing, as a blank value does (w6/383), but a
//     path's, which reads the request lines;
//   - a type compares with case, and takes both patterns;
//   - `4xx` is no status class: it names no line, where `4*` and `/4../` do.
//
// The store is a Loki that records what each read asks of it, so a reading is
// the LogQL sent; TestRenderLogFiltersReadTheLinesOnThePinnedLoki reads lines.
func TestRenderLogFiltersCompareAsRendersDo(t *testing.T) {
	p := newLogReadProbe(t, eventsApp())
	const scope = "ownerId=tea-a&resource=srv-1"
	same := func(name string, got, want logReading) {
		t.Helper()
		if got.status != want.status || !slices.Equal(got.store, want.store) {
			t.Errorf("%s = %d %s, store %q\nwant %d %s, store %q", name, got.status, got.body, got.store, want.status, want.body, want.store)
		}
	}
	// Each query reads as the other does.
	alike := []struct{ query, as string }{
		{"method=get", "method=GET"},
		{"method=Head&method=get", "method=HEAD&method=GET"},
		{"level=INFO", "level=info"},
		{"level=Error", "level=error"},
		{"level=DEBUG&level=Warning", "level=debug&level=warning"},
		{"level=*", ""}, {"method=*", ""}, {"host=*", ""}, {"statusCode=*", ""}, {"text=*", ""}, {"text=**", ""},
		{"method=*&method=HEAD", "method=HEAD"},
		{"level=*,debug", "level=debug"},
		{"path=*", "path=/*"},
		{"path=*,/dash", "path=/*,/dash"},
		{"type=*", "type=app&type=build&type=request"},
		{"type=req*", "type=request"},
		{"type=/ap.*/", "type=app"},
		{"type=/app|request/", "type=app&type=request"},
		{"type=*u*", "type=build&type=request"},
		{"type=/ap/", "type=bogus"},
		{"type=REQ*", "type=bogus"},
		{"type=REQUEST", "type=bogus"},
	}
	for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=type&", "/v1/logs/values?label=statusCode&"} {
		path += scope + p.window
		for _, tc := range alike {
			same("GET "+path+"&"+tc.query, p.read(path+"&"+tc.query), p.read(path+"&"+tc.as))
		}
	}
	for _, tc := range alike {
		got, want := map[string]any{}, map[string]any{}
		for args, query := range map[*map[string]any]string{&got: tc.query, &want: tc.as} {
			values, err := url.ParseQuery(query)
			if err != nil {
				t.Fatal(err)
			}
			for name, v := range values {
				(*args)[name] = v
			}
		}
		same("list_logs "+tc.query, p.mcp(got), p.mcp(want))
	}

	// What a value asks of the store: a listed method and level by its stream
	// label alone, and the rest as an expression of the whole value.
	const requests = `{namespace="default", app="web", app_id=~"srv-1|", type="request"`
	const fields = ` | json request_path="RequestPath", request_host="RequestHost" | `
	for query, want := range map[string]string{
		"method=get":              requests + `, method="GET"}`,
		"method=/GE/":             requests + `, method=~"(?i)^((?:GE)|other)$"} | json request_method="RequestMethod" | method!~"other" or request_method=~"(?i)^((?:GE))$"`,
		"level=WARNING":           requests + `, level="warning"}`,
		"level=/warn.*/":          requests + `, level=~"(?i)^((?:warn.*))$"}`,
		"statusCode=404":          requests + `, status="404"}`,
		"statusCode=4*":           requests + `, status=~"^(4.*)$"}`,
		"statusCode=/4../":        requests + `, status=~"(?i)^((?:4..))$"}`,
		"statusCode=4xx":          requests + `, status="4xx"} | json request_status="DownstreamStatus" | status!~"4xx" or request_status=~"(?i)^(4xx)$"`,
		"host=WEB.Example":        requests + `}` + fields + `request_host=~"(?i)^(WEB\\.Example)$"`,
		"host=/web/":              requests + `}` + fields + `request_host=~"(?i)^((?:web))$"`,
		"path=/AUTH/login":        requests + `}` + fields + `request_path=~"(?i)^(/AUTH/login)$"`,
		"path=/auth/login/":       requests + `}` + fields + `request_path=~"(?i)^(/auth/login/|(?:auth/login))$"`,
		"path=/.auth.*/&path=a/b": requests + `}` + fields + `request_path=~"(?i)^(/\\.auth\\.\\*/|(?:.auth.*)|/a/b)$"`,
		"path=*":                  requests + `}` + fields + `request_path=~"^(/.*)$"`,
	} {
		got := p.read("/v1/logs?" + scope + p.window + "&type=request&" + query)
		if got.status != http.StatusOK || !slices.Equal(got.store, []string{"/loki/api/v1/query_range " + want}) {
			t.Errorf("GET /v1/logs?type=request&%s = %d %s, store\n%q, want\n%q", query, got.status, got.body, got.store, want)
		}
	}

	same("GraphQL method get", p.gql(`, method:[\"get\"]`), p.gql(`, method:[\"GET\"]`))
	same("GraphQL type req*", p.gql(`, type:\"req*\"`), p.gql(`, type:\"request\"`))

	// A bad expression is refused by the filter's name, a type's too.
	for _, query := range []string{"type=/(/", "method=/(/", "text=/(/"} {
		name, _, _ := strings.Cut(query, "=")
		if got := p.read("/v1/logs?" + scope + p.window + "&" + query); got.status != http.StatusBadRequest || !strings.Contains(got.body, "invalid "+name+" filter") {
			t.Errorf("GET /v1/logs?%s = %d %s, want a 400 that names %s", query, got.status, got.body, name)
		}
	}
	for _, query := range []string{"type=*", "type=req*", "method=get", "level=*"} {
		if status, body := p.tail(scope + "&" + query); status != http.StatusOK || strings.Contains(body, "invalid") {
			t.Errorf("GET /logs/subscribe?%s = %d %s, want it to stream", query, status, body)
		}
	}
}

// On the pinned Loki (BEX_TEST_LOKI_URL), each filter keeps the lines Render's
// keeps, on REST, GraphQL and MCP alike. Where Render's matcher looks inside a
// value (a pattern that ends in `*`, several paths) bex's reads the whole one,
// and a path between slashes is that path too (ADR018 § Logs).
func TestRenderLogFiltersReadTheLinesOnThePinnedLoki(t *testing.T) {
	base := strings.TrimRight(os.Getenv("BEX_TEST_LOKI_URL"), "/")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	app := eventsApp()
	app.Name = fmt.Sprintf("log-filters-%d", time.Now().UnixNano())
	first := time.Now().Add(-2 * time.Minute).Truncate(time.Second)
	var streams []map[string]any
	push := func(line string, labels map[string]string) {
		labels["namespace"], labels["app"], labels["app_id"] = "default", app.Name, "srv-1"
		at := strconv.FormatInt(first.Add(time.Duration(len(streams))*time.Second).UnixNano(), 10)
		streams = append(streams, map[string]any{"stream": labels, "values": [][]string{{at, line}}})
	}
	request := func(id, method, status, level, host, path string) {
		code, _ := strconv.Atoi(status)
		record, _ := json.Marshal(map[string]any{"request_Rndr-Id": id, "RequestMethod": method, "DownstreamStatus": code, "RequestHost": host, "RequestPath": path})
		push(string(record), map[string]string{"type": "request", "level": level, "method": core.RequestMethodLabel(method), "status": core.RequestStatusLabel(status)})
	}
	request("login", "GET", "200", "info", "Web.Example.com", "/auth/login")
	request("signup", "HEAD", "304", "info", "web.example.com", "/auth/sign-up/")
	request("nested", "PROPFIND", "418", "warning", "api.example.org", "/app/auth/login")
	request("root", "GET", "404", "warning", "api.example.org", "/")
	request("dash", "POST", "500", "error", "web.example.com", "/Dash?tab=1")
	push("[1/4] Resolving packages...", map[string]string{"type": "app", "container": "app", "pod": app.Name + "-1", "level": "info"})
	push("warning Old versions", map[string]string{"type": "app", "container": "app", "pod": app.Name + "-1", "level": "warning"})
	push("==> Deploying", map[string]string{"type": "app", "container": "app", "pod": app.Name + "-1"})
	push("Cloning the source", map[string]string{"type": "build", "pod": app.Name + "-build-1", "level": "info"})
	body, _ := json.Marshal(map[string]any{"streams": streams})
	res, err := http.Post(base+"/loki/api/v1/push", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode/100 != 2 {
		t.Fatalf("push = %d", res.StatusCode)
	}

	h, srv := serverWith(t, &core.Base{Client: fakeClient(app), Namespace: "default", Authz: &fakeChecker{allow: true}, Plans: proPlan()}, Deps{
		LogHistory: logs.NewLokiSource(base, nil), LogLabelValues: logs.NewLokiLabelValuesSource(base, nil),
	})
	start, end := first.Add(-time.Minute).UTC().Format(time.RFC3339), first.Add(time.Minute).UTC().Format(time.RFC3339)
	// names are the lines an answer holds, each by its message.
	names := func(answer string) []string {
		var out []string
		for name, holds := range map[string]string{
			"login": `requestID=\"login\"`, "signup": `requestID=\"signup\"`, "nested": `requestID=\"nested\"`, "root": `requestID=\"root\"`, "dash": `requestID=\"dash\"`,
			"resolving": "Resolving", "old": "Old versions", "deploying": "Deploying", "cloning": "Cloning",
		} {
			if strings.Contains(answer, holds) {
				out = append(out, name)
			}
		}
		slices.Sort(out)
		return out
	}
	rest := func(filters url.Values) []string {
		q := url.Values{"ownerId": {"tea-a"}, "resource": {"srv-1"}, "startTime": {start}, "endTime": {end}, "limit": {"100"}}
		for name, values := range filters {
			q[name] = values
		}
		rec := do(t, h, http.MethodGet, "/v1/logs?"+q.Encode(), testToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/logs?%s = %d %s", filters.Encode(), rec.Code, rec.Body)
		}
		return names(rec.Body.String())
	}
	requests := []string{"dash", "login", "nested", "root", "signup"}
	all := []string{"cloning", "dash", "deploying", "login", "nested", "old", "resolving", "root", "signup"}
	for i := 0; !slices.Equal(rest(nil), all); i++ {
		if i == 50 {
			t.Fatalf("the store holds %q, want %q", rest(nil), all)
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, tc := range []struct {
		filter, value string
		want          []string
	}{
		{"method", "get", []string{"login", "root"}},
		{"method", "Head", []string{"signup"}},
		{"method", "propfind", []string{"nested"}},
		{"method", "g*", []string{"login", "root"}},
		{"method", "*e*", []string{"login", "root", "signup"}},
		{"method", "/get|HEAD/", []string{"login", "root", "signup"}},
		{"method", "/prop.*/", []string{"nested"}},
		{"method", "/GE/", nil},
		{"method", "/.+/", requests},
		{"method", "*", all},
		{"statusCode", "404", []string{"root"}},
		{"statusCode", "4*", []string{"nested", "root"}},
		{"statusCode", "*4", []string{"root", "signup"}},
		{"statusCode", "/4../", []string{"nested", "root"}},
		{"statusCode", "/40/", nil},
		{"statusCode", "4xx", nil},
		{"statusCode", "0404", nil},
		{"statusCode", "*", all},
		{"level", "INFO", []string{"cloning", "login", "resolving", "signup"}},
		{"level", "Warning", []string{"nested", "old", "root"}},
		{"level", "WARN*", []string{"nested", "old", "root"}},
		{"level", "/ERROR|warn.*/", []string{"dash", "nested", "old", "root"}},
		{"level", "/inf/", nil},
		{"level", "warn", nil},
		{"level", "Fatal", nil},
		{"level", "*", all},
		{"host", "WEB.example.COM", []string{"dash", "login", "signup"}},
		{"host", "WEB.*", []string{"dash", "login", "signup"}},
		{"host", "/api.*ORG/", []string{"nested", "root"}},
		{"host", "/web/", nil},
		{"host", "*", all},
		{"path", "/AUTH/Login", []string{"login"}},
		{"path", "auth/login", []string{"login"}},
		{"path", "/Auth/*", []string{"login", "signup"}},
		{"path", "*/login", []string{"login", "nested"}},
		{"path", "/dash*", []string{"dash"}},
		{"path", "/.auth.*/", []string{"login", "signup"}},
		{"path", "/auth/sign-up/", []string{"signup"}},
		{"path", "/login/", nil},
		{"path", "/", []string{"root"}},
		{"path", "*", requests},
		{"type", "ap*", []string{"deploying", "old", "resolving"}},
		{"type", "/app|build/", []string{"cloning", "deploying", "old", "resolving"}},
		{"type", "REQ*", nil},
		{"type", "/ap/", nil},
		{"type", "*", all},
		{"text", "/RESOLV/", []string{"resolving"}},
		{"text", "/old [a-z]+$/", []string{"old"}},
		{"text", "/(?-i)old/", nil},
		{"text", "OLD*VERSIONS", []string{"old"}},
		{"text", "*", all},
	} {
		if got := rest(url.Values{tc.filter: {tc.value}}); !slices.Equal(got, tc.want) {
			t.Errorf("GET /v1/logs?%s=%s reads %q, want %q", tc.filter, tc.value, got, tc.want)
		}
		list := mcpCall(t, srv, core.Identity{Subject: "client-1", Method: "api_key"}, "list_logs", map[string]any{
			"resource": []string{"srv-1"}, "startTime": start, "endTime": end, "limit": 100, tc.filter: []string{tc.value},
		})
		if got := names(mcpText(list)); list.IsError || !slices.Equal(got, tc.want) {
			t.Errorf("list_logs %s=%s reads %q (%t), want %q", tc.filter, tc.value, got, list.IsError, tc.want)
		}
		value := fmt.Sprintf("[%q]", tc.value)
		if tc.filter == "type" || tc.filter == "text" {
			value = strconv.Quote(tc.value)
		}
		query, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(`{ logs(resource: "srv-1", startTime: %q, endTime: %q, limit: 100, %s: %s) { logs { message } } }`, start, end, tc.filter, value)})
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(query))
		if got := names(rec.Body.String()); strings.Contains(rec.Body.String(), `"errors"`) || !slices.Equal(got, tc.want) {
			t.Errorf("GraphQL logs(%s: %s) reads %q, want %q: %s", tc.filter, value, got, tc.want, rec.Body)
		}
	}
}
