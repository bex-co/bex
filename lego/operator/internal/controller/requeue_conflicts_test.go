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

package controller

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

// TestRequeueConflicts: a pass that lost a write race runs again with the
// backoff an error gets and one info line; every other outcome is the
// reconciler's own (w6/440).
func TestRequeueConflicts(t *testing.T) {
	conflict := conflictOn("apps", "web")
	forbidden := apierrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, "web-env", errors.New("no grant"))
	later := reconcile.Result{RequeueAfter: time.Minute}
	for name, tc := range map[string]struct {
		result reconcile.Result
		err    error
		lost   bool
	}{
		"a conflict":                     {err: conflict, lost: true},
		"a wrapped conflict":             {err: fmt.Errorf("record config snapshot generation 3: %w", conflict), lost: true},
		"a conflict beside a requeue":    {result: later, err: conflict, lost: true},
		"joined conflicts":               {err: fmt.Errorf("cleanup: %w", errors.Join(conflict, conflictOn("secrets", "web"))), lost: true},
		"a conflict joined to a refusal": {err: errors.Join(conflict, forbidden)},
		"a conflict joined to any error": {err: errors.Join(errors.New("the registry did not answer"), conflict)},
		"a refusal":                      {err: forbidden},
		"a refusal beside a requeue":     {result: later, err: forbidden},
		"a busy API server":              {err: apierrors.NewTooManyRequests("slow down", 1)},
		"a requeue after a time":         {result: later},
		"a pass with nothing left to do": {},
	} {
		t.Run(name, func(t *testing.T) {
			inner := reconcile.Func(func(context.Context, reconcile.Request) (reconcile.Result, error) { return tc.result, tc.err })
			var log capturedLog
			got, err := requeueConflicts(inner).Reconcile(log.into(t.Context()), reconcile.Request{})
			if !tc.lost {
				if got != tc.result || err != tc.err || log.String() != "" {
					t.Fatalf("got %+v, %v and log %q; want the reconciler's own %+v, %v and no line", got, err, log.String(), tc.result, tc.err)
				}
				return
			}
			//nolint:staticcheck // Requeue is what keeps the backoff; see requeueConflicts.
			if want := (reconcile.Result{Requeue: true}); got != want || err != nil {
				t.Fatalf("got %+v, %v; want %+v and no error", got, err, want)
			}
			if len(log.lines) != 1 || log.errors() != "" || !strings.Contains(log.lines[0], `"msg"="lost a write race; trying again"`) ||
				!strings.Contains(log.lines[0], `"conflict"=`) {
				t.Fatalf("logged %q; want one info line with the conflict's text", log.lines)
			}
		})
	}
}

// TestControllersRequeueConflicts: every controller this package registers is
// wrapped, a new one included.
func TestControllersRequeueConflicts(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	registered := 0
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, entry.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Complete" {
				return true
			}
			registered++
			wrap, ok := call.Args[0].(*ast.CallExpr)
			if ok {
				fn, isIdent := wrap.Fun.(*ast.Ident)
				ok = isIdent && fn.Name == "requeueConflicts"
			}
			if !ok {
				t.Errorf("%s: a controller logs each lost write race as an error; pass requeueConflicts(...) to Complete", fset.Position(call.Pos()))
			}
			return true
		})
	}
	if registered == 0 {
		t.Fatal("found no registered controller")
	}
}
