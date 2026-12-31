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
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// devinModernAnswers are the rows of testdata/devin_mcp_modern_answers.json:
// requests that passed the 2026-07-28 entry's ladder, posted to Devin's MCP
// server on mcp.deepwiki.com/mcp (DeepWiki 4.0.2) with no token on
// 2026-12-30 (w37/m1155/t001), and Devin's answers, as devinHeaderAnswer
// holds them, with w37/092's tools/call whose params hold NaN or an
// infinity. Its answers of its own tools are not among them.
func devinModernAnswers(t *testing.T) []devinHeaderAnswer {
	raw, err := os.ReadFile("testdata/devin_mcp_modern_answers.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []devinHeaderAnswer
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

var devinInstructions = regexp.MustCompile(`,"instructions":"(?:[^"\\]|\\.)*"`)

// devinAsBex is an answer of Devin's with bex's server info in place of
// Devin's, and without the instructions Devin's server/discover sends,
// which /mcp/cloud-agents has none of.
func devinAsBex(answer string) string {
	answer = strings.ReplaceAll(answer, `{"name":"DeepWiki","version":"4.0.2"}`, `{"name":"`+mcpServerName+`","version":"`+mcpVersion+`"}`)
	return devinInstructions.ReplaceAllString(answer, "")
}

// modernHeader is the header of a request Claude Code 2.1.358 sends after a
// served discovery, for method (read on loopback, 2026-12-30).
func modernHeader(method, name string) map[string]string {
	h := map[string]string{mcpProtocolVersionHeader: mcpSessionlessProtocol, "Mcp-Method": method, mcpSessionHeader: ""}
	if name != "" {
		h["Mcp-Name"] = name
	}
	return h
}

// claudeCodeMeta is Claude Code 2.1.358's envelope, as it sends it on every
// request (read on loopback, 2026-12-30).
const claudeCodeMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"claude-code",` +
	`"title":"Claude Code","version":"2.1.358","description":"Anthropic's agentic coding tool","websiteUrl":"https://claude.com/claude-code"},` +
	`"io.modelcontextprotocol/clientCapabilities":{"roots":{"listChanged":true},"elicitation":{"form":{},"url":{}},"extensions":{"io.modelcontextprotocol/tasks":{}}}`

// /mcp/cloud-agents answers each request Devin's 2026-07-28 entry served
// live as it did (w37/m1155): server/discover its discovery result with
// bex's server info, the prompt and resource lists empty, prompts/get and
// resources/read FastMCP's refusals, an unknown tool Devin's tool error, and
// a method 2026-07-28 does not define, ping and initialize among them, or one
// Devin's server has no handler for, 404 -32601, each refusal of its request
// models 400 -32602, every answer application/json in json.dumps' bytes,
// whatever the session, and none issued. /mcp keeps mcp-go's refusal of each
// (w37/065).
func TestMCPDevinModernAnswers(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	cloud, plain := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents), srv.mcpHTTPHandler()
	rows := devinModernAnswers(t)
	if len(rows) < 86 {
		t.Fatalf("%d rows, want w37/m1155/t001's 80 and w37/092's 6", len(rows))
	}
	for _, row := range rows {
		want := row
		want.Answer = devinAsBex(row.Answer)
		for _, session := range []string{"", newMCPSessionID(), "abc"} {
			rec := httptest.NewRecorder()
			cloud.ServeHTTP(rec, row.request(t, session))
			if rec.Code != want.Status || rec.Header().Get("Content-Type") != want.ContentType || rec.Body.String() != want.Answer || rec.Header().Get(mcpSessionHeader) != "" {
				t.Errorf("%.200q in session %q = %d %q %.300q (session %q),\n want Devin's %d %q %.300q", row.Body, session,
					rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), rec.Header().Get(mcpSessionHeader), want.Status, want.ContentType, want.Answer)
			}
		}
		r := row.request(t, newMCPSessionID())
		r.URL.Path = "/mcp"
		rec := httptest.NewRecorder()
		plain.ServeHTTP(rec, r)
		var refusal struct{ Error jsonrpc.Error }
		// mcp-go reads the body before its protocol version: one that JSON
		// cannot hold, a NaN among its params, answers its parse error.
		codes := []int64{mcp.CodeUnsupportedProtocolVersion, jsonrpc.CodeInvalidRequest}
		if !json.Valid([]byte(row.Body)) {
			codes = []int64{jsonrpc.CodeParseError}
		}
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &refusal) != nil || !slices.Contains(codes, refusal.Error.Code) {
			t.Errorf("/mcp %.200q = %d %.300q, want mcp-go's 400 refusal", row.Body, rec.Code, rec.Body.String())
		}
	}
}

// modernAnswer is the result of a JSON answer at the 2026-07-28 entry, its
// members in their order, and the answer.
func modernAnswer(t *testing.T, rec *httptest.ResponseRecorder) (keys []string, result json.RawMessage) {
	t.Helper()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get(mcpSessionHeader) != "" {
		t.Fatalf("answer = %d %v %.300q, want 200 application/json and no session", rec.Code, rec.Header(), rec.Body.String())
	}
	if body := rec.Body.String(); strings.ContainsFunc(body, func(r rune) bool { return r > '~' }) {
		t.Errorf("answer %.300q holds a character json.dumps escapes", body)
	}
	members, ok := mcpObjectMembers(rec.Body.Bytes())
	if !ok || len(members) != 3 || members[0].key != "jsonrpc" || members[1].key != "id" || members[2].key != "result" {
		t.Fatalf("answer %.300q is no result", rec.Body.String())
	}
	result = members[2].value
	resultMembers, _ := mcpObjectMembers(result)
	for _, m := range resultMembers {
		keys = append(keys, m.key)
	}
	return keys, result
}

// keysOf are an object's member names in their order.
func keysOf(raw json.RawMessage) []string {
	members, _ := mcpObjectMembers(raw)
	var keys []string
	for _, m := range members {
		keys = append(keys, m.key)
	}
	return keys
}

// tools/list and tools/call are served in 2026-07-28 with no session, in the
// shapes Devin's entry answers them live (w37/m1155/t001):
//
//   - tools/list: cacheScope "private", resultType "complete", the tools,
//     ttlMs 0, then _meta with the server info, every tool whatever the
//     cursor, each with its members in the wire model's sorted order;
//   - tools/call: content, isError, resultType, structuredContent when the
//     tool has some, then _meta, as FastMCP answers a result its handler
//     sets no _meta on (the oracle's structured tool; Devin's own wrap
//     theirs, which puts _meta first), each content block's members sorted.
//
// The calls are Claude Code's, its envelope and progress token included.
func TestMCPDevinModernTools(t *testing.T) {
	srv, _, first, _ := soleWorkspaceServer(t)
	h := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	serverInfo := `{"io.modelcontextprotocol/serverInfo":{"name":"bex","version":"0.1.0"}}`
	names := handshakeToolNames(t, srv)
	for i, params := range []string{claudeCodeMeta + `,"com.anthropic/tool-search":{}}`, claudeCodeMeta + `},"cursor":"abc"`, claudeCodeMeta + `},"cursor":null`} {
		header := modernHeader("tools/list", "")
		header[mcpSessionHeader] = []string{"", "abc", newMCPSessionID()}[i] // read by nothing
		rec := postMCP(t, h, `{"method":"tools/list","params":{`+params+`},"jsonrpc":"2.0","id":2}`, header)
		keys, result := modernAnswer(t, rec)
		if !slices.Equal(keys, []string{"cacheScope", "resultType", "tools", "ttlMs", "_meta"}) {
			t.Errorf("tools/list result members = %v, want Devin's", keys)
		}
		var listed struct {
			CacheScope, ResultType string
			TTLMs                  *int `json:"ttlMs"`
			Tools                  []json.RawMessage
			Meta                   json.RawMessage `json:"_meta"`
		}
		_ = json.Unmarshal(result, &listed)
		if listed.CacheScope != "private" || listed.ResultType != "complete" || listed.TTLMs == nil || *listed.TTLMs != 0 || string(listed.Meta) != serverInfo {
			t.Errorf("tools/list result = %.300s, want Devin's hints and bex's server info", result)
		}
		var got []string
		for _, tool := range listed.Tools {
			keys := keysOf(tool)
			if !slices.IsSorted(keys) || slices.ContainsFunc(keys, func(k string) bool {
				return !slices.Contains([]string{"_meta", "annotations", "description", "icons", "inputSchema", "name", "outputSchema", "title"}, k)
			}) {
				t.Errorf("tool members = %v, want the wire model's, sorted", keys)
			}
			var named struct{ Name string }
			_ = json.Unmarshal(tool, &named)
			got = append(got, named.Name)
		}
		if !slices.Equal(got, names) {
			t.Errorf("tools/list %s lists %d tools %v, want the %d of the handshake transport", params, len(got), got, len(names))
		}
	}

	for _, c := range []struct {
		name, arguments string
		keys            []string
		isError         bool
	}{
		{"list_workspaces", `{}`, []string{"content", "isError", "resultType", "_meta"}, false},
		{"get_agent_session_capabilities", `{"workspaceId":"` + first.ID + `"}`, []string{"content", "isError", "resultType", "structuredContent", "_meta"}, false},
		{"list_agent_sessions", `{"workspaceId":"` + first.ID + `","limit":"x"}`, []string{"content", "isError", "resultType", "_meta"}, true},
	} {
		body := `{"method":"tools/call","params":{"name":"` + c.name + `","arguments":` + c.arguments + `,` + claudeCodeMeta + `,"claudecode/toolUseId":"toolu_1","progressToken":4}},"jsonrpc":"2.0","id":4}`
		keys, result := modernAnswer(t, postMCP(t, h, body, modernHeader("tools/call", c.name)))
		var called struct {
			Content []json.RawMessage
			IsError *bool
			Meta    json.RawMessage `json:"_meta"`
		}
		_ = json.Unmarshal(result, &called)
		if !slices.Equal(keys, c.keys) || called.IsError == nil || *called.IsError != c.isError || string(called.Meta) != serverInfo ||
			len(called.Content) == 0 || !slices.Equal(keysOf(called.Content[0]), []string{"text", "type"}) {
			t.Errorf("tools/call %s = %v %.400s, want Devin's shape, isError %v", c.name, keys, result, c.isError)
		}
	}
}

// nestedJSON is a value of levels arrays and objects by turns, leaf in the
// innermost, or nothing when it is "".
func nestedJSON(levels int, leaf string) string {
	value := leaf
	for i := range levels {
		if i%2 == 0 {
			value = "[" + value + "]"
		} else {
			value = `{"a":` + value + `}`
		}
	}
	return value
}

// A request at the 2026-07-28 entry is served however deep it nests, up to
// what Python's json.loads reads, where the go-sdk refuses one past 1,000
// (mcpGoSDKMaxDepth), but in the two places Devin's server refuses it: a
// client capability the wire model holds as a JSON object, past 256 levels
// of it, and the _meta of a server/discover, past 256 of it, a scalar being a
// level of its own. Each answer was read live on mcp.deepwiki.com on
// 2026-12-30 (w37/104).
func TestMCPDevinModernNestedRequests(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	const (
		version  = `"io.modelcontextprotocol/protocolVersion":"2026-07-28"`
		caps     = `"io.modelcontextprotocol/clientCapabilities":`
		meta     = `"_meta":{` + version + `,` + caps + `{}}`
		info     = `"_meta":{"io.modelcontextprotocol/serverInfo":{"name":"bex","version":"0.1.0"}}`
		refusal  = `400 {"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"Invalid request parameters","data":""}}`
		internal = `200 {"jsonrpc":"2.0","id":1,"error":{"code":-32603,"message":"Internal server error"}}`
		parse    = `400 {"jsonrpc":"2.0","error":{"code":-32700,"message":"Parse error"},"id":null}`
		unknown  = `200 {"jsonrpc":"2.0","id":1,"result":{"content":[{"text":"Unknown tool: 'no_such'","type":"text"}],"isError":true,"resultType":"complete",` + info + `}}`
		prompts  = `200 {"jsonrpc":"2.0","id":1,"result":{"cacheScope":"private","prompts":[],"resultType":"complete","ttlMs":0,` + info + `}}`
	)
	discovery := `200 {"jsonrpc":"2.0","id":1,"result":` + string(devinModernDiscovery) + `}`
	send := func(method, name, params, member string) string {
		rec := postMCP(t, h, `{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":{`+params+`}`+member+`}`, modernHeader(method, name))
		return strconv.Itoa(rec.Code) + " " + rec.Body.String()
	}
	for _, c := range []struct {
		method, name, params, member string // @ is the nested value
		above                        int    // the levels it is in
		want                         string
		most                         int // the deepest message answered so, an empty array innermost
		past                         string
	}{
		{"tools/call", "no_such", `"name":"no_such","arguments":{"x":@},` + meta, "", 3, unknown, pyJSONDepthLimit, parse},
		{"tools/call", "no_such", `"name":"no_such","_meta":{` + version + `,` + caps + `{},"x":@}`, "", 3, unknown, pyJSONDepthLimit, parse},
		{"tools/call", "no_such", `"name":"no_such","_meta":{` + version + `,` + caps + `{"x":@}}`, "", 4, unknown, pyJSONDepthLimit, parse},
		{"tools/call", "no_such", `"name":"no_such","_meta":{` + version + `,` + caps + `{"roots":{"x":@}}}`, "", 5, unknown, pyJSONDepthLimit, parse},
		{"tools/call", "no_such", `"name":"no_such","x":@,` + meta, "", 2, unknown, pyJSONDepthLimit, parse},
		{"tools/call", "no_such", `"name":"no_such",` + meta, `,"x":@`, 1, unknown, pyJSONDepthLimit, parse},
		{"tools/call", "no_such", `"name":"no_such","_meta":{` + version + `,` + caps + `{"experimental":{"e":{"x":@}}}}`, "", 6, unknown, 261, refusal},
		{"tools/call", "no_such", `"name":"no_such","_meta":{` + version + `,` + caps + `{"extensions":{"e":{"x":@}}}}`, "", 6, unknown, 261, refusal},
		{"tools/call", "no_such", `"name":"no_such","_meta":{` + version + `,` + caps + `{"elicitation":{"form":{"x":@}}}}`, "", 6, unknown, 261, refusal},
		{"tools/call", "no_such", `"name":"no_such","_meta":{` + version + `,` + caps + `{"elicitation":{"url":{"x":@}}}}`, "", 6, unknown, 261, refusal},
		{"tools/call", "no_such", `"name":"no_such","_meta":{` + version + `,` + caps + `{"sampling":{"context":{"x":@}}}}`, "", 6, unknown, 261, refusal},
		{"tools/call", "no_such", `"name":"no_such","_meta":{` + version + `,` + caps + `{"sampling":{"tools":{"x":@}}}}`, "", 6, unknown, 261, refusal},
		{"prompts/list", "", `"_meta":{` + version + `,` + caps + `{},"x":@}`, "", 3, prompts, pyJSONDepthLimit, parse},
		{"server/discover", "", `"_meta":{` + version + `,` + caps + `{},"x":@}`, "", 3, discovery, 258, internal},
		{"server/discover", "", `"_meta":{` + version + `,` + caps + `{"experimental":{"e":{"x":@}}}}`, "", 6, discovery, 258, internal},
		{"server/discover", "", `"x":@,` + meta, "", 2, discovery, pyJSONDepthLimit, parse},
		// What FastMCP cannot write out again it answers before the wire model
		// refuses the client info, and after the version-free model refuses
		// the progress token.
		{"server/discover", "", `"_meta":{` + version + `,` + caps + `{},"io.modelcontextprotocol/clientInfo":{},"x":@}`, "", 3, refusal, 258, internal},
		{"server/discover", "", `"_meta":{` + version + `,` + caps + `{},"progressToken":{},"x":@}`, "", 3, refusal, pyJSONDepthLimit, parse},
	} {
		answer := func(depth int, leaf string) string {
			value := nestedJSON(depth-c.above, leaf)
			return send(c.method, c.name, strings.Replace(c.params, "@", value, 1), strings.Replace(c.member, "@", value, 1))
		}
		for _, depth := range []int{c.above + 1, 257, mcpGoSDKMaxDepth, mcpGoSDKMaxDepth + 1, 5000, pyJSONDepthLimit, c.most, c.most + 1, pyJSONDepthLimit + 1} {
			want := c.want
			switch {
			case depth > pyJSONDepthLimit:
				want = parse
			case depth > c.most:
				want = c.past
			}
			if got := answer(depth, ""); got != want {
				t.Errorf("%s %.120s%s, %d deep = %.300s, want Devin's %.300s", c.method, c.params, c.member, depth, got, want)
			}
		}
		if c.most == pyJSONDepthLimit {
			continue
		}
		for depth, want := range map[int]string{c.most - 1: c.want, c.most: c.past} {
			if got := answer(depth, "1"); got != want {
				t.Errorf("%s %.120s, a number %d deep = %.300s, want Devin's %.300s", c.method, c.params, depth, got, want)
			}
		}
	}

	// A tool the endpoint serves answers as it answers the rest.
	for name, params := range map[string]string{
		"list_workspaces":     `"arguments":{},"_meta":{` + version + `,` + caps + `{},"progressToken":"p","x":@}`,
		"list_agent_sessions": `"arguments":{"tag":@},` + meta,
		"get_agent_session":   `"arguments":{"id":"x","nope":@},` + meta,
	} {
		call := func(levels int) string {
			return send("tools/call", name, `"name":"`+name+`",`+strings.Replace(params, "@", nestedJSON(levels, ""), 1), "")
		}
		want := call(1)
		if !strings.HasPrefix(want, `200 {"jsonrpc":"2.0","id":1,"result":{`) {
			t.Fatalf("%s = %.300s, want a result", name, want)
		}
		if got := call(5001); got != want { // an array, as at 1
			t.Errorf("%s holding a value 5,001 deep = %.300s, want what it answers one 1 deep, %.300s", name, got, want)
		}
	}

	// An input that takes any JSON object would keep null in place of what was
	// sent, so its tool is not called past the go-sdk's bound.
	for tool, paths := range mcpJSONInputs {
		_, serves := mcpToolsets[ToolsetCloudAgents][tool]
		for _, path := range paths {
			call := func(depth int, leaf string) string {
				value := `{"const":` + nestedJSON(depth-3-len(path), leaf) + `}`
				for _, name := range slices.Backward(path) {
					value = `{"` + name + `":` + value + `}`
				}
				return send("tools/call", tool, `"name":"`+tool+`","arguments":`+value+`,`+meta, "")
			}
			within, past, want := call(mcpGoSDKMaxDepth, ""), call(mcpGoSDKMaxDepth+1, ""), refusal
			if !serves {
				want = strings.Replace(unknown, "no_such", tool, 1)
			}
			if !strings.HasPrefix(within, `200 {"jsonrpc":"2.0","id":1,"result":{`) || past != want {
				t.Errorf("%s %v 1,000 deep = %.300s,\n want a result; 1,001 deep = %.300s,\n want %s", tool, path, within, past, want)
			}
			if got := call(mcpGoSDKMaxDepth+1, "NaN"); !strings.Contains(got, `"code":-32700,"message":"request body is not valid json"`) {
				t.Errorf("%s %v holding NaN 1,001 deep = %.300s, want the parse error it answers at any depth", tool, path, got)
			}
		}
	}
}

// handshakeToolNames are the tools /mcp/cloud-agents lists in a session in
// 2025-06-18.
func handshakeToolNames(t *testing.T, srv *Server) []string {
	t.Helper()
	rec := postMCP(t, srv.mcpToolsetHTTPHandler(ToolsetCloudAgents), mcpToolsListBody, nil)
	message, ok := devinStreamMessage(rec)
	var listed struct {
		Result struct{ Tools []struct{ Name string } }
	}
	if !ok || json.Unmarshal([]byte(message), &listed) != nil || len(listed.Result.Tools) < 41 {
		t.Fatalf("tools/list in 2025-06-18 = %d %.300q, want Devin's stream with the tools", rec.Code, rec.Body.String())
	}
	var names []string
	for _, tool := range listed.Result.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// goSDKWrite writes message to w as the go-sdk writes an event of its
// stream.
func goSDKWrite(t *testing.T, w http.ResponseWriter, message string) {
	t.Helper()
	if _, err := w.Write([]byte("event: message\ndata: " + message + "\n\n")); err != nil {
		t.Fatal(err)
	}
}

// The 2026-07-28 entry answers as JSON when the answer comes first, with the
// status its error code maps to, and commits an event stream on the first
// notification, or with a bare ping once 15 s pass before either, each
// event in json.dumps' bytes (handle_modern_request; the oracle's progress
// tool and its 16-second tool on loopback, 2026-12-30, the same SDK as
// Devin's in the same mode).
func TestMCPDevinModernStream(t *testing.T) {
	const info = `"_meta":{"io.modelcontextprotocol/serverInfo":{"name":"bex","version":"0.1.0"}}`
	served := mcpServed{method: "tools/call", devin: true, modernID: []byte(`"a"`)}
	answer := `{"jsonrpc":"2.0","id":"bex-mcp-go-id-1","result":{"content":[{"type":"text","text":"\u003c\u00e9"}]}}`
	devinAnswer := `{"jsonrpc":"2.0","id":"a","result":{"content":[{"text":"<\u00e9","type":"text"}],"isError":false,"resultType":"complete",` + info + `}}`
	start := func(every time.Duration) (*httptest.ResponseRecorder, *devinAnswerWriter) {
		rec := httptest.NewRecorder()
		w := newDevinAnswerWriter(rec, served, every)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		return rec, w
	}
	stream := func(t *testing.T, rec *httptest.ResponseRecorder) {
		t.Helper()
		if h := rec.Header(); h.Get("Content-Type") != "text/event-stream" || h.Get("Cache-Control") != "no-store, no-transform" || h.Get("X-Accel-Buffering") != "no" {
			t.Errorf("stream header = %v, want Devin's", h)
		}
	}

	t.Run("answer first", func(t *testing.T) {
		rec, w := start(time.Hour)
		goSDKWrite(t, w, answer)
		w.finish()
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" || rec.Body.String() != devinAnswer {
			t.Errorf("answer = %d %v %q,\n want Devin's JSON %q", rec.Code, rec.Header(), rec.Body.String(), devinAnswer)
		}
	})
	t.Run("an error first", func(t *testing.T) {
		for code, status := range map[int64]int{jsonrpc.CodeMethodNotFound: 404, jsonrpc.CodeInvalidParams: 400, jsonrpc.CodeInternalError: 200} {
			rec, w := start(time.Hour)
			goSDKWrite(t, w, `{"jsonrpc":"2.0","id":1,"error":{"code":`+strconv.FormatInt(code, 10)+`,"message":"m\u00e9"}}`)
			w.finish()
			want := `{"jsonrpc":"2.0","id":"a","error":{"code":` + strconv.FormatInt(code, 10) + `,"message":"m\u00e9"}}`
			if rec.Code != status || rec.Body.String() != want {
				t.Errorf("error %d = %d %q, want %d %q", code, rec.Code, rec.Body.String(), status, want)
			}
		}
	})
	t.Run("a notification first", func(t *testing.T) {
		rec, w := start(time.Hour)
		goSDKWrite(t, w, `{"jsonrpc":"2.0","method":"notifications/progress","params":{"message":"half","progress":1,"progressToken":"p","total":2}}`)
		goSDKWrite(t, w, answer)
		w.finish()
		stream(t, rec)
		want := "event: message\r\ndata: " + `{"jsonrpc":"2.0","method":"notifications/progress","params":{"progressToken":"p","progress":1.0,"total":2.0,"message":"half"}}` +
			"\r\n\r\nevent: message\r\ndata: " + devinAnswer + "\r\n\r\n"
		if rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Errorf("stream = %d %q,\n want Devin's %q", rec.Code, rec.Body.String(), want)
		}
	})
	t.Run("quiet", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rec, w := start(15 * time.Second)
			time.Sleep(50 * time.Second)
			goSDKWrite(t, w, answer)
			w.finish()
			stream(t, rec)
			ping := ": ping\r\n\r\n"
			if want := ping + ping + ping + "event: message\r\ndata: " + devinAnswer + "\r\n\r\n"; rec.Body.String() != want {
				t.Errorf("stream after 50 quiet seconds = %q,\n want a bare ping each 15 s, then Devin's answer %q", rec.Body.String(), want)
			}
		})
	})
}

// The HTTP status of each error code at the 2026-07-28 entry
// (shared/inbound.py ERROR_CODE_HTTP_STATUS, MCP Python SDK 2.3.0): 404 for
// -32601, 400 for a request's own faults, and 200 for the rest.
func TestMCPDevinModernStatus(t *testing.T) {
	for code, status := range map[int64]int{
		jsonrpc.CodeParseError: 400, jsonrpc.CodeInvalidRequest: 400, jsonrpc.CodeInvalidParams: 400, mcp.CodeHeaderMismatch: 400,
		mcp.CodeMissingRequiredClientCapabilities: 400, mcp.CodeUnsupportedProtocolVersion: 400, jsonrpc.CodeMethodNotFound: 404,
		jsonrpc.CodeInternalError: 200, -32000: 200, -32042: 200, 1: 200,
	} {
		if got := devinModernStatus(code); got != status {
			t.Errorf("code %d answers %d, want Devin's %d", code, got, status)
		}
	}
}

// pyJSONDumps writes what Go's encoders write as json.dumps does with
// ensure_ascii: <, > and & as they are, every character past ~ as \u
// escapes, a pair of them past U+FFFF, and the controls by their letters
// where Python has one.
func TestPyJSONDumps(t *testing.T) {
	for in, want := range map[string]string{
		`{"a":"\u003c\u003e\u0026","b":[1,"é😀\u2028"]}`:   `{"a":"<>&","b":[1,"\u00e9\ud83d\ude00\u2028"]}`,
		`["\b\f\n\r\t\u0000\u001f\u007f\"\\/"]`:           `["\b\f\n\r\t\u0000\u001f\u007f\"\\/"]`,
		`{"plain":"text","n":-1.5e+21,"t":true,"z":null}`: `{"plain":"text","n":-1.5e+21,"t":true,"z":null}`,
	} {
		if got := string(pyJSONDumps([]byte(in))); got != want {
			t.Errorf("pyJSONDumps(%s) = %s, want %s", in, got, want)
		}
	}
}
