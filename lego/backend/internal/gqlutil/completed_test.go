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

package gqlutil

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/language/parser"
)

type completedItem struct {
	name   string
	counts []int
}

// completedSchema's items answer counts by writing their JSON through
// Complete, and fail `checked` for the item named "bad", which nulls it.
func completedSchema(t *testing.T, items []completedItem) graphql.Schema {
	t.Helper()
	item := graphql.NewObject(graphql.ObjectConfig{Name: "Item", Fields: graphql.Fields{
		"name": &graphql.Field{Type: graphql.String, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(completedItem).name, nil
		}},
		"counts": &graphql.Field{Type: graphql.NewList(graphql.Int), Resolve: func(p graphql.ResolveParams) (any, error) {
			counts := p.Source.(completedItem).counts
			if Complete(p, func() (json.RawMessage, bool) {
				// graphql-go walks a nil list as an empty one.
				raw, err := json.Marshal(append([]int{}, counts...))
				return raw, err == nil
			}) {
				return nil, nil
			}
			return counts, nil
		}},
		"checked": &graphql.Field{Type: graphql.NewNonNull(graphql.String), Resolve: func(p graphql.ResolveParams) (any, error) {
			if p.Source.(completedItem).name == "bad" {
				return nil, errors.New("bad item")
			}
			return "ok", nil
		}},
	}})
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{
		"items": &graphql.Field{Type: graphql.NewList(item), Resolve: func(graphql.ResolveParams) (any, error) { return items, nil }},
	}})})
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// w22/130: Execute answers a field its resolver completed with the JSON it
// wrote, in every place the field is answered, and graphql-go's walk answers
// the same bytes.
func TestExecuteAnswersCompletedFieldsWhereTheyAre(t *testing.T) {
	schema := completedSchema(t, []completedItem{{"a", []int{1, 2}}, {"bad", []int{3}}, {"c", nil}, {"d", []int{}}})
	for _, tc := range []struct {
		document string
		want     string
	}{
		{`{ items { name counts } }`,
			`{"data":{"items":[{"counts":[1,2],"name":"a"},{"counts":[3],"name":"bad"},{"counts":[],"name":"c"},{"counts":[],"name":"d"}]}}`},
		{`{ items { x: counts y: counts } }`,
			`{"data":{"items":[{"x":[1,2],"y":[1,2]},{"x":[3],"y":[3]},{"x":[],"y":[]},{"x":[],"y":[]}]}}`},
		// The "bad" item's error nulls it, and its counts with it.
		{`{ items { name counts checked } }`,
			`{"data":{"items":[{"checked":"ok","counts":[1,2],"name":"a"},null,{"checked":"ok","counts":[],"name":"c"},{"checked":"ok","counts":[],"name":"d"}]},"errors":[{"message":"bad item","locations":[{"line":1,"column":23}],"path":["items",1,"checked"]}]}`},
	} {
		doc, err := parser.Parse(parser.ParseParams{Source: tc.document})
		if err != nil {
			t.Fatal(err)
		}
		for name, exec := range map[string]func(graphql.ExecuteParams) *graphql.Result{"Execute": Execute, "graphql.Execute": graphql.Execute} {
			res := exec(graphql.ExecuteParams{Schema: schema, AST: doc, Context: context.Background()})
			got, err := json.Marshal(res)
			if err != nil || string(got) != tc.want {
				t.Errorf("%s %s = %s (%v), want %s", name, tc.document, got, err, tc.want)
			}
		}
		// Through Execute, the first item's counts are the JSON its
		// resolver wrote; graphql.Execute walks them.
		res := Execute(graphql.ExecuteParams{Schema: schema, AST: doc, Context: context.Background()})
		for key, answer := range res.Data.(map[string]any)["items"].([]any)[0].(map[string]any) {
			if _, written := answer.(json.RawMessage); written != (key != "name" && key != "checked") {
				t.Errorf("%s: %s = %#v, written %v", tc.document, key, answer, written)
			}
		}
	}
}

// put leaves alone a path that is not in the answer, and an answer that is
// not graphql-go's null.
func TestPutReplacesOnlyTheNullAtItsPath(t *testing.T) {
	data := map[string]any{"a": []any{map[string]any{"b": nil, "c": "kept"}, nil}}
	raw := json.RawMessage(`[1]`)
	for _, path := range [][]any{{"a", 0, "c"}, {"a", 1, "b"}, {"a", 2, "b"}, {"a", -1, "b"}, {"x", 0, "b"}, {"a", 0, "z"}, {"a", "0", "b"}, {}} {
		put(data, path, raw)
	}
	put(nil, []any{"a"}, raw)
	put(data, []any{"a", 0, "b"}, raw)
	got, err := json.Marshal(data)
	if want := `{"a":[{"b":[1],"c":"kept"},null]}`; err != nil || string(got) != want {
		t.Errorf("data = %s (%v), want %s", got, err, want)
	}
}
