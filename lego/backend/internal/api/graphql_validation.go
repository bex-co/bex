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
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"sort"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/graphql-go/graphql/language/ast"
	"github.com/graphql-go/graphql/language/kinds"
	"github.com/graphql-go/graphql/language/location"
	"github.com/graphql-go/graphql/language/visitor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// runGraphQL is graphql.Do over the document the gates already parsed:
// graphql-go's validation, then execution (gqlutil.Execute). graphql.Do adds
// only schema extensions, which bex's schema has none of. The validation runs
// graphqlValidationRules, and the errors are located afterwards (see
// parseGraphQL).
func (s *Server) runGraphQL(ctx context.Context, body graphqlRequestBody, doc *ast.Document, parseErr error) *graphql.Result {
	return s.runGraphQLOn(ctx, s.schema, body, doc, parseErr)
}

// runGraphQLOn is runGraphQL against schema: the signed-out invite previews
// run their own (signed_out_invites.go).
func (s *Server) runGraphQLOn(ctx context.Context, schema graphql.Schema, body graphqlRequestBody, doc *ast.Document, parseErr error) *graphql.Result {
	rules := s.gqlValidationRules
	if rules == nil {
		rules = graphqlValidationRules
	}
	var result *graphql.Result
	if parseErr != nil {
		result = &graphql.Result{Errors: gqlerrors.FormatErrors(parseErr)}
	} else if v := graphql.ValidateDocument(&schema, doc, rules); !v.IsValid {
		result = &graphql.Result{Errors: v.Errors}
	} else if errs := graphqlArgumentErrors(schema, doc, body); len(errs) > 0 {
		result = &graphql.Result{Errors: errs}
	} else {
		// gqlutil.Execute puts in place the fields resolvers completed as
		// JSON themselves: a metric series' values (w22/130).
		result = gqlutil.Execute(graphql.ExecuteParams{
			Schema:        schema,
			AST:           doc,
			OperationName: body.OperationName,
			Args:          body.Variables,
			// One document is one API call: a read its fields share (a sandbox
			// group's listing, w1/m658) is made once (core.Memoized).
			Context: core.WithRequestMemo(ctx),
		})
	}
	locateGraphQLErrors(body.Query, result.Errors)
	return result
}

// graphqlArgumentErrors refuses the argument values graphql-go's validation
// admits and a resolver would misread, one check at a time.
func graphqlArgumentErrors(schema graphql.Schema, doc *ast.Document, body graphqlRequestBody) []gqlerrors.FormattedError {
	op := selectGraphQLOperation(operationDefinitions(doc), body.OperationName)
	if errs := scalarVariableErrors(schema, op, body.Variables); len(errs) > 0 {
		return errs
	}
	if errs := nullPartialUpdateErrors(doc, op, body.Variables); len(errs) > 0 {
		return errs
	}
	return nullListItemErrors(schema, doc, op, body.Variables)
}

// operationDefinitions is the document's operations, in order.
func operationDefinitions(doc *ast.Document) []*ast.OperationDefinition {
	var ops []*ast.OperationDefinition
	for _, def := range doc.Definitions {
		if op, ok := def.(*ast.OperationDefinition); ok {
			ops = append(ops, op)
		}
	}
	return ops
}

// fragmentDefinitions is the document's named fragments, by name.
func fragmentDefinitions(doc *ast.Document) map[string]*ast.FragmentDefinition {
	fragments := map[string]*ast.FragmentDefinition{}
	for _, def := range doc.Definitions {
		if f, ok := def.(*ast.FragmentDefinition); ok && f.Name != nil {
			fragments[f.Name.Value] = f
		}
	}
	return fragments
}

// graphqlPartialUpdateArgs names, for each partial-update mutation, the
// optional arguments whose absence means "leave it unchanged" and whose null
// REST and MCP refuse. graphql-go drops an argument given as null from
// p.Args, so a resolver reading them by pointer (gqlutil.StrPtr, BoolPtr,
// IntPtr) cannot tell null from an omission and would answer success
// (w2/122). Arguments that are legitimately nullable (ownerId, confirm,
// dryRun, filters) are not listed; TestGraphQLPartialUpdateArgsAreSchemaArguments
// holds each entry to the schema.
var graphqlPartialUpdateArgs = map[string][]string{
	"updateDisk":            {"name", "mountPath", "sizeGB"},
	"updateWebhookEndpoint": {"name", "url", "enabled"},
	// The member's own preferences: all three optional (w2/124).
	"updateBuildSource":          {"name"},
	"updateNotificationSettings": {"deployStarted", "deploySucceeded", "deployFailed"},
	// updateRegistryCredential's four fields are all optional; the dashboard
	// leaves a blank one out (w2/123).
	"updateRegistryCredential": {"name", "username", "authToken", "expiresAt"},
	// A null company name is refused, as REST and MCP refuse it (w2/125); a
	// null address or tax ID removes it, which the dashboard sends.
	"setWorkspaceBillingInfo": {"companyName"},
}

// graphqlPartialUpdateInputFields is graphqlPartialUpdateArgs for a partial
// update whose settings are fields of one input-object argument:
// mutation -> argument -> the fields whose null REST and MCP refuse (w2/123).
var graphqlPartialUpdateInputFields = map[string]map[string][]string{
	"updateOwnerNotificationSettings": {"input": {"emailEnabled", "notificationsToSend", "previewNotificationsEnabled"}},
	"updateSandboxGroupCredential":    {"input": {"domain", "enabled", "value"}},
}

// nullPartialUpdateErrors refuses a variable bound to null for a listed
// argument of a listed mutation, wherever in the operation (aliases,
// fragments) the mutation field sits.
func nullPartialUpdateErrors(doc *ast.Document, op *ast.OperationDefinition, vars map[string]any) []gqlerrors.FormattedError {
	if op == nil || op.Operation != ast.OperationTypeMutation {
		return nil
	}
	fragments := fragmentDefinitions(doc)
	var errs []gqlerrors.FormattedError
	visited := map[string]bool{}
	var walk func(set *ast.SelectionSet)
	walk = func(set *ast.SelectionSet) {
		if set == nil {
			return
		}
		for _, sel := range set.Selections {
			switch sel := sel.(type) {
			case *ast.Field:
				if sel.Name == nil {
					continue
				}
				for _, arg := range sel.Arguments {
					if arg.Name == nil {
						continue
					}
					if v, ok := arg.Value.(*ast.Variable); ok && v.Name != nil && slices.Contains(graphqlPartialUpdateArgs[sel.Name.Value], arg.Name.Value) {
						if value, given := vars[v.Name.Value]; given && value == nil {
							errs = append(errs, gqlerrors.FormatError(validationError(
								fmt.Sprintf(`Argument "%s" of "%s" cannot be null; omit it to leave it unchanged.`, arg.Name.Value, sel.Name.Value), arg)))
						}
					}
					for _, field := range nullInputFields(arg, graphqlPartialUpdateInputFields[sel.Name.Value][arg.Name.Value], vars) {
						errs = append(errs, gqlerrors.FormatError(validationError(
							fmt.Sprintf(`Field "%s" of argument "%s" of "%s" cannot be null; omit it to leave it unchanged.`, field, arg.Name.Value, sel.Name.Value), arg)))
					}
				}
			case *ast.InlineFragment:
				walk(sel.SelectionSet)
			case *ast.FragmentSpread:
				if sel.Name != nil && !visited[sel.Name.Value] {
					visited[sel.Name.Value] = true
					if f := fragments[sel.Name.Value]; f != nil {
						walk(f.SelectionSet)
					}
				}
			}
		}
	}
	walk(op.SelectionSet)
	return errs
}

// nullInputFields names the listed fields of an input-object argument that
// reach the resolver as null: a field bound to a null variable, or a null
// member of a variable that carries the whole object.
func nullInputFields(arg *ast.Argument, fields []string, vars map[string]any) []string {
	var out []string
	switch v := arg.Value.(type) {
	case *ast.ObjectValue:
		for _, f := range v.Fields {
			if bound, ok := f.Value.(*ast.Variable); ok && f.Name != nil && bound.Name != nil && slices.Contains(fields, f.Name.Value) {
				if value, given := vars[bound.Name.Value]; given && value == nil {
					out = append(out, f.Name.Value)
				}
			}
		}
	case *ast.Variable:
		if v.Name == nil {
			return nil
		}
		whole, _ := vars[v.Name.Value].(map[string]any)
		for _, name := range fields {
			if value, given := whole[name]; given && value == nil {
				out = append(out, name)
			}
		}
	}
	return out
}

// strictScalars holds the scalars whose variables bex reads more strictly than
// graphql-go does, each with the decoded JSON it takes. A literal in the
// document is already held to its type, but a variable is coerced: Boolean
// takes any string but "", "0" and "false" (and any number but 0) as true, so
// {enabled: "bogus"} enabled maintenance mode (w2/118); Int cuts a fraction
// off, so a disk grown to 1.5 GB answered success at 1 (w3-routine/326); Float
// takes true as 1; and String prints whatever it is given, so a disk was named
// "map[a:1]" (w3-routine/330). REST and MCP refuse them all.
var strictScalars = map[*graphql.Scalar]func(any) bool{
	graphql.Boolean: isA[bool],
	graphql.String:  isA[string],
	graphql.Float:   isA[float64],
	// 2.0 and 1e2 are whole. graphql-go refuses one outside 32 bits.
	graphql.Int: func(v any) bool { n, ok := v.(float64); return ok && n == math.Trunc(n) },
}

func isA[T any](v any) bool { _, ok := v.(T); return ok }

// scalarVariableErrors refuses a variable that reaches one of strictScalars
// with a value it does not take, in every argument and input field, through
// lists and input objects, without changing the schema. Null and a variable
// left out pass. As every refusal does, it names the place and what that
// takes, never the value (docs/ADR006-bex-api.md).
func scalarVariableErrors(schema graphql.Schema, op *ast.OperationDefinition, vars map[string]any) []gqlerrors.FormattedError {
	if op == nil {
		return nil
	}
	var errs []gqlerrors.FormattedError
	for _, def := range op.VariableDefinitions {
		if def == nil || def.Variable == nil || def.Variable.Name == nil {
			continue
		}
		name := def.Variable.Name.Value
		if reason := misreadScalar(graphqlInputType(&schema, def.Type), vars[name]); reason != "" {
			errs = append(errs, gqlerrors.FormatError(validationError(
				fmt.Sprintf("Variable \"$%s\" has an invalid value.\n%s", name, reason), def)))
		}
	}
	return errs
}

// misreadScalar is why v, a decoded JSON value of type t, holds a value one of
// strictScalars does not take, in graphql-go's words for a value it refuses
// itself (`In field "sizeGB": Expected type "Int".`); "" when it holds none.
func misreadScalar(t graphql.Input, v any) string {
	if v == nil {
		return ""
	}
	switch t := graphql.GetNullable(t).(type) {
	case *graphql.List:
		items, ok := v.([]any)
		if !ok {
			return misreadScalar(t.OfType, v)
		}
		for i, item := range items {
			if reason := misreadScalar(t.OfType, item); reason != "" {
				return fmt.Sprintf("In element #%d: %s", i+1, reason)
			}
		}
	case *graphql.Scalar:
		if takes := strictScalars[t]; takes != nil && !takes(v) {
			return fmt.Sprintf("Expected type %q.", t.Name())
		}
	case *graphql.InputObject:
		given, _ := v.(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(given)) {
			if field := t.Fields()[name]; field != nil {
				if reason := misreadScalar(field.Type, given[name]); reason != "" {
					return fmt.Sprintf("In field %q: %s", name, reason)
				}
			}
		}
	}
	return ""
}

// graphqlValidationRules is graphql-go's specified rule set with its two
// rules that suggest names replaced. For each unknown field or type name they
// compute an edit distance to every field of the parent type, or to every type
// in the schema, so their cost grew with the bytes of unknown names times the
// schema's: 2,000 unknown 25-character fields, which the cost gate admits,
// took two seconds, and one 10 KB type name most of one. The replacements
// report the same error without the "Did you mean" list.
var graphqlValidationRules = func() []graphql.ValidationRuleFn {
	replace := map[uintptr]graphql.ValidationRuleFn{
		reflect.ValueOf(graphql.FieldsOnCorrectTypeRule).Pointer(): fieldsOnCorrectTypeRule,
		reflect.ValueOf(graphql.KnownTypeNamesRule).Pointer():      knownTypeNamesRule,
	}
	rules := slices.Clone(graphql.SpecifiedRules)
	for i, rule := range rules {
		if r, ok := replace[reflect.ValueOf(rule).Pointer()]; ok {
			rules[i] = r
		}
	}
	return rules
}()

// fieldsOnCorrectTypeRule is graphql.FieldsOnCorrectTypeRule without its
// suggestions: a field its parent type does not define is refused.
func fieldsOnCorrectTypeRule(context *graphql.ValidationContext) *graphql.ValidationRuleInstance {
	return &graphql.ValidationRuleInstance{VisitorOpts: &visitor.VisitorOptions{
		KindFuncMap: map[string]visitor.NamedVisitFuncs{
			kinds.Field: {Kind: func(p visitor.VisitFuncParams) (string, any) {
				node, ok := p.Node.(*ast.Field)
				parent := context.ParentType()
				if !ok || parent == nil || reflect.ValueOf(parent).IsNil() || context.FieldDef() != nil {
					return visitor.ActionNoChange, nil
				}
				name := ""
				if node.Name != nil {
					name = node.Name.Value
				}
				context.ReportError(validationError(graphql.UndefinedFieldMessage(name, parent.Name(), nil, nil), node))
				return visitor.ActionNoChange, nil
			}},
		},
	}}
}

// knownTypeNamesRule is graphql.KnownTypeNamesRule without its suggestions:
// a type name the schema does not define is refused, outside type system
// definitions, which name types of their own.
func knownTypeNamesRule(context *graphql.ValidationContext) *graphql.ValidationRuleInstance {
	skip := visitor.NamedVisitFuncs{Kind: func(visitor.VisitFuncParams) (string, any) {
		return visitor.ActionSkip, nil
	}}
	return &graphql.ValidationRuleInstance{VisitorOpts: &visitor.VisitorOptions{
		KindFuncMap: map[string]visitor.NamedVisitFuncs{
			kinds.ObjectDefinition:      skip,
			kinds.InterfaceDefinition:   skip,
			kinds.UnionDefinition:       skip,
			kinds.InputObjectDefinition: skip,
			kinds.Named: {Kind: func(p visitor.VisitFuncParams) (string, any) {
				node, ok := p.Node.(*ast.Named)
				if !ok {
					return visitor.ActionNoChange, nil
				}
				name := ""
				if node.Name != nil {
					name = node.Name.Value
				}
				if context.Schema().Type(name) == nil {
					context.ReportError(validationError(fmt.Sprintf(`Unknown type "%s".`, name), node))
				}
				return visitor.ActionNoChange, nil
			}},
		},
	}}
}

// validationError is a validation error at node, as graphql-go builds one.
func validationError(message string, node ast.Node) error {
	return gqlerrors.NewError(message, []ast.Node{node}, "", nil, []int{}, nil)
}

// graphqlLineBreak is what graphql-go's location.GetLocation counts as a
// line break.
var graphqlLineBreak = regexp.MustCompile("\r\n|[\n\r]")

// locateGraphQLErrors gives each error location its line and column. The
// document was parsed without its source (parseGraphQL), so graphql-go left
// every location it computed from a node at line 1, column offset+1; this
// finds the document's line breaks once and computes what
// location.GetLocation would have, for every error. A location already on a
// later line is a syntax error's, located by the parser; one genuinely on line
// 1 maps to itself.
func locateGraphQLErrors(query string, errs []gqlerrors.FormattedError) {
	var breaks [][]int
	read := false
	for i := range errs {
		for j, loc := range errs[i].Locations {
			if loc.Line != 1 {
				continue
			}
			if !read {
				breaks, read = graphqlLineBreak.FindAllStringIndex(query, -1), true
			}
			offset := loc.Column - 1
			line := sort.Search(len(breaks), func(k int) bool { return breaks[k][0] >= offset })
			if line > 0 {
				errs[i].Locations[j] = location.SourceLocation{Line: line + 1, Column: offset + 1 - breaks[line-1][1]}
			}
		}
	}
}
