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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// newestCommit is the commit a deploy_only deploy builds, its service's newest
// deploy's: resolved, or as a deploy that never ran asked for it (ref, "" for
// the branch).
type newestCommit struct {
	commit store.CommitInfo
	ref    string
	pushed bool // ref is a git push's, which nobody chose
}

// newestCode is what a deploy_only deploy runs: the stored build of target that
// selected selects, or builds when no build is stored.
type newestCode struct {
	target   store.Deploy
	selected *appv1alpha1.ReleaseConfigReference
	builds   *newestCommit
}

// errNewestMoved says that another deploy opened, or a build was stored or
// pruned, between a deploy_only's choice and its release.
var errNewestMoved = fmt.Errorf("%w: another deploy of the service started; retry", core.ErrConflict)

// deployNewestCommit is a deploy_only trigger on a service built from its
// repository. Render documents "deploy_only: Deploy the last successful build
// without rebuilding (minimizes downtime)", and runs the commit of the
// service's newest deploy, also when that one failed, was canceled or is in
// progress (read live 2026-12-29, docs/render-artifacts/save-behind-a-push.md;
// w7/124). A stored build of the commit runs through the path Restart and
// Rollback take, with no build job, checkout or pipeline minute; with none, the
// commit is built as a standard deploy's is. The deploy is recorded as the
// trigger that asked for it and carries the commit it runs. Everything else the
// release runs, the settings and environment included, is what is saved now.
//
// It waits behind a deploy in flight under Render's Wait (and cancels it under
// Override); the deferred worker runs it again as a deploy_only trigger, which
// chooses then.
func (s *Service) deployNewestCommit(ctx context.Context, a *appv1alpha1.App, trigger string) (DeployView, error) {
	// A deploy that applies a paid plan saved on a service its Free plan
	// suspended lifts that hold (core.DeployLiftsFreePlanSuspension, w6/m609),
	// as a standard deploy does: the selected release runs the saved spec.
	// Anything else suspended never reaches here (validateTrigger refused it),
	// and is refused again before any row or write.
	if a.Spec.Suspended && !core.DeployLiftsFreePlanSuspension(a) {
		return DeployView{}, fmt.Errorf("%w: service %q is suspended", core.ErrConflict, core.AppPublicName(a))
	}
	triggeredBy := ""
	if trigger != store.TriggerDeployHook {
		triggeredBy = s.ActingSubject(ctx)
	}
	// The choice is made again under the trigger lock; one that no longer holds
	// there starts over, a deploy that opened meanwhile being the newest now.
	for range 3 {
		// Refused before any row or write when there is nothing to deploy.
		code, err := s.newestDeployCode(ctx, a)
		if err != nil {
			return DeployView{}, err
		}
		waiting := store.Deploy{Trigger: trigger, TriggeredBy: triggeredBy}
		if code.selected != nil {
			waiting.Image = code.selected.Image
		}
		if d, deferred, err := s.deferDeploy(ctx, a, waiting, store.DeferredRequest{DeployMode: "deploy_only"}, alwaysWaits); deferred || err != nil {
			return d, err
		}
		var v DeployView
		if builds := code.builds; builds != nil {
			v, err = s.openTriggered(ctx, a, TriggerParams{CommitID: cmp.Or(builds.commit.Hash, builds.ref), pushed: builds.pushed, newest: builds}, trigger)
		} else {
			v, err = s.openStoredBuild(ctx, a, trigger, triggeredBy)
		}
		if !errors.Is(err, errNewestMoved) {
			return v, err
		}
	}
	return DeployView{}, errNewestMoved
}

// openStoredBuild opens a release of the stored build newestDeployCode selects.
func (s *Service) openStoredBuild(ctx context.Context, a *appv1alpha1.App, trigger, triggeredBy string) (DeployView, error) {
	d, err := s.openSelectedRelease(store.WithDeploySkipsBuild(ctx), a, func(ctx context.Context, a *appv1alpha1.App) (store.Deploy, *appv1alpha1.ReleaseConfigReference, error) {
		code, err := s.newestDeployCode(ctx, a)
		if err == nil && code.builds != nil {
			err = errNewestMoved
		}
		return code.target, code.selected, err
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

// requireStillNewest refuses with errNewestMoved unless a deploy_only of a,
// read under the trigger lock, still builds n.
func (s *Service) requireStillNewest(ctx context.Context, a *appv1alpha1.App, n newestCommit) error {
	code, err := s.newestDeployCode(ctx, a)
	if err == nil && (code.builds == nil || code.builds.commit.Hash != n.commit.Hash || code.builds.ref != n.ref) {
		err = errNewestMoved
	}
	return err
}

// newestDeployCode is what a deploy_only deploy of a runs: the commit of its
// newest deploy, whatever became of that one, on a stored build of it when there
// is one. A newest deploy that recorded no commit, or one of a
// repository the service has left, names nothing to build: then the newest
// build that went live and is still stored is selected. A service that never
// went live is refused as a bad request, as is one with neither.
func (s *Service) newestDeployCode(ctx context.Context, a *appv1alpha1.App) (newestCode, error) {
	appID := appStoreID(a)
	if s.Store == nil || appID == "" {
		return newestCode{}, fmt.Errorf("%w: service %q is not store-managed", core.ErrBadRequest, core.AppPublicName(a))
	}
	wentLive, err := s.Store.ListDeploys(ctx, appID, store.DeployFilter{Statuses: []string{store.DeployLive, store.DeployDeactivated}})
	if err != nil {
		return newestCode{}, err
	}
	none := fmt.Errorf("%w: deployMode \"deploy_only\" deploys a build again, and service %q has none stored: "+
		"use \"build_and_deploy\" (or omit deployMode) to build it", core.ErrBadRequest, core.AppPublicName(a))
	if len(wentLive) == 0 {
		return newestCode{}, none
	}
	rows, err := s.Store.ListDeploys(ctx, appID, store.DeployFilter{}) // the newest first
	if err != nil {
		return newestCode{}, err
	}
	newest, commit, err := s.newestDeploy(ctx, rows)
	if err != nil {
		return newestCode{}, err
	}
	// Its own build, when it made one and then failed, was canceled or still
	// rolls out. A static site's files are kept only once they were live.
	if image := rollout.BuiltImage(a, newest.Generation); image != "" && newest.Generation > 0 && a.Spec.Type != appv1alpha1.TypeStaticSite &&
		!RollbackEligible(a, newest) && otherRuntime(a, newest, nil) == "" {
		return newestCode{target: newest, selected: &appv1alpha1.ReleaseConfigReference{Image: image}}, nil
	}
	if commit != nil {
		if hash := commit.commit.Hash; hash != "" {
			ofCommit := slices.DeleteFunc(slices.Clone(wentLive), func(d store.Deploy) bool { return d.Commit != hash })
			if target, selected, err := s.storedBuild(ctx, a, ofCommit); err != nil || selected != nil {
				return newestCode{target: target, selected: selected}, err
			}
		}
		if inRepository(a, rows, newest, commit.commit.Hash) {
			return newestCode{builds: commit}, nil
		}
	}
	target, selected, err := s.storedBuild(ctx, a, wentLive)
	if err == nil && selected == nil {
		err = none
	}
	return newestCode{target: target, selected: selected}, err
}

// newestDeploy is the newest of rows, a service's deploys with the newest first, that
// says which code it deploys, and that code, nil when it recorded no commit. A
// deploy that never ran because it waited names its commit in what it asked
// for; a Restart, a saved change or a deploy_only that never ran brought no
// code, so the one before it says.
func (s *Service) newestDeploy(ctx context.Context, rows []store.Deploy) (store.Deploy, *newestCommit, error) {
	for i, d := range rows {
		switch {
		case d.ID == store.DeferredDeployID(ctx): // the deploy_only itself
		case d.Commit != "":
			commit := d.CommitInfo()
			commit.Chosen = rollout.CommitPicked(rows[i:])
			return d, &newestCommit{commit: commit}, nil
		case d.Deferred && d.RollbackOf != "":
			target, err := s.Store.GetDeploy(ctx, d.AppID, d.RollbackOf)
			if err != nil || target.Commit == "" {
				return target, nil, err
			}
			commit := target.CommitInfo()
			commit.Chosen = true
			return target, &newestCommit{commit: commit}, nil
		case d.Deferred && !d.Request.ShipsCode:
		case d.Deferred:
			return d, &newestCommit{ref: d.Request.CommitID, pushed: d.Request.Pushed}, nil
		default:
			return d, nil, nil
		}
	}
	return store.Deploy{}, nil, nil
}

// inRepository reports whether a's repository is the one that d, a deploy among
// rows, takes commit from: the one it recorded, or for a deploy that built
// nothing the one a deploy of that commit did. One nobody recorded is a's.
func inRepository(a *appv1alpha1.App, rows []store.Deploy, d store.Deploy, commit string) bool {
	repo := d.Repo
	if i := slices.IndexFunc(rows, func(o store.Deploy) bool { return o.Commit == commit && o.Repo != "" }); repo == "" && commit != "" && i >= 0 {
		repo = rows[i].Repo
	}
	return repo == "" || core.CanonicalRepo(repo) == core.CanonicalRepo(a.Spec.Repo)
}

// storedBuild is the newest of wentLive, deploys that went live, whose artifact
// is still stored (an image kept in the registry, or a static site's retained
// publication), with the release selection that redeploys it; nil when none is.
func (s *Service) storedBuild(ctx context.Context, a *appv1alpha1.App, wentLive []store.Deploy) (store.Deploy, *appv1alpha1.ReleaseConfigReference, error) {
	origins, err := s.buildOrigins(ctx, a, wentLive...)
	if err != nil {
		return store.Deploy{}, nil, err
	}
	for _, d := range wentLive {
		// The build must be one the service can still run now: the rollback
		// verb's restoreRefusal, not its registry arm alone. A build the
		// registry pruned, a Free web service's expired build, or one built
		// for another runtime would fail the pull or run under the wrong
		// runtime.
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
	return store.Deploy{}, nil, nil
}
