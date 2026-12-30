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
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// devinAnswer is a row of testdata/devin_mcp_answers.json: a POST of
// w37/m1154/t001 to Devin's MCP server on mcp.deepwiki.com/mcp (the server
// mcp.devin.ai runs), with no token and Mcp-Protocol-Version 2025-06-18, on
// 2026-12-29, and Devin's answer: its status, and its bytes for a 400, a 202
// (none) or a refusal. A result is the answer with its result written as its
// kind alone, since the tools differ: "result", "tool error", "tools", or
// "result <protocolVersion>".
type devinAnswer struct {
	Body   string
	Status int
	Answer string
}

func devinAnswers() []devinAnswer {
	raw, err := os.ReadFile("testdata/devin_mcp_answers.json")
	if err != nil {
		panic(err)
	}
	var rows []devinAnswer
	if err := json.Unmarshal(raw, &rows); err != nil {
		panic(err)
	}
	return rows
}

// devinResultKind is a result's kind, as devinAnswer writes it.
func devinResultKind(result json.RawMessage) string {
	var r struct {
		Tools           json.RawMessage
		ProtocolVersion string
		IsError         bool
	}
	switch _ = json.Unmarshal(result, &r); {
	case r.Tools != nil:
		return "tools"
	case r.ProtocolVersion != "":
		return "result " + r.ProtocolVersion
	case r.IsError:
		return "tool error"
	}
	return "result"
}

// /mcp/cloud-agents answers each row of devinAnswers as Devin's server
// answered it live (w37/m1154): its transport's parse errors and its
// refusals of a message no JSON-RPC model holds, byte for byte, HTTP 400
// application/json with id null and no newline, in every session and in
// none; its 202 for a notification, an odd id's message and a client's
// response, application/json with no body; an unknown method's -32601; and
// its request models' refusal of initialize, ping, tools/list and tools/call
// params, input responses among them, or a result of the same kind. A refusal
// is written as mcp-go writes an error, with its newline, and a refused
// initialize opens no session. /mcp answers each of them as mcp-go does
// (TestMCPServedMethodsReplayMCPGo replays them on both endpoints).
//
// Left, each named in ADR094 D1: the methods Devin's server serves and
// /mcp/cloud-agents does not (prompts, resources, logging, completions),
// which answer -32601; an id or a method that is a string Go's encoder
// escapes, which mcp-go's encoder writes as \u003c where Devin writes <;
// the event stream Devin answers each request on; a served request whose
// params hold NaN or Infinity, which bex answers its parse error.
func TestMCPDevinAnswers(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	rows := devinAnswers()
	if len(rows) < 800 {
		t.Fatalf("%d rows, want w37/m1154/t001's", len(rows))
	}
	for _, row := range rows {
		rec := postMCP(t, h, row.Body, nil)
		got, contentType := rec.Body.String(), rec.Header().Get("Content-Type")
		if rec.Code != row.Status || contentType != "application/json" {
			t.Errorf("%q = %d %s %.300q, want Devin's %d application/json %.300q", row.Body, rec.Code, contentType, got, row.Status, row.Answer)
			continue
		}
		switch {
		case row.Status != http.StatusOK:
			if got != row.Answer {
				t.Errorf("%q = %d %q,\n want Devin's %q", row.Body, rec.Code, got, row.Answer)
			}
			// Devin's transport answers before it reads any session.
			if none := postMCP(t, h, row.Body, map[string]string{mcpSessionHeader: ""}); row.Status == http.StatusBadRequest && none.Body.String() != row.Answer {
				t.Errorf("%q with no session = %d %q, want Devin's 400 first", row.Body, none.Code, none.Body.String())
			}
		case strings.HasSuffix(row.Answer, `"}`) && strings.Contains(row.Answer, `,"result":"`):
			var answer, want struct {
				ID     json.RawMessage
				Result json.RawMessage
			}
			_ = json.Unmarshal([]byte(row.Answer), &want)
			if json.Unmarshal(rec.Body.Bytes(), &answer) != nil || !bytes.Equal(answer.ID, want.ID) || `"`+devinResultKind(answer.Result)+`"` != string(want.Result) {
				t.Errorf("%q = %.300q, want a result like Devin's %s", row.Body, got, row.Answer)
			}
		case got != row.Answer+"\n":
			t.Errorf("%q = %q,\n want Devin's %q", row.Body, got, row.Answer)
		}
		if strings.Contains(row.Body, `"initialize"`) && validMCPSessionID(rec.Header().Get(mcpSessionHeader)) != strings.Contains(row.Answer, `"result":"result `) {
			t.Errorf("%q issued session %q, want one only for an initialize Devin serves", row.Body, rec.Header().Get(mcpSessionHeader))
		}
	}
}

// A message Devin's transport reads as a notification, or as no message at
// all, reaches no tool on /mcp/cloud-agents: a tools/call whose id is
// neither an integer nor a string, or under another name, is acknowledged
// with 202 and runs nothing (w37/m1154/t003).
func TestMCPDevinNotificationRunsNoTool(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	var ran atomic.Int32
	server := srv.MCPToolsetServer(ToolsetCloudAgents)
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == "tools/call" {
				ran.Add(1)
			}
			return next(ctx, method, req)
		}
	})
	h := mcpStreamableHandler(func() *mcp.Server { return server }, srv.mcpEndpoint(cloudAgentsMountPath))
	call := func(id string) string {
		return `{"jsonrpc":"2.0",` + id + `"method":"tools/call","params":{"name":"list_agent_sessions","arguments":{}}}`
	}
	if rec := postMCP(t, h, call(`"id":1,`), nil); rec.Code != http.StatusOK || ran.Swap(0) != 1 {
		t.Fatalf("a call with id 1 = %d %.200q, want it run", rec.Code, rec.Body.String())
	}
	for _, id := range []string{`"id":1.5,`, `"id":1.0,`, `"id":true,`, `"id":{},`, `"id":[1],`, `"id":null,`, `"ID":1,`, ``} {
		if rec := postMCP(t, h, call(id), nil); rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
			t.Errorf("a call with %s = %d %q, want Devin's 202", id, rec.Code, rec.Body.String())
		}
	}
	if n := ran.Load(); n != 0 {
		t.Errorf("%d calls ran, want none", n)
	}
}

// The bodies pydantic-core's parser refuses beyond w37/m1154/t001's rows, in
// its words, read from pydantic-core 2.41.5, the release pydantic 2.12.5 runs,
// whose words and columns are Devin's for every row that task posted: a
// string's bytes checked as UTF-8 once it ends, its escapes decoded; arrays
// and objects 200 deep; an integer's 4,300 characters.
func TestMCPDevinParseErrors(t *testing.T) {
	for _, c := range []struct{ hex, body, want string }{
		{hex: "22ff22", want: "invalid unicode code point at line 1 column 3"},
		{hex: "2261f09f9822", want: "invalid unicode code point at line 1 column 4"},
		{hex: "225c6eff22", want: "invalid unicode code point at line 1 column 4"},
		{hex: "22ff5c7822", want: "invalid escape at line 1 column 4"},
		{hex: "22ff", want: "EOF while parsing a string at line 1 column 2"},
		{hex: "7b22ff223a317d", want: "invalid unicode code point at line 1 column 4"},
		{hex: "5b2278222c22fe225d", want: "invalid unicode code point at line 1 column 8"},
		{hex: "22eda08022", want: "invalid unicode code point at line 1 column 3"},
		{body: strings.Repeat("[", 202) + strings.Repeat("]", 202), want: "recursion limit exceeded at line 1 column 202"},
		{body: strings.Repeat(`{"a":`, 201) + "1" + strings.Repeat("}", 201), want: "recursion limit exceeded at line 1 column 1006"},
		{body: strings.Repeat("[", 200) + `{"a":1}` + strings.Repeat("]", 200), want: "recursion limit exceeded at line 1 column 206"},
		{body: strings.Repeat("9", 4301), want: "number out of range at line 1 column 4301"},
		{body: strings.Repeat("9", 5000), want: "number out of range at line 1 column 4302"},
		{body: "-" + strings.Repeat("9", 4300), want: "number out of range at line 1 column 4301"},
		{body: "[" + strings.Repeat("9", 4301) + "]", want: "number out of range at line 1 column 4303"},
		{body: "-NaN", want: "invalid number at line 1 column 2"},
		{body: "Infinit", want: "EOF while parsing a value at line 1 column 7"},
		{body: `"\ud800\"`, want: "unexpected end of hex escape at line 1 column 9"},
		{body: `"\ud800\x"`, want: "unexpected end of hex escape at line 1 column 9"},
		{body: `"\ud800\udc0"`, want: "invalid escape at line 1 column 13"},
		{body: `"\uDFFF"`, want: "lone leading surrogate in hex escape at line 1 column 7"},
		{body: `"\ud800a`, want: "unexpected end of hex escape at line 1 column 8"},
	} {
		body := []byte(c.body)
		if c.hex != "" {
			body, _ = hex.DecodeString(c.hex)
		}
		_, fault := parsePyJSON(body)
		if fault == nil || fault.message(body) != c.want {
			t.Errorf("%.60q = %v, want %q", body, fault, c.want)
		}
	}
	for body, want := range map[string]string{
		strings.Repeat("[", 201) + strings.Repeat("]", 201):           strings.Repeat("[", 201) + strings.Repeat("]", 201),
		strings.Repeat(`{"a":`, 200) + "1" + strings.Repeat("}", 200): strings.Repeat("{'a': ", 200) + "1" + strings.Repeat("}", 200),
		strings.Repeat("9", 4300):                                     strings.Repeat("9", 4300),
		"NaN":                                                         "nan", "-Infinity": "-inf", "1e400": "inf", "-0": "0", "-0.0": "-0.0", `"\ud83d\ude00"`: "'\U0001F600'",
	} {
		v, fault := parsePyJSON([]byte(body))
		if fault != nil {
			t.Errorf("%.60q = %v, want %.60q", body, fault, want)
		} else if got := v.repr(); got != want {
			t.Errorf("%.60q = %.60q, want %.60q", body, got, want)
		}
	}
}

// An input's repr past 50 bytes is cut as pydantic-core cuts it: its first
// 25 bytes and its last 24, each cut back to whole characters (read from
// pydantic 2.12.5).
func TestMCPDevinCut(t *testing.T) {
	for s, want := range map[string]string{
		"a" + strings.Repeat("é", 30):   "'aééééééééééé...ééééééééééé'",
		"ab" + strings.Repeat("é", 30):  "'abééééééééééé...ééééééééééé'",
		strings.Repeat("é", 30) + "a":   "'éééééééééééé...éééééééééééa'",
		strings.Repeat("é", 30) + "ab":  "'éééééééééééé...ééééééééééab'",
		"a" + strings.Repeat("😀", 20):   "'a😀😀😀😀😀...😀😀😀😀😀'",
		"abc" + strings.Repeat("😀", 20): "'abc😀😀😀😀😀...😀😀😀😀😀'",
		strings.Repeat("😀", 20) + "abc": "'😀😀😀😀😀😀...😀😀😀😀😀abc'",
		strings.Repeat("é", 24):         "'" + strings.Repeat("é", 24) + "'",
	} {
		if got := pyCut(pythonRepr(s)); got != want {
			t.Errorf("cut %q = %q, want %q", s, got, want)
		}
	}
}

// A float is written as Python's repr writes it: its shortest digits, in
// positional notation from 1e-4 to below 1e16.
func TestMCPDevinFloatRepr(t *testing.T) {
	for f, want := range map[float64]string{
		1e16: "1e+16", 1e15: "1000000000000000.0", 1e-4: "0.0001", 1e-5: "1e-05", 0: "0.0", math.Copysign(0, -1): "-0.0", 5e-324: "5e-324",
		1e22: "1e+22", 123456789.123456789: "123456789.12345679", 0.1: "0.1", 100: "100.0", 1.5: "1.5", -2.25: "-2.25", math.MaxFloat64: "1.7976931348623157e+308",
		math.Inf(1): "inf", math.Inf(-1): "-inf", 12345678901234567e2: "1.2345678901234568e+18",
	} {
		if got := pyFloatRepr(f); got != want {
			t.Errorf("repr(%v) = %q, want %q", f, got, want)
		}
	}
	if got := pyFloatRepr(math.NaN()); got != "nan" {
		t.Errorf("repr(nan) = %q", got)
	}
}
