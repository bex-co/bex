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
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"k8s.io/apimachinery/pkg/api/equality"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/registry"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// protectServingImage pushes the serving release's own built image as
// live-<generation> so registry retention keeps it however many newer builds
// are pushed (w1/m183: a run of builds that never went live evicted
// beancount-cms-v2's image, and the next reschedule could not pull it). It
// runs on every Running reconcile but tags once per release; a failure is
// logged and retried next time, never failing the rollout it follows.
func (r *AppReconciler) protectServingImage(ctx context.Context, app *appv1alpha1.App) {
	d := app.Status.ImageDigest
	if d == nil || d.Digest == "" {
		return
	}
	tag := liveTag(d.Generation)
	if app.Status.ProtectedImageTag == tag {
		r.refreshStoredImages(ctx, app, false)
		return
	}
	if _, own := r.ownImageReference(app, app.Status.Image); !own {
		// The service no longer runs a build of its own repository, so a
		// reading of that repository describes nothing it serves.
		app.Status.StoredImages = nil
		return
	}
	log := logf.FromContext(ctx)
	authHdr, ready, err := r.registryAuthHeader(ctx, app)
	if err != nil {
		log.Info("live image tag deferred", "error", err.Error())
		return
	}
	if !ready {
		log.V(1).Info("live image tag deferred: registry credential not active yet")
		return
	}
	if err := registry.TagManifest(ctx, r.HTTPClient, r.Registry, appIdentity(app).Repo(), d.Digest, tag, authHdr); err != nil {
		log.Info("live image tag failed; retrying next reconcile", "tag", tag, "error", err.Error())
		return
	}
	app.Status.ProtectedImageTag = tag
	r.refreshStoredImages(ctx, app, true)
}

// liveTag is the tag the release of generation is pushed as once it serves.
func liveTag(generation int64) string {
	return registry.LiveTagPrefix + strconv.FormatInt(generation, 10)
}

// protectPublishedImage runs protectServingImage once the status naming the
// release active is written, and writes what it records. Tagging and the
// repository listing are registry round trips, seconds on production, and
// bex-api closes the deploy row live on that status: run before the write,
// they held a git-built release's row in progress 2–4 s after its new body
// answered (w4/682). A prebuilt image returns at once (not the App's own
// repository), which is why only built releases lagged. A failed write is
// returned; the next pass protects again, since the tag is recorded only once
// written.
func (r *AppReconciler) protectPublishedImage(ctx context.Context, app *appv1alpha1.App) error {
	tag, stored := app.Status.ProtectedImageTag, app.Status.StoredImages
	r.protectServingImage(ctx, app)
	if app.Status.ProtectedImageTag == tag && equality.Semantic.DeepEqual(app.Status.StoredImages, stored) {
		return nil
	}
	return r.writeAppStatus(ctx, app)
}

// A settled App's repository is read again every storedImagesInterval:
// retention runs in the registry on its own clock after later pushes, so a
// reading ages. A reading that failed is tried again after storedImagesRetry,
// and one reading may take storedImagesTimeout of a reconcile at most.
const (
	storedImagesInterval = 10 * time.Minute
	storedImagesRetry    = 2 * time.Minute
	storedImagesTimeout  = 20 * time.Second
)

// refreshStoredImages publishes which manifests the registry still holds for
// the App's own repository (status.storedImages, w8/m156), so bex-api can
// refuse a rollback to a build that is gone instead of accepting it and
// failing at the pull. It reads when a release has just been tagged and when
// the previous reading is due.
//
// bex-api refuses on what is published, so a reading is only published when
// it is whole and plausible: the registry answered for every tag, and the
// build that is serving right now is among them. Anything else keeps the
// previous reading, which stays safe however old it gets, because it carries
// the generation it was read at and says nothing about later builds.
//
// A whole and plausible reading also deletes the older live- tags of the
// serving build (registry.SupersededLiveTags), which a rollback leaves
// behind, so the plan's window of live- tags counts each build once.
func (r *AppReconciler) refreshStoredImages(ctx context.Context, app *appv1alpha1.App, released bool) {
	serving := app.Status.ImageDigest
	if r.PerAppRegistry == nil || serving == nil {
		return
	}
	key := app.Namespace + "/" + app.Name
	if due, ok := r.storedImagesRead.Load(key); ok && !released && time.Now().Before(due.(time.Time)) {
		return
	}
	readCtx, cancel := context.WithTimeout(ctx, storedImagesTimeout)
	defer cancel()
	log := logf.FromContext(ctx)
	tags, err := r.PerAppRegistry.StoredTagsFor(readCtx, appIdentity(app), app.Namespace)
	digests := slices.Compact(slices.Sorted(maps.Values(tags)))
	if err == nil && !slices.Contains(digests, serving.Digest) {
		err = fmt.Errorf("the listing does not hold the serving build %s", serving.Digest)
	}
	if err != nil {
		r.storedImagesRead.Store(key, time.Now().Add(storedImagesRetry))
		log.Info("stored image listing failed; keeping the previous one", "error", err.Error())
		return
	}
	r.storedImagesRead.Store(key, time.Now().Add(storedImagesInterval))
	// Each deleted tag's manifest stays under the serving tag, so the digests
	// read stand. A failed deletion is retried at the next reading.
	newest := liveTag(serving.Generation)
	if older := registry.SupersededLiveTags(tags, newest); len(older) > 0 {
		if err := r.PerAppRegistry.DeleteTagsFor(readCtx, appIdentity(app), app.Namespace, older); err != nil {
			log.Info("superseded live image tags not deleted; retrying at the next reading", "tags", older, "error", err.Error())
		} else {
			log.Info("superseded live image tags deleted", "tags", older, "serving", newest)
		}
	}
	if s := app.Status.StoredImages; s != nil && s.Generation == serving.Generation && slices.Equal(s.Digests, digests) {
		return
	}
	app.Status.StoredImages = &appv1alpha1.StoredImagesStatus{Generation: serving.Generation, Digests: digests}
}
