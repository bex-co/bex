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
	"math"
	"net/http"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// How Devin's MCP server serves a request that passed its 2026-07-28
// entry's ladder (answerDevinModern), which /mcp/cloud-agents serves alike
// with no session (w37/m1155, read live on mcp.deepwiki.com, DeepWiki 4.0.2,
// on 2026-12-30; FastMCP 4.2.12 on the MCP Python SDK 2.3.0, served stateless
// on loopback, answered every row alike but its own tools, capabilities and
// subscriptions/listen). The entry (server/_streamable_http_modern.py
// handle_modern_request) hands it to the server's kernel
// (server/runner.py ServerRunner._on_request), which meets it in this
// order:
//
//   - on tools/call, prompts/get and resources/read, a requestState that is
//     not null: -32602 "Invalid or expired requestState" (request_state.py);
//   - on server/discover, a _meta the version-free model holds that nests
//     past pydanticDepthLimit: 200 -32603 "Internal server error", since
//     FastMCP writes the params out again before the kernel reads them
//     (low_level.py _run_discover_mw; w37/104);
//   - a method 2026-07-28 does not define, initialize, ping,
//     logging/setLevel and resources/subscribe among them: -32601 "Method
//     not found", the method as data;
//   - params the method's 2026-07-28 wire model does not hold
//     (devinModernParams): -32602 "Invalid request parameters", data "";
//   - a method Devin's server has no handler for, completion/complete and
//     subscriptions/listen: -32601;
//   - params the method's version-free model does not hold, as on the
//     handshake transport (a null progressToken among them): -32602;
//   - then the handler: server/discover answers Devin's discovery result,
//     the prompt and resource lists none, prompts/get and resources/read
//     FastMCP's refusal of what they do not have, and tools/list and
//     tools/call bex's tools (the go-sdk, as the handshake transport reads
//     them).
//
// Each answer is JSON in json.dumps' compact ASCII bytes (pyJSONDumps), with
// the status its error code maps to (devinModernStatus), unless a
// notification or 15 s comes before it, which commits an event stream
// (devinAnswerWriter). A result is the 2026-07-28 wire model's
// (devinModernResult), and no session id is read or issued.

// devinModernParams are the params of the 2026-07-28 wire models of the
// methods that version defines (mcp_types/_v2026_07_28, mcp_types/methods.py
// CLIENT_REQUESTS).
var devinModernParams = func() map[string]*pySchema {
	levels := pyLiteralOf("alert", "critical", "debug", "emergency", "error", "info", "notice", "warning")
	meta := pyReq("_meta", pyModelOf(
		pyReq(mcp.MetaKeyClientCapabilities, pyModelOf(
			pyOpt("elicitation", pyNullable(pyModelOf(pyOpt("form", pyJSONObjectOrNone), pyOpt("url", pyJSONObjectOrNone)))),
			pyOpt("experimental", pyNullable(pyDictOf(pyJSONObject))),
			pyOpt("extensions", pyNullable(pyDictOf(pyJSONObject))),
			pyOpt("roots", pyDictOrNone),
			pyOpt("sampling", pyNullable(pyModelOf(pyOpt("context", pyJSONObjectOrNone), pyOpt("tools", pyJSONObjectOrNone)))),
		)),
		pyOpt(mcp.MetaKeyClientInfo, pyNullable(pyModelOf(
			pyOpt("description", pyStrOrNone), pyOpt("icons", pyIcons), pyReq("name", pyStrSchema),
			pyOpt("title", pyStrOrNone), pyReq("version", pyStrSchema), pyOpt("websiteUrl", pyStrOrNone),
		))),
		pyOpt(mcp.MetaKeyLogLevel, pyNullable(levels)),
		pyReq(mcpMetaProtocolVersion, pyStrSchema),
		pyOpt("progressToken", pyNullable(pyUnionOf(pyStrSchema, pyIntSchema))),
	))
	paginated := pyModelOf(meta, pyOpt("cursor", pyStrOrNone))
	inputResponses := pyOpt("inputResponses", pyNullable(pyDictOf(devinModernInputResponse())))
	return map[string]*pySchema{
		"server/discover":          pyModelOf(meta),
		"tools/list":               paginated,
		"prompts/list":             paginated,
		"resources/list":           paginated,
		"resources/templates/list": paginated,
		"tools/call": pyModelOf(meta, pyOpt("arguments", pyDictOrNone), inputResponses, pyReq("name", pyStrSchema),
			pyOpt("requestState", pyStrOrNone)),
		"prompts/get": pyModelOf(meta, pyOpt("arguments", pyStrDictOrNone), inputResponses, pyReq("name", pyStrSchema),
			pyOpt("requestState", pyStrOrNone)),
		"resources/read": pyModelOf(meta, inputResponses, pyOpt("requestState", pyStrOrNone), pyReq("uri", pyStrSchema)),
		"completion/complete": pyModelOf(meta,
			pyReq("argument", pyModelOf(pyReq("name", pyStrSchema), pyReq("value", pyStrSchema))),
			pyOpt("context", pyNullable(pyModelOf(pyOpt("arguments", pyStrDictOrNone)))),
			pyReq("ref", pyUnionOf(
				pyModelOf(pyReq("name", pyStrSchema), pyOpt("title", pyStrOrNone), pyReq("type", pyLiteralOf("ref/prompt"))),
				pyModelOf(pyReq("type", pyLiteralOf("ref/resource")), pyReq("uri", pyStrSchema)),
			)),
		),
		"subscriptions/listen": pyModelOf(meta, pyReq("notifications", pyModelOf(
			pyOpt("promptsListChanged", pyNullable(pyBoolSchema)), pyOpt("resourceSubscriptions", pyNullable(pyListOf(pyStrSchema))),
			pyOpt("resourcesListChanged", pyNullable(pyBoolSchema)), pyOpt("toolsListChanged", pyNullable(pyBoolSchema)),
		))),
	}
}()

// devinModernInputResponse is what the 2026-07-28 wire model reads an input
// response as: a sampling result, a roots listing or an elicitation's
// answer, each content block naming its type, where the version-free model
// (devinInputResponse), which reads it next, lets a block go without one.
func devinModernInputResponse() *pySchema {
	annotations := pyOpt("annotations", pyNullable(pyModelOf(
		pyOpt("audience", pyNullable(pyListOf(pyLiteralOf("assistant", "user")))),
		pyOpt("lastModified", pyStrOrNone),
		pyOpt("priority", pyNullable(pyFloatBetween(-math.Inf(1), math.Inf(1)))),
	)))
	meta := pyOpt("_meta", pyResultMeta)
	content := func(kind string, fields ...pySchemaField) *pySchema {
		return pyModelOf(append([]pySchemaField{meta, annotations, pyReq("type", pyLiteralOf(kind))}, fields...)...)
	}
	text := content("text", pyReq("text", pyStrSchema))
	image := content("image", pyReq("data", pyStrSchema), pyReq("mimeType", pyStrSchema))
	audio := content("audio", pyReq("data", pyStrSchema), pyReq("mimeType", pyStrSchema))
	link := content("resource_link", pyOpt("description", pyStrOrNone), pyOpt("icons", pyIcons), pyOpt("mimeType", pyStrOrNone),
		pyReq("name", pyStrSchema), pyOpt("size", pyNullable(pyIntSchema)), pyOpt("title", pyStrOrNone), pyReq("uri", pyStrSchema))
	contents := func(field string) *pySchema {
		return pyModelOf(meta, pyOpt("mimeType", pyStrOrNone), pyReq(field, pyStrSchema), pyReq("uri", pyStrSchema))
	}
	embedded := content("resource", pyReq("resource", pyUnionOf(contents("text"), contents("blob"))))
	toolUse := pyModelOf(meta, pyReq("id", pyStrSchema), pyReq("input", pyDictOf(pyAnySchema)), pyReq("name", pyStrSchema),
		pyReq("type", pyLiteralOf("tool_use")))
	toolResult := pyModelOf(meta, pyReq("content", pyListOf(pyUnionOf(text, image, audio, link, embedded))),
		pyOpt("isError", pyNullable(pyBoolSchema)), pyOpt("structuredContent", pyAnySchema), pyReq("toolUseId", pyStrSchema),
		pyReq("type", pyLiteralOf("tool_result")))
	block := pyUnionOf(text, image, audio, toolUse, toolResult)
	return pyUnionOf(
		pyModelOf(meta, pyReq("content", pyUnionOf(block, pyListOf(block))), pyReq("model", pyStrSchema),
			pyReq("role", pyLiteralOf("assistant", "user")), pyOpt("stopReason", pyStrOrNone)),
		pyModelOf(pyReq("roots", pyListOf(pyModelOf(meta, pyOpt("name", pyStrOrNone), pyReq("uri", pyStrSchema))))),
		pyModelOf(pyReq("action", pyLiteralOf("accept", "cancel", "decline")),
			pyOpt("content", pyNullable(pyDictOf(pyNullable(pyUnionOf(pyListOf(pyStrSchema), pyStrSchema, pyIntSchema,
				pyFloatBetween(math.Inf(-1), math.Inf(1)), pyBoolSchema)))))),
	)
}

// devinStatefulMethods are the methods whose requestState Devin's server
// reads before anything else (request_state.py _MRTR_METHODS).
var devinStatefulMethods = []string{"tools/call", "prompts/get", "resources/read"}

// serveDevinModern serves a request that passed the 2026-07-28 entry's
// ladder as Devin's server does, with no session: it answers what that
// server answers itself, and otherwise returns the request as the go-sdk is
// to read it, in a version bex speaks, and how its answer is to be written.
func serveDevinModern(w http.ResponseWriter, r *http.Request, message *pyValue) (*http.Request, mcpServed, bool) {
	served, ok := answerDevinModernRequest(w, message)
	if !ok {
		return r, mcpServed{}, false
	}
	sdk := mcpGoSDKRequest(r.Context(), r, served.body)
	// The entry has read the routing headers, which the go-sdk reads as of
	// the 2026-07-28 protocol.
	sdk.Header.Set(mcpProtocolVersionHeader, mcpProtocolVersions[0])
	for name := range sdk.Header {
		if name == "Mcp-Method" || name == "Mcp-Name" || strings.HasPrefix(name, "Mcp-Param-") {
			sdk.Header.Del(name)
		}
	}
	return sdk, served, true
}

// answerDevinModernRequest answers the request as Devin's kernel does, in
// its order, unless the go-sdk is to answer it: a tools/list or a
// tools/call its models hold, read as readRequest reads it for the
// handshake transport.
func answerDevinModernRequest(w http.ResponseWriter, message *pyValue) (mcpServed, bool) {
	method := message.byKey["method"].text
	id := message.byKey["id"]
	params, _ := message.member("params")
	answer := func(result json.RawMessage, refusal *jsonrpc.Error) (mcpServed, bool) {
		writeDevinModernAnswer(w, id, method, result, refusal)
		return mcpServed{}, false
	}
	wire, defined := devinModernParams[method]
	switch {
	case slices.Contains(devinStatefulMethods, method) && devinStatefulRequest(params):
		return answer(nil, devinExpiredRequestState)
	case method == "server/discover" && devinPingModel.holds(params) && !params.byKey["_meta"].nestsWithin(pydanticDepthLimit):
		return answer(nil, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "Internal server error"})
	case !defined:
		return answer(nil, devinMethodNotFound(method))
	case !wire.holds(params):
		return answer(nil, devinInvalidParams)
	}
	switch method {
	case "server/discover":
		if !devinPingModel.holds(params) {
			return answer(nil, devinInvalidParams)
		}
		return answer(devinModernDiscovery, nil)
	case "tools/list", "tools/call":
		request := devinMessage{kind: devinRequest, value: message, message: devinMCPMessage(message)}
		read, refusal := request.readRequest()
		if refusal != nil {
			return answer(nil, refusal)
		}
		if !json.Valid(read.params) {
			// A NaN or an Infinity in an input that takes any JSON, which
			// json.loads reads and no number can stand in for (devinStandIns).
			writeMCPGoError(w, http.StatusBadRequest, nil, jsonrpc.CodeParseError, "request body is not valid json", nil)
			return mcpServed{}, false
		}
		within, whole := mcpGoSDKParams(read.params)
		if !whole {
			// Devin's server would hand the tool such arguments whole. They are
			// refused as it refuses params its models do not hold, unless the
			// endpoint does not serve the tool, which is all their answer says.
			if _, serves := mcpToolsets[ToolsetCloudAgents][params.byKey["name"].text]; serves {
				return answer(nil, devinInvalidParams)
			}
		}
		read.params = within
		served := request.message.served(read)
		served.devin, served.modernID = true, devinModernID(id)
		return served, true
	}
	own, handled := devinOwnMethods[method]
	if !handled || own.answer == nil {
		return answer(nil, devinMethodNotFound(method))
	}
	return answer(own.serve(method, params))
}

// devinModernDiscovery is Devin's server/discover result with bex's server
// info, in its order: the capabilities it advertises at initialize
// (devinServerCapabilities) with nothing that changes listed as changing,
// and its UI extension. /mcp/cloud-agents has no instructions to send.
var devinModernDiscovery = json.RawMessage(`{"_meta":` + devinModernServerInfo + `,"ttlMs":0,"cacheScope":"private",` +
	`"supportedVersions":["` + devinModernVersion + `"],"capabilities":{"logging":{},"prompts":{"listChanged":false},` +
	`"resources":{"subscribe":false,"listChanged":false},"tools":{"listChanged":false},"extensions":{"io.modelcontextprotocol/ui":{}}},` +
	`"resultType":"complete"}`)

// devinModernPing is the comment the entry's event stream carries after
// each 15 s with no event.
const devinModernPing = ": ping\r\n\r\n"

// devinModernServerInfo is the _meta Devin's server stamps a 2026-07-28
// result with (runner.py _stamp_server_info), bex's server info in it.
const devinModernServerInfo = `{"io.modelcontextprotocol/serverInfo":{"name":"` + mcpServerName + `","version":"` + mcpVersion + `"}}`

// writeDevinModernAnswer answers a request at the 2026-07-28 entry with
// result, or with refusal when it is set, as JSON (writeDevinModernError).
func writeDevinModernAnswer(w http.ResponseWriter, id *pyValue, method string, result json.RawMessage, refusal *jsonrpc.Error) {
	if refusal != nil {
		data := ""
		if refusal.Data != nil {
			data = string(pyJSONDumps(refusal.Data))
		}
		writeDevinModernError(w, id, refusal.Code, refusal.Message, data)
		return
	}
	answer := mcpObject([]mcpGoMember{{"jsonrpc", json.RawMessage(`"2.0"`)}, {"id", devinModernID(id)}, {"result", devinModernResult(method, result)}})
	writeDevinModernJSON(w, http.StatusOK, pyJSONDumps(answer))
}

// devinModernBytes is a message the go-sdk wrote for the request as Devin's
// 2026-07-28 entry writes it, and the HTTP status it is answered with as
// JSON: its answer with the request's id and its result as
// devinModernResult has it, or a progress notification's params in the
// order the entry builds them (_SingleExchangeDispatchContext.progress),
// each in json.dumps' bytes.
func (s mcpServed) devinModernBytes(message []byte) ([]byte, int) {
	members, ok := mcpObjectMembers(message)
	if !ok {
		return message, http.StatusOK
	}
	status := http.StatusOK
	progress := slices.ContainsFunc(members, func(m mcpGoMember) bool {
		return m.key == "method" && string(m.value) == `"notifications/progress"`
	})
	out := []mcpGoMember{{"jsonrpc", json.RawMessage(`"2.0"`)}}
	for _, member := range members {
		switch member.key {
		case "id":
			out = append(out, mcpGoMember{"id", s.modernID})
		case "result":
			out = append(out, mcpGoMember{"result", devinModernResult(s.method, member.value)})
		case "error":
			var failure jsonrpc.Error
			_ = json.Unmarshal(member.value, &failure)
			status = devinModernStatus(failure.Code)
			out = append(out, member)
		case "method":
			out = append(out, member)
		case "params":
			if progress {
				member.value = devinModernProgress(member.value)
			}
			out = append(out, member)
		}
	}
	return pyJSONDumps(mcpObject(out)), status
}

// devinModernProgress is a progress notification's params as the entry
// builds them: progressToken, progress, then total and message when there
// are some, each number a Python float.
func devinModernProgress(params json.RawMessage) json.RawMessage {
	var p struct {
		ProgressToken json.RawMessage `json:"progressToken"`
		Progress      float64         `json:"progress"`
		Total         *float64        `json:"total"`
		Message       *string         `json:"message"`
	}
	if json.Unmarshal(params, &p) != nil {
		return params
	}
	out := []mcpGoMember{{"progressToken", p.ProgressToken}, {"progress", json.RawMessage(pyFloatRepr(p.Progress))}}
	if p.Total != nil {
		out = append(out, mcpGoMember{"total", json.RawMessage(pyFloatRepr(*p.Total))})
	}
	if p.Message != nil {
		message, _ := json.Marshal(*p.Message)
		out = append(out, mcpGoMember{"message", message})
	}
	return mcpObject(out)
}

// devinModernResult is a result as Devin's 2026-07-28 entry writes it
// (runner.py ServerRunner._serialize): with Devin's cache hints on a list,
// ttlMs 0 and cacheScope "private", in place of the go-sdk's; through the
// method's 2026-07-28 wire model, which keeps its fields alone, without
// nulls, in their sorted order, and its nested models alike
// (devinWireResults); resultType "complete" and, on tools/call, isError as
// FastMCP always sets it; then _meta stamped with the server info, last
// when the result had none.
func devinModernResult(method string, result json.RawMessage) json.RawMessage {
	members, ok := mcpObjectMembers(result)
	model, known := devinWireResults[method]
	if !ok || !known {
		return result
	}
	if model.cacheable {
		members = slices.DeleteFunc(members, func(m mcpGoMember) bool { return m.key == "ttlMs" || m.key == "cacheScope" })
		members = append(members, mcpGoMember{"ttlMs", json.RawMessage(`0`)}, mcpGoMember{"cacheScope", json.RawMessage(`"private"`)})
	}
	has := func(key string) bool {
		return slices.ContainsFunc(members, func(m mcpGoMember) bool { return m.key == key })
	}
	if method == "tools/call" && !has("isError") {
		members = append(members, mcpGoMember{"isError", json.RawMessage(`false`)})
	}
	if !has("resultType") {
		members = append(members, mcpGoMember{"resultType", json.RawMessage(`"complete"`)})
	}
	members = model.wire.keep(members)
	for i, member := range members {
		if member.key == "_meta" {
			members[i].value = withDevinServerInfo(member.value)
			return mcpObject(members)
		}
	}
	return mcpObject(append(members, mcpGoMember{"_meta", json.RawMessage(devinModernServerInfo)}))
}

// withDevinServerInfo is a result's _meta with the server info added last,
// unless it names some already.
func withDevinServerInfo(meta json.RawMessage) json.RawMessage {
	members, ok := mcpObjectMembers(meta)
	if !ok {
		return meta // a _meta that is no object is the handler's to own
	}
	for _, member := range members {
		if member.key == devinServerInfoKey && !mcpJSONNull(member.value) {
			return meta
		}
	}
	members = slices.DeleteFunc(members, func(m mcpGoMember) bool { return m.key == devinServerInfoKey })
	info, _ := mcpObjectMembers(json.RawMessage(devinModernServerInfo))
	return mcpObject(append(members, info...))
}

const devinServerInfoKey = "io.modelcontextprotocol/serverInfo"

// devinWireModel is a 2026-07-28 wire model of what Devin's server answers:
// the fields it keeps, and the models a field holds, a list's items or one
// of a union picked by its type member.
type devinWireModel struct {
	fields []string
	nested map[string]*devinWireModel
	list   bool                       // the model is a list of items
	byType map[string]*devinWireModel // the model is a union picked by type
}

// write is raw as pydantic writes the model it validated (model_dump with
// by_alias and exclude_none): its fields alone, each one null left out, in
// the order the generated model declares them, which is their sorted order,
// and each nested model alike. Any other value is written as it is.
func (m *devinWireModel) write(raw json.RawMessage) json.RawMessage {
	switch {
	case m.list:
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return raw
		}
		out := []byte{'['}
		for i, item := range items {
			if i > 0 {
				out = append(out, ',')
			}
			out = append(out, m.nested[""].write(item)...)
		}
		return append(out, ']')
	case m.byType != nil:
		var kind struct{ Type string }
		_ = json.Unmarshal(raw, &kind)
		if model, ok := m.byType[kind.Type]; ok {
			return model.write(raw)
		}
		return raw
	}
	members, ok := mcpObjectMembers(raw)
	if !ok {
		return raw
	}
	return mcpObject(m.keep(members))
}

// keep is an object's members as write writes them.
func (m *devinWireModel) keep(members []mcpGoMember) []mcpGoMember {
	kept := members[:0]
	for _, member := range members {
		if !slices.Contains(m.fields, member.key) || mcpJSONNull(member.value) {
			continue
		}
		if nested := m.nested[member.key]; nested != nil {
			member.value = nested.write(member.value)
		}
		kept = append(kept, member)
	}
	slices.SortStableFunc(kept, func(a, b mcpGoMember) int { return strings.Compare(a.key, b.key) })
	return kept
}

// devinWireList is a list of model's items.
func devinWireList(model *devinWireModel) *devinWireModel {
	return &devinWireModel{list: true, nested: map[string]*devinWireModel{"": model}}
}

// devinWireResult is a result's wire model, and whether it carries cache
// hints.
type devinWireResult struct {
	wire      *devinWireModel
	cacheable bool
}

// devinWireResults are the 2026-07-28 wire models of the results bex
// answers there (mcp_types/_v2026_07_28 ListToolsResult, CallToolResult and
// the list results), with the models their fields hold.
var devinWireResults = func() map[string]devinWireResult {
	annotations := &devinWireModel{fields: []string{"audience", "lastModified", "priority"}}
	content := func(fields ...string) *devinWireModel {
		return &devinWireModel{fields: append([]string{"_meta", "annotations", "type"}, fields...), nested: map[string]*devinWireModel{"annotations": annotations, "icons": devinWireIcons}}
	}
	contents := &devinWireModel{fields: []string{"_meta", "blob", "mimeType", "text", "uri"}}
	embedded := content("resource")
	embedded.nested["resource"] = contents
	block := devinWireList(&devinWireModel{byType: map[string]*devinWireModel{
		"text":          content("text"),
		"image":         content("data", "mimeType"),
		"audio":         content("data", "mimeType"),
		"resource_link": content("description", "icons", "mimeType", "name", "size", "title", "uri"),
		"resource":      embedded,
	}})
	list := func(items string, of *devinWireModel) devinWireResult {
		model := &devinWireModel{fields: []string{"_meta", "cacheScope", items, "nextCursor", "resultType", "ttlMs"}}
		if of != nil {
			model.nested = map[string]*devinWireModel{items: devinWireList(of)}
		}
		return devinWireResult{wire: model, cacheable: true}
	}
	return map[string]devinWireResult{
		"tools/list":               list("tools", devinWireTool),
		"prompts/list":             list("prompts", nil),
		"resources/list":           list("resources", nil),
		"resources/templates/list": list("resourceTemplates", nil),
		"tools/call": {wire: &devinWireModel{
			fields: []string{"_meta", "content", "isError", "resultType", "structuredContent"},
			nested: map[string]*devinWireModel{"content": block},
		}},
	}
}()

var (
	devinWireIcons = devinWireList(&devinWireModel{fields: []string{"mimeType", "sizes", "src", "theme"}})
	devinWireTool  = &devinWireModel{
		fields: []string{"_meta", "annotations", "description", "icons", "inputSchema", "name", "outputSchema", "title"},
		nested: map[string]*devinWireModel{
			"annotations": {fields: []string{"destructiveHint", "idempotentHint", "openWorldHint", "readOnlyHint", "title"}},
			"icons":       devinWireIcons,
		},
	}
)

// devinModernTool is one tool of a tools/list answer, as bex encodes it
// (mcpEncodedListing), in the bytes Devin's 2026-07-28 entry writes it.
func devinModernTool(tool json.RawMessage) json.RawMessage {
	return pyJSONDumps(devinWireTool.write(tool))
}

// pyJSONDumps is the JSON b, as Go's encoders write it, in the bytes
// Python's json.dumps writes the value it holds with the 2026-07-28 entry's
// separators: compact, as b is, and each string in pyJSONQuote's ASCII.
// Its numbers are b's.
func pyJSONDumps(b []byte) []byte {
	out := make([]byte, 0, len(b)+len(b)/16)
	for i := 0; i < len(b); {
		if b[i] != '"' {
			out = append(out, b[i])
			i++
			continue
		}
		end, plain := i+1, true
		for ; end < len(b) && b[end] != '"'; end++ {
			switch c := b[end]; {
			case c == '\\':
				plain = false
				end++
			case c < ' ' || c > '~':
				plain = false
			}
		}
		quoted := b[i:min(end+1, len(b))]
		var s string
		if plain || json.Unmarshal(quoted, &s) != nil {
			out = append(out, quoted...)
		} else {
			out = append(out, pyJSONQuote(s)...)
		}
		i = end + 1
	}
	return out
}
