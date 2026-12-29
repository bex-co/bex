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
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// What bex says a service runs is what its live deploy runs (w34-routine/648).
// An image deploy or a rollback writes its selection on the App when it is
// requested, and that selection stays there when the deploy is canceled or
// fails, so it does not say what runs.

// ServingImage is the image prebuilt-image service a runs when that is not the
// one it saved, and "" when it is, or when nothing has served yet. The App
// tells while the release that serves is the one spec.releaseConfig selects
// for, or the newest one requested with nothing saved since. ok is false
// otherwise: only the deploy history tells (Tracker.RunningImages).
func ServingImage(a *appv1alpha1.App) (image string, ok bool) {
	served, serves := appv1alpha1.RevisionGeneration(a.Status.ActiveRevision)
	if !runsPrebuiltImage(a) || !serves {
		return "", true
	}
	if ref := a.Spec.ReleaseConfig; ref != nil && ref.Generation == served {
		if selectsSavedImage(a, ref) {
			return "", true
		}
		return ref.Image, true
	}
	stamped, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
	return "", stamped == served && !holdsSave(a, nil)
}

// selectsSavedImage reports whether ref, the selection of the release a
// serves, runs the saved image: by name, however spelled (w34-routine/382), or
// at a digest the operator resolved from it (w34-routine/074).
func selectsSavedImage(a *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference) bool {
	if !namesAnother(ref.Image, a) {
		return true
	}
	if v := a.Status.VerifiedImage; v != nil && v.Image == ref.Image && store.SameImageRef(v.Source, a.Spec.Image) {
		return true
	}
	for _, network := range []*appv1alpha1.ImageNetworkStatus{a.Status.ServingNetwork, a.Status.ImageNetwork} {
		if network != nil && network.Image == ref.Image && store.SameImageRef(network.Source, a.Spec.Image) {
			return true
		}
	}
	// The operator compared a Restart or rollback with the saved image
	// (servesSavedImage), also where its status predates the source above.
	return ref.SourceGeneration > 0 && !a.Status.UndeployedChanges
}

// namesAnother reports whether image names another image than the one a saved.
// A build bex made, from before a moved to a prebuilt image, is none to name.
func namesAnother(image string, a *appv1alpha1.App) bool {
	return image != "" && !store.PlatformImage(image) && !store.SameImageRef(image, a.Spec.Image)
}

// liveDeployReader reads the live deploy of many services at once.
type liveDeployReader interface {
	LatestDeploysByApp(ctx context.Context, appIDs []string, statuses ...string) (map[string]store.Deploy, error)
}

var _ liveDeployReader = (*store.PGStore)(nil)

// RunningImages is ServingImage for services whose App does not tell, by
// service id, from the live deploy of each. A service that runs its saved
// image, or has no deploy history, is absent.
func (t *Tracker) RunningImages(ctx context.Context, apps []*appv1alpha1.App) (map[string]string, error) {
	if t == nil || len(apps) == 0 {
		return nil, nil
	}
	reader, ok := t.Store.(liveDeployReader)
	if !ok {
		return nil, nil
	}
	ids := make([]string, 0, len(apps))
	for _, a := range apps {
		ids = append(ids, store.ManagedAppID(a.Labels))
	}
	live, err := reader.LatestDeploysByApp(ctx, ids, store.DeployLive)
	if err != nil {
		return nil, err
	}
	images := map[string]string{}
	for i, a := range apps {
		image, err := t.deployedImage(ctx, a, live[ids[i]])
		if err != nil {
			return nil, err
		}
		if image != "" {
			images[ids[i]] = image
		}
	}
	return images, nil
}

// deployedImage is the image d, a deploy of prebuilt-image service a, runs
// when that is not the one a saved, else "". It is named as the release that
// runs it selects it: an image deploy's as it was sent, and a rollback's at the
// digest it pulls. A Restart or a saved change names only the digest it kept,
// which is the image the deploy that brought it in named, as the operator's
// record of the release keeps it (ReleaseRecordSpec.ImageSource). That one can
// be a saved change's, which took the place of an image deploy (w7/m1097).
func (t *Tracker) deployedImage(ctx context.Context, a *appv1alpha1.App, d store.Deploy) (string, error) {
	image := d.Image
	if !namesAnother(image, a) {
		return "", nil
	}
	if d.RollbackOf != "" {
		if image = store.PinDigest(image, d.PulledDigest()); !namesAnother(image, a) {
			return "", nil
		}
	}
	_, digest, _ := strings.Cut(d.Image, "@")
	lister, appID := t.history(a)
	if digest == "" || !keepsImage(d) || lister == nil {
		return image, nil
	}
	served, err := lister.ListDeploys(ctx, appID, store.DeployFilter{Statuses: []string{store.DeployLive, store.DeployDeactivated}})
	if err != nil {
		return "", err
	}
	// The newest first.
	brings := func(o store.Deploy) bool { return !keepsImage(o) || !strings.Contains(o.Image, "@") }
	if i := slices.IndexFunc(served, func(o store.Deploy) bool { return brings(o) && o.PulledDigest() == digest }); i >= 0 && !namesAnother(served[i].Image, a) {
		return "", nil
	}
	return image, nil
}

// keepsImage reports that d ran the image already running, which its row then
// names by digest.
func keepsImage(d store.Deploy) bool {
	return d.Trigger == store.TriggerRestart || d.Trigger == store.TriggerSettingsChange || d.Trigger == store.TriggerConfigChange
}

// replacedDeploy is the deploy a standard deploy of a, such as a Blueprint
// sync's, takes the place of, nil when there is none to know: the live one, or
// the one in progress (rolling), which finishes first under Render's Wait.
// Under Override the new deploy ends that one, and the live one still runs.
func (t *Tracker) replacedDeploy(ctx context.Context, a *appv1alpha1.App) (d *store.Deploy, rolling bool, err error) {
	lister, appID := t.history(a)
	if lister == nil {
		return nil, false, nil
	}
	if !overrides(a) {
		open, err := lister.ListDeploys(ctx, appID, store.DeployFilter{Statuses: store.OpenDeployStatuses()})
		if err != nil {
			return nil, false, err
		}
		if i := slices.IndexFunc(open, inProgress); i >= 0 {
			return &open[i], true, nil
		}
	}
	d, err = t.ServedRelease(ctx, a)
	return d, false, err
}

// ReplacedImage is the image a standard deploy of prebuilt-image service a
// takes out of service when that is not the one a saved, or is an earlier pull
// of it that a rollback brought back, else "". rolling says that the deploy in
// progress is still putting it live.
func (t *Tracker) ReplacedImage(ctx context.Context, a *appv1alpha1.App) (image string, rolling bool, err error) {
	if !runsPrebuiltImage(a) {
		return "", false, nil
	}
	d, rolling, err := t.replacedDeploy(ctx, a)
	if err != nil {
		return "", false, err
	}
	served, known := ServingImage(a)
	if d == nil {
		return served, false, nil
	}
	if image = served; rolling || !known {
		if image, err = t.deployedImage(ctx, a, *d); err != nil {
			return "", false, err
		}
	}
	if image == "" {
		image, err = t.earlierPull(ctx, a, *d)
	}
	return image, rolling && image != "", err
}

// earlierPull is the image d, a deploy that runs the image a saved, runs when
// a rollback brought back another pull of it than the last standard deploy
// made, else "". The next one pulls the tag again, so it does not stay.
func (t *Tracker) earlierPull(ctx context.Context, a *appv1alpha1.App, d store.Deploy) (string, error) {
	digest := ranDigest(d)
	lister, appID := t.history(a)
	if lister == nil || digest == "" || store.PlatformImage(d.Image) || (d.RollbackOf == "" && !keepsImage(d)) {
		return "", nil
	}
	rows, err := lister.ListDeploys(ctx, appID, store.DeployFilter{}) // the newest first
	from := slices.IndexFunc(rows, func(o store.Deploy) bool { return o.ID == d.ID })
	if err != nil || from < 0 {
		return "", err
	}
	pulled := func(o store.Deploy) bool { return store.SameImageRef(o.Image, a.Spec.Image) }
	if picked, last := pickedOver(rows[from:], ranDigest, keepsImage, pulled); !picked || last == "" || last == digest {
		return "", nil
	}
	return store.PinDigest(d.Image, digest), nil
}

// pickedOver reports whether someone picked what the first of rows, a history
// with the newest first, runs, by rolling back to it or by naming its commit,
// and answers what the last standard deploy that went live ran, "" for none.
// ran names what a deploy ran. One that reruns the code of a deploy before it
// counts as that one, which can have failed: a setting corrected since then
// built its commit. With no such deploy it brought the code itself: a saved
// change ships the push whose place it took (w7/m1097).
func pickedOver(rows []store.Deploy, ran func(store.Deploy) string, reruns, standard func(store.Deploy) bool) (picked bool, last string) {
	pickedRow := func(i int) bool {
		if from := slices.IndexFunc(rows[i:], func(d store.Deploy) bool { return !reruns(d) && ran(d) == ran(rows[i]) }); from >= 0 {
			i += from
		}
		return isPicked(rows[i])
	}
	if !pickedRow(0) {
		return false, ""
	}
	for i, d := range rows {
		if (d.Status == store.DeployLive || d.Status == store.DeployDeactivated) && standard(d) && !pickedRow(i) && (!reruns(d) || ran(d) != "") {
			return true, ran(d)
		}
	}
	return true, ""
}

// CommitPicked reports whether someone picked the commit that the first of
// rows, a history with the newest first, ran.
func CommitPicked(rows []store.Deploy) bool {
	picked, _ := pickedOver(rows, func(d store.Deploy) string { return d.Commit }, rerunsCode, func(store.Deploy) bool { return false })
	return picked
}

func isPicked(d store.Deploy) bool { return d.RollbackOf != "" || d.CommitChosen }

// ranDigest is the digest d pulled, or the one its image names while it has
// yet to pull it.
func ranDigest(d store.Deploy) string {
	_, named, _ := strings.Cut(d.Image, "@")
	return cmp.Or(d.PulledDigest(), named)
}

// ReplacedBuild names the two builds a standard deploy of a, a service linked
// to a build source, moves it between: the one it takes out of service, still
// rolling out or live, and the one the link names, as the deploy's row will.
// Both are "" when the deploy leaves a on its build, and when either build is
// unknown.
func (t *Tracker) ReplacedBuild(ctx context.Context, a *appv1alpha1.App) (replaced, linked string, rolling bool, err error) {
	if !runsLinkedBuild(a) {
		return "", "", false, nil
	}
	d, rolling, err := t.replacedDeploy(ctx, a)
	if err != nil || d == nil {
		return "", "", false, err
	}
	appID := store.ManagedAppID(a.Labels)
	replaced = d.BuildID
	if replaced == "" { // recorded before deploys named their build
		replaced = LinkedBuild(ctx, t.Store, appID, a, cmp.Or(d.ResolvedImage, d.Image)).BuildID
	}
	linked = LinkedBuild(ctx, t.Store, appID, a, a.Spec.BuildSource.Image).BuildID
	if replaced == "" || linked == "" || replaced == linked {
		return "", "", false, nil
	}
	return replaced, linked, rolling, nil
}

// ReplacedCommit is the commit a, a service built from its own repository, runs,
// or is still putting live (rolling), because someone picked it: a rollback
// brought it back, or its deploy named it. A standard deploy builds the
// branch's latest commit, so it takes that one out of service. It is "" when
// nobody picked what runs, when the pick went back to the commit the service
// built last, and when what it runs names no commit, as a prebuilt image from
// before the service had a repository does not.
func (t *Tracker) ReplacedCommit(ctx context.Context, a *appv1alpha1.App) (commit string, rolling bool, err error) {
	lister, appID := t.history(a)
	if lister == nil || !buildsOwnRepo(a) {
		return "", false, nil
	}
	d, rolling, err := t.replacedDeploy(ctx, a)
	if err != nil {
		return "", false, err
	}
	if d != nil && !isPicked(*d) && !rerunsCode(*d) {
		return "", false, nil // it built the branch, as most do: no history to read
	}
	rows, err := lister.ListDeploys(ctx, appID, store.DeployFilter{}) // the newest first
	if err != nil {
		return "", false, err
	}
	// A static site published with no build has no image for ServedRelease.
	from := slices.IndexFunc(rows, func(o store.Deploy) bool {
		return (d == nil && o.Status == store.DeployLive) || (d != nil && o.ID == d.ID)
	})
	if from < 0 || rows[from].Commit == "" {
		return "", false, nil
	}
	commit = rows[from].Commit
	picked, last := pickedOver(rows[from:], func(o store.Deploy) string { return o.Commit }, rerunsCode, func(store.Deploy) bool { return true })
	if !picked || last == commit {
		return "", false, nil
	}
	return commit, rolling, nil
}

// rerunsCode reports that d, a deploy of a service built from its own
// repository, ran the commit of a deploy before it: a Restart, a saved change,
// the platform's own rebuild, or a deploy_only that built nothing, which records
// no repository.
func rerunsCode(d store.Deploy) bool {
	return keepsImage(d) || d.Trigger == store.TriggerDeployedByRender || (d.Repo == "" && d.RollbackOf == "")
}
