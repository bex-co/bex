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
	"strings"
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
	walkDescriptions(node, path, func(path, desc string) {
		if leakedTagDirectiveRe.MatchString(desc) {
			found = append(found, path+"/description="+desc)
		}
	})
	return found
}

// walkDescriptions visits every description in a schema tree with the path of
// the node that carries it.
func walkDescriptions(node any, path string, visit func(path, desc string)) {
	switch n := node.(type) {
	case map[string]any:
		if desc, ok := n["description"].(string); ok {
			visit(path, desc)
		}
		for key, child := range n {
			walkDescriptions(child, path+"/"+key, visit)
		}
	case []any:
		for _, child := range n {
			walkDescriptions(child, path, visit)
		}
	}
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

// A protected environment asks nobody for a confirmation phrase (w8/187): it
// refuses a non-Admin with PROTECTED_ENVIRONMENT_ADMIN_REQUIRED. A sentence that
// names both must therefore say that no phrase is needed, or that confirm is
// ignored.
var (
	protectedPhraseRe = regexp.MustCompile(`(?i)\bprotected\b.*\b(?:phrase|confirm\w*)\b|\b(?:phrase|confirm\w*)\b.*\bprotected\b`)
	noPhraseNeededRe  = regexp.MustCompile(`(?i)\bno (?:confirm(?:ation)? )?phrase\b|\bconfirm is accepted for compatibility and ignored\b`)
)

// protectedPhraseRequests returns the sentences of text that ask for a
// confirmation phrase in a protected environment.
func protectedPhraseRequests(text string) []string {
	var found []string
	for sentence := range strings.SplitSeq(text, ". ") {
		if protectedPhraseRe.MatchString(sentence) && !noPhraseNeededRe.MatchString(sentence) {
			found = append(found, sentence)
		}
	}
	return found
}

// TestMCPToolsAskForNoPhraseInAProtectedEnvironment guards w34-routine/562:
// four tools kept describing the phrase after w8/187 retired it, two of them
// beside a confirm argument that said it was ignored.
func TestMCPToolsAskForNoPhraseInAProtectedEnvironment(t *testing.T) {
	check := func(tool, where, text string) {
		for _, sentence := range protectedPhraseRequests(text) {
			t.Errorf("%s: %s asks for a confirmation phrase in a protected environment, which asks for none: %q", tool, where, sentence)
		}
	}
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		check(tool.Name, "description", tool.Description)
	}
	walkBexToolSchemas(t, func(tool, side string, tree any) {
		walkDescriptions(tree, side, func(path, desc string) { check(tool, path, desc) })
	})
}

func TestProtectedPhraseRequestDetection(t *testing.T) {
	for _, tc := range []struct {
		text string
		asks bool
	}{
		// The four texts w34-routine/562 found.
		{"Returns the services. A change to an EXISTING service that belongs to a protectedStatus=protected Environment (w6/m19) requires confirm — retry with the phrase from the error message. bex extension.", true},
		{"A database in a PROTECTED environment requires the exact confirmation phrase the refusal names.", true},
		{"exact confirmation phrase returned when a protected environment blocks a durability, eviction or rename change", true},
		{"exact confirmation phrase returned by a protected-environment error when the sync overrides an existing service", true},

		{"In a protectedStatus=protected Environment only a workspace Admin may delete (w8/187); no confirm phrase is needed.", false},
		{"In a protectedStatus=protected environment only a workspace Admin may suspend; confirm is accepted for compatibility and ignored.", false},
		{"Confirm with the user before you delete it. In a protected environment only a workspace Admin may.", false},
		{"exact confirmation phrase returned by a KEY_VALUE_RESTART_CONFIRMATION_REQUIRED refusal", false},
	} {
		if got := protectedPhraseRequests(tc.text); (len(got) > 0) != tc.asks {
			t.Errorf("protectedPhraseRequests(%q) = %q, want asks=%v", tc.text, got, tc.asks)
		}
	}
}

// declaredNullableSuffixes are the input properties a tool may advertise as
// ["null", T] by declaring them (mcputil.NullableEnvVarValue,
// mcputil.NullableSecretFileContent, mcputil.NullableProps): an env-var entry's
// value and a secret-file entry's content, where null means "no value" beside
// generateValue, delete or fromName (w33/m803, w2/m1036). Render's tools pin
// types no shared argument nullable, except where mcpAcceptedTypeDivergences
// records that Render's handler reads null as omitted.
var declaredNullableSuffixes = []string{
	"/properties/envVars/items/properties/value",
	"/properties/secretFiles/items/properties/content",
}

// declaredNullableTools are the bex-only tools whose own contract gives a
// top-level or nested null a meaning of its own: "tool/path".
var declaredNullableTools = map[string]string{
	"set_env_var":                   "/properties/value",
	"set_env_group_var":             "/properties/value",
	"update_agent_environment":      "/properties/agentModelMonthlySpendCapUsd /properties/automationsGithubCliEnabled",
	"update_agent_session":          "/properties/agentConfig/properties/githubCli",
	"set_sandbox_group_environment": "/properties/environmentId",
	// A null address or tax ID removes it, as an omitted one does (w2/125).
	"update_billing_info": "/properties/address /properties/taxId",
}

// TestMCPSchemasHaveNoUndeclaredNullableProperties guards w9/m797 (w31/406) and
// w2/m1037: no input property on /mcp or /mcp/cloud-agents, required or
// optional, may advertise "null" in its JSON Schema type unless its tool
// declares it nullable, so an explicit null is a type error and never a silent
// omission (create_key_value public: null beside an allowlist published a
// store). approve_blueprint.manualEnvVars must also advertise required non-null
// value and the serviceType enum.
func TestMCPSchemasHaveNoUndeclaredNullableProperties(t *testing.T) {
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
			for _, hit := range nullableProps(tree, "") {
				_, divergence := mcpAcceptedTypeDivergences[tool.Name+"."+strings.TrimPrefix(hit, "/properties/")]
				declared := slices.Contains(strings.Fields(declaredNullableTools[tool.Name]), hit)
				if !divergence && !declared && !slices.ContainsFunc(declaredNullableSuffixes, func(s string) bool { return strings.HasSuffix(hit, s) }) {
					t.Errorf("%s %s: property %s advertises a nullable type its tool did not declare", endpoint, tool.Name, hit)
				}
			}
			if endpoint == "/mcp" && tool.Name == "approve_blueprint" {
				assertApproveBlueprintManualEnvVarsSchema(t, raw)
			}
		}
	}
}

// nullableProps returns the path of every property in a schema tree (root,
// nested objects, array items and $defs) whose type union includes "null".
func nullableProps(node any, path string) []string {
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	var found []string
	props, _ := m["properties"].(map[string]any)
	for name, child := range props {
		p := path + "/properties/" + name
		if prop, ok := child.(map[string]any); ok {
			if types, ok := prop["type"].([]any); ok && slices.Contains(types, any("null")) {
				found = append(found, p)
			}
		}
		found = append(found, nullableProps(child, p)...)
	}
	if items, ok := m["items"]; ok {
		found = append(found, nullableProps(items, path+"/items")...)
	}
	if defs, ok := m["$defs"].(map[string]any); ok {
		for name, child := range defs {
			found = append(found, nullableProps(child, path+"/$defs/"+name)...)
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
	sawTriggerBuild := false
	walkListedInputSchemas(t, func(endpoint, tool string, schema map[string]any) {
		for _, hit := range untypedSchemaProps(schema, "") {
			t.Errorf("%s %s: input schema property %s has no JSON Schema type constraint", endpoint, tool, hit)
		}
		if endpoint == "/mcp" && tool == "trigger_build_source_build" {
			sawTriggerBuild = true
			props, _ := schema["properties"].(map[string]any)
			cc, _ := props["clearCache"].(map[string]any)
			types, _ := cc["type"].([]any)
			if len(types) != 2 || types[0] != "boolean" || types[1] != "string" {
				t.Errorf("trigger_build_source_build.clearCache.type = %#v, want [\"boolean\", \"string\"]", cc["type"])
			}
		}
	})
	if !sawTriggerBuild {
		t.Fatal("trigger_build_source_build was not found on /mcp")
	}
}

// walkListedInputSchemas visits the input schema of every tool the composed
// server lists on each of its MCP endpoints.
func walkListedInputSchemas(t *testing.T, visit func(endpoint, tool string, schema map[string]any)) {
	t.Helper()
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
			var schema map[string]any
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatalf("%s %s: parse: %v", endpoint, tool.Name, err)
			}
			visit(endpoint, tool.Name, schema)
		}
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

// TestMCPExplicitNullIsATypeError pins w2/m1037 t003: an explicit null on an
// argument that is not declared nullable is a schema type error and reaches no
// handler, never an omitted argument. create_key_value public:null beside an
// ipAllowList used to publish the store; a null limit or resolution on the
// datastore log and metric tools read as unset.
func TestMCPExplicitNullIsATypeError(t *testing.T) {
	cs := mcpSessionAs(t, fullyWiredServer(), "user-1")
	for _, tc := range []struct {
		tool string
		args map[string]any
		prop string
	}{
		{"create_key_value", map[string]any{"name": "kv", "public": nil, "ipAllowList": []any{"10.0.0.0/8"}}, "public"},
		{"get_postgres_logs", map[string]any{"postgresId": "dpg-abc", "limit": nil}, "limit"},
		{"get_key_value_logs", map[string]any{"keyValueId": "red-abc", "limit": nil}, "limit"},
		{"get_datastore_metrics", map[string]any{"datastoreId": "dpg-abc", "metricType": "cpu", "resolution": nil}, "resolution"},
		{"get_metrics", map[string]any{"resourceId": "srv-abc", "metricTypes": []any{"cpu_usage"}, "resolutionSeconds": nil}, "resolutionSeconds"},
	} {
		t.Run(tc.tool+"."+tc.prop, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			text := ""
			if err != nil {
				text = err.Error()
			} else if res.IsError {
				for _, c := range res.Content {
					if tx, ok := c.(*mcp.TextContent); ok {
						text += tx.Text
					}
				}
			} else {
				t.Fatalf("null %s was accepted: %+v", tc.prop, res)
			}
			if !strings.Contains(text, tc.prop) || !strings.Contains(text, "type") {
				t.Errorf("answer = %q, want a type error naming %s", text, tc.prop)
			}
		})
	}
}

// TestMCPEveryArgumentHasADescription guards w34-routine/564: tools/list is all
// an agent has to pick a value from, so every argument of every tool on /mcp
// and /mcp/cloud-agents says what it is. There is no exception list: describe
// the argument in its struct's jsonschema tag.
func TestMCPEveryArgumentHasADescription(t *testing.T) {
	arguments := 0
	walkListedInputSchemas(t, func(endpoint, tool string, schema map[string]any) {
		properties, _ := schema["properties"].(map[string]any)
		for name, property := range properties {
			arguments++
			argument, _ := property.(map[string]any)
			if description, _ := argument["description"].(string); strings.TrimSpace(description) == "" {
				t.Errorf("%s %s: argument %s has no description", endpoint, tool, name)
			}
		}
	})
	if arguments == 0 {
		t.Fatal("no tool lists an argument; the guard would be vacuous")
	}
}
