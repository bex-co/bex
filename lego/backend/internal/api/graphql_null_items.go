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
	"fmt"
	"maps"
	"slices"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/graphql-go/graphql/language/ast"
)

// nullListItemErrors refuses a null inside a list argument, naming the
// argument and the item's index, as REST and MCP refuse it. A resolver reads a
// list by its items' Go type and skips a null, so setServiceIpAllowList
// {cidrs: [null]} replaced the list with an empty one and answered success
// (w34-routine/579), and a filter that lost its only value read everything.
// Declaring the items non-null would refuse it too, but also every document
// that declares its variable as [String], which the dashboard's do.
//
// It reads every argument of every field op reaches, through fragments, lists
// and input objects. A list inside a JSON scalar is the caller's data and may
// hold null.
func nullListItemErrors(schema graphql.Schema, doc *ast.Document, op *ast.OperationDefinition, vars map[string]any) []gqlerrors.FormattedError {
	if op == nil {
		return nil
	}
	n := nullListItems{
		schema:    schema,
		fragments: fragmentDefinitions(doc),
		visited:   map[string]bool{},
		vars:      vars,
		nullable:  map[string]bool{},
		inVars:    map[string]string{},
	}
	for _, def := range op.VariableDefinitions {
		if def == nil || def.Variable == nil || def.Variable.Name == nil {
			continue
		}
		_, required := def.Type.(*ast.NonNull)
		n.nullable[def.Variable.Name.Value] = !required && def.DefaultValue == nil
	}
	root := schema.QueryType()
	if op.Operation == ast.OperationTypeMutation {
		root = schema.MutationType()
	}
	n.selections(root, op.SelectionSet)
	return n.errs
}

type nullListItems struct {
	schema    graphql.Schema
	fragments map[string]*ast.FragmentDefinition
	visited   map[string]bool // fragments already read
	vars      map[string]any
	nullable  map[string]bool   // variables neither required nor given a default
	inVars    map[string]string // each variable read so far: its null item's path, "" for none
	errs      []gqlerrors.FormattedError
}

// selections reads the arguments of every field set selects on parent.
func (n *nullListItems) selections(parent any, set *ast.SelectionSet) {
	if set == nil {
		return
	}
	for _, sel := range set.Selections {
		switch sel := sel.(type) {
		case *ast.Field:
			def := graphqlFieldOn(parent, sel)
			if def == nil {
				continue
			}
			n.arguments(def, sel)
			n.selections(graphql.GetNamed(def.Type), sel.SelectionSet)
		case *ast.InlineFragment:
			on := parent
			if sel.TypeCondition != nil && sel.TypeCondition.Name != nil {
				on = n.schema.Type(sel.TypeCondition.Name.Value)
			}
			n.selections(on, sel.SelectionSet)
		case *ast.FragmentSpread:
			if sel.Name == nil || n.visited[sel.Name.Value] {
				continue
			}
			n.visited[sel.Name.Value] = true
			if f := n.fragments[sel.Name.Value]; f != nil && f.TypeCondition != nil && f.TypeCondition.Name != nil {
				n.selections(n.schema.Type(f.TypeCondition.Name.Value), f.SelectionSet)
			}
		}
	}
}

// graphqlFieldOn is field's definition on parent, nil when parent has no such
// field (__typename and introspection, whose arguments hold no list).
func graphqlFieldOn(parent any, field *ast.Field) *graphql.FieldDefinition {
	if field.Name == nil {
		return nil
	}
	switch parent := parent.(type) {
	case *graphql.Object:
		return parent.Fields()[field.Name.Value]
	case *graphql.Interface:
		return parent.Fields()[field.Name.Value]
	}
	return nil
}

func (n *nullListItems) arguments(def *graphql.FieldDefinition, field *ast.Field) {
	for _, arg := range field.Arguments {
		if arg.Name == nil {
			continue
		}
		name := arg.Name.Value
		i := slices.IndexFunc(def.Args, func(a *graphql.Argument) bool { return a.Name() == name })
		if i < 0 {
			continue
		}
		if path := n.written(def.Args[i].Type, arg.Value); path != "" {
			n.errs = append(n.errs, gqlerrors.FormatError(validationError(
				fmt.Sprintf(`Argument "%s" of "%s" cannot hold a null item: %s is null.`, name, field.Name.Value, name+path), arg)))
		}
	}
}

// written is the path below v, a value of type t written in the document, of
// the first null item of a list, such as "[0]" or ".paths[2]"; "" for none.
func (n *nullListItems) written(t graphql.Input, v ast.Value) string {
	switch v := v.(type) {
	case *ast.Variable:
		if v.Name == nil {
			return ""
		}
		// Validation already holds a variable to one type wherever it is used.
		path, read := n.inVars[v.Name.Value]
		if !read {
			path = nullItemPath(t, n.vars[v.Name.Value])
			n.inVars[v.Name.Value] = path
		}
		return path
	case *ast.ListValue:
		list, ok := graphql.GetNullable(t).(*graphql.List)
		if !ok {
			return ""
		}
		for i, item := range v.Values {
			if n.null(item) {
				return fmt.Sprintf("[%d]", i)
			}
			if path := n.written(list.OfType, item); path != "" {
				return fmt.Sprintf("[%d]%s", i, path)
			}
		}
	case *ast.ObjectValue:
		object, ok := graphql.GetNamed(t).(*graphql.InputObject)
		if !ok {
			return ""
		}
		for _, f := range v.Fields {
			if f.Name == nil {
				continue
			}
			if field := object.Fields()[f.Name.Value]; field != nil {
				if path := n.written(field.Type, f.Value); path != "" {
					return "." + f.Name.Value + path
				}
			}
		}
	}
	return ""
}

// null says item would reach a resolver as null: a nullable variable sent as
// null or left out. graphql-go's grammar has no null literal.
func (n *nullListItems) null(item ast.Value) bool {
	v, ok := item.(*ast.Variable)
	return ok && v.Name != nil && n.nullable[v.Name.Value] && n.vars[v.Name.Value] == nil
}

// nullItemPath is written for v, a decoded JSON value of type t.
func nullItemPath(t graphql.Input, v any) string {
	switch v := v.(type) {
	case []any:
		list, ok := graphql.GetNullable(t).(*graphql.List)
		if !ok {
			return ""
		}
		for i, item := range v {
			if item == nil {
				return fmt.Sprintf("[%d]", i)
			}
			if path := nullItemPath(list.OfType, item); path != "" {
				return fmt.Sprintf("[%d]%s", i, path)
			}
		}
	case map[string]any:
		object, ok := graphql.GetNamed(t).(*graphql.InputObject)
		if !ok {
			return ""
		}
		for _, name := range slices.Sorted(maps.Keys(v)) {
			if field := object.Fields()[name]; field != nil {
				if path := nullItemPath(field.Type, v[name]); path != "" {
					return "." + name + path
				}
			}
		}
	}
	return ""
}
