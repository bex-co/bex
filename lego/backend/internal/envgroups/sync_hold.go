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

package envgroups

import (
	"context"
	"errors"
	"log"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A Blueprint sync writes a group's variables, its place, those of the services
// that link it and the links one after the other, and a service it creates can be
// linked only once it exists. A group's contents take the protection of its
// environment and of the services it links, so the sync holds the group for each
// protected environment it places or links it in (store.EnvGroup.SyncHolds) from
// before the first of these writes until everything it writes has landed
// (w36/065). A sync that fails or stops before that leaves the group held where
// nothing it wrote takes over, and the Blueprint's next sync releases it.

func addHolds(holds []store.EnvGroupSyncHold, hold core.EnvGroupHold) []store.EnvGroupSyncHold {
	for _, environmentID := range hold.EnvironmentIDs {
		h := store.EnvGroupSyncHold{BlueprintID: hold.BlueprintID, EnvironmentID: environmentID}
		if !slices.Contains(holds, h) {
			holds = append(holds, h)
		}
	}
	return holds
}

// HoldEnvGroup holds the named group, whose variables the sync does not write,
// if they are an Admin's now: what makes them so may be moved before the link
// that will is made. Any other group is left as it is.
func (s *Service) HoldEnvGroup(ctx context.Context, name string, hold core.EnvGroupHold) error {
	if err := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate); err != nil {
		return err
	}
	g, found, err := s.findGroupByName(ctx, name)
	if err != nil || !found {
		return err
	}
	return s.holdProtected(ctx, g, hold)
}

// holdProtected is holdGroup for a group whose variables stay as they are: it
// holds g only if they are an Admin's now.
func (s *Service) holdProtected(ctx context.Context, g store.EnvGroup, hold core.EnvGroupHold) error {
	if len(hold.EnvironmentIDs) == 0 {
		return nil
	}
	protected, err := s.valuesProtected(ctx, g)
	if err != nil || !protected {
		return err
	}
	_, err = s.holdGroup(ctx, g, hold)
	return err
}

// holdGroup holds g. unhold takes back what it added.
func (s *Service) holdGroup(ctx context.Context, g store.EnvGroup, hold core.EnvGroupHold) (unhold func(), err error) {
	var added []store.EnvGroupSyncHold
	if len(hold.EnvironmentIDs) > 0 {
		_, err = s.mutateGroup(ctx, g.ID, func(cur *store.EnvGroup) error {
			had := len(cur.SyncHolds)
			cur.SyncHolds = addHolds(cur.SyncHolds, hold)
			if added = cur.SyncHolds[had:]; len(added) == 0 {
				return errMetaUnchanged
			}
			return nil
		})
	}
	if err != nil {
		return nil, err
	}
	return func() {
		if len(added) == 0 {
			return
		}
		ctx, cancel := groupCleanupContext(ctx)
		defer cancel()
		_, err := s.mutateGroup(ctx, g.ID, func(cur *store.EnvGroup) error {
			cur.SyncHolds = slices.DeleteFunc(cur.SyncHolds, func(h store.EnvGroupSyncHold) bool { return slices.Contains(added, h) })
			return nil
		})
		if err != nil {
			log.Printf("envgroups: group %s is still held for a sync whose variables were refused, until the next one releases it: %v", g.ID, err)
		}
	}, nil
}

// ReleaseEnvGroups ends, at the end of a sync of blueprintID, what its syncs
// hold of each group in names and of each that links one of services. A hold
// ends once the group is in that environment itself or links a service there,
// which protects it from now on. One that neither has taken over stays after a
// sync that did not finish (finished). After one that did, whose file still
// names the group but links it there no more, an Admin's sync ends it, as only an
// Admin may unlink a service there, and any other leaves it.
func (s *Service) ReleaseEnvGroups(ctx context.Context, blueprintID string, names, services []string, finished bool) error {
	if err := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate); err != nil {
		return err
	}
	groups, err := s.workspaceGroups(ctx)
	if err != nil {
		return err
	}
	for _, g := range groups {
		linked := func(service string) bool { return slices.Contains(g.ServiceLinks, service) }
		if len(g.SyncHolds) == 0 || !slices.Contains(names, g.Name) && !slices.ContainsFunc(services, linked) {
			continue
		}
		if err := s.releaseGroup(ctx, g.ID, blueprintID, finished); err != nil && !errors.Is(err, core.ErrNotFound) {
			return err
		}
	}
	return nil
}

func (s *Service) releaseGroup(ctx context.Context, gid, blueprintID string, finished bool) error {
	_, err := s.mutateGroup(ctx, gid, func(cur *store.EnvGroup) error {
		var kept []store.EnvGroupSyncHold
		for _, h := range cur.SyncHolds {
			over := false
			if h.BlueprintID == blueprintID {
				var err error
				if over, err = s.holdOver(ctx, *cur, h.EnvironmentID, finished); err != nil {
					return err
				}
			}
			if !over {
				kept = append(kept, h)
			}
		}
		if len(kept) == len(cur.SyncHolds) {
			return errMetaUnchanged
		}
		cur.SyncHolds = kept
		return nil
	})
	return err
}

// holdOver reports whether what holds g for environmentID may end
// (ReleaseEnvGroups).
func (s *Service) holdOver(ctx context.Context, g store.EnvGroup, environmentID string, finished bool) (bool, error) {
	if g.EnvironmentID == environmentID {
		return true, nil
	}
	if protected, err := core.EnvironmentProtected(ctx, s.Protection, environmentID); err != nil || !protected {
		return err == nil, err
	}
	linked, err := s.anyLinkedEnvironment(ctx, g, func(in string) (bool, error) { return in == environmentID, nil })
	if err != nil || linked || !finished || core.BlueprintSync(ctx) {
		return linked, err
	}
	err = s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(g.TenantID))
	if errors.Is(err, core.ErrForbidden) {
		return false, nil
	}
	return err == nil, err
}
