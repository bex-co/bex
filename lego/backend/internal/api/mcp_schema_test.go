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
	"regexp"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestMCPSchemasHaveNoByteArrays guards w6/m398. jsonschema-go infers a
// []byte, json.RawMessage included, as an array of 0-255 integers, but
// encoding/json writes a []byte as a base64 string and a json.RawMessage as the
// JSON it holds. The SDK validates every typed result against the inferred
// output schema, so a tool whose result carried one failed every call that had
// a value there: get_agent_session_transcript refused any transcript with a
// part on production. mcputil.AddTool maps json.RawMessage to any JSON value;
// this fails a tool that reaches the byte-array shape some other way.
func walkBexToolSchemas(t *testing.T, check func(tool, side string, tree any)) {
	t.Helper()
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		for side, schema := range map[string]any{"input": tool.InputSchema, "output": tool.OutputSchema} {
			if schema == nil {
				continue
			}
			raw, err := json.Marshal(schema)
			if err != nil {
				t.Fatalf("marshal %s schema of %s: %v", side, tool.Name, err)
			}
			var tree any
			if err := json.Unmarshal(raw, &tree); err != nil {
				t.Fatalf("parse %s schema of %s: %v", side, tool.Name, err)
			}
			check(tool.Name, side, tree)
		}
	}
}

func TestMCPSchemasHaveNoByteArrays(t *testing.T) {
	walkBexToolSchemas(t, func(tool, side string, tree any) {
		for _, path := range byteArrays(tree, "") {
			t.Errorf("%s: %s schema at %s is a byte array; a []byte or json.RawMessage never encodes as one", tool, side, path)
		}
	})
}

// byteArrays returns the path of every node in a schema tree whose items are
// integers from 0 to 255: the schema jsonschema-go infers for a []byte.
func byteArrays(node any, path string) []string {
	var found []string
	switch n := node.(type) {
	case map[string]any:
		if items, ok := n["items"].(map[string]any); ok && items["type"] == "integer" && items["minimum"] == 0.0 && items["maximum"] == 255.0 {
			found = append(found, path)
		}
		for key, child := range n {
			found = append(found, byteArrays(child, path+"/"+key)...)
		}
	case []any:
		for _, child := range n {
			found = append(found, byteArrays(child, path)...)
		}
	}
	return found
}

// leakedTagDirectiveRe matches struct-tag directive syntax that callers wrote
// assuming a tag-parsing library (such as invopop/jsonschema) when
// google/jsonschema-go v0.4.3 treats the whole `jsonschema:"..."` tag as a
// literal description string (w5/m600).
var leakedTagDirectiveRe = regexp.MustCompile(`(?:^|,)\s*(?:required|omitempty)\s*(?:,|$)|(?:^|,)enum=|(?:^|,)(?:minimum|maximum|minLength|maxLength|default|pattern|format)=`)

// TestMCPSchemasHaveNoLeakedTagDirectives guards w5/m600: every MCP tool's
// advertised input and output schema descriptions must be plain human text,
// never leaked `required,` / `,enum=...` / `omitempty,` tag directives.
func TestMCPSchemasHaveNoLeakedTagDirectives(t *testing.T) {
	walkBexToolSchemas(t, func(tool, side string, tree any) {
		for _, hit := range leakedTagDirectives(tree, "") {
			t.Errorf("%s: %s schema leaks jsonschema tag directive at %s", tool, side, hit)
		}
	})
}

func leakedTagDirectives(node any, path string) []string {
	var found []string
	switch n := node.(type) {
	case map[string]any:
		if desc, ok := n["description"].(string); ok && leakedTagDirectiveRe.MatchString(desc) {
			found = append(found, path+"/description="+desc)
		}
		for key, child := range n {
			found = append(found, leakedTagDirectives(child, path+"/"+key)...)
		}
	case []any:
		for _, child := range n {
			found = append(found, leakedTagDirectives(child, path)...)
		}
	}
	return found
}

func TestLeakedTagDirectivesDetection(t *testing.T) {
	tree := map[string]any{
		"properties": map[string]any{
			"badRequired":  map[string]any{"description": "required,the evt- id"},
			"badEnum":      map[string]any{"description": "mode description.,enum=adopt,enum=create_new"},
			"badOmit":      map[string]any{"description": "omitempty,optional field"},
			"badMin":       map[string]any{"description": "count,minimum=1"},
			"cleanEnglish": map[string]any{"description": "required for a native runtime; default 10, format RFC3339"},
		},
	}
	got := leakedTagDirectives(tree, "")
	slices.Sort(got)
	want := []string{
		"/properties/badEnum/description=mode description.,enum=adopt,enum=create_new",
		"/properties/badMin/description=count,minimum=1",
		"/properties/badOmit/description=omitempty,optional field",
		"/properties/badRequired/description=required,the evt- id",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("leakedTagDirectives = %v, want %v", got, want)
	}
}

// TestMCPSchemasHaveNoRequiredNullableProperties guards w9/m797 (w31/406):
// zero required input properties across /mcp and /mcp/cloud-agents may
// advertise "null" in their JSON Schema type, and approve_blueprint.manualEnvVars
// must advertise required non-null value and the serviceType enum.
func TestMCPSchemasHaveNoRequiredNullableProperties(t *testing.T) {
	srv := fullyWiredServer()
	cloudAgents, err := toolsetSession(t, srv, ToolsetCloudAgents).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list cloud-agents tools: %v", err)
	}
	for endpoint, tools := range map[string][]*mcp.Tool{
		"/mcp":              listBexTools(t, srv).Tools,
		"/mcp/cloud-agents": cloudAgents.Tools,
	} {
		for _, tool := range tools {
			raw, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatalf("%s %s: marshal: %v", endpoint, tool.Name, err)
			}
			var tree any
			if err := json.Unmarshal(raw, &tree); err != nil {
				t.Fatalf("%s %s: unmarshal: %v", endpoint, tool.Name, err)
			}
			for _, hit := range requiredNullableProps(tree, "") {
				t.Errorf("%s %s: required property %s advertises nullable type", endpoint, tool.Name, hit)
			}
			if endpoint == "/mcp" && tool.Name == "approve_blueprint" {
				assertApproveBlueprintManualEnvVarsSchema(t, raw)
			}
		}
	}
}

func requiredNullableProps(node any, path string) []string {
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	var found []string
	props, _ := m["properties"].(map[string]any)
	if reqs, ok := m["required"].([]any); ok && props != nil {
		for _, rawReq := range reqs {
			name, _ := rawReq.(string)
			prop, _ := props[name].(map[string]any)
			if prop == nil {
				continue
			}
			if types, ok := prop["type"].([]any); ok {
				for _, typ := range types {
					if typ == "null" {
						found = append(found, path+"/properties/"+name)
						break
					}
				}
			}
		}
	}
	for name, child := range props {
		found = append(found, requiredNullableProps(child, path+"/properties/"+name)...)
	}
	if items, ok := m["items"]; ok {
		found = append(found, requiredNullableProps(items, path+"/items")...)
	}
	if defs, ok := m["$defs"].(map[string]any); ok {
		for name, child := range defs {
			found = append(found, requiredNullableProps(child, path+"/$defs/"+name)...)
		}
	}
	return found
}

func assertApproveBlueprintManualEnvVarsSchema(t *testing.T, raw []byte) {
	t.Helper()
	var doc struct {
		Properties struct {
			ManualEnvVars struct {
				Type  any `json:"type"`
				Items struct {
					Required   []string `json:"required"`
					Properties struct {
						ServiceType struct {
							Type any      `json:"type"`
							Enum []string `json:"enum"`
						} `json:"serviceType"`
						Value struct {
							Type any `json:"type"`
						} `json:"value"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"manualEnvVars"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode approve_blueprint schema: %v", err)
	}
	m := doc.Properties.ManualEnvVars
	if m.Type != "array" {
		t.Errorf("approve_blueprint.manualEnvVars.type = %v, want \"array\"", m.Type)
	}
	wantReq := []string{"key", "serviceName", "serviceType", "value"}
	gotReq := slices.Clone(m.Items.Required)
	slices.Sort(gotReq)
	if !slices.Equal(gotReq, wantReq) {
		t.Errorf("approve_blueprint.manualEnvVars.items.required = %v, want %v", gotReq, wantReq)
	}
	if m.Items.Properties.Value.Type != "string" {
		t.Errorf("approve_blueprint.manualEnvVars.items.properties.value.type = %v, want \"string\"", m.Items.Properties.Value.Type)
	}
	wantEnum := []string{"web", "pserv", "worker", "cron", "buildSource"}
	if !slices.Equal(m.Items.Properties.ServiceType.Enum, wantEnum) {
		t.Errorf("approve_blueprint.manualEnvVars.items.properties.serviceType.enum = %v, want %v", m.Items.Properties.ServiceType.Enum, wantEnum)
	}
}

// TestMCPSchemasHaveNoUntypedInputProperties guards w34-routine/546 (w36/m836):
// every input property advertised by every MCP tool on /mcp and
// /mcp/cloud-agents must declare a JSON Schema type constraint (type, anyOf,
// oneOf, allOf, enum, const, or $ref), and trigger_build_source_build.clearCache
// must declare ["boolean", "string"] matching trigger_deploy.
func TestMCPSchemasHaveNoUntypedInputProperties(t *testing.T) {
	srv := fullyWiredServer()
	cloudAgents, err := toolsetSession(t, srv, ToolsetCloudAgents).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list cloud-agents tools: %v", err)
	}
	sawTriggerBuild := false
	for endpoint, tools := range map[string][]*mcp.Tool{
		"/mcp":              listBexTools(t, srv).Tools,
		"/mcp/cloud-agents": cloudAgents.Tools,
	} {
		for _, tool := range tools {
			raw, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatalf("%s %s: marshal: %v", endpoint, tool.Name, err)
			}
			var tree any
			if err := json.Unmarshal(raw, &tree); err != nil {
				t.Fatalf("%s %s: parse: %v", endpoint, tool.Name, err)
			}
			for _, hit := range untypedSchemaProps(tree, "") {
				t.Errorf("%s %s: input schema property %s has no JSON Schema type constraint", endpoint, tool.Name, hit)
			}
			if endpoint == "/mcp" && tool.Name == "trigger_build_source_build" {
				sawTriggerBuild = true
				root, _ := tree.(map[string]any)
				props, _ := root["properties"].(map[string]any)
				cc, _ := props["clearCache"].(map[string]any)
				types, _ := cc["type"].([]any)
				if len(types) != 2 || types[0] != "boolean" || types[1] != "string" {
					t.Errorf("trigger_build_source_build.clearCache.type = %#v, want [\"boolean\", \"string\"]", cc["type"])
				}
			}
		}
	}
	if !sawTriggerBuild {
		t.Fatal("trigger_build_source_build was not found on /mcp")
	}
}

func untypedSchemaProps(node any, path string) []string {
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	var found []string
	if props, ok := m["properties"].(map[string]any); ok {
		for name, child := range props {
			childPath := path + "/properties/" + name
			if cm, ok := child.(map[string]any); ok {
				if !hasSchemaTypeConstraint(cm) {
					found = append(found, childPath)
				}
			}
			found = append(found, untypedSchemaProps(child, childPath)...)
		}
	}
	if items, ok := m["items"]; ok {
		found = append(found, untypedSchemaProps(items, path+"/items")...)
	}
	if defs, ok := m["$defs"].(map[string]any); ok {
		for name, child := range defs {
			found = append(found, untypedSchemaProps(child, path+"/$defs/"+name)...)
		}
	}
	return found
}

func hasSchemaTypeConstraint(m map[string]any) bool {
	for _, key := range []string{"type", "anyOf", "oneOf", "allOf", "enum", "const", "$ref"} {
		if _, ok := m[key]; ok {
			return true
		}
	}
	return false
}
