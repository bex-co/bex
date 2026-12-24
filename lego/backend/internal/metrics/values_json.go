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

package metrics

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/graphql-go/graphql/language/ast"
)

// A series' values written as JSON in one pass (w22/130). The dashboard's
// chart reads answer about 1,441 points a series, and graphql-go's walk of
// them, a map and a resolver call per field per point, took 110 to 130 ms of
// a read on production. metricValuesJSON writes the bytes that walk and
// encoding/json would have written, for the selections the dashboard makes;
// any other selection or value is left to the walk.

// metricValueKey is one key of a MetricValue's answer: the response key and
// the field that answers it.
type metricValueKey struct{ key, field string }

// metricValueKeys reads what a values selection asks of each MetricValue, in
// the order encoding/json writes a completed object's keys: sorted. ok is
// false for a selection that is not a plain list of time, value and
// __typename, each perhaps aliased: a fragment, a directive or any other
// field. A response key named twice is answered once, by its first field, as
// graphql-go answers it.
func metricValueKeys(fields []*ast.Field) (keys []metricValueKey, ok bool) {
	for _, f := range fields {
		if f == nil {
			continue
		}
		if f.SelectionSet == nil {
			return nil, false
		}
		for _, sel := range f.SelectionSet.Selections {
			field, isField := sel.(*ast.Field)
			if !isField || field.Name == nil || len(field.Directives) > 0 || len(field.Arguments) > 0 {
				return nil, false
			}
			switch field.Name.Value {
			case "time", "value", "__typename":
			default:
				return nil, false
			}
			key := field.Name.Value
			if field.Alias != nil && field.Alias.Value != "" {
				key = field.Alias.Value
			}
			if !slices.ContainsFunc(keys, func(k metricValueKey) bool { return k.key == key }) {
				keys = append(keys, metricValueKey{key: key, field: field.Name.Value})
			}
		}
	}
	if len(keys) == 0 {
		return nil, false
	}
	slices.SortFunc(keys, func(a, b metricValueKey) int { return strings.Compare(a.key, b.key) })
	return keys, true
}

// metricValuesJSON is the JSON answer of a values field whose selection is
// fields: what graphql-go's walk of points and encoding/json would write. ok
// is false when it cannot write those bytes: a selection metricValueKeys
// declines, a timestamp encoding/json would escape, or an infinite value,
// which encoding/json refuses.
func metricValuesJSON(fields []*ast.Field, points []MetricPoint) (json.RawMessage, bool) {
	keys, ok := metricValueKeys(fields)
	if !ok {
		return nil, false
	}
	// About as many bytes as a point takes: each key quoted with its colon
	// and comma, an RFC 3339 time, a float64's longest form or the type name.
	perPoint := 2
	for _, k := range keys {
		perPoint += len(k.key) + 4 + 24
	}
	out := make([]byte, 0, 2+len(points)*perPoint)
	out = append(out, '[')
	for i, pt := range points {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, '{')
		for j, k := range keys {
			if j > 0 {
				out = append(out, ',')
			}
			out = append(out, '"')
			out = append(out, k.key...)
			out = append(out, '"', ':')
			switch k.field {
			case "time":
				if !plainJSONString(pt.Timestamp) {
					return nil, false
				}
				out = append(out, '"')
				out = append(out, pt.Timestamp...)
				out = append(out, '"')
			case "value":
				if out, ok = appendJSONFloat(out, pt.Value); !ok {
					return nil, false
				}
			default:
				out = append(out, '"')
				out = append(out, metricValueGQLType.Name()...)
				out = append(out, '"')
			}
		}
		out = append(out, '}')
	}
	return append(out, ']'), true
}

// plainJSONString reports whether encoding/json writes s as it is, between
// quotes: printable ASCII with no quote, backslash or the <, > and & it
// escapes for HTML.
func plainJSONString(s string) bool {
	for i := range len(s) {
		switch c := s[i]; {
		case c < 0x20 || c > 0x7e, c == '"', c == '\\', c == '<', c == '>', c == '&':
			return false
		}
	}
	return true
}

// appendJSONFloat appends f as encoding/json writes a float64, and null for
// NaN, which graphql-go answers for it. It declines an infinity, which
// encoding/json refuses to write.
func appendJSONFloat(b []byte, f float64) ([]byte, bool) {
	switch {
	case math.IsNaN(f):
		return append(b, "null"...), true
	case math.IsInf(f, 0):
		return b, false
	}
	format := byte('f')
	if abs := math.Abs(f); abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		format = 'e'
	}
	b = strconv.AppendFloat(b, f, format, -1, 64)
	if format == 'e' {
		// encoding/json writes e-7, not e-07.
		if n := len(b); b[n-4] == 'e' && b[n-3] == '-' && b[n-2] == '0' {
			b[n-2] = b[n-1]
			b = b[:n-1]
		}
	}
	return b, true
}
