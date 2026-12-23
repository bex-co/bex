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

package savedsearch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

// scopeSteps are the calls that resolve, authorize or order a logs or metrics
// read's scope: openLogRead and openMetricRead make them, in the order each
// read keeps.
var scopeSteps = map[string]bool{
	"ResolveScope": true, "FilterScope": true, "ResolveNamed": true,
	"resolveLogScope": true, "loadProjectLogResources": true, "resolveNamedResources": true, "filterReadableLogResources": true,
	"loadMetricScope": true, "loadMetricScopeResources": true, "loadProjectMetricsResources": true, "authorizeScopeActivity": true,
	"namedResources": true, "namedDatastoreResources": true, "authorizeFilterTargets": true, "argumentsBeforeResource": true,
}

// TestReadAdaptersOpenTheirScopeThroughOneFlow fails when a REST, GraphQL or
// MCP adapter of logs or metrics resolves a scope itself instead of handing
// its read to its package's flow (openLogRead, openMetricRead), so which
// refusal a read answers first stays one edit, not one per surface
// (w22/m1218). An adapter may name an authorization for the flow to make
// (metricRead.named), never call it.
func TestReadAdaptersOpenTheirScopeThroughOneFlow(t *testing.T) {
	adapters := []string{
		"../logs/rest.go", "../logs/graphql.go", "../logs/mcp.go",
		"../metrics/rest.go", "../metrics/graphql.go", "../metrics/mcp.go", "../metrics/bandwidth_sources.go",
	}
	for _, path := range adapters {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var name string
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			}
			if scopeSteps[name] {
				t.Errorf("%s calls %s: open the read through the package's flow instead", filepath.Base(filepath.Dir(path))+"/"+filepath.Base(path), name)
			}
			return true
		})
	}
}
