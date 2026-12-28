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

package sniproxy

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The two proxies' own code keeps no copy of what this package does for both
// (w22/m1217): a copy is how the front doors drifted, a fix landing in one
// and missing the other (w1/m76, #226). Each name is a call the shared code
// makes, and the value is what a proxy calls instead.
var sharedCalls = map[string]string{
	"ReadProxySource":        "Admit",
	"AcquireSource":          "Admit",
	"AcquireHandshake":       "Admit",
	"ParseTrustedProxyCIDRs": "Environment.Load",
	"StreamBounds":           "Environment.Load",
	"DrainSeconds":           "Environment.Load",
	"SetHandshakeLimit":      "Config.NewLimiter",
	"SetWorkspaceLimit":      "Config.NewLimiter",
	"AddToScheme":            "NewManager",
	"NewControllerManagedBy": "Watch",
	"ControllerManagedBy":    "Watch",
}

func TestTheProxiesKeepNoCopyOfTheSharedCode(t *testing.T) {
	for _, dir := range []string{"../../cmd/pg-sni-proxy", "../../cmd/kv-sni-proxy"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.FuncDecl:
					if node.Name.Name == "Reconcile" {
						t.Errorf("%s: a Reconcile of its own; use sniproxy.Watcher", fset.Position(node.Pos()))
					}
				case *ast.CallExpr:
					if instead, ok := copiedCall(node); ok {
						t.Errorf("%s: calls what %s does; call that instead", fset.Position(node.Pos()), instead)
					}
				}
				return true
			})
		}
	}
}

// copiedCall reports what a proxy calls instead of call, when call is one the
// shared code makes: a name in sharedCalls, a controller manager built by
// hand, or a host name lowercased and dot-trimmed by hand (Hostname).
func copiedCall(call *ast.CallExpr) (instead string, ok bool) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	if instead, ok := sharedCalls[selector.Sel.Name]; ok {
		return instead, true
	}
	pkg, _ := selector.X.(*ast.Ident)
	switch {
	case selector.Sel.Name == "NewManager" && (pkg == nil || pkg.Name != "sniproxy"):
		return "sniproxy.NewManager", true
	case selector.Sel.Name == "ToLower" && pkg != nil && pkg.Name == "strings" && len(call.Args) == 1:
		if inner, ok := call.Args[0].(*ast.CallExpr); ok {
			if trim, ok := inner.Fun.(*ast.SelectorExpr); ok && trim.Sel.Name == "TrimSuffix" {
				return "sniproxy.Hostname", true
			}
		}
	}
	return "", false
}
