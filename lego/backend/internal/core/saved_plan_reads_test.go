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
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// An App's Spec.Tier is the plan saved for its next deploy. Since w6/m609 a
// REST or MCP plan change only saves it, as Render's does ("your service's
// compute plan does not change until the first successful deploy after you
// update it", render.com/docs/compute-plans), and App.RunningTier() is the
// plan its instances run until that deploy. Judging a live feature on the
// saved plan alone was fixed one subsystem at a time (w6/m609, w2/m770,
// w6/m795, w5/m929-m931), so every .Spec.Tier selector in bex-api's non-test
// code is listed here: with the reason the saved plan is the one it means, or
// with the item that fixes it (.pm/w5/done/213.md).

// savedPlanRead is one function's reviewed .Spec.Tier selectors: how many it
// holds, and why each means the saved plan.
type savedPlanRead struct {
	reads int
	why   string
}

// savedPlanReads are the functions where the saved plan is right: validating
// a setting the next deploy applies, a Blueprint export, the plan field's
// read, a plan change's starting plan, the plan a rollback or deploy will
// run. A function that judges both plans (the either-Free check, w6/m795)
// is listed too, as the saved half of it.
var savedPlanReads = map[string]savedPlanRead{
	// The plan field and what records it.
	"apps.viewAt":                       {1, "the plan field Render's service read reports, beside runningPlan"},
	"apps.Service.provisionAppIdentity": {1, "the store row a create writes records the plan the service was created with"},
	"store.WithReleasePlan":             {1, "a release runs the saved plan; the deploy row records it beside App.RunningTier, the plan the instances ran (w5/m930)"},

	// A plan change's starting plan and the plan it writes.
	"apps.Service.SetPlan":          {2, "the plan a change starts from, for its event, and the write that saves the new one"},
	"apps.checkPlanPolicy":          {1, "a paused plan is refused only as a new selection, not as the plan already saved (w2/m250)"},
	"apps.Service.requirePlanGates": {1, "the billing gate fires only when the tier moves off the saved one, so naming the plan already in effect meets no gate"},
	"apps.planClearsPreDeploy":      {1, "a paid-to-Free change clears the pre-deploy command in the same write (w4/762)"},
	"apps.servicePatchTable":        {2, "the PATCH probe records the plan this patch saves, so later rows judge the plan it moves to, and the plan row's gate reads it back"},
	"apps.withCurrentSettings":      {1, "a Blueprint re-apply refuses a paused plan only as a new selection, as checkPlanPolicy does"},

	// Settings the next deploy applies.
	"apps.Service.checkPreDeployCommand": {1, "the pre-deploy command runs in the next deploy, which applies the saved plan"},
	"apps.checkCacheProfile":             {1, "a stored profile runs only while the instances run a paid plan (App.RunsEdgeCache); a saved paid plan may store one that starts with its deploy (w2/m770)"},
	"apps.viewSavedCacheProfile":         {1, "GraphQL's saved profile, the one the next deploy applies (w2/m770)"},
	"apps.Service.AddDisk":               {1, "the payment gate a plan change runs, for the plan the disk is added under; validateDisk refuses a Free one"},

	// Both plans: a live feature limited while either one is Free (w6/m795).
	"apps.checkAppInstanceCap":               {3, "an instance count must fit the saved and the running plan (w6/m795)"},
	"apps.Service.checkAutoscaling":          {3, "autoscaling needs a paid saved and a paid running plan (w6/m795)"},
	"deploys.freeRollbackLimited":            {1, "a Free web service's builds expire while the saved or the running plan is Free (w5/m930, w41/m5)"},
	"apps.startsFreeWebService":              {1, "a write starts Free hours only on a service that ran and saved a paid plan (w5/m931)"},
	"apps.PaidPlanDeployLive":                {1, "a paid plan saved on a Free-running service waits for its deploy (w5/m929)"},
	"core.DeployLiftsFreePlanSuspension":     {1, "the deploy that applies a saved paid plan lifts a Free plan's hold (w6/m609, w5/m929)"},
	"apps.Service.requireFreeHoursAvailable": {1, "after the running plan's check: a paid plan saved resumes through the deploy that applies it, spending no Free hours (w5/m929)"},
	"jobs.resolvePlan":                       {1, "a one-off job needs a paid saved and a paid running plan, and runs on the running one by default (w6/m998)"},
	"jobs.shellPlan":                         {1, "an ephemeral shell needs a paid saved and a paid running plan, and runs on the running one by default (w6/m1000)"},
	"apps.diskServiceRefusal":                {3, "a disk needs a paid saved and a paid running plan, and names the saved plan when it awaits deploy (w35/m825)"},
	"apps.Service.addDiskPrecondition":       {1, "the add_disk row's payment gate is priced on the saved plan, as AddDisk's is"},
	"apps.Service.ActionCapabilities":        {1, "the toggle_maintenance_mode row mirrors Maintenance Mode's plan check (a paid saved plan, and no paid plan awaiting its deploy, w5/m928)"},
	"apps.maintenancePendingPlanError":       {5, "turning Maintenance Mode on needs a paid saved and a paid running plan, and names the saved plan the deploy applies (w5/m928)"},
	"apps.Service.validateMaintenanceMode":   {1, "the saved half of Maintenance Mode's check: checkMaintenanceMode judges the running plan first (maintenancePendingPlanError), and a new service or a Blueprint sync that deploys runs the plan it declares (w5/m928)"},

	// The plan a deploy, a resume or a rollback will run.
	"apps.Service.resumesThroughDeploy":  {1, "a service with a paid plan saved resumes through the deploy that applies it (w5/m773, w5/m929)"},
	"apps.paidPlanNext":                  {1, "names the saved plan the deploy lifting a Free plan's hold applies"},
	"deploys.Service.validateTrigger":    {1, "names the saved plan the deploy lifting a Free plan's hold applies (w5/m929)"},
	"deploys.Service.RollbackComparison": {1, "a rollback runs the saved plan, compared with the plan the target deploy ran (w5/m930)"},

	// Blueprints: the export, and an entry that leaves out plan.
	"apps.Service.generateServiceEntryPlan":    {4, "a Blueprint export declares the saved plan, as Render's does"},
	"apps.generateServiceEntryMaintenanceMode": {1, "a Blueprint export declares the maintenance mode the saved plan can keep, as Render's does"},
	"apps.Service.stackAtKeptSettings":         {1, "an entry that leaves out plan keeps the saved plan its sync's deploy applies (w5/m931)"},
	"apps.blueprintKeptTier":                   {1, "an entry that leaves out plan keeps the saved plan its sync's deploy applies (w5/m931)"},
	"apps.Service.checkStackMaintenanceMode":   {1, "a service whose saved plan is already Free keeps a Maintenance Mode page URL stored before the rule (w5/m931)"},

	"core.PaidService": {1, "a service bills, and needs a card to resume, while its saved or its running plan is paid (w10/m1209)"},

	// Not product code.
	"rendertest.Stamped": {2, "a test fixture gets the plan bex-api's create saves when none is asked for"},
}

// savedPlanReadToFix is a read that still judges a live feature on the saved
// plan alone, kept until the board item that fixes it lands.
type savedPlanReadToFix struct {
	reads   int
	wrong   string
	fixedBy string
}

// savedPlanReadsToFix shrinks to nothing: an item that fixes one of these
// deletes its entry, or moves it to savedPlanReads with why the saved plan is
// then right, in the commit that lands it.
var savedPlanReadsToFix = map[string]savedPlanReadToFix{}

// specTierUse is what one function does with an App's plan.
type specTierUse struct {
	pos          token.Position
	reads        int
	callsRunning bool
}

// TestSpecTierReadsMeanTheSavedPlan fails on a .Spec.Tier selector in a
// bex-api function that savedPlanReads has not reviewed, on a reviewed
// function that gained or lost one, and on an entry left behind.
func TestSpecTierReadsMeanTheSavedPlan(t *testing.T) {
	uses := specTierUses(t)
	const rule = "Code that grants or withholds a feature on a live service judges the plan its instances run: " +
		"App.RunningTier(), or both plans with the either-Free check (core.FreeWebService or core.PaidPlan on " +
		"Spec.Tier and on RunningTier(), w6/m795), never Spec.Tier alone (.pm/w5/done/213.md)"
	for fn := range savedPlanReadsToFix {
		if _, both := savedPlanReads[fn]; both {
			t.Errorf("%s is in both savedPlanReads and savedPlanReadsToFix: keep one", fn)
		}
	}
	for fn, use := range uses {
		if entry, ok := savedPlanReads[fn]; ok {
			if use.reads != entry.reads {
				t.Errorf("%s: %s has %d .Spec.Tier selectors where savedPlanReads reviewed %d (%s). %s. "+
					"Check that each one means the plan saved for the next deploy, then update the entry",
					use.pos, fn, use.reads, entry.reads, entry.why, rule)
			}
			continue
		}
		if entry, ok := savedPlanReadsToFix[fn]; ok {
			if use.reads != entry.reads || use.callsRunning {
				t.Errorf("%s: %s waits in savedPlanReadsToFix for %s (%s), and changed: %d .Spec.Tier selectors, listed %d; calls RunningTier(): %t. "+
					"If %s has landed, delete the entry or move it to savedPlanReads with why the saved plan is right there, "+
					"and settle every other entry that waits for %s",
					use.pos, fn, entry.fixedBy, entry.wrong, use.reads, entry.reads, use.callsRunning, entry.fixedBy, entry.fixedBy)
			}
			continue
		}
		t.Errorf("%s: %s reads .Spec.Tier, the plan saved for the next deploy, and savedPlanReads has not reviewed it. %s. "+
			"If the saved plan is the right one here (a setting the next deploy applies, a Blueprint export, the plan field's read, "+
			"a plan change's starting plan, the plan a rollback or deploy will run), add the function to savedPlanReads with why",
			use.pos, fn, rule)
	}
	for fn := range savedPlanReads {
		if _, ok := uses[fn]; !ok {
			t.Errorf("savedPlanReads lists %s, which reads no .Spec.Tier: delete the entry", fn)
		}
	}
	for fn, entry := range savedPlanReadsToFix {
		if _, ok := uses[fn]; !ok {
			t.Errorf("savedPlanReadsToFix lists %s for %s, and it reads no .Spec.Tier: delete the entry, and settle every other entry that waits for %s",
				fn, entry.fixedBy, entry.fixedBy)
		}
	}
}

// specTierUses maps each bex-api function (package directory, receiver and
// name, or a package-level variable's name) that holds a .Spec.Tier selector
// in non-test code to what it does with the plan.
func specTierUses(t *testing.T) map[string]*specTierUse {
	t.Helper()
	fset := token.NewFileSet()
	uses := map[string]*specTierUse{}
	for _, root := range []string{"..", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			dir, err := filepath.Rel("..", filepath.Dir(path))
			if err != nil {
				return err
			}
			dir = strings.TrimPrefix(filepath.ToSlash(dir), "../")
			for _, decl := range file.Decls {
				var use specTierUse
				ast.Inspect(decl, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.SelectorExpr:
						if spec, ok := n.X.(*ast.SelectorExpr); ok && n.Sel.Name == "Tier" && spec.Sel.Name == "Spec" {
							if use.reads == 0 {
								use.pos = fset.Position(n.Pos())
							}
							use.reads++
						}
					case *ast.CallExpr:
						if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "RunningTier" {
							use.callsRunning = true
						}
					}
					return true
				})
				if use.reads == 0 {
					continue
				}
				fn := dir + "." + declName(decl)
				if prev, ok := uses[fn]; ok {
					prev.reads += use.reads
					prev.callsRunning = prev.callsRunning || use.callsRunning
					continue
				}
				uses[fn] = &use
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return uses
}

// declName is a function's name with its receiver type ("Service.SetPlan"),
// or the first name a package-level declaration declares.
func declName(decl ast.Decl) string {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil || len(d.Recv.List) == 0 {
			return d.Name.Name
		}
		recv := d.Recv.List[0].Type
		if star, ok := recv.(*ast.StarExpr); ok {
			recv = star.X
		}
		if generic, ok := recv.(*ast.IndexExpr); ok {
			recv = generic.X
		}
		if id, ok := recv.(*ast.Ident); ok {
			return id.Name + "." + d.Name.Name
		}
		return d.Name.Name
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.ValueSpec:
				return s.Names[0].Name
			case *ast.TypeSpec:
				return s.Name.Name
			}
		}
	}
	return "<decl>"
}
