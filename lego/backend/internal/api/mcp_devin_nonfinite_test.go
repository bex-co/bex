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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// devinNonFinite are the numbers Devin's MCP server reads as NaN or as an
// infinity: NaN, Infinity and -Infinity, which JSON cannot hold, and a
// number past a float64's range (read live on mcp.deepwiki.com on
// 2026-12-30, w37/092).
var devinNonFinite = []string{"NaN", "Infinity", "-Infinity", "1e400", "-1e400"}

// listedInput is an input of a tool /mcp/cloud-agents lists: the names that
// lead to it from the arguments, "*" for a list's item, and its schema.
type listedInput struct {
	tool   string
	path   []string
	schema map[string]any
}

func (in listedInput) String() string { return in.tool + " /" + strings.Join(in.path, "/") }

// listedInputs walks schema, an input of tool at path, and returns each input
// that takes a number or any JSON object.
func listedInputs(t *testing.T, tool string, path []string, schema map[string]any) (numbers, objects []listedInput) {
	t.Helper()
	if _, ok := schema["$ref"]; ok {
		t.Fatalf("%s /%s: a $ref, which this walk does not read", tool, strings.Join(path, "/"))
	}
	in := listedInput{tool, path, schema}
	types := schemaTypes(schema)
	switch {
	case slices.Contains(types, "integer") || slices.Contains(types, "number"):
		numbers = append(numbers, in)
	case schema["additionalProperties"] == true || len(types) == 0:
		objects = append(objects, in)
	}
	properties, _ := schema["properties"].(map[string]any)
	for name, property := range properties {
		n, o := listedInputs(t, tool, append(slices.Clone(path), name), property.(map[string]any))
		numbers, objects = append(numbers, n...), append(objects, o...)
	}
	if items, ok := schema["items"].(map[string]any); ok {
		n, o := listedInputs(t, tool, append(slices.Clone(path), "*"), items)
		numbers, objects = append(numbers, n...), append(objects, o...)
	}
	return numbers, objects
}

// devinPlaceholder is a value schema takes, its required members each with
// theirs, and value at path below it.
func devinPlaceholder(schema map[string]any, path []string, value any) any {
	if len(path) == 0 && value != nil {
		return value
	}
	if enum, ok := schema["enum"].([]any); ok && len(enum) > 0 {
		return enum[0]
	}
	types := schemaTypes(schema)
	switch {
	case slices.Contains(types, "object"):
		properties, _ := schema["properties"].(map[string]any)
		object := map[string]any{}
		required, _ := schema["required"].([]any)
		for _, name := range required {
			object[name.(string)] = devinPlaceholder(properties[name.(string)].(map[string]any), nil, nil)
		}
		if len(path) > 0 {
			object[path[0]] = devinPlaceholder(properties[path[0]].(map[string]any), path[1:], value)
		}
		return object
	case slices.Contains(types, "array"):
		items, _ := schema["items"].(map[string]any)
		return []any{devinPlaceholder(items, path[min(1, len(path)):], value)}
	case slices.Contains(types, "string"):
		return "x"
	case slices.Contains(types, "integer"), slices.Contains(types, "number"):
		return 1
	case slices.Contains(types, "boolean"):
		return false
	}
	return map[string]any{}
}

// devinArgumentsWith are arguments the tool's schema takes but for literal,
// written as it is, at path.
func devinArgumentsWith(t *testing.T, schema map[string]any, path []string, literal string) string {
	t.Helper()
	const mark = "w37-092-literal"
	raw, err := json.Marshal(devinPlaceholder(schema, path, mark))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Replace(string(raw), `"`+mark+`"`, literal, 1)
}

// cloudAgentsListing is every tool /mcp/cloud-agents lists, with its input
// schema.
func cloudAgentsListing(t *testing.T, h http.Handler) map[string]map[string]any {
	t.Helper()
	message, ok := devinStreamMessage(postMCP(t, h, mcpToolsListBody, nil))
	var listing struct {
		Result struct {
			Tools []struct {
				Name        string
				InputSchema map[string]any
			}
		}
	}
	if !ok || json.Unmarshal([]byte(message), &listing) != nil || len(listing.Result.Tools) == 0 {
		t.Fatalf("tools/list = %.300q", message)
	}
	tools := map[string]map[string]any{}
	for _, tool := range listing.Result.Tools {
		tools[tool.Name] = tool.InputSchema
	}
	return tools
}

// devinCall answers a tools/call of tool with params' members past its name,
// as key-1, its one workspace's developer, sends it: on the handshake
// transport, or at the 2026-07-28 entry when modern is set. The answer is the
// message of Devin's event stream, or the status, content type and body.
func devinCall(t *testing.T, h http.Handler, tool, members string, modern bool) string {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + tool + `"` + members + `}}`
	var header map[string]string
	if modern {
		const envelope = `"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}`
		header = modernHeader("tools/call", tool)
		if strings.Contains(body, `"_meta":{`) {
			body = strings.Replace(body, `"_meta":{`, `"_meta":{`+envelope+`,`, 1)
		} else {
			body = strings.Replace(body, `"params":{`, `"params":{"_meta":{`+envelope+`},`, 1)
		}
	}
	req := mcpPost(body, header)
	req = req.WithContext(core.WithIdentity(context.Background(), keyOf("key-1")))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if message, ok := devinStreamMessage(rec); ok {
		return message
	}
	return fmt.Sprintf("%d %s %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
}

// devinToolError reports an answer that is a tool's result with isError, on
// Devin's event stream or as the 2026-07-28 entry's JSON.
func devinToolError(answer string) bool {
	var message struct {
		Result struct{ IsError bool }
	}
	answer = strings.TrimPrefix(answer, "200 application/json ")
	return json.Unmarshal([]byte(answer), &message) == nil && message.Result.IsError
}

// A tools/call on /mcp/cloud-agents whose params hold a number Devin's
// server reads as NaN or as an infinity reaches its tool, as on that server
// (read live on mcp.deepwiki.com on 2026-12-30, w37/092), on the handshake
// transport and at the 2026-07-28 entry alike:
//
//   - in the arguments, at each numeric input of each tool the endpoint
//     lists, and at an input of any other type, it answers what
//     mcputil.NonFiniteStandIn there answers, a tool error: an integer
//     input's schema refuses it by its type before the tool's handler runs,
//     and a spend ceiling's handler with its own refusal
//     (TestCloudAgentsNumericInputsRefuseTheNonFiniteStandIn);
//   - below an input that takes any JSON object, an outputSchema, it is
//     refused as before, since no number can stand in for it there: NaN and
//     the infinities as a body JSON cannot hold, and a number past a
//     float64's range as the go-sdk refuses it. Such an input is in
//     devinJSONInputs;
//   - a member of _meta that holds one is not read, as bex reads nothing in
//     it but the progress token.
//
// /mcp is unchanged: it refuses such a body as mcp-go does.
func TestMCPDevinNonFiniteArguments(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	tools := cloudAgentsListing(t, h)
	var numbers, objects []listedInput
	for tool, schema := range tools {
		n, o := listedInputs(t, tool, nil, schema)
		numbers, objects = append(numbers, n...), append(objects, o...)
	}
	if len(numbers) < 19 {
		t.Fatalf("%d numeric inputs, want the limits, timeouts, counts, indexes and spend ceilings of w37/092's 19: %v", len(numbers), numbers)
	}
	for _, in := range numbers {
		integer := !slices.Contains(schemaTypes(in.schema), "number")
		for _, modern := range []bool{false, true} {
			want := devinCall(t, h, in.tool, `,"arguments":`+devinArgumentsWith(t, tools[in.tool], in.path, mcputil.NonFiniteStandIn), modern)
			refusal := fmt.Sprintf(`/properties/%s: type: the value has type \"number\", want \"integer\"`, in.path[len(in.path)-1])
			if !devinToolError(want) || integer && !strings.Contains(want, refusal) {
				t.Errorf("%s with the stand-in (modern %t) = %.400q, want a tool error, by the schema for an integer", in, modern, want)
			}
			for _, literal := range devinNonFinite {
				if got := devinCall(t, h, in.tool, `,"arguments":`+devinArgumentsWith(t, tools[in.tool], in.path, literal), modern); got != want {
					t.Errorf("%s = %s (modern %t):\n %.400q,\n want the stand-in's %.400q", in, literal, modern, got, want)
				}
			}
		}
	}

	// An input of another type refuses it by its type, as it does the stand-in.
	for _, members := range []string{`"tag":NaN`, `"phases":["running",Infinity]`, `"nope":-Infinity`} {
		want := devinCall(t, h, "list_agent_sessions", `,"arguments":{`+strings.NewReplacer("NaN", mcputil.NonFiniteStandIn, "-Infinity", mcputil.NonFiniteStandIn, "Infinity", mcputil.NonFiniteStandIn).Replace(members)+`}`, false)
		if got := devinCall(t, h, "list_agent_sessions", `,"arguments":{`+members+`}`, false); got != want || !devinToolError(got) {
			t.Errorf("list_agent_sessions {%s} = %.300q, want the stand-in's tool error %.300q", members, got, want)
		}
	}

	var listedObjects []string
	for _, in := range objects {
		listedObjects = append(listedObjects, in.String())
		if !slices.Equal(schemaTypes(in.schema), []string{"object"}) {
			t.Errorf("%s takes %v, want an object", in, in.schema["type"])
		}
	}
	var declaredObjects []string
	for tool, paths := range devinJSONInputs {
		for _, path := range paths {
			declaredObjects = append(declaredObjects, listedInput{tool: tool, path: path}.String())
			if tools[tool] == nil {
				t.Errorf("devinJSONInputs names %s, which /mcp/cloud-agents does not list", tool)
				continue
			}
			for _, modern := range []bool{false, true} {
				kept := devinCall(t, h, tool, `,"arguments":`+devinArgumentsWith(t, tools[tool], path, `{"maximum":NaN}`), modern)
				if !strings.Contains(kept, `"code":-32700,"message":"request body is not valid json"`) {
					t.Errorf("%s holding NaN (modern %t) = %.300q, want the parse error, as before", tool, modern, kept)
				}
				past := devinCall(t, h, tool, `,"arguments":`+devinArgumentsWith(t, tools[tool], path, `{"maximum":[1e400]}`), modern)
				if !devinToolError(past) || !strings.Contains(past, `number 1e400 cannot be represented as a float64`) {
					t.Errorf("%s holding 1e400 (modern %t) = %.300q, want the go-sdk's tool error, as before", tool, modern, past)
				}
				// The input itself is an object, which refuses the stand-in by its type.
				want := devinCall(t, h, tool, `,"arguments":`+devinArgumentsWith(t, tools[tool], path, mcputil.NonFiniteStandIn), modern)
				if got := devinCall(t, h, tool, `,"arguments":`+devinArgumentsWith(t, tools[tool], path, "NaN"), modern); got != want || !devinToolError(got) {
					t.Errorf("%s = NaN (modern %t) = %.300q, want the stand-in's tool error %.300q", tool, modern, got, want)
				}
			}
		}
	}
	slices.Sort(listedObjects)
	slices.Sort(declaredObjects)
	if !slices.Equal(listedObjects, declaredObjects) {
		t.Errorf("the inputs that take any JSON object are %v, devinJSONInputs names %v", listedObjects, declaredObjects)
	}

	for _, modern := range []bool{false, true} {
		meta := `,"_meta":{"progressToken":"p","x":NaN,"y":{"z":[Infinity,-Infinity]},"w":1e400}`
		read := `,"_meta":{"progressToken":"p"}`
		if modern {
			meta = `,"arguments":{}` + meta
			read = `,"arguments":{}` + read
		}
		if got, want := devinCall(t, h, "list_agent_sessions", meta, modern), devinCall(t, h, "list_agent_sessions", read, modern); got != want || !devinToolError(got) {
			t.Errorf("_meta holding NaN (modern %t) = %.300q, want what it answers without those members, %.300q", modern, got, want)
		}
	}
	if got := devinCall(t, h, "no_such_tool", `,"_meta":{"x":NaN}`, false); !strings.Contains(got, `Unknown tool: 'no_such_tool'`) {
		t.Errorf("an unknown tool with _meta holding NaN = %.300q, want Devin's tool error", got)
	}

	plain := srv.mcpHTTPHandler()
	rec := postMCP(t, plain, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_services","arguments":{"limit":NaN}}}`, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":-32700,"message":"request body is not valid json"`) {
		t.Errorf("/mcp with NaN = %d %q, want mcp-go's parse error", rec.Code, rec.Body.String())
	}
}
