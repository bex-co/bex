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
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// How mark3labs/mcp-go v1.4.0's dispatcher reads a request for a method bex
// serves, for Render's server (w37/m1153). HandleMessage unmarshals the whole
// message into the method's request type with encoding/json
// (server/request_handler.go), and refuses one it cannot hold with -32600
// "unparsable <method> request: <encoding/json's error>" (server/server.go
// UnparsableMessageError). The go-sdk reads the same message case-sensitively,
// refuses other values and answers in other words, so bex reads each served
// request as mcp-go does and hands the go-sdk the request mcp-go read.
//
// Render builds its server with Go 1.27, whose encoding/json runs on json/v2
// with v1's semantics (encoding/json/v2_inject.go), and bex-api builds with
// Go 1.26, whose words differ. So the reading is written out here, in Go
// 1.27's words, from mcp-go's types (mcp/types.go, mcp/tools.go, mcp/mrtr.go):
//
//   - a member matches a field by its exact name, else by strings.EqualFold;
//     a member that matches none is skipped, and a later one that matches the
//     same field reads into it again;
//   - a value of the wrong kind is refused, and so is a number past a
//     float64's range anywhere in a value read into an any (w37/097). The
//     first refusal in the message is the one reported, but for a tools/call's
//     arguments, which are read after the rest of its params; null is never
//     refused;
//   - a refusal names the request type and the path of names as the message
//     spells them, "json: cannot unmarshal array into Go struct field
//     ListToolsRequest.params of type mcp.PaginatedParams", and a refusal at
//     the top of a value an UnmarshalJSON method reads names no field:
//     "... into Go value of type mcp.params". One below the top of a map such
//     a method reads names no type: "... into Go struct field .x of type
//     float64".

// mcpGoKind is what a Go type of mcp-go's accepts from JSON.
type mcpGoKind int

const (
	mcpGoRaw    mcpGoKind = iota // json.RawMessage, a type whose UnmarshalJSON keeps any value
	mcpGoString                  // string and the string types (mcp.Cursor, mcp.IconTheme)
	mcpGoBool
	mcpGoInt64
	mcpGoStruct
	mcpGoMap    // map[string]any
	mcpGoRawMap // a map of values mcpGoRaw accepts
	mcpGoSlice  // elem's
	// mcpGoMeta is *mcp.Meta, whose UnmarshalJSON reads the value into a
	// map[string]any.
	mcpGoMeta
	// mcpGoParams is mcp.CallToolParams, whose UnmarshalJSON reads the value
	// into its own struct type, named params, and then its arguments into an
	// any.
	mcpGoParams
)

// mcpGoShape is a Go type of mcp-go's request types.
type mcpGoShape struct {
	kind   mcpGoKind
	name   string // as an error names the type
	fields []mcpGoField
	elem   *mcpGoShape // a slice's, or mcpGoParams' struct
	// pointer: null sets it nil, where null leaves a struct as it was.
	pointer bool
}

type mcpGoField struct {
	name  string
	shape *mcpGoShape
}

func mcpGoStructOf(name string, fields ...mcpGoField) *mcpGoShape {
	return &mcpGoShape{kind: mcpGoStruct, name: name, fields: fields}
}

func mcpGoPointer(s *mcpGoShape) *mcpGoShape {
	p := *s
	p.pointer = true
	return &p
}

func mcpGoF(name string, shape *mcpGoShape) mcpGoField { return mcpGoField{name, shape} }

var (
	mcpGoStringShape = &mcpGoShape{kind: mcpGoString, name: "string"}
	mcpGoRawShape    = &mcpGoShape{kind: mcpGoRaw}
	mcpGoFloatShape  = &mcpGoShape{name: "float64"} // what a number in an any is read into
	mcpGoMapShape    = &mcpGoShape{kind: mcpGoMap, name: "map[string]interface {}", pointer: true}
	mcpGoMetaShape   = &mcpGoShape{kind: mcpGoMeta, name: "map[string]interface {}", pointer: true}
	mcpGoEmpty       = mcpGoPointer(mcpGoStructOf("struct {}"))
)

// mcpGoEmptyIn is a pointer to an anonymous struct with one *struct{} field,
// as reflect names it.
func mcpGoEmptyIn(goName, name string) *mcpGoShape {
	return mcpGoPointer(mcpGoStructOf(`struct { `+goName+` *struct {} "json:\"`+name+`,omitempty\"" }`, mcpGoF(name, mcpGoEmpty)))
}

// mcpGoRequests are the request types HandleMessage reads each served method
// into, with the fields encoding/json finds in them.
var mcpGoRequests = func() map[string]*mcpGoShape {
	meta := mcpGoF("_meta", mcpGoMetaShape)
	capabilities := mcpGoStructOf("mcp.ClientCapabilities",
		mcpGoF("extensions", mcpGoMapShape),
		mcpGoF("experimental", mcpGoMapShape),
		mcpGoF("roots", mcpGoPointer(mcpGoStructOf(`struct { ListChanged bool "json:\"listChanged,omitempty\"" }`,
			mcpGoF("listChanged", &mcpGoShape{kind: mcpGoBool, name: "bool"})))),
		mcpGoF("sampling", mcpGoPointer(mcpGoStructOf("mcp.SamplingCapability", mcpGoF("context", mcpGoEmpty), mcpGoF("tools", mcpGoEmpty)))),
		mcpGoF("elicitation", mcpGoPointer(mcpGoStructOf("mcp.ElicitationCapability", mcpGoF("form", mcpGoEmpty), mcpGoF("url", mcpGoEmpty)))),
		mcpGoF("tasks", mcpGoPointer(mcpGoStructOf("mcp.TasksCapability",
			mcpGoF("list", mcpGoEmpty), mcpGoF("cancel", mcpGoEmpty),
			mcpGoF("requests", mcpGoPointer(mcpGoStructOf("mcp.TaskRequestsCapability",
				mcpGoF("tools", mcpGoEmptyIn("Call", "call")),
				mcpGoF("sampling", mcpGoEmptyIn("CreateMessage", "createMessage")),
				mcpGoF("elicitation", mcpGoEmptyIn("Create", "create")))))))),
	)
	icon := mcpGoStructOf("mcp.Icon",
		mcpGoF("src", mcpGoStringShape),
		mcpGoF("mimeType", mcpGoStringShape),
		mcpGoF("sizes", &mcpGoShape{kind: mcpGoSlice, name: "[]string", elem: mcpGoStringShape, pointer: true}),
		mcpGoF("theme", &mcpGoShape{kind: mcpGoString, name: "mcp.IconTheme"}),
	)
	implementation := mcpGoStructOf("mcp.Implementation",
		mcpGoF("name", mcpGoStringShape), mcpGoF("version", mcpGoStringShape), mcpGoF("title", mcpGoStringShape),
		mcpGoF("description", mcpGoStringShape), mcpGoF("websiteUrl", mcpGoStringShape),
		mcpGoF("icons", &mcpGoShape{kind: mcpGoSlice, name: "[]mcp.Icon", elem: icon, pointer: true}),
	)
	call := &mcpGoShape{kind: mcpGoParams, name: "mcp.params", elem: mcpGoStructOf("params",
		mcpGoF("name", mcpGoStringShape),
		mcpGoF("arguments", mcpGoRawShape),
		meta,
		mcpGoF("task", mcpGoPointer(mcpGoStructOf("mcp.TaskParams", mcpGoF("ttl", &mcpGoShape{kind: mcpGoInt64, name: "int64", pointer: true})))),
		mcpGoF("inputResponses", &mcpGoShape{kind: mcpGoRawMap, name: "mcp.InputResponses", pointer: true}),
		mcpGoF("requestState", mcpGoStringShape),
	)}
	method := mcpGoF("method", mcpGoStringShape)
	return map[string]*mcpGoShape{
		"initialize": mcpGoStructOf("InitializeRequest", method, mcpGoF("params", mcpGoStructOf("mcp.InitializeParams",
			mcpGoF("protocolVersion", mcpGoStringShape), mcpGoF("capabilities", capabilities), mcpGoF("clientInfo", implementation)))),
		"ping":       mcpGoStructOf("PingRequest", method, mcpGoF("params", mcpGoStructOf("mcp.RequestParams", meta))),
		"tools/list": mcpGoStructOf("ListToolsRequest", method, mcpGoF("params", mcpGoStructOf("mcp.PaginatedParams", mcpGoF("cursor", &mcpGoShape{kind: mcpGoString, name: "mcp.Cursor"}), meta))),
		"tools/call": mcpGoStructOf("CallToolRequest", method, mcpGoF("params", call)),
	}
}()

// mcpGoMember is one member of a JSON object, as the message spells it.
type mcpGoMember struct {
	key   string
	value json.RawMessage
}

// mcpObjectMembers are an object's members in their order, duplicates
// included; ok is false for any other value. raw is valid JSON.
func mcpObjectMembers(raw json.RawMessage) (members []mcpGoMember, ok bool) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, false
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, false
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, false
		}
		members = append(members, mcpGoMember{token.(string), value})
	}
	return members, true
}

// field is the field a member named key reads into: its exact name first,
// then a name equal under case folding (Go 1.27's MatchCaseSensitiveDelimiter,
// which keeps v1's strings.EqualFold).
func (s *mcpGoShape) field(key string) *mcpGoField {
	for i := range s.fields {
		if s.fields[i].name == key {
			return &s.fields[i]
		}
	}
	for i := range s.fields {
		if strings.EqualFold(s.fields[i].name, key) {
			return &s.fields[i]
		}
	}
	return nil
}

// mcpGoFault is a refusal in encoding/json's words.
type mcpGoFault struct {
	value string   // the JSON value's kind, with its text for a number a numeric type cannot hold
	root  string   // the type Unmarshal was given
	path  []string // the names and indexes from root to the value, as the message spells them
	shape *mcpGoShape
}

// Error is Go 1.27's UnmarshalTypeError.Error for the fault.
func (f *mcpGoFault) Error() string {
	tokens := make([]string, len(f.path))
	for i, token := range f.path {
		tokens[i] = mcpJSONPointerEscaper.Replace(token)
	}
	field := strings.Join(tokens, ".")
	if len(f.path) == 0 || f.root == "" && field == "" {
		return "json: cannot unmarshal " + f.value + " into Go value of type " + f.shape.name
	}
	into := "Go struct field "
	if last := field[strings.LastIndexByte(field, '.')+1:]; last != "" && strings.TrimRight(last, "0123456789") == "" {
		into = "" // what looks like an index into an array
	}
	return "json: cannot unmarshal " + f.value + " into " + into + f.root + "." + field + " of type " + f.shape.name
}

// mcpJSONPointerEscaper escapes a token of the JSON pointer Go 1.27 writes a
// field's path from.
var mcpJSONPointerEscaper = strings.NewReplacer("~", "~0", "/", "~1")

// mcpJSONKind is how encoding/json names a JSON value's kind.
func mcpJSONKind(raw json.RawMessage) string {
	switch raw[0] {
	case '"':
		return "string"
	case 't', 'f':
		return "bool"
	case '[':
		return "array"
	case '{':
		return "object"
	case 'n':
		return "null"
	}
	return "number"
}

// mcpGoReader reads one value into a shape, as encoding/json's Unmarshal
// given root does.
type mcpGoReader struct {
	root string
}

// check reports the first value in raw that shape cannot hold.
func (rd mcpGoReader) check(shape *mcpGoShape, raw json.RawMessage, path []string) *mcpGoFault {
	raw = bytes.TrimSpace(raw)
	kind := mcpJSONKind(raw)
	if kind == "null" {
		return nil
	}
	refuse := func(value string) *mcpGoFault {
		return &mcpGoFault{value: value, root: rd.root, path: path, shape: shape}
	}
	switch shape.kind {
	case mcpGoRaw:
		return nil
	case mcpGoString:
		if kind != "string" {
			return refuse(kind)
		}
	case mcpGoBool:
		if kind != "bool" {
			return refuse(kind)
		}
	case mcpGoInt64:
		if kind != "number" {
			return refuse(kind)
		}
		if _, err := strconv.ParseInt(string(raw), 10, 64); err != nil {
			return refuse("number " + string(raw))
		}
	case mcpGoMap, mcpGoRawMap:
		if kind != "object" {
			return refuse(kind)
		}
		if shape.kind == mcpGoMap {
			return rd.checkAny(raw, path)
		}
	case mcpGoMeta:
		// Meta.UnmarshalJSON's own Unmarshal refuses it, from its top.
		if kind != "object" {
			return &mcpGoFault{value: kind, shape: shape}
		}
		return mcpGoReader{}.checkAny(raw, nil)
	case mcpGoSlice:
		if kind != "array" {
			return refuse(kind)
		}
		var items []json.RawMessage
		_ = json.Unmarshal(raw, &items)
		for i, item := range items {
			if fault := rd.check(shape.elem, item, append(path[:len(path):len(path)], strconv.Itoa(i))); fault != nil {
				return fault
			}
		}
	case mcpGoParams:
		// CallToolParams.UnmarshalJSON reads the value with an Unmarshal of its
		// own, whose refusals name its struct and the path from it, and then
		// the last of its arguments with another.
		if fault := (mcpGoReader{root: shape.elem.name}).checkStruct(shape.elem, raw, nil, &mcpGoShape{kind: mcpGoStruct, name: shape.name}); fault != nil {
			return fault
		}
		if arguments := mcpGoMerge(shape.elem, []json.RawMessage{raw}).fields["arguments"]; arguments.set() {
			return mcpGoReader{}.checkAny(arguments.raw, nil)
		}
	case mcpGoStruct:
		return rd.checkStruct(shape, raw, path, shape)
	}
	return nil
}

// checkAny reports the first number in raw, a value read into an any, that no
// float64 holds.
func (rd mcpGoReader) checkAny(raw json.RawMessage, path []string) *mcpGoFault {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return rd.checkNextAny(decoder, path)
}

// checkNextAny is checkAny for the decoder's next value, in one pass over
// it: raw is valid JSON, so encoding/json has bounded how deep it nests.
func (rd mcpGoReader) checkNextAny(decoder *json.Decoder, path []string) *mcpGoFault {
	token, _ := decoder.Token()
	switch token := token.(type) {
	case json.Number:
		if _, err := token.Float64(); err != nil {
			return &mcpGoFault{value: "number " + token.String(), root: rd.root, path: path, shape: mcpGoFloatShape}
		}
	case json.Delim: // { or [, whose end the last Token reads
		for i := 0; decoder.More(); i++ {
			name := strconv.Itoa(i)
			if token == '{' {
				key, _ := decoder.Token()
				name, _ = key.(string)
			}
			if fault := rd.checkNextAny(decoder, append(path, name)); fault != nil {
				return fault
			}
		}
		_, _ = decoder.Token()
	}
	return nil
}

// checkStruct checks an object's members against shape's fields, in the
// members' order; named is the type a value that is no object is refused as.
func (rd mcpGoReader) checkStruct(shape *mcpGoShape, raw json.RawMessage, path []string, named *mcpGoShape) *mcpGoFault {
	members, ok := mcpObjectMembers(raw)
	if !ok {
		return &mcpGoFault{value: mcpJSONKind(raw), root: rd.root, path: path, shape: named}
	}
	for _, member := range members {
		if f := shape.field(member.key); f != nil {
			if fault := rd.check(f.shape, member.value, append(path[:len(path):len(path)], member.key)); fault != nil {
				return fault
			}
		}
	}
	return nil
}

// mcpGoReadsNotification reports whether mcp-go reads a notification's params
// (mcp/types.go NotificationParams.UnmarshalJSON): none, or an object whose
// members an any holds. A requestId may also be a number past a float64's
// range, when RequestId reads it.
func mcpGoReadsNotification(params json.RawMessage) bool {
	if mcpJSONNull(params) {
		return true
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(params, &fields) != nil {
		return false
	}
	for name, value := range fields {
		if name == "requestId" && mcpJSONKind(value) == "number" {
			if _, ok := mcpGoNumberID(json.Number(value)); ok {
				continue
			}
		}
		if (mcpGoReader{}).checkAny(value, nil) != nil {
			return false
		}
	}
	return true
}

// mcpGoRead is a served request as mcp-go reads it.
type mcpGoRead struct {
	// fault is encoding/json's refusal, "" when mcp-go reads the request, or
	// bex's own of a call it cannot hand the go-sdk whole (mcpGoSDKParams).
	fault string
	// canonical reports a message the go-sdk reads as mcp-go does: jsonrpc,
	// id, method and params each once and under its own name, with no other
	// member, as the go-sdk refuses some that mcp-go skips (an error that is
	// no JSON-RPC error, w37/102), and params only with the members the go-sdk
	// is to read (mcpGoSDKFields), each once and under its own name, down to a
	// capability's, and nothing nested past mcpGoSDKMaxDepth. Otherwise the
	// go-sdk is to read params instead: what mcp-go read, under the fields' own
	// names.
	canonical bool
	params    json.RawMessage
	// progress reports a tools/call whose _meta carries a progressToken.
	progress bool
}

// mcpGoSDKFields are the params members bex hands the go-sdk, of those
// mcp-go reads. The rest it checks and drops, as no tool of bex's reads them:
// a tools/call's task, inputResponses and requestState, which the go-sdk
// reads with types of its own.
var mcpGoSDKFields = map[string][]string{
	"initialize": {"protocolVersion", "capabilities", "clientInfo"},
	"ping":       {"_meta"},
	"tools/list": {"cursor", "_meta"},
	"tools/call": {"name", "arguments", "_meta"},
}

// mcpGoSDKMaxDepth is how deep the go-sdk lets a message nest objects and
// arrays, itself the first (its internal/json defaultMaxDepth, which no option
// changes). It refuses a deeper one with a plain-text 400, where mcp-go reads
// up to encoding/json's own 10,000 (w37/103), and Devin's 2026-07-28 entry up
// to pyJSONDepthLimit (w37/104).
const mcpGoSDKMaxDepth = 1000

// mcpGoSDKParams are a request's params as bex hands them to the go-sdk, with
// null in place of each value nested past mcpGoSDKMaxDepth: no tool reads one
// that deep, but in an input that takes any JSON object (mcpJSONInputs), which
// null would change. It reports false for a call of a tool with such an input,
// none of them Render's, whose arguments nest past the bound: bex refuses it.
func mcpGoSDKParams(params json.RawMessage) (json.RawMessage, bool) {
	// params are the message's second level, and a call's arguments its third.
	within, past := mcpWithinDepth(params, mcpGoSDKMaxDepth-1)
	if !past {
		return params, true
	}
	var call struct {
		Name      string
		Arguments json.RawMessage
	}
	_ = json.Unmarshal(params, &call)
	_, cut := mcpWithinDepth(call.Arguments, mcpGoSDKMaxDepth-2)
	return within, !cut || mcpJSONInputs[call.Name] == nil
}

// mcpWithinDepth is raw, a JSON value, with null in place of each object and
// array nested more than depth deep in it, and whether it held one.
func mcpWithinDepth(raw json.RawMessage, depth int) (json.RawMessage, bool) {
	var within []byte
	open, next, inString := 0, 0, false // raw[next:] is still to be copied
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case inString && c == '\\':
			i++ // what it escapes
		case c == '"':
			inString = !inString
		case inString:
		case c == '{' || c == '[':
			if open++; open == depth+1 {
				within = append(append(within, raw[next:i]...), "null"...)
			}
		case c == '}' || c == ']':
			if open--; open == depth {
				next = i + 1
			}
		}
	}
	if within == nil {
		return raw, false
	}
	return append(within, raw[next:]...), true
}

// mcpGoEnvelope is the message's members HandleMessage reads, jsonrpc and id
// into a struct of its own, the same way.
var mcpGoEnvelope = mcpGoStructOf("", mcpGoF("jsonrpc", mcpGoRawShape), mcpGoF("id", mcpGoRawShape), mcpGoF("method", mcpGoRawShape), mcpGoF("params", mcpGoRawShape))

// readMCPGo reads message, a request for one of mcpRequestMethods, as mcp-go's
// dispatcher does.
func readMCPGo(method string, message json.RawMessage) mcpGoRead {
	shape := mcpGoRequests[method]
	if fault := (mcpGoReader{root: shape.name}).check(shape, message, nil); fault != nil {
		return mcpGoRead{fault: fault.Error()}
	}
	read := mcpGoRead{canonical: true}
	members, _ := mcpObjectMembers(message)
	var params []json.RawMessage // the value of each member params reads, in order
	seen := map[string]bool{}
	for _, member := range members {
		f := mcpGoEnvelope.field(member.key)
		if f == nil {
			read.canonical = false
			continue
		}
		read.canonical = read.canonical && f.name == member.key && !seen[f.name]
		seen[f.name] = true
		if f.name == "params" {
			params = append(params, member.value)
		}
	}
	paramsShape := shape.field("params").shape
	if paramsShape.kind == mcpGoParams {
		// CallToolParams.UnmarshalJSON reads each value anew.
		params = params[max(len(params)-1, 0):]
		paramsShape = paramsShape.elem
	}
	if len(params) == 1 {
		sent, _ := mcpObjectMembers(params[0])
		for _, member := range sent {
			read.canonical = read.canonical && slices.Contains(mcpGoSDKFields[method], member.key)
		}
	}
	value := mcpGoMerge(paramsShape, params)
	read.canonical = read.canonical && value.canonical
	for name := range value.fields {
		if !slices.Contains(mcpGoSDKFields[method], name) {
			delete(value.fields, name)
		}
	}
	switch method {
	case "initialize":
		// mcp-go assumes 2025-03-26 for no version (mcp/version.go
		// NegotiateLegacyVersion), where the go-sdk answers its latest, or
		// refuses missing params.
		var version string
		if v := value.fields["protocolVersion"]; v.set() {
			_ = json.Unmarshal(v.raw, &version)
		}
		if version == "" {
			if value.fields == nil {
				value.fields = map[string]*mcpGoValue{}
			}
			value.fields["protocolVersion"] = &mcpGoValue{raw: json.RawMessage(`"` + mcpGoAssumedProtocolVersion + `"`)}
			read.canonical = false
		}
	case "tools/call":
		// mcp-go answers missing params as a call of no tool, where the
		// go-sdk refuses them.
		read.canonical = read.canonical && value.set()
		if meta := value.fields["_meta"]; meta.set() {
			// Meta.UnmarshalJSON reads the token from a map, by its exact name.
			sent, _ := mcpObjectMembers(meta.raw)
			for _, member := range sent {
				if member.key == "progressToken" {
					read.progress = !mcpJSONNull(member.value)
				}
			}
		}
	}
	read.params = value.encode(paramsShape)
	if _, past := mcpWithinDepth(message, mcpGoSDKMaxDepth); past {
		params, whole := mcpGoSDKParams(read.params)
		if !whole {
			return mcpGoRead{fault: "json: exceeded maximum nesting depth of " + strconv.Itoa(mcpGoSDKMaxDepth)}
		}
		read.canonical, read.params = false, params
	}
	return read
}

// mcpGoAssumedProtocolVersion is the version mcp-go answers an initialize
// that names none with.
const mcpGoAssumedProtocolVersion = "2025-03-26"

// mcpGoValue is a value as encoding/json leaves it after reading every
// member that matched it, in order.
type mcpGoValue struct {
	raw       json.RawMessage        // a value of any kind but a struct; nil when unset or set nil
	fields    map[string]*mcpGoValue // a struct's, by field name
	canonical bool                   // each member read was named as its field and read once
}

// mcpGoMerge is what encoding/json leaves in a value of shape after reading
// raws into it in turn. A struct reads each into the same value, a pointer to
// one set nil by a null, and any other value takes the last: a map too, where
// encoding/json adds the members of each, as no tool of bex's reads a
// capability map.
func mcpGoMerge(shape *mcpGoShape, raws []json.RawMessage) *mcpGoValue {
	value := &mcpGoValue{canonical: len(raws) <= 1}
	for _, raw := range raws {
		raw = bytes.TrimSpace(raw)
		null := mcpJSONNull(raw)
		switch {
		case shape.kind != mcpGoStruct:
			if null && (shape.pointer || shape.kind == mcpGoRaw) {
				value.raw = nil
				if shape.kind == mcpGoRaw {
					value.raw = raw
				}
			} else if !null {
				value.raw = raw
			}
		case null:
			if shape.pointer {
				value.fields = nil
			}
		default:
			if value.fields == nil {
				value.fields = map[string]*mcpGoValue{}
			}
			members, _ := mcpObjectMembers(raw)
			byField := map[string][]json.RawMessage{}
			for _, member := range members {
				if f := shape.field(member.key); f != nil {
					if f.name != member.key || len(byField[f.name]) > 0 {
						value.canonical = false
					}
					byField[f.name] = append(byField[f.name], member.value)
				}
			}
			for _, f := range shape.fields {
				if len(byField[f.name]) == 0 {
					continue
				}
				prior := value.fields[f.name]
				var merged *mcpGoValue
				if prior != nil && f.shape.kind == mcpGoStruct {
					merged = mcpGoMerge(f.shape, append([]json.RawMessage{prior.encode(f.shape)}, byField[f.name]...))
				} else {
					merged = mcpGoMerge(f.shape, byField[f.name])
				}
				if !merged.canonical {
					value.canonical = false
				}
				value.fields[f.name] = merged
			}
		}
	}
	return value
}

// set reports a value something set and nothing set nil again.
func (v *mcpGoValue) set() bool { return v != nil && (v.raw != nil || v.fields != nil) }

// encode writes the value as JSON, a struct with its fields under their own
// names in the type's order.
func (v *mcpGoValue) encode(shape *mcpGoShape) json.RawMessage {
	if shape.kind != mcpGoStruct {
		return v.raw
	}
	var members []mcpGoMember
	for _, f := range shape.fields {
		if field := v.fields[f.name]; field.set() {
			members = append(members, mcpGoMember{f.name, field.encode(f.shape)})
		}
	}
	return mcpObject(members)
}

// mcpObject writes members as a JSON object, in their order.
func mcpObject(members []mcpGoMember) json.RawMessage {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, member := range members {
		if i > 0 {
			out.WriteByte(',')
		}
		key, _ := json.Marshal(member.key)
		out.Write(key)
		out.WriteByte(':')
		out.Write(member.value)
	}
	out.WriteByte('}')
	return out.Bytes()
}
