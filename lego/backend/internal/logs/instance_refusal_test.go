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
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// w6/353: Render's log reads take an `instance` value only in a service's or
// cron job's instance-id shape, `srv-` or `crn-` and two runs of word
// characters, and answer any other value `400 {"message":"invalid instance ID
// <value>"}` on /logs, /logs/values and the tail, on a web service and a
// database alike (read live, read-only, 2026-12-23). The first malformed value
// is named, and one beside a well-formed value refuses the whole read. The
// MCP tools relay it as Render's handler relays its read's refusals (w6/381).
//
// A `*` wildcard and a `/…/` regex are no ids either, though every other log
// filter takes them. Render spells a wildcard as the regex it makes of it
// (`invalid instance ID .*`), which bex does not repeat (w6/362).
func TestALogReadRefusesAMalformedInstance(t *testing.T) {
	const start, end = "2026-07-05T00:00:00Z", "2026-07-05T01:00:00Z"
	svc, _ := newMixedResourceService()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	cs := connectTestMCP(t, svc)
	tailSrv := revalidationTestServer(newManagedTailService())
	defer tailSrv.Close()

	// refusals reads values on every surface and reports each one's answer
	// that is not exactly Render's 400 with want.
	refusals := func(resource string, values []string, want string) []string {
		t.Helper()
		var wrong []string
		check := func(surface string, status int, body string) {
			if status != http.StatusBadRequest || !strings.Contains(body, want) {
				wrong = append(wrong, fmt.Sprintf("%s = %d %s", surface, status, body))
			}
		}
		q := url.Values{"resource": {resource}, "instance": values, "startTime": {start}, "endTime": {end}}
		rec := serveREST(svc, http.MethodGet, "/v1/logs?"+q.Encode())
		check("REST logs", rec.Code, rec.Body.String())
		q.Set("label", LabelLevel)
		rec = serveREST(svc, http.MethodGet, "/v1/logs/values?"+q.Encode())
		check("REST values", rec.Code, rec.Body.String())
		q.Set("label", LabelType)
		rec = serveREST(svc, http.MethodGet, "/v1/logs/values?"+q.Encode())
		check("REST type values", rec.Code, rec.Body.String())

		quoted := make([]string, len(values))
		for i, v := range values {
			quoted[i] = fmt.Sprintf("%q", v)
		}
		args := fmt.Sprintf(`resource:%q, instance:[%s], startTime:%q, endTime:%q`, resource, strings.Join(quoted, ","), start, end)
		for name, query := range map[string]string{
			"GraphQL logs":           `{ logs(` + args + `) { logs { message } } }`,
			"GraphQL logLabelValues": `{ logLabelValues(` + args + `, label:"level") }`,
		} {
			res := graphql.Do(graphql.Params{Schema: schema, RequestString: query, Context: context.Background()})
			if len(res.Errors) != 1 || res.Errors[0].Message != want {
				wrong = append(wrong, fmt.Sprintf("%s = %v", name, res.Errors))
			}
		}

		for tool, extra := range map[string]map[string]any{"list_logs": nil, "list_log_label_values": {"label": "level"}} {
			args := map[string]any{"resource": []string{resource}, "instance": values, "startTime": start, "endTime": end}
			for k, v := range extra {
				args[k] = v
			}
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
			text := ""
			if err == nil && len(res.Content) > 0 {
				text = res.Content[0].(*mcp.TextContent).Text
			}
			// Relayed, as Render's handler relays its read's refusal (w6/381).
			if err != nil || !res.IsError || text != relayLead+want {
				wrong = append(wrong, fmt.Sprintf("MCP %s = %v %q", tool, err, text))
			}
		}

		// The tail refuses before a header, on SSE and on the Render CLI's
		// WebSocket alike.
		tail := url.Values{"resource": {resource}, "instance": values}
		mux := http.NewServeMux()
		newManagedTailService().RegisterREST(mux)
		sse := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?"+tail.Encode(), nil)
		req.Header.Set("Accept", "text/event-stream")
		serveSubscribe(t, mux, sse, req)
		check("SSE tail", sse.Code, sse.Body.String())
		conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(tailSrv.URL, "http")+"/v1/logs/subscribe?"+tail.Encode(), nil)
		if err == nil {
			_ = conn.Close()
			wrong = append(wrong, "WebSocket tail upgraded")
		} else if resp == nil {
			wrong = append(wrong, fmt.Sprintf("WebSocket tail: %v", err))
		} else {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			check("WebSocket tail", resp.StatusCode, string(body))
		}
		return wrong
	}

	for _, resource := range []string{"web", postgresID} {
		for _, tc := range []struct {
			values []string
			want   string
		}{
			{[]string{"bogus"}, "invalid instance ID bogus"},
			{[]string{postgresID}, "invalid instance ID " + postgresID},
			{[]string{postgresID + "-a"}, "invalid instance ID " + postgresID + "-a"},
			{[]string{"a-b-c"}, "invalid instance ID a-b-c"},
			{[]string{"foo-bar-baz"}, "invalid instance ID foo-bar-baz"},
			// Another resource kind's instance, as bex names a Postgres's,
			// a Key Value's or a Build Source's pods.
			{[]string{postgresID + "-t9p8v"}, "invalid instance ID " + postgresID + "-t9p8v"},
			{[]string{keyValueID + "-kcsan"}, "invalid instance ID " + keyValueID + "-kcsan"},
			{[]string{"bds-c185th5c2rvvnhbfiltg-6j8is"}, "invalid instance ID bds-c185th5c2rvvnhbfiltg-6j8is"},
			{[]string{"exs-x-abcde"}, "invalid instance ID exs-x-abcde"},
			// The slug a line shows, a raw pod name and a deploy id.
			{[]string{"18cfc"}, "invalid instance ID 18cfc"},
			{[]string{"web-1"}, "invalid instance ID web-1"},
			{[]string{"dep-c185th5c2rvvnhbfiltg"}, "invalid instance ID dep-c185th5c2rvvnhbfiltg"},
			{[]string{"srv-a-b-c"}, "invalid instance ID srv-a-b-c"},
			{[]string{"srv-ab"}, "invalid instance ID srv-ab"},
			// The first malformed value, beside a well-formed one.
			{[]string{"srv-x-abcde", "a-b-c", "bogus"}, "invalid instance ID a-b-c"},
			// A value of other characters is not repeated (ADR006).
			{[]string{"SRV-x-abcde"}, "invalid instance ID"},
			{[]string{"srv-x-ab.cd"}, "invalid instance ID"},
			// A wildcard, and a regex, which reads as what its slashes hold.
			{[]string{"*"}, "invalid instance ID"},
			{[]string{"srv-*"}, "invalid instance ID"},
			{[]string{"srv-x-*"}, "invalid instance ID"},
			{[]string{"srv-x-abcde", "*"}, "invalid instance ID"},
			{[]string{"/bogus/"}, "invalid instance ID bogus"},
			{[]string{"/srv-.*/"}, "invalid instance ID"},
			{[]string{"/^srv-x-abcde$/"}, "invalid instance ID"},
			{[]string{"/[unclosed/"}, "invalid instance ID"},
		} {
			if wrong := refusals(resource, tc.values, tc.want); len(wrong) > 0 {
				t.Errorf("%s instance=%q:\n  %s", resource, tc.values, strings.Join(wrong, "\n  "))
			}
		}
	}

	// Render's 200s: a service's or cron job's instance id of any slug length
	// or case, one in slashes, and an empty value.
	for _, resource := range []string{"web", postgresID} {
		for _, v := range []string{"srv-x-abcde", "srv-c185th5c2rvvnhbfiltg-abcd", "srv-c185th5c2rvvnhbfiltg-abcdef", "srv-c185th5c2rvvnhbfiltg-ABCDE", "crn-c185th5c2rvvnhbfiltg-abcde", "srv--", "srv-x_y-a_b", "/srv-x-abcde/", ""} {
			q := url.Values{"resource": {resource}, "instance": {v}, "startTime": {start}, "endTime": {end}}
			if rec := serveREST(svc, http.MethodGet, "/v1/logs?"+q.Encode()); rec.Code != http.StatusOK {
				t.Errorf("%s instance=%q => %d %s, want 200", resource, v, rec.Code, rec.Body.String())
			}
			q.Set("label", LabelLevel)
			if rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+q.Encode()); rec.Code != http.StatusOK {
				t.Errorf("%s values instance=%q => %d %s, want 200", resource, v, rec.Code, rec.Body.String())
			}
		}
	}
}

// Render judges the instance after the resource and the window: a resource
// that does not exist answers its 404, and a window it refuses its own
// sentence, whatever the instance says (read live 2026-12-23, w6/353). bex
// authorizes the scope before any argument as well.
func TestAMalformedInstanceIsJudgedAfterTheResourceAndTheWindow(t *testing.T) {
	svc, _ := newMixedResourceService()
	for _, path := range []string{"/v1/logs", "/v1/logs/values"} {
		q := url.Values{"resource": {"srv-c185th5c2rvvnhbfilt9"}, "instance": {"bogus"}, "label": {LabelLevel}}
		if rec := serveREST(svc, http.MethodGet, path+"?"+q.Encode()); rec.Code != http.StatusNotFound {
			t.Errorf("%s of an unknown resource, instance=bogus => %d %s, want 404", path, rec.Code, rec.Body.String())
		}
		q = url.Values{"resource": {"web"}, "instance": {"bogus"}, "label": {LabelLevel}, "startTime": {"2026-07-05T01:00:00Z"}, "endTime": {"2026-07-05T00:00:00Z"}}
		if rec := serveREST(svc, http.MethodGet, path+"?"+q.Encode()); rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "instance") {
			t.Errorf("%s ending before it starts, instance=bogus => %d %s, want the window's 400", path, rec.Code, rec.Body.String())
		}
	}
	withRenderStartFloor(t)
	q := url.Values{"resource": {"web"}, "instance": {"bogus"}, "startTime": {"2026-01-01T00:00:00Z"}}
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?"+q.Encode()); rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "instance") {
		t.Errorf("a start before the floor, instance=bogus => %d %s, want the floor's 400", rec.Code, rec.Body.String())
	}

	svc.Base.Authz = denyLogChecker{}
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&instance=bogus"); rec.Code != http.StatusForbidden {
		t.Errorf("a denied caller, instance=bogus => %d %s, want 403", rec.Code, rec.Body.String())
	}
}
