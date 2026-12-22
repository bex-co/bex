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

package apps

import (
	"context"
	"errors"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// protection.go is the destructive-verb guard w6/m19 (protected-environment
// ACLs) adds on top of every App-lifecycle verb: Delete, Suspend, and
// applyCreate's redeploy-an-existing-service path (the "direct-deploy-
// override" the milestone names — a manual apply that overrides what's
// already running, as opposed to the git-push auto-deploy pipeline's
// unexported redeploy, which is NOT guarded: it is triggered by an HMAC-
// verified webhook, not a human, and Render's own protected environments
// don't block a service's own configured auto-deploy).
//
// Guarded verbs read the caller's confirmation phrase off the context
// (core.ConfirmFrom) rather than taking a new parameter, because they are
// reached through generic REST/GraphQL/MCP forwarding helpers shared with
// unguarded verbs (Restart, Resume, …) that all share a fixed
// func(ctx, name string) shape. The context seam lives in core because Apps,
// Postgres, and Key Value now share the same transport-independent
// confirmation mechanism (core.WithConfirm records the phrase).

// The guarded set and the rule that generates it (w4/m126, recorded in
// ADR032): a protected environment guards a verb that can lose data, change
// what the resource IS, or take it offline — the same rule w4/m127 applied to
// datastores. For a service, "what it is" is the code it runs, which yields
// three confirmation verbs on top of delete/suspend/direct-deploy:
//
//   - "repoint"      — image, repo, branch, registry credential (which code)
//   - "redefine"     — build/start/pre-deploy/cron commands, Dockerfile path,
//     root dir (how it is built and what it executes)
//   - "take offline" — enabling maintenance mode, which 503s every host
//
// One phrase per class, not per setter: the per-verb design exists so a confirm
// typed for a cheap verb cannot arm an expensive one, and within a class the
// stakes are identical.
//
// The alternative rule considered and rejected — "guard every verb that mints a
// release" — is mechanically tidier and fails on the very finding that opened
// the milestone: setImage mints NO release (the image is staged and applied by
// the next deploy), so a release-based rule would have missed the headline bug
// while guarding a health-check-path edit that cannot hurt anyone.
//
// protectedSourceVerb is that rule applied to a source patch: the confirmation
// it needs on a protected member, or "" when it changes neither.
func protectedSourceVerb(patch sourcePatch) string {
	switch {
	case patch.Image != nil || patch.Repo != nil:
		// Repointing at different code. Worse than it looks: the change is
		// invisible until an unrelated trigger applies it, so nobody watching
		// the service sees a rollout at the moment the decision was made.
		return "repoint"
	case patch.Branch != nil || patch.RegistryCredentialID != nil:
		return "repoint"
	default:
		return ""
	}
}

// appProtected is the predicate half of requireUnprotected — shared with the
// capability projection (ADR087, w6/m136) so what it reports and what the
// guard enforces are structurally the same answer. False for: the store being
// unwired (hand-applied/DB-less mode has no environment concept at all), an
// App with no store row (same reason), or one whose environment is
// unprotected (or which has none) — protection is opt-in.
func (s *Service) appProtected(ctx context.Context, a *appv1alpha1.App) (bool, error) {
	if s.Store == nil {
		return false, nil
	}
	id := managedAppID(a)
	if id == "" {
		return false, nil
	}
	// Memoized: a multi-field patch asks this once per guarded row, in each of
	// its two passes, and the answer cannot change mid-request.
	protectedStatus, err := core.Memoized(ctx, "appProtected:"+id, func() (string, error) {
		return s.Store.GetAppProtectedStatus(ctx, id)
	})
	if err != nil {
		// Delete is deliberately row-first. If a process dies or the request is
		// cancelled after removing that source row but before deleting the CR,
		// the retry must still remove the orphaned Kubernetes object. A missing
		// row has no Environment whose protection could be bypassed.
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return protectedStatus == core.ProtectedStatusProtected, nil
}

// ProtectionGuard lends this predicate to sibling features (secrets, w8/193;
// jobs, w38/m1051) that restrict verbs on a protected service to Admins. A
// value, not Service methods, so the verb sweeps do not take it for an
// authorized verb.
func (s *Service) ProtectionGuard() protectionGuard { return protectionGuard{s} }

type protectionGuard struct{ s *Service }

func (g protectionGuard) AppProtected(ctx context.Context, a *appv1alpha1.App) (bool, error) {
	return g.s.appProtected(ctx, a)
}

// requireUnprotected restricts the verbs Render reserves to Admins on a App
// belonging to a protectedStatus=protected Environment (core.ProtectedVerbRestricted;
// w8/187): the caller must pass a fresh workspace-manage check, and a
// non-Admin's refusal is coded PROTECTED_ENVIRONMENT_ADMIN_REQUIRED as a
// datastore's is (core.ProtectedAdminError; w4/728). Every other verb passes,
// and none asks for a typed phrase.
func (s *Service) requireUnprotected(ctx context.Context, a *appv1alpha1.App, verb string) error {
	return core.RequireAppAdmin(ctx, s.ProtectionGuard(), a, verb, func() error {
		return s.AuthorizeAppFresh(ctx, core.RelCanManage, a)
	})
}

func (s *Service) environmentProtectionStore() core.EnvironmentProtectionStore {
	if s.EnvironmentProtection != nil {
		return s.EnvironmentProtection
	}
	if p, ok := s.Store.(core.EnvironmentProtectionStore); ok {
		return p
	}
	return nil
}

// requireDatastoreAccessAdmin enforces Render's protected-environment Admin
// check for member-authenticated Blueprint changes to a Database's or
// KeyValue's ipAllowList/public access control (w31/220). Automated push
// auto-sync workers carrying core.WithBlueprintSync bypass it (ADR032).
func (s *Service) requireDatastoreAccessAdmin(ctx context.Context, environmentID string, admin func() error) error {
	if core.BlueprintSync(ctx) {
		return nil
	}
	return core.RequireEnvironmentAdmin(ctx, s.environmentProtectionStore(), environmentID, core.VerbChangeAccessControl, admin)
}

// datastoreAccess is a Postgres's or Key Value's inbound access: its IP rules
// and whether it is public.
type datastoreAccess struct {
	rules  []appv1alpha1.IPAllowEntry
	public bool
}

// requireStackDatastoreAccess is requireDatastoreAccessAdmin for a Blueprint
// update of a Postgres or Key Value in environmentID, asked only when the
// update changes its access. The plan asks it of the spec it previews, before
// the apply's first write, and the apply again of the spec it writes
// (w22/m1210).
func (s *Service) requireStackDatastoreAccess(ctx context.Context, environmentID string, from, to datastoreAccess, admin func() error) error {
	if slices.Equal(from.rules, to.rules) && from.public == to.public {
		return nil
	}
	return s.requireDatastoreAccessAdmin(ctx, environmentID, admin)
}
