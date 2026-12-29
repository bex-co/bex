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

package rollout

import (
	"cmp"
	"context"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// savedChange is what a deploy of the change from before to a's spec has to do
// on a service built from its own repository. held is whether it also releases
// a save held for the next deploy, which it builds.
func savedChange(trigger string, held bool, before appv1alpha1.AppSpec, a *appv1alpha1.App) store.SavedChange {
	switch {
	case trigger == store.TriggerSettingsChange && a.Spec.StartCommand != before.StartCommand &&
		appv1alpha1.EffectiveBuilder(a.Spec) == appv1alpha1.BuilderNative && !appv1alpha1.SpecChangesBuildSettings(before, a.Spec):
		return store.SavedChangeStarts
	case held || appv1alpha1.SpecBuilds(before, a.Spec):
		return store.SavedChangeBuilds
	}
	return store.SavedChangeReruns
}

// chooseBuild decides which build a saved change that rolls a release runs, on
// a service built from its own repository (w34-routine/642). held is whether
// the write also releases a save held for the next deploy.
//
// A Settings save that changes a native service's start command and no build
// setting reruns the live build with it (rerunnableBuild), as an environment
// "Save and deploy" does (SelectServedBuild): on Render, "updating a service's
// start command in the Render Dashboard can trigger a new deploy for the
// service without rebuilding it" (render.com/docs/rollbacks).
//
// Any other change that has to build builds the commit savedCommit names, which
// the deploy row then records. One that builds nothing reruns the build in
// force, or the live one when that build never went live (rerunLiveBuild).
//
// A change that waited for the deploy ahead (Snapshot.runs) is decided the same
// way when it runs, from the history as that deploy left it.
func (t *Tracker) chooseBuild(ctx context.Context, trigger string, held bool, before *Snapshot, a *appv1alpha1.App) error {
	if t == nil || !before.rolls || !buildsOwnRepo(a) || rerunsArtifact(*before, a) {
		return nil
	}
	from := before.spec
	if before.raced && before.selected != nil && overrides(a) {
		// The stamp is there for the race with a release that this one ends:
		// it asks for no build.
		from.RestartedAt = a.Spec.RestartedAt
	}
	change := savedChange(trigger, false, from, a) // Stamp restamps a held save's release, which builds it
	if before.runs != nil {
		change = before.runs.SavedChange
	}
	if change == store.SavedChangeReruns {
		return t.rerunLiveBuild(ctx, before, a)
	}
	before.builds = true
	lister, appID := t.history(a)
	if lister == nil {
		return nil
	}
	rows, err := lister.ListDeploys(ctx, appID, store.DeployFilter{})
	if err != nil {
		return err
	}
	if overrides(a) { // this release cancels a rollback that still waits, and takes over one in progress
		rows = slices.DeleteFunc(rows, func(d store.Deploy) bool {
			return d.RollbackOf != "" && store.IsOpenDeployStatus(d.Status) && !inProgress(d)
		})
	}
	if change == store.SavedChangeStarts {
		image := rerunnableBuild(rows, a, held)
		if overrides(a) && before.selected != nil {
			if d := rollingRelease(rows, a, before.selected); d != nil && runsUnderRuntime(rows, before.selected.Image, a, held) {
				image, before.ran = before.selected.Image, d
			}
		}
		if image != "" {
			before.builds = false
			SelectReleaseImage(a, image)
			return nil
		}
	}
	if held && a.Spec.BuildCommit == "" {
		// The held save may have moved the service to another repository or
		// branch: this builds its head, a commit no deploy has named.
		before.commit = &store.CommitInfo{}
		return nil
	}
	if before.commit = savedCommit(rows, a); before.commit != nil && before.commit.Hash != "" {
		a.Spec.BuildCommit = before.commit.Hash
	}
	return nil
}

// rerunLiveBuild makes a release that builds nothing run the live deploy's
// build when the release in force before it selected another one and ended
// without going live: a rollback that was canceled or failed (w34-routine/647).
// The operator reruns the App's artifact for a release that selects no image,
// and that is the last image a release selected, however its deploy ended. A
// selection that serves is left to it, and so is one that still rolls out when
// the change did not wait for it (waitsForOutcome), which runs the live build
// too. Under Override this release ends the one that rolls out: it selects the
// build of a rollback or a deploy_only it takes over, which the operator may not
// have adopted yet, and the live build otherwise (rollingRelease).
//
// A standard deploy in force selected nothing, and its build is the artifact
// the operator has, or the commit spec.buildCommit pins: when it was canceled,
// the release runs the live build instead (keepLiveBuild).
func (t *Tracker) rerunLiveBuild(ctx context.Context, before *Snapshot, a *appv1alpha1.App) error {
	if before.selected == nil {
		return t.keepLiveBuild(ctx, before, a)
	}
	lister, appID := t.history(a)
	if lister == nil {
		return nil
	}
	ran, rolling, err := t.selectedRelease(ctx, lister, appID, a, before.selected)
	takesOver := rolling && overrides(a) && before.selected.Image != ""
	if err != nil || ran == nil || (ran.Generation == before.selected.Generation && !takesOver) {
		return err
	}
	image := ran.ResolvedImage
	if takesOver {
		image = before.selected.Image
	}
	SelectReleaseImage(a, image)
	before.ran = ran
	return nil
}

// rerunnableBuild is the live build of a, for a release that changes only how
// it starts, or "" when that release must build. It builds behind a deploy of
// something else in flight, which the older build would be put back over
// (w4/667), and after one that failed: the start command may be the one its
// code needs. A canceled deploy ran nothing, so it does not count (w6/m1170).
// It builds too when the live build was made for another runtime, which cannot
// run the saved command, or for one the history does not name while a held
// save may have changed it.
func rerunnableBuild(rows []store.Deploy, a *appv1alpha1.App, held bool) string {
	i := slices.IndexFunc(rows, func(d store.Deploy) bool { return d.Status == store.DeployLive })
	if i < 0 || rows[i].ResolvedImage == "" {
		return ""
	}
	image := rows[i].ResolvedImage
	for _, d := range rows[:i] {
		reruns := d.Generation <= 0 || d.Trigger == store.TriggerRestart || d.Image == image || d.Status == store.DeployCanceled
		if !reruns && (d.RollbackOf == "" || store.IsOpenDeployStatus(d.Status)) {
			return ""
		}
	}
	if !runsUnderRuntime(rows, image, a, held) {
		return ""
	}
	return image
}

// runsUnderRuntime reports whether image, a build in rows, was made for a's
// runtime. One whose runtime rows do not name is taken to be, unless a held
// save may have changed it.
func runsUnderRuntime(rows []store.Deploy, image string, a *appv1alpha1.App, held bool) bool {
	runtime := builtRuntime(rows, image)
	return (runtime == "" && !held) || runtime == core.EffectiveRuntime(a.Spec, a.Spec.Type)
}

// builtRuntime is the runtime image was built for, as the deploy that built it
// recorded it, or "" when none in rows did. A rollback records none and can
// run its target's build under an image of its own (w35/m1080), so its
// target is asked.
func builtRuntime(rows []store.Deploy, image string) string {
	for _, d := range rows {
		if d.ResolvedImage != image {
			continue
		}
		if d.Runtime != "" {
			return d.Runtime
		}
		if i := deployIndex(rows, d.RollbackOf); i >= 0 && rows[i].ResolvedImage != image {
			return builtRuntime(rows[i:], rows[i].ResolvedImage)
		}
	}
	return ""
}

func deployIndex(rows []store.Deploy, id string) int {
	return slices.IndexFunc(rows, func(d store.Deploy) bool { return id != "" && d.ID == id })
}

// savedCommit is the commit a build of a's saved settings checks out: the one
// of the last standard deploy, which spec.buildCommit pins, so a setting
// corrected after a failed deploy builds that deploy's code. A rollback since
// then that stands (rollbackStands) replaces it with its target's. It leaves
// the pin on the commit it was meant to undo, and the service runs the target's
// until the next standard deploy. The zero CommitInfo is a commit no deploy named, and
// nil a history that does not say: both leave the pin alone.
func savedCommit(rows []store.Deploy, a *appv1alpha1.App) *store.CommitInfo {
	pin, repo := a.Spec.BuildCommit, a.Spec.Repo
	if i := slices.IndexFunc(rows, func(d store.Deploy) bool { return pin != "" && d.Commit == pin && d.Repo != "" }); i >= 0 {
		repo = rows[i].Repo // what the repository was called then
	}
	var canceled *store.CommitInfo
	for _, d := range rows { // the newest first
		commit := d.CommitInfo()
		switch {
		case d.RollbackOf != "":
			commit = rollbackCommit(rows, d, repo)
			if commit.Hash != "" && rollbackStands(rows, d, commit.Hash) {
				return &commit
			}
		case d.Generation <= 0, carriesCode(d, pin):
		case d.Status == store.DeployCanceled:
			// It pinned its commit and never ran it, so a rollback before it
			// still stands.
			if canceled == nil && commit.Hash == pin {
				canceled = &commit
			}
		default:
			return cmp.Or(canceled, &commit)
		}
	}
	return canceled
}

// rollbackStands reports whether rollback d, to commit, neither failed nor was
// canceled. One canceled by a deploy that shipped commit in its place, as a save
// under Override does, stands as long as that deploy does (w7/127).
func rollbackStands(rows []store.Deploy, d store.Deploy, commit string) bool {
	for d.Status == store.DeployCanceled {
		i := deployIndex(rows, store.SupersedingDeployID(d.CancelReason))
		if i < 0 || rows[i].Commit != commit {
			return false
		}
		d, rows = rows[i], rows[:i] // the newest first, so this ends
	}
	return !store.DeployFailureStatus(d.Status)
}

// carriesCode reports that d ran the code of the deploy before it: a Restart,
// a rerun of a stored build (which records its image), or a saved change. One
// of the last two that names the pinned commit brought it instead: "Save,
// rebuild, and deploy" does, and so does a deploy_only of a push it canceled,
// over a rollback that still serves (w7/130).
func carriesCode(d store.Deploy, pin string) bool {
	return d.Trigger == store.TriggerRestart || (d.Commit != pin && (d.Image != "" || isSavedChange(d)))
}

// rollbackCommit is the commit rollback d of a service built from repo runs. A
// rollback still waiting names only its target. The zero CommitInfo when it is
// not known to be a commit of repo: the target ran before the service moved
// there, or ran a build source's build.
func rollbackCommit(rows []store.Deploy, d store.Deploy, repo string) store.CommitInfo {
	if i := deployIndex(rows, d.RollbackOf); d.Commit == "" && i >= 0 {
		d = rows[i]
	}
	if d.BuildID != "" || slices.ContainsFunc(rows, func(o store.Deploy) bool {
		return o.Commit == d.Commit && o.Repo != "" && o.Repo != repo
	}) {
		return store.CommitInfo{}
	}
	return d.CommitInfo()
}
