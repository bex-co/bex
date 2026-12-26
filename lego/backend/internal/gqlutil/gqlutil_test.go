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
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/panics"
)

// findGraphQLFiles returns the internal/**/graphql.go fragments whose source
// satisfies match, relative to internal/. gqlutil itself is excluded — it is
// where the shared implementation is supposed to live.
func findGraphQLFiles(t *testing.T, match func(source string) bool) []string {
	t.Helper()
	root, err := filepath.Abs("..") // internal/gqlutil -> internal/
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Base(path) != "graphql.go" {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if strings.HasPrefix(rel, "gqlutil"+string(filepath.Separator)) {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if match(string(source)) {
			found = append(found, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

type pageItem struct{ ID string }

// pageSchema builds a one-query schema whose resolver pages `count` items
// through Page, exactly as a feature fragment's list resolver does. Driving the
// helper through a real executed schema (rather than calling it with a
// hand-built ResolveParams) is what makes these tests meaningful: graphql-go's
// own argument handling — an omitted optional argument is absent from the map,
// not zero — is half of the contract under test.
func pageSchema(t *testing.T, count int) graphql.Schema {
	t.Helper()
	items := make([]pageItem, 0, count)
	for i := range count {
		items = append(items, pageItem{ID: fmt.Sprintf("id-%03d", i)})
	}
	itemType := graphql.NewObject(graphql.ObjectConfig{
		Name:   "Item",
		Fields: graphql.Fields{"id": &graphql.Field{Type: graphql.String}},
	})
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{
			Name: "Query",
			Fields: graphql.Fields{
				"items": &graphql.Field{
					Type: graphql.NewList(itemType),
					Args: PageArgs(nil),
					Resolve: func(p graphql.ResolveParams) (any, error) {
						return Page(p, core.ZeroRefused, items, func(i pageItem) string { return i.ID }, ids.Deploy)
					},
				},
			},
		}),
	})
	if err != nil {
		t.Fatalf("build schema: %v", err)
	}
	return schema
}

// queryIDs executes the query and returns the resolved ids.
func queryIDs(t *testing.T, schema graphql.Schema, query string) []string {
	t.Helper()
	result := graphql.Do(graphql.Params{Schema: schema, RequestString: query})
	if len(result.Errors) > 0 {
		t.Fatalf("query %s: %v", query, result.Errors)
	}
	data, ok := result.Data.(map[string]any)
	if !ok {
		t.Fatalf("query %s: data = %#v", query, result.Data)
	}
	raw, ok := data["items"].([]any)
	if !ok {
		t.Fatalf("query %s: items = %#v", query, data["items"])
	}
	ids := make([]string, 0, len(raw))
	for _, entry := range raw {
		ids = append(ids, entry.(map[string]any)["id"].(string))
	}
	return ids
}

// TestPageWithNoArgumentsReturnsTheWholeListUnpaged pins the subtlest half of
// the contract. Page passes `cursorSet || limitSet` to StablePage rather than a
// constant true, so a caller naming NEITHER argument still receives every item
// — the behavior these list queries shipped with before pagination existed.
// Hardcoding that flag to true would silently truncate every unpaged caller at
// 20 items, and nothing else in the suite would notice.
func TestPageWithNoArgumentsReturnsTheWholeListUnpaged(t *testing.T) {
	schema := pageSchema(t, 50)
	if got := queryIDs(t, schema, `{ items { id } }`); len(got) != 50 {
		t.Fatalf("unpaged query returned %d items, want all 50", len(got))
	}
}

func TestPageAppliesTheDefaultLimitOnceEitherArgumentIsNamed(t *testing.T) {
	schema := pageSchema(t, 50)
	// Naming only the cursor opts into the windowed contract, so the default
	// limit applies even though no limit was given.
	got := queryIDs(t, schema, `{ items(cursor: "id-000") { id } }`)
	if len(got) != core.DefaultPageLimit {
		t.Fatalf("cursor-only query returned %d items, want the default %d", len(got), core.DefaultPageLimit)
	}
	// The cursor is exclusive: the window starts at the item after it.
	if got[0] != "id-001" {
		t.Fatalf("first item = %q, want id-001 (cursor is exclusive)", got[0])
	}
}

// TestPageRefusesALimitOutsideRendersBounds is w2/m1012: a limit outside
// [1, 100] is REST's 400 on every list that pages through Page, where it
// used to clamp and answer a page the caller did not ask for.
func TestPageRefusesALimitOutsideRendersBounds(t *testing.T) {
	schema := pageSchema(t, 200)
	for _, tc := range []struct {
		name  string
		query string
		want  int
	}{
		{name: "in range", query: `{ items(limit: 5) { id } }`, want: 5},
		{name: "at max", query: `{ items(limit: 100) { id } }`, want: core.MaxPageLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := queryIDs(t, schema, tc.query); len(got) != tc.want {
				t.Fatalf("%s returned %d items, want %d", tc.query, len(got), tc.want)
			}
		})
	}
	// Render's sentences, as REST's gate answers them (w6/361).
	for limit, want := range map[string]string{
		"0":   "limit must be greater than 0",
		"-7":  "invalid limit: negative",
		"101": "invalid limit: too large",
		"500": "invalid limit: too large",
	} {
		t.Run("refuses "+limit, func(t *testing.T) {
			result := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ items(limit: ` + limit + `) { id } }`})
			if len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Message, want) {
				t.Fatalf("limit %s = %v, want %q", limit, result.Errors, want)
			}
		})
	}
}

func TestPageWalksTheListWithSuccessiveCursors(t *testing.T) {
	schema := pageSchema(t, 25)
	first := queryIDs(t, schema, `{ items(limit: 10) { id } }`)
	if len(first) != 10 || first[0] != "id-000" {
		t.Fatalf("first page = %v", first)
	}
	second := queryIDs(t, schema, fmt.Sprintf(`{ items(limit: 10, cursor: %q) { id } }`, first[len(first)-1]))
	if len(second) != 10 || second[0] != "id-010" {
		t.Fatalf("second page = %v, want 10 items starting at id-010", second)
	}
	last := queryIDs(t, schema, fmt.Sprintf(`{ items(limit: 10, cursor: %q) { id } }`, second[len(second)-1]))
	if len(last) != 5 || last[0] != "id-020" {
		t.Fatalf("last page = %v, want the 5-item tail starting at id-020", last)
	}
	// An id of the list's kind that names no row, one deleted since its page
	// was read, yields an empty page: Render's end-of-list signal.
	if got := queryIDs(t, schema, `{ items(limit: 10, cursor: "dep-999") { id } }`); len(got) != 0 {
		t.Fatalf("a deleted row's cursor returned %d items, want an empty page", len(got))
	}
	// One that names no row and is no id of its kind the list could not have
	// issued: refused in REST's sentence (w6/392), with or without a limit.
	for _, query := range []string{`{ items(limit: 10, cursor: "id-999") { id } }`, `{ items(cursor: "id-999") { id } }`} {
		result := graphql.Do(graphql.Params{Schema: schema, RequestString: query})
		if len(result.Errors) != 1 || result.Errors[0].Message != `invalid cursor: "id-999"` {
			t.Fatalf("%s = %v, want invalid cursor", query, result.Errors)
		}
	}
}

// TestClampedLimitFloorsAnExplicitZero pins the clamp-policy reading of an
// explicit limit: 0: absent means the caller named nothing and keeps the
// default page; an explicit zero is a degenerate page size and floors at one,
// exactly like REST's `?limit=0` through core.PageParams. The presence-blind
// core.PageLimitOrDefault(gqlutil.Int(...)) composition answers the default
// page for both, which is how the GraphQL twins of the clamp-policy lists
// disagreed with their REST twins.
func TestClampedLimitFloorsAnExplicitZero(t *testing.T) {
	for _, tc := range []struct {
		name string
		args map[string]any
		want int
	}{
		{name: "absent keeps the default page", args: map[string]any{}, want: core.DefaultPageLimit},
		{name: "in range passes through", args: map[string]any{"limit": 7}, want: 7},
		{name: "explicit zero floors at one", args: map[string]any{"limit": 0}, want: 1},
		{name: "negative floors at one", args: map[string]any{"limit": -3}, want: 1},
		{name: "at max passes through", args: map[string]any{"limit": core.MaxPageLimit}, want: core.MaxPageLimit},
		{name: "above max clamps down", args: map[string]any{"limit": core.MaxPageLimit + 50}, want: core.MaxPageLimit},
		{name: "foreign type reads as absent", args: map[string]any{"limit": "7"}, want: core.DefaultPageLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClampedLimit(tc.args); got != tc.want {
				t.Fatalf("ClampedLimit(%v) = %d, want %d", tc.args, got, tc.want)
			}
		})
	}
}

func TestPageLimitRangeRejectsOutOfRangeValues(t *testing.T) {
	refused := core.ZeroRefused
	if got, set, err := PageLimitRange(map[string]any{}, refused); err != nil || set || got != 0 {
		t.Fatalf("absent PageLimitRange = (%d, %v, %v), want (0, false, nil)", got, set, err)
	}
	if got, err := PageLimitOrDefault(map[string]any{}, refused); err != nil || got != core.DefaultPageLimit {
		t.Fatalf("absent PageLimitOrDefault = (%d, %v), want (%d, nil)", got, err, core.DefaultPageLimit)
	}
	for _, valid := range []int{1, 20, core.MaxPageLimit} {
		got, set, err := PageLimitRange(map[string]any{"limit": valid}, refused)
		if err != nil || !set || got != valid {
			t.Errorf("PageLimitRange(%d) = (%d, %v, %v), want (%d, true, nil)", valid, got, set, err, valid)
		}
		gotDef, err := PageLimitOrDefault(map[string]any{"limit": valid}, refused)
		if err != nil || gotDef != valid {
			t.Errorf("PageLimitOrDefault(%d) = (%d, %v), want (%d, nil)", valid, gotDef, err, valid)
		}
	}
	for _, invalid := range []int{-5, -1, 0, core.MaxPageLimit + 1, 500} {
		if _, _, err := PageLimitRange(map[string]any{"limit": invalid}, refused); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("PageLimitRange(%d) err = %v, want ErrBadRequest", invalid, err)
		}
		if _, err := PageLimitOrDefault(map[string]any{"limit": invalid}, refused); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("PageLimitOrDefault(%d) err = %v, want ErrBadRequest", invalid, err)
		}
	}
	// A list that takes a zero reads it as its own page; the other values are
	// judged as before (w6/m1164).
	for _, zero := range []core.ZeroLimit{core.ZeroEmpty, core.ZeroFirstThousand, core.ZeroEveryRow} {
		if got, set, err := PageLimitRange(map[string]any{"limit": 0}, zero); err != nil || !set || got != int(zero) {
			t.Errorf("PageLimitRange(0) on a %d list = (%d, %v, %v), want (%d, true, nil)", zero, got, set, err, zero)
		}
		if got, err := PageLimitOrDefault(map[string]any{"limit": 0}, zero); err != nil || got != int(zero) {
			t.Errorf("PageLimitOrDefault(0) on a %d list = (%d, %v), want (%d, nil)", zero, got, err, zero)
		}
		if _, _, err := PageLimitRange(map[string]any{"limit": -1}, zero); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("PageLimitRange(-1) on a %d list err = %v, want ErrBadRequest", zero, err)
		}
	}
}

// TestPageIsTheOnlyPagingBlockLeftInTheGraphQLFragments guards the dedupe: the
// eight-line cursor/limit/StablePage block Page replaced existed in six
// verbatim copies, and a new list query is far more likely to be written by
// copying a neighbour than by reaching for this helper.
func TestPageIsTheOnlyPagingBlockLeftInTheGraphQLFragments(t *testing.T) {
	offenders := findGraphQLFiles(t, func(source string) bool {
		return strings.Contains(source, `p.Args["limit"].(int)`) &&
			strings.Contains(source, "core.StablePage(")
	})
	if len(offenders) > 0 {
		t.Fatalf("these GraphQL fragments re-implement the cursor/limit paging block instead of "+
			"calling gqlutil.Page:\n\t%s", strings.Join(offenders, "\n\t"))
	}
}

func TestIntReadsAnOptionalArgument(t *testing.T) {
	for _, tc := range []struct {
		name string
		args map[string]any
		want int
	}{
		{name: "present", args: map[string]any{"limit": 7}, want: 7},
		{name: "absent", args: map[string]any{}, want: 0},
		{name: "explicit zero", args: map[string]any{"limit": 0}, want: 0},
		{name: "negative passes through", args: map[string]any{"limit": -3}, want: -3},
		// graphql-go hands Int arguments through as int; anything else is a
		// foreign value and must not panic the resolver.
		{name: "wrong type yields zero", args: map[string]any{"limit": "7"}, want: 0},
		{name: "nil value yields zero", args: map[string]any{"limit": nil}, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Int(tc.args, "limit"); got != tc.want {
				t.Fatalf("Int = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestTimeField pins the wire shape w7/052 was filed about: GraphQL must emit
// the same RFC3339 instant REST does, not Go's default time.String() layout.
// The regression it guards is subtle — handing a time.Time to StrField still
// "works" (graphql-go coerces it to a string), it just produces
// "2026-07-18 04:56:00.96433 +0000 UTC", which no strict parser accepts.
//
// It also pins the fraction of a second (w6/308): REST and MCP write a
// time.Time through encoding/json, which keeps it, so a Blueprint created at
// …50.47167Z must not read …50Z on GraphQL alone.
func TestTimeField(t *testing.T) {
	type view struct {
		At    time.Time
		AtPtr *time.Time
	}
	instant := time.Date(2026, 12, 21, 5, 57, 50, 471670000, time.UTC)
	const want = "2026-12-21T05:57:50.47167Z"

	resolve := func(f *graphql.Field, v view) any {
		out, err := f.Resolve(graphql.ResolveParams{Source: v})
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		return out
	}

	value := TimeField(func(v view) any { return v.At })
	if got := resolve(value, view{At: instant}); got != want {
		t.Errorf("time.Time: got %v, want %s", got, want)
	}

	// The same instant through encoding/json, as REST and MCP send it.
	restJSON, err := json.Marshal(instant)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if got := resolve(value, view{At: instant}); `"`+fmt.Sprint(got)+`"` != string(restJSON) {
		t.Errorf("GraphQL %v and REST %s disagree on one instant", got, restJSON)
	}

	// A whole second has no fraction to keep, on either side.
	whole := instant.Truncate(time.Second)
	if got := resolve(value, view{At: whole}); got != "2026-12-21T05:57:50Z" {
		t.Errorf("whole second: got %v, want 2026-12-21T05:57:50Z", got)
	}

	// A zero time means "never". Emitting 0001-01-01T00:00:00Z would hand a
	// consumer a real-looking timestamp for a thing that never happened.
	if got := resolve(value, view{}); got != nil {
		t.Errorf("zero time: got %v, want nil", got)
	}

	ptr := TimeField(func(v view) any { return v.AtPtr })
	if got := resolve(ptr, view{AtPtr: &instant}); got != want {
		t.Errorf("*time.Time: got %v, want %s", got, want)
	}
	if got := resolve(ptr, view{AtPtr: nil}); got != nil {
		t.Errorf("nil *time.Time: got %v, want nil", got)
	}

	// Non-UTC input must still emit UTC, or the same instant would read
	// differently depending on the server's zone.
	zoned := time.FixedZone("UTC+8", 8*3600)
	if got := resolve(value, view{At: instant.In(zoned)}); got != want {
		t.Errorf("zoned time: got %v, want UTC %s", got, want)
	}
}

type scopeKey struct{}

// ScopeArg runs a field that takes the argument in scope(ctx, its value),
// surfaces a scope refusal, and leaves fields without it alone.
func TestScopeArgScopesOnlyFieldsTakingTheArgument(t *testing.T) {
	seen := func(p graphql.ResolveParams) (any, error) {
		v, _ := p.Context.Value(scopeKey{}).(string)
		return v, nil
	}
	scopedField := &graphql.Field{Type: graphql.String, Args: graphql.FieldConfigArgument{"serviceId": ReqArg(graphql.String)}, Resolve: seen}
	unscopedField := &graphql.Field{Type: graphql.String, Resolve: seen}
	fields := ScopeArg(graphql.Fields{"scoped": scopedField, "unscoped": unscopedField}, "serviceId", func(ctx context.Context, id string) (context.Context, error) {
		if id == "refused" {
			return ctx, errors.New("not a build source")
		}
		return context.WithValue(ctx, scopeKey{}, "scoped:"+id), nil
	})
	if fields["unscoped"] != unscopedField || fields["scoped"] == scopedField {
		t.Fatal("ScopeArg must copy the fields it wraps and return the others as they are")
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: fields})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{ scoped(serviceId:"bds-1") unscoped }`})
	data, _ := res.Data.(map[string]any)
	if res.HasErrors() || data["scoped"] != "scoped:bds-1" || data["unscoped"] != "" {
		t.Fatalf("data = %+v, errors %v", data, res.Errors)
	}
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{ scoped(serviceId:"refused") }`})
	if !res.HasErrors() || !strings.Contains(res.Errors[0].Message, "not a build source") {
		t.Fatalf("refused scope = %+v", res.Errors)
	}
}

// TestNilOnErrorRecoversAPanickingResolver: a resolver that panics, and one
// whose thunk does, each fail their own field with an error that carries
// nothing of the panic, and are counted once each, though NilOnError ran for
// two schemas that share the type (w36/016). Their siblings still resolve.
func TestNilOnErrorRecoversAPanickingResolver(t *testing.T) {
	crash := func() any { panic("panic-value-for-the-log-only") }
	field := func(resolve func() any) *graphql.Field {
		return &graphql.Field{Type: graphql.String, Resolve: func(graphql.ResolveParams) (any, error) { return resolve(), nil }}
	}
	lazy := func(resolve func() any) *graphql.Field {
		return field(func() any { return func() (any, error) { return resolve(), nil } })
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{
		"now": field(func() any { return "now" }), "later": lazy(func() any { return "later" }),
		"crashNow": field(crash), "crashLater": lazy(crash),
	}})})
	if err != nil {
		t.Fatal(err)
	}
	NilOnError(&schema)
	NilOnError(&schema)
	reg := prometheus.NewRegistry()
	panics.Register(reg)
	counted := func() (n float64) {
		families, err := reg.Gather()
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range families[0].GetMetric() {
			if m.GetLabel()[0].GetValue() == core.TransportGraphQL {
				n = m.GetCounter().GetValue()
			}
		}
		return n
	}

	before := counted()
	res := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ now later crashNow crashLater }`})
	if got, want := res.Data, map[string]any{"now": "now", "later": "later", "crashNow": nil, "crashLater": nil}; !reflect.DeepEqual(got, want) {
		t.Errorf("data = %#v, want %#v", got, want)
	}
	if len(res.Errors) != 2 {
		t.Errorf("errors = %v, want one for each crashing field", res.Errors)
	}
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "panic-value") {
			t.Errorf("the field error carries the panic value: %q", e.Message)
		}
	}
	if got := counted() - before; got != 2 {
		t.Errorf("counted %v panics, want 2", got)
	}
}

// TestNilOnErrorWrapsASharedFieldOnce: a field of a type that every schema of
// the process shares is wrapped for the first schema and left alone for each
// later one, which would otherwise add a call to every resolve and write a
// field the first may be serving (w34-routine/641). The later schema's own
// fields are wrapped as the first's are.
func TestNilOnErrorWrapsASharedFieldOnce(t *testing.T) {
	var depth int
	shared := graphql.NewObject(graphql.ObjectConfig{Name: "Shared", Fields: graphql.Fields{
		"depth": {Type: graphql.Int, Resolve: func(graphql.ResolveParams) (any, error) {
			depth = runtime.Callers(0, make([]uintptr, 1000))
			return depth, nil
		}},
	}})
	build := func() graphql.Schema {
		t.Helper()
		schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{
			"shared": {Type: shared, Resolve: func(graphql.ResolveParams) (any, error) { return struct{}{}, nil }},
			"value":  {Type: shared, Resolve: func(graphql.ResolveParams) (any, error) { return struct{}{}, errors.New("refused") }},
		}})})
		if err != nil {
			t.Fatal(err)
		}
		NilOnError(&schema)
		return schema
	}
	query := func(schema graphql.Schema) int {
		t.Helper()
		depth = 0
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ shared { depth } value { depth } }`})
		if data := res.Data.(map[string]any); depth == 0 || data["value"] != nil || len(res.Errors) != 1 {
			t.Fatalf("answered %v %v, want the depth, and null for the refused value", res.Data, res.Errors)
		}
		return depth
	}
	first := build()
	once := query(first)
	for range 3 {
		later := build()
		if got := query(later); got != once {
			t.Fatalf("a later schema resolves the shared field %d calls deep, want %d", got, once)
		}
	}
	if got := query(first); got != once {
		t.Errorf("building later schemas left the first resolving the shared field %d calls deep, want %d", got, once)
	}
}
