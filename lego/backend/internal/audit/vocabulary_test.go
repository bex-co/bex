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
func TestRenderEventVerbsExist(t *testing.T) {
	synthetic := map[string]bool{
		core.AuditVerbMaintenanceModeEnabled:    true,
		core.AuditVerbMaintenanceModeURIUpdated: true,
		core.AuditVerbOrgUpdatePaymentMethod:    true,
		core.AuditVerbUpdatePaymentMethod:       true,
		core.AuditVerbViewEnvVarValues:          true,
		core.AuditVerbViewConnectionInfo:        true,
		core.AuditVerbDownloadDatabaseBackup:    true,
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
		// organization, and an org invite redeemed at sign-in; no verb of
		// their own does either.
		core.AuditVerbOrgMemberAdded:    true,
		core.AuditVerbOrgInviteAccepted: true,
	}
	methodsByPkg := map[string]map[string]bool{}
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
		if !methodsByPkg[pkg][method] {
			t.Errorf("renderEvents maps %q, but %s has no *Service method %s — "+
				"the verb was renamed or removed and the Render event name is now dead", verb, pkg, method)
		}
	}
}

// serviceMethods parses a sibling feature package and returns the names of
// every method declared on its *Service receiver.
func serviceMethods(t *testing.T, dir string) map[string]bool {
	t.Helper()
	pkgs, err := parser.ParseDir(token.NewFileSet(), dir, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", dir, err)
	}
	out := map[string]bool{}
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
					continue
				}
				if star, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok {
					if ident, ok := star.X.(*ast.Ident); ok && ident.Name == "Service" {
						out[fn.Name.Name] = true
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
// (docsOnlyEvents, w9/m449), or one Render's SDK enum carries ahead of the
// pinned OpenAPI (sdkOnlyEvents, w22/m903). Neither may then be in the enum
// either, so each exception lapses the day the enum carries it.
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
		if !slices.Contains(enum, event) && !docsOnlyEvents[event] && !sdkOnlyEvents[event] {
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
	for event := range sdkOnlyEvents {
		if slices.Contains(enum, event) {
			t.Errorf("sdkOnlyEvents lists %q, which the pinned enum now carries: drop it from sdkOnlyEvents", event)
		}
		if !slices.Contains(mapped, event) {
			t.Errorf("sdkOnlyEvents lists %q, which renderEvents maps no verb onto", event)
		}
	}
}
