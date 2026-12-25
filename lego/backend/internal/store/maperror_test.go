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

package store

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w8/021: a store miss names its entity instead of every 404 reading "app not
// found" ("app not found: project: not found" for a missing project).
func TestMapErrorNamesTheMissingEntity(t *testing.T) {
	for _, tc := range []struct {
		in   error
		want string
	}{
		{fmt.Errorf("project: %w", ErrNotFound), "project not found"},
		{classify("deploy", pgx.ErrNoRows), "deploy not found"},
		{ErrNotFound, "not found"},
		{fmt.Errorf("a: b: %w", ErrNotFound), "not found"},
	} {
		got := MapError(tc.in)
		if !errors.Is(got, core.ErrNotFound) {
			t.Errorf("MapError(%v) = %v, want errors.Is core.ErrNotFound", tc.in, got)
		}
		if got.Error() != tc.want {
			t.Errorf("MapError(%v) = %q, want %q", tc.in, got.Error(), tc.want)
		}
	}
}

// rowKinds are the kinds that name a database row, or say "tenant" where bex
// says workspace, with why no caller reads them.
var rowKinds = map[string]string{
	"blueprint_auto_sync_intent": "the auto-sync worker's; a push webhook answers a sentence of its own",
	"egress_hour":                "a cache's: a failed read or write is only logged",
	"git_webhook_delivery":       "the inbox worker's; the webhook answers a sentence of its own",
	"git_webhook_redelivery":     "the redelivery poller's",
	"owner_id":                   "PersonSubject and the REST member routes answer an id that names nobody",
	"sandbox tenant key":         "no verb gives it to MapError, so it answers \"internal error\"",
	"tenant":                     "sign-in answers which step failed; the rest is the internal control-plane API's, whose word it is",
}

// TestErrorKindsAreWords (w34-routine/609): the kind an error names reaches the
// caller ("member not found"), so it is a word bex uses and not a table's name.
// It reads every kind given to classify, core.NotFound and
// core.NotInNamedWorkspace, and every "kind: %w" of a store sentinel.
func TestErrorKindsAreWords(t *testing.T) {
	sentinels := map[string]bool{"ErrNotFound": true, "ErrConflict": true, "ErrInvalid": true}
	name := func(e ast.Expr) string {
		switch e := e.(type) {
		case *ast.Ident:
			return e.Name
		case *ast.SelectorExpr:
			return e.Sel.Name
		}
		return ""
	}
	read, exempt := 0, map[string]bool{}
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			fn := name(call.Fun)
			inStore := fn == "classify" && filepath.Dir(path) == filepath.Join("..", "store")
			wraps := fn == "Errorf" && len(call.Args) == 2 && sentinels[name(call.Args[1])]
			if !inStore && !wraps && fn != "NotFound" && fn != "NotInNamedWorkspace" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				if inStore {
					t.Errorf("%s: classify takes its kind as a literal, so this test can read it", fset.Position(call.Pos()))
				}
				return true
			}
			kind, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			if wraps {
				if kind, ok = strings.CutSuffix(kind, ": %w"); !ok {
					return true
				}
			}
			read++
			if !strings.Contains(kind, "_") && !strings.Contains(kind, "tenant") {
				return true
			}
			if rowKinds[kind] == "" {
				t.Errorf("%s: %q names a row, and a caller can read it: name the kind in words, or say in rowKinds why none can",
					fset.Position(lit.Pos()), kind)
			}
			exempt[kind] = true
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for kind := range rowKinds {
		if !exempt[kind] {
			t.Errorf("rowKinds lists %q, which no error names", kind)
		}
	}
	if read < 300 {
		t.Errorf("read only %d kinds", read)
	}
}
