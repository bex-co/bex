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

// resourceKinds groups requested ids by the member kind their prefix names.
type resourceKinds struct{ services, databases, keyValues, envGroups, sandboxGroups []string }

func classifyResources(resourceIDs []string) (resourceKinds, error) {
	var out resourceKinds
	for _, id := range resourceIDs {
		kind, ok := ids.KindOf(id)
		switch {
		case !ok:
			return out, notAResource(id)
		case kind == ids.Service:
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
			return out, notAResource(id)
		}
	}
	return out, nil
}

func notAResource(id string) error {
	return fmt.Errorf("%w: %q is not a service, Postgres, Key Value, environment group or sandbox group id", core.ErrBadRequest, id)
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
	// Write authorization and existence first (w31/360): a Viewer or non-Admin
	// Developer on an ACL-bearing environment learns nothing about id format
	// rules or sandbox group existence, and deferred allowed-write auditing
	// keeps 400/403/404 refusals from emitting "status": "success" audit rows.
	writeCtx, e, err := s.authorizeMembershipWrite(ctx, id)
	if err != nil {
		return EnvironmentView{}, err
	}

	if len(resourceIDs) == 0 {
		return EnvironmentView{}, fmt.Errorf("%w: resourceIds is required", core.ErrBadRequest)
	}
	want, err := classifyResources(resourceIDs)
	if err != nil {
		return EnvironmentView{}, err
	}
	if err := s.requireSandboxGroups(writeCtx, e.TenantID, want.sandboxGroups); err != nil {
		return EnvironmentView{}, err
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
			return EnvironmentView{}, ErrEnvironmentsUnavailable
		}
	}
	exit, err := s.loadExitGuard(writeCtx, e.TenantID)
	if err != nil {
		return EnvironmentView{}, err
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
				return EnvironmentView{}, err
			}
			continue
		}
		if _, _, err := s.preflightMembers(preflightCtx, k.idx, e, k.requested, mode, exit); err != nil {
			return EnvironmentView{}, err
		}
	}

	var done []memberKind
	for _, k := range kinds {
		if len(k.requested) == 0 {
			continue
		}
		var failed string
		k.changed, failed, err = s.changeKind(writeCtx, k, id, k.requested, add)
		done = append(done, k)
		if err != nil {
			// Reverse only the members this request changed: the others may
			// have been placed by a concurrent request since.
			var kept []string
			for _, d := range slices.Backward(done) {
				kept = append(kept, s.reverseKind(writeCtx, d, e.ID)...)
			}
			return EnvironmentView{}, membershipInterrupted(e.ID, kept, failed, err)
		}
	}
	if len(want.sandboxGroups)+len(want.databases)+len(want.keyValues)+len(want.envGroups) > 0 {
		s.RecordAllowedWrite(ctx, "environments.ChangeResources", core.RelCanCreate, e.TenantID, environmentTarget(e), e.Name)
	}
	if !includeMembership {
		return newView(e), nil
	}
	return s.toFullView(writeCtx, e)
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
// reversal returns to where they were.
func (s *Service) changeKind(ctx context.Context, k memberKind, id string, memberIDs []string, add bool) ([]memberChange, string, error) {
	if k.services {
		changed, err := s.changeServices(ctx, id, memberIDs, add)
		return changed, "", err
	}
	mode := removeMembers
	if add {
		mode = addMembers
	}
	_, _, changed, failed, err := s.changeMembers(ctx, k.idx, id, memberIDs, mode)
	return changed, failed, err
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
