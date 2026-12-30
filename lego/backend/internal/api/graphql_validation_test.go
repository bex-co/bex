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
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/language/ast"
	"github.com/graphql-go/graphql/language/kinds"
	"github.com/graphql-go/graphql/language/printer"
	"github.com/graphql-go/graphql/language/visitor"
	"github.com/graphql-go/graphql/testutil"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestGraphQLValidationIsBounded: graphql-go validates a document after every
// bex gate and never reads the request context, so the execution deadline does
// not bound it. Each document here kept it busy for seconds to hours (the
// first two are the 20,000-fragment and 20,000-link documents measured at
// 4m52s and 11.5s, the three after the fragment ones at 26 s, 2.8 s and 1 s);
// each is now refused by a gate or answered within a second. The limit is 5 s,
// for a busy machine (w36/025), except where the unbounded work took no longer.
func TestGraphQLValidationIsBounded(t *testing.T) {
	srv, _ := scopedKeyServer(t)
	repeat := func(n int, format string) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, format, i, i+1)
		}
		return b.String()
	}
	unknownFields := strings.Repeat("x\n", 15000)
	manyErrors := "{ __typename\n" + strings.Repeat("@a\n", 10000) + "}"
	// A response name selected 10 times at each of three levels: graphql-go
	// compares the leaves' arguments a million times, printing them each time.
	threeLevels := func(leaf string) string {
		return "{ " + strings.Repeat("__schema { "+strings.Repeat("types { "+strings.Repeat(leaf+" ", 10)+"} ", 10)+"} ", 10) + "}"
	}
	// An invalid value nested 9 deep, which graphql-go prints twice.
	nestedValue := "[" + strings.Repeat(strings.Repeat("{a:", 9)+"1"+strings.Repeat("}", 9)+",", 850) + "]"
	for _, tc := range []struct {
		name, doc string
		// want is the first error's message; errors, when set, how many;
		// within, when set, the time limit in place of 5 s.
		want   string
		errors int
		within time.Duration
	}{{
		name: "20,000 unused fragments",
		doc:  "{ __typename }\n" + repeat(20000, "fragment F%[1]d on Query { __typename }\n"),
		want: "query rejected: document is larger than 32768 bytes",
	}, {
		name: "a 20,000-link spread chain",
		doc:  "{ ...F0 }\n" + repeat(20000, "fragment F%[1]d on Query { ...F%[2]d }\n") + "fragment F20000 on Query { __typename }",
		want: "query rejected: document is larger than 32768 bytes",
	}, {
		// 2^30 spread paths in 3 KB.
		name: "fragments that each spread two others",
		doc: "{ ...F0 }\n" + repeat(30, "fragment F%[1]d on Query { ...A%[1]d ...B%[1]d }\nfragment A%[1]d on Query { ...F%[2]d }\nfragment B%[1]d on Query { ...F%[2]d }\n") +
			"fragment F30 on Query { ...Missing }",
		want: fmt.Sprintf("query rejected: spreads fragments more than %d times", gqlMaxSpreads),
	}, {
		// Half a million conflicting pairs in 29 KB.
		name: "one response name selected 1,000 times",
		doc:  "{ " + repeat(1000, "__type(name: \"T%[1]d\") { name }\n") + "}",
		want: fmt.Sprintf(`query rejected: selects "__type" more than %d times in one selection set`, gqlMaxSameResponseName),
	}, {
		name: "a fragment nothing spreads",
		doc:  "{ __typename }\nfragment F on Query { " + unknownFields + "}",
		want: `Fragment "F" is never used.`,
	}, {
		name: "a fragment defined twice",
		doc:  "{ ...F }\nfragment F on Query { __typename }\nfragment F on Query { " + unknownFields + "}",
		want: `There can only be one fragment named "F".`,
	}, {
		name: "a response name repeated at three levels, with an argument",
		doc:  threeLevels("name(a: {b: 1, c: 2})"),
		want: "query rejected: the request's argument and default values are larger than 8192 bytes together; pass large inputs as variables",
	}, {
		name: "a response name repeated at three levels, with a variable argument",
		doc:  "query($v: Int) " + threeLevels("name(a: $v)"),
		want: "query rejected: the request's fields that share a response name compare more than 1024 bytes of argument values",
	}, {
		name: "an invalid value nested 9 deep",
		doc:  "{ __type(name: " + nestedValue + ") { name } }",
		want: "query rejected: the request's argument and default values are larger than 8192 bytes together; pass large inputs as variables",
	}, {
		// graphql-go validated a type definition, printing its invalid
		// values, then ignored it. Its values sit outside parentheses, where
		// the nesting gate does not look.
		name: "a type definition with an invalid directive value",
		doc:  "{ __typename } type T @deprecated(reason: " + nestedValue + ") { a: Int }",
		want: `The "T" definition is not executable.`,
	}, {
		name: "an input default nested 10,000 deep",
		doc:  "{ __typename } input T { a: String = " + strings.Repeat("[", 10000) + strings.Repeat("]", 10000) + " }",
		want: `The "T" definition is not executable.`,
	}, {
		name: "a list nested 2,000 deep",
		doc:  "{ __type(name: " + strings.Repeat("[", 2000) + strings.Repeat("]", 2000) + ") { name } }",
		want: fmt.Sprintf("query rejected: a value nests lists and objects deeper than %d", gqlMaxValueDepth),
	}, {
		// graphql-go re-read the whole document for each error's line.
		name:   "10,000 errors, one per line",
		doc:    manyErrors,
		want:   `Unknown directive "a".`,
		errors: 10000,
	}, {
		// graphql-go measured its edit distance to every type in the schema,
		// which took about 5 s. It now takes milliseconds, so a busy machine
		// stays under a second too.
		name:   "a 30,000-character type name",
		doc:    "query($a: " + strings.Repeat("X", 30000) + ") { __typename }",
		want:   `Unknown type "` + strings.Repeat("X", 30000) + `".`,
		errors: 2,
		within: time.Second,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			var result *graphql.Result
			start := time.Now()
			finishesWithin(t, tc.name, func() {
				_, _, _, result = srv.executeGraphQL(context.Background(), graphqlRequestBody{Query: tc.doc}, &gqlBudget{})
			})
			if took, limit := time.Since(start), cmp.Or(tc.within, 5*time.Second); took > limit {
				t.Errorf("took %v, want under %v", took, limit)
			}
			if len(result.Errors) == 0 || result.Errors[0].Message != tc.want {
				t.Fatalf("errors = %.300v, want first %q", result.Errors, tc.want)
			}
			if tc.errors != 0 && len(result.Errors) != tc.errors {
				t.Errorf("%d errors, want %d", len(result.Errors), tc.errors)
			}
		})
	}
	// The 10,000 errors are each on their own line.
	_, _, _, result := srv.executeGraphQL(context.Background(), graphqlRequestBody{Query: manyErrors}, &gqlBudget{})
	if loc := result.Errors[9999].Locations; len(loc) != 1 || loc[0].Line != 10001 || loc[0].Column != 1 {
		t.Errorf("the last error's location = %v, want line 10001, column 1", loc)
	}
}

// TestGraphQLAnswersMatchGraphQLDo: the request path validates and executes
// the document it parsed for the gates, without its source, and locates the
// errors afterwards. Its answer is graphql.Do's, line breaks of every kind and
// characters of any width included, but for the names graphql-go suggests
// after an unknown field or type.
func TestGraphQLAnswersMatchGraphQLDo(t *testing.T) {
	srv, _ := scopedKeyServer(t)
	suggestion := regexp.MustCompile(` Did you mean .*\?$`)
	invalid := "query Q($unused: Int) {\n  __typename @skip(if: true) @nope\n  service(id: \"x\", bogus: 1) { id }\n}"
	for _, doc := range []string{
		"{ __typename }",
		invalid,
		strings.ReplaceAll(invalid, "\n", "\r\n"),
		strings.ReplaceAll(invalid, "\n", "\r"),
		"{\n  servics { id }\n  __typename\n}",
		"query($a: Strin) {\n  __typename\n}",
		"# é日本\n{ __typename @x(a: \"é日本\") @nope\n  serviceX }",
		"{\n  service(id: \"nope\") {\n    id\n  }\n}",
		"{\n  service(id: \"x\") {\n    id\n\n",
		"{ ...F }\nfragment F on Query {\n  __typename\n  nope\n}",
	} {
		parsed, parseErr := parseGraphQL(doc)
		got := srv.runGraphQL(context.Background(), graphqlRequestBody{Query: doc}, parsed, parseErr)
		want := graphql.Do(graphql.Params{Schema: srv.schema, RequestString: doc, Context: context.Background()})
		for i := range want.Errors {
			want.Errors[i].Message = suggestion.ReplaceAllString(want.Errors[i].Message, "")
		}
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		if string(gotJSON) != string(wantJSON) {
			t.Errorf("document %q:\n got %s\nwant %s", doc, gotJSON, wantJSON)
		}
	}
}

// TestGraphQLDocumentBudgets pins each budget on graphql-go's validation at
// its edge, and each count through inline fragments and fragment spreads.
func TestGraphQLDocumentBudgets(t *testing.T) {
	nest := func(open, close string, n int) string { return strings.Repeat(open, n) + strings.Repeat(close, n) }
	query := "{ __typename }"
	for doc, want := range map[string]string{
		strings.Repeat(" ", gqlMaxDocumentBytes-len(query)) + query:   "",
		strings.Repeat(" ", gqlMaxDocumentBytes-len(query)+1) + query: "document is larger than",
		// Values nest inside parentheses only.
		"{ __type(name: " + nest("[", "]", gqlMaxValueDepth) + ") { name } }":                                                                       "",
		"{ __type(name: " + nest("[", "]", gqlMaxValueDepth+1) + ") { name } }":                                                                     "a value nests lists and objects deeper than",
		"{ __type(name: " + nest("{a: ", "}", gqlMaxValueDepth+1) + ") { name } }":                                                                  "a value nests lists and objects deeper than",
		"query($a: " + nest("[", "]", gqlMaxValueDepth+1) + ") { __typename }":                                                                      "a value nests lists and objects deeper than",
		"{ a: __type(name: " + nest("[", "]", gqlMaxValueDepth) + ") { name } b: __type(name: " + nest("[", "]", gqlMaxValueDepth) + ") { name } }": "",
		"{ " + nest("__schema { ", "} ", gqlMaxValueDepth+2) + "}":                                                                                  "",
		// One response name per selection set, counting what it merges.
		"{ " + strings.Repeat("__typename ", gqlMaxSameResponseName) + "}":                                         "",
		"{ " + strings.Repeat("__typename ", gqlMaxSameResponseName+1) + "}":                                       `selects "__typename" more than`,
		"{ __typename ... on Query { " + strings.Repeat("__typename ", gqlMaxSameResponseName) + "} }":             `selects "__typename" more than`,
		"{ __typename ...F } fragment F on Query { " + strings.Repeat("__typename ", gqlMaxSameResponseName) + "}": `selects "__typename" more than`,
		"{ " + strings.Repeat("a: __typename ", 6) + strings.Repeat("a: __schema { __typename } ", 5) + "}":        `selects "a" more than`,
		"{ " + strings.Repeat("__schema { __typename } ", gqlMaxSameResponseName) + "}":                            "",
		// Spreads, along every path.
		fragmentSpreadChain(gqlMaxSpreads, "id"):   "",
		fragmentSpreadChain(gqlMaxSpreads+1, "id"): "spreads fragments more than",
		strings.Replace(fragmentSpreadChain(gqlMaxSpreads/2+1, "id"), "{ ...F1 }", "{ ... on Service { ...F1 } ...F1 }", 1): "spreads fragments more than",
		// Argument and default values, written into the document.
		"{ __type(name: \"" + strings.Repeat("x", gqlMaxRequestValueBytes-2) + "\") { name } }":                                                          "",
		"{ __type(name: \"" + strings.Repeat("x", gqlMaxRequestValueBytes-1) + "\") { name } }":                                                          "argument and default values are larger than",
		"query($a: String = \"" + strings.Repeat("x", gqlMaxRequestValueBytes-1) + "\") { __typename }":                                                  "argument and default values are larger than",
		"{ __typename @skip(if: " + strings.Repeat("[", 8) + "\"" + strings.Repeat("x", gqlMaxRequestValueBytes) + "\"" + strings.Repeat("]", 8) + ") }": "argument and default values are larger than",
		"query($a: String) { __type(name: $a) { name } }":                                                                                                "",
		// Argument values the overlap check compares: two fields, once.
		"{ __typename(a: \"" + strings.Repeat("x", gqlMaxRequestOverlapArgumentBytes/2-2) + "\") __typename(a: \"" + strings.Repeat("x", gqlMaxRequestOverlapArgumentBytes/2-2) + "\") }": "",
		"{ __typename(a: \"" + strings.Repeat("x", gqlMaxRequestOverlapArgumentBytes/2-1) + "\") __typename(a: \"" + strings.Repeat("x", gqlMaxRequestOverlapArgumentBytes/2-2) + "\") }": "compare more than",
		// Type system definitions are not executable.
		"{ __typename } type T { a: Int }":            `The "T" definition is not executable.`,
		"{ __typename } extend type Query { a: Int }": `The "Query" definition is not executable.`,
		"{ __typename } directive @d on FIELD":        `The "d" definition is not executable.`,
		"{ __typename } schema { query: Query }":      "The schema definition is not executable.",
		// Every fragment is read, once.
		"{ __typename } fragment F on Query { __typename }":                        `Fragment "F" is never used.`,
		"{ ...F } fragment F on Query { __typename } fragment G on Query { ...F }": `Fragment "G" is never used.`,
		"{ ...F } fragment F on Query { __typename } fragment F on Query { id }":   `There can only be one fragment named "F".`,
	} {
		err := validateGraphQLComplexity(doc)
		if want == "" && err != nil {
			t.Errorf("%.80q refused: %v", doc, err)
		}
		if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%.80q: err = %v, want %q", doc, err, want)
		}
	}
}

// TestGraphQLOverlapCountsTheCheck pins countGraphQLOverlap's steps to the
// ones graphql-go's overlap check takes on small documents, traced by hand,
// and the budget's edge: one comparison past it refuses the document.
func TestGraphQLOverlapCountsTheCheck(t *testing.T) {
	for doc, steps := range map[string]int{
		"{ __typename }": 0,
		// One comparison.
		"{ __typename __typename }": 1,
		// 45 pairs among 10.
		"{ " + strings.Repeat("__typename ", 10) + "}": 45,
		// The pair, then each level below it: a step for the one response
		// name of each sub-selection and a comparison under it.
		"{ a: __schema { types { name } } a: __schema { types { name } } }": 5,
		// An inline fragment's fields are compared in the selection set that
		// holds it and again in its own.
		"{ ... on Query { __typename __typename } }": 2,
		// Each spread against the selection set's fields (a step, and one
		// for the set's no response names), and the two fragments' fields
		// against each other (a step, one for the name, a comparison).
		"{ ...F ...G } fragment F on Query { __typename } fragment G on Query { __typename }": 5,
		// A fragment's fields against the fragment it spreads, at the spread
		// (a step for F, none for the set's names, a step for G, one for
		// the name, the comparison) and again in F's own selection set.
		"{ ...F } fragment F on Query { __typename ...G } fragment G on Query { __typename }": 7,
	} {
		fragments, ops := parsedGraphQL(t, doc)
		b := &gqlBudget{}
		if err := countGraphQLOverlap(fragments, ops, b); err != nil || b.overlapSteps != steps {
			t.Errorf("%s: %d steps (%v), want %d", doc, b.overlapSteps, err, steps)
		}
		b = &gqlBudget{overlapSteps: gqlMaxRequestOverlapSteps - steps}
		if err := countGraphQLOverlap(fragments, ops, b); err != nil {
			t.Errorf("%s at the budget's edge: %v", doc, err)
		}
		b.overlapSteps = gqlMaxRequestOverlapSteps - steps + 1
		if err := countGraphQLOverlap(fragments, ops, b); (err == nil) != (steps == 0) {
			t.Errorf("%s a step past the budget: err = %v", doc, err)
		}
	}
}

// TestGraphQLClientDocumentsPassTheGates: every operation the dashboard and
// the mobile app send, and the introspection query codegen and GraphiQL send,
// passes the gates, and so does any batch the dashboard sends: 32 times its
// most expensive document on each request budget fits it. A client document
// is its operation with every fragment it spreads, from any file, and Apollo
// adds __typename to each selection set below the operation's.
func TestGraphQLClientDocumentsPassTheGates(t *testing.T) {
	comment := regexp.MustCompile(`#[^\n\r]*`)
	fragments := map[string]*ast.FragmentDefinition{}
	var ops []*ast.OperationDefinition
	where := map[*ast.OperationDefinition]string{}
	for _, dir := range []string{"../../../../dashboard/src", "../../../../mobile/src"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".graphql") {
				return err
			}
			text, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			// Apollo prints the document it sends, without comments (which
			// hold the only characters graphql-go v0.8.1 misreads).
			doc, err := parseGraphQL(comment.ReplaceAllString(string(text), ""))
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			for _, def := range doc.Definitions {
				switch d := def.(type) {
				case *ast.OperationDefinition:
					ops = append(ops, d)
					where[d] = path
				case *ast.FragmentDefinition:
					fragments[d.Name.Value] = d
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(ops) < 100 {
		t.Fatalf("read %d client operations, want the dashboard's and the mobile app's", len(ops))
	}
	// The most one dashboard document spends of each request budget.
	var most gqlBudget
	for _, def := range fragments {
		addTypename(def.SelectionSet)
	}
	for _, op := range ops {
		for _, sel := range op.SelectionSet.Selections {
			if f, ok := sel.(*ast.Field); ok && f.SelectionSet != nil {
				addTypename(f.SelectionSet)
			}
		}
		defs := []ast.Node{op}
		for _, name := range spreadFragments(op.SelectionSet, fragments, map[string]bool{}) {
			defs = append(defs, fragments[name])
		}
		text, _ := printer.Print(&ast.Document{Kind: kinds.Document, Definitions: defs}).(string)
		b := &gqlBudget{}
		if err := validateGraphQLDocument(text, b); err != nil {
			t.Errorf("%s: operation %s refused: %v", where[op], op.Name.Value, err)
		}
		// The fields a Service reads through (gqlMaxNestedReads), counted
		// by name on any type.
		reads := 0
		for _, def := range defs {
			reads += selectedFields(def, "envVarKeys", "envVar", "secretFileNames", "secretFile", "outboundIps")
		}
		if 4*reads > gqlMaxNestedReads {
			t.Errorf("%s: operation %s makes up to %d nested reads, over a quarter of the %d a document may", where[op], op.Name.Value, reads, gqlMaxNestedReads)
		}
		// Only the dashboard batches (Apollo's BatchHttpLink, at most 32).
		if strings.Contains(where[op], "/dashboard/") {
			most.documentBytes = max(most.documentBytes, b.documentBytes)
			most.valueBytes = max(most.valueBytes, b.valueBytes)
			most.overlapSteps = max(most.overlapSteps, b.overlapSteps)
			most.overlapArgumentBytes = max(most.overlapArgumentBytes, b.overlapArgumentBytes)
		}
	}
	for _, c := range []struct {
		name      string
		most, max int
	}{
		{"document bytes", most.documentBytes, gqlMaxRequestDocumentBytes},
		{"value bytes", most.valueBytes, gqlMaxRequestValueBytes},
		{"overlap steps", most.overlapSteps, gqlMaxRequestOverlapSteps},
		{"overlap argument bytes", most.overlapArgumentBytes, gqlMaxRequestOverlapArgumentBytes},
	} {
		if 32*c.most > c.max {
			t.Errorf("a dashboard batch can spend 32 × %d %s, over the request's %d", c.most, c.name, c.max)
		}
	}
	if err := validateGraphQLComplexity(testutil.IntrospectionQuery); err != nil {
		t.Errorf("the introspection query refused: %v", err)
	}
}

// addTypename adds __typename to sel and to every selection set below it
// that lacks one, as Apollo Client does.
func addTypename(sel *ast.SelectionSet) {
	has := false
	for _, s := range sel.Selections {
		switch f := s.(type) {
		case *ast.Field:
			has = has || (f.Alias == nil && f.Name.Value == "__typename")
			if f.SelectionSet != nil {
				addTypename(f.SelectionSet)
			}
		case *ast.InlineFragment:
			addTypename(f.SelectionSet)
		}
	}
	if !has {
		sel.Selections = append(sel.Selections, &ast.Field{Kind: kinds.Field, Name: &ast.Name{Kind: kinds.Name, Value: "__typename"}})
	}
}

// selectedFields is how many fields node selects under any of names.
func selectedFields(node ast.Node, names ...string) int {
	n := 0
	visitor.Visit(node, &visitor.VisitorOptions{Enter: func(p visitor.VisitFuncParams) (string, any) {
		if f, ok := p.Node.(*ast.Field); ok && f.Name != nil && slices.Contains(names, f.Name.Value) {
			n++
		}
		return visitor.ActionNoChange, nil
	}}, nil)
	return n
}

// spreadFragments is the names of the fragments sel spreads, directly or
// through other fragments, in a fixed order.
func spreadFragments(sel *ast.SelectionSet, fragments map[string]*ast.FragmentDefinition, seen map[string]bool) []string {
	var names []string
	for _, s := range sel.Selections {
		var inner *ast.SelectionSet
		switch f := s.(type) {
		case *ast.Field:
			inner = f.SelectionSet
		case *ast.InlineFragment:
			inner = f.SelectionSet
		case *ast.FragmentSpread:
			if frag := fragments[f.Name.Value]; frag != nil && !seen[f.Name.Value] {
				seen[f.Name.Value] = true
				names = append(names, f.Name.Value)
				inner = frag.SelectionSet
			}
		}
		if inner != nil {
			names = append(names, spreadFragments(inner, fragments, seen)...)
		}
	}
	sort.Strings(names)
	return names
}

// valueAt is a value of t with v at every position it reaches (through lists
// and input objects) that takes a scalar, or false when it reaches none.
func valueAt(t graphql.Type, scalar *graphql.Scalar, v any) (any, bool) {
	switch t := t.(type) {
	case *graphql.NonNull:
		return valueAt(t.OfType, scalar, v)
	case *graphql.List:
		item, ok := valueAt(t.OfType, scalar, v)
		return []any{item}, ok
	case *graphql.Scalar:
		return v, t == scalar
	case *graphql.InputObject:
		out, reaches := map[string]any{}, false
		for name, f := range t.Fields() {
			if fv, ok := valueAt(f.Type, scalar, v); ok {
				out[name], reaches = fv, true
			}
		}
		return out, reaches
	}
	return nil, false
}

// decodedJSON is raw as a request's variables hold it.
func decodedJSON(t *testing.T, raw string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return v
}

// strictScalarValues is what a request may send for each of strictScalars,
// and what it is refused for.
var strictScalarValues = map[*graphql.Scalar]struct{ taken, refused []string }{
	graphql.Boolean: {taken: []string{`true`, `false`, `null`}, refused: []string{`"bogus"`, `"false"`, `"0"`, `1`, `{}`}},
	graphql.Int: {taken: []string{`2`, `0`, `-3`, `2.0`, `1e2`, `null`},
		refused: []string{`1.5`, `-0.5`, `1e-9`, `true`, `false`, `"2"`, `""`, `{}`, `[1]`}},
	graphql.Float: {taken: []string{`1.5`, `-0.5`, `2`, `0`, `1e2`, `null`},
		refused: []string{`true`, `false`, `"1.5"`, `""`, `{}`, `[1.5]`}},
	graphql.String: {taken: []string{`"a"`, `""`, `"2"`, `"true"`, `"map[a:1]"`, `null`},
		refused: []string{`{"a": 1}`, `{}`, `["a", "b"]`, `[]`, `123`, `1.5`, `true`, `false`}},
}

// TestGraphQLRefusesAWrongValueForEveryStrictVariable is w2/118,
// w3-routine/326 and w3-routine/330: graphql-go reads a string variable for a
// Boolean as true, so setMaintenanceMode took {enabled: "bogus"} as "on", cuts
// the fraction off one for an Int, reads true as the Float 1, and prints an
// object for a String. Every argument of every query and mutation that reaches
// one of strictScalars refuses what that scalar does not take.
func TestGraphQLRefusesAWrongValueForEveryStrictVariable(t *testing.T) {
	srv, _ := scopedKeyServer(t)
	errorsFor := func(typ string, v any) []string {
		doc := mustParseGraphQL(t, fmt.Sprintf("query($v: %s) { __typename }", typ))
		var out []string
		for _, err := range scalarVariableErrors(srv.schema, selectGraphQLOperation(operationDefinitions(doc), ""), map[string]any{"v": v}) {
			out = append(out, err.Message)
		}
		return out
	}
	if len(strictScalars) != len(strictScalarValues) {
		t.Errorf("%d strict scalars, values for %d", len(strictScalars), len(strictScalarValues))
	}
	for scalar, values := range strictScalarValues {
		t.Run(scalar.Name(), func(t *testing.T) {
			wantReason := fmt.Sprintf("Expected type %q.", scalar.Name())
			checked := 0
			for _, root := range []*graphql.Object{srv.schema.QueryType(), srv.schema.MutationType()} {
				for field, def := range root.Fields() {
					for _, arg := range def.Args {
						if _, reaches := valueAt(arg.Type, scalar, nil); !reaches {
							continue
						}
						checked++
						typ := arg.Type.String()
						for _, raw := range values.refused {
							v, _ := valueAt(arg.Type, scalar, decodedJSON(t, raw))
							if errs := errorsFor(typ, v); len(errs) != 1 || !strings.HasSuffix(errs[0], wantReason) {
								t.Errorf("%s(%s: %s) with %s = %q, want one ending in %s", field, arg.Name(), typ, raw, errs, wantReason)
							}
						}
						for _, raw := range values.taken {
							v, _ := valueAt(arg.Type, scalar, decodedJSON(t, raw))
							if errs := errorsFor(typ, v); len(errs) != 0 {
								t.Errorf("%s(%s: %s) refused %s: %q", field, arg.Name(), typ, raw, errs)
							}
						}
						if errs := errorsFor(typ, nil); len(errs) != 0 {
							t.Errorf("%s(%s) refused null: %q", field, arg.Name(), errs)
						}
					}
				}
			}
			if checked < 5 {
				t.Fatalf("only %d arguments found: the walk checked nothing", checked)
			}
		})
	}
}

// TestGraphQLNamesTheMisreadVariable is what the caller reads: the variable,
// the field or item in it, and the type, never the value. The place is named
// as graphql-go names it in a value it refuses itself.
func TestGraphQLNamesTheMisreadVariable(t *testing.T) {
	srv, _ := scopedKeyServer(t)
	const (
		disk       = `mutation($v: Int) { updateDisk(id: "d", sizeGB: $v) { id } }`
		service    = `mutation($v: ServiceDiskInput) { createService(name: "w", disk: $v) { id } }`
		rename     = `mutation($v: String) { updateDisk(id: "d", name: $v) { id } }`
		disconnect = `mutation($v: Float) { disconnectGit(installationId: $v) }`
		automation = `mutation($v: AgentAutomationInput!) { createAgentAutomation(ownerId: "tea-a", input: $v) { __typename } }`
		schedule   = `{"triggers": [{"type": "schedule", "schedule": {"frequency": "hour", "timezone": "UTC", "minute": %s}}]}`
	)
	minute := func(raw string) string { return fmt.Sprintf(schedule, raw) }
	refusal := func(place, typ string) string {
		return `Variable "$v" has an invalid value.` + "\n" + place + `Expected type "` + typ + `".`
	}
	intIn := func(place string) string { return refusal(place, "Int") }
	inMinute := intIn(`In field "triggers": In element #1: In field "schedule": In field "minute": `)
	for _, c := range []struct{ name, doc, vars, want string }{
		{"argument", disk, `{"v": 1.5}`, intIn("")},
		{"argument, a boolean", disk, `{"v": true}`, intIn("")},
		{"argument, a numeric string", disk, `{"v": "2"}`, intIn("")},
		{"argument, whole", disk, `{"v": 2.0}`, ""},
		{"argument, null", `query($v: Int) { deploys(serviceId: "web", limit: $v) { id } }`, `{"v": null}`, ""},
		{"argument, left out", disk, `{}`, ""},
		{"a default", `mutation($v: Int = 2) { updateDisk(id: "d", sizeGB: $v) { id } }`, `{}`, ""},
		{"required", `mutation($v: Int!) { scaleService(id: "web", numInstances: $v) { id } }`, `{"v": 1.9}`, intIn("")},
		{"written into an object", `mutation($v: Int!) { createService(name: "w", disk: {name: "d", mountPath: "/d", sizeGB: $v}) { id } }`, `{"v": 1.5}`, intIn("")},
		{"list", `query($v: [Int!]) { __typename }`, `{"v": [1, 2.0, 1.5]}`, intIn("In element #3: ")},
		{"list, whole", `query($v: [Int!]) { __typename }`, `{"v": [1, 2.0]}`, ""},
		{"list, one value", `query($v: [Int!]) { __typename }`, `{"v": 1.5}`, intIn("")},
		{"list of lists", `query($v: [[Int]]) { __typename }`, `{"v": [[1], [null, true]]}`, intIn("In element #2: In element #2: ")},
		{"input field", service, `{"v": {"name": "d", "mountPath": "/d", "sizeGB": 1.5}}`, intIn(`In field "sizeGB": `)},
		{"input field, a boolean", service, `{"v": {"name": "d", "mountPath": "/d", "sizeGB": true}}`, intIn(`In field "sizeGB": `)},
		{"input field, whole", service, `{"v": {"name": "d", "mountPath": "/d", "sizeGB": 2.0}}`, ""},
		{"input field, null", service, `{"v": {"name": "d", "mountPath": "/d", "sizeGB": null}}`, ""},
		{"input field, left out", service, `{"v": {"name": "d", "mountPath": "/d"}}`, ""},
		{"nested", automation, `{"v": ` + minute(`1.5`) + `}`, inMinute},
		{"nested, a boolean", automation, `{"v": ` + minute(`true`) + `}`, inMinute},
		{"nested, whole", automation, `{"v": ` + minute(`2.0`) + `}`, ""},
		{"nested, null", automation, `{"v": ` + minute(`null`) + `}`, ""},
		{"boolean", `mutation($v: MaintenanceModeInput!) { setMaintenanceMode(id: "web", maintenanceMode: $v) { id } }`, `{"v": {"enabled": "bogus"}}`,
			refusal(`In field "enabled": `, "Boolean")},
		{"string, an object", rename, `{"v": {"a": 1}}`, refusal("", "String")},
		{"string, in an input field", service, `{"v": {"name": {"a": 1}, "mountPath": "/d"}}`, refusal(`In field "name": `, "String")},
		{"string, in a list", `query($v: [String!]) { __typename }`, `{"v": ["a", 2]}`, refusal("In element #2: ", "String")},
		{"float, a boolean", disconnect, `{"v": true}`, refusal("", "Float")},
		{"float, in an input field", automation, `{"v": {"template": {"maxSpendUSD": true}}}`, refusal(`In field "template": In field "maxSpendUSD": `, "Float")},
	} {
		t.Run(c.name, func(t *testing.T) {
			vars, _ := decodedJSON(t, c.vars).(map[string]any)
			got := ""
			for _, err := range sanitizeGraphQLErrors(t.Context(),
				graphqlArgumentErrors(srv.schema, mustParseGraphQL(t, c.doc), graphqlRequestBody{Variables: vars}), false) {
				got += err.Message
			}
			if got != c.want {
				t.Errorf("refusal %q, want %q", got, c.want)
			}
		})
	}
}

// TestAWrongDiskSettingIsRefusedOnEverySurface runs the requests of
// w3-routine/326 and w3-routine/330: on GraphQL alone, growing a 1 GB disk to
// 1.5 GB answered success at 1, and the name {"a": 1} was saved as "map[a:1]".
func TestAWrongDiskSettingIsRefusedOnEverySurface(t *testing.T) {
	c := newContractHarness(t)
	id := c.fixtureID(kindDisk)
	for _, setting := range []struct {
		field, typ  string
		refused     []string
		taken       string
		takenAnswer any
	}{
		{field: "sizeGB", typ: "Int", refused: []string{`1.5`, `true`, `"2"`, `3000000000`}, taken: `2.0`, takenAnswer: 2.0},
		{field: "name", typ: "String", refused: []string{`{"a": 1}`, `["a", "b"]`, `123`, `true`}, taken: `"renamed"`, takenAnswer: "renamed"},
	} {
		update := func(value string) (answer any, refusal string) {
			t.Helper()
			rec := do(t, c.h, http.MethodPost, "/graphql", testToken,
				fmt.Sprintf(`{"query":"mutation($id: String!, $v: %[2]s) { updateDisk(id: $id, %[1]s: $v) { %[1]s } }","variables":{"id":%[3]q,"v":%[4]s}}`,
					setting.field, setting.typ, id, value))
			var out struct {
				Data struct {
					UpdateDisk map[string]any `json:"updateDisk"`
				} `json:"data"`
				Errors []struct{ Message string } `json:"errors"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
			}
			for _, e := range out.Errors {
				refusal += e.Message
			}
			return out.Data.UpdateDisk[setting.field], refusal
		}
		want := fmt.Sprintf("Variable \"$v\" has an invalid value.\nExpected type %q.", setting.typ)
		for _, value := range setting.refused {
			if got, refusal := update(value); refusal != want {
				t.Errorf("GraphQL %s %s = %v, refusal %q", setting.field, value, got, refusal)
			}
			if rec := do(t, c.h, http.MethodPatch, "/v1/disks/"+id, testToken, fmt.Sprintf(`{%q:%s}`, setting.field, value)); rec.Code != http.StatusBadRequest {
				t.Errorf("REST %s %s = %d %s", setting.field, value, rec.Code, rec.Body)
			}
			res, err := c.mcp.CallTool(t.Context(), &mcp.CallToolParams{Name: "update_disk",
				Arguments: map[string]any{"diskId": id, setting.field: json.RawMessage(value)}})
			if err != nil || !res.IsError {
				t.Errorf("MCP %s %s = %+v (%v)", setting.field, value, res, err)
			}
		}
		if got, refusal := update(setting.taken); got != setting.takenAnswer || refusal != "" {
			t.Errorf("GraphQL %s %s = %v, refusal %q", setting.field, setting.taken, got, refusal)
		}
	}
}

func mustParseGraphQL(t *testing.T, doc string) *ast.Document {
	t.Helper()
	parsed, err := parseGraphQL(doc)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// TestGraphQLPartialUpdateArgsAreSchemaArguments holds graphqlPartialUpdateArgs
// to the schema: each entry is a nullable argument of a mutation that exists.
func TestGraphQLPartialUpdateArgsAreSchemaArguments(t *testing.T) {
	srv, _ := scopedKeyServer(t)
	fields := srv.schema.MutationType().Fields()
	for mutation, names := range graphqlPartialUpdateArgs {
		def, ok := fields[mutation]
		if !ok {
			t.Errorf("%s is not a mutation", mutation)
			continue
		}
		for _, name := range names {
			var found *graphql.Argument
			for _, a := range def.Args {
				if a.Name() == name {
					found = a
				}
			}
			if found == nil {
				t.Errorf("%s has no argument %s", mutation, name)
			} else if _, nonNull := found.Type.(*graphql.NonNull); nonNull {
				t.Errorf("%s(%s) is required, so null is already refused: drop it", mutation, name)
			}
		}
	}
}

// TestGraphQLPartialUpdateInputFieldsAreSchemaFields holds
// graphqlPartialUpdateInputFields to the schema: each entry is a nullable
// field of an input-object argument of a mutation that exists.
func TestGraphQLPartialUpdateInputFieldsAreSchemaFields(t *testing.T) {
	schema, err := matrixServer(t).newSchema()
	if err != nil {
		t.Fatal(err)
	}
	fields := schema.MutationType().Fields()
	for mutation, args := range graphqlPartialUpdateInputFields {
		def, ok := fields[mutation]
		if !ok {
			t.Errorf("%s is not a mutation", mutation)
			continue
		}
		for argName, names := range args {
			var input *graphql.InputObject
			for _, a := range def.Args {
				if a.Name() == argName {
					input, _ = graphql.GetNamed(a.Type).(*graphql.InputObject)
				}
			}
			if input == nil {
				t.Errorf("%s has no input-object argument %s", mutation, argName)
				continue
			}
			for _, name := range names {
				field, ok := input.Fields()[name]
				if !ok {
					t.Errorf("%s(%s) has no field %s", mutation, argName, name)
				} else if _, nonNull := field.Type.(*graphql.NonNull); nonNull {
					t.Errorf("%s(%s.%s) is required, so null is already refused: drop it", mutation, argName, name)
				}
			}
		}
	}
}

// TestGraphQLRefusesNullForAPartialUpdateArgument is w2/122: a variable bound
// to null for a listed argument is refused, through an alias or a fragment;
// an omitted variable, a value, and a null for an unlisted argument pass.
func TestGraphQLRefusesNullForAPartialUpdateArgument(t *testing.T) {
	cases := []struct {
		name, doc string
		vars      map[string]any
		refused   bool
	}{
		{"null", `mutation($v: String) { updateDisk(id: "d", name: $v) { id } }`, map[string]any{"v": nil}, true},
		{"alias", `mutation($v: Int) { a: updateDisk(id: "d", sizeGB: $v) { id } }`, map[string]any{"v": nil}, true},
		{"fragment", `mutation($v: Boolean) { ...F } fragment F on Mutation { updateWebhookEndpoint(id: "w", enabled: $v) { id } }`, map[string]any{"v": nil}, true},
		{"inline fragment", `mutation($v: String) { ... { updateWebhookEndpoint(id: "w", url: $v) { id } } }`, map[string]any{"v": nil}, true},
		{"omitted", `mutation($v: String) { updateDisk(id: "d", name: $v) { id } }`, map[string]any{}, false},
		{"value", `mutation($v: String) { updateDisk(id: "d", name: $v) { id } }`, map[string]any{"v": "x"}, false},
		{"input field null", `mutation($v: Boolean) { updateOwnerNotificationSettings(input: {emailEnabled: $v}) { __typename } }`, map[string]any{"v": nil}, true},
		{"input field value", `mutation($v: Boolean) { updateOwnerNotificationSettings(input: {emailEnabled: $v}) { __typename } }`, map[string]any{"v": true}, false},
		{"input variable null member", `mutation($i: OwnerNotificationSettingsInput!) { updateOwnerNotificationSettings(input: $i) { __typename } }`, map[string]any{"i": map[string]any{"notificationsToSend": nil}}, true},
		{"input variable value", `mutation($i: OwnerNotificationSettingsInput!) { updateOwnerNotificationSettings(input: $i) { __typename } }`, map[string]any{"i": map[string]any{"notificationsToSend": "all"}}, false},
		{"registry credential null", `mutation($v: String) { updateRegistryCredential(id: "r", authToken: $v) { id } }`, map[string]any{"v": nil}, true},
		{"unlisted argument", `mutation($v: String) { updateWebhookEndpoint(id: "w", ownerId: $v) { id } }`, map[string]any{"v": nil}, false},
		{"other mutation", `mutation($v: String) { deleteDisk(id: $v) }`, map[string]any{"v": nil}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := mustParseGraphQL(t, c.doc)
			errs := nullPartialUpdateErrors(doc, selectGraphQLOperation(operationDefinitions(doc), ""), c.vars)
			if (len(errs) > 0) != c.refused {
				t.Fatalf("refused=%v, want %v: %v", len(errs) > 0, c.refused, errs)
			}
		})
	}
}
