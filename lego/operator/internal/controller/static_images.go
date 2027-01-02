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

package controller

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The image passes that follow a static site's deploy (w8-routine/m1003,
// docs/ADR029-static-sites.md § Images left, publish.ImagesJob): they make the
// smaller forms of the site's images. Most sites need one; where its time does
// not reach every image, another goes on with the rest (w8-routine/620). The
// deploy is live without them, so nothing here touches the App's phase, its
// conditions or its deploy, whatever becomes of a pass.

// annotStaticImagesLeft names the revision whose images are still to get their
// forms, when its publish was seen to succeed, and the number of the pass that
// is to run or runs, from 1: "<revision> <RFC 3339 time> <pass>", the first
// pass's number left out. The reconcile that makes the revision live is the last
// to read the publish's Job, so this is what a restarted operator goes by. A
// pass's Job has its number in its name, so none starts twice. The note goes
// once a pass has left nothing, or was the last one allowed.
const annotStaticImagesLeft = "app.bex.co/static-images-left"

const (
	// staticImagesStartWindow is how long after its publish a revision's image
	// pass may still start: one that takes all of publish.ImagesTimeout then
	// ends within staticmanifest.LateWindow, while the static server still
	// asks for what it made. It bounds a site's passes in time, as
	// publish.MaxImagesPasses does in number.
	staticImagesStartWindow = staticmanifest.LateWindow - 30*time.Minute
	// maxStaticImagePasses bounds the passes of all sites together, two cores
	// each at most. A pass past it waits its turn.
	maxStaticImagePasses = 4
	// maxWorkspaceImagePasses bounds those of one workspace's sites. Every
	// image of every site waits for a pass, so one customer's sites full of
	// large photos leave a place for the others'.
	maxWorkspaceImagePasses = maxStaticImagePasses - 1
	// staticImagesRequeue is how soon a pass that waits its turn, or whose Job
	// could not be created, is tried again.
	staticImagesRequeue = 30 * time.Second
	// staticImagesPause is how long a site whose pass left images leaves its
	// place to others when there is no other free: whoever waits for one has
	// tried by then.
	staticImagesPause = 2 * staticImagesRequeue
)

// recordStaticImagesLeft notes on app that the publish of rev left images. The
// deploy goes on without the note, unless the App changed since it was read,
// which would refuse the rest of this reconcile too.
func (r *AppReconciler) recordStaticImagesLeft(ctx context.Context, app *appv1alpha1.App, rev string, left int) error {
	if named, _, _ := strings.Cut(app.Annotations[annotStaticImagesLeft], " "); left == 0 || named == rev {
		return nil
	}
	err := r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		metav1.SetMetaDataAnnotation(meta, annotStaticImagesLeft, rev+" "+time.Now().UTC().Format(time.RFC3339))
	})
	if err != nil && !apierrors.IsConflict(err) {
		logf.FromContext(ctx).Error(err, "static site's image pass is not recorded; the images its publish left stay as published",
			"name", app.Name, "revision", rev, "images", left)
		return nil
	}
	return err
}

// staticImagesPass is the number of rev's image pass that is to run or runs, and
// 0 when there is none, or none may start any more.
func staticImagesPass(app *appv1alpha1.App, rev string) int {
	note := strings.Fields(app.Annotations[annotStaticImagesLeft])
	if len(note) < 2 || note[0] != rev {
		return 0
	}
	if published, err := time.Parse(time.RFC3339, note[1]); err != nil || time.Since(published) >= staticImagesStartWindow {
		return 0
	}
	if len(note) == 2 {
		return 1
	}
	pass, _ := strconv.Atoi(note[2])
	return max(pass, 0)
}

// followWithStaticImages is the image passes' part of a reconcile of a static
// site whose revision rev is live, by status as written: it stops an earlier
// revision's pass once rev, just published, has replaced it, and starts rev's
// when its publish left images, and another when a pass did. It returns next,
// sooner when a pass is still to start. In the steady state it asks the API
// server for nothing.
func (r *AppReconciler) followWithStaticImages(ctx context.Context, app *appv1alpha1.App, rev string, published bool, next ctrl.Result) ctrl.Result {
	pass := staticImagesPass(app, rev)
	if !published && pass == 0 || app.Spec.Suspended {
		return next
	}
	seen, err := r.stopOlderStaticImages(ctx, app, publish.ImagesJobName(app.Name, rev, pass))
	var again time.Duration
	switch {
	case err != nil || pass == 0:
	case seen.stopping:
		again = settleRequeue
	case seen.current != nil:
		again, err = r.followStaticImagesPass(ctx, app, pass, seen)
	case seen.taken(0) || r.staticAwaitsMove(app, app.Status.StaticPrefix):
		again = staticImagesRequeue
	default:
		err = r.startStaticImages(ctx, app, rev, pass)
	}
	if err != nil {
		again = staticImagesRequeue
		logf.FromContext(ctx).Error(err, "static site's image pass", "name", app.Name, "revision", rev, "pass", pass)
	}
	if pass > 0 {
		next.RequeueAfter = soonerRequeue(next.RequeueAfter, again)
	}
	return next
}

// followStaticImagesPass goes on from the image pass number pass, whose Job is
// seen.current: once it has ended the next one's turn is noted, or that there is
// none. It returns how soon to look again, 0 for when that Job ends.
func (r *AppReconciler) followStaticImagesPass(ctx context.Context, app *appv1alpha1.App, pass int, seen staticImagePasses) (time.Duration, error) {
	if !execution.JobFinished(seen.current) {
		return 0, nil
	}
	if seen.done || pass >= publish.MaxImagesPasses {
		return 0, r.noteStaticImages(ctx, app, 0)
	}
	if wait := seen.pause(pass); wait > 0 {
		return wait, nil
	}
	return settleRequeue, r.noteStaticImages(ctx, app, pass+1)
}

// staticImagePasses is what one look at the image passes of all sites finds for
// one App.
type staticImagePasses struct {
	// others and siblings are the passes of other Apps that run, and those of
	// them in the App's own workspace.
	others, siblings int
	// stopping is whether an older pass of the App has yet to end.
	stopping bool
	// current is the Job asked for, if there is one, and done whether its pod
	// said that it left no image.
	current *batchv1.Job
	done    bool
}

// taken reports whether the Apps' passes, with more of this one's, leave it no
// place.
func (p staticImagePasses) taken(more int) bool {
	return p.others+more >= maxStaticImagePasses || p.siblings+more >= maxWorkspaceImagePasses
}

// pause is how long the pass after the current one, number pass, still waits. One
// that failed is followed after as long as it had to encode, so that a store or
// a pool that is out for a while does not use up the passes. Any other is
// followed at once while a place is left for another site, and else after
// staticImagesPause.
func (p staticImagePasses) pause(pass int) time.Duration {
	if failed := execution.JobFailedAt(p.current); !failed.IsZero() {
		return time.Until(failed.Add(publish.ImagesEncodeTime(pass)))
	}
	if ended := p.current.Status.CompletionTime; ended != nil && p.taken(1) {
		return time.Until(ended.Add(staticImagesPause))
	}
	return 0
}

// stopOlderStaticImages stops every image pass of app but the one of the Job
// called current, and returns what it saw.
func (r *AppReconciler) stopOlderStaticImages(ctx context.Context, app *appv1alpha1.App, current string) (seen staticImagePasses, err error) {
	cl, owned := r.buildPlaneClient(), artifactIdentity(app)
	passes := []client.ListOption{client.InNamespace(r.buildNamespace(app.Namespace)),
		client.MatchingLabels{execution.LabelComponent: publish.ImagesComponent}}
	var jobs batchv1.JobList
	if err := cl.List(ctx, &jobs, passes...); err != nil {
		return seen, fmt.Errorf("list image passes: %w", err)
	}
	var errs []error
	for i := range jobs.Items {
		job := &jobs.Items[i]
		switch {
		case job.Name == current && owned.Owns(job):
			seen.current = job
		case execution.JobFinished(job) || job.Name == current:
		case owned.Owns(job):
			seen.stopping = true
			errs = append(errs, build.StopJob(ctx, cl, job))
		default:
			seen.others++
			if job.Labels[execution.LabelWorkspace] == app.Labels[labelWorkspace] {
				seen.siblings++
			}
		}
	}
	// A stopped Job's pod runs on until its containers have ended.
	var pods corev1.PodList
	if err := cl.List(ctx, &pods, passes...); err != nil {
		errs = append(errs, fmt.Errorf("list image passes' pods: %w", err))
	}
	for i := range pods.Items {
		pod := &pods.Items[i]
		if !owned.Owns(pod) {
			continue
		}
		if pod.Labels[batchv1.JobNameLabel] == current {
			seen.done = seen.done || publish.ImagesPassDone(pod)
		} else if !podEnded(pod) {
			seen.stopping = true
		}
	}
	return seen, errors.Join(errs...)
}

// startStaticImages creates the Job of rev's image pass number pass.
func (r *AppReconciler) startStaticImages(ctx context.Context, app *appv1alpha1.App, rev string, pass int) error {
	job, created, err := execution.EnsureOwnedJob(ctx, r.buildPlaneClient(), publish.ImagesJob(publish.Options{
		AppID: app.Name, AppUID: string(app.UID), Revision: rev, Workspace: app.Labels[labelWorkspace], AppNamespace: app.Namespace,
		Namespace: r.buildNamespace(app.Namespace), Store: r.staticStoreOf(app), HelperImage: r.BackupHelperImage,
		OwnRoot: appIdentity(app).InOwnStatic(app.Status.StaticPrefix),
	}, pass, time.Now()), artifactIdentity(app), "static images")
	if err == nil && created {
		logf.FromContext(ctx).Info("static site's image pass started", "name", app.Name, "revision", rev, "pass", pass, "job", job.Name)
	}
	return err
}

// noteStaticImages notes that the image pass numbered pass is the next one of the
// revision app's note names, or with 0 that it gets none any more.
func (r *AppReconciler) noteStaticImages(ctx context.Context, app *appv1alpha1.App, pass int) error {
	note := strings.Fields(app.Annotations[annotStaticImagesLeft])
	if err := r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		if pass == 0 {
			delete(meta.Annotations, annotStaticImagesLeft)
		} else {
			meta.Annotations[annotStaticImagesLeft] = note[0] + " " + note[1] + " " + strconv.Itoa(pass)
		}
	}); err != nil {
		return fmt.Errorf("record what is left to the image passes: %w", err)
	}
	return nil
}
