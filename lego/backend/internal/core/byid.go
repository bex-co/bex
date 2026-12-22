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
	"context"
	"errors"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// ResourceOwner reads the workspaces a by-id resource belongs to, unscoped:
// none for an id that exists nowhere. Most resources live in one; a service
// event, a push notification or a GitHub installation can be recorded in
// several. It is a routing read only — the verb still authorizes and loads the
// resource through its usual scoped path.
type ResourceOwner func(ctx context.Context) ([]string, error)

// ScopeByID picks the workspace a by-id verb acts in (w4/m172), per ADR072's
// by-id matrix (w5/m115). An explicit ownerID, or a workspace the request
// already names, decides exactly as before. Otherwise the resource's OWN
// workspace does — so a member of several workspaces reaches their resource by
// id without guessing ?ownerId=, as Render's by-id endpoints take no owner.
//
// It only routes. The verb's own Authorize then decides membership and the
// relation, and writes the audit row: a caller outside the owning workspace
// gets the typed-id 403 ADR072 #8 keeps (w4/199), recorded once like any other
// refusal. An unknown id, or no caller identity, stays on the default path,
// whose scoped lookup answers its own not-found. The store being off
// (Workspace nil) means one workspace and nothing to route.
func (b *Base) ScopeByID(ctx context.Context, ownerID string, owner ResourceOwner) (context.Context, error) {
	return b.scopeByID(ctx, ownerID, owner, false)
}

// ScopeByVisibleID is ScopeByID for the matrix's named exemptions: only the
// caller's own workspaces count, so a resource held nowhere they belong stays
// on the default path and reads not-found. It is for ids a caller could
// enumerate (GitHub installation numbers), for resources whose owner is only
// discoverable in the caller's own workspaces (sandboxes), and for the
// caller's own rows in a workspace they have left (claim selections). Action
// projections reach it through ScopeActionTarget.
func (b *Base) ScopeByVisibleID(ctx context.Context, ownerID string, owner ResourceOwner) (context.Context, error) {
	return b.scopeByID(ctx, ownerID, owner, true)
}

// ScopeActionTarget picks the workspace an action projection answers for
// (ADR087). A named workspace decides, and a target held elsewhere is absent
// there. With none named, the target's own workspace decides when the caller
// belongs to it, as on every other by-id read. When they do not, the
// projection answers for their default workspace as if they had named it, so
// the target reads exactly like one that does not exist. owner is the target
// kind's routing read (ServiceWorkspace, DatabaseWorkspace,
// KeyValueWorkspace).
func (b *Base) ScopeActionTarget(ctx context.Context, id string, owner func(context.Context, string) (string, error)) (context.Context, error) {
	holder := ""
	ctx, err := b.ScopeByVisibleID(ctx, "", func(ctx context.Context) ([]string, error) {
		var err error
		holder, err = owner(ctx, id)
		return []string{holder}, err
	})
	if err != nil || holder == "" {
		return ctx, err
	}
	if _, routed := WorkspaceFrom(ctx); routed {
		return ctx, nil
	}
	acting, _ := b.Tenant(ctx)
	return WithWorkspace(ctx, acting), nil
}

func (b *Base) scopeByID(ctx context.Context, ownerID string, owner ResourceOwner, visibleOnly bool) (context.Context, error) {
	if ownerID != "" {
		return WithWorkspace(ctx, ownerID), nil
	}
	if _, named := WorkspaceFrom(ctx); named || b == nil || b.Workspace == nil || owner == nil {
		return ctx, nil
	}
	caller, ok := IdentityFrom(ctx)
	if !ok {
		return ctx, nil
	}
	workspaces, err := owner(ctx)
	if err != nil {
		return ctx, err
	}
	workspace, err := b.pickOwner(ctx, caller, workspaces, visibleOnly)
	if err != nil || workspace == "" {
		return ctx, err
	}
	return WithWorkspace(ctx, workspace), nil
}

// pickOwner chooses the workspace among those holding a resource. One decides
// alone — membership is the verb's question, not the router's. Among several,
// the caller's default wins, then the only one they belong to; two or more of
// theirs is ambiguous (ErrConflict: name ownerId), and none of theirs routes
// to the first, where the verb refuses and audits. visibleOnly drops the
// workspaces the caller does not belong to before choosing.
func (b *Base) pickOwner(ctx context.Context, caller Identity, workspaces []string, visibleOnly bool) (string, error) {
	workspaces = slices.DeleteFunc(slices.Clone(workspaces), func(w string) bool { return w == "" })
	if len(workspaces) == 1 && !visibleOnly {
		return workspaces[0], nil
	}
	if len(workspaces) == 0 {
		return "", nil
	}
	if def, ok := b.Workspace.Tenant(ctx, caller); ok && slices.Contains(workspaces, def) {
		return def, nil
	}
	var mine []string
	for _, w := range workspaces {
		switch err := b.requireMember(ctx, caller, w); {
		case err == nil:
			mine = append(mine, w)
		case !errors.Is(err, ErrForbidden):
			return "", err
		}
		if len(mine) > 1 {
			return "", NewConflictError("OWNER_AMBIGUOUS",
				"the resource is in more than one of your workspaces; name the workspace (ownerId, or workspaceId on MCP)", nil)
		}
	}
	switch {
	case len(mine) == 1:
		return mine[0], nil
	case visibleOnly:
		return "", nil
	}
	return workspaces[0], nil
}

// ServiceWorkspace reads the workspace holding the live service whose srv- id
// is id, unscoped, as a ResourceOwner does: "" when no live service has that
// id, when it carries no workspace, or when its copies disagree. Only the id
// label matches, never a name, so a service name a named workspace would
// resolve is never routed to another workspace. Like DatabaseWorkspace and
// KeyValueWorkspace it only routes: ViewableWorkspace decides whether the
// caller may be told the answer.
func (b *Base) ServiceWorkspace(ctx context.Context, id string) (string, error) {
	if b == nil || b.Client == nil || !validLabelLookupValue(id) {
		return "", nil
	}
	var list appv1alpha1.AppList
	if err := b.Client.List(ctx, &list, client.MatchingLabels{LabelAppID: id}); err != nil {
		return "", err
	}
	apps := serviceAppsFor(ctx, list.Items)
	objs := make([]client.Object, len(apps))
	for i := range apps {
		objs[i] = &apps[i]
	}
	return liveWorkspace(objs...), nil
}

// HasViewableServiceByName reports whether any workspace the caller can view
// holds a live service addressed by name (displayed name, creation name, or CR
// name). It is a routing read for the MCP gate when a caller with several
// workspaces omits workspaceId (w37/021): a service name the caller can view
// keeps the no-workspace sentence, while one nothing viewable holds answers
// Render's lookup error.
func (b *Base) HasViewableServiceByName(ctx context.Context, name string) (bool, error) {
	if b == nil || b.Client == nil || name == "" {
		return false, nil
	}
	memberIDs, err := b.ListOwnerIDs(ctx, nil)
	if err != nil {
		return false, err
	}
	if len(memberIDs) == 0 {
		return false, nil
	}
	req, err := labels.NewRequirement(LabelTenant, selection.In, memberIDs)
	if err != nil {
		return false, err
	}
	var list appv1alpha1.AppList
	if err := b.Client.List(ctx, &list, client.MatchingLabelsSelector{Selector: labels.NewSelector().Add(*req)}); err != nil {
		return false, err
	}
	apps := serviceAppsFor(ctx, list.Items)
	unviewable := map[string]bool{}
	for i := range apps {
		a := &apps[i]
		owner := a.Labels[LabelTenant]
		if owner == "" || unviewable[owner] || NotFoundIfDeleting(a) != nil {
			continue
		}
		if DisplayedAppName(a) != name && AppPublicName(a) != name && a.Name != name && a.Name != CRName(owner, name) {
			continue
		}
		switch err := b.CheckViewableWorkspace(ctx, owner); {
		case err == nil:
			return true, nil
		case errors.Is(err, ErrAuthzUnavailable):
			return false, err
		default:
			unviewable[owner] = true
		}
	}
	return false, nil
}

// DatabaseWorkspace is ServiceWorkspace for the Postgres whose id (its CR
// name) is id, or whose read replica id is "<primary>-ro-<name>" when that
// replica is declared on the primary's spec (w5/m1055).
func (b *Base) DatabaseWorkspace(ctx context.Context, id string) (string, error) {
	if b == nil || b.Client == nil {
		return "", nil
	}
	if primary, replica, ok := SplitReadReplicaID(id); ok {
		d, err := b.findDatabase(ctx, primary)
		if err == nil && !HasReadReplica(d, replica) {
			return "", nil
		}
		return foundWorkspace(d, err)
	}
	return foundWorkspace(b.findDatabase(ctx, id))
}

// KeyValueWorkspace is ServiceWorkspace for the Key Value whose id (its CR
// name) is id.
func (b *Base) KeyValueWorkspace(ctx context.Context, id string) (string, error) {
	if b == nil || b.Client == nil {
		return "", nil
	}
	return foundWorkspace(b.findKeyValue(ctx, id))
}

func foundWorkspace(obj client.Object, err error) (string, error) {
	if apierrors.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return liveWorkspace(obj), nil
}

// liveWorkspace is the workspace the live objects share: "" when none is live
// (a deleting resource reads as gone, NotFoundIfDeleting), when one carries no
// workspace, or when two disagree.
func liveWorkspace(objs ...client.Object) string {
	workspace := ""
	for _, obj := range objs {
		if NotFoundIfDeleting(obj) != nil {
			continue
		}
		owner := obj.GetLabels()[LabelTenant]
		if owner == "" || workspace != "" && owner != workspace {
			return ""
		}
		workspace = owner
	}
	return workspace
}

// ViewableWorkspace reports whether the caller may view what workspace holds:
// a member of it who holds can_view there, past its two-factor requirement,
// which is the test a by-id read of a resource held there passes
// (checkWorkspaceAccess). It writes no audit row, so an adapter may ask it
// before deciding what an answer can name; it is never a verb's gate. With no
// membership store or no caller identity it answers false.
func (b *Base) ViewableWorkspace(ctx context.Context, workspace string) bool {
	return b.CheckViewableWorkspace(ctx, workspace) == nil
}

// CheckViewableWorkspace is ViewableWorkspace with its reason, for an answer
// that must not read "may not view" into "could not tell": the refusal
// checkWorkspaceAccess gives, ErrForbidden with no caller identity or no
// workspace, and ErrAuthzUnavailable with no membership store or when one of
// the stores fails.
func (b *Base) CheckViewableWorkspace(ctx context.Context, workspace string) error {
	if b == nil || b.Workspace == nil {
		return ErrAuthzUnavailable
	}
	if _, ok := IdentityFrom(ctx); !ok || workspace == "" {
		return ErrForbidden
	}
	return b.checkWorkspaceAccess(ctx, RelCanView, workspace)
}
