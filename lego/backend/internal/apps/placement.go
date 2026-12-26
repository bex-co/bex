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
	"cmp"
	"context"
	"log"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// PlacementReader reads service membership after callers authorize the CRs.
type PlacementReader interface {
	GetAppPlacements(context.Context, []string) (map[string]store.AppPlacement, error)
}

// readViews keeps runtime status on the CR while reading membership from the
// committed source. A list uses one bounded lookup before transport filtering.
func (s *Service) readViews(ctx context.Context, objects []appv1alpha1.App) ([]AppView, error) {
	var placements map[string]store.AppPlacement
	if s.Placements != nil {
		var ids []string
		for i := range objects {
			if objects[i].DeletionTimestamp.IsZero() {
				if id := managedAppID(&objects[i]); id != "" {
					ids = append(ids, id)
				}
			}
		}
		if len(ids) > 0 {
			var err error
			placements, err = s.Placements.GetAppPlacements(ctx, ids)
			if err != nil {
				return nil, err
			}
		}
	}
	views := make([]AppView, 0, len(objects))
	// Cron run history (Runs, LastSuccessfulRunAt) is service activity: probe
	// only when a view actually carries it.
	canViewActivity := s.activityViewer(ctx)
	for i := range objects {
		a := &objects[i]
		// Deleting CRs and deleted source rows must not reappear while their
		// finalizers/projector are catching up. Quota reports terminating CRs.
		if !a.DeletionTimestamp.IsZero() {
			continue
		}
		id := managedAppID(a)
		fromStore := s.Placements != nil && id != ""
		var placement store.AppPlacement
		if fromStore {
			var exists bool
			placement, exists = placements[id]
			if !exists {
				continue
			}
			if placement.TenantID != a.Labels[core.LabelTenant] {
				return nil, core.ErrForbidden
			}
		}
		v := s.view(a)
		if (len(v.Runs) > 0 || v.LastSuccessfulRunAt != "") && !canViewActivity(v.OwnerID) {
			v.Runs = nil
			v.LastSuccessfulRunAt = ""
		}
		if fromStore {
			// Empty committed IDs clear old labels after removal/deletion.
			v.ProjectID, v.EnvironmentID = placement.ProjectID, ids.EnvironmentPublicID(placement.EnvironmentID)
		}
		views = append(views, v)
	}
	return views, s.markWaitingChanges(ctx, views)
}

// markWaitingChanges reads the saved changes of a service as applying while a
// deploy that carries them waits for the one in progress: a setting or an
// environment save behind a rollback, say (w34-routine/649). The operator sees
// that deploy only once it runs, and calls them undeployed until then, which
// asks for a deploy that is already queued. Behind an image override nothing
// saved waits.
func (s *Service) markWaitingChanges(ctx context.Context, views []AppView) error {
	reader, ok := s.Store.(interface {
		SavedChangesWaiting(context.Context, []string) ([]string, error)
	})
	var undeployed []string
	for _, v := range views {
		if v.UndeployedChanges && !v.UndeployedChangesApplying && !v.Suspended && v.UndeployedChangesReason != appv1alpha1.UndeployedReasonImageOverride {
			undeployed = append(undeployed, v.ID)
		}
	}
	if !ok || len(undeployed) == 0 {
		return nil
	}
	waiting, err := reader.SavedChangesWaiting(ctx, undeployed)
	if err != nil {
		return err
	}
	for i := range views {
		if slices.Contains(waiting, views[i].ID) {
			views[i].UndeployedChangesApplying = true
		}
	}
	return nil
}

// runningImages names the image each service of one answer runs, by service id,
// where its App does not tell (rollout.ServingImage). Reads and writes answer
// through it, on every surface. A failed read is logged, since a write it
// answers has landed.
func (s *Service) runningImages(ctx context.Context, apps []AppView) map[string]string {
	var unsettled []*appv1alpha1.App
	for _, a := range apps {
		if a.unsettled != nil {
			unsettled = append(unsettled, a.unsettled)
		}
	}
	images, err := s.rollouts().RunningImages(ctx, unsettled)
	if err != nil {
		log.Printf("apps: read what %d services run: %v", len(unsettled), err)
	}
	return images
}

// activityViewer reports whether the caller may read a workspace's service
// activity (RelCanViewActivity), which Billing lacks (w9/m621, w33/m1049). It
// asks once per workspace; "" is the caller's own.
func (s *Service) activityViewer(ctx context.Context) func(workspace string) bool {
	asked := map[string]bool{}
	return func(workspace string) bool {
		workspace = cmp.Or(workspace, s.WorkspaceOrDefault(ctx))
		allowed, ok := asked[workspace]
		if !ok {
			allowed = s.CanDecisionOn(ctx, core.RelCanViewActivity, core.WorkspaceObject(workspace)).Allowed()
			asked[workspace] = allowed
		}
		return allowed
	}
}

// lastDeployedAt reads when a deploy of each service last went live, in one
// query. A service none of whose deploys did is absent, and so is one whose
// activity, its deploy history included, the caller may not read.
func (s *Service) lastDeployedAt(ctx context.Context, apps []AppView) (map[string]time.Time, error) {
	reader, ok := s.Store.(interface {
		LastDeployedAt(context.Context, []string) (map[string]time.Time, error)
	})
	if !ok {
		return nil, nil
	}
	canViewActivity := s.activityViewer(ctx)
	var appIDs []string
	for _, a := range apps {
		if canViewActivity(a.OwnerID) {
			appIDs = append(appIDs, a.ID)
		}
	}
	return reader.LastDeployedAt(ctx, appIDs)
}
