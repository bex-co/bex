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

package keyvalue

import (
	"context"
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// ActionCapabilities projects the Key Value lifecycle verbs' decisions for
// ONE store in the acting workspace (ADR087, w6/m136): suspend and resume,
// both can_operate and, on a protected member, the Admin check setSuspended
// adds there (core.RestrictedDecision, w4/m578), with suspend carrying the
// protected-environment confirmation hint for that Admin and resume the
// dunning gate — the same core predicates setSuspended enforces.
// view_connection_info (can_view_sensitive) and update_ip_allow_list
// (can_create, the PATCH's own permission since w9/m619) read the same way as
// the verbs a protected environment keeps to Admins (w4/m594); the latter also
// decides EnableInternalAuth, the same verb on the same permission, which the
// dashboard's control reads (w36/m982). So does
// delete (can_create, DeleteKeyValue's own permission, w4/724). There is
// deliberately NO restart row: the verb does not exist for Key Value, and the
// projection must not invent one (an absent action means "does not exist for
// this type").
func (s *Service) ActionCapabilities(ctx context.Context, name string) ([]core.ActionDecision, error) {
	ctx, err := s.ScopeActionTarget(ctx, name, s.KeyValueWorkspace)
	if err != nil {
		return nil, err
	}
	kv, err := s.fetchLiveKeyValue(ctx, core.RelCanView, name)
	if err != nil {
		return nil, err
	}
	if err := s.RequireResourceInActingWorkspace(ctx, kv.Labels, core.NotFound("Key Value")); err != nil {
		return nil, err
	}
	// Bound to the acting workspace above — probe it directly, and compute
	// preconditions only for an allowed decision (a viewer pays no protection
	// or billing reads, and learns nothing from them).
	workspace := core.WorkspaceObject(s.WorkspaceOrDefault(ctx))
	keyGrant := s.KeyGrantIntersector(ctx)
	operate := keyGrant(s.CanDecisionOn(ctx, core.RelCanOperate, workspace), core.KeyKeyValueManage)
	// Every row is a restricted verb: on a protected member each reads as the
	// verb's own fresh workspace-manage check, one protection read and one
	// check shared by all (w4/m578, w4/m594).
	protected := sync.OnceValues(func() (bool, error) {
		return core.EnvironmentProtected(ctx, s.Protection, kv.Labels[core.LabelEnvironment])
	})
	admin := sync.OnceValue(func() error { return s.AuthorizeKeyValueFresh(ctx, core.RelCanManage, kv) })
	suspend, isProtected := core.RestrictedDecision("suspend", operate, protected, admin)
	resume, _ := core.RestrictedDecision("resume", operate, protected, admin)
	suspendPre, resumePre := core.LifecyclePreconditions(kv.Spec.Suspended, kv.Spec.Suspended, isProtected, resume, func() string {
		return core.BillingPrecondition(s.RequireResumeBilling(ctx, kv.Labels[core.LabelTenant], core.PaidPlan(kv.Spec.Plan)))
	})
	credentialsBase := keyGrant(s.CanDecisionOn(ctx, core.RelCanViewSensitive, workspace), core.KeyKeyValueConnection)
	credentials, _ := core.RestrictedDecision(core.VerbViewCredentials, credentialsBase, protected, admin)
	create := keyGrant(s.CanDecisionOn(ctx, core.RelCanCreate, workspace), core.KeyKeyValueManage)
	accessControl, _ := core.RestrictedDecision(core.VerbChangeAccessControl, create, protected, admin)
	// The row decides two verbs past the allowlist patch: EnableInternalAuth
	// meets the billing gate whenever internal auth is off (already on, it
	// no-ops before the gate), and a public store's allowlist change meets it
	// through DunningHolds. A private store with internal auth on meets it on
	// neither. Name the gate in exactly the held states, as the resume row
	// does, so a client never offers a control the verb then refuses.
	accessPre := ""
	if accessControl.Allowed() && (!kv.Spec.InternalAuth || kv.Spec.Public) {
		accessPre = s.BillingPreconditionFor(ctx, kv.Labels[core.LabelTenant])
	}
	remove, _ := core.RestrictedDecision("delete", create, protected, admin)
	return []core.ActionDecision{
		core.DecideAction(core.ActionSuspend, suspend, suspendPre),
		core.DecideAction(core.ActionResume, resume, resumePre),
		core.DecideAction(core.ActionViewConnectionInfo, credentials, ""),
		core.DecideAction(core.ActionUpdateIPAllowList, accessControl, accessPre),
		core.DecideAction(core.ActionDelete, remove, ""),
	}, nil
}
