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
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The image pass that follows a static site's deploy (w8-routine/m1003,
// docs/ADR029-static-sites.md § Images left, publish.ImagesJob): it makes the
// smaller forms of the images the publish did not get to. The deploy is live
// without it, so nothing here touches the App's phase, its conditions or its
// deploy, whatever becomes of the pass.

// annotStaticImagesLeft names the revision whose publish left images, and when
// that publish finished storing: "<revision> <RFC 3339 time>", the storing
// pod's last container end (publish.StoredAt). The static server counts its
// late-manifest window from the manifest that pod stored, so the pass's start
// window must count from the same moment, not from when the operator first
// saw the publish succeed, which a restart or a roll can put well after it.
// The reconcile that makes the revision live is the last to read the publish's
// Job, so this is what a restarted operator goes by. It goes once the image
// pass's Job exists, so a pass whose Job was removed since never starts again.
const annotStaticImagesLeft = "app.bex.co/static-images-left"

const (
	// staticImagesStartWindow is how long after its publish a revision's image
	// pass may still start: one that takes all of publish.ImagesTimeout then
	// ends within staticmanifest.LateWindow, while the static server still
	// asks for what it made.
	staticImagesStartWindow = 30 * time.Minute
	// maxStaticImagePasses bounds the passes of all sites together, two cores
	// each at most. A pass past it waits its turn.
	maxStaticImagePasses = 4
	// staticImagesRequeue is how soon a pass that waits its turn, or whose Job
	// could not be created, is tried again.
	staticImagesRequeue = 30 * time.Second
)

// recordStaticImagesLeft notes on app that the publish of rev left images, at
// storedAt, when that publish finished storing it (the storing pod's end; the
// note's own writing is only the fallback for a publish no storing pod was
// seen for, which reports no images left anyway). The deploy goes on without
// the note, unless the App changed since it was read, which would refuse the
// rest of this reconcile too.
func (r *AppReconciler) recordStaticImagesLeft(ctx context.Context, app *appv1alpha1.App, rev string, left int, storedAt time.Time) error {
	if named, _, _ := strings.Cut(app.Annotations[annotStaticImagesLeft], " "); left == 0 || named == rev {
		return nil
	}
	if storedAt.IsZero() {
		storedAt = time.Now()
	}
	err := r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		metav1.SetMetaDataAnnotation(meta, annotStaticImagesLeft, rev+" "+storedAt.UTC().Format(time.RFC3339))
	})
	if err != nil && !apierrors.IsConflict(err) {
		logf.FromContext(ctx).Error(err, "static site's image pass is not recorded; the images its publish left stay as published",
			"name", app.Name, "revision", rev, "images", left)
		return nil
	}
	return err
}

// staticImagesWanted reports whether rev's image pass is still to start.
func staticImagesWanted(app *appv1alpha1.App, rev string) bool {
	named, at, _ := strings.Cut(app.Annotations[annotStaticImagesLeft], " ")
	published, err := time.Parse(time.RFC3339, at)
	return named == rev && err == nil && time.Since(published) < staticImagesStartWindow
}

// followWithStaticImages is the image pass's part of a reconcile of a static
// site whose revision rev is live, by status as written: it stops an earlier
// revision's pass once rev, just published, has replaced it, and starts rev's
// when its publish left images. It returns next, sooner when the pass is still
// to start. In the steady state it asks the API server for nothing.
func (r *AppReconciler) followWithStaticImages(ctx context.Context, app *appv1alpha1.App, rev string, published bool, next ctrl.Result) ctrl.Result {
	wanted := staticImagesWanted(app, rev)
	if !published && !wanted {
		return next
	}
	others, stopping, err := r.stopOlderStaticImages(ctx, app, publish.ImagesJobName(app.Name, rev))
	var again time.Duration
	switch {
	case err != nil || !wanted:
	case stopping:
		again = settleRequeue
	case others >= maxStaticImagePasses:
		again = staticImagesRequeue
	default:
		err = r.startStaticImages(ctx, app, rev)
	}
	if err != nil {
		again = staticImagesRequeue
		logf.FromContext(ctx).Error(err, "static site's image pass", "name", app.Name, "revision", rev)
	}
	if wanted {
		next.RequeueAfter = soonerRequeue(next.RequeueAfter, again)
	}
	return next
}

// stopOlderStaticImages stops every image pass of app but the one of the Job
// called current. It returns whether one of those has yet to end, and how many
// passes other Apps have running.
func (r *AppReconciler) stopOlderStaticImages(ctx context.Context, app *appv1alpha1.App, current string) (others int, stopping bool, err error) {
	cl, owned := r.buildPlaneClient(), artifactIdentity(app)
	passes := []client.ListOption{client.InNamespace(r.buildNamespace(app.Namespace)),
		client.MatchingLabels{execution.LabelComponent: publish.ImagesComponent}}
	var jobs batchv1.JobList
	if err := cl.List(ctx, &jobs, passes...); err != nil {
		return 0, false, fmt.Errorf("list image passes: %w", err)
	}
	var errs []error
	for i := range jobs.Items {
		job := &jobs.Items[i]
		switch {
		case execution.JobFinished(job) || job.Name == current:
		case owned.Owns(job):
			stopping = true
			errs = append(errs, build.StopJob(ctx, cl, job))
		default:
			others++
		}
	}
	// A stopped Job's pod runs on until its containers have ended.
	var pods corev1.PodList
	if err := cl.List(ctx, &pods, passes...); err != nil {
		errs = append(errs, fmt.Errorf("list image passes' pods: %w", err))
	}
	for i := range pods.Items {
		pod := &pods.Items[i]
		stopping = stopping || owned.Owns(pod) && pod.Labels[batchv1.JobNameLabel] != current && !podEnded(pod)
	}
	return others, stopping, errors.Join(errs...)
}

// startStaticImages creates rev's image pass, and then forgets that it was
// still to start.
func (r *AppReconciler) startStaticImages(ctx context.Context, app *appv1alpha1.App, rev string) error {
	job, created, err := execution.EnsureOwnedJob(ctx, r.buildPlaneClient(), publish.ImagesJob(publish.Options{
		AppID: app.Name, AppUID: string(app.UID), Revision: rev, Workspace: app.Labels[labelWorkspace], AppNamespace: app.Namespace,
		Namespace: r.buildNamespace(app.Namespace), Store: r.StaticStore, HelperImage: r.BackupHelperImage,
	}, time.Now()), artifactIdentity(app), "static images")
	if err != nil {
		return err
	}
	if created {
		logf.FromContext(ctx).Info("static site's image pass started", "name", app.Name, "revision", rev, "job", job.Name)
	}
	if err := r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) { delete(meta.Annotations, annotStaticImagesLeft) }); err != nil {
		return fmt.Errorf("record that image pass %s started: %w", job.Name, err)
	}
	return nil
}
