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

package api

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w36/m1044: core.KeyPermissionCatalog declares, per permission level, the
// workspace relations a creator must hold to grant it (KeyLevelRequiredRole /
// KeyGrantCap.Grantable). A level whose creator role is weaker than the
// relations enforced by the verbs wired to its actions lets lower-role members
// mint keys that unconditionally fail 403 via the creator ceiling (e.g.
// agents:read and git:read at RelCanView before w36/m1044).

type catalogRoleExceptionKey struct {
	level string // "<permission>:<level>"
	verb  string // "*pkg.Service.Method"
}

// catalogRoleExceptions names the deliberate mixed-role catalog levels where
// Render's API-key table bundles stronger verbs under a lower-role level and
// the creator ceiling (I6) refuses them to lower-role keys. Every entry must
// fire against the live catalog or the test fails on stale allowlist entries.
var catalogRoleExceptions = map[catalogRoleExceptionKey]string{
	// Render's API-keys table offers one Manage sandbox credentials: Write
	// level (Developer, can_create), while Render's cli-reference and
	// sandboxes-sdk-python split routing updates (Developer) from secret
	// custody (Admin, can_manage; w36/m1044, ADR122 D4).
	{"sandbox_credentials:write", "*sandbox.Service.CreateGroupCredential"}:  "Render's single Manage sandbox credentials Write level splits Admin secret custody from Developer routing updates",
	{"sandbox_credentials:write", "*sandbox.Service.DeleteGroupCredential"}:  "Render's single Manage sandbox credentials Write level splits Admin secret custody from Developer routing updates",
	{"sandbox_credentials:write", "*sandbox.Service.RestoreGroupCredential"}: "Render's single Manage sandbox credentials Write level splits Admin secret custody from Developer routing updates",

	// Render's Projects Read & write level (Developer, can_create) bundles
	// protected-environment ACLs (Admin, can_manage; core/keygrant.go).
	{"projects:read_write", "*environments.Service.SetACL"}: "Render's Projects Read & write bundles Admin-only protected environment ACLs alongside Developer project mutations",

	// Render's Workspaces Read level (can_view: Viewer + Billing) bundles
	// member/invite listing (Admin, can_manage; adminOnlyOnRendersRow) and
	// bex's workspace settings/billing/usage reads (can_view_billing:
	// Developer, Admin, Billing; w9/m620).
	{"workspaces:read", "*members.Service.ListInvites"}:         "Render's Workspaces Read bundles Admin-only pending workspace invites (adminOnlyOnRendersRow)",
	{"workspaces:read", "*billing.Service.BillingInfo"}:         "Workspaces Read covers Viewer member/webhook reads alongside Developer/Admin/Billing can_view_billing reads (w9/m620)",
	{"workspaces:read", "*billing.Service.Status"}:              "Workspaces Read covers Viewer member/webhook reads alongside Developer/Admin/Billing can_view_billing reads (w9/m620)",
	{"workspaces:read", "*workspaces.Service.BillingEmail"}:     "Workspaces Read covers Viewer member/webhook reads alongside Developer/Admin/Billing can_view_billing reads (w9/m620)",
	{"workspaces:read", "*workspaces.Service.PipelineSettings"}: "Workspaces Read covers Viewer member/webhook reads alongside Developer/Admin/Billing can_view_billing reads (w9/m620)",
	{"workspaces:read", "*usage.Service.MonthToDate"}:           "Workspaces Read covers Viewer member/webhook reads alongside Developer/Admin/Billing can_view_billing reads (w9/m620)",

	// Render's Services Read and Build sources Read (can_view) are grantable by
	// Billing for non-sensitive resource names, while cron runs, one-off jobs,
	// and build history gate on can_view_activity (held by
	// Viewer/Contributor/Developer/Admin and withheld from Billing per w9/m621,
	// w33/m1049).
	{"services:read", "*apps.Service.GetCronRun"}:         "Billing can grant Services Read (can_view) for service names while cron runs gate on can_view_activity (w9/m621)",
	{"services:read", "*apps.Service.ListCronRuns"}:       "Billing can grant Services Read (can_view) for service names while cron runs gate on can_view_activity (w9/m621)",
	{"services:read", "*jobs.Service.Get"}:                "Billing can grant Services Read (can_view) for service names while one-off jobs gate on can_view_activity (w33/m1049)",
	{"services:read", "*jobs.Service.List"}:               "Billing can grant Services Read (can_view) for service names while one-off jobs gate on can_view_activity (w33/m1049)",
	{"build_sources:read", "*deploys.Service.GetBuild"}:   "Billing can grant Build sources Read (can_view) for build-source names while builds gate on can_view_activity (w9/m621)",
	{"build_sources:read", "*deploys.Service.ListBuilds"}: "Billing can grant Build sources Read (can_view) for build-source names while builds gate on can_view_activity (w9/m621)",

	// Create-form name availability probe checks can_create (Developer+) while
	// keyPermissionOps places the non-mutating GraphQL query under KeyServicesView.
	{"services:read", "*apps.Service.NameAvailable"}: "GraphQL serviceNameAvailable is a create-form probe checking can_create under KeyServicesView",
}

type catalogRoleMismatch struct {
	level        string
	requiredRole string
	op           string
	verb         string
	rels         []string
	missingRoles []string
}

func (m catalogRoleMismatch) String() string {
	return fmt.Sprintf("%s (requiredRole=%s) covers %s -> %s (checks %v), ungrantable/403 for %v",
		m.level, m.requiredRole, m.op, m.verb, m.rels, m.missingRoles)
}

func serviceParamName(fn *ast.FuncDecl) string {
	if fn.Type == nil || fn.Type.Params == nil {
		return ""
	}
	for _, field := range fn.Type.Params.List {
		ft := field.Type
		if star, ok := ft.(*ast.StarExpr); ok {
			ft = star.X
		}
		if id, ok := ft.(*ast.Ident); ok && id.Name == "Service" && len(field.Names) == 1 {
			return field.Names[0].Name
		}
	}
	return ""
}

// methodAuthorizes reports whether fn directly or transitively invokes any
// Authorize* method on its Service receiver, distinguishing authorize-first
// verb helpers (e.g. authorizeList, monthToDateAt) from response-shaping
// helpers (e.g. namesShown).
func methodAuthorizes(name string, svcMethods map[string]*ast.FuncDecl, svcRecvNames map[*ast.FuncDecl]string, visited map[string]bool) bool {
	if visited[name] {
		return false
	}
	visited[name] = true
	decl := svcMethods[name]
	if decl == nil || decl.Body == nil {
		return false
	}
	rname := svcRecvNames[decl]
	found := false
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if strings.HasPrefix(sel.Sel.Name, "Authorize") {
			found = true
			return false
		}
		if rname != "" {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == rname {
				if _, isMethod := svcMethods[sel.Sel.Name]; isMethod && methodAuthorizes(sel.Sel.Name, svcMethods, svcRecvNames, visited) {
					found = true
					return false
				}
			}
		}
		return true
	})
	return found
}

func collectStringConsts(node ast.Node, dst map[string]string) {
	ast.Inspect(node, func(n ast.Node) bool {
		gd, ok := n.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			return true
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if i < len(vs.Values) {
					if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if s, err := strconv.Unquote(lit.Value); err == nil {
							dst[name.Name] = s
						}
					}
				}
			}
		}
		return true
	})
}

func extractMCPToolName(node ast.Node, evalStr func(ast.Expr) (string, bool)) string {
	var toolName string
	ast.Inspect(node, func(tn ast.Node) bool {
		if toolName != "" {
			return false
		}
		kv, ok := tn.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Name" {
			if s, ok := evalStr(kv.Value); ok {
				toolName = s
				return false
			}
		}
		return true
	})
	return toolName
}

// extractOpVerbs walks lego/backend/internal/ to map each REST, GraphQL, and
// MCP operation in keyPermissionOps to the swept *pkg.Service.Method verbs its
// adapter invokes (directly, through intra-package adapter helpers, through
// Authorize*As verb names, or through an unexported authorizing helper whose
// swept callers share one relation set).
func extractOpVerbs(t *testing.T, verbRels map[string][]string) map[string][]string {
	t.Helper()
	verbsByPkg := map[string]map[string]string{}
	for qual := range verbRels {
		trimmed := strings.TrimPrefix(qual, "*")
		pkg, rest, ok := strings.Cut(trimmed, ".")
		if !ok {
			continue
		}
		_, method, ok := strings.Cut(rest, ".")
		if !ok {
			continue
		}
		if verbsByPkg[pkg] == nil {
			verbsByPkg[pkg] = map[string]string{}
		}
		verbsByPkg[pkg][method] = qual
	}

	root := filepath.Clean("..")
	pkgFiles := map[string][]*ast.File{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "testdata" || (strings.HasPrefix(name, ".") && path != root) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		dir := filepath.Dir(path)
		pkgFiles[dir] = append(pkgFiles[dir], f)
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/: %v", err)
	}

	opVerbs := map[string]map[string]bool{}
	addOpVerb := func(op, verb string) {
		if _, ok := keyPermissionOps[op]; !ok {
			return
		}
		if opVerbs[op] == nil {
			opVerbs[op] = map[string]bool{}
		}
		opVerbs[op][verb] = true
	}

	for _, files := range pkgFiles {
		if len(files) == 0 {
			continue
		}
		pkgName := files[0].Name.Name
		known := verbsByPkg[pkgName]

		pkgStrConsts := map[string]string{}
		funcs := map[string]*ast.FuncDecl{}
		svcMethods := map[string]*ast.FuncDecl{}
		svcRecvNames := map[*ast.FuncDecl]string{}
		serverMethods := map[string]*ast.FuncDecl{}
		serverRecvNames := map[*ast.FuncDecl]string{}
		for _, f := range files {
			for _, decl := range f.Decls {
				switch d := decl.(type) {
				case *ast.GenDecl:
					collectStringConsts(d, pkgStrConsts)
				case *ast.FuncDecl:
					if d.Body == nil {
						continue
					}
					if d.Recv == nil {
						funcs[d.Name.Name] = d
					} else if len(d.Recv.List) == 1 {
						typ := d.Recv.List[0].Type
						if star, ok := typ.(*ast.StarExpr); ok {
							typ = star.X
						}
						if id, ok := typ.(*ast.Ident); ok {
							switch id.Name {
							case "Service":
								svcMethods[d.Name.Name] = d
								if len(d.Recv.List[0].Names) == 1 {
									svcRecvNames[d] = d.Recv.List[0].Names[0].Name
								}
							case "Server":
								serverMethods[d.Name.Name] = d
								if len(d.Recv.List[0].Names) == 1 {
									serverRecvNames[d] = d.Recv.List[0].Names[0].Name
								}
							}
						}
					}
				}
			}
		}
		if len(known) == 0 && pkgName != "api" {
			continue
		}

		// Map each unexported *Service helper reachable from swept verbs to its
		// swept verb callers. An authorizing helper whose swept callers all
		// enforce the same relation set resolves to one representative verb.
		helperCallers := map[string][]string{}
		for methodName, qual := range known {
			decl := svcMethods[methodName]
			if decl == nil || decl.Body == nil {
				continue
			}
			seen := map[string]bool{}
			var walkBody func(d *ast.FuncDecl)
			walkBody = func(d *ast.FuncDecl) {
				rname := svcRecvNames[d]
				if rname == "" || d.Body == nil {
					return
				}
				ast.Inspect(d.Body, func(n ast.Node) bool {
					sel, ok := n.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == rname {
						if _, isSwept := known[sel.Sel.Name]; !isSwept {
							if sub, isHelper := svcMethods[sel.Sel.Name]; isHelper && !seen[sel.Sel.Name] {
								seen[sel.Sel.Name] = true
								helperCallers[sel.Sel.Name] = append(helperCallers[sel.Sel.Name], qual)
								walkBody(sub)
							}
						}
					}
					return true
				})
			}
			walkBody(decl)
		}
		authHelperVerb := map[string]string{}
		for helper, callers := range helperCallers {
			if !methodAuthorizes(helper, svcMethods, svcRecvNames, map[string]bool{}) {
				continue
			}
			slices.Sort(callers)
			first := slices.Clone(verbRels[callers[0]])
			slices.Sort(first)
			same := true
			for _, c := range callers[1:] {
				r := slices.Clone(verbRels[c])
				slices.Sort(r)
				if !slices.Equal(first, r) {
					same = false
					break
				}
			}
			if same {
				authHelperVerb[helper] = callers[0]
			}
		}

		serverFieldPkg := map[string]string{}
		if pkgName == "api" {
			for _, f := range files {
				for _, decl := range f.Decls {
					gd, ok := decl.(*ast.GenDecl)
					if !ok || gd.Tok != token.TYPE {
						continue
					}
					for _, spec := range gd.Specs {
						ts, ok := spec.(*ast.TypeSpec)
						if !ok || ts.Name.Name != "Server" {
							continue
						}
						st, ok := ts.Type.(*ast.StructType)
						if !ok {
							continue
						}
						for _, field := range st.Fields.List {
							ft := field.Type
							if star, ok := ft.(*ast.StarExpr); ok {
								ft = star.X
							}
							sel, ok := ft.(*ast.SelectorExpr)
							if !ok || sel.Sel.Name != "Service" {
								continue
							}
							pkgID, ok := sel.X.(*ast.Ident)
							if !ok {
								continue
							}
							for _, n := range field.Names {
								serverFieldPkg[n.Name] = pkgID.Name
							}
						}
					}
				}
			}
		}

		var collectVerbs func(node ast.Node, recvName string, isServer, useAuthHelpers bool, visited map[string]bool) []string
		collectVerbs = func(node ast.Node, recvName string, isServer, useAuthHelpers bool, visited map[string]bool) []string {
			if node == nil {
				return nil
			}
			var out []string
			add := func(v string) {
				if !slices.Contains(out, v) {
					out = append(out, v)
				}
			}
			visitSvcMethod := func(name string) {
				if q, ok := known[name]; ok {
					add(q)
					return
				}
				if useAuthHelpers {
					if q, ok := authHelperVerb[name]; ok {
						add(q)
						return
					}
				}
				if _, isServiceHelper := helperCallers[name]; isServiceHelper {
					return
				}
				if m, ok := svcMethods[name]; ok && !visited["m:"+name] {
					visited["m:"+name] = true
					for _, v := range collectVerbs(m.Body, svcRecvNames[m], false, useAuthHelpers, visited) {
						add(v)
					}
				}
			}
			ast.Inspect(node, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.CallExpr:
					// Authorize-first *As adapters name their swept verb explicitly,
					// e.g. s.AuthorizeWorkspaceAuditLogAs(ctx, "audit.List", ...).
					if sel, ok := x.Fun.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "Authorize") && strings.HasSuffix(sel.Sel.Name, "As") {
						for _, arg := range x.Args {
							if lit, ok := arg.(*ast.BasicLit); ok && lit.Kind == token.STRING {
								if s, err := strconv.Unquote(lit.Value); err == nil {
									if p, m, ok := strings.Cut(s, "."); ok {
										if q, ok := verbsByPkg[p][m]; ok {
											add(q)
										}
									}
								}
							}
						}
					}
				case *ast.SelectorExpr:
					if isServer && recvName != "" {
						if inner, ok := x.X.(*ast.SelectorExpr); ok {
							if id, ok := inner.X.(*ast.Ident); ok && id.Name == recvName {
								if targetPkg, ok := serverFieldPkg[inner.Sel.Name]; ok {
									if q, ok := verbsByPkg[targetPkg][x.Sel.Name]; ok {
										add(q)
									}
								}
							}
						}
						if id, ok := x.X.(*ast.Ident); ok && id.Name == recvName {
							if m, ok := serverMethods[x.Sel.Name]; ok && !visited["sm:"+x.Sel.Name] {
								visited["sm:"+x.Sel.Name] = true
								for _, v := range collectVerbs(m.Body, serverRecvNames[m], true, useAuthHelpers, visited) {
									add(v)
								}
							}
						}
					} else if !isServer && recvName != "" {
						if id, ok := x.X.(*ast.Ident); ok && id.Name == recvName {
							visitSvcMethod(x.Sel.Name)
						}
					}
				case *ast.Ident:
					if fn, ok := funcs[x.Name]; ok && !visited["f:"+x.Name] {
						visited["f:"+x.Name] = true
						for _, v := range collectVerbs(fn.Body, serviceParamName(fn), false, useAuthHelpers, visited) {
							add(v)
						}
					}
				}
				return true
			})
			return out
		}
		recordHandlerVerbs := func(op string, node ast.Node, recvName string, isServer bool) {
			verbs := collectVerbs(node, recvName, isServer, false, map[string]bool{})
			if len(verbs) == 0 {
				verbs = collectVerbs(node, recvName, isServer, true, map[string]bool{})
			}
			for _, v := range verbs {
				addOpVerb(op, v)
			}
		}

		gqlKind := map[string]string{}
		var markGQL func(kind string, d *ast.FuncDecl)
		markGQL = func(kind string, d *ast.FuncDecl) {
			if d == nil || d.Body == nil {
				return
			}
			key := "f:" + d.Name.Name
			if d.Recv != nil {
				key = "m:" + d.Name.Name
			}
			if gqlKind[key] != "" {
				return
			}
			gqlKind[key] = kind
			ast.Inspect(d.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch fun := call.Fun.(type) {
				case *ast.SelectorExpr:
					if m, ok := svcMethods[fun.Sel.Name]; ok {
						markGQL(kind, m)
					}
					if m, ok := serverMethods[fun.Sel.Name]; ok {
						markGQL(kind, m)
					}
				case *ast.Ident:
					if fn, ok := funcs[fun.Name]; ok {
						markGQL(kind, fn)
					}
				}
				return true
			})
		}
		for _, name := range []string{"GraphQLQuery", "QueryFields"} {
			if m, ok := svcMethods[name]; ok {
				markGQL("Query", m)
			}
		}
		for _, name := range []string{"GraphQLMutation", "MutationFields"} {
			if m, ok := svcMethods[name]; ok {
				markGQL("Mutation", m)
			}
		}

		for _, f := range files {
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				recvName := svcRecvNames[fn]
				isServer := false
				if recvName == "" && serverRecvNames[fn] != "" {
					recvName = serverRecvNames[fn]
					isServer = true
				}
				if recvName == "" {
					recvName = serviceParamName(fn)
				}
				fnKey := "f:" + fn.Name.Name
				if fn.Recv != nil {
					fnKey = "m:" + fn.Name.Name
				}
				kind := gqlKind[fnKey]

				localStrConsts := map[string]string{}
				for k, v := range pkgStrConsts {
					localStrConsts[k] = v
				}
				collectStringConsts(fn.Body, localStrConsts)
				var evalStr func(e ast.Expr) (string, bool)
				evalStr = func(e ast.Expr) (string, bool) {
					switch x := e.(type) {
					case *ast.BasicLit:
						if x.Kind == token.STRING {
							s, err := strconv.Unquote(x.Value)
							return s, err == nil
						}
					case *ast.Ident:
						s, ok := localStrConsts[x.Name]
						return s, ok
					case *ast.BinaryExpr:
						if x.Op == token.ADD {
							l, lok := evalStr(x.X)
							r, rok := evalStr(x.Y)
							if lok && rok {
								return l + r, true
							}
						}
					}
					return "", false
				}

				localVars := map[string]ast.Expr{}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					as, ok := n.(*ast.AssignStmt)
					if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
						return true
					}
					if id, ok := as.Lhs[0].(*ast.Ident); ok {
						localVars[id.Name] = as.Rhs[0]
					}
					return true
				})
				resolveLocal := func(e ast.Expr) ast.Node {
					if id, ok := e.(*ast.Ident); ok {
						if rhs, ok := localVars[id.Name]; ok {
							return rhs
						}
					}
					return e
				}

				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.CallExpr:
						for i := 0; i+1 < len(x.Args); i++ {
							if pat, ok := evalStr(x.Args[i]); ok {
								op := "REST " + pat
								if _, exists := keyPermissionOps[op]; exists {
									recordHandlerVerbs(op, resolveLocal(x.Args[i+1]), recvName, isServer)
								}
							}
							if toolName := extractMCPToolName(resolveLocal(x.Args[i]), evalStr); toolName != "" {
								op := "MCP " + toolName
								if _, exists := keyPermissionOps[op]; exists {
									recordHandlerVerbs(op, resolveLocal(x.Args[i+1]), recvName, isServer)
								}
							}
						}
					case *ast.CompositeLit:
						if kind == "" {
							return true
						}
						sel, ok := x.Type.(*ast.SelectorExpr)
						if !ok || sel.Sel.Name != "Fields" {
							return true
						}
						for _, elt := range x.Elts {
							kv, ok := elt.(*ast.KeyValueExpr)
							if !ok {
								continue
							}
							fieldName, ok := evalStr(kv.Key)
							if !ok {
								continue
							}
							recordHandlerVerbs("GQL "+kind+"."+fieldName, kv.Value, recvName, isServer)
						}
					}
					return true
				})
			}
		}
	}

	out := make(map[string][]string, len(opVerbs))
	for op, vs := range opVerbs {
		list := make([]string, 0, len(vs))
		for v := range vs {
			list = append(list, v)
		}
		slices.Sort(list)
		out[op] = list
	}
	return out
}

// coveredOpsForLevel returns every sorted operation in keyPermissionOps
// (including keyPermissionAlternatives) and buildSourceKeyPermissionOps
// reachable with a key holding only permission:level.
func coveredOpsForLevel(permID string, level core.KeyLevel) []string {
	g := core.KeyGrant{Grants: []core.KeyGrantEntry{{Permission: permID, Level: level}}}
	opSet := map[string]bool{}
	for _, table := range []map[string][]core.KeyAction{keyPermissionOps, buildSourceKeyPermissionOps} {
		for op, need := range table {
			if slices.Contains(need, core.KeyAnyGrant) || slices.Contains(need, core.KeyNoGrant) {
				continue
			}
			covered := g.Allows(need...)
			if !covered {
				for _, alt := range keyPermissionAlternatives[op] {
					if g.Allows(alt...) {
						covered = true
						break
					}
				}
			}
			if covered {
				opSet[op] = true
			}
		}
	}
	ops := make([]string, 0, len(opSet))
	for op := range opSet {
		ops = append(ops, op)
	}
	slices.Sort(ops)
	return ops
}

// catalogRoleMismatches checks every level in catalog against the workspace
// relations enforced by the swept verbs of operations reachable with that
// level alone. levelOverrides substitutes alternate creator Relations for named
// "<permission>:<level>" keys so teeth tests can verify regressions without
// mutating package-global catalog state.
func catalogRoleMismatches(
	catalog []core.KeyArea,
	opVerbs map[string][]string,
	verbRels map[string][]string,
	levelOverrides map[string][]string,
	exceptions map[catalogRoleExceptionKey]string,
) (unexempted []catalogRoleMismatch, seenExceptions map[catalogRoleExceptionKey]bool) {
	seenExceptions = map[catalogRoleExceptionKey]bool{}
	for _, area := range catalog {
		for _, perm := range area.Permissions {
			for _, lv := range perm.Levels {
				levelKey := perm.ID + ":" + string(lv.Level)
				checkLevel := lv
				if override, ok := levelOverrides[levelKey]; ok {
					checkLevel.Relations = override
				}
				var grantableRoles []string
				for _, r := range workspaceRoles {
					if grantsAll(roleGrants[r], checkLevel.Relations) {
						grantableRoles = append(grantableRoles, r)
					}
				}
				for _, op := range coveredOpsForLevel(perm.ID, lv.Level) {
					for _, verb := range opVerbs[op] {
						rels := verbRels[verb]
						var missing []string
						for _, r := range grantableRoles {
							if !grantsAll(roleGrants[r], rels) {
								missing = append(missing, r)
							}
						}
						if len(missing) == 0 {
							continue
						}
						exKey := catalogRoleExceptionKey{level: levelKey, verb: verb}
						if _, ok := exceptions[exKey]; ok {
							seenExceptions[exKey] = true
							continue
						}
						unexempted = append(unexempted, catalogRoleMismatch{
							level:        levelKey,
							requiredRole: core.KeyLevelRequiredRole(checkLevel),
							op:           op,
							verb:         verb,
							rels:         rels,
							missingRoles: missing,
						})
					}
				}
			}
		}
	}
	return unexempted, seenExceptions
}

var (
	catalogVerbOnce   sync.Once
	cachedVerbRels    map[string][]string
	cachedOpVerbIndex map[string][]string
)

func capturedVerbRelationsForCatalog(t *testing.T) (map[string][]string, map[string][]string) {
	t.Helper()
	catalogVerbOnce.Do(func() {
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "client-1", Method: "session", Human: true})
		verbRels := captureVerbRelations(t, ctx)
		for verb, gate := range capabilityProjectionVerbs {
			if _, ok := verbRels[verb]; ok {
				verbRels[verb] = []string{gate}
			}
		}
		cachedVerbRels = verbRels
		cachedOpVerbIndex = extractOpVerbs(t, verbRels)
	})
	return cachedVerbRels, cachedOpVerbIndex
}

// TestKeyPermissionCatalogRolesMatchVerbs verifies that every catalog level's
// creator role (KeyPermissionLevel.Relations / KeyLevelRequiredRole) is at
// least as strong as the workspace relations enforced by the swept verbs of
// operations reachable with that level alone, except for the explicit
// Render-backed mixed-role exceptions in catalogRoleExceptions.
func TestKeyPermissionCatalogRolesMatchVerbs(t *testing.T) {
	verbRels, opVerbs := capturedVerbRelationsForCatalog(t)
	if len(opVerbs) < 900 {
		t.Fatalf("extracted only %d operation->verb mappings (< 900); AST extractor drifted", len(opVerbs))
	}

	mismatches, seenExceptions := catalogRoleMismatches(core.KeyPermissionCatalog, opVerbs, verbRels, nil, catalogRoleExceptions)
	for _, m := range mismatches {
		t.Errorf("catalog role mismatch: %s — raise the level's creator Relations in core/keygrant.go, narrow the verb/operation mapping, or document a Render-backed exception in catalogRoleExceptions", m)
	}
	for exKey := range catalogRoleExceptions {
		if !seenExceptions[exKey] {
			t.Errorf("stale catalogRoleExceptions[%s, %s] did not trigger (remove it)", exKey.level, exKey.verb)
		}
	}

	// Every catalog level outside the non-swept object-storage adapter must
	// have at least one mapped swept verb, so no level goes silently unchecked.
	levelsOutsideSweep := map[string]bool{
		"objects:read":       true, // renderObjects / objectStorageAdmin do not embed core.Base
		"objects:read_write": true, // renderObjects / objectStorageAdmin do not embed core.Base
	}
	for _, area := range core.KeyPermissionCatalog {
		for _, perm := range area.Permissions {
			for _, lv := range perm.Levels {
				levelKey := perm.ID + ":" + string(lv.Level)
				mapped := 0
				for _, op := range coveredOpsForLevel(perm.ID, lv.Level) {
					if len(opVerbs[op]) > 0 {
						mapped++
					}
				}
				if mapped == 0 && !levelsOutsideSweep[levelKey] {
					t.Errorf("catalog level %s has 0 mapped swept verbs — extractor missed its operations", levelKey)
				}
				if mapped > 0 && levelsOutsideSweep[levelKey] {
					t.Errorf("levelsOutsideSweep[%q] now has %d mapped swept verbs (remove it)", levelKey, mapped)
				}
			}
		}
	}
}

// TestKeyPermissionCatalogRoleGuardHasTeeth proves the guard catches weakening
// agents:read or git:read back to RelCanView (the pre-w36/m1044 defect) as well
// as weakening other unexempted levels below their verbs' enforced relation.
func TestKeyPermissionCatalogRoleGuardHasTeeth(t *testing.T) {
	verbRels, opVerbs := capturedVerbRelationsForCatalog(t)

	for _, tc := range []struct {
		name      string
		level     string
		weakRels  []string
		wantVerbs []string
	}{
		{
			name:     "pre-w36/m1044 agents:read at RelCanView",
			level:    "agents:read",
			weakRels: []string{core.RelCanView},
			wantVerbs: []string{
				"*agentsessions.Service.List",
				"*agentsessions.Service.AgentSkills",
				"*agentsessions.Service.AgentAutomations",
				"*agentsessions.Service.AgentSecrets",
				"*agentsessions.Service.RepoEnvironments",
			},
		},
		{
			name:     "pre-w36/m1044 git:read at RelCanView",
			level:    "git:read",
			weakRels: []string{core.RelCanView},
			wantVerbs: []string{
				"*github.Service.ListRepos",
				"*github.Service.ListBranches",
				"*github.Service.BranchesNamed",
				"*github.Service.DetectRepoRuntime",
			},
		},
		{
			name:      "audit_logs:read weakened to RelCanCreate",
			level:     "audit_logs:read",
			weakRels:  []string{core.RelCanCreate},
			wantVerbs: []string{"*audit.Service.List"},
		},
		{
			name:      "services:read_write weakened to RelCanOperate",
			level:     "services:read_write",
			weakRels:  []string{core.RelCanOperate},
			wantVerbs: []string{"*apps.Service.Create", "*apps.Service.Delete"},
		},
		{
			name:      "sandbox_credentials:write weakened to RelCanView",
			level:     "sandbox_credentials:write",
			weakRels:  []string{core.RelCanView},
			wantVerbs: []string{"*sandbox.Service.UpdateGroupCredential"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mismatches, _ := catalogRoleMismatches(
				core.KeyPermissionCatalog,
				opVerbs,
				verbRels,
				map[string][]string{tc.level: tc.weakRels},
				catalogRoleExceptions,
			)
			reported := map[string]bool{}
			for _, m := range mismatches {
				if m.level == tc.level {
					reported[m.verb] = true
				}
			}
			for _, want := range tc.wantVerbs {
				if !reported[want] {
					t.Errorf("weakening %s to %v did not report verb %s (got %v)", tc.level, tc.weakRels, want, mismatches)
				}
			}
		})
	}
}
