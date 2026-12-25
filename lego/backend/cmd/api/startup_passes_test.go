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

package main

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// notStartup are the files of this package whose passes do not run at a start.
var notStartup = map[string]string{
	"startup_passes.go": "the list, startPass and the passes' bodies",
	"migrate_policy.go": "a subcommand an operator runs",
}

var (
	boardItem = regexp.MustCompile(`^w\d+(-[a-z0-9]+)*/(m[1-9]\d*|\d{3})$`)
	// workerCall is a call that runs until bex-api stops.
	workerCall = regexp.MustCompile(`^(Run|Poll|serve|UntilShutdown)|Loop$`)
	// passCall is a call named after one-time work.
	passCall = regexp.MustCompile(`(?i)^(back_?fill|migrate|convert|compact|reset|rewrite|reclassify|repair|settle|reindex)`)
)

// passProblems is what is wrong with the entries of passes.
func passProblems(passes map[string]startupPass) []string {
	var problems []string
	for name, p := range passes {
		oneTime := p.deletedBy != "" || p.doneWhen != ""
		switch {
		case p.permanent != "" && oneTime, p.permanent == "" && !oneTime:
			problems = append(problems, fmt.Sprintf("startupPasses[%q] must be either permanent, with what keeps making its work, or one-time, with deletedBy and doneWhen", name))
		case oneTime && (!boardItem.MatchString(p.deletedBy) || p.doneWhen == ""):
			problems = append(problems, fmt.Sprintf("startupPasses[%q] is one-time: set deletedBy to the open board item that deletes it (wN/mN or wN/NNN, filed with /pm add) and doneWhen to the check that shows nothing is left for it", name))
		}
	}
	return problems
}

// calledName is the last name of a call's function, "" for a function literal.
func calledName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

// calls reports whether node makes a call whose name matches.
func calls(node ast.Node, name *regexp.Regexp) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && name.MatchString(calledName(call)) {
			found = true
		}
		return !found
	})
	return found
}

// startedPasses reads one file of bex-api's wiring: the passes startPass
// starts there, and what is wrong: a pass started another way, and a
// startPass whose name passes does not list. A pass started another way is a
// goroutine that runs no worker, or any call named after one-time work.
func startedPasses(fset *token.FileSet, file *ast.File, passes map[string]startupPass) (started, problems []string) {
	refuse := func(node ast.Node, what string) {
		problems = append(problems, fmt.Sprintf("%s: %s: start it with startPass and list it in startupPasses (cmd/api/startup_passes.go), either permanent with what keeps making its work, or one-time with deletedBy, the open board item that deletes it, and doneWhen, the check that shows nothing is left for it", fset.Position(node.Pos()), what))
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GoStmt:
			if !calls(n.Call, workerCall) {
				refuse(n, "this goroutine runs no worker, so it is a startup pass outside the list")
				return false
			}
		case *ast.CallExpr:
			name := calledName(n)
			if name == "startPass" {
				pass := ""
				if lit, ok := n.Args[1].(*ast.BasicLit); ok {
					pass, _ = strconv.Unquote(lit.Value)
				}
				if _, ok := passes[pass]; !ok {
					refuse(n, fmt.Sprintf("startPass starts %q, which startupPasses does not list", pass))
				}
				started = append(started, pass)
				return false
			}
			// store.Migrate applies the SQL migrations, which run once by themselves.
			if passCall.MatchString(name) && name != "Migrate" {
				refuse(n, name+" is a startup pass outside the list")
			}
		}
		return true
	})
	return started, problems
}

// Eight finished data migrations stayed in bex-api because nothing said when
// each could go (w27/m1140). Every startup pass is an entry of startupPasses,
// which says it is permanent or names the board item that deletes it;
// scripts/pm-board-validate.py fails once that item is closed.
func TestEveryStartupPassIsListed(t *testing.T) {
	for _, problem := range passProblems(startupPasses) {
		t.Error(problem)
	}
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var started []string
	for _, path := range paths {
		if _, ok := notStartup[path]; ok || strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := goparser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		found, problems := startedPasses(fset, file, startupPasses)
		started = append(started, found...)
		for _, problem := range problems {
			t.Error(problem)
		}
	}
	for name := range startupPasses {
		if !slices.Contains(started, name) {
			t.Errorf("startupPasses lists %q, which nothing starts: delete the entry", name)
		}
	}
}

func TestAStartupPassEntryIsPermanentOrNamesWhatDeletesIt(t *testing.T) {
	for name, tc := range map[string]struct {
		pass startupPass
		ok   bool
	}{
		"permanent":                    {startupPass{permanent: "a webhook can be missed"}, true},
		"deleted by a milestone":       {startupPass{deletedBy: "w27/m1140", doneWhen: "no row is in the old shape"}, true},
		"deleted by a note":            {startupPass{deletedBy: "w3-routine/012", doneWhen: "no row is in the old shape"}, true},
		"neither":                      {startupPass{}, false},
		"both":                         {startupPass{permanent: "a webhook can be missed", deletedBy: "w27/m1140", doneWhen: "no row"}, false},
		"one-time with no check":       {startupPass{deletedBy: "w27/m1140"}, false},
		"one-time with no board item":  {startupPass{doneWhen: "no row is in the old shape"}, false},
		"a milestone without its team": {startupPass{deletedBy: "m1140", doneWhen: "no row is in the old shape"}, false},
	} {
		if problems := passProblems(map[string]startupPass{"p": tc.pass}); (len(problems) == 0) != tc.ok {
			t.Errorf("%s: problems %q, want ok %v", name, problems, tc.ok)
		}
	}
}

// Every way a pass was started before the list existed is refused, and what
// bex-api runs until it stops is not.
func TestAStartupPassOutsideTheListIsRefused(t *testing.T) {
	listed := map[string]startupPass{"listed": {permanent: "a webhook can be missed"}}
	for statement, ok := range map[string]bool{
		// The passes w27/m1140 deleted, as main.go started them.
		"go backfillModelKeyFlags(ctx, deps.Secrets, st)":              false,
		"go backfillSkillVersionContent(ctx, st)":                      false,
		"go convertLegacyModelLists(ctx, st)":                          false,
		"_ = deploys.BackfillDeployHookTokenDigests(ctx, base.Client)": false,
		"go backfillRegionsAndDataCenters(ctx, base.Client)":           false,
		"backfillMachineMemberships(ctx, st, deps.APIKeys)":            false,
		"resetAppIdleTTLs(ctx, st)":                                    false,
		"go compactAgentTranscripts(ctx, st)":                          false,
		// A name that says nothing, and an anonymous function.
		"go stampOwners(ctx, st)":                                    false,
		"go func() { _, _ = rec.SettleProjectOnlyResources(ctx) }()": false,
		// startPass with a name the list lacks, or one the test cannot read.
		`startPass(ctx, "unlisted", run)`: false,
		"startPass(ctx, name, run)":       false,

		`startPass(ctx, "listed", func(ctx context.Context) error { return backfillBillingTrust(ctx, st) })`: true,
		"go srv.Jobs.Run(ctx)":                                               true,
		"go st.RunGitWebhookReplayMaintenance(ctx, epochs)":                  true,
		"go core.Poll(ctx, name, time.Minute, reconcile)":                    true,
		"go pruneLoop(ctx, st)":                                              true,
		`go serveAuxiliary(ctx, "control plane", srv, ready)`:                true,
		"go func() { _ = serve.UntilShutdown(ctx, srv, serve.Options{}) }()": true,
		"_ = store.Migrate(uri)":                                             true,
	} {
		fset := token.NewFileSet()
		file, err := goparser.ParseFile(fset, "main.go", "package main\nfunc main() {\n"+statement+"\n}", 0)
		if err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
		if _, problems := startedPasses(fset, file, listed); (len(problems) == 0) != ok {
			t.Errorf("%s: problems %q, want ok %v", statement, problems, ok)
		}
	}
}
