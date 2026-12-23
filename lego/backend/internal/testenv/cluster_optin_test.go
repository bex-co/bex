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

package testenv

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// notAnOptIn are the variables that ask for no test by name: a shell's
// kubeconfig, and what every test run is given (scripts/backend-test-deps.sh
// env, backend-test.yml).
var notAnOptIn = map[string]bool{
	"KUBECONFIG": true, RequireEnv: true, "BEX_TEST_DB_URI": true, "BEX_TEST_OPENFGA_URL": true,
	"BEX_TEST_OPENBAO_KV_URL": true, "BEX_TEST_OPENBAO_KV_TOKEN": true, "BEX_TEST_LOKI_URL": true, "BEX_TEST_PROM_URL": true,
}

// ambientConfig are the functions, by import path, that load the cluster
// KUBECONFIG names without being told which.
var ambientConfig = map[string]map[string]bool{
	"sigs.k8s.io/controller-runtime":                   {"GetConfig": true, "GetConfigOrDie": true},
	"sigs.k8s.io/controller-runtime/pkg/client/config": {"GetConfig": true, "GetConfigOrDie": true, "GetConfigWithContext": true},
	"k8s.io/client-go/tools/clientcmd":                 {"NewDefaultClientConfigLoadingRules": true, "RecommendedConfigPathEnvVar": true},
}

// ambientClusterFuncs returns each function of a test file that uses the
// cluster KUBECONFIG names, and whether it first skips unless a variable of
// its own is set.
func ambientClusterFuncs(file *ast.File) map[string]bool {
	ambient := map[string]map[string]bool{} // by the name the file imports it as
	for _, spec := range file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		name := path.Base(importPath)
		if name == "controller-runtime" {
			name = "controllerruntime"
		}
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if funcs := ambientConfig[importPath]; funcs != nil {
			ambient[name] = funcs
		}
	}
	found := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		readFrom := map[string]string{} // a local -> the variable it holds
		optedIn := false
		use := func() {
			if _, seen := found[fn.Name.Name]; !seen { // the first use decides
				found[fn.Name.Name] = optedIn
			}
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool { // in source order
			switch n := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					// v, ok := os.LookupEnv(…) is one read for two locals.
					if id, ok := lhs.(*ast.Ident); ok {
						readFrom[id.Name] = envRead(n.Rhs[min(i, len(n.Rhs)-1)])
					}
				}
			case *ast.IfStmt:
				optedIn = optedIn || skips(n.Body) && readsAnOptIn(n, readFrom)
			case *ast.CallExpr:
				if envRead(n) == "KUBECONFIG" {
					use()
				}
			case *ast.SelectorExpr:
				if pkg, ok := n.X.(*ast.Ident); ok && ambient[pkg.Name][n.Sel.Name] {
					use()
				}
			}
			return true
		})
	}
	return found
}

// envRead is the variable e reads with os.Getenv or os.LookupEnv, or "".
func envRead(e ast.Expr) string {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return ""
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || (sel.Sel.Name != "Getenv" && sel.Sel.Name != "LookupEnv") {
		return ""
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok {
		return ""
	}
	name, _ := strconv.Unquote(lit.Value)
	return name
}

// skips says whether body skips the test as an opt-in does, with t.Skip:
// testenv.Skip is for a dependency every run is given.
func skips(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "Skip") {
			pkg, ok := sel.X.(*ast.Ident)
			found = found || ok && pkg.Name != "testenv"
		}
		return !found
	})
	return found
}

// readsAnOptIn says whether the condition reads a variable of the test's own.
func readsAnOptIn(cond *ast.IfStmt, readFrom map[string]string) bool {
	found := false
	inspect := func(n ast.Node) bool {
		name := ""
		switch n := n.(type) {
		case *ast.CallExpr:
			name = envRead(n)
		case *ast.Ident:
			name = readFrom[n.Name]
		}
		found = found || name != "" && !notAnOptIn[name]
		return !found
	}
	if cond.Init != nil {
		ast.Inspect(cond.Init, inspect)
	}
	ast.Inspect(cond.Cond, inspect)
	return found
}

// A KUBECONFIG left exported may name production's cluster, and a database
// test run sets every other variable a test reads, so neither asks for a test
// that uses that cluster. TestLiveAcceptance took them as consent and ran a
// reconciler against production (w36/026). The operator module is outside
// this scan: its suite would not run this test.
func TestATestThatUsesKubeconfigsClusterHasAnOptInOfItsOwn(t *testing.T) {
	root := filepath.Join("..", "..") // lego/backend
	fset := token.NewFileSet()
	found := map[string]bool{}
	err := filepath.WalkDir(root, func(dir string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		if d.Name() == "testdata" {
			return filepath.SkipDir
		}
		pkgs, err := parser.ParseDir(fset, dir, nil, 0)
		if err != nil {
			return err
		}
		for _, pkg := range pkgs {
			for name, file := range pkg.Files {
				if !strings.HasSuffix(name, "_test.go") {
					continue
				}
				for fn, optedIn := range ambientClusterFuncs(file) {
					found[fn] = true
					if !optedIn {
						t.Errorf("%s: %s uses the cluster KUBECONFIG names without an opt-in: first t.Skip unless a variable of its own is set (as TestLiveAcceptance does with BEX_LIVE_ACCEPTANCE), and pass the config to helpers", name, fn)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !found["TestLiveAcceptance"] || !found["TestManagedPostgresRecoveryDrill"] {
		t.Errorf("the scan found %v: it no longer sees the tests that use KUBECONFIG's cluster", found)
	}
}

func TestAmbientClusterFuncsTellsAnOptInFromASharedVariable(t *testing.T) {
	const imports = `package p
import (
	"os"
	"k8s.io/client-go/tools/clientcmd"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/config"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)
`
	for name, tc := range map[string]struct {
		body string
		want map[string]bool
	}{
		"KUBECONFIG and the test database alone": {`
			if os.Getenv("BEX_TEST_DB_URI") == "" { testenv.Skip(t, "") }
			if os.Getenv("KUBECONFIG") == "" { t.Skip("") }
			ctrl.GetConfig()`, map[string]bool{"f": false}},
		"both skipped with t.Skip": {`
			db, kc := os.Getenv("BEX_TEST_DB_URI"), os.Getenv("KUBECONFIG")
			if db == "" || kc == "" { t.Skip("") }`, map[string]bool{"f": false}},
		"no check at all":           {`config.GetConfigOrDie()`, map[string]bool{"f": false}},
		"clientcmd's default rules": {`clientcmd.NewDefaultClientConfigLoadingRules()`, map[string]bool{"f": false}},
		"an opt-in after the use": {`
			cfg, _ := ctrl.GetConfig()
			if os.Getenv("BEX_OWN") == "" { t.Skip("") }`, map[string]bool{"f": false}},
		"a variable of its own that does not skip": {`
			if os.Getenv("BEX_OWN") == "" { t.Log("") }
			ctrl.GetConfig()`, map[string]bool{"f": false}},
		"an opt-in": {`
			if os.Getenv("BEX_OWN") != "1" { t.Skip("") }
			if os.Getenv("KUBECONFIG") == "" { t.Fatal("") }
			ctrl.GetConfig()`, map[string]bool{"f": true}},
		"an opt-in held in a local": {`
			ns := os.Getenv("BEX_OWN")
			if ns == "" { t.Skip("") }
			clientcmd.BuildConfigFromFlags("", os.Getenv("KUBECONFIG"))`, map[string]bool{"f": true}},
		"an opt-in looked up": {`
			if _, ok := os.LookupEnv("BEX_OWN"); !ok { t.Skipf("") }
			ctrl.GetConfig()`, map[string]bool{"f": true}},
		"a kubeconfig variable of its own": {`
			kc := os.Getenv("BEX_TEST_KUBECONFIG")
			if kc == "" { t.Skip("") }
			clientcmd.BuildConfigFromFlags("", kc)`, map[string]bool{}},
	} {
		t.Run(name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), "f_test.go", imports+"func f() {"+tc.body+"\n}\n", 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := ambientClusterFuncs(file); !maps.Equal(got, tc.want) {
				t.Errorf("ambientClusterFuncs = %v, want %v", got, tc.want)
			}
		})
	}
}
