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

package core

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// twoFactorExemptCallers is the closed set of verbs that skip the workspace
// two-factor and Google-login gate: what a blocked member must still reach to
// see why and fix it. A call anywhere else lets a member without the required
// sign-in act in the workspace, so adding one is a security decision: add it
// here with the reason, in the same change.
var twoFactorExemptCallers = map[string]string{
	"workspaces.Service.List":              "a blocked member lists their workspaces to learn which one requires 2FA",
	"workspaces.Service.CurrentUser":       "a blocked member can still ask who they are",
	"workspaces.Service.ListOrganizations": "the switcher's organization entries, membership-scoped to the caller",
	"workspaces.Service.GetOrganization":   "one organization the caller belongs to, membership-scoped",
	"members.Service.LeaveWorkspace":       "a member the requirement blocks can still leave rather than enroll",
}

func TestTwoFactorExemptCallersAreTheClosedSet(t *testing.T) {
	got := map[string]bool{}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "testdata" || strings.HasPrefix(name, ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil || !bytes.Contains(src, []byte("WithTwoFactorExempt")) {
			return err
		}
		for _, caller := range twoFactorExemptCallSites(t, path, src) {
			got[caller] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for caller := range got {
		if _, ok := twoFactorExemptCallers[caller]; !ok {
			t.Errorf("%s refers to core.WithTwoFactorExempt but is not in twoFactorExemptCallers: "+
				"it would skip the workspace 2FA/Google-login gate; add it there with the reason, or drop the call", caller)
		}
	}
	for caller := range twoFactorExemptCallers {
		if !got[caller] {
			t.Errorf("twoFactorExemptCallers lists %s, which no longer refers to core.WithTwoFactorExempt; remove the entry", caller)
		}
	}
}

// The detector itself: every reference counts, not only a direct call, and
// each is named by its enclosing declaration: a method, a plain function, a
// closure inside a method, a package-level var holding a closure, the
// function passed as a value, and a same-named wrapper outside core.
func TestTwoFactorExemptCallSitesNamesTheEnclosingDeclaration(t *testing.T) {
	src := `package workspaces
import "github.com/bex-co/bex/lego/backend/internal/core"
func (s *Service) Grant(ctx context.Context) { ctx = core.WithTwoFactorExempt(ctx) }
func helper(ctx context.Context) { _ = core.WithTwoFactorExempt(ctx) }
func (s Service) Later(ctx context.Context) { go func() { core.WithTwoFactorExempt(ctx) }() }
func (s *Service) Clean(ctx context.Context) { _ = core.WithSomethingElse(ctx) }
var wrap = func(ctx context.Context) context.Context { return core.WithTwoFactorExempt(ctx) }
var exempt, other = core.WithTwoFactorExempt, 1
func (s *Service) Passes(ctx context.Context) { apply(ctx, core.WithTwoFactorExempt) }
func WithTwoFactorExempt(ctx context.Context) context.Context { return core.WithTwoFactorExempt(ctx) }
`
	got := twoFactorExemptCallSites(t, "x.go", []byte(src))
	slices.Sort(got)
	want := []string{"workspaces.Service.Grant", "workspaces.Service.Later", "workspaces.Service.Passes",
		"workspaces.WithTwoFactorExempt", "workspaces.exempt,other", "workspaces.helper", "workspaces.wrap"}
	if !slices.Equal(got, want) {
		t.Fatalf("call sites = %v, want %v", got, want)
	}
}

// twoFactorExemptCallSites names each declaration in one file that refers to
// WithTwoFactorExempt in any way (a call, or the function as a value) as
// <package>.<Receiver>.<Method>, <package>.<func> or <package>.<var names>.
// Only core's own declaration of the function is not a reference.
func twoFactorExemptCallSites(t *testing.T, path string, src []byte) []string {
	t.Helper()
	var source any
	if src != nil {
		source = src
	}
	file, err := parser.ParseFile(token.NewFileSet(), path, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	refers := func(n ast.Node) bool {
		found := false
		ast.Inspect(n, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "WithTwoFactorExempt" {
				found = true
			}
			return !found
		})
		return found
	}
	var sites []string
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			own := file.Name.Name == "core" && d.Recv == nil && d.Name.Name == "WithTwoFactorExempt"
			if d.Body == nil || own || !refers(d.Body) {
				continue
			}
			name := file.Name.Name + "."
			if d.Recv != nil && len(d.Recv.List) == 1 {
				typ := d.Recv.List[0].Type
				if star, ok := typ.(*ast.StarExpr); ok {
					typ = star.X
				}
				if id, ok := typ.(*ast.Ident); ok {
					name += id.Name + "."
				}
			}
			sites = append(sites, name+d.Name.Name)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || !slices.ContainsFunc(vs.Values, func(e ast.Expr) bool { return refers(e) }) {
					continue
				}
				var names []string
				for _, n := range vs.Names {
					names = append(names, n.Name)
				}
				sites = append(sites, file.Name.Name+"."+strings.Join(names, ","))
			}
		}
	}
	return sites
}
