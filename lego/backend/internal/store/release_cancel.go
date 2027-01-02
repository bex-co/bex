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

package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"

	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// kpackImageGVK is a buildpack build's resource. Unstructured keeps the
// backend independent of the operator's and kpack's implementation modules.
var kpackImageGVK = appv1alpha1.KpackGroupVersion.WithKind("Image")

// CancelRelease ends the release a deploy row requested — the half of a cancel
// the row cannot express — for user Cancel and for a rollout a suspend
// interrupted alike (w5/m114), so a resumed service serves its prior live
// release instead of rolling one its history says was canceled.
//
// The stamp lands first. The operator is level-triggered and only this
// annotation makes prepareAppReleaseDecision take its canceled branch and
// settle the App (settleCanceledRelease): the last served release, or
// PhaseCanceled when none ever served. Deleting a deterministic build Job or
// kpack Image without it would only see the next pass recreate it, and an
// image-backed release — which has no build to delete — would roll on
// (w6/m52, w6/m104). A newer deploy stamps a newer release generation and so
// supersedes the marker.
//
// Only the stamp can fail it: once that lands the release is ended — the
// operator settles from it and rewinds the release generation — and a caller
// that failed then would strand its row open (releaseCanceledFor closes it on
// the next pass regardless). The build deletes are best effort: a build left
// running can no longer promote.
//
// survivor, when not nil, is the older deploy still in flight ahead of a deploy
// that was only waiting in the latest-pending slot (ADR060 §D1a): canceling the
// pending one ends it alone (w8/m117). The stamp names survivor's release
// (AnnotationSurvivingReleaseGeneration), so the operator carries it to the end
// instead of settling the cancel below both, and the saved commit goes back to
// the one survivor's row records — the commit its build checks out if it has
// not started (w5/138).
//
// buildNamespaces are BEX_BUILD_NAMESPACE and BEX_KPACK_BUILD_NAMESPACE, as
// core.BuildNamespaces takes them.
func CancelRelease(ctx context.Context, c client.Client, a *appv1alpha1.App, generation int64, survivor *Deploy, buildNamespaces ...string) error {
	return cancelRelease(ctx, c, a, generation, buildNamespaces, cancelStamp{survivor: survivor})
}

// ErrReleaseServes is a user's cancel of a release the App already serves
// (w8/265): on Render a canceled deploy never served, so the deploy is live.
var ErrReleaseServes = errors.New("the release already serves")

// CancelUnservedRelease is CancelRelease for a user's cancel. It stamps
// nothing for a release status.activeRevision names, and answers
// ErrReleaseServes: the operator records a release there once it serves, and
// a stamp read after the switch rolls a third instance back to the previous
// release (w8/265). The decision is made on the same re-read, under the same
// optimistic lock, as the stamp, so an operator status write racing it makes
// the patch retry and decide again.
func CancelUnservedRelease(ctx context.Context, c client.Client, a *appv1alpha1.App, generation int64, survivor *Deploy, buildNamespaces ...string) error {
	return cancelRelease(ctx, c, a, generation, buildNamespaces, cancelStamp{survivor: survivor, unservedOnly: true})
}

// StampSuspendedRelease is the suspend verb's cancel of generation, a's newest
// deploy in progress, and with it of any older one: the stamp alone, marked as
// the suspend's (AnnotationSuspendCanceledReleaseGeneration). The operator
// stops the build and the reconciler closes the rows, as they do for a cancel
// the reconciler stamps itself; stamped by the verb, a resume that lands before
// the reconciler's next pass cannot bring the deploy back (w34-routine/591).
func StampSuspendedRelease(ctx context.Context, c client.Client, a *appv1alpha1.App, generation int64) error {
	return markReleaseCanceled(ctx, c, a, generation, cancelStamp{unservedOnly: true, bySuspend: true})
}

// cancelStamp is what a cancel says besides the generation it ends.
type cancelStamp struct {
	// survivor is the older deploy the cancel leaves running, or nil.
	survivor *Deploy
	// unservedOnly refuses a release that already serves (ErrReleaseServes).
	unservedOnly bool
	// bySuspend marks the stamp as a suspend's.
	bySuspend bool
}

func cancelRelease(ctx context.Context, c client.Client, a *appv1alpha1.App, generation int64, buildNamespaces []string, stamp cancelStamp) error {
	if err := markReleaseCanceled(ctx, c, a, generation, stamp); err != nil {
		return err
	}
	if err := deleteReleaseBuild(ctx, c, a, generation, buildNamespaces...); err != nil {
		log.Printf("cancel release %s/%s generation %d: %v", a.Namespace, a.Name, generation, err)
	}
	return nil
}

// markReleaseCanceled stamps generation unless an equal or newer cancel is
// already in place. It re-reads the App and patches under that resourceVersion:
// the caller's copy can be a whole reconcile pass old, and a blind merge could
// overwrite a newer release's cancel that landed since. A namesake recreated
// since is never stamped (w5/157).
//
// A stamp that moves restates the survivor. A deploy opened since the canceled
// one is newer than both, and the saved commit is then its own; the survivor
// goes on ahead of it all the same. The stamp never moves back, so a cancel of
// the release in flight once a newer one's is in place, the suspend that ends
// its rollout or a Cancel of its own deploy, puts NoSurvivingRelease there
// instead (w8-routine/640). A stamp that moves past a canceled release still in
// flight goes on saying so.
//
// The operator writes the App's status throughout a rollout, which is exactly
// when a cancel arrives, so losing the optimistic lock is ordinary. Each lost
// attempt re-reads and decides again; one that still loses after the bounded
// retries is a conflict the caller can retry, not an internal error (w4/287).
func markReleaseCanceled(ctx context.Context, c client.Client, a *appv1alpha1.App, generation int64, stamp cancelStamp) error {
	err := retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		if err := core.RereadApp(ctx, c, a); err != nil {
			return err
		}
		// A stamp already naming this release is this cancel's own, retried
		// after its row write failed: the operator settles it canceled, so the
		// answer must stay canceled too.
		if a.ReleaseCanceled(generation) {
			return nil
		}
		if stamp.unservedOnly && servesGeneration(a, generation) {
			return ErrReleaseServes
		}
		marked, _ := canceledReleaseGeneration(a)
		moves := generation > marked
		if !moves && !wentOnPastCancel(a, generation) {
			return nil
		}
		base := a.DeepCopy()
		switch {
		case moves && stamp.survivor != nil && !a.ReleaseCanceled(stamp.survivor.Generation):
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationSurvivingReleaseGeneration, strconv.FormatInt(stamp.survivor.Generation, 10))
			// A saved-image release builds nothing, and a selected one runs
			// its selection: the saved commit is neither's (w4/666).
			requested, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
			if requested == generation && a.Spec.Repo != "" && !SelectionAdopted(a, stamp.survivor.Generation) {
				a.Spec.BuildCommit = stamp.survivor.Commit
			}
		case !moves, a.ReleaseCanceled(a.Status.ReleaseGeneration):
			// The release in flight ended with this cancel or an earlier one.
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationSurvivingReleaseGeneration, appv1alpha1.NoSurvivingRelease)
		default:
			delete(a.Annotations, appv1alpha1.AnnotationSurvivingReleaseGeneration)
		}
		if moves {
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationCanceledReleaseGeneration, strconv.FormatInt(generation, 10))
		}
		if stamp.bySuspend {
			a.Annotations[appv1alpha1.AnnotationSuspendCanceledReleaseGeneration] = a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration]
		}
		return c.Patch(ctx, a, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{}))
	})
	if apierrors.IsConflict(err) {
		return fmt.Errorf("%w: the service kept changing while its deploy was being canceled; retry the cancel", core.ErrConflict)
	}
	if err != nil {
		return fmt.Errorf("mark canceled release: %w", err)
	}
	return nil
}

// wentOnPastCancel reports that generation is the release the App's cancel stamp
// of a newer one left running: the one it names, or, where it names none, the
// one in flight (a canceled configuration change's stamp, and before
// w8-routine/640 any that a newer request overtook).
func wentOnPastCancel(a *appv1alpha1.App, generation int64) bool {
	if canceled, _ := canceledReleaseGeneration(a); generation >= canceled {
		return false
	}
	if survivor, ok := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationSurvivingReleaseGeneration); ok {
		return survivor == generation
	}
	return a.Status.ReleaseGeneration == generation
}

// SelectionAdopted reports that the operator adopted generation as a selected
// release (a Rollback, Restart or image override): it is the release in flight,
// and the one spec.releaseConfig selected. The operator holds such a release on
// its adopted view while newer deploys wait (w4/661).
func SelectionAdopted(a *appv1alpha1.App, generation int64) bool {
	return generation > 0 && a.Status.ReleaseGeneration == generation && a.Status.SelectedReleaseGeneration == generation
}

// canceledReleaseGeneration is the release generation the App's cancel stamp
// names; ok is false when there is none. The validity rule lives in lego/types
// with the operator's readers, so both sides agree on what a stamp names.
func canceledReleaseGeneration(a *appv1alpha1.App) (int64, bool) {
	return appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationCanceledReleaseGeneration)
}

// releaseCanceledFor reports that the App's cancel stamp ended this open row's
// release. Generations only grow, so no later row can share it.
func releaseCanceledFor(open Deploy, a *appv1alpha1.App) bool {
	return a.ReleaseCanceled(open.Generation) && IsOpenDeployStatus(open.Status)
}

// endedBySuspend reports that the App's cancel stamp is a suspend's and covers
// this open row: every deploy in progress ended with that suspend, whether or
// not the service has been resumed since.
func endedBySuspend(open Deploy, a *appv1alpha1.App) bool {
	suspended, ok := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationSuspendCanceledReleaseGeneration)
	canceled, _ := canceledReleaseGeneration(a)
	return ok && suspended == canceled && open.Generation <= suspended
}

// deleteReleaseBuild deletes a canceled repo-backed release's build Job and
// kpack Image; an image-backed release has no build to stop.
func deleteReleaseBuild(ctx context.Context, c client.Client, a *appv1alpha1.App, generation int64, buildNamespaces ...string) error {
	if a.Spec.Repo == "" {
		return nil
	}
	namespaces := core.BuildNamespaces(a.Namespace, buildNamespaces...)
	revision := appv1alpha1.BuildRevision(generation)
	// builder=auto may resolve to either shape, and cancellation must not race
	// that resolution: stop both. This is the fast path, run once after the
	// stamp lands; the operator's canceled passes retry the stop (w5/149).
	// Failing to stop one still must not spare the other.
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.BuildJobName(a.Name, revision), Namespace: namespaces[0]}}
	var jobErr error
	if err := deleteBuildArtifact(ctx, c, job); err != nil {
		jobErr = fmt.Errorf("cancel build job: %w", err)
	}
	errs := []error{jobErr}
	for _, ns := range namespaces {
		errs = append(errs, deleteReleaseKpackImage(ctx, c, a, revision, ns))
	}
	return errors.Join(errs...)
}

// deleteReleaseKpackImage deletes the release's kpack Image in ns. Its name hashes
// the App's UID, so it is selected by the labels the operator stamps.
func deleteReleaseKpackImage(ctx context.Context, c client.Client, a *appv1alpha1.App, revision, ns string) error {
	images := &unstructured.UnstructuredList{}
	images.SetGroupVersionKind(kpackImageGVK.GroupVersion().WithKind("ImageList"))
	err := c.List(ctx, images, client.InNamespace(ns), client.MatchingLabels(appv1alpha1.ReleaseBuildLabels(a.Name, string(a.UID), revision)))
	if meta.IsNoMatchError(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list kpack images in %s: %w", ns, err)
	}
	for i := range images.Items {
		if err := deleteBuildArtifact(ctx, c, &images.Items[i]); err != nil {
			return fmt.Errorf("cancel kpack image %s: %w", images.Items[i].GetName(), err)
		}
	}
	return nil
}

// deleteBuildArtifact deletes obj, treating an artifact that does not exist —
// or a kind this cluster does not serve, such as kpack's Image where kpack is
// not installed — as already gone.
func deleteBuildArtifact(ctx context.Context, c client.Client, obj client.Object) error {
	err := c.Delete(ctx, obj, client.PropagationPolicy(metav1.DeletePropagationForeground))
	if err == nil || apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
		return nil
	}
	return err
}
