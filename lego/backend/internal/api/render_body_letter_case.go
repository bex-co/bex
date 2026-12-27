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
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/routers"
)

// sentBodyKey is a body key a refusal may repeat.
var sentBodyKey = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,80}$`)

// bodyLetterCaseRefusal is the refusal of a JSON body that writes a property
// its operation's schema declares in a letter case the schema does not, and
// empty for any other body. The contract checks a body field under its exact
// name, while encoding/json takes a key that differs only in letter case for
// the same field, the last such key winning: a field reaches a handler only
// as the contract spells it, so the value a handler decodes is the value the
// contract checked, whichever way the handler decodes. A key that names no
// declared property in any case is the contract's and the handler's to judge.
// It reads the body r carries and leaves an unread copy in its place;
// validationRequest carries the media type the contract judged it as.
func bodyLetterCaseRefusal(route *routers.Route, r, validationRequest *http.Request) string {
	if operationHasNoBody(route) || route.Operation.RequestBody.Value == nil || !requestHasBody(r) {
		return ""
	}
	media := route.Operation.RequestBody.Value.Content.Get(validationRequest.Header.Get("Content-Type"))
	if media == nil || media.Schema == nil {
		return ""
	}
	data, err := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(data))
	if err != nil {
		return invalidJSONBody
	}
	var body any
	if json.Unmarshal(data, &body) != nil {
		// Not JSON: a multipart body, whose parts the contract judged itself.
		return ""
	}
	sent, declared, found := letterCaseVariant(body, media.Schema)
	switch {
	case !found:
		return ""
	case sentBodyKey.MatchString(sent):
		return fmt.Sprintf("request body field %q must be spelled %q", sent, declared)
	default:
		return fmt.Sprintf("a request body field must be spelled %q", declared)
	}
}

// letterCaseVariant finds in value, at any depth, a key schema does not
// declare that equals a declared property but for letter case, as
// encoding/json compares them (strings.EqualFold), and the property it names.
// Keys are visited in sorted order, so the answer is the same on every call.
func letterCaseVariant(value any, schema *openapi3.SchemaRef) (sent, declared string, found bool) {
	if schema == nil || schema.Value == nil {
		return "", "", false
	}
	switch value := value.(type) {
	case map[string]any:
		properties := map[string][]*openapi3.SchemaRef{}
		var additional []*openapi3.SchemaRef
		eachSchemaBranch(schema.Value, func(branch *openapi3.Schema) {
			for name, property := range branch.Properties {
				properties[name] = append(properties[name], property)
			}
			if branch.AdditionalProperties.Schema != nil {
				additional = append(additional, branch.AdditionalProperties.Schema)
			}
		})
		names := slices.Sorted(maps.Keys(properties))
		for _, key := range slices.Sorted(maps.Keys(value)) {
			children, ok := properties[key]
			if !ok {
				for _, name := range names {
					if strings.EqualFold(key, name) {
						return key, name, true
					}
				}
				children = additional
			}
			for _, child := range children {
				if sent, declared, found = letterCaseVariant(value[key], child); found {
					return sent, declared, true
				}
			}
		}
	case []any:
		var items []*openapi3.SchemaRef
		eachSchemaBranch(schema.Value, func(branch *openapi3.Schema) {
			if branch.Items != nil {
				items = append(items, branch.Items)
			}
		})
		for _, element := range value {
			for _, item := range items {
				if sent, declared, found = letterCaseVariant(element, item); found {
					return sent, declared, true
				}
			}
		}
	}
	return "", "", false
}

// eachSchemaBranch visits schema and every schema its allOf, oneOf and anyOf
// combine, at any depth: a key any of them declares is a declared key.
func eachSchemaBranch(schema *openapi3.Schema, visit func(*openapi3.Schema)) {
	visit(schema)
	for _, branches := range []openapi3.SchemaRefs{schema.AllOf, schema.OneOf, schema.AnyOf} {
		for _, branch := range branches {
			if branch != nil && branch.Value != nil {
				eachSchemaBranch(branch.Value, visit)
			}
		}
	}
}
