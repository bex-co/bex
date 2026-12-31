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
	"errors"
	"maps"
	"slices"
	"strconv"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

const (
	// blueprintSchemaWindow is how many list entries one schema validation
	// reads. The validator returns every refusal of what it read at once,
	// several for each entry, so a longer document is validated a window at a
	// time and stops at enough problems for an answer.
	blueprintSchemaWindow = 100
	// blueprintMaxRefusals stops it too. Each problem listed is one of up to
	// some 16 refusals, one or more for every kind of service and variable the
	// entry is not, so a file with fewer problems than an answer lists stays
	// far below it.
	blueprintMaxRefusals = 25_000
)

// blueprintSchemaCheck collects a document's schema problems.
type blueprintSchemaCheck struct {
	schema   *jsonschema.Schema
	source   *BlueprintSource
	window   int // list entries one validation reads
	windowed bool
	refusals int
	problems []BlueprintSourceProblem
	// seen holds the problems listed: an object's own fields are in every
	// window of its lists.
	seen map[BlueprintSourceProblem]bool
}

// blueprintSchemaProblems is what the pinned schema refuses in source. all is
// false when it stopped with some of a long document unread, at more than
// blueprintMaxProblems or blueprintMaxRefusals. A document is valid exactly
// when the schema accepts it whole. A service too long for one window that
// declares no type is read in each window as the kind that window fits best.
func blueprintSchemaProblems(schema *jsonschema.Schema, source *BlueprintSource, window int) (problems []BlueprintSourceProblem, all bool) {
	check := &blueprintSchemaCheck{schema: schema, source: source, window: window, seen: map[BlueprintSourceProblem]bool{}}
	check.visit(source.Value, nil, func(value any) any { return value })
	if check.windowed && len(check.problems) == 0 {
		check.refusals = 0
		check.validate(func() any { return source.Value }, nil)
	}
	return check.problems, !check.enough()
}

// enough reports whether to stop reading.
func (c *blueprintSchemaCheck) enough() bool {
	return len(c.problems) > blueprintMaxProblems || c.refusals > blueprintMaxRefusals
}

// visit validates value, one part of the document, in windows. within places a
// part of value in a document that has everything else but the other lists'
// entries. starts has one number for each step from the root to value: the
// index a list's part begins at, or 0 for a mapping's field.
func (c *blueprintSchemaCheck) visit(value any, starts []int, within func(any) any) {
	if blueprintListEntries(value) <= c.window {
		c.validate(func() any { return within(value) }, starts)
		return
	}
	c.windowed = true
	starts = slices.Clip(starts)
	switch value := value.(type) {
	case map[string]any:
		// The lists that fit a window are validated together; each longer
		// one is visited beside the object's own fields.
		var long []string
		for _, field := range slices.Sorted(maps.Keys(value)) {
			if blueprintListEntries(value[field]) > c.window {
				long = append(long, field)
			}
		}
		c.validate(func() any {
			short := maps.Clone(value)
			for _, field := range long {
				short[field] = blueprintWithoutListEntries(value[field])
			}
			return within(short)
		}, starts)
		for _, field := range long {
			c.visit(value[field], append(starts, 0), func(part any) any {
				object := blueprintWithoutListEntries(value).(map[string]any)
				object[field] = part
				return within(object)
			})
		}
	case []any:
		for start := 0; start < len(value) && !c.enough(); {
			end, entries := start, 0
			for end < len(value) {
				if entries += 1 + blueprintListEntries(value[end]); entries > c.window {
					break
				}
				end++
			}
			if end > start {
				c.validate(func() any { return within(value[start:end]) }, append(starts, start))
				start = end
				continue
			}
			c.visit(value[start], append(starts, start), func(part any) any { return within([]any{part}) })
			start++
		}
	}
}

// validate adds the problems of the document window returns, unless there are
// enough already. Render reads an unquoted true, false or number as its text
// wherever its schema wants a string, as go-yaml decodes one into a string
// field (w8-routine/469, w8-routine/m998): each one the schema refuses for
// wanting a string becomes its authored text in the source, and the window is
// validated again until no refusal names one. A field the schema types boolean
// or number never fails, so it keeps the value; an enum string field then fails
// its enum with the enum's message.
func (c *blueprintSchemaCheck) validate(window func() any, starts []int) {
	for !c.enough() {
		document := window()
		err := c.schema.Validate(document)
		if err == nil {
			return
		}
		var refusal *jsonschema.ValidationError
		if !errors.As(err, &refusal) {
			c.add(BlueprintSourceProblem{Code: "BLUEPRINT_SCHEMA_INVALID", Path: "#", Message: "Blueprint does not satisfy the reviewed Render schema"})
			return
		}
		var leaves []*jsonschema.ValidationError
		replaced := false
		visitBlueprintSchemaLeaves(refusal, document, func(leaf *jsonschema.ValidationError) {
			located := *leaf
			located.InstanceLocation = blueprintWindowLocation(document, leaf.InstanceLocation, starts)
			leaves = append(leaves, &located)
			replaced = c.source.plainTextWantingString(&located) || replaced
		})
		if replaced {
			continue // each pass leaves fewer booleans and numbers, so this ends
		}
		c.refusals += blueprintSchemaLeafCount(refusal)
		for _, leaf := range leaves {
			c.add(blueprintSchemaLeafProblems(leaf, c.source)...)
		}
		return
	}
}

func (c *blueprintSchemaCheck) add(problems ...BlueprintSourceProblem) {
	for _, problem := range problems {
		if !c.seen[problem] {
			c.seen[problem] = true
			c.problems = append(c.problems, problem)
		}
	}
}

// blueprintListEntries counts the entries of every list in value.
func blueprintListEntries(value any) int {
	entries := 0
	switch value := value.(type) {
	case map[string]any:
		for _, child := range value {
			entries += blueprintListEntries(child)
		}
	case []any:
		entries = len(value)
		for _, child := range value {
			entries += blueprintListEntries(child)
		}
	}
	return entries
}

// blueprintWithoutListEntries copies value with every list empty. The schema
// limits what a list holds and never how much, so the copy is refused only for
// what value is refused for.
func blueprintWithoutListEntries(value any) any {
	switch value := value.(type) {
	case map[string]any:
		object := make(map[string]any, len(value))
		for field, child := range value {
			object[field] = blueprintWithoutListEntries(child)
		}
		return object
	case []any:
		return []any{}
	default:
		return value
	}
}

// blueprintWindowLocation is where the value at location in a window is in the
// whole document. Down to the window's own part, only the lists that lead to
// it have entries.
func blueprintWindowLocation(window any, location []string, starts []int) []string {
	located := slices.Clone(location)
	for step := range min(len(location), len(starts)) {
		if list, ok := window.([]any); ok {
			index, err := strconv.Atoi(location[step])
			if err != nil || index >= len(list) {
				break
			}
			located[step] = strconv.Itoa(index + starts[step])
		}
		window = blueprintInstanceAt(window, location[step:step+1])
	}
	return located
}

// plainTextWantingString replaces the boolean or number that leaf refuses for
// wanting a string with its authored text, and reports whether it did.
func (source *BlueprintSource) plainTextWantingString(leaf *jsonschema.ValidationError) bool {
	refusal, ok := leaf.ErrorKind.(*kind.Type)
	location := leaf.InstanceLocation
	if !ok || !slices.Contains(refusal.Want, "string") || len(location) == 0 {
		return false
	}
	text, ok := source.plainText[source.authoredPath(renderSchemaPointer(location))]
	if !ok {
		return false
	}
	switch parent := blueprintInstanceAt(source.Value, location[:len(location)-1]).(type) {
	case map[string]any:
		parent[location[len(location)-1]] = text
		return true
	case []any:
		if index, err := strconv.Atoi(location[len(location)-1]); err == nil && index >= 0 && index < len(parent) {
			parent[index] = text
			return true
		}
	}
	return false
}
