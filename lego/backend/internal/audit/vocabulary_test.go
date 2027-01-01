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

package audit

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestRenderEventVerbsExist guards renderEvents' keys against silent drift:
// verbs are runtime-derived "<pkg>.<Method>" names (core.callerVerb), so a
// service-method rename would quietly demote a mapped Render event to bex
// passthrough with no failing test — the same hole the events feed closed
// with its own vocabulary guard (internal/events/vocabulary_test.go). Each
// mapped verb must name a real method on its feature package's *Service,
// except the synthetic verbs core emits by constant (maintenance, payment
// method, the secret-view reads, w4/m321, and the backup download, w21/105).
//
// A method that only returns another exported verb of its *Service is dead the
// same way: callerVerb stops at the first exported method, so its rows carry
// the sibling's name. postgres.SetIPAllowList and keyvalue.SetIPAllowList were
// such delegations until w8-routine/433, and no UpdateIPAllowListEvent was
// ever recorded for a datastore.
func TestRenderEventVerbsExist(t *testing.T) {
	synthetic := map[string]bool{
		core.AuditVerbMaintenanceModeEnabled:    true,
		core.AuditVerbMaintenanceModeURIUpdated: true,
		core.AuditVerbOrgUpdatePaymentMethod:    true,
		core.AuditVerbUpdatePaymentMethod:       true,
		core.AuditVerbViewEnvVarValues:          true,
		core.AuditVerbViewConnectionInfo:        true,
		core.AuditVerbDownloadDatabaseBackup:    true,
		core.AuditVerbDownloadDocument:          true,
		core.AuditVerbProjectServiceMoved:       true,
		core.AuditVerbEnvironmentServiceMoved:   true,
		// w9/m449: a member leaving, a cron job's create and delete, an env
		// var save's per-kind rows, a build source's env-group links and an
		// environment's per-setting rows.
		core.AuditVerbMemberLeft:                true,
		core.AuditVerbCreateCronJob:             true,
		core.AuditVerbDeleteCronJob:             true,
		core.AuditVerbCreateEnvVars:             true,
		core.AuditVerbUpdateEnvVars:             true,
		core.AuditVerbDeleteEnvVars:             true,
		core.AuditVerbLinkBuildSourceEnvGroup:   true,
		core.AuditVerbUnlinkBuildSourceEnvGroup: true,
		core.AuditVerbSetEnvironmentProtection:  true,
		core.AuditVerbSetEnvironmentIsolation:   true,
		core.AuditVerbSetEnvironmentIPAllowList: true,
		// A member's OAuth access decisions, recorded by internal/oauthgrant,
		// and the operator verb they replaced (w4/m454).
		core.AuditVerbGrantOAuthAccess:  true,
		core.AuditVerbRevokeOAuthAccess: true,
		legacyVerbOperatorRevokeGrant:   true,
		legacyVerbCreateProject:         true,
		// w9/m451: the SSH gateway's shell session rows.
		core.AuditVerbStartShell: true,
		core.AuditVerbEndShell:   true,
		// w9/m452: a member's sign-in and sign-out, by internal/signins.
		core.AuditVerbLogin:  true,
		core.AuditVerbLogout: true,
		// w7/m464: a person an invite redemption or a transfer added to an
		// organization, and an accepted org invite; each is recorded
		// explicitly rather than by its verb's authorize interception.
		core.AuditVerbOrgMemberAdded:    true,
		core.AuditVerbOrgInviteAccepted: true,
		// w2/138: the org a plan change makes or ends, recorded once the
		// plan change landed.
		core.AuditVerbOrgCreated: true,
		core.AuditVerbOrgDeleted: true,
		// w6/309: a metrics stream's PUT, recorded once it lands as the
		// create or the update it was.
		core.AuditVerbCreateMetricsStream: true,
		core.AuditVerbUpdateMetricsStream: true,
	}
	methodsByPkg := map[string]map[string]*ast.FuncDecl{}
	for verb := range renderEvents {
		if synthetic[verb] {
			continue
		}
		pkg, method, ok := strings.Cut(verb, ".")
		if !ok {
			t.Errorf("renderEvents key %q is not a <pkg>.<Method> verb", verb)
			continue
		}
		if methodsByPkg[pkg] == nil {
			methodsByPkg[pkg] = serviceMethods(t, filepath.Join("..", pkg))
		}
		fn := methodsByPkg[pkg][method]
		if fn == nil {
			t.Errorf("renderEvents maps %q, but %s has no *Service method %s — "+
				"the verb was renamed or removed and the Render event name is now dead", verb, pkg, method)
			continue
		}
		if sibling := exportedDelegate(fn, methodsByPkg[pkg]); sibling != "" {
			t.Errorf("renderEvents maps %q, but %s.%s only returns %s.%s, so every row it causes is recorded as %s.%s "+
				"and the Render event is never recorded — call an unexported helper, or record the verb once the write lands",
				verb, pkg, method, pkg, sibling, pkg, sibling)
		}
	}
}

// exportedDelegate is the exported sibling verb fn's whole body returns
// (`return s.Sibling(…)`), or "" when fn does more than delegate.
func exportedDelegate(fn *ast.FuncDecl, methods map[string]*ast.FuncDecl) string {
	if fn.Body == nil || len(fn.Body.List) != 1 || len(fn.Recv.List[0].Names) == 0 {
		return ""
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return ""
	}
	call, ok := ret.Results[0].(*ast.CallExpr)
	if !ok {
		return ""
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if recv, ok := sel.X.(*ast.Ident); !ok || recv.Name != fn.Recv.List[0].Names[0].Name {
		return ""
	}
	if name := sel.Sel.Name; ast.IsExported(name) && name != fn.Name.Name && methods[name] != nil {
		return name
	}
	return ""
}

// serviceMethods parses a sibling feature package and returns every method
// declared on its *Service receiver, by name.
func serviceMethods(t *testing.T, dir string) map[string]*ast.FuncDecl {
	t.Helper()
	pkgs, err := parser.ParseDir(token.NewFileSet(), dir, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", dir, err)
	}
	out := map[string]*ast.FuncDecl{}
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
					continue
				}
				if star, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok {
					if ident, ok := star.X.(*ast.Ident); ok && ident.Name == "Service" {
						out[fn.Name.Name] = fn
					}
				}
			}
		}
	}
	return out
}

// TestRenderEventNamesAreInThePinnedEnum keeps renderEvents' values honest the
// other way round: each must be a value of Render's pinned auditLog.event enum,
// so a mapping is never a guessed Render name (w2/067 added
// UpdateWorkspacePaymentMethodEvent this way). The one exception is an event
// render.com/docs/audit-logs documents that the enum has not caught up with
// (docsOnlyEvents, w9/m449). Each exception lapses when the enum carries it.
func TestRenderEventNamesAreInThePinnedEnum(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "api", "openapi", "render-public-api-1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Components struct {
			Schemas struct {
				AuditLog struct {
					Properties struct {
						Event struct {
							Enum []string `json:"enum"`
						} `json:"event"`
					} `json:"properties"`
				} `json:"auditLog"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	enum := spec.Components.Schemas.AuditLog.Properties.Event.Enum
	if len(enum) == 0 {
		t.Fatal("pinned auditLog.event enum not found")
	}
	for verb, event := range renderEvents {
		if !slices.Contains(enum, event) && !docsOnlyEvents[event] {
			t.Errorf("renderEvents[%q] = %q, not in Render's pinned auditLog.event enum", verb, event)
		}
	}
	mapped := slices.Collect(maps.Values(renderEvents))
	for _, event := range enum {
		if slices.Contains(mapped, event) {
			continue
		}
		workspace, org := renderWorkspaceEvents[event], renderOrganizationEvents[event]
		if workspace.nonGoal == "" && org.nonGoal == "" && workspace.notYet == "" && org.notYet == "" {
			t.Errorf("Render audit event %q is neither mapped nor accounted for in the inventory", event)
		}
	}
	for event := range docsOnlyEvents {
		if slices.Contains(enum, event) {
			t.Errorf("docsOnlyEvents lists %q, which the pinned enum now carries: drop it from docsOnlyEvents", event)
		}
	}
}
