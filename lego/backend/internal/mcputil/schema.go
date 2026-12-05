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

package mcputil

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/api/openapi"
)

// SchemaOption adjusts a property on an inferred MCP input schema.
type SchemaOption func(*jsonschema.Schema)

// InputSchema infers the JSON Schema for In using google/jsonschema-go (the
// same engine mcp.AddTool uses) and applies each SchemaOption. It panics on
// inference failure or unknown property names, matching mcp.AddTool's
// registration-time fail-fast behavior.
func InputSchema[In any](opts ...SchemaOption) *jsonschema.Schema {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(fmt.Errorf("mcputil.InputSchema: %w", err))
	}
	for _, opt := range opts {
		opt(schema)
	}
	return schema
}

// PropEnum sets a JSON Schema "enum" constraint on property name. When the
// field was inferred from a nullable *string pointer (["null", "string"]), the
// type is narrowed to "string" so the advertised type agrees with the enum.
func PropEnum(name string, values ...string) SchemaOption {
	return func(s *jsonschema.Schema) {
		if len(values) == 0 {
			panic(fmt.Sprintf("mcputil.PropEnum(%q): empty enum", name))
		}
		prop := mustProperty(s, name)
		enum := make([]any, len(values))
		for i, v := range values {
			enum[i] = v
		}
		prop.Enum = enum
		if len(prop.Types) == 2 && slices.Contains(prop.Types, "null") && slices.Contains(prop.Types, "string") {
			prop.Type = "string"
			prop.Types = nil
		}
	}
}

// PropTypes sets an explicit JSON Schema "type" (or union type list) on
// property name, replacing the untyped {} schema jsonschema-go infers for an
// any-typed field.
func PropTypes(name string, types ...string) SchemaOption {
	return func(s *jsonschema.Schema) {
		if len(types) == 0 {
			panic(fmt.Sprintf("mcputil.PropTypes(%q): empty types", name))
		}
		prop := mustProperty(s, name)
		if len(types) == 1 {
			prop.Type = types[0]
			prop.Types = nil
			return
		}
		prop.Type = ""
		prop.Types = append([]string(nil), types...)
	}
}

// MergeEnums merges one or more string slices into a sorted, deduplicated slice.
func MergeEnums(sets ...[]string) []string {
	var merged []string
	for _, set := range sets {
		merged = append(merged, set...)
	}
	slices.Sort(merged)
	return slices.Compact(merged)
}

func mustProperty(s *jsonschema.Schema, name string) *jsonschema.Schema {
	if s == nil || s.Properties == nil {
		panic(fmt.Sprintf("mcputil: schema has no properties (looking for %q)", name))
	}
	prop, ok := s.Properties[name]
	if !ok || prop == nil {
		panic(fmt.Sprintf("mcputil: schema has no property %q", name))
	}
	return prop
}

// openRenderInput leaves the top level of a tool's input schema open when the
// tool shares its name with one Render's MCP server registers (w5/211).
// Render's server (render-mcp-server cmd/server.go, on mark3labs/mcp-go)
// enables neither WithInputSchemaValidation nor WithStrictInputSchemaDefault,
// so its tools/list advertises no top-level additionalProperties and each
// handler reads the arguments it knows and ignores the rest: list_services
// with a limit lists the services. jsonschema-go closes every struct it
// infers, and the SDK refuses the whole call over an unknown key before the
// handler runs, so an agent written against Render failed on bex. Only the top
// level opens: a nested object keeps the schema its Go type infers, as Render
// advertises its envVars and manualEnvVars items closed, and a bex-only tool
// keeps refusing an argument it does not declare.
func openRenderInput[In any](t *mcp.Tool) {
	if !renderOpenTops()[t.Name] {
		return
	}
	switch schema := t.InputSchema.(type) {
	case nil:
		if open := openInferredInput(t.Name, reflect.TypeFor[In]()); open != nil {
			t.InputSchema = open
		}
	case *jsonschema.Schema:
		if schema.AdditionalProperties != nil {
			open := *schema
			open.AdditionalProperties = nil
			t.InputSchema = &open
		}
	default:
		panic(fmt.Sprintf("mcputil.AddTool %q: input schema %T is not a *jsonschema.Schema", t.Name, schema))
	}
}

// openInputs memoizes openInferredInput per argument type, so every server a
// process builds hands the SDK the same schema, which its SchemaCache then
// resolves once (w5/107).
var openInputs sync.Map // reflect.Type → *jsonschema.Schema

// openInferredInput is the input schema the SDK would infer for an argument
// struct, top level open; nil for any other type, which the SDK already
// infers open.
func openInferredInput(tool string, rt reflect.Type) *jsonschema.Schema {
	if rt.Kind() == reflect.Pointer {
		rt = rt.Elem()
	}
	if rt.Kind() != reflect.Struct {
		return nil
	}
	if cached, ok := openInputs.Load(rt); ok {
		return cached.(*jsonschema.Schema)
	}
	schema, err := jsonschema.ForType(rt, &jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Errorf("mcputil.AddTool %q: input schema: %w", tool, err)) // as mcp.AddTool fails a schema it cannot infer
	}
	schema.AdditionalProperties = nil
	cached, _ := openInputs.LoadOrStore(rt, schema)
	return cached.(*jsonschema.Schema)
}

// renderOpenTops is true for each tool the Render MCP pin lists whose input
// schema upstream does not close at the top level: every tool, at the pin,
// since the capture records additionalProperties only where upstream's
// tools/list advertises it.
var renderOpenTops = sync.OnceValue(func() map[string]bool {
	var pin struct {
		Tools []struct {
			Name                 string          `json:"name"`
			AdditionalProperties json.RawMessage `json:"additionalProperties"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(openapi.RenderMCPTools, &pin); err != nil || len(pin.Tools) == 0 {
		panic(fmt.Sprintf("mcputil: read the Render MCP tool pin: %d tools, %v", len(pin.Tools), err))
	}
	open := make(map[string]bool, len(pin.Tools))
	for _, tool := range pin.Tools {
		open[tool.Name] = !bytes.Equal(bytes.TrimSpace(tool.AdditionalProperties), []byte("false"))
	}
	return open
})
