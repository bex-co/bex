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

package events

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestEveryTargetedVerbIsNamedOrExcused is the guard that keeps this feed
// truthful as bex grows. A verb becomes service-attributable the moment it calls
// core.Base.AuthorizeTarget, or (w6/m17) core.Base.AuthorizeApp/
// AuthorizeDatabase/AuthorizeKeyValue — the single seam that replaced the old
// Authorize+GetApp pair and, like AuthorizeTarget, always records a target — from
// then on its audit rows carry a service target, and the ONLY thing deciding
// whether it reaches the feed is whether eventTypes names it. Without this test,
// a verb added next quarter would be silently missing from every service's
// activity feed, and the feed would quietly stop being the 1:1 record its DoD
// promises.
//
// So: parse the sibling feature packages, find every method that calls
// AuthorizeTarget/AuthorizeApp/AuthorizeDatabase/AuthorizeKeyValue, and require
// each to be either named in eventTypes or listed in excusedVerbs below WITH a
// reason. Adding a targeted verb then forces a deliberate choice — name it, or
// write down why it is not an event.
func TestEveryTargetedVerbIsNamedOrExcused(t *testing.T) {
	// Deliberately not events. Each of these is explained in service.go's
	// eventTypes doc comment; the reason lives here so the guard fails loudly if
	// someone deletes the entry rather than the rationale.
	excusedVerbs := map[string]string{
		"apps.Create":     "its first deploy already appears as deploy_started with trigger.firstBuild",
		"apps.SetRuntime": "the runtime change rebuilds the service, and that deploy is the event (w5/m152)",
		// w4/m551: a database's admin app is created by apps.Create.
		"apps.DeployPostgresAdminApp":   "its one write is apps.Create, whose first deploy is deploy_started with trigger.firstBuild; the database it reads has no events feed",
		"secrets.RestoreEnvironment":    "only ever called inside deploys.Rollback, whose rollback deploy is the event; the env it restores also lands through PatchEnvironment's own config-change record",
		"apps.Delete":                   "the service and its feed are gone; the row stays in the workspace audit log",
		"apps.CreateBuildSource":        "a build source is not a service and has no service feed; the write is in the workspace audit log (w2/m254)",
		"apps.UpdateBuildSource":        "a build source is not a service and has no service feed; the write is in the workspace audit log (w2/m254)",
		"apps.DeleteBuildSource":        "a build source is not a service and has no service feed; the write is in the workspace audit log (w2/m254)",
		"apps.Deploy":                   "a Blueprint apply records each setting it changes under that setting's own verb (w9/091, w9/092); changed services open deploy rows",
		"apps.DeployStack":              "a Blueprint apply records each setting it changes under that setting's own verb (w9/091, w9/092); changed services open deploy rows",
		"apps.SyncBlueprint":            "Blueprint sync delegates to the same per-setting effects or changed-service deploy rows",
		"apps.ApproveBlueprint":         "approval runs the planned sync, which delegates like SyncBlueprint (w2/m256)",
		"apps.ConfigureMaintenanceMode": "one atomic write records its typed field effects only after the patch succeeds",
		"apps.ApplyServicePatch":        "w9/m166: its AuthorizeApp is the read-only preflight that decides whether the WHOLE patch may proceed; each present field's own verb still records that field's effect, so naming this one too would double-count every multi-field save",
		"deploys.Trigger":               "the deploys row it opens IS the deploy_started event — mapping the verb too would double-count",
		"jobs.CreateEphemeralShell":     "starts an instance, not a change to the service: the workspace audit log records its CreateEphemeralShellEvent (w2/138), and the connection to it the gateway's StartShellEvent and EndShellEvent (w6/m1000)",
		"deploys.TriggerBuild":          "a build is its build source carrier's deploy row; carriers have no service feed (ADR097)",
		"deploys.LinkServices":          "each link records apps.LinkBuildSource's artifact_source_changed and each deploy it opens is a deploys row, the deploy_started event (w2/m914); mapping the verb too would double-count",
		"deploys.TriggerManual":         "the dashboard twin of deploys.Trigger: the deploys row it opens IS the deploy_started event — mapping the verb too would double-count",
		// w9/112: a value kept only so Render's override reads it back.
		"apps.SetPreviewNotificationsEnabled": "bex has no previews, so the flag changes nothing it sends, and Render records no event for an override change",
		// w4/m118: the same argument for cron runs. These three are INTENT;
		// the run itself is recorded by the reconciler as a fact for scheduled
		// and manual runs alike, and only the ended fact carries the terminal
		// status. Mapping the verbs too would show every manual run twice —
		// and while they WERE mapped and the facts were missing from
		// allFactTypes, a schedule that started and failed on its own was
		// invisible in Activity. Webhooks already resolved it this way.
		"apps.TriggerCronRun":       "the run it requests IS the cron_job_run_started fact (scheduled and manual alike) — mapping the verb too would double-count",
		"apps.CancelCronRun":        "the run it stops IS the cron_job_run_ended fact, which alone carries the canceled terminal status — mapping the verb too would double-count",
		"apps.CancelCurrentCronRun": "same as apps.CancelCronRun, for the active run",
		"deploys.Rebuild":           "an environment save's rebuild opens a config_change deploys row (w4/347); that row IS the deploy_started event, as for Trigger",
		"apps.EndEphemeralShell":    "deletes the instance of a closed connection; the connection's ssh_sessions row and EndShellEvent are the record (w6/m1000)",
		"apps.ResolveSSHSession":    "the dedicated ssh_sessions row records the real stream start/end; authorization may succeed before a channel opens",
		"apps.CreateShellSession":   "mints a Browser Web Shell exec ticket only; the gateway's ssh_sessions row records the real stream when (and if) the terminal connects — mirrors apps.ResolveSSHSession",
		// w6/m20: new verbs from scratch (not a w6/m17 seam-collapse side
		// effect — see below), deliberately deferred the same way their
		// SetProjectID siblings were: postgres/keyvalue have no events feed
		// integration at all yet.
		"postgres.SetEnvironmentID":   "mirrors postgres.SetProjectID; postgres has no events feed integration yet",
		"postgres.RepairProjectID":    "conditional grouping repair mirrors SetProjectID; workspace audit records the targeted write",
		"postgres.ClearProjectID":     "conditional grouping cleanup mirrors SetProjectID; workspace audit records the targeted write",
		"postgres.ClearEnvironmentID": "conditional grouping cleanup mirrors SetEnvironmentID; workspace audit records the targeted write",
		"postgres.Ungroup":            "Render's remove-from-environment (w4/714), a conditional grouping clear like ClearEnvironmentID; workspace audit records the targeted write",
		"postgres.ExecuteQuery":       "managed Postgres has no events feed; confirmed writes remain visible in the workspace audit log without recording SQL text",
		"postgres.AcknowledgeUpgrade": "dismisses a finished upgrade's result on the guided page (w3/m676); Render records no event for it, and the upgrade's own postgres_upgrade_* facts are the events",
		"postgres.UpdatePostgres":     "REST's general PATCH handler (rename-rejection/disk/HA/ip-allow-list/version, supersedes dedicated setters for that surface); postgres has no events feed integration yet",
		"postgres.SetVersion":         "managed Postgres has no events feed integration yet; the workspace audit log still records the targeted write",
		"keyvalue.SetEnvironmentID":   "mirrors keyvalue.SetProjectID; keyvalue has no events feed integration yet",
		"keyvalue.RepairProjectID":    "conditional grouping repair mirrors SetProjectID; workspace audit records the targeted write",
		"keyvalue.ClearProjectID":     "conditional grouping cleanup mirrors SetProjectID; workspace audit records the targeted write",
		"keyvalue.ClearEnvironmentID": "conditional grouping cleanup mirrors SetEnvironmentID; workspace audit records the targeted write",
		"keyvalue.Ungroup":            "Render's remove-from-environment (w4/714), a conditional grouping clear like ClearEnvironmentID; workspace audit records the targeted write",
		"keyvalue.UpdateKeyValue":     "REST's general PATCH handler (rename/plan, mirrors postgres.UpdatePostgres); keyvalue has no events feed integration yet",
		// w6/m19: these environment verbs call AuthorizeApp per MEMBER App as a
		// fan-out side effect of an environment-level action (syncing
		// core.LabelNetworkIsolation for NetworkPolicy scoping, SetACL's
		// ipAllowList propagation) — the target recorded is incidental
		// plumbing, not the verb's own resource the way a single-App verb's
		// target is. The environment-level action itself has no events feed
		// of its own to join (environments is a grouping feature, like
		// projects, neither of which has one yet).
		"environments.Delete":          "fans AuthorizeApp out over member Apps to clear core.LabelNetworkIsolation; not itself a per-App verb",
		"environments.DeleteIfEmpty":   "Delete's REST twin (w8/188): the same fan-out, after an occupancy check",
		"environments.SetServices":     "fans AuthorizeApp out over member Apps to sync core.LabelNetworkIsolation; not itself a per-App verb",
		"environments.ChangeResources": "Render's add/remove resources route (w8/188): the same fan-out as SetServices over the services it moves, whose moves record their own service_moved rows",
		"environments.SetDatabases":    "may fan AuthorizeApp out over the environment's Apps when its settings changed meanwhile (w34-routine/635); not itself a per-App verb",
		"environments.SetKeyValues":    "SetDatabases' Key Value counterpart",
		"environments.SetEnvGroups":    "shares SetDatabases' body, and reaches no App: groups carry none of the environment's settings",
		"environments.SettleMember":    "a create's or a Blueprint's step (core.EnvironmentSettler) that may fan AuthorizeApp out as SetDatabases does; the call it is part of records its own event",
		"environments.SetACL":          "fans AuthorizeApp out over member Apps to sync core.LabelNetworkIsolation; not itself a per-App verb",
		// w4/m28: the environment inbound-IP fan-out's member write paths —
		// projection plumbing for an environment-level action (like the
		// SetACL/SetServices fan-outs above); datastores have no events feed,
		// and the environment-level ACL change is already audited once.
		"postgres.SetEnvironmentIPAllowList": "environment inbound-IP layer projection; postgres has no events feed integration",
		"keyvalue.SetEnvironmentIPAllowList": "environment inbound-IP layer projection; keyvalue has no events feed integration",
		"postgres.SetEnvironmentIsolation":   "environment network-isolation projection; postgres has no events feed integration",
		"keyvalue.SetEnvironmentIsolation":   "environment network-isolation projection; keyvalue has no events feed integration",
		"environments.CreateWithACL":         "may fan AuthorizeApp out over member Apps while applying the initial ACL; not itself a per-App verb",
		// w4/m30: Update rides the same applyACL fan-out as SetACL/CreateWithACL
		// above whenever the patch touches the ACL triple; same reasoning.
		"environments.Update": "fans AuthorizeApp out over member Apps via applyACL when the patch touches the ACL triple; not itself a per-App verb",
		// w4/m32: two more member-clear fan-outs, called cross-package by
		// projects.Service (SetServices/Delete) rather than by this feature's
		// own REST/GraphQL/MCP surface — same "fans AuthorizeApp out, not
		// itself a per-App verb" reasoning as the entries above.
		"environments.ClearServiceEnvironmentLayer":                 "fans AuthorizeApp out over member Apps clearing the environment layer; not itself a per-App verb",
		"environments.ClearMembersForProject":                       "fans AuthorizeApp out over every child environment's member Apps; not itself a per-App verb",
		"environments.ClearMembersAndDeleteSandboxGroupsForProject": "fans AuthorizeApp out over every child environment's member Apps and deletes non-default sandbox groups (w22/044); not itself a per-App verb",
		// w1/m33: the members verbs record member:/invite: targets on the
		// WORKSPACE audit trail — kinds the per-SERVICE events feed can never
		// join (there is no members feed); the workspace audit log is their
		// surface.
		"members.ChangeRole":             "member: target on the workspace audit trail; members have no per-service events feed",
		"members.Remove":                 "member: target on the workspace audit trail; members have no per-service events feed",
		"members.ChangeOrganizationRole": "member: target on the org audit trail (w7/m464); an org has no per-service events feed",
		"members.RemoveFromOrganization": "member: target on the org audit trail (w7/m464); an org has no per-service events feed",
		"members.RevokeInvite":           "invite: target on the workspace audit trail; members have no per-service events feed",
		"members.ResendInvite":           "invite: target on the workspace audit trail; members have no per-service events feed",
		"webhooks.Resend":                "webhook_attempt: target on the workspace audit trail; delivery recovery is not a service lifecycle event",
		"sandbox.DeleteSharedFilesystem": "a shared filesystem is not a service and has no service feed; the delete is in the workspace audit log with its sfs- id (w8-routine/m986)",
	}
	// w6/m17 moved every resource-scoped write verb off a separate Authorize
	// call onto the single AuthorizeApp/AuthorizeDatabase/AuthorizeKeyValue seam
	// (fixing the caller-default/resource-workspace intersection bug, w6/013) —
	// which, for verbs that previously called plain Authorize (no target) or
	// routed through a package with no events feed at all (postgres, keyvalue),
	// incidentally started recording a target too. That is a mechanical side
	// effect of the collapse, not a deliberate choice to add any of these to a
	// feed; naming real event types for them is a separate decision, left for
	// later milestones (postgres/keyvalue have no events feed integration yet
	// regardless).
	for _, verb := range []string{
		"apps.SetCronJob", "apps.SetHealthCheckPath",
		"deploys.Cancel", "deploys.Rollback",
		"secrets.SeedSecretFiles",
		"postgres.Suspend", "postgres.Resume", "postgres.Restart", "postgres.Failover",
		"postgres.SetPlan", "postgres.DeletePostgres", "postgres.SetIPAllowList",
		"postgres.CreateUser", "postgres.DeleteUser", "postgres.Recover",
		"postgres.CreateExport", "postgres.SetProjectID",
		"keyvalue.Suspend", "keyvalue.Resume", "keyvalue.SetPlan",
		"keyvalue.DeleteKeyValue", "keyvalue.SetIPAllowList", "keyvalue.SetProjectID",
	} {
		excusedVerbs[verb] = "w6/m17 seam collapse newly targets it; not yet given an event type"
	}
	// w5/m265: Render's credential verbs share CreateUser/DeleteUser's write
	// path and record the same database credentials effect.
	excusedVerbs["postgres.CreateCredential"] = "records CreateUser's credentials effect"
	excusedVerbs["secrets.WriteEnvCopies"] = "writes the batch as secrets.SetEnvVars, whose Environment Variables Changed event it shares"
	excusedVerbs["apps.Restart"] = "runs deploys.Restart, whose Server Restarted event it shares; its own CR-only restart went with the store-less mode (w22/m1227)"
	excusedVerbs["postgres.DeleteCredential"] = "records DeleteUser's credentials effect"
	excusedVerbs["keyvalue.EnableInternalAuth"] = "audited as Render's EnableRedisInternalAuthEvent; Key Value has no events feed (w5/m268)"
	// w5/m116: a dry-run is its verb's plan step stopped before the first write.
	// It authorizes only can_view and writes nothing, so its audit row is a read
	// that never becomes an event. The walk cannot see that: the dry-run branch's
	// literal read relation shares a plan step whose real branch passes the
	// verb's relation as a variable.
	for _, verb := range []string{
		"apps.ApplyServicePatchDryRun", "apps.SetPlanDryRun",
		"postgres.SetPlanDryRun", "postgres.UpdatePostgresDryRun",
		"keyvalue.SetPlanDryRun", "keyvalue.UpdateKeyValueDryRun",
	} {
		excusedVerbs[verb] = "a dry-run: can_view only, writes nothing (w5/m116)"
	}
	// apps.CreateBlueprint calls deployStack, which in turn calls AuthorizeApp for each resource
	// it applies — the target is per-resource inside the stack apply, not the blueprint itself.
	// w1/m181: the trigger verb records its change through
	// RecordAutoDeployChanged under apps.SetAutoDeploy, whose event it shares.
	excusedVerbs["apps.SetAutoDeployTrigger"] = "records apps.SetAutoDeploy via RecordAutoDeployChanged (w1/m181)"
	excusedVerbs["apps.CreateBlueprint"] = "w2/m62: targets via deployStack → AuthorizeApp per resource; blueprint create has no per-service event type yet"

	// Every sibling feature package, ENUMERATED rather than listed: a literal list
	// of today's four would leave the guard blind to the fifth — the day `postgres`
	// or `keyvalue` adopts AuthorizeTarget, its verbs would record targets, produce
	// no event, and nothing would fail. That is precisely the hole this test exists
	// to close, so its own coverage must be a property of the tree.
	found := map[string]bool{}
	for _, pkg := range featurePackages(t) {
		for verb := range targetedVerbsIn(t, filepath.Join("..", pkg), pkg) {
			found[verb] = true
		}
	}
	if len(found) == 0 {
		t.Fatal("parsed no AuthorizeTarget call sites — the guard is not actually guarding anything")
	}

	for verb := range found {
		_, named := eventTypes[verb]
		_, excused := excusedVerbs[verb]
		if !named && !excused {
			t.Errorf("%s records a service target but produces no event.\n"+
				"Every targeted write verb must either map to an event type in eventTypes "+
				"(so it shows up in the service's activity feed) or be listed in excusedVerbs with a reason.", verb)
		}
		if named && excused {
			t.Errorf("%s is both named in eventTypes and excused — pick one", verb)
		}
	}
	// The converse: a vocabulary entry for a verb that no longer targets anything
	// is dead weight that silently never fires. Maintenance mode is the deliberate
	// exception: one atomic Core verb emits two fixed field-effect rows.
	syntheticVerbs := map[string]bool{
		core.AuditVerbMaintenanceModeEnabled:    true,
		core.AuditVerbMaintenanceModeURIUpdated: true,
		// The per-service move effects of one bulk membership replacement
		// (w6/m134): fixed verbs recorded post-success by RecordServiceMoves,
		// exactly like the maintenance-mode pair. The enclosing SetServices
		// verbs stay excused above.
		core.AuditVerbProjectServiceMoved:     true,
		core.AuditVerbEnvironmentServiceMoved: true,
		// apps.SetPlan's edge-cache effect (w9/088): a fixed verb recorded
		// beside the plan change when it turned the cache, like the pairs above.
		core.AuditVerbSetPlanEdgeCache: true,
		// Historical rows may still name the deleted SetSource alias
		// (w1/063); the live verb is SetSourceAndRegistryCredential.
		"apps.SetSource": true,
	}
	for verb := range eventTypes {
		if !found[verb] && !syntheticVerbs[verb] {
			t.Errorf("eventTypes names %s, but no verb by that name calls AuthorizeTarget — "+
				"the mapping is dead (verb renamed or reverted to plain Authorize?)", verb)
		}
	}
}

// featurePackages lists the sibling feature packages under internal/ — every
// package that could hold a service verb. The kernel (core), the composition root
// (api), the store, and the leaf helpers hold none, and events is this package.
func featurePackages(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir("..")
	if err != nil {
		t.Fatalf("read internal/: %v", err)
	}
	notFeatures := map[string]bool{"core": true, "api": true, "store": true, "id": true, "authz": true, "gqlutil": true, "mailer": true, "events": true}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !notFeatures[e.Name()] {
			out = append(out, e.Name())
		}
	}
	return out
}

// targetingCalls are the core.Base entry points that record a target on their
// audit event — AuthorizeTarget, (w6/m17) the AuthorizeApp/AuthorizeDatabase/
// AuthorizeKeyValue seam that replaced the old Authorize+GetApp pair and always
// targets the resource it fetched, and (w1/m33) AuthorizeOnTarget, the
// explicit-workspace sibling the members verbs record member:/invite: targets
// through.
//
// The ...As twins (w21/093) take the verb ahead of the relation, so the relation
// is one argument later (relationArg); they record the same targets.
var targetingCalls = map[string]bool{
	"AuthorizeTarget":       true,
	"AuthorizeOnTarget":     true,
	"AuthorizeApp":          true,
	"AuthorizeDatabase":     true,
	"AuthorizeKeyValue":     true,
	"AuthorizeAppAs":        true,
	"AuthorizeVisibleAppAs": true,
	"AuthorizeDatabaseAs":   true,
	"AuthorizeKeyValueAs":   true,
}

// relationArg is the index of the relation among a targeting call's arguments:
// second, or third when the caller names the verb (the ...As twins).
func relationArg(name string) int {
	if strings.HasSuffix(name, "As") {
		return 2
	}
	return 1
}

// targetedVerbsIn returns the "<pkg>.<Method>" names in dir whose body calls
// one of targetingCalls, directly or through a same-package helper method
// (apps.patch/writeThroughStore/setSuspended: w6/m17's Restart/Suspend/Resume/
// SetAutoDeploy authorize+fetch through a shared helper rather than inline) —
// the same "<package>.<Method>" spelling core.callerVerb derives at runtime,
// which is what audit rows (and therefore eventTypes) key on.
//
// AuthorizeTarget is, by convention, only ever called with a write relation, so
// any call counts. AuthorizeApp/AuthorizeDatabase/AuthorizeKeyValue (w6/m17) are
// NOT that convention — they are also the read-verb fetch (Get, ListRoutes, ...)
// — so a call only counts when its relation argument is PROVABLY a read
// relation (targetsReadOnly); anything else, including a helper's `relation`
// parameter this static sweep can't trace back to a literal, is conservatively
// treated as targeted — this guard exists to force a human decision, and
// silently skipping an unprovable call risks missing a real write verb.
func targetedVerbsIn(t *testing.T, dir, pkg string) map[string]bool {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", dir, err)
	}
	out := map[string]bool{}
	for _, p := range pkgs {
		methods := map[string]*ast.FuncDecl{}
		for _, file := range p.Files {
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv != nil && fn.Body != nil {
					// Verbs live on Service. Another receiver may reuse a verb's
					// name (apps.BillingSuspensionWorker.Suspend/Resume); p.Files is a map,
					// so letting the last-parsed one win made this test flaky.
					if prev, dup := methods[fn.Name.Name]; dup && receiverName(prev) == "Service" {
						continue
					}
					methods[fn.Name.Name] = fn
				}
			}
		}
		for name, fn := range methods {
			// Only a VERB starts the walk (exported, (ctx, ...) shape — the same
			// isVerbMethod contract server_test.go's reflection sweeps use):
			// RegisterREST/RegisterMCP/GraphQLMutation call verbs inline as request
			// handlers, so without this filter the walk would reach a targeting call
			// through them too and misreport the ADAPTER as a targeted "verb". An
			// unexported helper (patch, writeThroughStore, setSuspended) is never a
			// verb either — it is only ever a hop the walk passes through.
			if !isVerbFuncDecl(fn) {
				continue
			}
			if targetsResource(fn, methods, map[string]bool{}, map[string]string{}) {
				out[pkg+"."+name] = true
			}
		}
	}
	return out
}

// isVerbFuncDecl reports whether fn has a verb's shape: exported, first
// parameter context.Context — see targetedVerbsIn.
func isVerbFuncDecl(fn *ast.FuncDecl) bool {
	if !fn.Name.IsExported() || fn.Type.Params == nil || len(fn.Type.Params.List) == 0 {
		return false
	}
	sel, ok := fn.Type.Params.List[0].Type.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == "context" && sel.Sel.Name == "Context"
}

// targetsResource reports whether fn's body reaches a targeting call, either
// directly or by calling another same-package method (followed transitively;
// visited guards recursion). See targetedVerbsIn.
//
// binding maps a PARAMETER NAME in fn's own signature to the relation literal
// (e.g. "RelCanView") the CALLER passed for it — one-hop constant propagation,
// needed because the shared fetch helpers (postgres.fetchDatabase/
// loadAppSecret/runInsight, apps.patch/writeThroughStore) all forward the
// verb's own relation through a `relation`-named parameter rather than
// repeating the literal at each hop. Without this, every verb reached through
// one of these helpers would look equally "unprovable" and default to
// targeted — which is correct for a genuine write, but wrongly flags every
// READ verb that happens to route through the same shared helper (e.g.
// postgres.GetPostgres → fetchDatabase → AuthorizeDatabase(relation, ...)).
func targetsResource(fn *ast.FuncDecl, methods map[string]*ast.FuncDecl, visited map[string]bool, binding map[string]string) bool {
	if visited[fn.Name.Name] {
		return false
	}
	visited[fn.Name.Name] = true
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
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
		switch {
		case targetingCalls[sel.Sel.Name]:
			if workspaceTrailTarget(call) {
				return true
			}
			if sel.Sel.Name == "AuthorizeTarget" || !targetsReadOnly(call, sel.Sel.Name, binding) {
				found = true
			}
		case methods[sel.Sel.Name] != nil:
			helper := methods[sel.Sel.Name]
			if targetsResource(helper, methods, visited, relationBinding(helper, call, binding)) {
				found = true
			}
		}
		return true
	})
	return found
}

// workspaceTrailTargets are the core target constructors of resources that
// live on the WORKSPACE audit trail only — a project, an environment, an env
// group, a webhook or a Blueprint (w4/m321 t011). The per-service events feed
// can never join those kinds, so an AuthorizeTarget naming one is not a
// service-targeted verb.
var workspaceTrailTargets = map[string]bool{
	"ProjectTarget": true, "EnvironmentTarget": true, "EnvGroupTarget": true,
	"WebhookTarget": true, "BlueprintTarget": true,
}

// workspaceTrailTarget reports whether call's last argument is a
// core.<workspaceTrailTargets>(…) call.
func workspaceTrailTarget(call *ast.CallExpr) bool {
	if len(call.Args) == 0 {
		return false
	}
	inner, ok := call.Args[len(call.Args)-1].(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := inner.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "core" && workspaceTrailTargets[sel.Sel.Name]
}

// relationBinding computes the binding a recursive targetsResource call into
// helper should see: helper's own `relation` parameter (if it has one) mapped
// to whatever literal — direct, or resolved one level further back through
// the CALLER's own binding — call passed for it. See targetsResource.
func relationBinding(helper *ast.FuncDecl, call *ast.CallExpr, binding map[string]string) map[string]string {
	next := map[string]string{}
	if helper.Type.Params == nil {
		return next
	}
	var names []string
	for _, field := range helper.Type.Params.List {
		for _, n := range field.Names {
			names = append(names, n.Name)
		}
	}
	for i, name := range names {
		if name != "relation" || i >= len(call.Args) {
			continue
		}
		switch a := call.Args[i].(type) {
		case *ast.SelectorExpr:
			next["relation"] = a.Sel.Name
		case *ast.Ident:
			if lit, ok := binding[a.Name]; ok {
				next["relation"] = lit
			}
		}
	}
	return next
}

// targetsReadOnly reports whether call's relation argument (relationArg of the
// callee: AuthorizeApp/AuthorizeDatabase/AuthorizeKeyValue and their ...As
// twins) is PROVABLY a
// read relation — a literal core.RelCanView/RelCanViewActivity/RelCanViewLogs/
// RelCanViewSensitive/RelCanViewBilling selector, or a `relation` parameter binding (see relationBinding) that
// resolves to one. Anything else (a write relation, or a variable this sweep
// can't resolve) is not provably read-only — see targetedVerbsIn.
func targetsReadOnly(call *ast.CallExpr, callee string, binding map[string]string) bool {
	at := relationArg(callee)
	if len(call.Args) <= at {
		return false
	}
	name := ""
	switch a := call.Args[at].(type) {
	case *ast.SelectorExpr:
		name = a.Sel.Name
	case *ast.Ident:
		name = binding[a.Name]
	}
	switch name {
	case "RelCanView", "RelCanViewActivity", "RelCanViewLogs", "RelCanViewSensitive", "RelCanViewBilling":
		return true
	default:
		return false
	}
}

// receiverName is fn's receiver type name, pointer or not.
func receiverName(fn *ast.FuncDecl) string {
	t := fn.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}
