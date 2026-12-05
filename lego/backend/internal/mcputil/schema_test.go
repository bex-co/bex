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

package mcputil_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

type sampleSchemaArgs struct {
	Mode    string  `json:"mode,omitempty" jsonschema:"the mode"`
	OptMode *string `json:"optMode,omitempty" jsonschema:"optional pointer mode"`
	Union   any     `json:"union,omitempty" jsonschema:"number or string"`
}

func TestInputSchemaOptions(t *testing.T) {
	sch := mcputil.InputSchema[sampleSchemaArgs](
		mcputil.PropEnum("mode", "a", "b"),
		mcputil.PropEnum("optMode", "x", "y"),
		mcputil.PropTypes("union", "number", "string"),
	)
	raw, err := json.Marshal(sch)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var doc struct {
		Properties map[string]struct {
			Type        any      `json:"type"`
			Enum        []string `json:"enum"`
			Description string   `json:"description"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, raw)
	}
	if !slices.Equal(doc.Properties["mode"].Enum, []string{"a", "b"}) || doc.Properties["mode"].Type != "string" {
		t.Errorf("mode = %+v, want type=string enum=[a b]", doc.Properties["mode"])
	}
	// Pointer *string narrowed from ["null","string"] to "string" to agree with enum.
	if !slices.Equal(doc.Properties["optMode"].Enum, []string{"x", "y"}) || doc.Properties["optMode"].Type != "string" {
		t.Errorf("optMode = %+v, want type=string enum=[x y]", doc.Properties["optMode"])
	}
	unionTypes, ok := doc.Properties["union"].Type.([]any)
	if !ok || len(unionTypes) != 2 || unionTypes[0] != "number" || unionTypes[1] != "string" {
		t.Errorf("union = %+v, want type=[number string]", doc.Properties["union"])
	}
}

func TestMergeEnums(t *testing.T) {
	got := mcputil.MergeEnums([]string{"b", "a"}, []string{"c", "a"}, nil)
	if !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("MergeEnums = %v, want [a b c]", got)
	}
}

func TestInputSchemaPanicsOnBadConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		fn   func()
	}{
		{"unknown property enum", func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.PropEnum("missing", "a")) }},
		{"empty enum", func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.PropEnum("mode")) }},
		{"unknown property types", func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.PropTypes("missing", "string")) }},
		{"empty types", func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.PropTypes("union")) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected panic")
				}
			}()
			tc.fn()
		})
	}
}

type renderToolArgs struct {
	ServiceID string `json:"serviceId"`
	EnvVars   []struct {
		Key string `json:"key"`
	} `json:"envVars,omitempty"`
}

type renderManualEnvVarArgs struct {
	BlueprintID   string `json:"blueprintId"`
	ManualEnvVars []struct {
		Key string `json:"key"`
	} `json:"manualEnvVars,omitempty"`
}

// registered is the tool as AddTool hands it to the SDK.
func registered(name string, schema any) *mcp.Tool {
	tool := &mcp.Tool{Name: name, InputSchema: schema}
	mcputil.AddTool(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil), tool,
		func(context.Context, *mcp.CallToolRequest, renderToolArgs) (*mcp.CallToolResult, any, error) {
			return nil, nil, nil
		})
	return tool
}

// registeredManualEnvVars is registered for a tool taking a manualEnvVars
// entry list, as approve_blueprint does.
func registeredManualEnvVars(name string) {
	tool := &mcp.Tool{Name: name}
	mcputil.AddTool(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil), tool,
		func(context.Context, *mcp.CallToolRequest, renderManualEnvVarArgs) (*mcp.CallToolResult, any, error) {
			return nil, nil, nil
		})
}

// TestAddToolOpensTheTopLevelOfARenderTool is w5/211: a tool named as Render's
// MCP server names one advertises its top level open, as Render's does, inferred
// or built with InputSchema, and keeps its nested objects closed; a bex-only
// tool's schema is left to the SDK, which closes it.
func TestAddToolOpensTheTopLevelOfARenderTool(t *testing.T) {
	inferred, ok := registered("get_service", nil).InputSchema.(*jsonschema.Schema)
	if !ok || inferred.AdditionalProperties != nil {
		t.Fatalf("get_service inferred schema = %#v, want one with the top level open", inferred)
	}
	if items := inferred.Properties["envVars"].Items; items == nil || items.AdditionalProperties == nil || items.AdditionalProperties.Not == nil {
		t.Errorf("get_service envVars items = %#v, want additionalProperties: false kept", items)
	}
	// Every server a process builds gets the same schema, so the SDK's
	// SchemaCache resolves it once.
	if again := registered("get_service", nil).InputSchema; again != any(inferred) {
		t.Error("a second get_service registration inferred a new schema")
	}

	built := mcputil.InputSchema[renderToolArgs]()
	listed, ok := registered("list_services", built).InputSchema.(*jsonschema.Schema)
	if !ok || listed.AdditionalProperties != nil || listed.Properties["serviceId"] == nil {
		t.Fatalf("list_services built schema = %#v, want its properties with the top level open", listed)
	}
	if built.AdditionalProperties == nil {
		t.Error("opening list_services' schema changed the caller's schema")
	}

	if schema := registered("scale_service", nil).InputSchema; schema != nil {
		t.Errorf("bex-only scale_service input schema = %#v, want it left for the SDK to infer closed", schema)
	}
	if schema := registered("scale_service", built).InputSchema; schema != any(built) {
		t.Errorf("bex-only scale_service input schema was replaced: %#v", schema)
	}
}

// TestDropUndeclaredEnvVarKeys is w5/212: a call to a tool sharing Render's
// name loses the keys its envVars entry schema does not declare, as Render's
// reader ignores them — and the same for a manualEnvVars entry on a tool
// sharing Render's name, as its reader takes the entry's serviceType/
// serviceName/key/value the same unchecked way; an entry that is no object
// stays for the schema to refuse, and any other call is handed back as it
// came.
func TestDropUndeclaredEnvVarKeys(t *testing.T) {
	registered("update_environment_variables", nil)
	registered("update_env_vars", nil)
	registeredManualEnvVars("approve_blueprint")
	for _, tc := range []struct {
		tool, args, want string
	}{
		{"update_environment_variables", `{"serviceId":"s","envVars":[{"key":"A","secret":true},"A=1",null,{"key":"B"}]}`, `{"envVars":[{"key":"A"},"A=1",null,{"key":"B"}],"serviceId":"s"}`},
		{"update_environment_variables", `{"serviceId":"s","envVars":[{"key":"A"}]}`, ""},
		{"update_environment_variables", `{"serviceId":"s","envVars":"A=1"}`, ""},
		{"update_environment_variables", `{"serviceId":"s"}`, ""},
		{"update_env_vars", `{"serviceId":"s","envVars":[{"key":"A","secret":true}]}`, ""},
		{"approve_blueprint", `{"blueprintId":"b","manualEnvVars":[{"key":"A","value":"1","sync":false},"A=1",null,{"key":"B"}]}`, `{"blueprintId":"b","manualEnvVars":[{"key":"A"},"A=1",null,{"key":"B"}]}`},
		{"approve_blueprint", `{"blueprintId":"b","manualEnvVars":[{"key":"A"}]}`, ""},
		{"approve_blueprint", `{"blueprintId":"b","manualEnvVars":"A=1"}`, ""},
		{"approve_blueprint", `{"blueprintId":"b"}`, ""},
	} {
		want, wantDropped := tc.want, true
		if want == "" { // handed back as it came
			want, wantDropped = tc.args, false
		}
		if got, dropped := mcputil.DropUndeclaredEnvVarKeys(tc.tool, json.RawMessage(tc.args)); dropped != wantDropped || string(got) != want {
			t.Errorf("%s %s => %s (dropped %v), want %s (dropped %v)", tc.tool, tc.args, got, dropped, want, wantDropped)
		}
	}
}
