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
	"sync"

	"github.com/graphql-go/graphql"
)

// A field a resolver completes itself (w22/130). graphql-go completes a list
// of objects one item at a time: for each it collects the selection into a
// new map, and for each selected field it builds the arguments and resolve
// info, calls the resolver and serializes the answer. A Metrics page's chart
// read answers about 1,441 {time, value} points a series, and on production
// that walk took 110 to 130 ms of a read. A resolver whose answer is such a
// list can write the field's JSON itself instead: Complete records it at the
// field's response path, the resolver returns nil, graphql-go writes null
// there and walks nothing beneath it, and Execute puts the JSON in the null's
// place once graphql-go has finished.

// completions are the answers one document's resolvers completed themselves.
type completions struct {
	mu   sync.Mutex
	done []completion
}

// completion is one field's JSON and the response path it answers.
type completion struct {
	path []any
	json json.RawMessage
}

type completionsKey struct{}

// Execute is graphql.Execute, with the fields its resolvers completed through
// Complete answered by the JSON they wrote. The result's JSON encoding is the
// one graphql-go's walk would have given.
func Execute(p graphql.ExecuteParams) *graphql.Result {
	c := &completions{}
	if p.Context == nil {
		p.Context = context.Background()
	}
	p.Context = context.WithValue(p.Context, completionsKey{}, c)
	result := graphql.Execute(p)
	for _, d := range c.done {
		put(result.Data, d.path, d.json)
	}
	return result
}

// Complete answers the field p resolves with the JSON build writes, when the
// document runs through Execute, and reports whether it did. The resolver
// then returns nil. build runs only when the answer can be put in place, and
// declines, with false, a selection it does not write byte for byte as
// graphql-go and encoding/json would, which the resolver then answers with
// values for graphql-go to walk.
func Complete(p graphql.ResolveParams, build func() (json.RawMessage, bool)) bool {
	if p.Context == nil {
		return false
	}
	c, _ := p.Context.Value(completionsKey{}).(*completions)
	if c == nil {
		return false
	}
	raw, ok := build()
	if !ok {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.done = append(c.done, completion{p.Info.Path.AsArray(), raw})
	return true
}

// put replaces the null graphql-go answered at path in data with raw. It does
// nothing when the path is not there, as when a field error nulled one of its
// parents, or when something other than null answers it.
func put(data any, path []any, raw json.RawMessage) {
	if len(path) == 0 {
		return
	}
	node := data
	for _, key := range path[:len(path)-1] {
		switch key := key.(type) {
		case string:
			m, _ := node.(map[string]any)
			node = m[key]
		case int:
			list, _ := node.([]any)
			if key < 0 || key >= len(list) {
				return
			}
			node = list[key]
		default:
			return
		}
	}
	m, _ := node.(map[string]any)
	key, _ := path[len(path)-1].(string)
	if answer, ok := m[key]; ok && answer == nil {
		m[key] = raw
	}
}
