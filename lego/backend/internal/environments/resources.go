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

package environments

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Render's environment-membership API (w8/188): POST and DELETE
// /environments/{id}/resources add or remove resources by id — a service
// (srv-), Postgres (dpg-), Key Value (red-), environment group (evg-) or
// sandbox group (sbg-, w22/m603) — where bex's own PUT …-links routes replace
// one kind's whole list. A removed resource leaves the environment's project
// too and is ungrouped, as on Render, where a resource belongs to a project
// only through one of its environments (w4/714); the …-links routes keep a
// dropped member in the project. Render's CLI (v2.38.0) and SDK (v1.10.0) move
// a sandbox group with these routes alone: adding one that is in another
// environment moves it, and removing it leaves it in none.

// codeEnvironmentNotEmpty names Render's 409 for deleting an environment (or a
// project) that still holds resources.
const codeEnvironmentNotEmpty = "ENVIRONMENT_NOT_EMPTY"

// EnvironmentOccupied reports whether v holds any resource.
func EnvironmentOccupied(v EnvironmentView) bool {
	return len(v.ServiceIDs)+len(v.DatabaseIDs)+len(v.KeyValueIDs)+len(v.EnvGroupIDs) > 0
}

// NotEmptyError is the 409 REST answers when a delete would orphan resources,
// as Render's API does; the dashboard and GraphQL keep their confirmed
// detach-and-delete flow.
func NotEmptyError(kind, id string) error {
	return core.NewConflictError(codeEnvironmentNotEmpty,
		fmt.Sprintf("the %s still contains resources; move or delete them first, then delete it", kind),
		map[string]any{"id": id})
}

// codeLastEnvironment names the refusal to delete a project's only
// environment, which Render's server refuses too (w1/181).
const codeLastEnvironment = "LAST_ENVIRONMENT"

// lastEnvironmentError is every surface's refusal to delete a project's only
// environment: a 409 on REST, as for an occupied one. Its message carries
// Render's server words, "project contains only this environment", which
// Render's dashboard matches.
func lastEnvironmentError(id string) error {
	return core.NewConflictError(codeLastEnvironment,
		"cannot delete the last environment in a project: the project contains only this environment; you can still delete the entire project",
		map[string]any{"id": id})
}

// resourceIDsArg is the one list ChangeResources takes every kind's ids as, on
// REST and GraphQL.
const resourceIDsArg = "resourceIds"

// resourceKinds groups requested ids by the member kind their prefix names.
type resourceKinds struct{ services, databases, keyValues, envGroups, sandboxGroups []string }

func classifyResources(resourceIDs []string) (resourceKinds, error) {
	var out resourceKinds
	for i, id := range resourceIDs {
		kind, ok := ids.KindOf(id)
		switch {
		case !ok:
			return out, notAResource(i)
		case ids.IsServiceKind(kind):
			out.services = append(out.services, id)
		case kind == ids.Postgres:
			out.databases = append(out.databases, id)
		case kind == ids.KeyValue:
			out.keyValues = append(out.keyValues, id)
		case kind == ids.EnvGroup:
			out.envGroups = append(out.envGroups, id)
		case kind == ids.SandboxGroup:
			out.sandboxGroups = append(out.sandboxGroups, id)
		default:
			return out, notAResource(i)
		}
	}
	return out, nil
}

// notAResource names the entry's index, not its value, which could be
// anything pasted there (w34-routine/443).
func notAResource(index int) error {
	return core.BadEntry(resourceIDsArg, index, "is not a service, Postgres, Key Value, environment group or sandbox group id")
}

// requireSandboxGroups refuses, before any member changes, a sandbox group id
// that names no group of workspaceID: 404 "sandbox group not found", as Render's
// clients read it, on an add and on a removal alike, and the same answer for
// another workspace's group as for one that does not exist.
func (s *Service) requireSandboxGroups(ctx context.Context, workspaceID string, groupIDs []string) error {
	idx := s.sandboxGroups()
	if len(groupIDs) == 0 || idx == nil {
		return nil // an unwired kind is refused where it applies
	}
	groups, err := idx.list(ctx, workspaceID)
	if err != nil {
		return err
	}
	for _, id := range groupIDs {
		if !slices.ContainsFunc(groups, func(g environmentResource) bool { return g.id == id }) {
			return core.SandboxGroupNotFound(id)
		}
	}
	return nil
}

// refuseDefaultSandboxGroup refuses, before any member changes, adding the
// workspace's default sandbox group to an environment: 409
// default_sandbox_group_not_allowed_in_environment, as Render's
// add-resources-to-environment does. A default group an older write already
// placed stays where it is, and deleting its environment or project is still
// refused (core.ContainsDefaultSandboxGroup).
func (s *Service) refuseDefaultSandboxGroup(ctx context.Context, workspaceID string, groupIDs []string) error {
	if len(groupIDs) == 0 || s.SandboxGroups == nil {
		return nil
	}
	groups, err := s.SandboxGroups.SandboxGroups(ctx, workspaceID)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if g.IsDefault && slices.Contains(groupIDs, g.ID) {
			return core.DefaultSandboxGroupNotAllowedInEnvironment(g.ID)
		}
	}
	return nil
}

// ChangeResources adds (or removes) the listed resources to (from) the
// environment, leaving every other member as it is — including one another
// request placed while this one runs, so each kind applies as a delta on the
// named ids, never as a full list computed from an earlier read. A malformed
// id refuses the whole request before anything changes; the kinds then apply
// in turn, and a failure returns every member this request changed in the
// kinds already applied, newest first, to the environment it was in before
// (or to none, in the project it had), so the request is all-or-nothing. When
// a reversal fails too, the answer is ENVIRONMENT_MEMBERSHIP_PARTIAL naming
// the members that may still be changed.
func (s *Service) ChangeResources(ctx context.Context, id string, resourceIDs []string, add bool) (EnvironmentView, error) {
	return s.changeResources(ctx, id, resourceIDs, add, true)
}

func (s *Service) changeResources(ctx context.Context, id string, resourceIDs []string, add, includeMembership bool) (EnvironmentView, error) {
	w, err := s.planMembership(ctx, id, resourceIDs, add)
	if err == nil {
		err = s.applyMembership(ctx, w)
	}
	if err != nil {
		return EnvironmentView{}, core.MemberWithin(err, resourceIDsArg, resourceIDs)
	}
	if !includeMembership {
		return newView(w.e), nil
	}
	return s.toFullView(w.ctx, w.e)
}

// removeResources is REST's DELETE /environments/{id}/resources: it removes
// the listed resources from environment id. Render's Terraform provider moves
// a resource to another environment by removing it with the resource's own id
// where the environment's goes, then adding it to the new one
// (UpdateEnvironmentID, provider v1.9.2), and Render answers that removal 204
// (w22/083). So an id that is one of resourceIDs removes each listed resource
// from the environment it is in, under the same checks, guards and events as
// a removal that names that environment. An id that names neither an
// environment nor a listed resource in one is not found, as before.
func (s *Service) removeResources(ctx context.Context, id string, resourceIDs []string) error {
	if slices.Contains(resourceIDs, id) {
		placed, err := s.placementsOf(ctx, id, resourceIDs)
		if err != nil {
			return err
		}
		if len(placed) > 0 {
			// Every environment's removal is authorized and checked before
			// the first changes, so the request stays all-or-nothing.
			writes := make([]membershipWrite, 0, len(placed))
			for _, p := range placed {
				w, err := s.planMembership(ctx, ids.EnvironmentPublicID(p.environment), p.members, false)
				if err != nil {
					return err
				}
				writes = append(writes, w)
			}
			return s.applyMembership(ctx, writes...)
		}
	}
	_, err := s.changeResources(ctx, id, resourceIDs, false, false)
	return err
}

// environmentMembers is the listed resources that are in one environment.
type environmentMembers struct {
	environment string
	members     []string
}

// placementsOf finds the environment each of resourceIDs is in, grouped by
// environment in the order they are listed. It looks in the workspace that
// holds resource id: found by id for a service, Postgres or Key Value, and
// the caller's acting workspace for an env or sandbox group. It finds none
// when a listed id is malformed, when no workspace the caller belongs to
// holds id, or when id is in no environment. A listed resource in no
// environment is left out, as a removal leaves a non-member.
func (s *Service) placementsOf(ctx context.Context, id string, resourceIDs []string) ([]environmentMembers, error) {
	want, err := classifyResources(resourceIDs)
	if err != nil || s.Store == nil {
		return nil, nil // the removal's own checks answer
	}
	kind, _ := ids.KindOf(id)
	ctx, err = s.ScopeByVisibleID(ctx, "", s.memberOwner(kind, id))
	if err != nil {
		return nil, err
	}
	workspace, ok := s.Tenant(ctx)
	if !ok {
		return nil, nil
	}
	var listings []map[string][]string
	if len(want.services) > 0 {
		byEnvironment, err := s.Store.ListWorkspaceEnvironmentServices(ctx, workspace)
		if err != nil {
			return nil, err
		}
		listings = append(listings, byEnvironment)
	}
	for _, k := range []memberKind{
		{requested: want.databases, idx: s.databases()},
		{requested: want.keyValues, idx: s.keyValues()},
		{requested: want.envGroups, idx: s.envGroups()},
		{requested: want.sandboxGroups, idx: s.sandboxGroups()},
	} {
		if len(k.requested) == 0 {
			continue
		}
		byEnvironment, err := idsByEnvironment(ctx, k.idx, workspace)
		if err != nil {
			return nil, err
		}
		listings = append(listings, byEnvironment)
	}
	environmentOf := map[string]string{}
	for _, byEnvironment := range listings {
		for environmentID, memberIDs := range byEnvironment {
			for _, mid := range memberIDs {
				environmentOf[mid] = environmentID
			}
		}
	}
	if environmentOf[id] == "" {
		return nil, nil
	}
	var out []environmentMembers
	for _, rid := range resourceIDs {
		environmentID := environmentOf[rid]
		if environmentID == "" {
			continue
		}
		i := slices.IndexFunc(out, func(p environmentMembers) bool { return p.environment == environmentID })
		if i < 0 {
			i = len(out)
			out = append(out, environmentMembers{environment: environmentID})
		}
		out[i].members = append(out[i].members, rid)
	}
	return out, nil
}

// memberOwner reads the workspace that holds member id, for the kinds core
// finds by id: a service, Postgres or Key Value. Other kinds have none.
func (s *Service) memberOwner(kind ids.Kind, id string) core.ResourceOwner {
	var workspaceOf func(context.Context, string) (string, error)
	switch {
	case ids.IsServiceKind(kind):
		workspaceOf = s.ServiceWorkspace
	case kind == ids.Postgres:
		workspaceOf = s.DatabaseWorkspace
	case kind == ids.KeyValue:
		workspaceOf = s.KeyValueWorkspace
	default:
		return nil
	}
	return func(ctx context.Context) ([]string, error) {
		workspace, err := workspaceOf(ctx, id)
		return []string{workspace}, err
	}
}

// membershipWrite is one environment's ChangeResources request, authorized
// and checked by planMembership, for applyMembership to apply.
type membershipWrite struct {
	id  string          // the environment as the request named it
	ctx context.Context // bound to the environment's workspace
	e   store.Environment
	add bool
	// kinds are the request's member kinds, in the order they apply.
	kinds []memberKind
	// audited is whether the request names a kind other than services, which
	// record a move event of their own.
	audited bool
}

// planMembership authorizes and checks a ChangeResources request on
// environment id, changing nothing.
func (s *Service) planMembership(ctx context.Context, id string, resourceIDs []string, add bool) (membershipWrite, error) {
	// Write authorization and existence first (w31/360): a Viewer or non-Admin
	// Developer on an ACL-bearing environment learns nothing about id format
	// rules or sandbox group existence, and deferred allowed-write auditing
	// keeps 400/403/404 refusals from emitting "status": "success" audit rows.
	writeCtx, e, err := s.authorizeMembershipWrite(ctx, id)
	if err != nil {
		return membershipWrite{}, err
	}

	if len(resourceIDs) == 0 {
		return membershipWrite{}, fmt.Errorf("%w: %s is required", core.ErrBadRequest, resourceIDsArg)
	}
	for i, rid := range resourceIDs {
		if err := postgres.RefuseReplicaMember(writeCtx, s.Base, e.TenantID, resourceIDsArg, i, rid); err != nil {
			return membershipWrite{}, err
		}
	}
	want, err := classifyResources(resourceIDs)
	if err != nil {
		return membershipWrite{}, err
	}
	if err := s.requireSandboxGroups(writeCtx, e.TenantID, want.sandboxGroups); err != nil {
		return membershipWrite{}, err
	}
	if add {
		if err := s.refuseDefaultSandboxGroup(writeCtx, e.TenantID, want.sandboxGroups); err != nil {
			return membershipWrite{}, err
		}
	}
	// Sandbox groups go first, so that a protected environment a group would
	// leave refuses the request before any other member changes (w22/m603).
	kinds := []memberKind{
		{requested: want.sandboxGroups, idx: s.sandboxGroups()},
		{requested: want.services, services: true},
		{requested: want.databases, idx: s.databases()},
		{requested: want.keyValues, idx: s.keyValues()},
		{requested: want.envGroups, idx: s.envGroups()},
	}
	// Cross-kind preflight (w31/360, w31/498): validate every requested kind's
	// wiring, workspace ownership, protected-source exit guards, and w1/191
	// linked-group guards before mutating any kind, so a deterministic refusal
	// never patches CRs or emits bogus forward+reverse service_moved events.
	for _, k := range kinds {
		if len(k.requested) > 0 && !k.services && k.idx == nil {
			return membershipWrite{}, ErrEnvironmentsUnavailable
		}
	}
	exit, err := s.loadExitGuard(writeCtx, e.TenantID)
	if err != nil {
		return membershipWrite{}, err
	}
	mode := removeMembers
	if add {
		mode = addMembers
	}
	preflightCtx := writeCtx
	if add && len(want.services) > 0 {
		preflightCtx = envgroups.WithPlannedServicesInEnvironment(writeCtx, e.ID, want.services)
	}
	for _, k := range kinds {
		if len(k.requested) == 0 {
			continue
		}
		if k.services {
			if err := s.preflightServices(preflightCtx, e, k.requested, mode, exit); err != nil {
				return membershipWrite{}, err
			}
			continue
		}
		if _, _, err := s.preflightMembers(preflightCtx, k.idx, e, k.requested, mode, exit); err != nil {
			return membershipWrite{}, err
		}
	}
	return membershipWrite{
		id: id, ctx: writeCtx, e: e, add: add, kinds: kinds,
		audited: len(want.sandboxGroups)+len(want.databases)+len(want.keyValues)+len(want.envGroups) > 0,
	}, nil
}

// applyMembership applies the planned writes in turn, and each one's kinds in
// their order. When one fails, every member the writes changed goes back to
// where it was, newest first, and only those: the others may have been placed
// by a concurrent request since.
func (s *Service) applyMembership(ctx context.Context, writes ...membershipWrite) error {
	var done []appliedKind
	changedWrite := make([]bool, len(writes))
	for wi, w := range writes {
		var stamped []store.MemberRules
		for _, k := range w.kinds {
			if len(k.requested) == 0 {
				continue
			}
			var e store.Environment
			var failed string
			var err error
			e, k.changed, failed, err = s.changeKind(w.ctx, k, w.id, k.requested, w.add)
			done = append(done, appliedKind{w, k})
			if !k.services && len(k.changed) > 0 {
				changedWrite[wi] = true
			}
			if err != nil {
				return s.reverseMembership(done, w.e.ID, failed, err)
			}
			if _, layered := k.idx.(layeredIndex); w.add && (k.services || layered) {
				stamped = append(stamped, e.MemberRules())
			}
		}
		if len(stamped) > 0 {
			if err := s.settle(w.ctx, w.e.ID, stamped...); err != nil {
				return s.reverseMembership(done, w.e.ID, "", err)
			}
		}
	}
	for wi, w := range writes {
		if w.audited && changedWrite[wi] {
			s.RecordAllowedWrite(ctx, "environments.ChangeResources", core.RelCanCreate, w.e.TenantID, environmentTarget(w.e), w.e.Name)
		}
	}
	return nil
}

// appliedKind is one kind of a write that applyMembership has applied, at least
// in part.
type appliedKind struct {
	w membershipWrite
	k memberKind
}

// reverseMembership undoes what a request has applied, newest first, once its
// write on environment environmentID met cause, at member failed when one
// member's change did. It answers cause, or names the members it could not
// return.
func (s *Service) reverseMembership(done []appliedKind, environmentID, failed string, cause error) error {
	var kept []string
	for _, d := range slices.Backward(done) {
		kept = append(kept, s.reverseKind(d.w.ctx, d.k, d.w.e.ID)...)
	}
	return membershipInterrupted(environmentID, kept, failed, cause)
}

// memberKind is one member kind of a ChangeResources request: the ids it names
// and, once applied, the members it changed.
type memberKind struct {
	requested []string
	changed   []memberChange
	// services marks the kind with its own store verb; idx serves the
	// label-backed kinds (nil when that kind is unwired).
	services bool
	idx      resourceIndex
}

// memberChange is one member a membership write changed, with where it was
// before.
type memberChange struct {
	id   string
	from placement
}

// placement is where a member was: its environment ("" for none) and, only
// when that is none, its project ("" for none), which an add replaces with the
// target's. A member in an environment is in that environment's project.
type placement struct{ environment, project string }

func placedAt(environmentID, projectID string) placement {
	if environmentID != "" {
		return placement{environment: environmentID}
	}
	return placement{project: projectID}
}

// changedIDs is the ids of changes.
func changedIDs(changes []memberChange) []string {
	out := make([]string, len(changes))
	for i, c := range changes {
		out[i] = c.id
	}
	return out
}

// changeKind adds (add) or removes only memberIDs of k's kind, leaving every
// other member as it is. It returns the members it changed — on failure too,
// with the member it stopped at when one member's change failed — which a
// reversal returns to where they were, and the environment whose rules it gave
// the arrivals, for settle.
func (s *Service) changeKind(ctx context.Context, k memberKind, id string, memberIDs []string, add bool) (store.Environment, []memberChange, string, error) {
	if k.services {
		e, changed, err := s.changeServices(ctx, id, memberIDs, add)
		return e, changed, "", err
	}
	mode := removeMembers
	if add {
		mode = addMembers
	}
	_, e, changed, failed, err := s.changeMembers(ctx, k.idx, id, memberIDs, mode)
	return e, changed, failed, err
}

// reverseKind returns each member k changed in environment envID to where it
// was before, and only while it is still where this request put it, so a member
// another request has moved since stays where that request put it: a member an
// add took from another environment goes back to it, one it placed from no
// environment leaves again for the project it was in, and one a removal took
// out rejoins. It returns the members it could not return.
func (s *Service) reverseKind(ctx context.Context, k memberKind, envID string) []string {
	var origins []placement
	byOrigin := map[placement][]string{}
	for _, c := range k.changed {
		if _, seen := byOrigin[c.from]; !seen {
			origins = append(origins, c.from)
		}
		byOrigin[c.from] = append(byOrigin[c.from], c.id)
	}
	var kept []string
	for _, from := range origins {
		memberIDs := byOrigin[from]
		var err error
		switch {
		case from.environment == "" && k.services:
			err = s.releaseServices(ctx, envID, from.project, memberIDs)
		case from.environment == "":
			err = s.releaseMembers(ctx, k.idx, envID, from.project, memberIDs)
		default:
			// Taken from another environment: still in envID. Removed from
			// envID: in no environment.
			at := envID
			if from.environment == envID {
				at = ""
			}
			if k.services {
				err = s.returnServices(ctx, at, from.environment, memberIDs)
			} else {
				err = s.returnMembers(ctx, k.idx, at, from.environment, memberIDs)
			}
		}
		if err != nil {
			log.Printf("environments: returning %v from %s to %+v: %v", memberIDs, envID, from, err)
			kept = append(kept, memberIDs...)
		}
	}
	return kept
}
