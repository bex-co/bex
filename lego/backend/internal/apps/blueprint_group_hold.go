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
	"log"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// An env group is an Admin's while its environment, or that of a service it
// links, is protected. A sync writes the group's variables, the places and the
// links in turn, and links a service it creates only once that exists, so it
// holds the group for those environments first and releases it last (w36/065),
// as it applies an environment's less strict settings last (heldControls). The
// links themselves are made as ever, each with its service's one deploy.

// heldGroups are the env groups that a sync of blueprintID holds, and those it
// releases.
type heldGroups struct {
	blueprintID string // "" for a deploy of a file no Blueprint has
	// environments are the protected environments each group is held for, by
	// name: those a service is in, or enters, whose link or whose place the sync
	// has yet to write.
	environments map[string][]string
	// names and services find the groups to release, those an earlier sync left
	// held included: every one the sync holds, the file names or a service in it
	// links.
	names, services []string
}

func (h heldGroups) hold(group string) core.EnvGroupHold {
	return core.EnvGroupHold{BlueprintID: h.blueprintID, EnvironmentIDs: h.environments[group]}
}

func (s *Service) stackHeldGroups(ctx context.Context, st parsedStack, blueprintID string, assignments map[string]core.EnvironmentAssignment, snap *workspaceSnapshot) (heldGroups, error) {
	held := heldGroups{blueprintID: blueprintID, environments: map[string][]string{}}
	if s.EnvGroups == nil {
		return held, nil
	}
	for _, g := range st.envGroups {
		held.names = append(held.names, g.name)
	}
	if len(st.services) == 0 {
		return held, nil
	}
	listed, err := snap.services(ctx)
	if err != nil {
		return held, err
	}
	for _, svc := range st.services {
		app, assignment := listed[svc.req.Name], assignments[svc.grouping]
		held.names = append(held.names, svc.groupLinks...)
		if app != nil {
			held.services = append(held.services, core.AppPublicID(app))
		}
		placed := assignment.ID != "" || svc.ungrouped
		if len(svc.groupLinks) == 0 && (app == nil || !placed || app.Labels[core.LabelEnvironment] == assignment.ID) {
			continue // nothing to link, and it stays
		}
		to := assignment.ID
		if !placed {
			if to, err = s.storedEnvironment(ctx, app); err != nil {
				return held, err
			}
		}
		if protected, err := core.EnvironmentProtected(ctx, s.environmentProtectionStore(), to); err != nil {
			return held, err
		} else if !protected {
			continue
		}
		pending, err := s.groupsPending(ctx, svc, app, to)
		if err != nil {
			return held, err
		}
		held.names = append(held.names, pending...)
		for _, name := range pending {
			if !slices.Contains(held.environments[name], to) {
				held.environments[name] = append(held.environments[name], to)
			}
		}
	}
	return held, nil
}

// groupsPending are the env groups that svc, the service listed or one the sync
// creates, links in the environment to only once the sync has written it: those
// the file adds and, for a service the sync moves there, those it has.
func (s *Service) groupsPending(ctx context.Context, svc parsedService, listed *appv1alpha1.App, to string) ([]string, error) {
	app, err := s.currentStackService(ctx, listed)
	if err != nil || app == nil {
		return svc.groupLinks, err
	}
	from, err := s.storedEnvironment(ctx, app)
	if err != nil {
		return nil, err
	}
	if from == to {
		return s.groupsToJoin(ctx, app, svc.groupLinks)
	}
	linked, err := s.EnvGroups.LinkedGroupNames(ctx, app)
	return append(linked, svc.groupLinks...), err
}

// endStackHolds ends, the last writes of a sync, what it held: env groups and the
// environment settings left for later. written says that everything else has
// landed, and err, which it answers, is what the sync failed with. stop is where a
// sync ended that leaves some services to the next one: a group held for their
// links stays held, and so do the stricter settings of the environments while one
// of them exists, whose new settings have not landed.
func (s *Service) endStackHolds(ctx context.Context, groups heldGroups, controls []heldControls, stop *freeWorkerStop, written bool, err error) error {
	switch {
	case err != nil:
		s.releaseUnfinishedGroups(ctx, groups)
		return err
	case !written:
		return nil // a panic runs the deferred steps too
	}
	if err := s.releaseStackGroups(ctx, groups, stop == nil); err != nil {
		return err
	}
	if stop != nil && stop.leavesExisting {
		return nil
	}
	return s.applyHeldControls(ctx, controls)
}

// releaseStackGroups releases held at the end of a sync. finished says that
// everything it writes has landed.
func (s *Service) releaseStackGroups(ctx context.Context, held heldGroups, finished bool) error {
	if len(held.names) == 0 && len(held.services) == 0 {
		return nil
	}
	if err := requireDeployAuthority(ctx, s); err != nil {
		return err
	}
	err := s.EnvGroups.ReleaseEnvGroups(ctx, held.blueprintID, held.names, held.services, finished)
	if errors.Is(err, core.ErrSecretsUnavailable) {
		return nil // an install without env groups holds none
	}
	return err
}

// releaseUnfinishedGroups releases, after a sync that failed, the groups whose
// hold a place or a link has taken over. The next sync releases the others.
func (s *Service) releaseUnfinishedGroups(ctx context.Context, held heldGroups) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stackServiceUndoTime)
	defer cancel()
	if err := s.releaseStackGroups(ctx, held, false); err != nil {
		log.Printf("blueprint: env groups stay held until the next sync: %v", err)
	}
}
