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
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/language/ast"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The API boundary refuses a request string no store can hold — invalid UTF-8
// or a NUL — before any resolver, handler, authorization check or store sees it
// (w4/519). Route by route those strings reached a Postgres bind or an OpenFGA
// check and came back as a 500, INTERNAL or "authorization service
// unavailable"; one check where arguments are read closes the class, including
// for fields not yet written. Stores keep their own textBindable guards for
// callers that do not come through here. A secret file's contents are the one
// exception: they may hold a NUL (w4/814, below).

// withValidQueryText answers a REST request whose query string carries such a
// parameter name or value with 400 INVALID_TEXT naming the parameter. A query
// with a malformed pair ('%zz', a ';') is still checked: url.ParseQuery returns
// every well-formed pair beside its error, and those are exactly the pairs
// r.URL.Query() hands the route. A read whose query the REST gate decodes
// further has what that yields checked there (decodeFilterQuery).
func withValidQueryText(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, bad := invalidQueryText(r.URL.RawQuery); bad {
			core.WriteErr(w, core.NewInvalidTextError("query parameter"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func invalidQueryText(rawQuery string) (string, bool) {
	if rawQuery == "" {
		return "", false
	}
	values, _ := url.ParseQuery(rawQuery)
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !core.ValidText(name) {
			return strings.ToValidUTF8(strings.ReplaceAll(name, "\x00", ""), ""), true
		}
		for _, v := range values[name] {
			if !core.ValidText(v) {
				return name, true
			}
		}
	}
	return "", false
}

// A secret file's contents may hold a NUL, and only those strings may (w4/814).
// A file is bytes, and Render takes one that holds NUL: its Upload files reads
// a file with readAsText, which keeps U+0000, and its form gives a file's
// contents no rule where a variable's value has "Value cannot contain null
// bytes"; its CLI's --secret-file sends a file's bytes unchanged; and its
// server saves an uploaded PKCS#12 keystore, whose DER encoding holds NUL bytes,
// as a corrupted file rather than refusing it (feedback.render.com "Support
// for secret binary files", 2025-12-04). The contents never reach a Postgres
// bind: OpenBao and the files Secret keep the bytes, as REST, whose bodies this
// boundary does not read, always stored them. So the boundary takes a NUL in
// exactly the positions that carry a file's contents, and still requires valid
// UTF-8 there.

// secretFileContentGraphQL lists the GraphQL input fields ("Type.field") and
// root field arguments ("field.argument") that carry a secret file's contents.
// TestSecretFileContentPositions fails when the schema gains a content field
// this list does not classify.
var secretFileContentGraphQL = map[string]bool{
	"SecretFileInput.content":                 true, // createService, createBuildSource
	"EnvGroupSecretFileInput.content":         true, // createEnvGroup
	"EnvGroupSecretFilePatchInput.content":    true, // patchEnvGroupEnvironment
	"EnvironmentSecretFilePatchInput.content": true, // patchServiceEnvironment, a build source's too
	"setSecretFile.content":                   true,
	"setEnvGroupSecretFile.content":           true,
}

// secretFileContentTools are the MCP tools whose top-level content argument is
// a secret file's contents. Every tool's secretFiles argument holds files, so
// the content of each of its items is one too.
var secretFileContentTools = map[string]bool{
	"set_secret_file":           true,
	"set_env_group_secret_file": true,
}

// validFileValue is the rule for a secret file's contents: valid UTF-8, NUL
// included. A value that is not a string is held to the general rule.
func validFileValue(v any) bool {
	if s, ok := v.(string); ok {
		return utf8.ValidString(s)
	}
	return validTextValue(v)
}

// invalidGraphQLText names the first argument literal or variable of a parsed
// document whose string value is not core.ValidText, walking lists and input
// objects, directives, variable defaults and fragments. A string in a secret
// file's contents is held to validFileValue instead: a literal written there, a
// variable used only there, and the content field of an input object a
// variable's declared type reads.
func invalidGraphQLText(schema *graphql.Schema, fragments map[string]*ast.FragmentDefinition, ops []*ast.OperationDefinition, variables map[string]any) (string, bool) {
	files := readGraphQLFileContent(schema, fragments, ops)
	names := make([]string, 0, len(variables))
	for name := range variables {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !core.ValidText(name) || !files.validVariable(name, variables[name]) {
			return "$" + name, true
		}
	}
	for name, v := range graphqlWrittenValues(fragments, ops) {
		if !validTextLiteral(v, files.literals) {
			return name, true
		}
	}
	return "", false
}

// graphqlFileContent is what a document carries where a secret file's
// contents go: the string literals written there, the variables used there and
// nowhere else, and each variable's declared type (nil when operations declare
// it differently).
type graphqlFileContent struct {
	literals  map[*ast.StringValue]bool
	variables map[string]bool
	types     map[string]graphql.Input
}

func readGraphQLFileContent(schema *graphql.Schema, fragments map[string]*ast.FragmentDefinition, ops []*ast.OperationDefinition) graphqlFileContent {
	files := graphqlFileContent{literals: map[*ast.StringValue]bool{}, variables: map[string]bool{}, types: map[string]graphql.Input{}}
	declared, conflicting := map[string]string{}, map[string]bool{}
	for _, op := range ops {
		for _, def := range op.VariableDefinitions {
			if def == nil || def.Variable == nil || def.Variable.Name == nil {
				continue
			}
			name, t := def.Variable.Name.Value, graphqlInputType(schema, def.Type)
			key := "?"
			if t != nil {
				key = t.String()
			}
			if prev, seen := declared[name]; seen && prev != key {
				conflicting[name] = true
			}
			declared[name] = key
			files.types[name] = t
		}
	}
	for name := range conflicting {
		files.types[name] = nil
	}
	inFile := map[*ast.Variable]bool{}
	for _, op := range ops {
		root := schema.QueryType()
		if op.Operation == gqlTypeMutation {
			root = schema.MutationType()
		}
		if root == nil {
			continue
		}
		var fields []*ast.Field
		collectGraphQLTopLevelFields(op.SelectionSet, fragments, map[string]bool{}, &fields)
		for _, f := range fields {
			def := root.Fields()[f.Name.Value]
			if def == nil {
				continue
			}
			for _, a := range f.Arguments {
				if a.Name == nil {
					continue
				}
				for _, arg := range def.Args {
					if arg.Name() == a.Name.Value {
						files.mark(a.Value, arg.Type, secretFileContentGraphQL[f.Name.Value+"."+arg.Name()], inFile)
					}
				}
			}
		}
	}
	// A variable is file content only when every use of it is.
	elsewhere := map[string]bool{}
	for _, v := range graphqlWrittenValues(fragments, ops) {
		graphqlVariableUses(v, func(use *ast.Variable) {
			if !inFile[use] {
				elsewhere[use.Name.Value] = true
			}
		})
	}
	for use := range inFile {
		if !elsewhere[use.Name.Value] {
			files.variables[use.Name.Value] = true
		}
	}
	return files
}

func (files graphqlFileContent) validVariable(name string, v any) bool {
	if files.variables[name] {
		return validFileValue(v)
	}
	return validTypedTextValue(v, files.types[name])
}

// mark records the literals and variable uses of v, an argument value of type
// t, that sit where a secret file's contents go; file says v itself does.
func (files graphqlFileContent) mark(v ast.Value, t graphql.Input, file bool, inFile map[*ast.Variable]bool) {
	switch v := v.(type) {
	case *ast.StringValue:
		if file {
			files.literals[v] = true
		}
	case *ast.Variable:
		if file && v.Name != nil {
			inFile[v] = true
		}
	case *ast.ListValue:
		for _, item := range v.Values {
			files.mark(item, graphqlListItemType(t), file, inFile)
		}
	case *ast.ObjectValue:
		object, _ := graphql.GetNamed(t).(*graphql.InputObject)
		if object == nil {
			return
		}
		for _, f := range v.Fields {
			if f.Name == nil {
				continue
			}
			if field := object.Fields()[f.Name.Value]; field != nil {
				files.mark(f.Value, field.Type, secretFileContentGraphQL[object.Name()+"."+f.Name.Value], inFile)
			}
		}
	}
}

// graphqlVariableUses calls use for every variable written inside v.
func graphqlVariableUses(v ast.Value, use func(*ast.Variable)) {
	switch v := v.(type) {
	case *ast.Variable:
		if v.Name != nil {
			use(v)
		}
	case *ast.ListValue:
		for _, item := range v.Values {
			graphqlVariableUses(item, use)
		}
	case *ast.ObjectValue:
		for _, f := range v.Fields {
			graphqlVariableUses(f.Value, use)
		}
	}
}

// graphqlInputType is the schema type a variable definition declares, nil
// when it names no input type.
func graphqlInputType(schema *graphql.Schema, t ast.Type) graphql.Input {
	switch t := t.(type) {
	case *ast.Named:
		if t.Name == nil {
			return nil
		}
		in, _ := schema.Type(t.Name.Value).(graphql.Input)
		return in
	case *ast.List:
		if inner := graphqlInputType(schema, t.Type); inner != nil {
			return graphql.NewList(inner)
		}
	case *ast.NonNull:
		if inner := graphqlInputType(schema, t.Type); inner != nil {
			return graphql.NewNonNull(inner)
		}
	}
	return nil
}

// graphqlListItemType is the type of a list's items; a value that is not a
// list keeps its own type, as input coercion reads one value as a list of one.
func graphqlListItemType(t graphql.Input) graphql.Input {
	if list, ok := graphql.GetNullable(t).(*graphql.List); ok {
		return list.OfType
	}
	return t
}

// validTextLiteral holds every string literal in v to core.ValidText, except
// those written where a secret file's contents go.
func validTextLiteral(v ast.Value, files map[*ast.StringValue]bool) bool {
	switch v := v.(type) {
	case *ast.StringValue:
		if files[v] {
			return utf8.ValidString(v.Value)
		}
		return core.ValidText(v.Value)
	case *ast.ListValue:
		return !slices.ContainsFunc(v.Values, func(item ast.Value) bool { return !validTextLiteral(item, files) })
	case *ast.ObjectValue:
		for _, f := range v.Fields {
			if !validTextLiteral(f.Value, files) {
				return false
			}
		}
	}
	return true
}

// validTypedTextValue is validTextValue for a variable of input type t: the
// content field of a secret-file input object is held to validFileValue.
func validTypedTextValue(v any, t graphql.Input) bool {
	switch v := v.(type) {
	case []any:
		item := graphqlListItemType(t)
		return !slices.ContainsFunc(v, func(e any) bool { return !validTypedTextValue(e, item) })
	case map[string]any:
		object, _ := graphql.GetNamed(t).(*graphql.InputObject)
		for k, e := range v {
			if !core.ValidText(k) {
				return false
			}
			var field *graphql.InputObjectField
			if object != nil {
				field = object.Fields()[k]
			}
			switch {
			case field == nil:
				if !validTextValue(e) {
					return false
				}
			case secretFileContentGraphQL[object.Name()+"."+k]:
				if !validFileValue(e) {
					return false
				}
			default:
				if !validTypedTextValue(e, field.Type) {
					return false
				}
			}
		}
		return true
	}
	return validTextValue(v)
}

func validTextValue(v any) bool {
	switch v := v.(type) {
	case string:
		return core.ValidText(v)
	case []any:
		return !slices.ContainsFunc(v, func(item any) bool { return !validTextValue(item) })
	case map[string]any:
		for k, item := range v {
			if !core.ValidText(k) || !validTextValue(item) {
				return false
			}
		}
	}
	return true
}

// invalidMCPText names the first top-level argument of a call to tool whose
// string content (nested lists and objects included) is not core.ValidText; a
// secret file's contents are held to validFileValue. Arguments that do not
// decode are left to the tool's own decoding error.
func invalidMCPText(tool string, raw json.RawMessage) (string, bool) {
	var args map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &args) != nil {
		return "", false
	}
	names := make([]string, 0, len(args))
	for name := range args {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !core.ValidText(name) || !validMCPArgument(tool, name, args[name]) {
			return strings.ToValidUTF8(strings.ReplaceAll(name, "\x00", ""), ""), true
		}
	}
	return "", false
}

func validMCPArgument(tool, name string, v any) bool {
	switch {
	case name == "content" && secretFileContentTools[tool]:
		return validFileValue(v)
	case name == "secretFiles":
		files, ok := v.([]any)
		if !ok {
			break
		}
		for _, file := range files {
			fields, ok := file.(map[string]any)
			if !ok {
				if !validTextValue(file) {
					return false
				}
				continue
			}
			for k, e := range fields {
				valid := validTextValue
				if k == "content" {
					valid = validFileValue
				}
				if !core.ValidText(k) || !valid(e) {
					return false
				}
			}
		}
		return true
	}
	return validTextValue(v)
}
