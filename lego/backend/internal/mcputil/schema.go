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
	"maps"
	"reflect"
	"slices"
	"strings"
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
	narrowAllNullable(schema)
	for _, opt := range opts {
		opt(schema)
	}
	return schema
}

// narrowNullable narrows a 2-element ["null", T] (or [T, "null"]) type union
// to the single non-null type T, returning true when the schema changed.
func narrowNullable(prop *jsonschema.Schema) bool {
	if prop == nil || len(prop.Types) != 2 {
		return false
	}
	switch {
	case prop.Types[0] == "null" && prop.Types[1] != "null":
		prop.Type = prop.Types[1]
		prop.Types = nil
		return true
	case prop.Types[1] == "null" && prop.Types[0] != "null":
		prop.Type = prop.Types[0]
		prop.Types = nil
		return true
	default:
		return false
	}
}

// narrowAllNullable strips "null" from every property's 2-element ["null", T]
// type union anywhere in schema (root, nested objects, array items, and $defs),
// returning true when any property was narrowed. google/jsonschema-go infers
// ["null", "array"] / ["null", "object"] for Go slices and pointers, which
// otherwise lets an explicit JSON null pass validation and decode as omitted.
// Render's tools pin types no shared argument nullable, so every property is
// non-null unless its tool declares it nullable (NullableEnvVarValue,
// NullableSecretFileContent), which InputSchema applies after this default.
func narrowAllNullable(schema *jsonschema.Schema) bool {
	return narrowAllNullableSeen(schema, map[*jsonschema.Schema]bool{})
}

func narrowAllNullableSeen(s *jsonschema.Schema, seen map[*jsonschema.Schema]bool) bool {
	if s == nil || seen[s] {
		return false
	}
	seen[s] = true
	changed := false
	for _, prop := range s.Properties {
		if narrowNullable(prop) {
			changed = true
		}
		if narrowAllNullableSeen(prop, seen) {
			changed = true
		}
	}
	if narrowAllNullableSeen(s.Items, seen) {
		changed = true
	}
	for _, def := range s.Defs {
		if narrowAllNullableSeen(def, seen) {
			changed = true
		}
	}
	return changed
}

// PropEnum sets a JSON Schema "enum" constraint on property name, or on each
// item of a list. When the field was inferred from a nullable *string pointer
// (["null", "string"]), the type is narrowed to "string" so the advertised type
// agrees with the enum.
func PropEnum(name string, values ...string) SchemaOption {
	return func(s *jsonschema.Schema) {
		if len(values) == 0 {
			panic(fmt.Sprintf("mcputil.PropEnum(%q): empty enum", name))
		}
		prop := mustProperty(s, name)
		if prop.Items != nil {
			prop = prop.Items
		}
		setStringEnum(prop, values)
	}
}

// PropItemEnum sets a JSON Schema "enum" constraint on property itemProp of an
// array property's items object schema.
func PropItemEnum(arrayProp, itemProp string, values ...string) SchemaOption {
	return func(s *jsonschema.Schema) {
		if len(values) == 0 {
			panic(fmt.Sprintf("mcputil.PropItemEnum(%q, %q): empty enum", arrayProp, itemProp))
		}
		arr := mustProperty(s, arrayProp)
		if arr.Items == nil {
			panic(fmt.Sprintf("mcputil.PropItemEnum(%q, %q): property has no items schema", arrayProp, itemProp))
		}
		setStringEnum(mustProperty(arr.Items, itemProp), values)
	}
}

// OmitProps leaves optional top-level properties out of the schema: an
// argument its struct shares with another tool and this one always refuses. A
// closed schema then refuses it like any argument the tool does not have.
func OmitProps(names ...string) SchemaOption {
	return func(s *jsonschema.Schema) {
		for _, name := range names {
			mustProperty(s, name)
			delete(s.Properties, name)
		}
	}
}

func setStringEnum(prop *jsonschema.Schema, values []string) {
	enum := make([]any, len(values))
	for i, v := range values {
		enum[i] = v
	}
	prop.Enum = enum
	if slices.Contains(prop.Types, "string") {
		narrowNullable(prop)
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

// NullableProps re-admits an explicit JSON null on each named property, which
// InputSchema otherwise refuses on every property (["null", T] is narrowed to
// T). Declare one only where the tool's reference handler treats null as
// omitted (render-mcp-server's envVars on the compute create tools, w9/m797),
// and record the divergence beside the pin's argument type. A name may be a
// dotted path into nested objects ("agentConfig.githubCli").
func NullableProps(names ...string) SchemaOption {
	return func(s *jsonschema.Schema) {
		if len(names) == 0 {
			panic("mcputil.NullableProps: empty property list")
		}
		for _, name := range names {
			prop := s
			for _, part := range strings.Split(name, ".") {
				prop = mustProperty(prop, part)
			}
			if prop.Type == "" || prop.Type == "null" {
				panic(fmt.Sprintf("mcputil.NullableProps(%q): property has no single type to widen", name))
			}
			prop.Type, prop.Types = "", []string{"null", prop.Type}
		}
	}
}

// NullableEnvVarValue lets each item of the env-var list property also send
// `"value": null`, which the entry decoders read as no value
// (core.UnmarshalPresence): `{value: null, generateValue: true}` generates and
// `{value: null, delete: true}` deletes, as on REST and GraphQL, while a null
// value alone is still ENVIRONMENT_VALUE_INPUT_INVALID (w33/m803).
func NullableEnvVarValue(list string) SchemaOption {
	return func(s *jsonschema.Schema) {
		items := mustProperty(s, list).Items
		if items == nil {
			panic(fmt.Sprintf("mcputil.NullableEnvVarValue(%q): not a list of objects", list))
		}
		value := mustProperty(items, "value")
		if value.Type != "string" {
			panic(fmt.Sprintf("mcputil.NullableEnvVarValue(%q): value is not a string", list))
		}
		value.Type, value.Types = "", []string{"null", "string"}
	}
}

// NullableProperty lets the named top-level properties also send null, which
// the tool's handler reads as an omission (a pointer argument): an update whose
// omitted part is removed (update_billing_info's address and taxId, as on REST
// and GraphQL, w2/125).
func NullableProperty(names ...string) SchemaOption {
	return func(s *jsonschema.Schema) {
		for _, name := range names {
			prop := mustProperty(s, name)
			if prop.Type == "" {
				panic(fmt.Sprintf("mcputil.NullableProperty(%q): property has no single type", name))
			}
			prop.Type, prop.Types = "", []string{"null", prop.Type}
		}
	}
}

// NullableSecretFileContent is NullableEnvVarValue's twin for the secret-file
// list: each item may send `"content": null` beside `delete: true` or
// `fromName`, as REST and GraphQL accept; a null content alone is still
// core.InvalidSecretFileContentInput (w2/m1036).
func NullableSecretFileContent(list string) SchemaOption {
	return func(s *jsonschema.Schema) {
		items := mustProperty(s, list).Items
		if items == nil {
			panic(fmt.Sprintf("mcputil.NullableSecretFileContent(%q): not a list of objects", list))
		}
		content := mustProperty(items, "content")
		if content.Type != "string" {
			panic(fmt.Sprintf("mcputil.NullableSecretFileContent(%q): content is not a string", list))
		}
		content.Type, content.Types = "", []string{"null", "string"}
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

// prepareInputSchema normalizes a tool's input schema at registration time:
//   - Every slice/pointer property is narrowed from ["null", T] to T
//     (w9/m797 / w31/406, w2/m1037) so explicit null never bypasses validation.
//   - For tools sharing a name with Render's MCP server (w5/211), the top level
//     is left open (AdditionalProperties = nil) because Render's server checks
//     no input schema and ignores unknown top-level keys, while nested objects
//     keep the closed schema their Go types infer and bex-only tools keep
//     refusing unknown arguments.
func prepareInputSchema[In any](t *mcp.Tool) {
	if !renderOpenTops()[t.Name] {
		if t.InputSchema == nil {
			if narrowed := inferredInput(t.Name, reflect.TypeFor[In](), false); narrowed != nil {
				t.InputSchema = narrowed
			}
		}
		return
	}
	switch schema := t.InputSchema.(type) {
	case nil:
		if open := inferredInput(t.Name, reflect.TypeFor[In](), true); open != nil {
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
	if schema, ok := t.InputSchema.(*jsonschema.Schema); ok {
		recordRenderEntryKeys(t.Name, schema)
	}
}

// renderEnvVarKeys is, per tool sharing Render's name, the keys its envVars
// entry schema declares (w5/212). Only envVars belongs here: Render's
// validate.EnvVars (pkg/validate/params.go) reads key/value and ignores extra
// keys, whereas approve_blueprint's manualEnvVars reader (pkg/blueprint/approve.go)
// explicitly refuses any unsupported field.
var renderEnvVarKeys sync.Map // tool name → []string declared envVars item keys

// recordRenderEntryKeys remembers the keys the envVars entry schema declares on
// a tool sharing Render's name.
func recordRenderEntryKeys(tool string, schema *jsonschema.Schema) {
	entry := schema.Properties["envVars"]
	if entry == nil || entry.Items == nil {
		return
	}
	renderEnvVarKeys.Store(tool, slices.Collect(maps.Keys(entry.Items.Properties)))
}

// DropUndeclaredEnvVarKeys returns a call's arguments with every envVars entry
// reduced to the keys the tool's entry schema declares, and true, when the tool
// shares Render's name and an entry carried another key; otherwise args and
// false. Render's server advertises its envVars entries closed but checks no
// input schema, and its reader (render-mcp-server pkg/validate/params.go EnvVars)
// takes an entry's key and value and ignores the rest, so an entry with an extra
// key sets its variable there (w5/212). The SDK refuses the whole call over that
// key before the handler runs, and tools/list must keep advertising the closed
// entry, so the key goes before the SDK sees the call.
// An entry that is not an object is left for the schema to refuse, which
// renderArgumentRefusal answers in Render's words. bex's generateValue is
// declared on the create tools' entries, so it stays.
func DropUndeclaredEnvVarKeys(tool string, args json.RawMessage) (json.RawMessage, bool) {
	declared, ok := renderEnvVarKeys.Load(tool)
	if !ok {
		return args, false
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(args, &top) != nil {
		return args, false
	}
	if !dropUndeclaredListKeys(top, "envVars", declared.([]string)) {
		return args, false
	}
	out, _ := json.Marshal(top) // re-encoding decoded JSON values cannot fail
	return out, true
}

// dropUndeclaredListKeys reduces every object entry of top[prop] to declared,
// reporting whether any entry lost a key. A list that is no array, and an
// entry that is no object, stay for the schema to refuse.
func dropUndeclaredListKeys(top map[string]json.RawMessage, prop string, declared []string) bool {
	rawList, ok := top[prop]
	if !ok {
		return false
	}
	var entries []json.RawMessage
	if json.Unmarshal(rawList, &entries) != nil {
		return false
	}
	dropped := false
	for i, raw := range entries {
		var entry map[string]json.RawMessage
		if json.Unmarshal(raw, &entry) != nil || entry == nil {
			continue
		}
		n := len(entry)
		maps.DeleteFunc(entry, func(key string, _ json.RawMessage) bool { return !slices.Contains(declared, key) })
		if len(entry) == n {
			continue
		}
		entries[i], _ = json.Marshal(entry) // re-encoding decoded JSON values cannot fail
		dropped = true
	}
	if !dropped {
		return false
	}
	top[prop], _ = json.Marshal(entries)
	return true
}

type inferredInputKey struct {
	rt   reflect.Type
	open bool
}

// inferredInputs memoizes inferred schemas per (argument type, open-top-level),
// so every server a process builds hands the SDK the same schema, which its
// SchemaCache then resolves once (w5/107).
var inferredInputs sync.Map // inferredInputKey → *jsonschema.Schema (nil when unchanged closed)

// inferredInput infers the JSON Schema for an argument struct and narrows any
// required nullable properties. When open is true (shared Render tools), the
// top level is opened (AdditionalProperties = nil); when open is false
// (bex-only tools), nil is returned if narrowing changed nothing so the SDK
// infers and caches the closed schema itself.
func inferredInput(tool string, rt reflect.Type, open bool) *jsonschema.Schema {
	if rt.Kind() == reflect.Pointer {
		rt = rt.Elem()
	}
	if rt.Kind() != reflect.Struct {
		return nil
	}
	key := inferredInputKey{rt: rt, open: open}
	if cached, ok := inferredInputs.Load(key); ok {
		return cached.(*jsonschema.Schema)
	}
	schema, err := jsonschema.ForType(rt, &jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Errorf("mcputil.AddTool %q: input schema: %w", tool, err)) // as mcp.AddTool fails a schema it cannot infer
	}
	changed := narrowAllNullable(schema)
	if open {
		schema.AdditionalProperties = nil
	} else if !changed {
		schema = nil
	}
	cached, _ := inferredInputs.LoadOrStore(key, schema)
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
