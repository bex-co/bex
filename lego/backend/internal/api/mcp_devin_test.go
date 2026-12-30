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
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// devinAnswer is a row of testdata/devin_mcp_answers.json: a POST of
// w37/m1154/t001 to Devin's MCP server on mcp.deepwiki.com/mcp (the server
// mcp.devin.ai runs), with no token and Mcp-Protocol-Version 2025-06-18, on
// 2026-12-29, and Devin's answer: its status, and its bytes for a 400, a 202
// (none) or a refusal. A result is the answer with its result written as its
// kind alone, since the tools differ: "result", "tool error", "tools", or
// "result <protocolVersion>". An answer under HTTP 200 is the message of the
// one event Devin's stream carries (devinEvent), which every row's was when
// w37/087 read them all again on 2026-12-30 and added 100: ids and methods
// with characters Go's encoders escape. w37/088 added the last 756 the same
// day, each answer in full: the prompts, resources, logging and completion
// methods, each field of their request models given each kind of value,
// names and uris that exercise Python's repr, and ids. w37/092 added 57 more
// on 2026-12-30: requests whose params hold NaN, Infinity, -Infinity or a
// number past a float64's range, in a tool's arguments, in _meta, in an
// input response and in the request models' own fields.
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
// answered it live (w37/m1154, w37/087): its transport's parse errors and its
// refusals of a message no JSON-RPC model holds, byte for byte, HTTP 400
// application/json with id null and no newline, in every session and in
// none; its 202 for a notification, an odd id's message and a client's
// response, application/json with no body; and every request's answer on its
// event stream: an unknown method's -32601, its request models' refusal of
// initialize, ping, tools/list and tools/call params, input responses among
// them, byte for byte, and a result of the same kind with the id in the
// same bytes; and the prompts, resources, logging and completion methods
// (devinOwnMethods) byte for byte, results included. A refused initialize
// opens no session. A served request whose params hold NaN or an infinity
// is served as there (TestMCPDevinNonFiniteArguments). /mcp answers each of
// them as mcp-go does (TestMCPServedMethodsReplayMCPGo replays them on both
// endpoints).
func TestMCPDevinAnswers(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	rows := devinAnswers()
	if len(rows) < 1839 {
		t.Fatalf("%d rows, want w37/m1154/t001's, w37/087's, w37/088's and w37/092's", len(rows))
	}
	for _, row := range rows {
		rec := postMCP(t, h, row.Body, nil)
		got, contentType := rec.Body.String(), rec.Header().Get("Content-Type")
		if row.Status == http.StatusOK {
			message, ok := devinStreamMessage(rec)
			if !ok {
				t.Errorf("%q = %d %v %.300q, want Devin's event stream %.300q", row.Body, rec.Code, rec.Header(), got, row.Answer)
				continue
			}
			got = message
		} else if rec.Code != row.Status || contentType != "application/json" {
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
			if json.Unmarshal([]byte(got), &answer) != nil || !bytes.Equal(answer.ID, want.ID) || `"`+devinResultKind(answer.Result)+`"` != string(want.Result) {
				t.Errorf("%q = %.300q, want a result like Devin's %s", row.Body, got, row.Answer)
			}
		case got != row.Answer:
			t.Errorf("%q = %q,\n want Devin's %q", row.Body, got, row.Answer)
		}
		if strings.Contains(row.Body, `"initialize"`) && validMCPSessionID(rec.Header().Get(mcpSessionHeader)) != strings.Contains(row.Answer, `"result":"result `) {
			t.Errorf("%q issued session %q, want one only for an initialize Devin serves", row.Body, rec.Header().Get(mcpSessionHeader))
		}
	}
}

// /mcp/cloud-agents declares at initialize what Devin's server declares, in
// its bytes, whatever the protocol version asked and the client's
// capabilities (read live on mcp.deepwiki.com on 2026-12-30, the four
// versions bex speaks and one it does not, each with and without its version
// header): logging, prompts and resources beside the tools, which it answers
// as that server does with none to offer (devinOwnMethods, TestMCPDevinAnswers).
func TestMCPDevinCapabilities(t *testing.T) {
	const devin = `{"logging":{},"prompts":{"listChanged":true},"resources":{"subscribe":false,"listChanged":true},"tools":{"listChanged":true}}`
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	for _, version := range []string{"2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25", "1999-01-01"} {
		for _, capabilities := range []string{`{}`, `{"roots":{"listChanged":true},"sampling":{},"elicitation":{}}`} {
			body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"` + version + `","capabilities":` + capabilities + `,"clientInfo":{"name":"t","version":"0"}}}`
			rec := postMCP(t, h, body, map[string]string{mcpSessionHeader: ""})
			message, _ := devinStreamMessage(rec)
			var answer struct {
				Result struct {
					Capabilities json.RawMessage
				}
			}
			if json.Unmarshal([]byte(message), &answer) != nil || string(answer.Result.Capabilities) != devin {
				t.Errorf("%s = %d %.300q, want Devin's capabilities %s", body, rec.Code, rec.Body.String(), devin)
			}
		}
	}
}

// devinStreamMessage is the one message of an answer on Devin's event stream
// (w37/087, read live on mcp.deepwiki.com on 2026-12-30): HTTP 200
// text/event-stream with X-Accel-Buffering: no, no-store and no-transform,
// no length, and an event of "event: message", a "data:" line and a blank
// line, each ended with "\r\n". ok is false for any other answer.
func devinStreamMessage(rec *httptest.ResponseRecorder) (message string, ok bool) {
	h := rec.Header()
	if rec.Code != http.StatusOK || h.Get("Content-Type") != "text/event-stream" || h.Get("X-Accel-Buffering") != "no" ||
		h.Get("Cache-Control") != "no-store, no-transform" || h.Get("Content-Length") != "" {
		return "", false
	}
	message, prefixed := strings.CutPrefix(rec.Body.String(), "event: message\r\ndata: ")
	message, suffixed := strings.CutSuffix(message, "\r\n\r\n")
	if !prefixed || !suffixed || strings.ContainsAny(message, "\r\n") {
		return "", false
	}
	return message, true
}

// Every answer on Devin's stream is chunked, with no Content-Length, as each
// of Devin's server's is (read live on mcp.deepwiki.com on 2026-12-30, a
// refusal as well as a result; w37/095): the ones bex writes itself, a
// refused param, an unknown method and the methods it has nothing to offer
// for, as well as the go-sdk's. It is read from a real server, since a
// httptest.ResponseRecorder never sets the length net/http does.
func TestMCPDevinStreamIsChunked(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	ts := httptest.NewServer(withGzip(srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)))
	defer ts.Close()
	for _, message := range []string{
		`"method":"tools/list","params":{"cursor":1}`,
		`"method":"initialize","params":{}`,
		`"method":"no/such"`,
		`"method":"prompts/list"`,
		`"method":"prompts/get","params":{"name":"x"}`,
		`"method":"ping"`,
		`"method":"tools/call","params":{"name":"no_such_tool"}`,
	} {
		resp, err := ts.Client().Do(mcpPostTo(ts, `{"jsonrpc":"2.0","id":1,`+message+`}`))
		if err != nil {
			t.Fatalf("%s: %v", message, err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || !bytes.HasPrefix(body, []byte("event: message\r\ndata: ")) {
			t.Errorf("%s = %d %q (%v), want an event of Devin's stream", message, resp.StatusCode, body, err)
		}
		if resp.ContentLength != -1 || !slices.Equal(resp.TransferEncoding, []string{"chunked"}) || resp.Header.Get("X-Accel-Buffering") != "no" {
			t.Errorf("%s = length %d, transfer encoding %q, %v, want it chunked with X-Accel-Buffering: no", message, resp.ContentLength, resp.TransferEncoding, resp.Header)
		}
	}
}

// mcpAnswered is the one JSON-RPC message an endpoint answered a request
// with: on /mcp the JSON body mcp-go writes, without its newline, and on
// /mcp/cloud-agents the message of Devin's stream (devinStreamMessage); ""
// for any other answer.
func mcpAnswered(path string, rec *httptest.ResponseRecorder) string {
	if path == cloudAgentsMountPath {
		message, _ := devinStreamMessage(rec)
		return message
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		return ""
	}
	message, ok := strings.CutSuffix(rec.Body.String(), "\n")
	if !ok {
		return ""
	}
	return message
}

// Devin's stream carries sse-starlette's ping comment while a request is
// answered, from its start and at its interval, 15 s, before and between its
// events (read live on mcp.deepwiki.com on 2026-12-30, ": ping - 2026-12-30
// 00:21:26.657146+00:00" 15.14 s after the headers of an ask_question call,
// and again at 30.15 s, its log line at 16.92 s between them). It ends with
// the answer, so a quick answer carries none, and /mcp's stream none at all.
func TestMCPDevinStreamPings(t *testing.T) {
	var released chan struct{}
	srv := mcp.NewServer(&mcp.Implementation{Name: "t", Version: "0"}, &mcp.ServerOptions{SupportedProtocolVersions: mcpProtocolVersions})
	mcputil.AddTool(srv, &mcp.Tool{Name: "slow"}, func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		if token := req.Params.GetProgressToken(); token != nil {
			_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{ProgressToken: token, Message: "step", Progress: 1})
		}
		<-released
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "<done>"}}}, nil, nil
	})
	const (
		every    = 5 * time.Millisecond
		ping     = `: ping - \d{4}-\d\d-\d\d \d\d:\d\d:\d\d(\.\d{6})?\+00:00\r\n\r\n`
		progress = `event: message\r\ndata: \{"jsonrpc":"2.0","method":"notifications/progress","params":\{[^\r\n]*\}\}\r\n\r\n`
		answer   = `event: message\r\ndata: \{"jsonrpc":"2.0","id":1,"result":\{"content":\[\{"type":"text","text":"<done>"\}\]\}\}\r\n\r\n`
	)
	for _, c := range []struct {
		path, call string
		every      time.Duration
		pinged     int // the tool answers after two pings that follow this many events; -1 for none
		want       string
	}{
		{cloudAgentsMountPath, `"name":"slow"`, every, 0, `^(` + ping + `){2,}` + answer + `$`},
		{cloudAgentsMountPath, `"name":"slow","_meta":{"progressToken":"p"}`, every, 1, `^(` + ping + `)*` + progress + `(` + ping + `){2,}` + answer + `$`},
		{cloudAgentsMountPath, `"name":"slow"`, time.Hour, -1, `^` + answer + `$`},
		{"/mcp", `"name":"slow"`, every, -1, `^\{"jsonrpc":"2.0","id":1,"result":\{"content":\[\{"type":"text","text":"\\u003cdone\\u003e"\}\]\}\}\n$`},
	} {
		released = make(chan struct{})
		release := sync.OnceFunc(func() { close(released) })
		if c.pinged < 0 {
			time.AfterFunc(10*every, release)
		}
		ts := httptest.NewServer(mcpStreamableHandler(func() *mcp.Server { return srv }, mcpEndpoint{path: c.path, devinPing: c.every}))
		client := ts.Client()
		client.Timeout = time.Minute // for a stream whose pings never come
		resp, err := client.Do(mcpPostTo(ts, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{`+c.call+`}}`))
		if err != nil {
			release()
			t.Fatalf("%s %s: %v", c.path, c.call, err)
		}
		var body strings.Builder
		events, pings := 0, 0
		for lines := bufio.NewReader(resp.Body); err == nil; {
			var line string
			line, err = lines.ReadString('\n')
			body.WriteString(line)
			switch {
			case strings.HasPrefix(line, "event: "):
				events, pings = events+1, 0
			case strings.HasPrefix(line, ": ping"):
				pings++
			}
			if events == c.pinged && pings == 2 {
				release()
			}
		}
		release()
		_ = resp.Body.Close()
		ts.Close()
		if !regexp.MustCompile(c.want).MatchString(body.String()) {
			t.Errorf("%s %s = %s %q (%v), want %s", c.path, c.call, resp.Header.Get("Content-Type"), body.String(), err, c.want)
		}
	}
	if got := string(devinPing(time.Date(2026, 12, 30, 0, 21, 26, 657146999, time.UTC))); got != ": ping - 2026-12-30 00:21:26.657146+00:00\r\n\r\n" {
		t.Errorf("ping = %q", got)
	}
	if got := string(devinPing(time.Date(2026, 12, 30, 1, 21, 26, 999, time.FixedZone("CET", 3600)))); got != ": ping - 2026-12-30 00:21:26+00:00\r\n\r\n" {
		t.Errorf("ping on a whole second = %q, want Python's str of it", got)
	}
}

// The answer is the last thing on Devin's stream: a ping due once it is
// written, before the handler returns and stops the ticker, stays unwritten,
// after a refusal as after a result.
func TestMCPDevinPingsEndWithTheAnswer(t *testing.T) {
	const progress = `{"jsonrpc":"2.0","method":"notifications/progress","params":{"progressToken":"p","progress":1}}`
	at := time.Date(2026, 12, 30, 0, 21, 26, 657146000, time.UTC)
	ping := string(devinPing(at))
	for _, answer := range []string{
		`{"jsonrpc":"2.0","id":1,"result":{"content":[]}}`,
		`{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"no"}}`,
	} {
		rec := httptest.NewRecorder()
		w := newDevinAnswerWriter(rec, mcpServed{}, time.Hour)
		w.Header().Set("Content-Type", "text/event-stream")
		w.pingAt(at)
		for _, message := range []string{progress, answer} {
			if _, err := w.Write([]byte("event: message\ndata: " + message + "\n\n")); err != nil {
				t.Fatal(err)
			}
			w.pingAt(at)
		}
		w.finish()
		if got, want := rec.Body.String(), ping+string(devinEvent([]byte(progress)))+ping+string(devinEvent([]byte(answer))); got != want {
			t.Errorf("stream = %q, want %q", got, want)
		}
	}
}

// Devin's server writes a string as pydantic-core does, whatever escapes the
// JSON it read or bex's encoders chose: only ", \ and the controls below
// U+0020 escaped, \b, \f, \n, \r and \t by their letters and the rest in
// lowercase hex, and every other character as it is (read live on
// mcp.deepwiki.com on 2026-12-30, the ids of TestMCPDevinAnswers' last rows).
func TestMCPDevinEncoded(t *testing.T) {
	for in, want := range map[string]string{
		`{"a":"\u003cb\u003e\u0026"}`:                     `{"a":"<b>&"}`,
		`{"a":"\u2028\u2029\u00e9\ud83d\ude00\/"}`:        "{\"a\":\"\u2028\u2029é😀/\"}",
		`{"\u003c":"\u0022\u005c\u0008\u000C\u001B"}`:     `{"<":"\"\\\b\f\u001b"}`,
		`{"a":"\\u003c","b":"\\\u003c"}`:                  `{"a":"\\u003c","b":"\\<"}`,
		`{"a":"\ud800","b":"\udc00x","c":"\ud800\u0041"}`: `{"a":"\ud800","b":"\udc00x","c":"\ud800A"}`,
		`{"a":"\n\t\r\"\\"}`:                              `{"a":"\n\t\r\"\\"}`,
		`[1,"\u0041",{"\u0041":true}]`:                    `[1,"A",{"A":true}]`,
		`{"a":"plain <&>"}`:                               `{"a":"plain <&>"}`,
	} {
		if got := string(devinEncoded([]byte(in))); got != want {
			t.Errorf("devinEncoded(%s) = %s, want %s", in, got, want)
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
