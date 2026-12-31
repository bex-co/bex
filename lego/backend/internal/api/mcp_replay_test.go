//go:build goexperiment.jsonv2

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
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	mcpgo "github.com/mark3labs/mcp-go/mcp"
	mcpgoserver "github.com/mark3labs/mcp-go/server"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The replay (w37/m1153): each POST a session sends for a method bex serves
// goes to mark3labs/mcp-go v1.4.0, served with the transport options of
// render-oss/render-mcp-server (cmd/server.go newStreamableHTTPServer, read at
// bb083ca), and to bex's /mcp and /mcp/cloud-agents, each in a session its
// initialize opened. The answers must agree in status, content type, session
// header and bytes, apart from what a result holds, which the tools pin.
//
// Render builds its server with Go 1.27 (its Dockerfile's golang:1.27), whose
// encoding/json runs on json/v2, and mcp-go's refusals are encoding/json's
// words, so the replay holds only under that encoding/json. bex-api's image
// builds with Go 1.26, where the pinned tests in mcp_session_test.go hold the
// same answers as literals.

// renderMCPGoVersion is the mcp-go render-mcp-server's go.mod names, at
// bb083ca as at 7466ded.
const renderMCPGoVersion = "v1.4.0"

// mcpGoReplayServer is mcp-go serving what render-mcp-server's transport
// does, with the instructions given, if any, and a tool of each name given,
// which answers text. tick reports one progress step first when the call asks
// for progress. get_service and trigger_deploy first read the argument they
// need as Render's handlers do (render-mcp-server 7466ded): mcp-go's
// RequireString (pkg/service/tools.go) and validate.RequiredToolParam
// (pkg/deploy/tools.go), each through GetArguments. With noWorkspace, every
// tool but list_workspaces and get_service, which read none, answers Render's
// config.ErrNoWorkspace instead, as a workspace-scoped tool of Render's
// answers a caller in several workspaces who names none
// (pkg/workspace/tools.go withSoleWorkspace).
func mcpGoReplayServer(instructions string, tools []string, noWorkspace bool) http.Handler {
	s := mcpgoserver.NewMCPServer("render-mcp-server", "dev",
		mcpgoserver.WithInstructions(instructions), mcpgoserver.WithHooks(new(mcpgoserver.Hooks)))
	for _, name := range tools {
		s.AddTool(mcpgo.NewTool(name), func(ctx context.Context, req mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
			if noWorkspace && name != "list_workspaces" && name != "get_service" {
				return mcpgo.NewToolResultError(renderNoWorkspace), nil
			}
			switch name {
			case "get_service":
				if _, err := req.RequireString("serviceId"); err != nil {
					return mcpgo.NewToolResultError(err.Error()), nil
				}
			case "trigger_deploy":
				if _, ok := req.GetArguments()["serviceId"]; !ok {
					return mcpgo.NewToolResultError("required parameter not present: serviceId"), nil
				}
			}
			if name != "tick" {
				return mcpgo.NewToolResultText("[]"), nil
			}
			if meta := req.Params.Meta; meta != nil && meta.ProgressToken != nil {
				_ = mcpgoserver.ServerFromContext(ctx).SendNotificationToClient(ctx, "notifications/progress",
					map[string]any{"progressToken": meta.ProgressToken, "progress": 1, "message": "step"})
			}
			return mcpgo.NewToolResultText("done"), nil
		})
	}
	return mcpgoserver.NewStreamableHTTPServer(s,
		mcpgoserver.WithStreamableHTTPProtocolVersions(mcpgo.LegacyProtocolVersions()...),
		mcpgoserver.WithSessionIdleTTL(30*time.Minute))
}

// mcpGoAsDevin serves h as /mcp/cloud-agents follows Devin's MCP server, on
// each line of an event stream too (w37/083, w37/085, w37/m1154). A POST is
// read as Devin's transport reads it (readDevinMessage, whose answers
// TestMCPUnparsableParamsAnswerMCPGos and TestMCPDevinTransportAnswers pin to
// Devin's own): its 400s and its 202 for a client's response are answered
// before mcp-go sees anything, a notification is answered with Devin's 202
// once mcp-go accepts it in the session, and a request goes to mcp-go as
// Devin's server read it. A request that server refuses (an unknown method,
// params its request model does not hold) goes to mcp-go as one mcp-go
// answers with the request's id, and gets the refusal in place of mcp-go's
// answer, with no session for an initialize; so does one for a method Devin's
// server serves and mcp-go does not (devinOwnMethods), with its answer there
// (w37/088). A tool it does not serve is a
// tool result with the refusal's id, naming the tool mcp-go read
// (mcpUnknownCloudAgentsTool, w37/082). Devin's server has no no-workspace
// refusal, so Render's is answered without the sentence that points at
// select_workspace, which /mcp/cloud-agents does not serve
// (errNoWorkspaceCloudAgents, w37/084). Each message mcp-go answers a request
// with, as JSON or on its stream, is an event of Devin's stream, with what
// mcp-go's encoder escapes and Devin's does not as it is (w37/087). A DELETE
// ends no session there, as Devin's server has none to end (w37/091).
func mcpGoAsDevin(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			answerDevinDelete(w, r.Header)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var refusal *jsonrpc.Error
		var result json.RawMessage
		notification := false
		version := r.Header.Get(mcpProtocolVersionHeader)
		asDevin := r.Method == http.MethodPost && version < mcpSessionlessProtocol && !mcpUnknownProtocolVersion(version)
		if asDevin {
			devin := httptest.NewRecorder()
			read, ok := readDevinMessage(devin, body)
			m := read.message
			method, _ := json.Marshal(m.Method)
			canonical := func(method []byte, params string) []byte {
				return slices.Concat([]byte(`{"jsonrpc":"2.0","id":`), m.ID, []byte(`,"method":`), method, []byte(params), []byte(`}`))
			}
			switch {
			case !ok || read.kind == devinResponse:
				if ok {
					answerDevinAccepted(devin)
				}
				maps.Copy(w.Header(), devin.Header())
				w.WriteHeader(devin.Code)
				_, _ = w.Write(devin.Body.Bytes())
				return
			case read.kind == devinNotification:
				body, notification = []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`), true
			case devinOwnMethods[m.Method].model != nil:
				params, _ := read.value.member("params")
				result, refusal = devinOwnMethods[m.Method].serve(m.Method, params)
				body = canonical([]byte(`"ping"`), "")
			case !slices.Contains(mcpRequestMethods, m.Method):
				refusal = &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "Method not found", Data: method}
				body = canonical([]byte(`"ping"`), "")
			default:
				served, refused := read.readRequest()
				switch refusal = refused; {
				case refusal == nil:
					body = canonical(method, `,"params":`+string(served.params))
				case m.Method == "initialize":
					body = canonical(method, `,"params":{"protocolVersion":"2025-06-18"}`)
				default:
					body = canonical([]byte(`"ping"`), "")
				}
			}
		}
		r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
		r.Header.Del("Content-Length")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		answer := func(message []byte) []byte {
			switch {
			case refusal != nil:
				return devinRefusalAnswer(message, refusal)
			case result != nil:
				return devinResultAnswer(message, result)
			}
			return cloudAgentsNoWorkspaceAnswer(devinUnknownToolAnswer(message))
		}
		var out []byte
		for _, line := range bytes.SplitAfter(rec.Body.Bytes(), []byte("\n")) {
			if data, ok := bytes.CutPrefix(line, []byte("data: ")); ok {
				out = append(append(out, "data: "...), answer(data)...)
				continue
			}
			out = append(out, answer(line)...)
		}
		maps.Copy(w.Header(), rec.Header())
		w.Header().Del("Content-Length")
		switch {
		case notification && rec.Code == http.StatusAccepted:
			answerDevinAccepted(w)
			return
		case refusal != nil:
			w.Header().Del(mcpSessionHeader)
		}
		if asDevin && rec.Code == http.StatusOK {
			w.Header().Set("Content-Type", "text/event-stream")
			out = asDevinStream(out)
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(out)
	})
}

// asDevinStream is mcp-go's answer to a request, one JSON message or its
// event stream, as Devin's stream: each message an event of its own, with
// what mcp-go's encoder escapes and Devin's does not as it is (w37/087).
func asDevinStream(answer []byte) []byte {
	var out []byte
	for _, line := range bytes.Split(answer, []byte("\n")) {
		if line, _ = bytes.CutPrefix(line, []byte("data: ")); bytes.HasPrefix(line, []byte("{")) {
			out = slices.Concat(out, []byte("event: message\r\ndata: "), mcpGoUnescaped(line), []byte("\r\n\r\n"))
		}
	}
	return out
}

// mcpGoUnescaped is message with what mcp-go's encoder escapes and Devin's
// does not as it is: <, >, &, U+2028 and U+2029.
func mcpGoUnescaped(message []byte) []byte {
	var out []byte
	for i := 0; i < len(message); i++ {
		if message[i] != '\\' || i+1 == len(message) {
			out = append(out, message[i])
			continue
		}
		if r, ok := mcpGoEscapes[string(message[i+1:min(i+6, len(message))])]; ok {
			out, i = append(out, r...), i+5
			continue
		}
		out, i = append(out, message[i], message[i+1]), i+1
	}
	return out
}

var mcpGoEscapes = map[string]string{"u003c": "<", "u003e": ">", "u0026": "&", "u2028": "\u2028", "u2029": "\u2029"}

func devinUnknownToolAnswer(message []byte) []byte {
	var refusal struct {
		ID    json.RawMessage `json:"id"`
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(message, &refusal) != nil || refusal.Error.Code != mcpgo.INVALID_PARAMS {
		return message
	}
	name, prefixed := strings.CutPrefix(refusal.Error.Message, "tool '")
	name, suffixed := strings.CutSuffix(name, "' not found: tool not found")
	if !prefixed || !suffixed {
		return message
	}
	result, _ := json.Marshal(mcpUnknownCloudAgentsTool(name))
	return []byte(`{"jsonrpc":"2.0","id":` + string(refusal.ID) + `,"result":` + string(result) + "}\n")
}

// cloudAgentsNoWorkspaceAnswer is message with Render's no-workspace refusal
// in /mcp/cloud-agents' words.
func cloudAgentsNoWorkspaceAnswer(message []byte) []byte {
	render, _ := json.Marshal(renderNoWorkspace)
	ours, _ := json.Marshal(cloudAgentsNoWorkspace)
	return bytes.Replace(message, render, ours, 1)
}

// devinRefusalAnswer is refusal in place of mcp-go's answer to a call Devin's
// server refuses, whether mcp-go ran it, refused its tool or could not read
// it.
func devinRefusalAnswer(message []byte, refusal *jsonrpc.Error) []byte {
	refused, _ := json.Marshal(refusal)
	return devinMemberAnswer(message, "error", refused)
}

// devinResultAnswer is result in place of mcp-go's answer to a request for a
// method Devin's server serves and mcp-go does not (devinOwnMethods).
func devinResultAnswer(message []byte, result json.RawMessage) []byte {
	return devinMemberAnswer(message, "result", result)
}

// devinMemberAnswer is an answer with mcp-go's id and value under key.
func devinMemberAnswer(message []byte, key string, value json.RawMessage) []byte {
	var answer struct {
		ID json.RawMessage `json:"id"`
	}
	if json.Unmarshal(message, &answer) != nil || answer.ID == nil {
		return message
	}
	return []byte(`{"jsonrpc":"2.0","id":` + string(answer.ID) + `,"` + key + `":` + string(value) + "}\n")
}

// mcpReplayRow is one POST of the replay, sent after the session's DELETE
// when deleted is set. A row in words calls the tools it names on each
// endpoint, and compares a tool's error in its words. A row from a caller
// with several workspaces is sent to bex by one, and to an mcp-go whose tools
// refuse it as Render's do.
type mcpReplayRow struct {
	name, body string
	header     map[string]string
	deleted    bool
	words      bool
	several    bool
}

// mcpReplayAnswer is what the replay compares of an answer.
type mcpReplayAnswer struct {
	status            int
	contentType, body string
	session           bool
}

// mcpReplayInitialize opens a session and returns its id.
const mcpReplayInitialize = `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`

func replayPost(t *testing.T, h http.Handler, session string, row mcpReplayRow) mcpReplayAnswer {
	t.Helper()
	header := map[string]string{mcpSessionHeader: session}
	for k, v := range row.header {
		header[k] = v
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, mcpPost(row.body, header))
	body := rec.Body.Bytes()
	// bex compresses where mcp-go does not: the bytes inside are compared.
	if rec.Header().Get("Content-Encoding") == "gzip" {
		body = gunzipOne(t, body)
	}
	return mcpReplayAnswer{
		status:      rec.Code,
		contentType: rec.Header().Get("Content-Type"),
		body:        replayShape(body, row.words),
		session:     validMCPSessionID(rec.Header().Get(mcpSessionHeader)),
	}
}

// replayShape is an answer's bytes with each result's content replaced by
// the names of its members, in their order, and a protocolVersion's value,
// and a notification's params by their names, sorted: on each line of an
// event stream too. A tool's error keeps its words in a row in words.
func replayShape(body []byte, words bool) string {
	var out []byte
	for _, line := range bytes.SplitAfter(body, []byte("\n")) {
		if data, ok := bytes.CutPrefix(line, []byte("data: ")); ok {
			out = append(append(out, "data: "...), replayMessageShape(data, words)...)
			continue
		}
		out = append(out, replayMessageShape(line, words)...)
	}
	return string(out)
}

func replayMessageShape(message []byte, words bool) []byte {
	var envelope struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Result json.RawMessage `json:"result"`
	}
	if json.Unmarshal(bytes.TrimSpace(message), &envelope) != nil {
		return message
	}
	value, sorted := envelope.Result, false
	if envelope.Method != "" {
		value, sorted = envelope.Params, true
	}
	names, ok := replayMembers(value)
	if !ok {
		return message
	}
	if sorted {
		slices.Sort(names)
	}
	shape, _ := json.Marshal("members: " + strings.Join(names, ","))
	if slices.Contains(names, "content") {
		shape = []byte(`"a tool's result"`)
		// Devin's refusal of a tool not served is compared in its words, and
		// in a row in words any tool's error.
		var result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		if json.Unmarshal(value, &result) == nil && result.IsError && len(result.Content) == 1 && (words || strings.HasPrefix(result.Content[0].Text, "Unknown tool: ")) {
			shape, _ = json.Marshal(result.Content[0].Text)
		}
	}
	return bytes.Replace(message, value, shape, 1)
}

// replayMembers are an object's member names in their order, with a
// protocolVersion's value and the names of a listing's tools, in its order.
func replayMembers(object json.RawMessage) ([]string, bool) {
	decoder := json.NewDecoder(bytes.NewReader(object))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, false
	}
	var names []string
	for decoder.More() {
		key, _ := decoder.Token()
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, false
		}
		name := key.(string)
		switch name {
		case "protocolVersion":
			name += "=" + string(value)
		case "tools":
			var tools []struct{ Name string }
			_ = json.Unmarshal(value, &tools)
			listed := make([]string, len(tools))
			for i, tool := range tools {
				listed[i] = tool.Name
			}
			name += "=" + strings.Join(listed, " ")
		}
		names = append(names, name)
	}
	return names, true
}

// mcpReplayRows are the rows of w37/m1153/t001: ids, keys in another case,
// params mcp-go's request types cannot hold, and the answer to each method.
func mcpReplayRows() []mcpReplayRow {
	calls := map[string]string{
		"initialize": `"params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`,
		"ping":       `"params":{}`,
		"tools/list": `"params":{}`,
		"tools/call": `"params":{"name":"list_workspaces","arguments":{}}`,
	}
	methods := []string{"initialize", "ping", "tools/list", "tools/call"}
	var rows []mcpReplayRow
	add := func(name, body string, header ...string) {
		row := mcpReplayRow{name: name, body: body, header: map[string]string{}}
		for i := 0; i+1 < len(header); i += 2 {
			row.header[header[i]] = header[i+1]
		}
		rows = append(rows, row)
	}
	for _, method := range methods {
		message := func(id, params string) string {
			return `{"jsonrpc":"2.0","id":` + id + `,"method":"` + method + `",` + params + `}`
		}
		add(method, message("1", calls[method]))
		add(method+" gzip", message("1", calls[method]), "Accept-Encoding", "gzip")
		for _, id := range []string{`"a"`, `"a<&>"`, `"\u0061"`, `7`, `-3`, `9007199254740993`, `9223372036854775807`, `1e3`, `-0`, `1.0`,
			`{}`, `{"b":1,"a":2.50}`, `[1]`, `[]`, `true`, `false`, `1.5`, `1.50`, `-2.25`, `12345678901234567890123`, `1e400`, `1e-400`, `0.1e1`} {
			add(method+" id "+id, message(id, calls[method]))
		}
		for _, params := range []string{`[1]`, `[]`, `"x"`, `1`, `true`, `null`, `{}`} {
			add(method+" params "+params, message("1", `"params":`+params))
		}
		add(method+" no params", message("1", `"x":1`))
		with := func(member string) string {
			if calls[method] == `"params":{}` {
				return `"params":{` + member + `}`
			}
			return strings.Replace(calls[method], `"params":{`, `"params":{`+member+`,`, 1)
		}
		for _, member := range []string{`"_meta":{"progressToken":"p"}`, `"_meta":1`, `"_meta":[]`, `"_meta":null`, `"_META":{"progressToken":"p"}`,
			`"_meta":{"PROGRESSTOKEN":"p"}`, `"x":1`, `"_meta":{"a":1},"_meta":{"b":2}`} {
			add(method+" with "+member, message("1", with(member)))
		}
		add(method+" a string id in markup", message(`"<a>"`, with(`"_meta":{"progressToken":"p"}`)))
		upper := strings.NewReplacer(`"jsonrpc"`, `"JSONRPC"`, `"id"`, `"ID"`, `"method"`, `"METHOD"`, `"params"`, `"PARAMS"`)
		add(method+" keys in capitals", upper.Replace(message("1", calls[method])))
		add(method+" params in capitals", strings.Replace(message("1", calls[method]), `"params"`, `"Params"`, 1))
		add(method+" two params", message("1", `"params":[1],`+strings.Replace(calls[method], `"params"`, `"PARAMS"`, 1)))
	}
	initialize := func(params string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"initialize","params":` + params + `}`
	}
	for _, params := range []string{
		`{"protocolVersion":1}`, `{"protocolVersion":null}`, `{"PROTOCOLVERSION":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`,
		`{"protocolVersion":"2025-06-18","CAPABILITIES":[],"clientInfo":{"name":"t","version":"0"}}`,
		`{"capabilities":[]}`, `{"capabilities":"x"}`, `{"capabilities":{"roots":1}}`, `{"capabilities":{"roots":{"listChanged":1}}}`,
		`{"capabilities":{"experimental":1}}`, `{"capabilities":{"extensions":[]}}`, `{"capabilities":{"sampling":1}}`, `{"capabilities":{"elicitation":"x"}}`,
		`{"capabilities":{"tasks":1}}`, `{"clientInfo":"x"}`, `{"clientInfo":{"name":1}}`, `{"clientInfo":{"version":true}}`, `{"clientInfo":{"icons":1}}`,
		`{"clientInfo":{"icons":[1]}}`, `{"clientInfo":{"icons":[{"src":1}]}}`, `{"clientInfo":{"NAME":"t","VERSION":"0"}}`, `{"protocolVersion":"2025-06-18"}`,
		`{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`, `{"protocolVersion":"1999-01-01","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`,
	} {
		add("initialize "+params, initialize(params))
	}
	list := func(params string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":` + params + `}`
	}
	for _, params := range []string{`{"cursor":1}`, `{"cursor":null}`, `{"cursor":""}`, `{"cursor":"x"}`, `{"cursor":"bGlzdF93b3Jrc3BhY2Vz"}`, `{"CURSOR":1}`, `{"Cursor":"x"}`,
		`{"cursor":"x","CURSOR":1}`, `{"CURSOR":1,"cursor":"x"}`} {
		add("tools/list "+params, list(params))
	}
	call := func(params string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + params + `}`
	}
	for _, params := range []string{
		`{"name":1}`, `{"name":null}`, `{"name":"list_workspaces","arguments":"x"}`, `{"name":"list_workspaces","arguments":[1]}`, `{"name":"list_workspaces","arguments":1}`,
		`{"name":"list_workspaces","arguments":null}`, `{"name":"list_workspaces"}`, `{"NAME":"list_workspaces","ARGUMENTS":{}}`, `{"Name":"list_workspaces"}`,
		`{"name":"no_such","NAME":"list_workspaces"}`, `{"NAME":"list_workspaces","name":"no_such"}`, `{"name":"no_such"}`, `{"name":""}`, `{}`,
		`{"name":"list_workspaces","task":1}`, `{"name":"list_workspaces","task":{"ttl":"x"}}`, `{"name":"list_workspaces","task":{"ttl":1.5}}`,
		`{"name":"list_workspaces","inputResponses":1}`, `{"name":"list_workspaces","requestState":1}`, `{"name":"list_workspaces","_meta":"x"}`,
		`{"name":"list_workspaces","_meta":{"progressToken":null}}`, `{"name":"list_workspaces","arguments":{"NAME":"x"}}`,
	} {
		add("tools/call "+params, call(params))
	}
	for _, token := range []string{`"p"`, `7`, `{"a":1}`} {
		add("tick with progress "+token, call(`{"name":"tick","arguments":{},"_meta":{"progressToken":`+token+`}}`))
		add("tick with progress "+token+" and an odd id", strings.Replace(call(`{"name":"tick","arguments":{},"_meta":{"progressToken":`+token+`}}`), `"id":1`, `"id":{"x":[1.50]}`, 1))
	}
	add("tick", call(`{"name":"tick","arguments":{}}`))
	for _, params := range []string{
		`{"name":"list_workspaces","task":{"ttl":5}}`, `{"name":"list_workspaces","task":{}}`, `{"name":"list_workspaces","task":{"ttl":1.0}}`,
		`{"name":"list_workspaces","task":{"ttl":1e3}}`, `{"name":"list_workspaces","task":{"ttl":-0}}`, `{"name":"list_workspaces","task":{"ttl":9223372036854775808}}`,
		`{"name":"list_workspaces","inputResponses":{"a":1}}`, `{"name":"list_workspaces","requestState":"s"}`,
		`{"name":1,"_meta":"x"}`, `{"_meta":"x","name":1}`, `{"name":"<x>"}`, `{"name":"a\u2028b"}`, `{"argument\u017f":{},"name":"list_workspaces"}`,
		// A tool only /mcp serves, and names Python's repr quotes or escapes
		// in Devin's refusal on /mcp/cloud-agents (w37/082).
		`{"name":"list_services","arguments":{}}`, `{"name":"archive_agent_session","arguments":{"id":"ags-x"}}`, `{"name":"it's"}`, `{"name":"a\"b'c"}`,
		`{"name":"a\nb\tc\r"}`, `{"name":"a\\b"}`, `{"name":"caf\u00e9"}`, `{"name":"a\u0000b\u007f"}`, `{"name":"a\u00a0b\u200b"}`, `{"name":"a\ud83d\ude00b"}`,
		`{"name":"a\udbff\udfffb"}`, `{"name":"a\ue000b"}`,
	} {
		add("tools/call "+params, call(params))
	}
	// Arguments that are no object (w37/083), to a tool that needs none and to
	// two that need serviceId, a read and a write, in words: Render's tools
	// read them as none, and Devin's server refuses them.
	for _, tool := range []string{"list_workspaces", "get_service", "trigger_deploy"} {
		start := len(rows)
		for _, args := range []string{`"x"`, `""`, `"{\"serviceId\":\"srv-x\"}"`, `[1]`, `[]`, `[{"serviceId":"srv-x"}]`, `1`, `1.5`, `-0`, `true`, `false`, `null`, `{}`} {
			add("tools/call "+tool+" arguments "+args, call(`{"name":"`+tool+`","arguments":`+args+`}`))
		}
		add("tools/call "+tool+" with no arguments", call(`{"name":"`+tool+`"}`))
		add("tools/call "+tool+" ARGUMENTS \"x\"", call(`{"name":"`+tool+`","ARGUMENTS":"x"}`))
		add("tools/call "+tool+" arguments {} then \"x\"", call(`{"name":"`+tool+`","arguments":{},"arguments":"x"}`))
		add("tools/call "+tool+" arguments \"x\" then {}", call(`{"name":"`+tool+`","arguments":"x","arguments":{}}`))
		add("tools/call "+tool+" arguments \"x\" and an odd id", strings.Replace(call(`{"name":"`+tool+`","arguments":"x"}`), `"id":1`, `"id":{"x":[1.50]}`, 1))
		for i := range rows[start:] {
			rows[start+i].words = true
		}
	}
	// A serviceId that is no string, to get_service in words, from a caller
	// whose workspace is known and from one with several: mcp-go's
	// RequireString refuses it, null included (w37/105).
	for _, several := range []bool{false, true} {
		for _, id := range []string{`null`, `7`, `1.5`, `true`, `[]`, `["srv-x"]`, `{}`, `"srv-x","serviceId":7`} {
			params := `{"name":"get_service","arguments":{"serviceId":` + id + `}}`
			add(fmt.Sprintf("tools/call several=%t %s", several, params), call(params))
			rows[len(rows)-1].words, rows[len(rows)-1].several = true, several
		}
	}
	// The params Devin's server refuses or reads (devinCallParams, w37/085),
	// to a tool neither endpoint serves and to one each serves: mcp-go reads
	// them on /mcp, and Devin's server on /mcp/cloud-agents.
	for _, params := range slices.Concat(slices.Collect(maps.Values(devinCallParams))...) {
		for _, tool := range []string{"no_such", "list_workspaces"} {
			params := strings.ReplaceAll(params, `"no_such"`, `"`+tool+`"`)
			body := `{"jsonrpc":"2.0","id":1,"method":"tools/call"}`
			if params != "" {
				body = call(params)
			}
			add("tools/call Devin's "+params, body)
		}
	}
	// A call that names no workspace from a caller with several, in words: the
	// refusal names select_workspace on /mcp, which serves it, and not on
	// /mcp/cloud-agents, which does not (w37/084). list_workspaces still runs,
	// and a tool only /mcp serves is unknown on /mcp/cloud-agents first.
	start := len(rows)
	for _, params := range []string{
		`{"name":"list_agent_sessions","arguments":{}}`, `{"name":"list_agent_sessions"}`, `{"name":"list_agent_sessions","arguments":null}`,
		`{"name":"list_agent_sessions","arguments":"x"}`, `{"name":"list_agent_sessions","arguments":{},"_meta":{"progressToken":"p"}}`,
		`{"name":"create_agent_session","arguments":{}}`, `{"name":"get_agent_session","arguments":{"id":"ags-x"}}`,
		`{"name":"list_repos","arguments":{}}`, `{"name":"list_services","arguments":{}}`, `{"name":"list_workspaces","arguments":{}}`,
	} {
		add("tools/call from a caller in two workspaces "+params, call(params))
	}
	for i := range rows[start:] {
		rows[start+i].words, rows[start+i].several = true, true
	}
	for _, params := range []string{`{"cursor":1,"_meta":"x"}`, `{"_meta":"x","cursor":1}`} {
		add("tools/list "+params, list(params))
	}
	// mcp-go's cursors (server/server.go listByPagination): the base64 of the
	// name the listing starts after, alone or with a dot and a tie-break's, and
	// what does not decode, the go-sdk's own cursor among them (w37/081).
	for _, cursor := range []string{
		`bGlzdF93b3Jrc3BhY2Vz.`, `bGlzdF93b3Jrc3BhY2Vz.eA==`, `bGlzdF93b3Jrc3BhY2Vz.x`, `bGlzdF93b3Jrc3BhY2Vz.eA==.eA==`, `.`, `..`, `eA==.`,
		`bGlzdF93b3Jr`, `bGlzdF9zZXJ2aWNlcw==`, `bGlzdF9hZ2VudF9zZXNzaW9ucw==`, `Y3JlYXRlX3dlYl9zZXJ2aWNl`, `YQ==`, `enp6`, `/w==`, `none`,
		`bGlz\ndF93b3Jrc3BhY2Vz`, `bGlzdF93b3Jrc3BhY2Vz\r\n`, `\u0062GlzdF93b3Jrc3BhY2Vz`, ` bGlzdF93b3Jrc3BhY2Vz`, `bGlzdF93b3Jrc3BhY2V`,
		`bGlzdF93b3Jrc3BhY2Vz=`, `bGlzdF93b3Jrc3BhY2Vz==`, `bGlzdF93b3Jrc3BhY2VzYQ`, `YQ`, `YQ=`, `-_8=`, `F38DAQL_gAABAQEHTGFzdFVJRAEMAAAAFP-AAQ9saXN0X3dvcmtzcGFjZXMA`,
	} {
		add("tools/list cursor "+cursor, list(`{"cursor":"`+cursor+`"}`))
	}
	for _, params := range []string{`{"cursor":"x","cursor":"bGlzdF93b3Jrc3BhY2Vz"}`, `{"cursor":"bGlzdF93b3Jrc3BhY2Vz","CURSOR":"x"}`,
		`{"CURSOR":"bGlzdF93b3Jrc3BhY2Vz"}`, `{"cursor":"bGlzdF93b3Jrc3BhY2Vz","_meta":{"progressToken":"p"}}`, `{"cursor":"x","_meta":{"progressToken":"p"}}`} {
		add("tools/list "+params, list(params))
	}
	for _, params := range []string{`{"protocolVersion":1,"capabilities":[]}`, `{"capabilities":{"roots":{}},"CAPABILITIES":{"sampling":1}}`,
		`{"capabilities":{"roots":{}},"capabilities":[]}`, `{"protocolVersion":"2025-06-18","protocolVersion":null}`, `{"protocolversion":"2025-06-18"}`,
		`{"protocol_version":"2025-06-18"}`, `{"_meta":{"progressToken":"p"},"protocolVersion":"2025-06-18"}`} {
		add("initialize "+params, initialize(params))
	}
	// Each field of mcp-go's request types, given each kind of value.
	for method, paths := range map[string][]string{
		"initialize": {"protocolVersion", "capabilities", "capabilities.extensions", "capabilities.experimental", "capabilities.roots",
			"capabilities.roots.listChanged", "capabilities.sampling", "capabilities.sampling.context", "capabilities.sampling.tools",
			"capabilities.elicitation", "capabilities.elicitation.form", "capabilities.elicitation.url", "capabilities.tasks",
			"capabilities.tasks.list", "capabilities.tasks.cancel", "capabilities.tasks.requests", "capabilities.tasks.requests.tools",
			"capabilities.tasks.requests.tools.call", "capabilities.tasks.requests.sampling", "capabilities.tasks.requests.sampling.createMessage",
			"capabilities.tasks.requests.elicitation", "capabilities.tasks.requests.elicitation.create", "clientInfo", "clientInfo.name",
			"clientInfo.version", "clientInfo.title", "clientInfo.description", "clientInfo.websiteUrl", "clientInfo.icons", "clientInfo.icons.0",
			"clientInfo.icons.0.src", "clientInfo.icons.0.mimeType", "clientInfo.icons.0.sizes", "clientInfo.icons.0.sizes.0", "clientInfo.icons.0.theme"},
		"ping":       {"_meta"},
		"tools/list": {"cursor", "_meta"},
		"tools/call": {"name", "arguments", "_meta", "task", "task.ttl", "inputResponses", "inputResponses.a", "requestState"},
	} {
		for _, path := range paths {
			for _, value := range []string{`1`, `1.5`, `"x"`, `true`, `[]`, `[1]`, `{}`, `null`} {
				nested := value
				tokens := strings.Split(path, ".")
				for i := len(tokens) - 1; i >= 0; i-- {
					if tokens[i] == "0" {
						nested = "[" + nested + "]"
					} else {
						nested = `{"` + tokens[i] + `":` + nested + `}`
					}
				}
				add(method+" "+path+"="+value, `{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+nested+`}`)
			}
		}
	}
	// A number past a float64's range (w37/097): refused wherever mcp-go reads
	// an any, by the path to the first, a call's arguments after the rest of
	// its params and only the last of two; and served where mcp-go keeps the
	// value as it was sent or does not read it. Two that Devin's server reads,
	// where the mcp-go of its side of the replay cannot, are in
	// TestMCPUnparsableParamsAnswerMCPGos.
	for _, params := range []string{
		`"arguments":{"a":1e400}`, `"arguments":{"a":-1E+400}`, `"arguments":{"a":1.7976931348623159e308}`,
		`"arguments":{"a":1.7976931348623157e308}`, `"arguments":{"a":1e-400}`, `"arguments":{"a":"1e400"}`, `"arguments":1e400`, `"arguments":[1,1e400]`,
		`"arguments":[[],[{}],"]",{"[":"{"},[2,[1e400]]]`, `"arguments":{"a":{"b":[{"c":1e400}]}}`, `"arguments":{"a":[0,1e400]}`, `"arguments":{"12":1e400}`,
		`"arguments":{"a.5":1e400}`, `"arguments":{"5.a":1e400}`, `"arguments":{"":1e400}`, `"arguments":{"a":{"":1e400}}`, `"arguments":{"":{"a":1e400}}`,
		`"arguments":{"a/b~c.d":1e400}`, `"arguments":{"\u0061<\u2028\"":1e400}`, `"arguments":{"\ud800":1e400}`, `"arguments":{"a":1e400,"b":1e401}`,
		`"arguments":{"a":1e400},"arguments":{}`, `"arguments":{"a":1e400},"arguments":null`, `"arguments":{},"ARGUMENTS":{"a":1e400}`,
		`"arguments":{"a":1e400},"_meta":{"b":1e401}`, `"arguments":{"a":1e400},"task":1`, `"_meta":{"b":1e401},"task":1`, `"task":1,"_meta":{"b":1e401}`,
		`"_meta":{"b":1e401},"_meta":{}`, `"_meta":{"a":[1e400]}`, `"_META":{"a":1e400}`, `"_meta":{"progressToken":1e400}`,
		`"inputResponses":{"a":1e400}`, `"task":{"x":1e400}`, `"x":1e400`,
	} {
		add("tools/call with "+params, call(`{"name":"list_workspaces",`+params+`}`))
	}
	add("tools/call two params, the first with 1e400", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"arguments":{"a":1e400}},"params":{"name":"list_workspaces"}}`)
	for _, params := range []string{`{"cursor":"x","_meta":{"x":[[1e400]]}}`, `{"cursor":1e400}`, `{"x":1e400}`} {
		add("tools/list "+params, list(params))
	}
	for _, capabilities := range []string{`"experimental":{"x":1e400}`, `"experimental":{"x":{"y":[1e400]}}`, `"extensions":{"x/y":1e400}`, `"extensions":{"":1e400}`,
		`"extensions":{"x":1e400},"extensions":{"x":1}`, `"sampling":{"x":1e400}`} {
		add("initialize with "+capabilities, initialize(`{"protocolVersion":"2025-06-18","capabilities":{`+capabilities+`},"clientInfo":{"name":"t","version":"0"}}`))
	}
	// A notification's params are read into an any too, but for a requestId.
	for _, params := range []string{`{"x":1e400}`, `{"_meta":{"x":[1e400]}}`, `{"x":1e-400}`, `{"x":1e400,"x":1}`, `{"requestId":1e400}`, `{"requestId":{"a":1e400}}`,
		`{"requestId":1` + strings.Repeat("0", 309) + `.5}`, `{"REQUESTID":1e400}`, `{"requestId":7,"reason":1e400}`} {
		for _, method := range []string{"notifications/cancelled", "no/such"} {
			add(method+" "+params, `{"jsonrpc":"2.0","method":"`+method+`","params":`+params+`}`)
		}
	}
	// One more member, first and last (w37/102): one mcp-go does not read, which
	// it skips whatever its value, and a second of one it reads, where it reads
	// both, so the first can be refused.
	deep := strings.Repeat("[", 1200) + strings.Repeat("]", 1200) // past the go-sdk's bound
	for _, message := range []struct{ name, members string }{
		{"initialize", `"jsonrpc":"2.0","id":1,"method":"initialize",` + calls["initialize"]},
		{"ping", `"jsonrpc":"2.0","id":1,"method":"ping",` + calls["ping"]},
		{"tools/list", `"jsonrpc":"2.0","id":1,"method":"tools/list",` + calls["tools/list"]},
		{"tools/call", `"jsonrpc":"2.0","id":1,"method":"tools/call",` + calls["tools/call"]},
		{"a request not served", `"jsonrpc":"2.0","id":1,"method":"no/such","params":{}`},
		{"notifications/initialized", `"jsonrpc":"2.0","method":"notifications/initialized","params":{}`},
		{"notifications/progress", `"jsonrpc":"2.0","method":"notifications/progress","params":{"progressToken":"p","progress":1}`},
		{"a notification not served", `"jsonrpc":"2.0","method":"no/such","params":{}`},
	} {
		for _, member := range []string{
			`"error":1`, `"error":"x"`, `"error":[]`, `"error":null`, `"error":{}`, `"error":{"code":"x"}`, `"error":{"code":1.5}`, `"error":{"code":1,"message":1}`,
			`"error":{"code":1,"message":"m"}`, `"ERROR":1`, `"x":1`, `"x":` + deep, `"error":` + deep, `"result":null`, `"result":1`,
			`"jsonrpc":1`, `"jsonrpc":null`, `"jsonrpc":"1.0"`, `"jsonrpc":"2.0"`, `"JSONRPC":{}`, `"method":null`, `"method":1`, `"id":null`, `"id":2`,
			`"params":[1]`, `"params":"x"`, `"params":null`, `"params":{"x":1e400}`, `"PARAMS":1`,
			`"params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}`,
		} {
			label := strings.Replace(member, deep, "deep", 1)
			add(message.name+" after "+label, `{`+member+`,`+message.members+`}`)
			add(message.name+" before "+label, `{`+message.members+`,`+member+`}`)
		}
	}
	for _, body := range []string{`{"JSONRPC":"2.0","METHOD":"notifications/initialized"}`, `{"jsonrpc":"2.0","Method":"notifications/cancelled","Params":{"requestId":1}}`,
		`{"jsonrpc":"2.0","method":"notifications/progress"}`, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"_meta":{"progressToken":1}}}`} {
		add("a notification "+body, body)
	}
	const modern = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}`
	for _, params := range []string{`"params":{` + modern + `,"_meta":{}}`, `"params":{` + modern + `,"_meta":null}`, `"params":[1],"params":{` + modern + `}`} {
		add("a protocol version in "+params, `{"jsonrpc":"2.0","id":1,"method":"ping",`+params+`}`)
	}
	// A value nested to the go-sdk's bound, one past it and to encoding/json's
	// own, 10,000, which mcp-go reads, and one past that (w37/103): % is the
	// value, which the message nests level deep.
	nested := func(message string, level, depth int, core string) string {
		return strings.Replace(message, "%", strings.Repeat("[", depth-level)+core+strings.Repeat("]", depth-level), 1)
	}
	for _, at := range []struct {
		message string
		level   int
	}{
		{`{"jsonrpc":"2.0","id":%,"method":"ping"}`, 1},
		{`{"jsonrpc":"2.0","id":1,"method":"ping","params":{"_meta":{"x":%}}}`, 3},
		{`{"jsonrpc":"2.0","id":{"a":1.50},"method":"ping","PARAMS":{"_META":{"x":%}}}`, 3},
		{list(`{"cursor":%}`), 2},
		{list(`{"cursor":"bGlzdF93b3Jrc3BhY2Vz","_meta":{"x":%}}`), 3},
		{call(`{"name":"list_workspaces","arguments":%}`), 2},
		{call(`{"name":"list_workspaces","arguments":{"x":%}}`), 3},
		{call(`{"name":"list_workspaces","_meta":{"x":%}}`), 3},
		{call(`{"name":"list_workspaces","task":{"x":%}}`), 3},
		{call(`{"name":"get_service","arguments":{"x":%}}`), 3},
		{call(`{"name":"trigger_deploy","arguments":{"x":%}}`), 3},
		{call(`{"name":"no_such","arguments":{"x":%}}`), 3},
		{call(`{"name":"tick","arguments":{},"_meta":{"x":%,"progressToken":"p"}}`), 3},
		{initialize(`{"capabilities":{"experimental":{"x":%}}}`), 4},
		{initialize(`{"protocolVersion":"2025-06-18","capabilities":{"x":%},"clientInfo":{"name":"t","version":"0"}}`), 3},
		{initialize(`{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0","icons":[{"x":%}]}}`), 5},
		{`{"jsonrpc":"2.0","method":"notifications/initialized","params":{"x":%}}`, 2},
	} {
		for _, depth := range []int{1000, 1001, 10000, 10001} {
			for _, core := range []string{`"]"`, `1e400`} {
				name := fmt.Sprintf("%s nested %d deep around %s", at.message, depth, core)
				if strings.Contains(at.message, `"tick"`) {
					name = "tick " + name
				}
				add(name, nested(at.message, at.level, depth, core))
				rows[len(rows)-1].words = !strings.Contains(at.message, `"list_workspaces"`)
			}
		}
	}
	// The rows Devin's server answered live (TestMCPDevinAnswers, w37/m1154):
	// mcp-go's answers on /mcp, and Devin's on /mcp/cloud-agents.
	for _, row := range devinAnswers() {
		add("Devin's "+row.Body, row.Body)
	}
	// A client's response in the session its initialize opened, in one this
	// instance never issued, in none, and after the session's DELETE
	// (w37/073). Neither server sent a request, so none is pending.
	elsewhere := newMCPSessionID()
	for _, body := range []string{`{"jsonrpc":"2.0","id":1,"result":{"a":1}}`, `{"jsonrpc":"2.0","id":1,"error":{"code":1,"message":"x"}}`,
		`{"jsonrpc":"2.0","id":null,"result":{"a":1}}`, `{"id":7,"result":false}`, `{"jsonrpc":"2.0","id":"a","result":{"a":1}}`, `{"jsonrpc":"2.0","id":1,"result":{}}`} {
		add("response "+body, body)
		add("response "+body+" in a session never issued", body, mcpSessionHeader, elsewhere)
		add("response "+body+" with no session", body, mcpSessionHeader, "")
		add("response "+body+" after its DELETE", body)
		rows[len(rows)-1].deleted = true
	}
	return rows
}

// mcpReplayLeft are the rows where bex still answers otherwise, by the
// endpoint and the row, each with the item that owns it. A row named here that
// comes to agree fails the replay, so the list stays true.
var mcpReplayLeft = map[string]string{}

// TestMCPServedMethodsReplayMCPGo replays every row on mcp-go and on bex's two
// endpoints, each in a session of its own, and fails on each row where they
// differ. /mcp/cloud-agents serves no instructions, calls list_agent_sessions
// where /mcp calls list_workspaces but in a row in words, refuses a tool
// outside its toolset and arguments that are no object in Devin's words, and
// a call with no workspace without pointing at select_workspace, and its
// mcp-go does the same.
func TestMCPServedMethodsReplayMCPGo(t *testing.T) {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/mark3labs/mcp-go" && dep.Version != renderMCPGoVersion {
				t.Fatalf("the replay serves mcp-go %s, where render-mcp-server's go.mod names %s: move both together", dep.Version, renderMCPGoVersion)
			}
		}
	}
	srv, _, _, _ := soleWorkspaceServer(t)
	type endpoint struct {
		ours, theirs http.Handler
		tool         string
	}
	open := func(h http.Handler, deleted bool) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, mcpPost(mcpReplayInitialize, map[string]string{mcpSessionHeader: ""}))
		if rec.Code != http.StatusOK {
			t.Fatalf("initialize = %d %s", rec.Code, rec.Body.String())
		}
		session := rec.Header().Get(mcpSessionHeader)
		if deleted {
			del := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
			del.Header.Set(mcpSessionHeader, session)
			del.Header.Set(mcpProtocolVersionHeader, "2025-06-18")
			rec = httptest.NewRecorder()
			// mcp-go ends the session; Devin's server has none to end.
			if h.ServeHTTP(rec, del); rec.Code != http.StatusOK && rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("DELETE = %d %s", rec.Code, rec.Body.String())
			}
		}
		return session
	}
	// Each endpoint's mcp-go serves a tool of each name bex lists there, so a
	// listing's tools compare by name.
	listed := func(h http.Handler) []string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, mcpPost(mcpToolsListBody, map[string]string{mcpSessionHeader: open(h, false)}))
		answer := rec.Body.Bytes()
		if message, ok := devinStreamMessage(rec); ok {
			answer = []byte(message)
		}
		names, _ := mcpListedNames(answer)
		if len(names) == 0 {
			t.Fatalf("tools/list = %d %.200q", rec.Code, rec.Body.String())
		}
		return names
	}
	mcpHandler, cloudAgents := srv.mcpHTTPHandler(), srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	endpoints := map[string]endpoint{
		"/mcp":               {mcpHandler, mcpGoReplayServer("instructions", listed(mcpHandler), false), "list_workspaces"},
		cloudAgentsMountPath: {cloudAgents, mcpGoAsDevin(mcpGoReplayServer("", listed(cloudAgents), false)), "list_agent_sessions"},
		"tick":               {mcpStreamableHandler(sync.OnceValue(progressServer), mcpEndpoint{path: "/mcp"}), mcpGoReplayServer("", []string{"tick"}, false), "tick"},
	}
	// soleWorkspaceServer's person belongs to both of its workspaces.
	person := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), core.Identity{Subject: "person", Method: "session", Human: true})))
		})
	}
	several := map[string]endpoint{
		"/mcp":               {person(mcpHandler), mcpGoReplayServer("instructions", listed(mcpHandler), true), "list_workspaces"},
		cloudAgentsMountPath: {person(cloudAgents), mcpGoAsDevin(mcpGoReplayServer("", listed(cloudAgents), true)), "list_agent_sessions"},
	}
	rows := 0
	for _, row := range mcpReplayRows() {
		paths := []string{"/mcp", cloudAgentsMountPath}
		if strings.HasPrefix(row.name, "tick") {
			paths = []string{"tick"}
		}
		for _, path := range paths {
			e := endpoints[path]
			if row.several {
				e = several[path]
			}
			sent := row
			if !row.words {
				sent.body = strings.ReplaceAll(row.body, `"list_workspaces"`, `"`+e.tool+`"`)
			}
			rows++
			// A session of mcp-go's keeps state across requests: once a request
			// sends a notification, every later answer in it is an event stream.
			want := replayPost(t, e.theirs, open(e.theirs, row.deleted), sent)
			got := replayPost(t, e.ours, open(e.ours, row.deleted), sent)
			owner, left := mcpReplayLeft[path+" "+row.name]
			switch {
			case left && got == want:
				t.Errorf("%s %s now answers as mcp-go does: take it out of what %s owns", path, row.name, owner)
			case !left && got != want:
				t.Errorf("%s %s: %s\n  bex:    %d %s session=%t %q\n  mcp-go: %d %s session=%t %q", path, row.name, sent.body,
					got.status, got.contentType, got.session, got.body, want.status, want.contentType, want.session, want.body)
			}
		}
	}
	t.Logf("replayed %d rows", rows)
}
