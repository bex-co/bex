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
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

type sampleSchemaArgs struct {
	Mode     string   `json:"mode,omitempty" jsonschema:"the mode"`
	OptMode  *string  `json:"optMode,omitempty" jsonschema:"optional pointer mode"`
	OptFlag  *bool    `json:"optFlag,omitempty" jsonschema:"optional pointer bool"`
	OptSlice []string `json:"optSlice,omitempty" jsonschema:"optional slice"`
	ReqSlice []string `json:"reqSlice" jsonschema:"required slice"`
	ReqObj   *struct {
		Name string `json:"name"`
	} `json:"reqObj" jsonschema:"required object pointer"`
	Items []struct {
		Kind string `json:"kind"`
	} `json:"items,omitempty" jsonschema:"list with enum item"`
	Union any `json:"union,omitempty" jsonschema:"number or string"`
}

func TestInputSchemaOptions(t *testing.T) {
	sch := mcputil.InputSchema[sampleSchemaArgs](
		mcputil.PropEnum("mode", "a", "b"),
		mcputil.PropEnum("optMode", "x", "y"),
		mcputil.PropEnum("optSlice", "x", "y"),
		mcputil.PropItemEnum("items", "kind", "web", "cron"),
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
			Items       *struct {
				Enum       []string `json:"enum"`
				Properties map[string]struct {
					Type any      `json:"type"`
					Enum []string `json:"enum"`
				} `json:"properties"`
			} `json:"items"`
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
	// Optional pointer and slice properties are narrowed by default.
	if doc.Properties["optFlag"].Type != "boolean" {
		t.Errorf("optFlag = %+v, want type=boolean", doc.Properties["optFlag"])
	}
	if doc.Properties["optSlice"].Type != "array" {
		t.Errorf("optSlice = %+v, want type=array", doc.Properties["optSlice"])
	}
	// A list's enum is each item's.
	if list := doc.Properties["optSlice"]; len(list.Enum) != 0 || !slices.Equal(list.Items.Enum, []string{"x", "y"}) {
		t.Errorf("optSlice enum = %v, its items' %v, want none and [x y]", list.Enum, list.Items.Enum)
	}
	// Required ones are narrowed too.
	if doc.Properties["reqSlice"].Type != "array" {
		t.Errorf("reqSlice = %+v, want type=array", doc.Properties["reqSlice"])
	}
	if doc.Properties["reqObj"].Type != "object" {
		t.Errorf("reqObj = %+v, want type=object", doc.Properties["reqObj"])
	}
	if got := doc.Properties["items"].Items.Properties["kind"].Enum; !slices.Equal(got, []string{"web", "cron"}) {
		t.Errorf("items.kind enum = %v, want [web cron]", got)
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

func TestOmitPropsLeavesAnArgumentOut(t *testing.T) {
	sch := mcputil.InputSchema[sampleSchemaArgs](mcputil.OmitProps("optFlag"))
	raw, err := json.Marshal(sch)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), `"optFlag"`) || !strings.Contains(string(raw), `"optMode"`) {
		t.Errorf("schema = %s, want optMode and no optFlag", raw)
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
		{"unknown item enum array", func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.PropItemEnum("missing", "kind", "a")) }},
		{"item enum on non-array", func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.PropItemEnum("mode", "kind", "a")) }},
		{"unknown item enum field", func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.PropItemEnum("items", "missing", "a")) }},
		{"unknown omitted property", func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.OmitProps("missing")) }},
		{"empty item enum", func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.PropItemEnum("items", "kind")) }},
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

	if schema, ok := registered("scale_service", nil).InputSchema.(*jsonschema.Schema); !ok || schema.AdditionalProperties == nil || schema.AdditionalProperties.Not == nil {
		t.Errorf("bex-only scale_service input schema = %#v, want it inferred closed", schema)
	}
	if schema := registered("scale_service", built).InputSchema; schema != any(built) {
		t.Errorf("bex-only scale_service input schema was replaced: %#v", schema)
	}
}

// TestAddToolSharesABuiltSchemaBetweenServers: a tool whose feature builds its
// schema anew for each server hands the SDK the first one again, so the SDK's
// SchemaCache resolves and keeps one per tool, and a schema that differs from
// it is registered as it is (w34-routine/641).
func TestAddToolSharesABuiltSchemaBetweenServers(t *testing.T) {
	for _, tool := range []string{"list_projects", "list_built_things"} { // Render's name, and bex's own
		first := registered(tool, mcputil.InputSchema[renderToolArgs]()).InputSchema
		if again := registered(tool, mcputil.InputSchema[renderToolArgs]()).InputSchema; again != first {
			t.Errorf("%s: a second server got another copy of the same schema", tool)
		}
		other := registered(tool, mcputil.InputSchema[renderToolArgs](mcputil.OmitProps("serviceId"))).InputSchema.(*jsonschema.Schema)
		if other == first || other.Properties["serviceId"] != nil {
			t.Errorf("%s: a schema without serviceId was replaced by the first one", tool)
		}
	}
}

// TestAddToolNarrowsRequiredNullableProperties verifies w31/406: both Render
// and bex-only tools registered with nil InputSchema narrow required slice and
// pointer fields from ["null", T] to T, narrow optional omitempty slice/pointer
// fields too unless the tool declares them nullable (w2/m1037), and reject
// explicit null before the handler runs.
func TestAddToolNarrowsRequiredNullableProperties(t *testing.T) {
	type reqNullableArgs struct {
		ReqSlice []string `json:"reqSlice"`
		ReqObj   *struct {
			Name string `json:"name"`
		} `json:"reqObj"`
		OptSlice []string `json:"optSlice,omitempty"`
		OptPtr   *string  `json:"optPtr,omitempty"`
	}
	called := 0
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	bexTool := &mcp.Tool{Name: "bex_required_nullable_tool"}
	mcputil.AddTool(srv, bexTool, func(context.Context, *mcp.CallToolRequest, reqNullableArgs) (*mcp.CallToolResult, any, error) {
		called++
		return nil, nil, nil
	})
	sch, ok := bexTool.InputSchema.(*jsonschema.Schema)
	if !ok || sch == nil {
		t.Fatalf("bexTool.InputSchema = %#v, want narrowed *jsonschema.Schema", bexTool.InputSchema)
	}
	if sch.AdditionalProperties == nil || sch.AdditionalProperties.Not == nil {
		t.Errorf("bex-only tool AdditionalProperties = %#v, want closed (false)", sch.AdditionalProperties)
	}
	if sch.Properties["reqSlice"].Type != "array" || len(sch.Properties["reqSlice"].Types) != 0 {
		t.Errorf("reqSlice = %+v, want type=array", sch.Properties["reqSlice"])
	}
	if sch.Properties["reqObj"].Type != "object" || len(sch.Properties["reqObj"].Types) != 0 {
		t.Errorf("reqObj = %+v, want type=object", sch.Properties["reqObj"])
	}
	if sch.Properties["optSlice"].Type != "array" || len(sch.Properties["optSlice"].Types) != 0 {
		t.Errorf("optSlice = %+v, want type=array", sch.Properties["optSlice"])
	}
	if sch.Properties["optPtr"].Type != "string" || len(sch.Properties["optPtr"].Types) != 0 {
		t.Errorf("optPtr = %+v, want type=string", sch.Properties["optPtr"])
	}

	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()

	for name, args := range map[string]map[string]any{
		"null slice":            {"reqSlice": nil, "reqObj": map[string]any{"name": "ok"}},
		"null object":           {"reqSlice": []string{"a"}, "reqObj": nil},
		"null optional slice":   {"reqSlice": []string{"a"}, "reqObj": map[string]any{"name": "ok"}, "optSlice": nil},
		"null optional pointer": {"reqSlice": []string{"a"}, "reqObj": map[string]any{"name": "ok"}, "optPtr": nil},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "bex_required_nullable_tool", Arguments: args})
		if err != nil {
			t.Fatalf("%s: protocol error: %v", name, err)
		}
		if !res.IsError {
			t.Errorf("%s: expected schema refusal, got success", name)
		}
	}
	if called != 0 {
		t.Errorf("handler called %d times on explicit null, want 0", called)
	}
}

// TestDropUndeclaredEnvVarKeys is w5/212 + w9/m797 (w31/515): a call to a tool
// sharing Render's name loses the keys its envVars entry schema does not
// declare, as Render's validate.EnvVars ignores them; an entry that is no
// object stays for the schema to refuse; and approve_blueprint.manualEnvVars
// is NEVER stripped, because Render's approve_blueprint explicitly refuses any
// unsupported field.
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
		{"approve_blueprint", `{"blueprintId":"b","manualEnvVars":[{"key":"A","value":"1","sync":false}]}`, ""},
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

// TestNullablePropsReadmitsNull is w2/m1037: a property a tool declares
// nullable advertises ["null", T] and accepts an explicit null, which no other
// property does.
func TestNullablePropsReadmitsNull(t *testing.T) {
	sch := mcputil.InputSchema[sampleSchemaArgs](mcputil.NullableProps("optFlag"))
	if got := sch.Properties["optFlag"].Types; !slices.Equal(got, []string{"null", "boolean"}) {
		t.Errorf("optFlag types = %v, want [null boolean]", got)
	}
	if sch.Properties["optSlice"].Type != "array" {
		t.Errorf("undeclared optSlice = %+v, want type=array", sch.Properties["optSlice"])
	}
	for name, fn := range map[string]func(){
		"unknown": func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.NullableProps("missing")) },
		"empty":   func() { mcputil.InputSchema[sampleSchemaArgs](mcputil.NullableProps()) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: NullableProps did not panic", name)
				}
			}()
			fn()
		}()
	}
}
