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
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// nullItem is a value of an input type whose one fault is a null item in one
// of the type's lists.
type nullItem struct {
	path string // where the item is, below the argument: "[0].values[0]"
	// value is the argument as a variable carries it, and written as a document
	// writes it, with $item for the item.
	value   any
	written string
}

// nullItems is a nullItem for every list t holds, through lists and input
// objects. seen stops at an input object inside itself.
func nullItems(t graphql.Input, seen ...*graphql.InputObject) []nullItem {
	var out []nullItem
	switch t := t.(type) {
	case *graphql.NonNull:
		return nullItems(t.OfType, seen...)
	case *graphql.List:
		out = append(out, nullItem{path: "[0]", value: []any{nil}, written: "[$item]"})
		for _, in := range nullItems(t.OfType, seen...) {
			out = append(out, nullItem{path: "[0]" + in.path, value: []any{in.value}, written: "[" + in.written + "]"})
		}
	case *graphql.InputObject:
		if slices.Contains(seen, t) {
			return nil
		}
		for name, field := range t.Fields() {
			for _, in := range nullItems(field.Type, append(seen, t)...) {
				out = append(out, nullItem{path: "." + name + in.path, value: map[string]any{name: in.value}, written: "{" + name + ": " + in.written + "}"})
			}
		}
	}
	return out
}

func nullListItemMessages(t *testing.T, schema graphql.Schema, query, operation string, vars map[string]any) []string {
	t.Helper()
	doc := mustParseGraphQL(t, query)
	var out []string
	for _, err := range nullListItemErrors(schema, doc, selectGraphQLOperation(operationDefinitions(doc), operation), vars) {
		out = append(out, err.Message)
	}
	return out
}

// Every list an argument of the served schema takes, on any field and at any
// depth, refuses a null item under the argument's name and the item's index,
// whether a variable carries the list or the document writes it
// (w34-routine/579). A new argument is covered as it is declared.
func TestEveryGraphQLInputListRefusesANullItem(t *testing.T) {
	schema := servedSchema(t)
	lists, nested := 0, 0
	for _, typ := range schema.TypeMap() {
		var fields graphql.FieldDefinitionMap
		switch typ := typ.(type) {
		case *graphql.Object:
			fields = typ.Fields()
		case *graphql.Interface:
			fields = typ.Fields()
		}
		if strings.HasPrefix(typ.Name(), "__") {
			continue
		}
		for field, def := range fields {
			for _, arg := range def.Args {
				for _, null := range nullItems(arg.Type) {
					lists++
					if null.path != "[0]" {
						nested++
					}
					want := fmt.Sprintf(`Argument "%s" of "%s" cannot hold a null item: %s is null.`, arg.Name(), field, arg.Name()+null.path)
					carried := fmt.Sprintf("query($v: %s) { ... on %s { %s(%s: $v) } }", arg.Type, typ.Name(), field, arg.Name())
					if got := nullListItemMessages(t, schema, carried, "", map[string]any{"v": null.value}); !slices.Equal(got, []string{want}) {
						t.Errorf("%s.%s(%s: %v) = %q, want %q", typ.Name(), field, arg.Name(), null.value, got, want)
					}
					written := fmt.Sprintf("query($item: String) { ... on %s { %s(%s: %s) } }", typ.Name(), field, arg.Name(), null.written)
					for _, vars := range []map[string]any{{"item": nil}, {}} {
						if got := nullListItemMessages(t, schema, written, "", vars); !slices.Equal(got, []string{want}) {
							t.Errorf("%s with %v = %q, want %q", written, vars, got, want)
						}
					}
					if got := nullListItemMessages(t, schema, written, "", map[string]any{"item": "x"}); len(got) != 0 {
						t.Errorf("%s with an item was refused: %q", written, got)
					}
				}
			}
		}
	}
	if lists < 100 || nested < 10 {
		t.Fatalf("found %d input lists, %d of them nested: the walk checked too little", lists, nested)
	}
	for _, directive := range schema.Directives() {
		for _, arg := range directive.Args {
			if len(nullItems(arg.Type)) > 0 {
				t.Errorf("@%s(%s) takes a list, which nullListItemErrors does not read", directive.Name, arg.Name())
			}
		}
	}
}

func TestNullListItemErrorsReadWhatTheOperationSends(t *testing.T) {
	schema := servedSchema(t)
	const set = `setServiceIpAllowList(id: "web", cidrs: $c) { id }`
	refused := []string{`Argument "cidrs" of "setServiceIpAllowList" cannot hold a null item: cidrs[1] is null.`}
	holed := map[string]any{"c": []any{"203.0.113.0/24", nil}}
	for _, c := range []struct {
		name, doc, operation string
		vars                 map[string]any
		want                 []string
	}{
		{"alias", `mutation($c: [String]) { a: ` + set + ` }`, "", holed, refused},
		{"fragment", `mutation($c: [String]) { ...F ...F } fragment F on Mutation { ` + set + ` }`, "", holed, refused},
		{"inline fragment", `mutation($c: [String]) { ... { ` + set + ` } }`, "", holed, refused},
		{"the operation that runs", `mutation A($c: [String]) { ` + set + ` } query B { __typename }`, "A", holed, refused},
		{"an operation that does not run", `mutation A($c: [String]) { ` + set + ` } query B { __typename }`, "B", holed, nil},
		{"every argument", `mutation($c: [String]) { a: ` + set + ` b: ` + set + ` }`, "", holed, append(refused, refused...)},
		{"no list", `mutation($c: [String]) { ` + set + ` }`, "", map[string]any{"c": nil}, nil},
		{"empty list", `mutation($c: [String]) { ` + set + ` }`, "", map[string]any{"c": []any{}}, nil},
		{"default for the item", `mutation($x: String = "203.0.113.0/24") { setServiceIpAllowList(id: "web", cidrs: [$x]) { id } }`, "", map[string]any{"x": nil}, nil},
		{"null field of an item", `mutation($e: [IPAllowListEntryInput!]) { setServiceIpAllowList(id: "web", entries: $e) { id } }`, "",
			map[string]any{"e": []any{map[string]any{"cidrBlock": "203.0.113.0/24", "description": nil}}}, nil},
		{"list inside a JSON scalar", `query($f: JSONObject) { logs(filterDocument: $f) { hasMore } }`, "",
			map[string]any{"f": map[string]any{"operands": []any{nil}}}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := nullListItemMessages(t, schema, c.doc, c.operation, c.vars); !slices.Equal(got, c.want) {
				t.Errorf("errors = %q, want %q", got, c.want)
			}
		})
	}
}

// A replace mutation sent a null item is refused and leaves the stored list as
// it was: {cidrs: [null]} emptied the allow list and answered success, and
// {eventTypes: ["deploy_started", null]} would drop an item (w34-routine/579).
func TestANullItemLeavesTheStoredListUnchanged(t *testing.T) {
	c := newContractHarness(t)
	webhook := c.fixtureID(kindWebhook)
	for _, w := range []struct{ mutation, id, arg, item, read string }{
		{"setServiceIpAllowList", "web", "cidrs", "203.0.113.0/24", "/v1/services/web"},
		{"setDatabaseIpAllowList", contractPostgresID, "cidrs", "203.0.113.0/24", "/v1/postgres/" + contractPostgresID},
		{"setKeyValueIpAllowList", contractKeyValueID, "cidrs", "203.0.113.0/24", "/v1/key-value/" + contractKeyValueID},
		{"updateWebhookEndpoint", webhook, "eventTypes", "deploy_started", "/v1/webhooks/" + webhook},
	} {
		t.Run(w.mutation, func(t *testing.T) {
			carried := fmt.Sprintf(`mutation($v: [String]) { %s(id: %q, %s: $v) { id } }`, w.mutation, w.id, w.arg)
			written := fmt.Sprintf(`mutation($v: String) { %s(id: %q, %s: [%q, $v]) { id } }`, w.mutation, w.id, w.arg, w.item)
			if got := c.gql(carried, map[string]any{"v": []any{w.item}}); got.refused {
				t.Fatalf("a list of one item was refused: %s", got.raw)
			}
			before := do(t, c.h, "GET", w.read, testToken, "").Body.String()
			if !strings.Contains(before, w.item) {
				t.Fatalf("GET %s does not hold %s: %s", w.read, w.item, before)
			}
			for _, send := range []struct {
				query string
				value any
				index int
			}{
				{carried, []any{nil}, 0},
				{carried, []any{w.item, nil}, 1},
				{written, nil, 1},
			} {
				want := fmt.Sprintf(`%s[%d] is null`, w.arg, send.index)
				if got := c.gql(send.query, map[string]any{"v": send.value}); !got.refused || !strings.Contains(got.detail, want) {
					t.Errorf("%s with %v = refused %t %s, want %q", send.query, send.value, got.refused, got.raw, want)
				}
				if after := do(t, c.h, "GET", w.read, testToken, "").Body.String(); after != before {
					t.Errorf("%s with %v changed the list:\n%s\nwas\n%s", send.query, send.value, after, before)
				}
			}
		})
	}
}
