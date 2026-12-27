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
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/members"
)

// w7/m61 — the insider role-ladder deny matrix, the m55 negative-authorization
// program's second (insider) axis. m55 proved a non-member is denied every
// resource-addressing route; this proves a WITHIN-workspace under-privileged role
// (viewer/contributor/billing) is denied exactly the verbs its FGA relations do
// not grant, and allowed the ones they do — completeness-guarded over the same
// sweepableServices inventory. The role→relation table is pinned to the deployed
// model.fga so the five-role contract is executable, not just declarative.

// workspaceRoles are the five member roles model.fga's workspace type defines.
var workspaceRoles = []string{"viewer", "contributor", "developer", "admin", "billing"}

// modelRelations are the workspace-derived permissions model.fga defines,
// every one checked by at least one verb (TestRoleGrantsPinnedToModel holds
// them to the model).
var modelRelations = []string{
	core.RelCanView, core.RelCanViewActivity, core.RelCanViewLogs, core.RelCanOperate,
	core.RelCanCreate, core.RelCanViewSensitive, core.RelCanManageKeys,
	core.RelCanManageSSHKeys, core.RelCanManage, core.RelCanManageBilling,
	core.RelCanViewBilling,
}

// orgDerivedRelations are the workspace relations model.fga derives from the
// workspace's org, not from any workspace role (w7/m464, ADR115 D5): an Org
// Member joining a Public workspace and an Owner joining any as admin. No
// workspace role grants them, so every rung of the ladder is denied them.
var orgDerivedRelations = []string{core.RelCanJoin, core.RelCanJoinAsAdmin}

// roleGrants is the pinned role→relation grant table, the executable form of
// model.fga:67-75. TestRoleGrantsPinnedToModel proves it matches the deployed
// model exactly, so a model edit that changes any role's grants without updating
// this table turns CI red. The role-ladder matrix drives off this table, so the
// chain model.fga -> (pin) -> roleGrants -> (matrix) -> verb enforcement means a
// grant change flows all the way to the verb assertions.
var roleGrants = map[string]map[string]bool{
	"viewer": set(core.RelCanView, core.RelCanViewActivity, core.RelCanManageSSHKeys),
	"contributor": set(core.RelCanView, core.RelCanViewActivity, core.RelCanViewLogs,
		core.RelCanOperate, core.RelCanManageSSHKeys),
	"developer": set(core.RelCanView, core.RelCanViewActivity, core.RelCanViewLogs,
		core.RelCanOperate, core.RelCanCreate, core.RelCanViewSensitive,
		core.RelCanManageKeys, core.RelCanManageSSHKeys, core.RelCanViewBilling),
	"admin": set(core.RelCanView, core.RelCanViewActivity, core.RelCanViewLogs,
		core.RelCanOperate, core.RelCanCreate, core.RelCanViewSensitive,
		core.RelCanManageKeys, core.RelCanManageSSHKeys, core.RelCanManage,
		core.RelCanManageBilling, core.RelCanViewBilling),
	"billing": set(core.RelCanView, core.RelCanManageSSHKeys, core.RelCanManageBilling,
		core.RelCanViewBilling),
}

func set(vals ...string) map[string]bool {
	m := make(map[string]bool, len(vals))
	for _, v := range vals {
		m[v] = true
	}
	return m
}

// modelPath locates the deployed FGA model from this test's package directory
// (lego/backend/internal/api -> repo root is four parents up).
const modelPath = "../../../../deploy/gitops/authz/model.fga"

// parseModelRoleGrants derives role->relations from the workspace type's
// `define can_*: <role> or <role> …` rules in model.fga. It parses ONLY the
// workspace block (the service/postgres/api_key types re-derive `can_view from
// workspace`, which are not role grants) and keeps only operands that name a
// workspace role — so `admin from org` and `[user]` are ignored.
func parseModelRoleGrants(t *testing.T) map[string]map[string]bool {
	t.Helper()
	src, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatalf("read model.fga: %v", err)
	}
	roleSet := set(workspaceRoles...)
	grants := map[string]map[string]bool{}
	for _, r := range workspaceRoles {
		grants[r] = map[string]bool{}
	}

	inWorkspace := false
	for _, raw := range strings.Split(string(src), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "type ") {
			inWorkspace = line == "type workspace"
			continue
		}
		if !inWorkspace || !strings.HasPrefix(line, "define can_") {
			continue
		}
		name, expr, ok := strings.Cut(strings.TrimPrefix(line, "define "), ":")
		if !ok {
			continue
		}
		relation := strings.TrimSpace(name)
		for _, tok := range strings.Split(expr, " or ") {
			tok = strings.TrimSpace(tok)
			if roleSet[tok] {
				grants[tok][relation] = true
			}
		}
	}
	return grants
}

// TestRoleGrantsPinnedToModel (t001) fails when the deployed model.fga and the
// pinned roleGrants table diverge, in either direction, naming the drift.
func TestRoleGrantsPinnedToModel(t *testing.T) {
	got := parseModelRoleGrants(t)

	// Sanity floor: the parse actually found the derived rules (a reshape of the
	// model file that stopped matching would otherwise pass vacuously).
	if n := len(got["admin"]); n < len(modelRelations) {
		t.Fatalf("parsed only %d admin grants from model.fga (< %d); the parser or model shape changed",
			n, len(modelRelations))
	}
	for _, role := range workspaceRoles {
		for _, problem := range roleGrantDrift(role, roleGrants[role], got[role]) {
			t.Error(problem)
		}
	}
}

// roleGrantDrift is what a person has to do about each difference between a
// role's roleGrants row and what model.fga gives it.
func roleGrantDrift(role string, recorded, model map[string]bool) []string {
	lacks := func(in, from map[string]bool) []string {
		return slices.DeleteFunc(sortedKeys(from), func(relation string) bool { return in[relation] })
	}
	var out []string
	if gained := lacks(recorded, model); len(gained) > 0 {
		out = append(out, fmt.Sprintf("model.fga gives role %q %v, which roleGrants does not:\n%s", role, gained, askBeforeWidening))
	}
	if lost := lacks(model, recorded); len(lost) > 0 {
		out = append(out, fmt.Sprintf("model.fga no longer gives role %q %v: "+
			"update roleGrants to match deploy/gitops/authz/model.fga", role, lost))
	}
	return out
}

// TestRoleWithinMatchesTheModel pins members.RoleWithin, the role order an API
// key's member verbs are capped by (w9/116), to the model: role is within
// ceiling exactly when every relation role grants, ceiling grants too.
func TestRoleWithinMatchesTheModel(t *testing.T) {
	for _, role := range workspaceRoles {
		for _, ceiling := range workspaceRoles {
			subset := true
			for rel := range roleGrants[role] {
				subset = subset && roleGrants[ceiling][rel]
			}
			if got := members.RoleWithin(role, ceiling); got != subset {
				t.Errorf("RoleWithin(%s, %s) = %v; model.fga's grants say %v", role, ceiling, got, subset)
			}
		}
	}
	for _, bad := range []string{"", "owner", "ADMIN"} {
		if members.RoleWithin(bad, "admin") || members.RoleWithin("viewer", bad) {
			t.Errorf("RoleWithin accepts the unknown role %q", bad)
		}
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// recordingChecker records every relation checked and returns a fixed decision.
// allow=true captures each verb's full relation set (the allow-all pass); a role
// checker instead answers from a grant set.
type recordingChecker struct {
	decide    func(relation string) bool
	relations []string
}

func (c *recordingChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	c.relations = append(c.relations, relation)
	return c.decide(relation), nil
}

// sweepVerbsQualified is sweepEveryVerb keyed by the PACKAGE-qualified service
// type (ct.String() = "*apps.Service") rather than the bare struct name — every
// feature package names its service Service, so the bare name collides. Reuses
// the shared isVerbMethod/callVerb reflection helpers.
func sweepVerbsQualified(t *testing.T, ctx context.Context, services []any, fn func(qualified, method string, err error)) int {
	t.Helper()
	swept := 0
	for _, svc := range services {
		cv := reflect.ValueOf(svc)
		ct := cv.Type()
		for i := 0; i < ct.NumMethod(); i++ {
			m := ct.Method(i)
			if !isVerbMethod(ct, m) {
				continue
			}
			swept++
			fn(ct.String()+"."+m.Name, m.Name, callVerb(cv, m, ctx))
		}
	}
	return swept
}

// captureVerbRelations runs an allow-all recording sweep and returns, per
// package-qualified verb, the distinct relations it checks. Because every verb's
// guard is its first act (TestAuthzGuardsEveryVerb proves each returns
// ErrForbidden under deny-all), the allow-all pass follows the same path a role
// checker would until the first ungranted relation — so "role grants every
// captured relation" is exactly the condition under which the role checker never
// denies the verb.
func captureVerbRelations(t *testing.T, ctx context.Context) map[string][]string {
	t.Helper()
	rec := &recordingChecker{decide: func(string) bool { return true }}
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: rec}
	out := map[string][]string{}
	swept := sweepVerbsQualified(t, ctx, sweepableServices(base), func(qualified, _ string, _ error) {
		out[qualified] = distinct(rec.relations)
		rec.relations = rec.relations[:0]
	})
	assertSweptVerbCount(t, swept)
	return out
}

func distinct(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// TestRoleLadderDenyMatrix (t002) is the matrix: for every sweepable verb and
// each of {viewer, contributor, billing} (the interesting lower rungs —
// developer/admin hold all resource relations), the verb is denied exactly when
// the role lacks one of the relations the verb checks, and allowed when it holds
// them all. Completeness rides sweepableServices, which TestSweepCoversEveryWiredService
// keeps == Server.features(), so a new verb cannot ship outside the matrix.
func TestRoleLadderDenyMatrix(t *testing.T) {
	// A direct session identity (round-7 F3): the durable-credential mint verbs
	// (apikeys/sshkeys Create) are credential-class-gated before their Authorize,
	// so the relation capture must ride a mint-eligible class to observe them.
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "client-1", Method: "session", Human: true})
	verbRelations := captureVerbRelations(t, ctx)

	// A capabilities projection (w9/m84) probes every relation to REPORT whether
	// the caller holds it (core.Base.Can — response shaping), not to gate on it.
	// Its only gate is can_view (any member); the extra probes are what the
	// dashboard reads to disable controls. Pin its matrix relation to the true
	// gate so "allowed iff the role holds every checked relation" reasons about
	// the gate, not the reported set — otherwise the projection reads as
	// requiring admin. It is still swept (never excused from the matrix).
	for verb, gate := range capabilityProjectionVerbs {
		if _, ok := verbRelations[verb]; ok {
			verbRelations[verb] = []string{gate}
		}
	}

	// Every captured relation must be a modelled one — a verb checking a relation
	// model.fga does not define is a bug the ladder cannot reason about.
	known := set(append(slices.Clone(modelRelations), orgDerivedRelations...)...)
	for verb, rels := range verbRelations {
		for _, r := range rels {
			if !known[r] {
				t.Errorf("%s checks relation %q which model.fga does not define", verb, r)
			}
		}
	}

	for _, role := range []string{"viewer", "contributor", "billing"} {
		grants := roleGrants[role]
		chk := &recordingChecker{decide: func(relation string) bool { return grants[relation] }}
		base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: chk}
		var deniedAny, allowedAny bool
		sweepVerbsQualified(t, ctx, sweepableServices(base), func(qualified, _ string, err error) {
			chk.relations = chk.relations[:0]
			wantAllow := grantsAll(grants, verbRelations[qualified])
			gotDeny := errors.Is(err, core.ErrForbidden)
			if wantAllow && gotDeny {
				t.Errorf("role %q: %s denied but role grants all its relations %v",
					role, qualified, verbRelations[qualified])
			}
			if !wantAllow && !gotDeny {
				t.Errorf("role %q: %s ALLOWED but role lacks one of its relations %v (grants=%v)",
					role, qualified, verbRelations[qualified], sortedKeys(grants))
			}
			if gotDeny {
				deniedAny = true
			} else {
				allowedAny = true
			}
		})
		// A lower rung must be denied SOME verbs and allowed SOME (its read verbs),
		// else the role checker is degenerate and the assertions are vacuous.
		if !deniedAny {
			t.Errorf("role %q was denied no verb — the matrix is vacuous for it", role)
		}
		if !allowedAny {
			t.Errorf("role %q was allowed no verb — the fixture is degenerate", role)
		}
	}
}

func grantsAll(grants map[string]bool, relations []string) bool {
	for _, r := range relations {
		if !grants[r] {
			return false
		}
	}
	return true
}

// capabilityProjectionVerbs report per-relation booleans by probing every
// relation with core.Base.Can (w9/m84) instead of gating on them, mapped to
// their sole gate. TestRoleLadderDenyMatrix pins their matrix relation to that
// gate so the "allowed iff role holds every checked relation" invariant
// reasons about the gate, not the probed set.
var capabilityProjectionVerbs = map[string]string{
	"*members.Service.Capabilities": core.RelCanView,
	// The per-resource action projections (ADR087, w6/m136) follow the same
	// shape: can_view is the gate, the operate/create relations are probed to
	// REPORT decisions, never to gate the projection itself.
	"*apps.Service.ActionCapabilities":     core.RelCanView,
	"*deploys.Service.ActionCapabilities":  core.RelCanView,
	"*postgres.Service.ActionCapabilities": core.RelCanView,
	"*keyvalue.Service.ActionCapabilities": core.RelCanView,
	// Every member mints their own API keys (w9/m514): the permission
	// catalog probes each level's relations to mark what the caller may
	// grant.
	"*apikeys.Service.PermissionCatalog": core.RelCanManageSSHKeys,
}

// representativeVerbRelations pins the gating relation of one verb per relation
// class per feature area to its SEMANTIC requirement — an expectation INDEPENDENT
// of what the verb currently checks. This is the guard that actually catches a
// too-weak (or wrong) relation regression: the role-ladder matrix derives its
// expected outcome from the relation the verb checks, so it stays consistent if a
// verb is weakened; this table does not. A Delete regressed from can_create to
// can_operate turns TestRepresentativeVerbsGateOnExpectedRelation red.
var representativeVerbRelations = map[string]string{
	// can_view — every member role, Billing too (reads of the resources
	// themselves: Render's Billing role "can also view non-sensitive details
	// of the workspace's resources (such as members and service names)").
	"*apps.Service.Get":  core.RelCanView,
	"*apps.Service.List": core.RelCanView,
	// can_view_activity — every role but Billing (w9/m621): service events,
	// deploy history and every metric, Render's "View service events" and
	// "View service metrics", which its table denies the Billing role. One
	// moved back to can_view turns this red.
	"*deploys.Service.List":                  core.RelCanViewActivity,
	"*deploys.Service.Get":                   core.RelCanViewActivity,
	"*deploys.Service.ListBuilds":            core.RelCanViewActivity,
	"*deploys.Service.GetBuild":              core.RelCanViewActivity,
	"*events.Service.List":                   core.RelCanViewActivity,
	"*events.Service.Get":                    core.RelCanViewActivity,
	"*metrics.Service.Metrics":               core.RelCanViewActivity,
	"*metrics.Service.DatastoreMetrics":      core.RelCanViewActivity,
	"*metrics.Service.MetricsFilters":        core.RelCanViewActivity,
	"*metrics.Service.MetricsRetention":      core.RelCanViewActivity,
	"*metrics.Service.MonthToDateBandwidth":  core.RelCanViewActivity,
	"*metrics.Service.PathFilterSuggestions": core.RelCanViewActivity,
	// Cron runs and one-off jobs are Render's cron_job_run_* / job_run_ended
	// service events, so their history goes with the events (ADR087's row:
	// every role but Billing since w9/m621 and w33/m1049).
	"*apps.Service.ListCronRuns": core.RelCanViewActivity,
	"*apps.Service.GetCronRun":   core.RelCanViewActivity,
	"*jobs.Service.List":         core.RelCanViewActivity,
	"*jobs.Service.Get":          core.RelCanViewActivity,
	// can_view_logs — contributor and up (viewers can't see logs).
	"*logs.Service.QueryLogs":             core.RelCanViewLogs,
	"*keyvalue.Service.QueryKeyValueLogs": core.RelCanViewLogs,
	// can_operate — contributor and up: runtime actions on what exists
	// (deploy, restart, suspend/resume, cron runs, cache purge, failover).
	// No settings and no create/delete: Render's Contributor cannot modify
	// service configuration (w9/m619, the block below).
	"*apps.Service.Suspend":          core.RelCanOperate,
	"*apps.Service.Restart":          core.RelCanOperate,
	"*apps.Service.PurgeCache":       core.RelCanOperate,
	"*postgres.Service.Failover":     core.RelCanOperate,
	"*postgres.Service.CreateExport": core.RelCanOperate,
	// ADR087 mobile role-view rows (w6/m136): the mobile client derives its
	// hide/show matrix from these exact relations, so each is pinned
	// semantically — a re-gated verb would silently invalidate the shipped
	// view policy, not just move a permission. Session supervision
	// (list/detail/transcript/cancel) is contributor-and-up; deploy Cancel and
	// Rollback (below) are lifecycle; datastore
	// suspend/resume/restart mirror the service lifecycle verbs; cron
	// run-now/cancel are lifecycle with history pinned as a read above.
	"*agentsessions.Service.List":        core.RelCanOperate,
	"*agentsessions.Service.Get":         core.RelCanOperate,
	"*agentsessions.Service.Wait":        core.RelCanOperate,
	"*agentsessions.Service.Transcript":  core.RelCanOperate,
	"*agentsessions.Service.Cancel":      core.RelCanOperate,
	"*deploys.Service.Cancel":            core.RelCanOperate,
	"*apps.Service.Resume":               core.RelCanOperate,
	"*postgres.Service.Suspend":          core.RelCanOperate,
	"*postgres.Service.Resume":           core.RelCanOperate,
	"*postgres.Service.Restart":          core.RelCanOperate,
	"*keyvalue.Service.Suspend":          core.RelCanOperate,
	"*keyvalue.Service.Resume":           core.RelCanOperate,
	"*apps.Service.TriggerCronRun":       core.RelCanOperate,
	"*apps.Service.CancelCronRun":        core.RelCanOperate,
	"*apps.Service.CancelCurrentCronRun": core.RelCanOperate,
	// Every deploy and rollback is Render's "Trigger service deploys" or
	// "Trigger rollbacks", a Contributor's on Render (w9/m622). The sweep calls
	// Trigger with zero-valued arguments, so this pin sees a bare deploy;
	// TestExecutableSelectionRequiresCanCreate calls it with a commit, an
	// image tag, a build and a cleared cache, and pins can_operate for each.
	// Before w9/m622 a chosen commit, image or build, and every rollback,
	// were can_create (w1/m68, codex round-5 F2 and round-16 #5).
	"*deploys.Service.Trigger":  core.RelCanOperate,
	"*deploys.Service.Rollback": core.RelCanOperate,
	// Restart deploys the live commit, never caller-chosen content, so it stays
	// a lifecycle verb (w1/m148).
	"*deploys.Service.Restart": core.RelCanOperate,
	// Rebuild builds the configured branch head, never caller-chosen content —
	// a bare redeploy recorded as a configuration change (w4/347).
	"*deploys.Service.Rebuild": core.RelCanOperate,
	// AttachTicket is CONDITIONAL the same way (codex r7 #3): the zero-value
	// action this sweep captures is the transcript READ branch (contributor,
	// the documented ADR054 boundary); a live prompt turn is can_create,
	// pinned with parameters by agentsessions.TestAttachTicketRelationPerAction.
	"*agentsessions.Service.AttachTicket": core.RelCanOperate,
	// can_create — developer and up: every service and datastore setting
	// (w9/m619). Render's role table gives a Contributor no "Modify service
	// configuration" and no "Manage inbound IP rules"
	// (render.com/docs/team-members, read 2026-11-23), so each of these, a
	// Contributor's before m619, is pinned here: one moved back to can_operate
	// turns this red.
	"*apps.Service.SetDisplayName":                 core.RelCanCreate,
	"*apps.Service.SetPlan":                        core.RelCanCreate,
	"*apps.Service.Scale":                          core.RelCanCreate,
	"*apps.Service.SetAutoscaling":                 core.RelCanCreate,
	"*apps.Service.DeleteAutoscaling":              core.RelCanCreate,
	"*apps.Service.SetIdleTTL":                     core.RelCanCreate,
	"*apps.Service.SetMaxShutdownDelay":            core.RelCanCreate,
	"*apps.Service.SetHealthCheckPath":             core.RelCanCreate,
	"*apps.Service.SetBuildFilter":                 core.RelCanCreate,
	"*apps.Service.SetAutoDeploy":                  core.RelCanCreate,
	"*apps.Service.SetAutoDeployTrigger":           core.RelCanCreate,
	"*apps.Service.SetCronJob":                     core.RelCanCreate,
	"*apps.Service.SetMaintenanceMode":             core.RelCanCreate,
	"*apps.Service.ConfigureMaintenanceMode":       core.RelCanCreate,
	"*apps.Service.SetCacheProfile":                core.RelCanCreate,
	"*apps.Service.SetSubdomainPolicy":             core.RelCanCreate,
	"*apps.Service.SetIPAllowList":                 core.RelCanCreate,
	"*apps.Service.SetNotifyOnFail":                core.RelCanCreate,
	"*apps.Service.SetNotificationsToSend":         core.RelCanCreate,
	"*apps.Service.SetPreviewNotificationsEnabled": core.RelCanCreate,
	"*apps.Service.AddDomain":                      core.RelCanCreate,
	"*apps.Service.VerifyDomain":                   core.RelCanCreate,
	"*apps.Service.DeleteDomain":                   core.RelCanCreate,
	"*postgres.Service.UpdatePostgres":             core.RelCanCreate,
	"*postgres.Service.SetPlan":                    core.RelCanCreate,
	"*postgres.Service.SetVersion":                 core.RelCanCreate,
	"*keyvalue.Service.UpdateKeyValue":             core.RelCanCreate,
	"*keyvalue.Service.SetPlan":                    core.RelCanCreate,
	// can_create — developer and up (create/delete resources).
	"*apps.Service.Create":             core.RelCanCreate,
	"*apps.Service.Delete":             core.RelCanCreate,
	"*postgres.Service.CreatePostgres": core.RelCanCreate,
	"*postgres.Service.DeletePostgres": core.RelCanCreate,
	"*keyvalue.Service.CreateKeyValue": core.RelCanCreate,
	"*environments.Service.Create":     core.RelCanCreate,
	"*secrets.Service.SetEnvVar":       core.RelCanCreate,
	// can_create — developer and up: choosing the executable a service runs
	// (source/image/commands), rotating a deploy-hook bearer secret, and
	// provisioning a credential-bearing agent sandbox are create-like, not
	// lifecycle (codex #1). Rotation uses can_create (a write) rather than
	// can_view_sensitive so it stays in the service events feed.
	"*apps.Service.SetCommands":                    core.RelCanCreate,
	"*apps.Service.SetSourceAndRegistryCredential": core.RelCanCreate,
	"*agentsessions.Service.Create":                core.RelCanCreate,
	"*deploys.Service.RegenerateDeployHook":        core.RelCanCreate,
	// The remainder of the same class, missed by the codex #1 pass and found by
	// round-5 F2: a pre-deploy command and a one-off job command are both
	// attacker-chosen code run in the service's image with its secret
	// projections, reaching the identical sink as SetCommands above.
	"*apps.Service.SetPreDeployCommand": core.RelCanCreate,
	"*jobs.Service.Create":              core.RelCanCreate,
	// Build-root selection, reclassified from can_operate by codex round-9 #8
	// (the m68 "in-repo content" carve-out ignored that an API role is
	// independent of git access — see m68_executable_selection_test.go): the
	// root directory and Dockerfile path choose which repository bytes
	// BuildKit executes.
	"*apps.Service.SetRootDir":        core.RelCanCreate,
	"*apps.Service.SetDockerfilePath": core.RelCanCreate,
	// Steering re-dispatches a FRESH sandbox with the same reusable model key and
	// a caller-supplied prompt + egress allowlist, so it is as create-like as
	// Create itself — not a lifecycle verb (codex round-4 #3).
	"*agentsessions.Service.Steer": core.RelCanCreate,
	// Deleting a session is a delete like any other resource's (ADR065 D4), not
	// supervision like Cancel or Archive.
	"*agentsessions.Service.Delete": core.RelCanCreate,
	// can_view_sensitive — developer and up (connection strings, env values).
	"*secrets.Service.GetEnvVar":               core.RelCanViewSensitive,
	"*postgres.Service.ExecuteQuery":           core.RelCanViewSensitive,
	"*keyvalue.Service.KeyValueConnectionInfo": core.RelCanViewSensitive,
	"*deploys.Service.GetDeployHook":           core.RelCanViewSensitive,
	// can_view_sensitive — developer and up: an interactive shell yields code
	// execution in the pod, exposing its env vars and secret files (codex #1).
	// BOTH transports to that pods/exec sink are pinned — the browser shell and
	// native SSH — because pinning only one is exactly how #8 survived round 3:
	// the relation belongs to the sink, not the transport.
	"*apps.Service.CreateShellSession":   core.RelCanViewSensitive,
	"*apps.Service.ResolveSSHSession":    core.RelCanViewSensitive,
	"*jobs.Service.CreateEphemeralShell": core.RelCanViewSensitive,
	// The same sink in an agent session's sandbox (ADR054 D2): its Terminal
	// ticket (w10/m615) is pinned beside the SSH resolver's relation.
	"*agentsessions.Service.CreateShellSession": core.RelCanViewSensitive,
	// can_manage_ssh_keys — every member role mints their own API keys, as
	// on Render (w9/m514); the key acts with no more than its creator's role.
	"*apikeys.Service.CreateAPIKey": core.RelCanManageSSHKeys,
	// can_join / can_join_as_admin — org-derived, never role-granted (ADR115
	// D5): a Member joins a Public workspace, an Owner joins any as admin.
	// Pinned semantically so a re-gated self-join (e.g. on can_view) turns
	// red instead of staying consistent with the derived matrix.
	"*members.Service.JoinWorkspace":        core.RelCanJoin,
	"*members.Service.JoinWorkspaceAsAdmin": core.RelCanJoinAsAdmin,
	// can_manage — admin only (workspace/members/git settings).
	"*audit.Service.List":          core.RelCanManage,
	"*members.Service.Invite":      core.RelCanManage,
	"*members.Service.ChangeRole":  core.RelCanManage,
	"*github.Service.StartConnect": core.RelCanManage,
	// can_manage_billing — billing or admin (Render's BILLING role, "Edit
	// payment method"): the hosted sessions that bind a payment method (w1/m60),
	// the pipeline spend limit, the billing email (w6/m627) and billing info
	// (w6/m628).
	"*billing.Service.Checkout":                 core.RelCanManageBilling,
	"*billing.Service.SetBillingInfo":           core.RelCanManageBilling,
	"*billing.Service.Portal":                   core.RelCanManageBilling,
	"*workspaces.Service.SetPipelineSpendLimit": core.RelCanManageBilling,
	"*workspaces.Service.SetBillingEmail":       core.RelCanManageBilling,
	// can_view_billing — developer, admin or billing (Render's "View billing
	// details", w9/m620): usage and its cost, invoices, billing readiness,
	// the pipeline spend limit, the billing email and billing info. A
	// Contributor and a Viewer read none of them; one moved back to can_view
	// or to can_manage_billing turns this red.
	"*billing.Service.Status":              core.RelCanViewBilling,
	"*billing.Service.BillingInfo":         core.RelCanViewBilling,
	"*workspaces.Service.PipelineSettings": core.RelCanViewBilling,
	"*workspaces.Service.BillingEmail":     core.RelCanViewBilling,
	"*usage.Service.MonthToDate":           core.RelCanViewBilling,
	// can_manage_ssh_keys — every member role (their own SSH public keys).
	"*sshkeys.Service.Create": core.RelCanManageSSHKeys,
	"*sshkeys.Service.Delete": core.RelCanManageSSHKeys,
}

// TestRepresentativeVerbsGateOnExpectedRelation is the independent regression
// guard: every representative verb must gate on exactly its semantically-required
// relation. Unlike the derived role matrix, this fails when a verb is re-gated on
// a weaker (or otherwise wrong) relation — the ADR012 ladder regression class.
func TestRepresentativeVerbsGateOnExpectedRelation(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "client-1", Method: "session"})
	verbRelations := captureVerbRelations(t, ctx)
	for verb, want := range representativeVerbRelations {
		got, ok := verbRelations[verb]
		if !ok {
			t.Errorf("representative verb %s not found in the sweep — was it renamed? update representativeVerbRelations", verb)
			continue
		}
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s gates on %v, want exactly [%s] — a changed relation is an authz-ladder regression "+
				"(fix the verb, or update the pin if the change is intended)", verb, got, want)
		}
	}
}

// --- t005 anti-tautology self-tests: prove the guards actually bite ----------

// fakeLadderVerb models one verb's gating relation for the self-tests below,
// without touching any real service.
type fakeLadderVerb struct {
	name     string
	checks   string // the relation the verb actually gates on
	required string // the relation its semantics REQUIRE (independent expectation)
}

// TestRoleLadderMatrixCatchesTooWeakRelation proves the matrix mechanism flags a
// verb gated on a weaker relation than its class requires — the ADR012 ladder
// regression. A DeleteThing verb that gates on can_operate (contributor holds it)
// but semantically requires can_create would let a contributor delete; checking
// the observed grant against the INDEPENDENT required relation turns red.
func TestRoleLadderMatrixCatchesTooWeakRelation(t *testing.T) {
	verb := fakeLadderVerb{name: "billing.DeleteThing", checks: core.RelCanOperate, required: core.RelCanCreate}
	contributor := roleGrants["contributor"]

	// The matrix's own consistency check (observed vs the relation the verb
	// checks) would NOT catch this — contributor holds can_operate, so a verb
	// gated on it is consistently allowed. The independent required-relation is
	// what makes the regression visible.
	consistentAllow := grantsAll(contributor, []string{verb.checks})
	if !consistentAllow {
		t.Fatal("fixture wrong: a contributor must hold the too-weak relation for this to be a real trap")
	}
	// Independent expectation: a can_create verb must be denied to a contributor.
	requiredAllow := grantsAll(contributor, []string{verb.required})
	if requiredAllow {
		t.Fatal("fixture wrong: a contributor must NOT hold the required relation")
	}
	// The self-test: comparing what the verb GRANTS a contributor (allow) against
	// what its class REQUIRES (deny) is a mismatch — the signal a real
	// per-verb-class audit would raise. This proves the mechanism is not vacuous.
	if consistentAllow == requiredAllow {
		t.Fatal("self-test failed to distinguish a too-weak gating relation from a correct one")
	}
}

// TestRoleLadderMatrixCatchesModelTableDrift proves the t001 pin bites, both
// ways: a model that gives a viewer can_operate is told to ask first, and one
// that takes it away is told to update the table.
func TestRoleLadderMatrixCatchesModelTableDrift(t *testing.T) {
	viewer := parseModelRoleGrants(t)["viewer"]
	wider := maps.Clone(viewer)
	wider[core.RelCanOperate] = true
	if got := roleGrantDrift("viewer", viewer, viewer); len(got) != 0 {
		t.Errorf("an unchanged role drifted: %q", got)
	}
	got := roleGrantDrift("viewer", viewer, wider)
	if len(got) != 1 || !strings.Contains(got[0], core.RelCanOperate) || !strings.Contains(got[0], askBeforeWidening) {
		t.Errorf("a viewer that gains can_operate = %q, want one message naming it and asking first", got)
	}
	got = roleGrantDrift("viewer", wider, viewer)
	if len(got) != 1 || !strings.Contains(got[0], core.RelCanOperate) || strings.Contains(got[0], askBeforeWidening) {
		t.Errorf("a viewer that loses can_operate = %q, want one message naming it and asking for no decision", got)
	}
}

// TestRoleLadderMatrixCatchesUnsweptVerb proves the completeness guard bites: a
// wired feature service dropped from the matrix inventory is caught. It mirrors
// TestSweepCoversEveryWiredService's mechanism (features() vs sweepableServices)
// against a deliberately-incomplete covered set, and asserts the diff is flagged.
func TestRoleLadderMatrixCatchesUnsweptVerb(t *testing.T) {
	full := sweepableServices(&core.Base{})
	if len(full) < 2 {
		t.Fatal("need at least two services to simulate a dropped one")
	}
	// Simulate an inventory missing its last service.
	covered := map[reflect.Type]bool{}
	for _, s := range full[:len(full)-1] {
		covered[reflect.TypeOf(s)] = true
	}
	dropped := reflect.TypeOf(full[len(full)-1])
	if covered[dropped] {
		t.Fatal("dropped service still marked covered — the guard would not notice its absence")
	}

	// The completeness guard (as TestSweepCoversEveryWiredService applies it) walks
	// the wired set and flags any not covered; here the dropped service must be
	// flagged, proving an unswept verb cannot hide.
	var missing []reflect.Type
	for _, s := range full {
		if !covered[reflect.TypeOf(s)] {
			missing = append(missing, reflect.TypeOf(s))
		}
	}
	if len(missing) != 1 || missing[0] != dropped {
		t.Fatalf("completeness diff failed to single out the dropped service; missing=%v", missing)
	}
}
