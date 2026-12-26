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

package deploys

import (
	"context"
	"errors"
	"fmt"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// deployStoredBuild is a deploy_only trigger on a service built from its
// repository. Render's create-deploy contract: "deploy_only: Deploy the last
// successful build without rebuilding (minimizes downtime)" (w4/m991). It opens
// a release that selects that build's stored artifact, through the path
// Restart and Rollback take, so no build job, checkout or pipeline minute is
// spent; it is recorded as the trigger that asked for it (api, manual or
// deploy_hook) and carries the build's own commit. Everything else the release
// runs, the settings and environment included, is what is saved now.
//
// Like a Rollback it selects its own release, so it waits behind a deploy in
// flight under Render's Wait (and cancels it under Override); the deferred
// worker runs it again as a deploy_only trigger, which selects the build then.
func (s *Service) deployStoredBuild(ctx context.Context, a *appv1alpha1.App, trigger string) (DeployView, error) {
	// A deploy that applies a paid plan saved on a service its Free plan
	// suspended lifts that hold (core.DeployLiftsFreePlanSuspension, w6/m609),
	// as a standard deploy does: the selected release runs the saved spec.
	// Anything else suspended never reaches here (validateTrigger refused it),
	// and is refused again before any row or write.
	if a.Spec.Suspended && !core.DeployLiftsFreePlanSuspension(a) {
		return DeployView{}, fmt.Errorf("%w: service %q is suspended", core.ErrConflict, core.AppPublicName(a))
	}
	// Refused before any row or write when there is nothing to deploy.
	_, selected, err := s.storedBuild(ctx, a)
	if err != nil {
		return DeployView{}, err
	}
	triggeredBy := ""
	if trigger != store.TriggerDeployHook {
		triggeredBy = s.ActingSubject(ctx)
	}
	ctx = store.WithDeploySkipsBuild(ctx)
	if d, deferred, err := s.deferDeploy(ctx, a, store.Deploy{Trigger: trigger, Image: selected.Image, TriggeredBy: triggeredBy},
		store.DeferredRequest{DeployMode: "deploy_only"}, alwaysWaits); deferred || err != nil {
		return d, err
	}
	d, err := s.openSelectedRelease(ctx, a, func(ctx context.Context, a *appv1alpha1.App) (store.Deploy, *appv1alpha1.ReleaseConfigReference, error) {
		return s.storedBuild(ctx, a)
	}, selectedOpening{
		rowTrigger:         trigger,
		triggeredBy:        triggeredBy,
		liftSuspension:     true,
		applySavedSettings: a.Spec.Type != appv1alpha1.TypeStaticSite,
	})
	if err != nil {
		return DeployView{}, err
	}
	return view(a, d), nil
}

// storedBuild is the build a deploy_only deploy of a runs: the newest deploy
// that went live whose artifact is still stored (an image kept in the
// registry, or a static site's retained publication), with the release
// selection that redeploys it. A service with none is refused as a bad
// request: nothing has been built to deploy.
func (s *Service) storedBuild(ctx context.Context, a *appv1alpha1.App) (store.Deploy, *appv1alpha1.ReleaseConfigReference, error) {
	appID := appStoreID(a)
	if s.Store == nil || appID == "" {
		return store.Deploy{}, nil, fmt.Errorf("%w: service %q is not store-managed", core.ErrBadRequest, core.AppPublicName(a))
	}
	wentLive, err := s.Store.ListDeploys(ctx, appID, store.DeployFilter{Statuses: []string{store.DeployLive, store.DeployDeactivated}})
	if err != nil {
		return store.Deploy{}, nil, err
	}
	origins, err := s.buildOrigins(ctx, a, wentLive...)
	if err != nil {
		return store.Deploy{}, nil, err
	}
	for _, d := range wentLive {
		// The build must be one the service can still run now: the rollback
		// verb's restoreRefusal, not its registry arm alone — a build the
		// registry pruned, a Free web service's expired build, or one built
		// for another runtime would fail the pull or run under the wrong
		// runtime, so the next newest stored build is deployed instead.
		if !RollbackEligible(a, d) || restoreRefusal(a, d, origins, s.Now()) != nil {
			continue
		}
		if a.Spec.Type == appv1alpha1.TypeStaticSite {
			selected, err := s.staticReleaseSelection(ctx, a, d)
			if errors.Is(err, core.ErrConflict) {
				continue // no retained publication: an older one may have it
			}
			return d, selected, err
		}
		return d, &appv1alpha1.ReleaseConfigReference{Image: rollbackImage(d)}, nil
	}
	return store.Deploy{}, nil, fmt.Errorf("%w: deployMode \"deploy_only\" deploys the last successful build, and service %q has none stored: "+
		"use \"build_and_deploy\" (or omit deployMode) to build it", core.ErrBadRequest, core.AppPublicName(a))
}
