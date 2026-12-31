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

package apps

import (
	"fmt"
	"maps"
	"math"
	"math/rand"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// allocatedBy is every byte run allocates, freed or not.
func allocatedBy(run func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	run()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// blueprintOf is n services with the fields service returns.
func blueprintOf(n int, service func(int) string) string {
	var b strings.Builder
	b.WriteString("services:\n")
	for i := range n {
		fmt.Fprintf(&b, "- {type: web, name: s%d, runtime: docker, %s}\n", i, service(i))
	}
	return b.String()
}

func listOf(field string, n int, entry string) string {
	return field + ": [" + strings.Repeat(entry+",", n-1) + entry + "]"
}

// A Blueprint's compile takes memory in proportion to the compiler's budgets,
// whatever the file holds.
func TestBlueprintCompileAllocatesWithinItsBudgets(t *testing.T) {
	if _, _, problems := CompileBlueprintIR("services: []"); len(problems) > 0 {
		t.Fatal(problems) // also loads the schema and the registry
	}
	long := strings.Repeat("x", 200_000)
	for _, c := range []struct{ name, manifest, code string }{
		{"a long key over many values", "? " + strings.Repeat("k", 40_000) + "\n: " + listOf("", 9_999, "a")[2:], "BLUEPRINT_YAML_TEXT"},
		{"a long key over many refused values", "? " + strings.Repeat("k", 40_000) + "\n: " + listOf("", 9_999, `"\0"`)[2:], "BLUEPRINT_YAML_TEXT"},
		{"many refused envVars", blueprintOf(4, func(int) string { return listOf("envVars", 8_125, "{a: b}") }), "BLUEPRINT_MORE_PROBLEMS"},
		{"many refused envVars of an untyped service", "services: [{" + listOf("envVars", 9_999, "a") + "}]", "BLUEPRINT_MORE_PROBLEMS"},
		{"many refused projects", listOf("projects", 9_999, "{a: b}"), "BLUEPRINT_MORE_PROBLEMS"},
		{"many numbers that want strings", blueprintOf(4, func(int) string { return listOf("domains", 8_125, "1") }), "BLUEPRINT_MORE_PROBLEMS"},
		{"an aliased plan", "x: &a X" + long + "\n" + blueprintOf(490, func(int) string { return "plan: *a" }), "BLUEPRINT_YAML_TEXT"},
		{"an aliased env value", blueprintOf(8, func(i int) string {
			if i == 0 {
				return "dockerCommand: &a " + long
			}
			return listOf("envVars", 2_000, "{key: A, value: *a}")
		}), "BLUEPRINT_YAML_TEXT"},
		{"an aliased host", blueprintOf(8, func(i int) string {
			if i == 0 {
				return "dockerCommand: &a " + long[:1_500] + ".com"
			}
			return listOf("domains", 1_400, "*a")
		}), "BLUEPRINT_MORE_PROBLEMS"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var problems []BlueprintSourceProblem
			got := allocatedBy(func() { _, _, problems = CompileBlueprintIR(c.manifest) })
			t.Logf("%d bytes: %d MiB allocated, %d problems", len(c.manifest), got>>20, len(problems))
			if !slices.ContainsFunc(problems, func(p BlueprintSourceProblem) bool { return p.Code == c.code }) {
				t.Errorf("no %s among %d problems", c.code, len(problems))
			}
			if len(problems) > blueprintMaxProblems+1 {
				t.Errorf("%d problems listed, want at most %d and the note that there are more", len(problems), blueprintMaxProblems)
			}
			if limit := uint64(128 << 20); got > limit {
				t.Errorf("allocated %d MiB, want at most %d", got>>20, limit>>20)
			}
		})
	}
}

// The text budget is far above what a file without aliases spells out, even
// one at the location budget with the longest paths a list can have, and
// above an environment block that every service of a large file shares.
func TestBlueprintTextBudgetAdmitsLargeFiles(t *testing.T) {
	var deep strings.Builder
	deep.WriteString("projects:\n")
	for i := range 7 {
		fmt.Fprintf(&deep, "- {name: p%d, environments: [{name: e, services: [{type: web, name: s%d, runtime: docker, buildFilter: {%s}}]}]}\n", i, i, listOf("ignoredPaths", 10_000, "a"))
	}
	shared := blueprintOf(400, func(i int) string {
		if i > 0 {
			return "envVars: *shared"
		}
		return "envVars: &shared [" + strings.Repeat("{key: A, value: "+strings.Repeat("v", 1_000)+"},", 30) + "]"
	})
	for name, manifest := range map[string]string{"long paths": deep.String(), "a shared environment": shared} {
		if _, _, problems := CompileBlueprintIR(manifest); len(problems) > 0 {
			t.Errorf("%s: %d problems, first %+v", name, len(problems), problems[0])
		}
	}
}

func TestBlueprintProblemsAreListedUpToALimit(t *testing.T) {
	refused := func(n int) []BlueprintSourceProblem {
		_, problems := CompileBlueprintSource(blueprintOf(1, func(int) string { return listOf("domains", n, "{}") }))
		return problems
	}
	if problems := refused(blueprintMaxProblems); len(problems) != blueprintMaxProblems || slices.ContainsFunc(problems, func(p BlueprintSourceProblem) bool { return p.Code != "BLUEPRINT_SCHEMA_INVALID" }) {
		t.Fatalf("%d refusals are listed as %d, last %+v", blueprintMaxProblems, len(problems), problems[len(problems)-1])
	}
	for _, n := range []int{blueprintMaxProblems + 1, 5 * blueprintSchemaWindow} {
		problems := refused(n)
		if len(problems) != blueprintMaxProblems+1 {
			t.Fatalf("%d refusals are listed as %d, want %d and a note", n, len(problems), blueprintMaxProblems)
		}
		if first, last := problems[0], problems[blueprintMaxProblems]; first.Path != "#/services/0/domains/0" || last.Code != "BLUEPRINT_MORE_PROBLEMS" || !strings.Contains(last.Message, "only the first 100 problems are listed") {
			t.Fatalf("listed from %+v to %+v", first, last)
		}
	}
}

// A problem past the first window is at its own place in the file.
func TestBlueprintProblemsAreLocatedInALongFile(t *testing.T) {
	var b strings.Builder
	b.WriteString("services:\n- {type: worker, name: first, runtime: docker}\n- type: web\n  name: s\n  runtime: docker\n  envVars:\n")
	for i := range 3 * blueprintSchemaWindow {
		field := "value"
		if i == 2*blueprintSchemaWindow+7 {
			field = "fromGroup"
		}
		fmt.Fprintf(&b, "  - {key: K%d, %s: v}\n", i, field)
	}
	_, problems := CompileBlueprintSource(b.String())
	index := 2*blueprintSchemaWindow + 7
	want := fmt.Sprintf("#/services/1/envVars/%d/key", index)
	if len(problems) != 1 || problems[0].Path != want || problems[0].Line != 7+index || !strings.Contains(problems[0].Message, fmt.Sprintf("'/services/1/envVars/%d'", index)) {
		t.Fatalf("problems = %+v, want one at %s on line %d", problems, want, 7+index)
	}
}

const windowedBlueprint = `
previews: {generation: off}
services:
- {type: web, name: a, runtime: node, buildCommand: b, startCommand: c, domains: [a.example.com, b.example.com], buildFilter: {paths: [a, b], ignoredPaths: [c]}, envVars: [{key: A, value: b}, {key: B, generateValue: true}, {fromGroup: g}, {key: D, fromDatabase: {name: d, property: host}}, {key: E, fromService: {name: a, type: web, property: host}}]}
- {type: web, name: s, runtime: static, buildCommand: b, staticPublishPath: p, headers: [{path: /*, name: X, value: y}], routes: [{type: rewrite, source: /a, destination: /b}]}
- {type: cron, name: c, runtime: docker, schedule: "* * * * *", envVars: [{key: A, value: b}]}
- {type: keyvalue, name: k, ipAllowList: [{source: 0.0.0.0/0, description: all}]}
databases:
- {name: d, ipAllowList: [], readReplicas: [{name: r}]}
envVarGroups:
- {name: g, envVars: [{key: X, value: y}, {key: Y, generateValue: true}]}
projects:
- name: p
  environments:
  - name: e
    services: [{type: pserv, name: ps, runtime: go, buildCommand: b, startCommand: c, envVars: [{key: A, value: b}]}]
`

// changedBlueprint copies value with some fields renamed, dropped or given
// another type, and some list entries repeated. A field named in keep stays.
func changedBlueprint(r *rand.Rand, value any, chance float64, keep string) any {
	if r.Float64() < chance {
		others := []any{true, 5, "x", nil, []any{true, "a", 1}, map[string]any{"key": true}, []any{map[string]any{"key": "K"}, map[string]any{"fromGroup": 3}}}
		return others[r.Intn(len(others))]
	}
	switch value := value.(type) {
	case map[string]any:
		object := map[string]any{}
		for _, field := range slices.Sorted(maps.Keys(value)) {
			if field == keep {
				object[field] = value[field]
				continue
			}
			child := changedBlueprint(r, value[field], chance, keep)
			switch roll := r.Float64(); {
			case roll < chance/2:
			case roll < chance:
				object[field+"x"] = child
			default:
				object[field] = child
			}
		}
		return object
	case []any:
		var list []any
		for _, entry := range value {
			for range 1 + r.Intn(3) {
				list = append(list, changedBlueprint(r, entry, chance, keep))
			}
		}
		return list
	default:
		return value
	}
}

// Reading a document in windows finds what reading it whole finds, and leaves
// the same value. Where a service's type is changed too, both refuse it, but
// may read it as different kinds of service.
func TestBlueprintSchemaWindowsFindWhatTheWholeFinds(t *testing.T) {
	schema, err := renderBlueprintSchemaOnce()
	if err != nil {
		t.Fatal(err)
	}
	var base any
	if err := yaml.Unmarshal([]byte(windowedBlueprint), &base); err != nil {
		t.Fatal(err)
	}
	valid, refused := 0, 0
	for seed := range 200 {
		typed := seed%4 != 0
		keep := ""
		if typed {
			keep = "type"
		}
		r := rand.New(rand.NewSource(int64(seed)))
		manifest, err := yaml.Marshal(changedBlueprint(r, base, []float64{0, 0.005, 0.02}[seed%3], keep))
		if err != nil {
			t.Fatal(err)
		}
		read := func(window int) ([]BlueprintSourceProblem, any) {
			source, problems := parseBlueprintSource(string(manifest))
			if len(problems) > 0 {
				t.Fatalf("seed %d: %+v", seed, problems[0])
			}
			problems, _ = blueprintSchemaProblems(schema, source, window)
			return sortBlueprintSourceProblems(problems), source.Value
		}
		whole, value := read(math.MaxInt)
		if len(whole) == 0 {
			valid++
		} else {
			refused++
		}
		for _, window := range []int{1, 3, 10} {
			problems, windowValue := read(window)
			if (len(whole) == 0) != (len(problems) == 0) {
				t.Fatalf("seed %d, window %d: %d problems of %d", seed, window, len(problems), len(whole))
			}
			if !typed {
				continue
			}
			if len(whole) > blueprintMaxProblems {
				if len(problems) <= blueprintMaxProblems {
					t.Fatalf("seed %d, window %d: stopped at %d problems of %d", seed, window, len(problems), len(whole))
				}
				continue
			}
			if !slices.Equal(problems, whole) || !reflect.DeepEqual(windowValue, value) {
				only := func(a, b []BlueprintSourceProblem) []BlueprintSourceProblem {
					return slices.DeleteFunc(slices.Clone(a), func(p BlueprintSourceProblem) bool { return slices.Contains(b, p) })
				}
				t.Fatalf("seed %d, window %d: only windowed %+v, only whole %+v\n%s", seed, window, only(problems, whole), only(whole, problems), manifest)
			}
		}
	}
	if valid < 40 || refused < 40 {
		t.Fatalf("compared %d valid and %d refused documents, want 40 of each", valid, refused)
	}
}
