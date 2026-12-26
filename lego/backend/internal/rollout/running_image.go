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
// record of the release keeps it (ReleaseRecordSpec.ImageSource).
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
	if i := slices.IndexFunc(served, func(o store.Deploy) bool { return !keepsImage(o) && o.PulledDigest() == digest }); i >= 0 && !namesAnother(served[i].Image, a) {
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
	if a.Labels[appv1alpha1.LabelOverlappingDeployPolicy] != appv1alpha1.OverlappingDeployPolicyOverride {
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
// takes out of service when that is not the one a saved, else "". rolling says
// that the deploy in progress is still putting it live.
func (t *Tracker) ReplacedImage(ctx context.Context, a *appv1alpha1.App) (image string, rolling bool, err error) {
	if !runsPrebuiltImage(a) {
		return "", false, nil
	}
	d, rolling, err := t.replacedDeploy(ctx, a)
	if err != nil {
		return "", false, err
	}
	if !rolling {
		if image, ok := ServingImage(a); ok || d == nil {
			return image, false, nil
		}
	}
	image, err = t.deployedImage(ctx, a, *d)
	return image, rolling && image != "", err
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

// ReplacedCommit is the commit a rollback of a, a service built from its own
// repository, runs, or is still putting live (rolling): a standard deploy, which
// builds the branch's latest commit, takes it out of service. It is "" when no
// rollback does, when the rollback went back to the commit the service built
// last, and when what it runs names no commit, as a prebuilt image from before
// the service had a repository does not.
func (t *Tracker) ReplacedCommit(ctx context.Context, a *appv1alpha1.App) (commit string, rolling bool, err error) {
	lister, appID := t.history(a)
	if lister == nil || !buildsOwnRepo(a) {
		return "", false, nil
	}
	d, rolling, err := t.replacedDeploy(ctx, a)
	if err != nil {
		return "", false, err
	}
	if d != nil && d.RollbackOf == "" && !keepsImage(*d) {
		return "", false, nil // it built what it runs, as most do: no history to read
	}
	served, err := lister.ListDeploys(ctx, appID, store.DeployFilter{Statuses: []string{store.DeployLive, store.DeployDeactivated}})
	if err != nil {
		return "", false, err
	}
	if d == nil && len(served) > 0 && served[0].Status == store.DeployLive {
		d = new(served[0]) // a static site published with no build has no image for ServedRelease
	}
	if d == nil || d.Commit == "" {
		return "", false, nil
	}
	// The newest first, without the Restarts and saved changes, which run the
	// code of the deploy before them.
	brought := slices.DeleteFunc(served, keepsImage)
	from := *d
	if keepsImage(from) && len(brought) > 0 {
		from = brought[0]
	}
	if from.RollbackOf == "" || from.Commit != d.Commit {
		return "", false, nil
	}
	if i := slices.IndexFunc(brought, func(o store.Deploy) bool { return o.RollbackOf == "" }); i >= 0 && brought[i].Commit == d.Commit {
		return "", false, nil
	}
	return d.Commit, rolling, nil
}
